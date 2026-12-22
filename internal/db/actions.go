package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ActionItem 学习行动清单条目（从划线、伴读或手动转化）。
type ActionItem struct {
	ID           string `json:"id"`
	HighlightID  string `json:"highlightId"`
	ProductEnid  string `json:"productEnid"`
	ProductTitle string `json:"productTitle"`
	LessonKind   string `json:"lessonKind"`
	LessonEnid   string `json:"lessonEnid"`
	LessonTitle  string `json:"lessonTitle"`
	Text         string `json:"text"`
	Status       string `json:"status"` // "open" | "done"
	DueDate      string `json:"dueDate"`
	CreatedAt    int64  `json:"createdAt"`
	CompletedAt  int64  `json:"completedAt"`
}

// ActionItemPatch 局部更新行动项字段。
type ActionItemPatch struct {
	Text    *string `json:"text"`
	Status  *string `json:"status"`
	DueDate *string `json:"dueDate"`
}

const actionCols = `id,highlight_id,product_enid,product_title,lesson_kind,lesson_enid,lesson_title,text,status,due_date,created_at,completed_at`

func scanActionItem(sc interface{ Scan(...any) error }) (ActionItem, error) {
	var a ActionItem
	err := sc.Scan(&a.ID, &a.HighlightID, &a.ProductEnid, &a.ProductTitle, &a.LessonKind, &a.LessonEnid, &a.LessonTitle, &a.Text, &a.Status, &a.DueDate, &a.CreatedAt, &a.CompletedAt)
	return a, err
}

func newActionID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("act_%d_%s", time.Now().UnixMilli(), hex.EncodeToString(b[:]))
}

// CreateActionItem 新增行动项。
func (d *DB) CreateActionItem(a ActionItem) (ActionItem, error) {
	a.Text = strings.TrimSpace(a.Text)
	if a.Text == "" {
		return ActionItem{}, errors.New("行动项内容不能为空")
	}
	if a.ID == "" {
		a.ID = newActionID()
	}
	if strings.TrimSpace(a.LessonKind) == "" {
		a.LessonKind = "course"
	}
	if a.Status != "done" {
		a.Status = "open"
	}
	now := d.now().Unix()
	a.CreatedAt = now
	if a.Status == "done" {
		a.CompletedAt = now
	}
	if a.ProductEnid != "" && a.ProductTitle == "" {
		var pt string
		_ = d.sql.QueryRow(`SELECT title FROM products WHERE enid=?`, a.ProductEnid).Scan(&pt)
		a.ProductTitle = pt
	}
	if a.LessonEnid != "" && a.LessonTitle == "" {
		var lt string
		_ = d.sql.QueryRow(`SELECT title FROM articles WHERE kind=? AND enid=?`, a.LessonKind, a.LessonEnid).Scan(&lt)
		a.LessonTitle = lt
	}

	_, err := d.sql.Exec(`INSERT INTO action_items(owner,id,highlight_id,product_enid,product_title,lesson_kind,lesson_enid,lesson_title,text,status,due_date,created_at,completed_at)
VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?,?,?)`,
		a.ID, a.HighlightID, a.ProductEnid, a.ProductTitle, a.LessonKind, a.LessonEnid, a.LessonTitle, a.Text, a.Status, strings.TrimSpace(a.DueDate), a.CreatedAt, a.CompletedAt)
	if err != nil {
		return ActionItem{}, err
	}
	return a, nil
}

// GetActionItem 查询单条行动项。
func (d *DB) GetActionItem(id string) (ActionItem, error) {
	a, err := scanActionItem(d.sql.QueryRow(`SELECT `+actionCols+` FROM current_action_items WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// ListActionItems 按状态（all|open|done）与可选课程过滤列出行动项。
func (d *DB) ListActionItems(status, productEnid string) ([]ActionItem, error) {
	var conds []string
	var args []any
	switch strings.TrimSpace(status) {
	case "open", "done":
		conds = append(conds, "status=?")
		args = append(args, strings.TrimSpace(status))
	}
	if pe := strings.TrimSpace(productEnid); pe != "" {
		conds = append(conds, "product_enid=?")
		args = append(args, pe)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	rows, err := d.sql.Query(`SELECT `+actionCols+` FROM current_action_items`+where+` ORDER BY CASE WHEN status='open' THEN 0 ELSE 1 END, created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ActionItem{}
	for rows.Next() {
		a, err := scanActionItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpdateActionItem 更新行动项文本、状态或截止日期。
func (d *DB) UpdateActionItem(id string, p ActionItemPatch) (ActionItem, error) {
	a, err := d.GetActionItem(id)
	if err != nil {
		return ActionItem{}, err
	}
	if p.Text != nil {
		t := strings.TrimSpace(*p.Text)
		if t == "" {
			return ActionItem{}, errors.New("行动项内容不能为空")
		}
		a.Text = t
	}
	if p.DueDate != nil {
		a.DueDate = strings.TrimSpace(*p.DueDate)
	}
	if p.Status != nil {
		st := strings.TrimSpace(*p.Status)
		if st != "open" && st != "done" {
			return ActionItem{}, errors.New("状态必须为 open 或 done")
		}
		if st == "done" && a.Status != "done" {
			a.CompletedAt = d.now().Unix()
		} else if st == "open" {
			a.CompletedAt = 0
		}
		a.Status = st
	}
	_, err = d.sql.Exec(`UPDATE action_items SET text=?, status=?, due_date=?, completed_at=? WHERE owner=(SELECT scope FROM learning_account) AND id=?`,
		a.Text, a.Status, a.DueDate, a.CompletedAt, id)
	if err != nil {
		return ActionItem{}, err
	}
	return a, nil
}

// DeleteActionItem 删除行动项。
func (d *DB) DeleteActionItem(id string) error {
	res, err := d.sql.Exec(`DELETE FROM action_items WHERE owner=(SELECT scope FROM learning_account) AND id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

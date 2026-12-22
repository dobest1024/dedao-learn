package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

// AIThreadMessage 持久化的单条 AI 对话消息。
type AIThreadMessage struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt int64  `json:"createdAt,omitempty"`
}

// AIThread AI 对话 / 问书房 / 专题研究对话线程（CONTRACT §4 ai_threads）。
type AIThread struct {
	ID           string            `json:"id"`
	Kind         string            `json:"kind"` // "brain" | "lesson" | "ebook" | "topic" | "diagnose" | 自定义
	TargetKey    string            `json:"targetKey"`
	Title        string            `json:"title"`
	Messages     []AIThreadMessage `json:"messages"`
	Citations    json.RawMessage   `json:"citations"`
	ProductEnids []string          `json:"productEnids"`
	CreatedAt    int64             `json:"createdAt"`
	UpdatedAt    int64             `json:"updatedAt"`
}

func newPrefixedID(prefix string) string {
	var b [10]byte
	_, _ = rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

func normalizeThread(t *AIThread) {
	t.Kind = strings.TrimSpace(t.Kind)
	if t.Kind == "" {
		t.Kind = "brain"
	}
	t.TargetKey = strings.TrimSpace(t.TargetKey)
	t.Title = strings.TrimSpace(t.Title)
	if t.Messages == nil {
		t.Messages = []AIThreadMessage{}
	}
	clean := make([]AIThreadMessage, 0, len(t.Messages))
	for _, m := range t.Messages {
		role := strings.TrimSpace(m.Role)
		if role != "user" && role != "assistant" && role != "system" {
			continue
		}
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		m.Role = role
		clean = append(clean, m)
	}
	t.Messages = clean
	if len(t.Citations) == 0 || !json.Valid(t.Citations) {
		t.Citations = json.RawMessage("[]")
	}
	if t.ProductEnids == nil {
		t.ProductEnids = []string{}
	}
	if t.Title == "" {
		for _, m := range t.Messages {
			if m.Role == "user" {
				t.Title = truncRunes(strings.TrimSpace(m.Content), 40)
				break
			}
		}
	}
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func threadSearchBody(t AIThread) string {
	var b strings.Builder
	for _, m := range t.Messages {
		if m.Role == "system" {
			continue
		}
		label := "问："
		if m.Role == "assistant" {
			label = "答："
		}
		b.WriteString(label)
		b.WriteString(strings.TrimSpace(m.Content))
		b.WriteString("\n")
		if b.Len() > 60000 {
			break
		}
	}
	return b.String()
}

// SaveAIThread 新建（id 为空或不存在）或按 id 覆盖更新对话线程，并同步 FTS5 search_index（doc_type='ai_thread'）。
func (d *DB) SaveAIThread(t AIThread) (AIThread, error) {
	normalizeThread(&t)
	if t.TargetKey == "" && t.Kind != "brain" {
		return AIThread{}, errors.New("targetKey 不能为空")
	}
	now := d.now().Unix()
	t.ID = strings.TrimSpace(t.ID)
	if t.ID == "" {
		t.ID = newPrefixedID("th_")
	}
	var createdAt int64
	err := d.sql.QueryRow(`SELECT created_at FROM current_ai_threads WHERE id=?`, t.ID).Scan(&createdAt)
	if errors.Is(err, sql.ErrNoRows) || createdAt == 0 {
		createdAt = now
	} else if err != nil {
		return AIThread{}, err
	}
	t.CreatedAt = createdAt
	t.UpdatedAt = now
	msgs, _ := json.Marshal(t.Messages)
	pes, _ := json.Marshal(t.ProductEnids)
	tx, err := d.sql.Begin()
	if err != nil {
		return AIThread{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO ai_threads(owner,id,kind,target_key,title,messages_json,citations_json,product_enids_json,created_at,updated_at) VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?)
ON CONFLICT(owner,id) DO UPDATE SET kind=excluded.kind, target_key=excluded.target_key, title=excluded.title, messages_json=excluded.messages_json,
 citations_json=excluded.citations_json, product_enids_json=excluded.product_enids_json, updated_at=excluded.updated_at`,
		t.ID, t.Kind, t.TargetKey, t.Title, string(msgs), string(t.Citations), string(pes), t.CreatedAt, t.UpdatedAt); err != nil {
		return AIThread{}, err
	}
	body := threadSearchBody(t)
	prod := ""
	if len(t.ProductEnids) == 1 {
		prod = t.ProductEnids[0]
	}
	if strings.TrimSpace(body) == "" {
		if err := unindexDocFast(tx, "ai_thread", t.ID); err != nil {
			return AIThread{}, err
		}
	} else if err := indexDocFast(tx, "ai_thread", t.ID, prod, t.Title, body); err != nil {
		return AIThread{}, err
	}
	if err := tx.Commit(); err != nil {
		return AIThread{}, err
	}
	return t, nil
}

// AIThreadPatch 局部更新参数（nil 表示不修改）。
type AIThreadPatch struct {
	Title        *string            `json:"title"`
	Messages     *[]AIThreadMessage `json:"messages"`
	Citations    *json.RawMessage   `json:"citations"`
	ProductEnids *[]string          `json:"productEnids"`
}

// UpdateAIThread 局部更新对话线程。
func (d *DB) UpdateAIThread(id string, p AIThreadPatch) (AIThread, error) {
	t, err := d.GetAIThread(id)
	if err != nil {
		return AIThread{}, err
	}
	if p.Title != nil {
		t.Title = *p.Title
	}
	if p.Messages != nil {
		t.Messages = *p.Messages
	}
	if p.Citations != nil {
		t.Citations = *p.Citations
	}
	if p.ProductEnids != nil {
		t.ProductEnids = *p.ProductEnids
	}
	return d.SaveAIThread(t)
}

// AppendAIThreadTurn 追加一轮问答（不存在则以给定 kind/targetKey 新建）。
func (d *DB) AppendAIThreadTurn(id, kind, targetKey, question, answer string, citations json.RawMessage, productEnids []string) (AIThread, error) {
	now := d.now().Unix()
	var t AIThread
	if strings.TrimSpace(id) != "" {
		if cur, err := d.GetAIThread(id); err == nil {
			t = cur
		} else if !errors.Is(err, ErrNotFound) {
			return AIThread{}, err
		}
	}
	if t.ID == "" {
		t = AIThread{ID: strings.TrimSpace(id), Kind: kind, TargetKey: targetKey, ProductEnids: productEnids}
	}
	if strings.TrimSpace(question) != "" {
		t.Messages = append(t.Messages, AIThreadMessage{Role: "user", Content: question, CreatedAt: now})
	}
	if strings.TrimSpace(answer) != "" {
		t.Messages = append(t.Messages, AIThreadMessage{Role: "assistant", Content: answer, CreatedAt: now})
	}
	if len(citations) > 0 && json.Valid(citations) && string(citations) != "null" {
		t.Citations = citations
	}
	if len(productEnids) > 0 {
		t.ProductEnids = productEnids
	}
	return d.SaveAIThread(t)
}

const aiThreadCols = `id,kind,target_key,title,messages_json,citations_json,product_enids_json,created_at,updated_at`

func scanAIThread(sc interface{ Scan(...any) error }) (AIThread, error) {
	var t AIThread
	var msgs, cits, pes string
	if err := sc.Scan(&t.ID, &t.Kind, &t.TargetKey, &t.Title, &msgs, &cits, &pes, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return AIThread{}, err
	}
	_ = json.Unmarshal([]byte(msgs), &t.Messages)
	if json.Valid([]byte(cits)) {
		t.Citations = json.RawMessage(cits)
	}
	_ = json.Unmarshal([]byte(pes), &t.ProductEnids)
	normalizeThread(&t)
	return t, nil
}

// GetAIThread 读取单个对话线程。
func (d *DB) GetAIThread(id string) (AIThread, error) {
	t, err := scanAIThread(d.sql.QueryRow(`SELECT `+aiThreadCols+` FROM current_ai_threads WHERE id=?`, strings.TrimSpace(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return AIThread{}, ErrNotFound
	}
	return t, err
}

// ListAIThreads 按 kind / targetKey 过滤列出对话线程（新到旧）。
func (d *DB) ListAIThreads(kind, targetKey string, limit int) ([]AIThread, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	var conds []string
	var args []any
	if k := strings.TrimSpace(kind); k != "" {
		conds = append(conds, "kind=?")
		args = append(args, k)
	}
	if tk := strings.TrimSpace(targetKey); tk != "" {
		conds = append(conds, "target_key=?")
		args = append(args, tk)
	}
	q := `SELECT ` + aiThreadCols + ` FROM current_ai_threads`
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	q += " ORDER BY updated_at DESC LIMIT ?"
	args = append(args, limit)
	rows, err := d.sql.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIThread{}
	for rows.Next() {
		t, err := scanAIThread(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteAIThread 删除对话线程并清理全文索引。
func (d *DB) DeleteAIThread(id string) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`DELETE FROM ai_threads WHERE owner=(SELECT scope FROM learning_account) AND id=?`, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := unindexDocFast(tx, "ai_thread", strings.TrimSpace(id)); err != nil {
		return err
	}
	return tx.Commit()
}

package db

import (
	"database/sql"
	"errors"
	"strings"
)

// ───── 个人思维模型库 ─────

// MentalModel 个人思维模型卡。
type MentalModel struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Category           string `json:"category"`
	Summary            string `json:"summary"`
	Boundaries         string `json:"boundaries"`
	Pitfalls           string `json:"pitfalls"`
	MyCases            string `json:"myCases"`
	SourceProductEnid  string `json:"sourceProductEnid"`
	SourceProductTitle string `json:"sourceProductTitle"`
	SourceLessonKind   string `json:"sourceLessonKind"`
	SourceLessonEnid   string `json:"sourceLessonEnid"`
	SourceLessonTitle  string `json:"sourceLessonTitle"`
	Author             string `json:"author"`
	UseCount           int    `json:"useCount"`
	CreatedAt          int64  `json:"createdAt"`
	UpdatedAt          int64  `json:"updatedAt"`
}

// MentalModelPatch 思维模型局部更新。
type MentalModelPatch struct {
	Name               *string `json:"name"`
	Category           *string `json:"category"`
	Summary            *string `json:"summary"`
	Boundaries         *string `json:"boundaries"`
	Pitfalls           *string `json:"pitfalls"`
	MyCases            *string `json:"myCases"`
	SourceProductEnid  *string `json:"sourceProductEnid"`
	SourceProductTitle *string `json:"sourceProductTitle"`
	SourceLessonKind   *string `json:"sourceLessonKind"`
	SourceLessonEnid   *string `json:"sourceLessonEnid"`
	SourceLessonTitle  *string `json:"sourceLessonTitle"`
	Author             *string `json:"author"`
}

const mentalModelCols = `id,name,category,summary,boundaries,pitfalls,my_cases,source_product_enid,source_product_title,source_lesson_kind,source_lesson_enid,source_lesson_title,author,use_count,created_at,updated_at`

func scanMentalModel(sc interface{ Scan(...any) error }) (MentalModel, error) {
	var m MentalModel
	err := sc.Scan(&m.ID, &m.Name, &m.Category, &m.Summary, &m.Boundaries, &m.Pitfalls, &m.MyCases,
		&m.SourceProductEnid, &m.SourceProductTitle, &m.SourceLessonKind, &m.SourceLessonEnid, &m.SourceLessonTitle,
		&m.Author, &m.UseCount, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

func trimModel(m *MentalModel) {
	m.Name = truncRunes(strings.TrimSpace(m.Name), 80)
	m.Category = truncRunes(strings.TrimSpace(m.Category), 40)
	m.Summary = strings.TrimSpace(m.Summary)
	m.Boundaries = strings.TrimSpace(m.Boundaries)
	m.Pitfalls = strings.TrimSpace(m.Pitfalls)
	m.MyCases = strings.TrimSpace(m.MyCases)
	m.SourceProductEnid = strings.TrimSpace(m.SourceProductEnid)
	m.SourceProductTitle = strings.TrimSpace(m.SourceProductTitle)
	m.SourceLessonKind = strings.TrimSpace(m.SourceLessonKind)
	m.SourceLessonEnid = strings.TrimSpace(m.SourceLessonEnid)
	m.SourceLessonTitle = strings.TrimSpace(m.SourceLessonTitle)
	m.Author = strings.TrimSpace(m.Author)
}

// MentalModelSearchText 用于全文索引 / 向量化的模型文本。
func MentalModelSearchText(m MentalModel) string {
	parts := []string{m.Name, m.Category, m.Summary}
	if m.Boundaries != "" {
		parts = append(parts, "适用边界："+m.Boundaries)
	}
	if m.Pitfalls != "" {
		parts = append(parts, "常见误区："+m.Pitfalls)
	}
	if m.MyCases != "" {
		parts = append(parts, "我的案例："+m.MyCases)
	}
	if m.SourceProductTitle != "" {
		parts = append(parts, "来源："+m.SourceProductTitle+" "+m.SourceLessonTitle)
	}
	return strings.Join(parts, "\n")
}

func (d *DB) writeMentalModel(m MentalModel, insert bool) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if insert {
		_, err = tx.Exec(`INSERT INTO mental_models(owner,`+mentalModelCols+`) VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			m.ID, m.Name, m.Category, m.Summary, m.Boundaries, m.Pitfalls, m.MyCases, m.SourceProductEnid, m.SourceProductTitle,
			m.SourceLessonKind, m.SourceLessonEnid, m.SourceLessonTitle, m.Author, m.UseCount, m.CreatedAt, m.UpdatedAt)
	} else {
		_, err = tx.Exec(`UPDATE mental_models SET name=?,category=?,summary=?,boundaries=?,pitfalls=?,my_cases=?,source_product_enid=?,source_product_title=?,
source_lesson_kind=?,source_lesson_enid=?,source_lesson_title=?,author=?,updated_at=? WHERE owner=(SELECT scope FROM learning_account) AND id=?`,
			m.Name, m.Category, m.Summary, m.Boundaries, m.Pitfalls, m.MyCases, m.SourceProductEnid, m.SourceProductTitle,
			m.SourceLessonKind, m.SourceLessonEnid, m.SourceLessonTitle, m.Author, m.UpdatedAt, m.ID)
	}
	if err != nil {
		return err
	}
	if err := indexDocFast(tx, "mental_model", m.ID, m.SourceProductEnid, m.Name, MentalModelSearchText(m)); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateMentalModel 新建思维模型（同名模型存在时合并为更新，避免重复入库）。
func (d *DB) CreateMentalModel(m MentalModel) (MentalModel, error) {
	trimModel(&m)
	if m.Name == "" {
		return MentalModel{}, errors.New("模型名称不能为空")
	}
	var existingID string
	if err := d.sql.QueryRow(`SELECT id FROM current_mental_models WHERE name=? COLLATE NOCASE LIMIT 1`, m.Name).Scan(&existingID); err == nil && existingID != "" {
		cur, err := d.GetMentalModel(existingID)
		if err != nil {
			return MentalModel{}, err
		}
		mergeField := func(dst *string, src string) {
			if strings.TrimSpace(*dst) == "" {
				*dst = src
			}
		}
		mergeField(&cur.Category, m.Category)
		mergeField(&cur.Summary, m.Summary)
		mergeField(&cur.Boundaries, m.Boundaries)
		mergeField(&cur.Pitfalls, m.Pitfalls)
		mergeField(&cur.SourceProductEnid, m.SourceProductEnid)
		mergeField(&cur.SourceProductTitle, m.SourceProductTitle)
		mergeField(&cur.SourceLessonKind, m.SourceLessonKind)
		mergeField(&cur.SourceLessonEnid, m.SourceLessonEnid)
		mergeField(&cur.SourceLessonTitle, m.SourceLessonTitle)
		mergeField(&cur.Author, m.Author)
		if m.MyCases != "" && !strings.Contains(cur.MyCases, m.MyCases) {
			cur.MyCases = strings.TrimSpace(cur.MyCases + "\n" + m.MyCases)
		}
		cur.UpdatedAt = d.now().Unix()
		if err := d.writeMentalModel(cur, false); err != nil {
			return MentalModel{}, err
		}
		return d.GetMentalModel(cur.ID)
	}
	now := d.now().Unix()
	m.ID = newPrefixedID("mm_")
	m.UseCount = 0
	m.CreatedAt = now
	m.UpdatedAt = now
	if err := d.writeMentalModel(m, true); err != nil {
		return MentalModel{}, err
	}
	return m, nil
}

// GetMentalModel 读取思维模型。
func (d *DB) GetMentalModel(id string) (MentalModel, error) {
	m, err := scanMentalModel(d.sql.QueryRow(`SELECT `+mentalModelCols+` FROM current_mental_models WHERE id=?`, strings.TrimSpace(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return MentalModel{}, ErrNotFound
	}
	return m, err
}

// ListMentalModels 按关键词 / 分类过滤列出思维模型（常用优先，再按更新时间）。
func (d *DB) ListMentalModels(q, category string) ([]MentalModel, error) {
	var conds []string
	var args []any
	if c := strings.TrimSpace(category); c != "" {
		conds = append(conds, "category=?")
		args = append(args, c)
	}
	for _, term := range strings.Fields(strings.TrimSpace(q)) {
		pat := "%" + escapeLike(term) + "%"
		conds = append(conds, `(name LIKE ? ESCAPE '\' OR summary LIKE ? ESCAPE '\' OR boundaries LIKE ? ESCAPE '\' OR pitfalls LIKE ? ESCAPE '\' OR my_cases LIKE ? ESCAPE '\' OR category LIKE ? ESCAPE '\' OR source_product_title LIKE ? ESCAPE '\')`)
		for i := 0; i < 7; i++ {
			args = append(args, pat)
		}
	}
	query := `SELECT ` + mentalModelCols + ` FROM current_mental_models`
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY use_count DESC, updated_at DESC LIMIT 1000"
	rows, err := d.sql.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MentalModel{}
	for rows.Next() {
		m, err := scanMentalModel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListMentalModelCategories 已有分类（去重）。
func (d *DB) ListMentalModelCategories() []string {
	rows, err := d.sql.Query(`SELECT category FROM current_mental_models WHERE TRIM(category)<>'' GROUP BY category ORDER BY COUNT(1) DESC, category ASC`)
	if err != nil {
		return []string{}
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var c string
		if rows.Scan(&c) == nil {
			out = append(out, c)
		}
	}
	return out
}

// UpdateMentalModel 局部更新思维模型。
func (d *DB) UpdateMentalModel(id string, p MentalModelPatch) (MentalModel, error) {
	m, err := d.GetMentalModel(id)
	if err != nil {
		return MentalModel{}, err
	}
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = *src
		}
	}
	set(&m.Name, p.Name)
	set(&m.Category, p.Category)
	set(&m.Summary, p.Summary)
	set(&m.Boundaries, p.Boundaries)
	set(&m.Pitfalls, p.Pitfalls)
	set(&m.MyCases, p.MyCases)
	set(&m.SourceProductEnid, p.SourceProductEnid)
	set(&m.SourceProductTitle, p.SourceProductTitle)
	set(&m.SourceLessonKind, p.SourceLessonKind)
	set(&m.SourceLessonEnid, p.SourceLessonEnid)
	set(&m.SourceLessonTitle, p.SourceLessonTitle)
	set(&m.Author, p.Author)
	trimModel(&m)
	if m.Name == "" {
		return MentalModel{}, errors.New("模型名称不能为空")
	}
	m.UpdatedAt = d.now().Unix()
	if err := d.writeMentalModel(m, false); err != nil {
		return MentalModel{}, err
	}
	return d.GetMentalModel(id)
}

// DeleteMentalModel 删除思维模型。
func (d *DB) DeleteMentalModel(id string) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`DELETE FROM mental_models WHERE owner=(SELECT scope FROM learning_account) AND id=?`, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := unindexDocFast(tx, "mental_model", strings.TrimSpace(id)); err != nil {
		return err
	}
	_, _ = tx.Exec(`DELETE FROM doc_embeddings WHERE owner=(SELECT scope FROM learning_account) AND doc_key=?`, "mental_model:"+strings.TrimSpace(id))
	return tx.Commit()
}

// IncrementMentalModelUse 将所用模型 use_count + 1。
func (d *DB) IncrementMentalModelUse(ids []string) error {
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			continue
		}
		if _, err := d.sql.Exec(`UPDATE mental_models SET use_count=use_count+1 WHERE owner=(SELECT scope FROM learning_account) AND id=?`, strings.TrimSpace(id)); err != nil {
			return err
		}
	}
	return nil
}

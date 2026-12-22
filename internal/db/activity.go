package db

import (
	"database/sql"
	"errors"
	"strings"
)

// ActivityRecord 持久化在 activity_history 表中的后台任务与活动日志。
type ActivityRecord struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Summary     string `json:"summary"`
	TargetKey   string `json:"targetKey,omitempty"`
	ProductEnid string `json:"productEnid,omitempty"`
	LessonKind  string `json:"lessonKind,omitempty"`
	LessonEnid  string `json:"lessonEnid,omitempty"`
	AssetURL    string `json:"assetUrl,omitempty"`
	SizeBytes   int64  `json:"sizeBytes"`
	ErrorMsg    string `json:"errorMsg,omitempty"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

// UpsertActivity 写入或更新一条活动历史记录。
func (d *DB) UpsertActivity(rec ActivityRecord) error {
	rec.ID = strings.TrimSpace(rec.ID)
	if rec.ID == "" {
		return errors.New("activity id is required")
	}
	now := d.now().Unix()
	if rec.CreatedAt <= 0 {
		rec.CreatedAt = now
	}
	if rec.UpdatedAt <= 0 {
		rec.UpdatedAt = now
	}
	if strings.TrimSpace(rec.Status) == "" {
		rec.Status = "queued"
	}
	_, err := d.sql.Exec(`INSERT INTO activity_history(
	owner, id, kind, title, status, summary, target_key, product_enid, lesson_kind, lesson_enid,
	asset_url, size_bytes, error_msg, created_at, updated_at
) VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(owner, id) DO UPDATE SET
	kind=excluded.kind,
	title=excluded.title,
	status=excluded.status,
	summary=excluded.summary,
	target_key=excluded.target_key,
	product_enid=excluded.product_enid,
	lesson_kind=excluded.lesson_kind,
	lesson_enid=excluded.lesson_enid,
	asset_url=excluded.asset_url,
	size_bytes=excluded.size_bytes,
	error_msg=excluded.error_msg,
	updated_at=excluded.updated_at`,
		rec.ID, rec.Kind, rec.Title, rec.Status, rec.Summary, rec.TargetKey,
		rec.ProductEnid, rec.LessonKind, rec.LessonEnid, rec.AssetURL,
		rec.SizeBytes, rec.ErrorMsg, rec.CreatedAt, rec.UpdatedAt,
	)
	return err
}

// ListActivities 按更新时间倒序列出活动历史记录。
func (d *DB) ListActivities(limit int) ([]ActivityRecord, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := d.sql.Query(`SELECT id, kind, title, status, summary, target_key, product_enid,
	lesson_kind, lesson_enid, asset_url, size_bytes, error_msg, created_at, updated_at
FROM current_activity_history
ORDER BY updated_at DESC, created_at DESC, id DESC
LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ActivityRecord{}
	for rows.Next() {
		var r ActivityRecord
		if err := rows.Scan(
			&r.ID, &r.Kind, &r.Title, &r.Status, &r.Summary, &r.TargetKey, &r.ProductEnid,
			&r.LessonKind, &r.LessonEnid, &r.AssetURL, &r.SizeBytes, &r.ErrorMsg,
			&r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeleteActivity 按 ID 删除单条活动历史记录，返回是否实际删除了记录。
func (d *DB) DeleteActivity(id string) (bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return false, nil
	}
	res, err := d.sql.Exec(`DELETE FROM activity_history WHERE owner=(SELECT scope FROM learning_account) AND id=?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ClearFinishedActivities 清空已完成、失败、取消或跳过的活动历史记录（保留进行中任务）。
func (d *DB) ClearFinishedActivities() (int64, error) {
	res, err := d.sql.Exec(`DELETE FROM activity_history WHERE owner=(SELECT scope FROM learning_account) AND lower(status) IN ('done','completed','error','failed','cancelled','canceled','skipped')`)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// EntityCacheRow 表示 entity_cache 表中的单条记录。
type EntityCacheRow struct {
	Namespace string
	CacheKey  string
	Payload   string
	AuthState int
	UpdatedAt int64
}

// ListEntityCacheByNamespace 列出指定命名空间下最近的实体缓存记录。
func (d *DB) ListEntityCacheByNamespace(namespace string, limit int) ([]EntityCacheRow, error) {
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	rows, err := d.sql.Query(
		`SELECT namespace, cache_key, payload, auth_state, updated_at FROM entity_cache WHERE namespace=? ORDER BY updated_at DESC LIMIT ?`,
		namespace, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EntityCacheRow{}
	for rows.Next() {
		var r EntityCacheRow
		if err := rows.Scan(&r.Namespace, &r.CacheKey, &r.Payload, &r.AuthState, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DBHealthStats 本地知识库体检统计（零隐私字段，仅可读性与行数计数）。
type DBHealthStats struct {
	Readable          bool
	JournalMode       string
	Products          int
	Articles          int
	Highlights        int
	ReviewCards       int
	ActionItems       int
	StudyTopics       int
	MentalModels      int
	AIThreads         int
	DocEmbeddings     int
	EbookChapterTexts int
	ActivityHistory   int
}

// HealthStats 检查 SQLite 数据库可读性与核心表计数。
func (d *DB) HealthStats() (DBHealthStats, error) {
	var st DBHealthStats
	var one int
	if err := d.sql.QueryRow(`SELECT 1`).Scan(&one); err != nil {
		return st, err
	}
	st.Readable = one == 1
	_ = d.sql.QueryRow(`PRAGMA journal_mode`).Scan(&st.JournalMode)

	countTable := func(table string) int {
		var n int
		err := d.sql.QueryRow(`SELECT COUNT(1) FROM ` + table).Scan(&n)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0
		}
		return n
	}
	st.Products = countTable("products")
	st.Articles = countTable("articles")
	st.Highlights = countTable("current_highlights")
	st.ReviewCards = countTable("current_review_cards")
	st.ActionItems = countTable("current_action_items")
	st.StudyTopics = countTable("current_study_topics")
	st.MentalModels = countTable("current_mental_models")
	st.AIThreads = countTable("current_ai_threads")
	st.DocEmbeddings = countTable("doc_embeddings WHERE owner='' OR owner=(SELECT scope FROM learning_account)")
	st.EbookChapterTexts = countTable("ebook_chapter_texts")
	st.ActivityHistory = countTable("current_activity_history")
	return st, nil
}

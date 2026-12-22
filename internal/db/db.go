// Package db 是细品得到的本地知识库：SQLite（WAL + FTS5 trigram）。
package db

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dedao-learn/internal/sysutil"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

// ErrNotFound 表示记录不存在。
var ErrNotFound = errors.New("not found")

// ErrInvalidInput 表示请求参数或数据格式不合法。
var ErrInvalidInput = errors.New("invalid input")

// DB 封装 *sql.DB。
type DB struct {
	sql   *sql.DB
	nowMu sync.RWMutex
	nowFn func() time.Time
}

// Open 打开（或创建）dir/learn.db 并执行迁移。
func Open(dir string) (*DB, error) {
	return OpenFile(filepath.Join(dir, "learn.db"))
}

// OpenFile 打开指定路径的数据库文件。
func OpenFile(path string) (*DB, error) {
	dsn := sysutil.SQLiteFileDSN(path, "_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)")
	s, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	s.SetMaxOpenConns(8)
	d := &DB{sql: s, nowFn: time.Now}
	if err := d.migrate(); err != nil {
		s.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return d, nil
}

// Close 关闭数据库。
func (d *DB) Close() error { return d.sql.Close() }

// SetClock 仅供测试注入时间。
func (d *DB) SetClock(f func() time.Time) {
	if f == nil {
		f = time.Now
	}
	d.nowMu.Lock()
	d.nowFn = f
	d.nowMu.Unlock()
}

func (d *DB) now() time.Time {
	d.nowMu.RLock()
	fn := d.nowFn
	d.nowMu.RUnlock()
	if fn == nil {
		return time.Now()
	}
	return fn()
}

// Now 返回数据库当前时钟（支持测试通过 SetClock 注入）。
func (d *DB) Now() time.Time { return d.now() }

func tableNeedsCompositeOwnerPK(tx *sql.Tx, table string) (exists bool, needsRebuild bool, err error) {
	rows, err := tx.Query(`SELECT name, pk FROM pragma_table_info('` + table + `')`)
	if err != nil {
		return false, false, err
	}
	defer rows.Close()
	hasOwner := false
	pkCount := 0
	for rows.Next() {
		var name string
		var pk int
		if err := rows.Scan(&name, &pk); err != nil {
			return false, false, err
		}
		exists = true
		if name == "owner" {
			hasOwner = true
		}
		if pk > 0 {
			pkCount++
		}
	}
	if err := rows.Err(); err != nil {
		return false, false, err
	}
	if !exists {
		return false, false, nil
	}
	return true, !hasOwner || pkCount == 1, nil
}

func tableColumns(tx *sql.Tx, table string) (map[string]bool, []string, error) {
	rows, err := tx.Query(`SELECT name FROM pragma_table_info('` + table + `')`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	m := map[string]bool{}
	var ordered []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, nil, err
		}
		m[name] = true
		ordered = append(ordered, name)
	}
	return m, ordered, rows.Err()
}

func indexHasOwnerFirst(tx *sql.Tx, idxName string) (bool, error) {
	var firstCol string
	err := tx.QueryRow(`SELECT name FROM pragma_index_info('` + idxName + `') WHERE seqno=0`).Scan(&firstCol)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil // index doesn't exist yet
	}
	if err != nil {
		return false, err
	}
	return firstCol == "owner", nil
}

func (d *DB) migrate() error {
	ctx := context.Background()
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 需要升级为 (owner, id) / (owner, doc_key) 复合主键的表及关联旧索引。
	type rebuildSpec struct {
		table   string
		indexes []string
	}
	specs := []rebuildSpec{
		{"highlights", []string{"idx_highlights_created", "idx_highlights_lesson", "idx_highlights_product"}},
		{"action_items", []string{"idx_action_items_status", "idx_action_items_product"}},
		{"review_cards", []string{"idx_review_cards_due", "idx_review_cards_product"}},
		{"study_topics", nil},
		{"study_topic_sources", []string{"idx_study_topic_sources_topic"}},
		{"mental_models", []string{"idx_mental_models_category"}},
		{"ai_threads", []string{"idx_ai_threads_target"}},
		{"activity_history", []string{"idx_activity_history_updated"}},
		{"doc_embeddings", []string{"idx_doc_embeddings_model"}},
	}

	var rebuilt []string
	oldHasOwner := map[string]bool{}
	for _, sp := range specs {
		exists, needsRebuild, err := tableNeedsCompositeOwnerPK(tx, sp.table)
		if err != nil {
			return err
		}
		if !exists || !needsRebuild {
			continue
		}
		cols, _, err := tableColumns(tx, sp.table)
		if err != nil {
			return err
		}
		oldHasOwner[sp.table] = cols["owner"]
		oldName := "old_" + sp.table
		if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS `+oldName); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DROP VIEW IF EXISTS current_`+sp.table); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `ALTER TABLE `+sp.table+` RENAME TO `+oldName); err != nil {
			return fmt.Errorf("rename %s: %w", sp.table, err)
		}
		for _, idx := range sp.indexes {
			if _, err := tx.ExecContext(ctx, `DROP INDEX IF EXISTS `+idx); err != nil {
				return err
			}
		}
		rebuilt = append(rebuilt, sp.table)
	}

	// 检查已有索引是否缺少 owner 前缀（如 study_pulses）。
	for _, idx := range []string{
		"idx_highlights_created", "idx_highlights_lesson", "idx_highlights_product",
		"idx_action_items_status", "idx_action_items_product",
		"idx_review_cards_due", "idx_review_cards_product",
		"idx_study_topic_sources_topic", "idx_mental_models_category",
		"idx_ai_threads_target", "idx_activity_history_updated",
		"idx_doc_embeddings_model",
		"idx_pulses_day", "idx_pulse_product_lesson",
	} {
		ok, err := indexHasOwnerFirst(tx, idx)
		if err != nil {
			return err
		}
		if !ok {
			if _, err := tx.ExecContext(ctx, `DROP INDEX IF EXISTS `+idx); err != nil {
				return err
			}
		}
	}

	// 增量幂等列迁移（必须在执行 schemaSQL 创建带 owner 的索引前补齐 study_pulses.owner）
	var hasPulses bool
	if cols, _, err := tableColumns(tx, "study_pulses"); err == nil && len(cols) > 0 {
		hasPulses = true
		if !cols["owner"] {
			if _, err := tx.ExecContext(ctx, `ALTER TABLE study_pulses ADD COLUMN owner TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
		}
	}
	_ = hasPulses

	for _, stmt := range splitSQL(schemaSQL) {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("%w: %s", err, firstLine(stmt))
		}
	}

	// 将已重命名的旧表数据按显式列名安全迁入新表（兼容缺列老库）。
	for _, table := range rebuilt {
		oldName := "old_" + table
		oldCols, _, err := tableColumns(tx, oldName)
		if err != nil {
			return err
		}
		_, newCols, err := tableColumns(tx, table)
		if err != nil {
			return err
		}
		var dstCols, srcExprs []string
		for _, col := range newCols {
			if col == "owner" {
				dstCols = append(dstCols, "owner")
				if oldHasOwner[table] {
					srcExprs = append(srcExprs, "COALESCE(owner,'')")
				} else {
					srcExprs = append(srcExprs, "''")
				}
				continue
			}
			if oldCols[col] {
				dstCols = append(dstCols, col)
				srcExprs = append(srcExprs, col)
			}
		}
		insertSQL := fmt.Sprintf(`INSERT OR IGNORE INTO %s(%s) SELECT %s FROM %s`,
			table, strings.Join(dstCols, ","), strings.Join(srcExprs, ","), oldName)
		if _, err := tx.ExecContext(ctx, insertSQL); err != nil {
			return fmt.Errorf("copy %s: %w", table, err)
		}
		if _, err := tx.ExecContext(ctx, `DROP TABLE `+oldName); err != nil {
			return fmt.Errorf("drop %s: %w", oldName, err)
		}
	}

	// 增量幂等列迁移（兼容旧版 learn.db）
	for _, alter := range []string{
		`ALTER TABLE highlights ADD COLUMN owner TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE action_items ADD COLUMN owner TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE study_pulses ADD COLUMN owner TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE highlights ADD COLUMN metadata TEXT NOT NULL DEFAULT '{}'`,
		`ALTER TABLE products ADD COLUMN in_library INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE products ADD COLUMN course_synced_at INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE articles ADD COLUMN is_free_try INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE ebook_chunks ADD COLUMN page_count INTEGER NOT NULL DEFAULT -1`,
		`ALTER TABLE ebook_chunks ADD COLUMN next_idx INTEGER NOT NULL DEFAULT -1`,
		`ALTER TABLE ebook_chunks ADD COLUMN is_end INTEGER NOT NULL DEFAULT -1`,
		`ALTER TABLE account_product_progress ADD COLUMN is_pinned INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE account_product_progress ADD COLUMN custom_group TEXT NOT NULL DEFAULT ''`,
		`CREATE INDEX IF NOT EXISTS idx_ebook_chunks_book_layout ON ebook_chunks(enid, layout)`,
		`CREATE INDEX IF NOT EXISTS idx_products_alias ON products(alias_id)`,
		`CREATE INDEX IF NOT EXISTS idx_articles_alias ON articles(audio_alias_id)`,
		`CREATE TABLE IF NOT EXISTS entity_cache (namespace TEXT NOT NULL, cache_key TEXT NOT NULL, payload TEXT NOT NULL, auth_state INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL, PRIMARY KEY (namespace, cache_key))`,
		`CREATE INDEX IF NOT EXISTS idx_entity_cache_ns ON entity_cache(namespace, updated_at)`,
	} {
		if _, err := tx.ExecContext(ctx, alter); err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return fmt.Errorf("%w: %s", err, alter)
		}
	}

	for _, table := range []string{
		"highlights",
		"review_cards",
		"action_items",
		"study_pulses",
		"study_topics",
		"study_topic_sources",
		"mental_models",
		"ai_threads",
		"activity_history",
	} {
		if _, err = tx.ExecContext(ctx, `DROP VIEW IF EXISTS current_`+table); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `CREATE VIEW current_`+table+` AS SELECT rowid AS local_row, * FROM `+table+` WHERE owner=(SELECT scope FROM learning_account)`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) LearningScope() (string, error) {
	var scope string
	err := d.sql.QueryRow(`SELECT scope FROM learning_account`).Scan(&scope)
	return scope, err
}

func splitSQL(s string) []string {
	var out []string
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "--") {
			continue
		}
		lines = append(lines, l)
	}
	for _, part := range strings.Split(strings.Join(lines, "\n"), ";") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i > 0 {
		return s[:i]
	}
	return s
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---------- settings ----------

// GetSetting 读取设置，不存在返回 ""。
func (d *DB) GetSetting(key string) (string, error) {
	var v string
	err := d.sql.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSetting 写入设置。
func (d *DB) SetSetting(key, value string) error {
	_, err := d.sql.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// ---------- ai cache ----------

// GetAICache 读取 AI 缓存。
func (d *DB) GetAICache(key string) (string, bool, error) {
	var v string
	err := d.sql.QueryRow(`SELECT content FROM ai_cache WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// SetAICache 写入 AI 缓存。
func (d *DB) SetAICache(key, content string) error {
	_, err := d.sql.Exec(`INSERT INTO ai_cache(key,content,created_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET content=excluded.content, created_at=excluded.created_at`, key, content, d.now().Unix())
	return err
}

// ---------- ebook chunks ----------

// EbookChunkMeta 电子书已缓存分片的轻量元数据（不读取大体量 SVG 文本）。
type EbookChunkMeta struct {
	ChapterID string
	Index     int
	PageCount int
	NextIndex int
	IsEnd     bool
}

func extractEbookChunkMeta(idx int, data string) (pageCount, nextIdx, isEndInt int) {
	var raw struct {
		Pages     []json.RawMessage `json:"pages"`
		IsEnd     bool              `json:"isEnd"`
		NextIndex int               `json:"nextIndex"`
	}
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		return -1, -1, -1
	}
	pageCount = len(raw.Pages)
	nextIdx = raw.NextIndex
	if nextIdx <= idx {
		nextIdx = idx + pageCount
	}
	isEndInt = b2i(raw.IsEnd || pageCount == 0)
	return pageCount, nextIdx, isEndInt
}

// GetEbookChunk 读取电子书分片缓存（JSON）。
func (d *DB) GetEbookChunk(enid, chapterID string, idx int, layout string) (string, bool, error) {
	var v string
	err := d.sql.QueryRow(`SELECT data FROM ebook_chunks WHERE enid=? AND chapter_id=? AND idx=? AND layout=?`, enid, chapterID, idx, layout).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// GetAnyEbookChunk 离线/未登录回退：不限版式返回该章该页码最新缓存分片。
func (d *DB) GetAnyEbookChunk(enid, chapterID string, idx int) (string, bool, error) {
	var v string
	err := d.sql.QueryRow(`SELECT data FROM ebook_chunks WHERE enid=? AND chapter_id=? AND idx=? ORDER BY created_at DESC LIMIT 1`, enid, chapterID, idx).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// PutEbookChunk 写入电子书分片缓存（同时提取轻量分页链元数据供后台 0ms 跳章使用）。
func (d *DB) PutEbookChunk(enid, chapterID string, idx int, layout, data string) error {
	pc, ni, ie := extractEbookChunkMeta(idx, data)
	_, err := d.sql.Exec(`INSERT INTO ebook_chunks(enid,chapter_id,idx,layout,data,page_count,next_idx,is_end,created_at) VALUES(?,?,?,?,?,?,?,?,?)
ON CONFLICT(enid,chapter_id,idx,layout) DO UPDATE SET data=excluded.data, page_count=excluded.page_count, next_idx=excluded.next_idx, is_end=excluded.is_end, created_at=excluded.created_at`,
		enid, chapterID, idx, layout, data, pc, ni, ie, d.now().Unix())
	if err != nil {
		return err
	}
	// 电子书全文入脑：合并该章已缓存分片纯文本，写入 ebook_chapter_texts + FTS5（失败不影响分片缓存）
	_ = d.rebuildEbookChapterText(enid, chapterID, layout)
	return nil
}

// ListEbookChunkMetas 列出某本书在特定版式下已缓存的全部分片链元数据（零 SVG 内存开销）。
func (d *DB) ListEbookChunkMetas(enid, layout string) ([]EbookChunkMeta, error) {
	rows, err := d.sql.Query(`SELECT chapter_id, idx, page_count, next_idx, is_end,
CASE WHEN page_count < 0 THEN data ELSE '' END
FROM ebook_chunks
WHERE enid=? AND layout=?
ORDER BY chapter_id ASC, idx ASC`, enid, layout)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EbookChunkMeta
	for rows.Next() {
		var m EbookChunkMeta
		var pc, ni, ie int
		var legacyData string
		if err := rows.Scan(&m.ChapterID, &m.Index, &pc, &ni, &ie, &legacyData); err != nil {
			return nil, err
		}
		if pc < 0 && legacyData != "" {
			pc, ni, ie = extractEbookChunkMeta(m.Index, legacyData)
		}
		if pc < 0 {
			pc = 0
		}
		if ni <= m.Index {
			ni = m.Index + pc
		}
		m.PageCount = pc
		m.NextIndex = ni
		m.IsEnd = ie == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

// ---------- downloads ----------

// Download 离线下载任务。
type Download struct {
	Kind      string `json:"kind"`
	Enid      string `json:"enid"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	Path      string `json:"-"`
	UpdatedAt int64  `json:"updatedAt"`
}

// PutDownload 插入或更新下载任务。
func (d *DB) PutDownload(t Download) error {
	_, err := d.sql.Exec(`INSERT INTO downloads(kind,enid,title,status,error,path,updated_at) VALUES(?,?,?,?,?,?,?)
ON CONFLICT(kind,enid) DO UPDATE SET title=excluded.title, status=excluded.status, error=excluded.error, path=excluded.path, updated_at=excluded.updated_at`,
		t.Kind, t.Enid, t.Title, t.Status, t.Error, t.Path, d.now().Unix())
	return err
}

// ListDownloads 列出下载任务（新到旧）。
func (d *DB) ListDownloads() ([]Download, error) {
	rows, err := d.sql.Query(`SELECT kind,enid,title,status,error,path,updated_at FROM downloads ORDER BY updated_at DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Download{}
	for rows.Next() {
		var t Download
		if err := rows.Scan(&t.Kind, &t.Enid, &t.Title, &t.Status, &t.Error, &t.Path, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ResetRunningDownloads 把上次进程遗留的 queued/running 标记为 error。
func (d *DB) ResetRunningDownloads() error {
	_, err := d.sql.Exec(`UPDATE downloads SET status='error', error='应用重启，任务中断' WHERE status IN ('queued','running')`)
	return err
}

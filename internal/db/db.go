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

func (d *DB) migrate() error {
	ctx := context.Background()
	for _, stmt := range splitSQL(schemaSQL) {
		if _, err := d.sql.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("%w: %s", err, firstLine(stmt))
		}
	}
	// 增量幂等列迁移（兼容旧版 learn.db）
	for _, alter := range []string{
		`ALTER TABLE highlights ADD COLUMN metadata TEXT NOT NULL DEFAULT '{}'`,
		`ALTER TABLE products ADD COLUMN in_library INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE products ADD COLUMN course_synced_at INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE articles ADD COLUMN is_free_try INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE ebook_chunks ADD COLUMN page_count INTEGER NOT NULL DEFAULT -1`,
		`ALTER TABLE ebook_chunks ADD COLUMN next_idx INTEGER NOT NULL DEFAULT -1`,
		`ALTER TABLE ebook_chunks ADD COLUMN is_end INTEGER NOT NULL DEFAULT -1`,
		`CREATE INDEX IF NOT EXISTS idx_ebook_chunks_book_layout ON ebook_chunks(enid, layout)`,
		`CREATE INDEX IF NOT EXISTS idx_products_alias ON products(alias_id)`,
		`CREATE INDEX IF NOT EXISTS idx_articles_alias ON articles(audio_alias_id)`,
		`CREATE TABLE IF NOT EXISTS entity_cache (namespace TEXT NOT NULL, cache_key TEXT NOT NULL, payload TEXT NOT NULL, auth_state INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL, PRIMARY KEY (namespace, cache_key))`,
		`CREATE INDEX IF NOT EXISTS idx_entity_cache_ns ON entity_cache(namespace, updated_at)`,
		`CREATE TABLE IF NOT EXISTS review_cards (id TEXT PRIMARY KEY, source_type TEXT NOT NULL DEFAULT 'highlight', source_id TEXT UNIQUE, product_enid TEXT NOT NULL DEFAULT '', product_title TEXT NOT NULL DEFAULT '', lesson_kind TEXT NOT NULL DEFAULT 'course', lesson_enid TEXT NOT NULL DEFAULT '', lesson_title TEXT NOT NULL DEFAULT '', author TEXT NOT NULL DEFAULT '', block_index INTEGER NOT NULL DEFAULT 0, audio_time REAL NOT NULL DEFAULT -1, front TEXT NOT NULL DEFAULT '', back TEXT NOT NULL DEFAULT '', stability REAL NOT NULL DEFAULT 0, difficulty REAL NOT NULL DEFAULT 5, reps INTEGER NOT NULL DEFAULT 0, lapses INTEGER NOT NULL DEFAULT 0, state INTEGER NOT NULL DEFAULT 0, due_at INTEGER NOT NULL, last_review_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS idx_review_cards_due ON review_cards(due_at, state)`,
		`CREATE INDEX IF NOT EXISTS idx_review_cards_product ON review_cards(product_enid)`,
		`CREATE TABLE IF NOT EXISTS action_items (id TEXT PRIMARY KEY, highlight_id TEXT NOT NULL DEFAULT '', product_enid TEXT NOT NULL DEFAULT '', product_title TEXT NOT NULL DEFAULT '', lesson_kind TEXT NOT NULL DEFAULT 'course', lesson_enid TEXT NOT NULL DEFAULT '', lesson_title TEXT NOT NULL DEFAULT '', text TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', due_date TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, completed_at INTEGER NOT NULL DEFAULT 0)`,
		`CREATE INDEX IF NOT EXISTS idx_action_items_status ON action_items(status, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_action_items_product ON action_items(product_enid, created_at DESC)`,
	} {
		if _, err := d.sql.ExecContext(ctx, alter); err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return fmt.Errorf("%w: %s", err, alter)
		}
	}
	return nil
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

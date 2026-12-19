package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"html"
	"regexp"
	"strconv"
	"strings"
)

// ───── 电子书全文入脑：纯 Go SVG <text>/<tspan> 纯文本提取 + ebook_chapter_texts + FTS5 ─────

var (
	svgTextOpenRe  = regexp.MustCompile(`(?is)<text\b([^>]*)>(.*?)</text\s*>`)
	svgTagRe       = regexp.MustCompile(`(?s)<[^>]*>`)
	svgYAttrRe     = regexp.MustCompile(`(?i)\by\s*=\s*["']\s*(-?[\d.]+)`)
	svgXAttrRe     = regexp.MustCompile(`(?i)\bx\s*=\s*["']\s*(-?[\d.]+)`)
	svgStyleRe     = regexp.MustCompile(`(?is)<(style|script|defs|title|desc)\b.*?</(style|script|defs|title|desc)\s*>`)
	multiSpaceRe   = regexp.MustCompile(`[ \t\x{3000}]+`)
	multiNewlineRe = regexp.MustCompile(`\n{3,}`)
)

// ExtractSVGPlainText 从电子书单页 SVG 中提取纯文本：按 <text> 出现顺序拼接，
// 同一基线（y 坐标接近）的片段直接相连，换行时插入 "\n"；剥离 <tspan> 等标签并还原 XML 实体。
func ExtractSVGPlainText(svg string) string {
	if strings.TrimSpace(svg) == "" {
		return ""
	}
	svg = svgStyleRe.ReplaceAllString(svg, "")
	matches := svgTextOpenRe.FindAllStringSubmatch(svg, -1)
	if len(matches) == 0 {
		return ""
	}
	var b strings.Builder
	lastY := 0.0
	lastX := 0.0
	hasLast := false
	for _, m := range matches {
		attrs, inner := m[1], m[2]
		txt := html.UnescapeString(svgTagRe.ReplaceAllString(inner, ""))
		txt = strings.ReplaceAll(txt, "\u00a0", " ")
		if strings.TrimSpace(txt) == "" {
			continue
		}
		y, hasY := parseSVGFloatAttr(svgYAttrRe, attrs)
		if !hasY {
			// <text> 自身无 y 时尝试读取首个 <tspan y="">
			y, hasY = parseSVGFloatAttr(svgYAttrRe, inner)
		}
		x, hasX := parseSVGFloatAttr(svgXAttrRe, attrs)
		if hasLast && hasY {
			dy := y - lastY
			if dy < 0 {
				dy = -dy
			}
			if dy > 2.0 {
				b.WriteByte('\n')
			} else if hasX && x < lastX-1 {
				b.WriteByte('\n')
			}
		} else if hasLast && !hasY {
			// 无坐标信息：视为同一行连续文本
		}
		b.WriteString(txt)
		if hasY {
			lastY = y
		}
		if hasX {
			lastX = x
		}
		hasLast = true
	}
	return normalizeExtractedText(b.String())
}

func parseSVGFloatAttr(re *regexp.Regexp, s string) (float64, bool) {
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func normalizeExtractedText(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimSpace(multiSpaceRe.ReplaceAllString(l, " "))
		out = append(out, l)
	}
	joined := strings.Join(out, "\n")
	joined = multiNewlineRe.ReplaceAllString(joined, "\n\n")
	return strings.TrimSpace(joined)
}

// ExtractEbookChunkPlainText 从 ebook_chunks.data（{"pages":[{"svg":...}]}）提取整块纯文本。
func ExtractEbookChunkPlainText(data string) string {
	var raw struct {
		Pages []struct {
			SVG string `json:"svg"`
		} `json:"pages"`
	}
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		return ""
	}
	parts := make([]string, 0, len(raw.Pages))
	for _, p := range raw.Pages {
		if t := ExtractSVGPlainText(p.SVG); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}

// EbookChapterText 电子书单章纯文本（供本地大脑检索与专题研究本使用）。
type EbookChapterText struct {
	Enid         string `json:"enid"`
	ChapterID    string `json:"chapterId"`
	ChapterTitle string `json:"chapterTitle"`
	PlainText    string `json:"plainText"`
	BookTitle    string `json:"bookTitle"`
	Author       string `json:"author"`
	UpdatedAt    int64  `json:"updatedAt"`
}

// rebuildEbookChapterText 合并某章在指定版式下已缓存的全部分片纯文本，若比现存文本更完整则覆盖写入并同步 FTS5。
func (d *DB) rebuildEbookChapterText(enid, chapterID, layout string) error {
	rows, err := d.sql.Query(`SELECT data FROM ebook_chunks WHERE enid=? AND chapter_id=? AND layout=? ORDER BY idx ASC`, enid, chapterID, layout)
	if err != nil {
		return err
	}
	var parts []string
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			rows.Close()
			return err
		}
		if t := ExtractEbookChunkPlainText(data); t != "" {
			parts = append(parts, t)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	text := strings.TrimSpace(strings.Join(parts, "\n"))
	if text == "" {
		return nil
	}
	return d.PutEbookChapterText(enid, chapterID, "", text, false)
}

// PutEbookChapterText 写入单章纯文本（force=false 时仅当新文本不短于现存文本才覆盖），并同步 search_index（doc_type='ebook_chapter'）。
func (d *DB) PutEbookChapterText(enid, chapterID, chapterTitle, text string, force bool) error {
	enid = strings.TrimSpace(enid)
	chapterID = strings.TrimSpace(chapterID)
	if enid == "" || chapterID == "" {
		return errors.New("enid 与 chapterId 不能为空")
	}
	var existing, existingTitle string
	err := d.sql.QueryRow(`SELECT plain_text, chapter_title FROM ebook_chapter_texts WHERE enid=? AND chapter_id=?`, enid, chapterID).Scan(&existing, &existingTitle)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !force && len(text) < len(existing) {
		return nil
	}
	if !force && text == existing && existingTitle != "" {
		return nil
	}
	if strings.TrimSpace(chapterTitle) == "" {
		chapterTitle = existingTitle
	}
	if strings.TrimSpace(chapterTitle) == "" {
		chapterTitle = d.lookupEbookChapterTitle(enid, chapterID)
	}
	bookTitle := ""
	_ = d.sql.QueryRow(`SELECT title FROM products WHERE enid=?`, enid).Scan(&bookTitle)
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO ebook_chapter_texts(enid,chapter_id,chapter_title,plain_text,updated_at) VALUES(?,?,?,?,?)
ON CONFLICT(enid,chapter_id) DO UPDATE SET chapter_title=excluded.chapter_title, plain_text=excluded.plain_text, updated_at=excluded.updated_at`,
		enid, chapterID, chapterTitle, text, d.now().Unix()); err != nil {
		return err
	}
	title := strings.TrimSpace(strings.TrimSpace(bookTitle) + " · " + strings.TrimSpace(chapterTitle))
	title = strings.Trim(title, " ·")
	if err := indexDocFast(tx, "ebook_chapter", enid+":"+chapterID, enid, title, text); err != nil {
		return err
	}
	return tx.Commit()
}

// lookupEbookChapterTitle 从 entity_cache 的 ebook_info / ebook_detail / ebook_detail_v2 目录中查章节标题。
func (d *DB) lookupEbookChapterTitle(enid, chapterID string) string {
	extract := func(payload string) string {
		var parsed struct {
			Chapters []struct {
				ChapterID string `json:"chapterId"`
				Title     string `json:"title"`
			} `json:"chapters"`
		}
		if json.Unmarshal([]byte(payload), &parsed) != nil {
			return ""
		}
		for _, c := range parsed.Chapters {
			if c.ChapterID == chapterID && strings.TrimSpace(c.Title) != "" {
				return strings.TrimSpace(c.Title)
			}
		}
		return ""
	}
	for _, ns := range []string{"ebook_info", "ebook_detail"} {
		var payload string
		if err := d.sql.QueryRow(`SELECT payload FROM entity_cache WHERE namespace=? AND cache_key=?`, ns, enid).Scan(&payload); err != nil {
			continue
		}
		if title := extract(payload); title != "" {
			return title
		}
	}
	suffix := ":" + enid
	rows, err := d.sql.Query(`SELECT payload FROM entity_cache WHERE namespace='ebook_detail_v2' AND length(cache_key)>=length(?) AND substr(cache_key, -length(?))=? ORDER BY updated_at DESC LIMIT 5`, suffix, suffix, suffix)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var payload string
			if rows.Scan(&payload) == nil {
				if title := extract(payload); title != "" {
					return title
				}
			}
		}
	}
	return ""
}

// GetEbookChapterText 读取单章纯文本。
func (d *DB) GetEbookChapterText(enid, chapterID string) (EbookChapterText, error) {
	var t EbookChapterText
	err := d.sql.QueryRow(`SELECT c.enid, c.chapter_id, c.chapter_title, c.plain_text, COALESCE(p.title,''), COALESCE(p.author,''), c.updated_at
FROM ebook_chapter_texts c LEFT JOIN products p ON p.enid=c.enid WHERE c.enid=? AND c.chapter_id=?`, enid, chapterID).
		Scan(&t.Enid, &t.ChapterID, &t.ChapterTitle, &t.PlainText, &t.BookTitle, &t.Author, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// ListEbookChapterTexts 列出已入脑的电子书章节（按更新时间倒序；enid 非空时仅该书，按章节顺序无保证）。
func (d *DB) ListEbookChapterTexts(enid string, limit int) ([]EbookChapterText, error) {
	if limit <= 0 || limit > 5000 {
		limit = 200
	}
	q := `SELECT c.enid, c.chapter_id, c.chapter_title, c.plain_text, COALESCE(p.title,''), COALESCE(p.author,''), c.updated_at
FROM ebook_chapter_texts c LEFT JOIN products p ON p.enid=c.enid`
	var args []any
	if strings.TrimSpace(enid) != "" {
		q += ` WHERE c.enid=?`
		args = append(args, strings.TrimSpace(enid))
	}
	q += ` ORDER BY c.updated_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := d.sql.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EbookChapterText{}
	for rows.Next() {
		var t EbookChapterText
		if err := rows.Scan(&t.Enid, &t.ChapterID, &t.ChapterTitle, &t.PlainText, &t.BookTitle, &t.Author, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CountEbookChapterTexts 已入脑章节数与书本数。
func (d *DB) CountEbookChapterTexts() (chapters, books int) {
	_ = d.sql.QueryRow(`SELECT COUNT(1), COUNT(DISTINCT enid) FROM ebook_chapter_texts`).Scan(&chapters, &books)
	return
}

// BackfillEbookChapterTexts 幂等把已缓存的 ebook_chunks 一次性补建为章节纯文本与 FTS5 索引；
// 已有文本的章节跳过（仅处理每章分片最多的版式），stop 返回 true 时中止。返回新建章节数。
func (d *DB) BackfillEbookChapterTexts(stop func() bool) (int, error) {
	rows, err := d.sql.Query(`SELECT k.enid, k.chapter_id, k.layout, COUNT(1) AS n
FROM ebook_chunks k
LEFT JOIN ebook_chapter_texts t ON t.enid=k.enid AND t.chapter_id=k.chapter_id
WHERE t.enid IS NULL
GROUP BY k.enid, k.chapter_id, k.layout
ORDER BY k.enid, k.chapter_id, n DESC`)
	if err != nil {
		return 0, err
	}
	type target struct{ enid, chapterID, layout string }
	var targets []target
	seen := map[string]bool{}
	for rows.Next() {
		var t target
		var n int
		if err := rows.Scan(&t.enid, &t.chapterID, &t.layout, &n); err != nil {
			rows.Close()
			return 0, err
		}
		key := t.enid + "\x00" + t.chapterID
		if seen[key] {
			continue
		}
		seen[key] = true
		targets = append(targets, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	built := 0
	for _, t := range targets {
		if stop != nil && stop() {
			return built, nil
		}
		if err := d.rebuildEbookChapterText(t.enid, t.chapterID, t.layout); err != nil {
			continue
		}
		built++
	}
	return built, nil
}

// EbookNoteDoc 已缓存的电子书云端书摘（entity_cache "ebook_notes_v2"）。
type EbookNoteDoc struct {
	Enid         string
	BookTitle    string
	Author       string
	Text         string
	Note         string
	ChapterTitle string
	CreateTime   int64
}

// ListCachedEbookNotes 读取指定账号已缓存的电子书书摘（只读，不触网；uid 为空时不可见任何账号云笔记）。
func (d *DB) ListCachedEbookNotes(uid string, limit int) ([]EbookNoteDoc, error) {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 5000 {
		limit = 800
	}
	prefix := uid + ":"
	upper := uid + ";"
	rows, err := d.sql.Query(`SELECT substr(e.cache_key, length(?)+1), e.payload, COALESCE(p.title,''), COALESCE(p.author,'')
FROM entity_cache e LEFT JOIN products p ON p.enid=substr(e.cache_key, length(?)+1)
WHERE e.namespace='ebook_notes_v2' AND e.cache_key>=? AND e.cache_key<? ORDER BY e.updated_at DESC LIMIT 400`, prefix, prefix, prefix, upper)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EbookNoteDoc
	for rows.Next() {
		var enid, payload, title, author string
		if err := rows.Scan(&enid, &payload, &title, &author); err != nil {
			return nil, err
		}
		if strings.TrimSpace(enid) == "" {
			continue
		}
		var notes []struct {
			Text         string `json:"text"`
			Note         string `json:"note"`
			ChapterTitle string `json:"chapterTitle"`
			CreateTime   int64  `json:"createTime"`
		}
		if json.Unmarshal([]byte(payload), &notes) != nil {
			continue
		}
		for _, n := range notes {
			if strings.TrimSpace(n.Text) == "" && strings.TrimSpace(n.Note) == "" {
				continue
			}
			out = append(out, EbookNoteDoc{Enid: enid, BookTitle: title, Author: author, Text: n.Text, Note: n.Note, ChapterTitle: n.ChapterTitle, CreateTime: n.CreateTime})
			if len(out) >= limit {
				return out, nil
			}
		}
	}
	return out, rows.Err()
}

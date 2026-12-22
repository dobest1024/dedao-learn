package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// Highlight 划线与笔记（CONTRACT §4）。
type HighlightAnchor struct {
	BlockIndex  int    `json:"blockIndex"`
	StartOffset int    `json:"startOffset"`
	EndOffset   int    `json:"endOffset"`
	Exact       string `json:"exact"`
	Before      string `json:"before"`
	After       string `json:"after"`
}

type Highlight struct {
	Tags         []string         `json:"tags,omitempty"`
	Anchor       *HighlightAnchor `json:"anchor,omitempty"`
	ID           string           `json:"id"`
	ProductEnid  string           `json:"productEnid"`
	ProductTitle string           `json:"productTitle"`
	LessonEnid   string           `json:"lessonEnid"`
	LessonKind   string           `json:"lessonKind"`
	LessonTitle  string           `json:"lessonTitle"`
	Author       string           `json:"author"`
	BlockIndex   int              `json:"blockIndex"`
	StartOffset  int              `json:"startOffset"`
	EndOffset    int              `json:"endOffset"`
	Text         string           `json:"text"`
	Note         string           `json:"note"`
	AudioTime    float64          `json:"audioTime"`
	Color        string           `json:"color"`
	IsQuote      bool             `json:"isQuote"`
	CreatedAt    int64            `json:"createdAt"`
	UpdatedAt    int64            `json:"updatedAt"`
}

// HighlightFilter 查询条件。
type HighlightFilter struct {
	Product string
	Lesson  string
	Color   string
	Tag     string
	Q       string
	Limit   int
	Offset  int
}

// HighlightPatch 更新字段。
type HighlightPatch struct {
	Tags    *[]string        `json:"tags"`
	Anchor  *HighlightAnchor `json:"anchor"`
	Note    *string          `json:"note"`
	Color   *string          `json:"color"`
	IsQuote *bool            `json:"isQuote"`
}

func (h Highlight) Metadata() string {
	raw, _ := json.Marshal(struct {
		Tags   []string         `json:"tags,omitempty"`
		Anchor *HighlightAnchor `json:"anchor,omitempty"`
	}{h.Tags, h.Anchor})
	return string(raw)
}

// NormalizeHighlightMetadata 校验并归一化划线的 tags 与 anchor 元数据。
func NormalizeHighlightMetadata(h *Highlight) error {
	return h.normalizeMetadata()
}

func (h *Highlight) normalizeMetadata() error {
	seen := map[string]bool{}
	tags := []string{}
	for _, tag := range h.Tags {
		tag = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(tag), "#"))
		if tag == "" || seen[tag] {
			continue
		}
		if utf8.RuneCountInString(tag) > 32 || len(tags) >= 20 {
			return fmt.Errorf("%w: 标签超出限制", ErrInvalidInput)
		}
		tags = append(tags, tag)
		seen[tag] = true
	}
	h.Tags = tags
	if a := h.Anchor; a != nil {
		if a.BlockIndex < 0 || a.StartOffset < 0 || a.EndOffset <= a.StartOffset || strings.TrimSpace(a.Exact) == "" ||
			utf8.RuneCountInString(a.Before) > 512 || utf8.RuneCountInString(a.After) > 512 {
			return fmt.Errorf("%w: 无效的划线定位", ErrInvalidInput)
		}
		h.BlockIndex, h.StartOffset, h.EndOffset = a.BlockIndex, a.StartOffset, a.EndOffset
	}
	return nil
}

const highlightCols = `id,product_enid,product_title,lesson_enid,lesson_kind,lesson_title,author,block_index,start_offset,end_offset,text,note,audio_time,color,is_quote,created_at,updated_at,metadata`

func scanHighlight(sc interface{ Scan(...any) error }) (Highlight, error) {
	var h Highlight
	var iq int
	var meta string
	err := sc.Scan(&h.ID, &h.ProductEnid, &h.ProductTitle, &h.LessonEnid, &h.LessonKind, &h.LessonTitle, &h.Author, &h.BlockIndex, &h.StartOffset, &h.EndOffset, &h.Text, &h.Note, &h.AudioTime, &h.Color, &iq, &h.CreatedAt, &h.UpdatedAt, &meta)
	if err == nil && meta != "" {
		var m struct {
			Tags   []string
			Anchor *HighlightAnchor
		}
		if err = json.Unmarshal([]byte(meta), &m); err == nil {
			h.Tags = m.Tags
			h.Anchor = m.Anchor
		}
	}
	h.IsQuote = iq == 1
	return h, err
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("hl_%d_%s", time.Now().UnixMilli(), hex.EncodeToString(b[:]))
}

// ValidHighlightColor 判断划线颜色是否合法。
func ValidHighlightColor(c string) bool {
	switch c {
	case "amber", "celadon", "indigo", "crimson":
		return true
	}
	return false
}

// CreateHighlight 新建划线并写入 FTS5 索引。
func (d *DB) CreateHighlight(h Highlight) (Highlight, error) {
	if err := h.normalizeMetadata(); err != nil {
		return Highlight{}, err
	}
	if h.ID == "" {
		h.ID = newID()
	}
	if h.LessonKind == "" {
		h.LessonKind = "course"
	}
	if h.Color == "" {
		h.Color = "amber"
	}
	if math.IsNaN(h.AudioTime) {
		h.AudioTime = -1
	}
	now := d.now().Unix()
	h.CreatedAt = now
	h.UpdatedAt = now

	tx, err := d.sql.Begin()
	if err != nil {
		return Highlight{}, err
	}
	defer tx.Rollback()

	// 若未传课程/单讲标题则尝试从本地表补全
	if h.LessonTitle == "" || h.ProductEnid == "" {
		var pe, lt string
		_ = tx.QueryRow(`SELECT product_enid, title FROM articles WHERE kind=? AND enid=?`, h.LessonKind, h.LessonEnid).Scan(&pe, &lt)
		if h.ProductEnid == "" {
			h.ProductEnid = pe
		}
		if h.LessonTitle == "" {
			h.LessonTitle = lt
		}
	}
	if h.ProductEnid != "" && (h.ProductTitle == "" || h.Author == "") {
		var pt, au string
		_ = tx.QueryRow(`SELECT title, author FROM products WHERE enid=?`, h.ProductEnid).Scan(&pt, &au)
		if h.ProductTitle == "" {
			h.ProductTitle = pt
		}
		if h.Author == "" {
			h.Author = au
		}
	}

	_, err = tx.Exec(`INSERT INTO highlights(owner,id,product_enid,product_title,lesson_kind,lesson_enid,lesson_title,author,block_index,start_offset,end_offset,text,note,audio_time,color,is_quote,created_at,updated_at,metadata)
VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		h.ID, h.ProductEnid, h.ProductTitle, h.LessonKind, h.LessonEnid, h.LessonTitle, h.Author, h.BlockIndex, h.StartOffset, h.EndOffset, h.Text, h.Note, h.AudioTime, h.Color, b2i(h.IsQuote), h.CreatedAt, h.UpdatedAt, h.Metadata())
	if err != nil {
		return Highlight{}, err
	}
	if err := indexDoc(tx, "highlight", h.ID, h.ProductEnid, h.LessonTitle, h.Text+"\n"+h.Note+"\n"+strings.Join(h.Tags, " ")); err != nil {
		return Highlight{}, err
	}
	if err := enqueueHighlightCardTx(tx, h, h.CreatedAt); err != nil {
		return Highlight{}, err
	}
	if err := tx.Commit(); err != nil {
		return Highlight{}, err
	}
	return h, nil
}

// GetHighlight 获取单条划线。
func (d *DB) GetHighlight(id string) (Highlight, error) {
	h, err := scanHighlight(d.sql.QueryRow(`SELECT `+highlightCols+` FROM current_highlights WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNotFound
	}
	return h, err
}

// UpdateHighlight 更新划线笔记、颜色、金句标记并同步 FTS5。
func (d *DB) UpdateHighlight(id string, p HighlightPatch) (Highlight, error) {
	tx, err := d.sql.Begin()
	if err != nil {
		return Highlight{}, err
	}
	defer tx.Rollback()
	h, err := scanHighlight(tx.QueryRow(`SELECT `+highlightCols+` FROM current_highlights WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNotFound
	}
	if err != nil {
		return h, err
	}
	if p.Note != nil {
		h.Note = *p.Note
	}
	if p.Color != nil && *p.Color != "" {
		h.Color = *p.Color
	}
	if p.IsQuote != nil {
		h.IsQuote = *p.IsQuote
	}
	if p.Tags != nil {
		h.Tags = *p.Tags
	}
	if p.Anchor != nil {
		h.Anchor = p.Anchor
	}
	if err := h.normalizeMetadata(); err != nil {
		return Highlight{}, err
	}
	h.UpdatedAt = d.now().Unix()
	if _, err := tx.Exec(`UPDATE highlights SET note=?, color=?, is_quote=?, updated_at=?, block_index=?, start_offset=?,end_offset=?,metadata=? WHERE owner=(SELECT scope FROM learning_account) AND id=?`, h.Note, h.Color, b2i(h.IsQuote), h.UpdatedAt, h.BlockIndex, h.StartOffset, h.EndOffset, h.Metadata(), id); err != nil {
		return Highlight{}, err
	}
	if err := indexDoc(tx, "highlight", h.ID, h.ProductEnid, h.LessonTitle, h.Text+"\n"+h.Note+"\n"+strings.Join(h.Tags, " ")); err != nil {
		return Highlight{}, err
	}
	front, back := buildHighlightCardFrontBack(h)
	_, _ = tx.Exec(`UPDATE review_cards SET front=?, back=?,block_index=? WHERE owner=(SELECT scope FROM learning_account) AND source_id=?`, front, back, h.BlockIndex, "hl:"+h.ID)
	if err := tx.Commit(); err != nil {
		return Highlight{}, err
	}
	return h, nil
}

// DeleteHighlight 删除划线并清理 FTS5。
func (d *DB) DeleteHighlight(id string) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`DELETE FROM highlights WHERE owner=(SELECT scope FROM learning_account) AND id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(`DELETE FROM search_index WHERE doc_type='highlight' AND doc_id=?`, id); err != nil {
		return err
	}
	_, _ = tx.Exec(`DELETE FROM review_cards WHERE owner=(SELECT scope FROM learning_account) AND source_id=?`, "hl:"+id)
	return tx.Commit()
}

// ListHighlights 按条件分页查询划线。
func (d *DB) ListHighlights(f HighlightFilter) ([]Highlight, int, error) {
	var conds []string
	var args []any
	if f.Product != "" {
		conds = append(conds, "product_enid=?")
		args = append(args, f.Product)
	}
	if f.Lesson != "" {
		conds = append(conds, "lesson_enid=?")
		args = append(args, f.Lesson)
	}
	if f.Color != "" {
		conds = append(conds, "color=?")
		args = append(args, f.Color)
	}
	if tag := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(f.Tag), "#")); tag != "" {
		conds = append(conds, `EXISTS (SELECT 1 FROM json_each(CASE WHEN json_valid(metadata) THEN metadata ELSE '{}' END, '$.tags') WHERE value = ?)`)
		args = append(args, tag)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		pat := "%" + escapeLike(q) + "%"
		conds = append(conds, `(text LIKE ? ESCAPE '\' OR note LIKE ? ESCAPE '\' OR lesson_title LIKE ? ESCAPE '\' OR product_title LIKE ? ESCAPE '\' OR metadata LIKE ? ESCAPE '\')`)
		args = append(args, pat, pat, pat, pat, pat)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	var total int
	if err := d.sql.QueryRow(`SELECT COUNT(1) FROM current_highlights`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	// 单讲内按段落顺序，全局按创建时间倒序
	orderBy := " ORDER BY created_at DESC, id DESC"
	if f.Lesson != "" {
		orderBy = " ORDER BY block_index ASC, start_offset ASC, created_at ASC"
	}
	qargs := append(append([]any{}, args...), limit, offset)
	rows, err := d.sql.Query(`SELECT `+highlightCols+` FROM current_highlights`+where+orderBy+` LIMIT ? OFFSET ?`, qargs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list := []Highlight{}
	for rows.Next() {
		h, err := scanHighlight(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, h)
	}
	return list, total, rows.Err()
}

// ExportHighlights 用一次有序查询读取完整快照，避免分页期间有写入造成漏项。
func (d *DB) ExportHighlights(productEnid string) ([]Highlight, error) {
	rows, err := func() (*sql.Rows, error) {
		if productEnid != "" {
			return d.sql.Query(`SELECT `+highlightCols+` FROM current_highlights WHERE product_enid=? ORDER BY lesson_enid, block_index, start_offset, created_at`, productEnid)
		}
		return d.sql.Query(`SELECT ` + highlightCols + ` FROM current_highlights ORDER BY product_enid, lesson_enid, block_index, start_offset, created_at`)
	}()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Highlight
	for rows.Next() {
		h, err := scanHighlight(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return list, nil
}

// ExportMarkdown 生成 Obsidian 友好的 Markdown（含 YAML frontmatter）。
func (d *DB) ExportMarkdown(productEnid string) (filename, content string, err error) {
	list, err := d.ExportHighlights(productEnid)
	if err != nil {
		return "", "", err
	}
	nowStr := d.now().Format("2006-01-02 15:04:05")
	title := "细品得到 · 全部划线与笔记"
	author := ""
	filename = fmt.Sprintf("dedao-highlights-%s.md", d.now().Format("20060102"))
	if productEnid != "" {
		if p, err := d.GetProduct(productEnid); err == nil && p.Title != "" {
			title = p.Title
			author = p.Author
		} else if len(list) > 0 && list[0].ProductTitle != "" {
			title = list[0].ProductTitle
			author = list[0].Author
		}
		filename = sanitizeFilename(title) + ".md"
	}

	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString(fmt.Sprintf("title: %q\n", title))
	if author != "" {
		b.WriteString(fmt.Sprintf("author: %q\n", author))
	}
	if productEnid != "" {
		b.WriteString(fmt.Sprintf("product_enid: %q\n", productEnid))
	}
	b.WriteString("source: \"细品得到 (DedaoSip)\"\n")
	b.WriteString(fmt.Sprintf("exported_at: %q\n", nowStr))
	b.WriteString(fmt.Sprintf("highlight_count: %d\n", len(list)))
	b.WriteString("tags:\n  - dedao\n  - highlights\n")
	b.WriteString("---\n\n")
	b.WriteString("# " + title + "\n\n")

	if len(list) == 0 {
		b.WriteString("_暂无划线或笔记记录。_\n")
		return filename, b.String(), nil
	}

	curProd := "\x00"
	curLesson := "\x00"
	for _, h := range list {
		if productEnid == "" && h.ProductEnid != curProd {
			curProd = h.ProductEnid
			curLesson = "\x00"
			pt := nz(h.ProductTitle, nz(h.ProductEnid, "未分类课程"))
			b.WriteString("## " + pt)
			if h.Author != "" {
				b.WriteString(" · " + h.Author)
			}
			b.WriteString("\n\n")
		}
		if h.LessonEnid != curLesson {
			curLesson = h.LessonEnid
			lt := nz(h.LessonTitle, h.LessonEnid)
			if productEnid == "" {
				b.WriteString("### " + lt + "\n\n")
			} else {
				b.WriteString("## " + lt + "\n\n")
			}
		}
		for _, line := range strings.Split(strings.TrimSpace(h.Text), "\n") {
			b.WriteString("> " + line + "\n")
		}
		var meta []string
		meta = append(meta, colorLabel(h.Color))
		if h.IsQuote {
			meta = append(meta, "金句")
		}
		if h.AudioTime >= 0 {
			sec := int(h.AudioTime)
			meta = append(meta, fmt.Sprintf("⏱ %02d:%02d", sec/60, sec%60))
		}
		meta = append(meta, time.Unix(h.CreatedAt, 0).Format("2006-01-02"))
		if len(h.Tags) > 0 {
			tagStrs := make([]string, 0, len(h.Tags))
			for _, t := range h.Tags {
				if strings.TrimSpace(t) != "" {
					tagStrs = append(tagStrs, "#"+strings.TrimSpace(t))
				}
			}
			if len(tagStrs) > 0 {
				meta = append(meta, strings.Join(tagStrs, " "))
			}
		}
		b.WriteString("\n- " + strings.Join(meta, " · ") + "\n")
		if strings.TrimSpace(h.Note) != "" {
			b.WriteString("- **想法**：" + strings.TrimSpace(h.Note) + "\n")
		}
		b.WriteString("\n")
	}
	return filename, b.String(), nil
}

func colorLabel(c string) string {
	switch c {
	case "celadon":
		return "天青"
	case "indigo":
		return "深靛"
	case "crimson":
		return "朱印"
	default:
		return "琥珀"
	}
}

func sanitizeFilename(s string) string {
	r := strings.NewReplacer("/", "-", "\\", "-", ":", "：", "*", "_", "?", "", "\"", "", "<", "", ">", "", "|", "-", "\n", " ", "\r", "")
	out := strings.TrimSpace(r.Replace(s))
	if out == "" {
		return "dedao-highlights"
	}
	return out
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

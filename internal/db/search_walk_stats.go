package db

import (
	"database/sql"
	"html"
	"strings"
	"unicode/utf8"
)

// SearchLessonHit 搜索命中的单讲（CONTRACT §4）。
type SearchLessonHit struct {
	Enid         string `json:"enid"`
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	ProductEnid  string `json:"productEnid"`
	ProductTitle string `json:"productTitle"`
	Snippet      string `json:"snippet"`
}

// SearchEbookChapterHit 搜索命中的电子书章节（CONTRACT §4）。
type SearchEbookChapterHit struct {
	Enid         string `json:"enid"`
	ChapterID    string `json:"chapterId"`
	Title        string `json:"title"`
	ProductTitle string `json:"productTitle"`
	Snippet      string `json:"snippet"`
}

// SearchAiThreadHit 搜索命中的历史 AI 对话（CONTRACT §4）。
type SearchAiThreadHit struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	TargetKey string `json:"targetKey"`
	Title     string `json:"title"`
	Snippet   string `json:"snippet"`
	UpdatedAt int64  `json:"updatedAt"`
}

// SearchMentalModelHit 搜索命中的个人思维模型（CONTRACT §4）。
type SearchMentalModelHit struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Snippet  string `json:"snippet"`
}

// SearchResult 全局搜索结果（CONTRACT §4）。
type SearchResult struct {
	Products      []Product               `json:"products"`
	Lessons       []SearchLessonHit       `json:"lessons"`
	Highlights    []Highlight             `json:"highlights"`
	EbookChapters []SearchEbookChapterHit `json:"ebookChapters"`
	AiThreads     []SearchAiThreadHit     `json:"aiThreads"`
	MentalModels  []SearchMentalModelHit  `json:"mentalModels"`
}

// Search 在 FTS5 trigram 索引中检索课程、文稿、划线、电子书章节、历史 AI 对话与思维模型；1~2 字短词自动走子串检索，snippet 用 <mark> 标记命中。
func (d *DB) Search(q string) (SearchResult, error) {
	res := SearchResult{
		Products:      []Product{},
		Lessons:       []SearchLessonHit{},
		Highlights:    []Highlight{},
		EbookChapters: []SearchEbookChapterHit{},
		AiThreads:     []SearchAiThreadHit{},
		MentalModels:  []SearchMentalModelHit{},
	}
	q = strings.TrimSpace(q)
	if q == "" {
		return res, nil
	}
	terms := splitTerms(q)
	if len(terms) == 0 {
		return res, nil
	}

	allLong := true
	for _, t := range terms {
		if utf8.RuneCountInString(t) < 3 {
			allLong = false
			break
		}
	}
	type hit struct {
		docType     string
		docID       string
		productEnid string
		title       string
		body        string
	}
	queryByType := func(docType, ownerFilter string, limit int) ([]hit, error) {
		var rows *sql.Rows
		var err error
		if allLong {
			var parts []string
			for _, t := range terms {
				parts = append(parts, `"`+strings.ReplaceAll(t, `"`, `""`)+`"`)
			}
			expr := strings.Join(parts, " AND ")
			rows, err = d.sql.Query(`SELECT doc_type, doc_id, product_enid, title, body FROM search_index WHERE search_index MATCH ? AND doc_type=?`+ownerFilter+` ORDER BY rank LIMIT ?`, expr, docType, limit)
		} else {
			var conds []string
			var args []any
			for _, t := range terms {
				pat := "%" + escapeLike(t) + "%"
				conds = append(conds, `(title LIKE ? ESCAPE '\' OR body LIKE ? ESCAPE '\')`)
				args = append(args, pat, pat)
			}
			args = append(args, docType, limit)
			rows, err = d.sql.Query(`SELECT doc_type, doc_id, product_enid, title, body FROM search_index WHERE `+strings.Join(conds, " AND ")+` AND doc_type=?`+ownerFilter+` LIMIT ?`, args...)
		}
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []hit
		for rows.Next() {
			var h hit
			if err := rows.Scan(&h.docType, &h.docID, &h.productEnid, &h.title, &h.body); err != nil {
				return nil, err
			}
			out = append(out, h)
		}
		return out, rows.Err()
	}

	var hits []hit
	for _, spec := range []struct {
		docType     string
		ownerFilter string
		limit       int
	}{
		{"product", "", 40},
		{"article", "", 60},
		{"ebook_chapter", "", 40},
		{"highlight", " AND EXISTS (SELECT 1 FROM current_highlights ch WHERE ch.id = search_index.doc_id)", 60},
		{"ai_thread", " AND EXISTS (SELECT 1 FROM current_ai_threads ct WHERE ct.id = search_index.doc_id)", 40},
		{"mental_model", " AND EXISTS (SELECT 1 FROM current_mental_models cm WHERE cm.id = search_index.doc_id)", 30},
	} {
		part, err := queryByType(spec.docType, spec.ownerFilter, spec.limit)
		if err != nil {
			return res, err
		}
		hits = append(hits, part...)
	}

	prodTitleCache := map[string]string{}
	getProdTitle := func(enid string) string {
		if enid == "" {
			return ""
		}
		if v, ok := prodTitleCache[enid]; ok {
			return v
		}
		var t string
		_ = d.sql.QueryRow(`SELECT title FROM products WHERE enid=?`, enid).Scan(&t)
		prodTitleCache[enid] = t
		return t
	}

	seenProd := map[string]bool{}
	seenLesson := map[string]bool{}
	seenHL := map[string]bool{}
	seenEbook := map[string]bool{}
	seenThread := map[string]bool{}
	seenModel := map[string]bool{}
	for _, h := range hits {
		switch h.docType {
		case "product":
			if len(res.Products) >= 20 || seenProd[h.docID] {
				continue
			}
			if p, err := d.GetProduct(h.docID); err == nil {
				seenProd[h.docID] = true
				res.Products = append(res.Products, p)
			}
		case "article":
			if len(res.Lessons) >= 30 || seenLesson[h.docID] {
				continue
			}
			kind, enid := splitKindEnid(h.docID)
			seenLesson[h.docID] = true
			src := h.body
			if src == "" {
				src = h.title
			}
			res.Lessons = append(res.Lessons, SearchLessonHit{
				Enid:         enid,
				Kind:         kind,
				Title:        h.title,
				ProductEnid:  h.productEnid,
				ProductTitle: getProdTitle(h.productEnid),
				Snippet:      makeMarkedSnippet(src, terms, 72),
			})
		case "highlight":
			if len(res.Highlights) >= 30 || seenHL[h.docID] {
				continue
			}
			if hl, err := d.GetHighlight(h.docID); err == nil {
				seenHL[h.docID] = true
				res.Highlights = append(res.Highlights, hl)
			}
		case "ebook_chapter":
			if len(res.EbookChapters) >= 20 || seenEbook[h.docID] {
				continue
			}
			bookEnid, chapterID, ok := strings.Cut(h.docID, ":")
			if !ok {
				bookEnid = h.productEnid
				chapterID = h.docID
			}
			if bookEnid == "" {
				bookEnid = h.productEnid
			}
			seenEbook[h.docID] = true
			src := h.body
			if src == "" {
				src = h.title
			}
			res.EbookChapters = append(res.EbookChapters, SearchEbookChapterHit{
				Enid:         bookEnid,
				ChapterID:    chapterID,
				Title:        h.title,
				ProductTitle: getProdTitle(bookEnid),
				Snippet:      makeMarkedSnippet(src, terms, 72),
			})
		case "ai_thread":
			if len(res.AiThreads) >= 20 || seenThread[h.docID] {
				continue
			}
			if th, err := d.GetAIThread(h.docID); err == nil {
				seenThread[h.docID] = true
				src := h.body
				if src == "" {
					src = th.Title
				}
				res.AiThreads = append(res.AiThreads, SearchAiThreadHit{
					ID:        th.ID,
					Kind:      th.Kind,
					TargetKey: th.TargetKey,
					Title:     th.Title,
					Snippet:   makeMarkedSnippet(src, terms, 72),
					UpdatedAt: th.UpdatedAt,
				})
			}
		case "mental_model":
			if len(res.MentalModels) >= 15 || seenModel[h.docID] {
				continue
			}
			var name, cat string
			if err := d.sql.QueryRow(`SELECT name, category FROM current_mental_models WHERE id=?`, h.docID).Scan(&name, &cat); err == nil {
				seenModel[h.docID] = true
				src := h.body
				if src == "" {
					src = name
				}
				res.MentalModels = append(res.MentalModels, SearchMentalModelHit{
					ID:       h.docID,
					Name:     name,
					Category: cat,
					Snippet:  makeMarkedSnippet(src, terms, 72),
				})
			}
		}
	}
	return res, nil
}

func splitTerms(q string) []string {
	var out []string
	for _, p := range strings.Fields(q) {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func splitKindEnid(s string) (string, string) {
	if i := strings.IndexByte(s, ':'); i > 0 {
		return s[:i], s[i+1:]
	}
	return "course", s
}

// makeMarkedSnippet 从纯文本截取命中附近的片段，HTML 转义后用 <mark>...</mark> 包裹关键词。
func makeMarkedSnippet(text string, terms []string, windowRunes int) string {
	flat := strings.Join(strings.Fields(text), " ")
	runes := []rune(flat)
	if len(runes) == 0 {
		return ""
	}
	lowerRunes := []rune(strings.ToLower(flat))
	firstPos := -1
	for _, t := range terms {
		tr := []rune(strings.ToLower(t))
		if p := indexRunes(lowerRunes, tr); p >= 0 && (firstPos < 0 || p < firstPos) {
			firstPos = p
		}
	}
	start := 0
	if firstPos > windowRunes/3 {
		start = firstPos - windowRunes/3
	}
	end := start + windowRunes
	if end > len(runes) {
		end = len(runes)
	}
	prefix, suffix := "", ""
	if start > 0 {
		prefix = "…"
	}
	if end < len(runes) {
		suffix = "…"
	}
	slice := runes[start:end]
	return prefix + highlightRunesHTML(slice, terms) + suffix
}

func indexRunes(hay, needle []rune) int {
	if len(needle) == 0 || len(needle) > len(hay) {
		return -1
	}
	for i := 0; i <= len(hay)-len(needle); i++ {
		ok := true
		for j := range needle {
			if hay[i+j] != needle[j] {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

func highlightRunesHTML(slice []rune, terms []string) string {
	lower := []rune(strings.ToLower(string(slice)))
	var needles [][]rune
	for _, t := range terms {
		if t != "" {
			needles = append(needles, []rune(strings.ToLower(t)))
		}
	}
	var b strings.Builder
	i := 0
	for i < len(slice) {
		bestLen := 0
		for _, nd := range needles {
			if len(nd) <= bestLen || i+len(nd) > len(lower) {
				continue
			}
			match := true
			for j := range nd {
				if lower[i+j] != nd[j] {
					match = false
					break
				}
			}
			if match {
				bestLen = len(nd)
			}
		}
		if bestLen > 0 {
			b.WriteString("<mark>")
			b.WriteString(html.EscapeString(string(slice[i : i+bestLen])))
			b.WriteString("</mark>")
			i += bestLen
		} else {
			b.WriteString(html.EscapeString(string(slice[i : i+1])))
			i++
		}
	}
	return b.String()
}

// ---------- 随机漫步 ----------

// Elite 课程划重点（CONTRACT §4）。
type Elite struct {
	Text         string `json:"text"`
	LessonEnid   string `json:"lessonEnid"`
	LessonKind   string `json:"lessonKind"`
	LessonTitle  string `json:"lessonTitle"`
	ProductEnid  string `json:"productEnid"`
	ProductTitle string `json:"productTitle"`
	Author       string `json:"author"`
}

// WalkItem 随机漫步返回项（CONTRACT §4）。
type WalkItem struct {
	Kind      string     `json:"kind"`
	Highlight *Highlight `json:"highlight,omitempty"`
	Elite     *Elite     `json:"elite,omitempty"`
}

// Walk 随机返回一条划线/笔记/课程划重点；无内容时返回 (nil, nil)。
func (d *DB) Walk(filter string) (*WalkItem, error) { return d.WalkFor("", filter) }

// 先在课程之间轮换，再从该课挑久未回看的片段。独立记录漫步顺序，绝不修改 FSRS 评分或已读状态。
func (d *DB) WalkFor(uid, filter string) (*WalkItem, error) {
	tx, err := d.sql.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var key, product, kind string
	var id int64
	err = tx.QueryRow(`WITH candidates AS (
 SELECT 'h:'||h.id AS k, h.local_row AS rid, 'highlight' AS kind,h.product_enid AS product,
 COALESCE(r.last_review_at,0) AS reviewed
 FROM current_highlights h LEFT JOIN current_review_cards r ON r.source_id='hl:'||h.id
 WHERE ?1 IN ('all','highlight') OR (?1='note' AND trim(h.note)<>'')
 UNION ALL
 SELECT 'e:'||e.kind||':'||e.enid||':'||e.idx,e.rowid,'elite',COALESCE(a.product_enid,''),0
 FROM elites e LEFT JOIN articles a ON a.kind=e.kind AND a.enid=e.enid
 WHERE ?1 IN ('all','elite') AND ((SELECT scope FROM learning_account)='' OR EXISTS (SELECT 1 FROM products WHERE enid=a.product_enid AND in_library=1))
), pool AS (
 SELECT c.*,coalesce(w.seq,0) AS seen FROM candidates c LEFT JOIN walk_seen w ON w.uid=?2 AND w.item=c.k
), choice AS (
 SELECT product FROM pool GROUP BY product ORDER BY max(seen),random() LIMIT 1
)
SELECT k,product,kind,rid FROM pool WHERE product=(SELECT product FROM choice)
ORDER BY seen,reviewed,random() LIMIT 1`, filter, uid).Scan(&key, &product, &kind, &id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item := &WalkItem{Kind: kind}
	if kind == "highlight" {
		h, err := scanHighlight(tx.QueryRow(`SELECT `+highlightCols+` FROM current_highlights WHERE local_row=?`, id))
		if err != nil {
			return nil, err
		}
		item.Highlight = &h
	} else {
		e := Elite{ProductEnid: product}
		err = tx.QueryRow(`SELECT e.text,e.enid,e.kind,COALESCE(a.title,''),COALESCE(p.title,''),COALESCE(p.author,'') FROM elites e
 LEFT JOIN articles a ON a.kind=e.kind AND a.enid=e.enid LEFT JOIN products p ON p.enid=a.product_enid WHERE e.rowid=?`, id).Scan(&e.Text, &e.LessonEnid, &e.LessonKind, &e.LessonTitle, &e.ProductTitle, &e.Author)
		if err != nil {
			return nil, err
		}
		item.Elite = &e
	}
	if _, err = tx.Exec(`INSERT OR REPLACE INTO walk_seen(uid,item) VALUES(?,?)`, uid, key); err != nil {
		return nil, err
	}
	return item, tx.Commit()
}

// ---------- 学习心跳与统计 ----------

// DayStat 每日学习秒数。
type DayStat struct {
	Date    string `json:"date"`
	Seconds int    `json:"seconds"`
}

// ModalityStats 各模态学习秒数。
type ModalityStats struct {
	Read   int `json:"read"`
	Listen int `json:"listen"`
	Ebook  int `json:"ebook"`
}

// TopProductStat 学习时长 Top 课程与书籍。
type TopProductStat struct {
	Enid     string `json:"enid"`
	Title    string `json:"title"`
	Cover    string `json:"cover"`
	Seconds  int    `json:"seconds"`
	Category string `json:"category"`
	Kind     string `json:"kind,omitempty"`
	AliasID  string `json:"aliasId,omitempty"`
	Modality string `json:"modality,omitempty"`
}

// Stats 学习统计全量结构（CONTRACT §4）。
type Stats struct {
	TotalSeconds   int              `json:"totalSeconds"`
	TodaySeconds   int              `json:"todaySeconds"`
	StreakDays     int              `json:"streakDays"`
	ActiveDays     int              `json:"activeDays"`
	LessonsRead    int              `json:"lessonsRead"`
	HighlightCount int              `json:"highlightCount"`
	Days           []DayStat        `json:"days"`
	Hours          []int            `json:"hours"`
	Modalities     ModalityStats    `json:"modalities"`
	TopProducts    []TopProductStat `json:"topProducts"`
}

// RecordPulse 记录一次学习心跳脉冲（本地零上报得到云端）。
func (d *DB) RecordPulse(productEnid, lessonEnid, modality string, seconds int) error {
	if seconds <= 0 {
		return nil
	}
	if seconds > 300 {
		seconds = 300
	}
	now := d.now()
	day := now.Format("2006-01-02")
	hr := now.Hour()
	ts := now.Unix()
	if _, err := d.sql.Exec(`INSERT INTO study_pulses(owner,product_enid,lesson_enid,modality,seconds,day_date,hour_of_day,created_at)
VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?)`,
		productEnid, lessonEnid, modality, seconds, day, hr, ts); err != nil {
		return err
	}
	if productEnid != "" {
		_, _ = d.sql.Exec(`UPDATE products SET last_studied_at=MAX(last_studied_at,?) WHERE enid=?`, ts, productEnid)
	}
	return nil
}

// LastPulseTime 返回某产品在 study_pulses 中最近一次学习脉冲的 Unix 秒时间戳（无记录返回 0）。
func (d *DB) LastPulseTime(productEnid string) int64 {
	if strings.TrimSpace(productEnid) == "" {
		return 0
	}
	var ts int64
	_ = d.sql.QueryRow(`SELECT COALESCE(MAX(created_at), 0) FROM current_study_pulses WHERE product_enid=?`, productEnid).Scan(&ts)
	return ts
}

// Stats 计算近 364 天热力图、24 小时生物钟、连续天数与 Top 课程。
func (d *DB) Stats() (Stats, error) {
	now := d.now()
	today := now.Format("2006-01-02")
	s := Stats{
		Days:        make([]DayStat, 364),
		Hours:       make([]int, 24),
		TopProducts: []TopProductStat{},
	}

	_ = d.sql.QueryRow(`SELECT COALESCE(SUM(seconds),0) FROM current_study_pulses`).Scan(&s.TotalSeconds)
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM articles WHERE is_read=1`).Scan(&s.LessonsRead)
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM current_highlights`).Scan(&s.HighlightCount)

	// 按天汇总
	dayMap := map[string]int{}
	if rows, err := d.sql.Query(`SELECT day_date, SUM(seconds) FROM current_study_pulses GROUP BY day_date`); err == nil {
		for rows.Next() {
			var dt string
			var sec int
			if err := rows.Scan(&dt, &sec); err == nil && sec > 0 {
				dayMap[dt] = sec
			}
		}
		rows.Close()
	}
	s.ActiveDays = len(dayMap)
	s.TodaySeconds = dayMap[today]

	// 近 364 天（旧 → 新）
	for i := 0; i < 364; i++ {
		dt := now.AddDate(0, 0, -(363 - i)).Format("2006-01-02")
		s.Days[i] = DayStat{Date: dt, Seconds: dayMap[dt]}
	}

	// 连续学习天数：今日有记录从今日倒推，今日暂无记录则从昨日倒推
	cursor := now
	if dayMap[today] == 0 {
		cursor = now.AddDate(0, 0, -1)
	}
	for {
		if dayMap[cursor.Format("2006-01-02")] <= 0 {
			break
		}
		s.StreakDays++
		cursor = cursor.AddDate(0, 0, -1)
	}

	// 24 小时生物钟
	if rows, err := d.sql.Query(`SELECT hour_of_day, SUM(seconds) FROM current_study_pulses GROUP BY hour_of_day`); err == nil {
		for rows.Next() {
			var hr, sec int
			if err := rows.Scan(&hr, &sec); err == nil && hr >= 0 && hr < 24 {
				s.Hours[hr] = sec
			}
		}
		rows.Close()
	}

	// 模态分布
	if rows, err := d.sql.Query(`SELECT modality, SUM(seconds) FROM current_study_pulses GROUP BY modality`); err == nil {
		for rows.Next() {
			var mod string
			var sec int
			if err := rows.Scan(&mod, &sec); err == nil {
				switch mod {
				case "read":
					s.Modalities.Read = sec
				case "listen":
					s.Modalities.Listen = sec
				case "ebook":
					s.Modalities.Ebook = sec
				}
			}
		}
		rows.Close()
	}

	// Top 课程与书籍
	if rows, err := d.sql.Query(`SELECT
    sp.product_enid,
    COALESCE(NULLIF(TRIM(p.title), ''), sp.product_enid),
    COALESCE(TRIM(p.cover_url), ''),
    SUM(sp.seconds) AS total,
    COALESCE(NULLIF(TRIM(p.category), ''), ''),
    COALESCE(NULLIF(TRIM(p.kind), ''), ''),
    COALESCE(NULLIF(TRIM(p.alias_id), ''), ''),
    COALESCE((
        SELECT sp2.modality
        FROM current_study_pulses sp2
        WHERE sp2.product_enid = sp.product_enid
        GROUP BY sp2.modality
        ORDER BY SUM(sp2.seconds) DESC, MAX(sp2.created_at) DESC
        LIMIT 1
    ), '')
FROM current_study_pulses sp
LEFT JOIN products p ON p.enid = sp.product_enid
WHERE sp.product_enid <> ''
GROUP BY sp.product_enid
ORDER BY total DESC
LIMIT 10`); err == nil {
		for rows.Next() {
			var tp TopProductStat
			if err := rows.Scan(&tp.Enid, &tp.Title, &tp.Cover, &tp.Seconds, &tp.Category, &tp.Kind, &tp.AliasID, &tp.Modality); err == nil {
				if tp.Category == "" && tp.Modality == "ebook" {
					tp.Category = "ebook"
				}
				s.TopProducts = append(s.TopProducts, tp)
			}
		}
		rows.Close()
	}

	return s, nil
}

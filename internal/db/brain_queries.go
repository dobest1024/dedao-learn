package db

import "strings"

// CachedArticleDoc 供本地混合检索引擎使用的已缓存文稿轻量视图。
type CachedArticleDoc struct {
	Kind         string
	Enid         string
	ProductEnid  string
	ProductTitle string
	LessonTitle  string
	Author       string
	Summary      string
	PlainText    string
	UpdatedAt    int64
}

// CachedEliteDoc 供本地混合检索引擎使用的划重点条目。
type CachedEliteDoc struct {
	Kind         string
	Enid         string
	Idx          int
	ProductEnid  string
	ProductTitle string
	LessonTitle  string
	Author       string
	Text         string
}

// ListCachedArticleDocs 列出所有已缓存正文或摘要的单讲（上限 limit 条，按更新时间倒序）。
func (d *DB) ListCachedArticleDocs(limit int, products ...string) ([]CachedArticleDoc, error) {
	if limit <= 0 || limit > 2000 {
		limit = 600
	}
	scope := ""
	var args []any
	if len(products) > 0 {
		scope = " AND a.product_enid IN (?" + strings.Repeat(",?", len(products)-1) + ")"
		for _, id := range products {
			args = append(args, id)
		}
	}
	rows, err := d.sql.Query(`SELECT a.kind, a.enid, a.product_enid,
 COALESCE(p.title, ''), a.title, COALESCE(p.author, ''), a.summary, a.plain_text, a.updated_at
FROM articles a
LEFT JOIN products p ON p.enid = a.product_enid
WHERE (TRIM(a.plain_text) <> '' OR TRIM(a.summary) <> '')`+scope+`
ORDER BY a.updated_at DESC
LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CachedArticleDoc
	for rows.Next() {
		var doc CachedArticleDoc
		if err := rows.Scan(&doc.Kind, &doc.Enid, &doc.ProductEnid, &doc.ProductTitle, &doc.LessonTitle, &doc.Author, &doc.Summary, &doc.PlainText, &doc.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, rows.Err()
}

// ListAllElites 列出所有官方划重点（附带课程与单讲标题）。
func (d *DB) ListAllElites(limit int) ([]CachedEliteDoc, error) {
	if limit <= 0 || limit > 2000 {
		limit = 600
	}
	return d.listElites(limit)
}

// ExportElites 复用与全库检索相同的字段，导出时不截断。
func (d *DB) ExportElites() ([]CachedEliteDoc, error) { return d.listElites(-1) }

func (d *DB) listElites(limit int) ([]CachedEliteDoc, error) {
	rows, err := d.sql.Query(`SELECT e.kind, e.enid, e.idx,
 COALESCE(a.product_enid, ''), COALESCE(p.title, ''), COALESCE(a.title, ''), COALESCE(p.author, ''), e.text
FROM elites e
LEFT JOIN articles a ON a.kind = e.kind AND a.enid = e.enid
LEFT JOIN products p ON p.enid = a.product_enid
WHERE TRIM(e.text) <> ''
ORDER BY e.rowid DESC
LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CachedEliteDoc
	for rows.Next() {
		var doc CachedEliteDoc
		if err := rows.Scan(&doc.Kind, &doc.Enid, &doc.Idx, &doc.ProductEnid, &doc.ProductTitle, &doc.LessonTitle, &doc.Author, &doc.Text); err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, rows.Err()
}

// ListElitesByProduct 列出某课程下全部官方划重点（供 Obsidian 导出使用）。
func (d *DB) ListElitesByProduct(productEnid string) ([]CachedEliteDoc, error) {
	rows, err := d.sql.Query(`SELECT e.kind, e.enid, e.idx,
 COALESCE(a.product_enid, ''), COALESCE(p.title, ''), COALESCE(a.title, ''), COALESCE(p.author, ''), e.text
FROM elites e
JOIN articles a ON a.kind = e.kind AND a.enid = e.enid
LEFT JOIN products p ON p.enid = a.product_enid
WHERE a.product_enid = ? AND TRIM(e.text) <> ''
ORDER BY a.seq ASC, e.idx ASC`, productEnid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CachedEliteDoc
	for rows.Next() {
		var doc CachedEliteDoc
		if err := rows.Scan(&doc.Kind, &doc.Enid, &doc.Idx, &doc.ProductEnid, &doc.ProductTitle, &doc.LessonTitle, &doc.Author, &doc.Text); err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, rows.Err()
}

// WeeklyRawMetrics 近 7 天学习复盘原始统计数据。
type WeeklyRawMetrics struct {
	WeekKey             string           `json:"weekKey"`
	StartDate           string           `json:"startDate"`
	EndDate             string           `json:"endDate"`
	TotalSeconds        int              `json:"totalSeconds"`
	ActiveDays          int              `json:"activeDays"`
	LessonsStudied      int              `json:"lessonsStudied"`
	HighlightsAdded     int              `json:"highlightsAdded"`
	NotesAdded          int              `json:"notesAdded"`
	ActionsCompleted    int              `json:"actionsCompleted"`
	ActionsOpen         int              `json:"actionsOpen"`
	RecentLessons       []WeeklyLesson   `json:"recentLessons"`
	RecentHighlights    []Highlight      `json:"recentHighlights"`
	OpenActions         []ActionItem     `json:"openActions"`
	RecommendedFinishUp []WeeklyFinishUp `json:"recommendedFinishUp"`
}

// WeeklyLesson 本周学习过的单讲摘要。
type WeeklyLesson struct {
	Kind         string `json:"kind"`
	Enid         string `json:"enid"`
	Title        string `json:"title"`
	ProductEnid  string `json:"productEnid"`
	ProductTitle string `json:"productTitle"`
}

// WeeklyFinishUp 已开始但未学完的推荐收尾课程。
type WeeklyFinishUp struct {
	Enid          string `json:"enid"`
	Title         string `json:"title"`
	Author        string `json:"author"`
	Kind          string `json:"kind"`
	Progress      int    `json:"progress"`
	LastStudiedAt int64  `json:"lastStudiedAt"`
}

// CollectWeeklyMetrics 汇总近 7 天学习脉搏、新学单讲、新增划线/笔记、行动项与推荐收尾课程。
func (d *DB) CollectWeeklyMetrics() (WeeklyRawMetrics, error) {
	now := d.now()
	year, week := now.ISOWeek()
	sinceTime := now.AddDate(0, 0, -6)
	sinceDate := sinceTime.Format("2006-01-02")
	sinceUnix := sinceTime.Unix() - 86400 // 宽容覆盖近 7 天

	m := WeeklyRawMetrics{
		WeekKey:             strings.TrimSpace(isoWeekKey(year, week)),
		StartDate:           sinceDate,
		EndDate:             now.Format("2006-01-02"),
		RecentLessons:       []WeeklyLesson{},
		RecentHighlights:    []Highlight{},
		OpenActions:         []ActionItem{},
		RecommendedFinishUp: []WeeklyFinishUp{},
	}

	_ = d.sql.QueryRow(`SELECT COALESCE(SUM(seconds),0), COUNT(DISTINCT day_date) FROM current_study_pulses WHERE day_date >= ?`, sinceDate).
		Scan(&m.TotalSeconds, &m.ActiveDays)

	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM articles WHERE last_studied_at >= ?`, sinceUnix).Scan(&m.LessonsStudied)
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM current_highlights WHERE created_at >= ?`, sinceUnix).Scan(&m.HighlightsAdded)
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM current_highlights WHERE created_at >= ? AND TRIM(note) <> ''`, sinceUnix).Scan(&m.NotesAdded)
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM current_action_items WHERE status='done' AND completed_at >= ?`, sinceUnix).Scan(&m.ActionsCompleted)
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM current_action_items WHERE status='open'`).Scan(&m.ActionsOpen)

	if rows, err := d.sql.Query(`SELECT a.kind, a.enid, a.title, a.product_enid, COALESCE(p.title, '')
FROM articles a LEFT JOIN products p ON p.enid = a.product_enid
WHERE a.last_studied_at >= ?
ORDER BY a.last_studied_at DESC LIMIT 12`, sinceUnix); err == nil {
		for rows.Next() {
			var wl WeeklyLesson
			if err := rows.Scan(&wl.Kind, &wl.Enid, &wl.Title, &wl.ProductEnid, &wl.ProductTitle); err == nil {
				m.RecentLessons = append(m.RecentLessons, wl)
			}
		}
		rows.Close()
	}

	if rows, err := d.sql.Query(`SELECT `+highlightCols+` FROM current_highlights WHERE created_at >= ? ORDER BY created_at DESC LIMIT 12`, sinceUnix); err == nil {
		for rows.Next() {
			if h, err := scanHighlight(rows); err == nil {
				m.RecentHighlights = append(m.RecentHighlights, h)
			}
		}
		rows.Close()
	}

	if openActs, err := d.ListActionItems("open", ""); err == nil {
		if len(openActs) > 10 {
			openActs = openActs[:10]
		}
		m.OpenActions = openActs
	}

	// 已开始但未学完的课程（progress 1..94 或有最近学习时间但未完结）
	if rows, err := d.sql.Query(`SELECT enid, title, author, kind, progress, last_studied_at
FROM products
WHERE in_library=1 AND is_finished=0 AND (progress BETWEEN 1 AND 95 OR last_studied_at > 0) AND progress < 100
ORDER BY progress DESC, last_studied_at DESC
LIMIT 5`); err == nil {
		for rows.Next() {
			var fu WeeklyFinishUp
			if err := rows.Scan(&fu.Enid, &fu.Title, &fu.Author, &fu.Kind, &fu.Progress, &fu.LastStudiedAt); err == nil {
				m.RecommendedFinishUp = append(m.RecommendedFinishUp, fu)
			}
		}
		rows.Close()
	}

	return m, nil
}

func isoWeekKey(year, week int) string {
	y := year
	w := week
	buf := []byte{'0', '0', '0', '0', '-', 'W', '0', '0'}
	buf[0] = byte('0' + (y/1000)%10)
	buf[1] = byte('0' + (y/100)%10)
	buf[2] = byte('0' + (y/10)%10)
	buf[3] = byte('0' + y%10)
	buf[6] = byte('0' + (w/10)%10)
	buf[7] = byte('0' + w%10)
	return string(buf)
}

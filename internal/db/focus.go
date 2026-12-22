package db

import (
	"database/sql"
	"errors"
	"strings"
)

// CountMentalModels 返回已沉淀的思维模型数量（表不存在或查询失败返回 0）。
func (d *DB) CountMentalModels() int {
	return d.countTableRows(`SELECT COUNT(1) FROM current_mental_models`)
}

// CountStudyTopics 返回主题学习数量（表不存在或查询失败返回 0）。
func (d *DB) CountStudyTopics() int {
	return d.countTableRows(`SELECT COUNT(1) FROM current_study_topics`)
}

func (d *DB) countTableRows(query string) int {
	var n int
	if err := d.sql.QueryRow(query).Scan(&n); err != nil {
		return 0
	}
	return n
}

// ResumeLesson 「今日学习台」一键续学目标。
type ResumeLesson struct {
	ProductEnid    string  `json:"productEnid"`
	ProductTitle   string  `json:"productTitle"`
	ProductKind    string  `json:"productKind"`
	Cover          string  `json:"cover"`
	LessonKind     string  `json:"lessonKind"`
	LessonEnid     string  `json:"lessonEnid"`
	LessonTitle    string  `json:"lessonTitle"`
	Reason         string  `json:"reason"` // "continue" | "next"
	ListenPosition float64 `json:"listenPosition"`
	Progress       int     `json:"progress"`
}

// FindResumeLesson 找到最近学习的非电子书课程中应继续学习的一讲：
// 最近学习的一讲未读完且有断点 → continue；否则取其后第一条未读 → next；再否则取该课第一条未读；全无返回 nil,nil。
func (d *DB) FindResumeLesson() (*ResumeLesson, error) {
	p, err := scanProduct(d.sql.QueryRow(`SELECT ` + productCols + ` FROM products WHERE kind<>'ebook' AND last_studied_at>0 ORDER BY last_studied_at DESC LIMIT 1`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	articles, err := d.ListProductArticles(p.Enid)
	if err != nil {
		return nil, err
	}
	valid := make([]ArticleRow, 0, len(articles))
	for _, a := range articles {
		if strings.TrimSpace(a.Enid) != "" {
			valid = append(valid, a)
		}
	}
	if len(valid) == 0 {
		return nil, nil
	}

	build := func(a ArticleRow, reason string) *ResumeLesson {
		return &ResumeLesson{
			ProductEnid:    p.Enid,
			ProductTitle:   p.Title,
			ProductKind:    p.Kind,
			Cover:          p.Cover,
			LessonKind:     nz(a.Kind, "course"),
			LessonEnid:     a.Enid,
			LessonTitle:    a.Title,
			Reason:         reason,
			ListenPosition: a.ListenPosition,
			Progress:       p.Progress,
		}
	}

	lastIdx := -1
	var lastAt int64
	for i, a := range valid {
		if a.LastStudiedAt > lastAt {
			lastAt = a.LastStudiedAt
			lastIdx = i
		}
	}
	if lastIdx >= 0 {
		cur := valid[lastIdx]
		if !cur.IsRead && cur.ListenPosition > 0 {
			return build(cur, "continue"), nil
		}
		for _, a := range valid[lastIdx+1:] {
			if !a.IsRead {
				return build(a, "next"), nil
			}
		}
	}
	for _, a := range valid {
		if !a.IsRead {
			return build(a, "next"), nil
		}
	}
	return nil, nil
}

// StudyEvidence 不以缓存时间推断学习经历。
func (d *DB) StudyEvidence(product, kind, lesson string) (bool, int64) {
	var at int64
	var read bool
	if kind != "ebook" {
		_ = d.sql.QueryRow(`SELECT is_read OR listen_position>0,last_studied_at FROM articles WHERE kind=? AND enid=? AND product_enid=?`, kind, lesson, product).Scan(&read, &at)
	}
	var pulse int64
	_ = d.sql.QueryRow(`SELECT COALESCE(MAX(created_at),0) FROM current_study_pulses WHERE product_enid=? AND lesson_enid=? AND seconds>0`, product, lesson).Scan(&pulse)
	return read || pulse > 0, max(at, pulse)
}

// RecentReleases 只汇总本地已同步目录中仍在书房、近期学习过且有新讲的课程。
func (d *DB) RecentReleases(since, now int64) ([]ResumeLesson, error) {
	rows, err := d.sql.Query(`SELECT p.enid,p.title,a.kind,a.enid,a.title FROM articles a JOIN products p ON p.enid=a.product_enid
 WHERE p.in_library=1 AND (p.is_pinned=1 OR p.last_studied_at>0) AND a.publish_time BETWEEN ? AND ? AND a.is_read=0 AND a.seq>=0
 ORDER BY a.publish_time DESC LIMIT 5`, since, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ResumeLesson{}
	for rows.Next() {
		var a ResumeLesson
		if err := rows.Scan(&a.ProductEnid, &a.ProductTitle, &a.LessonKind, &a.LessonEnid, &a.LessonTitle); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

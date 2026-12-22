package db

import (
	"database/sql"
	"errors"
	"strings"
)

// ───── 专题研究本（NotebookLM 模式）─────

// StudyTopic 专题研究本。
type StudyTopic struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	LivingDoc   string `json:"livingDoc"`
	SourceCount int    `json:"sourceCount"`
	ThreadCount int    `json:"threadCount"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

// StudyTopicSource 专题资料篮中的一条资料。
type StudyTopicSource struct {
	ID          string `json:"id"`
	TopicID     string `json:"topicId"`
	SourceKind  string `json:"sourceKind"` // "course" | "lesson" | "odob" | "ebook" | "ebook_chapter" | "highlight" | "note"
	ProductEnid string `json:"productEnid"`
	LessonKind  string `json:"lessonKind"`
	LessonEnid  string `json:"lessonEnid"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Snippet     string `json:"snippet"`
	AddedAt     int64  `json:"addedAt"`
}

// StudyTopicPatch 专题局部更新。
type StudyTopicPatch struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	LivingDoc   *string `json:"livingDoc"`
}

var validTopicSourceKinds = map[string]bool{
	"course": true, "lesson": true, "odob": true, "ebook": true, "ebook_chapter": true, "highlight": true, "note": true,
}

// CreateStudyTopic 新建专题。
func (d *DB) CreateStudyTopic(title, description string) (StudyTopic, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return StudyTopic{}, errors.New("专题标题不能为空")
	}
	now := d.now().Unix()
	t := StudyTopic{ID: newPrefixedID("tp_"), Title: truncRunes(title, 120), Description: strings.TrimSpace(description), CreatedAt: now, UpdatedAt: now}
	_, err := d.sql.Exec(`INSERT INTO study_topics(owner,id,title,description,living_doc,created_at,updated_at) VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?)`,
		t.ID, t.Title, t.Description, "", now, now)
	return t, err
}

const topicSelect = `SELECT t.id, t.title, t.description, t.living_doc, t.created_at, t.updated_at,
 (SELECT COUNT(1) FROM current_study_topic_sources s WHERE s.topic_id=t.id),
 (SELECT COUNT(1) FROM current_ai_threads a WHERE a.kind='topic' AND a.target_key=t.id)
FROM current_study_topics t`

func scanTopic(sc interface{ Scan(...any) error }) (StudyTopic, error) {
	var t StudyTopic
	err := sc.Scan(&t.ID, &t.Title, &t.Description, &t.LivingDoc, &t.CreatedAt, &t.UpdatedAt, &t.SourceCount, &t.ThreadCount)
	return t, err
}

// GetStudyTopic 读取专题。
func (d *DB) GetStudyTopic(id string) (StudyTopic, error) {
	t, err := scanTopic(d.sql.QueryRow(topicSelect+` WHERE t.id=?`, strings.TrimSpace(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return StudyTopic{}, ErrNotFound
	}
	return t, err
}

// ListStudyTopics 列出全部专题（最近更新优先）。
func (d *DB) ListStudyTopics() ([]StudyTopic, error) {
	rows, err := d.sql.Query(topicSelect + ` ORDER BY t.updated_at DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StudyTopic{}
	for rows.Next() {
		t, err := scanTopic(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// UpdateStudyTopic 局部更新专题。
func (d *DB) UpdateStudyTopic(id string, p StudyTopicPatch) (StudyTopic, error) {
	t, err := d.GetStudyTopic(id)
	if err != nil {
		return StudyTopic{}, err
	}
	if p.Title != nil {
		nt := strings.TrimSpace(*p.Title)
		if nt == "" {
			return StudyTopic{}, errors.New("专题标题不能为空")
		}
		t.Title = truncRunes(nt, 120)
	}
	if p.Description != nil {
		t.Description = strings.TrimSpace(*p.Description)
	}
	if p.LivingDoc != nil {
		t.LivingDoc = *p.LivingDoc
	}
	t.UpdatedAt = d.now().Unix()
	if _, err := d.sql.Exec(`UPDATE study_topics SET title=?, description=?, living_doc=?, updated_at=? WHERE owner=(SELECT scope FROM learning_account) AND id=?`,
		t.Title, t.Description, t.LivingDoc, t.UpdatedAt, t.ID); err != nil {
		return StudyTopic{}, err
	}
	return d.GetStudyTopic(t.ID)
}

// TouchStudyTopic 刷新专题更新时间。
func (d *DB) TouchStudyTopic(id string) {
	_, _ = d.sql.Exec(`UPDATE study_topics SET updated_at=? WHERE owner=(SELECT scope FROM learning_account) AND id=?`, d.now().Unix(), id)
}

// DeleteStudyTopic 删除专题及其资料与对话线程。
func (d *DB) DeleteStudyTopic(id string) error {
	id = strings.TrimSpace(id)
	res, err := d.sql.Exec(`DELETE FROM study_topics WHERE owner=(SELECT scope FROM learning_account) AND id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	_, _ = d.sql.Exec(`DELETE FROM study_topic_sources WHERE owner=(SELECT scope FROM learning_account) AND topic_id=?`, id)
	if threads, err := d.ListAIThreads("topic", id, 500); err == nil {
		for _, th := range threads {
			_ = d.DeleteAIThread(th.ID)
		}
	}
	return nil
}

// AddStudyTopicSource 向专题资料篮添加资料（同一 kind+product+lesson 去重，重复添加返回已有记录）。
func (d *DB) AddStudyTopicSource(src StudyTopicSource) (StudyTopicSource, error) {
	src.TopicID = strings.TrimSpace(src.TopicID)
	if _, err := d.GetStudyTopic(src.TopicID); err != nil {
		return StudyTopicSource{}, err
	}
	src.SourceKind = strings.TrimSpace(src.SourceKind)
	if !validTopicSourceKinds[src.SourceKind] {
		return StudyTopicSource{}, errors.New("sourceKind 必须为 course|lesson|odob|ebook|ebook_chapter|highlight|note")
	}
	src.ProductEnid = strings.TrimSpace(src.ProductEnid)
	src.LessonKind = strings.TrimSpace(src.LessonKind)
	src.LessonEnid = strings.TrimSpace(src.LessonEnid)
	src.Title = strings.TrimSpace(src.Title)
	if src.Title == "" {
		src.Title = nz(src.LessonEnid, src.ProductEnid)
	}
	if src.Title == "" && src.SourceKind != "note" {
		return StudyTopicSource{}, errors.New("资料缺少标题或标识")
	}
	if src.Title == "" {
		src.Title = truncRunes(strings.TrimSpace(src.Snippet), 30)
	}
	if src.SourceKind != "note" {
		var existing StudyTopicSource
		err := d.sql.QueryRow(`SELECT id,topic_id,source_kind,product_enid,lesson_kind,lesson_enid,title,author,snippet,added_at FROM current_study_topic_sources
WHERE topic_id=? AND source_kind=? AND product_enid=? AND lesson_enid=?`, src.TopicID, src.SourceKind, src.ProductEnid, src.LessonEnid).
			Scan(&existing.ID, &existing.TopicID, &existing.SourceKind, &existing.ProductEnid, &existing.LessonKind, &existing.LessonEnid, &existing.Title, &existing.Author, &existing.Snippet, &existing.AddedAt)
		if err == nil {
			return existing, nil
		}
	}
	src.ID = newPrefixedID("ts_")
	src.AddedAt = d.now().Unix()
	if _, err := d.sql.Exec(`INSERT INTO study_topic_sources(owner,id,topic_id,source_kind,product_enid,lesson_kind,lesson_enid,title,author,snippet,added_at) VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?)`,
		src.ID, src.TopicID, src.SourceKind, src.ProductEnid, src.LessonKind, src.LessonEnid, src.Title, strings.TrimSpace(src.Author), strings.TrimSpace(src.Snippet), src.AddedAt); err != nil {
		return StudyTopicSource{}, err
	}
	d.TouchStudyTopic(src.TopicID)
	return src, nil
}

// ListStudyTopicSources 列出专题资料（添加顺序）。
func (d *DB) ListStudyTopicSources(topicID string) ([]StudyTopicSource, error) {
	rows, err := d.sql.Query(`SELECT id,topic_id,source_kind,product_enid,lesson_kind,lesson_enid,title,author,snippet,added_at FROM current_study_topic_sources
WHERE topic_id=? ORDER BY added_at ASC, local_row ASC`, strings.TrimSpace(topicID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StudyTopicSource{}
	for rows.Next() {
		var s StudyTopicSource
		if err := rows.Scan(&s.ID, &s.TopicID, &s.SourceKind, &s.ProductEnid, &s.LessonKind, &s.LessonEnid, &s.Title, &s.Author, &s.Snippet, &s.AddedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// DeleteStudyTopicSource 移除专题资料。
func (d *DB) DeleteStudyTopicSource(topicID, sourceID string) error {
	res, err := d.sql.Exec(`DELETE FROM study_topic_sources WHERE owner=(SELECT scope FROM learning_account) AND topic_id=? AND id=?`, strings.TrimSpace(topicID), strings.TrimSpace(sourceID))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	d.TouchStudyTopic(topicID)
	return nil
}

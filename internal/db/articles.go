package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// Run 富文本片段（与 CONTRACT §3/§4 一致）。
type Run struct {
	Text      string `json:"text"`
	Bold      bool   `json:"bold,omitempty"`
	Highlight bool   `json:"highlight,omitempty"`
	Link      string `json:"link,omitempty"`
}

// Block 结构化文稿块（与 CONTRACT §3/§4 一致）。
type Block struct {
	Type   string  `json:"type"`
	Level  int     `json:"level,omitempty"`
	Text   string  `json:"text"`
	Runs   []Run   `json:"runs,omitempty"`
	Items  [][]Run `json:"items,omitempty"`
	URL    string  `json:"url,omitempty"`
	Legend string  `json:"legend,omitempty"`
	Width  int     `json:"width,omitempty"`
	Height int     `json:"height,omitempty"`
}

// Lesson 单讲概要（CONTRACT §4）。
type Lesson struct {
	Enid           string  `json:"enid"`
	Kind           string  `json:"kind"`
	Title          string  `json:"title"`
	Summary        string  `json:"summary"`
	OrderNum       int     `json:"orderNum"`
	Duration       int     `json:"duration"`
	PublishTime    int64   `json:"publishTime"`
	IsRead         bool    `json:"isRead"`
	IsFreeTry      bool    `json:"isFreeTry"`
	HasVideo       bool    `json:"hasVideo"`
	HighlightCount int     `json:"highlightCount"`
	AudioCached    bool    `json:"audioCached"`
	ContentCached  bool    `json:"contentCached"`
	ListenPosition float64 `json:"listenPosition"`
}

// ArticleRow 单讲持久化完整记录。
type ArticleRow struct {
	Kind           string
	Enid           string
	ProductEnid    string
	ChapterID      string
	OrderNum       int
	Seq            int
	Title          string
	Summary        string
	PublishTime    int64
	Duration       int
	HasVideo       bool
	IsRead         bool
	IsFreeTry      bool
	AudioAliasID   string
	LocalAudioPath string
	ListenPosition float64
	BlocksJSON     string
	PlainText      string
	DetailJSON     string
	LastStudiedAt  int64
	UpdatedAt      int64
	HighlightCount int
}

// IsContentCached 判断单讲完整正文是否已落盘 SQLite（听书公开导读摘要降级块不计为完整文稿已缓存）。
func (a ArticleRow) IsContentCached() bool {
	b := strings.TrimSpace(a.BlocksJSON)
	if b == "" || b == "[]" || b == "null" {
		return false
	}
	if a.DetailJSON != "" {
		var meta struct {
			IsSummaryFallback bool `json:"isSummaryFallback"`
		}
		if json.Unmarshal([]byte(a.DetailJSON), &meta) == nil && meta.IsSummaryFallback {
			return false
		}
	}
	return true
}

// ToLesson 转为 API Lesson DTO。
func (a ArticleRow) ToLesson() Lesson {
	return Lesson{
		Enid:           a.Enid,
		Kind:           nz(a.Kind, "course"),
		Title:          a.Title,
		Summary:        a.Summary,
		OrderNum:       a.OrderNum,
		Duration:       a.Duration,
		PublishTime:    a.PublishTime,
		IsRead:         a.IsRead,
		IsFreeTry:      a.IsFreeTry,
		HasVideo:       a.HasVideo,
		HighlightCount: a.HighlightCount,
		AudioCached:    a.LocalAudioPath != "",
		ContentCached:  a.IsContentCached(),
		ListenPosition: a.ListenPosition,
	}
}

const articleCols = `a.kind,a.enid,a.product_enid,a.chapter_id,a.order_num,a.seq,a.title,a.summary,a.publish_time,a.duration,a.has_video,a.is_read,a.is_free_try,a.audio_alias_id,a.local_audio_path,a.listen_position,a.blocks_json,a.plain_text,a.detail_json,a.last_studied_at,a.updated_at,
(SELECT COUNT(1) FROM current_highlights h WHERE h.lesson_kind=a.kind AND h.lesson_enid=a.enid)`

func scanArticle(sc interface{ Scan(...any) error }) (ArticleRow, error) {
	var a ArticleRow
	var hv, ir, ift int
	err := sc.Scan(&a.Kind, &a.Enid, &a.ProductEnid, &a.ChapterID, &a.OrderNum, &a.Seq, &a.Title, &a.Summary, &a.PublishTime, &a.Duration, &hv, &ir, &ift, &a.AudioAliasID, &a.LocalAudioPath, &a.ListenPosition, &a.BlocksJSON, &a.PlainText, &a.DetailJSON, &a.LastStudiedAt, &a.UpdatedAt, &a.HighlightCount)
	a.HasVideo = hv == 1
	a.IsRead = ir == 1
	a.IsFreeTry = ift == 1
	return a, err
}

// SyncCourseArticles 同步课程/合集下的单讲目录（保留本地已读、播放位置、离线路径、已缓存正文）。
func (d *DB) SyncCourseArticles(productEnid string, rows []ArticleRow) error {
	return d.saveCourseArticles(productEnid, rows, true)
}

// MergeCourseArticles 在上游只返回部分讲次时保留已有目录。
func (d *DB) MergeCourseArticles(productEnid string, rows []ArticleRow) error {
	return d.saveCourseArticles(productEnid, rows, false)
}

func (d *DB) saveCourseArticles(productEnid string, rows []ArticleRow, complete bool) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := d.now().Unix()
	// 完整目录中消失的讲次保留正文与笔记，负序号表示不参与导航和进度。
	if len(rows) == 0 {
		return nil
	}
	var previousCount int64
	nextSeq := 0
	if complete {
		result, err := tx.Exec(`UPDATE articles SET seq=-1 WHERE product_enid=? AND seq>=0`, productEnid)
		if err != nil {
			return err
		}
		previousCount, err = result.RowsAffected()
		if err != nil {
			return err
		}
	} else {
		var maxSeq int
		if err := tx.QueryRow(`SELECT COALESCE(MAX(seq), -1) FROM articles WHERE product_enid=? AND seq>=0`, productEnid).Scan(&maxSeq); err != nil {
			return err
		}
		nextSeq = maxSeq + 1
	}
	seqUpdate := `seq=excluded.seq`
	if !complete {
		seqUpdate = `seq=CASE WHEN articles.seq>=0 THEN articles.seq ELSE excluded.seq END`
	}
	for i, a := range rows {
		if a.Enid == "" {
			return errors.New("课程目录缺少讲次 ID")
		}
		kind := nz(a.Kind, "course")
		seqVal := i
		if !complete {
			seqVal = nextSeq + i
		}
		_, err := tx.Exec(`INSERT INTO articles(kind,enid,product_enid,chapter_id,order_num,seq,title,summary,publish_time,duration,has_video,is_read,is_free_try,audio_alias_id,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(kind,enid) DO UPDATE SET
 product_enid=excluded.product_enid,
 chapter_id=excluded.chapter_id,
 order_num=excluded.order_num,
 `+seqUpdate+`,
 title=excluded.title,
 summary=CASE WHEN excluded.summary<>'' THEN excluded.summary ELSE articles.summary END,
 publish_time=CASE WHEN excluded.publish_time<>0 THEN excluded.publish_time ELSE articles.publish_time END,
 duration=CASE WHEN excluded.duration<>0 THEN excluded.duration ELSE articles.duration END,
 has_video=MAX(articles.has_video, excluded.has_video),
 is_read=MAX(articles.is_read, excluded.is_read),
 is_free_try=excluded.is_free_try,
 audio_alias_id=CASE WHEN excluded.audio_alias_id<>'' THEN excluded.audio_alias_id ELSE articles.audio_alias_id END,
 updated_at=excluded.updated_at`,
			kind, a.Enid, productEnid, a.ChapterID, a.OrderNum, seqVal, a.Title, a.Summary, a.PublishTime, a.Duration, b2i(a.HasVideo), b2i(a.IsRead), b2i(a.IsFreeTry), a.AudioAliasID, now)
		if err != nil {
			return err
		}
	}
	if nz(rows[0].Kind, "course") == "course" {
		if err := updateCourseProgress(tx, productEnid, complete && (previousCount == 0 || previousCount == int64(len(rows)))); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// 缺页时按已发布讲数计算。目录规模未变时保留其他端同步来的较高进度。
func updateCourseProgress(tx *sql.Tx, id string, keepRemote bool) error {
	_, err := tx.Exec(`WITH stats AS (
        SELECT COUNT(*) AS n, COALESCE(SUM(is_read),0) AS learned
        FROM articles WHERE product_enid=? AND seq>=0
    )
    UPDATE products SET progress=MAX(
        CASE WHEN ? AND publish_count<=(SELECT n FROM stats) THEN progress ELSE 0 END,
        (SELECT learned*100/MAX(n,publish_count,1) FROM stats)
    ) WHERE enid=?`, id, keepRemote, id)
	return err
}

// SaveLessonContent 在打开单讲时把结构化 blocks、纯文本、elite 划重点写入 DB 并更新 FTS5 索引。
func (d *DB) SaveLessonContent(a ArticleRow, blocks []Block) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	kind := nz(a.Kind, "course")
	now := d.now().Unix()
	bjs, err := json.Marshal(blocks)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO articles(kind,enid,product_enid,chapter_id,order_num,title,summary,publish_time,duration,has_video,is_read,is_free_try,audio_alias_id,blocks_json,plain_text,detail_json,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(kind,enid) DO UPDATE SET
 product_enid=CASE WHEN excluded.product_enid<>'' THEN excluded.product_enid ELSE articles.product_enid END,
 title=CASE WHEN excluded.title<>'' THEN excluded.title ELSE articles.title END,
 summary=CASE WHEN excluded.summary<>'' THEN excluded.summary ELSE articles.summary END,
 publish_time=CASE WHEN excluded.publish_time<>0 THEN excluded.publish_time ELSE articles.publish_time END,
 duration=CASE WHEN excluded.duration<>0 THEN excluded.duration ELSE articles.duration END,
 has_video=MAX(articles.has_video, excluded.has_video),
 is_free_try=excluded.is_free_try,
 audio_alias_id=CASE WHEN excluded.audio_alias_id<>'' THEN excluded.audio_alias_id ELSE articles.audio_alias_id END,
 blocks_json=excluded.blocks_json,
 plain_text=excluded.plain_text,
 detail_json=CASE WHEN excluded.detail_json<>'' THEN excluded.detail_json ELSE articles.detail_json END,
 updated_at=excluded.updated_at`,
		kind, a.Enid, a.ProductEnid, a.ChapterID, a.OrderNum, a.Title, a.Summary, a.PublishTime, a.Duration, b2i(a.HasVideo), b2i(a.IsRead), b2i(a.IsFreeTry), a.AudioAliasID, string(bjs), a.PlainText, a.DetailJSON, now)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM elites WHERE kind=? AND enid=?`, kind, a.Enid); err != nil {
		return err
	}
	eidx := 0
	for _, b := range blocks {
		if b.Type == "elite" && b.Text != "" {
			if _, err := tx.Exec(`INSERT INTO elites(kind,enid,idx,text) VALUES(?,?,?,?)`, kind, a.Enid, eidx, b.Text); err != nil {
				return err
			}
			eidx++
		}
	}
	// 读取最新 product_enid / title 以保证 FTS 完整
	var prodEnid, title string
	_ = tx.QueryRow(`SELECT product_enid, title FROM articles WHERE kind=? AND enid=?`, kind, a.Enid).Scan(&prodEnid, &title)
	if err := indexDoc(tx, "article", kind+":"+a.Enid, prodEnid, title, a.PlainText); err != nil {
		return err
	}
	return tx.Commit()
}

// GetArticle 获取单讲记录。
func (d *DB) GetArticle(kind, enid string) (ArticleRow, error) {
	a, err := scanArticle(d.sql.QueryRow(`SELECT `+articleCols+` FROM articles a WHERE a.kind=? AND a.enid=?`, nz(kind, "course"), enid))
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// GetOdobArticle 按 audio_alias_id 或商品 topic_encode_id（enid）双向查找单本听书文稿记录。
func (d *DB) GetOdobArticle(id string) (ArticleRow, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ArticleRow{}, ErrNotFound
	}

	var fallback *ArticleRow
	consider := func(a ArticleRow) (ArticleRow, bool) {
		if strings.TrimSpace(a.BlocksJSON) != "" {
			return a, true
		}
		if fallback == nil {
			cp := a
			fallback = &cp
		}
		return ArticleRow{}, false
	}

	if a, err := d.GetArticle("odob", id); err == nil {
		if hit, ok := consider(a); ok {
			return hit, nil
		}
	}

	prod, prodErr := d.GetProduct(id)
	isGroup := prodErr == nil && prod.Kind == "odobGroup"

	if prodErr == nil && !isGroup && prod.AliasID != "" && prod.AliasID != id {
		if a, err := d.GetArticle("odob", prod.AliasID); err == nil {
			if hit, ok := consider(a); ok {
				return hit, nil
			}
		}
	}

	if a, err := scanArticle(d.sql.QueryRow(`SELECT `+articleCols+` FROM articles a WHERE a.kind='odob' AND a.audio_alias_id=? ORDER BY LENGTH(a.blocks_json) DESC, a.updated_at DESC LIMIT 1`, id)); err == nil {
		if hit, ok := consider(a); ok {
			return hit, nil
		}
	}

	if !isGroup {
		var cnt int
		_ = d.sql.QueryRow(`SELECT COUNT(1) FROM articles WHERE kind='odob' AND product_enid=?`, id).Scan(&cnt)
		if cnt == 1 {
			if a, err := scanArticle(d.sql.QueryRow(`SELECT `+articleCols+` FROM articles a WHERE a.kind='odob' AND a.product_enid=? LIMIT 1`, id)); err == nil {
				if hit, ok := consider(a); ok {
					return hit, nil
				}
			}
		}
	}

	if pByAlias, err := d.GetProductByEnidOrAlias(id); err == nil && pByAlias.Kind != "odobGroup" && pByAlias.Enid != "" && pByAlias.Enid != id {
		if a, aErr := d.GetArticle("odob", pByAlias.Enid); aErr == nil {
			if hit, ok := consider(a); ok {
				return hit, nil
			}
		}
	}

	if fallback != nil {
		return *fallback, nil
	}
	return ArticleRow{}, ErrNotFound
}

// ListProductArticles 获取某课程下所有单讲（按 seq 升序）。
func (d *DB) ListProductArticles(productEnid string) ([]ArticleRow, error) {
	rows, err := d.sql.Query(`SELECT `+articleCols+` FROM articles a WHERE a.product_enid=? AND a.seq>=0 ORDER BY a.seq ASC, a.order_num ASC`, productEnid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ArticleRow{}
	for rows.Next() {
		a, err := scanArticle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Neighbors 返回同一课程下的上一讲、下一讲 enid。
func (d *DB) Neighbors(kind, enid string) (prev, next string) {
	a, err := d.GetArticle(kind, enid)
	if err != nil || a.ProductEnid == "" {
		return "", ""
	}
	list, err := d.ListProductArticles(a.ProductEnid)
	if err != nil {
		return "", ""
	}
	for i, it := range list {
		if it.Enid == enid && it.Kind == a.Kind {
			if i > 0 {
				prev = list[i-1].Enid
			}
			if i+1 < len(list) {
				next = list[i+1].Enid
			}
			return prev, next
		}
	}
	return "", ""
}

// SaveLessonProgress 更新收听断点、时长与已读状态，同时更新所属课程最近学习时间与本地完课进度。
func (d *DB) SaveLessonProgress(kind, enid string, position float64, duration int, read *bool) error {
	kind = nz(kind, "course")
	now := d.now().Unix()
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 确保存在行
	if _, err := tx.Exec(`INSERT INTO articles(kind,enid,updated_at) VALUES(?,?,?) ON CONFLICT(kind,enid) DO NOTHING`, kind, enid, now); err != nil {
		return err
	}
	if position >= 0 {
		if _, err := tx.Exec(`UPDATE articles SET listen_position=?, last_studied_at=?, updated_at=? WHERE kind=? AND enid=?`, position, now, now, kind, enid); err != nil {
			return err
		}
	}
	if duration > 0 {
		if _, err := tx.Exec(`UPDATE articles SET duration=? WHERE kind=? AND enid=?`, duration, kind, enid); err != nil {
			return err
		}
	}
	if read != nil {
		if _, err := tx.Exec(`UPDATE articles SET is_read=?, last_studied_at=?, updated_at=? WHERE kind=? AND enid=?`, b2i(*read), now, now, kind, enid); err != nil {
			return err
		}
	}
	var prodEnid string
	_ = tx.QueryRow(`SELECT product_enid FROM articles WHERE kind=? AND enid=?`, kind, enid).Scan(&prodEnid)
	if prodEnid != "" {
		_, _ = tx.Exec(`UPDATE products SET last_studied_at=MAX(last_studied_at,?) WHERE enid=?`, now, prodEnid)
		if kind == "course" {
			if read != nil {
				if err := updateCourseProgress(tx, prodEnid, *read); err != nil {
					return err
				}
			} else {
				// 仅听课进度心跳（未改变 is_read）时不降低已有云端/本地完课进度。
				if _, err := tx.Exec(`WITH stats AS (
        SELECT COUNT(*) AS n, COALESCE(SUM(is_read),0) AS learned
        FROM articles WHERE product_enid=? AND seq>=0
    )
    UPDATE products SET progress=MAX(
        progress,
        (SELECT learned*100/MAX(n,publish_count,1) FROM stats)
    ) WHERE enid=?`, prodEnid, prodEnid); err != nil {
					return err
				}
			}
		} else {
			var total, readCnt int
			_ = tx.QueryRow(`SELECT COUNT(1), COALESCE(SUM(is_read),0) FROM articles WHERE product_enid=?`, prodEnid).Scan(&total, &readCnt)
			if total > 0 && readCnt > 0 {
				prog := readCnt * 100 / total
				if prog > 100 {
					prog = 100
				}
				_, _ = tx.Exec(`UPDATE products SET progress=MAX(progress,?) WHERE enid=?`, prog, prodEnid)
			}
		}
	}
	return tx.Commit()
}

// SetLocalAudioPath 记录单讲离线 MP3 路径。
func (d *DB) SetLocalAudioPath(kind, enid, path string) error {
	kind = nz(kind, "course")
	now := d.now().Unix()
	_, err := d.sql.Exec(`INSERT INTO articles(kind,enid,local_audio_path,updated_at) VALUES(?,?,?,?)
ON CONFLICT(kind,enid) DO UPDATE SET local_audio_path=excluded.local_audio_path, updated_at=excluded.updated_at`, kind, enid, path, now)
	return err
}

// LastLessonForProduct 返回某课程最近学习的一讲（若有）。
func (d *DB) LastLessonForProduct(productEnid string) (enid, title string, ok bool) {
	err := d.sql.QueryRow(`SELECT enid, title FROM articles WHERE product_enid=? AND seq>=0 AND (last_studied_at>0 OR listen_position>0 OR is_read=1) ORDER BY last_studied_at DESC, seq DESC LIMIT 1`, productEnid).Scan(&enid, &title)
	if err != nil || enid == "" {
		return "", "", false
	}
	return enid, title, true
}

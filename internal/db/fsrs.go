package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// FSRS-4.5 默认权重参数（17 参数标准集）。
var fsrsW = [17]float64{
	0.4872, 1.4003, 3.7145, 13.8206,
	5.1618, 1.2298, 0.8975, 0.031,
	1.6474, 0.1367, 1.0461, 2.1072,
	0.0793, 0.3246, 1.587, 0.2272,
	2.8755,
}

const (
	fsrsRequestRetention = 0.9
	fsrsDecay            = -0.5
	fsrsFactor           = 19.0 / 81.0 // 0.9^(1/-0.5) - 1
)

// ReviewCardState FSRS 卡片状态：0=New, 1=Learning, 2=Review, 3=Relearning。
const (
	CardStateNew        = 0
	CardStateLearning   = 1
	CardStateReview     = 2
	CardStateRelearning = 3
)

// ReviewCard 间隔重复复习卡片（FSRS-4.5）。
type ReviewCard struct {
	ID               string             `json:"id"`
	SourceType       string             `json:"sourceType"` // "highlight" | "feynman" | "manual"
	SourceID         string             `json:"sourceId,omitempty"`
	ProductEnid      string             `json:"productEnid"`
	ProductTitle     string             `json:"productTitle"`
	LessonKind       string             `json:"lessonKind"`
	LessonEnid       string             `json:"lessonEnid"`
	LessonTitle      string             `json:"lessonTitle"`
	Author           string             `json:"author"`
	BlockIndex       int                `json:"blockIndex"`
	AudioTime        float64            `json:"audioTime"`
	Front            string             `json:"front"`
	Back             string             `json:"back"`
	Stability        float64            `json:"stability"`
	Difficulty       float64            `json:"difficulty"`
	Reps             int                `json:"reps"`
	Lapses           int                `json:"lapses"`
	State            int                `json:"state"`
	DueAt            int64              `json:"dueAt"`
	LastReviewAt     int64              `json:"lastReviewAt"`
	CreatedAt        int64              `json:"createdAt"`
	IntervalPreviews map[string]float64 `json:"intervalPreviews,omitempty"`
}

// ReviewDueResponse GET /api/review/due 响应结构。
type ReviewDueResponse struct {
	DueCount      int          `json:"dueCount"`
	ReviewedToday int          `json:"reviewedToday"`
	TotalCards    int          `json:"totalCards"`
	Cards         []ReviewCard `json:"cards"`
}

// FSRSStepResult 单次评分后的 FSRS 状态转移结果。
type FSRSStepResult struct {
	Stability    float64
	Difficulty   float64
	Reps         int
	Lapses       int
	State        int
	IntervalDays float64
	DueAt        int64
}

func newReviewCardID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("rc_%d_%s", time.Now().UnixMilli(), hex.EncodeToString(b[:]))
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func fsrsInitStability(rating int) float64 {
	if rating < 1 {
		rating = 1
	}
	if rating > 4 {
		rating = 4
	}
	return math.Max(0.1, fsrsW[rating-1])
}

func fsrsInitDifficulty(rating int) float64 {
	d := fsrsW[4] - fsrsW[5]*float64(rating-3)
	return clampF64(d, 1.0, 10.0)
}

func fsrsNextDifficulty(d float64, rating int) float64 {
	next := d - fsrsW[6]*float64(rating-3)
	// 均值回归（mean reversion towards D0(3)）
	d0 := fsrsInitDifficulty(3)
	next = fsrsW[7]*d0 + (1.0-fsrsW[7])*next
	return clampF64(next, 1.0, 10.0)
}

func fsrsForgettingCurve(elapsedDays, stability float64) float64 {
	if stability <= 0 {
		return 0
	}
	return math.Pow(1.0+fsrsFactor*elapsedDays/stability, fsrsDecay)
}

func fsrsNextInterval(stability float64) float64 {
	if stability <= 0 {
		return 1.0
	}
	ivl := (stability / fsrsFactor) * (math.Pow(fsrsRequestRetention, 1.0/fsrsDecay) - 1.0)
	if ivl < 1.0 {
		ivl = 1.0
	}
	if ivl > 36500 {
		ivl = 36500
	}
	return math.Round(ivl*10) / 10
}

func fsrsNextRecallStability(d, s, r float64, rating int) float64 {
	hardPenalty := 1.0
	if rating == 2 {
		hardPenalty = fsrsW[15]
	}
	easyBonus := 1.0
	if rating == 4 {
		easyBonus = fsrsW[16]
	}
	factor := math.Exp(fsrsW[8]) *
		(11.0 - d) *
		math.Pow(math.Max(0.1, s), -fsrsW[9]) *
		(math.Exp((1.0-r)*fsrsW[10]) - 1.0) *
		hardPenalty * easyBonus
	return math.Max(0.1, s*(1.0+factor))
}

func fsrsNextForgetStability(d, s, r float64) float64 {
	next := fsrsW[11] *
		math.Pow(d, -fsrsW[12]) *
		(math.Pow(math.Max(0.1, s)+1.0, fsrsW[13]) - 1.0) *
		math.Exp((1.0-r)*fsrsW[14])
	return math.Max(0.1, math.Min(next, s))
}

// ScheduleFSRS 按 FSRS-4.5 计算单张卡片在给定评分（1=忘了, 2=模糊, 3=记住, 4=掌握）下的新状态与下次复习时间。
func ScheduleFSRS(card ReviewCard, rating int, now time.Time) FSRSStepResult {
	if rating < 1 {
		rating = 1
	}
	if rating > 4 {
		rating = 4
	}
	nowUnix := now.Unix()
	res := FSRSStepResult{
		Reps:   card.Reps + 1,
		Lapses: card.Lapses,
	}

	if card.Reps == 0 || card.State == CardStateNew || card.Stability <= 0 {
		res.Stability = fsrsInitStability(rating)
		res.Difficulty = fsrsInitDifficulty(rating)
		switch rating {
		case 1:
			res.State = CardStateLearning
			res.Lapses++
			// 10 分钟后再次复习（约 0.01 天）
			res.IntervalDays = 0.01
			res.DueAt = nowUnix + 10*60
		case 2:
			res.State = CardStateReview
			res.IntervalDays = math.Max(1.0, math.Round(res.Stability*10)/10)
			res.DueAt = nowUnix + int64(res.IntervalDays*86400)
		case 3:
			res.State = CardStateReview
			res.IntervalDays = fsrsNextInterval(res.Stability)
			res.DueAt = nowUnix + int64(res.IntervalDays*86400)
		default: // 4
			res.State = CardStateReview
			res.IntervalDays = math.Max(fsrsNextInterval(res.Stability), 4.0)
			res.DueAt = nowUnix + int64(res.IntervalDays*86400)
		}
		return res
	}

	elapsedDays := 0.0
	if card.LastReviewAt > 0 && nowUnix > card.LastReviewAt {
		elapsedDays = float64(nowUnix-card.LastReviewAt) / 86400.0
	}
	r := fsrsForgettingCurve(elapsedDays, card.Stability)
	d := card.Difficulty
	if d <= 0 {
		d = 5.0
	}
	res.Difficulty = fsrsNextDifficulty(d, rating)

	if rating == 1 {
		res.Lapses++
		res.State = CardStateRelearning
		res.Stability = fsrsNextForgetStability(res.Difficulty, card.Stability, r)
		res.IntervalDays = 0.01
		res.DueAt = nowUnix + 10*60
		return res
	}

	res.State = CardStateReview
	res.Stability = fsrsNextRecallStability(res.Difficulty, card.Stability, r, rating)
	ivl := fsrsNextInterval(res.Stability)
	if rating == 2 {
		ivl = math.Max(1.0, math.Round(ivl*0.8*10)/10)
	}
	res.IntervalDays = ivl
	res.DueAt = nowUnix + int64(ivl*86400)
	return res
}

// ComputeIntervalPreviews 预计算 1/2/3/4 四个评分对应的下次间隔天数。
func ComputeIntervalPreviews(card ReviewCard, now time.Time) map[string]float64 {
	out := make(map[string]float64, 4)
	for r := 1; r <= 4; r++ {
		step := ScheduleFSRS(card, r, now)
		out[fmt.Sprintf("%d", r)] = step.IntervalDays
	}
	return out
}

const reviewCardCols = `id,source_type,COALESCE(source_id,''),product_enid,product_title,lesson_kind,lesson_enid,lesson_title,author,block_index,audio_time,front,back,stability,difficulty,reps,lapses,state,due_at,last_review_at,created_at`

func scanReviewCard(sc interface{ Scan(...any) error }) (ReviewCard, error) {
	var c ReviewCard
	err := sc.Scan(
		&c.ID, &c.SourceType, &c.SourceID,
		&c.ProductEnid, &c.ProductTitle, &c.LessonKind, &c.LessonEnid, &c.LessonTitle, &c.Author,
		&c.BlockIndex, &c.AudioTime, &c.Front, &c.Back,
		&c.Stability, &c.Difficulty, &c.Reps, &c.Lapses, &c.State,
		&c.DueAt, &c.LastReviewAt, &c.CreatedAt,
	)
	return c, err
}

func buildHighlightCardFrontBack(h Highlight) (front, back string) {
	text := strings.TrimSpace(h.Text)
	note := strings.TrimSpace(h.Note)
	if note != "" {
		// 有个人想法时，正面显示划线原文（启发回忆），背面展示自己的思考笔记
		front = text
		back = note
	} else {
		// 无笔记时，正面给出出处与语境提示，背面展示完整划线原文
		src := strings.TrimSpace(h.LessonTitle)
		if h.ProductTitle != "" {
			if src != "" {
				src = "《" + h.ProductTitle + "》· " + src
			} else {
				src = "《" + h.ProductTitle + "》"
			}
		}
		if src == "" {
			src = "历史划线回顾"
		}
		front = text
		back = "出处：" + src
	}
	return front, back
}

// enqueueHighlightCardTx 在事务中幂等为划线插入复习卡（不覆盖已有 FSRS 复习进度）。
func enqueueHighlightCardTx(tx execer, h Highlight, nowUnix int64) error {
	front, back := buildHighlightCardFrontBack(h)
	srcID := "hl:" + h.ID
	dueAt := h.CreatedAt
	if dueAt <= 0 {
		dueAt = nowUnix
	}
	_, err := tx.Exec(`INSERT INTO review_cards(owner,
id,source_type,source_id,product_enid,product_title,lesson_kind,lesson_enid,lesson_title,author,block_index,audio_time,front,back,stability,difficulty,reps,lapses,state,due_at,last_review_at,created_at
)
VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?,?,?,?,0,5,0,0,0,?,0,?)
ON CONFLICT(owner,source_id) DO NOTHING`,
		newReviewCardID(), "highlight", srcID,
		h.ProductEnid, h.ProductTitle, nz(h.LessonKind, "course"), h.LessonEnid, h.LessonTitle, h.Author,
		h.BlockIndex, h.AudioTime, front, back,
		dueAt, nowUnix,
	)
	return err
}

// SyncHighlightReviewCards 幂等将历史已有 highlights 中尚未入队的记录补录进 review_cards。
func (d *DB) SyncHighlightReviewCards() (int, error) {
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT ` + highlightCols + ` FROM current_highlights h
WHERE NOT EXISTS (SELECT 1 FROM current_review_cards r WHERE r.source_id = 'hl:' || h.id)`)
	if err != nil {
		return 0, err
	}
	var missing []Highlight
	for rows.Next() {
		h, err := scanHighlight(rows)
		if err != nil {
			rows.Close()
			return 0, err
		}
		missing = append(missing, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(missing) == 0 {
		return 0, nil
	}
	nowUnix := d.now().Unix()
	for _, h := range missing {
		if err := enqueueHighlightCardTx(tx, h, nowUnix); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(missing), nil
}

// CreateReviewCard 手动或由费曼检验创建复习卡。
func (d *DB) CreateReviewCard(c ReviewCard) (ReviewCard, error) {
	c.Front = strings.TrimSpace(c.Front)
	c.Back = strings.TrimSpace(c.Back)
	if c.Front == "" {
		return ReviewCard{}, errors.New("卡片正面内容不能为空")
	}
	if c.ID == "" {
		c.ID = newReviewCardID()
	}
	if strings.TrimSpace(c.SourceType) == "" {
		c.SourceType = "manual"
	}
	if strings.TrimSpace(c.LessonKind) == "" {
		c.LessonKind = "course"
	}
	if c.AudioTime == 0 {
		c.AudioTime = -1
	}
	if c.Difficulty <= 0 {
		c.Difficulty = 5.0
	}
	now := d.now()
	nowUnix := now.Unix()
	if c.CreatedAt <= 0 {
		c.CreatedAt = nowUnix
	}
	if c.DueAt <= 0 {
		c.DueAt = nowUnix
	}
	var srcID any
	if strings.TrimSpace(c.SourceID) != "" {
		srcID = strings.TrimSpace(c.SourceID)
	}
	_, err := d.sql.Exec(`INSERT INTO review_cards(owner,
id,source_type,source_id,product_enid,product_title,lesson_kind,lesson_enid,lesson_title,author,block_index,audio_time,front,back,stability,difficulty,reps,lapses,state,due_at,last_review_at,created_at
)
VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(owner,source_id) DO UPDATE SET
 front=excluded.front,
 back=excluded.back,
 product_title=CASE WHEN excluded.product_title<>'' THEN excluded.product_title ELSE review_cards.product_title END,
 lesson_title=CASE WHEN excluded.lesson_title<>'' THEN excluded.lesson_title ELSE review_cards.lesson_title END`,
		c.ID, c.SourceType, srcID,
		c.ProductEnid, c.ProductTitle, c.LessonKind, c.LessonEnid, c.LessonTitle, c.Author,
		c.BlockIndex, c.AudioTime, c.Front, c.Back,
		c.Stability, c.Difficulty, c.Reps, c.Lapses, c.State,
		c.DueAt, c.LastReviewAt, c.CreatedAt,
	)
	if err != nil {
		return ReviewCard{}, err
	}
	if strings.TrimSpace(c.SourceID) != "" {
		if existing, err := scanReviewCard(d.sql.QueryRow(`SELECT `+reviewCardCols+` FROM current_review_cards WHERE source_id=?`, strings.TrimSpace(c.SourceID))); err == nil {
			existing.IntervalPreviews = ComputeIntervalPreviews(existing, now)
			return existing, nil
		}
	}
	c.IntervalPreviews = ComputeIntervalPreviews(c, now)
	return c, nil
}

// GetReviewCard 获取单张复习卡。
func (d *DB) GetReviewCard(id string) (ReviewCard, error) {
	c, err := scanReviewCard(d.sql.QueryRow(`SELECT `+reviewCardCols+` FROM current_review_cards WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	if err != nil {
		return c, err
	}
	c.IntervalPreviews = ComputeIntervalPreviews(c, d.now())
	return c, nil
}

// ListDueReviewCards 自动补录历史划线后，返回当前到期复习卡及统计信息。
func (d *DB) ListDueReviewCards(limit int) (ReviewDueResponse, error) {
	if _, err := d.SyncHighlightReviewCards(); err != nil {
		return ReviewDueResponse{}, err
	}
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	now := d.now()
	nowUnix := now.Unix()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()

	res := ReviewDueResponse{Cards: []ReviewCard{}}
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM current_review_cards`).Scan(&res.TotalCards)
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM current_review_cards WHERE due_at <= ?`, nowUnix).Scan(&res.DueCount)
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM current_review_cards WHERE last_review_at >= ?`, startOfDay).Scan(&res.ReviewedToday)

	rows, err := d.sql.Query(`SELECT `+reviewCardCols+` FROM current_review_cards WHERE due_at <= ? ORDER BY due_at ASC, created_at ASC LIMIT ?`, nowUnix, limit)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanReviewCard(rows)
		if err != nil {
			return res, err
		}
		c.IntervalPreviews = ComputeIntervalPreviews(c, now)
		res.Cards = append(res.Cards, c)
	}
	return res, rows.Err()
}

// ListAllReviewCards 列出全部复习卡（供 Anki 推送等场景使用）。
func (d *DB) ListAllReviewCards(sourceType string, limit int) ([]ReviewCard, error) {
	if limit == 0 || limit < -1 || limit > 1000 {
		limit = 500
	}
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(sourceType) != "" {
		rows, err = d.sql.Query(`SELECT `+reviewCardCols+` FROM current_review_cards WHERE source_type=? ORDER BY created_at DESC LIMIT ?`, strings.TrimSpace(sourceType), limit)
	} else {
		rows, err = d.sql.Query(`SELECT `+reviewCardCols+` FROM current_review_cards ORDER BY created_at DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReviewCard{}
	for rows.Next() {
		c, err := scanReviewCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// RateReviewCard 对指定复习卡打分（1=忘了, 2=模糊, 3=记住, 4=掌握）并按 FSRS-4.5 更新下次复习时间。
func (d *DB) RateReviewCard(id string, rating int) (ReviewCard, error) {
	if rating < 1 || rating > 4 {
		return ReviewCard{}, errors.New("评分必须为 1（忘了）、2（模糊）、3（记住）或 4（掌握）")
	}
	card, err := d.GetReviewCard(id)
	if err != nil {
		return ReviewCard{}, err
	}
	now := d.now()
	nowUnix := now.Unix()
	step := ScheduleFSRS(card, rating, now)

	_, err = d.sql.Exec(`UPDATE review_cards SET stability=?, difficulty=?, reps=?, lapses=?, state=?, due_at=?, last_review_at=? WHERE owner=(SELECT scope FROM learning_account) AND id=?`,
		step.Stability, step.Difficulty, step.Reps, step.Lapses, step.State, step.DueAt, nowUnix, id)
	if err != nil {
		return ReviewCard{}, err
	}
	card.Stability = step.Stability
	card.Difficulty = step.Difficulty
	card.Reps = step.Reps
	card.Lapses = step.Lapses
	card.State = step.State
	card.DueAt = step.DueAt
	card.LastReviewAt = nowUnix
	card.IntervalPreviews = ComputeIntervalPreviews(card, now)
	return card, nil
}

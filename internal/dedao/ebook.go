package dedao

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// 全局令牌桶：桶容量 1、填充速率 0.2 req/s（每 5 秒最多 1 次 get_pages 请求，严防封号）
	ebookBucketSize     = 1
	ebookRefillRate     = 0.2
	ebookMaxFailures    = 3
	ebookChunkPageSize  = 20
	defaultLayoutWidth  = 900
	defaultLayoutHeight = 1200
)

var (
	ebookMaxRetries     = 3
	ebookInitialBackoff = 3 * time.Second
	ebookCooldownSec    = 60
	ebookJitterMaxMs    = 200.0

	ebookAESKey = []byte("3e4r06tjkpjcevlbslr3d96gdb5ahbmo")
	ebookAESIV  = []byte("6fd89a1b3a7f48fb")

	allowedEbookFonts = map[string]bool{
		"pingfang":       true,
		"FZKai-Z03":      true,
		"FZFangSong-Z02": true,
		"DeDaoJinKai":    true,
	}

	svgRootRe     = regexp.MustCompile(`(?i)<svg\b[^>]*>`)
	svgElementRe  = regexp.MustCompile(`(?i)<(text|tspan|image)\b[^>]*>`)
	svgGeomAttrRe = regexp.MustCompile(`(?i)\b(x|y|width|height|font-size|viewBox)\s*=\s*["']([^"']+)["']`)
	svgFloatRe    = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
)

// requestLimiter 令牌桶限流器：桶空时按到达顺序预支排队，避免并发突发。
type requestLimiter struct {
	mu             sync.Mutex
	tokens         int
	maxTokens      int
	refillRate     float64
	lastRefillTime time.Time
}

func newRequestLimiter(maxTokens int, refillRate float64) *requestLimiter {
	return &requestLimiter{
		tokens:         maxTokens,
		maxTokens:      maxTokens,
		refillRate:     refillRate,
		lastRefillTime: time.Now(),
	}
}

func (r *requestLimiter) getToken() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(r.lastRefillTime).Seconds()
	newTokens := int(elapsed * r.refillRate)

	if r.tokens+newTokens >= r.maxTokens {
		r.tokens = r.maxTokens
		r.lastRefillTime = now
	} else if newTokens > 0 {
		r.tokens += newTokens
		r.lastRefillTime = r.lastRefillTime.Add(time.Duration(float64(newTokens) / r.refillRate * float64(time.Second)))
	}

	r.tokens--
	jitter := time.Duration(rand.Float64() * ebookJitterMaxMs * float64(time.Millisecond))

	if r.tokens < 0 {
		due := r.lastRefillTime.Add(time.Duration(float64(-r.tokens) / r.refillRate * float64(time.Second)))
		wait := due.Sub(now)
		if wait < 0 {
			wait = 0
		}
		return wait + jitter
	}
	return jitter
}

func (r *requestLimiter) peekWait() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(r.lastRefillTime).Seconds()
	newTokens := int(elapsed * r.refillRate)

	if r.tokens+newTokens >= 1 {
		return 0
	}
	need := 1 - r.tokens
	due := r.lastRefillTime.Add(time.Duration(float64(need) / r.refillRate * float64(time.Second)))
	wait := due.Sub(now)
	if wait < 0 {
		return 0
	}
	return wait
}

// EbookNextSlotWait 仅窥探距离下一个电子书 get_pages 令牌可用还需等待多久（不消耗令牌），
// 供后台静默预取器在 select 中可取消地等待，并把下一个可用令牌优先让给前台阅读请求。
func EbookNextSlotWait() time.Duration {
	var wait time.Duration
	antispiderMu.Lock()
	if antispiderCooldown {
		cooldownDur := time.Duration(ebookCooldownSec) * time.Second
		if rem := cooldownDur - time.Since(lastEbookReqTime); rem > 0 {
			wait = rem
		}
	}
	antispiderMu.Unlock()

	if lw := globalEbookLimiter.peekWait(); lw > wait {
		wait = lw
	}
	return wait
}

var (
	antispiderMu        sync.Mutex
	lastEbookReqTime    time.Time
	consecutiveFailures int
	antispiderCooldown  bool

	globalEbookLimiter = newRequestLimiter(ebookBucketSize, ebookRefillRate)
)

func waitForNextEbookRequest() {
	antispiderMu.Lock()
	if antispiderCooldown {
		cooldownDur := time.Duration(ebookCooldownSec) * time.Second
		if time.Since(lastEbookReqTime) > cooldownDur {
			antispiderCooldown = false
			consecutiveFailures = 0
			antispiderMu.Unlock()
		} else {
			waitTime := cooldownDur - time.Since(lastEbookReqTime)
			antispiderMu.Unlock()
			if waitTime > 0 {
				time.Sleep(waitTime)
			}
			antispiderMu.Lock()
			antispiderCooldown = false
			consecutiveFailures = 0
			antispiderMu.Unlock()
		}
	} else {
		antispiderMu.Unlock()
	}

	if wait := globalEbookLimiter.getToken(); wait > 0 {
		time.Sleep(wait)
	}

	antispiderMu.Lock()
	lastEbookReqTime = time.Now()
	antispiderMu.Unlock()
}

func recordEbookFailure(err error) {
	antispiderMu.Lock()
	defer antispiderMu.Unlock()

	var ae *APIError
	if errors.As(err, &ae) {
		if ae.Kind == ErrKindBusiness || ae.Kind == ErrKindUnauthorized || ae.Kind == ErrKindCaptcha {
			return
		}
		if ae.IsAntiSpider() {
			consecutiveFailures = ebookMaxFailures
			antispiderCooldown = true
			return
		}
	}

	consecutiveFailures++
	if consecutiveFailures >= ebookMaxFailures {
		antispiderCooldown = true
	}
}

func recordEbookSuccess() {
	antispiderMu.Lock()
	consecutiveFailures = 0
	antispiderCooldown = false
	antispiderMu.Unlock()
}

func withEbookRetry[T any](op func() (T, error)) (T, error) {
	backoff := ebookInitialBackoff
	var zero T
	var lastErr error

	for attempt := 0; attempt < ebookMaxRetries; attempt++ {
		res, err := op()
		if err == nil {
			return res, nil
		}
		lastErr = err
		if isPermanentError(err) {
			return zero, err
		}
		if attempt < ebookMaxRetries-1 {
			wait := backoff
			if isRateLimitedError(err) {
				wait *= 2
			}
			if wait > 0 {
				time.Sleep(wait)
			}
			backoff *= 2
		}
	}
	return zero, lastErr
}

// EbookCatalog 表示电子书目录项。
type EbookCatalog struct {
	Level     int    `json:"level"`
	Text      string `json:"text"`
	Href      string `json:"href"`
	PlayOrder int    `json:"playOrder"`
}

// EbookPress 表示电子书出版社信息。
type EbookPress struct {
	Name  string `json:"name"`
	Brief string `json:"brief"`
}

// EbookDetail 表示电子书详情（见 CONTRACT §3/§4）。
type EbookDetail struct {
	ID                  int            `json:"id"`
	Enid                string         `json:"enid"`
	Title               string         `json:"title"`
	OperatingTitle      string         `json:"operatingTitle,omitempty"`
	Author              string         `json:"author"`
	BookAuthor          string         `json:"bookAuthor,omitempty"`
	AuthorInfo          string         `json:"authorInfo,omitempty"`
	Cover               string         `json:"cover"`
	Intro               string         `json:"intro"`
	OtherShareSummary   string         `json:"otherShareSummary,omitempty"`
	Publisher           string         `json:"publisher"`
	PressBrief          string         `json:"pressBrief,omitempty"`
	PublishTime         string         `json:"publishTime"`
	Count               int            `json:"count"`
	Score               string         `json:"score"`
	DoubanScore         string         `json:"doubanScore,omitempty"`
	Price               string         `json:"price,omitempty"`
	PriceDesc           string         `json:"priceDesc"`
	IsBuy               bool           `json:"isBuy"`
	IsVipBook           int            `json:"isVipBook"`
	IsVip               bool           `json:"isVip"`
	CanTrialRead        bool           `json:"canTrialRead"`
	TrialReadProportion string         `json:"trialReadProportion,omitempty"`
	InShelf             bool           `json:"inShelf"`
	ClassifyName        string         `json:"classifyName,omitempty"`
	CatalogList         []EbookCatalog `json:"catalogList,omitempty"`
}

type rawEbookDetail struct {
	ID                  int            `json:"id"`
	Enid                string         `json:"enid"`
	Title               string         `json:"title"`
	OperatingTitle      string         `json:"operating_title"`
	BookAuthor          string         `json:"book_author"`
	AuthorInfo          string         `json:"author_info"`
	AuthorList          []string       `json:"author_list"`
	Cover               string         `json:"cover"`
	BookIntro           string         `json:"book_intro"`
	OtherShareSummary   string         `json:"other_share_summary"`
	PublishTime         string         `json:"publish_time"`
	Count               int            `json:"count"`
	Price               string         `json:"price"`
	CurrentPrice        string         `json:"current_price"`
	OriginalPrice       string         `json:"original_price"`
	ProductScore        string         `json:"product_score"`
	DoubanScore         string         `json:"douban_score"`
	IsBuy               flexibleBool   `json:"is_buy"`
	IsTrial             flexibleBool   `json:"is_trial"`
	CanTrialRead        flexibleBool   `json:"can_trial_read"`
	TrialReadProportion string         `json:"trial_read_proportion"`
	IsVipBook           int            `json:"is_vip_book"`
	IsOnBookshelf       flexibleBool   `json:"is_on_bookshelf"`
	ClassifyName        string         `json:"classify_name"`
	Press               EbookPress     `json:"press"`
	CatalogList         []EbookCatalog `json:"catalog_list"`
}

// EbookDetail 获取电子书详情（GET /pc/ebook2/v1/pc/detail?id=<enid>，支持匿名与已登录）。
func (c *Client) EbookDetail(enid string) (*EbookDetail, error) {
	var raw rawEbookDetail
	if err := c.getJSON("/pc/ebook2/v1/pc/detail", map[string]string{"id": enid}, &raw); err != nil {
		return nil, err
	}
	author := strings.TrimSpace(raw.BookAuthor)
	if author == "" && len(raw.AuthorList) > 0 {
		author = joinNonEmptyStrings(raw.AuthorList, " / ")
	}
	price := strings.TrimSpace(firstNonEmpty(raw.CurrentPrice, raw.Price, raw.OriginalPrice))
	priceDesc := formatEbookPriceDesc(price, raw.IsVipBook == 1)
	intro := strings.TrimSpace(raw.BookIntro)
	if intro == "" {
		intro = strings.TrimSpace(raw.OtherShareSummary)
	}
	return &EbookDetail{
		ID:                  raw.ID,
		Enid:                firstNonEmpty(raw.Enid, enid),
		Title:               firstNonEmpty(raw.OperatingTitle, raw.Title),
		OperatingTitle:      raw.OperatingTitle,
		Author:              author,
		BookAuthor:          raw.BookAuthor,
		AuthorInfo:          strings.TrimSpace(raw.AuthorInfo),
		Cover:               normalizeAssetURL(raw.Cover),
		Intro:               intro,
		OtherShareSummary:   strings.TrimSpace(raw.OtherShareSummary),
		Publisher:           strings.TrimSpace(raw.Press.Name),
		PressBrief:          strings.TrimSpace(raw.Press.Brief),
		PublishTime:         strings.TrimSpace(raw.PublishTime),
		Count:               raw.Count,
		Score:               cleanScoreString(raw.ProductScore),
		DoubanScore:         cleanScoreString(raw.DoubanScore),
		Price:               price,
		PriceDesc:           priceDesc,
		IsBuy:               bool(raw.IsBuy),
		IsVipBook:           raw.IsVipBook,
		IsVip:               raw.IsVipBook == 1,
		CanTrialRead:        bool(raw.CanTrialRead) || bool(raw.IsTrial),
		TrialReadProportion: strings.TrimSpace(raw.TrialReadProportion),
		InShelf:             bool(raw.IsOnBookshelf) || bool(raw.IsBuy),
		ClassifyName:        strings.TrimSpace(raw.ClassifyName),
		CatalogList:         raw.CatalogList,
	}, nil
}

func formatEbookPriceDesc(price string, isVip bool) string {
	price = strings.TrimSpace(price)
	switch price {
	case "":
		if isVip {
			return "电子书会员可读"
		}
		return ""
	case "0", "0.0", "0.00":
		return "免费"
	default:
		if strings.HasPrefix(price, "¥") || strings.HasSuffix(price, "元") {
			return price
		}
		return "¥" + price
	}
}

// EbookComment 表示电子书书评条目。
type EbookComment struct {
	ID         string `json:"id"`
	Author     string `json:"author"`
	Avatar     string `json:"avatar"`
	Score      string `json:"score"`
	Title      string `json:"title,omitempty"`
	Content    string `json:"content"`
	Likes      int    `json:"likes"`
	CreateTime int64  `json:"createTime"`
}

// EbookCommentPage 表示电子书评分与书评列表响应。
type EbookCommentPage struct {
	AverageScore string         `json:"averageScore"`
	ScoreCount   string         `json:"scoreCount"`
	Total        int            `json:"total"`
	List         []EbookComment `json:"list"`
}

type rawEbookCommentListResp struct {
	Total      int `json:"total"`
	EbookScore struct {
		AverageScore string `json:"average_score"`
		Total        string `json:"total"`
	} `json:"ebook_score"`
	List []struct {
		NoteID        int64  `json:"note_id"`
		NoteIDHazy    string `json:"note_id_hazy"`
		NoteIDStr     string `json:"note_id_str"`
		CommentIDStr  string `json:"comment_id_str"`
		NoteTitle     string `json:"note_title"`
		NoteLine      string `json:"note_line"`
		Note          string `json:"note"`
		Content       string `json:"content"`
		StyleNoteLine string `json:"style_note_line"`
		CreateTime    int64  `json:"create_time"`
		NotesOwner    struct {
			Name   string `json:"name"`
			Avatar string `json:"avatar"`
		} `json:"notes_owner"`
		NotesCount struct {
			LikeCount int `json:"like_count"`
		} `json:"notes_count"`
		Extra struct {
			ScoreStr string `json:"score_str"`
		} `json:"extra"`
	} `json:"list"`
}

// EbookComments 获取电子书公开评分及热门书评列表（POST /pc/ebook2/v1/comment/list）。
func (c *Client) EbookComments(enid string, page, limit int) (*EbookCommentPage, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 15
	}
	var raw rawEbookCommentListResp
	err := c.postJSON("/pc/ebook2/v1/comment/list", map[string]any{
		"enid":      enid,
		"page":      page,
		"page_size": limit,
		"sort":      "like_count",
		"ptype":     2,
	}, &raw)
	if err != nil {
		return nil, err
	}

	list := make([]EbookComment, 0, len(raw.List))
	for _, rc := range raw.List {
		body := strings.TrimSpace(firstNonEmpty(rc.NoteLine, rc.Note, rc.Content))
		if body == "" && strings.TrimSpace(rc.StyleNoteLine) != "" {
			if _, _, plain, pErr := ParseArticleContent(rc.StyleNoteLine); pErr == nil {
				body = strings.TrimSpace(plain)
			}
		}
		noteTitle := strings.TrimSpace(rc.NoteTitle)
		content := body
		if content == "" {
			content = noteTitle
			noteTitle = ""
		}
		if content == "" {
			continue
		}
		id := firstNonEmpty(rc.NoteIDHazy, rc.NoteIDStr, rc.CommentIDStr)
		if id == "" && rc.NoteID != 0 {
			id = strconv.FormatInt(rc.NoteID, 10)
		}
		ct := rc.CreateTime
		if ct > 1_000_000_000_000 {
			ct /= 1000
		}
		list = append(list, EbookComment{
			ID:         id,
			Author:     strings.TrimSpace(rc.NotesOwner.Name),
			Avatar:     normalizeAssetURL(rc.NotesOwner.Avatar),
			Score:      cleanScoreString(rc.Extra.ScoreStr),
			Title:      noteTitle,
			Content:    content,
			Likes:      rc.NotesCount.LikeCount,
			CreateTime: ct,
		})
	}

	return &EbookCommentPage{
		AverageScore: cleanScoreString(raw.EbookScore.AverageScore),
		ScoreCount:   strings.TrimSpace(raw.EbookScore.Total),
		Total:        raw.Total,
		List:         list,
	}, nil
}

// EbookChapter 表示电子书章节（见 CONTRACT §3/§4）。
type EbookChapter struct {
	ChapterID string `json:"chapterId"`
	Title     string `json:"title"`
	Index     int    `json:"index"`
	Level     int    `json:"level,omitempty"`
}

type rawEbookInfo struct {
	BookInfo struct {
		Orders []struct {
			ChapterID  string `json:"chapterId"`
			PathInEpub string `json:"pathInEpub"`
		} `json:"orders"`
		Toc []struct {
			Href      string `json:"href"`
			Level     int    `json:"level"`
			PlayOrder int    `json:"playOrder"`
			Offset    int    `json:"offset"`
			Text      string `json:"text"`
		} `json:"toc"`
	} `json:"bookInfo"`
}

func (c *Client) getEbookReadToken(enid string) (string, error) {
	c.tokenMu.Lock()
	if entry, ok := c.ebookTokens[enid]; ok && time.Now().Before(entry.expireAt) {
		c.tokenMu.Unlock()
		return entry.token, nil
	}
	c.tokenMu.Unlock()

	var resp struct {
		Token string `json:"token"`
	}
	if err := c.postJSON("/api/pc/ebook2/v1/pc/read/token", map[string]string{"id": enid}, &resp); err != nil {
		return "", err
	}
	if strings.TrimSpace(resp.Token) == "" {
		return "", &APIError{Kind: ErrKindBusiness, Msg: "电子书 read token 为空"}
	}

	c.tokenMu.Lock()
	c.ebookTokens[enid] = ebookTokenEntry{
		token:    resp.Token,
		expireAt: time.Now().Add(50 * time.Minute),
	}
	c.tokenMu.Unlock()
	return resp.Token, nil
}

func (c *Client) invalidateEbookReadToken(enid string) {
	c.tokenMu.Lock()
	delete(c.ebookTokens, enid)
	c.tokenMu.Unlock()
}

// EbookChapters 获取电子书阅读章节序列（read/token -> /ebk_web/v1/get_book_info）。
func (c *Client) EbookChapters(enid string) ([]EbookChapter, error) {
	token, err := c.getEbookReadToken(enid)
	if err != nil {
		return nil, err
	}

	var raw rawEbookInfo
	if err := c.getJSON("/ebk_web/v1/get_book_info", map[string]string{"token": token}, &raw); err != nil {
		c.invalidateEbookReadToken(enid)
		return nil, err
	}

	return buildEbookChapters(raw), nil
}

type ebookTocEntry struct {
	title string
	level int
}

func normalizeTocHrefVariants(raw string) (exact []string, bases []string) {
	s := strings.TrimSpace(raw)
	if idx := strings.IndexByte(s, '#'); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '?'); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(strings.ReplaceAll(s, `\`, "/"))
	if s == "" {
		return nil, nil
	}

	seenExact := make(map[string]bool, 4)
	seenBase := make(map[string]bool, 2)
	addCandidate := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		if !seenExact[p] {
			seenExact[p] = true
			exact = append(exact, p)
		}
		trimmed := strings.TrimPrefix(strings.TrimPrefix(p, "./"), "/")
		if trimmed != "" && !seenExact[trimmed] {
			seenExact[trimmed] = true
			exact = append(exact, trimmed)
		}
		cleaned := strings.TrimPrefix(path.Clean("/"+p), "/")
		if cleaned != "" && cleaned != "." && !seenExact[cleaned] {
			seenExact[cleaned] = true
			exact = append(exact, cleaned)
		}
		base := path.Base(p)
		if base != "" && base != "." && base != "/" && !seenBase[base] {
			seenBase[base] = true
			bases = append(bases, base)
		}
	}

	addCandidate(s)
	if unescaped, err := url.PathUnescape(s); err == nil && unescaped != "" && unescaped != s {
		addCandidate(unescaped)
	}
	return exact, bases
}

func buildEbookChapters(raw rawEbookInfo) []EbookChapter {
	hasAnyToc := false
	minLevel := 0
	for _, toc := range raw.BookInfo.Toc {
		if strings.TrimSpace(toc.Text) == "" {
			continue
		}
		if !hasAnyToc || toc.Level < minLevel {
			minLevel = toc.Level
			hasAnyToc = true
		}
	}
	levelOffset := 0
	if hasAnyToc && minLevel <= 0 {
		levelOffset = 1 - minLevel
	}

	exactByPath := make(map[string]ebookTocEntry, len(raw.BookInfo.Toc)*2)
	baseByName := make(map[string]ebookTocEntry, len(raw.BookInfo.Toc))
	for _, toc := range raw.BookInfo.Toc {
		title := strings.TrimSpace(toc.Text)
		if title == "" {
			continue
		}
		lvl := toc.Level + levelOffset
		if lvl < 1 {
			lvl = 1
		}
		entry := ebookTocEntry{title: title, level: lvl}
		exactKeys, baseKeys := normalizeTocHrefVariants(toc.Href)
		for _, k := range exactKeys {
			if _, exists := exactByPath[k]; !exists {
				exactByPath[k] = entry
			}
		}
		for _, b := range baseKeys {
			if _, exists := baseByName[b]; !exists {
				baseByName[b] = entry
			}
		}
	}

	matchOrder := func(chapterID, pathInEpub string) (ebookTocEntry, bool) {
		idExact, idBases := normalizeTocHrefVariants(chapterID)
		epExact, epBases := normalizeTocHrefVariants(pathInEpub)
		for _, k := range idExact {
			if e, ok := exactByPath[k]; ok {
				return e, true
			}
		}
		for _, k := range epExact {
			if e, ok := exactByPath[k]; ok {
				return e, true
			}
		}
		for _, b := range idBases {
			if e, ok := baseByName[b]; ok {
				return e, true
			}
		}
		for _, b := range epBases {
			if e, ok := baseByName[b]; ok {
				return e, true
			}
		}
		return ebookTocEntry{}, false
	}

	chapters := make([]EbookChapter, 0, len(raw.BookInfo.Orders))
	prevMatchedTitle := ""
	prevMatchedLevel := 1
	for i, ord := range raw.BookInfo.Orders {
		if entry, ok := matchOrder(ord.ChapterID, ord.PathInEpub); ok {
			chapters = append(chapters, EbookChapter{
				ChapterID: ord.ChapterID,
				Title:     entry.title,
				Index:     i,
				Level:     entry.level,
			})
			prevMatchedTitle = entry.title
			prevMatchedLevel = entry.level
			continue
		}

		var fallbackTitle string
		fallbackLevel := 1
		if i == 0 {
			fallbackTitle = "封面 / 扉页"
		} else if prevMatchedTitle != "" {
			fallbackTitle = prevMatchedTitle + "（续）"
			if prevMatchedLevel >= 2 {
				fallbackLevel = prevMatchedLevel
			} else {
				fallbackLevel = 2
			}
		} else {
			fallbackTitle = fmt.Sprintf("附页 %d", i+1)
		}
		prevMatchedTitle = ""
		chapters = append(chapters, EbookChapter{
			ChapterID: ord.ChapterID,
			Title:     fallbackTitle,
			Index:     i,
			Level:     fallbackLevel,
		})
	}
	return chapters
}

// PageLayout 表示电子书阅读器版式参数（见 CONTRACT §3/§4）。
type PageLayout struct {
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	FontSize   int     `json:"fontSize"`
	LineHeight float64 `json:"lineHeight"`
	FontFamily string  `json:"fontFamily"`
}

func (l PageLayout) normalized() PageLayout {
	if l.Width < 200 {
		l.Width = defaultLayoutWidth
	} else if l.Width > 8000 {
		l.Width = 8000
	}
	if l.Height < 200 {
		l.Height = defaultLayoutHeight
	} else if l.Height > 8000 {
		l.Height = 8000
	}
	if l.FontSize <= 0 {
		l.FontSize = 16
	} else if l.FontSize < 12 {
		l.FontSize = 12
	} else if l.FontSize > 28 {
		l.FontSize = 28
	}
	if l.LineHeight <= 0 {
		l.LineHeight = 2
	} else if l.LineHeight < 1.2 {
		l.LineHeight = 1.2
	} else if l.LineHeight > 3.0 {
		l.LineHeight = 3.0
	}
	if !allowedEbookFonts[l.FontFamily] {
		l.FontFamily = "pingfang"
	}
	return l
}

// EbookPage 表示解密后的单页电子书 SVG 及内容包围盒尺寸。
type EbookPage struct {
	SVG    string  `json:"svg"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// EbookChunk 表示一批电子书页面响应（见 CONTRACT §3/§4）。
type EbookChunk struct {
	Pages     []EbookPage `json:"pages"`
	IsEnd     bool        `json:"isEnd"`
	NextIndex int         `json:"nextIndex"`
}

type rawEbookPagesResp struct {
	IsEnd bool `json:"is_end"`
	Pages []struct {
		BeginOffset int64  `json:"begin_offset"`
		EndOffset   int64  `json:"end_offset"`
		IsFirst     bool   `json:"is_first"`
		IsLast      bool   `json:"is_last"`
		Svg         string `json:"svg"`
	} `json:"pages"`
}

// EbookPages 按指定版式拉取一批电子书页面并完成 AES 解密（严格走全局 0.2 req/s 令牌桶限流）。
func (c *Client) EbookPages(enid, chapterID string, index int, layout PageLayout) (*EbookChunk, error) {
	enid = strings.TrimSpace(enid)
	chapterID = strings.TrimSpace(chapterID)
	if enid == "" || chapterID == "" {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "enid and chapterId are required"}
	}
	if index < 0 {
		index = 0
	}
	normLayout := layout.normalized()

	token, err := c.getEbookReadToken(enid)
	if err != nil {
		return nil, err
	}

	rawPages, err := withEbookRetry(func() (*rawEbookPagesResp, error) {
		waitForNextEbookRequest()

		resp, reqErr := c.http.R().
			SetHeader("Content-Type", "application/json").
			SetBody(map[string]any{
				"chapter_id":  chapterID,
				"count":       ebookChunkPageSize,
				"index":       index,
				"offset":      0,
				"orientation": 0,
				"config": map[string]any{
					"density":         1,
					"direction":       0,
					"font_name":       normLayout.FontFamily,
					"font_scale":      1,
					"font_size":       normLayout.FontSize,
					"height":          normLayout.Height,
					"line_height":     fmt.Sprintf("%gem", normLayout.LineHeight),
					"margin_bottom":   20,
					"margin_left":     20,
					"margin_right":    20,
					"margin_top":      0,
					"paragraph_space": "1em",
					"platform":        1,
					"width":           normLayout.Width,
				},
				"token": token,
			}).
			Post("/ebk_web_go/v2/get_pages")

		bodyBytes, err := checkHTTPResponse(resp, reqErr)
		if err != nil {
			recordEbookFailure(err)
			return nil, err
		}

		var parsed *rawEbookPagesResp
		if err := parseEnvelopeBytes(bodyBytes, &parsed); err != nil {
			recordEbookFailure(err)
			return nil, err
		}
		// h.c=0 但 c=null 时 parsed 为 nil，说明被异常拦截，不能当成功处理
		if parsed == nil {
			emptyErr := &APIError{Kind: ErrKindNetwork, Msg: fmt.Sprintf("章节 %s 返回页面数据为空", chapterID)}
			recordEbookFailure(emptyErr)
			return nil, emptyErr
		}

		recordEbookSuccess()
		return parsed, nil
	})
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.Kind == ErrKindBusiness {
			c.invalidateEbookReadToken(enid)
		}
		return nil, err
	}

	pages := make([]EbookPage, 0, len(rawPages.Pages))
	for _, item := range rawPages.Pages {
		svg, decErr := DecryptEbookPageSVG(item.Svg)
		if decErr != nil || strings.TrimSpace(svg) == "" {
			continue
		}
		w, h := svgPageBounds(svg, normLayout)
		pages = append(pages, EbookPage{
			SVG:    svg,
			Width:  w,
			Height: h,
		})
	}

	return &EbookChunk{
		Pages:     pages,
		IsEnd:     rawPages.IsEnd,
		NextIndex: index + ebookChunkPageSize,
	}, nil
}

// DecryptEbookPageSVG 解密 get_pages 返回的单页 Base64 AES-CBC 密文为 SVG 字符串。
func DecryptEbookPageSVG(encoded string) (string, error) {
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return "", nil
	}
	// 若本身已是明文 SVG（测试或特殊无加密页），直接返回
	if strings.HasPrefix(encoded, "<svg") || strings.HasPrefix(encoded, "<?xml") {
		return encoded, nil
	}

	ciphertext, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("base64 decode ebook page: %w", err)
	}
	plaintext, err := aesCBCDecrypt(ciphertext, ebookAESKey, ebookAESIV)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

func aesCBCDecrypt(ciphertext, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	bs := block.BlockSize()
	if len(ciphertext) == 0 || len(ciphertext)%bs != 0 {
		return nil, errors.New("invalid ciphertext block length")
	}
	if len(iv) < bs {
		return nil, errors.New("invalid iv length")
	}
	out := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv[:bs]).CryptBlocks(out, ciphertext)
	return pkcs7Unpad(out, bs)
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	n := len(data)
	if n == 0 || n%blockSize != 0 {
		return nil, errors.New("invalid padded data length")
	}
	pad := int(data[n-1])
	if pad <= 0 || pad > blockSize || pad > n {
		return nil, errors.New("invalid pkcs7 padding")
	}
	for i := n - pad; i < n; i++ {
		if int(data[i]) != pad {
			return nil, errors.New("corrupted pkcs7 padding")
		}
	}
	return data[:n-pad], nil
}

func parseMaxSVGFloat(raw string) (float64, bool) {
	matches := svgFloatRe.FindAllString(raw, -1)
	if len(matches) == 0 {
		return 0, false
	}
	var maxVal float64
	found := false
	for _, m := range matches {
		v, err := strconv.ParseFloat(m, 64)
		if err != nil {
			continue
		}
		if !found || v > maxVal {
			maxVal = v
			found = true
		}
	}
	return maxVal, found
}

func parseSVGViewBoxSize(raw string) (float64, float64) {
	matches := svgFloatRe.FindAllString(raw, -1)
	if len(matches) < 4 {
		return 0, 0
	}
	w, errW := strconv.ParseFloat(matches[2], 64)
	h, errH := strconv.ParseFloat(matches[3], 64)
	if errW != nil || errH != nil {
		return 0, 0
	}
	return w, h
}

func svgPageBounds(svg string, layout PageLayout) (float64, float64) {
	fs := float64(layout.FontSize)
	if fs <= 0 {
		fs = 16
	}
	layoutW := float64(layout.Width)

	var rootWidth, rootHeight float64
	if rootTag := svgRootRe.FindString(svg); rootTag != "" {
		var vbW, vbH float64
		for _, attr := range svgGeomAttrRe.FindAllStringSubmatch(rootTag, -1) {
			name := strings.ToLower(attr[1])
			switch name {
			case "width":
				if v, ok := parseMaxSVGFloat(attr[2]); ok && v > 0 {
					rootWidth = v
				}
			case "height":
				if v, ok := parseMaxSVGFloat(attr[2]); ok && v > 0 {
					rootHeight = v
				}
			case "viewbox":
				vbW, vbH = parseSVGViewBoxSize(attr[2])
			}
		}
		if rootWidth <= 0 && vbW > 0 {
			rootWidth = vbW
		}
		if rootHeight <= 0 && vbH > 0 {
			rootHeight = vbH
		}
	}

	var (
		maxX           float64
		maxTextY       float64
		maxImageBottom float64
		minImageX      = math.MaxFloat64
		minImageY      = math.MaxFloat64
		hasText        bool
		hasImage       bool
	)

	for _, m := range svgElementRe.FindAllStringSubmatch(svg, -1) {
		tag := strings.ToLower(m[1])
		el := m[0]
		var (
			x, y, w, h float64
			hasX, hasY bool
			hasW, hasH bool
			elFS       = fs
		)
		for _, attr := range svgGeomAttrRe.FindAllStringSubmatch(el, -1) {
			name := strings.ToLower(attr[1])
			if name == "viewbox" {
				continue
			}
			v, ok := parseMaxSVGFloat(attr[2])
			if !ok {
				continue
			}
			switch name {
			case "x":
				x, hasX = v, true
			case "y":
				y, hasY = v, true
			case "width":
				w, hasW = v, true
			case "height":
				h, hasH = v, true
			case "font-size":
				if v > elFS {
					elFS = v
				}
			}
		}

		if tag == "image" {
			if hasX || hasW {
				if x < minImageX {
					minImageX = x
				}
				if x+w > maxX {
					maxX = x + w
				}
			}
			if hasY || hasH {
				hasImage = true
				if y < minImageY {
					minImageY = y
				}
				if y+h > maxImageBottom {
					maxImageBottom = y + h
				}
			}
		} else {
			// <text> 或 <tspan>：x 可能为多字坐标列表（如 x="40 56 ... 748"），预留至少一个字宽余量
			if hasX || hasW {
				glyphSpan := elFS
				if hasW && w > glyphSpan {
					glyphSpan = w
				}
				if x+glyphSpan > maxX {
					maxX = x + glyphSpan
				}
			}
			if hasY {
				hasText = true
				if y+h > maxTextY {
					maxTextY = y + h
				}
			}
		}
	}

	// 水平方向强制保证不小于 layout.Width 与 rootWidth，彻底杜绝因窄插图导致右侧汉字被裁切
	fullBleedCover := !hasText && hasImage && minImageX <= 1 && rootWidth > 0 && math.Abs(maxX-rootWidth) <= 2
	var contentW float64
	if maxX > 0 {
		if fullBleedCover {
			contentW = maxX
		} else {
			contentW = maxX + 24
		}
	}
	pageWidth := math.Max(layoutW, math.Max(rootWidth, contentW))
	if pageWidth <= 0 {
		pageWidth = 600
	}

	// 垂直方向：既给底行文字留足字高余量（避免底行裁切），又不在章末短页留超大空白
	var textBottom, imageBottom float64
	if hasText {
		textBottom = maxTextY + fs*1.8 + 24
	}
	if hasImage {
		if !hasText && minImageY <= 1 && rootHeight > 0 && math.Abs(maxImageBottom-rootHeight) <= 2 {
			imageBottom = rootHeight
		} else {
			imageBottom = maxImageBottom + 24
		}
	}
	pageHeight := math.Max(textBottom, imageBottom)
	if pageHeight <= 0 {
		if rootHeight > 0 {
			pageHeight = rootHeight
		} else {
			pageHeight = 120
		}
	}

	return pageWidth, pageHeight
}

// EbookNote 表示电子书云端划线与书摘笔记（见 CONTRACT §3/§4）。
type EbookNote struct {
	ID           string `json:"id,omitempty"`
	Text         string `json:"text"`
	Note         string `json:"note"`
	ChapterTitle string `json:"chapterTitle"`
	CreateTime   int64  `json:"createTime"`
	SectionID    string `json:"sectionId,omitempty"`
}

type rawEbookNotesResp struct {
	List []struct {
		NoteID     int64  `json:"note_id"`
		NoteIDHazy string `json:"note_id_hazy"`
		NoteIDStr  string `json:"note_id_str"`
		Note       string `json:"note"`
		Content    string `json:"content"`
		NoteTitle  string `json:"note_title"`
		NoteLine   string `json:"note_line"`
		CreateTime int64  `json:"create_time"`
		Extra      struct {
			BookSection string `json:"book_section"`
			SubTitle    string `json:"sub_title"`
		} `json:"extra"`
	} `json:"list"`
}

// EbookNotes 获取电子书云端划线与笔记列表（POST /api/pc/ledgers/ebook/list）。
func (c *Client) EbookNotes(enid string) ([]EbookNote, error) {
	var raw rawEbookNotesResp
	err := c.postJSON("/api/pc/ledgers/ebook/list", map[string]any{
		"book_enid": enid,
	}, &raw)
	if err != nil {
		return nil, err
	}

	notes := make([]EbookNote, 0, len(raw.List))
	for _, item := range raw.List {
		id := firstNonEmpty(item.NoteIDHazy, item.NoteIDStr)
		if id == "" && item.NoteID != 0 {
			id = strconv.FormatInt(item.NoteID, 10)
		}
		ct := item.CreateTime
		if ct > 1_000_000_000_000 {
			ct /= 1000
		}
		chapterTitle := firstNonEmpty(item.NoteTitle, item.Extra.SubTitle, item.Extra.BookSection)
		text := item.NoteLine
		note := item.Note
		if text == "" && note == "" && item.Content != "" {
			text = item.Content
		}
		notes = append(notes, EbookNote{
			ID:           id,
			Text:         text,
			Note:         note,
			ChapterTitle: chapterTitle,
			CreateTime:   ct,
			SectionID:    item.Extra.BookSection,
		})
	}
	return notes, nil
}

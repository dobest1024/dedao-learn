package dedao

import "strings"

// User 表示得到当前登录用户信息（见 CONTRACT §3/§4）。
type User struct {
	UIDHazy         string `json:"uidHazy"`
	Nickname        string `json:"nickname"`
	Avatar          string `json:"avatar"`
	TodayStudyTime  int    `json:"todayStudyTime"`
	StudySerialDays int    `json:"studySerialDays"`
}

type rawUser struct {
	UIDHazy          string `json:"uid_hazy"`
	UIDHazyCamel     string `json:"uidHazy"`
	Nickname         string `json:"nickname"`
	Avatar           string `json:"avatar"`
	TodayStudyTime   int    `json:"today_study_time"`
	TodayStudyCamel  int    `json:"todayStudyTime"`
	StudySerialDays  int    `json:"study_serial_days"`
	StudySerialCamel int    `json:"studySerialDays"`
}

// User 获取当前登录用户信息（GET /api/pc/user/info）。
func (c *Client) User() (*User, error) {
	var raw rawUser
	if err := c.getJSON("/api/pc/user/info", nil, &raw); err != nil {
		return nil, err
	}
	u := &User{
		UIDHazy:         firstNonEmpty(raw.UIDHazy, raw.UIDHazyCamel),
		Nickname:        raw.Nickname,
		Avatar:          raw.Avatar,
		TodayStudyTime:  firstNonZero(raw.TodayStudyTime, raw.TodayStudyCamel),
		StudySerialDays: firstNonZero(raw.StudySerialDays, raw.StudySerialCamel),
	}
	return u, nil
}

// RecentProgress 表示最近学习条目的进度信息。
type RecentProgress struct {
	Intro       string `json:"intro"`
	Progress    int    `json:"progress"`
	MaxProgress int    `json:"max_progress"`
	IsFinish    int    `json:"is_finish"`
	Unit        string `json:"uint"`
}

// RecentItem 表示最近学习列表单条记录。
// LastStudiedAt 已统一换算为 Unix 秒；Timestamp 保留上游原始毫秒游标。
type RecentItem struct {
	Enid          string         `json:"enid"`
	ProductID     int            `json:"productId"`
	ProductType   int            `json:"productType"`
	Category      string         `json:"category"`
	TypeName      string         `json:"typeName"`
	Title         string         `json:"title"`
	Author        string         `json:"author"`
	Cover         string         `json:"cover"`
	IndexImg      string         `json:"indexImg,omitempty"`
	SquareImg     string         `json:"squareImg,omitempty"`
	Timestamp     int64          `json:"timestamp"`
	LastStudiedAt int64          `json:"lastStudiedAt"`
	LastInfo      string         `json:"lastInfo"`
	Progress      int            `json:"progress"`
	ProgressIntro RecentProgress `json:"progressIntro"`
}

// RecentPage 表示最近学习分页响应。
type RecentPage struct {
	List      []RecentItem `json:"list"`
	HasMore   bool         `json:"hasMore"`
	NextMaxID int64        `json:"nextMaxId"`
}

type rawRecentResp struct {
	List        []rawRecentItem `json:"list"`
	Timestamp   int64           `json:"timestamp"`
	CurrentTime int64           `json:"current_time"`
	HasMore     bool            `json:"has_more"`
}

type rawRecentItem struct {
	ProductID     int            `json:"product_id"`
	ProductType   int            `json:"product_type"`
	ProductIDHazy string         `json:"product_id_hazy"`
	TypeName      string         `json:"type_name"`
	Title         string         `json:"title"`
	Author        string         `json:"author"`
	IndexImg      string         `json:"index_img"`
	SquareImg     string         `json:"square_img"`
	Timestamp     int64          `json:"timestamp"`
	LastInfo      string         `json:"last_info"`
	ProgressIntro RecentProgress `json:"progress_intro"`
}

// Recent 获取用户最近学习记录（POST /api/pc/blade/v2/recent）。
// uidHazy 为空时会自动调用 User() 获取当前账号 uid_hazy。
func (c *Client) Recent(uidHazy string, maxID int64, size int) (*RecentPage, error) {
	uidHazy = strings.TrimSpace(uidHazy)
	if uidHazy == "" {
		u, err := c.User()
		if err != nil {
			return nil, err
		}
		uidHazy = u.UIDHazy
	}
	if size <= 0 {
		size = 20
	}

	var raw rawRecentResp
	err := c.postJSON("/api/pc/blade/v2/recent", map[string]any{
		"filter_product_type": true,
		"max_id":              maxID,
		"page_size":           size,
		"product_type":        "",
		"uid_hazy":            uidHazy,
	}, &raw)
	if err != nil {
		return nil, err
	}

	items := make([]RecentItem, 0, len(raw.List))
	var nextMaxID int64
	for _, it := range raw.List {
		sec := it.Timestamp
		if sec > 1_000_000_000_000 {
			sec /= 1000
		}
		pct := computeRecentPercent(it.ProgressIntro)
		items = append(items, RecentItem{
			Enid:          it.ProductIDHazy,
			ProductID:     it.ProductID,
			ProductType:   it.ProductType,
			Category:      inferCategoryFromProductType(it.ProductType, it.TypeName),
			TypeName:      it.TypeName,
			Title:         it.Title,
			Author:        it.Author,
			Cover:         firstNonEmpty(it.SquareImg, it.IndexImg),
			IndexImg:      it.IndexImg,
			SquareImg:     it.SquareImg,
			Timestamp:     it.Timestamp,
			LastStudiedAt: sec,
			LastInfo:      it.LastInfo,
			Progress:      pct,
			ProgressIntro: it.ProgressIntro,
		})
		if it.Timestamp > 0 {
			nextMaxID = it.Timestamp
		}
	}

	return &RecentPage{
		List:      items,
		HasMore:   raw.HasMore,
		NextMaxID: nextMaxID,
	}, nil
}

func computeRecentPercent(p RecentProgress) int {
	if p.IsFinish == 1 {
		return 100
	}
	if p.MaxProgress > 0 && p.Progress >= 0 {
		pct := p.Progress * 100 / p.MaxProgress
		if pct > 100 {
			pct = 100
		}
		return pct
	}
	if p.Progress >= 0 && p.Progress <= 100 {
		return p.Progress
	}
	return 0
}

func inferCategoryFromProductType(pType int, typeName string) string {
	switch pType {
	case 2:
		return CateEbook
	case 13, 1013:
		return CateAudioBook
	}
	if strings.Contains(typeName, "电子书") {
		return CateEbook
	}
	if strings.Contains(typeName, "听书") {
		return CateAudioBook
	}
	return CateCourse
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func firstNonZero(vals ...int) int {
	for _, v := range vals {
		if v != 0 {
			return v
		}
	}
	return 0
}

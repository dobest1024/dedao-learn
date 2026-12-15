package dedao

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
)

const (
	CateCourse    = "bauhinia"
	CateAudioBook = "odob"
	CateEbook     = "ebook"
)

// Category 表示书房已购分类计数（见 CONTRACT §3/§4）。
type Category struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Count    int    `json:"count"`
}

type rawCategoryResp struct {
	List []Category `json:"list"`
	Data struct {
		List []Category `json:"list"`
	} `json:"data"`
}

// Categories 获取已购分类及数量（POST /api/hades/v1/index/detail）。
func (c *Client) Categories() ([]Category, error) {
	var raw rawCategoryResp
	if err := c.postJSON("/api/hades/v1/index/detail", nil, &raw); err != nil {
		return nil, err
	}
	if len(raw.Data.List) > 0 {
		return raw.Data.List, nil
	}
	if raw.List != nil {
		return raw.List, nil
	}
	return []Category{}, nil
}

// OdobGroupExtInfo 表示名家讲书合集的附加信息。
type OdobGroupExtInfo struct {
	GroupType            int      `json:"group_type"`
	GroupTypeName        string   `json:"group_type_name"`
	OdobTotalDuration    int      `json:"odob_total_duration"`
	OdobAliasList        []string `json:"odob_alias_list"`
	ProgressPercent      int      `json:"progress_percent"`
	ProgressLearnedCount int      `json:"progress_learned_count"`
	PublishTime          string   `json:"publish_time"`
	PublishStatus        int      `json:"publish_status"`
	AudioDetail          Audio    `json:"audio_detail"`
}

// Product 表示已购课程 / 听书 / 电子书条目（已展开分组，附带 GroupTitle）。
type Product struct {
	Enid             string           `json:"enid"`
	ID               int              `json:"id"`
	Category         string           `json:"category"`
	Kind             string           `json:"kind"` // "course" | "odob" | "odobGroup" | "ebook"
	Type             int              `json:"type"`
	ProductType      int              `json:"productType"`
	ClassType        int              `json:"classType"`
	ClassID          int              `json:"classId"`
	Title            string           `json:"title"`
	Author           string           `json:"author"`
	Intro            string           `json:"intro"`
	Cover            string           `json:"cover"`
	Icon             string           `json:"icon"`
	Progress         int              `json:"progress"`
	Duration         int              `json:"duration"`
	TotalCount       int              `json:"totalCount"`
	PublishCount     int              `json:"publishCount"`
	CourseNum        int              `json:"courseNum"`
	PublishNum       int              `json:"publishNum"`
	IsFinished       bool             `json:"isFinished"`
	ClassFinished    bool             `json:"classFinished"`
	LastActionTime   int64            `json:"lastActionTime"`
	LastRead         string           `json:"lastRead,omitempty"`
	HasPlayAuth      bool             `json:"hasPlayAuth"`
	AliasID          string           `json:"aliasId,omitempty"`
	AudioDetail      Audio            `json:"audioDetail"`
	OdobGroupExtInfo OdobGroupExtInfo `json:"odobGroupExtInfo"`
	IsGroup          bool             `json:"isGroup"`
	GroupID          int              `json:"groupId"`
	GroupTitle       string           `json:"groupTitle"`
}

type rawProduct struct {
	Enid             string           `json:"enid"`
	ID               int              `json:"id"`
	Type             int              `json:"type"`
	ClassType        int              `json:"class_type"`
	ClassID          int              `json:"class_id"`
	ClassFinished    bool             `json:"class_finished"`
	Title            string           `json:"title"`
	Intro            string           `json:"intro"`
	ProductIntro     string           `json:"product_intro"`
	Author           string           `json:"author"`
	Icon             string           `json:"icon"`
	Progress         int              `json:"progress"`
	Duration         int              `json:"duration"`
	CourseNum        int              `json:"course_num"`
	PublishNum       int              `json:"publish_num"`
	LastActionTime   int64            `json:"last_action_time"`
	LastRead         string           `json:"last_read"`
	IsFinished       flexibleBool     `json:"is_finished"`
	HasPlayAuth      bool             `json:"has_play_auth"`
	AudioDetail      rawAudio         `json:"audio_detail"`
	OdobGroupExtInfo OdobGroupExtInfo `json:"odob_group_ext_info"`
	IsGroup          bool             `json:"is_group"`
	GroupID          int              `json:"group_id"`
}

type rawProductList struct {
	List          []rawProduct `json:"list"`
	Total         int          `json:"total"`
	IsMore        int          `json:"is_more"`
	HasSingleBook bool         `json:"has_single_book"`
}

type flexibleBool bool

func (b *flexibleBool) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	switch s {
	case "true", "1", `"1"`, `"true"`:
		*b = true
	default:
		*b = false
	}
	return nil
}

// ProductsAll 拉取某分类（"bauhinia" | "odob" | "ebook"）全部已购内容，并自动展开分组。
func (c *Client) ProductsAll(category string) ([]Product, error) {
	category = strings.TrimSpace(category)
	if category == "" {
		category = CateCourse
	}

	const pageSize = 36
	const maxPages = 200

	var rawAll []rawProduct
	fetched := 0
	for page := 1; page <= maxPages; page++ {
		var resp rawProductList
		err := c.postJSON("/api/hades/v2/product/list", map[string]any{
			"category":        category,
			"display_group":   true,
			"filter":          "all",
			"group_id":        0,
			"order":           "study",
			"filter_complete": 0,
			"page":            page,
			"page_size":       pageSize,
			"sort_type":       "desc",
		}, &resp)
		if err != nil {
			return nil, err
		}
		if len(resp.List) == 0 {
			break
		}
		rawAll = append(rawAll, resp.List...)
		fetched += len(resp.List)

		totalPages := 0
		if resp.Total > 0 {
			totalPages = int(math.Ceil(float64(resp.Total) / float64(pageSize)))
		}
		if resp.IsMore == 0 && (totalPages == 0 || page >= totalPages || fetched >= resp.Total) {
			break
		}
		if totalPages > 0 && page >= totalPages && resp.IsMore == 0 {
			break
		}
	}

	out := make([]Product, 0, len(rawAll))
	seen := make(map[string]int)

	appendProduct := func(rp rawProduct, groupTitle string, groupID int) {
		p := normalizeProduct(rp, category, groupTitle, groupID)
		if p.Enid == "" {
			return
		}
		if idx, ok := seen[p.Enid]; ok {
			if out[idx].GroupTitle == "" && p.GroupTitle != "" {
				out[idx].GroupTitle = p.GroupTitle
				out[idx].GroupID = p.GroupID
			}
			return
		}
		seen[p.Enid] = len(out)
		out = append(out, p)
	}

	for _, item := range rawAll {
		if item.IsGroup && item.GroupID > 0 {
			children, err := c.productGroupAll(category, item.GroupID)
			if err != nil {
				return nil, err
			}
			for _, child := range children {
				appendProduct(child, item.Title, item.GroupID)
			}
			continue
		}
		appendProduct(item, "", 0)
	}

	return out, nil
}

func (c *Client) productGroupAll(category string, groupID int) ([]rawProduct, error) {
	const pageSize = 36
	const maxPages = 200

	var all []rawProduct
	fetched := 0
	for page := 1; page <= maxPages; page++ {
		var resp rawProductList
		err := c.postJSON("/api/hades/v2/product/group/list", map[string]any{
			"category":        category,
			"display_group":   false,
			"filter":          "all",
			"group_id":        groupID,
			"order":           "study",
			"filter_complete": 0,
			"page":            page,
			"page_size":       pageSize,
			"sort_type":       "desc",
		}, &resp)
		if err != nil {
			return nil, err
		}
		if len(resp.List) == 0 {
			break
		}
		all = append(all, resp.List...)
		fetched += len(resp.List)

		totalPages := 0
		if resp.Total > 0 {
			totalPages = int(math.Ceil(float64(resp.Total) / float64(pageSize)))
		}
		if resp.IsMore == 0 && (totalPages == 0 || page >= totalPages || fetched >= resp.Total) {
			break
		}
	}
	return all, nil
}

func normalizeProduct(rp rawProduct, category, groupTitle string, groupID int) Product {
	audio := rp.AudioDetail.toAudio()
	aliasID := firstNonEmpty(audio.AliasID, rp.OdobGroupExtInfo.AudioDetail.AliasID)

	kind := "course"
	switch category {
	case CateEbook:
		kind = "ebook"
	case CateAudioBook:
		if rp.Type == 1013 || len(rp.OdobGroupExtInfo.OdobAliasList) > 0 || rp.OdobGroupExtInfo.GroupType > 0 {
			kind = "odobGroup"
		} else {
			kind = "odob"
		}
	}

	totalCount := rp.CourseNum
	publishCount := rp.PublishNum
	if kind == "odobGroup" && totalCount == 0 && len(rp.OdobGroupExtInfo.OdobAliasList) > 0 {
		totalCount = len(rp.OdobGroupExtInfo.OdobAliasList)
		if publishCount == 0 {
			publishCount = totalCount
		}
	} else if kind == "odob" && totalCount == 0 {
		totalCount = 1
		if publishCount == 0 {
			publishCount = 1
		}
	}

	progress := rp.Progress
	if progress == 0 && rp.OdobGroupExtInfo.ProgressPercent > 0 {
		progress = rp.OdobGroupExtInfo.ProgressPercent
	}
	if progress < 0 {
		progress = 0
	} else if progress > 100 {
		progress = 100
	}

	lastAct := rp.LastActionTime
	if lastAct > 1_000_000_000_000 {
		lastAct /= 1000
	}

	gid := rp.GroupID
	if groupID > 0 {
		gid = groupID
	}

	return Product{
		Enid:             rp.Enid,
		ID:               rp.ID,
		Category:         category,
		Kind:             kind,
		Type:             rp.Type,
		ProductType:      rp.Type,
		ClassType:        rp.ClassType,
		ClassID:          rp.ClassID,
		Title:            rp.Title,
		Author:           rp.Author,
		Intro:            firstNonEmpty(rp.Intro, rp.ProductIntro),
		Cover:            rp.Icon,
		Icon:             rp.Icon,
		Progress:         progress,
		Duration:         rp.Duration,
		TotalCount:       totalCount,
		PublishCount:     publishCount,
		CourseNum:        totalCount,
		PublishNum:       publishCount,
		IsFinished:       bool(rp.IsFinished),
		ClassFinished:    rp.ClassFinished,
		LastActionTime:   lastAct,
		LastRead:         rp.LastRead,
		HasPlayAuth:      rp.HasPlayAuth,
		AliasID:          aliasID,
		AudioDetail:      audio,
		OdobGroupExtInfo: rp.OdobGroupExtInfo,
		IsGroup:          rp.IsGroup,
		GroupID:          gid,
		GroupTitle:       groupTitle,
	}
}

// CourseIntro 表示课程介绍段落。
type CourseIntro struct {
	Type    int    `json:"type"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

// Chapter 表示课程章节信息。
type Chapter struct {
	ID             int           `json:"id"`
	IDStr          string        `json:"id_str"`
	ClassID        int           `json:"class_id"`
	ClassIDStr     string        `json:"class_id_str"`
	OrderName      string        `json:"order_name"`
	Name           string        `json:"name"`
	Intro          string        `json:"intro"`
	PhaseNum       int           `json:"phase_num"`
	Status         int           `json:"status"`
	OrderNum       int           `json:"order_num"`
	IsFinished     int           `json:"is_finished"`
	UpdateTime     int64         `json:"update_time"`
	AppendageCount int           `json:"appendage_count"`
	ArticleList    []ArticleBase `json:"article_list"`
}

// ClassInfo 表示课程主体与讲师元信息。
type ClassInfo struct {
	ID                  int    `json:"id"`
	IDStr               string `json:"id_str"`
	Enid                string `json:"enid"`
	ProductID           int    `json:"product_id"`
	ProductType         int    `json:"product_type"`
	HasChapter          int    `json:"has_chapter"`
	Name                string `json:"name"`
	Intro               string `json:"intro"`
	PhaseNum            int    `json:"phase_num"`
	CurrentArticleCount int    `json:"current_article_count"`
	Highlight           string `json:"highlight"`
	Price               int    `json:"price"`
	IndexImg            string `json:"index_img"`
	Logo                string `json:"logo"`
	SquareImg           string `json:"square_img"`
	OutlineImg          string `json:"outline_img"`
	PlayerImg           string `json:"player_img"`
	LecturerUID         int    `json:"lecturer_uid"`
	LecturerName        string `json:"lecturer_name"`
	LecturerTitle       string `json:"lecturer_title"`
	LecturerIntro       string `json:"lecturer_intro"`
	LecturerNameAndTitle string `json:"lecturer_name_and_title"`
	LecturerAvatar      string `json:"lecturer_avatar"`
	IsFinished          int    `json:"is_finished"`
	UpdateTime          int64  `json:"update_time"`
	DefaultSortReverse  bool   `json:"default_sort_reverse"`
	WithoutAudio        bool   `json:"without_audio"`
	VideoCover          string `json:"video_cover"`
	FormalArticleCount  int    `json:"formal_article_count"`
	VideoClass          int    `json:"video_class"`
}

// CourseInfo 表示课程详情（含 ClassInfo 与 ChapterList）。
type CourseInfo struct {
	ClassInfo              ClassInfo     `json:"class_info"`
	Items                  []CourseIntro `json:"items"`
	IntroArticle           ArticleIntro  `json:"intro_article"`
	ChapterList            []Chapter     `json:"chapter_list"`
	FlatArticleList        []ArticleBase `json:"flat_article_list"`
	HasMoreFlatArticleList bool          `json:"has_more_flat_article_list"`
}

// CourseInfo 获取课程详情（POST /pc/bauhinia/pc/class/info）。
func (c *Client) CourseInfo(enid string) (*CourseInfo, error) {
	var info CourseInfo
	err := c.postJSON("/pc/bauhinia/pc/class/info", map[string]any{
		"detail_id": enid,
		"is_login":  1,
	}, &info)
	if err != nil {
		return nil, err
	}
	return &info, nil
}

// ArticleBase 表示课程单讲基础元数据。
type ArticleBase struct {
	ID             int      `json:"id"`
	IDStr          string   `json:"id_str"`
	Enid           string   `json:"enid"`
	ClassEnid      string   `json:"class_enid"`
	OriginID       int      `json:"origin_id"`
	OriginIDStr    string   `json:"origin_id_str"`
	ProductType    int      `json:"product_type"`
	ProductID      int      `json:"product_id"`
	ProductIDStr   string   `json:"product_id_str"`
	ClassID        int      `json:"class_id"`
	ClassIDStr     string   `json:"class_id_str"`
	ChapterID      int      `json:"chapter_id"`
	ChapterIDStr   string   `json:"chapter_id_str"`
	Title          string   `json:"title"`
	Logo           string   `json:"logo"`
	URL            string   `json:"url"`
	Summary        string   `json:"summary"`
	PublishTime    int64    `json:"publish_time"`
	PushTime       int64    `json:"push_time"`
	CreateTime     int64    `json:"create_time"`
	UpdateTime     int64    `json:"update_time"`
	DdArticleID    int64    `json:"dd_article_id"`
	DdArticleIDStr string   `json:"dd_article_id_str"`
	DdArticleToken string   `json:"dd_article_token"`
	CurLearnCount  int      `json:"cur_learn_count"`
	IsFreeTry      bool     `json:"is_free_try"`
	IsUserFreeTry  bool     `json:"is_user_free_try"`
	OrderNum       int      `json:"order_num"`
	IsLike         bool     `json:"is_like"`
	IsRead         bool     `json:"is_read"`
	AudioAliasIds  []string `json:"audio_alias_ids"`
	IsBuy          flexibleBool `json:"is_buy"`
	DdMediaID      int64    `json:"dd_media_id"`
	DdMediaIDStr   string   `json:"dd_media_id_str"`
	VideoStatus    int      `json:"video_status"` // 1 表示视频课
}

// MediaBaseInfo 表示单讲媒体鉴权信息（1=音频，2=视频）。
type MediaBaseInfo struct {
	MediaType     int    `json:"media_type"`
	SourceID      string `json:"source_id"`
	SecurityToken string `json:"security_token"`
}

// VideoInfo 表示单讲附带的视频流元数据。
type VideoInfo struct {
	Token           string  `json:"token"`
	TokenVersion    int     `json:"token_version"`
	CoverImg        string  `json:"cover_img"`
	DdMediaID       int64   `json:"dd_media_id"`
	DdMediaIDStr    string  `json:"dd_media_id_str"`
	Duration        int     `json:"duration"`
	Bitrate480      string  `json:"bitrate_480"`
	Bitrate480Size  int     `json:"bitrate_480_size"`
	Bitrate720      string  `json:"bitrate_720"`
	Bitrate720Size  int     `json:"bitrate_720_size"`
	Bitrate1080     string  `json:"bitrate_1080"`
	Bitrate1080Size int     `json:"bitrate_1080_size"`
	IsDrm           bool    `json:"is_drm"`
	ListenProgress  float64 `json:"listen_progress"`
	ListenFinished  bool    `json:"listen_finished"`
	Caption         string  `json:"caption"`
	VttCaption      string  `json:"vtt_caption"`
}

// VideoList 兼容上游 video 字段为数组、单对象或 null 的情况。
type VideoList []VideoInfo

func (vl *VideoList) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*vl = nil
		return nil
	}
	if strings.HasPrefix(s, "[") {
		var arr []VideoInfo
		if err := json.Unmarshal(data, &arr); err != nil {
			return err
		}
		*vl = arr
		return nil
	}
	if strings.HasPrefix(s, "{") {
		var single VideoInfo
		if err := json.Unmarshal(data, &single); err != nil {
			return err
		}
		*vl = []VideoInfo{single}
		return nil
	}
	return nil
}

// ArticleIntro 表示课程单讲条目（含音频与视频元数据）。
type ArticleIntro struct {
	ArticleBase
	MediaBaseInfo []MediaBaseInfo `json:"media_base_info"`
	Audio         *Audio          `json:"audio,omitempty"`
	Video         VideoList       `json:"video,omitempty"`
}

// Duration 返回单讲时长（秒）：优先 Audio.Duration，其次 Video[0].Duration。
func (a ArticleIntro) Duration() int {
	if a.Audio != nil && a.Audio.Duration > 0 {
		return a.Audio.Duration
	}
	if len(a.Video) > 0 && a.Video[0].Duration > 0 {
		return a.Video[0].Duration
	}
	return 0
}

// HasVideo 判断单讲是否含视频。
func (a ArticleIntro) HasVideo() bool {
	if a.VideoStatus == 1 {
		return true
	}
	if len(a.Video) > 0 && firstNonEmpty(a.Video[0].Bitrate720, a.Video[0].Bitrate1080, a.Video[0].Bitrate480) != "" {
		return true
	}
	for _, m := range a.MediaBaseInfo {
		if m.MediaType == 2 && m.SourceID != "" {
			return true
		}
	}
	return false
}

type rawArticleListResp struct {
	List         []rawArticleIntro `json:"article_list"`
	ClassID      int               `json:"class_id"`
	Ptype        int               `json:"ptype"`
	PID          int               `json:"pid"`
	Reverse      bool              `json:"reverse"`
	ChapterIDStr string            `json:"chapter_id"`
	MaxID        int               `json:"max_id"`
}

type rawArticleIntro struct {
	ArticleBase
	MediaBaseInfo []MediaBaseInfo `json:"media_base_info"`
	Audio         *rawAudio       `json:"audio,omitempty"`
	Video         VideoList       `json:"video,omitempty"`
}

func (r rawArticleIntro) toArticleIntro() ArticleIntro {
	var aud *Audio
	if r.Audio != nil {
		converted := r.Audio.toAudio()
		if converted.AliasID != "" || converted.MP3PlayURL != "" || converted.Duration > 0 || converted.Title != "" {
			aud = &converted
		}
	}
	return ArticleIntro{
		ArticleBase:   r.ArticleBase,
		MediaBaseInfo: r.MediaBaseInfo,
		Audio:         aud,
		Video:         r.Video,
	}
}

// ArticlesAll 使用 max_id 游标拉取课程全部文章列表，支持未购买课程回退免费试读列表。
func (c *Client) ArticlesAll(enid string, count int) ([]ArticleIntro, error) {
	pageSize := 30
	if count > 0 && count <= 50 {
		pageSize = count
	}

	const maxPages = 300
	maxID := 0
	out := make([]ArticleIntro, 0)
	seen := make(map[string]bool)

	for page := 0; page < maxPages; page++ {
		resp, err := c.articleListPage(enid, "", pageSize, maxID, false)
		if err != nil {
			return nil, err
		}
		if resp == nil || len(resp.List) == 0 {
			break
		}

		for _, rawItem := range resp.List {
			item := rawItem.toArticleIntro()
			key := item.Enid
			if key == "" && item.IDStr != "" {
				key = item.IDStr
			}
			if key != "" {
				if seen[key] {
					continue
				}
				seen[key] = true
			}
			out = append(out, item)
		}

		lastID := resp.List[len(resp.List)-1].ID
		if len(resp.List) < pageSize || lastID == 0 || lastID == maxID {
			break
		}
		maxID = lastID
	}

	return out, nil
}

func (c *Client) articleListPage(enid, chapterID string, count, maxID int, reverse bool) (*rawArticleListResp, error) {
	var resp rawArticleListResp
	err := c.postJSON("/api/pc/bauhinia/pc/class/purchase/article_list", map[string]any{
		"chapter_id":      chapterID,
		"count":           count,
		"detail_id":       enid,
		"include_edge":    false,
		"is_unlearn":      false,
		"max_id":          maxID,
		"max_order_num":   0,
		"reverse":         reverse,
		"since_id":        0,
		"since_order_num": 0,
		"unlearn_switch":  false,
	}, &resp)
	if err == nil {
		return &resp, nil
	}

	// 业务错误（如未购买课程）或匿名访客（未带登录态）回退到免费试听列表；已带凭据但 401 失效时直接返回 unauthorized
	var ae *APIError
	if !errors.As(err, &ae) || (ae.Kind != ErrKindBusiness && !(ae.Kind == ErrKindUnauthorized && c.cookies.IsEmpty())) {
		return nil, err
	}

	var freeResp rawArticleListResp
	freeErr := c.postJSON("/pc/bauhinia/pc/class/free_article_list", map[string]any{
		"chapter_id":      chapterID,
		"count":           count,
		"detail_id":       enid,
		"max_id":          maxID,
		"max_order_num":   0,
		"reverse":         reverse,
		"since_id":        0,
		"since_order_num": 0,
	}, &freeResp)
	if freeErr != nil {
		return nil, freeErr
	}
	return &freeResp, nil
}

// OutsideSPUExtra 名家讲书合集 SPU 扩展信息。
type OutsideSPUExtra struct {
	Enid                 string `json:"enid"`
	BookShelfStatus      bool   `json:"book_shelf_status"`
	GroupType            int    `json:"group_type"`
	GroupTypeName        string `json:"group_type_name"`
	IntroText            string `json:"intro_text"`
	NewestIntro          string `json:"newest_intro"`
	ProgressPercent      int    `json:"progress_percent"`
	ProgressLearnedCount int    `json:"progress_learned_count"`
	TeacherAvatar        string `json:"teacher_avatar"`
	TeacherIntro         string `json:"teacher_intro"`
	TeacherName          string `json:"teacher_name"`
}

// OutsideSPU 名家讲书合集主体信息。
type OutsideSPU struct {
	PType         int             `json:"ptype"`
	PID           int             `json:"pid"`
	Title         string          `json:"title"`
	Summary       string          `json:"summary"`
	Intro         string          `json:"intro"`
	Icon          string          `json:"icon"`
	LessonsNum    int             `json:"lessons_num"`
	GroupTypeID   int             `json:"group_type_id"`
	GroupTypeName string          `json:"group_type_name"`
	PublishTime   string          `json:"publish_time"`
	Extra         OutsideSPUExtra `json:"extra"`
}

// OutsideItemExtra 名家讲书子条目扩展信息。
type OutsideItemExtra struct {
	Enid                string `json:"enid"`
	Duration            int    `json:"duration"`
	GroupType           int    `json:"group_type"`
	GroupTypeName       string `json:"group_type_name"`
	AudioAliasID        string `json:"audio_alias_id"`
	OdobAudioDetail     Audio  `json:"odob_audio_detail"`
	ProgressMaxProgress int    `json:"progress_max_progress"`
	ProgressLearned     bool   `json:"progress_learned"`
	ProgressIsFinish    bool   `json:"progress_is_finish"`
	PublishTime         int64  `json:"publish_time"`
}

// OutsideItem 名家讲书合集内的单本听书条目。
type OutsideItem struct {
	PType       int              `json:"ptype"`
	PID         int              `json:"pid"`
	Title       string           `json:"title"`
	Summary     string           `json:"summary"`
	Intro       string           `json:"intro"`
	Icon        string           `json:"icon"`
	PublishTime string           `json:"publish_time"`
	Extra       OutsideItemExtra `json:"extra"`
}

// OutsideDetail 名家讲书合集详情。
type OutsideDetail struct {
	SPU          OutsideSPU    `json:"spu"`
	Items        []OutsideItem `json:"items"`
	Count        int           `json:"count"`
	CurrentCount int           `json:"current_count"`
	HasMore      bool          `json:"has_more"`
}

// OutsideDetail 获取名家讲书合集详情（POST /pc/sunflower/v1/depot/outside/detail）。
func (c *Client) OutsideDetail(enid string) (*OutsideDetail, error) {
	var detail OutsideDetail
	err := c.postJSON("/pc/sunflower/v1/depot/outside/detail", map[string]any{
		"product_enid": enid,
		"product_type": 1013,
	}, &detail)
	if err != nil {
		return nil, err
	}
	return &detail, nil
}

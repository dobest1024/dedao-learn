package dedao

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type flexibleString string

func (s *flexibleString) UnmarshalJSON(data []byte) error {
	t := strings.TrimSpace(string(data))
	if t == "" || t == "null" {
		*s = ""
		return nil
	}
	if strings.HasPrefix(t, `"`) {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return err
		}
		*s = flexibleString(str)
		return nil
	}
	*s = flexibleString(t)
	return nil
}

// AllCategoryNavEnid 为得到网页版官方分类页中「全部分类 / 全部」标签的固定 Enid。
const AllCategoryNavEnid = "X9vmWzAl54WYrJ78ayq1VjKbDeZRxzpvnpXEBOlvko9L026gdm3AnGNMDkG1x8JR"

var htmlTagRe = regexp.MustCompile(`<[^>]+>`)

// CatalogQuery 表示官方全部分类目录筛选与分页请求参数。
type CatalogQuery struct {
	ProductType  string `json:"productType"`  // "0"=全部, "66"=课程, "13"=听书(自动覆盖 13+1013), "2"=电子书
	NavigationID string `json:"navigationId"` // 一级学科分类 Enid，空串表示全部分类
	LabelID      string `json:"labelId"`      // 二级子分类 Enid，空串表示全部
	ClassfcName  string `json:"classfcName"`  // 分类名称，默认 "全部分类"
	NavType      int    `json:"navType"`      // 默认 0
	Sort         string `json:"sort"`         // "HOT" | "NEW"
	Page         int    `json:"page"`         // 从 0 开始
	PageSize     int    `json:"pageSize"`     // 默认 18
	RequestID    string `json:"requestId"`    // 翻页会话游标
}

type rawAlgoFilterParam struct {
	ClassfcName  string `json:"classfc_name"`
	LabelID      string `json:"label_id"`
	NavType      int    `json:"nav_type"`
	NavigationID string `json:"navigation_id"`
	Page         int    `json:"page"`
	PageSize     int    `json:"page_size"`
	ProductTypes string `json:"product_types"`
	RequestID    string `json:"request_id"`
	SortStrategy string `json:"sort_strategy"`
	TagsIDs      []any  `json:"tags_ids"`
}

func (q CatalogQuery) toAlgoParam() rawAlgoFilterParam {
	pt := strings.TrimSpace(q.ProductType)
	switch pt {
	case "":
		pt = "0"
	case "13":
		// 得到官网「听书」类型实际传 "13,1013"（同时覆盖单本听书 13 与名家讲书合集 1013）
		pt = "13,1013"
	}

	navID := strings.TrimSpace(q.NavigationID)
	if navID == AllCategoryNavEnid {
		navID = ""
	}
	labelID := strings.TrimSpace(q.LabelID)
	if labelID == AllCategoryNavEnid {
		labelID = ""
	}
	classfc := strings.TrimSpace(q.ClassfcName)
	if classfc == "" {
		classfc = "全部分类"
	}
	sort := strings.ToUpper(strings.TrimSpace(q.Sort))
	if sort != "NEW" && sort != "HOT" {
		sort = "HOT"
	}
	page := q.Page
	if page < 0 {
		page = 0
	}
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 18
	} else if pageSize > 50 {
		pageSize = 50
	}

	return rawAlgoFilterParam{
		ClassfcName:  classfc,
		LabelID:      labelID,
		NavType:      q.NavType,
		NavigationID: navID,
		Page:         page,
		PageSize:     pageSize,
		ProductTypes: pt,
		RequestID:    strings.TrimSpace(q.RequestID),
		SortStrategy: sort,
		TagsIDs:      []any{},
	}
}

// CatalogOption 表示筛选项（含可选二级子分类）。
type CatalogOption struct {
	Name       string          `json:"name"`
	Value      string          `json:"value"`
	SubOptions []CatalogOption `json:"subOptions,omitempty"`
}

// CatalogFilterResult 表示官方分类筛选器元数据。
type CatalogFilterResult struct {
	Total        int             `json:"total"`
	ProductTypes []CatalogOption `json:"productTypes"`
	Navigations  []CatalogOption `json:"navigations"`
	Sorts        []CatalogOption `json:"sorts"`
}

type rawAlgoOption struct {
	Name       string          `json:"name"`
	Value      string          `json:"value"`
	SubOptions []rawAlgoOption `json:"sub_options"`
}

type rawAlgoStrategy struct {
	Title      string          `json:"title"`
	IsMultiple bool            `json:"is_multiple"`
	IsHide     bool            `json:"is_hide"`
	Options    []rawAlgoOption `json:"options"`
}

type rawAlgoFilterResp struct {
	Total  int `json:"total"`
	Filter struct {
		Title        string          `json:"title"`
		ProductTypes rawAlgoStrategy `json:"product_types"`
		Navigations  rawAlgoStrategy `json:"navigations"`
		SortStrategy rawAlgoStrategy `json:"sort_strategy"`
	} `json:"filter"`
}

// CatalogFilter 获取官方分类筛选维度（POST /pc/label/v2/algo/pc/filter/list，支持匿名与已登录）。
func (c *Client) CatalogFilter(param CatalogQuery) (*CatalogFilterResult, error) {
	var raw rawAlgoFilterResp
	if err := c.postJSON("/pc/label/v2/algo/pc/filter/list", param.toAlgoParam(), &raw); err != nil {
		return nil, err
	}

	return &CatalogFilterResult{
		Total:        raw.Total,
		ProductTypes: normalizeProductTypeOptions(raw.Filter.ProductTypes.Options),
		Navigations:  normalizeNavigationOptions(raw.Filter.Navigations.Options),
		Sorts:        normalizeSortOptions(raw.Filter.SortStrategy.Options),
	}, nil
}

func normalizeProductTypeOptions(opts []rawAlgoOption) []CatalogOption {
	canonical := []CatalogOption{
		{Name: "全部", Value: "0"},
		{Name: "课程", Value: "66"},
		{Name: "听书", Value: "13"},
		{Name: "电子书", Value: "2"},
	}
	byVal := make(map[string]string, len(opts))
	var extras []CatalogOption
	known := map[string]bool{"0": true, "66": true, "13": true, "2": true}

	for _, o := range opts {
		name := strings.TrimSpace(o.Name)
		val := strings.TrimSpace(o.Value)
		if val == "13,1013" || (name == "听书" && strings.HasPrefix(val, "13")) {
			val = "13"
		}
		if name == "全部" && val == "" {
			val = "0"
		}
		if val == "" {
			continue
		}
		if name != "" {
			byVal[val] = name
		}
		if !known[val] && name != "" {
			known[val] = true
			extras = append(extras, CatalogOption{Name: name, Value: val})
		}
	}

	out := make([]CatalogOption, 0, len(canonical)+len(extras))
	for _, item := range canonical {
		if n := byVal[item.Value]; n != "" {
			item.Name = n
		}
		out = append(out, item)
	}
	out = append(out, extras...)
	return out
}

func normalizeNavigationOptions(opts []rawAlgoOption) []CatalogOption {
	if len(opts) == 0 {
		return []CatalogOption{{Name: "全部分类", Value: ""}}
	}
	out := make([]CatalogOption, 0, len(opts))
	hasAll := false
	for i, o := range opts {
		name := strings.TrimSpace(o.Name)
		val := strings.TrimSpace(o.Value)
		if name == "" {
			continue
		}
		if (i == 0 && (name == "全部分类" || name == "全部")) || val == AllCategoryNavEnid {
			val = ""
			hasAll = true
		}
		var subs []CatalogOption
		for j, sub := range o.SubOptions {
			sname := strings.TrimSpace(sub.Name)
			sval := strings.TrimSpace(sub.Value)
			if sname == "" {
				continue
			}
			if (j == 0 && (sname == "全部" || sname == "全部分类")) || sval == AllCategoryNavEnid {
				sval = ""
			}
			subs = append(subs, CatalogOption{
				Name:  sname,
				Value: sval,
			})
		}
		out = append(out, CatalogOption{
			Name:       name,
			Value:      val,
			SubOptions: subs,
		})
	}
	if !hasAll {
		out = append([]CatalogOption{{Name: "全部分类", Value: ""}}, out...)
	}
	return out
}

func normalizeSortOptions(opts []rawAlgoOption) []CatalogOption {
	var out []CatalogOption
	for _, o := range opts {
		name := strings.TrimSpace(o.Name)
		val := strings.TrimSpace(o.Value)
		if name == "" || val == "" {
			continue
		}
		out = append(out, CatalogOption{Name: name, Value: val})
	}
	if len(out) == 0 {
		return []CatalogOption{
			{Name: "最热", Value: "HOT"},
			{Name: "最新", Value: "NEW"},
		}
	}
	return out
}

// CatalogItem 表示官方全库或全站搜索中的统一内容卡片条目。
type CatalogItem struct {
	Enid           string `json:"enid"`
	Kind           string `json:"kind"` // "course" | "odob" | "odobGroup" | "ebook"
	ItemType       int    `json:"itemType"`
	ProductType    int    `json:"productType"`
	Title          string `json:"title"`
	Intro          string `json:"intro"`
	Author         string `json:"author"`
	Cover          string `json:"cover"`
	CornerImg      string `json:"cornerImg"`
	EpisodeCount   int    `json:"episodeCount"`
	PriceDesc      string `json:"priceDesc"`
	Duration       int    `json:"duration"`
	Score          string `json:"score"`
	UserScoreCount int    `json:"userScoreCount"`
	LearnCount     int    `json:"learnCount"`
	IsBuy          bool   `json:"isBuy"`
	IsVip          bool   `json:"isVip"`
	HasPlayAuth    bool   `json:"hasPlayAuth"`
	InShelf        bool   `json:"inShelf"`
	AliasID        string `json:"aliasId"`
	DdURL          string `json:"ddUrl"`
	PublishTime    string `json:"publishTime,omitempty"`
}

// CatalogPage 表示官方全库分页商品列表响应。
type CatalogPage struct {
	List      []CatalogItem `json:"list"`
	Total     int           `json:"total"`
	HasMore   bool          `json:"hasMore"`
	RequestID string        `json:"requestId"`
}

type rawAlgoProduct struct {
	ItemType             int          `json:"item_type"`
	ID                   int          `json:"id"`
	ProductType          int          `json:"product_type"`
	ProductID            int          `json:"product_id"`
	Name                 string       `json:"name"`
	Intro                string       `json:"intro"`
	Introduction         string       `json:"introduction"`
	PhaseNum             int          `json:"phase_num"`
	CollectionNum        int          `json:"collection_num"`
	LearnUserCount       int          `json:"learn_user_count"`
	IndexImg             string       `json:"index_img"`
	HorizontalImage      string       `json:"horizontal_image"`
	LecturersImg         string       `json:"lecturers_img"`
	PriceDesc            string       `json:"price_desc"`
	IsBuy                flexibleBool `json:"is_buy"`
	IsVip                flexibleBool `json:"is_vip"`
	CornerImg            string       `json:"corner_img"`
	CornerImgVertical    string       `json:"corner_img_vertical"`
	LecturerNameAndTitle string       `json:"lecturer_name_and_title"`
	LecturerName         string       `json:"lecturer_name"`
	LecturerTitle        string       `json:"lecturer_title"`
	AuthorList           []string     `json:"author_list"`
	IDOut                string       `json:"id_out"`
	HasPlayAuth          flexibleBool `json:"has_play_auth"`
	AudioID              string       `json:"audio_id"`
	AliasID              string       `json:"alias_id"`
	InBookrack           flexibleBool `json:"in_bookrack"`
	IsSubscribe          flexibleBool `json:"is_subscribe"`
	IsOnBookshelf        flexibleBool `json:"is_on_bookshelf"`
	Duration             int            `json:"duration"`
	DdURL                string         `json:"dd_url"`
	PublishTime          flexibleString `json:"publish_time"`
	Score                string         `json:"score"`
	UserScoreCount       int          `json:"user_score_count"`
	CostIntro            struct {
		Price string `json:"price"`
	} `json:"cost_intro"`
	ArticleInfo struct {
		ArticleAudioDuration int    `json:"article_audio_duration"`
		Image                string `json:"image"`
	} `json:"article_info"`
}

type rawAlgoProductResp struct {
	ProductList []rawAlgoProduct `json:"product_list"`
	RequestID   string           `json:"request_id"`
	Total       int              `json:"total"`
	IsMore      int              `json:"is_more"`
}

// CatalogProducts 获取官方分类下的分页内容列表（POST /pc/label/v2/algo/pc/product/list）。
func (c *Client) CatalogProducts(param CatalogQuery) (*CatalogPage, error) {
	var raw rawAlgoProductResp
	if err := c.postJSON("/pc/label/v2/algo/pc/product/list", param.toAlgoParam(), &raw); err != nil {
		return nil, err
	}

	items := make([]CatalogItem, 0, len(raw.ProductList))
	seen := make(map[string]bool, len(raw.ProductList))
	for _, p := range raw.ProductList {
		it, ok := p.toCatalogItem()
		if !ok {
			continue
		}
		key := it.Kind + ":" + it.Enid
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, it)
	}

	return &CatalogPage{
		List:      items,
		Total:     raw.Total,
		HasMore:   raw.IsMore != 0,
		RequestID: raw.RequestID,
	}, nil
}

func (p rawAlgoProduct) toCatalogItem() (CatalogItem, bool) {
	enid := strings.TrimSpace(p.IDOut)
	if enid == "" {
		return CatalogItem{}, false
	}
	kind := classifyCatalogKind(p.ItemType, p.ProductType)
	title := cleanInlineText(p.Name)
	intro := cleanInlineText(firstNonEmpty(p.Intro, p.Introduction))

	joinedAuthors := joinNonEmptyStrings(p.AuthorList, " / ")
	var author string
	if kind == "ebook" {
		author = firstNonEmpty(joinedAuthors, strings.TrimSpace(p.LecturerName), strings.TrimSpace(p.LecturerNameAndTitle))
	} else {
		author = firstNonEmpty(strings.TrimSpace(p.LecturerNameAndTitle), strings.TrimSpace(p.LecturerName), joinedAuthors)
	}
	if author == "" && (kind == "odob" || kind == "odobGroup") {
		author = extractSpeakerFromTitle(title, kind)
	}

	epCount := p.PhaseNum
	if epCount <= 0 {
		epCount = p.CollectionNum
	}
	dur := p.Duration
	if dur <= 0 {
		dur = p.ArticleInfo.ArticleAudioDuration
	}
	isBuy := bool(p.IsBuy)
	inShelf := bool(p.InBookrack) || bool(p.IsOnBookshelf) || bool(p.IsSubscribe) || isBuy

	return CatalogItem{
		Enid:           enid,
		Kind:           kind,
		ItemType:       p.ItemType,
		ProductType:    p.ProductType,
		Title:          title,
		Intro:          intro,
		Author:         author,
		Cover:          normalizeAssetURL(firstNonEmpty(p.IndexImg, p.HorizontalImage, p.LecturersImg, p.ArticleInfo.Image)),
		CornerImg:      normalizeAssetURL(firstNonEmpty(p.CornerImg, p.CornerImgVertical)),
		EpisodeCount:   epCount,
		PriceDesc:      strings.TrimSpace(firstNonEmpty(p.PriceDesc, p.CostIntro.Price)),
		Duration:       dur,
		Score:          cleanScoreString(p.Score),
		UserScoreCount: p.UserScoreCount,
		LearnCount:     p.LearnUserCount,
		IsBuy:          isBuy,
		IsVip:          bool(p.IsVip),
		HasPlayAuth:    bool(p.HasPlayAuth),
		InShelf:        inShelf,
		AliasID:        strings.TrimSpace(firstNonEmpty(p.AliasID, p.AudioID)),
		DdURL:          strings.TrimSpace(p.DdURL),
		PublishTime:    strings.TrimSpace(string(p.PublishTime)),
	}, true
}

func classifyCatalogKind(itemType, productType int) string {
	switch {
	case productType == 2 || itemType == 2:
		return "ebook"
	case productType == 1013 || itemType == 1013:
		return "odobGroup"
	case productType == 13 || itemType == 13:
		return "odob"
	default:
		return "course"
	}
}

type rawSearchHotResp struct {
	HotTabList []struct {
		Name string `json:"name"`
		List []struct {
			Title     string `json:"title"`
			SearchKey string `json:"searchKey"`
		} `json:"list"`
	} `json:"hot_tab_list"`
	RecommendMap []struct {
		List []struct {
			Name      string `json:"name"`
			SearchKey string `json:"search_key"`
		} `json:"list"`
	} `json:"recommend_map"`
}

// SearchHot 获取得到搜索框热门搜索词（POST /api/search/pc/hot）。
func (c *Client) SearchHot() ([]string, error) {
	isLogin := 0
	if !c.cookies.IsEmpty() {
		isLogin = 1
	}
	var raw rawSearchHotResp
	if err := c.postJSON("/api/search/pc/hot", map[string]any{"is_login": isLogin}, &raw); err != nil {
		return nil, err
	}

	out := make([]string, 0, 16)
	seen := make(map[string]bool, 24)
	addWord := func(w string) {
		w = cleanInlineText(w)
		if w == "" || seen[w] || len(out) >= 16 {
			return
		}
		seen[w] = true
		out = append(out, w)
	}
	for _, tab := range raw.HotTabList {
		for _, item := range tab.List {
			addWord(firstNonEmpty(item.SearchKey, item.Title))
		}
	}
	for _, rec := range raw.RecommendMap {
		for _, item := range rec.List {
			addWord(firstNonEmpty(item.SearchKey, item.Name))
		}
	}
	return out, nil
}

type rawSearchSuggestResp struct {
	List []struct {
		Type    int `json:"type"`
		TabType int `json:"tab_type"`
		Total   int `json:"total"`
		List    []struct {
			ID           int    `json:"id"`
			Type         int    `json:"type"`
			Tname        string `json:"tname"`
			Title        string `json:"title"`
			Author       string `json:"author"`
			Content      string `json:"content"`
			CptCnt       string `json:"cptCnt"`
			Image        string `json:"image"`
			URL          string `json:"url"`
			GoodsID      string `json:"goods_id"`
			GoodsType    string `json:"goods_type"`
			LogType      string `json:"log_type"`
			ProductScore string `json:"product_score"`
			Extra        struct {
				Enid           string `json:"enid"`
				Image          string `json:"image"`
				Img            string `json:"img"`
				Press          string `json:"press"`
				DoubanScore    string `json:"douban_score"`
				RecommendScore string `json:"recommend_score"`
				IsSphere       string `json:"is_sphere"`
			} `json:"extra"`
		} `json:"list"`
	} `json:"list"`
}

// SearchSuggest 调用得到官方全站搜索建议并统一映射为 CatalogItem（POST /api/search/pc/suggest）。
func (c *Client) SearchSuggest(query string, searchType int) ([]CatalogItem, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []CatalogItem{}, nil
	}
	if searchType <= 0 {
		searchType = 10
	}

	var raw rawSearchSuggestResp
	err := c.postJSON("/api/search/pc/suggest", map[string]any{
		"query":      query,
		"searchType": searchType,
	}, &raw)
	if err != nil {
		return nil, err
	}

	out := make([]CatalogItem, 0, 16)
	seen := make(map[string]bool, 16)

	for _, group := range raw.List {
		for _, item := range group.List {
			enid := strings.TrimSpace(item.Extra.Enid)
			if enid == "" || item.Extra.IsSphere == "1" {
				continue
			}
			pType := resolveSuggestProductType(item.Type, group.Type, item.GoodsType, item.LogType)
			if pType != 66 && pType != 13 && pType != 1013 && pType != 2 {
				continue
			}
			kind := classifyCatalogKind(pType, pType)
			key := kind + ":" + enid
			if seen[key] {
				continue
			}
			seen[key] = true

			title := cleanInlineText(item.Title)
			author := cleanInlineText(item.Author)
			if author == "" && (kind == "odob" || kind == "odobGroup") {
				author = extractSpeakerFromTitle(title, kind)
			}
			intro := truncateRunes(cleanInlineText(firstNonEmpty(item.Content, item.CptCnt)), 140)
			cover := normalizeAssetURL(firstNonEmpty(item.Image, item.Extra.Image, item.Extra.Img))
			score := cleanScoreString(firstNonEmpty(item.ProductScore, item.Extra.RecommendScore, item.Extra.DoubanScore))

			iType := pType
			if pType == 1013 {
				iType = 13
			}
			out = append(out, CatalogItem{
				Enid:        enid,
				Kind:        kind,
				ItemType:    iType,
				ProductType: pType,
				Title:       title,
				Intro:       intro,
				Author:      author,
				Cover:       cover,
				Score:       score,
				DdURL:       strings.TrimSpace(item.URL),
			})
		}
	}
	return out, nil
}

func resolveSuggestProductType(itemType, groupType int, goodsType, logType string) int {
	for _, v := range []int{itemType, groupType} {
		if v == 66 || v == 13 || v == 1013 || v == 2 {
			return v
		}
	}
	for _, s := range []string{goodsType, logType} {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			if n == 66 || n == 13 || n == 1013 || n == 2 {
				return n
			}
		}
	}
	return 0
}

// OdobTopicSection 表示单本听书公开详情页中的分段音频介绍。
type OdobTopicSection struct {
	Title    string `json:"title"`
	SubTitle string `json:"subTitle"`
}

// OdobDetail 表示单本每天听本书的公开详情（兼容传入 topic_encode_id 或 alias_id）。
type OdobDetail struct {
	Enid          string             `json:"enid"`
	AliasID       string             `json:"aliasId"`
	Title         string             `json:"title"`
	Summary       string             `json:"summary"`
	Intro         string             `json:"intro"`
	Cover         string             `json:"cover"`
	Duration      int                `json:"duration"`
	Price         string             `json:"price"`
	PublishTime   int64              `json:"publishTime"`
	Author        string             `json:"author"`
	AuthorIntro   string             `json:"authorIntro"`
	AuthorAvatar  string             `json:"authorAvatar"`
	IsVip         bool               `json:"isVip"`
	IsBuy         bool               `json:"isBuy"`
	IsLimitFree   bool               `json:"isLimitFree"`
	HasPlayAuth   bool               `json:"hasPlayAuth"`
	InShelf       bool               `json:"inShelf"`
	LearnCount    int                `json:"learnCount"`
	MP3PlayURL    string             `json:"mp3PlayUrl,omitempty"`
	TrialDuration int                `json:"trialDuration,omitempty"`
	DdArticleID   string             `json:"ddArticleId,omitempty"`
	Sections      []OdobTopicSection `json:"sections,omitempty"`
}

type rawOdobTopicDetailResp struct {
	Detail struct {
		ID             int            `json:"id"`
		AliasID        string         `json:"alias_id"`
		AudioID        string         `json:"audio_id"`
		TopicEncodeID  string         `json:"topic_encode_id"`
		Title          string         `json:"title"`
		Icon           string         `json:"icon"`
		Duration       int            `json:"duration"`
		AudioPrice     string         `json:"audio_price"`
		AudioSummary   string         `json:"audio_summary"`
		PublishTime    int64          `json:"publish_time"`
		DdArticleID    flexibleString `json:"dd_article_id"`
		DdArticleIDStr string         `json:"dd_article_id_str"`
		IsVip          flexibleBool   `json:"is_vip"`
		IsBuy          flexibleBool   `json:"is_buy"`
		InBookrack     flexibleBool   `json:"in_bookrack"`
		IsLimitFree    flexibleBool   `json:"is_limit_free"`
		HasPlayAuth    flexibleBool   `json:"has_play_auth"`
		LearnCount     int            `json:"learn_count"`
		AgencyDetail   struct {
			Name            string `json:"name"`
			Intro           string `json:"intro"`
			QcgMemberName   string `json:"qcg_member_name"`
			QcgMemberAvatar string `json:"qcg_member_avatar"`
		} `json:"agency_detail"`
		TopicSummary []struct {
			Title    string `json:"title"`
			SubTitle string `json:"sub_title"`
		} `json:"topic_summary"`
	} `json:"detail"`
}

type rawOdobAliasDetailResp struct {
	Detail struct {
		TopicEncodeID  string         `json:"topic_encode_id"`
		AudioID        string         `json:"audio_id"`
		AliasID        string         `json:"alias_id"`
		Title          string         `json:"title"`
		Summary        string         `json:"summary"`
		ShareSummary   string         `json:"share_summary"`
		Slogan         string         `json:"slogan"`
		Icon           string         `json:"icon"`
		IndexImg       string         `json:"index_img"`
		AudioListIcon  string         `json:"audio_list_icon"`
		Duration       int            `json:"duration"`
		ReaderName     string         `json:"reader_name"`
		MP3PlayURL     string         `json:"mp3_play_url"`
		TrialDuration  int            `json:"trial_duration"`
		DdArticleID    flexibleString `json:"dd_article_id"`
		DdArticleIDStr string         `json:"dd_article_id_str"`
		HasPlayAuth    flexibleBool   `json:"has_play_auth"`
		IsVip          flexibleBool   `json:"is_vip"`
		IsFree         int            `json:"is_free"`
	} `json:"audio_detail"`
}

// OdobAudioDetail 获取单本听书详情：自动兼容传入 topic_encode_id（如 algo/search 的 id_out/enid）或 alias_id。
func (c *Client) OdobAudioDetail(id string) (*OdobDetail, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "odob id is required"}
	}

	var (
		topicResp rawOdobTopicDetailResp
		hasTopic  bool
		topicErr  error
	)
	topicErr = c.getJSON("/pc/odob/pc/audio/detail", map[string]string{"topic_id_str": id}, &topicResp)
	if topicErr == nil && (strings.TrimSpace(topicResp.Detail.AliasID) != "" || strings.TrimSpace(topicResp.Detail.AudioID) != "" || strings.TrimSpace(topicResp.Detail.Title) != "") {
		hasTopic = true
	}

	var (
		aliasResp rawOdobAliasDetailResp
		hasAlias  bool
		aliasErr  error
	)
	aliasQueryID := id
	if hasTopic {
		if cand := firstNonEmpty(strings.TrimSpace(topicResp.Detail.AliasID), strings.TrimSpace(topicResp.Detail.AudioID)); cand != "" {
			aliasQueryID = cand
		}
	}
	aliasErr = c.postJSON("/pc/odob/pc/audio/detail/alias", map[string]any{"alias_id": aliasQueryID}, &aliasResp)
	if aliasErr == nil && (strings.TrimSpace(aliasResp.Detail.Title) != "" || aliasResp.Detail.Duration > 0 || strings.TrimSpace(aliasResp.Detail.MP3PlayURL) != "") {
		hasAlias = true
	}

	// 若调用方传入的是 alias_id，首轮 topic_id_str 未命中但 alias 接口返回了 topic_encode_id，则补查一次公开介绍
	if !hasTopic && hasAlias {
		if te := strings.TrimSpace(aliasResp.Detail.TopicEncodeID); te != "" && te != id {
			if err := c.getJSON("/pc/odob/pc/audio/detail", map[string]string{"topic_id_str": te}, &topicResp); err == nil &&
				(strings.TrimSpace(topicResp.Detail.AliasID) != "" || strings.TrimSpace(topicResp.Detail.AudioID) != "" || strings.TrimSpace(topicResp.Detail.Title) != "") {
				hasTopic = true
			}
		}
	}

	if !hasTopic && !hasAlias {
		if topicErr != nil {
			return nil, topicErr
		}
		if aliasErr != nil {
			return nil, aliasErr
		}
		return nil, &APIError{Kind: ErrKindBusiness, Code: 404, Msg: "未找到对应的听书内容"}
	}

	out := &OdobDetail{}
	if hasTopic {
		td := topicResp.Detail
		out.Enid = firstNonEmpty(strings.TrimSpace(td.TopicEncodeID), strings.TrimSpace(aliasResp.Detail.TopicEncodeID), id)
		out.AliasID = firstNonEmpty(strings.TrimSpace(td.AliasID), strings.TrimSpace(td.AudioID))
		out.Title = strings.TrimSpace(td.Title)
		out.Summary = strings.TrimSpace(td.AudioSummary)
		out.Cover = normalizeAssetURL(td.Icon)
		out.Duration = td.Duration
		out.Price = strings.TrimSpace(td.AudioPrice)
		out.PublishTime = td.PublishTime
		if out.PublishTime > 1_000_000_000_000 {
			out.PublishTime /= 1000
		}
		if ddID := firstNonEmpty(strings.TrimSpace(td.DdArticleIDStr), strings.TrimSpace(string(td.DdArticleID))); ddID != "" && ddID != "0" {
			out.DdArticleID = ddID
		}
		out.Author = strings.TrimSpace(firstNonEmpty(td.AgencyDetail.QcgMemberName, td.AgencyDetail.Name))
		out.AuthorIntro = strings.TrimSpace(td.AgencyDetail.Intro)
		out.AuthorAvatar = normalizeAssetURL(td.AgencyDetail.QcgMemberAvatar)
		out.IsVip = bool(td.IsVip)
		out.IsBuy = bool(td.IsBuy)
		out.IsLimitFree = bool(td.IsLimitFree)
		out.HasPlayAuth = bool(td.HasPlayAuth)
		out.InShelf = bool(td.InBookrack) || bool(td.IsBuy)
		out.LearnCount = td.LearnCount
		for _, sec := range td.TopicSummary {
			st := strings.TrimSpace(sec.Title)
			sb := strings.TrimSpace(sec.SubTitle)
			if st == "" && sb == "" {
				continue
			}
			out.Sections = append(out.Sections, OdobTopicSection{
				Title:    st,
				SubTitle: sb,
			})
		}
	}

	if hasAlias {
		ad := aliasResp.Detail
		if out.Enid == "" {
			out.Enid = firstNonEmpty(strings.TrimSpace(ad.TopicEncodeID), id)
		}
		if out.AliasID == "" || (strings.TrimSpace(topicResp.Detail.AliasID) == "" && strings.TrimSpace(ad.AliasID) != "") {
			out.AliasID = firstNonEmpty(strings.TrimSpace(ad.AliasID), strings.TrimSpace(ad.AudioID), out.AliasID, aliasQueryID)
		}
		if out.Title == "" {
			out.Title = strings.TrimSpace(ad.Title)
		}
		if out.Summary == "" {
			out.Summary = strings.TrimSpace(firstNonEmpty(ad.Summary, ad.Slogan, ad.ShareSummary))
		}
		if out.Cover == "" {
			out.Cover = normalizeAssetURL(firstNonEmpty(ad.Icon, ad.IndexImg, ad.AudioListIcon))
		}
		if out.Duration <= 0 {
			out.Duration = ad.Duration
		}
		if out.Author == "" {
			out.Author = strings.TrimSpace(ad.ReaderName)
		}
		if bool(ad.HasPlayAuth) {
			out.HasPlayAuth = true
		}
		if bool(ad.IsVip) {
			out.IsVip = true
		}
		if ad.IsFree == 1 {
			out.IsLimitFree = true
		}
		out.MP3PlayURL = strings.TrimSpace(ad.MP3PlayURL)
		out.TrialDuration = ad.TrialDuration
		if ddID := firstNonEmpty(strings.TrimSpace(ad.DdArticleIDStr), strings.TrimSpace(string(ad.DdArticleID))); ddID != "" && ddID != "0" {
			out.DdArticleID = ddID
		}
	}

	if out.AliasID == "" {
		out.AliasID = id
	}
	if out.Enid == "" {
		out.Enid = id
	}
	if out.Author == "" {
		out.Author = extractSpeakerFromTitle(out.Title, "odob")
	}

	var introParts []string
	if out.Summary != "" {
		introParts = append(introParts, out.Summary)
	}
	for _, sec := range out.Sections {
		if sec.Title != "" && sec.SubTitle != "" {
			introParts = append(introParts, "【"+sec.Title+"】\n"+sec.SubTitle)
		} else if sec.SubTitle != "" {
			introParts = append(introParts, sec.SubTitle)
		}
	}
	out.Intro = strings.Join(introParts, "\n\n")
	return out, nil
}

func cleanInlineText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "<") {
		s = htmlTagRe.ReplaceAllString(s, "")
	}
	return strings.Join(strings.Fields(s), " ")
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:maxRunes])) + "…"
}

func cleanScoreString(s string) string {
	s = strings.TrimSpace(s)
	switch s {
	case "", "0", "0.0", "0.00":
		return ""
	default:
		return s
	}
}

func normalizeAssetURL(u string) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "http://piccdn") || strings.HasPrefix(u, "http://staticcdn") {
		return "https://" + strings.TrimPrefix(u, "http://")
	}
	return u
}

func joinNonEmptyStrings(items []string, sep string) string {
	var cleaned []string
	for _, it := range items {
		if s := strings.TrimSpace(it); s != "" {
			cleaned = append(cleaned, s)
		}
	}
	return strings.Join(cleaned, sep)
}

func extractSpeakerFromTitle(title, kind string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return ""
	}
	for _, sep := range []string{"|", "｜"} {
		if idx := strings.LastIndex(title, sep); idx >= 0 {
			tail := strings.TrimSpace(title[idx+len(sep):])
			if tail != "" && utf8.RuneCountInString(tail) <= 24 {
				return tail
			}
		}
	}
	if kind == "odob" && strings.HasSuffix(title, "解读") {
		if idx := strings.LastIndexAny(title, " 　》"); idx >= 0 {
			tail := strings.TrimSpace(title[idx+1:])
			if strings.HasSuffix(tail, "解读") && utf8.RuneCountInString(tail) <= 18 {
				return tail
			}
		}
	}
	if kind == "odobGroup" {
		if idx := strings.Index(title, "·"); idx > 0 {
			head := strings.TrimSpace(title[:idx])
			if n := utf8.RuneCountInString(head); n >= 2 && n <= 10 {
				return head
			}
		}
	}
	return ""
}

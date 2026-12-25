package dedao

import (
	"encoding/json"
	"strconv"
	"strings"
)

// DefaultAIChannelID 得到 AI 学习圈默认频道 ID。
const DefaultAIChannelID = 1000

// ChannelInfo 学习圈频道信息。
type ChannelInfo struct {
	ChannelID            int               `json:"channel_id"`
	IsFree               bool              `json:"is_free"`
	IsSharable           bool              `json:"is_sharable"`
	IsShowEquity         bool              `json:"is_show_equity"`
	SubscriptionPType    int               `json:"subscription_ptype"`
	Theme                string            `json:"theme"`
	Title                string            `json:"title"`
	Description          string            `json:"description"`
	Logo                 string            `json:"logo"`
	Badge                string            `json:"badge"`
	ThemeColor           string            `json:"theme_color"`
	Host                 ChannelPerson     `json:"host"`
	Hosts                []ChannelPerson   `json:"hosts"`
	Guests               []ChannelPerson   `json:"guests"`
	EquityTitle          string            `json:"equity_title"`
	EquityDescription    string            `json:"equity_description"`
	GuestsURL            string            `json:"guests_url"`
	EquityURL            string            `json:"equity_url"`
	PurchaseURL          string            `json:"purchase_url"`
	GuestsDDURL          string            `json:"guests_ddurl"`
	EquityDDURL          string            `json:"equity_ddurl"`
	PurchaseDDURL        string            `json:"purchase_ddurl"`
	Statistics           ChannelStatistics `json:"statistics"`
	MainButton           string            `json:"main_button"`
	ViceButton           string            `json:"vice_button"`
	ViceLine             string            `json:"vice_line"`
	StyleSheet           ChannelStyleSheet `json:"style_sheet"`
	EquityManageDDURL    string            `json:"equity_manage_ddurl"`
	IsVIP                bool              `json:"is_vip"`
	IsPop                bool              `json:"is_pop"`
	ShowAIAssistant      bool              `json:"show_ai_assistant"`
	ShowNewClassesLayout bool              `json:"show_new_classes_layout"`
	ShowCouponRenewal    bool              `json:"show_coupon_renewal"`
	CountdownTips        string            `json:"countdown_tips"`
}

// ChannelPerson 频道人物（主持人/嘉宾通用）。
type ChannelPerson struct {
	UID    int    `json:"uid"`
	Name   string `json:"name"`
	Title  string `json:"title"`
	Bio    string `json:"bio"`
	Avatar string `json:"avatar"`
	VStat  int    `json:"v_stat"`
}

// ChannelStatistics 学习圈数据统计。
type ChannelStatistics struct {
	TotalSubscribers int                   `json:"total_subscribers"`
	SellingPoints    []ChannelSellingPoint `json:"selling_points"`
	ContentQuantity  int                   `json:"content_quantity"`
	Messages         []string              `json:"messages"`
	Tips             []string              `json:"tips"`
}

// ChannelSellingPoint 学习圈卖点统计项。
type ChannelSellingPoint struct {
	CountDesc string `json:"count_desc"`
	Name      string `json:"name"`
}

// ChannelStyleSheet 学习圈展示样式。
type ChannelStyleSheet struct {
	HostBG     string `json:"host_bg"`
	HostBorder string `json:"host_border"`
}

// ChannelHomepageCategory 频道首页一级分类。
type ChannelHomepageCategory struct {
	CategoryID       int                    `json:"category_id"`
	CategoryName     string                 `json:"category_name"`
	CategoryIcon     string                 `json:"category_icon"`
	CategoryDarkIcon string                 `json:"category_dark_icon"`
	List             []ChannelTopicCategory `json:"list"`
}

type channelTopicDetailEnvelope struct {
	Topic *ChannelTopicCategory `json:"topic"`
}

// ChannelTopicCategory 分类下的二级主题。
type ChannelTopicCategory struct {
	ID           int           `json:"id"`
	ChannelID    int           `json:"channel_id"`
	Title        string        `json:"title"`
	Icon         string        `json:"icon"`
	NightIcon    string        `json:"night_icon"`
	Intro        string        `json:"intro"`
	Description  string        `json:"description"`
	Status       int           `json:"status"`
	SortNo       int           `json:"sort_no"`
	ContentType  string        `json:"content_type"`
	ShowHomepage int           `json:"show_homepage"`
	DDURL        string        `json:"dd_url"`
	Items        []ChannelItem `json:"items"`
	Length       int           `json:"length"`
}

// ChannelItem 主题内条目（课程/单讲/视频/直播等）。
type ChannelItem struct {
	ProductType        int               `json:"product_type"`
	ProductID          int               `json:"product_id"`
	EnID               string            `json:"en_id"`
	ClassID            int               `json:"class_id"`
	ClassEnID          string            `json:"class_en_id"`
	Title              string            `json:"title"`
	Cover              string            `json:"cover"`
	Logo               string            `json:"logo"`
	Summary            string            `json:"summary"`
	DifficultyLevel    int               `json:"difficulty_level"`
	DDURL              string            `json:"ddurl"`
	Status             string            `json:"status"`
	HasVideo           bool              `json:"has_video"`
	HasLive            bool              `json:"has_live"`
	Duration           int               `json:"duration"`
	Progress           float64           `json:"progress"`
	PublishTime        int64             `json:"publish_time"`
	LearnCount         int               `json:"learn_count"`
	IsRead             bool              `json:"is_read"`
	LiveStatus         int               `json:"live_status"`
	LivePlaybackStatus int               `json:"live_playback_status"`
	LiveStatusTips     string            `json:"live_status_tips"`
	Source             ChannelItemSource `json:"source"`
}

// ChannelItemSource 条目来源信息。
type ChannelItemSource struct {
	SourceName string `json:"source_name"`
	SourceType int    `json:"source_type"`
	SourceID   int    `json:"source_id"`
}

// ChannelVipInfo 学习圈 VIP/权限信息。
type ChannelVipInfo struct {
	UID               int    `json:"uid"`
	Nickname          string `json:"nickname"`
	Slogan            string `json:"slogan"`
	Avatar            string `json:"avatar"`
	AvatarS           string `json:"avatar_s"`
	VStateValue       int    `json:"v_state_value"`
	IsVIP             bool   `json:"is_vip"`
	BeginTime         int64  `json:"begin_time"`
	EndTime           int64  `json:"end_time"`
	ExpireTime        int64  `json:"expire_time"`
	CurrentTime       int64  `json:"current_time"`
	SurplusDays       int    `json:"surplus_days"`
	SubscribedDays    int    `json:"subscribed_days"`
	IsEverSubscribed  bool   `json:"is_ever_subscribed"`
	IsExpire          bool   `json:"is_expire"`
	CurrentWorkCardID int    `json:"current_work_card_id"`
	ErrTips           string `json:"err_tips"`
	EquityIntro       string `json:"equity_intro"`
}

// cleanChannelAssetURL 清理上游字段中可能夹带的反引号与首尾空白。
func cleanChannelAssetURL(raw string) string {
	cleaned := strings.ReplaceAll(raw, "`", "")
	return strings.TrimSpace(cleaned)
}

func sanitizeChannelInfo(info *ChannelInfo) {
	if info == nil {
		return
	}
	info.Logo = cleanChannelAssetURL(info.Logo)
	info.Badge = cleanChannelAssetURL(info.Badge)
	info.Host.Avatar = cleanChannelAssetURL(info.Host.Avatar)
	for i := range info.Hosts {
		info.Hosts[i].Avatar = cleanChannelAssetURL(info.Hosts[i].Avatar)
	}
	for i := range info.Guests {
		info.Guests[i].Avatar = cleanChannelAssetURL(info.Guests[i].Avatar)
	}
	info.GuestsURL = cleanChannelAssetURL(info.GuestsURL)
	info.EquityURL = cleanChannelAssetURL(info.EquityURL)
	info.PurchaseURL = cleanChannelAssetURL(info.PurchaseURL)
}

func sanitizeChannelTopic(topic *ChannelTopicCategory) {
	if topic == nil {
		return
	}
	topic.Icon = cleanChannelAssetURL(topic.Icon)
	topic.NightIcon = cleanChannelAssetURL(topic.NightIcon)
	for i := range topic.Items {
		topic.Items[i].Cover = cleanChannelAssetURL(topic.Items[i].Cover)
		topic.Items[i].Logo = cleanChannelAssetURL(topic.Items[i].Logo)
	}
}

func sanitizeChannelVipInfo(vip *ChannelVipInfo) {
	if vip == nil {
		return
	}
	vip.Avatar = cleanChannelAssetURL(vip.Avatar)
	vip.AvatarS = cleanChannelAssetURL(vip.AvatarS)
}

// ChannelInfo 只读获取学习圈频道基础信息。
func (c *Client) ChannelInfo(channelID int) (*ChannelInfo, error) {
	if channelID <= 0 {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "无效的频道 ID"}
	}
	var info ChannelInfo
	if err := c.postJSON("/sphere/v1/app/channel/info", map[string]int{"channel_id": channelID}, &info); err != nil {
		return nil, err
	}
	sanitizeChannelInfo(&info)
	return &info, nil
}

// ChannelHomepage 只读获取学习圈频道首页分类（兼容裸数组与 {"list":[...]} 两种响应格式）。
func (c *Client) ChannelHomepage(channelID int) ([]ChannelHomepageCategory, error) {
	if channelID <= 0 {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "无效的频道 ID"}
	}
	var raw json.RawMessage
	if err := c.postJSON("/pc/sphere/v1/app/topic/homepage/v2", map[string]int{"channel_id": channelID}, &raw); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return []ChannelHomepageCategory{}, nil
	}
	var cats []ChannelHomepageCategory
	switch {
	case strings.HasPrefix(trimmed, "["):
		if err := json.Unmarshal(raw, &cats); err != nil {
			return nil, &APIError{Kind: ErrKindBusiness, Msg: "响应内容结构解析失败", Err: err}
		}
	case strings.HasPrefix(trimmed, "{"):
		var wrap struct {
			List []ChannelHomepageCategory `json:"list"`
		}
		if err := json.Unmarshal(raw, &wrap); err != nil {
			return nil, &APIError{Kind: ErrKindBusiness, Msg: "响应内容结构解析失败", Err: err}
		}
		cats = wrap.List
	default:
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "响应内容结构解析失败"}
	}
	if cats == nil {
		cats = []ChannelHomepageCategory{}
	}
	for i := range cats {
		cats[i].CategoryIcon = cleanChannelAssetURL(cats[i].CategoryIcon)
		cats[i].CategoryDarkIcon = cleanChannelAssetURL(cats[i].CategoryDarkIcon)
		for j := range cats[i].List {
			sanitizeChannelTopic(&cats[i].List[j])
		}
	}
	return cats, nil
}

// ChannelTopicDetail 只读获取学习圈二级主题详情（解包 {"topic": {...}}）。
func (c *Client) ChannelTopicDetail(topicID int) (*ChannelTopicCategory, error) {
	if topicID <= 0 {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "无效的主题 ID"}
	}
	body := map[string]any{
		"filter":       "all",
		"product_id":   topicID,
		"product_type": 4006,
	}
	var env channelTopicDetailEnvelope
	if err := c.postJSON("/pc/sphere/v1/app/topic/detail", body, &env); err != nil {
		return nil, err
	}
	if env.Topic == nil {
		return nil, nil
	}
	sanitizeChannelTopic(env.Topic)
	return env.Topic, nil
}

// ChannelVipInfo 只读获取学习圈 VIP/权限信息（调用方应优雅处理非零业务码等失败场景）。
func (c *Client) ChannelVipInfo(channelID int) (*ChannelVipInfo, error) {
	if channelID <= 0 {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "无效的频道 ID"}
	}
	c.ensureCSRF()
	var vip ChannelVipInfo
	resp, err := c.http.R().
		SetQueryParam("channel_id", strconv.Itoa(channelID)).
		SetHeader("Content-Type", "application/json").
		SetBody(map[string]int{"channel_id": channelID}).
		Post("/sphere/v1/app/vip/info")
	if err := decodeEnvelopeResponse(resp, err, &vip); err != nil {
		return nil, err
	}
	sanitizeChannelVipInfo(&vip)
	return &vip, nil
}

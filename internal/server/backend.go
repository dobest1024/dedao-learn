// Package server 实现细品得到的本地 Loopback HTTP + SSE 服务（CONTRACT §4）。
package server

import (
	"errors"
	"fmt"

	"dedao-learn/internal/db"
)

// UpstreamError 抽象得到上游错误（与 internal/dedao.APIError 对齐）。
type UpstreamError struct {
	Kind string // "unauthorized"|"rate_limited"|"captcha"|"forbidden"|"not_found"|"bad_request"|"business"|"network"
	Code int
	Msg  string
}

func (e *UpstreamError) Error() string {
	if e == nil {
		return ""
	}
	if e.Msg != "" {
		return e.Msg
	}
	return fmt.Sprintf("upstream %s (%d)", e.Kind, e.Code)
}

// UserInfo 登录用户信息（CONTRACT §4）。
type UserInfo struct {
	UIDHazy         string `json:"uidHazy"`
	Nickname        string `json:"nickname"`
	Avatar          string `json:"avatar"`
	TodayStudyTime  int    `json:"todayStudyTime"`
	StudySerialDays int    `json:"studySerialDays"`
}

// AccountInfo 已保存账号摘要（不含任何 Cookie 凭据）。
type AccountInfo struct {
	UIDHazy string `json:"uidHazy"`
	Name    string `json:"name"`
	Avatar  string `json:"avatar"`
	Active  bool   `json:"active"`
}

// QRFlow 一次扫码登录会话的抽象。
type QRFlow interface {
	Image() string
	ExpiresAt() int64
	// Check 返回 status: 0=waiting, 1=success, 2=expired；status==1 时返回扫码换取到的 Cookie，由服务端在账号写锁下完成登录落盘。
	Check() (status int, cookie string, err error)
}

// CategoryCount 书房分类计数。
type CategoryCount struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Count    int    `json:"count"`
}

// Lecturer 讲师信息。
type Lecturer struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	Avatar string `json:"avatar"`
}

// ChapterMeta 章节元信息。
type ChapterMeta struct {
	ID    string
	Title string
}

// CourseBundle 远端拉取的课程/听书目录完整包。
type CourseBundle struct {
	Product  db.Product
	Intro    string
	Lecturer Lecturer
	Chapters []ChapterMeta
	Articles []db.ArticleRow
}

// AudioMeta 远端单讲音频信息。
type AudioMeta struct {
	URL      string `json:"url"`
	Duration int    `json:"duration"`
	Title    string `json:"title"`
}

// VideoMeta 远端单讲视频信息。
type VideoMeta struct {
	URL      string `json:"url"`
	Caption  string `json:"caption,omitempty"`
	Cover    string `json:"cover"`
	Duration int    `json:"duration,omitempty"`
}

// LessonBundle 远端拉取的单讲详情完整包。
type LessonBundle struct {
	Kind              string
	Enid              string
	ProductEnid       string
	ProductTitle      string
	ChapterID         string
	OrderNum          int
	Title             string
	Summary           string
	Author            string
	Cover             string
	PublishTime       int64
	Duration          int
	IsFreeTry         bool
	AudioAliasID      string
	Blocks            []db.Block
	PlainText         string
	Audio             *AudioMeta
	Video             *VideoMeta
	HasFullManuscript bool
	IsSummaryFallback bool
}

// CommentImage 留言配图（url 经 /api/img 代理）。
type CommentImage struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// CommentTopicRef 留言关联话题引用。
type CommentTopicRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Comment 单讲留言（CONTRACT §4「单讲评论区」）。
type Comment struct {
	ID          string           `json:"id"`
	Author      string           `json:"author"`
	Avatar      string           `json:"avatar"`
	AuthorUID   string           `json:"authorUid"`
	AuthorTag   string           `json:"authorTag"`
	IsV         bool             `json:"isV"`
	Follow      int              `json:"follow"`
	Content     string           `json:"content"`
	Images      []CommentImage   `json:"images"`
	Likes       int              `json:"likes"`
	IsLiked     bool             `json:"isLiked"`
	ReplyCount  int              `json:"replyCount"`
	Reply       string           `json:"reply"`
	ReplyAuthor string           `json:"replyAuthor"`
	ReplyTime   int64            `json:"replyTime"`
	CreateTime  int64            `json:"createTime"`
	IsElite     bool             `json:"isElite"`
	IsMine      bool             `json:"isMine"`
	IsPrivate   bool             `json:"isPrivate"`
	Topic       *CommentTopicRef `json:"topic,omitempty"`
}

// CommentQuery 单讲留言列表查询条件。
type CommentQuery struct {
	Kind        string
	Enid        string
	TargetEnid  string // odob 评论上游 detail_enid（topic_encode_id）
	Tab         string // "elite" | "all"
	Sort        string // "like" | "create"
	OnlyReplied bool
	Page        int
	Limit       int
}

// CommentPage 留言分页。
type CommentPage struct {
	List     []Comment `json:"list"`
	Total    int       `json:"total"`
	HasMore  bool      `json:"hasMore"`
	Tab      string    `json:"tab"`
	CanPost  bool      `json:"canPost"`
	PostHint string    `json:"postHint"`
}

// CommentReply 楼中楼回复。
type CommentReply struct {
	ID         string         `json:"id"`
	Author     string         `json:"author"`
	Avatar     string         `json:"avatar"`
	AuthorUID  string         `json:"authorUid"`
	ReplyTo    string         `json:"replyTo,omitempty"`
	Content    string         `json:"content"`
	CreateTime int64          `json:"createTime"`
	ReplyCount int            `json:"replyCount"`
	Replies    []CommentReply `json:"replies"`
}

// CommentReplyPage 楼中楼分页。
type CommentReplyPage struct {
	List    []CommentReply `json:"list"`
	Total   int            `json:"total"`
	HasMore bool           `json:"hasMore"`
	Cursor  string         `json:"cursor"`
}

// ReportReason 举报原因。
type ReportReason struct {
	Type    int    `json:"type"`
	Info    string `json:"info"`
	IsOther bool   `json:"isOther"`
}

// CommentTopic 留言话题。
type CommentTopic struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Intro      string `json:"intro"`
	NotesCount int    `json:"notesCount"`
}

// CreateCommentParams 发表评论参数。
type CreateCommentParams struct {
	Kind       string // 空默认为 "course"
	Enid       string
	TargetEnid string // odob 评论上游 detail_enid（topic_encode_id）
	Content    string
	Public     bool
	TopicID    string
}

// RecentEntry 远端最近学习条目。
type RecentEntry struct {
	Enid          string
	Category      string
	Title         string
	Cover         string
	LastStudiedAt int64
	Progress      int
}

// EbookChapter 电子书目录项（CONTRACT §4）。
type EbookChapter struct {
	ChapterID string `json:"chapterId"`
	Title     string `json:"title"`
	Index     int    `json:"index"`
	Level     int    `json:"level,omitempty"`
}

// EbookInfo 电子书详情与目录（CONTRACT §4）。
type EbookInfo struct {
	Title    string         `json:"title"`
	Author   string         `json:"author"`
	Cover    string         `json:"cover"`
	Chapters []EbookChapter `json:"chapters"`
}

// EbookLayout 电子书排版参数。
type EbookLayout struct {
	Width      int
	Height     int
	FontSize   int
	LineHeight float64
	FontFamily string
}

// EbookPage 单页解密 SVG（CONTRACT §4）。
type EbookPage struct {
	SVG    string  `json:"svg"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// EbookChunk 分批页面结果。
type EbookChunk struct {
	Pages     []EbookPage `json:"pages"`
	IsEnd     bool        `json:"isEnd"`
	NextIndex int         `json:"nextIndex"`
}

// EbookNote 电子书云端书摘笔记（CONTRACT §4）。
type EbookNote struct {
	Text         string `json:"text"`
	Note         string `json:"note"`
	ChapterTitle string `json:"chapterTitle"`
	CreateTime   int64  `json:"createTime"`
}

// EbookReview 电子书公开书评（CONTRACT §4）。
type EbookReview struct {
	ID         string `json:"id"`
	Author     string `json:"author"`
	Avatar     string `json:"avatar"`
	Score      string `json:"score"`
	Title      string `json:"title,omitempty"`
	Content    string `json:"content"`
	Likes      int    `json:"likes"`
	CreateTime int64  `json:"createTime"`
}

// EbookDetail 电子书公开详情、目录与书评（CONTRACT §4）。
type EbookDetail struct {
	Enid         string         `json:"enid"`
	Title        string         `json:"title"`
	Author       string         `json:"author"`
	Cover        string         `json:"cover"`
	Intro        string         `json:"intro"`
	Score        string         `json:"score"`
	DoubanScore  string         `json:"doubanScore,omitempty"`
	Publisher    string         `json:"publisher"`
	PublishTime  string         `json:"publishTime"`
	WordCount    int            `json:"wordCount"`
	PriceDesc    string         `json:"priceDesc"`
	IsVip        bool           `json:"isVip"`
	IsBuy        bool           `json:"isBuy"`
	CanTrialRead bool           `json:"canTrialRead"`
	CanRead      bool           `json:"canRead"`
	Chapters     []EbookChapter `json:"chapters"`
	Comments     []EbookReview  `json:"comments"`
}

// CatalogQuery 官方全部分类目录查询参数。
type CatalogQuery struct {
	ProductType  string
	NavigationID string
	LabelID      string
	ClassfcName  string
	NavType      int
	Sort         string
	Page         int
	PageSize     int
	RequestID    string
}

// CatalogOption 官方分类筛选项（含二级子项）。
type CatalogOption struct {
	Name       string          `json:"name"`
	Value      string          `json:"value"`
	SubOptions []CatalogOption `json:"subOptions,omitempty"`
}

// CatalogFilter 官方分类筛选器响应。
type CatalogFilter struct {
	Total        int             `json:"total"`
	ProductTypes []CatalogOption `json:"productTypes"`
	Navigations  []CatalogOption `json:"navigations"`
	Sorts        []CatalogOption `json:"sorts"`
}

// CatalogItem 官方全库与全站搜索统一卡片条目。
type CatalogItem struct {
	Enid           string `json:"enid"`
	Kind           string `json:"kind"` // "course"|"odob"|"odobGroup"|"ebook"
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

// CatalogPage 官方全库分页结果。
type CatalogPage struct {
	List      []CatalogItem `json:"list"`
	Total     int           `json:"total"`
	HasMore   bool          `json:"hasMore"`
	RequestID string        `json:"requestId"`
}

// CatalogSearchResult 官方全站搜索或热搜词响应。
type CatalogSearchResult struct {
	Hot  []string      `json:"hot"`
	List []CatalogItem `json:"list"`
}

// AIChannelSellingPoint 学习圈卖点统计项。
type AIChannelSellingPoint struct {
	CountDesc string `json:"countDesc"`
	Name      string `json:"name"`
}

// AIChannelInfo 学习圈频道基础信息。
type AIChannelInfo struct {
	ChannelID        int                     `json:"channelId"`
	Title            string                  `json:"title"`
	Description      string                  `json:"description"`
	Logo             string                  `json:"logo"`
	IsVip            bool                    `json:"isVip"`
	TotalSubscribers int                     `json:"totalSubscribers"`
	SellingPoints    []AIChannelSellingPoint `json:"sellingPoints"`
	Tips             []string                `json:"tips"`
}

// AIChannelVip 学习圈 VIP 与有效期信息。
type AIChannelVip struct {
	IsVip            bool   `json:"isVip"`
	SurplusDays      int    `json:"surplusDays"`
	IsEverSubscribed bool   `json:"isEverSubscribed"`
	ExpireTime       int64  `json:"expireTime"`
	Tip              string `json:"tip"`
}

// AIChannelItem 学习圈主题内的单条课程/单讲/视频/直播条目。
type AIChannelItem struct {
	ProductType     int     `json:"productType"`
	ProductID       int     `json:"productId"`
	EnID            string  `json:"enId"`
	ClassID         int     `json:"classId"`
	ClassEnID       string  `json:"classEnId"`
	Title           string  `json:"title"`
	Cover           string  `json:"cover"`
	Summary         string  `json:"summary"`
	DifficultyLevel int     `json:"difficultyLevel"`
	HasVideo        bool    `json:"hasVideo"`
	HasLive         bool    `json:"hasLive"`
	Duration        int     `json:"duration"`
	Progress        float64 `json:"progress"`
	PublishTime     int64   `json:"publishTime"`
	LearnCount      int     `json:"learnCount"`
	IsRead          bool    `json:"isRead"`
	SourceName      string  `json:"sourceName"`
}

// AIChannelTopic 学习圈二级主题。
type AIChannelTopic struct {
	ID          int             `json:"id"`
	Title       string          `json:"title"`
	Intro       string          `json:"intro"`
	Description string          `json:"description"`
	Length      int             `json:"length"`
	ContentType string          `json:"contentType"`
	Items       []AIChannelItem `json:"items"`
}

// AIChannelCategory 学习圈一级分类。
type AIChannelCategory struct {
	CategoryID   int              `json:"categoryId"`
	CategoryName string           `json:"categoryName"`
	List         []AIChannelTopic `json:"list"`
}

// AIChannelOverview 学习圈总览响应。
type AIChannelOverview struct {
	Info       AIChannelInfo       `json:"info"`
	Vip        AIChannelVip        `json:"vip"`
	Categories []AIChannelCategory `json:"categories"`
}

// Backend 抽象得到远端能力与账号会话管理（生产由 dedao+config 实现，测试由 FakeBackend 实现）。
type Backend interface {
	LoggedIn() bool
	CurrentUser() (*UserInfo, error)
	Accounts() []AccountInfo
	StartQRLogin() (QRFlow, error)
	LoginWithCookie(rawCookie string) (*UserInfo, error)
	SwitchAccount(uidHazy string) (*UserInfo, error)
	Logout(uidHazy string) error

	Categories() ([]CategoryCount, error)
	Products(category string) ([]db.Product, error)
	Recent() ([]RecentEntry, error)

	CatalogFilter(q CatalogQuery) (*CatalogFilter, error)
	CatalogProducts(q CatalogQuery) (*CatalogPage, error)
	CatalogSearch(q string) (*CatalogSearchResult, error)

	Course(enid string, cached *db.Product) (*CourseBundle, error)
	Lesson(kind, enid string) (*LessonBundle, error)
	LessonAudioURL(kind, enid, audioAliasID string) (string, error)
	ResolveOdobCommentTarget(enid string) (topicEnid string, hasPlayAuth bool, err error)
	Comments(q CommentQuery) (*CommentPage, error)
	MyComments(kind, enid string) ([]Comment, error)
	CreateComment(p CreateCommentParams) (*Comment, error)
	CommentReplies(noteID, cursor string, count int) (*CommentReplyPage, error)
	LikeComment(noteID string, like bool) error
	DeleteComment(noteID, enid string) error
	ReportReasons() ([]ReportReason, error)
	ReportComment(noteID, authorUID, info string) error
	FollowUser(uid string, follow bool) error
	CommentTopics(q string) ([]CommentTopic, error)

	EbookDetail(enid string) (*EbookDetail, error)
	EbookInfo(enid string) (*EbookInfo, error)
	EbookPages(enid, chapterID string, index int, layout EbookLayout) (*EbookChunk, error)
	EbookNotes(enid string) ([]EbookNote, error)

	AIChannelOverview(channelID int) (*AIChannelOverview, error)
	AIChannelTopicDetail(topicID int) (*AIChannelTopic, error)
}

// ErrNotLoggedIn 未登录哨兵错误。
var ErrNotLoggedIn = &UpstreamError{Kind: "unauthorized", Code: 401, Msg: "请先登录得到账号"}

func asUpstreamError(err error) (*UpstreamError, bool) {
	var ue *UpstreamError
	if errors.As(err, &ue) && ue != nil {
		return ue, true
	}
	return nil, false
}

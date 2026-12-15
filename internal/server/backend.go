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

// LocalSessionInfo 本机可导入会话摘要（不含任何 Cookie 凭据）。
type LocalSessionInfo struct {
	UIDHazy string `json:"uidHazy"`
	Name    string `json:"name"`
	Avatar  string `json:"avatar"`
	Source  string `json:"source"`
}

// QRFlow 一次扫码登录会话的抽象。
type QRFlow interface {
	Image() string
	ExpiresAt() int64
	// Check 返回 status: 0=waiting, 1=success, 2=expired；status==1 时自动完成落盘并返回 UserInfo。
	Check() (status int, user *UserInfo, err error)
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
	Kind         string
	Enid         string
	ProductEnid  string
	ProductTitle string
	ChapterID    string
	OrderNum     int
	Title        string
	Summary      string
	Author       string
	PublishTime  int64
	Duration     int
	AudioAliasID string
	Blocks       []db.Block
	PlainText    string
	Audio        *AudioMeta
	Video        *VideoMeta
}

// Comment 单讲热门留言（CONTRACT §4）。
type Comment struct {
	ID          string `json:"id"`
	Author      string `json:"author"`
	Avatar      string `json:"avatar"`
	Content     string `json:"content"`
	Likes       int    `json:"likes"`
	Reply       string `json:"reply"`
	ReplyAuthor string `json:"replyAuthor"`
	CreateTime  int64  `json:"createTime"`
}

// CommentPage 留言分页。
type CommentPage struct {
	List    []Comment `json:"list"`
	HasMore bool      `json:"hasMore"`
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

// Backend 抽象得到远端能力与账号会话管理（生产由 dedao+config 实现，测试由 FakeBackend 实现）。
type Backend interface {
	LoggedIn() bool
	CurrentUser() (*UserInfo, error)
	Accounts() []AccountInfo
	StartQRLogin() (QRFlow, error)
	LoginWithCookie(rawCookie string) (*UserInfo, error)
	LocalSessions() []LocalSessionInfo
	ImportLocalSession(uidHazy string) (*UserInfo, error)
	SwitchAccount(uidHazy string) (*UserInfo, error)
	Logout(uidHazy string) error

	Categories() ([]CategoryCount, error)
	Products(category string) ([]db.Product, error)
	Recent() ([]RecentEntry, error)

	Course(enid string, cached *db.Product) (*CourseBundle, error)
	Lesson(kind, enid string) (*LessonBundle, error)
	LessonAudioURL(kind, enid, audioAliasID string) (string, error)
	Comments(kind, enid string, page, limit int) (*CommentPage, error)

	EbookInfo(enid string) (*EbookInfo, error)
	EbookPages(enid, chapterID string, index int, layout EbookLayout) (*EbookChunk, error)
	EbookNotes(enid string) ([]EbookNote, error)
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

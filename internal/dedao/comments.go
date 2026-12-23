package dedao

import (
	"encoding/json"
	"strconv"
	"strings"
)

// 单讲评论区（与得到网页版对齐，见 CONTRACT §4「单讲评论区」）。
// 只读：列表 / 我的留言 / 楼中楼 / 举报原因 / 话题。
// 写（用户已授权，且仅限评论区）：发表 / 删除 / 点赞 / 关注 / 举报。

const (
	commentSourceTypeCourse = 65
	commentSourceTypeOdob   = 13
	commentNoteType         = 2
	// CommentStatePublic 公开留言（网页「公开」）。
	CommentStatePublic = 5
	// CommentStatePrivate 私密留言（网页「私密」）。
	CommentStatePrivate = 3
	// commentStateElite 上游精选留言 state。
	commentStateElite = 6
)

func resolveCommentSourceType(st int) int {
	if st <= 0 {
		return commentSourceTypeCourse
	}
	return st
}

// CommentImage 留言配图。
type CommentImage struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Comment 表示课程单讲留言。
type Comment struct {
	ID          string         `json:"id"`
	Author      string         `json:"author"`
	Avatar      string         `json:"avatar"`
	AuthorUID   string         `json:"authorUid"`
	AuthorTag   string         `json:"authorTag"`
	IsV         bool           `json:"isV"`
	Follow      int            `json:"follow"`
	Content     string         `json:"content"`
	Images      []CommentImage `json:"images"`
	Likes       int            `json:"likes"`
	IsLiked     bool           `json:"isLiked"`
	ReplyCount  int            `json:"replyCount"`
	Reply       string         `json:"reply"`
	ReplyAuthor string         `json:"replyAuthor"`
	ReplyTime   int64          `json:"replyTime"`
	CreateTime  int64          `json:"createTime"`
	State       int            `json:"state"`
	IsElite     bool           `json:"isElite"`
	IsMine      bool           `json:"isMine"`
	IsPrivate   bool           `json:"isPrivate"`
	TopicID     string         `json:"topicId"`
	TopicName   string         `json:"topicName"`
}

// CommentPage 表示单讲留言分页结果。
type CommentPage struct {
	List    []Comment `json:"list"`
	Total   int       `json:"total"`
	HasMore bool      `json:"hasMore"`
}

// CommentListQuery 单讲留言列表查询参数。
type CommentListQuery struct {
	Enid        string
	SourceType  int    // <=0 默认 65（课程）；听书传 13
	Elite       bool   // true=精选（is_new:false），false=全部（is_new:true）
	SortBy      string // like（综合排序）| create（最新发布）
	OnlyReplied bool   // 只看作者回复
	Page        int
	Limit       int
}

type rawCommentListResp struct {
	List   []rawComment `json:"list"`
	Total  int          `json:"total"`
	IsMore int          `json:"is_more"`
}

type rawCommentUser struct {
	Name    string `json:"name"`
	Avatar  string `json:"avatar"`
	UIDHazy string `json:"uid_hazy"`
	Vinfo   string `json:"Vinfo"`
	IsV     int    `json:"isV"`
	Follow  int    `json:"follow"`
	Role    string `json:"role"`
}

type rawComment struct {
	NoteID           int64           `json:"note_id"`
	NoteIDHazy       string          `json:"note_id_hazy"`
	NoteIDStr        string          `json:"note_id_str"`
	CommentIDStr     string          `json:"comment_id_str"`
	Note             string          `json:"note"`
	Content          string          `json:"content"`
	CommentReply     string          `json:"comment_reply"`
	CommentReplyTime int64           `json:"comment_reply_time"`
	CreateTime       int64           `json:"create_time"`
	State            int             `json:"state"`
	IsFromMe         int             `json:"is_from_me"`
	IsLike           bool            `json:"is_like"`
	UIDHazy          string          `json:"uid_hazy"`
	NotesOwner       rawCommentUser  `json:"notes_owner"`
	CommentReplyUser *rawCommentUser `json:"comment_reply_user"`
	NotesCount       struct {
		LikeCount    int `json:"like_count"`
		CommentCount int `json:"comment_count"`
	} `json:"notes_count"`
	Extra struct {
		Images json.RawMessage `json:"images"`
	} `json:"extra"`
	NotesTopicInfo *struct {
		IsTopicNotesElected bool   `json:"is_topic_notes_elected"`
		NotesTopicIDHazy    string `json:"notes_topic_id_hazy"`
		NotesTopicName      string `json:"notes_topic_name"`
	} `json:"notes_topic_info"`
}

func normCommentTime(ts int64) int64 {
	if ts > 1_000_000_000_000 {
		return ts / 1000
	}
	return ts
}

// parseCommentImages 解析 extra.images：上游为 JSON 字符串数组（每项是 {"url","width","height",...} 的字符串），也兼容对象数组与纯 URL 字符串。
func parseCommentImages(raw json.RawMessage) []CommentImage {
	out := []CommentImage{}
	if len(raw) == 0 {
		return out
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return out
	}
	type imgObj struct {
		URL    string  `json:"url"`
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	}
	for _, it := range items {
		var obj imgObj
		var s string
		if json.Unmarshal(it, &s) == nil {
			s = strings.TrimSpace(s)
			if strings.HasPrefix(s, "{") {
				_ = json.Unmarshal([]byte(s), &obj)
			} else {
				obj.URL = s
			}
		} else {
			_ = json.Unmarshal(it, &obj)
		}
		u := strings.TrimSpace(obj.URL)
		if u == "" || !(strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) {
			continue
		}
		out = append(out, CommentImage{URL: u, Width: int(obj.Width), Height: int(obj.Height)})
	}
	return out
}

func (rc rawComment) toComment() Comment {
	id := firstNonEmpty(rc.NoteIDHazy, rc.NoteIDStr, rc.CommentIDStr)
	if (id == "" || id == "0") && rc.NoteID != 0 {
		id = strconv.FormatInt(rc.NoteID, 10)
	}
	replyAuthor := ""
	if rc.CommentReplyUser != nil {
		replyAuthor = strings.TrimSpace(rc.CommentReplyUser.Name)
		if replyAuthor == "" {
			replyAuthor = strings.TrimSpace(rc.CommentReplyUser.Role)
		}
	}
	reply := strings.TrimSpace(rc.CommentReply)
	if reply != "" && replyAuthor == "" {
		replyAuthor = "作者"
	}
	var replyTime int64
	if reply != "" {
		replyTime = normCommentTime(rc.CommentReplyTime)
	}
	c := Comment{
		ID:          id,
		Author:      rc.NotesOwner.Name,
		Avatar:      rc.NotesOwner.Avatar,
		AuthorUID:   firstNonEmpty(rc.NotesOwner.UIDHazy, rc.UIDHazy),
		AuthorTag:   strings.TrimSpace(rc.NotesOwner.Vinfo),
		IsV:         rc.NotesOwner.IsV > 0,
		Follow:      rc.NotesOwner.Follow,
		Content:     firstNonEmpty(rc.Note, rc.Content),
		Images:      parseCommentImages(rc.Extra.Images),
		Likes:       rc.NotesCount.LikeCount,
		IsLiked:     rc.IsLike,
		ReplyCount:  rc.NotesCount.CommentCount,
		Reply:       reply,
		ReplyAuthor: replyAuthor,
		ReplyTime:   replyTime,
		CreateTime:  normCommentTime(rc.CreateTime),
		State:       rc.State,
		IsElite:     rc.State == commentStateElite,
		IsMine:      rc.IsFromMe != 0,
		IsPrivate:   rc.State == CommentStatePrivate,
	}
	if rc.NotesTopicInfo != nil {
		c.TopicID = rc.NotesTopicInfo.NotesTopicIDHazy
		c.TopicName = rc.NotesTopicInfo.NotesTopicName
		if rc.NotesTopicInfo.IsTopicNotesElected {
			c.IsElite = true
		}
	}
	return c
}

// ArticleComments 兼容旧调用：精选 + 综合排序。
func (c *Client) ArticleComments(enid string, page, limit int) (*CommentPage, error) {
	return c.ArticleCommentList(CommentListQuery{Enid: enid, Elite: true, SortBy: "like", Page: page, Limit: limit})
}

// ArticleCommentList 获取单讲留言列表（POST /pc/ledgers/notes/article_comment_list）。
// 网页版：「全部」is_new=true、「精选」is_new=false；筛选 sort_by=like（综合排序）/create（最新发布）、only_replied（只看作者回复）。
func (c *Client) ArticleCommentList(q CommentListQuery) (*CommentPage, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.Limit <= 0 {
		q.Limit = 20
	}
	sortBy := q.SortBy
	if sortBy != "create" {
		sortBy = "like"
	}
	var raw rawCommentListResp
	err := c.postJSON("/pc/ledgers/notes/article_comment_list", map[string]any{
		"detail_enid":  q.Enid,
		"is_new":       !q.Elite,
		"note_type":    commentNoteType,
		"only_replied": q.OnlyReplied,
		"page":         q.Page,
		"page_count":   q.Limit,
		"sort_by":      sortBy,
		"source_type":  resolveCommentSourceType(q.SourceType),
	}, &raw)
	if err != nil {
		return nil, err
	}
	list := make([]Comment, 0, len(raw.List))
	for _, rc := range raw.List {
		list = append(list, rc.toComment())
	}
	return &CommentPage{List: list, Total: raw.Total, HasMore: raw.IsMore != 0}, nil
}

// MyArticleComments 我在本讲的留言（POST /pc/ledgers/notes/article_user_comment_list）。
func (c *Client) MyArticleComments(enid string) ([]Comment, error) {
	return c.MyArticleCommentsWithSource(enid, commentSourceTypeCourse)
}

// MyArticleCommentsWithSource 指定 source_type 查询我在本讲或本本听书的留言（<=0 默认 65）。
func (c *Client) MyArticleCommentsWithSource(enid string, sourceType int) ([]Comment, error) {
	var raw struct {
		List []rawComment `json:"list"`
	}
	err := c.postJSON("/pc/ledgers/notes/article_user_comment_list", map[string]any{
		"detail_enid": enid,
		"note_type":   commentNoteType,
		"source_type": resolveCommentSourceType(sourceType),
	}, &raw)
	if err != nil {
		return nil, err
	}
	out := make([]Comment, 0, len(raw.List))
	for _, rc := range raw.List {
		cm := rc.toComment()
		cm.IsMine = true
		out = append(out, cm)
	}
	return out, nil
}

// CommentReply 楼中楼回复。
type CommentReply struct {
	ID         string         `json:"id"`
	Author     string         `json:"author"`
	Avatar     string         `json:"avatar"`
	AuthorUID  string         `json:"authorUid"`
	ReplyTo    string         `json:"replyTo"`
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

type rawReplyItem struct {
	Content    string          `json:"content"`
	CreateTime int64           `json:"create_time"`
	ID         int64           `json:"id"`
	IDHazy     string          `json:"id_hazy"`
	IDStr      string          `json:"id_str"`
	User       *rawCommentUser `json:"user"`
	OriginUser *rawCommentUser `json:"origin_user"`
}

func (r rawReplyItem) toReply() CommentReply {
	id := firstNonEmpty(r.IDHazy, r.IDStr)
	if id == "" && r.ID != 0 {
		id = strconv.FormatInt(r.ID, 10)
	}
	out := CommentReply{ID: id, Content: r.Content, CreateTime: normCommentTime(r.CreateTime), Replies: []CommentReply{}}
	if r.User != nil {
		out.Author, out.Avatar, out.AuthorUID = r.User.Name, r.User.Avatar, r.User.UIDHazy
	}
	if r.OriginUser != nil && r.OriginUser.Name != "" && (r.User == nil || r.OriginUser.UIDHazy != r.User.UIDHazy) {
		out.ReplyTo = r.OriginUser.Name
	}
	return out
}

// CommentReplies 楼中楼（POST /pc/ledgers/comment/list_v2）。
func (c *Client) CommentReplies(noteIDHazy, cursor string, count int) (*CommentReplyPage, error) {
	if count <= 0 || count > 50 {
		count = 20
	}
	var raw struct {
		CommentReplyList []struct {
			Comment    rawReplyItem   `json:"comment"`
			ReplyList  []rawReplyItem `json:"reply_list"`
			TotalReply int            `json:"total_reply"`
		} `json:"comment_reply_list"`
		IsMore           any    `json:"is_more"`
		MaxIDAndTimestmp string `json:"max_id_and_timestamp"`
		Total            int    `json:"total"`
	}
	err := c.postJSON("/pc/ledgers/comment/list_v2", map[string]any{
		"note_id_hazy":         noteIDHazy,
		"count":                count,
		"max_id_and_timestamp": cursor,
	}, &raw)
	if err != nil {
		return nil, err
	}
	out := &CommentReplyPage{List: make([]CommentReply, 0, len(raw.CommentReplyList)), Total: raw.Total, Cursor: raw.MaxIDAndTimestmp}
	for _, it := range raw.CommentReplyList {
		r := it.Comment.toReply()
		r.ReplyCount = it.TotalReply
		for _, sub := range it.ReplyList {
			r.Replies = append(r.Replies, sub.toReply())
		}
		out.List = append(out.List, r)
	}
	out.HasMore = truthy(raw.IsMore)
	return out, nil
}

func truthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		return t == "1" || strings.EqualFold(t, "true")
	}
	return false
}

// ReportReason 举报原因。
type ReportReason struct {
	Type    int    `json:"type"`
	Info    string `json:"info"`
	IsOther bool   `json:"isOther"`
}

// ReportReasons 举报原因列表（POST /pc/ledgers/report/get）。
func (c *Client) ReportReasons() ([]ReportReason, error) {
	var raw struct {
		Reason []struct {
			Type    int    `json:"type"`
			Info    string `json:"info"`
			IsOther any    `json:"isOther"`
		} `json:"reason"`
	}
	if err := c.postJSON("/pc/ledgers/report/get", map[string]any{}, &raw); err != nil {
		return nil, err
	}
	out := make([]ReportReason, 0, len(raw.Reason))
	for _, r := range raw.Reason {
		out = append(out, ReportReason{Type: r.Type, Info: r.Info, IsOther: truthy(r.IsOther)})
	}
	return out, nil
}

// CommentTopic 话题。
type CommentTopic struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Intro      string `json:"intro"`
	NotesCount int    `json:"notesCount"`
}

type rawTopic struct {
	TopicIDHazy string `json:"topic_id_hazy"`
	Name        string `json:"name"`
	Intro       string `json:"intro"`
	NotesCount  int    `json:"notes_count"`
}

// RecentTopics 最近使用与推荐话题（POST /api/pc/ledgers/topic/select）。
func (c *Client) RecentTopics() ([]CommentTopic, error) {
	var raw struct {
		Topics           []rawTopic `json:"topics"`
		UserRecentTopics []rawTopic `json:"user_recent_topics"`
	}
	if err := c.postJSON("/api/pc/ledgers/topic/select", map[string]any{}, &raw); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []CommentTopic{}
	for _, group := range [][]rawTopic{raw.UserRecentTopics, raw.Topics} {
		for _, t := range group {
			if t.TopicIDHazy == "" || seen[t.TopicIDHazy] {
				continue
			}
			seen[t.TopicIDHazy] = true
			out = append(out, CommentTopic{ID: t.TopicIDHazy, Name: strings.TrimPrefix(t.Name, "#"), Intro: t.Intro, NotesCount: t.NotesCount})
		}
	}
	return out, nil
}

// SearchTopics 话题搜索（POST /api/search/v2/pc/searchtopic）。
func (c *Client) SearchTopics(q string) ([]CommentTopic, error) {
	var raw struct {
		List []struct {
			ID    any    `json:"id"`
			Title string `json:"title"`
			Extra *struct {
				Enid       string `json:"enid"`
				NotesCount int    `json:"notes_count"`
			} `json:"extra"`
			Content string `json:"content"`
		} `json:"list"`
	}
	if err := c.postJSON("/api/search/v2/pc/searchtopic", map[string]any{
		"content": q, "hl_num": 0, "page": 1, "request_id": "", "size": 20,
	}, &raw); err != nil {
		return nil, err
	}
	out := []CommentTopic{}
	for _, it := range raw.List {
		id := ""
		n := 0
		if it.Extra != nil {
			id, n = it.Extra.Enid, it.Extra.NotesCount
		}
		if id == "" {
			continue
		}
		name := stripHighlightTags(it.Title)
		out = append(out, CommentTopic{ID: id, Name: strings.TrimPrefix(name, "#"), Intro: stripHighlightTags(it.Content), NotesCount: n})
	}
	return out, nil
}

func stripHighlightTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// ---- 写接口（仅评论区，用户已授权；须由界面确认后触发） ----

func (c *Client) csrfForWrite() string {
	return firstNonEmpty(c.cookies.CsrfToken, c.cookies.Token)
}

// postWrite 发送评论区写请求：显式带 Xi-Csrf-Token（会话 csrfToken，缺失回退 token）、Origin 与 Referer。
func (c *Client) postWrite(path, referer string, body any, out any) error {
	if c.cookies.IsEmpty() {
		return &APIError{Kind: ErrKindUnauthorized, Code: 401, Msg: "请先登录得到账号"}
	}
	c.ensureCSRF()
	req := c.http.R().
		SetHeader("Content-Type", "application/json").
		SetHeader("Origin", "https://www.dedao.cn")
	if csrf := c.csrfForWrite(); csrf != "" {
		req.SetHeader("Xi-Csrf-Token", csrf)
	}
	if referer != "" {
		req.SetHeader("Referer", referer)
	}
	req.SetBody(body)
	resp, err := req.Post(path)
	return decodeEnvelopeResponse(resp, err, out)
}

func commentReferer(sourceType int, enid string) string {
	if enid == "" {
		return "https://www.dedao.cn/"
	}
	if resolveCommentSourceType(sourceType) == commentSourceTypeOdob {
		return "https://www.dedao.cn/audioBook/detail?id=" + enid
	}
	return "https://www.dedao.cn/course/article?id=" + enid
}

func articleReferer(enid string) string {
	return commentReferer(commentSourceTypeCourse, enid)
}

// CreateCommentInput 发表留言参数。
type CreateCommentInput struct {
	DetailEnid string
	SourceType int // <=0 默认 65（课程）；听书传 13
	Content    string
	Private    bool
	TopicID    string
}

// CreateComment 发表单讲留言（POST /api/pc/ledgers/discuss/create）。
func (c *Client) CreateComment(in CreateCommentInput) (*Comment, error) {
	state := CommentStatePublic
	if in.Private {
		state = CommentStatePrivate
	}
	st := resolveCommentSourceType(in.SourceType)
	var raw rawComment
	err := c.postWrite("/api/pc/ledgers/discuss/create", commentReferer(st, in.DetailEnid), map[string]any{
		"detail_enid":         in.DetailEnid,
		"note":                in.Content,
		"note_type":           commentNoteType,
		"notes_topic_id_hazy": in.TopicID,
		"source_type":         st,
		"state":               state,
	}, &raw)
	if err != nil {
		return nil, err
	}
	cm := raw.toComment()
	cm.IsMine = true
	if cm.Content == "" {
		cm.Content = in.Content
	}
	if cm.State == 0 {
		cm.State = state
		cm.IsPrivate = in.Private
	}
	return &cm, nil
}

// DeleteComment 删除自己的留言（POST /api/pc/ledgers/notes/destory）。
func (c *Client) DeleteComment(noteIDHazy, enid string) error {
	return c.DeleteCommentWithSource(noteIDHazy, enid, commentSourceTypeCourse)
}

// DeleteCommentWithSource 指定 source_type 删除自己的留言（<=0 默认 65）。
func (c *Client) DeleteCommentWithSource(noteIDHazy, enid string, sourceType int) error {
	return c.postWrite("/api/pc/ledgers/notes/destory", commentReferer(sourceType, enid), map[string]any{"note_id_hazy": noteIDHazy}, nil)
}

// LikeComment 点赞 / 取消点赞（POST /pc/ledgers/notes/note_like_unlike）。
func (c *Client) LikeComment(noteIDHazy string, like bool) error {
	v := 0
	if like {
		v = 1
	}
	return c.postWrite("/pc/ledgers/notes/note_like_unlike", "", map[string]any{"is_like": v, "note_id_hazy": noteIDHazy}, nil)
}

// FollowUser 关注 / 取消关注（POST /pc/ledgers/friendship/create | destroy）。
func (c *Client) FollowUser(uidHazy string, follow bool) error {
	path := "/pc/ledgers/friendship/destroy"
	if follow {
		path = "/pc/ledgers/friendship/create"
	}
	return c.postWrite(path, "", map[string]any{"target_id_hazy": uidHazy}, nil)
}

// ReportComment 举报留言（POST /pc/ledgers/report/create，source_type 63=留言）。
func (c *Client) ReportComment(noteIDHazy, authorUID, info string) error {
	return c.postWrite("/pc/ledgers/report/create", "", map[string]any{
		"info":           info,
		"source_id_hazy": noteIDHazy,
		"source_type":    63,
		"target_id_hazy": authorUID,
	}, nil)
}

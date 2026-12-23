package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	commentPostCooldown   = 10 * time.Second
	commentActionCooldown = 1 * time.Second
	commentMaxRunes       = 5000
)

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func normalizeComment(c *Comment) {
	if c == nil {
		return
	}
	c.Avatar = proxyImgURL(c.Avatar)
	if c.Images == nil {
		c.Images = []CommentImage{}
	} else {
		for i := range c.Images {
			c.Images[i].URL = proxyImgURL(c.Images[i].URL)
		}
	}
}

func normalizeReply(r *CommentReply) {
	if r == nil {
		return
	}
	r.Avatar = proxyImgURL(r.Avatar)
	if r.Replies == nil {
		r.Replies = []CommentReply{}
	} else {
		for i := range r.Replies {
			normalizeReply(&r.Replies[i])
		}
	}
}

func commentCachePrefix(kind, enid string) string {
	return fmt.Sprintf("v2:%s:%s:", kind, enid)
}

func commentCacheKey(kind, enid, tab, sortBy string, onlyReplied bool, page int, uid string) string {
	return fmt.Sprintf("v2:%s:%s:%s:%s:r%d:p%d:uid:%s", kind, enid, tab, sortBy, boolToInt(onlyReplied), page, uid)
}

func (s *Server) localOdobTargetAndAuth(enid string) (topicEnid string, localAuth bool) {
	if art, err := s.db.GetOdobArticle(enid); err == nil {
		prodEnid := strings.TrimSpace(art.ProductEnid)
		if prodEnid != "" {
			if prod, pErr := s.db.GetProduct(prodEnid); pErr == nil && prod.Category == "odob" && prod.Kind != "odobGroup" && prod.AliasID == art.Enid {
				topicEnid = prodEnid
				if prod.InLibrary {
					localAuth = true
				}
			}
		}
		if strings.TrimSpace(art.DetailJSON) != "" {
			var det cachedLessonDetail
			if json.Unmarshal([]byte(art.DetailJSON), &det) == nil && det.HasFullManuscript && !det.IsSummaryFallback {
				localAuth = true
			}
		}
	}
	if topicEnid == "" {
		if prod, err := s.db.GetProductByEnidOrAlias(enid); err == nil && prod.Category == "odob" && prod.Kind != "odobGroup" && prod.Enid != "" {
			topicEnid = prod.Enid
			if prod.InLibrary {
				localAuth = true
			}
		}
	}
	return topicEnid, localAuth
}

func (s *Server) resolveOdobTargetAndAuth(enid string) (topicEnid string, canComment bool) {
	topicEnid, localAuth := s.localOdobTargetAndAuth(enid)
	if topicEnid != "" && localAuth {
		return topicEnid, true
	}
	if s.backend != nil && s.backend.LoggedIn() {
		if resolved, hasPlayAuth, err := s.backend.ResolveOdobCommentTarget(enid); err == nil {
			if strings.TrimSpace(resolved) != "" {
				topicEnid = strings.TrimSpace(resolved)
			}
			if localAuth || hasPlayAuth {
				return topicEnid, true
			}
		}
	}
	return topicEnid, localAuth
}

func (s *Server) commentAuthAndTarget(kind, enid string) (targetEnid string, canPost bool, postHint string) {
	if s.backend == nil || !s.backend.LoggedIn() {
		if kind == "odob" {
			targetEnid, _ = s.localOdobTargetAndAuth(enid)
		}
		return targetEnid, false, "登录后可发表评论"
	}
	switch kind {
	case "course":
		art, err := s.db.GetArticle(kind, enid)
		if err != nil {
			return "", false, "仅已购课程可发表评论"
		}
		prodEnid := strings.TrimSpace(art.ProductEnid)
		if prodEnid == "" && strings.TrimSpace(art.DetailJSON) != "" {
			var det cachedLessonDetail
			if json.Unmarshal([]byte(art.DetailJSON), &det) == nil {
				prodEnid = strings.TrimSpace(det.ProductEnid)
			}
		}
		if prodEnid != "" {
			if prod, pErr := s.db.GetProduct(prodEnid); pErr == nil && prod.InLibrary {
				return "", true, ""
			}
		}
		return "", false, "仅已购课程可发表评论"
	case "odob":
		topicEnid, ok := s.resolveOdobTargetAndAuth(enid)
		if ok {
			return topicEnid, true, ""
		}
		return topicEnid, false, "仅已购或听书会员可发表评论"
	default:
		return "", false, "仅已购课程可发表评论"
	}
}

func (s *Server) canPostComment(kind, enid string) (bool, string) {
	_, canPost, postHint := s.commentAuthAndTarget(kind, enid)
	return canPost, postHint
}

// reserveCommentLimit 尝试占用一个写操作限流槽，返回 (是否放行, 占位时间戳)。
func (s *Server) reserveCommentLimit(key string, cooldown time.Duration) (bool, time.Time) {
	now := time.Now()
	s.commentLimitMu.Lock()
	defer s.commentLimitMu.Unlock()
	if s.commentLimits == nil {
		s.commentLimits = map[string]time.Time{}
	}
	if last, ok := s.commentLimits[key]; ok && now.Sub(last) < cooldown {
		return false, time.Time{}
	}
	s.commentLimits[key] = now
	return true, now
}

func (s *Server) releaseCommentLimit(key string, stamp time.Time) {
	if stamp.IsZero() {
		return
	}
	s.commentLimitMu.Lock()
	defer s.commentLimitMu.Unlock()
	if cur, ok := s.commentLimits[key]; ok && cur.Equal(stamp) {
		delete(s.commentLimits, key)
	}
}

func (s *Server) limitActorKey() string {
	if uid := s.activeUID(); uid != "" {
		return uid
	}
	return "default"
}

func (s *Server) handleComments(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	enid := strings.TrimSpace(r.PathValue("enid"))
	if !validLessonKind(kind) || enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的单讲参数")
		return
	}
	tab := strings.TrimSpace(r.URL.Query().Get("tab"))
	if tab != "all" {
		tab = "elite"
	}
	sortBy := strings.TrimSpace(r.URL.Query().Get("sort"))
	if sortBy != "create" {
		sortBy = "like"
	}
	orRaw := strings.TrimSpace(r.URL.Query().Get("onlyReplied"))
	onlyReplied := orRaw == "1" || strings.EqualFold(orRaw, "true")

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page <= 0 {
		page = 1
	}
	refresh := isRefreshQuery(r)
	cacheKey := commentCacheKey(kind, enid, tab, sortBy, onlyReplied, page, s.activeUID())
	targetEnid, canPost, postHint := s.commentAuthAndTarget(kind, enid)

	if !refresh {
		if payload, authState, _, ok, err := s.db.GetEntityCache("lesson_comments", cacheKey); err == nil && ok && payload != "" && authState == s.authStateInt() {
			var cached CommentPage
			if json.Unmarshal([]byte(payload), &cached) == nil {
				if cached.List == nil {
					cached.List = []Comment{}
				}
				for i := range cached.List {
					normalizeComment(&cached.List[i])
				}
				cached.Tab = tab
				cached.CanPost = canPost
				cached.PostHint = postHint
				writeOK(w, &cached)
				return
			}
		}
	}

	if s.backend == nil {
		writeOK(w, CommentPage{List: []Comment{}, HasMore: false, Tab: tab, CanPost: canPost, PostHint: postHint})
		return
	}
	s.coursePrefetch.beginForeground()
	cp, err := s.backend.Comments(CommentQuery{
		Kind:        kind,
		Enid:        enid,
		TargetEnid:  targetEnid,
		Tab:         tab,
		Sort:        sortBy,
		OnlyReplied: onlyReplied,
		Page:        page,
		Limit:       20,
	})
	s.coursePrefetch.endForeground()
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if cp.List == nil {
		cp.List = []Comment{}
	}
	for i := range cp.List {
		normalizeComment(&cp.List[i])
	}
	cp.Tab = tab
	if raw, mErr := json.Marshal(cp); mErr == nil {
		_ = s.db.PutEntityCache("lesson_comments", cacheKey, string(raw), s.authStateInt())
	}
	cp.CanPost = canPost
	cp.PostHint = postHint
	writeOK(w, cp)
}

func (s *Server) handleMyComments(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	enid := strings.TrimSpace(r.PathValue("enid"))
	if !validLessonKind(kind) || enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的单讲参数")
		return
	}
	if s.backend == nil || !s.backend.LoggedIn() {
		writeOK(w, map[string]any{"list": []Comment{}})
		return
	}
	list, err := s.backend.MyComments(kind, enid)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if list == nil {
		list = []Comment{}
	}
	for i := range list {
		normalizeComment(&list[i])
	}
	writeOK(w, map[string]any{"list": list})
}

func (s *Server) handleCreateComment(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	enid := strings.TrimSpace(r.PathValue("enid"))
	if !validLessonKind(kind) || enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的单讲参数")
		return
	}
	if s.backend == nil || !s.backend.LoggedIn() {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "请先登录得到账号")
		return
	}
	targetEnid, ok, hint := s.commentAuthAndTarget(kind, enid)
	if !ok {
		writeErr(w, http.StatusForbidden, "forbidden", nz(hint, "仅已购课程可发表评论"))
		return
	}
	var req struct {
		Content string `json:"content"`
		Public  *bool  `json:"public"`
		TopicID string `json:"topicId"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "请求体格式错误")
		return
	}
	content := strings.TrimSpace(req.Content)
	n := utf8.RuneCountInString(content)
	if n == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "留言内容不能为空")
		return
	}
	if n > commentMaxRunes {
		writeErr(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("留言内容不能超过 %d 字", commentMaxRunes))
		return
	}
	pub := true
	if req.Public != nil {
		pub = *req.Public
	}

	limitKey := "post:" + s.limitActorKey()
	ok, stamp := s.reserveCommentLimit(limitKey, commentPostCooldown)
	if !ok {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "发表过于频繁，请 10 秒后再试")
		return
	}

	cm, err := s.backend.CreateComment(CreateCommentParams{
		Kind:       kind,
		Enid:       enid,
		TargetEnid: targetEnid,
		Content:    content,
		Public:     pub,
		TopicID:    strings.TrimSpace(req.TopicID),
	})
	if err != nil {
		s.releaseCommentLimit(limitKey, stamp)
		s.writeBackendErr(w, err)
		return
	}
	_ = s.db.DeleteEntityCacheByPrefix("lesson_comments", commentCachePrefix(kind, enid))
	if targetEnid != "" && targetEnid != enid {
		_ = s.db.DeleteEntityCacheByPrefix("lesson_comments", commentCachePrefix(kind, targetEnid))
	}
	normalizeComment(cm)
	writeOK(w, cm)
}

func (s *Server) handleCommentReplies(w http.ResponseWriter, r *http.Request) {
	noteID := strings.TrimSpace(r.PathValue("noteId"))
	if noteID == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少留言 ID")
		return
	}
	if s.backend == nil {
		writeOK(w, CommentReplyPage{List: []CommentReply{}})
		return
	}
	cursor := strings.TrimSpace(r.URL.Query().Get("cursor"))
	count, _ := strconv.Atoi(r.URL.Query().Get("count"))
	if count <= 0 || count > 50 {
		count = 20
	}
	rp, err := s.backend.CommentReplies(noteID, cursor, count)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if rp.List == nil {
		rp.List = []CommentReply{}
	}
	for i := range rp.List {
		normalizeReply(&rp.List[i])
	}
	writeOK(w, rp)
}

func (s *Server) handleLikeComment(w http.ResponseWriter, r *http.Request) {
	noteID := strings.TrimSpace(r.PathValue("noteId"))
	if noteID == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少留言 ID")
		return
	}
	if s.backend == nil || !s.backend.LoggedIn() {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "请先登录得到账号")
		return
	}
	var req struct {
		Like bool `json:"like"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "请求体格式错误")
		return
	}
	limitKey := "like:" + s.limitActorKey() + ":" + noteID
	ok, stamp := s.reserveCommentLimit(limitKey, commentActionCooldown)
	if !ok {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "操作过于频繁，请稍后再试")
		return
	}
	if err := s.backend.LikeComment(noteID, req.Like); err != nil {
		s.releaseCommentLimit(limitKey, stamp)
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, map[string]any{"liked": req.Like})
}

func (s *Server) handleDeleteComment(w http.ResponseWriter, r *http.Request) {
	noteID := strings.TrimSpace(r.PathValue("noteId"))
	if noteID == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少留言 ID")
		return
	}
	if s.backend == nil || !s.backend.LoggedIn() {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "请先登录得到账号")
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	enid := strings.TrimSpace(r.URL.Query().Get("enid"))
	if err := s.backend.DeleteComment(noteID, enid); err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if enid != "" {
		if !validLessonKind(kind) {
			kind = "course"
		}
		_ = s.db.DeleteEntityCacheByPrefix("lesson_comments", commentCachePrefix(kind, enid))
		if kind == "odob" {
			if targetEnid, _ := s.localOdobTargetAndAuth(enid); targetEnid != "" && targetEnid != enid {
				_ = s.db.DeleteEntityCacheByPrefix("lesson_comments", commentCachePrefix(kind, targetEnid))
			}
		}
	}
	writeOK(w, map[string]any{"deleted": true})
}

func (s *Server) handleReportReasons(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil {
		writeOK(w, []ReportReason{})
		return
	}
	list, err := s.backend.ReportReasons()
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if list == nil {
		list = []ReportReason{}
	}
	writeOK(w, list)
}

func (s *Server) handleReportComment(w http.ResponseWriter, r *http.Request) {
	noteID := strings.TrimSpace(r.PathValue("noteId"))
	if noteID == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少留言 ID")
		return
	}
	if s.backend == nil || !s.backend.LoggedIn() {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "请先登录得到账号")
		return
	}
	var req struct {
		Info      string `json:"info"`
		AuthorUID string `json:"authorUid"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "请求体格式错误")
		return
	}
	info := strings.TrimSpace(req.Info)
	if info == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "请选择或填写举报原因")
		return
	}
	if err := s.backend.ReportComment(noteID, strings.TrimSpace(req.AuthorUID), info); err != nil {
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, map[string]any{})
}

func (s *Server) handleFollowUser(w http.ResponseWriter, r *http.Request) {
	uid := strings.TrimSpace(r.PathValue("uid"))
	if uid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少用户 ID")
		return
	}
	if s.backend == nil || !s.backend.LoggedIn() {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "请先登录得到账号")
		return
	}
	var req struct {
		Follow bool `json:"follow"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "请求体格式错误")
		return
	}
	limitKey := "follow:" + s.limitActorKey() + ":" + uid
	ok, stamp := s.reserveCommentLimit(limitKey, commentActionCooldown)
	if !ok {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "操作过于频繁，请稍后再试")
		return
	}
	if err := s.backend.FollowUser(uid, req.Follow); err != nil {
		s.releaseCommentLimit(limitKey, stamp)
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, map[string]any{"follow": req.Follow})
}

func (s *Server) handleCommentTopics(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil {
		writeOK(w, []CommentTopic{})
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	list, err := s.backend.CommentTopics(q)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if list == nil {
		list = []CommentTopic{}
	}
	writeOK(w, list)
}

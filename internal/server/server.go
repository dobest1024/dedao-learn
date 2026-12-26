package server

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/cache"
	"dedao-learn/internal/db"
	"dedao-learn/internal/dedao"
	"dedao-learn/internal/mcp"
	"dedao-learn/internal/sysutil"
)

const (
	appVersion = "1.0.0"

	// 连载/未完结课程目录自动刷新周期
	courseOngoingCatalogTTL = 2 * time.Hour
	// 已完结课程目录自动刷新周期（偶有加餐/答疑更新）
	courseFinishedCatalogTTL = 7 * 24 * time.Hour
	// 书房已知发布讲数大于本地已缓存讲数时的最小刷新冷却（避免发刊词等计数差异死循环）
	courseMismatchCooldown = 5 * time.Minute
	// 书房已购列表过期自动刷新周期
	libraryAutoRefreshTTL = 6 * time.Hour
	// 最近学习列表过期自动刷新周期
	recentAutoRefreshTTL = 2 * time.Hour
	// 官方全库商品列表缓存周期（过期后刷新，离线/上游失败时回退旧缓存）
	catalogProductsCacheTTL = 6 * time.Hour
)

// Config 服务启动配置。
type Config struct {
	Version   string
	DataDir   string
	Dev       bool
	StaticFS  fs.FS
	DB        *db.DB
	Backend   Backend
	AIHTTP    *http.Client
	RevealCmd func(path string) error
	ClipCmd   func(pngPath string) error

	// AllowLoopbackUpstreamForTest 仅在单测使用 httptest.Server 模拟上游媒体/图床时开启。
	AllowLoopbackUpstreamForTest bool

	// MCPAddr 可选覆盖内嵌只读 MCP Server 监听地址（默认 127.0.0.1:41937，单测可用 127.0.0.1:0）。
	MCPAddr string
	// DisableMCP 设为 true 时不自动启动 MCP 监听（单测隔离用）。
	DisableMCP bool
}

// Server 封装全部 HTTP/SSE 路由与本地状态。
type Server struct {
	cfg            Config
	db             *db.DB
	ownDB          bool
	backend        Backend
	imgCache       *cache.ImageCache
	downloader     *cache.Downloader
	prefetch       *ebookPrefetchManager
	coursePrefetch *coursePrefetchManager
	batchPrefetch  *batchPrefetchManager

	updateMu        sync.Mutex
	updateCache     *UpdateCheckResult
	updateCheckedAt time.Time
	learnBG        *learnBackground
	aiSvc          *ai.Service
	videoMgr       *ai.VideoManager
	mcpSrv         *mcp.Server
	proxyClient    *http.Client
	handler        http.Handler

	accountMu  sync.RWMutex
	libraryUID string
	qrMu       sync.Mutex
	qrSessions map[string]qrEntry

	statsHealMu    sync.Mutex
	statsHealTried map[string]time.Time

	lessonUpgradeMu    sync.Mutex
	lessonUpgradeTried map[string]time.Time

	commentLimitMu sync.Mutex
	commentLimits  map[string]time.Time

	obsidianMu   sync.Mutex
	aiMediaIdxMu sync.Mutex
}

type qrEntry struct {
	flow      QRFlow
	createdAt time.Time
}

type cachedCourseDetail struct {
	Incomplete bool          `json:"incomplete,omitempty"`
	Intro      string        `json:"intro"`
	Lecturer   Lecturer      `json:"lecturer"`
	Chapters   []ChapterMeta `json:"chapters"`
}

type cachedLessonDetail struct {
	ProductEnid       string     `json:"productEnid"`
	ProductTitle      string     `json:"productTitle"`
	Author            string     `json:"author"`
	Audio             *AudioMeta `json:"audio,omitempty"`
	Video             *VideoMeta `json:"video,omitempty"`
	HasFullManuscript bool       `json:"hasFullManuscript,omitempty"`
	IsSummaryFallback bool       `json:"isSummaryFallback,omitempty"`
	CachedAuthed      bool       `json:"cachedAuthed,omitempty"`
}

// New 创建并初始化 Server。
func New(cfg Config) (*Server, error) {
	if strings.TrimSpace(cfg.DataDir) == "" {
		return nil, errors.New("DataDir is required")
	}
	if cfg.Version == "" {
		cfg.Version = appVersion
	}
	for _, sub := range []string{"", "posters", "exports"} {
		if err := os.MkdirAll(filepath.Join(cfg.DataDir, sub), 0o700); err != nil {
			return nil, err
		}
	}
	var ownDB bool
	d := cfg.DB
	if d == nil {
		var err error
		d, err = db.Open(cfg.DataDir)
		if err != nil {
			return nil, err
		}
		ownDB = true
	}
	_ = d.ResetRunningDownloads()

	ic, err := cache.NewImageCache(cfg.DataDir)
	if err != nil {
		if ownDB {
			_ = d.Close()
		}
		return nil, err
	}
	checkURL := func(raw string) error {
		_, err := ValidateExternalURL(raw, cfg.AllowLoopbackUpstreamForTest)
		return err
	}
	dl, err := cache.NewDownloader(cfg.DataDir, d, checkURL)
	if err != nil {
		if ownDB {
			_ = d.Close()
		}
		return nil, err
	}

	aiSvc := ai.New(d, cfg.AIHTTP)
	aiSvc.SetDataDir(cfg.DataDir)
	mcpAddr := cfg.MCPAddr
	if mcpAddr == "" {
		mcpAddr = mcp.DefaultAddr
	}
	mcpSrv, err := mcp.New(cfg.DataDir, d, mcpAddr)
	if err != nil {
		if ownDB {
			_ = d.Close()
		}
		return nil, err
	}
	s := &Server{
		cfg:                cfg,
		db:                 d,
		ownDB:              ownDB,
		backend:            cfg.Backend,
		imgCache:           ic,
		downloader:         dl,
		prefetch:           newEbookPrefetchManager(),
		coursePrefetch:     newCoursePrefetchManager(),
		batchPrefetch:      newBatchPrefetchManager(),
		learnBG:            newLearnBackground(),
		aiSvc:              aiSvc,
		videoMgr:           ai.NewVideoManager(cfg.DataDir, aiSvc),
		mcpSrv:             mcpSrv,
		proxyClient:        newSafeProxyClient(cfg.AllowLoopbackUpstreamForTest),
		qrSessions:         map[string]qrEntry{},
		statsHealTried:     map[string]time.Time{},
		lessonUpgradeTried: map[string]time.Time{},
		commentLimits:      map[string]time.Time{},
	}
	mcpSrv.AccountGuard = func(fn func() error) error {
		return s.withAccountReadLock(fn)
	}
	ai.RegisterMemoryScopeProvider(cfg.DataDir, d.LearningScope)
	if s.backend != nil {
		s.libraryUID = s.activeUID()
		if err := d.ActivateLibrary(s.libraryUID); err != nil {
			s.Close()
			return nil, err
		}
	}
	// 先完成账号投影，再让 MCP 读取学习库。
	if !cfg.DisableMCP {
		_ = mcpSrv.Start()
	}
	s.handler = s.withSecurity(s.buildMux())
	s.startLearnBackground()
	return s, nil
}

// Close 释放后台电子书预取、课程文稿预取、离线下载队列与数据库连接。
func (s *Server) Close() error {
	ai.UnregisterMemoryScopeProvider(s.cfg.DataDir)
	if s.mcpSrv != nil {
		_ = s.mcpSrv.Close()
	}
	if s.videoMgr != nil {
		s.videoMgr.Close()
	}
	if s.prefetch != nil {
		s.prefetch.Close()
	}
	if s.coursePrefetch != nil {
		s.coursePrefetch.Close()
	}
	if s.batchPrefetch != nil {
		s.batchPrefetch.Close()
	}
	s.stopLearnBackground()
	if s.downloader != nil {
		s.downloader.Close()
	}
	if s.ownDB && s.db != nil {
		return s.db.Close()
	}
	return nil
}

// Downloader 暴露离线下载器（便于测试配置）。
func (s *Server) Downloader() *cache.Downloader { return s.downloader }

// DB 暴露底层数据库实例。
func (s *Server) DB() *db.DB { return s.db }

// AIService 暴露 AI 路由与本机 Agent 服务（便于测试注入）。
func (s *Server) AIService() *ai.Service { return s.aiSvc }

// ServeHTTP 实现 http.Handler。
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

// 切换账号时串行更新已购投影。评论写操作同时核对用户点击确认时的账号。
func (s *Server) accountHandler(next http.HandlerFunc, changesAccount bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if changesAccount {
			s.accountMu.Lock()
			defer s.accountMu.Unlock()
		} else {
			s.accountMu.RLock()
			if s.libraryUID != s.activeUID() {
				s.accountMu.RUnlock()
				s.accountMu.Lock()
				defer s.accountMu.Unlock()
				if !s.updateLibraryAccount(w) {
					return
				}
			} else {
				defer s.accountMu.RUnlock()
			}
			if r.URL.Query().Has("expectedUid") && r.URL.Query().Get("expectedUid") != s.activeUID() {
				writeErr(w, http.StatusConflict, "account_changed", "账号已切换，请重新确认")
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) stopAllPrefetches() {
	s.stopBatchPrefetch()
	s.stopCoursePrefetch("*")
	s.stopEbookPrefetch("*")
}

func (s *Server) updateLibraryAccount(w http.ResponseWriter) bool {
	uid := s.activeUID()
	if s.libraryUID == uid {
		return true
	}
	s.stopAllPrefetches()
	if err := s.db.ActivateLibrary(uid); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "恢复当前账号书房失败")
		return false
	}
	s.libraryUID = uid
	return true
}

func (s *Server) buildMux() http.Handler {
	mux := http.NewServeMux()

	// 应用与认证
	mux.HandleFunc("GET /api/app/info", s.handleAppInfo)
	mux.HandleFunc("GET /api/update/check", s.handleCheckUpdate)
	mux.HandleFunc("GET /api/auth/me", s.accountHandler(s.handleAuthMe, false))
	mux.HandleFunc("GET /api/auth/accounts", s.accountHandler(s.handleAuthAccounts, false))
	mux.HandleFunc("POST /api/auth/qrcode", s.handleCreateQR)
	mux.HandleFunc("GET /api/auth/qrcode/{id}", s.handlePollQR)
	mux.HandleFunc("POST /api/auth/cookie", s.accountHandler(s.handleLoginCookie, true))
	mux.HandleFunc("POST /api/auth/switch", s.accountHandler(s.handleSwitchAccount, true))
	mux.HandleFunc("POST /api/auth/logout", s.accountHandler(s.handleLogout, true))
	mux.HandleFunc("GET /api/account/legacy-data", s.accountHandler(s.handleGetLegacyData, false))
	mux.HandleFunc("POST /api/account/claim-legacy", s.accountHandler(s.handleClaimLegacyData, true))

	// 书房
	mux.HandleFunc("GET /api/library/counts", s.accountHandler(s.handleLibraryCounts, false))
	mux.HandleFunc("GET /api/library", s.accountHandler(s.handleLibrary, false))
	mux.HandleFunc("PATCH /api/products/{enid}", s.accountHandler(s.handlePatchProduct, false))
	mux.HandleFunc("GET /api/recent", s.accountHandler(s.handleRecent, false))

	// 官方全库与全站搜索（免登录可用）
	mux.HandleFunc("GET /api/catalog/filter", s.handleCatalogFilter)
	mux.HandleFunc("GET /api/catalog/products", s.accountHandler(s.handleCatalogProducts, false))
	mux.HandleFunc("GET /api/catalog/search", s.accountHandler(s.handleCatalogSearch, false))

	// 课程与单讲
	mux.HandleFunc("GET /api/course/{enid}", s.accountHandler(s.handleCourse, false))
	mux.HandleFunc("POST /api/course/{enid}/prefetch", s.accountHandler(s.handleStartCoursePrefetch, false))
	mux.HandleFunc("GET /api/course/{enid}/prefetch", s.handleGetCoursePrefetch)
	mux.HandleFunc("DELETE /api/course/{enid}/prefetch", s.handleStopCoursePrefetch)
	mux.HandleFunc("GET /api/lesson/{kind}/{enid}", s.accountHandler(s.handleLesson, false))
	mux.HandleFunc("GET /api/lesson/{kind}/{enid}/comments", s.accountHandler(s.handleComments, false))
	mux.HandleFunc("GET /api/lesson/{kind}/{enid}/comments/mine", s.accountHandler(s.handleMyComments, false))
	mux.HandleFunc("POST /api/lesson/{kind}/{enid}/comments", s.accountHandler(s.handleCreateComment, false))
	mux.HandleFunc("GET /api/comments/report-reasons", s.handleReportReasons)
	mux.HandleFunc("GET /api/comments/topics", s.handleCommentTopics)
	mux.HandleFunc("GET /api/comments/{noteId}/replies", s.handleCommentReplies)
	mux.HandleFunc("POST /api/comments/{noteId}/like", s.accountHandler(s.handleLikeComment, false))
	mux.HandleFunc("DELETE /api/comments/{noteId}", s.accountHandler(s.handleDeleteComment, false))
	mux.HandleFunc("POST /api/comments/{noteId}/report", s.accountHandler(s.handleReportComment, false))
	mux.HandleFunc("POST /api/users/{uid}/follow", s.accountHandler(s.handleFollowUser, false))
	mux.HandleFunc("POST /api/lesson/{kind}/{enid}/progress", s.accountHandler(s.handleSaveProgress, false))

	// 媒体与图片代理
	mux.HandleFunc("GET /api/img", s.handleImageProxy)
	mux.HandleFunc("GET /api/media", s.handleMediaProxy)
	mux.HandleFunc("GET /api/media/lesson/{kind}/{enid}", s.handleLessonMedia)
	mux.HandleFunc("POST /api/media/lesson/{kind}/{enid}/download", s.handleDownloadLesson)
	mux.HandleFunc("GET /api/media/downloads", s.handleListDownloads)

	// 划线与导出
	mux.HandleFunc("GET /api/highlights", s.accountHandler(s.handleListHighlights, false))
	mux.HandleFunc("POST /api/highlights", s.accountHandler(s.handleCreateHighlight, false))
	mux.HandleFunc("PATCH /api/highlights/{id}", s.accountHandler(s.handleUpdateHighlight, false))
	mux.HandleFunc("DELETE /api/highlights/{id}", s.accountHandler(s.handleDeleteHighlight, false))
	mux.HandleFunc("GET /api/export/markdown", s.accountHandler(s.handleExportMarkdown, false))

	// 知识内化
	mux.HandleFunc("GET /api/walk", s.accountHandler(s.handleWalk, false))
	mux.HandleFunc("GET /api/search", s.accountHandler(s.handleSearch, false))
	mux.HandleFunc("POST /api/study/pulse", s.accountHandler(s.handleStudyPulse, false))
	mux.HandleFunc("GET /api/stats", s.accountHandler(s.handleStats, false))

	// 设置与 AI
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.registerAIRoutes(mux)
	s.registerAIMediaRoutes(mux)
	s.registerBrainRoutes(mux)
	s.registerIntegrationRoutes(mux)
	s.registerFocusRoutes(mux)
	s.registerBatchPrefetchRoutes(mux)
	s.registerAIThreadRoutes(mux)
	s.registerEmbeddingRoutes(mux)
	s.registerTopicRoutes(mux)
	s.registerModelRoutes(mux)
	s.registerActivityRoutes(mux)
	s.registerDiagnosticsRoutes(mux)
	s.registerSyncRoutes(mux)
	s.registerAIChannelRoutes(mux)
	s.registerPDFExportRoutes(mux)
	mux.HandleFunc("POST /api/ai/merge-notes", s.handleMergeNotes)

	// 海报与文件定位
	mux.HandleFunc("POST /api/posters", s.handleSavePoster)
	mux.HandleFunc("POST /api/posters/clipboard", s.handlePosterClipboard)
	mux.HandleFunc("POST /api/reveal", s.handleReveal)

	// 电子书
	mux.HandleFunc("GET /api/ebook/{enid}/detail", s.accountHandler(s.handleEbookDetail, false))
	mux.HandleFunc("GET /api/ebook/{enid}/info", s.handleEbookInfo)
	mux.HandleFunc("GET /api/ebook/{enid}/pages", s.handleEbookPages)
	mux.HandleFunc("GET /api/ebook/{enid}/notes", s.accountHandler(s.handleEbookNotes, false))
	mux.HandleFunc("POST /api/ebook/{enid}/prefetch", s.accountHandler(s.handleStartEbookPrefetch, false))
	mux.HandleFunc("GET /api/ebook/{enid}/prefetch", s.handleGetEbookPrefetch)
	mux.HandleFunc("DELETE /api/ebook/{enid}/prefetch", s.handleStopEbookPrefetch)

	// 未知 /api 路由统一返回 JSON 404，其余交给静态前端
	mux.HandleFunc("/", s.handleStaticOrNotFound)
	return mux
}

// ───────────────────────── JSON 响应工具 ─────────────────────────

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeOK(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"data": data,
	})
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{
		"ok": false,
		"error": map[string]string{
			"code":    code,
			"message": msg,
		},
	})
}

func (s *Server) writeBackendErr(w http.ResponseWriter, err error) {
	if err == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "未知错误")
		return
	}
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "目标记录不存在")
		return
	}
	if errors.Is(err, db.ErrInvalidInput) {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if ue, ok := asUpstreamError(err); ok {
		switch ue.Kind {
		case "unauthorized":
			writeErr(w, http.StatusUnauthorized, "unauthorized", nz(ue.Msg, "登录态已失效，请重新登录"))
		case "rate_limited":
			writeErr(w, http.StatusTooManyRequests, "rate_limited", nz(ue.Msg, "请求过于频繁，请稍后再试"))
		case "forbidden":
			if strings.Contains(ue.Msg, "频率") || strings.Contains(ue.Msg, "风控") {
				writeErr(w, http.StatusTooManyRequests, "rate_limited", ue.Msg)
			} else {
				writeErr(w, http.StatusForbidden, "forbidden", nz(ue.Msg, "该内容需登录已购或开通会员后学习"))
			}
		case "captcha":
			writeErr(w, http.StatusTooManyRequests, "captcha", nz(ue.Msg, "触发安全验证，请先在得到网页端完成滑块验证"))
		case "not_found":
			writeErr(w, http.StatusNotFound, "not_found", nz(ue.Msg, "请求的资源不存在"))
		case "bad_request":
			writeErr(w, http.StatusBadRequest, "bad_request", nz(ue.Msg, "请求参数不合法"))
		default:
			writeErr(w, http.StatusBadGateway, "upstream", nz(ue.Msg, "得到上游接口请求失败"))
		}
		return
	}
	writeErr(w, http.StatusInternalServerError, "internal", err.Error())
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 32<<20))
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	return nil
}

func nz(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func validLessonKind(k string) bool {
	return k == "course" || k == "odob"
}

func validHighlightKind(k string) bool {
	return k == "course" || k == "odob" || k == "ebook"
}

func validCourseKind(k string) bool {
	return k == "course" || k == "odob" || k == "odobGroup"
}

func validCategory(c string) bool {
	return c == "bauhinia" || c == "odob" || c == "ebook"
}

func isRefreshQuery(r *http.Request) bool {
	v := strings.TrimSpace(r.URL.Query().Get("refresh"))
	return v == "1" || strings.EqualFold(v, "true")
}

func (s *Server) authStateInt() int {
	if s.backend != nil && s.backend.LoggedIn() {
		return 1
	}
	return 0
}

// activeUID 返回当前已登录激活账号的 uidHazy（纯内存会话读取，0 次网络请求；未登录或缺失 UIDHazy 返回 ""）。
func (s *Server) activeUID() string {
	if s.backend == nil || !s.backend.LoggedIn() {
		return ""
	}
	for _, a := range s.backend.Accounts() {
		if a.Active && strings.TrimSpace(a.UIDHazy) != "" {
			return strings.TrimSpace(a.UIDHazy)
		}
	}
	return ""
}

// ───────────────────────── 应用与认证 ─────────────────────────

func (s *Server) handleAppInfo(w http.ResponseWriter, r *http.Request) {
	loggedIn := s.backend != nil && s.backend.LoggedIn()
	writeOK(w, map[string]any{
		"version":      s.cfg.Version,
		"dataDir":      s.cfg.DataDir,
		"loggedIn":     loggedIn,
		"ffmpeg":       s.downloader.HasFFmpeg(),
		"aiConfigured": s.isAIConfigured(r.Context()),
	})
}

func (s *Server) buildMe() (map[string]any, error) {
	if s.backend == nil || !s.backend.LoggedIn() {
		return map[string]any{"loggedIn": false}, nil
	}
	u, err := s.backend.CurrentUser()
	if err != nil {
		if ue, ok := asUpstreamError(err); ok && ue.Kind == "unauthorized" {
			return map[string]any{"loggedIn": false}, nil
		}
		// 断网离线容错：用本地已保存账号回退展示昵称头像
		for _, a := range s.backend.Accounts() {
			if a.Active {
				return map[string]any{
					"loggedIn": true,
					"user": UserInfo{
						UIDHazy:  a.UIDHazy,
						Nickname: a.Name,
						Avatar:   a.Avatar,
					},
				}, nil
			}
		}
		return nil, err
	}
	return map[string]any{"loggedIn": true, "user": u}, nil
}

func (s *Server) handleAuthMe(w http.ResponseWriter, _ *http.Request) {
	me, err := s.buildMe()
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, me)
}

func (s *Server) handleAuthAccounts(w http.ResponseWriter, _ *http.Request) {
	if s.backend == nil {
		writeOK(w, []AccountInfo{})
		return
	}
	list := s.backend.Accounts()
	if list == nil {
		list = []AccountInfo{}
	}
	writeOK(w, list)
}

func newRandomToken() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (s *Server) handleCreateQR(w http.ResponseWriter, _ *http.Request) {
	if s.backend == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "得到服务未就绪")
		return
	}
	flow, err := s.backend.StartQRLogin()
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	id := newRandomToken()
	now := time.Now()
	s.qrMu.Lock()
	for k, v := range s.qrSessions {
		if now.Sub(v.createdAt) > 15*time.Minute {
			delete(s.qrSessions, k)
		}
	}
	s.qrSessions[id] = qrEntry{flow: flow, createdAt: now}
	s.qrMu.Unlock()

	writeOK(w, map[string]any{
		"sessionId": id,
		"qrImage":   flow.Image(),
		"expiresAt": flow.ExpiresAt(),
	})
}

func (s *Server) handlePollQR(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	s.qrMu.Lock()
	entry, ok := s.qrSessions[id]
	s.qrMu.Unlock()
	if !ok {
		writeOK(w, map[string]any{"status": "expired"})
		return
	}
	st, rawCookie, err := entry.flow.Check()
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	switch st {
	case 1:
		s.qrMu.Lock()
		delete(s.qrSessions, id)
		s.qrMu.Unlock()
		if s.backend == nil {
			writeErr(w, http.StatusInternalServerError, "internal", "得到服务未就绪")
			return
		}
		s.accountMu.Lock()
		defer s.accountMu.Unlock()
		s.stopAllPrefetches()
		user, err := s.backend.LoginWithCookie(rawCookie)
		if !s.updateLibraryAccount(w) {
			return
		}
		if err != nil {
			s.writeBackendErr(w, err)
			return
		}
		resp := map[string]any{"status": "success"}
		if user != nil {
			resp["user"] = user
		}
		writeOK(w, resp)
	case 2:
		s.qrMu.Lock()
		delete(s.qrSessions, id)
		s.qrMu.Unlock()
		writeOK(w, map[string]any{"status": "expired"})
	default:
		writeOK(w, map[string]any{"status": "waiting"})
	}
}

func (s *Server) handleLoginCookie(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "得到服务未就绪")
		return
	}
	var req struct {
		Cookie string `json:"cookie"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Cookie) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "请提供有效的 Cookie 字符串")
		return
	}
	s.stopAllPrefetches()
	u, err := s.backend.LoginWithCookie(req.Cookie)
	if !s.updateLibraryAccount(w) {
		return
	}
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, map[string]any{"loggedIn": true, "user": u})
}

func (s *Server) handleSwitchAccount(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "得到服务未就绪")
		return
	}
	var req struct {
		UIDHazy string `json:"uidHazy"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.UIDHazy) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "请指定要切换的账号 uidHazy")
		return
	}
	s.stopAllPrefetches()
	u, err := s.backend.SwitchAccount(strings.TrimSpace(req.UIDHazy))
	if !s.updateLibraryAccount(w) {
		return
	}
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, map[string]any{"loggedIn": true, "user": u})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil {
		writeOK(w, map[string]any{"loggedIn": false})
		return
	}
	var req struct {
		UIDHazy string `json:"uidHazy"`
	}
	_ = decodeJSON(r, &req)
	s.stopAllPrefetches()
	err := s.backend.Logout(strings.TrimSpace(req.UIDHazy))
	if !s.updateLibraryAccount(w) {
		return
	}
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	me, err := s.buildMe()
	if err != nil {
		writeOK(w, map[string]any{"loggedIn": false})
		return
	}
	writeOK(w, me)
}

// ───────────────────────── 书房 ─────────────────────────

func (s *Server) localLibraryCounts() []CategoryCount {
	defs := []struct{ cat, name string }{
		{"bauhinia", "课程"},
		{"odob", "听书"},
		{"ebook", "电子书"},
	}
	out := make([]CategoryCount, 0, len(defs))
	for _, d := range defs {
		count, _ := s.db.CountLibraryProducts(d.cat)
		out = append(out, CategoryCount{Category: d.cat, Name: d.name, Count: count})
	}
	return out
}

// 只覆盖比分类快照更新的本地列表，避免一个分类的同步延长其他分类的缓存。
func (s *Server) applyLibraryCounts(uid string, cats []CategoryCount, snapshot int64) {
	for i, cat := range cats {
		_, _, updated, ok, _ := s.db.GetEntityCache("library_sync", uid+":"+cat.Category)
		if ok && updated >= snapshot && !isCacheTimestampStale(s.db.Now(), updated, libraryAutoRefreshTTL) {
			if count, err := s.db.CountLibraryProducts(cat.Category); err == nil {
				cats[i].Count = count
			}
		}
	}
}

func (s *Server) handleLibraryCounts(w http.ResponseWriter, r *http.Request) {
	refresh := isRefreshQuery(r)
	uid := s.activeUID()

	if !refresh && uid != "" {
		if payload, _, updated, ok, err := s.db.GetEntityCache("library_counts", uid); err == nil && ok && payload != "" && !isCacheTimestampStale(s.db.Now(), updated, libraryAutoRefreshTTL) {
			var cached []CategoryCount
			if json.Unmarshal([]byte(payload), &cached) == nil && len(cached) > 0 {
				s.applyLibraryCounts(uid, cached, updated)
				writeOK(w, cached)
				return
			}
		}
	}

	if s.backend != nil && s.backend.LoggedIn() {
		if cats, err := s.backend.Categories(); err == nil && len(cats) > 0 {
			if !refresh {
				s.applyLibraryCounts(uid, cats, s.db.Now().Unix())
			}
			if raw, mErr := json.Marshal(cats); mErr == nil {
				_ = s.db.PutEntityCache("library_counts", uid, string(raw), 1)
			}
			writeOK(w, cats)
			return
		}
	}

	// 本地数据库兜底统计
	out := s.localLibraryCounts()

	writeOK(w, out)
}

func (s *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	cat := strings.TrimSpace(r.URL.Query().Get("category"))
	if cat == "" {
		cat = "bauhinia"
	}
	if !validCategory(cat) {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的书房分类")
		return
	}
	refresh := isRefreshQuery(r)

	local, err := s.db.ListProducts(cat)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取本地书房失败")
		return
	}
	if r.URL.Query().Get("localOnly") == "1" {
		writeOK(w, local)
		return
	}

	uid := s.activeUID()
	syncKey := uid + ":" + cat
	hardFetch := len(local) == 0 || refresh
	staleFetch := false
	if !hardFetch && s.backend != nil && s.backend.LoggedIn() {
		_, _, updatedAt, ok, _ := s.db.GetEntityCache("library_sync", syncKey)
		if !ok || isCacheTimestampStale(s.db.Now(), updatedAt, libraryAutoRefreshTTL) {
			staleFetch = true
		}
	}

	if (hardFetch || staleFetch) && s.backend != nil {
		if !s.backend.LoggedIn() {
			if len(local) > 0 && !refresh {
				writeOK(w, local)
				return
			}
			s.writeBackendErr(w, ErrNotLoggedIn)
			return
		}
		remote, err := s.backend.Products(cat)
		if err != nil {
			if len(local) > 0 && !refresh {
				writeOK(w, local)
				return
			}
			s.writeBackendErr(w, err)
			return
		}
		if err := s.db.SyncAccountProducts(uid, cat, remote); err != nil {
			if staleFetch {
				writeOK(w, local)
				return
			}
			writeErr(w, http.StatusInternalServerError, "internal", "保存已购列表失败")
			return
		}
		_ = s.db.PutEntityCache("library_sync", syncKey, "1", 1)
		local, err = s.db.ListProducts(cat)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "internal", "读取已购列表失败")
			return
		}
	}
	writeOK(w, local)
}

func (s *Server) handlePatchProduct(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少产品 enid")
		return
	}
	var req struct {
		CustomGroup *string `json:"customGroup"`
		Pinned      *bool   `json:"pinned"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的请求体")
		return
	}
	p, err := s.db.PatchProduct(enid, req.CustomGroup, req.Pinned)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, p)
}

type recentLessonRef struct {
	Enid  string `json:"enid"`
	Title string `json:"title"`
}

type recentItemDTO struct {
	Enid          string           `json:"enid"`
	Category      string           `json:"category"`
	Kind          string           `json:"kind,omitempty"`
	AliasID       string           `json:"aliasId,omitempty"`
	Title         string           `json:"title"`
	Cover         string           `json:"cover"`
	LastStudiedAt int64            `json:"lastStudiedAt"`
	LastLesson    *recentLessonRef `json:"lastLesson,omitempty"`
	Progress      int              `json:"progress"`
}

func (s *Server) handleRecent(w http.ResponseWriter, r *http.Request) {
	refresh := isRefreshQuery(r)
	uid := s.activeUID()

	var remote []RecentEntry
	if s.backend != nil && s.backend.LoggedIn() {
		hitCache := false
		var cachedRemote []RecentEntry
		hasCached := false
		if !refresh {
			if payload, _, updatedAt, ok, err := s.db.GetEntityCache("recent", uid); err == nil && ok {
				if payload == "" || json.Unmarshal([]byte(payload), &cachedRemote) == nil {
					hasCached = true
					if !isCacheTimestampStale(s.db.Now(), updatedAt, recentAutoRefreshTTL) {
						remote = cachedRemote
						hitCache = true
					}
				}
			}
		}
		if !hitCache {
			if fetched, err := s.backend.Recent(); err == nil {
				if fetched == nil {
					fetched = []RecentEntry{}
				}
				remote = fetched
				if raw, mErr := json.Marshal(remote); mErr == nil {
					_ = s.db.PutEntityCache("recent", uid, string(raw), 1)
				}
				toPersist := make([]db.Product, 0, len(remote))
				for _, re := range remote {
					if re.Enid == "" || !validCategory(re.Category) || strings.TrimSpace(re.Title) == "" {
						continue
					}
					explicitKind := ""
					switch re.Category {
					case "ebook":
						explicitKind = "ebook"
					case "bauhinia":
						explicitKind = "course"
					}
					toPersist = append(toPersist, db.Product{
						Enid:          re.Enid,
						Category:      re.Category,
						Kind:          explicitKind,
						Title:         strings.TrimSpace(re.Title),
						Cover:         strings.TrimSpace(re.Cover),
						Progress:      re.Progress,
						LastStudiedAt: re.LastStudiedAt,
					})
				}
				if len(toPersist) > 0 {
					_ = s.db.BatchUpsertCatalogProducts(toPersist)
				}
			} else if hasCached {
				remote = cachedRemote
			}
		}
	}

	merged := map[string]*recentItemDTO{}
	local, _ := s.db.RecentProducts(30)
	for _, p := range local {
		it := &recentItemDTO{
			Enid:          p.Enid,
			Category:      p.Category,
			Kind:          p.Kind,
			AliasID:       p.AliasID,
			Title:         p.Title,
			Cover:         p.Cover,
			LastStudiedAt: p.LastStudiedAt,
			Progress:      p.Progress,
		}
		if le, lt, ok := s.db.LastLessonForProduct(p.Enid); ok {
			it.LastLesson = &recentLessonRef{Enid: le, Title: lt}
		}
		merged[p.Enid] = it
	}

	for _, re := range remote {
		if re.Enid == "" || !validCategory(re.Category) {
			continue
		}
		if cur, ok := merged[re.Enid]; ok {
			if re.LastStudiedAt > cur.LastStudiedAt {
				cur.LastStudiedAt = re.LastStudiedAt
			}
			if re.Progress > cur.Progress {
				cur.Progress = re.Progress
			}
			if cur.Cover == "" {
				cur.Cover = re.Cover
			}
			if cur.Title == "" {
				cur.Title = re.Title
			}
		} else {
			it := &recentItemDTO{
				Enid:          re.Enid,
				Category:      re.Category,
				Title:         re.Title,
				Cover:         re.Cover,
				LastStudiedAt: re.LastStudiedAt,
				Progress:      re.Progress,
			}
			if p, pErr := s.db.GetProduct(re.Enid); pErr == nil {
				it.Kind = p.Kind
				it.AliasID = p.AliasID
				if it.Cover == "" {
					it.Cover = p.Cover
				}
				if it.Title == "" {
					it.Title = p.Title
				}
			}
			if le, lt, ok := s.db.LastLessonForProduct(re.Enid); ok {
				it.LastLesson = &recentLessonRef{Enid: le, Title: lt}
			}
			merged[re.Enid] = it
		}
	}

	out := make([]recentItemDTO, 0, len(merged))
	for _, v := range merged {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].LastStudiedAt > out[j].LastStudiedAt
	})
	if len(out) > 40 {
		out = out[:40]
	}
	writeOK(w, out)
}

// ───────────────────────── 官方全库与全站搜索 ─────────────────────────

func parseCatalogQuery(r *http.Request) CatalogQuery {
	q := r.URL.Query()
	navType, _ := strconv.Atoi(q.Get("navType"))
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 0 {
		page = 0
	}
	pageSize, _ := strconv.Atoi(q.Get("pageSize"))
	if pageSize <= 0 {
		pageSize = 18
	} else if pageSize > 50 {
		pageSize = 50
	}
	return CatalogQuery{
		ProductType:  strings.TrimSpace(q.Get("productType")),
		NavigationID: strings.TrimSpace(q.Get("navigationId")),
		LabelID:      strings.TrimSpace(q.Get("labelId")),
		ClassfcName:  strings.TrimSpace(q.Get("classfcName")),
		NavType:      navType,
		Sort:         strings.TrimSpace(q.Get("sort")),
		Page:         page,
		PageSize:     pageSize,
		RequestID:    strings.TrimSpace(q.Get("requestId")),
	}
}

func normalizeCatalogFilterCacheKey(q CatalogQuery) string {
	pt := nz(strings.TrimSpace(q.ProductType), "0")
	cls := nz(strings.TrimSpace(q.ClassfcName), "全部分类")
	sortBy := strings.ToUpper(strings.TrimSpace(q.Sort))
	if sortBy != "NEW" && sortBy != "HOT" {
		sortBy = "HOT"
	}
	return fmt.Sprintf("pt=%s&nav=%s&lbl=%s&cls=%s&nt=%d&sort=%s",
		url.QueryEscape(pt),
		url.QueryEscape(strings.TrimSpace(q.NavigationID)),
		url.QueryEscape(strings.TrimSpace(q.LabelID)),
		url.QueryEscape(cls),
		q.NavType,
		sortBy,
	)
}

func normalizeCatalogProductsCacheKey(q CatalogQuery) string {
	return fmt.Sprintf("%s&p=%d&ps=%d&rid=%s",
		normalizeCatalogFilterCacheKey(q),
		q.Page,
		q.PageSize,
		url.QueryEscape(strings.TrimSpace(q.RequestID)),
	)
}

func catalogCategoryForKind(kind string) string {
	switch kind {
	case "ebook":
		return "ebook"
	case "odob", "odobGroup":
		return "odob"
	default:
		return "bauhinia"
	}
}

func (s *Server) persistCatalogItems(items []CatalogItem) {
	if len(items) == 0 {
		return
	}
	prods := make([]db.Product, 0, len(items))
	for _, it := range items {
		enid := strings.TrimSpace(it.Enid)
		title := strings.TrimSpace(it.Title)
		if enid == "" || title == "" {
			continue
		}
		kind := nz(strings.TrimSpace(it.Kind), "course")
		total := it.EpisodeCount
		if kind == "odob" && total <= 0 {
			total = 1
		}
		prods = append(prods, db.Product{
			Enid:         enid,
			Category:     catalogCategoryForKind(kind),
			Kind:         kind,
			AliasID:      strings.TrimSpace(it.AliasID),
			Title:        title,
			Author:       strings.TrimSpace(it.Author),
			Intro:        strings.TrimSpace(it.Intro),
			Cover:        strings.TrimSpace(it.Cover),
			TotalCount:   total,
			PublishCount: total,
		})
	}
	if len(prods) > 0 {
		_ = s.db.BatchUpsertCatalogProducts(prods)
	}
}

func (s *Server) overlayCatalogInShelf(list []CatalogItem) {
	if len(list) == 0 {
		return
	}
	shelf := s.db.LibraryEnidSet()
	for i := range list {
		if list[i].IsBuy || shelf[list[i].Enid] || (list[i].AliasID != "" && shelf[list[i].AliasID]) {
			list[i].InShelf = true
		}
	}
}

func (s *Server) handleCatalogFilter(w http.ResponseWriter, r *http.Request) {
	q := parseCatalogQuery(r)
	cacheKey := normalizeCatalogFilterCacheKey(q)
	refresh := isRefreshQuery(r)

	if !refresh {
		if payload, _, _, ok, err := s.db.GetEntityCache("catalog_filter", cacheKey); err == nil && ok && payload != "" {
			var cached CatalogFilter
			if json.Unmarshal([]byte(payload), &cached) == nil {
				if cached.ProductTypes == nil {
					cached.ProductTypes = []CatalogOption{}
				}
				if cached.Navigations == nil {
					cached.Navigations = []CatalogOption{}
				}
				if cached.Sorts == nil {
					cached.Sorts = []CatalogOption{}
				}
				writeOK(w, &cached)
				return
			}
		}
	}

	if s.backend == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "得到服务未就绪")
		return
	}
	res, err := s.backend.CatalogFilter(q)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if res.ProductTypes == nil {
		res.ProductTypes = []CatalogOption{}
	}
	if res.Navigations == nil {
		res.Navigations = []CatalogOption{}
	}
	if res.Sorts == nil {
		res.Sorts = []CatalogOption{}
	}
	if raw, mErr := json.Marshal(res); mErr == nil {
		_ = s.db.PutEntityCache("catalog_filter", cacheKey, string(raw), s.authStateInt())
	}
	writeOK(w, res)
}

func (s *Server) handleCatalogProducts(w http.ResponseWriter, r *http.Request) {
	q := parseCatalogQuery(r)
	cacheKey := normalizeCatalogProductsCacheKey(q)
	refresh := isRefreshQuery(r)

	var staleCached *CatalogPage
	if !refresh {
		if payload, _, updatedAt, ok, err := s.db.GetEntityCache("catalog_products", cacheKey); err == nil && ok && payload != "" {
			var cached CatalogPage
			if json.Unmarshal([]byte(payload), &cached) == nil {
				if cached.List == nil {
					cached.List = []CatalogItem{}
				}
				if updatedAt > 0 && s.db.Now().Unix()-updatedAt < int64(catalogProductsCacheTTL.Seconds()) {
					s.overlayCatalogInShelf(cached.List)
					writeOK(w, &cached)
					return
				}
				staleCached = &cached
			}
		}
	}

	if s.backend == nil {
		if staleCached != nil {
			s.overlayCatalogInShelf(staleCached.List)
			writeOK(w, staleCached)
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "得到服务未就绪")
		return
	}
	page, err := s.backend.CatalogProducts(q)
	if err != nil {
		if staleCached != nil {
			s.overlayCatalogInShelf(staleCached.List)
			writeOK(w, staleCached)
			return
		}
		s.writeBackendErr(w, err)
		return
	}
	if page.List == nil {
		page.List = []CatalogItem{}
	}
	s.persistCatalogItems(page.List)
	if raw, mErr := json.Marshal(page); mErr == nil {
		_ = s.db.PutEntityCache("catalog_products", cacheKey, string(raw), s.authStateInt())
	}
	s.overlayCatalogInShelf(page.List)
	writeOK(w, page)
}

func (s *Server) handleCatalogSearch(w http.ResponseWriter, r *http.Request) {
	kw := strings.TrimSpace(r.URL.Query().Get("q"))
	cacheKey := "__hot__"
	if kw != "" {
		cacheKey = "q:" + kw
	}
	refresh := isRefreshQuery(r)

	if !refresh {
		if payload, _, _, ok, err := s.db.GetEntityCache("catalog_search", cacheKey); err == nil && ok && payload != "" {
			var cached CatalogSearchResult
			if json.Unmarshal([]byte(payload), &cached) == nil {
				if cached.Hot == nil {
					cached.Hot = []string{}
				}
				if cached.List == nil {
					cached.List = []CatalogItem{}
				}
				s.overlayCatalogInShelf(cached.List)
				writeOK(w, &cached)
				return
			}
		}
	}

	if s.backend == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "得到服务未就绪")
		return
	}
	res, err := s.backend.CatalogSearch(kw)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if res.Hot == nil {
		res.Hot = []string{}
	}
	if res.List == nil {
		res.List = []CatalogItem{}
	}
	s.persistCatalogItems(res.List)
	if raw, mErr := json.Marshal(res); mErr == nil {
		_ = s.db.PutEntityCache("catalog_search", cacheKey, string(raw), s.authStateInt())
	}
	s.overlayCatalogInShelf(res.List)
	writeOK(w, res)
}

// ───────────────────────── 课程与单讲 ─────────────────────────

type chapterDTO struct {
	ID      string      `json:"id"`
	Title   string      `json:"title"`
	Lessons []db.Lesson `json:"lessons"`
}

type courseDetailDTO struct {
	Product              db.Product   `json:"product"`
	Intro                string       `json:"intro"`
	Lecturer             Lecturer     `json:"lecturer"`
	Chapters             []chapterDTO `json:"chapters"`
	CatalogAutoRefreshed bool         `json:"catalogAutoRefreshed,omitempty"`
	NewLessonCount       int          `json:"newLessonCount,omitempty"`
}

func isCacheTimestampStale(now time.Time, updatedAt int64, ttl time.Duration) bool {
	if updatedAt <= 0 {
		return true
	}
	age := now.Sub(time.Unix(updatedAt, 0))
	if age < 0 {
		return false
	}
	return age >= ttl
}

func isCourseCatalogStale(now time.Time, prod *db.Product, articleCount int, syncedAt int64, incomplete bool) bool {
	if prod == nil || syncedAt <= 0 {
		return true
	}
	age := now.Sub(time.Unix(syncedAt, 0))
	if age < 0 {
		return false
	}
	if (incomplete || prod.PublishCount > articleCount) && age >= courseMismatchCooldown {
		return true
	}
	ttl := courseOngoingCatalogTTL
	if prod.IsFinished {
		ttl = courseFinishedCatalogTTL
	}
	return age >= ttl
}

func allTrialLessons(rows []db.ArticleRow) bool {
	for _, a := range rows {
		if !a.IsFreeTry {
			return false
		}
	}
	return true
}

func (s *Server) fetchAndSaveCourse(enid, kindHint string, cachedProd *db.Product) (*db.Product, cachedCourseDetail, []db.ArticleRow, error) {
	if s.backend == nil {
		return nil, cachedCourseDetail{}, nil, ErrNotLoggedIn
	}
	s.coursePrefetch.beginForeground()
	defer s.coursePrefetch.endForeground()

	hintProd := cachedProd
	if hintProd == nil && kindHint != "" {
		hintProd = &db.Product{Enid: enid, Kind: kindHint}
	}
	bundle, err := s.backend.Course(enid, hintProd)
	if err != nil {
		return nil, cachedCourseDetail{}, nil, err
	}
	bundle.Product.Enid = enid
	if err := s.db.UpsertCourseProduct(bundle.Product); err != nil {
		return nil, cachedCourseDetail{}, nil, errors.New("保存课程信息失败")
	}
	inLibrary := cachedProd != nil && cachedProd.InLibrary
	if !inLibrary {
		if existing, err := s.db.GetProduct(enid); err == nil {
			inLibrary = existing.InLibrary
		}
	}
	allTrial := len(bundle.Articles) > 0 && allTrialLessons(bundle.Articles)
	isSingleLesson := len(bundle.Articles) == 1 && bundle.Product.PublishCount <= 1
	incomplete := bundle.Product.PublishCount > len(bundle.Articles) || (inLibrary && allTrial && !isSingleLesson)
	saveArticles := s.db.SyncCourseArticles
	if incomplete || allTrial {
		saveArticles = s.db.MergeCourseArticles
	}
	if err := saveArticles(enid, bundle.Articles); err != nil {
		return nil, cachedCourseDetail{}, nil, errors.New("保存课程章节目录失败")
	}
	meta := cachedCourseDetail{
		Incomplete: incomplete,
		Intro:      bundle.Intro,
		Lecturer:   bundle.Lecturer,
		Chapters:   bundle.Chapters,
	}
	b, err := json.Marshal(meta)
	if err != nil || s.db.SetCourseJSON(enid, string(b)) != nil {
		return nil, cachedCourseDetail{}, nil, errors.New("保存课程目录同步时间失败")
	}
	var outProd *db.Product
	if p, err := s.db.GetProduct(enid); err == nil {
		outProd = &p
	} else {
		cp := bundle.Product
		outProd = &cp
	}
	articles, err := s.db.ListProductArticles(enid)
	return outProd, meta, articles, err
}

func (s *Server) handleCourse(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少课程 enid")
		return
	}
	refresh := isRefreshQuery(r)
	kindHint := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kindHint != "" && !validCourseKind(kindHint) {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的课程类型 kind")
		return
	}

	var cachedProd *db.Product
	if p, err := s.db.GetProduct(enid); err == nil {
		cachedProd = &p
	}

	rawCache, syncedAt, _ := s.db.CourseJSONWithSyncTime(enid)
	articles, _ := s.db.ListProductArticles(enid)
	hardFetch := refresh || cachedProd == nil || rawCache == "" || len(articles) == 0
	if cachedProd != nil && kindHint != "" && cachedProd.Kind != kindHint {
		cachedProd.Kind = kindHint
		hardFetch = true
	}

	var meta cachedCourseDetail
	if !hardFetch {
		if err := json.Unmarshal([]byte(rawCache), &meta); err != nil {
			hardFetch = true
		}
	}

	autoRefreshed := false
	newLessonCount := 0

	if hardFetch {
		var err error
		cachedProd, meta, articles, err = s.fetchAndSaveCourse(enid, kindHint, cachedProd)
		if err != nil {
			s.writeBackendErr(w, err)
			return
		}
	} else if s.backend != nil && (!cachedProd.InLibrary || s.backend.LoggedIn()) && isCourseCatalogStale(s.db.Now(), cachedProd, len(articles), syncedAt, meta.Incomplete) {
		prevCount := len(articles)
		if nextProd, nextMeta, nextArticles, err := s.fetchAndSaveCourse(enid, kindHint, cachedProd); err == nil && nextProd != nil {
			cachedProd = nextProd
			meta = nextMeta
			articles = nextArticles
			autoRefreshed = true
			if diff := len(articles) - prevCount; diff > 0 {
				newLessonCount = diff
			}
		}
	}

	chapters := assembleChapters(meta.Chapters, articles)
	if cachedProd != nil && cachedProd.InLibrary {
		for i := range chapters {
			for j := range chapters[i].Lessons {
				chapters[i].Lessons[j].IsFreeTry = false
			}
		}
	}
	writeOK(w, courseDetailDTO{
		Product:              *cachedProd,
		Intro:                nz(meta.Intro, cachedProd.Intro),
		Lecturer:             meta.Lecturer,
		Chapters:             chapters,
		CatalogAutoRefreshed: autoRefreshed,
		NewLessonCount:       newLessonCount,
	})
}

func assembleChapters(chMetas []ChapterMeta, articles []db.ArticleRow) []chapterDTO {
	if len(chMetas) == 0 {
		lessons := make([]db.Lesson, 0, len(articles))
		for _, a := range articles {
			lessons = append(lessons, a.ToLesson())
		}
		return []chapterDTO{{ID: "", Title: "", Lessons: lessons}}
	}
	idxByID := map[string]int{}
	out := make([]chapterDTO, 0, len(chMetas))
	for i, c := range chMetas {
		idxByID[c.ID] = i
		out = append(out, chapterDTO{ID: c.ID, Title: c.Title, Lessons: []db.Lesson{}})
	}
	var orphans []db.Lesson
	for _, a := range articles {
		if idx, ok := idxByID[a.ChapterID]; ok {
			out[idx].Lessons = append(out[idx].Lessons, a.ToLesson())
		} else {
			orphans = append(orphans, a.ToLesson())
		}
	}
	if len(orphans) > 0 {
		if idx, ok := idxByID[""]; ok {
			out[idx].Lessons = append(out[idx].Lessons, orphans...)
		} else {
			out = append([]chapterDTO{{ID: "", Title: "导读与单讲", Lessons: orphans}}, out...)
		}
	}
	return out
}

type lessonAudioDTO struct {
	Src      string `json:"src"`
	Duration int    `json:"duration"`
	Title    string `json:"title"`
}

type lessonVideoDTO struct {
	Src     string `json:"src"`
	Caption string `json:"caption,omitempty"`
	Cover   string `json:"cover"`
}

type lessonDetailDTO struct {
	Lesson            db.Lesson       `json:"lesson"`
	ProductEnid       string          `json:"productEnid"`
	ProductTitle      string          `json:"productTitle"`
	Author            string          `json:"author"`
	Blocks            []db.Block      `json:"blocks"`
	Audio             *lessonAudioDTO `json:"audio,omitempty"`
	Video             *lessonVideoDTO `json:"video,omitempty"`
	PrevEnid          string          `json:"prevEnid,omitempty"`
	NextEnid          string          `json:"nextEnid,omitempty"`
	HasFullManuscript bool            `json:"hasFullManuscript,omitempty"`
	IsSummaryFallback bool            `json:"isSummaryFallback,omitempty"`
}

func (s *Server) lookupArticle(kind, enid string) (db.ArticleRow, error) {
	if kind == "odob" {
		return s.db.GetOdobArticle(enid)
	}
	return s.db.GetArticle(kind, enid)
}

func (s *Server) lessonUpgradeKey(uid, kind, enid string) string {
	return uid + "|" + kind + "|" + enid
}

func (s *Server) markLessonUpgradeTried(uid, kind, enid string) {
	if enid == "" {
		return
	}
	key := s.lessonUpgradeKey(uid, kind, enid)
	s.lessonUpgradeMu.Lock()
	if len(s.lessonUpgradeTried) > 1024 {
		s.lessonUpgradeTried = map[string]time.Time{}
	}
	s.lessonUpgradeTried[key] = time.Now()
	s.lessonUpgradeMu.Unlock()
}

func (s *Server) shouldTryLessonUpgrade(uid, kind, enid string) bool {
	if enid == "" {
		return false
	}
	key := s.lessonUpgradeKey(uid, kind, enid)
	now := time.Now()
	s.lessonUpgradeMu.Lock()
	defer s.lessonUpgradeMu.Unlock()
	if last, ok := s.lessonUpgradeTried[key]; ok && now.Sub(last) < 10*time.Minute {
		return false
	}
	if len(s.lessonUpgradeTried) > 1024 {
		s.lessonUpgradeTried = map[string]time.Time{}
	}
	s.lessonUpgradeTried[key] = now
	return true
}

func rewriteBlocksImages(blocks []db.Block) []db.Block {
	if len(blocks) == 0 {
		return []db.Block{}
	}
	out := make([]db.Block, len(blocks))
	copy(out, blocks)
	for i := range out {
		u := strings.TrimSpace(out[i].URL)
		if out[i].Type == "image" && u != "" && !strings.HasPrefix(u, "/api/img?") && !strings.HasPrefix(u, "data:") {
			out[i].URL = "/api/img?u=" + url.QueryEscape(u)
		}
	}
	return out
}

func (s *Server) fetchAndSaveLesson(kind, enid string) (db.ArticleRow, []db.Block, cachedLessonDetail, error) {
	if s.backend == nil {
		return db.ArticleRow{}, nil, cachedLessonDetail{}, ErrNotLoggedIn
	}

	queryID := enid
	var knownProd *db.Product
	if kind == "odob" {
		if p, pErr := s.db.GetProduct(enid); pErr == nil && p.Kind != "odobGroup" {
			knownProd = &p
			if strings.TrimSpace(p.AliasID) != "" {
				queryID = strings.TrimSpace(p.AliasID)
			}
		} else if p2, pErr2 := s.db.GetProductByEnidOrAlias(enid); pErr2 == nil && p2.Kind != "odobGroup" {
			knownProd = &p2
		}
	}

	lb, err := s.backend.Lesson(kind, queryID)
	if err != nil && queryID != enid {
		lb, err = s.backend.Lesson(kind, enid)
	}
	if err != nil {
		return db.ArticleRow{}, nil, cachedLessonDetail{}, err
	}

	blocks := rewriteBlocksImages(lb.Blocks)
	canonicalEnid := enid
	resolvedAlias := strings.TrimSpace(lb.AudioAliasID)
	if kind == "odob" {
		if resolvedAlias != "" {
			canonicalEnid = resolvedAlias
		} else {
			canonicalEnid = queryID
		}
	}

	prodEnid := strings.TrimSpace(lb.ProductEnid)
	// 若本地目录同步（SyncCourseArticles）已明确记录该讲所属课程/合集 productEnid，始终保留避免文章脱离所属课程目录
	if prevAr, pErr := s.db.GetArticle(kind, canonicalEnid); pErr == nil && prevAr.ProductEnid != "" {
		prodEnid = prevAr.ProductEnid
	} else if canonicalEnid != enid {
		if prevAr2, pErr2 := s.db.GetArticle(kind, enid); pErr2 == nil && prevAr2.ProductEnid != "" {
			prodEnid = prevAr2.ProductEnid
		}
	}
	if kind == "odob" && prodEnid == "" {
		if knownProd != nil && knownProd.Enid != "" {
			prodEnid = knownProd.Enid
		} else if enid != canonicalEnid {
			prodEnid = enid
		} else {
			prodEnid = canonicalEnid
		}
	}

	hasFull := lb.HasFullManuscript || (len(blocks) > 0 && !lb.IsSummaryFallback)
	loggedIn := s.backend != nil && s.backend.LoggedIn()

	meta := cachedLessonDetail{
		ProductEnid:       prodEnid,
		ProductTitle:      lb.ProductTitle,
		Author:            lb.Author,
		Audio:             lb.Audio,
		Video:             lb.Video,
		HasFullManuscript: hasFull,
		IsSummaryFallback: lb.IsSummaryFallback,
		CachedAuthed:      loggedIn,
	}

	var prodRow *db.Product
	if meta.ProductEnid != "" {
		if p, pErr := s.db.GetProduct(meta.ProductEnid); pErr == nil {
			prodRow = &p
			if meta.ProductTitle == "" {
				meta.ProductTitle = p.Title
			}
			if meta.Author == "" {
				meta.Author = p.Author
			}
		}
	}
	if kind == "odob" && meta.ProductTitle == "" && (prodRow == nil || prodRow.Kind != "odobGroup") {
		meta.ProductTitle = lb.Title
	}

	metaJSON, _ := json.Marshal(meta)
	plain := strings.TrimSpace(lb.PlainText)
	if plain == "" {
		var sb strings.Builder
		for _, b := range blocks {
			if b.Text != "" {
				sb.WriteString(b.Text)
				sb.WriteByte('\n')
			}
		}
		plain = strings.TrimSpace(sb.String())
	}
	dur := lb.Duration
	if dur == 0 && lb.Audio != nil {
		dur = lb.Audio.Duration
	}
	audioAlias := resolvedAlias
	if kind == "odob" && audioAlias == "" {
		audioAlias = canonicalEnid
	}

	err = s.db.SaveLessonContent(db.ArticleRow{
		Kind:         kind,
		Enid:         canonicalEnid,
		ProductEnid:  meta.ProductEnid,
		ChapterID:    lb.ChapterID,
		OrderNum:     lb.OrderNum,
		Title:        lb.Title,
		Summary:      lb.Summary,
		PublishTime:  lb.PublishTime,
		Duration:     dur,
		HasVideo:     lb.Video != nil && lb.Video.URL != "",
		IsFreeTry:    lb.IsFreeTry,
		AudioAliasID: audioAlias,
		PlainText:    plain,
		DetailJSON:   string(metaJSON),
	}, blocks)
	if err != nil {
		return db.ArticleRow{}, nil, cachedLessonDetail{}, err
	}

	// 单本听书：持久化商品 enid <-> audio_alias_id 双向映射到 products 表，确保两个 ID 后续均 0ms 命中 SQLite
	if kind == "odob" && (prodRow == nil || prodRow.Kind != "odobGroup") {
		targetProdEnid := nz(meta.ProductEnid, enid)
		if targetProdEnid != "" {
			if prodRow != nil && prodRow.Enid == targetProdEnid {
				if canonicalEnid != "" && prodRow.AliasID != canonicalEnid {
					_ = s.db.UpdateProductAlias(targetProdEnid, canonicalEnid)
				}
			} else if strings.TrimSpace(lb.Title) != "" {
				_ = s.db.UpsertCatalogProduct(db.Product{
					Enid:         targetProdEnid,
					Category:     "odob",
					Kind:         "odob",
					AliasID:      canonicalEnid,
					Title:        strings.TrimSpace(lb.Title),
					Author:       strings.TrimSpace(meta.Author),
					Intro:        strings.TrimSpace(lb.Summary),
					Cover:        strings.TrimSpace(lb.Cover),
					TotalCount:   1,
					PublishCount: 1,
				})
			}
		}
		if enid != targetProdEnid && enid != canonicalEnid {
			_ = s.db.UpdateProductAlias(enid, canonicalEnid)
		}
	}

	if loggedIn && kind == "odob" && (meta.IsSummaryFallback || !meta.HasFullManuscript) {
		s.markLessonUpgradeTried(s.activeUID(), kind, canonicalEnid)
	}

	ar, err := s.db.GetArticle(kind, canonicalEnid)
	return ar, blocks, meta, err
}

func (s *Server) handleLesson(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	enid := strings.TrimSpace(r.PathValue("enid"))
	if !validLessonKind(kind) || enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的单讲参数")
		return
	}
	refresh := isRefreshQuery(r)

	var (
		ar     db.ArticleRow
		blocks []db.Block
		meta   cachedLessonDetail
		loaded bool
	)
	if !refresh {
		if row, err := s.lookupArticle(kind, enid); err == nil && row.BlocksJSON != "" {
			if json.Unmarshal([]byte(row.BlocksJSON), &blocks) == nil {
				_ = json.Unmarshal([]byte(row.DetailJSON), &meta)
				loggedIn := s.backend != nil && s.backend.LoggedIn()
				// 1) 听书自愈升级：历史或匿名缓存若为公开导读摘要降级（或无完整文稿标记），已登录态自动升级完整万字听书文稿（带 10 分钟 uid+enid 冷却防刷）
				needOdobManuscriptUpgrade := kind == "odob" && loggedIn && (meta.IsSummaryFallback || !meta.HasFullManuscript)
				// 2) 匿名试读文稿无音频流时，首次登录后补拉完整音频权限
				needAnonAudioUpgrade := loggedIn && !meta.CachedAuthed &&
					(meta.Audio == nil || meta.Audio.URL == "") &&
					(kind == "odob" || row.AudioAliasID != "")

				// 3) 历史缓存中毒：保存了得到 DRM 密文直链（/ddmedia/drm/），浏览器与 ffmpeg 均无法播放，需重新解析为 Web 网关 HLS
				hasPoisonedDrmMedia := s.backend != nil && ((meta.Video != nil && dedao.IsDRMMediaURL(meta.Video.URL)) ||
					(meta.Audio != nil && dedao.IsDRMMediaURL(meta.Audio.URL)))
				// 4) 视频课缓存缺失视频源（此前解析失败），已登录态补拉
				needMissingVideoUpgrade := loggedIn && row.HasVideo && (meta.Video == nil || strings.TrimSpace(meta.Video.URL) == "")

				if needOdobManuscriptUpgrade || needAnonAudioUpgrade || hasPoisonedDrmMedia || needMissingVideoUpgrade {
					uid := s.activeUID()
					if s.shouldTryLessonUpgrade(uid, kind, row.Enid) {
						s.coursePrefetch.beginForeground()
						upAr, upBlocks, upMeta, upErr := s.fetchAndSaveLesson(kind, nz(row.Enid, enid))
						s.coursePrefetch.endForeground()
						if upErr == nil {
							ar, blocks, meta, loaded = upAr, upBlocks, upMeta, true
							stillPoisoned := (meta.Video != nil && dedao.IsDRMMediaURL(meta.Video.URL)) ||
								(meta.Audio != nil && dedao.IsDRMMediaURL(meta.Audio.URL))
							stillMissingVideo := needMissingVideoUpgrade && (meta.Video == nil || strings.TrimSpace(meta.Video.URL) == "")
							if stillPoisoned || stillMissingVideo {
								s.markLessonUpgradeTried(uid, kind, nz(ar.Enid, row.Enid))
							}
						} else {
							s.markLessonUpgradeTried(uid, kind, row.Enid)
							ar = row
							blocks = rewriteBlocksImages(blocks)
							loaded = true
						}
					} else {
						ar = row
						blocks = rewriteBlocksImages(blocks)
						loaded = true
					}
				} else {
					ar = row
					blocks = rewriteBlocksImages(blocks)
					loaded = true
				}
			}
		}
	}
	if !loaded {
		var err error
		s.coursePrefetch.beginForeground()
		ar, blocks, meta, err = s.fetchAndSaveLesson(kind, enid)
		s.coursePrefetch.endForeground()
		if err != nil {
			s.writeBackendErr(w, err)
			return
		}
	}

	prodEnid := nz(meta.ProductEnid, ar.ProductEnid)
	prodTitle := meta.ProductTitle
	author := meta.Author
	var cachedProd *db.Product
	if prodEnid != "" {
		if p, err := s.db.GetProduct(prodEnid); err == nil {
			cachedProd = &p
			if prodTitle == "" {
				prodTitle = p.Title
			}
			if author == "" {
				author = p.Author
			}
		}
		_ = s.db.TouchProduct(prodEnid, time.Now().Unix())
	}

	canonicalLessonEnid := nz(ar.Enid, enid)
	var audioDTO *lessonAudioDTO
	hasOfflineMP3 := false
	if ar.LocalAudioPath != "" {
		if st, err := os.Stat(ar.LocalAudioPath); err == nil && st.Size() > 0 {
			hasOfflineMP3 = true
		}
	}
	if hasOfflineMP3 {
		dur := ar.Duration
		title := ar.Title
		if meta.Audio != nil {
			if dur == 0 {
				dur = meta.Audio.Duration
			}
			if meta.Audio.Title != "" {
				title = meta.Audio.Title
			}
		}
		audioDTO = &lessonAudioDTO{
			Src:      "/api/media/lesson/" + kind + "/" + url.PathEscape(canonicalLessonEnid),
			Duration: dur,
			Title:    title,
		}
	} else if meta.Audio != nil && meta.Audio.URL != "" && !dedao.IsDRMMediaURL(meta.Audio.URL) {
		audioDTO = &lessonAudioDTO{
			Src:      "/api/media?u=" + url.QueryEscape(meta.Audio.URL),
			Duration: nzInt(meta.Audio.Duration, ar.Duration),
			Title:    nz(meta.Audio.Title, ar.Title),
		}
	}

	var videoDTO *lessonVideoDTO
	if meta.Video != nil && meta.Video.URL != "" && !dedao.IsDRMMediaURL(meta.Video.URL) {
		capURL := ""
		if meta.Video.Caption != "" {
			capURL = "/api/media?u=" + url.QueryEscape(meta.Video.Caption)
		}
		videoDTO = &lessonVideoDTO{
			Src:     "/api/media?u=" + url.QueryEscape(meta.Video.URL),
			Caption: capURL,
			Cover:   meta.Video.Cover,
		}
	}

	prev, next := s.db.Neighbors(kind, canonicalLessonEnid)
	lessonDTO := ar.ToLesson()
	lessonDTO.AudioCached = hasOfflineMP3
	if cachedProd != nil && cachedProd.InLibrary {
		lessonDTO.IsFreeTry = false
	}

	writeOK(w, lessonDetailDTO{
		Lesson:            lessonDTO,
		ProductEnid:       prodEnid,
		ProductTitle:      prodTitle,
		Author:            author,
		Blocks:            blocks,
		Audio:             audioDTO,
		Video:             videoDTO,
		PrevEnid:          prev,
		NextEnid:          next,
		HasFullManuscript: meta.HasFullManuscript,
		IsSummaryFallback: meta.IsSummaryFallback,
	})
}

func nzInt(a, b int) int {
	if a != 0 {
		return a
	}
	return b
}

func (s *Server) handleSaveProgress(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	enid := strings.TrimSpace(r.PathValue("enid"))
	if !validLessonKind(kind) || enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的单讲参数")
		return
	}
	var req struct {
		Position float64 `json:"position"`
		Duration int     `json:"duration"`
		Read     *bool   `json:"read"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的进度数据")
		return
	}
	targetEnid := enid
	if kind == "odob" {
		if ar, err := s.db.GetOdobArticle(enid); err == nil && ar.Enid != "" {
			targetEnid = ar.Enid
		} else if p, pErr := s.db.GetProduct(enid); pErr == nil && p.Kind != "odobGroup" && p.AliasID != "" {
			targetEnid = p.AliasID
		}
	}
	if err := s.db.SaveLessonProgress(kind, targetEnid, req.Position, req.Duration, req.Read); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "保存学习进度失败")
		return
	}
	writeOK(w, map[string]any{})
}

// ───────────────────────── 划线与笔记导出 ─────────────────────────

func (s *Server) handleListHighlights(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	color := strings.TrimSpace(q.Get("color"))
	if color != "" && !db.ValidHighlightColor(color) {
		writeErr(w, http.StatusBadRequest, "bad_request", "不支持的划线颜色")
		return
	}
	list, total, err := s.db.ListHighlights(db.HighlightFilter{
		Product: strings.TrimSpace(q.Get("product")),
		Lesson:  strings.TrimSpace(q.Get("lesson")),
		Color:   color,
		Tag:     strings.TrimSpace(q.Get("tag")),
		Q:       q.Get("q"),
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "查询划线失败")
		return
	}
	writeOK(w, map[string]any{"list": list, "total": total})
}

func (s *Server) handleCreateHighlight(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProductEnid  string              `json:"productEnid"`
		ProductTitle string              `json:"productTitle"`
		LessonEnid   string              `json:"lessonEnid"`
		LessonKind   string              `json:"lessonKind"`
		LessonTitle  string              `json:"lessonTitle"`
		Author       string              `json:"author"`
		BlockIndex   int                 `json:"blockIndex"`
		StartOffset  int                 `json:"startOffset"`
		EndOffset    int                 `json:"endOffset"`
		Text         string              `json:"text"`
		Note         string              `json:"note"`
		AudioTime    *float64            `json:"audioTime"`
		Color        string              `json:"color"`
		IsQuote      bool                `json:"isQuote"`
		Tags         []string            `json:"tags"`
		Anchor       *db.HighlightAnchor `json:"anchor"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的划线请求")
		return
	}
	if strings.TrimSpace(req.LessonEnid) == "" || strings.TrimSpace(req.Text) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "划线文本与单讲标识不能为空")
		return
	}
	if req.LessonKind == "" {
		req.LessonKind = "course"
	}
	if !validHighlightKind(req.LessonKind) {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 lessonKind")
		return
	}
	if req.Color == "" {
		req.Color = "amber"
	}
	if !db.ValidHighlightColor(req.Color) {
		writeErr(w, http.StatusBadRequest, "bad_request", "不支持的划线颜色")
		return
	}
	if req.BlockIndex < 0 {
		if req.StartOffset < 0 {
			req.StartOffset = 0
		}
		if req.EndOffset < req.StartOffset {
			req.EndOffset = req.StartOffset
		}
	} else if req.StartOffset < 0 || req.EndOffset < req.StartOffset {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的划线字符偏移")
		return
	}
	audioTime := -1.0
	if req.AudioTime != nil {
		audioTime = *req.AudioTime
	}
	h, err := s.db.CreateHighlight(db.Highlight{
		ProductEnid:  req.ProductEnid,
		ProductTitle: req.ProductTitle,
		LessonEnid:   req.LessonEnid,
		LessonKind:   req.LessonKind,
		LessonTitle:  req.LessonTitle,
		Author:       req.Author,
		BlockIndex:   req.BlockIndex,
		StartOffset:  req.StartOffset,
		EndOffset:    req.EndOffset,
		Text:         req.Text,
		Note:         req.Note,
		AudioTime:    audioTime,
		Color:        req.Color,
		IsQuote:      req.IsQuote, Tags: req.Tags, Anchor: req.Anchor,
	})
	if err != nil {
		if errors.Is(err, db.ErrInvalidInput) {
			writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "创建划线失败")
		return
	}
	writeOK(w, h)
}

func (s *Server) handleUpdateHighlight(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少划线 id")
		return
	}
	var patch db.HighlightPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的更新内容")
		return
	}
	if patch.Color != nil && *patch.Color != "" && !db.ValidHighlightColor(*patch.Color) {
		writeErr(w, http.StatusBadRequest, "bad_request", "不支持的划线颜色")
		return
	}
	h, err := s.db.UpdateHighlight(id, patch)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, h)
}

func (s *Server) handleDeleteHighlight(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少划线 id")
		return
	}
	if err := s.db.DeleteHighlight(id); err != nil {
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, map[string]any{})
}

func (s *Server) handleExportMarkdown(w http.ResponseWriter, r *http.Request) {
	product := strings.TrimSpace(r.URL.Query().Get("product"))
	fname, md, err := s.db.ExportMarkdown(product)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "导出 Markdown 失败")
		return
	}
	asciiFallback := "dedao-highlights.md"
	cd := fmt.Sprintf(`attachment; filename=%q; filename*=UTF-8''%s`, asciiFallback, url.PathEscape(fname))
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", cd)
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, s.embedNoteImages(md))
}

// ───────────────────────── 知识内化 ─────────────────────────

func (s *Server) handleWalk(w http.ResponseWriter, r *http.Request) {
	filter := strings.TrimSpace(r.URL.Query().Get("filter"))
	if filter == "" {
		filter = "all"
	}
	switch filter {
	case "all", "highlight", "note", "elite":
	default:
		writeErr(w, http.StatusBadRequest, "bad_request", "不支持的漫步筛选类型")
		return
	}
	item, err := s.db.WalkFor(s.activeUID(), filter)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "随机漫步查询失败")
		return
	}
	writeOK(w, item) // 无内容时 item == nil → {"ok":true,"data":null}
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	res, err := s.db.Search(q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "全文检索失败")
		return
	}
	writeOK(w, res)
}

func (s *Server) handleStudyPulse(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProductEnid string `json:"productEnid"`
		LessonEnid  string `json:"lessonEnid"`
		Modality    string `json:"modality"`
		Seconds     int    `json:"seconds"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的学习脉冲请求")
		return
	}
	switch req.Modality {
	case "read", "listen", "ebook":
	default:
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 modality")
		return
	}
	if err := s.db.RecordPulse(req.ProductEnid, req.LessonEnid, req.Modality, req.Seconds); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "记录学习时长失败")
		return
	}
	writeOK(w, map[string]any{})
}

func (s *Server) shouldTryHealProduct(enid string) bool {
	if enid == "" {
		return false
	}
	now := time.Now()
	s.statsHealMu.Lock()
	defer s.statsHealMu.Unlock()
	if last, ok := s.statsHealTried[enid]; ok && now.Sub(last) < 5*time.Minute {
		return false
	}
	if len(s.statsHealTried) > 512 {
		s.statsHealTried = map[string]time.Time{}
	}
	s.statsHealTried[enid] = now
	return true
}

func (s *Server) healTopProductStat(tp *db.TopProductStat) {
	if tp == nil || tp.Enid == "" {
		return
	}
	needTitle := strings.TrimSpace(tp.Title) == "" || tp.Title == tp.Enid
	needCover := strings.TrimSpace(tp.Cover) == ""
	if (needTitle || needCover) && s.backend != nil && s.shouldTryHealProduct(tp.Enid) {
		applyEbook := func() bool {
			det, err := s.backend.EbookDetail(tp.Enid)
			if err != nil || det == nil || strings.TrimSpace(det.Title) == "" {
				return false
			}
			if det.Chapters == nil {
				det.Chapters = []EbookChapter{}
			}
			if det.Comments == nil {
				det.Comments = []EbookReview{}
			}
			if rawDet, mErr := json.Marshal(det); mErr == nil {
				_ = s.db.PutEntityCache("ebook_detail_v2", s.activeUID()+":"+tp.Enid, string(rawDet), s.authStateInt())
			}
			s.upsertEbookProductMeta(tp.Enid, det.Title, det.Author, det.Intro, det.Cover, len(det.Chapters))
			if det.CanRead && len(det.Chapters) > 0 {
				s.saveEbookChaptersCache(tp.Enid, det.Chapters)
			}
			if ts := s.db.LastPulseTime(tp.Enid); ts > 0 {
				_ = s.db.TouchProduct(tp.Enid, ts)
			}
			tp.Title = strings.TrimSpace(det.Title)
			if c := strings.TrimSpace(det.Cover); c != "" {
				tp.Cover = c
			}
			tp.Category = "ebook"
			tp.Kind = "ebook"
			return true
		}
		applyCourse := func() bool {
			bundle, err := s.backend.Course(tp.Enid, nil)
			if err != nil || bundle == nil || strings.TrimSpace(bundle.Product.Title) == "" {
				return false
			}
			prod := bundle.Product
			prod.Enid = tp.Enid
			_ = s.db.UpsertCatalogProduct(prod)
			if ts := s.db.LastPulseTime(tp.Enid); ts > 0 {
				_ = s.db.TouchProduct(tp.Enid, ts)
			}
			tp.Title = strings.TrimSpace(prod.Title)
			if c := strings.TrimSpace(prod.Cover); c != "" {
				tp.Cover = c
			}
			tp.Category = nz(prod.Category, "bauhinia")
			tp.Kind = prod.Kind
			tp.AliasID = prod.AliasID
			return true
		}

		if tp.Modality == "ebook" || tp.Category == "ebook" {
			if !applyEbook() {
				applyCourse()
			}
		} else {
			if !applyCourse() {
				applyEbook()
			}
		}
	}
	if tp.Category == "" {
		if tp.Modality == "ebook" {
			tp.Category = "ebook"
		} else {
			tp.Category = "bauhinia"
		}
	}
}

func (s *Server) handleStats(w http.ResponseWriter, _ *http.Request) {
	st, err := s.db.Stats()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取学习统计失败")
		return
	}
	for i := range st.TopProducts {
		s.healTopProductStat(&st.TopProducts[i])
	}
	writeOK(w, st)
}

// ───────────────────────── 设置与 AI 伴读 ─────────────────────────

type aiSettingsDTO struct {
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
	HasKey  bool   `json:"hasKey"`
}

type settingsDTO struct {
	Theme            string        `json:"theme"`
	ColorMode        string        `json:"colorMode"`
	ReaderFont       string        `json:"readerFont"`
	ReaderFontSize   int           `json:"readerFontSize"`
	ReaderLineHeight float64       `json:"readerLineHeight"`
	ReaderWidth      int           `json:"readerWidth"`
	AI               aiSettingsDTO `json:"ai"`
}

const (
	settingsJSONKey = "ui_settings_v1"
	aiAPIKeySlot    = "ai_api_key_v1"
)

func defaultSettingsDTO() settingsDTO {
	return settingsDTO{
		Theme:            "frost-amber",
		ColorMode:        "light",
		ReaderFont:       "serif",
		ReaderFontSize:   18,
		ReaderLineHeight: 1.85,
		ReaderWidth:      680,
		AI: aiSettingsDTO{
			BaseURL: "https://api.deepseek.com/v1",
			Model:   "deepseek-chat",
			HasKey:  false,
		},
	}
}

func (s *Server) loadSettings() (settingsDTO, string) {
	cur := defaultSettingsDTO()
	if raw, err := s.db.GetSetting(settingsJSONKey); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &cur)
	}
	apiKey, _ := s.db.GetSetting(aiAPIKeySlot)
	cur.AI.HasKey = strings.TrimSpace(apiKey) != ""
	return cur, apiKey
}

func (s *Server) loadAIConfig() ai.Config {
	st, key := s.loadSettings()
	return ai.Config{
		BaseURL: st.AI.BaseURL,
		Model:   st.AI.Model,
		APIKey:  key,
	}
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	st, _ := s.loadSettings()
	writeOK(w, st)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Theme            string  `json:"theme"`
		ColorMode        string  `json:"colorMode"`
		ReaderFont       string  `json:"readerFont"`
		ReaderFontSize   int     `json:"readerFontSize"`
		ReaderLineHeight float64 `json:"readerLineHeight"`
		ReaderWidth      *int    `json:"readerWidth"`
		AI               *struct {
			BaseURL string  `json:"baseUrl"`
			Model   string  `json:"model"`
			APIKey  *string `json:"apiKey"`
		} `json:"ai"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的设置参数")
		return
	}
	cur, curKey := s.loadSettings()
	if req.Theme != "" {
		cur.Theme = req.Theme
	}
	if req.ColorMode != "" {
		cur.ColorMode = req.ColorMode
	}
	if req.ReaderFont != "" {
		cur.ReaderFont = req.ReaderFont
	}
	if req.ReaderFontSize >= 12 && req.ReaderFontSize <= 36 {
		cur.ReaderFontSize = req.ReaderFontSize
	}
	if req.ReaderLineHeight >= 1.2 && req.ReaderLineHeight <= 3.0 {
		cur.ReaderLineHeight = req.ReaderLineHeight
	}
	if req.ReaderWidth != nil {
		rw := *req.ReaderWidth
		// readerWidth == 0 代表中间阅读内容区「全面撑开（100%）」
		if rw == 0 || (rw >= 480 && rw <= 1600) {
			cur.ReaderWidth = rw
		}
	}
	if req.AI != nil {
		cur.AI.BaseURL = strings.TrimSpace(req.AI.BaseURL)
		cur.AI.Model = strings.TrimSpace(req.AI.Model)
		if req.AI.APIKey != nil {
			curKey = strings.TrimSpace(*req.AI.APIKey)
			if err := s.db.SetSetting(aiAPIKeySlot, curKey); err != nil {
				writeErr(w, http.StatusInternalServerError, "internal", "保存 AI 密钥失败")
				return
			}
		}
		s.syncLegacyAISettingsToRouting(cur.AI.BaseURL, cur.AI.Model, req.AI.APIKey)
	}
	cur.AI.HasKey = curKey != ""
	raw, _ := json.Marshal(cur)
	if err := s.db.SetSetting(settingsJSONKey, string(raw)); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "保存设置失败")
		return
	}
	writeOK(w, cur)
}

func (s *Server) loadLessonAIContext(kind, enid string) ai.LessonContext {
	kind = nz(kind, "course")
	lc := ai.LessonContext{Kind: kind, Enid: enid}
	if enid == "" {
		return lc
	}
	ar, err := s.lookupArticle(kind, enid)
	if (err != nil || ar.PlainText == "") && s.backend != nil {
		if fetched, _, _, fErr := s.fetchAndSaveLesson(kind, enid); fErr == nil {
			ar = fetched
			err = nil
		}
	}
	if err != nil {
		return lc
	}
	lc.LessonTitle = ar.Title
	lc.PlainText = ar.PlainText
	if ar.BlocksJSON != "" {
		var blocks []db.Block
		if json.Unmarshal([]byte(ar.BlocksJSON), &blocks) == nil {
			for _, b := range blocks {
				if b.Type == "elite" && b.Text != "" {
					lc.Elites = append(lc.Elites, b.Text)
				}
			}
		}
	}
	var meta cachedLessonDetail
	if ar.DetailJSON != "" {
		_ = json.Unmarshal([]byte(ar.DetailJSON), &meta)
	}
	lc.ProductTitle = meta.ProductTitle
	lc.Author = meta.Author
	if prodEnid := nz(meta.ProductEnid, ar.ProductEnid); prodEnid != "" && (lc.ProductTitle == "" || lc.Author == "") {
		if p, pErr := s.db.GetProduct(prodEnid); pErr == nil {
			if lc.ProductTitle == "" {
				lc.ProductTitle = p.Title
			}
			if lc.Author == "" {
				lc.Author = p.Author
			}
		}
	}
	return lc
}

func writeSSEEvent(w http.ResponseWriter, fl http.Flusher, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
		return err
	}
	if fl != nil {
		fl.Flush()
	}
	return nil
}

func prepareSSE(w http.ResponseWriter) http.Flusher {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fl, _ := w.(http.Flusher)
	if fl != nil {
		fl.Flush()
	}
	return fl
}

// ───────────────────────── 海报与文件定位 ─────────────────────────

func decodeImageDataURI(dataURI string) (data []byte, ext string, err error) {
	dataURI = strings.TrimSpace(dataURI)
	if !strings.HasPrefix(dataURI, "data:image/") {
		return nil, "", errors.New("仅支持 data:image/* 格式的图片数据")
	}
	comma := strings.IndexByte(dataURI, ',')
	if comma <= 0 {
		return nil, "", errors.New("无效的 dataURI")
	}
	header := dataURI[:comma]
	b64 := dataURI[comma+1:]
	if !strings.Contains(header, ";base64") {
		return nil, "", errors.New("dataURI 必须为 base64 编码")
	}
	ext = ".png"
	switch {
	case strings.HasPrefix(header, "data:image/jpeg"), strings.HasPrefix(header, "data:image/jpg"):
		ext = ".jpg"
	case strings.HasPrefix(header, "data:image/webp"):
		ext = ".webp"
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(raw) == 0 {
		return nil, "", errors.New("解析图片 base64 失败")
	}
	if len(raw) > 25<<20 {
		return nil, "", errors.New("海报图片体积超过限制")
	}
	return raw, ext, nil
}

func safePosterBaseName(name string) string {
	name = strings.TrimSpace(name)
	name = filepath.Base(name)
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp"} {
		if strings.HasSuffix(strings.ToLower(name), ext) {
			name = name[:len(name)-len(ext)]
			break
		}
	}
	var b strings.Builder
	for _, r := range name {
		if r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' || r < 32 {
			continue
		}
		if r == '.' && b.Len() == 0 {
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimRight(strings.TrimSpace(b.String()), ". ")
	if runes := []rune(out); len(runes) > 120 {
		out = strings.TrimRight(string(runes[:120]), ". ")
	}
	if out == "" || out == "." || out == ".." || sysutil.IsWindowsReservedName(out) {
		return fmt.Sprintf("dedao-poster-%d", time.Now().UnixMilli())
	}
	return out
}

func (s *Server) handleSavePoster(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DataURI string `json:"dataUri"`
		Name    string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的海报请求")
		return
	}
	raw, ext, err := decodeImageDataURI(req.DataURI)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	postersDir := filepath.Join(s.cfg.DataDir, "posters")
	if err := os.MkdirAll(postersDir, 0o700); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建海报目录失败")
		return
	}
	base := safePosterBaseName(req.Name)
	dst := filepath.Join(postersDir, base+ext)
	if _, err := os.Stat(dst); err == nil {
		dst = filepath.Join(postersDir, fmt.Sprintf("%s-%d%s", base, time.Now().UnixMilli()%100000, ext))
	}
	if err := os.WriteFile(dst, raw, 0o600); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "保存海报失败")
		return
	}
	writeOK(w, map[string]any{"path": dst})
}

func (s *Server) handlePosterClipboard(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DataURI string `json:"dataUri"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的剪贴板请求")
		return
	}
	raw, _, err := decodeImageDataURI(req.DataURI)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	tmp, err := os.CreateTemp("", "dedao-clip-*.png")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建临时图片失败")
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		writeErr(w, http.StatusInternalServerError, "internal", "写入临时图片失败")
		return
	}
	_ = tmp.Close()

	clipFn := s.cfg.ClipCmd
	if clipFn == nil {
		clipFn = sysutil.CopyPNGToClipboard
	}
	if err := clipFn(tmpPath); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "写入系统剪贴板失败")
		return
	}
	writeOK(w, map[string]any{})
}

func (s *Server) handleReveal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的请求体")
		return
	}
	realPath, err := validateRevealPath(s.cfg.DataDir, req.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusNotFound, "not_found", "目标文件不存在")
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	revealFn := s.cfg.RevealCmd
	if revealFn == nil {
		revealFn = sysutil.RevealInFileManager
	}
	if err := revealFn(realPath); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "打开文件管理器定位失败")
		return
	}
	writeOK(w, map[string]any{})
}

// ───────────────────────── 电子书 ─────────────────────────

// upsertEbookProductMeta 保守落盘电子书元数据：未在已购书架的写入 in_library=0 不污染已购列表，已在书架的保持 in_library=1。
func (s *Server) upsertEbookProductMeta(enid, title, author, intro, cover string, chapterCount int) {
	enid = strings.TrimSpace(enid)
	title = strings.TrimSpace(title)
	if enid == "" {
		return
	}
	if title == "" {
		if p, err := s.db.GetProduct(enid); err == nil {
			title = strings.TrimSpace(p.Title)
		}
	}
	if title == "" || title == enid {
		return
	}
	_ = s.db.UpsertCatalogProduct(db.Product{
		Enid:         enid,
		Category:     "ebook",
		Kind:         "ebook",
		Title:        title,
		Author:       strings.TrimSpace(author),
		Intro:        strings.TrimSpace(intro),
		Cover:        strings.TrimSpace(cover),
		TotalCount:   chapterCount,
		PublishCount: chapterCount,
	})
}

func (s *Server) handleEbookDetail(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少电子书 enid")
		return
	}
	refresh := isRefreshQuery(r)
	loggedIn := s.backend != nil && s.backend.LoggedIn()

	if !refresh {
		if payload, authState, _, ok, err := s.db.GetEntityCache("ebook_detail_v2", s.activeUID()+":"+enid); err == nil && ok && payload != "" {
			var cached EbookDetail
			if json.Unmarshal([]byte(payload), &cached) == nil {
				// 仅当此前为匿名缓存且不可读（auth_state == 0 && !cached.CanRead），如今已登录需要升级阅读权限时才重拉一次
				needAuthUpgrade := authState == 0 && !cached.CanRead && loggedIn
				if !needAuthUpgrade {
					if cached.Chapters == nil {
						cached.Chapters = []EbookChapter{}
					}
					if cached.Comments == nil {
						cached.Comments = []EbookReview{}
					}
					writeOK(w, &cached)
					return
				}
			}
		}
	}

	if s.backend == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "得到服务未就绪")
		return
	}
	det, err := s.backend.EbookDetail(enid)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if det.Chapters == nil {
		det.Chapters = []EbookChapter{}
	}
	if det.Comments == nil {
		det.Comments = []EbookReview{}
	}
	if raw, mErr := json.Marshal(det); mErr == nil {
		_ = s.db.PutEntityCache("ebook_detail_v2", s.activeUID()+":"+enid, string(raw), s.authStateInt())
	}
	s.upsertEbookProductMeta(enid, det.Title, det.Author, det.Intro, det.Cover, len(det.Chapters))
	if det.CanRead && len(det.Chapters) > 0 {
		s.saveEbookChaptersCache(enid, det.Chapters)
	}
	writeOK(w, det)
}

func (s *Server) handleEbookInfo(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少电子书 enid")
		return
	}
	refresh := isRefreshQuery(r)

	if !refresh {
		if payload, _, _, ok, err := s.db.GetEntityCache("ebook_info", enid); err == nil && ok && payload != "" {
			var cached EbookInfo
			if json.Unmarshal([]byte(payload), &cached) == nil {
				if cached.Chapters == nil {
					cached.Chapters = []EbookChapter{}
				}
				_ = s.db.TouchProduct(enid, time.Now().Unix())
				writeOK(w, &cached)
				return
			}
		}
	}

	if s.backend == nil {
		s.writeBackendErr(w, ErrNotLoggedIn)
		return
	}
	info, err := s.backend.EbookInfo(enid)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if info.Chapters == nil {
		info.Chapters = []EbookChapter{}
	}
	var intro string
	if local, lErr := s.db.GetProduct(enid); lErr == nil {
		if strings.TrimSpace(info.Title) == "" && local.Title != enid {
			info.Title = local.Title
		}
		if strings.TrimSpace(info.Author) == "" {
			info.Author = local.Author
		}
		if strings.TrimSpace(info.Cover) == "" {
			info.Cover = local.Cover
		}
		intro = local.Intro
	}
	if strings.TrimSpace(info.Title) == "" || strings.TrimSpace(info.Cover) == "" {
		if det, dErr := s.backend.EbookDetail(enid); dErr == nil && det != nil {
			if strings.TrimSpace(info.Title) == "" {
				info.Title = strings.TrimSpace(det.Title)
			}
			if strings.TrimSpace(info.Author) == "" {
				info.Author = strings.TrimSpace(det.Author)
			}
			if strings.TrimSpace(info.Cover) == "" {
				info.Cover = strings.TrimSpace(det.Cover)
			}
			if intro == "" {
				intro = strings.TrimSpace(det.Intro)
			}
		}
	}
	if raw, mErr := json.Marshal(info); mErr == nil {
		_ = s.db.PutEntityCache("ebook_info", enid, string(raw), s.authStateInt())
	}
	s.upsertEbookProductMeta(enid, info.Title, info.Author, intro, info.Cover, len(info.Chapters))
	if len(info.Chapters) > 0 {
		s.saveEbookChaptersCache(enid, info.Chapters)
	}
	_ = s.db.TouchProduct(enid, time.Now().Unix())
	writeOK(w, info)
}

func (s *Server) handleEbookPages(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	q := r.URL.Query()
	chapterID := strings.TrimSpace(q.Get("chapterId"))
	if enid == "" || chapterID == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少电子书 enid 或 chapterId")
		return
	}
	index, _ := strconv.Atoi(q.Get("index"))
	if index < 0 {
		index = 0
	}
	layout, layoutKey := parseEbookLayoutFromQuery(r)
	minPageW := float64(layout.Width)
	onlyCached := q.Get("onlyCached") == "1"
	refresh := isRefreshQuery(r)

	type ebookPagesResp struct {
		Pages     []EbookPage `json:"pages"`
		IsEnd     bool        `json:"isEnd"`
		NextIndex int         `json:"nextIndex"`
		Cached    bool        `json:"cached"`
	}

	if !refresh {
		if cachedJSON, ok, err := s.db.GetEbookChunk(enid, chapterID, index, layoutKey); err == nil && ok && cachedJSON != "" {
			var chunk EbookChunk
			if json.Unmarshal([]byte(cachedJSON), &chunk) == nil {
				if chunk.Pages == nil {
					chunk.Pages = []EbookPage{}
				}
				clampEbookPagesMinWidth(chunk.Pages, minPageW)
				isEnd := chunk.IsEnd || len(chunk.Pages) == 0
				next := chunk.NextIndex
				if next <= index {
					next = index + len(chunk.Pages)
				}
				writeOK(w, ebookPagesResp{
					Pages:     chunk.Pages,
					IsEnd:     isEnd,
					NextIndex: next,
					Cached:    true,
				})
				return
			}
		}

		if onlyCached {
			writeOK(w, ebookPagesResp{
				Pages:     []EbookPage{},
				IsEnd:     false,
				NextIndex: index,
				Cached:    false,
			})
			return
		}
	}

	if s.backend == nil || !s.backend.LoggedIn() {
		if !refresh {
			if cachedJSON, ok, err := s.db.GetAnyEbookChunk(enid, chapterID, index); err == nil && ok && cachedJSON != "" {
				var chunk EbookChunk
				if json.Unmarshal([]byte(cachedJSON), &chunk) == nil {
					if chunk.Pages == nil {
						chunk.Pages = []EbookPage{}
					}
					clampEbookPagesMinWidth(chunk.Pages, minPageW)
					isEnd := chunk.IsEnd || len(chunk.Pages) == 0
					next := chunk.NextIndex
					if next <= index {
						next = index + len(chunk.Pages)
					}
					writeOK(w, ebookPagesResp{
						Pages:     chunk.Pages,
						IsEnd:     isEnd,
						NextIndex: next,
						Cached:    true,
					})
					return
				}
			}
		}
		if s.backend == nil {
			s.writeBackendErr(w, ErrNotLoggedIn)
			return
		}
	}

	// 前台主动拉取未缓存书页：标记飞行中，后台静默预取立即礼让
	s.prefetch.beginForeground()
	defer s.prefetch.endForeground()

	chunk, cached, err := s.fetchAndCacheEbookChunkWithOpts(enid, chapterID, index, layout, layoutKey, refresh)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, ebookPagesResp{
		Pages:     chunk.Pages,
		IsEnd:     chunk.IsEnd,
		NextIndex: chunk.NextIndex,
		Cached:    cached,
	})
}

func clampEbookPagesMinWidth(pages []EbookPage, minW float64) {
	if minW <= 0 {
		return
	}
	for i := range pages {
		if pages[i].Width < minW {
			pages[i].Width = minW
		}
	}
}

func (s *Server) handleEbookNotes(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少电子书 enid")
		return
	}
	refresh := isRefreshQuery(r)
	uid := s.activeUID()
	if uid == "" {
		writeOK(w, []EbookNote{})
		return
	}
	key := uid + ":" + enid

	if !refresh {
		if payload, _, _, ok, err := s.db.GetEntityCache("ebook_notes_v2", key); err == nil && ok && payload != "" {
			var cached []EbookNote
			if json.Unmarshal([]byte(payload), &cached) == nil {
				if cached == nil {
					cached = []EbookNote{}
				}
				writeOK(w, cached)
				return
			}
		}
	}
	notes, err := s.backend.EbookNotes(enid)
	if err != nil {
		if ue, ok := asUpstreamError(err); ok && (ue.Kind == "unauthorized" || ue.Kind == "forbidden") {
			empty := []EbookNote{}
			if raw, mErr := json.Marshal(empty); mErr == nil {
				_ = s.db.PutEntityCache("ebook_notes_v2", key, string(raw), 1)
			}
			writeOK(w, empty)
			return
		}
		s.writeBackendErr(w, err)
		return
	}
	if notes == nil {
		notes = []EbookNote{}
	}
	if raw, mErr := json.Marshal(notes); mErr == nil {
		_ = s.db.PutEntityCache("ebook_notes_v2", key, string(raw), 1)
	}
	writeOK(w, notes)
}

// ───────────────────────── 静态前端与兜底路由 ─────────────────────────

const unbuiltHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>细品得到 · 前端尚未构建</title>
<style>
body{font-family:-apple-system,BlinkMacSystemFont,"PingFang SC",sans-serif;background:#FAF9F5;color:#1F2328;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}
.card{background:#FFF;border:1px solid #E5E7EB;border-radius:10px;padding:28px 36px;max-width:460px;line-height:1.7}
h1{font-size:18px;margin:0 0 8px}
code{background:#F3F4F6;padding:2px 6px;border-radius:4px;font-size:13px}
</style>
</head>
<body>
<div class="card">
<h1>细品得到（DedaoSip）后端已就绪</h1>
<p>当前未嵌入构建后的前端静态资源（或处于 <code>-dev</code> 模式）。</p>
<p>开发态请启动 Vite（<code>cd frontend && npm run dev</code>），生产态请先执行 <code>cd frontend && npm run build</code>。</p>
</div>
</body>
</html>`

func (s *Server) handleStaticOrNotFound(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		writeErr(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	if s.cfg.Dev || s.cfg.StaticFS == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, unbuiltHTML)
		return
	}
	clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if clean == "" {
		clean = "index.html"
	}
	if serveFSFile(w, r, s.cfg.StaticFS, clean) {
		return
	}
	// 带静态资源后缀的文件不存在时直接 404，SPA 路由回退到 index.html
	if ext := path.Ext(clean); ext != "" && ext != ".html" {
		http.NotFound(w, r)
		return
	}
	if serveFSFile(w, r, s.cfg.StaticFS, "index.html") {
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, unbuiltHTML)
}

func serveFSFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string) bool {
	f, err := fsys.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return false
	}
	if rs, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(w, r, st.Name(), st.ModTime(), rs)
		return true
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return false
	}
	ct := mime.TypeByExtension(path.Ext(name))
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return true
}

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"dedao-learn/internal/db"
)

type ebookRateWaiter interface {
	EbookRateWait() time.Duration
}

// EbookPrefetchStatus 电子书后台静默全书缓存状态（CONTRACT §4）。
type EbookPrefetchStatus struct {
	Enid                string   `json:"enid"`
	LayoutKey           string   `json:"layoutKey"`
	Status              string   `json:"status"` // "idle" | "running" | "done" | "paused"
	CachedChapters      int      `json:"cachedChapters"`
	TotalChapters       int      `json:"totalChapters"`
	CachedPages         int      `json:"cachedPages"`
	CurrentChapterIndex int      `json:"currentChapterIndex"`
	DoneChapterIDs      []string `json:"doneChapterIds"`
	Error               string   `json:"error,omitempty"`
}

type cachedEbookChaptersMeta struct {
	Chapters []EbookChapter `json:"chapters"`
}

type chunkFlightCall struct {
	done  chan struct{}
	chunk *EbookChunk
	err   error
}

type prefetchJob struct {
	enid       string
	layout     EbookLayout
	layoutKey  string
	chapters   []EbookChapter
	anchorIdx  int
	currentIdx int
	status     string // "running" | "done" | "paused"
	errMsg     string
	ctx        context.Context
	cancel     context.CancelFunc
}

type ebookPrefetchManager struct {
	mu         sync.Mutex
	closed     bool
	fgInFlight int
	fgIdleCh   chan struct{}
	active     *prefetchJob
	wg         sync.WaitGroup

	flightMu sync.Mutex
	inFlight map[string]*chunkFlightCall
}

func newEbookPrefetchManager() *ebookPrefetchManager {
	idle := make(chan struct{})
	close(idle)
	return &ebookPrefetchManager{
		fgIdleCh: idle,
		inFlight: make(map[string]*chunkFlightCall),
	}
}

func (m *ebookPrefetchManager) Close() {
	m.mu.Lock()
	m.closed = true
	var cancel context.CancelFunc
	if m.active != nil {
		cancel = m.active.cancel
		m.active = nil
	}
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	m.wg.Wait()
}

func (m *ebookPrefetchManager) beginForeground() {
	m.mu.Lock()
	if m.fgInFlight == 0 {
		m.fgIdleCh = make(chan struct{})
	}
	m.fgInFlight++
	m.mu.Unlock()
}

func (m *ebookPrefetchManager) endForeground() {
	m.mu.Lock()
	m.fgInFlight--
	if m.fgInFlight <= 0 {
		m.fgInFlight = 0
		close(m.fgIdleCh)
	}
	m.mu.Unlock()
}

func (m *ebookPrefetchManager) waitForegroundAndRateSlot(ctx context.Context, backend Backend) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		m.mu.Lock()
		closed := m.closed
		fg := m.fgInFlight
		idleCh := m.fgIdleCh
		m.mu.Unlock()

		if closed {
			return context.Canceled
		}
		if fg > 0 {
			select {
			case <-idleCh:
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		var wait time.Duration
		if rw, ok := backend.(ebookRateWaiter); ok && rw != nil {
			wait = rw.EbookRateWait()
		}
		if wait <= 0 {
			return nil
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
			// 唤醒后再次校验前台飞行请求与令牌槽位，确保前台请求一旦插入可优先抢占
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		}
	}
}

// normalizeEbookLayout 统一前台 get_pages 与后台 prefetch 的版式参数及 SQLite 缓存键。
func normalizeEbookLayout(width, height, fontSize int, lineHeight float64, fontFamily string) (EbookLayout, string) {
	if width <= 0 {
		width = 720
	}
	if height <= 0 {
		height = 960
	}
	if fontSize <= 0 {
		fontSize = 16
	}
	if lineHeight <= 0 {
		lineHeight = 2
	}
	ff := strings.TrimSpace(fontFamily)
	if ff == "" {
		ff = "pingfang"
	}
	layout := EbookLayout{
		Width:      width,
		Height:     height,
		FontSize:   fontSize,
		LineHeight: lineHeight,
		FontFamily: ff,
	}
	// v2 升级：修复窄插图页 SVG 包围盒宽度被截断的问题，避免命中旧版偏小 width 缓存
	layoutKey := fmt.Sprintf("v2:w=%d&h=%d&fs=%d&fl=%g&ff=%s", width, height, fontSize, lineHeight, ff)
	return layout, layoutKey
}

func parseEbookLayoutFromQuery(r *http.Request) (EbookLayout, string) {
	q := r.URL.Query()
	w, _ := strconv.Atoi(q.Get("w"))
	h, _ := strconv.Atoi(q.Get("h"))
	fsVal, _ := strconv.Atoi(q.Get("fs"))
	flVal, _ := strconv.ParseFloat(q.Get("fl"), 64)
	ff := q.Get("ff")
	return normalizeEbookLayout(w, h, fsVal, flVal, ff)
}

func sanitizePrefetchChapters(chs []EbookChapter) []EbookChapter {
	if len(chs) == 0 {
		return nil
	}
	out := make([]EbookChapter, 0, len(chs))
	seen := make(map[string]bool, len(chs))
	for i, c := range chs {
		cid := strings.TrimSpace(c.ChapterID)
		if cid == "" || seen[cid] {
			continue
		}
		seen[cid] = true
		out = append(out, EbookChapter{
			ChapterID: cid,
			Title:     strings.TrimSpace(c.Title),
			Index:     i,
			Level:     c.Level,
		})
	}
	return out
}

const ebookChaptersSettingPrefix = "ebook_chapters_v1:"

func (s *Server) saveEbookChaptersCache(enid string, chapters []EbookChapter) {
	clean := sanitizePrefetchChapters(chapters)
	if enid == "" || len(clean) == 0 {
		return
	}
	if b, err := json.Marshal(cachedEbookChaptersMeta{Chapters: clean}); err == nil {
		_ = s.db.SetSetting(ebookChaptersSettingPrefix+enid, string(b))
	}
}

func (s *Server) loadEbookChaptersCache(enid string) []EbookChapter {
	if enid == "" {
		return nil
	}
	if payload, _, _, ok, err := s.db.GetEntityCache("ebook_info", enid); err == nil && ok && strings.TrimSpace(payload) != "" {
		var info EbookInfo
		if json.Unmarshal([]byte(payload), &info) == nil && len(info.Chapters) > 0 {
			return sanitizePrefetchChapters(info.Chapters)
		}
	}
	raw, err := s.db.GetSetting(ebookChaptersSettingPrefix + enid)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	var meta cachedEbookChaptersMeta
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		return nil
	}
	return sanitizePrefetchChapters(meta.Chapters)
}

// inspectChapterChunkChain 沿着 idx=0 -> nextIndex 链检查某章缓存完整度：
// - done == true 表示该章从 0 到 IsEnd 已完整闭环，可 0ms 整章跳过；
// - done == false 时返回首个缺失的 nextUncachedIdx，此前已落盘的分片 0 次网络请求跳过。
func inspectChapterChunkChain(byIdx map[int]db.EbookChunkMeta) (done bool, nextUncachedIdx int) {
	if len(byIdx) == 0 {
		return false, 0
	}
	cursor := 0
	visited := make(map[int]bool, len(byIdx)+1)
	for {
		if visited[cursor] {
			return false, cursor
		}
		visited[cursor] = true
		m, ok := byIdx[cursor]
		if !ok {
			return false, cursor
		}
		if m.IsEnd || m.PageCount == 0 {
			return true, m.NextIndex
		}
		next := m.NextIndex
		if next <= cursor {
			next = cursor + m.PageCount
		}
		if next <= cursor {
			return true, cursor
		}
		cursor = next
	}
}

func groupChunkMetasByChapter(metas []db.EbookChunkMeta) (map[string]map[int]db.EbookChunkMeta, int) {
	byChapter := make(map[string]map[int]db.EbookChunkMeta)
	totalPages := 0
	for _, m := range metas {
		chMap := byChapter[m.ChapterID]
		if chMap == nil {
			chMap = make(map[int]db.EbookChunkMeta)
			byChapter[m.ChapterID] = chMap
		}
		chMap[m.Index] = m
		totalPages += m.PageCount
	}
	return byChapter, totalPages
}

// fetchAndCacheEbookChunk 拉取并落盘单个电子书分片（自带 SQLite 快路与同键 singleflight 防重）。
func (s *Server) fetchAndCacheEbookChunk(enid, chapterID string, index int, layout EbookLayout, layoutKey string) (*EbookChunk, bool, error) {
	return s.fetchAndCacheEbookChunkWithOpts(enid, chapterID, index, layout, layoutKey, false)
}

func (s *Server) fetchAndCacheEbookChunkWithOpts(enid, chapterID string, index int, layout EbookLayout, layoutKey string, forceRefresh bool) (*EbookChunk, bool, error) {
	minPageW := float64(layout.Width)
	if !forceRefresh {
		if cachedJSON, ok, err := s.db.GetEbookChunk(enid, chapterID, index, layoutKey); err == nil && ok && cachedJSON != "" {
			var chunk EbookChunk
			if json.Unmarshal([]byte(cachedJSON), &chunk) == nil {
				if chunk.Pages == nil {
					chunk.Pages = []EbookPage{}
				}
				clampEbookPagesMinWidth(chunk.Pages, minPageW)
				if len(chunk.Pages) == 0 {
					chunk.IsEnd = true
				}
				if chunk.NextIndex <= index {
					chunk.NextIndex = index + len(chunk.Pages)
				}
				return &chunk, true, nil
			}
		}
	}

	if s.backend == nil {
		return nil, false, ErrNotLoggedIn
	}

	sfKey := fmt.Sprintf("%s|%s|%d|%s|r=%t", enid, chapterID, index, layoutKey, forceRefresh)
	s.prefetch.flightMu.Lock()
	if existing, ok := s.prefetch.inFlight[sfKey]; ok {
		s.prefetch.flightMu.Unlock()
		<-existing.done
		if existing.err != nil {
			return nil, false, existing.err
		}
		// 返回深拷贝切片以免并发修改
		cp := *existing.chunk
		if existing.chunk.Pages != nil {
			cp.Pages = append([]EbookPage(nil), existing.chunk.Pages...)
		}
		return &cp, false, nil
	}
	call := &chunkFlightCall{done: make(chan struct{})}
	s.prefetch.inFlight[sfKey] = call
	s.prefetch.flightMu.Unlock()

	defer func() {
		s.prefetch.flightMu.Lock()
		delete(s.prefetch.inFlight, sfKey)
		s.prefetch.flightMu.Unlock()
		close(call.done)
	}()

	// 进锁后二次检查 SQLite，避免刚落盘的竞态重拉
	if !forceRefresh {
		if cachedJSON, ok, err := s.db.GetEbookChunk(enid, chapterID, index, layoutKey); err == nil && ok && cachedJSON != "" {
			var chunk EbookChunk
			if json.Unmarshal([]byte(cachedJSON), &chunk) == nil {
				if chunk.Pages == nil {
					chunk.Pages = []EbookPage{}
				}
				clampEbookPagesMinWidth(chunk.Pages, minPageW)
				if len(chunk.Pages) == 0 {
					chunk.IsEnd = true
				}
				if chunk.NextIndex <= index {
					chunk.NextIndex = index + len(chunk.Pages)
				}
				call.chunk = &chunk
				return &chunk, true, nil
			}
		}
	}

	chunk, err := s.backend.EbookPages(enid, chapterID, index, layout)
	if err != nil {
		call.err = err
		return nil, false, err
	}
	if chunk.Pages == nil {
		chunk.Pages = []EbookPage{}
	}
	clampEbookPagesMinWidth(chunk.Pages, minPageW)
	if len(chunk.Pages) == 0 {
		chunk.IsEnd = true
	}
	if chunk.NextIndex <= index {
		chunk.NextIndex = index + len(chunk.Pages)
	}
	if b, err := json.Marshal(chunk); err == nil {
		_ = s.db.PutEbookChunk(enid, chapterID, index, layoutKey, string(b))
	}
	call.chunk = chunk
	return chunk, false, nil
}

func friendlyPrefetchPauseReason(err error) string {
	if ue, ok := asUpstreamError(err); ok {
		switch ue.Kind {
		case "unauthorized":
			return nz(ue.Msg, "登录态已失效，后台缓存已暂停")
		case "forbidden":
			return nz(ue.Msg, "当前账号无阅读权限或触发风控保护，后台缓存已暂停")
		case "captcha":
			return nz(ue.Msg, "触发安全验证，请先在得到网页端完成验证")
		case "rate_limited":
			return nz(ue.Msg, "请求触发频率限制，后台缓存已自动暂停保护账号")
		default:
			return nz(ue.Msg, "上游接口暂时不可用，后台缓存已暂停")
		}
	}
	return "网络或上游异常，后台缓存已暂停"
}

func (s *Server) buildEbookPrefetchStatus(enid, layoutKey string, chaptersHint []EbookChapter) EbookPrefetchStatus {
	st := EbookPrefetchStatus{
		Enid:           enid,
		LayoutKey:      layoutKey,
		Status:         "idle",
		DoneChapterIDs: []string{},
	}

	var (
		jobChapters []EbookChapter
		jobStatus   string
		jobCurIdx   int
		jobErr      string
		hasMatchJob bool
	)
	s.prefetch.mu.Lock()
	if jb := s.prefetch.active; jb != nil && jb.enid == enid {
		if len(jb.chapters) > 0 {
			jobChapters = append([]EbookChapter(nil), jb.chapters...)
		}
		if jb.layoutKey == layoutKey {
			hasMatchJob = true
			jobStatus = jb.status
			jobCurIdx = jb.currentIdx
			jobErr = jb.errMsg
		}
	}
	s.prefetch.mu.Unlock()

	chapters := sanitizePrefetchChapters(chaptersHint)
	if len(chapters) == 0 {
		chapters = jobChapters
	}
	if len(chapters) == 0 {
		chapters = s.loadEbookChaptersCache(enid)
	}

	metas, _ := s.db.ListEbookChunkMetas(enid, layoutKey)
	byChapter, totalPages := groupChunkMetasByChapter(metas)
	st.CachedPages = totalPages

	if len(chapters) > 0 {
		st.TotalChapters = len(chapters)
		for _, ch := range chapters {
			if done, _ := inspectChapterChunkChain(byChapter[ch.ChapterID]); done {
				st.DoneChapterIDs = append(st.DoneChapterIDs, ch.ChapterID)
			}
		}
	} else {
		for cid, chMap := range byChapter {
			if done, _ := inspectChapterChunkChain(chMap); done {
				st.DoneChapterIDs = append(st.DoneChapterIDs, cid)
			}
		}
		if p, err := s.db.GetProduct(enid); err == nil && p.TotalCount > 0 {
			st.TotalChapters = p.TotalCount
		}
	}
	st.CachedChapters = len(st.DoneChapterIDs)

	if st.TotalChapters > 0 && st.CachedChapters >= st.TotalChapters {
		st.Status = "done"
		st.CurrentChapterIndex = jobCurIdx
		return st
	}
	if hasMatchJob {
		st.Status = nz(jobStatus, "running")
		st.CurrentChapterIndex = jobCurIdx
		st.Error = jobErr
	}
	return st
}

// pickNextUncachedTarget 按 K -> K+1..N-1 -> 0..K-1 环形顺序挑选下一个尚未完整缓存的 (chapterIndex, chapterID, chunkIndex)。
func (s *Server) pickNextUncachedTarget(enid, layoutKey string, chapters []EbookChapter, anchorIdx int) (chapterIdx int, chapterID string, chunkIdx int, found bool) {
	n := len(chapters)
	if n == 0 {
		return 0, "", 0, false
	}
	if anchorIdx < 0 || anchorIdx >= n {
		anchorIdx = 0
	}
	metas, err := s.db.ListEbookChunkMetas(enid, layoutKey)
	if err != nil {
		return 0, "", 0, false
	}
	byChapter, _ := groupChunkMetasByChapter(metas)
	for offset := 0; offset < n; offset++ {
		ci := (anchorIdx + offset) % n
		ch := chapters[ci]
		done, nextIdx := inspectChapterChunkChain(byChapter[ch.ChapterID])
		if !done {
			return ci, ch.ChapterID, nextIdx, true
		}
	}
	return 0, "", 0, false
}

func (s *Server) runEbookPrefetchJob(job *prefetchJob) {
	defer s.prefetch.wg.Done()

	for {
		if job.ctx.Err() != nil {
			return
		}

		s.prefetch.mu.Lock()
		if s.prefetch.closed || s.prefetch.active != job {
			s.prefetch.mu.Unlock()
			return
		}
		anchor := job.anchorIdx
		chapters := append([]EbookChapter(nil), job.chapters...)
		s.prefetch.mu.Unlock()

		ci, cid, nextChunkIdx, found := s.pickNextUncachedTarget(job.enid, job.layoutKey, chapters, anchor)
		if !found {
			s.prefetch.mu.Lock()
			if s.prefetch.active == job {
				job.status = "done"
				job.errMsg = ""
			}
			s.prefetch.mu.Unlock()
			return
		}

		s.prefetch.mu.Lock()
		if s.prefetch.active == job {
			job.currentIdx = ci
		}
		s.prefetch.mu.Unlock()

		// 礼让前台阅读请求并等待下一个 0.2 req/s 令牌槽位（期间不提前预占令牌，可随时 0ms 响应取消）
		if err := s.prefetch.waitForegroundAndRateSlot(job.ctx, s.backend); err != nil {
			return
		}

		// 唤醒后重新读取最新 anchorIdx 与 SQLite 缓存（若等待期间用户切章或前台已顺手拉完该分片，立即重定向/跳过）
		s.prefetch.mu.Lock()
		if s.prefetch.closed || s.prefetch.active != job {
			s.prefetch.mu.Unlock()
			return
		}
		anchor = job.anchorIdx
		chapters = append([]EbookChapter(nil), job.chapters...)
		s.prefetch.mu.Unlock()

		ci, cid, nextChunkIdx, found = s.pickNextUncachedTarget(job.enid, job.layoutKey, chapters, anchor)
		if !found {
			s.prefetch.mu.Lock()
			if s.prefetch.active == job {
				job.status = "done"
				job.errMsg = ""
			}
			s.prefetch.mu.Unlock()
			return
		}

		s.prefetch.mu.Lock()
		if s.prefetch.active == job {
			job.currentIdx = ci
		}
		s.prefetch.mu.Unlock()

		_, _, err := s.fetchAndCacheEbookChunk(job.enid, cid, nextChunkIdx, job.layout, job.layoutKey)
		if err != nil {
			if job.ctx.Err() != nil {
				return
			}
			// 风控与异常熔断保护：遇到 401/403/429/496 或上游失败立即优雅暂停，绝不死循环刷接口
			reason := friendlyPrefetchPauseReason(err)
			s.prefetch.mu.Lock()
			if s.prefetch.active == job {
				job.status = "paused"
				job.errMsg = reason
			}
			s.prefetch.mu.Unlock()
			return
		}
	}
}

// POST /api/ebook/{enid}/prefetch
func (s *Server) handleStartEbookPrefetch(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少电子书 enid")
		return
	}
	var req struct {
		StartChapterIndex int            `json:"startChapterIndex"`
		W                 int            `json:"w"`
		H                 int            `json:"h"`
		FS                int            `json:"fs"`
		FL                float64        `json:"fl"`
		FF                string         `json:"ff"`
		Chapters          []EbookChapter `json:"chapters"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的电子书预取请求")
		return
	}

	layout, layoutKey := normalizeEbookLayout(req.W, req.H, req.FS, req.FL, req.FF)
	chapters := sanitizePrefetchChapters(req.Chapters)
	if len(chapters) == 0 {
		chapters = s.loadEbookChaptersCache(enid)
	}
	if len(chapters) == 0 {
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
		chapters = sanitizePrefetchChapters(info.Chapters)
		if rawInfo, mErr := json.Marshal(info); mErr == nil {
			_ = s.db.PutEntityCache("ebook_info", enid, string(rawInfo), s.authStateInt())
		}
		s.upsertEbookProductMeta(enid, info.Title, info.Author, "", info.Cover, len(chapters))
	}
	if len(chapters) > 0 {
		s.saveEbookChaptersCache(enid, chapters)
	}
	if len(chapters) == 0 {
		writeOK(w, EbookPrefetchStatus{
			Enid:           enid,
			LayoutKey:      layoutKey,
			Status:         "done",
			DoneChapterIDs: []string{},
		})
		return
	}

	startIdx := req.StartChapterIndex
	if startIdx < 0 || startIdx >= len(chapters) {
		startIdx = 0
	}

	// 若当前版式已 100% 完整缓存，直接返回 done（同时若后台还在跑其他书/旧版式，顺手取消旧任务）
	if _, _, _, hasUncached := s.pickNextUncachedTarget(enid, layoutKey, chapters, startIdx); !hasUncached {
		var oldCancel context.CancelFunc
		s.prefetch.mu.Lock()
		if s.prefetch.active != nil && (s.prefetch.active.enid != enid || s.prefetch.active.layoutKey != layoutKey) {
			oldCancel = s.prefetch.active.cancel
			s.prefetch.active = nil
		}
		s.prefetch.mu.Unlock()
		if oldCancel != nil {
			oldCancel()
		}
		st := s.buildEbookPrefetchStatus(enid, layoutKey, chapters)
		st.Status = "done"
		st.CurrentChapterIndex = startIdx
		writeOK(w, st)
		return
	}

	if s.backend == nil {
		s.writeBackendErr(w, ErrNotLoggedIn)
		return
	}

	var oldCancel context.CancelFunc
	s.prefetch.mu.Lock()
	if s.prefetch.closed {
		s.prefetch.mu.Unlock()
		writeOK(w, s.buildEbookPrefetchStatus(enid, layoutKey, chapters))
		return
	}
	if cur := s.prefetch.active; cur != nil && cur.enid == enid && cur.layoutKey == layoutKey && cur.status == "running" {
		// 同一本书、同一版式下用户切章：平滑将环形预取游标重定向到新章节
		cur.anchorIdx = startIdx
		cur.currentIdx = startIdx
		cur.chapters = chapters
		s.prefetch.mu.Unlock()
		writeOK(w, s.buildEbookPrefetchStatus(enid, layoutKey, chapters))
		return
	}

	if s.prefetch.active != nil {
		oldCancel = s.prefetch.active.cancel
		s.prefetch.active = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &prefetchJob{
		enid:       enid,
		layout:     layout,
		layoutKey:  layoutKey,
		chapters:   chapters,
		anchorIdx:  startIdx,
		currentIdx: startIdx,
		status:     "running",
		ctx:        ctx,
		cancel:     cancel,
	}
	s.prefetch.active = job
	s.prefetch.wg.Add(1)
	go s.runEbookPrefetchJob(job)
	s.prefetch.mu.Unlock()

	if oldCancel != nil {
		oldCancel()
	}

	writeOK(w, s.buildEbookPrefetchStatus(enid, layoutKey, chapters))
}

// GET /api/ebook/{enid}/prefetch?w=&h=&fs=&fl=&ff=
func (s *Server) handleGetEbookPrefetch(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少电子书 enid")
		return
	}
	_, layoutKey := parseEbookLayoutFromQuery(r)
	writeOK(w, s.buildEbookPrefetchStatus(enid, layoutKey, nil))
}

// DELETE /api/ebook/{enid}/prefetch
func (s *Server) handleStopEbookPrefetch(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少电子书 enid")
		return
	}
	writeOK(w, map[string]any{"stopped": s.stopEbookPrefetch(enid)})
}

func (s *Server) stopEbookPrefetch(enid string) bool {
	var cancel context.CancelFunc
	stopped := false
	s.prefetch.mu.Lock()
	if jb := s.prefetch.active; jb != nil && (jb.enid == enid || enid == "*") {
		cancel = jb.cancel
		s.prefetch.active = nil
		stopped = true
	}
	s.prefetch.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return stopped
}

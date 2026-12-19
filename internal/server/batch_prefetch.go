package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"dedao-learn/internal/db"
)

const defaultBatchPrefetchInterval = 1800 * time.Millisecond

// BatchPrefetchItem 批量建库队列中的单门课程状态。
type BatchPrefetchItem struct {
	Enid          string `json:"enid"`
	Title         string `json:"title"`
	Kind          string `json:"kind"`
	Status        string `json:"status"` // "queued" | "running" | "done" | "skipped" | "paused"
	CachedLessons int    `json:"cachedLessons"`
	TotalLessons  int    `json:"totalLessons"`
	Error         string `json:"error,omitempty"`
}

// BatchPrefetchStatus 核心书房批量低速建库队列整体状态。
type BatchPrefetchStatus struct {
	Status        string              `json:"status"` // "idle" | "running" | "done" | "paused"
	CurrentEnid   string              `json:"currentEnid"`
	DoneProducts  int                 `json:"doneProducts"`
	TotalProducts int                 `json:"totalProducts"`
	CachedLessons int                 `json:"cachedLessons"`
	TotalLessons  int                 `json:"totalLessons"`
	Items         []BatchPrefetchItem `json:"items"`
	Error         string              `json:"error,omitempty"`
}

type batchPrefetchRun struct {
	ctx    context.Context
	cancel context.CancelFunc
}

type batchPrefetchManager struct {
	mu          sync.Mutex
	closed      bool
	interval    time.Duration
	lastFetchAt time.Time
	status      string
	currentEnid string
	errMsg      string
	items       []*BatchPrefetchItem
	run         *batchPrefetchRun
	wg          sync.WaitGroup
}

func newBatchPrefetchManager() *batchPrefetchManager {
	return &batchPrefetchManager{
		interval: defaultBatchPrefetchInterval,
		status:   "idle",
	}
}

// SetBatchPrefetchIntervalForTest 仅供测试注入批量建库的请求间隔（生产环境固定 1.8s）。
func (s *Server) SetBatchPrefetchIntervalForTest(d time.Duration) {
	if s.batchPrefetch == nil {
		return
	}
	s.batchPrefetch.mu.Lock()
	s.batchPrefetch.interval = d
	s.batchPrefetch.mu.Unlock()
}

// Close 取消正在运行的批量建库任务并等待后台 goroutine 退出。
func (m *batchPrefetchManager) Close() {
	m.mu.Lock()
	m.closed = true
	var cancel context.CancelFunc
	if m.run != nil {
		cancel = m.run.cancel
		m.run = nil
	}
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.wg.Wait()
}

// foregroundSnapshot 只读获取课程预取管理器记录的前台在途请求与最近一次后台抓取时间。
func (m *coursePrefetchManager) foregroundSnapshot() (busy bool, idleCh chan struct{}, lastFetch time.Time) {
	if m == nil {
		return false, nil, time.Time{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fgInFlight > 0, m.fgIdleCh, m.lastFetchAt
}

// waitTurn 礼让前台请求，并保证距上一次（批量或课程后台）网络请求至少 interval。
func (s *Server) waitBatchPrefetchTurn(ctx context.Context) error {
	m := s.batchPrefetch
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		m.mu.Lock()
		closed := m.closed
		interval := m.interval
		last := m.lastFetchAt
		m.mu.Unlock()
		if closed {
			return context.Canceled
		}

		busy, idleCh, cpLast := s.coursePrefetch.foregroundSnapshot()
		if busy && idleCh != nil {
			select {
			case <-idleCh:
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if cpLast.After(last) {
			last = cpLast
		}
		if interval > 0 && !last.IsZero() {
			if wait := interval - time.Since(last); wait > 0 {
				timer := time.NewTimer(wait)
				select {
				case <-timer.C:
					continue // 间隔到达后重新校验是否有前台请求插入
				case <-ctx.Done():
					timer.Stop()
					return ctx.Err()
				}
			}
		}
		return nil
	}
}

func (m *batchPrefetchManager) markFetchDone() {
	m.mu.Lock()
	m.lastFetchAt = time.Now()
	m.mu.Unlock()
}

func (m *batchPrefetchManager) snapshot() BatchPrefetchStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := BatchPrefetchStatus{
		Status:      m.status,
		CurrentEnid: m.currentEnid,
		Items:       make([]BatchPrefetchItem, 0, len(m.items)),
		Error:       m.errMsg,
	}
	for _, it := range m.items {
		st.Items = append(st.Items, *it)
		if it.Status == "done" || it.Status == "skipped" {
			st.DoneProducts++
		}
		st.CachedLessons += it.CachedLessons
		st.TotalLessons += it.TotalLessons
	}
	st.TotalProducts = len(m.items)
	if st.Status == "" {
		st.Status = "idle"
	}
	return st
}

// update 在持锁状态下修改条目/整体状态；run 已被替换（DELETE/Close）时丢弃写入。
func (m *batchPrefetchManager) update(run *batchPrefetchRun, fn func()) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.run != run {
		return false
	}
	fn()
	return true
}

func countCachedArticles(articles []db.ArticleRow) int {
	n := 0
	for _, a := range articles {
		if a.IsContentCached() {
			n++
		}
	}
	return n
}

func (s *Server) registerBatchPrefetchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/library/batch-prefetch", s.accountHandler(s.handleStartBatchPrefetch, false))
	mux.HandleFunc("GET /api/library/batch-prefetch", s.handleGetBatchPrefetch)
	mux.HandleFunc("DELETE /api/library/batch-prefetch", s.handleStopBatchPrefetch)
}

// POST /api/library/batch-prefetch
func (s *Server) handleStartBatchPrefetch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProductEnids []string `json:"productEnids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的批量建库请求")
		return
	}
	seen := map[string]bool{}
	enids := make([]string, 0, len(req.ProductEnids))
	for _, e := range req.ProductEnids {
		e = strings.TrimSpace(e)
		if e == "" || seen[e] {
			continue
		}
		seen[e] = true
		enids = append(enids, e)
	}
	if len(enids) == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少待建库的课程 productEnids")
		return
	}
	if s.backend == nil {
		s.writeBackendErr(w, ErrNotLoggedIn)
		return
	}

	// 入队前（锁外）读取本地元数据，供状态展示
	newItems := make(map[string]*BatchPrefetchItem, len(enids))
	for _, e := range enids {
		it := &BatchPrefetchItem{Enid: e, Status: "queued"}
		if p, err := s.db.GetProduct(e); err == nil {
			it.Title, it.Kind = p.Title, p.Kind
			it.TotalLessons = p.PublishCount
		}
		if arts, err := s.db.ListProductArticles(e); err == nil && len(arts) > 0 {
			it.TotalLessons = max(len(arts), it.TotalLessons)
			it.CachedLessons = countCachedArticles(arts)
		}
		newItems[e] = it
	}

	m := s.batchPrefetch
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		writeOK(w, m.snapshot())
		return
	}
	existing := make(map[string]*BatchPrefetchItem, len(m.items))
	for _, it := range m.items {
		existing[it.Enid] = it
	}
	for _, e := range enids {
		if it, ok := existing[e]; ok {
			// 已结束（done/skipped/paused）的条目重新入队；排队中/运行中保持不变
			if it.Status != "queued" && it.Status != "running" {
				*it = *newItems[e]
			}
			continue
		}
		m.items = append(m.items, newItems[e])
	}
	if m.run == nil {
		ctx, cancel := context.WithCancel(context.Background())
		run := &batchPrefetchRun{ctx: ctx, cancel: cancel}
		m.run = run
		m.status = "running"
		m.errMsg = ""
		m.wg.Add(1)
		go s.runBatchPrefetch(run)
	}
	m.mu.Unlock()

	writeOK(w, m.snapshot())
}

// GET /api/library/batch-prefetch
func (s *Server) handleGetBatchPrefetch(w http.ResponseWriter, _ *http.Request) {
	writeOK(w, s.batchPrefetch.snapshot())
}

// DELETE /api/library/batch-prefetch
func (s *Server) handleStopBatchPrefetch(w http.ResponseWriter, _ *http.Request) {
	stopped := s.stopBatchPrefetch()
	writeOK(w, map[string]any{"stopped": stopped, "status": s.batchPrefetch.snapshot()})
}

func (s *Server) stopBatchPrefetch() bool {
	m := s.batchPrefetch
	m.mu.Lock()
	stopped := false
	var cancel context.CancelFunc
	if m.run != nil {
		cancel = m.run.cancel
		m.run = nil
		stopped = true
	}
	m.items = nil
	m.status = "idle"
	m.currentEnid = ""
	m.errMsg = ""
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return stopped
}

func (s *Server) runBatchPrefetch(run *batchPrefetchRun) {
	m := s.batchPrefetch
	defer m.wg.Done()
	defer run.cancel()

	for {
		if run.ctx.Err() != nil {
			return
		}
		var item *BatchPrefetchItem
		ok := m.update(run, func() {
			for _, it := range m.items {
				if it.Status == "queued" {
					item = it
					break
				}
			}
			if item == nil {
				m.status = "done"
				m.currentEnid = ""
				m.run = nil
				return
			}
			item.Status = "running"
			item.Error = ""
			m.currentEnid = item.Enid
		})
		if !ok || item == nil {
			return
		}
		if !s.batchPrefetchProduct(run, item) {
			return
		}
	}
}

// batchPrefetchProduct 处理单门课程；返回 false 表示整体任务应结束（取消或熔断暂停）。
func (s *Server) batchPrefetchProduct(run *batchPrefetchRun, item *BatchPrefetchItem) bool {
	m := s.batchPrefetch
	enid := item.Enid

	finish := func(status, errMsg string) bool {
		return m.update(run, func() {
			item.Status = status
			item.Error = errMsg
			m.currentEnid = ""
		})
	}
	pauseAll := func(reason string) {
		m.update(run, func() {
			item.Status = "paused"
			item.Error = reason
			m.status = "paused"
			m.errMsg = reason
			m.currentEnid = ""
			m.run = nil
		})
	}

	p, err := s.db.GetProduct(enid)
	if err != nil {
		return finish("skipped", "书房中未找到该课程，已跳过")
	}
	m.update(run, func() {
		item.Title, item.Kind = nz(p.Title, item.Title), nz(p.Kind, item.Kind)
	})
	if p.Kind == "ebook" {
		return finish("skipped", "电子书不参与课程批量建库")
	}
	if !p.InLibrary {
		return finish("skipped", "未购课程不参与批量建库")
	}

	articles, err := s.db.ListProductArticles(enid)
	if err != nil {
		pauseAll("读取本地课程目录失败")
		return false
	}
	retry, incomplete := s.catalogState(enid, &p, len(articles))
	if retry {
		if err := s.waitBatchPrefetchTurn(run.ctx); err != nil {
			return false
		}
		var fresh *db.Product
		var meta cachedCourseDetail
		fresh, meta, articles, err = s.fetchAndSaveCourse(enid, "", &p)
		m.markFetchDone()
		if err != nil {
			if run.ctx.Err() != nil {
				return false
			}
			reason := "未能核对最新目录，已保留本地文稿。" + friendlyPrefetchPauseReason(err)
			if isCoursePrefetchImmediateCircuitBreak(err) {
				pauseAll(reason)
				return false
			}
			return finish("skipped", reason)
		}
		p = *fresh
		incomplete = meta.Incomplete || p.PublishCount > len(articles)
	}
	cached := countCachedArticles(articles)
	m.update(run, func() {
		item.TotalLessons = max(len(articles), p.PublishCount)
		item.CachedLessons = cached
	})

	if incomplete {
		shouldContinue := false
		m.update(run, func() {
			// 多课队列中单门课目录不完整仅跳过该课，不连坐卡死其余正常课程；单课队列保留暂停提示。
			if len(m.items) > 1 {
				item.Status = "skipped"
				item.Error = incompleteCatalogMessage
				m.currentEnid = ""
				shouldContinue = true
				return
			}
			item.Status = "paused"
			item.Error = incompleteCatalogMessage
			m.status = "paused"
			m.errMsg = incompleteCatalogMessage
			m.currentEnid = ""
			m.run = nil
		})
		return shouldContinue
	}
	consecutiveForbidden := 0
	skippedLessons := 0
	var lastForbidden string
	for _, a := range articles {
		if run.ctx.Err() != nil {
			return false
		}
		if strings.TrimSpace(a.Enid) == "" || a.IsContentCached() {
			continue
		}
		if err := s.waitBatchPrefetchTurn(run.ctx); err != nil {
			return false
		}
		kind := nz(a.Kind, "course")
		// 等待期间前台可能已打开并缓存该讲：0 次网络请求直接跳过
		if fresh, err := s.db.GetArticle(kind, a.Enid); err == nil && fresh.IsContentCached() {
			cached++
			m.update(run, func() { item.CachedLessons = cached })
			continue
		}

		_, _, meta, err := s.fetchAndSaveLesson(kind, a.Enid)
		m.markFetchDone()
		if err != nil {
			if run.ctx.Err() != nil {
				return false
			}
			if isCoursePrefetchImmediateCircuitBreak(err) {
				pauseAll(friendlyPrefetchPauseReason(err))
				return false
			}
			consecutiveForbidden++
			skippedLessons++
			lastForbidden = friendlyPrefetchPauseReason(err)
			if consecutiveForbidden >= 2 {
				return finish("skipped", lastForbidden)
			}
			continue
		}
		if kind == "odob" && meta.IsSummaryFallback {
			consecutiveForbidden++
			skippedLessons++
			lastForbidden = "当前账号无完整听书文稿权限"
			if consecutiveForbidden >= 2 {
				return finish("skipped", lastForbidden)
			}
			continue
		}
		consecutiveForbidden = 0
		cached++
		m.update(run, func() { item.CachedLessons = cached })
	}

	if skippedLessons > 0 {
		return finish("done", fmt.Sprintf("%d 讲无权限已跳过", skippedLessons))
	}
	return finish("done", "")
}

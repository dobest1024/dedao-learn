package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"dedao-learn/internal/db"
)

const defaultCoursePrefetchInterval = 1800 * time.Millisecond

// CoursePrefetchStatus 课程/讲书合集后台静默全课缓存状态（CONTRACT §4）。
type CoursePrefetchStatus struct {
	Enid            string   `json:"enid"`
	Status          string   `json:"status"` // "idle" | "running" | "done" | "paused"
	CachedLessons   int      `json:"cachedLessons"`
	TotalLessons    int      `json:"totalLessons"`
	DoneLessonEnids []string `json:"doneLessonEnids"`
	Error           string   `json:"error,omitempty"`
	CatalogStale    bool     `json:"catalogStale,omitempty"`
}

type coursePrefetchJob struct {
	enid    string
	status  string // "running" | "done" | "paused"
	errMsg  string
	skipped map[string]bool
	ctx     context.Context
	cancel  context.CancelFunc
}

type coursePrefetchManager struct {
	mu          sync.Mutex
	closed      bool
	interval    time.Duration
	lastFetchAt time.Time
	fgInFlight  int
	fgIdleCh    chan struct{}
	active      *coursePrefetchJob
	wg          sync.WaitGroup
}

func newCoursePrefetchManager() *coursePrefetchManager {
	idle := make(chan struct{})
	close(idle)
	return &coursePrefetchManager{
		interval: defaultCoursePrefetchInterval,
		fgIdleCh: idle,
	}
}

// SetCoursePrefetchIntervalForTest 仅供测试注入课程后台预取单讲间隔（生产环境固定 1.8s）。
func (s *Server) SetCoursePrefetchIntervalForTest(d time.Duration) {
	if s.coursePrefetch == nil {
		return
	}
	s.coursePrefetch.mu.Lock()
	s.coursePrefetch.interval = d
	s.coursePrefetch.mu.Unlock()
}

func (m *coursePrefetchManager) Close() {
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

func (m *coursePrefetchManager) beginForeground() {
	m.mu.Lock()
	if m.fgInFlight == 0 {
		m.fgIdleCh = make(chan struct{})
	}
	m.fgInFlight++
	m.mu.Unlock()
}

func (m *coursePrefetchManager) endForeground() {
	m.mu.Lock()
	m.fgInFlight--
	if m.fgInFlight <= 0 {
		m.fgInFlight = 0
		close(m.fgIdleCh)
	}
	m.mu.Unlock()
}

func (m *coursePrefetchManager) markFetchDone() {
	m.mu.Lock()
	m.lastFetchAt = time.Now()
	m.mu.Unlock()
}

func (m *coursePrefetchManager) waitForegroundAndInterval(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		m.mu.Lock()
		closed := m.closed
		fg := m.fgInFlight
		idleCh := m.fgIdleCh
		interval := m.interval
		last := m.lastFetchAt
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
		if interval > 0 && !last.IsZero() {
			wait := interval - time.Since(last)
			if wait > 0 {
				timer := time.NewTimer(wait)
				select {
				case <-timer.C:
					// 间隔到达后重新校验是否有前台请求插入
					continue
				case <-ctx.Done():
					timer.Stop()
					return ctx.Err()
				}
			}
		}
		return nil
	}
}

func (s *Server) pickNextUncachedCourseLesson(enid string, skipped map[string]bool) (db.ArticleRow, bool) {
	articles, err := s.db.ListProductArticles(enid)
	if err != nil || len(articles) == 0 {
		return db.ArticleRow{}, false
	}
	for _, a := range articles {
		if strings.TrimSpace(a.Enid) == "" {
			continue
		}
		if skipped != nil && skipped[a.Enid] {
			continue
		}
		if !a.IsContentCached() {
			return a, true
		}
	}
	return db.ArticleRow{}, false
}

// 课程页、单课缓存与批量建库使用相同的目录新鲜度规则。
// 冷却期只限制上游请求，不代表已核实完整目录。
func (s *Server) catalogState(enid string, p *db.Product, count int) (retry, incomplete bool) {
	if p == nil {
		return true, true
	}
	raw, syncedAt, err := s.db.CourseJSONWithSyncTime(enid)
	var meta cachedCourseDetail
	if err != nil || json.Unmarshal([]byte(raw), &meta) != nil {
		return true, true
	}
	incomplete = meta.Incomplete || p.PublishCount > count
	retry = isCourseCatalogStale(s.db.Now(), p, count, syncedAt, meta.Incomplete)
	return retry || (count == 0 && !incomplete), incomplete
}

const incompleteCatalogMessage = "课程目录不完整，已保留本地文稿，请稍后重试"

func (s *Server) buildCoursePrefetchStatus(enid string) CoursePrefetchStatus {
	var (
		hasMatchJob bool
		jobStatus   string
		jobErr      string
	)
	s.coursePrefetch.mu.Lock()
	if jb := s.coursePrefetch.active; jb != nil && jb.enid == enid {
		hasMatchJob = true
		jobStatus = jb.status
		jobErr = jb.errMsg
	}
	s.coursePrefetch.mu.Unlock()

	articles, _ := s.db.ListProductArticles(enid)
	done := make([]string, 0, len(articles))
	for _, a := range articles {
		if a.IsContentCached() {
			done = append(done, a.Enid)
		}
	}
	total := len(articles)
	p, err := s.db.GetProduct(enid)
	retry, incomplete := s.catalogState(enid, &p, total)
	stale := err != nil || retry || incomplete
	total = max(total, p.PublishCount)
	if total == 0 {
		total = nzInt(p.PublishCount, p.TotalCount)
	}

	st := CoursePrefetchStatus{
		CatalogStale:    stale,
		Enid:            enid,
		Status:          "idle",
		CachedLessons:   len(done),
		TotalLessons:    total,
		DoneLessonEnids: done,
	}
	if !stale && st.TotalLessons > 0 && st.CachedLessons >= st.TotalLessons {
		st.Status = "done"
		return st
	}
	if hasMatchJob && jobStatus != "done" {
		st.Status = nz(jobStatus, "running")
		st.Error = jobErr
	}
	return st
}

func isCoursePrefetchImmediateCircuitBreak(err error) bool {
	ue, ok := asUpstreamError(err)
	if !ok {
		return true
	}
	switch ue.Kind {
	case "unauthorized", "rate_limited", "captcha":
		return true
	case "forbidden":
		if strings.Contains(ue.Msg, "频率") || strings.Contains(ue.Msg, "风控") {
			return true
		}
		return false
	default:
		if ue.Code == 401 || ue.Code == 429 || ue.Code == 496 {
			return true
		}
		return true
	}
}

func (s *Server) runCoursePrefetchJob(job *coursePrefetchJob) {
	defer s.coursePrefetch.wg.Done()
	defer job.cancel()

	consecutiveForbidden := 0
	for {
		if job.ctx.Err() != nil {
			return
		}

		s.coursePrefetch.mu.Lock()
		if s.coursePrefetch.closed || s.coursePrefetch.active != job {
			s.coursePrefetch.mu.Unlock()
			return
		}
		skippedSnap := make(map[string]bool, len(job.skipped))
		for k, v := range job.skipped {
			skippedSnap[k] = v
		}
		s.coursePrefetch.mu.Unlock()

		target, found := s.pickNextUncachedCourseLesson(job.enid, skippedSnap)
		if !found {
			s.coursePrefetch.mu.Lock()
			if s.coursePrefetch.active == job {
				if len(job.skipped) > 0 {
					job.status = "paused"
					if job.errMsg == "" {
						job.errMsg = "部分付费讲次无权限，已跳过锁定单讲"
					}
				} else {
					job.status = "done"
					job.errMsg = ""
				}
			}
			s.coursePrefetch.mu.Unlock()
			return
		}

		// 礼让前台请求并遵守 1.8s 温和串行间隔
		if err := s.coursePrefetch.waitForegroundAndInterval(job.ctx); err != nil {
			return
		}

		// 唤醒后重新检查任务有效性与目标单讲（若等待期间用户已在前台点开该讲，0 次网络请求直接跳过）
		s.coursePrefetch.mu.Lock()
		if s.coursePrefetch.closed || s.coursePrefetch.active != job {
			s.coursePrefetch.mu.Unlock()
			return
		}
		skippedSnap = make(map[string]bool, len(job.skipped))
		for k, v := range job.skipped {
			skippedSnap[k] = v
		}
		s.coursePrefetch.mu.Unlock()

		target, found = s.pickNextUncachedCourseLesson(job.enid, skippedSnap)
		if !found {
			s.coursePrefetch.mu.Lock()
			if s.coursePrefetch.active == job {
				if len(job.skipped) > 0 {
					job.status = "paused"
					if job.errMsg == "" {
						job.errMsg = "部分付费讲次无权限，已跳过锁定单讲"
					}
				} else {
					job.status = "done"
					job.errMsg = ""
				}
			}
			s.coursePrefetch.mu.Unlock()
			return
		}

		_, _, meta, err := s.fetchAndSaveLesson(nz(target.Kind, "course"), target.Enid)
		s.coursePrefetch.markFetchDone()

		if err != nil {
			if job.ctx.Err() != nil {
				return
			}
			if isCoursePrefetchImmediateCircuitBreak(err) {
				reason := friendlyPrefetchPauseReason(err)
				s.coursePrefetch.mu.Lock()
				if s.coursePrefetch.active == job {
					job.status = "paused"
					job.errMsg = reason
				}
				s.coursePrefetch.mu.Unlock()
				return
			}
			// 单讲 forbidden（如免费试读课中的锁定付费单讲）：跳过该讲；若连续 2 讲 forbidden 立即熔断暂停
			consecutiveForbidden++
			reason := friendlyPrefetchPauseReason(err)
			s.coursePrefetch.mu.Lock()
			if s.coursePrefetch.active == job {
				job.skipped[target.Enid] = true
				if consecutiveForbidden >= 2 {
					job.status = "paused"
					job.errMsg = reason
					s.coursePrefetch.mu.Unlock()
					return
				}
			}
			s.coursePrefetch.mu.Unlock()
			continue
		}

		// 若讲书合集分集仅拿到公开摘要兜底（无完整文稿权限），同样计为无权限跳过，连续 2 讲自动熔断
		if target.Kind == "odob" && meta.IsSummaryFallback {
			consecutiveForbidden++
			s.coursePrefetch.mu.Lock()
			if s.coursePrefetch.active == job {
				job.skipped[target.Enid] = true
				if consecutiveForbidden >= 2 {
					job.status = "paused"
					job.errMsg = "当前账号无完整听书文稿权限，后台缓存已暂停"
					s.coursePrefetch.mu.Unlock()
					return
				}
			}
			s.coursePrefetch.mu.Unlock()
			continue
		}

		consecutiveForbidden = 0
	}
}

// POST /api/course/{enid}/prefetch
func (s *Server) handleStartCoursePrefetch(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少课程 enid")
		return
	}

	articles, err := s.db.ListProductArticles(enid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取本地课程目录失败")
		return
	}
	var cachedProd *db.Product
	if p, err := s.db.GetProduct(enid); err == nil {
		cachedProd = &p
	}
	retry, incomplete := s.catalogState(enid, cachedProd, len(articles))
	if retry {
		var fresh []db.ArticleRow
		var meta cachedCourseDetail
		cachedProd, meta, fresh, err = s.fetchAndSaveCourse(enid, "", cachedProd)
		if err != nil {
			if len(articles) > 0 {
				writeErr(w, http.StatusBadGateway, "upstream", "未能核对最新目录，已保留本地文稿。"+friendlyPrefetchPauseReason(err))
			} else {
				s.writeBackendErr(w, err)
			}
			return
		}
		articles = fresh
		incomplete = meta.Incomplete || cachedProd.PublishCount > len(fresh)
	}
	if incomplete {
		writeErr(w, http.StatusBadGateway, "upstream", incompleteCatalogMessage)
		return
	}
	if len(articles) == 0 {
		writeOK(w, CoursePrefetchStatus{
			Enid:            enid,
			Status:          "done",
			DoneLessonEnids: []string{},
		})
		return
	}

	if _, hasUncached := s.pickNextUncachedCourseLesson(enid, nil); !hasUncached {
		var oldCancel context.CancelFunc
		s.coursePrefetch.mu.Lock()
		if s.coursePrefetch.active != nil && s.coursePrefetch.active.enid != enid {
			oldCancel = s.coursePrefetch.active.cancel
			s.coursePrefetch.active = nil
		}
		s.coursePrefetch.mu.Unlock()
		if oldCancel != nil {
			oldCancel()
		}
		writeOK(w, s.buildCoursePrefetchStatus(enid))
		return
	}

	if s.backend == nil {
		s.writeBackendErr(w, ErrNotLoggedIn)
		return
	}

	var oldCancel context.CancelFunc
	s.coursePrefetch.mu.Lock()
	if s.coursePrefetch.closed {
		s.coursePrefetch.mu.Unlock()
		writeOK(w, s.buildCoursePrefetchStatus(enid))
		return
	}
	if cur := s.coursePrefetch.active; cur != nil && cur.enid == enid && cur.status == "running" {
		s.coursePrefetch.mu.Unlock()
		writeOK(w, s.buildCoursePrefetchStatus(enid))
		return
	}
	if s.coursePrefetch.active != nil {
		oldCancel = s.coursePrefetch.active.cancel
		s.coursePrefetch.active = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &coursePrefetchJob{
		enid:    enid,
		status:  "running",
		skipped: make(map[string]bool),
		ctx:     ctx,
		cancel:  cancel,
	}
	s.coursePrefetch.active = job
	s.coursePrefetch.wg.Add(1)
	go s.runCoursePrefetchJob(job)
	s.coursePrefetch.mu.Unlock()

	if oldCancel != nil {
		oldCancel()
	}

	writeOK(w, s.buildCoursePrefetchStatus(enid))
}

// GET /api/course/{enid}/prefetch
func (s *Server) handleGetCoursePrefetch(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少课程 enid")
		return
	}
	writeOK(w, s.buildCoursePrefetchStatus(enid))
}

// DELETE /api/course/{enid}/prefetch
func (s *Server) handleStopCoursePrefetch(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少课程 enid")
		return
	}
	writeOK(w, map[string]any{"stopped": s.stopCoursePrefetch(enid)})
}

func (s *Server) stopCoursePrefetch(enid string) bool {
	var cancel context.CancelFunc
	stopped := false
	s.coursePrefetch.mu.Lock()
	if jb := s.coursePrefetch.active; jb != nil && (jb.enid == enid || enid == "*") {
		cancel = jb.cancel
		s.coursePrefetch.active = nil
		stopped = true
	}
	s.coursePrefetch.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return stopped
}

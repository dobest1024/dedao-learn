package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"dedao-learn/internal/db"
)

// timedBatchBackend 在计数假上游基础上记录每次 Lesson 请求的时间点，用于校验低速间隔。
type timedBatchBackend struct {
	*countingCacheBackend
	tmu      sync.Mutex
	lessonAt []time.Time
}

func (b *timedBatchBackend) Lesson(kind, enid string) (*LessonBundle, error) {
	b.tmu.Lock()
	b.lessonAt = append(b.lessonAt, time.Now())
	b.tmu.Unlock()
	return b.countingCacheBackend.Lesson(kind, enid)
}

func (b *timedBatchBackend) lessonTimes() []time.Time {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	return append([]time.Time(nil), b.lessonAt...)
}

func newBatchTestServer(t *testing.T, interval time.Duration) (*Server, *timedBatchBackend, *httptest.Server) {
	t.Helper()
	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(media.Close)
	tb := &timedBatchBackend{countingCacheBackend: newCountingCacheBackend(media.URL)}
	srv, err := New(Config{
		DataDir:                      t.TempDir(),
		Backend:                      tb,
		AllowLoopbackUpstreamForTest: true,
		DisableMCP:                   true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	srv.SetBatchPrefetchIntervalForTest(interval)
	srv.SetCoursePrefetchIntervalForTest(interval)
	ts := httptest.NewServer(srv)
	t.Cleanup(func() {
		ts.Close()
		_ = srv.Close()
	})
	return srv, tb, ts
}

func seedLibraryCourse(t *testing.T, d *db.DB, enid, kind string) {
	t.Helper()
	if err := d.UpsertProduct(db.Product{Enid: enid, Category: "bauhinia", Kind: kind, Title: "课程 " + enid, TotalCount: 3, PublishCount: 3}); err != nil {
		t.Fatal(err)
	}
}

func waitBatchStatus(t *testing.T, baseURL string, want string, timeout time.Duration) map[string]any {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var data map[string]any
	for time.Now().Before(deadline) {
		code, out, _ := apiCall(t, baseURL, http.MethodGet, "/api/library/batch-prefetch", nil)
		if code != http.StatusOK {
			t.Fatalf("GET batch-prefetch: %d %+v", code, out)
		}
		data = out["data"].(map[string]any)
		if data["status"] == want {
			return data
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("batch prefetch did not reach status=%s, last=%+v", want, data)
	return nil
}

func batchItems(data map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, raw := range data["items"].([]any) {
		it := raw.(map[string]any)
		out[it["enid"].(string)] = it
	}
	return out
}

func TestBatchPrefetchCachesCoursesAndSkipsEbookAndUnowned(t *testing.T) {
	const interval = 25 * time.Millisecond
	srv, tb, ts := newBatchTestServer(t, interval)
	d := srv.DB()
	seedLibraryCourse(t, d, "prod_a", "course")
	seedLibraryCourse(t, d, "prod_b", "course")
	seedLibraryCourse(t, d, "prod_ebook", "ebook")
	if err := d.UpsertCatalogProduct(db.Product{Enid: "prod_unowned", Category: "bauhinia", Kind: "course", Title: "未购公开课"}); err != nil {
		t.Fatal(err)
	}

	code, _, _ := apiCall(t, ts.URL, http.MethodPost, "/api/library/batch-prefetch", map[string]any{"productEnids": []string{" ", ""}})
	if code != http.StatusBadRequest {
		t.Fatalf("empty productEnids should be 400, got %d", code)
	}

	code, out, _ := apiCall(t, ts.URL, http.MethodPost, "/api/library/batch-prefetch", map[string]any{
		"productEnids": []string{"prod_a", "prod_ebook", "prod_unowned", "prod_b", "prod_a"},
	})
	if code != http.StatusOK {
		t.Fatalf("start batch prefetch: %d %+v", code, out)
	}
	if n := len(out["data"].(map[string]any)["items"].([]any)); n != 4 {
		t.Fatalf("expected 4 deduped items, got %d", n)
	}

	data := waitBatchStatus(t, ts.URL, "done", 5*time.Second)
	items := batchItems(data)
	for _, e := range []string{"prod_a", "prod_b"} {
		it := items[e]
		if it["status"] != "done" || int(it["cachedLessons"].(float64)) != 3 || int(it["totalLessons"].(float64)) != 3 {
			t.Fatalf("%s expected done 3/3, got %+v", e, it)
		}
		for _, l := range []string{"_les_1", "_les_2", "_les_3"} {
			if h := tb.hits("lesson:course:" + e + l); h != 1 {
				t.Fatalf("%s%s expected exactly 1 upstream fetch, got %d", e, l, h)
			}
		}
	}
	for _, e := range []string{"prod_ebook", "prod_unowned"} {
		if items[e]["status"] != "skipped" {
			t.Fatalf("%s expected skipped, got %+v", e, items[e])
		}
		if tb.hits("course:"+e) != 0 || tb.hits("lesson:course:"+e+"_les_1") != 0 {
			t.Fatalf("%s must never hit upstream", e)
		}
	}
	if int(data["doneProducts"].(float64)) != 4 || int(data["totalProducts"].(float64)) != 4 || int(data["cachedLessons"].(float64)) != 6 || data["currentEnid"] != "" {
		t.Fatalf("unexpected aggregate status: %+v", data)
	}

	// 相邻两次 Lesson 请求间隔 ≥ 注入 interval
	times := tb.lessonTimes()
	if len(times) != 6 {
		t.Fatalf("expected 6 lesson fetches, got %d", len(times))
	}
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap < interval {
			t.Fatalf("lesson fetch gap #%d = %v < interval %v", i, gap, interval)
		}
	}

	// 已全部缓存的课程重新入队：0 次额外上游请求直接 done
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/library/batch-prefetch", map[string]any{"productEnids": []string{"prod_a"}})
	if code != http.StatusOK {
		t.Fatalf("re-enqueue: %d", code)
	}
	waitBatchStatus(t, ts.URL, "done", 3*time.Second)
	if len(tb.lessonTimes()) != 6 || tb.hits("course:prod_a") != 1 {
		t.Fatalf("re-enqueue of cached course must not hit upstream: lessons=%d course=%d", len(tb.lessonTimes()), tb.hits("course:prod_a"))
	}
}

func TestBatchPrefetchCircuitBreakAndForbiddenSkip(t *testing.T) {
	srv, tb, ts := newBatchTestServer(t, 5*time.Millisecond)
	d := srv.DB()
	for _, e := range []string{"prod_lock", "prod_ok", "prod_rl", "prod_after"} {
		seedLibraryCourse(t, d, e, "course")
	}
	tb.cntMu.Lock()
	tb.lessonErrByID["prod_lock_les_1"] = &UpstreamError{Kind: "forbidden", Code: 403, Msg: lockedLessonMsg}
	tb.lessonErrByID["prod_lock_les_2"] = &UpstreamError{Kind: "forbidden", Code: 403, Msg: lockedLessonMsg}
	tb.lessonErrByID["prod_rl_les_2"] = &UpstreamError{Kind: "rate_limited", Code: 429, Msg: "请求过于频繁"}
	tb.cntMu.Unlock()

	code, out, _ := apiCall(t, ts.URL, http.MethodPost, "/api/library/batch-prefetch", map[string]any{
		"productEnids": []string{"prod_lock", "prod_ok", "prod_rl", "prod_after"},
	})
	if code != http.StatusOK {
		t.Fatalf("start: %d %+v", code, out)
	}
	data := waitBatchStatus(t, ts.URL, "paused", 5*time.Second)
	items := batchItems(data)

	// 连续 2 讲 forbidden：跳过整门课（绝不抓第 3 讲），继续下一门
	if items["prod_lock"]["status"] != "skipped" || tb.hits("lesson:course:prod_lock_les_3") != 0 {
		t.Fatalf("prod_lock expected skipped w/o lesson 3: %+v hits3=%d", items["prod_lock"], tb.hits("lesson:course:prod_lock_les_3"))
	}
	if items["prod_ok"]["status"] != "done" || int(items["prod_ok"]["cachedLessons"].(float64)) != 3 {
		t.Fatalf("prod_ok expected done: %+v", items["prod_ok"])
	}
	// rate_limited：立即整体熔断暂停
	if items["prod_rl"]["status"] != "paused" || tb.hits("lesson:course:prod_rl_les_3") != 0 {
		t.Fatalf("prod_rl expected paused w/o lesson 3: %+v", items["prod_rl"])
	}
	if e, _ := data["error"].(string); e == "" {
		t.Fatalf("paused status must carry friendly reason: %+v", data)
	}
	if items["prod_after"]["status"] != "queued" || tb.hits("course:prod_after") != 0 {
		t.Fatalf("prod_after must stay queued with 0 requests: %+v", items["prod_after"])
	}
}

func TestBatchPrefetchStopAndCloseClean(t *testing.T) {
	srv, tb, ts := newBatchTestServer(t, 80*time.Millisecond)
	d := srv.DB()
	for _, e := range []string{"prod_x", "prod_y", "prod_z"} {
		seedLibraryCourse(t, d, e, "course")
	}
	tb.cntMu.Lock()
	tb.lessonDelay = 80 * time.Millisecond
	tb.cntMu.Unlock()

	code, _, _ := apiCall(t, ts.URL, http.MethodPost, "/api/library/batch-prefetch", map[string]any{"productEnids": []string{"prod_x", "prod_y"}})
	if code != http.StatusOK {
		t.Fatalf("start: %d", code)
	}
	time.Sleep(40 * time.Millisecond)
	code, out, _ := apiCall(t, ts.URL, http.MethodDelete, "/api/library/batch-prefetch", nil)
	if code != http.StatusOK {
		t.Fatalf("DELETE: %d %+v", code, out)
	}
	del := out["data"].(map[string]any)
	st := del["status"].(map[string]any)
	if del["stopped"] != true || st["status"] != "idle" || len(st["items"].([]any)) != 0 {
		t.Fatalf("unexpected stop response: %+v", del)
	}
	// 停止后不再继续抓 prod_y
	time.Sleep(250 * time.Millisecond)
	if tb.hits("course:prod_y") != 0 {
		t.Fatalf("stopped queue must not continue to prod_y")
	}

	// 再次启动后直接 Close()：后台 goroutine 必须干净退出
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/library/batch-prefetch", map[string]any{"productEnids": []string{"prod_z"}})
	if code != http.StatusOK {
		t.Fatalf("restart: %d", code)
	}
	time.Sleep(30 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		_ = srv.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("srv.Close() did not return; batch prefetch goroutine leaked")
	}
}

func TestBatchPrefetchRequiresLogin(t *testing.T) {
	srv, err := New(Config{DataDir: t.TempDir(), DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv)
	defer ts.Close()
	code, _, _ := apiCall(t, ts.URL, http.MethodPost, "/api/library/batch-prefetch", map[string]any{"productEnids": []string{"prod_a"}})
	if code == http.StatusOK {
		t.Fatalf("not logged in should fail, got %d", code)
	}
	code, out, _ := apiCall(t, ts.URL, http.MethodGet, "/api/library/batch-prefetch", nil)
	if code != http.StatusOK || out["data"].(map[string]any)["status"] != "idle" {
		t.Fatalf("GET idle status: %d %+v", code, out)
	}
}

func TestPrefetchRefreshesStaleCatalogBeforeCounting(t *testing.T) {
	for _, mode := range []string{"single", "batch"} {
		t.Run(mode, func(t *testing.T) {
			srv, b, ts := newBatchTestServer(t, time.Millisecond)
			const id = "serial"
			d := srv.DB()
			seedLibraryCourse(t, d, id, "course")
			if err := d.SaveLessonContent(db.ArticleRow{Kind: "course", ProductEnid: id, Enid: "serial_les_1", PlainText: "保留文稿"}, []db.Block{{Type: "paragraph", Text: "保留文稿"}}); err != nil {
				t.Fatal(err)
			}
			if err := d.SetCourseJSON(id, "{}"); err != nil {
				t.Fatal(err)
			}
			if err := d.SetCourseSyncedAt(id, d.Now().Add(-10*time.Minute).Unix()); err != nil {
				t.Fatal(err)
			}
			if mode == "batch" {
				code, _, _ := apiCall(t, ts.URL, "POST", "/api/library/batch-prefetch", map[string]any{"productEnids": []string{id}})
				if code != 200 {
					t.Fatal(code)
				}
				data := waitBatchStatus(t, ts.URL, "done", 3*time.Second)
				if data["cachedLessons"] != float64(3) {
					t.Fatal(data)
				}
			} else {
				code, _, _ := apiCall(t, ts.URL, "POST", "/api/course/serial/prefetch", nil)
				if code != 200 {
					t.Fatal(code)
				}
				deadline := time.Now().Add(3 * time.Second)
				for srv.buildCoursePrefetchStatus(id).Status != "done" && time.Now().Before(deadline) {
					time.Sleep(5 * time.Millisecond)
				}
			}
			if b.hits("course:serial") != 1 || len(b.lessonTimes()) != 2 {
				t.Fatalf("catalog calls=%d lesson calls=%d", b.hits("course:serial"), len(b.lessonTimes()))
			}
			if a, err := d.GetArticle("course", "serial_les_1"); err != nil || a.PlainText != "保留文稿" {
				t.Fatal("cached manuscript lost")
			}
		})
	}
}

func TestPrefetchOfflineCatalogDoesNotReportDone(t *testing.T) {
	b := newAutoRefreshMockBackend()
	s, err := New(Config{DataDir: t.TempDir(), Backend: b, DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ts := httptest.NewServer(s)
	defer ts.Close()
	seedLibraryCourse(t, s.db, "serial", "course")
	if err := s.db.SaveLessonContent(db.ArticleRow{Kind: "course", ProductEnid: "serial", Enid: "old"}, []db.Block{{Type: "paragraph", Text: "old"}}); err != nil {
		t.Fatal(err)
	}
	b.setCourseErr("serial", &UpstreamError{Kind: "upstream", Code: 502, Msg: "offline"})
	code, _, _ := apiCall(t, ts.URL, "POST", "/api/course/serial/prefetch", nil)
	if code == 200 {
		t.Error("single course silently reported success")
	}
	_, _, _ = apiCall(t, ts.URL, "POST", "/api/library/batch-prefetch", map[string]any{"productEnids": []string{"serial"}})
	data := waitBatchStatus(t, ts.URL, "paused", time.Second)
	if !strings.Contains(fmt.Sprint(data["error"]), "目录") {
		t.Fatalf("missing catalog warning: %v", data)
	}
	if a, err := s.db.GetArticle("course", "old"); err != nil || !a.IsContentCached() {
		t.Error("cached article lost")
	}
}

func TestBatchPrefetchIncompleteDoesNotBlockNextCourse(t *testing.T) {
	b := newAutoRefreshMockBackend()
	s, err := New(Config{DataDir: t.TempDir(), Backend: b, DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetBatchPrefetchIntervalForTest(time.Millisecond)
	s.SetCoursePrefetchIntervalForTest(time.Millisecond)

	seedLibraryCourse(t, s.db, "crs_partial", "course")
	seedLibraryCourse(t, s.db, "crs_good", "course")

	partialBundle := mkOngoingBundle("crs_partial", 1, false)
	partialBundle.Product.PublishCount = 3
	b.setCourse("crs_partial", partialBundle)

	goodBundle := mkOngoingBundle("crs_good", 2, true)
	b.setCourse("crs_good", goodBundle)

	ts := httptest.NewServer(s)
	defer ts.Close()

	code, _, _ := apiCall(t, ts.URL, http.MethodPost, "/api/library/batch-prefetch", map[string]any{
		"productEnids": []string{"crs_partial", "crs_good"},
	})
	if code != http.StatusOK {
		t.Fatalf("start batch prefetch: %d", code)
	}
	data := waitBatchStatus(t, ts.URL, "done", 3*time.Second)
	items := batchItems(data)
	if items["crs_partial"]["status"] != "skipped" || !strings.Contains(fmt.Sprint(items["crs_partial"]["error"]), "目录") {
		t.Fatalf("crs_partial expected skipped with catalog message, got %+v", items["crs_partial"])
	}
	if items["crs_good"]["status"] != "done" || int(items["crs_good"]["cachedLessons"].(float64)) != 2 {
		t.Fatalf("crs_good must finish caching without being blocked by crs_partial, got %+v", items["crs_good"])
	}
}

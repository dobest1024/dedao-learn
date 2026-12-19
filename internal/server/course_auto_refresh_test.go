package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"dedao-learn/internal/db"
)

type autoRefreshMockBackend struct {
	*fakeBackend

	mu           sync.Mutex
	courseHits   map[string]int
	productsHits map[string]int
	recentHits   int

	courses     map[string]*CourseBundle
	courseErr   map[string]error
	products    map[string][]db.Product
	productsErr error
	recent      []RecentEntry
	recentErr   error
}

func newAutoRefreshMockBackend() *autoRefreshMockBackend {
	fb := newFakeBackend("")
	fb.setActive(UserInfo{
		UIDHazy:  "u_auto_refresh",
		Nickname: "自动刷新读者",
		Avatar:   "https://pic.example.com/u.png",
	})
	return &autoRefreshMockBackend{
		fakeBackend:  fb,
		courseHits:   map[string]int{},
		productsHits: map[string]int{},
		courses:      map[string]*CourseBundle{},
		courseErr:    map[string]error{},
		products:     map[string][]db.Product{},
	}
}

func (b *autoRefreshMockBackend) setCourse(enid string, bundle *CourseBundle) {
	b.mu.Lock()
	b.courses[enid] = bundle
	b.mu.Unlock()
}

func (b *autoRefreshMockBackend) setCourseErr(enid string, err error) {
	b.mu.Lock()
	b.courseErr[enid] = err
	b.mu.Unlock()
}

func (b *autoRefreshMockBackend) getCourseHits(enid string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.courseHits[enid]
}

func (b *autoRefreshMockBackend) setProducts(cat string, list []db.Product) {
	b.mu.Lock()
	b.products[cat] = list
	b.mu.Unlock()
}

func (b *autoRefreshMockBackend) setProductsErr(err error) {
	b.mu.Lock()
	b.productsErr = err
	b.mu.Unlock()
}

func (b *autoRefreshMockBackend) getProductsHits(cat string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.productsHits[cat]
}

func (b *autoRefreshMockBackend) setRecent(list []RecentEntry) {
	b.mu.Lock()
	b.recent = list
	b.mu.Unlock()
}

func (b *autoRefreshMockBackend) setRecentErr(err error) {
	b.mu.Lock()
	b.recentErr = err
	b.mu.Unlock()
}

func (b *autoRefreshMockBackend) getRecentHits() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.recentHits
}

func (b *autoRefreshMockBackend) Course(enid string, _ *db.Product) (*CourseBundle, error) {
	b.mu.Lock()
	b.courseHits[enid]++
	err := b.courseErr[enid]
	bundle := b.courses[enid]
	b.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if bundle == nil {
		return nil, &UpstreamError{Kind: "not_found", Code: 404, Msg: "课程不存在"}
	}
	// 返回浅拷贝，避免测试外修改并发读写
	cp := *bundle
	cp.Chapters = append([]ChapterMeta(nil), bundle.Chapters...)
	cp.Articles = append([]db.ArticleRow(nil), bundle.Articles...)
	return &cp, nil
}

func (b *autoRefreshMockBackend) Products(category string) ([]db.Product, error) {
	b.mu.Lock()
	b.productsHits[category]++
	err := b.productsErr
	list := append([]db.Product(nil), b.products[category]...)
	b.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (b *autoRefreshMockBackend) Recent() ([]RecentEntry, error) {
	b.mu.Lock()
	b.recentHits++
	err := b.recentErr
	list := append([]RecentEntry(nil), b.recent...)
	b.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return list, nil
}

func mkOngoingBundle(enid string, lessonCount int, finished bool) *CourseBundle {
	arts := make([]db.ArticleRow, 0, lessonCount)
	for i := 1; i <= lessonCount; i++ {
		arts = append(arts, db.ArticleRow{
			Kind:        "course",
			Enid:        fmt.Sprintf("%s_l%d", enid, i),
			ProductEnid: enid,
			ChapterID:   "ch_1",
			OrderNum:    i,
			Seq:         i - 1,
			Title:       fmt.Sprintf("第 %d 讲：专题精讲", i),
			Duration:    600 + i*10,
		})
	}
	return &CourseBundle{
		Product: db.Product{
			Enid:         enid,
			Category:     "bauhinia",
			Kind:         "course",
			Title:        "年度日更连载课",
			Author:       "主理人",
			Intro:        "持续更新课程",
			TotalCount:   100,
			PublishCount: lessonCount,
			IsFinished:   finished,
		},
		Intro:    "持续更新课程详细介绍",
		Lecturer: Lecturer{Name: "主理人", Title: "专栏作者"},
		Chapters: []ChapterMeta{{ID: "ch_1", Title: "正文"}},
		Articles: arts,
	}
}

func extractLessonsFromCourseResp(t *testing.T, resp map[string]any) []map[string]any {
	t.Helper()
	data, ok := resp["data"].(map[string]any)
	if !ok {
		t.Fatalf("missing data in course resp: %+v", resp)
	}
	chapters, ok := data["chapters"].([]any)
	if !ok {
		t.Fatalf("missing chapters in course resp: %+v", data)
	}
	var out []map[string]any
	for _, rawCh := range chapters {
		ch := rawCh.(map[string]any)
		for _, rawL := range ch["lessons"].([]any) {
			out = append(out, rawL.(map[string]any))
		}
	}
	return out
}

func TestCourseAutoRefreshOngoingTTLAndPreserveLocalData(t *testing.T) {
	mb := newAutoRefreshMockBackend()
	mb.setCourse("crs_ongoing", mkOngoingBundle("crs_ongoing", 2, false))

	srv, err := New(Config{
		DataDir:    t.TempDir(),
		Backend:    mb,
		DisableMCP: true,
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	defer srv.Close()

	now := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	srv.DB().SetClock(func() time.Time { return now })

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. 首次拉取：写入 2 讲，上游命中 1 次
	code, resp1, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_ongoing", nil)
	if code != http.StatusOK {
		t.Fatalf("first GET course: %d %+v", code, resp1)
	}
	if mb.getCourseHits("crs_ongoing") != 1 {
		t.Fatalf("expected 1 upstream hit, got %d", mb.getCourseHits("crs_ongoing"))
	}
	if len(extractLessonsFromCourseResp(t, resp1)) != 2 {
		t.Fatalf("expected 2 lessons initially")
	}

	// 写入第 1 讲本地学习痕迹：已读、收听断点、完整正文、划线笔记
	if err := srv.DB().SaveLessonContent(db.ArticleRow{
		Kind:        "course",
		Enid:        "crs_ongoing_l1",
		ProductEnid: "crs_ongoing",
		Title:       "第 1 讲：专题精讲",
		PlainText:   "这是一段本地已缓存的珍贵正文内容",
		DetailJSON:  `{"productEnid":"crs_ongoing","hasFullManuscript":true}`,
	}, []db.Block{{Type: "paragraph", Text: "这是一段本地已缓存的珍贵正文内容"}}); err != nil {
		t.Fatalf("SaveLessonContent: %v", err)
	}
	readTrue := true
	if err := srv.DB().SaveLessonProgress("course", "crs_ongoing_l1", 123.5, 610, &readTrue); err != nil {
		t.Fatalf("SaveLessonProgress: %v", err)
	}
	if _, err := srv.DB().CreateHighlight(db.Highlight{
		ProductEnid: "crs_ongoing",
		LessonKind:  "course",
		LessonEnid:  "crs_ongoing_l1",
		Text:        "珍贵正文",
		Note:        "我的批注",
		Color:       "amber",
	}); err != nil {
		t.Fatalf("CreateHighlight: %v", err)
	}

	// 2. 1 小时后（< 2h TTL）再次打开：命中本地缓存，上游仍为 1 次
	mb.setCourse("crs_ongoing", mkOngoingBundle("crs_ongoing", 3, false))
	now = now.Add(1 * time.Hour)
	code, resp2, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_ongoing", nil)
	if code != http.StatusOK {
		t.Fatalf("within-TTL GET course: %d %+v", code, resp2)
	}
	if mb.getCourseHits("crs_ongoing") != 1 {
		t.Fatalf("expected cache hit within 2h TTL (hits=1), got %d", mb.getCourseHits("crs_ongoing"))
	}
	if resp2["data"].(map[string]any)["catalogAutoRefreshed"] == true {
		t.Fatalf("did not expect catalogAutoRefreshed within TTL")
	}

	// 3. 推进到 > 2h 后（不带 ?refresh=1）：自动拉取新目录，新增第 3 讲，且旧讲本地数据完好无损
	now = now.Add(65 * time.Minute) // 累计 2h05m
	code, resp3, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_ongoing", nil)
	if code != http.StatusOK {
		t.Fatalf("stale GET course: %d %+v", code, resp3)
	}
	if mb.getCourseHits("crs_ongoing") != 2 {
		t.Fatalf("expected auto refresh after >2h (hits=2), got %d", mb.getCourseHits("crs_ongoing"))
	}
	data3 := resp3["data"].(map[string]any)
	if data3["catalogAutoRefreshed"] != true || int(data3["newLessonCount"].(float64)) != 1 {
		t.Fatalf("expected catalogAutoRefreshed=true newLessonCount=1, got %+v", data3)
	}
	lessons3 := extractLessonsFromCourseResp(t, resp3)
	if len(lessons3) != 3 {
		t.Fatalf("expected 3 lessons after auto refresh, got %d", len(lessons3))
	}
	l1 := lessons3[0]
	if l1["isRead"] != true || l1["contentCached"] != true || l1["listenPosition"].(float64) != 123.5 || int(l1["highlightCount"].(float64)) != 1 {
		t.Fatalf("lesson 1 local data lost after auto refresh: %+v", l1)
	}
	ar1, err := srv.DB().GetArticle("course", "crs_ongoing_l1")
	if err != nil || ar1.PlainText == "" || ar1.BlocksJSON == "" {
		t.Fatalf("expected article plain_text & blocks_json preserved, got %+v err=%v", ar1, err)
	}
}

func TestCourseAutoRefreshLegacyZeroSyncedAt(t *testing.T) {
	mb := newAutoRefreshMockBackend()
	mb.setCourse("crs_legacy", mkOngoingBundle("crs_legacy", 3, false))

	srv, err := New(Config{
		DataDir:    t.TempDir(),
		Backend:    mb,
		DisableMCP: true,
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	defer srv.Close()

	now := time.Date(2026, 5, 2, 10, 0, 0, 0, time.UTC)
	srv.DB().SetClock(func() time.Time { return now })

	// 模拟升级前的历史旧行：已有课程目录与 1 讲，但 course_synced_at = 0
	if err := srv.DB().UpsertProduct(db.Product{
		Enid:         "crs_legacy",
		Category:     "bauhinia",
		Kind:         "course",
		Title:        "历史缓存连载课",
		TotalCount:   10,
		PublishCount: 1,
		IsFinished:   false,
	}); err != nil {
		t.Fatalf("UpsertProduct: %v", err)
	}
	if err := srv.DB().SyncCourseArticles("crs_legacy", []db.ArticleRow{
		{Kind: "course", Enid: "crs_legacy_l1", ProductEnid: "crs_legacy", ChapterID: "ch_1", OrderNum: 1, Seq: 0, Title: "第 1 讲：旧缓存"},
	}); err != nil {
		t.Fatalf("SyncCourseArticles: %v", err)
	}
	if err := srv.DB().SetCourseJSON("crs_legacy", `{"intro":"旧简介","lecturer":{"name":"主理人"},"chapters":[{"id":"ch_1","title":"正文"}]}`); err != nil {
		t.Fatalf("SetCourseJSON: %v", err)
	}
	if err := srv.DB().SetCourseSyncedAt("crs_legacy", 0); err != nil {
		t.Fatalf("SetCourseSyncedAt: %v", err)
	}

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 首次打开历史旧行应立即自动刷新并新增 2 讲
	code, resp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_legacy", nil)
	if code != http.StatusOK {
		t.Fatalf("GET legacy course: %d %+v", code, resp)
	}
	if mb.getCourseHits("crs_legacy") != 1 {
		t.Fatalf("expected legacy course_synced_at=0 to auto refresh (hits=1), got %d", mb.getCourseHits("crs_legacy"))
	}
	data := resp["data"].(map[string]any)
	if data["catalogAutoRefreshed"] != true || int(data["newLessonCount"].(float64)) != 2 {
		t.Fatalf("expected catalogAutoRefreshed=true newLessonCount=2, got %+v", data)
	}
	if _, syncedAt, err := srv.DB().CourseJSONWithSyncTime("crs_legacy"); err != nil || syncedAt != now.Unix() {
		t.Fatalf("expected course_synced_at updated to %d, got %d err=%v", now.Unix(), syncedAt, err)
	}

	// 紧接着再次打开应命中缓存，不重复请求
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_legacy", nil)
	if code != http.StatusOK || mb.getCourseHits("crs_legacy") != 1 {
		t.Fatalf("second open after legacy refresh should hit cache (hits=1), got %d", mb.getCourseHits("crs_legacy"))
	}
}

func TestCourseAutoRefreshPublishCountMismatchCooldown(t *testing.T) {
	mb := newAutoRefreshMockBackend()
	mb.setCourse("crs_mismatch", mkOngoingBundle("crs_mismatch", 2, false))

	srv, err := New(Config{
		DataDir:    t.TempDir(),
		Backend:    mb,
		DisableMCP: true,
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	defer srv.Close()

	now := time.Date(2026, 5, 3, 8, 0, 0, 0, time.UTC)
	srv.DB().SetClock(func() time.Time { return now })

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 首次同步 2 讲
	code, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_mismatch", nil)
	if code != http.StatusOK || mb.getCourseHits("crs_mismatch") != 1 {
		t.Fatalf("initial fetch failed: %d hits=%d", code, mb.getCourseHits("crs_mismatch"))
	}

	// 书房列表同步得知远端已发布 4 讲（publishCount=4 > 本地 len(articles)=2）
	if err := srv.DB().SyncProducts("bauhinia", []db.Product{{
		Enid:         "crs_mismatch",
		Category:     "bauhinia",
		Kind:         "course",
		Title:        "年度日更连载课",
		TotalCount:   100,
		PublishCount: 4,
		IsFinished:   false,
	}}); err != nil {
		t.Fatalf("SyncProducts: %v", err)
	}
	mb.setCourse("crs_mismatch", mkOngoingBundle("crs_mismatch", 4, false))

	// 2 分钟内仍在 5 分钟冷却窗口内 -> 不触发刷新
	now = now.Add(2 * time.Minute)
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_mismatch", nil)
	if code != http.StatusOK || mb.getCourseHits("crs_mismatch") != 1 {
		t.Fatalf("expected cooldown to prevent refresh within 5m, hits=%d", mb.getCourseHits("crs_mismatch"))
	}

	// 超过 5 分钟冷却（累计 6 分钟，远小于 2h）-> 立即自动刷新补齐 2 讲
	now = now.Add(4 * time.Minute)
	code, resp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_mismatch", nil)
	if code != http.StatusOK {
		t.Fatalf("mismatch refresh failed: %d %+v", code, resp)
	}
	if mb.getCourseHits("crs_mismatch") != 2 {
		t.Fatalf("expected immediate refresh after 5m mismatch cooldown (hits=2), got %d", mb.getCourseHits("crs_mismatch"))
	}
	data := resp["data"].(map[string]any)
	if data["catalogAutoRefreshed"] != true || int(data["newLessonCount"].(float64)) != 2 {
		t.Fatalf("expected catalogAutoRefreshed=true newLessonCount=2, got %+v", data)
	}
}

func TestCourseAutoRefreshFinishedTTLAndTransition(t *testing.T) {
	mb := newAutoRefreshMockBackend()
	// 初始为连载中（IsFinished=false），2 讲
	mb.setCourse("crs_fin", mkOngoingBundle("crs_fin", 2, false))

	srv, err := New(Config{
		DataDir:    t.TempDir(),
		Backend:    mb,
		DisableMCP: true,
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	defer srv.Close()

	now := time.Date(2026, 5, 4, 8, 0, 0, 0, time.UTC)
	srv.DB().SetClock(func() time.Time { return now })

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 首次拉取：isFinished=false
	code, resp1, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_fin", nil)
	if code != http.StatusOK {
		t.Fatalf("first fetch: %d", code)
	}
	if resp1["data"].(map[string]any)["product"].(map[string]any)["isFinished"] != false {
		t.Fatalf("expected initial isFinished=false")
	}

	// 3 小时后远端宣布完结（3 讲，IsFinished=true）：连载 TTL (2h) 触发自动刷新并落库 is_finished=1
	mb.setCourse("crs_fin", mkOngoingBundle("crs_fin", 3, true))
	now = now.Add(3 * time.Hour)
	code, resp2, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_fin", nil)
	if code != http.StatusOK || mb.getCourseHits("crs_fin") != 2 {
		t.Fatalf("expected transition refresh (hits=2), code=%d hits=%d", code, mb.getCourseHits("crs_fin"))
	}
	if resp2["data"].(map[string]any)["product"].(map[string]any)["isFinished"] != true {
		t.Fatalf("expected product.isFinished updated to true, got %+v", resp2["data"])
	}
	if p, err := srv.DB().GetProduct("crs_fin"); err != nil || !p.IsFinished {
		t.Fatalf("expected DB products.is_finished=1, got %+v err=%v", p, err)
	}

	// 验证 BatchUpsertCatalogProducts（如 handleRecent 默认传 IsFinished:false）绝不会把已完结覆写回 0
	if err := srv.DB().BatchUpsertCatalogProducts([]db.Product{{
		Enid:       "crs_fin",
		Category:   "bauhinia",
		Kind:       "course",
		Title:      "年度日更连载课",
		IsFinished: false,
	}}); err != nil {
		t.Fatalf("BatchUpsertCatalogProducts: %v", err)
	}
	if p, err := srv.DB().GetProduct("crs_fin"); err != nil || !p.IsFinished {
		t.Fatalf("BatchUpsertCatalogProducts must NOT clobber is_finished=1, got %+v err=%v", p, err)
	}

	// 已完结课程过 3 小时不应刷新（命中 7 天 TTL 缓存）
	mb.setCourse("crs_fin", mkOngoingBundle("crs_fin", 4, true))
	now = now.Add(3 * time.Hour)
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_fin", nil)
	if code != http.StatusOK || mb.getCourseHits("crs_fin") != 2 {
		t.Fatalf("finished course should NOT refresh after 3h (hits=2), got %d", mb.getCourseHits("crs_fin"))
	}

	// 推进超过 7 天：已完结课程自动刷新捕获加餐第 4 讲
	now = now.Add(7 * 24 * time.Hour)
	code, resp3, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_fin", nil)
	if code != http.StatusOK || mb.getCourseHits("crs_fin") != 3 {
		t.Fatalf("finished course should auto refresh after 7d (hits=3), code=%d hits=%d", code, mb.getCourseHits("crs_fin"))
	}
	data3 := resp3["data"].(map[string]any)
	if data3["catalogAutoRefreshed"] != true || int(data3["newLessonCount"].(float64)) != 1 {
		t.Fatalf("expected bonus lesson auto-refreshed after 7d, got %+v", data3)
	}
}

func TestCourseAutoRefreshGracefulFallbackVsExplicitRefreshError(t *testing.T) {
	mb := newAutoRefreshMockBackend()
	mb.setCourse("crs_offline", mkOngoingBundle("crs_offline", 2, false))

	srv, err := New(Config{
		DataDir:    t.TempDir(),
		Backend:    mb,
		DisableMCP: true,
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	defer srv.Close()

	now := time.Date(2026, 5, 5, 8, 0, 0, 0, time.UTC)
	srv.DB().SetClock(func() time.Time { return now })

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 首次缓存 2 讲
	code, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_offline", nil)
	if code != http.StatusOK {
		t.Fatalf("initial fetch: %d", code)
	}

	// 3 小时后模拟远端离线/5xx 故障
	now = now.Add(3 * time.Hour)
	mb.setCourseErr("crs_offline", &UpstreamError{Kind: "upstream", Code: 502, Msg: "网络超时"})

	// 自动刷新遇远端失败：静默优雅回退本地 SQLite 缓存，返回 HTTP 200 且不报错
	code, fallbackResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_offline", nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 graceful fallback on auto-refresh failure, got %d %+v", code, fallbackResp)
	}
	if mb.getCourseHits("crs_offline") != 2 {
		t.Fatalf("expected auto-refresh attempt (hits=2), got %d", mb.getCourseHits("crs_offline"))
	}
	if len(extractLessonsFromCourseResp(t, fallbackResp)) != 2 {
		t.Fatalf("expected 2 cached lessons in fallback response")
	}
	if fallbackResp["data"].(map[string]any)["catalogAutoRefreshed"] == true {
		t.Fatalf("catalogAutoRefreshed should be false when fallback used")
	}

	// 显式 ?refresh=1 遇远端失败：仍返回错误
	code, errResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_offline?refresh=1", nil)
	if code == http.StatusOK {
		t.Fatalf("expected non-200 error on explicit ?refresh=1 failure, got %+v", errResp)
	}
}

func TestLibraryAndRecentAutoRefreshTTLAndFallback(t *testing.T) {
	mb := newAutoRefreshMockBackend()
	mb.setProducts("bauhinia", []db.Product{{
		Enid:         "p_lib_1",
		Category:     "bauhinia",
		Kind:         "course",
		Title:        "第一门课",
		TotalCount:   10,
		PublishCount: 3,
	}})
	mb.setRecent([]RecentEntry{{
		Enid:          "p_rec_1",
		Category:      "bauhinia",
		Title:         "最近学习 v1",
		LastStudiedAt: 1710000100,
		Progress:      20,
	}})

	srv, err := New(Config{
		DataDir:    t.TempDir(),
		Backend:    mb,
		DisableMCP: true,
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	defer srv.Close()

	now := time.Date(2026, 5, 6, 8, 0, 0, 0, time.UTC)
	srv.DB().SetClock(func() time.Time { return now })

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// ── handleLibrary (6h TTL) ──
	code, lib1, _ := apiCall(t, ts.URL, http.MethodGet, "/api/library?category=bauhinia", nil)
	if code != http.StatusOK || mb.getProductsHits("bauhinia") != 1 {
		t.Fatalf("first library fetch: code=%d hits=%d", code, mb.getProductsHits("bauhinia"))
	}
	if len(lib1["data"].([]any)) != 1 {
		t.Fatalf("expected 1 library product")
	}

	// 3 小时后（< 6h TTL）：命中缓存
	mb.setProducts("bauhinia", []db.Product{
		{Enid: "p_lib_1", Category: "bauhinia", Kind: "course", Title: "第一门课", TotalCount: 10, PublishCount: 5},
		{Enid: "p_lib_2", Category: "bauhinia", Kind: "course", Title: "新购第二门课", TotalCount: 8, PublishCount: 8},
	})
	now = now.Add(3 * time.Hour)
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/library?category=bauhinia", nil)
	if code != http.StatusOK || mb.getProductsHits("bauhinia") != 1 {
		t.Fatalf("expected library cache hit within 6h, code=%d hits=%d", code, mb.getProductsHits("bauhinia"))
	}

	// 累计 6h10m 后（> 6h TTL）：自动刷新获取更新后的 publishCount 和新购课程
	now = now.Add(3*time.Hour + 10*time.Minute)
	code, lib2, _ := apiCall(t, ts.URL, http.MethodGet, "/api/library?category=bauhinia", nil)
	if code != http.StatusOK || mb.getProductsHits("bauhinia") != 2 {
		t.Fatalf("expected library auto refresh after 6h, code=%d hits=%d", code, mb.getProductsHits("bauhinia"))
	}
	if len(lib2["data"].([]any)) != 2 {
		t.Fatalf("expected 2 library products after auto refresh, got %+v", lib2["data"])
	}

	// 再过 7 小时且远端失败：静默优雅回退本地 SQLite 返回 200
	now = now.Add(7 * time.Hour)
	mb.setProductsErr(errors.New("network down"))
	code, libFallback, _ := apiCall(t, ts.URL, http.MethodGet, "/api/library?category=bauhinia", nil)
	if code != http.StatusOK || mb.getProductsHits("bauhinia") != 3 {
		t.Fatalf("expected library graceful fallback 200, code=%d hits=%d", code, mb.getProductsHits("bauhinia"))
	}
	if len(libFallback["data"].([]any)) != 2 {
		t.Fatalf("expected 2 cached library products on fallback, got %+v", libFallback["data"])
	}

	// ── handleRecent (2h TTL) ──
	code, rec1, _ := apiCall(t, ts.URL, http.MethodGet, "/api/recent", nil)
	if code != http.StatusOK || mb.getRecentHits() != 1 {
		t.Fatalf("first recent fetch: code=%d hits=%d", code, mb.getRecentHits())
	}
	if len(rec1["data"].([]any)) == 0 {
		t.Fatalf("expected recent items")
	}

	// 1 小时后（< 2h TTL）：命中缓存
	mb.setRecent([]RecentEntry{
		{Enid: "p_rec_2", Category: "ebook", Title: "新近阅读电子书", LastStudiedAt: 1710000999, Progress: 60},
	})
	now = now.Add(1 * time.Hour)
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/recent", nil)
	if code != http.StatusOK || mb.getRecentHits() != 1 {
		t.Fatalf("expected recent cache hit within 2h, code=%d hits=%d", code, mb.getRecentHits())
	}

	// 累计 2h10m 后（> 2h TTL）：自动刷新获取新记录
	now = now.Add(70 * time.Minute)
	code, rec2, _ := apiCall(t, ts.URL, http.MethodGet, "/api/recent", nil)
	if code != http.StatusOK || mb.getRecentHits() != 2 {
		t.Fatalf("expected recent auto refresh after 2h, code=%d hits=%d", code, mb.getRecentHits())
	}
	foundNewRec := false
	for _, raw := range rec2["data"].([]any) {
		if raw.(map[string]any)["enid"] == "p_rec_2" {
			foundNewRec = true
		}
	}
	if !foundNewRec {
		t.Fatalf("expected new recent item p_rec_2 after auto refresh, got %+v", rec2["data"])
	}

	// 再过 3 小时且远端失败：优雅回退缓存，仍返回 200 且保留上次缓存的 p_rec_2
	now = now.Add(3 * time.Hour)
	mb.setRecentErr(errors.New("recent upstream timeout"))
	code, recFallback, _ := apiCall(t, ts.URL, http.MethodGet, "/api/recent", nil)
	if code != http.StatusOK || mb.getRecentHits() != 3 {
		t.Fatalf("expected recent graceful fallback 200, code=%d hits=%d", code, mb.getRecentHits())
	}
	foundFallbackRec := false
	for _, raw := range recFallback["data"].([]any) {
		if raw.(map[string]any)["enid"] == "p_rec_2" {
			foundFallbackRec = true
		}
	}
	if !foundFallbackRec {
		t.Fatalf("expected cached p_rec_2 preserved on recent fallback, got %+v", recFallback["data"])
	}
}

func TestIncompleteCatalogProgressAndPrefetch(t *testing.T) {
	b := newAutoRefreshMockBackend()
	s, err := New(Config{DataDir: t.TempDir(), Backend: b, DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const id = "partial"
	seedLibraryCourse(t, s.db, id, "course")
	bundle := mkOngoingBundle(id, 1, false)
	bundle.Product.PublishCount = 3
	b.setCourse(id, bundle)
	if _, _, _, err := s.fetchAndSaveCourse(id, "course", nil); err != nil {
		t.Fatal(err)
	}
	a := bundle.Articles[0]
	a.PlainText = "缓存正文"
	if err := s.db.SaveLessonContent(a, []db.Block{{Type: "paragraph", Text: a.PlainText}}); err != nil {
		t.Fatal(err)
	}
	read := true
	if err := s.db.SaveLessonProgress("course", a.Enid, 10, 600, &read); err != nil {
		t.Fatal(err)
	}
	check := func(want int) db.Product {
		t.Helper()
		p, err := s.db.GetProduct(id)
		if err != nil || p.Progress != want {
			t.Fatalf("progress=%d want=%d err=%v", p.Progress, want, err)
		}
		return p
	}
	check(33)
	st := s.buildCoursePrefetchStatus(id)
	if st.Status == "done" || !st.CatalogStale || st.TotalLessons != 3 || st.CachedLessons != 1 {
		t.Fatalf("partial: %+v", st)
	}
	ts := httptest.NewServer(s)
	defer ts.Close()
	code, _, _ := apiCall(t, ts.URL, "POST", "/api/course/partial/prefetch", nil)
	if code != 502 {
		t.Fatalf("single status %d", code)
	}
	code, _, _ = apiCall(t, ts.URL, "POST", "/api/library/batch-prefetch", map[string]any{"productEnids": []string{id}})
	if code != 200 {
		t.Fatal(code)
	}
	result := waitBatchStatus(t, ts.URL, "paused", 3*time.Second)
	if result["totalLessons"] != float64(3) || result["cachedLessons"] != float64(1) || b.getCourseHits(id) != 1 {
		t.Fatal(result)
	}
	b.setCourse(id, mkOngoingBundle(id, 3, false))
	if err := s.db.SetCourseSyncedAt(id, s.db.Now().Add(-6*time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	code, _, _ = apiCall(t, ts.URL, "GET", "/api/course/partial", nil)
	if code != 200 || s.buildCoursePrefetchStatus(id).CatalogStale {
		t.Fatal("catalog did not recover")
	}
	p := check(33)
	p.Progress = 100
	if err := s.db.SyncAccountProducts("uid", "bauhinia", []db.Product{p}); err != nil {
		t.Fatal(err)
	}
	check(100)
	if err := s.db.SaveLessonProgress("course", a.Enid, 30, 600, nil); err != nil {
		t.Fatal(err)
	}
	check(100)
	if _, _, _, err := s.fetchAndSaveCourse(id, "course", &p); err != nil {
		t.Fatal(err)
	}
	check(100)
	// 连载增长时，多次同步同一个旧百分比也不能把进度重新抬回 100%。
	p.PublishCount = 4
	for i := 0; i < 2; i++ {
		if err := s.db.SyncAccountProducts("uid", "bauhinia", []db.Product{p}); err != nil {
			t.Fatal(err)
		}
		check(25)
	}
}

func TestUnownedOdobAndFreeCourseNotMarkedIncomplete(t *testing.T) {
	b := newAutoRefreshMockBackend()
	s, err := New(Config{DataDir: t.TempDir(), Backend: b, DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// 1. 未购单本听书（1/1，试读标记）不应标为 incomplete
	b.setCourse("odob_unowned", &CourseBundle{
		Product: db.Product{
			Enid:         "odob_unowned",
			Category:     "odob",
			Kind:         "odob",
			Title:        "单本听书",
			TotalCount:   1,
			PublishCount: 1,
		},
		Articles: []db.ArticleRow{{
			Kind:        "odob",
			Enid:        "odob_unowned_a1",
			ProductEnid: "odob_unowned",
			OrderNum:    1,
			Title:       "单本听书正文",
			IsFreeTry:   true,
		}},
	})
	_, metaOdob, _, err := s.fetchAndSaveCourse("odob_unowned", "odob", nil)
	if err != nil {
		t.Fatal(err)
	}
	if metaOdob.Incomplete {
		t.Fatalf("unowned single odob must not be marked incomplete: %+v", metaOdob)
	}

	// 2. 未购全免费公开课（len(Articles) >= PublishCount 且 !InLibrary）不应标为 incomplete
	b.setCourse("free_public", &CourseBundle{
		Product: db.Product{
			Enid:         "free_public",
			Category:     "bauhinia",
			Kind:         "course",
			Title:        "全免费公开课",
			TotalCount:   2,
			PublishCount: 2,
		},
		Articles: []db.ArticleRow{
			{Kind: "course", Enid: "fp_1", ProductEnid: "free_public", OrderNum: 1, Title: "第1讲", IsFreeTry: true},
			{Kind: "course", Enid: "fp_2", ProductEnid: "free_public", OrderNum: 2, Title: "第2讲", IsFreeTry: true},
		},
	})
	_, metaFree, _, err := s.fetchAndSaveCourse("free_public", "course", nil)
	if err != nil {
		t.Fatal(err)
	}
	if metaFree.Incomplete {
		t.Fatalf("unowned free public course must not be marked incomplete: %+v", metaFree)
	}

	// 3. 已购多讲课程如果上游退化只返回全试读讲，仍应标为 incomplete
	seedLibraryCourse(t, s.db, "owned_degraded", "course")
	b.setCourse("owned_degraded", &CourseBundle{
		Product: db.Product{
			Enid:         "owned_degraded",
			Category:     "bauhinia",
			Kind:         "course",
			Title:        "已购多讲课",
			TotalCount:   2,
			PublishCount: 2,
		},
		Articles: []db.ArticleRow{
			{Kind: "course", Enid: "od_1", ProductEnid: "owned_degraded", OrderNum: 1, Title: "第1讲", IsFreeTry: true},
			{Kind: "course", Enid: "od_2", ProductEnid: "owned_degraded", OrderNum: 2, Title: "第2讲", IsFreeTry: true},
		},
	})
	_, metaOwned, _, err := s.fetchAndSaveCourse("owned_degraded", "course", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !metaOwned.Incomplete {
		t.Fatalf("owned multi-lesson course with all-trial articles should be marked incomplete")
	}
}

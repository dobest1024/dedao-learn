package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"dedao-learn/internal/db"
)

type countingCacheBackend struct {
	*fakeBackend

	cntMu   sync.Mutex
	counts  map[string]int
	version int

	lessonDelay   time.Duration
	lessonErrByID map[string]error
}

func newCountingCacheBackend(mediaServer string) *countingCacheBackend {
	fb := newFakeBackend(mediaServer)
	fb.setActive(UserInfo{
		UIDHazy:  "u_cache_tester",
		Nickname: "缓存验证读者",
		Avatar:   "https://pic.example.com/u.png",
	})
	return &countingCacheBackend{
		fakeBackend:   fb,
		counts:        map[string]int{},
		version:       1,
		lessonErrByID: map[string]error{},
	}
}

func (b *countingCacheBackend) bump(key string) int {
	b.cntMu.Lock()
	defer b.cntMu.Unlock()
	b.counts[key]++
	return b.version
}

func (b *countingCacheBackend) hits(key string) int {
	b.cntMu.Lock()
	defer b.cntMu.Unlock()
	return b.counts[key]
}

func (b *countingCacheBackend) setVersion(v int) {
	b.cntMu.Lock()
	b.version = v
	b.cntMu.Unlock()
}

func (b *countingCacheBackend) Categories() ([]CategoryCount, error) {
	v := b.bump("categories")
	return []CategoryCount{
		{Category: "bauhinia", Name: "课程", Count: v},
		{Category: "odob", Name: "听书", Count: 1},
		{Category: "ebook", Name: "电子书", Count: 1},
	}, nil
}

func (b *countingCacheBackend) Products(category string) ([]db.Product, error) {
	v := b.bump("products:" + category)
	if category == "bauhinia" {
		out := []db.Product{
			{
				Enid:         "prod_econ",
				Category:     "bauhinia",
				Kind:         "course",
				Title:        fmt.Sprintf("薛兆丰的经济学讲义 v%d", v),
				Author:       "薛兆丰",
				Intro:        "建立地道的经济学思维",
				Cover:        "https://pic.example.com/econ.jpg",
				TotalCount:   3,
				PublishCount: 3,
				IsFinished:   true,
			},
		}
		if v >= 2 {
			out = append(out, db.Product{
				Enid:         "prod_new_v2",
				Category:     "bauhinia",
				Kind:         "course",
				Title:        "刷新新增已购课程",
				Author:       "香帅",
				TotalCount:   10,
				PublishCount: 10,
			})
		}
		return out, nil
	}
	return b.fakeBackend.Products(category)
}

func (b *countingCacheBackend) Recent() ([]RecentEntry, error) {
	v := b.bump("recent")
	return []RecentEntry{
		{
			Enid:          "recent_remote_book",
			Category:      "ebook",
			Title:         fmt.Sprintf("云端最近在读电子书 v%d", v),
			Cover:         "https://pic.example.com/recent-eb.jpg",
			LastStudiedAt: int64(1710000000 + v),
			Progress:      35,
		},
	}, nil
}

func (b *countingCacheBackend) CatalogFilter(q CatalogQuery) (*CatalogFilter, error) {
	v := b.bump("catalog_filter")
	res, err := b.fakeBackend.CatalogFilter(q)
	if err != nil {
		return nil, err
	}
	res.Total = 100 + v
	return res, nil
}

func (b *countingCacheBackend) CatalogProducts(q CatalogQuery) (*CatalogPage, error) {
	v := b.bump("catalog_products")
	return &CatalogPage{
		Total:     2,
		HasMore:   false,
		RequestID: fmt.Sprintf("req_v%d", v),
		List: []CatalogItem{
			{
				Enid:         "cat_unowned_course",
				Kind:         "course",
				ItemType:     66,
				ProductType:  66,
				Title:        fmt.Sprintf("官方广场未购公开课 v%d", v),
				Author:       "刘润",
				Intro:        "广场浏览自动保存元数据但不污染书架",
				Cover:        "https://pic.example.com/cat1.jpg",
				EpisodeCount: 20,
			},
			{
				Enid:         "prod_new_v2",
				Kind:         "course",
				ItemType:     66,
				ProductType:  66,
				Title:        "刷新新增已购课程",
				Author:       "香帅",
				Cover:        "https://pic.example.com/cat2.jpg",
				EpisodeCount: 10,
			},
		},
	}, nil
}

func (b *countingCacheBackend) CatalogSearch(q string) (*CatalogSearchResult, error) {
	v := b.bump("catalog_search:" + q)
	if strings.TrimSpace(q) == "" {
		return &CatalogSearchResult{
			Hot:  []string{fmt.Sprintf("热搜词v%d", v)},
			List: []CatalogItem{},
		}, nil
	}
	return &CatalogSearchResult{
		Hot: []string{},
		List: []CatalogItem{
			{
				Enid:        "search_odob_1",
				Kind:        "odob",
				ItemType:    13,
				ProductType: 13,
				Title:       fmt.Sprintf("搜索听书《认知觉醒》v%d", v),
				Author:      "周岭",
				Cover:       "https://pic.example.com/search1.jpg",
				AliasID:     "alias_search_1",
			},
		},
	}, nil
}

func (b *countingCacheBackend) Course(enid string, _ *db.Product) (*CourseBundle, error) {
	v := b.bump("course:" + enid)
	prefix := ""
	if enid != "prod_econ" {
		prefix = enid + "_"
	}
	return &CourseBundle{
		Product: db.Product{
			Enid:         enid,
			Category:     "bauhinia",
			Kind:         "course",
			Title:        fmt.Sprintf("薛兆丰的经济学讲义 v%d", v),
			Author:       "薛兆丰",
			Intro:        fmt.Sprintf("课程简介 v%d", v),
			Cover:        "https://pic.example.com/econ.jpg",
			TotalCount:   3,
			PublishCount: 3,
		},
		Intro:    fmt.Sprintf("课程长简介 v%d", v),
		Lecturer: Lecturer{Name: "薛兆丰", Title: "经济学者"},
		Chapters: []ChapterMeta{{ID: "ch_1", Title: "第一章"}},
		Articles: []db.ArticleRow{
			{Kind: "course", Enid: prefix + "les_1", ProductEnid: enid, ChapterID: "ch_1", OrderNum: 1, Seq: 0, Title: "01 稀缺", Duration: 600},
			{Kind: "course", Enid: prefix + "les_2", ProductEnid: enid, ChapterID: "ch_1", OrderNum: 2, Seq: 1, Title: "02 成本", Duration: 610},
			{Kind: "course", Enid: prefix + "les_3", ProductEnid: enid, ChapterID: "ch_1", OrderNum: 3, Seq: 2, Title: "03 边际", Duration: 620},
		},
	}, nil
}

func (b *countingCacheBackend) Lesson(kind, enid string) (*LessonBundle, error) {
	v := b.bump("lesson:" + kind + ":" + enid)
	b.cntMu.Lock()
	delay := b.lessonDelay
	injectedErr := b.lessonErrByID[enid]
	b.cntMu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	if injectedErr != nil {
		return nil, injectedErr
	}
	return &LessonBundle{
		Kind:              kind,
		Enid:              enid,
		ProductEnid:       "prod_econ",
		ProductTitle:      "薛兆丰的经济学讲义",
		ChapterID:         "ch_1",
		OrderNum:          1,
		Title:             fmt.Sprintf("单讲 %s v%d", enid, v),
		Author:            "薛兆丰",
		Duration:          600,
		HasFullManuscript: true,
		Blocks: []db.Block{
			{Type: "header", Level: 2, Text: fmt.Sprintf("核心概念 %s v%d", enid, v)},
			{Type: "paragraph", Text: "沉没成本不是成本，理性决策永远面向未来边际。"},
			{Type: "elite", Text: fmt.Sprintf("划重点：%s 已持久化进 SQLite", enid)},
		},
		PlainText: fmt.Sprintf("核心概念 %s v%d\n沉没成本不是成本，理性决策永远面向未来边际。", enid, v),
		Audio: &AudioMeta{
			URL:      b.mediaServer + "/audio.mp3",
			Duration: 600,
			Title:    "单讲音频",
		},
	}, nil
}

func (b *countingCacheBackend) Comments(q CommentQuery) (*CommentPage, error) {
	v := b.bump(fmt.Sprintf("comments:%s:%s:%d", q.Kind, q.Enid, q.Page))
	return &CommentPage{
		HasMore: false,
		Total:   1,
		Tab:     q.Tab,
		List: []Comment{
			{ID: "c1", Author: "同学甲", Content: fmt.Sprintf("精彩留言 v%d", v), Likes: 12},
		},
	}, nil
}

func (b *countingCacheBackend) EbookDetail(enid string) (*EbookDetail, error) {
	v := b.bump("ebook_detail:" + enid)
	canRead := b.LoggedIn()
	return &EbookDetail{
		Enid:         enid,
		Title:        fmt.Sprintf("思考，快与慢 v%d", v),
		Author:       "丹尼尔·卡尼曼",
		Cover:        "https://pic.example.com/eb1.jpg",
		Intro:        "行为经济学经典",
		CanRead:      canRead,
		CanTrialRead: true,
		Chapters: []EbookChapter{
			{ChapterID: "ch_0", Title: "序言", Index: 0},
			{ChapterID: "ch_1", Title: "第一章 系统1与系统2", Index: 1},
		},
		Comments: []EbookReview{
			{ID: "r1", Author: "读者乙", Score: "5", Content: "值得一读再读"},
		},
	}, nil
}

func (b *countingCacheBackend) EbookInfo(enid string) (*EbookInfo, error) {
	v := b.bump("ebook_info:" + enid)
	return &EbookInfo{
		Title:  fmt.Sprintf("思考，快与慢 目录v%d", v),
		Author: "丹尼尔·卡尼曼",
		Cover:  "https://pic.example.com/eb1.jpg",
		Chapters: []EbookChapter{
			{ChapterID: "ch_0", Title: "序言", Index: 0},
			{ChapterID: "ch_1", Title: "第一章 系统1与系统2", Index: 1},
		},
	}, nil
}

func (b *countingCacheBackend) EbookPages(enid, chapterID string, index int, _ EbookLayout) (*EbookChunk, error) {
	v := b.bump(fmt.Sprintf("ebook_pages:%s:%s:%d", enid, chapterID, index))
	return &EbookChunk{
		Pages: []EbookPage{
			{SVG: fmt.Sprintf("<svg data-v=\"%d\"><text>页内容</text></svg>", v), Width: 720, Height: 960},
		},
		IsEnd:     true,
		NextIndex: index + 1,
	}, nil
}

func (b *countingCacheBackend) EbookNotes(enid string) ([]EbookNote, error) {
	v := b.bump("ebook_notes:" + enid)
	if !b.LoggedIn() {
		return []EbookNote{}, nil
	}
	return []EbookNote{
		{Text: "直觉往往快于理性", Note: fmt.Sprintf("云端书摘 v%d", v), ChapterTitle: "第一章"},
	}, nil
}

func TestSQLiteCacheFirstZeroRepeatHitsAndExplicitRefresh(t *testing.T) {
	mediaUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("MP3"))
	}))
	defer mediaUpstream.Close()

	dataDir := t.TempDir()
	cb := newCountingCacheBackend(mediaUpstream.URL)

	srv, err := New(Config{
		DataDir:                      dataDir,
		Backend:                      cb,
		AllowLoopbackUpstreamForTest: true,
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	ts := httptest.NewServer(srv)

	// 1. 首次请求全部 12 类读取接口：填充本地 SQLite
	endpoints := []struct {
		path   string
		hitKey string
	}{
		{"/api/library/counts", "categories"},
		{"/api/library?category=bauhinia", "products:bauhinia"},
		{"/api/recent", "recent"},
		{"/api/catalog/filter?productType=66&sort=HOT", "catalog_filter"},
		{"/api/catalog/products?productType=66&page=0&pageSize=18", "catalog_products"},
		{"/api/catalog/search?q=认知", "catalog_search:认知"},
		{"/api/course/prod_econ", "course:prod_econ"},
		{"/api/lesson/course/les_1", "lesson:course:les_1"},
		{"/api/lesson/course/les_1/comments?page=1", "comments:course:les_1:1"},
		{"/api/ebook/eb_1/detail", "ebook_detail:eb_1"},
		{"/api/ebook/eb_1/info", "ebook_info:eb_1"},
		{"/api/ebook/eb_1/pages?chapterId=ch_0&index=0&w=720&h=960&fs=16&fl=2&ff=pingfang", "ebook_pages:eb_1:ch_0:0"},
		{"/api/ebook/eb_1/notes", "ebook_notes:eb_1"},
	}

	for _, ep := range endpoints {
		code, body, _ := apiCall(t, ts.URL, http.MethodGet, ep.path, nil)
		if code != http.StatusOK {
			t.Fatalf("first GET %s failed: %d %+v", ep.path, code, body)
		}
		if got := cb.hits(ep.hitKey); got != 1 {
			t.Fatalf("first GET %s expected upstream hits=1 for %s, got %d", ep.path, ep.hitKey, got)
		}
	}

	// 验证电子书后台预取复用 entity_cache("ebook_info", "eb_1")，不再重复调 EbookInfo！
	code, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/eb_1/pages?chapterId=ch_1&index=0&w=720&h=960&fs=16&fl=2&ff=pingfang", nil)
	if code != http.StatusOK {
		t.Fatalf("cache ch_1 page: %d", code)
	}
	code, pfBody, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ebook/eb_1/prefetch", map[string]any{
		"startChapterIndex": 0, "w": 720, "h": 960, "fs": 16, "fl": 2, "ff": "pingfang",
	})
	if code != http.StatusOK || pfBody["data"].(map[string]any)["status"] != "done" {
		t.Fatalf("ebook prefetch expected done from cached chapters, got %d %+v", code, pfBody)
	}
	if got := cb.hits("ebook_info:eb_1"); got != 1 {
		t.Fatalf("ebook prefetch should reuse entity_cache(ebook_info), got %d EbookInfo hits", got)
	}

	// 写入用户本地状态：自定义分组、置顶、已读进度、断点、划线笔记
	code, _, _ = apiCall(t, ts.URL, http.MethodPatch, "/api/products/prod_econ", map[string]any{
		"customGroup": "核心必读",
		"pinned":      true,
	})
	if code != http.StatusOK {
		t.Fatalf("patch product: %d", code)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/lesson/course/les_1/progress", map[string]any{
		"position": 186.5,
		"duration": 600,
		"read":     true,
	})
	if code != http.StatusOK {
		t.Fatalf("save progress: %d", code)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/highlights", map[string]any{
		"productEnid": "prod_econ",
		"lessonEnid":  "les_1",
		"lessonKind":  "course",
		"blockIndex":  1,
		"startOffset": 0,
		"endOffset":   8,
		"text":        "沉没成本不是成本",
		"note":        "本地珍贵笔记",
		"color":       "amber",
	})
	if code != http.StatusOK {
		t.Fatalf("create highlight: %d", code)
	}

	// 验证官方目录与最近学习请求顺手将未购条目写入 products(in_library=0)，且绝不污染已购书房！
	if pCat, err := srv.DB().GetProduct("cat_unowned_course"); err != nil || pCat.Title == "" {
		t.Fatalf("expected catalog item persisted to products table: %+v err=%v", pCat, err)
	}
	if pSearch, err := srv.DB().GetProduct("search_odob_1"); err != nil || pSearch.AliasID != "alias_search_1" {
		t.Fatalf("expected search odob persisted with aliasId: %+v err=%v", pSearch, err)
	}
	if pRec, err := srv.DB().GetProduct("recent_remote_book"); err != nil || pRec.Category != "ebook" {
		t.Fatalf("expected recent remote item persisted to products: %+v err=%v", pRec, err)
	}
	ownedCourses, _ := srv.DB().ListProducts("bauhinia")
	if len(ownedCourses) != 1 || ownedCourses[0].Enid != "prod_econ" {
		t.Fatalf("catalog/recent items must NOT pollute in_library=1 shelf, got %+v", ownedCourses)
	}

	// 2. 第二次请求（并在重启 Go Server 复用同一 SQLite 后第三次请求）：上游命中增量必须严格等于 0！
	for _, ep := range endpoints {
		before := cb.hits(ep.hitKey)
		code, body, _ := apiCall(t, ts.URL, http.MethodGet, ep.path, nil)
		if code != http.StatusOK {
			t.Fatalf("second GET %s failed: %d %+v", ep.path, code, body)
		}
		if after := cb.hits(ep.hitKey); after != before {
			t.Fatalf("second GET %s hit upstream (%d -> %d), expected 0 repeat hits", ep.path, before, after)
		}
	}

	// 关闭并重启新 Server 实例复用同一 dataDir/learn.db，验证跨重启 100% 持久命中
	ts.Close()
	if err := srv.Close(); err != nil {
		t.Fatalf("close server 1: %v", err)
	}

	srv2, err := New(Config{
		DataDir:                      dataDir,
		Backend:                      cb,
		AllowLoopbackUpstreamForTest: true,
	})
	if err != nil {
		t.Fatalf("New server 2: %v", err)
	}
	defer srv2.Close()
	ts2 := httptest.NewServer(srv2)
	defer ts2.Close()

	for _, ep := range endpoints {
		before := cb.hits(ep.hitKey)
		code, body, _ := apiCall(t, ts2.URL, http.MethodGet, ep.path, nil)
		if code != http.StatusOK {
			t.Fatalf("post-restart GET %s failed: %d %+v", ep.path, code, body)
		}
		if after := cb.hits(ep.hitKey); after != before {
			t.Fatalf("post-restart GET %s hit upstream (%d -> %d), expected 0 repeat hits", ep.path, before, after)
		}
	}

	// 3. 升级上游版本 v2，验证显式 ?refresh=1 强制刷新并覆盖 SQLite，同时保留本地所有学习痕迹
	cb.setVersion(2)
	for _, ep := range endpoints {
		sep := "?"
		if strings.Contains(ep.path, "?") {
			sep = "&"
		}
		refreshPath := ep.path + sep + "refresh=1"
		before := cb.hits(ep.hitKey)
		code, body, _ := apiCall(t, ts2.URL, http.MethodGet, refreshPath, nil)
		if code != http.StatusOK {
			t.Fatalf("refresh GET %s failed: %d %+v", refreshPath, code, body)
		}
		if after := cb.hits(ep.hitKey); after != before+1 {
			t.Fatalf("refresh GET %s expected hits %d -> %d, got %d", refreshPath, before, before+1, after)
		}
	}

	// 刷新 library?category=bauhinia&refresh=1 同步进了 prod_new_v2，此时不带 refresh 读 catalog/products 缓存应动态叠加 inShelf=true！
	beforeCatHits := cb.hits("catalog_products")
	code, catCached, _ := apiCall(t, ts2.URL, http.MethodGet, "/api/catalog/products?productType=66&page=0&pageSize=18", nil)
	if code != http.StatusOK || cb.hits("catalog_products") != beforeCatHits {
		t.Fatalf("cached catalog_products after library sync failed or hit upstream: %d", code)
	}
	catList := catCached["data"].(map[string]any)["list"].([]any)
	foundInShelf := false
	for _, rawIt := range catList {
		it := rawIt.(map[string]any)
		if it["enid"] == "prod_new_v2" && it["inShelf"] == true {
			foundInShelf = true
		}
	}
	if !foundInShelf {
		t.Fatalf("expected dynamic inShelf=true overlay on cached catalog_products for prod_new_v2: %+v", catList)
	}

	// 校验刷新课程与单讲后：新版本号已落盘，且本地自定义分组/置顶/已读/断点/划线/contentCached 100% 完好无损
	code, crsAfter, _ := apiCall(t, ts2.URL, http.MethodGet, "/api/course/prod_econ", nil)
	if code != http.StatusOK {
		t.Fatalf("course cached after refresh: %d", code)
	}
	prodMap := crsAfter["data"].(map[string]any)["product"].(map[string]any)
	if prodMap["customGroup"] != "核心必读" || prodMap["pinned"] != true || !strings.Contains(prodMap["title"].(string), "v2") {
		t.Fatalf("product local state or v2 title lost after refresh: %+v", prodMap)
	}
	ch0Lessons := crsAfter["data"].(map[string]any)["chapters"].([]any)[0].(map[string]any)["lessons"].([]any)
	les1Summary := ch0Lessons[0].(map[string]any)
	if les1Summary["isRead"] != true || les1Summary["listenPosition"].(float64) != 186.5 || les1Summary["contentCached"] != true || les1Summary["highlightCount"].(float64) != 1 {
		t.Fatalf("lesson 1 local progress/highlight/contentCached lost after course refresh: %+v", les1Summary)
	}

	// 校验电子书匿名缓存 canRead=false 在登录后自动升级为 canRead=true，升级后二次访问 0 命中
	_ = cb.Logout("")
	code, ebAnon, _ := apiCall(t, ts2.URL, http.MethodGet, "/api/ebook/eb_anon_upgrade/detail", nil)
	if code != http.StatusOK || ebAnon["data"].(map[string]any)["canRead"] != false {
		t.Fatalf("anon ebook detail expected canRead=false: %d %+v", code, ebAnon)
	}
	cb.setActive(UserInfo{UIDHazy: "u_cache_tester", Nickname: "缓存验证读者"})
	code, ebAuthed, _ := apiCall(t, ts2.URL, http.MethodGet, "/api/ebook/eb_anon_upgrade/detail", nil)
	if code != http.StatusOK || ebAuthed["data"].(map[string]any)["canRead"] != true {
		t.Fatalf("authed ebook detail expected auto-upgrade canRead=true: %d %+v", code, ebAuthed)
	}
	hitsAfterUpgrade := cb.hits("ebook_detail:eb_anon_upgrade")
	_, _, _ = apiCall(t, ts2.URL, http.MethodGet, "/api/ebook/eb_anon_upgrade/detail", nil)
	if cb.hits("ebook_detail:eb_anon_upgrade") != hitsAfterUpgrade {
		t.Fatalf("expected 0 hits after ebook detail auth upgrade")
	}
}

func TestCoursePrefetchLifecycleAndCircuitBreaker(t *testing.T) {
	mediaUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer mediaUpstream.Close()

	cb := newCountingCacheBackend(mediaUpstream.URL)
	srv, err := New(Config{
		DataDir:                      t.TempDir(),
		Backend:                      cb,
		AllowLoopbackUpstreamForTest: true,
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	defer srv.Close()
	srv.SetCoursePrefetchIntervalForTest(12 * time.Millisecond)

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. 先拉取课程目录（3 讲均未缓存正文），此时 GET /prefetch 应为 idle 且 cachedLessons=0, totalLessons=3
	code, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/prod_econ", nil)
	if code != http.StatusOK {
		t.Fatalf("get course: %d", code)
	}
	code, st0, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/prod_econ/prefetch", nil)
	if code != http.StatusOK {
		t.Fatalf("get initial prefetch status: %d", code)
	}
	d0 := st0["data"].(map[string]any)
	if d0["status"] != "idle" || int(d0["cachedLessons"].(float64)) != 0 || int(d0["totalLessons"].(float64)) != 3 {
		t.Fatalf("unexpected initial course prefetch status: %+v", d0)
	}

	// 2. 启动全课后台静默缓存，等待 3 讲串行完成并建立 FTS5 索引
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/course/prod_econ/prefetch", nil)
	if code != http.StatusOK {
		t.Fatalf("start course prefetch: %d", code)
	}
	deadline := time.Now().Add(3 * time.Second)
	var finalData map[string]any
	for time.Now().Before(deadline) {
		_, st, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/prod_econ/prefetch", nil)
		finalData = st["data"].(map[string]any)
		if finalData["status"] == "done" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if finalData["status"] != "done" || int(finalData["cachedLessons"].(float64)) != 3 {
		t.Fatalf("expected course prefetch status=done cachedLessons=3, got %+v", finalData)
	}

	// 此时打开任意一讲均从本地 SQLite 0ms 返回（0 次额外上游请求），且本地全文搜索能命中划重点
	for _, lid := range []string{"les_1", "les_2", "les_3"} {
		before := cb.hits("lesson:course:" + lid)
		if before != 1 {
			t.Fatalf("expected prefetch to fetch %s exactly once, got %d", lid, before)
		}
		code, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/"+lid, nil)
		if code != http.StatusOK || cb.hits("lesson:course:"+lid) != before {
			t.Fatalf("opening prefetched %s should hit 0 upstream requests", lid)
		}
	}
	code, sr, _ := apiCall(t, ts.URL, http.MethodGet, "/api/search?q=理性决策永远面向", nil)
	if code != http.StatusOK || len(sr["data"].(map[string]any)["lessons"].([]any)) != 3 {
		t.Fatalf("expected FTS5 index built for all 3 prefetched lessons, got %+v", sr)
	}

	// 3a. 验证单讲 forbidden（仅第 1 讲锁定，第 2、3 讲免费试读）：跳过第 1 讲并缓存完第 2、3 讲后优雅 paused
	cb.cntMu.Lock()
	cb.lessonErrByID["prod_partial_les_1"] = &UpstreamError{Kind: "forbidden", Code: 403, Msg: lockedLessonMsg}
	cb.cntMu.Unlock()

	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/course/prod_partial/prefetch", nil)
	if code != http.StatusOK {
		t.Fatalf("start partial course prefetch: %d", code)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_, st, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/prod_partial/prefetch", nil)
		finalData = st["data"].(map[string]any)
		if finalData["status"] == "paused" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if finalData["status"] != "paused" || int(finalData["cachedLessons"].(float64)) != 2 {
		t.Fatalf("expected single forbidden skipped and 2 remaining lessons cached, got %+v", finalData)
	}

	// 3b. 验证连续 2 讲 forbidden 立即熔断保护（绝不继续抓第 3 讲）
	cb.cntMu.Lock()
	cb.lessonErrByID["prod_locked_les_1"] = &UpstreamError{Kind: "forbidden", Code: 403, Msg: lockedLessonMsg}
	cb.lessonErrByID["prod_locked_les_2"] = &UpstreamError{Kind: "forbidden", Code: 403, Msg: lockedLessonMsg}
	cb.cntMu.Unlock()

	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/course/prod_locked/prefetch", nil)
	if code != http.StatusOK {
		t.Fatalf("start locked course prefetch: %d", code)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_, st, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/prod_locked/prefetch", nil)
		finalData = st["data"].(map[string]any)
		if finalData["status"] == "paused" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if finalData["status"] != "paused" || cb.hits("lesson:course:prod_locked_les_3") != 0 {
		t.Fatalf("expected paused after 2 consecutive forbidden lessons with 0 hits on lesson 3, got %+v hits3=%d", finalData, cb.hits("lesson:course:prod_locked_les_3"))
	}

	// 4. 验证运行中 DELETE /prefetch 可随时取消且 Server.Close() 零竞态泄漏
	cb.cntMu.Lock()
	cb.lessonErrByID = map[string]error{}
	cb.lessonDelay = 80 * time.Millisecond
	cb.cntMu.Unlock()
	srv.SetCoursePrefetchIntervalForTest(80 * time.Millisecond)

	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/course/prod_cancel/prefetch", nil)
	if code != http.StatusOK {
		t.Fatalf("start cancelable prefetch: %d", code)
	}
	code, delResp, _ := apiCall(t, ts.URL, http.MethodDelete, "/api/course/prod_cancel/prefetch", nil)
	if code != http.StatusOK || delResp["data"].(map[string]any)["stopped"] != true {
		t.Fatalf("stop course prefetch failed: %d %+v", code, delResp)
	}
}

func TestOdobBidirectionalIDAndSelfHealingManuscriptUpgrade(t *testing.T) {
	fullOdobAST := `[
		{"type":"header","level":2,"text":"引言：大脑不是一台精密计算机"},
		{"type":"paragraph","text":"在日常工作与学习中，我们常常责怪自己缺乏意志力，却忽略了大脑演化的底层逻辑。"},
		{"type":"elite","text":"核心洞察：顺应神经回路的设计，才能毫不费力地保持专注。"}
	]`

	var (
		mu             sync.Mutex
		upstreamHits   int
		topicHits      int
		articleInfoHit int
	)

	mockDedao := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		upstreamHits++
		mu.Unlock()

		isVIP := strings.Contains(r.Header.Get("Cookie"), "GAT=vip_secret_token")
		writeEnv := func(c int, e string, payload any) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			raw, _ := json.Marshal(payload)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"h": map[string]any{"c": c, "e": e},
				"c": json.RawMessage(raw),
			})
		}

		switch r.URL.Path {
		case "/api/pc/user/info":
			if !isVIP {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeEnv(0, "", map[string]any{
				"uid_hazy": "uid_vip_reader",
				"nickname": "听书会员",
				"avatar":   "https://piccdn2.umiwi.com/vip.png",
			})

		case "/pc/label/v2/algo/pc/product/list":
			writeEnv(0, "", map[string]any{
				"total":      1,
				"is_more":    0,
				"request_id": "req_odob",
				"product_list": []map[string]any{
					{
						"id_out":       "topic_known_2",
						"item_type":    13,
						"product_type": 13,
						"name":         "《掌控习惯》｜成甲解读",
						"intro":        "微习惯的复利奇迹",
						"alias_id":     "alias_known_2",
						"index_img":    "https://piccdn2.umiwi.com/habit.jpg",
						"duration":     1650,
					},
				},
			})

		case "/pc/odob/pc/audio/detail":
			mu.Lock()
			topicHits++
			mu.Unlock()
			tid := r.URL.Query().Get("topic_id_str")
			if tid == "topic_book_1" {
				writeEnv(0, "", map[string]any{
					"detail": map[string]any{
						"alias_id":        "alias_book_1",
						"topic_encode_id": "topic_book_1",
						"title":           "《自洽大脑》｜方希解读",
						"icon":            "https://piccdn2.umiwi.com/brain.jpg",
						"duration":        1828,
						"audio_summary":   "公开音频导读：停止大脑内耗的科学方案",
						"agency_detail":   map[string]any{"qcg_member_name": "方希"},
						"topic_summary": []map[string]any{
							{"title": "核心提纲", "sub_title": "第一部分：识别内耗\n第二部分：重建节律"},
						},
					},
				})
				return
			}
			writeEnv(0, "", map[string]any{"detail": map[string]any{}})

		case "/pc/odob/pc/audio/detail/alias":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["alias_id"] == "alias_book_1" {
				writeEnv(0, "", map[string]any{
					"audio_detail": map[string]any{
						"topic_encode_id": "topic_book_1",
						"alias_id":        "alias_book_1",
						"title":           "《自洽大脑》｜方希解读",
						"duration":        1828,
						"reader_name":     "方希",
						"mp3_play_url":    "https://cdn.example.com/brain.m3u8",
					},
				})
				return
			}
			writeEnv(0, "", map[string]any{"audio_detail": map[string]any{}})

		case "/pc/bauhinia/pc/article/info":
			mu.Lock()
			articleInfoHit++
			mu.Unlock()
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch body["audio_alias_id"] {
			case "alias_book_1":
				tok := ""
				if isVIP {
					tok = "tok_vip_manuscript_1"
				}
				writeEnv(0, "", map[string]any{
					"class_enid":       "topic_book_1",
					"article_title":    "《自洽大脑》｜方希解读",
					"dd_article_token": tok,
					"audio": map[string]any{
						"alias_id":     "alias_book_1",
						"title":        "《自洽大脑》｜方希解读",
						"mp3_play_url": "https://cdn.example.com/brain.m3u8",
						"duration":     1828,
						"reader_name":  "方希",
					},
				})
			case "alias_known_2":
				writeEnv(0, "", map[string]any{
					"class_enid":       "topic_known_2",
					"article_title":    "《掌控习惯》｜成甲解读",
					"dd_article_token": "tok_vip_manuscript_2",
					"audio": map[string]any{
						"alias_id":     "alias_known_2",
						"title":        "《掌控习惯》｜成甲解读",
						"mp3_play_url": "https://cdn.example.com/habit.m3u8",
						"duration":     1650,
						"reader_name":  "成甲",
					},
				})
			default:
				writeEnv(-1, "invalid alias_id", map[string]any{})
			}

		case "/pc/ddarticle/v1/article/get/v2":
			tok := r.URL.Query().Get("token")
			if tok == "tok_vip_manuscript_1" || tok == "tok_vip_manuscript_2" {
				writeEnv(0, "", map[string]any{"content": fullOdobAST})
				return
			}
			writeEnv(-1, "unauthorized", map[string]any{})

		default:
			http.NotFound(w, r)
		}
	}))
	defer mockDedao.Close()

	dataDir := t.TempDir()
	backend, err := NewDedaoBackend(dataDir)
	if err != nil {
		t.Fatalf("NewDedaoBackend: %v", err)
	}
	backend.SetBaseURLForTest(mockDedao.URL)

	srv, err := New(Config{
		DataDir:                      dataDir,
		Backend:                      backend,
		AllowLoopbackUpstreamForTest: true,
	})
	if err != nil {
		t.Fatalf("New Server: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()

	getUpstreamHits := func() (total, topic, artInfo int) {
		mu.Lock()
		defer mu.Unlock()
		return upstreamHits, topicHits, articleInfoHit
	}

	// 1. 未登录状态下通过商品 topic_encode_id 请求听书：自动反查 alias_id 并落盘公开导读摘要（isSummaryFallback=true, contentCached=false）
	code, anonResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/odob/topic_book_1", nil)
	if code != http.StatusOK {
		t.Fatalf("anon GET /api/lesson/odob/topic_book_1: %d %+v", code, anonResp)
	}
	anonData := anonResp["data"].(map[string]any)
	if anonData["isSummaryFallback"] != true || anonData["hasFullManuscript"] == true {
		t.Fatalf("expected isSummaryFallback=true on anon odob, got %+v", anonData)
	}
	if anonData["lesson"].(map[string]any)["contentCached"] != false {
		t.Fatalf("expected lesson.contentCached=false for summary fallback, got %+v", anonData["lesson"])
	}

	// 匿名态二次请求（无论传 topic_book_1 还是 alias_book_1）：100% 命中 SQLite，上游命中增量为 0！
	hitsBeforeAnonRepeat, _, _ := getUpstreamHits()
	for _, id := range []string{"topic_book_1", "alias_book_1"} {
		code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/lesson/odob/"+id, nil)
		if code != http.StatusOK {
			t.Fatalf("anon cached GET %s: %d", id, code)
		}
	}
	if totalAfter, _, _ := getUpstreamHits(); totalAfter != hitsBeforeAnonRepeat {
		t.Fatalf("expected 0 upstream hits on anon repeat for topic & alias, got %d -> %d", hitsBeforeAnonRepeat, totalAfter)
	}

	// 2. 登录 VIP 账号后再次打开同一本听书（不传 refresh=1！）：自动自愈升级拉取完整听书逐字文稿 AST 并覆盖落盘
	code, loginResp, _ := apiCall(t, ts.URL, http.MethodPost, "/api/auth/cookie", map[string]any{
		"cookie": "GAT=vip_secret_token; csrfToken=fake_csrf",
	})
	if code != http.StatusOK || loginResp["data"].(map[string]any)["loggedIn"] != true {
		t.Fatalf("login VIP failed: %d %+v", code, loginResp)
	}

	code, vipResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/odob/topic_book_1", nil)
	if code != http.StatusOK {
		t.Fatalf("vip self-heal GET /api/lesson/odob/topic_book_1: %d %+v", code, vipResp)
	}
	vipData := vipResp["data"].(map[string]any)
	if vipData["hasFullManuscript"] != true || vipData["isSummaryFallback"] == true {
		t.Fatalf("expected self-healed full manuscript (hasFullManuscript=true, isSummaryFallback=false), got %+v", vipData)
	}
	if vipData["lesson"].(map[string]any)["contentCached"] != true {
		t.Fatalf("expected lesson.contentCached=true after full manuscript upgrade, got %+v", vipData["lesson"])
	}
	vipBlocks := vipData["blocks"].([]any)
	if len(vipBlocks) != 3 || vipBlocks[2].(map[string]any)["type"] != "elite" {
		t.Fatalf("expected 3 full AST blocks with elite highlight, got %+v", vipBlocks)
	}

	// 3. 升级完成后，无论通过 topic_encode_id 还是 alias_id 再次请求，上游 HTTP 命中次数增量严格为 0！
	hitsBeforeVIPRepeat, _, _ := getUpstreamHits()
	for _, id := range []string{"topic_book_1", "alias_book_1"} {
		code, rBody, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/odob/"+id, nil)
		if code != http.StatusOK || rBody["data"].(map[string]any)["hasFullManuscript"] != true {
			t.Fatalf("cached full manuscript GET %s failed: %d %+v", id, code, rBody)
		}
	}
	if totalAfter, _, _ := getUpstreamHits(); totalAfter != hitsBeforeVIPRepeat {
		t.Fatalf("expected 0 upstream hits after full manuscript upgrade, got %d -> %d", hitsBeforeVIPRepeat, totalAfter)
	}

	// 4. 当官方全库列表已把 {enid: topic_known_2, aliasId: alias_known_2} 落盘 products 后，
	// 请求 GET /api/lesson/odob/topic_known_2 直接复用本地 alias_known_2 调 article/info，0 次多余的 OdobAudioDetail 请求！
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/catalog/products?productType=13", nil)
	if code != http.StatusOK {
		t.Fatalf("load catalog odob products: %d", code)
	}
	_, topicBeforeKnown, _ := getUpstreamHits()
	code, knownResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/odob/topic_known_2", nil)
	if code != http.StatusOK || knownResp["data"].(map[string]any)["hasFullManuscript"] != true {
		t.Fatalf("GET /api/lesson/odob/topic_known_2 failed: %d %+v", code, knownResp)
	}
	if _, topicAfterKnown, _ := getUpstreamHits(); topicAfterKnown != topicBeforeKnown {
		t.Fatalf("expected 0 OdobAudioDetail calls when products table already holds alias_id, got %d -> %d", topicBeforeKnown, topicAfterKnown)
	}

	// 5. 模拟用户历史旧版 learn.db 中遗留无 hasFullManuscript 字段的旧缓存行：已登录访问时同样自动自愈升级
	_ = srv.DB().SaveLessonContent(db.ArticleRow{
		Kind:         "odob",
		Enid:         "alias_known_2",
		ProductEnid:  "topic_known_2",
		AudioAliasID: "alias_known_2",
		Title:        "旧版遗留摘要",
		PlainText:    "旧版短短一行",
		DetailJSON:   `{"productEnid":"topic_known_2","author":"成甲"}`,
	}, []db.Block{{Type: "paragraph", Text: "旧版短短一行"}})

	code, legacyHealed, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/odob/alias_known_2", nil)
	if code != http.StatusOK || legacyHealed["data"].(map[string]any)["hasFullManuscript"] != true || len(legacyHealed["data"].(map[string]any)["blocks"].([]any)) != 3 {
		t.Fatalf("expected legacy odob row without hasFullManuscript to self-heal, got %d %+v", code, legacyHealed)
	}
}

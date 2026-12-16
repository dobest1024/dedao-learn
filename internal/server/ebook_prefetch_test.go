package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"dedao-learn/internal/db"
)

type recordedPageCall struct {
	Enid      string
	ChapterID string
	Index     int
	Width     int
}

type prefetchTestBackend struct {
	*fakeBackend

	mu             sync.Mutex
	detailCalls    map[string]int
	ebookDetails   map[string]*EbookDetail
	ebookInfos     map[string]*EbookInfo
	pageCalls      []recordedPageCall
	chunksByChIdx  map[string]map[int]*EbookChunk
	rateWait       time.Duration
	nextPagesErr   error
	onBeforePages  func(call recordedPageCall)
}

func newPrefetchTestBackend() *prefetchTestBackend {
	return &prefetchTestBackend{
		fakeBackend:   newFakeBackend("https://cdn.example.com"),
		detailCalls:   map[string]int{},
		ebookDetails:  map[string]*EbookDetail{},
		ebookInfos:    map[string]*EbookInfo{},
		chunksByChIdx: map[string]map[int]*EbookChunk{},
	}
}

func (b *prefetchTestBackend) EbookRateWait() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rateWait
}

func (b *prefetchTestBackend) EbookDetail(enid string) (*EbookDetail, error) {
	b.mu.Lock()
	b.detailCalls[enid]++
	det, ok := b.ebookDetails[enid]
	b.mu.Unlock()
	if ok {
		cp := *det
		return &cp, nil
	}
	return b.fakeBackend.EbookDetail(enid)
}

func (b *prefetchTestBackend) EbookInfo(enid string) (*EbookInfo, error) {
	b.mu.Lock()
	info, ok := b.ebookInfos[enid]
	b.mu.Unlock()
	if ok {
		cp := *info
		return &cp, nil
	}
	return b.fakeBackend.EbookInfo(enid)
}

func (b *prefetchTestBackend) EbookPages(enid, chapterID string, index int, layout EbookLayout) (*EbookChunk, error) {
	call := recordedPageCall{
		Enid:      enid,
		ChapterID: chapterID,
		Index:     index,
		Width:     layout.Width,
	}
	b.mu.Lock()
	hook := b.onBeforePages
	b.mu.Unlock()
	if hook != nil {
		hook(call)
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	b.pageCalls = append(b.pageCalls, call)
	if b.nextPagesErr != nil {
		return nil, b.nextPagesErr
	}
	if byIdx, ok := b.chunksByChIdx[chapterID]; ok {
		if ch, ok2 := byIdx[index]; ok2 {
			cp := *ch
			cp.Pages = append([]EbookPage(nil), ch.Pages...)
			return &cp, nil
		}
	}
	return &EbookChunk{
		Pages: []EbookPage{
			{
				SVG:    fmt.Sprintf("<svg viewBox='0 0 %d %d'><text x='20' y='40'>%s-%d</text></svg>", layout.Width, layout.Height, chapterID, index),
				Width:  float64(layout.Width),
				Height: float64(layout.Height),
			},
		},
		IsEnd:     true,
		NextIndex: index + 20,
	}, nil
}

func TestStatsSelfHealsOrphanEbookAndPreservesInLibrary(t *testing.T) {
	dataDir := t.TempDir()
	tb := newPrefetchTestBackend()
	tb.setActive(UserInfo{UIDHazy: "u_local", Nickname: "细品读者"})

	const orphanEnid = "ORa2P4NNLqmQPG2178z5gvkDndlOxWyYrMGWajK6BEVXYRrJpA9M4oybeZpqAKQg"
	tb.ebookDetails[orphanEnid] = &EbookDetail{
		Enid:    orphanEnid,
		Title:   "自洽大脑：神经系统的演化与智慧",
		Author:  "神经科学家",
		Cover:   "https://pic.dedao.cn/ebook/autonomy-cover.jpg",
		Intro:   "探索没有中央指挥官的大脑如何涌现秩序",
		CanRead: true,
		Chapters: []EbookChapter{
			{ChapterID: "ch_0", Title: "序言", Index: 0},
			{ChapterID: "ch_1", Title: "第一章", Index: 1},
		},
	}
	tb.ebookDetails["eb_in_shelf"] = &EbookDetail{
		Enid:   "eb_in_shelf",
		Title:  "思考，快与慢",
		Author: "丹尼尔·卡尼曼",
		Cover:  "https://pic.dedao.cn/ebook/fast-slow.jpg",
		IsBuy:  true,
	}

	srv, err := New(Config{
		DataDir: dataDir,
		Backend: tb,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. 已购书架中原本存在 eb_in_shelf（in_library=1，但初始无封面）
	if err := srv.DB().SyncProducts("ebook", []db.Product{
		{Enid: "eb_in_shelf", Category: "ebook", Kind: "ebook", Title: "思考，快与慢", Author: "丹尼尔·卡尼曼", Cover: ""},
	}); err != nil {
		t.Fatalf("SyncProducts: %v", err)
	}

	// 2. 模拟历史脏现场：study_pulses 中仅有 65 位原始 enid，products 表中完全没有 orphanEnid
	if err := srv.DB().RecordPulse(orphanEnid, "ch_1", "ebook", 180); err != nil {
		t.Fatalf("RecordPulse orphan: %v", err)
	}
	if err := srv.DB().RecordPulse("eb_in_shelf", "ch_a", "ebook", 90); err != nil {
		t.Fatalf("RecordPulse shelf: %v", err)
	}
	if _, err := srv.DB().GetProduct(orphanEnid); err == nil {
		t.Fatalf("expected orphanEnid to be absent from products before stats self-heal")
	}

	// 3. 调用 GET /api/stats：当场通过 EbookDetail 自愈回填真实书名、高清封面与 category:"ebook"
	code, res, _ := apiCall(t, ts.URL, http.MethodGet, "/api/stats", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/stats status=%d res=%v", code, res)
	}
	data, _ := res["data"].(map[string]any)
	topRaw, _ := data["topProducts"].([]any)
	if len(topRaw) != 2 {
		t.Fatalf("expected 2 topProducts, got %d (%v)", len(topRaw), topRaw)
	}

	first, _ := topRaw[0].(map[string]any)
	if first["enid"] != orphanEnid {
		t.Fatalf("expected top[0].enid=%s, got %v", orphanEnid, first["enid"])
	}
	if first["title"] != "自洽大脑：神经系统的演化与智慧" {
		t.Fatalf("expected healed title, got %v", first["title"])
	}
	if first["cover"] != "https://pic.dedao.cn/ebook/autonomy-cover.jpg" {
		t.Fatalf("expected healed cover, got %v", first["cover"])
	}
	if first["category"] != "ebook" || first["modality"] != "ebook" {
		t.Fatalf("expected category=ebook & modality=ebook, got category=%v modality=%v", first["category"], first["modality"])
	}

	// 4. 验证 SQLite products 已持久化该书，且未购孤儿书 in_library=0 不污染已购书架，已购书 eb_in_shelf 仍保持 in_library=1
	healedProd, err := srv.DB().GetProduct(orphanEnid)
	if err != nil {
		t.Fatalf("GetProduct(orphanEnid) after heal: %v", err)
	}
	if healedProd.Title != "自洽大脑：神经系统的演化与智慧" || healedProd.Category != "ebook" || healedProd.Cover == "" {
		t.Fatalf("unexpected healed product in DB: %+v", healedProd)
	}
	if healedProd.LastStudiedAt <= 0 {
		t.Fatalf("expected LastStudiedAt touched from pulse timestamp, got %d", healedProd.LastStudiedAt)
	}

	shelfBooks, err := srv.DB().ListProducts("ebook")
	if err != nil {
		t.Fatalf("ListProducts(ebook): %v", err)
	}
	if len(shelfBooks) != 1 || shelfBooks[0].Enid != "eb_in_shelf" {
		t.Fatalf("expected shelf to contain only eb_in_shelf (in_library=1 preserved, orphan in_library=0 excluded), got %+v", shelfBooks)
	}
	if shelfBooks[0].Cover != "https://pic.dedao.cn/ebook/fast-slow.jpg" {
		t.Fatalf("expected eb_in_shelf cover healed while keeping in_library=1, got %+v", shelfBooks[0])
	}

	// 5. 二次调用 GET /api/stats 应 100% 走 SQLite 本地缓存（0 次额外 EbookDetail 请求）
	tb.mu.Lock()
	callsAfterFirst := tb.detailCalls[orphanEnid]
	tb.mu.Unlock()
	if callsAfterFirst != 1 {
		t.Fatalf("expected 1 EbookDetail call on first stats heal, got %d", callsAfterFirst)
	}
	code2, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/stats", nil)
	if code2 != http.StatusOK {
		t.Fatalf("second GET /api/stats status=%d", code2)
	}
	tb.mu.Lock()
	callsAfterSecond := tb.detailCalls[orphanEnid]
	tb.mu.Unlock()
	if callsAfterSecond != 1 {
		t.Fatalf("expected 0 extra EbookDetail calls on second stats request, got %d total", callsAfterSecond)
	}

	// 6. 验证直接打开 EbookInfo（当 EbookInfo 缺少封面时自动结合 EbookDetail 补齐）立即落盘 products 并更新最近在学
	const directBook = "eb_direct_open"
	tb.ebookInfos[directBook] = &EbookInfo{
		Title:    "穷查理宝典",
		Author:   "彼得·考夫曼",
		Cover:    "", // 模拟 EbookInfo 未带封面
		Chapters: []EbookChapter{{ChapterID: "c1", Title: "第一章", Index: 0}},
	}
	tb.ebookDetails[directBook] = &EbookDetail{
		Enid:   directBook,
		Title:  "穷查理宝典",
		Author: "彼得·考夫曼",
		Cover:  "https://pic.dedao.cn/ebook/charlie.jpg",
	}
	code3, infoRes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/"+directBook+"/info", nil)
	if code3 != http.StatusOK {
		t.Fatalf("GET /api/ebook/%s/info status=%d res=%v", directBook, code3, infoRes)
	}
	directProd, err := srv.DB().GetProduct(directBook)
	if err != nil {
		t.Fatalf("GetProduct(directBook): %v", err)
	}
	if directProd.Title != "穷查理宝典" || directProd.Cover != "https://pic.dedao.cn/ebook/charlie.jpg" || directProd.LastStudiedAt <= 0 {
		t.Fatalf("unexpected directBook product: %+v", directProd)
	}
}

func TestEbookPrefetchRingOrderSkipCachedAndPersistence(t *testing.T) {
	dataDir := t.TempDir()
	tb := newPrefetchTestBackend()
	tb.setActive(UserInfo{UIDHazy: "u_local", Nickname: "细品读者"})

	const bookEnid = "eb_ring_book"
	chapters := []EbookChapter{
		{ChapterID: "ch_0", Title: "封面", Index: 0},
		{ChapterID: "ch_1", Title: "第一章（长章两批）", Index: 1},
		{ChapterID: "ch_2", Title: "第二章", Index: 2},
		{ChapterID: "ch_3", Title: "第三章（已提前缓存）", Index: 3},
	}
	tb.ebookInfos[bookEnid] = &EbookInfo{
		Title:    "环形预取测试书",
		Author:   "测试作者",
		Cover:    "https://pic.dedao.cn/ebook/ring.jpg",
		Chapters: chapters,
	}
	// ch_1 拆为两批：index=0 (20页, IsEnd=false, NextIndex=20) + index=20 (8页, IsEnd=true, NextIndex=40)
	mkPages := func(n int) []EbookPage {
		out := make([]EbookPage, n)
		for i := range out {
			out[i] = EbookPage{SVG: "<svg viewBox='0 0 820 832'></svg>", Width: 820, Height: 832}
		}
		return out
	}
	tb.chunksByChIdx["ch_1"] = map[int]*EbookChunk{
		0:  {Pages: mkPages(20), IsEnd: false, NextIndex: 20},
		20: {Pages: mkPages(8), IsEnd: true, NextIndex: 40},
	}
	tb.chunksByChIdx["ch_0"] = map[int]*EbookChunk{
		0: {Pages: mkPages(2), IsEnd: true, NextIndex: 20},
	}
	tb.chunksByChIdx["ch_2"] = map[int]*EbookChunk{
		0: {Pages: mkPages(5), IsEnd: true, NextIndex: 20},
	}
	tb.chunksByChIdx["ch_3"] = map[int]*EbookChunk{
		0: {Pages: mkPages(4), IsEnd: true, NextIndex: 20},
	}

	srv, err := New(Config{DataDir: dataDir, Backend: tb})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 模拟用户从第 K=1 章打开阅读器，首屏 index=0 已加载，且 ch_3 曾在历史会话中完整缓存过
	code, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/"+bookEnid+"/pages?chapterId=ch_1&index=0&w=820&h=832&fs=16&fl=2&ff=pingfang", nil)
	if code != http.StatusOK {
		t.Fatalf("foreground ch_1 index=0 failed: %d", code)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/ebook/"+bookEnid+"/pages?chapterId=ch_3&index=0&w=820&h=832&fs=16&fl=2&ff=pingfang", nil)
	if code != http.StatusOK {
		t.Fatalf("seed ch_3 index=0 failed: %d", code)
	}

	// 清空计数后启动从 K=1 开始的全书后台静默预取
	tb.mu.Lock()
	tb.pageCalls = nil
	tb.mu.Unlock()

	code, startRes, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ebook/"+bookEnid+"/prefetch", map[string]any{
		"startChapterIndex": 1,
		"w":                 820,
		"h":                 832,
		"fs":                16,
		"fl":                2,
		"ff":                "pingfang",
		"chapters":          chapters,
	})
	if code != http.StatusOK {
		t.Fatalf("POST prefetch status=%d res=%v", code, startRes)
	}

	// 等待预取完成
	var finalData map[string]any
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c, pollRes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/"+bookEnid+"/prefetch?w=820&h=832&fs=16&fl=2&ff=pingfang", nil)
		if c != http.StatusOK {
			t.Fatalf("GET prefetch status=%d", c)
		}
		d, _ := pollRes["data"].(map[string]any)
		if d["status"] == "done" {
			finalData = d
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if finalData == nil {
		t.Fatalf("timed out waiting for prefetch to finish")
	}

	// 验证环形顺序：先补齐当前 K=1 剩余分片 ch_1(20) -> 再拉 K+1 即 ch_2(0) -> 跳过已完整缓存的 ch_3 -> 回绕拉 ch_0(0)
	tb.mu.Lock()
	gotCalls := append([]recordedPageCall(nil), tb.pageCalls...)
	tb.mu.Unlock()

	wantCalls := []recordedPageCall{
		{Enid: bookEnid, ChapterID: "ch_1", Index: 20, Width: 820},
		{Enid: bookEnid, ChapterID: "ch_2", Index: 0, Width: 820},
		{Enid: bookEnid, ChapterID: "ch_0", Index: 0, Width: 820},
	}
	if !reflect.DeepEqual(gotCalls, wantCalls) {
		t.Fatalf("unexpected ring prefetch call sequence:\ngot:  %+v\nwant: %+v", gotCalls, wantCalls)
	}

	if int(finalData["cachedChapters"].(float64)) != 4 || int(finalData["totalChapters"].(float64)) != 4 {
		t.Fatalf("expected 4/4 cachedChapters, got %v", finalData)
	}
	if int(finalData["cachedPages"].(float64)) != 20+8+2+5+4 {
		t.Fatalf("expected 39 cachedPages, got %v", finalData["cachedPages"])
	}

	// 停止后台任务后（无活跃 goroutine），GET /prefetch 依然能由 SQLite 实时算出 status:"done"
	_, _, _ = apiCall(t, ts.URL, http.MethodDelete, "/api/ebook/"+bookEnid+"/prefetch", nil)
	_, coldPoll, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/"+bookEnid+"/prefetch?w=820&h=832&fs=16&fl=2&ff=pingfang", nil)
	coldData, _ := coldPoll["data"].(map[string]any)
	if coldData["status"] != "done" || int(coldData["cachedChapters"].(float64)) != 4 {
		t.Fatalf("expected SQLite cold status=done (4/4), got %v", coldData)
	}

	// 此时前台打开任意章节均 100% 命中本地 SQLite (cached: true)，上游零请求
	_, pgRes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/"+bookEnid+"/pages?chapterId=ch_2&index=0&w=820&h=832&fs=16&fl=2&ff=pingfang", nil)
	pgData, _ := pgRes["data"].(map[string]any)
	if pgData["cached"] != true {
		t.Fatalf("expected ch_2 cached=true, got %v", pgData)
	}
	tb.mu.Lock()
	afterHits := len(tb.pageCalls)
	tb.mu.Unlock()
	if afterHits != len(wantCalls) {
		t.Fatalf("expected 0 extra upstream calls when reading prefetched chapter, got %d", afterHits-len(wantCalls))
	}
}

func TestEbookPrefetchLayoutCancelPreemptionCircuitBreakerAndClose(t *testing.T) {
	dataDir := t.TempDir()
	tb := newPrefetchTestBackend()
	tb.setActive(UserInfo{UIDHazy: "u_local", Nickname: "细品读者"})

	const bookEnid = "eb_cancel_book"
	chapters := []EbookChapter{
		{ChapterID: "c0", Title: "第 0 章", Index: 0},
		{ChapterID: "c1", Title: "第 1 章", Index: 1},
		{ChapterID: "c2", Title: "第 2 章", Index: 2},
	}

	srv, err := New(Config{DataDir: dataDir, Backend: tb})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. 测试切换版式（w=820 -> w=1160）自动取消旧任务
	startedW820 := make(chan struct{})
	releaseW820 := make(chan struct{})
	var once820 sync.Once
	tb.onBeforePages = func(call recordedPageCall) {
		if call.Width == 820 {
			once820.Do(func() {
				close(startedW820)
				<-releaseW820
			})
		}
	}

	code, _, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ebook/"+bookEnid+"/prefetch", map[string]any{
		"startChapterIndex": 0,
		"w":                 820,
		"h":                 832,
		"fs":                16,
		"fl":                2,
		"ff":                "pingfang",
		"chapters":          chapters,
	})
	if code != http.StatusOK {
		t.Fatalf("start w=820 prefetch failed: %d", code)
	}
	<-startedW820

	// 用户切换到全面撑开版式 w=1160：旧版式任务应立即被取消，不再继续拉 c1/c2 的 w=820
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/ebook/"+bookEnid+"/prefetch", map[string]any{
		"startChapterIndex": 1,
		"w":                 1160,
		"h":                 848,
		"fs":                16,
		"fl":                2,
		"ff":                "pingfang",
		"chapters":          chapters,
	})
	if code != http.StatusOK {
		t.Fatalf("start w=1160 prefetch failed: %d", code)
	}
	close(releaseW820)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_, pollRes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/"+bookEnid+"/prefetch?w=1160&h=848&fs=16&fl=2&ff=pingfang", nil)
		d, _ := pollRes["data"].(map[string]any)
		if d["status"] == "done" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	tb.mu.Lock()
	var w820Count, w1160Count int
	for _, c := range tb.pageCalls {
		if c.Width == 820 {
			w820Count++
		}
		if c.Width == 1160 {
			w1160Count++
		}
	}
	tb.onBeforePages = nil
	tb.mu.Unlock()

	if w820Count != 1 {
		t.Fatalf("expected old w=820 prefetch cancelled after 1 in-flight chunk, got %d calls", w820Count)
	}
	if w1160Count != 3 {
		t.Fatalf("expected new w=1160 prefetch to cache all 3 chapters, got %d calls", w1160Count)
	}

	// 2. 测试风控熔断保护（遇到 429 rate_limited 立即标记 status="paused"，绝不死循环重试）
	tb.mu.Lock()
	tb.pageCalls = nil
	tb.nextPagesErr = &UpstreamError{Kind: "rate_limited", Code: 429, Msg: "请求过于频繁"}
	tb.mu.Unlock()

	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/ebook/eb_rate_limit/prefetch", map[string]any{
		"startChapterIndex": 0,
		"w":                 720,
		"h":                 960,
		"fs":                18,
		"fl":                2,
		"ff":                "pingfang",
		"chapters":          chapters,
	})
	if code != http.StatusOK {
		t.Fatalf("start rate_limited prefetch failed: %d", code)
	}

	var pausedData map[string]any
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, pollRes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/eb_rate_limit/prefetch?w=720&h=960&fs=18&fl=2&ff=pingfang", nil)
		d, _ := pollRes["data"].(map[string]any)
		if d["status"] == "paused" {
			pausedData = d
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if pausedData == nil {
		t.Fatalf("expected prefetch to pause on 429 rate_limited")
	}
	time.Sleep(40 * time.Millisecond)
	tb.mu.Lock()
	rlCalls := len(tb.pageCalls)
	tb.nextPagesErr = nil
	// 3. 模拟长限流等待（10 秒）期间调用 srv.Close()，验证可立即取消退出无泄漏
	tb.rateWait = 10 * time.Second
	tb.mu.Unlock()

	if rlCalls != 1 {
		t.Fatalf("expected circuit breaker to stop after exactly 1 failed 429 call, got %d", rlCalls)
	}

	_, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/ebook/eb_close_race/prefetch", map[string]any{
		"startChapterIndex": 0,
		"w":                 720,
		"h":                 960,
		"fs":                16,
		"fl":                2,
		"ff":                "pingfang",
		"chapters":          chapters,
	})

	closeStart := time.Now()
	if err := srv.Close(); err != nil {
		t.Fatalf("srv.Close(): %v", err)
	}
	if elapsed := time.Since(closeStart); elapsed > 1*time.Second {
		t.Fatalf("expected srv.Close() to cancel prefetch timer immediately, took %v", elapsed)
	}
}

func TestEbookPrefetchForegroundPreemptionAndCursorRedirect(t *testing.T) {
	dataDir := t.TempDir()
	tb := newPrefetchTestBackend()
	tb.setActive(UserInfo{UIDHazy: "u_local", Nickname: "细品读者"})

	const bookEnid = "eb_preempt_book"
	chapters := []EbookChapter{
		{ChapterID: "p0", Title: "第 0 章", Index: 0},
		{ChapterID: "p1", Title: "第 1 章", Index: 1},
		{ChapterID: "p2", Title: "第 2 章", Index: 2},
		{ChapterID: "p3", Title: "第 3 章", Index: 3},
		{ChapterID: "p4", Title: "第 4 章", Index: 4},
	}

	srv, err := New(Config{DataDir: dataDir, Backend: tb})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 先让前台阻塞在读取 p3（模拟用户手动切到 p3 正在拉首屏）
	fgEntered := make(chan struct{})
	fgRelease := make(chan struct{})
	var fgOnce sync.Once
	tb.onBeforePages = func(call recordedPageCall) {
		if call.ChapterID == "p3" {
			fgOnce.Do(func() {
				close(fgEntered)
				<-fgRelease
			})
		}
	}

	fgDone := make(chan struct{})
	go func() {
		defer close(fgDone)
		code, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/"+bookEnid+"/pages?chapterId=p3&index=0&w=820&h=832&fs=16&fl=2&ff=pingfang", nil)
		if code != http.StatusOK {
			t.Errorf("foreground GET pages status=%d", code)
		}
	}()
	<-fgEntered

	// 此时前台正在飞行中（fgInFlight == 1），启动后台预取（最初指向 0，随后重定向到 3）：后台必须主动礼让，不得抢发请求
	code, _, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ebook/"+bookEnid+"/prefetch", map[string]any{
		"startChapterIndex": 0,
		"w":                 820,
		"h":                 832,
		"fs":                16,
		"fl":                2,
		"ff":                "pingfang",
		"chapters":          chapters,
	})
	if code != http.StatusOK {
		t.Fatalf("POST prefetch start=0 failed: %d", code)
	}
	// 动态将预取游标重定向到第 3 章（p3）
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/ebook/"+bookEnid+"/prefetch", map[string]any{
		"startChapterIndex": 3,
		"w":                 820,
		"h":                 832,
		"fs":                16,
		"fl":                2,
		"ff":                "pingfang",
		"chapters":          chapters,
	})
	if code != http.StatusOK {
		t.Fatalf("POST prefetch redirect=3 failed: %d", code)
	}

	time.Sleep(45 * time.Millisecond)
	tb.mu.Lock()
	callsWhileFgInFlight := len(tb.pageCalls)
	tb.mu.Unlock()
	if callsWhileFgInFlight != 0 {
		t.Fatalf("expected 0 background EbookPages calls while foreground request is in flight, got %d", callsWhileFgInFlight)
	}

	// 释放前台请求后，后台预取应从重定向后的游标 3 继续：p3 已由前台落盘跳过 -> p4 -> p0 -> p1 -> p2
	close(fgRelease)
	<-fgDone

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_, pollRes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/"+bookEnid+"/prefetch?w=820&h=832&fs=16&fl=2&ff=pingfang", nil)
		d, _ := pollRes["data"].(map[string]any)
		if d["status"] == "done" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	tb.mu.Lock()
	gotIDs := make([]string, 0, len(tb.pageCalls))
	for _, c := range tb.pageCalls {
		gotIDs = append(gotIDs, c.ChapterID)
	}
	tb.mu.Unlock()

	wantIDs := []string{"p3", "p4", "p0", "p1", "p2"}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Fatalf("unexpected preempted + redirected chapter sequence:\ngot:  %v\nwant: %v", gotIDs, wantIDs)
	}
}

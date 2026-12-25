package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"dedao-learn/internal/db"
	"dedao-learn/internal/dedao"
)

// ───────────────────────── FakeBackend ─────────────────────────

type fakeQR struct {
	mu    sync.Mutex
	polls int
	fb    *fakeBackend
}

func (q *fakeQR) Image() string    { return "data:image/png;base64,iVBORw0KGgo=" }
func (q *fakeQR) ExpiresAt() int64 { return time.Now().Add(5 * time.Minute).Unix() }
func (q *fakeQR) Check() (int, string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.polls++
	if q.polls == 1 {
		return 0, "", nil
	}
	return 1, "GAT=fake_qr_gat", nil
}

type fakeBackend struct {
	mu          sync.Mutex
	activeUID   string
	users       map[string]UserInfo
	mediaServer string
	ebookHits   int
}

func newFakeBackend(mediaServer string) *fakeBackend {
	return &fakeBackend{
		users: map[string]UserInfo{
			"u_local": {UIDHazy: "u_local", Nickname: "细品读者", Avatar: "https://pic.example.com/u.png", TodayStudyTime: 900, StudySerialDays: 7},
		},
		mediaServer: mediaServer,
	}
}

func (f *fakeBackend) setActive(u UserInfo) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.users[u.UIDHazy] = u
	f.activeUID = u.UIDHazy
}

func (f *fakeBackend) LoggedIn() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.activeUID != ""
}

func (f *fakeBackend) CurrentUser() (*UserInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.activeUID == "" {
		return nil, ErrNotLoggedIn
	}
	u := f.users[f.activeUID]
	return &u, nil
}

func (f *fakeBackend) Accounts() []AccountInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []AccountInfo
	for id, u := range f.users {
		out = append(out, AccountInfo{UIDHazy: id, Name: u.Nickname, Avatar: u.Avatar, Active: id == f.activeUID})
	}
	return out
}

func (f *fakeBackend) StartQRLogin() (QRFlow, error) {
	return &fakeQR{fb: f}, nil
}

func (f *fakeBackend) LoginWithCookie(raw string) (*UserInfo, error) {
	if !strings.Contains(raw, "GAT=") {
		return nil, &UpstreamError{Kind: "unauthorized", Code: 401, Msg: "Cookie 无效"}
	}
	u := UserInfo{UIDHazy: "u_cookie", Nickname: "Cookie读者"}
	f.setActive(u)
	return &u, nil
}

func (f *fakeBackend) SwitchAccount(uid string) (*UserInfo, error) {
	f.mu.Lock()
	u, ok := f.users[uid]
	if !ok {
		f.mu.Unlock()
		return nil, &UpstreamError{Kind: "not_found", Code: 404, Msg: "目标账号不存在"}
	}
	f.activeUID = uid
	f.mu.Unlock()
	return &u, nil
}

func (f *fakeBackend) Logout(_ string) error {
	f.mu.Lock()
	f.activeUID = ""
	f.mu.Unlock()
	return nil
}

func (f *fakeBackend) Categories() ([]CategoryCount, error) {
	return []CategoryCount{
		{Category: "bauhinia", Name: "课程", Count: 1},
		{Category: "odob", Name: "听书", Count: 0},
		{Category: "ebook", Name: "电子书", Count: 1},
	}, nil
}

func (f *fakeBackend) Products(category string) ([]db.Product, error) {
	if category == "bauhinia" {
		return []db.Product{
			{Enid: "prod_econ", Category: "bauhinia", Kind: "course", Title: "薛兆丰的经济学讲义", Author: "薛兆丰", Intro: "建立地道的经济学思维", TotalCount: 2, PublishCount: 2, IsFinished: true},
		}, nil
	}
	if category == "ebook" {
		return []db.Product{
			{Enid: "eb_1", Category: "ebook", Kind: "ebook", Title: "思考，快与慢", Author: "丹尼尔·卡尼曼"},
		}, nil
	}
	return []db.Product{}, nil
}

func (f *fakeBackend) Recent() ([]RecentEntry, error) {
	return []RecentEntry{
		{Enid: "prod_econ", Category: "bauhinia", Title: "薛兆丰的经济学讲义", LastStudiedAt: 1700000000, Progress: 50},
	}, nil
}

func (f *fakeBackend) CatalogFilter(_ CatalogQuery) (*CatalogFilter, error) {
	return &CatalogFilter{
		Total: 3,
		ProductTypes: []CatalogOption{
			{Name: "全部", Value: "0"},
			{Name: "课程", Value: "66"},
			{Name: "听书", Value: "13"},
			{Name: "电子书", Value: "2"},
		},
		Navigations: []CatalogOption{
			{Name: "全部分类", Value: ""},
			{Name: "经济学", Value: "nav_econ", SubOptions: []CatalogOption{{Name: "全部", Value: ""}, {Name: "市场经济", Value: "sub_mkt"}}},
		},
		Sorts: []CatalogOption{
			{Name: "最热", Value: "HOT"},
			{Name: "最新", Value: "NEW"},
		},
	}, nil
}

func (f *fakeBackend) CatalogProducts(q CatalogQuery) (*CatalogPage, error) {
	all := []CatalogItem{
		{Enid: "prod_econ", Kind: "course", ItemType: 66, ProductType: 66, Title: "薛兆丰的经济学讲义", Intro: "建立地道的经济学思维", Author: "薛兆丰·经济学者", EpisodeCount: 2, PriceDesc: "讲", Score: "4.9", LearnCount: 600000},
		{Enid: "odob_brain", Kind: "odob", ItemType: 13, ProductType: 13, Title: "《自洽大脑》| 方希解读", Intro: "大脑里没有指挥中心", Author: "方希解读", Duration: 1828, Score: "4.9", AliasID: "alias_brain"},
		{Enid: "eb_1", Kind: "ebook", ItemType: 2, ProductType: 2, Title: "思考，快与慢", Intro: "系统1与系统2", Author: "丹尼尔·卡尼曼", Score: "4.8"},
	}
	var filtered []CatalogItem
	for _, it := range all {
		switch q.ProductType {
		case "66":
			if it.Kind != "course" {
				continue
			}
		case "13":
			if it.Kind != "odob" && it.Kind != "odobGroup" {
				continue
			}
		case "2":
			if it.Kind != "ebook" {
				continue
			}
		}
		filtered = append(filtered, it)
	}
	return &CatalogPage{
		List:      filtered,
		Total:     len(filtered),
		HasMore:   false,
		RequestID: "req_test_1",
	}, nil
}

func (f *fakeBackend) CatalogSearch(q string) (*CatalogSearchResult, error) {
	if strings.TrimSpace(q) == "" {
		return &CatalogSearchResult{
			Hot:  []string{"经济学", "文明之旅", "自洽大脑"},
			List: []CatalogItem{},
		}, nil
	}
	return &CatalogSearchResult{
		Hot: []string{},
		List: []CatalogItem{
			{Enid: "prod_econ", Kind: "course", ItemType: 66, ProductType: 66, Title: "薛兆丰的经济学讲义", Author: "薛兆丰", EpisodeCount: 2, PriceDesc: "讲"},
		},
	}, nil
}

func (f *fakeBackend) Course(enid string, _ *db.Product) (*CourseBundle, error) {
	if enid != "prod_econ" {
		return nil, &UpstreamError{Kind: "not_found", Code: 404, Msg: "课程不存在"}
	}
	return &CourseBundle{
		Product:  db.Product{Enid: "prod_econ", Category: "bauhinia", Kind: "course", Title: "薛兆丰的经济学讲义", Author: "薛兆丰", Intro: "建立地道的经济学思维", TotalCount: 2, PublishCount: 2},
		Intro:    "建立地道的经济学思维",
		Lecturer: Lecturer{Name: "薛兆丰", Title: "经济学者"},
		Chapters: []ChapterMeta{{ID: "ch1", Title: "第一章 稀缺与成本"}},
		Articles: []db.ArticleRow{
			{Kind: "course", Enid: "les_1", ChapterID: "ch1", OrderNum: 1, Title: "01 战俘营里的经济组织", Duration: 610},
			{Kind: "course", Enid: "les_2", ChapterID: "ch1", OrderNum: 2, Title: "02 沉没成本不是成本", Duration: 580},
		},
	}, nil
}

func (f *fakeBackend) Lesson(kind, enid string) (*LessonBundle, error) {
	return &LessonBundle{
		Kind:         kind,
		Enid:         enid,
		ProductEnid:  "prod_econ",
		ProductTitle: "薛兆丰的经济学讲义",
		ChapterID:    "ch1",
		OrderNum:     2,
		Title:        "02 沉没成本不是成本",
		Author:       "薛兆丰",
		Duration:     580,
		Blocks: []db.Block{
			{Type: "header", Level: 2, Text: "沉没成本与边际思维"},
			{Type: "paragraph", Text: "沉没成本不是成本，理性决策永远面向未来与边际选择。", Runs: []db.Run{{Text: "沉没成本不是成本，理性决策永远面向未来与边际选择。"}}},
			{Type: "elite", Text: "划重点：放弃的东西才是真正的机会成本。"},
			{Type: "image", URL: f.mediaServer + "/diagram.png", Legend: "示意图"},
		},
		PlainText: "沉没成本与边际思维\n沉没成本不是成本，理性决策永远面向未来与边际选择。\n划重点：放弃的东西才是真正的机会成本。",
		Audio:     &AudioMeta{URL: f.mediaServer + "/hls/master.m3u8", Duration: 580, Title: "02 沉没成本不是成本"},
	}, nil
}

func (f *fakeBackend) LessonAudioURL(_, _, _ string) (string, error) {
	return f.mediaServer + "/hls/master.m3u8", nil
}

func (f *fakeBackend) ResolveOdobCommentTarget(_ string) (string, bool, error) {
	return "", false, nil
}

func (f *fakeBackend) Comments(q CommentQuery) (*CommentPage, error) {
	return &CommentPage{
		List:    []Comment{{ID: "c1", Author: "同学甲", Content: "醍醐灌顶", Likes: 42, CreateTime: 1700000100}},
		Total:   1,
		HasMore: false,
		Tab:     q.Tab,
	}, nil
}

func (f *fakeBackend) MyComments(_, _ string) ([]Comment, error) { return []Comment{}, nil }
func (f *fakeBackend) CreateComment(p CreateCommentParams) (*Comment, error) {
	return &Comment{ID: "new-c1", Author: "细品测试者", Content: p.Content, IsMine: true, IsPrivate: !p.Public, CreateTime: 1700000200}, nil
}
func (f *fakeBackend) CommentReplies(_, _ string, _ int) (*CommentReplyPage, error) {
	return &CommentReplyPage{List: []CommentReply{}}, nil
}
func (f *fakeBackend) LikeComment(_ string, _ bool) error       { return nil }
func (f *fakeBackend) DeleteComment(_, _ string) error          { return nil }
func (f *fakeBackend) ReportReasons() ([]ReportReason, error)   { return []ReportReason{}, nil }
func (f *fakeBackend) ReportComment(_, _, _ string) error       { return nil }
func (f *fakeBackend) FollowUser(_ string, _ bool) error        { return nil }
func (f *fakeBackend) CommentTopics(_ string) ([]CommentTopic, error) {
	return []CommentTopic{}, nil
}

func (f *fakeBackend) EbookDetail(enid string) (*EbookDetail, error) {
	return &EbookDetail{
		Enid:         enid,
		Title:        "思考，快与慢",
		Author:       "丹尼尔·卡尼曼",
		Intro:        "人类非理性决策的经典著作",
		Score:        "4.8",
		Publisher:    "中信出版集团",
		PublishTime:  "2023-05-01",
		WordCount:    285000,
		PriceDesc:    "¥59.00",
		IsVip:        true,
		CanTrialRead: true,
		CanRead:      f.LoggedIn(),
		Chapters:     []EbookChapter{{ChapterID: "ch_a", Title: "第一章 系统1与系统2", Index: 0}},
		Comments:     []EbookReview{{ID: "r1", Author: "读者甲", Score: "5", Content: "认知科学里程碑", Likes: 99, CreateTime: 1700000300}},
	}, nil
}

func (f *fakeBackend) EbookInfo(_ string) (*EbookInfo, error) {
	return &EbookInfo{
		Title:    "思考，快与慢",
		Author:   "丹尼尔·卡尼曼",
		Chapters: []EbookChapter{{ChapterID: "ch_a", Title: "第一章 系统1与系统2", Index: 0}},
	}, nil
}

func (f *fakeBackend) EbookPages(_, _ string, index int, _ EbookLayout) (*EbookChunk, error) {
	f.mu.Lock()
	f.ebookHits++
	f.mu.Unlock()
	return &EbookChunk{
		Pages:     []EbookPage{{SVG: "<svg viewBox='0 0 720 960'></svg>", Width: 720, Height: 960}},
		IsEnd:     true,
		NextIndex: index + 1,
	}, nil
}

func (f *fakeBackend) EbookNotes(_ string) ([]EbookNote, error) {
	return []EbookNote{{Text: "系统1快而直觉", Note: "警惕启发法偏见", ChapterTitle: "第一章", CreateTime: 1700000200}}, nil
}

func (f *fakeBackend) AIChannelOverview(channelID int) (*AIChannelOverview, error) {
	return &AIChannelOverview{
		Info: AIChannelInfo{
			ChannelID:        channelID,
			Title:            "AI 学习圈",
			Description:      "系统学习 AI",
			Logo:             "https://pic.example.com/ai-logo.png",
			IsVip:            true,
			TotalSubscribers: 12000,
			SellingPoints:    []AIChannelSellingPoint{{CountDesc: "100+", Name: "实战课"}},
			Tips:             []string{"会员有效期至 2027-01-09"},
		},
		Vip: AIChannelVip{
			IsVip: true,
			Tip:   "会员有效期至 2027-01-09",
		},
		Categories: []AIChannelCategory{},
	}, nil
}

func (f *fakeBackend) AIChannelTopicDetail(topicID int) (*AIChannelTopic, error) {
	return &AIChannelTopic{
		ID:          topicID,
		Title:       "Agent 实战",
		ContentType: "lesson",
		Length:      1,
		Items:       []AIChannelItem{},
	}, nil
}

// ───────────────────────── 测试辅助 ─────────────────────────

func apiCall(t *testing.T, baseURL, method, path string, body any) (int, map[string]any, http.Header) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, baseURL+path, rdr)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m, resp.Header
}

// ───────────────────────── 测试用例 ─────────────────────────

func TestHostOriginSSRFAndRevealSecurity(t *testing.T) {
	dataDir := t.TempDir()
	var revealed string
	srv, err := New(Config{
		DataDir: dataDir,
		Backend: newFakeBackend("https://cdn.example.com"),
		RevealCmd: func(p string) error {
			revealed = p
			return nil
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. Host 校验拒绝非 127.0.0.1/localhost
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/app/info", nil)
	req.Host = "evil.attacker.com:5280"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for evil Host, got %d", resp.StatusCode)
	}

	// 2. Origin 校验拒绝跨站来源与 null Origin
	for _, badOrigin := range []string{"https://evil.com", "http://evil.com", "null", "http://127.0.0.1:9999"} {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/study/pulse", strings.NewReader(`{"modality":"read","seconds":15}`))
		req.Header.Set("Origin", badOrigin)
		req.Header.Set("Content-Type", "application/json")
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for Origin %q, got %d", badOrigin, r.StatusCode)
		}
	}

	// 3. Wails v3/v2 Origin（macOS/Linux wails://localhost、Windows http://wails.localhost、Android https://wails.localhost）与 OPTIONS 预检应放行并附带 CORS 头
	for _, okOrigin := range []string{"wails://localhost", "wails://wails", "http://wails.localhost", "https://wails.localhost"} {
		req, _ := http.NewRequest(http.MethodOptions, ts.URL+"/api/app/info", nil)
		req.Header.Set("Origin", okOrigin)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusNoContent || r.Header.Get("Access-Control-Allow-Origin") != okOrigin {
			t.Fatalf("Wails preflight failed for %s: status=%d allow=%q", okOrigin, r.StatusCode, r.Header.Get("Access-Control-Allow-Origin"))
		}
	}

	// 4. SSRF 防护：默认拒绝内网 / 本机 / 云元数据 / 非 http(s)
	for _, ssrfURL := range []string{
		"http://127.0.0.1:8080/secret",
		"http://localhost:8080/secret",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/admin",
		"http://192.168.1.1/",
		"http://100.64.0.1/",
		"file:///etc/passwd",
		"gopher://127.0.0.1:6379/_INFO",
	} {
		code, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/img?u="+url.QueryEscape(ssrfURL), nil)
		if code != http.StatusBadRequest {
			t.Fatalf("SSRF img should return 400 for %s, got %d", ssrfURL, code)
		}
		code2, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/media?u="+url.QueryEscape(ssrfURL), nil)
		if code2 != http.StatusBadRequest {
			t.Fatalf("SSRF media should return 400 for %s, got %d", ssrfURL, code2)
		}
	}

	// 5. /api/reveal 路径穿越与软链逃逸拒绝
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	_ = os.WriteFile(outsideFile, []byte("secret"), 0o600)
	symlinkInside := filepath.Join(dataDir, "posters", "escape-link.png")
	_ = os.Symlink(outsideFile, symlinkInside)

	for _, badPath := range []string{
		outsideFile,
		filepath.Join(dataDir, "..", filepath.Base(outsideDir), "secret.txt"),
		"/etc/hosts",
		symlinkInside,
		dataDir, // 目录本身也不允许
	} {
		code, _, _ := apiCall(t, ts.URL, http.MethodPost, "/api/reveal", map[string]any{"path": badPath})
		if code == http.StatusOK {
			t.Fatalf("reveal should reject %q, but returned 200", badPath)
		}
	}

	// 合法海报保存并 reveal
	pngB64 := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nFAKE"))
	code, res, _ := apiCall(t, ts.URL, http.MethodPost, "/api/posters", map[string]any{
		"dataUri": "data:image/png;base64," + pngB64,
		"name":    "../../金句海报.png",
	})
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("savePoster failed: %d %+v", code, res)
	}
	savedPath := res["data"].(map[string]any)["path"].(string)
	if !strings.HasPrefix(savedPath, filepath.Join(dataDir, "posters")) {
		t.Fatalf("poster escaped posters dir: %s", savedPath)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/reveal", map[string]any{"path": savedPath})
	if code != http.StatusOK || revealed == "" {
		t.Fatalf("valid reveal failed: code=%d revealed=%q", code, revealed)
	}
}

func TestEndToEndAPIWorkflow(t *testing.T) {
	// 模拟上游图床、HLS 清单/分片与 AI OpenAI 流式服务
	var imgUpstreamHits int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/diagram.png":
			if r.Header.Get("Referer") != dedaoReferer {
				t.Errorf("missing Referer on image proxy: %q", r.Header.Get("Referer"))
			}
			imgUpstreamHits++
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("PNG_IMAGE_BYTES"))
		case "/hls/master.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = io.WriteString(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-KEY:METHOD=AES-128,URI=\"key.bin\"\n#EXTINF:10.0,\nseg01.ts\n")
		case "/hls/seg01.ts":
			data := []byte("0123456789ABCDEF")
			http.ServeContent(w, r, "seg01.ts", time.Unix(1700000000, 0), bytes.NewReader(data))
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			fl, _ := w.(http.Flusher)
			for _, d := range []string{"边际思维", "面向未来。"} {
				_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", d)
				if fl != nil {
					fl.Flush()
				}
			}
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	fb := newFakeBackend(upstream.URL)
	dataDir := t.TempDir()
	srv, err := New(Config{
		DataDir:                      dataDir,
		Backend:                      fb,
		AIHTTP:                       upstream.Client(),
		AllowLoopbackUpstreamForTest: true,
		ClipCmd:                      func(string) error { return nil },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	// 为单测注入离线 MP3 转换器
	srv.Downloader().SetConverterForTest("/usr/bin/true", func(_ context.Context, _, _, outFile string) error {
		return os.WriteFile(outFile, []byte("OFFLINE_MP3_0123456789"), 0o600)
	})

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. 验证已彻底移除本机外部账号导入接口，改由 Cookie 登录建立会话
	code, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/auth/local-sessions", nil)
	if code != 404 {
		t.Fatalf("expected /api/auth/local-sessions 404 after removal, got %d", code)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/auth/import", map[string]any{"uidHazy": "u_local"})
	if code != 404 {
		t.Fatalf("expected /api/auth/import 404 after removal, got %d", code)
	}
	code, imp, _ := apiCall(t, ts.URL, http.MethodPost, "/api/auth/cookie", map[string]any{"cookie": "GAT=fake_test_gat"})
	if code != 200 || imp["data"].(map[string]any)["loggedIn"] != true {
		t.Fatalf("cookie login: %d %+v", code, imp)
	}

	// 2. 书房同步 -> 课程详情 -> 打开单讲（触发落盘与 FTS 索引）
	code, lib, _ := apiCall(t, ts.URL, http.MethodGet, "/api/library?category=bauhinia", nil)
	if code != 200 || len(lib["data"].([]any)) != 1 {
		t.Fatalf("library: %d %+v", code, lib)
	}
	code, crs, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/prod_econ", nil)
	if code != 200 {
		t.Fatalf("course: %d %+v", code, crs)
	}
	code, les, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/les_2", nil)
	if code != 200 {
		t.Fatalf("lesson: %d %+v", code, les)
	}
	lesData := les["data"].(map[string]any)
	if lesData["prevEnid"] != "les_1" {
		t.Fatalf("expected prevEnid=les_1, got %v", lesData["prevEnid"])
	}
	blocks := lesData["blocks"].([]any)
	imgBlock := blocks[3].(map[string]any)
	imgProxyPath := imgBlock["url"].(string)
	if !strings.HasPrefix(imgProxyPath, "/api/img?u=") {
		t.Fatalf("image block url not rewritten: %s", imgProxyPath)
	}
	audioSrc := lesData["audio"].(map[string]any)["src"].(string)
	if !strings.HasPrefix(audioSrc, "/api/media?u=") {
		t.Fatalf("audio src not rewritten: %s", audioSrc)
	}

	// 3. 图片代理磁盘缓存验证（第一次 MISS，第二次 HIT 且不再请求上游）
	r1, err := http.Get(ts.URL + imgProxyPath)
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := io.ReadAll(r1.Body)
	r1.Body.Close()
	r2, err := http.Get(ts.URL + imgProxyPath)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(r2.Body)
	r2.Body.Close()
	if string(b1) != "PNG_IMAGE_BYTES" || imgUpstreamHits != 1 || r2.Header.Get("X-Cache") != "HIT" {
		t.Fatalf("image cache failed: hits=%d xcache=%q", imgUpstreamHits, r2.Header.Get("X-Cache"))
	}

	// 4. M3U8 重写（含 EXT-X-KEY URI 与相对分片）+ 分片 Range 206 验证
	mResp, err := http.Get(ts.URL + audioSrc)
	if err != nil {
		t.Fatal(err)
	}
	mBody, _ := io.ReadAll(mResp.Body)
	mResp.Body.Close()
	mText := string(mBody)
	wantKey := `URI="/api/media?u=` + url.QueryEscape(upstream.URL+"/hls/key.bin") + `"`
	wantSeg := `/api/media?u=` + url.QueryEscape(upstream.URL+"/hls/seg01.ts")
	if !strings.Contains(mText, wantKey) || !strings.Contains(mText, wantSeg) {
		t.Fatalf("m3u8 rewrite mismatch:\n%s", mText)
	}

	rangeReq, _ := http.NewRequest(http.MethodGet, ts.URL+wantSeg, nil)
	rangeReq.Header.Set("Range", "bytes=2-5")
	rangeResp, err := http.DefaultClient.Do(rangeReq)
	if err != nil {
		t.Fatal(err)
	}
	rangeBytes, _ := io.ReadAll(rangeResp.Body)
	rangeResp.Body.Close()
	if rangeResp.StatusCode != http.StatusPartialContent || string(rangeBytes) != "2345" {
		t.Fatalf("Range media proxy failed: status=%d body=%q", rangeResp.StatusCode, string(rangeBytes))
	}

	// 5. 划线 CRUD + Markdown 导出 + FTS 中文搜索 + 随机漫步 + 统计
	code, hlRes, _ := apiCall(t, ts.URL, http.MethodPost, "/api/highlights", map[string]any{
		"productEnid": "prod_econ",
		"lessonEnid":  "les_2",
		"lessonKind":  "course",
		"blockIndex":  1,
		"startOffset": 0,
		"endOffset":   8,
		"text":        "沉没成本不是成本",
		"note":        "只看边际变化",
		"audioTime":   45.0,
		"color":       "amber",
		"isQuote":     true,
	})
	if code != 200 {
		t.Fatalf("create highlight: %d %+v", code, hlRes)
	}
	hlID := hlRes["data"].(map[string]any)["id"].(string)

	code, _, _ = apiCall(t, ts.URL, http.MethodPatch, "/api/highlights/"+hlID, map[string]any{
		"note":  "只看边际成本与边际收益",
		"color": "crimson",
	})
	if code != 200 {
		t.Fatalf("patch highlight: %d", code)
	}

	// Markdown 导出
	mdResp, err := http.Get(ts.URL + "/api/export/markdown?product=prod_econ")
	if err != nil {
		t.Fatal(err)
	}
	mdBytes, _ := io.ReadAll(mdResp.Body)
	mdResp.Body.Close()
	if !strings.Contains(mdResp.Header.Get("Content-Type"), "text/markdown") || !strings.Contains(string(mdBytes), "只看边际成本与边际收益") {
		t.Fatalf("markdown export mismatch: ct=%q body=%s", mdResp.Header.Get("Content-Type"), string(mdBytes))
	}

	// 搜索命中已打开单讲正文与划线（带 <mark>）
	code, sr, _ := apiCall(t, ts.URL, http.MethodGet, "/api/search?q="+url.QueryEscape("机会成本"), nil)
	if code != 200 {
		t.Fatalf("search: %d", code)
	}
	lessonsHit := sr["data"].(map[string]any)["lessons"].([]any)
	if len(lessonsHit) != 1 || !strings.Contains(lessonsHit[0].(map[string]any)["snippet"].(string), "<mark>机会成本</mark>") {
		t.Fatalf("search lessons expected <mark>机会成本</mark>, got %+v", lessonsHit)
	}

	// 漫步命中课程划重点
	code, wk, _ := apiCall(t, ts.URL, http.MethodGet, "/api/walk?filter=elite", nil)
	if code != 200 || wk["data"].(map[string]any)["kind"] != "elite" {
		t.Fatalf("walk elite: %d %+v", code, wk)
	}

	// 学习脉冲与统计
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/study/pulse", map[string]any{
		"productEnid": "prod_econ",
		"lessonEnid":  "les_2",
		"modality":    "listen",
		"seconds":     30,
	})
	if code != 200 {
		t.Fatalf("pulse: %d", code)
	}
	code, st, _ := apiCall(t, ts.URL, http.MethodGet, "/api/stats", nil)
	if code != 200 || int(st["data"].(map[string]any)["totalSeconds"].(float64)) != 30 {
		t.Fatalf("stats: %d %+v", code, st)
	}

	// 6. AI 未配置返回清晰 SSE 错误 -> 配置后 SSE 流式输出（且 GET /api/settings 绝不回显 apiKey）
	sseUnconf, err := http.Post(ts.URL+"/api/ai/chat", "application/json", strings.NewReader(`{"lessonKind":"course","lessonEnid":"les_2","question":"总结一下"}`))
	if err != nil {
		t.Fatal(err)
	}
	unconfBody, _ := io.ReadAll(sseUnconf.Body)
	sseUnconf.Body.Close()
	if !strings.Contains(string(unconfBody), `"error"`) {
		t.Fatalf("expected SSE error when AI unconfigured, got: %s", string(unconfBody))
	}

	secretKey := "sk-unit-test-placeholder"
	code, putSt, _ := apiCall(t, ts.URL, http.MethodPut, "/api/settings", map[string]any{
		"theme": "celadon-rain",
		"ai": map[string]any{
			"baseUrl": upstream.URL + "/v1",
			"model":   "test-model",
			"apiKey":  secretKey,
		},
	})
	if code != 200 {
		t.Fatalf("put settings: %d", code)
	}
	putBytes, _ := json.Marshal(putSt)
	if strings.Contains(string(putBytes), secretKey) {
		t.Fatalf("settings leaked apiKey!")
	}
	// 后续仅修改字号（未传 apiKey）时应保留已有 key
	code, putSt2, _ := apiCall(t, ts.URL, http.MethodPut, "/api/settings", map[string]any{
		"readerFontSize": 20,
		"ai":             map[string]any{"baseUrl": upstream.URL + "/v1", "model": "test-model"},
	})
	if code != 200 || putSt2["data"].(map[string]any)["ai"].(map[string]any)["hasKey"] != true {
		t.Fatalf("omitted apiKey wiped stored key: %+v", putSt2)
	}

	sseResp, err := http.Post(ts.URL+"/api/ai/chat", "application/json", strings.NewReader(`{"lessonKind":"course","lessonEnid":"les_2","question":"核心是什么？"}`))
	if err != nil {
		t.Fatal(err)
	}
	sseBody, _ := io.ReadAll(sseResp.Body)
	sseResp.Body.Close()
	if !strings.Contains(string(sseBody), `"delta":"边际思维"`) || !strings.Contains(string(sseBody), `"done":true`) {
		t.Fatalf("SSE chat unexpected output:\n%s", string(sseBody))
	}

	// 7. 电子书分页 SQLite 版式缓存（第一次 cached:false，第二次 cached:true 且不再调上游）
	code, eb1, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/eb_1/pages?chapterId=ch_a&index=0&w=720&h=960", nil)
	if code != 200 || eb1["data"].(map[string]any)["cached"] != false {
		t.Fatalf("ebook first call: %d %+v", code, eb1)
	}
	code, eb2, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/eb_1/pages?chapterId=ch_a&index=0&w=720&h=960", nil)
	if code != 200 || eb2["data"].(map[string]any)["cached"] != true || fb.ebookHits != 1 {
		t.Fatalf("ebook second call cache miss: %d hits=%d %+v", code, fb.ebookHits, eb2)
	}

	// 8. 离线音频下载并由 /api/media/lesson ServeContent 提供 Range 服务
	code, dlRes, _ := apiCall(t, ts.URL, http.MethodPost, "/api/media/lesson/course/les_2/download", nil)
	if code != 200 {
		t.Fatalf("download lesson: %d %+v", code, dlRes)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, dls, _ := apiCall(t, ts.URL, http.MethodGet, "/api/media/downloads", nil)
		items := dls["data"].([]any)
		if len(items) > 0 && items[0].(map[string]any)["status"] == "done" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	offReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/media/lesson/course/les_2", nil)
	offReq.Header.Set("Range", "bytes=0-6")
	offResp, err := http.DefaultClient.Do(offReq)
	if err != nil {
		t.Fatal(err)
	}
	offBytes, _ := io.ReadAll(offResp.Body)
	offResp.Body.Close()
	if offResp.StatusCode != http.StatusPartialContent || string(offBytes) != "OFFLINE" {
		t.Fatalf("offline mp3 ServeContent failed: status=%d body=%q", offResp.StatusCode, string(offBytes))
	}
}

func TestLessonCountClamping(t *testing.T) {
	// 当正课数 PhaseNum/TotalCount=7 小于实际已发布讲数 PublishCount/CurrentArticleCount=9（含发刊词/答疑）时，totalCount 应钳制为 9（避免出现 9/7 讲）
	mapped := mapDedaoProduct("bauhinia", dedao.Product{
		Enid:         "LZ1RgB0EW3NK0wjsLbXkP7vj68pDeA",
		Title:        "怎样成为高效学习的人",
		TotalCount:   7,
		PublishCount: 9,
	})
	if mapped.PublishCount != 9 || mapped.TotalCount != 9 {
		t.Fatalf("mapDedaoProduct expected 9/9, got publish=%d total=%d", mapped.PublishCount, mapped.TotalCount)
	}

	courseProd := buildCourseProductFromClassInfo("LZ1RgB0EW3NK0wjsLbXkP7vj68pDeA", dedao.ClassInfo{
		Name:                "怎样成为高效学习的人",
		PhaseNum:            7,
		CurrentArticleCount: 9,
	}, 9, nil)
	if courseProd.PublishCount != 9 || courseProd.TotalCount != 9 {
		t.Fatalf("buildCourseProductFromClassInfo expected 9/9, got publish=%d total=%d", courseProd.PublishCount, courseProd.TotalCount)
	}

	// 连载中课程（PhaseNum=30, CurrentArticleCount=12）保持 12/30
	serialProd := buildCourseProductFromClassInfo("prod_serial", dedao.ClassInfo{
		Name:                "连载专栏",
		PhaseNum:            30,
		CurrentArticleCount: 12,
	}, 12, nil)
	if serialProd.PublishCount != 12 || serialProd.TotalCount != 30 {
		t.Fatalf("serial course expected 12/30, got publish=%d total=%d", serialProd.PublishCount, serialProd.TotalCount)
	}
}

func TestSettingsReaderWidthZeroFullWidthAndEbookCacheV2(t *testing.T) {
	fb := newFakeBackend("http://127.0.0.1:9")
	fb.activeUID = "u_local"
	dataDir := t.TempDir()

	srv, err := New(Config{
		DataDir: dataDir,
		Backend: fb,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ts := httptest.NewServer(srv)

	// 1. PUT readerWidth=0（全面撑开 100%）必须原样保存与返回，绝不被重置为默认 680
	code, putZero, _ := apiCall(t, ts.URL, http.MethodPut, "/api/settings", map[string]any{
		"readerWidth": 0,
	})
	if code != 200 {
		t.Fatalf("PUT readerWidth=0 status=%d body=%+v", code, putZero)
	}
	if gotW := int(putZero["data"].(map[string]any)["readerWidth"].(float64)); gotW != 0 {
		t.Fatalf("PUT readerWidth=0 returned %d, want 0", gotW)
	}

	// 部分字段更新（未传 readerWidth）不得把已保存的 readerWidth=0 覆盖掉
	code, putTheme, _ := apiCall(t, ts.URL, http.MethodPut, "/api/settings", map[string]any{
		"theme": "pure-ink",
	})
	if code != 200 || int(putTheme["data"].(map[string]any)["readerWidth"].(float64)) != 0 {
		t.Fatalf("partial PUT overwrote readerWidth=0: %d %+v", code, putTheme)
	}

	// 2. 注入旧版未带 v2: 前缀且 width=540 偏小的历史脏缓存，请求 w=772 应跳过旧 key 重新拉取并保证 width >= 772
	_ = srv.db.PutEbookChunk("eb_1", "ch_a", 0, "w=772&h=960&fs=16&fl=2&ff=pingfang", `{"pages":[{"svg":"<svg></svg>","width":540,"height":900}],"isEnd":true,"nextIndex":1}`)
	code, ebFresh, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/eb_1/pages?chapterId=ch_a&index=0&w=772&h=960&fs=16&fl=2&ff=pingfang", nil)
	if code != 200 {
		t.Fatalf("GET ebook pages v2: %d %+v", code, ebFresh)
	}
	ebFreshData := ebFresh["data"].(map[string]any)
	if ebFreshData["cached"] != false {
		t.Fatalf("expected legacy v1 cache key to be ignored (cached=false), got %+v", ebFreshData)
	}
	freshPage0 := ebFreshData["pages"].([]any)[0].(map[string]any)
	if freshPage0["width"].(float64) < 772 {
		t.Fatalf("expected fresh page width >= 772, got %v", freshPage0["width"])
	}

	// 3. 即使 v2 缓存条目中存在窄 width=540，读取缓存返回时也必须兜底钳制到 >= layout.Width (920)
	_ = srv.db.PutEbookChunk("eb_1", "ch_a", 0, "v2:w=920&h=960&fs=16&fl=2&ff=pingfang", `{"pages":[{"svg":"<svg></svg>","width":540,"height":900}],"isEnd":true,"nextIndex":1}`)
	code, ebClamped, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/eb_1/pages?chapterId=ch_a&index=0&w=920&h=960&fs=16&fl=2&ff=pingfang", nil)
	if code != 200 {
		t.Fatalf("GET ebook pages clamped cache: %d %+v", code, ebClamped)
	}
	ebClampedData := ebClamped["data"].(map[string]any)
	clampedPage0 := ebClampedData["pages"].([]any)[0].(map[string]any)
	if ebClampedData["cached"] != true || clampedPage0["width"].(float64) != 920 {
		t.Fatalf("expected cached=true and clamped width=920, got cached=%v width=%v", ebClampedData["cached"], clampedPage0["width"])
	}

	ts.Close()
	_ = srv.Close()

	// 4. 重启 Server 重新从 SQLite learn.db 读取设置，断言 readerWidth 仍为 0
	srv2, err := New(Config{
		DataDir: dataDir,
		Backend: fb,
	})
	if err != nil {
		t.Fatalf("reopen New: %v", err)
	}
	defer srv2.Close()
	ts2 := httptest.NewServer(srv2)
	defer ts2.Close()

	code, getAfterRestart, _ := apiCall(t, ts2.URL, http.MethodGet, "/api/settings", nil)
	if code != 200 || int(getAfterRestart["data"].(map[string]any)["readerWidth"].(float64)) != 0 {
		t.Fatalf("GET /api/settings after restart lost readerWidth=0: %d %+v", code, getAfterRestart)
	}
}

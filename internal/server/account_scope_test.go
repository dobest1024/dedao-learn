package server

import (
	"dedao-learn/internal/brain"
	"dedao-learn/internal/config"
	"dedao-learn/internal/db"
	"dedao-learn/internal/dedao"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type accountBackend struct {
	*autoRefreshMockBackend
	offline bool
}

func (b *accountBackend) EbookNotes(string) ([]EbookNote, error) {
	if b.offline {
		return nil, errors.New("offline")
	}
	u, err := b.CurrentUser()
	if err != nil {
		return nil, err
	}
	return []EbookNote{{Note: u.UIDHazy}}, nil
}
func (b *accountBackend) Comments(q CommentQuery) (*CommentPage, error) {
	u, err := b.CurrentUser()
	if err != nil {
		return nil, err
	}
	return &CommentPage{List: []Comment{{ID: u.UIDHazy}}}, nil
}
func TestAccountScopedLibraryNotesComments(t *testing.T) {
	b := &accountBackend{autoRefreshMockBackend: newAutoRefreshMockBackend()}
	dir := t.TempDir()
	open := func() *Server {
		s, e := New(Config{DataDir: dir, Backend: b, DisableMCP: true})
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := open()
	defer func() { s.Close() }()
	call := func(method, path string, body any) []any {
		t.Helper()
		r, j := doBrainJSON(t, s, method, path, body)
		if r.Code != 200 {
			t.Fatalf("%s: %d", path, r.Code)
		}
		if path == "/api/lesson/course/x/comments" {
			return j["data"].(map[string]any)["list"].([]any)
		}
		list, _ := j["data"].([]any)
		return list
	}
	if err := s.db.PutEntityCache("ebook_notes", "book", `[{"note":"legacy"}]`, 1); err != nil {
		t.Fatal(err)
	}
	const notes = "/api/ebook/book/notes"
	for i, uid := range []string{"u_auto_refresh", "u_local", "u_auto_refresh", "u_local"} {
		if i == 2 {
			s.Close()
			s = open()
			b.offline = true
			b.setProductsErr(errors.New("offline"))
		}
		call("POST", "/api/auth/switch", map[string]string{"uidHazy": uid})
		if i < 2 {
			b.setProducts("bauhinia", []db.Product{{Enid: uid, Category: "bauhinia", Kind: "course", Title: uid}})
		}
		for path, field := range map[string]string{"/api/library": "enid", notes: "note", "/api/lesson/course/x/comments": "id"} {
			list := call("GET", path, nil)
			if len(list) != 1 || list[0].(map[string]any)[field] != uid {
				t.Errorf("wrong account for %s at step %d", path, i)
			}
		}
	}
	if b.getProductsHits("bauhinia") != 2 {
		t.Error("offline switches should reuse each account's own cache")
	}
	rec, _ := doBrainJSON(t, s, "POST", "/api/lesson/course/x/comments?expectedUid=u_auto_refresh", map[string]string{"content": "test"})
	if rec.Code != 409 {
		t.Errorf("expected stale account rejection, got %d", rec.Code)
	}
	call("POST", "/api/auth/logout", nil)
	if len(call("GET", notes, nil)) != 0 || len(call("GET", "/api/library?localOnly=1", nil)) != 0 {
		t.Error("personal data after logout")
	}
}

type blockingQRFlow struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (f *blockingQRFlow) Image() string    { return "data:image/png;base64,AA==" }
func (f *blockingQRFlow) ExpiresAt() int64 { return time.Now().Add(5 * time.Minute).Unix() }
func (f *blockingQRFlow) Check() (int, string, error) {
	f.once.Do(func() { close(f.started) })
	<-f.release
	return 1, "GAT=qr_cookie_ok", nil
}

type qrTestBackend struct {
	*autoRefreshMockBackend
	flow            *blockingQRFlow
	onLoginCallback func()
}

func (b *qrTestBackend) StartQRLogin() (QRFlow, error) {
	return b.flow, nil
}

func (b *qrTestBackend) LoginWithCookie(raw string) (*UserInfo, error) {
	if b.onLoginCallback != nil {
		b.onLoginCallback()
	}
	return b.autoRefreshMockBackend.LoginWithCookie(raw)
}

func TestQRPollNoWriteLockDuringCheckAndStopsPrefetchBeforeLogin(t *testing.T) {
	flow := &blockingQRFlow{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	b := &qrTestBackend{
		autoRefreshMockBackend: newAutoRefreshMockBackend(),
		flow:                   flow,
	}
	s, err := New(Config{DataDir: t.TempDir(), Backend: b, DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// 先启动一个慢速批量建库任务，确认扫码成功触发 LoginWithCookie 之前已停止
	seedLibraryCourse(t, s.db, "slow_c", "course")
	b.setCourse("slow_c", mkOngoingBundle("slow_c", 2, false))
	s.SetBatchPrefetchIntervalForTest(500 * time.Millisecond)

	var batchStatusAtLogin string
	b.onLoginCallback = func() {
		batchStatusAtLogin = s.batchPrefetch.snapshot().Status
	}

	ts := httptest.NewServer(s)
	defer ts.Close()

	code, _, _ := apiCall(t, ts.URL, http.MethodPost, "/api/library/batch-prefetch", map[string]any{"productEnids": []string{"slow_c"}})
	if code != http.StatusOK {
		t.Fatalf("start batch prefetch: %d", code)
	}

	code, qrResp, _ := apiCall(t, ts.URL, http.MethodPost, "/api/auth/qrcode", nil)
	if code != http.StatusOK {
		t.Fatalf("create qr: %d", code)
	}
	sid := qrResp["data"].(map[string]any)["sessionId"].(string)

	pollDone := make(chan int, 1)
	go func() {
		c, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/auth/qrcode/"+sid, nil)
		pollDone <- c
	}()

	<-flow.started

	// Check() 阻塞期间，读请求不得被 accountMu 写锁阻塞
	readDone := make(chan int, 1)
	go func() {
		c, _, _ := apiCall(t, ts.URL, http.MethodGet, "/api/auth/me", nil)
		readDone <- c
	}()
	select {
	case rc := <-readDone:
		if rc != http.StatusOK {
			t.Fatalf("concurrent /api/auth/me failed: %d", rc)
		}
	case <-time.After(1 * time.Second):
		close(flow.release)
		t.Fatal("/api/auth/me blocked while QR poll was in Check()")
	}

	// 放行扫码成功：先停预取再 LoginWithCookie
	close(flow.release)
	if pc := <-pollDone; pc != http.StatusOK {
		t.Fatalf("QR poll failed: %d", pc)
	}
	if batchStatusAtLogin != "idle" {
		t.Fatalf("batch prefetch must be stopped BEFORE LoginWithCookie, got status=%q", batchStatusAtLogin)
	}
}

func TestDedaoSwitchAccountUnauthorizedVsOffline(t *testing.T) {
	var mode string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch mode {
		case "unauthorized":
			_ = json.NewEncoder(w).Encode(map[string]any{"h": map[string]any{"c": 401, "e": "登录已过期"}})
		case "502":
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("bad gateway"))
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"h": map[string]any{"c": 0, "e": ""},
				"c": map[string]any{"uid_hazy": "u_2", "nickname": "在线用户2"},
			})
		}
	}))
	defer upstream.Close()

	dir := t.TempDir()
	st, err := config.OpenSession(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Upsert(config.Account{UIDHazy: "u_1", Name: "账号1", Cookies: dedao.CookieOptions{GAT: "gat1"}}, true); err != nil {
		t.Fatal(err)
	}
	if err := st.Upsert(config.Account{UIDHazy: "u_2", Name: "账号2", Cookies: dedao.CookieOptions{GAT: "gat2"}}, false); err != nil {
		t.Fatal(err)
	}

	backend, err := NewDedaoBackend(dir)
	if err != nil {
		t.Fatal(err)
	}
	backend.SetBaseURLForTest(upstream.URL)

	// 1. 上游返回 unauthorized：不得静默伪装成在线成功
	mode = "unauthorized"
	if u, err := backend.SwitchAccount("u_2"); err == nil || u != nil {
		t.Fatalf("expected unauthorized error, got user=%+v err=%v", u, err)
	} else if ue, ok := asUpstreamError(err); !ok || ue.Kind != "unauthorized" {
		t.Fatalf("expected UpstreamError{Kind:unauthorized}, got %v", err)
	}

	// 2. 上游 502 / 离线：降级返回本地账号信息
	mode = "502"
	u, err := backend.SwitchAccount("u_2")
	if err != nil || u == nil || u.UIDHazy != "u_2" || u.Nickname != "账号2" {
		t.Fatalf("expected offline local fallback user u_2, got user=%+v err=%v", u, err)
	}
}

func TestBrainNotesV2AndHealTopProductStatV2(t *testing.T) {
	b := &accountBackend{autoRefreshMockBackend: newAutoRefreshMockBackend()}
	s, err := New(Config{DataDir: t.TempDir(), Backend: b, DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// 1. healTopProductStat 写入 ebook_detail_v2（带 activeUID 前缀），而非旧 ebook_detail
	tp := db.TopProductStat{Enid: "eb_heal", Modality: "ebook", Category: "ebook"}
	s.healTopProductStat(&tp)
	if _, _, _, ok, _ := s.db.GetEntityCache("ebook_detail_v2", "u_auto_refresh:eb_heal"); !ok {
		t.Fatalf("expected healTopProductStat to write ebook_detail_v2 with activeUID prefix")
	}
	if _, _, _, ok, _ := s.db.GetEntityCache("ebook_detail", "eb_heal"); ok {
		t.Fatalf("healTopProductStat must not write legacy ebook_detail namespace")
	}

	// 2. Brain 检索仅命中当前激活账号的 ebook_notes_v2，切号/退出后不可见
	_ = s.db.UpsertProduct(db.Product{Enid: "eb_brain", Category: "ebook", Kind: "ebook", Title: "量子思维"})
	_ = s.db.PutEntityCache("ebook_notes_v2", "u_auto_refresh:eb_brain", `[{"text":"量子纠缠跨界认知","note":"专属云书摘","chapterTitle":"第一章","createTime":1}]`, 1)
	hits, err := brain.SearchLibrary(s.db, "量子纠缠 跨界认知", 10)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range hits {
		if h.Kind == "ebook_note" && h.ProductEnid == "eb_brain" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected active account ebook_notes_v2 hit in brain, got %+v", hits)
	}

	rec, _ := doBrainJSON(t, s, "POST", "/api/auth/logout", nil)
	if rec.Code != 200 {
		t.Fatalf("logout failed: %d", rec.Code)
	}
	hitsAfterLogout, _ := brain.SearchLibrary(s.db, "量子纠缠 跨界认知", 10)
	for _, h := range hitsAfterLogout {
		if h.Kind == "ebook_note" {
			t.Fatalf("ebook_note leaked after logout: %+v", h)
		}
	}
}

func TestLearningDataDoesNotCrossAccounts(t *testing.T) {
	b := &accountBackend{autoRefreshMockBackend: newAutoRefreshMockBackend()}
	s, err := New(Config{DataDir: t.TempDir(), Backend: b, DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	call := func(method, path string, body any) string {
		t.Helper()
		rec, _ := doBrainJSON(t, s, method, path, body)
		if rec.Code != 200 {
			t.Fatal(path, rec.Code)
		}
		return rec.Body.String()
	}
	login := func(uid string) { call("POST", "/api/auth/switch", map[string]string{"uidHazy": uid}) }
	login("u_auto_refresh")
	h, err := s.db.CreateHighlight(db.Highlight{Text: "Account-A-Excerpt", LessonEnid: "l", LessonTitle: "A-Lesson", Note: "Account-A-Note"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.db.CreateActionItem(db.ActionItem{Text: "Account-A-Action"})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		for _, path := range []string{"/api/today/briefings", "/api/today/focus", "/api/walk?filter=note", "/api/highlights", "/api/actions", "/api/review/due", "/api/search?q=Account-A"} {
			if got := strings.Contains(call("GET", path, nil), "Account-A"); got != want {
				t.Errorf("%s: got A data=%v, want %v", path, got, want)
			}
		}
	}
	check(true)
	login("u_local")
	check(false)
	if rec, _ := doBrainJSON(t, s, "POST", "/api/actions?expectedUid=u_auto_refresh", map[string]string{"text": "stale"}); rec.Code != 409 {
		t.Fatalf("stale account action: %d", rec.Code)
	}
	if _, err := s.db.UpdateHighlight(h.ID, db.HighlightPatch{}); !errors.Is(err, db.ErrNotFound) {
		t.Fatal(err)
	}
	if err := s.db.DeleteActionItem(a.ID); !errors.Is(err, db.ErrNotFound) {
		t.Fatal(err)
	}
	login("u_auto_refresh")
	check(true)
	call("POST", "/api/auth/logout", nil)
	check(false)
}

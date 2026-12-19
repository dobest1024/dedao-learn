package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"dedao-learn/internal/db"
)

func newBrainTestServer(t *testing.T) *Server {
	t.Helper()
	srv, err := New(Config{
		DataDir: t.TempDir(),
		MCPAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func doBrainJSON(t *testing.T, srv *Server, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Host = "127.0.0.1:5281"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func TestMemoryAndQuickPromptsRoutes(t *testing.T) {
	srv := newBrainTestServer(t)

	rec, out := doBrainJSON(t, srv, http.MethodPut, "/api/ai/memory", map[string]any{"content": "偏好系统工程视角"})
	if rec.Code != http.StatusOK || out["ok"] != true {
		t.Fatalf("PUT /api/ai/memory failed: %d %v", rec.Code, out)
	}
	rec, out = doBrainJSON(t, srv, http.MethodGet, "/api/ai/memory", nil)
	data := out["data"].(map[string]any)
	if data["content"] != "偏好系统工程视角" || data["defaultTemplate"] == "" {
		t.Fatalf("GET /api/ai/memory unexpected: %v", data)
	}

	// Quick prompts default -> custom -> reset
	rec, out = doBrainJSON(t, srv, http.MethodGet, "/api/ai/quick-prompts", nil)
	prompts := out["data"].(map[string]any)["prompts"].([]any)
	if len(prompts) != 6 {
		t.Fatalf("expected 6 default quick prompts, got %d", len(prompts))
	}
	rec, out = doBrainJSON(t, srv, http.MethodPut, "/api/ai/quick-prompts", map[string]any{
		"prompts": []map[string]any{{"id": "c1", "title": "自定义", "slash": "/自定义", "body": "请展开"}},
	})
	if rec.Code != http.StatusOK || len(out["data"].(map[string]any)["prompts"].([]any)) != 1 {
		t.Fatalf("PUT custom quick prompts failed: %v", out)
	}
	rec, out = doBrainJSON(t, srv, http.MethodPut, "/api/ai/quick-prompts", map[string]any{"reset": true})
	if rec.Code != http.StatusOK || len(out["data"].(map[string]any)["prompts"].([]any)) != 6 {
		t.Fatalf("PUT reset quick prompts failed: %v", out)
	}
}

func TestBrainConnectionsAskReviewActionsFeynmanCourseMapAndWeeklyDigest(t *testing.T) {
	srv := newBrainTestServer(t)
	d := srv.DB()

	_ = d.UpsertProduct(db.Product{Enid: "p1", Category: "bauhinia", Kind: "course", Title: "认知升级课", Author: "讲师甲", Progress: 40})
	_ = d.UpsertProduct(db.Product{Enid: "p2", Category: "bauhinia", Kind: "course", Title: "产品方法论", Author: "讲师乙", Progress: 80})
	_ = d.SyncCourseArticles("p1", []db.ArticleRow{
		{Kind: "course", Enid: "l1", Title: "第1讲：心智模型", Summary: "建立第一性原理心智模型"},
		{Kind: "course", Enid: "l2", Title: "第2讲：正反馈飞轮", Summary: "如何打造个人成长飞轮"},
		{Kind: "course", Enid: "l3", Title: "第3讲：长期主义复利", Summary: "复利曲线与临界点"},
	})
	_ = d.SaveLessonContent(db.ArticleRow{
		Kind: "course", Enid: "l1", ProductEnid: "p1", Title: "第1讲：心智模型",
		PlainText: "心智模型和正反馈飞轮是高效学习的底层方法。",
	}, nil)
	_ = d.SaveLessonContent(db.ArticleRow{
		Kind: "course", Enid: "l4", ProductEnid: "p2", Title: "第1讲：增长飞轮",
		PlainText: "产品增长的本质是正反馈飞轮与用户留存复利。",
	}, nil)
	_, _ = d.CreateHighlight(db.Highlight{
		ProductEnid: "p2", ProductTitle: "产品方法论",
		LessonKind: "course", LessonEnid: "l4", LessonTitle: "第1讲：增长飞轮", Author: "讲师乙",
		Text: "正反馈飞轮是持续增长的核心驱动力。", Note: "与认知学习相通",
	})

	// 1. Ambient Connections
	rec, out := doBrainJSON(t, srv, http.MethodGet, "/api/brain/connections?kind=course&enid=l1&limit=5", nil)
	if rec.Code != http.StatusOK || out["ok"] != true {
		t.Fatalf("GET /api/brain/connections failed: %d %v", rec.Code, out)
	}
	conns := out["data"].(map[string]any)["connections"].([]any)
	if len(conns) == 0 {
		t.Fatalf("expected non-empty ambient connections")
	}

	// 2. Ask My Library (SSE fallback without AI)
	reqBody, _ := json.Marshal(map[string]any{"question": "不同课程如何看待正反馈飞轮？"})
	req := httptest.NewRequest(http.MethodPost, "/api/brain/ask", bytes.NewReader(reqBody))
	req.Host = "127.0.0.1:5281"
	req.Header.Set("Content-Type", "application/json")
	sseRec := httptest.NewRecorder()
	srv.ServeHTTP(sseRec, req)
	sseText := sseRec.Body.String()
	if sseRec.Code != http.StatusOK || !strings.Contains(sseText, `"citations"`) || !strings.Contains(sseText, `"done":true`) {
		t.Fatalf("unexpected /api/brain/ask SSE: status=%d body=%s", sseRec.Code, sseText)
	}

	// 3. FSRS Review
	rec, out = doBrainJSON(t, srv, http.MethodGet, "/api/review/due?limit=10", nil)
	if rec.Code != http.StatusOK || out["ok"] != true {
		t.Fatalf("GET /api/review/due failed: %v", out)
	}
	cards := out["data"].(map[string]any)["cards"].([]any)
	if len(cards) == 0 {
		t.Fatalf("expected due review cards")
	}
	cardID := cards[0].(map[string]any)["id"].(string)
	rec, out = doBrainJSON(t, srv, http.MethodPost, "/api/review/"+cardID+"/rate", map[string]any{"rating": 3})
	if rec.Code != http.StatusOK || out["ok"] != true {
		t.Fatalf("POST /api/review/{id}/rate failed: %v", out)
	}

	// 4. Actions CRUD
	rec, out = doBrainJSON(t, srv, http.MethodPost, "/api/actions", map[string]any{
		"productEnid": "p1", "text": "画一张自己的飞轮图", "dueDate": "2026-12-22",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/actions failed: %v", out)
	}
	actID := out["data"].(map[string]any)["id"].(string)
	rec, out = doBrainJSON(t, srv, http.MethodPatch, "/api/actions/"+actID, map[string]any{"status": "done"})
	if rec.Code != http.StatusOK || out["data"].(map[string]any)["status"] != "done" {
		t.Fatalf("PATCH /api/actions failed: %v", out)
	}
	rec, _ = doBrainJSON(t, srv, http.MethodDelete, "/api/actions/"+actID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/actions failed: %d", rec.Code)
	}

	// 5. Feynman quiz & grade
	rec, out = doBrainJSON(t, srv, http.MethodPost, "/api/ai/feynman/quiz", map[string]any{
		"targetKind": "course", "targetId": "l1",
	})
	if rec.Code != http.StatusOK || len(out["data"].(map[string]any)["questions"].([]any)) < 2 {
		t.Fatalf("POST /api/ai/feynman/quiz failed: %v", out)
	}
	rec, out = doBrainJSON(t, srv, http.MethodPost, "/api/ai/feynman/grade", map[string]any{
		"question": "什么是飞轮？", "userAnswer": "通过正反馈循环实现持续增长和复利效应。",
	})
	if rec.Code != http.StatusOK || out["data"].(map[string]any)["score"].(float64) <= 0 {
		t.Fatalf("POST /api/ai/feynman/grade failed: %v", out)
	}

	// 6. Course Map
	rec, out = doBrainJSON(t, srv, http.MethodPost, "/api/course/p1/map", map[string]any{"goal": "一周速通"})
	if rec.Code != http.StatusOK || len(out["data"].(map[string]any)["clusters"].([]any)) == 0 {
		t.Fatalf("POST /api/course/p1/map failed: %v", out)
	}

	// 7. Weekly Digest
	_ = d.RecordPulse("p1", "l1", "read", 300)
	rec, out = doBrainJSON(t, srv, http.MethodGet, "/api/stats/weekly-digest?refresh=1", nil)
	if rec.Code != http.StatusOK || out["data"].(map[string]any)["summaryMarkdown"] == "" {
		t.Fatalf("GET /api/stats/weekly-digest failed: %v", out)
	}

	// 8. MCP management routes
	rec, out = doBrainJSON(t, srv, http.MethodGet, "/api/mcp/status", nil)
	if rec.Code != http.StatusOK || out["data"].(map[string]any)["running"] != true {
		t.Fatalf("GET /api/mcp/status failed: %v", out)
	}
	rec, out = doBrainJSON(t, srv, http.MethodPost, "/api/mcp/token/reveal", nil)
	if rec.Code != http.StatusOK || out["data"].(map[string]any)["token"] == "" {
		t.Fatalf("POST /api/mcp/token/reveal failed: %v", out)
	}
	rec, out = doBrainJSON(t, srv, http.MethodPost, "/api/mcp/toggle", map[string]any{"enabled": false})
	if rec.Code != http.StatusOK || out["data"].(map[string]any)["running"] != false {
		t.Fatalf("POST /api/mcp/toggle failed: %v", out)
	}
}

func TestObsidianAndAnkiIntegrations(t *testing.T) {
	srv := newBrainTestServer(t)
	d := srv.DB()

	_ = d.UpsertProduct(db.Product{Enid: "p1", Category: "bauhinia", Kind: "course", Title: "价值投资课", Author: "李录"})
	_, _ = d.CreateHighlight(db.Highlight{
		ProductEnid: "p1", ProductTitle: "价值投资课",
		LessonKind: "course", LessonEnid: "l1", LessonTitle: "第1讲：安全边际", Author: "李录",
		Text: "安全边际是价值投资的基石。", Note: "留足冗余",
	})
	_, _ = d.CreateActionItem(db.ActionItem{ProductEnid: "p1", ProductTitle: "价值投资课", Text: "复盘持仓安全边际"})

	// Obsidian 路径穿越必须被拒绝
	vault := t.TempDir()
	outsideFile := filepath.Join(vault, "keep-me.md")
	_ = os.WriteFile(outsideFile, []byte("original"), 0o644)

	rec, _ := doBrainJSON(t, srv, http.MethodPut, "/api/integrations/obsidian", map[string]any{
		"vaultPath": vault, "folderName": "../escape",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for path traversal folderName, got %d", rec.Code)
	}

	// 正常配置并同步 Obsidian
	rec, out := doBrainJSON(t, srv, http.MethodPut, "/api/integrations/obsidian", map[string]any{
		"vaultPath": vault, "folderName": "DedaoSip", "includeElites": false,
	})
	if rec.Code != http.StatusOK || out["ok"] != true {
		t.Fatalf("PUT obsidian failed: %v", out)
	}
	rec, out = doBrainJSON(t, srv, http.MethodPost, "/api/integrations/obsidian/sync", nil)
	if rec.Code != http.StatusOK || out["ok"] != true {
		t.Fatalf("POST obsidian sync failed: %v", out)
	}
	syncData := out["data"].(map[string]any)
	if int(syncData["writtenFiles"].(float64)) != 1 || int(syncData["totalHighlights"].(float64)) != 1 {
		t.Fatalf("unexpected obsidian sync result: %v", syncData)
	}
	writtenPath := filepath.Join(vault, "DedaoSip", "价值投资课.md")
	mdRaw, err := os.ReadFile(writtenPath)
	if err != nil {
		t.Fatalf("read synced markdown: %v", err)
	}
	md := string(mdRaw)
	if !strings.Contains(md, "[[价值投资课]]") || !strings.Contains(md, "- [ ] 复盘持仓安全边际") || !strings.Contains(md, "安全边际是价值投资的基石") {
		t.Fatalf("unexpected markdown content: %s", md)
	}
	// 仓库外文件完好无损
	if orig, _ := os.ReadFile(outsideFile); string(orig) != "original" {
		t.Fatalf("file outside folderName was modified")
	}

	// AnkiConnect SSRF 防护：拒绝非本机地址
	rec, _ = doBrainJSON(t, srv, http.MethodPut, "/api/integrations/anki", map[string]any{
		"url": "https://evil.example.com:8765", "deck": "测试牌组",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-loopback Anki URL, got %d", rec.Code)
	}

	// Mock AnkiConnect 127.0.0.1 服务
	ankiMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action string         `json:"action"`
			Params map[string]any `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Action {
		case "version":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": 6, "error": nil})
		case "createDeck":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": 12345, "error": nil})
		case "addNotes":
			notes := req.Params["notes"].([]any)
			res := make([]any, len(notes))
			for i := range notes {
				if i == 0 {
					res[i] = int64(90001)
				} else {
					res[i] = nil // 模拟重复跳过
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"result": res, "error": nil})
		}
	}))
	defer ankiMock.Close()

	rec, out = doBrainJSON(t, srv, http.MethodPut, "/api/integrations/anki", map[string]any{
		"url": ankiMock.URL, "deck": "细品得到 · 知识复习",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT anki failed: %v", out)
	}
	rec, out = doBrainJSON(t, srv, http.MethodPost, "/api/integrations/anki/test", nil)
	if rec.Code != http.StatusOK || int(out["data"].(map[string]any)["version"].(float64)) != 6 {
		t.Fatalf("POST anki test failed: %v", out)
	}
	rec, out = doBrainJSON(t, srv, http.MethodPost, "/api/integrations/anki/sync", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST anki sync failed: %v", out)
	}
	ankiRes := out["data"].(map[string]any)
	if int(ankiRes["added"].(float64)) != 1 || int(ankiRes["total"].(float64)) != 1 {
		t.Fatalf("unexpected anki sync result: %v", ankiRes)
	}
}

func TestAnkiBatchesAndRetry(t *testing.T) {
	s := newBrainTestServer(t)
	for i := 0; i < 501; i++ {
		if _, err := s.db.CreateReviewCard(db.ReviewCard{Front: strconv.Itoa(i)}); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	var mu sync.Mutex
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action string
			Params struct {
				Notes []struct {
					Fields  struct{ Front string }
					Options struct{ AllowDuplicate bool }
				}
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		var result any = 6
		if req.Action == "addNotes" {
			mu.Lock()
			defer mu.Unlock()
			ids := make([]any, len(req.Params.Notes))
			for i, n := range req.Params.Notes {
				if n.Options.AllowDuplicate || !seen[n.Fields.Front] {
					ids[i] = i + 1
					seen[n.Fields.Front] = true
				}
			}
			result = ids
		}
		json.NewEncoder(w).Encode(map[string]any{"result": result, "error": nil})
	}))
	defer mock.Close()
	doBrainJSON(t, s, "PUT", "/api/integrations/anki", map[string]any{"url": mock.URL, "deck": "test"})
	for _, want := range []float64{501, 0} {
		rec, j := doBrainJSON(t, s, "POST", "/api/integrations/anki/sync", nil)
		data, _ := j["data"].(map[string]any)
		if rec.Code != 200 || data["total"] != float64(501) || data["added"] != want {
			t.Fatalf("unexpected sync result %v", j)
		}
	}
}

func TestDiagramExport(t *testing.T) {
	s := newBrainTestServer(t)
	dir := filepath.Join(s.cfg.DataDir, "ai-media", "images")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "img-old.svg"), []byte("<svg/>"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"", "http://127.0.0.1:12345"} {
		if got := s.embedNoteImages("图解链接：" + base + "/api/ai/media/images/img-old.svg"); got != "![图解](data:image/svg+xml;base64,PHN2Zy8+)" {
			t.Fatal(got)
		}
	}
}

func TestMapDigestAndCountsFreshness(t *testing.T) {
	b := newCountingCacheBackend("")
	s, err := New(Config{DataDir: t.TempDir(), Backend: b, DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	s.db.SetClock(func() time.Time { return now })
	counts := func() float64 {
		_, j := doBrainJSON(t, s, "GET", "/api/library/counts", nil)
		return j["data"].([]any)[0].(map[string]any)["count"].(float64)
	}
	if counts() != 1 {
		t.Fatal("initial count")
	}
	b.setVersion(2)
	doBrainJSON(t, s, "GET", "/api/library", nil)
	if counts() != 2 {
		t.Fatal("cold list did not update counts")
	}
	now = now.Add(8 * 24 * time.Hour)
	b.setVersion(3)
	if counts() != 3 {
		t.Fatal("stale count")
	}

	courseMap := func(refresh bool) map[string]any {
		_, j := doBrainJSON(t, s, "POST", "/api/course/prod_econ/map", map[string]any{"refresh": refresh})
		return j["data"].(map[string]any)
	}
	if err := s.db.SyncCourseArticles("prod_econ", mkOngoingBundle("prod_econ", 1, false).Articles); err != nil {
		t.Fatal(err)
	}
	old := courseMap(false)
	if err := s.db.SyncCourseArticles("prod_econ", mkOngoingBundle("prod_econ", 3, false).Articles); err != nil {
		t.Fatal(err)
	}
	if courseMap(false)["stale"] != true || courseMap(true)["catalogHash"] == old["catalogHash"] || courseMap(false)["stale"] == true {
		t.Fatal("course map freshness")
	}

	digest := func() map[string]any {
		_, j := doBrainJSON(t, s, "GET", "/api/stats/weekly-digest", nil)
		return j["data"].(map[string]any)
	}
	if digest()["actionsOpen"] != float64(0) {
		t.Fatal("unexpected initial action")
	}
	a, err := s.db.CreateActionItem(db.ActionItem{Text: "check"})
	if err != nil || digest()["actionsOpen"] != float64(1) {
		t.Fatalf("open actions %v", err)
	}
	done := "done"
	if _, err = s.db.UpdateActionItem(a.ID, db.ActionItemPatch{Status: &done}); err != nil || digest()["actionsCompleted"] != float64(1) {
		t.Fatalf("completed actions %v", err)
	}
}

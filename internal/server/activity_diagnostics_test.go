package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/db"
)

func TestAIChatSSE_SourcesAndThinkPassthrough(t *testing.T) {
	var capturedSystem string
	mockLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Messages []ai.Message `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, m := range body.Messages {
			if m.Role == "system" {
				capturedSystem = m.Content
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		for _, tok := range []string{"<think>先核对原文", "[S2]</think>", "沉没成本不是成本 [S2]。"} {
			_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", tok)
			if fl != nil {
				fl.Flush()
			}
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer mockLLM.Close()

	srv, err := New(Config{
		DataDir:                      t.TempDir(),
		AIHTTP:                       mockLLM.Client(),
		AllowLoopbackUpstreamForTest: true,
		DisableMCP:                   true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	// 配置 DeepSeek 指向 mockLLM
	key := "sk-chat-sources-test"
	srv.syncLegacyAISettingsToRouting(mockLLM.URL+"/v1", "deepseek-r1", &key)

	// 写入带结构化块的课程单讲
	blocks := []db.Block{
		{Type: "heading", Text: "一、为什么总舍不得放弃"},
		{Type: "image", URL: "https://example.com/a.png"},
		{Type: "paragraph", Text: "沉没成本是已经发生且无法收回的投入。"},
		{Type: "paragraph", Text: "理性决策应只看边际收益与未来机会成本。"},
	}
	err = srv.DB().SaveLessonContent(db.ArticleRow{
		Kind:        "course",
		Enid:        "les_src_1",
		ProductEnid: "prod_src_1",
		Title:       "沉没成本不是成本",
		PlainText:   "一、为什么总舍不得放弃\n\n沉没成本是已经发生且无法收回的投入。\n\n理性决策应只看边际收益与未来机会成本。",
	}, blocks)
	if err != nil {
		t.Fatalf("SaveLessonContent: %v", err)
	}

	ts := httptest.NewServer(srv)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/ai/chat", "application/json", strings.NewReader(`{
		"lessonKind":"course",
		"lessonEnid":"les_src_1",
		"question":"请解释沉没成本"
	}`))
	if err != nil {
		t.Fatalf("POST /api/ai/chat: %v", err)
	}
	defer resp.Body.Close()

	var events []map[string]any
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &ev); err == nil {
			events = append(events, ev)
		}
	}
	if len(events) < 3 {
		t.Fatalf("expected at least 3 SSE events (sources, delta..., done), got %d: %+v", len(events), events)
	}

	// 首个事件必须是 sources
	rawSources, ok := events[0]["sources"].([]any)
	if !ok || len(rawSources) != 3 {
		t.Fatalf("expected 3 sources in first SSE event (skipping image block), got %+v", events[0])
	}
	s2 := rawSources[1].(map[string]any)
	if s2["id"] != "S2" || int(s2["blockIndex"].(float64)) != 2 {
		t.Fatalf("expected S2 at blockIndex 2, got %+v", s2)
	}

	// 系统提示词应包含 [S1] / [S2] / [S3]
	if !strings.Contains(capturedSystem, "[S1]") || !strings.Contains(capturedSystem, "[S2] 沉没成本是已经发生") {
		t.Fatalf("system prompt missing numbered sources:\n%s", capturedSystem)
	}

	// 拼接 delta 应完整保留 <think>...</think>
	var full strings.Builder
	hasDone := false
	for _, ev := range events[1:] {
		if d, ok := ev["delta"].(string); ok {
			full.WriteString(d)
		}
		if done, ok := ev["done"].(bool); ok && done {
			hasDone = true
		}
	}
	if full.String() != "<think>先核对原文[S2]</think>沉没成本不是成本 [S2]。" {
		t.Fatalf("expected intact <think> stream, got %q", full.String())
	}
	if !hasDone {
		t.Fatalf("expected final done=true event, got %+v", events)
	}
}

func TestActivityRoutes_EmptySeededLiveDeleteAndClear(t *testing.T) {
	dataDir := t.TempDir()
	srv, err := New(Config{
		DataDir:    dataDir,
		DisableMCP: true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	mux := http.NewServeMux()
	srv.registerActivityRoutes(mux)

	doReq := func(method, path string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s invalid json: %v body=%s", method, path, err, rec.Body.String())
		}
		return rec.Code, out
	}

	// 1. 空库兼容：artifacts 和 tasks 都是空数组 []
	code, emptyResp := doReq(http.MethodGet, "/api/activity")
	if code != 200 || emptyResp["ok"] != true {
		t.Fatalf("GET /api/activity empty failed: %d %+v", code, emptyResp)
	}
	emptyData := emptyResp["data"].(map[string]any)
	if len(emptyData["artifacts"].([]any)) != 0 || len(emptyData["tasks"].([]any)) != 0 {
		t.Fatalf("expected empty artifacts and tasks, got %+v", emptyData)
	}

	// 2. 创建真实 AI 作品文件并写入 entity_cache + activity_history + downloads + 实时内存状态
	imgDir := filepath.Join(dataDir, "ai-media", "images")
	vidDir := filepath.Join(dataDir, "ai-media", "videos")
	if err := os.MkdirAll(imgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(vidDir, 0o700); err != nil {
		t.Fatal(err)
	}
	imgPath := filepath.Join(imgDir, "img_demo1.png")
	vidPath := filepath.Join(vidDir, "vid_demo1.mp4")
	if err := os.WriteFile(imgPath, bytes.Repeat([]byte("P"), 1234), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vidPath, bytes.Repeat([]byte("V"), 5678), 0o600); err != nil {
		t.Fatal(err)
	}

	imgPayload, _ := json.Marshal([]ai.ImageGenResult{{
		ID:          "img_demo1",
		URL:         "/api/ai/media/images/img_demo1.png",
		FileName:    "img_demo1.png",
		Title:       "第一性原理图解",
		TargetKey:   "course:les_100",
		AspectRatio: "3:4",
		CreatedAt:   1700000100,
	}})
	_ = srv.DB().PutEntityCache(aiImagesCacheNamespace, "course:les_100", string(imgPayload), 0)

	vidDonePayload, _ := json.Marshal(ai.VideoJob{
		ID:          "vid_demo1",
		TargetKey:   "ebook:eb_9:ch_2",
		TargetKind:  "ebook",
		TargetID:    "eb_9:ch_2",
		Status:      "done",
		Title:       "认知偏差拆解视频",
		DurationSec: 42.5,
		VideoURL:    "/api/ai/media/videos/vid_demo1.mp4",
		PosterURL:   "/api/ai/media/videos/vid_demo1.png",
		CreatedAt:   1700000200,
		UpdatedAt:   1700000220,
	})
	_ = srv.DB().PutEntityCache(aiVideoJobCacheNS, "vid_demo1", string(vidDonePayload), 0)

	vidErrPayload, _ := json.Marshal(ai.VideoJob{
		ID:        "vid_err1",
		Status:    "error",
		Title:     "失败视频不应出现在成品列表",
		Error:     "ffmpeg error",
		CreatedAt: 1700000300,
	})
	_ = srv.DB().PutEntityCache(aiVideoJobCacheNS, "vid_err1", string(vidErrPayload), 0)

	_ = srv.DB().UpsertActivity(db.ActivityRecord{
		ID: "act_run", Kind: "sync", Title: "正在同步知识库", Status: "running", Summary: "同步中", UpdatedAt: 1700000500,
	})
	_ = srv.DB().UpsertActivity(db.ActivityRecord{
		ID: "act_done", Kind: "export", Title: "导出 Obsidian 完成", Status: "done", Summary: "共 12 篇", UpdatedAt: 1700000400,
	})
	_ = srv.DB().UpsertActivity(db.ActivityRecord{
		ID: "act_err", Kind: "download", Title: "下载失败记录", Status: "error", ErrorMsg: "网络超时", UpdatedAt: 1700000300,
	})
	_ = srv.DB().PutDownload(db.Download{
		Kind: "course", Enid: "dl_1", Title: "第01讲 音频", Status: "running",
	})

	// 模拟实时内存任务（安全加锁后释放）
	srv.batchPrefetch.mu.Lock()
	srv.batchPrefetch.status = "running"
	srv.batchPrefetch.currentEnid = "prod_b1"
	srv.batchPrefetch.items = []*BatchPrefetchItem{
		{Enid: "prod_b1", Title: "经济学", Status: "running", CachedLessons: 3, TotalLessons: 10},
	}
	srv.batchPrefetch.mu.Unlock()

	srv.learnBG.mu.Lock()
	srv.learnBG.embRunning = true
	srv.learnBG.embModel = "text-embedding-3-small"
	srv.learnBG.embTotal = 20
	srv.learnBG.mu.Unlock()

	code, fullResp := doReq(http.MethodGet, "/api/activity")
	if code != 200 {
		t.Fatalf("GET /api/activity seeded failed: %d %+v", code, fullResp)
	}
	data := fullResp["data"].(map[string]any)
	arts := data["artifacts"].([]any)
	if len(arts) != 2 {
		t.Fatalf("expected 2 finished artifacts (1 video + 1 image), got %d: %+v", len(arts), arts)
	}
	firstArt := arts[0].(map[string]any)
	secondArt := arts[1].(map[string]any)
	if firstArt["id"] != "vid_demo1" || firstArt["kind"] != "video" || int64(firstArt["sizeBytes"].(float64)) != 5678 {
		t.Fatalf("unexpected first artifact (video): %+v", firstArt)
	}
	if secondArt["id"] != "img_demo1" || secondArt["kind"] != "image" || int64(secondArt["sizeBytes"].(float64)) != 1234 {
		t.Fatalf("unexpected second artifact (image): %+v", secondArt)
	}

	tasks := data["tasks"].([]any)
	taskIDs := make(map[string]bool)
	for _, raw := range tasks {
		m := raw.(map[string]any)
		taskIDs[m["id"].(string)] = true
	}
	for _, want := range []string{"act_run", "act_done", "act_err", "live:batch_prefetch", "live:embedding", "download:course:dl_1"} {
		if !taskIDs[want] {
			t.Fatalf("missing expected task %q in %+v", want, taskIDs)
		}
	}

	// 3. DELETE /api/activity/{id} 删除单条记录
	code, delResp := doReq(http.MethodDelete, "/api/activity/act_err")
	if code != 200 || delResp["data"].(map[string]any)["deleted"] != true {
		t.Fatalf("DELETE /api/activity/act_err failed: %d %+v", code, delResp)
	}

	// 4. POST /api/activity/clear 清空已完成/失败/取消记录，保留 running 且绝不删除真实 AI 作品文件
	code, clearResp := doReq(http.MethodPost, "/api/activity/clear")
	if code != 200 || int(clearResp["data"].(map[string]any)["cleared"].(float64)) != 1 {
		t.Fatalf("POST /api/activity/clear expected cleared=1, got %d %+v", code, clearResp)
	}

	if _, err := os.Stat(imgPath); err != nil {
		t.Fatalf("real AI image file must NOT be deleted on clear: %v", err)
	}
	if _, err := os.Stat(vidPath); err != nil {
		t.Fatalf("real AI video file must NOT be deleted on clear: %v", err)
	}

	// 验证 act_run 仍在，act_done/act_err 已消失
	recs, err := srv.DB().ListActivities(50)
	if err != nil || len(recs) != 1 || recs[0].ID != "act_run" {
		t.Fatalf("expected only act_run remaining in activity_history, got %+v err=%v", recs, err)
	}
}

func TestDiagnosticsRoutes_ChecksAndStrictRedaction(t *testing.T) {
	dataDir := t.TempDir()
	fb := newFakeBackend("http://127.0.0.1:0")
	// 注入一个含手机号的昵称，验证体检报告绝不外泄手机号
	fb.setActive(UserInfo{UIDHazy: "u_secret_1", Nickname: "用户13812345678"})

	srv, err := New(Config{
		DataDir:    dataDir,
		Backend:    fb,
		MCPAddr:    "127.0.0.1:0",
		DisableMCP: false,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	// 写入各类高敏密钥/密码，验证 100% 脱敏
	deepseekKey := "sk-super-secret-deepseek-999999"
	embedKey := "sk-embed-secret-888888"
	webdavPass := "my-ultra-secret-webdav-pass"
	mcpToken := srv.mcpSrv.RevealToken()

	srv.syncLegacyAISettingsToRouting("https://api.deepseek.com/v1", "deepseek-chat", &deepseekKey)
	_ = srv.DB().SetProviderAPIKey(ai.EmbeddingKeyPoolID("openai"), embedKey)
	_ = srv.DB().SetSetting(embeddingConfigKey, `{"enabled":true,"providerId":"openai","baseUrl":"https://api.openai.com/v1","model":"text-embedding-3-small"}`)
	srv.learnBG.mu.Lock()
	srv.learnBG.embLastError = "upstream rejected key " + embedKey
	srv.learnBG.mu.Unlock()

	_ = srv.DB().SetSetting("sync_config_v1", fmt.Sprintf(`{"enabled":true,"mode":"webdav","webdavUrl":"https://alice:%s@dav.example.com/dedao","webdavUser":"alice","webdavPassword":%q,"hasPassword":true}`, webdavPass, webdavPass))

	mux := http.NewServeMux()
	srv.registerDiagnosticsRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/diagnostics", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("GET /api/diagnostics status=%d body=%s", rec.Code, rec.Body.String())
	}

	rawBody := rec.Body.String()
	for _, secret := range []string{deepseekKey, embedKey, webdavPass, "alice:" + webdavPass, "13812345678", mcpToken} {
		if secret != "" && strings.Contains(rawBody, secret) {
			t.Fatalf("SECURITY FAILURE: /api/diagnostics leaked secret %q in response:\n%s", secret, rawBody)
		}
	}

	var envelope struct {
		OK   bool              `json:"ok"`
		Data DiagnosticsReport `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("unmarshal diagnostics: %v", err)
	}
	rep := envelope.Data
	if !envelope.OK || rep.GeneratedAt <= 0 || rep.OS == "" || rep.Arch == "" || !strings.Contains(rep.Markdown, "本地体检报告") {
		t.Fatalf("unexpected diagnostics envelope: %+v", envelope)
	}

	seen := make(map[string]DiagnosticCheck)
	for _, c := range rep.Checks {
		if c.Status != "ok" && c.Status != "warn" && c.Status != "error" {
			t.Fatalf("invalid diagnostic status %q for check %s", c.Status, c.ID)
		}
		if strings.TrimSpace(c.Name) == "" || strings.TrimSpace(c.Summary) == "" || strings.TrimSpace(c.Category) == "" {
			t.Fatalf("incomplete diagnostic check: %+v", c)
		}
		seen[c.ID] = c
	}
	for _, id := range []string{"db", "auth", "ai", "embedding", "mcp", "video_env", "sync"} {
		if _, ok := seen[id]; !ok {
			t.Fatalf("missing required diagnostic check %q, got %+v", id, seen)
		}
	}
	if seen["db"].Status != "ok" {
		t.Fatalf("expected db check ok, got %+v", seen["db"])
	}
	if seen["auth"].Status != "ok" {
		t.Fatalf("expected auth check ok, got %+v", seen["auth"])
	}
	if seen["mcp"].Status != "ok" {
		t.Fatalf("expected mcp check ok when MCP enabled, got %+v", seen["mcp"])
	}
}

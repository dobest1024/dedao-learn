package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/db"
)

const learnTestSecret = "sk-learn-upgrade-secret-777"

// newLearnMockLLM 模拟 OpenAI 兼容 chat/completions 与 embeddings 服务。
func newLearnMockLLM(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	embCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/chat/completions":
			var body struct {
				Messages []ai.Message `json:"messages"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			sys, last := "", ""
			for _, m := range body.Messages {
				if m.Role == "system" {
					sys = m.Content
				}
				if m.Role == "user" {
					last = m.Content
				}
			}
			reply := "AI回复"
			switch {
			case strings.Contains(sys, "中文早报"):
				reply = "今天先复习经济学。"
			case strings.Contains(sys, "提炼课程留言"):
				reply = `[{"category":"作者解答","text":"作者补充","sources":[1]}]`
			case strings.Contains(sys, "思维模型提炼师"):
				reply = `{"candidates":[{"name":"复利效应","category":"投资","summary":"收益再投入带来指数增长","boundaries":"需要长期稳定回报","pitfalls":"忽视回撤","myCases":""},{"name":"安全边际","category":"投资","summary":"留足犯错空间","boundaries":"估值可靠时","pitfalls":"过度保守","myCases":""}]}`
			case strings.Contains(sys, "知识架构师"):
				reply = "# 定价专题\n## 一句话核心认知\n价格是价值的信号 [1]"
			case strings.Contains(sys, "决策诊断教练"):
				reply = "## 问题重述\n多框架诊断完成：" + fmt.Sprint(strings.Contains(sys, "机会成本"))
			case strings.Contains(sys, "专题研究本的研究助理"):
				reply = "专题合成回答 [1] 资料包含价格歧视=" + fmt.Sprint(strings.Contains(sys, "三级价格歧视"))
			default:
				reply = "书房圆桌回答：" + last
			}
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, reply)
		case "/v1/embeddings":
			embCalls++
			if r.Header.Get("Authorization") != "Bearer "+learnTestSecret {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"bad key"}`))
				return
			}
			var body struct {
				Input []string `json:"input"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			type item struct {
				Index     int       `json:"index"`
				Embedding []float64 `json:"embedding"`
			}
			out := []item{}
			for i, in := range body.Input {
				vec := []float64{0, 1, 0}
				if strings.Contains(in, "滚雪球") || strings.Contains(in, "长期增长") {
					vec = []float64{1, 0, 0}
				}
				out = append(out, item{Index: i, Embedding: vec})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": out})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &embCalls
}

func newLearnServer(t *testing.T, mock *httptest.Server) (*Server, *httptest.Server) {
	t.Helper()
	cfg := Config{DataDir: t.TempDir(), DisableMCP: true}
	if mock != nil {
		cfg.AIHTTP = mock.Client()
	}
	srv, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(func() {
		ts.Close()
		_ = srv.Close()
	})
	return srv, ts
}

func learnCall(t *testing.T, base, method, path string, body any) (int, map[string]any, string) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, base+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if strings.Contains(string(raw), learnTestSecret) {
		t.Fatalf("%s %s leaked api key", method, path)
	}
	return resp.StatusCode, out, string(raw)
}

func learnSSE(t *testing.T, base, path string, body any) []map[string]any {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(base+path, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("SSE %s status %d: %s", path, resp.StatusCode, raw)
	}
	var frames []map[string]any
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<22)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var f map[string]any
		if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &f) == nil {
			frames = append(frames, f)
		}
	}
	return frames
}

func sseText(frames []map[string]any) string {
	var b strings.Builder
	for _, f := range frames {
		if d, ok := f["delta"].(string); ok {
			b.WriteString(d)
		}
	}
	return b.String()
}

func lastFrame(frames []map[string]any) map[string]any {
	if len(frames) == 0 {
		return map[string]any{}
	}
	return frames[len(frames)-1]
}

func configureMockDeepseek(t *testing.T, base string, mock *httptest.Server) {
	t.Helper()
	code, out, _ := learnCall(t, base, http.MethodPut, "/api/ai/providers", map[string]any{
		"defaultProvider": "deepseek",
		"defaultModel":    "deepseek-chat",
		"scenarios":       map[string]any{"chatProvider": "deepseek", "chatModel": "deepseek-chat", "guideProvider": "deepseek", "guideModel": "deepseek-chat"},
		"providerUpdate":  map[string]any{"id": "deepseek", "baseUrl": mock.URL + "/v1", "model": "deepseek-chat", "apiKey": learnTestSecret},
	})
	if code != 200 {
		t.Fatalf("configure provider: %d %+v", code, out)
	}
}

func TestAIThreadRoutesAndBrainAskPersistence(t *testing.T) {
	srv, ts := newLearnServer(t, nil)
	d := srv.DB()
	_ = d.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: "l1", ProductEnid: "p1", Title: "飞轮", PlainText: "正反馈飞轮让增长持续"}, nil)

	// 未配置模型：降级摘要也会持久化并在末帧返回 threadId
	frames := learnSSE(t, ts.URL, "/api/brain/ask", map[string]any{"question": "正反馈飞轮是什么", "saveThread": true})
	done := lastFrame(frames)
	tid, _ := done["threadId"].(string)
	if done["done"] != true || tid == "" {
		t.Fatalf("expected done frame with threadId, got %+v", done)
	}
	// 继续同一线程追问
	frames = learnSSE(t, ts.URL, "/api/brain/ask", map[string]any{"question": "举个飞轮例子", "threadId": tid})
	if lastFrame(frames)["threadId"] != tid {
		t.Fatalf("follow-up should reuse thread: %+v", lastFrame(frames))
	}
	// 不请求持久化时不返回 threadId
	frames = learnSSE(t, ts.URL, "/api/brain/ask", map[string]any{"question": "飞轮"})
	if _, ok := lastFrame(frames)["threadId"]; ok {
		t.Fatal("threadId should be absent when persistence not requested")
	}

	code, out, _ := learnCall(t, ts.URL, http.MethodGet, "/api/ai/threads?kind=brain&targetKey=library", nil)
	threads := out["data"].(map[string]any)["threads"].([]any)
	if code != 200 || len(threads) != 1 {
		t.Fatalf("list threads: %d %+v", code, out)
	}
	th := threads[0].(map[string]any)
	if len(th["messages"].([]any)) != 4 || len(th["citations"].([]any)) == 0 {
		t.Fatalf("thread should hold 2 turns + citations: %+v", th)
	}
	// 重启后仍在（同数据目录重新打开）
	code, out, _ = learnCall(t, ts.URL, http.MethodPut, "/api/ai/threads/"+tid, map[string]any{"title": "飞轮研究"})
	if code != 200 || out["data"].(map[string]any)["title"] != "飞轮研究" {
		t.Fatalf("PUT thread: %d %+v", code, out)
	}
	code, out, _ = learnCall(t, ts.URL, http.MethodPost, "/api/ai/threads", map[string]any{
		"kind": "lesson", "targetKey": "course:l1", "messages": []map[string]any{{"role": "user", "content": "这讲讲什么"}, {"role": "assistant", "content": "讲飞轮"}},
	})
	if code != 200 || out["data"].(map[string]any)["id"] == "" {
		t.Fatalf("POST thread: %d %+v", code, out)
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodPost, "/api/ai/threads", map[string]any{"kind": "lesson"})
	if code != 400 {
		t.Fatalf("thread without targetKey should be 400, got %d", code)
	}
	// ⌘K 全文搜索可命中历史 AI 对话（FTS5 ai_thread）
	if hits, _ := d.SearchIndexCandidates([]string{"讲飞轮"}, []string{"ai_thread"}, 5); len(hits) != 1 {
		t.Fatalf("ai thread should be indexed: %+v", hits)
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodDelete, "/api/ai/threads/"+tid, nil)
	if code != 200 {
		t.Fatalf("delete thread: %d", code)
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodDelete, "/api/ai/threads/"+tid, nil)
	if code != 404 {
		t.Fatalf("second delete should 404, got %d", code)
	}
}

func TestTopicsNotebookFlow(t *testing.T) {
	mock, _ := newLearnMockLLM(t)
	srv, ts := newLearnServer(t, mock)
	d := srv.DB()
	_ = d.UpsertProduct(db.Product{Enid: "p1", Category: "bauhinia", Kind: "course", Title: "经济学讲义", Author: "薛兆丰"})
	_ = d.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: "l1", ProductEnid: "p1", Title: "价格歧视", PlainText: "三级价格歧视按人群分市场定价。"}, nil)
	hl, _ := d.CreateHighlight(db.Highlight{ProductEnid: "p1", ProductTitle: "经济学讲义", LessonKind: "course", LessonEnid: "l1", LessonTitle: "价格歧视", Text: "定价即定位", Note: "记住"})

	code, out, _ := learnCall(t, ts.URL, http.MethodPost, "/api/topics", map[string]any{"title": "定价专题", "description": "怎么定价"})
	if code != 200 {
		t.Fatalf("create topic: %d %+v", code, out)
	}
	topicID := out["data"].(map[string]any)["id"].(string)
	code, out, _ = learnCall(t, ts.URL, http.MethodPost, "/api/topics/"+topicID+"/sources", map[string]any{
		"sources": []map[string]any{
			{"sourceKind": "lesson", "lessonKind": "course", "lessonEnid": "l1"},
			{"sourceKind": "highlight", "lessonEnid": hl.ID},
			{"sourceKind": "course", "productEnid": "p1"},
		},
	})
	if code != 200 {
		t.Fatalf("add sources: %d %+v", code, out)
	}
	added := out["data"].(map[string]any)["added"].([]any)
	if added[0].(map[string]any)["title"] != "价格歧视" || added[0].(map[string]any)["productEnid"] != "p1" {
		t.Fatalf("lesson source not enriched: %+v", added[0])
	}
	if added[1].(map[string]any)["snippet"] == "" {
		t.Fatalf("highlight source not enriched: %+v", added[1])
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodPost, "/api/topics/"+topicID+"/sources", map[string]any{"sourceKind": "weird", "title": "x"})
	if code != 400 {
		t.Fatalf("invalid sourceKind should 400, got %d", code)
	}

	// 未配置模型：SSE 首帧引用 + 降级回答 + 自动持久化到 topic 线程
	frames := learnSSE(t, ts.URL, "/api/topics/"+topicID+"/ask", map[string]any{"question": "价格歧视有哪些类型？"})
	if cits, ok := frames[0]["citations"].([]any); !ok || len(cits) < 2 {
		t.Fatalf("first frame should carry citations: %+v", frames[0])
	}
	tid1, _ := lastFrame(frames)["threadId"].(string)
	if tid1 == "" || !strings.Contains(sseText(frames), "资料对照") {
		t.Fatalf("fallback topic ask failed: %+v", frames)
	}
	// 无模型演进活文档：结构化兜底
	code, out, _ = learnCall(t, ts.URL, http.MethodPost, "/api/topics/"+topicID+"/synthesize", map[string]any{})
	if code != 200 || out["data"].(map[string]any)["isFallback"] != true || !strings.Contains(out["data"].(map[string]any)["livingDoc"].(string), "资料地图") {
		t.Fatalf("fallback synthesize: %d %+v", code, out)
	}

	// 配置模型后：AI 合成回答续写同一线程
	configureMockDeepseek(t, ts.URL, mock)
	frames = learnSSE(t, ts.URL, "/api/topics/"+topicID+"/ask", map[string]any{"question": "总结一下"})
	if !strings.Contains(sseText(frames), "资料包含价格歧视=true") {
		t.Fatalf("AI topic ask should include source full text: %q", sseText(frames))
	}
	if lastFrame(frames)["threadId"] != tid1 {
		t.Fatalf("should continue latest topic thread: %+v", lastFrame(frames))
	}
	frames = learnSSE(t, ts.URL, "/api/topics/"+topicID+"/ask", map[string]any{"question": "新话题", "newThread": true})
	if tid2, _ := lastFrame(frames)["threadId"].(string); tid2 == "" || tid2 == tid1 {
		t.Fatalf("newThread should create another thread: %+v", lastFrame(frames))
	}
	code, out, _ = learnCall(t, ts.URL, http.MethodPost, "/api/topics/"+topicID+"/synthesize", map[string]any{})
	if code != 200 || out["data"].(map[string]any)["isFallback"] != false || !strings.Contains(out["data"].(map[string]any)["livingDoc"].(string), "价格是价值的信号") {
		t.Fatalf("AI synthesize: %d %+v", code, out)
	}

	code, out, _ = learnCall(t, ts.URL, http.MethodGet, "/api/topics/"+topicID, nil)
	detail := out["data"].(map[string]any)
	if code != 200 || len(detail["sources"].([]any)) != 3 || len(detail["threads"].([]any)) != 2 || !strings.Contains(detail["livingDoc"].(string), "价格是价值") {
		t.Fatalf("topic detail: %d %+v", code, detail)
	}
	code, out, _ = learnCall(t, ts.URL, http.MethodPatch, "/api/topics/"+topicID, map[string]any{"title": "定价研究", "livingDoc": "# 手改"})
	if code != 200 || out["data"].(map[string]any)["title"] != "定价研究" {
		t.Fatalf("patch topic: %d %+v", code, out)
	}
	srcID := detail["sources"].([]any)[0].(map[string]any)["id"].(string)
	code, _, _ = learnCall(t, ts.URL, http.MethodDelete, "/api/topics/"+topicID+"/sources/"+srcID, nil)
	if code != 200 {
		t.Fatalf("delete source: %d", code)
	}
	code, out, _ = learnCall(t, ts.URL, http.MethodGet, "/api/topics", nil)
	if code != 200 || len(out["data"].(map[string]any)["topics"].([]any)) != 1 {
		t.Fatalf("list topics: %+v", out)
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodDelete, "/api/topics/"+topicID, nil)
	if code != 200 {
		t.Fatalf("delete topic: %d", code)
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodGet, "/api/topics/"+topicID, nil)
	if code != 404 {
		t.Fatalf("deleted topic should 404, got %d", code)
	}
}

func TestMentalModelsExtractAndDiagnose(t *testing.T) {
	mock, _ := newLearnMockLLM(t)
	srv, ts := newLearnServer(t, mock)
	d := srv.DB()
	_ = d.UpsertProduct(db.Product{Enid: "p1", Category: "bauhinia", Kind: "course", Title: "经济学讲义", Author: "薛兆丰"})
	_ = d.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: "l1", ProductEnid: "p1", Title: "成本",
		PlainText: "机会成本是放弃的最高价值。沉没成本不是成本，理性决策只看未来。边际效应决定了最后一单位的价值。"}, nil)

	// 无模型：本地划重点兜底
	code, out, _ := learnCall(t, ts.URL, http.MethodPost, "/api/models/extract", map[string]any{"sourceType": "lesson", "lessonKind": "course", "lessonEnid": "l1"})
	if code != 200 {
		t.Fatalf("extract fallback: %d %+v", code, out)
	}
	data := out["data"].(map[string]any)
	cands := data["candidates"].([]any)
	if data["isFallback"] != true || len(cands) < 2 {
		t.Fatalf("fallback should give >=2 candidates: %+v", data)
	}
	first := cands[0].(map[string]any)
	if first["sourceProductEnid"] != "p1" || first["sourceLessonEnid"] != "l1" || first["sourceProductTitle"] != "经济学讲义" {
		t.Fatalf("candidate should carry source: %+v", first)
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodPost, "/api/models/extract", map[string]any{"sourceType": "lesson"})
	if code != 400 {
		t.Fatalf("extract with no content should 400, got %d", code)
	}

	// CRUD
	code, out, _ = learnCall(t, ts.URL, http.MethodPost, "/api/models", map[string]any{"name": "机会成本", "category": "经济学", "summary": "放弃的最高价值", "sourceProductEnid": "p1"})
	if code != 200 {
		t.Fatalf("create model: %d %+v", code, out)
	}
	mid := out["data"].(map[string]any)["id"].(string)
	code, out, _ = learnCall(t, ts.URL, http.MethodPatch, "/api/models/"+mid, map[string]any{"myCases": "辞职创业前算一算"})
	if code != 200 || out["data"].(map[string]any)["myCases"] != "辞职创业前算一算" {
		t.Fatalf("patch model: %d %+v", code, out)
	}
	_, _ = d.CreateMentalModel(db.MentalModel{Name: "沉没成本", Category: "决策", Summary: "已发生不可收回的成本不应影响决策"})
	code, out, _ = learnCall(t, ts.URL, http.MethodGet, "/api/models?q=辞职", nil)
	if code != 200 || len(out["data"].(map[string]any)["models"].([]any)) != 1 {
		t.Fatalf("search models: %+v", out)
	}

	// 无模型诊断：首帧 models + 结构化模板 + use_count+1
	frames := learnSSE(t, ts.URL, "/api/models/diagnose", map[string]any{"dilemma": "要不要放弃已投入两年的项目，转去做新机会？成本怎么算", "modelIds": []string{mid}})
	if ms, ok := frames[0]["models"].([]any); !ok || len(ms) != 1 || ms[0].(map[string]any)["name"] != "机会成本" {
		t.Fatalf("first frame should list chosen models: %+v", frames[0])
	}
	if !strings.Contains(sseText(frames), "行动矩阵") || lastFrame(frames)["done"] != true {
		t.Fatalf("fallback diagnosis: %+v", frames)
	}
	m, _ := d.GetMentalModel(mid)
	if m.UseCount != 1 {
		t.Fatalf("use_count should be 1, got %d", m.UseCount)
	}

	// 配置模型：AI 抽取 + 自动匹配模型诊断
	configureMockDeepseek(t, ts.URL, mock)
	code, out, _ = learnCall(t, ts.URL, http.MethodPost, "/api/models/extract", map[string]any{"sourceType": "highlights", "contextText": "复利与安全边际"})
	data = out["data"].(map[string]any)
	if code != 200 || data["isFallback"] != false || len(data["candidates"].([]any)) != 2 {
		t.Fatalf("AI extract: %d %+v", code, out)
	}
	frames = learnSSE(t, ts.URL, "/api/models/diagnose", map[string]any{"dilemma": "沉没成本和机会成本怎么权衡", "saveThread": true})
	if ms := frames[0]["models"].([]any); len(ms) != 2 {
		t.Fatalf("auto-match should pick all (<5) models: %+v", frames[0])
	}
	if !strings.Contains(sseText(frames), "多框架诊断完成：true") || lastFrame(frames)["threadId"] == nil {
		t.Fatalf("AI diagnose: %+v", frames)
	}
	m, _ = d.GetMentalModel(mid)
	if m.UseCount != 2 {
		t.Fatalf("use_count should be 2, got %d", m.UseCount)
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodDelete, "/api/models/"+mid, nil)
	if code != 200 {
		t.Fatalf("delete model: %d", code)
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodPost, "/api/models/diagnose", map[string]any{"dilemma": " "})
	if code != 400 {
		t.Fatalf("empty dilemma should 400, got %d", code)
	}
}

func TestEmbeddingConfigIndexAndHybridAsk(t *testing.T) {
	mock, embCalls := newLearnMockLLM(t)
	srv, ts := newLearnServer(t, mock)
	srv.SetEmbeddingIndexTuningForTest(2, 0)
	d := srv.DB()
	_ = d.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: "a1", ProductEnid: "p1", Title: "时间复利", PlainText: "时间复利效应需要耐心。"}, nil)
	_ = d.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: "a2", ProductEnid: "p2", Title: "滚雪球", PlainText: "巴菲特：人生就像滚雪球，找到湿雪和长坡。"}, nil)
	_ = d.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: "a3", ProductEnid: "p3", Title: "营销", PlainText: "品牌定位与渠道。"}, nil)

	code, out, _ := learnCall(t, ts.URL, http.MethodGet, "/api/ai/embedding/config", nil)
	cfg := out["data"].(map[string]any)
	if code != 200 || cfg["enabled"] != false || cfg["providerId"] != "ollama" || cfg["model"] != "nomic-embed-text" {
		t.Fatalf("default embedding config: %+v", cfg)
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodPost, "/api/ai/embedding/index", nil)
	if code != 400 {
		t.Fatalf("index while disabled should 400, got %d", code)
	}
	code, out, _ = learnCall(t, ts.URL, http.MethodPut, "/api/ai/embedding/config", map[string]any{
		"enabled": true, "providerId": "custom", "baseUrl": mock.URL + "/v1", "model": "mock-emb", "apiKey": learnTestSecret,
	})
	cfg = out["data"].(map[string]any)
	if code != 200 || cfg["hasKey"] != true || cfg["model"] != "mock-emb" {
		t.Fatalf("put embedding config: %d %+v", code, cfg)
	}
	if k, _ := d.GetProviderAPIKey(ai.EmbeddingKeyPoolID("custom")); k != learnTestSecret {
		t.Fatal("embedding key should be stored in provider key pool")
	}
	code, _, _ = learnCall(t, ts.URL, http.MethodPut, "/api/ai/embedding/config", map[string]any{"baseUrl": "ftp://x"})
	if code != 400 {
		t.Fatalf("invalid baseUrl should 400, got %d", code)
	}

	code, _, _ = learnCall(t, ts.URL, http.MethodPost, "/api/ai/embedding/index", nil)
	if code != 200 {
		t.Fatalf("start index: %d", code)
	}
	deadline := time.Now().Add(5 * time.Second)
	var st map[string]any
	for time.Now().Before(deadline) {
		_, out, _ = learnCall(t, ts.URL, http.MethodGet, "/api/ai/embedding/status", nil)
		st = out["data"].(map[string]any)
		if st["running"] == false && st["indexedCount"].(float64) >= 3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st["indexedCount"].(float64) != 3 || st["totalDocs"].(float64) != 3 || st["lastError"] != "" {
		t.Fatalf("index should embed 3 docs: %+v", st)
	}
	callsAfterIndex := *embCalls

	// 混合检索：「长期增长」与滚雪球零词面重合，仅靠向量召回
	frames := learnSSE(t, ts.URL, "/api/brain/ask", map[string]any{"question": "长期增长"})
	cits, _ := frames[0]["citations"].([]any)
	found := false
	for _, c := range cits {
		if c.(map[string]any)["lessonEnid"] == "a2" {
			found = true
		}
	}
	if !found || *embCalls == callsAfterIndex {
		t.Fatalf("hybrid ask should surface semantic doc a2: %+v", cits)
	}
	// 错误密钥 → 索引报错记录 lastError，检索平滑回退
	_, _, _ = learnCall(t, ts.URL, http.MethodPut, "/api/ai/embedding/config", map[string]any{"apiKey": "sk-wrong"})
	_ = d.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: "a4", ProductEnid: "p4", Title: "新课", PlainText: "新增内容"}, nil)
	_, _, _ = learnCall(t, ts.URL, http.MethodPost, "/api/ai/embedding/index", nil)
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, out, _ = learnCall(t, ts.URL, http.MethodGet, "/api/ai/embedding/status", nil)
		st = out["data"].(map[string]any)
		if st["running"] == false && st["lastError"] != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st["lastError"] == "" || strings.Contains(fmt.Sprint(st), "sk-wrong") {
		t.Fatalf("expected sanitized lastError: %+v", st)
	}
	frames = learnSSE(t, ts.URL, "/api/brain/ask", map[string]any{"question": "时间复利"})
	if lastFrame(frames)["done"] != true {
		t.Fatalf("ask must still succeed when embedding fails: %+v", frames)
	}
	code, out, _ = learnCall(t, ts.URL, http.MethodDelete, "/api/ai/embedding/index", nil)
	if code != 200 {
		t.Fatalf("stop index: %d %+v", code, out)
	}
	code, out, _ = learnCall(t, ts.URL, http.MethodGet, "/api/brain/index-stats", nil)
	if code != 200 || out["data"].(map[string]any)["embeddingEnabled"] != true {
		t.Fatalf("index stats: %+v", out)
	}
}

func TestEbookChapterBackfillRoute(t *testing.T) {
	srv, ts := newLearnServer(t, nil)
	d := srv.DB()
	chunk, _ := json.Marshal(map[string]any{"pages": []map[string]any{{"svg": `<svg><text y="1">系统1快速直觉</text></svg>`}}})
	_ = d.PutEbookChunk("eb", "c1", 0, "L", string(chunk))
	code, out, _ := learnCall(t, ts.URL, http.MethodPost, "/api/brain/ebook-backfill", nil)
	if code != 200 || out["data"].(map[string]any)["ebookChapters"].(float64) != 1 {
		t.Fatalf("backfill route: %d %+v", code, out)
	}
	// 电子书章节进入 ⌘K 搜索候选与 brain 关联
	frames := learnSSE(t, ts.URL, "/api/brain/ask", map[string]any{"question": "系统1快速直觉"})
	cits, _ := frames[0]["citations"].([]any)
	if len(cits) == 0 || cits[0].(map[string]any)["kind"] != "ebook" || cits[0].(map[string]any)["lessonKind"] != "ebook" || cits[0].(map[string]any)["lessonEnid"] != "c1" {
		t.Fatalf("ebook chapter should be cited: %+v", cits)
	}
}

func TestDisableEmbeddingStopsIndexBeforeSaveReturns(t *testing.T) {
	mock, calls := newLearnMockLLM(t)
	srv, ts := newLearnServer(t, mock)
	srv.SetEmbeddingIndexTuningForTest(1, time.Second)
	for _, id := range []string{"a", "b", "c", "d"} {
		if err := srv.db.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: id, PlainText: "content " + id}, nil); err != nil {
			t.Fatal(err)
		}
	}
	configure := func(body map[string]any) {
		if code, _, _ := learnCall(t, ts.URL, "PUT", "/api/ai/embedding/config", body); code != 200 {
			t.Fatal(code)
		}
	}
	configure(map[string]any{"enabled": true, "providerId": "custom", "baseUrl": mock.URL + "/v1", "model": "mock-emb", "apiKey": learnTestSecret})
	start := func() {
		if code, _, _ := learnCall(t, ts.URL, "POST", "/api/ai/embedding/index", nil); code != 200 {
			t.Fatal(code)
		}
	}
	waitCount := func(want int) {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if st := srv.embeddingStatus(); st.IndexedCount == want && (want != 4 || !st.Running) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("did not reach %d indexed documents", want)
	}
	start()
	waitCount(1)
	configure(map[string]any{"enabled": false})
	if st := srv.embeddingStatus(); st.Running || st.Enabled {
		t.Fatal("index still running after disabling")
	}
	if *calls != 1 {
		t.Fatal("unexpected extra requests")
	}
	configure(map[string]any{"enabled": true})
	srv.SetEmbeddingIndexTuningForTest(1, 0)
	start()
	waitCount(4)
	if *calls != 4 {
		t.Fatal("resume did not process only the missing documents")
	}
}

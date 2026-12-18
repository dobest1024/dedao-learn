package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/db"
)

func TestTodayFocusAggregation(t *testing.T) {
	srv, err := New(Config{DataDir: t.TempDir(), DisableMCP: true})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 空库：所有字段齐全且切片非 null，resumeLesson 为 null
	code, out, _ := apiCall(t, ts.URL, http.MethodGet, "/api/today/focus", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/today/focus empty: %d %+v", code, out)
	}
	d0 := out["data"].(map[string]any)
	for _, k := range []string{"dueReviewCount", "dueCardsPreview", "openActionsTop", "resumeLesson", "streakDays", "todaySeconds", "mentalModelCount", "topicCount"} {
		if _, ok := d0[k]; !ok {
			t.Fatalf("missing field %q in %+v", k, d0)
		}
	}
	if d0["resumeLesson"] != nil || d0["dueCardsPreview"] == nil || d0["openActionsTop"] == nil {
		t.Fatalf("unexpected empty focus: %+v", d0)
	}

	d := srv.DB()
	if err := d.UpsertProduct(db.Product{Enid: "p_focus", Category: "bauhinia", Kind: "course", Title: "专注课"}); err != nil {
		t.Fatal(err)
	}
	if err := d.SyncCourseArticles("p_focus", []db.ArticleRow{
		{Kind: "course", Enid: "f1", Title: "第一讲", OrderNum: 1, Seq: 0},
		{Kind: "course", Enid: "f2", Title: "第二讲", OrderNum: 2, Seq: 1},
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveLessonProgress("course", "f1", 42, 0, nil); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if _, err := d.CreateReviewCard(db.ReviewCard{Front: fmt.Sprintf("问题 %d", i), Back: "答案"}); err != nil {
			t.Fatal(err)
		}
		if _, err := d.CreateActionItem(db.ActionItem{Text: fmt.Sprintf("行动 %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.RecordPulse("p_focus", "f1", "listen", 120); err != nil {
		t.Fatal(err)
	}

	code, out, _ = apiCall(t, ts.URL, http.MethodGet, "/api/today/focus", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/today/focus: %d %+v", code, out)
	}
	data := out["data"].(map[string]any)
	if int(data["dueReviewCount"].(float64)) != 4 {
		t.Fatalf("dueReviewCount want 4, got %+v", data["dueReviewCount"])
	}
	if n := len(data["dueCardsPreview"].([]any)); n != 3 {
		t.Fatalf("dueCardsPreview want 3, got %d", n)
	}
	if n := len(data["openActionsTop"].([]any)); n != 3 {
		t.Fatalf("openActionsTop want 3, got %d", n)
	}
	rl, ok := data["resumeLesson"].(map[string]any)
	if !ok || rl["lessonEnid"] != "f1" || rl["reason"] != "continue" || rl["productTitle"] != "专注课" || rl["listenPosition"].(float64) != 42 {
		t.Fatalf("unexpected resumeLesson: %+v", data["resumeLesson"])
	}
	if int(data["todaySeconds"].(float64)) < 120 || int(data["streakDays"].(float64)) < 1 {
		t.Fatalf("unexpected stats in focus: %+v", data)
	}
}

func TestFeynmanFollowupFallbackThreeRounds(t *testing.T) {
	srv, err := New(Config{DataDir: t.TempDir(), DisableMCP: true})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()
	srv.AIService().Agents().SetSearchDirsForTest([]string{t.TempDir()}, nil)
	ts := httptest.NewServer(srv)
	defer ts.Close()

	code, _, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ai/feynman/followup", map[string]any{"question": "  "})
	if code != http.StatusBadRequest {
		t.Fatalf("empty question should be 400, got %d", code)
	}

	question := "为什么沉没成本不是成本？"
	history := []map[string]string{}
	var last map[string]any
	for round := 1; round <= 3; round++ {
		history = append(history, map[string]string{"role": "user", "content": fmt.Sprintf("第 %d 轮作答：因为决策只看未来。", round)})
		code, out, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ai/feynman/followup", map[string]any{
			"question":    question,
			"history":     history,
			"contextText": "沉没成本不是成本，理性决策面向未来。",
			"keyPoints":   []string{"决策只看未来收益与成本", "已付出不可收回"},
			"providerId":  "deepseek", // 未配置 Key → 必然走本地兜底
		})
		if code != http.StatusOK {
			t.Fatalf("round %d: %d %+v", round, code, out)
		}
		last = out["data"].(map[string]any)
		if last["isFallback"] != true || strings.TrimSpace(last["reply"].(string)) == "" {
			t.Fatalf("round %d expected fallback reply: %+v", round, last)
		}
		if round < 3 {
			if last["readyToGrade"] != false || strings.TrimSpace(last["followUpQuestion"].(string)) == "" || last["suggestedModel"] != nil {
				t.Fatalf("round %d should continue asking: %+v", round, last)
			}
			history = append(history, map[string]string{"role": "assistant", "content": last["followUpQuestion"].(string)})
		}
		switch round {
		case 1:
			if !strings.Contains(last["followUpQuestion"].(string), "因果") {
				t.Fatalf("round 1 should probe causality: %+v", last)
			}
		case 2:
			if !strings.Contains(last["followUpQuestion"].(string), "反例") {
				t.Fatalf("round 2 should probe counterexamples: %+v", last)
			}
		}
	}
	if last["readyToGrade"] != true || last["followUpQuestion"] != "" {
		t.Fatalf("round 3 should be readyToGrade: %+v", last)
	}
	sm, ok := last["suggestedModel"].(map[string]any)
	if !ok || !strings.Contains(sm["name"].(string), "沉没成本") || !strings.Contains(sm["summary"].(string), "决策只看未来") {
		t.Fatalf("unexpected suggestedModel: %+v", last["suggestedModel"])
	}
}

func TestFeynmanFollowupAIPath(t *testing.T) {
	ai.ClearLocalProbeCacheForTest()
	var (
		mu      sync.Mutex
		sysSeen string
		calls   int
	)
	mockLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"data":[{"id":"deepseek-chat"}]}`)
		case "/v1/chat/completions":
			var body struct {
				Messages []ai.Message `json:"messages"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			calls++
			for _, m := range body.Messages {
				if m.Role == "system" {
					sysSeen = m.Content
				}
			}
			mu.Unlock()
			content := `{"reply":"点评：因果说得不错","followUpQuestion":"那它在什么情况下会失效？","readyToGrade":false}`
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, content)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockLLM.Close()

	srv, err := New(Config{
		DataDir:                      t.TempDir(),
		DisableMCP:                   true,
		AIHTTP:                       mockLLM.Client(),
		AllowLoopbackUpstreamForTest: true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()
	srv.AIService().Agents().SetSearchDirsForTest([]string{t.TempDir()}, nil)
	ts := httptest.NewServer(srv)
	defer ts.Close()

	code, putProv, _ := apiCall(t, ts.URL, http.MethodPut, "/api/ai/providers", map[string]any{
		"defaultProvider": "deepseek",
		"defaultModel":    "deepseek-chat",
		"providerUpdate": map[string]any{
			"id":      "deepseek",
			"baseUrl": mockLLM.URL + "/v1",
			"model":   "deepseek-chat",
			"apiKey":  "sk-followup-test-only",
		},
	})
	if code != http.StatusOK {
		t.Fatalf("PUT /api/ai/providers: %d %+v", code, putProv)
	}

	// 第 1 轮：模型继续追问
	code, out, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ai/feynman/followup", map[string]any{
		"question": "为什么沉没成本不是成本？",
		"history":  []map[string]string{{"role": "user", "content": "因为钱已经花出去了"}},
	})
	if code != http.StatusOK {
		t.Fatalf("followup AI round1: %d %+v", code, out)
	}
	d1 := out["data"].(map[string]any)
	if d1["isFallback"] != false || d1["readyToGrade"] != false || d1["followUpQuestion"] != "那它在什么情况下会失效？" || d1["suggestedModel"] != nil {
		t.Fatalf("unexpected AI round1: %+v", d1)
	}

	// 第 3 轮：即使模型仍想追问，也强制 readyToGrade 并补全 suggestedModel
	code, out, _ = apiCall(t, ts.URL, http.MethodPost, "/api/ai/feynman/followup", map[string]any{
		"question":  "为什么沉没成本不是成本？",
		"keyPoints": []string{"决策只看未来"},
		"history": []map[string]string{
			{"role": "user", "content": "a1"}, {"role": "assistant", "content": "q1"},
			{"role": "user", "content": "a2"}, {"role": "assistant", "content": "q2"},
			{"role": "user", "content": "a3"},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("followup AI round3: %d %+v", code, out)
	}
	d3 := out["data"].(map[string]any)
	if d3["isFallback"] != false || d3["readyToGrade"] != true || d3["followUpQuestion"] != "" || d3["suggestedModel"] == nil {
		t.Fatalf("unexpected AI round3: %+v", d3)
	}
	mu.Lock()
	defer mu.Unlock()
	if calls < 2 || !strings.Contains(sysSeen, "苏格拉底") {
		t.Fatalf("expected LLM called with socratic system prompt, calls=%d", calls)
	}
}

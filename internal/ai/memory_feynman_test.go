package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMemoryReadWriteAndPromptInjection(t *testing.T) {
	dir := t.TempDir()
	doc, err := ReadMemory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Content != "" || doc.DefaultTemplate == "" {
		t.Fatalf("unexpected initial memory doc: %+v", doc)
	}

	written, err := WriteMemory(dir, "我是分布式系统架构师，偏好软件工程类比。")
	if err != nil {
		t.Fatal(err)
	}
	if written.UpdatedAt == 0 || !strings.Contains(ReadMemoryPrompt(dir), "分布式系统架构师") {
		t.Fatalf("memory not persisted or formatted")
	}

	// 验证 StreamChatTarget 自动把 MEMORY.md 注入到 system prompt
	var capturedSystem string
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []Message `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, m := range body.Messages {
			if m.Role == "system" {
				capturedSystem = m.Content
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "好的，结合你的架构背景回答。"}}},
		})
	}))
	defer mock.Close()

	svc := New(nil, mock.Client())
	svc.SetDataDir(dir)
	target := ResolvedTarget{
		ProviderID: "custom",
		Protocol:   "openai",
		BaseURL:    mock.URL,
		Model:      "test-model",
		APIKey:     "test-key",
		Ready:      true,
	}
	var reply strings.Builder
	err = svc.StreamChatTarget(context.Background(), target, ChatRequest{
		Lesson:   LessonContext{Kind: "course", Enid: "l1", LessonTitle: "第1讲"},
		Question: "请总结",
	}, func(delta string) error {
		reply.WriteString(delta)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(capturedSystem, "分布式系统架构师") {
		t.Fatalf("expected MEMORY.md injected into system prompt, got: %s", capturedSystem)
	}
}

func TestQuickPromptsDefaultsAndNormalize(t *testing.T) {
	defs := DefaultQuickPrompts()
	if len(defs) != 6 {
		t.Fatalf("expected 6 built-in quick prompts, got %d", len(defs))
	}
	norm := NormalizeQuickPrompts([]QuickPrompt{
		{Title: "我的指令", Slash: "测试", Body: "帮我拆解要点", Scope: "invalid"},
		{Title: "", Body: "应被忽略"},
	})
	if len(norm) != 1 || norm[0].Slash != "/测试" || norm[0].Scope != "all" {
		t.Fatalf("unexpected normalized quick prompts: %+v", norm)
	}
}

func TestFeynmanQuizAndGradeFallbackAndMockAI(t *testing.T) {
	svc := New(nil, nil)
	unready := ResolvedTarget{Ready: false}

	quiz, err := svc.GenerateFeynmanQuiz(context.Background(), unready, FeynmanQuizRequest{
		Title:       "第一性原理",
		ContextText: "第一性原理要求回归事物最基本的条件，将其拆分成各要素进行解构分析，从而找到实现目标的最优路径。",
	})
	if err != nil || !quiz.IsFallback || len(quiz.Questions) < 2 {
		t.Fatalf("unexpected fallback quiz: %+v err=%v", quiz, err)
	}

	grade, err := svc.GradeFeynmanAnswer(context.Background(), unready, FeynmanGradeRequest{
		Question:   quiz.Questions[0].Question,
		UserAnswer: "核心是把问题拆解到最基本的前提事实，再重新推导，而不是类比别人。",
		KeyPoints:  []string{"回归基本事实", "重新推导最优路径"},
	})
	if err != nil || !grade.IsFallback || grade.Score < 50 || grade.SuggestedCard.Front == "" {
		t.Fatalf("unexpected fallback grade: %+v err=%v", grade, err)
	}

	// Mock AI JSON 响应测试
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{
				"content": `{"score":91,"strengths":["抓住核心因果"],"blindSpots":["可补充边界条件"],"modelAnswer":"用基本事实重构问题。","suggestedCard":{"front":"什么是第一性原理？","back":"回归最基本事实重新推导。"}}`,
			}}},
		})
	}))
	defer mock.Close()

	svc2 := New(nil, mock.Client())
	ready := ResolvedTarget{ProviderID: "custom", Protocol: "openai", BaseURL: mock.URL, Model: "m1", APIKey: "k", Ready: true}
	aiGrade, err := svc2.GradeFeynmanAnswer(context.Background(), ready, FeynmanGradeRequest{
		Question:   "什么是第一性原理？",
		UserAnswer: "回到最基本事实重新推导",
	})
	if err != nil || aiGrade.IsFallback || aiGrade.Score != 91 || aiGrade.SuggestedCard.Back == "" {
		t.Fatalf("unexpected AI grade: %+v err=%v", aiGrade, err)
	}
}

package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBuildLessonSources_ParagraphsAndCap40(t *testing.T) {
	// 1) 空文稿返回非 nil 空切片
	emptyRefs, emptyBody := BuildLessonSourcesWithBody(LessonContext{Kind: "course"})
	if emptyRefs == nil || len(emptyRefs) != 0 || emptyBody != "" {
		t.Fatalf("expected empty non-nil sources, got refs=%v body=%q", emptyRefs, emptyBody)
	}

	// 2) 超过 40 段时截断到 40 段，并限制单段长度
	var paras []string
	for i := 1; i <= 55; i++ {
		paras = append(paras, fmt.Sprintf("第%d段：%s", i, strings.Repeat("深度学习知识网络", 80)))
	}
	lc := LessonContext{
		Kind:      "ebook",
		PlainText: strings.Join(paras, "\n\n"),
	}
	refs, body := BuildLessonSourcesWithBody(lc)
	if len(refs) != 40 {
		t.Fatalf("expected 40 capped sources, got %d", len(refs))
	}
	if refs[0].ID != "S1" || refs[0].BlockIndex != 0 {
		t.Fatalf("unexpected first ref: %+v", refs[0])
	}
	if refs[39].ID != "S40" || refs[39].BlockIndex != 39 {
		t.Fatalf("unexpected last ref: %+v", refs[39])
	}
	if len([]rune(refs[0].Quote)) > maxSourceQuoteRunes+5 {
		t.Fatalf("quote too long: %d runes", len([]rune(refs[0].Quote)))
	}
	if !strings.Contains(body, "[S1]") || !strings.Contains(body, "[S40]") || strings.Contains(body, "[S41]") {
		t.Fatalf("unexpected numbered body boundaries")
	}
	if !strings.Contains(body, "以上为前段节选") {
		t.Fatalf("expected truncation marker in body")
	}

	// 3) 结构化 Blocks 保留真实 BlockIndex，并跳过纯图片块
	blockLC := LessonContext{
		Kind: "course",
		Blocks: []LessonBlock{
			{BlockIndex: 0, Type: "heading", Text: "核心概念"},
			{BlockIndex: 1, Type: "image", Text: "配图说明"},
			{BlockIndex: 2, Type: "paragraph", Text: "沉没成本已经发生，不应决定未来投入。"},
			{BlockIndex: 3, Type: "paragraph", Text: "理性决策者始终着眼于边际收益与边际成本。"},
		},
	}
	bRefs, bBody := BuildLessonSourcesWithBody(blockLC)
	if len(bRefs) != 3 {
		t.Fatalf("expected 3 refs (skipping image block), got %d: %+v", len(bRefs), bRefs)
	}
	if bRefs[0].BlockIndex != 0 || bRefs[1].BlockIndex != 2 || bRefs[2].BlockIndex != 3 {
		t.Fatalf("unexpected block indices: %+v", bRefs)
	}
	if !strings.Contains(bRefs[1].Label, "核心概念") {
		t.Fatalf("expected heading context in label, got %q", bRefs[1].Label)
	}
	if !strings.Contains(bBody, "[S2] 沉没成本已经发生") {
		t.Fatalf("unexpected block body: %s", bBody)
	}

	// 4) 验证 JSON 字段名契约
	raw, err := json.Marshal(bRefs[1])
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "blockIndex", "quote", "label"} {
		if _, ok := m[key]; !ok {
			t.Fatalf("missing json key %q in %s", key, string(raw))
		}
	}
}

func TestBuildSystemPrompt_IncludesSourcesAndGentleGuidance(t *testing.T) {
	sys := buildSystemPrompt(LessonContext{
		Kind:         "course",
		ProductTitle: "经济学讲义",
		LessonTitle:  "沉没成本",
		PlainText:    "第一段正文。\n\n第二段正文。",
	}, "")
	if !strings.Contains(sys, "[S1] 第一段正文。") || !strings.Contains(sys, "[S2] 第二段正文。") {
		t.Fatalf("system prompt missing numbered paragraphs:\n%s", sys)
	}
	if !strings.Contains(sys, "无需强行标注") {
		t.Fatalf("system prompt missing gentle citation instruction:\n%s", sys)
	}
}

func TestStreamChat_PreservesThinkTagsAndReasoningContent(t *testing.T) {
	// 1) OpenAI SSE 原样流出 <think>...</think>；非伴读 StreamTarget 仍剥离 <think>
	srvThink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, tok := range []string{"<think>", "先梳理原文", "[S1]论点</think>", "最终结论如下 [S1]。"} {
			_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", tok)
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srvThink.Close()

	svc := New(nil, srvThink.Client())
	cfg := Config{BaseURL: srvThink.URL, Model: "deepseek-r1", APIKey: "k-test"}

	var chatOut strings.Builder
	err := svc.StreamChat(context.Background(), cfg, ChatRequest{
		Lesson:   LessonContext{Kind: "course", PlainText: "原文第一段"},
		Question: "总结观点",
	}, func(d string) error {
		chatOut.WriteString(d)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	if chatOut.String() != "<think>先梳理原文[S1]论点</think>最终结论如下 [S1]。" {
		t.Fatalf("expected <think> preserved in StreamChat, got %q", chatOut.String())
	}

	nonChat, err := svc.StreamTarget(context.Background(), cfg.toTarget(), "sys", []Message{{Role: "user", Content: "hi"}}, true, nil)
	if err != nil {
		t.Fatalf("StreamTarget: %v", err)
	}
	if strings.Contains(nonChat, "<think>") || nonChat != "最终结论如下 [S1]。" {
		t.Fatalf("expected StreamTarget (non-chat) to keep stripping <think>, got %q", nonChat)
	}

	// 2) OpenAI reasoning_content 自动包装为 <think>...</think>
	srvReason := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"推理第一步；\"}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"推理第二步\"}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"正式回答 [S1]\"}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srvReason.Close()

	var reasonOut strings.Builder
	err = svc.StreamChat(context.Background(), Config{BaseURL: srvReason.URL, Model: "deepseek-reasoner", APIKey: "k-test"}, ChatRequest{
		Question: "分析",
	}, func(d string) error {
		reasonOut.WriteString(d)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamChat reasoning_content: %v", err)
	}
	if reasonOut.String() != "<think>推理第一步；推理第二步</think>正式回答 [S1]" {
		t.Fatalf("unexpected reasoning_content output: %q", reasonOut.String())
	}

	// 3) Anthropic SSE thinking_delta + text_delta 同样保留 <think>...</think>
	srvAnth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"内部推演\"}}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"结论 [S1]\"}}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srvAnth.Close()

	var anthOut strings.Builder
	anthTarget := ResolvedTarget{
		ProviderID: "anthropic",
		Protocol:   "anthropic",
		BaseURL:    srvAnth.URL + "/v1",
		Model:      "claude-sonnet-4-5",
		APIKey:     "sk-ant-test",
		Ready:      true,
	}
	err = svc.StreamChatTarget(context.Background(), anthTarget, ChatRequest{
		Question: "请分析",
	}, func(d string) error {
		anthOut.WriteString(d)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamChatTarget anthropic: %v", err)
	}
	if anthOut.String() != "<think>内部推演</think>结论 [S1]" {
		t.Fatalf("unexpected anthropic think output: %q", anthOut.String())
	}
}

func TestDetectVideoEnv_Smoke(t *testing.T) {
	env := DetectVideoEnv(context.Background())
	if env.FFmpegReady != (env.FFmpegPath != "") {
		t.Fatalf("inconsistent ffmpeg status: %+v", env)
	}
	if env.ChromeReady != (env.ChromePath != "") {
		t.Fatalf("inconsistent chrome status: %+v", env)
	}
}

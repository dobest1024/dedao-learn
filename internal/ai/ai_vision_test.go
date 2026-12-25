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

func TestOpenAIWireMessages_MultimodalAndCompat(t *testing.T) {
	// 1) 无图片时保持纯字符串 content（100% 向后兼容）
	plain := buildOpenAIWireMessages("系统提示", []Message{
		{Role: "user", Content: "你好"},
	})
	rawPlain, err := json.Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	var plainDecoded []map[string]any
	if err := json.Unmarshal(rawPlain, &plainDecoded); err != nil {
		t.Fatal(err)
	}
	if len(plainDecoded) != 2 {
		t.Fatalf("expected 2 wire msgs, got %d", len(plainDecoded))
	}
	if s, ok := plainDecoded[1]["content"].(string); !ok || s != "你好" {
		t.Fatalf("expected plain string content, got %T (%v)", plainDecoded[1]["content"], plainDecoded[1]["content"])
	}

	// 2) 有图片时序列化为 text + image_url 数组
	var capturedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var buf [64 * 1024]byte
		n, _ := r.Body.Read(buf[:])
		capturedBody = append([]byte(nil), buf[:n]...)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"看到了配图\"}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	svc := New(nil, srv.Client())
	var out strings.Builder
	err = svc.StreamChat(context.Background(), Config{
		BaseURL: srv.URL,
		Model:   "gpt-4o-mini",
		APIKey:  "k-test",
	}, ChatRequest{
		Question: "解释这张图",
		Images: []ImageInput{
			{MediaType: "image/png", Base64: "iVBORw0KGgo=", Label: "图1"},
			{MediaType: "", Base64: "ignored"},
		},
	}, func(d string) error {
		out.WriteString(d)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamChat multimodal OpenAI: %v", err)
	}
	if out.String() != "看到了配图" {
		t.Fatalf("unexpected reply: %q", out.String())
	}

	var req map[string]any
	if err := json.Unmarshal(capturedBody, &req); err != nil {
		t.Fatalf("unmarshal captured OpenAI request: %v (%s)", err, string(capturedBody))
	}
	msgs, ok := req["messages"].([]any)
	if !ok || len(msgs) < 2 {
		t.Fatalf("unexpected messages: %#v", req["messages"])
	}
	last := msgs[len(msgs)-1].(map[string]any)
	parts, ok := last["content"].([]any)
	if !ok || len(parts) != 2 {
		t.Fatalf("expected 2 multimodal content parts, got %#v", last["content"])
	}
	p0 := parts[0].(map[string]any)
	if p0["type"] != "text" || p0["text"] != "解释这张图" {
		t.Fatalf("unexpected text part: %#v", p0)
	}
	p1 := parts[1].(map[string]any)
	imgURL := p1["image_url"].(map[string]any)["url"].(string)
	if p1["type"] != "image_url" || imgURL != "data:image/png;base64,iVBORw0KGgo=" {
		t.Fatalf("unexpected image_url part: %#v", p1)
	}
}

func TestAnthropicWireMessages_MultimodalAndCompat(t *testing.T) {
	// 1) 无图片时保持纯字符串 content
	plain := buildAnthropicWireMessages([]Message{
		{Role: "user", Content: "请总结"},
	})
	if s, ok := plain[0].Content.(string); !ok || s != "请总结" {
		t.Fatalf("expected plain string content, got %T (%v)", plain[0].Content, plain[0].Content)
	}

	// 2) 有图片时序列化为 image(base64 source) 在前、text 在后
	var capturedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var buf [64 * 1024]byte
		n, _ := r.Body.Read(buf[:])
		capturedBody = append([]byte(nil), buf[:n]...)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"图解清晰\"}}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()

	svc := New(nil, srv.Client())
	target := ResolvedTarget{
		ProviderID: "anthropic",
		Protocol:   "anthropic",
		BaseURL:    srv.URL + "/v1",
		Model:      "claude-sonnet-4-5",
		APIKey:     "sk-ant-test",
		Ready:      true,
	}
	err := svc.StreamChatTarget(context.Background(), target, ChatRequest{
		Question: "分析配图",
		Images: []ImageInput{
			{MediaType: "image/jpeg", Base64: "/9j/4AAQ", Label: "图1"},
		},
	}, nil)
	if err != nil {
		t.Fatalf("StreamChatTarget anthropic multimodal: %v", err)
	}

	var req map[string]any
	if err := json.Unmarshal(capturedBody, &req); err != nil {
		t.Fatalf("unmarshal anthropic request: %v", err)
	}
	msgs := req["messages"].([]any)
	userMsg := msgs[0].(map[string]any)
	parts, ok := userMsg["content"].([]any)
	if !ok || len(parts) != 2 {
		t.Fatalf("expected 2 content parts, got %#v", userMsg["content"])
	}
	imgPart := parts[0].(map[string]any)
	src := imgPart["source"].(map[string]any)
	if imgPart["type"] != "image" || src["type"] != "base64" || src["media_type"] != "image/jpeg" || src["data"] != "/9j/4AAQ" {
		t.Fatalf("unexpected anthropic image part: %#v", imgPart)
	}
	txtPart := parts[1].(map[string]any)
	if txtPart["type"] != "text" || txtPart["text"] != "分析配图" {
		t.Fatalf("unexpected anthropic text part: %#v", txtPart)
	}
}

func TestFlattenMessagesForCLI_IgnoresImages(t *testing.T) {
	got := flattenMessagesForCLI([]Message{
		{Role: "user", Content: "看看这张图", Images: []ImageInput{{MediaType: "image/png", Base64: "AAAA"}}},
	})
	if got != "看看这张图" || strings.Contains(got, "AAAA") {
		t.Fatalf("unexpected CLI flattened text: %q", got)
	}
}

func TestMergeNotes_FallbackAndValidation(t *testing.T) {
	svc := New(nil, nil)

	// 1) 参数校验：0 条或超过 20 条报错
	if _, err := svc.MergeNotes(context.Background(), ResolvedTarget{}, MergeNotesInput{}); err == nil {
		t.Fatal("expected error for 0 items")
	}
	tooMany := make([]MergeNoteItem, 21)
	for i := range tooMany {
		tooMany[i] = MergeNoteItem{Question: "q", Answer: "a"}
	}
	if _, err := svc.MergeNotes(context.Background(), ResolvedTarget{}, MergeNotesInput{Items: tooMany}); err == nil {
		t.Fatal("expected error for 21 items")
	}

	// 2) 未配置 AI 时降级为结构化 Markdown（含 核心结论 · 关键论据 · 行动启发 且剥离 <think>）
	res, err := svc.MergeNotes(context.Background(), ResolvedTarget{Ready: false}, MergeNotesInput{
		Title:       "沉没成本",
		SourceTitle: "经济学讲义",
		Items: []MergeNoteItem{
			{Question: "什么是沉没成本？", Answer: "<think>内部思考</think>已经发生且不可回收的成本。"},
			{Question: "决策时怎么看？", Answer: "只比较未来的边际收益与边际成本。<think>未闭合尾思考"},
		},
	})
	if err != nil {
		t.Fatalf("MergeNotes fallback err: %v", err)
	}
	if !res.IsFallback {
		t.Fatal("expected IsFallback=true when target not ready")
	}
	for _, want := range []string{"核心结论", "关键论据", "行动启发", "已经发生且不可回收的成本", "边际收益与边际成本"} {
		if !strings.Contains(res.Markdown, want) {
			t.Fatalf("fallback markdown missing %q:\n%s", want, res.Markdown)
		}
	}
	if strings.Contains(res.Markdown, "<think>") || strings.Contains(res.Markdown, "内部思考") || strings.Contains(res.Markdown, "未闭合尾思考") {
		t.Fatalf("fallback markdown leaked think tags:\n%s", res.Markdown)
	}

	// 3) LLM 调用失败时同样优雅降级 isFallback=true
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"boom"}`, http.StatusBadGateway)
	}))
	defer failSrv.Close()
	svcFail := New(nil, failSrv.Client())
	resFail, err := svcFail.MergeNotes(context.Background(), ResolvedTarget{
		ProviderID: "custom",
		Protocol:   "openai",
		BaseURL:    failSrv.URL,
		Model:      "test-model",
		APIKey:     "k",
		Ready:      true,
	}, MergeNotesInput{
		Title: "复利",
		Items: []MergeNoteItem{{Question: "核心？", Answer: "长期主义。"}},
	})
	if err != nil {
		t.Fatalf("expected graceful fallback on LLM failure, got err: %v", err)
	}
	if !resFail.IsFallback || !strings.Contains(resFail.Markdown, "核心结论") {
		t.Fatalf("unexpected fail fallback result: %+v", resFail)
	}
}

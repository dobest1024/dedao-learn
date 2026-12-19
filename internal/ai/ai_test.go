package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type memCache struct {
	mu sync.Mutex
	m  map[string]string
}

func (c *memCache) GetAICache(k string) (string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[k]
	return v, ok, nil
}

func (c *memCache) SetAICache(k, v string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]string{}
	}
	c.m[k] = v
	return nil
}

func TestStreamChatAndGuideCache(t *testing.T) {
	var hits int
	var gotSystem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key-placeholder" {
			t.Errorf("missing auth header")
		}
		var req struct {
			Model    string    `json:"model"`
			Stream   bool      `json:"stream"`
			Messages []Message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if len(req.Messages) > 0 {
			gotSystem = req.Messages[0].Content
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		for _, tok := range []string{"核心观点：", "沉没成本", "不应影响当下决策。"} {
			_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", tok)
			if fl != nil {
				fl.Flush()
			}
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	cache := &memCache{}
	svc := New(cache, srv.Client())

	// 未配置时应返回 ErrNotConfigured
	err := svc.StreamChat(context.Background(), Config{}, ChatRequest{Question: "你好"}, func(string) error { return nil })
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}

	cfg := Config{BaseURL: srv.URL, Model: "deepseek-chat", APIKey: "test-key-placeholder"}
	longBody := strings.Repeat("经济学思维", 3000) // 15000 runes > 12000
	var out strings.Builder
	err = svc.StreamChat(context.Background(), cfg, ChatRequest{
		Lesson: LessonContext{
			Kind:         "course",
			Enid:         "l1",
			ProductTitle: "经济学讲义",
			LessonTitle:  "沉没成本",
			Author:       "薛兆丰",
			PlainText:    longBody,
			Elites:       []string{"做决策只看边际"},
		},
		Selection: "已经发生的成本不可追回",
		Question:  "为什么沉没成本不是成本？",
	}, func(d string) error {
		out.WriteString(d)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	if out.String() != "核心观点：沉没成本不应影响当下决策。" {
		t.Fatalf("unexpected streamed answer: %q", out.String())
	}
	if !strings.Contains(gotSystem, "经济学讲义") || !strings.Contains(gotSystem, "已经发生的成本不可追回") || !strings.Contains(gotSystem, "以上为前段节选") {
		t.Fatalf("system prompt missing context or truncation marker")
	}

	// Guide 第一次请求远端并写入缓存；第二次直接命中缓存不请求远端
	hitsBefore := hits
	var g1, g2 strings.Builder
	err = svc.StreamGuide(context.Background(), cfg, GuideRequest{
		Lesson: LessonContext{Kind: "course", Enid: "l1", LessonTitle: "沉没成本", PlainText: "正文"},
	}, func(d string) error {
		g1.WriteString(d)
		return nil
	})
	if err != nil || hits != hitsBefore+1 {
		t.Fatalf("first StreamGuide err=%v hits=%d", err, hits)
	}
	// 第二次甚至在未配置 key 的情况下也能直接命中本地缓存
	err = svc.StreamGuide(context.Background(), Config{}, GuideRequest{
		Lesson: LessonContext{Kind: "course", Enid: "l1"},
	}, func(d string) error {
		g2.WriteString(d)
		return nil
	})
	if err != nil || hits != hitsBefore+1 || g2.String() != g1.String() {
		t.Fatalf("cached StreamGuide failed: err=%v hits=%d g2=%q", err, hits, g2.String())
	}
}

func TestSecretRedactionOnUpstreamError(t *testing.T) {
	secret := "sk-never-leak-this-value"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprintf(w, `{"error":{"message":"invalid key %s"}}`, secret)
	}))
	defer srv.Close()

	svc := New(nil, srv.Client())
	err := svc.StreamChat(context.Background(), Config{
		BaseURL: srv.URL + "/v1",
		Model:   "gpt-4o-mini",
		APIKey:  secret,
	}, ChatRequest{Question: "test"}, func(string) error { return nil })
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("secret leaked in error: %v", err)
	}
}

func TestPartialGuideNotCached(t *testing.T) {
	for _, cancelEarly := range []bool{false, true} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
			if cancelEarly {
				fmt.Fprint(w, "data: [DONE]\n\n")
			}
		}))
		cache := &memCache{}
		svc := New(cache, srv.Client())
		ctx, cancel := context.WithCancel(context.Background())
		err := svc.StreamGuide(ctx, Config{BaseURL: srv.URL, Model: "test", APIKey: "test"}, GuideRequest{Lesson: LessonContext{Kind: "course", Enid: "partial"}}, func(string) error {
			if cancelEarly {
				cancel()
			}
			return nil
		})
		cancel()
		srv.Close()
		if _, ok, _ := cache.GetAICache(GuideCacheKey("course", "partial")); err == nil || ok {
			t.Fatalf("cancel=%v err=%v cached=%v", cancelEarly, err, ok)
		}
	}
}

// Package ai 实现细品得到的 OpenAI 兼容流式伴读与导读生成。
package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNotConfigured 表示尚未完成 AI 接口配置。
var ErrNotConfigured = errors.New("尚未配置 AI 伴读接口：请前往「设置」填写 Base URL、模型名称与 API Key")

const maxContextRunes = 12000

// Config AI 接口配置（注意：APIKey 严禁写入日志或错误信息）。
type Config struct {
	BaseURL string
	Model   string
	APIKey  string
}

// Configured 判断当前配置是否可发起请求。
// 本地端点（localhost / 127.0.0.1，如 Ollama）允许无 APIKey；远端端点必须提供 APIKey。
func (c Config) Configured() bool {
	if strings.TrimSpace(c.Model) == "" {
		return false
	}
	if strings.TrimSpace(c.APIKey) != "" {
		return true
	}
	return isLocalBaseURL(c.BaseURL)
}

func isLocalBaseURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := u.Hostname()
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// Endpoint 规范化为 OpenAI 兼容的 /chat/completions 地址。
func (c Config) Endpoint() string {
	b := strings.TrimSpace(c.BaseURL)
	if b == "" {
		b = "https://api.openai.com/v1"
	}
	b = strings.TrimRight(b, "/")
	if strings.HasSuffix(b, "/chat/completions") {
		return b
	}
	if u, err := url.Parse(b); err == nil && (u.Path == "" || u.Path == "/") {
		return b + "/v1/chat/completions"
	}
	return b + "/chat/completions"
}

// Message 对话消息。
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// LessonContext 注入系统提示的本讲上下文。
type LessonContext struct {
	Kind         string
	Enid         string
	ProductTitle string
	LessonTitle  string
	Author       string
	PlainText    string
	Elites       []string
}

// ChatRequest 伴读问答请求。
type ChatRequest struct {
	Lesson    LessonContext
	Question  string
	Selection string
	History   []Message
}

// GuideRequest 本讲导读请求。
type GuideRequest struct {
	Lesson  LessonContext
	Refresh bool
}

// Cache 导读结果缓存接口（由 internal/db.DB 实现）。
type Cache interface {
	GetAICache(key string) (string, bool, error)
	SetAICache(key, content string) error
}

// Service AI 伴读服务。
type Service struct {
	httpClient *http.Client
	cache      Cache
}

// New 创建 AI 服务。
func New(cache Cache, httpClient *http.Client) *Service {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 3 * time.Minute}
	}
	return &Service{httpClient: httpClient, cache: cache}
}

// TruncateRunes 按字符（rune）安全截断长文稿。
func TruncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "\n…（文稿较长，以上为前段节选）"
}

func buildSystemPrompt(lc LessonContext, selection string) string {
	var b strings.Builder
	b.WriteString("你是「细品得到」的深度学习伴读助手。请结合当前课程单讲的原文回答用户问题：观点清晰、忠于原文脉络并适当延展启发，使用简洁优美的中文 Markdown 排版，不编造原文没有说的事实。\n\n")
	if lc.ProductTitle != "" || lc.LessonTitle != "" {
		b.WriteString("【当前课程信息】\n")
		if lc.ProductTitle != "" {
			b.WriteString("- 课程：《" + lc.ProductTitle + "》\n")
		}
		if lc.Author != "" {
			b.WriteString("- 主讲/作者：" + lc.Author + "\n")
		}
		if lc.LessonTitle != "" {
			b.WriteString("- 单讲：《" + lc.LessonTitle + "》\n")
		}
		b.WriteString("\n")
	}
	if len(lc.Elites) > 0 {
		b.WriteString("【官方划重点】\n")
		for _, e := range lc.Elites {
			if t := strings.TrimSpace(e); t != "" {
				b.WriteString("- " + t + "\n")
			}
		}
		b.WriteString("\n")
	}
	if body := TruncateRunes(lc.PlainText, maxContextRunes); body != "" {
		b.WriteString("【本讲文稿正文】\n")
		b.WriteString(body)
		b.WriteString("\n\n")
	}
	if sel := strings.TrimSpace(selection); sel != "" {
		b.WriteString("【用户当前划选关注的原文片段】\n> ")
		b.WriteString(strings.ReplaceAll(TruncateRunes(sel, 2000), "\n", "\n> "))
		b.WriteString("\n")
	}
	return b.String()
}

// StreamChat 执行流式伴读问答。
func (s *Service) StreamChat(ctx context.Context, cfg Config, req ChatRequest, onDelta func(string) error) error {
	if !cfg.Configured() {
		return ErrNotConfigured
	}
	q := strings.TrimSpace(req.Question)
	if q == "" {
		return errors.New("提问内容不能为空")
	}
	msgs := []Message{{Role: "system", Content: buildSystemPrompt(req.Lesson, req.Selection)}}
	for _, m := range req.History {
		role := strings.TrimSpace(m.Role)
		if (role == "user" || role == "assistant") && strings.TrimSpace(m.Content) != "" {
			msgs = append(msgs, Message{Role: role, Content: m.Content})
		}
	}
	msgs = append(msgs, Message{Role: "user", Content: q})
	_, err := s.streamMessages(ctx, cfg, msgs, onDelta)
	return err
}

// GuideCacheKey 生成导读缓存键。
func GuideCacheKey(kind, enid string) string {
	if kind == "" {
		kind = "course"
	}
	return "guide:" + kind + ":" + enid
}

// StreamGuide 生成或读取缓存的本讲 AI 导读。
func (s *Service) StreamGuide(ctx context.Context, cfg Config, req GuideRequest, onDelta func(string) error) error {
	key := GuideCacheKey(req.Lesson.Kind, req.Lesson.Enid)
	if !req.Refresh && s.cache != nil && req.Lesson.Enid != "" {
		if cached, ok, err := s.cache.GetAICache(key); err == nil && ok && strings.TrimSpace(cached) != "" {
			return onDelta(cached)
		}
	}
	if !cfg.Configured() {
		return ErrNotConfigured
	}
	prompt := "请为本讲生成一份结构紧凑、便于内化的「细品导读」，包含：\n1. **核心命题**（一两句话点透本讲主旨）\n2. **关键论点与逻辑脉络**（3～5 条要点提炼）\n3. **思考与实践**（2 条可迁移到日常认知或行动的追问）"
	msgs := []Message{
		{Role: "system", Content: buildSystemPrompt(req.Lesson, "")},
		{Role: "user", Content: prompt},
	}
	full, err := s.streamMessages(ctx, cfg, msgs, onDelta)
	if err != nil {
		return err
	}
	if s.cache != nil && req.Lesson.Enid != "" && strings.TrimSpace(full) != "" {
		_ = s.cache.SetAICache(key, full)
	}
	return nil
}

func (s *Service) streamMessages(ctx context.Context, cfg Config, msgs []Message, onDelta func(string) error) (string, error) {
	payload := map[string]any{
		"model":    strings.TrimSpace(cfg.Model),
		"messages": msgs,
		"stream":   true,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.Endpoint(), bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("无效的 AI Base URL")
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if k := strings.TrimSpace(cfg.APIKey); k != "" {
		httpReq.Header.Set("Authorization", "Bearer "+k)
	}

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("连接 AI 服务失败：%v", redactSecret(err.Error(), cfg.APIKey))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := extractUpstreamError(raw)
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return "", fmt.Errorf("AI 服务响应错误：%s", redactSecret(msg, cfg.APIKey))
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") && !strings.Contains(ct, "event-stream") {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if err != nil {
			return "", err
		}
		var nonStream struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(raw, &nonStream); err != nil {
			return "", fmt.Errorf("解析 AI 响应失败")
		}
		if len(nonStream.Choices) == 0 {
			return "", nil
		}
		txt := nonStream.Choices[0].Message.Content
		if txt != "" {
			if err := onDelta(txt); err != nil {
				return txt, err
			}
		}
		return txt, nil
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 2<<20)
	var full strings.Builder
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return full.String(), fmt.Errorf("AI 服务错误：%s", redactSecret(chunk.Error.Message, cfg.APIKey))
		}
		for _, ch := range chunk.Choices {
			delta := ch.Delta.Content
			if delta == "" {
				delta = ch.Message.Content
			}
			if delta != "" {
				full.WriteString(delta)
				if err := onDelta(delta); err != nil {
					return full.String(), err
				}
			}
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, context.Canceled) {
		return full.String(), fmt.Errorf("读取 AI 流中断：%v", redactSecret(err.Error(), cfg.APIKey))
	}
	return full.String(), nil
}

func extractUpstreamError(raw []byte) string {
	var e struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(raw, &e) == nil && e.Error != nil {
		switch v := e.Error.(type) {
		case string:
			return v
		case map[string]any:
			if m, ok := v["message"].(string); ok && m != "" {
				return m
			}
		}
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func redactSecret(s, secret string) string {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return s
	}
	return strings.ReplaceAll(s, secret, "[REDACTED]")
}

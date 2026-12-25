// Package ai 实现细品得到的本机 CLI AI Agent、多协议云端/本机模型路由、流式伴读与知识卡片提炼引擎。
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

	"dedao-learn/internal/cache"
)

// ErrNotConfigured 表示尚未完成 AI 接口配置。
var ErrNotConfigured = errors.New("尚未配置 AI 伴读接口：请前往「设置 › AI 模型与路由」启用本机 AI Agent、Ollama 或填写 API Key")

const (
	maxContextRunes      = 12000
	maxChatSources       = 40
	maxSourcePromptRunes = 450
	maxSourceQuoteRunes  = 120
)

// Config 旧版单端点 AI 接口配置（保持向后兼容；注意：APIKey 严禁写入日志或错误信息）。
type Config struct {
	BaseURL  string
	Model    string
	APIKey   string
	Protocol string // 可选："openai"（默认）| "anthropic"
}

// Configured 判断当前配置是否可发起请求。
// 本地端点（localhost / 127.0.0.1，如 Ollama / LM Studio）允许无 APIKey；远端端点必须提供 APIKey。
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
	if strings.EqualFold(h, "localhost") {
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

// toTarget 将旧版 Config 包装为统一 ResolvedTarget。
func (c Config) toTarget() ResolvedTarget {
	proto := strings.TrimSpace(c.Protocol)
	if proto == "" {
		proto = "openai"
	}
	local := isLocalBaseURL(c.BaseURL)
	return ResolvedTarget{
		ProviderID: "custom",
		Protocol:   proto,
		BaseURL:    c.BaseURL,
		Model:      c.Model,
		APIKey:     c.APIKey,
		IsLocal:    local,
		FreeNoKey:  local,
		Ready:      c.Configured(),
	}
}

// ImageInput 伴读多模态图片输入（仅存在于单次内存请求，不持久化）。
type ImageInput struct {
	MediaType string `json:"mediaType"`
	Base64    string `json:"base64"`
	Label     string `json:"label,omitempty"`
}

// Message 对话消息。
type Message struct {
	Role    string       `json:"role"`
	Content string       `json:"content"`
	Images  []ImageInput `json:"images,omitempty"`
}

// ChatSourceRef 伴读回答中可点击溯源的原文段落引用（对应 [S1], [S2], ...）。
type ChatSourceRef struct {
	ID         string `json:"id"`
	BlockIndex int    `json:"blockIndex"`
	Quote      string `json:"quote"`
	Label      string `json:"label"`
}

// LessonBlock 可选的结构化正文块（携带原始 blockIndex，便于伴读精准溯源）。
type LessonBlock struct {
	BlockIndex int
	Type       string
	Text       string
}

// VideoEnvStatus 描述本机 AI 视频生成所需的外部工具可用性（复用内部检测函数）。
type VideoEnvStatus struct {
	FFmpegPath  string `json:"ffmpegPath,omitempty"`
	FFmpegReady bool   `json:"ffmpegReady"`
	ChromePath  string `json:"chromePath,omitempty"`
	ChromeReady bool   `json:"chromeReady"`
	TTSVoice    string `json:"ttsVoice,omitempty"`
	TTSReady    bool   `json:"ttsReady"`
}

// DetectVideoEnv 探测本机 ffmpeg / Chrome / 系统 TTS 可用性。
func DetectVideoEnv(ctx context.Context) VideoEnvStatus {
	ff := cache.FindFFmpeg()
	ch := findChromeBinary()
	voice, ttsOK := resolveLocalTTSVoice(ctx, "system")
	return VideoEnvStatus{
		FFmpegPath:  ff,
		FFmpegReady: ff != "",
		ChromePath:  ch,
		ChromeReady: ch != "",
		TTSVoice:    voice,
		TTSReady:    ttsOK,
	}
}

// LessonContext 注入系统提示的课程单讲、听书或电子书章节上下文。
type LessonContext struct {
	Kind         string
	Enid         string
	ProductTitle string
	LessonTitle  string
	Author       string
	PlainText    string
	Elites       []string
	Blocks       []LessonBlock
}

// ChatRequest 伴读问答请求。
type ChatRequest struct {
	Lesson    LessonContext
	Question  string
	Selection string
	History   []Message
	Images    []ImageInput
}

// GuideRequest 导读请求。
type GuideRequest struct {
	Lesson  LessonContext
	Refresh bool
}

// TestResult POST /api/ai/test 连通性测试结果。
type TestResult struct {
	OK        bool   `json:"ok"`
	Reply     string `json:"reply"`
	LatencyMs int    `json:"latencyMs"`
	Model     string `json:"model,omitempty"`
}

// Cache 导读结果缓存接口（由 internal/db.DB 实现）。
type Cache interface {
	GetAICache(key string) (string, bool, error)
	SetAICache(key, content string) error
}

// Service AI 统一路由与伴读引擎。
type Service struct {
	httpClient *http.Client
	cache      Cache
	agents     *AgentManager
	dataDir    string
}

// New 创建 AI 服务。
func New(cache Cache, httpClient *http.Client) *Service {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 3 * time.Minute}
	}
	return &Service{
		httpClient: httpClient,
		cache:      cache,
		agents:     NewAgentManager(3),
	}
}

// SetDataDir 设置数据目录，用于自动读取并注入 MEMORY.md 阅读记忆。
func (s *Service) SetDataDir(dir string) { s.dataDir = strings.TrimSpace(dir) }

// DataDir 返回数据目录路径。
func (s *Service) DataDir() string { return s.dataDir }

// Agents 返回本机 CLI Agent 管理器。
func (s *Service) Agents() *AgentManager { return s.agents }

// HTTPClient 返回底层 HTTP 客户端。
func (s *Service) HTTPClient() *http.Client { return s.httpClient }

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

func truncateInlineRunes(s string, maxRunes int) (string, bool) {
	if maxRunes <= 0 {
		return "", false
	}
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r), false
	}
	return string(r[:maxRunes]) + "…", true
}

func collapseInlineSpaces(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

// BuildLessonSources 构建伴读原文段落溯源索引（[S1], [S2], ...，最多 40 段）。
func BuildLessonSources(lc LessonContext) []ChatSourceRef {
	sources, _ := BuildLessonSourcesWithBody(lc)
	return sources
}

// BuildLessonSourcesWithBody 构建伴读原文段落溯源索引，并返回带 [S1]/[S2] 编号的 Prompt 正文。
func BuildLessonSourcesWithBody(lc LessonContext) ([]ChatSourceRef, string) {
	type candidate struct {
		blockIndex int
		text       string
		heading    string
		isHeading  bool
	}
	var cands []candidate
	if len(lc.Blocks) > 0 {
		curHeading := ""
		for _, blk := range lc.Blocks {
			txt := strings.TrimSpace(blk.Text)
			if txt == "" {
				continue
			}
			btype := strings.ToLower(strings.TrimSpace(blk.Type))
			if btype == "image" || btype == "hr" || btype == "divider" || btype == "audio" || btype == "video" {
				continue
			}
			isHead := btype == "heading" || btype == "title" || btype == "h1" || btype == "h2" || btype == "h3"
			if isHead {
				h, _ := truncateInlineRunes(collapseInlineSpaces(txt), 18)
				curHeading = h
			}
			cands = append(cands, candidate{
				blockIndex: blk.BlockIndex,
				text:       txt,
				heading:    curHeading,
				isHeading:  isHead,
			})
		}
	}
	if len(cands) == 0 && strings.TrimSpace(lc.PlainText) != "" {
		norm := strings.ReplaceAll(lc.PlainText, "\r\n", "\n")
		norm = strings.ReplaceAll(norm, "\r", "\n")
		parts := strings.Split(norm, "\n\n")
		var paras []string
		for _, p := range parts {
			if t := strings.TrimSpace(p); t != "" {
				paras = append(paras, t)
			}
		}
		if len(paras) <= 1 && strings.Contains(norm, "\n") {
			paras = paras[:0]
			for _, line := range strings.Split(norm, "\n") {
				if t := strings.TrimSpace(line); t != "" {
					paras = append(paras, t)
				}
			}
		}
		for i, p := range paras {
			cands = append(cands, candidate{
				blockIndex: i,
				text:       p,
			})
		}
	}
	if len(cands) == 0 {
		return []ChatSourceRef{}, ""
	}

	targetCount := min(len(cands), maxChatSources)
	perParaLimit := maxSourcePromptRunes
	if targetCount > 0 {
		if fair := maxContextRunes / targetCount; fair < perParaLimit && fair >= 120 {
			perParaLimit = fair
		}
	}

	sources := make([]ChatSourceRef, 0, targetCount)
	var bodyParts []string
	usedRunes := 0
	truncated := len(cands) > maxChatSources

	for _, c := range cands {
		if len(sources) >= maxChatSources {
			truncated = true
			break
		}
		remaining := maxContextRunes - usedRunes
		if remaining < 40 {
			truncated = true
			break
		}
		limit := perParaLimit
		if remaining < limit {
			limit = remaining
		}
		promptText, wasCut := truncateInlineRunes(c.text, limit)
		if wasCut {
			truncated = true
		}
		idx := len(sources) + 1
		id := fmt.Sprintf("S%d", idx)
		quote, _ := truncateInlineRunes(collapseInlineSpaces(c.text), maxSourceQuoteRunes)
		label := fmt.Sprintf("第 %d 段", idx)
		if c.isHeading {
			label = fmt.Sprintf("小节 · 第 %d 段", idx)
		} else if c.heading != "" {
			label = fmt.Sprintf("%s · 第 %d 段", c.heading, idx)
		}
		sources = append(sources, ChatSourceRef{
			ID:         id,
			BlockIndex: c.blockIndex,
			Quote:      quote,
			Label:      label,
		})
		bodyParts = append(bodyParts, fmt.Sprintf("[%s] %s", id, promptText))
		usedRunes += len([]rune(promptText))
	}

	body := strings.Join(bodyParts, "\n\n")
	if truncated && body != "" {
		body += "\n…（文稿较长，以上为前段节选）"
	}
	return sources, body
}

func buildSystemPrompt(lc LessonContext, selection string) string {
	isEbook := lc.Kind == "ebook"
	sources, body := BuildLessonSourcesWithBody(lc)
	var b strings.Builder
	if isEbook {
		b.WriteString("你是「细品得到」的深度学习伴读助手。请结合当前电子书章节的原文回答用户问题：观点清晰、忠于原书脉络并适当延展启发，使用简洁优美的中文 Markdown 排版，不编造原书没有说的事实。\n")
	} else {
		b.WriteString("你是「细品得到」的深度学习伴读助手。请结合当前课程单讲的原文回答用户问题：观点清晰、忠于原文脉络并适当延展启发，使用简洁优美的中文 Markdown 排版，不编造原文没有说的事实。\n")
	}
	if len(sources) > 0 {
		b.WriteString("当你的回答直接引用或概括下方带编号的原文段落（如 [S1]、[S2]）中的观点时，可在对应句末自然标注段落编号（例如 `[S1]` 或 `[S1][S2]`）以便读者点击溯源；若为常规问答、延展讨论或未直接引用具体段落，则无需强行标注。\n")
	}
	b.WriteString("\n")
	if lc.ProductTitle != "" || lc.LessonTitle != "" || lc.Author != "" {
		if isEbook {
			b.WriteString("【当前阅读书籍信息】\n")
			if lc.ProductTitle != "" {
				b.WriteString("- 书籍：《" + lc.ProductTitle + "》\n")
			}
			if lc.Author != "" {
				b.WriteString("- 作者：" + lc.Author + "\n")
			}
			if lc.LessonTitle != "" {
				b.WriteString("- 当前章节：《" + lc.LessonTitle + "》\n")
			}
		} else {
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
	if body != "" {
		if isEbook {
			b.WriteString("【本章正文】\n")
		} else {
			b.WriteString("【本讲文稿正文】\n")
		}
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

// StreamChat 兼容旧版 Config 的流式伴读问答。
func (s *Service) StreamChat(ctx context.Context, cfg Config, req ChatRequest, onDelta func(string) error) error {
	return s.StreamChatTarget(ctx, cfg.toTarget(), req, onDelta)
}

// StreamChatTarget 按解析后的统一目标（CLI Agent / Anthropic / OpenAI 兼容）执行流式伴读问答。
// 伴读流式问答保持模型原样输出 <think>...</think>（前端负责实时折叠与复制剥离）。
func (s *Service) StreamChatTarget(ctx context.Context, target ResolvedTarget, req ChatRequest, onDelta func(string) error) error {
	if err := s.validateTargetReady(ctx, target); err != nil {
		return err
	}
	q := strings.TrimSpace(req.Question)
	if q == "" {
		return errors.New("提问内容不能为空")
	}
	sys := InjectMemoryPrompt(buildSystemPrompt(req.Lesson, req.Selection), s.dataDir)
	var msgs []Message
	for _, m := range req.History {
		role := strings.TrimSpace(m.Role)
		if (role == "user" || role == "assistant") && strings.TrimSpace(m.Content) != "" {
			msgs = append(msgs, Message{Role: role, Content: m.Content})
		}
	}
	msgs = append(msgs, Message{Role: "user", Content: q, Images: req.Images})
	_, err := s.streamTarget(ctx, target, sys, msgs, false, true, onDelta)
	return err
}

// GuideCacheKey 生成导读缓存键。
func GuideCacheKey(kind, enid string) string {
	if kind == "" {
		kind = "course"
	}
	return "guide:" + kind + ":" + enid
}

// StreamGuide 兼容旧版 Config 的本讲 AI 导读。
func (s *Service) StreamGuide(ctx context.Context, cfg Config, req GuideRequest, onDelta func(string) error) error {
	return s.StreamGuideTarget(ctx, cfg.toTarget(), req, onDelta)
}

// StreamGuideTarget 按解析后的统一目标生成或读取缓存的 AI 导读。
func (s *Service) StreamGuideTarget(ctx context.Context, target ResolvedTarget, req GuideRequest, onDelta func(string) error) error {
	key := GuideCacheKey(req.Lesson.Kind, req.Lesson.Enid)
	if !req.Refresh && s.cache != nil && req.Lesson.Enid != "" {
		if cached, ok, err := s.cache.GetAICache(key); err == nil && ok && strings.TrimSpace(cached) != "" {
			return onDelta(cached)
		}
	}
	if err := s.validateTargetReady(ctx, target); err != nil {
		return err
	}
	scopeWord := "本讲"
	if req.Lesson.Kind == "ebook" {
		scopeWord = "本章"
	}
	prompt := fmt.Sprintf("请为%s生成一份结构紧凑、便于内化的「细品导读」，包含：\n1. **核心命题**（一两句话点透%s主旨）\n2. **关键论点与逻辑脉络**（3～5 条要点提炼）\n3. **思考与实践**（2 条可迁移到日常认知或行动的追问）", scopeWord, scopeWord)
	sys := InjectMemoryPrompt(buildSystemPrompt(req.Lesson, ""), s.dataDir)
	msgs := []Message{{Role: "user", Content: prompt}}
	full, err := s.StreamTarget(ctx, target, sys, msgs, false, onDelta)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.cache != nil && req.Lesson.Enid != "" && strings.TrimSpace(full) != "" {
		_ = s.cache.SetAICache(key, full)
	}
	return nil
}

// TestTarget 对指定本机 CLI Agent 或 HTTP 模型服务发起一次轻量连通性测试。
func (s *Service) TestTarget(parent context.Context, target ResolvedTarget) TestResult {
	start := time.Now()
	if err := s.validateTargetReady(parent, target); err != nil {
		return TestResult{
			OK:        false,
			Reply:     redactSecret(err.Error(), target.APIKey),
			LatencyMs: int(time.Since(start).Milliseconds()),
		}
	}
	timeout := 30 * time.Second
	if target.Protocol == "cli" {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	reply, err := s.StreamTarget(
		ctx,
		target,
		"You are a helpful assistant. Reply briefly in Simplified Chinese.",
		[]Message{{Role: "user", Content: "请直接回复「连接成功」四个字，不要加任何标点或额外说明。"}},
		false,
		nil,
	)
	latency := int(time.Since(start).Milliseconds())
	if err != nil {
		return TestResult{
			OK:        false,
			Reply:     redactSecret(err.Error(), target.APIKey),
			LatencyMs: latency,
		}
	}
	reply = strings.TrimSpace(reply)
	if reply == "" {
		reply = "连接成功"
	}
	return TestResult{
		OK:        true,
		Reply:     TruncateRunes(reply, 120),
		LatencyMs: latency,
		Model:     target.Label(),
	}
}

func (s *Service) validateTargetReady(ctx context.Context, target ResolvedTarget) error {
	if target.Protocol == "cli" {
		info, ok := s.agents.GetAgentInfo(ctx, target.AgentKind)
		if !ok || info.Binary == "" {
			return fmt.Errorf("本机未检测到 %s，请先安装或在设置中点击「重新扫描」", target.AgentKind.DisplayName())
		}
		if info.LoginStatus == "needsLogin" {
			return fmt.Errorf("%s 需要先登录：请在终端运行 %s 完成登录后点击「重新扫描」", target.AgentKind.DisplayName(), target.AgentKind.BinaryName())
		}
		return nil
	}
	if !target.Ready {
		if strings.TrimSpace(target.BaseURL) != "" && strings.TrimSpace(target.Model) != "" && !target.FreeNoKey && strings.TrimSpace(target.APIKey) == "" {
			return ErrNotConfigured
		}
		if target.IsLocal {
			return fmt.Errorf("%s 本地服务未在线或尚未拉取模型，请确认服务已启动（%s）并选择模型", nzStr(target.ProviderName, target.ProviderID), target.BaseURL)
		}
		return ErrNotConfigured
	}
	return nil
}

// StreamTarget 统一分发到本机 CLI Agent、Anthropic Messages API 或 OpenAI 兼容流式接口。
func (s *Service) StreamTarget(
	ctx context.Context,
	target ResolvedTarget,
	systemPrompt string,
	messages []Message,
	jsonReminder bool,
	onDelta func(string) error,
) (string, error) {
	return s.streamTarget(ctx, target, systemPrompt, messages, jsonReminder, false, onDelta)
}

func (s *Service) streamTarget(
	ctx context.Context,
	target ResolvedTarget,
	systemPrompt string,
	messages []Message,
	jsonReminder bool,
	preserveThink bool,
	onDelta func(string) error,
) (string, error) {
	if target.Protocol == "cli" {
		userPrompt := flattenMessagesForCLI(messages)
		return s.agents.RunStream(ctx, target.AgentKind, systemPrompt, userPrompt, target.Model, jsonReminder, onDelta)
	}
	if target.Protocol == "anthropic" {
		return s.streamAnthropicMessages(ctx, target, systemPrompt, messages, preserveThink, onDelta)
	}
	return s.streamOpenAIMessages(ctx, target, systemPrompt, messages, preserveThink, onDelta)
}

func flattenMessagesForCLI(messages []Message) string {
	if len(messages) == 0 {
		return ""
	}
	if len(messages) == 1 {
		return messages[0].Content
	}
	var b strings.Builder
	b.WriteString("【此前对话上下文】\n")
	for i := 0; i < len(messages)-1; i++ {
		m := messages[i]
		label := "用户"
		if m.Role == "assistant" {
			label = "助手"
		}
		b.WriteString(label + "：" + strings.TrimSpace(m.Content) + "\n\n")
	}
	b.WriteString("【用户当前提问】\n")
	b.WriteString(messages[len(messages)-1].Content)
	return b.String()
}

type wireMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

func buildOpenAIWireMessages(systemPrompt string, messages []Message) []wireMessage {
	wireMsgs := make([]wireMessage, 0, len(messages)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		wireMsgs = append(wireMsgs, wireMessage{Role: "system", Content: systemPrompt})
	}
	for _, m := range messages {
		validImgs := filterValidImages(m.Images)
		if len(validImgs) == 0 {
			wireMsgs = append(wireMsgs, wireMessage{Role: m.Role, Content: m.Content})
			continue
		}
		parts := make([]map[string]any, 0, len(validImgs)+1)
		parts = append(parts, map[string]any{
			"type": "text",
			"text": m.Content,
		})
		for _, img := range validImgs {
			parts = append(parts, map[string]any{
				"type": "image_url",
				"image_url": map[string]string{
					"url": "data:" + img.MediaType + ";base64," + img.Base64,
				},
			})
		}
		wireMsgs = append(wireMsgs, wireMessage{Role: m.Role, Content: parts})
	}
	return wireMsgs
}

func buildAnthropicWireMessages(messages []Message) []wireMessage {
	var merged []Message
	for _, m := range messages {
		role := strings.TrimSpace(m.Role)
		if role != "user" && role != "assistant" {
			continue
		}
		validImgs := filterValidImages(m.Images)
		if strings.TrimSpace(m.Content) == "" && len(validImgs) == 0 {
			continue
		}
		if n := len(merged); n > 0 && merged[n-1].Role == role {
			if strings.TrimSpace(m.Content) != "" {
				if strings.TrimSpace(merged[n-1].Content) != "" {
					merged[n-1].Content += "\n\n" + m.Content
				} else {
					merged[n-1].Content = m.Content
				}
			}
			if len(validImgs) > 0 {
				merged[n-1].Images = append(merged[n-1].Images, validImgs...)
			}
			continue
		}
		merged = append(merged, Message{Role: role, Content: m.Content, Images: validImgs})
	}
	if len(merged) == 0 || merged[0].Role != "user" {
		merged = append([]Message{{Role: "user", Content: "请开始"}}, merged...)
	}
	wireMsgs := make([]wireMessage, 0, len(merged))
	for _, m := range merged {
		if len(m.Images) == 0 {
			wireMsgs = append(wireMsgs, wireMessage{Role: m.Role, Content: m.Content})
			continue
		}
		parts := make([]map[string]any, 0, len(m.Images)+1)
		for _, img := range m.Images {
			parts = append(parts, map[string]any{
				"type": "image",
				"source": map[string]string{
					"type":       "base64",
					"media_type": img.MediaType,
					"data":       img.Base64,
				},
			})
		}
		parts = append(parts, map[string]any{
			"type": "text",
			"text": m.Content,
		})
		wireMsgs = append(wireMsgs, wireMessage{Role: m.Role, Content: parts})
	}
	return wireMsgs
}

func filterValidImages(imgs []ImageInput) []ImageInput {
	if len(imgs) == 0 {
		return nil
	}
	var out []ImageInput
	for _, img := range imgs {
		mt := strings.TrimSpace(img.MediaType)
		b64 := strings.TrimSpace(img.Base64)
		if mt == "" || b64 == "" {
			continue
		}
		out = append(out, ImageInput{
			MediaType: mt,
			Base64:    b64,
			Label:     img.Label,
		})
	}
	return out
}

// streamOpenAIMessages 调用 OpenAI 兼容 /chat/completions 流式或非流式接口。
func (s *Service) streamOpenAIMessages(
	ctx context.Context,
	target ResolvedTarget,
	systemPrompt string,
	messages []Message,
	preserveThink bool,
	onDelta func(string) error,
) (string, error) {
	wireMsgs := buildOpenAIWireMessages(systemPrompt, messages)

	cfg := Config{
		BaseURL: target.BaseURL,
		Model:   NormalizeModelID(target.ProviderID, target.BaseURL, target.Model),
		APIKey:  target.APIKey,
	}
	payload := map[string]any{
		"model":    strings.TrimSpace(cfg.Model),
		"messages": wireMsgs,
		"stream":   true,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.Endpoint(), bytes.NewReader(bodyBytes))
	if err != nil {
		return "", errors.New("无效的 AI Base URL")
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

	var think ThinkFilter
	var full strings.Builder
	emitRaw := func(piece string) error {
		if piece == "" {
			return nil
		}
		full.WriteString(piece)
		if onDelta != nil {
			return onDelta(piece)
		}
		return nil
	}
	emit := func(piece string) error {
		if preserveThink {
			return emitRaw(piece)
		}
		cleaned := think.Feed(piece)
		return emitRaw(cleaned)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") && !strings.Contains(ct, "event-stream") {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return "", err
		}
		var nonStream struct {
			Choices []struct {
				Message struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(raw, &nonStream); err != nil {
			return "", errors.New("解析 AI 响应失败")
		}
		if len(nonStream.Choices) == 0 {
			return "", nil
		}
		if preserveThink && nonStream.Choices[0].Message.ReasoningContent != "" {
			if err := emitRaw("<think>" + nonStream.Choices[0].Message.ReasoningContent + "</think>"); err != nil {
				return full.String(), err
			}
		}
		txt := nonStream.Choices[0].Message.Content
		if txt != "" {
			if err := emit(txt); err != nil {
				return full.String(), err
			}
		}
		if !preserveThink {
			if tail := think.Flush(); tail != "" {
				if err := emitRaw(tail); err != nil {
					return full.String(), err
				}
			}
		}
		return full.String(), nil
	}

	complete := false
	inReasoning := false
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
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
			complete = true
			break
		}
		var chunk struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Delta        struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
				} `json:"delta"`
				Message struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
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
			if ch.FinishReason == "stop" {
				complete = true
			}
			reasoning := ch.Delta.ReasoningContent
			if reasoning == "" {
				reasoning = ch.Message.ReasoningContent
			}
			if preserveThink && reasoning != "" {
				if !inReasoning {
					if err := emitRaw("<think>"); err != nil {
						return full.String(), err
					}
					inReasoning = true
				}
				if err := emitRaw(reasoning); err != nil {
					return full.String(), err
				}
			}
			delta := ch.Delta.Content
			if delta == "" {
				delta = ch.Message.Content
			}
			if delta != "" {
				if inReasoning {
					if err := emitRaw("</think>"); err != nil {
						return full.String(), err
					}
					inReasoning = false
				}
				if err := emit(delta); err != nil {
					return full.String(), err
				}
			}
		}
	}
	if ctx.Err() != nil {
		return full.String(), ctx.Err()
	}
	if err := sc.Err(); err != nil {
		return full.String(), fmt.Errorf("读取 AI 流中断：%v", redactSecret(err.Error(), cfg.APIKey))
	}
	if !complete {
		return full.String(), errors.New("AI 流提前结束，请重试")
	}
	if inReasoning {
		if err := emitRaw("</think>"); err != nil {
			return full.String(), err
		}
	}
	if !preserveThink {
		if tail := think.Flush(); tail != "" {
			if err := emitRaw(tail); err != nil {
				return full.String(), err
			}
		}
	}
	return full.String(), nil
}

// streamAnthropicMessages 原生支持 Anthropic /v1/messages（x-api-key + anthropic-version: 2023-06-01）SSE 流式协议。
func (s *Service) streamAnthropicMessages(
	ctx context.Context,
	target ResolvedTarget,
	systemPrompt string,
	messages []Message,
	preserveThink bool,
	onDelta func(string) error,
) (string, error) {
	key := strings.TrimSpace(target.APIKey)
	if key == "" && !target.FreeNoKey {
		return "", ErrNotConfigured
	}
	anthMsgs := buildAnthropicWireMessages(messages)

	payload := map[string]any{
		"model":      strings.TrimSpace(target.Model),
		"max_tokens": 4096,
		"messages":   anthMsgs,
		"stream":     true,
	}
	if strings.TrimSpace(systemPrompt) != "" {
		payload["system"] = systemPrompt
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, AnthropicEndpoint(target.BaseURL), bytes.NewReader(bodyBytes))
	if err != nil {
		return "", errors.New("无效的 Anthropic Base URL")
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if key != "" {
		httpReq.Header.Set("x-api-key", key)
	}
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("连接 Anthropic 服务失败：%v", redactSecret(err.Error(), key))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := extractUpstreamError(raw)
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return "", fmt.Errorf("Anthropic 服务响应错误：%s", redactSecret(msg, key))
	}

	var think ThinkFilter
	var full strings.Builder
	emitRaw := func(piece string) error {
		if piece == "" {
			return nil
		}
		full.WriteString(piece)
		if onDelta != nil {
			return onDelta(piece)
		}
		return nil
	}
	emit := func(piece string) error {
		if preserveThink {
			return emitRaw(piece)
		}
		cleaned := think.Feed(piece)
		return emitRaw(cleaned)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") && !strings.Contains(ct, "event-stream") {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return "", err
		}
		var nonStream struct {
			Content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Thinking string `json:"thinking"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &nonStream); err != nil {
			return "", errors.New("解析 Anthropic 响应失败")
		}
		for _, blk := range nonStream.Content {
			if preserveThink && blk.Type == "thinking" && blk.Thinking != "" {
				if err := emitRaw("<think>" + blk.Thinking + "</think>"); err != nil {
					return full.String(), err
				}
				continue
			}
			if (blk.Type == "" || blk.Type == "text") && blk.Text != "" {
				if err := emit(blk.Text); err != nil {
					return full.String(), err
				}
			}
		}
		if !preserveThink {
			if tail := think.Flush(); tail != "" {
				if err := emitRaw(tail); err != nil {
					return full.String(), err
				}
			}
		}
		return full.String(), nil
	}

	complete := false
	inThinking := false
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var ev struct {
			Type  string `json:"type"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Delta struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Thinking string `json:"thinking"`
			} `json:"delta"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "content_block_delta":
			if preserveThink && ev.Delta.Type == "thinking_delta" && ev.Delta.Thinking != "" {
				if !inThinking {
					if err := emitRaw("<think>"); err != nil {
						return full.String(), err
					}
					inThinking = true
				}
				if err := emitRaw(ev.Delta.Thinking); err != nil {
					return full.String(), err
				}
			} else if (ev.Delta.Type == "" || ev.Delta.Type == "text_delta") && ev.Delta.Text != "" {
				if inThinking {
					if err := emitRaw("</think>"); err != nil {
						return full.String(), err
					}
					inThinking = false
				}
				if err := emit(ev.Delta.Text); err != nil {
					return full.String(), err
				}
			}
		case "error":
			msg := "未知错误"
			if ev.Error != nil && ev.Error.Message != "" {
				msg = ev.Error.Message
			}
			return full.String(), fmt.Errorf("Anthropic 服务错误：%s", redactSecret(msg, key))
		case "message_stop":
			complete = true
			goto streamDone
		}
	}
streamDone:
	if ctx.Err() != nil {
		return full.String(), ctx.Err()
	}
	if err := sc.Err(); err != nil {
		return full.String(), fmt.Errorf("读取 Anthropic 流中断：%v", redactSecret(err.Error(), key))
	}
	if !complete {
		return full.String(), errors.New("AI 流提前结束，请重试")
	}
	if inThinking {
		if err := emitRaw("</think>"); err != nil {
			return full.String(), err
		}
	}
	if !preserveThink {
		if tail := think.Flush(); tail != "" {
			if err := emitRaw(tail); err != nil {
				return full.String(), err
			}
		}
	}
	return full.String(), nil
}

func extractUpstreamError(raw []byte) string {
	var e struct {
		Error   any    `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &e) == nil {
		if e.Error != nil {
			switch v := e.Error.(type) {
			case string:
				if v != "" {
					return v
				}
			case map[string]any:
				if m, ok := v["message"].(string); ok && m != "" {
					return m
				}
			}
		}
		if e.Message != "" {
			return e.Message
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

func nzStr(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

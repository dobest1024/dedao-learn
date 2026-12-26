package ai

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"dedao-learn/internal/sysutil"
)

// ImageGenConfig 持久化到 SQLite settings 的生图配置（严禁包含明文 API Key）。
type ImageGenConfig struct {
	Provider      string `json:"provider"`      // "auto" | "seedream" | "custom" | "codex_cli" | "gemini" | "openai" | "siliconflow"
	Model         string `json:"model"`         // 留空自动选服务商推荐默认模型
	AspectRatio   string `json:"aspectRatio"`   // "1:1" | "16:9" | "3:4" | "4:3" | "9:16"
	CustomBaseURL string `json:"customBaseUrl"` // 自定义生图 API Base URL（如即梦 / OpenAI 兼容服务）
}

// ImageProviderStatus 单个生图服务商就绪状态（绝不含明文 API Key）。
type ImageProviderStatus struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	DefaultModel string `json:"defaultModel"`
	HasKey       bool   `json:"hasKey"`
	Ready        bool   `json:"ready"`
	Reason       string `json:"reason,omitempty"`
}

// ImageGenConfigResponse GET / PUT /api/ai/image/config 响应结构（只写不读密钥）。
type ImageGenConfigResponse struct {
	Provider       string                `json:"provider"`
	Model          string                `json:"model"`
	AspectRatio    string                `json:"aspectRatio"`
	CustomBaseURL  string                `json:"customBaseUrl"`
	HasCustomKey   bool                  `json:"hasCustomKey"`
	HasSeedreamKey bool                  `json:"hasSeedreamKey"`
	HasKey         bool                  `json:"hasKey"`
	Providers      []ImageProviderStatus `json:"providers"`
}

// ImageGenRequest 生图请求参数。
type ImageGenRequest struct {
	Prompt      string `json:"prompt"`
	ContextText string `json:"contextText,omitempty"`
	Title       string `json:"title,omitempty"`
	TargetKey   string `json:"targetKey,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
	AspectRatio string `json:"aspectRatio,omitempty"`
}

// ImageGenResult 单次生图结果（落盘于 <dataDir>/ai-media/images/）。
type ImageGenResult struct {
	ID            string `json:"id"`
	URL           string `json:"url"`
	FileName      string `json:"fileName"`
	MimeType      string `json:"mimeType"`
	Prompt        string `json:"prompt"`
	RevisedPrompt string `json:"revisedPrompt,omitempty"`
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	AspectRatio   string `json:"aspectRatio"`
	IsSVGFallback bool   `json:"isSvgFallback"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	TargetKey     string `json:"targetKey,omitempty"`
	Title         string `json:"title,omitempty"`
	CreatedAt     int64  `json:"createdAt"`
}

// ImageGenOptions 运行时生图上下文（密钥仅在内存传递，严禁持久化或打印）。
type ImageGenOptions struct {
	DataDir        string
	Config         ImageGenConfig
	ResolveKey     func(provider string) string
	ResolveBaseURL func(provider string) string
	TextTarget     ResolvedTarget
	CodexBinary    string
	HTTPClient     *http.Client
}

// DefaultImageGenConfig 返回默认生图配置。
func DefaultImageGenConfig() ImageGenConfig {
	return ImageGenConfig{
		Provider:    "auto",
		Model:       "",
		AspectRatio: "1:1",
	}
}

// NormalizeImageProvider 规范化生图服务商标识。
func NormalizeImageProvider(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return "auto"
	case "seedream", "doubao", "ark":
		return "seedream"
	case "custom", "image-custom", "jimeng":
		return "custom"
	case "codex_cli", "cli-codex", "codex":
		return "codex_cli"
	case "gemini", "google-gemini":
		return "gemini"
	case "openai":
		return "openai"
	case "siliconflow":
		return "siliconflow"
	default:
		return "auto"
	}
}

// NormalizeImageAspectRatio 规范化生图比例。
func NormalizeImageAspectRatio(raw string) string {
	switch strings.TrimSpace(raw) {
	case "16:9", "3:4", "4:3", "9:16", "1:1":
		return strings.TrimSpace(raw)
	default:
		return "1:1"
	}
}

// DefaultImageModelFor 返回各生图服务商的推荐默认模型。
func DefaultImageModelFor(provider string) string {
	switch NormalizeImageProvider(provider) {
	case "seedream":
		return "doubao-seedream-3-0-t2i-250415"
	case "custom":
		return "jimeng-3.0"
	case "gemini":
		return "gemini-2.5-flash-image"
	case "openai":
		return "gpt-image-1"
	case "siliconflow":
		return "Kwai-Kolors/Kolors"
	case "codex_cli":
		return "codex-builtin"
	default:
		return "gpt-image-1"
	}
}

// DefaultImageBaseURLFor 返回各生图服务商默认 Base URL。
func DefaultImageBaseURLFor(provider string) string {
	switch NormalizeImageProvider(provider) {
	case "seedream":
		return "https://ark.cn-beijing.volces.com/api/v3"
	case "openai":
		return "https://api.openai.com/v1"
	case "siliconflow":
		return "https://api.siliconflow.cn/v1"
	case "gemini":
		return "https://generativelanguage.googleapis.com/v1beta"
	default:
		return ""
	}
}

// MapImageAspectDimensions 将画幅比例映射为标准像素尺寸（用于 SVG 与结果元数据）。
func MapImageAspectDimensions(ratio string) (int, int) {
	switch NormalizeImageAspectRatio(ratio) {
	case "16:9":
		return 1280, 720
	case "9:16":
		return 720, 1280
	case "3:4":
		return 900, 1200
	case "4:3":
		return 1200, 900
	default:
		return 1024, 1024
	}
}

// MapImageAspectSize 将比例映射为各上游生图接口的 size 参数。
func MapImageAspectSize(ratio, provider string) string {
	p := NormalizeImageProvider(provider)
	isHighRes := p == "seedream" || p == "custom"
	switch NormalizeImageAspectRatio(ratio) {
	case "16:9":
		if isHighRes {
			return "2560x1440"
		}
		return "1536x1024"
	case "9:16":
		if isHighRes {
			return "1440x2560"
		}
		return "1024x1536"
	case "3:4":
		if isHighRes {
			return "1728x2304"
		}
		return "1024x1536"
	case "4:3":
		if isHighRes {
			return "2304x1728"
		}
		return "1536x1024"
	default:
		if isHighRes {
			return "2048x2048"
		}
		return "1024x1024"
	}
}

// BuildImageProviderStatuses 计算全部 6 个生图服务商的就绪状态（绝不泄露密钥）。
func BuildImageProviderStatuses(cfg ImageGenConfig, resolveKey func(string) string, codexReady bool) []ImageProviderStatus {
	hasKey := func(p string) bool {
		if resolveKey == nil {
			return false
		}
		return strings.TrimSpace(resolveKey(p)) != ""
	}
	customHasKey := hasKey("custom")
	customReady := strings.TrimSpace(cfg.CustomBaseURL) != "" && customHasKey
	customReason := ""
	if strings.TrimSpace(cfg.CustomBaseURL) == "" {
		customReason = "需填写自定义 Base URL"
	} else if !customHasKey {
		customReason = "需填写自定义生图 API Key"
	}

	codexReason := ""
	if !codexReady {
		codexReason = "未检测到已就绪的本机 Codex CLI"
	}

	return []ImageProviderStatus{
		{
			ID:           "seedream",
			Name:         "火山方舟 · Seedream",
			DefaultModel: DefaultImageModelFor("seedream"),
			HasKey:       hasKey("seedream"),
			Ready:        hasKey("seedream"),
		},
		{
			ID:           "custom",
			Name:         "自定义生图 API (即梦等)",
			DefaultModel: DefaultImageModelFor("custom"),
			HasKey:       customHasKey,
			Ready:        customReady,
			Reason:       customReason,
		},
		{
			ID:           "codex_cli",
			Name:         "本机 Codex CLI",
			DefaultModel: DefaultImageModelFor("codex_cli"),
			HasKey:       codexReady,
			Ready:        codexReady,
			Reason:       codexReason,
		},
		{
			ID:           "gemini",
			Name:         "Google Gemini",
			DefaultModel: DefaultImageModelFor("gemini"),
			HasKey:       hasKey("gemini"),
			Ready:        hasKey("gemini"),
		},
		{
			ID:           "openai",
			Name:         "OpenAI",
			DefaultModel: DefaultImageModelFor("openai"),
			HasKey:       hasKey("openai"),
			Ready:        hasKey("openai"),
		},
		{
			ID:           "siliconflow",
			Name:         "硅基流动",
			DefaultModel: DefaultImageModelFor("siliconflow"),
			HasKey:       hasKey("siliconflow"),
			Ready:        hasKey("siliconflow"),
		},
	}
}

func randomMediaID(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%s-%s", prefix, time.Now().UTC().Format("20060102-150405"), hex.EncodeToString(b[:]))
}

// GenerateImage 执行对话生图与视觉图解生成；无外部生图密钥时自动降级为出版级 SVG 概念图解。
func (s *Service) GenerateImage(ctx context.Context, req ImageGenRequest, opts ImageGenOptions) (ImageGenResult, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return ImageGenResult{}, errors.New("生图提示词不能为空")
	}
	if strings.TrimSpace(opts.DataDir) == "" {
		return ImageGenResult{}, errors.New("缺少数据目录")
	}
	imgDir := filepath.Join(opts.DataDir, "ai-media", "images")
	if err := os.MkdirAll(imgDir, 0o700); err != nil {
		return ImageGenResult{}, fmt.Errorf("创建生图目录失败: %w", err)
	}

	aspect := NormalizeImageAspectRatio(req.AspectRatio)
	if strings.TrimSpace(req.AspectRatio) == "" {
		aspect = NormalizeImageAspectRatio(opts.Config.AspectRatio)
	}
	w, h := MapImageAspectDimensions(aspect)

	requestedProvider := strings.TrimSpace(req.Provider)
	if requestedProvider == "" {
		requestedProvider = opts.Config.Provider
	}
	provider := NormalizeImageProvider(requestedProvider)
	requestedModel := strings.TrimSpace(req.Model)
	if requestedModel == "" {
		requestedModel = strings.TrimSpace(opts.Config.Model)
	}

	resolveKey := func(p string) string {
		if opts.ResolveKey == nil {
			return ""
		}
		return strings.TrimSpace(opts.ResolveKey(p))
	}
	resolveBase := func(p string) string {
		if opts.ResolveBaseURL != nil {
			if u := strings.TrimSpace(opts.ResolveBaseURL(p)); u != "" {
				return u
			}
		}
		if p == "custom" {
			return strings.TrimSpace(opts.Config.CustomBaseURL)
		}
		return DefaultImageBaseURLFor(p)
	}

	codexBin := strings.TrimSpace(opts.CodexBinary)
	if codexBin == "" && s.agents != nil {
		if info, ok := s.agents.GetAgentInfo(ctx, AgentCodex); ok && info.Binary != "" && info.LoginStatus != "needsLogin" {
			codexBin = info.Binary
		}
	}

	effectiveProvider := ""
	if provider == "auto" {
		order := []string{"custom", "seedream", "gemini", "openai", "siliconflow", "codex_cli"}
		for _, cand := range order {
			if cand == "custom" {
				if resolveBase("custom") != "" && resolveKey("custom") != "" {
					effectiveProvider = cand
					break
				}
			} else if cand == "codex_cli" {
				if codexBin != "" {
					effectiveProvider = cand
					break
				}
			} else if resolveKey(cand) != "" {
				effectiveProvider = cand
				break
			}
		}
	} else {
		// 指定了某个服务商：检查是否已就绪；未就绪则回退到零密钥 SVG 兜底
		switch provider {
		case "custom":
			if resolveBase("custom") != "" && resolveKey("custom") != "" {
				effectiveProvider = "custom"
			}
		case "codex_cli":
			if codexBin != "" {
				effectiveProvider = "codex_cli"
			}
		default:
			if resolveKey(provider) != "" {
				effectiveProvider = provider
			}
		}
	}

	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = s.httpClient
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 2 * time.Minute}
	}

	id := randomMediaID("img")
	nowUnix := time.Now().Unix()

	if effectiveProvider != "" {
		model := requestedModel
		if model == "" {
			model = DefaultImageModelFor(effectiveProvider)
		}
		fullPrompt := prompt
		if ctxText := TruncateRunes(req.ContextText, 600); ctxText != "" && len([]rune(prompt)) < 120 {
			fullPrompt = prompt + "\n\n参考上下文：" + ctxText
		}

		var (
			rawBytes []byte
			ext      string
			mimeType string
			revised  string
			genErr   error
		)

		switch effectiveProvider {
		case "gemini":
			rawBytes, ext, mimeType, revised, genErr = generateGeminiImage(
				ctx, httpClient, resolveBase("gemini"), resolveKey("gemini"), model, fullPrompt, aspect,
			)
		case "codex_cli":
			rawBytes, ext, mimeType, revised, genErr = generateCodexCLIImage(
				ctx, codexBin, imgDir, model, fullPrompt, aspect,
			)
		default:
			rawBytes, ext, mimeType, revised, genErr = generateOpenAICompatImage(
				ctx, httpClient, effectiveProvider, resolveBase(effectiveProvider), resolveKey(effectiveProvider), model, fullPrompt, aspect,
			)
		}

		if genErr == nil && len(rawBytes) > 0 {
			fileName := id + "." + ext
			outPath := filepath.Join(imgDir, fileName)
			if err := os.WriteFile(outPath, rawBytes, 0o600); err != nil {
				return ImageGenResult{}, fmt.Errorf("保存生成图片失败: %w", err)
			}
			return ImageGenResult{
				ID:            id,
				URL:           "/api/ai/media/images/" + fileName,
				FileName:      fileName,
				MimeType:      mimeType,
				Prompt:        prompt,
				RevisedPrompt: revised,
				Provider:      effectiveProvider,
				Model:         model,
				AspectRatio:   aspect,
				IsSVGFallback: false,
				Width:         w,
				Height:        h,
				TargetKey:     strings.TrimSpace(req.TargetKey),
				Title:         strings.TrimSpace(req.Title),
				CreatedAt:     nowUnix,
			}, nil
		}
		// 若明确指定了已就绪的外部服务商但上游调用失败，返回脱敏后的真实错误，便于排查；
		// 若为 auto 模式，则无缝降级到 SVG 概念图解。
		if provider != "auto" {
			return ImageGenResult{}, errors.New(redactSecret(genErr.Error(), resolveKey(effectiveProvider)))
		}
	}

	// 零密钥优雅兜底：尝试用已配置的文本大模型/CLI 生成 SVG 概念图解，否则用内置出版级 SVG 引擎
	svgCode, fallbackProvider, fallbackModel := s.generateSVGFallback(ctx, req, opts.TextTarget, w, h)
	svgCode = SanitizeSVG(svgCode)
	if !strings.Contains(strings.ToLower(svgCode), "<svg") {
		svgCode = SanitizeSVG(BuildBuiltinDiagramSVG(req.Title, prompt, req.ContextText, w, h))
		fallbackProvider = "svg_builtin"
		fallbackModel = "editorial-svg-v1"
	}

	fileName := id + ".svg"
	outPath := filepath.Join(imgDir, fileName)
	if err := os.WriteFile(outPath, []byte(svgCode), 0o600); err != nil {
		return ImageGenResult{}, fmt.Errorf("保存 SVG 概念图解失败: %w", err)
	}
	return ImageGenResult{
		ID:            id,
		URL:           "/api/ai/media/images/" + fileName,
		FileName:      fileName,
		MimeType:      "image/svg+xml",
		Prompt:        prompt,
		Provider:      fallbackProvider,
		Model:         fallbackModel,
		AspectRatio:   aspect,
		IsSVGFallback: true,
		Width:         w,
		Height:        h,
		TargetKey:     strings.TrimSpace(req.TargetKey),
		Title:         strings.TrimSpace(req.Title),
		CreatedAt:     nowUnix,
	}, nil
}

func generateOpenAICompatImage(
	ctx context.Context,
	client *http.Client,
	provider, baseURL, apiKey, model, prompt, aspect string,
) ([]byte, string, string, string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, "", "", "", errors.New("生图接口 Base URL 未配置")
	}
	endpoint := baseURL + "/images/generations"
	if strings.HasSuffix(baseURL, "/images/generations") {
		endpoint = baseURL
	}

	payload := map[string]any{
		"model":  model,
		"prompt": prompt,
		"size":   MapImageAspectSize(aspect, provider),
		"n":      1,
	}
	if provider == "seedream" {
		payload["response_format"] = "b64_json"
		payload["watermark"] = false
	} else if provider == "openai" && !strings.HasPrefix(model, "gpt-image") {
		payload["response_format"] = "b64_json"
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, "", "", "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, "", "", "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, "", "", "", fmt.Errorf("连接生图接口失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", "", fmt.Errorf("生图接口返回 HTTP %d: %s", resp.StatusCode, TruncateRunes(string(respBody), 200))
	}

	var parsed struct {
		Data []struct {
			B64JSON       string `json:"b64_json"`
			URL           string `json:"url"`
			RevisedPrompt string `json:"revised_prompt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, "", "", "", fmt.Errorf("生图接口返回非 JSON: %w", err)
	}
	if len(parsed.Data) == 0 {
		return nil, "", "", "", errors.New("生图接口未返回图片数据")
	}
	first := parsed.Data[0]
	if b64 := strings.TrimSpace(first.B64JSON); b64 != "" {
		if idx := strings.Index(b64, ";base64,"); idx >= 0 {
			b64 = b64[idx+len(";base64,"):]
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, "", "", "", fmt.Errorf("解码图片 base64 失败: %w", err)
		}
		ext, mimeType := detectImageFormat(raw, "")
		return raw, ext, mimeType, first.RevisedPrompt, nil
	}
	if imgURL := strings.TrimSpace(first.URL); imgURL != "" {
		if err := validateExternalImageURL(ctx, imgURL, allowLoopbackImageURLForTest); err != nil {
			return nil, "", "", "", fmt.Errorf("拒绝下载不安全的图片地址: %w", err)
		}
		dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
		if err != nil {
			return nil, "", "", "", err
		}
		dlResp, err := client.Do(dlReq)
		if err != nil {
			return nil, "", "", "", fmt.Errorf("下载生成图片失败: %w", err)
		}
		defer dlResp.Body.Close()
		if dlResp.StatusCode < 200 || dlResp.StatusCode >= 300 {
			return nil, "", "", "", fmt.Errorf("下载生成图片失败（HTTP %d）", dlResp.StatusCode)
		}
		raw, err := io.ReadAll(io.LimitReader(dlResp.Body, 25<<20))
		if err != nil {
			return nil, "", "", "", err
		}
		ext, mimeType := detectImageFormat(raw, dlResp.Header.Get("Content-Type"))
		return raw, ext, mimeType, first.RevisedPrompt, nil
	}
	return nil, "", "", "", errors.New("生图响应中既没有 b64_json 也没有 url")
}

// allowLoopbackImageURLForTest 仅在单元测试中使用 httptest 回环地址时放行。
var allowLoopbackImageURLForTest bool

var cgnatImagePrefix = netip.MustParsePrefix("100.64.0.0/10")

func validateExternalImageURL(ctx context.Context, rawURL string, allowLoopback bool) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("仅允许合法的 http/https 图片链接")
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if isPrivateOrBlockedImageIP(ip, allowLoopback) {
			return errors.New("不允许访问内网或保留 IP 地址")
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(addrs) == 0 {
		return errors.New("无法解析图片主机地址")
	}
	for _, a := range addrs {
		if isPrivateOrBlockedImageIP(a.IP, allowLoopback) {
			return errors.New("目标域名解析到受限内网地址")
		}
	}
	return nil
}

func isPrivateOrBlockedImageIP(ip net.IP, allowLoopback bool) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	if addr.IsLoopback() {
		return !allowLoopback
	}
	return addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() || addr.IsUnspecified() || cgnatImagePrefix.Contains(addr)
}

func generateGeminiImage(
	ctx context.Context,
	client *http.Client,
	baseURL, apiKey, model, prompt, aspect string,
) ([]byte, string, string, string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = DefaultImageBaseURLFor("gemini")
	}
	// 如果从通用 AI 配置复用过来的是 .../v1beta/openai，转为原生 .../v1beta
	baseURL = strings.TrimSuffix(baseURL, "/openai")
	cleanModel := strings.TrimPrefix(strings.TrimSpace(model), "models/")
	if cleanModel == "" {
		cleanModel = DefaultImageModelFor("gemini")
	}
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", baseURL, cleanModel)

	fullPrompt := prompt
	if aspect != "" {
		fullPrompt += "\n\nPreferred aspect ratio: " + aspect
	}
	payload := map[string]any{
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]any{{"text": fullPrompt}},
			},
		},
		"generationConfig": map[string]any{
			"responseModalities": []string{"TEXT", "IMAGE"},
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, "", "", "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, "", "", "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", apiKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, "", "", "", fmt.Errorf("连接 Gemini 生图接口失败: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", "", fmt.Errorf("Gemini 生图失败（HTTP %d）: %s", resp.StatusCode, TruncateRunes(string(respBody), 200))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text       string `json:"text"`
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
					InlineDataSnake *struct {
						MimeType string `json:"mime_type"`
						Data     string `json:"data"`
					} `json:"inline_data"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, "", "", "", fmt.Errorf("Gemini 生图返回非 JSON: %w", err)
	}
	if len(parsed.Candidates) == 0 {
		return nil, "", "", "", errors.New("Gemini 未返回生成内容")
	}
	var caption string
	for _, part := range parsed.Candidates[0].Content.Parts {
		if strings.TrimSpace(part.Text) != "" {
			caption = strings.TrimSpace(part.Text)
		}
		var b64, mimeHint string
		if part.InlineData != nil && strings.TrimSpace(part.InlineData.Data) != "" {
			b64 = part.InlineData.Data
			mimeHint = part.InlineData.MimeType
		} else if part.InlineDataSnake != nil && strings.TrimSpace(part.InlineDataSnake.Data) != "" {
			b64 = part.InlineDataSnake.Data
			mimeHint = part.InlineDataSnake.MimeType
		}
		if b64 != "" {
			raw, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				return nil, "", "", "", fmt.Errorf("解码 Gemini 图片失败: %w", err)
			}
			ext, mimeType := detectImageFormat(raw, mimeHint)
			return raw, ext, mimeType, caption, nil
		}
	}
	return nil, "", "", "", errors.New("Gemini 未返回图像数据（请确认所选模型支持图像输出）")
}

func generateCodexCLIImage(
	ctx context.Context,
	codexBin, workDir, model, prompt, aspect string,
) ([]byte, string, string, string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, codexBin, "app-server", "--listen", "stdio://", "-c", "mcp_servers={}")
	cmd.Dir = workDir
	sysutil.HideCmdWindow(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, "", "", "", err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", "", "", err
	}
	if err := cmd.Start(); err != nil {
		return nil, "", "", "", fmt.Errorf("启动 Codex CLI 失败: %w", err)
	}
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	sendRPC := func(v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		_, err = stdin.Write(append(b, '\n'))
		return err
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 128*1024), 32*1024*1024)

	waitResp := func(expectID int) (map[string]any, error) {
		for scanner.Scan() {
			var msg map[string]any
			if json.Unmarshal(scanner.Bytes(), &msg) != nil {
				continue
			}
			if idFloat, ok := msg["id"].(float64); ok && int(idFloat) == expectID {
				if errObj, hasErr := msg["error"].(map[string]any); hasErr {
					return nil, fmt.Errorf("Codex 请求失败: %v", errObj["message"])
				}
				res, _ := msg["result"].(map[string]any)
				return res, nil
			}
		}
		return nil, errors.New("Codex 进程意外结束")
	}

	if err := sendRPC(map[string]any{
		"id":     1,
		"method": "initialize",
		"params": map[string]any{"clientInfo": map[string]any{"name": "dedao-learn", "version": "1.0.0"}},
	}); err != nil {
		return nil, "", "", "", err
	}
	if _, err := waitResp(1); err != nil {
		return nil, "", "", "", err
	}
	_ = sendRPC(map[string]any{"method": "initialized", "params": map[string]any{}})

	threadParams := map[string]any{
		"cwd":            workDir,
		"approvalPolicy": "never",
		"sandbox":        "workspace-write",
		"ephemeral":      true,
	}
	if model != "" && model != "codex-builtin" {
		threadParams["model"] = model
	}
	if err := sendRPC(map[string]any{"id": 2, "method": "thread/start", "params": threadParams}); err != nil {
		return nil, "", "", "", err
	}
	threadRes, err := waitResp(2)
	if err != nil {
		return nil, "", "", "", err
	}
	var threadID string
	if th, ok := threadRes["thread"].(map[string]any); ok {
		threadID, _ = th["id"].(string)
	}
	if threadID == "" {
		threadID, _ = threadRes["threadId"].(string)
	}
	if threadID == "" {
		return nil, "", "", "", errors.New("Codex 未返回会话 ID")
	}

	fullPrompt := fmt.Sprintf("Please generate one high-quality image directly using your built-in image generation tool. Aspect ratio: %s. Do not run shell commands or write code. Prompt:\n%s", aspect, prompt)
	if err := sendRPC(map[string]any{
		"id":     3,
		"method": "turn/start",
		"params": map[string]any{
			"threadId": threadID,
			"input":    []map[string]any{{"type": "text", "text": fullPrompt}},
		},
	}); err != nil {
		return nil, "", "", "", err
	}
	if _, err := waitResp(3); err != nil {
		return nil, "", "", "", err
	}

	var imgBytes []byte
	var note strings.Builder
	for scanner.Scan() {
		var msg map[string]any
		if json.Unmarshal(scanner.Bytes(), &msg) != nil {
			continue
		}
		method, _ := msg["method"].(string)
		if _, hasID := msg["id"]; hasID && method != "" {
			_ = sendRPC(map[string]any{
				"id":    msg["id"],
				"error": map[string]any{"code": -32000, "message": "not allowed"},
			})
			continue
		}
		params, _ := msg["params"].(map[string]any)
		switch method {
		case "item/agentMessage/delta":
			if d, ok := params["delta"].(string); ok {
				note.WriteString(d)
			}
		case "item/completed":
			item, _ := params["item"].(map[string]any)
			itemType, _ := item["type"].(string)
			if itemType == "imageGeneration" || itemType == "imageView" {
				if resStr, ok := item["result"].(string); ok && strings.TrimSpace(resStr) != "" {
					clean := resStr
					if idx := strings.Index(clean, ";base64,"); idx >= 0 {
						clean = clean[idx+len(";base64,"):]
					}
					if b, err := base64.StdEncoding.DecodeString(clean); err == nil && len(b) > 0 {
						imgBytes = b
					}
				} else if saved, ok := item["savedPath"].(string); ok && saved != "" {
					cleanPath := strings.TrimPrefix(saved, "file://")
					if b, err := os.ReadFile(cleanPath); err == nil && len(b) > 0 {
						imgBytes = b
					}
				}
			}
		case "turn/completed":
			if len(imgBytes) > 0 {
				ext, mimeType := detectImageFormat(imgBytes, "")
				return imgBytes, ext, mimeType, strings.TrimSpace(note.String()), nil
			}
			return nil, "", "", "", errors.New("Codex 未返回生成图片")
		case "error":
			return nil, "", "", "", errors.New("Codex 生图出错")
		}
	}
	return nil, "", "", "", errors.New("Codex 生图未完成")
}

func detectImageFormat(raw []byte, contentType string) (ext string, mimeType string) {
	if len(raw) >= 8 && bytes.Equal(raw[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
		return "png", "image/png"
	}
	if len(raw) >= 3 && raw[0] == 0xFF && raw[1] == 0xD8 && raw[2] == 0xFF {
		return "jpg", "image/jpeg"
	}
	if len(raw) >= 12 && string(raw[:4]) == "RIFF" && string(raw[8:12]) == "WEBP" {
		return "webp", "image/webp"
	}
	if len(raw) >= 6 && (string(raw[:6]) == "GIF87a" || string(raw[:6]) == "GIF89a") {
		return "gif", "image/gif"
	}
	ct := strings.ToLower(contentType)
	switch {
	case strings.Contains(ct, "jpeg") || strings.Contains(ct, "jpg"):
		return "jpg", "image/jpeg"
	case strings.Contains(ct, "webp"):
		return "webp", "image/webp"
	case strings.Contains(ct, "gif"):
		return "gif", "image/gif"
	default:
		return "png", "image/png"
	}
}

func (s *Service) generateSVGFallback(
	ctx context.Context,
	req ImageGenRequest,
	textTarget ResolvedTarget,
	width, height int,
) (svg string, provider string, model string) {
	if textTarget.Ready && s.validateTargetReady(ctx, textTarget) == nil {
		runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		sysPrompt := fmt.Sprintf(
			"你是顶级的出版级信息图与概念图解视觉设计师。请根据用户需求输出一张高颜值、暖纸感（#FAF9F6 纸底、#1F1E1C 墨黑、#D96B27 陶土橙主强调色、#3E6B6B 青灰辅色）的纯 SVG 概念图解。\n"+
				"硬性要求：\n"+
				"1. 仅输出一个完整 `<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 %d %d\" width=\"%d\" height=\"%d\">...</svg>`，不要附加任何解释或 Markdown 代码块。\n"+
				"2. 禁止使用 `<script>`、`foreignObject`、外链图片或 `on*` 事件属性。\n"+
				"3. 排版留白充足、结构清晰（概念关系图 / 因果流程图 / 核心框架图），中文字体使用 `'PingFang SC', 'Hiragino Sans GB', sans-serif`。",
			width, height, width, height,
		)
		var userMsg strings.Builder
		if strings.TrimSpace(req.Title) != "" {
			userMsg.WriteString("主题标题：" + strings.TrimSpace(req.Title) + "\n")
		}
		userMsg.WriteString("图解需求：" + strings.TrimSpace(req.Prompt) + "\n")
		if ctxBody := TruncateRunes(req.ContextText, 1200); ctxBody != "" {
			userMsg.WriteString("\n参考正文：\n" + ctxBody)
		}
		raw, err := s.StreamTarget(runCtx, textTarget, sysPrompt, []Message{{Role: "user", Content: userMsg.String()}}, false, nil)
		if err == nil {
			if extracted := extractSVGDocument(raw); extracted != "" {
				return extracted, "svg_llm:" + textTarget.ProviderID, textTarget.Label()
			}
		}
	}
	return BuildBuiltinDiagramSVG(req.Title, req.Prompt, req.ContextText, width, height), "svg_builtin", "editorial-svg-v1"
}

func extractSVGDocument(raw string) string {
	lower := strings.ToLower(raw)
	start := strings.Index(lower, "<svg")
	if start < 0 {
		return ""
	}
	end := strings.LastIndex(lower, "</svg>")
	if end < start {
		return ""
	}
	return strings.TrimSpace(raw[start : end+len("</svg>")])
}

var (
	reSVGScriptBlock   = regexp.MustCompile(`(?is)<\s*(script|foreignObject|iframe|object|embed|applet|meta|link)\b[^>]*>.*?</\s*(script|foreignObject|iframe|object|embed|applet|meta|link)\s*>`)
	reSVGForbiddenTag  = regexp.MustCompile(`(?is)<\s*/?\s*(script|foreignObject|iframe|object|embed|applet|meta|link)\b[^>]*>`)
	reSVGEventAttr     = regexp.MustCompile(`(?is)\s+on[a-z0-9_-]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)
	reSVGJSProtoAttr   = regexp.MustCompile(`(?is)\s+(?:xlink:)?(?:href|src)\s*=\s*(?:"\s*(?:javascript|vbscript|data\s*:\s*text/html)[^"]*"|'\s*(?:javascript|vbscript|data\s*:\s*text/html)[^']*')`)
	reSVGStyleJSExpr   = regexp.MustCompile(`(?is)(javascript\s*:|expression\s*\(|@import)`)
)

// SanitizeSVG 严格清洗 SVG 中的脚本、foreignObject、事件处理器和危险协议，防止 XSS。
func SanitizeSVG(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if extracted := extractSVGDocument(s); extracted != "" {
		s = extracted
	}
	s = reSVGScriptBlock.ReplaceAllString(s, "")
	s = reSVGForbiddenTag.ReplaceAllString(s, "")
	s = reSVGEventAttr.ReplaceAllString(s, "")
	s = reSVGJSProtoAttr.ReplaceAllString(s, "")
	s = reSVGStyleJSExpr.ReplaceAllString(s, "")
	if strings.HasPrefix(strings.ToLower(s), "<svg") && !strings.Contains(strings.ToLower(s[:minInt(len(s), 200)]), "xmlns=") {
		s = strings.Replace(s, "<svg", `<svg xmlns="http://www.w3.org/2000/svg"`, 1)
	}
	return strings.TrimSpace(s)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// BuildBuiltinDiagramSVG 内置出版级纸感 SVG 概念图解生成器（零密钥开箱即用）。
func BuildBuiltinDiagramSVG(title, prompt, contextText string, width, height int) string {
	if width <= 0 {
		width = 1024
	}
	if height <= 0 {
		height = 1024
	}
	mainTitle := strings.TrimSpace(title)
	if mainTitle == "" {
		mainTitle = TruncateRunes(strings.TrimSpace(prompt), 20)
	}
	if mainTitle == "" {
		mainTitle = "核心概念视觉图解"
	}

	points := extractDiagramPoints(prompt, contextText, 4)
	if len(points) == 0 {
		points = []string{
			TruncateRunes(prompt, 36),
			"抓住核心命题与底层因果链条",
			"在对比与迁移中形成可复用的认知框架",
		}
	}

	padX := width / 14
	cardW := width - padX*2
	headerY := height / 9
	subY := headerY + 46

	var cards strings.Builder
	startY := subY + 48
	availH := height - startY - height/10
	count := len(points)
	if count > 4 {
		count = 4
	}
	gap := 20
	boxH := (availH - gap*(count-1)) / count
	if boxH > 180 {
		boxH = 180
	}
	if boxH < 96 {
		boxH = 96
	}

	accents := []string{"#D96B27", "#3E6B6B", "#7A5B9A", "#B5842A"}
	for i := 0; i < count; i++ {
		y := startY + i*(boxH+gap)
		accent := accents[i%len(accents)]
		badge := fmt.Sprintf("0%d", i+1)
		textLines := wrapRunes(points[i], 28, 2)
		line1 := ""
		line2 := ""
		if len(textLines) > 0 {
			line1 = html.EscapeString(textLines[0])
		}
		if len(textLines) > 1 {
			line2 = html.EscapeString(textLines[1])
		}
		cy := y + boxH/2
		fmt.Fprintf(&cards,
			`<g>
  <rect x="%d" y="%d" width="%d" height="%d" rx="18" fill="#FFFFFF" stroke="#E5E1D8" stroke-width="1.5"/>
  <circle cx="%d" cy="%d" r="22" fill="%s" fill-opacity="0.14"/>
  <text x="%d" y="%d" text-anchor="middle" font-family="'SF Pro Display','PingFang SC',sans-serif" font-size="16" font-weight="700" fill="%s">%s</text>
  <text x="%d" y="%d" font-family="'PingFang SC','Hiragino Sans GB',sans-serif" font-size="22" font-weight="600" fill="#1F1E1C">%s</text>`,
			padX, y, cardW, boxH,
			padX+44, cy, accent,
			padX+44, cy+6, accent, badge,
			padX+86, cy-4, line1,
		)
		if line2 != "" {
			fmt.Fprintf(&cards, `
  <text x="%d" y="%d" font-family="'PingFang SC','Hiragino Sans GB',sans-serif" font-size="18" font-weight="400" fill="#5F5B54">%s</text>`,
				padX+86, cy+26, line2,
			)
		}
		cards.WriteString("\n</g>\n")
		if i < count-1 {
			arrowX := padX + 44
			fmt.Fprintf(&cards,
				`<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#D5CFC3" stroke-width="2" stroke-dasharray="4 4"/>`+"\n",
				arrowX, y+boxH+2, arrowX, y+boxH+gap-2,
			)
		}
	}

	subtitle := html.EscapeString(TruncateRunes(prompt, 40))
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d">
  <defs>
    <radialGradient id="paperGlow" cx="15%%" cy="10%%" r="75%%">
      <stop offset="0%%" stop-color="#FFFDF9"/>
      <stop offset="100%%" stop-color="#F5F2EB"/>
    </radialGradient>
  </defs>
  <rect width="%d" height="%d" fill="url(#paperGlow)"/>
  <circle cx="%d" cy="%d" r="%d" fill="#D96B27" fill-opacity="0.06"/>
  <circle cx="%d" cy="%d" r="%d" fill="#3E6B6B" fill-opacity="0.05"/>
  <rect x="%d" y="%d" width="98" height="28" rx="14" fill="#D96B27" fill-opacity="0.12"/>
  <text x="%d" y="%d" font-family="'PingFang SC','Hiragino Sans GB',sans-serif" font-size="13" font-weight="600" fill="#B85319">视觉概念图解</text>
  <text x="%d" y="%d" font-family="'PingFang SC','Hiragino Sans GB',sans-serif" font-size="34" font-weight="700" fill="#1F1E1C">%s</text>
  <text x="%d" y="%d" font-family="'PingFang SC','Hiragino Sans GB',sans-serif" font-size="17" fill="#6F6A61">%s</text>
  %s
  <text x="%d" y="%d" font-family="'PingFang SC','Hiragino Sans GB',sans-serif" font-size="13" fill="#9A948A">细品得到 · AI 视觉图解</text>
</svg>`,
		width, height, width, height,
		width, height,
		width-width/8, height/7, width/5,
		width/6, height-height/8, width/4,
		padX, headerY-58,
		padX+12, headerY-40,
		padX, headerY, html.EscapeString(TruncateRunes(mainTitle, 24)),
		padX, subY, subtitle,
		cards.String(),
		padX, height-height/24,
	)
}

func extractDiagramPoints(prompt, contextText string, maxCount int) []string {
	var rawParts []string
	source := strings.TrimSpace(contextText)
	if source == "" {
		source = strings.TrimSpace(prompt)
	}
	for _, line := range strings.Split(source, "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "-*•0123456789.、) ")
		if len([]rune(line)) >= 8 {
			rawParts = append(rawParts, line)
		}
	}
	if len(rawParts) < 2 {
		seps := strings.NewReplacer("。", "\n", "；", "\n", "！", "\n", "？", "\n", ";", "\n")
		for _, seg := range strings.Split(seps.Replace(source), "\n") {
			seg = strings.TrimSpace(seg)
			if len([]rune(seg)) >= 8 {
				rawParts = append(rawParts, seg)
			}
		}
	}
	var out []string
	seen := make(map[string]struct{})
	for _, p := range rawParts {
		t := TruncateRunes(p, 52)
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
		if len(out) >= maxCount {
			break
		}
	}
	return out
}

func wrapRunes(s string, perLine, maxLines int) []string {
	r := []rune(strings.TrimSpace(s))
	if len(r) == 0 {
		return nil
	}
	var out []string
	for len(r) > 0 && len(out) < maxLines {
		if len(r) <= perLine {
			out = append(out, string(r))
			break
		}
		if len(out) == maxLines-1 {
			out = append(out, string(r[:perLine-1])+"…")
			break
		}
		out = append(out, string(r[:perLine]))
		r = r[perLine:]
	}
	return out
}

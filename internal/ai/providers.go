package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Scenario 伴读场景类型。
type Scenario string

const (
	ScenarioDefault Scenario = "default"
	ScenarioChat    Scenario = "chat"
	ScenarioGuide   Scenario = "guide"
	ScenarioCards   Scenario = "cards"
)

// ProviderPreset 内置云端与本机 HTTP 模型服务预设。
type ProviderPreset struct {
	ID             string
	Name           string
	Protocol       string // "openai" | "anthropic"
	IsLocal        bool
	FreeNoKey      bool
	DefaultBaseURL string
	DefaultModel   string
	PresetModels   []string
}

// BuiltinProviderPresets 全部 15 个内置云端与本机 HTTP 模型服务预设。
var BuiltinProviderPresets = []ProviderPreset{
	{
		ID:             "deepseek",
		Name:           "DeepSeek",
		Protocol:       "openai",
		DefaultBaseURL: "https://api.deepseek.com/v1",
		DefaultModel:   "deepseek-chat",
		PresetModels:   []string{"deepseek-chat", "deepseek-reasoner"},
	},
	{
		ID:             "siliconflow",
		Name:           "硅基流动",
		Protocol:       "openai",
		DefaultBaseURL: "https://api.siliconflow.cn/v1",
		DefaultModel:   "deepseek-ai/DeepSeek-V3",
		PresetModels:   []string{"deepseek-ai/DeepSeek-V3", "deepseek-ai/DeepSeek-R1", "Qwen/Qwen2.5-72B-Instruct"},
	},
	{
		ID:             "openrouter",
		Name:           "OpenRouter",
		Protocol:       "openai",
		DefaultBaseURL: "https://openrouter.ai/api/v1",
		DefaultModel:   "anthropic/claude-sonnet-4.5",
		PresetModels:   []string{"anthropic/claude-sonnet-4.5", "openai/gpt-5.4", "google/gemini-2.5-pro", "deepseek/deepseek-chat"},
	},
	{
		ID:             "anthropic",
		Name:           "Claude (Anthropic)",
		Protocol:       "anthropic",
		DefaultBaseURL: "https://api.anthropic.com/v1",
		DefaultModel:   "claude-sonnet-4-5",
		PresetModels:   []string{"claude-sonnet-4-5", "claude-opus-4-5", "claude-haiku-4-5"},
	},
	{
		ID:             "openai",
		Name:           "OpenAI",
		Protocol:       "openai",
		DefaultBaseURL: "https://api.openai.com/v1",
		DefaultModel:   "gpt-5.4",
		PresetModels:   []string{"gpt-5.4", "gpt-5.4-mini", "gpt-4o", "gpt-4o-mini"},
	},
	{
		ID:             "gemini",
		Name:           "Google Gemini",
		Protocol:       "openai",
		DefaultBaseURL: "https://generativelanguage.googleapis.com/v1beta/openai",
		DefaultModel:   "gemini-2.5-flash",
		PresetModels:   []string{"gemini-2.5-flash", "gemini-2.5-pro"},
	},
	{
		ID:             "kimi",
		Name:           "Kimi (月之暗面)",
		Protocol:       "openai",
		DefaultBaseURL: "https://api.moonshot.cn/v1",
		DefaultModel:   "kimi-k2-0905-preview",
		PresetModels:   []string{"kimi-k2-0905-preview", "moonshot-v1-128k", "moonshot-v1-32k"},
	},
	{
		ID:             "zhipu",
		Name:           "智谱 GLM",
		Protocol:       "openai",
		DefaultBaseURL: "https://open.bigmodel.cn/api/paas/v4",
		DefaultModel:   "glm-4-plus",
		PresetModels:   []string{"glm-4-plus", "glm-4-flash"},
	},
	{
		ID:             "qwen",
		Name:           "通义千问 (百炼)",
		Protocol:       "openai",
		DefaultBaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1",
		DefaultModel:   "qwen-plus",
		PresetModels:   []string{"qwen-max", "qwen-plus", "qwen-turbo"},
	},
	{
		ID:             "doubao",
		Name:           "豆包 (火山方舟)",
		Protocol:       "openai",
		DefaultBaseURL: "https://ark.cn-beijing.volces.com/api/v3",
		DefaultModel:   "",
		PresetModels:   []string{},
	},
	{
		ID:             "minimax",
		Name:           "MiniMax",
		Protocol:       "openai",
		DefaultBaseURL: "https://api.minimax.chat/v1",
		DefaultModel:   "MiniMax-Text-01",
		PresetModels:   []string{"MiniMax-Text-01", "abab6.5s-chat"},
	},
	{
		ID:             "groq",
		Name:           "Groq",
		Protocol:       "openai",
		DefaultBaseURL: "https://api.groq.com/openai/v1",
		DefaultModel:   "llama-3.3-70b-versatile",
		PresetModels:   []string{"llama-3.3-70b-versatile", "qwen-qwq-32b"},
	},
	{
		ID:             "ollama",
		Name:           "Ollama",
		Protocol:       "openai",
		IsLocal:        true,
		FreeNoKey:      true,
		DefaultBaseURL: "http://127.0.0.1:11434/v1",
		DefaultModel:   "",
		PresetModels:   []string{},
	},
	{
		ID:             "lmstudio",
		Name:           "LM Studio",
		Protocol:       "openai",
		IsLocal:        true,
		FreeNoKey:      true,
		DefaultBaseURL: "http://127.0.0.1:1234/v1",
		DefaultModel:   "",
		PresetModels:   []string{},
	},
	{
		ID:             "custom",
		Name:           "其他 (OpenAI 兼容)",
		Protocol:       "openai",
		DefaultBaseURL: "",
		DefaultModel:   "",
		PresetModels:   []string{},
	},
}

// FindProviderPreset 按 ID 查找内置 HTTP Provider 预设。
func FindProviderPreset(id string) (ProviderPreset, bool) {
	id = strings.TrimSpace(id)
	for _, p := range BuiltinProviderPresets {
		if p.ID == id {
			return p, true
		}
	}
	return ProviderPreset{}, false
}

// InferProviderIDFromBaseURL 根据旧版 settings.ai.baseUrl 推断匹配的预设 Provider ID。
func InferProviderIDFromBaseURL(rawURL string) string {
	u := strings.ToLower(strings.TrimSpace(rawURL))
	if u == "" {
		return "deepseek"
	}
	for _, p := range BuiltinProviderPresets {
		if p.ID == "custom" || p.DefaultBaseURL == "" {
			continue
		}
		def := strings.ToLower(strings.TrimRight(p.DefaultBaseURL, "/"))
		cur := strings.TrimRight(u, "/")
		if cur == def {
			return p.ID
		}
		if defU, err := url.Parse(def); err == nil && defU.Host != "" {
			if curU, err2 := url.Parse(cur); err2 == nil && strings.EqualFold(curU.Host, defU.Host) {
				return p.ID
			}
		}
	}
	return "custom"
}

// IsCLIAgentID 判断 providerId 是否指向本机 CLI Agent（"cli-*"）。
func IsCLIAgentID(id string) (AgentKind, bool) {
	s := strings.ToLower(strings.TrimSpace(id))
	if !strings.HasPrefix(s, "cli-") {
		return "", false
	}
	return ParseAgentKind(strings.TrimPrefix(s, "cli-"))
}

// ScenarioRoutes 按场景分配模型配置。
type ScenarioRoutes struct {
	ChatProvider  string `json:"chatProvider"`
	ChatModel     string `json:"chatModel"`
	GuideProvider string `json:"guideProvider"`
	GuideModel    string `json:"guideModel"`
	CardsProvider string `json:"cardsProvider"`
	CardsModel    string `json:"cardsModel"`
}

// StoredProviderOverride 持久化到 SQLite settings 的单个 Provider/Agent 自定义项（不含 APIKey）。
type StoredProviderOverride struct {
	BaseURL     string   `json:"baseUrl,omitempty"`
	Model       string   `json:"model,omitempty"`
	SavedModels []string `json:"savedModels,omitempty"`
}

// RoutingState 持久化到 SQLite 的统一 AI 路由状态（APIKey 独立存储，绝不混入此 JSON）。
type RoutingState struct {
	DefaultProvider string                            `json:"defaultProvider"`
	DefaultModel    string                            `json:"defaultModel"`
	CLIConcurrency  int                               `json:"cliConcurrency"`
	Scenarios       ScenarioRoutes                    `json:"scenarios"`
	Overrides       map[string]StoredProviderOverride `json:"overrides,omitempty"`
}

// DefaultRoutingState 返回初始默认路由状态。
func DefaultRoutingState() RoutingState {
	return RoutingState{
		DefaultProvider: "deepseek",
		DefaultModel:    "deepseek-chat",
		CLIConcurrency:  3,
		Overrides:       make(map[string]StoredProviderOverride),
	}
}

// ProviderStatusDTO GET /api/ai/providers 返回的单个 HTTP Provider 状态（绝不含 apiKey）。
type ProviderStatusDTO struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Protocol       string   `json:"protocol"`
	IsLocal        bool     `json:"isLocal"`
	FreeNoKey      bool     `json:"freeNoKey"`
	BaseURL        string   `json:"baseUrl"`
	DefaultBaseURL string   `json:"defaultBaseUrl"`
	Model          string   `json:"model"`
	SavedModels    []string `json:"savedModels"`
	HasKey         bool     `json:"hasKey"`
	Ready          bool     `json:"ready"`
}

// ProvidersCatalogResponse GET / PUT /api/ai/providers 响应结构。
type ProvidersCatalogResponse struct {
	DefaultProvider string              `json:"defaultProvider"`
	DefaultModel    string              `json:"defaultModel"`
	CLIConcurrency  int                 `json:"cliConcurrency"`
	Scenarios       ScenarioRoutes      `json:"scenarios"`
	Providers       []ProviderStatusDTO `json:"providers"`
}

// ResolvedTarget 场景路由解析后的最终执行目标（CLI Agent 或 HTTP Provider）。
type ResolvedTarget struct {
	ProviderID   string
	ProviderName string
	Protocol     string // "cli" | "openai" | "anthropic"
	AgentKind    AgentKind
	BaseURL      string
	Model        string
	APIKey       string // 仅内存使用，严禁序列化或打印
	FreeNoKey    bool
	IsLocal      bool
	Ready        bool
}

// Label 返回用于卡片/UI 展示的模型标签（如 "Codex · gpt-5.4" 或 "deepseek-chat"）。
func (t ResolvedTarget) Label() string {
	if t.Protocol == "cli" {
		base := t.AgentKind.DisplayName()
		m := strings.TrimSpace(t.Model)
		if m != "" && m != "default" {
			return base + " · " + m
		}
		return base
	}
	if m := strings.TrimSpace(t.Model); m != "" {
		return m
	}
	if t.ProviderName != "" {
		return t.ProviderName
	}
	return t.ProviderID
}

// NormalizeModelID 归一化特定厂商的模型 ID（例如 Google Gemini 返回 "models/gemini-2.5-flash"）。
func NormalizeModelID(providerID, baseURL, model string) string {
	m := strings.TrimSpace(model)
	if providerID == "gemini" || strings.Contains(strings.ToLower(baseURL), "generativelanguage.googleapis.com") {
		m = strings.TrimPrefix(m, "models/")
	}
	return m
}

// AnthropicEndpoint 规范化 Anthropic Messages API 地址。
func AnthropicEndpoint(baseURL string) string {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if b == "" {
		return "https://api.anthropic.com/v1/messages"
	}
	if strings.HasSuffix(b, "/messages") {
		return b
	}
	if strings.HasSuffix(b, "/v1") {
		return b + "/messages"
	}
	return b + "/v1/messages"
}

// OpenAIModelsEndpoint 规范化 OpenAI 兼容 /models 地址。
func OpenAIModelsEndpoint(baseURL string) string {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if b == "" {
		return "https://api.openai.com/v1/models"
	}
	b = strings.TrimSuffix(b, "/chat/completions")
	if strings.HasSuffix(b, "/models") {
		return b
	}
	if u, err := url.Parse(b); err == nil && (u.Path == "" || u.Path == "/") {
		return b + "/v1/models"
	}
	return b + "/models"
}

// AnthropicModelsEndpoint 规范化 Anthropic /v1/models 地址。
func AnthropicModelsEndpoint(baseURL string) string {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if b == "" {
		return "https://api.anthropic.com/v1/models"
	}
	b = strings.TrimSuffix(b, "/messages")
	if strings.HasSuffix(b, "/models") {
		return b
	}
	if strings.HasSuffix(b, "/v1") {
		return b + "/models"
	}
	return b + "/v1/models"
}

// OllamaTagsEndpoint 根据 baseUrl 推导 Ollama 原生 /api/tags 地址。
func OllamaTagsEndpoint(baseURL string) string {
	b := strings.TrimSpace(baseURL)
	if b == "" {
		b = "http://127.0.0.1:11434/v1"
	}
	u, err := url.Parse(b)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "http://127.0.0.1:11434/api/tags"
	}
	return u.Scheme + "://" + u.Host + "/api/tags"
}

// ───────────────────────── 本机端口快速在线探测（带短缓存） ─────────────────────────

type localProbeEntry struct {
	online    bool
	models    []string
	checkedAt time.Time
}

var (
	localProbeMu    sync.Mutex
	localProbeCache = make(map[string]localProbeEntry)
)

// ProbeLocalService 极速探测本机 Ollama / LM Studio 端口是否在线（180ms 超时，5 秒缓存）。
func ProbeLocalService(providerID, baseURL string, client *http.Client) (online bool, discoveredModels []string) {
	raw := strings.TrimSpace(baseURL)
	if raw == "" {
		return false, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || !isLocalBaseURL(raw) {
		return false, nil
	}
	cacheKey := providerID + "|" + raw
	localProbeMu.Lock()
	if ent, ok := localProbeCache[cacheKey]; ok && time.Since(ent.checkedAt) < 5*time.Second {
		localProbeMu.Unlock()
		return ent.online, append([]string(nil), ent.models...)
	}
	localProbeMu.Unlock()

	hostPort := u.Host
	if u.Port() == "" {
		if u.Scheme == "https" {
			hostPort = net.JoinHostPort(u.Hostname(), "443")
		} else {
			hostPort = net.JoinHostPort(u.Hostname(), "80")
		}
	}
	conn, dialErr := net.DialTimeout("tcp", hostPort, 150*time.Millisecond)
	if dialErr != nil {
		localProbeMu.Lock()
		localProbeCache[cacheKey] = localProbeEntry{online: false, checkedAt: time.Now()}
		localProbeMu.Unlock()
		return false, nil
	}
	_ = conn.Close()

	// 端口已监听，尝试在 350ms 内顺带拉取已加载模型列表
	pctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	hc := client
	if hc == nil {
		hc = &http.Client{Timeout: 350 * time.Millisecond}
	}
	models, _ := FetchHTTPProviderModels(pctx, hc, providerID, "openai", raw, "")

	localProbeMu.Lock()
	localProbeCache[cacheKey] = localProbeEntry{
		online:    true,
		models:    append([]string(nil), models...),
		checkedAt: time.Now(),
	}
	localProbeMu.Unlock()
	return true, models
}

// ClearLocalProbeCacheForTest 仅供单测重置端口探测缓存。
func ClearLocalProbeCacheForTest() {
	localProbeMu.Lock()
	localProbeCache = make(map[string]localProbeEntry)
	localProbeMu.Unlock()
}

// ───────────────────────── Provider 构建与场景路由解析 ─────────────────────────

// KeyReader 按 providerID 读取已存储的 APIKey（不存在返回 ""）。
type KeyReader func(providerID string) string

// BuildProvidersCatalog 构建 GET /api/ai/providers 完整状态快照（永不返回明文 APIKey）。
func BuildProvidersCatalog(state RoutingState, keyOf KeyReader, httpClient *http.Client) ProvidersCatalogResponse {
	if state.DefaultProvider == "" {
		state.DefaultProvider = "deepseek"
	}
	state.CLIConcurrency = clampConcurrency(state.CLIConcurrency)
	providers := make([]ProviderStatusDTO, 0, len(BuiltinProviderPresets))
	for _, preset := range BuiltinProviderPresets {
		ov := state.Overrides[preset.ID]
		baseURL := strings.TrimSpace(ov.BaseURL)
		if baseURL == "" {
			baseURL = preset.DefaultBaseURL
		}
		saved := dedupNonEmptyStrings(ov.SavedModels, preset.PresetModels)
		model := NormalizeModelID(preset.ID, baseURL, ov.Model)
		if model == "" {
			model = preset.DefaultModel
		}
		var key string
		if keyOf != nil {
			key = strings.TrimSpace(keyOf(preset.ID))
		}
		hasKey := key != ""
		isLocal := preset.IsLocal || (preset.ID == "custom" && isLocalBaseURL(baseURL))
		freeNoKey := preset.FreeNoKey || (preset.ID == "custom" && isLocal)

		var ready bool
		if preset.IsLocal && isLocalBaseURL(baseURL) {
			online, discovered := ProbeLocalService(preset.ID, baseURL, httpClient)
			if len(discovered) > 0 {
				saved = dedupNonEmptyStrings(saved, discovered)
				if model == "" {
					model = discovered[0]
				}
			}
			ready = online && model != ""
		} else {
			ready = baseURL != "" && model != "" && (hasKey || freeNoKey)
		}

		if model != "" {
			saved = dedupNonEmptyStrings([]string{model}, saved)
		}
		if saved == nil {
			saved = []string{}
		}

		providers = append(providers, ProviderStatusDTO{
			ID:             preset.ID,
			Name:           preset.Name,
			Protocol:       preset.Protocol,
			IsLocal:        isLocal,
			FreeNoKey:      freeNoKey,
			BaseURL:        baseURL,
			DefaultBaseURL: preset.DefaultBaseURL,
			Model:          model,
			SavedModels:    saved,
			HasKey:         hasKey,
			Ready:          ready,
		})
	}
	return ProvidersCatalogResponse{
		DefaultProvider: state.DefaultProvider,
		DefaultModel:    state.DefaultModel,
		CLIConcurrency:  state.CLIConcurrency,
		Scenarios:       state.Scenarios,
		Providers:       providers,
	}
}

// ResolveScenarioTarget 按「请求临时覆盖 > 场景独立配置 > 全局默认配置」优先级解析最终 AI 执行目标。
func ResolveScenarioTarget(
	ctx context.Context,
	state RoutingState,
	scenario Scenario,
	overrideProviderID string,
	overrideModel string,
	keyOf KeyReader,
	agents *AgentManager,
	httpClient *http.Client,
) ResolvedTarget {
	defProv := strings.TrimSpace(state.DefaultProvider)
	if defProv == "" {
		defProv = "deepseek"
	}
	defModel := strings.TrimSpace(state.DefaultModel)

	var scenProv, scenModel string
	switch scenario {
	case ScenarioChat:
		scenProv = strings.TrimSpace(state.Scenarios.ChatProvider)
		scenModel = strings.TrimSpace(state.Scenarios.ChatModel)
	case ScenarioGuide:
		scenProv = strings.TrimSpace(state.Scenarios.GuideProvider)
		scenModel = strings.TrimSpace(state.Scenarios.GuideModel)
	case ScenarioCards:
		scenProv = strings.TrimSpace(state.Scenarios.CardsProvider)
		scenModel = strings.TrimSpace(state.Scenarios.CardsModel)
	}

	reqProv := strings.TrimSpace(overrideProviderID)
	reqModel := strings.TrimSpace(overrideModel)

	if reqProv != "" {
		return resolveSingleTarget(ctx, state, reqProv, reqModel, keyOf, agents, httpClient)
	}

	if scenProv != "" {
		chosenModel := reqModel
		if chosenModel == "" {
			chosenModel = scenModel
		}
		target := resolveSingleTarget(ctx, state, scenProv, chosenModel, keyOf, agents, httpClient)
		if target.Ready || reqModel != "" || scenProv == defProv {
			return target
		}
		// 场景指定 Provider 未就绪（如未填 Key）时，若全局默认已就绪则自动回退全局默认
		fallback := resolveSingleTarget(ctx, state, defProv, defModel, keyOf, agents, httpClient)
		if fallback.Ready {
			return fallback
		}
		return target
	}

	chosenModel := reqModel
	if chosenModel == "" {
		chosenModel = defModel
	}
	return resolveSingleTarget(ctx, state, defProv, chosenModel, keyOf, agents, httpClient)
}

func resolveSingleTarget(
	ctx context.Context,
	state RoutingState,
	providerID string,
	modelOverride string,
	keyOf KeyReader,
	agents *AgentManager,
	httpClient *http.Client,
) ResolvedTarget {
	providerID = strings.TrimSpace(providerID)
	if kind, isCLI := IsCLIAgentID(providerID); isCLI {
		ov := state.Overrides[kind.ProviderID()]
		model := strings.TrimSpace(modelOverride)
		if model == "" {
			model = strings.TrimSpace(ov.Model)
		}
		ready := false
		if agents != nil {
			ready = agents.IsAgentReady(ctx, kind)
		}
		return ResolvedTarget{
			ProviderID:   kind.ProviderID(),
			ProviderName: kind.DisplayName(),
			Protocol:     "cli",
			AgentKind:    kind,
			Model:        model,
			FreeNoKey:    true,
			IsLocal:      true,
			Ready:        ready,
		}
	}

	preset, ok := FindProviderPreset(providerID)
	if !ok {
		// 兼容无 cli- 前缀的纯 CLI 名称（如 antigravity / claude / codex / opencode，与 HTTP ID 无冲突时）
		if kind, okKind := ParseAgentKind(providerID); okKind {
			ov := state.Overrides[kind.ProviderID()]
			model := strings.TrimSpace(modelOverride)
			if model == "" {
				model = strings.TrimSpace(ov.Model)
			}
			ready := agents != nil && agents.IsAgentReady(ctx, kind)
			return ResolvedTarget{
				ProviderID:   kind.ProviderID(),
				ProviderName: kind.DisplayName(),
				Protocol:     "cli",
				AgentKind:    kind,
				Model:        model,
				FreeNoKey:    true,
				IsLocal:      true,
				Ready:        ready,
			}
		}
		preset = ProviderPreset{
			ID:       providerID,
			Name:     providerID,
			Protocol: "openai",
		}
	}

	ov := state.Overrides[preset.ID]
	baseURL := strings.TrimSpace(ov.BaseURL)
	if baseURL == "" {
		baseURL = preset.DefaultBaseURL
	}
	model := NormalizeModelID(preset.ID, baseURL, modelOverride)
	if model == "" {
		model = NormalizeModelID(preset.ID, baseURL, ov.Model)
	}
	if model == "" {
		model = preset.DefaultModel
	}
	var key string
	if keyOf != nil {
		key = strings.TrimSpace(keyOf(preset.ID))
	}
	isLocal := preset.IsLocal || (preset.ID == "custom" && isLocalBaseURL(baseURL))
	freeNoKey := preset.FreeNoKey || (preset.ID == "custom" && isLocal)

	var ready bool
	if preset.IsLocal && isLocalBaseURL(baseURL) {
		online, discovered := ProbeLocalService(preset.ID, baseURL, httpClient)
		if model == "" && len(discovered) > 0 {
			model = discovered[0]
		}
		ready = online && model != ""
	} else {
		ready = baseURL != "" && model != "" && (key != "" || freeNoKey)
	}

	return ResolvedTarget{
		ProviderID:   preset.ID,
		ProviderName: preset.Name,
		Protocol:     preset.Protocol,
		BaseURL:      baseURL,
		Model:        model,
		APIKey:       key,
		FreeNoKey:    freeNoKey,
		IsLocal:      isLocal,
		Ready:        ready,
	}
}

// ───────────────────────── 远端 / 本机 HTTP 模型列表拉取 ─────────────────────────

// FetchHTTPProviderModels 从 Ollama (/api/tags + /v1/models)、LM Studio / OpenAI 兼容 (/models) 或 Anthropic (/v1/models) 拉取可用模型列表。
func FetchHTTPProviderModels(
	ctx context.Context,
	client *http.Client,
	providerID string,
	protocol string,
	baseURL string,
	apiKey string,
) ([]string, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	baseURL = strings.TrimSpace(baseURL)
	apiKey = strings.TrimSpace(apiKey)

	if preset, ok := FindProviderPreset(providerID); ok {
		if baseURL == "" {
			baseURL = preset.DefaultBaseURL
		}
		if protocol == "" {
			protocol = preset.Protocol
		}
	}
	if baseURL == "" {
		return nil, errors.New("请先填写 Base URL")
	}

	// 1) Ollama 优先尝试原生 /api/tags，再合并 /v1/models
	if providerID == "ollama" || strings.Contains(baseURL, ":11434") {
		var combined []string
		if tags, err := fetchOllamaTags(ctx, client, OllamaTagsEndpoint(baseURL)); err == nil {
			combined = append(combined, tags...)
		}
		if oai, err := fetchOpenAICompatModels(ctx, client, providerID, baseURL, apiKey); err == nil {
			combined = dedupNonEmptyStrings(combined, oai)
		}
		if len(combined) == 0 {
			return nil, errors.New("未能从本机 Ollama 拉取到模型（请确认 ollama serve 已启动且已执行 ollama pull 下载模型）")
		}
		return combined, nil
	}

	// 2) Anthropic /v1/models
	if protocol == "anthropic" {
		if apiKey == "" {
			return nil, errors.New("请先填写 Anthropic API Key")
		}
		models, err := fetchAnthropicModels(ctx, client, AnthropicModelsEndpoint(baseURL), apiKey)
		if err != nil {
			return nil, err
		}
		return models, nil
	}

	// 3) OpenAI 兼容 /models
	if !isLocalBaseURL(baseURL) && apiKey == "" {
		if preset, ok := FindProviderPreset(providerID); ok && !preset.FreeNoKey {
			return nil, fmt.Errorf("请先填写 %s 的 API Key", preset.Name)
		}
	}
	return fetchOpenAICompatModels(ctx, client, providerID, baseURL, apiKey)
}

func fetchOllamaTags(ctx context.Context, client *http.Client, endpoint string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	var payload struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range payload.Models {
		id := strings.TrimSpace(m.Name)
		if id == "" {
			id = strings.TrimSpace(m.Model)
		}
		if id != "" {
			out = append(out, id)
		}
	}
	return dedupNonEmptyStrings(out, nil), nil
}

func fetchAnthropicModels(ctx context.Context, client *http.Client, endpoint, apiKey string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("无效的 Anthropic Base URL")
	}
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接 Anthropic 失败：%s", redactSecret(err.Error(), apiKey))
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := extractUpstreamError(raw)
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("拉取模型列表失败：%s", redactSecret(msg, apiKey))
	}
	return parseModelListResponse("anthropic", endpoint, raw), nil
}

func fetchOpenAICompatModels(ctx context.Context, client *http.Client, providerID, baseURL, apiKey string) ([]string, error) {
	endpoint := OpenAIModelsEndpoint(baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("无效的 Base URL")
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接模型服务失败：%s", redactSecret(err.Error(), apiKey))
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := extractUpstreamError(raw)
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("拉取模型列表失败：%s", redactSecret(msg, apiKey))
	}
	models := parseModelListResponse(providerID, baseURL, raw)
	if len(models) == 0 {
		return []string{}, nil
	}
	return models, nil
}

func parseModelListResponse(providerID, baseURL string, raw []byte) []string {
	var env struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
	}
	var out []string
	if json.Unmarshal(raw, &env) == nil {
		for _, d := range env.Data {
			if id := NormalizeModelID(providerID, baseURL, d.ID); id != "" {
				out = append(out, id)
			}
		}
		for _, m := range env.Models {
			rawID := m.ID
			if rawID == "" {
				rawID = m.Name
			}
			if id := NormalizeModelID(providerID, baseURL, rawID); id != "" {
				out = append(out, id)
			}
		}
	}
	return dedupNonEmptyStrings(out, nil)
}

func dedupNonEmptyStrings(lists ...[]string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, list := range lists {
		for _, item := range list {
			t := strings.TrimSpace(item)
			if t == "" {
				continue
			}
			if _, dup := seen[t]; dup {
				continue
			}
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	if out == nil {
		return []string{}
	}
	return out
}

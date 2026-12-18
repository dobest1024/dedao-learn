package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
)

// ───── 可选混合语义向量检索（Hybrid Embedding）客户端 ─────

// EmbeddingConfig 向量检索配置（apiKey 只写不读，独立存于 ai_providers 密钥池）。
type EmbeddingConfig struct {
	Enabled    bool   `json:"enabled"`
	ProviderID string `json:"providerId"` // "ollama" | "siliconflow" | "openai" | "custom"
	BaseURL    string `json:"baseUrl"`
	Model      string `json:"model"`
}

// EmbeddingProviderPreset 内置 Embedding 服务商预设。
type EmbeddingProviderPreset struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	DefaultBaseURL string   `json:"defaultBaseUrl"`
	DefaultModel   string   `json:"defaultModel"`
	SuggestedModel []string `json:"suggestedModels"`
	NeedsKey       bool     `json:"needsKey"`
	IsLocal        bool     `json:"isLocal"`
}

// EmbeddingPresets 返回内置 Embedding 服务商。
func EmbeddingPresets() []EmbeddingProviderPreset {
	return []EmbeddingProviderPreset{
		{ID: "ollama", Name: "Ollama 本地", DefaultBaseURL: "http://127.0.0.1:11434/v1", DefaultModel: "nomic-embed-text", SuggestedModel: []string{"nomic-embed-text", "bge-m3", "mxbai-embed-large"}, IsLocal: true},
		{ID: "siliconflow", Name: "硅基流动", DefaultBaseURL: "https://api.siliconflow.cn/v1", DefaultModel: "BAAI/bge-m3", SuggestedModel: []string{"BAAI/bge-m3", "BAAI/bge-large-zh-v1.5", "netease-youdao/bce-embedding-base_v1"}, NeedsKey: true},
		{ID: "openai", Name: "OpenAI", DefaultBaseURL: "https://api.openai.com/v1", DefaultModel: "text-embedding-3-small", SuggestedModel: []string{"text-embedding-3-small", "text-embedding-3-large"}, NeedsKey: true},
		{ID: "custom", Name: "自定义（OpenAI 兼容 /embeddings）", DefaultBaseURL: "", DefaultModel: "", SuggestedModel: []string{}, NeedsKey: false},
	}
}

// EmbeddingPreset 按 id 查找预设（未知 id 归为 custom）。
func EmbeddingPreset(id string) EmbeddingProviderPreset {
	ps := EmbeddingPresets()
	if strings.TrimSpace(id) == "" {
		return ps[0] // 默认本地 Ollama
	}
	for _, p := range ps {
		if p.ID == strings.TrimSpace(id) {
			return p
		}
	}
	return ps[len(ps)-1]
}

// EmbeddingKeyPoolID 返回该 Embedding 服务商在 ai_providers 密钥池中的键（ollama/siliconflow/openai 与对话服务商共用密钥）。
func EmbeddingKeyPoolID(providerID string) string {
	switch strings.TrimSpace(providerID) {
	case "ollama", "siliconflow", "openai":
		return strings.TrimSpace(providerID)
	default:
		return "embedding-custom"
	}
}

// NormalizeEmbeddingConfig 补齐默认 provider / baseUrl / model。
func NormalizeEmbeddingConfig(c EmbeddingConfig) EmbeddingConfig {
	p := EmbeddingPreset(c.ProviderID)
	c.ProviderID = p.ID
	c.BaseURL = strings.TrimSpace(c.BaseURL)
	if c.BaseURL == "" {
		c.BaseURL = p.DefaultBaseURL
	}
	c.Model = strings.TrimSpace(c.Model)
	if c.Model == "" {
		c.Model = p.DefaultModel
	}
	return c
}

// ErrEmbeddingDisabled 未启用或未配置向量检索。
var ErrEmbeddingDisabled = errors.New("向量检索未启用")

func embeddingEndpoint(baseURL string) string {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(b, "/embeddings") {
		return b
	}
	return b + "/embeddings"
}

// Embed 调用 OpenAI 兼容 /embeddings 接口批量向量化（Ollama 走其 /v1 兼容端点），返回与 inputs 等长的 L2 归一化向量。
func (s *Service) Embed(ctx context.Context, cfg EmbeddingConfig, apiKey string, inputs []string) ([][]float32, error) {
	cfg = NormalizeEmbeddingConfig(cfg)
	if cfg.BaseURL == "" || cfg.Model == "" {
		return nil, ErrEmbeddingDisabled
	}
	if len(inputs) == 0 {
		return [][]float32{}, nil
	}
	payload, _ := json.Marshal(map[string]any{"model": cfg.Model, "input": inputs})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, embeddingEndpoint(cfg.BaseURL), bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("无效的 Embedding Base URL")
	}
	req.Header.Set("Content-Type", "application/json")
	if k := strings.TrimSpace(apiKey); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
	client := s.httpClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("Embedding 服务连接失败：%s", redactURLError(err))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if len([]rune(msg)) > 160 {
			msg = string([]rune(msg)[:160])
		}
		return nil, fmt.Errorf("Embedding 服务返回 HTTP %d：%s", resp.StatusCode, msg)
	}
	var parsed struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
		Embeddings [][]float64 `json:"embeddings"` // Ollama /api/embed 形态兼容
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, errors.New("Embedding 响应解析失败")
	}
	var raw [][]float64
	if len(parsed.Data) > 0 {
		sort.SliceStable(parsed.Data, func(i, j int) bool { return parsed.Data[i].Index < parsed.Data[j].Index })
		for _, d := range parsed.Data {
			raw = append(raw, d.Embedding)
		}
	} else {
		raw = parsed.Embeddings
	}
	if len(raw) != len(inputs) {
		return nil, fmt.Errorf("Embedding 返回条数不匹配（期望 %d，实际 %d）", len(inputs), len(raw))
	}
	out := make([][]float32, len(raw))
	for i, v := range raw {
		if len(v) == 0 {
			return nil, errors.New("Embedding 返回空向量")
		}
		out[i] = NormalizeVec(v)
	}
	return out, nil
}

// NormalizeVec L2 归一化并转 float32。
func NormalizeVec(v []float64) []float32 {
	var norm float64
	for _, x := range v {
		norm += x * x
	}
	norm = math.Sqrt(norm)
	out := make([]float32, len(v))
	if norm == 0 {
		return out
	}
	for i, x := range v {
		out[i] = float32(x / norm)
	}
	return out
}

// CosineSim 余弦相似度（已归一化向量即点积）。
func CosineSim(a, b []float32) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	if n == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := 0; i < n; i++ {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func redactURLError(err error) string {
	msg := err.Error()
	if len([]rune(msg)) > 160 {
		msg = string([]rune(msg)[:160])
	}
	return msg
}

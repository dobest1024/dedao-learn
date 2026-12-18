package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbedOpenAICompatibleAndNormalize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" || r.Header.Get("Authorization") != "Bearer k1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Model != "m" || len(body.Input) != 2 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		// 乱序返回，验证按 index 重排
		_, _ = w.Write([]byte(`{"data":[{"index":1,"embedding":[0,2]},{"index":0,"embedding":[3,4]}]}`))
	}))
	defer srv.Close()
	s := New(nil, srv.Client())
	vecs, err := s.Embed(context.Background(), EmbeddingConfig{ProviderID: "custom", BaseURL: srv.URL + "/v1", Model: "m"}, "k1", []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 2 || vecs[0][0] != float32(0.6) || vecs[0][1] != float32(0.8) || vecs[1][1] != 1 {
		t.Fatalf("unexpected vectors: %v", vecs)
	}
	if _, err := s.Embed(context.Background(), EmbeddingConfig{ProviderID: "custom", BaseURL: srv.URL + "/v1", Model: "m"}, "bad", []string{"a", "b"}); err == nil || strings.Contains(err.Error(), "bad") && strings.Contains(err.Error(), "Bearer") {
		t.Fatalf("expected sanitized auth error, got %v", err)
	}
	if c := NormalizeEmbeddingConfig(EmbeddingConfig{}); c.ProviderID != "ollama" || c.Model != "nomic-embed-text" {
		t.Fatalf("default config: %+v", c)
	}
	if c := NormalizeEmbeddingConfig(EmbeddingConfig{ProviderID: "siliconflow"}); c.Model != "BAAI/bge-m3" || !strings.Contains(c.BaseURL, "siliconflow") {
		t.Fatalf("siliconflow defaults: %+v", c)
	}
	if CosineSim([]float32{1, 0}, []float32{1, 0}) < 0.999 {
		t.Fatal("cosine")
	}
}

func TestMentalModelFallbackExtraction(t *testing.T) {
	resp := buildFallbackMentalModels(MentalModelExtractRequest{
		SourceTitle:   "经济学讲义",
		ContextText:   "机会成本是放弃的最高价值。边际效应决定价格。沉没成本不是成本。",
		ExistingNames: []string{"边际效应"},
	})
	if !resp.IsFallback || len(resp.Candidates) < 2 {
		t.Fatalf("fallback candidates: %+v", resp)
	}
	for _, c := range resp.Candidates {
		if c.Name == "边际效应" {
			t.Fatal("existing model name must be deduped")
		}
	}
	md := BuildFallbackDiagnosis("要不要换工作", []DiagnoseModel{{Name: "机会成本", Summary: "放弃的最高价值"}})
	if !strings.Contains(md, "机会成本") || !strings.Contains(md, "行动矩阵") {
		t.Fatalf("fallback diagnosis: %s", md)
	}
}

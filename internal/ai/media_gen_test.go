package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeTinyPNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 217, G: 107, B: 39, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestSanitizeSVGStripsDangerousContent(t *testing.T) {
	dirty := `<svg width="400" height="300" onload="alert(1)">
  <script>alert("xss")</script>
  <foreignObject><iframe src="javascript:alert(2)"></iframe></foreignObject>
  <rect x="0" y="0" width="400" height="300" onclick="evil()" fill="#fff"/>
  <a xlink:href="javascript:alert(3)"><text x="20" y="40">安全文本</text></a>
</svg>`

	clean := SanitizeSVG(dirty)
	lower := strings.ToLower(clean)
	for _, forbidden := range []string{"<script", "foreignobject", "<iframe", "onload=", "onclick=", "javascript:"} {
		if strings.Contains(lower, forbidden) {
			t.Fatalf("SanitizeSVG failed to strip %q: %s", forbidden, clean)
		}
	}
	if !strings.Contains(clean, `xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("expected xmlns injected: %s", clean)
	}
	if !strings.Contains(clean, "安全文本") {
		t.Fatalf("expected safe text preserved: %s", clean)
	}
}

func TestGenerateImageZeroKeySVGFallbackAndOpenAIAndGemini(t *testing.T) {
	pngBytes := makeTinyPNGBytes(t)
	b64PNG := base64.StdEncoding.EncodeToString(pngBytes)

	mockAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/images/generations":
			if r.Header.Get("Authorization") != "Bearer sk-test-openai" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"b64_json": b64PNG, "revised_prompt": "editorial diagram"},
				},
			})
		case strings.Contains(r.URL.Path, ":generateContent"):
			if r.Header.Get("x-goog-api-key") != "gem-test-key" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"candidates": []map[string]any{
					{
						"content": map[string]any{
							"parts": []map[string]any{
								{"text": "Gemini caption"},
								{"inlineData": map[string]any{"mimeType": "image/png", "data": b64PNG}},
							},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockAPI.Close()

	svc := New(nil, mockAPI.Client())
	svc.Agents().SetSearchDirsForTest([]string{t.TempDir()}, nil)
	dataDir := t.TempDir()

	// 1. 零密钥模式自动降级到出版级 SVG 概念图解
	resSVG, err := svc.GenerateImage(context.Background(), ImageGenRequest{
		Prompt:      "画出复利思维与飞轮效应的因果图解",
		Title:       "复利与飞轮",
		ContextText: "1. 每次积累都会放大下一轮产出。\n2. 长期坚持会跨越临界点。",
		AspectRatio: "16:9",
	}, ImageGenOptions{
		DataDir: dataDir,
		Config:  DefaultImageGenConfig(),
	})
	if err != nil {
		t.Fatalf("zero-key SVG fallback failed: %v", err)
	}
	if !resSVG.IsSVGFallback || resSVG.MimeType != "image/svg+xml" || !strings.HasSuffix(resSVG.FileName, ".svg") {
		t.Fatalf("unexpected SVG fallback result: %+v", resSVG)
	}
	rawSVG, err := os.ReadFile(filepath.Join(dataDir, "ai-media", "images", resSVG.FileName))
	if err != nil || !strings.Contains(string(rawSVG), "<svg") {
		t.Fatalf("expected valid SVG saved on disk, err=%v", err)
	}

	// 2. OpenAI 兼容生图（b64_json）
	resOpenAI, err := svc.GenerateImage(context.Background(), ImageGenRequest{
		Prompt:      "极简暖纸风格书桌",
		Provider:    "openai",
		AspectRatio: "3:4",
	}, ImageGenOptions{
		DataDir: dataDir,
		Config:  DefaultImageGenConfig(),
		ResolveKey: func(p string) string {
			if p == "openai" {
				return "sk-test-openai"
			}
			return ""
		},
		ResolveBaseURL: func(p string) string {
			return mockAPI.URL + "/v1"
		},
		HTTPClient: mockAPI.Client(),
	})
	if err != nil {
		t.Fatalf("openai image gen failed: %v", err)
	}
	if resOpenAI.IsSVGFallback || resOpenAI.Provider != "openai" || resOpenAI.MimeType != "image/png" {
		t.Fatalf("unexpected openai result: %+v", resOpenAI)
	}

	// 3. Gemini 原生生图
	resGem, err := svc.GenerateImage(context.Background(), ImageGenRequest{
		Prompt:   "神经网络概念插画",
		Provider: "gemini",
	}, ImageGenOptions{
		DataDir: dataDir,
		Config:  DefaultImageGenConfig(),
		ResolveKey: func(p string) string {
			if p == "gemini" {
				return "gem-test-key"
			}
			return ""
		},
		ResolveBaseURL: func(p string) string {
			return mockAPI.URL + "/v1beta"
		},
		HTTPClient: mockAPI.Client(),
	})
	if err != nil {
		t.Fatalf("gemini image gen failed: %v", err)
	}
	if resGem.IsSVGFallback || resGem.Provider != "gemini" || resGem.MimeType != "image/png" {
		t.Fatalf("unexpected gemini result: %+v", resGem)
	}
}

func TestPickDistinctStrategyDeduplicatesRecentFive(t *testing.T) {
	var history []VideoStyleRecord
	seen := make(map[string]bool)

	// 连续 5 次 auto 选择必须覆盖全部 5 种策略且互不重复
	for i := 0; i < 5; i++ {
		st := PickDistinctStrategy("auto", history)
		if seen[st] {
			t.Fatalf("iteration %d picked duplicate strategy %q within last 5: %+v", i, st, history)
		}
		seen[st] = true
		history = AppendStyleHistory(history, VideoStyleRecord{
			ID:       "j",
			Title:    "t",
			Strategy: st,
		})
	}
	if len(history) != 5 {
		t.Fatalf("expected history length 5, got %d", len(history))
	}
	// 第 6 次应选中最久未使用的那一种（即 history[4].Strategy）
	sixth := PickDistinctStrategy("auto", history)
	if sixth != history[4].Strategy {
		t.Fatalf("expected 6th auto pick to choose oldest %q, got %q", history[4].Strategy, sixth)
	}
	// 显式指定策略时直接尊重
	if got := PickDistinctStrategy("magazine", history); got != "magazine" {
		t.Fatalf("expected explicit strategy magazine, got %q", got)
	}
}

func TestVideoManagerStateMachineAndCancel(t *testing.T) {
	dataDir := t.TempDir()
	svc := New(nil, nil)
	mgr := NewVideoManager(dataDir, svc)
	mgr.SetDisableExternalToolsForTest(true)
	defer mgr.Close()

	// 1. 完整状态机跑通至 done
	var history []VideoStyleRecord
	job, err := mgr.StartJob(VideoGenRequest{
		TargetKind:  "course",
		TargetID:    "lesson-1",
		Title:       "第一性原理拆解",
		SourceTitle: "商业思维课",
		ContextText: "1. 回归基本事实。\n2. 从底层重新推演解决方案。\n3. 避免类比盲从。",
	}, VideoRunOptions{
		Config: DefaultVideoGenConfig(),
		LoadStyleHistory: func() []VideoStyleRecord {
			return history
		},
		SaveStyleHistory: func(next []VideoStyleRecord) {
			history = next
		},
	})
	if err != nil {
		t.Fatalf("StartJob: %v", err)
	}
	if job.Status != "queued" {
		t.Fatalf("expected initial status queued, got %q", job.Status)
	}

	deadline := time.Now().Add(5 * time.Second)
	var final VideoJob
	for time.Now().Before(deadline) {
		j, ok := mgr.GetJob(job.ID)
		if ok && (j.Status == "done" || j.Status == "error") {
			final = j
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if final.Status != "done" || final.Progress != 100 {
		t.Fatalf("expected job done with progress 100, got %+v", final)
	}
	if final.VideoURL == "" || final.PosterURL == "" || final.PreviewHTMLURL == "" || len(final.Scenes) < 3 {
		t.Fatalf("expected video/poster/previewHtml/scenes populated: %+v", final)
	}
	if len(history) != 1 {
		t.Fatalf("expected style history recorded, got %d", len(history))
	}

	// 2. 运行中取消与清理
	mgr.SetStageDelayForTest(200 * time.Millisecond)
	slowJob, err := mgr.StartJob(VideoGenRequest{
		TargetKind:  "ebook",
		TargetID:    "book-1",
		Title:       "慢任务测试",
		ContextText: "测试取消逻辑。",
	}, VideoRunOptions{
		Config: DefaultVideoGenConfig(),
	})
	if err != nil {
		t.Fatalf("StartJob slow: %v", err)
	}
	time.Sleep(40 * time.Millisecond)
	if !mgr.CancelOrDeleteJob(slowJob.ID) {
		t.Fatalf("expected CancelOrDeleteJob to return true")
	}
	if _, ok := mgr.GetJob(slowJob.ID); ok {
		t.Fatalf("expected cancelled job removed from manager")
	}
}

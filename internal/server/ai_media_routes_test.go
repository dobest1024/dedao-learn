package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func doJSONReq(t *testing.T, client *http.Client, method, url string, payload any) (*http.Response, []byte) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, raw
}

func TestAIMediaImageConfigWriteOnlyAndSVGFallbackRoutes(t *testing.T) {
	fb := newFakeBackend("http://127.0.0.1:0")
	srv, err := New(Config{
		DataDir:                      t.TempDir(),
		Backend:                      fb,
		AllowLoopbackUpstreamForTest: true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()
	client := ts.Client()

	const secretCustom = "sk-super-secret-custom-key-9999"
	const secretSeedream = "sk-super-secret-seedream-key-8888"

	// 1. PUT /api/ai/image/config 写入密钥（只写不读）
	resp, raw := doJSONReq(t, client, http.MethodPut, ts.URL+"/api/ai/image/config", map[string]any{
		"provider":       "custom",
		"model":          "jimeng-3.0",
		"aspectRatio":    "3:4",
		"customBaseUrl":  "https://example.invalid/v1",
		"customApiKey":   secretCustom,
		"seedreamApiKey": secretSeedream,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT image config status=%d body=%s", resp.StatusCode, raw)
	}
	if strings.Contains(string(raw), secretCustom) || strings.Contains(string(raw), secretSeedream) {
		t.Fatalf("API key leaked in PUT response: %s", raw)
	}

	// 2. GET /api/ai/image/config 仅返回 hasKey / hasCustomKey / hasSeedreamKey，绝不泄露明文
	resp, raw = doJSONReq(t, client, http.MethodGet, ts.URL+"/api/ai/image/config", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET image config status=%d body=%s", resp.StatusCode, raw)
	}
	if strings.Contains(string(raw), secretCustom) || strings.Contains(string(raw), secretSeedream) {
		t.Fatalf("API key leaked in GET response: %s", raw)
	}
	var cfgResp struct {
		OK   bool `json:"ok"`
		Data struct {
			Provider       string `json:"provider"`
			AspectRatio    string `json:"aspectRatio"`
			HasCustomKey   bool   `json:"hasCustomKey"`
			HasSeedreamKey bool   `json:"hasSeedreamKey"`
			HasKey         bool   `json:"hasKey"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &cfgResp); err != nil || !cfgResp.OK {
		t.Fatalf("decode image config: %v raw=%s", err, raw)
	}
	if !cfgResp.Data.HasCustomKey || !cfgResp.Data.HasSeedreamKey || !cfgResp.Data.HasKey {
		t.Fatalf("expected hasKey flags true, got %+v", cfgResp.Data)
	}

	// 3. 清除密钥并切回 auto，验证零密钥 SVG 概念图解兜底 + 静态文件读取 + 历史记录持久化
	_, _ = doJSONReq(t, client, http.MethodPut, ts.URL+"/api/ai/image/config", map[string]any{
		"provider":         "auto",
		"clearCustomKey":   true,
		"clearSeedreamKey": true,
	})

	resp, raw = doJSONReq(t, client, http.MethodPost, ts.URL+"/api/ai/image/generate", map[string]any{
		"prompt":      "为本讲生成一张认知框架概念图解",
		"title":       "认知升级框架",
		"contextText": "1. 建立反脆弱系统。\n2. 用小成本实验验证假设。",
		"targetKey":   "course:enid-demo-1",
		"aspectRatio": "16:9",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST image generate status=%d body=%s", resp.StatusCode, raw)
	}
	var genResp struct {
		OK   bool `json:"ok"`
		Data struct {
			ID            string `json:"id"`
			URL           string `json:"url"`
			MimeType      string `json:"mimeType"`
			IsSVGFallback bool   `json:"isSvgFallback"`
			Width         int    `json:"width"`
			Height        int    `json:"height"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &genResp); err != nil || !genResp.OK {
		t.Fatalf("decode image generate: %v raw=%s", err, raw)
	}
	if !genResp.Data.IsSVGFallback || genResp.Data.MimeType != "image/svg+xml" || genResp.Data.Width != 1280 {
		t.Fatalf("unexpected image generate data: %+v", genResp.Data)
	}

	// 读取生成的 SVG 文件
	imgResp, err := client.Get(ts.URL + genResp.Data.URL)
	if err != nil {
		t.Fatalf("GET generated image: %v", err)
	}
	imgBody, _ := io.ReadAll(imgResp.Body)
	_ = imgResp.Body.Close()
	if imgResp.StatusCode != http.StatusOK || !strings.Contains(string(imgBody), "<svg") {
		t.Fatalf("expected 200 SVG, got status=%d", imgResp.StatusCode)
	}
	if imgResp.Header.Get("Content-Security-Policy") != "sandbox" {
		t.Fatalf("expected sandbox CSP header on SVG, got %q", imgResp.Header.Get("Content-Security-Policy"))
	}

	// 历史记录列表
	resp, raw = doJSONReq(t, client, http.MethodGet, ts.URL+"/api/ai/image/list?targetKey=course:enid-demo-1", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), genResp.Data.ID) {
		t.Fatalf("expected persisted image in list, status=%d raw=%s", resp.StatusCode, raw)
	}

	// 路径穿越防护
	badResp, err := client.Get(ts.URL + "/api/ai/media/images/..%2F..%2Fetc%2Fpasswd")
	if err != nil {
		t.Fatalf("GET traversal: %v", err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest && badResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 400/404 for traversal, got %d", badResp.StatusCode)
	}
}

func TestAIMediaVideoRoutesRangePlaybackAndCancel(t *testing.T) {
	fb := newFakeBackend("http://127.0.0.1:0")
	srv, err := New(Config{
		DataDir:                      t.TempDir(),
		Backend:                      fb,
		AllowLoopbackUpstreamForTest: true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	srv.VideoManager().SetDisableExternalToolsForTest(true)
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()
	client := ts.Client()

	// 1. PUT & GET /api/ai/video/config
	resp, raw := doJSONReq(t, client, http.MethodPut, ts.URL+"/api/ai/video/config", map[string]any{
		"modelProvider":      "follow_chat",
		"aspectRatio":        "3:4",
		"durationSec":        30,
		"resolution":         "1080p",
		"fps":                30,
		"enableTts":          true,
		"showSubtitles":      true,
		"bilingualSubtitles": true,
		"secondLang":         "ja",
		"strategy":           "auto",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT video config status=%d raw=%s", resp.StatusCode, raw)
	}
	resp, raw = doJSONReq(t, client, http.MethodGet, ts.URL+"/api/ai/video/config", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"secondLang":"ja"`) {
		t.Fatalf("GET video config status=%d raw=%s", resp.StatusCode, raw)
	}

	// 2. POST /api/ai/video/generate -> 轮询 GET /api/ai/video/jobs/{id} 直到 done
	resp, raw = doJSONReq(t, client, http.MethodPost, ts.URL+"/api/ai/video/generate", map[string]any{
		"targetKind":  "course",
		"targetId":    "lesson-vid-1",
		"title":       "复杂系统的涌现规律",
		"sourceTitle": "系统科学精讲",
		"author":      "得到名师",
		"contextText": "1. 局部简单规则可以涌现全局智能。\n2. 反馈回路决定系统稳定性。",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST video generate status=%d raw=%s", resp.StatusCode, raw)
	}
	var startResp struct {
		OK   bool `json:"ok"`
		Data struct {
			JobID  string `json:"jobId"`
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &startResp); err != nil || !startResp.OK || startResp.Data.JobID == "" {
		t.Fatalf("unexpected start response: %s", raw)
	}

	var jobData struct {
		ID             string `json:"id"`
		Status         string `json:"status"`
		Progress       int    `json:"progress"`
		VideoURL       string `json:"videoUrl"`
		PosterURL      string `json:"posterUrl"`
		PreviewHTMLURL string `json:"previewHtmlUrl"`
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, jRaw := doJSONReq(t, client, http.MethodGet, ts.URL+"/api/ai/video/jobs/"+startResp.Data.JobID, nil)
		var env struct {
			OK   bool `json:"ok"`
			Data struct {
				ID             string `json:"id"`
				Status         string `json:"status"`
				Progress       int    `json:"progress"`
				VideoURL       string `json:"videoUrl"`
				PosterURL      string `json:"posterUrl"`
				PreviewHTMLURL string `json:"previewHtmlUrl"`
			} `json:"data"`
		}
		if json.Unmarshal(jRaw, &env) == nil && env.OK && (env.Data.Status == "done" || env.Data.Status == "error") {
			jobData = env.Data
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if jobData.Status != "done" || jobData.VideoURL == "" || jobData.PreviewHTMLURL == "" || jobData.PosterURL == "" {
		t.Fatalf("video job did not complete cleanly: %+v", jobData)
	}

	// 3. HTTP Range 流式播放 MP4（206 Partial Content）
	rangeReq, _ := http.NewRequest(http.MethodGet, ts.URL+jobData.VideoURL, nil)
	rangeReq.Header.Set("Range", "bytes=0-31")
	rangeResp, err := client.Do(rangeReq)
	if err != nil {
		t.Fatalf("Range GET video: %v", err)
	}
	sliceBytes, _ := io.ReadAll(rangeResp.Body)
	_ = rangeResp.Body.Close()
	if rangeResp.StatusCode != http.StatusPartialContent || len(sliceBytes) != 32 {
		t.Fatalf("expected 206 with 32 bytes, got status=%d len=%d", rangeResp.StatusCode, len(sliceBytes))
	}
	if !strings.HasPrefix(rangeResp.Header.Get("Content-Range"), "bytes 0-31/") {
		t.Fatalf("unexpected Content-Range: %q", rangeResp.Header.Get("Content-Range"))
	}

	// 4. 交互式 HTML 舞台可读
	stageResp, err := client.Get(ts.URL + jobData.PreviewHTMLURL)
	if err != nil {
		t.Fatalf("GET stage html: %v", err)
	}
	stageBody, _ := io.ReadAll(stageResp.Body)
	_ = stageResp.Body.Close()
	if stageResp.StatusCode != http.StatusOK || !strings.Contains(string(stageBody), "__sipVideoSeek") {
		t.Fatalf("expected interactive stage HTML with __sipVideoSeek, status=%d", stageResp.StatusCode)
	}

	// 5. GET /api/ai/video/list?targetKey=...
	resp, raw = doJSONReq(t, client, http.MethodGet, ts.URL+"/api/ai/video/list?targetKey=course:lesson-vid-1", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), jobData.ID) {
		t.Fatalf("expected video in list, status=%d raw=%s", resp.StatusCode, raw)
	}

	// 6. DELETE /api/ai/video/jobs/{id}
	resp, raw = doJSONReq(t, client, http.MethodDelete, ts.URL+"/api/ai/video/jobs/"+jobData.ID, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE video job status=%d raw=%s", resp.StatusCode, raw)
	}
	resp, _ = doJSONReq(t, client, http.MethodGet, ts.URL+"/api/ai/video/jobs/"+jobData.ID, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", resp.StatusCode)
	}
}

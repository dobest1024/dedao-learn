package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"dedao-learn/internal/db"
)

// drmVideoBackend 模拟 AI 学习圈等 DRM 视频课：上游重新解析后返回 Web 媒体网关的非加密 HLS。
type drmVideoBackend struct {
	*countingCacheBackend
	mu       sync.Mutex
	videoURL string
}

func (b *drmVideoBackend) Lesson(kind, enid string) (*LessonBundle, error) {
	b.bump("lesson:" + kind + ":" + enid)
	b.mu.Lock()
	vu := b.videoURL
	b.mu.Unlock()
	return &LessonBundle{
		Kind:              kind,
		Enid:              enid,
		ProductEnid:       "prod_ai_circle",
		ProductTitle:      "AI 学习圈",
		Title:             "DRM 视频讲",
		Duration:          1896,
		HasFullManuscript: true,
		Blocks:            []db.Block{{Type: "paragraph", Text: "视频课文稿"}},
		PlainText:         "视频课文稿",
		Video: &VideoMeta{
			URL:      vu,
			Caption:  "https://mediacdn.umiwi.com/ddmedia/caption/1.vtt",
			Cover:    "https://pic.example.com/cover.jpg",
			Duration: 1896,
		},
	}, nil
}

func seedPoisonedDRMLesson(t *testing.T, srv *Server, enid string) {
	t.Helper()
	if err := srv.DB().SaveLessonContent(db.ArticleRow{
		Kind:        "course",
		Enid:        enid,
		ProductEnid: "prod_ai_circle",
		Title:       "DRM 视频讲（旧缓存）",
		Duration:    1896,
		HasVideo:    true,
		PlainText:   "旧缓存文稿",
		DetailJSON:  `{"productEnid":"prod_ai_circle","hasFullManuscript":true,"cachedAuthed":true,"video":{"url":"https://mediacdn.umiwi.com/ddmedia/drm/poisoned.mp4","cover":"c.jpg","duration":1896}}`,
	}, []db.Block{{Type: "paragraph", Text: "旧缓存文稿"}}); err != nil {
		t.Fatalf("seed poisoned lesson: %v", err)
	}
}

func TestHandleLessonSelfHealsPoisonedDRMVideoCache(t *testing.T) {
	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer media.Close()

	cleanHLS := "https://mediacdn.umiwi.com/ddmedia/hls/2026_11_05/720.m3u8?auth_key=x"
	b := &drmVideoBackend{countingCacheBackend: newCountingCacheBackend(media.URL), videoURL: cleanHLS}
	srv, err := New(Config{DataDir: t.TempDir(), Backend: b, AllowLoopbackUpstreamForTest: true})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	const enid = "qzNakylrn9WVaZWa0zJ7DOop10vZwL"
	seedPoisonedDRMLesson(t, srv, enid)

	code, body, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/"+enid, nil)
	if code != http.StatusOK {
		t.Fatalf("GET lesson: %d %+v", code, body)
	}
	if got := b.hits("lesson:course:" + enid); got != 1 {
		t.Fatalf("expected poisoned DRM cache to trigger exactly 1 upstream re-fetch, got %d", got)
	}
	data := body["data"].(map[string]any)
	if data["audio"] != nil {
		t.Fatalf("video-only lesson must return audio=null, got %+v", data["audio"])
	}
	video, _ := data["video"].(map[string]any)
	src, _ := video["src"].(string)
	if !strings.HasPrefix(src, "/api/media?u=") || !strings.Contains(src, "720.m3u8") || strings.Contains(src, "ddmedia%2Fdrm") {
		t.Fatalf("expected healed HLS video src, got %+v", data["video"])
	}
	row, err := srv.DB().GetArticle("course", enid)
	if err != nil {
		t.Fatalf("GetArticle: %v", err)
	}
	if strings.Contains(row.DetailJSON, "/ddmedia/drm/") || !strings.Contains(row.DetailJSON, "720.m3u8") {
		t.Fatalf("expected SQLite detail_json healed to HLS, got %s", row.DetailJSON)
	}

	// 已自愈：再次访问 0 次上游请求
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/"+enid, nil)
	if code != http.StatusOK || b.hits("lesson:course:"+enid) != 1 {
		t.Fatalf("healed cache should not re-fetch, code=%d hits=%d", code, b.hits("lesson:course:"+enid))
	}
}

func TestHandleLessonPoisonedDRMCooldownAndNeverExposesCiphertext(t *testing.T) {
	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer media.Close()

	// 上游仍只给出 DRM 密文（例如未购/锁定），不应暴露给 <video>，且 10 分钟冷却内不重复请求
	b := &drmVideoBackend{countingCacheBackend: newCountingCacheBackend(media.URL), videoURL: "https://mediacdn.umiwi.com/ddmedia/drm/still.mp4"}
	srv, err := New(Config{DataDir: t.TempDir(), Backend: b, AllowLoopbackUpstreamForTest: true})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	const enid = "drm_locked_1"
	seedPoisonedDRMLesson(t, srv, enid)
	for i := 0; i < 3; i++ {
		code, body, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/"+enid, nil)
		if code != http.StatusOK {
			t.Fatalf("GET lesson #%d: %d %+v", i, code, body)
		}
		data := body["data"].(map[string]any)
		if data["video"] != nil || data["audio"] != nil {
			t.Fatalf("DRM ciphertext must never be exposed, got video=%+v audio=%+v", data["video"], data["audio"])
		}
	}
	if got := b.hits("lesson:course:" + enid); got != 1 {
		t.Fatalf("expected cooldown to cap upstream re-fetch at 1, got %d", got)
	}
}

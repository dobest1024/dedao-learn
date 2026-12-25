package dedao

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const testDRMMP4 = "https://mediacdn.umiwi.com/ddmedia/drm/2026_11_05/376/enc.mp4"

func drmArticleInfoHandler(w http.ResponseWriter, _ *http.Request) {
	writeEnvelope(w, 0, "", map[string]any{
		"class_enid":    "c_ai_circle",
		"class_title":   "AI 学习圈",
		"article_title": "DRM 视频讲",
		"article_info": map[string]any{
			"enid":  "qzNakylrn9WVaZWa0zJ7DOop10vZwL",
			"title": "DRM 视频讲",
			"video": []map[string]any{{
				"is_drm":      true,
				"bitrate_720": testDRMMP4,
				"vtt_caption": "https://mediacdn.umiwi.com/caption/1.vtt",
				"cover_img":   "https://pic.example.com/drm_cover.jpg",
				"duration":    1896,
			}},
			"media_base_info": []map[string]any{
				{"media_type": 2, "source_id": "vid_drm_1", "security_token": "sec_drm_1"},
			},
		},
	})
}

func TestIsDRMMediaURL(t *testing.T) {
	cases := map[string]bool{
		testDRMMP4: true,
		"  HTTPS://MEDIACDN.UMIWI.COM/DDMEDIA/DRM/x.mp4 ": true,
		"https://mediacdn.umiwi.com/ddmedia/hls/720.m3u8": false,
		"": false,
	}
	for u, want := range cases {
		if got := IsDRMMediaURL(u); got != want {
			t.Fatalf("IsDRMMediaURL(%q)=%v want %v", u, got, want)
		}
	}
}

func TestLessonDRMVideoResolvesViaWebMediaGate(t *testing.T) {
	var webHits, volcHits int32
	mux := http.NewServeMux()
	mux.HandleFunc("/pc/bauhinia/pc/article/info", drmArticleInfoHandler)
	mux.HandleFunc("/media_gate/gate/api/v1/web", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&webHits, 1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["media_id_str"] != "vid_drm_1" || body["security_token"] != "sec_drm_1" {
			t.Errorf("unexpected web gate body: %+v", body)
		}
		writeEnvelope(w, 0, "", map[string]any{
			"tracks": []map[string]any{
				{"track_type": 1, "duration": 1890, "formats": []map[string]any{
					{"type": "audio", "format": "m3u8", "url": "https://mediacdn.umiwi.com/ddmedia/hls/audio.m3u8"},
				}},
				{"track_type": 2, "duration": 1895, "formats": []map[string]any{
					{"type": "video", "format": "mp4", "resolution": 720, "tag": "高清", "url": testDRMMP4},
					{"type": "video", "format": "volc-drm-dash", "resolution": 720, "tag": "高清", "url": "https://vod.example.com/enc.mpd"},
					{"type": "video", "format": "m3u8", "resolution": 480, "tag": "标清", "url": "https://mediacdn.umiwi.com/ddmedia/hls/480.m3u8"},
					{"type": "video", "format": "m3u8", "resolution": 720, "tag": "高清", "url": "https://mediacdn.umiwi.com/ddmedia/hls/720.m3u8"},
					{"type": "video", "format": "m3u8", "resolution": 1080, "tag": "超清", "url": "https://mediacdn.umiwi.com/ddmedia/hls/1080.m3u8"},
				}},
			},
		})
	})
	mux.HandleFunc("/media_gate/gate/api/v1/volc", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&volcHits, 1)
		http.NotFound(w, r)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	cli := New(CookieOptions{GAT: "test_gat"}).SetBaseURL(ts.URL)
	lc, err := cli.Lesson(1, "qzNakylrn9WVaZWa0zJ7DOop10vZwL")
	if err != nil {
		t.Fatalf("Lesson: %v", err)
	}
	if atomic.LoadInt32(&webHits) == 0 {
		t.Fatal("expected /media_gate/gate/api/v1/web to be called for DRM video")
	}
	if atomic.LoadInt32(&volcHits) != 0 {
		t.Fatalf("volc fallback should not be used when web gate succeeds, hits=%d", volcHits)
	}
	if lc.Video == nil {
		t.Fatal("expected resolved video")
	}
	if lc.Video.URL != "https://mediacdn.umiwi.com/ddmedia/hls/720.m3u8" {
		t.Fatalf("expected 720p HLS chosen, got %q", lc.Video.URL)
	}
	if IsDRMMediaURL(lc.Video.URL) {
		t.Fatal("DRM ciphertext must never be returned")
	}
	if lc.Video.Caption != "https://mediacdn.umiwi.com/caption/1.vtt" || lc.Video.Cover != "https://pic.example.com/drm_cover.jpg" {
		t.Fatalf("caption/cover not preserved: %+v", lc.Video)
	}
	if lc.Video.Duration != 1895 {
		t.Fatalf("expected web track duration 1895, got %d", lc.Video.Duration)
	}
	if lc.Audio != nil && IsDRMMediaURL(lc.Audio.MP3PlayURL) {
		t.Fatalf("audio must not be DRM ciphertext: %+v", lc.Audio)
	}
}

func TestLessonDRMVideoFallsBackToVolcSkippingEncrypted(t *testing.T) {
	volcTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Result":{"Duration":0,"AdaptiveInfo":{"MainPlayUrl":"https://vod.example.com/adaptive.mpd","AdaptiveType":"dash"},"PlayInfoList":[
			{"Definition":"720p","Format":"dash","FileType":"evideo","MainPlayUrl":"https://vod.example.com/enc720.mpd"},
			{"Definition":"1080p","Format":"mp4","FileType":"evideo","MainPlayUrl":"https://vod.example.com/enc1080.mp4"},
			{"Definition":"480p","Format":"hls","FileType":"video","MainPlayUrl":"https://vod.example.com/plain480.m3u8"}
		]}}`))
	}))
	defer volcTS.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/pc/bauhinia/pc/article/info", drmArticleInfoHandler)
	mux.HandleFunc("/media_gate/gate/api/v1/web", func(w http.ResponseWriter, _ *http.Request) {
		// Web 网关只给出 DRM 条目：全部跳过后回落火山
		writeEnvelope(w, 0, "", map[string]any{
			"tracks": []map[string]any{{"track_type": 2, "formats": []map[string]any{
				{"type": "video", "format": "mp4", "resolution": 720, "url": testDRMMP4},
			}}},
		})
	})
	mux.HandleFunc("/media_gate/gate/api/v1/volc", func(w http.ResponseWriter, _ *http.Request) {
		playAuth := base64.StdEncoding.EncodeToString([]byte(`{"GetPlayInfoToken":"Vid=v_drm&X-Amz-SignedHeaders=host"}`))
		writeEnvelope(w, 0, "", map[string]any{
			"tracks": []map[string]any{{"duration": 1800, "formats": []map[string]any{{"volc_play_auth_token": playAuth}}}},
		})
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	cli := New(CookieOptions{GAT: "test_gat"}).SetBaseURL(ts.URL).SetVolcBaseURL(volcTS.URL)
	lc, err := cli.Lesson(1, "qzNakylrn9WVaZWa0zJ7DOop10vZwL")
	if err != nil {
		t.Fatalf("Lesson: %v", err)
	}
	if lc.Video == nil || lc.Video.URL != "https://vod.example.com/plain480.m3u8" {
		t.Fatalf("expected volc plain 480p HLS (encrypted entries skipped), got %+v", lc.Video)
	}
	if lc.Video.Caption != "https://mediacdn.umiwi.com/caption/1.vtt" || lc.Video.Duration != 1800 {
		t.Fatalf("caption/duration fallback not preserved: %+v", lc.Video)
	}
}

func TestResolveVolcVideoSkipsOnlyEncryptedEntries(t *testing.T) {
	volcTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Result":{"AdaptiveInfo":{"MainPlayUrl":"https://vod.example.com/a.mpd"},"PlayInfoList":[
			{"Definition":"720p","Format":"dash","MainPlayUrl":"https://vod.example.com/x.mpd"},
			{"Definition":"720p","FileType":"evideo","MainPlayUrl":"https://vod.example.com/y.mp4"}
		]}}`))
	}))
	defer volcTS.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/media_gate/gate/api/v1/volc", func(w http.ResponseWriter, _ *http.Request) {
		playAuth := base64.StdEncoding.EncodeToString([]byte(`{"GetPlayInfoToken":"Vid=v&X=1"}`))
		writeEnvelope(w, 0, "", map[string]any{
			"tracks": []map[string]any{{"formats": []map[string]any{{"volc_play_auth_token": playAuth}}}},
		})
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	cli := New(CookieOptions{GAT: "test_gat"}).SetBaseURL(ts.URL).SetVolcBaseURL(volcTS.URL)
	vs, err := cli.resolveVolcVideo("m", "s", "cover")
	if err != nil {
		t.Fatalf("resolveVolcVideo: %v", err)
	}
	if vs != nil && (strings.HasSuffix(vs.URL, ".mpd") || strings.HasSuffix(vs.URL, "y.mp4")) {
		t.Fatalf("encrypted/DASH entries must be skipped, got %+v", vs)
	}
}

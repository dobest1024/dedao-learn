package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.1", "1.0.0", 1},
		{"1.2.0", "1.1.9", 1},
		{"2.0.0", "1.9.9", 1},
		{"v1.0.0", "1.0.0", 0},
		{"1.0.0-mock", "1.0.0", 0},
		{"0.9.9", "1.0.0", -1},
		{"bad", "1.0.0", 0},
	}
	for _, tc := range cases {
		if got := compareSemver(tc.a, tc.b); got != tc.want {
			t.Fatalf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestHandleCheckUpdateAndCache(t *testing.T) {
	var hits int32
	manifestServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		ver := "1.1.0"
		if n >= 2 {
			ver = "1.2.0"
		}
		_, _ = w.Write([]byte(`{
			"version": "` + ver + `",
			"releasedAt": "2026-12-27",
			"assets": {
				"macos_arm64_dmg": {"url": "./downloads/DedaoSip-` + ver + `-arm64.dmg", "size": 1000, "sha256": "abc"},
				"windows_amd64_installer": {"url": "./downloads/DedaoSip-` + ver + `-windows-amd64-installer.exe", "size": 1000, "sha256": "def"}
			}
		}`))
	}))
	defer manifestServer.Close()

	t.Setenv("DEDAO_UPDATE_URL", manifestServer.URL+"/releases.json")
	srv, err := New(Config{
		Version:                      "1.0.0",
		DataDir:                      t.TempDir(),
		AllowLoopbackUpstreamForTest: true,
		DisableMCP:                   true,
	})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. 首次拉取：发现 1.1.0 更新
	code, body, _ := apiCall(t, ts.URL, http.MethodGet, "/api/update/check", nil)
	if code != http.StatusOK {
		t.Fatalf("status=%d body=%+v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["hasUpdate"] != true || data["latestVersion"] != "1.1.0" || data["currentVersion"] != "1.0.0" {
		t.Fatalf("unexpected update result: %+v", data)
	}
	dl, _ := data["downloadUrl"].(string)
	if !strings.HasPrefix(dl, manifestServer.URL+"/downloads/") {
		t.Fatalf("expected resolved absolute downloadUrl, got %q", dl)
	}

	// 2. 再次查询命中 30 分钟缓存，不再请求上游
	code, body, _ = apiCall(t, ts.URL, http.MethodGet, "/api/update/check", nil)
	if code != http.StatusOK || atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("expected cache hit, code=%d hits=%d", code, atomic.LoadInt32(&hits))
	}

	// 3. force=1 强制刷新，拿到 1.2.0
	code, body, _ = apiCall(t, ts.URL, http.MethodGet, "/api/update/check?force=1", nil)
	if code != http.StatusOK || atomic.LoadInt32(&hits) != 2 {
		t.Fatalf("expected forced refresh, code=%d hits=%d", code, atomic.LoadInt32(&hits))
	}
	data = body["data"].(map[string]any)
	if data["latestVersion"] != "1.2.0" {
		t.Fatalf("expected 1.2.0 after force refresh, got %+v", data)
	}
}

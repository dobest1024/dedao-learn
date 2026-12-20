package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dedao-learn/internal/db"
)

func newSyncTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	srv, err := New(Config{DataDir: t.TempDir(), DisableMCP: true})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	mux := http.NewServeMux()
	srv.registerSyncRoutes(mux)
	ts := httptest.NewServer(srv.withSecurity(mux))
	t.Cleanup(ts.Close)
	return srv, ts
}

func syncAPICall(t *testing.T, baseURL, method, path string, body any) (int, map[string]any, string) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, baseURL+path, reader)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	rawBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	var out map[string]any
	_ = json.Unmarshal(rawBytes, &out)
	return resp.StatusCode, out, string(rawBytes)
}

func TestSyncRoutesConfigRedactionAndPasswordLifecycle(t *testing.T) {
	_, ts := newSyncTestServer(t)

	// 1. 默认配置：关闭、无密码
	code, out, raw := syncAPICall(t, ts.URL, http.MethodGet, "/api/sync/config", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/sync/config: %d %s", code, raw)
	}
	data := out["data"].(map[string]any)
	if data["enabled"] != false || data["mode"] != "off" || data["hasPassword"] != false {
		t.Fatalf("unexpected default sync config: %+v", data)
	}
	if _, leaked := data["webdavPassword"]; leaked {
		t.Fatalf("response must never include webdavPassword field: %s", raw)
	}

	// 2. 配置 WebDAV 密码 -> 脱敏返回 hasPassword=true，响应体绝不包含明文密码
	secret := "MyTopSecret#WebDAV!2026"
	code, out, raw = syncAPICall(t, ts.URL, http.MethodPut, "/api/sync/config", map[string]any{
		"enabled":        true,
		"mode":           "webdav",
		"webdavUrl":      "https://dav.jianguoyun.com/dav/",
		"webdavUsername": "reader@example.com",
		"webdavPassword": secret,
	})
	if code != http.StatusOK {
		t.Fatalf("PUT /api/sync/config webdav: %d %s", code, raw)
	}
	if strings.Contains(raw, secret) {
		t.Fatalf("PUT /api/sync/config leaked plaintext password in response: %s", raw)
	}
	data = out["data"].(map[string]any)
	if data["hasPassword"] != true || data["mode"] != "webdav" {
		t.Fatalf("expected hasPassword=true mode=webdav, got %+v", data)
	}

	// 3. GET /api/sync/config 同样绝不返回明文密码
	code, out, raw = syncAPICall(t, ts.URL, http.MethodGet, "/api/sync/config", nil)
	if code != http.StatusOK || strings.Contains(raw, secret) {
		t.Fatalf("GET /api/sync/config leaked password or failed: %d %s", code, raw)
	}
	if out["data"].(map[string]any)["hasPassword"] != true {
		t.Fatalf("expected hasPassword=true after reload")
	}

	// 4. 留空密码更新其他字段（含前端别名 webdavUser 与局部 domains 补丁）-> 保持原密码且未传域保持 true
	code, out, raw = syncAPICall(t, ts.URL, http.MethodPut, "/api/sync/config", map[string]any{
		"webdavUser":     "reader2@example.com",
		"webdavPassword": "",
		"domains":        map[string]any{"memory": false},
	})
	if code != http.StatusOK {
		t.Fatalf("PUT keep password: %d %s", code, raw)
	}
	d4 := out["data"].(map[string]any)
	if d4["hasPassword"] != true || d4["webdavUser"] != "reader2@example.com" {
		t.Fatalf("empty password should keep original password and update webdavUser: %+v", d4)
	}
	dom4 := d4["domains"].(map[string]any)
	if dom4["memory"] != false || dom4["highlights"] != true || dom4["actions"] != true {
		t.Fatalf("partial domains patch should preserve other domains: %+v", dom4)
	}

	// 5. clearPassword=true -> 清空密码
	code, out, raw = syncAPICall(t, ts.URL, http.MethodPut, "/api/sync/config", map[string]any{
		"clearPassword": true,
	})
	if code != http.StatusOK {
		t.Fatalf("PUT clearPassword: %d %s", code, raw)
	}
	if out["data"].(map[string]any)["hasPassword"] != false {
		t.Fatalf("clearPassword=true should clear password: %+v", out)
	}

	// 6. URL 含嵌入账号密码时拒绝保存
	code, _, _ = syncAPICall(t, ts.URL, http.MethodPut, "/api/sync/config", map[string]any{
		"enabled":   true,
		"mode":      "webdav",
		"webdavUrl": "https://user:pass@dav.example.com/dav/",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 for credentials embedded in URL, got %d", code)
	}
}

func TestSyncRoutesEndToEndLocalFolderTestRunAndStatus(t *testing.T) {
	srvA, tsA := newSyncTestServer(t)
	srvB, tsB := newSyncTestServer(t)
	cloudRoot := t.TempDir()

	// 未配置时 POST /api/sync/run 返回 400
	code, _, _ := syncAPICall(t, tsA.URL, http.MethodPost, "/api/sync/run", nil)
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 when sync not configured, got %d", code)
	}

	// 配置两端使用同一本机云盘目录
	cfgPayload := map[string]any{
		"enabled":         true,
		"mode":            "local_folder",
		"localFolderPath": cloudRoot,
	}
	if code, _, raw := syncAPICall(t, tsA.URL, http.MethodPut, "/api/sync/config", cfgPayload); code != http.StatusOK {
		t.Fatalf("PUT config A: %d %s", code, raw)
	}
	if code, _, raw := syncAPICall(t, tsB.URL, http.MethodPut, "/api/sync/config", cfgPayload); code != http.StatusOK {
		t.Fatalf("PUT config B: %d %s", code, raw)
	}

	// 连通性测试
	code, out, raw := syncAPICall(t, tsA.URL, http.MethodPost, "/api/sync/test", nil)
	if code != http.StatusOK || out["data"].(map[string]any)["ok"] != true {
		t.Fatalf("POST /api/sync/test A: %d %s", code, raw)
	}

	// A 端写入一条划线和一条行动项
	hl, err := srvA.DB().CreateHighlight(db.Highlight{
		ProductEnid: "p1", LessonKind: "course", LessonEnid: "l1", Text: "路由集成测试划线",
	})
	if err != nil {
		t.Fatal(err)
	}
	act, err := srvA.DB().CreateActionItem(db.ActionItem{Text: "路由集成测试行动"})
	if err != nil {
		t.Fatal(err)
	}

	// A 端执行同步
	code, out, raw = syncAPICall(t, tsA.URL, http.MethodPost, "/api/sync/run", nil)
	if code != http.StatusOK {
		t.Fatalf("POST /api/sync/run A: %d %s", code, raw)
	}
	runData := out["data"].(map[string]any)
	if runData["status"] != "ok" || int64(runData["syncedAt"].(float64)) <= 0 {
		t.Fatalf("unexpected run response A: %+v", runData)
	}
	domains := runData["domains"].(map[string]any)
	hlDomain := domains["highlights"].(map[string]any)
	for _, k := range []string{"pulled", "pushed", "skipped", "errors"} {
		if _, ok := hlDomain[k]; !ok {
			t.Fatalf("missing field %q in domain result: %+v", k, hlDomain)
		}
	}

	// B 端执行同步并校验数据到达
	code, out, raw = syncAPICall(t, tsB.URL, http.MethodPost, "/api/sync/run", nil)
	if code != http.StatusOK {
		t.Fatalf("POST /api/sync/run B: %d %s", code, raw)
	}
	if _, err := srvB.DB().GetHighlight(hl.ID); err != nil {
		t.Fatalf("srvB missing synced highlight: %v", err)
	}
	if _, err := srvB.DB().GetActionItem(act.ID); err != nil {
		t.Fatalf("srvB missing synced action: %v", err)
	}

	// 校验 GET /api/sync/status 返回全部预期字段
	code, out, raw = syncAPICall(t, tsB.URL, http.MethodGet, "/api/sync/status", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/sync/status B: %d %s", code, raw)
	}
	st := out["data"].(map[string]any)
	for _, k := range []string{"enabled", "mode", "lastSyncAt", "lastStatus", "lastError", "running"} {
		if _, ok := st[k]; !ok {
			t.Fatalf("missing field %q in /api/sync/status: %+v", k, st)
		}
	}
	if st["enabled"] != true || st["mode"] != "local_folder" || st["lastStatus"] != "ok" || st["running"] != false {
		t.Fatalf("unexpected status B: %+v", st)
	}
}

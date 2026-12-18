package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/db"
)

func postMCP(t *testing.T, url, token string, body any) (*http.Response, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func TestMCPServerAuthAndFiveTools(t *testing.T) {
	dir := t.TempDir()
	d, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	_ = d.UpsertProduct(db.Product{Enid: "p1", Category: "bauhinia", Kind: "course", Title: "系统思维课", Author: "张三"})
	_ = d.SaveLessonContent(db.ArticleRow{
		Kind: "course", Enid: "l1", ProductEnid: "p1", Title: "第1讲：反馈回路",
		PlainText: "系统思维强调反馈回路与延迟效应，局部最优不等于全局最优。",
	}, nil)
	_, _ = d.CreateHighlight(db.Highlight{
		ProductEnid: "p1", ProductTitle: "系统思维课",
		LessonKind: "course", LessonEnid: "l1", LessonTitle: "第1讲：反馈回路",
		Text: "局部最优不等于全局最优。", Note: "架构设计也一样",
	})
	_, _ = ai.WriteMemory(dir, "# 我的阅读记忆\n关注系统架构与长期主义")

	srv, err := New(dir, d, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}

	// 验证 token 文件权限 0600
	info, err := os.Stat(filepath.Join(dir, tokenFileName))
	if err != nil {
		t.Fatalf("stat token file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected 0600 token file, got %o", perm)
	}

	st := srv.Status()
	if !st.Running || !st.HasToken || st.EndpointURL == "" {
		t.Fatalf("unexpected status: %+v", st)
	}
	tok := srv.RevealToken()
	if strings.Contains(st.TokenMasked, tok) {
		t.Fatalf("Status must mask token, never expose plaintext")
	}

	// 1. 鉴权失败返回 401
	resp, _ := postMCP(t, st.EndpointURL, "wrong-token", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong token, got %d", resp.StatusCode)
	}

	// 2. initialize & tools/list
	resp, body := postMCP(t, st.EndpointURL, tok, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("initialize status: %d", resp.StatusCode)
	}
	resMap := body["result"].(map[string]any)
	if resMap["protocolVersion"] != ProtocolVersion {
		t.Fatalf("unexpected protocolVersion: %v", resMap["protocolVersion"])
	}

	_, listBody := postMCP(t, st.EndpointURL, tok, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	tools := listBody["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 8 {
		t.Fatalf("expected 8 tools, got %d", len(tools))
	}

	// 3. 调用 5 个只读工具
	calls := []struct {
		name string
		args map[string]any
		want string
	}{
		{"search_library", map[string]any{"query": "反馈回路", "limit": 5}, "反馈回路"},
		{"get_lesson", map[string]any{"kind": "course", "enid": "l1"}, "局部最优不等于全局最优"},
		{"list_highlights", map[string]any{"query": "全局最优", "limit": 5}, "架构设计也一样"},
		{"get_connections", map[string]any{"text": "系统思维与反馈回路", "limit": 5}, "系统思维课"},
		{"get_reading_memory", map[string]any{}, "关注系统架构与长期主义"},
	}
	for i, tc := range calls {
		_, cb := postMCP(t, st.EndpointURL, tok, map[string]any{
			"jsonrpc": "2.0",
			"id":      10 + i,
			"method":  "tools/call",
			"params":  map[string]any{"name": tc.name, "arguments": tc.args},
		})
		res := cb["result"].(map[string]any)
		if res["isError"] == true {
			t.Fatalf("tool %s returned error: %v", tc.name, res)
		}
		text := res["content"].([]any)[0].(map[string]any)["text"].(string)
		if !strings.Contains(text, tc.want) {
			t.Fatalf("tool %s output missing %q: %s", tc.name, tc.want, text)
		}
	}

	// 4. Token 轮换使旧 Token 失效
	if _, err := srv.RotateToken(); err != nil {
		t.Fatal(err)
	}
	respOld, _ := postMCP(t, st.EndpointURL, tok, map[string]any{"jsonrpc": "2.0", "id": 99, "method": "ping"})
	if respOld.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old token should be rejected after rotate, got %d", respOld.StatusCode)
	}
	respNew, _ := postMCP(t, st.EndpointURL, srv.RevealToken(), map[string]any{"jsonrpc": "2.0", "id": 100, "method": "ping"})
	if respNew.StatusCode != http.StatusOK {
		t.Fatalf("new token should succeed, got %d", respNew.StatusCode)
	}

	// 5. Toggle 停止与重启
	stOff, err := srv.Toggle(false)
	if err != nil || stOff.Running || stOff.Enabled {
		t.Fatalf("expected stopped after Toggle(false): %+v err=%v", stOff, err)
	}
	stOn, err := srv.Toggle(true)
	if err != nil || !stOn.Running || !stOn.Enabled {
		t.Fatalf("expected running after Toggle(true): %+v err=%v", stOn, err)
	}
}

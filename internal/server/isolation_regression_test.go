package server

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"dedao-learn/internal/db"
)

func TestHighlightMetadataValidationAndCJKAnchor(t *testing.T) {
	s, err := New(Config{DataDir: t.TempDir(), DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// 1. 非法 anchor（EndOffset <= StartOffset）→ HTTP 400 bad_request
	rec, body := doBrainJSON(t, s, http.MethodPost, "/api/highlights", map[string]any{
		"lessonEnid": "l1",
		"text":       "示例文本",
		"anchor": map[string]any{
			"blockIndex":  0,
			"startOffset": 5,
			"endOffset":   3,
			"exact":       "示例文本",
		},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid anchor, got %d %v", rec.Code, body)
	}

	// 2. 200 个中文字符（UTF-8 为 600 字节 > 512，但 rune 数 200 <= 512）→ 必须通过！
	cjk200 := strings.Repeat("汉", 200)
	rec, body = doBrainJSON(t, s, http.MethodPost, "/api/highlights", map[string]any{
		"lessonEnid": "l1",
		"text":       "示例文本",
		"anchor": map[string]any{
			"blockIndex":  1,
			"startOffset": 0,
			"endOffset":   4,
			"exact":       "示例文本",
			"before":      cjk200,
			"after":       cjk200,
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for 200-CJK-char anchor, got %d %v", rec.Code, body)
	}
}

func TestDiscussionPointsWithBracketsAndCodeFences(t *testing.T) {
	comments := []discussionInput{
		{Content: "评论1 [12]", Reply: "作者回复1"},
		{Content: "评论2", Reply: ""},
	}
	raw := "```json\n" +
		`[{"category":"作者解答","text":"作者在引用 [12] 时提到核心框架","sources":[1,1]},{"category":"学员观点","text":"另一观点","sources":[2,2]}]` +
		"\n```\n补充说明 [99]"
	pts := discussionPoints(raw, comments)
	if len(pts) != 2 {
		t.Fatalf("expected 2 points parsed, got %+v", pts)
	}
	if len(pts[0].Sources) != 1 || pts[0].Sources[0] != 1 {
		t.Fatalf("expected deduplicated sources [1], got %+v", pts[0].Sources)
	}
	if len(pts[1].Sources) != 1 || pts[1].Sources[0] != 2 {
		t.Fatalf("expected deduplicated sources [2], got %+v", pts[1].Sources)
	}
}

func TestLegacyClaimEndpointsAndActiveUIDNoAuthedPlaceholder(t *testing.T) {
	b := &accountBackend{autoRefreshMockBackend: newAutoRefreshMockBackend()}
	dataDir := t.TempDir()
	s, err := New(Config{DataDir: dataDir, Backend: b, DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// 插入一条未归属 legacy 划线到 learn.db
	raw, err := sql.Open("sqlite", filepath.Join(dataDir, "learn.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO highlights(owner,id,lesson_enid,text,note,created_at,updated_at) VALUES('','hl_legacy_http','l1','旧数据','',1,1)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	// 未登录状态：legacy-data 返回 hasLegacy=true, canClaim=false，claim-legacy 返回 400
	doBrainJSON(t, s, http.MethodPost, "/api/auth/logout", nil)
	rec, j := doBrainJSON(t, s, http.MethodGet, "/api/account/legacy-data", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET legacy-data failed: %d %v", rec.Code, j)
	}
	dMap := j["data"].(map[string]any)
	if hasLegacy, _ := dMap["hasLegacy"].(bool); !hasLegacy {
		t.Fatalf("expected hasLegacy=true, got %v", j)
	}
	if canClaim, _ := dMap["canClaim"].(bool); canClaim {
		t.Fatalf("expected canClaim=false when logged out, got %v", j)
	}
	rec, _ = doBrainJSON(t, s, http.MethodPost, "/api/account/claim-legacy", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on claim-legacy when logged out, got %d", rec.Code)
	}

	// 登录有效账号：legacy-data 返回 canClaim=true，claim-legacy 成功并生成 0600 备份
	doBrainJSON(t, s, http.MethodPost, "/api/auth/switch", map[string]string{"uidHazy": "u_auto_refresh"})
	rec, j = doBrainJSON(t, s, http.MethodGet, "/api/account/legacy-data", nil)
	if rec.Code != http.StatusOK || !j["data"].(map[string]any)["canClaim"].(bool) {
		t.Fatalf("expected canClaim=true when logged in, got %d %v", rec.Code, j)
	}
	rec, j = doBrainJSON(t, s, http.MethodPost, "/api/account/claim-legacy", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST claim-legacy failed: %d %v", rec.Code, j)
	}
	resData := j["data"].(map[string]any)
	bp := resData["backupPath"].(string)
	info, err := os.Stat(bp)
	if err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("backup perm want 0600, got %o", info.Mode().Perm())
	}
	if got, err := s.db.GetHighlight("hl_legacy_http"); err != nil || got.Text != "旧数据" {
		t.Fatalf("claimed highlight missing: %+v err=%v", got, err)
	}

	// activeUID 在缺失 UIDHazy 时不得返回 "__authed__"
	if uid := s.activeUID(); uid == "__authed__" {
		t.Fatal("activeUID must never return __authed__")
	}
}

func TestBriefingsSortedDescAndWeeklyDigestMemoryIsolated(t *testing.T) {
	b := &accountBackend{autoRefreshMockBackend: newAutoRefreshMockBackend()}
	s, err := New(Config{DataDir: t.TempDir(), Backend: b, DisableMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// 切换账号 A，按时钟顺序生成两天简报，确认返回倒序
	doBrainJSON(t, s, http.MethodPost, "/api/auth/switch", map[string]string{"uidHazy": "u_auto_refresh"})
	day1 := time.Date(2026, 12, 10, 9, 0, 0, 0, time.Local)
	s.db.SetClock(func() time.Time { return day1 })
	doBrainJSON(t, s, http.MethodPost, "/api/today/briefings", map[string]any{})
	s.db.SetClock(func() time.Time { return day1.Add(24 * time.Hour) })
	rec, j := doBrainJSON(t, s, http.MethodPost, "/api/today/briefings", map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("briefings failed: %d %v", rec.Code, j)
	}
	list := j["data"].(map[string]any)["list"].([]any)
	if len(list) < 2 {
		t.Fatalf("expected 2 briefings, got %d", len(list))
	}
	d0 := list[0].(map[string]any)["date"].(string)
	d1 := list[1].(map[string]any)["date"].(string)
	if d0 <= d1 {
		t.Fatalf("expected briefings sorted desc, got %s then %s", d0, d1)
	}

	// 账号 A 写 MEMORY.md 并生成 weekly_digest
	doBrainJSON(t, s, http.MethodPut, "/api/ai/memory", map[string]string{"content": "AccountA-Memory"})
	if _, err := s.db.CreateHighlight(db.Highlight{LessonEnid: "l", Text: "A-HL"}); err != nil {
		t.Fatal(err)
	}
	doBrainJSON(t, s, http.MethodGet, "/api/stats/weekly-digest", nil)

	// 切换账号 B：MEMORY.md 为空且 weekly_digest 不共享 A 的缓存
	doBrainJSON(t, s, http.MethodPost, "/api/auth/switch", map[string]string{"uidHazy": "u_local"})
	_, memB := doBrainJSON(t, s, http.MethodGet, "/api/ai/memory", nil)
	if got := memB["data"].(map[string]any)["content"].(string); got != "" {
		t.Fatalf("account A MEMORY.md leaked to B: %q", got)
	}
	_, digB := doBrainJSON(t, s, http.MethodGet, "/api/stats/weekly-digest", nil)
	if hlCount := int(digB["data"].(map[string]any)["highlightsAdded"].(float64)); hlCount != 0 {
		t.Fatalf("expected B highlightsAdded=0, got %d", hlCount)
	}
}

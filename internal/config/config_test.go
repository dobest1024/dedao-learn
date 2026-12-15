package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dedao-learn/internal/dedao"
)

func TestDataDirAndSessionStore0600(t *testing.T) {
	tmpRoot := t.TempDir()
	dataDir := filepath.Join(tmpRoot, "isolated-data")
	t.Setenv(EnvDataDir, dataDir)

	gotDir := DataDir()
	if gotDir != dataDir {
		t.Fatalf("DataDir() = %q, want %q", gotDir, dataDir)
	}
	dirInfo, err := os.Stat(gotDir)
	if err != nil {
		t.Fatalf("stat DataDir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("DataDir perm = %04o, want 0700", perm)
	}

	store, err := OpenSession("")
	if err != nil {
		t.Fatalf("OpenSession: %v", err)
	}
	if store.Active() != nil {
		t.Fatalf("expected nil active account on empty store")
	}

	secretGAT := "FAKE_TEST_GAT_DO_NOT_LEAK_12345"
	acc1 := Account{
		UIDHazy: "u_first",
		Name:    "测试账号一",
		Avatar:  "https://img.example.com/1.png",
		Cookies: dedao.CookieOptions{
			GAT:       secretGAT,
			CookieStr: "GAT=" + secretGAT + "; csrfToken=FAKE_CSRF",
		},
	}
	if err := store.Upsert(acc1, true); err != nil {
		t.Fatalf("Upsert acc1: %v", err)
	}

	// 验证脱敏：fmt 格式化绝不能包含明文凭据
	formatted := fmt.Sprintf("%v | %+v | %#v", acc1, acc1, acc1.Cookies)
	if strings.Contains(formatted, secretGAT) || strings.Contains(formatted, "FAKE_CSRF") {
		t.Fatalf("redaction failed, secret appeared in formatted output")
	}

	// 验证 session.json 权限严格为 0600
	sessionPath := filepath.Join(dataDir, "session.json")
	fi, err := os.Stat(sessionPath)
	if err != nil {
		t.Fatalf("stat session.json: %v", err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("session.json perm = %04o, want 0600", perm)
	}

	acc2 := Account{
		UIDHazy: "u_second",
		Name:    "测试账号二",
		Avatar:  "https://img.example.com/2.png",
		Cookies: dedao.CookieOptions{GAT: "FAKE_GAT_2"},
	}
	if err := store.Upsert(acc2, false); err != nil {
		t.Fatalf("Upsert acc2: %v", err)
	}
	if act := store.Active(); act == nil || act.UIDHazy != "u_first" {
		t.Fatalf("active = %v, want u_first", act)
	}

	if err := store.Switch("u_second"); err != nil {
		t.Fatalf("Switch: %v", err)
	}
	if err := store.Switch("u_nonexistent"); err == nil {
		t.Fatalf("expected error switching to unknown account")
	}

	// 重新从磁盘加载验证持久化
	reloaded, err := OpenSession(dataDir)
	if err != nil {
		t.Fatalf("reopen session: %v", err)
	}
	if act := reloaded.Active(); act == nil || act.UIDHazy != "u_second" {
		t.Fatalf("reloaded active = %v, want u_second", act)
	}
	if got := len(reloaded.Accounts()); got != 2 {
		t.Fatalf("reloaded accounts len = %d, want 2", got)
	}

	// 退出当前激活账号后应自动回落到剩余账号
	if err := reloaded.Logout(""); err != nil {
		t.Fatalf("Logout active: %v", err)
	}
	if act := reloaded.Active(); act == nil || act.UIDHazy != "u_first" {
		t.Fatalf("active after logout = %v, want u_first", act)
	}
	if err := reloaded.Logout("u_first"); err != nil {
		t.Fatalf("Logout last: %v", err)
	}
	if reloaded.Active() != nil || len(reloaded.Accounts()) != 0 {
		t.Fatalf("expected empty store after logging out all accounts")
	}
}

func TestFindAndLoadLocalSessions(t *testing.T) {
	tmp := t.TempDir()
	cfgA := filepath.Join(tmp, "a", "config.json")
	cfgB := filepath.Join(tmp, "b", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfgA), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(cfgB), 0o700); err != nil {
		t.Fatal(err)
	}

	rawA := `{
		"ActiveUID": "uid_b",
		"Users": [
			{"uid_hazy": "uid_a", "name": "甲", "avatar": "a.png", "gat": "FAKE_A", "cookieStr": "GAT=FAKE_A; ISID=FAKE_ISID_A"},
			{"uid_hazy": "uid_b", "name": "乙", "avatar": "b.png", "gat": "", "cookieStr": "GAT=FAKE_B; csrfToken=FAKE_CSRF_B"}
		]
	}`
	rawB := `{
		"ActiveUID": "uid_a",
		"Users": [
			{"uid_hazy": "uid_b", "name": "乙重复", "avatar": "b2.png", "gat": "DUP"},
			{"uid_hazy": "uid_c", "name": "丙", "avatar": "c.png", "gat": "FAKE_C"}
		]
	}`
	if err := os.WriteFile(cfgA, []byte(rawA), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgB, []byte(rawB), 0o600); err != nil {
		t.Fatal(err)
	}

	origCandidates := localConfigCandidatesFunc
	localConfigCandidatesFunc = func() []string { return []string{cfgA, cfgB} }
	t.Cleanup(func() { localConfigCandidatesFunc = origCandidates })

	sessions := FindLocalSessions()
	if len(sessions) != 3 {
		t.Fatalf("FindLocalSessions len = %d, want 3", len(sessions))
	}
	// ActiveUID (uid_b) 必须排在首位，且去重
	if sessions[0].UIDHazy != "uid_b" || sessions[1].UIDHazy != "uid_a" || sessions[2].UIDHazy != "uid_c" {
		t.Fatalf("unexpected session order: %+v", sessions)
	}

	// LocalSession JSON 中绝不能含有 cookie 字段
	marshaled, err := json.Marshal(sessions)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(marshaled), "FAKE_") {
		t.Fatalf("LocalSession JSON leaked cookie content")
	}

	// 空 uidHazy 默认加载激活账号 uid_b，并自动从 cookieStr 补齐 GAT / CsrfToken
	activeCookies, err := LoadLocalSessionCookies("")
	if err != nil {
		t.Fatalf("LoadLocalSessionCookies empty: %v", err)
	}
	if activeCookies.GAT != "FAKE_B" || activeCookies.CsrfToken != "FAKE_CSRF_B" {
		t.Fatalf("unexpected active cookie fields: gat_empty=%v csrf_empty=%v", activeCookies.GAT == "", activeCookies.CsrfToken == "")
	}

	cA, err := LoadLocalSessionCookies("uid_a")
	if err != nil {
		t.Fatalf("LoadLocalSessionCookies uid_a: %v", err)
	}
	if cA.ISID != "FAKE_ISID_A" {
		t.Fatalf("expected ISID backfilled from cookieStr")
	}

	if _, err := LoadLocalSessionCookies("uid_missing"); err == nil {
		t.Fatalf("expected error for missing uid")
	}
}

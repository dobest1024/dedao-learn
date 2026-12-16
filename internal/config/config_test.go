package config

import (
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

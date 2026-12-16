package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"dedao-learn/internal/dedao"
	"dedao-learn/internal/sysutil"
)

const (
	// EnvDataDir 指定细品得到的数据目录环境变量（默认 ~/.dedao-learn）。
	EnvDataDir      = "DEDAO_LEARN_DATA_DIR"
	sessionFileName = "session.json"
)

// DataDir 返回当前数据目录（读取 DEDAO_LEARN_DATA_DIR，缺省 ~/.dedao-learn），并确保以 0700 创建。
func DataDir() string {
	dir := strings.TrimSpace(os.Getenv(EnvDataDir))
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			dir = ".dedao-learn"
		} else {
			dir = filepath.Join(home, ".dedao-learn")
		}
	}
	_ = os.MkdirAll(dir, 0o700)
	return dir
}

// Account 表示本地已保存的得到账号与 Cookie 凭据。
// 注意：String / GoString 已脱敏，永不输出明文 Cookie。
type Account struct {
	UIDHazy string              `json:"uidHazy"`
	Name    string              `json:"name"`
	Avatar  string              `json:"avatar"`
	Cookies dedao.CookieOptions `json:"cookies"`
}

// String 脱敏输出账号摘要。
func (a Account) String() string {
	return fmt.Sprintf("Account{uidHazy:%q, name:%q, cookies:%s}", a.UIDHazy, a.Name, a.Cookies.String())
}

// GoString 脱敏输出账号摘要。
func (a Account) GoString() string {
	return a.String()
}

type sessionFilePayload struct {
	ActiveUID string    `json:"activeUid"`
	Accounts  []Account `json:"accounts"`
}

// SessionStore 管理 session.json（0600 权限）中的多账号凭据与当前激活账号。
type SessionStore struct {
	mu        sync.RWMutex
	dir       string
	path      string
	activeUID string
	accounts  []Account
}

// OpenSession 打开（或初始化）指定数据目录下的 session.json。dir 为空时使用 DataDir()。
func OpenSession(dir string) (*SessionStore, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = DataDir()
	} else if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create session dir: %w", err)
	}

	s := &SessionStore{
		dir:  dir,
		path: filepath.Join(dir, sessionFileName),
	}

	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("read session file: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return s, nil
	}

	var payload sessionFilePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("parse session file: %w", err)
	}
	s.accounts = payload.Accounts
	s.activeUID = payload.ActiveUID
	if s.activeUID != "" && !s.hasUIDLocked(s.activeUID) {
		if len(s.accounts) > 0 {
			s.activeUID = s.accounts[0].UIDHazy
		} else {
			s.activeUID = ""
		}
	}
	return s, nil
}

func (s *SessionStore) hasUIDLocked(uid string) bool {
	for i := range s.accounts {
		if s.accounts[i].UIDHazy == uid {
			return true
		}
	}
	return false
}

// Active 返回当前激活账号的副本；未登录时返回 nil。
func (s *SessionStore) Active() *Account {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.activeUID == "" {
		return nil
	}
	for i := range s.accounts {
		if s.accounts[i].UIDHazy == s.activeUID {
			cp := s.accounts[i]
			return &cp
		}
	}
	return nil
}

// Accounts 返回全部已保存账号的切片副本。
func (s *SessionStore) Accounts() []Account {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Account, len(s.accounts))
	copy(out, s.accounts)
	return out
}

// Upsert 新增或更新账号，并以 0600 权限原子落盘。
func (s *SessionStore) Upsert(a Account, makeActive bool) error {
	a.UIDHazy = strings.TrimSpace(a.UIDHazy)
	if a.UIDHazy == "" {
		return errors.New("account uidHazy is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	replaced := false
	for i := range s.accounts {
		if s.accounts[i].UIDHazy == a.UIDHazy {
			s.accounts[i] = a
			replaced = true
			break
		}
	}
	if !replaced {
		s.accounts = append(s.accounts, a)
	}
	if makeActive || s.activeUID == "" {
		s.activeUID = a.UIDHazy
	}
	return s.saveLocked()
}

// Switch 切换当前激活账号。
func (s *SessionStore) Switch(uidHazy string) error {
	uidHazy = strings.TrimSpace(uidHazy)
	if uidHazy == "" {
		return errors.New("uidHazy is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.hasUIDLocked(uidHazy) {
		return fmt.Errorf("account %q not found", uidHazy)
	}
	s.activeUID = uidHazy
	return s.saveLocked()
}

// Logout 移除指定账号（uidHazy 为空时退出当前激活账号），若仍有其余账号则自动激活首个账号。
func (s *SessionStore) Logout(uidHazy string) error {
	uidHazy = strings.TrimSpace(uidHazy)

	s.mu.Lock()
	defer s.mu.Unlock()

	if uidHazy == "" {
		uidHazy = s.activeUID
	}
	if uidHazy == "" {
		return nil
	}

	next := make([]Account, 0, len(s.accounts))
	for _, acc := range s.accounts {
		if acc.UIDHazy != uidHazy {
			next = append(next, acc)
		}
	}
	s.accounts = next
	if s.activeUID == uidHazy {
		if len(s.accounts) > 0 {
			s.activeUID = s.accounts[0].UIDHazy
		} else {
			s.activeUID = ""
		}
	}
	return s.saveLocked()
}

func (s *SessionStore) saveLocked() error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("ensure session dir: %w", err)
	}

	payload := sessionFilePayload{
		ActiveUID: s.activeUID,
		Accounts:  s.accounts,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(s.dir, ".session-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp session file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp session file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp session file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp session file: %w", err)
	}
	if err := sysutil.RenameRetry(tmpPath, s.path); err != nil {
		return fmt.Errorf("rename session file: %w", err)
	}
	cleanup = false
	if err := os.Chmod(s.path, 0o600); err != nil {
		return fmt.Errorf("chmod session file: %w", err)
	}
	return nil
}

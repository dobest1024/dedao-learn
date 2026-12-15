package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"dedao-learn/internal/dedao"
)

// LocalSession 表示从本机已有 dedao-dl / dedao-gui 配置中扫描到的可导入会话摘要（不含 Cookie）。
type LocalSession struct {
	UIDHazy string `json:"uidHazy"`
	Name    string `json:"name"`
	Avatar  string `json:"avatar"`
	Source  string `json:"source"`
}

type localDedaoDLConfig struct {
	ActiveUID string           `json:"ActiveUID"`
	Users     []localDedaoUser `json:"Users"`
}

type localDedaoUser struct {
	UIDHazy string `json:"uid_hazy"`
	Name    string `json:"name"`
	Avatar  string `json:"avatar"`
	dedao.CookieOptions
}

// localConfigCandidatesFunc 允许单元测试注入自定义候选路径，绝不触碰真实本机目录。
var localConfigCandidatesFunc = defaultLocalConfigCandidates

func defaultLocalConfigCandidates() []string {
	var paths []string
	seen := make(map[string]bool)
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if seen[clean] {
			return
		}
		seen[clean] = true
		paths = append(paths, clean)
	}

	if envDir := strings.TrimSpace(os.Getenv("DEDAO_GO_CONFIG_DIR")); envDir != "" {
		add(filepath.Join(envDir, "config.json"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		add(filepath.Join(home, "tools", "dedao-dl", "config.json"))
		add(filepath.Join(home, ".config", "dedao", "config.json"))
		add(filepath.Join(home, ".config", "dedao-dl", "config.json"))
		add(filepath.Join(home, ".config", "dedao-gui", "config.json"))
	}
	add(filepath.Join("example", "dedao-dl", "config.json"))
	if wd, err := os.Getwd(); err == nil && wd != "" {
		for dir := wd; ; {
			cand := filepath.Join(dir, "example", "dedao-dl", "config.json")
			if _, statErr := os.Stat(cand); statErr == nil {
				add(cand)
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return paths
}

// FindLocalSessions 只读扫描本机 dedao-dl 配置文件，返回去重后的会话摘要（当前激活账号排在首位，不含任何凭据）。
func FindLocalSessions() []LocalSession {
	return findLocalSessionsFrom(localConfigCandidatesFunc())
}

func findLocalSessionsFrom(paths []string) []LocalSession {
	out := make([]LocalSession, 0)
	seenUID := make(map[string]bool)

	for _, p := range paths {
		cfg, err := readLocalDedaoConfig(p)
		if err != nil || len(cfg.Users) == 0 {
			continue
		}
		source := displaySourcePath(p)

		// 优先放入该配置中的当前激活账号，方便冒烟测试与一键导入默认首项即为激活会话
		if cfg.ActiveUID != "" {
			for _, u := range cfg.Users {
				if u.UIDHazy == cfg.ActiveUID && !u.CookieOptions.IsEmpty() && !seenUID[u.UIDHazy] {
					seenUID[u.UIDHazy] = true
					out = append(out, LocalSession{
						UIDHazy: u.UIDHazy,
						Name:    u.Name,
						Avatar:  u.Avatar,
						Source:  source,
					})
				}
			}
		}

		for _, u := range cfg.Users {
			uid := strings.TrimSpace(u.UIDHazy)
			if uid == "" || seenUID[uid] || u.CookieOptions.IsEmpty() {
				continue
			}
			seenUID[uid] = true
			out = append(out, LocalSession{
				UIDHazy: uid,
				Name:    u.Name,
				Avatar:  u.Avatar,
				Source:  source,
			})
		}
	}
	return out
}

// LoadLocalSessionCookies 只读读取本机指定 uidHazy 的会话 CookieOptions。
// 当 uidHazy 为空时，自动加载首个含 ActiveUID 的激活账号（或首个有效账号）。
func LoadLocalSessionCookies(uidHazy string) (dedao.CookieOptions, error) {
	return loadLocalSessionCookiesFrom(localConfigCandidatesFunc(), uidHazy)
}

func loadLocalSessionCookiesFrom(paths []string, uidHazy string) (dedao.CookieOptions, error) {
	uidHazy = strings.TrimSpace(uidHazy)
	var fallback *dedao.CookieOptions

	for _, p := range paths {
		cfg, err := readLocalDedaoConfig(p)
		if err != nil || len(cfg.Users) == 0 {
			continue
		}

		if uidHazy == "" {
			if cfg.ActiveUID != "" {
				for _, u := range cfg.Users {
					if u.UIDHazy == cfg.ActiveUID && !u.CookieOptions.IsEmpty() {
						return normalizeImportedCookies(u.CookieOptions), nil
					}
				}
			}
			for _, u := range cfg.Users {
				if strings.TrimSpace(u.UIDHazy) != "" && !u.CookieOptions.IsEmpty() {
					if fallback == nil {
						cp := normalizeImportedCookies(u.CookieOptions)
						fallback = &cp
					}
					break
				}
			}
			continue
		}

		for _, u := range cfg.Users {
			if u.UIDHazy == uidHazy && !u.CookieOptions.IsEmpty() {
				return normalizeImportedCookies(u.CookieOptions), nil
			}
		}
	}

	if uidHazy == "" && fallback != nil {
		return *fallback, nil
	}
	if uidHazy == "" {
		return dedao.CookieOptions{}, errors.New("no active local dedao session found")
	}
	return dedao.CookieOptions{}, fmt.Errorf("local dedao session %q not found", uidHazy)
}

func normalizeImportedCookies(c dedao.CookieOptions) dedao.CookieOptions {
	if c.CookieStr == "" {
		return c
	}
	parsed := dedao.ParseCookieString(c.CookieStr)
	if c.GAT == "" {
		c.GAT = parsed.GAT
	}
	if c.ISID == "" {
		c.ISID = parsed.ISID
	}
	if c.Iget == "" {
		c.Iget = parsed.Iget
	}
	if c.Token == "" {
		c.Token = parsed.Token
	}
	if c.CsrfToken == "" {
		c.CsrfToken = parsed.CsrfToken
	}
	if c.GuardDeviceID == "" {
		c.GuardDeviceID = parsed.GuardDeviceID
	}
	if c.SID == "" {
		c.SID = parsed.SID
	}
	if c.AcwTc == "" {
		c.AcwTc = parsed.AcwTc
	}
	if c.AliyungfTc == "" {
		c.AliyungfTc = parsed.AliyungfTc
	}
	return c
}

func readLocalDedaoConfig(path string) (*localDedaoDLConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg localDedaoDLConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func displaySourcePath(path string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		rel, relErr := filepath.Rel(home, path)
		if relErr == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(filepath.Join("~", rel))
		}
	}
	return filepath.ToSlash(path)
}

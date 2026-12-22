package ai

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	memoryFileName = "MEMORY.md"
	maxMemoryBytes = 64 * 1024
)

// DefaultMemoryTemplate 默认阅读记忆模板，帮助用户快速写下个人学习背景与偏好。
const DefaultMemoryTemplate = `# 我的阅读记忆（MEMORY.md）

> 这里的内容会自动注入到「细品得到」的伴读对话、导读、知识卡片、问书房、考考我与每周复盘中。

## 我是谁 / 职业背景
- 例如：软件工程师 / 产品经理 / 创业者，关注系统架构与商业逻辑。

## 当前重点课题
- 例如：AI 时代的工作流升级、组织管理、财务与投资底层逻辑。

## 回答与拆解偏好
- 先给结论与底层模型，再举贴近软件工程或日常生活的类比。
- 避免空泛鸡汤，优先给出本周就能落地的具体动作。
`

// MemoryDoc GET/PUT /api/ai/memory 返回结构。
type MemoryDoc struct {
	Content         string `json:"content"`
	UpdatedAt       int64  `json:"updatedAt"`
	DefaultTemplate string `json:"defaultTemplate"`
}

var (
	memoryScopeMu        sync.RWMutex
	memoryScopeProviders = map[string]func() (string, error){}
)

func memoryScopeKey(dataDir string) string {
	trimmed := strings.TrimSpace(dataDir)
	if trimmed == "" {
		return ""
	}
	return filepath.Clean(trimmed)
}

// RegisterMemoryScopeProvider 为某个 dataDir 注册当前账号作用域读取器（用于多账号隔离 MEMORY.md）。
func RegisterMemoryScopeProvider(dataDir string, fn func() (string, error)) {
	key := memoryScopeKey(dataDir)
	if key == "" {
		return
	}
	memoryScopeMu.Lock()
	defer memoryScopeMu.Unlock()
	if fn == nil {
		delete(memoryScopeProviders, key)
	} else {
		memoryScopeProviders[key] = fn
	}
}

// UnregisterMemoryScopeProvider 注销 dataDir 对应的作用域读取器。
func UnregisterMemoryScopeProvider(dataDir string) {
	key := memoryScopeKey(dataDir)
	if key == "" {
		return
	}
	memoryScopeMu.Lock()
	defer memoryScopeMu.Unlock()
	delete(memoryScopeProviders, key)
}

func resolveMemoryScope(dataDir string) string {
	key := memoryScopeKey(dataDir)
	if key == "" {
		return ""
	}
	memoryScopeMu.RLock()
	fn := memoryScopeProviders[key]
	memoryScopeMu.RUnlock()
	if fn == nil {
		return ""
	}
	scope, err := fn()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(scope)
}

// MemoryPathForScope 返回指定作用域对应的 MEMORY.md 路径。
// scope 为空时返回 <dataDir>/MEMORY.md（兼容旧版及单测）；非空时按 sha256(scope)[:16] 分片。
func MemoryPathForScope(dataDir, scope string) string {
	base := strings.TrimSpace(dataDir)
	scope = strings.TrimSpace(scope)
	if scope == "" {
		return filepath.Join(base, memoryFileName)
	}
	sum := sha256.Sum256([]byte(scope))
	return filepath.Join(base, "memory", "MEMORY-"+hex.EncodeToString(sum[:])[:16]+".md")
}

func memoryFilePath(dataDir string) string {
	return MemoryPathForScope(dataDir, resolveMemoryScope(dataDir))
}

// ReadMemory 读取当前作用域对应的阅读记忆文件。文件不存在时返回空内容与默认模板。
func ReadMemory(dataDir string) (MemoryDoc, error) {
	return ReadMemoryForScope(dataDir, resolveMemoryScope(dataDir))
}

// ReadMemoryForScope 读取指定作用域对应的阅读记忆文件。
func ReadMemoryForScope(dataDir, scope string) (MemoryDoc, error) {
	doc := MemoryDoc{
		Content:         "",
		UpdatedAt:       0,
		DefaultTemplate: DefaultMemoryTemplate,
	}
	if strings.TrimSpace(dataDir) == "" {
		return doc, nil
	}
	p := MemoryPathForScope(dataDir, scope)
	info, err := os.Stat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return doc, nil
		}
		return doc, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return doc, err
	}
	doc.Content = string(raw)
	doc.UpdatedAt = info.ModTime().Unix()
	return doc, nil
}

// WriteMemory 保存当前作用域对应的阅读记忆文件（0600 权限）。
func WriteMemory(dataDir, content string) (MemoryDoc, error) {
	return WriteMemoryForScope(dataDir, resolveMemoryScope(dataDir), content)
}

// WriteMemoryForScope 保存指定作用域对应的阅读记忆文件（0600 权限）。
func WriteMemoryForScope(dataDir, scope, content string) (MemoryDoc, error) {
	if strings.TrimSpace(dataDir) == "" {
		return MemoryDoc{}, errors.New("dataDir 不能为空")
	}
	if len(content) > maxMemoryBytes {
		return MemoryDoc{}, errors.New("MEMORY.md 内容过大（上限 64KB）")
	}
	p := MemoryPathForScope(dataDir, scope)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return MemoryDoc{}, err
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		return MemoryDoc{}, err
	}
	now := time.Now().Unix()
	if info, err := os.Stat(p); err == nil {
		now = info.ModTime().Unix()
	}
	return MemoryDoc{
		Content:         content,
		UpdatedAt:       now,
		DefaultTemplate: DefaultMemoryTemplate,
	}, nil
}

// ReadMemoryPrompt 读取非空 MEMORY.md 并格式化为可追加至 System Prompt 的段落。
func ReadMemoryPrompt(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		return ""
	}
	raw, err := os.ReadFile(memoryFilePath(dataDir))
	if err != nil {
		return ""
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return ""
	}
	body := TruncateRunes(trimmed, 2400)
	return "\n\n【用户个人阅读记忆（MEMORY.md）】\n" + body + "\n（请结合上述用户背景、当前课题与表达偏好定制回复，不要机械复述此记忆本身。）\n"
}

// InjectMemoryPrompt 将用户非空 MEMORY.md 注入到任意 System Prompt 末尾。
func InjectMemoryPrompt(systemPrompt, dataDir string) string {
	mem := ReadMemoryPrompt(dataDir)
	if mem == "" {
		return systemPrompt
	}
	return strings.TrimRight(systemPrompt, "\n") + mem
}

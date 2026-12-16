package ai

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func memoryFilePath(dataDir string) string {
	return filepath.Join(strings.TrimSpace(dataDir), memoryFileName)
}

// ReadMemory 读取 <dataDir>/MEMORY.md。文件不存在时返回空内容与默认模板。
func ReadMemory(dataDir string) (MemoryDoc, error) {
	doc := MemoryDoc{
		Content:         "",
		UpdatedAt:       0,
		DefaultTemplate: DefaultMemoryTemplate,
	}
	if strings.TrimSpace(dataDir) == "" {
		return doc, nil
	}
	p := memoryFilePath(dataDir)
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

// WriteMemory 保存 <dataDir>/MEMORY.md（0600 权限）。
func WriteMemory(dataDir, content string) (MemoryDoc, error) {
	if strings.TrimSpace(dataDir) == "" {
		return MemoryDoc{}, errors.New("dataDir 不能为空")
	}
	if len(content) > maxMemoryBytes {
		return MemoryDoc{}, errors.New("MEMORY.md 内容过大（上限 64KB）")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return MemoryDoc{}, err
	}
	p := memoryFilePath(dataDir)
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

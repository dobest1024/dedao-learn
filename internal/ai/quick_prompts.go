package ai

import (
	"fmt"
	"strings"
)

// QuickPrompt 自定义 AI 快捷指令（Slash Command）。
type QuickPrompt struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Slash    string `json:"slash"`
	Category string `json:"category"`
	Scope    string `json:"scope"` // "all" | "course" | "odob" | "ebook"
	Body     string `json:"body"`
	Builtin  bool   `json:"builtin"`
}

// DefaultQuickPrompts 返回 6 条内置高质量学习快捷指令。
func DefaultQuickPrompts() []QuickPrompt {
	return []QuickPrompt{
		{
			ID:       "builtin_flaws",
			Title:    "找论证漏洞",
			Slash:    "/找漏洞",
			Category: "批判思维",
			Scope:    "all",
			Body:     "请用批判性思维审视本篇内容：1）找出 2~3 个最关键的隐含假设或论证跳跃；2）指出哪些结论存在幸存者偏差、样本局限或边界条件；3）在什么真实场景下这个观点会失效？",
			Builtin:  true,
		},
		{
			ID:       "builtin_action",
			Title:    "本周行动清单",
			Slash:    "/行动化",
			Category: "落地实践",
			Scope:    "all",
			Body:     "请把本篇核心思想转化为 3 条本周内就能立刻执行的具体行动清单。每条行动包含：【触发场景】+【15 分钟内可启动的最小动作】+【可观察的验证标准】。",
			Builtin:  true,
		},
		{
			ID:       "builtin_analogy",
			Title:    "通俗类比拆解",
			Slash:    "/类比",
			Category: "迁移理解",
			Scope:    "all",
			Body:     "请把本篇最核心或最抽象的概念，分别用「软件工程系统设计」和「日常生活经验」各做一个通俗类比，并指出类比的准确之处与边界。",
			Builtin:  true,
		},
		{
			ID:       "builtin_feynman",
			Title:    "费曼学习检验",
			Slash:    "/费曼",
			Category: "深度内化",
			Scope:    "all",
			Body:     "请用费曼学习法帮我检验是否真正理解本篇内容：先向我提出 2 个直击底层因果、无法靠死记硬背回答的问题，等我回答后再逐一指出盲区并给出一句能讲给外行听懂的大白话总结。",
			Builtin:  true,
		},
		{
			ID:       "builtin_distill",
			Title:    "300 字精炼底层逻辑",
			Slash:    "/精炼",
			Category: "结构提炼",
			Scope:    "all",
			Body:     "请在 300 字以内提炼本篇的【核心结论】、【底层逻辑链条（A→B→C）】以及【最值得记住的 1 个反常识洞察】，力求惜字如金、直击本质。",
			Builtin:  true,
		},
		{
			ID:       "builtin_counter",
			Title:    "反方最强辩驳",
			Slash:    "/反方",
			Category: "多维视角",
			Scope:    "all",
			Body:     "请站在最理性的反方立场，用钢铁侠论证（Steelman）的方式对本篇核心观点提出最有力的 2~3 条反驳，并给出双方的核心分歧点与更平衡的综合判断。",
			Builtin:  true,
		},
	}
}

// NormalizeQuickPrompts 校验并规范化自定义快捷指令列表。
func NormalizeQuickPrompts(items []QuickPrompt) []QuickPrompt {
	out := make([]QuickPrompt, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for i, it := range items {
		title := strings.TrimSpace(it.Title)
		body := strings.TrimSpace(it.Body)
		if title == "" || body == "" {
			continue
		}
		id := strings.TrimSpace(it.ID)
		if id == "" {
			id = fmt.Sprintf("custom_%d", i+1)
		}
		if _, dup := seen[id]; dup {
			id = fmt.Sprintf("%s_%d", id, i+1)
		}
		seen[id] = struct{}{}

		slash := strings.TrimSpace(it.Slash)
		if slash == "" {
			slash = "/" + title
		} else if !strings.HasPrefix(slash, "/") {
			slash = "/" + slash
		}
		cat := strings.TrimSpace(it.Category)
		if cat == "" {
			cat = "自定义"
		}
		scope := strings.TrimSpace(it.Scope)
		switch scope {
		case "all", "course", "odob", "ebook":
		default:
			scope = "all"
		}
		out = append(out, QuickPrompt{
			ID:       id,
			Title:    title,
			Slash:    slash,
			Category: cat,
			Scope:    scope,
			Body:     body,
			Builtin:  it.Builtin,
		})
	}
	return out
}

package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// MinMergeNoteItems 合并笔记最少条目数。
	MinMergeNoteItems = 1
	// MaxMergeNoteItems 合并笔记最多条目数。
	MaxMergeNoteItems = 20
)

// MergeNoteItem 单条待整合的问答或笔记片段。
type MergeNoteItem struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// MergeNotesInput 多条问答整合为结构化学习笔记的输入。
type MergeNotesInput struct {
	Title       string          `json:"title"`
	SourceTitle string          `json:"sourceTitle"`
	Items       []MergeNoteItem `json:"items"`
}

// MergeNotesResult 合并笔记结果。
type MergeNotesResult struct {
	Markdown   string `json:"markdown"`
	IsFallback bool   `json:"isFallback"`
}

// MergeNotes 将 1..20 条伴读问答整合为「核心结论 · 关键论据 · 行动启发」结构化 Markdown 笔记。
// 当无可用 AI 目标或模型调用失败时，优雅降级返回本地拼接的结构化 Markdown（isFallback: true）。
func (s *Service) MergeNotes(ctx context.Context, target ResolvedTarget, in MergeNotesInput) (MergeNotesResult, error) {
	if len(in.Items) < MinMergeNoteItems || len(in.Items) > MaxMergeNoteItems {
		return MergeNotesResult{}, fmt.Errorf("待整合条目数需在 %d~%d 条之间", MinMergeNoteItems, MaxMergeNoteItems)
	}
	cleaned := make([]MergeNoteItem, 0, len(in.Items))
	for _, it := range in.Items {
		q := strings.TrimSpace(it.Question)
		a := strings.TrimSpace(StripThinkTags(it.Answer))
		if q == "" && a == "" {
			continue
		}
		cleaned = append(cleaned, MergeNoteItem{Question: q, Answer: a})
	}
	if len(cleaned) == 0 {
		return MergeNotesResult{}, errors.New("待整合条目内容不能为空")
	}

	if s.validateTargetReady(ctx, target) != nil {
		return MergeNotesResult{
			Markdown:   buildFallbackMergedNotes(in.Title, in.SourceTitle, cleaned),
			IsFallback: true,
		}, nil
	}

	timeout := 60 * time.Second
	if target.Protocol == "cli" {
		timeout = 120 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sys := InjectMemoryPrompt(
		"你是「细品得到」的深度学习笔记整理助手。请将用户提供的多条伴读问答去重、提炼、重组为一份简洁通透、便于长期复习的中文 Markdown 笔记，严格包含以下三个小节：\n"+
			"### 核心结论\n（2~4 条凝练观点，直击本质）\n\n"+
			"### 关键论据\n（按逻辑脉络汇总原问答中的支撑论据、案例与概念对照）\n\n"+
			"### 行动启发\n（2~3 条可落地到工作、生活或下次阅读的具体行动建议）\n"+
			"不要输出 <think> 标签或多余寒暄。",
		s.dataDir,
	)

	var ub strings.Builder
	if t := strings.TrimSpace(in.SourceTitle); t != "" {
		ub.WriteString("来源：《" + t + "》\n")
	}
	if t := strings.TrimSpace(in.Title); t != "" {
		ub.WriteString("主题：" + t + "\n")
	}
	ub.WriteString("\n【待整合的问答记录】\n")
	for i, it := range cleaned {
		ub.WriteString(fmt.Sprintf("%d. ", i+1))
		if it.Question != "" {
			ub.WriteString("问：" + TruncateRunes(it.Question, 300) + "\n")
		}
		if it.Answer != "" {
			ub.WriteString("答：" + TruncateRunes(it.Answer, 1200) + "\n")
		}
		ub.WriteString("\n")
	}
	ub.WriteString("请直接输出整理后的中文 Markdown 笔记。")

	raw, err := s.StreamTarget(runCtx, target, sys, []Message{{Role: "user", Content: ub.String()}}, false, nil)
	if err != nil {
		return MergeNotesResult{
			Markdown:   buildFallbackMergedNotes(in.Title, in.SourceTitle, cleaned),
			IsFallback: true,
		}, nil
	}
	md := strings.TrimSpace(StripThinkTags(raw))
	if md == "" {
		return MergeNotesResult{
			Markdown:   buildFallbackMergedNotes(in.Title, in.SourceTitle, cleaned),
			IsFallback: true,
		}, nil
	}
	return MergeNotesResult{
		Markdown:   md,
		IsFallback: false,
	}, nil
}

func buildFallbackMergedNotes(title, sourceTitle string, items []MergeNoteItem) string {
	var b strings.Builder
	header := strings.TrimSpace(title)
	if header == "" {
		header = strings.TrimSpace(sourceTitle)
	}
	if header != "" {
		b.WriteString("## " + header + " · 学习笔记\n\n")
	}
	if src := strings.TrimSpace(sourceTitle); src != "" && src != header {
		b.WriteString("> 来源：《" + src + "》\n\n")
	}

	b.WriteString("### 核心结论\n\n")
	for i, it := range items {
		summary := firstMeaningfulLine(it.Answer)
		if summary == "" {
			summary = it.Question
		}
		if it.Question != "" && summary != it.Question {
			b.WriteString(fmt.Sprintf("- **%s**：%s\n", TruncateRunes(collapseInlineSpaces(it.Question), 60), TruncateRunes(summary, 140)))
		} else {
			b.WriteString(fmt.Sprintf("- %d. %s\n", i+1, TruncateRunes(summary, 160)))
		}
		if i >= 4 {
			break
		}
	}

	b.WriteString("\n### 关键论据\n\n")
	for i, it := range items {
		if it.Question != "" {
			b.WriteString(fmt.Sprintf("**%d. %s**\n\n", i+1, it.Question))
		} else {
			b.WriteString(fmt.Sprintf("**%d. 笔记摘录**\n\n", i+1))
		}
		if it.Answer != "" {
			b.WriteString(it.Answer + "\n\n")
		}
	}

	b.WriteString("### 行动启发\n\n")
	b.WriteString("- 结合当前工作或阅读场景，挑出上面最打动你的一条结论，本周做一次小规模验证。\n")
	b.WriteString("- 在下次回顾时，用自己的话复述「核心结论」，检查是否仍有盲区。\n")
	return strings.TrimSpace(b.String())
}

func firstMeaningfulLine(s string) string {
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		t = strings.TrimLeft(t, "#>-*• \t")
		if t != "" {
			return t
		}
	}
	return ""
}

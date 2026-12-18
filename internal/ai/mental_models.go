package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// ───── 个人思维模型库：AI 抽取 + 决策诊断 Prompt ─────

// MentalModelCandidate AI 抽取的思维模型候选。
type MentalModelCandidate struct {
	Name       string `json:"name"`
	Category   string `json:"category"`
	Summary    string `json:"summary"`
	Boundaries string `json:"boundaries"`
	Pitfalls   string `json:"pitfalls"`
	MyCases    string `json:"myCases"`
}

// MentalModelExtractRequest 抽取请求。
type MentalModelExtractRequest struct {
	SourceTitle   string
	Title         string
	Author        string
	ContextText   string
	ExistingNames []string
}

// MentalModelExtractResponse 抽取响应。
type MentalModelExtractResponse struct {
	Candidates []MentalModelCandidate `json:"candidates"`
	IsFallback bool                   `json:"isFallback"`
	ModelLabel string                 `json:"modelLabel,omitempty"`
}

// ExtractMentalModels 从课程文稿 / 电子书章节 / 划线中抽取 2–5 个去重思维模型候选；无可用模型时本地划重点兜底。
func (s *Service) ExtractMentalModels(ctx context.Context, target ResolvedTarget, req MentalModelExtractRequest) (MentalModelExtractResponse, error) {
	material := strings.TrimSpace(TruncateRunes(req.ContextText, 8000))
	if material == "" {
		return MentalModelExtractResponse{Candidates: []MentalModelCandidate{}, IsFallback: true}, nil
	}
	if s.validateTargetReady(ctx, target) != nil {
		return buildFallbackMentalModels(req), nil
	}
	timeout := 75 * time.Second
	if target.Protocol == "cli" {
		timeout = 150 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sys := InjectMemoryPrompt(
		"你是「细品得到」的思维模型提炼师。请从给定的课程/书籍原文中，提炼 2~5 个真正可迁移、可复用的思维模型（不是知识点罗列）。\n"+
			"每个模型须包含：name（4~12 字的模型名）、category（如 决策/经济学/心理学/管理/投资/学习/系统思维）、summary（一句话核心定义+机制，60 字内）、"+
			"boundaries（适用边界与前提）、pitfalls（常见误用与反例）、myCases（可留空或给出一个贴近读者生活工作的应用示例）。\n"+
			"严格输出纯 JSON 对象（禁止 markdown 代码块与额外文字）：\n"+
			`{"candidates":[{"name":"","category":"","summary":"","boundaries":"","pitfalls":"","myCases":""}]}`,
		s.dataDir,
	)
	var ub strings.Builder
	if req.SourceTitle != "" {
		ub.WriteString("来源：《" + req.SourceTitle + "》")
		if req.Author != "" {
			ub.WriteString("（" + req.Author + "）")
		}
		ub.WriteString("\n")
	}
	if req.Title != "" {
		ub.WriteString("标题：" + req.Title + "\n")
	}
	if len(req.ExistingNames) > 0 {
		names := req.ExistingNames
		if len(names) > 60 {
			names = names[:60]
		}
		ub.WriteString("\n【用户模型库已有（请避免重复，可提炼不同角度）】" + strings.Join(names, "、") + "\n")
	}
	ub.WriteString("\n【原文】\n" + material + "\n\n请输出纯 JSON。")

	raw, err := s.StreamTarget(runCtx, target, sys, []Message{{Role: "user", Content: ub.String()}}, target.Protocol == "cli", nil)
	if err != nil {
		if ctx.Err() != nil {
			return MentalModelExtractResponse{}, ctx.Err()
		}
		return buildFallbackMentalModels(req), nil
	}
	var parsed MentalModelExtractResponse
	if json.Unmarshal([]byte(extractJSONObject(raw)), &parsed) != nil {
		return buildFallbackMentalModels(req), nil
	}
	cands := dedupeCandidates(parsed.Candidates, req.ExistingNames)
	if len(cands) == 0 {
		return buildFallbackMentalModels(req), nil
	}
	if len(cands) > 5 {
		cands = cands[:5]
	}
	return MentalModelExtractResponse{Candidates: cands, ModelLabel: target.Label()}, nil
}

func dedupeCandidates(in []MentalModelCandidate, existing []string) []MentalModelCandidate {
	seen := map[string]bool{}
	for _, n := range existing {
		seen[strings.ToLower(strings.TrimSpace(n))] = true
	}
	out := make([]MentalModelCandidate, 0, len(in))
	for _, c := range in {
		c.Name = strings.TrimSpace(c.Name)
		c.Category = strings.TrimSpace(c.Category)
		c.Summary = strings.TrimSpace(c.Summary)
		c.Boundaries = strings.TrimSpace(c.Boundaries)
		c.Pitfalls = strings.TrimSpace(c.Pitfalls)
		c.MyCases = strings.TrimSpace(c.MyCases)
		key := strings.ToLower(c.Name)
		if c.Name == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

var (
	modelNameRe     = regexp.MustCompile(`[\p{Han}A-Za-z]{2,8}(效应|法则|定律|原则|原理|模型|思维|理论|陷阱|悖论|框架|飞轮|曲线|偏差|偏误|成本|优势|杠杆)`)
	sentenceSplitRe = regexp.MustCompile(`[。！？!?；;\n]+`)
	modelSignalRe   = regexp.MustCompile(`本质|关键|核心|规律|底层|原则|法则|效应|模型|决定|取决于|意味着|一定要|必须`)
)

// buildFallbackMentalModels 本地划重点兜底：优先识别「XX效应 / XX法则」等命名结构，其次选取高信号句。
func buildFallbackMentalModels(req MentalModelExtractRequest) MentalModelExtractResponse {
	text := req.ContextText
	seen := map[string]bool{}
	for _, n := range req.ExistingNames {
		seen[strings.ToLower(strings.TrimSpace(n))] = true
	}
	sentences := sentenceSplitRe.Split(text, -1)
	findSentence := func(keyword string) string {
		for _, s := range sentences {
			if strings.Contains(s, keyword) && utf8.RuneCountInString(strings.TrimSpace(s)) >= 8 {
				return TruncateRunes(strings.TrimSpace(s), 80)
			}
		}
		return ""
	}
	source := strings.TrimSpace(req.SourceTitle)
	if source == "" {
		source = strings.TrimSpace(req.Title)
	}
	var out []MentalModelCandidate
	for _, name := range modelNameRe.FindAllString(text, -1) {
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		summary := findSentence(name)
		if summary == "" {
			summary = name
		}
		out = append(out, MentalModelCandidate{
			Name:       name,
			Category:   guessCategory(summary + name),
			Summary:    summary,
			Boundaries: "请结合原文补充：该模型成立的前提条件与适用场景。",
			Pitfalls:   "警惕脱离情境机械套用；寻找一个它失效的反例。",
			MyCases:    "",
		})
		if len(out) >= 5 {
			break
		}
	}
	if len(out) < 2 {
		for _, s := range sentences {
			st := strings.TrimSpace(s)
			if utf8.RuneCountInString(st) < 12 || !modelSignalRe.MatchString(st) {
				continue
			}
			name := TruncateRunes(st, 10)
			name = strings.TrimSuffix(name, "…")
			key := strings.ToLower(name)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, MentalModelCandidate{
				Name:       name,
				Category:   guessCategory(st),
				Summary:    TruncateRunes(st, 80),
				Boundaries: "请结合原文补充：该观点成立的前提条件。",
				Pitfalls:   "避免以偏概全，思考相反情境下是否依然成立。",
			})
			if len(out) >= 3 {
				break
			}
		}
	}
	if len(out) == 0 && source != "" {
		out = append(out, MentalModelCandidate{
			Name:       TruncateRunes(source, 10) + "核心框架",
			Category:   "学习",
			Summary:    TruncateRunes(strings.TrimSpace(text), 80),
			Boundaries: "配置 AI 模型后可自动提炼更精准的适用边界。",
			Pitfalls:   "配置 AI 模型后可自动提炼常见误用。",
		})
	}
	if out == nil {
		out = []MentalModelCandidate{}
	}
	return MentalModelExtractResponse{Candidates: out, IsFallback: true}
}

func guessCategory(s string) string {
	switch {
	case strings.ContainsAny(s, "钱价市") || strings.Contains(s, "成本") || strings.Contains(s, "经济"):
		return "经济学"
	case strings.Contains(s, "投资") || strings.Contains(s, "复利") || strings.Contains(s, "资产"):
		return "投资"
	case strings.Contains(s, "决策") || strings.Contains(s, "选择") || strings.Contains(s, "判断"):
		return "决策"
	case strings.Contains(s, "心理") || strings.Contains(s, "认知") || strings.Contains(s, "偏差") || strings.Contains(s, "情绪"):
		return "心理学"
	case strings.Contains(s, "组织") || strings.Contains(s, "团队") || strings.Contains(s, "管理"):
		return "管理"
	case strings.Contains(s, "系统") || strings.Contains(s, "反馈") || strings.Contains(s, "飞轮"):
		return "系统思维"
	case strings.Contains(s, "学习") || strings.Contains(s, "记忆"):
		return "学习"
	}
	return "通用"
}

// DiagnoseModel 决策诊断所用模型摘要。
type DiagnoseModel struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Category   string `json:"category"`
	Summary    string `json:"summary"`
	Boundaries string `json:"boundaries"`
	Pitfalls   string `json:"pitfalls"`
	MyCases    string `json:"myCases"`
	Source     string `json:"source"`
}

// BuildDiagnoseSystemPrompt 决策诊断台 System Prompt（叠加 MEMORY.md）。
func BuildDiagnoseSystemPrompt(models []DiagnoseModel, dataDir string) string {
	var b strings.Builder
	b.WriteString("你是「细品得到」的决策诊断教练。用户会描述一个真实的决策/工作/投资难题。请严格调用下方「用户个人思维模型库」中的模型，对难题做多框架剖析。\n")
	b.WriteString("输出结构清晰的中文 Markdown，包含：\n")
	b.WriteString("1. **问题重述**：一句话抓住真正要决策的核心矛盾\n")
	b.WriteString("2. **多框架剖析**：逐个模型（用「### 模型名」小标题）说明它如何看这个问题、得出什么判断；若某模型的适用边界不满足，明确指出\n")
	b.WriteString("3. **反方与盲区**：这些框架可能共同忽视的风险、相反证据与认知偏差\n")
	b.WriteString("4. **行动矩阵**：用 Markdown 表格列出 2~4 个可选方案 × 收益 / 风险 / 可逆性 / 下一步最小行动\n")
	b.WriteString("5. **一句话结论**\n不要编造用户未提供的事实；信息不足时提出 1~2 个关键追问。\n\n")
	b.WriteString("【用户个人思维模型库（本次选用）】\n")
	for i, m := range models {
		b.WriteString(fmt.Sprintf("%d. %s", i+1, m.Name))
		if m.Category != "" {
			b.WriteString("（" + m.Category + "）")
		}
		b.WriteString("\n   定义：" + TruncateRunes(m.Summary, 200) + "\n")
		if m.Boundaries != "" {
			b.WriteString("   适用边界：" + TruncateRunes(m.Boundaries, 160) + "\n")
		}
		if m.Pitfalls != "" {
			b.WriteString("   常见误区：" + TruncateRunes(m.Pitfalls, 160) + "\n")
		}
		if m.MyCases != "" {
			b.WriteString("   我的案例：" + TruncateRunes(m.MyCases, 160) + "\n")
		}
		if m.Source != "" {
			b.WriteString("   来源：" + m.Source + "\n")
		}
	}
	return InjectMemoryPrompt(b.String(), dataDir)
}

// BuildFallbackDiagnosis 无可用模型时的结构化诊断模板。
func BuildFallbackDiagnosis(dilemma string, models []DiagnoseModel) string {
	var b strings.Builder
	b.WriteString("## 决策诊断（本地结构化模板）\n\n")
	b.WriteString("> 当前尚未配置可用 AI 模型，已基于你的个人思维模型库生成结构化自检清单；配置模型后可获得逐框架的深度剖析。\n\n")
	b.WriteString("### 问题重述\n" + TruncateRunes(strings.TrimSpace(dilemma), 200) + "\n\n")
	b.WriteString("### 多框架剖析\n")
	if len(models) == 0 {
		b.WriteString("你的思维模型库还是空的。可以先在课程或电子书中用「AI 抽取」沉淀几个模型，再回来诊断。\n\n")
	}
	for _, m := range models {
		b.WriteString("#### " + m.Name + "\n")
		if m.Summary != "" {
			b.WriteString("- 核心定义：" + TruncateRunes(m.Summary, 120) + "\n")
		}
		b.WriteString("- 自问：用「" + m.Name + "」看，这个决策里真正起作用的变量是什么？\n")
		if m.Boundaries != "" {
			b.WriteString("- 边界检查：" + TruncateRunes(m.Boundaries, 100) + " —— 当前情境满足吗？\n")
		}
		if m.Pitfalls != "" {
			b.WriteString("- 误用提醒：" + TruncateRunes(m.Pitfalls, 100) + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("### 反方与盲区\n- 如果最终结果很糟，最可能的原因是什么？（事前验尸）\n- 有没有你刻意回避的信息或人？\n- 你是否在为已投入的沉没成本找理由？\n\n")
	b.WriteString("### 行动矩阵\n| 方案 | 收益 | 风险 | 可逆性 | 下一步最小行动 |\n| --- | --- | --- | --- | --- |\n| 方案 A |  |  |  |  |\n| 方案 B |  |  |  |  |\n\n")
	b.WriteString("### 一句话结论\n先选一个可逆、低成本的小实验验证关键假设，再做不可逆的大决定。\n")
	return b.String()
}

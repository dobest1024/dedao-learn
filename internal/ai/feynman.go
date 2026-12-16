package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// FeynmanQuestion 单道费曼/苏格拉底检验题。
type FeynmanQuestion struct {
	ID        string   `json:"id"`
	Question  string   `json:"question"`
	Hint      string   `json:"hint"`
	KeyPoints []string `json:"keyPoints"`
}

// FeynmanQuizRequest 生成检验题请求。
type FeynmanQuizRequest struct {
	TargetKind  string   `json:"targetKind"`
	TargetID    string   `json:"targetId"`
	Title       string   `json:"title"`
	SourceTitle string   `json:"sourceTitle"`
	ContextText string   `json:"contextText"`
	Elites      []string `json:"-"`
}

// FeynmanQuizResponse 生成检验题响应。
type FeynmanQuizResponse struct {
	Questions  []FeynmanQuestion `json:"questions"`
	IsFallback bool              `json:"isFallback,omitempty"`
}

// FeynmanGradeRequest 批改用户作答请求。
type FeynmanGradeRequest struct {
	Question    string   `json:"question"`
	UserAnswer  string   `json:"userAnswer"`
	ContextText string   `json:"contextText"`
	KeyPoints   []string `json:"keyPoints"`
}

// FeynmanSuggestedCard 批改后建议一键入队的复习卡片。
type FeynmanSuggestedCard struct {
	Front string `json:"front"`
	Back  string `json:"back"`
}

// FeynmanGradeResponse 批改响应。
type FeynmanGradeResponse struct {
	Score         int                  `json:"score"`
	Strengths     []string             `json:"strengths"`
	BlindSpots    []string             `json:"blindSpots"`
	ModelAnswer   string               `json:"modelAnswer"`
	SuggestedCard FeynmanSuggestedCard `json:"suggestedCard"`
	IsFallback    bool                 `json:"isFallback,omitempty"`
}

// GenerateFeynmanQuiz 基于单讲/书籍内容生成 2~3 道费曼检验题；无可用模型时自动本地生成结构化思考题。
func (s *Service) GenerateFeynmanQuiz(ctx context.Context, target ResolvedTarget, req FeynmanQuizRequest) (FeynmanQuizResponse, error) {
	material := strings.TrimSpace(TruncateRunes(req.ContextText, 6000))
	if material == "" && len(req.Elites) > 0 {
		material = strings.Join(req.Elites, "\n")
	}
	if s.validateTargetReady(ctx, target) != nil || (material == "" && strings.TrimSpace(req.Title) == "") {
		return buildFallbackFeynmanQuiz(req), nil
	}

	timeout := 60 * time.Second
	if target.Protocol == "cli" {
		timeout = 120 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sys := InjectMemoryPrompt(
		"你是「细品得到」的费曼学习法与苏格拉底式提问教练。请根据提供的课程/书籍原文，设计 2~3 道能真正检验读者是否「融会贯通」而非死记硬背的思考题。\n"+
			"严格输出纯 JSON 对象（不要 markdown 代码块或额外解释），格式：\n"+
			`{"questions":[{"id":"q1","question":"问题内容","hint":"简短思考提示","keyPoints":["评分要点1","评分要点2","评分要点3"]}]}`,
		s.dataDir,
	)

	var ub strings.Builder
	if req.SourceTitle != "" {
		ub.WriteString("来源：《" + req.SourceTitle + "》\n")
	}
	if req.Title != "" {
		ub.WriteString("标题：" + req.Title + "\n")
	}
	if len(req.Elites) > 0 {
		ub.WriteString("\n【划重点】\n")
		for _, e := range req.Elites {
			if t := strings.TrimSpace(e); t != "" {
				ub.WriteString("- " + t + "\n")
			}
		}
	}
	if material != "" {
		ub.WriteString("\n【原文节选】\n" + material + "\n")
	}
	ub.WriteString("\n请生成 2~3 道费曼检验题（纯 JSON）。")

	raw, err := s.StreamTarget(runCtx, target, sys, []Message{{Role: "user", Content: ub.String()}}, target.Protocol == "cli", nil)
	if err != nil {
		if ctx.Err() != nil {
			return FeynmanQuizResponse{}, ctx.Err()
		}
		return buildFallbackFeynmanQuiz(req), nil
	}
	if parsed, ok := parseFeynmanQuizJSON(raw); ok && len(parsed.Questions) > 0 {
		return parsed, nil
	}
	return buildFallbackFeynmanQuiz(req), nil
}

// GradeFeynmanAnswer 评估用户对费曼问题的回答并生成复习卡建议；无可用模型时用本地要点覆盖度兜底。
func (s *Service) GradeFeynmanAnswer(ctx context.Context, target ResolvedTarget, req FeynmanGradeRequest) (FeynmanGradeResponse, error) {
	if s.validateTargetReady(ctx, target) != nil {
		return buildFallbackFeynmanGrade(req), nil
	}

	timeout := 60 * time.Second
	if target.Protocol == "cli" {
		timeout = 120 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sys := InjectMemoryPrompt(
		"你是「细品得到」的费曼学习法导师。请根据原问题、参考材料与关键要点，客观温和地批改用户的作答。\n"+
			"严格输出纯 JSON 对象（不要 markdown 代码块或额外解释），格式：\n"+
			`{"score":82,"strengths":["答得好的点"],"blindSpots":["遗漏或偏差的点"],"modelAnswer":"清晰易懂的参考回答（150字内）","suggestedCard":{"front":"精炼问题","back":"精炼核心答案"}}`,
		s.dataDir,
	)

	var ub strings.Builder
	ub.WriteString("【问题】\n" + strings.TrimSpace(req.Question) + "\n\n")
	if len(req.KeyPoints) > 0 {
		ub.WriteString("【参考要点】\n")
		for _, kp := range req.KeyPoints {
			if t := strings.TrimSpace(kp); t != "" {
				ub.WriteString("- " + t + "\n")
			}
		}
		ub.WriteString("\n")
	}
	if ctxTxt := strings.TrimSpace(TruncateRunes(req.ContextText, 4000)); ctxTxt != "" {
		ub.WriteString("【原文上下文】\n" + ctxTxt + "\n\n")
	}
	ub.WriteString("【用户作答】\n" + strings.TrimSpace(req.UserAnswer) + "\n\n请批改并输出纯 JSON。")

	raw, err := s.StreamTarget(runCtx, target, sys, []Message{{Role: "user", Content: ub.String()}}, target.Protocol == "cli", nil)
	if err != nil {
		if ctx.Err() != nil {
			return FeynmanGradeResponse{}, ctx.Err()
		}
		return buildFallbackFeynmanGrade(req), nil
	}
	if parsed, ok := parseFeynmanGradeJSON(raw, req.Question); ok {
		return parsed, nil
	}
	return buildFallbackFeynmanGrade(req), nil
}

func extractJSONObject(raw string) string {
	s := strings.TrimSpace(raw)
	if start := strings.IndexByte(s, '{'); start >= 0 {
		if end := strings.LastIndexByte(s, '}'); end > start {
			return s[start : end+1]
		}
	}
	return s
}

func parseFeynmanQuizJSON(raw string) (FeynmanQuizResponse, bool) {
	body := extractJSONObject(raw)
	var out FeynmanQuizResponse
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		return FeynmanQuizResponse{}, false
	}
	valid := make([]FeynmanQuestion, 0, len(out.Questions))
	for i, q := range out.Questions {
		qt := strings.TrimSpace(q.Question)
		if qt == "" {
			continue
		}
		id := strings.TrimSpace(q.ID)
		if id == "" {
			id = fmt.Sprintf("q%d", i+1)
		}
		if q.KeyPoints == nil {
			q.KeyPoints = []string{}
		}
		valid = append(valid, FeynmanQuestion{
			ID:        id,
			Question:  qt,
			Hint:      strings.TrimSpace(q.Hint),
			KeyPoints: q.KeyPoints,
		})
		if len(valid) >= 3 {
			break
		}
	}
	if len(valid) == 0 {
		return FeynmanQuizResponse{}, false
	}
	return FeynmanQuizResponse{Questions: valid}, true
}

func parseFeynmanGradeJSON(raw, question string) (FeynmanGradeResponse, bool) {
	body := extractJSONObject(raw)
	var out FeynmanGradeResponse
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		return FeynmanGradeResponse{}, false
	}
	if out.Score < 0 {
		out.Score = 0
	}
	if out.Score > 100 {
		out.Score = 100
	}
	if out.Strengths == nil {
		out.Strengths = []string{}
	}
	if out.BlindSpots == nil {
		out.BlindSpots = []string{}
	}
	out.ModelAnswer = strings.TrimSpace(out.ModelAnswer)
	out.SuggestedCard.Front = strings.TrimSpace(out.SuggestedCard.Front)
	out.SuggestedCard.Back = strings.TrimSpace(out.SuggestedCard.Back)
	if out.SuggestedCard.Front == "" {
		out.SuggestedCard.Front = strings.TrimSpace(question)
	}
	if out.SuggestedCard.Back == "" {
		out.SuggestedCard.Back = out.ModelAnswer
	}
	if out.ModelAnswer == "" && len(out.Strengths) == 0 && len(out.BlindSpots) == 0 {
		return FeynmanGradeResponse{}, false
	}
	return out, true
}

func buildFallbackFeynmanQuiz(req FeynmanQuizRequest) FeynmanQuizResponse {
	topic := strings.TrimSpace(req.Title)
	if topic == "" {
		topic = strings.TrimSpace(req.SourceTitle)
	}
	if topic == "" {
		topic = "本篇内容"
	}

	// 从划重点或正文提取关键句作为要点
	var snippets []string
	for _, e := range req.Elites {
		if t := strings.TrimSpace(e); utf8.RuneCountInString(t) >= 8 {
			snippets = append(snippets, TruncateRunes(t, 80))
		}
		if len(snippets) >= 3 {
			break
		}
	}
	if len(snippets) < 3 && strings.TrimSpace(req.ContextText) != "" {
		for _, line := range strings.Split(req.ContextText, "\n") {
			t := strings.TrimSpace(line)
			if utf8.RuneCountInString(t) >= 18 {
				snippets = append(snippets, TruncateRunes(t, 80))
			}
			if len(snippets) >= 3 {
				break
			}
		}
	}
	kp1 := []string{"用自己的话讲清核心命题", "说明背后的因果机制", "举出一个贴近实际的例子"}
	if len(snippets) > 0 {
		kp1 = append([]string{snippets[0]}, kp1[1:]...)
	}
	kp2 := []string{"识别该观点适用的边界条件", "给出本周可执行的一个小实验"}
	if len(snippets) > 1 {
		kp2 = append([]string{snippets[1]}, kp2...)
	}

	qs := []FeynmanQuestion{
		{
			ID:        "q1",
			Question:  fmt.Sprintf("如果只有 1 分钟，你会如何向一位完全没听过《%s》的朋友，用大白话讲清楚它最核心的观点与底层逻辑？", topic),
			Hint:      "尽量避免直接照搬原文术语，试着用「问题 → 原因 → 解法」的结构表达。",
			KeyPoints: kp1,
		},
		{
			ID:        "q2",
			Question:  fmt.Sprintf("把《%s》的方法迁移到你最近的工作或生活中，具体会在哪个场景下用它？什么情况下它可能会失效？", topic),
			Hint:      "同时思考「适用场景」与「反例边界」，这是检验是否真懂的关键。",
			KeyPoints: kp2,
		},
	}
	if len(snippets) > 2 {
		qs = append(qs, FeynmanQuestion{
			ID:        "q3",
			Question:  fmt.Sprintf("原文提到「%s」，请解释为什么作者会强调这一点，它与你过去的认知有什么不同？", TruncateRunes(snippets[2], 42)),
			Hint:      "对比旧认知与新认知的差异点。",
			KeyPoints: []string{snippets[2], "对比新旧认知的差异"},
		})
	}
	return FeynmanQuizResponse{Questions: qs, IsFallback: true}
}

func buildFallbackFeynmanGrade(req FeynmanGradeRequest) FeynmanGradeResponse {
	ans := strings.TrimSpace(req.UserAnswer)
	ansRunes := utf8.RuneCountInString(ans)
	score := 60
	if ansRunes >= 30 {
		score = 72
	}
	if ansRunes >= 80 {
		score = 82
	}
	if ansRunes < 10 {
		score = 45
	}

	var hitPoints, missPoints []string
	lowerAns := strings.ToLower(ans)
	for _, kp := range req.KeyPoints {
		kp = strings.TrimSpace(kp)
		if kp == "" {
			continue
		}
		// 简单检测 2 字词片段重合
		matched := false
		rs := []rune(strings.ToLower(kp))
		for i := 0; i+1 < len(rs); i += 2 {
			seg := string(rs[i : i+2])
			if strings.Contains(lowerAns, seg) {
				matched = true
				break
			}
		}
		if matched {
			hitPoints = append(hitPoints, "提到了关键点："+TruncateRunes(kp, 40))
		} else {
			missPoints = append(missPoints, "可进一步补充："+TruncateRunes(kp, 40))
		}
	}
	if len(hitPoints) > 0 {
		score += len(hitPoints) * 5
		if score > 92 {
			score = 92
		}
	}
	if len(hitPoints) == 0 {
		hitPoints = []string{"已用自己的语言完成了主动输出，迈出了费曼内化的第一步"}
	}
	if len(missPoints) == 0 {
		missPoints = []string{"配置 AI 模型后可获得针对原文细节的深度苏格拉底追问与精批"}
	}

	modelAns := strings.Join(req.KeyPoints, "；")
	if modelAns == "" {
		modelAns = TruncateRunes(strings.TrimSpace(req.ContextText), 180)
	}
	if modelAns == "" {
		modelAns = "核心在于用自己的语言讲清底层因果，并明确观点成立的适用场景与边界。"
	}

	return FeynmanGradeResponse{
		Score:       score,
		Strengths:   hitPoints,
		BlindSpots:  missPoints,
		ModelAnswer: modelAns,
		SuggestedCard: FeynmanSuggestedCard{
			Front: strings.TrimSpace(req.Question),
			Back:  modelAns,
		},
		IsFallback: true,
	}
}

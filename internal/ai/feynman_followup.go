package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// feynmanFollowupMaxRounds 苏格拉底追问最多轮数（按用户已作答条数计）。
const feynmanFollowupMaxRounds = 3

// FeynmanFollowupRequest 苏格拉底式多轮追问请求。
type FeynmanFollowupRequest struct {
	Question    string    `json:"question"`
	History     []Message `json:"history"`
	ContextText string    `json:"contextText"`
	KeyPoints   []string  `json:"keyPoints"`
}

// FeynmanSuggestedModel 讲透后建议沉淀的思维模型。
type FeynmanSuggestedModel struct {
	Name       string `json:"name"`
	Summary    string `json:"summary"`
	Boundaries string `json:"boundaries"`
	Pitfalls   string `json:"pitfalls"`
}

// FeynmanFollowupResponse 苏格拉底追问响应。
type FeynmanFollowupResponse struct {
	Reply            string                 `json:"reply"`
	FollowUpQuestion string                 `json:"followUpQuestion"`
	ReadyToGrade     bool                   `json:"readyToGrade"`
	SuggestedModel   *FeynmanSuggestedModel `json:"suggestedModel,omitempty"`
	IsFallback       bool                   `json:"isFallback"`
}

// countFeynmanUserRounds 统计 history 中用户已作答的轮数。
func countFeynmanUserRounds(history []Message) int {
	n := 0
	for _, m := range history {
		if strings.EqualFold(strings.TrimSpace(m.Role), "user") && strings.TrimSpace(m.Content) != "" {
			n++
		}
	}
	return n
}

// FeynmanFollowup 基于用户作答进行最多 3 轮苏格拉底追问（因果机制 → 边界反例 → 迁移应用），
// 讲透后 readyToGrade=true 并给出可沉淀的思维模型；无可用模型时走本地模板兜底。
func (s *Service) FeynmanFollowup(ctx context.Context, target ResolvedTarget, req FeynmanFollowupRequest) (FeynmanFollowupResponse, error) {
	rounds := countFeynmanUserRounds(req.History)
	if s.validateTargetReady(ctx, target) != nil {
		return buildFallbackFeynmanFollowup(req), nil
	}

	timeout := 60 * time.Second
	if target.Protocol == "cli" {
		timeout = 120 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sys := InjectMemoryPrompt(
		"你是「细品得到」的苏格拉底式追问教练。用户正在用费曼学习法回答一道检验题，请根据对话判断其理解深度，"+
			"依次从「因果机制 → 边界与反例 → 迁移应用」角度每次只追问一个最关键的问题，不要直接给出答案。\n"+
			fmt.Sprintf("最多追问 %d 轮；当已到第 %d 轮或你判断用户已讲透时，readyToGrade=true、followUpQuestion 置空，并给出 suggestedModel（可沉淀的思维模型）。\n", feynmanFollowupMaxRounds, feynmanFollowupMaxRounds)+
			"严格输出纯 JSON 对象（不要 markdown 代码块或额外解释），格式：\n"+
			`{"reply":"对用户上一轮作答的简短点评（80字内）","followUpQuestion":"下一个追问（讲透时为空）","readyToGrade":false,"suggestedModel":{"name":"模型名","summary":"一句话核心","boundaries":"适用边界","pitfalls":"常见误用"}}`,
		s.dataDir,
	)

	var ub strings.Builder
	ub.WriteString("【原始问题】\n" + strings.TrimSpace(req.Question) + "\n\n")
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
	ub.WriteString("【对话记录】\n")
	for _, m := range req.History {
		c := strings.TrimSpace(TruncateRunes(m.Content, 1500))
		if c == "" {
			continue
		}
		if strings.EqualFold(m.Role, "user") {
			ub.WriteString("用户：" + c + "\n")
		} else {
			ub.WriteString("教练：" + c + "\n")
		}
	}
	ub.WriteString(fmt.Sprintf("\n用户已作答 %d 轮（最多 %d 轮）。请输出纯 JSON。", rounds, feynmanFollowupMaxRounds))

	raw, err := s.StreamTarget(runCtx, target, sys, []Message{{Role: "user", Content: ub.String()}}, target.Protocol == "cli", nil)
	if err != nil {
		if ctx.Err() != nil {
			return FeynmanFollowupResponse{}, ctx.Err()
		}
		return buildFallbackFeynmanFollowup(req), nil
	}
	parsed, ok := parseFeynmanFollowupJSON(raw)
	if !ok {
		return buildFallbackFeynmanFollowup(req), nil
	}
	if rounds >= feynmanFollowupMaxRounds || parsed.FollowUpQuestion == "" {
		parsed.ReadyToGrade = true
	}
	if parsed.ReadyToGrade {
		parsed.FollowUpQuestion = ""
		if parsed.SuggestedModel == nil {
			parsed.SuggestedModel = buildFallbackSuggestedModel(req)
		}
	} else {
		parsed.SuggestedModel = nil
	}
	return parsed, nil
}

func parseFeynmanFollowupJSON(raw string) (FeynmanFollowupResponse, bool) {
	var out FeynmanFollowupResponse
	if err := json.Unmarshal([]byte(extractJSONObject(raw)), &out); err != nil {
		return FeynmanFollowupResponse{}, false
	}
	out.Reply = strings.TrimSpace(out.Reply)
	out.FollowUpQuestion = strings.TrimSpace(out.FollowUpQuestion)
	out.IsFallback = false
	if out.Reply == "" && out.FollowUpQuestion == "" {
		return FeynmanFollowupResponse{}, false
	}
	if m := out.SuggestedModel; m != nil {
		m.Name = strings.TrimSpace(m.Name)
		m.Summary = strings.TrimSpace(m.Summary)
		m.Boundaries = strings.TrimSpace(m.Boundaries)
		m.Pitfalls = strings.TrimSpace(m.Pitfalls)
		if m.Name == "" && m.Summary == "" {
			out.SuggestedModel = nil
		}
	}
	return out, true
}

func feynmanFollowupTopic(question string) string {
	q := strings.TrimSpace(question)
	q = strings.TrimRight(q, "？?。.！! ")
	if q == "" {
		q = "本题核心观点"
	}
	return TruncateRunes(q, 40)
}

func buildFallbackSuggestedModel(req FeynmanFollowupRequest) *FeynmanSuggestedModel {
	topic := feynmanFollowupTopic(req.Question)
	var kps []string
	for _, kp := range req.KeyPoints {
		if t := strings.TrimSpace(kp); t != "" {
			kps = append(kps, TruncateRunes(t, 60))
		}
	}
	summary := strings.Join(kps, "；")
	if summary == "" {
		for i := len(req.History) - 1; i >= 0; i-- {
			if strings.EqualFold(req.History[i].Role, "user") && strings.TrimSpace(req.History[i].Content) != "" {
				summary = TruncateRunes(strings.TrimSpace(req.History[i].Content), 120)
				break
			}
		}
	}
	if summary == "" {
		summary = "用自己的话讲清「问题 → 原因 → 解法」的因果链条。"
	}
	return &FeynmanSuggestedModel{
		Name:       "思维模型：" + topic,
		Summary:    summary,
		Boundaries: "仅在前提条件成立时适用；当约束条件、尺度或参与者激励发生变化时需重新检验。",
		Pitfalls:   "把相关当因果、忽略反例，或脱离具体场景机械套用。",
	}
}

// buildFallbackFeynmanFollowup 本地兜底：按轮次给出「因果机制 → 边界反例 → 迁移应用」三套追问模板，≥3 轮 readyToGrade。
func buildFallbackFeynmanFollowup(req FeynmanFollowupRequest) FeynmanFollowupResponse {
	rounds := countFeynmanUserRounds(req.History)
	topic := feynmanFollowupTopic(req.Question)
	switch {
	case rounds >= feynmanFollowupMaxRounds:
		return FeynmanFollowupResponse{
			Reply:            fmt.Sprintf("你已经从因果机制与边界反例两个角度拆解了「%s」。最后一步是迁移应用：试着在本周找一个真实场景用它做一次决策，并记录结果是否符合预期。现在可以提交批改了。", topic),
			FollowUpQuestion: "",
			ReadyToGrade:     true,
			SuggestedModel:   buildFallbackSuggestedModel(req),
			IsFallback:       true,
		}
	case rounds == 2:
		return FeynmanFollowupResponse{
			Reply:            "因果链条已经比较清楚了，接下来检验它的边界。",
			FollowUpQuestion: fmt.Sprintf("在什么条件下「%s」会失效？请举出一个反例，并说明它和你前面讲的因果机制哪里不一致。", topic),
			IsFallback:       true,
		}
	default:
		return FeynmanFollowupResponse{
			Reply:            "你已经用自己的话说出了核心观点，我们再往深挖一层。",
			FollowUpQuestion: fmt.Sprintf("「%s」背后的因果机制是什么？是哪个关键因素导致了这个结果，如果去掉它会怎样？", topic),
			IsFallback:       true,
		}
	}
}

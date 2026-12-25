package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/brain"
	"dedao-learn/internal/db"
)

const quickPromptsSettingsKey = "ai_quick_prompts_v1"

func (s *Server) registerBrainRoutes(mux *http.ServeMux) {
	// 模块 1：AI 阅读记忆（MEMORY.md）与自定义快捷指令
	mux.HandleFunc("GET /api/ai/memory", s.accountHandler(s.handleGetAIMemory, false))
	mux.HandleFunc("PUT /api/ai/memory", s.accountHandler(s.handlePutAIMemory, false))
	mux.HandleFunc("GET /api/ai/quick-prompts", s.handleGetQuickPrompts)
	mux.HandleFunc("PUT /api/ai/quick-prompts", s.handlePutQuickPrompts)

	// 模块 2：无感知识关联与「问我的整个书房」
	mux.HandleFunc("GET /api/brain/connections", s.accountHandler(s.handleBrainConnections, false))
	mux.HandleFunc("POST /api/brain/ask", s.handleBrainAsk)

	// 模块 3：内嵌 Loopback MCP 管理接口
	mux.HandleFunc("GET /api/mcp/status", s.handleMCPStatus)
	mux.HandleFunc("POST /api/mcp/toggle", s.handleMCPToggle)
	mux.HandleFunc("POST /api/mcp/token/reveal", s.handleMCPTokenReveal)
	mux.HandleFunc("POST /api/mcp/token/rotate", s.handleMCPTokenRotate)

	// 模块 5：FSRS 间隔复习、行动清单、费曼检验、大课导航图、每周认知复盘
	mux.HandleFunc("GET /api/review/due", s.accountHandler(s.handleReviewDue, false))
	mux.HandleFunc("POST /api/review/{id}/rate", s.accountHandler(s.handleReviewRate, false))
	mux.HandleFunc("POST /api/review/cards", s.accountHandler(s.handleCreateReviewCard, false))

	mux.HandleFunc("GET /api/actions", s.accountHandler(s.handleListActions, false))
	mux.HandleFunc("POST /api/actions", s.accountHandler(s.handleCreateAction, false))
	mux.HandleFunc("PATCH /api/actions/{id}", s.accountHandler(s.handlePatchAction, false))
	mux.HandleFunc("DELETE /api/actions/{id}", s.accountHandler(s.handleDeleteAction, false))

	mux.HandleFunc("POST /api/ai/feynman/quiz", s.handleFeynmanQuiz)
	mux.HandleFunc("POST /api/ai/feynman/grade", s.handleFeynmanGrade)

	mux.HandleFunc("POST /api/course/{enid}/map", s.handleCourseMap)
	mux.HandleFunc("GET /api/stats/weekly-digest", s.handleWeeklyDigest)
	mux.HandleFunc("POST /api/stats/weekly-digest", s.handleWeeklyDigest)
}

// ───────────────────────── 模块 1：MEMORY.md & Quick Prompts ─────────────────────────

func (s *Server) handleGetAIMemory(w http.ResponseWriter, r *http.Request) {
	doc, err := ai.ReadMemory(s.cfg.DataDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取阅读记忆失败")
		return
	}
	writeOK(w, doc)
}

func (s *Server) handlePutAIMemory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的阅读记忆参数")
		return
	}
	doc, err := ai.WriteMemory(s.cfg.DataDir, req.Content)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, doc)
}

func (s *Server) loadQuickPrompts() []ai.QuickPrompt {
	raw, err := s.db.GetSetting(quickPromptsSettingsKey)
	if err == nil && strings.TrimSpace(raw) != "" {
		var list []ai.QuickPrompt
		if json.Unmarshal([]byte(raw), &list) == nil && len(list) > 0 {
			return ai.NormalizeQuickPrompts(list)
		}
	}
	return ai.DefaultQuickPrompts()
}

func (s *Server) handleGetQuickPrompts(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{"prompts": s.loadQuickPrompts()})
}

func (s *Server) handlePutQuickPrompts(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reset   bool             `json:"reset"`
		Prompts []ai.QuickPrompt `json:"prompts"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的快捷指令参数")
		return
	}
	var list []ai.QuickPrompt
	if req.Reset {
		list = ai.DefaultQuickPrompts()
	} else {
		list = ai.NormalizeQuickPrompts(req.Prompts)
	}
	raw, _ := json.Marshal(list)
	if err := s.db.SetSetting(quickPromptsSettingsKey, string(raw)); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "保存快捷指令失败")
		return
	}
	writeOK(w, map[string]any{"prompts": list})
}

// ───────────────────────── 模块 2：无感知识关联 & 问我的整个书房 ─────────────────────────

func (s *Server) handleBrainConnections(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := strings.TrimSpace(q.Get("kind"))
	enid := strings.TrimSpace(q.Get("enid"))
	text := strings.TrimSpace(q.Get("text"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 30 {
		limit = 8
	}
	conns, err := brain.FindConnections(s.db, kind, enid, text, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "检索关联旧知失败")
		return
	}
	if conns == nil {
		conns = []brain.Connection{}
	}
	writeOK(w, map[string]any{"connections": conns})
}

func buildBrainFollowUpSuggestions(question string, citations []brain.AskCitation) []string {
	clip := func(s string, maxRunes int) string {
		r := []rune(strings.TrimSpace(s))
		if len(r) <= maxRunes {
			return string(r)
		}
		return string(r[:maxRunes])
	}
	seen := map[string]bool{}
	var products []string
	for _, c := range citations {
		t := strings.TrimSpace(c.ProductTitle)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		products = append(products, clip(t, 12))
		if len(products) >= 2 {
			break
		}
	}
	var first, second string
	if len(products) >= 2 {
		first = fmt.Sprintf("《%s》和《%s》的观点有何分歧？", products[0], products[1])
		second = "把以上共识整理成本周可执行的 3 步行动？"
	} else if len(products) == 1 {
		first = fmt.Sprintf("《%s》里还有哪些相关论据或案例？", products[0])
		second = "这条认知在哪些边界条件下容易失效？"
	} else if strings.Contains(question, "怎么") || strings.Contains(question, "如何") {
		first = "如果只抓最关键的一步，应该先做什么？"
		second = "这背后的底层原理有哪些经典书可以印证？"
	} else {
		first = "有哪些不同课程视角能与这个问题互补？"
		second = "能不能提炼成一条可落地的行动清单？"
	}
	return []string{first, second}
}

func (s *Server) handleBrainAsk(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Question     string       `json:"question"`
		ProductEnids []string     `json:"productEnids"`
		History      []ai.Message `json:"history"`
		ProviderID   string       `json:"providerId"`
		Model        string       `json:"model"`
		ThreadID     string       `json:"threadId"`
		SaveThread   bool         `json:"saveThread"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的问书房请求")
		return
	}
	q := strings.TrimSpace(req.Question)
	if q == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "提问内容不能为空")
		return
	}

	var expectedUID string
	var citations []brain.AskCitation
	if err := s.withAccountReadLock(func() error {
		expectedUID = s.activeUID()
		var rErr error
		citations, rErr = brain.RetrieveForAsk(s.db, q, req.ProductEnids, 10)
		return rErr
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "检索本地书房失败")
		return
	}
	if citations == nil {
		citations = []brain.AskCitation{}
	}

	fl := prepareSSE(w)
	// 首帧推送可点击跳回原讲原段的引用列表
	if err := writeSSEEvent(w, fl, map[string]any{"citations": citations}); err != nil {
		return
	}

	// 可选持久化：传入 threadId 或 saveThread:true 时，流结束后校验账号未切换再写入 ai_threads
	persist := strings.TrimSpace(req.ThreadID) != "" || req.SaveThread
	finish := func(answer string) {
		done := map[string]any{
			"done":        true,
			"suggestions": buildBrainFollowUpSuggestions(q, citations),
		}
		if persist && strings.TrimSpace(answer) != "" {
			targetKey := "library"
			if len(req.ProductEnids) > 0 {
				targetKey = strings.Join(req.ProductEnids, ",")
			}
			_ = s.withAccountWriteCheck(expectedUID, func() error {
				if id := s.persistThreadTurn(req.ThreadID, "brain", targetKey, q, answer, citations, req.ProductEnids); id != "" {
					done["threadId"] = id
				}
				return nil
			})
		}
		_ = writeSSEEvent(w, fl, done)
	}

	target := s.resolveAITarget(r.Context(), ai.ScenarioChat, req.ProviderID, req.Model)
	if !target.Ready {
		// 未配置模型时优雅降级返回跨课原文对照摘要
		fallback := buildBrainAskFallbackMarkdown(q, citations)
		_ = writeSSEEvent(w, fl, map[string]any{"delta": fallback})
		finish(fallback)
		return
	}

	var ctxBuilder strings.Builder
	ctxBuilder.WriteString("你是「细品得到」的个人知识大脑圆桌主持人。以下是从用户已购课程、已缓存文稿、划线与笔记中检索出的跨课程证据片段。\n")
	ctxBuilder.WriteString("请严格基于这些片段，输出结构清晰、洞见深刻的中文 Markdown 分析，包含三个部分：\n")
	ctxBuilder.WriteString("1. **跨课共识**：不同课程/讲师在底层逻辑上的共同指向\n")
	ctxBuilder.WriteString("2. **观点分歧与互补**：不同作者在视角、方法或前提假设上的差异\n")
	ctxBuilder.WriteString("3. **综合行动建议**：结合用户问题给出的 2~3 条可执行建议\n")
	ctxBuilder.WriteString("请在引用具体课程或笔记观点时使用 `[1]`、`[2]` 标注来源编号，不要编造未提供的资料。\n\n")

	if len(citations) == 0 {
		ctxBuilder.WriteString("（当前本地书房暂未命中与该问题高度相关的缓存文稿或划线，请先坦诚说明这一点，再基于通用知识给出简明启发，并提示用户可多缓存课程文稿或划线。）\n")
	} else {
		ctxBuilder.WriteString("【检索到的书房证据片段】\n")
		for _, c := range citations {
			src := nz(c.ProductTitle, c.ProductEnid)
			if c.Author != "" {
				src += "（" + c.Author + "）"
			}
			if c.LessonTitle != "" {
				src += " · " + c.LessonTitle
			}
			ctxBuilder.WriteString(fmt.Sprintf("[%d] %s\n%s\n\n", c.Index, src, c.Snippet))
		}
	}

	sysPrompt := ai.InjectMemoryPrompt(ctxBuilder.String(), s.cfg.DataDir)
	var msgs []ai.Message
	for _, m := range req.History {
		role := strings.TrimSpace(m.Role)
		if (role == "user" || role == "assistant") && strings.TrimSpace(m.Content) != "" {
			msgs = append(msgs, ai.Message{Role: role, Content: m.Content})
		}
	}
	msgs = append(msgs, ai.Message{Role: "user", Content: q})

	var answer strings.Builder
	full, err := s.aiSvc.StreamTarget(r.Context(), target, sysPrompt, msgs, false, func(delta string) error {
		answer.WriteString(delta)
		return writeSSEEvent(w, fl, map[string]any{"delta": delta})
	})
	if err != nil {
		// 若模型调用失败，优雅降级输出本地对照摘要
		if len(citations) > 0 && r.Context().Err() == nil {
			fb := buildBrainAskFallbackMarkdown(q, citations)
			_ = writeSSEEvent(w, fl, map[string]any{"delta": fb})
			finish(fb)
			return
		}
		_ = writeSSEEvent(w, fl, map[string]any{"error": err.Error()})
		return
	}
	if answer.Len() == 0 && strings.TrimSpace(full) != "" {
		// 非流式响应：一次性补发完整内容
		_ = writeSSEEvent(w, fl, map[string]any{"delta": full})
		answer.WriteString(full)
	}
	finish(answer.String())
}

func buildBrainAskFallbackMarkdown(question string, citations []brain.AskCitation) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("### 关于「%s」的书房本地检索对照\n\n", question))
	if len(citations) == 0 {
		b.WriteString("当前本地已缓存的文稿与划线中暂未检索到直接相关的片段。你可以先打开相关课程触发文稿缓存，或在阅读时多做划线与笔记。\n")
		return b.String()
	}
	b.WriteString("> 当前尚未配置可用 AI 模型，已为你零消耗汇总本地书房中按相关性排序的跨课原文片段（配置 AI 后可自动生成「跨课共识 · 观点分歧 · 行动建议」综合圆桌分析）：\n\n")
	for _, c := range citations {
		src := nz(c.ProductTitle, "本地课程")
		if c.Author != "" {
			src += " · " + c.Author
		}
		if c.LessonTitle != "" {
			src += " / " + c.LessonTitle
		}
		b.WriteString(fmt.Sprintf("- **[%d] %s**\n  > %s\n\n", c.Index, src, strings.ReplaceAll(strings.TrimSpace(c.Snippet), "\n", " ")))
	}
	return b.String()
}

// ───────────────────────── 模块 3：MCP 管理接口 ─────────────────────────

func (s *Server) handleMCPStatus(w http.ResponseWriter, r *http.Request) {
	if s.mcpSrv == nil {
		writeOK(w, map[string]any{
			"enabled":     false,
			"running":     false,
			"endpointUrl": "",
			"tokenMasked": "",
			"hasToken":    false,
			"tools":       []any{},
		})
		return
	}
	writeOK(w, s.mcpSrv.Status())
}

func (s *Server) handleMCPToggle(w http.ResponseWriter, r *http.Request) {
	if s.mcpSrv == nil {
		writeErr(w, http.StatusServiceUnavailable, "internal", "MCP 服务未初始化")
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 MCP 开关参数")
		return
	}
	st, err := s.mcpSrv.Toggle(req.Enabled)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "切换 MCP 状态失败："+err.Error())
		return
	}
	writeOK(w, st)
}

func (s *Server) handleMCPTokenReveal(w http.ResponseWriter, r *http.Request) {
	if s.mcpSrv == nil {
		writeErr(w, http.StatusServiceUnavailable, "internal", "MCP 服务未初始化")
		return
	}
	writeOK(w, map[string]any{"token": s.mcpSrv.RevealToken()})
}

func (s *Server) handleMCPTokenRotate(w http.ResponseWriter, r *http.Request) {
	if s.mcpSrv == nil {
		writeErr(w, http.StatusServiceUnavailable, "internal", "MCP 服务未初始化")
		return
	}
	st, err := s.mcpSrv.RotateToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "轮换 MCP Token 失败")
		return
	}
	writeOK(w, st)
}

// ───────────────────────── 模块 5：FSRS 遗忘曲线复习 ─────────────────────────

func (s *Server) handleReviewDue(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	res, err := s.db.ListDueReviewCards(limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "获取待复习卡片失败")
		return
	}
	writeOK(w, res)
}

func (s *Server) handleReviewRate(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少复习卡 ID")
		return
	}
	var req struct {
		Rating int `json:"rating"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Rating < 1 || req.Rating > 4 {
		writeErr(w, http.StatusBadRequest, "bad_request", "评分必须为 1（忘了）、2（模糊）、3（记住）或 4（掌握）")
		return
	}
	card, err := s.db.RateReviewCard(id, req.Rating)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "复习卡不存在")
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, card)
}

func (s *Server) handleCreateReviewCard(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SourceType   string  `json:"sourceType"`
		SourceID     string  `json:"sourceId"`
		ProductEnid  string  `json:"productEnid"`
		ProductTitle string  `json:"productTitle"`
		LessonKind   string  `json:"lessonKind"`
		LessonEnid   string  `json:"lessonEnid"`
		LessonTitle  string  `json:"lessonTitle"`
		Author       string  `json:"author"`
		BlockIndex   int     `json:"blockIndex"`
		AudioTime    float64 `json:"audioTime"`
		Front        string  `json:"front"`
		Back         string  `json:"back"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的复习卡参数")
		return
	}
	card, err := s.db.CreateReviewCard(db.ReviewCard{
		SourceType:   nz(strings.TrimSpace(req.SourceType), "manual"),
		SourceID:     strings.TrimSpace(req.SourceID),
		ProductEnid:  strings.TrimSpace(req.ProductEnid),
		ProductTitle: strings.TrimSpace(req.ProductTitle),
		LessonKind:   nz(strings.TrimSpace(req.LessonKind), "course"),
		LessonEnid:   strings.TrimSpace(req.LessonEnid),
		LessonTitle:  strings.TrimSpace(req.LessonTitle),
		Author:       strings.TrimSpace(req.Author),
		BlockIndex:   req.BlockIndex,
		AudioTime:    req.AudioTime,
		Front:        req.Front,
		Back:         req.Back,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, card)
}

// ───────────────────────── 模块 5：行动清单 CRUD ─────────────────────────

func (s *Server) handleListActions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := nz(strings.TrimSpace(q.Get("status")), "all")
	product := strings.TrimSpace(q.Get("product"))
	items, err := s.db.ListActionItems(status, product)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取行动清单失败")
		return
	}
	writeOK(w, map[string]any{"list": items})
}

func (s *Server) handleCreateAction(w http.ResponseWriter, r *http.Request) {
	var req db.ActionItem
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的行动项参数")
		return
	}
	item, err := s.db.CreateActionItem(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, item)
}

func (s *Server) handlePatchAction(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少行动项 ID")
		return
	}
	var patch db.ActionItemPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的行动项更新参数")
		return
	}
	item, err := s.db.UpdateActionItem(id, patch)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "行动项不存在")
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, item)
}

func (s *Server) handleDeleteAction(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少行动项 ID")
		return
	}
	if err := s.db.DeleteActionItem(id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "行动项不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "删除行动项失败")
		return
	}
	writeOK(w, map[string]any{"deleted": true})
}

// ───────────────────────── 模块 5：「考考我」费曼检验 ─────────────────────────

func (s *Server) handleFeynmanQuiz(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetKind  string `json:"targetKind"`
		TargetID    string `json:"targetId"`
		Title       string `json:"title"`
		SourceTitle string `json:"sourceTitle"`
		ContextText string `json:"contextText"`
		ProviderID  string `json:"providerId"`
		Model       string `json:"model"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的费曼出题请求")
		return
	}
	kind := nz(strings.TrimSpace(req.TargetKind), "course")
	in := ai.FeynmanQuizRequest{
		TargetKind:  kind,
		TargetID:    strings.TrimSpace(req.TargetID),
		Title:       strings.TrimSpace(req.Title),
		SourceTitle: strings.TrimSpace(req.SourceTitle),
		ContextText: strings.TrimSpace(req.ContextText),
	}
	if in.TargetID != "" && kind != "ebook" {
		lc := s.loadLessonAIContext(kind, in.TargetID)
		if in.Title == "" {
			in.Title = lc.LessonTitle
		}
		if in.SourceTitle == "" {
			in.SourceTitle = lc.ProductTitle
		}
		if in.ContextText == "" {
			in.ContextText = lc.PlainText
		}
		in.Elites = lc.Elites
	}
	target := s.resolveAITarget(r.Context(), ai.ScenarioChat, req.ProviderID, req.Model)
	resp, err := s.aiSvc.GenerateFeynmanQuiz(r.Context(), target, in)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}
	writeOK(w, resp)
}

func (s *Server) handleFeynmanGrade(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Question    string   `json:"question"`
		UserAnswer  string   `json:"userAnswer"`
		ContextText string   `json:"contextText"`
		KeyPoints   []string `json:"keyPoints"`
		ProviderID  string   `json:"providerId"`
		Model       string   `json:"model"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的费曼批改请求")
		return
	}
	if strings.TrimSpace(req.Question) == "" || strings.TrimSpace(req.UserAnswer) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "问题与作答内容不能为空")
		return
	}
	target := s.resolveAITarget(r.Context(), ai.ScenarioChat, req.ProviderID, req.Model)
	resp, err := s.aiSvc.GradeFeynmanAnswer(r.Context(), target, ai.FeynmanGradeRequest{
		Question:    req.Question,
		UserAnswer:  req.UserAnswer,
		ContextText: req.ContextText,
		KeyPoints:   req.KeyPoints,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}
	writeOK(w, resp)
}

// ───────────────────────── 模块 5：「大课导航图」 ─────────────────────────

type courseMapCluster struct {
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	LessonEnids []string `json:"lessonEnids"`
}

type courseMapQuickStep struct {
	LessonEnid string `json:"lessonEnid"`
	Title      string `json:"title"`
	Reason     string `json:"reason"`
}

type courseMapResponse struct {
	CatalogHash string               `json:"catalogHash"`
	Stale       bool                 `json:"stale,omitempty"`
	CourseEnid  string               `json:"courseEnid"`
	CourseTitle string               `json:"courseTitle"`
	Goal        string               `json:"goal"`
	Clusters    []courseMapCluster   `json:"clusters"`
	QuickPath   []courseMapQuickStep `json:"quickPath"`
	IsFallback  bool                 `json:"isFallback,omitempty"`
	UpdatedAt   int64                `json:"updatedAt"`
}

func (s *Server) handleCourseMap(w http.ResponseWriter, r *http.Request) {
	enid := strings.TrimSpace(r.PathValue("enid"))
	if enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少课程 enid")
		return
	}
	var req struct {
		Goal       string `json:"goal"`
		Refresh    bool   `json:"refresh"`
		ProviderID string `json:"providerId"`
		Model      string `json:"model"`
	}
	_ = decodeJSON(r, &req)
	goal := strings.TrimSpace(req.Goal)
	cacheKey := enid + ":" + goal

	courseTitle := enid
	if p, err := s.db.GetProduct(enid); err == nil && p.Title != "" {
		courseTitle = p.Title
	}
	articles, err := s.db.ListProductArticles(enid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取课程目录失败")
		return
	}
	if len(articles) == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "本地尚无该课程的目录缓存，请先打开课程页面加载目录")
		return
	}

	h := sha256.New()
	for _, article := range articles {
		fmt.Fprintf(h, "%q %q %v\n", article.Enid, article.Title, article.ChapterID)
	}
	catalogHash := fmt.Sprintf("%x", h.Sum(nil))
	if !req.Refresh {
		if raw, _, _, ok, err := s.db.GetEntityCache("course_map", cacheKey); err == nil && ok && strings.TrimSpace(raw) != "" {
			var cached courseMapResponse
			if json.Unmarshal([]byte(raw), &cached) == nil && len(cached.Clusters) > 0 {
				cached.Stale = cached.CatalogHash != catalogHash
				writeOK(w, cached)
				return
			}
		}
	}

	target := s.resolveAITarget(r.Context(), ai.ScenarioGuide, req.ProviderID, req.Model)
	var out courseMapResponse
	if target.Ready {
		if aiMap, ok := s.generateCourseMapWithAI(r.Context(), target, enid, courseTitle, goal, articles); ok {
			out = aiMap
		}
	}
	if len(out.Clusters) == 0 {
		out = buildFallbackCourseMap(enid, courseTitle, goal, articles)
	}
	out.CatalogHash = catalogHash
	out.UpdatedAt = time.Now().Unix()

	if raw, err := json.Marshal(out); err == nil {
		_ = s.db.PutEntityCache("course_map", cacheKey, string(raw), 0)
	}
	writeOK(w, out)
}

func (s *Server) generateCourseMapWithAI(ctx context.Context, target ai.ResolvedTarget, enid, courseTitle, goal string, articles []db.ArticleRow) (courseMapResponse, bool) {
	runCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()

	sys := ai.InjectMemoryPrompt(
		"你是「细品得到」的课程知识图谱架构师。请根据课程单讲目录，将整门课按主题逻辑聚合成 3~6 个知识模块（clusters），并结合用户学习目标挑选 3~5 讲「速通必读路径」（quickPath）。\n"+
			"严格输出纯 JSON 对象（禁止 markdown 代码块与额外文字）：\n"+
			`{"clusters":[{"title":"模块名","summary":"一句话概述本模块解决什么问题","lessonEnids":["enid1","enid2"]}],"quickPath":[{"lessonEnid":"enid1","title":"单讲标题","reason":"推荐理由"}]}`,
		s.cfg.DataDir,
	)

	var ub strings.Builder
	ub.WriteString("课程：《" + courseTitle + "》\n")
	if goal != "" {
		ub.WriteString("学习目标：" + goal + "\n")
	} else {
		ub.WriteString("学习目标：快速掌握全课核心框架与最值得先学的精华讲次\n")
	}
	ub.WriteString("\n【单讲目录】\n")
	maxItems := len(articles)
	if maxItems > 80 {
		maxItems = 80
	}
	validEnids := make(map[string]string, len(articles))
	for i := 0; i < maxItems; i++ {
		a := articles[i]
		validEnids[a.Enid] = a.Title
		line := fmt.Sprintf("%d. [%s] %s", i+1, a.Enid, a.Title)
		if sum := strings.TrimSpace(a.Summary); sum != "" {
			line += " — " + ai.TruncateRunes(sum, 60)
		}
		ub.WriteString(line + "\n")
	}
	ub.WriteString("\n请输出纯 JSON 课程导航图。")

	raw, err := s.aiSvc.StreamTarget(runCtx, target, sys, []ai.Message{{Role: "user", Content: ub.String()}}, target.Protocol == "cli", nil)
	if err != nil {
		return courseMapResponse{}, false
	}
	sRaw := strings.TrimSpace(raw)
	if start := strings.IndexByte(sRaw, '{'); start >= 0 {
		if end := strings.LastIndexByte(sRaw, '}'); end > start {
			sRaw = sRaw[start : end+1]
		}
	}
	var parsed struct {
		Clusters  []courseMapCluster   `json:"clusters"`
		QuickPath []courseMapQuickStep `json:"quickPath"`
	}
	if err := json.Unmarshal([]byte(sRaw), &parsed); err != nil || len(parsed.Clusters) == 0 {
		return courseMapResponse{}, false
	}
	for i := range parsed.QuickPath {
		if parsed.QuickPath[i].Title == "" {
			parsed.QuickPath[i].Title = validEnids[parsed.QuickPath[i].LessonEnid]
		}
	}
	if parsed.QuickPath == nil {
		parsed.QuickPath = []courseMapQuickStep{}
	}
	return courseMapResponse{
		CourseEnid:  enid,
		CourseTitle: courseTitle,
		Goal:        goal,
		Clusters:    parsed.Clusters,
		QuickPath:   parsed.QuickPath,
	}, true
}

func buildFallbackCourseMap(enid, courseTitle, goal string, articles []db.ArticleRow) courseMapResponse {
	// 按章节或均分聚合成 3~5 个模块
	n := len(articles)
	clusterCount := 3
	if n >= 16 {
		clusterCount = 4
	}
	if n >= 30 {
		clusterCount = 5
	}
	if n < clusterCount {
		clusterCount = n
	}
	chunkSize := (n + clusterCount - 1) / clusterCount
	clusters := make([]courseMapCluster, 0, clusterCount)
	for i := 0; i < n; i += chunkSize {
		end := i + chunkSize
		if end > n {
			end = n
		}
		seg := articles[i:end]
		enids := make([]string, 0, len(seg))
		for _, a := range seg {
			enids = append(enids, a.Enid)
		}
		idx := len(clusters) + 1
		title := fmt.Sprintf("模块 %d · %s", idx, ai.TruncateRunes(seg[0].Title, 18))
		summary := fmt.Sprintf("包含第 %d–%d 讲（共 %d 讲），从「%s」展开。", i+1, end, len(seg), ai.TruncateRunes(seg[0].Title, 24))
		clusters = append(clusters, courseMapCluster{
			Title:       title,
			Summary:     summary,
			LessonEnids: enids,
		})
	}

	quick := make([]courseMapQuickStep, 0, 4)
	pickIdx := []int{0}
	if n >= 3 {
		pickIdx = append(pickIdx, n/3)
	}
	if n >= 5 {
		pickIdx = append(pickIdx, (2*n)/3)
	}
	if n >= 2 {
		pickIdx = append(pickIdx, n-1)
	}
	seen := map[int]bool{}
	reasons := []string{
		"开篇定调，建立整门课的核心视角与地图",
		"中段核心方法论，承上启下的关键一讲",
		"进阶实战与高阶迁移，打通知识闭环",
		"收官总结，串联全课体系并沉淀行动原则",
	}
	for ri, idx := range pickIdx {
		if idx < 0 || idx >= n || seen[idx] {
			continue
		}
		seen[idx] = true
		reason := reasons[ri%len(reasons)]
		if goal != "" {
			reason = fmt.Sprintf("贴合目标「%s」：%s", ai.TruncateRunes(goal, 16), reason)
		}
		quick = append(quick, courseMapQuickStep{
			LessonEnid: articles[idx].Enid,
			Title:      articles[idx].Title,
			Reason:     reason,
		})
	}

	return courseMapResponse{
		CourseEnid:  enid,
		CourseTitle: courseTitle,
		Goal:        goal,
		Clusters:    clusters,
		QuickPath:   quick,
		IsFallback:  true,
	}
}

// ───────────────────────── 模块 5：《每周认知复盘》 ─────────────────────────

type weeklyDigestResponse struct {
	WeekKey             string              `json:"weekKey"`
	StartDate           string              `json:"startDate"`
	EndDate             string              `json:"endDate"`
	TotalSeconds        int                 `json:"totalSeconds"`
	ActiveDays          int                 `json:"activeDays"`
	LessonsStudied      int                 `json:"lessonsStudied"`
	HighlightsAdded     int                 `json:"highlightsAdded"`
	NotesAdded          int                 `json:"notesAdded"`
	ActionsCompleted    int                 `json:"actionsCompleted"`
	ActionsOpen         int                 `json:"actionsOpen"`
	SummaryMarkdown     string              `json:"summaryMarkdown"`
	RecentLessons       []db.WeeklyLesson   `json:"recentLessons"`
	OpenActions         []db.ActionItem     `json:"openActions"`
	RecommendedFinishUp []db.WeeklyFinishUp `json:"recommendedFinishUp"`
	IsFallback          bool                `json:"isFallback,omitempty"`
	UpdatedAt           int64               `json:"updatedAt"`
}

func (s *Server) handleWeeklyDigest(w http.ResponseWriter, r *http.Request) {
	refresh := r.URL.Query().Get("refresh") == "1"
	var providerID, model string
	if r.Method == http.MethodPost {
		var body struct {
			Refresh    bool   `json:"refresh"`
			ProviderID string `json:"providerId"`
			Model      string `json:"model"`
		}
		if decodeJSON(r, &body) == nil {
			if body.Refresh {
				refresh = true
			}
			providerID = body.ProviderID
			model = body.Model
		}
	}

	var expectedUID, scope, cacheKey string
	var metrics db.WeeklyRawMetrics
	var cachedResp *weeklyDigestResponse
	if err := s.withAccountReadLock(func() error {
		expectedUID = s.activeUID()
		var sErr error
		scope, sErr = s.db.LearningScope()
		if sErr != nil {
			return sErr
		}
		metrics, sErr = s.db.CollectWeeklyMetrics()
		if sErr != nil {
			return sErr
		}
		cacheKey = scope + ":" + metrics.WeekKey
		if !refresh {
			if raw, _, _, ok, err := s.db.GetEntityCache("weekly_digest", cacheKey); err == nil && ok && strings.TrimSpace(raw) != "" {
				var cached weeklyDigestResponse
				if json.Unmarshal([]byte(raw), &cached) == nil && strings.TrimSpace(cached.SummaryMarkdown) != "" {
					cachedResp = &cached
				}
			}
		}
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "汇总本周学习数据失败")
		return
	}

	out := weeklyDigestResponse{
		WeekKey:             metrics.WeekKey,
		StartDate:           metrics.StartDate,
		EndDate:             metrics.EndDate,
		TotalSeconds:        metrics.TotalSeconds,
		ActiveDays:          metrics.ActiveDays,
		LessonsStudied:      metrics.LessonsStudied,
		HighlightsAdded:     metrics.HighlightsAdded,
		NotesAdded:          metrics.NotesAdded,
		ActionsCompleted:    metrics.ActionsCompleted,
		ActionsOpen:         metrics.ActionsOpen,
		RecentLessons:       metrics.RecentLessons,
		OpenActions:         metrics.OpenActions,
		RecommendedFinishUp: metrics.RecommendedFinishUp,
		UpdatedAt:           s.db.Now().Unix(),
	}

	if cachedResp != nil {
		out.SummaryMarkdown, out.IsFallback, out.UpdatedAt = cachedResp.SummaryMarkdown, cachedResp.IsFallback, cachedResp.UpdatedAt
		if out.IsFallback {
			out.SummaryMarkdown = buildFallbackWeeklyDigest(metrics)
		}
		writeOK(w, out)
		return
	}

	target := s.resolveAITarget(r.Context(), ai.ScenarioGuide, providerID, model)
	if target.Ready {
		if md, ok := s.generateWeeklyDigestWithAI(r.Context(), target, metrics); ok {
			out.SummaryMarkdown = md
		}
	}
	if strings.TrimSpace(out.SummaryMarkdown) == "" {
		out.SummaryMarkdown = buildFallbackWeeklyDigest(metrics)
		out.IsFallback = true
	}

	if raw, err := json.Marshal(out); err == nil {
		if err := s.withAccountWriteCheck(expectedUID, func() error {
			return s.db.PutEntityCache("weekly_digest", cacheKey, string(raw), 0)
		}); errors.Is(err, errAccountChanged) {
			writeErr(w, http.StatusConflict, "account_changed", "账号已切换，请重试")
			return
		}
	}
	writeOK(w, out)
}

func (s *Server) generateWeeklyDigestWithAI(ctx context.Context, target ai.ResolvedTarget, m db.WeeklyRawMetrics) (string, bool) {
	runCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	sys := ai.InjectMemoryPrompt(
		"你是「细品得到」的个人终身学习复盘教练。请根据用户近 7 天的真实学习数据，写一段温和、务实、不煽情、有洞察的《每周认知复盘》（中文 Markdown，260~450 字），包含：\n"+
			"1. **本周学习节奏与亮点**\n2. **认知沉淀与主题脉络**（结合近期单讲与划线）\n3. **下周轻量化收尾与行动建议**（结合待执行行动项与未完结课程）",
		s.cfg.DataDir,
	)
	var ub strings.Builder
	ub.WriteString(fmt.Sprintf("统计周期：%s 至 %s（%s）\n", m.StartDate, m.EndDate, m.WeekKey))
	ub.WriteString(fmt.Sprintf("学习时长：%d 分钟（活跃 %d 天）｜新学单讲：%d 讲｜新增划线：%d 条（含笔记 %d 条）｜行动项：已完成 %d / 待执行 %d\n\n",
		m.TotalSeconds/60, m.ActiveDays, m.LessonsStudied, m.HighlightsAdded, m.NotesAdded, m.ActionsCompleted, m.ActionsOpen))
	if len(m.RecentLessons) > 0 {
		ub.WriteString("【本周学习单讲】\n")
		for _, l := range m.RecentLessons {
			ub.WriteString(fmt.Sprintf("- 《%s》· %s\n", nz(l.ProductTitle, "课程"), l.Title))
		}
		ub.WriteString("\n")
	}
	if len(m.RecentHighlights) > 0 {
		ub.WriteString("【本周代表性划线/笔记】\n")
		for i, h := range m.RecentHighlights {
			if i >= 6 {
				break
			}
			ub.WriteString("- " + ai.TruncateRunes(h.Text, 80))
			if strings.TrimSpace(h.Note) != "" {
				ub.WriteString("（想法：" + ai.TruncateRunes(h.Note, 50) + "）")
			}
			ub.WriteString("\n")
		}
		ub.WriteString("\n")
	}
	if len(m.RecommendedFinishUp) > 0 {
		ub.WriteString("【待收尾课程】\n")
		for _, f := range m.RecommendedFinishUp {
			ub.WriteString(fmt.Sprintf("- 《%s》（进度 %d%%）\n", f.Title, f.Progress))
		}
	}

	raw, err := s.aiSvc.StreamTarget(runCtx, target, sys, []ai.Message{{Role: "user", Content: ub.String()}}, false, nil)
	if err != nil || strings.TrimSpace(raw) == "" {
		return "", false
	}
	return strings.TrimSpace(raw), true
}

func buildFallbackWeeklyDigest(m db.WeeklyRawMetrics) string {
	var b strings.Builder
	mins := m.TotalSeconds / 60
	b.WriteString(fmt.Sprintf("### %s 认知复盘（%s ~ %s）\n\n", m.WeekKey, m.StartDate, m.EndDate))
	b.WriteString(fmt.Sprintf("- **学习节奏**：本周共投入 **%d 分钟**（活跃 **%d 天**），研读了 **%d 讲**内容。\n", mins, m.ActiveDays, m.LessonsStudied))
	b.WriteString(fmt.Sprintf("- **知识沉淀**：新增 **%d 条划线**（其中 **%d 条**附带个人思考），完成 **%d 条**行动项，当前还有 **%d 条**待实践行动。\n",
		m.HighlightsAdded, m.NotesAdded, m.ActionsCompleted, m.ActionsOpen))
	if len(m.RecommendedFinishUp) > 0 {
		b.WriteString("\n**下周推荐收尾**：\n")
		for i, f := range m.RecommendedFinishUp {
			if i >= 3 {
				break
			}
			b.WriteString(fmt.Sprintf("- 《%s》（当前进度 %d%%）\n", f.Title, f.Progress))
		}
	}
	if len(m.OpenActions) > 0 {
		b.WriteString("\n**待推进的行动清单**：\n")
		for i, a := range m.OpenActions {
			if i >= 3 {
				break
			}
			b.WriteString("- " + a.Text + "\n")
		}
	}
	return b.String()
}

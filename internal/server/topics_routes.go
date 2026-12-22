package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/brain"
	"dedao-learn/internal/db"
)

// ───── 专题研究本（NotebookLM 模式）─────

const (
	topicContextBudget  = 24000 // 单次专题问答 / 演进的资料上下文总字数上限
	topicPerSourceLimit = 6000
)

func (s *Server) registerTopicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/topics", s.accountHandler(s.handleListTopics, false))
	mux.HandleFunc("POST /api/topics", s.accountHandler(s.handleCreateTopic, false))
	mux.HandleFunc("GET /api/topics/{id}", s.accountHandler(s.handleGetTopic, false))
	mux.HandleFunc("PATCH /api/topics/{id}", s.accountHandler(s.handlePatchTopic, false))
	mux.HandleFunc("DELETE /api/topics/{id}", s.accountHandler(s.handleDeleteTopic, false))
	mux.HandleFunc("POST /api/topics/{id}/sources", s.accountHandler(s.handleAddTopicSource, false))
	mux.HandleFunc("DELETE /api/topics/{id}/sources/{sourceId}", s.accountHandler(s.handleDeleteTopicSource, false))
	mux.HandleFunc("POST /api/topics/{id}/ask", s.handleTopicAsk)
	mux.HandleFunc("POST /api/topics/{id}/synthesize", s.handleTopicSynthesize)
}

func writeTopicErr(w http.ResponseWriter, err error, fallback string) {
	if errors.Is(err, db.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "专题或资料不存在")
		return
	}
	writeErr(w, http.StatusBadRequest, "bad_request", nz(errString(err), fallback))
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (s *Server) handleListTopics(w http.ResponseWriter, _ *http.Request) {
	list, err := s.db.ListStudyTopics()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取专题列表失败")
		return
	}
	writeOK(w, map[string]any{"topics": list})
}

func (s *Server) handleCreateTopic(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title       string                `json:"title"`
		Description string                `json:"description"`
		Sources     []db.StudyTopicSource `json:"sources"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的专题参数")
		return
	}
	t, err := s.db.CreateStudyTopic(req.Title, req.Description)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	for _, src := range req.Sources {
		src.TopicID = t.ID
		_, _ = s.db.AddStudyTopicSource(s.enrichTopicSource(src))
	}
	s.writeTopicDetail(w, t.ID)
}

type topicDetailDTO struct {
	db.StudyTopic
	Sources []db.StudyTopicSource `json:"sources"`
	Threads []db.AIThread         `json:"threads"`
}

func (s *Server) writeTopicDetail(w http.ResponseWriter, id string) {
	t, err := s.db.GetStudyTopic(id)
	if err != nil {
		writeTopicErr(w, err, "读取专题失败")
		return
	}
	sources, _ := s.db.ListStudyTopicSources(id)
	threads, _ := s.db.ListAIThreads("topic", id, 50)
	if sources == nil {
		sources = []db.StudyTopicSource{}
	}
	if threads == nil {
		threads = []db.AIThread{}
	}
	writeOK(w, topicDetailDTO{StudyTopic: t, Sources: sources, Threads: threads})
}

func (s *Server) handleGetTopic(w http.ResponseWriter, r *http.Request) {
	s.writeTopicDetail(w, r.PathValue("id"))
}

func (s *Server) handlePatchTopic(w http.ResponseWriter, r *http.Request) {
	var p db.StudyTopicPatch
	if err := decodeJSON(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的专题更新参数")
		return
	}
	if _, err := s.db.UpdateStudyTopic(r.PathValue("id"), p); err != nil {
		writeTopicErr(w, err, "更新专题失败")
		return
	}
	s.writeTopicDetail(w, r.PathValue("id"))
}

func (s *Server) handleDeleteTopic(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.db.DeleteStudyTopic(id); err != nil {
		writeTopicErr(w, err, "删除专题失败")
		return
	}
	writeOK(w, map[string]any{"deleted": true, "id": id})
}

// enrichTopicSource 根据本地缓存补全资料标题 / 作者 / 摘要（只读本地，不触网）。
func (s *Server) enrichTopicSource(src db.StudyTopicSource) db.StudyTopicSource {
	kind := strings.TrimSpace(src.SourceKind)
	switch kind {
	case "lesson", "odob":
		lk := nz(strings.TrimSpace(src.LessonKind), map[bool]string{true: "odob", false: "course"}[kind == "odob"])
		src.LessonKind = lk
		if a, err := s.lookupArticle(lk, strings.TrimSpace(src.LessonEnid)); err == nil {
			src.Title = nz(strings.TrimSpace(src.Title), a.Title)
			src.ProductEnid = nz(strings.TrimSpace(src.ProductEnid), a.ProductEnid)
			if strings.TrimSpace(src.Snippet) == "" {
				src.Snippet = ai.TruncateRunes(nz(strings.TrimSpace(a.Summary), strings.TrimSpace(a.PlainText)), 140)
			}
		}
	case "ebook_chapter":
		src.LessonKind = "ebook"
		if ch, err := s.db.GetEbookChapterText(strings.TrimSpace(src.ProductEnid), strings.TrimSpace(src.LessonEnid)); err == nil {
			src.Title = nz(strings.TrimSpace(src.Title), strings.Trim(ch.BookTitle+" · "+ch.ChapterTitle, " ·"))
			src.Author = nz(strings.TrimSpace(src.Author), ch.Author)
			if strings.TrimSpace(src.Snippet) == "" {
				src.Snippet = ai.TruncateRunes(ch.PlainText, 140)
			}
		}
	case "highlight":
		// 约定：highlight 资料的 lessonEnid 可传划线 id（若可解析则补全）
		if h, err := s.db.GetHighlight(strings.TrimSpace(src.LessonEnid)); err == nil {
			src.ProductEnid = nz(strings.TrimSpace(src.ProductEnid), h.ProductEnid)
			src.LessonKind = nz(strings.TrimSpace(src.LessonKind), h.LessonKind)
			src.LessonEnid = h.LessonEnid
			src.Title = nz(strings.TrimSpace(src.Title), strings.Trim(h.ProductTitle+" · "+h.LessonTitle, " ·"))
			src.Author = nz(strings.TrimSpace(src.Author), h.Author)
			if strings.TrimSpace(src.Snippet) == "" {
				src.Snippet = strings.TrimSpace(h.Text)
				if n := strings.TrimSpace(h.Note); n != "" {
					src.Snippet += "\n我的笔记：" + n
				}
			}
		}
	}
	if pe := strings.TrimSpace(src.ProductEnid); pe != "" && (strings.TrimSpace(src.Title) == "" || strings.TrimSpace(src.Author) == "") {
		if p, err := s.db.GetProduct(pe); err == nil {
			src.Title = nz(strings.TrimSpace(src.Title), p.Title)
			src.Author = nz(strings.TrimSpace(src.Author), p.Author)
			if (kind == "course" || kind == "ebook") && strings.TrimSpace(src.Snippet) == "" {
				src.Snippet = ai.TruncateRunes(p.Intro, 140)
			}
		}
	}
	return src
}

func (s *Server) handleAddTopicSource(w http.ResponseWriter, r *http.Request) {
	topicID := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		db.StudyTopicSource
		Sources []db.StudyTopicSource `json:"sources"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的资料参数")
		return
	}
	batch := req.Sources
	if len(batch) == 0 {
		batch = []db.StudyTopicSource{req.StudyTopicSource}
	}
	added := make([]db.StudyTopicSource, 0, len(batch))
	for _, src := range batch {
		src.TopicID = topicID
		out, err := s.db.AddStudyTopicSource(s.enrichTopicSource(src))
		if err != nil {
			writeTopicErr(w, err, "添加资料失败")
			return
		}
		added = append(added, out)
	}
	sources, _ := s.db.ListStudyTopicSources(topicID)
	writeOK(w, map[string]any{"added": added, "sources": sources})
}

func (s *Server) handleDeleteTopicSource(w http.ResponseWriter, r *http.Request) {
	topicID := strings.TrimSpace(r.PathValue("id"))
	if err := s.db.DeleteStudyTopicSource(topicID, r.PathValue("sourceId")); err != nil {
		writeTopicErr(w, err, "移除资料失败")
		return
	}
	sources, _ := s.db.ListStudyTopicSources(topicID)
	writeOK(w, map[string]any{"deleted": true, "sources": sources})
}

// topicSourceFullText 读取单条资料全文（课程/电子书整本资料返回空，交由问题导向检索）。
func (s *Server) topicSourceFullText(src db.StudyTopicSource) string {
	switch src.SourceKind {
	case "lesson", "odob":
		lk := nz(src.LessonKind, "course")
		if src.SourceKind == "odob" {
			lk = "odob"
		}
		if a, err := s.lookupArticle(lk, src.LessonEnid); err == nil {
			return nz(strings.TrimSpace(a.PlainText), strings.TrimSpace(a.Summary))
		}
	case "ebook_chapter":
		if ch, err := s.db.GetEbookChapterText(src.ProductEnid, src.LessonEnid); err == nil {
			return ch.PlainText
		}
		return s.db.ExtractCachedEbookChapterText(src.ProductEnid, src.LessonEnid)
	case "highlight", "note":
		return src.Snippet
	}
	return ""
}

// buildTopicContext 组装专题资料上下文与可点击引用：单讲 / 章节 / 划线 / 笔记读全文，整门课程 / 整本书按问题导向检索 Top 片段。
func (s *Server) buildTopicContext(topic db.StudyTopic, sources []db.StudyTopicSource, question string) (string, []brain.AskCitation) {
	citations := make([]brain.AskCitation, 0, len(sources)+8)
	var b strings.Builder
	budget := topicContextBudget
	perSource := topicPerSourceLimit
	if n := len(sources); n > 0 && topicContextBudget/n < perSource {
		perSource = topicContextBudget / n
		if perSource < 800 {
			perSource = 800
		}
	}
	var wholeProducts []string
	prodTitles := map[string]string{}
	for _, src := range sources {
		if src.SourceKind == "course" || src.SourceKind == "ebook" {
			if src.ProductEnid != "" {
				wholeProducts = append(wholeProducts, src.ProductEnid)
				prodTitles[src.ProductEnid] = src.Title
			}
			continue
		}
		text := strings.TrimSpace(s.topicSourceFullText(src))
		if text == "" {
			text = strings.TrimSpace(src.Snippet)
		}
		if text == "" || budget <= 0 {
			continue
		}
		clip := ai.TruncateRunes(text, minIntSrv(perSource, budget))
		budget -= len([]rune(clip))
		idx := len(citations) + 1
		prodTitle := ""
		if src.ProductEnid != "" {
			if p, err := s.db.GetProduct(src.ProductEnid); err == nil {
				prodTitle = p.Title
			}
		}
		kind := src.SourceKind
		if kind == "lesson" || kind == "odob" {
			kind = "article"
		} else if kind == "ebook_chapter" {
			kind = "ebook"
		}
		citations = append(citations, brain.AskCitation{
			Index: idx, Kind: kind, ID: src.ID, ProductEnid: src.ProductEnid, ProductTitle: prodTitle,
			LessonKind: src.LessonKind, LessonEnid: src.LessonEnid, LessonTitle: src.Title, Author: src.Author,
			Snippet: ai.TruncateRunes(text, 200), Score: 100,
		})
		b.WriteString(fmt.Sprintf("[%d] %s", idx, src.Title))
		if src.Author != "" {
			b.WriteString("（" + src.Author + "）")
		}
		b.WriteString("\n" + clip + "\n\n")
	}
	if len(wholeProducts) > 0 && budget > 0 {
		q := strings.TrimSpace(question)
		if q == "" {
			q = topic.Title + " " + topic.Description
		}
		hits, _ := brain.RetrieveForAsk(s.db, q, wholeProducts, 12)
		for _, h := range hits {
			if budget <= 0 {
				break
			}
			idx := len(citations) + 1
			h.Index = idx
			if h.ProductTitle == "" {
				h.ProductTitle = prodTitles[h.ProductEnid]
			}
			citations = append(citations, h)
			src := nz(h.ProductTitle, h.ProductEnid)
			if h.LessonTitle != "" {
				src += " · " + h.LessonTitle
			}
			clip := ai.TruncateRunes(h.Snippet, minIntSrv(1200, budget))
			budget -= len([]rune(clip))
			b.WriteString(fmt.Sprintf("[%d] %s\n%s\n\n", idx, src, clip))
		}
	}
	return b.String(), citations
}

func minIntSrv(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *Server) handleTopicAsk(w http.ResponseWriter, r *http.Request) {
	topicID := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		Question   string       `json:"question"`
		History    []ai.Message `json:"history"`
		ThreadID   string       `json:"threadId"`
		NewThread  bool         `json:"newThread"`
		ProviderID string       `json:"providerId"`
		Model      string       `json:"model"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的专题提问")
		return
	}
	q := strings.TrimSpace(req.Question)
	if q == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "提问内容不能为空")
		return
	}
	var expectedUID string
	var topic db.StudyTopic
	var sources []db.StudyTopicSource
	threadID := strings.TrimSpace(req.ThreadID)
	var prior []db.AIThreadMessage
	var ctxText string
	var citations []brain.AskCitation

	if err := s.withAccountReadLock(func() error {
		expectedUID = s.activeUID()
		var tErr error
		topic, tErr = s.db.GetStudyTopic(topicID)
		if tErr != nil {
			return tErr
		}
		sources, _ = s.db.ListStudyTopicSources(topicID)
		// 选定对话线程：显式 threadId > 最近一次专题对话（除非 newThread）
		if threadID != "" {
			if th, err := s.db.GetAIThread(threadID); err == nil && th.Kind == "topic" && th.TargetKey == topicID {
				prior = th.Messages
			} else {
				threadID = ""
			}
		}
		if threadID == "" && !req.NewThread {
			if ths, err := s.db.ListAIThreads("topic", topicID, 1); err == nil && len(ths) > 0 {
				threadID = ths[0].ID
				prior = ths[0].Messages
			}
		}
		ctxText, citations = s.buildTopicContext(topic, sources, q)
		return nil
	}); err != nil {
		writeTopicErr(w, err, "读取专题失败")
		return
	}

	fl := prepareSSE(w)
	if err := writeSSEEvent(w, fl, map[string]any{"citations": citations, "sourceCount": len(sources)}); err != nil {
		return
	}
	finish := func(answer string) {
		done := map[string]any{"done": true}
		if strings.TrimSpace(answer) != "" {
			_ = s.withAccountWriteCheck(expectedUID, func() error {
				var tid string
				if threadID == "" {
					tid = s.persistThreadTurn("", "topic", topicID, q, answer, citations, nil)
					if tid != "" {
						_, _ = s.db.UpdateAIThread(tid, db.AIThreadPatch{Title: strPtr(topic.Title + " · " + ai.TruncateRunes(q, 24))})
					}
				} else {
					tid = s.persistThreadTurn(threadID, "topic", topicID, q, answer, citations, nil)
				}
				if tid != "" {
					done["threadId"] = tid
				}
				s.db.TouchStudyTopic(topicID)
				return nil
			})
		}
		_ = writeSSEEvent(w, fl, done)
	}

	target := s.resolveAITarget(r.Context(), ai.ScenarioChat, req.ProviderID, req.Model)
	if !target.Ready {
		fb := buildTopicAskFallback(topic, q, citations)
		_ = writeSSEEvent(w, fl, map[string]any{"delta": fb, "isFallback": true})
		finish(fb)
		return
	}
	var sys strings.Builder
	sys.WriteString("你是「细品得到」专题研究本的研究助理（NotebookLM 模式）。用户正在围绕一个专题做深度研究，下方是用户亲自挑选进专题资料篮的课程文稿、电子书章节、划线与笔记。\n")
	sys.WriteString("请严格以这些资料为依据作答：跨资料比较、合成洞见、指出资料之间的共识与张力；引用时使用 [1][2] 标注编号；资料没有覆盖的部分要明确说明，并可给出通用知识补充（需标注「资料外」）。输出中文 Markdown。\n\n")
	sys.WriteString("【专题】" + topic.Title + "\n")
	if topic.Description != "" {
		sys.WriteString("【研究问题 / 描述】" + topic.Description + "\n")
	}
	if ld := strings.TrimSpace(topic.LivingDoc); ld != "" {
		sys.WriteString("\n【当前专题认知活文档（节选）】\n" + ai.TruncateRunes(ld, 3000) + "\n")
	}
	if ctxText == "" {
		sys.WriteString("\n（专题资料篮暂为空或资料尚未缓存正文，请坦诚说明并给出添加资料的建议。）\n")
	} else {
		sys.WriteString("\n【专题资料】\n" + ctxText)
	}
	var msgs []ai.Message
	history := req.History
	if len(history) == 0 && len(prior) > 0 {
		start := 0
		if len(prior) > 10 {
			start = len(prior) - 10
		}
		for _, m := range prior[start:] {
			history = append(history, ai.Message{Role: m.Role, Content: m.Content})
		}
	}
	for _, m := range history {
		role := strings.TrimSpace(m.Role)
		if (role == "user" || role == "assistant") && strings.TrimSpace(m.Content) != "" {
			msgs = append(msgs, ai.Message{Role: role, Content: ai.TruncateRunes(m.Content, 4000)})
		}
	}
	msgs = append(msgs, ai.Message{Role: "user", Content: q})
	var answer strings.Builder
	_, err := s.aiSvc.StreamTarget(r.Context(), target, ai.InjectMemoryPrompt(sys.String(), s.cfg.DataDir), msgs, false, func(delta string) error {
		answer.WriteString(delta)
		return writeSSEEvent(w, fl, map[string]any{"delta": delta})
	})
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		if answer.Len() == 0 {
			fb := buildTopicAskFallback(topic, q, citations)
			_ = writeSSEEvent(w, fl, map[string]any{"delta": fb, "isFallback": true})
			finish(fb)
			return
		}
		_ = writeSSEEvent(w, fl, map[string]any{"error": err.Error()})
		return
	}
	finish(answer.String())
}

func strPtr(s string) *string { return &s }

func buildTopicAskFallback(topic db.StudyTopic, q string, citations []brain.AskCitation) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("### 专题「%s」· 关于「%s」的资料对照\n\n", topic.Title, q))
	if len(citations) == 0 {
		b.WriteString("专题资料篮还是空的（或资料尚未缓存正文）。先把相关课程单讲、电子书章节或划线加入资料篮，再来提问。\n")
		return b.String()
	}
	b.WriteString("> 当前尚未配置可用 AI 模型，已零消耗列出专题资料中与问题最相关的原文片段；配置模型后可获得跨资料深度合成回答。\n\n")
	for _, c := range citations {
		src := nz(c.LessonTitle, c.ProductTitle)
		if c.ProductTitle != "" && c.LessonTitle != "" && !strings.Contains(c.LessonTitle, c.ProductTitle) {
			src = c.ProductTitle + " · " + c.LessonTitle
		}
		b.WriteString(fmt.Sprintf("- **[%d] %s**\n  > %s\n\n", c.Index, src, strings.ReplaceAll(ai.TruncateRunes(strings.TrimSpace(c.Snippet), 160), "\n", " ")))
	}
	return b.String()
}

func (s *Server) handleTopicSynthesize(w http.ResponseWriter, r *http.Request) {
	topicID := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		Instruction string `json:"instruction"`
		ProviderID  string `json:"providerId"`
		Model       string `json:"model"`
	}
	_ = decodeJSON(r, &req)
	var expectedUID string
	var topic db.StudyTopic
	var sources []db.StudyTopicSource
	var ctxText string
	var citations []brain.AskCitation
	var recent []string
	if err := s.withAccountReadLock(func() error {
		expectedUID = s.activeUID()
		var tErr error
		topic, tErr = s.db.GetStudyTopic(topicID)
		if tErr != nil {
			return tErr
		}
		sources, _ = s.db.ListStudyTopicSources(topicID)
		ctxText, citations = s.buildTopicContext(topic, sources, topic.Title+" "+topic.Description)
		if ths, err := s.db.ListAIThreads("topic", topicID, 3); err == nil {
			for _, th := range ths {
				msgs := th.Messages
				if len(msgs) > 6 {
					msgs = msgs[len(msgs)-6:]
				}
				for _, m := range msgs {
					label := "问"
					if m.Role == "assistant" {
						label = "答"
					}
					recent = append(recent, label+"："+ai.TruncateRunes(m.Content, 600))
				}
			}
		}
		return nil
	}); err != nil {
		writeTopicErr(w, err, "读取专题失败")
		return
	}

	var doc string
	isFallback := false
	modelLabel := ""
	target := s.resolveAITarget(r.Context(), ai.ScenarioGuide, req.ProviderID, req.Model)
	if target.Ready && (ctxText != "" || len(recent) > 0 || strings.TrimSpace(topic.LivingDoc) != "") {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
		var sys strings.Builder
		sys.WriteString("你是「细品得到」专题研究本的知识架构师。请基于专题资料、现有《专题认知活文档》与近期研究对话，演进生成新版《专题认知活文档》。\n")
		sys.WriteString("要求：保留旧版仍然成立的洞见，吸收新资料与对话中的新认知，修正被推翻的观点；结构为 Markdown：\n")
		sys.WriteString("# 专题名\n## 一句话核心认知\n## 关键概念与思维模型\n## 跨资料共识\n## 分歧与张力\n## 我的行动原则\n## 待探索问题\n")
		sys.WriteString("引用资料时用 [n] 标注编号。只输出活文档 Markdown 本身。")
		var ub strings.Builder
		ub.WriteString("【专题】" + topic.Title + "\n")
		if topic.Description != "" {
			ub.WriteString("【描述】" + topic.Description + "\n")
		}
		if strings.TrimSpace(req.Instruction) != "" {
			ub.WriteString("【本次演进要求】" + strings.TrimSpace(req.Instruction) + "\n")
		}
		if ld := strings.TrimSpace(topic.LivingDoc); ld != "" {
			ub.WriteString("\n【现有活文档】\n" + ai.TruncateRunes(ld, 8000) + "\n")
		}
		if ctxText != "" {
			ub.WriteString("\n【专题资料】\n" + ctxText)
		}
		if len(recent) > 0 {
			ub.WriteString("\n【近期研究对话】\n" + strings.Join(recent, "\n") + "\n")
		}
		raw, err := s.aiSvc.StreamTarget(ctx, target, ai.InjectMemoryPrompt(sys.String(), s.cfg.DataDir), []ai.Message{{Role: "user", Content: ub.String()}}, false, nil)
		cancel()
		if err == nil && strings.TrimSpace(raw) != "" {
			doc = strings.TrimSpace(raw)
			modelLabel = target.Label()
		} else if r.Context().Err() != nil {
			return
		}
	}
	if doc == "" {
		doc = buildFallbackLivingDoc(topic, sources, recent)
		isFallback = true
	}
	var updated db.StudyTopic
	if err := s.withAccountWriteCheck(expectedUID, func() error {
		var uErr error
		updated, uErr = s.db.UpdateStudyTopic(topicID, db.StudyTopicPatch{LivingDoc: &doc})
		return uErr
	}); err != nil {
		if errors.Is(err, errAccountChanged) {
			writeErr(w, http.StatusConflict, "account_changed", "账号已切换，未覆盖新账号专题")
			return
		}
		writeTopicErr(w, err, "保存活文档失败")
		return
	}
	writeOK(w, map[string]any{"topic": updated, "livingDoc": doc, "isFallback": isFallback, "modelLabel": modelLabel, "citations": citations})
}

func buildFallbackLivingDoc(topic db.StudyTopic, sources []db.StudyTopicSource, recent []string) string {
	var b strings.Builder
	b.WriteString("# " + topic.Title + "\n\n")
	b.WriteString("> 本地结构化汇总（配置 AI 模型后可一键演进为深度合成的专题认知活文档）· 更新于 " + time.Now().Format("2006-01-02 15:04") + "\n\n")
	b.WriteString("## 研究问题\n")
	b.WriteString(nz(strings.TrimSpace(topic.Description), "（尚未填写专题描述）") + "\n\n")
	b.WriteString("## 资料地图\n")
	if len(sources) == 0 {
		b.WriteString("- 资料篮为空，先添加课程单讲、电子书章节或划线。\n")
	}
	kindLabel := map[string]string{"course": "课程", "lesson": "单讲", "odob": "听书", "ebook": "电子书", "ebook_chapter": "电子书章节", "highlight": "划线", "note": "笔记"}
	for i, s := range sources {
		line := fmt.Sprintf("%d. 【%s】%s", i+1, nz(kindLabel[s.SourceKind], s.SourceKind), s.Title)
		if s.Author != "" {
			line += "（" + s.Author + "）"
		}
		b.WriteString(line + "\n")
		if sn := strings.TrimSpace(s.Snippet); sn != "" {
			b.WriteString("   > " + strings.ReplaceAll(ai.TruncateRunes(sn, 120), "\n", " ") + "\n")
		}
	}
	b.WriteString("\n## 近期研究对话要点\n")
	if len(recent) == 0 {
		b.WriteString("- 暂无对话，可在右侧围绕专题提问。\n")
	}
	for _, r := range recent {
		if strings.HasPrefix(r, "答") {
			b.WriteString("- " + strings.ReplaceAll(ai.TruncateRunes(r, 160), "\n", " ") + "\n")
		}
	}
	if ld := strings.TrimSpace(topic.LivingDoc); ld != "" && !strings.Contains(ld, "本地结构化汇总") {
		b.WriteString("\n## 上一版活文档\n\n" + ld + "\n")
	}
	b.WriteString("\n## 待探索问题\n- 这些资料之间最大的分歧是什么？\n- 哪一条结论可以在本周转化为一个具体行动？\n")
	return b.String()
}

package server

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/brain"
	"dedao-learn/internal/db"
)

// ───── 个人思维模型库 & 决策诊断台 ─────

func (s *Server) registerModelRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/models", s.accountHandler(s.handleListModels, false))
	mux.HandleFunc("POST /api/models", s.accountHandler(s.handleCreateModel, false))
	mux.HandleFunc("POST /api/models/extract", s.handleExtractModels)
	mux.HandleFunc("POST /api/models/diagnose", s.handleDiagnose)
	mux.HandleFunc("PATCH /api/models/{id}", s.accountHandler(s.handlePatchModel, false))
	mux.HandleFunc("DELETE /api/models/{id}", s.accountHandler(s.handleDeleteModel, false))
}

func (s *Server) handleListModels(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := s.db.ListMentalModels(q.Get("q"), q.Get("category"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取思维模型库失败")
		return
	}
	writeOK(w, map[string]any{"models": list, "categories": s.db.ListMentalModelCategories()})
}

func (s *Server) handleCreateModel(w http.ResponseWriter, r *http.Request) {
	var req db.MentalModel
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的思维模型参数")
		return
	}
	m, err := s.db.CreateMentalModel(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, m)
}

func (s *Server) handlePatchModel(w http.ResponseWriter, r *http.Request) {
	var p db.MentalModelPatch
	if err := decodeJSON(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的思维模型更新参数")
		return
	}
	m, err := s.db.UpdateMentalModel(r.PathValue("id"), p)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "思维模型不存在")
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, m)
}

func (s *Server) handleDeleteModel(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.db.DeleteMentalModel(id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "思维模型不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "删除思维模型失败")
		return
	}
	writeOK(w, map[string]any{"deleted": true, "id": id})
}

type modelExtractCandidateDTO struct {
	ai.MentalModelCandidate
	SourceProductEnid  string `json:"sourceProductEnid"`
	SourceProductTitle string `json:"sourceProductTitle"`
	SourceLessonKind   string `json:"sourceLessonKind"`
	SourceLessonEnid   string `json:"sourceLessonEnid"`
	SourceLessonTitle  string `json:"sourceLessonTitle"`
	Author             string `json:"author"`
}

func (s *Server) handleExtractModels(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SourceType  string `json:"sourceType"` // "lesson" | "ebook" | "highlights"
		LessonKind  string `json:"lessonKind"`
		LessonEnid  string `json:"lessonEnid"`
		ProductEnid string `json:"productEnid"`
		ContextText string `json:"contextText"`
		Title       string `json:"title"`
		SourceTitle string `json:"sourceTitle"`
		Author      string `json:"author"`
		ProviderID  string `json:"providerId"`
		Model       string `json:"model"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的模型抽取请求")
		return
	}
	st := nz(strings.TrimSpace(req.SourceType), "lesson")
	ctxText := strings.TrimSpace(req.ContextText)
	title := strings.TrimSpace(req.Title)
	srcTitle := strings.TrimSpace(req.SourceTitle)
	author := strings.TrimSpace(req.Author)
	lessonKind := strings.TrimSpace(req.LessonKind)
	lessonEnid := strings.TrimSpace(req.LessonEnid)
	productEnid := strings.TrimSpace(req.ProductEnid)
	var names []string
	var invalidSource bool
	if err := s.withAccountReadLock(func() error {
		switch st {
		case "lesson":
			if lessonEnid != "" {
				lc := s.loadLessonAIContext(nz(lessonKind, "course"), lessonEnid)
				if ctxText == "" {
					ctxText = lc.PlainText
				}
				title = nz(title, lc.LessonTitle)
				srcTitle = nz(srcTitle, lc.ProductTitle)
				if productEnid == "" {
					if a, err := s.lookupArticle(nz(lessonKind, "course"), lessonEnid); err == nil {
						productEnid = a.ProductEnid
						lessonKind = nz(lessonKind, a.Kind)
					}
				}
			}
			lessonKind = nz(lessonKind, "course")
		case "ebook":
			lessonKind = "ebook"
			if ctxText == "" && productEnid != "" && lessonEnid != "" {
				if ch, err := s.db.GetEbookChapterText(productEnid, lessonEnid); err == nil {
					ctxText = ch.PlainText
					title = nz(title, ch.ChapterTitle)
					srcTitle = nz(srcTitle, ch.BookTitle)
					author = nz(author, ch.Author)
				} else {
					ctxText = s.db.ExtractCachedEbookChapterText(productEnid, lessonEnid)
				}
			}
		case "highlights":
			if ctxText == "" {
				hls, _, _ := s.db.ListHighlights(db.HighlightFilter{Product: productEnid, Lesson: lessonEnid, Limit: 80})
				var b strings.Builder
				for _, h := range hls {
					b.WriteString("- " + strings.TrimSpace(h.Text))
					if n := strings.TrimSpace(h.Note); n != "" {
						b.WriteString("（我的笔记：" + n + "）")
					}
					b.WriteString("\n")
					if srcTitle == "" && productEnid != "" {
						srcTitle = h.ProductTitle
					}
				}
				ctxText = b.String()
				if srcTitle == "" {
					srcTitle = "近期划线"
				}
			}
		default:
			invalidSource = true
			return nil
		}
		if productEnid != "" && (srcTitle == "" || author == "") {
			if p, err := s.db.GetProduct(productEnid); err == nil {
				srcTitle = nz(srcTitle, p.Title)
				author = nz(author, p.Author)
			}
		}
		existing, _ := s.db.ListMentalModels("", "")
		names = make([]string, 0, len(existing))
		for _, m := range existing {
			names = append(names, m.Name)
		}
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取模型抽取上下文失败")
		return
	}
	if invalidSource {
		writeErr(w, http.StatusBadRequest, "bad_request", "sourceType 必须为 lesson | ebook | highlights")
		return
	}
	if strings.TrimSpace(ctxText) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "没有可供抽取的内容，请先缓存文稿 / 章节或添加划线")
		return
	}
	target := s.resolveAITarget(r.Context(), ai.ScenarioChat, req.ProviderID, req.Model)
	resp, err := s.aiSvc.ExtractMentalModels(r.Context(), target, ai.MentalModelExtractRequest{
		SourceTitle: srcTitle, Title: title, Author: author, ContextText: ctxText, ExistingNames: names,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}
	out := make([]modelExtractCandidateDTO, 0, len(resp.Candidates))
	for _, c := range resp.Candidates {
		dto := modelExtractCandidateDTO{MentalModelCandidate: c, SourceProductEnid: productEnid, SourceProductTitle: srcTitle, Author: author}
		if st != "highlights" {
			dto.SourceLessonKind = lessonKind
			dto.SourceLessonEnid = lessonEnid
			dto.SourceLessonTitle = title
		}
		out = append(out, dto)
	}
	writeOK(w, map[string]any{"candidates": out, "isFallback": resp.IsFallback, "modelLabel": resp.ModelLabel})
}

// pickDiagnoseModels 选取诊断模型：显式指定优先；否则按与难题的词项相关性自动匹配 Top 5–8。
func pickDiagnoseModels(all []db.MentalModel, ids []string, dilemma string) []db.MentalModel {
	if len(ids) > 0 {
		byID := map[string]db.MentalModel{}
		for _, m := range all {
			byID[m.ID] = m
		}
		var out []db.MentalModel
		for _, id := range ids {
			if m, ok := byID[strings.TrimSpace(id)]; ok {
				out = append(out, m)
			}
			if len(out) >= 8 {
				break
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	qTerms := map[string]bool{}
	for _, t := range brain.ExtractTerms(dilemma) {
		qTerms[t] = true
	}
	type scored struct {
		m     db.MentalModel
		score float64
	}
	list := make([]scored, 0, len(all))
	for _, m := range all {
		var sc float64
		seen := map[string]bool{}
		for _, t := range brain.ExtractTerms(db.MentalModelSearchText(m)) {
			if qTerms[t] && !seen[t] {
				seen[t] = true
				sc += float64(len([]rune(t)))
			}
		}
		if strings.Contains(dilemma, m.Name) {
			sc += 6
		}
		list = append(list, scored{m, sc})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].m.UseCount > list[j].m.UseCount
	})
	n := 0
	for _, x := range list {
		if x.score > 0 {
			n++
		}
	}
	if n < 5 {
		n = 5
	}
	if n > 8 {
		n = 8
	}
	if n > len(list) {
		n = len(list)
	}
	out := make([]db.MentalModel, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, list[i].m)
	}
	return out
}

func toDiagnoseModels(ms []db.MentalModel) []ai.DiagnoseModel {
	out := make([]ai.DiagnoseModel, 0, len(ms))
	for _, m := range ms {
		src := m.SourceProductTitle
		if m.SourceLessonTitle != "" {
			src = strings.Trim(src+" · "+m.SourceLessonTitle, " ·")
		}
		out = append(out, ai.DiagnoseModel{ID: m.ID, Name: m.Name, Category: m.Category, Summary: m.Summary, Boundaries: m.Boundaries, Pitfalls: m.Pitfalls, MyCases: m.MyCases, Source: src})
	}
	return out
}

func (s *Server) handleDiagnose(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dilemma    string   `json:"dilemma"`
		ModelIDs   []string `json:"modelIds"`
		ProviderID string   `json:"providerId"`
		Model      string   `json:"model"`
		SaveThread bool     `json:"saveThread"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的决策诊断请求")
		return
	}
	dilemma := strings.TrimSpace(req.Dilemma)
	if dilemma == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "请描述你面临的决策难题")
		return
	}
	var expectedUID string
	var all []db.MentalModel
	if err := s.withAccountReadLock(func() error {
		expectedUID = s.activeUID()
		var lErr error
		all, lErr = s.db.ListMentalModels("", "")
		return lErr
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取思维模型库失败")
		return
	}
	picked := pickDiagnoseModels(all, req.ModelIDs, dilemma)
	dms := toDiagnoseModels(picked)
	ids := make([]string, 0, len(picked))
	for _, m := range picked {
		ids = append(ids, m.ID)
	}

	fl := prepareSSE(w)
	if err := writeSSEEvent(w, fl, map[string]any{"models": dms}); err != nil {
		return
	}
	finish := func(answer string) {
		done := map[string]any{"done": true}
		_ = s.withAccountWriteCheck(expectedUID, func() error {
			_ = s.db.IncrementMentalModelUse(ids)
			if req.SaveThread && strings.TrimSpace(answer) != "" {
				if id := s.persistThreadTurn("", "diagnose", "models", dilemma, answer, dms, nil); id != "" {
					done["threadId"] = id
				}
			}
			return nil
		})
		_ = writeSSEEvent(w, fl, done)
	}
	target := s.resolveAITarget(r.Context(), ai.ScenarioChat, req.ProviderID, req.Model)
	if !target.Ready || len(dms) == 0 {
		fb := ai.BuildFallbackDiagnosis(dilemma, dms)
		_ = writeSSEEvent(w, fl, map[string]any{"delta": fb, "isFallback": true})
		finish(fb)
		return
	}
	sys := ai.BuildDiagnoseSystemPrompt(dms, s.cfg.DataDir)
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	var answer strings.Builder
	_, err := s.aiSvc.StreamTarget(ctx, target, sys, []ai.Message{{Role: "user", Content: "【我的决策难题】\n" + dilemma}}, false, func(delta string) error {
		answer.WriteString(delta)
		return writeSSEEvent(w, fl, map[string]any{"delta": delta})
	})
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		if answer.Len() == 0 {
			fb := ai.BuildFallbackDiagnosis(dilemma, dms)
			_ = writeSSEEvent(w, fl, map[string]any{"delta": fb, "isFallback": true})
			finish(fb)
			return
		}
		_ = writeSSEEvent(w, fl, map[string]any{"error": err.Error()})
		return
	}
	finish(answer.String())
}

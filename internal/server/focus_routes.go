package server

import (
	"net/http"
	"strings"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/db"
)

// TodayFocus 「今日学习台」聚合视图。
type TodayFocus struct {
	DueReviewCount   int              `json:"dueReviewCount"`
	DueCardsPreview  []db.ReviewCard  `json:"dueCardsPreview"`
	OpenActionsTop   []db.ActionItem  `json:"openActionsTop"`
	ResumeLesson     *db.ResumeLesson `json:"resumeLesson"`
	StreakDays       int              `json:"streakDays"`
	TodaySeconds     int              `json:"todaySeconds"`
	MentalModelCount int              `json:"mentalModelCount"`
	TopicCount       int              `json:"topicCount"`
}

func (s *Server) registerFocusRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/ai/feynman/followup", s.handleFeynmanFollowup)
	mux.HandleFunc("GET /api/today/focus", s.accountHandler(s.handleTodayFocus, false))
	mux.HandleFunc("GET /api/today/briefings", s.accountHandler(s.handleBriefing, false))
	mux.HandleFunc("POST /api/today/briefings", s.accountHandler(s.handleBriefing, false))
	mux.HandleFunc("POST /api/ai/discussion", s.handleDiscussion)
}

// POST /api/ai/feynman/followup
func (s *Server) handleFeynmanFollowup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Question    string       `json:"question"`
		History     []ai.Message `json:"history"`
		ContextText string       `json:"contextText"`
		KeyPoints   []string     `json:"keyPoints"`
		ProviderID  string       `json:"providerId"`
		Model       string       `json:"model"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的苏格拉底追问请求")
		return
	}
	if strings.TrimSpace(req.Question) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "问题不能为空")
		return
	}
	target := s.resolveAITarget(r.Context(), ai.ScenarioChat, req.ProviderID, req.Model)
	resp, err := s.aiSvc.FeynmanFollowup(r.Context(), target, ai.FeynmanFollowupRequest{
		Question:    req.Question,
		History:     req.History,
		ContextText: req.ContextText,
		KeyPoints:   req.KeyPoints,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}
	writeOK(w, resp)
}

// GET /api/today/focus
func (s *Server) handleTodayFocus(w http.ResponseWriter, _ *http.Request) {
	writeOK(w, s.todayFocus())
}

func (s *Server) todayFocus() TodayFocus {
	out := TodayFocus{
		DueCardsPreview: []db.ReviewCard{},
		OpenActionsTop:  []db.ActionItem{},
	}
	if due, err := s.db.ListDueReviewCards(3); err == nil {
		out.DueReviewCount = due.DueCount
		if len(due.Cards) > 3 {
			due.Cards = due.Cards[:3]
		}
		if due.Cards != nil {
			out.DueCardsPreview = due.Cards
		}
	}
	if acts, err := s.db.ListActionItems("open", ""); err == nil {
		if len(acts) > 3 {
			acts = acts[:3]
		}
		if acts != nil {
			out.OpenActionsTop = acts
		}
	}
	if rl, err := s.db.FindResumeLesson(); err == nil {
		out.ResumeLesson = rl
	}
	if st, err := s.db.Stats(); err == nil {
		out.StreakDays = st.StreakDays
		out.TodaySeconds = st.TodaySeconds
	}
	out.MentalModelCount = s.db.CountMentalModels()
	out.TopicCount = s.db.CountStudyTopics()
	return out
}

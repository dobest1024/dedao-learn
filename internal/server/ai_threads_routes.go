package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"dedao-learn/internal/db"
)

// ───── AI 对话与「问书房」SQLite 持久化（消除重启失忆）─────

func (s *Server) registerAIThreadRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/ai/threads", s.handleListAIThreads)
	mux.HandleFunc("POST /api/ai/threads", s.handleSaveAIThread)
	mux.HandleFunc("GET /api/ai/threads/{id}", s.handleGetAIThread)
	mux.HandleFunc("PUT /api/ai/threads/{id}", s.handlePutAIThread)
	mux.HandleFunc("DELETE /api/ai/threads/{id}", s.handleDeleteAIThread)
}

func (s *Server) handleListAIThreads(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	list, err := s.db.ListAIThreads(q.Get("kind"), q.Get("targetKey"), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取 AI 对话历史失败")
		return
	}
	writeOK(w, map[string]any{"threads": list})
}

func (s *Server) handleGetAIThread(w http.ResponseWriter, r *http.Request) {
	t, err := s.db.GetAIThread(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "对话不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "读取对话失败")
		return
	}
	writeOK(w, t)
}

func (s *Server) handleSaveAIThread(w http.ResponseWriter, r *http.Request) {
	var req db.AIThread
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的对话参数")
		return
	}
	t, err := s.db.SaveAIThread(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, t)
}

func (s *Server) handlePutAIThread(w http.ResponseWriter, r *http.Request) {
	var patch db.AIThreadPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的对话更新参数")
		return
	}
	t, err := s.db.UpdateAIThread(r.PathValue("id"), patch)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "对话不存在")
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, t)
}

func (s *Server) handleDeleteAIThread(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.db.DeleteAIThread(id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "对话不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "删除对话失败")
		return
	}
	writeOK(w, map[string]any{"deleted": true, "id": id})
}

// persistThreadTurn 流结束后持久化本轮问答（失败仅返回空 id，不影响 SSE）。
func (s *Server) persistThreadTurn(threadID, kind, targetKey, question, answer string, citations any, productEnids []string) string {
	var raw json.RawMessage
	if citations != nil {
		if b, err := json.Marshal(citations); err == nil {
			raw = b
		}
	}
	t, err := s.db.AppendAIThreadTurn(threadID, kind, targetKey, question, answer, raw, productEnids)
	if err != nil {
		return ""
	}
	return t.ID
}

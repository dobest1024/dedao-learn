package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/db"
)

const aiRoutingJSONKey = "ai_routing_v1"

func (s *Server) registerAIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/ai/agents", s.handleGetAIAgents)
	mux.HandleFunc("POST /api/ai/agents/scan", s.handleScanAIAgents)
	mux.HandleFunc("POST /api/ai/agents/{kind}/models", s.handleFetchAIAgentModels)
	mux.HandleFunc("POST /api/ai/pool/reset", s.handleResetAIPool)

	mux.HandleFunc("GET /api/ai/providers", s.handleGetAIProviders)
	mux.HandleFunc("PUT /api/ai/providers", s.handlePutAIProviders)
	mux.HandleFunc("POST /api/ai/providers/{id}/models", s.handleFetchAIProviderModels)
	mux.HandleFunc("POST /api/ai/test", s.handleTestAI)

	mux.HandleFunc("GET /api/ai/cards", s.handleGetAICards)
	mux.HandleFunc("POST /api/ai/cards", s.handleGenerateAICards)

	mux.HandleFunc("POST /api/ai/chat", s.handleAIChat)
	mux.HandleFunc("POST /api/ai/guide", s.handleAIGuide)
}

func validateHTTPBaseURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("Base URL 必须以 http:// 或 https:// 开头")
	}
	return nil
}

func validAITargetKind(k string) bool {
	return k == "course" || k == "odob" || k == "ebook"
}

func (s *Server) providerKeyReader() ai.KeyReader {
	legacySt, legacyKey := s.loadSettings()
	legacyProv := ai.InferProviderIDFromBaseURL(legacySt.AI.BaseURL)
	return func(providerID string) string {
		if k, err := s.db.GetProviderAPIKey(providerID); err == nil && strings.TrimSpace(k) != "" {
			return strings.TrimSpace(k)
		}
		if providerID == legacyProv && strings.TrimSpace(legacyKey) != "" {
			return strings.TrimSpace(legacyKey)
		}
		return ""
	}
}

func (s *Server) loadAIRoutingState() ai.RoutingState {
	state := ai.DefaultRoutingState()
	raw, err := s.db.GetSetting(aiRoutingJSONKey)
	if err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &state)
		if state.Overrides == nil {
			state.Overrides = make(map[string]ai.StoredProviderOverride)
		}
		if state.DefaultProvider == "" {
			state.DefaultProvider = "deepseek"
		}
		if state.CLIConcurrency < 1 || state.CLIConcurrency > 6 {
			state.CLIConcurrency = 3
		}
		s.aiSvc.Agents().Pool().SetConcurrency(state.CLIConcurrency)
		return state
	}

	// 兼容旧版单端点 ui_settings_v1 + ai_api_key_v1 自动迁移
	legacySt, legacyKey := s.loadSettings()
	baseURL := strings.TrimSpace(legacySt.AI.BaseURL)
	model := strings.TrimSpace(legacySt.AI.Model)
	inferredID := ai.InferProviderIDFromBaseURL(baseURL)
	if baseURL != "" || model != "" {
		state.Overrides[inferredID] = ai.StoredProviderOverride{
			BaseURL: baseURL,
			Model:   model,
		}
	}
	defSt := defaultSettingsDTO()
	if strings.TrimSpace(legacyKey) != "" || baseURL != defSt.AI.BaseURL || model != defSt.AI.Model {
		state.DefaultProvider = inferredID
		state.DefaultModel = model
	}
	s.aiSvc.Agents().Pool().SetConcurrency(state.CLIConcurrency)
	return state
}

func (s *Server) saveAIRoutingState(state ai.RoutingState) error {
	if state.DefaultProvider == "" {
		state.DefaultProvider = "deepseek"
	}
	if state.CLIConcurrency < 1 {
		state.CLIConcurrency = 1
	} else if state.CLIConcurrency > 6 {
		state.CLIConcurrency = 6
	}
	s.aiSvc.Agents().Pool().SetConcurrency(state.CLIConcurrency)
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return s.db.SetSetting(aiRoutingJSONKey, string(raw))
}

// syncLegacyAISettingsToRouting 在旧接口 PUT /api/settings 更新 ai 字段时同步写入多路由表。
func (s *Server) syncLegacyAISettingsToRouting(baseURL, model string, apiKey *string) {
	baseURL = strings.TrimSpace(baseURL)
	model = strings.TrimSpace(model)
	pid := ai.InferProviderIDFromBaseURL(baseURL)
	state := s.loadAIRoutingState()
	ov := state.Overrides[pid]
	ov.BaseURL = baseURL
	ov.Model = model
	if model != "" {
		ov.SavedModels = mergeUniqueStrings(ov.SavedModels, []string{model})
	}
	state.Overrides[pid] = ov
	state.DefaultProvider = pid
	state.DefaultModel = model
	if apiKey != nil {
		_ = s.db.SetProviderAPIKey(pid, strings.TrimSpace(*apiKey))
	}
	_ = s.saveAIRoutingState(state)
	ai.ClearLocalProbeCacheForTest()
}

// syncRoutingToLegacyAISettings 在 PUT /api/ai/providers 更新默认 HTTP Provider 时同步旧 settings.ai 视图。
func (s *Server) syncRoutingToLegacyAISettings(state ai.RoutingState) {
	defID := strings.TrimSpace(state.DefaultProvider)
	if _, isCLI := ai.IsCLIAgentID(defID); isCLI {
		return
	}
	preset, ok := ai.FindProviderPreset(defID)
	if !ok {
		return
	}
	ov := state.Overrides[defID]
	baseURL := strings.TrimSpace(ov.BaseURL)
	if baseURL == "" {
		baseURL = preset.DefaultBaseURL
	}
	model := strings.TrimSpace(state.DefaultModel)
	if model == "" {
		model = strings.TrimSpace(ov.Model)
	}
	if model == "" {
		model = preset.DefaultModel
	}
	cur, _ := s.loadSettings()
	cur.AI.BaseURL = baseURL
	cur.AI.Model = model
	key := s.providerKeyReader()(defID)
	_ = s.db.SetSetting(aiAPIKeySlot, key)
	cur.AI.HasKey = key != ""
	if raw, err := json.Marshal(cur); err == nil {
		_ = s.db.SetSetting(settingsJSONKey, string(raw))
	}
}

func (s *Server) resolveAITarget(ctx context.Context, scenario ai.Scenario, providerOverride, modelOverride string) ai.ResolvedTarget {
	state := s.loadAIRoutingState()
	return ai.ResolveScenarioTarget(
		ctx,
		state,
		scenario,
		providerOverride,
		modelOverride,
		s.providerKeyReader(),
		s.aiSvc.Agents(),
		s.aiSvc.HTTPClient(),
	)
}

func (s *Server) isAIConfigured(ctx context.Context) bool {
	if s.loadAIConfig().Configured() {
		return true
	}
	target := s.resolveAITarget(ctx, ai.ScenarioDefault, "", "")
	return target.Ready
}

func mergeUniqueStrings(a, b []string) []string {
	seen := make(map[string]struct{}, len(a)+len(b))
	var out []string
	for _, list := range [][]string{a, b} {
		for _, s := range list {
			t := strings.TrimSpace(s)
			if t == "" {
				continue
			}
			if _, ok := seen[t]; ok {
				continue
			}
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

// ───────────────────────── 本机 CLI AI Agents 接口 ─────────────────────────

func (s *Server) buildAgentsStatusResponse(ctx context.Context, forceScan bool) ai.AgentsStatusResponse {
	state := s.loadAIRoutingState()
	var list []ai.AgentInfo
	if forceScan {
		list = s.aiSvc.Agents().Scan(ctx)
	} else {
		list = s.aiSvc.Agents().ListCached(ctx)
	}
	enriched := make([]ai.AgentInfo, 0, len(list))
	for _, ag := range list {
		ov := state.Overrides[ag.ID]
		defModel := strings.TrimSpace(ov.Model)
		if defModel == "" && state.DefaultProvider == ag.ID {
			defModel = strings.TrimSpace(state.DefaultModel)
		}
		models := append([]ai.AgentModel(nil), ag.Models...)
		existing := make(map[string]struct{}, len(models))
		for _, m := range models {
			existing[m.ID] = struct{}{}
		}
		for _, sm := range ov.SavedModels {
			sm = strings.TrimSpace(sm)
			if sm == "" {
				continue
			}
			if _, has := existing[sm]; !has {
				existing[sm] = struct{}{}
				models = append(models, ai.AgentModel{ID: sm, Name: sm})
			}
		}
		if defModel == "" && len(models) > 0 && ag.Kind == string(ai.AgentClaude) {
			defModel = models[0].ID
		}
		if models == nil {
			models = []ai.AgentModel{}
		}
		ag.Models = models
		ag.DefaultModel = defModel
		enriched = append(enriched, ag)
	}
	conc, active, queued := s.aiSvc.Agents().Pool().Status()
	return ai.AgentsStatusResponse{
		Concurrency: conc,
		Active:      active,
		Queued:      queued,
		Agents:      enriched,
	}
}

func (s *Server) handleGetAIAgents(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.buildAgentsStatusResponse(r.Context(), false))
}

func (s *Server) handleScanAIAgents(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.buildAgentsStatusResponse(r.Context(), true))
}

func (s *Server) handleFetchAIAgentModels(w http.ResponseWriter, r *http.Request) {
	kind, ok := ai.ParseAgentKind(r.PathValue("kind"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", "不支持的本机 Agent 类型")
		return
	}
	models, err := s.aiSvc.Agents().FetchModels(r.Context(), kind)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}
	if len(models) > 0 {
		state := s.loadAIRoutingState()
		ov := state.Overrides[kind.ProviderID()]
		ids := make([]string, 0, len(models))
		for _, m := range models {
			ids = append(ids, m.ID)
		}
		ov.SavedModels = mergeUniqueStrings(ids, ov.SavedModels)
		state.Overrides[kind.ProviderID()] = ov
		_ = s.saveAIRoutingState(state)
	}
	if models == nil {
		models = []ai.AgentModel{}
	}
	writeOK(w, map[string]any{"models": models})
}

func (s *Server) handleResetAIPool(w http.ResponseWriter, r *http.Request) {
	s.aiSvc.Agents().Pool().ResetPool()
	writeOK(w, s.buildAgentsStatusResponse(r.Context(), false))
}

// ───────────────────────── 云端与本机 HTTP 模型目录及场景路由 ─────────────────────────

func (s *Server) handleGetAIProviders(w http.ResponseWriter, _ *http.Request) {
	state := s.loadAIRoutingState()
	cat := ai.BuildProvidersCatalog(state, s.providerKeyReader(), s.aiSvc.HTTPClient())
	writeOK(w, cat)
}

func (s *Server) handlePutAIProviders(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DefaultProvider *string `json:"defaultProvider"`
		DefaultModel    *string `json:"defaultModel"`
		CLIConcurrency  *int    `json:"cliConcurrency"`
		Scenarios       *struct {
			ChatProvider  *string `json:"chatProvider"`
			ChatModel     *string `json:"chatModel"`
			GuideProvider *string `json:"guideProvider"`
			GuideModel    *string `json:"guideModel"`
			CardsProvider *string `json:"cardsProvider"`
			CardsModel    *string `json:"cardsModel"`
		} `json:"scenarios"`
		ProviderUpdate *struct {
			ID          string   `json:"id"`
			BaseURL     *string  `json:"baseUrl"`
			Model       *string  `json:"model"`
			APIKey      *string  `json:"apiKey"`
			ClearKey    bool     `json:"clearKey"`
			SavedModels []string `json:"savedModels"`
		} `json:"providerUpdate"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 AI 路由配置参数")
		return
	}

	state := s.loadAIRoutingState()

	if req.CLIConcurrency != nil {
		c := *req.CLIConcurrency
		if c < 1 {
			c = 1
		} else if c > 6 {
			c = 6
		}
		state.CLIConcurrency = c
	}

	if req.ProviderUpdate != nil {
		pid := strings.TrimSpace(req.ProviderUpdate.ID)
		if pid == "" {
			writeErr(w, http.StatusBadRequest, "bad_request", "缺少 providerUpdate.id")
			return
		}
		// 支持更新 cli-* Agent 的默认档位或任意 HTTP Provider
		if kind, isCLI := ai.IsCLIAgentID(pid); isCLI {
			pid = kind.ProviderID()
		} else if _, ok := ai.FindProviderPreset(pid); !ok {
			writeErr(w, http.StatusBadRequest, "bad_request", "未知的模型服务标识："+pid)
			return
		}

		ov := state.Overrides[pid]
		if req.ProviderUpdate.BaseURL != nil {
			b := strings.TrimSpace(*req.ProviderUpdate.BaseURL)
			if err := validateHTTPBaseURL(b); err != nil {
				writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
				return
			}
			ov.BaseURL = b
		}
		if req.ProviderUpdate.Model != nil {
			effBase := ov.BaseURL
			if preset, ok := ai.FindProviderPreset(pid); ok && effBase == "" {
				effBase = preset.DefaultBaseURL
			}
			ov.Model = ai.NormalizeModelID(pid, effBase, *req.ProviderUpdate.Model)
			if ov.Model != "" {
				ov.SavedModels = mergeUniqueStrings([]string{ov.Model}, ov.SavedModels)
			}
		}
		if req.ProviderUpdate.SavedModels != nil {
			ov.SavedModels = mergeUniqueStrings(req.ProviderUpdate.SavedModels, nil)
		}
		state.Overrides[pid] = ov

		if req.ProviderUpdate.ClearKey {
			if err := s.db.SetProviderAPIKey(pid, ""); err != nil {
				writeErr(w, http.StatusInternalServerError, "internal", "清理 API Key 失败")
				return
			}
			legacySt, _ := s.loadSettings()
			legacyProv := ai.InferProviderIDFromBaseURL(legacySt.AI.BaseURL)
			if pid == legacyProv || pid == state.DefaultProvider {
				if err := s.db.SetSetting(aiAPIKeySlot, ""); err != nil {
					writeErr(w, http.StatusInternalServerError, "internal", "清理旧版 AI 密钥槽位失败")
					return
				}
				legacySt.AI.HasKey = false
				if rawLegacy, err := json.Marshal(legacySt); err == nil {
					_ = s.db.SetSetting(settingsJSONKey, string(rawLegacy))
				}
			}
		} else if req.ProviderUpdate.APIKey != nil && strings.TrimSpace(*req.ProviderUpdate.APIKey) != "" {
			if err := s.db.SetProviderAPIKey(pid, strings.TrimSpace(*req.ProviderUpdate.APIKey)); err != nil {
				writeErr(w, http.StatusInternalServerError, "internal", "保存 API Key 失败")
				return
			}
		}
		ai.ClearLocalProbeCacheForTest()
	}

	if req.DefaultProvider != nil {
		dp := strings.TrimSpace(*req.DefaultProvider)
		if dp != "" {
			if kind, isCLI := ai.IsCLIAgentID(dp); isCLI {
				dp = kind.ProviderID()
			}
			state.DefaultProvider = dp
			// 切换默认引擎但未显式传 defaultModel 时，继承该引擎自身配置的 model
			if req.DefaultModel == nil {
				if ovModel := strings.TrimSpace(state.Overrides[dp].Model); ovModel != "" {
					state.DefaultModel = ovModel
				} else if preset, ok := ai.FindProviderPreset(dp); ok {
					state.DefaultModel = preset.DefaultModel
				} else {
					state.DefaultModel = ""
				}
			}
		}
	}
	if req.DefaultModel != nil {
		effBase := state.Overrides[state.DefaultProvider].BaseURL
		if preset, ok := ai.FindProviderPreset(state.DefaultProvider); ok && effBase == "" {
			effBase = preset.DefaultBaseURL
		}
		dm := ai.NormalizeModelID(state.DefaultProvider, effBase, *req.DefaultModel)
		state.DefaultModel = dm
		if dm != "" {
			ov := state.Overrides[state.DefaultProvider]
			ov.Model = dm
			ov.SavedModels = mergeUniqueStrings([]string{dm}, ov.SavedModels)
			state.Overrides[state.DefaultProvider] = ov
		}
	}

	if req.Scenarios != nil {
		sc := state.Scenarios
		if req.Scenarios.ChatProvider != nil {
			sc.ChatProvider = normalizeRouteProviderID(*req.Scenarios.ChatProvider)
		}
		if req.Scenarios.ChatModel != nil {
			sc.ChatModel = strings.TrimSpace(*req.Scenarios.ChatModel)
		}
		if req.Scenarios.GuideProvider != nil {
			sc.GuideProvider = normalizeRouteProviderID(*req.Scenarios.GuideProvider)
		}
		if req.Scenarios.GuideModel != nil {
			sc.GuideModel = strings.TrimSpace(*req.Scenarios.GuideModel)
		}
		if req.Scenarios.CardsProvider != nil {
			sc.CardsProvider = normalizeRouteProviderID(*req.Scenarios.CardsProvider)
		}
		if req.Scenarios.CardsModel != nil {
			sc.CardsModel = strings.TrimSpace(*req.Scenarios.CardsModel)
		}
		state.Scenarios = sc
	}

	if err := s.saveAIRoutingState(state); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "保存 AI 路由设置失败")
		return
	}
	s.syncRoutingToLegacyAISettings(state)

	cat := ai.BuildProvidersCatalog(state, s.providerKeyReader(), s.aiSvc.HTTPClient())
	writeOK(w, cat)
}

func normalizeRouteProviderID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if kind, isCLI := ai.IsCLIAgentID(raw); isCLI {
		return kind.ProviderID()
	}
	return raw
}

func (s *Server) handleFetchAIProviderModels(w http.ResponseWriter, r *http.Request) {
	pid := strings.TrimSpace(r.PathValue("id"))
	preset, ok := ai.FindProviderPreset(pid)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", "未知的模型服务标识："+pid)
		return
	}
	var req struct {
		BaseURL string `json:"baseUrl"`
		APIKey  string `json:"apiKey"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的请求体")
		return
	}

	state := s.loadAIRoutingState()
	ov := state.Overrides[pid]
	effBase := strings.TrimSpace(req.BaseURL)
	if effBase == "" {
		effBase = strings.TrimSpace(ov.BaseURL)
	}
	if effBase == "" {
		effBase = preset.DefaultBaseURL
	}
	if err := validateHTTPBaseURL(effBase); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	effKey := strings.TrimSpace(req.APIKey)
	if effKey == "" {
		effKey = s.providerKeyReader()(pid)
	}

	models, err := ai.FetchHTTPProviderModels(r.Context(), s.aiSvc.HTTPClient(), pid, preset.Protocol, effBase, effKey)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}
	if len(models) > 0 {
		ov.SavedModels = mergeUniqueStrings(models, ov.SavedModels)
		if ov.Model == "" && preset.DefaultModel == "" {
			ov.Model = models[0]
		}
		state.Overrides[pid] = ov
		_ = s.saveAIRoutingState(state)
	}
	if models == nil {
		models = []string{}
	}
	writeOK(w, map[string]any{"models": models})
}

func (s *Server) handleTestAI(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProviderID string `json:"providerId"`
		Model      string `json:"model"`
		BaseURL    string `json:"baseUrl"`
		APIKey     string `json:"apiKey"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的测试请求")
		return
	}
	pid := strings.TrimSpace(req.ProviderID)
	if pid == "" {
		state := s.loadAIRoutingState()
		pid = state.DefaultProvider
	}
	if strings.TrimSpace(req.BaseURL) != "" {
		if err := validateHTTPBaseURL(req.BaseURL); err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
	}

	target := s.resolveAITarget(r.Context(), ai.ScenarioDefault, pid, req.Model)
	if target.Protocol != "cli" {
		if b := strings.TrimSpace(req.BaseURL); b != "" {
			target.BaseURL = b
		}
		if k := strings.TrimSpace(req.APIKey); k != "" {
			target.APIKey = k
		}
		if m := strings.TrimSpace(req.Model); m != "" {
			target.Model = ai.NormalizeModelID(target.ProviderID, target.BaseURL, m)
		}
		if target.ProviderID == "custom" && (strings.HasPrefix(strings.ToLower(target.BaseURL), "http://127.0.0.1") || strings.HasPrefix(strings.ToLower(target.BaseURL), "http://localhost")) {
			target.IsLocal = true
			target.FreeNoKey = true
		}
		target.Ready = target.BaseURL != "" && target.Model != "" && (target.APIKey != "" || target.FreeNoKey)
	}

	res := s.aiSvc.TestTarget(r.Context(), target)
	writeOK(w, res)
}

// ───────────────────────── 统一伴读上下文组装（课程/听书 + 电子书章节） ─────────────────────────

func (s *Server) buildUnifiedAIContext(
	targetKind, lessonKind, lessonEnid, chapterID, title, sourceTitle, author, contextText string,
) ai.LessonContext {
	kind := strings.TrimSpace(targetKind)
	if kind == "" {
		kind = strings.TrimSpace(lessonKind)
	}
	kind = nz(kind, "course")

	enid := strings.TrimSpace(lessonEnid)
	if kind == "ebook" {
		cacheEnid := enid
		if ch := strings.TrimSpace(chapterID); ch != "" && !strings.Contains(cacheEnid, ":") {
			if cacheEnid != "" {
				cacheEnid = cacheEnid + ":" + ch
			} else {
				cacheEnid = ch
			}
		}
		lc := ai.LessonContext{
			Kind:         "ebook",
			Enid:         cacheEnid,
			ProductTitle: strings.TrimSpace(sourceTitle),
			LessonTitle:  strings.TrimSpace(title),
			Author:       strings.TrimSpace(author),
			PlainText:    strings.TrimSpace(contextText),
		}
		bookEnid := enid
		if idx := strings.IndexByte(bookEnid, ':'); idx > 0 {
			bookEnid = bookEnid[:idx]
		}
		if bookEnid != "" && (lc.ProductTitle == "" || lc.Author == "") {
			if p, err := s.db.GetProduct(bookEnid); err == nil {
				if lc.ProductTitle == "" {
					lc.ProductTitle = p.Title
				}
				if lc.Author == "" {
					lc.Author = p.Author
				}
			}
		}
		if lc.PlainText == "" && bookEnid != "" && strings.TrimSpace(chapterID) != "" {
			lc.PlainText = s.db.ExtractCachedEbookChapterText(bookEnid, chapterID)
		}
		return lc
	}

	lc := s.loadLessonAIContext(kind, enid)
	if enid != "" && len(lc.Blocks) == 0 {
		if ar, err := s.lookupArticle(kind, enid); err == nil && strings.TrimSpace(ar.BlocksJSON) != "" {
			var blocks []db.Block
			if json.Unmarshal([]byte(ar.BlocksJSON), &blocks) == nil && len(blocks) > 0 {
				lb := make([]ai.LessonBlock, 0, len(blocks))
				for idx, blk := range blocks {
					if txt := extractDBBlockText(blk); txt != "" {
						lb = append(lb, ai.LessonBlock{
							BlockIndex: idx,
							Type:       blk.Type,
							Text:       txt,
						})
					}
				}
				lc.Blocks = lb
			}
		}
	}
	if t := strings.TrimSpace(title); t != "" && lc.LessonTitle == "" {
		lc.LessonTitle = t
	}
	if st := strings.TrimSpace(sourceTitle); st != "" && lc.ProductTitle == "" {
		lc.ProductTitle = st
	}
	if au := strings.TrimSpace(author); au != "" && lc.Author == "" {
		lc.Author = au
	}
	if ct := strings.TrimSpace(contextText); ct != "" && lc.PlainText == "" {
		lc.PlainText = ct
	}
	return lc
}

func extractDBBlockText(b db.Block) string {
	if t := strings.TrimSpace(b.Text); t != "" {
		return t
	}
	if len(b.Runs) > 0 {
		var sb strings.Builder
		for _, r := range b.Runs {
			sb.WriteString(r.Text)
		}
		if t := strings.TrimSpace(sb.String()); t != "" {
			return t
		}
	}
	if len(b.Items) > 0 {
		var parts []string
		for _, item := range b.Items {
			var sb strings.Builder
			for _, r := range item {
				sb.WriteString(r.Text)
			}
			if t := strings.TrimSpace(sb.String()); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "；")
	}
	return ""
}

const (
	maxVisionImages           = 4
	maxSingleVisionImageBytes = 1536 * 1024 // 1.5 MiB
	maxTotalVisionImageBytes  = 4 * 1024 * 1024
)

func sniffSupportedVisionMIME(data []byte) string {
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "image/jpeg"
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return "image/png"
	}
	if len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return "image/gif"
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}
	return ""
}

func unwrapImageProxyURL(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "/api/img?") {
		if u, err := url.Parse(s); err == nil {
			return strings.TrimSpace(u.Query().Get("u"))
		}
		return ""
	}
	return s
}

func (s *Server) extractLessonVisionImages(ctx context.Context, kind, enid string) []ai.ImageInput {
	kind = strings.TrimSpace(kind)
	enid = strings.TrimSpace(enid)
	if kind == "" || enid == "" || kind == "ebook" {
		return nil
	}
	ar, err := s.lookupArticle(kind, enid)
	if err != nil || strings.TrimSpace(ar.BlocksJSON) == "" {
		return nil
	}
	var blocks []db.Block
	if json.Unmarshal([]byte(ar.BlocksJSON), &blocks) != nil || len(blocks) == 0 {
		return nil
	}

	var imgs []ai.ImageInput
	totalBytes := 0
	for _, blk := range blocks {
		if len(imgs) >= maxVisionImages {
			break
		}
		if strings.ToLower(strings.TrimSpace(blk.Type)) != "image" {
			continue
		}
		rawURL := unwrapImageProxyURL(blk.URL)
		if rawURL == "" || strings.HasPrefix(strings.ToLower(rawURL), "data:") {
			continue
		}
		u, vErr := ValidateExternalURL(rawURL, s.cfg.AllowLoopbackUpstreamForTest)
		if vErr != nil {
			continue
		}
		targetURL := u.String()

		var data []byte
		fromCache := false
		if s.imgCache != nil {
			if cached, _, ok := s.imgCache.Get(targetURL); ok && len(cached) > 0 {
				data = cached
				fromCache = true
			}
		}
		if !fromCache && s.proxyClient != nil {
			fetchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			httpReq, reqErr := http.NewRequestWithContext(fetchCtx, http.MethodGet, targetURL, nil)
			if reqErr == nil {
				httpReq.Header.Set("Referer", dedaoReferer)
				httpReq.Header.Set("User-Agent", dedaoUserAgent)
				if resp, doErr := s.proxyClient.Do(httpReq); doErr == nil {
					if resp.StatusCode >= 200 && resp.StatusCode < 300 {
						body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxSingleVisionImageBytes+1))
						if readErr == nil && len(body) > 0 {
							data = body
						}
					}
					_ = resp.Body.Close()
				}
			}
			cancel()
		}
		if len(data) == 0 || len(data) > maxSingleVisionImageBytes {
			continue
		}
		mime := sniffSupportedVisionMIME(data)
		if mime == "" {
			continue
		}
		if totalBytes+len(data) > maxTotalVisionImageBytes {
			continue
		}
		if !fromCache && s.imgCache != nil {
			_ = s.imgCache.Put(targetURL, mime, data)
		}
		totalBytes += len(data)
		imgs = append(imgs, ai.ImageInput{
			MediaType: mime,
			Base64:    base64.StdEncoding.EncodeToString(data),
			Label:     fmt.Sprintf("第 %d 张正文配图", len(imgs)+1),
		})
	}
	return imgs
}

func truncateSuggestionRunes(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes])
}

func buildChatFollowUpSuggestions(question string, lc ai.LessonContext) []string {
	q := strings.TrimSpace(question)
	var heading string
	for _, b := range lc.Blocks {
		bt := strings.ToLower(strings.TrimSpace(b.Type))
		if (bt == "heading" || bt == "title" || bt == "h1" || bt == "h2" || bt == "h3") && strings.TrimSpace(b.Text) != "" {
			h := truncateSuggestionRunes(strings.Join(strings.Fields(b.Text), " "), 12)
			if h != "" && !strings.Contains(q, h) {
				heading = h
				break
			}
		}
	}
	topic := heading
	if topic == "" {
		topic = truncateSuggestionRunes(strings.TrimSpace(lc.LessonTitle), 12)
	}

	var first, second string
	switch {
	case strings.Contains(q, "总结") || strings.Contains(q, "核心") || strings.Contains(q, "脉络"):
		first = "这个观点最反直觉的地方是什么？"
		second = "能给我一个日常工作的落地例子吗？"
	case strings.Contains(q, "例子") || strings.Contains(q, "案例") || strings.Contains(q, "怎么用"):
		first = "有哪些容易踩坑的反例或边界条件？"
		second = "如果现在就开始实践，第一步做什么？"
	case strings.Contains(q, "为什么") || strings.Contains(q, "原因") || strings.Contains(q, "逻辑"):
		first = "它的前提假设在哪些场景会失效？"
		second = "有没有与之互补或相反的视角？"
	default:
		if topic != "" {
			first = fmt.Sprintf("「%s」可以迁移到哪些场景？", topic)
		} else {
			first = "这个结论最关键的前提假设是什么？"
		}
		second = "用一句话向新人解释这一讲怎么说？"
	}
	return []string{first, second}
}

func (s *Server) handleAIChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LessonKind    string       `json:"lessonKind"`
		LessonEnid    string       `json:"lessonEnid"`
		TargetKind    string       `json:"targetKind"`
		TargetID      string       `json:"targetId"`
		ChapterID     string       `json:"chapterId"`
		Title         string       `json:"title"`
		SourceTitle   string       `json:"sourceTitle"`
		Author        string       `json:"author"`
		ContextText   string       `json:"contextText"`
		ProviderID    string       `json:"providerId"`
		Model         string       `json:"model"`
		Question      string       `json:"question"`
		Selection     string       `json:"selection"`
		History       []ai.Message `json:"history"`
		IncludeImages *bool        `json:"includeImages"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 AI 对话请求")
		return
	}
	fl := prepareSSE(w)
	target := s.resolveAITarget(r.Context(), ai.ScenarioChat, req.ProviderID, req.Model)
	lc := s.buildUnifiedAIContext(
		req.TargetKind,
		req.LessonKind,
		nz(req.LessonEnid, req.TargetID),
		req.ChapterID,
		req.Title,
		req.SourceTitle,
		req.Author,
		req.ContextText,
	)
	sources := ai.BuildLessonSources(lc)
	if sources == nil {
		sources = []ai.ChatSourceRef{}
	}
	if err := writeSSEEvent(w, fl, map[string]any{"sources": sources}); err != nil {
		return
	}

	var visionImgs []ai.ImageInput
	questionForLLM := req.Question
	if req.IncludeImages != nil && *req.IncludeImages && target.Protocol != "cli" && lc.Kind != "ebook" {
		visionImgs = s.extractLessonVisionImages(r.Context(), lc.Kind, lc.Enid)
		if len(visionImgs) > 0 && strings.TrimSpace(questionForLLM) != "" {
			if len(visionImgs) == 1 {
				questionForLLM = strings.TrimSpace(questionForLLM) + "\n\n[附带本讲第 1 张正文配图]"
			} else {
				questionForLLM = strings.TrimSpace(questionForLLM) + fmt.Sprintf("\n\n[附带本讲第 1..%d 张正文配图]", len(visionImgs))
			}
		}
	}

	err := s.aiSvc.StreamChatTarget(r.Context(), target, ai.ChatRequest{
		Lesson:    lc,
		Question:  questionForLLM,
		Selection: req.Selection,
		History:   req.History,
		Images:    visionImgs,
	}, func(delta string) error {
		return writeSSEEvent(w, fl, map[string]any{"delta": delta})
	})
	if err != nil {
		_ = writeSSEEvent(w, fl, map[string]any{"error": err.Error()})
		return
	}
	_ = writeSSEEvent(w, fl, map[string]any{
		"done":        true,
		"suggestions": buildChatFollowUpSuggestions(req.Question, lc),
		"imagesUsed":  len(visionImgs),
	})
}

func (s *Server) handleMergeNotes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title       string             `json:"title"`
		SourceTitle string             `json:"sourceTitle"`
		Items       []ai.MergeNoteItem `json:"items"`
		ProviderID  string             `json:"providerId"`
		Model       string             `json:"model"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的笔记整合请求")
		return
	}
	if len(req.Items) < ai.MinMergeNoteItems || len(req.Items) > ai.MaxMergeNoteItems {
		writeErr(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("待整合条目数需在 %d~%d 条之间", ai.MinMergeNoteItems, ai.MaxMergeNoteItems))
		return
	}
	target := s.resolveAITarget(r.Context(), ai.ScenarioGuide, req.ProviderID, req.Model)
	res, err := s.aiSvc.MergeNotes(r.Context(), target, ai.MergeNotesInput{
		Title:       req.Title,
		SourceTitle: req.SourceTitle,
		Items:       req.Items,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, res)
}

func (s *Server) handleAIGuide(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LessonKind  string `json:"lessonKind"`
		LessonEnid  string `json:"lessonEnid"`
		TargetKind  string `json:"targetKind"`
		TargetID    string `json:"targetId"`
		ChapterID   string `json:"chapterId"`
		Title       string `json:"title"`
		SourceTitle string `json:"sourceTitle"`
		Author      string `json:"author"`
		ContextText string `json:"contextText"`
		ProviderID  string `json:"providerId"`
		Model       string `json:"model"`
		Refresh     bool   `json:"refresh"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 AI 导读请求")
		return
	}
	fl := prepareSSE(w)
	target := s.resolveAITarget(r.Context(), ai.ScenarioGuide, req.ProviderID, req.Model)
	lc := s.buildUnifiedAIContext(
		req.TargetKind,
		req.LessonKind,
		nz(req.LessonEnid, req.TargetID),
		req.ChapterID,
		req.Title,
		req.SourceTitle,
		req.Author,
		req.ContextText,
	)
	err := s.aiSvc.StreamGuideTarget(r.Context(), target, ai.GuideRequest{
		Lesson:  lc,
		Refresh: req.Refresh,
	}, func(delta string) error {
		return writeSSEEvent(w, fl, map[string]any{"delta": delta})
	})
	if err != nil {
		_ = writeSSEEvent(w, fl, map[string]any{"error": err.Error()})
		return
	}
	_ = writeSSEEvent(w, fl, map[string]any{"done": true})
}

// ───────────────────────── 3:4 多页知识卡片组缓存与提炼 ─────────────────────────

func decodeCachedCardDeck(rec db.AICardDeckRecord) (ai.CardDeck, bool) {
	var slides []ai.CardSlide
	if err := json.Unmarshal([]byte(rec.SlidesJSON), &slides); err != nil || len(slides) == 0 {
		return ai.CardDeck{}, false
	}
	for i := range slides {
		if slides[i].Bullets == nil {
			slides[i].Bullets = []string{}
		}
	}
	return ai.CardDeck{
		TargetKey:   rec.TargetKey,
		Title:       rec.Title,
		SourceTitle: rec.SourceTitle,
		Author:      rec.Author,
		ModelLabel:  rec.ModelLabel,
		IsFallback:  rec.IsFallback,
		UpdatedAt:   rec.UpdatedAt,
		Slides:      slides,
	}, true
}

func (s *Server) handleGetAICards(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	targetKind := nz(strings.TrimSpace(q.Get("targetKind")), "course")
	targetID := strings.TrimSpace(q.Get("targetId"))
	if !validAITargetKind(targetKind) || targetID == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 targetKind 或缺少 targetId")
		return
	}
	targetKey := ai.CardTargetKey(targetKind, targetID)
	rec, ok, err := s.db.GetAICardDeck(targetKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取知识卡片缓存失败")
		return
	}
	if !ok {
		writeOK(w, map[string]any{"cached": false, "deck": nil})
		return
	}
	deck, valid := decodeCachedCardDeck(rec)
	if !valid {
		writeOK(w, map[string]any{"cached": false, "deck": nil})
		return
	}
	// 自愈逻辑：若历史缓存是无 AI 时的本地结构回退卡，而当前已配置就绪的 AI / 本机 Agent，则标记未命中缓存触发自动升级重绘
	if ai.IsMechanicalFallbackDeck(deck) && s.resolveAITarget(r.Context(), ai.ScenarioCards, "", "").Ready {
		writeOK(w, map[string]any{"cached": false, "deck": nil})
		return
	}
	writeOK(w, map[string]any{"cached": true, "deck": deck})
}

func (s *Server) handleGenerateAICards(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetKind  string `json:"targetKind"`
		TargetID    string `json:"targetId"`
		Title       string `json:"title"`
		SourceTitle string `json:"sourceTitle"`
		Author      string `json:"author"`
		ContextText string `json:"contextText"`
		Refresh     bool   `json:"refresh"`
		ProviderID  string `json:"providerId"`
		Model       string `json:"model"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的知识卡片请求参数")
		return
	}
	targetKind := nz(strings.TrimSpace(req.TargetKind), "course")
	targetID := strings.TrimSpace(req.TargetID)
	if !validAITargetKind(targetKind) || targetID == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 targetKind 或缺少 targetId")
		return
	}

	targetKey := ai.CardTargetKey(targetKind, targetID)
	target := s.resolveAITarget(r.Context(), ai.ScenarioCards, req.ProviderID, req.Model)

	if !req.Refresh {
		if rec, ok, err := s.db.GetAICardDeck(targetKey); err == nil && ok {
			if cachedDeck, valid := decodeCachedCardDeck(rec); valid {
				if !ai.IsMechanicalFallbackDeck(cachedDeck) || !target.Ready {
					writeOK(w, cachedDeck)
					return
				}
			}
		}
	}

	input := ai.DistillCardsInput{
		TargetKind:  targetKind,
		TargetKey:   targetKey,
		Title:       strings.TrimSpace(req.Title),
		SourceTitle: strings.TrimSpace(req.SourceTitle),
		Author:      strings.TrimSpace(req.Author),
		PlainText:   strings.TrimSpace(req.ContextText),
	}

	if targetKind == "ebook" {
		bookEnid, chapterID := splitEbookTargetID(targetID)
		if input.PlainText == "" && bookEnid != "" && chapterID != "" {
			input.PlainText = s.db.ExtractCachedEbookChapterText(bookEnid, chapterID)
		}
		if bookEnid != "" && (input.SourceTitle == "" || input.Author == "") {
			if p, err := s.db.GetProduct(bookEnid); err == nil {
				if input.SourceTitle == "" {
					input.SourceTitle = p.Title
				}
				if input.Author == "" {
					input.Author = p.Author
				}
			}
		}
	} else {
		lc := s.loadLessonAIContext(targetKind, targetID)
		if input.Title == "" {
			input.Title = lc.LessonTitle
		}
		if input.SourceTitle == "" {
			input.SourceTitle = lc.ProductTitle
		}
		if input.Author == "" {
			input.Author = lc.Author
		}
		if input.PlainText == "" {
			input.PlainText = lc.PlainText
		}
		input.Elites = lc.Elites
	}
	if input.Title == "" {
		input.Title = nz(input.SourceTitle, targetID)
	}

	deck, err := s.aiSvc.DistillCards(r.Context(), target, input)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}

	if slidesBytes, err := json.Marshal(deck.Slides); err == nil {
		_ = s.db.PutAICardDeck(db.AICardDeckRecord{
			TargetKey:   deck.TargetKey,
			TargetKind:  targetKind,
			TargetID:    targetID,
			Title:       deck.Title,
			SourceTitle: deck.SourceTitle,
			Author:      deck.Author,
			ModelLabel:  deck.ModelLabel,
			IsFallback:  deck.IsFallback,
			SlidesJSON:  string(slidesBytes),
			UpdatedAt:   deck.UpdatedAt,
		})
	}
	writeOK(w, deck)
}

func splitEbookTargetID(targetID string) (bookEnid, chapterID string) {
	if idx := strings.IndexByte(targetID, ':'); idx > 0 {
		return targetID[:idx], targetID[idx+1:]
	}
	return targetID, ""
}

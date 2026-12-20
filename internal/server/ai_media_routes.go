package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dedao-learn/internal/ai"
)

const (
	aiImageConfigKey        = "ai_image_config_v1"
	aiVideoConfigKey        = "ai_video_config_v1"
	aiVideoStyleHistoryKey  = "ai_video_style_history_v1"
	aiImagesCacheNamespace  = "ai_images_v1"
	aiVideoJobCacheNS       = "ai_video_jobs_v1"
	aiVideoIndexCacheNS     = "ai_video_index_v1"
	aiVideoAllIndexCacheKey = "__all__"
)

func (s *Server) registerAIMediaRoutes(mux *http.ServeMux) {
	// 对话生图与视觉图解
	mux.HandleFunc("GET /api/ai/image/config", s.handleGetAIImageConfig)
	mux.HandleFunc("PUT /api/ai/image/config", s.handlePutAIImageConfig)
	mux.HandleFunc("POST /api/ai/image/generate", s.handleGenerateAIImage)
	mux.HandleFunc("GET /api/ai/image/list", s.handleListAIImages)
	mux.HandleFunc("GET /api/ai/media/images/{name}", s.handleServeAIMediaImage)

	// AI 讲解视频生成与 v2 原声复用
	mux.HandleFunc("GET /api/ai/video/config", s.handleGetAIVideoConfig)
	mux.HandleFunc("PUT /api/ai/video/config", s.handlePutAIVideoConfig)
	mux.HandleFunc("GET /api/ai/video/styles", s.handleGetAIVideoStyles)
	mux.HandleFunc("POST /api/ai/video/generate", s.handleGenerateAIVideo)
	mux.HandleFunc("POST /api/ai/video/reuse", s.handleReuseAIVideo)
	mux.HandleFunc("GET /api/ai/video/jobs/{id}", s.handleGetAIVideoJob)
	mux.HandleFunc("GET /api/ai/video/list", s.handleListAIVideos)
	mux.HandleFunc("DELETE /api/ai/video/jobs/{id}", s.handleDeleteAIVideoJob)
	mux.HandleFunc("GET /api/ai/media/videos/{name}", s.handleServeAIMediaVideo)
}

// VideoManager 暴露视频任务管理器（便于单测配置测试钩子）。
func (s *Server) VideoManager() *ai.VideoManager { return s.videoMgr }

// ───────────────────────── 生图配置与密钥读取（只写不读） ─────────────────────────

func (s *Server) loadAIImageConfig() ai.ImageGenConfig {
	cfg := ai.DefaultImageGenConfig()
	raw, err := s.db.GetSetting(aiImageConfigKey)
	if err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	cfg.Provider = ai.NormalizeImageProvider(cfg.Provider)
	cfg.AspectRatio = ai.NormalizeImageAspectRatio(cfg.AspectRatio)
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.CustomBaseURL = strings.TrimSpace(cfg.CustomBaseURL)
	return cfg
}

func (s *Server) saveAIImageConfig(cfg ai.ImageGenConfig) error {
	cfg.Provider = ai.NormalizeImageProvider(cfg.Provider)
	cfg.AspectRatio = ai.NormalizeImageAspectRatio(cfg.AspectRatio)
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.CustomBaseURL = strings.TrimSpace(cfg.CustomBaseURL)
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.db.SetSetting(aiImageConfigKey, string(b))
}

func (s *Server) imageKeyResolver() func(string) string {
	chatKeys := s.providerKeyReader()
	return func(provider string) string {
		p := ai.NormalizeImageProvider(provider)
		// 1) 优先读取独立生图密钥槽位
		if k, err := s.db.GetProviderAPIKey("image." + p); err == nil && strings.TrimSpace(k) != "" {
			return strings.TrimSpace(k)
		}
		// 2) 复用通用 AI 模型密钥池（seedream 对应 doubao / 火山方舟）
		switch p {
		case "seedream":
			return strings.TrimSpace(chatKeys("doubao"))
		case "gemini":
			return strings.TrimSpace(chatKeys("gemini"))
		case "openai":
			return strings.TrimSpace(chatKeys("openai"))
		case "siliconflow":
			return strings.TrimSpace(chatKeys("siliconflow"))
		default:
			return ""
		}
	}
}

func (s *Server) imageBaseURLResolver(cfg ai.ImageGenConfig) func(string) string {
	routing := s.loadAIRoutingState()
	return func(provider string) string {
		p := ai.NormalizeImageProvider(provider)
		if p == "custom" {
			return strings.TrimSpace(cfg.CustomBaseURL)
		}
		chatID := p
		if p == "seedream" {
			chatID = "doubao"
		}
		if ov, ok := routing.Overrides[chatID]; ok && strings.TrimSpace(ov.BaseURL) != "" {
			return strings.TrimSpace(ov.BaseURL)
		}
		return ai.DefaultImageBaseURLFor(p)
	}
}

func (s *Server) isCodexCLIReady(ctx context.Context) bool {
	if s.aiSvc == nil || s.aiSvc.Agents() == nil {
		return false
	}
	info, ok := s.aiSvc.Agents().GetAgentInfo(ctx, ai.AgentCodex)
	return ok && info.Binary != "" && info.LoginStatus != "needsLogin"
}

func (s *Server) buildAIImageConfigResponse(ctx context.Context, cfg ai.ImageGenConfig) ai.ImageGenConfigResponse {
	resolveKey := s.imageKeyResolver()
	codexReady := s.isCodexCLIReady(ctx)
	providers := ai.BuildImageProviderStatuses(cfg, resolveKey, codexReady)
	hasCustom := resolveKey("custom") != ""
	hasSeedream := resolveKey("seedream") != ""
	hasAny := false
	for _, p := range providers {
		if p.Ready {
			hasAny = true
			break
		}
	}
	return ai.ImageGenConfigResponse{
		Provider:       cfg.Provider,
		Model:          cfg.Model,
		AspectRatio:    cfg.AspectRatio,
		CustomBaseURL:  cfg.CustomBaseURL,
		HasCustomKey:   hasCustom,
		HasSeedreamKey: hasSeedream,
		HasKey:         hasAny,
		Providers:      providers,
	}
}

func (s *Server) handleGetAIImageConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadAIImageConfig()
	writeOK(w, s.buildAIImageConfigResponse(r.Context(), cfg))
}

func (s *Server) handlePutAIImageConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Provider         *string `json:"provider"`
		Model            *string `json:"model"`
		AspectRatio      *string `json:"aspectRatio"`
		CustomBaseURL    *string `json:"customBaseUrl"`
		CustomAPIKey     *string `json:"customApiKey"`
		SeedreamAPIKey   *string `json:"seedreamApiKey"`
		APIKey           *string `json:"apiKey"`
		ClearCustomKey   bool    `json:"clearCustomKey"`
		ClearSeedreamKey bool    `json:"clearSeedreamKey"`
		ClearKey         bool    `json:"clearKey"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "请求体格式错误")
		return
	}

	cfg := s.loadAIImageConfig()
	if req.Provider != nil {
		cfg.Provider = ai.NormalizeImageProvider(*req.Provider)
	}
	if req.Model != nil {
		cfg.Model = strings.TrimSpace(*req.Model)
	}
	if req.AspectRatio != nil {
		cfg.AspectRatio = ai.NormalizeImageAspectRatio(*req.AspectRatio)
	}
	if req.CustomBaseURL != nil {
		if err := validateHTTPBaseURL(*req.CustomBaseURL); err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		cfg.CustomBaseURL = strings.TrimSpace(*req.CustomBaseURL)
	}

	if err := s.saveAIImageConfig(cfg); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "保存生图配置失败")
		return
	}

	// 只写不读密钥更新
	if req.ClearCustomKey {
		_ = s.db.SetProviderAPIKey("image.custom", "")
	} else if req.CustomAPIKey != nil && strings.TrimSpace(*req.CustomAPIKey) != "" {
		_ = s.db.SetProviderAPIKey("image.custom", strings.TrimSpace(*req.CustomAPIKey))
	}

	if req.ClearSeedreamKey {
		_ = s.db.SetProviderAPIKey("image.seedream", "")
	} else if req.SeedreamAPIKey != nil && strings.TrimSpace(*req.SeedreamAPIKey) != "" {
		_ = s.db.SetProviderAPIKey("image.seedream", strings.TrimSpace(*req.SeedreamAPIKey))
	}

	if cfg.Provider != "auto" && cfg.Provider != "codex_cli" {
		if req.ClearKey {
			_ = s.db.SetProviderAPIKey("image."+cfg.Provider, "")
		} else if req.APIKey != nil && strings.TrimSpace(*req.APIKey) != "" {
			_ = s.db.SetProviderAPIKey("image."+cfg.Provider, strings.TrimSpace(*req.APIKey))
		}
	}

	writeOK(w, s.buildAIImageConfigResponse(r.Context(), cfg))
}

func (s *Server) handleGenerateAIImage(w http.ResponseWriter, r *http.Request) {
	var req ai.ImageGenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "请求体格式错误")
		return
	}
	if strings.TrimSpace(req.Prompt) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "请填写生图或图解提示词")
		return
	}

	cfg := s.loadAIImageConfig()
	textTarget := s.resolveAITarget(r.Context(), ai.ScenarioChat, "", "")
	res, err := s.aiSvc.GenerateImage(r.Context(), req, ai.ImageGenOptions{
		DataDir:        s.cfg.DataDir,
		Config:         cfg,
		ResolveKey:     s.imageKeyResolver(),
		ResolveBaseURL: s.imageBaseURLResolver(cfg),
		TextTarget:     textTarget,
		HTTPClient:     s.aiSvc.HTTPClient(),
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}

	s.appendAIImageHistory(res)
	writeOK(w, res)
}

func (s *Server) appendAIImageHistory(item ai.ImageGenResult) {
	s.aiMediaIdxMu.Lock()
	defer s.aiMediaIdxMu.Unlock()
	key := strings.TrimSpace(item.TargetKey)
	if key == "" {
		key = "global"
	}
	list := s.loadAIImageHistory(key)
	out := make([]ai.ImageGenResult, 0, min(len(list)+1, 30))
	out = append(out, item)
	for _, old := range list {
		if old.ID == item.ID {
			continue
		}
		out = append(out, old)
		if len(out) >= 30 {
			break
		}
	}
	if b, err := json.Marshal(out); err == nil {
		_ = s.db.PutEntityCache(aiImagesCacheNamespace, key, string(b), 0)
	}
}

func (s *Server) loadAIImageHistory(targetKey string) []ai.ImageGenResult {
	key := strings.TrimSpace(targetKey)
	if key == "" {
		key = "global"
	}
	raw, _, _, ok, err := s.db.GetEntityCache(aiImagesCacheNamespace, key)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return []ai.ImageGenResult{}
	}
	var list []ai.ImageGenResult
	if json.Unmarshal([]byte(raw), &list) != nil || list == nil {
		return []ai.ImageGenResult{}
	}
	return list
}

func (s *Server) handleListAIImages(w http.ResponseWriter, r *http.Request) {
	targetKey := strings.TrimSpace(r.URL.Query().Get("targetKey"))
	list := s.loadAIImageHistory(targetKey)
	writeOK(w, map[string]any{"images": list})
}

func safeMediaFileName(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") {
		return "", false
	}
	if filepath.Base(name) != name {
		return "", false
	}
	return name, true
}

func (s *Server) handleServeAIMediaImage(w http.ResponseWriter, r *http.Request) {
	name, ok := safeMediaFileName(r.PathValue("name"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", "非法文件名")
		return
	}
	fullPath := filepath.Join(s.cfg.DataDir, "ai-media", "images", name)
	st, err := os.Stat(fullPath)
	if err != nil || st.IsDir() {
		writeErr(w, http.StatusNotFound, "not_found", "图片不存在")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if strings.HasSuffix(strings.ToLower(name), ".svg") {
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	http.ServeFile(w, r, fullPath)
}

// ───────────────────────── AI 讲解视频配置与任务接口 ─────────────────────────

func (s *Server) loadAIVideoConfig() ai.VideoGenConfig {
	cfg := ai.DefaultVideoGenConfig()
	raw, err := s.db.GetSetting(aiVideoConfigKey)
	if err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	return ai.NormalizeVideoGenConfig(cfg)
}

func (s *Server) saveAIVideoConfig(cfg ai.VideoGenConfig) error {
	norm := ai.NormalizeVideoGenConfig(cfg)
	b, err := json.Marshal(norm)
	if err != nil {
		return err
	}
	return s.db.SetSetting(aiVideoConfigKey, string(b))
}

func (s *Server) loadAIVideoStyleHistory() []ai.VideoStyleRecord {
	raw, err := s.db.GetSetting(aiVideoStyleHistoryKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	var list []ai.VideoStyleRecord
	if json.Unmarshal([]byte(raw), &list) != nil {
		return nil
	}
	return list
}

func (s *Server) saveAIVideoStyleHistory(list []ai.VideoStyleRecord) {
	if len(list) > 5 {
		list = list[:5]
	}
	if b, err := json.Marshal(list); err == nil {
		_ = s.db.SetSetting(aiVideoStyleHistoryKey, string(b))
	}
}

func (s *Server) persistAIVideoJob(job ai.VideoJob) {
	if b, err := json.Marshal(job); err == nil {
		_ = s.db.PutEntityCache(aiVideoJobCacheNS, job.ID, string(b), 0)
	}
	s.appendVideoIndex(aiVideoAllIndexCacheKey, job.ID)
	if strings.TrimSpace(job.TargetKey) != "" {
		s.appendVideoIndex(job.TargetKey, job.ID)
	}
}

func (s *Server) appendVideoIndex(indexKey, jobID string) {
	s.aiMediaIdxMu.Lock()
	defer s.aiMediaIdxMu.Unlock()
	ids := s.loadVideoIndex(indexKey)
	out := make([]string, 0, min(len(ids)+1, 50))
	out = append(out, jobID)
	for _, old := range ids {
		if old == jobID {
			continue
		}
		out = append(out, old)
		if len(out) >= 50 {
			break
		}
	}
	if b, err := json.Marshal(out); err == nil {
		_ = s.db.PutEntityCache(aiVideoIndexCacheNS, indexKey, string(b), 0)
	}
}

func (s *Server) removeFromVideoIndex(indexKey, jobID string) {
	s.aiMediaIdxMu.Lock()
	defer s.aiMediaIdxMu.Unlock()
	ids := s.loadVideoIndex(indexKey)
	out := make([]string, 0, len(ids))
	for _, old := range ids {
		if old != jobID {
			out = append(out, old)
		}
	}
	if b, err := json.Marshal(out); err == nil {
		_ = s.db.PutEntityCache(aiVideoIndexCacheNS, indexKey, string(b), 0)
	}
}

func (s *Server) loadVideoIndex(indexKey string) []string {
	raw, _, _, ok, err := s.db.GetEntityCache(aiVideoIndexCacheNS, indexKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return nil
	}
	var ids []string
	if json.Unmarshal([]byte(raw), &ids) != nil {
		return nil
	}
	return ids
}

func (s *Server) loadPersistedVideoJob(jobID string) (ai.VideoJob, bool) {
	raw, _, _, ok, err := s.db.GetEntityCache(aiVideoJobCacheNS, strings.TrimSpace(jobID))
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return ai.VideoJob{}, false
	}
	var job ai.VideoJob
	if json.Unmarshal([]byte(raw), &job) != nil {
		return ai.VideoJob{}, false
	}
	return job, true
}

func (s *Server) handleGetAIVideoConfig(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.loadAIVideoConfig())
}

func (s *Server) handlePutAIVideoConfig(w http.ResponseWriter, r *http.Request) {
	var req ai.VideoGenConfig
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "请求体格式错误")
		return
	}
	norm := ai.NormalizeVideoGenConfig(req)
	if err := s.saveAIVideoConfig(norm); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "保存视频配置失败")
		return
	}
	writeOK(w, norm)
}

func (s *Server) handleGetAIVideoStyles(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{
		"styles": ai.VideoStylePresets(),
		"bgms":   ai.VideoBGMPresets(),
	})
}

func (s *Server) handleReuseAIVideo(w http.ResponseWriter, r *http.Request) {
	var req ai.VideoReuseRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "请求体格式错误")
		return
	}
	if !ai.IsSafeVideoJobID(req.SourceJobID) {
		writeErr(w, http.StatusBadRequest, "bad_request", "请提供有效的原视频任务 ID（sourceJobId）")
		return
	}
	if ai.NormalizeVideoReuseMode(req.Mode) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "不支持的复用模式，请使用 restyle / reshoot / reframe")
		return
	}

	cfg := s.loadAIVideoConfig()
	effProvider := cfg.ModelProvider
	if strings.TrimSpace(req.ModelProvider) != "" {
		effProvider = strings.TrimSpace(req.ModelProvider)
	}
	effModel := cfg.Model
	if strings.TrimSpace(req.Model) != "" {
		effModel = strings.TrimSpace(req.Model)
	}

	var textTarget ai.ResolvedTarget
	if effProvider == "" || effProvider == "follow_chat" {
		textTarget = s.resolveAITarget(r.Context(), ai.ScenarioChat, "", effModel)
	} else {
		textTarget = s.resolveAITarget(r.Context(), ai.ScenarioDefault, effProvider, effModel)
	}

	job, err := s.videoMgr.ReuseVideoJob(r.Context(), req, ai.VideoRunOptions{
		Config:           cfg,
		TextTarget:       textTarget,
		LoadStyleHistory: s.loadAIVideoStyleHistory,
		SaveStyleHistory: s.saveAIVideoStyleHistory,
		OnUpdate:         s.persistAIVideoJob,
	})
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		if strings.Contains(err.Error(), "正在关闭") {
			writeErr(w, http.StatusServiceUnavailable, "unavailable", err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, struct {
		ai.VideoJob
		JobID string `json:"jobId"`
	}{
		VideoJob: job,
		JobID:    job.ID,
	})
}

func (s *Server) handleGenerateAIVideo(w http.ResponseWriter, r *http.Request) {
	var req ai.VideoGenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "请求体格式错误")
		return
	}
	if strings.TrimSpace(req.Title) == "" && strings.TrimSpace(req.SourceTitle) == "" && strings.TrimSpace(req.ContextText) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "请提供视频主题或正文内容")
		return
	}

	cfg := s.loadAIVideoConfig()
	effProvider := cfg.ModelProvider
	if strings.TrimSpace(req.ModelProvider) != "" {
		effProvider = strings.TrimSpace(req.ModelProvider)
	}
	effModel := cfg.Model
	if strings.TrimSpace(req.Model) != "" {
		effModel = strings.TrimSpace(req.Model)
	}

	var textTarget ai.ResolvedTarget
	if effProvider == "" || effProvider == "follow_chat" {
		textTarget = s.resolveAITarget(r.Context(), ai.ScenarioChat, "", effModel)
	} else {
		textTarget = s.resolveAITarget(r.Context(), ai.ScenarioDefault, effProvider, effModel)
	}

	job, err := s.videoMgr.StartJob(req, ai.VideoRunOptions{
		Config:           cfg,
		TextTarget:       textTarget,
		LoadStyleHistory: s.loadAIVideoStyleHistory,
		SaveStyleHistory: s.saveAIVideoStyleHistory,
		OnUpdate:         s.persistAIVideoJob,
	})
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable", err.Error())
		return
	}
	writeOK(w, map[string]any{
		"jobId":  job.ID,
		"status": job.Status,
		"job":    job,
	})
}

func (s *Server) handleGetAIVideoJob(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少任务 ID")
		return
	}
	if job, ok := s.videoMgr.GetJob(id); ok {
		writeOK(w, job)
		return
	}
	if job, ok := s.loadPersistedVideoJob(id); ok {
		writeOK(w, job)
		return
	}
	writeErr(w, http.StatusNotFound, "not_found", "视频任务不存在")
}

func (s *Server) handleListAIVideos(w http.ResponseWriter, r *http.Request) {
	targetKey := strings.TrimSpace(r.URL.Query().Get("targetKey"))
	byID := make(map[string]ai.VideoJob)

	indexKey := targetKey
	if indexKey == "" {
		indexKey = aiVideoAllIndexCacheKey
	}
	for _, id := range s.loadVideoIndex(indexKey) {
		if job, ok := s.loadPersistedVideoJob(id); ok {
			byID[job.ID] = job
		}
	}
	for _, job := range s.videoMgr.ListJobs(targetKey) {
		byID[job.ID] = job
	}

	list := make([]ai.VideoJob, 0, len(byID))
	for _, job := range byID {
		if targetKey != "" && job.TargetKey != targetKey {
			continue
		}
		list = append(list, job)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].CreatedAt == list[j].CreatedAt {
			return list[i].ID > list[j].ID
		}
		return list[i].CreatedAt > list[j].CreatedAt
	})
	writeOK(w, map[string]any{"videos": list})
}

func (s *Server) handleDeleteAIVideoJob(w http.ResponseWriter, r *http.Request) {
	id, ok := safeMediaFileName(r.PathValue("id"))
	if !ok || !ai.IsSafeVideoJobID(id) {
		writeErr(w, http.StatusBadRequest, "bad_request", "非法任务 ID")
		return
	}
	var targetKey string
	if job, ok := s.videoMgr.GetJob(id); ok {
		targetKey = job.TargetKey
	} else if job, ok := s.loadPersistedVideoJob(id); ok {
		targetKey = job.TargetKey
	}

	existed := s.videoMgr.CancelOrDeleteJob(id)
	_ = s.db.DeleteEntityCache(aiVideoJobCacheNS, id)
	s.removeFromVideoIndex(aiVideoAllIndexCacheKey, id)
	if targetKey != "" {
		s.removeFromVideoIndex(targetKey, id)
	}
	writeOK(w, map[string]any{
		"deleted": true,
		"id":      id,
		"existed": existed || targetKey != "",
	})
}

func (s *Server) handleServeAIMediaVideo(w http.ResponseWriter, r *http.Request) {
	name, ok := safeMediaFileName(r.PathValue("name"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", "非法文件名")
		return
	}
	fullPath := filepath.Join(s.cfg.DataDir, "ai-media", "videos", name)
	st, err := os.Stat(fullPath)
	if err != nil || st.IsDir() {
		writeErr(w, http.StatusNotFound, "not_found", "视频或预览资源不存在")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".mp4"):
		w.Header().Set("Content-Type", "video/mp4")
	case strings.HasSuffix(lower, ".png"):
		w.Header().Set("Content-Type", "image/png")
	case strings.HasSuffix(lower, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src 'self' data:; media-src 'self' data:; connect-src 'none'; frame-ancestors 'self'")
	}
	http.ServeFile(w, r, fullPath)
}

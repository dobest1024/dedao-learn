package server

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/brain"
	"dedao-learn/internal/db"
)

// ───── 可选混合语义向量检索（Hybrid Embedding）+ 电子书全文入脑后台回填 ─────

const embeddingConfigKey = "ai_embedding_config_v1"

// learnBackground 管理学习升级相关的后台任务（电子书文本回填、增量向量索引），Close 时干净取消。
type learnBackground struct {
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu              sync.Mutex
	closed          bool
	backfillRunning bool
	backfillBuilt   int

	// 串行化配置变更与启动，避免旧配置在保存之后才启动任务。
	embControl   sync.Mutex
	embDone      chan struct{}
	embRunning   bool
	embCancel    context.CancelFunc
	embLastError string
	embModel     string
	embTotal     int
	embTotalAt   time.Time
	embBatchSize int
	embPause     time.Duration

	qMu    sync.Mutex
	qCache map[string][]float32
	qOrder []string
}

func newLearnBackground() *learnBackground {
	ctx, cancel := context.WithCancel(context.Background())
	return &learnBackground{ctx: ctx, cancel: cancel, embBatchSize: 16, embPause: 60 * time.Millisecond, qCache: map[string][]float32{}}
}

func (b *learnBackground) Close() {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	b.cancel()
	b.wg.Wait()
}

// startLearnBackground 启动后台轻量任务：延迟 1.5s 后幂等回填电子书章节纯文本索引（不阻塞启动）。
func (s *Server) startLearnBackground() {
	brain.RegisterEmbedder(s.db, &serverEmbedder{s: s})
	brain.RegisterActiveUIDProvider(s.db, s.activeUID)
	b := s.learnBG
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		t := time.NewTimer(1500 * time.Millisecond)
		defer t.Stop()
		select {
		case <-b.ctx.Done():
			return
		case <-t.C:
		}
		s.runEbookBackfill()
	}()
}

func (s *Server) stopLearnBackground() {
	if s.learnBG != nil {
		s.learnBG.Close()
	}
	brain.RegisterEmbedder(s.db, nil)
	brain.RegisterActiveUIDProvider(s.db, nil)
}

// runEbookBackfill 同步执行一次电子书章节纯文本回填（幂等，已入脑章节跳过）。
func (s *Server) runEbookBackfill() int {
	b := s.learnBG
	b.mu.Lock()
	if b.backfillRunning || b.closed {
		b.mu.Unlock()
		return 0
	}
	b.backfillRunning = true
	b.mu.Unlock()
	n, _ := s.db.BackfillEbookChapterTexts(func() bool { return b.ctx.Err() != nil })
	b.mu.Lock()
	b.backfillRunning = false
	b.backfillBuilt += n
	b.mu.Unlock()
	return n
}

// ───── Embedding 配置 ─────

func (s *Server) loadEmbeddingConfig() ai.EmbeddingConfig {
	var c ai.EmbeddingConfig
	if raw, err := s.db.GetSetting(embeddingConfigKey); err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &c)
	}
	return ai.NormalizeEmbeddingConfig(c)
}

func (s *Server) embeddingAPIKey(providerID string) string {
	k, _ := s.db.GetProviderAPIKey(ai.EmbeddingKeyPoolID(providerID))
	return strings.TrimSpace(k)
}

type embeddingConfigDTO struct {
	Enabled    bool                         `json:"enabled"`
	ProviderID string                       `json:"providerId"`
	BaseURL    string                       `json:"baseUrl"`
	Model      string                       `json:"model"`
	HasKey     bool                         `json:"hasKey"`
	Providers  []ai.EmbeddingProviderPreset `json:"providers"`
}

func (s *Server) embeddingConfigDTO() embeddingConfigDTO {
	c := s.loadEmbeddingConfig()
	return embeddingConfigDTO{
		Enabled:    c.Enabled,
		ProviderID: c.ProviderID,
		BaseURL:    c.BaseURL,
		Model:      c.Model,
		HasKey:     s.embeddingAPIKey(c.ProviderID) != "",
		Providers:  ai.EmbeddingPresets(),
	}
}

func (s *Server) registerEmbeddingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/ai/embedding/config", s.handleGetEmbeddingConfig)
	mux.HandleFunc("PUT /api/ai/embedding/config", s.handlePutEmbeddingConfig)
	mux.HandleFunc("POST /api/ai/embedding/index", s.handleStartEmbeddingIndex)
	mux.HandleFunc("GET /api/ai/embedding/status", s.handleEmbeddingStatus)
	mux.HandleFunc("DELETE /api/ai/embedding/index", s.handleStopEmbeddingIndex)
	mux.HandleFunc("GET /api/brain/index-stats", s.handleBrainIndexStats)
	mux.HandleFunc("POST /api/brain/ebook-backfill", s.handleEbookBackfill)
}

func (s *Server) handleGetEmbeddingConfig(w http.ResponseWriter, _ *http.Request) {
	writeOK(w, s.embeddingConfigDTO())
}

func (s *Server) handlePutEmbeddingConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled    *bool   `json:"enabled"`
		ProviderID *string `json:"providerId"`
		BaseURL    *string `json:"baseUrl"`
		Model      *string `json:"model"`
		APIKey     *string `json:"apiKey"`
		ClearKey   bool    `json:"clearKey"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的向量检索配置")
		return
	}
	b := s.learnBG
	b.embControl.Lock()
	defer b.embControl.Unlock()
	cur := s.loadEmbeddingConfig()
	prev := cur
	if req.ProviderID != nil && strings.TrimSpace(*req.ProviderID) != cur.ProviderID {
		// 切换服务商时若未显式给出 baseUrl / model，则使用新服务商默认值
		cur.ProviderID = strings.TrimSpace(*req.ProviderID)
		cur.BaseURL = ""
		cur.Model = ""
	}
	if req.Enabled != nil {
		cur.Enabled = *req.Enabled
	}
	if req.BaseURL != nil {
		cur.BaseURL = strings.TrimSpace(*req.BaseURL)
	}
	if req.Model != nil {
		cur.Model = strings.TrimSpace(*req.Model)
	}
	cur = ai.NormalizeEmbeddingConfig(cur)
	if cur.BaseURL != "" {
		if !strings.HasPrefix(cur.BaseURL, "http://") && !strings.HasPrefix(cur.BaseURL, "https://") {
			writeErr(w, http.StatusBadRequest, "bad_request", "Base URL 必须以 http:// 或 https:// 开头")
			return
		}
	}
	if prev != cur || req.ClearKey || (req.APIKey != nil && strings.TrimSpace(*req.APIKey) != "") {
		b.stopEmbedding()
	}
	raw, _ := json.Marshal(cur)
	if err := s.db.SetSetting(embeddingConfigKey, string(raw)); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "保存向量检索配置失败")
		return
	}
	pool := ai.EmbeddingKeyPoolID(cur.ProviderID)
	if req.ClearKey {
		_ = s.db.SetProviderAPIKey(pool, "")
	} else if req.APIKey != nil && strings.TrimSpace(*req.APIKey) != "" {
		if err := s.db.SetProviderAPIKey(pool, *req.APIKey); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal", "保存密钥失败")
			return
		}
	}
	s.learnBG.qMu.Lock()
	s.learnBG.qCache = map[string][]float32{}
	s.learnBG.qOrder = nil
	s.learnBG.qMu.Unlock()
	writeOK(w, s.embeddingConfigDTO())
}

// ───── 增量向量索引 ─────

type embeddingStatusDTO struct {
	Enabled      bool   `json:"enabled"`
	Running      bool   `json:"running"`
	IndexedCount int    `json:"indexedCount"`
	TotalDocs    int    `json:"totalDocs"`
	Model        string `json:"model"`
	ProviderID   string `json:"providerId"`
	LastError    string `json:"lastError"`
}

func (s *Server) embeddingStatus() embeddingStatusDTO {
	c := s.loadEmbeddingConfig()
	b := s.learnBG
	b.mu.Lock()
	running := b.embRunning
	lastErr := b.embLastError
	total := b.embTotal
	stale := b.embTotalAt.IsZero() || time.Since(b.embTotalAt) > 60*time.Second || b.embModel != c.Model
	b.mu.Unlock()
	if stale && !running {
		if _, t, err := s.db.ListPendingEmbeddingSources(c.Model, 0); err == nil {
			total = t
			b.mu.Lock()
			b.embTotal = t
			b.embTotalAt = time.Now()
			b.embModel = c.Model
			b.mu.Unlock()
		}
	}
	count, _ := s.db.EmbeddingStats(c.Model)
	if count > total && total > 0 {
		count = total
	}
	return embeddingStatusDTO{Enabled: c.Enabled, Running: running, IndexedCount: count, TotalDocs: total, Model: c.Model, ProviderID: c.ProviderID, LastError: lastErr}
}

func (s *Server) handleEmbeddingStatus(w http.ResponseWriter, _ *http.Request) {
	writeOK(w, s.embeddingStatus())
}

func (s *Server) handleStartEmbeddingIndex(w http.ResponseWriter, _ *http.Request) {
	s.learnBG.embControl.Lock()
	defer s.learnBG.embControl.Unlock()
	c := s.loadEmbeddingConfig()
	if !c.Enabled {
		writeErr(w, http.StatusBadRequest, "bad_request", "请先在设置中启用混合语义向量检索")
		return
	}
	if c.BaseURL == "" || c.Model == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "请先填写 Embedding 服务地址与模型")
		return
	}
	b := s.learnBG
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		writeOK(w, s.embeddingStatus())
		return
	}
	if !b.embRunning {
		ctx, cancel := context.WithCancel(b.ctx)
		b.embDone = make(chan struct{})
		b.embRunning = true
		b.embCancel = cancel
		b.embLastError = ""
		b.wg.Add(1)
		go s.runEmbeddingIndex(ctx, c)
	}
	b.mu.Unlock()
	writeOK(w, s.embeddingStatus())
}

func (s *Server) handleStopEmbeddingIndex(w http.ResponseWriter, _ *http.Request) {
	s.learnBG.embControl.Lock()
	defer s.learnBG.embControl.Unlock()
	writeOK(w, map[string]any{"stopped": s.learnBG.stopEmbedding()})
}

// 等待当前批次退出，避免停用后仍向旧服务发送下一批。
func (b *learnBackground) stopEmbedding() bool {
	b.mu.Lock()
	cancel, done := b.embCancel, b.embDone
	b.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	<-done
	return true
}

func (s *Server) runEmbeddingIndex(ctx context.Context, cfg ai.EmbeddingConfig) {
	b := s.learnBG
	defer b.wg.Done()
	setErr := func(msg string) {
		b.mu.Lock()
		b.embLastError = msg
		b.mu.Unlock()
	}
	defer func() {
		b.mu.Lock()
		b.embRunning = false
		b.embCancel = nil
		close(b.embDone)
		b.embDone = nil
		b.mu.Unlock()
	}()
	apiKey := s.embeddingAPIKey(cfg.ProviderID)
	b.mu.Lock()
	batch := b.embBatchSize
	pause := b.embPause
	b.mu.Unlock()
	failed := map[string]bool{}
	for {
		if ctx.Err() != nil {
			return
		}
		pending, total, err := s.db.ListPendingEmbeddingSources(cfg.Model, batch+len(failed))
		if err != nil {
			setErr("读取待向量化文档失败")
			return
		}
		b.mu.Lock()
		b.embTotal = total
		b.embTotalAt = time.Now()
		b.embModel = cfg.Model
		b.mu.Unlock()
		todo := make([]db.EmbeddingSource, 0, batch)
		for _, p := range pending {
			if !failed[p.DocKey] {
				todo = append(todo, p)
			}
			if len(todo) >= batch {
				break
			}
		}
		if len(todo) == 0 {
			return
		}
		inputs := make([]string, len(todo))
		for i, p := range todo {
			inputs[i] = p.Text
		}
		callCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
		vecs, err := s.aiSvc.Embed(callCtx, cfg, apiKey, inputs)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			setErr(err.Error())
			return
		}
		for i, p := range todo {
			if err := s.db.PutEmbedding(p, cfg.Model, vecs[i]); err != nil {
				failed[p.DocKey] = true
			}
		}
		if pause > 0 {
			t := time.NewTimer(pause)
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
		}
	}
}

// SetEmbeddingIndexTuningForTest 仅供测试调整批大小与批间隔。
func (s *Server) SetEmbeddingIndexTuningForTest(batch int, pause time.Duration) {
	s.learnBG.mu.Lock()
	if batch > 0 {
		s.learnBG.embBatchSize = batch
	}
	s.learnBG.embPause = pause
	s.learnBG.mu.Unlock()
}

// ───── 查询向量化器（注入 brain，未启用 / 无向量 / 失败时平滑回退）─────

type serverEmbedder struct{ s *Server }

func (e *serverEmbedder) EmbedQuery(ctx context.Context, text string) ([]float32, string, error) {
	s := e.s
	c := s.loadEmbeddingConfig()
	if !c.Enabled || c.Model == "" {
		return nil, "", ai.ErrEmbeddingDisabled
	}
	if n, _ := s.db.EmbeddingStats(c.Model); n == 0 {
		return nil, "", ai.ErrEmbeddingDisabled
	}
	sum := sha1.Sum([]byte(c.ProviderID + "\x00" + c.Model + "\x00" + text))
	key := hex.EncodeToString(sum[:])
	b := s.learnBG
	b.qMu.Lock()
	if v, ok := b.qCache[key]; ok {
		b.qMu.Unlock()
		return v, c.Model, nil
	}
	b.qMu.Unlock()
	vecs, err := s.aiSvc.Embed(ctx, c, s.embeddingAPIKey(c.ProviderID), []string{text})
	if err != nil {
		return nil, "", err
	}
	if len(vecs) != 1 {
		return nil, "", errors.New("embedding 返回为空")
	}
	b.qMu.Lock()
	b.qCache[key] = vecs[0]
	b.qOrder = append(b.qOrder, key)
	if len(b.qOrder) > 256 {
		delete(b.qCache, b.qOrder[0])
		b.qOrder = b.qOrder[1:]
	}
	b.qMu.Unlock()
	return vecs[0], c.Model, nil
}

// ───── 书房索引统计 ─────

func (s *Server) handleBrainIndexStats(w http.ResponseWriter, _ *http.Request) {
	chapters, books := s.db.CountEbookChapterTexts()
	s.learnBG.mu.Lock()
	running := s.learnBG.backfillRunning
	s.learnBG.mu.Unlock()
	emb := s.embeddingStatus()
	writeOK(w, map[string]any{
		"ebookChapters":    chapters,
		"ebookBooks":       books,
		"backfillRunning":  running,
		"embeddingEnabled": emb.Enabled,
		"embeddingIndexed": emb.IndexedCount,
		"embeddingTotal":   emb.TotalDocs,
	})
}

func (s *Server) handleEbookBackfill(w http.ResponseWriter, _ *http.Request) {
	built := s.runEbookBackfill()
	chapters, books := s.db.CountEbookChapterTexts()
	writeOK(w, map[string]any{"built": built, "ebookChapters": chapters, "ebookBooks": books})
}

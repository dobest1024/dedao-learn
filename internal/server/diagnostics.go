package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"dedao-learn/internal/ai"
)

// DiagnosticCheck 单项本地体检检查结果。
type DiagnosticCheck struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Name     string `json:"name"`
	Status   string `json:"status"` // "ok" | "warn" | "error"
	Summary  string `json:"summary"`
	Detail   string `json:"detail,omitempty"`
}

// DiagnosticsReport GET /api/diagnostics 返回的完整脱敏体检报告。
type DiagnosticsReport struct {
	GeneratedAt int64             `json:"generatedAt"`
	OS          string            `json:"os"`
	Arch        string            `json:"arch"`
	Version     string            `json:"version"`
	Checks      []DiagnosticCheck `json:"checks"`
	Markdown    string            `json:"markdown"`
}

var (
	reDiagPhone  = regexp.MustCompile(`\b1[3-9]\d{9}\b`)
	reDiagSecret = regexp.MustCompile(`(?i)\b(sk-[a-z0-9_\-]{8,}|bearer\s+[a-z0-9._\-]{8,})`)
)

func (s *Server) registerDiagnosticsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/diagnostics", s.handleGetDiagnostics)
}

func (s *Server) handleGetDiagnostics(w http.ResponseWriter, r *http.Request) {
	rep := s.buildDiagnosticsReport(r.Context())
	writeOK(w, rep)
}

func (s *Server) buildDiagnosticsReport(ctx context.Context) DiagnosticsReport {
	now := s.db.Now()
	if now.IsZero() {
		now = time.Now()
	}

	secrets := s.collectKnownSecretsForRedaction()
	sanitize := func(text string) string {
		return sanitizeDiagnosticText(text, secrets)
	}

	checks := []DiagnosticCheck{
		s.checkDiagDB(),
		s.checkDiagAuth(),
		s.checkDiagAI(ctx),
		s.checkDiagEmbedding(),
		s.checkDiagMCP(),
		s.checkDiagVideoEnv(ctx),
		s.checkDiagSync(),
	}

	for i := range checks {
		checks[i].Summary = sanitize(checks[i].Summary)
		checks[i].Detail = sanitize(checks[i].Detail)
	}

	rep := DiagnosticsReport{
		GeneratedAt: now.Unix(),
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		Version:     s.cfg.Version,
		Checks:      checks,
	}
	rep.Markdown = sanitize(renderDiagnosticsMarkdown(rep))
	return rep
}

func (s *Server) collectKnownSecretsForRedaction() []string {
	var out []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if len(v) >= 6 {
			out = append(out, v)
		}
	}
	if s.db != nil {
		if k, err := s.db.GetSetting(aiAPIKeySlot); err == nil {
			add(k)
		}
		keyReader := s.providerKeyReader()
		for _, p := range ai.BuiltinProviderPresets {
			add(keyReader(p.ID))
		}
		embCfg := s.loadEmbeddingConfig()
		add(s.embeddingAPIKey(embCfg.ProviderID))
		for _, p := range ai.EmbeddingPresets() {
			add(s.embeddingAPIKey(p.ID))
		}
		if s.mcpSrv != nil {
			add(s.mcpSrv.RevealToken())
		}
		for _, k := range []string{"sync_config_v1", "sync_config"} {
			if raw, err := s.db.GetSetting(k); err == nil && strings.TrimSpace(raw) != "" {
				addSyncSecrets(raw, add)
			}
		}
	}
	if s.cfg.DataDir != "" {
		if raw, err := os.ReadFile(filepath.Join(s.cfg.DataDir, "sync_config.json")); err == nil {
			addSyncSecrets(string(raw), add)
		}
	}
	return out
}

func addSyncSecrets(raw string, add func(string)) {
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return
	}
	for _, field := range []string{"webdavPassword", "password", "token", "secret"} {
		if v, ok := m[field].(string); ok {
			add(v)
		}
	}
}

func sanitizeDiagnosticText(s string, secrets []string) string {
	if s == "" {
		return ""
	}
	for _, sec := range secrets {
		if sec != "" && strings.Contains(s, sec) {
			s = strings.ReplaceAll(s, sec, "[REDACTED]")
		}
	}
	if home, err := os.UserHomeDir(); err == nil && len(home) > 1 {
		s = strings.ReplaceAll(s, home, "~")
	}
	s = reDiagPhone.ReplaceAllString(s, "[PHONE_REDACTED]")
	s = reDiagSecret.ReplaceAllString(s, "[REDACTED]")
	return s
}

func redactURLCredentials(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "[INVALID_URL]"
	}
	if u.User != nil {
		u.User = nil
	}
	return u.String()
}

func formatDiagBytes(n int64) string {
	if n < 0 {
		return "0 B"
	}
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.2f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.2f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func (s *Server) checkDiagDB() DiagnosticCheck {
	chk := DiagnosticCheck{
		ID:       "db",
		Category: "storage",
		Name:     "本地知识库 SQLite",
		Status:   "ok",
	}
	if s.db == nil {
		chk.Status = "error"
		chk.Summary = "数据库实例未初始化"
		return chk
	}
	stats, err := s.db.HealthStats()
	if err != nil || !stats.Readable {
		chk.Status = "error"
		chk.Summary = "无法读取本地 SQLite 数据库"
		if err != nil {
			chk.Detail = err.Error()
		}
		return chk
	}

	var totalSize int64
	for _, name := range []string{"learn.db", "learn.db-wal", "learn.db-shm"} {
		if st, err := os.Stat(filepath.Join(s.cfg.DataDir, name)); err == nil && !st.IsDir() {
			totalSize += st.Size()
		}
	}
	chk.Summary = fmt.Sprintf("读写正常 · 体积 %s · 课程/书 %d · 文稿 %d · 划线 %d",
		formatDiagBytes(totalSize), stats.Products, stats.Articles, stats.Highlights)
	chk.Detail = fmt.Sprintf(
		"日志模式: %s | 复习卡: %d | 行动项: %d | 专题本: %d | 思维模型: %d | AI对话: %d | 向量: %d | 电子书章节文本: %d | 活动日志: %d",
		nz(stats.JournalMode, "default"),
		stats.ReviewCards,
		stats.ActionItems,
		stats.StudyTopics,
		stats.MentalModels,
		stats.AIThreads,
		stats.DocEmbeddings,
		stats.EbookChapterTexts,
		stats.ActivityHistory,
	)
	return chk
}

func (s *Server) checkDiagAuth() DiagnosticCheck {
	chk := DiagnosticCheck{
		ID:       "auth",
		Category: "account",
		Name:     "得到账号登录态",
	}
	if s.backend == nil {
		chk.Status = "warn"
		chk.Summary = "得到客户端未初始化"
		return chk
	}
	accounts := s.backend.Accounts()
	loggedIn := s.backend.LoggedIn()
	if !loggedIn {
		chk.Status = "warn"
		chk.Summary = fmt.Sprintf("当前未登录（已保存 %d 个账号记录）", len(accounts))
		chk.Detail = "未登录状态下可离线阅读本地缓存并浏览公开目录；登录后可同步书房与获取完整文稿"
		return chk
	}
	activeLabel := "当前激活账号"
	for _, a := range accounts {
		if a.Active {
			if name := strings.TrimSpace(a.Name); name != "" {
				// 避免昵称为手机号时外泄
				if !reDiagPhone.MatchString(name) {
					activeLabel = name
				}
			}
			break
		}
	}
	chk.Status = "ok"
	chk.Summary = fmt.Sprintf("已登录（%s，共 %d 个账号）", activeLabel, max(len(accounts), 1))
	chk.Detail = "凭证已本地安全保存（体检报告已脱敏，不含 Cookie / Token / 手机号）"
	return chk
}

func (s *Server) checkDiagAI(ctx context.Context) DiagnosticCheck {
	chk := DiagnosticCheck{
		ID:       "ai",
		Category: "ai",
		Name:     "AI 服务商与本机 Agent",
	}
	if s.aiSvc == nil {
		chk.Status = "error"
		chk.Summary = "AI 服务引擎未初始化"
		return chk
	}
	state := s.loadAIRoutingState()
	cat := ai.BuildProvidersCatalog(state, s.providerKeyReader(), s.aiSvc.HTTPClient())
	var readyProviders []string
	for _, p := range cat.Providers {
		if p.Ready {
			readyProviders = append(readyProviders, nz(p.Name, p.ID))
		}
	}

	agents := s.aiSvc.Agents().ListCached(ctx)
	var readyAgents []string
	var detectedAgents []string
	for _, ag := range agents {
		if ag.Binary == "" {
			continue
		}
		label := nz(ag.Name, ag.ID)
		if ag.LoginStatus == "needsLogin" {
			detectedAgents = append(detectedAgents, label+"(需登录)")
		} else {
			readyAgents = append(readyAgents, label)
			detectedAgents = append(detectedAgents, label+"(就绪)")
		}
	}

	defTarget := s.resolveAITarget(ctx, ai.ScenarioDefault, "", "")
	totalReady := len(readyProviders) + len(readyAgents)
	if defTarget.Ready || totalReady > 0 {
		chk.Status = "ok"
		chk.Summary = fmt.Sprintf("已就绪 %d 个 HTTP 服务商、%d 个本机 Agent（默认：%s）",
			len(readyProviders), len(readyAgents), nz(defTarget.Label(), state.DefaultProvider))
	} else {
		chk.Status = "warn"
		chk.Summary = "尚未检测到可用的 AI 服务商或本机 CLI Agent"
	}

	var details []string
	if len(readyProviders) > 0 {
		details = append(details, "就绪服务商: "+strings.Join(readyProviders, ", "))
	} else {
		details = append(details, "就绪服务商: 无")
	}
	if len(detectedAgents) > 0 {
		details = append(details, "本机 CLI Agent: "+strings.Join(detectedAgents, ", "))
	} else {
		details = append(details, "本机 CLI Agent: 未扫描到或未安装")
	}
	details = append(details, "默认路由: "+nz(state.DefaultProvider, "deepseek")+"/"+nz(state.DefaultModel, "默认"))
	chk.Detail = strings.Join(details, " | ")
	return chk
}

func (s *Server) checkDiagEmbedding() DiagnosticCheck {
	chk := DiagnosticCheck{
		ID:       "embedding",
		Category: "ai",
		Name:     "语义向量检索 (Embedding)",
	}
	cfg := s.loadEmbeddingConfig()
	hasKey := s.embeddingAPIKey(cfg.ProviderID) != ""
	st := s.embeddingStatus()

	if !cfg.Enabled {
		chk.Status = "ok"
		chk.Summary = "未启用（当前使用 SQLite FTS5 全文检索）"
		if st.IndexedCount > 0 {
			chk.Detail = fmt.Sprintf("历史已缓存向量: %d 篇", st.IndexedCount)
		}
		return chk
	}

	isLocal := isLoopbackHTTPURL(cfg.BaseURL)
	if strings.TrimSpace(cfg.BaseURL) == "" || strings.TrimSpace(cfg.Model) == "" || (!hasKey && !isLocal) {
		chk.Status = "warn"
		chk.Summary = "已开启语义向量，但接口地址、模型或 API Key 未配置完整"
		chk.Detail = fmt.Sprintf("服务商: %s | 模型: %s | 已配置密钥: %t", nz(cfg.ProviderID, "custom"), nz(cfg.Model, "未填写"), hasKey)
		return chk
	}
	if strings.TrimSpace(st.LastError) != "" {
		chk.Status = "warn"
		chk.Summary = fmt.Sprintf("最近一次索引出现异常（已索引 %d/%d 篇）", st.IndexedCount, st.TotalDocs)
		chk.Detail = "最近错误: " + st.LastError
		return chk
	}
	chk.Status = "ok"
	runState := "空闲"
	if st.Running {
		runState = "索引中"
	}
	chk.Summary = fmt.Sprintf("已启用（%s）· 已索引 %d/%d 篇", runState, st.IndexedCount, st.TotalDocs)
	chk.Detail = fmt.Sprintf("服务商: %s | 模型: %s | 地址: %s", nz(cfg.ProviderID, "custom"), cfg.Model, redactURLCredentials(cfg.BaseURL))
	return chk
}

func isLoopbackHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	h := u.Hostname()
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) checkDiagMCP() DiagnosticCheck {
	chk := DiagnosticCheck{
		ID:       "mcp",
		Category: "integration",
		Name:     "本地知识大脑 MCP 服务",
	}
	if s.mcpSrv == nil {
		chk.Status = "warn"
		chk.Summary = "MCP 服务未初始化"
		return chk
	}
	st := s.mcpSrv.Status()
	if !st.Enabled {
		chk.Status = "ok"
		chk.Summary = "已按用户设置关闭"
		return chk
	}
	if !st.Running {
		chk.Status = "warn"
		chk.Summary = "已启用但当前未监听（可能为单测隔离或端口受限）"
		return chk
	}
	chk.Status = "ok"
	chk.Summary = fmt.Sprintf("运行中 · %s（提供 %d 个只读工具）", st.EndpointURL, len(st.Tools))
	chk.Detail = "仅绑定本机回环地址并启用 Bearer Token 校验（体检报告不输出明文 Token）"
	return chk
}

func (s *Server) checkDiagVideoEnv(ctx context.Context) DiagnosticCheck {
	chk := DiagnosticCheck{
		ID:       "video_env",
		Category: "media",
		Name:     "AI 视频生成环境",
	}
	detCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	env := ai.DetectVideoEnv(detCtx)

	boolTag := func(ok bool) string {
		if ok {
			return "可用"
		}
		return "缺失"
	}

	if env.FFmpegReady && env.ChromeReady && env.TTSReady {
		chk.Status = "ok"
		chk.Summary = "ffmpeg / Chrome / 系统 TTS 全部就绪"
	} else if env.FFmpegReady {
		chk.Status = "warn"
		var missing []string
		if !env.ChromeReady {
			missing = append(missing, "Chrome（将回退内置轻纸 PNG 渲染）")
		}
		if !env.TTSReady {
			missing = append(missing, "系统 TTS（将生成无声视频）")
		}
		chk.Summary = "ffmpeg 已就绪，缺少 " + strings.Join(missing, "、")
	} else {
		chk.Status = "warn"
		chk.Summary = "未检测到 ffmpeg（可生成交互 HTML 预览，暂无法编码 MP4）"
	}

	ttsDesc := boolTag(env.TTSReady)
	if env.TTSReady && strings.TrimSpace(env.TTSVoice) != "" {
		ttsDesc += " (" + env.TTSVoice + ")"
	}
	chk.Detail = fmt.Sprintf("ffmpeg: %s | Chrome: %s | 系统 TTS: %s",
		boolTag(env.FFmpegReady), boolTag(env.ChromeReady), ttsDesc)
	return chk
}

type diagSyncConfigSnapshot struct {
	Enabled     bool   `json:"enabled"`
	Mode        string `json:"mode"`
	LocalFolder string `json:"localFolder"`
	WebDAVURL   string `json:"webdavUrl"`
	WebDAVUser  string `json:"webdavUser"`
	HasPassword bool   `json:"hasPassword"`
}

func (s *Server) loadSyncConfigForDiagnostics() (diagSyncConfigSnapshot, bool) {
	var raw string
	if s.db != nil {
		for _, key := range []string{"sync_config_v1", "sync_config"} {
			if v, err := s.db.GetSetting(key); err == nil && strings.TrimSpace(v) != "" {
				raw = v
				break
			}
		}
	}
	if raw == "" && s.cfg.DataDir != "" {
		if b, err := os.ReadFile(filepath.Join(s.cfg.DataDir, "sync_config.json")); err == nil && len(b) > 0 {
			raw = string(b)
		}
	}
	if strings.TrimSpace(raw) == "" {
		return diagSyncConfigSnapshot{Mode: "off"}, false
	}
	var snap diagSyncConfigSnapshot
	if json.Unmarshal([]byte(raw), &snap) != nil {
		return diagSyncConfigSnapshot{Mode: "off"}, false
	}
	if strings.TrimSpace(snap.Mode) == "" {
		snap.Mode = "off"
	}
	return snap, true
}

func (s *Server) checkDiagSync() DiagnosticCheck {
	chk := DiagnosticCheck{
		ID:       "sync",
		Category: "sync",
		Name:     "本地同步与外部集成",
	}
	syncCfg, hasSync := s.loadSyncConfigForDiagnostics()
	obsCfg := s.loadObsidianConfig()

	var details []string
	chk.Status = "ok"

	if !hasSync || !syncCfg.Enabled || syncCfg.Mode == "off" {
		chk.Summary = "多端云同步未启用（数据仅保存在本地）"
		details = append(details, "云同步: 关闭")
	} else {
		switch syncCfg.Mode {
		case "local_folder":
			dir := strings.TrimSpace(syncCfg.LocalFolder)
			if dir == "" {
				chk.Status = "warn"
				chk.Summary = "已选择本机云盘文件夹同步，但未设置目录路径"
				details = append(details, "云同步: local_folder（未填目录）")
			} else if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				chk.Status = "warn"
				chk.Summary = "本机云盘同步目录不存在或不可访问"
				details = append(details, "云同步: local_folder（目录不可达: "+dir+"）")
			} else {
				chk.Summary = "已启用本机云盘文件夹同步（目录可访问）"
				details = append(details, "云同步: local_folder ("+dir+")")
			}
		case "webdav":
			u := strings.TrimSpace(syncCfg.WebDAVURL)
			if u == "" || validateHTTPBaseURL(u) != nil {
				chk.Status = "warn"
				chk.Summary = "已选择 WebDAV 同步，但服务端地址无效"
				details = append(details, "云同步: webdav（地址无效）")
			} else {
				chk.Summary = "已启用 WebDAV 多端同步"
				details = append(details, "云同步: webdav ("+redactURLCredentials(u)+")")
			}
		default:
			chk.Status = "warn"
			chk.Summary = "未知的同步模式: " + syncCfg.Mode
			details = append(details, "云同步: "+syncCfg.Mode)
		}
	}

	if vp := strings.TrimSpace(obsCfg.VaultPath); vp != "" {
		if st, err := os.Stat(vp); err == nil && st.IsDir() {
			details = append(details, "Obsidian 仓库: 已配置且可访问")
		} else {
			if chk.Status == "ok" {
				chk.Status = "warn"
			}
			details = append(details, "Obsidian 仓库: 目录不可访问")
		}
	} else {
		details = append(details, "Obsidian 仓库: 未配置")
	}

	chk.Detail = strings.Join(details, " | ")
	return chk
}

func renderDiagnosticsMarkdown(rep DiagnosticsReport) string {
	var b strings.Builder
	b.WriteString("# 细品得到（DedaoSip）本地体检报告\n\n")
	b.WriteString(fmt.Sprintf("- 生成时间：%s\n", time.Unix(rep.GeneratedAt, 0).Format("2006-01-02 15:04:05")))
	b.WriteString(fmt.Sprintf("- 运行环境：%s / %s（版本 %s）\n", rep.OS, rep.Arch, nz(rep.Version, appVersion)))
	b.WriteString("- 隐私说明：本报告已自动脱敏，不包含任何 Cookie、Token、API Key、WebDAV 密码或手机号。\n\n")
	b.WriteString("| 分类 | 检查项 | 状态 | 摘要 |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	for _, c := range rep.Checks {
		badge := "OK"
		switch c.Status {
		case "warn":
			badge = "WARN"
		case "error":
			badge = "ERROR"
		}
		summary := strings.ReplaceAll(c.Summary, "|", "\\|")
		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n", c.Category, c.Name, badge, summary))
	}
	b.WriteString("\n## 详细诊断\n\n")
	for _, c := range rep.Checks {
		b.WriteString(fmt.Sprintf("- **%s** (`%s`): %s\n", c.Name, c.Status, c.Summary))
		if strings.TrimSpace(c.Detail) != "" {
			b.WriteString(fmt.Sprintf("  - %s\n", c.Detail))
		}
	}
	return b.String()
}

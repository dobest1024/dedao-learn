package sync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	gosync "sync"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/db"
	"dedao-learn/internal/sysutil"

	_ "modernc.org/sqlite"
)

const (
	// SnapshotVersion 当前远端分域快照格式版本。
	SnapshotVersion = 1
	// TombstoneTTLSeconds 删除墓碑保留 90 天防复活。
	TombstoneTTLSeconds = 90 * 24 * 60 * 60

	syncConfigFileName   = "sync_config.json"
	syncConfigSettingKey = "sync_config_v1"
	syncStateSettingKey  = "sync_state_v1"
	memoryItemID         = "memory_md"
	maxMemorySyncBytes   = 64 * 1024
)

// 同步模式常量。
const (
	ModeOff         = "off"
	ModeLocalFolder = "local_folder"
	ModeWebDAV      = "webdav"
)

// 支持同步的数据域常量。
const (
	DomainHighlights = "highlights"
	DomainActions    = "actions"
	DomainReviews    = "reviews"
	DomainTopics     = "topics"
	DomainModels     = "models"
	DomainAIThreads  = "ai_threads"
	DomainMemory     = "memory"
)

// AllDomains 按稳定顺序排列的全部同步域。
var AllDomains = []string{
	DomainHighlights,
	DomainActions,
	DomainReviews,
	DomainTopics,
	DomainModels,
	DomainAIThreads,
	DomainMemory,
}

// DomainFlags 各数据域同步开关（默认全部开启）。
type DomainFlags struct {
	Highlights bool `json:"highlights"`
	Actions    bool `json:"actions"`
	Reviews    bool `json:"reviews"`
	Topics     bool `json:"topics"`
	Models     bool `json:"models"`
	AIThreads  bool `json:"ai_threads"`
	Memory     bool `json:"memory"`
}

// DefaultDomainFlags 返回全部开启的默认同步域配置。
func DefaultDomainFlags() DomainFlags {
	return DomainFlags{
		Highlights: true,
		Actions:    true,
		Reviews:    true,
		Topics:     true,
		Models:     true,
		AIThreads:  true,
		Memory:     true,
	}
}

// Enabled 判断指定数据域是否开启同步。
func (f DomainFlags) Enabled(domain string) bool {
	switch domain {
	case DomainHighlights:
		return f.Highlights
	case DomainActions:
		return f.Actions
	case DomainReviews:
		return f.Reviews
	case DomainTopics:
		return f.Topics
	case DomainModels:
		return f.Models
	case DomainAIThreads:
		return f.AIThreads
	case DomainMemory:
		return f.Memory
	default:
		return false
	}
}

// Config 持久化在 <DataDir>/sync_config.json（0600 权限）的完整云同步配置。
type Config struct {
	Enabled             bool        `json:"enabled"`
	Mode                string      `json:"mode"` // "off" | "local_folder" | "webdav"
	LocalFolderPath     string      `json:"localFolderPath"`
	WebDAVURL           string      `json:"webdavUrl"`
	WebDAVBasePath      string      `json:"webdavBasePath"`
	WebDAVUsername      string      `json:"webdavUsername"`
	WebDAVPassword      string      `json:"webdavPassword,omitempty"`
	AutoSyncIntervalMin int         `json:"autoSyncIntervalMin"`
	Domains             DomainFlags `json:"domains"`
}

// PublicConfig 脱敏后的云同步配置（绝不返回明文密码，仅返回 hasPassword）。
type PublicConfig struct {
	Enabled             bool        `json:"enabled"`
	Mode                string      `json:"mode"`
	LocalFolder         string      `json:"localFolder"`
	LocalFolderPath     string      `json:"localFolderPath"`
	WebDAVURL           string      `json:"webdavUrl"`
	WebDAVBasePath      string      `json:"webdavBasePath"`
	WebDAVUser          string      `json:"webdavUser"`
	WebDAVUsername      string      `json:"webdavUsername"`
	HasPassword         bool        `json:"hasPassword"`
	AutoSync            bool        `json:"autoSync"`
	IntervalMinutes     int         `json:"intervalMinutes"`
	AutoSyncIntervalMin int         `json:"autoSyncIntervalMin"`
	Domains             DomainFlags `json:"domains"`
}

// ConfigUpdateRequest PUT /api/sync/config 更新请求（留空密码保持原密码，clearPassword=true 清空）。
// 同时兼容 localFolder/localFolderPath、webdavUser/webdavUsername、intervalMinutes/autoSyncIntervalMin 别名，
// 且 domains 支持局部布尔补丁（未传字段保持原值）。
type ConfigUpdateRequest struct {
	Enabled             *bool           `json:"enabled"`
	Mode                *string         `json:"mode"`
	LocalFolder         *string         `json:"localFolder"`
	LocalFolderPath     *string         `json:"localFolderPath"`
	WebDAVURL           *string         `json:"webdavUrl"`
	WebDAVBasePath      *string         `json:"webdavBasePath"`
	WebDAVUser          *string         `json:"webdavUser"`
	WebDAVUsername      *string         `json:"webdavUsername"`
	WebDAVPassword      *string         `json:"webdavPassword"`
	ClearPassword       bool            `json:"clearPassword"`
	AutoSync            *bool           `json:"autoSync"`
	IntervalMinutes     *int            `json:"intervalMinutes"`
	AutoSyncIntervalMin *int            `json:"autoSyncIntervalMin"`
	Domains             map[string]bool `json:"domains"`
}

// DefaultConfig 返回默认关闭的云同步配置。
func DefaultConfig() Config {
	return Config{
		Enabled:        false,
		Mode:           ModeOff,
		WebDAVBasePath: defaultWebDAVBasePath,
		Domains:        DefaultDomainFlags(),
	}
}

// Public 返回脱敏后的公开配置视图。
func (c Config) Public() PublicConfig {
	return PublicConfig{
		Enabled:             c.Enabled,
		Mode:                c.Mode,
		LocalFolder:         c.LocalFolderPath,
		LocalFolderPath:     c.LocalFolderPath,
		WebDAVURL:           c.WebDAVURL,
		WebDAVBasePath:      c.WebDAVBasePath,
		WebDAVUser:          c.WebDAVUsername,
		WebDAVUsername:      c.WebDAVUsername,
		HasPassword:         c.WebDAVPassword != "",
		AutoSync:            c.AutoSyncIntervalMin > 0,
		IntervalMinutes:     c.AutoSyncIntervalMin,
		AutoSyncIntervalMin: c.AutoSyncIntervalMin,
		Domains:             c.Domains,
	}
}

// DomainSnapshot 远端 <domain>.json 快照结构。
type DomainSnapshot struct {
	Version    int               `json:"version"`
	Domain     string            `json:"domain"`
	UpdatedAt  int64             `json:"updatedAt"`
	Items      []json.RawMessage `json:"items"`
	Tombstones map[string]int64  `json:"tombstones"`
}

// DomainSyncResult 单个数据域同步统计。
type DomainSyncResult struct {
	Domain  string   `json:"domain"`
	Pulled  int      `json:"pulled"`
	Pushed  int      `json:"pushed"`
	Skipped int      `json:"skipped"`
	Errors  []string `json:"errors"`
}

// SyncRunResult 一次全站双向同步结果。
type SyncRunResult struct {
	SyncedAt int64                       `json:"syncedAt"`
	Status   string                      `json:"status"` // "ok" | "partial" | "error"
	Mode     string                      `json:"mode"`
	Domains  map[string]DomainSyncResult `json:"domains"`
	Pulled   int                         `json:"pulled"`
	Pushed   int                         `json:"pushed"`
	Skipped  int                         `json:"skipped"`
	Errors   []string                    `json:"errors"`
}

// SyncStatus GET /api/sync/status 返回的同步状态摘要。
type SyncStatus struct {
	Enabled    bool   `json:"enabled"`
	Mode       string `json:"mode"`
	LastSyncAt int64  `json:"lastSyncAt"`
	LastStatus string `json:"lastStatus"` // "idle" | "ok" | "partial" | "error"
	LastError  string `json:"lastError"`
	Running    bool   `json:"running"`
}

type itemSyncMeta struct {
	Hash      string `json:"hash"`
	UpdatedAt int64  `json:"updatedAt"`
}

type domainSyncState struct {
	HasSynced      bool                    `json:"hasSynced"`
	LastSyncedAt   int64                   `json:"lastSyncedAt"`
	LastRemoteETag string                  `json:"lastRemoteETag"`
	LastRemoteHash string                  `json:"lastRemoteHash"`
	LastLocalHash  string                  `json:"lastLocalHash"`
	Items          map[string]itemSyncMeta `json:"items"`
	Tombstones     map[string]int64        `json:"tombstones"`
}

type persistedSyncState struct {
	TargetKey  string                      `json:"targetKey"`
	LastSyncAt int64                       `json:"lastSyncAt"`
	LastStatus string                      `json:"lastStatus"`
	LastError  string                      `json:"lastError"`
	Domains    map[string]*domainSyncState `json:"domains"`
}

// Engine 封装配置持久化、传输构建与分域双向增量合并引擎。
type Engine struct {
	dataDir string
	db      *db.DB

	cfgMu   gosync.RWMutex
	runMu   gosync.Mutex
	running bool
}

// NewEngine 创建全站云同步引擎。
func NewEngine(dataDir string, database *db.DB) *Engine {
	return &Engine{
		dataDir: strings.TrimSpace(dataDir),
		db:      database,
	}
}

func (e *Engine) now() time.Time {
	if e.db != nil {
		return e.db.Now()
	}
	return time.Now()
}

func (e *Engine) configPath() string {
	return filepath.Join(e.dataDir, syncConfigFileName)
}

func (e *Engine) dbPath() string {
	return filepath.Join(e.dataDir, "learn.db")
}

// LoadConfig 读取持久化同步配置（不存在时返回默认配置）。
func (e *Engine) LoadConfig() (Config, error) {
	e.cfgMu.RLock()
	defer e.cfgMu.RUnlock()
	return e.loadConfigLocked()
}

func (e *Engine) currentScope() string {
	if e.db == nil {
		return ""
	}
	scope, err := e.db.LearningScope()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(scope)
}

func syncConfigKeyForScope(scope string) string {
	if scope == "" {
		return syncConfigSettingKey
	}
	return syncConfigSettingKey + ":" + scope
}

func syncStateKeyForScope(scope string) string {
	if scope == "" {
		return syncStateSettingKey
	}
	return syncStateSettingKey + ":" + scope
}

func (e *Engine) loadConfigLocked() (Config, error) {
	cfg := DefaultConfig()
	scope := e.currentScope()
	if e.db != nil {
		if raw, err := e.db.GetSetting(syncConfigKeyForScope(scope)); err == nil && strings.TrimSpace(raw) != "" {
			if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
				return DefaultConfig(), fmt.Errorf("解析同步配置失败：%w", err)
			}
			normalizeConfig(&cfg)
			return cfg, nil
		}
	}
	// 仅在空作用域（未绑定账号）下兼容读取旧版根目录 sync_config.json，绝不泄露给登录账号。
	if scope != "" || e.dataDir == "" {
		return cfg, nil
	}
	raw, err := os.ReadFile(e.configPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return DefaultConfig(), fmt.Errorf("解析同步配置失败：%w", err)
	}
	normalizeConfig(&cfg)
	return cfg, nil
}

func normalizeConfig(cfg *Config) {
	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	switch cfg.Mode {
	case ModeOff, ModeLocalFolder, ModeWebDAV:
	case "":
		cfg.Mode = ModeOff
	}
	cfg.LocalFolderPath = strings.TrimSpace(cfg.LocalFolderPath)
	cfg.WebDAVURL = strings.TrimSpace(cfg.WebDAVURL)
	cfg.WebDAVBasePath = strings.Trim(strings.TrimSpace(cfg.WebDAVBasePath), "/")
	if cfg.WebDAVBasePath == "" {
		cfg.WebDAVBasePath = defaultWebDAVBasePath
	}
	cfg.WebDAVUsername = strings.TrimSpace(cfg.WebDAVUsername)
	if cfg.AutoSyncIntervalMin < 0 {
		cfg.AutoSyncIntervalMin = 0
	}
	if cfg.Mode == ModeOff {
		cfg.Enabled = false
	}
}

// ValidateConfig 校验同步配置合法性。
func ValidateConfig(cfg Config) error {
	switch cfg.Mode {
	case ModeOff, ModeLocalFolder, ModeWebDAV:
	default:
		return fmt.Errorf("不支持的同步模式：%q", cfg.Mode)
	}
	if cfg.WebDAVBasePath != "" {
		if _, err := NormalizeRelPath(strings.Trim(cfg.WebDAVBasePath, "/")); err != nil {
			return fmt.Errorf("WebDAV 同步子目录非法：%w", err)
		}
	}
	if cfg.Enabled && cfg.Mode == ModeLocalFolder {
		if _, err := NewLocalFolderTransport(cfg.LocalFolderPath); err != nil {
			return err
		}
	}
	if cfg.Enabled && cfg.Mode == ModeWebDAV {
		if _, err := NewWebDAVTransport(WebDAVConfig{
			Endpoint: cfg.WebDAVURL,
			BasePath: cfg.WebDAVBasePath,
			Username: cfg.WebDAVUsername,
			Password: cfg.WebDAVPassword,
		}); err != nil {
			return err
		}
	}
	return nil
}

// SaveConfig 校验并以 0600 权限原子保存同步配置。
func (e *Engine) SaveConfig(cfg Config) (Config, error) {
	normalizeConfig(&cfg)
	if err := ValidateConfig(cfg); err != nil {
		return Config{}, err
	}
	e.cfgMu.Lock()
	defer e.cfgMu.Unlock()
	if err := e.writeConfigLocked(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// UpdateConfig 合并更新配置（留空密码保留原值，clearPassword=true 清空密码）。
func (e *Engine) UpdateConfig(req ConfigUpdateRequest) (Config, error) {
	e.cfgMu.Lock()
	defer e.cfgMu.Unlock()

	cfg, err := e.loadConfigLocked()
	if err != nil {
		cfg = DefaultConfig()
	}
	applyConfigUpdate(&cfg, req)
	normalizeConfig(&cfg)
	if err := ValidateConfig(cfg); err != nil {
		return Config{}, err
	}
	if err := e.writeConfigLocked(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func applyConfigUpdate(cfg *Config, req ConfigUpdateRequest) {
	if req.Mode != nil {
		m := strings.ToLower(strings.TrimSpace(*req.Mode))
		if m == "" {
			m = ModeOff
		}
		cfg.Mode = m
		if req.Enabled == nil {
			cfg.Enabled = (m != ModeOff)
		}
	}
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if req.LocalFolder != nil {
		cfg.LocalFolderPath = strings.TrimSpace(*req.LocalFolder)
	}
	if req.LocalFolderPath != nil {
		cfg.LocalFolderPath = strings.TrimSpace(*req.LocalFolderPath)
	}
	if req.WebDAVURL != nil {
		cfg.WebDAVURL = strings.TrimSpace(*req.WebDAVURL)
	}
	if req.WebDAVBasePath != nil {
		cfg.WebDAVBasePath = strings.Trim(strings.TrimSpace(*req.WebDAVBasePath), "/")
	}
	if req.WebDAVUser != nil {
		cfg.WebDAVUsername = strings.TrimSpace(*req.WebDAVUser)
	}
	if req.WebDAVUsername != nil {
		cfg.WebDAVUsername = strings.TrimSpace(*req.WebDAVUsername)
	}
	if req.ClearPassword {
		cfg.WebDAVPassword = ""
	} else if req.WebDAVPassword != nil && *req.WebDAVPassword != "" {
		cfg.WebDAVPassword = *req.WebDAVPassword
	}
	if req.IntervalMinutes != nil {
		cfg.AutoSyncIntervalMin = *req.IntervalMinutes
	}
	if req.AutoSyncIntervalMin != nil {
		cfg.AutoSyncIntervalMin = *req.AutoSyncIntervalMin
	}
	if req.AutoSync != nil {
		if !*req.AutoSync {
			cfg.AutoSyncIntervalMin = 0
		} else if cfg.AutoSyncIntervalMin <= 0 {
			cfg.AutoSyncIntervalMin = 15
		}
	}
	if len(req.Domains) > 0 {
		for k, v := range req.Domains {
			switch k {
			case DomainHighlights:
				cfg.Domains.Highlights = v
			case DomainActions:
				cfg.Domains.Actions = v
			case DomainReviews:
				cfg.Domains.Reviews = v
			case DomainTopics:
				cfg.Domains.Topics = v
			case DomainModels:
				cfg.Domains.Models = v
			case DomainAIThreads:
				cfg.Domains.AIThreads = v
			case DomainMemory:
				cfg.Domains.Memory = v
			}
		}
	}
}

func (e *Engine) writeConfigLocked(cfg Config) error {
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	scope := e.currentScope()
	if e.db != nil {
		if err := e.db.SetSetting(syncConfigKeyForScope(scope), string(raw)); err != nil {
			return err
		}
	}
	// 仅在空作用域下同步写入 0600 的 sync_config.json，避免账号凭据落入共享文件。
	if scope == "" && e.dataDir != "" {
		if err := os.MkdirAll(e.dataDir, 0o700); err != nil {
			return err
		}
		return atomicWriteFile(e.configPath(), raw, 0o600)
	}
	return nil
}

func atomicWriteFile(dst string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, ".dedaosip-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	_ = tmp.Chmod(perm)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := sysutil.RenameRetry(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// BuildTransport 根据配置创建对应的传输后端。
func BuildTransport(cfg Config) (SyncTransport, error) {
	normalizeConfig(&cfg)
	switch cfg.Mode {
	case ModeLocalFolder:
		return NewLocalFolderTransport(cfg.LocalFolderPath)
	case ModeWebDAV:
		return NewWebDAVTransport(WebDAVConfig{
			Endpoint: cfg.WebDAVURL,
			BasePath: cfg.WebDAVBasePath,
			Username: cfg.WebDAVUsername,
			Password: cfg.WebDAVPassword,
		})
	default:
		return nil, ErrNotConfigured
	}
}

func configTargetKey(cfg Config) string {
	switch cfg.Mode {
	case ModeLocalFolder:
		return ModeLocalFolder + ":" + filepath.Clean(ExpandUserPath(cfg.LocalFolderPath))
	case ModeWebDAV:
		return ModeWebDAV + ":" + strings.TrimRight(cfg.WebDAVURL, "/") + "/" + strings.Trim(cfg.WebDAVBasePath, "/")
	default:
		return ModeOff
	}
}

func redactSecret(msg, secret string) string {
	if msg == "" || secret == "" {
		return msg
	}
	msg = strings.ReplaceAll(msg, secret, "[REDACTED]")
	if qe := url.QueryEscape(secret); qe != "" && qe != secret {
		msg = strings.ReplaceAll(msg, qe, "[REDACTED]")
	}
	return msg
}

func sanitizeWrappedErr(err error, secret string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrNotConfigured) || errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrInvalidPath) || errors.Is(err, ErrConflict) || errors.Is(err, ErrAlreadyRunning) {
		return err
	}
	return errors.New(redactSecret(err.Error(), secret))
}

// TestConnection 使用当前配置（叠加可选临时覆盖）执行连通性测试。
func (e *Engine) TestConnection(ctx context.Context, override *ConfigUpdateRequest) error {
	cfg, err := e.LoadConfig()
	if err != nil {
		return err
	}
	if override != nil {
		applyConfigUpdate(&cfg, *override)
		normalizeConfig(&cfg)
	}
	if cfg.Mode == ModeOff {
		return ErrNotConfigured
	}
	tr, err := BuildTransport(cfg)
	if err != nil {
		return sanitizeWrappedErr(err, cfg.WebDAVPassword)
	}
	if err := tr.Test(ctx); err != nil {
		return sanitizeWrappedErr(err, cfg.WebDAVPassword)
	}
	return nil
}

// Status 返回当前云同步配置状态、上次同步结果与运行态。
func (e *Engine) Status() SyncStatus {
	cfg, _ := e.LoadConfig()
	st := e.loadPersistedState()
	e.runMu.Lock()
	running := e.running
	e.runMu.Unlock()

	lastStatus := st.LastStatus
	if lastStatus == "" {
		lastStatus = "idle"
	}
	return SyncStatus{
		Enabled:    cfg.Enabled && cfg.Mode != ModeOff,
		Mode:       cfg.Mode,
		LastSyncAt: st.LastSyncAt,
		LastStatus: lastStatus,
		LastError:  redactSecret(st.LastError, cfg.WebDAVPassword),
		Running:    running,
	}
}

func (e *Engine) loadPersistedState() persistedSyncState {
	st := persistedSyncState{Domains: map[string]*domainSyncState{}}
	if e.db == nil {
		return st
	}
	scope := e.currentScope()
	raw, err := e.db.GetSetting(syncStateKeyForScope(scope))
	if (err != nil || strings.TrimSpace(raw) == "") && scope == "" {
		// 兼容读取旧键 cloud_sync_state_v1
		raw, err = e.db.GetSetting("cloud_sync_state_v1")
	}
	if err != nil || strings.TrimSpace(raw) == "" {
		return st
	}
	_ = json.Unmarshal([]byte(raw), &st)
	if st.Domains == nil {
		st.Domains = map[string]*domainSyncState{}
	}
	return st
}

func (e *Engine) savePersistedState(st persistedSyncState) error {
	if e.db == nil {
		return nil
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return e.db.SetSetting(syncStateKeyForScope(e.currentScope()), string(raw))
}

// RunOptions 可选的同步锁/账号守卫回调，确保远端 I/O 期间不持有账号锁。
type RunOptions struct {
	WithReadLock  func(fn func() error) error
	WithWriteLock func(fn func() error) error
}

// Run 按持久化配置执行一次全站双向增量同步。
func (e *Engine) Run(ctx context.Context) (SyncRunResult, error) {
	return e.RunWithOptions(ctx, RunOptions{})
}

// RunWithOptions 按持久化配置执行同步，并在本地读写阶段调用可选账号守卫。
func (e *Engine) RunWithOptions(ctx context.Context, opts RunOptions) (SyncRunResult, error) {
	var cfg Config
	var err error
	if opts.WithReadLock != nil {
		err = opts.WithReadLock(func() error {
			cfg, err = e.LoadConfig()
			return err
		})
	} else {
		cfg, err = e.LoadConfig()
	}
	if err != nil {
		return SyncRunResult{}, err
	}
	if !cfg.Enabled || cfg.Mode == ModeOff {
		return SyncRunResult{}, ErrNotConfigured
	}
	tr, err := BuildTransport(cfg)
	if err != nil {
		return SyncRunResult{}, errors.New(redactSecret(err.Error(), cfg.WebDAVPassword))
	}
	return e.runWithTransportAndOptions(ctx, cfg, tr, opts)
}

// RunWithTransport 使用指定传输后端执行一次双向增量同步（便于测试注入自定义或统计型 Transport）。
func (e *Engine) RunWithTransport(ctx context.Context, cfg Config, tr SyncTransport) (SyncRunResult, error) {
	return e.runWithTransportAndOptions(ctx, cfg, tr, RunOptions{})
}

func (e *Engine) runWithTransportAndOptions(ctx context.Context, cfg Config, tr SyncTransport, opts RunOptions) (SyncRunResult, error) {
	if e.db == nil {
		return SyncRunResult{}, errors.New("sync engine: database is nil")
	}
	normalizeConfig(&cfg)

	e.runMu.Lock()
	if e.running {
		e.runMu.Unlock()
		return SyncRunResult{}, ErrAlreadyRunning
	}
	e.running = true
	e.runMu.Unlock()
	defer func() {
		e.runMu.Lock()
		e.running = false
		e.runMu.Unlock()
	}()

	nowUnix := e.now().Unix()
	res := SyncRunResult{
		SyncedAt: nowUnix,
		Status:   "ok",
		Mode:     cfg.Mode,
		Domains:  make(map[string]DomainSyncResult, len(AllDomains)),
		Errors:   []string{},
	}

	sqlDB, err := e.openSQLite()
	if err != nil {
		errMsg := redactSecret(err.Error(), cfg.WebDAVPassword)
		e.recordRunFailure(cfg, nowUnix, errMsg)
		return res, errors.New(errMsg)
	}
	defer sqlDB.Close()

	var scope string
	var state persistedSyncState
	loadMeta := func() error {
		var sErr error
		scope, sErr = e.db.LearningScope()
		if sErr != nil {
			return sErr
		}
		state = e.loadPersistedState()
		return nil
	}
	if opts.WithReadLock != nil {
		err = opts.WithReadLock(loadMeta)
	} else {
		err = loadMeta()
	}
	if err != nil {
		return res, err
	}
	targetKey := configTargetKey(cfg)
	if state.TargetKey != "" && state.TargetKey != targetKey {
		// 远端目标已变更：清空远端 ETag/Hash 缓存以强制完整对齐，保留本地墓碑
		for _, ds := range state.Domains {
			if ds != nil {
				ds.HasSynced = false
				ds.LastRemoteETag = ""
				ds.LastRemoteHash = ""
			}
		}
	}
	state.TargetKey = targetKey

	errCount := 0
	activeCount := 0
	for _, domain := range AllDomains {
		if !cfg.Domains.Enabled(domain) {
			res.Domains[domain] = DomainSyncResult{
				Domain:  domain,
				Skipped: 1,
				Errors:  []string{},
			}
			res.Skipped++
			continue
		}
		activeCount++
		// 隔离全部 7 个域的远端文件和本地删除记录，避免切换账号串号或误判删除。
		key := domain
		if scope != "" {
			key += "-" + SHA256Hex([]byte(scope))
		}
		ds := state.Domains[key]
		if ds == nil {
			ds = &domainSyncState{
				Items:      map[string]itemSyncMeta{},
				Tombstones: map[string]int64{},
			}
			state.Domains[key] = ds
		}
		if ds.Items == nil {
			ds.Items = map[string]itemSyncMeta{}
		}
		if ds.Tombstones == nil {
			ds.Tombstones = map[string]int64{}
		}

		dRes, abortErr := e.syncDomainWithOptions(ctx, tr, sqlDB, domain, key+".json", ds, nowUnix, cfg.WebDAVPassword, opts)
		if abortErr != nil {
			return res, abortErr
		}
		res.Domains[domain] = dRes
		res.Pulled += dRes.Pulled
		res.Pushed += dRes.Pushed
		res.Skipped += dRes.Skipped
		if len(dRes.Errors) > 0 {
			errCount++
			res.Errors = append(res.Errors, dRes.Errors...)
		}
	}

	if errCount == 0 {
		res.Status = "ok"
		state.LastError = ""
	} else if errCount < activeCount {
		res.Status = "partial"
		state.LastError = strings.Join(res.Errors, "; ")
	} else {
		res.Status = "error"
		state.LastError = strings.Join(res.Errors, "; ")
	}
	state.LastSyncAt = nowUnix
	state.LastStatus = res.Status
	saveState := func() error {
		return e.savePersistedState(state)
	}
	if opts.WithWriteLock != nil {
		if err := opts.WithWriteLock(saveState); err != nil {
			return res, err
		}
	} else {
		_ = saveState()
	}
	return res, nil
}

func (e *Engine) recordRunFailure(cfg Config, nowUnix int64, errMsg string) {
	st := e.loadPersistedState()
	st.LastSyncAt = nowUnix
	st.LastStatus = "error"
	st.LastError = redactSecret(errMsg, cfg.WebDAVPassword)
	_ = e.savePersistedState(st)
}

func (e *Engine) openSQLite() (*sql.DB, error) {
	p := e.dbPath()
	dsn := sysutil.SQLiteFileDSN(p, "_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)")
	s, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开本地知识库失败：%w", err)
	}
	s.SetMaxOpenConns(1)
	if err := s.Ping(); err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("连接本地知识库失败：%w", err)
	}
	return s, nil
}

// ───────────────────────── 分域条目模型与双向合并算法 ─────────────────────────

type syncRecord struct {
	ID        string
	UpdatedAt int64
	Hash      string
	Raw       json.RawMessage
}

type domainAdapter interface {
	LoadLocal(e *Engine) ([]syncRecord, error)
	ParseRemote(raw json.RawMessage) (syncRecord, error)
	ApplyLocal(e *Engine, sqlDB *sql.DB, upserts []syncRecord, deleteIDs []string) error
}

func getDomainAdapter(domain string) domainAdapter {
	switch domain {
	case DomainHighlights:
		return highlightsAdapter{}
	case DomainActions:
		return actionsAdapter{}
	case DomainReviews:
		return reviewsAdapter{}
	case DomainTopics:
		return topicsAdapter{}
	case DomainModels:
		return modelsAdapter{}
	case DomainAIThreads:
		return aiThreadsAdapter{}
	case DomainMemory:
		return memoryAdapter{}
	default:
		return nil
	}
}

func (e *Engine) syncDomainWithOptions(
	ctx context.Context,
	tr SyncTransport,
	sqlDB *sql.DB,
	domain, relPath string,
	ds *domainSyncState,
	nowUnix int64,
	secret string,
	opts RunOptions,
) (DomainSyncResult, error) {
	res := DomainSyncResult{
		Domain: domain,
		Errors: []string{},
	}
	adapter := getDomainAdapter(domain)
	if adapter == nil {
		res.Errors = append(res.Errors, "未知同步域："+domain)
		return res, nil
	}

	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			res.Errors = append(res.Errors, redactSecret(err.Error(), secret))
			return res, nil
		}

		// 1. 读取本机当前数据并计算每个条目的有效 updatedAt（短读锁保护）
		var localList []syncRecord
		var err error
		if opts.WithReadLock != nil {
			err = opts.WithReadLock(func() error {
				var lErr error
				localList, lErr = adapter.LoadLocal(e)
				return lErr
			})
			if errors.Is(err, ErrAccountChanged) {
				return res, err
			}
		} else {
			localList, err = adapter.LoadLocal(e)
		}
		if err != nil {
			res.Errors = append(res.Errors, domain+": 读取本地数据失败: "+redactSecret(err.Error(), secret))
			return res, nil
		}
		localMap := make(map[string]syncRecord, len(localList))
		for _, rec := range localList {
			if rec.ID == "" {
				continue
			}
			if prev, existed := ds.Items[rec.ID]; existed {
				if rec.Hash != prev.Hash {
					if rec.UpdatedAt < nowUnix {
						rec.UpdatedAt = nowUnix
					}
					if rec.UpdatedAt <= prev.UpdatedAt {
						rec.UpdatedAt = prev.UpdatedAt + 1
					}
				} else if prev.UpdatedAt > rec.UpdatedAt {
					rec.UpdatedAt = prev.UpdatedAt
				}
			} else if rec.UpdatedAt <= 0 {
				rec.UpdatedAt = nowUnix
			}
			// 重新将 effective UpdatedAt 写回 Raw（确保动作/复习卡等无 updated_at 列的表携带正确时间戳）
			rec.Raw = stampUpdatedAtJSON(rec.Raw, rec.UpdatedAt)
			localMap[rec.ID] = rec
		}

		// 2. 识别本地删除（此前同步过但本地已不存在）并清理超过 90 天的过期墓碑
		localTombs := pruneTombstones(ds.Tombstones, nowUnix)
		for id, prev := range ds.Items {
			if _, exists := localMap[id]; !exists {
				delAt := nowUnix
				if delAt < prev.UpdatedAt {
					delAt = prev.UpdatedAt
				}
				if delAt > localTombs[id] {
					localTombs[id] = delAt
				}
			}
		}
		for id, rec := range localMap {
			if delAt, hasTomb := localTombs[id]; hasTomb && rec.UpdatedAt > delAt {
				delete(localTombs, id)
			}
		}

		// 3. 计算本地状态指纹
		localStateHash := computeDomainStateHash(localMap, localTombs)
		localChanged := !ds.HasSynced || localStateHash != ds.LastLocalHash

		// 4. 拉取远端快照并校验 ETag / SHA-256 快路径
		rawRemote, remoteETag, found, err := tr.Get(ctx, relPath)
		if err != nil {
			res.Errors = append(res.Errors, domain+": 读取远端快照失败: "+redactSecret(err.Error(), secret))
			return res, nil
		}

		var remoteBytesHash string
		if found {
			remoteBytesHash = SHA256Hex(rawRemote)
			etagSame := remoteETag != "" && ds.LastRemoteETag != "" && remoteETag == ds.LastRemoteETag
			hashSame := ds.LastRemoteHash != "" && remoteBytesHash == ds.LastRemoteHash
			if !localChanged && ds.HasSynced && (etagSame || hashSame) {
				res.Skipped = 1
				return res, nil
			}
		} else if len(localMap) == 0 && len(localTombs) == 0 {
			ds.HasSynced = true
			ds.LastSyncedAt = nowUnix
			ds.LastLocalHash = localStateHash
			res.Skipped = 1
			return res, nil
		}

		// 5. 解析远端快照
		remoteMap := map[string]syncRecord{}
		remoteTombs := map[string]int64{}
		remoteNeedsRewrite := false
		if found && len(rawRemote) > 0 {
			var snap DomainSnapshot
			if err := json.Unmarshal(rawRemote, &snap); err != nil {
				res.Errors = append(res.Errors, domain+": 解析远端快照失败: "+redactSecret(err.Error(), secret))
				return res, nil
			}
			if snap.Version > SnapshotVersion {
				res.Errors = append(res.Errors, fmt.Sprintf("%s: 远端快照版本 %d 高于当前支持版本 %d", domain, snap.Version, SnapshotVersion))
				return res, nil
			}
			for _, rawItem := range snap.Items {
				rec, err := adapter.ParseRemote(rawItem)
				if err != nil || rec.ID == "" {
					continue
				}
				if loc, ok := localMap[rec.ID]; ok && domain == DomainHighlights {
					// 旧客户端编辑笔记会丢弃未知字段。只补缺失的键，保留新版显式清空。
					merged := mergeHighlightMetadata(loc, rec, rawItem)
					if merged.Hash != rec.Hash {
						remoteNeedsRewrite = true
						rec = merged
					}
				}
				rec.Raw = stampUpdatedAtJSON(rec.Raw, rec.UpdatedAt)
				if cur, ok := remoteMap[rec.ID]; !ok || rec.UpdatedAt > cur.UpdatedAt {
					remoteMap[rec.ID] = rec
				}
			}
			remoteTombs = pruneTombstones(snap.Tombstones, nowUnix)
			if len(snap.Tombstones) > len(remoteTombs) {
				remoteNeedsRewrite = true
			}
		}

		// 6. 合并：按 id + updatedAt（较新胜出）+ 删除墓碑（deletedAt >= updatedAt 视为已删）
		allIDs := make(map[string]struct{}, len(localMap)+len(remoteMap)+len(localTombs)+len(remoteTombs))
		for id := range localMap {
			allIDs[id] = struct{}{}
		}
		for id := range remoteMap {
			allIDs[id] = struct{}{}
		}
		for id := range localTombs {
			allIDs[id] = struct{}{}
		}
		for id := range remoteTombs {
			allIDs[id] = struct{}{}
		}

		sortedIDs := make([]string, 0, len(allIDs))
		for id := range allIDs {
			sortedIDs = append(sortedIDs, id)
		}
		sort.Strings(sortedIDs)

		mergedMap := make(map[string]syncRecord, len(sortedIDs))
		mergedTombs := make(map[string]int64)
		var toLocalUpsert []syncRecord
		var toLocalDelete []string
		pulled := 0
		pushed := 0
		needPush := !found

		for _, id := range sortedIDs {
			loc, hasLoc := localMap[id]
			rem, hasRem := remoteMap[id]
			locTomb := localTombs[id]
			remTomb := remoteTombs[id]
			tomb := locTomb
			if remTomb > tomb {
				tomb = remTomb
			}

			var winner syncRecord
			hasWinner := false
			switch {
			case hasLoc && hasRem:
				hasWinner = true
				switch {
				case rem.UpdatedAt > loc.UpdatedAt:
					winner = rem
				case loc.UpdatedAt > rem.UpdatedAt:
					winner = loc
				case loc.Hash == rem.Hash:
					winner = loc
				case rem.Hash > loc.Hash:
					// 同秒冲突使用确定性摘要序，确保多端收敛一致
					winner = rem
				default:
					winner = loc
				}
			case hasLoc:
				hasWinner = true
				winner = loc
			case hasRem:
				hasWinner = true
				winner = rem
			}

			if hasWinner && tomb > 0 && tomb >= winner.UpdatedAt {
				// 墓碑胜出：视为已删除，禁止复活
				mergedTombs[id] = tomb
				if hasLoc {
					toLocalDelete = append(toLocalDelete, id)
					pulled++
				}
				if hasRem || remTomb != tomb {
					needPush = true
					pushed++
				}
				continue
			}

			if hasWinner {
				mergedMap[id] = winner
				if !hasLoc || loc.Hash != winner.Hash || loc.UpdatedAt != winner.UpdatedAt {
					toLocalUpsert = append(toLocalUpsert, winner)
					if !hasLoc || loc.Hash != winner.Hash {
						pulled++
					}
				}
				if !found || !hasRem || rem.Hash != winner.Hash || rem.UpdatedAt != winner.UpdatedAt {
					needPush = true
					pushed++
				}
				continue
			}

			// 仅存在墓碑
			if tomb > 0 {
				mergedTombs[id] = tomb
				if !found || remTomb != tomb {
					needPush = true
					pushed++
				}
			}
		}

		// 写回补齐的划线字段或清理过期墓碑。
		if remoteNeedsRewrite {
			needPush = true
			if pushed == 0 {
				pushed = 1
			}
		}

		// 7. 应用本地变更（校验账号未切换后写入）
		if len(toLocalUpsert) > 0 || len(toLocalDelete) > 0 {
			var applyErr error
			if opts.WithWriteLock != nil {
				applyErr = opts.WithWriteLock(func() error {
					return adapter.ApplyLocal(e, sqlDB, toLocalUpsert, toLocalDelete)
				})
				if errors.Is(applyErr, ErrAccountChanged) {
					return res, applyErr
				}
			} else {
				applyErr = adapter.ApplyLocal(e, sqlDB, toLocalUpsert, toLocalDelete)
			}
			if applyErr != nil {
				res.Errors = append(res.Errors, domain+": 写入本地数据失败: "+redactSecret(applyErr.Error(), secret))
				return res, nil
			}
		}

		// 8. 如有远端变更则推送快照（冲突时最多重试一次）
		finalETag := remoteETag
		finalRemoteHash := remoteBytesHash
		if needPush {
			snapItems := make([]json.RawMessage, 0, len(mergedMap))
			mergedIDs := make([]string, 0, len(mergedMap))
			for id := range mergedMap {
				mergedIDs = append(mergedIDs, id)
			}
			sort.Strings(mergedIDs)
			for _, id := range mergedIDs {
				snapItems = append(snapItems, mergedMap[id].Raw)
			}
			snap := DomainSnapshot{
				Version:    SnapshotVersion,
				Domain:     domain,
				UpdatedAt:  nowUnix,
				Items:      snapItems,
				Tombstones: mergedTombs,
			}
			snapBytes, err := json.Marshal(snap)
			if err != nil {
				res.Errors = append(res.Errors, domain+": 序列化快照失败: "+err.Error())
				return res, nil
			}
			expectedETag := ""
			if found {
				expectedETag = remoteETag
			}
			newETag, err := tr.Put(ctx, relPath, snapBytes, expectedETag)
			if err != nil {
				if errors.Is(err, ErrConflict) && attempt == 0 {
					continue
				}
				res.Errors = append(res.Errors, domain+": 上传远端快照失败: "+redactSecret(err.Error(), secret))
				return res, nil
			}
			finalETag = newETag
			finalRemoteHash = SHA256Hex(snapBytes)
		}

		// 9. 更新本地域同步基线状态
		nextItems := make(map[string]itemSyncMeta, len(mergedMap))
		for id, rec := range mergedMap {
			nextItems[id] = itemSyncMeta{
				Hash:      rec.Hash,
				UpdatedAt: rec.UpdatedAt,
			}
		}
		ds.HasSynced = true
		ds.LastSyncedAt = nowUnix
		ds.LastRemoteETag = finalETag
		ds.LastRemoteHash = finalRemoteHash
		ds.LastLocalHash = computeDomainStateHash(mergedMap, mergedTombs)
		ds.Items = nextItems
		ds.Tombstones = mergedTombs

		res.Pulled = pulled
		res.Pushed = pushed
		if pulled == 0 && pushed == 0 {
			res.Skipped = 1
		}
		return res, nil
	}

	res.Errors = append(res.Errors, domain+": 同步冲突重试次数超限")
	return res, nil
}

func pruneTombstones(in map[string]int64, nowUnix int64) map[string]int64 {
	out := make(map[string]int64, len(in))
	cutoff := nowUnix - TombstoneTTLSeconds
	for id, delAt := range in {
		if id == "" || delAt <= 0 {
			continue
		}
		if delAt >= cutoff {
			out[id] = delAt
		}
	}
	return out
}

func computeDomainStateHash(items map[string]syncRecord, tombstones map[string]int64) string {
	type hashEntry struct {
		ID        string `json:"id"`
		Hash      string `json:"h"`
		UpdatedAt int64  `json:"u"`
	}
	list := make([]hashEntry, 0, len(items))
	for id, rec := range items {
		list = append(list, hashEntry{ID: id, Hash: rec.Hash, UpdatedAt: rec.UpdatedAt})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	payload := struct {
		Items      []hashEntry      `json:"items"`
		Tombstones map[string]int64 `json:"tombstones"`
	}{
		Items:      list,
		Tombstones: tombstones,
	}
	raw, _ := json.Marshal(payload)
	return SHA256Hex(raw)
}

func stampUpdatedAtJSON(raw json.RawMessage, updatedAt int64) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	m["updatedAt"] = updatedAt
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ───────────────────────── FTS5 同步索引辅助（对齐 internal/db） ─────────────────────────

func indexDocFastTx(tx *sql.Tx, docType, docID, productEnid, title, body string) error {
	if err := unindexDocFastTx(tx, docType, docID); err != nil {
		return err
	}
	if strings.TrimSpace(title) == "" && strings.TrimSpace(body) == "" {
		return nil
	}
	res, err := tx.Exec(`INSERT INTO search_index(doc_type,doc_id,product_enid,title,body) VALUES(?,?,?,?,?)`,
		docType, docID, productEnid, title, body)
	if err != nil {
		return err
	}
	rowID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO search_doc_rowids(doc_type,doc_id,row_id) VALUES(?,?,?)
ON CONFLICT(doc_type,doc_id) DO UPDATE SET row_id=excluded.row_id`, docType, docID, rowID)
	return err
}

func unindexDocFastTx(tx *sql.Tx, docType, docID string) error {
	var rowID int64
	err := tx.QueryRow(`SELECT row_id FROM search_doc_rowids WHERE doc_type=? AND doc_id=?`, docType, docID).Scan(&rowID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM search_index WHERE rowid=?`, rowID); err != nil {
		return err
	}
	_, err = tx.Exec(`DELETE FROM search_doc_rowids WHERE doc_type=? AND doc_id=?`, docType, docID)
	return err
}

// ───────────────────────── 域 1：highlights（划线与笔记） ─────────────────────────

type highlightsAdapter struct{}

func highlightHash(h db.Highlight) string {
	cp := h
	cp.UpdatedAt = 0
	raw, _ := json.Marshal(cp)
	return SHA256Hex(raw)
}

// 同步快照总是携带两个字段，避免把主动清空和旧版本不支持混淆。
func marshalHighlight(h db.Highlight) (json.RawMessage, error) {
	return json.Marshal(struct {
		db.Highlight
		Tags   []string            `json:"tags"`
		Anchor *db.HighlightAnchor `json:"anchor"`
	}{h, h.Tags, h.Anchor})
}

func mergeHighlightMetadata(local, remote syncRecord, raw json.RawMessage) syncRecord {
	var keys struct{ Tags, Anchor json.RawMessage }
	if json.Unmarshal(raw, &keys) != nil || (keys.Tags != nil && keys.Anchor != nil) {
		return remote
	}
	var old, next db.Highlight
	if json.Unmarshal(local.Raw, &old) != nil || json.Unmarshal(remote.Raw, &next) != nil {
		return remote
	}
	if keys.Tags == nil {
		next.Tags = old.Tags
	}
	if keys.Anchor == nil && old.Anchor != nil {
		if old.Anchor.Exact == "" || old.Anchor.Exact == next.Text ||
			(old.BlockIndex == next.BlockIndex && old.StartOffset == next.StartOffset && old.EndOffset == next.EndOffset) {
			next.Anchor = old.Anchor
			next.BlockIndex, next.StartOffset, next.EndOffset = old.Anchor.BlockIndex, old.Anchor.StartOffset, old.Anchor.EndOffset
		}
	}
	remote.Raw, _ = marshalHighlight(next)
	remote.Hash = highlightHash(next)
	return remote
}

func (highlightsAdapter) LoadLocal(e *Engine) ([]syncRecord, error) {
	list, err := e.db.ExportHighlights("")
	if err != nil {
		return nil, err
	}
	out := make([]syncRecord, 0, len(list))
	for _, h := range list {
		raw, err := marshalHighlight(h)
		if err != nil {
			return nil, err
		}
		ts := h.UpdatedAt
		if h.CreatedAt > ts {
			ts = h.CreatedAt
		}
		out = append(out, syncRecord{
			ID:        h.ID,
			UpdatedAt: ts,
			Hash:      highlightHash(h),
			Raw:       raw,
		})
	}
	return out, nil
}

func (highlightsAdapter) ParseRemote(raw json.RawMessage) (syncRecord, error) {
	var h db.Highlight
	if err := json.Unmarshal(raw, &h); err != nil {
		return syncRecord{}, err
	}
	ts := h.UpdatedAt
	if h.CreatedAt > ts {
		ts = h.CreatedAt
	}
	canon, _ := marshalHighlight(h)
	return syncRecord{
		ID:        h.ID,
		UpdatedAt: ts,
		Hash:      highlightHash(h),
		Raw:       canon,
	}, nil
}

func (highlightsAdapter) ApplyLocal(_ *Engine, sqlDB *sql.DB, upserts []syncRecord, deleteIDs []string) error {
	tx, err := sqlDB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, rec := range upserts {
		var h db.Highlight
		if err := json.Unmarshal(rec.Raw, &h); err != nil {
			return err
		}
		if h.LessonKind == "" {
			h.LessonKind = "course"
		}
		if h.Color == "" {
			h.Color = "amber"
		}
		if rec.UpdatedAt > 0 {
			h.UpdatedAt = rec.UpdatedAt
		}
		if h.CreatedAt <= 0 {
			h.CreatedAt = h.UpdatedAt
		}
		if err := db.NormalizeHighlightMetadata(&h); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO highlights(owner,
id,product_enid,product_title,lesson_kind,lesson_enid,lesson_title,author,block_index,start_offset,end_offset,text,note,audio_time,color,is_quote,created_at,updated_at,metadata
)
VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(owner,id) DO UPDATE SET
 product_enid=excluded.product_enid,
 product_title=excluded.product_title,
 lesson_kind=excluded.lesson_kind,
 lesson_enid=excluded.lesson_enid,
 lesson_title=excluded.lesson_title,
 author=excluded.author,
 block_index=excluded.block_index,
 start_offset=excluded.start_offset,
 end_offset=excluded.end_offset,
 text=excluded.text,
 note=excluded.note,
 audio_time=excluded.audio_time,
 color=excluded.color,
 is_quote=excluded.is_quote,metadata=excluded.metadata,
 created_at=excluded.created_at,
 updated_at=excluded.updated_at`,
			h.ID, h.ProductEnid, h.ProductTitle, h.LessonKind, h.LessonEnid, h.LessonTitle, h.Author,
			h.BlockIndex, h.StartOffset, h.EndOffset, h.Text, h.Note, h.AudioTime, h.Color,
			boolToInt(h.IsQuote), h.CreatedAt, h.UpdatedAt, h.Metadata(),
		)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM search_index WHERE doc_type='highlight' AND doc_id=?`, h.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO search_index(doc_type,doc_id,product_enid,title,body) VALUES('highlight',?,?,?,?)`,
			h.ID, h.ProductEnid, h.LessonTitle, h.Text+"\n"+h.Note+"\n"+strings.Join(h.Tags, " ")); err != nil {
			return err
		}
	}

	for _, id := range deleteIDs {
		if _, err := tx.Exec(`DELETE FROM highlights WHERE owner=(SELECT scope FROM learning_account) AND id=?`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM search_index WHERE doc_type='highlight' AND doc_id=? AND NOT EXISTS(SELECT 1 FROM highlights WHERE id=?)`, id, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ───────────────────────── 域 2：actions（行动清单） ─────────────────────────

type syncActionItem struct {
	db.ActionItem
	UpdatedAt int64 `json:"updatedAt"`
}

type actionsAdapter struct{}

func actionHash(a db.ActionItem) string {
	raw, _ := json.Marshal(a)
	return SHA256Hex(raw)
}

func (actionsAdapter) LoadLocal(e *Engine) ([]syncRecord, error) {
	list, err := e.db.ListActionItems("all", "")
	if err != nil {
		return nil, err
	}
	out := make([]syncRecord, 0, len(list))
	for _, a := range list {
		ts := a.CreatedAt
		if a.CompletedAt > ts {
			ts = a.CompletedAt
		}
		item := syncActionItem{ActionItem: a, UpdatedAt: ts}
		raw, err := json.Marshal(item)
		if err != nil {
			return nil, err
		}
		out = append(out, syncRecord{
			ID:        a.ID,
			UpdatedAt: ts,
			Hash:      actionHash(a),
			Raw:       raw,
		})
	}
	return out, nil
}

func (actionsAdapter) ParseRemote(raw json.RawMessage) (syncRecord, error) {
	var item syncActionItem
	if err := json.Unmarshal(raw, &item); err != nil {
		return syncRecord{}, err
	}
	ts := item.UpdatedAt
	if item.CreatedAt > ts {
		ts = item.CreatedAt
	}
	if item.CompletedAt > ts {
		ts = item.CompletedAt
	}
	item.UpdatedAt = ts
	canon, _ := json.Marshal(item)
	return syncRecord{
		ID:        item.ID,
		UpdatedAt: ts,
		Hash:      actionHash(item.ActionItem),
		Raw:       canon,
	}, nil
}

func (actionsAdapter) ApplyLocal(_ *Engine, sqlDB *sql.DB, upserts []syncRecord, deleteIDs []string) error {
	tx, err := sqlDB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, rec := range upserts {
		var item syncActionItem
		if err := json.Unmarshal(rec.Raw, &item); err != nil {
			return err
		}
		a := item.ActionItem
		if a.LessonKind == "" {
			a.LessonKind = "course"
		}
		if a.Status != "done" {
			a.Status = "open"
		}
		if a.CreatedAt <= 0 {
			a.CreatedAt = rec.UpdatedAt
		}
		_, err := tx.Exec(`INSERT INTO action_items(owner,
id,highlight_id,product_enid,product_title,lesson_kind,lesson_enid,lesson_title,text,status,due_date,created_at,completed_at
)
VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(owner,id) DO UPDATE SET
 highlight_id=excluded.highlight_id,
 product_enid=excluded.product_enid,
 product_title=excluded.product_title,
 lesson_kind=excluded.lesson_kind,
 lesson_enid=excluded.lesson_enid,
 lesson_title=excluded.lesson_title,
 text=excluded.text,
 status=excluded.status,
 due_date=excluded.due_date,
 created_at=excluded.created_at,
 completed_at=excluded.completed_at`,
			a.ID, a.HighlightID, a.ProductEnid, a.ProductTitle, a.LessonKind, a.LessonEnid, a.LessonTitle,
			a.Text, a.Status, a.DueDate, a.CreatedAt, a.CompletedAt,
		)
		if err != nil {
			return err
		}
	}

	for _, id := range deleteIDs {
		if _, err := tx.Exec(`DELETE FROM action_items WHERE owner=(SELECT scope FROM learning_account) AND id=?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ───────────────────────── 域 3：reviews（FSRS 复习卡） ─────────────────────────

type syncReviewCard struct {
	db.ReviewCard
	UpdatedAt int64 `json:"updatedAt"`
}

type reviewsAdapter struct{}

func reviewCardHash(c db.ReviewCard) string {
	cp := c
	cp.IntervalPreviews = nil
	raw, _ := json.Marshal(cp)
	return SHA256Hex(raw)
}

func (reviewsAdapter) LoadLocal(e *Engine) ([]syncRecord, error) {
	list, err := e.db.ListAllReviewCards("", -1)
	if err != nil {
		return nil, err
	}
	out := make([]syncRecord, 0, len(list))
	for _, c := range list {
		c.IntervalPreviews = nil
		ts := c.CreatedAt
		if c.LastReviewAt > ts {
			ts = c.LastReviewAt
		}
		item := syncReviewCard{ReviewCard: c, UpdatedAt: ts}
		raw, err := json.Marshal(item)
		if err != nil {
			return nil, err
		}
		out = append(out, syncRecord{
			ID:        c.ID,
			UpdatedAt: ts,
			Hash:      reviewCardHash(c),
			Raw:       raw,
		})
	}
	return out, nil
}

func (reviewsAdapter) ParseRemote(raw json.RawMessage) (syncRecord, error) {
	var item syncReviewCard
	if err := json.Unmarshal(raw, &item); err != nil {
		return syncRecord{}, err
	}
	item.IntervalPreviews = nil
	ts := item.UpdatedAt
	if item.CreatedAt > ts {
		ts = item.CreatedAt
	}
	if item.LastReviewAt > ts {
		ts = item.LastReviewAt
	}
	item.UpdatedAt = ts
	canon, _ := json.Marshal(item)
	return syncRecord{
		ID:        item.ID,
		UpdatedAt: ts,
		Hash:      reviewCardHash(item.ReviewCard),
		Raw:       canon,
	}, nil
}

func (reviewsAdapter) ApplyLocal(_ *Engine, sqlDB *sql.DB, upserts []syncRecord, deleteIDs []string) error {
	tx, err := sqlDB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, rec := range upserts {
		var item syncReviewCard
		if err := json.Unmarshal(rec.Raw, &item); err != nil {
			return err
		}
		c := item.ReviewCard
		if c.SourceType == "" {
			c.SourceType = "manual"
		}
		if c.LessonKind == "" {
			c.LessonKind = "course"
		}
		if c.Difficulty <= 0 {
			c.Difficulty = 5
		}
		if c.CreatedAt <= 0 {
			c.CreatedAt = rec.UpdatedAt
		}
		if c.DueAt <= 0 {
			c.DueAt = c.CreatedAt
		}
		var srcID any
		if trimmed := strings.TrimSpace(c.SourceID); trimmed != "" {
			srcID = trimmed
			// 避免另一张不同 ID 的本地自动生成卡占用了同一 source_id 触发 UNIQUE 冲突
			if _, err := tx.Exec(`DELETE FROM review_cards WHERE owner=(SELECT scope FROM learning_account) AND source_id=? AND id<>?`, trimmed, c.ID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`INSERT INTO review_cards(owner,
id,source_type,source_id,product_enid,product_title,lesson_kind,lesson_enid,lesson_title,author,block_index,audio_time,front,back,stability,difficulty,reps,lapses,state,due_at,last_review_at,created_at
)
VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(owner,id) DO UPDATE SET
 source_type=excluded.source_type,
 source_id=excluded.source_id,
 product_enid=excluded.product_enid,
 product_title=excluded.product_title,
 lesson_kind=excluded.lesson_kind,
 lesson_enid=excluded.lesson_enid,
 lesson_title=excluded.lesson_title,
 author=excluded.author,
 block_index=excluded.block_index,
 audio_time=excluded.audio_time,
 front=excluded.front,
 back=excluded.back,
 stability=excluded.stability,
 difficulty=excluded.difficulty,
 reps=excluded.reps,
 lapses=excluded.lapses,
 state=excluded.state,
 due_at=excluded.due_at,
 last_review_at=excluded.last_review_at,
 created_at=excluded.created_at`,
			c.ID, c.SourceType, srcID, c.ProductEnid, c.ProductTitle, c.LessonKind, c.LessonEnid, c.LessonTitle, c.Author,
			c.BlockIndex, c.AudioTime, c.Front, c.Back, c.Stability, c.Difficulty, c.Reps, c.Lapses, c.State,
			c.DueAt, c.LastReviewAt, c.CreatedAt,
		)
		if err != nil {
			return err
		}
	}

	for _, id := range deleteIDs {
		if _, err := tx.Exec(`DELETE FROM review_cards WHERE owner=(SELECT scope FROM learning_account) AND id=?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ───────────────────────── 域 4：topics（专题研究本与资料篮） ─────────────────────────

type syncTopic struct {
	ID          string                `json:"id"`
	Title       string                `json:"title"`
	Description string                `json:"description"`
	LivingDoc   string                `json:"livingDoc"`
	CreatedAt   int64                 `json:"createdAt"`
	UpdatedAt   int64                 `json:"updatedAt"`
	Sources     []db.StudyTopicSource `json:"sources"`
}

type topicsAdapter struct{}

func normalizeTopicSources(src []db.StudyTopicSource) []db.StudyTopicSource {
	if src == nil {
		return []db.StudyTopicSource{}
	}
	cp := append([]db.StudyTopicSource(nil), src...)
	sort.Slice(cp, func(i, j int) bool {
		if cp[i].AddedAt != cp[j].AddedAt {
			return cp[i].AddedAt < cp[j].AddedAt
		}
		return cp[i].ID < cp[j].ID
	})
	return cp
}

func topicHash(t syncTopic) string {
	cp := t
	cp.UpdatedAt = 0
	cp.Sources = normalizeTopicSources(t.Sources)
	raw, _ := json.Marshal(cp)
	return SHA256Hex(raw)
}

func (topicsAdapter) LoadLocal(e *Engine) ([]syncRecord, error) {
	topics, err := e.db.ListStudyTopics()
	if err != nil {
		return nil, err
	}
	out := make([]syncRecord, 0, len(topics))
	for _, t := range topics {
		srcs, err := e.db.ListStudyTopicSources(t.ID)
		if err != nil {
			return nil, err
		}
		srcs = normalizeTopicSources(srcs)
		ts := t.UpdatedAt
		if t.CreatedAt > ts {
			ts = t.CreatedAt
		}
		for _, s := range srcs {
			if s.AddedAt > ts {
				ts = s.AddedAt
			}
		}
		st := syncTopic{
			ID:          t.ID,
			Title:       t.Title,
			Description: t.Description,
			LivingDoc:   t.LivingDoc,
			CreatedAt:   t.CreatedAt,
			UpdatedAt:   ts,
			Sources:     srcs,
		}
		raw, err := json.Marshal(st)
		if err != nil {
			return nil, err
		}
		out = append(out, syncRecord{
			ID:        st.ID,
			UpdatedAt: ts,
			Hash:      topicHash(st),
			Raw:       raw,
		})
	}
	return out, nil
}

func (topicsAdapter) ParseRemote(raw json.RawMessage) (syncRecord, error) {
	var st syncTopic
	if err := json.Unmarshal(raw, &st); err != nil {
		return syncRecord{}, err
	}
	st.Sources = normalizeTopicSources(st.Sources)
	ts := st.UpdatedAt
	if st.CreatedAt > ts {
		ts = st.CreatedAt
	}
	st.UpdatedAt = ts
	canon, _ := json.Marshal(st)
	return syncRecord{
		ID:        st.ID,
		UpdatedAt: ts,
		Hash:      topicHash(st),
		Raw:       canon,
	}, nil
}

func (topicsAdapter) ApplyLocal(_ *Engine, sqlDB *sql.DB, upserts []syncRecord, deleteIDs []string) error {
	tx, err := sqlDB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, rec := range upserts {
		var st syncTopic
		if err := json.Unmarshal(rec.Raw, &st); err != nil {
			return err
		}
		if rec.UpdatedAt > 0 {
			st.UpdatedAt = rec.UpdatedAt
		}
		if st.CreatedAt <= 0 {
			st.CreatedAt = st.UpdatedAt
		}
		if _, err := tx.Exec(`INSERT INTO study_topics(owner,id,title,description,living_doc,created_at,updated_at) VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?)
ON CONFLICT(owner,id) DO UPDATE SET
 title=excluded.title,
 description=excluded.description,
 living_doc=excluded.living_doc,
 created_at=excluded.created_at,
 updated_at=excluded.updated_at`,
			st.ID, st.Title, st.Description, st.LivingDoc, st.CreatedAt, st.UpdatedAt,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM study_topic_sources WHERE owner=(SELECT scope FROM learning_account) AND topic_id=?`, st.ID); err != nil {
			return err
		}
		for _, src := range st.Sources {
			if src.ID == "" {
				continue
			}
			if _, err := tx.Exec(`INSERT INTO study_topic_sources(owner,id,topic_id,source_kind,product_enid,lesson_kind,lesson_enid,title,author,snippet,added_at)
VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(owner,id) DO UPDATE SET
 topic_id=excluded.topic_id,
 source_kind=excluded.source_kind,
 product_enid=excluded.product_enid,
 lesson_kind=excluded.lesson_kind,
 lesson_enid=excluded.lesson_enid,
 title=excluded.title,
 author=excluded.author,
 snippet=excluded.snippet,
 added_at=excluded.added_at`,
				src.ID, st.ID, src.SourceKind, src.ProductEnid, src.LessonKind, src.LessonEnid, src.Title, src.Author, src.Snippet, src.AddedAt,
			); err != nil {
				return err
			}
		}
	}

	for _, id := range deleteIDs {
		if _, err := tx.Exec(`DELETE FROM study_topic_sources WHERE owner=(SELECT scope FROM learning_account) AND topic_id=?`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM study_topics WHERE owner=(SELECT scope FROM learning_account) AND id=?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ───────────────────────── 域 5：models（思维模型库） ─────────────────────────

type modelsAdapter struct{}

func mentalModelHash(m db.MentalModel) string {
	cp := m
	cp.UpdatedAt = 0
	raw, _ := json.Marshal(cp)
	return SHA256Hex(raw)
}

func (modelsAdapter) LoadLocal(e *Engine) ([]syncRecord, error) {
	list, err := e.db.ListMentalModels("", "")
	if err != nil {
		return nil, err
	}
	out := make([]syncRecord, 0, len(list))
	for _, m := range list {
		raw, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		ts := m.UpdatedAt
		if m.CreatedAt > ts {
			ts = m.CreatedAt
		}
		out = append(out, syncRecord{
			ID:        m.ID,
			UpdatedAt: ts,
			Hash:      mentalModelHash(m),
			Raw:       raw,
		})
	}
	return out, nil
}

func (modelsAdapter) ParseRemote(raw json.RawMessage) (syncRecord, error) {
	var m db.MentalModel
	if err := json.Unmarshal(raw, &m); err != nil {
		return syncRecord{}, err
	}
	ts := m.UpdatedAt
	if m.CreatedAt > ts {
		ts = m.CreatedAt
	}
	canon, _ := json.Marshal(m)
	return syncRecord{
		ID:        m.ID,
		UpdatedAt: ts,
		Hash:      mentalModelHash(m),
		Raw:       canon,
	}, nil
}

func (modelsAdapter) ApplyLocal(_ *Engine, sqlDB *sql.DB, upserts []syncRecord, deleteIDs []string) error {
	tx, err := sqlDB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, rec := range upserts {
		var m db.MentalModel
		if err := json.Unmarshal(rec.Raw, &m); err != nil {
			return err
		}
		if rec.UpdatedAt > 0 {
			m.UpdatedAt = rec.UpdatedAt
		}
		if m.CreatedAt <= 0 {
			m.CreatedAt = m.UpdatedAt
		}
		if _, err := tx.Exec(`INSERT INTO mental_models(
owner,id,name,category,summary,boundaries,pitfalls,my_cases,source_product_enid,source_product_title,source_lesson_kind,source_lesson_enid,source_lesson_title,author,use_count,created_at,updated_at
) VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(owner,id) DO UPDATE SET
 name=excluded.name,
 category=excluded.category,
 summary=excluded.summary,
 boundaries=excluded.boundaries,
 pitfalls=excluded.pitfalls,
 my_cases=excluded.my_cases,
 source_product_enid=excluded.source_product_enid,
 source_product_title=excluded.source_product_title,
 source_lesson_kind=excluded.source_lesson_kind,
 source_lesson_enid=excluded.source_lesson_enid,
 source_lesson_title=excluded.source_lesson_title,
 author=excluded.author,
 use_count=excluded.use_count,
 created_at=excluded.created_at,
 updated_at=excluded.updated_at`,
			m.ID, m.Name, m.Category, m.Summary, m.Boundaries, m.Pitfalls, m.MyCases,
			m.SourceProductEnid, m.SourceProductTitle, m.SourceLessonKind, m.SourceLessonEnid, m.SourceLessonTitle,
			m.Author, m.UseCount, m.CreatedAt, m.UpdatedAt,
		); err != nil {
			return err
		}
		if err := indexDocFastTx(tx, "mental_model", m.ID, m.SourceProductEnid, m.Name, db.MentalModelSearchText(m)); err != nil {
			return err
		}
	}

	for _, id := range deleteIDs {
		if _, err := tx.Exec(`DELETE FROM mental_models WHERE owner=(SELECT scope FROM learning_account) AND id=?`, id); err != nil {
			return err
		}
		if err := unindexDocFastTx(tx, "mental_model", id); err != nil {
			return err
		}
		_, _ = tx.Exec(`DELETE FROM doc_embeddings WHERE owner=(SELECT scope FROM learning_account) AND doc_key=?`, "mental_model:"+id)
	}
	return tx.Commit()
}

// ───────────────────────── 域 6：ai_threads（AI 对话线程） ─────────────────────────

type aiThreadsAdapter struct{}

func normalizeAIThreadForSync(t *db.AIThread) {
	if t.Messages == nil {
		t.Messages = []db.AIThreadMessage{}
	}
	if len(t.Citations) == 0 || !json.Valid(t.Citations) {
		t.Citations = json.RawMessage("[]")
	}
	if t.ProductEnids == nil {
		t.ProductEnids = []string{}
	}
}

func aiThreadHash(t db.AIThread) string {
	cp := t
	cp.UpdatedAt = 0
	normalizeAIThreadForSync(&cp)
	raw, _ := json.Marshal(cp)
	return SHA256Hex(raw)
}

func aiThreadSearchBody(t db.AIThread) string {
	var b strings.Builder
	for _, m := range t.Messages {
		if m.Role == "system" {
			continue
		}
		label := "问："
		if m.Role == "assistant" {
			label = "答："
		}
		b.WriteString(label)
		b.WriteString(strings.TrimSpace(m.Content))
		b.WriteString("\n")
		if b.Len() > 60000 {
			break
		}
	}
	return b.String()
}

func (aiThreadsAdapter) LoadLocal(e *Engine) ([]syncRecord, error) {
	list, err := e.db.ListAIThreads("", "", 500)
	if err != nil {
		return nil, err
	}
	out := make([]syncRecord, 0, len(list))
	for _, t := range list {
		normalizeAIThreadForSync(&t)
		raw, err := json.Marshal(t)
		if err != nil {
			return nil, err
		}
		ts := t.UpdatedAt
		if t.CreatedAt > ts {
			ts = t.CreatedAt
		}
		out = append(out, syncRecord{
			ID:        t.ID,
			UpdatedAt: ts,
			Hash:      aiThreadHash(t),
			Raw:       raw,
		})
	}
	return out, nil
}

func (aiThreadsAdapter) ParseRemote(raw json.RawMessage) (syncRecord, error) {
	var t db.AIThread
	if err := json.Unmarshal(raw, &t); err != nil {
		return syncRecord{}, err
	}
	normalizeAIThreadForSync(&t)
	ts := t.UpdatedAt
	if t.CreatedAt > ts {
		ts = t.CreatedAt
	}
	canon, _ := json.Marshal(t)
	return syncRecord{
		ID:        t.ID,
		UpdatedAt: ts,
		Hash:      aiThreadHash(t),
		Raw:       canon,
	}, nil
}

func (aiThreadsAdapter) ApplyLocal(_ *Engine, sqlDB *sql.DB, upserts []syncRecord, deleteIDs []string) error {
	tx, err := sqlDB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, rec := range upserts {
		var t db.AIThread
		if err := json.Unmarshal(rec.Raw, &t); err != nil {
			return err
		}
		normalizeAIThreadForSync(&t)
		if t.Kind == "" {
			t.Kind = "brain"
		}
		if rec.UpdatedAt > 0 {
			t.UpdatedAt = rec.UpdatedAt
		}
		if t.CreatedAt <= 0 {
			t.CreatedAt = t.UpdatedAt
		}
		msgs, _ := json.Marshal(t.Messages)
		pes, _ := json.Marshal(t.ProductEnids)
		if _, err := tx.Exec(`INSERT INTO ai_threads(owner,id,kind,target_key,title,messages_json,citations_json,product_enids_json,created_at,updated_at)
VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?,?)
ON CONFLICT(owner,id) DO UPDATE SET
 kind=excluded.kind,
 target_key=excluded.target_key,
 title=excluded.title,
 messages_json=excluded.messages_json,
 citations_json=excluded.citations_json,
 product_enids_json=excluded.product_enids_json,
 created_at=excluded.created_at,
 updated_at=excluded.updated_at`,
			t.ID, t.Kind, t.TargetKey, t.Title, string(msgs), string(t.Citations), string(pes), t.CreatedAt, t.UpdatedAt,
		); err != nil {
			return err
		}
		body := aiThreadSearchBody(t)
		prod := ""
		if len(t.ProductEnids) == 1 {
			prod = t.ProductEnids[0]
		}
		if strings.TrimSpace(body) == "" {
			if err := unindexDocFastTx(tx, "ai_thread", t.ID); err != nil {
				return err
			}
		} else if err := indexDocFastTx(tx, "ai_thread", t.ID, prod, t.Title, body); err != nil {
			return err
		}
	}

	for _, id := range deleteIDs {
		if _, err := tx.Exec(`DELETE FROM ai_threads WHERE owner=(SELECT scope FROM learning_account) AND id=?`, id); err != nil {
			return err
		}
		if err := unindexDocFastTx(tx, "ai_thread", id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ───────────────────────── 域 7：memory（MEMORY.md） ─────────────────────────

type syncMemoryItem struct {
	ID        string `json:"id"`
	Content   string `json:"content"`
	UpdatedAt int64  `json:"updatedAt"`
}

type memoryAdapter struct{}

func (memoryAdapter) LoadLocal(e *Engine) ([]syncRecord, error) {
	if e.dataDir == "" {
		return nil, nil
	}
	p := ai.MemoryPathForScope(e.dataDir, e.currentScope())
	info, err := os.Stat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	rawBytes, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	item := syncMemoryItem{
		ID:        memoryItemID,
		Content:   string(rawBytes),
		UpdatedAt: info.ModTime().Unix(),
	}
	rawJSON, err := json.Marshal(item)
	if err != nil {
		return nil, err
	}
	return []syncRecord{{
		ID:        item.ID,
		UpdatedAt: item.UpdatedAt,
		Hash:      SHA256Hex(rawBytes),
		Raw:       rawJSON,
	}}, nil
}

func (memoryAdapter) ParseRemote(raw json.RawMessage) (syncRecord, error) {
	var item syncMemoryItem
	if err := json.Unmarshal(raw, &item); err != nil {
		return syncRecord{}, err
	}
	if item.ID == "" {
		item.ID = memoryItemID
	}
	canon, _ := json.Marshal(item)
	return syncRecord{
		ID:        item.ID,
		UpdatedAt: item.UpdatedAt,
		Hash:      SHA256Hex([]byte(item.Content)),
		Raw:       canon,
	}, nil
}

func (memoryAdapter) ApplyLocal(e *Engine, _ *sql.DB, upserts []syncRecord, deleteIDs []string) error {
	if e.dataDir == "" {
		return errors.New("dataDir 不能为空")
	}
	p := ai.MemoryPathForScope(e.dataDir, e.currentScope())
	if len(upserts) > 0 {
		var item syncMemoryItem
		if err := json.Unmarshal(upserts[0].Raw, &item); err != nil {
			return err
		}
		if len(item.Content) > maxMemorySyncBytes {
			return errors.New("远端 MEMORY.md 内容超出 64KB 限制")
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		if err := atomicWriteFile(p, []byte(item.Content), 0o600); err != nil {
			return err
		}
		if upserts[0].UpdatedAt > 0 {
			ts := time.Unix(upserts[0].UpdatedAt, 0)
			_ = os.Chtimes(p, ts, ts)
		}
		return nil
	}
	for _, id := range deleteIDs {
		if id == memoryItemID {
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

package ai

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dedao-learn/internal/sysutil"
)

// AgentKind 表示支持的 7 种本机 CLI AI Agent 类型。
type AgentKind string

const (
	AgentClaude      AgentKind = "claude"
	AgentCodex       AgentKind = "codex"
	AgentAntigravity AgentKind = "antigravity"
	AgentGemini      AgentKind = "gemini"
	AgentQwen        AgentKind = "qwen"
	AgentKimi        AgentKind = "kimi"
	AgentOpenCode    AgentKind = "opencode"
)

// AllAgentKinds 固定顺序的 7 种本机 CLI Agent。
var AllAgentKinds = []AgentKind{
	AgentClaude,
	AgentCodex,
	AgentAntigravity,
	AgentGemini,
	AgentQwen,
	AgentKimi,
	AgentOpenCode,
}

// ParseAgentKind 解析 "codex" 或 "cli-codex"（及别名 "agy"）为标准 AgentKind。
func ParseAgentKind(raw string) (AgentKind, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "cli-")
	if s == "agy" {
		return AgentAntigravity, true
	}
	for _, k := range AllAgentKinds {
		if string(k) == s {
			return k, true
		}
	}
	return "", false
}

// ProviderID 返回统一路由标识（如 "cli-codex"）。
func (k AgentKind) ProviderID() string {
	return "cli-" + string(k)
}

// DisplayName 返回展示名称。
func (k AgentKind) DisplayName() string {
	switch k {
	case AgentClaude:
		return "Claude Code"
	case AgentCodex:
		return "Codex"
	case AgentAntigravity:
		return "Antigravity CLI"
	case AgentGemini:
		return "Gemini CLI"
	case AgentQwen:
		return "Qwen Code"
	case AgentKimi:
		return "Kimi Code"
	case AgentOpenCode:
		return "OpenCode"
	default:
		return string(k)
	}
}

// BinaryName 返回可执行文件名。
func (k AgentKind) BinaryName() string {
	if k == AgentAntigravity {
		return "agy"
	}
	return string(k)
}

// BuiltinModels 返回无需启动子进程即可展示的内置档位。
func (k AgentKind) BuiltinModels() []AgentModel {
	switch k {
	case AgentClaude:
		return []AgentModel{
			{ID: "sonnet", Name: "Claude Sonnet"},
			{ID: "opus", Name: "Claude Opus"},
			{ID: "haiku", Name: "Claude Haiku"},
		}
	default:
		return []AgentModel{}
	}
}

// AgentModel 本机 Agent 支持的模型档位。
type AgentModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AgentInfo 扫描到的本机 CLI Agent 状态。
type AgentInfo struct {
	ID           string       `json:"id"`
	Kind         string       `json:"kind"`
	Name         string       `json:"name"`
	Binary       string       `json:"binary"`
	Version      string       `json:"version"`
	LoginStatus  string       `json:"loginStatus"` // "ready" | "needsLogin" | "unknown"
	Models       []AgentModel `json:"models"`
	DefaultModel string       `json:"defaultModel"`
}

// AgentsStatusResponse GET /api/ai/agents 与 POST /api/ai/agents/scan 返回体。
type AgentsStatusResponse struct {
	Concurrency int         `json:"concurrency"`
	Active      int         `json:"active"`
	Queued      int         `json:"queued"`
	Agents      []AgentInfo `json:"agents"`
}

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// DefaultSearchDirs 构造本机 CLI Agent 扩展搜索目录（兼容 Dock 启动无终端 PATH 场景）。
func DefaultSearchDirs() []string {
	var raw []string
	if envPath := os.Getenv("PATH"); envPath != "" {
		raw = append(raw, filepath.SplitList(envPath)...)
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		rels := []string{
			".local/bin",
			".antigravity/bin",
			".antigravity/antigravity/bin",
			".claude/local",
			".bun/bin",
			".npm-global/bin",
			".cargo/bin",
			".opencode/bin",
			".kimi-code/bin",
			".volta/bin",
			"bin",
		}
		for _, r := range rels {
			raw = append(raw, filepath.Join(home, r))
		}
		for _, nodeBase := range []string{
			filepath.Join(home, ".nvm", "versions", "node"),
			filepath.Join(home, ".volta", "tools", "image", "node"),
		} {
			raw = append(raw, listNodeVersionBinsDesc(nodeBase)...)
		}
	}
	if runtime.GOOS == "windows" {
		if appData := os.Getenv("APPDATA"); appData != "" {
			raw = append(raw, filepath.Join(appData, "npm"))
		}
		if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
			raw = append(raw,
				filepath.Join(localApp, "Microsoft", "WinGet", "Links"),
				filepath.Join(localApp, "Programs", "Antigravity", "bin"),
			)
		}
		if home != "" {
			raw = append(raw, filepath.Join(home, "scoop", "shims"))
		}
	} else {
		raw = append(raw,
			"/opt/homebrew/bin",
			"/usr/local/bin",
			"/usr/bin",
			"/bin",
			"/usr/sbin",
			"/sbin",
			"/Applications/Antigravity.app/Contents/Resources/app/bin",
		)
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, d := range raw {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	return out
}

// listNodeVersionBinsDesc 按语义化版本号降序（如 v24.18.0 > v22.18.0 > v8.17.0）枚举 node/*/bin。
func listNodeVersionBinsDesc(baseDir string) []string {
	entries, err := os.ReadDir(baseDir)
	if err != nil || len(entries) == 0 {
		return nil
	}
	type verDir struct {
		ver  [3]int
		name string
		bin  string
	}
	var items []verDir
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		items = append(items, verDir{
			ver:  parseSemverTuple(e.Name()),
			name: e.Name(),
			bin:  filepath.Join(baseDir, e.Name(), "bin"),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].ver != items[j].ver {
			for k := 0; k < 3; k++ {
				if items[i].ver[k] != items[j].ver[k] {
					return items[i].ver[k] > items[j].ver[k]
				}
			}
		}
		return items[i].name > items[j].name
	})
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.bin)
	}
	return out
}

func parseSemverTuple(s string) [3]int {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "v")
	parts := strings.SplitN(s, ".", 3)
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		seg := parts[i]
		if idx := strings.IndexAny(seg, "-+"); idx >= 0 {
			seg = seg[:idx]
		}
		out[i], _ = strconv.Atoi(seg)
	}
	return out
}

func isolatedAgentWorkDir() (string, error) {
	dir := filepath.Join(os.TempDir(), "dedao-sip-agent")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// ───────────────────────── 并发信号量池 ─────────────────────────

type poolWaiter struct {
	id     uint64
	ch     chan error
	cancel context.CancelFunc
}

// AgentPool 限制本机 CLI Agent 最大并发（1..6，默认 3），支持排队计数与一键重置取消。
type AgentPool struct {
	mu          sync.Mutex
	concurrency int
	active      int
	generation  uint64
	nextID      uint64
	waiters     []poolWaiter
	activeTasks map[uint64]context.CancelFunc
}

// NewAgentPool 创建并发信号量池。
func NewAgentPool(concurrency int) *AgentPool {
	return &AgentPool{
		concurrency: clampConcurrency(concurrency),
		activeTasks: make(map[uint64]context.CancelFunc),
	}
}

func clampConcurrency(n int) int {
	if n < 1 {
		return 1
	}
	if n > 6 {
		return 6
	}
	return n
}

// Concurrency 返回当前并发上限。
func (p *AgentPool) Concurrency() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.concurrency
}

// SetConcurrency 动态调整并发上限（1..6），扩容时立即唤醒排队请求。
func (p *AgentPool) SetConcurrency(n int) {
	var wake []chan error
	p.mu.Lock()
	p.concurrency = clampConcurrency(n)
	for p.active < p.concurrency && len(p.waiters) > 0 {
		w := p.waiters[0]
		p.waiters = p.waiters[1:]
		p.active++
		p.activeTasks[w.id] = w.cancel
		wake = append(wake, w.ch)
	}
	p.mu.Unlock()

	for _, ch := range wake {
		ch <- nil
	}
}

// Status 返回当前并发上限、活跃任务数与排队任务数。
func (p *AgentPool) Status() (concurrency, active, queued int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.concurrency, p.active, len(p.waiters)
}

// Acquire 获取一个执行槽位，返回绑定了池重置信号的子 context 与幂等释放函数。
func (p *AgentPool) Acquire(parent context.Context) (context.Context, func(), error) {
	if err := parent.Err(); err != nil {
		return nil, nil, err
	}
	runCtx, runCancel := context.WithCancel(parent)

	p.mu.Lock()
	p.nextID++
	id := p.nextID
	gen := p.generation
	if p.active < p.concurrency && len(p.waiters) == 0 {
		p.active++
		p.activeTasks[id] = runCancel
		p.mu.Unlock()
		return runCtx, p.makeRelease(id, gen, runCancel), nil
	}
	ch := make(chan error, 1)
	p.waiters = append(p.waiters, poolWaiter{id: id, ch: ch, cancel: runCancel})
	p.mu.Unlock()

	select {
	case err := <-ch:
		if err != nil {
			runCancel()
			return nil, nil, err
		}
		return runCtx, p.makeRelease(id, gen, runCancel), nil
	case <-parent.Done():
		p.removeWaiter(id, gen, runCancel)
		return nil, nil, parent.Err()
	}
}

func (p *AgentPool) removeWaiter(id, gen uint64, runCancel context.CancelFunc) {
	runCancel()
	var handedOff bool
	p.mu.Lock()
	for i, w := range p.waiters {
		if w.id == id {
			p.waiters = append(p.waiters[:i], p.waiters[i+1:]...)
			p.mu.Unlock()
			return
		}
	}
	if _, wasActive := p.activeTasks[id]; wasActive {
		handedOff = true
	}
	p.mu.Unlock()
	if handedOff {
		p.releaseSlot(id, gen)
	}
}

func (p *AgentPool) makeRelease(id, gen uint64, runCancel context.CancelFunc) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			runCancel()
			p.releaseSlot(id, gen)
		})
	}
}

func (p *AgentPool) releaseSlot(id, gen uint64) {
	var nextCh chan error
	p.mu.Lock()
	delete(p.activeTasks, id)
	if p.generation == gen {
		if p.active <= p.concurrency && len(p.waiters) > 0 {
			w := p.waiters[0]
			p.waiters = p.waiters[1:]
			p.activeTasks[w.id] = w.cancel
			nextCh = w.ch
		} else if p.active > 0 {
			p.active--
		}
	}
	p.mu.Unlock()

	if nextCh != nil {
		nextCh <- nil
	}
}

// ResetPool 取消全部运行中与排队中的本机 CLI Agent 任务，立即释放并发槽位。
func (p *AgentPool) ResetPool() {
	var cancels []context.CancelFunc
	var waiterChs []chan error

	p.mu.Lock()
	p.generation++
	for id, cancel := range p.activeTasks {
		cancels = append(cancels, cancel)
		delete(p.activeTasks, id)
	}
	for _, w := range p.waiters {
		cancels = append(cancels, w.cancel)
		waiterChs = append(waiterChs, w.ch)
	}
	p.waiters = nil
	p.active = 0
	p.mu.Unlock()

	resetErr := errors.New("AI 连接池已重置")
	for _, ch := range waiterChs {
		select {
		case ch <- resetErr:
		default:
		}
	}
	for _, cancel := range cancels {
		cancel()
	}
}

// ───────────────────────── AgentManager ─────────────────────────

// AgentManager 管理本机 CLI Agent 的扫描缓存、登录态检测、模型拉取与安全进程执行。
type AgentManager struct {
	pool *AgentPool

	mu             sync.RWMutex
	searchDirsFunc func() []string
	loginCheckFunc func(ctx context.Context, kind AgentKind, binPath string) string
	scanned        bool
	detected       map[AgentKind]AgentInfo
	fetchedModels  map[AgentKind][]AgentModel
	agyHelpCache   map[string]string
	acpFlagCache   map[string][]string
}

// NewAgentManager 创建本机 Agent 管理器。
func NewAgentManager(concurrency int) *AgentManager {
	return &AgentManager{
		pool:           NewAgentPool(concurrency),
		searchDirsFunc: DefaultSearchDirs,
		detected:       make(map[AgentKind]AgentInfo),
		fetchedModels:  make(map[AgentKind][]AgentModel),
		agyHelpCache:   make(map[string]string),
		acpFlagCache:   make(map[string][]string),
	}
}

// Pool 返回底层并发池。
func (m *AgentManager) Pool() *AgentPool { return m.pool }

// SetSearchDirsForTest 仅供单测注入隔离目录以测试假二进制，避免耦合宿主机环境。
func (m *AgentManager) SetSearchDirsForTest(dirs []string, loginFn func(ctx context.Context, kind AgentKind, binPath string) string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := append([]string(nil), dirs...)
	m.searchDirsFunc = func() []string { return cp }
	m.loginCheckFunc = loginFn
	m.scanned = false
	m.detected = make(map[AgentKind]AgentInfo)
}

func (m *AgentManager) searchDirs() []string {
	m.mu.RLock()
	fn := m.searchDirsFunc
	m.mu.RUnlock()
	if fn != nil {
		return fn()
	}
	return DefaultSearchDirs()
}

func (m *AgentManager) childPathEnv() string {
	dirs := append([]string(nil), m.searchDirs()...)
	if runtime.GOOS != "windows" {
		dirs = append(dirs, "/usr/bin", "/bin", "/usr/sbin", "/sbin")
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

// FindBinary 在扩展目录中查找指定 Agent 的可执行文件绝对路径。
func (m *AgentManager) FindBinary(kind AgentKind) string {
	exe := kind.BinaryName()
	var names []string
	if runtime.GOOS == "windows" {
		names = []string{exe + ".exe", exe + ".cmd", exe + ".bat"}
	} else {
		names = []string{exe}
	}
	for _, dir := range m.searchDirs() {
		for _, name := range names {
			full := filepath.Join(dir, name)
			st, err := os.Stat(full)
			if err != nil || st.IsDir() {
				continue
			}
			if runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
				continue
			}
			return full
		}
	}
	return ""
}

// newCommand 直接通过 exec.CommandContext 启动二进制（严禁经过 sh -c / bash -c），
// 工作目录强制固定为空临时目录，并为 agy 注入 AGY_CLI_DISABLE_AUTO_UPDATE=1。
func (m *AgentManager) newCommand(ctx context.Context, binPath string, args ...string) (*exec.Cmd, error) {
	workDir, err := isolatedAgentWorkDir()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, binPath, args...)
	cmd.Dir = workDir
	sysutil.HideCmdWindow(cmd)

	baseEnv := os.Environ()
	env := make([]string, 0, len(baseEnv)+2)
	childPath := m.childPathEnv()
	for _, kv := range baseEnv {
		if k, _, ok := strings.Cut(kv, "="); ok {
			if strings.EqualFold(k, "PATH") {
				continue
			}
			// 在子进程中移除 CLAUDECODE 嵌套标记，避免从 Claude Code 终端启动应用时子进程拒绝回答
			if strings.EqualFold(k, "CLAUDECODE") {
				continue
			}
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+childPath)
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(binPath), filepath.Ext(binPath)))
	if base == "agy" {
		env = append(env, "AGY_CLI_DISABLE_AUTO_UPDATE=1")
	}
	cmd.Env = env
	return cmd, nil
}

func (m *AgentManager) runQuickOutput(parent context.Context, binPath string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd, err := m.newCommand(ctx, binPath, args...)
	if err != nil {
		return "", err
	}
	cmd.Stdin = nil
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	return out.String(), err
}

func cleanVersionLine(raw string) string {
	raw = ansiEscapeRe.ReplaceAllString(raw, "")
	for _, line := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		// 跳过类似 Warning: 的非版本提示行（除非只有一行）
		lower := strings.ToLower(t)
		if strings.HasPrefix(lower, "warning:") && !strings.Contains(lower, "version") {
			continue
		}
		r := []rune(t)
		if len(r) > 60 {
			return string(r[:60])
		}
		return t
	}
	return ""
}

func (m *AgentManager) detectLogin(ctx context.Context, kind AgentKind, binPath string) string {
	m.mu.RLock()
	override := m.loginCheckFunc
	m.mu.RUnlock()
	if override != nil {
		return override(ctx, kind, binPath)
	}

	home, _ := os.UserHomeDir()
	switch kind {
	case AgentClaude:
		out, _ := m.runQuickOutput(ctx, binPath, 8*time.Second, "auth", "status", "--json")
		trimmed := strings.TrimSpace(out)
		if idx := strings.IndexByte(trimmed, '{'); idx >= 0 {
			trimmed = trimmed[idx:]
		}
		var payload struct {
			LoggedIn *bool `json:"loggedIn"`
		}
		if json.Unmarshal([]byte(trimmed), &payload) == nil && payload.LoggedIn != nil {
			if *payload.LoggedIn {
				return "ready"
			}
			return "needsLogin"
		}
		return "unknown"

	case AgentCodex:
		codexDir := os.Getenv("CODEX_HOME")
		if strings.TrimSpace(codexDir) == "" && home != "" {
			codexDir = filepath.Join(home, ".codex")
		}
		if codexDir != "" && fileHasContent(filepath.Join(codexDir, "auth.json"), 2) {
			return "ready"
		}
		return "needsLogin"

	case AgentAntigravity:
		if runtime.GOOS != "darwin" {
			return "unknown"
		}
		// 严守安全红线：绝不传 -w，不读取明文密码、不触发钥匙串弹窗！
		sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(sctx, "/usr/bin/security", "find-generic-password", "-s", "gemini", "-a", "antigravity")
		cmd.Stdin = nil
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		if err := cmd.Run(); err == nil {
			return "ready"
		}
		return "needsLogin"

	case AgentGemini:
		if strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) != "" {
			return "ready"
		}
		if home != "" && fileHasContent(filepath.Join(home, ".gemini", "oauth_creds.json"), 2) {
			return "ready"
		}
		return "unknown"

	case AgentQwen:
		if strings.TrimSpace(os.Getenv("DASHSCOPE_API_KEY")) != "" {
			return "ready"
		}
		if home != "" && fileHasContent(filepath.Join(home, ".qwen", "oauth_creds.json"), 2) {
			return "ready"
		}
		return "unknown"

	case AgentKimi:
		if home != "" {
			if fileExists(filepath.Join(home, ".kimi", "credentials")) || fileHasContent(filepath.Join(home, ".kimi", "config.toml"), 10) {
				return "ready"
			}
		}
		return "unknown"

	case AgentOpenCode:
		if home != "" {
			if fileHasContent(filepath.Join(home, ".local", "share", "opencode", "auth.json"), 10) ||
				fileHasContent(filepath.Join(home, ".opencode", "auth.json"), 10) {
				return "ready"
			}
		}
		return "unknown"
	}
	return "unknown"
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func fileHasContent(p string, minBytes int64) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Size() > minBytes
}

// Scan 并发扫描全部 7 种本机 CLI Agent。
func (m *AgentManager) Scan(ctx context.Context) []AgentInfo {
	type foundItem struct {
		idx  int
		kind AgentKind
		info AgentInfo
		ok   bool
	}
	results := make([]foundItem, len(AllAgentKinds))
	var wg sync.WaitGroup
	for i, k := range AllAgentKinds {
		bin := m.FindBinary(k)
		if bin == "" {
			continue
		}
		wg.Add(1)
		go func(idx int, kind AgentKind, binPath string) {
			defer wg.Done()
			verOut, _ := m.runQuickOutput(ctx, binPath, 6*time.Second, "--version")
			ver := cleanVersionLine(verOut)
			login := m.detectLogin(ctx, kind, binPath)
			results[idx] = foundItem{
				idx:  idx,
				kind: kind,
				ok:   true,
				info: AgentInfo{
					ID:          kind.ProviderID(),
					Kind:        string(kind),
					Name:        kind.DisplayName(),
					Binary:      binPath,
					Version:     ver,
					LoginStatus: login,
					Models:      kind.BuiltinModels(),
				},
			}
		}(i, k, bin)
	}
	wg.Wait()

	m.mu.Lock()
	m.detected = make(map[AgentKind]AgentInfo)
	for _, r := range results {
		if !r.ok {
			continue
		}
		if cachedModels, ok := m.fetchedModels[r.kind]; ok && len(cachedModels) > 0 {
			r.info.Models = cloneAgentModels(cachedModels)
		}
		m.detected[r.kind] = r.info
	}
	m.scanned = true
	m.mu.Unlock()

	return m.ListCached(ctx)
}

// ListCached 返回已缓存的本机 Agent 列表（首次调用自动触发一次扫描）。
func (m *AgentManager) ListCached(ctx context.Context) []AgentInfo {
	m.mu.RLock()
	scanned := m.scanned
	m.mu.RUnlock()
	if !scanned {
		return m.Scan(ctx)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]AgentInfo, 0, len(m.detected))
	for _, k := range AllAgentKinds {
		info, ok := m.detected[k]
		if !ok {
			continue
		}
		if cachedModels, has := m.fetchedModels[k]; has && len(cachedModels) > 0 {
			info.Models = cloneAgentModels(cachedModels)
		} else if info.Models == nil {
			info.Models = []AgentModel{}
		}
		out = append(out, info)
	}
	return out
}

// GetAgentInfo 查询单个已探测到的 Agent 信息。
func (m *AgentManager) GetAgentInfo(ctx context.Context, kind AgentKind) (AgentInfo, bool) {
	for _, ag := range m.ListCached(ctx) {
		if ag.Kind == string(kind) {
			return ag, true
		}
	}
	bin := m.FindBinary(kind)
	if bin == "" {
		return AgentInfo{}, false
	}
	login := m.detectLogin(ctx, kind, bin)
	return AgentInfo{
		ID:          kind.ProviderID(),
		Kind:        string(kind),
		Name:        kind.DisplayName(),
		Binary:      bin,
		LoginStatus: login,
		Models:      kind.BuiltinModels(),
	}, true
}

// IsAgentReady 判断本机 Agent 是否已安装且未明确处于 needsLogin 状态。
func (m *AgentManager) IsAgentReady(ctx context.Context, kind AgentKind) bool {
	info, ok := m.GetAgentInfo(ctx, kind)
	if !ok || info.Binary == "" {
		return false
	}
	return info.LoginStatus != "needsLogin"
}

func cloneAgentModels(src []AgentModel) []AgentModel {
	if len(src) == 0 {
		return []AgentModel{}
	}
	out := make([]AgentModel, len(src))
	copy(out, src)
	return out
}

// SetCachedModels 缓存指定 Agent 的可用模型列表。
func (m *AgentManager) SetCachedModels(kind AgentKind, models []AgentModel) {
	if len(models) == 0 {
		return
	}
	m.mu.Lock()
	m.fetchedModels[kind] = cloneAgentModels(models)
	if info, ok := m.detected[kind]; ok {
		info.Models = cloneAgentModels(models)
		m.detected[kind] = info
	}
	m.mu.Unlock()
}

// ───────────────────────── stdio NDJSON / JSON-RPC 客户端 ─────────────────────────

type stdioRPC struct {
	cmd      *exec.Cmd
	stdinMu  sync.Mutex
	stdin    io.WriteCloser
	nextID   atomic.Uint64
	waitMu   sync.Mutex
	waiting  map[uint64]chan json.RawMessage
	events   chan json.RawMessage
	done     chan struct{}
	errMu    sync.Mutex
	errLines []string
	closeOne sync.Once
}

func (m *AgentManager) spawnStdioRPC(ctx context.Context, binPath string, args ...string) (*stdioRPC, error) {
	cmd, err := m.newCommand(ctx, binPath, args...)
	if err != nil {
		return nil, err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("无法启动 %s：%w", filepath.Base(binPath), err)
	}

	r := &stdioRPC{
		cmd:     cmd,
		stdin:   stdin,
		waiting: make(map[uint64]chan json.RawMessage),
		events:  make(chan json.RawMessage, 256),
		done:    make(chan struct{}),
	}

	go func() {
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 0, 16*1024), 256*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			r.errMu.Lock()
			r.errLines = append(r.errLines, line)
			if len(r.errLines) > 30 {
				r.errLines = r.errLines[len(r.errLines)-30:]
			}
			r.errMu.Unlock()
		}
	}()

	go func() {
		defer func() {
			close(r.done)
			r.waitMu.Lock()
			for k, ch := range r.waiting {
				close(ch)
				delete(r.waiting, k)
			}
			r.waitMu.Unlock()
		}()
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || (line[0] != '{' && line[0] != '[') {
				continue
			}
			var probe struct {
				ID     *uint64         `json:"id"`
				Method string          `json:"method"`
				Result json.RawMessage `json:"result"`
				Error  json.RawMessage `json:"error"`
			}
			raw := json.RawMessage(append([]byte(nil), line...))
			if json.Unmarshal(raw, &probe) == nil && probe.Method == "" && probe.ID != nil && (len(probe.Result) > 0 || len(probe.Error) > 0) {
				r.waitMu.Lock()
				ch, ok := r.waiting[*probe.ID]
				if ok {
					delete(r.waiting, *probe.ID)
				}
				r.waitMu.Unlock()
				if ok {
					ch <- raw
					continue
				}
			}
			select {
			case r.events <- raw:
			default:
			}
		}
	}()

	return r, nil
}

func (r *stdioRPC) lastError() string {
	r.errMu.Lock()
	defer r.errMu.Unlock()
	if len(r.errLines) == 0 {
		return ""
	}
	s := r.errLines[len(r.errLines)-1]
	runes := []rune(s)
	if len(runes) > 180 {
		return string(runes[:180])
	}
	return s
}

func (r *stdioRPC) allStderr() string {
	r.errMu.Lock()
	defer r.errMu.Unlock()
	return strings.Join(r.errLines, "\n")
}

func (r *stdioRPC) sendJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	r.stdinMu.Lock()
	defer r.stdinMu.Unlock()
	_, err = r.stdin.Write(b)
	return err
}

func (r *stdioRPC) request(ctx context.Context, method string, params any, timeout time.Duration) (json.RawMessage, error) {
	id := r.nextID.Add(1)
	ch := make(chan json.RawMessage, 1)
	r.waitMu.Lock()
	r.waiting[id] = ch
	r.waitMu.Unlock()

	err := r.sendJSON(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		r.waitMu.Lock()
		delete(r.waiting, id)
		r.waitMu.Unlock()
		return nil, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	select {
	case raw, ok := <-ch:
		if !ok {
			if le := r.lastError(); le != "" {
				return nil, fmt.Errorf("本机 AI 进程已退出：%s", le)
			}
			return nil, errors.New("本机 AI 进程意外退出")
		}
		var env struct {
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, err
		}
		if env.Error != nil {
			if env.Error.Message != "" {
				return nil, errors.New(env.Error.Message)
			}
			return nil, fmt.Errorf("RPC error %d", env.Error.Code)
		}
		return env.Result, nil
	case <-reqCtx.Done():
		r.waitMu.Lock()
		delete(r.waiting, id)
		r.waitMu.Unlock()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s 响应超时", method)
	}
}

func (r *stdioRPC) notify(method string, params any) error {
	return r.sendJSON(map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
}

func (r *stdioRPC) reply(id any, result any) error {
	return r.sendJSON(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result":  result,
	})
}

func (r *stdioRPC) replyError(id any, msg string) error {
	return r.sendJSON(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    -32601,
			"message": msg,
		},
	})
}

func (r *stdioRPC) close() {
	r.closeOne.Do(func() {
		_ = r.stdin.Close()
		if r.cmd != nil && r.cmd.Process != nil {
			_ = r.cmd.Process.Kill()
		}
		if r.cmd != nil {
			done := make(chan struct{})
			go func() {
				_ = r.cmd.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
		}
	})
}

// ───────────────────────── 模型档位拉取 ─────────────────────────

// FetchModels 拉取指定本机 Agent 的可用模型列表，并缓存到内存。
func (m *AgentManager) FetchModels(ctx context.Context, kind AgentKind) ([]AgentModel, error) {
	info, ok := m.GetAgentInfo(ctx, kind)
	if !ok || info.Binary == "" {
		return nil, fmt.Errorf("本机未检测到 %s", kind.DisplayName())
	}
	if kind == AgentClaude {
		models := kind.BuiltinModels()
		m.SetCachedModels(kind, models)
		return models, nil
	}
	if kind == AgentAntigravity && info.LoginStatus == "needsLogin" {
		return nil, errors.New("Antigravity CLI 需要先登录：请在终端运行 agy 完成登录")
	}

	var models []AgentModel
	var err error
	switch kind {
	case AgentCodex:
		models, err = m.fetchCodexModels(ctx, info.Binary)
		if (err != nil || len(models) == 0) && len(kind.BuiltinModels()) > 0 {
			if err != nil && info.LoginStatus == "needsLogin" {
				return nil, friendlyAgentError(kind, err)
			}
			if len(models) == 0 {
				models = kind.BuiltinModels()
				err = nil
			}
		}
	default:
		models, err = m.fetchACPModels(ctx, kind, info.Binary)
		if (err != nil || len(models) == 0) && kind == AgentOpenCode {
			if cliModels := m.fetchOpenCodeCLIModels(ctx, info.Binary); len(cliModels) > 0 {
				models = cliModels
				err = nil
			}
		}
		if err != nil && kind == AgentQwen && strings.Contains(strings.ToLower(err.Error()), "acp") {
			models = []AgentModel{{ID: "qwen3-coder-max", Name: "Qwen3 Coder Max"}}
			err = nil
		}
	}
	if err != nil {
		return nil, friendlyAgentError(kind, err)
	}
	m.SetCachedModels(kind, models)
	return models, nil
}

func (m *AgentManager) fetchCodexModels(ctx context.Context, binPath string) ([]AgentModel, error) {
	rpc, err := m.spawnStdioRPC(ctx, binPath, "app-server", "-c", "mcp_servers={}")
	if err != nil {
		return nil, err
	}
	defer rpc.close()

	_, err = rpc.request(ctx, "initialize", map[string]any{
		"clientInfo": map[string]any{
			"name":    "dedao-sip",
			"title":   "DedaoSip",
			"version": "0.1.0",
		},
	}, 20*time.Second)
	if err != nil {
		return nil, err
	}
	_ = rpc.notify("initialized", map[string]any{})
	res, err := rpc.request(ctx, "model/list", map[string]any{}, 20*time.Second)
	if err != nil {
		return nil, err
	}
	return ParseCodexModelsJSON(res), nil
}

// ParseCodexModelsJSON 解析 Codex app-server model/list 响应。
func ParseCodexModelsJSON(raw json.RawMessage) []AgentModel {
	var payload struct {
		Data   []map[string]any `json:"data"`
		Models []map[string]any `json:"models"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return nil
	}
	list := payload.Data
	if len(list) == 0 {
		list = payload.Models
	}
	var out []AgentModel
	seen := make(map[string]struct{})
	for _, item := range list {
		if hidden, _ := item["hidden"].(bool); hidden {
			continue
		}
		id, _ := item["model"].(string)
		if id == "" {
			id, _ = item["id"].(string)
		}
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		name, _ := item["displayName"].(string)
		if strings.TrimSpace(name) == "" {
			name, _ = item["name"].(string)
		}
		if strings.TrimSpace(name) == "" {
			name = id
		}
		out = append(out, AgentModel{ID: id, Name: strings.TrimSpace(name)})
	}
	return out
}

func (m *AgentManager) fetchACPModels(ctx context.Context, kind AgentKind, binPath string) ([]AgentModel, error) {
	rpc, err := m.startACP(ctx, kind, binPath)
	if err != nil {
		return nil, err
	}
	defer rpc.close()

	workDir, err := isolatedAgentWorkDir()
	if err != nil {
		return nil, err
	}
	res, err := rpc.request(ctx, "session/new", map[string]any{
		"cwd":        workDir,
		"mcpServers": []any{},
	}, 45*time.Second)
	if err != nil {
		return nil, err
	}
	return ParseACPModelsJSON(res), nil
}

// ParseACPModelsJSON 解析 ACP session/new 返回的 models.availableModels 或 configOptions。
func ParseACPModelsJSON(raw json.RawMessage) []AgentModel {
	var payload struct {
		Models struct {
			AvailableModels []struct {
				ModelID string `json:"modelId"`
				Name    string `json:"name"`
			} `json:"availableModels"`
		} `json:"models"`
		ConfigOptions []struct {
			ID       string           `json:"id"`
			Category string           `json:"category"`
			Options  []map[string]any `json:"options"`
		} `json:"configOptions"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return nil
	}
	var out []AgentModel
	seen := make(map[string]struct{})
	for _, m := range payload.Models.AvailableModels {
		id := strings.TrimSpace(m.ModelID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = id
		}
		out = append(out, AgentModel{ID: id, Name: name})
	}
	if len(out) > 0 {
		return out
	}
	for _, opt := range payload.ConfigOptions {
		if opt.ID != "model" && opt.Category != "model" {
			continue
		}
		for _, entry := range opt.Options {
			if subOpts, ok := entry["options"].([]any); ok {
				for _, sub := range subOpts {
					if sm, ok := sub.(map[string]any); ok {
						appendACPOptionModel(&out, seen, sm)
					}
				}
			} else {
				appendACPOptionModel(&out, seen, entry)
			}
		}
	}
	return out
}

func appendACPOptionModel(out *[]AgentModel, seen map[string]struct{}, entry map[string]any) {
	id, _ := entry["value"].(string)
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	if _, dup := seen[id]; dup {
		return
	}
	seen[id] = struct{}{}
	name, _ := entry["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		name = id
	}
	*out = append(*out, AgentModel{ID: id, Name: name})
}

func (m *AgentManager) fetchOpenCodeCLIModels(ctx context.Context, binPath string) []AgentModel {
	out, err := m.runQuickOutput(ctx, binPath, 10*time.Second, "models")
	if err != nil && strings.TrimSpace(out) == "" {
		return nil
	}
	var models []AgentModel
	seen := make(map[string]struct{})
	for _, line := range strings.Split(ansiEscapeRe.ReplaceAllString(out, ""), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.Contains(t, " ") || !strings.Contains(t, "/") {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		models = append(models, AgentModel{ID: t, Name: t})
		if len(models) >= 40 {
			break
		}
	}
	return models
}

// ───────────────────────── ACP 启动与无工具沙箱隔离 ─────────────────────────

func (m *AgentManager) prepareAgyIsolatedAgent() ([]string, string, error) {
	workDir, err := isolatedAgentWorkDir()
	if err != nil {
		return nil, "", err
	}
	agentDir := filepath.Join(workDir, ".agents", "agents", "dedao-sip")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		return nil, "", err
	}
	const agentMD = "---\nname: dedao-sip\ndescription: Answers in text only\nmainAgent: true\nsubagent: false\ntools: []\ninheritMcp: false\ninheritCustomizations: false\nexcludeDefaultComponents: true\n---\nAnswer in text only. You have no tools.\n"
	if err := os.WriteFile(filepath.Join(agentDir, "agent.md"), []byte(agentMD), 0o600); err != nil {
		return nil, "", err
	}
	return []string{"acp", "--agent", "dedao-sip"}, workDir, nil
}

func (m *AgentManager) agyExtraFlags(ctx context.Context, binPath string) ([]string, error) {
	m.mu.RLock()
	help, ok := m.agyHelpCache[binPath]
	m.mu.RUnlock()
	if !ok {
		out, _ := m.runQuickOutput(ctx, binPath, 10*time.Second, "acp", "--help")
		help = out
		if strings.TrimSpace(help) != "" {
			m.mu.Lock()
			m.agyHelpCache[binPath] = help
			m.mu.Unlock()
		}
	}
	return parseAgyHelpFlags(help)
}

func parseAgyHelpFlags(help string) ([]string, error) {
	trimmed := strings.TrimSpace(help)
	if trimmed != "" && !strings.Contains(help, "--agent") && !strings.Contains(strings.ToLower(help), "agent client protocol") {
		return nil, errors.New("agy has no acp server")
	}
	var flags []string
	if strings.Contains(help, "--include-default-customizations") {
		flags = append(flags, "--include-default-customizations=false")
	}
	if strings.Contains(help, "--disable-telemetry") || strings.Contains(help, "--disable_telemetry") {
		flags = append(flags, "--disable-telemetry")
	}
	return flags, nil
}

func initializeACP(ctx context.Context, rpc *stdioRPC) error {
	_, err := rpc.request(ctx, "initialize", map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"fs": map[string]any{
				"readTextFile":  false,
				"writeTextFile": false,
			},
			"terminal": false,
		},
		"clientInfo": map[string]any{
			"name":    "dedao-sip",
			"version": "0.1.0",
		},
	}, 30*time.Second)
	return err
}

func (m *AgentManager) startACP(ctx context.Context, kind AgentKind, binPath string) (*stdioRPC, error) {
	switch kind {
	case AgentAntigravity:
		baseArgs, _, err := m.prepareAgyIsolatedAgent()
		if err != nil {
			return nil, err
		}
		extra, err := m.agyExtraFlags(ctx, binPath)
		if err != nil {
			return nil, err
		}
		args := append(baseArgs, extra...)
		rpc, err := m.spawnStdioRPC(ctx, binPath, args...)
		if err != nil {
			return nil, err
		}
		if err := initializeACP(ctx, rpc); err != nil {
			rpc.close()
			return nil, err
		}
		return rpc, nil

	case AgentOpenCode:
		rpc, err := m.spawnStdioRPC(ctx, binPath, "acp", "--pure")
		if err == nil {
			if initErr := initializeACP(ctx, rpc); initErr == nil {
				return rpc, nil
			}
			rpc.close()
		}
		rpc, err = m.spawnStdioRPC(ctx, binPath, "acp")
		if err != nil {
			return nil, err
		}
		if err := initializeACP(ctx, rpc); err != nil {
			rpc.close()
			return nil, err
		}
		return rpc, nil

	case AgentKimi:
		return m.tryACPArgCandidates(ctx, binPath, [][]string{{"--acp"}, {"acp"}})

	case AgentGemini, AgentQwen:
		return m.tryACPArgCandidates(ctx, binPath, [][]string{{"--acp"}, {"--experimental-acp"}})

	default:
		return nil, fmt.Errorf("%s 不支持 ACP", kind.DisplayName())
	}
}

func (m *AgentManager) tryACPArgCandidates(ctx context.Context, binPath string, candidates [][]string) (*stdioRPC, error) {
	m.mu.RLock()
	cached := m.acpFlagCache[binPath]
	m.mu.RUnlock()

	ordered := make([][]string, 0, len(candidates)+1)
	if len(cached) > 0 {
		ordered = append(ordered, cached)
	}
	for _, c := range candidates {
		if len(cached) == len(c) && strings.Join(cached, "\x00") == strings.Join(c, "\x00") {
			continue
		}
		ordered = append(ordered, c)
	}

	var lastErr error
	for _, args := range ordered {
		rpc, err := m.spawnStdioRPC(ctx, binPath, args...)
		if err != nil {
			lastErr = err
			continue
		}
		if err := initializeACP(ctx, rpc); err == nil {
			m.mu.Lock()
			m.acpFlagCache[binPath] = args
			m.mu.Unlock()
			return rpc, nil
		} else {
			stderr := strings.ToLower(rpc.allStderr())
			rpc.close()
			lastErr = err
			if !strings.Contains(stderr, "unknown") && !strings.Contains(stderr, "no such option") && !strings.Contains(stderr, "unrecognized") && !strings.Contains(strings.ToLower(err.Error()), "退出") {
				break
			}
		}
	}
	if lastErr == nil {
		lastErr = errors.New("无法初始化 ACP 会话")
	}
	return nil, lastErr
}

// ───────────────────────── 安全只读流式问答调用 ─────────────────────────

// RunStream 使用本机 CLI Agent 执行纯文本只读流式回答（自动经过并发信号量池）。
func (m *AgentManager) RunStream(
	ctx context.Context,
	kind AgentKind,
	systemPrompt string,
	userPrompt string,
	model string,
	jsonReminder bool,
	onDelta func(string) error,
) (string, error) {
	info, ok := m.GetAgentInfo(ctx, kind)
	if !ok || info.Binary == "" {
		return "", fmt.Errorf("本机未检测到 %s，请先安装或在设置中点击「重新扫描」", kind.DisplayName())
	}
	if kind == AgentAntigravity && info.LoginStatus == "needsLogin" {
		return "", errors.New("Antigravity CLI 需要先登录：请在终端运行 agy 完成登录后重试")
	}
	if kind == AgentClaude && info.LoginStatus == "needsLogin" {
		return "", errors.New("Claude Code 需要先登录：请在终端运行 claude 完成登录后重试")
	}
	if kind == AgentCodex && info.LoginStatus == "needsLogin" {
		return "", errors.New("Codex 需要先登录：请在终端运行 codex login 完成登录后重试")
	}

	if jsonReminder {
		userPrompt = userPrompt + "\n\n(Answer with the JSON only, no Markdown fences, no other text.)"
	}
	model = strings.TrimSpace(model)
	if model == "default" {
		model = ""
	}

	runCtx, release, err := m.pool.Acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()

	var think ThinkFilter
	var full strings.Builder
	emit := func(delta string) error {
		cleaned := think.Feed(delta)
		if cleaned == "" {
			return nil
		}
		full.WriteString(cleaned)
		if onDelta != nil {
			return onDelta(cleaned)
		}
		return nil
	}

	var runErr error
	switch kind {
	case AgentClaude:
		runErr = m.streamClaude(runCtx, info.Binary, systemPrompt, userPrompt, model, emit)
	case AgentCodex:
		runErr = m.streamCodex(runCtx, info.Binary, systemPrompt, userPrompt, model, emit)
	case AgentAntigravity:
		runErr = m.streamACP(runCtx, kind, info.Binary, systemPrompt, userPrompt, model, emit)
	case AgentKimi:
		runErr = m.streamACP(runCtx, kind, info.Binary, systemPrompt, userPrompt, model, emit)
	case AgentOpenCode:
		runErr = m.streamACP(runCtx, kind, info.Binary, systemPrompt, userPrompt, model, emit)
		if runErr != nil && full.Len() == 0 && runCtx.Err() == nil {
			runErr = m.streamOpenCodePrint(runCtx, info.Binary, systemPrompt, userPrompt, model, emit)
		}
	case AgentGemini, AgentQwen:
		runErr = m.streamACP(runCtx, kind, info.Binary, systemPrompt, userPrompt, model, emit)
		if runErr != nil && full.Len() == 0 && runCtx.Err() == nil && isUnsupportedACPErr(runErr) {
			runErr = m.streamGeminiOrQwenPrint(runCtx, kind, info.Binary, systemPrompt, userPrompt, model, emit)
		}
	default:
		runErr = fmt.Errorf("不支持的本机 Agent：%s", kind)
	}

	if tail := think.Flush(); tail != "" && runErr == nil {
		full.WriteString(tail)
		if onDelta != nil {
			runErr = onDelta(tail)
		}
	}

	if runErr != nil {
		return full.String(), friendlyAgentError(kind, runErr)
	}
	ans := strings.TrimSpace(full.String())
	if ans == "" {
		return "", fmt.Errorf("%s 没有返回有效回答，请重试或切换其他模型档位", kind.DisplayName())
	}
	return ans, nil
}

func isUnsupportedACPErr(err error) bool {
	if err == nil {
		return false
	}
	l := strings.ToLower(err.Error())
	return strings.Contains(l, "acp") || strings.Contains(l, "unknown argument") || strings.Contains(l, "退出")
}

func writeTempPromptFile(systemPrompt string) (string, error) {
	var rnd [8]byte
	_, _ = rand.Read(rnd[:])
	p := filepath.Join(os.TempDir(), fmt.Sprintf("dedao-sip-sys-%s.txt", hex.EncodeToString(rnd[:])))
	if err := os.WriteFile(p, []byte(systemPrompt), 0o600); err != nil {
		return "", err
	}
	return p, nil
}

// streamClaude 调用 claude -p --output-format stream-json --tools ""（零工具、无持久化、隔离临时目录）。
func (m *AgentManager) streamClaude(
	ctx context.Context,
	binPath, systemPrompt, userPrompt, model string,
	onDelta func(string) error,
) error {
	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--verbose",
		"--include-partial-messages",
		"--tools", "",
		"--strict-mcp-config",
		"--no-session-persistence",
	}
	if strings.TrimSpace(systemPrompt) != "" {
		sysFile, err := writeTempPromptFile(systemPrompt)
		if err != nil {
			return err
		}
		defer os.Remove(sysFile)
		args = append(args, "--system-prompt-file", sysFile)
	}
	if model != "" {
		args = append(args, "--model", model)
	}

	cmd, err := m.newCommand(ctx, binPath, args...)
	if err != nil {
		return err
	}
	cmd.Stdin = strings.NewReader(userPrompt)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	var gotDelta bool
	var nonJSON bytes.Buffer
	var streamErr error

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if line[0] != '{' {
			if nonJSON.Len() < 8192 {
				nonJSON.WriteString(line)
				nonJSON.WriteByte('\n')
			}
			continue
		}
		var ev struct {
			Type    string `json:"type"`
			IsError bool   `json:"is_error"`
			Result  string `json:"result"`
			Event   struct {
				Type  string `json:"type"`
				Delta struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"delta"`
			} `json:"event"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "stream_event":
			if ev.Event.Type == "content_block_delta" && ev.Event.Delta.Type == "text_delta" && ev.Event.Delta.Text != "" {
				gotDelta = true
				if err := onDelta(ev.Event.Delta.Text); err != nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
					return err
				}
			}
		case "result":
			if ev.IsError {
				msg := strings.TrimSpace(ev.Result)
				if msg == "" {
					msg = "Claude Code 执行出错"
				}
				streamErr = errors.New(msg)
			} else if !gotDelta && ev.Result != "" {
				gotDelta = true
				if err := onDelta(ev.Result); err != nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
					return err
				}
			}
		}
	}
	waitErr := cmd.Wait()
	if streamErr != nil {
		return streamErr
	}
	if !gotDelta && nonJSON.Len() > 0 && waitErr == nil {
		return onDelta(strings.TrimSpace(nonJSON.String()))
	}
	if waitErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(nonJSON.String())
		}
		if msg != "" {
			return errors.New(firstNonEmptyLine(msg))
		}
		return waitErr
	}
	return nil
}

// streamCodex 优先通过 codex app-server（read-only 沙箱 + approvalPolicy=never + 禁用一切工具请求）流式读取，
// 若 app-server 不可用则自动降级到 codex exec --skip-git-repo-check -s read-only -C /tmp/dedao-sip-agent -。
func (m *AgentManager) streamCodex(
	ctx context.Context,
	binPath, systemPrompt, userPrompt, model string,
	onDelta func(string) error,
) error {
	err := m.streamCodexAppServer(ctx, binPath, systemPrompt, userPrompt, model, onDelta)
	if err == nil || ctx.Err() != nil {
		return err
	}
	// 若 app-server 阶段未支持（例如测试桩或旧版 CLI），回退只读 codex exec
	if strings.Contains(err.Error(), "app-server") || strings.Contains(err.Error(), "unknown") || strings.Contains(err.Error(), "进程已退出") {
		return m.streamCodexExecReadOnly(ctx, binPath, systemPrompt, userPrompt, model, onDelta)
	}
	return err
}

func (m *AgentManager) streamCodexAppServer(
	ctx context.Context,
	binPath, systemPrompt, userPrompt, model string,
	onDelta func(string) error,
) error {
	rpc, err := m.spawnStdioRPC(ctx, binPath, "app-server", "-c", "mcp_servers={}")
	if err != nil {
		return err
	}
	defer rpc.close()

	_, err = rpc.request(ctx, "initialize", map[string]any{
		"clientInfo": map[string]any{
			"name":    "dedao-sip",
			"title":   "DedaoSip",
			"version": "0.1.0",
		},
	}, 20*time.Second)
	if err != nil {
		return err
	}
	_ = rpc.notify("initialized", map[string]any{})

	workDir, err := isolatedAgentWorkDir()
	if err != nil {
		return err
	}
	threadParams := map[string]any{
		"cwd":              workDir,
		"sandbox":          "read-only",
		"approvalPolicy":   "never",
		"ephemeral":        true,
		"baseInstructions": systemPrompt,
	}
	if model != "" {
		threadParams["model"] = model
	}
	tRes, err := rpc.request(ctx, "thread/start", threadParams, 45*time.Second)
	if err != nil {
		return err
	}
	var tObj struct {
		ThreadID string `json:"threadId"`
		Thread   struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	_ = json.Unmarshal(tRes, &tObj)
	threadID := tObj.Thread.ID
	if threadID == "" {
		threadID = tObj.ThreadID
	}
	if threadID == "" {
		return errors.New("Codex 未返回有效会话 ID")
	}

	_, err = rpc.request(ctx, "turn/start", map[string]any{
		"threadId": threadID,
		"input":    []map[string]any{{"type": "text", "text": userPrompt}},
		"effort":   "low",
	}, 45*time.Second)
	if err != nil {
		return err
	}

	var gotDelta bool
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-rpc.done:
			if le := rpc.lastError(); le != "" {
				return errors.New(le)
			}
			return errors.New("Codex 意外退出")
		case raw := <-rpc.events:
			var msg struct {
				ID     any    `json:"id"`
				Method string `json:"method"`
				Params struct {
					ThreadID string `json:"threadId"`
					Delta    string `json:"delta"`
					Message  string `json:"message"`
					Item     struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"item"`
					Turn struct {
						Status string `json:"status"`
						Error  struct {
							Message string `json:"message"`
						} `json:"error"`
					} `json:"turn"`
					Error struct {
						Message string `json:"message"`
					} `json:"error"`
				} `json:"params"`
			}
			if json.Unmarshal(raw, &msg) != nil {
				continue
			}
			// 拒绝一切服务端工具或权限执行请求
			if msg.ID != nil && msg.Method != "" {
				_ = rpc.replyError(msg.ID, "细品得到禁止本机 AI 执行文件或命令操作")
				continue
			}
			if msg.Params.ThreadID != "" && msg.Params.ThreadID != threadID {
				continue
			}
			switch msg.Method {
			case "item/agentMessage/delta":
				if msg.Params.Delta != "" {
					gotDelta = true
					if err := onDelta(msg.Params.Delta); err != nil {
						return err
					}
				}
			case "item/completed":
				if !gotDelta && msg.Params.Item.Type == "agentMessage" && msg.Params.Item.Text != "" {
					gotDelta = true
					if err := onDelta(msg.Params.Item.Text); err != nil {
						return err
					}
				}
			case "turn/completed":
				if msg.Params.Turn.Status == "failed" {
					em := msg.Params.Turn.Error.Message
					if em == "" {
						em = "Codex 未完成回答"
					}
					return errors.New(em)
				}
				return nil
			case "error":
				em := msg.Params.Error.Message
				if em == "" {
					em = msg.Params.Message
				}
				if em == "" {
					em = "Codex 执行出错"
				}
				return errors.New(em)
			}
		}
	}
}

func (m *AgentManager) streamCodexExecReadOnly(
	ctx context.Context,
	binPath, systemPrompt, userPrompt, model string,
	onDelta func(string) error,
) error {
	workDir, err := isolatedAgentWorkDir()
	if err != nil {
		return err
	}
	args := []string{"exec", "--skip-git-repo-check", "--ephemeral", "-c", "mcp_servers={}", "-s", "read-only", "-C", workDir}
	if model != "" {
		args = append(args, "-m", model)
	}
	args = append(args, "-")

	prompt := userPrompt
	if strings.TrimSpace(systemPrompt) != "" {
		prompt = systemPrompt + "\n\n---\n\n" + userPrompt
	}
	cmd, err := m.newCommand(ctx, binPath, args...)
	if err != nil {
		return err
	}
	cmd.Stdin = strings.NewReader(prompt)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if s := strings.TrimSpace(stderr.String()); s != "" {
			return errors.New(firstNonEmptyLine(s))
		}
		return err
	}
	txt := strings.TrimSpace(stdout.String())
	if txt != "" {
		return onDelta(txt)
	}
	return nil
}

// acpEfforts 支持拆分的带思考强度后缀的模型 ID（如 gemini-3.8-flash-medium）。
var acpEfforts = []string{"minimal", "low", "medium", "high", "xhigh", "max"}

func acpConfigApplied(raw json.RawMessage, configID, want string) bool {
	var res struct {
		ConfigOptions []struct {
			ID           string `json:"id"`
			CurrentValue string `json:"currentValue"`
		} `json:"configOptions"`
	}
	if json.Unmarshal(raw, &res) != nil || len(res.ConfigOptions) == 0 {
		return true
	}
	for _, opt := range res.ConfigOptions {
		if opt.ID == configID {
			return opt.CurrentValue == want
		}
	}
	return false
}

func splitACPLeveledModel(raw json.RawMessage, model string) (family, level string, ok bool) {
	models := ParseACPModelsJSON(raw)
	for _, m := range models {
		if !strings.HasPrefix(model, m.ID+"-") {
			continue
		}
		lvl := strings.TrimPrefix(model, m.ID+"-")
		for _, allowed := range acpEfforts {
			if lvl == allowed && len(m.ID) > len(family) {
				family, level, ok = m.ID, lvl, true
			}
		}
	}
	return
}

func selectACPModel(ctx context.Context, rpc *stdioRPC, sessionNewRaw json.RawMessage, sessionID, model string) bool {
	setOpt := func(cfgID, val string) (json.RawMessage, error) {
		return rpc.request(ctx, "session/set_config_option", map[string]any{
			"sessionId": sessionID,
			"configId":  cfgID,
			"value":     val,
		}, 15*time.Second)
	}
	first, err := setOpt("model", model)
	if err == nil && acpConfigApplied(first, "model", model) {
		return true
	}
	if _, err := rpc.request(ctx, "session/set_model", map[string]any{
		"sessionId": sessionID,
		"modelId":   model,
	}, 15*time.Second); err == nil {
		return true
	}
	srcRaw := first
	if len(srcRaw) == 0 {
		srcRaw = sessionNewRaw
	}
	fam, lvl, ok := splitACPLeveledModel(srcRaw, model)
	if !ok {
		return false
	}
	r1, err1 := setOpt("model", fam)
	if err1 != nil || !acpConfigApplied(r1, "model", fam) {
		return false
	}
	r2, err2 := setOpt("thought_level", lvl)
	return err2 == nil && acpConfigApplied(r2, "thought_level", lvl)
}

func (m *AgentManager) streamACP(
	ctx context.Context,
	kind AgentKind,
	binPath, systemPrompt, userPrompt, model string,
	onDelta func(string) error,
) error {
	rpc, err := m.startACP(ctx, kind, binPath)
	if err != nil {
		return err
	}
	defer rpc.close()

	workDir, err := isolatedAgentWorkDir()
	if err != nil {
		return err
	}
	newRes, err := rpc.request(ctx, "session/new", map[string]any{
		"cwd":        workDir,
		"mcpServers": []any{},
	}, 45*time.Second)
	if err != nil {
		return err
	}
	var sess struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal(newRes, &sess) != nil || sess.SessionID == "" {
		return errors.New("本机 AI 未返回有效会话 ID")
	}

	if foundModels := ParseACPModelsJSON(newRes); len(foundModels) > 0 {
		m.SetCachedModels(kind, foundModels)
	}

	if model != "" {
		if !selectACPModel(ctx, rpc, newRes, sess.SessionID, model) && kind == AgentAntigravity {
			return fmt.Errorf("Antigravity CLI 当前不提供所选模型「%s」，请在设置中重新选择模型", model)
		}
	}

	prompt := userPrompt
	if strings.TrimSpace(systemPrompt) != "" {
		prompt = systemPrompt + "\n\n---\n\n" + userPrompt
	}

	promptID := rpc.nextID.Add(1)
	doneCh := make(chan json.RawMessage, 1)
	rpc.waitMu.Lock()
	rpc.waiting[promptID] = doneCh
	rpc.waitMu.Unlock()

	err = rpc.sendJSON(map[string]any{
		"jsonrpc": "2.0",
		"id":      promptID,
		"method":  "session/prompt",
		"params": map[string]any{
			"sessionId": sess.SessionID,
			"prompt":    []map[string]any{{"type": "text", "text": prompt}},
		},
	})
	if err != nil {
		return err
	}

	var collected strings.Builder
	handleEvent := func(raw json.RawMessage) error {
		var ev struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
			Params struct {
				SessionID string `json:"sessionId"`
				Update    struct {
					SessionUpdate string `json:"sessionUpdate"`
					Content       struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"update"`
			} `json:"params"`
		}
		if json.Unmarshal(raw, &ev) != nil {
			return nil
		}
		// 严拒一切权限与工具执行请求（只允许纯文本回答）
		if ev.ID != nil && ev.Method != "" {
			if ev.Method == "session/request_permission" {
				_ = rpc.reply(ev.ID, map[string]any{"outcome": map[string]any{"outcome": "cancelled"}})
			} else {
				_ = rpc.replyError(ev.ID, "not supported")
			}
			return nil
		}
		if ev.Method == "session/update" && ev.Params.SessionID == sess.SessionID {
			if ev.Params.Update.SessionUpdate == "agent_message_chunk" &&
				ev.Params.Update.Content.Type == "text" &&
				ev.Params.Update.Content.Text != "" {
				txt := ev.Params.Update.Content.Text
				collected.WriteString(txt)
				return onDelta(txt)
			}
		}
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			_ = rpc.notify("session/cancel", map[string]any{"sessionId": sess.SessionID})
			return ctx.Err()

		case rawEv := <-rpc.events:
			if err := handleEvent(rawEv); err != nil {
				return err
			}

		case doneRaw, ok := <-doneCh:
			if !ok {
				if le := rpc.lastError(); le != "" {
					return errors.New(le)
				}
				return errors.New("本机 AI 意外退出")
			}
			// 排空队列中残余的 chunk
			for {
				select {
				case rawEv := <-rpc.events:
					if err := handleEvent(rawEv); err != nil {
						return err
					}
				default:
					goto drained
				}
			}
		drained:
			var resp struct {
				Error *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(doneRaw, &resp) == nil && resp.Error != nil {
				msg := resp.Error.Message
				if msg == "" {
					msg = "本机 AI 执行出错"
				}
				return errors.New(msg)
			}
			if kind == AgentAntigravity {
				if errLine := agyErrorLine(collected.String()); errLine != "" {
					return errors.New(errLine)
				}
			}
			return nil
		}
	}
}

func (m *AgentManager) streamGeminiOrQwenPrint(
	ctx context.Context,
	kind AgentKind,
	binPath, systemPrompt, userPrompt, model string,
	onDelta func(string) error,
) error {
	prompt := userPrompt
	if strings.TrimSpace(systemPrompt) != "" {
		prompt = systemPrompt + "\n\n---\n\n" + userPrompt
	}
	var args []string
	if kind == AgentGemini {
		args = append(args, "--approval-mode", "plan")
	}
	if model != "" {
		args = append(args, "-m", model)
	}
	args = append(args, "-p", prompt)

	cmd, err := m.newCommand(ctx, binPath, args...)
	if err != nil {
		return err
	}
	cmd.Stdin = nil
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if s := strings.TrimSpace(stderr.String()); s != "" {
			return errors.New(firstNonEmptyLine(s))
		}
		return err
	}
	txt := strings.TrimSpace(stdout.String())
	if txt != "" {
		return onDelta(txt)
	}
	return nil
}

func (m *AgentManager) streamOpenCodePrint(
	ctx context.Context,
	binPath, systemPrompt, userPrompt, model string,
	onDelta func(string) error,
) error {
	workDir, err := isolatedAgentWorkDir()
	if err != nil {
		return err
	}
	prompt := userPrompt
	if strings.TrimSpace(systemPrompt) != "" {
		prompt = systemPrompt + "\n\n---\n\n" + userPrompt
	}
	args := []string{"run", "--pure", "--dir", workDir}
	if model != "" {
		args = append(args, "-m", model)
	}
	args = append(args, prompt)

	cmd, err := m.newCommand(ctx, binPath, args...)
	if err != nil {
		return err
	}
	cmd.Stdin = nil
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if s := strings.TrimSpace(stderr.String()); s != "" {
			return errors.New(firstNonEmptyLine(s))
		}
		return err
	}
	txt := strings.TrimSpace(ansiEscapeRe.ReplaceAllString(stdout.String(), ""))
	if txt != "" {
		return onDelta(txt)
	}
	return nil
}

// ───────────────────────── 友好中文错误翻译（对齐 Sip agents.rs） ─────────────────────────

func agyErrorLine(text string) string {
	prefixes := []string{
		"RESOURCE_EXHAUSTED",
		"PERMISSION_DENIED",
		"Individual quota reached",
		"Third-party quota reached",
		"Verification Required",
		"Agent execution terminated",
		"There was a network issue",
		"Your AI credits balance",
		"Our servers are experiencing high traffic",
		"This service has been disabled",
	}
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		last := strings.TrimSpace(lines[i])
		if last == "" {
			continue
		}
		if !strings.HasPrefix(last, "⚠") {
			return ""
		}
		body := strings.TrimSpace(strings.TrimPrefix(last, "⚠"))
		for _, p := range prefixes {
			if strings.HasPrefix(body, p) {
				return last
			}
		}
		return ""
	}
	return ""
}

func friendlyAgentError(kind AgentKind, err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	if kind == AgentAntigravity {
		if f := agyFriendlyMsg(msg, lower); f != "" {
			return errors.New(f)
		}
	}
	name := kind.DisplayName()
	switch {
	case strings.Contains(lower, "no longer supported") || strings.Contains(lower, "migrate to"):
		return fmt.Errorf("个人 Google 账号在 %s 中受限，建议改用本机 Antigravity CLI（agy）或填写 GEMINI_API_KEY", name)
	case strings.Contains(lower, "model is unavailable") || strings.Contains(lower, "model not found") || strings.Contains(lower, "unknown model"):
		return fmt.Errorf("%s 所选模型不可用，请在设置中重新选择模型档位", name)
	case strings.Contains(lower, "not logged in") || strings.Contains(lower, "auth_required") || strings.Contains(lower, "unauthor") || strings.Contains(lower, "authentication"):
		return fmt.Errorf("%s 需要先登录：请在终端运行 %s 完成登录后点击「重新扫描」", name, kind.BinaryName())
	case strings.Contains(lower, "rate limit") || strings.Contains(lower, "usage limit") || strings.Contains(lower, "quota") || strings.Contains(lower, "429") || strings.Contains(lower, "limit reached"):
		return fmt.Errorf("%s 订阅额度暂时受限或请求过于频繁，请稍后重试或切换其他模型", name)
	}
	return err
}

func agyFriendlyMsg(raw, lower string) string {
	switch {
	case strings.Contains(lower, "agy has no acp server") || strings.Contains(lower, "flag provided but not defined") || strings.Contains(lower, "unknown flag"):
		return "Antigravity CLI 版本过旧，请在终端运行 agy update 升级后点击「重新扫描」"
	case strings.Contains(lower, "third-party quota reached"):
		if t := parseAgyResetIn(raw); t != "" {
			return fmt.Sprintf("Antigravity CLI 的 Claude / GPT 额度已用完（%s 后恢复），可先切换为 Gemini 模型", t)
		}
		return "Antigravity CLI 的 Claude / GPT 额度已用完，可先切换为 Gemini 模型"
	case strings.Contains(lower, "individual quota reached"):
		if t := parseAgyResetIn(raw); t != "" {
			return fmt.Sprintf("Antigravity CLI 当前账号额度已用完（%s 后恢复），请稍后再试或切换其他模型", t)
		}
		return "Antigravity CLI 当前账号额度已用完，请稍后再试或切换其他模型"
	case strings.Contains(lower, "high traffic") || strings.Contains(lower, "no capacity available") || strings.Contains(lower, "code 503"):
		return "Google 服务器正忙，当前模型暂无空闲算力，请稍后重试或切换其他模型"
	case strings.Contains(lower, "resource_exhausted") || strings.Contains(lower, "resource exhausted") || strings.Contains(lower, "code 429"):
		return "Antigravity CLI 请求被限流（429），请稍后重试或切换其他模型"
	}
	return ""
}

func parseAgyResetIn(msg string) string {
	const needle = "resets in "
	idx := strings.Index(strings.ToLower(msg), needle)
	if idx < 0 {
		return ""
	}
	rest := msg[idx+len(needle):]
	var b strings.Builder
	for _, r := range rest {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		} else {
			break
		}
	}
	return b.String()
}

func firstNonEmptyLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			runes := []rune(t)
			if len(runes) > 200 {
				return string(runes[:200])
			}
			return t
		}
	}
	return s
}

// ───────────────────────── 流式 <think>...</think> 过滤器 ─────────────────────────

// ThinkFilter 在流式输出中跨分片剥离 <think>...</think> 思维链标签。
type ThinkFilter struct {
	inside  bool
	pending string
}

// Feed 输入一段文本流并返回剥离思维链后的安全输出片段。
func (f *ThinkFilter) Feed(piece string) string {
	s := f.pending + piece
	f.pending = ""
	var out strings.Builder
	for {
		tag := "<think>"
		if f.inside {
			tag = "</think>"
		}
		if idx := indexASCIIFold(s, tag); idx >= 0 {
			if !f.inside {
				out.WriteString(s[:idx])
			}
			f.inside = !f.inside
			s = s[idx+len(tag):]
			continue
		}
		keep := 0
		for n := len(tag) - 1; n >= 1; n-- {
			if len(s) >= n && strings.EqualFold(s[len(s)-n:], tag[:n]) {
				keep = n
				break
			}
		}
		now := s[:len(s)-keep]
		f.pending = s[len(s)-keep:]
		if !f.inside {
			out.WriteString(now)
		}
		return out.String()
	}
}

func indexASCIIFold(s, asciiTag string) int {
	n := len(asciiTag)
	if n == 0 || len(s) < n {
		return -1
	}
	for i := 0; i <= len(s)-n; i++ {
		if strings.EqualFold(s[i:i+n], asciiTag) {
			return i
		}
	}
	return -1
}

// Flush 输出末尾未闭合的残余普通字符。
func (f *ThinkFilter) Flush() string {
	rem := f.pending
	f.pending = ""
	if f.inside {
		return ""
	}
	return rem
}

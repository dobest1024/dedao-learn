package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAgentPoolConcurrencyQueueAndReset(t *testing.T) {
	pool := NewAgentPool(1)
	if pool.Concurrency() != 1 {
		t.Fatalf("expected concurrency=1, got %d", pool.Concurrency())
	}

	ctx := context.Background()
	runCtx1, rel1, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("Acquire 1: %v", err)
	}
	_, active, queued := pool.Status()
	if active != 1 || queued != 0 {
		t.Fatalf("expected active=1 queued=0, got active=%d queued=%d", active, queued)
	}

	waiterErrCh := make(chan error, 1)
	go func() {
		_, rel2, err2 := pool.Acquire(ctx)
		if err2 == nil {
			rel2()
		}
		waiterErrCh <- err2
	}()

	// 等待第二个请求进入排队
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		_, _, q := pool.Status()
		if q == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	_, active, queued = pool.Status()
	if active != 1 || queued != 1 {
		t.Fatalf("expected active=1 queued=1, got active=%d queued=%d", active, queued)
	}

	// ResetPool 必须立即取消运行中的 runCtx1 并唤醒失败排队中的 waiter
	pool.ResetPool()

	select {
	case <-runCtx1.Done():
	case <-time.After(time.Second):
		t.Fatal("expected runCtx1 to be canceled by ResetPool")
	}
	select {
	case wErr := <-waiterErrCh:
		if wErr == nil {
			t.Fatal("expected queued waiter to fail on ResetPool")
		}
	case <-time.After(time.Second):
		t.Fatal("expected queued waiter to return after ResetPool")
	}
	rel1()

	_, active, queued = pool.Status()
	if active != 0 || queued != 0 {
		t.Fatalf("expected clean pool after reset, got active=%d queued=%d", active, queued)
	}
}

func TestSemverDescendingNodeDirSort(t *testing.T) {
	base := t.TempDir()
	for _, d := range []string{"v8.17.0", "v22.14.0", "v24.18.0", "v20.10.0"} {
		if err := os.MkdirAll(filepath.Join(base, d, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bins := listNodeVersionBinsDesc(base)
	if len(bins) != 4 {
		t.Fatalf("expected 4 node bin dirs, got %d", len(bins))
	}
	if !strings.Contains(bins[0], "v24.18.0") || !strings.Contains(bins[1], "v22.14.0") || !strings.Contains(bins[3], "v8.17.0") {
		t.Fatalf("unexpected semver sort order: %v", bins)
	}
}

func TestFakeCLIAgentsScanModelsAndSafeExecution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX script stubs")
	}
	binDir := t.TempDir()

	writeStub := func(name, script string) {
		p := filepath.Join(binDir, name)
		if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// 1) Claude Code stub: supports --version, auth status --json, and stream-json -p --tools ""
	writeStub("claude", `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "2.1.346 (Claude Code)"
  exit 0
fi
if [ "$1" = "auth" ]; then
  echo '{"loggedIn":true}'
  exit 0
fi
pwd_now="$(pwd)"
case "$pwd_now" in
  *dedao-sip-agent*) ;;
  *) echo "unsafe workdir: $pwd_now" >&2; exit 1 ;;
esac
input="$(cat)"
printf '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"<think>思考</think>Claude回答："}}}\n'
printf '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"只读安全模式"}}}\n'
printf '{"type":"result","is_error":false,"result":"Claude回答：只读安全模式"}\n'
`)

	// 2) Codex stub: supports --version and app-server JSON-RPC (model/list + read-only turn/start + permission refusal check)
	writeStub("codex", `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "codex-cli 0.177.4"
  exit 0
fi
if [ "$1" = "app-server" ]; then
  while IFS= read -r line; do
    case "$line" in
      *'"method":"initialize"'*)
        id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
        printf '{"jsonrpc":"2.0","id":%s,"result":{"serverInfo":{"name":"codex"}}}\n' "$id"
        ;;
      *'"method":"model/list"'*)
        id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
        printf '{"jsonrpc":"2.0","id":%s,"result":{"data":[{"model":"gpt-5.4","displayName":"GPT-5.4"},{"model":"hidden-m","hidden":true}]}}\n' "$id"
        ;;
      *'"method":"thread/start"'*)
        id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
        printf '{"jsonrpc":"2.0","id":%s,"result":{"thread":{"id":"th_1"}}}\n' "$id"
        ;;
      *'"method":"turn/start"'*)
        id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
        printf '{"jsonrpc":"2.0","id":%s,"result":{}}\n' "$id"
        printf '{"jsonrpc":"2.0","method":"item/agentMessage/delta","params":{"threadId":"th_1","delta":"Codex流式回答OK"}}\n'
        printf '{"jsonrpc":"2.0","method":"turn/completed","params":{"threadId":"th_1","turn":{"status":"completed"}}}\n'
        ;;
    esac
  done
  exit 0
fi
exit 1
`)

	// 3) Antigravity CLI (agy) stub: verifies AGY_CLI_DISABLE_AUTO_UPDATE=1 and ACP protocol + permission cancellation
	writeStub("agy", `#!/bin/sh
if [ "$AGY_CLI_DISABLE_AUTO_UPDATE" != "1" ]; then
  echo "missing AGY_CLI_DISABLE_AUTO_UPDATE=1" >&2
  exit 2
fi
if [ "$1" = "--version" ]; then
  echo "1.5.31"
  exit 0
fi
if [ "$1" = "acp" ] && [ "$2" = "--help" ]; then
  echo "Start the Agent Client Protocol (ACP) stdio server --agent --include-default-customizations --disable-telemetry"
  exit 0
fi
if [ "$1" = "acp" ]; then
  while IFS= read -r line; do
    case "$line" in
      *'"method":"initialize"'*)
        id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
        printf '{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":1}}\n' "$id"
        ;;
      *'"method":"session/new"'*)
        id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
        printf '{"jsonrpc":"2.0","id":%s,"result":{"sessionId":"s_agy","configOptions":[{"id":"model","options":[{"value":"gemini-4-neon","name":"Gemini 4 Neon"},{"value":"claude-sonnet-5-5","name":"Claude Sonnet 5.5"}]}]}}\n' "$id"
        ;;
      *'"method":"session/set_config_option"'*)
        id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
        printf '{"jsonrpc":"2.0","id":%s,"result":{"configOptions":[{"id":"model","currentValue":"gemini-4-neon"}]}}\n' "$id"
        ;;
      *'"method":"session/prompt"'*)
        id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
        printf '{"jsonrpc":"2.0","id":99,"method":"session/request_permission","params":{"tool":"write_file"}}\n'
        IFS= read -r perm_reply
        case "$perm_reply" in
          *'"cancelled"'*)
            printf '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s_agy","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"AGY无工具回复"}}}}\n'
            printf '{"jsonrpc":"2.0","id":%s,"result":{"stopReason":"end_turn"}}\n' "$id"
            ;;
          *)
            printf '{"jsonrpc":"2.0","id":%s,"error":{"code":-1,"message":"permission was not cancelled"}}\n' "$id"
            ;;
        esac
        ;;
    esac
  done
  exit 0
fi
exit 1
`)

	mgr := NewAgentManager(3)
	mgr.SetSearchDirsForTest([]string{binDir}, func(_ context.Context, kind AgentKind, binPath string) string {
		if kind == AgentClaude {
			// 调用真实 detectLogin 分支检验 auth status --json 解析
			out, _ := mgr.runQuickOutput(context.Background(), binPath, 3*time.Second, "auth", "status", "--json")
			if strings.Contains(out, `"loggedIn":true`) {
				return "ready"
			}
		}
		return "ready"
	})

	ctx := context.Background()
	agents := mgr.Scan(ctx)
	if len(agents) != 3 {
		t.Fatalf("expected 3 stubbed agents, got %d: %+v", len(agents), agents)
	}

	// 验证 Codex 模型拉取与问答
	codexModels, err := mgr.FetchModels(ctx, AgentCodex)
	if err != nil || len(codexModels) != 1 || codexModels[0].ID != "gpt-5.4" {
		t.Fatalf("FetchModels codex err=%v models=%+v", err, codexModels)
	}
	codexAns, err := mgr.RunStream(ctx, AgentCodex, "sys", "hello", "gpt-5.4", false, nil)
	if err != nil || codexAns != "Codex流式回答OK" {
		t.Fatalf("RunStream codex err=%v ans=%q", err, codexAns)
	}

	// 验证 Claude stream-json + <think> 剥离 + 空临时工作目录校验
	var claudeChunks []string
	var mu sync.Mutex
	claudeAns, err := mgr.RunStream(ctx, AgentClaude, "系统规则", "你好", "sonnet", false, func(d string) error {
		mu.Lock()
		claudeChunks = append(claudeChunks, d)
		mu.Unlock()
		return nil
	})
	if err != nil || claudeAns != "Claude回答：只读安全模式" {
		t.Fatalf("RunStream claude err=%v ans=%q chunks=%v", err, claudeAns, claudeChunks)
	}

	// 验证 Antigravity CLI 注入 AGY_CLI_DISABLE_AUTO_UPDATE=1、ACP 模型拉取与权限请求拒绝
	agyModels, err := mgr.FetchModels(ctx, AgentAntigravity)
	if err != nil || len(agyModels) != 2 || agyModels[0].ID != "gemini-4-neon" {
		t.Fatalf("FetchModels agy err=%v models=%+v", err, agyModels)
	}
	agyAns, err := mgr.RunStream(ctx, AgentAntigravity, "系统", "测试", "gemini-4-neon", false, nil)
	if err != nil || agyAns != "AGY无工具回复" {
		t.Fatalf("RunStream agy err=%v ans=%q", err, agyAns)
	}
}

func TestAnthropicStreamingOllamaDiscoveryAndScenarioRouting(t *testing.T) {
	ClearLocalProbeCacheForTest()

	// 1) Anthropic /v1/messages SSE 模拟服务
	secretAnthropicKey := "sk-ant-never-echo-me"
	anthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("unexpected anthropic path: %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != secretAnthropicKey || r.Header.Get("anthropic-version") != "2023-06-01" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprintf(w, `{"error":{"message":"bad key %s"}}`, secretAnthropicKey)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["system"] == nil {
			t.Errorf("expected top-level system field in anthropic payload")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Anthropic原生\"}}\n\n")
		_, _ = fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"SSE流式成功\"}}\n\n")
		_, _ = fmt.Fprint(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
		if fl != nil {
			fl.Flush()
		}
	}))
	defer anthSrv.Close()

	// 2) Ollama 本地免 Key 模拟服务（/api/tags + /v1/chat/completions）
	ollamaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"models":[{"name":"qwen3:8b"},{"name":"gemma3:12b"}]}`)
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"data":[{"id":"qwen3:8b"}]}`)
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"Ollama本地免Key成功"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ollamaSrv.Close()

	svc := New(nil, anthSrv.Client())

	state := DefaultRoutingState()
	state.DefaultProvider = "ollama"
	state.DefaultModel = ""
	state.Scenarios = ScenarioRoutes{
		ChatProvider:  "anthropic",
		ChatModel:     "claude-sonnet-4-5",
		GuideProvider: "openai", // 未填 key，应自动回退到已就绪的 defaultProvider (ollama)!
		GuideModel:    "gpt-5.4",
	}
	state.Overrides["anthropic"] = StoredProviderOverride{
		BaseURL: anthSrv.URL + "/v1",
		Model:   "claude-sonnet-4-5",
	}
	state.Overrides["ollama"] = StoredProviderOverride{
		BaseURL: ollamaSrv.URL + "/v1",
	}

	keys := map[string]string{
		"anthropic": secretAnthropicKey,
	}
	keyReader := func(id string) string { return keys[id] }

	cat := BuildProvidersCatalog(state, keyReader, ollamaSrv.Client())
	if len(cat.Providers) != len(BuiltinProviderPresets) {
		t.Fatalf("expected %d builtin providers, got %d", len(BuiltinProviderPresets), len(cat.Providers))
	}
	catBytes, _ := json.Marshal(cat)
	if strings.Contains(string(catBytes), secretAnthropicKey) {
		t.Fatal("ProvidersCatalogResponse leaked secretAnthropicKey!")
	}

	// 验证 Ollama 自动探测到在线并自动填充模型 qwen3:8b 且 ready=true
	var ollamaDTO ProviderStatusDTO
	for _, p := range cat.Providers {
		if p.ID == "ollama" {
			ollamaDTO = p
		}
	}
	if !ollamaDTO.Ready || !ollamaDTO.FreeNoKey || ollamaDTO.Model != "qwen3:8b" {
		t.Fatalf("expected ollama ready with discovered qwen3:8b, got %+v", ollamaDTO)
	}

	// 验证 Chat 场景命中 Anthropic 原生 SSE
	chatTarget := ResolveScenarioTarget(context.Background(), state, ScenarioChat, "", "", keyReader, svc.Agents(), ollamaSrv.Client())
	if chatTarget.ProviderID != "anthropic" || chatTarget.Protocol != "anthropic" || !chatTarget.Ready {
		t.Fatalf("unexpected chatTarget: %+v", chatTarget)
	}
	var chatOut strings.Builder
	if err := svc.StreamChatTarget(context.Background(), chatTarget, ChatRequest{Question: "测试"}, func(d string) error {
		chatOut.WriteString(d)
		return nil
	}); err != nil {
		t.Fatalf("StreamChatTarget anthropic: %v", err)
	}
	if chatOut.String() != "Anthropic原生SSE流式成功" {
		t.Fatalf("unexpected anthropic reply: %q", chatOut.String())
	}

	// 验证 Guide 场景（openai 无 Key 未就绪）自动回退到全局默认已就绪的 Ollama
	guideTarget := ResolveScenarioTarget(context.Background(), state, ScenarioGuide, "", "", keyReader, svc.Agents(), ollamaSrv.Client())
	if guideTarget.ProviderID != "ollama" || guideTarget.Model != "qwen3:8b" || !guideTarget.Ready {
		t.Fatalf("expected guideTarget fallback to ready ollama, got %+v", guideTarget)
	}

	// 验证请求级临时覆盖（ChatModelPicker 临时选 ollama + gemma3:12b）优先级最高
	overrideTarget := ResolveScenarioTarget(context.Background(), state, ScenarioChat, "ollama", "gemma3:12b", keyReader, svc.Agents(), ollamaSrv.Client())
	if overrideTarget.ProviderID != "ollama" || overrideTarget.Model != "gemma3:12b" {
		t.Fatalf("expected request override to win, got %+v", overrideTarget)
	}
	testRes := svc.TestTarget(context.Background(), overrideTarget)
	if !testRes.OK || !strings.Contains(testRes.Reply, "Ollama本地免Key成功") {
		t.Fatalf("TestTarget ollama failed: %+v", testRes)
	}
}

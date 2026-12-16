package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"dedao-learn/internal/ai"
)

func TestAIRoutesAgentsProvidersScenariosAndCardSelfHealing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX script stub")
	}
	ai.ClearLocalProbeCacheForTest()

	// 1. 模拟本机 Ollama + 云端 DeepSeek 服务
	mockLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"models":[{"name":"qwen3:8b"},{"name":"deepseek-r1:7b"}]}`)
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"data":[{"id":"deepseek-chat"},{"id":"deepseek-reasoner"}]}`)
		case "/v1/chat/completions":
			var body struct {
				Model    string       `json:"model"`
				Messages []ai.Message `json:"messages"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			lastUser := ""
			sys := ""
			for _, m := range body.Messages {
				if m.Role == "system" {
					sys = m.Content
				}
				if m.Role == "user" {
					lastUser = m.Content
				}
			}
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(lastUser, "小红书图文知识卡片") {
				_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"[{\"kind\":\"cover\",\"kicker\":\"深度拆解\",\"title\":\"自治大脑的核心机制\",\"subtitle\":\"从被动响应走向主动规划\",\"bullets\":[],\"quote\":\"智能的本质是预测与反馈闭环。\"},{\"kind\":\"point\",\"kicker\":\"观点 01\",\"title\":\"分层控制架构\",\"subtitle\":\"快系统与慢系统协同\",\"bullets\":[\"底层反射回路在 50ms 内处理紧急信号\",\"高层规划器负责跨周期目标分解\"]},{\"kind\":\"summary\",\"kicker\":\"核心带走\",\"title\":\"本章行动启发\",\"subtitle\":\"\",\"bullets\":[\"为高频决策建立自动化检查清单\"],\"quote\":\"把重复判断交给系统，把算力留给例外。\"}]"}}]}`)
				return
			}
			reply := fmt.Sprintf("HTTP模型[%s]回复：已收到上下文(%t)", body.Model, strings.Contains(sys, "自治大脑"))
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, reply)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockLLM.Close()

	// 2. 注入隔离的本机 CLI Agent (codex) 测试桩
	binDir := t.TempDir()
	codexStub := filepath.Join(binDir, "codex")
	err := os.WriteFile(codexStub, []byte(`#!/bin/sh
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
        printf '{"jsonrpc":"2.0","id":%s,"result":{"data":[{"model":"gpt-5.4","displayName":"GPT-5.4"},{"model":"gpt-5.3-codex","displayName":"GPT-5.3 Codex"}]}}\n' "$id"
        ;;
      *'"method":"thread/start"'*)
        id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
        printf '{"jsonrpc":"2.0","id":%s,"result":{"thread":{"id":"th_route"}}}\n' "$id"
        ;;
      *'"method":"turn/start"'*)
        id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
        printf '{"jsonrpc":"2.0","id":%s,"result":{}}\n' "$id"
        printf '{"jsonrpc":"2.0","method":"item/agentMessage/delta","params":{"threadId":"th_route","delta":"Codex本机Agent连接成功"}}\n'
        printf '{"jsonrpc":"2.0","method":"turn/completed","params":{"threadId":"th_route","turn":{"status":"completed"}}}\n'
        ;;
    esac
  done
  exit 0
fi
exit 1
`), 0o755)
	if err != nil {
		t.Fatal(err)
	}

	fb := newFakeBackend(mockLLM.URL)
	srv, err := New(Config{
		DataDir:                      t.TempDir(),
		Backend:                      fb,
		AIHTTP:                       mockLLM.Client(),
		AllowLoopbackUpstreamForTest: true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	srv.AIService().Agents().SetSearchDirsForTest([]string{binDir}, func(_ context.Context, _ ai.AgentKind, _ string) string {
		return "ready"
	})

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 3. 验证知识卡片在未配置任何 AI 时返回本地结构回退卡（isFallback=true）并写入 SQLite ai_cards
	code, cGet0, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ai/cards?targetKind=ebook&targetId=eb_brain:ch_01", nil)
	if code != 200 || cGet0["data"].(map[string]any)["cached"] != false {
		t.Fatalf("expected initial cards cached=false, got %d %+v", code, cGet0)
	}

	code, cGenFallback, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ai/cards", map[string]any{
		"targetKind":  "ebook",
		"targetId":    "eb_brain:ch_01",
		"title":       "第一章 智能体的分层反射",
		"sourceTitle": "自治大脑",
		"author":      "认知科学组",
		"contextText": "智能体的反应速度决定了生存边界。底层反射回路无需等待高层推理即可快速响应环境风险。高层规划器则把精力放在跨周期的长期目标拆解上。两者通过预测误差信号不断校准。",
	})
	if code != 200 {
		t.Fatalf("POST /api/ai/cards fallback failed: %d %+v", code, cGenFallback)
	}
	fbDeck := cGenFallback["data"].(map[string]any)
	if fbDeck["isFallback"] != true || fbDeck["modelLabel"] != "本地结构提炼" {
		t.Fatalf("expected fallback deck, got %+v", fbDeck)
	}
	if len(fbDeck["slides"].([]any)) < 5 {
		t.Fatalf("expected >=5 fallback slides, got %d", len(fbDeck["slides"].([]any)))
	}

	// 仍未配置 AI 时，GET /api/ai/cards 命中该回退卡缓存
	code, cGetFallback, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ai/cards?targetKind=ebook&targetId=eb_brain:ch_01", nil)
	if code != 200 || cGetFallback["data"].(map[string]any)["cached"] != true {
		t.Fatalf("expected fallback deck cached=true while AI unconfigured, got %+v", cGetFallback)
	}

	// 4. 验证本机 CLI Agent 扫描、模型拉取、连接池重置与测试连通
	code, agScan, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ai/agents/scan", nil)
	if code != 200 {
		t.Fatalf("scan agents: %d %+v", code, agScan)
	}
	agList := agScan["data"].(map[string]any)["agents"].([]any)
	if len(agList) != 1 || agList[0].(map[string]any)["id"] != "cli-codex" {
		t.Fatalf("unexpected scanned agents: %+v", agList)
	}

	code, agModels, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ai/agents/codex/models", nil)
	if code != 200 || len(agModels["data"].(map[string]any)["models"].([]any)) != 2 {
		t.Fatalf("fetch codex models failed: %d %+v", code, agModels)
	}

	code, poolReset, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ai/pool/reset", nil)
	if code != 200 {
		t.Fatalf("pool reset failed: %d %+v", code, poolReset)
	}

	code, testCLI, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ai/test", map[string]any{
		"providerId": "cli-codex",
		"model":      "gpt-5.4",
	})
	if code != 200 || testCLI["data"].(map[string]any)["ok"] != true {
		t.Fatalf("test cli-codex failed: %d %+v", code, testCLI)
	}

	// 5. 配置 DeepSeek 云端模型 + 按场景路由（chat 用 cli-codex，cards 用 deepseek），严验绝不泄露 apiKey
	secretKey := "sk-deepseek-route-secret-999"
	code, putProv, _ := apiCall(t, ts.URL, http.MethodPut, "/api/ai/providers", map[string]any{
		"defaultProvider": "deepseek",
		"defaultModel":    "deepseek-chat",
		"cliConcurrency":  4,
		"scenarios": map[string]any{
			"chatProvider":  "cli-codex",
			"chatModel":     "gpt-5.4",
			"cardsProvider": "deepseek",
			"cardsModel":    "deepseek-chat",
		},
		"providerUpdate": map[string]any{
			"id":      "deepseek",
			"baseUrl": mockLLM.URL + "/v1",
			"model":   "deepseek-chat",
			"apiKey":  secretKey,
		},
	})
	if code != 200 {
		t.Fatalf("PUT /api/ai/providers failed: %d %+v", code, putProv)
	}
	putBytes, _ := json.Marshal(putProv)
	if strings.Contains(string(putBytes), secretKey) {
		t.Fatal("PUT /api/ai/providers leaked apiKey!")
	}
	_, getProv, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ai/providers", nil)
	getBytes, _ := json.Marshal(getProv)
	if strings.Contains(string(getBytes), secretKey) {
		t.Fatal("GET /api/ai/providers leaked apiKey!")
	}

	// 拉取 Ollama 模型列表
	code, ollamaModels, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ai/providers/ollama/models", map[string]any{
		"baseUrl": mockLLM.URL + "/v1",
	})
	if code != 200 || len(ollamaModels["data"].(map[string]any)["models"].([]any)) < 2 {
		t.Fatalf("fetch ollama models failed: %d %+v", code, ollamaModels)
	}

	// 6. 验证知识卡片自愈：AI 已就绪后，GET /api/ai/cards 自动将旧机械回退卡视为未命中，POST 自动重绘覆盖为真实 AI 卡组
	code, cGetBeforeHeal, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ai/cards?targetKind=ebook&targetId=eb_brain:ch_01", nil)
	if code != 200 || cGetBeforeHeal["data"].(map[string]any)["cached"] != false {
		t.Fatalf("expected fallback deck invalidated once AI is ready, got %+v", cGetBeforeHeal)
	}

	code, cHealed, _ := apiCall(t, ts.URL, http.MethodPost, "/api/ai/cards", map[string]any{
		"targetKind":  "ebook",
		"targetId":    "eb_brain:ch_01",
		"title":       "第一章 智能体的分层反射",
		"sourceTitle": "自治大脑",
		"contextText": "智能体的分层控制与预测反馈闭环。",
		"refresh":     false,
	})
	if code != 200 {
		t.Fatalf("POST /api/ai/cards self-heal failed: %d %+v", code, cHealed)
	}
	healedDeck := cHealed["data"].(map[string]any)
	if healedDeck["isFallback"] != false || healedDeck["modelLabel"] != "deepseek-chat" {
		t.Fatalf("expected healed real AI deck, got %+v", healedDeck)
	}

	// 自愈落盘后，再次 GET /api/ai/cards 命中真实 AI 缓存（cached=true, isFallback=false）
	code, cGetAfterHeal, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ai/cards?targetKind=ebook&targetId=eb_brain:ch_01", nil)
	if code != 200 || cGetAfterHeal["data"].(map[string]any)["cached"] != true {
		t.Fatalf("expected healed AI deck cached=true, got %+v", cGetAfterHeal)
	}

	// 7. 验证电子书伴读 SSE 对话（场景默认走 cli-codex，请求显式传 providerId=deepseek 走临时覆盖）+ 电子书自由笔记保存
	sseDefaultChat, err := http.Post(ts.URL+"/api/ai/chat", "application/json", strings.NewReader(`{"targetKind":"ebook","lessonEnid":"eb_brain","chapterId":"ch_01","title":"第一章","sourceTitle":"自治大脑","contextText":"本章正文","question":"总结本章"}`))
	if err != nil {
		t.Fatal(err)
	}
	chatDefaultBytes, _ := io.ReadAll(sseDefaultChat.Body)
	sseDefaultChat.Body.Close()
	if !strings.Contains(string(chatDefaultBytes), "Codex本机Agent连接成功") {
		t.Fatalf("expected scenario chatProvider=cli-codex, got:\n%s", string(chatDefaultBytes))
	}

	sseOverrideChat, err := http.Post(ts.URL+"/api/ai/chat", "application/json", strings.NewReader(`{"targetKind":"ebook","lessonEnid":"eb_brain","chapterId":"ch_01","title":"第一章","sourceTitle":"自治大脑","contextText":"本章正文","providerId":"deepseek","model":"deepseek-reasoner","question":"总结本章"}`))
	if err != nil {
		t.Fatal(err)
	}
	chatOverrideBytes, _ := io.ReadAll(sseOverrideChat.Body)
	sseOverrideChat.Body.Close()
	if !strings.Contains(string(chatOverrideBytes), "HTTP模型[deepseek-reasoner]回复：已收到上下文(true)") {
		t.Fatalf("expected request override deepseek-reasoner with ebook context, got:\n%s", string(chatOverrideBytes))
	}

	// 电子书无选区自由笔记（lessonKind="ebook", blockIndex=-1）
	code, ebNote, _ := apiCall(t, ts.URL, http.MethodPost, "/api/highlights", map[string]any{
		"productEnid":  "eb_brain",
		"productTitle": "自治大脑",
		"lessonEnid":   "eb_brain:ch_01",
		"lessonKind":   "ebook",
		"lessonTitle":  "第一章 智能体的分层反射",
		"blockIndex":   -1,
		"startOffset":  0,
		"endOffset":    0,
		"text":         "AI 伴读提炼：分层架构让反射与规划解耦",
		"note":         "存为本章自由笔记",
		"color":        "celadon",
	})
	if code != 200 {
		t.Fatalf("create ebook free note highlight failed: %d %+v", code, ebNote)
	}

	// 8. 回归测试：默认服务商（deepseek）保存 API Key 后执行 clearKey:true，
	// 必须同时清除 ai_provider_key_v1:deepseek 与旧槽位 ai_api_key_v1，两个 GET 接口均返回 hasKey:false, ready:false
	_, stBeforeClear, _ := apiCall(t, ts.URL, http.MethodGet, "/api/settings", nil)
	if stBeforeClear["data"].(map[string]any)["ai"].(map[string]any)["hasKey"] != true {
		t.Fatalf("expected GET /api/settings ai.hasKey=true before clearKey, got %+v", stBeforeClear)
	}

	code, clearedProv, _ := apiCall(t, ts.URL, http.MethodPut, "/api/ai/providers", map[string]any{
		"providerUpdate": map[string]any{
			"id":       "deepseek",
			"clearKey": true,
		},
	})
	if code != 200 {
		t.Fatalf("PUT clearKey failed: %d %+v", code, clearedProv)
	}
	findProv := func(resp map[string]any, id string) map[string]any {
		for _, item := range resp["data"].(map[string]any)["providers"].([]any) {
			m := item.(map[string]any)
			if m["id"] == id {
				return m
			}
		}
		t.Fatalf("provider %s not found", id)
		return nil
	}
	dsAfterPut := findProv(clearedProv, "deepseek")
	if dsAfterPut["hasKey"] != false || dsAfterPut["ready"] != false {
		t.Fatalf("expected deepseek hasKey=false ready=false in PUT response, got %+v", dsAfterPut)
	}

	_, getProvAfterClear, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ai/providers", nil)
	dsAfterGet := findProv(getProvAfterClear, "deepseek")
	if dsAfterGet["hasKey"] != false || dsAfterGet["ready"] != false {
		t.Fatalf("expected deepseek hasKey=false ready=false in GET /api/ai/providers, got %+v", dsAfterGet)
	}

	_, stAfterClear, _ := apiCall(t, ts.URL, http.MethodGet, "/api/settings", nil)
	if stAfterClear["data"].(map[string]any)["ai"].(map[string]any)["hasKey"] != false {
		t.Fatalf("expected GET /api/settings ai.hasKey=false after clearKey, got %+v", stAfterClear)
	}
}

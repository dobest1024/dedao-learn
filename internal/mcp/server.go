// Package mcp 实现内嵌于本机回环地址（127.0.0.1）的只读知识大脑 MCP Server
// （Model Context Protocol 2025-03-26 JSON-RPC 2.0 Streamable HTTP）。
package mcp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/brain"
	"dedao-learn/internal/db"
)

const (
	// DefaultAddr 默认监听地址（端口被占用时自动回退系统随机端口）。
	DefaultAddr = "127.0.0.1:41937"
	// ProtocolVersion MCP 协议版本。
	ProtocolVersion = "2025-03-26"
	tokenFileName   = "mcp_token"
	settingEnabled  = "mcp_enabled_v1"
)

// ToolSchema MCP 工具元数据描述。
type ToolSchema struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// StatusResponse GET /api/mcp/status 返回结构（token 默认脱敏）。
type StatusResponse struct {
	Enabled     bool         `json:"enabled"`
	Running     bool         `json:"running"`
	EndpointURL string       `json:"endpointUrl"`
	TokenMasked string       `json:"tokenMasked"`
	HasToken    bool         `json:"hasToken"`
	Tools       []ToolSchema `json:"tools"`
}

// Server 内嵌 Loopback MCP 服务器。
type Server struct {
	dataDir       string
	db            *db.DB
	preferredAddr string
	// AccountGuard 可选的账号投影守卫（如 Server 的 accountMu.RLock + updateLibraryAccount）。
	AccountGuard func(func() error) error

	mu          sync.RWMutex
	token       string
	enabled     bool
	running     bool
	endpointURL string
	listener    net.Listener
	httpServer  *http.Server
	closed      bool
}

// New 创建并加载/生成持久化 Bearer Token；若 preferredAddr 为空则使用 DefaultAddr。
func New(dataDir string, database *db.DB, preferredAddr string) (*Server, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("dataDir is required")
	}
	if database == nil {
		return nil, errors.New("db is required")
	}
	if strings.TrimSpace(preferredAddr) == "" {
		preferredAddr = DefaultAddr
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	tok, err := loadOrCreateToken(dataDir)
	if err != nil {
		return nil, err
	}
	enabled := true
	if raw, err := database.GetSetting(settingEnabled); err == nil && strings.TrimSpace(raw) != "" {
		enabled = raw != "0" && strings.ToLower(strings.TrimSpace(raw)) != "false"
	}
	return &Server{
		dataDir:       dataDir,
		db:            database,
		preferredAddr: preferredAddr,
		token:         tok,
		enabled:       enabled,
	}, nil
}

// Start 若已启用则启动本机回环 MCP HTTP 服务。
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.enabled || s.running {
		return nil
	}
	return s.startLocked()
}

func (s *Server) startLocked() error {
	ln, err := net.Listen("tcp", s.preferredAddr)
	if err != nil {
		// 端口被占用时回退系统随机回环端口
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
	}
	addr := ln.Addr().String()
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", s.handleMCP)
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.listener = ln
	s.httpServer = srv
	s.endpointURL = "http://" + addr + "/mcp"
	s.running = true

	go func(server *http.Server, l net.Listener) {
		_ = server.Serve(l)
	}(srv, ln)
	return nil
}

func (s *Server) detachServerLocked() (*http.Server, net.Listener) {
	srv := s.httpServer
	ln := s.listener
	s.httpServer = nil
	s.listener = nil
	s.running = false
	s.endpointURL = ""
	return srv, ln
}

func shutdownMCPServer(srv *http.Server, ln net.Listener) {
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	} else if ln != nil {
		_ = ln.Close()
	}
}

// Close 干净关闭 MCP listener，保证零 goroutine 泄漏。
func (s *Server) Close() error {
	s.mu.Lock()
	s.closed = true
	srv, ln := s.detachServerLocked()
	s.mu.Unlock()
	shutdownMCPServer(srv, ln)
	return nil
}

// Toggle 切换 MCP 启停状态并持久化设置。
func (s *Server) Toggle(enabled bool) (StatusResponse, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return StatusResponse{}, errors.New("mcp server already closed")
	}
	s.enabled = enabled
	val := "0"
	if enabled {
		val = "1"
	}
	_ = s.db.SetSetting(settingEnabled, val)
	var err error
	var stopSrv *http.Server
	var stopLn net.Listener
	if enabled && !s.running {
		err = s.startLocked()
	} else if !enabled && s.running {
		stopSrv, stopLn = s.detachServerLocked()
	}
	s.mu.Unlock()
	shutdownMCPServer(stopSrv, stopLn)
	if err != nil {
		return s.Status(), err
	}
	return s.Status(), nil
}

// RotateToken 轮换 Bearer Token 并写入 0600 持久化文件。
func (s *Server) RotateToken() (StatusResponse, error) {
	tok, err := generateToken()
	if err != nil {
		return StatusResponse{}, err
	}
	if err := writeTokenFile(s.dataDir, tok); err != nil {
		return StatusResponse{}, err
	}
	s.mu.Lock()
	s.token = tok
	s.mu.Unlock()
	return s.Status(), nil
}

// RevealToken 仅供用户在设置页主动点击复制时读取一次完整 Token。
func (s *Server) RevealToken() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.token
}

// Status 返回当前 MCP 运行状态与脱敏 Token。
func (s *Server) Status() StatusResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return StatusResponse{
		Enabled:     s.enabled,
		Running:     s.running,
		EndpointURL: s.endpointURL,
		TokenMasked: maskToken(s.token),
		HasToken:    s.token != "",
		Tools:       ToolsSchema(),
	}
}

func maskToken(tok string) string {
	if len(tok) <= 8 {
		if tok == "" {
			return ""
		}
		return "••••"
	}
	return tok[:4] + "••••••••" + tok[len(tok)-4:]
}

func generateToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func writeTokenFile(dataDir, tok string) error {
	p := filepath.Join(dataDir, tokenFileName)
	return os.WriteFile(p, []byte(tok+"\n"), 0o600)
}

func loadOrCreateToken(dataDir string) (string, error) {
	p := filepath.Join(dataDir, tokenFileName)
	if raw, err := os.ReadFile(p); err == nil {
		if tok := strings.TrimSpace(string(raw)); len(tok) >= 16 {
			return tok, nil
		}
	}
	tok, err := generateToken()
	if err != nil {
		return "", err
	}
	if err := writeTokenFile(dataDir, tok); err != nil {
		return "", err
	}
	return tok, nil
}

// ToolsSchema 返回 8 个只读知识检索 MCP 工具定义。
func ToolsSchema() []ToolSchema {
	return []ToolSchema{
		{
			Name:        "search_library",
			Description: "跨课程、听书、电子书、划线与官方划重点进行本地双语混合检索（只读）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "中文或英文检索关键词/问题"},
					"limit": map[string]any{"type": "integer", "default": 12, "description": "返回条数上限（1-50）"},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "get_lesson",
			Description: "读取本地已缓存单讲的完整文稿、元信息与划重点（只读）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind": map[string]any{"type": "string", "description": "course | odob"},
					"enid": map[string]any{"type": "string", "description": "单讲 enid 或听书 alias_id"},
				},
				"required": []string{"enid"},
			},
		},
		{
			Name:        "list_highlights",
			Description: "查询本地保存的划线、个人笔记与关联行动项（只读）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":        map[string]any{"type": "string", "description": "可选关键词过滤"},
					"product_enid": map[string]any{"type": "string", "description": "可选课程/书籍 enid 过滤"},
					"limit":        map[string]any{"type": "integer", "default": 20, "description": "返回条数上限"},
				},
			},
		},
		{
			Name:        "get_connections",
			Description: "查找与某段思考、草稿或问题最相关的历史跨课程旧知（无感知识关联，只读）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text":  map[string]any{"type": "string", "description": "思考片段、问题或主题描述"},
					"limit": map[string]any{"type": "integer", "default": 8, "description": "返回关联条数上限"},
				},
				"required": []string{"text"},
			},
		},
		{
			Name:        "list_topics",
			Description: "列出用户的专题研究本（标题、描述、资料数、对话数与认知活文档摘要，只读）。",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "get_topic",
			Description: "读取单个专题研究本：完整认知活文档、资料篮清单与近期研究对话（只读）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "专题 id（来自 list_topics）"},
				},
				"required": []string{"id"},
			},
		},
		{
			Name:        "list_mental_models",
			Description: "查询用户个人思维模型库（定义、适用边界、常见误区、实战案例与来源课程，只读）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "可选关键词过滤"},
				},
			},
		},
		{
			Name:        "get_reading_memory",
			Description: "读取用户的个人阅读记忆（MEMORY.md）与学习统计概览（只读）。",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

func (s *Server) checkBearerAuth(r *http.Request) bool {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(auth, "Bearer ") {
		return false
	}
	got := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	s.mu.RLock()
	want := s.token
	s.mu.RUnlock()
	if want == "" || len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if !s.checkBearerAuth(r) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"error":   map[string]any{"code": -32001, "message": "Unauthorized: invalid Bearer token"},
		})
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"error":   map[string]any{"code": -32600, "message": "Method not allowed, use POST"},
		})
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeRPC(w, map[string]any{
			"jsonrpc": "2.0",
			"id":      nil,
			"error":   map[string]any{"code": -32700, "message": "Parse error"},
		})
		return
	}

	resp := s.HandleJSONRPC(req)
	writeRPC(w, resp)
}

func writeRPC(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}

// HandleJSONRPC 处理单条 MCP JSON-RPC 2.0 请求。
func (s *Server) HandleJSONRPC(req rpcRequest) map[string]any {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"protocolVersion": ProtocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
				"serverInfo":      map[string]any{"name": "dedaosip-mcp", "version": "0.1.0"},
			},
		}
	case "notifications/initialized", "ping":
		return map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  map[string]any{},
		}
	case "tools/list":
		return map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  map[string]any{"tools": ToolsSchema()},
		}
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if len(req.Params) > 0 {
			_ = json.Unmarshal(req.Params, &params)
		}
		if params.Arguments == nil {
			params.Arguments = map[string]any{}
		}
		data, err := s.executeTool(params.Name, params.Arguments)
		if err != nil {
			return map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": "Error: " + err.Error()}},
					"isError": true,
				},
			}
		}
		pretty, _ := json.MarshalIndent(data, "", "  ")
		return map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"content": []map[string]any{{"type": "text", "text": string(pretty)}},
				"isError": false,
			},
		}
	default:
		return map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error":   map[string]any{"code": -32601, "message": "Method not found: " + req.Method},
		}
	}
}

func (s *Server) executeTool(name string, args map[string]any) (any, error) {
	if s.AccountGuard != nil {
		var out any
		err := s.AccountGuard(func() error {
			var innerErr error
			out, innerErr = s.executeToolInner(name, args)
			return innerErr
		})
		return out, err
	}
	return s.executeToolInner(name, args)
}

func (s *Server) executeToolInner(name string, args map[string]any) (any, error) {
	switch name {
	case "search_library":
		q := argString(args, "query")
		if q == "" {
			return nil, errors.New("query is required")
		}
		limit := argInt(args, "limit", 12)
		hits, err := brain.SearchLibrary(s.db, q, limit)
		if err != nil {
			return nil, err
		}
		return map[string]any{"query": q, "count": len(hits), "hits": hits}, nil

	case "get_lesson":
		kind := argString(args, "kind")
		enid := argString(args, "enid")
		if enid == "" {
			return nil, errors.New("enid is required")
		}
		var art db.ArticleRow
		var err error
		if kind == "odob" {
			art, err = s.db.GetOdobArticle(enid)
		} else {
			if kind == "" {
				kind = "course"
			}
			art, err = s.db.GetArticle(kind, enid)
			if errors.Is(err, db.ErrNotFound) {
				art, err = s.db.GetOdobArticle(enid)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("lesson not found in local cache: %s", enid)
		}
		var prodTitle, author string
		if art.ProductEnid != "" {
			if p, err := s.db.GetProduct(art.ProductEnid); err == nil {
				prodTitle = p.Title
				author = p.Author
			}
		}
		hls, _, _ := s.db.ListHighlights(db.HighlightFilter{Lesson: art.Enid, Limit: 50})
		return map[string]any{
			"kind":         art.Kind,
			"enid":         art.Enid,
			"productEnid":  art.ProductEnid,
			"productTitle": prodTitle,
			"title":        art.Title,
			"author":       author,
			"summary":      art.Summary,
			"plainText":    art.PlainText,
			"highlights":   hls,
		}, nil

	case "list_highlights":
		q := argString(args, "query")
		prodEnid := argString(args, "product_enid")
		limit := argInt(args, "limit", 20)
		hls, total, err := s.db.ListHighlights(db.HighlightFilter{
			Q:       q,
			Product: prodEnid,
			Limit:   limit,
		})
		if err != nil {
			return nil, err
		}
		actions, _ := s.db.ListActionItems("all", prodEnid)
		if len(actions) > limit {
			actions = actions[:limit]
		}
		return map[string]any{
			"total":       total,
			"count":       len(hls),
			"highlights":  hls,
			"actionItems": actions,
		}, nil

	case "get_connections":
		text := argString(args, "text")
		if text == "" {
			return nil, errors.New("text is required")
		}
		limit := argInt(args, "limit", 8)
		conns, err := brain.FindConnections(s.db, "", "", text, limit)
		if err != nil {
			return nil, err
		}
		return map[string]any{"count": len(conns), "connections": conns}, nil

	case "get_reading_memory":
		mem, err := ai.ReadMemory(s.dataDir)
		if err != nil {
			return nil, err
		}
		stats, _ := s.db.Stats()
		openActions, _ := s.db.ListActionItems("open", "")
		return map[string]any{
			"memory":          mem.Content,
			"memoryUpdatedAt": mem.UpdatedAt,
			"stats": map[string]any{
				"totalSeconds":    stats.TotalSeconds,
				"todaySeconds":    stats.TodaySeconds,
				"streakDays":      stats.StreakDays,
				"activeDays":      stats.ActiveDays,
				"lessonsRead":     stats.LessonsRead,
				"highlightCount":  stats.HighlightCount,
				"openActionCount": len(openActions),
			},
		}, nil

	case "list_topics":
		topics, err := s.db.ListStudyTopics()
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(topics))
		for _, t := range topics {
			out = append(out, map[string]any{
				"id": t.ID, "title": t.Title, "description": t.Description,
				"sourceCount": t.SourceCount, "threadCount": t.ThreadCount,
				"livingDocPreview": truncateRunes(t.LivingDoc, 300), "updatedAt": t.UpdatedAt,
			})
		}
		return map[string]any{"count": len(out), "topics": out}, nil

	case "get_topic":
		id := argString(args, "id")
		if id == "" {
			return nil, errors.New("id is required")
		}
		t, err := s.db.GetStudyTopic(id)
		if err != nil {
			return nil, fmt.Errorf("topic not found: %s", id)
		}
		sources, _ := s.db.ListStudyTopicSources(id)
		threads, _ := s.db.ListAIThreads("topic", id, 5)
		convs := make([]map[string]any, 0, len(threads))
		for _, th := range threads {
			msgs := th.Messages
			if len(msgs) > 8 {
				msgs = msgs[len(msgs)-8:]
			}
			convs = append(convs, map[string]any{"id": th.ID, "title": th.Title, "updatedAt": th.UpdatedAt, "messages": msgs})
		}
		return map[string]any{"topic": t, "sources": sources, "threads": convs}, nil

	case "list_mental_models":
		models, err := s.db.ListMentalModels(argString(args, "query"), "")
		if err != nil {
			return nil, err
		}
		return map[string]any{"count": len(models), "models": models}, nil

	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}

func argString(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprintf("%v", v))
}

func argInt(args map[string]any, key string, def int) int {
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	switch n := v.(type) {
	case float64:
		if int(n) > 0 {
			return int(n)
		}
	case int:
		if n > 0 {
			return n
		}
	}
	return def
}

func truncateRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

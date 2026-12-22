package server

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	cloudsync "dedao-learn/internal/sync"
)

var (
	serverSyncEnginesMu sync.Mutex
	serverSyncEngines   = map[*Server]*cloudsync.Engine{}
)

func (s *Server) cloudSyncEngine() *cloudsync.Engine {
	serverSyncEnginesMu.Lock()
	defer serverSyncEnginesMu.Unlock()
	if eng, ok := serverSyncEngines[s]; ok {
		return eng
	}
	eng := cloudsync.NewEngine(s.cfg.DataDir, s.db)
	serverSyncEngines[s] = eng
	return eng
}

// registerSyncRoutes 注册全站零服务器多端云同步 HTTP 路由。
func (s *Server) registerSyncRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sync/config", s.handleGetSyncConfig)
	mux.HandleFunc("PUT /api/sync/config", s.handlePutSyncConfig)
	mux.HandleFunc("POST /api/sync/test", s.handleTestSync)
	mux.HandleFunc("POST /api/sync/run", s.handleRunSync)
	mux.HandleFunc("GET /api/sync/status", s.handleGetSyncStatus)
}

func (s *Server) handleGetSyncConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := s.cloudSyncEngine().LoadConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取同步配置失败")
		return
	}
	writeOK(w, cfg.Public())
}

func (s *Server) handlePutSyncConfig(w http.ResponseWriter, r *http.Request) {
	var req cloudsync.ConfigUpdateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的同步配置参数")
		return
	}
	cfg, err := s.cloudSyncEngine().UpdateConfig(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, cfg.Public())
}

func (s *Server) handleTestSync(w http.ResponseWriter, r *http.Request) {
	var override cloudsync.ConfigUpdateRequest
	var overridePtr *cloudsync.ConfigUpdateRequest
	if r.Body != nil {
		if err := decodeJSON(r, &override); err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", "无效的连通性测试参数")
			return
		}
		if hasSyncOverride(override) {
			overridePtr = &override
		}
	}

	start := time.Now()
	eng := s.cloudSyncEngine()
	if err := eng.TestConnection(r.Context(), overridePtr); err != nil {
		switch {
		case errors.Is(err, cloudsync.ErrNotConfigured), errors.Is(err, cloudsync.ErrInvalidPath):
			writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		case errors.Is(err, cloudsync.ErrUnauthorized):
			writeErr(w, http.StatusBadGateway, "upstream", "WebDAV 认证失败，请检查用户名与应用密码")
		default:
			writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		}
		return
	}

	mode := ""
	if cfg, err := eng.LoadConfig(); err == nil {
		mode = cfg.Mode
	}
	if overridePtr != nil && overridePtr.Mode != nil && strings.TrimSpace(*overridePtr.Mode) != "" {
		mode = strings.ToLower(strings.TrimSpace(*overridePtr.Mode))
	}
	writeOK(w, map[string]any{
		"ok":        true,
		"mode":      mode,
		"message":   "同步目标连通正常",
		"latencyMs": time.Since(start).Milliseconds(),
	})
}

func (s *Server) handleRunSync(w http.ResponseWriter, r *http.Request) {
	var expectedUID string
	if err := s.withAccountReadLock(func() error {
		expectedUID = s.activeUID()
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "恢复当前账号书房失败")
		return
	}
	res, err := s.cloudSyncEngine().RunWithOptions(r.Context(), cloudsync.RunOptions{
		WithReadLock: func(fn func() error) error {
			err := s.withAccountWriteCheck(expectedUID, fn)
			if errors.Is(err, errAccountChanged) {
				return cloudsync.ErrAccountChanged
			}
			return err
		},
		WithWriteLock: func(fn func() error) error {
			err := s.withAccountWriteCheck(expectedUID, fn)
			if errors.Is(err, errAccountChanged) {
				return cloudsync.ErrAccountChanged
			}
			return err
		},
	})
	if err != nil {
		switch {
		case errors.Is(err, cloudsync.ErrAccountChanged):
			writeErr(w, http.StatusConflict, "account_changed", "账号已切换，同步已中止")
		case errors.Is(err, cloudsync.ErrNotConfigured):
			writeErr(w, http.StatusBadRequest, "bad_request", "请先启用并配置云同步目标")
		case errors.Is(err, cloudsync.ErrAlreadyRunning):
			writeErr(w, http.StatusConflict, "conflict", "同步任务正在执行中，请稍候")
		case errors.Is(err, cloudsync.ErrUnauthorized):
			writeErr(w, http.StatusBadGateway, "upstream", "WebDAV 认证失败，请检查用户名与应用密码")
		default:
			writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		}
		return
	}
	writeOK(w, res)
}

func (s *Server) handleGetSyncStatus(w http.ResponseWriter, _ *http.Request) {
	writeOK(w, s.cloudSyncEngine().Status())
}

func hasSyncOverride(req cloudsync.ConfigUpdateRequest) bool {
	return req.Enabled != nil ||
		req.Mode != nil ||
		req.LocalFolder != nil ||
		req.LocalFolderPath != nil ||
		req.WebDAVURL != nil ||
		req.WebDAVBasePath != nil ||
		req.WebDAVUser != nil ||
		req.WebDAVUsername != nil ||
		req.WebDAVPassword != nil ||
		req.ClearPassword ||
		req.AutoSync != nil ||
		req.IntervalMinutes != nil ||
		req.AutoSyncIntervalMin != nil ||
		len(req.Domains) > 0
}

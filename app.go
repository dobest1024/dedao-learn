package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"dedao-learn/frontend"
	"dedao-learn/internal/config"
	"dedao-learn/internal/server"
)

// App 绑定到 Wails 前端（window.go.main.App），在 127.0.0.1 随机端口托管同一套 HTTP/SSE 服务。
type App struct {
	ctx     context.Context
	srv     *server.Server
	httpSrv *http.Server
	apiBase string
}

// NewApp 初始化本地数据库、得到客户端适配器并在 127.0.0.1 随机端口立即启动 Loopback 服务。
func NewApp() (*App, error) {
	dataDir := config.DataDir()
	backend, err := server.NewDedaoBackend(dataDir)
	if err != nil {
		return nil, fmt.Errorf("open session: %w", err)
	}
	srv, err := server.New(server.Config{
		DataDir:  dataDir,
		StaticFS: frontend.DistFS(),
		Backend:  backend,
	})
	if err != nil {
		return nil, fmt.Errorf("init server: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = srv.Close()
		return nil, fmt.Errorf("listen loopback: %w", err)
	}
	httpSrv := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 15 * time.Second,
	}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Printf("loopback server stopped: %v\n", err)
		}
	}()
	return &App{
		srv:     srv,
		httpSrv: httpSrv,
		apiBase: "http://" + ln.Addr().String(),
	}, nil
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) shutdown(_ context.Context) {
	if a.httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = a.httpSrv.Shutdown(ctx)
		cancel()
	}
	if a.srv != nil {
		_ = a.srv.Close()
	}
}

// APIBase 返回内嵌本地 HTTP 服务的根地址（例如 "http://127.0.0.1:54321"），供前端请求与流式播放使用。
func (a *App) APIBase() string {
	return a.apiBase
}

// Handler 返回底层 HTTP 处理器（兼作 Wails AssetServer 的兜底 Handler）。
func (a *App) Handler() http.Handler {
	return a.srv
}

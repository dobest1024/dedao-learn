package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"dedao-learn/frontend"
	"dedao-learn/internal/config"
	"dedao-learn/internal/server"
)

// App 注册为 Wails v3 Service（main.App），在 127.0.0.1 随机端口托管同一套 HTTP/SSE 服务。
// 采用懒启动（ServiceStartup / APIBase / Handler 触发），避免绑定生成阶段触碰本地数据目录。
type App struct {
	stateMu    sync.RWMutex
	ctx        context.Context
	wailsApp   *application.App
	mainWindow *application.WebviewWindow
	initOnce   sync.Once
	initErr    error
	srv        *server.Server
	httpSrv    *http.Server
	apiBase    string
	readMu     sync.Mutex
	readCancel context.CancelFunc
}

// NewApp 创建桌面应用宿主实例。
func NewApp() *App {
	return &App{}
}

// SetApplication 保存 Wails v3 应用与主窗口引用，供原生对话框等能力使用。
func (a *App) SetApplication(wailsApp *application.App, win *application.WebviewWindow) {
	a.stateMu.Lock()
	a.wailsApp = wailsApp
	a.mainWindow = win
	a.stateMu.Unlock()
}

func (a *App) getCtx() context.Context {
	a.stateMu.RLock()
	ctx := a.ctx
	a.stateMu.RUnlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func (a *App) getApp() *application.App {
	a.stateMu.RLock()
	wailsApp := a.wailsApp
	a.stateMu.RUnlock()
	return wailsApp
}

func (a *App) getWindow() *application.WebviewWindow {
	a.stateMu.RLock()
	win := a.mainWindow
	a.stateMu.RUnlock()
	return win
}

func (a *App) ensureStarted() error {
	a.initOnce.Do(func() {
		dataDir := config.DataDir()
		backend, err := server.NewDedaoBackend(dataDir)
		if err != nil {
			a.initErr = fmt.Errorf("open session: %w", err)
			return
		}
		srv, err := server.New(server.Config{
			DataDir:  dataDir,
			StaticFS: frontend.DistFS(),
			Backend:  backend,
		})
		if err != nil {
			a.initErr = fmt.Errorf("init server: %w", err)
			return
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			_ = srv.Close()
			a.initErr = fmt.Errorf("listen loopback: %w", err)
			return
		}
		httpSrv := &http.Server{
			Handler:           srv,
			ReadHeaderTimeout: 15 * time.Second,
		}
		go func() {
			if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("loopback server stopped: %v", err)
			}
		}()
		a.srv = srv
		a.httpSrv = httpSrv
		a.apiBase = "http://" + ln.Addr().String()
	})
	return a.initErr
}

// ServiceStartup 在 Wails v3 应用启动时记录生命周期上下文并启动内嵌 HTTP 服务。
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.stateMu.Lock()
	a.ctx = ctx
	a.stateMu.Unlock()
	if err := a.ensureStarted(); err != nil {
		log.Printf("启动内嵌服务失败: %v", err)
		return err
	}
	return nil
}

// ServiceShutdown 在 Wails v3 应用退出时取消朗读任务并优雅关闭内嵌 HTTP 服务。
func (a *App) ServiceShutdown() error {
	a.CancelRead()
	if a.httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = a.httpSrv.Shutdown(ctx)
		cancel()
	}
	if a.srv != nil {
		_ = a.srv.Close()
	}
	return nil
}

// APIBase 返回内嵌本地 HTTP 服务的根地址（例如 "http://127.0.0.1:54321"），供前端请求与流式播放使用。
func (a *App) APIBase() string {
	_ = a.ensureStarted()
	return a.apiBase
}

// Handler 返回底层 HTTP 处理器（兼作 Wails AssetServer 的兜底 Handler）。
func (a *App) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := a.ensureStarted(); err != nil || a.srv == nil {
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		a.srv.ServeHTTP(w, r)
	})
}

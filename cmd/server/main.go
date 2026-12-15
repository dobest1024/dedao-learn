// Command server 是细品得到的独立本地 Web 服务入口（内嵌 frontend/dist，-dev 时仅提供 API）。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"dedao-learn/frontend"
	"dedao-learn/internal/config"
	"dedao-learn/internal/server"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:5280", "本地监听地址（仅允许 127.0.0.1 / localhost）")
	dev := flag.Bool("dev", false, "开发模式（不托管内嵌前端，仅提供 /api）")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		log.Fatalf("无效的监听地址 %q: %v", *addr, err)
	}
	lh := strings.ToLower(strings.TrimSpace(host))
	if lh != "127.0.0.1" && lh != "localhost" {
		log.Fatalf("安全限制：仅允许绑定 127.0.0.1 或 localhost，拒绝 %q", *addr)
	}

	dataDir := config.DataDir()
	backend, err := server.NewDedaoBackend(dataDir)
	if err != nil {
		log.Fatalf("初始化会话存储失败: %v", err)
	}

	var staticFS fs.FS
	if !*dev {
		staticFS = frontend.DistFS()
	}

	srv, err := server.New(server.Config{
		DataDir:  dataDir,
		Dev:      *dev,
		StaticFS: staticFS,
		Backend:  backend,
	})
	if err != nil {
		log.Fatalf("启动细品得到服务失败: %v", err)
	}
	defer srv.Close()

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("监听 %s 失败: %v", *addr, err)
	}
	httpSrv := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 15 * time.Second,
	}

	mode := "web"
	if *dev {
		mode = "dev-api"
	}
	fmt.Printf("细品得到本地服务已启动 (%s): http://%s  [data=%s]\n", mode, ln.Addr().String(), dataDir)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}()

	if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("HTTP 服务异常退出: %v", err)
	}
}

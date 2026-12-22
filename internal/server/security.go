package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func splitHost(hostport string) string {
	hostport = strings.TrimSpace(hostport)
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return strings.ToLower(h)
	}
	return strings.ToLower(hostport)
}

func isAllowedHost(hostport string) bool {
	h := splitHost(hostport)
	return h == "127.0.0.1" || h == "localhost"
}

func isAllowedOrigin(origin, reqHost string, devMode bool) bool {
	if origin == "" {
		return true
	}
	if origin == "wails://wails" || origin == "wails://localhost" {
		return true
	}
	if origin == "http://"+reqHost {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if h == "wails.localhost" && (u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "wails") {
		return true
	}
	if devMode && u.Scheme == "http" {
		if h == "127.0.0.1" || h == "localhost" {
			return true
		}
	}
	return false
}

func (s *Server) withSecurity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAllowedHost(r.Host) {
			writeErr(w, http.StatusForbidden, "bad_request", "非法 Host 请求")
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if !isAllowedOrigin(origin, r.Host, s.cfg.Dev) {
				writeErr(w, http.StatusForbidden, "bad_request", "非法 Origin 请求")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Range")
			w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Content-Disposition")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

func isBlockedIP(ip net.IP, allowLoopback bool) bool {
	if ip == nil {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	if addr.IsLoopback() {
		return !allowLoopback
	}
	if addr.IsPrivate() ||
		addr.IsUnspecified() ||
		addr.IsMulticast() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		cgnatPrefix.Contains(addr) {
		return true
	}
	// 0.0.0.0/8 "this network"
	if addr.Is4() && addr.As4()[0] == 0 {
		return true
	}
	return false
}

// ValidateExternalURL 校验代理/下载目标 URL：仅允许 http/https 且禁止内网/本机/元数据地址（防 SSRF）。
func ValidateExternalURL(raw string, allowLoopback bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("缺少目标 URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("无效的 URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, errors.New("仅允许 http/https 协议")
	}
	if u.User != nil {
		return nil, errors.New("禁止携带认证信息的 URL")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return nil, errors.New("URL 缺少主机名")
	}
	if !allowLoopback && (host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local")) {
		return nil, errors.New("禁止访问本地或内网主机")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip, allowLoopback) {
			return nil, errors.New("禁止访问内网或保留地址")
		}
	}
	return u, nil
}

func newSafeProxyClient(allowLoopback bool) *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		Proxy:               nil, // 忽略环境代理以防绕过内网检测
		MaxIdleConns:        64,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if !allowLoopback {
				lh := strings.ToLower(host)
				if lh == "localhost" || strings.HasSuffix(lh, ".localhost") || strings.HasSuffix(lh, ".local") {
					return nil, errors.New("禁止连接本地主机")
				}
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, errors.New("无法解析目标主机")
			}
			for _, ipAddr := range ips {
				if isBlockedIP(ipAddr.IP, allowLoopback) {
					return nil, fmt.Errorf("拒绝连接内网或保留地址")
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
	return &http.Client{
		Transport: tr,
		Timeout:   2 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 6 {
				return errors.New("重定向次数过多")
			}
			_, err := ValidateExternalURL(req.URL.String(), allowLoopback)
			return err
		},
	}
}

func isWithinDir(baseDir, target string) bool {
	rel, err := filepath.Rel(baseDir, target)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// validateRevealPath 严格校验待定位文件位于数据目录内且存在（防路径穿越与软链逃逸）。
func validateRevealPath(dataDir, target string) (string, error) {
	target = strings.TrimSpace(target)
	if target == "" || strings.ContainsRune(target, 0) {
		return "", errors.New("无效的文件路径")
	}
	absBase, err := filepath.Abs(dataDir)
	if err != nil {
		return "", errors.New("无法解析数据目录")
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", errors.New("无效的文件路径")
	}
	if !isWithinDir(absBase, absTarget) {
		return "", errors.New("仅允许定位数据目录内的文件")
	}
	if _, err := os.Stat(absTarget); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", os.ErrNotExist
		}
		return "", errors.New("无法访问目标文件")
	}
	realBase, err := filepath.EvalSymlinks(absBase)
	if err != nil {
		return "", errors.New("无法解析数据目录真实路径")
	}
	realTarget, err := filepath.EvalSymlinks(absTarget)
	if err != nil {
		return "", errors.New("无法解析目标文件真实路径")
	}
	if !isWithinDir(realBase, realTarget) {
		return "", errors.New("禁止通过符号链接访问数据目录外的文件")
	}
	return realTarget, nil
}

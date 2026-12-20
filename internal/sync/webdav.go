package sync

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	gosync "sync"
	"time"
)

const (
	defaultWebDAVBasePath = "_dedaosip/sync"
	defaultWebDAVTimeout  = 30 * time.Second
	maxWebDAVResponseSize = 64 << 20 // 64 MiB safety cap
	propfindBodyXML       = `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getetag/><d:getlastmodified/></d:prop></d:propfind>`
)

// WebDAVConfig RFC 4918 WebDAV 传输后端配置。
type WebDAVConfig struct {
	Endpoint string        // 例如 https://dav.jianguoyun.com/dav/
	BasePath string        // 相对子目录，默认 _dedaosip/sync
	Username string        // Basic Auth 用户名
	Password string        // Basic Auth 密码/应用密码（严禁在日志或错误中回显）
	Timeout  time.Duration // 单次请求超时（默认 30s）
	Client   *http.Client  // 可选自定义 HTTP 客户端（测试用）
}

// WebDAVTransport 纯 Go net/http 实现的 RFC 4918 WebDAV 同步传输后端。
type WebDAVTransport struct {
	endpoint    *url.URL
	baseParts   []string
	username    string
	password    string
	basicToken  string
	client      *http.Client
	ensuredMu   gosync.Mutex
	ensuredDirs map[string]bool
}

// NewWebDAVTransport 校验配置并创建 WebDAV 传输后端。
func NewWebDAVTransport(cfg WebDAVConfig) (*WebDAVTransport, error) {
	rawURL := strings.TrimSpace(cfg.Endpoint)
	if rawURL == "" {
		return nil, errors.New("请填写 WebDAV 服务器地址")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, errors.New("WebDAV 服务器地址格式无效")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, errors.New("WebDAV 地址仅支持 http 或 https 协议")
	}
	if strings.TrimSpace(u.Host) == "" {
		return nil, errors.New("WebDAV 地址缺少主机名")
	}
	if u.User != nil {
		return nil, errors.New("请勿在 WebDAV URL 中嵌入账号密码，请使用专用用户名和密码字段")
	}
	// 规范化端点 URL，去除 query/fragment 与多余尾斜杠
	u.RawQuery = ""
	u.Fragment = ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""

	basePath := strings.Trim(strings.TrimSpace(cfg.BasePath), "/")
	if basePath == "" {
		basePath = defaultWebDAVBasePath
	}
	normBase, err := NormalizeRelPath(basePath)
	if err != nil {
		return nil, fmt.Errorf("WebDAV 同步子目录非法：%w", err)
	}
	baseParts := strings.Split(normBase, "/")

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultWebDAVTimeout
	}

	client := cfg.Client
	if client == nil {
		transport := &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   15 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			MaxIdleConns:          16,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 2 * time.Second,
			TLSClientConfig: &tls.Config{
				MinVersion:         tls.VersionTLS12,
				InsecureSkipVerify: false,
			},
		}
		origOrigin := strings.ToLower(u.Scheme + "://" + u.Host)
		client = &http.Client{
			Transport: transport,
			Timeout:   timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("WebDAV 重定向次数过多")
				}
				// 跨源重定向时绝不透传 Basic Auth 凭据
				nextOrigin := strings.ToLower(req.URL.Scheme + "://" + req.URL.Host)
				if nextOrigin != origOrigin {
					req.Header.Del("Authorization")
				}
				return nil
			},
		}
	}

	var basicToken string
	if cfg.Username != "" || cfg.Password != "" {
		basicToken = base64.StdEncoding.EncodeToString([]byte(cfg.Username + ":" + cfg.Password))
	}

	return &WebDAVTransport{
		endpoint:    u,
		baseParts:   baseParts,
		username:    cfg.Username,
		password:    cfg.Password,
		basicToken:  basicToken,
		client:      client,
		ensuredDirs: map[string]bool{},
	}, nil
}

// String 实现 fmt.Stringer，永不暴露凭据。
func (t *WebDAVTransport) String() string {
	return fmt.Sprintf("WebDAVTransport(endpoint=%s, base=%s)", t.endpoint.String(), strings.Join(t.baseParts, "/"))
}

func (t *WebDAVTransport) sanitizeText(s string) string {
	if s == "" {
		return s
	}
	if t.password != "" {
		s = strings.ReplaceAll(s, t.password, "[REDACTED]")
		if qe := url.QueryEscape(t.password); qe != "" && qe != t.password {
			s = strings.ReplaceAll(s, qe, "[REDACTED]")
		}
		if pe := url.PathEscape(t.password); pe != "" && pe != t.password {
			s = strings.ReplaceAll(s, pe, "[REDACTED]")
		}
	}
	if t.basicToken != "" {
		s = strings.ReplaceAll(s, t.basicToken, "[REDACTED]")
	}
	return s
}

func (t *WebDAVTransport) sanitizeErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrConflict) || errors.Is(err, ErrInvalidPath) || errors.Is(err, ErrUnauthorized) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	clean := t.sanitizeText(err.Error())
	if clean != err.Error() {
		return errors.New(clean)
	}
	return err
}

func (t *WebDAVTransport) buildURL(segments []string, trailingSlash bool) string {
	u := *t.endpoint
	var b strings.Builder
	if u.Path != "" {
		for _, seg := range strings.Split(strings.Trim(u.Path, "/"), "/") {
			if seg == "" {
				continue
			}
			b.WriteByte('/')
			b.WriteString(url.PathEscape(seg))
		}
	}
	for _, seg := range segments {
		if seg == "" {
			continue
		}
		b.WriteByte('/')
		b.WriteString(url.PathEscape(seg))
	}
	if trailingSlash || b.Len() == 0 {
		b.WriteByte('/')
	}
	rawPath := b.String()
	u.Path = rawPath
	u.RawPath = rawPath
	return u.String()
}

func (t *WebDAVTransport) newRequest(ctx context.Context, method, rawURL string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, t.sanitizeErr(err)
	}
	req.Header.Set("User-Agent", "DedaoSip-Sync/1.0")
	if t.username != "" || t.password != "" {
		req.SetBasicAuth(t.username, t.password)
	}
	return req, nil
}

func (t *WebDAVTransport) do(req *http.Request) (*http.Response, error) {
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, t.sanitizeErr(err)
	}
	return resp, nil
}

func drainAndClose(body io.ReadCloser) {
	if body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 64*1024))
	_ = body.Close()
}

func (t *WebDAVTransport) propfind(ctx context.Context, rawURL string) (int, error) {
	req, err := t.newRequest(ctx, "PROPFIND", rawURL, strings.NewReader(propfindBodyXML))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Depth", "0")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	resp, err := t.do(req)
	if err != nil {
		return 0, err
	}
	defer drainAndClose(resp.Body)
	return resp.StatusCode, nil
}

func (t *WebDAVTransport) mkcol(ctx context.Context, rawURL string) error {
	req, err := t.newRequest(ctx, "MKCOL", rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := t.do(req)
	if err != nil {
		return err
	}
	defer drainAndClose(resp.Body)
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent,
		http.StatusMethodNotAllowed, // RFC 4918 §9.3.1: collection already exists
		http.StatusMovedPermanently, http.StatusFound:
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrUnauthorized
	default:
		return fmt.Errorf("WebDAV MKCOL 失败（HTTP %d）", resp.StatusCode)
	}
}

func (t *WebDAVTransport) ensureDir(ctx context.Context, dirSegments []string, force bool) error {
	if len(dirSegments) == 0 {
		return nil
	}
	dirKey := strings.Join(dirSegments, "/")
	if !force {
		t.ensuredMu.Lock()
		ok := t.ensuredDirs[dirKey]
		t.ensuredMu.Unlock()
		if ok {
			return nil
		}
	}

	// 快速探测目标目录是否已存在
	deepURL := t.buildURL(dirSegments, true)
	status, err := t.propfind(ctx, deepURL)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusMultiStatus, http.StatusOK:
		t.ensuredMu.Lock()
		t.ensuredDirs[dirKey] = true
		t.ensuredMu.Unlock()
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrUnauthorized
	}

	// 按层级从浅到深递归 MKCOL
	for i := 1; i <= len(dirSegments); i++ {
		prefix := dirSegments[:i]
		prefixKey := strings.Join(prefix, "/")
		if !force {
			t.ensuredMu.Lock()
			already := t.ensuredDirs[prefixKey]
			t.ensuredMu.Unlock()
			if already {
				continue
			}
		}
		if err := t.mkcol(ctx, t.buildURL(prefix, true)); err != nil {
			return err
		}
		t.ensuredMu.Lock()
		t.ensuredDirs[prefixKey] = true
		t.ensuredMu.Unlock()
	}
	return nil
}

// Test 测试 WebDAV 连通性与鉴权，并确保同步根目录集合存在。
func (t *WebDAVTransport) Test(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rootURL := t.buildURL(nil, true)
	status, err := t.propfind(ctx, rootURL)
	if err != nil {
		return fmt.Errorf("无法连接 WebDAV 服务器：%w", err)
	}
	switch status {
	case http.StatusMultiStatus, http.StatusOK:
		// ok
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrUnauthorized
	default:
		return fmt.Errorf("WebDAV 端点 PROPFIND 返回异常状态（HTTP %d）", status)
	}
	if err := t.ensureDir(ctx, t.baseParts, true); err != nil {
		return err
	}
	syncStatus, err := t.propfind(ctx, t.buildURL(t.baseParts, true))
	if err != nil {
		return fmt.Errorf("校验 WebDAV 同步目录失败：%w", err)
	}
	if syncStatus != http.StatusMultiStatus && syncStatus != http.StatusOK {
		if syncStatus == http.StatusUnauthorized || syncStatus == http.StatusForbidden {
			return ErrUnauthorized
		}
		return fmt.Errorf("WebDAV 同步目录状态异常（HTTP %d）", syncStatus)
	}
	return nil
}

func (t *WebDAVTransport) targetSegments(relPath string) (fullSegs, dirSegs []string, err error) {
	norm, err := NormalizeRelPath(relPath)
	if err != nil {
		return nil, nil, err
	}
	relSegs := strings.Split(norm, "/")
	fullSegs = make([]string, 0, len(t.baseParts)+len(relSegs))
	fullSegs = append(fullSegs, t.baseParts...)
	fullSegs = append(fullSegs, relSegs...)
	dirSegs = fullSegs[:len(fullSegs)-1]
	return fullSegs, dirSegs, nil
}

// Get 下载远端文件并返回内容与 ETag（若服务端未返回 ETag 则回退到内容 SHA-256）。
func (t *WebDAVTransport) Get(ctx context.Context, relPath string) ([]byte, string, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", false, err
	}
	fullSegs, _, err := t.targetSegments(relPath)
	if err != nil {
		return nil, "", false, err
	}
	targetURL := t.buildURL(fullSegs, false)
	req, err := t.newRequest(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, "", false, err
	}
	resp, err := t.do(req)
	if err != nil {
		return nil, "", false, err
	}
	defer drainAndClose(resp.Body)

	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, "", false, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, "", false, ErrUnauthorized
	case http.StatusOK:
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxWebDAVResponseSize+1))
		if err != nil {
			return nil, "", false, t.sanitizeErr(err)
		}
		if len(data) > maxWebDAVResponseSize {
			return nil, "", false, errors.New("WebDAV 远端同步文件超出大小限制")
		}
		etag := strings.TrimSpace(resp.Header.Get("ETag"))
		if etag == "" {
			etag = SHA256Hex(data)
		}
		return data, etag, true, nil
	default:
		return nil, "", false, fmt.Errorf("WebDAV GET 失败（HTTP %d）", resp.StatusCode)
	}
}

// Put 上传文件到 WebDAV，自动递归建目录并支持 If-Match 乐观锁。
func (t *WebDAVTransport) Put(ctx context.Context, relPath string, data []byte, expectedETag string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	fullSegs, dirSegs, err := t.targetSegments(relPath)
	if err != nil {
		return "", err
	}
	if err := t.ensureDir(ctx, dirSegs, false); err != nil {
		return "", err
	}

	targetURL := t.buildURL(fullSegs, false)
	contentType := "application/octet-stream"
	if strings.EqualFold(path.Ext(relPath), ".json") {
		contentType = "application/json; charset=utf-8"
	}

	for attempt := 0; attempt < 2; attempt++ {
		req, err := t.newRequest(ctx, http.MethodPut, targetURL, bytes.NewReader(data))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", contentType)
		if expectedETag != "" {
			req.Header.Set("If-Match", expectedETag)
		}
		resp, err := t.do(req)
		if err != nil {
			return "", err
		}
		status := resp.StatusCode
		etag := strings.TrimSpace(resp.Header.Get("ETag"))
		drainAndClose(resp.Body)

		switch status {
		case http.StatusOK, http.StatusCreated, http.StatusNoContent:
			if etag == "" {
				etag = t.headETag(ctx, targetURL)
			}
			if etag == "" {
				etag = SHA256Hex(data)
			}
			return etag, nil
		case http.StatusPreconditionFailed:
			return "", ErrConflict
		case http.StatusConflict:
			// 父目录可能被外部删除，强制重建后重试一次
			if attempt == 0 {
				if err := t.ensureDir(ctx, dirSegs, true); err != nil {
					return "", err
				}
				continue
			}
			return "", fmt.Errorf("WebDAV PUT 目录冲突（HTTP %d）", status)
		case http.StatusUnauthorized, http.StatusForbidden:
			return "", ErrUnauthorized
		default:
			return "", fmt.Errorf("WebDAV PUT 失败（HTTP %d）", status)
		}
	}
	return "", errors.New("WebDAV PUT 重试失败")
}

func (t *WebDAVTransport) headETag(ctx context.Context, targetURL string) string {
	req, err := t.newRequest(ctx, http.MethodHead, targetURL, nil)
	if err != nil {
		return ""
	}
	resp, err := t.do(req)
	if err != nil {
		return ""
	}
	etag := strings.TrimSpace(resp.Header.Get("ETag"))
	drainAndClose(resp.Body)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return etag
	}
	return ""
}

// Delete 删除远端文件（404 视为幂等成功）。
func (t *WebDAVTransport) Delete(ctx context.Context, relPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fullSegs, _, err := t.targetSegments(relPath)
	if err != nil {
		return err
	}
	targetURL := t.buildURL(fullSegs, false)
	req, err := t.newRequest(ctx, http.MethodDelete, targetURL, nil)
	if err != nil {
		return err
	}
	resp, err := t.do(req)
	if err != nil {
		return err
	}
	defer drainAndClose(resp.Body)

	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent, http.StatusAccepted, http.StatusNotFound:
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrUnauthorized
	default:
		return fmt.Errorf("WebDAV DELETE 失败（HTTP %d）", resp.StatusCode)
	}
}

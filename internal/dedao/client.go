package dedao

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-resty/resty/v2"
)

const (
	defaultBaseURL     = "https://www.dedao.cn"
	defaultVolcBaseURL = "https://vod.volcengineapi.com"
	defaultUserAgent   = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	articleAppID       = "1632426125495894021"
)

type envelope struct {
	H envelopeHead    `json:"h"`
	C json.RawMessage `json:"c"`
}

type envelopeHead struct {
	C   int    `json:"c"`
	E   string `json:"e"`
	S   int64  `json:"s"`
	T   int64  `json:"t"`
	Apm string `json:"apm"`
}

type ebookTokenEntry struct {
	token    string
	expireAt time.Time
}

// Client 为无全局单例的得到 HTTP 客户端。
type Client struct {
	http        *resty.Client
	cookies     CookieOptions
	baseURL     string
	volcBaseURL string

	tokenMu     sync.Mutex
	ebookTokens map[string]ebookTokenEntry
	csrfOnce    sync.Once
}

// New 用给定 CookieOptions 创建客户端实例。
func New(c CookieOptions) *Client {
	norm := c.normalized()
	rc := newRestyClient(defaultBaseURL, norm)
	return &Client{
		http:        rc,
		cookies:     norm,
		baseURL:     defaultBaseURL,
		volcBaseURL: defaultVolcBaseURL,
		ebookTokens: make(map[string]ebookTokenEntry),
	}
}

func newRestyClient(baseURL string, norm CookieOptions) *resty.Client {
	rc := resty.New()
	rc.SetDebug(false)
	rc.SetTimeout(45 * time.Second)
	rc.SetBaseURL(baseURL)
	rc.SetCookies(norm.httpCookies())
	rc.SetHeaderVerbatim("User-Agent", defaultUserAgent)
	rc.SetHeaderVerbatim("Xi-DT", "web")
	rc.SetHeaderVerbatim("Referer", "https://www.dedao.cn/")
	if norm.CsrfToken != "" {
		rc.SetHeaderVerbatim("Xi-Csrf-Token", norm.CsrfToken)
	}
	return rc
}

// SetBaseURL 覆盖服务端地址（供单元测试 httptest 使用）。
func (c *Client) SetBaseURL(baseURL string) *Client {
	c.baseURL = strings.TrimRight(baseURL, "/")
	c.http.SetBaseURL(c.baseURL)
	return c
}

// SetVolcBaseURL 覆盖火山点播地址（供单元测试 httptest 使用）。
func (c *Client) SetVolcBaseURL(baseURL string) *Client {
	c.volcBaseURL = strings.TrimRight(baseURL, "/")
	return c
}

func (c *Client) ensureCSRF() {
	if c.cookies.CsrfToken != "" || c.baseURL != defaultBaseURL {
		return
	}
	c.csrfOnce.Do(func() {
		probe := newRestyClient(c.baseURL, CookieOptions{})
		resp, err := probe.R().Get("/")
		if err != nil || resp.StatusCode() >= 400 {
			return
		}
		csrf, homeCookies := extractCookiesFromResponse(resp)
		if csrf == "" {
			return
		}
		existing := make(map[string]bool)
		for _, ck := range c.http.Cookies {
			if ck != nil && ck.Value != "" {
				existing[strings.ToLower(ck.Name)] = true
			}
		}
		var extras []*http.Cookie
		for _, ck := range homeCookies {
			if ck != nil && ck.Value != "" && !existing[strings.ToLower(ck.Name)] {
				extras = append(extras, ck)
			}
		}
		if !existing["token"] {
			extras = append(extras, &http.Cookie{Name: "token", Value: csrf, Domain: "www.dedao.cn"})
		}
		if len(extras) > 0 {
			c.http.SetCookies(extras)
		}
		c.http.SetHeaderVerbatim("Xi-Csrf-Token", csrf)
	})
}

func (c *Client) getJSON(path string, query map[string]string, out any) error {
	c.ensureCSRF()
	req := c.http.R()
	if len(query) > 0 {
		req.SetQueryParams(query)
	}
	resp, err := req.Get(path)
	return decodeEnvelopeResponse(resp, err, out)
}

func (c *Client) postJSON(path string, body any, out any) error {
	c.ensureCSRF()
	req := c.http.R()
	if body != nil {
		req.SetHeader("Content-Type", "application/json")
		req.SetBody(body)
	}
	resp, err := req.Post(path)
	return decodeEnvelopeResponse(resp, err, out)
}

func decodeEnvelopeResponse(resp *resty.Response, err error, out any) error {
	raw, err := checkHTTPResponse(resp, err)
	if err != nil {
		return err
	}
	return parseEnvelopeBytes(raw, out)
}

func checkHTTPResponse(resp *resty.Response, err error) ([]byte, error) {
	if err != nil {
		return nil, &APIError{
			Kind: ErrKindNetwork,
			Code: 0,
			Msg:  "网络请求失败",
			Err:  err,
		}
	}

	status := resp.StatusCode()
	gwMsg := decodeGatewayErrMsg(resp.Header().Get("G-Err-Msg"))
	// 403/429/496/401 常附带 JSON body（如 h.c=0, c=null）或 HTML 页，必须在解析业务 envelope 前拦截
	if status == http.StatusForbidden || status == http.StatusTooManyRequests || status == http.StatusUnauthorized || status == 496 {
		fromHTML := strings.Contains(strings.ToLower(resp.Header().Get("Content-Type")), "text/html")
		return nil, classifyHTTPStatus(status, fromHTML, gwMsg)
	}

	contentType := strings.ToLower(resp.Header().Get("Content-Type"))
	if strings.Contains(contentType, "text/html") && status != http.StatusOK {
		return nil, classifyHTTPStatus(status, true, gwMsg)
	}

	if status < 200 || status >= 300 {
		return nil, classifyHTTPStatus(status, false, gwMsg)
	}

	return resp.Body(), nil
}

func decodeGatewayErrMsg(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(raw); err == nil && len(b) > 0 && utf8.Valid(b) {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

func parseEnvelopeBytes(raw []byte, out any) error {
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return &APIError{
			Kind: ErrKindNetwork,
			Code: 0,
			Msg:  "响应 JSON 解析失败",
			Err:  err,
		}
	}
	if env.H.C != 0 {
		return classifyBusinessError(env.H.C, env.H.E)
	}
	if out == nil {
		return nil
	}
	trimmed := strings.TrimSpace(string(env.C))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if err := json.Unmarshal(env.C, out); err != nil {
		return &APIError{
			Kind: ErrKindBusiness,
			Code: 0,
			Msg:  "响应内容结构解析失败",
			Err:  err,
		}
	}
	return nil
}

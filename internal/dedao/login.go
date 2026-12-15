package dedao

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/skip2/go-qrcode"
)

const qrSessionTTL = 10 * time.Minute

// QRSession 封装一次扫码登录会话（见 CONTRACT §3）。
// ExpiresAt 为 Unix 秒时间戳；QRImage 可直接用于 <img src="...">。
type QRSession struct {
	Token        string `json:"token"`
	QRCodeString string `json:"qrCodeString"`
	QRImage      string `json:"qrImage"`
	ExpiresAt    int64  `json:"expiresAt"`

	client *resty.Client
}

// String 脱敏输出，避免打印登录 Token。
func (q QRSession) String() string {
	return fmt.Sprintf("QRSession{token:len=%d, qrCodeString:len=%d, expiresAt:%d}", len(q.Token), len(q.QRCodeString), q.ExpiresAt)
}

// GoString 脱敏输出。
func (q QRSession) GoString() string {
	return q.String()
}

type qrCodeResp struct {
	ErrCode int    `json:"errCode"`
	ErrMsg  string `json:"errMsg"`
	Data    struct {
		QrCode       string `json:"qrcode"`
		QrCodeString string `json:"qrCodeString"`
	} `json:"data"`
}

type checkLoginResp struct {
	ErrCode int    `json:"errCode"`
	ErrMsg  string `json:"errMsg"`
	Data    struct {
		Status int `json:"status"` // 0/空-等待扫码, 1-扫码成功, 2-已过期
	} `json:"data"`
}

// NewLoginFlow 初始化得到扫码登录流：
// 1. 访问首页提取 Set-Cookie 中的 csrfToken；
// 2. 调用 /loginapi/getAccessToken 获取 X-Oauth-Access-Token；
// 3. 调用 /oauth/api/embedded/qrcode 获取二维码与轮询标识。
func NewLoginFlow() (*QRSession, error) {
	return NewLoginFlowWithBaseURL(defaultBaseURL)
}

// NewLoginFlowWithBaseURL 与 NewLoginFlow 相同，允许指定服务端地址以便测试。
func NewLoginFlowWithBaseURL(baseURL string) (*QRSession, error) {
	rc := newRestyClient(strings.TrimRight(baseURL, "/"), CookieOptions{})

	// Step 1: GET / 提取 csrfToken 与初始会话 Cookie
	homeResp, err := rc.R().Get("/")
	if err != nil {
		return nil, &APIError{Kind: ErrKindNetwork, Msg: "获取得到首页 CSRF 失败", Err: err}
	}
	if homeResp.StatusCode() >= 400 {
		return nil, classifyHTTPStatus(homeResp.StatusCode(), false, decodeGatewayErrMsg(homeResp.Header().Get("G-Err-Msg")))
	}

	csrfToken, homeCookies := extractCookiesFromResponse(homeResp)
	if len(homeCookies) > 0 {
		rc.SetCookies(homeCookies)
	}
	if csrfToken == "" {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "未从首页响应中获取到 csrfToken"}
	}
	rc.SetHeaderVerbatim("Xi-Csrf-Token", csrfToken)

	// Step 2: POST /loginapi/getAccessToken
	tokResp, err := rc.R().
		SetHeader("Accept", "application/json, text/plain, */*").
		SetHeaderVerbatim("Xi-Csrf-Token", csrfToken).
		Post("/loginapi/getAccessToken")
	if err != nil {
		return nil, &APIError{Kind: ErrKindNetwork, Msg: "获取扫码登录 AccessToken 失败", Err: err}
	}
	if tokResp.StatusCode() >= 400 {
		return nil, classifyHTTPStatus(tokResp.StatusCode(), false, decodeGatewayErrMsg(tokResp.Header().Get("G-Err-Msg")))
	}
	if _, moreCookies := extractCookiesFromResponse(tokResp); len(moreCookies) > 0 {
		rc.SetCookies(moreCookies)
	}

	accessToken := strings.TrimSpace(tokResp.String())
	accessToken = strings.Trim(accessToken, `"`)
	if accessToken == "" || strings.Contains(strings.ToLower(accessToken), "invalid csrf token") {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "获取扫码 AccessToken 无效（CSRF 校验未通过）"}
	}

	// Step 3: GET /oauth/api/embedded/qrcode
	qrResp, err := rc.R().
		SetHeaderVerbatim("X-Oauth-Access-Token", accessToken).
		Get("/oauth/api/embedded/qrcode")
	if err != nil {
		return nil, &APIError{Kind: ErrKindNetwork, Msg: "获取登录二维码失败", Err: err}
	}
	if qrResp.StatusCode() >= 400 {
		return nil, classifyHTTPStatus(qrResp.StatusCode(), false, decodeGatewayErrMsg(qrResp.Header().Get("G-Err-Msg")))
	}

	var parsed qrCodeResp
	if err := json.Unmarshal(qrResp.Body(), &parsed); err != nil {
		return nil, &APIError{Kind: ErrKindNetwork, Msg: "解析二维码响应失败", Err: err}
	}
	if parsed.ErrCode != 0 {
		return nil, &APIError{Kind: ErrKindBusiness, Code: parsed.ErrCode, Msg: parsed.ErrMsg}
	}
	if parsed.Data.QrCodeString == "" && parsed.Data.QrCode == "" {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "服务端返回空二维码"}
	}

	qrImage, err := normalizeQRImage(parsed.Data.QrCode, parsed.Data.QrCodeString)
	if err != nil {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "生成二维码图片失败", Err: err}
	}

	return &QRSession{
		Token:        accessToken,
		QRCodeString: parsed.Data.QrCodeString,
		QRImage:      qrImage,
		ExpiresAt:    time.Now().Add(qrSessionTTL).Unix(),
		client:       rc,
	}, nil
}

// Check 轮询扫码状态：status 0=等待扫码，1=登录成功（返回合并后的 cookie 串），2=二维码过期。
func (q *QRSession) Check() (status int, cookie string, err error) {
	if q == nil {
		return 2, "", &APIError{Kind: ErrKindBusiness, Msg: "空的扫码会话"}
	}
	if q.ExpiresAt > 0 && time.Now().Unix() > q.ExpiresAt {
		return 2, "", nil
	}
	rc := q.client
	if rc == nil {
		rc = newRestyClient(defaultBaseURL, CookieOptions{})
	}

	resp, reqErr := rc.R().
		SetHeaderVerbatim("X-Oauth-Access-Token", q.Token).
		SetHeader("Content-Type", "application/json").
		SetBody(map[string]any{
			"keepLogin": true,
			"pname":     "mobilesms",
			"qrCode":    q.QRCodeString,
			"scene":     "login",
		}).
		Post("/oauth/api/embedded/qrcode/check_login")
	if reqErr != nil {
		return 0, "", &APIError{Kind: ErrKindNetwork, Msg: "轮询扫码状态失败", Err: reqErr}
	}
	if resp.StatusCode() >= 400 {
		return 0, "", classifyHTTPStatus(resp.StatusCode(), false, decodeGatewayErrMsg(resp.Header().Get("G-Err-Msg")))
	}

	var check checkLoginResp
	if err := json.Unmarshal(resp.Body(), &check); err != nil {
		return 0, "", &APIError{Kind: ErrKindNetwork, Msg: "解析扫码状态响应失败", Err: err}
	}
	if check.ErrCode != 0 {
		return 0, "", &APIError{Kind: ErrKindBusiness, Code: check.ErrCode, Msg: check.ErrMsg}
	}

	switch check.Data.Status {
	case 1:
		cookieStr := buildCookieStringFromResp(resp, rc.Cookies)
		return 1, cookieStr, nil
	case 2:
		return 2, "", nil
	default:
		return 0, "", nil
	}
}

func extractCookiesFromResponse(resp *resty.Response) (csrf string, cookies []*http.Cookie) {
	for _, ck := range resp.Cookies() {
		if ck == nil || ck.Name == "" || ck.Value == "" {
			continue
		}
		cookies = append(cookies, &http.Cookie{Name: ck.Name, Value: ck.Value})
		if strings.EqualFold(ck.Name, "csrfToken") {
			csrf = ck.Value
		}
	}
	if csrf == "" {
		rawJoined := strings.Join(resp.Header().Values("Set-Cookie"), "; ")
		parsed := ParseCookieString(rawJoined)
		csrf = parsed.CsrfToken
		if len(cookies) == 0 && parsed.CookieStr != "" {
			cookies = parsed.httpCookies()
		}
	}
	return csrf, cookies
}

func buildCookieStringFromResp(resp *resty.Response, base []*http.Cookie) string {
	type pair struct{ k, v string }
	var ordered []pair
	seen := make(map[string]int)
	add := func(k, v string) {
		if k == "" || v == "" || ignoredCookieAttrs[strings.ToLower(k)] {
			return
		}
		lk := strings.ToLower(k)
		if idx, ok := seen[lk]; ok {
			ordered[idx] = pair{k: k, v: v}
		} else {
			seen[lk] = len(ordered)
			ordered = append(ordered, pair{k: k, v: v})
		}
	}
	for _, ck := range base {
		if ck != nil {
			add(ck.Name, ck.Value)
		}
	}
	for _, ck := range resp.Cookies() {
		if ck != nil {
			add(ck.Name, ck.Value)
		}
	}
	if len(resp.Cookies()) == 0 {
		raw := strings.Join(resp.Header().Values("Set-Cookie"), "; ")
		parsed := ParseCookieString(raw)
		if parsed.CookieStr != "" {
			for _, seg := range strings.Split(parsed.CookieStr, ";") {
				seg = strings.TrimSpace(seg)
				if idx := strings.IndexByte(seg, '='); idx > 0 {
					add(strings.TrimSpace(seg[:idx]), strings.TrimSpace(seg[idx+1:]))
				}
			}
		}
	}
	parts := make([]string, 0, len(ordered))
	for _, p := range ordered {
		parts = append(parts, p.k+"="+p.v)
	}
	return strings.Join(parts, "; ")
}

func normalizeQRImage(qr, qrCodeString string) (string, error) {
	qr = strings.TrimSpace(qr)
	if qr != "" {
		lower := strings.ToLower(qr)
		if strings.HasPrefix(lower, "data:image/") ||
			strings.HasPrefix(lower, "http://") ||
			strings.HasPrefix(lower, "https://") {
			return qr, nil
		}
		if strings.HasPrefix(qr, "//") {
			return "https:" + qr, nil
		}
		// 若直接是登录链接而非 base64，生成 PNG data URI
		if strings.Contains(qr, "://") {
			pngBytes, err := qrcode.Encode(qr, qrcode.Medium, 256)
			if err != nil {
				return "", err
			}
			return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes), nil
		}
		return "data:image/png;base64," + qr, nil
	}
	if qrCodeString == "" {
		return "", fmt.Errorf("empty qrcode")
	}
	pngBytes, err := qrcode.Encode(qrCodeString, qrcode.Medium, 256)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes), nil
}

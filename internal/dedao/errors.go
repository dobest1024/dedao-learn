package dedao

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const (
	ErrKindUnauthorized = "unauthorized"
	ErrKindRateLimited  = "rate_limited"
	ErrKindCaptcha      = "captcha"
	ErrKindForbidden    = "forbidden"
	ErrKindBusiness     = "business"
	ErrKindNetwork      = "network"
)

// APIError 表示得到接口调用的结构化错误（见 CONTRACT §3）。
type APIError struct {
	Kind string `json:"kind"`
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Err  error  `json:"-"`
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	if e.Code != 0 && e.Msg != "" {
		return fmt.Sprintf("dedao %s (code %d): %s", e.Kind, e.Code, e.Msg)
	}
	if e.Code != 0 {
		return fmt.Sprintf("dedao %s (code %d)", e.Kind, e.Code)
	}
	if e.Msg != "" {
		return fmt.Sprintf("dedao %s: %s", e.Kind, e.Msg)
	}
	return fmt.Sprintf("dedao %s", e.Kind)
}

func (e *APIError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// IsPermanent 判断错误是否属于重试无法恢复的永久错误。
func (e *APIError) IsPermanent() bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case ErrKindUnauthorized, ErrKindCaptcha, ErrKindForbidden:
		return true
	case ErrKindBusiness:
		if e.userNoLegal() {
			return true
		}
		if e.Code == http.StatusBadRequest || e.Code == http.StatusNotFound {
			return true
		}
	}
	return false
}

// IsAntiSpider 判断是否为触发反爬/限流信号（HTTP 403/429）。
func (e *APIError) IsAntiSpider() bool {
	if e == nil {
		return false
	}
	return e.Kind == ErrKindForbidden || e.Kind == ErrKindRateLimited
}

func (e *APIError) userNoLegal() bool {
	return strings.Contains(strings.ToLower(e.Msg), "user no legal")
}

func classifyHTTPStatus(status int, fromHTML bool, gatewayMsg string) *APIError {
	gatewayMsg = strings.TrimSpace(gatewayMsg)
	switch status {
	case http.StatusUnauthorized:
		msg := "登录态已失效，请重新登录"
		if gatewayMsg != "" {
			msg = gatewayMsg
		}
		return &APIError{Kind: ErrKindUnauthorized, Code: status, Msg: msg}
	case 496:
		return &APIError{Kind: ErrKindCaptcha, Code: status, Msg: "触发安全验证，请先在网页端完成滑块验证"}
	case http.StatusTooManyRequests:
		return &APIError{Kind: ErrKindRateLimited, Code: status, Msg: "请求过于频繁，请稍后再试"}
	case http.StatusForbidden:
		msg := "访问被拒绝（触发频率或风控限制）"
		if fromHTML {
			msg += " [HTML]"
		}
		return &APIError{Kind: ErrKindForbidden, Code: status, Msg: msg}
	case http.StatusBadRequest, http.StatusNotFound:
		return &APIError{Kind: ErrKindBusiness, Code: status, Msg: fmt.Sprintf("HTTP %d", status)}
	default:
		if status >= 500 {
			return &APIError{Kind: ErrKindNetwork, Code: status, Msg: fmt.Sprintf("上游服务异常 (HTTP %d)", status)}
		}
		return &APIError{Kind: ErrKindBusiness, Code: status, Msg: fmt.Sprintf("HTTP %d", status)}
	}
}

func classifyBusinessError(code int, msg string) *APIError {
	lower := strings.ToLower(msg)
	if code == http.StatusUnauthorized ||
		strings.Contains(lower, "not login") ||
		strings.Contains(lower, "need login") ||
		strings.Contains(lower, "unlogin") ||
		strings.Contains(msg, "未登录") ||
		strings.Contains(msg, "请先登录") ||
		strings.Contains(msg, "登录已过期") ||
		strings.Contains(msg, "重新登录") {
		return &APIError{Kind: ErrKindUnauthorized, Code: code, Msg: msg}
	}
	return &APIError{Kind: ErrKindBusiness, Code: code, Msg: msg}
}

func isPermanentError(err error) bool {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.IsPermanent()
	}
	return false
}

func isRateLimitedError(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Kind == ErrKindRateLimited
}

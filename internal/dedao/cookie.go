package dedao

import (
	"fmt"
	"net/http"
	"strings"
)

// CookieOptions 保存得到 Web 接口所需的 Cookie 字段（JSON tag 与 dedao-gui / dedao-dl 保持一致）。
// 注意：String / GoString 已脱敏，永不输出明文凭据。
type CookieOptions struct {
	GAT           string `json:"gat"`
	ISID          string `json:"isid"`
	Iget          string `json:"iget"`
	Token         string `json:"token"`
	CsrfToken     string `json:"csrfToken"`
	GuardDeviceID string `json:"_guard_device_id"`
	SID           string `json:"_sid"`
	AcwTc         string `json:"acw_tc"`
	AliyungfTc    string `json:"aliyungf_tc"`
	CookieStr     string `json:"cookieStr"`
}

// String 返回脱敏摘要（仅键名与长度），防止日志或终端意外输出明文 Cookie。
func (c CookieOptions) String() string {
	var parts []string
	add := func(k, v string) {
		if v != "" {
			parts = append(parts, fmt.Sprintf("%s:len=%d", k, len(v)))
		}
	}
	add("gat", c.GAT)
	add("isid", c.ISID)
	add("iget", c.Iget)
	add("token", c.Token)
	add("csrfToken", c.CsrfToken)
	add("_guard_device_id", c.GuardDeviceID)
	add("_sid", c.SID)
	add("acw_tc", c.AcwTc)
	add("aliyungf_tc", c.AliyungfTc)
	add("cookieStr", c.CookieStr)
	return "CookieOptions{" + strings.Join(parts, ", ") + "}"
}

// GoString 确保 %#v 同样脱敏。
func (c CookieOptions) GoString() string {
	return c.String()
}

// IsEmpty 判断是否没有任何有效凭据。
func (c CookieOptions) IsEmpty() bool {
	n := c.normalized()
	return n.GAT == "" && n.ISID == "" && n.Token == "" && n.Iget == "" && n.CookieStr == ""
}

var ignoredCookieAttrs = map[string]bool{
	"path":     true,
	"domain":   true,
	"expires":  true,
	"max-age":  true,
	"samesite": true,
	"secure":   true,
	"httponly": true,
	"priority": true,
}

// ParseCookieString 将原始 Cookie 字符串（或合并后的 Set-Cookie 串）解析为 CookieOptions。
func ParseCookieString(s string) CookieOptions {
	s = strings.TrimSpace(s)
	if s == "" {
		return CookieOptions{}
	}

	type pair struct{ k, v string }
	var ordered []pair
	seen := make(map[string]int)

	for _, seg := range strings.Split(s, ";") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		idx := strings.IndexByte(seg, '=')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(seg[:idx])
		v := strings.TrimSpace(seg[idx+1:])
		if k == "" || v == "" {
			continue
		}
		lk := strings.ToLower(k)
		if ignoredCookieAttrs[lk] {
			continue
		}
		if strings.ContainsAny(k, " \t,") {
			continue
		}
		if pos, ok := seen[lk]; ok {
			ordered[pos] = pair{k: k, v: v}
		} else {
			seen[lk] = len(ordered)
			ordered = append(ordered, pair{k: k, v: v})
		}
	}

	var co CookieOptions
	var cleanPairs []string
	for _, p := range ordered {
		cleanPairs = append(cleanPairs, p.k+"="+p.v)
		switch strings.ToLower(p.k) {
		case "gat":
			co.GAT = p.v
		case "isid":
			co.ISID = p.v
		case "iget":
			co.Iget = p.v
		case "token":
			co.Token = p.v
		case "csrftoken":
			co.CsrfToken = p.v
		case "_guard_device_id":
			co.GuardDeviceID = p.v
		case "_sid":
			co.SID = p.v
		case "acw_tc":
			co.AcwTc = p.v
		case "aliyungf_tc":
			co.AliyungfTc = p.v
		}
	}
	if len(cleanPairs) > 0 {
		co.CookieStr = strings.Join(cleanPairs, "; ")
	}
	return co
}

// normalized 用 CookieStr 补齐缺失的结构化字段，不覆盖显式传入的非空字段。
func (c CookieOptions) normalized() CookieOptions {
	if c.CookieStr == "" {
		return c
	}
	parsed := ParseCookieString(c.CookieStr)
	if c.GAT == "" {
		c.GAT = parsed.GAT
	}
	if c.ISID == "" {
		c.ISID = parsed.ISID
	}
	if c.Iget == "" {
		c.Iget = parsed.Iget
	}
	if c.Token == "" {
		c.Token = parsed.Token
	}
	if c.CsrfToken == "" {
		c.CsrfToken = parsed.CsrfToken
	}
	if c.GuardDeviceID == "" {
		c.GuardDeviceID = parsed.GuardDeviceID
	}
	if c.SID == "" {
		c.SID = parsed.SID
	}
	if c.AcwTc == "" {
		c.AcwTc = parsed.AcwTc
	}
	if c.AliyungfTc == "" {
		c.AliyungfTc = parsed.AliyungfTc
	}
	if parsed.CookieStr != "" {
		c.CookieStr = parsed.CookieStr
	}
	return c
}

func (c CookieOptions) httpCookies() []*http.Cookie {
	n := c.normalized()
	var out []*http.Cookie
	added := make(map[string]bool)
	push := func(name, value, domain string) {
		if value == "" {
			return
		}
		ln := strings.ToLower(name)
		if added[ln] {
			return
		}
		added[ln] = true
		out = append(out, &http.Cookie{
			Name:   name,
			Value:  value,
			Domain: domain,
		})
	}

	push("GAT", n.GAT, ".dedao.cn")
	push("ISID", n.ISID, ".dedao.cn")
	push("_guard_device_id", n.GuardDeviceID, "www.dedao.cn")
	push("_sid", n.SID, "www.dedao.cn")
	push("acw_tc", n.AcwTc, "www.dedao.cn")
	push("iget", n.Iget, "www.dedao.cn")
	push("token", n.Token, "www.dedao.cn")
	push("csrfToken", n.CsrfToken, "www.dedao.cn")
	push("aliyungf_tc", n.AliyungfTc, "www.dedao.cn")

	if n.CookieStr != "" {
		for _, seg := range strings.Split(n.CookieStr, ";") {
			seg = strings.TrimSpace(seg)
			idx := strings.IndexByte(seg, '=')
			if idx <= 0 {
				continue
			}
			k := strings.TrimSpace(seg[:idx])
			v := strings.TrimSpace(seg[idx+1:])
			if k == "" || v == "" || ignoredCookieAttrs[strings.ToLower(k)] {
				continue
			}
			push(k, v, "www.dedao.cn")
		}
	}
	return out
}

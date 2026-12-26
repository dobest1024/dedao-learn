package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	defaultUpdateManifestURL = "https://dedao.gundy.cn/releases.json"
	defaultReleasePageURL    = "https://dedao.gundy.cn/#download"
	updateCacheTTL           = 30 * time.Minute
	maxUpdateManifestBytes   = 128 << 10 // 128 KiB
)

// UpdateCheckResult 描述客户端版本更新检查结果（严格只读、不携带任何用户标识）。
type UpdateCheckResult struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleasedAt     string `json:"releasedAt,omitempty"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
	ReleasePageURL string `json:"releasePageUrl"`
	CheckedAt      int64  `json:"checkedAt"`
	Error          string `json:"error,omitempty"`
}

type remoteReleaseAsset struct {
	Filename string `json:"filename"`
	URL      string `json:"url"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

type remoteReleaseManifest struct {
	Version    string                        `json:"version"`
	ReleasedAt string                        `json:"releasedAt"`
	Assets     map[string]remoteReleaseAsset `json:"assets"`
}

func parseSemverParts(v string) ([3]int, bool) {
	v = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(v), "v"))
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || parts[0] == "" {
		return [3]int{}, false
	}
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}

// compareSemver 返回 1（a > b）、0（a == b）、-1（a < b）；无法解析时返回 0。
func compareSemver(a, b string) int {
	pa, oka := parseSemverParts(a)
	pb, okb := parseSemverParts(b)
	if !oka || !okb {
		return 0
	}
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func resolvePlatformDownloadURL(manifestURL *url.URL, assets map[string]remoteReleaseAsset) string {
	if len(assets) == 0 {
		return defaultReleasePageURL
	}
	var keys []string
	switch runtime.GOOS {
	case "windows":
		keys = []string{"windows_amd64_installer", "windows_amd64_portable"}
	case "darwin":
		keys = []string{"macos_arm64_dmg"}
	default:
		keys = []string{"macos_arm64_dmg", "windows_amd64_installer"}
	}
	for _, k := range keys {
		a, ok := assets[k]
		if !ok || strings.TrimSpace(a.URL) == "" {
			continue
		}
		raw := strings.TrimSpace(a.URL)
		if manifestURL != nil {
			if ref, err := url.Parse(raw); err == nil {
				return manifestURL.ResolveReference(ref).String()
			}
		}
		return raw
	}
	return defaultReleasePageURL
}

func (s *Server) handleCheckUpdate(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
	curVer := nz(s.cfg.Version, appVersion)
	now := time.Now()

	if !force {
		s.updateMu.Lock()
		if s.updateCache != nil && now.Sub(s.updateCheckedAt) < updateCacheTTL {
			cached := *s.updateCache
			s.updateMu.Unlock()
			writeOK(w, cached)
			return
		}
		s.updateMu.Unlock()
	}

	rawURL := strings.TrimSpace(os.Getenv("DEDAO_UPDATE_URL"))
	if rawURL == "" {
		rawURL = defaultUpdateManifestURL
	}
	parsedURL, err := ValidateExternalURL(rawURL, s.cfg.AllowLoopbackUpstreamForTest)
	if err != nil {
		writeOK(w, UpdateCheckResult{
			CurrentVersion: curVer,
			LatestVersion:  curVer,
			HasUpdate:      false,
			ReleasePageURL: defaultReleasePageURL,
			CheckedAt:      now.Unix(),
			Error:          "更新源地址无效",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		writeOK(w, UpdateCheckResult{
			CurrentVersion: curVer,
			LatestVersion:  curVer,
			HasUpdate:      false,
			ReleasePageURL: defaultReleasePageURL,
			CheckedAt:      now.Unix(),
			Error:          "构造更新请求失败",
		})
		return
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "DedaoSip/"+curVer)

	resp, err := s.proxyClient.Do(req)
	if err != nil {
		writeOK(w, UpdateCheckResult{
			CurrentVersion: curVer,
			LatestVersion:  curVer,
			HasUpdate:      false,
			ReleasePageURL: defaultReleasePageURL,
			CheckedAt:      now.Unix(),
			Error:          "暂时无法连接更新服务器",
		})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		writeOK(w, UpdateCheckResult{
			CurrentVersion: curVer,
			LatestVersion:  curVer,
			HasUpdate:      false,
			ReleasePageURL: defaultReleasePageURL,
			CheckedAt:      now.Unix(),
			Error:          "更新清单暂不可用",
		})
		return
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdateManifestBytes))
	if err != nil {
		writeOK(w, UpdateCheckResult{
			CurrentVersion: curVer,
			LatestVersion:  curVer,
			HasUpdate:      false,
			ReleasePageURL: defaultReleasePageURL,
			CheckedAt:      now.Unix(),
			Error:          "读取更新清单失败",
		})
		return
	}

	var manifest remoteReleaseManifest
	if err := json.Unmarshal(body, &manifest); err != nil || strings.TrimSpace(manifest.Version) == "" {
		writeOK(w, UpdateCheckResult{
			CurrentVersion: curVer,
			LatestVersion:  curVer,
			HasUpdate:      false,
			ReleasePageURL: defaultReleasePageURL,
			CheckedAt:      now.Unix(),
			Error:          "解析更新清单失败",
		})
		return
	}

	latest := strings.TrimPrefix(strings.TrimSpace(manifest.Version), "v")
	res := UpdateCheckResult{
		CurrentVersion: curVer,
		LatestVersion:  latest,
		HasUpdate:      compareSemver(latest, curVer) > 0,
		ReleasedAt:     strings.TrimSpace(manifest.ReleasedAt),
		DownloadURL:    resolvePlatformDownloadURL(parsedURL, manifest.Assets),
		ReleasePageURL: defaultReleasePageURL,
		CheckedAt:      now.Unix(),
	}

	s.updateMu.Lock()
	copyRes := res
	s.updateCache = &copyRes
	s.updateCheckedAt = now
	s.updateMu.Unlock()

	writeOK(w, res)
}

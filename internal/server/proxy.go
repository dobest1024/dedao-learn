package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dedao-learn/internal/cache"
	"dedao-learn/internal/dedao"
)

const (
	dedaoReferer   = "https://www.dedao.cn/"
	dedaoUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	maxImageBytes  = 32 << 20 // 32 MiB
	maxM3U8Bytes   = 8 << 20  // 8 MiB
)

var m3u8TagURIRe = regexp.MustCompile(`URI="([^"]+)"`)

// RewriteM3U8 将 HLS 清单中的相对/绝对分片、子清单与 EXT-X-KEY/MAP URI 全部重写为本地 /api/media?u=... 代理地址。
func RewriteM3U8(manifest string, base *url.URL) string {
	lines := strings.Split(strings.ReplaceAll(manifest, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			out = append(out, line)
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			if strings.Contains(line, `URI="`) {
				line = m3u8TagURIRe.ReplaceAllStringFunc(line, func(m string) string {
					sub := m3u8TagURIRe.FindStringSubmatch(m)
					if len(sub) != 2 {
						return m
					}
					return `URI="` + proxyMediaTarget(base, sub[1]) + `"`
				})
			}
			out = append(out, line)
			continue
		}
		out = append(out, proxyMediaTarget(base, trimmed))
	}
	return strings.Join(out, "\n")
}

func proxyMediaTarget(base *url.URL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "/api/media?") {
		return ref
	}
	resolved := ref
	if base != nil {
		if u, err := base.Parse(ref); err == nil {
			resolved = u.String()
		}
	}
	return "/api/media?u=" + url.QueryEscape(resolved)
}

func (s *Server) handleImageProxy(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("u"))
	u, err := ValidateExternalURL(raw, s.cfg.AllowLoopbackUpstreamForTest)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	target := u.String()
	if data, ct, ok := s.imgCache.Get(target); ok {
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		w.Header().Set("X-Cache", "HIT")
		_, _ = w.Write(data)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的图片地址")
		return
	}
	req.Header.Set("Referer", dedaoReferer)
	req.Header.Set("User-Agent", dedaoUserAgent)

	resp, err := s.proxyClient.Do(req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", "加载图片失败")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeErr(w, http.StatusBadGateway, "upstream", "上游图片返回异常")
		return
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes))
	if err != nil || len(data) == 0 {
		writeErr(w, http.StatusBadGateway, "upstream", "读取图片内容失败")
		return
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	_ = s.imgCache.Put(target, ct, data)

	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
	w.Header().Set("X-Cache", "MISS")
	_, _ = w.Write(data)
}

func (s *Server) handleMediaProxy(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("u"))
	u, err := ValidateExternalURL(raw, s.cfg.AllowLoopbackUpstreamForTest)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u.String(), nil)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的媒体地址")
		return
	}
	req.Header.Set("Referer", dedaoReferer)
	req.Header.Set("User-Agent", dedaoUserAgent)
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}
	if ifr := r.Header.Get("If-Range"); ifr != "" {
		req.Header.Set("If-Range", ifr)
	}

	resp, err := s.proxyClient.Do(req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", "连接媒体流失败")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		writeErr(w, http.StatusBadGateway, "upstream", "上游媒体响应异常")
		return
	}

	br := bufio.NewReaderSize(resp.Body, 32*1024)
	peek, _ := br.Peek(16)
	trimmedPeek := bytes.TrimSpace(bytes.TrimPrefix(peek, []byte("\xef\xbb\xbf")))
	ctLower := strings.ToLower(resp.Header.Get("Content-Type"))
	isM3U8 := bytes.HasPrefix(trimmedPeek, []byte("#EXTM3U")) ||
		((strings.HasSuffix(strings.ToLower(u.Path), ".m3u8") || strings.Contains(ctLower, "mpegurl")) &&
			bytes.HasPrefix(trimmedPeek, []byte("#")))

	if isM3U8 {
		body, err := io.ReadAll(io.LimitReader(br, maxM3U8Bytes))
		if err != nil {
			writeErr(w, http.StatusBadGateway, "upstream", "读取播放清单失败")
			return
		}
		// 使用最终响应 URL（跟随重定向后）作为相对路径基准
		base := u
		if resp.Request != nil && resp.Request.URL != nil {
			base = resp.Request.URL
		}
		rewritten := RewriteM3U8(string(body), base)
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Length", strconv.Itoa(len(rewritten)))
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, rewritten)
		return
	}

	for _, hdr := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified", "Cache-Control"} {
		if v := resp.Header.Get(hdr); v != "" {
			w.Header().Set(hdr, v)
		}
	}
	if w.Header().Get("Accept-Ranges") == "" {
		w.Header().Set("Accept-Ranges", "bytes")
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, br)
}

func (s *Server) resolveLessonAudioURL(kind, enid string) (mediaURL, title, canonicalEnid string, err error) {
	canonicalEnid = enid
	var aliasID, videoFallbackURL string
	if ar, dbErr := s.lookupArticle(kind, enid); dbErr == nil {
		if ar.Enid != "" {
			canonicalEnid = ar.Enid
		}
		title = ar.Title
		aliasID = ar.AudioAliasID
		if ar.DetailJSON != "" {
			var meta cachedLessonDetail
			if json.Unmarshal([]byte(ar.DetailJSON), &meta) == nil {
				if meta.Audio != nil && meta.Audio.URL != "" && !dedao.IsDRMMediaURL(meta.Audio.URL) {
					return meta.Audio.URL, title, canonicalEnid, nil
				}
				// 纯视频课：无独立音频流时以非加密 HLS 视频源兜底（ffmpeg 可从中抽取离线 MP3）
				if meta.Video != nil && meta.Video.URL != "" && !dedao.IsDRMMediaURL(meta.Video.URL) {
					videoFallbackURL = meta.Video.URL
				}
			}
		}
	}
	if videoFallbackURL != "" && aliasID == "" {
		return videoFallbackURL, title, canonicalEnid, nil
	}
	if kind == "odob" && aliasID == "" {
		if p, pErr := s.db.GetProduct(enid); pErr == nil && p.Kind != "odobGroup" && p.AliasID != "" {
			aliasID = p.AliasID
			canonicalEnid = p.AliasID
		}
	}
	if s.backend == nil {
		return "", title, canonicalEnid, &UpstreamError{Kind: "not_found", Code: 404, Msg: "未找到音频地址"}
	}
	u, err := s.backend.LessonAudioURL(kind, canonicalEnid, aliasID)
	if (err != nil || u == "" || dedao.IsDRMMediaURL(u)) && videoFallbackURL != "" {
		u, err = videoFallbackURL, nil
	}
	if err != nil {
		return "", title, canonicalEnid, err
	}
	if dedao.IsDRMMediaURL(u) {
		u = ""
	}
	if title == "" {
		if ar, dbErr := s.lookupArticle(kind, enid); dbErr == nil {
			title = ar.Title
			if ar.Enid != "" {
				canonicalEnid = ar.Enid
			}
		}
	}
	return u, title, canonicalEnid, nil
}

func (s *Server) handleLessonMedia(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	enid := r.PathValue("enid")
	if !validLessonKind(kind) || enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的单讲参数")
		return
	}
	if ar, err := s.lookupArticle(kind, enid); err == nil && ar.LocalAudioPath != "" {
		if f, err := os.Open(ar.LocalAudioPath); err == nil {
			defer f.Close()
			if st, err := f.Stat(); err == nil && !st.IsDir() && st.Size() > 0 {
				w.Header().Set("Content-Type", "audio/mpeg")
				http.ServeContent(w, r, filepathBaseMP3(nz(ar.Enid, enid)), st.ModTime(), f)
				return
			}
		}
	}
	rawURL, _, _, err := s.resolveLessonAudioURL(kind, enid)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if rawURL == "" {
		writeErr(w, http.StatusNotFound, "not_found", "该讲暂无可播放音频")
		return
	}
	http.Redirect(w, r, "/api/media?u="+url.QueryEscape(rawURL), http.StatusFound)
}

func filepathBaseMP3(enid string) string {
	clean := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, enid)
	if clean == "" {
		clean = "audio"
	}
	return clean + ".mp3"
}

func (s *Server) handleDownloadLesson(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	enid := r.PathValue("enid")
	if !validLessonKind(kind) || enid == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的单讲参数")
		return
	}
	if !s.downloader.HasFFmpeg() {
		writeErr(w, http.StatusBadRequest, "bad_request", cache.ErrNoFFmpeg.Error())
		return
	}
	mediaURL, title, canonicalEnid, err := s.resolveLessonAudioURL(kind, enid)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	if mediaURL == "" {
		writeErr(w, http.StatusNotFound, "not_found", "该讲暂无可离线音频")
		return
	}
	status, err := s.downloader.Enqueue(cache.Job{
		Kind:     kind,
		Enid:     nz(canonicalEnid, enid),
		Title:    nz(title, enid),
		MediaURL: mediaURL,
	})
	if err != nil {
		if errors.Is(err, cache.ErrNoFFmpeg) {
			writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeOK(w, map[string]any{"status": status})
}

func (s *Server) handleListDownloads(w http.ResponseWriter, _ *http.Request) {
	list, err := s.db.ListDownloads()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取离线任务列表失败")
		return
	}
	type item struct {
		Enid   string `json:"enid"`
		Title  string `json:"title"`
		Status string `json:"status"`
		Error  string `json:"error,omitempty"`
	}
	out := make([]item, 0, len(list))
	for _, d := range list {
		out = append(out, item{
			Enid:   d.Enid,
			Title:  d.Title,
			Status: d.Status,
			Error:  d.Error,
		})
	}
	writeOK(w, out)
}

var _ = time.Second

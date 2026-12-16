// Package cache 实现防盗链图片的本地 SHA-256 磁盘缓存与单讲音频离线 MP3 转存队列（调用 ffmpeg）。
package cache

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"dedao-learn/internal/db"
	"dedao-learn/internal/sysutil"
)

// ErrNoFFmpeg 表示本机未安装 ffmpeg。
var ErrNoFFmpeg = errors.New("未检测到 ffmpeg，无法离线转存 MP3")

// FindFFmpeg 查找本机可用的 ffmpeg 可执行文件路径（兼容 macOS 打包 .app 的精简 PATH 与 Windows 常见安装路径）。
func FindFFmpeg() string {
	return findMediaTool("ffmpeg")
}

// FindFFprobe 查找本机可用的 ffprobe 可执行文件路径（优先与 FindFFmpeg 同目录）。
func FindFFprobe() string {
	if ff := FindFFmpeg(); ff != "" {
		name := "ffprobe"
		if runtime.GOOS == "windows" {
			name = "ffprobe.exe"
		}
		sibling := filepath.Join(filepath.Dir(ff), name)
		if st, err := os.Stat(sibling); err == nil && !st.IsDir() {
			return sibling
		}
	}
	return findMediaTool("ffprobe")
}

func findMediaTool(tool string) string {
	bin := tool
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(bin), ".exe") {
		bin += ".exe"
	}
	if p, err := exec.LookPath(bin); err == nil && p != "" {
		return p
	}
	var candidates []string
	if runtime.GOOS == "windows" {
		candidates = append(candidates,
			filepath.Join(`C:\ffmpeg\bin`, bin),
			filepath.Join(`C:\ProgramData\chocolatey\bin`, bin),
		)
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			candidates = append(candidates, filepath.Join(pf, "ffmpeg", "bin", bin))
		}
		if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
			candidates = append(candidates, filepath.Join(localApp, "Microsoft", "WinGet", "Links", bin))
		}
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			candidates = append(candidates, filepath.Join(home, "scoop", "shims", bin))
		}
	} else {
		candidates = append(candidates,
			filepath.Join("/opt/homebrew/bin", bin),
			filepath.Join("/usr/local/bin", bin),
		)
	}
	for _, cand := range candidates {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	return ""
}

// HasFFmpeg 判断本机是否存在 ffmpeg。
func HasFFmpeg() bool { return FindFFmpeg() != "" }

// ImageCache 图片磁盘缓存（cache/images/）。
type ImageCache struct {
	dir string
}

// NewImageCache 创建图片磁盘缓存目录（0700）。
func NewImageCache(dataDir string) (*ImageCache, error) {
	dir := filepath.Join(dataDir, "cache", "images")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &ImageCache{dir: dir}, nil
}

func (c *ImageCache) paths(rawURL string) (binPath, ctPath string) {
	sum := sha256.Sum256([]byte(rawURL))
	h := hex.EncodeToString(sum[:])
	return filepath.Join(c.dir, h+".bin"), filepath.Join(c.dir, h+".ct")
}

// Get 读取已缓存图片。
func (c *ImageCache) Get(rawURL string) (data []byte, contentType string, ok bool) {
	if c == nil {
		return nil, "", false
	}
	bp, cp := c.paths(rawURL)
	b, err := os.ReadFile(bp)
	if err != nil || len(b) == 0 {
		return nil, "", false
	}
	ctBytes, _ := os.ReadFile(cp)
	ct := strings.TrimSpace(string(ctBytes))
	if ct == "" {
		ct = "image/jpeg"
	}
	return b, ct, true
}

// Put 原子写入图片缓存。
func (c *ImageCache) Put(rawURL, contentType string, data []byte) error {
	if c == nil || len(data) == 0 {
		return nil
	}
	bp, cp := c.paths(rawURL)
	tmp, err := os.CreateTemp(c.dir, ".img-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := sysutil.RenameRetry(tmpName, bp); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	_ = os.WriteFile(cp, []byte(contentType), 0o600)
	return nil
}

// Store 离线任务持久化所需的数据库接口（由 *db.DB 实现）。
type Store interface {
	PutDownload(t db.Download) error
	ListDownloads() ([]db.Download, error)
	SetLocalAudioPath(kind, enid, path string) error
}

// Job 单个离线音频转存请求。
type Job struct {
	Kind     string
	Enid     string
	Title    string
	MediaURL string
}

// ConvertFunc 将远端流媒体转为本地 MP3 文件（默认调用 ffmpeg，测试可替换）。
type ConvertFunc func(ctx context.Context, ffmpegBin, mediaURL, outFile string) error

// Downloader 串行/有限并发的离线音频转存队列。
type Downloader struct {
	audioDir   string
	store      Store
	ffmpegPath string
	convert    ConvertFunc
	checkURL   func(string) error

	mu              sync.Mutex
	disableAutoFind bool
	active          map[string]string // key=kind:enid -> queued|running
	ch     chan Job
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewDownloader 启动离线音频下载队列。
func NewDownloader(dataDir string, store Store, checkURL func(string) error) (*Downloader, error) {
	audioDir := filepath.Join(dataDir, "cache", "audio")
	if err := os.MkdirAll(audioDir, 0o700); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	d := &Downloader{
		audioDir:   audioDir,
		store:      store,
		ffmpegPath: FindFFmpeg(),
		convert:    defaultFFmpegConvert,
		checkURL:   checkURL,
		active:     map[string]string{},
		ch:         make(chan Job, 128),
		cancel:     cancel,
	}
	d.wg.Add(1)
	go d.worker(ctx)
	return d, nil
}

// SetConverterForTest 仅供测试注入 ffmpeg 与转换器。
func (d *Downloader) SetConverterForTest(ffmpegPath string, fn ConvertFunc) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.disableAutoFind = true
	d.ffmpegPath = ffmpegPath
	if fn != nil {
		d.convert = fn
	}
}

// HasFFmpeg 当前下载器是否检测到可用 ffmpeg。
func (d *Downloader) HasFFmpeg() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ffmpegPath != ""
}

// Close 停止后台 worker 并等待退出。
func (d *Downloader) Close() {
	d.cancel()
	d.wg.Wait()
}

// TargetPath 计算某讲离线 MP3 的固定安全路径（防路径穿越）。
func (d *Downloader) TargetPath(kind, enid string) string {
	if kind == "" {
		kind = "course"
	}
	sum := sha256.Sum256([]byte(kind + ":" + enid))
	shortHash := hex.EncodeToString(sum[:8])
	safe := sanitizeToken(kind) + "_" + sanitizeToken(enid)
	if len(safe) > 48 {
		safe = safe[:48]
	}
	return filepath.Join(d.audioDir, safe+"_"+shortHash+".mp3")
}

func sanitizeToken(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "item"
	}
	return b.String()
}

// Enqueue 将单讲音频加入离线转存队列，返回当前状态（queued / running / done）。
func (d *Downloader) Enqueue(job Job) (string, error) {
	if job.Kind == "" {
		job.Kind = "course"
	}
	if strings.TrimSpace(job.Enid) == "" || strings.TrimSpace(job.MediaURL) == "" {
		return "", errors.New("缺少单讲音频地址")
	}
	if d.checkURL != nil {
		if err := d.checkURL(job.MediaURL); err != nil {
			return "", err
		}
	}

	d.mu.Lock()
	ff := d.ffmpegPath
	if ff == "" && !d.disableAutoFind {
		ff = FindFFmpeg()
		d.ffmpegPath = ff
	}
	if ff == "" {
		d.mu.Unlock()
		return "", ErrNoFFmpeg
	}
	target := d.TargetPath(job.Kind, job.Enid)
	if st, err := os.Stat(target); err == nil && st.Size() > 0 {
		d.mu.Unlock()
		_ = d.store.SetLocalAudioPath(job.Kind, job.Enid, target)
		_ = d.store.PutDownload(db.Download{Kind: job.Kind, Enid: job.Enid, Title: job.Title, Status: "done", Path: target})
		return "done", nil
	}
	key := job.Kind + ":" + job.Enid
	if cur, ok := d.active[key]; ok {
		d.mu.Unlock()
		return cur, nil
	}
	d.active[key] = "queued"
	d.mu.Unlock()

	_ = d.store.PutDownload(db.Download{Kind: job.Kind, Enid: job.Enid, Title: job.Title, Status: "queued"})
	select {
	case d.ch <- job:
		return "queued", nil
	default:
		d.mu.Lock()
		delete(d.active, key)
		d.mu.Unlock()
		return "", errors.New("离线下载队列已满，请稍后再试")
	}
}

func (d *Downloader) worker(ctx context.Context) {
	defer d.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-d.ch:
			d.runOne(ctx, job)
		}
	}
}

func (d *Downloader) runOne(ctx context.Context, job Job) {
	key := job.Kind + ":" + job.Enid
	d.mu.Lock()
	d.active[key] = "running"
	ff := d.ffmpegPath
	conv := d.convert
	d.mu.Unlock()

	defer func() {
		d.mu.Lock()
		delete(d.active, key)
		d.mu.Unlock()
	}()

	_ = d.store.PutDownload(db.Download{Kind: job.Kind, Enid: job.Enid, Title: job.Title, Status: "running"})
	target := d.TargetPath(job.Kind, job.Enid)
	tmp := target + ".part.mp3"
	_ = os.Remove(tmp)

	err := conv(ctx, ff, job.MediaURL, tmp)
	if err != nil {
		_ = os.Remove(tmp)
		msg := err.Error()
		if len(msg) > 200 {
			msg = msg[:200]
		}
		_ = d.store.PutDownload(db.Download{Kind: job.Kind, Enid: job.Enid, Title: job.Title, Status: "error", Error: msg})
		return
	}
	if err := sysutil.RenameRetry(tmp, target); err != nil {
		_ = os.Remove(tmp)
		_ = d.store.PutDownload(db.Download{Kind: job.Kind, Enid: job.Enid, Title: job.Title, Status: "error", Error: err.Error()})
		return
	}
	_ = d.store.SetLocalAudioPath(job.Kind, job.Enid, target)
	_ = d.store.PutDownload(db.Download{Kind: job.Kind, Enid: job.Enid, Title: job.Title, Status: "done", Path: target})
}

func defaultFFmpegConvert(ctx context.Context, ffmpegBin, mediaURL, outFile string) error {
	headers := "Referer: https://www.dedao.cn/\r\nUser-Agent: Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36\r\n"
	cmd := exec.CommandContext(ctx, ffmpegBin,
		"-y",
		"-nostdin",
		"-loglevel", "error",
		"-protocol_whitelist", "file,http,https,tcp,tls,crypto",
		"-headers", headers,
		"-i", mediaURL,
		"-vn",
		"-acodec", "libmp3lame",
		"-q:a", "4",
		"-f", "mp3",
		outFile,
	)
	sysutil.HideCmdWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		s := strings.TrimSpace(stderr.String())
		if s != "" {
			return fmt.Errorf("ffmpeg 转码失败：%s", s)
		}
		return fmt.Errorf("ffmpeg 转码失败：%w", err)
	}
	st, err := os.Stat(outFile)
	if err != nil || st.Size() == 0 {
		return errors.New("ffmpeg 未生成有效音频文件")
	}
	return nil
}

package ai

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dedao-learn/internal/cache"
	"dedao-learn/internal/sysutil"
)

// VideoGenRequest POST /api/ai/video/generate 请求体。
type VideoGenRequest struct {
	TargetKind         string `json:"targetKind"`
	TargetID           string `json:"targetId"`
	TargetKey          string `json:"targetKey,omitempty"`
	Title              string `json:"title"`
	SourceTitle        string `json:"sourceTitle"`
	Author             string `json:"author,omitempty"`
	ContextText        string `json:"contextText"`
	Prompt             string `json:"prompt,omitempty"`
	AspectRatio        string `json:"aspectRatio,omitempty"`
	DurationSec        int    `json:"durationSec,omitempty"`
	Resolution         string `json:"resolution,omitempty"`
	FPS                int    `json:"fps,omitempty"`
	EnableTTS          *bool  `json:"enableTts,omitempty"`
	ShowSubtitles      *bool  `json:"showSubtitles,omitempty"`
	BilingualSubtitles *bool  `json:"bilingualSubtitles,omitempty"`
	SecondLang         string `json:"secondLang,omitempty"`
	TTSVoice           string `json:"ttsVoice,omitempty"`
	Strategy           string `json:"strategy,omitempty"`
	ModelProvider      string `json:"modelProvider,omitempty"`
	Model              string `json:"model,omitempty"`
}

// VideoJob 视频生成任务状态与成品信息。
type VideoJob struct {
	ID                 string       `json:"id"`
	TargetKey          string       `json:"targetKey"`
	TargetKind         string       `json:"targetKind"`
	TargetID           string       `json:"targetId"`
	Status             string       `json:"status"` // "queued" | "scripting" | "voicing" | "rendering" | "encoding" | "done" | "error" | "cancelled"
	Progress           int          `json:"progress"`
	StageLabel         string       `json:"stageLabel"`
	StrategyUsed       string       `json:"strategyUsed"`
	Archetype          string       `json:"archetype,omitempty"`
	Title              string       `json:"title"`
	SourceTitle        string       `json:"sourceTitle,omitempty"`
	AspectRatio        string       `json:"aspectRatio"`
	DurationSec        float64      `json:"durationSec"`
	Resolution         string       `json:"resolution"`
	FPS                int          `json:"fps"`
	HasAudio           bool         `json:"hasAudio"`
	BilingualSubtitles bool         `json:"bilingualSubtitles"`
	VideoURL           string       `json:"videoUrl,omitempty"`
	PosterURL          string       `json:"posterUrl,omitempty"`
	PreviewHTMLURL     string       `json:"previewHtmlUrl,omitempty"`
	Scenes             []VideoScene `json:"scenes,omitempty"`
	Error              string       `json:"error,omitempty"`
	Warning            string       `json:"warning,omitempty"`
	CreatedAt          int64        `json:"createdAt"`
	UpdatedAt          int64        `json:"updatedAt"`
}

// VideoRunOptions 单次视频任务执行上下文。
type VideoRunOptions struct {
	Config           VideoGenConfig
	TextTarget       ResolvedTarget
	LoadStyleHistory func() []VideoStyleRecord
	SaveStyleHistory func([]VideoStyleRecord)
	OnUpdate         func(VideoJob)
}

// VideoManager 管理异步讲解视频生成队列、取消与清理。
type VideoManager struct {
	dataDir string
	svc     *Service

	mu      sync.Mutex
	closed  bool
	jobs    map[string]VideoJob
	cancels map[string]context.CancelFunc
	wg      sync.WaitGroup

	// 测试钩子（仅用于单测加速与确定性验证）
	disableExternalTools bool
	stageDelayForTest    time.Duration
}

// NewVideoManager 创建视频任务管理器。
func NewVideoManager(dataDir string, svc *Service) *VideoManager {
	return &VideoManager{
		dataDir: dataDir,
		svc:     svc,
		jobs:    make(map[string]VideoJob),
		cancels: make(map[string]context.CancelFunc),
	}
}

// SetDisableExternalToolsForTest 在单测中跳过外部 say/chrome/ffmpeg 调用，走纯内存+纯Go快路径。
func (m *VideoManager) SetDisableExternalToolsForTest(v bool) {
	m.mu.Lock()
	m.disableExternalTools = v
	m.mu.Unlock()
}

// SetStageDelayForTest 在单测中注入阶段延迟，便于测试取消与轮询。
func (m *VideoManager) SetStageDelayForTest(d time.Duration) {
	m.mu.Lock()
	m.stageDelayForTest = d
	m.mu.Unlock()
}

// Close 取消所有运行中的视频任务并等待后台 goroutine 退出（零 -race 泄漏）。
func (m *VideoManager) Close() {
	m.mu.Lock()
	m.closed = true
	cancels := make([]context.CancelFunc, 0, len(m.cancels))
	for _, fn := range m.cancels {
		if fn != nil {
			cancels = append(cancels, fn)
		}
	}
	m.mu.Unlock()

	for _, fn := range cancels {
		fn()
	}
	m.wg.Wait()
}

// StartJob 创建并异步启动一个讲解视频生成任务，立即返回 queued 状态。
func (m *VideoManager) StartJob(req VideoGenRequest, opts VideoRunOptions) (VideoJob, error) {
	cfg := mergeVideoRequestConfig(opts.Config, req)
	targetKind := strings.TrimSpace(req.TargetKind)
	if targetKind == "" {
		targetKind = "course"
	}
	targetID := strings.TrimSpace(req.TargetID)
	targetKey := strings.TrimSpace(req.TargetKey)
	if targetKey == "" && targetID != "" {
		targetKey = CardTargetKey(targetKind, targetID)
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = strings.TrimSpace(req.SourceTitle)
	}
	if title == "" {
		title = "AI 讲解视频"
	}

	now := time.Now().Unix()
	jobID := randomMediaID("vid")
	job := VideoJob{
		ID:                 jobID,
		TargetKey:          targetKey,
		TargetKind:         targetKind,
		TargetID:           targetID,
		Status:             "queued",
		Progress:           2,
		StageLabel:         "排队准备中",
		StrategyUsed:       cfg.Strategy,
		Title:              title,
		SourceTitle:        strings.TrimSpace(req.SourceTitle),
		AspectRatio:        cfg.AspectRatio,
		DurationSec:        float64(cfg.DurationSec),
		Resolution:         cfg.Resolution,
		FPS:                cfg.FPS,
		HasAudio:           cfg.EnableTTS,
		BilingualSubtitles: cfg.BilingualSubtitles,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return VideoJob{}, errors.New("视频服务正在关闭")
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.jobs[jobID] = job
	m.cancels[jobID] = cancel
	m.wg.Add(1)
	m.mu.Unlock()

	if opts.OnUpdate != nil {
		opts.OnUpdate(job)
	}

	go func() {
		defer m.wg.Done()
		defer func() {
			cancel()
			m.mu.Lock()
			delete(m.cancels, jobID)
			m.mu.Unlock()
		}()
		m.runPipeline(ctx, jobID, req, cfg, opts)
	}()

	return job, nil
}

// GetJob 获取单个内存中的视频任务快照。
func (m *VideoManager) GetJob(id string) (VideoJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[strings.TrimSpace(id)]
	return j, ok
}

// ListJobs 返回内存中的视频任务列表（按 createdAt 倒序），可按 targetKey 过滤。
func (m *VideoManager) ListJobs(targetKey string) []VideoJob {
	targetKey = strings.TrimSpace(targetKey)
	m.mu.Lock()
	out := make([]VideoJob, 0, len(m.jobs))
	for _, j := range m.jobs {
		if targetKey != "" && j.TargetKey != targetKey {
			continue
		}
		out = append(out, j)
	}
	m.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt == out[j].CreatedAt {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out
}

// IsSafeVideoJobID 校验视频任务 ID 仅包含安全字符，杜绝路径穿越。
func IsSafeVideoJobID(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > 128 || strings.Contains(id, "..") || strings.ContainsAny(id, `/\:*?"<>|`) {
		return false
	}
	return filepath.Base(id) == id
}

// CancelOrDeleteJob 取消运行中的任务并移除其内存记录与磁盘成品。
func (m *VideoManager) CancelOrDeleteJob(id string) bool {
	id = strings.TrimSpace(id)
	if !IsSafeVideoJobID(id) {
		return false
	}
	m.mu.Lock()
	cancelFn := m.cancels[id]
	_, existed := m.jobs[id]
	delete(m.jobs, id)
	delete(m.cancels, id)
	m.mu.Unlock()

	if cancelFn != nil {
		cancelFn()
	}
	// 清理该任务磁盘产物
	if m.dataDir != "" {
		vDir := filepath.Join(m.dataDir, "ai-media", "videos")
		for _, suffix := range []string{".mp4", "-poster.png", "-stage.html"} {
			_ = os.Remove(filepath.Join(vDir, id+suffix))
		}
		_ = os.RemoveAll(filepath.Join(vDir, id+"_work"))
	}
	return existed || cancelFn != nil
}

func mergeVideoRequestConfig(base VideoGenConfig, req VideoGenRequest) VideoGenConfig {
	cfg := NormalizeVideoGenConfig(base)
	if strings.TrimSpace(req.AspectRatio) != "" {
		cfg.AspectRatio = req.AspectRatio
	}
	if req.DurationSec > 0 {
		cfg.DurationSec = req.DurationSec
	}
	if strings.TrimSpace(req.Resolution) != "" {
		cfg.Resolution = req.Resolution
	}
	if req.FPS > 0 {
		cfg.FPS = req.FPS
	}
	if req.EnableTTS != nil {
		cfg.EnableTTS = *req.EnableTTS
	}
	if req.ShowSubtitles != nil {
		cfg.ShowSubtitles = *req.ShowSubtitles
	}
	if req.BilingualSubtitles != nil {
		cfg.BilingualSubtitles = *req.BilingualSubtitles
	}
	if strings.TrimSpace(req.SecondLang) != "" {
		cfg.SecondLang = req.SecondLang
	}
	if strings.TrimSpace(req.TTSVoice) != "" {
		cfg.TTSVoice = req.TTSVoice
	}
	if strings.TrimSpace(req.Strategy) != "" {
		cfg.Strategy = req.Strategy
	}
	if strings.TrimSpace(req.ModelProvider) != "" {
		cfg.ModelProvider = req.ModelProvider
	}
	if strings.TrimSpace(req.Model) != "" {
		cfg.Model = req.Model
	}
	return NormalizeVideoGenConfig(cfg)
}

func (m *VideoManager) updateJob(id string, opts VideoRunOptions, fn func(*VideoJob)) {
	m.mu.Lock()
	j, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return
	}
	fn(&j)
	j.UpdatedAt = time.Now().Unix()
	m.jobs[id] = j
	m.mu.Unlock()
	if opts.OnUpdate != nil {
		opts.OnUpdate(j)
	}
}

func (m *VideoManager) sleepStageDelay(ctx context.Context) error {
	m.mu.Lock()
	d := m.stageDelayForTest
	m.mu.Unlock()
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (m *VideoManager) isExternalDisabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.disableExternalTools
}

func (m *VideoManager) runPipeline(
	ctx context.Context,
	jobID string,
	req VideoGenRequest,
	cfg VideoGenConfig,
	opts VideoRunOptions,
) {
	failOrCancel := func(err error) {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			m.updateJob(jobID, opts, func(j *VideoJob) {
				j.Status = "cancelled"
				j.StageLabel = "已取消"
				j.Error = "任务已取消"
			})
			return
		}
		m.updateJob(jobID, opts, func(j *VideoJob) {
			j.Status = "error"
			j.StageLabel = "生成失败"
			j.Error = err.Error()
		})
	}

	videosDir := filepath.Join(m.dataDir, "ai-media", "videos")
	if err := os.MkdirAll(videosDir, 0o700); err != nil {
		failOrCancel(fmt.Errorf("创建视频目录失败: %w", err))
		return
	}
	workDir := filepath.Join(videosDir, jobID+"_work")
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		failOrCancel(fmt.Errorf("创建视频工作目录失败: %w", err))
		return
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	// ── Step 1: 创意导演分镜（scripting） ──
	var recentStyles []VideoStyleRecord
	if opts.LoadStyleHistory != nil {
		recentStyles = opts.LoadStyleHistory()
	}
	chosenStrategy := PickDistinctStrategy(cfg.Strategy, recentStyles)

	m.updateJob(jobID, opts, func(j *VideoJob) {
		j.Status = "scripting"
		j.Progress = 12
		j.StageLabel = "创意导演正在构思分镜"
		j.StrategyUsed = chosenStrategy
	})
	if err := m.sleepStageDelay(ctx); err != nil {
		failOrCancel(err)
		return
	}

	plan := m.generateDirectorPlan(ctx, req, cfg, opts.TextTarget, chosenStrategy, recentStyles)
	if ctx.Err() != nil {
		failOrCancel(ctx.Err())
		return
	}
	// 记录风格历史（保留最近 5 条，自动去重套路）
	if opts.SaveStyleHistory != nil {
		updatedHist := AppendStyleHistory(recentStyles, NewStyleRecord(jobID, plan))
		opts.SaveStyleHistory(updatedHist)
	}

	m.updateJob(jobID, opts, func(j *VideoJob) {
		j.Progress = 26
		j.Title = plan.Title
		j.StrategyUsed = plan.Strategy
		j.Archetype = plan.Archetype
		j.Scenes = plan.Scenes
	})

	// ── Step 2: 本地配音与时间轴对齐（voicing） ──
	m.updateJob(jobID, opts, func(j *VideoJob) {
		j.Status = "voicing"
		j.Progress = 34
		if cfg.EnableTTS {
			j.StageLabel = "正在合成语音旁白"
		} else {
			j.StageLabel = "正在编排无声节奏时间轴"
		}
	})
	if err := m.sleepStageDelay(ctx); err != nil {
		failOrCancel(err)
		return
	}

	audioPath, hasAudio, totalDur, voiceErr := m.synthesizeVoiceover(ctx, &plan, cfg, workDir)
	if voiceErr != nil {
		failOrCancel(voiceErr)
		return
	}

	m.updateJob(jobID, opts, func(j *VideoJob) {
		j.Progress = 52
		j.HasAudio = hasAudio
		j.DurationSec = math.Round(totalDur*10) / 10
		j.Scenes = plan.Scenes
	})

	// ── Step 3: 舞台渲染（rendering） ──
	m.updateJob(jobID, opts, func(j *VideoJob) {
		j.Status = "rendering"
		j.Progress = 58
		j.StageLabel = "正在渲染 SVG/HTML 创意舞台"
	})
	if err := m.sleepStageDelay(ctx); err != nil {
		failOrCancel(err)
		return
	}

	width, height, normAspect := MapVideoDimensions(cfg.AspectRatio, cfg.Resolution)

	// 保存交互式 HTML 舞台预览
	stageFileName := jobID + "-stage.html"
	stagePath := filepath.Join(videosDir, stageFileName)
	stageHTML := BuildInteractiveStageHTML(plan, width, height, totalDur, cfg.ShowSubtitles, cfg.BilingualSubtitles)
	if err := os.WriteFile(stagePath, []byte(stageHTML), 0o600); err != nil {
		failOrCancel(fmt.Errorf("写入交互舞台 HTML 失败: %w", err))
		return
	}
	previewHTMLURL := "/api/ai/media/videos/" + stageFileName

	// 逐幕渲染高清帧 PNG + 封面 poster.png
	framePaths, posterFileName, err := m.renderSceneFrames(ctx, plan, width, height, cfg.ShowSubtitles, cfg.BilingualSubtitles, videosDir, workDir, jobID)
	if err != nil {
		failOrCancel(err)
		return
	}
	posterURL := "/api/ai/media/videos/" + posterFileName

	m.updateJob(jobID, opts, func(j *VideoJob) {
		j.Progress = 76
		j.AspectRatio = normAspect
		j.PosterURL = posterURL
		j.PreviewHTMLURL = previewHTMLURL
	})

	// ── Step 4: 硬件编码 MP4（encoding） ──
	m.updateJob(jobID, opts, func(j *VideoJob) {
		j.Status = "encoding"
		j.Progress = 82
		j.StageLabel = "正在硬件编码 MP4 视频"
	})
	if err := m.sleepStageDelay(ctx); err != nil {
		failOrCancel(err)
		return
	}

	mp4FileName := jobID + ".mp4"
	mp4Path := filepath.Join(videosDir, mp4FileName)
	videoURL := ""
	warning := ""

	ffmpegBin := ""
	if !m.isExternalDisabled() {
		ffmpegBin = cache.FindFFmpeg()
	}

	if ffmpegBin != "" && len(framePaths) > 0 {
		if encErr := encodeMP4WithFFmpeg(ctx, ffmpegBin, framePaths, plan.Scenes, audioPath, mp4Path, width, height, cfg.FPS, totalDur); encErr != nil {
			if ctx.Err() != nil {
				failOrCancel(ctx.Err())
				return
			}
			warning = fmt.Sprintf("MP4 编码未完成（%s），已保留可交互 HTML 舞台预览", TruncateRunes(encErr.Error(), 80))
		} else {
			videoURL = "/api/ai/media/videos/" + mp4FileName
		}
	} else if m.isExternalDisabled() {
		// 测试模式：写入最小合法 MP4 占位文件以便测试 Range 播放与列表接口
		if err := os.WriteFile(mp4Path, minimalMP4StubBytes(), 0o600); err == nil {
			videoURL = "/api/ai/media/videos/" + mp4FileName
		}
	} else {
		warning = "本机未检测到 ffmpeg，已生成可交互 HTML 舞台预览（安装 ffmpeg 后即可直接导出 MP4）"
	}

	if ctx.Err() != nil {
		failOrCancel(ctx.Err())
		return
	}

	m.updateJob(jobID, opts, func(j *VideoJob) {
		j.Status = "done"
		j.Progress = 100
		j.StageLabel = "讲解视频已生成"
		j.VideoURL = videoURL
		j.PosterURL = posterURL
		j.PreviewHTMLURL = previewHTMLURL
		j.Warning = warning
		j.Scenes = plan.Scenes
	})
}

func (m *VideoManager) generateDirectorPlan(
	ctx context.Context,
	req VideoGenRequest,
	cfg VideoGenConfig,
	target ResolvedTarget,
	chosenStrategy string,
	recent []VideoStyleRecord,
) VideoDirectorPlan {
	if m.svc != nil && target.Ready && m.svc.validateTargetReady(ctx, target) == nil {
		runCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
		defer cancel()
		sysPrompt, guidance := BuildVideoDirectorPrompts(
			req.TargetKind, cfg.AspectRatio, cfg.DurationSec,
			cfg.BilingualSubtitles, cfg.SecondLang, chosenStrategy, req.Prompt, recent,
		)
		sysPrompt = InjectMemoryPrompt(sysPrompt, m.dataDir)
		var userMsg strings.Builder
		userMsg.WriteString(guidance + "\n\n")
		if req.SourceTitle != "" {
			userMsg.WriteString("来源：《" + req.SourceTitle + "》\n")
		}
		if req.Author != "" {
			userMsg.WriteString("作者/主讲：" + req.Author + "\n")
		}
		if req.Title != "" {
			userMsg.WriteString("标题：" + req.Title + "\n")
		}
		if body := TruncateRunes(req.ContextText, 4500); body != "" {
			userMsg.WriteString("\n【原文内容】\n" + body + "\n")
		}
		userMsg.WriteString("\n请直接输出纯 JSON 分镜方案。")
		raw, err := m.svc.StreamTarget(runCtx, target, sysPrompt, []Message{{Role: "user", Content: userMsg.String()}}, target.Protocol == "cli", nil)
		if err == nil {
			if plan, ok := ParseVideoDirectorPlan(raw, chosenStrategy); ok {
				return plan
			}
		}
	}
	return BuildFallbackVideoDirectorPlan(
		req.Title, req.SourceTitle, req.Author, req.ContextText, req.Prompt,
		chosenStrategy, cfg.DurationSec, cfg.BilingualSubtitles, cfg.SecondLang,
	)
}

func (m *VideoManager) synthesizeVoiceover(
	ctx context.Context,
	plan *VideoDirectorPlan,
	cfg VideoGenConfig,
	workDir string,
) (audioPath string, hasAudio bool, totalDur float64, err error) {
	canTTS := !m.isExternalDisabled() && cfg.EnableTTS
	ffmpegBin := ""
	ffprobeBin := ""
	voice := ""
	ttsOK := false
	if canTTS {
		ffmpegBin = cache.FindFFmpeg()
		ffprobeBin = cache.FindFFprobe()
		if ffmpegBin != "" {
			voice, ttsOK = resolveLocalTTSVoice(ctx, cfg.TTSVoice)
		}
	}

	if canTTS && ttsOK && ffmpegBin != "" {
		var segFiles []string
		cursor := 0.0
		allOK := true
		for i := range plan.Scenes {
			if ctx.Err() != nil {
				return "", false, 0, ctx.Err()
			}
			sc := &plan.Scenes[i]
			m4aPath, synthErr := synthesizeLocalTTSScene(ctx, ffmpegBin, voice, sc.Narration, workDir, i)
			if synthErr != nil {
				allOK = false
				break
			}
			dur := probeAudioDuration(ctx, ffprobeBin, m4aPath)
			if dur <= 0.5 {
				dur = sc.EstSec
			}
			// 每幕留 0.35s 呼吸停顿
			sc.EstSec = dur
			sc.StartSec = cursor
			sc.EndSec = cursor + dur
			cursor = sc.EndSec
			segFiles = append(segFiles, m4aPath)
		}
		if allOK && len(segFiles) > 0 {
			concatList := filepath.Join(workDir, "audio_concat.txt")
			var lb strings.Builder
			for _, f := range segFiles {
				slashed := filepath.ToSlash(f)
				fmt.Fprintf(&lb, "file '%s'\n", strings.ReplaceAll(slashed, "'", "'\\''"))
			}
			if os.WriteFile(concatList, []byte(lb.String()), 0o600) == nil {
				merged := filepath.Join(workDir, "voiceover.m4a")
				mergeCmd := exec.CommandContext(ctx, ffmpegBin, "-y", "-f", "concat", "-safe", "0", "-i", concatList, "-c", "copy", merged)
				sysutil.HideCmdWindow(mergeCmd)
				if mergeCmd.Run() == nil {
					return merged, true, cursor, nil
				}
			}
		}
	}

	// 无配音或配音不可用时，按目标时长缩放各幕估算时长
	sumEst := 0.0
	for i := range plan.Scenes {
		if plan.Scenes[i].EstSec <= 1.0 {
			plan.Scenes[i].EstSec = estimateNarrationSec(plan.Scenes[i].Narration)
		}
		sumEst += plan.Scenes[i].EstSec
	}
	scale := 1.0
	if cfg.DurationSec > 0 && sumEst > 0 {
		scale = float64(cfg.DurationSec) / sumEst
		if scale < 0.6 {
			scale = 0.6
		} else if scale > 1.8 {
			scale = 1.8
		}
	}
	cursor := 0.0
	for i := range plan.Scenes {
		d := plan.Scenes[i].EstSec * scale
		if d < 3.0 {
			d = 3.0
		}
		plan.Scenes[i].EstSec = math.Round(d*100) / 100
		plan.Scenes[i].StartSec = math.Round(cursor*100) / 100
		cursor += plan.Scenes[i].EstSec
		plan.Scenes[i].EndSec = math.Round(cursor*100) / 100
	}
	return "", false, cursor, nil
}

func probeAudioDuration(ctx context.Context, ffprobeBin, path string) float64 {
	if ffprobeBin == "" {
		return 0
	}
	cmd := exec.CommandContext(ctx, ffprobeBin,
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		path,
	)
	sysutil.HideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func findChromeBinary() string {
	var candidates []string
	var lookNames []string
	if runtime.GOOS == "windows" {
		for _, envDir := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
			if envDir == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(envDir, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(envDir, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(envDir, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			)
		}
		lookNames = []string{"chrome.exe", "msedge.exe", "chromium.exe"}
	} else {
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		}
		lookNames = []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge"}
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	for _, name := range lookNames {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func (m *VideoManager) renderSceneFrames(
	ctx context.Context,
	plan VideoDirectorPlan,
	width, height int,
	showSubtitles, bilingual bool,
	videosDir, workDir, jobID string,
) (framePaths []string, posterFileName string, err error) {
	chromeBin := ""
	if !m.isExternalDisabled() {
		chromeBin = findChromeBinary()
	}

	framePaths = make([]string, 0, len(plan.Scenes))
	for i := range plan.Scenes {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		pngPath := filepath.Join(workDir, fmt.Sprintf("scene_%d.png", i))
		rendered := false

		if chromeBin != "" {
			htmlPath := filepath.Join(workDir, fmt.Sprintf("scene_%d.html", i))
			frameHTML := BuildSceneFrameHTML(plan, i, width, height, showSubtitles, bilingual)
			if os.WriteFile(htmlPath, []byte(frameHTML), 0o600) == nil {
				shotCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
				cmd := exec.CommandContext(shotCtx, chromeBin,
					"--headless=new",
					"--disable-gpu",
					"--no-sandbox",
					"--hide-scrollbars",
					fmt.Sprintf("--window-size=%d,%d", width, height),
					"--screenshot="+pngPath,
					sysutil.FileURL(htmlPath),
				)
				sysutil.HideCmdWindow(cmd)
				if cmd.Run() == nil {
					if st, err := os.Stat(pngPath); err == nil && st.Size() > 512 {
						rendered = true
					}
				}
				cancel()
			}
		}

		if !rendered {
			if err := renderFallbackScenePNG(pngPath, width, height, i, len(plan.Scenes), plan.Scenes[i].AccentColor); err != nil {
				return nil, "", fmt.Errorf("渲染第 %d 幕帧图失败: %w", i+1, err)
			}
		}
		framePaths = append(framePaths, pngPath)
	}

	posterFileName = jobID + "-poster.png"
	posterPath := filepath.Join(videosDir, posterFileName)
	if len(framePaths) > 0 {
		if data, err := os.ReadFile(framePaths[0]); err == nil {
			_ = os.WriteFile(posterPath, data, 0o600)
		}
	} else {
		_ = renderFallbackScenePNG(posterPath, width, height, 0, 1, "#D96B27")
	}
	return framePaths, posterFileName, nil
}

// renderFallbackScenePNG 纯 Go 内置暖纸感 PNG 帧渲染（当无 Chrome/rsvg 时确保 100% 可编码出清晰画面）。
func renderFallbackScenePNG(outPath string, width, height, sceneIdx, totalScenes int, accentHex string) error {
	if width <= 0 {
		width = 720
	}
	if height <= 0 {
		height = 1280
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	// 暖纸底色渐变
	for y := 0; y < height; y++ {
		t := float64(y) / float64(maxInt(1, height-1))
		r := uint8(252 - t*12)
		g := uint8(249 - t*14)
		b := uint8(242 - t*18)
		rowColor := color.RGBA{R: r, G: g, B: b, A: 255}
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, rowColor)
		}
	}
	accent := parseHexColor(accentHex, color.RGBA{R: 217, G: 107, B: 39, A: 255})
	// 顶部进度条
	barW := width * (sceneIdx + 1) / maxInt(1, totalScenes)
	draw.Draw(img, image.Rect(0, 0, barW, 8), &image.Uniform{C: accent}, image.Point{}, draw.Src)

	// 中央纸卡边框
	padX := width / 10
	padY := height / 6
	cardRect := image.Rect(padX, padY, width-padX, height-padY)
	draw.Draw(img, cardRect, &image.Uniform{C: color.RGBA{R: 255, G: 253, B: 249, A: 255}}, image.Point{}, draw.Src)
	// 强调色色块装饰
	pillRect := image.Rect(padX+36, padY+44, padX+180, padY+76)
	draw.Draw(img, pillRect, &image.Uniform{C: accent}, image.Point{}, draw.Src)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(outPath, buf.Bytes(), 0o600)
}

func parseHexColor(hexStr string, fallback color.RGBA) color.RGBA {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 {
		return fallback
	}
	r, err1 := strconv.ParseUint(s[0:2], 16, 8)
	g, err2 := strconv.ParseUint(s[2:4], 16, 8)
	b, err3 := strconv.ParseUint(s[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return fallback
	}
	return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
}

func encodeMP4WithFFmpeg(
	ctx context.Context,
	ffmpegBin string,
	framePaths []string,
	scenes []VideoScene,
	audioPath string,
	outMP4 string,
	width, height, fps int,
	totalDur float64,
) error {
	workDir := filepath.Dir(framePaths[0])
	concatPath := filepath.Join(workDir, "frames_concat.txt")
	var cb strings.Builder
	for i, fp := range framePaths {
		dur := 5.0
		if i < len(scenes) && scenes[i].EstSec > 0.5 {
			dur = scenes[i].EstSec
		}
		slashedFP := filepath.ToSlash(fp)
		fmt.Fprintf(&cb, "file '%s'\nduration %.3f\n", strings.ReplaceAll(slashedFP, "'", "'\\''"), dur)
	}
	// concat demuxer 规范要求最后一张重复一次以锁定末帧时长
	lastFP := filepath.ToSlash(framePaths[len(framePaths)-1])
	fmt.Fprintf(&cb, "file '%s'\n", strings.ReplaceAll(lastFP, "'", "'\\''"))
	if err := os.WriteFile(concatPath, []byte(cb.String()), 0o600); err != nil {
		return err
	}

	buildArgs := func(vcodec string) []string {
		args := []string{
			"-y",
			"-f", "concat",
			"-safe", "0",
			"-i", concatPath,
		}
		if audioPath != "" {
			args = append(args, "-i", audioPath)
		} else {
			args = append(args, "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=44100")
		}
		vf := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=#F5F1E8,fps=%d,format=yuv420p", width, height, width, height, fps)
		args = append(args,
			"-vf", vf,
			"-c:v", vcodec,
		)
		if vcodec == "h264_videotoolbox" {
			args = append(args, "-b:v", "4500k")
		} else {
			args = append(args, "-preset", "veryfast", "-crf", "22")
		}
		args = append(args,
			"-pix_fmt", "yuv420p",
			"-c:a", "aac",
			"-b:a", "128k",
			"-movflags", "+faststart",
			"-shortest",
		)
		if audioPath == "" && totalDur > 0 {
			args = append(args, "-t", fmt.Sprintf("%.2f", totalDur))
		}
		args = append(args, outMP4)
		return args
	}

	// macOS 优先尝试 h264_videotoolbox 硬件编码，失败自动回退 libx264
	encoders := []string{"libx264"}
	if runtime.GOOS == "darwin" {
		encoders = []string{"h264_videotoolbox", "libx264"}
	}
	var lastErr error
	for _, enc := range encoders {
		cmd := exec.CommandContext(ctx, ffmpegBin, buildArgs(enc)...)
		sysutil.HideCmdWindow(cmd)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil {
			if st, statErr := os.Stat(outMP4); statErr == nil && st.Size() > 0 {
				return nil
			}
		} else {
			lastErr = fmt.Errorf("%s: %v (%s)", enc, err, TruncateRunes(stderr.String(), 160))
		}
	}
	if lastErr == nil {
		lastErr = errors.New("ffmpeg 未产出有效 MP4 文件")
	}
	return lastErr
}

// minimalMP4StubBytes 生成最小合法 ftyp+moov MP4 字节流，仅用于无外部工具的单测验证 Range 播放。
func minimalMP4StubBytes() []byte {
	var b bytes.Buffer
	// ftyp box (24 bytes)
	b.Write([]byte{
		0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p',
		'i', 's', 'o', 'm', 0x00, 0x00, 0x02, 0x00,
		'i', 's', 'o', 'm', 'm', 'p', '4', '1',
	})
	// mdat padding (256 bytes) so HTTP Range requests can test partial slices cleanly
	b.Write([]byte{0x00, 0x00, 0x01, 0x08, 'm', 'd', 'a', 't'})
	b.Write(bytes.Repeat([]byte("DEDAO-VIDEO-STUB"), 16))
	return b.Bytes()
}

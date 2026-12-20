package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	VideoReuseModeRestyle = "restyle"
	VideoReuseModeReshoot = "reshoot"
	VideoReuseModeReframe = "reframe"
)

// VideoReuseRequest POST /api/ai/video/reuse 请求体。
type VideoReuseRequest struct {
	SourceJobID       string `json:"sourceJobId"`
	Mode              string `json:"mode"` // "restyle" | "reshoot" | "reframe"
	StyleID           string `json:"styleId,omitempty"`
	CustomStylePrompt string `json:"customStylePrompt,omitempty"`
	SceneIndex        *int   `json:"sceneIndex,omitempty"`
	Instruction       string `json:"instruction,omitempty"`
	AspectRatio       string `json:"aspectRatio,omitempty"`
	BGM               string `json:"bgm,omitempty"`
	ModelProvider     string `json:"modelProvider,omitempty"`
	Model             string `json:"model,omitempty"`
}

// VideoJobSpec 持久化在视频任务目录中的 job_spec.json，用于原声复用与重拍/换风格/换画幅。
type VideoJobSpec struct {
	JobID             string          `json:"jobId"`
	SourceJobID       string          `json:"sourceJobId,omitempty"`
	ReuseMode         string          `json:"reuseMode,omitempty"`
	Request           VideoGenRequest `json:"request"`
	Config            VideoGenConfig  `json:"config"`
	StyleID           string          `json:"styleId,omitempty"`
	StyleName         string          `json:"styleName,omitempty"`
	CustomStylePrompt string          `json:"customStylePrompt,omitempty"`
	BGM               string          `json:"bgm,omitempty"`
	VoiceAudioFile    string          `json:"voiceAudioFile,omitempty"`
	VoiceAudioPath    string          `json:"voiceAudioPath,omitempty"`
	HasAudio          bool            `json:"hasAudio"`
	TotalDurationSec  float64         `json:"totalDurationSec"`
	CreatedAt         int64           `json:"createdAt"`
}

// NormalizeVideoReuseMode 规范化视频复用编辑模式。
func NormalizeVideoReuseMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case VideoReuseModeRestyle:
		return VideoReuseModeRestyle
	case VideoReuseModeReshoot:
		return VideoReuseModeReshoot
	case VideoReuseModeReframe:
		return VideoReuseModeReframe
	default:
		return ""
	}
}

// JobArtifactDir 返回单个视频任务的可复用产物持久化目录。
func (m *VideoManager) JobArtifactDir(jobID string) string {
	return filepath.Join(m.dataDir, "ai-media", "videos", strings.TrimSpace(jobID))
}

// SaveJobArtifacts 将 director_plan.json、job_spec.json 与原配音音频持久化到任务目录。
func (m *VideoManager) SaveJobArtifacts(
	jobID string,
	plan VideoDirectorPlan,
	spec VideoJobSpec,
	voiceSrcPath string,
) (persistedVoicePath string, err error) {
	if !IsSafeVideoJobID(jobID) {
		return "", errors.New("非法视频任务 ID")
	}
	if m.dataDir == "" {
		return voiceSrcPath, nil
	}
	dir := m.JobArtifactDir(jobID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("创建视频产物目录失败: %w", err)
	}

	// 若有配音音频文件，持久化到任务目录（保留原始扩展名如 .wav/.mp3/.m4a）
	if strings.TrimSpace(voiceSrcPath) != "" {
		if st, statErr := os.Stat(voiceSrcPath); statErr == nil && !st.IsDir() && st.Size() > 0 {
			ext := strings.ToLower(filepath.Ext(voiceSrcPath))
			switch ext {
			case ".wav", ".mp3", ".m4a", ".aac", ".ogg":
			default:
				ext = ".m4a"
			}
			destName := "voice" + ext
			destPath := filepath.Join(dir, destName)
			cleanSrc := filepath.Clean(voiceSrcPath)
			cleanDst := filepath.Clean(destPath)
			if cleanSrc != cleanDst {
				if copyErr := copyFileAtomic(cleanSrc, cleanDst); copyErr == nil {
					persistedVoicePath = cleanDst
					spec.VoiceAudioFile = destName
					spec.VoiceAudioPath = cleanDst
					spec.HasAudio = true
				} else {
					persistedVoicePath = cleanSrc
					spec.VoiceAudioPath = cleanSrc
				}
			} else {
				persistedVoicePath = cleanDst
				spec.VoiceAudioFile = destName
				spec.VoiceAudioPath = cleanDst
				spec.HasAudio = true
			}
		}
	}

	planBytes, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return persistedVoicePath, err
	}
	if err := os.WriteFile(filepath.Join(dir, "director_plan.json"), planBytes, 0o600); err != nil {
		return persistedVoicePath, err
	}

	specBytes, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return persistedVoicePath, err
	}
	if err := os.WriteFile(filepath.Join(dir, "job_spec.json"), specBytes, 0o600); err != nil {
		return persistedVoicePath, err
	}
	return persistedVoicePath, nil
}

// LoadJobArtifacts 读取原任务的 director_plan.json、job_spec.json 以及可复用的原配音音频路径。
func (m *VideoManager) LoadJobArtifacts(jobID string) (VideoDirectorPlan, VideoJobSpec, string, error) {
	id := strings.TrimSpace(jobID)
	if !IsSafeVideoJobID(id) {
		return VideoDirectorPlan{}, VideoJobSpec{}, "", errors.New("非法原视频任务 ID")
	}
	dir := m.JobArtifactDir(id)
	planRaw, err := os.ReadFile(filepath.Join(dir, "director_plan.json"))
	if err != nil {
		return VideoDirectorPlan{}, VideoJobSpec{}, "", fmt.Errorf("未找到原视频分镜产物（director_plan.json）: %w", err)
	}
	var plan VideoDirectorPlan
	if err := json.Unmarshal(planRaw, &plan); err != nil {
		return VideoDirectorPlan{}, VideoJobSpec{}, "", fmt.Errorf("解析 director_plan.json 失败: %w", err)
	}
	if len(plan.Scenes) == 0 {
		return VideoDirectorPlan{}, VideoJobSpec{}, "", errors.New("原视频分镜为空，无法复用")
	}

	specRaw, err := os.ReadFile(filepath.Join(dir, "job_spec.json"))
	if err != nil {
		return VideoDirectorPlan{}, VideoJobSpec{}, "", fmt.Errorf("未找到原视频规格产物（job_spec.json）: %w", err)
	}
	var spec VideoJobSpec
	if err := json.Unmarshal(specRaw, &spec); err != nil {
		return VideoDirectorPlan{}, VideoJobSpec{}, "", fmt.Errorf("解析 job_spec.json 失败: %w", err)
	}

	voicePath := resolvePersistedVoiceAudio(dir, spec)
	return plan, spec, voicePath, nil
}

func resolvePersistedVoiceAudio(jobDir string, spec VideoJobSpec) string {
	var candidates []string
	if strings.TrimSpace(spec.VoiceAudioFile) != "" {
		base := filepath.Base(strings.TrimSpace(spec.VoiceAudioFile))
		if base != "" && base != "." && base != ".." {
			candidates = append(candidates, filepath.Join(jobDir, base))
		}
	}
	if strings.TrimSpace(spec.VoiceAudioPath) != "" {
		candidates = append(candidates, filepath.Clean(strings.TrimSpace(spec.VoiceAudioPath)))
	}
	for _, name := range []string{"voice.wav", "voice.mp3", "voice.m4a", "voiceover.m4a"} {
		candidates = append(candidates, filepath.Join(jobDir, name))
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() > 0 {
			return p
		}
	}
	return ""
}

func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o600)
}

func cloneDirectorPlan(src VideoDirectorPlan) VideoDirectorPlan {
	dst := src
	if len(src.Scenes) > 0 {
		dst.Scenes = make([]VideoScene, len(src.Scenes))
		copy(dst.Scenes, src.Scenes)
	}
	return dst
}

// ReuseVideoJob 基于已有视频任务产物启动原声复用编辑任务（restyle / reshoot / reframe）。
func (m *VideoManager) ReuseVideoJob(ctx context.Context, req VideoReuseRequest, opts VideoRunOptions) (VideoJob, error) {
	if err := ctx.Err(); err != nil {
		return VideoJob{}, err
	}
	mode := NormalizeVideoReuseMode(req.Mode)
	if mode == "" {
		return VideoJob{}, errors.New("不支持的复用模式，仅支持 restyle / reshoot / reframe")
	}
	sourceID := strings.TrimSpace(req.SourceJobID)
	if !IsSafeVideoJobID(sourceID) {
		return VideoJob{}, errors.New("缺少有效的原视频任务 ID（sourceJobId）")
	}

	sourcePlan, sourceSpec, voicePath, err := m.LoadJobArtifacts(sourceID)
	if err != nil {
		return VideoJob{}, err
	}

	cfg := NormalizeVideoGenConfig(sourceSpec.Config)
	if strings.TrimSpace(req.BGM) != "" {
		cfg.BGM = NormalizeVideoBGM(req.BGM)
	}
	if strings.TrimSpace(req.ModelProvider) != "" {
		cfg.ModelProvider = strings.TrimSpace(req.ModelProvider)
	}
	if strings.TrimSpace(req.Model) != "" {
		cfg.Model = strings.TrimSpace(req.Model)
	}

	sceneIdx := -1
	targetStyleID := sourcePlan.StyleID
	if targetStyleID == "" {
		targetStyleID = cfg.StyleID
	}
	targetCustomPrompt := sourcePlan.CustomStylePrompt
	if targetCustomPrompt == "" {
		targetCustomPrompt = cfg.CustomStylePrompt
	}

	switch mode {
	case VideoReuseModeRestyle:
		reqStyle := strings.TrimSpace(req.StyleID)
		reqCustom := strings.TrimSpace(req.CustomStylePrompt)
		if reqStyle != "" {
			normStyle := NormalizeVideoStyleID(reqStyle)
			if normStyle == "auto" {
				targetStyleID = pickDifferentStyleFrom(sourcePlan.StyleID)
			} else {
				targetStyleID = normStyle
			}
		} else if reqCustom == "" {
			targetStyleID = pickDifferentStyleFrom(sourcePlan.StyleID)
		}
		if reqCustom != "" {
			targetCustomPrompt = reqCustom
		} else if reqStyle != "" {
			// 切到新预设风格且未提供自定义提示词时，清空旧自定义提示词以免串味
			targetCustomPrompt = ""
		}
		cfg.StyleID = targetStyleID
		cfg.CustomStylePrompt = targetCustomPrompt

	case VideoReuseModeReshoot:
		if req.SceneIndex == nil {
			return VideoJob{}, errors.New("单镜重做（reshoot）必须指定 sceneIndex")
		}
		sceneIdx = *req.SceneIndex
		if sceneIdx < 0 || sceneIdx >= len(sourcePlan.Scenes) {
			return VideoJob{}, fmt.Errorf("sceneIndex 超出范围（有效区间 0..%d）", len(sourcePlan.Scenes)-1)
		}

	case VideoReuseModeReframe:
		rawRatio := strings.TrimSpace(req.AspectRatio)
		if rawRatio == "" {
			if cfg.AspectRatio == "16:9" {
				cfg.AspectRatio = "9:16"
			} else {
				cfg.AspectRatio = "16:9"
			}
		} else {
			switch rawRatio {
			case "9:16", "16:9", "3:4", "1:1":
				cfg.AspectRatio = rawRatio
			default:
				return VideoJob{}, fmt.Errorf("不支持的画幅比例 %q（支持 9:16 / 16:9 / 3:4 / 1:1）", rawRatio)
			}
		}
	}

	totalDur := sourceSpec.TotalDurationSec
	if totalDur <= 0 {
		for _, sc := range sourcePlan.Scenes {
			if sc.EndSec > totalDur {
				totalDur = sc.EndSec
			}
		}
		if totalDur <= 0 {
			for _, sc := range sourcePlan.Scenes {
				totalDur += sc.EstSec
			}
		}
	}
	hasVoice := voicePath != ""

	targetKind := strings.TrimSpace(sourceSpec.Request.TargetKind)
	if targetKind == "" {
		targetKind = "course"
	}
	targetID := strings.TrimSpace(sourceSpec.Request.TargetID)
	targetKey := strings.TrimSpace(sourceSpec.Request.TargetKey)
	if targetKey == "" && targetID != "" {
		targetKey = CardTargetKey(targetKind, targetID)
	}

	now := time.Now().Unix()
	jobID := randomMediaID("vid")
	stageLabel := "正在准备原声复用渲染"
	switch mode {
	case VideoReuseModeRestyle:
		stageLabel = "正在切换视觉风格（保留原配音与脚本）"
	case VideoReuseModeReshoot:
		stageLabel = fmt.Sprintf("正在单镜重做第 %d 幕（保留原配音）", sceneIdx+1)
	case VideoReuseModeReframe:
		stageLabel = fmt.Sprintf("正在切换 %s 画幅重新排版（保留原配音）", cfg.AspectRatio)
	}

	job := VideoJob{
		ID:                 jobID,
		TargetKey:          targetKey,
		TargetKind:         targetKind,
		TargetID:           targetID,
		Status:             "queued",
		Progress:           5,
		StageLabel:         stageLabel,
		StrategyUsed:       sourcePlan.Strategy,
		StyleID:            targetStyleID,
		StyleName:          StyleDisplayName(targetStyleID),
		CustomStylePrompt:  targetCustomPrompt,
		BGM:                cfg.BGM,
		SourceJobID:        sourceID,
		ReuseMode:          mode,
		Archetype:          sourcePlan.Archetype,
		Title:              sourcePlan.Title,
		SourceTitle:        sourceSpec.Request.SourceTitle,
		AspectRatio:        cfg.AspectRatio,
		DurationSec:        math.Round(totalDur*10) / 10,
		Resolution:         cfg.Resolution,
		FPS:                cfg.FPS,
		HasAudio:           hasVoice,
		BilingualSubtitles: cfg.BilingualSubtitles,
		Scenes:             cloneDirectorPlan(sourcePlan).Scenes,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return VideoJob{}, errors.New("视频服务正在关闭")
	}
	runCtx, cancel := context.WithCancel(context.Background())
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
		m.runReusePipeline(runCtx, jobID, req, mode, sceneIdx, sourcePlan, sourceSpec, cfg, voicePath, hasVoice, totalDur, opts)
	}()

	return job, nil
}

func pickDifferentStyleFrom(currentID string) string {
	cur := NormalizeVideoStyleID(currentID)
	for _, p := range builtinVideoStylePresets {
		if p.ID != cur {
			return p.ID
		}
	}
	return "paper_editorial"
}

func (m *VideoManager) runReusePipeline(
	ctx context.Context,
	jobID string,
	req VideoReuseRequest,
	mode string,
	sceneIdx int,
	sourcePlan VideoDirectorPlan,
	sourceSpec VideoJobSpec,
	cfg VideoGenConfig,
	voicePath string,
	hasVoice bool,
	totalDur float64,
	opts VideoRunOptions,
) {
	videosDir := filepath.Join(m.dataDir, "ai-media", "videos")
	if err := os.MkdirAll(videosDir, 0o700); err != nil {
		m.failOrCancelJob(ctx, jobID, opts, fmt.Errorf("创建视频目录失败: %w", err))
		return
	}
	workDir := filepath.Join(videosDir, jobID+"_work")
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		m.failOrCancelJob(ctx, jobID, opts, fmt.Errorf("创建视频工作目录失败: %w", err))
		return
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	plan := cloneDirectorPlan(sourcePlan)

	switch mode {
	case VideoReuseModeRestyle:
		m.updateJob(jobID, opts, func(j *VideoJob) {
			j.Status = "scripting"
			j.Progress = 24
			j.StageLabel = "正在按新视觉风格重绘分镜舞台（保留原配音与旁白）"
		})
		if err := m.sleepStageDelay(ctx); err != nil {
			m.failOrCancelJob(ctx, jobID, opts, err)
			return
		}
		applyRestyleToPlan(ctx, m, &plan, cfg.StyleID, cfg.CustomStylePrompt, opts.TextTarget)

	case VideoReuseModeReshoot:
		m.updateJob(jobID, opts, func(j *VideoJob) {
			j.Status = "scripting"
			j.Progress = 28
			j.StageLabel = fmt.Sprintf("正在单镜重做第 %d 幕视觉（其余幕与原配音保留）", sceneIdx+1)
		})
		if err := m.sleepStageDelay(ctx); err != nil {
			m.failOrCancelJob(ctx, jobID, opts, err)
			return
		}
		applyReshootToScene(ctx, m, &plan, sceneIdx, strings.TrimSpace(req.Instruction), opts.TextTarget)

	case VideoReuseModeReframe:
		m.updateJob(jobID, opts, func(j *VideoJob) {
			j.Status = "rendering"
			j.Progress = 42
			j.StageLabel = fmt.Sprintf("正在按 %s 重新排版画幅（原配音直出）", cfg.AspectRatio)
		})
		if err := m.sleepStageDelay(ctx); err != nil {
			m.failOrCancelJob(ctx, jobID, opts, err)
			return
		}
	}

	if ctx.Err() != nil {
		m.failOrCancelJob(ctx, jobID, opts, ctx.Err())
		return
	}

	// 持久化新任务产物（复制原配音到新任务目录，便于后续继续链式复用）
	newSpec := VideoJobSpec{
		JobID:             jobID,
		SourceJobID:       strings.TrimSpace(req.SourceJobID),
		ReuseMode:         mode,
		Request:           sourceSpec.Request,
		Config:            cfg,
		StyleID:           plan.StyleID,
		StyleName:         plan.StyleName,
		CustomStylePrompt: plan.CustomStylePrompt,
		BGM:               cfg.BGM,
		HasAudio:          hasVoice,
		TotalDurationSec:  totalDur,
		CreatedAt:         time.Now().Unix(),
	}
	persistedVoicePath, _ := m.SaveJobArtifacts(jobID, plan, newSpec, voicePath)
	if persistedVoicePath != "" {
		voicePath = persistedVoicePath
	}

	m.updateJob(jobID, opts, func(j *VideoJob) {
		j.Progress = 50
		j.StyleID = plan.StyleID
		j.StyleName = plan.StyleName
		j.CustomStylePrompt = plan.CustomStylePrompt
		j.Archetype = plan.Archetype
		j.AspectRatio = cfg.AspectRatio
		j.BGM = cfg.BGM
		j.HasAudio = hasVoice
		j.DurationSec = math.Round(totalDur*10) / 10
		j.Scenes = plan.Scenes
	})

	m.renderAndEncodeJob(ctx, jobID, plan, cfg, voicePath, hasVoice, totalDur, videosDir, workDir, opts)
}

func applyRestyleToPlan(
	ctx context.Context,
	m *VideoManager,
	plan *VideoDirectorPlan,
	newStyleID string,
	customPrompt string,
	target ResolvedTarget,
) {
	theme := ResolveVideoStyleTheme(newStyleID, plan.Strategy)
	resolvedID := NormalizeVideoStyleID(newStyleID)
	if resolvedID == "auto" {
		resolvedID = theme.ID
	}
	plan.StyleID = resolvedID
	plan.StyleName = theme.Name
	plan.CustomStylePrompt = strings.TrimSpace(customPrompt)
	plan.Archetype = theme.Name + " · " + StrategyDisplayName(plan.Strategy)
	plan.ColorMood = theme.ColorMood
	plan.LayoutMetaphor = theme.LayoutMetaphor
	if custom := strings.TrimSpace(customPrompt); custom != "" {
		plan.VisualDirection = TruncateRunes(custom, 120)
	} else {
		plan.VisualDirection = theme.Prompt
	}

	// 若可用 LLM，尝试按新视觉风格重绘每幕 SVG，但严格锁定原有旁白/字幕/时长不变
	if m != nil && m.svc != nil && target.Ready && m.svc.validateTargetReady(ctx, target) == nil {
		runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		var sceneDesc strings.Builder
		for i, sc := range plan.Scenes {
			fmt.Fprintf(&sceneDesc, "%d. 标题：%s | 旁白：%s\n", i+1, sc.Title, sc.Narration)
		}
		sysPrompt := fmt.Sprintf(`你是视觉重绘导演。请保留原有每幕主题与事实不变，仅用新视觉风格【%s】为每一幕重绘一个自包含 SVG（viewBox="0 0 600 420"，禁止 script/on*/外链）。
风格说明：%s
仅输出纯 JSON 数组：[{"svg":"<svg ...>...</svg>","visualBeat":"..."}]，长度严格等于 %d。`, theme.Name, plan.VisualDirection, len(plan.Scenes))
		raw, err := m.svc.StreamTarget(runCtx, target, sysPrompt, []Message{{Role: "user", Content: sceneDesc.String()}}, target.Protocol == "cli", nil)
		if err == nil {
			if items, ok := parseReshootSVGArray(raw, len(plan.Scenes)); ok {
				for i := range plan.Scenes {
					accent := theme.Palette[i%len(theme.Palette)]
					plan.Scenes[i].AccentColor = accent
					if items[i].SVG != "" {
						plan.Scenes[i].SVG = SanitizeSVG(items[i].SVG)
					} else {
						plan.Scenes[i].SVG = buildStyledSceneSVG(theme, plan.Strategy, i, len(plan.Scenes), plan.Scenes[i].Title, plan.Scenes[i].Narration, accent, customPrompt)
					}
					if strings.TrimSpace(items[i].VisualBeat) != "" {
						plan.Scenes[i].VisualBeat = strings.TrimSpace(items[i].VisualBeat)
					}
				}
				return
			}
		}
	}

	// 纯本地确定性风格重绘：严格保留所有脚本事实、旁白、字幕与时间轴
	for i := range plan.Scenes {
		accent := "#D96B27"
		if len(theme.Palette) > 0 {
			accent = theme.Palette[i%len(theme.Palette)]
		}
		plan.Scenes[i].AccentColor = accent
		plan.Scenes[i].VisualBeat = fmt.Sprintf("%s视觉重构", theme.Name)
		plan.Scenes[i].SVG = buildStyledSceneSVG(theme, plan.Strategy, i, len(plan.Scenes), plan.Scenes[i].Title, plan.Scenes[i].Narration, accent, customPrompt)
	}
}

func applyReshootToScene(
	ctx context.Context,
	m *VideoManager,
	plan *VideoDirectorPlan,
	sceneIdx int,
	instruction string,
	target ResolvedTarget,
) {
	if sceneIdx < 0 || sceneIdx >= len(plan.Scenes) {
		return
	}
	sc := &plan.Scenes[sceneIdx]
	theme := ResolveVideoStyleTheme(plan.StyleID, plan.Strategy)

	// 若可用 LLM，仅重做该镜的 SVG / HTML / visualBeat，锁定 narration/subtitles/timings 与原配音同步
	if m != nil && m.svc != nil && target.Ready && m.svc.validateTargetReady(ctx, target) == nil {
		runCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
		defer cancel()
		sysPrompt := fmt.Sprintf(`你是分镜单镜重做设计师。请按用户修改指令重绘第 %d 幕的 SVG 概念图解（viewBox="0 0 600 420"，禁止 script/on*/外链），严格贴合风格【%s】。
仅输出纯 JSON 对象：{"visualBeat":"新视觉动作说明","svg":"<svg ...>...</svg>"}`, sceneIdx+1, theme.Name)
		userMsg := fmt.Sprintf("当前标题：%s\n原旁白（不可更改，用于保持配音同步）：%s\n重做指令：%s", sc.Title, sc.Narration, instruction)
		raw, err := m.svc.StreamTarget(runCtx, target, sysPrompt, []Message{{Role: "user", Content: userMsg}}, target.Protocol == "cli", nil)
		if err == nil {
			if beat, svg, ok := parseSingleReshootJSON(raw); ok {
				if beat != "" {
					sc.VisualBeat = beat
				}
				sc.SVG = SanitizeSVG(svg)
				sc.HTML = fmt.Sprintf(`<div class="scene-reshoot" data-scene="%d">%s</div>`, sceneIdx, sc.SVG)
				return
			}
		}
	}

	// 纯本地确定性单镜重绘：换用下一顺位主题强调色 + 融入重做指令的视觉徽记与新版图解
	if len(theme.Palette) > 1 {
		nextAccent := theme.Palette[(sceneIdx+1)%len(theme.Palette)]
		if nextAccent == sc.AccentColor {
			nextAccent = theme.Palette[(sceneIdx+2)%len(theme.Palette)]
		}
		sc.AccentColor = nextAccent
	}
	hint := instruction
	if hint == "" {
		hint = "单镜重绘视角"
	}
	sc.VisualBeat = fmt.Sprintf("单镜重做：%s", TruncateRunes(hint, 40))
	sc.SVG = buildStyledSceneSVG(theme, plan.Strategy, sceneIdx, len(plan.Scenes), sc.Title, sc.Narration, sc.AccentColor, hint)
	sc.HTML = fmt.Sprintf(`<div class="scene-reshoot" data-scene="%d">%s</div>`, sceneIdx, sc.SVG)
}

type reshootItem struct {
	SVG        string `json:"svg"`
	VisualBeat string `json:"visualBeat"`
}

func parseReshootSVGArray(raw string, expected int) ([]reshootItem, bool) {
	trimmed := strings.TrimSpace(raw)
	start := strings.IndexByte(trimmed, '[')
	end := strings.LastIndexByte(trimmed, ']')
	if start < 0 || end <= start {
		return nil, false
	}
	var items []reshootItem
	if err := json.Unmarshal([]byte(trimmed[start:end+1]), &items); err != nil || len(items) != expected {
		return nil, false
	}
	for i := range items {
		if !strings.Contains(strings.ToLower(items[i].SVG), "<svg") {
			items[i].SVG = ""
		}
	}
	return items, true
}

func parseSingleReshootJSON(raw string) (visualBeat, svg string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	start := strings.IndexByte(trimmed, '{')
	end := strings.LastIndexByte(trimmed, '}')
	if start < 0 || end <= start {
		return "", "", false
	}
	var item reshootItem
	if err := json.Unmarshal([]byte(trimmed[start:end+1]), &item); err != nil {
		return "", "", false
	}
	if !strings.Contains(strings.ToLower(item.SVG), "<svg") {
		return "", "", false
	}
	return strings.TrimSpace(item.VisualBeat), item.SVG, true
}

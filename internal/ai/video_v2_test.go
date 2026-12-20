package ai

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitForVideoJobDone(t *testing.T, mgr *VideoManager, jobID string) VideoJob {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		j, ok := mgr.GetJob(jobID)
		if ok && (j.Status == "done" || j.Status == "error" || j.Status == "cancelled") {
			return j
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for video job %s", jobID)
	return VideoJob{}
}

func TestVideoV2StylePresetsAndPrompts(t *testing.T) {
	presets := VideoStylePresets()
	if len(presets) != 12 {
		t.Fatalf("expected 12 visual style presets, got %d", len(presets))
	}

	requiredIDs := []string{
		"clay_stage",
		"cutaway",
		"felt_stopmotion",
		"ink_scroll",
		"vox_dossier",
		"hand_drawn",
		"micro_mechanism",
		"shadow_puppet",
		"sand_backlight",
		"studio_light",
		"pixel_roam",
		"paper_editorial",
	}
	byID := make(map[string]VideoStylePreset, len(presets))
	for _, p := range presets {
		if p.ID == "" || p.Name == "" || p.Label == "" || p.Summary == "" || p.Prompt == "" || len(p.Palette) < 2 || p.BgCSS == "" {
			t.Fatalf("style preset missing required fields: %+v", p)
		}
		byID[p.ID] = p
	}
	for _, id := range requiredIDs {
		if _, ok := byID[id]; !ok {
			t.Fatalf("missing required style preset %q", id)
		}
		if got := NormalizeVideoStyleID(id); got != id {
			t.Fatalf("NormalizeVideoStyleID(%q) = %q", id, got)
		}
	}

	// 兼容原有 auto 与 5 套旧策略 ID
	for _, legacy := range []string{"auto", "contrast", "diagram", "magazine", "timeline", "dialogue"} {
		if got := NormalizeVideoStyleID(legacy); got != legacy {
			t.Fatalf("expected legacy style/strategy %q preserved, got %q", legacy, got)
		}
	}

	// 自定义风格提示词正确注入导演提示词
	customPrompt := "微缩陶瓷光影，极低饱和度灰蓝背景与手写批注质感"
	sysPrompt, _ := BuildVideoDirectorPromptsWithStyle(
		"course", "9:16", 45, false, "en", "diagram",
		"cutaway", customPrompt, "突出核心因果链", nil,
	)
	if !strings.Contains(sysPrompt, "透明剖面") || !strings.Contains(sysPrompt, customPrompt) {
		t.Fatalf("expected style preset and custom prompt injected into system prompt, got: %s", sysPrompt)
	}

	// 12 套风格生成的分镜与舞台 HTML 均合法且带风格标识
	for _, id := range requiredIDs {
		plan := BuildFallbackVideoDirectorPlanWithStyle(
			"第一性原理", "商业思维课", "得到名师",
			"1. 剥离表象。\n2. 回归底层公理。\n3. 重构解法。",
			"", "auto", id, "", 45, true, "en",
		)
		if plan.StyleID != id {
			t.Fatalf("expected plan.StyleID=%q, got %q", id, plan.StyleID)
		}
		stageHTML := BuildInteractiveStageHTML(plan, 720, 1280, 30, true, true)
		if !strings.Contains(stageHTML, `data-style="`+id+`"`) {
			t.Fatalf("interactive stage HTML missing data-style=%q", id)
		}
		frameHTML := BuildSceneFrameHTML(plan, 0, 720, 1280, true, true)
		if !strings.Contains(frameHTML, `data-style="`+id+`"`) || !strings.Contains(frameHTML, "__sip_preflight_report") {
			t.Fatalf("scene frame HTML missing style or preflight hook for %q", id)
		}
	}
}

func TestVideoV2BGMSynthesisAndFFmpegArgs(t *testing.T) {
	bgms := VideoBGMPresets()
	if len(bgms) != 5 {
		t.Fatalf("expected 5 BGM presets (none + 4 ambient tracks), got %d", len(bgms))
	}
	if _, err := SynthesizeBGMBytes("none", 2.0); err == nil {
		t.Fatalf("expected error when synthesizing BGM 'none'")
	}

	tmpDir := t.TempDir()
	for _, id := range []string{VideoBGMWarmPad, VideoBGMPaperPulse, VideoBGMCalmPiano, VideoBGMAmbientAir} {
		outPath := filepath.Join(tmpDir, id+".wav")
		if err := SynthesizeBGMTrackWAV(id, 2.0, outPath); err != nil {
			t.Fatalf("SynthesizeBGMTrackWAV(%q): %v", id, err)
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", outPath, err)
		}
		if len(raw) <= 44 {
			t.Fatalf("WAV %q too short: %d", id, len(raw))
		}
		if string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" || string(raw[12:16]) != "fmt " || string(raw[36:40]) != "data" {
			t.Fatalf("invalid WAV header for %q", id)
		}
		audioFmt := binary.LittleEndian.Uint16(raw[20:22])
		channels := binary.LittleEndian.Uint16(raw[22:24])
		sampleRate := binary.LittleEndian.Uint32(raw[24:28])
		bitsPerSample := binary.LittleEndian.Uint16(raw[34:36])
		dataSize := binary.LittleEndian.Uint32(raw[40:44])
		if audioFmt != 1 || channels != 2 || sampleRate != 44100 || bitsPerSample != 16 {
			t.Fatalf("unexpected WAV format for %q: fmt=%d ch=%d sr=%d bits=%d", id, audioFmt, channels, sampleRate, bitsPerSample)
		}
		if int(dataSize) != len(raw)-44 {
			t.Fatalf("WAV %q dataSize mismatch: header=%d actual=%d", id, dataSize, len(raw)-44)
		}

		// 验证存在非静音有效波形且无削波失真
		var sumSq float64
		var peak float64
		pcm := raw[44:]
		nSamples := len(pcm) / 2
		for i := 0; i < nSamples; i++ {
			s := float64(int16(binary.LittleEndian.Uint16(pcm[i*2:i*2+2]))) / 32768.0
			sumSq += s * s
			if math.Abs(s) > peak {
				peak = math.Abs(s)
			}
		}
		rms := math.Sqrt(sumSq / float64(maxInt(1, nSamples)))
		if rms < 0.005 {
			t.Fatalf("WAV %q too quiet / silent: rms=%f", id, rms)
		}
		if peak > 0.96 {
			t.Fatalf("WAV %q clipped: peak=%f", id, peak)
		}
	}

	// 验证 FFmpeg 自动人声闪避与优雅降级参数构造
	scArgs := strings.Join(BuildFFmpegBGMMixArgs("voice.m4a", "bgm.wav", "out.m4a", 30, "sidechain_loudnorm"), " ")
	if !strings.Contains(scArgs, "sidechaincompress") || !strings.Contains(scArgs, "loudnorm") {
		t.Fatalf("expected sidechaincompress + loudnorm in primary mix args: %s", scArgs)
	}
	fbArgs := strings.Join(BuildFFmpegBGMMixArgs("voice.m4a", "bgm.wav", "out.m4a", 30, "amix_fallback"), " ")
	if strings.Contains(fbArgs, "sidechaincompress") || !strings.Contains(fbArgs, "amix") {
		t.Fatalf("expected amix fallback without sidechaincompress: %s", fbArgs)
	}
	bgmOnlyArgs := strings.Join(BuildFFmpegBGMMixArgs("", "bgm.wav", "out.m4a", 25, "bgm_only_loudnorm"), " ")
	if !strings.Contains(bgmOnlyArgs, "-t 25.00") || !strings.Contains(bgmOnlyArgs, "loudnorm") {
		t.Fatalf("expected bgm-only args with duration & loudnorm: %s", bgmOnlyArgs)
	}
}

func TestVideoV2PersistenceAndReuseModes(t *testing.T) {
	dataDir := t.TempDir()
	svc := New(nil, nil)
	mgr := NewVideoManager(dataDir, svc)
	mgr.SetDisableExternalToolsForTest(true)
	defer mgr.Close()

	// 1. 生成原始任务（含自定义风格词与 BGM）
	origQueued, err := mgr.StartJob(VideoJobRequest{
		TargetKind:        "course",
		TargetID:          "lesson-v2-1",
		Title:             "系统飞轮与复利效应",
		SourceTitle:       "系统思维课",
		Author:            "得到讲师",
		ContextText:       "1. 找到核心增强回路。\n2. 识别制约系统的瓶颈。\n3. 持续微调形成正反馈飞轮。",
		AspectRatio:       "9:16",
		StyleID:           "clay_stage",
		CustomStylePrompt: "暖光微距哑光黏土质感",
		BGM:               "warm_pad",
	}, VideoRunOptions{
		Config: DefaultVideoGenConfig(),
	})
	if err != nil {
		t.Fatalf("StartJob: %v", err)
	}
	orig := waitForVideoJobDone(t, mgr, origQueued.ID)
	if orig.Status != "done" || orig.StyleID != "clay_stage" || orig.BGM != "warm_pad" {
		t.Fatalf("unexpected orig done job: %+v", orig)
	}

	// 验证 director_plan.json 与 job_spec.json 已持久化
	origDir := mgr.JobArtifactDir(orig.ID)
	if _, err := os.Stat(filepath.Join(origDir, "director_plan.json")); err != nil {
		t.Fatalf("missing persisted director_plan.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(origDir, "job_spec.json")); err != nil {
		t.Fatalf("missing persisted job_spec.json: %v", err)
	}

	// 写入模拟已持久化的原配音 voice.wav，验证后续复用全部保留原配音
	origVoicePath := filepath.Join(origDir, "voice.wav")
	if err := SynthesizeBGMTrackWAV(VideoBGMWarmPad, 1.0, origVoicePath); err != nil {
		t.Fatalf("seed voice.wav: %v", err)
	}
	origPlan, origSpec, foundVoice, err := mgr.LoadJobArtifacts(orig.ID)
	if err != nil {
		t.Fatalf("LoadJobArtifacts: %v", err)
	}
	if foundVoice != origVoicePath {
		t.Fatalf("expected LoadJobArtifacts to find %q, got %q", origVoicePath, foundVoice)
	}
	if origSpec.StyleID != "clay_stage" || origSpec.BGM != "warm_pad" || len(origPlan.Scenes) < 3 {
		t.Fatalf("unexpected persisted spec/plan: spec=%+v scenes=%d", origSpec, len(origPlan.Scenes))
	}

	// 2. mode="restyle": 换风格为 ink_scroll + 新 BGM，保留全部原脚本旁白与原配音
	restyleQueued, err := mgr.ReuseVideoJob(context.Background(), VideoReuseRequest{
		SourceJobID:       orig.ID,
		Mode:              VideoReuseModeRestyle,
		StyleID:           "ink_scroll",
		CustomStylePrompt: "宣纸留白与一笔朱砂印章",
		BGM:               "calm_piano",
	}, VideoRunOptions{Config: DefaultVideoGenConfig()})
	if err != nil {
		t.Fatalf("ReuseVideoJob(restyle): %v", err)
	}
	restyleJob := waitForVideoJobDone(t, mgr, restyleQueued.ID)
	if restyleJob.Status != "done" || restyleJob.StyleID != "ink_scroll" || restyleJob.ReuseMode != "restyle" || restyleJob.SourceJobID != orig.ID {
		t.Fatalf("unexpected restyle job: %+v", restyleJob)
	}
	if restyleJob.BGM != "calm_piano" || !restyleJob.HasAudio {
		t.Fatalf("expected restyle to keep original audio and switch BGM to calm_piano: %+v", restyleJob)
	}
	restylePlan, _, restyleVoice, err := mgr.LoadJobArtifacts(restyleJob.ID)
	if err != nil || restyleVoice == "" {
		t.Fatalf("expected restyle job artifacts & preserved voice, err=%v voice=%q", err, restyleVoice)
	}
	if len(restylePlan.Scenes) != len(origPlan.Scenes) {
		t.Fatalf("restyle scene count changed: %d vs %d", len(restylePlan.Scenes), len(origPlan.Scenes))
	}
	for i := range origPlan.Scenes {
		if restylePlan.Scenes[i].Narration != origPlan.Scenes[i].Narration ||
			restylePlan.Scenes[i].SubtitleZh != origPlan.Scenes[i].SubtitleZh ||
			restylePlan.Scenes[i].StartSec != origPlan.Scenes[i].StartSec ||
			restylePlan.Scenes[i].EndSec != origPlan.Scenes[i].EndSec {
			t.Fatalf("restyle mutated scene %d narration/timing: got=%+v want=%+v", i, restylePlan.Scenes[i], origPlan.Scenes[i])
		}
		if restylePlan.Scenes[i].SVG == origPlan.Scenes[i].SVG {
			t.Fatalf("expected restyle to regenerate SVG for scene %d", i)
		}
	}

	// 3. mode="reshoot": 按 sceneIndex=1 单镜重做，其余镜与原配音完全保留
	targetScene := 1
	reshootQueued, err := mgr.ReuseVideoJob(context.Background(), VideoReuseRequest{
		SourceJobID: orig.ID,
		Mode:        VideoReuseModeReshoot,
		SceneIndex:  &targetScene,
		Instruction: "把瓶颈节点高亮放大并强调因果箭头",
	}, VideoRunOptions{Config: DefaultVideoGenConfig()})
	if err != nil {
		t.Fatalf("ReuseVideoJob(reshoot): %v", err)
	}
	reshootJob := waitForVideoJobDone(t, mgr, reshootQueued.ID)
	if reshootJob.Status != "done" || reshootJob.ReuseMode != "reshoot" || !reshootJob.HasAudio {
		t.Fatalf("unexpected reshoot job: %+v", reshootJob)
	}
	reshootPlan, _, reshootVoice, err := mgr.LoadJobArtifacts(reshootJob.ID)
	if err != nil || reshootVoice == "" {
		t.Fatalf("expected reshoot job artifacts & preserved voice, err=%v voice=%q", err, reshootVoice)
	}
	if reshootPlan.Scenes[1].SVG == origPlan.Scenes[1].SVG || !strings.Contains(reshootPlan.Scenes[1].VisualBeat, "瓶颈节点") {
		t.Fatalf("expected scene 1 visual updated by reshoot: %+v", reshootPlan.Scenes[1])
	}
	if reshootPlan.Scenes[1].Narration != origPlan.Scenes[1].Narration {
		t.Fatalf("expected scene 1 narration preserved for audio sync")
	}
	for i := range origPlan.Scenes {
		if i == 1 {
			continue
		}
		if reshootPlan.Scenes[i].SVG != origPlan.Scenes[i].SVG || reshootPlan.Scenes[i].Title != origPlan.Scenes[i].Title {
			t.Fatalf("reshoot unexpectedly modified untouched scene %d", i)
		}
	}

	// 4. mode="reframe": 从 9:16 切换到 16:9，保留原配音与脚本，重新排版舞台尺寸
	reframeQueued, err := mgr.ReuseVideoJob(context.Background(), VideoReuseRequest{
		SourceJobID: orig.ID,
		Mode:        VideoReuseModeReframe,
		AspectRatio: "16:9",
	}, VideoRunOptions{Config: DefaultVideoGenConfig()})
	if err != nil {
		t.Fatalf("ReuseVideoJob(reframe): %v", err)
	}
	reframeJob := waitForVideoJobDone(t, mgr, reframeQueued.ID)
	if reframeJob.Status != "done" || reframeJob.AspectRatio != "16:9" || reframeJob.ReuseMode != "reframe" || !reframeJob.HasAudio {
		t.Fatalf("unexpected reframe job: %+v", reframeJob)
	}
	stageBytes, err := os.ReadFile(filepath.Join(dataDir, "ai-media", "videos", reframeJob.ID+"-stage.html"))
	if err != nil {
		t.Fatalf("read reframed stage html: %v", err)
	}
	if !strings.Contains(string(stageBytes), "width: 1280px;") || !strings.Contains(string(stageBytes), "height: 720px;") {
		t.Fatalf("expected 16:9 reframed stage dimensions 1280x720")
	}

	// 5. 复用参数校验（无效模式 / 越界 sceneIndex / 不存在的源任务）
	if _, err := mgr.ReuseVideoJob(context.Background(), VideoReuseRequest{
		SourceJobID: orig.ID,
		Mode:        "unknown_mode",
	}, VideoRunOptions{}); err == nil {
		t.Fatalf("expected error for unknown reuse mode")
	}
	badIdx := 99
	if _, err := mgr.ReuseVideoJob(context.Background(), VideoReuseRequest{
		SourceJobID: orig.ID,
		Mode:        VideoReuseModeReshoot,
		SceneIndex:  &badIdx,
	}, VideoRunOptions{}); err == nil {
		t.Fatalf("expected error for out-of-range sceneIndex")
	}
	if _, err := mgr.ReuseVideoJob(context.Background(), VideoReuseRequest{
		SourceJobID: "vid-nonexistent-999",
		Mode:        VideoReuseModeReframe,
	}, VideoRunOptions{}); err == nil {
		t.Fatalf("expected error for nonexistent sourceJobId")
	}
}

func TestVideoV2PreflightDOMAndStaticCheck(t *testing.T) {
	// 1. 模拟 headless Chrome --dump-dom 返回的重叠与空画布预检报告
	sampleDOM := `<html><body><div id="__sip_preflight_report" style="display:none" data-report="{&quot;sceneIndex&quot;:1,&quot;empty&quot;:false,&quot;titleSubtitleOverlap&quot;:true,&quot;visualSubtitleOverlap&quot;:false,&quot;titleOverflow&quot;:false,&quot;overlapRatio&quot;:0.42}"></div></body></html>`
	rep, ok := ParsePreflightReportFromDOM(sampleDOM)
	if !ok {
		t.Fatalf("expected ParsePreflightReportFromDOM to succeed")
	}
	if rep.SceneIndex != 1 || !rep.TitleSubtitleOverlap || rep.OverlapRatio != 0.42 {
		t.Fatalf("unexpected parsed preflight report: %+v", rep)
	}
	warns := FormatPreflightWarnings([]ScenePreflightReport{
		rep,
		{SceneIndex: 0, Empty: true},
	})
	if len(warns) != 2 {
		t.Fatalf("expected 2 formatted warnings, got %d: %+v", len(warns), warns)
	}
	joined := strings.Join(warns, "\n")
	if !strings.Contains(joined, "第 2 幕主标题与字幕安全区存在重叠风险") || !strings.Contains(joined, "第 1 幕画面内容为空") {
		t.Fatalf("unexpected preflight warning texts: %+v", warns)
	}

	// 2. 纯 Go 静态预检可识别空幕与超长标题风险（且不阻断导出）
	plan := VideoDirectorPlan{
		Title: "预检测试",
		Scenes: []VideoScene{
			{ID: "s1", Title: "", SVG: "", HTML: ""},
			{ID: "s2", Title: strings.Repeat("超长标题测试", 8), SubtitleZh: strings.Repeat("很长的字幕内容测试", 5), SVG: "<svg></svg>"},
		},
	}
	staticWarns := PreflightCheckPlanStatic(plan, 1280, 720, true, true)
	if len(staticWarns) < 2 {
		t.Fatalf("expected static preflight warnings for empty scene and long title, got: %+v", staticWarns)
	}
}

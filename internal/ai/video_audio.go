package ai

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"

	"dedao-learn/internal/sysutil"
)

// VideoBGMPreset 描述一种内置免版权氛围背景音预设。
type VideoBGMPreset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Mood        string `json:"mood"`
}

const (
	VideoBGMNone       = "none"
	VideoBGMWarmPad    = "warm_pad"
	VideoBGMPaperPulse = "paper_pulse"
	VideoBGMCalmPiano  = "calm_piano"
	VideoBGMAmbientAir = "ambient_air"

	bgmSampleRate = 44100
)

var builtinVideoBGMPresets = []VideoBGMPreset{
	{
		ID:          VideoBGMNone,
		Name:        "无背景音",
		Label:       "无配乐",
		Description: "仅保留清晰人声旁白或纯画面静默导出",
		Mood:        "纯人声",
	},
	{
		ID:          VideoBGMWarmPad,
		Name:        "暖阳铺底",
		Label:       "暖阳铺底",
		Description: "低音量柔和温暖和弦铺垫，适合知识精讲与人物故事",
		Mood:        "温暖 · 叙事",
	},
	{
		ID:          VideoBGMPaperPulse,
		Name:        "纸页微韵",
		Label:       "纸页微韵",
		Description: "克制清脆的轻柔律动与温暖低音，适合图解拆解与思维模型",
		Mood:        "明快 · 逻辑",
	},
	{
		ID:          VideoBGMCalmPiano,
		Name:        "静谧钢琴",
		Label:       "静谧钢琴",
		Description: "舒缓电钢琴分解和弦，适合阅读复盘与金句沉淀",
		Mood:        "宁静 · 思考",
	},
	{
		ID:          VideoBGMAmbientAir,
		Name:        "空气冥想",
		Label:       "空气冥想",
		Description: "空灵微风感泛音铺底，几乎不抢人声注意力",
		Mood:        "通透 · 克制",
	},
}

// VideoBGMPresets 返回全部内置氛围 BGM 预设（返回副本防外部篡改）。
func VideoBGMPresets() []VideoBGMPreset {
	out := make([]VideoBGMPreset, len(builtinVideoBGMPresets))
	copy(out, builtinVideoBGMPresets)
	return out
}

// NormalizeVideoBGM 规范化 BGM 标识，未知值回退为 "none"。
func NormalizeVideoBGM(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case VideoBGMWarmPad:
		return VideoBGMWarmPad
	case VideoBGMPaperPulse:
		return VideoBGMPaperPulse
	case VideoBGMCalmPiano:
		return VideoBGMCalmPiano
	case VideoBGMAmbientAir:
		return VideoBGMAmbientAir
	default:
		return VideoBGMNone
	}
}

// SynthesizeBGMTrackWAV 纯 Go 程序化合成 16-bit 44.1kHz 立体声 WAV 氛围背景音并写入磁盘。
func SynthesizeBGMTrackWAV(bgmID string, durationSec float64, outPath string) error {
	data, err := SynthesizeBGMBytes(bgmID, durationSec)
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, data, 0o600)
}

// SynthesizeBGMBytes 纯 Go 程序化合成立体声 PCM16 WAV 字节流（零外部依赖，macOS/Windows 完全一致）。
func SynthesizeBGMBytes(bgmID string, durationSec float64) ([]byte, error) {
	norm := NormalizeVideoBGM(bgmID)
	if norm == VideoBGMNone {
		return nil, errors.New("bgm 未启用（none）")
	}
	if durationSec <= 0 {
		durationSec = 5.0
	}
	if durationSec > 600 {
		durationSec = 600
	}
	numSamples := int(math.Ceil(durationSec * bgmSampleRate))
	if numSamples < bgmSampleRate/4 {
		numSamples = bgmSampleRate / 4
	}

	left := make([]float64, numSamples)
	right := make([]float64, numSamples)

	switch norm {
	case VideoBGMWarmPad:
		renderWarmPad(left, right, bgmSampleRate)
	case VideoBGMPaperPulse:
		renderPaperPulse(left, right, bgmSampleRate)
	case VideoBGMCalmPiano:
		renderCalmPiano(left, right, bgmSampleRate)
	case VideoBGMAmbientAir:
		renderAmbientAir(left, right, bgmSampleRate)
	}

	applySmoothFade(left, right, bgmSampleRate, 1.2, 1.8)
	return encodeStereoPCM16WAV(left, right, bgmSampleRate), nil
}

func renderWarmPad(left, right []float64, sr int) {
	// Cmaj7 -> Am7 -> Fmaj7 -> G6 每 4 秒缓慢过渡
	chords := [][]float64{
		{130.81, 196.00, 246.94, 329.63},
		{110.00, 164.81, 220.00, 261.63},
		{87.31, 174.61, 220.00, 329.63},
		{98.00, 196.00, 246.94, 329.63},
	}
	chordDur := 4.0
	twoPi := 2 * math.Pi
	srF := float64(sr)

	for i := range left {
		t := float64(i) / srF
		pos := t / chordDur
		idx := int(math.Floor(pos)) % len(chords)
		frac := pos - math.Floor(pos)
		// 和弦边界平滑包络，避免跳变咔嗒声
		env := 1.0
		if frac < 0.08 {
			env = 0.72 + 0.28*(frac/0.08)
		} else if frac > 0.92 {
			env = 0.72 + 0.28*((1.0-frac)/0.08)
		}
		lfo := 0.85 + 0.15*math.Sin(twoPi*0.18*t)
		chord := chords[idx]
		var sumL, sumR float64
		for k, f := range chord {
			detune := 1.0 + 0.0025*float64(k-1)
			w := 0.28
			if k == 0 {
				w = 0.34
			}
			// 基频 + 极轻柔二次泛音模拟暖色合成器 pad
			sL := math.Sin(twoPi*f*t) + 0.18*math.Sin(twoPi*f*2.0*t)
			sR := math.Sin(twoPi*f*detune*t+0.4) + 0.18*math.Sin(twoPi*f*detune*2.0*t+0.7)
			sumL += w * sL
			sumR += w * sR
		}
		gain := 0.16 * env * lfo
		left[i] = sumL * gain
		right[i] = sumR * gain
	}
}

func renderPaperPulse(left, right []float64, sr int) {
	// 柔和五声音阶轻脉冲 + 温暖持续低音
	notes := []float64{261.63, 293.66, 329.63, 392.00, 440.00, 392.00, 329.63, 293.66}
	bass := []float64{130.81, 130.81, 110.00, 110.00, 87.31, 87.31, 98.00, 98.00}
	stepDur := 0.55 // 轻缓步频，不急躁
	twoPi := 2 * math.Pi
	srF := float64(sr)

	for i := range left {
		t := float64(i) / srF
		stepIdx := int(math.Floor(t / stepDur))
		localT := t - float64(stepIdx)*stepDur
		noteF := notes[stepIdx%len(notes)]
		bassF := bass[(stepIdx/2)%len(bass)]

		// 木质柔和马林巴感包络（15ms 起音 + 指数衰减）
		attack := 1.0
		if localT < 0.015 {
			attack = localT / 0.015
		}
		pluckEnv := attack * math.Exp(-localT*5.2)
		pluck := (math.Sin(twoPi*noteF*t) + 0.22*math.Sin(twoPi*noteF*2.0*t)*math.Exp(-localT*9.0)) * pluckEnv

		// 柔和铺底五度
		pad := 0.55*math.Sin(twoPi*bassF*t) + 0.30*math.Sin(twoPi*bassF*1.5*t+0.3)

		// 轻微左右交替声像增加通透感
		pan := 0.5 + 0.18*math.Sin(float64(stepIdx)*1.1)
		left[i] = 0.15*pluck*(1.0-pan) + 0.085*pad
		right[i] = 0.15*pluck*pan + 0.085*pad
	}
}

func renderCalmPiano(left, right []float64, sr int) {
	// 舒缓分解和弦序列（Fmaj7 / G / Em7 / Am）
	arpeggio := []float64{
		174.61, 220.00, 261.63, 329.63,
		196.00, 246.94, 293.66, 392.00,
		164.81, 196.00, 246.94, 329.63,
		220.00, 261.63, 329.63, 440.00,
	}
	noteStep := 0.85
	twoPi := 2 * math.Pi
	srF := float64(sr)

	for i := range left {
		t := float64(i) / srF
		curIdx := int(math.Floor(t / noteStep))
		var sumL, sumR float64

		// 叠加当前音符与前 2 个余音（模拟延音踏板）
		for back := 0; back < 3; back++ {
			idx := curIdx - back
			if idx < 0 {
				continue
			}
			age := t - float64(idx)*noteStep
			if age < 0 || age > 2.6 {
				continue
			}
			f := arpeggio[idx%len(arpeggio)]
			att := 1.0
			if age < 0.018 {
				att = age / 0.018
			}
			env := att * math.Exp(-age*1.45)
			tone := math.Sin(twoPi*f*t) +
				0.26*math.Sin(twoPi*f*2.0*t)*math.Exp(-age*2.8) +
				0.08*math.Sin(twoPi*f*3.0*t)*math.Exp(-age*4.2)
			pan := 0.35 + 0.30*float64(idx%4)/3.0
			sumL += tone * env * (1.0 - pan*0.5)
			sumR += tone * env * (0.5 + pan*0.5)
		}

		// 柔和低音根音衬底
		barIdx := (curIdx / 4) % 4
		roots := []float64{87.31, 98.00, 82.41, 110.00}
		root := math.Sin(twoPi*roots[barIdx]*t) * 0.06
		left[i] = sumL*0.095 + root
		right[i] = sumR*0.095 + root
	}
}

func renderAmbientAir(left, right []float64, sr int) {
	// 空灵五度/九度泛音 + 极轻柔低通呼吸感白噪
	freqs := []float64{110.00, 164.81, 246.94, 329.63, 493.88}
	twoPi := 2 * math.Pi
	srF := float64(sr)

	// 确定性 LCG 伪随机 + 一阶低通滤成柔和微风
	var seed uint64 = 0x5EED123456789ABC
	var lpL, lpR float64
	alpha := 0.015

	for i := range left {
		t := float64(i) / srF
		var droneL, droneR float64
		for k, f := range freqs {
			slowMod := 0.65 + 0.35*math.Sin(twoPi*(0.06+0.025*float64(k))*t+float64(k))
			w := 0.24 / math.Sqrt(float64(k+1))
			droneL += w * slowMod * math.Sin(twoPi*f*t)
			droneR += w * slowMod * math.Sin(twoPi*f*(1.0+0.0018*float64(k+1))*t+0.5*float64(k))
		}

		seed = seed*6364136223846793005 + 1442695040888963407
		nL := (float64(int64(seed>>33)) / float64(1<<31)) - 1.0
		seed = seed*6364136223846793005 + 1442695040888963407
		nR := (float64(int64(seed>>33)) / float64(1<<31)) - 1.0

		lpL += alpha * (nL - lpL)
		lpR += alpha * (nR - lpR)
		breath := 0.6 + 0.4*math.Sin(twoPi*0.11*t)

		left[i] = droneL*0.15 + lpL*0.032*breath
		right[i] = droneR*0.15 + lpR*0.032*breath
	}
}

func applySmoothFade(left, right []float64, sr int, fadeInSec, fadeOutSec float64) {
	n := len(left)
	if n == 0 {
		return
	}
	inSamples := int(fadeInSec * float64(sr))
	outSamples := int(fadeOutSec * float64(sr))
	if inSamples > n/3 {
		inSamples = n / 3
	}
	if outSamples > n/3 {
		outSamples = n / 3
	}
	for i := 0; i < inSamples; i++ {
		g := 0.5 * (1.0 - math.Cos(math.Pi*float64(i)/float64(maxInt(1, inSamples))))
		left[i] *= g
		right[i] *= g
	}
	for i := 0; i < outSamples; i++ {
		idx := n - 1 - i
		g := 0.5 * (1.0 - math.Cos(math.Pi*float64(i)/float64(maxInt(1, outSamples))))
		left[idx] *= g
		right[idx] *= g
	}
}

func encodeStereoPCM16WAV(left, right []float64, sampleRate int) []byte {
	numFrames := len(left)
	if len(right) < numFrames {
		numFrames = len(right)
	}
	const (
		numChannels   = 2
		bitsPerSample = 16
	)
	blockAlign := numChannels * (bitsPerSample / 8)
	byteRate := sampleRate * blockAlign
	dataSize := numFrames * blockAlign

	buf := bytes.NewBuffer(make([]byte, 0, 44+dataSize))
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(buf, binary.LittleEndian, uint16(numChannels))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(byteRate))
	_ = binary.Write(buf, binary.LittleEndian, uint16(blockAlign))
	_ = binary.Write(buf, binary.LittleEndian, uint16(bitsPerSample))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))

	pcm := make([]byte, dataSize)
	for i := 0; i < numFrames; i++ {
		sL := clampPCM16(left[i])
		sR := clampPCM16(right[i])
		off := i * 4
		binary.LittleEndian.PutUint16(pcm[off:off+2], uint16(sL))
		binary.LittleEndian.PutUint16(pcm[off+2:off+4], uint16(sR))
	}
	buf.Write(pcm)
	return buf.Bytes()
}

func clampPCM16(v float64) int16 {
	if v > 0.95 {
		v = 0.95
	} else if v < -0.95 {
		v = -0.95
	}
	return int16(math.Round(v * 32767.0))
}

// BuildFFmpegBGMMixArgs 构造人声 + BGM 混音的 FFmpeg 参数（支持 sidechaincompress 闪避与优雅降级）。
func BuildFFmpegBGMMixArgs(voicePath, bgmPath, outPath string, totalDur float64, mode string) []string {
	if voicePath == "" {
		// 纯 BGM（无配音）
		args := []string{"-y", "-i", bgmPath}
		if totalDur > 0 {
			args = append(args, "-t", fmt.Sprintf("%.2f", totalDur))
		}
		af := "volume=0.36,alimiter=limit=0.95"
		if mode == "bgm_only_loudnorm" {
			af = "volume=0.36,loudnorm=I=-18:TP=-1.5:LRA=11"
		}
		args = append(args, "-af", af, "-c:a", "aac", "-b:a", "128k", "-ar", "44100", "-ac", "2", outPath)
		return args
	}

	var filter string
	switch mode {
	case "sidechain_loudnorm":
		filter = "[0:a]aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo,asplit=2[voice_main][voice_sc];" +
			"[1:a]aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo,volume=0.28[bgm_in];" +
			"[bgm_in][voice_sc]sidechaincompress=threshold=0.03:ratio=6:attack=25:release=320:makeup=1[bgm_ducked];" +
			"[voice_main][bgm_ducked]amix=inputs=2:duration=first:dropout_transition=2,alimiter=limit=0.95,loudnorm=I=-16:TP=-1.5:LRA=11[aout]"
	case "sidechain":
		filter = "[0:a]aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo,asplit=2[voice_main][voice_sc];" +
			"[1:a]aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo,volume=0.26[bgm_in];" +
			"[bgm_in][voice_sc]sidechaincompress=threshold=0.03:ratio=6:attack=25:release=320:makeup=1[bgm_ducked];" +
			"[voice_main][bgm_ducked]amix=inputs=2:duration=first:dropout_transition=2,alimiter=limit=0.95[aout]"
	default:
		// 优雅降级：当前 FFmpeg 不支持 sidechaincompress 时以低音量 amix 混音
		filter = "[0:a]aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo[voice_main];" +
			"[1:a]aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo,volume=0.14[bgm_low];" +
			"[voice_main][bgm_low]amix=inputs=2:duration=first:dropout_transition=2[aout]"
	}

	return []string{
		"-y",
		"-i", voicePath,
		"-i", bgmPath,
		"-filter_complex", filter,
		"-map", "[aout]",
		"-c:a", "aac",
		"-b:a", "128k",
		"-ar", "44100",
		"-ac", "2",
		outPath,
	}
}

// MixVoiceAndBGMWithFFmpeg 使用 FFmpeg 执行人声闪避混音（优先 sidechaincompress + loudnorm，逐级优雅降级）。
func MixVoiceAndBGMWithFFmpeg(
	ctx context.Context,
	ffmpegBin string,
	voicePath string,
	bgmPath string,
	outPath string,
	totalDur float64,
) (usedDucking bool, warn string, err error) {
	if ffmpegBin == "" {
		return false, "", errors.New("未找到 ffmpeg")
	}
	if bgmPath == "" {
		return false, "", errors.New("缺少 BGM 音频文件")
	}

	var modes []string
	if voicePath != "" {
		modes = []string{"sidechain_loudnorm", "sidechain", "amix_fallback"}
	} else {
		modes = []string{"bgm_only_loudnorm", "bgm_only"}
	}

	var lastErr error
	for _, mode := range modes {
		if ctx.Err() != nil {
			return false, "", ctx.Err()
		}
		args := BuildFFmpegBGMMixArgs(voicePath, bgmPath, outPath, totalDur, mode)
		cmd := exec.CommandContext(ctx, ffmpegBin, args...)
		sysutil.HideCmdWindow(cmd)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if runErr := cmd.Run(); runErr == nil {
			if st, statErr := os.Stat(outPath); statErr == nil && st.Size() > 0 {
				if mode == "amix_fallback" {
					return false, "当前 FFmpeg 不支持 sidechaincompress，已自动降级为低音量 BGM 混音", nil
				}
				return mode == "sidechain_loudnorm" || mode == "sidechain", "", nil
			}
		} else {
			lastErr = fmt.Errorf("%s: %v (%s)", mode, runErr, TruncateRunes(stderr.String(), 120))
		}
	}
	if lastErr == nil {
		lastErr = errors.New("BGM 混音未产出有效音频文件")
	}
	return false, "", lastErr
}

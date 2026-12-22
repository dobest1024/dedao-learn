//go:build darwin

package ai

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

func pickDarwinChineseVoice(sayListOutput string) string {
	var bestName string
	bestScore := -1
	for _, rawLine := range strings.Split(sayListOutput, "\n") {
		line := rawLine
		if hash := strings.IndexByte(line, '#'); hash >= 0 {
			line = line[:hash]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		sep := strings.LastIndexAny(line, " \t")
		if sep < 0 {
			continue
		}
		voiceName := strings.TrimSpace(line[:sep])
		locale := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(line[sep:])), "-", "_")
		if voiceName == "" || locale == "" {
			continue
		}
		localeBonus := 0
		switch {
		case locale == "zh_cn" || strings.HasPrefix(locale, "zh_cn_"):
			localeBonus = 20
		case locale == "zh_hk" || strings.HasPrefix(locale, "zh_hk_"):
			localeBonus = 10
		case locale == "zh_tw" || strings.HasPrefix(locale, "zh_tw_"):
			localeBonus = 10
		default:
			continue
		}
		base := voiceName
		if paren := strings.Index(base, " ("); paren > 0 {
			base = strings.TrimSpace(base[:paren])
		}
		nameScore := 50
		switch strings.ToLower(base) {
		case "tingting":
			nameScore = 100
		case "sinji":
			nameScore = 90
		case "meijia":
			nameScore = 80
		case "eddy":
			nameScore = 40
		case "flo":
			nameScore = 35
		case "reed":
			nameScore = 30
		case "rocko":
			nameScore = 25
		case "sandy":
			nameScore = 20
		case "shelley":
			nameScore = 15
		case "grandma", "grandpa":
			nameScore = 10
		}
		score := nameScore + localeBonus
		if score > bestScore {
			bestScore = score
			bestName = voiceName
		}
	}
	return bestName
}

func resolveLocalTTSVoice(ctx context.Context, requested string) (string, bool) {
	sayBin, err := exec.LookPath("say")
	if err != nil || sayBin == "" {
		return "", false
	}
	req := strings.TrimSpace(requested)
	if req != "" && !strings.EqualFold(req, "system") {
		return req, true
	}
	out, err := exec.CommandContext(ctx, sayBin, "-v", "?").Output()
	if err != nil {
		return "", true
	}
	if voice := pickDarwinChineseVoice(string(out)); voice != "" {
		return voice, true
	}
	return "", false
}

func synthesizeLocalTTSScene(ctx context.Context, ffmpegBin, voice, text, workDir string, idx int) (string, error) {
	sayBin, err := exec.LookPath("say")
	if err != nil || sayBin == "" {
		return "", fmt.Errorf("未找到 macOS say 命令")
	}
	aiffPath := filepath.Join(workDir, fmt.Sprintf("scene_%d.aiff", idx))
	m4aPath := filepath.Join(workDir, fmt.Sprintf("scene_%d.m4a", idx))

	if ffmpegBin == "" {
		wav := filepath.Join(workDir, "reading.wav")
		args := []string{"-o", wav, "--data-format=LEI16@22050"}
		if voice != "" {
			args = append(args, "-v", voice)
		}
		cmd := exec.CommandContext(ctx, sayBin, args...)
		cmd.Stdin = strings.NewReader(text)
		out, err := cmd.CombinedOutput()
		if err != nil {
			diag := compactTTSDiagnostic(string(out), text)
			if diag != "" {
				return "", fmt.Errorf("say failed (%w): %s", err, diag)
			}
			return "", fmt.Errorf("say failed: %w", err)
		}
		return wav, nil
	}
	args := []string{"-o", aiffPath}
	if voice != "" {
		args = append(args, "-v", voice)
	}
	cmd := exec.CommandContext(ctx, sayBin, args...)
	cmd.Stdin = strings.NewReader(text)
	out, err := cmd.CombinedOutput()
	if err != nil {
		diag := compactTTSDiagnostic(string(out), text)
		if diag != "" {
			return "", fmt.Errorf("say failed (%w): %s", err, diag)
		}
		return "", fmt.Errorf("say failed: %w", err)
	}
	ffCmd := exec.CommandContext(ctx, ffmpegBin, "-y", "-i", aiffPath, "-c:a", "aac", "-b:a", "128k", "-ar", "44100", "-ac", "2", m4aPath)
	ffOut, err := ffCmd.CombinedOutput()
	if err != nil {
		diag := compactTTSDiagnostic(string(ffOut), text)
		if diag != "" {
			return "", fmt.Errorf("ffmpeg failed (%w): %s", err, diag)
		}
		return "", fmt.Errorf("ffmpeg failed: %w", err)
	}
	return m4aPath, nil
}

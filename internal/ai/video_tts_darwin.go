//go:build darwin

package ai

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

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
	text := string(out)
	for _, cand := range []string{"Tingting", "Sinji", "Meijia", "Eddy (Chinese (China mainland))"} {
		if strings.Contains(text, cand) {
			return cand, true
		}
	}
	return "", true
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
		return wav, cmd.Run()
	}
	args := []string{"-o", aiffPath}
	if voice != "" {
		args = append(args, "-v", voice)
	}
	args = append(args, text)
	if err := exec.CommandContext(ctx, sayBin, args...).Run(); err != nil {
		return "", err
	}
	if err := exec.CommandContext(ctx, ffmpegBin, "-y", "-i", aiffPath, "-c:a", "aac", "-b:a", "128k", "-ar", "44100", "-ac", "2", m4aPath).Run(); err != nil {
		return "", err
	}
	return m4aPath, nil
}

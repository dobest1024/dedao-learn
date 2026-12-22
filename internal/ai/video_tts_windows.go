//go:build windows

package ai

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"dedao-learn/internal/sysutil"
)

func resolveLocalTTSVoice(_ context.Context, requested string) (string, bool) {
	ps, err := exec.LookPath("powershell.exe")
	if err != nil || ps == "" {
		return "", false
	}
	req := strings.TrimSpace(requested)
	if req != "" && !strings.EqualFold(req, "system") {
		return req, true
	}
	return "", true
}

func synthesizeLocalTTSScene(ctx context.Context, ffmpegBin, voice, text, workDir string, idx int) (string, error) {
	ps, err := exec.LookPath("powershell.exe")
	if err != nil || ps == "" {
		return "", fmt.Errorf("未找到 Windows PowerShell")
	}
	wavPath := filepath.Join(workDir, fmt.Sprintf("scene_%d.wav", idx))
	m4aPath := filepath.Join(workDir, fmt.Sprintf("scene_%d.m4a", idx))

	script := `Add-Type -AssemblyName System.Speech
$synth = New-Object System.Speech.Synthesis.SpeechSynthesizer
try {
  $req = $env:DEDAO_TTS_VOICE
  if ($req) {
    try { $synth.SelectVoice($req) } catch {}
  } else {
    $zh = $synth.GetInstalledVoices() | Where-Object { $_.Enabled -and $_.VoiceInfo.Culture.Name -like 'zh*' } | Select-Object -First 1
    if ($zh) { $synth.SelectVoice($zh.VoiceInfo.Name) }
  }
  $synth.SetOutputToWaveFile($env:DEDAO_TTS_WAV)
  $synth.Speak($env:DEDAO_TTS_TEXT)
} finally {
  $synth.Dispose()
}`
	cmd := exec.CommandContext(ctx, ps, "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(),
		"DEDAO_TTS_TEXT="+text,
		"DEDAO_TTS_WAV="+filepath.Clean(wavPath),
		"DEDAO_TTS_VOICE="+voice,
	)
	sysutil.HideCmdWindow(cmd)
	if err := cmd.Run(); err != nil {
		return "", err
	}
	if ffmpegBin == "" {
		return wavPath, nil
	}
	ffCmd := exec.CommandContext(ctx, ffmpegBin, "-y", "-i", wavPath, "-c:a", "aac", "-b:a", "128k", "-ar", "44100", "-ac", "2", m4aPath)
	sysutil.HideCmdWindow(ffCmd)
	if err := ffCmd.Run(); err != nil {
		return "", err
	}
	return m4aPath, nil
}

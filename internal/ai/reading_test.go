package ai

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestReadingAudio(t *testing.T) {
	if _, err := ReadingAudio(context.Background(), " "); err == nil {
		t.Fatal("blank speech")
	}
	if os.Getenv("DEDAO_TEST_LOCAL_SPEECH") != "1" {
		return
	}
	audio, err := ReadingAudio(context.Background(), "今天的学习简报，先回顾昨天的笔记。")
	if err != nil || len(audio) < 10000 || string(audio[:4]) != "RIFF" {
		t.Fatalf("WAV bytes %d, err %v", len(audio), err)
	}
}

func TestCompactTTSDiagnosticRedactsSpokenText(t *testing.T) {
	secret := "私密朗读正文不应该出现在错误里"
	raw := "error prefix " + secret + "   details\n" + strings.Repeat("x", 240)
	got := compactTTSDiagnostic(raw, secret)
	if strings.Contains(got, secret) {
		t.Fatalf("diagnostic leaked spoken text: %q", got)
	}
	if len([]rune(got)) > 165 {
		t.Fatalf("diagnostic too long: %d runes", len([]rune(got)))
	}
}

func TestFormatReadingError(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := formatReadingError(canceledCtx, errors.New("boom"), "测试"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	err := formatReadingError(context.Background(), errors.New("exit status 2: 中文语音包缺失 正文秘密"), "正文秘密")
	if strings.Contains(err.Error(), "正文秘密") {
		t.Fatalf("error leaked spoken text: %v", err)
	}
	if !strings.Contains(err.Error(), "中文语音包缺失") {
		t.Fatalf("expected diagnostic detail preserved, got %v", err)
	}
}

func TestResolveLocalTTSVoiceDarwinSmoke(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin-only smoke check")
	}
	voice, ok := resolveLocalTTSVoice(context.Background(), "system")
	if !ok {
		t.Skip("no Chinese macOS voice installed in this environment")
	}
	if voice == "" {
		t.Fatal("expected resolved Chinese voice name on macOS")
	}
}

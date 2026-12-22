package ai

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

func compactTTSDiagnostic(detail, spokenText string) string {
	s := strings.TrimSpace(detail)
	if trimmed := strings.TrimSpace(spokenText); trimmed != "" {
		s = strings.ReplaceAll(s, trimmed, "")
	}
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) > 160 {
		s = string(runes[:160]) + "…"
	}
	return s
}

func formatReadingError(ctx context.Context, err error, spokenText string) error {
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return errors.New("系统语音合成超时，请重试")
	}
	detail := compactTTSDiagnostic(err.Error(), spokenText)
	if detail == "" {
		return errors.New("系统语音合成失败，请检查中文语音包")
	}
	return fmt.Errorf("系统语音合成失败，请检查中文语音包：%s", detail)
}

// ReadingAudio 直接生成系统 WAV 语音，不依赖视频渲染器。
func ReadingAudio(ctx context.Context, text string) ([]byte, error) {
	if strings.TrimSpace(text) == "" || len([]rune(text)) > 600 {
		return nil, errors.New("朗读段落为空或过长")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "dedao-read-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	voice, ok := resolveLocalTTSVoice(ctx, "system")
	if !ok {
		return nil, errors.New("未找到系统朗读服务")
	}
	path, err := synthesizeLocalTTSScene(ctx, "", voice, text, dir, 0)
	if err != nil {
		return nil, formatReadingError(ctx, err, text)
	}
	return os.ReadFile(path)
}

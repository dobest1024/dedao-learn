package ai

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"
)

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
		return nil, errors.New("系统语音合成失败，请检查中文语音包")
	}
	return os.ReadFile(path)
}

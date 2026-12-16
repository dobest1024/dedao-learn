//go:build !darwin && !windows

package ai

import (
	"context"
	"errors"
)

func resolveLocalTTSVoice(_ context.Context, _ string) (string, bool) {
	return "", false
}

func synthesizeLocalTTSScene(_ context.Context, _, _, _, _ string, _ int) (string, error) {
	return "", errors.New("当前系统暂不支持本地语音合成")
}

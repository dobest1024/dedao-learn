package ai

import (
	"context"
	"os"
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

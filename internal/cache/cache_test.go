package cache

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"dedao-learn/internal/db"
)

func TestImageCacheAndDownloadQueue(t *testing.T) {
	dir := t.TempDir()
	ic, err := NewImageCache(dir)
	if err != nil {
		t.Fatalf("NewImageCache: %v", err)
	}
	if _, _, ok := ic.Get("https://pic.dedao.cn/a.png"); ok {
		t.Fatal("expected cache miss")
	}
	if err := ic.Put("https://pic.dedao.cn/a.png", "image/png", []byte("PNGDATA")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	b, ct, ok := ic.Get("https://pic.dedao.cn/a.png")
	if !ok || ct != "image/png" || string(b) != "PNGDATA" {
		t.Fatalf("Get mismatch: ok=%v ct=%q len=%d", ok, ct, len(b))
	}

	d, err := db.Open(dir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer d.Close()

	dl, err := NewDownloader(dir, d, nil)
	if err != nil {
		t.Fatalf("NewDownloader: %v", err)
	}
	defer dl.Close()

	// 模拟无 ffmpeg 场景
	dl.SetConverterForTest("", nil)
	if _, err := dl.Enqueue(Job{Kind: "course", Enid: "l1", Title: "第一讲", MediaURL: "https://cdn.example.com/a.m3u8"}); !errors.Is(err, ErrNoFFmpeg) {
		t.Fatalf("expected ErrNoFFmpeg, got %v", err)
	}

	// 注入转换函数验证队列 -> done -> SetLocalAudioPath
	doneCh := make(chan struct{})
	dl.SetConverterForTest("/usr/bin/true", func(_ context.Context, _, _, outFile string) error {
		defer close(doneCh)
		return os.WriteFile(outFile, []byte("FAKE_MP3_BYTES"), 0o600)
	})
	status, err := dl.Enqueue(Job{Kind: "course", Enid: "l1", Title: "第一讲", MediaURL: "https://cdn.example.com/a.m3u8"})
	if err != nil || status != "queued" {
		t.Fatalf("Enqueue status=%q err=%v", status, err)
	}
	select {
	case <-doneCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for worker")
	}
	// 等待数据库落盘完成
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ar, err := d.GetArticle("course", "l1")
		if err == nil && ar.LocalAudioPath != "" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	ar, err := d.GetArticle("course", "l1")
	if err != nil || ar.LocalAudioPath == "" {
		t.Fatalf("LocalAudioPath not set: %+v err=%v", ar, err)
	}
	// 再次入队已有缓存的单讲应立即返回 done
	st2, err := dl.Enqueue(Job{Kind: "course", Enid: "l1", Title: "第一讲", MediaURL: "https://cdn.example.com/a.m3u8"})
	if err != nil || st2 != "done" {
		t.Fatalf("expected done on cached file, got %q err=%v", st2, err)
	}
}

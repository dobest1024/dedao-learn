package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/sysutil"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func sanitizeStudyPDFFilename(title string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(title) {
		if unicode.IsControl(r) || strings.ContainsRune(`\/:*?"<>|`, r) {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	name := strings.TrimSpace(b.String())
	if strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name = strings.TrimSpace(name[:len(name)-4])
	}
	name = strings.Trim(name, ". ")
	if name == "" || sysutil.IsWindowsReservedName(name) {
		name = "学习资料"
	}
	runes := []rune(name)
	if len(runes) > 64 {
		name = strings.Trim(string(runes[:64]), ". ")
		if name == "" || sysutil.IsWindowsReservedName(name) {
			name = "学习资料"
		}
	}
	return name + ".pdf"
}

func (a *App) CancelRead() {
	a.readMu.Lock()
	cancel := a.readCancel
	a.readCancel = nil
	if cancel != nil {
		cancel()
	}
	a.readMu.Unlock()
}

func (a *App) ReadClip(text string) (string, error) {
	base := a.ctx
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithCancel(base)
	a.readMu.Lock()
	prev := a.readCancel
	a.readCancel = cancel
	if prev != nil {
		prev()
	}
	a.readMu.Unlock()
	defer func() {
		a.readMu.Lock()
		if ctx.Err() == nil {
			a.readCancel = nil
		}
		a.readMu.Unlock()
		cancel()
	}()
	raw, err := ai.ReadingAudio(ctx, text)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

func (a *App) SaveStudyPDF(title, encoded string) (bool, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
		return false, errors.New("PDF 内容无效")
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	path, err := runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
		Title:           "导出学习资料",
		DefaultFilename: sanitizeStudyPDFFilename(title),
		Filters:         []runtime.FileFilter{{DisplayName: "A4 PDF", Pattern: "*.pdf"}},
	})
	if err != nil || path == "" {
		return false, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".pdf") {
		path += ".pdf"
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".dedao-pdf-*.tmp")
	if err != nil {
		return false, errors.New("写入 PDF 失败")
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }
	if err := os.Chmod(tmpPath, 0600); err != nil {
		_ = tmp.Close()
		cleanup()
		return false, errors.New("写入 PDF 失败")
	}
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil {
		cleanup()
		return false, errors.New("写入 PDF 失败")
	}
	if err := sysutil.RenameRetry(tmpPath, path); err != nil {
		cleanup()
		return false, errors.New("写入 PDF 失败")
	}
	return true, nil
}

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
	base := a.getCtx()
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
	wailsApp := a.getApp()
	if wailsApp == nil {
		return false, errors.New("桌面窗口未就绪")
	}
	dlg := wailsApp.Dialog.SaveFile().
		SetMessage("导出学习资料").
		SetFilename(sanitizeStudyPDFFilename(title)).
		AddFilter("A4 PDF", "*.pdf")
	if win := a.getWindow(); win != nil {
		dlg.AttachToWindow(win)
	}
	path, err := dlg.PromptForSingleSelection()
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

const maxSaveImageBytes = 32 << 20

func sniffImageExt(data []byte) (string, bool) {
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return ".png", true
	}
	if bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) {
		return ".jpg", true
	}
	if bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")) {
		return ".gif", true
	}
	if len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return ".webp", true
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(trimmed) >= 4 {
		head := trimmed
		if len(head) > 64 {
			head = head[:64]
		}
		lowerHead := bytes.ToLower(head)
		if bytes.HasPrefix(lowerHead, []byte("<svg")) {
			return ".svg", true
		}
		if bytes.HasPrefix(lowerHead, []byte("<?xml")) && bytes.Contains(bytes.ToLower(trimmed), []byte("<svg")) {
			return ".svg", true
		}
	}
	return "", false
}

func isKnownImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		return true
	}
	return false
}

func sanitizeImageFilename(filename, ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		ext = ".png"
	} else if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	var b strings.Builder
	for _, r := range strings.TrimSpace(filename) {
		if unicode.IsControl(r) || strings.ContainsRune(`\/:*?"<>|`, r) {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	name := strings.TrimSpace(b.String())
	if existing := filepath.Ext(name); isKnownImageExt(existing) {
		name = strings.TrimSpace(name[:len(name)-len(existing)])
	}
	name = strings.Trim(name, ". ")
	if name == "" || sysutil.IsWindowsReservedName(name) {
		name = "图片"
	}
	runes := []rune(name)
	if len(runes) > 64 {
		name = strings.Trim(string(runes[:64]), ". ")
		if name == "" || sysutil.IsWindowsReservedName(name) {
			name = "图片"
		}
	}
	return name + ext
}

func decodeImagePayload(encoded string) ([]byte, string, error) {
	s := strings.TrimSpace(encoded)
	if s == "" {
		return nil, "", errors.New("图片内容为空")
	}
	if strings.HasPrefix(strings.ToLower(s), "data:") {
		comma := strings.IndexByte(s, ',')
		if comma < 0 {
			return nil, "", errors.New("图片内容无效")
		}
		meta := strings.ToLower(s[5:comma])
		if !strings.HasPrefix(meta, "image/") || !strings.Contains(meta, ";base64") {
			return nil, "", errors.New("图片格式无效")
		}
		s = s[comma+1:]
	}
	// Quick upper-bound check before allocating decode buffer (allow whitespace newlines).
	maxEncoded := base64.StdEncoding.EncodedLen(maxSaveImageBytes)
	compactLen := 0
	for i := 0; i < len(s); i++ {
		if s[i] != '\n' && s[i] != '\r' && s[i] != ' ' && s[i] != '\t' {
			compactLen++
		}
	}
	if compactLen == 0 || compactLen > maxEncoded+4 {
		return nil, "", errors.New("图片大小超出限制或内容无效")
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(data) == 0 || len(data) > maxSaveImageBytes {
		return nil, "", errors.New("图片内容无效")
	}
	ext, ok := sniffImageExt(data)
	if !ok {
		return nil, "", errors.New("不支持的图片格式")
	}
	return data, ext, nil
}

func (a *App) SaveImage(filename, encoded string) (bool, error) {
	data, ext, err := decodeImagePayload(encoded)
	if err != nil {
		return false, err
	}
	wailsApp := a.getApp()
	if wailsApp == nil {
		return false, errors.New("桌面窗口未就绪")
	}
	dlg := wailsApp.Dialog.SaveFile().
		SetMessage("保存图片").
		SetFilename(sanitizeImageFilename(filename, ext)).
		AddFilter("图片文件", "*.png;*.jpg;*.jpeg;*.webp;*.gif;*.svg")
	if win := a.getWindow(); win != nil {
		dlg.AttachToWindow(win)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil || path == "" {
		return false, err
	}
	existing := strings.ToLower(filepath.Ext(path))
	if existing != ext && !(ext == ".jpg" && existing == ".jpeg") {
		if isKnownImageExt(existing) {
			path = path[:len(path)-len(existing)] + ext
		} else {
			path += ext
		}
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".dedao-img-*.tmp")
	if err != nil {
		return false, errors.New("写入图片失败")
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }
	if err := os.Chmod(tmpPath, 0600); err != nil {
		_ = tmp.Close()
		cleanup()
		return false, errors.New("写入图片失败")
	}
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil {
		cleanup()
		return false, errors.New("写入图片失败")
	}
	if err := sysutil.RenameRetry(tmpPath, path); err != nil {
		cleanup()
		return false, errors.New("写入图片失败")
	}
	return true, nil
}

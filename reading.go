package main

import (
	"bytes"
	"dedao-learn/internal/ai"
	"encoding/base64"
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"os"
	"path/filepath"
	"strings"
)

func (a *App) ReadClip(text string) (string, error) {
	raw, err := ai.ReadingAudio(a.ctx, text)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

func (a *App) SaveStudyPDF(encoded string) (bool, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
		return false, errors.New("PDF 内容无效")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "导出学习资料", DefaultFilename: "学习资料.pdf", Filters: []runtime.FileFilter{{DisplayName: "A4 PDF", Pattern: "*.pdf"}}})
	if err != nil || path == "" {
		return false, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".pdf") {
		path += ".pdf"
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) {
		return false, errors.New("文件已存在，请改用新文件名")
	}
	if err != nil {
		return false, err
	}
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		os.Remove(path)
		return false, errors.New("写入 PDF 失败")
	}
	return true, nil
}

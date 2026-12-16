//go:build !darwin && !windows

package sysutil

import (
	"errors"
	"os/exec"
	"path/filepath"
)

// RevealInFileManager 在 Linux 桌面使用 xdg-open 打开所在目录。
func RevealInFileManager(path string) error {
	return exec.Command("xdg-open", filepath.Dir(path)).Start()
}

// CopyPNGToClipboard 在非 macOS/Windows 平台返回不支持错误。
func CopyPNGToClipboard(path string) error {
	return errors.New("当前系统暂不支持直接将图片写入系统剪贴板")
}

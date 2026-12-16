//go:build darwin

package sysutil

import "os/exec"

// RevealInFileManager 在 macOS Finder 中定位并选中指定文件或目录。
func RevealInFileManager(path string) error {
	return exec.Command("open", "-R", "--", path).Run()
}

// CopyPNGToClipboard 将 PNG 图片文件写入 macOS 系统剪贴板。
func CopyPNGToClipboard(path string) error {
	cmd := exec.Command("osascript",
		"-e", "on run argv",
		"-e", "set the clipboard to (read (POSIX file (item 1 of argv)) as «class PNGf»)",
		"-e", "end run",
		"--", path,
	)
	return cmd.Run()
}

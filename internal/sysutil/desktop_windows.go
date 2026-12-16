//go:build windows

package sysutil

import (
	"os"
	"os/exec"
	"path/filepath"
)

// RevealInFileManager 在 Windows 资源管理器中定位并选中指定文件或目录。
// explorer.exe 即使成功也可能返回非零退出码，因此使用 Start 异步拉起。
func RevealInFileManager(path string) error {
	clean := filepath.Clean(path)
	cmd := exec.Command("explorer.exe", "/select,"+clean)
	return cmd.Start()
}

// CopyPNGToClipboard 通过 PowerShell (STA) 将 PNG 图片写入 Windows 系统剪贴板，并在结束前释放文件锁。
func CopyPNGToClipboard(path string) error {
	script := `Add-Type -AssemblyName System.Windows.Forms; Add-Type -AssemblyName System.Drawing; $img = [System.Drawing.Image]::FromFile($env:DEDAO_CLIP_PATH); try { [System.Windows.Forms.Clipboard]::SetImage($img) } finally { $img.Dispose() }`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	cmd.Env = append(os.Environ(), "DEDAO_CLIP_PATH="+filepath.Clean(path))
	HideCmdWindow(cmd)
	return cmd.Run()
}

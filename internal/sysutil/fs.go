// Package sysutil 提供 macOS / Windows / Linux 跨平台文件系统、子进程与桌面交互辅助函数。
package sysutil

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// RenameRetry 封装 os.Rename；在 Windows 下针对杀毒软件/索引器瞬时占用做短暂退避重试。
func RenameRetry(oldpath, newpath string) error {
	err := os.Rename(oldpath, newpath)
	if err == nil || runtime.GOOS != "windows" {
		return err
	}
	backoffs := []time.Duration{
		25 * time.Millisecond,
		50 * time.Millisecond,
		100 * time.Millisecond,
		180 * time.Millisecond,
	}
	for _, d := range backoffs {
		time.Sleep(d)
		if err = os.Rename(oldpath, newpath); err == nil {
			return nil
		}
	}
	return err
}

// IsWindowsReservedName 判断文件名主干（去除首个扩展名前）是否为 Windows 设备保留字。
func IsWindowsReservedName(name string) bool {
	s := strings.TrimSpace(name)
	if s == "" {
		return false
	}
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		s = s[:dot]
	}
	switch strings.ToUpper(strings.TrimRight(s, " ")) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	default:
		return false
	}
}

// FileURL 将本地文件路径转换为跨平台合法的 file:// URI（兼容 Windows 盘符路径与特殊字符）。
func FileURL(p string) string {
	slashed := filepath.ToSlash(p)
	// Windows 绝对路径如 C:/Users/... 需要前导斜杠组成 file:///C:/...
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	var b strings.Builder
	b.Grow(len(slashed) + 16)
	b.WriteString("file://")
	for i := 0; i < len(slashed); i++ {
		switch slashed[i] {
		case '%':
			b.WriteString("%25")
		case '?':
			b.WriteString("%3F")
		case '#':
			b.WriteString("%23")
		case ' ':
			b.WriteString("%20")
		default:
			b.WriteByte(slashed[i])
		}
	}
	return b.String()
}

// SQLiteFileDSN 构造跨平台安全的 modernc.org/sqlite file: DSN。
func SQLiteFileDSN(path, query string) string {
	slashed := filepath.ToSlash(path)
	var b strings.Builder
	b.Grow(len(slashed) + len(query) + 16)
	b.WriteString("file:")
	for i := 0; i < len(slashed); i++ {
		switch slashed[i] {
		case '%':
			b.WriteString("%25")
		case '?':
			b.WriteString("%3F")
		case '#':
			b.WriteString("%23")
		default:
			b.WriteByte(slashed[i])
		}
	}
	if query != "" {
		if !strings.HasPrefix(query, "?") {
			b.WriteByte('?')
		}
		b.WriteString(query)
	}
	return b.String()
}

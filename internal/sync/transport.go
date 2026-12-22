// Package sync 提供细品得到（DedaoSip）全站零服务器多端云同步能力：
// 支持本机云盘文件夹（iCloud Drive / OneDrive / 坚果云 / Dropbox）与 RFC 4918 WebDAV，
// 按数据域生成快照并执行双向增量合并（LWW + 90 天删除墓碑 + ETag/SHA-256 快路径）。
package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"

	"dedao-learn/internal/sysutil"
)

var (
	// ErrConflict 表示远端快照已被其他终端更新（ETag 不匹配）。
	ErrConflict = errors.New("sync: remote conflict (etag mismatch)")
	// ErrInvalidPath 表示相对路径非法或存在路径穿越风险。
	ErrInvalidPath = errors.New("sync: invalid relative path")
	// ErrUnauthorized 表示远端认证失败或无权限。
	ErrUnauthorized = errors.New("sync: authentication failed")
	// ErrAlreadyRunning 表示已有同步任务正在执行。
	ErrAlreadyRunning = errors.New("sync: synchronization already running")
	// ErrNotConfigured 表示同步未启用或配置不完整。
	ErrNotConfigured = errors.New("sync: synchronization is not configured")
	// ErrAccountChanged 表示同步期间账号已切换，中止本地写入。
	ErrAccountChanged = errors.New("sync: account changed during sync")
)

// SyncTransport 零服务器云同步统一传输接口。
type SyncTransport interface {
	Test(ctx context.Context) error
	Get(ctx context.Context, relPath string) ([]byte, string /*etag*/, bool /*found*/, error)
	Put(ctx context.Context, relPath string, data []byte, expectedETag string) (string /*newETag*/, error)
	Delete(ctx context.Context, relPath string) error
}

// SHA256Hex 返回字节切片的小写十六进制 SHA-256 摘要。
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// NormalizeRelPath 规范化并严格校验同步相对路径（跨 macOS / Windows 安全，严防路径穿越）。
func NormalizeRelPath(relPath string) (string, error) {
	raw := strings.TrimSpace(relPath)
	if raw == "" {
		return "", fmt.Errorf("%w: empty path", ErrInvalidPath)
	}
	if strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("%w: NUL byte not allowed", ErrInvalidPath)
	}
	if strings.Contains(raw, "\\") {
		return "", fmt.Errorf("%w: backslash not allowed", ErrInvalidPath)
	}
	if strings.HasPrefix(raw, "/") {
		return "", fmt.Errorf("%w: absolute path not allowed", ErrInvalidPath)
	}
	// 检查 Windows 盘符前缀（例如 C:foo）
	if len(raw) >= 2 && raw[1] == ':' {
		return "", fmt.Errorf("%w: drive prefix not allowed", ErrInvalidPath)
	}

	rawParts := strings.Split(raw, "/")
	for _, seg := range rawParts {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("%w: invalid segment %q", ErrInvalidPath, seg)
		}
		if err := validatePathSegment(seg); err != nil {
			return "", err
		}
	}

	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("%w: path escapes root", ErrInvalidPath)
	}
	return cleaned, nil
}

func validatePathSegment(seg string) error {
	if strings.HasSuffix(seg, " ") || strings.HasSuffix(seg, ".") {
		return fmt.Errorf("%w: trailing space or dot in %q", ErrInvalidPath, seg)
	}
	for _, r := range seg {
		if r >= 0 && r <= 0x1F {
			return fmt.Errorf("%w: control character in %q", ErrInvalidPath, seg)
		}
		switch r {
		case ':', '*', '?', '"', '<', '>', '|', '\\', '/':
			return fmt.Errorf("%w: forbidden character %q in %q", ErrInvalidPath, r, seg)
		}
	}
	if sysutil.IsWindowsReservedName(seg) {
		return fmt.Errorf("%w: reserved Windows filename %q", ErrInvalidPath, seg)
	}
	return nil
}

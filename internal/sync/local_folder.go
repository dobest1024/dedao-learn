package sync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	gosync "sync"

	"dedao-learn/internal/sysutil"
)

const (
	localSyncTopDir = "_dedaosip"
	localSyncSubDir = "sync"
)

// LocalFolderTransport 基于本机云盘同步文件夹（iCloud Drive / OneDrive / 坚果云 / Dropbox 等）
// 的零服务器传输后端。读写路径严格约束在 <root>/_dedaosip/sync/<relPath>。
type LocalFolderTransport struct {
	rootDir string
	mu      gosync.Mutex
}

// ExpandUserPath 展开路径开头的 ~/ 或 ~\（若存在）。
func ExpandUserPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

// NewLocalFolderTransport 创建本机云盘目录同步传输后端。
func NewLocalFolderTransport(rootDir string) (*LocalFolderTransport, error) {
	expanded := ExpandUserPath(rootDir)
	if expanded == "" {
		return nil, errors.New("请填写本机云盘同步目录路径")
	}
	if strings.ContainsRune(expanded, 0) {
		return nil, errors.New("同步目录路径包含非法字符")
	}
	clean := filepath.Clean(expanded)
	if !filepath.IsAbs(clean) {
		return nil, errors.New("本机云盘同步目录必须为绝对路径")
	}
	return &LocalFolderTransport{rootDir: clean}, nil
}

// RootDir 返回规范化后的根目录。
func (t *LocalFolderTransport) RootDir() string {
	return t.rootDir
}

func (t *LocalFolderTransport) resolveSyncRoot(create bool) (realRoot, syncRoot string, err error) {
	info, err := os.Stat(t.rootDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("本机同步目录不存在：%s", t.rootDir)
		}
		return "", "", fmt.Errorf("无法访问本机同步目录：%w", err)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("本机同步路径不是目录：%s", t.rootDir)
	}
	realRoot, err = filepath.EvalSymlinks(t.rootDir)
	if err != nil {
		return "", "", fmt.Errorf("解析本机同步目录失败：%w", err)
	}
	syncRoot = filepath.Join(realRoot, localSyncTopDir, localSyncSubDir)
	if create {
		if err := os.MkdirAll(syncRoot, 0o755); err != nil {
			return "", "", fmt.Errorf("创建同步子目录失败：%w", err)
		}
	}
	if _, statErr := os.Stat(syncRoot); statErr == nil {
		evalSync, err := filepath.EvalSymlinks(syncRoot)
		if err != nil {
			return "", "", fmt.Errorf("校验同步子目录失败：%w", err)
		}
		if !isPathWithinBase(realRoot, evalSync) {
			return "", "", fmt.Errorf("%w: sync directory escapes root via symlink", ErrInvalidPath)
		}
		syncRoot = evalSync
	}
	return realRoot, syncRoot, nil
}

func (t *LocalFolderTransport) resolveTarget(relPath string, createBase bool) (syncRoot, target string, err error) {
	norm, err := NormalizeRelPath(relPath)
	if err != nil {
		return "", "", err
	}
	_, syncRoot, err = t.resolveSyncRoot(createBase)
	if err != nil {
		return "", "", err
	}
	target = filepath.Clean(filepath.Join(syncRoot, filepath.FromSlash(norm)))
	if !isPathWithinBase(syncRoot, target) {
		return "", "", fmt.Errorf("%w: target escapes sync root", ErrInvalidPath)
	}
	// 检查已存在祖先目录或文件是否通过符号链接逃逸
	check := target
	for {
		if _, err := os.Lstat(check); err == nil {
			if eval, err := filepath.EvalSymlinks(check); err == nil {
				if eval != syncRoot && !isPathWithinBase(syncRoot, eval) {
					return "", "", fmt.Errorf("%w: symlink escapes sync root", ErrInvalidPath)
				}
			}
			break
		}
		parent := filepath.Dir(check)
		if parent == check || parent == syncRoot {
			break
		}
		check = parent
	}
	return syncRoot, target, nil
}

func isPathWithinBase(baseDir, target string) bool {
	rel, err := filepath.Rel(baseDir, target)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Test 验证本机同步根目录存在、可创建 _dedaosip/sync 子目录且具备读写权限。
func (t *LocalFolderTransport) Test(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	_, syncRoot, err := t.resolveSyncRoot(true)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(syncRoot, ".dedaosip-probe-*.tmp")
	if err != nil {
		return fmt.Errorf("同步目录不可写：%w", err)
	}
	probeName := f.Name()
	_, wErr := f.WriteString("ok")
	cErr := f.Close()
	_ = os.Remove(probeName)
	if wErr != nil {
		return fmt.Errorf("同步目录写入测试失败：%w", wErr)
	}
	if cErr != nil {
		return fmt.Errorf("同步目录关闭测试文件失败：%w", cErr)
	}
	return nil
}

// Get 读取指定相对路径的文件并返回内容与 SHA-256 ETag。
func (t *LocalFolderTransport) Get(ctx context.Context, relPath string) ([]byte, string, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", false, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	_, target, err := t.resolveTarget(relPath, false)
	if err != nil {
		return nil, "", false, err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, "", false, nil
		}
		return nil, "", false, err
	}
	return data, SHA256Hex(data), true, nil
}

// Put 通过原子临时文件 + sysutil.RenameRetry 写入数据，校验可选的 expectedETag，返回新 SHA-256 ETag。
func (t *LocalFolderTransport) Put(ctx context.Context, relPath string, data []byte, expectedETag string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	syncRoot, target, err := t.resolveTarget(relPath, true)
	if err != nil {
		return "", err
	}
	parentDir := filepath.Dir(target)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return "", fmt.Errorf("创建目标父目录失败：%w", err)
	}
	if evalParent, err := filepath.EvalSymlinks(parentDir); err == nil {
		if evalParent != syncRoot && !isPathWithinBase(syncRoot, evalParent) {
			return "", fmt.Errorf("%w: parent escapes sync root", ErrInvalidPath)
		}
	}

	if expectedETag != "" {
		existing, err := os.ReadFile(target)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", ErrConflict
			}
			return "", err
		}
		if SHA256Hex(existing) != expectedETag {
			return "", ErrConflict
		}
	}

	tmp, err := os.CreateTemp(parentDir, ".dedaosip-sync-*.tmp")
	if err != nil {
		return "", fmt.Errorf("创建临时同步文件失败：%w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	_ = tmp.Chmod(0o600)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("写入临时同步文件失败：%w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("刷新临时同步文件失败：%w", err)
	}
	// Windows 下必须在 Rename 前关闭句柄
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("关闭临时同步文件失败：%w", err)
	}
	if err := sysutil.RenameRetry(tmpPath, target); err != nil {
		return "", fmt.Errorf("替换同步文件失败：%w", err)
	}
	cleanup = false
	return SHA256Hex(data), nil
}

// Delete 删除指定相对路径的同步文件（不存在时幂等返回 nil）。
func (t *LocalFolderTransport) Delete(ctx context.Context, relPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	_, target, err := t.resolveTarget(relPath, false)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

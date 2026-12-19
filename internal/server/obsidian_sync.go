package server

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"dedao-learn/internal/sysutil"
)

// 使用来源标识匹配原文件，用正文摘要识别用户对生成区的手工修改。
var obsidianMarker = regexp.MustCompile(`(?m)^<!-- dedaosip:([a-f0-9]{64}):([a-f0-9]{64}) -->\r?\n`)

const obsidianEnd = "<!-- /dedaosip -->"

var obsidianLinkFile = os.Link

func normalizeLF(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// 区内有人工编辑时不接管原文件，区外的内容在下次更新时原样保留。
func managedSection(raw []byte) (id, prefix, suffix string) {
	loc := obsidianMarker.FindSubmatchIndex(raw)
	if loc == nil {
		return "", "", ""
	}
	prefix = string(raw[:loc[0]])
	rest := string(raw[loc[1]:])
	endIdx := strings.LastIndex(rest, obsidianEnd)
	if endIdx < 0 {
		return "", "", ""
	}
	body := normalizeLF(rest[:endIdx])
	suffix = rest[endIdx+len(obsidianEnd):]
	if fmt.Sprintf("%x", sha256.Sum256([]byte(body))) != string(raw[loc[4]:loc[5]]) {
		return "", "", ""
	}
	return string(raw[loc[2]:loc[3]]), prefix, suffix
}

func obsidianFiles(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if id, _, _ := managedSection(raw); id != "" {
			files[id] = path
		}
	}
	return files, nil
}

func createObsidianFileExclusive(dst, content string, mode os.FileMode) error {
	nf, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, writeErr := nf.WriteString(content)
	closeErr := nf.Close()
	if writeErr != nil {
		_ = os.Remove(dst)
		return writeErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	return nil
}

func syncObsidianFile(dir string, files map[string]string, source, title, header, body string) error {
	body = normalizeLF(body)
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(source)))
	section := fmt.Sprintf("<!-- dedaosip:%s:%x -->\n%s%s", id, sha256.Sum256([]byte(body)), body, obsidianEnd)
	path := files[id]
	content := header + section + "\n"
	mode := os.FileMode(0600)
	var original []byte
	if path != "" {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("目标文件已变更，请重试")
		}
		mode = info.Mode().Perm()
		original, err = os.ReadFile(path)
		if err != nil {
			return err
		}
		if oldID, prefix, suffix := managedSection(original); oldID == id {
			content = prefix + section + suffix
		} else {
			return fmt.Errorf("笔记已修改，请重试")
		}
		if normalizeLF(content) == normalizeLF(string(original)) {
			return nil
		}
	}
	f, err := os.CreateTemp(dir, ".dedao-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(mode); err == nil {
		_, err = f.WriteString(content)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if path != "" {
		current, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(current) != string(original) {
			return fmt.Errorf("同步期间笔记已修改，请重试")
		}
		return sysutil.RenameRetry(f.Name(), path)
	}
	// 新文件使用不覆盖的原子创建，保留旧版本、用户文件和同名课程。
	// 优先用硬链接；若文件系统不支持硬链接（如 exFAT/FAT32/NAS/FUSE），回退到 O_CREATE|O_EXCL 独占创建。
	useExclFallback := false
	for i := 1; ; i++ {
		name := title
		if i > 1 {
			name = fmt.Sprintf("%s-%d", title, i)
		}
		dst := filepath.Join(dir, name+".md")
		if !useExclFallback {
			err = obsidianLinkFile(f.Name(), dst)
			if err == nil {
				return nil
			}
			if os.IsExist(err) {
				continue
			}
			useExclFallback = true
		}
		err = createObsidianFileExclusive(dst, content, mode)
		if err == nil {
			return nil
		}
		if !os.IsExist(err) {
			return err
		}
	}
}

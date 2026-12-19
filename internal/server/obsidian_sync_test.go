package server

import (
	"dedao-learn/internal/db"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestObsidianSyncProtectsManualNotesAndExportsAll(t *testing.T) {
	s := newBrainTestServer(t)
	vault := t.TempDir()
	dir := filepath.Join(vault, "notes")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	manual := filepath.Join(dir, "同名.md")
	if err := os.WriteFile(manual, []byte("手写"), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1002; i++ {
		id := "a"
		if i == 0 {
			id = "b"
		}
		if _, err := s.db.CreateHighlight(db.Highlight{ProductEnid: id, ProductTitle: "同名", LessonKind: "course", LessonEnid: id, Text: fmt.Sprintf("摘录 %04d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	blocks := make([]db.Block, 1001)
	for i := range blocks {
		blocks[i] = db.Block{Type: "elite", Text: fmt.Sprintf("重点 %04d", i)}
	}
	if err := s.db.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: "a", ProductEnid: "a"}, blocks); err != nil {
		t.Fatal(err)
	}
	syncNotes := func() {
		rec, out := doBrainJSON(t, s, "POST", "/api/integrations/obsidian/sync", map[string]any{"vaultPath": vault, "folderName": "notes", "includeElites": true})
		if rec.Code != 200 {
			t.Fatal(rec.Code)
		}
		data := out["data"].(map[string]any)
		if data["totalHighlights"] != float64(1002) || data["writtenFiles"] != float64(2) {
			t.Fatal("incomplete export", data)
		}
	}
	read := func(path string) string {
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return string(raw)
	}
	syncNotes()
	if read(manual) != "手写" {
		t.Fatal("manual note overwritten")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	if len(files) != 3 {
		t.Fatal(files)
	}
	for _, path := range files {
		if path == manual {
			continue
		}
		raw := read(path)
		if strings.Contains(raw, "摘录 0001") {
			if strings.Count(raw, "摘录 ") != 1001 || strings.Count(raw, "重点 ") != 1001 {
				t.Fatal("missing notes")
			}
		} else if !strings.Contains(raw, "摘录 0000") {
			t.Fatal("missing second course")
		}
		if err := os.WriteFile(path, []byte(raw+"我的补充"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	syncNotes()
	after, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	if len(after) != 3 {
		t.Fatal("duplicate exports", after)
	}
	for _, path := range files {
		if path != manual && strings.Count(read(path), "我的补充") != 1 {
			t.Fatal("manual addition lost")
		}
	}
	if _, err := s.db.CreateActionItem(db.ActionItem{ProductEnid: "a", Text: "新行动"}); err != nil {
		t.Fatal(err)
	}
	syncNotes()
	for _, path := range files {
		raw := read(path)
		if !strings.Contains(raw, "摘录 0001") {
			continue
		}
		if !strings.Contains(raw, "新行动") || !strings.HasSuffix(raw, "我的补充") {
			t.Fatal("managed section did not update independently")
		}
		edited := strings.Replace(raw, "新行动", "用户手改", 1)
		if err := os.WriteFile(path, []byte(edited), 0600); err != nil {
			t.Fatal(err)
		}
		syncNotes()
		syncNotes()
		copies, _ := filepath.Glob(filepath.Join(dir, "*.md"))
		if read(path) != edited || len(copies) != 4 {
			t.Fatal("conflict should create exactly one new copy")
		}
	}

}

func TestObsidianSyncCRLFEndMarkerAndExclusiveFallback(t *testing.T) {
	s := newBrainTestServer(t)
	vault := t.TempDir()
	dir := filepath.Join(vault, "notes")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	// 正文字面量包含 <!-- /dedaosip --> 时不得截断受控区
	if _, err := s.db.CreateHighlight(db.Highlight{
		ProductEnid:  "p_marker",
		ProductTitle: "含标记\t课程\x00\x1f",
		LessonKind:   "course",
		LessonEnid:   "l1",
		Text:         "正文里出现字面量 <!-- /dedaosip --> 也不应截断",
		Note:         "第一行\r\n第二行",
	}); err != nil {
		t.Fatal(err)
	}
	if got := safeMarkdownName("含标记\t课程\x00\x1f"); strings.ContainsAny(got, "\t\x00\x1f") || got != "含标记课程" {
		t.Fatalf("safeMarkdownName failed to strip control chars: %q", got)
	}

	syncOnce := func() {
		t.Helper()
		rec, _ := doBrainJSON(t, s, "POST", "/api/integrations/obsidian/sync", map[string]any{
			"vaultPath":  vault,
			"folderName": "notes",
		})
		if rec.Code != 200 {
			t.Fatalf("sync failed: %d", rec.Code)
		}
	}

	// 1. 验证非硬链接文件系统自动回退 O_CREATE|O_EXCL 原子独占创建
	manual := filepath.Join(dir, "含标记课程.md")
	if err := os.WriteFile(manual, []byte("手工原稿"), 0600); err != nil {
		t.Fatal(err)
	}
	origLink := obsidianLinkFile
	obsidianLinkFile = func(string, string) error {
		return errors.New("operation not supported")
	}
	defer func() { obsidianLinkFile = origLink }()

	syncOnce()
	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	if len(files) != 2 {
		t.Fatalf("expected manual + 1 synced file via O_EXCL fallback, got %v", files)
	}
	var syncedPath string
	for _, f := range files {
		if f != manual {
			syncedPath = f
		}
	}
	raw, err := os.ReadFile(syncedPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "正文里出现字面量 <!-- /dedaosip --> 也不应截断") {
		t.Fatalf("unexpected synced content: %s", string(raw))
	}

	// 2. 模拟 Windows CRLF 行尾 + 区外手工追加，重复同步不得生成 -2.md / -3.md
	crlf := strings.ReplaceAll(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n", "\r\n") + "区外手写补充\r\n"
	if err := os.WriteFile(syncedPath, []byte(crlf), 0600); err != nil {
		t.Fatal(err)
	}
	syncOnce()
	afterCRLF, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	if len(afterCRLF) != 2 {
		t.Fatalf("CRLF file re-sync must not create duplicate file: %v", afterCRLF)
	}

	// 3. 新增一条划线后同步：应原地更新 CRLF 文件并保留区外手写补充，不生成新副本
	if _, err := s.db.CreateHighlight(db.Highlight{
		ProductEnid:  "p_marker",
		ProductTitle: "含标记\t课程\x00\x1f",
		LessonKind:   "course",
		LessonEnid:   "l1",
		Text:         "第二条划线内容",
	}); err != nil {
		t.Fatal(err)
	}
	syncOnce()
	afterUpdate, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	if len(afterUpdate) != 2 {
		t.Fatalf("CRLF file update must not create duplicate file: %v", afterUpdate)
	}
	updatedRaw, err := os.ReadFile(syncedPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updatedRaw), "第二条划线内容") || !strings.Contains(string(updatedRaw), "区外手写补充") {
		t.Fatalf("updated CRLF file missing new highlight or manual suffix: %s", string(updatedRaw))
	}
}

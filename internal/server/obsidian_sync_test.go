package server

import (
	"dedao-learn/internal/db"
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

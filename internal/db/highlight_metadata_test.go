package db

import "testing"

func TestHighlightMetadata(t *testing.T) {
	d := openTestDB(t)
	h, err := d.CreateHighlight(Highlight{Text: "旧摘录", Note: "原想法", LessonEnid: "a", Tags: []string{" A", "A", "B"}})
	if err != nil {
		t.Fatal(err)
	}
	a := HighlightAnchor{BlockIndex: 7, StartOffset: 1, EndOffset: 3, Exact: "新文", Before: "前", After: "后"}
	if _, err = d.UpdateHighlight(h.ID, HighlightPatch{Anchor: &a}); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetHighlight(h.ID)
	if err != nil || len(got.Tags) != 2 || got.Text != h.Text || got.Note != h.Note || got.BlockIndex != 7 || got.Anchor == nil || *got.Anchor != a {
		t.Fatalf("%+v %v", got, err)
	}
	tags := []string{}
	if got, err = d.UpdateHighlight(h.ID, HighlightPatch{Tags: &tags}); err != nil || len(got.Tags) != 0 || got.Anchor == nil {
		t.Fatal(got, err)
	}
}

func TestWalkBalancesCourses(t *testing.T) {
	d := openTestDB(t)
	for _, p := range []string{"a", "a", "a", "b"} {
		if _, err := d.CreateHighlight(Highlight{Text: p, ProductEnid: p, LessonEnid: p}); err != nil {
			t.Fatal(err)
		}
	}
	last := ""
	seen := map[string]bool{}
	for i := 0; i < 6; i++ {
		w, err := d.WalkFor("user", "highlight")
		if err != nil || w == nil || w.Highlight.ProductEnid == last {
			t.Fatal(i, w, err)
		}
		last = w.Highlight.ProductEnid
		seen[w.Highlight.ID] = true
	}
	if len(seen) != 4 {
		t.Fatal(seen)
	}
}

func TestCacheDoesNotImplyStudy(t *testing.T) {
	d := openTestDB(t)
	if err := d.SaveLessonContent(ArticleRow{Enid: "lesson", Kind: "course", ProductEnid: "product", Title: "课文", PlainText: "材料"}, nil); err != nil {
		t.Fatal(err)
	}
	if ok, _ := d.StudyEvidence("product", "course", "lesson"); ok {
		t.Fatal("缓存误识别为学习")
	}
	if err := d.RecordPulse("product", "lesson", "listen", 16); err != nil {
		t.Fatal(err)
	}
	if ok, at := d.StudyEvidence("product", "course", "lesson"); !ok || at == 0 {
		t.Fatal(ok, at)
	}
	if ok, _ := d.StudyEvidence("product", "course", "other"); ok {
		t.Fatal("读过的其他讲不能替代当前讲")
	}
}

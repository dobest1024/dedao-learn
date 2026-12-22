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

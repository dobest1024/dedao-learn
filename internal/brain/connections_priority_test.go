package brain

import (
	"testing"

	"dedao-learn/internal/db"
)

func TestFindConnectionsPersonalMemoryNotCrowdedOut(t *testing.T) {
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	if err := d.UpsertProduct(db.Product{Enid: "p_same", Category: "bauhinia", Kind: "course", Title: "系统思维课"}); err != nil {
		t.Fatal(err)
	}
	// 同一门课下插入 3 篇未学习但高相关的缓存文稿（延伸阅读）
	for _, id := range []string{"a1", "a2", "a3"} {
		if err := d.SaveLessonContent(db.ArticleRow{
			Kind: "course", Enid: id, ProductEnid: "p_same",
			Title:     "反馈回路与系统杠杆点",
			PlainText: "反馈回路与系统杠杆点决定复杂系统的演化速度，核心概念是延迟和正负反馈回路。",
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	// 同一门课下用户有一条个人划线（我的笔记）
	if _, err := d.CreateHighlight(db.Highlight{
		ProductEnid: "p_same", ProductTitle: "系统思维课",
		LessonKind: "course", LessonEnid: "a3", LessonTitle: "反馈回路与系统杠杆点",
		Text: "延迟会放大系统震荡", Note: "我在项目管理里遇到过同样的问题",
	}); err != nil {
		t.Fatal(err)
	}

	conns, err := FindConnections(d, "course", "other", "反馈回路 系统杠杆点 延迟 震荡", 2)
	if err != nil {
		t.Fatal(err)
	}
	foundPersonal := false
	for _, c := range conns {
		if c.Memory != "延伸阅读" {
			foundPersonal = true
		}
	}
	if !foundPersonal {
		t.Fatalf("personal memory was crowded out by unstudied cached articles: %+v", conns)
	}
}

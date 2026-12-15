package db

import (
	"strings"
	"testing"
	"time"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestProductsAndArticlesLifecycle(t *testing.T) {
	d := openTestDB(t)

	err := d.SyncProducts("bauhinia", []Product{
		{Enid: "prod_econ", Category: "bauhinia", Kind: "course", Title: "薛兆丰的经济学讲义", Author: "薛兆丰", Intro: "用经济学思维看世界", TotalCount: 100, PublishCount: 100, IsFinished: true},
		{Enid: "prod_old", Category: "bauhinia", Kind: "course", Title: "旧课", Author: "甲"},
	})
	if err != nil {
		t.Fatalf("SyncProducts: %v", err)
	}

	grp := "经济学"
	pin := true
	p, err := d.PatchProduct("prod_econ", &grp, &pin)
	if err != nil {
		t.Fatalf("PatchProduct: %v", err)
	}
	if p.CustomGroup != "经济学" || !p.Pinned {
		t.Fatalf("unexpected patched product: %+v", p)
	}

	// 二次同步：保留 customGroup/pinned，清理远程移除项
	err = d.SyncProducts("bauhinia", []Product{
		{Enid: "prod_econ", Category: "bauhinia", Kind: "course", Title: "薛兆丰的经济学讲义（修订）", Author: "薛兆丰", Intro: "用经济学思维看世界"},
	})
	if err != nil {
		t.Fatalf("re-SyncProducts: %v", err)
	}
	list, err := d.ListProducts("bauhinia")
	if err != nil || len(list) != 1 {
		t.Fatalf("ListProducts len=%d err=%v", len(list), err)
	}
	if list[0].CustomGroup != "经济学" || !list[0].Pinned || !strings.Contains(list[0].Title, "修订") {
		t.Fatalf("preserved fields mismatch: %+v", list[0])
	}

	// 同步章节单讲与正文
	err = d.SyncCourseArticles("prod_econ", []ArticleRow{
		{Kind: "course", Enid: "les_1", Title: "01 稀缺与选择", OrderNum: 1, Duration: 620},
		{Kind: "course", Enid: "les_2", Title: "02 沉没成本不是成本", OrderNum: 2, Duration: 580},
	})
	if err != nil {
		t.Fatalf("SyncCourseArticles: %v", err)
	}

	blocks := []Block{
		{Type: "header", Level: 2, Text: "什么是沉没成本"},
		{Type: "paragraph", Text: "沉没成本是指已经发生且不可收回的付出，理性决策应当面向边际与未来。"},
		{Type: "elite", Text: "划重点：沉没成本不是成本，做决策只看边际成本与边际收益。"},
	}
	err = d.SaveLessonContent(ArticleRow{
		Kind:        "course",
		Enid:        "les_2",
		ProductEnid: "prod_econ",
		Title:       "02 沉没成本不是成本",
		PlainText:   "什么是沉没成本\n沉没成本是指已经发生且不可收回的付出，理性决策应当面向边际与未来。\n划重点：沉没成本不是成本，做决策只看边际成本与边际收益。",
	}, blocks)
	if err != nil {
		t.Fatalf("SaveLessonContent: %v", err)
	}

	prev, next := d.Neighbors("course", "les_2")
	if prev != "les_1" || next != "" {
		t.Fatalf("Neighbors got prev=%q next=%q", prev, next)
	}

	readTrue := true
	if err := d.SaveLessonProgress("course", "les_2", 123.5, 580, &readTrue); err != nil {
		t.Fatalf("SaveLessonProgress: %v", err)
	}
	ar, err := d.GetArticle("course", "les_2")
	if err != nil || !ar.IsRead || ar.ListenPosition != 123.5 {
		t.Fatalf("GetArticle after progress: %+v err=%v", ar, err)
	}
}

func TestHighlightsSearchWalkAndMarkdownExport(t *testing.T) {
	d := openTestDB(t)

	// 空库漫步应返回 nil
	if w, err := d.Walk("all"); err != nil || w != nil {
		t.Fatalf("expected nil walk on empty db, got %+v err=%v", w, err)
	}

	_ = d.SyncProducts("bauhinia", []Product{
		{Enid: "prod_1", Category: "bauhinia", Kind: "course", Title: "经济学讲义", Author: "薛兆丰", Intro: "深入理解稀缺与博弈"},
	})
	_ = d.SaveLessonContent(ArticleRow{
		Kind:        "course",
		Enid:        "les_10",
		ProductEnid: "prod_1",
		Title:       "第十讲 边际革命与复利思维",
		PlainText:   "在不确定性世界中，理解边际递减规律与长期复利效应，能帮我们做出更清醒的判断。",
	}, []Block{
		{Type: "paragraph", Text: "在不确定性世界中，理解边际递减规律与长期复利效应，能帮我们做出更清醒的判断。"},
		{Type: "elite", Text: "本讲重点：边际决定价格，长期主义依赖复利。"},
	})

	h, err := d.CreateHighlight(Highlight{
		ProductEnid: "prod_1",
		LessonEnid:  "les_10",
		LessonKind:  "course",
		BlockIndex:  0,
		StartOffset: 11,
		EndOffset:   25,
		Text:        "理解边际递减规律与长期复利效应",
		Note:        "投资与学习都要看长期斜率",
		AudioTime:   95,
		Color:       "celadon",
		IsQuote:     true,
	})
	if err != nil {
		t.Fatalf("CreateHighlight: %v", err)
	}
	if h.ProductTitle != "经济学讲义" || h.Author != "薛兆丰" {
		t.Fatalf("auto-filled metadata missing: %+v", h)
	}

	// 更新划线
	newNote := "投资与学习都要关注边际收益和斜率"
	newColor := "indigo"
	h2, err := d.UpdateHighlight(h.ID, HighlightPatch{Note: &newNote, Color: &newColor})
	if err != nil || h2.Color != "indigo" || h2.Note != newNote {
		t.Fatalf("UpdateHighlight: %+v err=%v", h2, err)
	}

	// 查询过滤
	list, total, err := d.ListHighlights(HighlightFilter{Product: "prod_1", Color: "indigo", Q: "斜率"})
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("ListHighlights total=%d len=%d err=%v", total, len(list), err)
	}

	// FTS5 trigram 中文搜索（>=3 字）
	sr, err := d.Search("边际递减")
	if err != nil {
		t.Fatalf("Search 4-char: %v", err)
	}
	if len(sr.Lessons) != 1 || !strings.Contains(sr.Lessons[0].Snippet, "<mark>边际递减</mark>") {
		t.Fatalf("Search lessons miss or bad mark: %+v", sr.Lessons)
	}
	if len(sr.Highlights) != 1 {
		t.Fatalf("Search highlights miss: %+v", sr.Highlights)
	}

	// 2 字中文短词搜索（子串回退）
	sr2, err := d.Search("复利")
	if err != nil || len(sr2.Lessons) == 0 || !strings.Contains(sr2.Lessons[0].Snippet, "<mark>复利</mark>") {
		t.Fatalf("Search 2-char failed: %+v err=%v", sr2, err)
	}

	// 随机漫步各过滤项
	for _, f := range []string{"all", "highlight", "note", "elite"} {
		w, err := d.Walk(f)
		if err != nil || w == nil {
			t.Fatalf("Walk(%s) got %+v err=%v", f, w, err)
		}
		if f == "elite" && (w.Kind != "elite" || w.Elite == nil || !strings.Contains(w.Elite.Text, "本讲重点")) {
			t.Fatalf("Walk(elite) mismatch: %+v", w)
		}
		if (f == "highlight" || f == "note") && (w.Kind != "highlight" || w.Highlight == nil) {
			t.Fatalf("Walk(%s) mismatch: %+v", f, w)
		}
	}

	// Markdown 导出（Obsidian YAML frontmatter）
	fname, md, err := d.ExportMarkdown("prod_1")
	if err != nil {
		t.Fatalf("ExportMarkdown: %v", err)
	}
	if fname != "经济学讲义.md" {
		t.Fatalf("unexpected export filename: %s", fname)
	}
	for _, want := range []string{"---\n", `title: "经济学讲义"`, "> 理解边际递减规律与长期复利效应", "⏱ 01:35", "**想法**：投资与学习都要关注边际收益和斜率"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}

	// 删除划线后 FTS 不再命中该划线
	if err := d.DeleteHighlight(h.ID); err != nil {
		t.Fatalf("DeleteHighlight: %v", err)
	}
	sr3, _ := d.Search("长期斜率")
	if len(sr3.Highlights) != 0 {
		t.Fatalf("deleted highlight still in FTS: %+v", sr3.Highlights)
	}
}

func TestStatsAndCaches(t *testing.T) {
	d := openTestDB(t)
	base := time.Date(2026, 5, 10, 21, 30, 0, 0, time.Local)
	cur := base
	d.SetClock(func() time.Time { return cur })

	_ = d.SyncProducts("bauhinia", []Product{
		{Enid: "p1", Category: "bauhinia", Title: "课程甲", Cover: "https://img/1.jpg"},
	})
	readTrue := true
	_ = d.SaveLessonProgress("course", "l1", 30, 300, &readTrue)

	// 连续三天学习心跳
	cur = base.AddDate(0, 0, -2)
	_ = d.RecordPulse("p1", "l1", "read", 60)
	cur = base.AddDate(0, 0, -1)
	_ = d.RecordPulse("p1", "l1", "listen", 120)
	cur = base
	_ = d.RecordPulse("p1", "l1", "ebook", 30)

	st, err := d.Stats()
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if st.TotalSeconds != 210 || st.TodaySeconds != 30 || st.StreakDays != 3 || st.ActiveDays != 3 || st.LessonsRead != 1 {
		t.Fatalf("Stats mismatch: %+v", st)
	}
	if len(st.Days) != 364 || len(st.Hours) != 24 || st.Hours[21] != 210 {
		t.Fatalf("Days/Hours mismatch: days=%d hr21=%d", len(st.Days), st.Hours[21])
	}
	if st.Modalities.Read != 60 || st.Modalities.Listen != 120 || st.Modalities.Ebook != 30 {
		t.Fatalf("Modalities mismatch: %+v", st.Modalities)
	}
	if len(st.TopProducts) != 1 || st.TopProducts[0].Title != "课程甲" || st.TopProducts[0].Seconds != 210 {
		t.Fatalf("TopProducts mismatch: %+v", st.TopProducts)
	}

	// Settings / AI cache / Ebook chunk / Downloads
	if err := d.SetSetting("theme", "bone-seal"); err != nil {
		t.Fatal(err)
	}
	if v, _ := d.GetSetting("theme"); v != "bone-seal" {
		t.Fatalf("GetSetting got %q", v)
	}
	_ = d.SetAICache("guide:course:l1", "## 核心要点")
	if v, ok, _ := d.GetAICache("guide:course:l1"); !ok || v != "## 核心要点" {
		t.Fatalf("GetAICache got %q ok=%v", v, ok)
	}
	_ = d.PutEbookChunk("eb1", "ch1", 0, "800x600", `{"pages":[]}`)
	if v, ok, _ := d.GetEbookChunk("eb1", "ch1", 0, "800x600"); !ok || v != `{"pages":[]}` {
		t.Fatalf("GetEbookChunk got %q ok=%v", v, ok)
	}
	_ = d.PutDownload(Download{Kind: "course", Enid: "l1", Title: "第一讲", Status: "queued"})
	_ = d.ResetRunningDownloads()
	dls, err := d.ListDownloads()
	if err != nil || len(dls) != 1 || dls[0].Status != "error" {
		t.Fatalf("ListDownloads got %+v err=%v", dls, err)
	}
}

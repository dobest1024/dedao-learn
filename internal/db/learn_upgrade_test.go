package db

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func openLearnTestDB(t *testing.T) *DB {
	t.Helper()
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func chunkJSON(t *testing.T, svgs ...string) string {
	t.Helper()
	pages := make([]map[string]any, 0, len(svgs))
	for _, s := range svgs {
		pages = append(pages, map[string]any{"svg": s, "width": 720, "height": 960})
	}
	b, _ := json.Marshal(map[string]any{"pages": pages, "isEnd": false, "nextIndex": 0})
	return string(b)
}

func TestExtractSVGPlainText(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 720 960"><style>.a{fill:#000}</style>` +
		`<text x="40" y="100">第一章</text>` +
		`<text x="40" y="140"><tspan x="40 56 72">系统</tspan><tspan>1 &amp; 系统2</tspan></text>` +
		`<text x="100" y="140">&lt;快思考&gt;</text>` +
		`<text x="40" y="180">直觉&#x5FEB;于理性&nbsp;</text>` +
		`<image href="x.png"/></svg>`
	got := ExtractSVGPlainText(svg)
	want := "第一章\n系统1 & 系统2<快思考>\n直觉快于理性"
	if got != want {
		t.Fatalf("ExtractSVGPlainText:\n got %q\nwant %q", got, want)
	}
	if ExtractSVGPlainText("") != "" || ExtractSVGPlainText("<svg></svg>") != "" {
		t.Fatal("empty svg should yield empty text")
	}
}

func TestEbookChapterTextsIndexingAndBackfill(t *testing.T) {
	d := openLearnTestDB(t)
	_ = d.UpsertProduct(Product{Enid: "eb1", Category: "ebook", Kind: "ebook", Title: "思考快与慢", Author: "卡尼曼"})
	_ = d.PutEntityCache("ebook_info", "eb1", `{"title":"思考快与慢","chapters":[{"chapterId":"ch1","title":"第一章 两个系统","index":0}]}`, 0)

	// 写入两个分片（同一版式），合并后整章文本入库并进 FTS5
	if err := d.PutEbookChunk("eb1", "ch1", 0, "L1", chunkJSON(t, `<svg><text y="10">锚定效应让人高估初始数字</text></svg>`)); err != nil {
		t.Fatal(err)
	}
	if err := d.PutEbookChunk("eb1", "ch1", 1, "L1", chunkJSON(t, `<svg><text y="10">可得性启发影响风险判断</text></svg>`)); err != nil {
		t.Fatal(err)
	}
	ch, err := d.GetEbookChapterText("eb1", "ch1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ch.PlainText, "锚定效应") || !strings.Contains(ch.PlainText, "可得性启发") {
		t.Fatalf("chapter text not merged: %q", ch.PlainText)
	}
	if ch.ChapterTitle != "第一章 两个系统" || ch.BookTitle != "思考快与慢" {
		t.Fatalf("chapter meta not resolved: %+v", ch)
	}
	hits, err := d.SearchIndexCandidates([]string{"可得性启发"}, []string{"ebook_chapter"}, 10)
	if err != nil || len(hits) != 1 || hits[0].DocID != "eb1:ch1" {
		t.Fatalf("FTS5 ebook_chapter hit missing: %+v err=%v", hits, err)
	}
	// 另一版式只缓存了部分分片：较短文本不得覆盖更完整的版本
	_ = d.PutEbookChunk("eb1", "ch1", 0, "L2", chunkJSON(t, `<svg><text y="10">锚定效应</text></svg>`))
	ch2, _ := d.GetEbookChapterText("eb1", "ch1")
	if ch2.PlainText != ch.PlainText {
		t.Fatalf("shorter layout must not overwrite: %q", ch2.PlainText)
	}
	// 重复写入不产生重复 FTS 行
	_ = d.PutEbookChunk("eb1", "ch1", 1, "L1", chunkJSON(t, `<svg><text y="10">可得性启发影响风险判断</text></svg>`))
	var n int
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM search_index WHERE doc_type='ebook_chapter'`).Scan(&n)
	if n != 1 {
		t.Fatalf("expected exactly 1 FTS row for chapter, got %d", n)
	}

	// Backfill：模拟旧版 learn.db 只有 ebook_chunks 没有章节文本
	if _, err := d.sql.Exec(`INSERT INTO ebook_chunks(enid,chapter_id,idx,layout,data,created_at) VALUES('eb2','c9',0,'L1',?,1)`,
		chunkJSON(t, `<svg><text y="5">边际成本递减</text></svg>`)); err != nil {
		t.Fatal(err)
	}
	built, err := d.BackfillEbookChapterTexts(nil)
	if err != nil || built != 1 {
		t.Fatalf("backfill built=%d err=%v", built, err)
	}
	if again, _ := d.BackfillEbookChapterTexts(nil); again != 0 {
		t.Fatalf("backfill must be idempotent, built %d again", again)
	}
	if txt := d.ExtractCachedEbookChapterText("eb2", "c9"); txt != "边际成本递减" {
		t.Fatalf("ExtractCachedEbookChapterText should prefer chapter text, got %q", txt)
	}
	chapters, books := d.CountEbookChapterTexts()
	if chapters != 2 || books != 2 {
		t.Fatalf("count chapters=%d books=%d", chapters, books)
	}
}

func TestAIThreadsPersistAndSearch(t *testing.T) {
	d := openLearnTestDB(t)
	th, err := d.AppendAIThreadTurn("", "brain", "library", "怎样理解第一性原理？", "回到物理事实重新推导。", json.RawMessage(`[{"index":1}]`), []string{"p1"})
	if err != nil {
		t.Fatal(err)
	}
	if th.ID == "" || len(th.Messages) != 2 || th.Title == "" {
		t.Fatalf("unexpected thread: %+v", th)
	}
	th2, err := d.AppendAIThreadTurn(th.ID, "brain", "library", "举个例子", "马斯克造火箭。", nil, nil)
	if err != nil || len(th2.Messages) != 4 || th2.ID != th.ID || string(th2.Citations) != `[{"index":1}]` {
		t.Fatalf("append failed: %+v err=%v", th2, err)
	}
	list, _ := d.ListAIThreads("brain", "library", 10)
	if len(list) != 1 {
		t.Fatalf("list threads: %d", len(list))
	}
	hits, _ := d.SearchIndexCandidates([]string{"马斯克造火箭"}, []string{"ai_thread"}, 5)
	if len(hits) != 1 || hits[0].DocID != th.ID {
		t.Fatalf("ai_thread not searchable: %+v", hits)
	}
	title := "第一性原理讨论"
	up, err := d.UpdateAIThread(th.ID, AIThreadPatch{Title: &title})
	if err != nil || up.Title != title || len(up.Messages) != 4 {
		t.Fatalf("update failed: %+v err=%v", up, err)
	}
	if err := d.DeleteAIThread(th.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteAIThread(th.ID); err != ErrNotFound {
		t.Fatalf("second delete should be ErrNotFound, got %v", err)
	}
	if hits, _ := d.SearchIndexCandidates([]string{"马斯克造火箭"}, []string{"ai_thread"}, 5); len(hits) != 0 {
		t.Fatalf("deleted thread still indexed: %+v", hits)
	}
}

func TestStudyTopicsAndMentalModels(t *testing.T) {
	d := openLearnTestDB(t)
	tp, err := d.CreateStudyTopic("定价策略", "如何定价")
	if err != nil {
		t.Fatal(err)
	}
	s1, err := d.AddStudyTopicSource(StudyTopicSource{TopicID: tp.ID, SourceKind: "lesson", LessonKind: "course", LessonEnid: "l1", Title: "价格歧视"})
	if err != nil {
		t.Fatal(err)
	}
	dup, _ := d.AddStudyTopicSource(StudyTopicSource{TopicID: tp.ID, SourceKind: "lesson", LessonKind: "course", LessonEnid: "l1", Title: "价格歧视"})
	if dup.ID != s1.ID {
		t.Fatal("duplicate source should be deduped")
	}
	if _, err := d.AddStudyTopicSource(StudyTopicSource{TopicID: tp.ID, SourceKind: "bogus", Title: "x"}); err == nil {
		t.Fatal("invalid sourceKind should fail")
	}
	got, _ := d.GetStudyTopic(tp.ID)
	if got.SourceCount != 1 {
		t.Fatalf("sourceCount=%d", got.SourceCount)
	}
	if _, err := d.AppendAIThreadTurn("", "topic", tp.ID, "q", "a", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteStudyTopic(tp.ID); err != nil {
		t.Fatal(err)
	}
	if ths, _ := d.ListAIThreads("topic", tp.ID, 10); len(ths) != 0 {
		t.Fatal("topic threads should be removed with topic")
	}

	m, err := d.CreateMentalModel(MentalModel{Name: "机会成本", Category: "经济学", Summary: "放弃的最高价值选项"})
	if err != nil {
		t.Fatal(err)
	}
	merged, err := d.CreateMentalModel(MentalModel{Name: "机会成本", Boundaries: "资源稀缺时成立", MyCases: "换工作"})
	if err != nil || merged.ID != m.ID || merged.Boundaries != "资源稀缺时成立" || merged.Summary != "放弃的最高价值选项" {
		t.Fatalf("same-name model should merge: %+v err=%v", merged, err)
	}
	list, _ := d.ListMentalModels("稀缺", "")
	if len(list) != 1 {
		t.Fatalf("search by boundaries failed: %d", len(list))
	}
	if cats := d.ListMentalModelCategories(); len(cats) != 1 || cats[0] != "经济学" {
		t.Fatalf("categories: %v", cats)
	}
	_ = d.IncrementMentalModelUse([]string{m.ID, m.ID})
	m2, _ := d.GetMentalModel(m.ID)
	if m2.UseCount != 2 {
		t.Fatalf("use_count=%d", m2.UseCount)
	}
	if hits, _ := d.SearchIndexCandidates([]string{"机会成本"}, []string{"mental_model"}, 5); len(hits) != 1 {
		t.Fatalf("mental model not indexed: %+v", hits)
	}
	if err := d.DeleteMentalModel(m.ID); err != nil {
		t.Fatal(err)
	}
	if hits, _ := d.SearchIndexCandidates([]string{"机会成本"}, []string{"mental_model"}, 5); len(hits) != 0 {
		t.Fatal("deleted model still indexed")
	}
}

func TestEmbeddingsPendingAndRoundTrip(t *testing.T) {
	d := openLearnTestDB(t)
	_ = d.SaveLessonContent(ArticleRow{Kind: "course", Enid: "l1", ProductEnid: "p1", Title: "复利", PlainText: "复利是世界第八大奇迹"}, nil)
	_, _ = d.CreateMentalModel(MentalModel{Name: "飞轮效应", Summary: "正反馈循环"})
	pending, total, err := d.ListPendingEmbeddingSources("m1", 10)
	if err != nil || total != 2 || len(pending) != 2 {
		t.Fatalf("pending=%d total=%d err=%v", len(pending), total, err)
	}
	for _, p := range pending {
		if err := d.PutEmbedding(p, "m1", []float32{0.6, 0.8}); err != nil {
			t.Fatal(err)
		}
	}
	if again, _, _ := d.ListPendingEmbeddingSources("m1", 10); len(again) != 0 {
		t.Fatalf("all docs embedded, pending=%d", len(again))
	}
	if other, _, _ := d.ListPendingEmbeddingSources("m2", 10); len(other) != 2 {
		t.Fatal("different model should need re-embedding")
	}
	vecs, _ := d.LoadEmbeddings("m1")
	if len(vecs) != 2 || vecs[0].Vec[1] != float32(0.8) {
		t.Fatalf("round trip failed: %+v", vecs)
	}
	// 文本变化 → 重新进入待嵌入
	_ = d.SaveLessonContent(ArticleRow{Kind: "course", Enid: "l1", ProductEnid: "p1", Title: "复利", PlainText: "复利需要耐心"}, nil)
	if again, _, _ := d.ListPendingEmbeddingSources("m1", 10); len(again) != 1 || again[0].DocKey != "article:course:l1" {
		t.Fatalf("changed text should be pending: %+v", again)
	}
}

func TestSearchIncludesEbookChaptersThreadsAndModels(t *testing.T) {
	d := openLearnTestDB(t)
	_ = d.UpsertProduct(Product{Enid: "eb-s1", Category: "ebook", Kind: "ebook", Title: "原则", Author: "瑞·达利欧"})
	_ = d.PutEntityCache("ebook_info", "eb-s1", `{"title":"原则","chapters":[{"chapterId":"ch-alpha","title":"极度透明","index":0}]}`, 0)
	if err := d.PutEbookChunk("eb-s1", "ch-alpha", 0, "L1", chunkJSON(t, `<svg><text y="10">极度透明与可信度加权决策机制</text></svg>`)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AppendAIThreadTurn("", "brain", "library", "可信度加权如何落地？", "建立可信度加权评分矩阵。", nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateMentalModel(MentalModel{Name: "可信度加权", Category: "决策", Summary: "按过往记录给不同观点加权"}); err != nil {
		t.Fatal(err)
	}
	res, err := d.Search("可信度加权")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.EbookChapters) != 1 || res.EbookChapters[0].Enid != "eb-s1" || res.EbookChapters[0].ChapterID != "ch-alpha" {
		t.Fatalf("expected ebook chapter hit, got %+v", res.EbookChapters)
	}
	if len(res.AiThreads) != 1 || res.AiThreads[0].Kind != "brain" {
		t.Fatalf("expected ai thread hit, got %+v", res.AiThreads)
	}
	if len(res.MentalModels) != 1 || res.MentalModels[0].Name != "可信度加权" {
		t.Fatalf("expected mental model hit, got %+v", res.MentalModels)
	}
}

func TestCatalogShrinkAndProgress(t *testing.T) {
	d := openLearnTestDB(t)
	if err := d.UpsertCourseProduct(Product{Enid: "p", Kind: "course", Progress: 100}); err != nil {
		t.Fatal(err)
	}
	rows := []ArticleRow{{Enid: "a", IsRead: true}, {Enid: "b"}, {Enid: "c"}}
	for _, n := range []int{1, 3, 2, 3} {
		if err := d.SyncCourseArticles("p", rows[:n]); err != nil {
			t.Fatal(err)
		}
		p, err := d.GetProduct("p")
		if err != nil || p.Progress != 100/n {
			t.Fatalf("progress %d, n=%d, err=%v", p.Progress, n, err)
		}
		list, err := d.ListProductArticles("p")
		if err != nil || len(list) != n {
			t.Fatalf("list len=%d,err=%v", len(list), err)
		}
		if n == 2 {
			if _, err := d.GetArticle("course", "c"); err != nil {
				t.Fatal("lost archived lesson")
			}
			if _, next := d.Neighbors("course", "b"); next != "" {
				t.Fatal("archived lesson in navigation")
			}
		}
	}
}

func TestScopeBeforeSearchLimit(t *testing.T) {
	d := openLearnTestDB(t)
	for _, id := range []string{"outside", "inside"} {
		if err := indexDoc(d.sql, "article", id, id, "机会成本", "机会成本"); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{"成本", "机会成本"} {
		hits, err := d.SearchIndexCandidates([]string{q}, []string{"article"}, 1, "inside")
		if err != nil || len(hits) != 1 || hits[0].ProductEnid != "inside" {
			t.Fatalf("hits=%v err=%v", hits, err)
		}
	}
}

func TestEbookDetailV2LookupAndNotesV2AccountScope(t *testing.T) {
	d := openLearnTestDB(t)
	_ = d.UpsertProduct(Product{Enid: "eb_v2", Category: "ebook", Kind: "ebook", Title: "原则", Author: "达利欧"})
	_ = d.PutEntityCache("ebook_detail_v2", "u_a:eb_v2", `{"title":"原则","chapters":[{"chapterId":"ch_v2","title":"V2 章节标题","index":0}]}`, 1)
	if err := d.PutEbookChunk("eb_v2", "ch_v2", 0, "L1", chunkJSON(t, `<svg><text y="10">正文测试</text></svg>`)); err != nil {
		t.Fatal(err)
	}
	ch, err := d.GetEbookChapterText("eb_v2", "ch_v2")
	if err != nil {
		t.Fatal(err)
	}
	if ch.ChapterTitle != "V2 章节标题" {
		t.Fatalf("lookupEbookChapterTitle should hit ebook_detail_v2, got %q", ch.ChapterTitle)
	}

	// 验证 ebook_notes_v2 账号隔离（含下划线 UID 不误匹配 LIKE 通配符）且旧 ebook_notes 不泄漏
	_ = d.PutEntityCache("ebook_notes_v2", "u_a:eb_v2", `[{"text":"A 的书摘","note":"A 批注","chapterTitle":"第一章","createTime":1}]`, 1)
	_ = d.PutEntityCache("ebook_notes_v2", "uXa:eb_v2", `[{"text":"uXa 的书摘","note":"不得被 u_a 匹配","chapterTitle":"第二章","createTime":2}]`, 1)
	_ = d.PutEntityCache("ebook_notes", "eb_v2", `[{"text":"旧命名空间书摘","note":"不得泄漏","chapterTitle":"旧章","createTime":3}]`, 1)

	if anon, err := d.ListCachedEbookNotes("", 50); err != nil || len(anon) != 0 {
		t.Fatalf("empty uid must return no notes, got %+v err=%v", anon, err)
	}
	notesA, err := d.ListCachedEbookNotes("u_a", 50)
	if err != nil || len(notesA) != 1 || notesA[0].Enid != "eb_v2" || notesA[0].BookTitle != "原则" || notesA[0].Text != "A 的书摘" {
		t.Fatalf("unexpected u_a notes: %+v err=%v", notesA, err)
	}
	if notesB, err := d.ListCachedEbookNotes("u_b", 50); err != nil || len(notesB) != 0 {
		t.Fatalf("u_b must see 0 notes, got %+v err=%v", notesB, err)
	}
}

func TestCourseProgressHeartbeatAndSerializedSyncPreserveRemote(t *testing.T) {
	d := openLearnTestDB(t)
	// 场景 1：云端 80% 进度课程在本地仅加载 1 讲，听课进度心跳（read=nil）不能把 80% 清零
	if err := d.SyncAccountProducts("u1", "bauhinia", []Product{{
		Enid:         "crs_cloud80",
		Category:     "bauhinia",
		Kind:         "course",
		Title:        "云端已学80%的课",
		TotalCount:   10,
		PublishCount: 10,
		Progress:     80,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveLessonContent(ArticleRow{Kind: "course", Enid: "crs_cloud80_l1", ProductEnid: "crs_cloud80", Title: "第1讲"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveLessonProgress("course", "crs_cloud80_l1", 120.0, 600, nil); err != nil {
		t.Fatal(err)
	}
	if p, err := d.GetProduct("crs_cloud80"); err != nil || p.Progress != 80 {
		t.Fatalf("heartbeat read=nil must preserve 80%% progress, got %d err=%v", p.Progress, err)
	}

	// 场景 2：手机端学到 80% 的连载课新增 1 讲（10 -> 11），桌面本地 is_read=0，同步后保留 80% 不归零
	if err := d.SyncAccountProducts("u1", "bauhinia", []Product{{
		Enid:         "crs_serial80",
		Category:     "bauhinia",
		Kind:         "course",
		Title:        "手机端80%连载课",
		TotalCount:   20,
		PublishCount: 10,
		Progress:     80,
	}}); err != nil {
		t.Fatal(err)
	}
	rows := make([]ArticleRow, 10)
	for i := range rows {
		rows[i] = ArticleRow{Kind: "course", Enid: fmt.Sprintf("crs_serial80_l%d", i+1), ProductEnid: "crs_serial80", OrderNum: i + 1, Title: fmt.Sprintf("第%d讲", i+1)}
	}
	if err := d.SyncCourseArticles("crs_serial80", rows); err != nil {
		t.Fatal(err)
	}
	if err := d.SetCourseJSON("crs_serial80", `{"intro":"cached"}`); err != nil {
		t.Fatal(err)
	}
	if err := d.SyncAccountProducts("u1", "bauhinia", []Product{{
		Enid:         "crs_serial80",
		Category:     "bauhinia",
		Kind:         "course",
		Title:        "手机端80%连载课",
		TotalCount:   20,
		PublishCount: 11,
		Progress:     80,
	}}); err != nil {
		t.Fatal(err)
	}
	if p, err := d.GetProduct("crs_serial80"); err != nil || p.Progress != 80 {
		t.Fatalf("serialized sync with remote 80%% must preserve 80%%, got %d err=%v", p.Progress, err)
	}
}

func TestMergeCourseArticlesPreservesExistingSeqOrder(t *testing.T) {
	d := openLearnTestDB(t)
	_ = d.UpsertCourseProduct(Product{Enid: "crs10", Kind: "course", PublishCount: 10})
	full := make([]ArticleRow, 10)
	for i := 0; i < 10; i++ {
		full[i] = ArticleRow{
			Kind:        "course",
			Enid:        fmt.Sprintf("l%d", i+1),
			ProductEnid: "crs10",
			OrderNum:    i + 1,
			Title:       fmt.Sprintf("第 %d 讲", i+1),
		}
	}
	if err := d.SyncCourseArticles("crs10", full); err != nil {
		t.Fatal(err)
	}

	// 合并部分试读讲（l5, l8）及一讲新增（l11）：不得打乱原有 10 讲的 seq 顺序与上下讲导航
	partial := []ArticleRow{
		{Kind: "course", Enid: "l5", ProductEnid: "crs10", OrderNum: 5, Title: "第 5 讲（试读）", IsFreeTry: true},
		{Kind: "course", Enid: "l8", ProductEnid: "crs10", OrderNum: 8, Title: "第 8 讲（试读）", IsFreeTry: true},
		{Kind: "course", Enid: "l11", ProductEnid: "crs10", OrderNum: 11, Title: "第 11 讲（新试读）", IsFreeTry: true},
	}
	if err := d.MergeCourseArticles("crs10", partial); err != nil {
		t.Fatal(err)
	}

	got, err := d.ListProductArticles("crs10")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 11 {
		t.Fatalf("expected 11 articles, got %d", len(got))
	}
	for i := 0; i < 10; i++ {
		wantID := fmt.Sprintf("l%d", i+1)
		if got[i].Enid != wantID || got[i].Seq != i {
			t.Fatalf("pos %d: got enid=%s seq=%d, want enid=%s seq=%d", i, got[i].Enid, got[i].Seq, wantID, i)
		}
	}
	if got[10].Enid != "l11" || got[10].Seq < 10 {
		t.Fatalf("new article l11 should append after existing max seq, got %+v", got[10])
	}
	if prev, next := d.Neighbors("course", "l5"); prev != "l4" || next != "l6" {
		t.Fatalf("l5 neighbors broken: prev=%q next=%q", prev, next)
	}
	if prev, next := d.Neighbors("course", "l1"); prev != "" || next != "l2" {
		t.Fatalf("l1 neighbors broken: prev=%q next=%q", prev, next)
	}
}

package brain

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"dedao-learn/internal/db"
)

func TestTwoStageRetrievalBeyondLegacyCap(t *testing.T) {
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	clock := time.Unix(1_700_000_000, 0)
	d.SetClock(func() time.Time { return clock })
	_ = d.UpsertProduct(db.Product{Enid: "old", Category: "bauhinia", Kind: "course", Title: "冷门旧课", Author: "甲"})
	_ = d.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: "needle", ProductEnid: "old", Title: "量子纠缠的直观理解",
		PlainText: "量子纠缠是两个粒子共享同一量子态的现象。"}, nil)
	// 之后写入 700 篇更新的无关文稿，旧版「最近 500 篇」截断会让 needle 消失
	for i := 0; i < 700; i++ {
		clock = clock.Add(time.Second)
		_ = d.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: fmt.Sprintf("n%d", i), ProductEnid: "noise", Title: fmt.Sprintf("杂讲%d", i),
			PlainText: fmt.Sprintf("今天聊聊市场营销第%d条经验与品牌定位。", i)}, nil)
	}
	hits, err := SearchLibrary(d, "量子纠缠", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 || hits[0].LessonEnid != "needle" {
		t.Fatalf("FTS5 recall must find old lesson beyond 600 cap, got %+v", hits)
	}
	cits, _ := RetrieveForAsk(d, "量子纠缠是什么", nil, 5)
	if len(cits) == 0 || cits[0].LessonEnid != "needle" {
		t.Fatalf("RetrieveForAsk must find old lesson, got %+v", cits)
	}
}

func TestEbookChaptersAreFirstClass(t *testing.T) {
	d := seedBrainTestDB(t)
	RegisterActiveUIDProvider(d, func() string { return "u1" })
	defer RegisterActiveUIDProvider(d, nil)
	_ = d.UpsertProduct(db.Product{Enid: "eb1", Category: "ebook", Kind: "ebook", Title: "复利的秘密", Author: "作者丙"})
	chunk, _ := json.Marshal(map[string]any{"pages": []map[string]any{{"svg": `<svg><text y="10">长期主义与复利效应：每天进步一点点，正反馈循环终将带来指数级回报。</text></svg>`}}})
	if err := d.PutEbookChunk("eb1", "c1", 0, "L", string(chunk)); err != nil {
		t.Fatal(err)
	}
	_ = d.PutEntityCache("ebook_notes_v2", "u1:eb1", `[{"text":"复利需要时间的朋友","note":"想到定投","chapterTitle":"第一章","createTime":1}]`, 1)

	hits, _ := SearchLibrary(d, "复利效应 指数级回报 时间的朋友", 20)
	var sawChapter, sawNote bool
	for _, h := range hits {
		if h.Kind == "ebook" && h.LessonKind == "ebook" && h.LessonEnid == "c1" && h.ProductEnid == "eb1" {
			sawChapter = true
		}
		if h.Kind == "ebook_note" {
			sawNote = true
		}
	}
	if !sawChapter || !sawNote {
		t.Fatalf("ebook chapter/note missing from SearchLibrary: chapter=%v note=%v hits=%+v", sawChapter, sawNote, hits)
	}
	cits, _ := RetrieveForAsk(d, "复利效应如何带来指数级回报", []string{"eb1"}, 5)
	if len(cits) == 0 {
		t.Fatal("RetrieveForAsk with ebook product filter returned nothing")
	}
	for _, c := range cits {
		if c.ProductEnid != "eb1" {
			t.Fatalf("product filter violated: %+v", c)
		}
	}
	// 阅读电子书章节时的关联旧知：排除本章，召回课程
	conns, _ := FindConnections(d, "ebook", "eb1:c1", "", 8)
	if len(conns) == 0 {
		t.Fatal("expected connections from courses for ebook chapter")
	}
	for _, c := range conns {
		if c.LessonKind == "ebook" && c.LessonEnid == "c1" {
			t.Fatalf("current chapter must be excluded: %+v", c)
		}
	}
}

type fakeEmbedder struct {
	vec   []float32
	model string
	err   error
	calls int
}

func (f *fakeEmbedder) EmbedQuery(_ context.Context, _ string) ([]float32, string, error) {
	f.calls++
	return f.vec, f.model, f.err
}

func TestHybridEmbeddingRRFFusionAndFallback(t *testing.T) {
	d := seedBrainTestDB(t)
	// 语义近邻：与查询零词面重合（仅 Embedding 能召回）
	_ = d.SaveLessonContent(db.ArticleRow{Kind: "course", Enid: "sem", ProductEnid: "p2", Title: "滚雪球",
		PlainText: "巴菲特说人生就像滚雪球，重要的是找到很湿的雪和很长的坡。"}, nil)
	pending, _, _ := d.ListPendingEmbeddingSources("fake-emb", 100)
	for _, p := range pending {
		vec := []float32{0, 1, 0}
		if p.DocKey == "article:course:sem" {
			vec = []float32{1, 0, 0}
		}
		if err := d.PutEmbedding(p, "fake-emb", vec); err != nil {
			t.Fatal(err)
		}
	}
	query := "时间复利效应"
	// 未注册 Embedder：纯词法，滚雪球不应出现
	base, _ := SearchLibrary(d, query, 20)
	for _, h := range base {
		if h.LessonEnid == "sem" {
			t.Fatalf("lexical-only search should not find semantic doc")
		}
	}
	fe := &fakeEmbedder{vec: []float32{1, 0, 0}, model: "fake-emb"}
	RegisterEmbedder(d, fe)
	defer RegisterEmbedder(d, nil)
	fused, _ := SearchLibrary(d, query, 20)
	found := false
	for _, h := range fused {
		if h.LessonEnid == "sem" {
			found = true
		}
	}
	if !found || fe.calls == 0 {
		t.Fatalf("RRF fusion should surface semantic neighbor, calls=%d hits=%+v", fe.calls, fused)
	}
	if len(fused) == 0 || fused[0].LessonEnid == "" && fused[0].Kind == "" {
		t.Fatal("fused results malformed")
	}
	cits, _ := RetrieveForAsk(d, query, nil, 10)
	found = false
	for _, c := range cits {
		if c.LessonEnid == "sem" {
			found = true
		}
	}
	if !found {
		t.Fatalf("RetrieveForAsk should include semantic neighbor: %+v", cits)
	}
	// Embedder 失败：0 报错平滑回退
	fe.err = fmt.Errorf("boom")
	fb, err := SearchLibrary(d, query, 20)
	if err != nil || len(fb) == 0 {
		t.Fatalf("embedder failure must fall back silently: err=%v len=%d", err, len(fb))
	}
}

func TestEbookNotesAccountIsolationInBrain(t *testing.T) {
	d := seedBrainTestDB(t)
	activeUID := "uid_a"
	RegisterActiveUIDProvider(d, func() string { return activeUID })
	defer RegisterActiveUIDProvider(d, nil)

	_ = d.UpsertProduct(db.Product{Enid: "eb_a", Category: "ebook", Kind: "ebook", Title: "账号A的书", Author: "作者A"})
	_ = d.PutEntityCache("ebook_notes_v2", "uid_a:eb_a", `[{"text":"火星殖民与星际迁徙计划","note":"账号A私密书摘","chapterTitle":"第三章","createTime":10}]`, 1)
	_ = d.PutEntityCache("ebook_notes", "eb_legacy", `[{"text":"火星殖民遗留旧缓存","note":"旧命名空间不得泄漏","chapterTitle":"旧章","createTime":10}]`, 1)

	hitsA, err := SearchLibrary(d, "火星殖民 星际迁徙", 20)
	if err != nil {
		t.Fatal(err)
	}
	sawA, sawLegacy := false, false
	for _, h := range hitsA {
		if h.Kind == "ebook_note" && h.ProductEnid == "eb_a" {
			sawA = true
		}
		if h.Kind == "ebook_note" && h.ProductEnid == "eb_legacy" {
			sawLegacy = true
		}
	}
	if !sawA || sawLegacy {
		t.Fatalf("expected only uid_a note, sawA=%v sawLegacy=%v hits=%+v", sawA, sawLegacy, hitsA)
	}

	// 切换到账号 B：不可见账号 A 云笔记
	activeUID = "uid_b"
	hitsB, _ := SearchLibrary(d, "火星殖民 星际迁徙", 20)
	for _, h := range hitsB {
		if h.Kind == "ebook_note" {
			t.Fatalf("uid_b must not see uid_a ebook notes: %+v", h)
		}
	}

	// 退出登录（uid=""）：不可见任何账号云笔记
	activeUID = ""
	hitsAnon, _ := SearchLibrary(d, "火星殖民 星际迁徙", 20)
	for _, h := range hitsAnon {
		if h.Kind == "ebook_note" {
			t.Fatalf("logged-out state must not see any ebook notes: %+v", h)
		}
	}
}

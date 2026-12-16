package brain

import (
	"testing"

	"dedao-learn/internal/db"
)

func seedBrainTestDB(t *testing.T) *db.DB {
	t.Helper()
	d, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })

	_ = d.UpsertProduct(db.Product{Enid: "p1", Category: "bauhinia", Kind: "course", Title: "香帅北大金融学课", Author: "香帅", Intro: "复利与资产配置逻辑"})
	_ = d.UpsertProduct(db.Product{Enid: "p2", Category: "bauhinia", Kind: "course", Title: "宁向东的清华管理学课", Author: "宁向东", Intro: "组织激励与决策框架"})
	_ = d.UpsertProduct(db.Product{Enid: "p3", Category: "odob", Kind: "odob", Title: "原则", Author: "瑞·达利欧", Intro: "系统化决策与反馈飞轮"})

	_ = d.SaveLessonContent(db.ArticleRow{
		Kind: "course", Enid: "l1", ProductEnid: "p1", Title: "第1讲：时间复利与长期主义",
		Summary:   "复利效应需要跨周期耐心与系统反馈。",
		PlainText: "时间复利效应是长期投资与认知升级最底层的引擎。只要每天保持正反馈循环，跨过临界点后增长会呈现指数级放大。",
	}, []db.Block{{Type: "elite", Text: "时间复利效应是跨周期成长的底层引擎。"}})

	_ = d.SaveLessonContent(db.ArticleRow{
		Kind: "course", Enid: "l2", ProductEnid: "p2", Title: "第5讲：组织飞轮与正反馈激励",
		Summary:   "团队管理中如何搭建正反馈飞轮。",
		PlainText: "在组织管理中，长期主义同样依赖正反馈循环与激励对齐。好的制度设计能让团队形成自驱动的飞轮效应。",
	}, []db.Block{{Type: "elite", Text: "好的制度设计能让团队形成自驱动的飞轮效应。"}})

	_ = d.SaveLessonContent(db.ArticleRow{
		Kind: "odob", Enid: "l3", ProductEnid: "p3", Title: "原则：打造决策反馈机器",
		Summary:   "痛苦加反思等于进步。",
		PlainText: "瑞·达利欧在《原则》中提出，通过持续反思与正反馈循环，把经验沉淀为可复用的决策算法，从而获得认知复利。",
	}, nil)

	_, _ = d.CreateHighlight(db.Highlight{
		ProductEnid: "p2", ProductTitle: "宁向东的清华管理学课",
		LessonKind: "course", LessonEnid: "l2", LessonTitle: "第5讲：组织飞轮与正反馈激励", Author: "宁向东",
		Text: "组织里的正反馈循环比一次性重奖更能激发长期主义。",
		Note: "跟金融里的复利效应异曲同工",
	})
	_, _ = d.CreateHighlight(db.Highlight{
		ProductEnid: "p3", ProductTitle: "原则",
		LessonKind: "odob", LessonEnid: "l3", LessonTitle: "原则：打造决策反馈机器", Author: "瑞·达利欧",
		Text: "把每次失误转化为原则，就是打造个人的认知复利机器。",
		Note: "Reflection flywheel",
	})
	return d
}

func TestExtractTermsBilingual(t *testing.T) {
	terms := ExtractTerms("我们讨论复利效应与 Flywheel 系统设计 123")
	has := map[string]bool{}
	for _, tm := range terms {
		has[tm] = true
	}
	if !has["复利"] || !has["复利效"] || !has["flywheel"] {
		t.Fatalf("expected CJK bigram/trigram and English word, got %v", terms)
	}
	if has["我们"] || has["123"] {
		t.Fatalf("stopword or pure digit should be filtered: %v", terms)
	}
}

func TestFindConnectionsExcludesCurrentLesson(t *testing.T) {
	d := seedBrainTestDB(t)
	conns, err := FindConnections(d, "course", "l1", "", 8)
	if err != nil {
		t.Fatalf("FindConnections: %v", err)
	}
	if len(conns) == 0 {
		t.Fatalf("expected related connections from other courses")
	}
	for _, c := range conns {
		if c.LessonKind == "course" && c.LessonEnid == "l1" {
			t.Fatalf("current lesson l1 must be excluded: %+v", c)
		}
		if len(c.MatchedTerms) == 0 || c.Score <= 0 {
			t.Fatalf("expected matched terms and positive score: %+v", c)
		}
	}
}

func TestSearchLibraryAndRetrieveForAsk(t *testing.T) {
	d := seedBrainTestDB(t)
	hits, err := SearchLibrary(d, "复利 正反馈", 10)
	if err != nil {
		t.Fatalf("SearchLibrary: %v", err)
	}
	if len(hits) == 0 {
		t.Fatalf("expected SearchLibrary hits")
	}

	cites, err := RetrieveForAsk(d, "不同老师怎么看复利与正反馈循环？", nil, 10)
	if err != nil {
		t.Fatalf("RetrieveForAsk: %v", err)
	}
	if len(cites) < 2 {
		t.Fatalf("expected cross-course citations, got %d", len(cites))
	}
	prods := map[string]bool{}
	for i, c := range cites {
		if c.Index != i+1 {
			t.Fatalf("citation index mismatch: want %d got %d", i+1, c.Index)
		}
		prods[c.ProductEnid] = true
	}
	if len(prods) < 2 {
		t.Fatalf("expected multiple courses in cross-course citations, got %v", prods)
	}

	// Filtered ask
	filtered, err := RetrieveForAsk(d, "复利", []string{"p1"}, 10)
	if err != nil {
		t.Fatalf("RetrieveForAsk filtered: %v", err)
	}
	for _, c := range filtered {
		if c.ProductEnid != "p1" {
			t.Fatalf("expected only p1, got %s", c.ProductEnid)
		}
	}
}

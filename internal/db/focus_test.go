package db

import (
	"testing"
	"time"
)

func TestCountMentalModelsAndTopicsMissingTables(t *testing.T) {
	d := openTestDB(t)
	// 表可能尚未由 schema 创建：缺表时必须返回 0 而不是报错
	_, _ = d.sql.Exec(`DROP VIEW IF EXISTS current_mental_models`)
	_, _ = d.sql.Exec(`DROP VIEW IF EXISTS current_study_topics`)
	_, _ = d.sql.Exec(`DROP TABLE IF EXISTS mental_models`)
	_, _ = d.sql.Exec(`DROP TABLE IF EXISTS study_topics`)
	if n := d.CountMentalModels(); n != 0 {
		t.Fatalf("CountMentalModels without table = %d", n)
	}
	if n := d.CountStudyTopics(); n != 0 {
		t.Fatalf("CountStudyTopics without table = %d", n)
	}
	if _, err := d.sql.Exec(`CREATE TABLE mental_models(owner TEXT NOT NULL DEFAULT '', id TEXT NOT NULL, PRIMARY KEY(owner, id))`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.sql.Exec(`CREATE TABLE study_topics(owner TEXT NOT NULL DEFAULT '', id TEXT NOT NULL, PRIMARY KEY(owner, id))`); err != nil {
		t.Fatal(err)
	}
	_, _ = d.sql.Exec(`CREATE VIEW current_mental_models AS SELECT rowid AS local_row, * FROM mental_models WHERE owner=(SELECT scope FROM learning_account)`)
	_, _ = d.sql.Exec(`CREATE VIEW current_study_topics AS SELECT rowid AS local_row, * FROM study_topics WHERE owner=(SELECT scope FROM learning_account)`)
	_, _ = d.sql.Exec(`INSERT INTO mental_models(owner,id) VALUES('','m1'),('','m2')`)
	_, _ = d.sql.Exec(`INSERT INTO study_topics(owner,id) VALUES('','t1')`)
	if d.CountMentalModels() != 2 || d.CountStudyTopics() != 1 {
		t.Fatalf("unexpected counts: models=%d topics=%d", d.CountMentalModels(), d.CountStudyTopics())
	}
}

func TestFindResumeLesson(t *testing.T) {
	d := openTestDB(t)
	clock := time.Unix(1_800_000_000, 0)
	d.SetClock(func() time.Time { return clock })
	tick := func() { clock = clock.Add(10 * time.Second) }
	boolp := func(b bool) *bool { return &b }

	if r, err := d.FindResumeLesson(); err != nil || r != nil {
		t.Fatalf("empty db: r=%+v err=%v", r, err)
	}

	if err := d.UpsertProduct(Product{Enid: "p_course", Category: "bauhinia", Kind: "course", Title: "经济学讲义", Cover: "c.jpg"}); err != nil {
		t.Fatal(err)
	}
	if err := d.UpsertProduct(Product{Enid: "p_ebook", Category: "ebook", Kind: "ebook", Title: "电子书"}); err != nil {
		t.Fatal(err)
	}
	if err := d.SyncCourseArticles("p_course", []ArticleRow{
		{Kind: "course", Enid: "l1", Title: "01", OrderNum: 1, Seq: 0},
		{Kind: "course", Enid: "l2", Title: "02", OrderNum: 2, Seq: 1},
		{Kind: "course", Enid: "l3", Title: "03", OrderNum: 3, Seq: 2},
	}); err != nil {
		t.Fatal(err)
	}

	// 1. 未学习任何讲（课程 last_studied_at=0）→ nil
	if r, _ := d.FindResumeLesson(); r != nil {
		t.Fatalf("expected nil before any study, got %+v", r)
	}

	// 2. l1 听到一半 → continue l1
	tick()
	if err := d.SaveLessonProgress("course", "l1", 123.5, 0, nil); err != nil {
		t.Fatal(err)
	}
	r, err := d.FindResumeLesson()
	if err != nil || r == nil || r.Reason != "continue" || r.LessonEnid != "l1" || r.ListenPosition != 123.5 || r.ProductTitle != "经济学讲义" || r.Cover != "c.jpg" {
		t.Fatalf("expected continue l1, got %+v err=%v", r, err)
	}

	// 3. l1 读完 → next l2
	tick()
	if err := d.SaveLessonProgress("course", "l1", -1, 0, boolp(true)); err != nil {
		t.Fatal(err)
	}
	r, _ = d.FindResumeLesson()
	if r == nil || r.Reason != "next" || r.LessonEnid != "l2" || r.LessonKind != "course" {
		t.Fatalf("expected next l2, got %+v", r)
	}

	// 4. 最近学的是 l3（已读），之后无未读 → 回退到该课第一条未读 l2
	tick()
	if err := d.SaveLessonProgress("course", "l3", -1, 0, boolp(true)); err != nil {
		t.Fatal(err)
	}
	r, _ = d.FindResumeLesson()
	if r == nil || r.Reason != "next" || r.LessonEnid != "l2" {
		t.Fatalf("expected fallback first unread l2, got %+v", r)
	}

	// 5. 电子书即便更晚学习也不参与续学
	tick()
	if _, err := d.sql.Exec(`UPDATE products SET last_studied_at=? WHERE enid='p_ebook'`, clock.Unix()+100); err != nil {
		t.Fatal(err)
	}
	r, _ = d.FindResumeLesson()
	if r == nil || r.ProductEnid != "p_course" {
		t.Fatalf("ebook must be excluded, got %+v", r)
	}

	// 6. 全部读完 → nil
	tick()
	if err := d.SaveLessonProgress("course", "l2", -1, 0, boolp(true)); err != nil {
		t.Fatal(err)
	}
	if r, err := d.FindResumeLesson(); err != nil || r != nil {
		t.Fatalf("all read should yield nil, got %+v err=%v", r, err)
	}
}

func TestLearningProgressFollowsAccount(t *testing.T) {
	d := openTestDB(t)
	switchTo := func(uid string) {
		t.Helper()
		if err := d.ActivateLibrary(uid); err != nil {
			t.Fatal(err)
		}
	}
	switchTo("A")
	if err := d.UpsertProduct(Product{Enid: "p", Category: "bauhinia", Kind: "course", Title: "课"}); err != nil {
		t.Fatal(err)
	}
	if err := d.SyncCourseArticles("p", []ArticleRow{{Kind: "course", Enid: "l", Title: "第一讲"}}); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveLessonProgress("course", "l", 111, 200, nil); err != nil {
		t.Fatal(err)
	}
	if err := d.RecordPulse("p", "l", "listen", 15); err != nil {
		t.Fatal(err)
	}
	card := ReviewCard{SourceID: "same", Front: "question", Back: "A"}
	if _, err := d.CreateReviewCard(card); err != nil {
		t.Fatal(err)
	}
	switchTo("B")
	if r, err := d.FindResumeLesson(); err != nil || r != nil {
		t.Fatal(r, err)
	}
	if stats, err := d.Stats(); err != nil || stats.TotalSeconds != 0 {
		t.Fatal(stats.TotalSeconds, err)
	}
	card.Back = "B"
	if _, err := d.CreateReviewCard(card); err != nil {
		t.Fatal(err)
	}
	if err := d.SaveLessonProgress("course", "l", 22, 200, nil); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		uid      string
		position float64
	}{{"A", 111}, {"B", 22}, {"A", 111}} {
		switchTo(c.uid)
		r, err := d.FindResumeLesson()
		if err != nil || r == nil || r.ListenPosition != c.position {
			t.Fatal(c.uid, r, err)
		}
		due, err := d.ListDueReviewCards(3)
		if err != nil || len(due.Cards) != 1 || due.Cards[0].Back != c.uid {
			t.Fatal(c.uid, due, err)
		}
	}
}

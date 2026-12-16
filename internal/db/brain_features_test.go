package db

import (
	"testing"
	"time"
)

func TestFSRSAndHighlightBackfill(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	baseNow := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	d.SetClock(func() time.Time { return baseNow })

	// 模拟历史划线（直接插表跳过 CreateHighlight 自动入队，验证 SyncHighlightReviewCards 补录）
	_, err = d.sql.Exec(`INSERT INTO highlights(id,product_enid,product_title,lesson_kind,lesson_enid,lesson_title,author,text,note,audio_time,color,is_quote,created_at,updated_at)
VALUES('hl_legacy_1','p1','得到好课','course','l1','第1讲','作者A','第一性原理','拆解到基本事实',-1,'amber',0,?,?)`, baseNow.Unix()-3600, baseNow.Unix()-3600)
	if err != nil {
		t.Fatal(err)
	}

	// 新建划线应自动入队 review_cards
	h2, err := d.CreateHighlight(Highlight{
		ProductEnid: "p1", ProductTitle: "得到好课",
		LessonKind: "course", LessonEnid: "l2", LessonTitle: "第2讲",
		Text: "反脆弱系统从波动中获益", Note: "塔勒布核心概念",
	})
	if err != nil {
		t.Fatal(err)
	}

	due, err := d.ListDueReviewCards(20)
	if err != nil {
		t.Fatal(err)
	}
	if due.TotalCards != 2 || due.DueCount != 2 || len(due.Cards) != 2 {
		t.Fatalf("expected 2 due cards (1 backfilled + 1 auto-enqueued), got %+v", due)
	}
	for _, c := range due.Cards {
		if len(c.IntervalPreviews) != 4 {
			t.Fatalf("expected 4 interval previews, got %+v", c.IntervalPreviews)
		}
	}

	// 对第一张卡评分 3（记住）→ 进入 Review，间隔 >= 1 天
	rated, err := d.RateReviewCard(due.Cards[0].ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if rated.Reps != 1 || rated.State != CardStateReview || rated.DueAt <= baseNow.Unix() {
		t.Fatalf("unexpected rated card: %+v", rated)
	}

	// 2 天后再次复习并评 1（忘了）→ 进入 Relearning，lapses + 1
	d.SetClock(func() time.Time { return baseNow.Add(48 * time.Hour) })
	lapsed, err := d.RateReviewCard(rated.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if lapsed.Lapses != 1 || lapsed.State != CardStateRelearning {
		t.Fatalf("expected lapse and relearning state, got %+v", lapsed)
	}

	// 手动创建费曼卡
	fc, err := d.CreateReviewCard(ReviewCard{
		SourceType: "feynman",
		Front:      "什么是反脆弱？",
		Back:       "在不确定性和冲击中变得更强的属性。",
	})
	if err != nil || fc.ID == "" {
		t.Fatalf("CreateReviewCard failed: %v", err)
	}

	// 删除划线应清理对应 review_card
	if err := d.DeleteHighlight(h2.ID); err != nil {
		t.Fatal(err)
	}
	dueAfter, err := d.ListDueReviewCards(20)
	if err != nil {
		t.Fatal(err)
	}
	if dueAfter.TotalCards != 2 { // legacy + feynman
		t.Fatalf("expected 2 total cards after deleting h2, got %d", dueAfter.TotalCards)
	}
}

func TestActionItemsCRUDAndWeeklyMetrics(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	a1, err := d.CreateActionItem(ActionItem{
		ProductEnid:  "p1",
		ProductTitle: "高效沟通课",
		LessonEnid:   "l1",
		Text:         "本周团队周会用金字塔原理先说结论",
		DueDate:      "2026-12-20",
	})
	if err != nil || a1.Status != "open" {
		t.Fatalf("CreateActionItem: %+v err=%v", a1, err)
	}

	doneStatus := "done"
	updatedText := "本周周会已实践先说结论"
	a1Done, err := d.UpdateActionItem(a1.ID, ActionItemPatch{Status: &doneStatus, Text: &updatedText})
	if err != nil || a1Done.Status != "done" || a1Done.CompletedAt == 0 {
		t.Fatalf("UpdateActionItem: %+v err=%v", a1Done, err)
	}

	openList, err := d.ListActionItems("open", "")
	if err != nil || len(openList) != 0 {
		t.Fatalf("expected 0 open actions, got %d err=%v", len(openList), err)
	}
	doneList, err := d.ListActionItems("done", "p1")
	if err != nil || len(doneList) != 1 {
		t.Fatalf("expected 1 done action for p1, got %d err=%v", len(doneList), err)
	}

	_ = d.RecordPulse("p1", "l1", "read", 180)
	metrics, err := d.CollectWeeklyMetrics()
	if err != nil {
		t.Fatal(err)
	}
	if metrics.TotalSeconds != 180 || metrics.ActionsCompleted != 1 || metrics.WeekKey == "" {
		t.Fatalf("unexpected weekly metrics: %+v", metrics)
	}

	if err := d.DeleteActionItem(a1.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteActionItem(a1.ID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound on second delete, got %v", err)
	}
}

package server

import (
	"dedao-learn/internal/db"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDailyBriefingFallback(t *testing.T) {
	s := newBrainTestServer(t)
	if _, err := s.db.CreateHighlight(db.Highlight{Text: "温习过去", LessonTitle: "旧课", LessonEnid: "l"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		rec, out := doBrainJSON(t, s, "GET", "/api/today/briefings", nil)
		if rec.Code != 200 {
			t.Fatalf("%d %v", rec.Code, out)
		}
		list := out["data"].(map[string]any)["list"].([]any)
		if len(list) != 1 || !strings.Contains(list[0].(map[string]any)["text"].(string), "温习过去") {
			t.Fatal(list)
		}
	}
}
func TestValidateDiscussion(t *testing.T) {
	points := discussionPoints(`[{"category":"作者解答","sources":[1],"text":"错"},{"category":"主要分歧","sources":[0],"text":"错"},{"category":"学员观点","sources":[7],"text":"错"},{"category":"作者解答","sources":[2],"text":"对"}]`, []discussionInput{{Content: "1"}, {Content: "2", Reply: "回复"}})
	if len(points) != 1 || points[0].Text != "对" {
		t.Fatal(points)
	}
}

func TestStudySummariesWithConfiguredGuide(t *testing.T) {
	mock, _ := newLearnMockLLM(t)
	_, ts := newLearnServer(t, mock)
	configureMockDeepseek(t, ts.URL, mock)
	code, _, body := learnCall(t, ts.URL, "POST", "/api/today/briefings", map[string]bool{"narrate": true})
	if code != 200 || !strings.Contains(body, "今天先复习经济学") {
		t.Fatal("daily script", code, body)
	}
	code, _, body = learnCall(t, ts.URL, "GET", "/api/today/briefings", nil)
	if code != 200 || !strings.Contains(body, "今天先复习经济学") {
		t.Fatal("cached daily script", code, body)
	}
	code, _, body = learnCall(t, ts.URL, "POST", "/api/ai/discussion", map[string]any{"title": "测试", "comments": []discussionInput{{Content: "问题", Reply: "老师回答"}}})
	if code != 200 || !strings.Contains(body, "作者补充") {
		t.Fatal("discussion", code, body)
	}
}

func TestBriefingRefreshDropsScriptForOldReleases(t *testing.T) {
	s := newBrainTestServer(t)
	date := time.Now().Format("2006-01-02")
	cached, err := json.Marshal(dailyBriefing{
		Date: date, Text: composeBriefing(s.todayFocus()), Script: "旧稿",
		Updates: []db.ResumeLesson{{LessonTitle: "已经读过的更新"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.db.PutEntityCache("daily_briefing_v2:"+s.activeUID(), date, string(cached), 0); err != nil {
		t.Fatal(err)
	}
	rec, out := doBrainJSON(t, s, "POST", "/api/today/briefings", map[string]bool{"narrate": false})
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "旧稿") {
		t.Fatalf("refresh: %d %v", rec.Code, out)
	}
}

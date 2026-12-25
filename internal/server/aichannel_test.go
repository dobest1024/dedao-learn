package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"dedao-learn/internal/config"
	"dedao-learn/internal/db"
	"dedao-learn/internal/dedao"
)

func setupAIChannelTestServer(t *testing.T, vipErrCode int, failUpstream *bool) (*Server, *httptest.Server, *int, *int) {
	t.Helper()
	var mu sync.Mutex
	overviewHits := 0
	topicHits := 0

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		writeEnv := func(c any) {
			_ = json.NewEncoder(w).Encode(map[string]any{"h": map[string]any{"c": 0, "e": ""}, "c": c})
		}

		mu.Lock()
		shouldFail := failUpstream != nil && *failUpstream
		mu.Unlock()
		if shouldFail {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"h":{"c":502,"e":"upstream offline"}}`))
			return
		}

		switch r.URL.Path {
		case "/sphere/v1/app/channel/info":
			mu.Lock()
			overviewHits++
			hit := overviewHits
			mu.Unlock()
			writeEnv(map[string]any{
				"channel_id":  dedao.DefaultAIChannelID,
				"title":       fmt.Sprintf("AI 学习圈 v%d", hit),
				"description": "系统学习 AI",
				"logo":        "`https://piccdn.umiwi.com/ai-logo.png`",
				"is_vip":      true,
				"statistics": map[string]any{
					"total_subscribers": 10000 + hit,
					"selling_points":    []map[string]any{{"count_desc": "120+", "name": "实战课"}},
					"tips":              []string{"会员有效期至 2027-01-09"},
				},
			})
		case "/pc/sphere/v1/app/topic/homepage/v2":
			writeEnv([]map[string]any{
				{
					"category_id":   1,
					"category_name": "主题找课",
					"list": []map[string]any{
						{
							"id":           401,
							"title":        "大模型入门",
							"intro":        "零基础上手",
							"description":  "从提示词到工作流",
							"length":       1,
							"content_type": "lesson",
							"items": []map[string]any{
								{
									"product_type":     65,
									"product_id":       10,
									"en_id":            "lesson_en_10",
									"class_id":         20,
									"class_en_id":      "class_en_20",
									"title":            "第 1 讲 什么是大模型",
									"cover":            " `https://piccdn.umiwi.com/cover10.png` ",
									"summary":          "建立直觉",
									"difficulty_level": 1,
									"has_video":        true,
									"has_live":         false,
									"duration":         540,
									"progress":         50,
									"publish_time":     1730000000,
									"learn_count":      999,
									"is_read":          false,
									"source":           map[string]any{"source_name": "AI 通识课"},
								},
							},
						},
					},
				},
			})
		case "/sphere/v1/app/vip/info":
			if vipErrCode != 0 {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"h": map[string]any{"c": vipErrCode, "e": "接口暂不可用"},
					"c": nil,
				})
				return
			}
			writeEnv(map[string]any{
				"is_vip":             true,
				"surplus_days":       180,
				"is_ever_subscribed": true,
				"expire_time":        1799452800,
			})
		case "/pc/sphere/v1/app/topic/detail":
			mu.Lock()
			topicHits++
			hit := topicHits
			mu.Unlock()
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			tid := 401
			if v, ok := body["product_id"].(float64); ok && v > 0 {
				tid = int(v)
			}
			writeEnv(map[string]any{
				"topic": map[string]any{
					"id":           tid,
					"title":        fmt.Sprintf("大模型入门 v%d", hit),
					"intro":        "详情",
					"description":  "详情说明",
					"length":       1,
					"content_type": "lesson",
					"items": []map[string]any{
						{
							"product_type":     65,
							"product_id":       11,
							"en_id":            "lesson_en_11",
							"class_id":         21,
							"class_en_id":      "class_en_21",
							"title":            "第 2 讲 提示词工程",
							"cover":            "`https://piccdn.umiwi.com/cover11.png`",
							"difficulty_level": 2,
							"has_video":        false,
							"duration":         420,
							"publish_time":     1730001000,
							"source":           map[string]any{"source_name": "AI 实战营"},
						},
					},
				},
			})
		default:
			t.Fatalf("unexpected upstream request: %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(upstream.Close)

	dataDir := t.TempDir()
	d, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })

	st, err := config.OpenSession(dataDir)
	if err != nil {
		t.Fatalf("OpenSession: %v", err)
	}
	if err := st.Upsert(config.Account{
		UIDHazy: "uid_alice",
		Name:    "Alice",
		Cookies: dedao.CookieOptions{GAT: "fake_gat_a"},
	}, true); err != nil {
		t.Fatalf("upsert alice: %v", err)
	}
	if err := st.Upsert(config.Account{
		UIDHazy: "uid_bob",
		Name:    "Bob",
		Cookies: dedao.CookieOptions{GAT: "fake_gat_b"},
	}, false); err != nil {
		t.Fatalf("upsert bob: %v", err)
	}

	backend := (&DedaoBackend{
		sessions:    st,
		courseBrief: make(map[string]courseBriefMeta),
		odobMeta:    make(map[string]odobCommentMeta),
	}).SetBaseURLForTest(upstream.URL)

	srv, err := New(Config{
		DataDir:    dataDir,
		DB:         d,
		Backend:    backend,
		DisableMCP: true,
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return srv, ts, &overviewHits, &topicHits
}

func TestAIChannelOverviewVipFallbackAndImageProxy(t *testing.T) {
	_, ts, overviewHits, _ := setupAIChannelTestServer(t, 10000, nil)

	code, res, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/overview", nil)
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("overview status=%d res=%v", code, res)
	}
	data := res["data"].(map[string]any)
	info := data["info"].(map[string]any)
	vip := data["vip"].(map[string]any)
	cats := data["categories"].([]any)

	if info["title"] != "AI 学习圈 v1" {
		t.Fatalf("unexpected title: %v", info["title"])
	}
	if logo, _ := info["logo"].(string); !strings.HasPrefix(logo, "/api/img?u=") {
		t.Fatalf("logo must be proxied: %q", logo)
	}
	if vip["isVip"] != true || vip["tip"] != "会员有效期至 2027-01-09" {
		t.Fatalf("expected graceful VIP fallback, got: %v", vip)
	}
	cat0 := cats[0].(map[string]any)
	topic0 := cat0["list"].([]any)[0].(map[string]any)
	item0 := topic0["items"].([]any)[0].(map[string]any)
	if cover, _ := item0["cover"].(string); !strings.HasPrefix(cover, "/api/img?u=") {
		t.Fatalf("item cover must be proxied: %q", cover)
	}
	if item0["sourceName"] != "AI 通识课" {
		t.Fatalf("unexpected sourceName: %v", item0["sourceName"])
	}
	if *overviewHits != 1 {
		t.Fatalf("overviewHits=%d, want 1", *overviewHits)
	}

	// Second request hits SQLite cache without hitting upstream.
	code, res2, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/overview", nil)
	if code != http.StatusOK || res2["ok"] != true {
		t.Fatalf("cached overview status=%d res=%v", code, res2)
	}
	if *overviewHits != 1 {
		t.Fatalf("expected cache hit, overviewHits=%d", *overviewHits)
	}
	data2 := res2["data"].(map[string]any)
	if data2["info"].(map[string]any)["title"] != "AI 学习圈 v1" {
		t.Fatalf("unexpected cached title: %v", data2["info"])
	}
}

func TestAIChannelCacheTTLExpiryOfflineFallbackAndAccountIsolation(t *testing.T) {
	failUpstream := false
	srv, ts, overviewHits, topicHits := setupAIChannelTestServer(t, 0, &failUpstream)

	now := time.Unix(1_760_000_000, 0)
	srv.db.SetClock(func() time.Time { return now })

	// 1. Alice loads overview & topic detail -> populates Alice's cache.
	code, res, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/overview", nil)
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("alice overview failed: %d %v", code, res)
	}
	if got := res["data"].(map[string]any)["vip"].(map[string]any)["surplusDays"]; got != float64(180) {
		t.Fatalf("expected surplusDays=180, got %v", got)
	}

	code, tRes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/topic/401", nil)
	if code != http.StatusOK || tRes["ok"] != true {
		t.Fatalf("alice topic failed: %d %v", code, tRes)
	}
	topic := tRes["data"].(map[string]any)["topic"].(map[string]any)
	if topic["title"] != "大模型入门 v1" {
		t.Fatalf("unexpected topic title: %v", topic["title"])
	}
	if cover, _ := topic["items"].([]any)[0].(map[string]any)["cover"].(string); !strings.HasPrefix(cover, "/api/img?u=") {
		t.Fatalf("topic item cover must be proxied: %q", cover)
	}

	// 2. Within 6h TTL, both stay cached.
	now = now.Add(5 * time.Hour)
	apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/overview", nil)
	apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/topic/401", nil)
	if *overviewHits != 1 || *topicHits != 1 {
		t.Fatalf("expected cache hits inside 6h TTL, overview=%d topic=%d", *overviewHits, *topicHits)
	}

	// 3. After 6h TTL with upstream offline, fall back gracefully to stale cache.
	now = now.Add(2 * time.Hour)
	failUpstream = true
	code, staleOv, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/overview", nil)
	if code != http.StatusOK || staleOv["ok"] != true {
		t.Fatalf("stale overview fallback failed: %d %v", code, staleOv)
	}
	if staleOv["data"].(map[string]any)["info"].(map[string]any)["title"] != "AI 学习圈 v1" {
		t.Fatalf("unexpected stale overview title: %v", staleOv["data"])
	}
	code, staleTopic, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/topic/401", nil)
	if code != http.StatusOK || staleTopic["ok"] != true {
		t.Fatalf("stale topic fallback failed: %d %v", code, staleTopic)
	}
	if staleTopic["data"].(map[string]any)["topic"].(map[string]any)["title"] != "大模型入门 v1" {
		t.Fatalf("unexpected stale topic title: %v", staleTopic["data"])
	}

	// 4. Upstream recovers after TTL -> refreshes to v2 for Alice.
	failUpstream = false
	code, freshOv, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/overview", nil)
	if code != http.StatusOK || freshOv["data"].(map[string]any)["info"].(map[string]any)["title"] != "AI 学习圈 v2" {
		t.Fatalf("expected refreshed overview v2, got %d %v", code, freshOv)
	}
	code, freshTopic, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/topic/401", nil)
	if code != http.StatusOK || freshTopic["data"].(map[string]any)["topic"].(map[string]any)["title"] != "大模型入门 v2" {
		t.Fatalf("expected refreshed topic v2, got %d %v", code, freshTopic)
	}

	// 5. Switch to Bob -> Bob has isolated cache key and fetches fresh v3.
	b := srv.backend.(*DedaoBackend)
	if err := b.sessions.Switch("uid_bob"); err != nil {
		t.Fatalf("switch to bob: %v", err)
	}
	code, bobOv, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/overview", nil)
	if code != http.StatusOK || bobOv["data"].(map[string]any)["info"].(map[string]any)["title"] != "AI 学习圈 v3" {
		t.Fatalf("expected bob isolated overview v3, got %d %v", code, bobOv)
	}
	code, bobTopic, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/topic/401", nil)
	if code != http.StatusOK || bobTopic["data"].(map[string]any)["topic"].(map[string]any)["title"] != "大模型入门 v3" {
		t.Fatalf("expected bob isolated topic v3, got %d %v", code, bobTopic)
	}

	// 6. Invalid topic ID -> 400 bad_request.
	code, badRes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/aichannel/topic/not-a-number", nil)
	if code != http.StatusBadRequest || badRes["ok"] != false {
		t.Fatalf("expected 400 for invalid topic id, got %d %v", code, badRes)
	}
}

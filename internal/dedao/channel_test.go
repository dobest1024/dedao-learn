package dedao

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChannelInfoAndURLSanitization(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/sphere/v1/app/channel/info" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]int
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["channel_id"] != DefaultAIChannelID {
			t.Fatalf("channel_id=%d, want %d", body["channel_id"], DefaultAIChannelID)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"h": map[string]any{"c": 0, "e": ""},
			"c": map[string]any{
				"channel_id":  DefaultAIChannelID,
				"title":       "AI 学习圈",
				"description": "系统学习 AI",
				"logo":        "  `https://piccdn.umiwi.com/logo.png`  ",
				"is_vip":      true,
				"host":        map[string]any{"name": "主理人", "avatar": "` https://piccdn.umiwi.com/host.png `"},
				"statistics": map[string]any{
					"total_subscribers": 8800,
					"selling_points":    []map[string]any{{"count_desc": "120+", "name": "实战课"}},
					"tips":              []string{"会员有效期至 2027-01-09"},
				},
			},
		})
	}))
	defer srv.Close()

	cli := New(CookieOptions{}).SetBaseURL(srv.URL)
	info, err := cli.ChannelInfo(DefaultAIChannelID)
	if err != nil {
		t.Fatalf("ChannelInfo: %v", err)
	}
	if info.ChannelID != DefaultAIChannelID || !info.IsVIP {
		t.Fatalf("unexpected info: %+v", info)
	}
	if info.Logo != "https://piccdn.umiwi.com/logo.png" {
		t.Fatalf("logo not sanitized: %q", info.Logo)
	}
	if info.Host.Avatar != "https://piccdn.umiwi.com/host.png" {
		t.Fatalf("host avatar not sanitized: %q", info.Host.Avatar)
	}
	if len(info.Statistics.Tips) != 1 || info.Statistics.Tips[0] != "会员有效期至 2027-01-09" {
		t.Fatalf("unexpected tips: %+v", info.Statistics.Tips)
	}
}

func TestChannelHomepageArrayAndObjectEnvelope(t *testing.T) {
	t.Run("bare array", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/pc/sphere/v1/app/topic/homepage/v2" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"h": map[string]any{"c": 0, "e": ""},
				"c": []map[string]any{
					{
						"category_id":   1,
						"category_name": "主题找课",
						"category_icon": "`https://piccdn.umiwi.com/cat.png`",
						"list": []map[string]any{
							{
								"id":     101,
								"title":  "大模型基础",
								"length": 1,
								"items": []map[string]any{
									{"product_type": 65, "product_id": 9, "en_id": "en_9", "cover": " `https://piccdn.umiwi.com/c9.png` "},
								},
							},
						},
					},
				},
			})
		}))
		defer srv.Close()

		cli := New(CookieOptions{}).SetBaseURL(srv.URL)
		cats, err := cli.ChannelHomepage(DefaultAIChannelID)
		if err != nil {
			t.Fatalf("ChannelHomepage array: %v", err)
		}
		if len(cats) != 1 || cats[0].CategoryName != "主题找课" {
			t.Fatalf("unexpected cats: %+v", cats)
		}
		if cats[0].CategoryIcon != "https://piccdn.umiwi.com/cat.png" {
			t.Fatalf("category_icon not sanitized: %q", cats[0].CategoryIcon)
		}
		if cats[0].List[0].Items[0].Cover != "https://piccdn.umiwi.com/c9.png" {
			t.Fatalf("item cover not sanitized: %q", cats[0].List[0].Items[0].Cover)
		}
	})

	t.Run("object list wrapper", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"h": map[string]any{"c": 0, "e": ""},
				"c": map[string]any{
					"list": []map[string]any{
						{
							"category_id":   2,
							"category_name": "工具找课",
							"list":          []map[string]any{{"id": 201, "title": "Cursor 实战", "length": 3}},
						},
					},
				},
			})
		}))
		defer srv.Close()

		cli := New(CookieOptions{}).SetBaseURL(srv.URL)
		cats, err := cli.ChannelHomepage(DefaultAIChannelID)
		if err != nil {
			t.Fatalf("ChannelHomepage wrapper: %v", err)
		}
		if len(cats) != 1 || cats[0].CategoryID != 2 || len(cats[0].List) != 1 {
			t.Fatalf("unexpected wrapped cats: %+v", cats)
		}
	})
}

func TestChannelTopicDetailUnwrapAndVipInfo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/pc/sphere/v1/app/topic/detail":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode topic body: %v", err)
			}
			if body["filter"] != "all" || int(body["product_id"].(float64)) != 305 || int(body["product_type"].(float64)) != 4006 {
				t.Fatalf("unexpected topic detail body: %+v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"h": map[string]any{"c": 0, "e": ""},
				"c": map[string]any{
					"topic": map[string]any{
						"id":           305,
						"title":        "Agent 工程",
						"content_type": "lesson",
						"icon":         "`https://piccdn.umiwi.com/icon.png`",
						"length":       1,
						"items": []map[string]any{
							{
								"product_type":     65,
								"product_id":       12,
								"en_id":            "lesson_en_12",
								"class_id":         88,
								"class_en_id":      "class_en_88",
								"title":            "工具调用原理",
								"cover":            " `https://piccdn.umiwi.com/item12.png` ",
								"logo":             "`https://piccdn.umiwi.com/logo12.png`",
								"difficulty_level": 2,
								"has_video":        true,
								"duration":         600,
								"publish_time":     1730000000,
								"source":           map[string]any{"source_name": "AI 实战营"},
							},
						},
					},
				},
			})
		case "/sphere/v1/app/vip/info":
			if r.URL.Query().Get("channel_id") != "1000" {
				t.Fatalf("missing query channel_id: %q", r.URL.RawQuery)
			}
			var body map[string]int
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode vip body: %v", err)
			}
			if body["channel_id"] != 1000 {
				t.Fatalf("vip body channel_id=%d, want 1000", body["channel_id"])
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"h": map[string]any{"c": 0, "e": ""},
				"c": map[string]any{
					"is_vip":             true,
					"surplus_days":       365,
					"is_ever_subscribed": true,
					"expire_time":        1799452800,
					"avatar":             "`https://piccdn.umiwi.com/vip.png`",
				},
			})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	cli := New(CookieOptions{}).SetBaseURL(srv.URL)
	topic, err := cli.ChannelTopicDetail(305)
	if err != nil {
		t.Fatalf("ChannelTopicDetail: %v", err)
	}
	if topic == nil || topic.ID != 305 || len(topic.Items) != 1 {
		t.Fatalf("unexpected topic: %+v", topic)
	}
	if topic.Icon != "https://piccdn.umiwi.com/icon.png" {
		t.Fatalf("topic icon not sanitized: %q", topic.Icon)
	}
	if topic.Items[0].Cover != "https://piccdn.umiwi.com/item12.png" || topic.Items[0].Logo != "https://piccdn.umiwi.com/logo12.png" {
		t.Fatalf("topic item urls not sanitized: %+v", topic.Items[0])
	}
	if topic.Items[0].Source.SourceName != "AI 实战营" {
		t.Fatalf("unexpected source: %+v", topic.Items[0].Source)
	}

	vip, err := cli.ChannelVipInfo(DefaultAIChannelID)
	if err != nil {
		t.Fatalf("ChannelVipInfo: %v", err)
	}
	if !vip.IsVIP || vip.SurplusDays != 365 || vip.Avatar != "https://piccdn.umiwi.com/vip.png" {
		t.Fatalf("unexpected vip: %+v", vip)
	}
}

func TestChannelVipInfoErrorCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"h": map[string]any{"c": 10000, "e": "权限查询暂不可用"},
			"c": nil,
		})
	}))
	defer srv.Close()

	cli := New(CookieOptions{}).SetBaseURL(srv.URL)
	if _, err := cli.ChannelVipInfo(DefaultAIChannelID); err == nil {
		t.Fatalf("expected error on non-zero envelope code")
	}
}

func TestChannelInvalidIDs(t *testing.T) {
	cli := New(CookieOptions{})
	if _, err := cli.ChannelInfo(0); err == nil {
		t.Fatalf("expected error for channelID=0")
	}
	if _, err := cli.ChannelHomepage(-1); err == nil {
		t.Fatalf("expected error for channelID=-1")
	}
	if _, err := cli.ChannelTopicDetail(0); err == nil {
		t.Fatalf("expected error for topicID=0")
	}
	if _, err := cli.ChannelVipInfo(0); err == nil {
		t.Fatalf("expected error for channelID=0")
	}
}

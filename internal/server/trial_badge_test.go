package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"dedao-learn/internal/db"
)

func TestPurchasedCourseNeverShowsTrialBadge(t *testing.T) {
	// 模拟得到上游：已购课程每讲 is_buy=true（有时也会带 is_free_try=true），未购课程仅第 1 讲 is_free_try=true
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/pc/bauhinia/pc/class/info":
			var body struct {
				ClassEnid string `json:"class_enid"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			title := "未购广场课"
			if body.ClassEnid == "crs_bought" {
				title = "马江博·政经参考（年度日更）"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"h": map[string]any{"c": 0, "e": ""},
				"c": map[string]any{
					"class_info": map[string]any{
						"id":                    101,
						"enid":                  body.ClassEnid,
						"name":                  title,
						"intro":                 "课程简介",
						"lecturer_name":         "马江博",
						"phase_num":             2,
						"current_article_count": 2,
					},
					"chapter_list": []any{},
				},
			})
		case "/api/pc/bauhinia/pc/class/purchase/article_list":
			var body struct {
				DetailID string `json:"detail_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.DetailID == "crs_bought" {
				writeMockDedaoEnvelope(w, 0, "", map[string]any{
					"is_end": true,
					"article_list": []any{
						map[string]any{
							"id":          1,
							"enid":        "art_bought_1",
							"title":       "第 1 讲：已购且带试读标记",
							"order_num":   1,
							"is_buy":      1,
							"is_free_try": true,
						},
						map[string]any{
							"id":          2,
							"enid":        "art_bought_2",
							"title":       "第 2 讲：已购普通讲",
							"order_num":   2,
							"is_buy":      1,
							"is_free_try": false,
						},
					},
				})
				return
			}
			writeMockDedaoEnvelope(w, 4000, "未购买该课程", nil)
		case "/pc/bauhinia/pc/class/free_article_list":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"article_list": []any{
					map[string]any{
						"id":          1,
						"enid":        "art_pub_free",
						"title":       "第 1 讲：公开免费试读",
						"order_num":   1,
						"is_buy":      0,
						"is_free_try": true,
					},
					map[string]any{
						"id":          2,
						"enid":        "art_pub_lock",
						"title":       "第 2 讲：未购付费讲",
						"order_num":   2,
						"is_buy":      0,
						"is_free_try": false,
					},
				},
			})
		case "/pc/bauhinia/pc/article/info":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			detailID := req["detail_id"]
			isBuy := 0
			isFreeTry := true
			classEnid := "crs_unbought"
			if detailID == "art_bought_1" || detailID == "art_bought_2" {
				isBuy = 1
				classEnid = "crs_bought"
			}
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"class_enid":       classEnid,
				"class_title":      "课程",
				"article_title":    "单讲标题 " + detailID,
				"dd_article_token": "tok_" + detailID,
				"is_buy":           isBuy,
				"is_free_try":      isFreeTry,
			})
		case "/pc/ddarticle/v1/article/get/v2":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"content": `[{"type":"paragraph","text":"正文段落内容。"}]`,
			})
		case "/pc/odob/pc/audio/detail":
			topicID := r.URL.Query().Get("topic_id_str")
			isBuy := topicID == "odob_bought"
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"detail": map[string]any{
					"audio_id":        "alias_" + topicID,
					"topic_encode_id": topicID,
					"title":           "听书 " + topicID,
					"duration":        1800,
					"is_buy":          isBuy,
					"is_limit_free":   true,
					"has_play_auth":   true,
					"trial_duration":  300,
				},
			})
		case "/pc/odob/pc/audio/detail/alias":
			aliasID := r.URL.Query().Get("alias_id")
			isBuy := aliasID == "alias_odob_bought" || aliasID == "odob_bought"
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"audio_detail": map[string]any{
					"alias_id":       aliasID,
					"title":          "听书 " + aliasID,
					"duration":       1800,
					"is_buy":         isBuy,
					"is_limit_free":  true,
					"has_play_auth":  true,
					"trial_duration": 300,
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	dataDir := t.TempDir()
	backend, err := NewDedaoBackend(dataDir)
	if err != nil {
		t.Fatalf("NewDedaoBackend: %v", err)
	}
	backend.SetBaseURLForTest(upstream.URL)

	srv, err := New(Config{
		DataDir:                      dataDir,
		Dev:                          true,
		Backend:                      backend,
		AllowLoopbackUpstreamForTest: true,
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	defer srv.Close()

	// 1. 预置历史脏缓存：已购课程（in_library=1）但 SQLite articles.is_free_try=1
	if err := srv.DB().UpsertProduct(db.Product{
		Enid:         "crs_bought",
		Category:     "bauhinia",
		Kind:         "course",
		Title:        "马江博·政经参考（年度日更）",
		Author:       "马江博",
		TotalCount:   2,
		PublishCount: 2,
	}); err != nil {
		t.Fatalf("UpsertProduct: %v", err)
	}
	if err := srv.DB().SetCourseJSON("crs_bought", `{"intro":"简介","lecturer":{"name":"马江博"},"chapters":[]}`); err != nil {
		t.Fatalf("SetCourseJSON: %v", err)
	}
	if err := srv.DB().SyncCourseArticles("crs_bought", []db.ArticleRow{
		{
			Kind:        "course",
			Enid:        "art_bought_1",
			ProductEnid: "crs_bought",
			OrderNum:    1,
			Title:       "第 1 讲：历史脏数据",
			IsFreeTry:   true,
		},
		{
			Kind:        "course",
			Enid:        "art_bought_2",
			ProductEnid: "crs_bought",
			OrderNum:    2,
			Title:       "第 2 讲：历史脏数据",
			IsFreeTry:   true,
		},
	}); err != nil {
		t.Fatalf("SyncCourseArticles: %v", err)
	}
	if err := srv.DB().SaveLessonContent(db.ArticleRow{
		Kind:        "course",
		Enid:        "art_bought_1",
		ProductEnid: "crs_bought",
		Title:       "第 1 讲：历史脏数据",
		IsFreeTry:   true,
		DetailJSON:  `{"productEnid":"crs_bought","productTitle":"马江博·政经参考（年度日更）","author":"马江博","hasFullManuscript":true}`,
	}, []db.Block{{Type: "paragraph", Text: "正文"}}); err != nil {
		t.Fatalf("SaveLessonContent: %v", err)
	}

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 2. 无需刷新，直接打开已购课程与单讲：product.inLibrary=true 且所有 isFreeTry=false
	code, crsResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_bought", nil)
	if code != 200 {
		t.Fatalf("GET /api/course/crs_bought: %d %+v", code, crsResp)
	}
	crsData := crsResp["data"].(map[string]any)
	prod := crsData["product"].(map[string]any)
	if prod["inLibrary"] != true {
		t.Fatalf("expected purchased product.inLibrary=true, got %+v", prod)
	}
	lessons := crsData["chapters"].([]any)[0].(map[string]any)["lessons"].([]any)
	for i, raw := range lessons {
		if raw.(map[string]any)["isFreeTry"] != false {
			t.Fatalf("cached purchased lesson[%d] should have isFreeTry=false, got %+v", i, raw)
		}
	}

	code, lesResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/art_bought_1", nil)
	if code != 200 {
		t.Fatalf("GET /api/lesson/course/art_bought_1: %d %+v", code, lesResp)
	}
	if lesResp["data"].(map[string]any)["lesson"].(map[string]any)["isFreeTry"] != false {
		t.Fatalf("cached purchased lesson detail should have isFreeTry=false, got %+v", lesResp)
	}

	// 3. 强制刷新已购课程：DedaoBackend 与 SyncCourseArticles 会将 SQLite 中的旧 is_free_try=1 彻底清零
	code, refResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_bought?refresh=1", nil)
	if code != 200 {
		t.Fatalf("GET /api/course/crs_bought?refresh=1: %d %+v", code, refResp)
	}
	rows, err := srv.DB().ListProductArticles("crs_bought")
	if err != nil || len(rows) != 2 {
		t.Fatalf("ListProductArticles: %v len=%d", err, len(rows))
	}
	for _, r := range rows {
		if r.IsFreeTry {
			t.Fatalf("expected SQLite article %s is_free_try cleared to false after refresh, got true", r.Enid)
		}
	}

	// 4. 强制刷新已购单讲：Lesson() 返回 isFreeTry=false 且清零 SQLite
	code, refLes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/art_bought_1?refresh=1", nil)
	if code != 200 {
		t.Fatalf("GET /api/lesson/course/art_bought_1?refresh=1: %d %+v", code, refLes)
	}
	if refLes["data"].(map[string]any)["lesson"].(map[string]any)["isFreeTry"] != false {
		t.Fatalf("refreshed purchased lesson should have isFreeTry=false, got %+v", refLes)
	}
	ar, err := srv.DB().GetArticle("course", "art_bought_1")
	if err != nil || ar.IsFreeTry {
		t.Fatalf("expected SQLite article is_free_try=false after SaveLessonContent, err=%v isFreeTry=%v", err, ar.IsFreeTry)
	}

	// 5. 未购官方广场课程（in_library=0）：试读讲仍为 isFreeTry=true，付费讲为 false
	code, pubCrs, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_unbought?kind=course", nil)
	if code != 200 {
		t.Fatalf("GET /api/course/crs_unbought: %d %+v", code, pubCrs)
	}
	pubData := pubCrs["data"].(map[string]any)
	if pubData["product"].(map[string]any)["inLibrary"] != false {
		t.Fatalf("expected unpurchased product.inLibrary=false, got %+v", pubData["product"])
	}
	pubLessons := pubData["chapters"].([]any)[0].(map[string]any)["lessons"].([]any)
	if len(pubLessons) != 2 || pubLessons[0].(map[string]any)["isFreeTry"] != true || pubLessons[1].(map[string]any)["isFreeTry"] != false {
		t.Fatalf("expected unpurchased course trial=true, locked=false, got %+v", pubLessons)
	}

	code, pubLes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/art_pub_free", nil)
	if code != 200 {
		t.Fatalf("GET /api/lesson/course/art_pub_free: %d %+v", code, pubLes)
	}
	if pubLes["data"].(map[string]any)["lesson"].(map[string]any)["isFreeTry"] != true {
		t.Fatalf("expected unpurchased free trial lesson isFreeTry=true, got %+v", pubLes)
	}

	// 6. 单本听书：已购（is_buy=true）不标试读；未购限免/试听标试读
	code, odobBought, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/odob_bought?kind=odob", nil)
	if code != 200 {
		t.Fatalf("GET /api/course/odob_bought: %d %+v", code, odobBought)
	}
	odobBoughtLessons := odobBought["data"].(map[string]any)["chapters"].([]any)[0].(map[string]any)["lessons"].([]any)
	if odobBoughtLessons[0].(map[string]any)["isFreeTry"] != false {
		t.Fatalf("expected bought odob isFreeTry=false, got %+v", odobBoughtLessons[0])
	}

	code, odobTrial, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/odob_trial?kind=odob", nil)
	if code != 200 {
		t.Fatalf("GET /api/course/odob_trial: %d %+v", code, odobTrial)
	}
	odobTrialLessons := odobTrial["data"].(map[string]any)["chapters"].([]any)[0].(map[string]any)["lessons"].([]any)
	if odobTrialLessons[0].(map[string]any)["isFreeTry"] != true {
		t.Fatalf("expected unpurchased trial odob isFreeTry=true, got %+v", odobTrialLessons[0])
	}
}

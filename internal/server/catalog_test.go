package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dedao-learn/internal/config"
	"dedao-learn/internal/db"
	"dedao-learn/internal/dedao"
)

func writeMockDedaoEnvelope(w http.ResponseWriter, code int, msg string, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	raw := []byte("null")
	if payload != nil {
		raw, _ = json.Marshal(payload)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"h": map[string]any{"c": code, "e": msg, "s": 1700000000, "t": 1},
		"c": json.RawMessage(raw),
	})
}

func TestAnonymousCatalogAndPreviewEndToEnd(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hasAuth := strings.Contains(r.Header.Get("Cookie"), "GAT=")

		switch r.URL.Path {
		case "/pc/label/v2/algo/pc/filter/list":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"total": 132000,
				"filter": map[string]any{
					"product_types": map[string]any{
						"options": []map[string]any{
							{"name": "全部", "value": "0"},
							{"name": "课程", "value": "66"},
							{"name": "听书", "value": "13,1013"},
							{"name": "电子书", "value": "2"},
						},
					},
					"navigations": map[string]any{
						"options": []map[string]any{
							{"name": "全部分类", "value": dedao.AllCategoryNavEnid},
							{
								"name":  "心理学",
								"value": "nav_psy",
								"sub_options": []map[string]any{
									{"name": "全部", "value": dedao.AllCategoryNavEnid},
									{"name": "情绪管理", "value": "sub_emo"},
								},
							},
						},
					},
					"sort_strategy": map[string]any{
						"options": []map[string]any{
							{"name": "最热", "value": "HOT"},
							{"name": "最新", "value": "NEW"},
						},
					},
				},
			})

		case "/pc/label/v2/algo/pc/product/list":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"total":      3,
				"is_more":    0,
				"request_id": "req_1",
				"product_list": []map[string]any{
					{
						"item_type":               66,
						"product_type":            66,
						"id_out":                  "crs_public_1",
						"name":                    "王路·情绪觉知100讲",
						"intro":                   "看清情绪来龙去脉",
						"lecturer_name_and_title": "王路·专栏作家",
						"phase_num":               100,
						"price_desc":              "讲",
						"score":                   "4.9",
						"learn_user_count":        18200,
						"index_img":               "https://piccdn3.umiwi.com/img/crs.jpg",
					},
					{
						"item_type":    13,
						"product_type": 13,
						"id_out":       "odob_pub_1",
						"alias_id":     "alias_pub_1",
						"name":         "《自洽大脑》| 方希解读",
						"intro":        "大脑里没有指挥中心",
						"score":        "4.9",
						"index_img":    "https://piccdn3.umiwi.com/img/odob.jpg",
					},
					{
						"item_type":    2,
						"product_type": 2,
						"id_out":       "eb_pub_1",
						"name":         "自洽大脑",
						"intro":        "理解大脑机制，提升幸福感",
						"author_list":  []string{"保罗·戈德史密斯"},
						"score":        "4.7",
						"is_vip":       true,
						"index_img":    "https://piccdn3.umiwi.com/img/eb.png",
					},
				},
			})

		case "/api/search/pc/hot":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"hot_tab_list": []map[string]any{
					{"list": []map[string]any{{"title": "心理学"}, {"title": "经济学"}}},
				},
			})

		case "/api/search/pc/suggest":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"list": []map[string]any{
					{
						"type": 66,
						"list": []map[string]any{
							{
								"type":    66,
								"title":   "王路·<hl>情绪</hl>觉知100讲",
								"author":  "王路",
								"content": "看清情绪来龙去脉",
								"extra":   map[string]any{"enid": "crs_public_1", "is_sphere": "0"},
							},
						},
					},
				},
			})

		case "/pc/bauhinia/pc/class/info":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req["detail_id"] == "crs_public_1" {
				writeMockDedaoEnvelope(w, 0, "", map[string]any{
					"class_info": map[string]any{
						"id":                       101,
						"enid":                     "crs_public_1",
						"name":                     "王路·情绪觉知100讲",
						"intro":                    "看清情绪来龙去脉",
						"phase_num":                2,
						"current_article_count":    2,
						"index_img":                "https://piccdn3.umiwi.com/img/crs_hd.jpg",
						"lecturer_name":            "王路",
						"lecturer_title":           "专栏作家",
						"lecturer_name_and_title":  "王路·专栏作家",
					},
				})
				return
			}
			writeMockDedaoEnvelope(w, 404, "not a class", nil)

		case "/api/pc/bauhinia/pc/class/purchase/article_list":
			if !hasAuth {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeMockDedaoEnvelope(w, 4000, "未购买该课程", nil)

		case "/pc/bauhinia/pc/class/free_article_list":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"article_list": []map[string]any{
					{
						"id":               1,
						"enid":             "art_free_1",
						"title":            "发刊词｜情绪不是敌人",
						"order_num":        1,
						"is_free_try":      false,
						"is_user_free_try": true,
						"audio_alias_ids":  []string{"aud_free_1"},
					},
					{
						"id":               2,
						"enid":             "art_locked_2",
						"title":            "01 觉察愤怒的信号",
						"order_num":        2,
						"is_free_try":      false,
						"is_user_free_try": false,
					},
				},
			})

		case "/pc/bauhinia/pc/article/info":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch {
			case req["detail_id"] == "art_free_1":
				writeMockDedaoEnvelope(w, 0, "", map[string]any{
					"class_enid":       "crs_public_1",
					"class_title":      "王路·情绪觉知100讲",
					"article_title":    "发刊词｜情绪不是敌人",
					"dd_article_token": "tok_free_1",
					"is_free_try":      true,
					"audio": map[string]any{
						"alias_id":     "aud_free_1",
						"mp3_play_url": "https://cdn.dedao.cn/free1.m3u8",
						"duration":     420,
					},
				})
			case req["detail_id"] == "art_locked_2":
				if !hasAuth {
					writeMockDedaoEnvelope(w, 104000, "当前用户未登录，请登录", nil)
				} else {
					writeMockDedaoEnvelope(w, 0, "", map[string]any{
						"class_enid":       "crs_public_1",
						"article_title":    "01 觉察愤怒的信号",
						"dd_article_token": "",
						"is_buy":           0,
						"is_free_try":      false,
					})
				}
			case req["audio_alias_id"] == "alias_pub_1":
				writeMockDedaoEnvelope(w, 0, "", map[string]any{
					"class_enid":       "odob_pub_1",
					"article_title":    "《自洽大脑》| 方希解读",
					"dd_article_token": "tok_odob_pub_1",
				})
			default:
				writeMockDedaoEnvelope(w, 404, "not found", nil)
			}

		case "/pc/ddarticle/v1/article/get/v2":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"content": `[{"type":"paragraph","text":"免费试读与听书文稿均可免登录顺畅阅读。"}]`,
			})

		case "/pc/odob/pc/audio/detail":
			if r.URL.Query().Get("topic_id_str") == "odob_pub_1" {
				writeMockDedaoEnvelope(w, 0, "", map[string]any{
					"detail": map[string]any{
						"audio_id":        "alias_pub_1",
						"topic_encode_id": "odob_pub_1",
						"title":           "《自洽大脑》| 方希解读",
						"icon":            "https://piccdn3.umiwi.com/img/odob.jpg",
						"duration":        1828,
						"audio_summary":   "大脑里没有指挥中心",
						"agency_detail":   map[string]any{"qcg_member_name": "方希", "intro": "出版人"},
					},
				})
				return
			}
			writeMockDedaoEnvelope(w, 0, "", map[string]any{"detail": map[string]any{}})

		case "/pc/odob/pc/audio/detail/alias":
			mp3 := ""
			if hasAuth {
				mp3 = "https://cdn.dedao.cn/odob_vip.m3u8"
			}
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"audio_detail": map[string]any{
					"alias_id":        "alias_pub_1",
					"topic_encode_id": "odob_pub_1",
					"title":           "《自洽大脑》| 方希解读",
					"duration":        1828,
					"mp3_play_url":    mp3,
					"trial_duration":  300,
				},
			})

		case "/pc/sunflower/v1/depot/outside/detail":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req["product_enid"] == "group_pub_1" {
				writeMockDedaoEnvelope(w, 0, "", map[string]any{
					"count": 1,
					"spu": map[string]any{
						"title":   "王兴·健康生活实用指南",
						"summary": "来自一线医生的10个建议",
						"intro":   `[{"type":"paragraph","text":"本系列包含1讲导读+10讲健康建议。"}]`,
						"icon":    "https://piccdn3.umiwi.com/img/grp.jpg",
						"extra":   map[string]any{"teacher_name": "王兴", "teacher_intro": "胸外科副主任医师"},
					},
					"items": []map[string]any{
						{
							"title": "导论｜如何在忙碌中保持健康？",
							"extra": map[string]any{"audio_alias_id": "alias_pub_1", "duration": 561},
						},
					},
				})
				return
			}
			writeMockDedaoEnvelope(w, 404, "not outside group", nil)

		case "/pc/ebook2/v1/pc/detail":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"enid":            "eb_pub_1",
				"operating_title": "自洽大脑",
				"book_author":     "保罗·戈德史密斯",
				"cover":           "https://piccdn3.umiwi.com/img/eb.png",
				"book_intro":      "理解大脑机制，提升幸福感。",
				"publish_time":    "2026-04-01",
				"count":           182579,
				"current_price":   "48.30",
				"product_score":   "4.7",
				"is_vip_book":     1,
				"can_trial_read":  true,
				"press":           map[string]any{"name": "中信出版集团"},
				"catalog_list":    []map[string]any{{"level": 0, "text": "第一章 大脑进化史", "href": "ch1#top", "playOrder": 1}},
			})

		case "/pc/ebook2/v1/comment/list":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"total": 1,
				"list": []map[string]any{
					{
						"note_id_hazy": "eb_cmt_1",
						"note_title":   "值得一读",
						"note_line":    "非常扎实的大脑科普。",
						"create_time":  1778947505,
						"notes_owner":  map[string]any{"name": "读者乙"},
						"notes_count":  map[string]any{"like_count": 12},
						"extra":        map[string]any{"score_str": "5"},
					},
				},
			})

		case "/api/pc/ebook2/v1/pc/read/token":
			if !hasAuth {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeMockDedaoEnvelope(w, 0, "", map[string]any{"token": "eb_read_tok_1"})

		case "/ebk_web/v1/get_book_info":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"bookInfo": map[string]any{
					"orders": []map[string]any{{"chapterId": "ch1"}},
					"toc":    []map[string]any{{"href": "ch1#top", "text": "第一章 大脑进化史"}},
				},
			})

		case "/api/hades/v2/product/list":
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"total":   1,
				"is_more": 0,
				"list": []map[string]any{
					{"enid": "crs_public_1", "title": "王路·情绪觉知100讲", "author": "王路", "course_num": 100, "publish_num": 100},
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

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. 免登录获取官方全库筛选与列表
	code, fltResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/catalog/filter?productType=0", nil)
	if code != 200 {
		t.Fatalf("catalog/filter: %d %+v", code, fltResp)
	}
	fltData := fltResp["data"].(map[string]any)
	pts := fltData["productTypes"].([]any)
	if len(pts) != 4 || pts[2].(map[string]any)["value"] != "13" {
		t.Fatalf("unexpected productTypes: %+v", pts)
	}

	code, prodResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/catalog/products?productType=0&page=0&pageSize=18", nil)
	if code != 200 {
		t.Fatalf("catalog/products: %d %+v", code, prodResp)
	}
	prodList := prodResp["data"].(map[string]any)["list"].([]any)
	if len(prodList) != 3 {
		t.Fatalf("expected 3 catalog products, got %d", len(prodList))
	}

	// 2. 免登录热搜词与关键词搜索（含课程封面自动补齐）
	code, hotResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/catalog/search", nil)
	if code != 200 || len(hotResp["data"].(map[string]any)["hot"].([]any)) != 2 {
		t.Fatalf("catalog/search hot: %d %+v", code, hotResp)
	}
	code, sugResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/catalog/search?q=情绪", nil)
	if code != 200 {
		t.Fatalf("catalog/search query: %d %+v", code, sugResp)
	}
	sugList := sugResp["data"].(map[string]any)["list"].([]any)
	firstHit := sugList[0].(map[string]any)
	if firstHit["title"] != "王路·情绪觉知100讲" || firstHit["cover"] != "https://piccdn3.umiwi.com/img/crs_hd.jpg" {
		t.Fatalf("expected stripped <hl> and enriched course cover, got %+v", firstHit)
	}

	// 3. 免登录点开未购课程：可看到大纲与 isFreeTry，免费讲可读，锁定讲返回 403 forbidden，且不污染本地已购书房
	code, crsResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/crs_public_1?kind=course", nil)
	if code != 200 {
		t.Fatalf("anonymous course detail: %d %+v", code, crsResp)
	}
	chaps := crsResp["data"].(map[string]any)["chapters"].([]any)
	lessons := chaps[0].(map[string]any)["lessons"].([]any)
	if len(lessons) != 2 || lessons[0].(map[string]any)["isFreeTry"] != true || lessons[1].(map[string]any)["isFreeTry"] != false {
		t.Fatalf("unexpected lessons isFreeTry flags: %+v", lessons)
	}

	code, cntResp, _ := apiCall(t, ts.URL, http.MethodGet, "/api/library/counts", nil)
	if code != 200 || cntResp["data"].([]any)[0].(map[string]any)["count"].(float64) != 0 {
		t.Fatalf("unpurchased catalog preview should NOT pollute library counts: %+v", cntResp)
	}

	code, freeLes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/art_free_1", nil)
	if code != 200 || len(freeLes["data"].(map[string]any)["blocks"].([]any)) == 0 {
		t.Fatalf("free trial lesson should succeed anonymously: %d %+v", code, freeLes)
	}

	code, lockedLes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/art_locked_2", nil)
	if code != http.StatusForbidden || lockedLes["error"].(map[string]any)["code"] != "forbidden" {
		t.Fatalf("locked lesson should return 403 forbidden, got %d %+v", code, lockedLes)
	}

	// 4. 免登录点开单本听书与名家讲书合集（含自动类型探测与 AST 简介清洗）
	code, odobCrs, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/odob_pub_1", nil)
	if code != 200 {
		t.Fatalf("auto-detected odob course detail: %d %+v", code, odobCrs)
	}
	odobLessons := odobCrs["data"].(map[string]any)["chapters"].([]any)[0].(map[string]any)["lessons"].([]any)
	if len(odobLessons) != 1 || odobLessons[0].(map[string]any)["enid"] != "alias_pub_1" {
		t.Fatalf("expected odob lesson alias_pub_1, got %+v", odobLessons)
	}
	code, odobLes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/odob/alias_pub_1", nil)
	if code != 200 || len(odobLes["data"].(map[string]any)["blocks"].([]any)) == 0 {
		t.Fatalf("anonymous odob transcript should load: %d %+v", code, odobLes)
	}

	code, grpCrs, _ := apiCall(t, ts.URL, http.MethodGet, "/api/course/group_pub_1?kind=odobGroup", nil)
	if code != 200 {
		t.Fatalf("anonymous odobGroup detail: %d %+v", code, grpCrs)
	}
	grpIntro := grpCrs["data"].(map[string]any)["intro"].(string)
	if strings.HasPrefix(grpIntro, "[{") || !strings.Contains(grpIntro, "1讲导读") {
		t.Fatalf("expected cleaned plain text intro for odobGroup, got %q", grpIntro)
	}

	// 5. 免登录点开电子书公开详情与云笔记降级
	code, ebDet, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/eb_pub_1/detail", nil)
	if code != 200 {
		t.Fatalf("anonymous ebook detail: %d %+v", code, ebDet)
	}
	ebd := ebDet["data"].(map[string]any)
	if ebd["canRead"] != false || ebd["publisher"] != "中信出版集团" || len(ebd["chapters"].([]any)) != 1 || len(ebd["comments"].([]any)) != 1 {
		t.Fatalf("unexpected anonymous ebook detail: %+v", ebd)
	}
	code, ebNotes, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/eb_pub_1/notes", nil)
	if code != 200 || len(ebNotes["data"].([]any)) != 0 {
		t.Fatalf("anonymous ebook notes should gracefully return 200 [], got %d %+v", code, ebNotes)
	}

	// 6. 模拟登录后：电子书 canRead 变为 true，之前匿名打开过的听书自动补齐音频播放流，且已购课程在全库标记 inShelf:true
	if err := backend.sessions.Upsert(config.Account{
		UIDHazy: "u_vip",
		Name:    "会员读者",
		Cookies: dedao.CookieOptions{GAT: "mock_gat"},
	}, true); err != nil {
		t.Fatalf("upsert session: %v", err)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/library?category=bauhinia&refresh=1", nil)
	if code != 200 {
		t.Fatalf("sync library after login failed: %d", code)
	}

	code, prodAfter, _ := apiCall(t, ts.URL, http.MethodGet, "/api/catalog/products?productType=0", nil)
	if code != 200 || prodAfter["data"].(map[string]any)["list"].([]any)[0].(map[string]any)["inShelf"] != true {
		t.Fatalf("synced product should have inShelf=true in catalog: %+v", prodAfter)
	}

	code, ebDetAuth, _ := apiCall(t, ts.URL, http.MethodGet, "/api/ebook/eb_pub_1/detail", nil)
	if code != 200 || ebDetAuth["data"].(map[string]any)["canRead"] != true {
		t.Fatalf("logged-in ebook detail should have canRead=true: %+v", ebDetAuth)
	}

	code, odobLesAuth, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/odob/alias_pub_1", nil)
	if code != 200 || odobLesAuth["data"].(map[string]any)["audio"] == nil {
		t.Fatalf("logged-in odob lesson should auto-upgrade cached transcript with audio stream: %+v", odobLesAuth)
	}
}

func TestCatalogPublishTimeAndCacheTTL(t *testing.T) {
	var hits atomic.Int32
	var mode atomic.Int32 // 1 = v1, 2 = v2, 3 = error

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pc/label/v2/algo/pc/product/list" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		switch mode.Load() {
		case 1:
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"total":      1,
				"is_more":    0,
				"request_id": "req_v1",
				"product_list": []map[string]any{
					{
						"item_type":    2,
						"product_type": 2,
						"id_out":       "eb_old_1",
						"name":         "经典旧书（今日上架）",
						"author_list":  []string{"作者甲"},
						"publish_time": " 2018-09-01 ",
						"index_img":    "https://piccdn3.umiwi.com/img/eb_old.png",
					},
				},
			})
		case 2:
			writeMockDedaoEnvelope(w, 0, "", map[string]any{
				"total":      1,
				"is_more":    0,
				"request_id": "req_v2",
				"product_list": []map[string]any{
					{
						"item_type":    2,
						"product_type": 2,
						"id_out":       "eb_new_2",
						"name":         "新出版图书",
						"author_list":  []string{"作者乙"},
						"publish_time": "2024-05-01",
						"index_img":    "https://piccdn3.umiwi.com/img/eb_new.png",
					},
				},
			})
		default:
			w.WriteHeader(http.StatusBadGateway)
			writeMockDedaoEnvelope(w, 5000, "upstream offline", nil)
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
		DisableMCP:                   true,
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	defer srv.Close()

	now := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	srv.DB().SetClock(func() time.Time { return now })

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. 首次拉取：透传 publish_time（去除首尾空白）为 publishTime
	mode.Store(1)
	code, resp1, _ := apiCall(t, ts.URL, http.MethodGet, "/api/catalog/products?productType=2&sort=NEW&page=0&pageSize=18", nil)
	if code != 200 {
		t.Fatalf("first catalog/products: %d %+v", code, resp1)
	}
	item1 := resp1["data"].(map[string]any)["list"].([]any)[0].(map[string]any)
	if item1["enid"] != "eb_old_1" || item1["publishTime"] != "2018-09-01" {
		t.Fatalf("expected eb_old_1 with publishTime 2018-09-01, got %+v", item1)
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 1 upstream hit, got %d", got)
	}

	// 2. TTL 内（5h59m）：直接命中缓存，不请求上游
	now = now.Add(6*time.Hour - time.Minute)
	mode.Store(2)
	code, respCached, _ := apiCall(t, ts.URL, http.MethodGet, "/api/catalog/products?productType=2&sort=NEW&page=0&pageSize=18", nil)
	if code != 200 {
		t.Fatalf("cached catalog/products: %d %+v", code, respCached)
	}
	itemCached := respCached["data"].(map[string]any)["list"].([]any)[0].(map[string]any)
	if itemCached["enid"] != "eb_old_1" {
		t.Fatalf("expected cached eb_old_1 within TTL, got %+v", itemCached)
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected cache hit with 1 total upstream hit, got %d", got)
	}

	// 3. 超过 6 小时 TTL：自动回源刷新并更新缓存
	now = now.Add(time.Minute)
	code, resp2, _ := apiCall(t, ts.URL, http.MethodGet, "/api/catalog/products?productType=2&sort=NEW&page=0&pageSize=18", nil)
	if code != 200 {
		t.Fatalf("refreshed catalog/products: %d %+v", code, resp2)
	}
	item2 := resp2["data"].(map[string]any)["list"].([]any)[0].(map[string]any)
	if item2["enid"] != "eb_new_2" || item2["publishTime"] != "2024-05-01" {
		t.Fatalf("expected refreshed eb_new_2 with publishTime 2024-05-01, got %+v", item2)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("expected 2 upstream hits after TTL expiry, got %d", got)
	}

	// 4. 再次过期且上游故障：优雅回退旧缓存，并叠加最新 inShelf 状态
	if err := srv.DB().SyncProducts("ebook", []db.Product{{
		Enid:     "eb_new_2",
		Category: "ebook",
		Kind:     "ebook",
		Title:    "新出版图书",
	}}); err != nil {
		t.Fatalf("SyncProducts: %v", err)
	}
	now = now.Add(6*time.Hour + time.Second)
	mode.Store(3)
	code, respStale, _ := apiCall(t, ts.URL, http.MethodGet, "/api/catalog/products?productType=2&sort=NEW&page=0&pageSize=18", nil)
	if code != 200 {
		t.Fatalf("stale fallback catalog/products: %d %+v", code, respStale)
	}
	itemStale := respStale["data"].(map[string]any)["list"].([]any)[0].(map[string]any)
	if itemStale["enid"] != "eb_new_2" || itemStale["publishTime"] != "2024-05-01" || itemStale["inShelf"] != true {
		t.Fatalf("expected stale fallback eb_new_2 with publishTime 2024-05-01 and inShelf=true, got %+v", itemStale)
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("expected 3 upstream hits after fallback attempt, got %d", got)
	}
}

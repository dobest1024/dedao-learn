package dedao

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCatalogFilterAndProductsNormalization(t *testing.T) {
	var lastFilterReq, lastProdReq rawAlgoFilterParam

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pc/label/v2/algo/pc/filter/list":
			_ = json.NewDecoder(r.Body).Decode(&lastFilterReq)
			// 模拟上游省略了 "0" 且听书 value 为 "13,1013"、全部分类为 AllCategoryNavEnid
			writeEnvelope(w, 0, "", map[string]any{
				"total": 132286,
				"filter": map[string]any{
					"product_types": map[string]any{
						"title": "类型",
						"options": []map[string]any{
							{"name": "课程", "value": "66"},
							{"name": "听书", "value": "13,1013"},
							{"name": "电子书", "value": "2"},
						},
					},
					"navigations": map[string]any{
						"title": "分类",
						"options": []map[string]any{
							{"name": "全部分类", "value": AllCategoryNavEnid},
							{
								"name":  "心理学",
								"value": "nav_psy_enid",
								"sub_options": []map[string]any{
									{"name": "全部", "value": AllCategoryNavEnid},
									{"name": "情绪管理", "value": "sub_emo_enid"},
								},
							},
						},
					},
					"sort_strategy": map[string]any{
						"title": "排序",
						"options": []map[string]any{
							{"name": "最热", "value": "HOT"},
							{"name": "最新", "value": "NEW"},
						},
					},
				},
			})
		case "/pc/label/v2/algo/pc/product/list":
			_ = json.NewDecoder(r.Body).Decode(&lastProdReq)
			writeEnvelope(w, 0, "", map[string]any{
				"total":      4898,
				"is_more":    1,
				"request_id": "req_cursor_99",
				"product_list": []map[string]any{
					{
						"item_type":               66,
						"product_type":            66,
						"id_out":                  "course_1",
						"name":                    "马江博·政经参考",
						"intro":                   "送你一年的超级确定性",
						"lecturer_name_and_title": "马江博·资深政经学者",
						"phase_num":               261,
						"price_desc":              "讲",
						"score":                   "4.8",
						"learn_user_count":        60130,
						"index_img":               "http://piccdn3.umiwi.com/img/c1.jpeg",
					},
					{
						"item_type":        13,
						"product_type":     13,
						"id_out":           "odob_topic_1",
						"alias_id":         "odob_alias_1",
						"name":             "《自洽大脑》| 方希解读",
						"intro":            "大脑里没有指挥中心",
						"score":            "4.9",
						"user_score_count": 31,
						"in_bookrack":      true,
						"index_img":        "https://piccdn3.umiwi.com/img/o1.jpg",
					},
					// 模拟上游同页重复条目，必须自动去重
					{
						"item_type":    13,
						"product_type": 13,
						"id_out":       "odob_topic_1",
						"alias_id":     "odob_alias_1",
						"name":         "《自洽大脑》| 方希解读",
					},
					{
						"item_type":        13,
						"product_type":     1013,
						"id_out":           "group_1",
						"name":             "王兴·健康生活实用指南",
						"intro":            "来自一线医生的10个建议",
						"phase_num":        11,
						"score":            "0.0",
						"learn_user_count": 2016190,
						"index_img":        "https://piccdn3.umiwi.com/img/g1.jpeg",
					},
					{
						"item_type":       2,
						"product_type":    2,
						"id_out":          "ebook_1",
						"name":            "不被替代的人",
						"intro":           "AI时代职场生存法则",
						"author_list":     []string{"快刀青衣", "联合译者"},
						"score":           "4.8",
						"is_vip":          true,
						"is_on_bookshelf": false,
						"index_img":       "https://piccdn2.umiwi.com/img/e1.jpeg",
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	cli := New(CookieOptions{}).SetBaseURL(ts.URL)

	flt, err := cli.CatalogFilter(CatalogQuery{
		ProductType:  "13",
		NavigationID: AllCategoryNavEnid,
		LabelID:      AllCategoryNavEnid,
		Sort:         "new",
	})
	if err != nil {
		t.Fatalf("CatalogFilter: %v", err)
	}
	if lastFilterReq.ProductTypes != "13,1013" || lastFilterReq.NavigationID != "" || lastFilterReq.LabelID != "" || lastFilterReq.SortStrategy != "NEW" {
		t.Fatalf("unexpected upstream filter payload: %+v", lastFilterReq)
	}
	if len(flt.ProductTypes) != 4 || flt.ProductTypes[0].Value != "0" || flt.ProductTypes[2].Value != "13" {
		t.Fatalf("productTypes normalization failed: %+v", flt.ProductTypes)
	}
	if len(flt.Navigations) != 2 || flt.Navigations[0].Value != "" || flt.Navigations[1].SubOptions[0].Value != "" || flt.Navigations[1].SubOptions[1].Value != "sub_emo_enid" {
		t.Fatalf("navigations normalization failed: %+v", flt.Navigations)
	}

	page, err := cli.CatalogProducts(CatalogQuery{
		ProductType: "0",
		Page:        1,
		PageSize:    18,
		RequestID:   "req_cursor_98",
	})
	if err != nil {
		t.Fatalf("CatalogProducts: %v", err)
	}
	if lastProdReq.Page != 1 || lastProdReq.RequestID != "req_cursor_98" || lastProdReq.ProductTypes != "0" {
		t.Fatalf("unexpected upstream product payload: %+v", lastProdReq)
	}
	if !page.HasMore || page.RequestID != "req_cursor_99" || len(page.List) != 4 {
		t.Fatalf("unexpected CatalogProducts result: %+v", page)
	}
	if page.List[0].Kind != "course" || !strings.HasPrefix(page.List[0].Cover, "https://") {
		t.Fatalf("course item mapping mismatch: %+v", page.List[0])
	}
	if page.List[1].Kind != "odob" || page.List[1].Author != "方希解读" || !page.List[1].InShelf || page.List[1].AliasID != "odob_alias_1" {
		t.Fatalf("odob item mapping mismatch: %+v", page.List[1])
	}
	if page.List[2].Kind != "odobGroup" || page.List[2].Author != "王兴" || page.List[2].Score != "" || page.List[2].EpisodeCount != 11 {
		t.Fatalf("odobGroup item mapping mismatch: %+v", page.List[2])
	}
	if page.List[3].Kind != "ebook" || page.List[3].Author != "快刀青衣 / 联合译者" || !page.List[3].IsVip {
		t.Fatalf("ebook item mapping mismatch: %+v", page.List[3])
	}
}

func TestSearchHotAndSuggest(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/search/pc/hot":
			writeEnvelope(w, 0, "", map[string]any{
				"hot_tab_list": []map[string]any{
					{"name": "Web", "list": []map[string]any{
						{"title": "文明之旅", "searchKey": "文明之旅"},
						{"title": "AI 学习圈", "searchKey": ""},
					}},
				},
				"recommend_map": []map[string]any{
					{"list": []map[string]any{
						{"name": "文明之旅"},
						{"name": "自洽大脑"},
					}},
				},
			})
		case "/api/search/pc/suggest":
			writeEnvelope(w, 0, "", map[string]any{
				"list": []map[string]any{
					{
						"type": 66,
						"list": []map[string]any{
							{
								"type":    66,
								"title":   "薛兆丰的<hl>经济学</hl>课",
								"author":  "薛兆丰",
								"content": "只给你地道的经济学思维",
								"extra":   map[string]any{"enid": "c_econ", "is_sphere": "0"},
							},
							{
								"type":  66,
								"title": "学习圈不混入课程",
								"extra": map[string]any{"enid": "sphere_1", "is_sphere": "1"},
							},
						},
					},
					{
						"type": 13,
						"list": []map[string]any{
							{
								"type":    13,
								"title":   "《小岛<hl>经济学</hl>》 白洁解读",
								"content": "奥派经济学经典寓言",
								"extra":   map[string]any{"enid": "odob_island", "image": "https://piccdn3.umiwi.com/img/is.jpg"},
							},
						},
					},
					{
						"type": 2,
						"list": []map[string]any{
							{
								"type":    2,
								"title":   "危机<hl>经济学</hl>",
								"author":  "马库斯",
								"content": "经济危机简明读本",
								"extra":   map[string]any{"enid": "eb_crisis", "image": "http://piccdn2.umiwi.com/img/eb.jpg", "recommend_score": "4.7"},
							},
						},
					},
					{
						"type": 6301,
						"list": []map[string]any{
							{
								"type":  6301,
								"title": "话题不应混入商品列表",
								"extra": map[string]any{"enid": "topic_1"},
							},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	cli := New(CookieOptions{}).SetBaseURL(ts.URL)

	hot, err := cli.SearchHot()
	if err != nil {
		t.Fatalf("SearchHot: %v", err)
	}
	if len(hot) != 3 || hot[0] != "文明之旅" || hot[1] != "AI 学习圈" || hot[2] != "自洽大脑" {
		t.Fatalf("unexpected hot words: %+v", hot)
	}

	items, err := cli.SearchSuggest("经济学", 10)
	if err != nil {
		t.Fatalf("SearchSuggest: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 filtered items (course, odob, ebook), got %d: %+v", len(items), items)
	}
	if items[0].Title != "薛兆丰的经济学课" || items[0].Kind != "course" {
		t.Fatalf("highlight tags not stripped: %+v", items[0])
	}
	if items[1].Kind != "odob" || items[1].Author != "白洁解读" {
		t.Fatalf("odob suggest mapping mismatch: %+v", items[1])
	}
	if items[2].Kind != "ebook" || items[2].Score != "4.7" || !strings.HasPrefix(items[2].Cover, "https://") {
		t.Fatalf("ebook suggest mapping mismatch: %+v", items[2])
	}
}

func TestOdobAudioDetailDualIDAndEbookComments(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pc/odob/pc/audio/detail":
			if r.URL.Query().Get("topic_id_str") == "topic_abc" {
				writeEnvelope(w, 0, "", map[string]any{
					"detail": map[string]any{
						"audio_id":        "alias_xyz",
						"topic_encode_id": "topic_abc",
						"title":           "《自洽大脑》| 方希解读",
						"icon":            "https://piccdn3.umiwi.com/img/b.jpg",
						"duration":        1828,
						"audio_price":     "4.99",
						"audio_summary":   "大脑里没有指挥中心",
						"publish_time":    1770000000,
						"agency_detail": map[string]any{
							"qcg_member_name":   "方希",
							"intro":             "资深出版人",
							"qcg_member_avatar": "https://piccdn3.umiwi.com/img/a.png",
						},
						"topic_summary": []map[string]any{
							{"title": "你将听到", "sub_title": "1. 大脑如何做决策\n2. 如何与焦虑协作"},
						},
					},
				})
				return
			}
			writeEnvelope(w, 0, "", map[string]any{"detail": map[string]any{}})
		case "/pc/odob/pc/audio/detail/alias":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req["alias_id"] == "alias_xyz" {
				writeEnvelope(w, 0, "", map[string]any{
					"audio_detail": map[string]any{
						"alias_id":        "alias_xyz",
						"topic_encode_id": "topic_abc",
						"title":           "《自洽大脑》| 方希解读",
						"duration":        1828,
						"mp3_play_url":    "https://cdn.dedao.cn/odob/master.m3u8",
						"trial_duration":  300,
					},
				})
				return
			}
			writeEnvelope(w, 0, "", map[string]any{})
		case "/pc/bauhinia/pc/article/info":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req["audio_alias_id"] == "alias_xyz" {
				writeEnvelope(w, 0, "", map[string]any{
					"class_enid":       "topic_abc",
					"article_title":    "《自洽大脑》| 方希解读",
					"dd_article_token": "tok_odob_1",
				})
				return
			}
			writeEnvelope(w, 1001, "invalid alias", nil)
		case "/pc/ddarticle/v1/article/get/v2":
			writeEnvelope(w, 0, "", map[string]any{
				"content": `[{"type":"paragraph","text":"大脑并非铁板一块，而是一套协作系统。"}]`,
			})
		case "/pc/ebook2/v1/pc/detail":
			writeEnvelope(w, 0, "", map[string]any{
				"enid":             "eb_brain",
				"operating_title":  "自洽大脑",
				"book_author":      "[英] 保罗·戈德史密斯",
				"cover":            "http://piccdn3.umiwi.com/img/eb.png",
				"book_intro":       "理解大脑机制，提升幸福感。",
				"publish_time":     "2026-04-01",
				"count":            182579,
				"current_price":    "48.30",
				"product_score":    "4.7",
				"douban_score":     "8.1",
				"is_vip_book":      1,
				"can_trial_read":   true,
				"press":            map[string]any{"name": "中信出版集团"},
				"catalog_list":     []map[string]any{{"level": 0, "text": "引言 现代世界中的古老大脑", "href": "Chapter1#top", "playOrder": 1}},
			})
		case "/pc/ebook2/v1/comment/list":
			writeEnvelope(w, 0, "", map[string]any{
				"total":       2,
				"ebook_score": map[string]any{"average_score": "4.7", "total": "19"},
				"list": []map[string]any{
					{
						"note_id_hazy": "cmt_1",
						"note_title":   "别再用意志力打仗了",
						"note_line":    "温和而务实的神经可塑性指南。",
						"create_time":  1778947505,
						"notes_owner":  map[string]any{"name": "书友甲", "avatar": "http://piccdn3.umiwi.com/u1.jpg"},
						"notes_count":  map[string]any{"like_count": 7},
						"extra":        map[string]any{"score_str": "5"},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	cli := New(CookieOptions{}).SetBaseURL(ts.URL)

	// 1. 传 topic_encode_id (id_out)
	od1, err := cli.OdobAudioDetail("topic_abc")
	if err != nil {
		t.Fatalf("OdobAudioDetail(topic_abc): %v", err)
	}
	if od1.AliasID != "alias_xyz" || od1.Author != "方希" || od1.MP3PlayURL == "" || !strings.Contains(od1.Intro, "你将听到") {
		t.Fatalf("unexpected OdobDetail from topic_id: %+v", od1)
	}

	// 2. 传 alias_id 反查公开介绍
	od2, err := cli.OdobAudioDetail("alias_xyz")
	if err != nil {
		t.Fatalf("OdobAudioDetail(alias_xyz): %v", err)
	}
	if od2.Enid != "topic_abc" || od2.Author != "方希" || od2.Duration != 1828 {
		t.Fatalf("unexpected OdobDetail from alias_id: %+v", od2)
	}

	// 3. Lesson(2, topic_abc) 自动反查 alias_xyz 并获取文稿与音频
	lc, err := cli.Lesson(2, "topic_abc")
	if err != nil {
		t.Fatalf("Lesson(2, topic_abc): %v", err)
	}
	if len(lc.Blocks) != 1 || lc.Audio == nil || lc.Audio.MP3PlayURL == "" {
		t.Fatalf("expected blocks and audio for Lesson(2, topic_abc): %+v", lc)
	}

	// 4. EbookDetail 完整字段 + EbookComments note_line/note_title 解析
	ed, err := cli.EbookDetail("eb_brain")
	if err != nil {
		t.Fatalf("EbookDetail: %v", err)
	}
	if ed.Publisher != "中信出版集团" || ed.Score != "4.7" || ed.DoubanScore != "8.1" || ed.PriceDesc != "¥48.30" || !ed.IsVip || !ed.CanTrialRead {
		t.Fatalf("unexpected EbookDetail: %+v", ed)
	}
	cp, err := cli.EbookComments("eb_brain", 1, 10)
	if err != nil {
		t.Fatalf("EbookComments: %v", err)
	}
	if len(cp.List) != 1 || cp.List[0].Score != "5" || cp.List[0].Title != "别再用意志力打仗了" || cp.List[0].Content != "温和而务实的神经可塑性指南。" {
		t.Fatalf("unexpected EbookComments: %+v", cp)
	}
}

func TestOdobManuscriptFlagsAndDdArticleIDFallback(t *testing.T) {
	manuscriptAST := `[
		{"type":"header","level":2,"text":"第一部分：为什么大脑没有总司令"},
		{"type":"paragraph","text":"我们总以为理智可以随时命令情绪，但神经科学告诉我们，大脑是一群模块协同谈判的议会。"},
		{"type":"elite","text":"划重点：自洽不是消灭冲突，而是让不同脑区达成动态协作。"}
	]`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hasVIP := strings.Contains(r.Header.Get("Cookie"), "GAT=vip_cookie")
		switch r.URL.Path {
		case "/pc/odob/pc/audio/detail":
			tid := r.URL.Query().Get("topic_id_str")
			switch tid {
			case "topic_vip":
				writeEnvelope(w, 0, "", map[string]any{
					"detail": map[string]any{
						"alias_id":        "alias_vip_real",
						"audio_id":        "legacy_audio_id",
						"topic_encode_id": "topic_vip",
						"title":           "《自洽大脑》｜方希解读",
						"icon":            "https://piccdn2.umiwi.com/brain.jpg",
						"duration":        1820,
						"audio_summary":   "公开导读简介：如何与大脑和解",
						"agency_detail":   map[string]any{"qcg_member_name": "方希"},
						"topic_summary": []map[string]any{
							{"title": "你将听到", "sub_title": "1. 情绪脑与理性脑\n2. 建立内在自洽"},
						},
					},
				})
			case "topic_ddid_only":
				writeEnvelope(w, 0, "", map[string]any{
					"detail": map[string]any{
						"alias_id":        "alias_ddid_only",
						"topic_encode_id": "topic_ddid_only",
						"title":           "《心流》解读",
						"duration":        1500,
						"dd_article_id":   "hazy_dd_9988",
					},
				})
			default:
				writeEnvelope(w, 0, "", map[string]any{"detail": map[string]any{}})
			}

		case "/pc/odob/pc/audio/detail/alias":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch body["alias_id"] {
			case "alias_vip_real":
				writeEnvelope(w, 0, "", map[string]any{
					"audio_detail": map[string]any{
						"topic_encode_id": "topic_vip",
						"alias_id":        "alias_vip_real",
						"title":           "《自洽大脑》｜方希解读",
						"duration":        1820,
						"reader_name":     "方希",
						"mp3_play_url":    "https://cdn.example.com/brain.m3u8",
					},
				})
			case "alias_ddid_only":
				writeEnvelope(w, 0, "", map[string]any{
					"audio_detail": map[string]any{
						"topic_encode_id": "topic_ddid_only",
						"alias_id":        "alias_ddid_only",
						"title":           "《心流》解读",
						"duration":        1500,
						"dd_article_id":   "hazy_dd_9988",
						"mp3_play_url":    "https://cdn.example.com/flow.m3u8",
					},
				})
			default:
				writeEnvelope(w, 0, "", map[string]any{"audio_detail": map[string]any{}})
			}

		case "/pc/bauhinia/pc/article/info":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch body["audio_alias_id"] {
			case "alias_vip_real":
				tok := ""
				if hasVIP {
					tok = "tok_full_manuscript"
				}
				writeEnvelope(w, 0, "", map[string]any{
					"class_enid":       "topic_vip",
					"article_title":    "《自洽大脑》｜方希解读",
					"dd_article_token": tok,
					"audio": map[string]any{
						"alias_id":     "alias_vip_real",
						"title":        "《自洽大脑》｜方希解读",
						"mp3_play_url": "https://cdn.example.com/brain.m3u8",
						"duration":     1820,
						"reader_name":  "方希",
					},
				})
			case "alias_ddid_only":
				// 无 dd_article_token，仅有 dd_article_id_str
				writeEnvelope(w, 0, "", map[string]any{
					"class_enid":        "topic_ddid_only",
					"article_title":     "《心流》解读",
					"dd_article_id_str": "hazy_dd_9988",
				})
			default:
				writeEnvelope(w, -1, "not found", map[string]any{})
			}

		case "/pc/ddarticle/v1/article/get/v2":
			q := r.URL.Query()
			if q.Get("token") == "tok_full_manuscript" {
				writeEnvelope(w, 0, "", map[string]any{"content": manuscriptAST})
				return
			}
			if q.Get("article_id_hazy") == "hazy_dd_9988" && q.Get("product_type") == "2" {
				writeEnvelope(w, 0, "", map[string]any{"content": manuscriptAST})
				return
			}
			writeEnvelope(w, -1, "no legal", map[string]any{})

		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	// 1. 匿名客户端：rawOdobTopicDetailResp 优先取 alias_id ("alias_vip_real")，无 token 时退回公开导读摘要并标记 IsSummaryFallback=true
	anonCli := New(CookieOptions{}).SetBaseURL(ts.URL)
	anonLC, err := anonCli.Lesson(2, "topic_vip")
	if err != nil {
		t.Fatalf("anon Lesson(2, topic_vip): %v", err)
	}
	if anonLC.HasFullManuscript || !anonLC.IsSummaryFallback || anonLC.ResolvedAliasID != "alias_vip_real" {
		t.Fatalf("expected summary fallback flags on anon odob, got %+v", anonLC)
	}

	// 2. 已登录 VIP 客户端：无论传 topic_encode_id 还是 alias_id 均拿到完整听书逐字文稿 AST
	vipCli := New(CookieOptions{GAT: "vip_cookie"}).SetBaseURL(ts.URL)
	for _, id := range []string{"topic_vip", "alias_vip_real"} {
		lc, err := vipCli.Lesson(2, id)
		if err != nil {
			t.Fatalf("vip Lesson(2, %s): %v", id, err)
		}
		if !lc.HasFullManuscript || lc.IsSummaryFallback || len(lc.Blocks) != 3 || lc.Blocks[2].Type != "elite" {
			t.Fatalf("expected full manuscript AST for %s, got hasFull=%v fallback=%v blocks=%d", id, lc.HasFullManuscript, lc.IsSummaryFallback, len(lc.Blocks))
		}
	}

	// 3. token 为空但存在 dd_article_id 时，自动走 article_id_hazy + product_type=2 兜底提取完整文稿
	ddLC, err := vipCli.Lesson(2, "topic_ddid_only")
	if err != nil {
		t.Fatalf("Lesson(2, topic_ddid_only): %v", err)
	}
	if !ddLC.HasFullManuscript || ddLC.IsSummaryFallback || len(ddLC.Blocks) != 3 {
		t.Fatalf("expected article_id_hazy fallback full manuscript, got %+v", ddLC)
	}
}

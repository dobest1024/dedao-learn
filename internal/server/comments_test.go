package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"dedao-learn/internal/config"
	"dedao-learn/internal/db"
	"dedao-learn/internal/dedao"
)

func setupCommentsTestServer(t *testing.T, loggedIn bool, inLibrary bool) (*Server, *httptest.Server, *int, *[]map[string]any) {
	t.Helper()
	var mu sync.Mutex
	listHits := 0
	var listBodies []map[string]any

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		writeEnv := func(c any) {
			_ = json.NewEncoder(w).Encode(map[string]any{"h": map[string]any{"c": 0, "e": ""}, "c": c})
		}

		switch r.URL.Path {
		case "/pc/ledgers/notes/article_comment_list":
			mu.Lock()
			listHits++
			listBodies = append(listBodies, body)
			isNew, _ := body["is_new"].(bool)
			mu.Unlock()
			if !isNew {
				writeEnv(map[string]any{
					"total":   10,
					"is_more": 0,
					"list": []map[string]any{
						{
							"note_id_hazy": "elite_1",
							"note":         "精选留言内容",
							"state":        6,
							"create_time":  1700000100,
							"notes_owner":  map[string]any{"name": "同学A", "avatar": "https://piccdn2.umiwi.com/a.jpg", "uid_hazy": "u_a"},
							"notes_count":  map[string]any{"like_count": 20, "comment_count": 2},
							"extra":        map[string]any{"images": []string{`{"url":"https://piccdn.umiwi.com/img1.jpg","width":800,"height":600}`}},
						},
					},
				})
			} else {
				writeEnv(map[string]any{
					"total":   10,
					"is_more": 1,
					"list": []map[string]any{
						{
							"note_id_hazy": "all_1",
							"note":         "全部留言内容",
							"state":        5,
							"create_time":  1700000200,
							"notes_owner":  map[string]any{"name": "同学B", "avatar": "https://piccdn2.umiwi.com/b.jpg", "uid_hazy": "u_b"},
							"notes_count":  map[string]any{"like_count": 3, "comment_count": 0},
						},
					},
				})
			}
		case "/pc/ledgers/notes/article_user_comment_list":
			writeEnv(map[string]any{
				"list": []map[string]any{
					{"note_id_hazy": "mine_1", "note": "我的旧留言", "state": 5, "create_time": 1700000050, "notes_owner": map[string]any{"name": "我", "avatar": "https://piccdn2.umiwi.com/me.jpg"}},
				},
			})
		case "/api/pc/ledgers/discuss/create":
			if r.Header.Get("Xi-Csrf-Token") == "" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			writeEnv(map[string]any{
				"note_id_hazy": "created_1",
				"note":         body["note"],
				"state":        body["state"],
				"is_from_me":   1,
				"create_time":  1700000500,
			})
		case "/pc/ledgers/notes/note_like_unlike":
			writeEnv(map[string]any{"is_like": body["is_like"]})
		case "/api/pc/ledgers/notes/destory":
			writeEnv(map[string]any{"note_id_hazy": body["note_id_hazy"]})
		case "/pc/ledgers/report/get":
			writeEnv(map[string]any{"reason": []map[string]any{{"type": 1, "info": "广告", "isOther": false}}})
		case "/pc/ledgers/report/create":
			writeEnv(map[string]any{"status": 1})
		case "/pc/ledgers/friendship/create", "/pc/ledgers/friendship/destroy":
			writeEnv(map[string]any{"target_id_hazy": body["target_id_hazy"]})
		case "/api/pc/ledgers/topic/select":
			writeEnv(map[string]any{"user_recent_topics": []map[string]any{{"topic_id_hazy": "t1", "name": "#思考", "notes_count": 10}}})
		case "/api/search/v2/pc/searchtopic":
			writeEnv(map[string]any{"list": []map[string]any{{"title": "读书", "extra": map[string]any{"enid": "t2", "notes_count": 5}}}})
		case "/pc/ledgers/comment/list_v2":
			writeEnv(map[string]any{
				"total": 1, "is_more": false, "max_id_and_timestamp": "",
				"comment_reply_list": []map[string]any{
					{"comment": map[string]any{"id_hazy": "r1", "content": "赞同", "create_time": 1700000300, "user": map[string]any{"name": "丙", "avatar": "https://piccdn2.umiwi.com/c.jpg"}}},
				},
			})
		default:
			t.Errorf("unexpected upstream path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(upstream.Close)

	dir := t.TempDir()
	if loggedIn {
		st, err := config.OpenSession(dir)
		if err != nil {
			t.Fatal(err)
		}
		err = st.Upsert(config.Account{
			UIDHazy: "u_me",
			Name:    "测试读者",
			Avatar:  "https://piccdn2.umiwi.com/me.jpg",
			Cookies: dedao.CookieOptions{GAT: "TEST_GAT_DUMMY", CsrfToken: "TEST_CSRF_DUMMY"},
		}, true)
		if err != nil {
			t.Fatal(err)
		}
	}

	backend, err := NewDedaoBackend(dir)
	if err != nil {
		t.Fatal(err)
	}
	backend.SetBaseURLForTest(upstream.URL)

	srv, err := New(Config{
		DataDir:                      dir,
		Backend:                      backend,
		AllowLoopbackUpstreamForTest: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	// 写入课程与单讲记录，用于验证已购/未购判定
	prod := db.Product{
		Enid:     "course_1",
		Category: "bauhinia",
		Kind:     "course",
		Title:    "测试课程",
	}
	if inLibrary {
		if err := srv.db.UpsertProduct(prod); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := srv.db.UpsertCatalogProduct(prod); err != nil {
			t.Fatal(err)
		}
	}
	if err := srv.db.SyncCourseArticles("course_1", []db.ArticleRow{{
		Kind:        "course",
		Enid:        "art_1",
		ProductEnid: "course_1",
		Title:       "第一讲",
	}}); err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return srv, ts, &listHits, &listBodies
}

func TestCommentsTabsCacheProxyAndPermissions(t *testing.T) {
	// 1. 匿名用户：tab=elite / tab=all 各自缓存、头像与配图走 /api/img 代理、canPost=false
	_, tsAnon, hitsAnon, bodiesAnon := setupCommentsTestServer(t, false, false)

	code, body, _ := apiCall(t, tsAnon.URL, http.MethodGet, "/api/lesson/course/art_1/comments?tab=elite&page=1", nil)
	if code != http.StatusOK {
		t.Fatalf("GET elite comments: %d %+v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["canPost"].(bool) || data["postHint"].(string) != "登录后可发表评论" {
		t.Fatalf("unexpected anon canPost: %+v", data)
	}
	if data["total"].(float64) != 1 {
		t.Fatalf("expected elite single-page total=1, got %v", data["total"])
	}
	list := data["list"].([]any)
	first := list[0].(map[string]any)
	if !strings.HasPrefix(first["avatar"].(string), "/api/img?u=") {
		t.Fatalf("avatar not proxied: %v", first["avatar"])
	}
	imgs := first["images"].([]any)
	if len(imgs) != 1 || !strings.HasPrefix(imgs[0].(map[string]any)["url"].(string), "/api/img?u=") {
		t.Fatalf("comment image not proxied: %+v", imgs)
	}

	// 同参数第二次命中 SQLite 缓存
	code, _, _ = apiCall(t, tsAnon.URL, http.MethodGet, "/api/lesson/course/art_1/comments?tab=elite&page=1", nil)
	if code != http.StatusOK || *hitsAnon != 1 {
		t.Fatalf("expected cache hit (hits=1), got hits=%d", *hitsAnon)
	}

	// 切到 tab=all&sort=create&onlyReplied=1 不复用 elite 缓存，且正确传递上游参数
	code, body, _ = apiCall(t, tsAnon.URL, http.MethodGet, "/api/lesson/course/art_1/comments?tab=all&sort=create&onlyReplied=1&page=1", nil)
	if code != http.StatusOK || *hitsAnon != 2 {
		t.Fatalf("expected cache miss for all tab (hits=2), got code=%d hits=%d", code, *hitsAnon)
	}
	lastReq := (*bodiesAnon)[1]
	if lastReq["is_new"] != true || lastReq["sort_by"] != "create" || lastReq["only_replied"] != true {
		t.Fatalf("unexpected upstream params: %+v", lastReq)
	}

	// 匿名发表返回 401
	code, body, _ = apiCall(t, tsAnon.URL, http.MethodPost, "/api/lesson/course/art_1/comments", map[string]any{"content": "hello"})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for anon post, got %d %+v", code, body)
	}

	// 2. 已登录但未购课程：canPost=false，发表返回 403 forbidden
	_, tsUnbought, _, _ := setupCommentsTestServer(t, true, false)
	code, body, _ = apiCall(t, tsUnbought.URL, http.MethodGet, "/api/lesson/course/art_1/comments?tab=all", nil)
	if code != http.StatusOK {
		t.Fatalf("GET unbought comments: %d", code)
	}
	if body["data"].(map[string]any)["canPost"].(bool) {
		t.Fatal("expected canPost=false for unbought course")
	}
	code, body, _ = apiCall(t, tsUnbought.URL, http.MethodPost, "/api/lesson/course/art_1/comments", map[string]any{"content": "hello"})
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 for unbought post, got %d %+v", code, body)
	}
}

func TestCommentsWriteFlowsRateLimitAndCacheInvalidation(t *testing.T) {
	_, ts, hits, _ := setupCommentsTestServer(t, true, true)

	// 先拉取 all 列表写入缓存
	code, body, _ := apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/art_1/comments?tab=all&page=1", nil)
	if code != http.StatusOK || !body["data"].(map[string]any)["canPost"].(bool) || *hits != 1 {
		t.Fatalf("initial GET failed: code=%d hits=%d body=%+v", code, *hits, body)
	}

	// 空内容 -> 400
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/lesson/course/art_1/comments", map[string]any{"content": "   "})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty content, got %d", code)
	}

	// 超过 5000 字 -> 400
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/lesson/course/art_1/comments", map[string]any{"content": strings.Repeat("字", 5001)})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 for >5000 runes, got %d", code)
	}

	// 正常发表 -> 200，返回 isMine:true 且清除 lesson_comments 缓存
	code, body, _ = apiCall(t, ts.URL, http.MethodPost, "/api/lesson/course/art_1/comments", map[string]any{"content": "非常精彩", "public": true})
	if code != http.StatusOK {
		t.Fatalf("POST comment failed: %d %+v", code, body)
	}
	created := body["data"].(map[string]any)
	if created["id"] != "created_1" || !created["isMine"].(bool) || !strings.HasPrefix(created["avatar"].(string), "/api/img?u=") {
		t.Fatalf("unexpected created comment: %+v", created)
	}

	// 缓存应已清除，再次 GET 会重新请求上游 (hits=2)
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/art_1/comments?tab=all&page=1", nil)
	if code != http.StatusOK || *hits != 2 {
		t.Fatalf("expected cache invalidated after post (hits=2), got code=%d hits=%d", code, *hits)
	}

	// 10 秒内再次发表 -> 429 rate_limited
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/lesson/course/art_1/comments", map[string]any{"content": "重复点击"})
	if code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 for rapid repost, got %d", code)
	}

	// 点赞 + 1s 限流
	code, body, _ = apiCall(t, ts.URL, http.MethodPost, "/api/comments/elite_1/like", map[string]any{"like": true})
	if code != http.StatusOK || !body["data"].(map[string]any)["liked"].(bool) {
		t.Fatalf("like failed: %d %+v", code, body)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/comments/elite_1/like", map[string]any{"like": false})
	if code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 for rapid like, got %d", code)
	}

	// 关注 + 1s 限流
	code, body, _ = apiCall(t, ts.URL, http.MethodPost, "/api/users/u_a/follow", map[string]any{"follow": true})
	if code != http.StatusOK || !body["data"].(map[string]any)["follow"].(bool) {
		t.Fatalf("follow failed: %d %+v", code, body)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/users/u_a/follow", map[string]any{"follow": false})
	if code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 for rapid follow, got %d", code)
	}

	// 删除自己的留言 -> 200 并清缓存
	code, _, _ = apiCall(t, ts.URL, http.MethodDelete, "/api/comments/created_1?kind=course&enid=art_1", nil)
	if code != http.StatusOK {
		t.Fatalf("delete failed: %d", code)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/art_1/comments?tab=all&page=1", nil)
	if code != http.StatusOK || *hits != 3 {
		t.Fatalf("expected cache invalidated after delete (hits=3), got code=%d hits=%d", code, *hits)
	}

	// 举报原因 / 举报 / 话题 / 楼中楼 / 我的留言
	code, body, _ = apiCall(t, ts.URL, http.MethodGet, "/api/comments/report-reasons", nil)
	if code != http.StatusOK || len(body["data"].([]any)) != 1 {
		t.Fatalf("report reasons failed: %d %+v", code, body)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/comments/elite_1/report", map[string]any{"info": "", "authorUid": "u_a"})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty report info, got %d", code)
	}
	code, _, _ = apiCall(t, ts.URL, http.MethodPost, "/api/comments/elite_1/report", map[string]any{"info": "广告", "authorUid": "u_a"})
	if code != http.StatusOK {
		t.Fatalf("report failed: %d", code)
	}
	code, body, _ = apiCall(t, ts.URL, http.MethodGet, "/api/comments/topics", nil)
	if code != http.StatusOK || len(body["data"].([]any)) != 1 {
		t.Fatalf("recent topics failed: %d %+v", code, body)
	}
	code, body, _ = apiCall(t, ts.URL, http.MethodGet, "/api/comments/topics?q=读书", nil)
	if code != http.StatusOK || len(body["data"].([]any)) != 1 {
		t.Fatalf("search topics failed: %d %+v", code, body)
	}
	code, body, _ = apiCall(t, ts.URL, http.MethodGet, "/api/comments/elite_1/replies", nil)
	if code != http.StatusOK {
		t.Fatalf("replies failed: %d %+v", code, body)
	}
	rList := body["data"].(map[string]any)["list"].([]any)
	if len(rList) != 1 || !strings.HasPrefix(rList[0].(map[string]any)["avatar"].(string), "/api/img?u=") {
		t.Fatalf("reply avatar not proxied: %+v", rList)
	}
	code, body, _ = apiCall(t, ts.URL, http.MethodGet, "/api/lesson/course/art_1/comments/mine", nil)
	if code != http.StatusOK || len(body["data"].(map[string]any)["list"].([]any)) != 1 {
		t.Fatalf("mine comments failed: %d %+v", code, body)
	}
}

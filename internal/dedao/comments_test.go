package dedao

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestArticleCommentListAndParsing(t *testing.T) {
	var gotBodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pc/ledgers/notes/article_comment_list" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		var b map[string]any
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			t.Fatal(err)
		}
		gotBodies = append(gotBodies, b)
		writeEnvelope(w, 0, "", map[string]any{
			"total":   15,
			"is_more": 1,
			"list": []map[string]any{
				{
					"note_id_hazy":       "note_elite_1",
					"note":               "深度思考",
					"state":              6,
					"is_from_me":         0,
					"is_like":            true,
					"create_time":        1700000100000,
					"comment_reply":      "写得很好",
					"comment_reply_time": 1700000200,
					"comment_reply_user": map[string]any{"name": "讲师甲"},
					"notes_owner": map[string]any{
						"name":     "同学A",
						"avatar":   "https://piccdn2.umiwi.com/avatar/a.jpg",
						"uid_hazy": "u_a",
						"Vinfo":    "工程师",
						"isV":      2,
						"follow":   1,
					},
					"notes_count": map[string]any{"like_count": 18, "comment_count": 3},
					"extra": map[string]any{
						"images": []string{
							`{"url":"https://piccdn.umiwi.com/img/1.jpg","width":1440,"height":2560}`,
						},
					},
					"notes_topic_info": map[string]any{
						"notes_topic_id_hazy":    "tp_1",
						"notes_topic_name":       "读书笔记",
						"is_topic_notes_elected": false,
					},
				},
			},
		})
	}))
	defer srv.Close()

	cli := New(CookieOptions{}).SetBaseURL(srv.URL)
	cp, err := cli.ArticleCommentList(CommentListQuery{
		Enid:        "art_1",
		Elite:       true,
		SortBy:      "like",
		OnlyReplied: false,
		Page:        1,
		Limit:       20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(cp.List) != 1 || cp.Total != 15 || !cp.HasMore {
		t.Fatalf("unexpected page: %+v", cp)
	}
	c := cp.List[0]
	if c.ID != "note_elite_1" || !c.IsElite || !c.IsLiked || c.Likes != 18 || c.ReplyCount != 3 || !c.IsV || c.Follow != 1 || c.AuthorTag != "工程师" {
		t.Fatalf("unexpected comment fields: %+v", c)
	}
	if c.CreateTime != 1700000100 || c.Reply != "写得很好" || c.ReplyAuthor != "讲师甲" {
		t.Fatalf("unexpected reply/time: %+v", c)
	}
	if len(c.Images) != 1 || c.Images[0].URL != "https://piccdn.umiwi.com/img/1.jpg" || c.Images[0].Width != 1440 {
		t.Fatalf("unexpected images: %+v", c.Images)
	}
	if c.TopicID != "tp_1" || c.TopicName != "读书笔记" {
		t.Fatalf("unexpected topic: %+v", c)
	}
	if gotBodies[0]["is_new"] != false || gotBodies[0]["sort_by"] != "like" || gotBodies[0]["only_replied"] != false {
		t.Fatalf("unexpected elite request body: %+v", gotBodies[0])
	}

	_, err = cli.ArticleCommentList(CommentListQuery{
		Enid:        "art_1",
		Elite:       false,
		SortBy:      "create",
		OnlyReplied: true,
		Page:        2,
		Limit:       10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotBodies[1]["is_new"] != true || gotBodies[1]["sort_by"] != "create" || gotBodies[1]["only_replied"] != true {
		t.Fatalf("unexpected all request body: %+v", gotBodies[1])
	}
}

func TestCommentWriteHeadersAndRedaction(t *testing.T) {
	const fakeCsrf = "FAKE_CSRF_TEST_VAL_999"
	const fakeToken = "FAKE_TOKEN_TEST_VAL_888"
	const fakeGAT = "FAKE_GAT_TEST_VAL_777"

	var lastHeader http.Header
	var lastPath string
	var lastBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastPath = r.URL.Path
		lastHeader = r.Header.Clone()
		lastBody = map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&lastBody)

		switch r.URL.Path {
		case "/api/pc/ledgers/discuss/create":
			writeEnvelope(w, 0, "", map[string]any{
				"note_id_hazy": "new_note_1",
				"note":         lastBody["note"],
				"state":        lastBody["state"],
				"is_from_me":   1,
				"create_time":  1700001000,
			})
		default:
			writeEnvelope(w, 0, "", map[string]any{"status": 1})
		}
	}))
	defer srv.Close()

	// 未登录拒绝写接口
	anon := New(CookieOptions{}).SetBaseURL(srv.URL)
	if _, err := anon.CreateComment(CreateCommentInput{DetailEnid: "art_1", Content: "hi"}); err == nil {
		t.Fatal("expected unauthorized for anon CreateComment")
	}

	// CookieOptions.String 不得泄露任何明文值
	opts := CookieOptions{GAT: fakeGAT, CsrfToken: fakeCsrf, Token: fakeToken}
	redacted := opts.String()
	for _, secret := range []string{fakeGAT, fakeCsrf, fakeToken} {
		if strings.Contains(redacted, secret) {
			t.Fatalf("CookieOptions.String leaked secret: %s", redacted)
		}
	}

	cli := New(opts).SetBaseURL(srv.URL)
	cm, err := cli.CreateComment(CreateCommentInput{
		DetailEnid: "art_xyz",
		Content:    "很有启发的一讲",
		Private:    false,
		TopicID:    "tp_9",
	})
	if err != nil {
		t.Fatal(err)
	}
	if lastPath != "/api/pc/ledgers/discuss/create" {
		t.Fatalf("unexpected path: %s", lastPath)
	}
	if lastHeader.Get("Xi-Csrf-Token") != fakeCsrf {
		t.Fatalf("expected Xi-Csrf-Token=%q, got %q", fakeCsrf, lastHeader.Get("Xi-Csrf-Token"))
	}
	if lastHeader.Get("Origin") != "https://www.dedao.cn" || lastHeader.Get("Referer") != "https://www.dedao.cn/course/article?id=art_xyz" {
		t.Fatalf("unexpected origin/referer: %q / %q", lastHeader.Get("Origin"), lastHeader.Get("Referer"))
	}
	if lastBody["state"] != float64(CommentStatePublic) || lastBody["notes_topic_id_hazy"] != "tp_9" {
		t.Fatalf("unexpected create body: %+v", lastBody)
	}
	if cm.ID != "new_note_1" || !cm.IsMine || cm.IsPrivate {
		t.Fatalf("unexpected created comment: %+v", cm)
	}

	// 私密 + csrfToken 缺失回退 token
	cliFallback := New(CookieOptions{GAT: fakeGAT, Token: fakeToken}).SetBaseURL(srv.URL)
	cmPriv, err := cliFallback.CreateComment(CreateCommentInput{DetailEnid: "art_xyz", Content: "私密笔记", Private: true})
	if err != nil {
		t.Fatal(err)
	}
	if lastHeader.Get("Xi-Csrf-Token") != fakeToken {
		t.Fatalf("expected fallback Xi-Csrf-Token=%q, got %q", fakeToken, lastHeader.Get("Xi-Csrf-Token"))
	}
	if lastBody["state"] != float64(CommentStatePrivate) || !cmPriv.IsPrivate {
		t.Fatalf("expected private comment, body=%+v cm=%+v", lastBody, cmPriv)
	}

	// 点赞 / 取消点赞 / 关注 / 取关 / 删除 / 举报
	if err := cli.LikeComment("n1", true); err != nil || lastPath != "/pc/ledgers/notes/note_like_unlike" || lastBody["is_like"] != float64(1) {
		t.Fatalf("like failed: err=%v path=%s body=%+v", err, lastPath, lastBody)
	}
	if err := cli.LikeComment("n1", false); err != nil || lastBody["is_like"] != float64(0) {
		t.Fatalf("unlike failed: err=%v body=%+v", err, lastBody)
	}
	if err := cli.FollowUser("u2", true); err != nil || lastPath != "/pc/ledgers/friendship/create" || lastBody["target_id_hazy"] != "u2" {
		t.Fatalf("follow failed: err=%v path=%s body=%+v", err, lastPath, lastBody)
	}
	if err := cli.FollowUser("u2", false); err != nil || lastPath != "/pc/ledgers/friendship/destroy" {
		t.Fatalf("unfollow failed: err=%v path=%s", err, lastPath)
	}
	if err := cli.DeleteComment("n1", "art_xyz"); err != nil || lastPath != "/api/pc/ledgers/notes/destory" || lastBody["note_id_hazy"] != "n1" {
		t.Fatalf("delete failed: err=%v path=%s body=%+v", err, lastPath, lastBody)
	}
	if err := cli.ReportComment("n1", "u2", "广告垃圾"); err != nil || lastPath != "/pc/ledgers/report/create" || lastBody["source_type"] != float64(63) {
		t.Fatalf("report failed: err=%v path=%s body=%+v", err, lastPath, lastBody)
	}
}

func TestCommentReadHelpers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pc/ledgers/notes/article_user_comment_list":
			writeEnvelope(w, 0, "", map[string]any{
				"list": []map[string]any{{"note_id_hazy": "mine_1", "note": "我的留言", "state": 3}},
			})
		case "/pc/ledgers/comment/list_v2":
			writeEnvelope(w, 0, "", map[string]any{
				"total":                2,
				"is_more":              false,
				"max_id_and_timestamp": "cur_1",
				"comment_reply_list": []map[string]any{
					{
						"comment": map[string]any{
							"id_hazy":     "r_1",
							"content":     "同感",
							"create_time": 1700000300,
							"user":        map[string]any{"name": "乙", "avatar": "https://img/b.jpg", "uid_hazy": "u_b"},
						},
						"total_reply": 1,
						"reply_list": []map[string]any{
							{
								"id_hazy":     "r_1_1",
								"content":     "谢谢",
								"create_time": 1700000400,
								"user":        map[string]any{"name": "甲", "uid_hazy": "u_a"},
								"origin_user": map[string]any{"name": "乙", "uid_hazy": "u_b"},
							},
						},
					},
				},
			})
		case "/pc/ledgers/report/get":
			writeEnvelope(w, 0, "", map[string]any{
				"reason": []map[string]any{
					{"type": 1, "info": "广告垃圾", "isOther": false},
					{"type": 9, "info": "其他", "isOther": true},
				},
			})
		case "/api/pc/ledgers/topic/select":
			writeEnvelope(w, 0, "", map[string]any{
				"user_recent_topics": []map[string]any{{"topic_id_hazy": "t1", "name": "#每日思考", "notes_count": 100}},
				"topics":             []map[string]any{{"topic_id_hazy": "t1", "name": "每日思考"}, {"topic_id_hazy": "t2", "name": "读书心得"}},
			})
		case "/api/search/v2/pc/searchtopic":
			writeEnvelope(w, 0, "", map[string]any{
				"list": []map[string]any{
					{"title": "<em>得到</em>笔记", "content": "简介", "extra": map[string]any{"enid": "t3", "notes_count": 55}},
				},
			})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	cli := New(CookieOptions{}).SetBaseURL(srv.URL)
	mine, err := cli.MyArticleComments("art_1")
	if err != nil || len(mine) != 1 || !mine[0].IsMine || !mine[0].IsPrivate {
		t.Fatalf("mine failed: err=%v list=%+v", err, mine)
	}
	rp, err := cli.CommentReplies("n1", "", 20)
	if err != nil || len(rp.List) != 1 || len(rp.List[0].Replies) != 1 || rp.List[0].Replies[0].ReplyTo != "乙" {
		t.Fatalf("replies failed: err=%v rp=%+v", err, rp)
	}
	reasons, err := cli.ReportReasons()
	if err != nil || len(reasons) != 2 || !reasons[1].IsOther {
		t.Fatalf("reasons failed: err=%v list=%+v", err, reasons)
	}
	recent, err := cli.RecentTopics()
	if err != nil || len(recent) != 2 || recent[0].Name != "每日思考" {
		t.Fatalf("recent topics failed: err=%v list=%+v", err, recent)
	}
	searched, err := cli.SearchTopics("得到")
	if err != nil || len(searched) != 1 || searched[0].ID != "t3" || searched[0].Name != "得到笔记" {
		t.Fatalf("search topics failed: err=%v list=%+v", err, searched)
	}
}

func TestOdobCommentSourceTypeAndReferer(t *testing.T) {
	type captured struct {
		path    string
		referer string
		body    map[string]any
	}
	var calls []captured
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&b)
		calls = append(calls, captured{
			path:    r.URL.Path,
			referer: r.Header.Get("Referer"),
			body:    b,
		})
		switch r.URL.Path {
		case "/pc/ledgers/notes/article_comment_list":
			writeEnvelope(w, 0, "", map[string]any{
				"total":   1,
				"is_more": 0,
				"list":    []map[string]any{{"note_id_hazy": "ob_1", "note": "听书感想", "state": 6}},
			})
		case "/pc/ledgers/notes/article_user_comment_list":
			writeEnvelope(w, 0, "", map[string]any{
				"list": []map[string]any{{"note_id_hazy": "ob_mine", "note": "我的听书留言", "state": 5}},
			})
		case "/api/pc/ledgers/discuss/create":
			writeEnvelope(w, 0, "", map[string]any{"note_id_hazy": "ob_new", "note": b["note"], "state": b["state"], "is_from_me": 1})
		case "/api/pc/ledgers/notes/destory":
			writeEnvelope(w, 0, "", map[string]any{"status": 1})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	cli := New(CookieOptions{GAT: "FAKE_GAT", CsrfToken: "FAKE_CSRF"}).SetBaseURL(srv.URL)
	if cp, err := cli.ArticleCommentList(CommentListQuery{
		Enid:       "topic_odob_1",
		SourceType: commentSourceTypeOdob,
		Elite:      true,
		SortBy:     "like",
	}); err != nil || len(cp.List) != 1 {
		t.Fatalf("odob list failed: err=%v cp=%+v", err, cp)
	}
	if mine, err := cli.MyArticleCommentsWithSource("topic_odob_1", commentSourceTypeOdob); err != nil || len(mine) != 1 {
		t.Fatalf("odob mine failed: err=%v mine=%+v", err, mine)
	}
	if cm, err := cli.CreateComment(CreateCommentInput{
		DetailEnid: "topic_odob_1",
		SourceType: commentSourceTypeOdob,
		Content:    "好书推荐",
	}); err != nil || cm.ID != "ob_new" {
		t.Fatalf("odob create failed: err=%v cm=%+v", err, cm)
	}
	if err := cli.DeleteCommentWithSource("ob_new", "topic_odob_1", commentSourceTypeOdob); err != nil {
		t.Fatalf("odob delete failed: %v", err)
	}

	if len(calls) != 4 {
		t.Fatalf("expected 4 calls, got %d", len(calls))
	}
	wantRef := "https://www.dedao.cn/audioBook/detail?id=topic_odob_1"
	for i := 0; i < 3; i++ {
		if calls[i].body["source_type"] != float64(13) || calls[i].body["detail_enid"] != "topic_odob_1" {
			t.Fatalf("call %d (%s) expected source_type=13 & detail_enid=topic_odob_1, got %+v", i, calls[i].path, calls[i].body)
		}
	}
	for i := 2; i < 4; i++ {
		if calls[i].referer != wantRef {
			t.Fatalf("call %d (%s) expected referer=%q, got %q", i, calls[i].path, wantRef, calls[i].referer)
		}
	}
}

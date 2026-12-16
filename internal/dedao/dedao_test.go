package dedao

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func encryptTestSVG(t *testing.T, svg string) string {
	t.Helper()
	block, err := aes.NewCipher(ebookAESKey)
	if err != nil {
		t.Fatal(err)
	}
	bs := block.BlockSize()
	raw := []byte(svg)
	pad := bs - len(raw)%bs
	padded := append(raw, bytes.Repeat([]byte{byte(pad)}, pad)...)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, ebookAESIV[:bs]).CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(out)
}

func resetEbookLimiterForTest(t *testing.T) {
	t.Helper()
	antispiderMu.Lock()
	consecutiveFailures = 0
	antispiderCooldown = false
	lastEbookReqTime = time.Time{}
	antispiderMu.Unlock()

	oldLimiter := globalEbookLimiter
	oldRetries, oldBackoff, oldCooldown, oldJitter := ebookMaxRetries, ebookInitialBackoff, ebookCooldownSec, ebookJitterMaxMs

	globalEbookLimiter = newRequestLimiter(10, 100)
	ebookMaxRetries = 3
	ebookInitialBackoff = time.Millisecond
	ebookCooldownSec = 0
	ebookJitterMaxMs = 0

	t.Cleanup(func() {
		globalEbookLimiter = oldLimiter
		ebookMaxRetries = oldRetries
		ebookInitialBackoff = oldBackoff
		ebookCooldownSec = oldCooldown
		ebookJitterMaxMs = oldJitter

		antispiderMu.Lock()
		consecutiveFailures = 0
		antispiderCooldown = false
		lastEbookReqTime = time.Time{}
		antispiderMu.Unlock()
	})
}

func writeEnvelope(w http.ResponseWriter, code int, msg string, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	rawC := []byte("null")
	if payload != nil {
		rawC, _ = json.Marshal(payload)
	}
	resp := map[string]any{
		"h": map[string]any{"c": code, "e": msg, "s": 1700000000, "t": 1},
		"c": json.RawMessage(rawC),
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func TestParseCookieStringAndRedaction(t *testing.T) {
	raw := "GAT=fake_gat_val==; Path=/; Domain=.dedao.cn; HttpOnly; ISID=fake_isid; csrfToken=fake_csrf; _sid=fake_sid; extra_k=extra_v"
	co := ParseCookieString(raw)
	if co.GAT != "fake_gat_val==" {
		t.Fatalf("GAT base64 padding lost: %q", co.GAT)
	}
	if co.ISID != "fake_isid" || co.CsrfToken != "fake_csrf" || co.SID != "fake_sid" {
		t.Fatalf("parsed fields mismatch")
	}
	if strings.Contains(strings.ToLower(co.CookieStr), "httponly") || strings.Contains(strings.ToLower(co.CookieStr), "domain=") {
		t.Fatalf("Set-Cookie attributes should be stripped from CookieStr")
	}
	redacted := fmt.Sprintf("%s | %#v", co.String(), co)
	if strings.Contains(redacted, "fake_gat_val") || strings.Contains(redacted, "fake_csrf") {
		t.Fatalf("CookieOptions String/GoString leaked secret value")
	}
}

func TestParseArticleContentBlocksAndRunsInvariant(t *testing.T) {
	rawContent := `[
		{"type":"audio","aliasId":"aud_alias_1","title":"01 发刊词.mp3"},
		{"type":"salutation","contents":[{"type":"text","text":{"content":"$_IGET_USER_NAME_$,你好"}}],"text":"$_IGET_USER_NAME_$,你好"},
		{"type":"header","level":2,"text":"  一、认知框架  "},
		{"type":"paragraph","contents":[
			{"type":"text","text":{"content":"阅读的本质是 ","bold":false,"highlight":false}},
			{"type":"text","text":{"content":"建立连接","bold":true,"highlight":false}},
			{"type":"text","text":{"content":"，详见 ","bold":false,"highlight":false}},
			{"type":"text","text":{"content":"延伸资料","bold":false,"highlight":false,"link":"ddapp://webview?url=https%3A%2F%2Fwww.dedao.cn%2Fref"}},
			{"type":"text","text":{"content":" 与重点句子。","bold":false,"highlight":true}}
		]},
		{"type":"blockquote","text":"纸上得来终觉浅\r\n绝知此事要躬行"},
		{"type":"list","ordered":true,"contents":[
			[{"type":"text","text":{"content":"第一步：","bold":true}},{"type":"text","text":{"content":"精读原文"}}],
			[{"type":"text","text":{"content":"第二步：写下批注"}}]
		]},
		{"type":"elite","text":"真正重要的不是读了多少页，而是留下了多少连接。"},
		{"type":"image","url":"https://pic.dedao.cn/demo.png","legend":"知识网络示意图","width":1200,"height":800},
		{"type":"divider"},
		{"type":"label-group","labels":["思维模型","方法论"]}
	]`

	blocks, md, plain, err := ParseArticleContent(rawContent)
	if err != nil {
		t.Fatalf("ParseArticleContent: %v", err)
	}
	if len(blocks) != 10 {
		t.Fatalf("blocks len = %d, want 10", len(blocks))
	}
	if blocks[1].Type != "paragraph" || blocks[1].Text != "你好" {
		t.Fatalf("salutation placeholder should be cleaned to 你好, got %+v", blocks[1])
	}

	// 核心契约不变量：每一个 Block 的 Text 必须与 Runs 顺序拼接完全相等（供前端按 rune 下标精准锚定划线）
	for i, b := range blocks {
		var joined strings.Builder
		for _, r := range b.Runs {
			joined.WriteString(r.Text)
		}
		if joined.String() != b.Text {
			t.Fatalf("block[%d] (%s) Text=%q != concat(Runs)=%q", i, b.Type, b.Text, joined.String())
		}
	}

	// 校验段落链接解码、rune 偏移切分
	para := blocks[3]
	if para.Type != "paragraph" || len(para.Runs) != 5 {
		t.Fatalf("unexpected paragraph runs: %+v", para)
	}
	if para.Runs[3].Link != "https://www.dedao.cn/ref" {
		t.Fatalf("link normalization failed: %q", para.Runs[3].Link)
	}
	runes := []rune(para.Text)
	if string(runes[7:11]) != "建立连接" {
		t.Fatalf("rune slice mismatch: got %q, full=%q", string(runes[7:11]), para.Text)
	}

	// 校验列表、划重点、图片、分割线、标签
	if blocks[5].Type != "list" || len(blocks[5].Items) != 2 {
		t.Fatalf("unexpected list block: %+v", blocks[5])
	}
	if blocks[6].Type != "elite" || !strings.Contains(md, "## 划重点") {
		t.Fatalf("elite block or markdown missing")
	}
	if blocks[7].Type != "image" || blocks[7].Width != 1200 || blocks[7].Height != 800 {
		t.Fatalf("image block metadata mismatch: %+v", blocks[7])
	}
	if blocks[8].Type != "hr" {
		t.Fatalf("divider should map to hr, got %s", blocks[8].Type)
	}
	if blocks[9].Type != "label" || blocks[9].Text != "思维模型 · 方法论" {
		t.Fatalf("label block mismatch: %+v", blocks[9])
	}
	if !strings.Contains(plain, "建立连接") || !strings.Contains(plain, "思维模型 · 方法论") {
		t.Fatalf("plainText missing expected text: %q", plain)
	}
}

func TestErrorClassification(t *testing.T) {
	cases := []struct {
		name     string
		handler  http.HandlerFunc
		wantKind string
		wantCode int
	}{
		{
			name: "401 unauthorized with G-Err-Msg",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("G-Err-Msg", base64.StdEncoding.EncodeToString([]byte("账号已在另一台设备登录")))
				w.WriteHeader(http.StatusUnauthorized)
			},
			wantKind: ErrKindUnauthorized,
			wantCode: 401,
		},
		{
			name: "429 rate limited",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"h":{"c":0},"c":null}`))
			},
			wantKind: ErrKindRateLimited,
			wantCode: 429,
		},
		{
			name: "496 slider captcha",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(496)
			},
			wantKind: ErrKindCaptcha,
			wantCode: 496,
		},
		{
			name: "403 json body with h.c=0",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"h":{"c":0},"c":null}`))
			},
			wantKind: ErrKindForbidden,
			wantCode: 403,
		},
		{
			name: "business 4000 user no legal",
			handler: func(w http.ResponseWriter, r *http.Request) {
				writeEnvelope(w, 4000, "user no legal!", nil)
			},
			wantKind: ErrKindBusiness,
			wantCode: 4000,
		},
		{
			name: "business unlogin message classified as unauthorized",
			handler: func(w http.ResponseWriter, r *http.Request) {
				writeEnvelope(w, -1, "用户未登录，请重新登录", nil)
			},
			wantKind: ErrKindUnauthorized,
			wantCode: -1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := httptest.NewServer(tc.handler)
			defer ts.Close()

			cli := New(CookieOptions{GAT: "test"}).SetBaseURL(ts.URL)
			_, err := cli.User()
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			var ae *APIError
			if !errors.As(err, &ae) {
				t.Fatalf("expected *APIError, got %T (%v)", err, err)
			}
			if ae.Kind != tc.wantKind || ae.Code != tc.wantCode {
				t.Fatalf("got kind=%q code=%d, want kind=%q code=%d", ae.Kind, ae.Code, tc.wantKind, tc.wantCode)
			}
		})
	}

	// 网络断连错误
	closedTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closedTS.URL
	closedTS.Close()

	_, netErr := New(CookieOptions{}).SetBaseURL(closedURL).User()
	var netAE *APIError
	if !errors.As(netErr, &netAE) || netAE.Kind != ErrKindNetwork {
		t.Fatalf("expected network APIError, got %v", netErr)
	}
}

func TestQRLoginFlowAndDomainAPIs(t *testing.T) {
	var checkPollCount int32

	volcTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("Action") != "GetPlayInfo" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"Result": {
				"PosterUrl": "https://vod.example.com/poster.jpg",
				"Duration": 365.4,
				"PlayInfoList": [
					{"Definition": "480p", "MainPlayUrl": "https://vod.example.com/480.m3u8"},
					{"Definition": "720p", "MainPlayUrl": "https://vod.example.com/720.m3u8"}
				]
			}
		}`))
	}))
	defer volcTS.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "csrfToken", Value: "mock_csrf_1", Path: "/"})
		_, _ = w.Write([]byte("<html></html>"))
	})
	mux.HandleFunc("/loginapi/getAccessToken", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Xi-Csrf-Token") != "mock_csrf_1" {
			_, _ = w.Write([]byte("invalid csrf token"))
			return
		}
		_, _ = w.Write([]byte("mock_oauth_token"))
	})
	mux.HandleFunc("/oauth/api/embedded/qrcode", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Oauth-Access-Token") != "mock_oauth_token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"errCode": 0,
			"data": map[string]any{
				"qrcode":       "",
				"qrCodeString": "https://www.dedao.cn/qr/mock123",
			},
		})
	})
	mux.HandleFunc("/oauth/api/embedded/qrcode/check_login", func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&checkPollCount, 1)
		if n == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{"errCode": 0, "data": map[string]any{"status": 0}})
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "GAT", Value: "mock_logged_gat", Path: "/"})
		http.SetCookie(w, &http.Cookie{Name: "ISID", Value: "mock_logged_isid", Path: "/"})
		_ = json.NewEncoder(w).Encode(map[string]any{"errCode": 0, "data": map[string]any{"status": 1}})
	})

	// User / Categories / ProductsAll（含分组展开）/ CourseInfo / ArticlesAll（游标分页）/ Lesson / Audio / Comments / Recent
	mux.HandleFunc("/api/pc/user/info", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"uid_hazy":          "u_hazy_1",
			"nickname":          "细品读者",
			"avatar":            "https://pic.dedao.cn/u.png",
			"today_study_time":  1800,
			"study_serial_days": 12,
		})
	})
	mux.HandleFunc("/api/hades/v1/index/detail", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"data": map[string]any{
				"list": []map[string]any{
					{"name": "课程", "category": "bauhinia", "count": 3},
					{"name": "听书", "category": "odob", "count": 2},
					{"name": "电子书", "category": "ebook", "count": 1},
				},
			},
		})
	})
	mux.HandleFunc("/api/hades/v2/product/list", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"total":   2,
			"is_more": 0,
			"list": []map[string]any{
				{"enid": "c_standalone", "class_id": 101, "title": "独立课程", "author": "讲师甲", "icon": "1.png", "course_num": 10, "publish_num": 10, "progress": 40},
				{"enid": "grp_folder", "is_group": true, "group_id": 88, "title": "心理学专题"},
			},
		})
	})
	mux.HandleFunc("/api/hades/v2/product/group/list", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if int(body["group_id"].(float64)) != 88 {
			t.Errorf("unexpected group_id: %v", body["group_id"])
		}
		writeEnvelope(w, 0, "", map[string]any{
			"total":   2,
			"is_more": 0,
			"list": []map[string]any{
				{"enid": "c_in_grp_1", "class_id": 102, "title": "认知心理学", "author": "讲师乙", "is_finished": 1},
				{"enid": "c_in_grp_2", "class_id": 103, "title": "社会心理学", "author": "讲师丙"},
			},
		})
	})
	mux.HandleFunc("/pc/bauhinia/pc/class/info", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"class_info": map[string]any{"enid": "c_standalone", "name": "独立课程", "lecturer_name": "讲师甲", "current_article_count": 3},
			"chapter_list": []map[string]any{
				{"id": 1, "id_str": "ch1", "name": "第一章"},
			},
		})
	})
	mux.HandleFunc("/api/pc/bauhinia/pc/class/purchase/article_list", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			MaxID int `json:"max_id"`
			Count int `json:"count"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch body.MaxID {
		case 0:
			writeEnvelope(w, 0, "", map[string]any{
				"article_list": []map[string]any{
					{"id": 11, "enid": "art_1", "title": "第一讲", "order_num": 1},
					{"id": 12, "enid": "art_2", "title": "第二讲", "order_num": 2},
				},
			})
		case 12:
			writeEnvelope(w, 0, "", map[string]any{
				"article_list": []map[string]any{
					{"id": 13, "enid": "art_3", "title": "第三讲", "order_num": 3},
				},
			})
		default:
			writeEnvelope(w, 0, "", map[string]any{"article_list": []any{}})
		}
	})
	mux.HandleFunc("/pc/bauhinia/pc/article/info", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"class_enid":       "c_standalone",
			"class_title":      "独立课程",
			"article_title":    "第一讲",
			"dd_article_token": "art_tok_1",
			"article_info": map[string]any{
				"enid":            "art_1",
				"title":           "第一讲",
				"audio_alias_ids": []string{"alias_1"},
				"video_status":    1,
				"media_base_info": []map[string]any{
					{"media_type": 2, "source_id": "vid_src_1", "security_token": "sec_tok_1"},
				},
			},
		})
	})
	mux.HandleFunc("/pc/ddarticle/v1/article/get/v2", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("appid") != articleAppID || r.URL.Query().Get("token") != "art_tok_1" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeEnvelope(w, 0, "", map[string]any{
			"content": `[{"type":"header","level":1,"text":"开篇"},{"type":"paragraph","contents":[{"type":"text","text":{"content":"正文内容"}}]}]`,
		})
	})
	mux.HandleFunc("/pc/bauhinia/v1/audio/mutiget_by_alias", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"list": []map[string]any{
				{"alias_id": "alias_1", "title": "第一讲音频", "mp3_play_url": "https://cdn.dedao.cn/1.m3u8", "duration": 420},
			},
		})
	})
	mux.HandleFunc("/media_gate/gate/api/v1/volc", func(w http.ResponseWriter, r *http.Request) {
		playAuth := base64.StdEncoding.EncodeToString([]byte(`{"GetPlayInfoToken":"Vid=v123&X-Amz-SignedHeaders=host"}`))
		writeEnvelope(w, 0, "", map[string]any{
			"tracks": []map[string]any{
				{"duration": 365, "formats": []map[string]any{{"volc_play_auth_token": playAuth}}},
			},
		})
	})
	mux.HandleFunc("/pc/ledgers/notes/article_comment_list", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"total":   1,
			"is_more": 1,
			"list": []map[string]any{
				{
					"note_id_hazy":  "cmt_1",
					"note":          "很有启发",
					"comment_reply": "谢谢支持",
					"create_time":   1700000100,
					"notes_owner":   map[string]any{"name": "同学A", "avatar": "a.png"},
					"notes_count":   map[string]any{"like_count": 42},
					"comment_reply_user": map[string]any{"name": "作者"},
				},
			},
		})
	})
	mux.HandleFunc("/api/pc/blade/v2/recent", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"has_more": false,
			"list": []map[string]any{
				{
					"product_id":      101,
					"product_type":    66,
					"product_id_hazy": "c_standalone",
					"title":           "独立课程",
					"square_img":      "cover.png",
					"timestamp":       int64(1700000500123),
					"progress_intro":  map[string]any{"progress": 3, "max_progress": 10},
				},
			},
		})
	})

	ts := httptest.NewServer(mux)
	defer ts.Close()

	// 1. 测试扫码登录流
	qr, err := NewLoginFlowWithBaseURL(ts.URL)
	if err != nil {
		t.Fatalf("NewLoginFlowWithBaseURL: %v", err)
	}
	if !strings.HasPrefix(qr.QRImage, "data:image/png;base64,") {
		t.Fatalf("expected generated PNG data URI, got prefix: %.30s", qr.QRImage)
	}
	st, ck, err := qr.Check()
	if err != nil || st != 0 || ck != "" {
		t.Fatalf("first Check want waiting(0), got status=%d err=%v", st, err)
	}
	st, ck, err = qr.Check()
	if err != nil || st != 1 {
		t.Fatalf("second Check want success(1), got status=%d err=%v", st, err)
	}
	parsedCk := ParseCookieString(ck)
	if parsedCk.GAT != "mock_logged_gat" || parsedCk.CsrfToken != "mock_csrf_1" {
		t.Fatalf("merged login cookies incomplete")
	}

	// 2. 测试业务接口
	cli := New(parsedCk).SetBaseURL(ts.URL).SetVolcBaseURL(volcTS.URL)

	u, err := cli.User()
	if err != nil || u.UIDHazy != "u_hazy_1" || u.TodayStudyTime != 1800 {
		t.Fatalf("User() = %+v, err=%v", u, err)
	}

	cats, err := cli.Categories()
	if err != nil || len(cats) != 3 {
		t.Fatalf("Categories() = %+v, err=%v", cats, err)
	}

	prods, err := cli.ProductsAll("bauhinia")
	if err != nil || len(prods) != 3 {
		t.Fatalf("ProductsAll() len=%d, want 3 (group expanded), err=%v", len(prods), err)
	}
	if prods[1].GroupTitle != "心理学专题" || !prods[1].IsFinished {
		t.Fatalf("expanded group product mismatch: %+v", prods[1])
	}

	ci, err := cli.CourseInfo("c_standalone")
	if err != nil || ci.ClassInfo.Name != "独立课程" || len(ci.ChapterList) != 1 {
		t.Fatalf("CourseInfo() = %+v, err=%v", ci, err)
	}

	arts, err := cli.ArticlesAll("c_standalone", 2)
	if err != nil || len(arts) != 3 {
		t.Fatalf("ArticlesAll() len=%d, want 3, err=%v", len(arts), err)
	}

	lesson, err := cli.Lesson(1, "art_1")
	if err != nil {
		t.Fatalf("Lesson() err=%v", err)
	}
	if len(lesson.Blocks) != 2 || lesson.Audio == nil || lesson.Audio.MP3PlayURL != "https://cdn.dedao.cn/1.m3u8" {
		t.Fatalf("Lesson() content/audio mismatch: %+v", lesson)
	}
	if lesson.Video == nil || lesson.Video.URL != "https://vod.example.com/720.m3u8" {
		t.Fatalf("Lesson() Volc video fallback mismatch: %+v", lesson.Video)
	}

	cmts, err := cli.ArticleComments("art_1", 1, 20)
	if err != nil || !cmts.HasMore || len(cmts.List) != 1 || cmts.List[0].Likes != 42 {
		t.Fatalf("ArticleComments() = %+v, err=%v", cmts, err)
	}

	recent, err := cli.Recent("u_hazy_1", 0, 10)
	if err != nil || len(recent.List) != 1 || recent.List[0].LastStudiedAt != 1700000500 || recent.List[0].Progress != 30 {
		t.Fatalf("Recent() = %+v, err=%v", recent, err)
	}
}

func TestEbookAESDecryptLimiterAndAPIs(t *testing.T) {
	resetEbookLimiterForTest(t)

	// 1. AES 加密/解密与包围盒计算测试
	rawSVG := `<svg xmlns="http://www.w3.org/2000/svg" width="900" height="1200"><rect x="0" y="0" width="900" height="1200"/><text x="40" y="880">细品电子书正文</text><image x="40" y="100" width="520" height="300"/></svg>`
	cipherB64 := encryptTestSVG(t, rawSVG)

	decrypted, err := DecryptEbookPageSVG(cipherB64)
	if err != nil || decrypted != rawSVG {
		t.Fatalf("DecryptEbookPageSVG failed: err=%v got=%q", err, decrypted)
	}
	if _, err := DecryptEbookPageSVG("bm90X2Flcw=="); err == nil {
		t.Fatalf("expected error on invalid ciphertext length")
	}

	// 2. 令牌桶限流间隔验证（0.2 req/s => 桶容量 1 耗尽后，后续 2 个请求分别需等待约 5s、10s）
	prodLimiter := newRequestLimiter(ebookBucketSize, ebookRefillRate)
	if w0 := prodLimiter.getToken(); w0 > 250*time.Millisecond {
		t.Fatalf("first token should only carry jitter, got %v", w0)
	}
	w1 := prodLimiter.getToken()
	w2 := prodLimiter.getToken()
	if w1 < 4800*time.Millisecond || w1 > 5300*time.Millisecond {
		t.Fatalf("second token wait = %v, want ~5s (0.2 req/s)", w1)
	}
	if w2 < 9800*time.Millisecond || w2 > 10300*time.Millisecond {
		t.Fatalf("third token wait = %v, want ~10s (0.2 req/s)", w2)
	}

	// 并发限流实际耗时验证（桶容量 2，速率 10 req/s，6 次并发至少耗时 ~380ms）
	fastLimiter := newRequestLimiter(2, 10)
	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w := fastLimiter.getToken(); w > 0 {
				time.Sleep(w)
			}
		}()
	}
	wg.Wait()
	if elapsed := time.Since(start); elapsed < 350*time.Millisecond {
		t.Fatalf("rate limiter did not throttle concurrent callers: elapsed=%v", elapsed)
	}

	// 3. EbookDetail / EbookChapters / EbookPages / EbookNotes 端到端模拟
	var tokenCalls int32
	mux := http.NewServeMux()
	mux.HandleFunc("/pc/ebook2/v1/pc/detail", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"id":              77,
			"enid":            "ebk_1",
			"operating_title": "思考，快与慢",
			"book_author":     "丹尼尔·卡尼曼",
			"cover":           "ebk.png",
		})
	})
	mux.HandleFunc("/api/pc/ebook2/v1/pc/read/token", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&tokenCalls, 1)
		writeEnvelope(w, 0, "", map[string]any{"token": "ebk_read_tok"})
	})
	mux.HandleFunc("/ebk_web/v1/get_book_info", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"bookInfo": map[string]any{
				"orders": []map[string]any{
					{"chapterId": "ch_cover"},
					{"chapterId": "ch_01"},
				},
				"toc": []map[string]any{
					{"href": "ch_cover", "text": "封面"},
					{"href": "ch_01#sec1", "text": "第一章 系统1与系统2"},
					{"href": "ch_01#sec2", "text": "第一节"},
				},
			},
		})
	})
	mux.HandleFunc("/ebk_web_go/v2/get_pages", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"is_end": true,
			"pages": []map[string]any{
				{"svg": cipherB64, "is_first": true, "is_last": true},
			},
		})
	})
	mux.HandleFunc("/api/pc/ledgers/ebook/list", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 0, "", map[string]any{
			"list": []map[string]any{
				{
					"note_id_hazy": "enote_1",
					"note_line":    "直觉往往在不知不觉中替我们做了决定。",
					"note":         "警惕启发式偏差",
					"note_title":   "第一章 系统1与系统2",
					"create_time":  1700000900,
				},
			},
		})
	})

	ts := httptest.NewServer(mux)
	defer ts.Close()

	cli := New(CookieOptions{GAT: "test"}).SetBaseURL(ts.URL)

	det, err := cli.EbookDetail("ebk_1")
	if err != nil || det.Title != "思考，快与慢" || det.Author != "丹尼尔·卡尼曼" {
		t.Fatalf("EbookDetail() = %+v, err=%v", det, err)
	}

	chaps, err := cli.EbookChapters("ebk_1")
	if err != nil || len(chaps) != 2 || chaps[1].Title != "第一章 系统1与系统2" {
		t.Fatalf("EbookChapters() = %+v, err=%v", chaps, err)
	}

	chunk, err := cli.EbookPages("ebk_1", "ch_01", 0, PageLayout{Width: 800, Height: 1000, FontSize: 18, LineHeight: 1.8, FontFamily: "FZKai-Z03"})
	if err != nil || !chunk.IsEnd || len(chunk.Pages) != 1 {
		t.Fatalf("EbookPages() = %+v, err=%v", chunk, err)
	}
	if chunk.Pages[0].SVG != rawSVG || chunk.Pages[0].Width != 900 || chunk.Pages[0].Height != 936.4 {
		t.Fatalf("decrypted SVG / bounds mismatch: w=%v h=%v", chunk.Pages[0].Width, chunk.Pages[0].Height)
	}
	// read token 应在单 Client 实例内复用，只请求过 1 次
	if got := atomic.LoadInt32(&tokenCalls); got != 1 {
		t.Fatalf("expected 1 read/token call (cached), got %d", got)
	}

	notes, err := cli.EbookNotes("ebk_1")
	if err != nil || len(notes) != 1 || notes[0].ChapterTitle != "第一章 系统1与系统2" {
		t.Fatalf("EbookNotes() = %+v, err=%v", notes, err)
	}
}

func TestSvgPageBoundsNoRightTextClip(t *testing.T) {
	// 1. 窄插图（宽 420px）+ 无 width 属性的长文本页：绝不能收缩到 ~560px 裁切右侧 x=560..772 的汉字
	layout := PageLayout{Width: 772, Height: 1000, FontSize: 16, LineHeight: 2, FontFamily: "pingfang"}
	narrowImgWithLongText := `<svg xmlns="http://www.w3.org/2000/svg" width="772" height="1000">` +
		`<text x="20" y="60">这是一段横跨整行直到 x=752 处的完整中文段落内容</text>` +
		`<image x="120" y="100" width="420" height="260" href="https://pic.dedao.cn/fig1.png"/>` +
		`<text x="20" y="880">插图下方的长段落同样排满整行版心宽度</text>` +
		`</svg>`
	w, h := svgPageBounds(narrowImgWithLongText, layout)
	if w < float64(layout.Width) || w != 772 {
		t.Fatalf("narrow image caused horizontal clipping: got w=%v, want >= %d", w, layout.Width)
	}
	wantH := 880 + 16*1.8 + 24
	if h != wantH {
		t.Fatalf("unexpected page height: got h=%v, want %v", h, wantH)
	}

	// 即使根 <svg> 未携带 width 属性，也必须兜底 >= layout.Width
	noRootSizeSVG := `<svg xmlns="http://www.w3.org/2000/svg"><image x="80" y="60" width="360" height="200"/><text x="20" y="500">无根尺寸长文本</text></svg>`
	wNoRoot, _ := svgPageBounds(noRootSizeSVG, layout)
	if wNoRoot < float64(layout.Width) {
		t.Fatalf("missing root width must still guarantee w >= layout.Width (%d), got %v", layout.Width, wNoRoot)
	}

	// 2. 多值字坐标列表 x="40 56 72 ... 756" 与 <tspan>：取最大浮点坐标并留足字宽余量
	multiXSVG := `<svg xmlns="http://www.w3.org/2000/svg" width="772" height="1000">` +
		`<text x="40 56 72 680 748" y="620">逐字定位文本<tspan x="60 760" y="660">跨行尾字</tspan></text>` +
		`</svg>`
	wMulti, hMulti := svgPageBounds(multiXSVG, PageLayout{Width: 772, Height: 1000, FontSize: 18})
	if wMulti < 760+18+24 {
		t.Fatalf("multi-value x list should expand beyond rightmost glyph: got w=%v, want >= %v", wMulti, 760+18+24)
	}
	if hMulti != 660+18*1.8+24 {
		t.Fatalf("multi-value tspan height mismatch: got %v, want %v", hMulti, 660+18*1.8+24)
	}

	// 3. 章末短页：垂直高度紧贴末行文字，不留 rootHeight=1100 的超大空白
	shortEndSVG := `<svg xmlns="http://www.w3.org/2000/svg" width="772" height="1100"><text x="40" y="180">本章完。</text></svg>`
	wShort, hShort := svgPageBounds(shortEndSVG, PageLayout{Width: 772, Height: 1100, FontSize: 16})
	if wShort != 772 || hShort >= 300 {
		t.Fatalf("chapter-end short page should not leave huge blank space: w=%v h=%v", wShort, hShort)
	}

	// 4. 满版封面纯图页与纯矢量装饰页兜底
	coverSVG := `<svg xmlns="http://www.w3.org/2000/svg" width="772" height="1024"><image x="0" y="0" width="772" height="1024"/></svg>`
	wCover, hCover := svgPageBounds(coverSVG, layout)
	if wCover != 772 || hCover != 1024 {
		t.Fatalf("full-bleed cover image bounds mismatch: w=%v h=%v", wCover, hCover)
	}
	vectorOnlySVG := `<svg xmlns="http://www.w3.org/2000/svg" width="772" height="320"><path d="M0 0 L772 320"/></svg>`
	wVec, hVec := svgPageBounds(vectorOnlySVG, layout)
	if wVec != 772 || hVec != 320 {
		t.Fatalf("vector-only page bounds mismatch: w=%v h=%v", wVec, hVec)
	}
}

func TestBuildEbookChaptersPathMatchingAndLevels(t *testing.T) {
	var raw rawEbookInfo
	raw.BookInfo.Orders = []struct {
		ChapterID  string `json:"chapterId"`
		PathInEpub string `json:"pathInEpub"`
	}{
		{ChapterID: "spine_0", PathInEpub: "OEBPS/Text/cover.xhtml"},
		{ChapterID: "spine_1", PathInEpub: "OEBPS/Text/copyright.xhtml"},
		{ChapterID: "spine_2", PathInEpub: "OEBPS/Text/part01.xhtml"},
		{ChapterID: "spine_3", PathInEpub: "OEBPS/Text/Chapter 01.xhtml"},
		{ChapterID: "spine_4", PathInEpub: "OEBPS/Text/Chapter 01_split_001.xhtml"},
		{ChapterID: "ch_1_1", PathInEpub: "OEBPS/Text/sec1_1.xhtml"},
	}
	raw.BookInfo.Toc = []struct {
		Href      string `json:"href"`
		Level     int    `json:"level"`
		PlayOrder int    `json:"playOrder"`
		Offset    int    `json:"offset"`
		Text      string `json:"text"`
	}{
		{Href: "OEBPS/Text/part01.xhtml#top", Level: 0, Text: "第一部分 演化的大脑"},
		{Href: "../Text/Chapter%2001.xhtml#sec1", Level: 1, Text: "第1章 自治与协同"},
		{Href: "ch_1_1#anchor", Level: 2, Text: "1.1 神经元局部规则"},
	}

	got := buildEbookChapters(raw)
	if len(got) != 6 {
		t.Fatalf("len(chapters) = %d, want 6", len(got))
	}

	want := []struct {
		title string
		level int
	}{
		{title: "封面 / 扉页", level: 1},
		{title: "附页 2", level: 1},
		{title: "第一部分 演化的大脑", level: 1},
		{title: "第1章 自治与协同", level: 2},
		{title: "第1章 自治与协同（续）", level: 2},
		{title: "1.1 神经元局部规则", level: 3},
	}
	for i, w := range want {
		if got[i].Title != w.title || got[i].Level != w.level || got[i].Index != i {
			t.Fatalf("chapter[%d] = %+v, want title=%q level=%d index=%d", i, got[i], w.title, w.level, i)
		}
	}
}

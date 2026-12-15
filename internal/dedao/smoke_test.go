//go:build smoke

package dedao_test

import (
	"errors"
	"strings"
	"testing"

	"dedao-learn/internal/config"
	"dedao-learn/internal/dedao"
)

// publicFreeCourseEnid 为得到公开免费短课「脱不花·怎样成为高效学习的人」，仅数讲（1 次分页即可拉全），
// 用于本机会话已过期时克制地兜底核验真实线上接口与 AST 结构。
const publicFreeCourseEnid = "LZ1RgB0EW3NK0wjsLbXkP7vj68pDeA"

func TestSmokeRealAccountReadOnly(t *testing.T) {
	// 0. 真实线上扫码登录流冒烟（只读：获取首页 csrfToken -> accessToken -> 二维码 -> 轮询一次状态应为 0 等待中）
	qr, err := dedao.NewLoginFlow()
	if err != nil {
		t.Fatalf("live NewLoginFlow() failed: %v", err)
	}
	if qr.QRImage == "" || qr.QRCodeString == "" || qr.ExpiresAt <= 0 {
		t.Fatalf("live NewLoginFlow() returned incomplete QRSession")
	}
	qrStatus, _, err := qr.Check()
	if err != nil {
		t.Fatalf("live QRSession.Check() failed: %v", err)
	}
	t.Logf("live_qr_flow_ok: qr_image_nonempty=%v status=%d", qr.QRImage != "", qrStatus)

	// 1. 只读读取本机 dedao-dl 会话（优先当前激活账号 LoadLocalSessionCookies("")）
	sessions := config.FindLocalSessions()
	t.Logf("local_sessions_found=%d", len(sessions))

	var cli *dedao.Client
	var user *dedao.User

	if activeCookies, err := config.LoadLocalSessionCookies(""); err == nil {
		cand := dedao.New(activeCookies)
		if u, uErr := cand.User(); uErr == nil && u != nil && u.UIDHazy != "" {
			cli = cand
			user = u
			persistSmokeSession(t, u, activeCookies)
		} else {
			var ae *dedao.APIError
			if errors.As(uErr, &ae) {
				t.Logf("active_local_session_unauthorized: kind=%s code=%d msg=%q", ae.Kind, ae.Code, ae.Msg)
			}
		}
	}

	if cli == nil {
		for idx, sess := range sessions {
			cookies, err := config.LoadLocalSessionCookies(sess.UIDHazy)
			if err != nil {
				continue
			}
			cand := dedao.New(cookies)
			u, uErr := cand.User()
			if uErr != nil {
				var ae *dedao.APIError
				if errors.As(uErr, &ae) {
					t.Logf("candidate[%d] auth_check: kind=%s code=%d msg=%q", idx, ae.Kind, ae.Code, ae.Msg)
				}
				continue
			}
			if u != nil && u.UIDHazy != "" {
				cli = cand
				user = u
				persistSmokeSession(t, u, cookies)
				break
			}
		}
	}

	// 若本机所有历史会话均已在服务端失效（HTTP 401），仍以匿名客户端对真实线上公开课程执行完整只读链路核验
	if cli == nil || user == nil {
		t.Logf("notice: 本机全部 dedao-dl 历史会话均已返回 401（过期或异地登录失效），切换公开免费专栏继续核验真实线上接口结构")
		runPublicCourseSmoke(t, dedao.New(dedao.CookieOptions{}), publicFreeCourseEnid)
		return
	}

	t.Logf("user_ok: nickname_nonempty=%v uid_len=%d today_study_sec=%d serial_days=%d",
		user.Nickname != "", len(user.UIDHazy), user.TodayStudyTime, user.StudySerialDays)

	// 2. Categories
	cats, err := cli.Categories()
	if err != nil {
		t.Fatalf("Categories() failed: %v", err)
	}
	if len(cats) == 0 {
		t.Fatalf("Categories() returned empty list")
	}
	ebookCount := 0
	for _, c := range cats {
		t.Logf("category: key=%s name=%s count=%d", c.Category, c.Name, c.Count)
		if c.Category == dedao.CateEbook {
			ebookCount = c.Count
		}
	}

	// 3. ProductsAll("bauhinia")
	courses, err := cli.ProductsAll(dedao.CateCourse)
	if err != nil {
		t.Fatalf("ProductsAll(bauhinia) failed: %v", err)
	}
	t.Logf("courses_count=%d", len(courses))
	if len(courses) == 0 {
		runPublicCourseSmoke(t, cli, publicFreeCourseEnid)
		return
	}

	pickedCourse := courses[0]
	for _, c := range courses {
		if c.PublishCount > 0 && c.PublishCount <= 50 {
			pickedCourse = c
			break
		}
	}
	if pickedCourse.PublishCount == 0 {
		for _, c := range courses {
			if c.PublishCount > 0 {
				pickedCourse = c
				break
			}
		}
	}
	t.Logf("picked_course: title=%q publish_count=%d total_count=%d group=%q",
		pickedCourse.Title, pickedCourse.PublishCount, pickedCourse.TotalCount, pickedCourse.GroupTitle)

	// 4~6. CourseInfo -> ArticlesAll -> Lesson -> AudioByAlias
	runPublicCourseSmoke(t, cli, pickedCourse.Enid)

	// 7. Recent（只读拉取前 5 条）
	recent, err := cli.Recent(user.UIDHazy, 0, 5)
	if err != nil {
		t.Fatalf("Recent() failed: %v", err)
	}
	t.Logf("recent_ok: count=%d has_more=%v", len(recent.List), recent.HasMore)

	// 8. Ebook（若有已购电子书，严格最多调用 1 次 EbookPages）
	if ebookCount > 0 {
		ebooks, err := cli.ProductsAll(dedao.CateEbook)
		if err != nil {
			t.Fatalf("ProductsAll(ebook) failed: %v", err)
		}
		t.Logf("ebooks_count=%d", len(ebooks))
		if len(ebooks) > 0 {
			eb := ebooks[0]
			det, err := cli.EbookDetail(eb.Enid)
			if err != nil {
				t.Fatalf("EbookDetail() failed: %v", err)
			}
			chaps, err := cli.EbookChapters(eb.Enid)
			if err != nil {
				t.Fatalf("EbookChapters() failed: %v", err)
			}
			t.Logf("ebook_info: title=%q chapters=%d", det.Title, len(chaps))
			if len(chaps) > 0 {
				pickChap := chaps[0]
				if len(chaps) > 1 {
					pickChap = chaps[1]
				}
				chunk, err := cli.EbookPages(eb.Enid, pickChap.ChapterID, 0, dedao.PageLayout{
					Width:      900,
					Height:     1200,
					FontSize:   16,
					LineHeight: 2.0,
					FontFamily: "pingfang",
				})
				if err != nil {
					t.Fatalf("EbookPages() failed: %v", err)
				}
				svgOK := len(chunk.Pages) > 0 && strings.Contains(chunk.Pages[0].SVG, "<svg")
				t.Logf("ebook_pages_once: chapter_idx=%d pages=%d is_end=%v svg_valid=%v",
					pickChap.Index, len(chunk.Pages), chunk.IsEnd, svgOK)
				if !svgOK {
					t.Fatalf("expected decrypted SVG page in EbookPages response")
				}
			}
		}
	}
}

func persistSmokeSession(t *testing.T, u *dedao.User, cookies dedao.CookieOptions) {
	t.Helper()
	store, err := config.OpenSession(config.DataDir())
	if err != nil {
		t.Fatalf("OpenSession in temp DataDir: %v", err)
	}
	if err := store.Upsert(config.Account{
		UIDHazy: u.UIDHazy,
		Name:    u.Nickname,
		Avatar:  u.Avatar,
		Cookies: cookies,
	}, true); err != nil {
		t.Fatalf("store.Upsert: %v", err)
	}
}

func runPublicCourseSmoke(t *testing.T, cli *dedao.Client, courseEnid string) {
	t.Helper()

	cInfo, err := cli.CourseInfo(courseEnid)
	if err != nil {
		t.Fatalf("CourseInfo() failed: %v", err)
	}
	t.Logf("course_info: name=%q lecturer=%q chapters=%d current_articles=%d",
		cInfo.ClassInfo.Name, cInfo.ClassInfo.LecturerName, len(cInfo.ChapterList), cInfo.ClassInfo.CurrentArticleCount)

	// 克制请求：传入 30 作为单页大小，短课 1 次请求即可拉完
	articles, err := cli.ArticlesAll(courseEnid, 30)
	if err != nil {
		t.Fatalf("ArticlesAll() failed: %v", err)
	}
	t.Logf("articles_count=%d", len(articles))
	if len(articles) == 0 {
		t.Fatalf("expected at least 1 article in course %q", cInfo.ClassInfo.Name)
	}

	firstArt := articles[0]
	lesson, err := cli.Lesson(1, firstArt.Enid)
	if err != nil {
		t.Fatalf("Lesson(1) failed: %v", err)
	}
	if len(lesson.Blocks) == 0 {
		t.Fatalf("expected non-empty AST blocks for lesson %q", firstArt.Title)
	}
	for i, b := range lesson.Blocks {
		var sb strings.Builder
		for _, r := range b.Runs {
			sb.WriteString(r.Text)
		}
		if sb.String() != b.Text {
			t.Fatalf("real lesson block[%d] (%s) Text != concat(Runs)", i, b.Type)
		}
		if strings.Contains(b.Text, "$_IGET_USER_NAME_$") {
			t.Fatalf("uncleaned placeholder remained in block[%d]", i)
		}
	}
	t.Logf("lesson_ok: title=%q blocks=%d md_nonempty=%v plain_len=%d has_audio=%v has_video=%v",
		firstArt.Title, len(lesson.Blocks), lesson.Markdown != "", len(lesson.PlainText),
		lesson.Audio != nil && lesson.Audio.MP3PlayURL != "",
		lesson.Video != nil && lesson.Video.URL != "")

	var aliasID string
	if lesson.Audio != nil && lesson.Audio.AliasID != "" {
		aliasID = lesson.Audio.AliasID
	} else if len(firstArt.AudioAliasIds) > 0 {
		aliasID = firstArt.AudioAliasIds[0]
	}
	if aliasID != "" {
		audios, err := cli.AudioByAlias(aliasID)
		if err != nil {
			t.Fatalf("AudioByAlias() failed: %v", err)
		}
		playNonEmpty := len(audios) > 0 && audios[0].MP3PlayURL != ""
		dur := 0
		if len(audios) > 0 {
			dur = audios[0].Duration
		}
		t.Logf("audio_by_alias: count=%d play_url_nonempty=%v duration=%d", len(audios), playNonEmpty, dur)
	}

	cmts, err := cli.ArticleComments(firstArt.Enid, 1, 5)
	if err != nil {
		t.Fatalf("ArticleComments() failed: %v", err)
	}
	t.Logf("article_comments: count=%d has_more=%v", len(cmts.List), cmts.HasMore)
}

package server

import (
	"errors"
	"strconv"
	"strings"

	"dedao-learn/internal/config"
	"dedao-learn/internal/db"
	"dedao-learn/internal/dedao"
)

// DedaoBackend 将 internal/config.SessionStore 与 internal/dedao.Client 适配为 server.Backend。
type DedaoBackend struct {
	sessions *config.SessionStore
}

// NewDedaoBackend 打开 dataDir 下的 session.json 并返回真实得到后端适配器。
func NewDedaoBackend(dataDir string) (*DedaoBackend, error) {
	st, err := config.OpenSession(dataDir)
	if err != nil {
		return nil, err
	}
	return &DedaoBackend{sessions: st}, nil
}

func mapDedaoErr(err error) error {
	if err == nil {
		return nil
	}
	var ae *dedao.APIError
	if errors.As(err, &ae) && ae != nil {
		kind := ae.Kind
		if kind == "" {
			kind = "upstream"
		}
		return &UpstreamError{Kind: kind, Code: ae.Code, Msg: ae.Msg}
	}
	return &UpstreamError{Kind: "upstream", Msg: err.Error()}
}

func (b *DedaoBackend) activeClient() (*dedao.Client, *config.Account, error) {
	acc := b.sessions.Active()
	if acc == nil {
		return nil, nil, ErrNotLoggedIn
	}
	return dedao.New(acc.Cookies), acc, nil
}

// clientOrAnon 已登录时携带账号 Cookie，未登录时使用匿名客户端（支持公开免费课程试读）。
func (b *DedaoBackend) clientOrAnon() *dedao.Client {
	if acc := b.sessions.Active(); acc != nil {
		return dedao.New(acc.Cookies)
	}
	return dedao.New(dedao.CookieOptions{})
}

// LoggedIn 当前是否存在激活账号。
func (b *DedaoBackend) LoggedIn() bool {
	return b.sessions != nil && b.sessions.Active() != nil
}

// CurrentUser 查询当前激活账号信息，并顺手刷新本地缓存的昵称与头像。
func (b *DedaoBackend) CurrentUser() (*UserInfo, error) {
	cli, acc, err := b.activeClient()
	if err != nil {
		return nil, err
	}
	u, err := cli.User()
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	if u.Nickname != "" && (u.Nickname != acc.Name || (u.Avatar != "" && u.Avatar != acc.Avatar)) {
		updated := *acc
		updated.Name = u.Nickname
		if u.Avatar != "" {
			updated.Avatar = u.Avatar
		}
		_ = b.sessions.Upsert(updated, true)
	}
	return &UserInfo{
		UIDHazy:         nz(u.UIDHazy, acc.UIDHazy),
		Nickname:        nz(u.Nickname, acc.Name),
		Avatar:          nz(u.Avatar, acc.Avatar),
		TodayStudyTime:  u.TodayStudyTime,
		StudySerialDays: u.StudySerialDays,
	}, nil
}

// Accounts 列出全部已保存账号（绝不包含 Cookie）。
func (b *DedaoBackend) Accounts() []AccountInfo {
	active := b.sessions.Active()
	activeUID := ""
	if active != nil {
		activeUID = active.UIDHazy
	}
	accs := b.sessions.Accounts()
	out := make([]AccountInfo, 0, len(accs))
	for _, a := range accs {
		out = append(out, AccountInfo{
			UIDHazy: a.UIDHazy,
			Name:    a.Name,
			Avatar:  a.Avatar,
			Active:  a.UIDHazy == activeUID,
		})
	}
	return out
}

type dedaoQRFlow struct {
	qr *dedao.QRSession
	b  *DedaoBackend
}

func (f *dedaoQRFlow) Image() string    { return f.qr.QRImage }
func (f *dedaoQRFlow) ExpiresAt() int64 { return f.qr.ExpiresAt }
func (f *dedaoQRFlow) Check() (int, *UserInfo, error) {
	st, cookieStr, err := f.qr.Check()
	if err != nil {
		return 0, nil, mapDedaoErr(err)
	}
	if st != 1 {
		return st, nil, nil
	}
	u, err := f.b.LoginWithCookie(cookieStr)
	if err != nil {
		return 0, nil, err
	}
	return 1, u, nil
}

// StartQRLogin 开启得到扫码登录会话。
func (b *DedaoBackend) StartQRLogin() (QRFlow, error) {
	qr, err := dedao.NewLoginFlow()
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	return &dedaoQRFlow{qr: qr, b: b}, nil
}

// LoginWithCookie 解析并验证 Cookie，成功后以 0600 保存到 session.json。
func (b *DedaoBackend) LoginWithCookie(rawCookie string) (*UserInfo, error) {
	opts := dedao.ParseCookieString(rawCookie)
	return b.verifyAndSaveCookies(opts, "", "", "")
}

func (b *DedaoBackend) verifyAndSaveCookies(opts dedao.CookieOptions, fallbackUID, fallbackName, fallbackAvatar string) (*UserInfo, error) {
	cli := dedao.New(opts)
	u, err := cli.User()
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	uid := nz(u.UIDHazy, fallbackUID)
	if uid == "" {
		return nil, &UpstreamError{Kind: "unauthorized", Code: 401, Msg: "登录态无效，未能获取用户信息"}
	}
	name := nz(u.Nickname, fallbackName)
	avatar := nz(u.Avatar, fallbackAvatar)
	if err := b.sessions.Upsert(config.Account{
		UIDHazy: uid,
		Name:    name,
		Avatar:  avatar,
		Cookies: opts,
	}, true); err != nil {
		return nil, err
	}
	return &UserInfo{
		UIDHazy:         uid,
		Nickname:        name,
		Avatar:          avatar,
		TodayStudyTime:  u.TodayStudyTime,
		StudySerialDays: u.StudySerialDays,
	}, nil
}

// LocalSessions 扫描本机可只读导入的 dedao-dl 会话摘要。
func (b *DedaoBackend) LocalSessions() []LocalSessionInfo {
	found := config.FindLocalSessions()
	out := make([]LocalSessionInfo, 0, len(found))
	for _, s := range found {
		out = append(out, LocalSessionInfo{
			UIDHazy: s.UIDHazy,
			Name:    s.Name,
			Avatar:  s.Avatar,
			Source:  s.Source,
		})
	}
	return out
}

// ImportLocalSession 只读导入本机已有会话并激活。
func (b *DedaoBackend) ImportLocalSession(uidHazy string) (*UserInfo, error) {
	opts, err := config.LoadLocalSessionCookies(uidHazy)
	if err != nil {
		return nil, &UpstreamError{Kind: "bad_request", Code: 400, Msg: "未找到指定的本机会话"}
	}
	var fbName, fbAvatar string
	for _, s := range config.FindLocalSessions() {
		if s.UIDHazy == uidHazy {
			fbName = s.Name
			fbAvatar = s.Avatar
			break
		}
	}
	return b.verifyAndSaveCookies(opts, uidHazy, fbName, fbAvatar)
}

// SwitchAccount 切换已保存的激活账号。
func (b *DedaoBackend) SwitchAccount(uidHazy string) (*UserInfo, error) {
	if err := b.sessions.Switch(uidHazy); err != nil {
		return nil, &UpstreamError{Kind: "not_found", Code: 404, Msg: "目标账号不存在"}
	}
	return b.CurrentUser()
}

// Logout 退出账号。
func (b *DedaoBackend) Logout(uidHazy string) error {
	return b.sessions.Logout(uidHazy)
}

// Categories 查询已购分类计数。
func (b *DedaoBackend) Categories() ([]CategoryCount, error) {
	cli, _, err := b.activeClient()
	if err != nil {
		return nil, err
	}
	cats, err := cli.Categories()
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := make([]CategoryCount, 0, len(cats))
	for _, c := range cats {
		if !validCategory(c.Category) {
			continue
		}
		out = append(out, CategoryCount{
			Category: c.Category,
			Name:     c.Name,
			Count:    c.Count,
		})
	}
	return out, nil
}

func normUnixSec(ts int64) int64 {
	if ts > 1_000_000_000_000 {
		return ts / 1000
	}
	return ts
}

func clampLessonCounts(total, pub int) (int, int) {
	if total < pub {
		total = pub
	}
	return total, pub
}

func mapDedaoProduct(category string, p dedao.Product) db.Product {
	cat := nz(p.Category, category)
	kind := p.Kind
	if kind == "" {
		switch cat {
		case "ebook":
			kind = "ebook"
		case "odob":
			kind = "odob"
		default:
			kind = "course"
		}
	}
	total, pub := clampLessonCounts(nzInt(p.TotalCount, p.CourseNum), nzInt(p.PublishCount, p.PublishNum))
	alias := nz(p.AliasID, p.AudioDetail.AliasID)
	return db.Product{
		Enid:          p.Enid,
		Category:      cat,
		Title:         p.Title,
		Author:        p.Author,
		Intro:         p.Intro,
		Cover:         nz(p.Cover, p.Icon),
		Progress:      p.Progress,
		TotalCount:    total,
		PublishCount:  pub,
		IsFinished:    p.IsFinished || p.ClassFinished,
		RemoteGroup:   p.GroupTitle,
		LastStudiedAt: normUnixSec(p.LastActionTime),
		Kind:          kind,
		AliasID:       alias,
		ClassID:       int64(p.ClassID),
	}
}

// Products 拉取某分类的全部已购条目（已展开远程分组）。
func (b *DedaoBackend) Products(category string) ([]db.Product, error) {
	cli, _, err := b.activeClient()
	if err != nil {
		return nil, err
	}
	list, err := cli.ProductsAll(category)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := make([]db.Product, 0, len(list))
	for _, p := range list {
		if p.Enid == "" {
			continue
		}
		out = append(out, mapDedaoProduct(category, p))
	}
	return out, nil
}

// Recent 拉取得到云端最近学习记录。
func (b *DedaoBackend) Recent() ([]RecentEntry, error) {
	cli, acc, err := b.activeClient()
	if err != nil {
		return nil, err
	}
	page, err := cli.Recent(acc.UIDHazy, 0, 30)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := make([]RecentEntry, 0, len(page.List))
	for _, it := range page.List {
		out = append(out, RecentEntry{
			Enid:          it.Enid,
			Category:      it.Category,
			Title:         it.Title,
			Cover:         nz(it.Cover, nz(it.SquareImg, it.IndexImg)),
			LastStudiedAt: normUnixSec(it.LastStudiedAt),
			Progress:      it.Progress,
		})
	}
	return out, nil
}

func chapterKey(idStr string, id int) string {
	idStr = strings.TrimSpace(idStr)
	if idStr != "" && idStr != "0" {
		return idStr
	}
	if id > 0 {
		return strconv.Itoa(id)
	}
	return ""
}

func formatChapterTitle(orderName, name string) string {
	orderName = strings.TrimSpace(orderName)
	name = strings.TrimSpace(name)
	if orderName != "" && name != "" && !strings.Contains(name, orderName) {
		return orderName + " · " + name
	}
	return nz(name, orderName)
}

// Course 拉取课程 / 听书单本 / 名家讲书合集目录结构。
func (b *DedaoBackend) Course(enid string, cached *db.Product) (*CourseBundle, error) {
	cli := b.clientOrAnon()
	// 1. 听书单本：CONTRACT §4 规定 chapters 只有一个 lesson（enid = audio alias id，kind=odob）
	if cached != nil && cached.Kind == "odob" {
		aliasID := cached.AliasID
		dur := 0
		summary := cached.Intro
		if aliasID != "" {
			if audios, aErr := cli.AudioByAlias(aliasID); aErr == nil && len(audios) > 0 {
				dur = audios[0].Duration
				if audios[0].Summary != "" {
					summary = audios[0].Summary
				}
			}
		}
		lessonEnid := nz(aliasID, enid)
		return &CourseBundle{
			Product:  *cached,
			Intro:    cached.Intro,
			Lecturer: Lecturer{Name: cached.Author},
			Chapters: nil,
			Articles: []db.ArticleRow{{
				Kind:         "odob",
				Enid:         lessonEnid,
				ProductEnid:  enid,
				OrderNum:     1,
				Title:        cached.Title,
				Summary:      summary,
				Duration:     dur,
				AudioAliasID: lessonEnid,
			}},
		}, nil
	}

	// 2. 名家讲书合集
	if cached != nil && cached.Kind == "odobGroup" {
		return b.fetchOutsideGroup(cli, enid, cached)
	}

	// 3. 普通课程（若失败且未指明类型，尝试回退名家讲书合集）
	ci, err := cli.CourseInfo(enid)
	if err != nil {
		if cached == nil {
			if gb, gErr := b.fetchOutsideGroup(cli, enid, nil); gErr == nil {
				return gb, nil
			}
		}
		return nil, mapDedaoErr(err)
	}
	totalHint := nzInt(ci.ClassInfo.CurrentArticleCount, ci.ClassInfo.PhaseNum)
	arts, err := cli.ArticlesAll(enid, totalHint)
	if err != nil {
		return nil, mapDedaoErr(err)
	}

	var chapters []ChapterMeta
	if ci.ClassInfo.HasChapter != 0 && len(ci.ChapterList) > 0 {
		for _, ch := range ci.ChapterList {
			cid := chapterKey(ch.IDStr, ch.ID)
			if cid == "" {
				continue
			}
			chapters = append(chapters, ChapterMeta{
				ID:    cid,
				Title: formatChapterTitle(ch.OrderName, ch.Name),
			})
		}
	}

	rows := make([]db.ArticleRow, 0, len(arts))
	for i, a := range arts {
		aliasID := ""
		if a.Audio != nil && a.Audio.AliasID != "" {
			aliasID = a.Audio.AliasID
		} else if len(a.AudioAliasIds) > 0 {
			aliasID = a.AudioAliasIds[0]
		}
		cid := ""
		if len(chapters) > 0 {
			cid = chapterKey(a.ChapterIDStr, a.ChapterID)
		}
		rows = append(rows, db.ArticleRow{
			Kind:         "course",
			Enid:         a.Enid,
			ProductEnid:  enid,
			ChapterID:    cid,
			OrderNum:     nzInt(a.OrderNum, i+1),
			Seq:          i,
			Title:        a.Title,
			Summary:      a.Summary,
			PublishTime:  normUnixSec(a.PublishTime),
			Duration:     a.Duration(),
			HasVideo:     a.HasVideo(),
			IsRead:       a.IsRead,
			AudioAliasID: aliasID,
		})
	}

	prod := buildCourseProductFromClassInfo(enid, ci.ClassInfo, len(rows), cached)

	return &CourseBundle{
		Product: prod,
		Intro:   nz(ci.ClassInfo.Intro, ci.ClassInfo.Highlight),
		Lecturer: Lecturer{
			Name:   ci.ClassInfo.LecturerName,
			Title:  nz(ci.ClassInfo.LecturerTitle, ci.ClassInfo.LecturerIntro),
			Avatar: ci.ClassInfo.LecturerAvatar,
		},
		Chapters: chapters,
		Articles: rows,
	}, nil
}

func buildCourseProductFromClassInfo(enid string, ci dedao.ClassInfo, rowsLen int, cached *db.Product) db.Product {
	pubCount := nzInt(ci.CurrentArticleCount, rowsLen)
	if rowsLen > pubCount {
		pubCount = rowsLen
	}
	totalCount, pubCount := clampLessonCounts(nzInt(ci.PhaseNum, pubCount), pubCount)
	prod := db.Product{
		Enid:         enid,
		Category:     "bauhinia",
		Kind:         "course",
		ClassID:      int64(ci.ID),
		Title:        ci.Name,
		Author:       nz(ci.LecturerName, ci.LecturerNameAndTitle),
		Intro:        nz(ci.Intro, ci.Highlight),
		Cover:        nz(ci.IndexImg, nz(ci.SquareImg, ci.Logo)),
		TotalCount:   totalCount,
		PublishCount: pubCount,
		IsFinished:   ci.IsFinished == 1,
	}
	if cached != nil {
		prod.Category = nz(cached.Category, prod.Category)
		prod.CustomGroup = cached.CustomGroup
		prod.Pinned = cached.Pinned
		prod.RemoteGroup = cached.RemoteGroup
		prod.Progress = cached.Progress
		prod.LastStudiedAt = cached.LastStudiedAt
	}
	return prod
}

func (b *DedaoBackend) fetchOutsideGroup(cli *dedao.Client, enid string, cached *db.Product) (*CourseBundle, error) {
	od, err := cli.OutsideDetail(enid)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	rows := make([]db.ArticleRow, 0, len(od.Items))
	for i, it := range od.Items {
		alias := nz(it.Extra.AudioAliasID, nz(it.Extra.OdobAudioDetail.AliasID, it.Extra.Enid))
		if alias == "" {
			continue
		}
		rows = append(rows, db.ArticleRow{
			Kind:         "odob",
			Enid:         alias,
			ProductEnid:  enid,
			OrderNum:     i + 1,
			Seq:          i,
			Title:        it.Title,
			Summary:      nz(it.Summary, it.Intro),
			PublishTime:  normUnixSec(it.Extra.PublishTime),
			Duration:     nzInt(it.Extra.Duration, it.Extra.OdobAudioDetail.Duration),
			IsRead:       it.Extra.ProgressIsFinish,
			AudioAliasID: alias,
		})
	}
	totalCount, pubCount := clampLessonCounts(nzInt(od.Count, len(rows)), len(rows))
	prod := db.Product{
		Enid:         enid,
		Category:     "odob",
		Kind:         "odobGroup",
		Title:        od.SPU.Title,
		Author:       od.SPU.Extra.TeacherName,
		Intro:        nz(od.SPU.Intro, od.SPU.Extra.IntroText),
		Cover:        od.SPU.Icon,
		TotalCount:   totalCount,
		PublishCount: pubCount,
	}
	if cached != nil {
		prod.CustomGroup = cached.CustomGroup
		prod.Pinned = cached.Pinned
		prod.RemoteGroup = cached.RemoteGroup
		prod.Progress = cached.Progress
		prod.LastStudiedAt = cached.LastStudiedAt
	}
	return &CourseBundle{
		Product: prod,
		Intro:   prod.Intro,
		Lecturer: Lecturer{
			Name:   od.SPU.Extra.TeacherName,
			Title:  od.SPU.Extra.TeacherIntro,
			Avatar: od.SPU.Extra.TeacherAvatar,
		},
		Chapters: nil,
		Articles: rows,
	}, nil
}

func convertDedaoBlocks(src []dedao.Block) []db.Block {
	out := make([]db.Block, 0, len(src))
	for _, blk := range src {
		b := db.Block{
			Type:   blk.Type,
			Level:  blk.Level,
			Text:   blk.Text,
			URL:    blk.URL,
			Legend: blk.Legend,
			Width:  blk.Width,
			Height: blk.Height,
		}
		if len(blk.Runs) > 0 {
			b.Runs = make([]db.Run, len(blk.Runs))
			for i, r := range blk.Runs {
				b.Runs[i] = db.Run{Text: r.Text, Bold: r.Bold, Highlight: r.Highlight, Link: r.Link}
			}
		}
		if len(blk.Items) > 0 {
			b.Items = make([][]db.Run, len(blk.Items))
			for i, row := range blk.Items {
				b.Items[i] = make([]db.Run, len(row))
				for j, r := range row {
					b.Items[i][j] = db.Run{Text: r.Text, Bold: r.Bold, Highlight: r.Highlight, Link: r.Link}
				}
			}
		}
		out = append(out, b)
	}
	return out
}

// Lesson 拉取单讲结构化正文与音视频元数据。
func (b *DedaoBackend) Lesson(kind, enid string) (*LessonBundle, error) {
	cli := b.clientOrAnon()
	aType := 1
	if kind == "odob" {
		aType = 2
	}
	lc, err := cli.Lesson(aType, enid)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	lb := &LessonBundle{
		Kind:      kind,
		Enid:      enid,
		Blocks:    convertDedaoBlocks(lc.Blocks),
		PlainText: lc.PlainText,
	}
	if lc.Info != nil {
		lb.ProductEnid = nz(lc.Info.ClassEnid, lc.Info.ClassInfo.Enid)
		lb.ProductTitle = nz(lc.Info.ClassTitle, lc.Info.ClassInfo.Name)
		lb.Title = nz(lc.Info.ArticleTitle, lc.Info.ArticleInfo.Title)
		lb.Summary = lc.Info.ArticleInfo.Summary
		lb.Author = lc.Info.ClassInfo.LecturerName
		lb.OrderNum = lc.Info.ArticleInfo.OrderNum
		lb.PublishTime = normUnixSec(lc.Info.ArticleInfo.PublishTime)
		lb.ChapterID = chapterKey(lc.Info.ArticleInfo.ChapterIDStr, lc.Info.ArticleInfo.ChapterID)
		if len(lc.Info.ArticleInfo.AudioAliasIds) > 0 {
			lb.AudioAliasID = lc.Info.ArticleInfo.AudioAliasIds[0]
		}
	}
	if lc.Audio != nil {
		if lb.Title == "" {
			lb.Title = lc.Audio.Title
		}
		if lb.Author == "" {
			lb.Author = lc.Audio.ReaderName
		}
		if lb.Summary == "" {
			lb.Summary = lc.Audio.Summary
		}
		if lb.ProductEnid == "" && lc.Audio.OdobGroupEnid != "" {
			lb.ProductEnid = lc.Audio.OdobGroupEnid
		}
		if lb.AudioAliasID == "" {
			lb.AudioAliasID = lc.Audio.AliasID
		}
		lb.Duration = lc.Audio.Duration
		if lc.Audio.MP3PlayURL != "" {
			lb.Audio = &AudioMeta{
				URL:      lc.Audio.MP3PlayURL,
				Duration: lc.Audio.Duration,
				Title:    nz(lc.Audio.Title, lb.Title),
			}
		}
	}
	if lc.Video != nil && lc.Video.URL != "" {
		lb.Video = &VideoMeta{
			URL:      lc.Video.URL,
			Caption:  lc.Video.Caption,
			Cover:    lc.Video.Cover,
			Duration: lc.Video.Duration,
		}
		if lb.Duration == 0 {
			lb.Duration = lc.Video.Duration
		}
	}
	return lb, nil
}

// LessonAudioURL 快速解析单讲音频真实播放地址（优先走 AudioByAlias）。
func (b *DedaoBackend) LessonAudioURL(kind, enid, audioAliasID string) (string, error) {
	cli := b.clientOrAnon()
	alias := audioAliasID
	if kind == "odob" && alias == "" {
		alias = enid
	}
	if alias != "" {
		if list, aErr := cli.AudioByAlias(alias); aErr == nil && len(list) > 0 && list[0].MP3PlayURL != "" {
			return list[0].MP3PlayURL, nil
		}
	}
	lb, err := b.Lesson(kind, enid)
	if err != nil {
		return "", err
	}
	if lb.Audio == nil || lb.Audio.URL == "" {
		return "", nil
	}
	return lb.Audio.URL, nil
}

// Comments 获取单讲热门留言。
func (b *DedaoBackend) Comments(_, enid string, page, limit int) (*CommentPage, error) {
	cli := b.clientOrAnon()
	cp, err := cli.ArticleComments(enid, page, limit)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := &CommentPage{
		List:    make([]Comment, 0, len(cp.List)),
		HasMore: cp.HasMore,
	}
	for _, c := range cp.List {
		out.List = append(out.List, Comment{
			ID:          c.ID,
			Author:      c.Author,
			Avatar:      c.Avatar,
			Content:     c.Content,
			Likes:       c.Likes,
			Reply:       c.Reply,
			ReplyAuthor: c.ReplyAuthor,
			CreateTime:  normUnixSec(c.CreateTime),
		})
	}
	return out, nil
}

// EbookInfo 获取电子书详情与章节目录。
func (b *DedaoBackend) EbookInfo(enid string) (*EbookInfo, error) {
	cli, _, err := b.activeClient()
	if err != nil {
		return nil, err
	}
	det, err := cli.EbookDetail(enid)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	chs, err := cli.EbookChapters(enid)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	chapters := make([]EbookChapter, 0, len(chs))
	for _, c := range chs {
		chapters = append(chapters, EbookChapter{
			ChapterID: c.ChapterID,
			Title:     c.Title,
			Index:     c.Index,
		})
	}
	return &EbookInfo{
		Title:    nz(det.Title, det.OperatingTitle),
		Author:   nz(det.Author, det.BookAuthor),
		Cover:    det.Cover,
		Chapters: chapters,
	}, nil
}

// EbookPages 按版式获取电子书分页 SVG（底层由 dedao 客户端执行 0.2 req/s 令牌桶限流与 AES 解密）。
func (b *DedaoBackend) EbookPages(enid, chapterID string, index int, layout EbookLayout) (*EbookChunk, error) {
	cli, _, err := b.activeClient()
	if err != nil {
		return nil, err
	}
	chunk, err := cli.EbookPages(enid, chapterID, index, dedao.PageLayout{
		Width:      layout.Width,
		Height:     layout.Height,
		FontSize:   layout.FontSize,
		LineHeight: layout.LineHeight,
		FontFamily: layout.FontFamily,
	})
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	pages := make([]EbookPage, 0, len(chunk.Pages))
	for _, p := range chunk.Pages {
		pages = append(pages, EbookPage{
			SVG:    p.SVG,
			Width:  p.Width,
			Height: p.Height,
		})
	}
	return &EbookChunk{
		Pages:     pages,
		IsEnd:     chunk.IsEnd,
		NextIndex: chunk.NextIndex,
	}, nil
}

// EbookNotes 获取电子书云端书摘与笔记。
func (b *DedaoBackend) EbookNotes(enid string) ([]EbookNote, error) {
	cli, _, err := b.activeClient()
	if err != nil {
		return nil, err
	}
	notes, err := cli.EbookNotes(enid)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := make([]EbookNote, 0, len(notes))
	for _, n := range notes {
		out = append(out, EbookNote{
			Text:         n.Text,
			Note:         n.Note,
			ChapterTitle: n.ChapterTitle,
			CreateTime:   normUnixSec(n.CreateTime),
		})
	}
	return out, nil
}

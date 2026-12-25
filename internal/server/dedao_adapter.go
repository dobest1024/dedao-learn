package server

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"dedao-learn/internal/config"
	"dedao-learn/internal/db"
	"dedao-learn/internal/dedao"
)

const (
	dedaoCommentSourceCourse = 65
	dedaoCommentSourceOdob   = 13
	odobCommentMetaTTL       = 5 * time.Minute
)

type courseBriefMeta struct {
	cover        string
	author       string
	intro        string
	episodeCount int
}

type odobCommentMeta struct {
	topicEnid   string
	hasPlayAuth bool
	expiresAt   time.Time
}

// DedaoBackend 将 internal/config.SessionStore 与 internal/dedao.Client 适配为 server.Backend。
type DedaoBackend struct {
	sessions *config.SessionStore
	baseURL  string // 仅测试覆盖上游地址使用

	briefMu     sync.Mutex
	courseBrief map[string]courseBriefMeta

	odobMetaMu sync.Mutex
	odobMeta   map[string]odobCommentMeta
}

// NewDedaoBackend 打开 dataDir 下的 session.json 并返回真实得到后端适配器。
func NewDedaoBackend(dataDir string) (*DedaoBackend, error) {
	st, err := config.OpenSession(dataDir)
	if err != nil {
		return nil, err
	}
	return &DedaoBackend{
		sessions:    st,
		courseBrief: make(map[string]courseBriefMeta),
		odobMeta:    make(map[string]odobCommentMeta),
	}, nil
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

// SetBaseURLForTest 覆盖得到上游 BaseURL（仅供 httptest 集成单测使用）。
func (b *DedaoBackend) SetBaseURLForTest(u string) *DedaoBackend {
	b.baseURL = strings.TrimRight(strings.TrimSpace(u), "/")
	return b
}

func (b *DedaoBackend) newClient(opts dedao.CookieOptions) *dedao.Client {
	cli := dedao.New(opts)
	if b.baseURL != "" {
		cli.SetBaseURL(b.baseURL)
	}
	return cli
}

func (b *DedaoBackend) activeClient() (*dedao.Client, *config.Account, error) {
	acc := b.sessions.Active()
	if acc == nil {
		return nil, nil, ErrNotLoggedIn
	}
	return b.newClient(acc.Cookies), acc, nil
}

// clientOrAnon 已登录时携带账号 Cookie，未登录时使用匿名客户端（支持公开免费课程试读）。
func (b *DedaoBackend) clientOrAnon() *dedao.Client {
	if acc := b.sessions.Active(); acc != nil {
		return b.newClient(acc.Cookies)
	}
	return b.newClient(dedao.CookieOptions{})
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
}

func (f *dedaoQRFlow) Image() string    { return f.qr.QRImage }
func (f *dedaoQRFlow) ExpiresAt() int64 { return f.qr.ExpiresAt }
func (f *dedaoQRFlow) Check() (int, string, error) {
	st, cookieStr, err := f.qr.Check()
	if err != nil {
		return 0, "", mapDedaoErr(err)
	}
	return st, cookieStr, nil
}

// StartQRLogin 开启得到扫码登录会话。
func (b *DedaoBackend) StartQRLogin() (QRFlow, error) {
	qr, err := dedao.NewLoginFlow()
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	return &dedaoQRFlow{qr: qr}, nil
}

// LoginWithCookie 解析并验证 Cookie，成功后以 0600 保存到 session.json。
func (b *DedaoBackend) LoginWithCookie(rawCookie string) (*UserInfo, error) {
	opts := dedao.ParseCookieString(rawCookie)
	return b.verifyAndSaveCookies(opts, "", "", "")
}

func (b *DedaoBackend) verifyAndSaveCookies(opts dedao.CookieOptions, fallbackUID, fallbackName, fallbackAvatar string) (*UserInfo, error) {
	cli := b.newClient(opts)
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

// SwitchAccount 切换已保存的激活账号。
func (b *DedaoBackend) SwitchAccount(uidHazy string) (*UserInfo, error) {
	if err := b.sessions.Switch(uidHazy); err != nil {
		return nil, &UpstreamError{Kind: "not_found", Code: 404, Msg: "目标账号不存在"}
	}
	u, err := b.CurrentUser()
	if err != nil {
		// 登录态已失效时直接透传 unauthorized，避免伪装成在线切换成功。
		if ue, ok := asUpstreamError(err); ok && ue.Kind == "unauthorized" {
			return nil, err
		}
		// 切换已经持久化，离线/网络或 5xx 异常时仍返回本地身份，避免前端保留旧账号。
		if acc := b.sessions.Active(); acc != nil && acc.UIDHazy == uidHazy {
			return &UserInfo{UIDHazy: acc.UIDHazy, Nickname: acc.Name, Avatar: acc.Avatar}, nil
		}
	}
	return u, err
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

// CatalogFilter 查询官方全部分类目录筛选选项（免登录可用）。
func (b *DedaoBackend) CatalogFilter(q CatalogQuery) (*CatalogFilter, error) {
	cli := b.clientOrAnon()
	res, err := cli.CatalogFilter(toDedaoCatalogQuery(q))
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	return &CatalogFilter{
		Total:        res.Total,
		ProductTypes: mapDedaoCatalogOptions(res.ProductTypes),
		Navigations:  mapDedaoCatalogOptions(res.Navigations),
		Sorts:        mapDedaoCatalogOptions(res.Sorts),
	}, nil
}

// CatalogProducts 查询官方全部分类目录分页内容列表（免登录可用）。
func (b *DedaoBackend) CatalogProducts(q CatalogQuery) (*CatalogPage, error) {
	cli := b.clientOrAnon()
	page, err := cli.CatalogProducts(toDedaoCatalogQuery(q))
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	list := make([]CatalogItem, 0, len(page.List))
	for _, it := range page.List {
		list = append(list, mapDedaoCatalogItem(it))
	}
	return &CatalogPage{
		List:      list,
		Total:     page.Total,
		HasMore:   page.HasMore,
		RequestID: page.RequestID,
	}, nil
}

// CatalogSearch 查询得到官方全站搜索建议，或空关键词时返回热搜词（免登录可用）。
func (b *DedaoBackend) CatalogSearch(q string) (*CatalogSearchResult, error) {
	cli := b.clientOrAnon()
	q = strings.TrimSpace(q)
	if q == "" {
		hot, err := cli.SearchHot()
		if err != nil {
			return nil, mapDedaoErr(err)
		}
		if hot == nil {
			hot = []string{}
		}
		return &CatalogSearchResult{
			Hot:  hot,
			List: []CatalogItem{},
		}, nil
	}

	items, err := cli.SearchSuggest(q, 10)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	list := make([]CatalogItem, 0, len(items))
	for _, it := range items {
		list = append(list, mapDedaoCatalogItem(it))
	}

	// SearchSuggest 的课程条目（type=66）不含封面图，针对前 5 门课程并发补齐封面与讲数并缓存
	var missingIdx []int
	for i := range list {
		if list[i].Kind == "course" && list[i].Cover == "" && list[i].Enid != "" {
			missingIdx = append(missingIdx, i)
			if len(missingIdx) >= 5 {
				break
			}
		}
	}
	if len(missingIdx) > 0 {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 4)
		for _, idx := range missingIdx {
			enid := list[idx].Enid
			b.briefMu.Lock()
			cachedBrief, ok := b.courseBrief[enid]
			b.briefMu.Unlock()
			if ok {
				applyCourseBrief(&list[idx], cachedBrief)
				continue
			}
			wg.Add(1)
			go func(slot int, courseEnid string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				ci, cErr := cli.CourseInfo(courseEnid)
				if cErr != nil || ci == nil {
					return
				}
				meta := courseBriefMeta{
					cover:        nz(ci.ClassInfo.IndexImg, nz(ci.ClassInfo.SquareImg, ci.ClassInfo.Logo)),
					author:       nz(ci.ClassInfo.LecturerNameAndTitle, ci.ClassInfo.LecturerName),
					intro:        nz(ci.ClassInfo.Intro, ci.ClassInfo.Highlight),
					episodeCount: nzInt(ci.ClassInfo.PhaseNum, ci.ClassInfo.CurrentArticleCount),
				}
				b.briefMu.Lock()
				if len(b.courseBrief) > 512 {
					b.courseBrief = make(map[string]courseBriefMeta)
				}
				b.courseBrief[courseEnid] = meta
				b.briefMu.Unlock()
				applyCourseBrief(&list[slot], meta)
			}(idx, enid)
		}
		wg.Wait()
	}

	return &CatalogSearchResult{
		Hot:  []string{},
		List: list,
	}, nil
}

func applyCourseBrief(dst *CatalogItem, meta courseBriefMeta) {
	if dst.Cover == "" && meta.cover != "" {
		dst.Cover = meta.cover
	}
	if meta.author != "" && (dst.Author == "" || !strings.Contains(dst.Author, "·")) {
		dst.Author = meta.author
	}
	if dst.Intro == "" && meta.intro != "" {
		dst.Intro = meta.intro
	}
	if dst.EpisodeCount == 0 && meta.episodeCount > 0 {
		dst.EpisodeCount = meta.episodeCount
		if dst.PriceDesc == "" {
			dst.PriceDesc = "讲"
		}
	}
}

func toDedaoCatalogQuery(q CatalogQuery) dedao.CatalogQuery {
	return dedao.CatalogQuery{
		ProductType:  q.ProductType,
		NavigationID: q.NavigationID,
		LabelID:      q.LabelID,
		ClassfcName:  q.ClassfcName,
		NavType:      q.NavType,
		Sort:         q.Sort,
		Page:         q.Page,
		PageSize:     q.PageSize,
		RequestID:    q.RequestID,
	}
}

func mapDedaoCatalogOptions(src []dedao.CatalogOption) []CatalogOption {
	if len(src) == 0 {
		return nil
	}
	out := make([]CatalogOption, 0, len(src))
	for _, o := range src {
		out = append(out, CatalogOption{
			Name:       o.Name,
			Value:      o.Value,
			SubOptions: mapDedaoCatalogOptions(o.SubOptions),
		})
	}
	return out
}

func mapDedaoCatalogItem(it dedao.CatalogItem) CatalogItem {
	return CatalogItem{
		Enid:           it.Enid,
		Kind:           it.Kind,
		ItemType:       it.ItemType,
		ProductType:    it.ProductType,
		Title:          it.Title,
		Intro:          it.Intro,
		Author:         it.Author,
		Cover:          it.Cover,
		CornerImg:      it.CornerImg,
		EpisodeCount:   it.EpisodeCount,
		PriceDesc:      it.PriceDesc,
		Duration:       it.Duration,
		Score:          it.Score,
		UserScoreCount: it.UserScoreCount,
		LearnCount:     it.LearnCount,
		IsBuy:          it.IsBuy,
		IsVip:          it.IsVip,
		HasPlayAuth:    it.HasPlayAuth,
		InShelf:        it.InShelf,
		AliasID:        it.AliasID,
		DdURL:          it.DdURL,
		PublishTime:    it.PublishTime,
	}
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

// Course 拉取课程 / 听书单本 / 名家讲书合集目录结构（支持免登录浏览与自动类型探测）。
func (b *DedaoBackend) Course(enid string, cached *db.Product) (*CourseBundle, error) {
	cli := b.clientOrAnon()
	// 1. 听书单本：CONTRACT §4 规定 chapters 只有一个 lesson（enid = audio alias id，kind=odob）
	if cached != nil && cached.Kind == "odob" {
		return b.fetchSingleOdob(cli, enid, cached)
	}

	// 2. 名家讲书合集
	if cached != nil && cached.Kind == "odobGroup" {
		return b.fetchOutsideGroup(cli, enid, cached)
	}

	// 3. 普通课程（若失败且未指明为 course，自动回退探测名家讲书合集 -> 单本听书）
	ci, err := cli.CourseInfo(enid)
	if err != nil || (ci.ClassInfo.ID == 0 && strings.TrimSpace(ci.ClassInfo.Name) == "") {
		if cached == nil || cached.Kind == "" {
			if gb, gErr := b.fetchOutsideGroup(cli, enid, nil); gErr == nil {
				return gb, nil
			}
			if ob, oErr := b.fetchSingleOdob(cli, enid, nil); oErr == nil {
				return ob, nil
			}
		}
		if err != nil {
			return nil, mapDedaoErr(err)
		}
		return nil, &UpstreamError{Kind: "not_found", Code: 404, Msg: "未找到对应的课程"}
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

	inLib := cached != nil && cached.InLibrary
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
			IsFreeTry:    !inLib && !bool(a.IsBuy) && (a.IsFreeTry || a.IsUserFreeTry),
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

func (b *DedaoBackend) fetchSingleOdob(cli *dedao.Client, enid string, cached *db.Product) (*CourseBundle, error) {
	od, err := cli.OdobAudioDetail(enid)
	if err != nil && cached != nil && cached.AliasID != "" && cached.AliasID != enid {
		od, err = cli.OdobAudioDetail(cached.AliasID)
	}
	if err == nil && od != nil && (od.Title != "" || od.AliasID != "") {
		var cachedTitle, cachedAuthor, cachedIntro, cachedCover, cachedAlias string
		if cached != nil {
			cachedTitle = cached.Title
			cachedAuthor = cached.Author
			cachedIntro = cached.Intro
			cachedCover = cached.Cover
			cachedAlias = cached.AliasID
		}
		aliasID := nz(od.AliasID, nz(cachedAlias, enid))
		prod := db.Product{
			Enid:         enid,
			Category:     "odob",
			Kind:         "odob",
			AliasID:      aliasID,
			Title:        nz(od.Title, cachedTitle),
			Author:       nz(od.Author, cachedAuthor),
			Intro:        nz(od.Summary, cachedIntro),
			Cover:        nz(od.Cover, cachedCover),
			TotalCount:   1,
			PublishCount: 1,
			IsFinished:   true,
		}
		if cached != nil {
			prod.CustomGroup = cached.CustomGroup
			prod.Pinned = cached.Pinned
			prod.InLibrary = cached.InLibrary
			prod.RemoteGroup = cached.RemoteGroup
			prod.Progress = cached.Progress
			prod.LastStudiedAt = cached.LastStudiedAt
		}
		return &CourseBundle{
			Product: prod,
			Intro:   nz(od.Intro, prod.Intro),
			Lecturer: Lecturer{
				Name:   prod.Author,
				Title:  od.AuthorIntro,
				Avatar: od.AuthorAvatar,
			},
			Chapters: nil,
			Articles: []db.ArticleRow{{
				Kind:         "odob",
				Enid:         aliasID,
				ProductEnid:  enid,
				OrderNum:     1,
				Title:        prod.Title,
				Summary:      nz(od.Summary, prod.Intro),
				PublishTime:  normUnixSec(od.PublishTime),
				Duration:     od.Duration,
				IsFreeTry:    !od.IsBuy && !od.InShelf && (cached == nil || !cached.InLibrary) && (od.IsLimitFree || od.TrialDuration > 0),
				AudioAliasID: aliasID,
			}},
		}, nil
	}

	// 离线兜底：本地已同步的已购听书仍可由 cached 构建目录
	if cached != nil && cached.Title != "" {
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
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	return nil, &UpstreamError{Kind: "not_found", Code: 404, Msg: "未找到对应的听书内容"}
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
		prod.InLibrary = cached.InLibrary
		prod.RemoteGroup = cached.RemoteGroup
		prod.Progress = cached.Progress
		prod.LastStudiedAt = cached.LastStudiedAt
	}
	return prod
}

func cleanPossibleASTText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "[{") {
		if _, _, plain, err := dedao.ParseArticleContent(trimmed); err == nil && strings.TrimSpace(plain) != "" {
			return strings.TrimSpace(plain)
		}
	}
	return trimmed
}

func (b *DedaoBackend) fetchOutsideGroup(cli *dedao.Client, enid string, cached *db.Product) (*CourseBundle, error) {
	od, err := cli.OutsideDetail(enid)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	if strings.TrimSpace(od.SPU.Title) == "" && len(od.Items) == 0 {
		return nil, &UpstreamError{Kind: "not_found", Code: 404, Msg: "未找到对应的讲书合集"}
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
			Summary:      nz(it.Summary, cleanPossibleASTText(it.Intro)),
			PublishTime:  normUnixSec(it.Extra.PublishTime),
			Duration:     nzInt(it.Extra.Duration, it.Extra.OdobAudioDetail.Duration),
			IsRead:       it.Extra.ProgressIsFinish,
			AudioAliasID: alias,
		})
	}
	totalCount, pubCount := clampLessonCounts(nzInt(od.Count, len(rows)), len(rows))
	fullIntro := cleanPossibleASTText(nz(od.SPU.Intro, od.SPU.Extra.IntroText))
	shortIntro := nz(strings.TrimSpace(od.SPU.Summary), fullIntro)
	prod := db.Product{
		Enid:         enid,
		Category:     "odob",
		Kind:         "odobGroup",
		Title:        od.SPU.Title,
		Author:       od.SPU.Extra.TeacherName,
		Intro:        shortIntro,
		Cover:        od.SPU.Icon,
		TotalCount:   totalCount,
		PublishCount: pubCount,
	}
	if cached != nil {
		prod.CustomGroup = cached.CustomGroup
		prod.Pinned = cached.Pinned
		prod.InLibrary = cached.InLibrary
		prod.RemoteGroup = cached.RemoteGroup
		prod.Progress = cached.Progress
		prod.LastStudiedAt = cached.LastStudiedAt
		prod.IsFinished = cached.IsFinished
	}
	return &CourseBundle{
		Product: prod,
		Intro:   nz(fullIntro, shortIntro),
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

const lockedLessonMsg = "该讲为付费内容，登录已购或开通会员后可学习"
const lockedEbookMsg = "该电子书需登录已购或开通电子书会员后阅读"

func isPaywallErr(err error, loggedIn bool) bool {
	var ae *dedao.APIError
	if !errors.As(err, &ae) || ae == nil {
		return false
	}
	if !loggedIn && ae.Kind == dedao.ErrKindUnauthorized {
		return true
	}
	if ae.Kind == dedao.ErrKindBusiness {
		lower := strings.ToLower(ae.Msg)
		for _, kw := range []string{"user no legal", "未购买", "请购买", "无权限", "购买后", "开通会员", "会员专享", "付费", "read token 为空"} {
			if strings.Contains(lower, kw) || strings.Contains(ae.Msg, kw) {
				return true
			}
		}
	}
	return false
}

// Lesson 拉取单讲结构化正文与音视频元数据（未购锁定单讲返回友好 forbidden 中文提示）。
func (b *DedaoBackend) Lesson(kind, enid string) (*LessonBundle, error) {
	cli := b.clientOrAnon()
	aType := 1
	if kind == "odob" {
		aType = 2
	}
	lc, err := cli.Lesson(aType, enid)
	if err != nil {
		if isPaywallErr(err, b.LoggedIn()) {
			return nil, &UpstreamError{Kind: "forbidden", Code: 403, Msg: lockedLessonMsg}
		}
		return nil, mapDedaoErr(err)
	}
	hasMedia := (lc.Audio != nil && lc.Audio.MP3PlayURL != "") || (lc.Video != nil && lc.Video.URL != "")
	isAllowed := lc.Info != nil && (bool(lc.Info.IsBuy) || lc.Info.IsFreeTry || lc.Info.IsUserFreeTry)
	if len(lc.Blocks) == 0 && !hasMedia && !isAllowed {
		return nil, &UpstreamError{Kind: "forbidden", Code: 403, Msg: lockedLessonMsg}
	}
	isFreeTry := lc.Info != nil && !bool(lc.Info.IsBuy) && (lc.Info.IsFreeTry || lc.Info.IsUserFreeTry)

	lb := &LessonBundle{
		Kind:              kind,
		Enid:              enid,
		IsFreeTry:         isFreeTry,
		Blocks:            convertDedaoBlocks(lc.Blocks),
		PlainText:         lc.PlainText,
		Cover:             lc.Cover,
		AudioAliasID:      lc.ResolvedAliasID,
		HasFullManuscript: lc.HasFullManuscript,
		IsSummaryFallback: lc.IsSummaryFallback,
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
		if lb.AudioAliasID == "" && len(lc.Info.ArticleInfo.AudioAliasIds) > 0 {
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
		if list, aErr := cli.AudioByAlias(alias); aErr == nil && len(list) > 0 && list[0].MP3PlayURL != "" && !dedao.IsDRMMediaURL(list[0].MP3PlayURL) {
			return list[0].MP3PlayURL, nil
		}
	}
	lb, err := b.Lesson(kind, enid)
	if err != nil {
		return "", err
	}
	if lb.Audio != nil && lb.Audio.URL != "" && !dedao.IsDRMMediaURL(lb.Audio.URL) {
		return lb.Audio.URL, nil
	}
	// 纯视频课：以非加密 HLS 视频源兜底，供 ffmpeg 抽取离线音频
	if lb.Video != nil && lb.Video.URL != "" && !dedao.IsDRMMediaURL(lb.Video.URL) {
		return lb.Video.URL, nil
	}
	return "", nil
}

func proxyImgURL(u string) string {
	u = strings.TrimSpace(u)
	if u == "" || strings.HasPrefix(u, "/api/img?") || strings.HasPrefix(u, "data:") {
		return u
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return "/api/img?u=" + url.QueryEscape(u)
	}
	return u
}

func convertDedaoComment(c dedao.Comment) Comment {
	imgs := make([]CommentImage, 0, len(c.Images))
	for _, im := range c.Images {
		if u := proxyImgURL(im.URL); u != "" {
			imgs = append(imgs, CommentImage{URL: u, Width: im.Width, Height: im.Height})
		}
	}
	var topic *CommentTopicRef
	if c.TopicID != "" || c.TopicName != "" {
		topic = &CommentTopicRef{ID: c.TopicID, Name: c.TopicName}
	}
	return Comment{
		ID:          c.ID,
		Author:      c.Author,
		Avatar:      proxyImgURL(c.Avatar),
		AuthorUID:   c.AuthorUID,
		AuthorTag:   c.AuthorTag,
		IsV:         c.IsV,
		Follow:      c.Follow,
		Content:     c.Content,
		Images:      imgs,
		Likes:       c.Likes,
		IsLiked:     c.IsLiked,
		ReplyCount:  c.ReplyCount,
		Reply:       c.Reply,
		ReplyAuthor: c.ReplyAuthor,
		ReplyTime:   normUnixSec(c.ReplyTime),
		CreateTime:  normUnixSec(c.CreateTime),
		IsElite:     c.IsElite,
		IsMine:      c.IsMine,
		IsPrivate:   c.IsPrivate,
		Topic:       topic,
	}
}

func convertDedaoReply(r dedao.CommentReply) CommentReply {
	subs := make([]CommentReply, 0, len(r.Replies))
	for _, sub := range r.Replies {
		subs = append(subs, convertDedaoReply(sub))
	}
	return CommentReply{
		ID:         r.ID,
		Author:     r.Author,
		Avatar:     proxyImgURL(r.Avatar),
		AuthorUID:  r.AuthorUID,
		ReplyTo:    r.ReplyTo,
		Content:    r.Content,
		CreateTime: normUnixSec(r.CreateTime),
		ReplyCount: r.ReplyCount,
		Replies:    subs,
	}
}

// resolveOdobMeta 通过 OdobAudioDetail 解析听书的 topic_encode_id 与播放/评论授权（按 uid:enid 缓存 5 分钟）。
func (b *DedaoBackend) resolveOdobMeta(enid string) (topicEnid string, hasPlayAuth bool, err error) {
	enid = strings.TrimSpace(enid)
	if enid == "" {
		return "", false, nil
	}
	uid := ""
	if b.sessions != nil {
		if acc := b.sessions.Active(); acc != nil {
			uid = strings.TrimSpace(acc.UIDHazy)
		}
	}
	cacheKey := uid + ":" + enid
	now := time.Now()
	b.odobMetaMu.Lock()
	if entry, ok := b.odobMeta[cacheKey]; ok && now.Before(entry.expiresAt) {
		b.odobMetaMu.Unlock()
		return entry.topicEnid, entry.hasPlayAuth, nil
	}
	b.odobMetaMu.Unlock()

	cli := b.clientOrAnon()
	od, err := cli.OdobAudioDetail(enid)
	if err != nil {
		return "", false, mapDedaoErr(err)
	}
	topicEnid = strings.TrimSpace(od.Enid)
	hasPlayAuth = od.HasPlayAuth || od.IsBuy || od.InShelf

	b.odobMetaMu.Lock()
	if b.odobMeta == nil || len(b.odobMeta) > 512 {
		b.odobMeta = make(map[string]odobCommentMeta)
	}
	b.odobMeta[cacheKey] = odobCommentMeta{
		topicEnid:   topicEnid,
		hasPlayAuth: hasPlayAuth,
		expiresAt:   time.Now().Add(odobCommentMetaTTL),
	}
	b.odobMetaMu.Unlock()
	return topicEnid, hasPlayAuth, nil
}

// ResolveOdobCommentTarget 解析听书评论上游所需的 topic_encode_id 与当前账号是否有播放授权。
func (b *DedaoBackend) ResolveOdobCommentTarget(enid string) (string, bool, error) {
	return b.resolveOdobMeta(enid)
}

func (b *DedaoBackend) resolveCommentTarget(kind, enid, targetEnid string) (detailEnid string, sourceType int) {
	if kind != "odob" {
		return enid, dedaoCommentSourceCourse
	}
	detailEnid = strings.TrimSpace(targetEnid)
	if detailEnid == "" {
		if resolved, _, err := b.resolveOdobMeta(enid); err == nil && resolved != "" {
			detailEnid = resolved
		}
	}
	if detailEnid == "" {
		detailEnid = enid
	}
	return detailEnid, dedaoCommentSourceOdob
}

// Comments 获取单讲留言（支持精选/全部、综合排序/最新发布、只看作者回复）。
func (b *DedaoBackend) Comments(q CommentQuery) (*CommentPage, error) {
	cli := b.clientOrAnon()
	tab := q.Tab
	if tab != "all" {
		tab = "elite"
	}
	sortBy := q.Sort
	if sortBy != "create" {
		sortBy = "like"
	}
	detailEnid, sourceType := b.resolveCommentTarget(q.Kind, q.Enid, q.TargetEnid)
	cp, err := cli.ArticleCommentList(dedao.CommentListQuery{
		Enid:        detailEnid,
		SourceType:  sourceType,
		Elite:       tab == "elite",
		SortBy:      sortBy,
		OnlyReplied: q.OnlyReplied,
		Page:        q.Page,
		Limit:       q.Limit,
	})
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := &CommentPage{
		List:    make([]Comment, 0, len(cp.List)),
		Total:   cp.Total,
		HasMore: cp.HasMore,
		Tab:     tab,
	}
	for _, c := range cp.List {
		out.List = append(out.List, convertDedaoComment(c))
	}
	// 上游精选标签 total 字段返回的是全部留言总数；若第一页已取完精选，则用实际精选条数。
	if tab == "elite" && !out.HasMore && q.Page <= 1 {
		out.Total = len(out.List)
	}
	return out, nil
}

// MyComments 获取我在本讲已发表的留言。
func (b *DedaoBackend) MyComments(kind, enid string) ([]Comment, error) {
	cli, _, err := b.activeClient()
	if err != nil {
		if errors.Is(err, ErrNotLoggedIn) {
			return []Comment{}, nil
		}
		return nil, err
	}
	detailEnid, sourceType := b.resolveCommentTarget(kind, enid, "")
	list, err := cli.MyArticleCommentsWithSource(detailEnid, sourceType)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := make([]Comment, 0, len(list))
	for _, c := range list {
		out = append(out, convertDedaoComment(c))
	}
	return out, nil
}

// CreateComment 发表课程单讲或听书留言（写接口，用户已授权）。
func (b *DedaoBackend) CreateComment(p CreateCommentParams) (*Comment, error) {
	cli, acc, err := b.activeClient()
	if err != nil {
		return nil, err
	}
	kind := p.Kind
	if kind == "" {
		kind = "course"
	}
	detailEnid, sourceType := b.resolveCommentTarget(kind, p.Enid, p.TargetEnid)
	c, err := cli.CreateComment(dedao.CreateCommentInput{
		DetailEnid: detailEnid,
		SourceType: sourceType,
		Content:    p.Content,
		Private:    !p.Public,
		TopicID:    p.TopicID,
	})
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := convertDedaoComment(*c)
	out.IsMine = true
	if out.ID == "" {
		out.ID = "local-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	if out.Author == "" {
		out.Author = acc.Name
	}
	if out.Avatar == "" {
		out.Avatar = proxyImgURL(acc.Avatar)
	}
	if out.AuthorUID == "" {
		out.AuthorUID = acc.UIDHazy
	}
	if out.CreateTime == 0 {
		out.CreateTime = time.Now().Unix()
	}
	return &out, nil
}

// CommentReplies 获取留言楼中楼回复列表。
func (b *DedaoBackend) CommentReplies(noteID, cursor string, count int) (*CommentReplyPage, error) {
	cli := b.clientOrAnon()
	rp, err := cli.CommentReplies(noteID, cursor, count)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := &CommentReplyPage{
		List:    make([]CommentReply, 0, len(rp.List)),
		Total:   rp.Total,
		HasMore: rp.HasMore,
		Cursor:  rp.Cursor,
	}
	for _, r := range rp.List {
		out.List = append(out.List, convertDedaoReply(r))
	}
	return out, nil
}

// LikeComment 点赞或取消点赞留言。
func (b *DedaoBackend) LikeComment(noteID string, like bool) error {
	cli, _, err := b.activeClient()
	if err != nil {
		return err
	}
	return mapDedaoErr(cli.LikeComment(noteID, like))
}

// DeleteComment 删除自己的留言。
func (b *DedaoBackend) DeleteComment(noteID, enid string) error {
	cli, _, err := b.activeClient()
	if err != nil {
		return err
	}
	return mapDedaoErr(cli.DeleteComment(noteID, enid))
}

// ReportReasons 获取举报原因列表。
func (b *DedaoBackend) ReportReasons() ([]ReportReason, error) {
	cli := b.clientOrAnon()
	list, err := cli.ReportReasons()
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := make([]ReportReason, 0, len(list))
	for _, r := range list {
		out = append(out, ReportReason{Type: r.Type, Info: r.Info, IsOther: r.IsOther})
	}
	return out, nil
}

// ReportComment 举报留言。
func (b *DedaoBackend) ReportComment(noteID, authorUID, info string) error {
	cli, _, err := b.activeClient()
	if err != nil {
		return err
	}
	return mapDedaoErr(cli.ReportComment(noteID, authorUID, info))
}

// FollowUser 关注或取消关注用户。
func (b *DedaoBackend) FollowUser(uid string, follow bool) error {
	cli, _, err := b.activeClient()
	if err != nil {
		return err
	}
	return mapDedaoErr(cli.FollowUser(uid, follow))
}

// CommentTopics 查询最近使用/推荐话题或按关键词搜索话题。
func (b *DedaoBackend) CommentTopics(q string) ([]CommentTopic, error) {
	cli := b.clientOrAnon()
	q = strings.TrimSpace(q)
	var (
		list []dedao.CommentTopic
		err  error
	)
	if q == "" {
		list, err = cli.RecentTopics()
	} else {
		list, err = cli.SearchTopics(q)
	}
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	out := make([]CommentTopic, 0, len(list))
	for _, t := range list {
		out = append(out, CommentTopic{ID: t.ID, Name: t.Name, Intro: t.Intro, NotesCount: t.NotesCount})
	}
	return out, nil
}

// EbookDetail 获取电子书公开详情、目录预览、可读状态与热门书评（免登录可用）。
func (b *DedaoBackend) EbookDetail(enid string) (*EbookDetail, error) {
	cli := b.clientOrAnon()
	det, err := cli.EbookDetail(enid)
	if err != nil {
		return nil, mapDedaoErr(err)
	}

	var (
		wg      sync.WaitGroup
		cmts    *dedao.EbookCommentPage
		chs     []dedao.EbookChapter
		canRead bool
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		cmts, _ = cli.EbookComments(enid, 1, 15)
	}()
	go func() {
		defer wg.Done()
		if fetched, chErr := cli.EbookChapters(enid); chErr == nil && len(fetched) > 0 {
			chs = fetched
			canRead = true
		}
	}()
	wg.Wait()

	chapters := make([]EbookChapter, 0, len(chs)+len(det.CatalogList))
	if canRead {
		for _, c := range chs {
			chapters = append(chapters, EbookChapter{
				ChapterID: c.ChapterID,
				Title:     c.Title,
				Index:     c.Index,
				Level:     c.Level,
			})
		}
	} else {
		// 未登录或无 read/token 权限时，用公开 catalog_list 提供完整目录预览且不阻塞详情展示
		hasCatalog := false
		minCatalogLevel := 0
		for _, c := range det.CatalogList {
			if strings.TrimSpace(c.Text) == "" {
				continue
			}
			if !hasCatalog || c.Level < minCatalogLevel {
				minCatalogLevel = c.Level
				hasCatalog = true
			}
		}
		levelOffset := 0
		if hasCatalog && minCatalogLevel <= 0 {
			levelOffset = 1 - minCatalogLevel
		}
		for i, c := range det.CatalogList {
			title := strings.TrimSpace(c.Text)
			if title == "" {
				continue
			}
			href := strings.TrimSpace(c.Href)
			if hash := strings.IndexByte(href, '#'); hash >= 0 {
				href = href[:hash]
			}
			if href == "" {
				href = "toc_" + strconv.Itoa(i)
			}
			lvl := c.Level + levelOffset
			if lvl < 1 {
				lvl = 1
			}
			chapters = append(chapters, EbookChapter{
				ChapterID: href,
				Title:     title,
				Index:     len(chapters),
				Level:     lvl,
			})
		}
	}

	reviews := make([]EbookReview, 0)
	score := det.Score
	if cmts != nil {
		if score == "" && cmts.AverageScore != "" {
			score = cmts.AverageScore
		}
		for _, c := range cmts.List {
			reviews = append(reviews, EbookReview{
				ID:         c.ID,
				Author:     c.Author,
				Avatar:     c.Avatar,
				Score:      c.Score,
				Title:      c.Title,
				Content:    c.Content,
				Likes:      c.Likes,
				CreateTime: normUnixSec(c.CreateTime),
			})
		}
	}

	return &EbookDetail{
		Enid:         nz(det.Enid, enid),
		Title:        nz(det.Title, det.OperatingTitle),
		Author:       nz(det.Author, det.BookAuthor),
		Cover:        det.Cover,
		Intro:        det.Intro,
		Score:        score,
		DoubanScore:  det.DoubanScore,
		Publisher:    det.Publisher,
		PublishTime:  det.PublishTime,
		WordCount:    det.Count,
		PriceDesc:    det.PriceDesc,
		IsVip:        det.IsVip,
		IsBuy:        det.IsBuy,
		CanTrialRead: det.CanTrialRead,
		CanRead:      canRead,
		Chapters:     chapters,
		Comments:     reviews,
	}, nil
}

// EbookInfo 获取电子书详情与章节目录（使用 clientOrAnon，支持免费试读与已登录畅读）。
func (b *DedaoBackend) EbookInfo(enid string) (*EbookInfo, error) {
	cli := b.clientOrAnon()
	det, err := cli.EbookDetail(enid)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	chs, err := cli.EbookChapters(enid)
	if err != nil {
		if isPaywallErr(err, b.LoggedIn()) {
			return nil, &UpstreamError{Kind: "forbidden", Code: 403, Msg: lockedEbookMsg}
		}
		return nil, mapDedaoErr(err)
	}
	chapters := make([]EbookChapter, 0, len(chs))
	for _, c := range chs {
		chapters = append(chapters, EbookChapter{
			ChapterID: c.ChapterID,
			Title:     c.Title,
			Index:     c.Index,
			Level:     c.Level,
		})
	}
	return &EbookInfo{
		Title:    nz(det.Title, det.OperatingTitle),
		Author:   nz(det.Author, det.BookAuthor),
		Cover:    det.Cover,
		Chapters: chapters,
	}, nil
}

// EbookRateWait 返回距离下一个电子书分页限流槽位的等待时长（不预占令牌，供后台静默预取可取消等待与礼让前台）。
func (b *DedaoBackend) EbookRateWait() time.Duration {
	return dedao.EbookNextSlotWait()
}

// EbookPages 按版式获取电子书分页 SVG（底层由 dedao 客户端执行 0.2 req/s 令牌桶限流与 AES 解密）。
func (b *DedaoBackend) EbookPages(enid, chapterID string, index int, layout EbookLayout) (*EbookChunk, error) {
	cli := b.clientOrAnon()
	chunk, err := cli.EbookPages(enid, chapterID, index, dedao.PageLayout{
		Width:      layout.Width,
		Height:     layout.Height,
		FontSize:   layout.FontSize,
		LineHeight: layout.LineHeight,
		FontFamily: layout.FontFamily,
	})
	if err != nil {
		if isPaywallErr(err, b.LoggedIn()) {
			return nil, &UpstreamError{Kind: "forbidden", Code: 403, Msg: lockedEbookMsg}
		}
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

// EbookNotes 获取电子书个人云端书摘与笔记（未登录或无权限时优雅降级为空列表）。
func (b *DedaoBackend) EbookNotes(enid string) ([]EbookNote, error) {
	if !b.LoggedIn() {
		return []EbookNote{}, nil
	}
	cli := b.clientOrAnon()
	notes, err := cli.EbookNotes(enid)
	if err != nil {
		if isPaywallErr(err, b.LoggedIn()) {
			return []EbookNote{}, nil
		}
		var ae *dedao.APIError
		if errors.As(err, &ae) && (ae.Kind == dedao.ErrKindUnauthorized || ae.Kind == dedao.ErrKindBusiness) {
			return []EbookNote{}, nil
		}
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

func firstNonEmptyTip(tips []string) string {
	for _, tip := range tips {
		if t := strings.TrimSpace(tip); t != "" {
			return t
		}
	}
	return ""
}

func mapDedaoChannelItem(it dedao.ChannelItem) AIChannelItem {
	return AIChannelItem{
		ProductType:     it.ProductType,
		ProductID:       it.ProductID,
		EnID:            it.EnID,
		ClassID:         it.ClassID,
		ClassEnID:       it.ClassEnID,
		Title:           it.Title,
		Cover:           proxyImgURL(nz(it.Cover, it.Logo)),
		Summary:         it.Summary,
		DifficultyLevel: it.DifficultyLevel,
		HasVideo:        it.HasVideo,
		HasLive:         it.HasLive,
		Duration:        it.Duration,
		Progress:        it.Progress,
		PublishTime:     normUnixSec(it.PublishTime),
		LearnCount:      it.LearnCount,
		IsRead:          it.IsRead,
		SourceName:      it.Source.SourceName,
	}
}

func mapDedaoChannelTopic(t dedao.ChannelTopicCategory) AIChannelTopic {
	items := make([]AIChannelItem, 0, len(t.Items))
	for _, it := range t.Items {
		items = append(items, mapDedaoChannelItem(it))
	}
	return AIChannelTopic{
		ID:          t.ID,
		Title:       t.Title,
		Intro:       t.Intro,
		Description: t.Description,
		Length:      t.Length,
		ContentType: t.ContentType,
		Items:       items,
	}
}

// AIChannelOverview 只读拉取得到 AI 学习圈频道信息、VIP 状态与首页分类（VIP 接口失败时优雅降级）。
func (b *DedaoBackend) AIChannelOverview(channelID int) (*AIChannelOverview, error) {
	if channelID <= 0 {
		channelID = dedao.DefaultAIChannelID
	}
	cli := b.clientOrAnon()
	info, err := cli.ChannelInfo(channelID)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	cats, err := cli.ChannelHomepage(channelID)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	if info == nil {
		info = &dedao.ChannelInfo{ChannelID: channelID}
	}

	sellingPoints := make([]AIChannelSellingPoint, 0, len(info.Statistics.SellingPoints))
	for _, sp := range info.Statistics.SellingPoints {
		sellingPoints = append(sellingPoints, AIChannelSellingPoint{
			CountDesc: sp.CountDesc,
			Name:      sp.Name,
		})
	}
	tips := make([]string, 0, len(info.Statistics.Tips))
	for _, tip := range info.Statistics.Tips {
		if t := strings.TrimSpace(tip); t != "" {
			tips = append(tips, t)
		}
	}
	firstTip := firstNonEmptyTip(tips)

	vip := AIChannelVip{
		IsVip: info.IsVIP,
		Tip:   firstTip,
	}
	if vipInfo, vipErr := cli.ChannelVipInfo(channelID); vipErr == nil && vipInfo != nil {
		vip = AIChannelVip{
			IsVip:            vipInfo.IsVIP,
			SurplusDays:      vipInfo.SurplusDays,
			IsEverSubscribed: vipInfo.IsEverSubscribed,
			ExpireTime:       normUnixSec(vipInfo.ExpireTime),
			Tip:              firstTip,
		}
		if vip.Tip == "" && !vipInfo.IsVIP {
			vip.Tip = strings.TrimSpace(vipInfo.ErrTips)
		}
	}

	outCats := make([]AIChannelCategory, 0, len(cats))
	for _, c := range cats {
		topics := make([]AIChannelTopic, 0, len(c.List))
		for _, t := range c.List {
			topics = append(topics, mapDedaoChannelTopic(t))
		}
		outCats = append(outCats, AIChannelCategory{
			CategoryID:   c.CategoryID,
			CategoryName: c.CategoryName,
			List:         topics,
		})
	}

	return &AIChannelOverview{
		Info: AIChannelInfo{
			ChannelID:        info.ChannelID,
			Title:            info.Title,
			Description:      info.Description,
			Logo:             proxyImgURL(info.Logo),
			IsVip:            info.IsVIP,
			TotalSubscribers: info.Statistics.TotalSubscribers,
			SellingPoints:    sellingPoints,
			Tips:             tips,
		},
		Vip:        vip,
		Categories: outCats,
	}, nil
}

// AIChannelTopicDetail 只读拉取得到 AI 学习圈二级主题详情。
func (b *DedaoBackend) AIChannelTopicDetail(topicID int) (*AIChannelTopic, error) {
	cli := b.clientOrAnon()
	topic, err := cli.ChannelTopicDetail(topicID)
	if err != nil {
		return nil, mapDedaoErr(err)
	}
	if topic == nil {
		return nil, nil
	}
	mapped := mapDedaoChannelTopic(*topic)
	return &mapped, nil
}

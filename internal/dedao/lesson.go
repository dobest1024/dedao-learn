package dedao

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Audio 表示课程单讲或每天听本书的音频资源（见 CONTRACT §3）。
type Audio struct {
	AliasID        string  `json:"aliasId"`
	Title          string  `json:"title"`
	MP3PlayURL     string  `json:"mp3PlayUrl"`
	Duration       int     `json:"duration"`
	Icon           string  `json:"icon"`
	Size           int     `json:"size,omitempty"`
	Summary        string  `json:"summary,omitempty"`
	ReaderName     string  `json:"readerName,omitempty"`
	ListenProgress float64 `json:"listenProgress,omitempty"`
	ListenFinished bool    `json:"listenFinished,omitempty"`
	OdobGroupEnid  string  `json:"odobGroupEnid,omitempty"`
}

type rawAudio struct {
	AliasID        string  `json:"alias_id"`
	AliasIDCamel   string  `json:"aliasId"`
	AudioID        string  `json:"audio_id"`
	Title          string  `json:"title"`
	MP3PlayURL     string  `json:"mp3_play_url"`
	MP3PlayCamel   string  `json:"mp3PlayUrl"`
	Duration       int     `json:"duration"`
	Icon           string  `json:"icon"`
	IndexImg       string  `json:"index_img"`
	AudioListIcon  string  `json:"audio_list_icon"`
	Size           int     `json:"size"`
	Summary        string  `json:"summary"`
	ReaderName     string  `json:"reader_name"`
	ListenProgress float64 `json:"listen_progress"`
	ListenFinished bool    `json:"listen_finished"`
	OdobGroupEnid  string  `json:"odob_group_enid"`
}

func (r rawAudio) toAudio() Audio {
	return Audio{
		AliasID:        firstNonEmpty(r.AliasID, r.AliasIDCamel, r.AudioID),
		Title:          r.Title,
		MP3PlayURL:     firstNonEmpty(r.MP3PlayURL, r.MP3PlayCamel),
		Duration:       r.Duration,
		Icon:           firstNonEmpty(r.Icon, r.IndexImg, r.AudioListIcon),
		Size:           r.Size,
		Summary:        r.Summary,
		ReaderName:     r.ReaderName,
		ListenProgress: r.ListenProgress,
		ListenFinished: r.ListenFinished,
		OdobGroupEnid:  r.OdobGroupEnid,
	}
}

func (a *Audio) UnmarshalJSON(data []byte) error {
	var r rawAudio
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	*a = r.toAudio()
	return nil
}

// VideoSource 表示单讲视频播放源（见 CONTRACT §3）。
type VideoSource struct {
	URL      string `json:"url"`
	Caption  string `json:"caption,omitempty"`
	Cover    string `json:"cover,omitempty"`
	Duration int    `json:"duration,omitempty"`
}

// ArticleInfo 表示单讲元信息响应（/pc/bauhinia/pc/article/info）。
type ArticleInfo struct {
	ClassID         int          `json:"class_id"`
	ClassEnid       string       `json:"class_enid"`
	Ptype           int          `json:"ptype"`
	Pid             int          `json:"pid"`
	ArticleID       int          `json:"article_id"`
	OriginArticleID int          `json:"origin_article_id"`
	DdArticleID     int64        `json:"dd_article_id"`
	DdArticleIDStr  string       `json:"dd_article_id_str,omitempty"`
	DdArticleToken  string       `json:"dd_article_token"`
	LikeNum         int          `json:"like_num"`
	IsLike          bool         `json:"is_like"`
	IsBuy           flexibleBool `json:"is_buy"`
	IsFreeTry       bool         `json:"is_free_try"`
	IsUserFreeTry   bool         `json:"is_user_free_try"`
	PrevArticleID   int          `json:"prev_article_id"`
	PrevArticleEnid string       `json:"prev_article_enid"`
	NextArticleID   int          `json:"next_article_id"`
	NextArticleEnid string       `json:"next_article_enid"`
	ArticleInfo     ArticleIntro `json:"article_info"`
	ClassInfo       ClassInfo    `json:"class_info"`
	ShareImage      string       `json:"share_image"`
	ShareURL        string       `json:"share_url"`
	ArticleTitle    string       `json:"article_title"`
	ClassTitle      string       `json:"class_title"`
	Audio           Audio        `json:"audio"`
}

type rawArticleInfo struct {
	ClassID         int             `json:"class_id"`
	ClassEnid       string          `json:"class_enid"`
	Ptype           int             `json:"ptype"`
	Pid             int             `json:"pid"`
	ArticleID       int             `json:"article_id"`
	OriginArticleID int             `json:"origin_article_id"`
	DdArticleID     int64           `json:"dd_article_id"`
	DdArticleIDStr  string          `json:"dd_article_id_str"`
	DdArticleToken  string          `json:"dd_article_token"`
	LikeNum         int             `json:"like_num"`
	IsLike          bool            `json:"is_like"`
	IsBuy           flexibleBool    `json:"is_buy"`
	IsFreeTry       bool            `json:"is_free_try"`
	IsUserFreeTry   bool            `json:"is_user_free_try"`
	PrevArticleID   int             `json:"prev_article_id"`
	PrevArticleEnid string          `json:"prev_article_enid"`
	NextArticleID   int             `json:"next_article_id"`
	NextArticleEnid string          `json:"next_article_enid"`
	ArticleInfo     rawArticleIntro `json:"article_info"`
	ClassInfo       ClassInfo       `json:"class_info"`
	ShareImage      string          `json:"share_image"`
	ShareURL        string          `json:"share_url"`
	ArticleTitle    string          `json:"article_title"`
	ClassTitle      string          `json:"class_title"`
	Audio           rawAudio        `json:"audio"`
}

func (r rawArticleInfo) toArticleInfo() *ArticleInfo {
	return &ArticleInfo{
		ClassID:         r.ClassID,
		ClassEnid:       r.ClassEnid,
		Ptype:           r.Ptype,
		Pid:             r.Pid,
		ArticleID:       r.ArticleID,
		OriginArticleID: r.OriginArticleID,
		DdArticleID:     r.DdArticleID,
		DdArticleIDStr:  r.DdArticleIDStr,
		DdArticleToken:  r.DdArticleToken,
		LikeNum:         r.LikeNum,
		IsLike:          r.IsLike,
		IsBuy:           r.IsBuy,
		IsFreeTry:       r.IsFreeTry,
		IsUserFreeTry:   r.IsUserFreeTry,
		PrevArticleID:   r.PrevArticleID,
		PrevArticleEnid: r.PrevArticleEnid,
		NextArticleID:   r.NextArticleID,
		NextArticleEnid: r.NextArticleEnid,
		ArticleInfo:     r.ArticleInfo.toArticleIntro(),
		ClassInfo:       r.ClassInfo,
		ShareImage:      r.ShareImage,
		ShareURL:        r.ShareURL,
		ArticleTitle:    r.ArticleTitle,
		ClassTitle:      r.ClassTitle,
		Audio:           r.Audio.toAudio(),
	}
}

// Run 表示段落或列表项中的富文本片段（与 CONTRACT §3/§4 及 db.Run 完全一致）。
type Run struct {
	Text      string `json:"text"`
	Bold      bool   `json:"bold,omitempty"`
	Highlight bool   `json:"highlight,omitempty"`
	Link      string `json:"link,omitempty"`
}

// Block 表示结构化 AST 文稿块（与 CONTRACT §3/§4 及 db.Block 完全一致）。
// 不变量：Block.Text 恒等于 Block.Runs 中各 Run.Text 的顺序拼接。
type Block struct {
	Type   string  `json:"type"`
	Level  int     `json:"level,omitempty"`
	Text   string  `json:"text"`
	Runs   []Run   `json:"runs,omitempty"`
	Items  [][]Run `json:"items,omitempty"`
	URL    string  `json:"url,omitempty"`
	Legend string  `json:"legend,omitempty"`
	Width  int     `json:"width,omitempty"`
	Height int     `json:"height,omitempty"`
}

// LessonContent 表示单讲完整内容（元信息、结构化 AST、Markdown、纯文本、音视频）。
type LessonContent struct {
	Info              *ArticleInfo `json:"info"`
	Blocks            []Block      `json:"blocks"`
	Markdown          string       `json:"markdown"`
	PlainText         string       `json:"plainText"`
	Audio             *Audio       `json:"audio,omitempty"`
	Video             *VideoSource `json:"video,omitempty"`
	HasFullManuscript bool         `json:"hasFullManuscript,omitempty"`
	IsSummaryFallback bool         `json:"isSummaryFallback,omitempty"`
	ResolvedAliasID   string       `json:"resolvedAliasId,omitempty"`
	Cover             string       `json:"cover,omitempty"`
}

type rawArticleDetail struct {
	Content string `json:"content"`
}

type rawContentNode struct {
	Type     string          `json:"type"`
	Text     string          `json:"text"`
	Title    string          `json:"title"`
	AliasID  string          `json:"aliasId"`
	Level    int             `json:"level"`
	URL      string          `json:"url"`
	Legend   string          `json:"legend"`
	Desc     string          `json:"desc"`
	Width    int             `json:"width"`
	Height   int             `json:"height"`
	Ordered  bool            `json:"ordered"`
	Labels   []string        `json:"labels"`
	Contents json.RawMessage `json:"contents"`
}

type rawRichSpan struct {
	Type string `json:"type"`
	Text struct {
		Bold      bool   `json:"bold"`
		Content   string `json:"content"`
		Highlight bool   `json:"highlight"`
		Link      string `json:"link"`
	} `json:"text"`
}

// Lesson 拉取单讲完整内容：aType 1=课程文章(detail_id=enid)，2=听书(audio_alias_id=enid 或 topic_encode_id)。
func (c *Client) Lesson(aType int, enid string) (*LessonContent, error) {
	enid = strings.TrimSpace(enid)
	if enid == "" {
		return nil, &APIError{Kind: ErrKindBusiness, Msg: "lesson enid is required"}
	}

	queryID := enid
	var odobFallback *OdobDetail

	param := make(map[string]string, 1)
	if aType == 2 {
		param["audio_alias_id"] = queryID
	} else {
		param["detail_id"] = queryID
	}

	var rawInfo rawArticleInfo
	infoErr := c.postJSON("/pc/bauhinia/pc/article/info", param, &rawInfo)
	if aType == 2 {
		// 若传入的是听书 topic_encode_id（id_out）导致 article/info 未命中或无 token，自动反查 alias_id 重试
		preToken := ""
		if infoErr == nil {
			preInfo := rawInfo.toArticleInfo()
			preToken = firstNonEmpty(preInfo.DdArticleToken, preInfo.ArticleInfo.DdArticleToken)
		}
		if infoErr != nil || preToken == "" {
			if od, odErr := c.OdobAudioDetail(enid); odErr == nil && od != nil {
				odobFallback = od
				if od.AliasID != "" && od.AliasID != queryID {
					queryID = od.AliasID
					var retryRaw rawArticleInfo
					if rErr := c.postJSON("/pc/bauhinia/pc/article/info", map[string]string{"audio_alias_id": queryID}, &retryRaw); rErr == nil {
						rawInfo = retryRaw
						infoErr = nil
					}
				}
			}
		}
	}
	if infoErr != nil && odobFallback == nil {
		return nil, infoErr
	}

	var info *ArticleInfo
	if infoErr == nil {
		info = rawInfo.toArticleInfo()
	} else {
		info = &ArticleInfo{
			ClassEnid:    odobFallback.Enid,
			ArticleTitle: odobFallback.Title,
		}
	}

	token := strings.TrimSpace(firstNonEmpty(info.DdArticleToken, info.ArticleInfo.DdArticleToken))
	var blocks []Block
	var markdown, plainText, blockAudioAlias string
	var hasFullManuscript, isSummaryFallback bool

	applyDetailContent := func(rawContent string) error {
		if strings.TrimSpace(rawContent) == "" {
			return nil
		}
		parsedBlocks, md, pt, parseErr := ParseArticleContent(rawContent)
		if parseErr != nil {
			return &APIError{Kind: ErrKindBusiness, Msg: "解析文章 AST 失败", Err: parseErr}
		}
		if len(parsedBlocks) > 0 {
			blocks = parsedBlocks
			markdown = md
			plainText = pt
			hasFullManuscript = true
			for _, b := range blocks {
				if b.Type == "audio" && b.URL != "" {
					blockAudioAlias = b.URL
					break
				}
			}
		}
		return nil
	}

	if token != "" {
		var detail rawArticleDetail
		err := c.getJSON("/pc/ddarticle/v1/article/get/v2", map[string]string{
			"token":  token,
			"appid":  articleAppID,
			"is_new": "1",
		}, &detail)
		if err != nil {
			if aType != 2 || odobFallback == nil {
				return nil, err
			}
		} else if pErr := applyDetailContent(detail.Content); pErr != nil {
			return nil, pErr
		}
	}

	// 若听书无 dd_article_token 但有 dd_article_id（来自 article/info 或 odob/audio/detail），兜底尝试 article_id_hazy + product_type=2 提取正文
	if aType == 2 && !hasFullManuscript && token == "" {
		var ddCandidates []string
		seenDD := map[string]bool{}
		addDD := func(v string) {
			v = strings.TrimSpace(v)
			if v == "" || v == "0" || seenDD[v] {
				return
			}
			seenDD[v] = true
			ddCandidates = append(ddCandidates, v)
		}
		addDD(info.DdArticleIDStr)
		addDD(info.ArticleInfo.DdArticleIDStr)
		if odobFallback != nil {
			addDD(odobFallback.DdArticleID)
		}
		if info.DdArticleID > 0 {
			addDD(strconv.FormatInt(info.DdArticleID, 10))
		}
		if info.ArticleInfo.DdArticleID > 0 {
			addDD(strconv.FormatInt(info.ArticleInfo.DdArticleID, 10))
		}
		for _, ddID := range ddCandidates {
			var detail rawArticleDetail
			err := c.getJSON("/pc/ddarticle/v1/article/get/v2", map[string]string{
				"article_id_hazy": ddID,
				"product_type":    "2",
			}, &detail)
			if err == nil && strings.TrimSpace(detail.Content) != "" {
				if pErr := applyDetailContent(detail.Content); pErr == nil && hasFullManuscript {
					break
				}
			}
		}
	}

	// 听书若无文稿 AST 但有公开音频介绍摘要，补齐结构化简介块以便读者查看详情
	if aType == 2 && len(blocks) == 0 {
		if odobFallback == nil {
			if od, odErr := c.OdobAudioDetail(queryID); odErr == nil {
				odobFallback = od
			}
		}
		if odobFallback != nil {
			blocks, markdown, plainText = buildOdobSummaryBlocks(odobFallback)
			if len(blocks) > 0 {
				isSummaryFallback = true
			}
		}
	}
	if blocks == nil {
		blocks = []Block{}
	}

	audio := c.resolveLessonAudio(aType, queryID, info, blockAudioAlias)
	var cover string
	var resolvedAliasID string
	if aType == 2 {
		if odobFallback != nil {
			cover = odobFallback.Cover
			resolvedAliasID = odobFallback.AliasID
			if info.ArticleTitle == "" && info.ArticleInfo.Title == "" {
				info.ArticleTitle = odobFallback.Title
			}
			if info.ClassInfo.LecturerName == "" && odobFallback.Author != "" {
				info.ClassInfo.LecturerName = odobFallback.Author
			}
			if info.ClassEnid == "" && odobFallback.Enid != "" {
				info.ClassEnid = odobFallback.Enid
			}
			if audio == nil {
				audio = &Audio{
					AliasID:    firstNonEmpty(odobFallback.AliasID, queryID),
					Title:      odobFallback.Title,
					MP3PlayURL: odobFallback.MP3PlayURL,
					Duration:   odobFallback.Duration,
					Icon:       odobFallback.Cover,
					Summary:    odobFallback.Summary,
					ReaderName: odobFallback.Author,
				}
			} else {
				if audio.MP3PlayURL == "" && odobFallback.MP3PlayURL != "" {
					audio.MP3PlayURL = odobFallback.MP3PlayURL
				}
				if audio.Duration <= 0 && odobFallback.Duration > 0 {
					audio.Duration = odobFallback.Duration
				}
				if audio.Title == "" && odobFallback.Title != "" {
					audio.Title = odobFallback.Title
				}
				if audio.ReaderName == "" && odobFallback.Author != "" {
					audio.ReaderName = odobFallback.Author
				}
				if audio.Icon == "" && odobFallback.Cover != "" {
					audio.Icon = odobFallback.Cover
				}
			}
		}
		if resolvedAliasID == "" && audio != nil && audio.AliasID != "" {
			resolvedAliasID = audio.AliasID
		}
		if resolvedAliasID == "" {
			resolvedAliasID = queryID
		}
	}
	if cover == "" {
		if audio != nil && audio.Icon != "" {
			cover = audio.Icon
		} else {
			cover = firstNonEmpty(info.ShareImage, info.ArticleInfo.Logo, info.ClassInfo.IndexImg)
		}
	}
	video := c.resolveLessonVideo(info)

	return &LessonContent{
		Info:              info,
		Blocks:            blocks,
		Markdown:          markdown,
		PlainText:         plainText,
		Audio:             audio,
		Video:             video,
		HasFullManuscript: hasFullManuscript,
		IsSummaryFallback: isSummaryFallback,
		ResolvedAliasID:   resolvedAliasID,
		Cover:             cover,
	}, nil
}

func buildOdobSummaryBlocks(od *OdobDetail) ([]Block, string, string) {
	if od == nil {
		return []Block{}, "", ""
	}
	var blocks []Block
	var mdParts, plainParts []string
	if s := strings.TrimSpace(od.Summary); s != "" {
		blocks = append(blocks, Block{
			Type: "blockquote",
			Text: s,
			Runs: []Run{{Text: s}},
		})
		mdParts = append(mdParts, "> "+s)
		plainParts = append(plainParts, s)
	}
	for _, sec := range od.Sections {
		if t := strings.TrimSpace(sec.Title); t != "" {
			blocks = append(blocks, Block{
				Type:  "header",
				Level: 2,
				Text:  t,
				Runs:  []Run{{Text: t}},
			})
			mdParts = append(mdParts, "## "+t)
			plainParts = append(plainParts, t)
		}
		for _, line := range strings.Split(cleanNewlines(sec.SubTitle), "\n") {
			p := strings.TrimSpace(line)
			if p == "" {
				continue
			}
			blocks = append(blocks, Block{
				Type: "paragraph",
				Text: p,
				Runs: []Run{{Text: p}},
			})
			mdParts = append(mdParts, p)
			plainParts = append(plainParts, p)
		}
	}
	return blocks, strings.Join(mdParts, "\n\n"), strings.Join(plainParts, "\n\n")
}

func (c *Client) resolveLessonAudio(aType int, enid string, info *ArticleInfo, blockAlias string) *Audio {
	var candidate Audio
	if info.Audio.MP3PlayURL != "" || info.Audio.AliasID != "" || info.Audio.Duration > 0 {
		candidate = info.Audio
	} else if info.ArticleInfo.Audio != nil {
		candidate = *info.ArticleInfo.Audio
	}

	aliasID := candidate.AliasID
	if aliasID == "" && len(info.ArticleInfo.AudioAliasIds) > 0 {
		aliasID = info.ArticleInfo.AudioAliasIds[0]
	}
	if aliasID == "" && blockAlias != "" {
		aliasID = blockAlias
	}
	if aliasID == "" && aType == 2 {
		aliasID = enid
	}

	if IsDRMMediaURL(candidate.MP3PlayURL) {
		candidate.MP3PlayURL = ""
	}

	if candidate.MP3PlayURL == "" && aliasID != "" {
		if list, err := c.AudioByAlias(aliasID); err == nil && len(list) > 0 && list[0].MP3PlayURL != "" && !IsDRMMediaURL(list[0].MP3PlayURL) {
			fetched := list[0]
			if fetched.Duration == 0 {
				fetched.Duration = candidate.Duration
			}
			if fetched.Title == "" {
				fetched.Title = firstNonEmpty(candidate.Title, info.ArticleTitle, info.ArticleInfo.Title)
			}
			candidate = fetched
		} else if aType == 2 {
			if odobAud, err := c.odobAudioByAlias(aliasID); err == nil && odobAud != nil && odobAud.MP3PlayURL != "" && !IsDRMMediaURL(odobAud.MP3PlayURL) {
				if odobAud.Duration == 0 {
					odobAud.Duration = candidate.Duration
				}
				if odobAud.Title == "" {
					odobAud.Title = firstNonEmpty(candidate.Title, info.ArticleTitle, info.ArticleInfo.Title)
				}
				candidate = *odobAud
			}
		}
	}

	if candidate.MP3PlayURL == "" && info != nil {
		for _, m := range info.ArticleInfo.MediaBaseInfo {
			if m.MediaType != 1 || m.SourceID == "" || m.SecurityToken == "" {
				continue
			}
			if webURL, webDur, err := c.resolveWebMediaGate(m.SourceID, m.SecurityToken, 1); err == nil && webURL != "" {
				candidate.MP3PlayURL = webURL
				if candidate.Duration == 0 {
					candidate.Duration = webDur
				}
				break
			}
		}
	}

	if candidate.AliasID == "" {
		candidate.AliasID = aliasID
	}
	if candidate.Title == "" && (candidate.MP3PlayURL != "" || candidate.AliasID != "") {
		candidate.Title = firstNonEmpty(info.ArticleTitle, info.ArticleInfo.Title)
	}
	if candidate.MP3PlayURL == "" && candidate.AliasID == "" {
		return nil
	}
	return &candidate
}

func (c *Client) odobAudioByAlias(aliasID string) (*Audio, error) {
	var resp struct {
		Detail rawAudio `json:"audio_detail"`
	}
	err := c.postJSON("/pc/odob/pc/audio/detail/alias", map[string]any{
		"alias_id": aliasID,
	}, &resp)
	if err != nil {
		return nil, err
	}
	aud := resp.Detail.toAudio()
	return &aud, nil
}

// IsDRMMediaURL 判断是否为得到自定义 DRM 密文直链（/ddmedia/drm/），此类地址无法被 <video>/<audio>/ffmpeg 直接播放。
func IsDRMMediaURL(u string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(u)), "/ddmedia/drm/")
}

type rawMediaWeb struct {
	Tracks []struct {
		TrackType    int    `json:"track_type"`
		TrackTypeTag string `json:"track_type_tag"`
		Duration     int    `json:"duration"`
		Formats      []struct {
			Type       string `json:"type"`
			Format     string `json:"format"`
			Resolution int    `json:"resolution"`
			Tag        string `json:"tag"`
			URL        string `json:"url"`
			Size       int64  `json:"size"`
		} `json:"formats"`
	} `json:"tracks"`
}

// resolveWebMediaGate 走得到 Web 端 /media_gate/gate/api/v1/web，取非加密 HLS/MP4/MP3 播放地址。
// wantTrackType：2=视频，1=音频。
func (c *Client) resolveWebMediaGate(mediaID, securityToken string, wantTrackType int) (string, int, error) {
	var web rawMediaWeb
	if err := c.postJSON("/media_gate/gate/api/v1/web", map[string]any{
		"media_id_str":   mediaID,
		"security_token": securityToken,
	}, &web); err != nil {
		return "", 0, err
	}
	wantTag := "audio"
	if wantTrackType == 2 {
		wantTag = "video"
	}
	var bestURL string
	var bestRank, bestDur int
	for _, t := range web.Tracks {
		trackMatch := t.TrackType == wantTrackType || (t.TrackType == 0 && strings.EqualFold(t.TrackTypeTag, wantTag))
		for _, f := range t.Formats {
			if !trackMatch && !(t.TrackType == 0 && strings.EqualFold(f.Type, wantTag)) {
				continue
			}
			u := strings.TrimSpace(f.URL)
			lf := strings.ToLower(f.Format)
			if u == "" || IsDRMMediaURL(u) || strings.Contains(lf, "drm") || strings.Contains(lf, "dash") {
				continue
			}
			rank := webFormatRank(f.Resolution, f.Tag)*10 + webContainerRank(lf, u)
			if bestURL == "" || rank > bestRank {
				bestURL, bestRank, bestDur = u, rank, t.Duration
			}
		}
	}
	return bestURL, bestDur, nil
}

func webFormatRank(resolution int, tag string) int {
	tag = strings.TrimSpace(tag)
	switch {
	case resolution == 720 || tag == "高清":
		return 4
	case resolution == 1080 || tag == "超清" || tag == "蓝光":
		return 3
	case resolution == 480 || tag == "标清":
		return 2
	default:
		return 1
	}
}

func webContainerRank(format, u string) int {
	lu := strings.ToLower(u)
	if i := strings.IndexByte(lu, '?'); i >= 0 {
		lu = lu[:i]
	}
	for _, ext := range []string{"m3u8", "mp4", "mp3"} {
		if strings.Contains(format, ext) || strings.HasSuffix(lu, "."+ext) {
			return 1
		}
	}
	return 0
}

func nzDur(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}

func (c *Client) resolveLessonVideo(info *ArticleInfo) *VideoSource {
	intro := info.ArticleInfo
	coverFallback := firstNonEmpty(info.ClassInfo.VideoCover, intro.Logo, info.ClassInfo.IndexImg)
	var captionFallback string
	var durationFallback int

	if len(intro.Video) > 0 {
		v := intro.Video[0]
		playURL := firstNonEmpty(v.Bitrate720, v.Bitrate1080, v.Bitrate480)
		captionFallback = firstNonEmpty(v.VttCaption, v.Caption)
		coverFallback = firstNonEmpty(v.CoverImg, coverFallback)
		durationFallback = v.Duration
		if playURL != "" && !v.IsDrm && !IsDRMMediaURL(playURL) {
			return &VideoSource{
				URL:      playURL,
				Caption:  captionFallback,
				Cover:    coverFallback,
				Duration: durationFallback,
			}
		}
	}

	// DRM 或无直链：优先 Web 端媒体网关（非加密 HLS），失败再尽力走火山引擎 VOD GetPlayInfo
	for _, m := range intro.MediaBaseInfo {
		if m.MediaType != 2 || m.SourceID == "" || m.SecurityToken == "" {
			continue
		}
		if webURL, webDur, err := c.resolveWebMediaGate(m.SourceID, m.SecurityToken, 2); err == nil && webURL != "" {
			return &VideoSource{
				URL:      webURL,
				Caption:  captionFallback,
				Cover:    coverFallback,
				Duration: nzDur(webDur, durationFallback),
			}
		}
		if vs, err := c.resolveVolcVideo(m.SourceID, m.SecurityToken, coverFallback); err == nil && vs != nil && vs.URL != "" {
			if vs.Caption == "" {
				vs.Caption = captionFallback
			}
			if vs.Duration <= 0 {
				vs.Duration = durationFallback
			}
			return vs
		}
	}
	return nil
}

type rawMediaVolc struct {
	Tracks []struct {
		Duration int `json:"duration"`
		Formats  []struct {
			Format            string `json:"format"`
			VolcPlayAuthToken string `json:"volc_play_auth_token"`
		} `json:"formats"`
	} `json:"tracks"`
}

type rawVolcPlayAuthPayload struct {
	GetPlayInfoToken string `json:"GetPlayInfoToken"`
}

type rawVodPlayInfoResp struct {
	Result struct {
		PosterURL    string  `json:"PosterUrl"`
		Duration     float64 `json:"Duration"`
		AdaptiveInfo struct {
			MainPlayURL   string `json:"MainPlayUrl"`
			BackupPlayURL string `json:"BackupPlayUrl"`
			AdaptiveType  string `json:"AdaptiveType"`
		} `json:"AdaptiveInfo"`
		PlayInfoList []struct {
			Definition    string  `json:"Definition"`
			Format        string  `json:"Format"`
			FileType      string  `json:"FileType"`
			MainPlayURL   string  `json:"MainPlayUrl"`
			BackupPlayURL string  `json:"BackupPlayUrl"`
			Duration      float64 `json:"Duration"`
		} `json:"PlayInfoList"`
	} `json:"Result"`
}

func (c *Client) resolveVolcVideo(mediaID, securityToken, coverFallback string) (*VideoSource, error) {
	var volc rawMediaVolc
	err := c.postJSON("/media_gate/gate/api/v1/volc", map[string]any{
		"media_id_str":   mediaID,
		"security_token": securityToken,
	}, &volc)
	if err != nil {
		return nil, err
	}

	var authToken string
	var trackDuration int
	for _, t := range volc.Tracks {
		if trackDuration == 0 && t.Duration > 0 {
			trackDuration = t.Duration
		}
		for _, f := range t.Formats {
			if lf := strings.ToLower(f.Format); strings.Contains(lf, "drm") && strings.TrimSpace(f.VolcPlayAuthToken) == "" {
				continue
			}
			if strings.TrimSpace(f.VolcPlayAuthToken) != "" {
				authToken = strings.TrimSpace(f.VolcPlayAuthToken)
				break
			}
		}
		if authToken != "" {
			break
		}
	}
	if authToken == "" {
		return nil, nil
	}

	query := extractVolcPlayInfoQuery(authToken)
	if query == "" {
		return nil, nil
	}

	volcClient := newRestyClient(c.volcBaseURL, c.cookies)
	resp, reqErr := volcClient.R().
		SetQueryString("Action=GetPlayInfo&Version=2020-08-01&" + query).
		Get("/")
	if reqErr != nil || resp.StatusCode() >= 400 {
		return nil, reqErr
	}

	var vod rawVodPlayInfoResp
	if err := json.Unmarshal(resp.Body(), &vod); err != nil {
		return nil, err
	}

	var bestURL string
	var bestRank int
	for _, pi := range vod.Result.PlayInfoList {
		u := firstNonEmpty(pi.MainPlayURL, pi.BackupPlayURL)
		if u == "" || isEncryptedVolcEntry(pi.FileType, pi.Format, u) {
			continue
		}
		rank := volcDefinitionRank(pi.Definition)
		if bestURL == "" || rank > bestRank {
			bestURL = u
			bestRank = rank
		}
	}
	if bestURL == "" {
		ai := vod.Result.AdaptiveInfo
		if u := firstNonEmpty(ai.MainPlayURL, ai.BackupPlayURL); u != "" && !isEncryptedVolcEntry("", ai.AdaptiveType, u) {
			lu := strings.ToLower(u)
			if i := strings.IndexByte(lu, '?'); i >= 0 {
				lu = lu[:i]
			}
			if !strings.HasSuffix(lu, ".mpd") {
				bestURL = u
			}
		}
	}
	if bestURL == "" {
		return nil, nil
	}

	dur := int(vod.Result.Duration)
	if dur <= 0 {
		dur = trackDuration
	}
	return &VideoSource{
		URL:      bestURL,
		Cover:    firstNonEmpty(vod.Result.PosterURL, coverFallback),
		Duration: dur,
	}, nil
}

// isEncryptedVolcEntry 识别火山 VOD 加密/不可直接播放条目（evideo/eaudio、DASH、DRM）。
func isEncryptedVolcEntry(fileType, format, u string) bool {
	lf := strings.ToLower(format)
	return strings.EqualFold(fileType, "evideo") || strings.EqualFold(fileType, "eaudio") ||
		strings.Contains(lf, "dash") || strings.Contains(lf, "drm") || IsDRMMediaURL(u)
}

func extractVolcPlayInfoQuery(authToken string) string {
	if strings.Contains(authToken, "=") && strings.Contains(authToken, "&") {
		return authToken
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		decoded, err := enc.DecodeString(authToken)
		if err != nil || len(decoded) == 0 {
			continue
		}
		var payload rawVolcPlayAuthPayload
		if json.Unmarshal(decoded, &payload) == nil && payload.GetPlayInfoToken != "" {
			return payload.GetPlayInfoToken
		}
		s := strings.TrimSpace(string(decoded))
		if strings.Contains(s, "=") && strings.Contains(s, "&") {
			return s
		}
	}
	return ""
}

func volcDefinitionRank(def string) int {
	switch strings.ToLower(strings.TrimSpace(def)) {
	case "720p", "hd":
		return 4
	case "1080p", "fhd":
		return 3
	case "480p", "sd":
		return 2
	default:
		return 1
	}
}

// ParseArticleContent 将得到 ddarticle content JSON 解析为结构化 Block 数组、Markdown 与纯文本。
// 严格保证每个 Block 的 Text 字段与 Runs 拼接完全一致（rune 下标对齐）。
func ParseArticleContent(rawJSON string) (blocks []Block, markdown string, plainText string, err error) {
	rawJSON = strings.TrimSpace(rawJSON)
	if rawJSON == "" {
		return []Block{}, "", "", nil
	}

	var nodes []rawContentNode
	if err := json.Unmarshal([]byte(rawJSON), &nodes); err != nil {
		return nil, "", "", err
	}

	blocks = make([]Block, 0, len(nodes))
	var mdParts []string
	var plainParts []string

	for _, n := range nodes {
		nt := strings.ToLower(strings.TrimSpace(n.Type))
		switch nt {
		case "header":
			lvl := n.Level
			if lvl < 1 {
				lvl = 2
			} else if lvl > 6 {
				lvl = 6
			}
			runs := parseInlineRuns(n.Contents, strings.TrimSpace(cleanNewlines(n.Text)))
			text := concatRuns(runs)
			if text == "" {
				continue
			}
			blocks = append(blocks, Block{
				Type:  "header",
				Level: lvl,
				Text:  text,
				Runs:  runs,
			})
			mdParts = append(mdParts, strings.Repeat("#", lvl)+" "+runsToMarkdown(runs))
			plainParts = append(plainParts, text)

		case "paragraph", "salutation":
			runs := parseInlineRuns(n.Contents, cleanContentPlaceholders(cleanNewlines(n.Text)))
			text := concatRuns(runs)
			if text == "" {
				continue
			}
			blocks = append(blocks, Block{
				Type: "paragraph",
				Text: text,
				Runs: runs,
			})
			mdParts = append(mdParts, runsToMarkdown(runs))
			plainParts = append(plainParts, text)

		case "blockquote":
			runs := parseInlineRuns(n.Contents, cleanNewlines(n.Text))
			text := concatRuns(runs)
			if text == "" {
				continue
			}
			blocks = append(blocks, Block{
				Type: "blockquote",
				Text: text,
				Runs: runs,
			})
			lines := strings.Split(runsToMarkdown(runs), "\n")
			quoted := make([]string, 0, len(lines))
			for _, ln := range lines {
				quoted = append(quoted, "> "+ln)
			}
			mdParts = append(mdParts, strings.Join(quoted, "\n"))
			plainParts = append(plainParts, text)

		case "elite":
			runs := parseInlineRuns(n.Contents, cleanNewlines(n.Text))
			text := concatRuns(runs)
			if text == "" {
				continue
			}
			blocks = append(blocks, Block{
				Type: "elite",
				Text: text,
				Runs: runs,
			})
			mdParts = append(mdParts, "## 划重点\n\n"+runsToMarkdown(runs))
			plainParts = append(plainParts, text)

		case "list":
			items := parseListItems(n.Contents, cleanNewlines(n.Text))
			if len(items) == 0 {
				continue
			}
			var flatRuns []Run
			var mdLines []string
			var plainLines []string
			for i, item := range items {
				if i > 0 {
					flatRuns = append(flatRuns, Run{Text: "\n"})
				}
				flatRuns = append(flatRuns, item...)
				prefix := "- "
				if n.Ordered {
					prefix = fmt.Sprintf("%d. ", i+1)
				}
				mdLines = append(mdLines, prefix+runsToMarkdown(item))
				plainLines = append(plainLines, concatRuns(item))
			}
			text := concatRuns(flatRuns)
			blocks = append(blocks, Block{
				Type:  "list",
				Text:  text,
				Runs:  flatRuns,
				Items: items,
			})
			mdParts = append(mdParts, strings.Join(mdLines, "\n"))
			plainParts = append(plainParts, strings.Join(plainLines, "\n"))

		case "image":
			imgURL := strings.TrimSpace(n.URL)
			if imgURL == "" {
				continue
			}
			legend := strings.TrimSpace(firstNonEmpty(n.Legend, n.Desc))
			blocks = append(blocks, Block{
				Type:   "image",
				Text:   "",
				URL:    imgURL,
				Legend: legend,
				Width:  n.Width,
				Height: n.Height,
			})
			alt := legend
			if alt == "" {
				alt = "图片"
			}
			mdParts = append(mdParts, fmt.Sprintf("![%s](%s)", alt, imgURL))
			if legend != "" {
				plainParts = append(plainParts, legend)
			}

		case "audio":
			title := strings.TrimSuffix(strings.TrimSpace(n.Title), ".mp3")
			blocks = append(blocks, Block{
				Type:   "audio",
				Text:   "",
				URL:    strings.TrimSpace(n.AliasID),
				Legend: title,
			})

		case "hr", "divider", "line", "split":
			blocks = append(blocks, Block{
				Type: "hr",
				Text: "",
			})
			mdParts = append(mdParts, "---")

		case "label-group", "label":
			labelText := strings.TrimSpace(cleanNewlines(n.Text))
			if labelText == "" && len(n.Labels) > 0 {
				var nonEmpty []string
				for _, lb := range n.Labels {
					if s := strings.TrimSpace(lb); s != "" {
						nonEmpty = append(nonEmpty, s)
					}
				}
				labelText = strings.Join(nonEmpty, " · ")
			}
			if labelText == "" {
				continue
			}
			runs := []Run{{Text: labelText}}
			blocks = append(blocks, Block{
				Type: "label",
				Text: labelText,
				Runs: runs,
			})
			mdParts = append(mdParts, "## `"+labelText+"`")
			plainParts = append(plainParts, labelText)

		default:
			runs := parseInlineRuns(n.Contents, cleanNewlines(n.Text))
			text := concatRuns(runs)
			if text == "" {
				continue
			}
			blocks = append(blocks, Block{
				Type: "paragraph",
				Text: text,
				Runs: runs,
			})
			mdParts = append(mdParts, runsToMarkdown(runs))
			plainParts = append(plainParts, text)
		}
	}

	markdown = strings.Join(mdParts, "\n\n")
	plainText = strings.Join(plainParts, "\n\n")
	return blocks, markdown, plainText, nil
}

func cleanNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

func cleanContentPlaceholders(s string) string {
	s = strings.ReplaceAll(s, "$_IGET_USER_NAME_$,", "")
	s = strings.ReplaceAll(s, "$_IGET_USER_NAME_$，", "")
	s = strings.ReplaceAll(s, "$_IGET_USER_NAME_$", "")
	return s
}

func parseInlineRuns(raw json.RawMessage, fallbackText string) []Run {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed != "" && trimmed != "null" {
		var spans []rawRichSpan
		if err := json.Unmarshal(raw, &spans); err == nil && len(spans) > 0 {
			runs := spansToRuns(spans)
			if len(runs) > 0 {
				return runs
			}
		}
	}
	if fallbackText != "" {
		return []Run{{Text: fallbackText}}
	}
	return nil
}

func parseListItems(raw json.RawMessage, fallbackText string) [][]Run {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed != "" && trimmed != "null" {
		var groups [][]rawRichSpan
		if err := json.Unmarshal(raw, &groups); err == nil && len(groups) > 0 {
			var items [][]Run
			for _, g := range groups {
				if r := spansToRuns(g); len(r) > 0 {
					items = append(items, r)
				}
			}
			if len(items) > 0 {
				return items
			}
		}

		var flat []rawRichSpan
		if err := json.Unmarshal(raw, &flat); err == nil && len(flat) > 0 {
			var items [][]Run
			for _, sp := range flat {
				if r := spansToRuns([]rawRichSpan{sp}); len(r) > 0 {
					items = append(items, r)
				}
			}
			if len(items) > 0 {
				return items
			}
		}

		var strs []string
		if err := json.Unmarshal(raw, &strs); err == nil && len(strs) > 0 {
			var items [][]Run
			for _, s := range strs {
				s = cleanNewlines(s)
				if s != "" {
					items = append(items, []Run{{Text: s}})
				}
			}
			if len(items) > 0 {
				return items
			}
		}
	}

	if fallbackText != "" {
		var items [][]Run
		for _, line := range strings.Split(fallbackText, "\n") {
			if line != "" {
				items = append(items, []Run{{Text: line}})
			}
		}
		return items
	}
	return nil
}

func spansToRuns(spans []rawRichSpan) []Run {
	var out []Run
	for _, sp := range spans {
		if sp.Type != "" && sp.Type != "text" {
			continue
		}
		txt := cleanContentPlaceholders(cleanNewlines(sp.Text.Content))
		if txt == "" {
			continue
		}
		link := normalizeMarkdownLink(sp.Text.Link)
		// 合并相邻且样式完全一致的 Run，减少碎片同时保持拼接文本完全不变
		if n := len(out); n > 0 &&
			out[n-1].Bold == sp.Text.Bold &&
			out[n-1].Highlight == sp.Text.Highlight &&
			out[n-1].Link == link {
			out[n-1].Text += txt
			continue
		}
		out = append(out, Run{
			Text:      txt,
			Bold:      sp.Text.Bold,
			Highlight: sp.Text.Highlight,
			Link:      link,
		})
	}
	return out
}

func concatRuns(runs []Run) string {
	if len(runs) == 0 {
		return ""
	}
	if len(runs) == 1 {
		return runs[0].Text
	}
	var sb strings.Builder
	for _, r := range runs {
		sb.WriteString(r.Text)
	}
	return sb.String()
}

func runsToMarkdown(runs []Run) string {
	var sb strings.Builder
	for _, r := range runs {
		txt := r.Text
		if txt == "" {
			continue
		}
		switch {
		case r.Link != "":
			label := txt
			if r.Bold {
				label = "**" + strings.TrimSpace(label) + "**"
			}
			sb.WriteString("[" + label + "](" + r.Link + ")")
		case r.Bold:
			sb.WriteString(wrapMarkdownInline(txt, "**"))
		case r.Highlight:
			sb.WriteString(wrapMarkdownInline(txt, "*"))
		default:
			sb.WriteString(txt)
		}
	}
	return sb.String()
}

func wrapMarkdownInline(txt, marker string) string {
	trimmed := strings.TrimSpace(txt)
	if trimmed == "" {
		return txt
	}
	leadLen := len(txt) - len(strings.TrimLeft(txt, " \t"))
	trailLen := len(txt) - len(strings.TrimRight(txt, " \t"))
	lead := txt[:leadLen]
	trail := ""
	if trailLen > 0 {
		trail = txt[len(txt)-trailLen:]
	}
	return lead + marker + trimmed + marker + trail
}

func normalizeMarkdownLink(rawLink string) string {
	rawLink = strings.TrimSpace(rawLink)
	if rawLink == "" {
		return ""
	}
	if strings.HasPrefix(rawLink, "http://") || strings.HasPrefix(rawLink, "https://") {
		return rawLink
	}
	parsed, err := url.Parse(rawLink)
	if err != nil {
		return rawLink
	}
	decoded := strings.TrimSpace(parsed.Query().Get("url"))
	if decoded == "" {
		return rawLink
	}
	if unescaped, err := url.QueryUnescape(decoded); err == nil && strings.TrimSpace(unescaped) != "" {
		return strings.TrimSpace(unescaped)
	}
	return decoded
}

// AudioByAlias 批量查询音频播放详情（POST /pc/bauhinia/v1/audio/mutiget_by_alias）。
func (c *Client) AudioByAlias(ids ...string) ([]Audio, error) {
	cleaned := make([]string, 0, len(ids))
	for _, id := range ids {
		for _, part := range strings.Split(id, ",") {
			if s := strings.TrimSpace(part); s != "" {
				cleaned = append(cleaned, s)
			}
		}
	}
	if len(cleaned) == 0 {
		return []Audio{}, nil
	}

	var raw struct {
		List []rawAudio `json:"list"`
	}
	err := c.postJSON("/pc/bauhinia/v1/audio/mutiget_by_alias", map[string]any{
		"ids":            strings.Join(cleaned, ","),
		"get_extra_data": 1,
	}, &raw)
	if err != nil {
		return nil, err
	}

	out := make([]Audio, 0, len(raw.List))
	for _, item := range raw.List {
		out = append(out, item.toAudio())
	}
	return out, nil
}

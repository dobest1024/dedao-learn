package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// CardSlide 3:4 竖版小红书风结构化知识卡片单页数据。
type CardSlide struct {
	Kind      string   `json:"kind"` // "cover" | "point" | "summary"
	Kicker    string   `json:"kicker"`
	Title     string   `json:"title"`
	Subtitle  string   `json:"subtitle"`
	Bullets   []string `json:"bullets"`
	Quote     string   `json:"quote"`
	Timestamp string   `json:"timestamp"`
}

// CardDeck 整套多页知识卡片组（与 SQLite ai_cards 表及前端 CardDeckPanel 对齐）。
type CardDeck struct {
	TargetKey   string      `json:"targetKey"`
	Title       string      `json:"title"`
	SourceTitle string      `json:"sourceTitle"`
	Author      string      `json:"author"`
	ModelLabel  string      `json:"modelLabel"`
	IsFallback  bool        `json:"isFallback"`
	UpdatedAt   int64       `json:"updatedAt"`
	Slides      []CardSlide `json:"slides"`
}

// DistillCardsInput 知识卡片提炼输入素材。
type DistillCardsInput struct {
	TargetKind  string // "course" | "odob" | "ebook"
	TargetKey   string
	Title       string
	SourceTitle string
	Author      string
	PlainText   string
	Elites      []string
}

// CardTargetKey 生成知识卡片缓存主键（如 "course:abc123" 或 "ebook:book1:ch2"）。
func CardTargetKey(targetKind, targetID string) string {
	k := strings.TrimSpace(targetKind)
	if k == "" {
		k = "course"
	}
	return k + ":" + strings.TrimSpace(targetID)
}

// IsMechanicalFallbackDeck 检测是否为无 AI 时的本地结构提炼回退卡组（供配置 AI 后自动自愈重绘）。
func IsMechanicalFallbackDeck(deck CardDeck) bool {
	if deck.IsFallback {
		return true
	}
	if strings.HasPrefix(strings.TrimSpace(deck.ModelLabel), "本地结构提炼") {
		return true
	}
	return isMechanicalFallbackSlides(deck.Slides)
}

func isMechanicalFallbackSlides(slides []CardSlide) bool {
	if len(slides) == 0 {
		return false
	}
	last := slides[len(slides)-1]
	if strings.Contains(last.Quote, "重绘更具网感的深度精炼卡片") ||
		strings.Contains(last.Quote, "可用大模型重写更具传播力的小红书金句文案") ||
		strings.Contains(last.Quote, "生成更具小红书网感的精炼卡片") {
		return true
	}
	pointCount := 0
	for _, s := range slides {
		if s.Kind != "point" {
			continue
		}
		pointCount++
		if !strings.HasPrefix(s.Kicker, "PART ") || strings.TrimSpace(s.Subtitle) != "" {
			return false
		}
	}
	return pointCount > 0
}

// BuildCardSystemPrompt 生成按内容类型保持字节稳定的系统提示词（移植自 Sip card_ai.rs）。
func BuildCardSystemPrompt(targetKind string) string {
	var kindLabel string
	switch strings.TrimSpace(targetKind) {
	case "ebook":
		kindLabel = "电子书章节与核心观点"
	case "odob":
		kindLabel = "每天听本书讲书文稿"
	default:
		kindLabel = "课程单讲深度文稿"
	}
	return fmt.Sprintf(
		"你是顶级小红书知识博主兼平面排版编辑。请把用户提供的%s拆解成一套 5~9 张 3:4 竖版小红书图文知识卡片（纯 JSON 数组）。\n\n"+
			"核心要求：\n"+
			"1. 按内容干货密度生成 5~9 张卡片，不遗漏核心论点、反常识洞察、关键案例与方法论。\n"+
			"2. 每张卡片聚焦 1 个独立主题，文字精炼有呼吸感，适合 3:4 竖屏一屏阅读。\n"+
			"3. 严格输出纯 JSON 数组（禁止 markdown 代码块与多余解释），元素格式：\n"+
			"{\n"+
			"  \"kind\": \"cover\" | \"point\" | \"summary\",\n"+
			"  \"kicker\": \"短眉标（2-8字，如 深度拆解 / 观点 01 / 核心带走）\",\n"+
			"  \"title\": \"卡片大标题（封面≤22字有吸引力；内容卡≤18字直击要点）\",\n"+
			"  \"subtitle\": \"副标题或金句钩子（封面≤42字；内容卡可空或≤24字）\",\n"+
			"  \"bullets\": [\"精炼要点1（16-42字，含细节或数据）\", \"要点2\", \"要点3\"],\n"+
			"  \"quote\": \"一句值得划线转发的犀利金句（≤40字，可空）\",\n"+
			"  \"timestamp\": \"对应时间戳如 08:20（无时间戳留空字符串）\"\n"+
			"}\n"+
			"4. 第 1 张为 kind=\"cover\"，最后 1 张为 kind=\"summary\"，中间均为 kind=\"point\"。全程自然流畅简体中文，遵循中文排版规范（中英文、中文与数字之间留 1 个半角空格，如「提速 26 倍」「OpenAI 颠覆」；全角标点旁不加空格）。",
		kindLabel,
	)
}

// DistillCards 执行知识卡片组 AI 提炼；若当前无已就绪 AI / 本机 Agent，或上游超时/格式异常，则优雅降级为本地结构提炼预览卡（isFallback=true）。
func (s *Service) DistillCards(ctx context.Context, target ResolvedTarget, in DistillCardsInput) (CardDeck, error) {
	nowUnix := time.Now().Unix()
	material := buildCardMaterial(in, target.Protocol == "cli")
	if strings.TrimSpace(material) == "" || s.validateTargetReady(ctx, target) != nil {
		return BuildFallbackCardDeck(in, "本地结构提炼", nowUnix), nil
	}

	timeout := 90 * time.Second
	if target.Protocol == "cli" {
		timeout = 180 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	tag := "lesson_content"
	if in.TargetKind == "ebook" {
		tag = "book_excerpt"
	}
	var userBuilder strings.Builder
	if in.SourceTitle != "" {
		userBuilder.WriteString("来源：《" + in.SourceTitle + "》\n")
	}
	if in.Author != "" {
		userBuilder.WriteString("作者/主讲：" + in.Author + "\n")
	}
	if in.Title != "" {
		userBuilder.WriteString("标题：" + in.Title + "\n")
	}
	userBuilder.WriteString("\n<" + tag + ">\n")
	userBuilder.WriteString(material)
	userBuilder.WriteString("\n</" + tag + ">\n\n请提炼 5~9 张完整小红书图文知识卡片 JSON 数组（直接输出纯 JSON 数组）。")

	raw, err := s.StreamTarget(
		runCtx,
		target,
		InjectMemoryPrompt(BuildCardSystemPrompt(in.TargetKind), s.dataDir),
		[]Message{{Role: "user", Content: userBuilder.String()}},
		target.Protocol == "cli",
		nil,
	)
	if err != nil {
		if ctx.Err() != nil {
			return CardDeck{}, ctx.Err()
		}
		return BuildFallbackCardDeck(in, fmt.Sprintf("本地结构提炼（%s 未就绪）", target.Label()), nowUnix), nil
	}

	slides, ok := ParseSlidesJSON(raw)
	if !ok || len(slides) < 2 {
		return BuildFallbackCardDeck(in, fmt.Sprintf("本地结构提炼（%s 格式回退）", target.Label()), nowUnix), nil
	}
	return CardDeck{
		TargetKey:   in.TargetKey,
		Title:       in.Title,
		SourceTitle: in.SourceTitle,
		Author:      in.Author,
		ModelLabel:  target.Label(),
		IsFallback:  false,
		UpdatedAt:   nowUnix,
		Slides:      slides,
	}, nil
}

func buildCardMaterial(in DistillCardsInput, isCLI bool) string {
	maxRunes := 18000
	if isCLI {
		maxRunes = 15000
	}
	var parts []string
	if len(in.Elites) > 0 {
		var eb strings.Builder
		eb.WriteString("【核心划重点】\n")
		for _, e := range in.Elites {
			if t := strings.TrimSpace(e); t != "" {
				eb.WriteString("- " + t + "\n")
			}
		}
		parts = append(parts, strings.TrimSpace(eb.String()))
	}
	if body := strings.TrimSpace(in.PlainText); body != "" {
		parts = append(parts, body)
	}
	joined := strings.TrimSpace(strings.Join(parts, "\n\n"))
	if joined == "" && strings.TrimSpace(in.Title) != "" {
		return strings.TrimSpace(in.Title)
	}
	runes := []rune(joined)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}
	return joined
}

// ───────────────────────── 鲁棒 JSON 数组解析器（移植自 Sip card_ai.rs） ─────────────────────────

var (
	reThinkBlock = regexp.MustCompile(`(?is)<think>.*?</think>`)
	reCodeFence  = regexp.MustCompile("(?is)```(?:json)?\\s*(.*?)\\s*```")
)

func stripReasoningAndFences(raw string) string {
	noThink := reThinkBlock.ReplaceAllString(raw, "")
	if m := reCodeFence.FindStringSubmatch(noThink); len(m) >= 2 {
		inner := strings.TrimSpace(m[1])
		if strings.HasPrefix(inner, "[") || strings.HasPrefix(inner, "{") {
			return inner
		}
	}
	return strings.TrimSpace(noThink)
}

// ParseSlidesJSON 从可能夹杂 <think> 标签、Markdown 代码围栏、带方括号说明文字或对象包装的 LLM 输出中解析卡片数组。
func ParseSlidesJSON(raw string) ([]CardSlide, bool) {
	cleaned := stripReasoningAndFences(raw)
	if slides, ok := tryParseSlidesFromStr(cleaned); ok {
		return slides, true
	}
	return tryParseSlidesFromStr(strings.TrimSpace(raw))
}

func tryParseSlidesFromStr(s string) ([]CardSlide, bool) {
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch != '[' && ch != '{' {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(s[i:]))
		var val any
		if err := dec.Decode(&val); err != nil {
			continue
		}
		arr, ok := extractSlidesArray(val)
		if !ok || len(arr) < 2 {
			continue
		}
		if len(arr) > 24 {
			arr = arr[:24]
		}
		total := len(arr)
		var slides []CardSlide
		for idx, item := range arr {
			if slide, ok := coerceSlide(item, idx, total); ok {
				slides = append(slides, slide)
			}
		}
		if len(slides) >= 2 {
			// 校正首尾卡片类型
			slides[0].Kind = "cover"
			if len(slides) >= 3 {
				slides[len(slides)-1].Kind = "summary"
			}
			return slides, true
		}
	}
	return nil, false
}

func extractSlidesArray(val any) ([]any, bool) {
	switch v := val.(type) {
	case []any:
		return v, true
	case map[string]any:
		for _, key := range []string{"slides", "cards", "items", "data", "deck", "pages"} {
			if rawArr, exists := v[key]; exists {
				if arr, ok := rawArr.([]any); ok {
					return arr, true
				}
			}
		}
		for _, rawVal := range v {
			if arr, ok := rawVal.([]any); ok {
				for _, elem := range arr {
					if _, isObj := elem.(map[string]any); isObj {
						return arr, true
					}
				}
			}
		}
	}
	return nil, false
}

func coerceSlide(item any, idx, total int) (CardSlide, bool) {
	obj, ok := item.(map[string]any)
	if !ok {
		return CardSlide{}, false
	}
	pickStr := func(keys ...string) string {
		for _, k := range keys {
			if raw, exists := obj[k]; exists {
				if s, ok := raw.(string); ok {
					if t := strings.TrimSpace(s); t != "" {
						return FormatCJKTypography(t)
					}
				}
			}
		}
		return ""
	}

	title := pickStr("title", "heading", "headline")
	var bullets []string
	for _, bk := range []string{"bullets", "points", "items"} {
		rawB, exists := obj[bk]
		if !exists || rawB == nil {
			continue
		}
		switch bv := rawB.(type) {
		case []any:
			for _, x := range bv {
				if xs, ok := x.(string); ok {
					if t := FormatCJKTypography(xs); t != "" {
						bullets = append(bullets, t)
					}
				}
			}
		case string:
			for _, line := range strings.Split(bv, "\n") {
				t := strings.TrimSpace(line)
				t = strings.TrimLeft(t, "-*•· ")
				t = FormatCJKTypography(t)
				if t != "" {
					bullets = append(bullets, t)
				}
			}
		}
		if len(bullets) > 0 {
			break
		}
	}
	if bullets == nil {
		bullets = []string{}
	}
	if title == "" && len(bullets) == 0 {
		return CardSlide{}, false
	}
	if title == "" && len(bullets) > 0 {
		title = clipCleanRunes(bullets[0], 20)
	}

	rawKind := strings.ToLower(pickStr("kind", "type"))
	var kind string
	switch rawKind {
	case "cover", "point", "summary":
		kind = rawKind
	default:
		switch {
		case idx == 0:
			kind = "cover"
		case idx+1 == total && total >= 3:
			kind = "summary"
		default:
			kind = "point"
		}
	}

	return CardSlide{
		Kind:      kind,
		Kicker:    pickStr("kicker", "tag", "eyebrow", "badge"),
		Title:     title,
		Subtitle:  pickStr("subtitle", "subTitle", "desc", "description"),
		Bullets:   bullets,
		Quote:     pickStr("quote", "highlight", "goldenQuote"),
		Timestamp: strings.TrimSpace(pickRawStr(obj, "timestamp", "time")),
	}, true
}

func pickRawStr(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if raw, exists := obj[k]; exists {
			if s, ok := raw.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// ───────────────────────── 本地结构化预览卡提炼（零 AI 可用时的优雅回退） ─────────────────────────

// BuildFallbackCardDeck 在未配置 AI 时基于标题、官方划重点与核心自然段生成 5~7 张结构化预览卡。
func BuildFallbackCardDeck(in DistillCardsInput, modelLabel string, updatedAt int64) CardDeck {
	if strings.TrimSpace(modelLabel) == "" {
		modelLabel = "本地结构提炼"
	}
	title := FormatCJKTypography(nzStr(in.Title, nzStr(in.SourceTitle, "细品知识卡片")))
	source := FormatCJKTypography(in.SourceTitle)
	author := FormatCJKTypography(in.Author)

	coverKicker := "课程精粹"
	summaryScope := "本讲"
	switch in.TargetKind {
	case "ebook":
		coverKicker = "章节拆解"
		summaryScope = "本章"
	case "odob":
		coverKicker = "听书拆解"
		summaryScope = "本书"
	}

	var subtitleParts []string
	if source != "" && source != title {
		subtitleParts = append(subtitleParts, "《"+source+"》")
	}
	if author != "" {
		subtitleParts = append(subtitleParts, author)
	}
	coverSubtitle := strings.Join(subtitleParts, " · ")

	paragraphs := extractCleanParagraphs(in.PlainText)
	elites := cleanSentenceSlice(in.Elites)

	coverQuote := ""
	if len(elites) > 0 {
		coverQuote = clipCleanRunes(elites[0], 38)
	} else if len(paragraphs) > 0 {
		coverQuote = clipCleanRunes(firstSentence(paragraphs[0]), 38)
	}
	if coverSubtitle == "" && len(paragraphs) > 0 {
		coverSubtitle = clipCleanRunes(firstSentence(paragraphs[0]), 36)
	}

	// 收集候选要点单元：优先结合官方划重点与核心段落句子
	var pointUnits []string
	seen := make(map[string]struct{})
	addUnit := func(s string) {
		t := FormatCJKTypography(s)
		if utf8.RuneCountInString(t) < 8 {
			return
		}
		key := clipCleanRunes(t, 24)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		pointUnits = append(pointUnits, t)
	}
	for _, e := range elites {
		addUnit(e)
	}
	for _, p := range paragraphs {
		for _, sent := range splitChineseSentences(p) {
			addUnit(sent)
			if len(pointUnits) >= 18 {
				break
			}
		}
		if len(pointUnits) >= 18 {
			break
		}
	}
	if len(pointUnits) == 0 {
		pointUnits = []string{
			title,
			"在右侧「设置 › AI 模型与路由」启用本机 AI Agent（如 Codex / Claude Code / Antigravity）或配置云端/Ollama 模型，即可深度提炼整篇核心逻辑。",
			"支持一键切换 6 套出版级 3:4 知识卡片主题并批量导出高清 PNG。",
		}
	}

	// 组装 3~5 张中间观点卡（总张数控制在 5~7 张）
	targetPointCards := 3
	switch {
	case len(pointUnits) >= 13:
		targetPointCards = 5
	case len(pointUnits) >= 9:
		targetPointCards = 4
	case len(pointUnits) >= 4:
		targetPointCards = 3
	}

	slides := []CardSlide{
		{
			Kind:     "cover",
			Kicker:   coverKicker,
			Title:    clipCleanRunes(title, 24),
			Subtitle: clipCleanRunes(coverSubtitle, 42),
			Bullets:  []string{},
			Quote:    coverQuote,
		},
	}

	chunkSize := (len(pointUnits) + targetPointCards - 1) / targetPointCards
	if chunkSize < 1 {
		chunkSize = 1
	}
	if chunkSize > 3 {
		chunkSize = 3
	}

	cardIdx := 0
	for start := 0; start < len(pointUnits) && cardIdx < targetPointCards; start += chunkSize {
		end := start + chunkSize
		if end > len(pointUnits) {
			end = len(pointUnits)
		}
		group := pointUnits[start:end]
		if len(group) == 0 {
			continue
		}
		cardIdx++
		cardTitle := derivePointTitle(group[0], cardIdx)
		bullets := make([]string, 0, len(group))
		for _, g := range group {
			bullets = append(bullets, clipCleanRunes(g, 48))
		}
		slides = append(slides, CardSlide{
			Kind:     "point",
			Kicker:   fmt.Sprintf("PART %02d", cardIdx),
			Title:    cardTitle,
			Subtitle: "",
			Bullets:  bullets,
			Quote:    "",
		})
	}

	// 保底至少 3 张 point 卡（令整套达到 5~7 张）
	for len(slides) < 4 && len(pointUnits) > 0 {
		idx := len(slides)
		unit := pointUnits[(idx-1)%len(pointUnits)]
		slides = append(slides, CardSlide{
			Kind:    "point",
			Kicker:  fmt.Sprintf("PART %02d", idx),
			Title:   derivePointTitle(unit, idx),
			Bullets: []string{clipCleanRunes(unit, 48)},
		})
	}

	var summaryBullets []string
	for i := 0; i < len(elites) && len(summaryBullets) < 3; i++ {
		summaryBullets = append(summaryBullets, clipCleanRunes(elites[i], 42))
	}
	for i := 0; i < len(pointUnits) && len(summaryBullets) < 3; i++ {
		cand := clipCleanRunes(pointUnits[i], 42)
		dup := false
		for _, ex := range summaryBullets {
			if ex == cand {
				dup = true
				break
			}
		}
		if !dup {
			summaryBullets = append(summaryBullets, cand)
		}
	}
	if summaryBullets == nil {
		summaryBullets = []string{}
	}

	slides = append(slides, CardSlide{
		Kind:     "summary",
		Kicker:   "核心带走",
		Title:    summaryScope + "值得记住的要点",
		Subtitle: "",
		Bullets:  summaryBullets,
		Quote:    "连接本机 AI Agent 或大模型后，可一键重绘更具网感的深度精炼卡片。",
	})

	return CardDeck{
		TargetKey:   in.TargetKey,
		Title:       in.Title,
		SourceTitle: in.SourceTitle,
		Author:      in.Author,
		ModelLabel:  modelLabel,
		IsFallback:  true,
		UpdatedAt:   updatedAt,
		Slides:      slides,
	}
}

func extractCleanParagraphs(text string) []string {
	var out []string
	for _, raw := range strings.Split(text, "\n") {
		t := strings.TrimSpace(raw)
		t = strings.TrimLeft(t, "#>-* ")
		t = FormatCJKTypography(t)
		if utf8.RuneCountInString(t) >= 10 {
			out = append(out, t)
		}
	}
	return out
}

func cleanSentenceSlice(list []string) []string {
	var out []string
	for _, item := range list {
		for _, line := range strings.Split(item, "\n") {
			t := FormatCJKTypography(strings.TrimLeft(strings.TrimSpace(line), "-*• "))
			if utf8.RuneCountInString(t) >= 6 {
				out = append(out, t)
			}
		}
	}
	return out
}

func splitChineseSentences(p string) []string {
	var out []string
	var cur strings.Builder
	for _, r := range p {
		cur.WriteRune(r)
		if r == '。' || r == '！' || r == '？' || r == '；' {
			s := strings.TrimSpace(cur.String())
			cur.Reset()
			if utf8.RuneCountInString(s) >= 10 {
				out = append(out, s)
			}
		}
	}
	if tail := strings.TrimSpace(cur.String()); utf8.RuneCountInString(tail) >= 10 {
		out = append(out, tail)
	}
	return out
}

func firstSentence(p string) string {
	sents := splitChineseSentences(p)
	if len(sents) > 0 {
		return sents[0]
	}
	return p
}

func derivePointTitle(sentence string, idx int) string {
	s := strings.TrimSpace(sentence)
	for _, sep := range []string{"：", ":", "，", "。", "；", "——"} {
		if pos := strings.Index(s, sep); pos > 0 {
			head := strings.TrimSpace(s[:pos])
			rc := utf8.RuneCountInString(head)
			if rc >= 5 && rc <= 18 {
				return head
			}
		}
	}
	clipped := clipCleanRunes(s, 16)
	if clipped != "" {
		return clipped
	}
	return fmt.Sprintf("核心要点 %02d", idx)
}

func clipCleanRunes(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "，、；：,;: ")
	r := []rune(s)
	if len(r) <= maxRunes {
		return string(r)
	}
	return strings.TrimRight(string(r[:maxRunes]), "，、；：,;: ") + "…"
}

// ───────────────────────── 中西文混排盘古之白（移植自 Sip cards.rs） ─────────────────────────

func isCJKIdeograph(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0xF900 && r <= 0xFAFF)
}

func isFullwidthCJKPunct(r rune) bool {
	switch r {
	case '，', '。', '！', '？', '；', '：', '、', '（', '）', '《', '》', '「', '」', '『', '』', '“', '”', '【', '】', '—', '…':
		return true
	}
	return false
}

func isASCIIAlnum(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// FormatCJKTypography 规范化中西文与数字间距（如 "提速26倍" -> "提速 26 倍"），并紧贴全角标点。
func FormatCJKTypography(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	out := make([]rune, 0, len(runes)+8)
	for i, c := range runes {
		var prev rune
		hasPrev := len(out) > 0
		if hasPrev {
			prev = out[len(out)-1]
		}
		if c == ' ' || c == '\t' {
			var next rune
			hasNext := i+1 < len(runes)
			if hasNext {
				next = runes[i+1]
			}
			if (hasPrev && (prev == ' ' || isFullwidthCJKPunct(prev))) || (hasNext && isFullwidthCJKPunct(next)) {
				continue
			}
			out = append(out, ' ')
			continue
		}
		if isFullwidthCJKPunct(c) {
			for len(out) > 0 && out[len(out)-1] == ' ' {
				out = out[:len(out)-1]
			}
			out = append(out, c)
			continue
		}
		if hasPrev {
			needSpace := (isCJKIdeograph(prev) && (isASCIIAlnum(c) || c == '@' || c == '#')) ||
				((isASCIIAlnum(prev) || prev == '%') && isCJKIdeograph(c))
			if needSpace {
				out = append(out, ' ')
			}
		}
		out = append(out, c)
	}
	return strings.TrimSpace(string(out))
}

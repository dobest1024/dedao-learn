package ai

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"
)

// VideoGenConfig 持久化到 SQLite settings 的 AI 讲解视频配置。
type VideoGenConfig struct {
	ModelProvider      string `json:"modelProvider"`      // "follow_chat" 或任意 providerId / "cli-*"
	Model              string `json:"model"`              // 可选模型覆盖
	AspectRatio        string `json:"aspectRatio"`        // "9:16" | "3:4" | "16:9" | "1:1"
	DurationSec        int    `json:"durationSec"`        // 30 | 45 | 75
	Resolution         string `json:"resolution"`         // "720p" | "1080p"
	FPS                int    `json:"fps"`                // 24 | 30
	EnableTTS          bool   `json:"enableTts"`          // 默认 true
	ShowSubtitles      bool   `json:"showSubtitles"`      // 默认 true
	BilingualSubtitles bool   `json:"bilingualSubtitles"` // 默认 false
	SecondLang         string `json:"secondLang"`         // "en" | "ja" | "ko" | "fr"
	TTSVoice           string `json:"ttsVoice"`           // 默认 "system"
	Strategy           string `json:"strategy"`           // "auto" | "contrast" | "diagram" | "magazine" | "timeline" | "dialogue"
}

// VideoStyleRecord 最近生成视频的创意策略记录（用于自动规避最近 5 条重复套路）。
type VideoStyleRecord struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Strategy       string `json:"strategy"`
	Archetype      string `json:"archetype"`
	ColorMood      string `json:"colorMood"`
	LayoutMetaphor string `json:"layoutMetaphor"`
	CreatedAt      int64  `json:"createdAt"`
}

// VideoScene 单幕分镜脚本与视觉舞台。
type VideoScene struct {
	ID             string  `json:"id"`
	Title          string  `json:"title"`
	Narration      string  `json:"narration"`
	SubtitleZh     string  `json:"subtitleZh"`
	SubtitleSecond string  `json:"subtitleSecond"`
	VisualBeat     string  `json:"visualBeat,omitempty"`
	SVG            string  `json:"svg,omitempty"`
	HTML           string  `json:"html,omitempty"`
	AccentColor    string  `json:"accentColor,omitempty"`
	EstSec         float64 `json:"estSec"`
	StartSec       float64 `json:"startSec"`
	EndSec         float64 `json:"endSec"`
}

// VideoDirectorPlan 创意导演总分镜方案。
type VideoDirectorPlan struct {
	Title           string       `json:"title"`
	Strategy        string       `json:"strategy"`
	Archetype       string       `json:"archetype"`
	ColorMood       string       `json:"colorMood"`
	LayoutMetaphor  string       `json:"layoutMetaphor"`
	VisualDirection string       `json:"visualDirection"`
	Scenes          []VideoScene `json:"scenes"`
}

// VideoStrategies 全部可选的具名创意叙事策略（不含 auto）。
var VideoStrategies = []string{"contrast", "diagram", "magazine", "timeline", "dialogue"}

// DefaultVideoGenConfig 返回与 Sip 对齐的默认视频配置。
func DefaultVideoGenConfig() VideoGenConfig {
	return VideoGenConfig{
		ModelProvider:      "follow_chat",
		Model:              "",
		AspectRatio:        "9:16",
		DurationSec:        45,
		Resolution:         "720p",
		FPS:                24,
		EnableTTS:          true,
		ShowSubtitles:      true,
		BilingualSubtitles: false,
		SecondLang:         "en",
		TTSVoice:           "system",
		Strategy:           "auto",
	}
}

// NormalizeVideoGenConfig 校验并规范化视频生成配置。
func NormalizeVideoGenConfig(cfg VideoGenConfig) VideoGenConfig {
	if strings.TrimSpace(cfg.ModelProvider) == "" {
		cfg.ModelProvider = "follow_chat"
	}
	cfg.Model = strings.TrimSpace(cfg.Model)
	switch strings.TrimSpace(cfg.AspectRatio) {
	case "9:16", "3:4", "16:9", "1:1":
		cfg.AspectRatio = strings.TrimSpace(cfg.AspectRatio)
	default:
		cfg.AspectRatio = "9:16"
	}
	switch cfg.DurationSec {
	case 30, 45, 75:
	default:
		if cfg.DurationSec <= 35 && cfg.DurationSec > 0 {
			cfg.DurationSec = 30
		} else if cfg.DurationSec >= 60 {
			cfg.DurationSec = 75
		} else {
			cfg.DurationSec = 45
		}
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Resolution), "1080p") {
		cfg.Resolution = "1080p"
	} else {
		cfg.Resolution = "720p"
	}
	if cfg.FPS != 30 {
		cfg.FPS = 24
	}
	switch strings.ToLower(strings.TrimSpace(cfg.SecondLang)) {
	case "en", "ja", "ko", "fr":
		cfg.SecondLang = strings.ToLower(strings.TrimSpace(cfg.SecondLang))
	default:
		cfg.SecondLang = "en"
	}
	if strings.TrimSpace(cfg.TTSVoice) == "" {
		cfg.TTSVoice = "system"
	}
	cfg.Strategy = NormalizeVideoStrategy(cfg.Strategy)
	return cfg
}

// NormalizeVideoStrategy 规范化创意策略标识。
func NormalizeVideoStrategy(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "contrast", "diagram", "magazine", "timeline", "dialogue":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "auto"
	}
}

// StrategyDisplayName 返回创意策略的中文展示名。
func StrategyDisplayName(strategy string) string {
	switch NormalizeVideoStrategy(strategy) {
	case "contrast":
		return "对比反转"
	case "diagram":
		return "动态图解"
	case "magazine":
		return "杂志排版"
	case "timeline":
		return "时间轴演进"
	case "dialogue":
		return "对话剧场"
	default:
		return "每次自由惊喜"
	}
}

// MapVideoDimensions 根据画幅比例与分辨率返回视频像素尺寸（保证偶数，满足 H.264 要求）。
func MapVideoDimensions(aspectRatio, resolution string) (width, height int, normAspect string) {
	high := strings.EqualFold(strings.TrimSpace(resolution), "1080p")
	switch strings.TrimSpace(aspectRatio) {
	case "3:4":
		if high {
			return 1080, 1440, "3:4"
		}
		return 720, 960, "3:4"
	case "16:9":
		if high {
			return 1920, 1080, "16:9"
		}
		return 1280, 720, "16:9"
	case "1:1":
		if high {
			return 1080, 1080, "1:1"
		}
		return 960, 960, "1:1"
	default:
		if high {
			return 1080, 1920, "9:16"
		}
		return 720, 1280, "9:16"
	}
}

// PickDistinctStrategy 在 auto 模式下自动避开最近 5 条历史中用过的策略；
// 若 5 种策略都在最近 5 条中出现，则挑选最久未使用的一种。
func PickDistinctStrategy(requested string, recent []VideoStyleRecord) string {
	norm := NormalizeVideoStrategy(requested)
	if norm != "auto" {
		return norm
	}
	limit := len(recent)
	if limit > 5 {
		limit = 5
	}
	window := recent[:limit]
	// 记录每个策略在最近 5 条中最后一次出现的下标（越小越近）
	lastSeen := make(map[string]int, len(VideoStrategies))
	for _, s := range VideoStrategies {
		lastSeen[s] = -1
	}
	for i, rec := range window {
		st := NormalizeVideoStrategy(rec.Strategy)
		if st == "auto" {
			continue
		}
		if prev, ok := lastSeen[st]; ok && prev == -1 {
			lastSeen[st] = i
		}
	}
	// 优先选择在最近 5 条中从未出现过的策略
	for _, s := range VideoStrategies {
		if lastSeen[s] == -1 {
			return s
		}
	}
	// 全部 5 种都出现过时，选择最久未使用的（下标最大）
	best := VideoStrategies[0]
	bestIdx := lastSeen[best]
	for _, s := range VideoStrategies[1:] {
		if lastSeen[s] > bestIdx {
			best = s
			bestIdx = lastSeen[s]
		}
	}
	return best
}

// AppendStyleHistory 将本次使用的创意策略写入历史头部，最多保留最近 5 条。
func AppendStyleHistory(recent []VideoStyleRecord, rec VideoStyleRecord) []VideoStyleRecord {
	out := make([]VideoStyleRecord, 0, 5)
	out = append(out, rec)
	for _, item := range recent {
		if len(out) >= 5 {
			break
		}
		out = append(out, item)
	}
	return out
}

func secondLangName(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "ja":
		return "日本語"
	case "ko":
		return "한국어"
	case "fr":
		return "Français"
	default:
		return "English"
	}
}

// BuildVideoDirectorPrompts 构造创意导演分镜提示词（结合最近 5 条风格历史防重复）。
func BuildVideoDirectorPrompts(
	targetKind string,
	aspectRatio string,
	durationSec int,
	bilingual bool,
	secondLang string,
	chosenStrategy string,
	userPrompt string,
	recent []VideoStyleRecord,
) (systemPrompt, guidance string) {
	sceneRange := "5-6"
	if durationSec <= 35 {
		sceneRange = "4-5"
	} else if durationSec >= 65 {
		sceneRange = "6-7"
	}

	avoidBlock := "暂无历史记录，请大胆给出眼前一亮的视觉隐喻与节奏。"
	if len(recent) > 0 {
		limit := len(recent)
		if limit > 5 {
			limit = 5
		}
		var lines []string
		for _, r := range recent[:limit] {
			lines = append(lines, fmt.Sprintf("- 《%s》：策略=%s | 原型=%s | 色调=%s | 隐喻=%s",
				r.Title, StrategyDisplayName(r.Strategy), r.Archetype, r.ColorMood, r.LayoutMetaphor))
		}
		avoidBlock = "最近 5 条已用过的创意套路（本次必须刻意避开相同的配色情绪与构图隐喻）：\n" + strings.Join(lines, "\n")
	}

	bilingualRule := `subtitleZh 为简练有力的中文单句字幕（≤22字），subtitleSecond 留空字符串 ""。`
	if bilingual {
		bilingualRule = fmt.Sprintf(`subtitleZh 为简练有力的中文单句字幕（≤22字），subtitleSecond 为地道自然的 %s 翻译字幕。`, secondLangName(secondLang))
	}

	systemPrompt = fmt.Sprintf(`你是顶级的知识类短视频总导演与动态视觉设计师（融合 3Blue1Brown 的清晰洞见、Vox 的叙事张力与出版级纸感排版美学）。
你的核心铁律是「熟悉 + 意外 = 惊喜」：禁止千篇一律的「标题页+要点123+总结页」PPT 套路！

本次指定叙事策略：【%s（%s）】。
要求：
1. 全片目标时长约 %d 秒，划分为 %s 幕节奏紧凑的分镜。
2. 每幕 narration 是口语化、有呼吸感、像聪明朋友聊天一样的中文旁白（18-42字）；%s
3. 为每一幕输出一段干净的、自包含的 SVG 概念图解片段（svg 字段，viewBox="0 0 600 420"，禁止 <script>/on* 事件/外链图片，使用几何图形、连线、数据对比条与简短中文标签表达该幕视觉隐喻）。
4. 仅输出纯 JSON 对象（不要任何多余说明），字段严格为：
{
  "title": "吸睛但不标题党的视频标题（<=18字）",
  "strategy": "%s",
  "archetype": "叙事原型名称",
  "colorMood": "配色情绪与主辅色",
  "layoutMetaphor": "独特视觉隐喻",
  "visualDirection": "整体视觉与动效方向（40-80字）",
  "scenes": [
    {
      "id": "s1",
      "title": "画面核心大字（<=14字）",
      "narration": "口语解说词",
      "subtitleZh": "主字幕",
      "subtitleSecond": "",
      "visualBeat": "本幕视觉动作说明",
      "accentColor": "#D96B27",
      "svg": "<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 600 420'>...</svg>",
      "estSec": 8.0
    }
  ]
}`, StrategyDisplayName(chosenStrategy), chosenStrategy, durationSec, sceneRange, bilingualRule, chosenStrategy)

	var g strings.Builder
	fmt.Fprintf(&g, "内容类型：%s\n目标画幅：%s\n目标时长：%d 秒\n", targetKind, aspectRatio, durationSec)
	if strings.TrimSpace(userPrompt) != "" {
		fmt.Fprintf(&g, "用户额外要求：%s\n", strings.TrimSpace(userPrompt))
	}
	g.WriteString("\n" + avoidBlock)
	return systemPrompt, g.String()
}

// ParseVideoDirectorPlan 从模型输出中提取并校验 VideoDirectorPlan。
func ParseVideoDirectorPlan(raw string, fallbackStrategy string) (VideoDirectorPlan, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return VideoDirectorPlan{}, false
	}
	if idx := strings.Index(trimmed, "```json"); idx >= 0 {
		rest := trimmed[idx+7:]
		if end := strings.Index(rest, "```"); end >= 0 {
			trimmed = strings.TrimSpace(rest[:end])
		}
	} else if idx := strings.Index(trimmed, "```"); idx >= 0 {
		rest := trimmed[idx+3:]
		if end := strings.Index(rest, "```"); end >= 0 {
			trimmed = strings.TrimSpace(rest[:end])
		}
	}
	start := strings.IndexByte(trimmed, '{')
	end := strings.LastIndexByte(trimmed, '}')
	if start < 0 || end <= start {
		return VideoDirectorPlan{}, false
	}
	var plan VideoDirectorPlan
	if err := json.Unmarshal([]byte(trimmed[start:end+1]), &plan); err != nil {
		return VideoDirectorPlan{}, false
	}
	if len(plan.Scenes) < 2 {
		return VideoDirectorPlan{}, false
	}
	if strings.TrimSpace(plan.Strategy) == "" || plan.Strategy == "auto" {
		plan.Strategy = fallbackStrategy
	}
	if strings.TrimSpace(plan.Archetype) == "" {
		plan.Archetype = StrategyDisplayName(plan.Strategy)
	}
	if strings.TrimSpace(plan.ColorMood) == "" {
		plan.ColorMood = strategyColorMood(plan.Strategy)
	}
	if strings.TrimSpace(plan.LayoutMetaphor) == "" {
		plan.LayoutMetaphor = strategyLayoutMetaphor(plan.Strategy)
	}
	for i := range plan.Scenes {
		sc := &plan.Scenes[i]
		if strings.TrimSpace(sc.ID) == "" {
			sc.ID = fmt.Sprintf("s%d", i+1)
		}
		if strings.TrimSpace(sc.Title) == "" {
			sc.Title = fmt.Sprintf("第 %d 幕", i+1)
		}
		if strings.TrimSpace(sc.SubtitleZh) == "" {
			sc.SubtitleZh = TruncateRunes(sc.Narration, 22)
		}
		if strings.TrimSpace(sc.Narration) == "" {
			sc.Narration = sc.SubtitleZh
		}
		if strings.TrimSpace(sc.AccentColor) == "" {
			sc.AccentColor = strategyAccentPalette(plan.Strategy)[i%4]
		}
		if sc.EstSec <= 1.5 || sc.EstSec > 30 {
			sc.EstSec = estimateNarrationSec(sc.Narration)
		}
		if strings.TrimSpace(sc.SVG) != "" {
			sc.SVG = SanitizeSVG(sc.SVG)
		}
		if !strings.Contains(strings.ToLower(sc.SVG), "<svg") {
			sc.SVG = buildBuiltinSceneSVG(plan.Strategy, i, len(plan.Scenes), sc.Title, sc.SubtitleZh, sc.AccentColor)
		}
	}
	return plan, true
}

func strategyColorMood(strategy string) string {
	switch strategy {
	case "contrast":
		return "暖纸墨黑 + 朱砂对比红"
	case "diagram":
		return "深墨蓝灰 + 青绿节点流"
	case "magazine":
		return "羊皮暖纸 + 焦糖陶土橙"
	case "timeline":
		return "米白档案纸 + 琥珀金轴线"
	case "dialogue":
		return "柔和象牙纸 + 双视角靛蓝/赤陶"
	default:
		return "暖纸墨黑 + 陶土橙"
	}
}

func strategyLayoutMetaphor(strategy string) string {
	switch strategy {
	case "contrast":
		return "左右撕纸认知反差"
	case "diagram":
		return "因果节点脉冲流程图"
	case "magazine":
		return "杂志大字网格与留白"
	case "timeline":
		return "历史坐标轴关键拐点"
	case "dialogue":
		return "双视角气泡思辨剧场"
	default:
		return "编辑部视觉图解卡片"
	}
}

func strategyAccentPalette(strategy string) []string {
	switch strategy {
	case "contrast":
		return []string{"#C84B31", "#2D4263", "#D96B27", "#3E6B6B"}
	case "diagram":
		return []string{"#2F6F73", "#D96B27", "#5B6EAD", "#8E6B3E"}
	case "magazine":
		return []string{"#D96B27", "#1F1E1C", "#8A5A44", "#3E6B6B"}
	case "timeline":
		return []string{"#B57A2A", "#3E6B6B", "#C84B31", "#4A5899"}
	case "dialogue":
		return []string{"#3B5B8A", "#C85A32", "#3E6B6B", "#7A5B9A"}
	default:
		return []string{"#D96B27", "#3E6B6B", "#7A5B9A", "#B5842A"}
	}
}

func estimateNarrationSec(text string) float64 {
	n := len([]rune(strings.TrimSpace(text)))
	if n == 0 {
		return 5.0
	}
	// 中文口播约 4.2 字/秒，最低 4.0s，最高 14.0s
	sec := float64(n) / 4.2
	if sec < 4.0 {
		sec = 4.0
	}
	if sec > 14.0 {
		sec = 14.0
	}
	return sec
}

// BuildFallbackVideoDirectorPlan 当未配置 LLM 或模型超时时，生成高质量结构化创意分镜（含每幕 SVG 舞台）。
func BuildFallbackVideoDirectorPlan(
	title, sourceTitle, author, contextText, userPrompt string,
	strategy string,
	durationSec int,
	bilingual bool,
	secondLang string,
) VideoDirectorPlan {
	st := NormalizeVideoStrategy(strategy)
	if st == "auto" {
		st = "diagram"
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = strings.TrimSpace(sourceTitle)
	}
	if cleanTitle == "" {
		cleanTitle = "深度知识精讲"
	}

	points := extractDiagramPoints(userPrompt, contextText, 4)
	if len(points) == 0 {
		points = []string{
			"打破表层直觉，先看清问题真正的结构边界",
			"抓住决定结果的关键因果变量与杠杆点",
			"把抽象认知转化为今天就能执行的小步动作",
		}
	}

	palette := strategyAccentPalette(st)
	var scenes []VideoScene

	// 第 1 幕：熟悉 + 意外开场钩子
	hookTitle := TruncateRunes(cleanTitle, 14)
	hookNarr := fmt.Sprintf("今天用 %d 秒讲透《%s》最容易被忽略的底层逻辑。", durationSec, TruncateRunes(cleanTitle, 14))
	if strings.TrimSpace(author) != "" {
		hookNarr = fmt.Sprintf("%s在《%s》里提出了一个反直觉洞察，今天 %d 秒带你一次看懂。", strings.TrimSpace(author), TruncateRunes(cleanTitle, 12), durationSec)
	}
	scenes = append(scenes, VideoScene{
		ID:             "s1",
		Title:          hookTitle,
		Narration:      hookNarr,
		SubtitleZh:     TruncateRunes(hookNarr, 22),
		SubtitleSecond: fallbackSecondarySub(bilingual, secondLang, "The hidden mechanism behind "+TruncateRunes(cleanTitle, 24)),
		VisualBeat:     "开场视觉焦点切入，大字与主隐喻图形渐现",
		AccentColor:    palette[0],
		EstSec:         6.0,
	})

	// 中间核心洞见幕
	for i, pt := range points {
		if i >= 3 && durationSec <= 35 {
			break
		}
		scTitle := fmt.Sprintf("关键洞见 0%d", i+1)
		switch st {
		case "contrast":
			if i == 0 {
				scTitle = "常见直觉误区"
			} else if i == 1 {
				scTitle = "反直觉的真相"
			} else {
				scTitle = "认知升级杠杆"
			}
		case "timeline":
			scTitle = fmt.Sprintf("演进阶段 0%d", i+1)
		case "dialogue":
			if i%2 == 0 {
				scTitle = "视角 A · 追问"
			} else {
				scTitle = "视角 B · 破局"
			}
		}
		narr := pt
		scenes = append(scenes, VideoScene{
			ID:             fmt.Sprintf("s%d", len(scenes)+1),
			Title:          scTitle,
			Narration:      narr,
			SubtitleZh:     TruncateRunes(narr, 22),
			SubtitleSecond: fallbackSecondarySub(bilingual, secondLang, fmt.Sprintf("Key insight #%d: focus on structural leverage.", i+1)),
			VisualBeat:     fmt.Sprintf("%s核心图解展开", StrategyDisplayName(st)),
			AccentColor:    palette[(i+1)%len(palette)],
			EstSec:         estimateNarrationSec(narr),
		})
	}

	// 结尾行动迁移幕
	closingNarr := fmt.Sprintf("记住这一条：把《%s》的框架带进下一个真实决策里。", TruncateRunes(cleanTitle, 12))
	scenes = append(scenes, VideoScene{
		ID:             fmt.Sprintf("s%d", len(scenes)+1),
		Title:          "一句话带走",
		Narration:      closingNarr,
		SubtitleZh:     TruncateRunes(closingNarr, 22),
		SubtitleSecond: fallbackSecondarySub(bilingual, secondLang, "Apply this mental model to your next decision."),
		VisualBeat:     "收束卡片定格与行动启发金句",
		AccentColor:    palette[len(scenes)%len(palette)],
		EstSec:         6.0,
	})

	// 补齐每幕 SVG 视觉舞台
	for i := range scenes {
		scenes[i].SVG = buildBuiltinSceneSVG(st, i, len(scenes), scenes[i].Title, scenes[i].Narration, scenes[i].AccentColor)
	}

	return VideoDirectorPlan{
		Title:           TruncateRunes(cleanTitle, 18),
		Strategy:        st,
		Archetype:       StrategyDisplayName(st),
		ColorMood:       strategyColorMood(st),
		LayoutMetaphor:  strategyLayoutMetaphor(st),
		VisualDirection: "暖纸质感底板、克制高对比墨黑标题与几何隐喻 SVG 渐进式展开。",
		Scenes:          scenes,
	}
}

func fallbackSecondarySub(bilingual bool, secondLang, enFallback string) string {
	if !bilingual {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(secondLang)) {
	case "ja":
		return "核心のフレームワークを実生活へ応用する。"
	case "ko":
		return "핵심 인사이트를 실제 의사결정에 적용하세요."
	case "fr":
		return "Appliquez ce modèle mental à votre prochaine décision."
	default:
		return enFallback
	}
}

func buildBuiltinSceneSVG(strategy string, idx, total int, title, body, accent string) string {
	if accent == "" {
		accent = "#D96B27"
	}
	lines := wrapRunes(body, 22, 3)
	var textNodes strings.Builder
	for i, ln := range lines {
		fmt.Fprintf(&textNodes,
			`<text x="300" y="%d" text-anchor="middle" font-family="'PingFang SC','Hiragino Sans GB','Microsoft YaHei','Segoe UI',sans-serif" font-size="22" font-weight="500" fill="#3D3A34">%s</text>`+"\n",
			248+i*36, html.EscapeString(ln),
		)
	}

	var motif string
	switch strategy {
	case "contrast":
		motif = fmt.Sprintf(`
  <rect x="64" y="64" width="212" height="118" rx="18" fill="#F2EFE8" stroke="#DDD6C8" stroke-width="1.5"/>
  <text x="170" y="114" text-anchor="middle" font-family="'PingFang SC',sans-serif" font-size="15" fill="#7A7469">常规直觉</text>
  <line x1="120" y1="138" x2="220" y2="138" stroke="#C5BEB0" stroke-width="4" stroke-linecap="round"/>
  <rect x="324" y="64" width="212" height="118" rx="18" fill="%s" fill-opacity="0.12" stroke="%s" stroke-width="2"/>
  <text x="430" y="114" text-anchor="middle" font-family="'PingFang SC',sans-serif" font-size="16" font-weight="700" fill="%s">核心洞见</text>
  <line x1="376" y1="138" x2="484" y2="138" stroke="%s" stroke-width="4" stroke-linecap="round"/>
  <path d="M 284 123 L 316 123" stroke="%s" stroke-width="3" stroke-linecap="round"/>`,
			accent, accent, accent, accent, accent)
	case "timeline":
		var dots strings.Builder
		for k := 0; k < total; k++ {
			cx := 110 + (380 * k / maxInt(1, total-1))
			r := 9
			fill := "#D8D2C5"
			if k == idx {
				r = 15
				fill = accent
			} else if k < idx {
				fill = "#8E877B"
			}
			fmt.Fprintf(&dots, `<circle cx="%d" cy="120" r="%d" fill="%s"/>`, cx, r, fill)
		}
		motif = fmt.Sprintf(`
  <line x1="100" y1="120" x2="500" y2="120" stroke="#DDD6C8" stroke-width="4" stroke-linecap="round"/>
  %s`, dots.String())
	case "dialogue":
		motif = fmt.Sprintf(`
  <rect x="74" y="54" width="240" height="62" rx="20" fill="#FFFFFF" stroke="#DDD6C8" stroke-width="1.5"/>
  <circle cx="106" cy="85" r="12" fill="#3B5B8A" fill-opacity="0.22"/>
  <rect x="130" y="77" width="150" height="14" rx="7" fill="#E6E1D6"/>
  <rect x="286" y="128" width="240" height="62" rx="20" fill="%s" fill-opacity="0.14" stroke="%s" stroke-width="1.8"/>
  <circle cx="494" cy="159" r="12" fill="%s"/>
  <rect x="316" y="151" width="150" height="14" rx="7" fill="%s" fill-opacity="0.45"/>`,
			accent, accent, accent, accent)
	default:
		motif = fmt.Sprintf(`
  <circle cx="170" cy="120" r="42" fill="%s" fill-opacity="0.12" stroke="%s" stroke-width="2"/>
  <circle cx="300" cy="120" r="52" fill="%s" fill-opacity="0.18" stroke="%s" stroke-width="2.5"/>
  <circle cx="430" cy="120" r="42" fill="#3E6B6B" fill-opacity="0.12" stroke="#3E6B6B" stroke-width="2"/>
  <line x1="214" y1="120" x2="246" y2="120" stroke="%s" stroke-width="2.5" stroke-dasharray="5 4"/>
  <line x1="354" y1="120" x2="386" y2="120" stroke="#3E6B6B" stroke-width="2.5" stroke-dasharray="5 4"/>
  <text x="300" y="128" text-anchor="middle" font-family="'SF Pro Display','PingFang SC',sans-serif" font-size="24" font-weight="700" fill="%s">0%d</text>`,
			accent, accent, accent, accent, accent, accent, idx+1)
	}

	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 420" width="600" height="420">
  <rect x="12" y="12" width="576" height="396" rx="28" fill="#FFFDF9" stroke="#E5E0D5" stroke-width="1.5"/>
  %s
  <text x="300" y="212" text-anchor="middle" font-family="'PingFang SC','Hiragino Sans GB',sans-serif" font-size="28" font-weight="700" fill="#1F1E1C">%s</text>
  %s
</svg>`, motif, html.EscapeString(TruncateRunes(title, 16)), textNodes.String())
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// BuildInteractiveStageHTML 生成可离线播放与确定性 seek 的交互式 HTML/SVG 讲解舞台。
func BuildInteractiveStageHTML(
	plan VideoDirectorPlan,
	width, height int,
	totalDuration float64,
	showSubtitles, bilingual bool,
) string {
	if totalDuration <= 0 {
		totalDuration = 30
	}
	planJSON, _ := json.Marshal(plan)
	isPortrait := height > width
	titlePx := 44
	if !isPortrait {
		titlePx = 40
	}

	var sceneBlocks strings.Builder
	for i, sc := range plan.Scenes {
		safeSVG := SanitizeSVG(sc.SVG)
		if !strings.Contains(strings.ToLower(safeSVG), "<svg") {
			safeSVG = buildBuiltinSceneSVG(plan.Strategy, i, len(plan.Scenes), sc.Title, sc.Narration, sc.AccentColor)
		}
		accent := sc.AccentColor
		if accent == "" {
			accent = "#D96B27"
		}
		fmt.Fprintf(&sceneBlocks, `
    <section class="scene" data-index="%d" data-start="%.3f" data-end="%.3f" style="--scene-accent:%s">
      <div class="scene-kicker">SCENE %02d / %02d · %s</div>
      <h1 class="scene-title">%s</h1>
      <div class="scene-visual">%s</div>
    </section>`,
			i, sc.StartSec, sc.EndSec, html.EscapeString(accent),
			i+1, len(plan.Scenes), html.EscapeString(plan.Archetype),
			html.EscapeString(sc.Title),
			safeSVG,
		)
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>%s</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  html, body {
    width: 100%%;
    height: 100%%;
    background: #F4F1EA;
    color: #1F1E1C;
    font-family: 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', 'Segoe UI', 'SF Pro Display', -apple-system, sans-serif;
    overflow: hidden;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  #stage-root {
    position: relative;
    width: %dpx;
    height: %dpx;
    max-width: 100vw;
    max-height: 100vh;
    background: radial-gradient(circle at 18%% 14%%, #FFFDF9 0%%, #F5F1E8 62%%, #EDE7DA 100%%);
    overflow: hidden;
    box-shadow: 0 24px 60px rgba(31, 30, 28, 0.14);
  }
  #progress-track {
    position: absolute; top: 0; left: 0; right: 0; height: 5px;
    background: rgba(31, 30, 28, 0.08); z-index: 30;
  }
  #progress-bar {
    height: 100%%; width: 0%%;
    background: linear-gradient(90deg, #D96B27, #E99B48);
  }
  .scene {
    position: absolute; inset: 0;
    padding: 7%% 7%% 20%% 7%%;
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 22px;
    opacity: 0; pointer-events: none;
    transform: translateY(16px) scale(0.985);
    transition: opacity 0.25s ease, transform 0.35s ease;
  }
  .scene.active {
    opacity: 1; pointer-events: auto;
    transform: translateY(0) scale(1);
  }
  .scene-kicker {
    font-size: 15px; font-weight: 600; letter-spacing: 0.1em;
    color: var(--scene-accent, #D96B27);
    padding: 6px 16px; border-radius: 999px;
    background: rgba(217, 107, 39, 0.10);
  }
  .scene-title {
    font-size: %dpx; line-height: 1.25; font-weight: 700; text-align: center;
    color: #1F1E1C; max-width: 92%%;
  }
  .scene-visual {
    width: 100%%; max-width: 640px; display: flex; justify-content: center;
  }
  .scene-visual svg {
    width: 100%%; height: auto; max-height: 52vh; display: block;
    filter: drop-shadow(0 12px 28px rgba(31, 30, 28, 0.07));
  }
  #sub-hud {
    position: absolute; left: 5%%; right: 5%%; bottom: 8%%;
    z-index: 40; display: flex; justify-content: center; pointer-events: none;
  }
  #sub-pill {
    max-width: 92%%; padding: 14px 24px; border-radius: 16px;
    background: rgba(24, 23, 21, 0.78);
    border: 1px solid rgba(255, 255, 255, 0.14);
    text-align: center;
  }
  #sub-zh { font-size: 26px; font-weight: 600; color: #FAF9F6; line-height: 1.4; }
  #sub-sec { font-size: 17px; color: rgba(245, 243, 238, 0.84); margin-top: 4px; }
  #controls {
    position: absolute; left: 16px; right: 16px; bottom: 14px; z-index: 50;
    display: flex; align-items: center; gap: 10px;
    padding: 8px 14px; border-radius: 12px;
    background: rgba(255, 253, 249, 0.9); border: 1px solid #DFD9CD;
  }
  #controls button {
    border: none; background: #1F1E1C; color: #FAF9F6; border-radius: 8px;
    padding: 5px 12px; font-size: 13px; cursor: pointer;
  }
  #controls input[type=range] { flex: 1; accent-color: #D96B27; }
  #time-label { font-size: 12px; color: #5F5B54; min-width: 72px; text-align: right; }
  body.capture-mode #controls { display: none !important; }
</style>
</head>
<body>
  <div id="stage-root">
    <div id="progress-track"><div id="progress-bar"></div></div>
    %s
    <div id="sub-hud" style="display:%s">
      <div id="sub-pill">
        <div id="sub-zh"></div>
        <div id="sub-sec"></div>
      </div>
    </div>
    <div id="controls">
      <button id="play-btn" type="button">播放</button>
      <input id="scrub" type="range" min="0" max="%.3f" step="0.05" value="0" />
      <span id="time-label">0.0s / %.1fs</span>
    </div>
  </div>
<script>
(function() {
  const PLAN = %s;
  const TOTAL = %.4f;
  const SHOW_SUBS = %t;
  const BILINGUAL = %t;
  const scenes = Array.from(document.querySelectorAll('.scene'));
  const bar = document.getElementById('progress-bar');
  const subHud = document.getElementById('sub-hud');
  const subZh = document.getElementById('sub-zh');
  const subSec = document.getElementById('sub-sec');
  const scrub = document.getElementById('scrub');
  const timeLabel = document.getElementById('time-label');
  const playBtn = document.getElementById('play-btn');

  if (location.search.includes('capture=1')) {
    document.body.classList.add('capture-mode');
  }

  let curT = 0;
  let playing = false;
  let lastTs = 0;

  function seek(t) {
    curT = Math.max(0, Math.min(TOTAL, Number(t) || 0));
    if (bar && TOTAL > 0) bar.style.width = ((curT / TOTAL) * 100).toFixed(2) + '%%';
    if (scrub) scrub.value = String(curT);
    if (timeLabel) timeLabel.textContent = curT.toFixed(1) + 's / ' + TOTAL.toFixed(1) + 's';

    let activeIdx = 0;
    const list = PLAN.scenes || [];
    for (let i = 0; i < list.length; i++) {
      if (curT >= list[i].startSec && curT <= list[i].endSec + 0.05) {
        activeIdx = i;
        break;
      }
    }
    scenes.forEach((el, i) => {
      if (i === activeIdx) el.classList.add('active');
      else el.classList.remove('active');
    });
    const sc = list[activeIdx];
    if (SHOW_SUBS && sc && subHud) {
      const zh = (sc.subtitleZh || sc.narration || '').trim();
      const sec = BILINGUAL ? (sc.subtitleSecond || '').trim() : '';
      subZh.textContent = zh;
      subSec.textContent = sec;
      subSec.style.display = sec ? 'block' : 'none';
      subHud.style.display = (zh || sec) ? 'flex' : 'none';
    }
  }

  window.__sipVideoSeek = seek;
  seek(0);

  function tick(ts) {
    if (!playing) return;
    if (!lastTs) lastTs = ts;
    const dt = (ts - lastTs) / 1000;
    lastTs = ts;
    if (curT + dt >= TOTAL) {
      seek(TOTAL);
      playing = false;
      playBtn.textContent = '重播';
      return;
    }
    seek(curT + dt);
    requestAnimationFrame(tick);
  }

  if (playBtn) {
    playBtn.addEventListener('click', () => {
      if (playing) {
        playing = false;
        playBtn.textContent = '播放';
      } else {
        if (curT >= TOTAL - 0.05) seek(0);
        playing = true;
        lastTs = 0;
        playBtn.textContent = '暂停';
        requestAnimationFrame(tick);
      }
    });
  }
  if (scrub) {
    scrub.addEventListener('input', () => {
      playing = false;
      if (playBtn) playBtn.textContent = '播放';
      seek(Number(scrub.value));
    });
  }
})();
</script>
</body>
</html>`,
		html.EscapeString(plan.Title),
		width, height,
		titlePx,
		sceneBlocks.String(),
		boolDisplay(showSubtitles),
		totalDuration, totalDuration,
		string(planJSON),
		totalDuration,
		showSubtitles,
		bilingual,
	)
}

func boolDisplay(v bool) string {
	if v {
		return "flex"
	}
	return "none"
}

// BuildSceneFrameHTML 生成单幕高清静态帧 HTML（供 Chrome Headless 按精确 width×height 截帧）。
func BuildSceneFrameHTML(
	plan VideoDirectorPlan,
	sceneIdx int,
	width, height int,
	showSubtitles, bilingual bool,
) string {
	if sceneIdx < 0 || sceneIdx >= len(plan.Scenes) {
		sceneIdx = 0
	}
	sc := plan.Scenes[sceneIdx]
	safeSVG := SanitizeSVG(sc.SVG)
	if !strings.Contains(strings.ToLower(safeSVG), "<svg") {
		safeSVG = buildBuiltinSceneSVG(plan.Strategy, sceneIdx, len(plan.Scenes), sc.Title, sc.Narration, sc.AccentColor)
	}
	accent := sc.AccentColor
	if accent == "" {
		accent = "#D96B27"
	}
	progressPct := float64(sceneIdx+1) / float64(maxInt(1, len(plan.Scenes))) * 100
	subZh := strings.TrimSpace(sc.SubtitleZh)
	if subZh == "" {
		subZh = TruncateRunes(sc.Narration, 22)
	}
	subSec := ""
	if bilingual {
		subSec = strings.TrimSpace(sc.SubtitleSecond)
	}
	subHTML := ""
	if showSubtitles && (subZh != "" || subSec != "") {
		secLine := ""
		if subSec != "" {
			secLine = fmt.Sprintf(`<div class="sub-sec">%s</div>`, html.EscapeString(subSec))
		}
		subHTML = fmt.Sprintf(`<div class="sub-hud"><div class="sub-pill"><div class="sub-zh">%s</div>%s</div></div>`,
			html.EscapeString(subZh), secLine)
	}

	titlePx := 48
	if width > height {
		titlePx = 42
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  html, body {
    width: %dpx; height: %dpx; overflow: hidden;
    background: radial-gradient(circle at 18%% 14%%, #FFFDF9 0%%, #F5F1E8 62%%, #EDE7DA 100%%);
    color: #1F1E1C;
    font-family: 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', 'Segoe UI', 'SF Pro Display', sans-serif;
    -webkit-font-smoothing: antialiased;
  }
  .progress-track { position: fixed; top: 0; left: 0; width: 100%%; height: 6px; background: rgba(31,30,28,0.08); }
  .progress-bar { height: 100%%; width: %.1f%%; background: linear-gradient(90deg, #D96B27, #E99B48); }
  .wrap {
    width: 100%%; height: 100%%;
    padding: 8%% 7%% 20%% 7%%;
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 26px;
  }
  .kicker {
    font-size: 16px; font-weight: 700; letter-spacing: 0.1em; color: %s;
    padding: 7px 18px; border-radius: 999px; background: rgba(217, 107, 39, 0.11);
  }
  .title { font-size: %dpx; font-weight: 700; text-align: center; line-height: 1.25; color: #1F1E1C; }
  .visual { width: 92%%; max-width: 660px; }
  .visual svg { width: 100%%; height: auto; display: block; }
  .sub-hud { position: fixed; left: 5%%; right: 5%%; bottom: 7%%; display: flex; justify-content: center; }
  .sub-pill { max-width: 92%%; padding: 14px 26px; border-radius: 16px; background: rgba(24,23,21,0.78); text-align: center; }
  .sub-zh { font-size: 28px; font-weight: 600; color: #FAF9F6; line-height: 1.38; }
  .sub-sec { font-size: 18px; color: rgba(245,243,238,0.86); margin-top: 4px; }
  .brand { position: fixed; right: 28px; top: 22px; font-size: 14px; color: #8B857B; }
</style>
</head>
<body>
  <div class="progress-track"><div class="progress-bar"></div></div>
  <div class="brand">细品得到 · AI 讲解</div>
  <div class="wrap">
    <div class="kicker">SCENE %02d / %02d · %s</div>
    <div class="title">%s</div>
    <div class="visual">%s</div>
  </div>
  %s
</body>
</html>`,
		width, height,
		progressPct,
		html.EscapeString(accent),
		titlePx,
		sceneIdx+1, len(plan.Scenes), html.EscapeString(plan.Archetype),
		html.EscapeString(sc.Title),
		safeSVG,
		subHTML,
	)
}

// NewStyleRecord 构造用于写入最近 5 条历史的风格记录。
func NewStyleRecord(jobID string, plan VideoDirectorPlan) VideoStyleRecord {
	return VideoStyleRecord{
		ID:             jobID,
		Title:          plan.Title,
		Strategy:       NormalizeVideoStrategy(plan.Strategy),
		Archetype:      plan.Archetype,
		ColorMood:      plan.ColorMood,
		LayoutMetaphor: plan.LayoutMetaphor,
		CreatedAt:      time.Now().Unix(),
	}
}

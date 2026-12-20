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
	ModelProvider      string `json:"modelProvider"`               // "follow_chat" 或任意 providerId / "cli-*"
	Model              string `json:"model"`                       // 可选模型覆盖
	AspectRatio        string `json:"aspectRatio"`                 // "9:16" | "3:4" | "16:9" | "1:1"
	DurationSec        int    `json:"durationSec"`                 // 30 | 45 | 75
	Resolution         string `json:"resolution"`                  // "720p" | "1080p"
	FPS                int    `json:"fps"`                         // 24 | 30
	EnableTTS          bool   `json:"enableTts"`                   // 默认 true
	ShowSubtitles      bool   `json:"showSubtitles"`               // 默认 true
	BilingualSubtitles bool   `json:"bilingualSubtitles"`          // 默认 false
	SecondLang         string `json:"secondLang"`                  // "en" | "ja" | "ko" | "fr"
	TTSVoice           string `json:"ttsVoice"`                    // 默认 "system"
	Strategy           string `json:"strategy"`                    // "auto" | "contrast" | "diagram" | "magazine" | "timeline" | "dialogue"
	StyleID            string `json:"styleId,omitempty"`           // "auto" | 12 套视觉风格 ID | 兼容旧策略 ID
	CustomStylePrompt  string `json:"customStylePrompt,omitempty"` // 可编辑自定义风格提示词
	BGM                string `json:"bgm,omitempty"`               // "none" | "warm_pad" | "paper_pulse" | "calm_piano" | "ambient_air"
}

// VideoStyleRecord 最近生成视频的创意策略记录（用于自动规避最近 5 条重复套路）。
type VideoStyleRecord struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Strategy       string `json:"strategy"`
	StyleID        string `json:"styleId,omitempty"`
	Archetype      string `json:"archetype"`
	ColorMood      string `json:"colorMood"`
	LayoutMetaphor string `json:"layoutMetaphor"`
	CreatedAt      int64  `json:"createdAt"`
}

// VideoStylePreset 定义一套原创视觉风格预设（含可编辑导演提示词与舞台配色令牌）。
type VideoStylePreset struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Label           string   `json:"label"`
	Summary         string   `json:"summary"`
	Tagline         string   `json:"tagline,omitempty"`
	Desc            string   `json:"desc"`
	Description     string   `json:"description,omitempty"`
	Prompt          string   `json:"prompt"`
	DefaultPrompt   string   `json:"defaultPrompt,omitempty"`
	Category        string   `json:"category"`
	DefaultStrategy string   `json:"defaultStrategy"`
	Palette         []string `json:"palette"`
	BgCSS           string   `json:"bgCss"`
	OuterBg         string   `json:"outerBg"`
	InkColor        string   `json:"inkColor"`
	MutedColor      string   `json:"mutedColor"`
	CardBg          string   `json:"cardBg"`
	CardBorder      string   `json:"cardBorder"`
	DarkTheme       bool     `json:"darkTheme"`
	ColorMood       string   `json:"colorMood"`
	LayoutMetaphor  string   `json:"layoutMetaphor"`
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
	Title             string       `json:"title"`
	Strategy          string       `json:"strategy"`
	StyleID           string       `json:"styleId,omitempty"`
	StyleName         string       `json:"styleName,omitempty"`
	CustomStylePrompt string       `json:"customStylePrompt,omitempty"`
	Archetype         string       `json:"archetype"`
	ColorMood         string       `json:"colorMood"`
	LayoutMetaphor    string       `json:"layoutMetaphor"`
	VisualDirection   string       `json:"visualDirection"`
	Scenes            []VideoScene `json:"scenes"`
}

// VideoStrategies 全部可选的具名创意叙事策略（不含 auto）。
var VideoStrategies = []string{"contrast", "diagram", "magazine", "timeline", "dialogue"}

var builtinVideoStylePresets = []VideoStylePreset{
	{
		ID:              "clay_stage",
		Name:            "黏土片场",
		Label:           "黏土片场",
		Summary:         "贴近主角 · 手作微缩",
		Desc:            "与黏土主角平视，在有纵深的微缩布景里靠材质受力与阴影讲清因果。",
		Prompt:          "黏土片场｜把机位放到哑光黏土主角视线高度，用暖色侧主光、冷色暗部与牢固接触阴影呈现手作指纹与体积重量；多幕共享同一微缩布景，用推压、形变与留痕演出核心转变，数字简短落在实物旁。",
		Category:        "physical",
		DefaultStrategy: "contrast",
		Palette:         []string{"#D1603D", "#5B8266", "#D49A3A", "#4B6478"},
		BgCSS:           "radial-gradient(circle at 22% 16%, #FFF8EE 0%, #F4E9D8 64%, #E6D5BE 100%)",
		OuterBg:         "#EFE5D6",
		InkColor:        "#2A211B",
		MutedColor:      "#705D4F",
		CardBg:          "#FFFBF4",
		CardBorder:      "#DFCBB2",
		DarkTheme:       false,
		ColorMood:       "暖陶黏土 + 鼠尾草绿 + 柔和接触阴影",
		LayoutMetaphor:  "微缩手作桌面片场",
	},
	{
		ID:              "cutaway",
		Name:            "透明剖面",
		Label:           "透明剖面",
		Summary:         "打开外壳 · 观察内层",
		Desc:            "沿关键机制剖开半透明外壳，用层次与内部运动揭示看不见的结构。",
		Prompt:          "透明剖面｜先以完整外壳建立直觉尺度，再沿变化发生处切开半透明剖面，保留切边高光与内层投影；深处核心部件保持实色清晰轮廓，通过分层拉开与复位展示系统因果关系。",
		Category:        "editorial",
		DefaultStrategy: "diagram",
		Palette:         []string{"#1F5E8C", "#2E9CCA", "#D96B27", "#3A7D6C"},
		BgCSS:           "radial-gradient(circle at 18% 15%, #F7FBFE 0%, #EAF2F7 64%, #DCE8F0 100%)",
		OuterBg:         "#E5EEF4",
		InkColor:        "#172633",
		MutedColor:      "#536A7B",
		CardBg:          "#FFFFFF",
		CardBorder:      "#C3D8E6",
		DarkTheme:       false,
		ColorMood:       "剖面青蓝 + 冰白透层 + 焦橙重点",
		LayoutMetaphor:  "透视分层剖面结构",
	},
	{
		ID:              "felt_stopmotion",
		Name:            "毛毡定格",
		Label:           "毛毡定格",
		Summary:         "纤维成形 · 牵线聚散",
		Desc:            "以针毡羊毛与细线搭建可触微缩空间，用牵线、打结与聚散演活抽象概念。",
		Prompt:          "毛毡定格｜用针毡羊毛搭起温暖可触的微缩世界，低侧光照出绒毛与缝线质感；将抽象转变拍成线头牵动、纤维绷紧或重新毡合的逐格动作，用色块反差与缝线路径引导视线。",
		Category:        "physical",
		DefaultStrategy: "timeline",
		Palette:         []string{"#B84A62", "#CF8E34", "#3E7C78", "#5A5F8C"},
		BgCSS:           "radial-gradient(circle at 20% 15%, #FFFBF3 0%, #F6ECDD 62%, #EADAC4 100%)",
		OuterBg:         "#EFE5D5",
		InkColor:        "#2B2320",
		MutedColor:      "#75645C",
		CardBg:          "#FFFDF8",
		CardBorder:      "#DCC8B0",
		DarkTheme:       false,
		ColorMood:       "羊毛暖白 + 莓红绒线 + 姜黄毡块",
		LayoutMetaphor:  "针毡纤维牵线聚散",
	},
	{
		ID:              "ink_scroll",
		Name:            "水墨长卷",
		Label:           "水墨长卷",
		Summary:         "宣纸移步 · 留白朱砂",
		Desc:            "在一幅宣纸长卷里移步换景，以浓淡焦墨分远近，仅给关键转折一笔朱砂。",
		Prompt:          "水墨长卷｜在宣纸长卷中移步换景，以干湿浓淡与飞白笔势勾勒原文核心意象；淡墨分远近，焦墨立主干，留白交代呼吸与时间，全片仅在最关键转折处点上一笔朱砂红。",
		Category:        "artistic",
		DefaultStrategy: "timeline",
		Palette:         []string{"#B83B2A", "#2C2B28", "#5D6966", "#8A6D3B"},
		BgCSS:           "radial-gradient(circle at 24% 18%, #FAF7F0 0%, #F1ECE0 66%, #E5DEC9 100%)",
		OuterBg:         "#EAE3D2",
		InkColor:        "#1C1B18",
		MutedColor:      "#68635A",
		CardBg:          "#FBF9F3",
		CardBorder:      "#D8D0BE",
		DarkTheme:       false,
		ColorMood:       "宣纸素白 + 焦墨松烟 + 朱砂点睛",
		LayoutMetaphor:  "移步换景宣纸手卷",
	},
	{
		ID:              "vox_dossier",
		Name:            "调查图解",
		Label:           "调查图解",
		Summary:         "暖纸画报 · 动态图表",
		Desc:            "新闻调查画报质感，声画咬合的数据对比条、聚光灯标注与冷峻证据链。",
		Prompt:          "调查图解｜采用暖新闻纸纹理与杂志编辑部网格，围绕核心问题层层拆解证据链；结合高对比荧光黄/朱红重点标注、动态柱状/趋势图与档案剪报卡片，节奏明快、论点直击要害。",
		Category:        "editorial",
		DefaultStrategy: "diagram",
		Palette:         []string{"#D6452D", "#D99B00", "#1E3A5F", "#2D6A4F"},
		BgCSS:           "radial-gradient(circle at 16% 14%, #FAF6EC 0%, #F1EBD9 66%, #E6DEC8 100%)",
		OuterBg:         "#EBE3D0",
		InkColor:        "#181715",
		MutedColor:      "#5B564D",
		CardBg:          "#FFFDF7",
		CardBorder:      "#D3C9B4",
		DarkTheme:       false,
		ColorMood:       "新闻暖纸 + 铅字墨黑 + 标记黄/朱红",
		LayoutMetaphor:  "视觉调查档案剪报",
	},
	{
		ID:              "hand_drawn",
		Name:            "逐格手绘",
		Label:           "逐格手绘",
		Summary:         "手绘表情 · 姿势变化",
		Desc:            "赛璐璐原创手绘短片感，干净墨线、平涂色块与鲜明动作反差讲完一个小故事。",
		Prompt:          "逐格手绘｜画一部原创赛璐璐动画短片：用干净手绘轮廓、明快平涂色块与两档阴影，把原文核心矛盾演成有蓄势、出力与反转的小戏；用清晰手绘简图与关键姿势替代枯燥文字罗列。",
		Category:        "artistic",
		DefaultStrategy: "dialogue",
		Palette:         []string{"#E06A4B", "#336699", "#E2A83B", "#4C8B64"},
		BgCSS:           "radial-gradient(circle at 20% 12%, #FFFDF8 0%, #F9F4E8 64%, #EFE6D4 100%)",
		OuterBg:         "#F2EBDC",
		InkColor:        "#23211E",
		MutedColor:      "#6A645B",
		CardBg:          "#FFFFFF",
		CardBorder:      "#CFC6B4",
		DarkTheme:       false,
		ColorMood:       "画纸象牙白 + 钢笔炭黑 + 钴蓝/珊瑚橙",
		LayoutMetaphor:  "手绘分镜小剧场",
	},
	{
		ID:              "micro_mechanism",
		Name:            "微缩机关",
		Label:           "微缩机关",
		Summary:         "部件传动 · 接力因果",
		Desc:            "如真实运转的黄铜与胡桃木桌面机械，用齿轮连杆的受阻与释放演活系统因果。",
		Prompt:          "微缩机关｜把原文最关键的因果链做成一座可运转的桌面机械装置，运用拉丝黄铜、深色胡桃木与精致刻度表现输入、约束、延迟与杠杆输出；只保留参与传动的零件，清晰对照变量变化前后的结果。",
		Category:        "physical",
		DefaultStrategy: "diagram",
		Palette:         []string{"#D4A359", "#C46D45", "#6BA3A8", "#9BB073"},
		BgCSS:           "radial-gradient(circle at 24% 18%, #2B2E35 0%, #1F2127 62%, #15171B 100%)",
		OuterBg:         "#14161A",
		InkColor:        "#F4EFE6",
		MutedColor:      "#AFA89C",
		CardBg:          "#252830",
		CardBorder:      "#45423B",
		DarkTheme:       true,
		ColorMood:       "深碳工作台 + 拉丝黄铜 + 暖铜光斑",
		LayoutMetaphor:  "精密齿轮连杆传动",
	},
	{
		ID:              "shadow_puppet",
		Name:            "彩绘皮影",
		Label:           "彩绘皮影",
		Summary:         "镂空剪影 · 灯影因果",
		Desc:            "暖灯映照绢幕上的镂空彩皮剪影，借关节牵动与影大影小演绎对立与和解。",
		Prompt:          "彩绘皮影｜把原文里的核心角色或力量化作原创镂空彩皮剪影，置入暖灯透亮的绢幕之上；透色薄皮叠合变深，借推拉、阻挡与让路的剪影动作演出冲突与因果，重点数据落在幕面明净处。",
		Category:        "artistic",
		DefaultStrategy: "dialogue",
		Palette:         []string{"#F2C96B", "#D6453A", "#44A886", "#E08B3C"},
		BgCSS:           "radial-gradient(circle at 50% 34%, #573B24 0%, #372418 58%, #21150E 100%)",
		OuterBg:         "#1D130D",
		InkColor:        "#FDF4E3",
		MutedColor:      "#D2BA9A",
		CardBg:          "#312117",
		CardBorder:      "#6D4D33",
		DarkTheme:       true,
		ColorMood:       "暖灯绢幕琥珀 + 镂空朱红 + 翠绿剪影",
		LayoutMetaphor:  "透光绢幕皮影戏台",
	},
	{
		ID:              "sand_backlight",
		Name:            "背光沙画",
		Label:           "背光沙画",
		Summary:         "推沙成形 · 擦亮留痕",
		Desc:            "下方透光的琥珀沙台，细沙厚处成影、薄处透暖光，上一幕余痕自然长成下一幕。",
		Prompt:          "背光沙画｜在下方透光的暖琥珀沙台上讲故事：细沙堆积变深，指腹推开处透出明亮暖光；让每一幕图形由上一幕的沙痕推抹演变而来，以留白光斑凸显记忆与历史脉络。",
		Category:        "artistic",
		DefaultStrategy: "timeline",
		Palette:         []string{"#F4C97A", "#E39B45", "#C97538", "#D9D0B8"},
		BgCSS:           "radial-gradient(circle at 50% 44%, #6A4B23 0%, #3D2A14 58%, #1E1409 100%)",
		OuterBg:         "#1A1209",
		InkColor:        "#FDF2DC",
		MutedColor:      "#D8BE94",
		CardBg:          "#332312",
		CardBorder:      "#7A5A2F",
		DarkTheme:       true,
		ColorMood:       "透光沙台琥珀金 + 深褐沙影",
		LayoutMetaphor:  "推沙留痕透光台面",
	},
	{
		ID:              "studio_light",
		Name:            "棚拍光影",
		Label:           "棚拍光影",
		Summary:         "静物表演 · 明暗揭示",
		Desc:            "克制高级的深色棚拍静物感，一束精准侧逆光掠过轮廓，靠明暗层次揭示洞察。",
		Prompt:          "棚拍光影｜以极简工业静物短片美学打造舞台：深曜石空间中用一束受控侧逆光勾勒几何主体边缘，明暗层次克制而有张力；核心数据与洞见如聚光灯下定格的展品般清晰呈现。",
		Category:        "cinematic",
		DefaultStrategy: "contrast",
		Palette:         []string{"#C9A462", "#E5E2DC", "#6D8EA0", "#C8644B"},
		BgCSS:           "radial-gradient(circle at 26% 18%, #282B32 0%, #17191E 58%, #0E1014 100%)",
		OuterBg:         "#0D0E12",
		InkColor:        "#F5F3EE",
		MutedColor:      "#A6A8B1",
		CardBg:          "#1D2027",
		CardBorder:      "#363A45",
		DarkTheme:       true,
		ColorMood:       "曜石暗棚 + 轮廓柔光 + 香槟金点缀",
		LayoutMetaphor:  "侧逆光静物展台",
	},
	{
		ID:              "pixel_roam",
		Name:            "像素漫游",
		Label:           "像素漫游",
		Summary:         "横向跟拍 · 像素场景",
		Desc:            "明快有序的原创像素关卡世界，用阶梯色块、路径推进与回弹节点讲透机制。",
		Prompt:          "像素漫游｜将原文机制构建成一片可横向漫游的原创像素世界：使用少数明快色块与像素阶梯阴影塑造纵深，用关卡过关、路径分岔与状态变化解释原因，避免杂乱游戏血条与冗余菜单。",
		Category:        "artistic",
		DefaultStrategy: "timeline",
		Palette:         []string{"#4CC9F0", "#F9C74F", "#F95F62", "#43AA8B"},
		BgCSS:           "linear-gradient(180deg, #1E2749 0%, #273469 62%, #1B2440 100%)",
		OuterBg:         "#151B32",
		InkColor:        "#F8FAFC",
		MutedColor:      "#B5C2E0",
		CardBg:          "#232D54",
		CardBorder:      "#495C9E",
		DarkTheme:       true,
		ColorMood:       "复古靛蓝夜空 + 像素天青/琥珀黄",
		LayoutMetaphor:  "横向像素关卡漫游",
	},
	{
		ID:              "paper_editorial",
		Name:            "纸面精编",
		Label:           "纸面精编",
		Summary:         "暖纸排版 · 出版美学",
		Desc:            "棉纸质感与瑞士网格排版，大字呼吸感、双色套印几何隐喻与克制留白。",
		Prompt:          "纸面精编｜回归出版级纸面精编美学：温暖棉纸底板、高对比墨黑标题、克制陶土橙与松林青双色套印；善用大方留白、细线分栏与极简几何隐喻，让观众一眼抓牢核心框架。",
		Category:        "editorial",
		DefaultStrategy: "magazine",
		Palette:         []string{"#D96B27", "#3E6B6B", "#8A5A44", "#2D4263"},
		BgCSS:           "radial-gradient(circle at 18% 14%, #FFFDF9 0%, #F5F1E8 62%, #EDE7DA 100%)",
		OuterBg:         "#F4F1EA",
		InkColor:        "#1F1E1C",
		MutedColor:      "#68635B",
		CardBg:          "#FFFDF9",
		CardBorder:      "#E5E0D5",
		DarkTheme:       false,
		ColorMood:       "温润棉纸 + 出版墨黑 + 陶土橙/松林青",
		LayoutMetaphor:  "瑞士网格编辑部画页",
	},
}

func hydrateStylePresetAliases(p VideoStylePreset) VideoStylePreset {
	if len(p.Palette) > 0 {
		pal := make([]string, len(p.Palette))
		copy(pal, p.Palette)
		p.Palette = pal
	}
	if p.Tagline == "" {
		p.Tagline = p.Summary
	}
	if p.Description == "" {
		p.Description = p.Desc
	}
	if p.DefaultPrompt == "" {
		p.DefaultPrompt = p.Prompt
	}
	return p
}

// VideoStylePresets 返回 12 套原创视觉风格预设（返回深拷贝避免外部篡改）。
func VideoStylePresets() []VideoStylePreset {
	out := make([]VideoStylePreset, len(builtinVideoStylePresets))
	for i, p := range builtinVideoStylePresets {
		out[i] = hydrateStylePresetAliases(p)
	}
	return out
}

// LookupVideoStylePreset 按 ID 查找 12 套视觉风格预设之一。
func LookupVideoStylePreset(id string) (VideoStylePreset, bool) {
	norm := strings.ToLower(strings.TrimSpace(id))
	for _, p := range builtinVideoStylePresets {
		if p.ID == norm {
			return hydrateStylePresetAliases(p), true
		}
	}
	return VideoStylePreset{}, false
}

// NormalizeVideoStyleID 规范化视觉风格 ID，兼容 "auto"、12 套新风格与 5 套旧策略 ID。
func NormalizeVideoStyleID(raw string) string {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "" || norm == "auto" {
		return "auto"
	}
	if _, ok := LookupVideoStylePreset(norm); ok {
		return norm
	}
	switch norm {
	case "contrast", "diagram", "magazine", "timeline", "dialogue":
		return norm
	default:
		return "auto"
	}
}

// StyleDisplayName 返回风格或旧策略的中文展示名。
func StyleDisplayName(styleID string) string {
	if p, ok := LookupVideoStylePreset(styleID); ok {
		return p.Name
	}
	return StrategyDisplayName(styleID)
}

// PickDistinctStyle 在 auto 模式下挑选与最近历史不同的视觉风格；显式指定时直接尊重。
func PickDistinctStyle(requested string, recent []VideoStyleRecord) string {
	norm := NormalizeVideoStyleID(requested)
	if norm != "auto" {
		return norm
	}
	limit := len(recent)
	if limit > 5 {
		limit = 5
	}
	used := make(map[string]int)
	for i, rec := range recent[:limit] {
		sid := NormalizeVideoStyleID(rec.StyleID)
		if sid == "auto" {
			continue
		}
		if _, exists := used[sid]; !exists {
			used[sid] = i
		}
	}
	for _, p := range builtinVideoStylePresets {
		if _, exists := used[p.ID]; !exists {
			return p.ID
		}
	}
	best := builtinVideoStylePresets[0].ID
	bestIdx := used[best]
	for _, p := range builtinVideoStylePresets[1:] {
		if used[p.ID] > bestIdx {
			best = p.ID
			bestIdx = used[p.ID]
		}
	}
	return best
}

// ResolveVideoStyleTheme 将 styleID + strategy 解析为完整的视觉主题令牌（用于渲染 SVG/HTML 舞台）。
func ResolveVideoStyleTheme(styleID, strategy string) VideoStylePreset {
	if p, ok := LookupVideoStylePreset(styleID); ok {
		return p
	}
	// 兼容旧策略 ID -> 映射到气质最贴合的预设
	st := NormalizeVideoStrategy(styleID)
	if st == "auto" {
		st = NormalizeVideoStrategy(strategy)
	}
	switch st {
	case "contrast":
		p, _ := LookupVideoStylePreset("clay_stage")
		return p
	case "diagram":
		p, _ := LookupVideoStylePreset("vox_dossier")
		return p
	case "timeline":
		p, _ := LookupVideoStylePreset("ink_scroll")
		return p
	case "dialogue":
		p, _ := LookupVideoStylePreset("hand_drawn")
		return p
	default:
		p, _ := LookupVideoStylePreset("paper_editorial")
		return p
	}
}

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
		StyleID:            "auto",
		CustomStylePrompt:  "",
		BGM:                VideoBGMNone,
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
	cfg.StyleID = NormalizeVideoStyleID(cfg.StyleID)
	cfg.CustomStylePrompt = strings.TrimSpace(cfg.CustomStylePrompt)
	cfg.BGM = NormalizeVideoBGM(cfg.BGM)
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
	return BuildVideoDirectorPromptsWithStyle(
		targetKind, aspectRatio, durationSec, bilingual, secondLang,
		chosenStrategy, "", "", userPrompt, recent,
	)
}

// BuildVideoDirectorPromptsWithStyle 构造支持 12 套原创视觉风格与可编辑自定义风格提示词的导演提示词。
func BuildVideoDirectorPromptsWithStyle(
	targetKind string,
	aspectRatio string,
	durationSec int,
	bilingual bool,
	secondLang string,
	chosenStrategy string,
	styleID string,
	customStylePrompt string,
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
			lines = append(lines, fmt.Sprintf("- 《%s》：策略=%s | 风格=%s | 原型=%s | 色调=%s | 隐喻=%s",
				r.Title, StrategyDisplayName(r.Strategy), StyleDisplayName(r.StyleID), r.Archetype, r.ColorMood, r.LayoutMetaphor))
		}
		avoidBlock = "最近 5 条已用过的创意套路（本次必须刻意避开相同的配色情绪与构图隐喻）：\n" + strings.Join(lines, "\n")
	}

	bilingualRule := `subtitleZh 为简练有力的中文单句字幕（≤22字），subtitleSecond 留空字符串 ""。`
	if bilingual {
		bilingualRule = fmt.Sprintf(`subtitleZh 为简练有力的中文单句字幕（≤22字），subtitleSecond 为地道自然的 %s 翻译字幕。`, secondLangName(secondLang))
	}

	styleBlock := ""
	if preset, ok := LookupVideoStylePreset(styleID); ok {
		styleBlock = fmt.Sprintf("\n本次指定视觉风格：【%s（%s）】。\n风格导演指引：%s\n", preset.Name, preset.ID, preset.Prompt)
	}
	if custom := strings.TrimSpace(customStylePrompt); custom != "" {
		styleBlock += fmt.Sprintf("用户自定义风格提示词（最高优先级，请忠实体现其视觉质感与镜头语言）：%s\n", custom)
	}

	systemPrompt = fmt.Sprintf(`你是顶级的知识类短视频总导演与动态视觉设计师（融合 3Blue1Brown 的清晰洞见、Vox 的叙事张力与出版级纸感排版美学）。
你的核心铁律是「熟悉 + 意外 = 惊喜」：禁止千篇一律的「标题页+要点123+总结页」PPT 套路！

本次指定叙事策略：【%s（%s）】。%s
要求：
1. 全片目标时长约 %d 秒，划分为 %s 幕节奏紧凑的分镜。
2. 每幕 narration 是口语化、有呼吸感、像聪明朋友聊天一样的中文旁白（18-42字）；%s
3. 为每一幕输出一段干净的、自包含的 SVG 概念图解片段（svg 字段，viewBox="0 0 600 420"，禁止 <script>/on* 事件/外链图片，使用几何图形、连线、数据对比条与简短中文标签表达该幕视觉隐喻）。
4. 仅输出纯 JSON 对象（不要任何多余说明），字段严格为：
{
  "title": "吸睛但不标题党的视频标题（<=18字）",
  "strategy": "%s",
  "styleId": "%s",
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
}`, StrategyDisplayName(chosenStrategy), chosenStrategy, styleBlock, durationSec, sceneRange, bilingualRule, chosenStrategy, NormalizeVideoStyleID(styleID))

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
	return BuildFallbackVideoDirectorPlanWithStyle(
		title, sourceTitle, author, contextText, userPrompt,
		strategy, "", "", durationSec, bilingual, secondLang,
	)
}

// BuildFallbackVideoDirectorPlanWithStyle 按指定视觉风格（12 套预设 + 可编辑自定义风格词）生成高质量结构化分镜。
func BuildFallbackVideoDirectorPlanWithStyle(
	title, sourceTitle, author, contextText, userPrompt string,
	strategy string,
	styleID string,
	customStylePrompt string,
	durationSec int,
	bilingual bool,
	secondLang string,
) VideoDirectorPlan {
	st := NormalizeVideoStrategy(strategy)
	theme := ResolveVideoStyleTheme(styleID, st)
	if st == "auto" {
		if theme.DefaultStrategy != "" {
			st = theme.DefaultStrategy
		} else {
			st = "diagram"
		}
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

	palette := theme.Palette
	if len(palette) == 0 {
		palette = strategyAccentPalette(st)
	}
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
		VisualBeat:     fmt.Sprintf("%s开场焦点切入，大字与主隐喻图形渐现", theme.Name),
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
			VisualBeat:     fmt.Sprintf("%s核心图解展开", theme.Name),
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

	// 补齐每幕风格化 SVG 视觉舞台
	for i := range scenes {
		scenes[i].SVG = buildStyledSceneSVG(theme, st, i, len(scenes), scenes[i].Title, scenes[i].Narration, scenes[i].AccentColor, "")
	}

	visualDir := theme.Prompt
	if custom := strings.TrimSpace(customStylePrompt); custom != "" {
		visualDir = TruncateRunes(custom, 120)
	} else if visualDir == "" {
		visualDir = "暖纸质感底板、克制高对比墨黑标题与几何隐喻 SVG 渐进式展开。"
	}

	resolvedStyleID := NormalizeVideoStyleID(styleID)
	if resolvedStyleID == "auto" {
		resolvedStyleID = theme.ID
	}

	return VideoDirectorPlan{
		Title:             TruncateRunes(cleanTitle, 18),
		Strategy:          st,
		StyleID:           resolvedStyleID,
		StyleName:         theme.Name,
		CustomStylePrompt: strings.TrimSpace(customStylePrompt),
		Archetype:         theme.Name + " · " + StrategyDisplayName(st),
		ColorMood:         theme.ColorMood,
		LayoutMetaphor:    theme.LayoutMetaphor,
		VisualDirection:   visualDir,
		Scenes:            scenes,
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
	theme := ResolveVideoStyleTheme("", strategy)
	return buildStyledSceneSVG(theme, strategy, idx, total, title, body, accent, "")
}

// buildStyledSceneSVG 按 12 套视觉风格与叙事策略生成风格鲜明的自包含 SVG 概念图解。
func buildStyledSceneSVG(theme VideoStylePreset, strategy string, idx, total int, title, body, accent, visualHint string) string {
	if accent == "" {
		if len(theme.Palette) > 0 {
			accent = theme.Palette[idx%len(theme.Palette)]
		} else {
			accent = "#D96B27"
		}
	}
	cardBg := theme.CardBg
	if cardBg == "" {
		cardBg = "#FFFDF9"
	}
	cardBorder := theme.CardBorder
	if cardBorder == "" {
		cardBorder = "#E5E0D5"
	}
	ink := theme.InkColor
	if ink == "" {
		ink = "#1F1E1C"
	}
	muted := theme.MutedColor
	if muted == "" {
		muted = "#5F5B54"
	}
	secondary := "#3E6B6B"
	if len(theme.Palette) > 1 {
		secondary = theme.Palette[(idx+1)%len(theme.Palette)]
	}

	lines := wrapRunes(body, 22, 3)
	var textNodes strings.Builder
	for i, ln := range lines {
		fmt.Fprintf(&textNodes,
			`<text x="300" y="%d" text-anchor="middle" font-family="'PingFang SC','Hiragino Sans GB','Microsoft YaHei','Segoe UI',sans-serif" font-size="22" font-weight="500" fill="%s">%s</text>`+"\n",
			254+i*35, html.EscapeString(muted), html.EscapeString(ln),
		)
	}
	if strings.TrimSpace(visualHint) != "" {
		fmt.Fprintf(&textNodes,
			`<rect x="148" y="366" width="304" height="28" rx="14" fill="%s" fill-opacity="0.16"/>`+
				`<text x="300" y="385" text-anchor="middle" font-family="'PingFang SC',sans-serif" font-size="13" font-weight="600" fill="%s">%s</text>`+"\n",
			html.EscapeString(accent), html.EscapeString(accent), html.EscapeString(TruncateRunes(strings.TrimSpace(visualHint), 22)),
		)
	}

	cardRx := 28
	strokeDash := ""
	switch theme.ID {
	case "pixel_roam":
		cardRx = 4
	case "felt_stopmotion":
		strokeDash = ` stroke-dasharray="8 6"`
	case "vox_dossier", "paper_editorial":
		cardRx = 14
	}

	var motif string
	switch theme.ID {
	case "clay_stage":
		motif = fmt.Sprintf(`
  <ellipse cx="196" cy="156" rx="68" ry="18" fill="%s" fill-opacity="0.18"/>
  <rect x="136" y="72" width="120" height="84" rx="34" fill="%s" fill-opacity="0.86"/>
  <ellipse cx="176" cy="96" rx="22" ry="10" fill="#FFFFFF" fill-opacity="0.32"/>
  <ellipse cx="404" cy="158" rx="66" ry="16" fill="%s" fill-opacity="0.18"/>
  <circle cx="404" cy="112" r="46" fill="%s" fill-opacity="0.88"/>
  <circle cx="388" cy="96" r="12" fill="#FFFFFF" fill-opacity="0.30"/>
  <path d="M 268 114 Q 308 88 346 114" fill="none" stroke="%s" stroke-width="5" stroke-linecap="round"/>`,
			muted, accent, muted, secondary, accent)
	case "cutaway":
		motif = fmt.Sprintf(`
  <rect x="120" y="54" width="360" height="128" rx="22" fill="%s" fill-opacity="0.06" stroke="%s" stroke-width="2" stroke-dasharray="6 4"/>
  <rect x="156" y="74" width="288" height="88" rx="16" fill="%s" fill-opacity="0.14" stroke="%s" stroke-width="2"/>
  <circle cx="300" cy="118" r="28" fill="%s"/>
  <line x1="156" y1="118" x2="272" y2="118" stroke="%s" stroke-width="2.5"/>
  <line x1="328" y1="118" x2="444" y2="118" stroke="%s" stroke-width="2.5"/>
  <text x="300" y="124" text-anchor="middle" font-family="'SF Pro Display',sans-serif" font-size="16" font-weight="700" fill="#FFFFFF">L%d</text>`,
			accent, secondary, accent, accent, accent, secondary, secondary, idx+1)
	case "felt_stopmotion":
		motif = fmt.Sprintf(`
  <path d="M 96 132 C 170 64, 240 168, 300 112 C 360 56, 430 162, 504 102" fill="none" stroke="%s" stroke-width="6" stroke-linecap="round" stroke-dasharray="10 6"/>
  <circle cx="182" cy="112" r="34" fill="%s" fill-opacity="0.85" stroke="#FFFFFF" stroke-width="2" stroke-dasharray="5 4"/>
  <circle cx="300" cy="112" r="42" fill="%s" fill-opacity="0.90" stroke="#FFFFFF" stroke-width="2" stroke-dasharray="5 4"/>
  <circle cx="418" cy="112" r="34" fill="%s" fill-opacity="0.85" stroke="#FFFFFF" stroke-width="2" stroke-dasharray="5 4"/>`,
			secondary, secondary, accent, accent)
	case "ink_scroll":
		motif = fmt.Sprintf(`
  <path d="M 68 158 Q 160 66 266 136 T 448 104 Q 496 86 534 148" fill="none" stroke="%s" stroke-width="6" stroke-linecap="round" stroke-opacity="0.22"/>
  <path d="M 94 152 Q 210 92 316 142 T 512 118" fill="none" stroke="%s" stroke-width="3" stroke-linecap="round" stroke-opacity="0.65"/>
  <rect x="442" y="64" width="38" height="38" rx="4" fill="%s"/>
  <text x="461" y="89" text-anchor="middle" font-family="'PingFang SC',serif" font-size="18" font-weight="700" fill="#FAF7F0">%d</text>`,
			ink, ink, accent, idx+1)
	case "vox_dossier":
		motif = fmt.Sprintf(`
  <rect x="76" y="54" width="448" height="12" rx="2" fill="%s"/>
  <rect x="96" y="130" width="66" height="44" rx="4" fill="%s" fill-opacity="0.35"/>
  <rect x="184" y="102" width="66" height="72" rx="4" fill="%s" fill-opacity="0.65"/>
  <rect x="272" y="82" width="66" height="92" rx="4" fill="%s"/>
  <rect x="360" y="114" width="132" height="60" rx="6" fill="%s" fill-opacity="0.14" stroke="%s" stroke-width="2"/>
  <text x="426" y="150" text-anchor="middle" font-family="'SF Pro Display',sans-serif" font-size="22" font-weight="800" fill="%s">#0%d</text>`,
			ink, secondary, secondary, accent, accent, accent, accent, idx+1)
	case "hand_drawn":
		motif = fmt.Sprintf(`
  <path d="M 102 146 Q 198 62 300 120 T 498 94" fill="none" stroke="%s" stroke-width="4" stroke-linecap="round"/>
  <circle cx="192" cy="112" r="34" fill="%s" fill-opacity="0.24" stroke="%s" stroke-width="3"/>
  <rect x="344" y="76" width="112" height="72" rx="18" fill="%s" fill-opacity="0.24" stroke="%s" stroke-width="3"/>
  <circle cx="192" cy="112" r="8" fill="%s"/>`,
			ink, accent, ink, secondary, ink, accent)
	case "micro_mechanism":
		motif = fmt.Sprintf(`
  <circle cx="218" cy="118" r="46" fill="none" stroke="%s" stroke-width="10" stroke-dasharray="14 8"/>
  <circle cx="218" cy="118" r="22" fill="%s" fill-opacity="0.28" stroke="%s" stroke-width="3"/>
  <circle cx="326" cy="126" r="34" fill="none" stroke="%s" stroke-width="8" stroke-dasharray="10 7"/>
  <circle cx="326" cy="126" r="14" fill="%s"/>
  <line x1="360" y1="126" x2="478" y2="96" stroke="%s" stroke-width="6" stroke-linecap="round"/>
  <circle cx="478" cy="96" r="12" fill="%s"/>`,
			accent, accent, accent, secondary, secondary, accent, secondary)
	case "shadow_puppet":
		motif = fmt.Sprintf(`
  <ellipse cx="300" cy="116" rx="186" ry="62" fill="%s" fill-opacity="0.16"/>
  <polygon points="184,162 230,72 276,162" fill="%s" fill-opacity="0.88"/>
  <polygon points="292,162 350,64 408,162" fill="%s" fill-opacity="0.82"/>
  <circle cx="230" cy="108" r="9" fill="#FFF2D6"/>
  <circle cx="350" cy="106" r="11" fill="#FFF2D6"/>
  <line x1="120" y1="164" x2="480" y2="164" stroke="%s" stroke-width="2" stroke-opacity="0.5"/>`,
			accent, accent, secondary, accent)
	case "sand_backlight":
		motif = fmt.Sprintf(`
  <ellipse cx="300" cy="118" rx="190" ry="56" fill="%s" fill-opacity="0.20"/>
  <path d="M 88 158 Q 186 82 300 124 T 512 96 L 512 174 L 88 174 Z" fill="#1C1208" fill-opacity="0.72"/>
  <path d="M 118 148 Q 220 96 318 134 T 484 108" fill="none" stroke="%s" stroke-width="4" stroke-linecap="round"/>`,
			accent, accent)
	case "studio_light":
		motif = fmt.Sprintf(`
  <polygon points="140,40 460,40 380,176 220,176" fill="%s" fill-opacity="0.12"/>
  <rect x="242" y="72" width="116" height="94" rx="14" fill="#121419" stroke="%s" stroke-width="2.5"/>
  <line x1="242" y1="72" x2="358" y2="72" stroke="#FFFFFF" stroke-width="3" stroke-opacity="0.85"/>
  <text x="300" y="128" text-anchor="middle" font-family="'SF Pro Display',sans-serif" font-size="26" font-weight="700" fill="%s">0%d</text>`,
			accent, accent, accent, idx+1)
	case "pixel_roam":
		motif = fmt.Sprintf(`
  <rect x="86" y="138" width="428" height="18" fill="%s" fill-opacity="0.28"/>
  <rect x="130" y="96" width="42" height="42" fill="%s"/>
  <rect x="218" y="78" width="52" height="60" fill="%s"/>
  <rect x="318" y="90" width="46" height="48" fill="%s"/>
  <rect x="412" y="68" width="54" height="70" fill="%s" fill-opacity="0.88"/>
  <rect x="234" y="64" width="20" height="14" fill="#FFFFFF"/>`,
			secondary, secondary, accent, secondary, accent)
	default:
		switch strategy {
		case "contrast":
			motif = fmt.Sprintf(`
  <rect x="64" y="64" width="212" height="118" rx="18" fill="%s" fill-opacity="0.08" stroke="%s" stroke-width="1.5"/>
  <text x="170" y="114" text-anchor="middle" font-family="'PingFang SC',sans-serif" font-size="15" fill="%s">常规直觉</text>
  <line x1="120" y1="138" x2="220" y2="138" stroke="%s" stroke-width="4" stroke-linecap="round"/>
  <rect x="324" y="64" width="212" height="118" rx="18" fill="%s" fill-opacity="0.14" stroke="%s" stroke-width="2"/>
  <text x="430" y="114" text-anchor="middle" font-family="'PingFang SC',sans-serif" font-size="16" font-weight="700" fill="%s">核心洞见</text>
  <line x1="376" y1="138" x2="484" y2="138" stroke="%s" stroke-width="4" stroke-linecap="round"/>
  <path d="M 284 123 L 316 123" stroke="%s" stroke-width="3" stroke-linecap="round"/>`,
				muted, cardBorder, muted, cardBorder, accent, accent, accent, accent, accent)
		case "timeline":
			var dots strings.Builder
			for k := 0; k < total; k++ {
				cx := 110 + (380 * k / maxInt(1, total-1))
				r := 9
				fill := cardBorder
				if k == idx {
					r = 15
					fill = accent
				} else if k < idx {
					fill = muted
				}
				fmt.Fprintf(&dots, `<circle cx="%d" cy="120" r="%d" fill="%s"/>`, cx, r, fill)
			}
			motif = fmt.Sprintf(`
  <line x1="100" y1="120" x2="500" y2="120" stroke="%s" stroke-width="4" stroke-linecap="round"/>
  %s`, cardBorder, dots.String())
		case "dialogue":
			motif = fmt.Sprintf(`
  <rect x="74" y="54" width="240" height="62" rx="20" fill="%s" stroke="%s" stroke-width="1.5"/>
  <circle cx="106" cy="85" r="12" fill="%s" fill-opacity="0.30"/>
  <rect x="130" y="77" width="150" height="14" rx="7" fill="%s" fill-opacity="0.45"/>
  <rect x="286" y="128" width="240" height="62" rx="20" fill="%s" fill-opacity="0.14" stroke="%s" stroke-width="1.8"/>
  <circle cx="494" cy="159" r="12" fill="%s"/>
  <rect x="316" y="151" width="150" height="14" rx="7" fill="%s" fill-opacity="0.45"/>`,
				cardBg, cardBorder, secondary, cardBorder, accent, accent, accent, accent)
		default:
			motif = fmt.Sprintf(`
  <circle cx="170" cy="120" r="42" fill="%s" fill-opacity="0.14" stroke="%s" stroke-width="2"/>
  <circle cx="300" cy="120" r="52" fill="%s" fill-opacity="0.20" stroke="%s" stroke-width="2.5"/>
  <circle cx="430" cy="120" r="42" fill="%s" fill-opacity="0.14" stroke="%s" stroke-width="2"/>
  <line x1="214" y1="120" x2="246" y2="120" stroke="%s" stroke-width="2.5" stroke-dasharray="5 4"/>
  <line x1="354" y1="120" x2="386" y2="120" stroke="%s" stroke-width="2.5" stroke-dasharray="5 4"/>
  <text x="300" y="128" text-anchor="middle" font-family="'SF Pro Display','PingFang SC',sans-serif" font-size="24" font-weight="700" fill="%s">0%d</text>`,
				accent, accent, accent, accent, secondary, secondary, accent, secondary, accent, idx+1)
		}
	}

	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 420" width="600" height="420">
  <rect x="12" y="12" width="576" height="396" rx="%d" fill="%s" stroke="%s" stroke-width="1.5"%s/>
  %s
  <text x="300" y="216" text-anchor="middle" font-family="'PingFang SC','Hiragino Sans GB',sans-serif" font-size="28" font-weight="700" fill="%s">%s</text>
  %s
</svg>`, cardRx, html.EscapeString(cardBg), html.EscapeString(cardBorder), strokeDash, motif, html.EscapeString(ink), html.EscapeString(TruncateRunes(title, 16)), textNodes.String())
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
	theme := ResolveVideoStyleTheme(plan.StyleID, plan.Strategy)
	primaryAccent := "#D96B27"
	secondaryAccent := "#E99B48"
	if len(theme.Palette) > 0 {
		primaryAccent = theme.Palette[0]
	}
	if len(theme.Palette) > 1 {
		secondaryAccent = theme.Palette[1]
	}
	controlsBg := "rgba(255, 253, 249, 0.9)"
	controlsBorder := theme.CardBorder
	btnBg := "#1F1E1C"
	btnFg := "#FAF9F6"
	kickerBg := "rgba(217, 107, 39, 0.10)"
	if theme.DarkTheme {
		controlsBg = "rgba(20, 22, 28, 0.88)"
		btnBg = primaryAccent
		btnFg = "#141518"
		kickerBg = "rgba(255, 255, 255, 0.09)"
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
			safeSVG = buildStyledSceneSVG(theme, plan.Strategy, i, len(plan.Scenes), sc.Title, sc.Narration, sc.AccentColor, "")
		}
		accent := sc.AccentColor
		if accent == "" {
			accent = primaryAccent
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
    background: %s;
    color: %s;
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
    background: %s;
    overflow: hidden;
    box-shadow: 0 24px 60px rgba(0, 0, 0, 0.22);
  }
  #progress-track {
    position: absolute; top: 0; left: 0; right: 0; height: 5px;
    background: rgba(128, 128, 128, 0.16); z-index: 30;
  }
  #progress-bar {
    height: 100%%; width: 0%%;
    background: linear-gradient(90deg, %s, %s);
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
    color: var(--scene-accent, %s);
    padding: 6px 16px; border-radius: 999px;
    background: %s;
  }
  .scene-title {
    font-size: %dpx; line-height: 1.25; font-weight: 700; text-align: center;
    color: %s; max-width: 92%%;
  }
  .scene-visual {
    width: 100%%; max-width: 640px; display: flex; justify-content: center;
  }
  .scene-visual svg {
    width: 100%%; height: auto; max-height: 52vh; display: block;
    filter: drop-shadow(0 12px 28px rgba(0, 0, 0, 0.12));
  }
  #sub-hud {
    position: absolute; left: 5%%; right: 5%%; bottom: 8%%;
    z-index: 40; display: flex; justify-content: center; pointer-events: none;
  }
  #sub-pill {
    max-width: 92%%; padding: 14px 24px; border-radius: 16px;
    background: rgba(16, 16, 18, 0.82);
    border: 1px solid rgba(255, 255, 255, 0.16);
    text-align: center;
  }
  #sub-zh { font-size: 26px; font-weight: 600; color: #FAF9F6; line-height: 1.4; }
  #sub-sec { font-size: 17px; color: rgba(245, 243, 238, 0.84); margin-top: 4px; }
  #controls {
    position: absolute; left: 16px; right: 16px; bottom: 14px; z-index: 50;
    display: flex; align-items: center; gap: 10px;
    padding: 8px 14px; border-radius: 12px;
    background: %s; border: 1px solid %s;
  }
  #controls button {
    border: none; background: %s; color: %s; border-radius: 8px;
    padding: 5px 12px; font-size: 13px; cursor: pointer;
  }
  #controls input[type=range] { flex: 1; accent-color: %s; }
  #time-label { font-size: 12px; color: %s; min-width: 72px; text-align: right; }
  body.capture-mode #controls { display: none !important; }
</style>
</head>
<body>
  <div id="stage-root" data-style="%s">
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
		theme.OuterBg,
		theme.InkColor,
		width, height,
		theme.BgCSS,
		primaryAccent, secondaryAccent,
		primaryAccent,
		kickerBg,
		titlePx,
		theme.InkColor,
		controlsBg, controlsBorder,
		btnBg, btnFg,
		primaryAccent,
		theme.MutedColor,
		html.EscapeString(theme.ID),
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

// ScenePreflightReport 单幕录帧前轻量画布预检结果。
type ScenePreflightReport struct {
	SceneIndex            int     `json:"sceneIndex"`
	Empty                 bool    `json:"empty"`
	TitleSubtitleOverlap  bool    `json:"titleSubtitleOverlap"`
	VisualSubtitleOverlap bool    `json:"visualSubtitleOverlap"`
	TitleOverflow         bool    `json:"titleOverflow"`
	OverlapRatio          float64 `json:"overlapRatio,omitempty"`
	Detail                string  `json:"detail,omitempty"`
}

// BuildPreflightScript 返回注入在单幕 HTML 内的轻量画布预检脚本（零副作用、对截帧不可见）。
func BuildPreflightScript(sceneIdx int) string {
	return fmt.Sprintf(`<div id="__sip_preflight_report" style="display:none" data-report=""></div>
<script>
(function() {
  try {
    var report = {
      sceneIndex: %d,
      empty: false,
      titleSubtitleOverlap: false,
      visualSubtitleOverlap: false,
      titleOverflow: false,
      overlapRatio: 0,
      detail: ""
    };
    var titleEl = document.querySelector('.title, .scene-title');
    var visualEl = document.querySelector('.visual, .scene-visual');
    var subEl = document.querySelector('.sub-hud, #sub-hud');
    var svgEl = document.querySelector('svg');
    var titleText = titleEl ? (titleEl.textContent || '').trim() : '';
    var svgRect = svgEl ? svgEl.getBoundingClientRect() : null;
    var hasSvg = !!(svgRect && svgRect.width > 8 && svgRect.height > 8);
    if (!titleText && !hasSvg) {
      report.empty = true;
      report.detail = "empty_stage";
    }
    var W = window.innerWidth || document.documentElement.clientWidth || 720;
    var H = window.innerHeight || document.documentElement.clientHeight || 1280;
    if (titleEl) {
      var tr = titleEl.getBoundingClientRect();
      if (tr.width < 2 || tr.height < 2) {
        if (!hasSvg) report.empty = true;
      }
      if (tr.top < -2 || tr.bottom > H + 2 || tr.left < -4 || tr.right > W + 4) {
        report.titleOverflow = true;
      }
      if (subEl) {
        var sr = subEl.getBoundingClientRect();
        if (sr.width > 0 && sr.height > 0) {
          var ovH = Math.max(0, Math.min(tr.bottom, sr.bottom) - Math.max(tr.top, sr.top));
          var ovW = Math.max(0, Math.min(tr.right, sr.right) - Math.max(tr.left, sr.left));
          if (ovH > 0 && ovW > 0 && tr.height > 0) {
            var ratio = ovH / tr.height;
            report.overlapRatio = Math.round(ratio * 1000) / 1000;
            if (ratio > 0.15) {
              report.titleSubtitleOverlap = true;
            }
          }
        }
      }
    }
    if (visualEl && subEl) {
      var vr = visualEl.getBoundingClientRect();
      var sr2 = subEl.getBoundingClientRect();
      if (vr.height > 0 && sr2.height > 0) {
        var vOvH = Math.max(0, Math.min(vr.bottom, sr2.bottom) - Math.max(vr.top, sr2.top));
        if (vOvH > 40 && vOvH / sr2.height > 0.28) {
          report.visualSubtitleOverlap = true;
        }
      }
    }
    var holder = document.getElementById('__sip_preflight_report');
    if (holder) {
      holder.setAttribute('data-report', JSON.stringify(report));
    }
    window.__sipPreflightReport = report;
  } catch (e) {}
})();
</script>`, sceneIdx)
}

// ParsePreflightReportFromDOM 从 headless Chrome --dump-dom 输出中提取轻量预检 JSON。
func ParsePreflightReportFromDOM(dom string) (ScenePreflightReport, bool) {
	marker := `id="__sip_preflight_report"`
	idx := strings.Index(dom, marker)
	if idx < 0 {
		marker = `id='__sip_preflight_report'`
		idx = strings.Index(dom, marker)
	}
	if idx < 0 {
		return ScenePreflightReport{}, false
	}
	tail := dom[idx:]
	attrKey := `data-report="`
	aIdx := strings.Index(tail, attrKey)
	quote := byte('"')
	if aIdx < 0 {
		attrKey = `data-report='`
		aIdx = strings.Index(tail, attrKey)
		quote = '\''
	}
	if aIdx < 0 {
		return ScenePreflightReport{}, false
	}
	rest := tail[aIdx+len(attrKey):]
	end := strings.IndexByte(rest, quote)
	if end <= 0 {
		return ScenePreflightReport{}, false
	}
	rawJSON := html.UnescapeString(rest[:end])
	var rep ScenePreflightReport
	if err := json.Unmarshal([]byte(rawJSON), &rep); err != nil {
		return ScenePreflightReport{}, false
	}
	return rep, true
}

// FormatPreflightWarnings 将结构化预检结果转化为可读提示文案（用于写入 job.Warnings，不阻断导出）。
func FormatPreflightWarnings(reports []ScenePreflightReport) []string {
	var warns []string
	seen := make(map[string]bool)
	add := func(msg string) {
		if msg != "" && !seen[msg] {
			seen[msg] = true
			warns = append(warns, msg)
		}
	}
	for _, r := range reports {
		n := r.SceneIndex + 1
		if r.Empty {
			add(fmt.Sprintf("画布预检：第 %d 幕画面内容为空或视觉元素缺失，建议单镜重做", n))
		}
		if r.TitleSubtitleOverlap {
			add(fmt.Sprintf("画布预检：第 %d 幕主标题与字幕安全区存在重叠风险，建议缩短标题或切换画幅", n))
		}
		if r.VisualSubtitleOverlap {
			add(fmt.Sprintf("画布预检：第 %d 幕视觉图解底部贴近字幕区，可尝试切换 16:9 或微调该镜", n))
		}
		if r.TitleOverflow {
			add(fmt.Sprintf("画布预检：第 %d 幕标题较长可能接近画幅边缘", n))
		}
	}
	return warns
}

// PreflightCheckPlanStatic 纯 Go 静态画布预检（在无 Headless Chrome 时兜底检测空幕或超长标题/字幕风险）。
func PreflightCheckPlanStatic(plan VideoDirectorPlan, width, height int, showSubtitles, bilingual bool) []string {
	var reports []ScenePreflightReport
	for i, sc := range plan.Scenes {
		rep := ScenePreflightReport{SceneIndex: i}
		hasTitle := strings.TrimSpace(sc.Title) != ""
		hasSVG := strings.Contains(strings.ToLower(sc.SVG), "<svg")
		hasHTML := strings.TrimSpace(sc.HTML) != ""
		if !hasTitle && !hasSVG && !hasHTML {
			rep.Empty = true
		}
		// 横屏或矮画幅下，超长标题 + 双语长字幕易挤压安全区
		titleRunes := len([]rune(strings.TrimSpace(sc.Title)))
		subRunes := len([]rune(strings.TrimSpace(sc.SubtitleZh)))
		if showSubtitles && height > 0 && height <= 720 && titleRunes > 28 && (bilingual || subRunes > 34) {
			rep.TitleSubtitleOverlap = true
		}
		if titleRunes > 40 {
			rep.TitleOverflow = true
		}
		if rep.Empty || rep.TitleSubtitleOverlap || rep.TitleOverflow {
			reports = append(reports, rep)
		}
	}
	return FormatPreflightWarnings(reports)
}

// BuildSceneFrameHTML 生成单幕高清静态帧 HTML（供 Chrome Headless 按精确 width×height 截帧与预检）。
func BuildSceneFrameHTML(
	plan VideoDirectorPlan,
	sceneIdx int,
	width, height int,
	showSubtitles, bilingual bool,
) string {
	if sceneIdx < 0 || sceneIdx >= len(plan.Scenes) {
		sceneIdx = 0
	}
	theme := ResolveVideoStyleTheme(plan.StyleID, plan.Strategy)
	primaryAccent := "#D96B27"
	secondaryAccent := "#E99B48"
	if len(theme.Palette) > 0 {
		primaryAccent = theme.Palette[0]
	}
	if len(theme.Palette) > 1 {
		secondaryAccent = theme.Palette[1]
	}
	kickerBg := "rgba(217, 107, 39, 0.11)"
	if theme.DarkTheme {
		kickerBg = "rgba(255, 255, 255, 0.10)"
	}

	sc := plan.Scenes[sceneIdx]
	safeSVG := SanitizeSVG(sc.SVG)
	if !strings.Contains(strings.ToLower(safeSVG), "<svg") {
		safeSVG = buildStyledSceneSVG(theme, plan.Strategy, sceneIdx, len(plan.Scenes), sc.Title, sc.Narration, sc.AccentColor, "")
	}
	accent := sc.AccentColor
	if accent == "" {
		accent = primaryAccent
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
	padBottom := "20%"
	visualMaxW := "660px"
	if width > height {
		titlePx = 40
		padBottom = "18%"
		visualMaxW = "560px"
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  html, body {
    width: %dpx; height: %dpx; overflow: hidden;
    background: %s;
    color: %s;
    font-family: 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', 'Segoe UI', 'SF Pro Display', sans-serif;
    -webkit-font-smoothing: antialiased;
  }
  .progress-track { position: fixed; top: 0; left: 0; width: 100%%; height: 6px; background: rgba(128,128,128,0.16); }
  .progress-bar { height: 100%%; width: %.1f%%; background: linear-gradient(90deg, %s, %s); }
  .wrap {
    width: 100%%; height: 100%%;
    padding: 7%% 7%% %s 7%%;
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 22px;
  }
  .kicker {
    font-size: 16px; font-weight: 700; letter-spacing: 0.1em; color: %s;
    padding: 7px 18px; border-radius: 999px; background: %s;
  }
  .title { font-size: %dpx; font-weight: 700; text-align: center; line-height: 1.25; color: %s; max-width: 92%%; }
  .visual { width: 92%%; max-width: %s; }
  .visual svg { width: 100%%; height: auto; max-height: 54vh; display: block; }
  .sub-hud { position: fixed; left: 5%%; right: 5%%; bottom: 6%%; display: flex; justify-content: center; }
  .sub-pill { max-width: 92%%; padding: 14px 26px; border-radius: 16px; background: rgba(16,16,18,0.82); border: 1px solid rgba(255,255,255,0.14); text-align: center; }
  .sub-zh { font-size: 28px; font-weight: 600; color: #FAF9F6; line-height: 1.38; }
  .sub-sec { font-size: 18px; color: rgba(245,243,238,0.86); margin-top: 4px; }
  .brand { position: fixed; right: 28px; top: 22px; font-size: 14px; color: %s; }
</style>
</head>
<body data-style="%s">
  <div class="progress-track"><div class="progress-bar"></div></div>
  <div class="brand">细品得到 · %s</div>
  <div class="wrap">
    <div class="kicker">SCENE %02d / %02d · %s</div>
    <div class="title">%s</div>
    <div class="visual">%s</div>
  </div>
  %s
  %s
</body>
</html>`,
		width, height,
		theme.BgCSS,
		theme.InkColor,
		progressPct,
		primaryAccent, secondaryAccent,
		padBottom,
		html.EscapeString(accent),
		kickerBg,
		titlePx,
		theme.InkColor,
		visualMaxW,
		theme.MutedColor,
		html.EscapeString(theme.ID),
		html.EscapeString(theme.Name),
		sceneIdx+1, len(plan.Scenes), html.EscapeString(plan.Archetype),
		html.EscapeString(sc.Title),
		safeSVG,
		subHTML,
		BuildPreflightScript(sceneIdx),
	)
}

// NewStyleRecord 构造用于写入最近 5 条历史的风格记录。
func NewStyleRecord(jobID string, plan VideoDirectorPlan) VideoStyleRecord {
	return VideoStyleRecord{
		ID:             jobID,
		Title:          plan.Title,
		Strategy:       NormalizeVideoStrategy(plan.Strategy),
		StyleID:        NormalizeVideoStyleID(plan.StyleID),
		Archetype:      plan.Archetype,
		ColorMood:      plan.ColorMood,
		LayoutMetaphor: plan.LayoutMetaphor,
		CreatedAt:      time.Now().Unix(),
	}
}

package ai

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseSlidesJSONAndTypography(t *testing.T) {
	noisy := `
<think>先规划一下 [共 5 张] 卡片结构，确保逻辑闭环...</think>
已为你提炼 [5 张] 小红书知识卡片如下：
` + "```json" + `
[
  {"kind":"cover","kicker":"深度拆解","title":"为什么Agent需要守门人","subtitle":"OpenAI颠覆传统工作流","bullets":[],"quote":"便宜不等于决策便宜"},
  {"kind":"point","tag":"观点 01","title":"提示注入藏在工具返回里","points":["外部网页与邮件是高危入口","守门模型只做二元判断"],"quote":""},
  {"kind":"point","kicker":"观点 02","title":"读写分离架构","bullets":["只读检索可提速26倍","高风险写操作强制审批"]},
  {"kind":"point","kicker":"观点 03","title":"最小权限沙箱","bullets":"- 空临时目录运行\n- 禁用文件写入工具"},
  {"type":"summary","kicker":"核心带走","title":"落地的两条铁律","bullets":["高风险操作必过守门层","成本降低80%延迟减半"]}
]
` + "```" + `
希望这套 [3:4] 卡片对你有帮助！
`
	slides, ok := ParseSlidesJSON(noisy)
	if !ok {
		t.Fatal("expected ParseSlidesJSON to succeed on noisy output")
	}
	if len(slides) != 5 {
		t.Fatalf("expected 5 slides, got %d", len(slides))
	}
	if slides[0].Kind != "cover" || slides[0].Title != "为什么 Agent 需要守门人" {
		t.Fatalf("unexpected cover slide: %+v", slides[0])
	}
	if slides[1].Kicker != "观点 01" || len(slides[1].Bullets) != 2 {
		t.Fatalf("unexpected point slide 1: %+v", slides[1])
	}
	if slides[2].Bullets[0] != "只读检索可提速 26 倍" {
		t.Fatalf("expected CJK spacing on bullet, got %q", slides[2].Bullets[0])
	}
	if len(slides[3].Bullets) != 2 {
		t.Fatalf("expected string bullets split into 2 items, got %+v", slides[3].Bullets)
	}
	if slides[4].Kind != "summary" {
		t.Fatalf("expected summary slide, got %q", slides[4].Kind)
	}

	wrapped := `{"cards":[
		{"title":"第一张封面","subtitle":"副标题"},
		{"title":"中间论点","bullets":["细节A","细节B"]},
		{"title":"总结收束","bullets":["结论1"]}
	]}`
	wSlides, ok := ParseSlidesJSON(wrapped)
	if !ok || len(wSlides) != 3 {
		t.Fatalf("expected object-wrapped cards to parse, ok=%v len=%d", ok, len(wSlides))
	}
	if wSlides[0].Kind != "cover" || wSlides[1].Kind != "point" || wSlides[2].Kind != "summary" {
		t.Fatalf("unexpected inferred kinds: %+v", wSlides)
	}
}

func TestFallbackDeckAndAISelfHealingDistillation(t *testing.T) {
	input := DistillCardsInput{
		TargetKind:  "course",
		TargetKey:   "course:les_econ_01",
		Title:       "沉没成本与边际思维",
		SourceTitle: "薛兆丰的经济学课",
		Author:      "薛兆丰",
		Elites: []string{
			"沉没成本不是成本，做决策永远只看边际变化。",
			"放弃已经投入的无效资源，是理性止损的第一步。",
		},
		PlainText: "经济学中最反直觉的概念之一就是沉没成本。很多人看电影发现不好看却舍不得离开，因为觉得票钱已经花了。\n" +
			"但票钱无论你看不看都已经收不回来了。真正决定你接下来两小时怎么度过的，是边际收益与边际成本的比较。\n" +
			"在企业经营与个人职业选择中，学会忽略沉没成本、拥抱边际决策，能帮你避开绝大多数泥潭。",
	}

	svc := New(nil, nil)

	// 1. 未配置可用 AI 时，生成 5~7 张结构化本地预览卡，标记 isFallback=true
	unreadyTarget := ResolvedTarget{
		ProviderID: "deepseek",
		Protocol:   "openai",
		Ready:      false,
	}
	fallbackDeck, err := svc.DistillCards(context.Background(), unreadyTarget, input)
	if err != nil {
		t.Fatalf("DistillCards fallback err: %v", err)
	}
	if !fallbackDeck.IsFallback || fallbackDeck.ModelLabel != "本地结构提炼" {
		t.Fatalf("expected fallback deck, got isFallback=%v label=%q", fallbackDeck.IsFallback, fallbackDeck.ModelLabel)
	}
	if len(fallbackDeck.Slides) < 5 || len(fallbackDeck.Slides) > 8 {
		t.Fatalf("expected 5~8 fallback slides, got %d", len(fallbackDeck.Slides))
	}
	if !IsMechanicalFallbackDeck(fallbackDeck) {
		t.Fatal("expected IsMechanicalFallbackDeck=true for fallback deck")
	}

	// 2. 配置可用 AI 后，DistillCards 生成真实精炼卡片，isFallback=false 且不被误判为机械回退
	aiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"[{\"kind\":\"cover\",\"kicker\":\"经济学思维\",\"title\":\"沉没成本不是成本\",\"subtitle\":\"告别无效执念的决策铁律\",\"bullets\":[],\"quote\":\"过去无法追回，未来只看边际。\"},{\"kind\":\"point\",\"kicker\":\"核心洞察\",\"title\":\"电影票钱已经沉没\",\"subtitle\":\"留下来只会多浪费两小时\",\"bullets\":[\"已发生且不可收回的支出与当下选择无关\",\"止损的本质是保护剩余的注意力与时间\"]},{\"kind\":\"summary\",\"kicker\":\"核心带走\",\"title\":\"边际决策行动清单\",\"subtitle\":\"\",\"bullets\":[\"每次纠结时先问：假设从零开始还会选吗\"],\"quote\":\"理性的人只为未来买单。\"}]"}}]}`)
	}))
	defer aiSrv.Close()

	svcWithAI := New(nil, aiSrv.Client())
	readyTarget := ResolvedTarget{
		ProviderID:   "deepseek",
		ProviderName: "DeepSeek",
		Protocol:     "openai",
		BaseURL:      aiSrv.URL + "/v1",
		Model:        "deepseek-chat",
		APIKey:       "sk-test",
		Ready:        true,
	}
	aiDeck, err := svcWithAI.DistillCards(context.Background(), readyTarget, input)
	if err != nil {
		t.Fatalf("DistillCards AI err: %v", err)
	}
	if aiDeck.IsFallback || aiDeck.ModelLabel != "deepseek-chat" {
		t.Fatalf("expected real AI deck, got isFallback=%v label=%q", aiDeck.IsFallback, aiDeck.ModelLabel)
	}
	if IsMechanicalFallbackDeck(aiDeck) {
		t.Fatal("expected IsMechanicalFallbackDeck=false for real AI deck")
	}
	if len(aiDeck.Slides) != 3 || aiDeck.Slides[0].Title != "沉没成本不是成本" {
		t.Fatalf("unexpected AI slides: %+v", aiDeck.Slides)
	}
}

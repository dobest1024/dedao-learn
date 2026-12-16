// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import {
  FALLBACK_AI_PROVIDERS,
  hasAnyAiAvailable,
  isProviderReady,
  mergeProvidersList,
  normalizeAgentModels,
  resolveScenarioEngine,
  splitModelId,
} from "../../stores/ai";
import { extractEbookPagesText, extractSvgPageText } from "../ebook/svgText";
import {
  CARD_RATIOS,
  CARD_THEMES,
  cardDimensions,
  normalizeCardSlides,
  renderCardDeckDataUrls,
  renderCardSlideToCanvas,
  wrapCardText,
} from "./cardDeckRenderer";

describe("cardDeckRenderer & knowledge card deck normalization", () => {
  it("exposes 6 curated publication-grade card themes and 3 aspect ratios", () => {
    expect(CARD_THEMES.map((t) => t.name)).toEqual([
      "霜银杂志",
      "水墨书房",
      "朱砂漆印",
      "雨霁青瓷",
      "暗夜黑曜",
      "暖杏手账",
    ]);
    expect(CARD_RATIOS).toEqual(["3:4", "4:5", "1:1"]);
    expect(cardDimensions("3:4", 540, 2)).toEqual({
      logicalW: 540,
      logicalH: 720,
      pixelW: 1080,
      pixelH: 1440,
    });
    expect(cardDimensions("4:5", 540, 2)).toEqual({
      logicalW: 540,
      logicalH: 675,
      pixelW: 1080,
      pixelH: 1350,
    });
    expect(cardDimensions("1:1", 540, 2)).toEqual({
      logicalW: 540,
      logicalH: 540,
      pixelW: 1080,
      pixelH: 1080,
    });
  });

  it("normalizes raw slides into cover / point / summary and falls back cleanly on empty array", () => {
    const meta = { title: "稀缺与选择", sourceTitle: "薛兆丰的经济学课", author: "薛兆丰" };
    const slides = normalizeCardSlides(
      [
        { title: "  第一张封面  ", bullets: [" 要点一 ", ""] },
        { title: "中间洞察", bullets: ["细节 A", "细节 B"], quote: " 选择即放弃 " },
        { title: "", bullets: [], quote: "" },
        { title: "行动总结", bullets: ["清单 1"] },
      ],
      meta,
    );
    expect(slides.length).toBe(3);
    expect(slides[0].kind).toBe("cover");
    expect(slides[0].title).toBe("第一张封面");
    expect(slides[0].bullets).toEqual(["要点一"]);
    expect(slides[1].kind).toBe("point");
    expect(slides[1].quote).toBe("选择即放弃");

    const fallback = normalizeCardSlides([], meta);
    expect(fallback.length).toBe(1);
    expect(fallback[0].kind).toBe("cover");
    expect(fallback[0].title).toBe("稀缺与选择");
  });

  it("wraps mixed CJK/English text while honoring CJK punctuation kinsoku rules", () => {
    const measure = (s: string) => [...s].length * 16;
    const lines = wrapCardText(
      measure,
      "真正的学习不是把知识装进脑袋，而是改变你看待世界的方式。",
      16 * 13,
    );
    expect(lines.length).toBeGreaterThanOrEqual(2);
    for (const line of lines) {
      expect("，。！？").not.toContain(line[0]);
    }
  });

  it("renders multi-slide card decks via 2D Canvas context (and SVG fallback when unavailable)", () => {
    const meta = { title: "边际思维", sourceTitle: "经济学讲义", author: "讲师" };
    const slides = normalizeCardSlides(
      [
        { kind: "cover", title: "边际思维框架", subtitle: "在新增处决策", bullets: ["看增量而非存量"] },
        { kind: "point", title: "沉没成本不是成本", bullets: ["过去的投入不应绑架未来"], quote: "向前看" },
        { kind: "summary", title: "三步行动自检", bullets: ["写下机会成本", "划掉沉没成本"] },
      ],
      meta,
    );

    // 1) Headless fallback path
    const fallbackUrls = renderCardDeckDataUrls(slides, meta, {
      themeId: "frost-magazine",
      ratio: "3:4",
    });
    expect(fallbackUrls).toHaveLength(3);
    expect(fallbackUrls[0].startsWith("data:image/")).toBe(true);

    // 2) Full 2D Canvas mock path across themes
    const fillTextCalls: string[] = [];
    const mockCtx = {
      save: vi.fn(),
      restore: vi.fn(),
      scale: vi.fn(),
      fillRect: vi.fn(),
      strokeRect: vi.fn(),
      beginPath: vi.fn(),
      moveTo: vi.fn(),
      lineTo: vi.fn(),
      arcTo: vi.fn(),
      arc: vi.fn(),
      closePath: vi.fn(),
      fill: vi.fn(),
      stroke: vi.fn(),
      fillText: vi.fn((txt: string) => fillTextCalls.push(txt)),
      measureText: vi.fn((txt: string) => ({ width: [...txt].length * 14 })),
      createLinearGradient: vi.fn(() => ({ addColorStop: vi.fn() })),
      createRadialGradient: vi.fn(() => ({ addColorStop: vi.fn() })),
      font: "",
      fillStyle: "",
      strokeStyle: "",
      lineWidth: 1,
      textAlign: "left",
      textBaseline: "alphabetic",
    } as unknown as CanvasRenderingContext2D;

    const fakeCanvas = {
      width: 0,
      height: 0,
      getContext: () => mockCtx,
      toDataURL: () => "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB",
    } as unknown as HTMLCanvasElement;

    for (const theme of CARD_THEMES) {
      const pngUri = renderCardSlideToCanvas(fakeCanvas, slides[1], 1, 3, meta, {
        themeId: theme.id,
        ratio: "3:4",
        width: 540,
        scale: 2,
      });
      expect(pngUri).toContain("data:image/png;base64,");
      expect(fakeCanvas.width).toBe(1080);
      expect(fakeCanvas.height).toBe(1440);
    }
    expect(fillTextCalls.some((t) => t.includes("沉没成本"))).toBe(true);
    expect(fillTextCalls).toContain("细品得到");
  });
});

describe("ebook SVG DOMParser ordered text extraction & AI scenario routing", () => {
  it("extracts ordered text from SVG pages and merges same-baseline glyph nodes cleanly", () => {
    const svg1 = `<svg xmlns="http://www.w3.org/2000/svg" width="600" height="800">
      <text x="40" y="80">第一章</text>
      <text x="110" y="81">问题的起源</text>
      <text x="40" y="130">选择意味着</text>
      <text x="130" y="130">放弃。</text>
    </svg>`;
    const text1 = extractSvgPageText(svg1);
    expect(text1).toBe("第一章问题的起源\n选择意味着放弃。");

    const combined = extractEbookPagesText([
      { svg: svg1, width: 600, height: 800 },
      {
        svg: `<svg xmlns="http://www.w3.org/2000/svg"><text x="40" y="90">第二页延续论述。</text></svg>`,
        width: 600,
        height: 800,
      },
    ]);
    expect(combined).toContain("第一章问题的起源");
    expect(combined).toContain("第二页延续论述。");
  });

  it("resolves AI scenario engines with local CLI agent readiness and chatOverride precedence", () => {
    expect(splitModelId("anthropic/claude-3.5-sonnet")).toEqual({
      namespace: "anthropic",
      shortName: "claude-3.5-sonnet",
    });
    expect(normalizeAgentModels(["sonnet", { id: "opus", name: "Claude Opus" }])).toEqual([
      { id: "sonnet", name: "sonnet" },
      { id: "opus", name: "Claude Opus" },
    ]);

    const agents = [
      {
        id: "cli-codex",
        kind: "codex",
        name: "Codex",
        binary: "/usr/local/bin/codex",
        version: "0.42.0",
        loginStatus: "ready" as const,
        models: [{ id: "gpt-5.3-codex", name: "gpt-5.3-codex" }],
        defaultModel: "gpt-5.3-codex",
      },
    ];
    const providers = FALLBACK_AI_PROVIDERS.map((p) => ({ ...p, ready: false, hasKey: false }));

    expect(hasAnyAiAvailable({ agents, providers }, false)).toBe(true);

    const state = {
      agents,
      providers,
      defaultProvider: "cli-codex",
      defaultModel: "gpt-5.3-codex",
      scenarios: {
        chatProvider: "",
        chatModel: "",
        guideProvider: "deepseek",
        guideModel: "deepseek-reasoner",
        cardsProvider: "",
        cardsModel: "",
      },
      chatOverride: { providerId: "ollama", model: "qwen2.5:7b" },
    };

    expect(resolveScenarioEngine("cards", state).label).toBe("Codex · gpt-5.3-codex");
    expect(resolveScenarioEngine("guide", state).label).toBe("Codex · gpt-5.3-codex");
    expect(resolveScenarioEngine("chat", state).label).toBe("Ollama · qwen2.5:7b");

    // 显式为 deepseek 配置 hasKey:true 后，guide 场景即命中 DeepSeek 而不再回退全局默认
    const withDeepSeekReady = {
      ...state,
      providers: providers.map((p) =>
        p.id === "deepseek" ? { ...p, hasKey: true, ready: true } : p,
      ),
    };
    expect(resolveScenarioEngine("guide", withDeepSeekReady).label).toBe(
      "DeepSeek · deepseek-reasoner",
    );
  });

  it("preserves backend ready=false for offline freeNoKey providers (Ollama / LM Studio)", () => {
    const offlineIncoming = FALLBACK_AI_PROVIDERS.map((p) => ({
      ...p,
      hasKey: false,
      ready: false,
    }));
    const merged = mergeProvidersList(offlineIncoming);
    const ollama = merged.find((p) => p.id === "ollama")!;
    const lmstudio = merged.find((p) => p.id === "lmstudio")!;
    expect(ollama.freeNoKey).toBe(true);
    expect(ollama.ready).toBe(false);
    expect(lmstudio.ready).toBe(false);
    expect(isProviderReady("ollama", [], merged)).toBe(false);
    expect(hasAnyAiAvailable({ agents: [], providers: merged }, false)).toBe(false);

    // 当默认引擎为未配置 Key 的 deepseek 时，cards 场景 ready 严格为 false，不会误触发自愈重提炼循环
    const unreadyCards = resolveScenarioEngine("cards", {
      agents: [],
      providers: merged,
      defaultProvider: "deepseek",
      defaultModel: "deepseek-chat",
      scenarios: {
        chatProvider: "",
        chatModel: "",
        guideProvider: "",
        guideModel: "",
        cardsProvider: "",
        cardsModel: "",
      },
      chatOverride: null,
    });
    expect(unreadyCards.providerId).toBe("deepseek");
    expect(unreadyCards.ready).toBe(false);
  });
});

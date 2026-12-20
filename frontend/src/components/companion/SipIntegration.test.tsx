// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type LessonDetail } from "../../api/client";
import { sipApi } from "../../api/sipApi";
import { useAppStore } from "../../stores/app";
import { usePlayerStore } from "../../stores/player";
import { SipShell } from "../layout/SipShell";
import { useReaderBridge } from "../reader/bridge";
import { LessonView } from "../reader/LessonView";
import { AiVideoArtifactCard } from "./AiVideoArtifactCard";
import { CompanionPanel } from "./CompanionPanel";
import { MarkdownBody } from "./markdown";
import type { AiVideoJob } from "./mediaGenTypes";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

let container: HTMLDivElement;
let root: Root;

function makeLessonDetail(overrides: Partial<LessonDetail> = {}): LessonDetail {
  return {
    lesson: {
      enid: "les-current",
      kind: "course",
      title: "二阶思维与长期复利",
      summary: "讲透二阶思维",
      orderNum: 2,
      duration: 600,
      publishTime: 1700000000,
      isRead: false,
      hasVideo: false,
      highlightCount: 0,
      audioCached: false,
      listenPosition: 0,
    },
    productEnid: "prod-1",
    productTitle: "商业认知 30 讲",
    author: "刘润",
    prevEnid: "les-prev",
    nextEnid: "les-next",
    blocks: [
      { type: "paragraph", text: "第一段：一阶思维只看眼前。" },
      { type: "paragraph", text: "第二段：二阶思维关注结果的结果。" },
      { type: "paragraph", text: "第三段：复利是长期主义的数学表达。" },
    ],
    ...overrides,
  };
}

beforeEach(() => {
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
  useAppStore.setState({
    route: { view: "lesson", kind: "course", enid: "les-current", productEnid: "prod-1" },
    companionOpen: false,
    companionTab: "ai",
    companionConnectionsSignal: 0,
    activityCenterOpen: false,
    shortcutsOpen: false,
    commandOpen: false,
    aiMemoryOpen: false,
    loginModalOpen: false,
    sidebarCollapsed: false,
    loggedIn: false,
    toasts: [],
  });
  useReaderBridge.setState({
    detail: null,
    loading: false,
    highlights: [],
    focusReq: null,
  });
});

afterEach(() => {
  act(() => {
    root.unmount();
  });
  container.remove();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

async function flush(ms = 10) {
  await act(async () => {
    await Promise.resolve();
    await new Promise((r) => setTimeout(r, ms));
  });
}

describe("Sip Wave 2 集成交互验收", () => {
  it("[S1] 点击回跳正文段落，<think> 流式展开/闭合折叠，复制与存笔记自动剥离 <think>", async () => {
    const detail = makeLessonDetail();
    useReaderBridge.setState({ detail, loading: false, highlights: [], focusReq: null });
    useAppStore.setState({ companionOpen: true, companionTab: "ai" });

    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
    vi.spyOn(api, "brainConnections").mockResolvedValue({ connections: [] });
    vi.spyOn(api, "quickPrompts").mockResolvedValue({ prompts: [] });
    vi.spyOn(api, "aiImageList").mockResolvedValue({ images: [] });
    vi.spyOn(api, "aiVideoList").mockResolvedValue({ videos: [] });
    vi.spyOn(api, "saveAiThread").mockResolvedValue({
      id: "th-1",
      kind: "lesson",
      targetKey: "course:les-current",
      title: "测试",
      messages: [],
      citations: [],
      productEnids: [],
      createdAt: 1,
      updatedAt: 1,
    });

    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText },
      configurable: true,
    });

    const createHighlight = vi.spyOn(api, "createHighlight").mockResolvedValue({
      id: "hl-new",
      productEnid: "prod-1",
      productTitle: "商业认知 30 讲",
      lessonEnid: "les-current",
      lessonKind: "course",
      lessonTitle: "二阶思维与长期复利",
      author: "刘润",
      blockIndex: -1,
      startOffset: 0,
      endOffset: 0,
      text: "AI 问答：核心结论是什么？",
      note: "核心结论来自原文 [S1]",
      audioTime: -1,
      color: "indigo",
      isQuote: false,
      createdAt: 100,
      updatedAt: 100,
    });

    const fullReply = "<think>先梳理三个段落的因果关系</think>\n\n核心结论来自原文 [S1]";
    vi.spyOn(api, "aiChat").mockImplementation(async (_body, onDelta, _signal, onSources) => {
      onSources?.([
        { id: "S1", blockIndex: 2, quote: "第三段：复利是长期主义的数学表达。", label: "第3段" },
      ]);
      onDelta(fullReply, fullReply);
      return fullReply;
    });

    await act(async () => {
      root.render(<CompanionPanel />);
    });
    await flush();

    // 输入问题并发送
    const textarea = container.querySelector('[data-testid="ai-chat-input"]') as HTMLTextAreaElement;
    expect(textarea).toBeTruthy();
    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!;
      setter.call(textarea, "核心结论是什么？");
      textarea.dispatchEvent(new Event("input", { bubbles: true }));
    });
    await act(async () => {
      (container.querySelector('[data-testid="ai-chat-send"]') as HTMLButtonElement).click();
    });
    await flush();

    // <think> 闭合后默认折叠
    const thinkToggle = container.querySelector('[data-testid="md-thinking-toggle"]') as HTMLButtonElement;
    expect(thinkToggle).toBeTruthy();
    expect(thinkToggle.textContent).toContain("思考过程");
    expect(container.querySelector('[data-testid="md-thinking-body"]')).toBeNull();

    // 点击展开可查看推理过程
    await act(async () => {
      thinkToggle.click();
    });
    expect(container.querySelector('[data-testid="md-thinking-body"]')?.textContent).toContain(
      "先梳理三个段落的因果关系",
    );

    // 点击 [S1] 角标触发正文 blockIndex=2 定位
    const sourceBtn = container.querySelector('[data-testid="source-ref-S1"]') as HTMLButtonElement;
    expect(sourceBtn).toBeTruthy();
    await act(async () => {
      sourceBtn.click();
    });
    expect(useReaderBridge.getState().focusReq?.blockIndex).toBe(2);

    // 点击复制：自动剥离 <think>
    await act(async () => {
      (container.querySelector('[data-testid="ai-answer-copy-btn"]') as HTMLButtonElement).click();
    });
    expect(writeText).toHaveBeenCalledWith("核心结论来自原文 [S1]");

    // 点击存为笔记：自动剥离 <think>
    await act(async () => {
      (container.querySelector('[data-testid="ai-answer-save-note-btn"]') as HTMLButtonElement).click();
    });
    await flush();
    expect(createHighlight).toHaveBeenCalledWith(
      expect.objectContaining({
        note: "核心结论来自原文 [S1]",
      }),
    );
  });

  it("MarkdownBody 支持未闭合 <think> 自动展开与 mindmap 节点时间戳跳转音频", async () => {
    const seekSpy = vi.spyOn(usePlayerStore.getState(), "seek").mockImplementation(() => {});

    await act(async () => {
      root.render(
        <MarkdownBody
          streaming
          content={"<think>正在推导第一性原理"}
        />,
      );
    });
    expect(container.querySelector('[data-testid="md-thinking-toggle"]')?.textContent).toContain("思考中");
    expect(container.querySelector('[data-testid="md-thinking-body"]')?.textContent).toContain(
      "正在推导第一性原理",
    );

    await act(async () => {
      root.render(
        <MarkdownBody
          content={"```mindmap\n核心框架\n  - 关键洞察 [01:35]\n```"}
        />,
      );
    });
    const tsBtn = container.querySelector(".dd-mm-ts") as SVGGElement | null;
    expect(tsBtn).toBeTruthy();
    await act(async () => {
      tsBtn!.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });
    expect(seekSpy).toHaveBeenCalledWith(95);
  });

  it("LessonView 展示「记忆闪电 · N」胶囊并联动伴读「对照追问」", async () => {
    const detail = makeLessonDetail();
    const conns = [
      {
        id: "c1",
        kind: "highlight" as const,
        productEnid: "prod-old",
        productTitle: "薛兆丰经济学讲义",
        lessonKind: "course" as const,
        lessonEnid: "les-old",
        lessonTitle: "机会成本",
        quote: "成本是放弃了的最大代价",
        blockIndex: 0,
        matchedTerms: ["成本"],
        score: 0.92,
      },
      {
        id: "c2",
        kind: "lesson" as const,
        productEnid: "prod-old-2",
        productTitle: "系统之美",
        lessonKind: "course" as const,
        lessonEnid: "les-old-2",
        lessonTitle: "反馈回路",
        quote: "增强回路推动指数级变化",
        blockIndex: 1,
        matchedTerms: ["复利"],
        score: 0.85,
      },
    ];

    vi.spyOn(api, "lesson").mockResolvedValue(detail);
    vi.spyOn(api, "highlights").mockResolvedValue({ list: [], total: 0 });
    vi.spyOn(api, "brainConnections").mockResolvedValue({ connections: conns });
    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
    vi.spyOn(api, "quickPrompts").mockResolvedValue({ prompts: [] });
    vi.spyOn(api, "aiImageList").mockResolvedValue({ images: [] });
    vi.spyOn(api, "aiVideoList").mockResolvedValue({ videos: [] });
    vi.spyOn(api, "saveAiThread").mockResolvedValue({
      id: "th-cmp",
      kind: "lesson",
      targetKey: "course:les-current",
      title: "对照",
      messages: [],
      citations: [],
      productEnids: [],
      createdAt: 1,
      updatedAt: 1,
    });
    const chatSpy = vi.spyOn(api, "aiChat").mockImplementation(async (_body, onDelta) => {
      onDelta("两者在长期决策维度高度互补。", "两者在长期决策维度高度互补。");
      return "两者在长期决策维度高度互补。";
    });

    await act(async () => {
      root.render(
        <>
          <LessonView kind="course" enid="les-current" />
          <CompanionPanel />
        </>,
      );
    });
    await flush(30);

    // 顶栏显示「记忆闪电 · 2」
    const flashBtn = container.querySelector('[data-testid="memory-lightning-btn"]') as HTMLButtonElement;
    expect(flashBtn).toBeTruthy();
    expect(flashBtn.textContent).toContain("记忆闪电 · 2");

    // 点击展开伴读栏并聚焦旧知区
    await act(async () => {
      flashBtn.click();
    });
    await flush(30);
    expect(useAppStore.getState().companionOpen).toBe(true);

    // 点击旧知卡片的「对照追问」立即拼接提问并发送
    const compareBtn = container.querySelector('[data-testid="companion-connection-compare-c1"]') as HTMLButtonElement;
    expect(compareBtn).toBeTruthy();
    await act(async () => {
      compareBtn.click();
    });
    await flush(20);

    expect(chatSpy).toHaveBeenCalledTimes(1);
    const reqArg = chatSpy.mock.calls[0][0];
    expect(reqArg.question).toContain("薛兆丰经济学讲义");
    expect(reqArg.question).toContain("成本是放弃了的最大代价");
    expect(reqArg.question).toContain("观点对照");
  });

  it("LessonView 支持 J/K 顺滑翻讲（输入框内忽略）并在 800ms 后静默预热下一讲", async () => {
    vi.useFakeTimers();
    const detail = makeLessonDetail();
    const lessonSpy = vi.spyOn(api, "lesson").mockResolvedValue(detail);
    vi.spyOn(api, "highlights").mockResolvedValue({ list: [], total: 0 });
    vi.spyOn(api, "brainConnections").mockResolvedValue({ connections: [] });

    await act(async () => {
      root.render(<LessonView kind="course" enid="les-current" />);
      await Promise.resolve();
      await Promise.resolve();
    });

    // 数量为 0 时不显示记忆闪电胶囊
    expect(container.querySelector('[data-testid="memory-lightning-btn"]')).toBeNull();

    // 800ms 后静默预热下一讲 les-next
    await act(async () => {
      vi.advanceTimersByTime(850);
      await Promise.resolve();
    });
    expect(lessonSpy).toHaveBeenCalledWith("course", "les-next");

    // 在输入框内按 J 不触发翻讲
    const input = document.createElement("input");
    document.body.appendChild(input);
    input.focus();
    await act(async () => {
      input.dispatchEvent(new KeyboardEvent("keydown", { key: "j", bubbles: true }));
    });
    expect(useAppStore.getState().route.enid).toBe("les-current");
    input.remove();

    // 在页面按 J 跳转下一讲
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "j", bubbles: true }));
    });
    expect(useAppStore.getState().route.enid).toBe("les-next");

    // 按 K 跳转上一讲
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "k", bubbles: true }));
    });
    expect(useAppStore.getState().route.enid).toBe("les-prev");
  });

  it("SipShell 侧栏唤起活动与作品中心，全局 ? 键唤起快捷键速查弹窗，视频卡支持原声复用微调", async () => {
    useAppStore.setState({
      route: { view: "home" },
      sidebarCollapsed: false,
      loggedIn: false,
    });
    vi.spyOn(api, "recent").mockResolvedValue([]);
    vi.spyOn(api, "stats").mockResolvedValue({
      totalSeconds: 0,
      todaySeconds: 0,
      streakDays: 0,
      activeDays: 0,
      lessonsRead: 0,
      highlightCount: 0,
      days: [],
      hours: [],
      modalities: { read: 0, listen: 0, ebook: 0 },
      topProducts: [],
    });
    vi.spyOn(api, "todayFocus").mockResolvedValue({
      dueReviews: 0,
      openActions: 0,
      recentLessons: [],
      recentTopics: [],
    } as never);
    vi.spyOn(sipApi, "getActivity").mockResolvedValue({
      artifacts: [],
      tasks: [],
    });

    await act(async () => {
      root.render(<SipShell />);
    });
    await flush(30);

    // 点击侧栏「活动与作品」按钮唤起 ActivityCenterDialog
    const actBtn = container.querySelector('[data-testid="sidebar-activity-btn"]') as HTMLButtonElement;
    expect(actBtn).toBeTruthy();
    await act(async () => {
      actBtn.click();
    });
    await flush(20);
    expect(document.body.querySelector('[data-testid="activity-center-dialog"]')).toBeTruthy();

    // 全局按 ? 键打开快捷键速查弹窗
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "?", bubbles: true }));
    });
    await flush(10);
    expect(document.body.querySelector('[data-testid="shortcuts-modal-body"]')).toBeTruthy();

    // 验证视频成品卡 v2「换画幅」微调栏触发 onReuse
    const doneJob: AiVideoJob = {
      id: "vid-v2-1",
      status: "done",
      progress: 100,
      title: "v2 精讲视频",
      aspectRatio: "9:16",
      durationSec: 45,
      videoUrl: "/api/ai/media/videos/vid-v2-1.mp4",
      warnings: ["自动使用本地降级字幕字体"],
    };
    const onReuse = vi.fn().mockResolvedValue(undefined);
    await act(async () => {
      root.render(<AiVideoArtifactCard job={doneJob} onReuse={onReuse} />);
    });
    expect(container.querySelector('[data-testid="ai-video-warnings"]')?.textContent).toContain(
      "自动使用本地降级字幕字体",
    );
    await act(async () => {
      (container.querySelector('[data-testid="ai-video-reuse-reframe-btn"]') as HTMLButtonElement).click();
    });
    await act(async () => {
      (container.querySelector('[data-testid="reuse-ratio-16:9"]') as HTMLButtonElement).click();
    });
    await act(async () => {
      (container.querySelector('[data-testid="ai-video-reuse-submit-btn"]') as HTMLButtonElement).click();
    });
    await flush(10);
    expect(onReuse).toHaveBeenCalledWith({
      sourceJobId: "vid-v2-1",
      mode: "reframe",
      aspectRatio: "16:9",
    });
  });
});

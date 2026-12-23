// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type EbookChapter } from "../../api/client";
import { DEFAULT_SETTINGS, useAppStore } from "../../stores/app";
import { StatsView } from "../hub/StatsView";
import { isReaderWidthPresetActive, LessonView } from "../reader/LessonView";
import { SettingsView } from "../settings/SettingsView";
import {
  computeEbookStageDims,
  EBOOK_PREFETCH_POLL_MS,
  EBOOK_RESIZE_DEBOUNCE_MS,
  EbookReader,
  normalizeEbookTocLevels,
} from "./EbookReader";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

describe("EbookReader helpers & full-width / 120-chapter TOC", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    window.localStorage.clear();
    Object.defineProperty(window, "innerWidth", { value: 1600, configurable: true, writable: true });
    Object.defineProperty(window, "innerHeight", { value: 960, configurable: true, writable: true });
    useAppStore.setState({
      loggedIn: true,
      route: { view: "ebookReader", enid: "eb_autonomy" },
      settings: { ...DEFAULT_SETTINGS, readerWidth: 680 },
    });
    vi.spyOn(api, "ebookNotes").mockResolvedValue([]);
    vi.spyOn(api, "legacyData").mockResolvedValue({
      hasLegacy: false,
      canClaim: false,
      counts: {
        highlights: 0,
        reviewCards: 0,
        actionItems: 0,
        studyPulses: 0,
        topics: 0,
        mentalModels: 0,
        aiThreads: 0,
        activities: 0,
        articleProgress: 0,
        productProgress: 0,
        hasMemory: false,
      },
    });
    vi.spyOn(api, "startEbookPrefetch").mockImplementation(async (enid, req) => ({
      enid,
      layoutKey: `v2:w=${req.w}&h=${req.h}&fs=${req.fs ?? 16}&fl=${req.fl ?? 2}&ff=${req.ff ?? "pingfang"}`,
      status: "idle",
      cachedChapters: 0,
      totalChapters: req.chapters?.length ?? 0,
      cachedPages: 0,
      currentChapterIndex: req.startChapterIndex,
      doneChapterIds: [],
    }));
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it("computes stage dimensions accurately for standard, wide, and full width modes", () => {
    const wideStage = { clientWidth: 1200, clientHeight: 880 };
    expect(computeEbookStageDims(wideStage, "standard")).toEqual({ w: 820, h: 832 });
    expect(computeEbookStageDims(wideStage, "wide")).toEqual({ w: 1120, h: 832 });
    expect(computeEbookStageDims(wideStage, "full")).toEqual({ w: 1160, h: 848 });
    // 超宽舞台下「全面撑开」不再被 1200 压死
    const ultraWideStage = { clientWidth: 1680, clientHeight: 920 };
    expect(computeEbookStageDims(ultraWideStage, "full")).toEqual({ w: 1640, h: 888 });
  });

  it("normalizes 0-based and 1-based chapter TOC levels to 1..3", () => {
    const zeroBased: EbookChapter[] = [
      { chapterId: "c0", title: "第一部分", index: 0, level: 0 },
      { chapterId: "c1", title: "第一章", index: 1, level: 1 },
      { chapterId: "c2", title: "1.1 小节", index: 2, level: 2 },
    ];
    expect(normalizeEbookTocLevels(zeroBased)).toEqual([1, 2, 3]);

    const oneBased: EbookChapter[] = [
      { chapterId: "c0", title: "第一部分", index: 0, level: 1 },
      { chapterId: "c1", title: "第一章", index: 1, level: 2 },
      { chapterId: "c2", title: "1.1.1 细目", index: 2, level: 4 },
    ];
    expect(normalizeEbookTocLevels(oneBased)).toEqual([1, 2, 3]);
  });

  it("matches LessonView / SettingsView 4-tier readerWidth presets including 0 (full width)", () => {
    expect(isReaderWidthPresetActive(0, 0)).toBe(true);
    expect(isReaderWidthPresetActive(0, 600)).toBe(false);
    expect(isReaderWidthPresetActive(0, 680)).toBe(false);
    expect(isReaderWidthPresetActive(680, 680)).toBe(true);
    expect(isReaderWidthPresetActive(800, 820)).toBe(true);
    expect(isReaderWidthPresetActive(680, 0)).toBe(false);
  });

  it("renders 120 multi-level chapters with filter + splitter and debounces full-width re-layout", async () => {
    vi.useFakeTimers();

    const chapters: EbookChapter[] = Array.from({ length: 120 }, (_, i) => ({
      chapterId: `ch_${i}`,
      title: i === 0 ? "封面 / 扉页" : i % 10 === 0 ? `第 ${i / 10} 部分 神经元协奏` : `第 ${i} 章 自治大脑演化`,
      index: i,
      level: i % 10 === 0 ? 1 : i % 3 === 0 ? 3 : 2,
    }));

    vi.spyOn(api, "ebookInfo").mockResolvedValue({
      title: "自治大脑",
      author: "神经科学家",
      cover: "",
      chapters,
    });
    const pagesSpy = vi.spyOn(api, "ebookPages").mockImplementation(async (_enid, q) => ({
      pages: [
        {
          svg: `<svg xmlns="http://www.w3.org/2000/svg" width="${q.w}" height="${q.h}"><image x="100" y="80" width="420" height="240"/><text x="20" y="600">完整右侧文字不被裁切</text></svg>`,
          width: q.w,
          height: q.h,
        },
      ],
      isEnd: true,
      nextIndex: 1,
      cached: false,
    }));

    await act(async () => {
      root.render(<EbookReader enid="eb_autonomy" />);
      await Promise.resolve();
      await Promise.resolve();
    });

    // 120 章全部渲染，且具备多级 data-level、搜索过滤框与拖拽 Splitter
    const tocList = host.querySelector('[data-testid="ebook-toc-list"]');
    expect(tocList).toBeTruthy();
    const tocButtons = host.querySelectorAll(".dd-ebook-toc-btn");
    expect(tocButtons.length).toBe(120);
    expect(host.querySelector('[data-testid="ebook-toc-item-10"]')?.getAttribute("data-level")).toBe("1");
    expect(host.querySelector('[data-testid="ebook-toc-item-3"]')?.getAttribute("data-level")).toBe("3");
    expect(host.querySelector('[data-testid="ebook-toc-splitter"]')).toBeTruthy();

    const filterInput = host.querySelector('[data-testid="ebook-toc-filter"]') as HTMLInputElement;
    expect(filterInput).toBeTruthy();
    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set;
      setter?.call(filterInput, "第 119 章");
      filterInput.dispatchEvent(new Event("input", { bubbles: true }));
      filterInput.dispatchEvent(new Event("change", { bubbles: true }));
    });
    expect(host.querySelectorAll(".dd-ebook-toc-btn").length).toBe(1);

    // 初始仅请求 1 次标准版心（w=820）
    expect(pagesSpy).toHaveBeenCalledTimes(1);
    expect(pagesSpy.mock.calls[0][1].w).toBe(820);

    const stage = host.querySelector('[data-testid="ebook-stage"]') as HTMLElement;
    await act(async () => {
      stage.scrollTop = 430;
      stage.dispatchEvent(new Event("scroll"));
    });

    // 点击顶栏「全面撑开」按钮：UI 立即加上 is-full，520ms 防抖后才按全宽重新请求 get_pages
    const fullBtn = host.querySelector('[data-testid="ebook-fullwidth-btn"]') as HTMLButtonElement;
    expect(fullBtn).toBeTruthy();
    await act(async () => {
      fullBtn.click();
    });

    const column = host.querySelector('[data-testid="ebook-column"]') as HTMLElement;
    expect(column.classList.contains("is-full")).toBe(true);
    expect(window.localStorage.getItem("dedao-ebook-reader-prefs")).toContain('"widthMode":"full"');
    // 防抖尚未到期，不应提前请求 get_pages
    expect(pagesSpy).toHaveBeenCalledTimes(1);

    await act(async () => {
      vi.advanceTimersByTime(EBOOK_RESIZE_DEBOUNCE_MS + 30);
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(pagesSpy).toHaveBeenCalledTimes(2);
    expect(pagesSpy.mock.calls[1][1].w).toBeGreaterThan(1050);
    expect(stage.scrollTop).toBe(430);
    await act(async () => {
      (host.querySelector(".dd-ebook-toc-btn") as HTMLButtonElement).click();
    });
    expect(stage.scrollTop).toBe(0);
  });

  it("defaults to full-width mode on first open when global settings.readerWidth === 0", async () => {
    useAppStore.setState({
      settings: { ...DEFAULT_SETTINGS, readerWidth: 0 },
    });
    vi.spyOn(api, "ebookInfo").mockResolvedValue({
      title: "自治大脑",
      author: "作者",
      cover: "",
      chapters: [{ chapterId: "c1", title: "第一章", index: 0, level: 1 }],
    });
    const pagesSpy = vi.spyOn(api, "ebookPages").mockImplementation(async (_enid, q) => ({
      pages: [{ svg: "<svg></svg>", width: q.w, height: q.h }],
      isEnd: true,
      nextIndex: 1,
      cached: true,
    }));

    await act(async () => {
      root.render(<EbookReader enid="eb_autonomy" />);
      await Promise.resolve();
      await Promise.resolve();
    });

    const column = host.querySelector('[data-testid="ebook-column"]') as HTMLElement;
    expect(column.classList.contains("is-full")).toBe(true);
    expect(pagesSpy).toHaveBeenCalledTimes(1);
    expect(pagesSpy.mock.calls[0][1].w).toBeGreaterThan(1050);

    // P0-4: 电子书阅读器顶栏不渲染任何 TTS/朗读按钮
    const header = host.querySelector("header.sip-topbar") as HTMLElement;
    expect(header.textContent).not.toMatch(/朗读|TTS|听书稿/);
    expect(header.querySelector('button[title*="朗读"],button[aria-label*="朗读"],button[title*="TTS"],button[aria-label*="TTS"]')).toBeNull();
  });

  it("toggles full-width mode (readerWidth=0) across LessonView and SettingsView", async () => {
    const saveSettingsSpy = vi
      .spyOn(api, "saveSettings")
      .mockImplementation(async (next) => ({ ...next }));
    vi.spyOn(api, "lesson").mockResolvedValue({
      lesson: {
        enid: "les_1",
        kind: "course",
        title: "第一讲 自治与涌现",
        summary: "",
        orderNum: 1,
        duration: 600,
        publishTime: 1700000000,
        isRead: false,
        isFreeTry: true,
        hasVideo: false,
        highlightCount: 0,
        audioCached: false,
        listenPosition: 0,
      },
      productEnid: "prod_1",
      productTitle: "脑科学导论",
      author: "讲师",
      blocks: [{ type: "paragraph", text: "大脑中的神经元通过局部连接形成全局秩序。" }],
    });
    vi.spyOn(api, "highlights").mockResolvedValue({ list: [], total: 0 });

    await act(async () => {
      root.render(<LessonView kind="course" enid="les_1" />);
      await Promise.resolve();
      await Promise.resolve();
    });

    const stage = host.querySelector('[data-testid="lesson-stage"]') as HTMLElement;
    expect(stage).toBeTruthy();
    expect(stage.style.maxWidth).toBe("680px");

    const lessonFullBtn = host.querySelector('[data-testid="lesson-fullwidth-btn"]') as HTMLButtonElement;
    expect(lessonFullBtn).toBeTruthy();
    await act(async () => {
      lessonFullBtn.click();
      await Promise.resolve();
    });

    expect(useAppStore.getState().settings.readerWidth).toBe(0);
    expect(stage.classList.contains("is-full")).toBe(true);
    // 「全面撑开」真正铺满容器（max-width: none）
    expect(stage.style.maxWidth).toBe("none");
    expect(saveSettingsSpy).toHaveBeenCalledWith(expect.objectContaining({ readerWidth: 0 }));

    // 再次点击恢复先前的 680px 标准版心
    await act(async () => {
      lessonFullBtn.click();
      await Promise.resolve();
    });
    expect(useAppStore.getState().settings.readerWidth).toBe(680);
    expect(stage.style.maxWidth).toBe("680px");

    // SettingsView 四档选项（窄版 / 标准 / 宽屏 / 全面撑开）切换
    vi.spyOn(api, "accounts").mockResolvedValue([]);
    vi.spyOn(api, "downloads").mockResolvedValue([]);
    vi.spyOn(api, "aiAgents").mockResolvedValue({ concurrency: 2, active: 0, queued: 0, agents: [] });
    vi.spyOn(api, "aiProviders").mockResolvedValue({
      defaultProvider: "deepseek",
      defaultModel: "deepseek-chat",
      cliConcurrency: 2,
      scenarios: {
        chatProvider: "",
        chatModel: "",
        guideProvider: "",
        guideModel: "",
        cardsProvider: "",
        cardsModel: "",
      },
      providers: [],
    });
    await act(async () => {
      root.render(<SettingsView />);
      await Promise.resolve();
    });
    const settingsFullBtn = host.querySelector('[data-testid="settings-width-0"]') as HTMLButtonElement;
    expect(settingsFullBtn).toBeTruthy();
    await act(async () => {
      settingsFullBtn.click();
      await Promise.resolve();
    });
    expect(useAppStore.getState().settings.readerWidth).toBe(0);
  });

  it("starts silent prefetch only after index=0 finishes, appends cached chunks seamlessly, and shows quiet progress", async () => {
    vi.useFakeTimers();

    const chapters: EbookChapter[] = [
      { chapterId: "ch_0", title: "序言", index: 0, level: 1 },
      { chapterId: "ch_1", title: "第一章（长章）", index: 1, level: 1 },
      { chapterId: "ch_2", title: "第二章", index: 2, level: 1 },
    ];

    useAppStore.setState({
      loggedIn: true,
      route: { view: "ebookReader", enid: "eb_silent", tab: "1" },
    });

    vi.spyOn(api, "ebookInfo").mockResolvedValue({
      title: "自洽大脑",
      author: "作者",
      cover: "data:image/png;base64,iVBORw0KGgo=",
      chapters,
    });

    let resolveFirstChunk!: (v: Awaited<ReturnType<typeof api.ebookPages>>) => void;
    let backgroundChunkReady = false;

    const pagesSpy = vi.spyOn(api, "ebookPages").mockImplementation((_enid, q) => {
      if (q.chapterId === "ch_1" && (q.index ?? 0) === 0) {
        return new Promise((resolve) => {
          resolveFirstChunk = resolve;
        });
      }
      if (q.chapterId === "ch_1" && q.index === 20 && q.onlyCached) {
        if (!backgroundChunkReady) {
          return Promise.resolve({ pages: [], isEnd: false, nextIndex: 20, cached: false });
        }
        return Promise.resolve({
          pages: [
            { svg: "<svg viewBox='0 0 820 832'><text>第21页</text></svg>", width: 820, height: 832 },
            { svg: "<svg viewBox='0 0 820 832'><text>第22页</text></svg>", width: 820, height: 832 },
          ],
          isEnd: true,
          nextIndex: 40,
          cached: true,
        });
      }
      return Promise.resolve({
        pages: [{ svg: "<svg></svg>", width: q.w, height: q.h }],
        isEnd: true,
        nextIndex: 20,
        cached: true,
      });
    });

    const startPrefetchSpy = vi.spyOn(api, "startEbookPrefetch").mockImplementation(async (enid, req) => ({
      enid,
      layoutKey: `v2:w=${req.w}&h=${req.h}&fs=${req.fs}&fl=${req.fl}&ff=${req.ff}`,
      status: "running",
      cachedChapters: 0,
      totalChapters: 3,
      cachedPages: 1,
      currentChapterIndex: req.startChapterIndex,
      doneChapterIds: [],
    }));

    let pollCount = 0;
    const pollPrefetchSpy = vi.spyOn(api, "ebookPrefetchStatus").mockImplementation(async (enid, q) => {
      pollCount++;
      if (pollCount === 1) {
        backgroundChunkReady = true;
        return {
          enid,
          layoutKey: `v2:w=${q.w}&h=${q.h}&fs=${q.fs}&fl=${q.fl}&ff=${q.ff}`,
          status: "running",
          cachedChapters: 1,
          totalChapters: 3,
          cachedPages: 3,
          currentChapterIndex: 2,
          doneChapterIds: ["ch_1"],
        };
      }
      return {
        enid,
        layoutKey: `v2:w=${q.w}&h=${q.h}&fs=${q.fs}&fl=${q.fl}&ff=${q.ff}`,
        status: "done",
        cachedChapters: 3,
        totalChapters: 3,
        cachedPages: 5,
        currentChapterIndex: 0,
        doneChapterIds: ["ch_0", "ch_1", "ch_2"],
      };
    });

    await act(async () => {
      root.render(<EbookReader enid="eb_silent" />);
      await Promise.resolve();
      await Promise.resolve();
    });

    // 首屏 index=0 尚未返回前，绝不提前触发后台预取抢占令牌桶
    expect(pagesSpy).toHaveBeenCalledTimes(1);
    expect(startPrefetchSpy).not.toHaveBeenCalled();

    // 首屏 index=0 返回（本章尚未完结 isEnd=false, nextIndex=20）
    await act(async () => {
      resolveFirstChunk({
        pages: [{ svg: "<svg viewBox='0 0 820 832'><text>第1页</text></svg>", width: 820, height: 832 }],
        isEnd: false,
        nextIndex: 20,
        cached: false,
      });
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(startPrefetchSpy).toHaveBeenCalledTimes(1);
    expect(startPrefetchSpy.mock.calls[0][1].startChapterIndex).toBe(1);
    expect(host.querySelectorAll('[data-testid="ebook-svg-page"]').length).toBe(1);
    expect(host.querySelector('[data-testid="ebook-toc-cache-status"]')?.textContent).toContain("缓存中 0/3 章");
    expect(host.querySelector('[data-testid="ebook-topbar-cache-status"]')?.textContent).toContain("缓存中 0/3 章");

    // 3.5 秒后第一次轻量轮询：发现后台已落盘 ch_1 后续分片，前端通过 onlyCached=true 无缝静默追加 2 页，总页数变 3 页
    await act(async () => {
      vi.advanceTimersByTime(EBOOK_PREFETCH_POLL_MS + 50);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(pollPrefetchSpy).toHaveBeenCalledTimes(1);
    expect(host.querySelectorAll('[data-testid="ebook-svg-page"]').length).toBe(3);
    expect(host.querySelector('[data-testid="ebook-toc-cached-1"]')).toBeTruthy();
    expect(host.querySelector('[data-testid="ebook-toc-cache-status"]')?.textContent).toContain("缓存中 1/3 章");

    // 再过 3.5 秒第二次轮询：全书缓存完毕，显示「全书已缓存 ✓」且停止后续轮询
    await act(async () => {
      vi.advanceTimersByTime(EBOOK_PREFETCH_POLL_MS + 50);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(pollPrefetchSpy).toHaveBeenCalledTimes(2);
    expect(host.querySelector('[data-testid="ebook-toc-cache-status"]')?.textContent).toContain("全书已缓存 ✓");
    expect(host.querySelector('[data-testid="ebook-topbar-cache-status"]')?.textContent).toContain("全书已缓存 ✓");
    expect(host.querySelector('[data-testid="ebook-toc-cached-0"]')).toBeTruthy();
    expect(host.querySelector('[data-testid="ebook-toc-cached-2"]')).toBeTruthy();

    await act(async () => {
      vi.advanceTimersByTime(EBOOK_PREFETCH_POLL_MS * 3);
      await Promise.resolve();
    });
    expect(pollPrefetchSpy).toHaveBeenCalledTimes(2);
  });

  it("navigates to ebookReader for ebook items and renders cover placeholder in StatsView", async () => {
    vi.spyOn(api, "stats").mockResolvedValue({
      totalSeconds: 3600,
      todaySeconds: 600,
      streakDays: 3,
      activeDays: 5,
      lessonsRead: 4,
      highlightCount: 2,
      days: Array.from({ length: 364 }, (_, i) => ({ date: `2026-01-${String((i % 28) + 1).padStart(2, "0")}`, seconds: 0 })),
      hours: Array.from({ length: 24 }, () => 0),
      modalities: { read: 1200, listen: 0, ebook: 2400 },
      topProducts: [
        {
          enid: "ORa2P4NNLqmQPG2178z5gvkDndlOxWyYrMGWajK6BEVXYRrJpA9M4oybeZpqAKQg",
          title: "自洽大脑",
          cover: "",
          seconds: 2400,
          category: "ebook",
          modality: "ebook",
        },
        {
          enid: "prod_econ",
          title: "薛兆丰的经济学课",
          cover: "data:image/png;base64,iVBORw0KGgo=",
          seconds: 1200,
          category: "bauhinia",
          modality: "read",
        },
      ],
    });

    await act(async () => {
      root.render(<StatsView />);
      await Promise.resolve();
      await Promise.resolve();
    });

    const ebookEnid = "ORa2P4NNLqmQPG2178z5gvkDndlOxWyYrMGWajK6BEVXYRrJpA9M4oybeZpqAKQg";
    expect(host.querySelector(`[data-testid="stats-top-placeholder-${ebookEnid}"]`)).toBeTruthy();

    const ebookBtn = host.querySelector(`[data-testid="stats-top-item-${ebookEnid}"]`) as HTMLButtonElement;
    expect(ebookBtn).toBeTruthy();
    expect(ebookBtn.textContent).toContain("自洽大脑");
    await act(async () => {
      ebookBtn.click();
    });
    expect(useAppStore.getState().route).toMatchObject({ view: "ebookReader", enid: ebookEnid });

    const courseBtn = host.querySelector('[data-testid="stats-top-item-prod_econ"]') as HTMLButtonElement;
    expect(courseBtn).toBeTruthy();
    await act(async () => {
      courseBtn.click();
    });
    expect(useAppStore.getState().route).toMatchObject({ view: "course", enid: "prod_econ" });
  });

  it("jumps directly to chapterId prop on load (overriding route.tab) and when chapterId prop changes", async () => {
    const chapters: EbookChapter[] = [
      { chapterId: "ch_0", title: "序言", index: 0, level: 1 },
      { chapterId: "ch_1", title: "第一章 起点", index: 1, level: 1 },
      { chapterId: "ch_2", title: "第二章 深化", index: 2, level: 1 },
      { chapterId: "ch_3", title: "第三章 飞跃", index: 3, level: 1 },
    ];

    useAppStore.setState({
      loggedIn: true,
      route: { view: "ebookReader", enid: "eb_jump", tab: "1" },
    });

    vi.spyOn(api, "ebookInfo").mockResolvedValue({
      title: "结构化思考",
      author: "张三",
      cover: "",
      chapters,
    });
    const pagesSpy = vi.spyOn(api, "ebookPages").mockImplementation(async (_enid, q) => ({
      pages: [{ svg: `<svg viewBox="0 0 820 832"><text>${q.chapterId}</text></svg>`, width: q.w, height: q.h }],
      isEnd: true,
      nextIndex: 1,
      cached: true,
    }));

    await act(async () => {
      root.render(<EbookReader enid="eb_jump" chapterId="ch_2" />);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    // 加载目录后直达 ch_2（优先于 route.tab="1"）
    expect(pagesSpy).toHaveBeenCalledTimes(1);
    expect(pagesSpy.mock.calls[0][1].chapterId).toBe("ch_2");
    expect(host.querySelector('[data-testid="ebook-toc-item-2"]')?.classList.contains("is-active")).toBe(true);

    // chapterId prop 变化时自动跳转到 ch_3
    await act(async () => {
      root.render(<EbookReader enid="eb_jump" chapterId="ch_3" />);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(pagesSpy).toHaveBeenCalledTimes(2);
    expect(pagesSpy.mock.calls[1][1].chapterId).toBe("ch_3");
    expect(host.querySelector('[data-testid="ebook-toc-item-3"]')?.classList.contains("is-active")).toBe(true);
  });

  it("shows SelectionToolbar on SVG text selection (>=2 chars) and creates ebook highlight with exact fields", async () => {
    const origIO = globalThis.IntersectionObserver;
    (globalThis as unknown as Record<string, unknown>).IntersectionObserver = undefined;
    try {
      const chapters: EbookChapter[] = [
        { chapterId: "ch_intro", title: "导论 · 认知框架", index: 0, level: 1 },
        { chapterId: "ch_core", title: "核心章 · 复利学习", index: 1, level: 1 },
      ];

      vi.spyOn(api, "ebookInfo").mockResolvedValue({
        title: "认知跃迁",
        author: "李四",
        cover: "",
        chapters,
      });
      vi.spyOn(api, "ebookPages").mockResolvedValue({
        pages: [
          {
            svg: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 820 832"><text x="40" y="100">真正的高手都在构建可复用的知识体系</text></svg>',
            width: 820,
            height: 832,
          },
        ],
        isEnd: true,
        nextIndex: 1,
        cached: true,
      });
      const createHlSpy = vi.spyOn(api, "createHighlight").mockImplementation(async (body) => ({
        ...body,
        id: "hl_ebook_1",
        createdAt: 1700000000,
        updatedAt: 1700000000,
      }));
      const createActionSpy = vi.spyOn(api, "createAction").mockResolvedValue({
        id: "act_1",
        productEnid: "eb_sel",
        productTitle: "认知跃迁",
        lessonKind: "ebook",
        lessonEnid: "ch_core",
        lessonTitle: "核心章 · 复利学习",
        text: "构建可复用的知识体系",
        status: "open",
        createdAt: 1700000000,
      });

      await act(async () => {
        root.render(<EbookReader enid="eb_sel" chapterId="ch_core" />);
        await Promise.resolve();
        await Promise.resolve();
        await Promise.resolve();
      });

      const stage = host.querySelector('[data-testid="ebook-stage"]') as HTMLElement;
      const svgTextEl = stage.querySelector("text") as SVGTextElement | null;
      expect(svgTextEl).toBeTruthy();
      const textNode = svgTextEl!.firstChild!;
      expect(textNode).toBeTruthy();

      // 模拟在 SVG 阅读区选中 ≥2 字文本
      const mockSelection = (selectedText: string) => {
        const range = document.createRange();
        range.setStart(textNode, 0);
        range.setEnd(textNode, Math.min(selectedText.length, (textNode.textContent || "").length));
        range.getBoundingClientRect = () =>
          ({
            top: 240,
            bottom: 264,
            left: 300,
            right: 480,
            width: 180,
            height: 24,
            x: 300,
            y: 240,
            toJSON: () => ({}),
          }) as DOMRect;
        vi.spyOn(window, "getSelection").mockReturnValue({
          rangeCount: 1,
          isCollapsed: false,
          toString: () => selectedText,
          getRangeAt: () => range,
          removeAllRanges: vi.fn(),
        } as unknown as Selection);
      };

      mockSelection("构建可复用的知识体系");
      await act(async () => {
        stage.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
        await Promise.resolve();
      });

      // 弹出复用 SelectionToolbar 的轻纸浮条
      const toolbar = document.body.querySelector('[data-testid="selection-toolbar"]');
      expect(toolbar).toBeTruthy();

      // 点击天青色划线按钮 -> 调用 api.createHighlight 且字段正确
      const celadonBtn = document.body.querySelector('[data-testid="hl-color-celadon"]') as HTMLButtonElement;
      expect(celadonBtn).toBeTruthy();
      await act(async () => {
        celadonBtn.click();
        await Promise.resolve();
        await Promise.resolve();
      });

      expect(createHlSpy).toHaveBeenCalledTimes(1);
      expect(createHlSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          lessonKind: "ebook",
          productEnid: "eb_sel",
          productTitle: "认知跃迁",
          lessonEnid: "ch_core",
          lessonTitle: "核心章 · 复利学习",
          author: "李四",
          text: "构建可复用的知识体系",
          color: "celadon",
          note: "",
          isQuote: false,
        }),
      );
      expect(useAppStore.getState().toasts.some((t) => t.message.includes("已保存划线"))).toBe(true);

      // 通过 selectionchange 再次弹出浮条并测试「转行动」
      mockSelection("构建可复用的知识体系");
      await act(async () => {
        document.dispatchEvent(new Event("selectionchange"));
        await Promise.resolve();
      });
      const actionBtn = document.body.querySelector('[data-testid="sel-action-btn"]') as HTMLButtonElement;
      expect(actionBtn).toBeTruthy();
      await act(async () => {
        actionBtn.click();
        await Promise.resolve();
        await Promise.resolve();
      });
      expect(createActionSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          productEnid: "eb_sel",
          productTitle: "认知跃迁",
          lessonKind: "ebook",
          lessonEnid: "ch_core",
          lessonTitle: "核心章 · 复利学习",
          text: "构建可复用的知识体系",
        }),
      );

      // 再次弹出浮条并测试「问 AI」沿用 askAiWithSelection store 动作
      const askAiSpy = vi.spyOn(useAppStore.getState(), "askAiWithSelection");
      const openPosterSpy = vi.spyOn(useAppStore.getState(), "openPoster");
      mockSelection("构建可复用的知识体系");
      await act(async () => {
        document.dispatchEvent(new Event("selectionchange"));
        await Promise.resolve();
      });
      const askAiBtn = document.body.querySelector('[data-testid="sel-ai-btn"]') as HTMLButtonElement;
      expect(askAiBtn).toBeTruthy();
      await act(async () => {
        askAiBtn.click();
        await Promise.resolve();
      });
      expect(askAiSpy).toHaveBeenCalledWith("构建可复用的知识体系");
      expect(useAppStore.getState().companionOpen).toBe(true);
      expect(useAppStore.getState().companionTab).toBe("ai");

      // 再次弹出浮条并测试「收金句 / 做海报」沿用 openPoster store 动作
      mockSelection("构建可复用的知识体系");
      await act(async () => {
        document.dispatchEvent(new Event("selectionchange"));
        await Promise.resolve();
      });
      const posterBtn = document.body.querySelector('[data-testid="sel-poster-btn"]') as HTMLButtonElement;
      expect(posterBtn).toBeTruthy();
      await act(async () => {
        posterBtn.click();
        await Promise.resolve();
        await Promise.resolve();
      });
      expect(openPosterSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          text: "构建可复用的知识体系",
          productTitle: "认知跃迁",
          lessonTitle: "核心章 · 复利学习",
          author: "李四",
        }),
      );
    } finally {
      globalThis.IntersectionObserver = origIO;
    }
  });

  it("supports keyboard (ArrowRight/PageDown/ArrowLeft/PageUp) and floating side buttons in scroll mode", async () => {
    vi.spyOn(api, "ebookInfo").mockResolvedValue({
      title: "滚动翻屏测试书",
      author: "作者",
      cover: "",
      chapters: [
        { chapterId: "ch_0", title: "第一章", index: 0, level: 1 },
        { chapterId: "ch_1", title: "第二章", index: 1, level: 1 },
      ],
    });
    vi.spyOn(api, "ebookPages").mockImplementation(async (_enid, q) => ({
      pages: [
        { svg: `<svg viewBox="0 0 820 832"><text>${q.chapterId}-p1</text></svg>`, width: q.w, height: q.h },
      ],
      isEnd: true,
      nextIndex: 1,
      cached: true,
    }));

    await act(async () => {
      root.render(<EbookReader enid="eb_scroll_kb" />);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    const stage = host.querySelector('[data-testid="ebook-stage"]') as HTMLElement;
    Object.defineProperty(stage, "clientHeight", { value: 600, configurable: true });
    Object.defineProperty(stage, "scrollHeight", { value: 2400, configurable: true });
    stage.scrollTop = 0;

    // 预期步长: Math.max(240, Math.round(600 * 0.86)) = 516
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));
    });
    expect(stage.scrollTop).toBe(516);

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "PageDown", bubbles: true }));
    });
    expect(stage.scrollTop).toBe(1032);

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true }));
    });
    expect(stage.scrollTop).toBe(516);

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "PageUp", bubbles: true }));
    });
    expect(stage.scrollTop).toBe(0);

    // 悬浮侧边按钮在 scroll 模式下也可翻屏
    const nextBtn = host.querySelector('[data-testid="ebook-side-next"]') as HTMLButtonElement;
    const prevBtn = host.querySelector('[data-testid="ebook-side-prev"]') as HTMLButtonElement;
    expect(nextBtn).toBeTruthy();
    expect(prevBtn).toBeTruthy();
    await act(async () => {
      nextBtn.click();
    });
    expect(stage.scrollTop).toBe(516);
    await act(async () => {
      prevBtn.click();
    });
    expect(stage.scrollTop).toBe(0);

    // 组合输入 / aria-modal / 输入框内不拦截
    await act(async () => {
      window.dispatchEvent(
        new KeyboardEvent("keydown", { key: "ArrowRight", isComposing: true, bubbles: true }),
      );
    });
    expect(stage.scrollTop).toBe(0);
    // ArrowDown 不被劫持
    const arrowDownEv = new KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true, cancelable: true });
    window.dispatchEvent(arrowDownEv);
    expect(arrowDownEv.defaultPrevented).toBe(false);

    // 滚动到第二章顶部后按 ArrowLeft -> 回到第一章底部
    await act(async () => {
      (host.querySelector('[data-testid="ebook-toc-item-1"]') as HTMLButtonElement).click();
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(host.querySelector('[data-testid="ebook-toc-item-1"]')?.classList.contains("is-active")).toBe(true);
    stage.scrollTop = 0;
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true }));
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(host.querySelector('[data-testid="ebook-toc-item-0"]')?.classList.contains("is-active")).toBe(true);
    expect(stage.scrollTop).toBe(1800);
  });

  it("toggles between scroll and page mode via topbar button and persists preference", async () => {
    vi.spyOn(api, "ebookInfo").mockResolvedValue({
      title: "模式切换测试书",
      author: "作者",
      cover: "",
      chapters: [{ chapterId: "ch_0", title: "第一章", index: 0, level: 1 }],
    });
    vi.spyOn(api, "ebookPages").mockImplementation(async (_enid, q) => ({
      pages: [
        { svg: `<svg viewBox="0 0 820 832"><text>p1</text></svg>`, width: q.w, height: q.h },
        { svg: `<svg viewBox="0 0 820 832"><text>p2</text></svg>`, width: q.w, height: q.h },
      ],
      isEnd: true,
      nextIndex: 2,
      cached: true,
    }));

    await act(async () => {
      root.render(<EbookReader enid="eb_toggle_mode" />);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    const toggleBtn = host.querySelector('[data-testid="ebook-page-mode-btn"]') as HTMLButtonElement;
    expect(toggleBtn).toBeTruthy();
    expect(toggleBtn.textContent).toContain("上下滚动");
    expect(toggleBtn.getAttribute("aria-pressed")).toBe("false");
    expect(host.querySelectorAll('[data-testid="ebook-svg-page"]').length).toBe(2);

    await act(async () => {
      toggleBtn.click();
    });
    expect(toggleBtn.textContent).toContain("左右翻页");
    expect(toggleBtn.getAttribute("aria-pressed")).toBe("true");
    expect(host.querySelectorAll('[data-testid="ebook-svg-page"]').length).toBe(1);
    expect(window.localStorage.getItem("dedao-ebook-reader-prefs")).toContain('"pageMode":"page"');

    await act(async () => {
      toggleBtn.click();
    });
    expect(toggleBtn.textContent).toContain("上下滚动");
    expect(toggleBtn.getAttribute("aria-pressed")).toBe("false");
    expect(host.querySelectorAll('[data-testid="ebook-svg-page"]').length).toBe(2);
    expect(window.localStorage.getItem("dedao-ebook-reader-prefs")).toContain('"pageMode":"scroll"');
  });

  it("supports page mode keyboard (Arrows/PageUp/PageDown/Space/Shift+Space), click zones, and ignores drags/selections", async () => {
    window.localStorage.setItem(
      "dedao-ebook-reader-prefs",
      JSON.stringify({ pageMode: "page" }),
    );
    vi.spyOn(api, "ebookInfo").mockResolvedValue({
      title: "翻页交互测试书",
      author: "作者",
      cover: "",
      chapters: [
        { chapterId: "ch_0", title: "第一章", index: 0, level: 1 },
        { chapterId: "ch_1", title: "第二章", index: 1, level: 1 },
      ],
    });
    vi.spyOn(api, "ebookPages").mockImplementation(async (_enid, q) => ({
      pages: [
        { svg: `<svg viewBox="0 0 820 832"><text>${q.chapterId}-1</text></svg>`, width: q.w, height: q.h },
        { svg: `<svg viewBox="0 0 820 832"><text>${q.chapterId}-2</text></svg>`, width: q.w, height: q.h },
        { svg: `<svg viewBox="0 0 820 832"><text>${q.chapterId}-3</text></svg>`, width: q.w, height: q.h },
      ],
      isEnd: true,
      nextIndex: 3,
      cached: true,
    }));

    await act(async () => {
      root.render(<EbookReader enid="eb_page_ux" />);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    const pagerText = () => host.querySelector(".dd-ebook-pager")?.textContent || "";
    expect(pagerText()).toContain("1 / 3");

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));
    });
    expect(pagerText()).toContain("2 / 3");

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "PageDown", bubbles: true }));
    });
    expect(pagerText()).toContain("3 / 3");

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "PageUp", bubbles: true }));
    });
    expect(pagerText()).toContain("2 / 3");

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: " ", code: "Space", bubbles: true }));
    });
    expect(pagerText()).toContain("3 / 3");

    await act(async () => {
      window.dispatchEvent(
        new KeyboardEvent("keydown", { key: " ", code: "Space", shiftKey: true, bubbles: true }),
      );
    });
    expect(pagerText()).toContain("2 / 3");

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true }));
    });
    expect(pagerText()).toContain("1 / 3");

    // 点击区域测试（宽 1000px，left=0）
    const stage = host.querySelector('[data-testid="ebook-stage"]') as HTMLElement;
    stage.getBoundingClientRect = () =>
      ({ left: 0, right: 1000, width: 1000, top: 0, bottom: 800, height: 800, x: 0, y: 0, toJSON: () => ({}) }) as DOMRect;

    const clickAt = async (downX: number, upX: number, button = 0) => {
      await act(async () => {
        stage.dispatchEvent(new MouseEvent("mousedown", { clientX: downX, clientY: 300, button, bubbles: true }));
        stage.dispatchEvent(new MouseEvent("mouseup", { clientX: upX, clientY: 300, button, bubbles: true }));
        stage.dispatchEvent(new MouseEvent("click", { clientX: upX, clientY: 300, button, bubbles: true }));
      });
    };

    // 中间 40% 点击不翻页
    await clickAt(500, 500);
    expect(pagerText()).toContain("1 / 3");

    // 右侧 30% 点击下一页
    await clickAt(850, 850);
    expect(pagerText()).toContain("2 / 3");

    // 拖拽划选 (>6px) 不翻页
    await clickAt(820, 860);
    expect(pagerText()).toContain("2 / 3");

    // 存在非空文本选中时不翻页
    const dummyRange = {
      commonAncestorContainer: document.body,
      startContainer: document.body,
      getBoundingClientRect: () =>
        ({ top: 0, bottom: 0, left: 0, right: 0, width: 0, height: 0, x: 0, y: 0, toJSON: () => ({}) }) as DOMRect,
    } as unknown as Range;
    const selSpy = vi.spyOn(window, "getSelection").mockReturnValue({
      rangeCount: 1,
      isCollapsed: false,
      toString: () => "选中文本",
      getRangeAt: () => dummyRange,
    } as unknown as Selection);
    await clickAt(850, 850);
    expect(pagerText()).toContain("2 / 3");
    selSpy.mockRestore();

    // 左侧 30% 点击上一页
    await clickAt(120, 120);
    expect(pagerText()).toContain("1 / 3");

    // 在第二章第 1 页向左翻页 -> 回到第一章最后一页 (3 / 3)
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "j", bubbles: true }));
    });
    expect(pagerText()).toContain("2 / 3");
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "j", bubbles: true }));
    });
    expect(pagerText()).toContain("3 / 3");
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "j", bubbles: true }));
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(host.querySelector('[data-testid="ebook-toc-item-1"]')?.classList.contains("is-active")).toBe(true);
    expect(pagerText()).toContain("1 / 3");

    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "k", bubbles: true }));
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(host.querySelector('[data-testid="ebook-toc-item-0"]')?.classList.contains("is-active")).toBe(true);
    expect(pagerText()).toContain("3 / 3");
  });
});

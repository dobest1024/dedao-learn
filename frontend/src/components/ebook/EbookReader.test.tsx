// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type EbookChapter } from "../../api/client";
import { DEFAULT_SETTINGS, useAppStore } from "../../stores/app";
import { isReaderWidthPresetActive, LessonView } from "../reader/LessonView";
import { SettingsView } from "../settings/SettingsView";
import {
  computeEbookStageDims,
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
    vi.spyOn(api, "localSessions").mockResolvedValue([]);
    vi.spyOn(api, "downloads").mockResolvedValue([]);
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
});

// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type CourseDetail, type LessonDetail, type Product } from "../../api/client";
import { buildContentRoute, DEFAULT_SETTINGS, resolveContentBackTarget, useAppStore } from "../../stores/app";
import { decideReadingSync, usePlayerStore, type PlayerTrack } from "../../stores/player";
import { CommentBody } from "../companion/CommentBody";
import { resolveEbookEffectiveWidthMode } from "../ebook/EbookReader";
import { CourseOverviewView } from "../library/CourseOverviewView";
import { MiniPlayer } from "../player/MiniPlayer";
import { useReaderBridge } from "./bridge";
import { LessonView } from "./LessonView";
import { computeEffectiveReaderWidth } from "./readingLayout";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

function mkCourseProduct(overrides: Partial<Product> = {}): Product {
  return {
    enid: "c_econ",
    category: "bauhinia",
    title: "政经参考（年度日更）",
    author: "马江博",
    intro: "",
    cover: "",
    progress: 10,
    totalCount: 3,
    publishCount: 3,
    isFinished: false,
    remoteGroup: "",
    customGroup: "",
    pinned: false,
    lastStudiedAt: 0,
    kind: "course",
    inLibrary: true,
    ...overrides,
  } as Product;
}

function mkCourseDetail(product: Product): CourseDetail {
  return {
    product,
    intro: "",
    lecturer: { name: "马江博", title: "", avatar: "" },
    chapters: [
      {
        id: "",
        title: "",
        lessons: [1, 2, 3].map((n) => ({
          enid: `l${n}`,
          kind: "course" as const,
          title: `0${n} 第 ${n} 讲`,
          summary: "",
          orderNum: n,
          duration: 600,
          publishTime: 0,
          isRead: false,
          hasVideo: false,
          highlightCount: 0,
          audioCached: false,
          listenPosition: 0,
        })),
      },
    ],
  } as CourseDetail;
}

function mkLessonDetail(enid: string, listenPosition = 0): LessonDetail {
  return {
    lesson: {
      enid,
      kind: "course",
      title: `第 ${enid} 讲`,
      summary: "",
      orderNum: 3,
      duration: 900,
      publishTime: 0,
      isRead: false,
      hasVideo: false,
      highlightCount: 0,
      audioCached: false,
      listenPosition,
    },
    productEnid: "c_econ",
    productTitle: "政经参考（年度日更）",
    author: "马江博",
    blocks: [{ type: "paragraph", text: "看清本质，才能做出判断。" }],
    audio: { src: "/api/media?u=https%3A%2F%2Fcdn.example.com%2Fa.mp3", duration: 900, title: `第 ${enid} 讲` },
    prevEnid: "l2",
  } as LessonDetail;
}

function mkTrack(enid: string, listenPosition = 0): PlayerTrack {
  return {
    enid,
    kind: "course",
    title: `第 ${enid} 讲`,
    productEnid: "c_econ",
    productTitle: "政经参考（年度日更）",
    src: `/api/media?u=https%3A%2F%2Fcdn.example.com%2F${enid}.mp3`,
    duration: 900,
    resumePosition: listenPosition,
  };
}

describe("阅读页可读性：版心自适应 / 专注模式 / 返回目标 / 留言折叠 / 播放器同步", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    window.localStorage.clear();
    usePlayerStore.getState().close();
    usePlayerStore.setState({ readingTrack: null, queue: [] });
    useReaderBridge.setState({ detail: null, loading: false, highlights: [], focusReq: null });
    useAppStore.setState({
      booting: false,
      loggedIn: true,
      route: { view: "catalog" },
      prevRoute: null,
      activeCourseEnid: null,
      activeCourseKind: null,
      activeCourseFromCatalog: false,
      sidebarCollapsed: false,
      sidebarBeforeFocus: null,
      focusAutoCollapse: true,
      outlineCollapsed: false,
      companionOpen: false,
      toasts: [],
      settings: { ...DEFAULT_SETTINGS },
    });
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => root.unmount());
    host.remove();
    vi.restoreAllMocks();
  });

  it("computes effective reader width for companion open/closed × saved width", () => {
    // 「全面撑开」(readerWidth === 0)：无论伴读栏是否打开，都真正撑满容器（maxWidth: null）
    expect(computeEffectiveReaderWidth(0, true, 18)).toEqual({ maxWidth: null, isFull: true, autoNarrowed: false });
    expect(computeEffectiveReaderWidth(0, false, 18)).toEqual({ maxWidth: null, isFull: true, autoNarrowed: false });
    expect(computeEffectiveReaderWidth(0, false, 22)).toEqual({ maxWidth: null, isFull: true, autoNarrowed: false });
    // 显式版心无论伴读栏开关都原样使用
    expect(computeEffectiveReaderWidth(680, true, 18)).toEqual({ maxWidth: 680, isFull: false, autoNarrowed: false });
    expect(computeEffectiveReaderWidth(820, false, 18).maxWidth).toBe(820);
    // 电子书：无论伴读栏开关均尊重所选版心模式，全面撑开不再退回 standard
    expect(resolveEbookEffectiveWidthMode("full", true)).toBe("full");
    expect(resolveEbookEffectiveWidthMode("full", false)).toBe("full");
    expect(resolveEbookEffectiveWidthMode("wide", true)).toBe("wide");
  });

  it("keeps full width genuinely unbounded in LessonView regardless of companion state", async () => {
    useAppStore.setState({
      settings: { ...DEFAULT_SETTINGS, readerWidth: 0 },
      companionOpen: true,
      route: { view: "lesson", kind: "course", enid: "l3", productEnid: "c_econ", fromCatalog: false },
    });
    vi.spyOn(api, "lesson").mockResolvedValue(mkLessonDetail("l3"));
    vi.spyOn(api, "highlights").mockResolvedValue({ list: [], total: 0 });
    await act(async () => {
      root.render(<LessonView kind="course" enid="l3" hasOutlinePane courseInLibrary courseCategory="bauhinia" />);
      await Promise.resolve();
      await Promise.resolve();
    });
    const stage = host.querySelector('[data-testid="lesson-stage"]') as HTMLElement;
    expect(stage.style.maxWidth).toBe("none");
    expect(stage.classList.contains("is-full")).toBe(true);
    expect(stage.getAttribute("data-auto-narrowed")).toBeNull();
    expect(useAppStore.getState().settings.readerWidth).toBe(0);

    await act(async () => {
      useAppStore.setState({ companionOpen: false, settings: { ...DEFAULT_SETTINGS, readerWidth: 0, readerFontSize: 20 } });
    });
    expect(stage.style.maxWidth).toBe("none");
    expect(stage.classList.contains("is-full")).toBe(true);
  });

  it("collapses the sidebar on entering reading views and restores the previous state on leaving", () => {
    const { navigate } = useAppStore.getState();
    navigate({ view: "library", category: "bauhinia" });
    expect(useAppStore.getState().sidebarCollapsed).toBe(false);

    navigate({ view: "lesson", kind: "course", enid: "l1", productEnid: "c_econ" });
    expect(useAppStore.getState().sidebarCollapsed).toBe(true);
    expect(useAppStore.getState().sidebarBeforeFocus).toBe(false);

    // 阅读中切讲不重复记忆；用户手动展开则尊重到离开为止
    navigate({ view: "lesson", kind: "course", enid: "l2", productEnid: "c_econ" });
    useAppStore.getState().toggleSidebar();
    expect(useAppStore.getState().sidebarCollapsed).toBe(false);
    navigate({ view: "lesson", kind: "course", enid: "l3", productEnid: "c_econ" });
    expect(useAppStore.getState().sidebarCollapsed).toBe(false);

    navigate({ view: "library", category: "bauhinia" });
    expect(useAppStore.getState().sidebarCollapsed).toBe(false);
    expect(useAppStore.getState().sidebarBeforeFocus).toBeNull();

    // 用户原本就是折叠：离开后仍保持折叠
    useAppStore.setState({ sidebarCollapsed: true });
    navigate({ view: "ebookReader", enid: "eb1" });
    expect(useAppStore.getState().sidebarCollapsed).toBe(true);
    navigate({ view: "stats" });
    expect(useAppStore.getState().sidebarCollapsed).toBe(true);

    // 关闭「阅读时自动收起侧栏」后不再自动收起
    useAppStore.setState({ sidebarCollapsed: false });
    useAppStore.getState().setFocusAutoCollapse(false);
    expect(window.localStorage.getItem("dedao-focus-auto-collapse")).toBe("0");
    navigate({ view: "lesson", kind: "course", enid: "l1", productEnid: "c_econ" });
    expect(useAppStore.getState().sidebarCollapsed).toBe(false);
  });

  it("persists the outline toggle from the reading top bar", async () => {
    useAppStore.setState({
      route: { view: "lesson", kind: "course", enid: "l3", productEnid: "c_econ", fromCatalog: false },
    });
    vi.spyOn(api, "lesson").mockResolvedValue(mkLessonDetail("l3"));
    vi.spyOn(api, "highlights").mockResolvedValue({ list: [], total: 0 });
    await act(async () => {
      root.render(<LessonView kind="course" enid="l3" hasOutlinePane courseInLibrary courseCategory="bauhinia" />);
      await Promise.resolve();
      await Promise.resolve();
    });
    const btn = host.querySelector('[data-testid="toggle-outline-btn"]') as HTMLButtonElement;
    expect(btn).toBeTruthy();
    await act(async () => btn.click());
    expect(useAppStore.getState().outlineCollapsed).toBe(true);
    expect(window.localStorage.getItem("dedao-outline-collapsed")).toBe("1");
    await act(async () => btn.click());
    expect(useAppStore.getState().outlineCollapsed).toBe(false);
  });

  it("does not leak fromCatalog: owned course opened from the library shows 返回书房", async () => {
    const { navigate } = useAppStore.getState();
    // 先在官方全库浏览同一课程并进入单讲
    navigate({ view: "catalog" });
    navigate(buildContentRoute({ enid: "c_econ", kind: "course", fromCatalog: true }));
    navigate({ view: "lesson", kind: "course", enid: "l1", productEnid: "c_econ" });
    expect(useAppStore.getState().route.fromCatalog).toBe(true);

    // 从统计 / ⌘K 等非全库入口直接打开同一课程单讲：不应继承 fromCatalog
    navigate({ view: "stats" });
    navigate({ view: "lesson", kind: "course", enid: "l3", productEnid: "c_econ" });
    expect(useAppStore.getState().route.fromCatalog).toBe(false);

    // 从书房打开已购课程
    navigate({ view: "library", category: "bauhinia" });
    navigate(buildContentRoute({ enid: "c_econ", kind: "course", category: "bauhinia" }));
    expect(useAppStore.getState().route.fromCatalog).toBe(false);

    vi.spyOn(api, "patchProduct").mockResolvedValue(mkCourseProduct());
    await act(async () => {
      root.render(<CourseOverviewView detail={mkCourseDetail(mkCourseProduct())} />);
    });
    const back = host.querySelector('[data-testid="back-to-library-btn"]') as HTMLButtonElement;
    expect(back?.textContent).toContain("返回书房");
    expect(host.querySelector('[data-testid="back-to-catalog-btn"]')).toBeNull();
    await act(async () => back.click());
    expect(useAppStore.getState().route).toMatchObject({ view: "library", category: "bauhinia" });

    // 已购课程即使带着 fromCatalog 也一律返回书房；听书返回听书书架；未购才返回官方全库
    expect(resolveContentBackTarget({ fromCatalog: true, inLibrary: true, category: "bauhinia" }).label).toBe("返回书房");
    expect(resolveContentBackTarget({ fromCatalog: false, kind: "odob" }).label).toBe("返回听书书架");
    expect(resolveContentBackTarget({ fromCatalog: true, inLibrary: false }).label).toBe("返回官方全库");
  });

  it("shows 返回书房 in the LessonView top bar for an owned course even when route says fromCatalog", async () => {
    useAppStore.setState({
      route: { view: "lesson", kind: "course", enid: "l3", productEnid: "c_econ", fromCatalog: true },
    });
    vi.spyOn(api, "lesson").mockResolvedValue(mkLessonDetail("l3"));
    vi.spyOn(api, "highlights").mockResolvedValue({ list: [], total: 0 });
    await act(async () => {
      root.render(<LessonView kind="course" enid="l3" hasOutlinePane courseInLibrary courseCategory="bauhinia" />);
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(host.querySelector('[data-testid="back-to-library-btn"]')?.textContent).toContain("返回书房");
    expect(host.textContent).not.toContain("返回官方全库");
  });

  it("folds long comments to 5 lines with 展开 / 收起", async () => {
    const long = "这是一条很长的留言。".repeat(20);
    await act(async () => {
      root.render(
        <div>
          <CommentBody text={long} testId="cb-long" />
          <CommentBody text="短留言" testId="cb-short" />
        </div>,
      );
    });
    const body = host.querySelector('[data-testid="cb-long"]') as HTMLElement;
    expect(body.classList.contains("is-clamped")).toBe(true);
    expect(body.getAttribute("data-clamp-lines")).toBe("5");
    const toggle = host.querySelector('[data-testid="cb-long-toggle"]') as HTMLButtonElement;
    expect(toggle.textContent).toBe("展开");
    await act(async () => toggle.click());
    expect(body.classList.contains("is-clamped")).toBe(false);
    expect(toggle.textContent).toBe("收起");
    expect(host.querySelector('[data-testid="cb-short-toggle"]')).toBeNull();
  });

  it("syncs the player to the lesson being read only when paused/idle, never interrupting playback", async () => {
    expect(decideReadingSync(null, false, false, mkTrack("l3"))).toBe("load");
    expect(decideReadingSync(mkTrack("l1"), false, false, mkTrack("l3"))).toBe("load");
    expect(decideReadingSync(mkTrack("l1"), true, false, mkTrack("l3"))).toBe("keep");
    expect(decideReadingSync(mkTrack("l1"), false, true, mkTrack("l3"))).toBe("keep");
    expect(decideReadingSync(mkTrack("l3"), true, false, mkTrack("l3"))).toBe("same");

    // 暂停在 01：打开 03 时切曲目、不自动播放、进度用 03 的 listenPosition
    usePlayerStore.getState().loadLesson(mkTrack("l1"), { autoPlay: false });
    expect(usePlayerStore.getState().syncReadingTrack(mkTrack("l3", 120))).toBe("load");
    let st = usePlayerStore.getState();
    expect(st.lesson?.enid).toBe("l3");
    expect(st.playing).toBe(false);
    expect(st.currentTime).toBe(120);

    // 正在播放 01：打开 03 时保持播放，播放条标注「正在播放：其他讲」并可「切到本讲」
    usePlayerStore.getState().loadLesson(mkTrack("l1"), { autoPlay: false });
    usePlayerStore.setState({ playing: true, currentTime: 30 });
    expect(usePlayerStore.getState().syncReadingTrack(mkTrack("l3", 0))).toBe("keep");
    st = usePlayerStore.getState();
    expect(st.lesson?.enid).toBe("l1");
    expect(st.playing).toBe(true);
    expect(st.readingTrack?.enid).toBe("l3");

    useAppStore.setState({ route: { view: "lesson", kind: "course", enid: "l3", productEnid: "c_econ" } });
    await act(async () => {
      root.render(<MiniPlayer />);
    });
    expect(host.querySelector('[data-testid="mini-player-other-tag"]')?.textContent).toBe("正在播放：其他讲");
    const switchBtn = host.querySelector('[data-testid="mini-player-switch-btn"]') as HTMLButtonElement;
    expect(switchBtn?.textContent).toBe("切到本讲");
    await act(async () => switchBtn.click());
    expect(usePlayerStore.getState().lesson?.enid).toBe("l3");
    expect(host.querySelector('[data-testid="mini-player-other-tag"]')).toBeNull();
  });

  it("silences auto-read failure toasts, ignores playerCurrentTime ticks, and surfaces manual mark-read errors with rollback", async () => {
    const origIO = globalThis.IntersectionObserver;
    let observerCount = 0;
    let triggerIntersect: ((isIntersecting: boolean) => void) | null = null;

    class MockIntersectionObserver {
      cb: IntersectionObserverCallback;
      constructor(cb: IntersectionObserverCallback) {
        observerCount += 1;
        this.cb = cb;
        triggerIntersect = (isIntersecting: boolean) => {
          this.cb(
            [{ isIntersecting } as IntersectionObserverEntry],
            this as unknown as IntersectionObserver,
          );
        };
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    }

    (globalThis as Record<string, unknown>).IntersectionObserver = MockIntersectionObserver;
    try {
      useAppStore.setState({
        route: { view: "lesson", kind: "course", enid: "l3", productEnid: "c_econ", fromCatalog: false },
        toasts: [],
      });
      usePlayerStore.getState().loadLesson(mkTrack("l3", 0), { autoPlay: false });
      vi.spyOn(api, "lesson").mockResolvedValue(mkLessonDetail("l3", 0));
      vi.spyOn(api, "highlights").mockResolvedValue({ list: [], total: 0 });
      const saveSpy = vi
        .spyOn(api, "saveProgress")
        .mockRejectedValueOnce(new Error("silent-fail"))
        .mockRejectedValueOnce(new Error("manual-fail"))
        .mockResolvedValueOnce({ ok: true } as unknown as Awaited<ReturnType<typeof api.saveProgress>>);

      await act(async () => {
        root.render(<LessonView kind="course" enid="l3" hasOutlinePane courseInLibrary courseCategory="bauhinia" />);
        await Promise.resolve();
        await Promise.resolve();
      });

      const scrollEl = host.querySelector(".dd-lesson-scroll") as HTMLElement;
      expect(scrollEl).toBeTruthy();
      Object.defineProperty(scrollEl, "scrollTop", { value: 120, configurable: true });
      expect(observerCount).toBe(1);

      // 1) Silent auto-read fails -> no error toast
      await act(async () => {
        triggerIntersect?.(true);
        await Promise.resolve();
        await Promise.resolve();
      });
      expect(saveSpy).toHaveBeenCalledTimes(1);
      expect(useAppStore.getState().toasts).toHaveLength(0);

      // 2) Advancing player currentTime must NOT recreate IntersectionObserver or re-fire saveProgress
      await act(async () => {
        usePlayerStore.setState({ currentTime: 10 });
      });
      await act(async () => {
        usePlayerStore.setState({ currentTime: 25 });
      });
      await act(async () => {
        usePlayerStore.setState({ currentTime: 42.8 });
      });
      expect(observerCount).toBe(1);
      expect(saveSpy).toHaveBeenCalledTimes(1);

      // 3) Manual click fails -> emits error toast and keeps button unmarked (rollback)
      const readBtn = host.querySelector<HTMLButtonElement>(".dd-read-pill")!;
      expect(readBtn.textContent).toContain("标记为已读");
      await act(async () => {
        readBtn.click();
        await Promise.resolve();
        await Promise.resolve();
      });
      expect(saveSpy).toHaveBeenCalledTimes(2);
      expect(
        useAppStore.getState().toasts.some((t) => t.kind === "error" && t.message === "学完状态保存失败，请重试"),
      ).toBe(true);
      expect(readBtn.textContent).toContain("标记为已读");

      // 4) Manual retry succeeds with live currentTime (42) from player store
      await act(async () => {
        readBtn.click();
        await Promise.resolve();
        await Promise.resolve();
      });
      expect(saveSpy).toHaveBeenCalledTimes(3);
      expect(saveSpy.mock.calls[2][2]).toMatchObject({ position: 42, read: true });
      expect(readBtn.textContent).toContain("已读");
    } finally {
      (globalThis as Record<string, unknown>).IntersectionObserver = origIO;
    }
  });
});

// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type CourseDetail } from "../../api/client";
import { DEFAULT_SETTINGS, useAppStore } from "../../stores/app";
import { useReaderBridge } from "../reader/bridge";
import { CourseOutlinePane } from "./CourseOutlinePane";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

function mkAutoRefreshedCourseDetail(newLessonCount: number, catalogAutoRefreshed = true): CourseDetail {
  return {
    product: {
      enid: "crs_serial",
      category: "bauhinia",
      title: "年度日更前沿课",
      author: "专栏作者",
      intro: "持续连载更新",
      cover: "",
      progress: 50,
      totalCount: 50,
      publishCount: 4,
      isFinished: false,
      remoteGroup: "",
      customGroup: "",
      pinned: false,
      inLibrary: true,
      lastStudiedAt: 1710000000,
      kind: "course",
    },
    intro: "持续连载更新课程介绍",
    lecturer: { name: "专栏作者", title: "学者", avatar: "" },
    catalogAutoRefreshed,
    newLessonCount,
    chapters: [
      {
        id: "ch1",
        title: "第一章",
        lessons: [
          {
            enid: "l1",
            kind: "course",
            title: "第 1 讲：旧讲次一",
            summary: "",
            orderNum: 1,
            duration: 600,
            publishTime: 1700000000,
            isRead: true,
            hasVideo: false,
            highlightCount: 0,
            audioCached: false,
            contentCached: true,
            listenPosition: 0,
          },
          {
            enid: "l2",
            kind: "course",
            title: "第 2 讲：旧讲次二",
            summary: "",
            orderNum: 2,
            duration: 610,
            publishTime: 1700086400,
            isRead: true,
            hasVideo: false,
            highlightCount: 0,
            audioCached: false,
            contentCached: true,
            listenPosition: 0,
          },
          {
            enid: "l3",
            kind: "course",
            title: "第 3 讲：最新更新讲次一",
            summary: "",
            orderNum: 3,
            duration: 620,
            publishTime: 1700172800,
            isRead: false,
            hasVideo: false,
            highlightCount: 0,
            audioCached: false,
            contentCached: false,
            listenPosition: 0,
          },
          {
            enid: "l4",
            kind: "course",
            title: "第 4 讲：最新更新讲次二",
            summary: "",
            orderNum: 4,
            duration: 630,
            publishTime: 1700259200,
            isRead: false,
            hasVideo: false,
            highlightCount: 0,
            audioCached: false,
            contentCached: false,
            listenPosition: 0,
          },
        ],
      },
    ],
  };
}

describe("CourseOutlinePane auto-refresh toast and lesson display", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    useReaderBridge.setState({ detail: null, loading: false, highlights: [], focusReq: null });
    useAppStore.setState({
      booting: false,
      loggedIn: true,
      route: { view: "course", enid: "crs_serial" },
      prevRoute: null,
      activeCourseEnid: "crs_serial",
      activeCourseKind: "course",
      activeCourseFromCatalog: false,
      companionOpen: false,
      commandOpen: false,
      loginModalOpen: false,
      toasts: [],
      settings: { ...DEFAULT_SETTINGS },
    });
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(async () => {
    await act(async () => {
      root.unmount();
    });
    host.remove();
    vi.restoreAllMocks();
  });

  it("does not publish a late course after switching outlines", async () => {
    const a = mkAutoRefreshedCourseDetail(2);
    const b = mkAutoRefreshedCourseDetail(0);
    b.product.enid = "b";
    let finish!: (v: CourseDetail) => void;
    vi.spyOn(api, "course").mockImplementationOnce(() => new Promise<CourseDetail>((resolve) => { finish = resolve; })).mockResolvedValue(b);
    vi.spyOn(api, "coursePrefetchStatus").mockResolvedValue({ enid: "b", status: "idle", cachedLessons: 0, totalLessons: 4, doneLessonEnids: [] });
    const loaded = vi.fn();
    await act(async () => root.render(<CourseOutlinePane courseEnid="crs_serial" onLoaded={loaded} width={280} />));
    await act(async () => root.render(<CourseOutlinePane courseEnid="b" onLoaded={loaded} width={280} />));
    await act(async () => finish(a));
    expect(loaded).toHaveBeenCalledTimes(1);
    expect(loaded).toHaveBeenCalledWith(b);
    expect(useAppStore.getState().toasts).toHaveLength(0);
  });

  it("shows toast with new lesson count and renders newly added lessons when catalogAutoRefreshed=true", async () => {
    const detail = mkAutoRefreshedCourseDetail(2, true);
    vi.spyOn(api, "course").mockResolvedValue(detail);
    const prefetchSpy = vi.spyOn(api, "coursePrefetchStatus").mockResolvedValue({
      enid: "crs_serial",
      status: "idle",
      cachedLessons: 2,
      totalLessons: 4,
      doneLessonEnids: ["l1", "l2"],
    });

    await act(async () => {
      root.render(<CourseOutlinePane courseEnid="crs_serial" width={280} />);
    });
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });

    const outlineText = host.querySelector('[data-testid="course-outline-pane"]')?.textContent || "";
    expect(outlineText).toContain("第 3 讲：最新更新讲次一");
    expect(outlineText).toContain("第 4 讲：最新更新讲次二");
    expect(outlineText).toContain("已存 2/4 讲文稿");
    expect(prefetchSpy).toHaveBeenCalledWith("crs_serial");

    const toasts = useAppStore.getState().toasts;
    expect(toasts.some((t) => t.message === "目录已自动更新，新增 2 讲" && t.kind === "success")).toBe(true);
  });

  it("does not show auto-refresh toast when newLessonCount is 0", async () => {
    const detail = mkAutoRefreshedCourseDetail(0, true);
    vi.spyOn(api, "course").mockResolvedValue(detail);
    vi.spyOn(api, "coursePrefetchStatus").mockResolvedValue({
      enid: "crs_serial",
      status: "idle",
      cachedLessons: 2,
      totalLessons: 4,
      doneLessonEnids: ["l1", "l2"],
    });

    await act(async () => {
      root.render(<CourseOutlinePane courseEnid="crs_serial" width={280} />);
    });
    await act(async () => {
      await Promise.resolve();
    });

    expect(useAppStore.getState().toasts).toHaveLength(0);
  });

  it("does not clear the new course's prefetchBusy when a stale course prefetch finishes", async () => {
    const a = mkAutoRefreshedCourseDetail(0, false);
    const b = mkAutoRefreshedCourseDetail(0, false);
    b.product.enid = "crs_next";

    vi.spyOn(api, "course").mockImplementation(async (enid) => (enid === "crs_next" ? b : a));
    vi.spyOn(api, "coursePrefetchStatus").mockImplementation(async (enid) => ({
      enid,
      status: "idle",
      cachedLessons: 1,
      totalLessons: 2,
      doneLessonEnids: ["l1"],
    }));

    let resolveA!: (v: Awaited<ReturnType<typeof api.startCoursePrefetch>>) => void;
    let resolveB!: (v: Awaited<ReturnType<typeof api.startCoursePrefetch>>) => void;
    vi.spyOn(api, "startCoursePrefetch")
      .mockImplementationOnce(() => new Promise((r) => { resolveA = r; }))
      .mockImplementationOnce(() => new Promise((r) => { resolveB = r; }));

    await act(async () => {
      root.render(<CourseOutlinePane courseEnid="crs_serial" width={280} />);
    });
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });

    // Trigger prefetch on course A (in-flight)
    const btnA = host.querySelector<HTMLButtonElement>('[data-testid="course-prefetch-btn"]')!;
    await act(async () => {
      btnA.click();
    });
    expect(btnA.disabled).toBe(true);

    // Switch to course B and start prefetch on course B (in-flight)
    await act(async () => {
      root.render(<CourseOutlinePane courseEnid="crs_next" width={280} />);
    });
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    const btnB = host.querySelector<HTMLButtonElement>('[data-testid="course-prefetch-btn"]')!;
    expect(btnB.disabled).toBe(false);
    await act(async () => {
      btnB.click();
    });
    expect(btnB.disabled).toBe(true);

    // Course A's stale prefetch resolves -> must NOT unlock course B's prefetchBusy
    await act(async () => {
      resolveA({
        enid: "crs_serial",
        status: "running",
        cachedLessons: 1,
        totalLessons: 2,
        doneLessonEnids: ["l1"],
      });
      await Promise.resolve();
    });
    expect(host.querySelector<HTMLButtonElement>('[data-testid="course-prefetch-btn"]')!.disabled).toBe(true);

    // Course B's own prefetch resolves -> now unlocks properly
    await act(async () => {
      resolveB({
        enid: "crs_next",
        status: "running",
        cachedLessons: 1,
        totalLessons: 2,
        doneLessonEnids: ["l1"],
      });
      await Promise.resolve();
    });
    expect(host.querySelector<HTMLButtonElement>('[data-testid="course-prefetch-btn"]')!.disabled).toBe(false);
  });
});

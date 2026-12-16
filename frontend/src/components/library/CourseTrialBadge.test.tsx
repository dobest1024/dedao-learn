// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type CourseDetail } from "../../api/client";
import { DEFAULT_SETTINGS, useAppStore } from "../../stores/app";
import { useReaderBridge } from "../reader/bridge";
import { CourseOutlinePane } from "./CourseOutlinePane";
import { CourseOverviewView } from "./CourseOverviewView";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

function mkCourseDetail(inLibrary: boolean, isFreeTry: boolean): CourseDetail {
  return {
    product: {
      enid: inLibrary ? "crs_bought" : "crs_public",
      category: "bauhinia",
      title: inLibrary ? "马江博·政经参考（年度日更）" : "未购广场试读课",
      author: "马江博",
      intro: "课程简介",
      cover: "",
      progress: 0,
      totalCount: 2,
      publishCount: 2,
      isFinished: false,
      remoteGroup: "",
      customGroup: "",
      pinned: false,
      inLibrary,
      lastStudiedAt: 0,
      kind: "course",
    },
    intro: "课程详细介绍",
    lecturer: { name: "马江博", title: "经济学者", avatar: "" },
    chapters: [
      {
        id: "ch1",
        title: "第一章",
        lessons: [
          {
            enid: "l1",
            kind: "course",
            title: "第 1 讲：发刊词",
            summary: "",
            orderNum: 1,
            duration: 600,
            publishTime: 1700000000,
            isRead: false,
            isFreeTry,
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

describe("Purchased vs unpurchased trial badge display", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    useReaderBridge.setState({ detail: null, loading: false, highlights: [], focusReq: null });
    useAppStore.setState({
      booting: false,
      loggedIn: true,
      route: { view: "course", enid: "crs_bought" },
      prevRoute: null,
      activeCourseEnid: "crs_bought",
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

  it("does not render 试读 badge or 立即试读 CTA for purchased course (inLibrary=true)", async () => {
    const detail = mkCourseDetail(true, true);
    vi.spyOn(api, "course").mockResolvedValue(detail);
    vi.spyOn(api, "coursePrefetchStatus").mockResolvedValue({
      enid: detail.product.enid,
      status: "idle",
      cachedLessons: 0,
      totalLessons: 1,
      doneLessonEnids: [],
    });

    await act(async () => {
      root.render(
        <div>
          <CourseOutlinePane courseEnid={detail.product.enid} width={280} />
          <CourseOverviewView detail={detail} />
        </div>,
      );
    });
    await act(async () => {
      await Promise.resolve();
    });

    const outlineText = host.querySelector('[data-testid="course-outline-pane"]')?.textContent || "";
    expect(outlineText).toContain("第 1 讲：发刊词");
    expect(outlineText).not.toContain("试读");

    expect(host.textContent).toContain("推荐继续");
    expect(host.textContent).toContain("开始学习");
    expect(host.textContent).not.toContain("免费试读 / 试听");
    expect(host.textContent).not.toContain("立即试读");
  });

  it("renders 试读 badge and 立即试读 CTA for unpurchased trial course (inLibrary=false)", async () => {
    const detail = mkCourseDetail(false, true);
    vi.spyOn(api, "course").mockResolvedValue(detail);
    vi.spyOn(api, "coursePrefetchStatus").mockResolvedValue({
      enid: detail.product.enid,
      status: "idle",
      cachedLessons: 0,
      totalLessons: 1,
      doneLessonEnids: [],
    });

    await act(async () => {
      root.render(
        <div>
          <CourseOutlinePane courseEnid={detail.product.enid} width={280} />
          <CourseOverviewView detail={detail} />
        </div>,
      );
    });
    await act(async () => {
      await Promise.resolve();
    });

    const outlineText = host.querySelector('[data-testid="course-outline-pane"]')?.textContent || "";
    expect(outlineText).toContain("第 1 讲：发刊词");
    expect(outlineText).toContain("试读");

    expect(host.textContent).toContain("免费试读 / 试听");
    expect(host.textContent).toContain("立即试读");
  });
});

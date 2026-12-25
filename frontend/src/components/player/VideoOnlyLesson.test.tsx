// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type LessonDetail } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { trackFromDetail, usePlayerStore } from "../../stores/player";
import { CompanionPlayer, resetVideoHealCache } from "./CompanionPlayer";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

const HLS_SRC = "/api/media?u=https%3A%2F%2Fmediacdn.umiwi.com%2Fddmedia%2Fhls%2F720.m3u8";

function videoOnlyDetail(overrides: Partial<LessonDetail["lesson"]> = {}): LessonDetail {
  return {
    lesson: {
      enid: "qzNakylrn9WVaZWa0zJ7DOop10vZwL",
      kind: "course",
      title: "AI 学习圈 · DRM 视频讲",
      summary: "",
      orderNum: 1,
      publishTime: 0,
      duration: 1896,
      isRead: false,
      hasVideo: true,
      highlightCount: 0,
      audioCached: false,
      listenPosition: 0,
      ...overrides,
    },
    productEnid: "prod_ai_circle",
    productTitle: "AI 学习圈",
    author: "得到",
    blocks: [{ type: "paragraph", text: "视频课文稿。" }],
    audio: undefined,
    video: { src: HLS_SRC },
  } as LessonDetail;
}

let container: HTMLDivElement;
let root: Root;

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await new Promise((r) => setTimeout(r, 10));
  });
}

beforeEach(() => {
  resetVideoHealCache();
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
  useAppStore.setState({ route: { view: "home" }, toasts: [] });
  usePlayerStore.setState({
    lesson: null,
    readingTrack: null,
    queue: [],
    currentTime: 0,
    duration: 0,
    playing: false,
    loading: false,
    error: null,
  });
  vi.spyOn(api, "saveProgress").mockResolvedValue(undefined as never);
  vi.spyOn(api, "pulse").mockResolvedValue(undefined as never);
});

afterEach(() => {
  act(() => {
    root.unmount();
  });
  container.remove();
  vi.restoreAllMocks();
});

describe("video-only lesson (AI 学习圈 / DRM)", () => {
  it("trackFromDetail returns null without audio stream or offline MP3", () => {
    expect(trackFromDetail(videoOnlyDetail())).toBeNull();
  });

  it("trackFromDetail returns a track once offline MP3 is cached", () => {
    const track = trackFromDetail(videoOnlyDetail({ audioCached: true }));
    expect(track).not.toBeNull();
    expect(track?.enid).toBe("qzNakylrn9WVaZWa0zJ7DOop10vZwL");
    expect(track?.duration).toBe(1896);
  });

  it("renders only the video card, no audio bar or phantom 音频加载失败", async () => {
    await act(async () => {
      root.render(<CompanionPlayer detail={videoOnlyDetail()} />);
    });
    await flush();
    expect(container.querySelector('[data-testid="lesson-video"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="companion-player"]')).toBeNull();
    expect(container.textContent).not.toContain("音频加载失败");
    expect(usePlayerStore.getState().readingTrack).toBeNull();
  });

  it("auto-refreshes an expired video signature once, then offers manual retry", async () => {
    const freshSrc = "/api/media?u=https%3A%2F%2Fmediacdn.umiwi.com%2Fddmedia%2Fhls%2F720.m3u8%3Fauth%3Dnew";
    const lessonSpy = vi.spyOn(api, "lesson").mockResolvedValue({
      ...videoOnlyDetail(),
      video: { src: freshSrc },
    } as LessonDetail);

    await act(async () => {
      root.render(<CompanionPlayer detail={videoOnlyDetail()} />);
    });
    await flush();

    const fireError = async () => {
      const el = container.querySelector("video") as HTMLVideoElement;
      await act(async () => {
        el.dispatchEvent(new Event("error"));
      });
      await flush();
    };

    // 第 1 次失败：自动强制刷新详情换签名，不展示错误
    await fireError();
    expect(lessonSpy).toHaveBeenCalledTimes(1);
    expect(lessonSpy).toHaveBeenCalledWith("course", "qzNakylrn9WVaZWa0zJ7DOop10vZwL", true);
    expect(container.querySelector('[data-testid="video-retry-btn"]')).toBeNull();

    // 新签名仍失败：不再自动刷新，展示手动重试
    await fireError();
    expect(lessonSpy).toHaveBeenCalledTimes(1);
    expect(container.textContent).toContain("视频加载失败，播放签名可能已过期");
    const retry = container.querySelector('[data-testid="video-retry-btn"]') as HTMLButtonElement;
    expect(retry).not.toBeNull();

    await act(async () => {
      retry.click();
    });
    await flush();
    expect(lessonSpy).toHaveBeenCalledTimes(2);
    expect(container.querySelector('[data-testid="video-retry-btn"]')).toBeNull();
  });
});

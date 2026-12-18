// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type Highlight, type LessonDetail } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { usePlayerStore, type PlayerTrack } from "../../stores/player";
import { CompanionPlayer } from "./CompanionPlayer";
import { clearCaptureCacheForTest, MiniPlayer } from "./MiniPlayer";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

const SAMPLE_TRACK: PlayerTrack = {
  enid: "lesson-101",
  kind: "course",
  title: "机会成本与沉没成本",
  productEnid: "prod-1",
  productTitle: "经济学通识课",
  author: "薛兆丰",
  src: "",
  duration: 600,
  resumePosition: 0,
};

const SAMPLE_DETAIL: LessonDetail = {
  lesson: {
    enid: "lesson-101",
    kind: "course",
    title: "机会成本与沉没成本",
    summary: "",
    orderNum: 1,
    publishTime: 0,
    duration: 600,
    isRead: false,
    hasVideo: false,
    highlightCount: 0,
    audioCached: true,
    listenPosition: 0,
  },
  productEnid: "prod-1",
  productTitle: "经济学通识课",
  author: "薛兆丰",
  blocks: [
    { type: "paragraph", text: "开篇先讲一个日常生活中的选择困境。" },
    { type: "paragraph", text: "成本是放弃了的最大代价。沉没成本不是成本。" },
    { type: "paragraph", text: "最后总结如何在复杂决策中运用边际思维。" },
  ],
  audio: {
    src: "",
    duration: 600,
    title: "机会成本与沉没成本",
  },
};

let container: HTMLDivElement;
let root: Root;

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await new Promise((r) => setTimeout(r, 10));
  });
}

beforeEach(() => {
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
  clearCaptureCacheForTest();
  useAppStore.setState({
    route: { view: "home" },
    toasts: [],
  });
  usePlayerStore.setState({
    lesson: SAMPLE_TRACK,
    readingTrack: null,
    queue: [],
    currentTime: 245.5,
    duration: 600,
    playing: true,
    loading: false,
    error: null,
  });
});

afterEach(() => {
  act(() => {
    root.unmount();
  });
  container.remove();
  vi.restoreAllMocks();
});

describe("听课「此刻记一笔」CaptureMoment", () => {
  it("⌘B 触发保存且 audioTime 正确，并估算正文附近一句与弹 toast", async () => {
    const created: Highlight = {
      id: "hl-1",
      productEnid: "prod-1",
      productTitle: "经济学通识课",
      lessonEnid: "lesson-101",
      lessonKind: "course",
      lessonTitle: "机会成本与沉没成本",
      author: "薛兆丰",
      blockIndex: 1,
      startOffset: 0,
      endOffset: 11,
      text: "成本是放弃了的最大代价。",
      note: "",
      audioTime: 245.5,
      color: "amber",
      isQuote: true,
      createdAt: Date.now(),
      updatedAt: Date.now(),
    };

    const lessonSpy = vi.spyOn(api, "lesson").mockResolvedValue(SAMPLE_DETAIL);
    const createSpy = vi.spyOn(api, "createHighlight").mockResolvedValue(created);

    act(() => {
      root.render(<MiniPlayer />);
    });
    await flush();

    act(() => {
      window.dispatchEvent(
        new KeyboardEvent("keydown", { key: "b", metaKey: true, bubbles: true, cancelable: true }),
      );
    });
    await flush();

    expect(lessonSpy).toHaveBeenCalledWith("course", "lesson-101");
    expect(createSpy).toHaveBeenCalledTimes(1);
    expect(createSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        productEnid: "prod-1",
        productTitle: "经济学通识课",
        lessonKind: "course",
        lessonEnid: "lesson-101",
        lessonTitle: "机会成本与沉没成本",
        audioTime: 245.5,
        blockIndex: 1,
        isQuote: true,
      }),
    );
    expect(
      useAppStore
        .getState()
        .toasts.some((t) => t.message.includes("已记下此刻原声锚点，可在知识本/金句电台重听")),
    ).toBe(true);
    expect(document.querySelector('[data-testid="capture-moment-popover"]')).not.toBeNull();
  });

  it("点击 MiniPlayer 与 CompanionPlayer 书签按钮均保存正确 audioTime，且同时挂载时 Ctrl+B 去重只触发一次", async () => {
    const createSpy = vi.spyOn(api, "createHighlight").mockImplementation(async (h) => ({
      ...h,
      id: "hl-click",
      createdAt: Date.now(),
      updatedAt: Date.now(),
    }));
    const updateSpy = vi.spyOn(api, "updateHighlight").mockResolvedValue({
      id: "hl-click",
      productEnid: "prod-1",
      productTitle: "经济学通识课",
      lessonEnid: "lesson-101",
      lessonKind: "course",
      lessonTitle: "机会成本与沉没成本",
      author: "薛兆丰",
      blockIndex: 1,
      startOffset: 0,
      endOffset: 10,
      text: "成本是放弃了的最大代价。",
      note: "回头再听一遍",
      audioTime: 312,
      color: "amber",
      isQuote: true,
      createdAt: Date.now(),
      updatedAt: Date.now(),
    });

    usePlayerStore.setState({ currentTime: 312, duration: 600, playing: true });

    act(() => {
      root.render(
        <div>
          <CompanionPlayer detail={SAMPLE_DETAIL} />
          <MiniPlayer />
        </div>,
      );
    });
    await flush();

    // 1. 两个播放器同时挂载，按 Ctrl+B 只触发一次
    act(() => {
      window.dispatchEvent(
        new KeyboardEvent("keydown", { key: "b", ctrlKey: true, bubbles: true, cancelable: true }),
      );
    });
    await flush();
    expect(createSpy).toHaveBeenCalledTimes(1);
    expect(createSpy).toHaveBeenLastCalledWith(expect.objectContaining({ audioTime: 312 }));

    // 2. 在浮层补充想法并保存
    const noteInput = document.querySelector<HTMLTextAreaElement>(
      '[data-testid="capture-moment-note-input"]',
    );
    expect(noteInput).not.toBeNull();
    act(() => {
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!;
      setter.call(noteInput, "回头再听一遍");
      noteInput!.dispatchEvent(new Event("input", { bubbles: true }));
    });
    const saveNoteBtn = document.querySelector<HTMLButtonElement>(
      '[data-testid="capture-moment-save-note-btn"]',
    );
    act(() => {
      saveNoteBtn!.click();
    });
    await flush();
    expect(updateSpy).toHaveBeenCalledWith("hl-click", { note: "回头再听一遍" });

    // 3. 输入框聚焦时按 ⌘B 不触发
    const externalInput = document.createElement("input");
    document.body.appendChild(externalInput);
    externalInput.focus();
    act(() => {
      externalInput.dispatchEvent(
        new KeyboardEvent("keydown", { key: "b", metaKey: true, bubbles: true, cancelable: true }),
      );
    });
    await flush();
    expect(createSpy).toHaveBeenCalledTimes(1);
    externalInput.remove();

    // 4. 点击 CompanionPlayer 的书签按钮保存
    act(() => {
      usePlayerStore.setState({ currentTime: 420.25 });
    });
    const companionBtn = document.querySelector<HTMLButtonElement>(
      '[data-testid="companion-capture-btn"]',
    );
    expect(companionBtn?.title).toBe("此刻记一笔 ⌘/Ctrl+B");
    act(() => {
      companionBtn!.click();
    });
    await flush();
    expect(createSpy).toHaveBeenCalledTimes(2);
    expect(createSpy).toHaveBeenLastCalledWith(expect.objectContaining({ audioTime: 420.25 }));

    // 5. 点击 MiniPlayer 的书签按钮保存
    act(() => {
      usePlayerStore.setState({ currentTime: 88 });
    });
    const miniBtn = document.querySelector<HTMLButtonElement>('[data-testid="mini-capture-btn"]');
    expect(miniBtn?.title).toBe("此刻记一笔 ⌘/Ctrl+B");
    act(() => {
      miniBtn!.click();
    });
    await flush();
    expect(createSpy).toHaveBeenCalledTimes(3);
    expect(createSpy).toHaveBeenLastCalledWith(expect.objectContaining({ audioTime: 88 }));
  });
});

// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { Highlight, LessonDetail } from "../../api/client";
import {
  LAST_HL_COLOR_KEY,
  SelectionToolbar,
  type ToolbarTarget,
} from "./SelectionToolbar";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

const detail: LessonDetail = {
  productEnid: "p1",
  productTitle: "测试课程",
  author: "作者",
  lesson: {
    enid: "l1",
    kind: "course",
    title: "第一讲",
    summary: "",
    publishTime: 0,
    duration: 0,
    orderNum: 1,
    isRead: false,
    hasVideo: false,
    highlightCount: 0,
    listenPosition: 0,
    audioCached: false,
  },
  blocks: [{ type: "paragraph", text: "这是一段用来测试划线工具条的正文内容。" }],
};

const baseRect = { top: 200, bottom: 224, left: 120, width: 140 };

let container: HTMLDivElement;
let root: Root;

beforeEach(() => {
  window.localStorage.clear();
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
});

function renderToolbar(
  target: ToolbarTarget,
  overrides: Partial<React.ComponentProps<typeof SelectionToolbar>> = {},
) {
  const onClose = vi.fn();
  const onCreateHighlight = vi.fn().mockResolvedValue(null);
  const onUpdateHighlight = vi.fn().mockResolvedValue(null);
  const onDeleteHighlight = vi.fn().mockResolvedValue(undefined);
  const onOpenPoster = vi.fn();
  const onAskAi = vi.fn();
  const onToast = vi.fn();
  act(() => {
    root.render(
      <SelectionToolbar
        target={target}
        detail={detail}
        liveAudioTime={-1}
        onClose={onClose}
        onCreateHighlight={onCreateHighlight}
        onUpdateHighlight={onUpdateHighlight}
        onDeleteHighlight={onDeleteHighlight}
        onOpenPoster={onOpenPoster}
        onAskAi={onAskAi}
        onToast={onToast}
        {...overrides}
      />,
    );
  });
  return {
    onClose,
    onCreateHighlight,
    onUpdateHighlight,
    onDeleteHighlight,
    onOpenPoster,
    onAskAi,
    onToast,
  };
}

async function clickTestId(testId: string) {
  const el = document.body.querySelector<HTMLButtonElement>(`[data-testid="${testId}"]`);
  expect(el, `missing [data-testid="${testId}"]`).toBeTruthy();
  await act(async () => {
    el!.click();
    await Promise.resolve();
  });
}

describe("SelectionToolbar", () => {
  test("one-click primary highlight uses remembered color and swatch persists color", async () => {
    window.localStorage.setItem(LAST_HL_COLOR_KEY, "celadon");
    const target: ToolbarTarget = {
      mode: "selection",
      anchor: { blockIndex: 0, startOffset: 0, endOffset: 6, text: "这是一段用来" },
      rect: baseRect,
    };

    const { onCreateHighlight } = renderToolbar(target);
    await clickTestId("sel-highlight-btn");
    expect(onCreateHighlight).toHaveBeenCalledTimes(1);
    expect(onCreateHighlight.mock.calls[0][0]).toMatchObject({ color: "celadon" });

    const { onCreateHighlight: onCreate2 } = renderToolbar(target);
    await clickTestId("hl-color-indigo");
    expect(onCreate2).toHaveBeenCalledTimes(1);
    expect(onCreate2.mock.calls[0][0]).toMatchObject({ color: "indigo" });
    expect(window.localStorage.getItem(LAST_HL_COLOR_KEY)).toBe("indigo");
  });

  test("existing highlight with non-empty note requires inline confirmation before delete", async () => {
    const hl: Highlight = {
      id: "h-noted",
      productEnid: "p1",
      productTitle: "测试课程",
      lessonEnid: "l1",
      lessonKind: "course",
      lessonTitle: "第一讲",
      author: "作者",
      blockIndex: 0,
      startOffset: 0,
      endOffset: 6,
      text: "这是一段用来",
      note: "非常重要的思考",
      audioTime: -1,
      color: "amber",
      isQuote: false,
      createdAt: 1,
      updatedAt: 1,
    };

    const { onDeleteHighlight, onClose } = renderToolbar({
      mode: "existing",
      highlight: hl,
      rect: baseRect,
    });

    await clickTestId("sel-delete-btn");
    expect(onDeleteHighlight).not.toHaveBeenCalled();
    expect(document.body.querySelector('[data-testid="sel-delete-confirm"]')).toBeTruthy();
    expect(document.body.querySelector('[data-testid="sel-delete-cancel"]')).toBeTruthy();

    await clickTestId("sel-delete-cancel");
    expect(document.body.querySelector('[data-testid="sel-delete-confirm"]')).toBeNull();
    expect(onDeleteHighlight).not.toHaveBeenCalled();

    await clickTestId("sel-delete-btn");
    await clickTestId("sel-delete-confirm");
    expect(onDeleteHighlight).toHaveBeenCalledWith("h-noted");
    expect(onClose).toHaveBeenCalled();
  });

  test("existing highlight without note deletes immediately and recolor preserves note", async () => {
    const hl: Highlight = {
      id: "h-plain",
      productEnid: "p1",
      productTitle: "测试课程",
      lessonEnid: "l1",
      lessonKind: "course",
      lessonTitle: "第一讲",
      author: "作者",
      blockIndex: 0,
      startOffset: 0,
      endOffset: 4,
      text: "这是一段",
      note: "   ",
      audioTime: -1,
      color: "amber",
      isQuote: false,
      createdAt: 1,
      updatedAt: 1,
    };

    const { onUpdateHighlight, onDeleteHighlight } = renderToolbar({
      mode: "existing",
      highlight: hl,
      rect: baseRect,
    });

    await clickTestId("hl-color-crimson");
    expect(onUpdateHighlight).toHaveBeenCalledWith("h-plain", { color: "crimson" });

    await clickTestId("sel-delete-btn");
    expect(onDeleteHighlight).toHaveBeenCalledWith("h-plain");
  });
});

// @vitest-environment happy-dom
import React from "react";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test, vi } from "vitest";
import { ReadingBar, ReadingTools, segments } from "./ReadingTools";
import { useAppStore } from "../../stores/app";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

afterEach(() => {
  localStorage.clear();
  vi.restoreAllMocks();
});

test("长文朗读保留 emoji，跳过思考过程并按段合成", () => {
  const text = "读书🎧".repeat(180);
  const clips = segments("<think>不应朗读</think>" + text);
  expect(clips.length).toBeGreaterThan(1);
  expect(clips.join("")).toBe(text);
  expect(clips.every((s) => Array.from(s).length <= 180)).toBe(true);
});

test("segments 剥离未闭合 think、URL、Markdown 链接与反引号", () => {
  const clips = segments(
    "请看 [官网](https://example.com/a) 和 https://foo.bar/baz ，运行 `npm test`。<think>未闭合推理",
  );
  const joined = clips.join("");
  expect(joined).toContain("官网");
  expect(joined).not.toContain("https://");
  expect(joined).not.toContain("`");
  expect(joined).not.toContain("未闭合推理");
});

test("ReadingTools 停止时调用 CancelRead、清理 audio、倍速直改且不超 30 条续读键", async () => {
  const cancelRead = vi.fn().mockResolvedValue(undefined);
  const readClip = vi.fn().mockResolvedValue("UklGRg==");
  let lastAudio: {
    playbackRate: number;
    onended: (() => void) | null;
    onerror: (() => void) | null;
    pause: ReturnType<typeof vi.fn>;
    play: ReturnType<typeof vi.fn>;
    removeAttribute: ReturnType<typeof vi.fn>;
    ended: boolean;
  } | null = null;

  class MockAudio {
    playbackRate = 1;
    onended: (() => void) | null = null;
    onerror: (() => void) | null = null;
    ended = false;
    pause = vi.fn();
    play = vi.fn().mockResolvedValue(undefined);
    removeAttribute = vi.fn();
    constructor(_src: string) {
      lastAudio = this;
    }
  }

  const origAudio = globalThis.Audio;
  const prevGo = window.go;
  globalThis.Audio = MockAudio as unknown as typeof Audio;
  window.go = { main: { App: { ReadClip: readClip, CancelRead: cancelRead } } };

  for (let i = 0; i < 35; i++) {
    localStorage.setItem(
      `dedao:read:guest:${i}`,
      JSON.stringify({ i: 1, t: i + 1 }),
    );
  }

  const host = document.createElement("div");
  document.body.appendChild(host);
  const root = createRoot(host);
  try {
    await act(async () => {
      root.render(
        React.createElement(
          React.Fragment,
          null,
          React.createElement(ReadingTools, {
            title: "测试篇",
            text: "这是一段足够长的朗读测试内容。",
          }),
          React.createElement(ReadingBar),
        ),
      );
    });

    const buttons = Array.from(host.querySelectorAll("button"));
    expect(buttons.every((b) => b.getAttribute("type") === "button")).toBe(
      true,
    );

    const readBtn = host.querySelector(
      'button[title="朗读测试篇"]',
    ) as HTMLButtonElement;
    await act(async () => {
      readBtn.click();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(lastAudio).not.toBeNull();
    const rateSelect = host.querySelector(
      'select[aria-label="朗读倍速"]',
    ) as HTMLSelectElement;
    const callsBeforeRate = readClip.mock.calls.length;
    await act(async () => {
      rateSelect.value = "1.5";
      rateSelect.dispatchEvent(new Event("change", { bubbles: true }));
    });
    expect(lastAudio!.playbackRate).toBe(1.5);
    expect(readClip.mock.calls.length).toBe(callsBeforeRate);

    let guestKeys = 0;
    for (let i = 0; i < localStorage.length; i++) {
      if (localStorage.key(i)?.startsWith("dedao:read:guest:")) guestKeys++;
    }
    expect(guestKeys).toBeLessThanOrEqual(30);

    const createdAudio = lastAudio!;
    await act(async () => {
      createdAudio.onended?.();
      await Promise.resolve();
    });
    const keysAfterFinish: string[] = [];
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i);
      if (k?.startsWith("dedao:read:guest:")) keysAfterFinish.push(k);
    }
    expect(keysAfterFinish.length).toBeLessThanOrEqual(29);

    await act(async () => {
      readBtn.click();
      await Promise.resolve();
      await Promise.resolve();
    });
    const secondAudio = lastAudio!;
    const stopBtn = host.querySelector(
      'button[title="停止朗读"]',
    ) as HTMLButtonElement;
    cancelRead.mockClear();
    await act(async () => {
      stopBtn.click();
    });
    expect(cancelRead).toHaveBeenCalledTimes(1);
    expect(secondAudio.onended).toBeNull();
    expect(secondAudio.onerror).toBeNull();
    expect(secondAudio.removeAttribute).toHaveBeenCalledWith("src");
  } finally {
    await act(async () => {
      root.unmount();
    });
    host.remove();
    globalThis.Audio = origAudio;
    window.go = prevGo;
  }
});

test("speechSynthesis 缺失时不抛 ReferenceError 并提示错误", async () => {
  const prevGo = window.go;
  const origSpeech = (globalThis as { speechSynthesis?: SpeechSynthesis })
    .speechSynthesis;
  const toastSpy = vi.spyOn(useAppStore.getState(), "toast");
  window.go = undefined;
  delete (globalThis as { speechSynthesis?: SpeechSynthesis }).speechSynthesis;

  const host = document.createElement("div");
  document.body.appendChild(host);
  const root = createRoot(host);
  try {
    await act(async () => {
      root.render(
        React.createElement(ReadingTools, {
          title: "离线测试",
          text: "一段用于测试无 speechSynthesis 的文本。",
        }),
      );
    });
    const readBtn = host.querySelector(
      'button[title="朗读离线测试"]',
    ) as HTMLButtonElement;
    await act(async () => {
      readBtn.click();
      await Promise.resolve();
    });
    expect(toastSpy).toHaveBeenCalledWith(
      "朗读失败，请检查系统中文语音和播放权限",
      "error",
    );
  } finally {
    await act(async () => {
      root.unmount();
    });
    host.remove();
    window.go = prevGo;
    if (origSpeech !== undefined) {
      (globalThis as { speechSynthesis?: SpeechSynthesis }).speechSynthesis =
        origSpeech;
    }
  }
});

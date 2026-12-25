// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { SpeechRecognitionEventLike, SpeechRecognitionLike } from "../../utils/speechInput";
import { VoiceDictateButton } from "./VoiceDictateButton";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

let lastInstance: FakeRecognition | null = null;
let container: HTMLDivElement;
let root: Root;

class FakeRecognition implements SpeechRecognitionLike {
  lang = "";
  continuous = false;
  interimResults = false;
  maxAlternatives = 1;
  onresult: ((ev: SpeechRecognitionEventLike) => void) | null = null;
  onerror: ((ev: { error?: string }) => void) | null = null;
  onend: (() => void) | null = null;
  started = false;
  stopped = false;

  constructor() {
    lastInstance = this;
  }
  start() {
    this.started = true;
  }
  stop() {
    this.stopped = true;
    this.onend?.();
  }
  abort() {
    this.stopped = true;
    this.onend?.();
  }
}

beforeEach(() => {
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
  lastInstance = null;
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
  delete (window as unknown as { SpeechRecognition?: unknown }).SpeechRecognition;
  delete (window as unknown as { webkitSpeechRecognition?: unknown }).webkitSpeechRecognition;
});

describe("VoiceDictateButton", () => {
  test("returns null cleanly when Web Speech API is unsupported", () => {
    const onTranscript = vi.fn();
    act(() => {
      root.render(<VoiceDictateButton onTranscript={onTranscript} />);
    });
    expect(container.firstChild).toBeNull();
    expect(container.querySelector('[data-testid="voice-dictate-btn"]')).toBeNull();
  });

  test("toggles listening state and delivers final transcript without auto-sending", () => {
    (window as unknown as { SpeechRecognition?: unknown }).SpeechRecognition = FakeRecognition;
    const onTranscript = vi.fn();
    const onSubmit = vi.fn();

    act(() => {
      root.render(
        <form onSubmit={onSubmit}>
          <VoiceDictateButton onTranscript={onTranscript} />
        </form>,
      );
    });

    const btn = container.querySelector<HTMLButtonElement>('[data-testid="voice-dictate-btn"]')!;
    expect(btn).toBeTruthy();
    expect(btn.getAttribute("aria-pressed")).toBe("false");

    act(() => {
      btn.click();
    });
    expect(btn.getAttribute("aria-pressed")).toBe("true");
    expect(btn.classList.contains("is-listening")).toBe(true);
    expect(lastInstance?.started).toBe(true);

    act(() => {
      lastInstance?.onresult?.({
        resultIndex: 0,
        results: [
          {
            isFinal: true,
            length: 1,
            0: { transcript: "这是口述笔记" },
          },
        ],
      });
    });

    expect(onTranscript).toHaveBeenCalledTimes(1);
    expect(onTranscript).toHaveBeenCalledWith("这是口述笔记");
    expect(onSubmit).not.toHaveBeenCalled();

    act(() => {
      btn.click();
    });
    expect(lastInstance?.stopped).toBe(true);
    expect(btn.getAttribute("aria-pressed")).toBe("false");
  });
});

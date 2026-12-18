// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  getSpeechRecognitionCtor,
  isSpeechInputSupported,
  speechErrorMessage,
  useSpeechInput,
  type SpeechRecognitionCtor,
  type SpeechRecognitionLike,
  type UseSpeechInputResult,
} from "./speechInput";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

class FakeRecognition implements SpeechRecognitionLike {
  static last: FakeRecognition | null = null;
  lang = "";
  continuous = false;
  interimResults = false;
  maxAlternatives = 1;
  onresult: SpeechRecognitionLike["onresult"] = null;
  onerror: SpeechRecognitionLike["onerror"] = null;
  onend: SpeechRecognitionLike["onend"] = null;
  started = false;
  constructor() {
    FakeRecognition.last = this;
  }
  start() {
    this.started = true;
  }
  stop() {
    this.started = false;
    this.onend?.();
  }
  abort() {
    this.stop();
  }
  emit(parts: { text: string; isFinal: boolean }[]) {
    const results = parts.map((p) => {
      const r: any = { isFinal: p.isFinal, length: 1, 0: { transcript: p.text } };
      return r;
    });
    this.onresult?.({ resultIndex: 0, results });
  }
}

let container: HTMLDivElement;
let root: Root;
let latest: UseSpeechInputResult;

function Probe(props: { ctor: SpeechRecognitionCtor | null; onFinal?: (t: string) => void }) {
  latest = useSpeechInput({ recognitionCtor: props.ctor, onFinal: props.onFinal });
  return null;
}

beforeEach(() => {
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
  FakeRecognition.last = null;
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
});

describe("speechInput 跨平台语音口述", () => {
  it("不支持的 WebView 静默返回 supported:false", () => {
    expect(getSpeechRecognitionCtor({})).toBeNull();
    expect(isSpeechInputSupported({})).toBe(false);
    expect(getSpeechRecognitionCtor({ webkitSpeechRecognition: FakeRecognition })).toBe(FakeRecognition);
    // getter 抛错也不能冒泡
    const evil = Object.defineProperty({}, "SpeechRecognition", {
      get() {
        throw new Error("boom");
      },
    });
    expect(getSpeechRecognitionCtor(evil)).toBeNull();

    act(() => root.render(<Probe ctor={null} />));
    expect(latest.supported).toBe(false);
    act(() => latest.start());
    expect(latest.listening).toBe(false);
    expect(latest.error).toBeNull();
  });

  it("开始识别：配置 zh-CN 连续识别，临时与终稿片段分别回传", () => {
    const onFinal = vi.fn();
    act(() => root.render(<Probe ctor={FakeRecognition} onFinal={onFinal} />));
    expect(latest.supported).toBe(true);

    act(() => latest.toggle());
    const rec = FakeRecognition.last!;
    expect(rec.lang).toBe("zh-CN");
    expect(rec.continuous).toBe(true);
    expect(rec.interimResults).toBe(true);
    expect(rec.started).toBe(true);
    expect(latest.listening).toBe(true);

    act(() => rec.emit([{ text: "复利的本质", isFinal: false }]));
    expect(latest.interimTranscript).toBe("复利的本质");

    act(() => rec.emit([{ text: "复利的本质是时间", isFinal: true }]));
    expect(onFinal).toHaveBeenCalledWith("复利的本质是时间");
    expect(latest.interimTranscript).toBe("");

    act(() => latest.toggle());
    expect(latest.listening).toBe(false);
  });

  it("权限错误映射为中文提示", () => {
    act(() => root.render(<Probe ctor={FakeRecognition} />));
    act(() => latest.start());
    act(() => FakeRecognition.last!.onerror?.({ error: "not-allowed" }));
    expect(latest.error).toContain("麦克风权限");
    expect(speechErrorMessage("audio-capture")).toContain("麦克风");
  });
});

/**
 * 跨平台语音口述 Hook（macOS WKWebView / Windows WebView2 / 浏览器）。
 *
 * 安全封装 `window.SpeechRecognition || window.webkitSpeechRecognition`：
 * - 不支持的环境静默返回 `supported: false`，绝不抛错；
 * - `lang: "zh-CN"`、`continuous: true`、`interimResults: true`；
 * - 识别出的终稿片段通过 `onFinal` 回调交给调用方（例如追加到答题框），
 *   临时片段暴露为 `interimTranscript` 供界面实时预览。
 */
import { useCallback, useEffect, useRef, useState } from "react";

/** 最小化的 SpeechRecognition 结构（避免依赖 DOM lib 中尚不稳定的类型） */
export interface SpeechRecognitionAlternativeLike {
  transcript: string;
}
export interface SpeechRecognitionResultLike {
  isFinal: boolean;
  length: number;
  [index: number]: SpeechRecognitionAlternativeLike;
}
export interface SpeechRecognitionEventLike {
  resultIndex: number;
  results: ArrayLike<SpeechRecognitionResultLike>;
}
export interface SpeechRecognitionErrorEventLike {
  error?: string;
  message?: string;
}
export interface SpeechRecognitionLike {
  lang: string;
  continuous: boolean;
  interimResults: boolean;
  maxAlternatives?: number;
  onresult: ((ev: SpeechRecognitionEventLike) => void) | null;
  onerror: ((ev: SpeechRecognitionErrorEventLike) => void) | null;
  onend: (() => void) | null;
  onstart?: (() => void) | null;
  start: () => void;
  stop: () => void;
  abort?: () => void;
}
export type SpeechRecognitionCtor = new () => SpeechRecognitionLike;

/** 读取当前环境的 SpeechRecognition 构造器；不可用时返回 null（任何异常都吞掉）。 */
export function getSpeechRecognitionCtor(win?: unknown): SpeechRecognitionCtor | null {
  try {
    const w = (win ?? (typeof window !== "undefined" ? window : undefined)) as
      | { SpeechRecognition?: unknown; webkitSpeechRecognition?: unknown }
      | undefined;
    if (!w) return null;
    const ctor = w.SpeechRecognition || w.webkitSpeechRecognition;
    return typeof ctor === "function" ? (ctor as SpeechRecognitionCtor) : null;
  } catch {
    return null;
  }
}

export function isSpeechInputSupported(win?: unknown): boolean {
  return getSpeechRecognitionCtor(win) !== null;
}

/** 常见错误码 → 中文提示 */
export function speechErrorMessage(code?: string): string {
  switch (code) {
    case "not-allowed":
    case "service-not-allowed":
      return "麦克风权限未开启，请在系统设置中允许本应用使用麦克风";
    case "audio-capture":
      return "未检测到可用的麦克风";
    case "network":
      return "语音识别服务连接失败，请检查网络";
    case "language-not-supported":
      return "当前环境不支持中文语音识别";
    case "no-speech":
      return "没有听到声音，请再说一次";
    default:
      return code ? `语音识别中断（${code}）` : "语音识别中断";
  }
}

export interface UseSpeechInputOptions {
  /** 识别语言，默认 zh-CN */
  lang?: string;
  /** 每得到一段终稿文字时回调 */
  onFinal?: (text: string) => void;
  /** 测试或特殊宿主注入的构造器 */
  recognitionCtor?: SpeechRecognitionCtor | null;
}

export interface UseSpeechInputResult {
  supported: boolean;
  listening: boolean;
  interimTranscript: string;
  error: string | null;
  start: () => void;
  stop: () => void;
  toggle: () => void;
}

export function useSpeechInput(options: UseSpeechInputOptions = {}): UseSpeechInputResult {
  const { lang = "zh-CN", onFinal, recognitionCtor } = options;
  const ctor = recognitionCtor === undefined ? getSpeechRecognitionCtor() : recognitionCtor;
  const supported = ctor !== null;

  const [listening, setListening] = useState(false);
  const [interimTranscript, setInterim] = useState("");
  const [error, setError] = useState<string | null>(null);

  const recRef = useRef<SpeechRecognitionLike | null>(null);
  const onFinalRef = useRef(onFinal);
  onFinalRef.current = onFinal;
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      const rec = recRef.current;
      recRef.current = null;
      if (rec) {
        rec.onresult = null;
        rec.onerror = null;
        rec.onend = null;
        try {
          (rec.abort ?? rec.stop).call(rec);
        } catch {
          /* ignore */
        }
      }
    };
  }, []);

  const stop = useCallback(() => {
    const rec = recRef.current;
    if (!rec) return;
    try {
      rec.stop();
    } catch {
      /* ignore */
    }
  }, []);

  const start = useCallback(() => {
    if (!ctor || recRef.current) return;
    let rec: SpeechRecognitionLike;
    try {
      rec = new ctor();
      rec.lang = lang;
      rec.continuous = true;
      rec.interimResults = true;
      rec.maxAlternatives = 1;
    } catch {
      setError("当前环境无法启动语音识别");
      return;
    }
    rec.onresult = (ev) => {
      if (!mountedRef.current) return;
      let interim = "";
      let finalText = "";
      const results = ev.results;
      for (let i = ev.resultIndex ?? 0; i < results.length; i++) {
        const r = results[i];
        const t = r && r[0] ? r[0].transcript : "";
        if (!t) continue;
        if (r.isFinal) finalText += t;
        else interim += t;
      }
      setInterim(interim);
      const clean = finalText.trim();
      if (clean) onFinalRef.current?.(clean);
    };
    rec.onerror = (ev) => {
      if (!mountedRef.current) return;
      if (ev?.error === "aborted") return;
      setError(speechErrorMessage(ev?.error));
    };
    rec.onend = () => {
      if (recRef.current === rec) recRef.current = null;
      if (!mountedRef.current) return;
      setListening(false);
      setInterim("");
    };
    recRef.current = rec;
    setError(null);
    setInterim("");
    try {
      rec.start();
      setListening(true);
    } catch {
      recRef.current = null;
      setListening(false);
      setError("语音识别启动失败，请稍后重试");
    }
  }, [ctor, lang]);

  const toggle = useCallback(() => {
    if (recRef.current) stop();
    else start();
  }, [start, stop]);

  return { supported, listening, interimTranscript, error, start, stop, toggle };
}

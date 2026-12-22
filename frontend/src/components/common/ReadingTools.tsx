import React, { useState, useEffect } from "react";
import { create } from "zustand";
import { useAppStore } from "../../stores/app";
import { usePlayerStore } from "../../stores/player";
import { saveStudyPdf } from "./studyPdf";
import {
  FileDown,
  Volume2,
  Pause,
  Play,
  SkipForward,
  SkipBack,
  X,
} from "lucide-react";

const MAX_RESUME_KEYS = 30;
let lastResumeTs = 0;
function nextResumeTs() {
  const ts = Math.max(Date.now(), lastResumeTs + 1);
  lastResumeTs = ts;
  return ts;
}

export function segments(text: string) {
  const cleaned = text
    .replace(/<think>[\s\S]*?<\/think>/gi, "")
    .replace(/<think>[\s\S]*$/gi, "")
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/https?:\/\/[^\s)\]>，。！？；、）】》”’]+/gi, "")
    .replace(/[#*_~`]/g, "");
  const result: string[] = [];
  let part = "";
  for (const ch of cleaned) {
    part += ch;
    if (part.length >= 180 || (/[。！？；\n]/.test(ch) && part.length >= 28)) {
      if (part.trim()) result.push(part.trim());
      part = "";
    }
  }
  if (part.trim()) result.push(part.trim());
  return result;
}

interface Reading {
  title: string;
  lines: string[];
  key: string;
  index: number;
  playing: boolean;
  rate: number;
}
const initial = {
  title: "",
  lines: [],
  key: "",
  index: 0,
  playing: false,
  rate: 1,
};
const useReading = create<Reading>(() => initial);
let serial = 0;
let audio: HTMLAudioElement | undefined;
let browserVoice: SpeechSynthesisUtterance | undefined;

function cancelNativeRead() {
  try {
    const res = window.go?.main?.App?.CancelRead?.();
    if (res && typeof res.catch === "function") void res.catch(() => {});
  } catch {}
}

function halt() {
  serial++;
  cancelNativeRead();
  if (audio) {
    audio.onended = null;
    audio.onerror = null;
    audio.pause();
    audio.removeAttribute("src");
    audio = undefined;
  }
  if (browserVoice) {
    if (typeof speechSynthesis !== "undefined") speechSynthesis.cancel();
    browserVoice = undefined;
  }
}

// 桌面端只预合成下一段，避免句间等待；停止、切换账号时释放缓存。
let buffered: { key: string; clip: Promise<string> } | undefined;
function stop() {
  buffered = undefined;
  halt();
  useReading.setState(initial);
}

function resumePrefix(key: string): string {
  const idx = key.indexOf(":", "dedao:read:".length);
  return idx >= 0 ? key.slice(0, idx + 1) : "dedao:read:";
}

function pruneResumeKeys(prefix: string) {
  const entries: Array<{ key: string; ts: number }> = [];
  for (let i = 0; i < localStorage.length; i++) {
    const k = localStorage.key(i);
    if (!k || !k.startsWith(prefix)) continue;
    let ts = 0;
    try {
      const raw = localStorage.getItem(k) || "";
      if (raw.startsWith("{")) {
        const obj = JSON.parse(raw) as { t?: number };
        ts = Number(obj?.t) || 0;
      }
    } catch {}
    entries.push({ key: k, ts });
  }
  if (entries.length <= MAX_RESUME_KEYS) return;
  entries.sort((a, b) => a.ts - b.ts);
  for (let i = 0; i < entries.length - MAX_RESUME_KEYS; i++) {
    localStorage.removeItem(entries[i].key);
  }
}

function remember(key: string, index: number) {
  try {
    localStorage.setItem(key, JSON.stringify({ i: index, t: nextResumeTs() }));
    pruneResumeKeys(resumePrefix(key));
  } catch {}
}

function forget(key: string) {
  try {
    localStorage.removeItem(key);
  } catch {}
}

function readSavedIndex(key: string, maxLen: number): number {
  try {
    const raw = localStorage.getItem(key);
    if (!raw) return 0;
    const n = raw.startsWith("{")
      ? Number((JSON.parse(raw) as { i?: number })?.i)
      : Number(raw);
    if (Number.isInteger(n) && n >= 0 && n < maxLen) return n;
  } catch {}
  return 0;
}

async function play(index: number) {
  halt();
  const id = serial;
  const { lines, key, rate } = useReading.getState();
  if (index >= lines.length) {
    forget(key);
    stop();
    return;
  }
  usePlayerStore.getState().pause();
  window.dispatchEvent(new CustomEvent("dedao:audio-play"));
  useReading.setState({ index, playing: true });
  remember(key, index);
  const next = () => {
    if (id === serial) void play(index + 1);
  };
  const fail = () => {
    if (id !== serial) return;
    stop();
    useAppStore
      .getState()
      .toast("朗读失败，请检查系统中文语音和播放权限", "error");
  };
  try {
    const read = window.go?.main?.App?.ReadClip;
    if (read) {
      const base64 = await (buffered?.key === key + ":" + index
        ? buffered.clip
        : read(lines[index]));
      if (!base64) throw Error("语音为空");
      if (id !== serial) return;
      const clip = new Audio("data:audio/wav;base64," + base64);
      audio = clip;
      clip.onended = next;
      clip.onerror = fail;
      clip.playbackRate = rate;
      await clip.play();
      if (id === serial && lines[index + 1]) {
        const entry = {
          key: key + ":" + (index + 1),
          clip: read(lines[index + 1]),
        };
        buffered = entry;
        void entry.clip.catch(() => {
          if (buffered === entry) buffered = undefined;
        });
      }
    } else if (typeof speechSynthesis !== "undefined") {
      const voice = new SpeechSynthesisUtterance(lines[index]);
      browserVoice = voice;
      voice.lang = "zh-CN";
      voice.rate = rate;
      voice.onend = next;
      voice.onerror = fail;
      speechSynthesis.speak(voice);
    } else {
      throw Error("当前环境不支持语音朗读");
    }
  } catch {
    fail();
  }
}

function pause() {
  if (audio) audio.pause();
  else if (browserVoice && typeof speechSynthesis !== "undefined")
    speechSynthesis.pause();
  else halt();
  useReading.setState({ playing: false });
}

function resume() {
  const s = useReading.getState();
  window.dispatchEvent(new CustomEvent("dedao:audio-play"));
  if (audio && !audio.ended) {
    usePlayerStore.getState().pause();
    useReading.setState({ playing: true });
    const id = serial;
    void audio.play().catch(() => {
      if (id === serial) void play(s.index);
    });
  } else if (browserVoice && typeof speechSynthesis !== "undefined") {
    usePlayerStore.getState().pause();
    useReading.setState({ playing: true });
    speechSynthesis.resume();
  } else void play(s.index);
}

function begin(title: string, text: string) {
  const lines = segments(text);
  if (!lines.length) return;
  const uid = useAppStore.getState().user?.uidHazy || "guest";
  let hash = 0;
  for (const ch of title + text)
    hash = (Math.imul(hash, 31) + ch.charCodeAt(0)) | 0;
  const key = "dedao:read:" + uid + ":" + hash;
  const index = readSavedIndex(key, lines.length);
  buffered = undefined;
  useReading.setState({ title, lines, key, index });
  void play(index);
}

export function ReadingBar() {
  const s = useReading();
  useEffect(() => {
    const unsub = usePlayerStore.subscribe((v) => {
      if (v.playing && useReading.getState().playing) pause();
    });
    const onPlay = (e: Event) => {
      if (e.target instanceof HTMLVideoElement && useReading.getState().playing)
        pause();
    };
    document.addEventListener("play", onPlay, true);
    return () => {
      document.removeEventListener("play", onPlay, true);
      unsub();
      stop();
    };
  }, []);
  if (!s.lines.length) return null;
  return (
    <div
      style={{
        display: "flex",
        alignItems: "center",
        gap: 8,
        padding: "7px 18px",
        background: "var(--card)",
        borderTop: "1px solid var(--border)",
        fontSize: 12,
      }}
    >
      <Volume2 size={15} />
      <b
        style={{
          maxWidth: "24%",
          overflow: "hidden",
          whiteSpace: "nowrap",
          textOverflow: "ellipsis",
        }}
      >
        {s.title}
      </b>
      <span
        style={{
          flex: 1,
          overflow: "hidden",
          whiteSpace: "nowrap",
          textOverflow: "ellipsis",
        }}
        title={s.lines[s.index]}
      >
        {s.lines[s.index]}
      </span>
      {s.index + 1} / {s.lines.length}
      <button
        type="button"
        className="sip-btn sip-btn--ghost sip-btn--icon"
        title="上一段"
        disabled={!s.index}
        onClick={() => play(s.index - 1)}
      >
        <SkipBack size={14} />
      </button>
      <button
        type="button"
        className="sip-btn sip-btn--secondary sip-btn--icon"
        title={s.playing ? "暂停朗读" : "继续朗读"}
        onClick={s.playing ? pause : resume}
      >
        {s.playing ? <Pause size={14} /> : <Play size={14} />}
      </button>
      <button
        type="button"
        className="sip-btn sip-btn--ghost sip-btn--icon"
        title="下一段"
        disabled={s.index + 1 >= s.lines.length}
        onClick={() => play(s.index + 1)}
      >
        <SkipForward size={14} />
      </button>
      <select
        aria-label="朗读倍速"
        value={s.rate}
        onChange={(e) => {
          const nextRate = Number(e.target.value);
          useReading.setState({ rate: nextRate });
          if (audio) {
            audio.playbackRate = nextRate;
          } else if (s.playing) {
            void play(s.index);
          } else {
            halt();
          }
        }}
      >
        {[0.75, 1, 1.25, 1.5, 2].map((n) => (
          <option value={n} key={n}>
            {n}×
          </option>
        ))}
      </select>
      <button
        type="button"
        className="sip-btn sip-btn--ghost sip-btn--icon"
        title="停止朗读"
        onClick={stop}
      >
        <X size={14} />
      </button>
    </div>
  );
}

export function ReadingTools({
  title,
  text,
  listenOnly = false,
}: {
  title: string;
  text: string | (() => string);
  listenOnly?: boolean;
}) {
  const [busy, setBusy] = useState(false);
  const get = () => (typeof text === "string" ? text : text());
  const toast = useAppStore((s) => s.toast);
  async function download() {
    setBusy(true);
    try {
      if (await saveStudyPdf(title, get())) toast("已导出 A4 PDF", "success");
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), "error");
    } finally {
      setBusy(false);
    }
  }
  return (
    <span
      style={{
        display: "inline-flex",
        alignItems: "center",
        gap: 2,
        flexShrink: 0,
      }}
    >
      <button
        type="button"
        className="sip-btn sip-btn--ghost sip-btn--sm"
        title={"朗读" + title}
        onClick={() => begin(title, get())}
      >
        <Volume2 size={14} />
        朗读
      </button>
      {!listenOnly && (
        <button
          type="button"
          className="sip-btn sip-btn--ghost sip-btn--sm"
          title="导出 A4 PDF"
          disabled={busy}
          onClick={download}
        >
          <FileDown size={14} />
          {busy ? "导出中" : "PDF"}
        </button>
      )}
    </span>
  );
}

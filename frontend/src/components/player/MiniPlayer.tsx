import {
  BookmarkPlus,
  Check,
  Loader2,
  Pause,
  Play,
  RotateCcw,
  RotateCw,
  SkipForward,
  X,
} from "lucide-react";
import React, { useCallback, useEffect, useRef, useState } from "react";
import { api, fmtDuration, type Block, type Highlight, type LessonKind } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { isSameTrack, PLAYER_RATES, usePlayerStore, type PlayerTrack } from "../../stores/player";
import { SeekBar } from "./SeekBar";
import "./player.css";

// ───────── 听课「此刻记一笔」共享逻辑与全局快捷键去重 ─────────

const lessonBlocksCache = new Map<string, Block[]>();

export function cacheLessonBlocks(kind: LessonKind, enid: string, blocks: Block[]): void {
  if (!enid || !blocks?.length) return;
  lessonBlocksCache.set(`${kind}:${enid}`, blocks);
}

export function clearCaptureCacheForTest(): void {
  lessonBlocksCache.clear();
}

export function estimateQuoteFromBlocks(
  blocks: Block[] | undefined,
  currentTime: number,
  duration: number,
  fallbackTitle: string,
): { blockIndex: number; text: string } {
  const entries = (blocks ?? [])
    .map((b, idx) => ({ idx, text: (b.text || "").trim(), type: b.type }))
    .filter((item) => item.type !== "image" && item.text.length > 0);

  if (entries.length === 0) {
    return {
      blockIndex: 0,
      text: `${fallbackTitle}（${fmtDuration(currentTime)}）`,
    };
  }

  const ratio = duration > 0 ? Math.min(1, Math.max(0, currentTime / duration)) : 0;
  const totalChars = entries.reduce((sum, item) => sum + item.text.length, 0);
  const targetChar = ratio * totalChars;

  let acc = 0;
  let chosen = entries[entries.length - 1];
  let localOffset = 0;
  for (const item of entries) {
    if (acc + item.text.length >= targetChar) {
      chosen = item;
      localOffset = Math.max(0, targetChar - acc);
      break;
    }
    acc += item.text.length;
  }

  const sentences = chosen.text
    .split(/(?<=[。！？!?；;\n])/)
    .map((s) => s.trim())
    .filter(Boolean);

  if (sentences.length > 1) {
    let sAcc = 0;
    for (const s of sentences) {
      if (sAcc + s.length >= localOffset) {
        return {
          blockIndex: chosen.idx,
          text: s.length > 140 ? `${s.slice(0, 140)}…` : s,
        };
      }
      sAcc += s.length;
    }
  }

  const text = chosen.text.length > 140 ? `${chosen.text.slice(0, 140)}…` : chosen.text;
  return { blockIndex: chosen.idx, text };
}

interface CaptureShortcutEntry {
  id: number;
  priority: number;
  handler: () => void;
}

const captureShortcutEntries: CaptureShortcutEntry[] = [];
let nextShortcutId = 1;
let globalCaptureListenerAttached = false;

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  const tag = target.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return true;
  if (target.isContentEditable) return true;
  return Boolean(target.closest("[contenteditable='true']"));
}

function handleGlobalCaptureKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.shiftKey) return;
  const isModB = (e.metaKey || e.ctrlKey) && !(e.metaKey && e.ctrlKey) && e.key.toLowerCase() === "b";
  if (!isModB) return;
  if (isEditableTarget(e.target) || isEditableTarget(document.activeElement)) return;
  if (captureShortcutEntries.length === 0) return;

  e.preventDefault();
  const top = [...captureShortcutEntries].sort((a, b) => b.priority - a.priority)[0];
  top?.handler();
}

function ensureGlobalCaptureListener(): void {
  if (typeof window === "undefined") return;
  if (captureShortcutEntries.length > 0 && !globalCaptureListenerAttached) {
    window.addEventListener("keydown", handleGlobalCaptureKeydown);
    globalCaptureListenerAttached = true;
  } else if (captureShortcutEntries.length === 0 && globalCaptureListenerAttached) {
    window.removeEventListener("keydown", handleGlobalCaptureKeydown);
    globalCaptureListenerAttached = false;
  }
}

export interface CaptureMomentControlProps {
  /** 当全局播放器尚未加载曲目时的回退音轨（如 CompanionPlayer 当前单讲） */
  fallbackTrack?: PlayerTrack | null;
  /** 若调用方已有当前单讲正文块（如 CompanionPlayer），优先复用 */
  detailBlocks?: Block[];
  detailKey?: string;
  /** 快捷键注册优先级（两个播放器同时挂载时只触发优先级最高的一个） */
  shortcutPriority?: number;
  /** 浮层方向 */
  popoverDirection?: "up" | "down";
  /** 是否启用快捷键与按钮 */
  enabled?: boolean;
  /** 测试定位标记 */
  testId?: string;
}

export function CaptureMomentControl({
  fallbackTrack = null,
  detailBlocks,
  detailKey,
  shortcutPriority = 1,
  popoverDirection = "up",
  enabled = true,
  testId = "capture-moment-btn",
}: CaptureMomentControlProps) {
  const toast = useAppStore((s) => s.toast);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);

  const [capturing, setCapturing] = useState(false);
  const [saved, setSaved] = useState<Highlight | null>(null);
  const [noteDraft, setNoteDraft] = useState("");
  const [savingNote, setSavingNote] = useState(false);
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const capturingRef = useRef(false);

  const triggerCapture = useCallback(async () => {
    if (capturingRef.current) return;
    const st = usePlayerStore.getState();
    const track = st.lesson ?? fallbackTrack;
    if (!track) return;

    const exactTime = st.lesson ? st.currentTime : fallbackTrack?.resumePosition || 0;
    const effDuration = (st.lesson ? st.duration : 0) || track.duration || 0;
    const cacheKey = `${track.kind}:${track.enid}`;

    capturingRef.current = true;
    setCapturing(true);
    try {
      let blocks = detailKey === cacheKey && detailBlocks?.length ? detailBlocks : lessonBlocksCache.get(cacheKey);
      if (!blocks) {
        try {
          const fetched = await api.lesson(track.kind, track.enid);
          if (fetched?.blocks?.length) {
            blocks = fetched.blocks;
            lessonBlocksCache.set(cacheKey, blocks);
          }
        } catch {
          /* 正文获取失败时降级使用单讲标题 + 时间戳 */
        }
      }

      const estimated = estimateQuoteFromBlocks(blocks, exactTime, effDuration, track.title);
      const created = await api.createHighlight({
        productEnid: track.productEnid,
        productTitle: track.productTitle,
        lessonEnid: track.enid,
        lessonKind: track.kind,
        lessonTitle: track.title,
        author: track.author || "",
        blockIndex: estimated.blockIndex,
        startOffset: 0,
        endOffset: estimated.text.length,
        text: estimated.text,
        note: "",
        audioTime: exactTime,
        color: "amber",
        isQuote: true,
      });

      bumpHighlights();
      setSaved(created);
      setNoteDraft(created.note || "");
      toast("已记下此刻原声锚点，可在知识本/金句电台重听", "success");
    } catch (err) {
      toast(`记一笔失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      capturingRef.current = false;
      setCapturing(false);
    }
  }, [fallbackTrack, detailBlocks, detailKey, bumpHighlights, toast]);

  const triggerRef = useRef(triggerCapture);
  triggerRef.current = triggerCapture;

  useEffect(() => {
    if (!enabled) return;
    const id = nextShortcutId++;
    const entry: CaptureShortcutEntry = {
      id,
      priority: shortcutPriority,
      handler: () => {
        void triggerRef.current();
      },
    };
    captureShortcutEntries.push(entry);
    ensureGlobalCaptureListener();
    return () => {
      const idx = captureShortcutEntries.findIndex((item) => item.id === id);
      if (idx >= 0) captureShortcutEntries.splice(idx, 1);
      ensureGlobalCaptureListener();
    };
  }, [enabled, shortcutPriority]);

  useEffect(() => {
    if (!saved) return;
    const onDown = (e: MouseEvent) => {
      if (!wrapRef.current?.contains(e.target as Node)) setSaved(null);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setSaved(null);
    };
    document.addEventListener("mousedown", onDown);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      window.removeEventListener("keydown", onKey);
    };
  }, [saved]);

  const handleSaveNote = async () => {
    if (!saved || savingNote) return;
    setSavingNote(true);
    try {
      await api.updateHighlight(saved.id, { note: noteDraft.trim() });
      bumpHighlights();
      toast("已补充此刻想法", "success");
      setSaved(null);
    } catch (err) {
      toast(`更新想法失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setSavingNote(false);
    }
  };

  return (
    <div ref={wrapRef} className="dd-capture-wrap">
      <button
        type="button"
        className={`sip-btn sip-btn--ghost sip-btn--icon ${saved ? "is-active" : ""}`}
        title="此刻记一笔 ⌘/Ctrl+B"
        aria-label="此刻记一笔"
        disabled={capturing}
        data-testid={testId}
        onClick={() => void triggerCapture()}
      >
        {capturing ? (
          <Loader2 size={14} style={{ animation: "sip-spin 0.9s linear infinite" }} />
        ) : (
          <BookmarkPlus size={14} />
        )}
      </button>

      {saved ? (
        <div
          className={`dd-capture-popover ${popoverDirection === "up" ? "is-up" : ""}`}
          role="dialog"
          aria-label="此刻原声锚点"
          data-testid="capture-moment-popover"
        >
          <div className="dd-capture-head">
            <span>已记下此刻原声锚点</span>
            <span className="dd-capture-time">{fmtDuration(saved.audioTime)}</span>
          </div>
          <div className="dd-capture-quote">{saved.text}</div>
          <textarea
            className="dd-capture-note"
            rows={2}
            value={noteDraft}
            onChange={(e) => setNoteDraft(e.target.value)}
            placeholder="补充一句此刻的想法（可选）…"
            data-testid="capture-moment-note-input"
          />
          <div className="dd-capture-actions">
            <button
              type="button"
              className="sip-btn sip-btn--ghost sip-btn--sm"
              onClick={() => setSaved(null)}
            >
              完成
            </button>
            <button
              type="button"
              className="sip-btn sip-btn--primary sip-btn--sm"
              disabled={savingNote || !noteDraft.trim()}
              onClick={() => void handleSaveNote()}
              data-testid="capture-moment-save-note-btn"
            >
              {savingNote ? "保存中…" : "保存想法"}
            </button>
          </div>
        </div>
      ) : null}
    </div>
  );
}

/**
 * 全局底部迷你播放条（CONTRACT §5：切讲与跨视图漫游时持久驻留不断播）。
 */
export function MiniPlayer() {
  const lesson = usePlayerStore((s) => s.lesson);
  const playing = usePlayerStore((s) => s.playing);
  const loading = usePlayerStore((s) => s.loading);
  const currentTime = usePlayerStore((s) => s.currentTime);
  const duration = usePlayerStore((s) => s.duration);
  const rate = usePlayerStore((s) => s.rate);
  const queue = usePlayerStore((s) => s.queue);
  const readingTrack = usePlayerStore((s) => s.readingTrack);
  const loadLesson = usePlayerStore((s) => s.loadLesson);

  const toggle = usePlayerStore((s) => s.toggle);
  const seek = usePlayerStore((s) => s.seek);
  const skip = usePlayerStore((s) => s.skip);
  const setRate = usePlayerStore((s) => s.setRate);
  const playNext = usePlayerStore((s) => s.playNext);
  const close = usePlayerStore((s) => s.close);

  const route = useAppStore((s) => s.route);
  const navigate = useAppStore((s) => s.navigate);

  const [previewSec, setPreviewSec] = useState<number | null>(null);
  const [rateOpen, setRateOpen] = useState(false);
  const hostRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!rateOpen) return;
    const onDown = (e: MouseEvent) => {
      if (!hostRef.current?.contains(e.target as Node)) setRateOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [rateOpen]);

  if (!lesson) return null;

  // 若用户正在阅读该讲，且未开始播放且进度为 0，隐藏底部条避免与顶部伴听卡视觉重复；一旦播放过或切到别处则始终驻留
  const readingActive = route.view === "lesson" && Boolean(readingTrack);
  const onSameLesson = readingActive
    ? isSameTrack(readingTrack, lesson)
    : route.view === "lesson" && route.enid === lesson.enid && route.kind === lesson.kind;
  if (onSameLesson && !playing && currentTime <= 0) {
    return null;
  }
  // 正在阅读另一讲而播放器停在其他讲：明确标注（播放中 / 已暂停）并提供「切到本讲」
  const playingOther = readingActive && !onSameLesson && readingTrack !== null;

  const effDur = duration || lesson.duration || 0;
  const shownTime = previewSec ?? currentTime;

  return (
    <div ref={hostRef} className="dd-mini-player" data-testid="mini-player">
      <button
        type="button"
        className="dd-play-toggle"
        style={{ width: 30, height: 30 }}
        aria-label={playing ? "暂停" : "播放"}
        onClick={toggle}
      >
        {loading ? (
          <Loader2 size={14} style={{ animation: "sip-spin 0.9s linear infinite" }} />
        ) : playing ? (
          <Pause size={14} />
        ) : (
          <Play size={14} style={{ marginLeft: 1 }} />
        )}
      </button>

      <button
        type="button"
        className="dd-mini-info"
        title="点击回到正在播放的单讲"
        onClick={() =>
          navigate({
            view: "lesson",
            kind: lesson.kind,
            enid: lesson.enid,
            productEnid: lesson.productEnid,
          })
        }
      >
        <span className="dd-mini-title">
          {playingOther ? (
            <span className="dd-mini-other-tag" data-testid="mini-player-other-tag">
              {playing || loading ? "正在播放：其他讲" : "上次播放：其他讲"}
            </span>
          ) : null}
          {lesson.title}
        </span>
        <span className="dd-mini-sub">
          {lesson.productTitle}
          {lesson.author ? ` · ${lesson.author}` : ""}
        </span>
      </button>

      {playingOther && readingTrack ? (
        <button
          type="button"
          data-testid="mini-player-switch-btn"
          className="sip-btn sip-btn--secondary sip-btn--sm"
          title={`切换为正在阅读的：${readingTrack.title}`}
          onClick={() => loadLesson(readingTrack, { autoPlay: true })}
        >
          切到本讲
        </button>
      ) : null}

      <div className="dd-player-controls">
        <button
          type="button"
          className="sip-btn sip-btn--ghost sip-btn--icon"
          title="后退 15 秒"
          aria-label="后退 15 秒"
          onClick={() => skip(-15)}
        >
          <RotateCcw size={14} />
        </button>
        <button
          type="button"
          className="sip-btn sip-btn--ghost sip-btn--icon"
          title="前进 15 秒"
          aria-label="前进 15 秒"
          onClick={() => skip(15)}
        >
          <RotateCw size={14} />
        </button>
        <CaptureMomentControl
          shortcutPriority={1}
          popoverDirection="up"
          testId="mini-capture-btn"
        />
        {queue.length > 0 ? (
          <button
            type="button"
            className="sip-btn sip-btn--ghost sip-btn--icon"
            title={`下一讲：${queue[0].title}`}
            aria-label="下一讲"
            onClick={playNext}
          >
            <SkipForward size={14} />
          </button>
        ) : null}
      </div>

      <div className="dd-mini-progress">
        <span className="dd-player-time">{fmtDuration(shownTime)}</span>
        <div style={{ flex: 1 }}>
          <SeekBar currentTime={currentTime} duration={effDur} onSeek={seek} onPreview={setPreviewSec} />
        </div>
        <span className="dd-player-time">{fmtDuration(effDur)}</span>
      </div>

      <div className="dd-player-menu-wrap">
        <button
          type="button"
          className="sip-btn sip-btn--secondary sip-btn--sm dd-rate-btn"
          title="播放倍速"
          onClick={() => setRateOpen((v) => !v)}
        >
          {rate}×
        </button>
        {rateOpen ? (
          <div className="dd-player-menu is-up" role="menu">
            {[...PLAYER_RATES].reverse().map((r) => (
              <button
                key={r}
                type="button"
                className={`dd-player-menu-item ${rate === r ? "is-active" : ""}`}
                onClick={() => {
                  setRate(r);
                  setRateOpen(false);
                }}
              >
                <span>{r === 1 ? "1.0× 正常" : `${r}×`}</span>
                {rate === r ? <Check size={13} /> : null}
              </button>
            ))}
          </div>
        ) : null}
      </div>

      <button
        type="button"
        className="sip-btn sip-btn--ghost sip-btn--icon"
        title="关闭播放条"
        aria-label="关闭播放条"
        onClick={close}
      >
        <X size={14} />
      </button>
    </div>
  );
}

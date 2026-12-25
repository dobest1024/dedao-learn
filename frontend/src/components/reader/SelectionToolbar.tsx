import {
  CheckSquare,
  Clock,
  Copy,
  Highlighter,
  MessageSquarePlus,
  PenLine,
  Sparkles,
  Trash2,
} from "lucide-react";
import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { api, fmtDuration, type Highlight, type HighlightColor, type LessonDetail } from "../../api/client";
import { formatShortcut } from "../../utils/platform";
import { HIGHLIGHT_COLORS } from "./palette";
import { citation, type Anchor } from "./offsets";

export const LAST_HL_COLOR_KEY = "dedao-last-hl-color";

const VALID_HL_COLORS = new Set<HighlightColor>(["amber", "celadon", "indigo", "crimson"]);

export function readLastHighlightColor(): HighlightColor {
  try {
    const raw = window.localStorage.getItem(LAST_HL_COLOR_KEY) as HighlightColor | null;
    if (raw && VALID_HL_COLORS.has(raw)) return raw;
  } catch {}
  return "amber";
}

export function saveLastHighlightColor(color: HighlightColor): void {
  if (!VALID_HL_COLORS.has(color)) return;
  try {
    window.localStorage.setItem(LAST_HL_COLOR_KEY, color);
  } catch {}
}

export type ToolbarTarget =
  | {
      mode: "selection";
      anchor: Anchor;
      rect: { top: number; bottom: number; left: number; width: number };
    }
  | {
      mode: "existing";
      highlight: Highlight;
      rect: { top: number; bottom: number; left: number; width: number };
      openNoteInitially?: boolean;
    };

export interface SelectionToolbarProps {
  target: ToolbarTarget | null;
  detail: LessonDetail;
  /** 若当前正在播放本讲，传入当前播放秒数；否则传 -1 */
  liveAudioTime: number;
  onClose: () => void;
  onCreateHighlight: (opts: {
    anchor: Anchor;
    color: HighlightColor;
    note: string;
    isQuote: boolean;
    audioTime: number;
  }) => Promise<Highlight | null>;
  onUpdateHighlight: (
    id: string,
    patch: { color?: HighlightColor; note?: string; isQuote?: boolean },
  ) => Promise<Highlight | null>;
  onDeleteHighlight: (id: string) => Promise<void>;
  onOpenPoster: (quote: string, note?: string) => void;
  onAskAi: (quote: string) => void;
  onToast: (msg: string, kind?: "info" | "success" | "error") => void;
}

async function copyPlainText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {}
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}

/**
 * 轻纸选文浮条（Sip DESIGN.md §轻纸浮条）：
 * 选区正上方浮出，4 色划线、内联展开写笔记（正在播放本讲时附带 audioTime）、收金句并做海报、问 AI、带出处复制；
 * 点击已有划线可改色 / 编辑笔记 / 做海报 / 删除。
 */
export function SelectionToolbar({
  target,
  detail,
  liveAudioTime,
  onClose,
  onCreateHighlight,
  onUpdateHighlight,
  onDeleteHighlight,
  onOpenPoster,
  onAskAi,
  onToast,
}: SelectionToolbarProps) {
  const barRef = useRef<HTMLDivElement | null>(null);
  const noteInputRef = useRef<HTMLTextAreaElement | null>(null);

  const [noteOpen, setNoteOpen] = useState(false);
  const [noteDraft, setNoteDraft] = useState("");
  const [pickedColor, setPickedColor] = useState<HighlightColor>(() => readLastHighlightColor());
  const [capturedAudioTime, setCapturedAudioTime] = useState<number>(-1);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [busy, setBusy] = useState(false);
  const [pos, setPos] = useState<{ left: number; top: number; below: boolean }>({
    left: -9999,
    top: -9999,
    below: false,
  });

  // 切换目标时重置内联抽屉状态
  useEffect(() => {
    setConfirmDelete(false);
    if (!target) {
      setNoteOpen(false);
      setNoteDraft("");
      return;
    }
    if (target.mode === "existing") {
      setPickedColor(target.highlight.color);
      setNoteDraft(target.highlight.note || "");
      setNoteOpen(Boolean(target.openNoteInitially));
      setCapturedAudioTime(target.highlight.audioTime);
    } else {
      setPickedColor(readLastHighlightColor());
      setNoteDraft("");
      setNoteOpen(false);
      setCapturedAudioTime(liveAudioTime >= 0 ? Math.floor(liveAudioTime) : -1);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target]);

  useEffect(() => {
    if (noteOpen) {
      window.setTimeout(() => noteInputRef.current?.focus(), 20);
    }
  }, [noteOpen]);

  // 计算不超出视口上下左右边界的居中坐标
  useLayoutEffect(() => {
    if (!target) return;
    const compute = () => {
      const el = barRef.current;
      const width = el?.offsetWidth || 340;
      const height = el?.offsetHeight || 44;
      const vw = window.innerWidth;
      const vh = window.innerHeight;
      const cx = target.rect.left + target.rect.width / 2;
      const half = width / 2;
      const clampedLeft = Math.max(half + 12, Math.min(Math.max(half + 12, vw - half - 12), cx));
      const preferTop = target.rect.top - 10;
      const below = preferTop - height < 12;
      const rawTop = below ? target.rect.bottom + 10 : preferTop;
      const clampedTop = below
        ? Math.max(12, Math.min(Math.max(12, vh - height - 12), rawTop))
        : Math.max(height + 12, Math.min(Math.max(height + 12, vh - 12), rawTop));
      setPos({ left: clampedLeft, top: clampedTop, below });
    };
    compute();
    window.addEventListener("resize", compute);
    return () => window.removeEventListener("resize", compute);
  }, [target, noteOpen]);

  // 点击浮条外部或按 Esc 关闭
  useEffect(() => {
    if (!target) return;
    const onDown = (e: MouseEvent) => {
      if (barRef.current?.contains(e.target as Node)) return;
      onClose();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    document.addEventListener("mousedown", onDown);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      window.removeEventListener("keydown", onKey);
    };
  }, [target, onClose]);

  if (!target || typeof document === "undefined") return null;

  const selectedText = target.mode === "selection" ? target.anchor.text : target.highlight.text;

  const handlePrimaryHighlight = async () => {
    if (busy || target.mode !== "selection") return;
    const color = readLastHighlightColor();
    setPickedColor(color);
    saveLastHighlightColor(color);
    setBusy(true);
    try {
      const audioSec = liveAudioTime >= 0 ? Math.floor(liveAudioTime) : -1;
      await onCreateHighlight({
        anchor: target.anchor,
        color,
        note: noteDraft.trim(),
        isQuote: Boolean(noteDraft.trim()),
        audioTime: audioSec,
      });
      window.getSelection()?.removeAllRanges();
      onClose();
    } finally {
      setBusy(false);
    }
  };

  const handleSwatchClick = async (color: HighlightColor) => {
    if (busy) return;
    setPickedColor(color);
    saveLastHighlightColor(color);
    if (noteOpen && target.mode === "selection") {
      // 正在写新笔记时点颜色仅切换预设色，等点保存一起提交
      return;
    }
    setBusy(true);
    try {
      if (target.mode === "selection") {
        const audioSec = liveAudioTime >= 0 ? Math.floor(liveAudioTime) : -1;
        await onCreateHighlight({
          anchor: target.anchor,
          color,
          note: "",
          isQuote: false,
          audioTime: audioSec,
        });
        window.getSelection()?.removeAllRanges();
        onClose();
      } else {
        await onUpdateHighlight(target.highlight.id, { color });
      }
    } finally {
      setBusy(false);
    }
  };

  const handleSaveNote = async () => {
    if (busy) return;
    setBusy(true);
    try {
      const cleanNote = noteDraft.trim();
      if (target.mode === "selection") {
        const audioSec =
          capturedAudioTime >= 0
            ? capturedAudioTime
            : liveAudioTime >= 0
              ? Math.floor(liveAudioTime)
              : -1;
        await onCreateHighlight({
          anchor: target.anchor,
          color: pickedColor,
          note: cleanNote,
          isQuote: Boolean(cleanNote),
          audioTime: audioSec,
        });
        window.getSelection()?.removeAllRanges();
        onClose();
      } else {
        await onUpdateHighlight(target.highlight.id, { note: cleanNote, color: pickedColor });
        onClose();
      }
    } finally {
      setBusy(false);
    }
  };

  const handleQuoteAndPoster = async () => {
    if (busy) return;
    setBusy(true);
    try {
      if (target.mode === "selection") {
        const audioSec = liveAudioTime >= 0 ? Math.floor(liveAudioTime) : -1;
        await onCreateHighlight({
          anchor: target.anchor,
          color: pickedColor,
          note: noteDraft.trim(),
          isQuote: true,
          audioTime: audioSec,
        });
        window.getSelection()?.removeAllRanges();
      } else if (!target.highlight.isQuote) {
        await onUpdateHighlight(target.highlight.id, { isQuote: true });
      }
      onOpenPoster(selectedText, target.mode === "existing" ? target.highlight.note : noteDraft.trim());
      onClose();
    } finally {
      setBusy(false);
    }
  };

  const handleCopy = async () => {
    const formatted = citation(selectedText, detail.productTitle, detail.lesson.title, detail.author);
    const ok = await copyPlainText(formatted);
    onToast(ok ? "已带出处复制" : "复制失败", ok ? "success" : "error");
    window.getSelection()?.removeAllRanges();
    onClose();
  };

  const handleAskAi = () => {
    onAskAi(selectedText);
    window.getSelection()?.removeAllRanges();
    onClose();
  };

  const handleDeleteClick = () => {
    if (target.mode !== "existing" || busy) return;
    if (target.highlight.note && target.highlight.note.trim().length > 0 && !confirmDelete) {
      setConfirmDelete(true);
      return;
    }
    void handleDelete();
  };

  const handleDelete = async () => {
    if (target.mode !== "existing" || busy) return;
    setBusy(true);
    try {
      await onDeleteHighlight(target.highlight.id);
      setConfirmDelete(false);
      onClose();
    } finally {
      setBusy(false);
    }
  };

  const handleCreateAction = async () => {
    if (!target || busy) return;
    const text = (target.mode === "existing" ? target.highlight.text : target.anchor.text).trim();
    if (!text) return;
    setBusy(true);
    try {
      await api.createAction({
        highlightId: target.mode === "existing" ? target.highlight.id : undefined,
        productEnid: detail.productEnid,
        productTitle: detail.productTitle,
        lessonKind: detail.lesson.kind,
        lessonEnid: detail.lesson.enid,
        lessonTitle: detail.lesson.title,
        text: text.slice(0, 160),
      });
      onToast("已加入知识本「行动清单」", "success");
      onClose();
    } catch (e) {
      onToast((e as Error).message || "加入行动清单失败", "error");
    } finally {
      setBusy(false);
    }
  };

  return createPortal(
    <div
      ref={barRef}
      role="toolbar"
      aria-label="选文工具条"
      data-testid="selection-toolbar"
      className={`dd-sel-toolbar ${pos.below ? "is-below" : ""}`}
      style={{ left: pos.left, top: pos.top }}
      onMouseDown={(e) => {
        // 阻止点击按钮时清掉浏览器正文选区（输入框除外）
        if ((e.target as HTMLElement).tagName !== "TEXTAREA") {
          e.preventDefault();
        }
      }}
    >
      <div className="dd-sel-row">
        {target.mode === "selection" ? (
          <button
            type="button"
            className="dd-sel-action dd-sel-primary-hl"
            data-testid="sel-highlight-btn"
            title={`按上次颜色一键划线`}
            disabled={busy}
            onClick={() => void handlePrimaryHighlight()}
          >
            <Highlighter size={13} />
            <span
              aria-hidden="true"
              className="dd-sel-primary-dot"
              style={{
                background:
                  HIGHLIGHT_COLORS.find((c) => c.id === pickedColor)?.dotVar ||
                  "var(--hl-amber-line)",
              }}
            />
            <span>划线</span>
          </button>
        ) : null}

        <div className="dd-sel-swatches" role="group" aria-label="划线颜色">
          {HIGHLIGHT_COLORS.map((c) => (
            <button
              key={c.id}
              type="button"
              title={`划线 · ${c.label}`}
              aria-label={`划线 ${c.label}`}
              data-testid={`hl-color-${c.id}`}
              className={`dd-sel-dot ${pickedColor === c.id ? "is-active" : ""}`}
              style={{ background: c.dotVar }}
              onClick={() => void handleSwatchClick(c.id)}
            />
          ))}
        </div>

        <span className="dd-sel-sep" />

        <button
          type="button"
          className="dd-sel-action"
          data-testid="sel-note-btn"
          onClick={() => {
            if (!noteOpen && target.mode === "selection" && liveAudioTime >= 0) {
              setCapturedAudioTime(Math.floor(liveAudioTime));
            }
            setNoteOpen((v) => !v);
          }}
        >
          <PenLine size={13} />
          <span>{target.mode === "existing" && target.highlight.note ? "改笔记" : "写笔记"}</span>
        </button>

        <button
          type="button"
          className="dd-sel-action is-quote"
          data-testid="sel-poster-btn"
          onClick={() => void handleQuoteAndPoster()}
        >
          <Sparkles size={13} />
          <span>{target.mode === "existing" ? "做海报" : "收金句"}</span>
        </button>

        <button
          type="button"
          className="dd-sel-action"
          data-testid="sel-ai-btn"
          onClick={handleAskAi}
        >
          <MessageSquarePlus size={13} />
          <span>问 AI</span>
        </button>

        <button
          type="button"
          className="dd-sel-action"
          data-testid="sel-action-btn"
          disabled={busy}
          onClick={() => void handleCreateAction()}
        >
          <CheckSquare size={13} />
          <span>转行动</span>
        </button>

        <button
          type="button"
          className="dd-sel-action"
          data-testid="sel-copy-btn"
          onClick={() => void handleCopy()}
        >
          <Copy size={13} />
          <span>复制</span>
        </button>

        {target.mode === "existing" ? (
          <>
            <span className="dd-sel-sep" />
            {confirmDelete ? (
              <div className="dd-sel-confirm-group" data-testid="sel-delete-confirm-group">
                <button
                  type="button"
                  className="dd-sel-action dd-sel-confirm-btn"
                  data-testid="sel-delete-confirm"
                  disabled={busy}
                  onClick={() => void handleDelete()}
                >
                  确认删除
                </button>
                <button
                  type="button"
                  className="dd-sel-action dd-sel-cancel-btn"
                  data-testid="sel-delete-cancel"
                  disabled={busy}
                  onClick={() => setConfirmDelete(false)}
                >
                  取消
                </button>
              </div>
            ) : (
              <button
                type="button"
                className="dd-sel-action is-danger"
                title="删除划线"
                aria-label="删除划线"
                data-testid="sel-delete-btn"
                onClick={handleDeleteClick}
              >
                <Trash2 size={13} />
              </button>
            )}
          </>
        ) : null}
      </div>

      {noteOpen ? (
        <div className="dd-sel-note-box">
          <textarea
            ref={noteInputRef}
            className="dd-sel-note-input"
            data-testid="sel-note-input"
            placeholder={`写下你的想法（${formatShortcut("Enter")} 保存）…`}
            value={noteDraft}
            onChange={(e) => setNoteDraft(e.target.value)}
            onKeyDown={(e) => {
              if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
                e.preventDefault();
                void handleSaveNote();
              }
            }}
          />
          <div className="dd-sel-note-foot">
            {capturedAudioTime >= 0 ? (
              <span className="dd-sel-audio-anchor" title="已自动锚定当前收听时间点">
                <Clock size={12} /> 锚定音频 {fmtDuration(capturedAudioTime)}
              </span>
            ) : (
              <span style={{ fontSize: 11, color: "var(--muted)" }}>{formatShortcut("Enter")} 快速保存</span>
            )}
            <div style={{ display: "flex", gap: 6 }}>
              <button
                type="button"
                className="sip-btn sip-btn--ghost sip-btn--sm"
                onClick={() => setNoteOpen(false)}
              >
                取消
              </button>
              <button
                type="button"
                className="sip-btn sip-btn--primary sip-btn--sm"
                data-testid="sel-note-save"
                disabled={busy}
                onClick={() => void handleSaveNote()}
              >
                保存
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </div>,
    document.body,
  );
}

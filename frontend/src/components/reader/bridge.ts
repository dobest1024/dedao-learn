/**
 * 阅读器与右侧伴读栏的共享实时桥（属于 reader 模块内部状态）。
 * 让 <LessonView kind enid /> 与 <CompanionPanel /> 无需通过 App.tsx 透传回调即可实时同步：
 * - 当前打开的 LessonDetail
 * - 当前单讲的 Highlight 列表（增删改双向同步）
 * - 点击伴读栏划线 → 正文平滑滚动并闪烁对应段落
 */
import { create } from "zustand";
import type { Highlight, LessonDetail } from "../../api/client";

export interface FocusRequest {
  blockIndex: number;
  highlightId?: string;
  nonce: number;
}

export interface ReaderBridgeState {
  detail: LessonDetail | null;
  loading: boolean;
  highlights: Highlight[];
  focusReq: FocusRequest | null;

  setDetail: (detail: LessonDetail | null, loading?: boolean) => void;
  setHighlights: (list: Highlight[]) => void;
  upsertHighlight: (h: Highlight) => void;
  removeHighlight: (id: string) => void;
  requestFocusBlock: (blockIndex: number, highlightId?: string) => void;
}

export const useReaderBridge = create<ReaderBridgeState>((set) => ({
  detail: null,
  loading: false,
  highlights: [],
  focusReq: null,

  setDetail: (detail, loading = false) => set({ detail, loading }),
  setHighlights: (highlights) => set({ highlights }),
  upsertHighlight: (h) =>
    set((s) => {
      const idx = s.highlights.findIndex((x) => x.id === h.id);
      if (idx >= 0) {
        const next = [...s.highlights];
        next[idx] = h;
        return { highlights: next };
      }
      return { highlights: [h, ...s.highlights] };
    }),
  removeHighlight: (id) =>
    set((s) => ({
      highlights: s.highlights.filter((x) => x.id !== id),
    })),
  requestFocusBlock: (blockIndex, highlightId) =>
    set({
      focusReq: { blockIndex, highlightId, nonce: Date.now() + Math.random() },
    }),
}));

import { useLearningSession } from "../../stores/learningSession";
import {
  ArrowLeft,
  Brain,
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  Download,
  Loader2,
  Lock,
  LogIn,
  Maximize2,
  Minimize2,
  PanelLeftClose,
  PanelLeftOpen,
  PanelRight,
  Play,
  RefreshCw,
  X,
  Zap,
} from "lucide-react";
import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import {
  api,
  ApiError,
  type ApiErrorCode,
  apiUrl,
  fmtDuration,
  imgUrl,
  type Block,
  type Category,
  type ColorMode,
  type Highlight,
  type HighlightColor,
  type LessonDetail,
  type LessonKind,
  type Run,
} from "../../api/client";
import { DEFAULT_SETTINGS, detectWailsHost, resolveContentBackTarget, useAppStore } from "../../stores/app";
import { isMacWails } from "../../utils/platform";
import { copyImageToClipboard, saveImageToDisk } from "../../utils/imageActions";
import { trackFromDetail, usePlayerStore } from "../../stores/player";
import {
  READER_FONTS,
  resolveEffectiveMode,
  resolveReaderFontFamily,
  SIP_THEMES,
} from "../../theme/tokens";
import { FeynmanDrawer } from "../companion/FeynmanDrawer";
import { CompanionPlayer } from "../player/CompanionPlayer";
import { useReaderBridge } from "./bridge";
import { computeEffectiveReaderWidth } from "./readingLayout";
import { captureAnchor, locateHighlights, nearestBlock } from "./relocate";
import { rangeToAnchor, segmentRuns, type Anchor } from "./offsets";
import { SelectionToolbar, type ToolbarTarget } from "./SelectionToolbar";
import "./reader.css";

export interface LessonViewProps {
  kind?: LessonKind;
  enid?: string;
  /** 该讲所属课程有可用的课程目录中栏（无论当前是否收起） */
  hasOutlinePane?: boolean;
  outlineHidden?: boolean;
  onToggleOutline?: () => void;
  /** 所属课程是否在已购书房（用于顶栏返回目标判定） */
  courseInLibrary?: boolean | null;
  /** 所属课程分类（bauhinia | odob | ebook） */
  courseCategory?: Category | null;
}

export const READER_WIDTH_PRESETS: { w: number; label: string }[] = [
  { w: 600, label: "窄版" },
  { w: 680, label: "标准" },
  { w: 820, label: "宽屏" },
  { w: 0, label: "全面撑开" },
];

export function isReaderWidthPresetActive(currentWidth: number, presetWidth: number): boolean {
  if (presetWidth === 0) {
    return currentWidth === 0;
  }
  return currentWidth > 0 && Math.abs(currentWidth - presetWidth) <= 35;
}

/** 保证 runs 拼接与 block.text 完全一致，确保 rune 偏移零误差（CONTRACT §3）。 */
function normalizeBlockRuns(block: Block): Run[] {
  const runs = block.runs;
  if (runs && runs.length > 0) {
    const joined = runs.map((r) => r.text).join("");
    if (joined === block.text) return runs;
  }
  return [{ text: block.text || "" }];
}

/** 将列表项展开成与 block.text 完全对齐的单一 Run 序列，并返回每项对应的切片区间。 */
function normalizeListRuns(block: Block): { flatRuns: Run[]; itemSpans: [number, number][] } {
  const rawItems: Run[][] =
    block.items && block.items.length > 0
      ? block.items
      : (block.text || "").split("\n").map((line) => [{ text: line }]);

  const joinedWithNewline = rawItems.map((it) => it.map((r) => r.text).join("")).join("\n");
  const useNewline = joinedWithNewline === block.text;
  const joinedPlain = rawItems.map((it) => it.map((r) => r.text).join("")).join("");

  if (!useNewline && joinedPlain !== block.text) {
    // 兜底：直接按 block.text 换行拆分，确保 DOM 文本严格等于 block.text
    const lines = (block.text || "").split("\n");
    const flatRuns: Run[] = [];
    const itemSpans: [number, number][] = [];
    let cursor = 0;
    lines.forEach((line, idx) => {
      const text = idx < lines.length - 1 ? `${line}\n` : line;
      flatRuns.push({ text });
      itemSpans.push([cursor, cursor + text.length]);
      cursor += text.length;
    });
    return { flatRuns, itemSpans };
  }

  const flatRuns: Run[] = [];
  const itemSpans: [number, number][] = [];
  let cursor = 0;
  rawItems.forEach((item, idx) => {
    const start = cursor;
    for (const r of item) {
      flatRuns.push(r);
      cursor += r.text.length;
    }
    if (useNewline && idx < rawItems.length - 1) {
      flatRuns.push({ text: "\n" });
      cursor += 1;
    }
    itemSpans.push([start, cursor]);
  });
  return { flatRuns, itemSpans };
}

function isSafeHttpUrl(url?: string): boolean {
  return Boolean(url && /^https?:\/\//i.test(url.trim()));
}

/** 解析文稿内嵌音频块地址：仅放行 /api/media 代理地址或 http(s) 音频直链；纯音频 aliasId 由顶部 CompanionPlayer 承载，返回空串跳过。 */
function resolveInlineAudioSrc(rawUrl?: string): string {
  const raw = (rawUrl || "").trim();
  if (!raw) return "";
  if (/^\/api\/media\b/.test(raw)) return apiUrl(raw);
  if (/^https?:\/\//i.test(raw)) return apiUrl("/api/media?u=" + encodeURIComponent(raw));
  return "";
}

function formatDate(ts: number): string {
  if (!ts) return "";
  const d = new Date(ts * 1000);
  if (Number.isNaN(d.getTime())) return "";
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

export function LessonView(props: LessonViewProps) {
  const route = useAppStore((s) => s.route);
  const loggedIn = useAppStore((s) => s.loggedIn);
  const activeCourseEnid = useAppStore((s) => s.activeCourseEnid);
  const activeCourseKind = useAppStore((s) => s.activeCourseKind);
  const savedCollapsed = useAppStore((s) => s.outlineCollapsed);
  const outlineCollapsed = props.outlineHidden ?? savedCollapsed;
  const toggleOutline = useAppStore((s) => s.toggleOutline);
  const navigate = useAppStore((s) => s.navigate);
  const focused = useAppStore(s => s.focused);
  const goBack = useAppStore((s) => s.goBack);
  const setLoginModalOpen = useAppStore((s) => s.setLoginModalOpen);
  const settings = useAppStore((s) => s.settings);
  const updateSettings = useAppStore((s) => s.updateSettings);
  const companionOpen = useAppStore((s) => !s.focused && s.companionOpen);
  const toggleCompanion = useAppStore((s) => s.toggleCompanion);
  const openCompanionConnections = useAppStore((s) => s.openCompanionConnections);
  const openPoster = useAppStore((s) => s.openPoster);
  const askAiWithSelection = useAppStore((s) => s.askAiWithSelection);
  const highlightVersion = useAppStore((s) => s.highlightVersion);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);
  const bumpLibrary = useAppStore((s) => s.bumpLibrary);
  const toast = useAppStore((s) => s.toast);

  const kind: LessonKind = props.kind || route.kind || "course";
  const enid: string = props.enid || route.enid || "";
  const fromCatalog = Boolean(route.fromCatalog);

  const detail = useReaderBridge((s) => s.detail);
  const rawHighlights = useReaderBridge((s) => s.highlights);
  const { found: highlights, missing } = useMemo(
    () => locateHighlights(detail?.blocks || [], rawHighlights),
    [detail, rawHighlights],
  );
  const [repairId, setRepairId] = useState("");
  const repair = missing.find((h) => h.id === repairId);
  const focusReq = useReaderBridge((s) => s.focusReq);
  const setBridgeDetail = useReaderBridge((s) => s.setDetail);
  const setBridgeHighlights = useReaderBridge((s) => s.setHighlights);
  const upsertBridgeHighlight = useReaderBridge((s) => s.upsertHighlight);
  const removeBridgeHighlight = useReaderBridge((s) => s.removeHighlight);

  const playerLesson = usePlayerStore((s) => s.lesson);
  const playerPlaying = usePlayerStore((s) => s.playing);
  const playerCurrentTime = usePlayerStore((s) => s.currentTime);

  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [errorCode, setErrorCode] = useState<ApiErrorCode | null>(null);
  const [isRead, setIsRead] = useState(false);
  const [downloadState, setDownloadState] = useState<"idle" | "busy" | "cached">("idle");
  const [aaOpen, setAaOpen] = useState(false);
  const [lightbox, setLightbox] = useState<{ url: string; legend?: string } | null>(null);
  const [toolbarTarget, setToolbarTarget] = useState<ToolbarTarget | null>(null);
  const [flashingBlock, setFlashingBlock] = useState<number | null>(null);
  const [related,setRelated]=useState<import("../../api/client").BrainConnection[]>([]);
  const connectionsCount = related.length;

  const scrollRef = useRef<HTMLDivElement | null>(null);
  const articleBodyRef = useRef<HTMLDivElement | null>(null);
  const bottomSentinelRef = useRef<HTMLDivElement | null>(null);
  const aaAnchorRef = useRef<HTMLDivElement | null>(null);
  const lastReadActivityRef = useRef<number>(Date.now());
  const readMarkedRef = useRef<boolean>(false);
  const lessonRequest = useRef(0);
  const highlightRequest = useRef(0);
  const scrolledHighlightRef = useRef<string | null>(null);
  const macTrafficInset = isMacWails(detectWailsHost());
  const account = useAppStore((s) => s.user?.uidHazy);
  const loadedKeyRef = useRef<string>("");
  const undoStackRef = useRef<
    Array<
      | { kind: "create"; createdId: string }
      | { kind: "delete"; snapshot: Highlight }
      | { kind: "recolor"; id: string; prevColor: HighlightColor }
    >
  >([]);
  const undoBusyRef = useRef(false);
  const prevReaderWidthRef = useRef<number>(
    settings.readerWidth > 0 ? settings.readerWidth : DEFAULT_SETTINGS.readerWidth,
  );

  const pushUndo = useCallback(
    (
      entry:
        | { kind: "create"; createdId: string }
        | { kind: "delete"; snapshot: Highlight }
        | { kind: "recolor"; id: string; prevColor: HighlightColor },
    ) => {
      const next = [...undoStackRef.current, entry];
      undoStackRef.current = next.length > 20 ? next.slice(next.length - 20) : next;
    },
    [],
  );

  useEffect(() => {
    undoStackRef.current = [];
  }, [kind, enid]);

  useEffect(() => {
    if (settings.readerWidth > 0) {
      prevReaderWidthRef.current = settings.readerWidth;
    }
  }, [settings.readerWidth]);

  // 加载单讲详情与本讲划线（默认走 SQLite 0ms 本地缓存；refresh=true 强制从得到刷新并写回 SQLite）
  const fetchLesson = useCallback(
    async (refresh = false) => {
      if (!enid) return;
      const request = ++lessonRequest.current;
      const highlightSeq = ++highlightRequest.current;
      const targetKey = `${kind}:${enid}`;
      const hasExisting =
        refresh &&
        loadedKeyRef.current === targetKey &&
        Boolean(useReaderBridge.getState().detail);

      if (hasExisting) {
        setRefreshing(true);
      } else {
        loadedKeyRef.current = "";
        setLoading(true);
        setBridgeDetail(null, true);
        setBridgeHighlights([]);
      }
      setError(null);
      setErrorCode(null);
      setToolbarTarget(null);

      try {
        const [d, hlPage] = await Promise.all([
          api.lesson(kind, enid, refresh),
          api.highlights({ lesson: enid, limit: 500 }).catch(() => ({ list: [] as Highlight[], total: 0 })),
        ]);
        if (request !== lessonRequest.current) return;
        let mergedHighlights: Highlight[] = hlPage.list || [];
        if (d.lesson?.enid && d.lesson.enid !== enid) {
          const resolvedHlPage = await api
            .highlights({ lesson: d.lesson.enid, limit: 500 })
            .catch(() => ({ list: [] as Highlight[], total: 0 }));
          const byId = new Map<string, Highlight>();
          for (const h of [...(resolvedHlPage.list || []), ...mergedHighlights]) {
            if (h?.id) byId.set(h.id, h);
          }
          mergedHighlights = [...byId.values()];
        }
        if (request !== lessonRequest.current) return;
        loadedKeyRef.current = targetKey;
        setBridgeDetail(d, false);
        if (highlightSeq === highlightRequest.current) setBridgeHighlights(mergedHighlights);
        setIsRead(Boolean(d.lesson.isRead));
        readMarkedRef.current = Boolean(d.lesson.isRead);
        setDownloadState(d.lesson.audioCached ? "cached" : "idle");
        if (!hasExisting) {
          scrollRef.current?.scrollTo({ top: 0, behavior: "instant" });
        }
        lastReadActivityRef.current = Date.now();
        if (refresh) {
          toast("已刷新文稿内容", "success");
        }
      } catch (e) {
        if (request !== lessonRequest.current) return;
        if (hasExisting) {
          toast((e as Error).message || "刷新文稿失败", "error");
        } else {
          setError((e as Error).message || "单讲文稿加载失败");
          setErrorCode(e instanceof ApiError ? e.code : null);
          setBridgeDetail(null, false);
        }
      } finally {
        if (request === lessonRequest.current) {
          setLoading(false);
          setRefreshing(false);
        }
      }
    },
    [enid, kind, setBridgeDetail, setBridgeHighlights, toast],
  );

  useLayoutEffect(() => {
    void fetchLesson(false);
    return () => {
      lessonRequest.current++;
      highlightRequest.current++;
    };
  }, [fetchLesson, loggedIn, account]);

  // 外部（如知识本或伴读栏）触发 highlightVersion 更新时重拉本讲划线（兼容 topic_encode_id -> alias_id 解析后的真实单讲 ID）
  useEffect(() => {
    if (!enid || highlightVersion === 0 || !detail || detail !== useReaderBridge.getState().detail) return;
    const request = ++highlightRequest.current;
    const resolvedLessonEnid = useReaderBridge.getState().detail?.lesson.enid || enid;
    const req =
      resolvedLessonEnid !== enid
        ? Promise.all([
            api
              .highlights({ lesson: resolvedLessonEnid, limit: 500 })
              .catch(() => ({ list: [] as Highlight[], total: 0 })),
            api
              .highlights({ lesson: enid, limit: 500 })
              .catch(() => ({ list: [] as Highlight[], total: 0 })),
          ]).then(([a, b]) => {
            const byId = new Map<string, Highlight>();
            for (const h of [...(a.list || []), ...(b.list || [])]) {
              if (h?.id) byId.set(h.id, h);
            }
            return [...byId.values()];
          })
        : api.highlights({ lesson: resolvedLessonEnid, limit: 500 }).then((res) => res.list || []);
    req.then((list) => {
      if (request === highlightRequest.current) setBridgeHighlights(list);
    }).catch(() => {});
  }, [enid, kind, highlightVersion, setBridgeHighlights]);

  // 点击外部关闭 Aa 排版浮层
  useEffect(() => {
    if (!aaOpen) return;
    const onDown = (e: MouseEvent) => {
      if (!aaAnchorRef.current?.contains(e.target as Node)) setAaOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setAaOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      window.removeEventListener("keydown", onKey);
    };
  }, [aaOpen]);

  // 灯箱 Esc 关闭
  useEffect(() => {
    if (!lightbox) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setLightbox(null);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [lightbox]);

  const { positions } = useLearningSession();
  const positionKey = kind + ":" + enid;
  // 仅离开当前讲时记录段落锚点，不在每次滚动时遍历正文。
  useLayoutEffect(() => {
    const root = scrollRef.current;
    if (!root || loading || !detail || loadedKeyRef.current !== positionKey) return;
    const saved = positions.get(positionKey);
    if (saved && route.blockIndex == null && !route.highlightId) {
      const anchor = saved.block && root.querySelector<HTMLElement>('[data-block="' + saved.block + '"]');
      const top = anchor
        ? root.scrollTop + anchor.getBoundingClientRect().top - root.getBoundingClientRect().top - (saved.offset ?? 0)
        : saved.top;
      root.scrollTo({ top, behavior: "instant" });
    }
    return () => {
      const top = root.scrollTop;
      const edge = root.getBoundingClientRect().top;
      const block = top > 0 ? Array.from(root.querySelectorAll<HTMLElement>("[data-block]"))
        .find(node => node.getBoundingClientRect().bottom > edge) : undefined;
      positions.set(positionKey, { top, block: block?.dataset.block, offset: block && block.getBoundingClientRect().top - edge });
    };
  }, [loading, positionKey, positions, Boolean(detail)]);

  // 路由跳入定位（如从漫步/搜索/知识本带 blockIndex 跳回原讲）
  const flashAndScrollBlock = useCallback((blockIdx: number) => {
    const body = articleBodyRef.current;
    if (!body) return;
    const targetEl = body.querySelector(`[data-block="${blockIdx}"]`) as HTMLElement | null;
    if (!targetEl) return;
    targetEl.scrollIntoView({ behavior: "smooth", block: "center" });
    setFlashingBlock(blockIdx);
    window.setTimeout(() => {
      setFlashingBlock((cur) => (cur === blockIdx ? null : cur));
    }, 1500);
  }, []);

  useEffect(() => {
    scrolledHighlightRef.current = null;
  }, [enid, route.highlightId]);

  useEffect(() => {
    if (loading || !detail) return;
    if (!route.highlightId && typeof route.blockIndex === "number") {
      const t = window.setTimeout(() => flashAndScrollBlock(route.blockIndex!), 100);
      return () => window.clearTimeout(t);
    }
    if (route.highlightId && scrolledHighlightRef.current !== route.highlightId) {
      const hit = highlights.find((h) => h.id === route.highlightId);
      if (hit) {
        scrolledHighlightRef.current = route.highlightId;
        const t = window.setTimeout(() => flashAndScrollBlock(hit.blockIndex), 100);
        return () => window.clearTimeout(t);
      }
    }
  }, [loading, detail, route.blockIndex, route.highlightId, highlights, flashAndScrollBlock]);

  // 伴读栏点击某条划线 → 滚动定位
  useEffect(() => {
    if (!focusReq || !detail) return;
    const block = focusReq.highlightId ? highlights.find(h=>h.id===focusReq.highlightId)?.blockIndex : focusReq.blockIndex;
    if (block != null) flashAndScrollBlock(block);
  }, [focusReq, detail, flashAndScrollBlock]);

  // 滚动活跃阅读：每 15 秒上报一次 modality:"read" 脉冲
  useEffect(() => {
    if (!detail) return;
    let activeSec = 0;
    const timer = window.setInterval(() => {
      if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
      if (Date.now() - lastReadActivityRef.current > 30_000) return;
      activeSec += 1;
      if (activeSec >= 15) {
        activeSec = 0;
        void api
          .pulse({
            productEnid: detail.productEnid,
            lessonEnid: detail.lesson.enid,
            modality: "read",
            seconds: 15,
          })
          .catch(() => {});
      }
    }, 1000);
    return () => window.clearInterval(timer);
  }, [detail]);

  // 标记已读函数
  const markLessonRead = useCallback(
    async (silent = true) => {
      if (!detail || readMarkedRef.current) return;
      readMarkedRef.current = true;
      const key = loadedKeyRef.current;
      const pos =
        playerLesson?.enid === detail.lesson.enid
          ? Math.floor(usePlayerStore.getState().currentTime)
          : detail.lesson.listenPosition || 0;
      try {
        await api.saveProgress(detail.lesson.kind, detail.lesson.enid, {
          position: pos,
          duration: detail.audio?.duration || detail.lesson.duration || 0,
          read: true,
        });
        bumpLibrary();
        if (key !== loadedKeyRef.current) return;
        setIsRead(true);
        if (!silent) toast("已标记为学完", "success");
      } catch {
        if (key !== loadedKeyRef.current) return;
        readMarkedRef.current = false;
        if (!silent) toast("学完状态保存失败，请重试", "error");
      }
    },
    [detail, playerLesson?.enid, bumpLibrary, toast],
  );

  // 读到底自动标记已读
  useEffect(() => {
    const sentinel = bottomSentinelRef.current;
    const root = scrollRef.current;
    if (!sentinel || !root || !detail || loading) return;
    let armed = false;
    const armTimer = window.setTimeout(() => {
      armed = true;
    }, 1200);
    const io = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting && (armed || root.scrollTop > 40)) {
            void markLessonRead(true);
          }
        }
      },
      { root, threshold: 0.6 },
    );
    io.observe(sentinel);
    return () => {
      window.clearTimeout(armTimer);
      io.disconnect();
    };
  }, [detail, loading, markLessonRead]);

  // 按 blockIndex 归组划线（按创建时间升序，后划的覆盖重叠区；blockIndex < 0 为整讲自由笔记跳过正文内联染色）
  const marksByBlock = useMemo(() => {
    const map = new Map<number, Highlight[]>();
    const sorted = [...highlights].sort((a, b) => a.createdAt - b.createdAt);
    for (const h of sorted) {
      if (h.blockIndex < 0) continue;
      const arr = map.get(h.blockIndex) || [];
      arr.push(h);
      map.set(h.blockIndex, arr);
    }
    return map;
  }, [highlights]);

  // 捕获正文选区 → 弹出轻纸浮条
  const inspectSelection = useCallback(() => {
    if (!detail || !articleBodyRef.current) return;
    const sel = window.getSelection();
    if (!sel || sel.rangeCount === 0 || sel.isCollapsed) {
      setToolbarTarget((prev) => (prev?.mode === "selection" ? null : prev));
      return;
    }
    const range = sel.getRangeAt(0);
    if (!articleBodyRef.current.contains(range.commonAncestorContainer)) {
      return;
    }
    const anchor = rangeToAnchor(articleBodyRef.current, range, (idx) => detail.blocks[idx]?.text);
    if (!anchor) {
      setToolbarTarget((prev) => (prev?.mode === "selection" ? null : prev));
      return;
    }
    if (repair) {
      sel.removeAllRanges();
      if (window.confirm("将原笔记重新关联到「" + anchor.text.slice(0, 80) + "」？原摘录会保留。")) {
        const context = captureAnchor(detail.blocks[anchor.blockIndex].text || "", anchor);
        void api
          .updateHighlight(repair.id, { anchor: context })
          .then((h) => {
            if (useReaderBridge.getState().detail === detail) upsertBridgeHighlight(h);
            bumpHighlights();
            setRepairId("");
          })
          .catch((e) => toast(e.message, "error"));
      }
      return;
    }
    const r = range.getBoundingClientRect();
    if (r.width === 0 && r.height === 0) return;
    setToolbarTarget({
      mode: "selection",
      anchor,
      rect: { top: r.top, bottom: r.bottom, left: r.left, width: r.width },
    });
  }, [detail,repair,upsertBridgeHighlight,bumpHighlights,toast]);

  const handleOpenExistingHighlight = useCallback(
    (e: React.MouseEvent<HTMLElement>, hl: Highlight, openNoteInitially = false) => {
      e.stopPropagation();
      const sel = window.getSelection();
      if (sel && !sel.isCollapsed) return;
      const r = e.currentTarget.getBoundingClientRect();
      setToolbarTarget({
        mode: "existing",
        highlight: hl,
        rect: { top: r.top, bottom: r.bottom, left: r.left, width: r.width },
        openNoteInitially,
      });
    },
    [],
  );

  // 划线 CRUD
  const handleCreateHighlight = useCallback(
    async (opts: {
      anchor: Anchor;
      color: HighlightColor;
      note: string;
      isQuote: boolean;
      audioTime: number;
    }): Promise<Highlight | null> => {
      if (!detail) return null;
      // 若完全同区间已有划线，直接转为更新
      const dup = highlights.find(
        (h) =>
          h.blockIndex === opts.anchor.blockIndex &&
          h.startOffset === opts.anchor.startOffset &&
          h.endOffset === opts.anchor.endOffset,
      );
      try {
        if (dup) {
          const prevColor = dup.color;
          const updated = await api.updateHighlight(dup.id, {
            color: opts.color,
            note: opts.note || dup.note,
            isQuote: opts.isQuote || dup.isQuote,
          });
          if (prevColor !== opts.color) {
            pushUndo({ kind: "recolor", id: dup.id, prevColor });
          }
          if (useReaderBridge.getState().detail === detail) upsertBridgeHighlight(updated);
          bumpHighlights();
          toast(opts.note ? "已更新笔记" : opts.isQuote ? "已收录金句" : "已更新划线", "success");
          return updated;
        }
        const created = await api.createHighlight({
          productEnid: detail.productEnid,
          productTitle: detail.productTitle,
          lessonEnid: detail.lesson.enid,
          lessonKind: detail.lesson.kind,
          lessonTitle: detail.lesson.title,
          author: detail.author,
          blockIndex: opts.anchor.blockIndex,
          startOffset: opts.anchor.startOffset,
          endOffset: opts.anchor.endOffset,
          anchor: captureAnchor(detail.blocks[opts.anchor.blockIndex].text || "",opts.anchor),
          text: opts.anchor.text,
          note: opts.note,
          audioTime: opts.audioTime,
          color: opts.color,
          isQuote: opts.isQuote,
        });
        pushUndo({ kind: "create", createdId: created.id });
        if (useReaderBridge.getState().detail === detail) upsertBridgeHighlight(created);
        bumpHighlights();
        toast(opts.note ? "已保存笔记" : opts.isQuote ? "已收录到金句库" : "已保存划线", "success");
        return created;
      } catch (e) {
        toast((e as Error).message || "保存划线失败", "error");
        return null;
      }
    },
    [detail, highlights, upsertBridgeHighlight, bumpHighlights, pushUndo, toast],
  );

  const handleUpdateHighlight = useCallback(
    async (
      id: string,
      patch: { color?: HighlightColor; note?: string; isQuote?: boolean },
    ): Promise<Highlight | null> => {
      const prev = useReaderBridge.getState().highlights.find((h) => h.id === id);
      try {
        const updated = await api.updateHighlight(id, patch);
        if (patch.color !== undefined && prev && prev.color !== patch.color) {
          pushUndo({ kind: "recolor", id, prevColor: prev.color });
        }
        if (useReaderBridge.getState().detail === detail) upsertBridgeHighlight(updated);
        bumpHighlights();
        if (patch.note !== undefined) toast("笔记已更新", "success");
        return updated;
      } catch (e) {
        toast((e as Error).message || "更新划线失败", "error");
        return null;
      }
    },
    [detail, upsertBridgeHighlight, bumpHighlights, pushUndo, toast],
  );

  const handleDeleteHighlight = useCallback(
    async (id: string) => {
      const snapshot = useReaderBridge.getState().highlights.find((h) => h.id === id);
      try {
        await api.deleteHighlight(id);
        if (snapshot) {
          pushUndo({ kind: "delete", snapshot });
        }
        removeBridgeHighlight(id);
        bumpHighlights();
        toast("已删除划线", "info");
      } catch (e) {
        toast((e as Error).message || "删除划线失败", "error");
      }
    },
    [removeBridgeHighlight, bumpHighlights, pushUndo, toast],
  );

  const undoLastHighlight = useCallback(async () => {
    if (undoBusyRef.current || !detail) return;
    const entry = undoStackRef.current.pop();
    if (!entry) return;
    undoBusyRef.current = true;
    try {
      if (entry.kind === "create") {
        await api.deleteHighlight(entry.createdId);
        removeBridgeHighlight(entry.createdId);
      } else if (entry.kind === "delete") {
        const s = entry.snapshot;
        const restored = await api.createHighlight({
          productEnid: s.productEnid,
          productTitle: s.productTitle,
          lessonEnid: s.lessonEnid,
          lessonKind: s.lessonKind,
          lessonTitle: s.lessonTitle,
          author: s.author,
          blockIndex: s.blockIndex,
          startOffset: s.startOffset,
          endOffset: s.endOffset,
          anchor: s.anchor,
          text: s.text,
          note: s.note,
          audioTime: s.audioTime,
          color: s.color,
          isQuote: s.isQuote,
          tags: s.tags,
        });
        if (useReaderBridge.getState().detail === detail) upsertBridgeHighlight(restored);
      } else if (entry.kind === "recolor") {
        const updated = await api.updateHighlight(entry.id, { color: entry.prevColor });
        if (useReaderBridge.getState().detail === detail) upsertBridgeHighlight(updated);
      }
      bumpHighlights();
      toast("已撤销上次划线操作", "info");
    } catch (e) {
      undoStackRef.current.push(entry);
      toast((e as Error).message || "撤销划线操作失败", "error");
    } finally {
      undoBusyRef.current = false;
    }
  }, [detail, removeBridgeHighlight, upsertBridgeHighlight, bumpHighlights, toast]);

  const handleDownloadOffline = async () => {
    if (!detail || downloadState !== "idle") return;
    setDownloadState("busy");
    try {
      const res = await api.downloadLesson(detail.lesson.kind, detail.lesson.enid);
      if (res.status === "done") {
        setDownloadState("cached");
        toast("音频已离线缓存", "success");
      } else {
        setDownloadState("cached");
        toast("已加入离线缓存队列", "success");
      }
    } catch (e) {
      setDownloadState("idle");
      toast((e as Error).message || "离线缓存失败", "error");
    }
  };

  const [feynmanOpen, setFeynmanOpen] = useState(false);

  // 听读联动：按正文块累计字符比例估算每段对应的音频秒数
  const blockAudioOffsets = useMemo<Record<number, number>>(() => {
    const out: Record<number, number> = {};
    const dur = detail?.audio?.duration || detail?.lesson.duration || 0;
    if (!detail || dur <= 0 || (!detail.audio && detail.lesson.duration <= 0)) return out;
    let totalChars = 0;
    const lengths = detail.blocks.map((b) => {
      const len = (b.text || "").trim().length;
      totalChars += len;
      return len;
    });
    if (totalChars <= 0) return out;
    let acc = 0;
    detail.blocks.forEach((b, idx) => {
      if (lengths[idx] > 0 && (b.type === "paragraph" || b.type === "blockquote" || b.type === "elite")) {
        out[idx] = Math.floor((acc / totalChars) * dur);
      }
      acc += lengths[idx];
    });
    return out;
  }, [detail]);

  // 渲染带划线着色的 Runs
  const renderRuns = (runs: Run[], marks: Highlight[]) => {
    const segs = segmentRuns(runs, marks);
    return segs.map((seg, i) => {
      let node: React.ReactNode = seg.text;
      if (seg.run.bold) node = <strong>{node}</strong>;
      if (seg.run.highlight) node = <span className="dd-run-official-hl">{node}</span>;
      if (isSafeHttpUrl(seg.run.link)) {
        node = (
          <a href={seg.run.link!.trim()} target="_blank" rel="noopener noreferrer">
            {node}
          </a>
        );
      }
      if (!seg.mark) {
        return <React.Fragment key={i}>{node}</React.Fragment>;
      }
      const hl = seg.mark;
      return (
        <React.Fragment key={i}>
          <span
            data-hl-id={hl.id}
            className={`dd-hl-span dd-hl-${hl.color}`}
            onClick={(e) => handleOpenExistingHighlight(e, hl, false)}
          >
            {node}
          </span>
          {seg.markEnd && hl.note ? (
            <span
              data-skip="1"
              role="button"
              title={hl.note}
              className="dd-hl-note-badge"
              onClick={(e) => handleOpenExistingHighlight(e, hl, true)}
            >
              注
            </span>
          ) : null}
        </React.Fragment>
      );
    });
  };

  const renderBlock = (block: Block, index: number) => {
    const marks = marksByBlock.get(index) || [];
    const flashCls = flashingBlock === index ? " is-flashing" : "";
    const blockStartSec = blockAudioOffsets[index];
    const renderListenBtn = () => {
      if (typeof blockStartSec !== "number" || !detail) return null;
      return (
        <button
          type="button"
          data-skip="1"
          data-testid={`block-listen-${index}`}
          className="dd-block-listen-btn"
          title={`从此处听（约 ${fmtDuration(blockStartSec)}）`}
          aria-label={`从此处听（约 ${fmtDuration(blockStartSec)}）`}
          onClick={(e) => {
            e.stopPropagation();
            const track = trackFromDetail(detail);
            if (!track) return;
            usePlayerStore.getState().loadLesson(track, { autoPlay: true, startAt: blockStartSec });
          }}
        >
          <Play size={10} />
        </button>
      );
    };

    switch (block.type) {
      case "header": {
        const lvl = Math.min(4, Math.max(1, block.level || 2));
        const Tag = (`h${lvl}` as unknown) as "h2";
        return (
          <Tag key={index} data-block={index} className={`dd-block dd-block-h${lvl}${flashCls}`}>
            {renderRuns(normalizeBlockRuns(block), marks)}
          </Tag>
        );
      }

      case "blockquote":
        return (
          <blockquote key={index} data-block={index} className={`dd-block dd-block-quote${flashCls}`}>
            {renderRuns(normalizeBlockRuns(block), marks)}
          </blockquote>
        );

      case "elite":
        return (
          <div key={index} data-block={index} className={`dd-block dd-block-elite${flashCls}`}>
            <div className="dd-elite-kicker" data-skip="1">
              <span className="dd-elite-dot" />
              <span>划重点</span>
            </div>
            <div>{renderRuns(normalizeBlockRuns(block), marks)}</div>
          </div>
        );

      case "list": {
        const { flatRuns, itemSpans } = normalizeListRuns(block);
        const segs = segmentRuns(flatRuns, marks);
        // 将跨整个列表的切分段按每条 li 的字符范围分配，既保留列表排版又保持与 block.text 的偏移一致
        let cursor = 0;
        const segWithPos = segs.map((s) => {
          const start = cursor;
          cursor += s.text.length;
          return { seg: s, start, end: cursor };
        });

        return (
          <ul key={index} data-block={index} className={`dd-block dd-block-list${flashCls}`}>
            {itemSpans.map(([iStart, iEnd], liIdx) => {
              const slices = segWithPos.filter((x) => x.end > iStart && x.start < iEnd);
              return (
                <li key={liIdx} className="dd-list-item">
                  <span className="dd-list-bullet" data-skip="1">
                    •
                  </span>
                  <span>
                    {slices.map(({ seg, start }, sIdx) => {
                      const subStart = Math.max(0, iStart - start);
                      const subEnd = Math.min(seg.text.length, iEnd - start);
                      const piece = seg.text.slice(subStart, subEnd);
                      let node: React.ReactNode = piece;
                      if (seg.run.bold) node = <strong>{node}</strong>;
                      if (seg.run.highlight) node = <span className="dd-run-official-hl">{node}</span>;
                      if (isSafeHttpUrl(seg.run.link)) {
                        node = (
                          <a href={seg.run.link!.trim()} target="_blank" rel="noopener noreferrer">
                            {node}
                          </a>
                        );
                      }
                      if (!seg.mark) return <React.Fragment key={sIdx}>{node}</React.Fragment>;
                      const hl = seg.mark;
                      const isMarkEndHere = Boolean(seg.markEnd && subEnd === seg.text.length);
                      return (
                        <React.Fragment key={sIdx}>
                          <span
                            data-hl-id={hl.id}
                            className={`dd-hl-span dd-hl-${hl.color}`}
                            onClick={(e) => handleOpenExistingHighlight(e, hl, false)}
                          >
                            {node}
                          </span>
                          {isMarkEndHere && hl.note ? (
                            <span
                              data-skip="1"
                              role="button"
                              title={hl.note}
                              className="dd-hl-note-badge"
                              onClick={(e) => handleOpenExistingHighlight(e, hl, true)}
                            >
                              注
                            </span>
                          ) : null}
                        </React.Fragment>
                      );
                    })}
                  </span>
                </li>
              );
            })}
          </ul>
        );
      }

      case "image": {
        const src = imgUrl(block.url);
        if (!src) return null;
        return (
          <figure key={index} className={`dd-block dd-block-figure${flashCls}`}>
            <div
              className="dd-figure-frame"
              role="button"
              tabIndex={0}
              aria-label={block.legend || "放大查看图片"}
              onClick={() => setLightbox({ url: src, legend: block.legend })}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  setLightbox({ url: src, legend: block.legend });
                }
              }}
            >
              <img className="dd-figure-img" src={src} alt={block.legend || ""} loading="lazy" />
            </div>
            {block.legend ? <figcaption className="dd-figure-caption">{block.legend}</figcaption> : null}
          </figure>
        );
      }

      case "hr":
        return <hr key={index} className="dd-block-hr" />;

      case "label":
        return (
          <div key={index} data-block={index} className={`dd-block dd-block-label${flashCls}`}>
            {renderRuns(normalizeBlockRuns(block), marks)}
          </div>
        );

      case "audio": {
        const audioSrc = resolveInlineAudioSrc(block.url);
        if (audioSrc) {
          return (
            <div key={index} className="dd-block" style={{ margin: "1em 0" }}>
              <audio controls src={audioSrc} style={{ width: "100%" }} />
            </div>
          );
        }
        return null;
      }

      case "paragraph":
      default:
        return (
          <p key={index} data-block={index} className={`dd-block dd-block-p dd-block-listen-host${flashCls}`}>
            {renderListenBtn()}
            {renderRuns(normalizeBlockRuns(block), marks)}
          </p>
        );
    }
  };

  const liveAudioTime =
    detail &&
    playerLesson &&
    playerLesson.enid === detail.lesson.enid &&
    playerLesson.kind === detail.lesson.kind &&
    playerPlaying
      ? playerCurrentTime
      : -1;

  const effectiveMode = resolveEffectiveMode(settings.colorMode);
  const effectiveProductKind = route.productKind || activeCourseKind;

  // 顶栏「记忆闪电 · N」：轻量查询关联旧知数量，数量为 0 时隐藏
  useEffect(() => {
    if (!detail?.lesson.enid) {
      setRelated([]);
      return;
    }
    setRelated([]);
    let alive = true;
    void api
      .brainConnections({ kind: detail.lesson.kind, enid: detail.lesson.enid, limit: 6 })
      .then((res) => {
        if (alive) setRelated(res.connections || []);
      })
      .catch(() => {
        if (alive) setRelated([]);
      });
    return () => {
      alive = false;
    };
  }, [detail?.lesson.kind, detail?.lesson.enid]);

  // ⌘Z / Ctrl+Z 撤销上次划线操作（输入框/弹层外生效）
  useEffect(() => {
    if (!detail) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.shiftKey || e.altKey) return;
      if (e.key.toLowerCase() !== "z") return;
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable)
      ) {
        return;
      }
      const st = useAppStore.getState();
      if (
        st.commandOpen ||
        st.activityCenterOpen ||
        st.shortcutsOpen ||
        st.loginModalOpen ||
        feynmanOpen ||
        lightbox ||
        document.querySelector('[aria-modal="true"]')
      ) {
        return;
      }
      if (undoStackRef.current.length === 0) return;
      e.preventDefault();
      void undoLastHighlight();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [detail, feynmanOpen, lightbox, undoLastHighlight]);

  // J / K 顺滑翻讲快捷键（输入框 / 可编辑区 / 全局弹层打开时不触发）
  useEffect(() => {
    if (!detail) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable)
      ) {
        return;
      }
      const st = useAppStore.getState();
      if (st.commandOpen || st.activityCenterOpen || st.shortcutsOpen || st.loginModalOpen) return;
      const key = e.key.toLowerCase();
      if (key === "j" && detail.nextEnid) {
        e.preventDefault();
        navigate({
          view: "lesson",
          kind,
          enid: detail.nextEnid,
          productEnid: detail.productEnid,
          productKind: effectiveProductKind ?? undefined,
          fromCatalog,
        });
      } else if (key === "k" && detail.prevEnid) {
        e.preventDefault();
        navigate({
          view: "lesson",
          kind,
          enid: detail.prevEnid,
          productEnid: detail.productEnid,
          productKind: effectiveProductKind ?? undefined,
          fromCatalog,
        });
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [detail, kind, effectiveProductKind, fromCatalog, navigate]);

  // 停留 800ms 后低优先级静默预热下一讲文稿（复用后端缓存，失败静默忽略）
  useEffect(() => {
    if (loading || !detail?.nextEnid) return;
    const nextEnid = detail.nextEnid;
    const timer = window.setTimeout(() => {
      void api.lesson(kind, nextEnid).catch(() => {});
    }, 800);
    return () => window.clearTimeout(timer);
  }, [loading, detail?.nextEnid, kind]);
  const isSingleOdob =
    kind === "odob" &&
    (effectiveProductKind === "odob" ||
      (effectiveProductKind !== "odobGroup" &&
        (props.hasOutlinePane === false || (!detail?.prevEnid && !detail?.nextEnid))));
  const noMiddleColumn =
    props.hasOutlinePane !== undefined
      ? !props.hasOutlinePane
      : isSingleOdob || !Boolean(route.productEnid || activeCourseEnid);
  const backTarget = resolveContentBackTarget({
    fromCatalog,
    inLibrary: props.courseInLibrary,
    category: props.courseCategory,
    kind: effectiveProductKind || kind,
  });
  const effectiveWidth = computeEffectiveReaderWidth(
    settings.readerWidth,
    companionOpen,
    settings.readerFontSize || DEFAULT_SETTINGS.readerFontSize,
  );

  return (
    <div
      className="dd-lesson-root"
      data-testid="lesson-view"
      onMouseMove={() => {
        lastReadActivityRef.current = Date.now();
      }}
    >
      {/* 48px 统一顶栏 */}
      <header className="sip-topbar dd-lesson-topbar wails-drag" style={focused && macTrafficInset ? { paddingLeft: 88 } : undefined}>
        <button
          className="sip-btn sip-btn--ghost sip-btn--icon wails-no-drag"
          title={focused ? "退出专注 (Esc)" : "专注阅读 (F)"}
          aria-pressed={focused}
          onClick={() => useAppStore.getState().toggleFocus()}
        >
          {focused ? "↙" : "⛶"}
        </button>
        <nav className="dd-breadcrumb wails-no-drag" aria-label="课程面包屑">
          {route.fromWalk ? (
            <button
              type="button"
              className="sip-btn sip-btn--secondary sip-btn--sm"
              onClick={() => goBack()}
              title="返回随机漫步"
            >
              <ArrowLeft size={13} />
              漫步
            </button>
          ) : (
            <button
              type="button"
              data-testid={backTarget.testId}
              className="sip-btn sip-btn--secondary sip-btn--sm"
              onClick={() => navigate(backTarget.route)}
              title={backTarget.label}
            >
              <ArrowLeft size={13} />
              {backTarget.label}
            </button>
          )}

          {kind === "odob" ? (
            <span
              data-testid="odob-manuscript-tag"
              style={{
                display: "inline-flex",
                alignItems: "center",
                height: 22,
                padding: "0 8px",
                borderRadius: 999,
                background: "var(--list)",
                border: "1px solid var(--border)",
                color: "var(--accent)",
                fontSize: 11.5,
                fontWeight: 600,
                flexShrink: 0,
              }}
            >
              听书文稿
            </span>
          ) : null}

          {detail ? (
            isSingleOdob ? (
              <>
                <span className="dd-breadcrumb-current" title={detail.lesson.title || detail.productTitle}>
                  {detail.productTitle || detail.lesson.title}
                </span>
                {detail.author ? (
                  <span
                    style={{
                      fontSize: 12,
                      color: "var(--muted)",
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                    title={detail.author}
                  >
                    · {detail.author}
                  </span>
                ) : null}
              </>
            ) : (
              <>
                <button
                  type="button"
                  className="dd-breadcrumb-link"
                  title={detail.productTitle}
                  onClick={() =>
                    navigate({
                      view: "course",
                      enid: detail.productEnid,
                      productKind: effectiveProductKind ?? undefined,
                      fromCatalog,
                    })
                  }
                >
                  {detail.productTitle}
                </button>
                <span className="dd-breadcrumb-sep">/</span>
                <span className="dd-breadcrumb-current" title={detail.lesson.title}>
                  {detail.lesson.title}
                </span>
                {kind === "odob" && detail.author ? (
                  <span
                    style={{
                      fontSize: 12,
                      color: "var(--muted)",
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                  >
                    · {detail.author}
                  </span>
                ) : null}
              </>
            )
          ) : (
            <span className="dd-breadcrumb-current">
              {loading
                ? kind === "odob"
                  ? "正在铺开听书文稿…"
                  : "正在加载文稿…"
                : kind === "odob"
                  ? "听书精读"
                  : "单讲精读"}
            </span>
          )}
        </nav>

        <div className="dd-topbar-actions wails-no-drag">
          {!noMiddleColumn ? (
            <button
              type="button"
              data-testid="toggle-outline-btn"
              aria-pressed={!outlineCollapsed}
              className={`sip-btn sip-btn--ghost sip-btn--icon ${outlineCollapsed ? "" : "is-active"}`}
              title={outlineCollapsed ? "展开课程目录" : "收起课程目录"}
              aria-label={outlineCollapsed ? "展开课程目录" : "收起课程目录"}
              onClick={() => {
                if (focused) {
                  useAppStore.getState().toggleFocus();
                  if (props.onToggleOutline) props.onToggleOutline();
                  else useAppStore.getState().setOutlineCollapsed(false);
                } else (props.onToggleOutline ?? toggleOutline)();
              }}
            >
              {outlineCollapsed ? <PanelLeftOpen size={15} /> : <PanelLeftClose size={15} />}
            </button>
          ) : null}
          {!isSingleOdob || detail?.prevEnid || detail?.nextEnid ? (
            <>
              <button
                type="button"
                className="sip-btn sip-btn--ghost sip-btn--icon"
                title="上一讲"
                aria-label="上一讲"
                disabled={!detail?.prevEnid}
                onClick={() =>
                  detail?.prevEnid &&
                  navigate({
                    view: "lesson",
                    kind,
                    enid: detail.prevEnid,
                    productEnid: detail.productEnid,
                    productKind: effectiveProductKind ?? undefined,
                    fromCatalog,
                  })
                }
              >
                <ChevronLeft size={16} />
              </button>
              <button
                type="button"
                className="sip-btn sip-btn--ghost sip-btn--icon"
                title="下一讲"
                aria-label="下一讲"
                disabled={!detail?.nextEnid}
                onClick={() =>
                  detail?.nextEnid &&
                  navigate({
                    view: "lesson",
                    kind,
                    enid: detail.nextEnid,
                    productEnid: detail.productEnid,
                    productKind: effectiveProductKind ?? undefined,
                    fromCatalog,
                  })
                }
              >
                <ChevronRight size={16} />
              </button>

              <span className="dd-topbar-divider" />
            </>
          ) : null}

          {/* 显式刷新文稿按钮（?refresh=1 强制向得到拉取最新文稿与音频签名直链并落盘 SQLite） */}
          <button
            type="button"
            data-testid="lesson-refresh-btn"
            className="sip-btn sip-btn--ghost sip-btn--sm"
            title="从得到刷新本篇文稿与音频直链并写入本地缓存"
            disabled={loading || refreshing}
            onClick={() => void fetchLesson(true)}
          >
            <RefreshCw size={13.5} style={refreshing ? { animation: "sip-spin 0.8s linear infinite" } : undefined} />
            <span>刷新文稿</span>
          </button>

          {/* 一键全面撑开 / 恢复版心快捷按钮 */}
          <button
            type="button"
            data-testid="lesson-fullwidth-btn"
            aria-pressed={settings.readerWidth === 0}
            className={`sip-btn sip-btn--ghost sip-btn--sm ${settings.readerWidth === 0 ? "is-active" : ""}`}
            title={settings.readerWidth === 0 ? "恢复适中版心（当前已全面撑开阅读区）" : "全面撑开阅读区"}
            onClick={() =>
              void updateSettings({
                readerWidth:
                  settings.readerWidth === 0 ? prevReaderWidthRef.current || DEFAULT_SETTINGS.readerWidth : 0,
              })
            }
          >
            {settings.readerWidth === 0 ? <Minimize2 size={13.5} /> : <Maximize2 size={13.5} />}
            <span>全面撑开</span>
          </button>

          {/* Aa 排版浮层 */}
          <div ref={aaAnchorRef} className="dd-popover-anchor">
            <button
              type="button"
              data-testid="lesson-aa-btn"
              className={`sip-btn sip-btn--ghost ${aaOpen ? "is-active" : ""}`}
              title="排版与纸面设置"
              onClick={() => setAaOpen((v) => !v)}
            >
              <span style={{ fontFamily: "var(--font-serif)", fontWeight: 600, fontSize: 13.5 }}>Aa</span>
            </button>

            {aaOpen ? (
              <div className="dd-aa-popover" role="dialog" aria-label="排版设置" data-testid="aa-popover">
                <div className="dd-aa-header">
                  <span className="dd-aa-title">阅读排版</span>
                  <button
                    type="button"
                    className="dd-aa-reset"
                    onClick={() =>
                      void updateSettings({
                        readerFont: DEFAULT_SETTINGS.readerFont,
                        readerFontSize: DEFAULT_SETTINGS.readerFontSize,
                        readerLineHeight: DEFAULT_SETTINGS.readerLineHeight,
                        readerWidth: DEFAULT_SETTINGS.readerWidth,
                      })
                    }
                  >
                    恢复默认
                  </button>
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">外观模式</span>
                  <div className="dd-seg">
                    {(
                      [
                        { id: "system", label: "系统" },
                        { id: "light", label: "浅色" },
                        { id: "dark", label: "深色" },
                      ] as { id: ColorMode; label: string }[]
                    ).map((m) => (
                      <button
                        key={m.id}
                        type="button"
                        className={`dd-seg-btn ${settings.colorMode === m.id ? "is-active" : ""}`}
                        onClick={() => void updateSettings({ colorMode: m.id })}
                      >
                        {m.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="dd-aa-themes">
                  {SIP_THEMES.map((t) => (
                    <button
                      key={t.id}
                      type="button"
                      className={`dd-theme-chip ${settings.theme === t.id ? "is-active" : ""}`}
                      onClick={() => void updateSettings({ theme: t.id })}
                    >
                      <span className="dd-theme-dot" style={{ background: t[effectiveMode].accentDot }} />
                      <span>{t.name}</span>
                    </button>
                  ))}
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">正文字体</span>
                  <div className="dd-seg">
                    {READER_FONTS.map((f) => (
                      <button
                        key={f.id}
                        type="button"
                        className={`dd-seg-btn ${settings.readerFont === f.id ? "is-active" : ""}`}
                        onClick={() => void updateSettings({ readerFont: f.id })}
                      >
                        {f.id === "serif" ? "宋体" : f.id === "kai" ? "楷体" : "黑体"}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">字号大小</span>
                  <div className="dd-aa-stepper">
                    <button
                      type="button"
                      className="sip-btn sip-btn--secondary sip-btn--sm"
                      onClick={() =>
                        void updateSettings({
                          readerFontSize: Math.max(14, settings.readerFontSize - 1),
                        })
                      }
                    >
                      A-
                    </button>
                    <span className="dd-aa-step-val">{settings.readerFontSize}px</span>
                    <button
                      type="button"
                      className="sip-btn sip-btn--secondary sip-btn--sm"
                      onClick={() =>
                        void updateSettings({
                          readerFontSize: Math.min(26, settings.readerFontSize + 1),
                        })
                      }
                    >
                      A+
                    </button>
                  </div>
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">段落行高</span>
                  <div className="dd-seg">
                    {[
                      { v: 1.65, label: "紧凑" },
                      { v: 1.85, label: "舒适" },
                      { v: 2.1, label: "宽松" },
                    ].map((opt) => (
                      <button
                        key={opt.v}
                        type="button"
                        className={`dd-seg-btn ${
                          Math.abs(settings.readerLineHeight - opt.v) < 0.08 ? "is-active" : ""
                        }`}
                        onClick={() => void updateSettings({ readerLineHeight: opt.v })}
                      >
                        {opt.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">版心宽度</span>
                  <div className="dd-seg">
                    {READER_WIDTH_PRESETS.map((opt) => (
                      <button
                        key={opt.w}
                        type="button"
                        data-testid={`lesson-width-${opt.w}`}
                        className={`dd-seg-btn ${
                          isReaderWidthPresetActive(settings.readerWidth, opt.w) ? "is-active" : ""
                        }`}
                        onClick={() => void updateSettings({ readerWidth: opt.w })}
                      >
                        {opt.label}
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            ) : null}
          </div>

          {/* 离线缓存按钮 */}
          <button
            type="button"
            className={`sip-btn sip-btn--ghost ${downloadState === "cached" ? "is-active" : "sip-btn--icon"}`}
            title={downloadState === "cached" ? "本讲音频已离线缓存" : "离线缓存本讲音频"}
            aria-label="离线缓存"
            disabled={!detail || downloadState !== "idle"}
            onClick={() => void handleDownloadOffline()}
          >
            {downloadState === "busy" ? (
              <Loader2 size={15} style={{ animation: "sip-spin 0.9s linear infinite" }} />
            ) : downloadState === "cached" ? (
              <>
                <Check size={14} />
                <span style={{ fontSize: 11.5 }}>已离线</span>
              </>
            ) : (
              <Download size={15} />
            )}
          </button>

          {/* 记忆闪电 · N（数量为 0 时隐藏，不干扰沉浸阅读） */}
          {connectionsCount > 0 ? (
            <button
              type="button"
              data-testid="memory-lightning-btn"
              className="sip-btn sip-btn--ghost sip-btn--sm"
              style={{
                borderRadius: 999,
                border: "1px solid var(--border)",
                background: "var(--list)",
                padding: "0 9px",
                gap: 4,
              }}
              title={`发现 ${connectionsCount} 条过往所学关联，点击展开伴读栏查看并对照追问`}
              onClick={openCompanionConnections}
            >
              <Zap size={12.5} style={{ color: "var(--accent)" }} />
              <span>记忆闪电 · {connectionsCount}</span>
            </button>
          ) : null}

          {/* 伴读栏开关 */}
          <button
            type="button"
            data-testid="companion-toggle-btn"
            className={`sip-btn sip-btn--ghost sip-btn--icon ${companionOpen ? "is-active" : ""}`}
            title={companionOpen ? "收起右侧伴读栏" : "打开右侧伴读栏"}
            aria-label="切换伴读栏"
            onClick={toggleCompanion}
          >
            <PanelRight size={15} />
          </button>
        </div>
      </header>

      {/* 主阅读舞台 */}
      <div
        ref={scrollRef}
        className={`dd-lesson-scroll ${effectiveWidth.isFull ? "is-full" : ""}`}
        onScroll={(e) => {
          lastReadActivityRef.current = Date.now();
          const el = e.currentTarget;
          if (el.scrollTop + el.clientHeight >= el.scrollHeight - 48) {
            void markLessonRead(true);
          }
          if (toolbarTarget) {
            const scrollRect = el.getBoundingClientRect();
            if (toolbarTarget.mode === "selection") {
              const sel = window.getSelection();
              if (!sel || sel.rangeCount === 0 || sel.isCollapsed) {
                setToolbarTarget(null);
              } else {
                const r = sel.getRangeAt(0).getBoundingClientRect();
                if (
                  (r.width === 0 && r.height === 0) ||
                  r.bottom < scrollRect.top + 8 ||
                  r.top > scrollRect.bottom - 8
                ) {
                  setToolbarTarget(null);
                } else {
                  setToolbarTarget((prev) =>
                    prev && prev.mode === "selection"
                      ? {
                          ...prev,
                          rect: { top: r.top, bottom: r.bottom, left: r.left, width: r.width },
                        }
                      : prev,
                  );
                }
              }
            } else {
              const hlEl = articleBodyRef.current?.querySelector(
                `[data-hl-id="${CSS.escape(toolbarTarget.highlight.id)}"]`,
              );
              if (!hlEl) {
                setToolbarTarget(null);
              } else {
                const r = hlEl.getBoundingClientRect();
                if (r.bottom < scrollRect.top + 8 || r.top > scrollRect.bottom - 8) {
                  setToolbarTarget(null);
                } else {
                  setToolbarTarget((prev) =>
                    prev && prev.mode === "existing"
                      ? {
                          ...prev,
                          rect: { top: r.top, bottom: r.bottom, left: r.left, width: r.width },
                        }
                      : prev,
                  );
                }
              }
            }
          }
        }}
      >
        {loading ? (
          <div className="dd-state-box">
            <Loader2 size={22} style={{ animation: "sip-spin 0.9s linear infinite" }} />
            <span>正在铺开文稿…</span>
          </div>
        ) : error || !detail ? (
          errorCode === "forbidden" ||
          errorCode === "unauthorized" ||
          (error && /(付费|会员|已购|登录|解锁)/.test(error)) ? (
            <div
              data-testid="lesson-locked-card"
              style={{
                maxWidth: 460,
                margin: "64px auto",
                padding: "30px 26px",
                borderRadius: 12,
                background: "var(--list)",
                border: "1px solid var(--border)",
                display: "flex",
                flexDirection: "column",
                alignItems: "center",
                textAlign: "center",
                gap: 12,
              }}
            >
              <span
                style={{
                  width: 42,
                  height: 42,
                  borderRadius: "50%",
                  background: "var(--paper)",
                  border: "1px solid var(--border)",
                  display: "inline-flex",
                  alignItems: "center",
                  justifyContent: "center",
                  color: "var(--accent)",
                }}
              >
                <Lock size={19} />
              </span>
              <div style={{ fontFamily: "var(--font-serif)", fontSize: 17, fontWeight: 600, color: "var(--ink)" }}>
                该讲为付费专享内容
              </div>
              <div style={{ fontSize: 13, color: "var(--muted)", lineHeight: 1.65 }}>
                {error || "登录已购或开通会员后可学习本讲完整文稿与音频。"}
                <div style={{ marginTop: 4 }}>可在左侧目录点开标有「试读」的免费讲次先行体验。</div>
              </div>
              <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "center", gap: 8, marginTop: 6 }}>
                {!loggedIn && (
                  <button type="button" className="sip-btn sip-btn--primary" onClick={() => setLoginModalOpen(true)}>
                    <LogIn size={13} /> 登录同步已购账号
                  </button>
                )}
                {(route.productEnid || activeCourseEnid) && (
                  <button
                    type="button"
                    className="sip-btn sip-btn--secondary"
                    onClick={() =>
                      navigate({
                        view: "course",
                        enid: route.productEnid || activeCourseEnid || "",
                        fromCatalog,
                      })
                    }
                  >
                    返回课程概览
                  </button>
                )}
                {backTarget.route.view === "catalog" && (
                  <button
                    type="button"
                    className="sip-btn sip-btn--ghost"
                    onClick={() => navigate({ view: "catalog" })}
                  >
                    <ArrowLeft size={13} /> 返回官方全库
                  </button>
                )}
              </div>
            </div>
          ) : (
            <div className="dd-state-box">
              <span>{error || "未找到该讲内容"}</span>
              <button type="button" className="sip-btn sip-btn--secondary" onClick={() => void fetchLesson(true)}>
                <RefreshCw size={13} /> 重试加载
              </button>
            </div>
          )
        ) : (
          <div
            data-testid="lesson-stage"
            data-auto-narrowed={effectiveWidth.autoNarrowed ? "1" : undefined}
            className={`dd-lesson-stage ${effectiveWidth.isFull ? "is-full" : ""}`}
            style={{
              maxWidth: effectiveWidth.maxWidth === null ? "none" : `${effectiveWidth.maxWidth}px`,
            }}
          >
            <div className="dd-article-head">
              {isSingleOdob ? (
                <div className="dd-article-course-tag" style={{ cursor: "default" }}>
                  <span>每天听本书 · 听书文稿</span>
                  {detail.productTitle && detail.productTitle !== detail.lesson.title ? (
                    <span>· 《{detail.productTitle}》</span>
                  ) : null}
                </div>
              ) : (
                <button
                  type="button"
                  className="dd-article-course-tag"
                  onClick={() =>
                    navigate({
                      view: "course",
                      enid: detail.productEnid,
                      productKind: effectiveProductKind ?? undefined,
                      fromCatalog,
                    })
                  }
                >
                  <span>{detail.productTitle}</span>
                </button>
              )}
              <h1 className="dd-article-title">{detail.lesson.title}</h1>
              <div className="dd-article-meta">
                {detail.author ? (
                  <span>{kind === "odob" ? `作者 / 解读：${detail.author}` : detail.author}</span>
                ) : null}
                {detail.lesson.publishTime ? <span>{formatDate(detail.lesson.publishTime)}</span> : null}
                {detail.lesson.duration > 0 ? <span>时长 {fmtDuration(detail.lesson.duration)}</span> : null}
                {highlights.length > 0 ? <span>{highlights.length} 处划线</span> : null}
                {isRead ? (
                  <span className="dd-article-badge">
                    <Check size={11} /> 已读
                  </span>
                ) : null}
              </div>
            </div>

            {/* 顶部固定伴听播放器 + 可选视频 */}
            <CompanionPlayer detail={detail} />
            {missing.length > 0 && (
              <details
                open={!!repair || !!missing.find((h) => h.id === route.highlightId)}
                style={{ fontSize: 13, marginBottom: 16 }}
              >
                <summary style={{ cursor: "pointer" }}>有 {missing.length} 条划线待重新定位 · 原笔记已保留</summary>
                {missing.map((h) => (
                  <div key={h.id} style={{ marginBlock: 8 }}>
                    {h.text.slice(0, 100)}{" "}
                    <button
                      className="sip-btn sip-btn--secondary sip-btn--sm"
                      onClick={() => {
                        if (repair === h) {
                          setRepairId("");
                          return;
                        }
                        setRepairId(h.id);
                        const i = nearestBlock(detail.blocks, h.anchor?.exact || h.text);
                        if (i >= 0) flashAndScrollBlock(i);
                        toast("请在正文重新划选对应文字，确认后绑定", "info");
                      }}
                    >
                      {repair === h ? "取消重新绑定" : "重新绑定"}
                    </button>
                  </div>
                ))}
              </details>
            )}

            {/* 未购/未登录听书仅返回公开音频导读提纲时的温润纸感提示卡 */}
            {detail.isSummaryFallback ? (
              <div
                data-testid="odob-summary-fallback-card"
                style={{
                  margin: "0 0 22px",
                  padding: "12px 16px",
                  borderRadius: 10,
                  background: "var(--list)",
                  border: "1px solid color-mix(in srgb, var(--accent-dot) 32%, var(--border))",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  flexWrap: "wrap",
                  gap: 12,
                  fontFamily: "var(--font-sans)",
                }}
              >
                <span style={{ fontSize: 12.5, color: "var(--muted)", lineHeight: 1.55 }}>
                  当前展示公开音频导读提纲 · 登录已购或开通听书会员可加载完整听书逐字文稿
                </span>
                <div style={{ display: "inline-flex", alignItems: "center", gap: 8, flexShrink: 0 }}>
                  {!loggedIn ? (
                    <button
                      type="button"
                      data-testid="odob-fallback-login-btn"
                      className="sip-btn sip-btn--primary sip-btn--sm"
                      onClick={() => setLoginModalOpen(true)}
                    >
                      <LogIn size={12.5} />
                      <span>登录账号</span>
                    </button>
                  ) : null}
                  <button
                    type="button"
                    data-testid="odob-fallback-refresh-btn"
                    className="sip-btn sip-btn--secondary sip-btn--sm"
                    disabled={refreshing}
                    onClick={() => void fetchLesson(true)}
                  >
                    <RefreshCw
                      size={12.5}
                      style={refreshing ? { animation: "sip-spin 0.8s linear infinite" } : undefined}
                    />
                    <span>刷新文稿</span>
                  </button>
                </div>
              </div>
            ) : null}

            {/* 结构化 AST 正文 */}
            <article
              ref={articleBodyRef}
              data-testid="lesson-article-body"
              className="dd-article-body"
              style={{
                fontFamily: resolveReaderFontFamily(settings.readerFont),
                fontSize: `${settings.readerFontSize || 18}px`,
                lineHeight: settings.readerLineHeight || 1.85,
              }}
              onMouseUp={() => {
                window.requestAnimationFrame(inspectSelection);
              }}
              onKeyUp={() => {
                window.requestAnimationFrame(inspectSelection);
              }}
            >
              {detail.blocks.map((b, idx) => renderBlock(b, idx))}
              <div ref={bottomSentinelRef} style={{ height: 1, width: "100%" }} aria-hidden="true" />
            </article>

            {related.length > 0 && (
              <section style={{ padding: "16px 0", borderTop: "1px solid var(--border)" }}>
                <strong>关联记忆与延伸</strong>
                {related.slice(0, 3).map((c) => (
                  <button
                    className="sip-btn sip-btn--ghost"
                    style={{
                      display: "block",
                      textAlign: "left",
                      height: "auto",
                      whiteSpace: "normal",
                      padding: "10px 0",
                      width: "100%",
                    }}
                    key={c.id}
                    onClick={() => {
                      if (focused) useAppStore.getState().toggleFocus();
                      openCompanionConnections();
                    }}
                  >
                    <span style={{ fontSize: 12, color: "var(--accent)" }}>
                      {c.memory || "相关资料"} · {c.productTitle} · {c.lessonTitle}
                    </span>
                    <div style={{ fontSize: 13, lineHeight: 1.7 }}>{c.quote.slice(0, 108)}</div>
                  </button>
                ))}
              </section>
            )}

            {/* 文末底栏 */}
            <footer className="dd-article-foot">
              <div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
                <button
                  type="button"
                  className={`dd-read-pill ${isRead ? "is-read" : ""}`}
                  onClick={() => void markLessonRead(false)}
                >
                  <Check size={14} />
                  <span>{isRead ? "本讲已读完" : "标记为已读"}</span>
                </button>

                <button
                  type="button"
                  data-testid="lesson-feynman-btn"
                  className="dd-read-pill"
                  onClick={() => setFeynmanOpen(true)}
                >
                  <Brain size={14} style={{ color: "var(--accent)" }} />
                  <span>学完自测 · 考考我</span>
                </button>
              </div>

              <div className="dd-foot-nav">
                {detail.prevEnid ? (
                  <button
                    type="button"
                    className="sip-btn sip-btn--secondary"
                    onClick={() =>
                      navigate({
                        view: "lesson",
                        kind,
                        enid: detail.prevEnid!,
                        productEnid: detail.productEnid,
                      })
                    }
                  >
                    <ChevronLeft size={14} /> 上一讲
                  </button>
                ) : null}
                {detail.nextEnid ? (
                  <button
                    type="button"
                    className="sip-btn sip-btn--primary"
                    onClick={() =>
                      navigate({
                        view: "lesson",
                        kind,
                        enid: detail.nextEnid!,
                        productEnid: detail.productEnid,
                      })
                    }
                  >
                    下一讲 <ChevronRight size={14} />
                  </button>
                ) : null}
              </div>
            </footer>
          </div>
        )}
      </div>

      {/* 轻纸选文浮条 */}
      {detail ? (
        <SelectionToolbar
          target={toolbarTarget}
          detail={detail}
          liveAudioTime={liveAudioTime}
          onClose={() => setToolbarTarget(null)}
          onCreateHighlight={handleCreateHighlight}
          onUpdateHighlight={handleUpdateHighlight}
          onDeleteHighlight={handleDeleteHighlight}
          onOpenPoster={(quote, note) =>
            openPoster({
              text: quote,
              productTitle: detail.productTitle,
              lessonTitle: detail.lesson.title,
              author: detail.author,
              note,
            })
          }
          onAskAi={(quote) => askAiWithSelection(quote)}
          onToast={toast}
        />
      ) : null}

      {/* 文末「学完自测 · 考考我」费曼检验抽屉 */}
      {detail ? (
        <FeynmanDrawer
          open={feynmanOpen}
          onClose={() => setFeynmanOpen(false)}
          lessonKind={kind}
          lessonEnid={detail.lesson.enid}
          lessonTitle={detail.lesson.title}
          productEnid={detail.productEnid}
          productTitle={detail.productTitle}
          author={detail.author}
          onGenerateQuestions={() =>
            api.feynmanQuiz({
              targetKind: kind,
              targetId: detail.lesson.enid,
              title: detail.lesson.title,
              sourceTitle: detail.productTitle,
              contextText: detail.blocks
                .map((b) => b.text)
                .filter(Boolean)
                .join("\n\n")
                .slice(0, 24000),
            })
          }
          onEvaluateAnswer={(q, userAnswer) =>
            api.feynmanGrade({
              question: q.question,
              userAnswer,
              contextText: detail.blocks
                .map((b) => b.text)
                .filter(Boolean)
                .join("\n\n")
                .slice(0, 24000),
              keyPoints: q.keyPoints,
            })
          }
          onAddToReview={async (payload) => {
            await api.createReviewCard(payload);
          }}
        />
      ) : null}

      {/* 图片全屏灯箱 */}
      {lightbox && typeof document !== "undefined"
        ? createPortal(
            <div className="dd-lightbox" role="dialog" aria-modal="true" onClick={() => setLightbox(null)}>
              <div className="dd-lightbox-actions" onClick={(e) => e.stopPropagation()}>
                <button
                  type="button"
                  data-testid="lightbox-copy-btn"
                  className="dd-lightbox-action-btn"
                  onClick={(e) => {
                    e.stopPropagation();
                    void copyImageToClipboard(lightbox.url)
                      .then(() => toast("已复制图片到剪贴板", "success"))
                      .catch((err: unknown) => toast((err as Error)?.message || "复制图片失败", "error"));
                  }}
                >
                  <Copy size={13} />
                  <span>复制图片</span>
                </button>
                <button
                  type="button"
                  data-testid="lightbox-save-btn"
                  className="dd-lightbox-action-btn"
                  onClick={(e) => {
                    e.stopPropagation();
                    void saveImageToDisk(lightbox.url, lightbox.legend)
                      .then((saved) => {
                        if (saved) toast("图片已保存", "success");
                      })
                      .catch((err: unknown) => toast((err as Error)?.message || "保存图片失败", "error"));
                  }}
                >
                  <Download size={13} />
                  <span>保存图片</span>
                </button>
                <button
                  type="button"
                  className="sip-btn sip-btn--secondary sip-btn--icon dd-lightbox-close"
                  aria-label="关闭灯箱"
                  onClick={(e) => {
                    e.stopPropagation();
                    setLightbox(null);
                  }}
                >
                  <X size={16} />
                </button>
              </div>
              <img
                className="dd-lightbox-img"
                src={lightbox.url}
                alt={lightbox.legend || ""}
                onClick={(e) => e.stopPropagation()}
              />
              {lightbox.legend ? (
                <div className="dd-lightbox-caption" onClick={(e) => e.stopPropagation()}>
                  {lightbox.legend}
                </div>
              ) : null}
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}

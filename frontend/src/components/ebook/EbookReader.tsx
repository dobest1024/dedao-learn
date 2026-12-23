import {
  ArrowLeft,
  ArrowLeftRight,
  ArrowUpDown,
  ChevronLeft,
  ChevronRight,
  List,
  Loader2,
  Lock,
  LogIn,
  Maximize2,
  Minimize2,
  PanelRight,
  RefreshCw,
  Search,
  X,
  Zap,
} from "lucide-react";
import { useReadingOutline } from "../common/useReadingOutline";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  api,
  ApiError,
  imgUrl,
  type EbookChapter,
  type EbookInfo,
  type EbookNote,
  type EbookPage,
  type EbookPrefetchStatus,
  type Highlight,
  type HighlightColor,
  type LessonDetail,
  type LessonKind,
} from "../../api/client";
import { detectWailsHost, useAppStore } from "../../stores/app";
import { isMacWails } from "../../utils/platform";
import { Splitter } from "../common";
import { CompanionPanel } from "../companion";
import { type Anchor } from "../reader/offsets";
import { SelectionToolbar, type ToolbarTarget } from "../reader/SelectionToolbar";
import "../reader/reader.css";
import { sanitizeEbookSvg } from "./svgSanitize";
import { captureAnchor, findFoldedRange, locateHighlights } from "../reader/relocate";
import { extractEbookPagesText } from "./svgText";
import "./ebook.css";

type EbookPaperTheme = "default" | "paper" | "celadon" | "dark";
type EbookPageMode = "page" | "scroll";
export type EbookWidthMode = "standard" | "wide" | "full";

export const EBOOK_TOC_DEFAULT_W = 268;
export const EBOOK_TOC_MIN_W = 200;
export const EBOOK_TOC_MAX_W = 440;
export const EBOOK_RESIZE_DEBOUNCE_MS = 520;
export const EBOOK_RESIZE_MIN_DELTA_W = 24;
export const EBOOK_PREFETCH_POLL_MS = 3500;

export const EBOOK_WIDTH_MAX: Record<EbookWidthMode, number> = {
  standard: 820,
  wide: 1120,
  // 「全面撑开」按容器实际可用宽度撑满，不设 1200 硬上限
  full: Number.POSITIVE_INFINITY,
};

/** 电子书有效版心模式：尊重用户所选模式（全面撑开时无论伴读栏是否打开均保持撑开） */
export function resolveEbookEffectiveWidthMode(
  widthMode: EbookWidthMode,
  _companionOpen = false,
): EbookWidthMode {
  return widthMode;
}

interface EbookPrefs {
  fontSize: number;
  lineHeight: number;
  fontFamily: string;
  paperTheme: EbookPaperTheme;
  pageMode: EbookPageMode;
  widthMode: EbookWidthMode;
  tocWidth: number;
}

const DEFAULT_PREFS: EbookPrefs = {
  fontSize: 16,
  lineHeight: 2,
  fontFamily: "pingfang",
  paperTheme: "default",
  pageMode: "scroll",
  widthMode: "standard",
  tocWidth: EBOOK_TOC_DEFAULT_W,
};

const STORAGE_KEY = "dedao-ebook-reader-prefs";

const SERVER_FONTS: { value: string; label: string }[] = [
  { value: "pingfang", label: "黑体" },
  { value: "FZKai-Z03", label: "楷体" },
  { value: "FZFangSong-Z02", label: "仿宋" },
];

const PAPER_THEMES: { value: EbookPaperTheme; label: string }[] = [
  { value: "default", label: "随系统" },
  { value: "paper", label: "暖纸" },
  { value: "celadon", label: "青瓷" },
  { value: "dark", label: "夜间" },
];

const WIDTH_MODE_OPTIONS: { id: EbookWidthMode; label: string }[] = [
  { id: "standard", label: "适中" },
  { id: "wide", label: "宽屏" },
  { id: "full", label: "全面撑开" },
];

function isValidWidthMode(v: unknown): v is EbookWidthMode {
  return v === "standard" || v === "wide" || v === "full";
}

function readPrefs(globalReaderWidth?: number): { prefs: EbookPrefs; hasSavedWidthMode: boolean } {
  const defaultWidthMode: EbookWidthMode = globalReaderWidth === 0 ? "full" : "standard";
  try {
    const raw = window.localStorage?.getItem(STORAGE_KEY);
    if (!raw) {
      return {
        prefs: { ...DEFAULT_PREFS, widthMode: defaultWidthMode },
        hasSavedWidthMode: false,
      };
    }
    const p = JSON.parse(raw) as Partial<EbookPrefs>;
    const hasSavedWidthMode = isValidWidthMode(p.widthMode);
    const tocW = Number(p.tocWidth);
    return {
      prefs: {
        ...DEFAULT_PREFS,
        ...p,
        fontSize: Math.min(28, Math.max(12, Number(p.fontSize) || DEFAULT_PREFS.fontSize)),
        lineHeight: Math.min(3, Math.max(1.4, Number(p.lineHeight) || DEFAULT_PREFS.lineHeight)),
        widthMode: hasSavedWidthMode ? (p.widthMode as EbookWidthMode) : defaultWidthMode,
        tocWidth: Number.isFinite(tocW) && tocW > 0
          ? clampDim(tocW, EBOOK_TOC_MIN_W, EBOOK_TOC_MAX_W)
          : EBOOK_TOC_DEFAULT_W,
      },
      hasSavedWidthMode,
    };
  } catch {
    return {
      prefs: { ...DEFAULT_PREFS, widthMode: defaultWidthMode },
      hasSavedWidthMode: false,
    };
  }
}

function clampDim(v: number, min: number, max: number): number {
  return Math.round(Math.min(max, Math.max(min, v)));
}

/** 根据阅读舞台真实像素尺寸与当前版心模式计算请求服务端的目标版面宽高。 */
export function computeEbookStageDims(
  stage: { clientWidth?: number; clientHeight?: number } | null,
  widthMode: EbookWidthMode,
): { w: number; h: number } {
  const padX = widthMode === "full" ? 40 : 48;
  const padY = widthMode === "full" ? 32 : 48;
  const maxW = EBOOK_WIDTH_MAX[widthMode];
  const fallbackWinW =
    typeof window !== "undefined" && window.innerWidth > 0
      ? Math.max(420, window.innerWidth - 488)
      : 808;
  const fallbackWinH =
    typeof window !== "undefined" && window.innerHeight > 0 ? window.innerHeight - 110 : 860;
  const rawW = stage && (stage.clientWidth || 0) > 0 ? (stage.clientWidth as number) : fallbackWinW;
  const rawH = stage && (stage.clientHeight || 0) > 0 ? (stage.clientHeight as number) : fallbackWinH;
  return {
    w: clampDim(rawW - padX, 360, maxW),
    h: clampDim(rawH - padY, 480, 1400),
  };
}

/** 归一化目录层级到 1 | 2 | 3（兼容后端 0-based 或 1-based level）。 */
export function normalizeEbookTocLevels(chapters: EbookChapter[]): (1 | 2 | 3)[] {
  let minDefined: number | null = null;
  for (const ch of chapters) {
    if (typeof ch.level === "number") {
      if (minDefined === null || ch.level < minDefined) {
        minDefined = ch.level;
      }
    }
  }
  const offset = minDefined !== null && minDefined <= 0 ? 1 - minDefined : 0;
  return chapters.map((ch) => {
    const raw = typeof ch.level === "number" ? ch.level + offset : 1;
    return Math.min(3, Math.max(1, raw)) as 1 | 2 | 3;
  });
}

/**
 * 单页 SVG 懒挂载：仅当进入视口附近 1600px 内才挂载真实 SVG DOM，
 * 远离视口时卸载为等宽高比空白盒，避免长章数万个 <text> 节点卡顿。
 */
function LazySvgPage({ page }: { page: EbookPage }) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const [mounted, setMounted] = useState(false);
  const safeSvg = useMemo(() => (mounted ? sanitizeEbookSvg(page, imgUrl) : ""), [mounted, page]);

  useEffect(() => {
    const el = hostRef.current;
    if (!el) return;
    if (typeof IntersectionObserver === "undefined") {
      setMounted(true);
      return;
    }
    const io = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          setMounted(entry.isIntersecting);
        }
      },
      { rootMargin: "1600px 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, []);

  const safeW = page.width || 640;
  const safeH = page.height || 860;

  return (
    <div
      ref={hostRef}
      className="dd-svg-page"
      data-testid="ebook-svg-page"
      style={{ aspectRatio: `${safeW} / ${safeH}` }}
    >
      {mounted ? (
        <div
          className="dd-svg-page-inner"
          dangerouslySetInnerHTML={{ __html: safeSvg }}
        />
      ) : null}
    </div>
  );
}

export interface EbookReaderProps {
  enid?: string;
  chapterId?: string;
}

/**
 * 在线矢量 SVG 电子书阅读器：
 * - 目录跳转、可视区自适应分页尺寸（w/h）、SVG 视口懒挂载
 * - 字号 / 行距 / 服务端字体 / 纸面主题 / 滚动或左右翻页切换
 * - 极度克制的分页请求（契约 §0 限流保护）：进章仅请求首批 index=0；
 *   仅在用户实际滚至距底部 320px 内或翻至已加载末尾最后 1 页时才按 nextIndex 拉下一批，且排版修改带 420ms 防抖。
 */
export function EbookReader(props: EbookReaderProps) {
  const route = useAppStore((s) => s.route);
  const loggedIn = useAppStore((s) => s.loggedIn);
  const globalReaderWidth = useAppStore((s) => s.settings.readerWidth);
  const focused = useAppStore(s => s.focused);
  const companionOpen = useAppStore((s) => !s.focused && s.companionOpen);
  const toggleCompanion = useAppStore((s) => s.toggleCompanion);
  const openCompanionConnections = useAppStore((s) => s.openCompanionConnections);
  const askAiWithSelection = useAppStore((s) => s.askAiWithSelection);
  const openPoster = useAppStore((s) => s.openPoster);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);
  const navigate = useAppStore((s) => s.navigate);
  const setLoginModalOpen = useAppStore((s) => s.setLoginModalOpen);
  const toast = useAppStore((s) => s.toast);

  const enid = props.enid || route.enid || "";
  const targetChapterId = (props.chapterId ?? route.chapterId ?? "").trim();
  const fromCatalog = Boolean(route.fromCatalog);
  const fromEbookDetail = Boolean(route.fromEbookDetail);
  const initialChapterFromRoute = route.tab && /^\d+$/.test(route.tab) ? Number(route.tab) : 0;

  const initialPrefLoad = useMemo(
    () =>
      typeof window !== "undefined"
        ? readPrefs(globalReaderWidth)
        : {
            prefs: {
              ...DEFAULT_PREFS,
              widthMode: (globalReaderWidth === 0 ? "full" : "standard") as EbookWidthMode,
            },
            hasSavedWidthMode: false,
          },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [],
  );

  const hasExplicitWidthModeRef = useRef<boolean>(initialPrefLoad.hasSavedWidthMode);
  const [prefs, setPrefs] = useState<EbookPrefs>(initialPrefLoad.prefs);
  const [tocWidth, setTocWidth] = useState<number>(initialPrefLoad.prefs.tocWidth || EBOOK_TOC_DEFAULT_W);
  const [tocQuery, setTocQuery] = useState<string>("");
  const effectiveWidthMode = resolveEbookEffectiveWidthMode(prefs.widthMode, companionOpen);
  const prevNonFullWidthRef = useRef<"standard" | "wide">(
    initialPrefLoad.prefs.widthMode === "wide" ? "wide" : "standard",
  );

  // 若本地尚未显式保存电子书版心模式，而全局 settings.readerWidth 加载为 0（全面撑开），自动同步默认全面撑开
  useEffect(() => {
    if (!hasExplicitWidthModeRef.current && globalReaderWidth === 0 && prefs.widthMode !== "full") {
      setPrefs((p) => ({ ...p, widthMode: "full" }));
    }
  }, [globalReaderWidth, prefs.widthMode]);

  useEffect(() => {
    if (prefs.widthMode === "standard" || prefs.widthMode === "wide") {
      prevNonFullWidthRef.current = prefs.widthMode;
    }
  }, [prefs.widthMode]);

  const updateWidthMode = useCallback((nextMode: EbookWidthMode) => {
    hasExplicitWidthModeRef.current = true;
    setPrefs((p) => ({ ...p, widthMode: nextMode }));
  }, []);

  const toggleFullWidth = useCallback(() => {
    hasExplicitWidthModeRef.current = true;
    setPrefs((p) => ({
      ...p,
      widthMode: p.widthMode === "full" ? prevNonFullWidthRef.current : "full",
    }));
  }, []);

  // 服务端分页参数走防抖状态，避免连点 A+ 连续触发多次 get_pages
  const [debouncedLayout, setDebouncedLayout] = useState(() => ({
    fs: prefs.fontSize,
    fl: prefs.lineHeight,
    ff: prefs.fontFamily,
  }));

  const [chapterIdx, setChapterIdx] = useState(0);
  const [tocVisible, setTocVisible] = useState(true);
  const outline = useReadingOutline(tocWidth, enid + ":" + chapterIdx);
  const tocOpen = !focused && (outline.overlay ? outline.open : tocVisible);
  const [settingsOpen, setSettingsOpen] = useState(false);

  const [info, setInfo] = useState<EbookInfo | null>(null);
  const [chapters, setChapters] = useState<EbookChapter[]>([]);
  const [dims, setDims] = useState<{ w: number; h: number } | null>(null);

  const [pages, setPages] = useState<EbookPage[]>([]);
  const [nextIndex, setNextIndex] = useState<number>(0);
  const [isEnd, setIsEnd] = useState<boolean>(false);
  const [pageCursor, setPageCursor] = useState<number>(0);

  const [loadingInfo, setLoadingInfo] = useState(true);
  const [loadingPages, setLoadingPages] = useState(false);
  const [refreshingBook, setRefreshingBook] = useState(false);
  const [firstChunkReady, setFirstChunkReady] = useState(false);
  const [prefetchStatus, setPrefetchStatus] = useState<EbookPrefetchStatus | null>(null);
  const [localDoneChapters, setLocalDoneChapters] = useState<Set<string>>(() => new Set());
  const [cloudNotes, setCloudNotes] = useState<EbookNote[]>([]);
  const [notesRefreshNonce, setNotesRefreshNonce] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [permDenied, setPermDenied] = useState(false);
  const [toolbarTarget, setToolbarTarget] = useState<ToolbarTarget | null>(null);
  const [connectionsCount, setConnectionsCount] = useState<number>(0);

  const stageRef = useRef<HTMLDivElement | null>(null);
  const activeTocBtnRef = useRef<HTMLButtonElement | null>(null);
  const settingsAnchorRef = useRef<HTMLDivElement | null>(null);
  const targetChapterIdRef = useRef<string>(targetChapterId);
  targetChapterIdRef.current = targetChapterId;
  const lastAppliedChapterIdRef = useRef<string>("");
  const pointerSelectingRef = useRef<boolean>(false);
  const mouseDownPointRef = useRef<{ x: number; y: number } | null>(null);
  const pendingChapterTailRef = useRef<"page" | "scroll" | null>(null);
  const loadedChapterIdRef = useRef<string>("");
  const pagesRef = useRef<EbookPage[]>([]);
  pagesRef.current = pages;
  const widthModeRef = useRef<EbookWidthMode>(effectiveWidthMode);
  widthModeRef.current = effectiveWidthMode;
  const activeChapterRef = useRef<EbookChapter | null>(null);
  const refreshingBookRef = useRef(false);
  const inFlightRef = useRef(false);
  const drainingRef = useRef(false);
  const nextIndexRef = useRef(0);
  nextIndexRef.current = nextIndex;
  const isEndRef = useRef(false);
  isEndRef.current = isEnd;
  const loadedIndicesRef = useRef<Set<number>>(new Set());
  const sessionTokenRef = useRef(0);
  const lastActivityRef = useRef(Date.now());
  const restoringScrollRef = useRef(false);
  const scrollSaveTimerRef = useRef<number | null>(null);
  const latestScrollTopRef = useRef(0);
  const [scrollEdges, setScrollEdges] = useState<{ atTop: boolean; atBottom: boolean }>({
    atTop: true,
    atBottom: false,
  });
  const macTrafficInset = isMacWails(detectWailsHost());

  // 持久化阅读偏好（仅当用户已显式切过 widthMode 或已有存储时写入 widthMode）+ 防抖服务端版式参数
  useEffect(() => {
    try {
      const toStore: Partial<EbookPrefs> = { ...prefs };
      if (!hasExplicitWidthModeRef.current) {
        delete toStore.widthMode;
      }
      window.localStorage?.setItem(STORAGE_KEY, JSON.stringify(toStore));
    } catch {}
    const t = window.setTimeout(() => {
      setDebouncedLayout((prev) => {
        if (
          prev.fs === prefs.fontSize &&
          prev.fl === prefs.lineHeight &&
          prev.ff === prefs.fontFamily
        ) {
          return prev;
        }
        return { fs: prefs.fontSize, fl: prefs.lineHeight, ff: prefs.fontFamily };
      });
    }, 420);
    return () => window.clearTimeout(t);
  }, [prefs]);

  // 点击外部关闭排版浮层
  useEffect(() => {
    if (!settingsOpen) return;
    const onDown = (e: MouseEvent) => {
      if (!settingsAnchorRef.current?.contains(e.target as Node)) setSettingsOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setSettingsOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      window.removeEventListener("keydown", onKey);
    };
  }, [settingsOpen]);

  // 首次打开（或登录态变更后）：拉取书籍详情目录 + 测量可视阅读区宽高
  useEffect(() => {
    if (!enid) return;
    let cancelled = false;
    setLoadingInfo(true);
    setError(null);
    setPermDenied(false);
    pendingChapterTailRef.current = null;
    pagesRef.current = [];
    setPages([]);
    setFirstChunkReady(false);
    setPrefetchStatus(null);
    setLocalDoneChapters(new Set());
    setChapterIdx(0);
    setTocQuery("");
    lastAppliedChapterIdRef.current = "";

    const run = async () => {
      void api
        .ebookNotes(enid, false)
        .then((notesList) => {
          if (!cancelled) setCloudNotes(Array.isArray(notesList) ? notesList : []);
        })
        .catch(() => {});
      try {
        const bookInfo = await api.ebookInfo(enid, false);
        if (cancelled) return;
        setInfo(bookInfo);
        const chs = bookInfo.chapters || [];
        setChapters(chs);
        const wantedChapterId = targetChapterIdRef.current;
        const matchedIdx = wantedChapterId ? chs.findIndex((c) => c.chapterId === wantedChapterId) : -1;
        if (matchedIdx >= 0) {
          lastAppliedChapterIdRef.current = wantedChapterId;
          setChapterIdx(matchedIdx);
        } else if (chs.length > 0 && initialChapterFromRoute > 0 && initialChapterFromRoute < chs.length) {
          setChapterIdx(initialChapterFromRoute);
        }
        setDims(computeEbookStageDims(stageRef.current, widthModeRef.current));
        if (!chs.length) {
          setPermDenied(true);
          setError(
            loggedIn
              ? "当前账号暂无本书在线阅读权限（需已购或开通电子书会员）"
              : "登录已购或电子书会员账号后即可在线阅读本书",
          );
        }
      } catch (e) {
        if (!cancelled) {
          const isPerm =
            e instanceof ApiError && (e.code === "forbidden" || e.code === "unauthorized");
          setPermDenied(isPerm || !loggedIn);
          setError((e as Error).message || "电子书目录加载失败");
        }
      } finally {
        if (!cancelled) setLoadingInfo(false);
      }
    };
    void run();
    return () => {
      cancelled = true;
    };
  }, [enid, loggedIn]);

  const activeChapter = chapters[chapterIdx] || null;
  activeChapterRef.current = activeChapter;
  const activeChapterId = activeChapter?.chapterId || "";

  // 顶栏「记忆闪电 · N」：按当前电子书章节查询关联旧知，数量为 0 时隐藏
  useEffect(() => {
    if (!enid || !activeChapterId) {
      setConnectionsCount(0);
      return;
    }
    let alive = true;
    void api
      .brainConnections({ kind: "ebook", enid: `${enid}:${activeChapterId}`, limit: 6 })
      .then((res) => {
        if (alive) setConnectionsCount(Array.isArray(res?.connections) ? res.connections.length : 0);
      })
      .catch(() => {
        if (alive) setConnectionsCount(0);
      });
    return () => {
      alive = false;
    };
  }, [enid, activeChapterId]);

  // chapterId prop / 路由变化时直达对应章节（优先于上次进度）
  useEffect(() => {
    if (!targetChapterId || chapters.length === 0) return;
    if (lastAppliedChapterIdRef.current === targetChapterId) return;
    const idx = chapters.findIndex((c) => c.chapterId === targetChapterId);
    if (idx >= 0) {
      lastAppliedChapterIdRef.current = targetChapterId;
      setChapterIdx(idx);
    }
  }, [targetChapterId, chapters]);
  const chapterLevels = useMemo(() => normalizeEbookTocLevels(chapters), [chapters]);
  const filteredTocItems = useMemo(() => {
    const kw = tocQuery.trim().toLowerCase();
    return chapters
      .map((ch, idx) => ({
        ch,
        idx,
        level: chapterLevels[idx] || (1 as const),
      }))
      .filter(({ ch, idx }) => {
        if (!kw) return true;
        const label = (ch.title || `第 ${idx + 1} 章`).toLowerCase();
        return label.includes(kw);
      });
  }, [chapters, chapterLevels, tocQuery]);

  // 切换章节或展开目录时，自动将当前激活章节滚入可视区
  useEffect(() => {
    if (!tocOpen || loadingInfo) return;
    const btn = activeTocBtnRef.current;
    if (btn && typeof btn.scrollIntoView === "function") {
      btn.scrollIntoView({ block: "nearest" });
    }
  }, [tocOpen, chapterIdx, chapters.length, loadingInfo]);

  // ResizeObserver + 版心模式变化动态重测舞台宽度（520ms 防抖 + <24px 死区严守 0.2 req/s 限流保护）
  useEffect(() => {
    if (loadingInfo) return;
    const stage = stageRef.current;
    if (!stage) return;

    let timer: number | undefined;
    const scheduleMeasure = () => {
      if (timer !== undefined) window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        const next = computeEbookStageDims(stageRef.current, effectiveWidthMode);
        setDims((prev) => {
          if (!prev) return next;
          const dw = Math.abs(next.w - prev.w);
          const dh = Math.abs(next.h - prev.h);
          if (dw < EBOOK_RESIZE_MIN_DELTA_W && dh < 80) {
            return prev;
          }
          return {
            w: dw >= EBOOK_RESIZE_MIN_DELTA_W ? next.w : prev.w,
            h: dh >= 80 ? next.h : prev.h,
          };
        });
      }, EBOOK_RESIZE_DEBOUNCE_MS);
    };

    scheduleMeasure();

    if (typeof ResizeObserver === "undefined") {
      window.addEventListener("resize", scheduleMeasure);
      return () => {
        if (timer !== undefined) window.clearTimeout(timer);
        window.removeEventListener("resize", scheduleMeasure);
      };
    }

    const ro = new ResizeObserver(() => {
      scheduleMeasure();
    });
    ro.observe(stage);
    return () => {
      if (timer !== undefined) window.clearTimeout(timer);
      ro.disconnect();
    };
  }, [effectiveWidthMode, tocOpen, companionOpen, loadingInfo]);

  // 版式参数（宽 / 高 / 字号 / 行距 / 字体）改变时重置本地已完成章节集合，等待新版式首屏完成后重新预取
  const clientLayoutSig = dims
    ? `${dims.w}x${dims.h}:${debouncedLayout.fs}:${debouncedLayout.fl}:${debouncedLayout.ff}`
    : "";
  useEffect(() => {
    setPrefetchStatus(null);
    setLocalDoneChapters(new Set());
  }, [enid, clientLayoutSig]);

  // 拉取单批分页（严格串行、防重入）
  const fetchChunk = useCallback(
    async (
      indexToLoad: number,
      token: number,
      opts?: { refresh?: boolean; chapterOverride?: EbookChapter; dimsOverride?: { w: number; h: number } },
    ) => {
      const targetChapter = opts?.chapterOverride || activeChapterRef.current;
      const targetDims = opts?.dimsOverride || dims;
      if (!enid || !targetChapter || !targetDims) return false;
      if (!opts?.refresh && (inFlightRef.current || loadedIndicesRef.current.has(indexToLoad))) return false;

      inFlightRef.current = true;
      setLoadingPages(true);
      setError(null);
      try {
        const res = await api.ebookPages(enid, {
          chapterId: targetChapter.chapterId,
          index: indexToLoad,
          w: targetDims.w,
          h: targetDims.h,
          fs: debouncedLayout.fs,
          fl: debouncedLayout.fl,
          ff: debouncedLayout.ff,
          refresh: opts?.refresh,
        });
        if (token !== sessionTokenRef.current) return false;
        loadedIndicesRef.current.add(indexToLoad);

        const incoming = res.pages || [];
        const nextPages = indexToLoad === 0 ? incoming : [...pagesRef.current, ...incoming];
        pagesRef.current = nextPages;
        setPages(nextPages);
        const reachedEnd = Boolean(res.isEnd || incoming.length === 0);
        isEndRef.current = reachedEnd;
        setIsEnd(reachedEnd);
        const computedNext =
          res.nextIndex && res.nextIndex > indexToLoad
            ? res.nextIndex
            : indexToLoad + incoming.length;
        nextIndexRef.current = computedNext;
        setNextIndex(computedNext);
        if (indexToLoad === 0) {
          loadedChapterIdRef.current = targetChapter.chapterId;
          setFirstChunkReady(true);
        }
        if (reachedEnd) {
          setLocalDoneChapters((prev) => {
            if (prev.has(targetChapter.chapterId)) return prev;
            const next = new Set(prev);
            next.add(targetChapter.chapterId);
            return next;
          });
        }
        return true;
      } catch (e) {
        if (token === sessionTokenRef.current) {
          const msg = (e as Error).message || "电子书分页加载失败";
          setError(msg);
          toast(msg, "error");
        }
        return false;
      } finally {
        if (token === sessionTokenRef.current) {
          inFlightRef.current = false;
          setLoadingPages(false);
        }
      }
    },
    [enid, activeChapterId, dims, debouncedLayout, toast],
  );

  // 显式刷新当前电子书目录、当前章排版分片与云端书摘，并覆盖保存回本地 SQLite
  const handleRefreshBook = useCallback(async () => {
    if (!enid || refreshingBookRef.current) return;
    refreshingBookRef.current = true;
    setRefreshingBook(true);
    const token = ++sessionTokenRef.current;
    inFlightRef.current = false;
    drainingRef.current = false;
    loadedIndicesRef.current = new Set();
    loadedChapterIdRef.current = "";
    nextIndexRef.current = 0;
    isEndRef.current = false;
    pendingChapterTailRef.current = null;
    setPageCursor(0);
    setNextIndex(0);
    setIsEnd(false);

    try {
      const [freshInfo, freshNotes] = await Promise.all([
        api.ebookInfo(enid, true),
        api.ebookNotes(enid, true).catch(() => [] as EbookNote[]),
      ]);
      if (token !== sessionTokenRef.current) return;
      const nextChs = freshInfo.chapters || [];
      setInfo(freshInfo);
      setChapters(nextChs);
      setCloudNotes(Array.isArray(freshNotes) ? freshNotes : []);
      setNotesRefreshNonce((n) => n + 1);

      const safeIdx = chapterIdx < nextChs.length ? chapterIdx : 0;
      if (safeIdx !== chapterIdx) setChapterIdx(safeIdx);
      const targetCh = nextChs[safeIdx] || activeChapterRef.current;
      activeChapterRef.current = targetCh || null;
      const targetDims = dims || computeEbookStageDims(stageRef.current, widthModeRef.current);
      if (!dims) setDims(targetDims);
      if (targetCh && targetDims) {
        await fetchChunk(0, token, {
          refresh: true,
          chapterOverride: targetCh,
          dimsOverride: targetDims,
        });
      }
      if (token !== sessionTokenRef.current) return;
      toast("已刷新电子书目录与书摘", "success");
    } catch (e) {
      toast((e as Error).message || "刷新电子书失败", "error");
    } finally {
      refreshingBookRef.current = false;
      setRefreshingBook(false);
    }
  }, [enid, chapterIdx, dims, fetchChunk, toast]);

  // 当前章无缝静默续页：仅消费本地 SQLite 已缓存分片（onlyCached=true），零上游请求、零 loading 打扰
  const drainCachedChunks = useCallback(
    async (token: number): Promise<boolean> => {
      const curChapter = activeChapterRef.current;
      if (!enid || !curChapter || !dims) return false;
      if (drainingRef.current || inFlightRef.current || isEndRef.current) return false;
      let cursor = nextIndexRef.current;
      if (cursor <= 0) return false;

      let loadedAny = false;
      drainingRef.current = true;
      try {
        for (let step = 0; step < 32; step++) {
          if (
            token !== sessionTokenRef.current ||
            inFlightRef.current ||
            isEndRef.current ||
            loadedIndicesRef.current.has(cursor)
          ) {
            break;
          }
          const res = await api.ebookPages(enid, {
            chapterId: curChapter.chapterId,
            index: cursor,
            w: dims.w,
            h: dims.h,
            fs: debouncedLayout.fs,
            fl: debouncedLayout.fl,
            ff: debouncedLayout.ff,
            onlyCached: true,
          });
          if (token !== sessionTokenRef.current || inFlightRef.current) break;
          if (!res.cached) break;
          if (loadedIndicesRef.current.has(cursor)) break;
          loadedIndicesRef.current.add(cursor);

          const incoming = res.pages || [];
          if (incoming.length > 0) {
            loadedAny = true;
            const nextPages = [...pagesRef.current, ...incoming];
            pagesRef.current = nextPages;
            setPages(nextPages);
          }
          const reachedEnd = Boolean(res.isEnd || incoming.length === 0);
          isEndRef.current = reachedEnd;
          setIsEnd(reachedEnd);
          if (reachedEnd) {
            loadedAny = true;
            setLocalDoneChapters((prev) => {
              if (prev.has(curChapter.chapterId)) return prev;
              const next = new Set(prev);
              next.add(curChapter.chapterId);
              return next;
            });
            break;
          }
          const computedNext =
            res.nextIndex && res.nextIndex > cursor ? res.nextIndex : cursor + incoming.length;
          if (computedNext <= cursor) break;
          nextIndexRef.current = computedNext;
          setNextIndex(computedNext);
          cursor = computedNext;
        }
      } catch {
        // 静默忽略本地续页异常，不打扰前台阅读
      } finally {
        if (token === sessionTokenRef.current) {
          drainingRef.current = false;
        }
      }
      return loadedAny;
    },
    [enid, activeChapterId, dims, debouncedLayout],
  );

  const pendingPosition = useRef(useAppStore.getState().bookPosition);
  useEffect(() => {
    pendingPosition.current = route.bookPosition
      ? { ...route.bookPosition, enid, chapterId: targetChapterId }
      : undefined;
  }, [route, enid, targetChapterId]);

  // 章节或排版参数变化时重置并只拉首批 index=0（首屏优先，绝不自动连拉多批；切章或排版变化优先于旧刷新）
  useEffect(() => {
    if (loadingInfo || !dims || !activeChapterId) return;
    // 同章重排（如进入专注模式）也会清空分页。保留重排前的位置，切章时不继承。
    const position = useAppStore.getState().bookPosition;
    if (position?.enid === enid && position.chapterId === activeChapterId) {
      pendingPosition.current ??= position;
    } else if (pendingPosition.current?.chapterId !== activeChapterId) {
      pendingPosition.current = undefined;
    }
    const token = ++sessionTokenRef.current;
    inFlightRef.current = false;
    drainingRef.current = false;
    loadedIndicesRef.current = new Set();
    loadedChapterIdRef.current = "";
    nextIndexRef.current = 0;
    isEndRef.current = false;
    setFirstChunkReady(false);
    pagesRef.current = [];
    setPages([]);
    setPageCursor(0);
    setNextIndex(0);
    setIsEnd(false);
    setError(null);
    stageRef.current?.scrollTo({ top: 0 });
    void fetchChunk(0, token);
  }, [enid, loadingInfo, dims, activeChapterId, debouncedLayout, fetchChunk]);

  // 位置恢复 effect（独立于 bookPosition 写回，避免 pageCursor 变化反复触发恢复）
  useEffect(() => {
    if (!firstChunkReady || !activeChapterId || !pages.length || loadingInfo || !loadedIndicesRef.current.has(0)) return;
    const saved = pendingPosition.current;
    const stage = stageRef.current;
    if (!saved || !stage || saved.enid !== enid || saved.chapterId !== activeChapterId) return;

    const needMore =
      (saved.page >= pages.length || saved.top > stage.scrollHeight - stage.clientHeight) && !isEnd;
    if (needMore && !drainingRef.current && !inFlightRef.current) {
      const token = sessionTokenRef.current;
      void drainCachedChunks(token).then((loadedAny) => {
        if (token !== sessionTokenRef.current) return;
        if (!loadedAny && pendingPosition.current === saved) {
          pendingPosition.current = undefined;
        }
      });
    }
    restoringScrollRef.current = true;
    stage.scrollTop = saved.top;
    latestScrollTopRef.current = stage.scrollTop;
    if (typeof window !== "undefined") {
      window.requestAnimationFrame(() => {
        restoringScrollRef.current = false;
      });
    } else {
      restoringScrollRef.current = false;
    }
    const cursor = Math.min(saved.page, pages.length - 1);
    setPageCursor(cursor);
    if (isEnd || (cursor === saved.page && stage.scrollTop >= saved.top - 1)) {
      pendingPosition.current = undefined;
    }
  }, [
    firstChunkReady,
    pages.length,
    loadingInfo,
    isEnd,
    enid,
    activeChapterId,
    targetChapterId,
    drainCachedChunks,
  ]);

  // bookPosition 写回 effect（与恢复分离，避免相互触发）
  useEffect(() => {
    if (!firstChunkReady || !activeChapterId || !pages.length || loadingInfo) return;
    const stage = stageRef.current;
    const top = stage?.scrollTop || latestScrollTopRef.current || 0;
    useAppStore.setState({
      bookPosition: { enid, chapterId: activeChapterId, top, page: pageCursor },
    });
  }, [firstChunkReady, activeChapterId, pages.length, loadingInfo, enid, pageCursor]);

  useEffect(() => {
    return () => {
      if (scrollSaveTimerRef.current !== null) {
        window.clearTimeout(scrollSaveTimerRef.current);
        scrollSaveTimerRef.current = null;
      }
    };
  }, [enid, activeChapterId]);

  // 当前章首屏 index=0 就绪后，自动静默启动/重定向后端全书环形缓存（组件卸载时不强杀，保留后台继续缓存）
  useEffect(() => {
    if (!firstChunkReady || loadingInfo || !enid || !dims || chapters.length === 0 || error) {
      return;
    }
    let cancelled = false;
    const token = sessionTokenRef.current;
    void api
      .startEbookPrefetch(enid, {
        startChapterIndex: chapterIdx,
        w: dims.w,
        h: dims.h,
        fs: debouncedLayout.fs,
        fl: debouncedLayout.fl,
        ff: debouncedLayout.ff,
        chapters,
      })
      .then((st) => {
        if (cancelled || token !== sessionTokenRef.current) return;
        setPrefetchStatus(st);
        if (!isEndRef.current && (st.cachedPages > 0 || st.status === "done")) {
          void drainCachedChunks(token);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [
    firstChunkReady,
    loadingInfo,
    enid,
    chapterIdx,
    dims,
    debouncedLayout,
    chapters,
    error,
    drainCachedChunks,
  ]);

  // 当后台预取处于 running 时每 3.5 秒轻量轮询进度，并顺手把当前章新落盘的分片静默追加进 pages
  useEffect(() => {
    if (!enid || !dims || loadingInfo || prefetchStatus?.status !== "running") {
      return;
    }
    let cancelled = false;
    const timer = window.setInterval(() => {
      const token = sessionTokenRef.current;
      void api
        .ebookPrefetchStatus(enid, {
          w: dims.w,
          h: dims.h,
          fs: debouncedLayout.fs,
          fl: debouncedLayout.fl,
          ff: debouncedLayout.ff,
        })
        .then((st) => {
          if (cancelled) return;
          setPrefetchStatus(st);
          if (!isEndRef.current && token === sessionTokenRef.current && st.cachedPages > 0) {
            void drainCachedChunks(token);
          }
        })
        .catch(() => {});
    }, EBOOK_PREFETCH_POLL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [enid, dims, debouncedLayout, loadingInfo, prefetchStatus?.status, drainCachedChunks]);

  // 电子书阅读心跳（每 15 秒活跃阅读上报 modality:"ebook"）
  useEffect(() => {
    if (!enid) return;
    let activeSec = 0;
    const timer = window.setInterval(() => {
      if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
      if (Date.now() - lastActivityRef.current > 30_000) return;
      activeSec += 1;
      if (activeSec >= 15) {
        activeSec = 0;
        void api
          .pulse({
            productEnid: enid,
            lessonEnid: activeChapter?.chapterId || enid,
            modality: "ebook",
            seconds: 15,
          })
          .catch(() => {});
      }
    }, 1000);
    return () => window.clearInterval(timer);
  }, [enid, activeChapter?.chapterId]);

  const syncScrollEdges = useCallback(() => {
    const el = stageRef.current;
    if (!el) return;
    const atTop = el.scrollTop <= 12;
    const atBottom = el.scrollHeight > 0 && el.scrollTop + el.clientHeight >= el.scrollHeight - 12;
    setScrollEdges((prev) =>
      prev.atTop === atTop && prev.atBottom === atBottom ? prev : { atTop, atBottom },
    );
  }, []);

  useEffect(() => {
    syncScrollEdges();
  }, [syncScrollEdges, pages.length, prefs.pageMode, chapterIdx, isEnd, firstChunkReady, dims]);

  const selectChapter = useCallback(
    (idx: number, preserveTail = false) => {
      if (idx < 0 || idx >= chapters.length || idx === chapterIdx) return;
      if (!preserveTail) {
        pendingChapterTailRef.current = null;
      }
      pendingPosition.current = undefined;
      lastActivityRef.current = Date.now();
      setChapterIdx(idx);
    },
    [chapters.length, chapterIdx],
  );

  // 从下一章首屏/顶部回退到上一章时，待新章首批加载完成后自动落到最后一页或底部
  useEffect(() => {
    const mode = pendingChapterTailRef.current;
    if (
      !mode ||
      !firstChunkReady ||
      loadingInfo ||
      !loadedIndicesRef.current.has(0) ||
      loadedChapterIdRef.current !== activeChapterId
    ) {
      return;
    }
    const token = sessionTokenRef.current;
    let alive = true;
    const landAtTail = async () => {
      if (!isEndRef.current && nextIndexRef.current > 0) {
        await drainCachedChunks(token);
      }
      if (!alive || token !== sessionTokenRef.current || pendingChapterTailRef.current !== mode) {
        return;
      }
      if (mode === "page") {
        setPageCursor(Math.max(0, pagesRef.current.length - 1));
      } else {
        const scrollToBottom = () => {
          const el = stageRef.current;
          if (!el) return;
          const targetTop = Math.max(0, el.scrollHeight - el.clientHeight);
          if (typeof el.scrollTo === "function") {
            try {
              el.scrollTo({ top: targetTop });
            } catch {
              el.scrollTop = targetTop;
            }
          }
          if (el.scrollTop !== targetTop) {
            el.scrollTop = targetTop;
          }
          latestScrollTopRef.current = el.scrollTop;
          syncScrollEdges();
        };
        scrollToBottom();
        if (typeof window !== "undefined" && typeof window.requestAnimationFrame === "function") {
          window.requestAnimationFrame(() => {
            if (alive && token === sessionTokenRef.current) {
              scrollToBottom();
            }
          });
        }
      }
      pendingChapterTailRef.current = null;
    };
    void landAtTail();
    return () => {
      alive = false;
    };
  }, [firstChunkReady, loadingInfo, activeChapterId, drainCachedChunks, syncScrollEdges]);

  // 左右翻页动作（克制预取：仅当走到已加载最后一页且未完章时请求下一批）
  const turnPage = useCallback(
    async (delta: 1 | -1) => {
      pendingPosition.current = undefined;
      lastActivityRef.current = Date.now();
      const target = pageCursor + delta;
      if (target < 0) {
        if (chapterIdx > 0) {
          pendingChapterTailRef.current = "page";
          selectChapter(chapterIdx - 1, true);
        }
        return;
      }
      if (target < pagesRef.current.length) {
        setPageCursor(target);
        if (delta > 0 && !isEndRef.current && nextIndexRef.current > 0) {
          if (target >= pagesRef.current.length - 1) {
            void fetchChunk(nextIndexRef.current, sessionTokenRef.current);
          } else if (target >= pagesRef.current.length - 4) {
            void drainCachedChunks(sessionTokenRef.current);
          }
        }
        return;
      }
      if (!isEndRef.current && nextIndexRef.current > 0) {
        const ok = await fetchChunk(nextIndexRef.current, sessionTokenRef.current);
        if (ok && target < pagesRef.current.length) setPageCursor(target);
      } else if (isEndRef.current && chapterIdx < chapters.length - 1) {
        selectChapter(chapterIdx + 1);
      }
    },
    [pageCursor, chapterIdx, chapters.length, fetchChunk, drainCachedChunks, selectChapter],
  );

  // 上下滚动模式下按一屏步进翻页
  const stepScrollPage = useCallback(
    async (delta: 1 | -1) => {
      const stage = stageRef.current;
      if (!stage) return;
      pendingPosition.current = undefined;
      lastActivityRef.current = Date.now();
      const step = Math.max(240, Math.round(stage.clientHeight * 0.86));
      const maxTop = Math.max(0, stage.scrollHeight - stage.clientHeight);
      const scrollStageTo = (top: number) => {
        const clamped = Math.max(0, Math.min(maxTop, top));
        if (typeof stage.scrollTo === "function") {
          try {
            stage.scrollTo({ top: clamped, behavior: "smooth" });
          } catch {
            stage.scrollTop = clamped;
          }
        } else {
          stage.scrollTop = clamped;
        }
        latestScrollTopRef.current = clamped;
        setScrollEdges({
          atTop: clamped <= 12,
          atBottom: stage.scrollHeight > 0 && clamped + stage.clientHeight >= stage.scrollHeight - 12,
        });
      };

      if (delta === 1) {
        if (stage.scrollTop + stage.clientHeight < stage.scrollHeight - 12) {
          const nextTop = Math.min(maxTop, stage.scrollTop + step);
          scrollStageTo(nextTop);
          if (!isEndRef.current && nextIndexRef.current > 0 && stage.scrollHeight - nextTop - stage.clientHeight < 960) {
            void drainCachedChunks(sessionTokenRef.current);
          }
          return;
        }
        if (!isEndRef.current && nextIndexRef.current > 0) {
          const loaded = await drainCachedChunks(sessionTokenRef.current);
          if (!loaded) {
            await fetchChunk(nextIndexRef.current, sessionTokenRef.current);
          }
          return;
        }
        if (isEndRef.current && chapterIdx < chapters.length - 1) {
          selectChapter(chapterIdx + 1);
        }
        return;
      }

      if (stage.scrollTop > 12) {
        scrollStageTo(Math.max(0, stage.scrollTop - step));
        return;
      }
      if (chapterIdx > 0) {
        pendingChapterTailRef.current = "scroll";
        selectChapter(chapterIdx - 1, true);
      }
    },
    [chapterIdx, chapters.length, drainCachedChunks, fetchChunk, selectChapter],
  );

  const handleStepPage = useCallback(
    (delta: 1 | -1) => {
      if (prefs.pageMode === "page") {
        void turnPage(delta);
      } else {
        void stepScrollPage(delta);
      }
    },
    [prefs.pageMode, turnPage, stepScrollPage],
  );

  // 双模式键盘翻页（page 与 scroll 模式均支持；输入框/弹窗/组合输入内不拦截）
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (
        e.defaultPrevented ||
        e.altKey ||
        e.ctrlKey ||
        e.metaKey ||
        e.isComposing ||
        e.keyCode === 229 ||
        document.querySelector('[aria-modal="true"]')
      ) {
        return;
      }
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
      const isSpace = e.key === " " || e.code === "Space";
      if (prefs.pageMode === "page") {
        if (
          e.key === "ArrowRight" ||
          e.key === "PageDown" ||
          (isSpace && !e.shiftKey) ||
          e.key === "j" ||
          e.key === "J"
        ) {
          e.preventDefault();
          void turnPage(1);
        } else if (
          e.key === "ArrowLeft" ||
          e.key === "PageUp" ||
          (isSpace && e.shiftKey) ||
          e.key === "k" ||
          e.key === "K"
        ) {
          e.preventDefault();
          void turnPage(-1);
        }
      } else {
        if (e.key === "ArrowRight" || e.key === "PageDown" || (isSpace && !e.shiftKey)) {
          e.preventDefault();
          void stepScrollPage(1);
        } else if (e.key === "ArrowLeft" || e.key === "PageUp" || (isSpace && e.shiftKey)) {
          e.preventDefault();
          void stepScrollPage(-1);
        }
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [prefs.pageMode, turnPage, stepScrollPage]);

  const currentPage = useMemo(() => pages[pageCursor] || null, [pages, pageCursor]);
  const [bookMark, setBookMark] = useState<Highlight | null>(null);
  const [rebinding, setRebinding] = useState(false);
  useEffect(() => {
    let alive = true;
    setBookMark(null);
    setRebinding(false);
    if (route.highlightId && activeChapterId && activeChapterId === targetChapterId) {
      void api
        .highlights({ lesson: activeChapterId, limit: 1000 })
        .then((r) => {
          const item = r.list.find(
            (h) =>
              h.id === route.highlightId && h.productEnid === enid && h.lessonKind === "ebook" && h.blockIndex >= 0,
          );
          if (alive && item) setBookMark(item);
        })
        .catch(() => {
          if (alive) toast("书摘定位失败", "error");
        });
    }
    return () => {
      alive = false;
    };
  }, [enid, activeChapterId, targetChapterId, route.highlightId, toast]);
  const located = useMemo(
    () =>
      bookMark && pages.length
        ? locateHighlights(
            pages.map((p) => ({ text: extractEbookPagesText([p]) })),
            [
              {
                ...bookMark,
                startOffset: bookMark.anchor?.startOffset ?? -1,
                endOffset: bookMark.anchor?.endOffset ?? 0,
              },
            ],
          ).found[0]
        : undefined,
    [bookMark, pages],
  );
  useEffect(() => {
    if (!bookMark || !firstChunkReady || rebinding) return;
    if (!located) {
      if (!isEnd) void drainCachedChunks(sessionTokenRef.current);
      return;
    }
    setPageCursor(located.blockIndex);
    const page = stageRef.current?.querySelectorAll<HTMLElement>(".dd-svg-page")[located.blockIndex];
    page?.scrollIntoView?.({ block: "center" });
    page?.animate?.([{ outline: "2px solid var(--accent)" }, { outline: "2px solid transparent" }], 1600);
  }, [located?.blockIndex, bookMark, firstChunkReady, rebinding, isEnd, drainCachedChunks]);
  const chapterContextText = useMemo(() => extractEbookPagesText(pages), [pages]);

  const doneChapterIdSet = useMemo(() => {
    const s = new Set<string>(localDoneChapters);
    if (prefetchStatus?.doneChapterIds) {
      for (const cid of prefetchStatus.doneChapterIds) {
        if (cid) s.add(cid);
      }
    }
    return s;
  }, [localDoneChapters, prefetchStatus?.doneChapterIds]);

  const totalChapterCount = chapters.length || prefetchStatus?.totalChapters || 0;
  const cachedChapterCount =
    totalChapterCount > 0
      ? Math.min(
          totalChapterCount,
          Math.max(prefetchStatus?.cachedChapters ?? 0, doneChapterIdSet.size),
        )
      : 0;
  const isAllCached =
    totalChapterCount > 0 &&
    Boolean(
      prefetchStatus &&
        (prefetchStatus.status === "done" || cachedChapterCount >= totalChapterCount),
    );
  const isPrefetchRunning = !isAllCached && prefetchStatus?.status === "running";
  const isPrefetchPaused = !isAllCached && prefetchStatus?.status === "paused";
  const showCacheBadge = isAllCached || isPrefetchRunning || isPrefetchPaused;
  const cacheBadgeLabel = isAllCached
    ? "全书已缓存 ✓"
    : isPrefetchRunning
      ? `缓存中 ${cachedChapterCount}/${totalChapterCount} 章`
      : `已缓存 ${cachedChapterCount}/${totalChapterCount} 章`;
  const cacheBadgeTitle = isAllCached
    ? `全书 ${totalChapterCount} 章已缓存至本地，支持秒翻页与瞬时切章`
    : isPrefetchPaused
      ? prefetchStatus?.error || "后台缓存已暂停"
      : `正在后台按阅读顺序静默缓存全书（${cachedChapterCount}/${totalChapterCount} 章）`;

  const inspectSvgSelection = useCallback(() => {
    const stage = stageRef.current;
    if (!stage || typeof window === "undefined") return;
    // 若焦点正在浮条内（如写笔记 textarea），不因 selectionchange 关闭浮条
    const activeEl = document.activeElement;
    if (activeEl && activeEl.closest?.('[data-testid="selection-toolbar"]')) {
      return;
    }
    const sel = window.getSelection();
    if (!sel || sel.rangeCount === 0 || sel.isCollapsed) {
      setToolbarTarget(null);
      return;
    }
    const text = sel.toString().replace(/\s+/g, " ").trim();
    if (text.length < 2) {
      setToolbarTarget(null);
      return;
    }
    const range = sel.getRangeAt(0);
    if (!stage.contains(range.commonAncestorContainer)) {
      return;
    }
    const host = range.startContainer.parentElement?.closest(".dd-svg-page");
    const index =
      prefs.pageMode === "page"
        ? pageCursor
        : Array.from(stage.querySelectorAll(".dd-svg-page")).findIndex((node) => node === host);
    const source = pages[index] ? extractEbookPagesText([pages[index]]) : "";
    const match = findFoldedRange(source, text);
    const start = match ? match.start : 0;
    const end = match ? match.end : Array.from(text).length;
    const anchor = {
      blockIndex: Math.max(0, index),
      startOffset: start,
      endOffset: end,
      text,
    };
    if (rebinding && bookMark) {
      if (!match || match.repeated) {
        toast(match?.repeated ? "本页有多处相同文字，请多选一些上下文" : "未能在本页定位所选文字，请重新划选", "info");
        return;
      }
      sel.removeAllRanges();
      if (window.confirm("重新绑定此书摘到「" + text.slice(0, 60) + "」？")) {
        void api
          .updateHighlight(bookMark.id, { anchor: captureAnchor(source, anchor) })
          .then((updated) => {
            if (activeChapterRef.current?.chapterId === updated.lessonEnid) {
              setBookMark(updated);
              setRebinding(false);
              bumpHighlights();
            }
          })
          .catch((e) => toast(e.message, "error"));
      }
      return;
    }
    const rawRect = range.getBoundingClientRect();
    const fallbackEl =
      range.commonAncestorContainer.nodeType === Node.ELEMENT_NODE
        ? (range.commonAncestorContainer as Element)
        : range.commonAncestorContainer.parentElement;
    const rect =
      rawRect.width === 0 && rawRect.height === 0 && fallbackEl
        ? fallbackEl.getBoundingClientRect()
        : rawRect;
    const safeRect =
      rect.width === 0 && rect.height === 0
        ? { top: 200, bottom: 224, left: 320, width: 120 }
        : { top: rect.top, bottom: rect.bottom, left: rect.left, width: rect.width };
    setToolbarTarget({
      mode: "selection",
      anchor,
      rect: safeRect,
    });
  }, [pageCursor,pages,bookMark,rebinding,prefs.pageMode,bumpHighlights,toast]);

  useEffect(() => {
    const onSelectionChange = () => {
      if (pointerSelectingRef.current) return;
      inspectSvgSelection();
    };
    const onWindowMouseUp = () => {
      if (!pointerSelectingRef.current) return;
      pointerSelectingRef.current = false;
      inspectSvgSelection();
    };
    document.addEventListener("selectionchange", onSelectionChange);
    window.addEventListener("mouseup", onWindowMouseUp);
    return () => {
      document.removeEventListener("selectionchange", onSelectionChange);
      window.removeEventListener("mouseup", onWindowMouseUp);
    };
  }, [inspectSvgSelection]);

  useEffect(() => {
    setToolbarTarget(null);
  }, [chapterIdx, pageCursor]);

  const toolbarDetail = useMemo<LessonDetail>(
    () => ({
      lesson: {
        enid: activeChapter?.chapterId || enid,
        kind: "ebook" as unknown as LessonKind,
        title: activeChapter?.title || `第 ${chapterIdx + 1} 章`,
        summary: "",
        orderNum: chapterIdx,
        duration: 0,
        publishTime: 0,
        isRead: false,
        hasVideo: false,
        highlightCount: 0,
        audioCached: false,
        listenPosition: 0,
      },
      productEnid: enid,
      productTitle: info?.title || "电子书",
      author: info?.author || "",
      blocks: [],
    }),
    [activeChapter?.chapterId, activeChapter?.title, chapterIdx, enid, info?.author, info?.title],
  );

  const handleCreateEbookHighlight = useCallback(
    async (opts: {
      anchor: Anchor;
      color: HighlightColor;
      note: string;
      isQuote: boolean;
      audioTime: number;
    }): Promise<Highlight | null> => {
      const ch = activeChapterRef.current;
      if (!enid || !ch) return null;
      const source = pages[opts.anchor.blockIndex] ? extractEbookPagesText([pages[opts.anchor.blockIndex]]) : "";
      const match = findFoldedRange(source, opts.anchor.text);
      if (match?.repeated) {
        toast("本页有多处相同文字，请多选一些上下文", "info");
        return null;
      }
      const resolvedAnchor = match
        ? { ...opts.anchor, startOffset: match.start, endOffset: match.end }
        : opts.anchor;
      try {
        const created = await api.createHighlight({
          productEnid: enid,
          productTitle: info?.title || "电子书",
          lessonEnid: ch.chapterId,
          lessonKind: "ebook",
          lessonTitle: ch.title || `第 ${chapterIdx + 1} 章`,
          author: info?.author || "",
          blockIndex: resolvedAnchor.blockIndex,
          startOffset: resolvedAnchor.startOffset,
          endOffset: resolvedAnchor.endOffset,
          text: resolvedAnchor.text,
          anchor: captureAnchor(source, resolvedAnchor),
          note: opts.note,
          audioTime: -1,
          color: opts.color,
          isQuote: opts.isQuote,
        });
        bumpHighlights();
        setNotesRefreshNonce((n) => n + 1);
        toast(opts.note ? "已保存笔记" : opts.isQuote ? "已收录到金句库" : "已保存划线", "success");
        return created;
      } catch (e) {
        toast((e as Error).message || "保存划线失败", "error");
        return null;
      }
    },
    [enid, info?.title, info?.author, chapterIdx, pages, bumpHighlights, toast],
  );

  const handleUpdateEbookHighlight = useCallback(
    async (
      id: string,
      patch: { color?: HighlightColor; note?: string; isQuote?: boolean },
    ): Promise<Highlight | null> => {
      try {
        const updated = await api.updateHighlight(id, patch);
        bumpHighlights();
        if (patch.note !== undefined) toast("笔记已更新", "success");
        return updated;
      } catch (e) {
        toast((e as Error).message || "更新划线失败", "error");
        return null;
      }
    },
    [bumpHighlights, toast],
  );

  const handleDeleteEbookHighlight = useCallback(
    async (id: string) => {
      try {
        await api.deleteHighlight(id);
        bumpHighlights();
        toast("已删除划线", "info");
      } catch (e) {
        toast((e as Error).message || "删除划线失败", "error");
      }
    },
    [bumpHighlights, toast],
  );

  return (
    <div className="dd-ebook-reader" data-testid="ebook-reader">
      {/* 48px 顶栏 */}
      <header className="sip-topbar wails-drag" style={focused && macTrafficInset ? { paddingLeft: 88 } : undefined}>
        <button className="sip-btn sip-btn--ghost sip-btn--icon wails-no-drag" title={focused ? "退出专注 (Esc)" : "专注阅读 (F)"} aria-pressed={focused} onClick={() => useAppStore.getState().toggleFocus()}>{focused ? "↙" : "⛶"}</button>
        <div style={{ display: "flex", alignItems: "center", gap: 6, minWidth: 0 }} className="wails-no-drag">
          {fromEbookDetail ? (
            <>
              <button
                type="button"
                className="sip-btn sip-btn--secondary sip-btn--sm"
                onClick={() => navigate({ view: "ebookDetail", enid, fromCatalog })}
                title="返回电子书详情"
              >
                <ArrowLeft size={13.5} /> 书籍详情
              </button>
              {fromCatalog && (
                <button
                  type="button"
                  data-testid="back-to-catalog-btn"
                  className="sip-btn sip-btn--ghost sip-btn--sm"
                  onClick={() => navigate({ view: "catalog" })}
                  title="返回官方全库"
                >
                  官方全库
                </button>
              )}
            </>
          ) : fromCatalog ? (
            <button
              type="button"
              data-testid="back-to-catalog-btn"
              className="sip-btn sip-btn--secondary sip-btn--sm"
              onClick={() => navigate({ view: "catalog" })}
              title="返回官方全库"
            >
              <ArrowLeft size={13.5} /> 返回官方全库
            </button>
          ) : (
            <button
              type="button"
              className="sip-btn sip-btn--ghost"
              onClick={() => navigate({ view: "ebook", enid })}
              title="返回电子书架"
            >
              <ArrowLeft size={14} /> 书架
            </button>
          )}
          <button
            type="button"
            className={`sip-btn sip-btn--ghost sip-btn--icon ${tocOpen ? "is-active" : ""}`}
            title={tocOpen ? "收起目录" : "展开目录"}
            aria-label="切换目录"
            onClick={() => {
              if (focused) useAppStore.getState().toggleFocus();
              if (outline.overlay) outline.setOpen(!tocOpen);
              else setTocVisible(!tocOpen);
            }}
          >
            <List size={15} />
          </button>
          <span
            style={{
              fontSize: 13,
              fontWeight: 600,
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
            }}
          >
            {info?.title || "电子书"}
          </span>
          {activeChapter ? (
            <span
              style={{
                fontSize: 12,
                color: "var(--muted)",
                overflow: "hidden",
                textOverflow: "ellipsis",
                whiteSpace: "nowrap",
              }}
            >
              · {activeChapter.title}
            </span>
          ) : null}
        </div>

        <div style={{ display: "flex", alignItems: "center", gap: 6 }} className="wails-no-drag">
          {showCacheBadge ? (
            <span
              data-testid="ebook-topbar-cache-status"
              className={`dd-ebook-cache-pill ${
                isAllCached ? "is-done" : isPrefetchRunning ? "is-running" : "is-paused"
              }`}
              title={cacheBadgeTitle}
            >
              {isPrefetchRunning ? <span className="dd-ebook-cache-dot" aria-hidden="true" /> : null}
              <span>{cacheBadgeLabel}</span>
            </span>
          ) : null}
          <button
            type="button"
            data-testid="ebook-reader-refresh-btn"
            className="sip-btn sip-btn--ghost sip-btn--icon"
            title="刷新目录、当前章与云端书摘"
            aria-label="刷新电子书"
            disabled={loadingInfo || loadingPages || refreshingBook}
            onClick={() => void handleRefreshBook()}
          >
            <RefreshCw
              size={13.5}
              style={refreshingBook ? { animation: "sip-spin 0.8s linear infinite" } : undefined}
            />
          </button>

          <button
            type="button"
            className="sip-btn sip-btn--ghost sip-btn--sm"
            disabled={chapterIdx <= 0}
            onClick={() => selectChapter(chapterIdx - 1)}
          >
            上一章
          </button>
          <button
            type="button"
            className="sip-btn sip-btn--ghost sip-btn--sm"
            disabled={chapterIdx >= chapters.length - 1}
            onClick={() => selectChapter(chapterIdx + 1)}
          >
            下一章
          </button>

          <button
            type="button"
            data-testid="ebook-fullwidth-btn"
            aria-pressed={prefs.widthMode === "full"}
            className={`sip-btn sip-btn--ghost sip-btn--sm ${
              prefs.widthMode === "full" ? "is-active" : ""
            }`}
            title={
              prefs.widthMode === "full"
                ? "恢复适中版心（当前已全面撑开阅读区）"
                : "全面撑开阅读区"
            }
            onClick={toggleFullWidth}
          >
            {prefs.widthMode === "full" ? <Minimize2 size={13.5} /> : <Maximize2 size={13.5} />}
            <span>全面撑开</span>
          </button>

          <button
            type="button"
            data-testid="ebook-page-mode-btn"
            aria-pressed={prefs.pageMode === "page"}
            className={`sip-btn sip-btn--ghost sip-btn--sm ${
              prefs.pageMode === "page" ? "is-active" : ""
            }`}
            title={
              prefs.pageMode === "page"
                ? "当前为左右翻页，点击切换为上下滚动"
                : "当前为上下滚动，点击切换为左右翻页"
            }
            onClick={() =>
              setPrefs((p) => ({
                ...p,
                pageMode: p.pageMode === "page" ? "scroll" : "page",
              }))
            }
          >
            {prefs.pageMode === "page" ? <ArrowLeftRight size={13.5} /> : <ArrowUpDown size={13.5} />}
            <span>{prefs.pageMode === "page" ? "左右翻页" : "上下滚动"}</span>
          </button>

          <div ref={settingsAnchorRef} className="dd-popover-anchor">
            <button
              type="button"
              data-testid="ebook-aa-btn"
              className={`sip-btn sip-btn--ghost ${settingsOpen ? "is-active" : ""}`}
              onClick={() => setSettingsOpen((v) => !v)}
            >
              <span style={{ fontFamily: "var(--font-serif)", fontWeight: 600, fontSize: 13.5 }}>Aa</span>
            </button>

            {settingsOpen ? (
              <div className="dd-aa-popover" role="dialog" aria-label="电子书排版设置">
                <div className="dd-aa-header">
                  <span className="dd-aa-title">电子书排版</span>
                  <button
                    type="button"
                    className="dd-aa-reset"
                    onClick={() => {
                      hasExplicitWidthModeRef.current = true;
                      setPrefs((p) => ({
                        ...DEFAULT_PREFS,
                        widthMode: globalReaderWidth === 0 ? "full" : "standard",
                        tocWidth: p.tocWidth,
                      }));
                    }}
                  >
                    恢复默认
                  </button>
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">版心宽度</span>
                  <div className="dd-seg">
                    {WIDTH_MODE_OPTIONS.map((m) => (
                      <button
                        key={m.id}
                        type="button"
                        data-testid={`ebook-width-${m.id}`}
                        className={`dd-seg-btn ${prefs.widthMode === m.id ? "is-active" : ""}`}
                        onClick={() => updateWidthMode(m.id)}
                      >
                        {m.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">翻页模式</span>
                  <div className="dd-seg">
                    {(
                      [
                        { id: "scroll", label: "上下滚动" },
                        { id: "page", label: "左右翻页" },
                      ] as { id: EbookPageMode; label: string }[]
                    ).map((m) => (
                      <button
                        key={m.id}
                        type="button"
                        className={`dd-seg-btn ${prefs.pageMode === m.id ? "is-active" : ""}`}
                        onClick={() => setPrefs((p) => ({ ...p, pageMode: m.id }))}
                      >
                        {m.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">书页底色</span>
                  <div className="dd-seg">
                    {PAPER_THEMES.map((t) => (
                      <button
                        key={t.value}
                        type="button"
                        className={`dd-seg-btn ${prefs.paperTheme === t.value ? "is-active" : ""}`}
                        onClick={() => setPrefs((p) => ({ ...p, paperTheme: t.value }))}
                      >
                        {t.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">排版字体</span>
                  <div className="dd-seg">
                    {SERVER_FONTS.map((f) => (
                      <button
                        key={f.value}
                        type="button"
                        className={`dd-seg-btn ${prefs.fontFamily === f.value ? "is-active" : ""}`}
                        onClick={() => setPrefs((p) => ({ ...p, fontFamily: f.value }))}
                      >
                        {f.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">字号</span>
                  <div className="dd-aa-stepper">
                    <button
                      type="button"
                      className="sip-btn sip-btn--secondary sip-btn--sm"
                      onClick={() =>
                        setPrefs((p) => ({ ...p, fontSize: Math.max(12, p.fontSize - 1) }))
                      }
                    >
                      A-
                    </button>
                    <span className="dd-aa-step-val">{prefs.fontSize}px</span>
                    <button
                      type="button"
                      className="sip-btn sip-btn--secondary sip-btn--sm"
                      onClick={() =>
                        setPrefs((p) => ({ ...p, fontSize: Math.min(28, p.fontSize + 1) }))
                      }
                    >
                      A+
                    </button>
                  </div>
                </div>

                <div className="dd-aa-row">
                  <span className="dd-aa-label">行距</span>
                  <div className="dd-seg">
                    {[
                      { v: 1.6, label: "紧凑" },
                      { v: 2.0, label: "标准" },
                      { v: 2.4, label: "宽松" },
                    ].map((opt) => (
                      <button
                        key={opt.v}
                        type="button"
                        className={`dd-seg-btn ${
                          Math.abs(prefs.lineHeight - opt.v) < 0.15 ? "is-active" : ""
                        }`}
                        onClick={() => setPrefs((p) => ({ ...p, lineHeight: opt.v }))}
                      >
                        {opt.label}
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            ) : null}
          </div>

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

          <button
            type="button"
            data-testid="ebook-companion-btn"
            aria-pressed={companionOpen}
            className={`sip-btn sip-btn--ghost sip-btn--sm ${companionOpen ? "is-active" : ""}`}
            title={companionOpen ? "收起右侧 AI 伴读工作台" : "展开右侧 AI 伴读工作台（对话 / 卡片 / 导读 / 笔记）"}
            onClick={toggleCompanion}
          >
            <PanelRight size={14} />
            <span>伴读</span>
          </button>
        </div>
      </header>
      {bookMark && <div style={{padding:"6px 18px",fontSize:12,background:"var(--list)"}}>
        {located ? "已定位至第 "+(located.blockIndex+1)+" 页" : "已加载书页中未能唯一定位"} · {bookMark.text.slice(0,60)}
        <button className="sip-btn sip-btn--ghost sip-btn--sm" onClick={()=>setRebinding(!rebinding)}>{rebinding?"请重新划选文字 · 取消":"重新绑定"}</button>
        <button className="sip-btn sip-btn--ghost sip-btn--sm" onClick={()=>setBookMark(null)}>关闭</button>
      </div>}

      <div className="dd-ebook-workspace">
        {/* 左侧章节目录 + Splitter 可拖拽调宽（200px ~ 440px，默认 268px） */}
        {tocOpen ? (
          <>
            {outline.overlay && <button type="button" aria-label="关闭目录遮罩" onClick={() => outline.setOpen(false)}
              style={{ position: "absolute", inset: 0, zIndex: 30, background: "rgba(0,0,0,.18)" }} />}
            <aside
              className="dd-ebook-toc"
              data-testid="ebook-toc"
              style={{ width: tocWidth, minWidth: tocWidth, maxWidth: tocWidth, position: outline.overlay ? "absolute" : undefined, zIndex: outline.overlay ? 31 : undefined }}
            >
              <div className="dd-ebook-toc-head">
                <span>章节目录（{chapters.length}）</span>
                {showCacheBadge ? (
                  <span
                    data-testid="ebook-toc-cache-status"
                    className={`dd-ebook-cache-status ${
                      isAllCached ? "is-done" : isPrefetchRunning ? "is-running" : "is-paused"
                    }`}
                    title={cacheBadgeTitle}
                  >
                    {isPrefetchRunning ? (
                      <span className="dd-ebook-cache-dot" aria-hidden="true" />
                    ) : null}
                    <span>{cacheBadgeLabel}</span>
                  </span>
                ) : null}
              </div>
              {chapters.length > 12 ? (
                <div className="dd-ebook-toc-filter">
                  <Search size={12.5} className="dd-ebook-toc-filter-icon" />
                  <input
                    type="text"
                    data-testid="ebook-toc-filter"
                    className="dd-ebook-toc-filter-input"
                    value={tocQuery}
                    onChange={(e) => setTocQuery(e.target.value)}
                    placeholder="过滤章节标题…"
                    aria-label="过滤章节标题"
                  />
                  {tocQuery ? (
                    <button
                      type="button"
                      className="dd-ebook-toc-filter-clear"
                      title="清空筛选"
                      aria-label="清空筛选"
                      onClick={() => setTocQuery("")}
                    >
                      <X size={12} />
                    </button>
                  ) : null}
                </div>
              ) : null}
              <div className="dd-ebook-toc-list" data-testid="ebook-toc-list">
                {loadingInfo ? (
                  <div style={{ padding: 12, fontSize: 12, color: "var(--muted)" }}>正在加载目录…</div>
                ) : filteredTocItems.length === 0 ? (
                  <div style={{ padding: 12, fontSize: 12, color: "var(--muted)" }}>无匹配章节</div>
                ) : (
                  filteredTocItems.map(({ ch, idx, level }) => {
                    const isActive = idx === chapterIdx;
                    const isChapterCached = doneChapterIdSet.has(ch.chapterId);
                    const titleText = ch.title || `第 ${idx + 1} 章`;
                    return (
                      <button
                        key={`${ch.chapterId}-${idx}`}
                        ref={isActive ? activeTocBtnRef : undefined}
                        type="button"
                        data-testid={`ebook-toc-item-${idx}`}
                        data-level={level}
                        className={`dd-ebook-toc-btn ${isActive ? "is-active" : ""}`}
                        title={titleText}
                        onClick={() => selectChapter(idx)}
                      >
                        <span className="dd-ebook-toc-btn-text">{titleText}</span>
                        {isChapterCached ? (
                          <span
                            className="dd-ebook-toc-cached-mark"
                            data-testid={`ebook-toc-cached-${idx}`}
                            title="本章已完整缓存，可秒开"
                            aria-label="已缓存"
                          >
                            ✓
                          </span>
                        ) : null}
                      </button>
                    );
                  })
                )}
              </div>
            </aside>
            {!outline.overlay && <Splitter
              testId="ebook-toc-splitter"
              value={tocWidth}
              min={EBOOK_TOC_MIN_W}
              max={EBOOK_TOC_MAX_W}
              defaultValue={EBOOK_TOC_DEFAULT_W}
              edge="right"
              onChange={setTocWidth}
              onCommit={(w) => setPrefs((p) => ({ ...p, tocWidth: w }))}
            />}
          </>
        ) : null}

        {/* 主 SVG 阅读舞台（外层 wrap 承载悬浮侧边翻页按钮，不改变 stageRef 尺寸测量） */}
        <div className="dd-ebook-stage-wrap">
          <button
            type="button"
            data-testid="ebook-side-prev"
            className="dd-ebook-side-btn is-prev"
            title="上一页 (← / PageUp)"
            aria-label="上一页"
            disabled={
              loadingPages ||
              (pages.length === 0 && !firstChunkReady) ||
              (prefs.pageMode === "page"
                ? pageCursor <= 0 && chapterIdx <= 0
                : chapterIdx <= 0 && scrollEdges.atTop)
            }
            onClick={() => handleStepPage(-1)}
          >
            <ChevronLeft size={20} />
          </button>

          <div
            ref={stageRef}
            data-testid="ebook-stage"
            className={`dd-ebook-stage ${effectiveWidthMode === "full" ? "is-full" : ""} ${
              prefs.pageMode === "page" ? "is-page-mode" : ""
            }`}
            onMouseDown={(e) => {
              pointerSelectingRef.current = true;
              mouseDownPointRef.current = { x: e.clientX, y: e.clientY };
            }}
            onMouseUp={() => {
              pointerSelectingRef.current = false;
              inspectSvgSelection();
            }}
            onClick={(e) => {
              const down = mouseDownPointRef.current;
              mouseDownPointRef.current = null;
              if (e.button !== 0 || pages.length === 0) return;
              const targetEl = e.target as HTMLElement | null;
              if (
                targetEl?.closest?.(
                  'button, a, input, select, textarea, [role="button"], [data-testid="selection-toolbar"]',
                )
              ) {
                return;
              }
              if (down && (Math.abs(e.clientX - down.x) > 6 || Math.abs(e.clientY - down.y) > 6)) {
                return;
              }
              if (typeof window !== "undefined" && window.getSelection()?.toString().trim()) {
                return;
              }
              if (toolbarTarget) {
                setToolbarTarget(null);
                return;
              }
              const rect = e.currentTarget.getBoundingClientRect();
              const ratio = rect.width > 0 ? (e.clientX - rect.left) / rect.width : 0.5;
              if (prefs.pageMode === "page") {
                if (ratio <= 0.3) void turnPage(-1);
                else if (ratio >= 0.7) void turnPage(1);
              } else {
                if (ratio <= 0.18) void stepScrollPage(-1);
                else if (ratio >= 0.82) void stepScrollPage(1);
              }
            }}
            onScroll={(e) => {
              const scrollTop = e.currentTarget.scrollTop;
              latestScrollTopRef.current = scrollTop;
              syncScrollEdges();
              if (!restoringScrollRef.current && pendingPosition.current) {
                pendingPosition.current = undefined;
              }
              if (firstChunkReady && scrollSaveTimerRef.current === null) {
                const snapEnid = enid;
                const snapChapter = activeChapterId;
                const snapPage = pageCursor;
                scrollSaveTimerRef.current = window.setTimeout(() => {
                  scrollSaveTimerRef.current = null;
                  if (activeChapterRef.current?.chapterId !== snapChapter) return;
                  useAppStore.setState({
                    bookPosition: {
                      enid: snapEnid,
                      chapterId: snapChapter,
                      top: latestScrollTopRef.current,
                      page: snapPage,
                    },
                  });
                }, 120);
              }
              lastActivityRef.current = Date.now();
              if (toolbarTarget) setToolbarTarget(null);
              if (prefs.pageMode !== "scroll" || loadingPages || isEnd || error || nextIndex <= 0) {
                return;
              }
              const el = e.currentTarget;
              const remaining = el.scrollHeight - el.scrollTop - el.clientHeight;
              if (el.scrollTop > 20 && remaining < 960 && remaining >= 320) {
                // 接近底部前顺手把本地 SQLite 已预取的分片无缝接上（零上游请求、零 loading）
                void drainCachedChunks(sessionTokenRef.current);
              } else if (el.scrollTop > 20 && remaining < 320) {
                // 用户主动滚至距底部 320px 内拉取下一批
                void fetchChunk(nextIndex, sessionTokenRef.current);
              }
            }}
          >
          <div
            data-testid="ebook-column"
            className={`dd-ebook-column ${
              effectiveWidthMode === "full"
                ? "is-full"
                : effectiveWidthMode === "wide"
                  ? "is-wide"
                  : ""
            }`}
          >
            {error && pages.length === 0 ? (
              <div
                className="dd-state-box"
                data-testid="ebook-reader-error-card"
                style={{
                  maxWidth: 460,
                  margin: "48px auto",
                  padding: "28px 24px",
                  borderRadius: 12,
                  background: "var(--list)",
                  border: "1px solid var(--border)",
                  textAlign: "center",
                  gap: 12,
                }}
              >
                {permDenied && <Lock size={20} style={{ color: "var(--accent)" }} />}
                <div style={{ fontSize: 15, fontWeight: 600, color: "var(--ink)", fontFamily: "var(--font-serif)" }}>
                  {permDenied ? "需登录会员或已购账号阅读" : "书页暂时无法加载"}
                </div>
                <span style={{ fontSize: 13, color: "var(--muted)", lineHeight: 1.6 }}>{error}</span>
                <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "center", gap: 8, marginTop: 4 }}>
                  {!loggedIn && (
                    <button
                      type="button"
                      className="sip-btn sip-btn--primary"
                      onClick={() => setLoginModalOpen(true)}
                    >
                      <LogIn size={13} /> 登录得到账号
                    </button>
                  )}
                  {fromEbookDetail && (
                    <button
                      type="button"
                      className="sip-btn sip-btn--secondary"
                      onClick={() => navigate({ view: "ebookDetail", enid, fromCatalog })}
                    >
                      <ArrowLeft size={13} /> 返回书籍详情
                    </button>
                  )}
                  {chapters.length > 0 && (
                    <button
                      type="button"
                      className="sip-btn sip-btn--secondary"
                      onClick={() => void fetchChunk(0, sessionTokenRef.current)}
                    >
                      <RefreshCw size={13} /> 重试加载
                    </button>
                  )}
                </div>
              </div>
            ) : prefs.pageMode === "scroll" ? (
              <>
                {pages.length > 0 ? (
                  <div className="dd-ebook-surface" data-eb-theme={prefs.paperTheme}>
                    {pages.map((p, idx) => (
                      <LazySvgPage key={`${chapterIdx}-${idx}`} page={p} />
                    ))}
                  </div>
                ) : null}

                {loadingPages ? (
                  <div className="dd-state-box" style={{ padding: 24 }}>
                    <Loader2 size={18} style={{ animation: "sip-spin 0.9s linear infinite" }} />
                    <span>正在加载章节排版（受限流保护，约 5 秒/批）…</span>
                  </div>
                ) : !isEnd && pages.length > 0 && nextIndex > 0 ? (
                  <div style={{ display: "flex", justifyContent: "center", padding: "8px 0" }}>
                    <button
                      type="button"
                      className="sip-btn sip-btn--secondary"
                      onClick={() => void fetchChunk(nextIndex, sessionTokenRef.current)}
                    >
                      加载后续书页
                    </button>
                  </div>
                ) : isEnd && pages.length > 0 ? (
                  <div className="dd-ebook-pager">
                    <button
                      type="button"
                      className="sip-btn sip-btn--secondary"
                      disabled={chapterIdx <= 0}
                      onClick={() => selectChapter(chapterIdx - 1)}
                    >
                      <ChevronLeft size={14} /> 上一章
                    </button>
                    <span style={{ fontSize: 12, color: "var(--muted)" }}>
                      本章共 {pages.length} 页
                    </span>
                    <button
                      type="button"
                      className="sip-btn sip-btn--primary"
                      disabled={chapterIdx >= chapters.length - 1}
                      onClick={() => selectChapter(chapterIdx + 1)}
                    >
                      下一章 <ChevronRight size={14} />
                    </button>
                  </div>
                ) : null}
              </>
            ) : (
              /* 左右单页模式 */
              <>
                <div className="dd-ebook-surface" data-eb-theme={prefs.paperTheme}>
                  {currentPage ? (
                    <LazySvgPage key={`${chapterIdx}-p-${pageCursor}`} page={currentPage} />
                  ) : (
                    <div className="dd-state-box" style={{ minHeight: 420, justifyContent: "center" }}>
                      {loadingPages ? (
                        <>
                          <Loader2 size={18} style={{ animation: "sip-spin 0.9s linear infinite" }} />
                          <span>正在排版当前页…</span>
                        </>
                      ) : (
                        <span>暂无书页</span>
                      )}
                    </div>
                  )}
                </div>

                <div className="dd-ebook-pager">
                  <button
                    type="button"
                    className="sip-btn sip-btn--secondary"
                    disabled={(pageCursor <= 0 && chapterIdx <= 0) || loadingPages}
                    onClick={() => void turnPage(-1)}
                  >
                    <ChevronLeft size={14} /> 上一页
                  </button>
                  <span style={{ fontFamily: "var(--font-mono)", fontSize: 12, color: "var(--muted)" }}>
                    {pages.length > 0 ? `${pageCursor + 1} / ${pages.length}${isEnd ? "" : "+"}` : "—"}
                  </span>
                  <button
                    type="button"
                    className="sip-btn sip-btn--secondary"
                    disabled={
                      loadingPages ||
                      (isEnd && pageCursor >= pages.length - 1 && chapterIdx >= chapters.length - 1)
                    }
                    onClick={() => void turnPage(1)}
                  >
                    下一页 <ChevronRight size={14} />
                  </button>
                </div>
              </>
            )}
          </div>
          </div>

          <button
            type="button"
            data-testid="ebook-side-next"
            className="dd-ebook-side-btn is-next"
            title="下一页 (→ / PageDown)"
            aria-label="下一页"
            disabled={
              loadingPages ||
              (pages.length === 0 && !firstChunkReady) ||
              (prefs.pageMode === "page"
                ? isEnd && pageCursor >= pages.length - 1 && chapterIdx >= chapters.length - 1
                : isEnd && chapterIdx >= chapters.length - 1 && scrollEdges.atBottom)
            }
            onClick={() => handleStepPage(1)}
          >
            <ChevronRight size={20} />
          </button>
        </div>

        {/* 右侧可拖拽调宽（340~440px）四标签伴读工作台 */}
        {companionOpen ? (
          <CompanionPanel
            ebookContext={{
              enid,
              bookTitle: info?.title || "电子书",
              author: info?.author || "",
              chapterId: activeChapter?.chapterId || "",
              chapterTitle: activeChapter?.title || `第 ${chapterIdx + 1} 章`,
              chapterIndex: chapterIdx,
              contextText: chapterContextText,
              loadingPages,
              cloudNotes,
              notesRefreshNonce,
            }}
          />
        ) : null}
      </div>

      {/* 电子书 SVG 文本划选轻纸浮条（复用 SelectionToolbar：4 色划线记笔记 / 问 AI / 转行动 / 做海报 / 复制） */}
      <SelectionToolbar
        target={toolbarTarget}
        detail={toolbarDetail}
        liveAudioTime={-1}
        onClose={() => setToolbarTarget(null)}
        onCreateHighlight={handleCreateEbookHighlight}
        onUpdateHighlight={handleUpdateEbookHighlight}
        onDeleteHighlight={handleDeleteEbookHighlight}
        onOpenPoster={(quote, note) =>
          openPoster({
            text: quote,
            productTitle: info?.title || "电子书",
            lessonTitle: activeChapter?.title || "",
            author: info?.author || "",
            note,
          })
        }
        onAskAi={(quote) => askAiWithSelection(quote)}
        onToast={toast}
      />
    </div>
  );
}

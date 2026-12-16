import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  List,
  Loader2,
  Lock,
  LogIn,
  RefreshCw,
} from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  api,
  ApiError,
  imgUrl,
  type EbookChapter,
  type EbookInfo,
  type EbookPage,
} from "../../api/client";
import { useAppStore } from "../../stores/app";
import { sanitizeEbookSvg } from "./svgSanitize";
import "./ebook.css";

type EbookPaperTheme = "default" | "paper" | "celadon" | "dark";
type EbookPageMode = "page" | "scroll";

interface EbookPrefs {
  fontSize: number;
  lineHeight: number;
  fontFamily: string;
  paperTheme: EbookPaperTheme;
  pageMode: EbookPageMode;
}

const DEFAULT_PREFS: EbookPrefs = {
  fontSize: 16,
  lineHeight: 2,
  fontFamily: "pingfang",
  paperTheme: "default",
  pageMode: "scroll",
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

function readPrefs(): EbookPrefs {
  try {
    const raw = window.localStorage?.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT_PREFS;
    const p = JSON.parse(raw) as Partial<EbookPrefs>;
    return {
      ...DEFAULT_PREFS,
      ...p,
      fontSize: Math.min(28, Math.max(12, Number(p.fontSize) || DEFAULT_PREFS.fontSize)),
      lineHeight: Math.min(3, Math.max(1.4, Number(p.lineHeight) || DEFAULT_PREFS.lineHeight)),
    };
  } catch {
    return DEFAULT_PREFS;
  }
}

function clampDim(v: number, min: number, max: number): number {
  return Math.round(Math.min(max, Math.max(min, v)));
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
  const navigate = useAppStore((s) => s.navigate);
  const setLoginModalOpen = useAppStore((s) => s.setLoginModalOpen);
  const toast = useAppStore((s) => s.toast);

  const enid = props.enid || route.enid || "";
  const fromCatalog = Boolean(route.fromCatalog);
  const fromEbookDetail = Boolean(route.fromEbookDetail);
  const initialChapterFromRoute = route.tab && /^\d+$/.test(route.tab) ? Number(route.tab) : 0;

  const [prefs, setPrefs] = useState<EbookPrefs>(() =>
    typeof window !== "undefined" ? readPrefs() : DEFAULT_PREFS,
  );
  // 服务端分页参数走防抖状态，避免连点 A+ 连续触发多次 get_pages
  const [debouncedLayout, setDebouncedLayout] = useState(() => ({
    fs: prefs.fontSize,
    fl: prefs.lineHeight,
    ff: prefs.fontFamily,
  }));

  const [tocOpen, setTocOpen] = useState(true);
  const [settingsOpen, setSettingsOpen] = useState(false);

  const [info, setInfo] = useState<EbookInfo | null>(null);
  const [chapters, setChapters] = useState<EbookChapter[]>([]);
  const [chapterIdx, setChapterIdx] = useState(0);
  const [dims, setDims] = useState<{ w: number; h: number } | null>(null);

  const [pages, setPages] = useState<EbookPage[]>([]);
  const [nextIndex, setNextIndex] = useState<number>(0);
  const [isEnd, setIsEnd] = useState<boolean>(false);
  const [pageCursor, setPageCursor] = useState<number>(0);

  const [loadingInfo, setLoadingInfo] = useState(true);
  const [loadingPages, setLoadingPages] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [permDenied, setPermDenied] = useState(false);

  const stageRef = useRef<HTMLDivElement | null>(null);
  const settingsAnchorRef = useRef<HTMLDivElement | null>(null);
  const inFlightRef = useRef(false);
  const loadedIndicesRef = useRef<Set<number>>(new Set());
  const sessionTokenRef = useRef(0);
  const lastActivityRef = useRef(Date.now());

  // 持久化阅读偏好 + 防抖服务端版式参数
  useEffect(() => {
    try {
      window.localStorage?.setItem(STORAGE_KEY, JSON.stringify(prefs));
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
    setPages([]);
    setChapterIdx(0);

    const run = async () => {
      try {
        const bookInfo = await api.ebookInfo(enid);
        if (cancelled) return;
        setInfo(bookInfo);
        const chs = bookInfo.chapters || [];
        setChapters(chs);
        if (chs.length > 0 && initialChapterFromRoute > 0 && initialChapterFromRoute < chs.length) {
          setChapterIdx(initialChapterFromRoute);
        }
        const stage = stageRef.current;
        const measuredW = clampDim((stage?.clientWidth || 760) - 48, 360, 820);
        const measuredH = clampDim((stage?.clientHeight || window.innerHeight - 110) - 48, 480, 1400);
        setDims({ w: measuredW, h: measuredH });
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

  // 拉取单批分页（严格串行、防重入）
  const fetchChunk = useCallback(
    async (indexToLoad: number, token: number) => {
      if (!enid || !activeChapter || !dims) return false;
      if (inFlightRef.current || loadedIndicesRef.current.has(indexToLoad)) return false;

      inFlightRef.current = true;
      setLoadingPages(true);
      setError(null);
      try {
        const res = await api.ebookPages(enid, {
          chapterId: activeChapter.chapterId,
          index: indexToLoad,
          w: dims.w,
          h: dims.h,
          fs: debouncedLayout.fs,
          fl: debouncedLayout.fl,
          ff: debouncedLayout.ff,
        });
        if (token !== sessionTokenRef.current) return false;
        loadedIndicesRef.current.add(indexToLoad);

        const incoming = res.pages || [];
        setPages((prev) => (indexToLoad === 0 ? incoming : [...prev, ...incoming]));
        const reachedEnd = Boolean(res.isEnd || incoming.length === 0);
        setIsEnd(reachedEnd);
        const computedNext =
          res.nextIndex && res.nextIndex > indexToLoad
            ? res.nextIndex
            : indexToLoad + incoming.length;
        setNextIndex(computedNext);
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
    [enid, activeChapter, dims, debouncedLayout, toast],
  );

  // 章节或排版参数变化时重置并只拉首批 index=0（绝不自动连拉多批）
  useEffect(() => {
    if (loadingInfo || !dims || !activeChapter) return;
    const token = ++sessionTokenRef.current;
    inFlightRef.current = false;
    loadedIndicesRef.current = new Set();
    setPages([]);
    setPageCursor(0);
    setNextIndex(0);
    setIsEnd(false);
    setError(null);
    stageRef.current?.scrollTo({ top: 0 });
    void fetchChunk(0, token);
  }, [loadingInfo, dims, activeChapter?.chapterId, debouncedLayout, fetchChunk]);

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

  const selectChapter = (idx: number) => {
    if (idx < 0 || idx >= chapters.length || idx === chapterIdx) return;
    lastActivityRef.current = Date.now();
    setChapterIdx(idx);
  };

  // 左右翻页动作（克制预取：仅当走到已加载最后一页且未完章时请求下一批）
  const turnPage = useCallback(
    async (delta: 1 | -1) => {
      lastActivityRef.current = Date.now();
      const target = pageCursor + delta;
      if (target < 0) {
        if (chapterIdx > 0) selectChapter(chapterIdx - 1);
        return;
      }
      if (target < pages.length) {
        setPageCursor(target);
        // 仅在抵达已加载最后一页且本章未完时预取下一批
        if (delta > 0 && target >= pages.length - 1 && !isEnd && nextIndex > 0) {
          void fetchChunk(nextIndex, sessionTokenRef.current);
        }
        return;
      }
      if (!isEnd && nextIndex > 0) {
        const ok = await fetchChunk(nextIndex, sessionTokenRef.current);
        if (ok) setPageCursor(target);
      } else if (isEnd && chapterIdx < chapters.length - 1) {
        selectChapter(chapterIdx + 1);
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [pageCursor, pages.length, isEnd, nextIndex, chapterIdx, chapters.length, fetchChunk],
  );

  // 左右方向键翻页（page 模式下）
  useEffect(() => {
    if (prefs.pageMode !== "page") return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "ArrowRight") {
        e.preventDefault();
        void turnPage(1);
      } else if (e.key === "ArrowLeft") {
        e.preventDefault();
        void turnPage(-1);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [prefs.pageMode, turnPage]);

  const currentPage = useMemo(() => pages[pageCursor] || null, [pages, pageCursor]);

  return (
    <div className="dd-ebook-reader" data-testid="ebook-reader">
      {/* 48px 顶栏 */}
      <header className="sip-topbar wails-drag">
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
            onClick={() => setTocOpen((v) => !v)}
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
                    onClick={() => setPrefs(DEFAULT_PREFS)}
                  >
                    恢复默认
                  </button>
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
        </div>
      </header>

      <div className="dd-ebook-workspace">
        {/* 左侧章节目录 */}
        {tocOpen ? (
          <aside className="dd-ebook-toc" data-testid="ebook-toc">
            <div className="dd-ebook-toc-head">章节目录（{chapters.length}）</div>
            <div className="dd-ebook-toc-list">
              {loadingInfo ? (
                <div style={{ padding: 12, fontSize: 12, color: "var(--muted)" }}>正在加载目录…</div>
              ) : (
                chapters.map((ch, idx) => (
                  <button
                    key={ch.chapterId}
                    type="button"
                    className={`dd-ebook-toc-btn ${idx === chapterIdx ? "is-active" : ""}`}
                    title={ch.title}
                    onClick={() => selectChapter(idx)}
                  >
                    {ch.title || `第 ${idx + 1} 章`}
                  </button>
                ))
              )}
            </div>
          </aside>
        ) : null}

        {/* 主 SVG 阅读舞台 */}
        <div
          ref={stageRef}
          className="dd-ebook-stage"
          onScroll={(e) => {
            lastActivityRef.current = Date.now();
            if (prefs.pageMode !== "scroll" || loadingPages || isEnd || error || nextIndex <= 0) {
              return;
            }
            const el = e.currentTarget;
            const remaining = el.scrollHeight - el.scrollTop - el.clientHeight;
            // 用户主动滚至距底部 320px 内才拉取下一批（克制预取）
            if (el.scrollTop > 20 && remaining < 320) {
              void fetchChunk(nextIndex, sessionTokenRef.current);
            }
          }}
        >
          <div className="dd-ebook-column">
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
      </div>
    </div>
  );
}

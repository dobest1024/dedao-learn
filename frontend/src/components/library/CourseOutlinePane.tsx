import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  ArrowLeft,
  ArrowUpDown,
  Check,
  ChevronDown,
  ChevronRight,
  Download,
  FileCheck,
  Highlighter,
  Map as MapIcon,
  RefreshCw,
  Search,
  Video,
  X,
} from "lucide-react";
import {
  api,
  fmtDuration,
  type Chapter,
  type CourseDetail,
  type CoursePrefetchStatus,
  type Lesson,
} from "../../api/client";
import { resolveContentBackTarget, useAppStore } from "../../stores/app";
import { EmptyState, Spinner } from "../common";
import { CourseMapModal, type CourseMapLessonMeta } from "../hub/CourseMapModal";
import { useReaderBridge } from "../reader/bridge";

export const COURSE_PREFETCH_POLL_MS = 2500;

export interface CourseOutlinePaneProps {
  courseEnid: string;
  activeLessonEnid?: string;
  width: number;
  /** 阅读页收起目录：保持挂载继续加载课程元信息，仅隐藏 */
  collapsed?: boolean;
  overlay?: boolean;
  onSelected?: () => void;
  onLoaded?: (detail: CourseDetail) => void;
}

/**
 * 三栏工作台中栏（表面 --list）：章节折叠树 + 单讲列表。
 * 显示时长、已读圆点/状态、划线数、已离线标记，支持正倒序切换与本课搜索。
 */
export function CourseOutlinePane({
  courseEnid,
  activeLessonEnid,
  width,
  collapsed = false,
  overlay,
  onSelected,
  onLoaded,
}: CourseOutlinePaneProps) {
  const route = useAppStore((s) => s.route);
  const activeCourseKind = useAppStore((s) => s.activeCourseKind);
  const navigate = useAppStore((s) => s.navigate);
  const highlightVersion = useAppStore((s) => s.highlightVersion);
  const toast = useAppStore((s) => s.toast);

  const courseKind = route.productKind || activeCourseKind || undefined;
  const fromCatalog = Boolean(route.fromCatalog);

  const [detail, setDetail] = useState<CourseDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [prefetchStatus, setPrefetchStatus] = useState<CoursePrefetchStatus | null>(null);
  const [prefetchBusy, setPrefetchBusy] = useState(false);

  const bridgeDetail = useReaderBridge((s) => s.detail);

  const [query, setQuery] = useState("");
  const [descending, setDescending] = useState(false);
  const [unreadOnly, setUnreadOnly] = useState(false);
  const [collapsedIds, setCollapsedIds] = useState<Record<string, boolean>>({});
  const [mapOpen, setMapOpen] = useState(false);

  const lessonLookup = useMemo<Record<string, CourseMapLessonMeta>>(() => {
    const map: Record<string, CourseMapLessonMeta> = {};
    if (detail) {
      for (const ch of detail.chapters) {
        for (const l of ch.lessons) {
          map[l.enid] = {
            title: l.title,
            orderNum: l.orderNum,
            duration: l.duration,
            isRead: l.isRead,
          };
        }
      }
    }
    return map;
  }, [detail]);

  const requestSeq = useRef(0);
  const account = useAppStore((s) => s.user?.uidHazy);
  const load = useCallback(
    async (refresh = false) => {
      if (!courseEnid) return;
      const seq = ++requestSeq.current;
      if (refresh) setRefreshing(true);
      else setLoading(true);
      try {
        const res = await api.course(courseEnid, refresh, courseKind);
        if (seq !== requestSeq.current) return;
        setDetail(res);
        onLoaded?.(res);
        if (refresh) {
          toast("已刷新课程目录", "success");
        } else if (res.catalogAutoRefreshed && (res.newLessonCount ?? 0) > 0) {
          toast(`目录已自动更新，新增 ${res.newLessonCount} 讲`, "success");
        }
      } catch (e) {
        if (seq !== requestSeq.current) return;
        toast((e as Error).message || "加载课程目录失败", "error");
      } finally {
        if (seq === requestSeq.current) {
          setLoading(false);
          setRefreshing(false);
        }
      }
    },
    [courseEnid, courseKind, onLoaded, toast],
  );

  useLayoutEffect(() => {
    setDetail(null);
    setQuery("");
    setCollapsedIds({});
    setPrefetchStatus(null);
    setPrefetchBusy(false);
    void load(false);
    return () => { requestSeq.current++; };
  }, [courseEnid, load, account]);

  // 目录加载就绪后，轻量查询本课在本地 SQLite 的文稿缓存状态
  useEffect(() => {
    if (!courseEnid || !detail || detail.product.enid !== courseEnid) return;
    let cancelled = false;
    api
      .coursePrefetchStatus(courseEnid)
      .then((st) => {
        if (!cancelled) setPrefetchStatus(st);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [courseEnid, detail]);

  // 划线更新后静默刷新单讲划线计数
  useEffect(() => {
    if (highlightVersion > 0 && courseEnid && detail?.product.enid === courseEnid) {
      const seq = requestSeq.current;
      let active = true;
      api
        .course(courseEnid, false, courseKind)
        .then((res) => {
          if (!active || seq !== requestSeq.current) return;
          setDetail(res);
          onLoaded?.(res);
        })
        .catch(() => {});
      return () => { active = false; };
    }
  }, [highlightVersion, courseEnid, courseKind, onLoaded]);

  const toggleChapter = (id: string) => {
    setCollapsedIds((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  const processedChapters = useMemo<Chapter[]>(() => {
    if (!detail) return [];
    const kw = query.trim().toLowerCase();
    const list = detail.chapters
      .map((ch) => {
        let lessons = ch.lessons.filter((l) => {
          if (unreadOnly && l.isRead) return false;
          if (kw && !`${l.title} ${l.summary}`.toLowerCase().includes(kw)) return false;
          return true;
        });
        if (descending) lessons = [...lessons].reverse();
        return { ...ch, lessons };
      })
      .filter((ch) => ch.lessons.length > 0);
    return descending ? [...list].reverse() : list;
  }, [detail, query, unreadOnly, descending]);

  const totalLessons = useMemo(
    () => (detail ? detail.chapters.reduce((acc, ch) => acc + ch.lessons.length, 0) : 0),
    [detail],
  );

  const doneLessonEnidSet = useMemo(() => {
    const s = new Set<string>();
    if (detail) {
      for (const ch of detail.chapters) {
        for (const l of ch.lessons) {
          if (l.contentCached) s.add(l.enid);
        }
      }
    }
    if (prefetchStatus && prefetchStatus.enid === courseEnid && Array.isArray(prefetchStatus.doneLessonEnids)) {
      for (const id of prefetchStatus.doneLessonEnids) {
        if (id) s.add(id);
      }
    }
    if (bridgeDetail && bridgeDetail.productEnid === courseEnid && !bridgeDetail.isSummaryFallback) {
      s.add(bridgeDetail.lesson.enid);
    }
    return s;
  }, [detail, prefetchStatus, courseEnid, bridgeDetail]);

  const effectiveTotalLessons = Math.max(totalLessons, prefetchStatus?.totalLessons ?? 0);
  const cachedLessonCount =
    effectiveTotalLessons > 0
      ? Math.min(effectiveTotalLessons, Math.max(prefetchStatus?.cachedLessons ?? 0, doneLessonEnidSet.size))
      : 0;
  const isAllCourseCached =
    !prefetchStatus?.catalogStale &&
    effectiveTotalLessons > 0 &&
    (prefetchStatus?.status === "done" || cachedLessonCount >= effectiveTotalLessons);
  const isCoursePrefetchRunning = !isAllCourseCached && prefetchStatus?.status === "running";
  const isCoursePrefetchPaused = !isAllCourseCached && prefetchStatus?.status === "paused";

  // 后台缓存全课运行中时每 2.5s 轮询进度，完成后自动静止
  useEffect(() => {
    if (!courseEnid || !isCoursePrefetchRunning) return;
    let cancelled = false;
    const timer = window.setInterval(() => {
      void api
        .coursePrefetchStatus(courseEnid)
        .then((st) => {
          if (!cancelled) setPrefetchStatus(st);
        })
        .catch(() => {});
    }, COURSE_PREFETCH_POLL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [courseEnid, isCoursePrefetchRunning]);

  const handleToggleCoursePrefetch = async () => {
    if (!courseEnid || prefetchBusy || isAllCourseCached) return;
    const seq = requestSeq.current;
    let shouldReload = false;
    setPrefetchBusy(true);
    try {
      if (isCoursePrefetchRunning) {
        await api.stopCoursePrefetch(courseEnid);
        if (seq !== requestSeq.current) return;
        setPrefetchStatus((prev) =>
          prev
            ? { ...prev, status: "paused" }
            : {
                enid: courseEnid,
                status: "paused",
                cachedLessons: cachedLessonCount,
                totalLessons: effectiveTotalLessons,
                doneLessonEnids: [...doneLessonEnidSet],
              },
        );
      } else {
        const st = await api.startCoursePrefetch(courseEnid);
        if (seq !== requestSeq.current) return;
        setPrefetchStatus(st);
        if (st.totalLessons !== totalLessons || prefetchStatus?.catalogStale) shouldReload = true;
      }
    } catch (e) {
      if (seq === requestSeq.current) toast((e as Error).message || "课程文稿缓存失败", "error");
    } finally {
      if (seq === requestSeq.current) setPrefetchBusy(false);
    }
    if (shouldReload) void load(false);
  };

  const backTarget = resolveContentBackTarget({
    fromCatalog,
    inLibrary: detail ? Boolean(detail.product.inLibrary) : null,
    category: detail?.product.category ?? null,
    kind: detail?.product.kind || courseKind || null,
  });

  const openLesson = (l: Lesson) => {
    onSelected?.();
    navigate({
      view: "lesson",
      kind: l.kind,
      enid: l.enid,
      productEnid: courseEnid,
      productKind: detail?.product.kind || courseKind,
      fromCatalog,
    });
  };

  return (
    <section
      data-testid="course-outline-pane"
      aria-hidden={collapsed || undefined}
      style={{
        width,
        ...(overlay ? { position: "absolute", left: 0, top: 0, zIndex: 31 } as const : {}),
        flexShrink: 0,
        height: "100%",
        background: "var(--list)",
        display: collapsed ? "none" : "flex",
        flexDirection: "column",
        overflow: "hidden",
      }}
    >
      {/* 48px 顶栏 */}
      <div className="sip-topbar wails-drag" style={{ padding: "0 10px" }}>
        <div style={{ display: "flex", alignItems: "center", gap: 4, minWidth: 0, flex: 1 }}>
          <button
            type="button"
            data-testid={backTarget.route.view === "catalog" ? "outline-back-catalog-btn" : "outline-back-library-btn"}
            title={backTarget.label}
            aria-label={backTarget.label}
            onClick={() => navigate(backTarget.route)}
            className="sip-btn sip-btn--ghost sip-btn--icon"
          >
            <ArrowLeft size={14.5} />
          </button>
          <button
            type="button"
            title="查看课程简介"
            onClick={() => navigate({ view: "course", enid: courseEnid })}
            style={{
              fontSize: 13,
              fontWeight: 600,
              color: "var(--ink)",
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
              textAlign: "left",
              minWidth: 0,
              flex: 1,
              padding: "4px 4px",
              borderRadius: 5,
            }}
          >
            {detail?.product.title || "课程目录"}
          </button>
        </div>
        <button
          type="button"
          title="大课导航图"
          data-testid="outline-course-map-btn"
          onClick={() => setMapOpen(true)}
          className="sip-btn sip-btn--ghost sip-btn--sm"
          style={{ padding: "0 7px", gap: 4 }}
        >
          <MapIcon size={13} />
          <span>地图</span>
        </button>
        <button
          type="button"
          title="刷新目录"
          data-testid="outline-refresh-btn"
          disabled={refreshing}
          onClick={() => void load(true)}
          className="sip-btn sip-btn--ghost sip-btn--icon"
        >
          <RefreshCw size={13.5} style={refreshing ? { animation: "sip-spin 760ms linear infinite" } : undefined} />
        </button>
      </div>

      <CourseMapModal
        open={mapOpen}
        onClose={() => setMapOpen(false)}
        courseEnid={courseEnid}
        courseTitle={detail?.product.title || "课程"}
        lessonLookup={lessonLookup}
        onGenerate={(enid, goal, refresh) => api.courseMap(enid, { goal, refresh })}
        onJumpLesson={(lessonEnid) => {
          const found = detail?.chapters.flatMap((c) => c.lessons).find((l) => l.enid === lessonEnid);
          navigate({
            view: "lesson",
            kind: found?.kind || (courseKind === "odobGroup" ? "odob" : "course"),
            enid: lessonEnid,
            productEnid: courseEnid,
            productKind: detail?.product.kind || courseKind,
            fromCatalog,
          });
        }}
      />

      {/* 本课搜索 + 正倒序 + 未读筛选 */}
      <div
        style={{
          padding: "8px 10px",
          borderBottom: "1px solid var(--border)",
          display: "flex",
          alignItems: "center",
          gap: 6,
          flexShrink: 0,
        }}
      >
        <div style={{ position: "relative", flex: 1, display: "flex", alignItems: "center" }}>
          <Search size={12.5} style={{ position: "absolute", left: 8, color: "var(--muted)", pointerEvents: "none" }} />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={`搜索本课（共 ${totalLessons} 讲）`}
            className="sip-input"
            style={{ width: "100%", height: 27, paddingLeft: 26, paddingRight: query ? 22 : 8, fontSize: 12 }}
          />
          {query && (
            <button
              type="button"
              aria-label="清空"
              onClick={() => setQuery("")}
              style={{ position: "absolute", right: 6, color: "var(--muted)", display: "inline-flex" }}
            >
              <X size={12} />
            </button>
          )}
        </div>

        <button
          type="button"
          title={descending ? "当前倒序，点击切为正序" : "当前正序，点击切为倒序"}
          data-testid="outline-sort-btn"
          onClick={() => setDescending((v) => !v)}
          className={`sip-btn sip-btn--ghost sip-btn--icon ${descending ? "is-active" : ""}`}
          style={{ width: 27, height: 27 }}
        >
          <ArrowUpDown size={13} />
        </button>

        <button
          type="button"
          title="仅看未读"
          onClick={() => setUnreadOnly((v) => !v)}
          className={`sip-btn sip-btn--ghost sip-btn--sm ${unreadOnly ? "is-active" : ""}`}
          style={{ height: 27, padding: "0 7px", fontSize: 11.5 }}
        >
          未读
        </button>
      </div>

      {/* 课程文稿本地 SQLite 缓存微栏与「缓存全课」胶囊 */}
      {!loading && effectiveTotalLessons > 0 && (
        <div
          data-testid="course-prefetch-bar"
          style={{
            padding: "6px 10px",
            borderBottom: "1px solid var(--border)",
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 8,
            flexShrink: 0,
            fontSize: 11.5,
            color: "var(--muted)",
          }}
        >
          <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
            已存 {cachedLessonCount}/{effectiveTotalLessons} 讲文稿{prefetchStatus?.catalogStale ? " · 目录待核对" : ""}
          </span>
          <button
            type="button"
            data-testid="course-prefetch-btn"
            disabled={isAllCourseCached || prefetchBusy}
            title={
              isAllCourseCached
                ? "全课文稿已保存至本地 SQLite，支持零请求秒开与全文搜索"
                : isCoursePrefetchRunning
                  ? "点击暂停后台缓存"
                  : isCoursePrefetchPaused
                    ? prefetchStatus?.error || "点击继续缓存剩余单讲文稿"
                    : "后台静默将全课文稿保存至本地 SQLite"
            }
            onClick={() => void handleToggleCoursePrefetch()}
            style={{
              height: 24,
              padding: "0 9px",
              borderRadius: 999,
              fontSize: 11,
              fontWeight: 500,
              display: "inline-flex",
              alignItems: "center",
              gap: 5,
              flexShrink: 0,
              background: isAllCourseCached
                ? "color-mix(in srgb, var(--accent-dot) 10%, var(--paper))"
                : "var(--paper)",
              color: isAllCourseCached || isCoursePrefetchRunning ? "var(--accent)" : "var(--ink)",
              border: isAllCourseCached || isCoursePrefetchRunning
                ? "1px solid color-mix(in srgb, var(--accent-dot) 36%, var(--border))"
                : "1px solid var(--border)",
              cursor: isAllCourseCached ? "default" : "pointer",
            }}
          >
            {isCoursePrefetchRunning && (
              <span
                aria-hidden="true"
                style={{
                  width: 6,
                  height: 6,
                  borderRadius: "50%",
                  background: "var(--accent-dot)",
                  display: "inline-block",
                }}
              />
            )}
            <span>
              {isAllCourseCached
                ? "全课已存 ✓"
                : isCoursePrefetchRunning
                  ? `缓存中 ${cachedLessonCount}/${effectiveTotalLessons} 讲`
                  : isCoursePrefetchPaused
                    ? `继续缓存 ${cachedLessonCount}/${effectiveTotalLessons} 讲`
                    : "缓存全课"}
            </span>
          </button>
        </div>
      )}

      {/* 章节与单讲列表 */}
      <div style={{ flex: 1, minHeight: 0, overflowY: "auto", padding: "6px 8px 20px" }}>
        {loading ? (
          <div style={{ padding: "36px 0", display: "flex", justifyContent: "center" }}>
            <Spinner label="加载目录…" />
          </div>
        ) : processedChapters.length === 0 ? (
          <EmptyState
            compact
            title="没有匹配的单讲"
            description={query || unreadOnly ? "可清空搜索词或取消「未读」筛选。" : "该课程暂无已发布单讲。"}
          />
        ) : (
          <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
            {processedChapters.map((ch, chIdx) => {
              const hasHeader = Boolean(ch.title) || processedChapters.length > 1;
              const chKey = ch.id || `ch_${chIdx}`;
              const isCollapsed = !query && Boolean(collapsedIds[chKey]);
              const readCount = ch.lessons.filter((l) => l.isRead).length;

              return (
                <div key={chKey} style={{ flexShrink: 0 }}>
                  {hasHeader && (
                    <button
                      type="button"
                      onClick={() => toggleChapter(chKey)}
                      style={{
                        width: "100%",
                        flexShrink: 0,
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "space-between",
                        gap: 6,
                        padding: "6px 6px",
                        borderRadius: 6,
                        color: "var(--muted)",
                        fontSize: 12,
                        fontWeight: 600,
                        textAlign: "left",
                      }}
                    >
                      <span style={{ display: "flex", alignItems: "center", gap: 4, minWidth: 0 }}>
                        {isCollapsed ? <ChevronRight size={13} /> : <ChevronDown size={13} />}
                        <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                          {ch.title || `章节 ${chIdx + 1}`}
                        </span>
                      </span>
                      <span style={{ fontSize: 11, fontWeight: 400, flexShrink: 0 }}>
                        {readCount}/{ch.lessons.length}
                      </span>
                    </button>
                  )}

                  {!isCollapsed && (
                    <div style={{ display: "flex", flexDirection: "column", gap: 2, marginTop: hasHeader ? 2 : 0 }}>
                      {ch.lessons.map((lesson) => {
                        const active = activeLessonEnid === lesson.enid;
                        return (
                          <button
                            key={lesson.enid}
                            type="button"
                            data-testid={`lesson-item-${lesson.enid}`}
                            onClick={() => openLesson(lesson)}
                            style={{
                              width: "100%",
                              flexShrink: 0,
                              display: "flex",
                              flexDirection: "column",
                              gap: 4,
                              padding: "8px 10px",
                              borderRadius: 8,
                              textAlign: "left",
                              background: active ? "var(--paper)" : "transparent",
                              border: `1px solid ${active ? "var(--border)" : "transparent"}`,
                              color: "var(--ink)",
                            }}
                          >
                            <div style={{ display: "flex", alignItems: "flex-start", gap: 7 }}>
                              {/* 未读主题色圆点 / 已读勾（严禁左竖线装饰） */}
                              <span
                                style={{
                                  width: 14,
                                  height: 18,
                                  display: "inline-flex",
                                  alignItems: "center",
                                  justifyContent: "center",
                                  flexShrink: 0,
                                }}
                              >
                                {lesson.isRead ? (
                                  <Check size={12} style={{ color: "var(--muted)", opacity: 0.7 }} />
                                ) : (
                                  <span
                                    style={{
                                      width: 6,
                                      height: 6,
                                      borderRadius: "50%",
                                      background: "var(--accent-dot)",
                                      display: "inline-block",
                                    }}
                                  />
                                )}
                              </span>

                              <span
                                style={{
                                  fontSize: 13,
                                  fontWeight: active ? 600 : lesson.isRead ? 400 : 500,
                                  color: lesson.isRead && !active ? "var(--muted)" : "var(--ink)",
                                  lineHeight: 1.42,
                                  display: "-webkit-box",
                                  WebkitLineClamp: 2,
                                  WebkitBoxOrient: "vertical",
                                  overflow: "hidden",
                                  flex: 1,
                                }}
                              >
                                {lesson.title}
                              </span>
                            </div>

                            {/* 元信息行：试读（仅未购）、时长、文稿已存小图标、续听、划线数、已离线、视频（已读由左侧勾选表示） */}
                            <div
                              style={{
                                paddingLeft: 21,
                                display: "flex",
                                alignItems: "center",
                                flexWrap: "wrap",
                                gap: 8,
                                fontSize: 11,
                                color: "var(--muted)",
                              }}
                            >
                              {lesson.isFreeTry && !detail?.product.inLibrary && (
                                <span
                                  style={{
                                    padding: "0 5px",
                                    borderRadius: 4,
                                    fontSize: 10.5,
                                    fontWeight: 600,
                                    color: "var(--accent)",
                                    background: "color-mix(in srgb, var(--accent-dot) 12%, var(--paper))",
                                    border: "1px solid color-mix(in srgb, var(--accent-dot) 32%, var(--border))",
                                  }}
                                >
                                  试读
                                </span>
                              )}
                              {lesson.duration > 0 && <span>{fmtDuration(lesson.duration)}</span>}
                              {(lesson.contentCached || doneLessonEnidSet.has(lesson.enid)) && (
                                <span
                                  data-testid={`lesson-cached-${lesson.enid}`}
                                  title="文稿已存本地"
                                  aria-label="文稿已存本地"
                                  style={{ display: "inline-flex", alignItems: "center", opacity: 0.45 }}
                                >
                                  <FileCheck size={10} />
                                </span>
                              )}
                              {lesson.listenPosition > 0 && !lesson.isRead && (
                                <span style={{ color: "var(--accent)" }}>
                                  续听 {fmtDuration(lesson.listenPosition)}
                                </span>
                              )}
                              {lesson.highlightCount > 0 && (
                                <span style={{ display: "inline-flex", alignItems: "center", gap: 2, color: "var(--accent)" }}>
                                  <Highlighter size={10.5} />
                                  {lesson.highlightCount}
                                </span>
                              )}
                              {lesson.audioCached && (
                                <span style={{ display: "inline-flex", alignItems: "center", gap: 2 }}>
                                  <Download size={10.5} />
                                  已离线
                                </span>
                              )}
                              {lesson.hasVideo && (
                                <span style={{ display: "inline-flex", alignItems: "center", gap: 2 }}>
                                  <Video size={10.5} />
                                  视频
                                </span>
                              )}
                            </div>
                          </button>
                        );
                      })}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </section>
  );
}

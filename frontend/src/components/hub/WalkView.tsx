import { useLearningSession } from "../../stores/learningSession";
import { ReadingTools } from "../common/ReadingTools";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  ArrowLeft,
  ArrowRight,
  Brain,
  CheckCircle2,
  Copy,
  ExternalLink,
  Eye,
  Headphones,
  Image as ImageIcon,
  Pause,
  Play,
  RefreshCw,
  Shuffle,
  SkipBack,
  SkipForward,
} from "lucide-react";
import {
  api,
  fmtDuration,
  type Highlight,
  type LessonKind,
  type ReviewCard,
  type ReviewDueResp,
  type WalkFilter,
  type WalkItem,
} from "../../api/client";
import { useAppStore } from "../../stores/app";
import { usePlayerStore } from "../../stores/player";
import { resolveReaderFontFamily } from "../../theme/tokens";
import { Button, Dialog, EmptyState, Spinner } from "../common";

type WalkMode = "fsrs" | "random" | "radio";

const FILTERS: { id: WalkFilter; label: string }[] = [
  { id: "all", label: "全部" },
  { id: "highlight", label: "我的划线" },
  { id: "note", label: "我的笔记" },
  { id: "elite", label: "课程划重点" },
];

const FSRS_RATINGS: { value: 1 | 2 | 3 | 4; label: string; key: "1" | "2" | "3" | "4" }[] = [
  { value: 1, label: "忘了", key: "1" },
  { value: 2, label: "模糊", key: "2" },
  { value: 3, label: "记住", key: "3" },
  { value: 4, label: "掌握", key: "4" },
];

function formatIntervalDays(days?: number): string {
  if (typeof days !== "number" || Number.isNaN(days)) return "";
  if (days < 1 / 24) {
    const mins = Math.max(1, Math.round(days * 24 * 60));
    return `${mins} 分钟后`;
  }
  if (days < 1) {
    const hrs = Math.max(1, Math.round(days * 24));
    return `${hrs} 小时后`;
  }
  const d = Math.round(days * 10) / 10;
  return `${d} 天后`;
}

/**
 * 复习与漫步工作台：
 * 顶栏三段切换：今日复习 (FSRS) | 随机漫步 | 金句电台。
 */
export function WalkView() {
  const navigate = useAppStore((s) => s.navigate);
  const route = useAppStore((s) => s.route);
  const settings = useAppStore((s) => s.settings);
  const openPoster = useAppStore((s) => s.openPoster);
  const commandOpen = useAppStore((s) => s.commandOpen);
  const posterDraft = useAppStore((s) => s.posterDraft);
  const toast = useAppStore((s) => s.toast);

  const playerLesson = usePlayerStore((s) => s.lesson);
  const playerPlaying = usePlayerStore((s) => s.playing);
  const loadPlayerLesson = usePlayerStore((s) => s.loadLesson);
  const togglePlayer = usePlayerStore((s) => s.toggle);

  const mode: WalkMode = route.tab === "random" || route.tab === "radio" ? route.tab : "fsrs";
  const setMode = (tab: WalkMode) => useAppStore.setState({ route: { ...route, tab } });


  // ─── FSRS 今日复习状态 ───
  const [dueData, setDueData] = useState<ReviewDueResp | null>(null);
  const [fsrsLoading, setFsrsLoading] = useState(true);
  const [flipped, setFlipped] = useState(false);
  const [ratingBusy, setRatingBusy] = useState(false);

  const loadFsrs = useCallback(async () => {
    setFsrsLoading(true);
    try {
      const res = await api.reviewDue(30);
      setDueData(res);
      setFlipped(false);
    } catch (e) {
      toast((e as Error).message || "加载今日复习队列失败", "error");
    } finally {
      setFsrsLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    if (mode === "fsrs") {
      void loadFsrs();
    }
  }, [mode, loadFsrs]);

  const activeCard: ReviewCard | null = dueData?.cards?.[0] ?? null;

  const handleRate = async (rating: 1 | 2 | 3 | 4) => {
    if (!activeCard || ratingBusy) return;
    setRatingBusy(true);
    try {
      await api.rateReviewCard(activeCard.id, rating);
      if (dueData?.cards.length === 1) {
        setDueData(null);
        await loadFsrs();
        return;
      }
      setDueData((prev) => {
        if (!prev) return prev;
        const rest = prev.cards.slice(1);
        return {
          ...prev,
          dueCount: Math.max(0, prev.dueCount - 1),
          reviewedToday: prev.reviewedToday + 1,
          cards: rest,
        };
      });
      setFlipped(false);
    } catch (e) {
      toast((e as Error).message || "提交复习评分失败", "error");
    } finally {
      setRatingBusy(false);
    }
  };

  // ─── 随机漫步状态 ───
  const { walk } = useLearningSession();
  const [filter, setFilter] = useState<WalkFilter>(walk.filter);
  const [history, setHistory] = useState<WalkItem[]>(walk.history);
  const [cursor, setCursor] = useState(walk.cursor);
  useEffect(() => {
    walk.filter = filter;
    walk.cursor = cursor;
    walk.history = history;
  }, [walk, filter, cursor, history]);
  const [loading, setLoading] = useState(walk.history.length === 0);

  const current: WalkItem | null = cursor >= 0 && cursor < history.length ? history[cursor] : null;

  const previousFilter = React.useRef(filter);
  const [actionDraft, setActionDraft] = useState<string | null>(null);
  const walkRequest = React.useRef(0);
  const drawNext = useCallback(
    async (targetFilter: WalkFilter, resetHistory = false) => {
      const request = ++walkRequest.current;
      setLoading(true);
      if (resetHistory) {
        setHistory([]);
        setCursor(-1);
        setTopics([]);
      }
      try {
        const item = await api.walk(targetFilter);
        if (request !== walkRequest.current) return;
        if (!item) {
          if (resetHistory) {
            setHistory([]);
            setCursor(-1);
          }
          return;
        }
        if (resetHistory) {
          setHistory([item]);
          setCursor(0);
        } else {
          const nextIdx = cursor + 1;
          setHistory((prev) => [...prev.slice(0, nextIdx), item]);
          setCursor(nextIdx);
        }
      } catch (e) {
        if (request === walkRequest.current) toast((e as Error).message || "抽取漫步内容失败", "error");
      } finally {
        if (request === walkRequest.current) setLoading(false);
      }
    },
    [cursor, toast],
  );

  useEffect(() => {
    if (mode === "random" && (previousFilter.current !== filter || !history.length)) {
      previousFilter.current = filter;
      void drawNext(filter, true);
    }
    return () => {
      walkRequest.current++;
      setLoading(false);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mode, filter]);

  const handleNext = useCallback(() => {
    if (loading) return;
    setTopics([]);
    if (cursor + 1 < history.length) {
      setCursor((c) => c + 1);
    } else {
      void drawNext(filter, false);
    }
  }, [loading, cursor, history.length, drawNext, filter]);

  const handlePrev = useCallback(() => {
    if (cursor > 0) {
      setTopics([]);
      setCursor((c) => c - 1);
    }
  }, [cursor]);

  useEffect(() => {
    if (mode !== "random") return;
    const onKey = (e: KeyboardEvent) => {
      if (commandOpen || posterDraft || e.altKey || e.metaKey || e.ctrlKey ||
        document.querySelector('[aria-modal="true"]')) return;
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (tag === "INPUT" || tag === "SELECT" || tag === "TEXTAREA" || (e.target as HTMLElement | null)?.isContentEditable) return;
      if (e.code === "Space" && !e.metaKey && !e.ctrlKey && !e.altKey) {
        e.preventDefault();
        handleNext();
      } else if (e.key === "ArrowLeft" && cursor > 0) {
        e.preventDefault();
        handlePrev();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mode, commandOpen, posterDraft, handleNext, handlePrev, cursor]);

  const resolved = (() => {
    if (!current) return null;
    if (current.kind === "highlight" && current.highlight) {
      const h = current.highlight;
      return {
        badge: h.note ? "我的划线 · 含想法" : "我的划线",
        text: h.text,
        note: h.note,
        productEnid: h.productEnid,
        productTitle: h.productTitle,
        lessonEnid: h.lessonEnid,
        lessonKind: h.lessonKind,
        lessonTitle: h.lessonTitle,
        author: h.author,
        blockIndex: h.blockIndex,
        highlightId: h.id,
      };
    }
    if (current.kind === "elite" && current.elite) {
      const el = current.elite;
      return {
        badge: "课程划重点",
        text: el.text,
        note: "",
        productEnid: el.productEnid,
        productTitle: el.productTitle,
        lessonEnid: el.lessonEnid,
        lessonKind: el.lessonKind,
        lessonTitle: el.lessonTitle,
        author: el.author,
        blockIndex: undefined,
        highlightId: undefined,
      };
    }
    return null;
  })();

  const [saving, setSaving] = useState(false);
  const [topics, setTopics] = useState<{ id: string; title: string }[]>([]);
  async function keep(mode: "action" | "review" | "topics" | "topic", id = "") {
    if (!resolved || saving) return;
    const { productEnid, productTitle, lessonKind, lessonEnid, lessonTitle, text, note, highlightId } =
      resolved;
    const source = { productEnid, productTitle, lessonKind, lessonEnid, lessonTitle };
    setSaving(true);
    try {
      if (mode === "topics") {
        const list = (await api.topics()).topics;
        setTopics(list);
        if (!list.length) toast("请先在专题研究中新建专题", "info");
        return;
      }
      if (mode === "topic") {
        await api.addTopicSources(id, [
          {
            productEnid,
            lessonKind,
            lessonEnid,
            sourceKind: "note",
            author: resolved.author,
            title: lessonTitle,
            snippet: [text, note].filter(Boolean).join("\n"),
          },
        ]);
        setTopics([]);
      } else if (mode === "review") {
        if (highlightId) {
          toast("这条划线已自动加入间隔复习", "info");
          return;
        }
        await api.createReviewCard({
          ...source,
          sourceId: ["walk", lessonKind, lessonEnid, text].join(":"),
          sourceType: "manual",
          front: "回忆《" + lessonTitle + "》中的重点",
          back: text,
        });
      } else {
        const action = actionDraft?.trim();
        if (!action) return;
        await api.createAction({ ...source, highlightId, text: action });
        setActionDraft(null);
      }
      toast("已保存", "success");
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setSaving(false);
    }
  }

  // ─── 金句电台状态 ───
  const [radioItems, setRadioItems] = useState<Highlight[]>([]);
  const [radioLoading, setRadioLoading] = useState(false);
  const [radioIdx, setRadioIdx] = useState(0);

  const loadRadio = useCallback(async () => {
    setRadioLoading(true);
    try {
      const res = await api.highlights({ limit: 120 });
      const list = (res.list || []).filter(
        (h) => h.lessonKind !== "ebook" && !h.lessonEnid.startsWith("ebook:"),
      );
      setRadioItems(list);
      setRadioIdx(0);
    } catch (e) {
      toast((e as Error).message || "加载金句电台失败", "error");
    } finally {
      setRadioLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    if (mode === "radio") {
      void loadRadio();
    }
  }, [mode, loadRadio]);

  const radioCurrent = radioItems[radioIdx] ?? null;

  const playRadioHighlight = useCallback(
    (h: Highlight) => {
      const kind: LessonKind = h.lessonKind === "odob" ? "odob" : "course";
      const startAt = Math.max(0, (h.audioTime > 0 ? h.audioTime : 0) - 2);
      loadPlayerLesson(
        {
          enid: h.lessonEnid,
          kind,
          title: h.lessonTitle || "原讲音频",
          productEnid: h.productEnid,
          productTitle: h.productTitle,
          author: h.author,
          src: api.lessonMediaUrl(kind, h.lessonEnid),
          duration: 0,
          resumePosition: startAt,
        },
        { autoPlay: true, startAt },
      );
    },
    [loadPlayerLesson],
  );

  const handleRadioStep = (delta: -1 | 1) => {
    if (radioItems.length === 0) return;
    const nextIdx = (radioIdx + delta + radioItems.length) % radioItems.length;
    setRadioIdx(nextIdx);
    playRadioHighlight(radioItems[nextIdx]);
  };

  const isCurrentRadioPlaying = Boolean(
    radioCurrent && playerLesson?.enid === radioCurrent.lessonEnid && playerPlaying,
  );

  const handleCopy = async () => {
    if (!resolved) return;
    const formatted = `“${resolved.text}” ——《${resolved.productTitle} · ${resolved.lessonTitle}》${resolved.author ? " " + resolved.author : ""}`;
    try {
      await navigator.clipboard.writeText(formatted);
      toast("已带出处复制到剪贴板", "success");
    } catch {
      toast("复制失败", "error");
    }
  };

  const jumpToLesson = (target: {
    lessonKind?: string;
    lessonEnid: string;
    productEnid: string;
    blockIndex?: number;
    highlightId?: string;
  }) => {
    if (target.lessonKind === "ebook" || target.lessonEnid.startsWith("ebook:")) {
      navigate({
        view: "ebookReader",
        enid: target.productEnid,
        chapterId: target.lessonEnid && !target.lessonEnid.startsWith("ebook:") ? target.lessonEnid : undefined,
        fromWalk: true, highlightId:target.highlightId,
      });
      return;
    }
    navigate({
      view: "lesson",
      kind: target.lessonKind === "odob" ? "odob" : "course",
      enid: target.lessonEnid,
      productEnid: target.productEnid,
      blockIndex:
        typeof target.blockIndex === "number" && target.blockIndex >= 0
          ? target.blockIndex
          : undefined,
      highlightId: target.highlightId,
      fromWalk: true,
    });
  };

  const fsrsDoneLabel = useMemo(() => {
    if (!dueData) return "";
    const total = dueData.reviewedToday + dueData.dueCount;
    return `今日已完成 ${dueData.reviewedToday} / ${total}`;
  }, [dueData]);

  return (
    <div style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "column", background: "var(--paper)" }}>
      <Dialog open={actionDraft!==null} title="转为行动" busy={saving} onClose={()=>setActionDraft(null)} width={420}>
        <textarea data-initial-focus className="sip-input" aria-label="行动内容" rows={4} style={{width:"100%",height:96}} value={actionDraft||""} onChange={e=>setActionDraft(e.target.value)}/>
        <Button variant="primary" disabled={saving || !actionDraft?.trim()} onClick={()=>keep("action")}>加入行动清单</Button>
      </Dialog>
      {/* 48px 顶栏 */}
      <header className="sip-topbar wails-drag">
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <div
            className="wails-no-drag"
            style={{
              display: "inline-flex",
              gap: 3,
              padding: 3,
              borderRadius: 8,
              background: "var(--list)",
              border: "1px solid var(--border)",
            }}
          >
            {(
              [
                { id: "fsrs", label: "今日复习 (FSRS)", icon: <Brain size={13} /> },
                { id: "random", label: "随机漫步", icon: <Shuffle size={13} /> },
                { id: "radio", label: "金句电台", icon: <Headphones size={13} /> },
              ] as const
            ).map((tab) => {
              const active = mode === tab.id;
              return (
                <button
                  key={tab.id}
                  type="button"
                  data-testid={`walk-tab-${tab.id}`}
                  onClick={() => setMode(tab.id)}
                  style={{
                    height: 24,
                    padding: "0 10px",
                    borderRadius: 6,
                    fontSize: 12,
                    fontWeight: active ? 600 : 400,
                    background: active ? "var(--paper)" : "transparent",
                    color: active ? "var(--ink)" : "var(--muted)",
                    display: "inline-flex",
                    alignItems: "center",
                    gap: 5,
                  }}
                >
                  {tab.icon}
                  <span>{tab.label}</span>
                </button>
              );
            })}
          </div>
        </div>

        <div className="wails-no-drag" style={{ display: "flex", alignItems: "center", gap: 8 }}>
          {mode === "fsrs" && dueData && (
            <>
              <span style={{ fontSize: 12, color: "var(--muted)" }} data-testid="fsrs-progress-label">
                {fsrsDoneLabel}
              </span>
              <Button variant="ghost" size="sm" icon={<RefreshCw size={12} />} onClick={() => void loadFsrs()}>
                刷新队列
              </Button>
            </>
          )}

          {mode === "random" && (
            <div
              style={{
                display: "inline-flex",
                gap: 3,
                padding: 3,
                borderRadius: 7,
                background: "var(--list)",
                border: "1px solid var(--border)",
              }}
            >
              {FILTERS.map((f) => {
                const active = filter === f.id;
                return (
                  <button
                    key={f.id}
                    type="button"
                    data-testid={`walk-filter-${f.id}`}
                    onClick={() => setFilter(f.id)}
                    style={{
                      height: 24,
                      padding: "0 10px",
                      borderRadius: 5,
                      fontSize: 12,
                      fontWeight: active ? 600 : 400,
                      background: active ? "var(--paper)" : "transparent",
                      color: active ? "var(--ink)" : "var(--muted)",
                    }}
                  >
                    {f.label}
                  </button>
                );
              })}
            </div>
          )}

          {mode === "radio" && (
            <span style={{ fontSize: 12, color: "var(--muted)" }}>
              共 {radioItems.length} 条可播金句
            </span>
          )}
        </div>
      </header>

      {/* 主舞台 */}
      <div
        style={{
          flex: 1,
          minHeight: 0,
          overflowY: "auto",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          padding: "32px 28px",
        }}
      >
        {/* ─── 模式 1：今日复习 (FSRS) ─── */}
        {mode === "fsrs" &&
          (fsrsLoading && !dueData ? (
            <Spinner label="正在计算今日遗忘曲线复习队列…" />
          ) : !dueData ? (
            <Button onClick={() => void loadFsrs()}>重新加载复习队列</Button>
          ) : !activeCard ? (
            <EmptyState
              icon={<CheckCircle2 size={24} />}
              title={dueData && dueData.reviewedToday > 0 ? "今日复习已全部清空" : "暂无待复习卡片"}
              description={
                dueData && dueData.reviewedToday > 0
                  ? `今天已完成 ${dueData.reviewedToday} 张知识卡复盘，FSRS 算法已自动排好下一次间隔。`
                  : "在阅读时划重点，或在「考考我」费曼检验中点击加入复习，卡片会自动进入这里。"
              }
              action={
                <Button variant="primary" onClick={() => setMode("random")}>
                  切到随机漫步看看
                </Button>
              }
            />
          ) : (
            <article
              data-testid="fsrs-review-card"
              style={{
                width: "100%",
                maxWidth: 640,
                padding: "24px 26px",
                borderRadius: 12,
                border: "1px solid var(--border)",
                background: "var(--list)",
                display: "flex",
                flexDirection: "column",
                gap: 18,
              }}
            >
              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
                <span style={{ fontSize: 12, fontWeight: 600, color: "var(--accent)" }}>
                  {activeCard.sourceType === "feynman" ? "费曼问答卡" : "划线复习卡"} · 待复习 {dueData?.dueCount ?? 0} 张
                </span>
                <span style={{ fontSize: 11.5, color: "var(--muted)" }}>
                  <ReadingTools title="待复习资料" text={()=>dueData?.cards.map(c=>[c.lessonTitle,c.front,c.back].join("\n")).join("\n\n")||""} />
                  已复习 {activeCard.reps} 次
                </span>
              </div>

              <div
                style={{
                  fontFamily: resolveReaderFontFamily(settings.readerFont),
                  fontSize: 20,
                  lineHeight: 1.75,
                  color: "var(--ink)",
                }}
              >
                {activeCard.front}
              </div>

              {flipped ? (
                <div
                  data-testid="fsrs-card-back"
                  style={{
                    padding: "14px 16px",
                    borderRadius: 10,
                    border: "1px solid var(--border)",
                    background: "var(--paper)",
                    display: "flex",
                    flexDirection: "column",
                    gap: 10,
                  }}
                >
                  <div style={{ fontSize: 12, fontWeight: 600, color: "var(--muted)" }}>
                    笔记 / 参考答案
                  </div>
                  <div style={{ fontSize: 14, lineHeight: 1.7, color: "var(--ink)", whiteSpace: "pre-wrap" }}>
                    {activeCard.back || "（暂无补充笔记，可点击下方回到原讲回顾上下文）"}
                  </div>
                  <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8, paddingTop: 6, borderTop: "1px solid var(--border)", fontSize: 12, color: "var(--muted)" }}>
                    <span>
                      {activeCard.productTitle}
                      {activeCard.lessonTitle ? ` · ${activeCard.lessonTitle}` : ""}
                    </span>
                    {activeCard.lessonEnid && (
                      <Button
                        variant="ghost"
                        size="sm"
                        icon={<ExternalLink size={12} />}
                        onClick={() =>
                          jumpToLesson({
                            lessonKind: activeCard.lessonKind,
                            lessonEnid: activeCard.lessonEnid,
                            productEnid: activeCard.productEnid,
                            blockIndex: activeCard.blockIndex,
                          })
                        }
                      >
                        回原讲
                      </Button>
                    )}
                  </div>
                </div>
              ) : (
                <div>
                  <Button
                    variant="primary"
                    size="md"
                    icon={<Eye size={13.5} />}
                    onClick={() => setFlipped(true)}
                    data-testid="fsrs-flip-btn"
                  >
                    显示笔记与答案
                  </Button>
                </div>
              )}

              {flipped && (
                <div style={{ display: "grid", gridTemplateColumns: "repeat(4, minmax(0, 1fr))", gap: 8 }}>
                  {FSRS_RATINGS.map((r) => {
                    const preview = formatIntervalDays(activeCard.intervalPreviews?.[r.key]);
                    return (
                      <button
                        key={r.value}
                        type="button"
                        disabled={ratingBusy}
                        data-testid={`fsrs-rate-${r.value}`}
                        onClick={() => void handleRate(r.value)}
                        style={{
                          padding: "10px 8px",
                          borderRadius: 9,
                          border: "1px solid var(--border)",
                          background: r.value === 3 ? "var(--btn-bg)" : "var(--paper)",
                          color: r.value === 3 ? "var(--btn-fg)" : "var(--ink)",
                          display: "flex",
                          flexDirection: "column",
                          alignItems: "center",
                          gap: 3,
                        }}
                      >
                        <span style={{ fontSize: 13, fontWeight: 600 }}>{r.label}</span>
                        {preview && (
                          <span style={{ fontSize: 11, opacity: 0.78 }}>{preview}</span>
                        )}
                      </button>
                    );
                  })}
                </div>
              )}
            </article>
          ))}

        {/* ─── 模式 2：随机漫步 ─── */}
        {mode === "random" &&
          (loading && !resolved ? (
            <Spinner label="正在翻阅你的知识库…" />
          ) : !resolved ? (
            <EmptyState
              title="还没有可漫步的片段"
              description="在阅读单讲时划几句触动你的话，或先打开几讲缓存课程划重点，再来这里偶遇它们。"
              action={
                <Button variant="primary" onClick={() => navigate({ view: "library", category: "bauhinia" })}>
                  去书房读一讲
                </Button>
              }
            />
          ) : (
            <article
              data-testid="walk-card"
              style={{
                width: "100%",
                maxWidth: 620,
                flexShrink: 0,
                display: "flex",
                flexDirection: "column",
                gap: 20,
                animation: "sip-fade-in 160ms ease-out",
              }}
            >
              <div style={{display:"flex",gap:6,alignItems:"center",flexWrap:"wrap"}}>
                <strong style={{color:"var(--accent)",marginRight:"auto",fontSize:13}}>{resolved.badge}</strong>
                <Button variant="ghost" size="sm" disabled={saving} onClick={()=>keep("review")}>{resolved.highlightId?"已入复习":"加入复习"}</Button>
                <Button variant="ghost" size="sm" disabled={saving} onClick={()=>setActionDraft(resolved.note || resolved.text)}>转行动</Button>
                <Button variant="ghost" size="sm" disabled={saving} onClick={()=>keep("topics")}>加入专题</Button>
                {!!topics.length && <select className="sip-input" value="" disabled={saving} onChange={e=>keep("topic",e.target.value)}><option value="" disabled>选择专题</option>{topics.map(t=><option key={t.id} value={t.id}>{t.title}</option>)}</select>}
              </div>

              <div
                style={{
                  fontFamily: resolveReaderFontFamily(settings.readerFont),
                  fontSize: 22,
                  lineHeight: 1.85,
                  color: "var(--ink)",
                  letterSpacing: "0.01em",
                }}
              >
                “{resolved.text}”
              </div>

              {resolved.note && (
                <div
                  style={{
                    padding: "12px 14px",
                    borderRadius: 10,
                    background: "var(--list)",
                    border: "1px solid var(--border)",
                    fontSize: 13.5,
                    lineHeight: 1.65,
                    color: "var(--ink)",
                  }}
                >
                  <div style={{ fontSize: 11.5, color: "var(--muted)", marginBottom: 4 }}>我的想法</div>
                  {resolved.note}
                </div>
              )}

              <div style={{ fontSize: 12.5, color: "var(--muted)", lineHeight: 1.6 }}>
                —— 《{resolved.productTitle}》 · {resolved.lessonTitle}
                {resolved.author ? ` · ${resolved.author}` : ""}
              </div>

              <div
                style={{
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  flexWrap: "wrap",
                  gap: 10,
                  paddingTop: 12,
                  borderTop: "1px solid var(--border)",
                }}
              >
                <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                  <Button variant="secondary" size="md" disabled={cursor <= 0} icon={<ArrowLeft size={13} />} onClick={handlePrev}>
                    上一条
                  </Button>
                  <Button variant="primary" size="md" loading={loading} icon={<ArrowRight size={13} />} onClick={handleNext}>
                    换一条（空格）
                  </Button>
                </div>

                <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                  <Button variant="ghost" size="sm" icon={<Copy size={13} />} onClick={() => void handleCopy()}>
                    复制
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    icon={<ImageIcon size={13} />}
                    onClick={() =>
                      openPoster({
                        quote: resolved.text,
                        note: resolved.note,
                        productTitle: resolved.productTitle,
                        lessonTitle: resolved.lessonTitle,
                        author: resolved.author,
                      })
                    }
                  >
                    做海报
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    icon={<ExternalLink size={13} />}
                    onClick={() => jumpToLesson(resolved)}
                  >
                    回原讲
                  </Button>
                </div>
              </div>
            </article>
          ))}

        {/* ─── 模式 3：金句电台 ─── */}
        {mode === "radio" &&
          (radioLoading ? (
            <Spinner label="正在调频你的金句电台…" />
          ) : !radioCurrent ? (
            <EmptyState
              icon={<Headphones size={24} />}
              title="金句电台尚无节目"
              description="在课程或听书单讲中划出你喜欢的句子（收听时划线会自动记录原声时间点），就能在这里连续回听。"
            />
          ) : (
            <article
              data-testid="quote-radio-card"
              style={{
                width: "100%",
                maxWidth: 620,
                padding: "24px 26px",
                borderRadius: 12,
                border: "1px solid var(--border)",
                background: "var(--list)",
                display: "flex",
                flexDirection: "column",
                gap: 18,
              }}
            >
              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", fontSize: 12, color: "var(--muted)" }}>
                <span style={{ color: "var(--accent)", fontWeight: 600 }}>
                  金句电台 · 第 {radioIdx + 1} / {radioItems.length} 首
                </span>
                {radioCurrent.audioTime >= 0 && (
                  <span>原声定位 {fmtDuration(Math.max(0, radioCurrent.audioTime - 2))}</span>
                )}
              </div>

              <div
                style={{
                  fontFamily: resolveReaderFontFamily(settings.readerFont),
                  fontSize: 20,
                  lineHeight: 1.8,
                  color: "var(--ink)",
                }}
              >
                “{radioCurrent.text}”
              </div>

              {radioCurrent.note && (
                <div style={{ fontSize: 13, color: "var(--muted)", lineHeight: 1.6 }}>
                  想法：{radioCurrent.note}
                </div>
              )}

              <div style={{ fontSize: 12.5, color: "var(--muted)" }}>
                《{radioCurrent.productTitle}》 · {radioCurrent.lessonTitle}
              </div>

              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 10, paddingTop: 10, borderTop: "1px solid var(--border)" }}>
                <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                  <Button variant="secondary" size="sm" icon={<SkipBack size={13} />} onClick={() => handleRadioStep(-1)}>
                    上一条
                  </Button>
                  <Button
                    variant="primary"
                    size="sm"
                    icon={isCurrentRadioPlaying ? <Pause size={13} /> : <Play size={13} />}
                    onClick={() => {
                      if (playerLesson?.enid === radioCurrent.lessonEnid) {
                        togglePlayer();
                      } else {
                        playRadioHighlight(radioCurrent);
                      }
                    }}
                  >
                    {isCurrentRadioPlaying ? "暂停播报" : "播放原声"}
                  </Button>
                  <Button variant="secondary" size="sm" icon={<SkipForward size={13} />} onClick={() => handleRadioStep(1)}>
                    下一条
                  </Button>
                </div>

                <Button
                  variant="ghost"
                  size="sm"
                  icon={<ExternalLink size={13} />}
                  onClick={() =>
                    jumpToLesson({
                      lessonKind: radioCurrent.lessonKind,
                      lessonEnid: radioCurrent.lessonEnid,
                      productEnid: radioCurrent.productEnid,
                      blockIndex: radioCurrent.blockIndex,
                      highlightId: radioCurrent.id,
                    })
                  }
                >
                  回原讲
                </Button>
              </div>
            </article>
          ))}
      </div>
    </div>
  );
}

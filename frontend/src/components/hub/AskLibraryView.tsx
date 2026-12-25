import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowUpRight,
  BookmarkPlus,
  BookOpen,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  Filter,
  History,
  Library,
  MessageSquare,
  Play,
  Plus,
  Search,
  Send,
  Settings as SettingsIcon,
  Sparkles,
  Square,
  Trash2,
  X,
} from "lucide-react";
import {
  api,
  fmtDuration,
  type AiThread,
  type BrainAskHandlers,
  type BrainAskReq,
  type Category,
  type Product,
} from "../../api/client";
import { useAppStore } from "../../stores/app";
import { trackFromDetail, usePlayerStore } from "../../stores/player";
import { classifyAiError } from "../../utils/aiErrorAction";
import { Button, EmptyState, Spinner } from "../common";
import { VoiceDictateButton } from "../common/VoiceDictateButton";
import { MarkdownBody } from "../companion/markdown";
import "./brainHub.css";

/** 对应 docs/CONTRACT.md §4 POST /api/brain/ask 首帧 citations 项 */
export interface AskLibraryCitation {
  index?: number;
  kind?: "highlight" | "article" | "elite" | "ebook" | "ebook_note" | string;
  id?: string;
  productEnid: string;
  productTitle: string;
  lessonKind?: "course" | "odob" | "ebook" | string;
  lessonEnid: string;
  lessonTitle: string;
  author?: string;
  blockIndex?: number;
  audioTime?: number;
  snippet: string;
  score?: number;
}

export interface AskLibraryStreamHandlers {
  onDelta: (chunk: string) => void;
  onCitations: (citations: AskLibraryCitation[]) => void;
  onDone: () => void;
  onError: (message: string) => void;
}

export interface AskLibrarySavePayload {
  question: string;
  title: string;
  content: string;
  citations: AskLibraryCitation[];
}

export interface AskTurn {
  role: "user" | "assistant";
  content: string;
  citations?: AskLibraryCitation[];
  createdAt?: number;
}

export interface AskLibraryViewProps {
  /** 兼容旧版单轮追问注入（测试或外部封装） */
  onAsk?: (
    question: string,
    handlers: AskLibraryStreamHandlers,
    signal: AbortSignal,
  ) => Promise<void> | void;
  /** 完整跨书房多轮追问接口注入（默认 api.askLibrary） */
  askLibraryApi?: (
    body: BrainAskReq,
    handlers: BrainAskHandlers,
    signal?: AbortSignal,
  ) => Promise<string | void>;
  /** 历史线程接口注入（默认 api.aiThreads / api.aiThread / api.deleteAiThread） */
  listThreadsApi?: (q?: { kind?: string; limit?: number }) => Promise<{ threads: AiThread[] }>;
  getThreadApi?: (id: string) => Promise<AiThread>;
  deleteThreadApi?: (id: string) => Promise<{ deleted: boolean }>;
  /** 书房范围列表注入（默认并行拉取 api.library bauhinia/odob/ebook） */
  listLibraryApi?: (category: Category) => Promise<Product[]>;
  /** 点击引用卡片，直达对应课程单讲/电子书章节（默认走 useAppStore.navigate） */
  onOpenCitation?: (citation: AskLibraryCitation) => void;
  /** 一键存为知识本笔记（默认走 api.createHighlight） */
  onSaveNote?: (payload: AskLibrarySavePayload) => Promise<void>;
  /** 自定义推荐示例问题胶囊 */
  sampleQuestions?: string[];
  /** 外部初始问题（例如从 Cmd+K 传入） */
  initialQuestion?: string;
}

const DEFAULT_SAMPLE_QUESTIONS = [
  "对比我买过的课里各位老师怎么看人口老龄化",
  "各位老师如何看 AI 产业周期与个人职业应对？",
  "不同课程里关于资产配置与风险控制有哪些共识与分歧？",
  "汇总我书房里关于组织管理、沟通协作与决策的方法论",
];

const CATEGORY_LABELS: Record<Category, string> = {
  bauhinia: "课程",
  odob: "听书",
  ebook: "电子书",
};

function formatThreadTime(ts?: number): string {
  if (!ts) return "";
  const ms = ts < 1e12 ? ts * 1000 : ts;
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return "";
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  return `${m}-${day} ${hh}:${mm}`;
}

function isEbookCitation(cite: AskLibraryCitation): boolean {
  return cite.kind === "ebook" || cite.kind === "ebook_note" || cite.lessonKind === "ebook";
}

function normalizeTurns(messages?: AiThread["messages"]): AskTurn[] {
  if (!Array.isArray(messages)) return [];
  return messages
    .filter((m) => m && (m.role === "user" || m.role === "assistant"))
    .map((m) => ({
      role: m.role === "user" ? "user" : "assistant",
      content: m.content || "",
      citations: Array.isArray(m.citations) ? (m.citations as AskLibraryCitation[]) : undefined,
      createdAt: m.createdAt,
    }));
}

/**
 * 「问我的整个书房」跨课程 / 跨听书 / 跨电子书多视角圆桌对照主视图。
 * 支持多轮连续追问、SQLite 历史线程回放/删除、书房范围多选过滤与课程/电子书引用直达。
 */
export function AskLibraryView({
  onAsk,
  askLibraryApi,
  listThreadsApi,
  getThreadApi,
  deleteThreadApi,
  listLibraryApi,
  onOpenCitation,
  onSaveNote,
  sampleQuestions = DEFAULT_SAMPLE_QUESTIONS,
  initialQuestion = "",
}: AskLibraryViewProps = {}) {
  const toast = useAppStore((s) => s.toast);
  const navigate = useAppStore((s) => s.navigate);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);

  const [question, setQuestion] = useState(initialQuestion);
  const [turns, setTurns] = useState<AskTurn[]>([]);
  const [citations, setCitations] = useState<AskLibraryCitation[]>([]);
  const [streaming, setStreaming] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const [expandedCitations, setExpandedCitations] = useState<Record<string, boolean>>({});
  const [savingNote, setSavingNote] = useState(false);
  const [savedNote, setSavedNote] = useState(false);

  // 多轮持久化线程
  const [threads, setThreads] = useState<AiThread[]>([]);
  const [threadsLoading, setThreadsLoading] = useState(false);
  const [activeThreadId, setActiveThreadId] = useState<string | null>(null);
  const [historyOpen, setHistoryOpen] = useState(true);

  // 书房范围多选过滤
  const [libraryItems, setLibraryItems] = useState<Product[]>([]);
  const [selectedEnids, setSelectedEnids] = useState<string[]>([]);
  const [scopeOpen, setScopeOpen] = useState(false);
  const [scopeSearch, setScopeSearch] = useState("");
  const [scopeCategory, setScopeCategory] = useState<"all" | Category>("all");

  const abortRef = useRef<AbortController | null>(null);
  const activeThreadIdRef = useRef<string | null>(null);
  const turnsRef = useRef<AskTurn[]>([]);
  const threadLoadSeqRef = useRef(0);

  useEffect(() => {
    turnsRef.current = turns;
  }, [turns]);

  useEffect(() => {
    activeThreadIdRef.current = activeThreadId;
  }, [activeThreadId]);

  useEffect(() => {
    return () => {
      abortRef.current?.abort();
    };
  }, []);

  const fetchThreads = useCallback(async () => {
    if (!listThreadsApi && onAsk) return;
    const loader = listThreadsApi ?? ((q: { kind?: string; limit?: number }) => api.aiThreads(q));
    setThreadsLoading(true);
    try {
      const res = await loader({ kind: "brain", limit: 50 });
      setThreads(Array.isArray(res?.threads) ? res.threads : []);
    } catch {
      /* 静默降级：未连接后端或测试无 mock 时不影响主流程 */
    } finally {
      setThreadsLoading(false);
    }
  }, [listThreadsApi, onAsk]);

  useEffect(() => {
    void fetchThreads();
  }, [fetchThreads]);

  // 加载书房列表（课程、听书、电子书）用于「限定范围」过滤器
  useEffect(() => {
    if (!listLibraryApi && onAsk) return;
    let alive = true;
    const loader = listLibraryApi ?? ((cat: Category) => api.library(cat, false, !useAppStore.getState().loggedIn));
    const cats: Category[] = ["bauhinia", "odob", "ebook"];
    Promise.allSettled(cats.map((cat) => loader(cat))).then((results) => {
      if (!alive) return;
      const seen = new Set<string>();
      const merged: Product[] = [];
      results.forEach((r, idx) => {
        if (r.status !== "fulfilled" || !Array.isArray(r.value)) return;
        for (const item of r.value) {
          if (!item?.enid || seen.has(item.enid)) continue;
          seen.add(item.enid);
          merged.push({ ...item, category: item.category || cats[idx] });
        }
      });
      setLibraryItems(merged);
    });
    return () => {
      alive = false;
    };
  }, [listLibraryApi, onAsk]);

  const productMap = useMemo(() => {
    const map = new Map<string, Product>();
    for (const p of libraryItems) map.set(p.enid, p);
    return map;
  }, [libraryItems]);

  const filteredLibraryItems = useMemo(() => {
    const kw = scopeSearch.trim().toLowerCase();
    return libraryItems.filter((p) => {
      if (scopeCategory !== "all" && p.category !== scopeCategory) return false;
      if (!kw) return true;
      return (
        (p.title || "").toLowerCase().includes(kw) ||
        (p.author || "").toLowerCase().includes(kw)
      );
    });
  }, [libraryItems, scopeCategory, scopeSearch]);

  const toggleProductEnid = useCallback((enid: string) => {
    setSelectedEnids((prev) =>
      prev.includes(enid) ? prev.filter((id) => id !== enid) : [...prev, enid],
    );
  }, []);

  const stopStream = useCallback(() => {
    abortRef.current?.abort();
    abortRef.current = null;
    setStreaming(false);
  }, []);

  const handleNewThread = useCallback(() => {
    abortRef.current?.abort();
    abortRef.current = null;
    activeThreadIdRef.current = null;
    setActiveThreadId(null);
    setTurns([]);
    setCitations([]);
    setSuggestions([]);
    setExpandedCitations({});
    setErrorMsg(null);
    setSavedNote(false);
    setStreaming(false);
    setQuestion("");
  }, []);

  const handleSelectThread = useCallback(
    async (thread: AiThread) => {
      abortRef.current?.abort();
      abortRef.current = null;
      const seq = ++threadLoadSeqRef.current;

      activeThreadIdRef.current = thread.id;
      setActiveThreadId(thread.id);
      setStreaming(false);
      setErrorMsg(null);
      setSavedNote(false);
      setTurns(normalizeTurns(thread.messages));
      setCitations((thread.citations as AskLibraryCitation[]) || []);
      setSelectedEnids(Array.isArray(thread.productEnids) ? thread.productEnids : []);

      const fetcher = getThreadApi ?? ((id: string) => api.aiThread(id));
      try {
        const full = await fetcher(thread.id);
        if (seq !== threadLoadSeqRef.current || !full) return;
        setTurns(normalizeTurns(full.messages));
        setCitations((full.citations as AskLibraryCitation[]) || []);
        setSelectedEnids(Array.isArray(full.productEnids) ? full.productEnids : []);
      } catch {
        /* 已用列表项回填，单条接口失败时保留当前展示 */
      }
    },
    [getThreadApi],
  );

  const handleDeleteThread = useCallback(
    async (e: React.MouseEvent, id: string) => {
      e.stopPropagation();
      const remover = deleteThreadApi ?? ((tid: string) => api.deleteAiThread(tid));
      try {
        await remover(id);
        setThreads((prev) => prev.filter((t) => t.id !== id));
        if (activeThreadIdRef.current === id) {
          handleNewThread();
        }
      } catch (err) {
        toast(`删除历史提问失败：${(err as Error).message || "请求异常"}`, "error");
      }
    },
    [deleteThreadApi, handleNewThread, toast],
  );

  const handleOpenCitation = useCallback(
    (cite: AskLibraryCitation) => {
      if (onOpenCitation) {
        onOpenCitation(cite);
        return;
      }
      if (isEbookCitation(cite)) {
        navigate({
          view: "ebookReader",
          enid: cite.productEnid,
          ...(cite.lessonEnid ? { chapterId: cite.lessonEnid } : {}),
        });
        return;
      }
      if (cite.lessonEnid) {
        navigate({
          view: "lesson",
          kind: cite.lessonKind === "odob" ? "odob" : "course",
          enid: cite.lessonEnid,
          productEnid: cite.productEnid,
          ...(typeof cite.blockIndex === "number" ? { blockIndex: cite.blockIndex } : {}),
        });
        return;
      }
      navigate({
        view: "course",
        enid: cite.productEnid,
        productKind: cite.lessonKind === "odob" ? "odobGroup" : "course",
      });
    },
    [navigate, onOpenCitation],
  );

  const handlePlayCitationAudio = useCallback(
    async (e: React.MouseEvent, cite: AskLibraryCitation) => {
      e.stopPropagation();
      const startAt = typeof cite.audioTime === "number" ? cite.audioTime : -1;
      if (startAt < 0 || !cite.lessonEnid || isEbookCitation(cite)) return;
      const lessonKind = cite.lessonKind === "odob" ? "odob" : "course";
      handleOpenCitation(cite);
      const player = usePlayerStore.getState();
      if (
        player.lesson &&
        player.lesson.enid === cite.lessonEnid &&
        player.lesson.kind === lessonKind
      ) {
        player.seek(startAt);
        player.play();
        return;
      }
      try {
        const d = await api.lesson(lessonKind, cite.lessonEnid);
        const tr = trackFromDetail(d);
        if (tr) player.loadLesson(tr, { autoPlay: true, startAt });
      } catch {
        // 跳转到单讲后用户仍可手动播放
      }
    },
    [handleOpenCitation],
  );

  const errorGuidance = useMemo(
    () => classifyAiError(errorMsg, "ai"),
    [errorMsg],
  );

  const runAsk = useCallback(
    async (rawQ: string) => {
      const q = rawQ.trim();
      if (!q) return;
      abortRef.current?.abort();
      const ctrl = new AbortController();
      abortRef.current = ctrl;

      // 在追加本轮消息前提取历史轮次
      const history = turnsRef.current
        .filter((t) => t.content.trim().length > 0)
        .map((t) => ({ role: t.role, content: t.content }));

      const currentThreadId = activeThreadIdRef.current;

      setQuestion("");
      setErrorMsg(null);
      setSuggestions([]);
      setSavedNote(false);
      setStreaming(true);
      setTurns((prev) => [
        ...prev,
        { role: "user", content: q, createdAt: Date.now() },
        { role: "assistant", content: "", createdAt: Date.now() },
      ]);

      const handlers: BrainAskHandlers = {
        onDelta: (chunk) => {
          if (ctrl.signal.aborted) return;
          setTurns((prev) => {
            if (prev.length === 0) return prev;
            const next = [...prev];
            const last = next[next.length - 1];
            if (last && last.role === "assistant") {
              next[next.length - 1] = { ...last, content: last.content + chunk };
            }
            return next;
          });
        },
        onCitations: (list) => {
          if (ctrl.signal.aborted) return;
          setCitations(list);
          setTurns((prev) => {
            if (prev.length === 0) return prev;
            const next = [...prev];
            const last = next[next.length - 1];
            if (last && last.role === "assistant") {
              next[next.length - 1] = { ...last, citations: list };
            }
            return next;
          });
        },
        onThreadId: (tid) => {
          if (ctrl.signal.aborted || !tid) return;
          activeThreadIdRef.current = tid;
          setActiveThreadId(tid);
        },
        onSuggestions: (list) => {
          if (ctrl.signal.aborted || !Array.isArray(list)) return;
          setSuggestions(list.filter((s) => typeof s === "string" && s.trim()).slice(0, 2));
        },
        onDone: () => {
          if (ctrl.signal.aborted) return;
          setStreaming(false);
        },
        onError: (msg) => {
          if (ctrl.signal.aborted) return;
          setErrorMsg(msg || "检索与综合分析失败");
          setStreaming(false);
        },
      };

      try {
        if (onAsk && !askLibraryApi) {
          await onAsk(q, handlers, ctrl.signal);
        } else {
          const body: BrainAskReq = {
            question: q,
            ...(selectedEnids.length > 0 ? { productEnids: selectedEnids } : {}),
            ...(history.length > 0 ? { history } : {}),
            ...(currentThreadId ? { threadId: currentThreadId } : { saveThread: true }),
          };
          const runner = askLibraryApi ?? api.askLibrary;
          await runner(body, handlers, ctrl.signal);
          if (!ctrl.signal.aborted) {
            void fetchThreads();
          }
        }
        if (!ctrl.signal.aborted) setStreaming(false);
      } catch (err) {
        if (!ctrl.signal.aborted) {
          setErrorMsg((err as Error).message || "请求异常");
          setStreaming(false);
        }
      }
    },
    [askLibraryApi, fetchThreads, onAsk, selectedEnids],
  );

  const firstUserQuestion = useMemo(
    () => turns.find((t) => t.role === "user")?.content || "",
    [turns],
  );

  const combinedAnswer = useMemo(() => {
    const assistantTurns = turns.filter((t) => t.role === "assistant" && t.content.trim());
    if (assistantTurns.length === 0) return "";
    if (assistantTurns.length === 1) return assistantTurns[0].content;
    return turns
      .filter((t) => t.content.trim())
      .map((t) => (t.role === "user" ? `### 追问：${t.content}` : t.content))
      .join("\n\n");
  }, [turns]);

  const handleCopyReport = async () => {
    if (!combinedAnswer.trim()) return;
    try {
      await navigator.clipboard.writeText(combinedAnswer);
      toast("已复制综合对照报告", "success");
    } catch {
      toast("复制失败", "error");
    }
  };

  const handleSaveNote = async () => {
    if (!combinedAnswer.trim() || savingNote) return;
    setSavingNote(true);
    const title = `书房圆桌：${(firstUserQuestion || "跨书房对照").slice(0, 36)}`;
    try {
      if (onSaveNote) {
        await onSaveNote({
          question: firstUserQuestion,
          title,
          content: combinedAnswer,
          citations,
        });
      } else {
        const first = citations[0];
        await api.createHighlight({
          productEnid: first?.productEnid || "brain-ask",
          productTitle: first?.productTitle || "问我的整个书房",
          lessonKind: first?.lessonKind === "ebook" || first?.kind === "ebook" || first?.kind === "ebook_note" ? "ebook" : first?.lessonKind === "odob" ? "odob" : "course",
          lessonEnid: first?.lessonEnid || `ask-${Date.now()}`,
          lessonTitle: title,
          author: first?.author || "AI 书房圆桌",
          blockIndex: first?.blockIndex ?? 0,
          startOffset: 0,
          endOffset: 0,
          text: firstUserQuestion,
          note: combinedAnswer,
          color: "celadon",
          isQuote: false,
          audioTime: -1,
        });
        bumpHighlights();
      }
      setSavedNote(true);
      toast("已存为知识本笔记", "success");
    } catch (err) {
      toast(`保存笔记失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setSavingNote(false);
    }
  };

  const hasResult = Boolean(turns.length > 0 || citations.length > 0 || errorMsg);
  const userTurnCount = turns.filter((t) => t.role === "user").length;

  return (
    <div className="dd-ask-shell" data-testid="ask-library-view">
      {/* 48px 统一顶栏 */}
      <div className="sip-topbar wails-drag">
        <div style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0 }}>
          <button
            type="button"
            className="dd-ask-icon-btn wails-no-drag"
            title={historyOpen ? "收起历史提问" : "展开历史提问"}
            onClick={() => setHistoryOpen((v) => !v)}
            data-testid="ask-toggle-history-btn"
          >
            <History size={14} />
          </button>
          <Library size={16} style={{ color: "var(--accent)", flexShrink: 0 }} />
          <span style={{ fontSize: 14, fontWeight: 600, color: "var(--ink)" }}>问我的整个书房</span>
          <span
            style={{
              fontSize: 12,
              color: "var(--muted)",
              whiteSpace: "nowrap",
              overflow: "hidden",
              textOverflow: "ellipsis",
            }}
          >
            · 跨课程、听书与电子书的多视角圆桌对照
          </span>
        </div>
        <div className="wails-no-drag" style={{ display: "flex", alignItems: "center", gap: 6 }}>
          {hasResult && (
            <Button
              variant="ghost"
              size="sm"
              icon={<Plus size={13} />}
              onClick={handleNewThread}
              data-testid="ask-topbar-new-btn"
            >
              新建提问
            </Button>
          )}
          {combinedAnswer.trim() && !streaming && (
            <>
              <Button variant="ghost" size="sm" icon={<Copy size={13} />} onClick={() => void handleCopyReport()}>
                复制报告
              </Button>
              <Button
                variant={savedNote ? "secondary" : "primary"}
                size="sm"
                icon={<BookmarkPlus size={13} />}
                loading={savingNote}
                disabled={savedNote}
                onClick={() => void handleSaveNote()}
                data-testid="ask-library-save-note-btn"
              >
                {savedNote ? "已存入知识本" : "存为知识本笔记"}
              </Button>
            </>
          )}
        </div>
      </div>

      <div className="dd-ask-body">
        {/* 左侧历史提问线程栏 */}
        {historyOpen && (
          <aside className="dd-ask-sidebar" data-testid="ask-thread-sidebar">
            <div className="dd-ask-sidebar-head">
              <span style={{ fontSize: 12.5, fontWeight: 600, color: "var(--ink)" }}>
                历史提问
              </span>
              <button
                type="button"
                className="dd-ask-btn-28"
                onClick={handleNewThread}
                data-testid="ask-new-thread-btn"
              >
                <Plus size={13} />
                <span>新建提问</span>
              </button>
            </div>

            <div className="dd-ask-thread-list">
              {threadsLoading && threads.length === 0 ? (
                <div className="dd-ask-sidebar-empty">
                  <Spinner size={13} />
                  <span>加载历史…</span>
                </div>
              ) : threads.length === 0 ? (
                <div className="dd-ask-sidebar-empty">
                  提问后会自动保存在这里，支持多轮续聊与回看。
                </div>
              ) : (
                threads.map((t) => {
                  const active = activeThreadId === t.id;
                  const msgCount = Math.floor((t.messages?.length || 0) / 2);
                  return (
                    <div
                      key={t.id}
                      role="button"
                      tabIndex={0}
                      className={`dd-ask-thread-item${active ? " is-active" : ""}`}
                      onClick={() => void handleSelectThread(t)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" || e.key === " ") {
                          e.preventDefault();
                          void handleSelectThread(t);
                        }
                      }}
                      data-testid={`ask-thread-${t.id}`}
                    >
                      <div className="dd-ask-thread-title">
                        <MessageSquare size={12.5} style={{ flexShrink: 0, color: active ? "var(--accent)" : "var(--muted)" }} />
                        <span>{t.title || "未命名提问"}</span>
                      </div>
                      <div className="dd-ask-thread-meta">
                        <span>
                          {msgCount > 0 ? `${msgCount} 轮` : ""}
                          {msgCount > 0 && t.updatedAt ? " · " : ""}
                          {formatThreadTime(t.updatedAt || t.createdAt)}
                        </span>
                        <button
                          type="button"
                          className="dd-ask-thread-del"
                          title="删除该提问记录"
                          aria-label={`删除 ${t.title || "提问"}`}
                          onClick={(e) => void handleDeleteThread(e, t.id)}
                          data-testid={`ask-thread-delete-${t.id}`}
                        >
                          <Trash2 size={12} />
                        </button>
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          </aside>
        )}

        {/* 右侧主对话与引用区 */}
        <div className="dd-ask-scroll">
          <div className="dd-ask-inner">
            {/* 顶部限定范围 + 输入框 + 示例问题 */}
            <form
              className="dd-ask-composer"
              onSubmit={(e) => {
                e.preventDefault();
                void runAsk(question);
              }}
            >
              {/* 限定范围多选过滤器 */}
              <div className="dd-ask-scope-bar">
                <button
                  type="button"
                  className={`dd-ask-btn-28${scopeOpen || selectedEnids.length > 0 ? " is-active" : ""}`}
                  onClick={() => setScopeOpen((v) => !v)}
                  data-testid="ask-scope-toggle"
                >
                  <Filter size={12.5} />
                  <span>
                    限定范围：{selectedEnids.length === 0 ? "全书房" : `已选 ${selectedEnids.length} 项`}
                  </span>
                </button>

                {selectedEnids.map((enid) => {
                  const p = productMap.get(enid);
                  return (
                    <span
                      key={enid}
                      className="dd-ask-scope-chip"
                      data-testid={`ask-scope-chip-${enid}`}
                    >
                      <span className="dd-ask-scope-chip-text">{p?.title || enid}</span>
                      <button
                        type="button"
                        className="dd-ask-scope-chip-x"
                        aria-label={`移除 ${p?.title || enid}`}
                        onClick={() => toggleProductEnid(enid)}
                      >
                        <X size={11} />
                      </button>
                    </span>
                  );
                })}

                {selectedEnids.length > 0 && (
                  <button
                    type="button"
                    className="dd-ask-scope-clear"
                    onClick={() => setSelectedEnids([])}
                    data-testid="ask-scope-clear"
                  >
                    清空
                  </button>
                )}
              </div>

              {scopeOpen && (
                <div className="dd-ask-scope-panel" data-testid="ask-scope-panel">
                  <div className="dd-ask-scope-controls">
                    <div className="dd-ask-scope-search-wrap">
                      <Search size={13} style={{ color: "var(--muted)", flexShrink: 0 }} />
                      <input
                        type="text"
                        className="dd-ask-scope-search"
                        value={scopeSearch}
                        onChange={(e) => setScopeSearch(e.target.value)}
                        placeholder="搜索课程、听书或电子书名 / 作者…"
                        data-testid="ask-scope-search"
                      />
                    </div>
                    <div className="dd-ask-scope-tabs">
                      {(
                        [
                          ["all", "全部"],
                          ["bauhinia", "课程"],
                          ["odob", "听书"],
                          ["ebook", "电子书"],
                        ] as const
                      ).map(([cat, label]) => (
                        <button
                          key={cat}
                          type="button"
                          className={`dd-ask-btn-28${scopeCategory === cat ? " is-active" : ""}`}
                          onClick={() => setScopeCategory(cat)}
                          data-testid={`ask-scope-tab-${cat}`}
                        >
                          {label}
                        </button>
                      ))}
                    </div>
                  </div>

                  <div className="dd-ask-scope-list">
                    {filteredLibraryItems.length === 0 ? (
                      <div className="dd-ask-scope-empty">
                        {libraryItems.length === 0
                          ? "书房暂无可筛选内容，将默认检索全书房。"
                          : "没有匹配的课程或书籍。"}
                      </div>
                    ) : (
                      filteredLibraryItems.map((item) => {
                        const checked = selectedEnids.includes(item.enid);
                        return (
                          <button
                            key={item.enid}
                            type="button"
                            className={`dd-ask-scope-option${checked ? " is-checked" : ""}`}
                            onClick={() => toggleProductEnid(item.enid)}
                            data-testid={`ask-scope-item-${item.enid}`}
                          >
                            <span className="dd-ask-scope-check">
                              {checked && <Check size={11} />}
                            </span>
                            <span className="dd-ask-scope-option-title">{item.title}</span>
                            {item.author && (
                              <span className="dd-ask-scope-option-meta">{item.author}</span>
                            )}
                            <span className="dd-ask-scope-option-cat">
                              {CATEGORY_LABELS[item.category] || "书房"}
                            </span>
                          </button>
                        );
                      })
                    )}
                  </div>
                </div>
              )}

              {suggestions.length > 0 && !streaming && (
                <div
                  className="dd-ask-chips"
                  data-testid="ask-suggestions"
                  style={{ marginBottom: 2 }}
                >
                  <span style={{ fontSize: 11.5, color: "var(--muted)" }}>
                    追问建议（Tab 填入）：
                  </span>
                  {suggestions.slice(0, 2).map((sg, idx) => (
                    <button
                      key={`${idx}-${sg}`}
                      type="button"
                      className="dd-ask-chip"
                      data-testid={`ask-suggestion-${idx}`}
                      onClick={() => setQuestion(sg)}
                    >
                      {sg}
                    </button>
                  ))}
                </div>
              )}

              <div className="dd-ask-input-row">
                <input
                  type="text"
                  className="dd-ask-input"
                  value={question}
                  onChange={(e) => setQuestion(e.target.value)}
                  onKeyDown={(e) => {
                    if (
                      e.key === "Tab" &&
                      !e.shiftKey &&
                      !question.trim() &&
                      suggestions.length > 0
                    ) {
                      e.preventDefault();
                      setQuestion(suggestions[0]);
                    }
                  }}
                  placeholder={
                    turns.length > 0
                      ? "继续追问，结合上文深入对比或追问细节…"
                      : "输入你想跨课程对比的问题，例如：各位老师怎么看人口老龄化与资产配置？"
                  }
                  data-testid="ask-library-input"
                />
                <VoiceDictateButton
                  onTranscript={(t) =>
                    setQuestion((prev) => (prev.trim() ? `${prev.trimEnd()} ${t}` : t))
                  }
                  disabled={streaming}
                  size="sm"
                />
                {streaming ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    icon={<Square size={12} />}
                    onClick={stopStream}
                  >
                    停止生成
                  </Button>
                ) : (
                  <Button
                    type="submit"
                    variant="primary"
                    size="sm"
                    icon={<Send size={13} />}
                    disabled={!question.trim()}
                    data-testid="ask-library-submit-btn"
                  >
                    {turns.length > 0 ? "继续追问" : "开始对照"}
                  </Button>
                )}
              </div>

              {turns.length === 0 && (
                <div className="dd-ask-chips">
                  <span style={{ fontSize: 11.5, color: "var(--muted)", marginRight: 2 }}>
                    试试这样问：
                  </span>
                  {sampleQuestions.map((sq) => (
                    <button
                      key={sq}
                      type="button"
                      className="dd-ask-chip"
                      disabled={streaming}
                      onClick={() => void runAsk(sq)}
                    >
                      {sq}
                    </button>
                  ))}
                </div>
              )}
            </form>

            {/* 主内容区：多轮综合对照报告 + 原讲引用来源 */}
            {!hasResult ? (
              <EmptyState
                icon={<Sparkles size={22} />}
                title="把你买过的课、听过的书请到同一张圆桌"
                description="先基于本地已缓存文稿、电子书章节与划重点做全文检索，再综合不同讲师与作者的观点给出对照报告，支持多轮追问与原讲直达。"
              />
            ) : (
              <div className="dd-ask-grid">
                {/* 左侧：多轮对话与综合对照报告 */}
                <div className="dd-ask-report" data-testid="ask-library-report">
                  <div className="dd-ask-report-head">
                    <div style={{ minWidth: 0 }}>
                      <div style={{ fontSize: 14, fontWeight: 600, color: "var(--ink)" }}>
                        {firstUserQuestion || "跨书房对照"}
                      </div>
                      <div style={{ fontSize: 11.5, color: "var(--muted)", marginTop: 2 }}>
                        {streaming
                          ? "正在检索本地书房并综合多位讲师视角…"
                          : `综合对照报告 · ${userTurnCount || 1} 轮对话 · 参考 ${citations.length} 处来源`}
                      </div>
                    </div>
                    {streaming && <Spinner size={15} />}
                  </div>

                  <div className="dd-ask-turns">
                    {turns.map((turn, idx) => {
                      const isLast = idx === turns.length - 1;
                      if (turn.role === "user") {
                        return (
                          <div
                            key={`u-${idx}`}
                            className="dd-ask-turn-user"
                            data-testid={`ask-turn-user-${idx}`}
                          >
                            <span className="dd-ask-turn-label">提问</span>
                            <span className="dd-ask-turn-q">{turn.content}</span>
                          </div>
                        );
                      }
                      return (
                        <div
                          key={`a-${idx}`}
                          className="dd-ask-turn-assistant"
                          data-testid={`ask-turn-assistant-${idx}`}
                        >
                          {turn.content ? (
                            <MarkdownBody content={turn.content} streaming={streaming && isLast} />
                          ) : streaming && isLast ? (
                            <div style={{ fontSize: 12.5, color: "var(--muted)", padding: "8px 0" }}>
                              正在汇总相关讲稿、电子书章节与划重点…
                            </div>
                          ) : null}
                        </div>
                      );
                    })}
                  </div>

                  {errorMsg && (
                    <div
                      style={{
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "space-between",
                        flexWrap: "wrap",
                        gap: 8,
                        fontSize: 13,
                        color: "var(--accent)",
                        lineHeight: 1.6,
                      }}
                    >
                      <span>{errorMsg}</span>
                      {errorGuidance && (
                        <Button
                          size="sm"
                          variant="secondary"
                          icon={<SettingsIcon size={12} />}
                          onClick={() => navigate({ view: "settings", tab: errorGuidance.section })}
                          data-testid="ask-error-cta"
                        >
                          {errorGuidance.ctaLabel}
                        </Button>
                      )}
                    </div>
                  )}
                </div>

                {/* 右侧：原讲与电子书引用来源卡片列表 */}
                <aside className="dd-ask-citations" data-testid="ask-library-citations">
                  <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                    <span
                      style={{
                        fontSize: 13,
                        fontWeight: 600,
                        color: "var(--ink)",
                        display: "inline-flex",
                        alignItems: "center",
                        gap: 6,
                      }}
                    >
                      <BookOpen size={14} style={{ color: "var(--accent)" }} />
                      原讲引用来源（{citations.length}）
                    </span>
                    <span style={{ fontSize: 11, color: "var(--muted)" }}>点击直达段落</span>
                  </div>

                  {citations.length === 0 ? (
                    <div
                      style={{
                        fontSize: 12,
                        color: "var(--muted)",
                        padding: "10px 2px",
                        lineHeight: 1.6,
                      }}
                    >
                      {streaming
                        ? "正在匹配最相关的课程单讲、电子书章节与原文片段…"
                        : "暂未检索到可定位的原讲片段，请先缓存相关课程文稿或电子书。"}
                    </div>
                  ) : (
                    citations.map((cite, idx) => {
                      const ebook = isEbookCitation(cite);
                      const citeKey = cite.id || `${cite.productEnid}-${cite.lessonEnid || idx}-${idx}`;
                      const expanded = Boolean(expandedCitations[citeKey]);
                      const hasAudio =
                        !ebook &&
                        typeof cite.audioTime === "number" &&
                        cite.audioTime >= 0;
                      return (
                        <div
                          key={citeKey}
                          className="dd-ask-cite-card"
                          data-testid={`ask-citation-${idx}`}
                          role="button"
                          tabIndex={0}
                          style={{ cursor: "pointer" }}
                          onClick={() => handleOpenCitation(cite)}
                          onKeyDown={(e) => {
                            if (e.key === "Enter" || e.key === " ") {
                              e.preventDefault();
                              handleOpenCitation(cite);
                            }
                          }}
                        >
                          <div
                            style={{
                              width: "100%",
                              textAlign: "left",
                              display: "flex",
                              flexDirection: "column",
                              gap: 5,
                            }}
                          >
                            <div className="dd-ask-cite-meta">
                              <span
                                style={{
                                  overflow: "hidden",
                                  textOverflow: "ellipsis",
                                  whiteSpace: "nowrap",
                                  display: "inline-flex",
                                  alignItems: "center",
                                  gap: 4,
                                }}
                              >
                                {typeof cite.index === "number" ? `[${cite.index}] ` : `[${idx + 1}] `}
                                {cite.productTitle}
                                {cite.author ? ` · ${cite.author}` : ""}
                                {ebook ? " · 电子书" : cite.lessonKind === "odob" ? " · 听书" : ""}
                              </span>
                              <ArrowUpRight size={12} style={{ color: "var(--accent)", flexShrink: 0 }} />
                            </div>
                            <div
                              style={{
                                fontSize: 12.5,
                                fontWeight: 600,
                                color: "var(--ink)",
                                lineHeight: 1.4,
                              }}
                            >
                              {cite.lessonTitle}
                            </div>
                            {cite.snippet && (
                              <div
                                className={expanded ? undefined : "dd-ask-cite-snippet"}
                                style={
                                  expanded
                                    ? {
                                        fontSize: 12.5,
                                        fontFamily: "var(--font-serif)",
                                        color: "var(--ink)",
                                        lineHeight: 1.7,
                                        whiteSpace: "pre-wrap",
                                        padding: "8px 10px",
                                        borderRadius: 7,
                                        background: "var(--list)",
                                        border: "1px solid var(--border)",
                                      }
                                    : undefined
                                }
                              >
                                {cite.snippet}
                              </div>
                            )}
                          </div>
                          <div
                            style={{
                              display: "flex",
                              alignItems: "center",
                              justifyContent: "space-between",
                              gap: 6,
                              paddingTop: 4,
                              borderTop: "1px solid color-mix(in srgb, var(--border) 60%, transparent)",
                            }}
                          >
                            {hasAudio ? (
                              <button
                                type="button"
                                className="dd-ask-btn-28"
                                style={{ height: 24, fontSize: 11.5, color: "var(--accent)" }}
                                onClick={(e) => void handlePlayCitationAudio(e, cite)}
                                data-testid={`ask-citation-audio-${idx}`}
                              >
                                <Play size={11} />
                                从 {fmtDuration(cite.audioTime!)} 播放
                              </button>
                            ) : (
                              <span />
                            )}
                            {cite.snippet ? (
                              <button
                                type="button"
                                className="dd-ask-btn-28"
                                style={{ height: 24, fontSize: 11.5 }}
                                aria-expanded={expanded}
                                onClick={(e) => {
                                  e.stopPropagation();
                                  setExpandedCitations((prev) => ({
                                    ...prev,
                                    [citeKey]: !prev[citeKey],
                                  }));
                                }}
                                data-testid={`ask-citation-expand-${idx}`}
                              >
                                {expanded ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                                <span>{expanded ? "收起引文" : "展开引文"}</span>
                              </button>
                            ) : null}
                          </div>
                        </div>
                      );
                    })
                  )}
                </aside>
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

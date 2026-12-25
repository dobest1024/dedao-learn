import { ReadingTools } from "../common/ReadingTools";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  BookMarked,
  BookOpen,
  ChevronDown,
  ChevronRight,
  FileText,
  Headphones,
  Highlighter,
  MessageSquarePlus,
  NotebookPen,
  Pencil,
  Plus,
  Search,
  Send,
  Settings as SettingsIcon,
  Sparkles,
  Square,
  Trash2,
  X,
} from "lucide-react";
import { api, type LessonKind } from "../../api/client";
import {
  learnApi,
  type AiThread,
  type AiThreadMessage,
  type ChatTurn,
  type LearnCitation,
  type NewTopicSource,
  type StudyTopic,
  type StudyTopicDetail,
  type TopicAskHandlers,
  type TopicAskReq,
  type TopicSource,
  type TopicSynthesizeResp,
} from "../../api/learnApi";
import { useAppStore } from "../../stores/app";
import { classifyAiError } from "../../utils/aiErrorAction";
import { formatShortcut } from "../../utils/platform";
import { Button, Dialog, EmptyState, Spinner } from "../common";
import { VoiceDictateButton } from "../common/VoiceDictateButton";
import { MarkdownBody } from "../companion/markdown";
import "./topics.css";

/** 专题研究本依赖的数据接口（默认 learnApi，可注入替换） */
export interface TopicsApi {
  topics: () => Promise<{ topics: StudyTopic[] }>;
  createTopic: (body: { title: string; description?: string }) => Promise<StudyTopicDetail>;
  topic: (id: string) => Promise<StudyTopicDetail>;
  updateTopic: (id: string, body: { title?: string; description?: string; livingDoc?: string }) => Promise<StudyTopicDetail>;
  deleteTopic: (id: string) => Promise<unknown>;
  addTopicSources: (id: string, sources: NewTopicSource[]) => Promise<{ added?: TopicSource[]; sources?: TopicSource[] }>;
  removeTopicSource: (id: string, sourceId: string) => Promise<{ sources?: TopicSource[] } | unknown>;
  synthesizeTopic: (id: string) => Promise<TopicSynthesizeResp>;
  askTopic: (id: string, body: TopicAskReq, handlers: TopicAskHandlers, signal?: AbortSignal) => Promise<string>;
  /** 「添加资料」弹窗搜索候选（空关键词返回书房近期内容） */
  searchSources: (q: string) => Promise<NewTopicSource[]>;
}

export interface TopicsViewProps {
  api?: Partial<TopicsApi>;
  /** 点击资料或引用标签（默认跳转原讲 / 原书） */
  onOpenSource?: (src: { sourceKind?: string; productEnid: string; lessonKind?: string; lessonEnid: string; blockIndex?: number }) => void;
  /** 初始选中的专题 */
  initialTopicId?: string;
}

const SOURCE_KIND_LABEL: Record<string, string> = {
  course: "课程",
  lesson: "单讲",
  odob: "听书",
  ebook: "电子书",
  ebook_chapter: "电子书章节",
  highlight: "划线",
  note: "笔记",
};

function sourceIcon(kind: string) {
  switch (kind) {
    case "odob":
      return <Headphones size={13} />;
    case "ebook":
    case "ebook_chapter":
      return <BookOpen size={13} />;
    case "highlight":
    case "note":
      return <Highlighter size={13} />;
    case "lesson":
      return <FileText size={13} />;
    default:
      return <BookMarked size={13} />;
  }
}

function sourceKey(s: Pick<NewTopicSource, "sourceKind" | "productEnid" | "lessonEnid" | "snippet">): string {
  return `${s.sourceKind}:${s.productEnid}:${s.lessonEnid}:${s.sourceKind === "highlight" ? s.snippet.slice(0, 40) : ""}`;
}

function fmtDate(ts: number): string {
  if (!ts) return "";
  const d = new Date(ts * 1000);
  const now = new Date();
  const sameDay = d.toDateString() === now.toDateString();
  if (sameDay) return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  return `${d.getMonth() + 1}月${d.getDate()}日`;
}

/** 默认的资料候选搜索：空词列书房，有词走全站本地搜索 + 电子书标题过滤 */
export async function defaultSearchTopicSources(q: string): Promise<NewTopicSource[]> {
  const kw = q.trim();
  const localOnly = !useAppStore.getState().loggedIn;
  const [courses, odobs, ebooks] = await Promise.all([
    api.library("bauhinia", false, localOnly).catch(() => []),
    api.library("odob", false, localOnly).catch(() => []),
    api.library("ebook", false, localOnly).catch(() => []),
  ]);
  const productToSource = (p: (typeof courses)[number]): NewTopicSource => {
    const isEbook = p.kind === "ebook" || p.category === "ebook";
    // 单本听书按单讲（lessonKind=odob + aliasId），课程 / 讲书合集 / 电子书按整门传 productEnid
    const isSingleOdob = p.kind === "odob" && Boolean(p.aliasId);
    return {
      sourceKind: isEbook ? "ebook" : isSingleOdob ? "odob" : "course",
      productEnid: p.enid,
      lessonKind: isSingleOdob ? "odob" : "",
      lessonEnid: isSingleOdob ? p.aliasId || "" : "",
      title: p.title,
      author: p.author || "",
      snippet: p.intro || "",
    };
  };
  const all = [...courses, ...odobs, ...ebooks];
  if (!kw) {
    return all
      .slice()
      .sort((a, b) => (b.lastStudiedAt || 0) - (a.lastStudiedAt || 0))
      .slice(0, 40)
      .map(productToSource);
  }
  const low = kw.toLowerCase();
  const out: NewTopicSource[] = all
    .filter((p) => `${p.title} ${p.author}`.toLowerCase().includes(low))
    .slice(0, 20)
    .map(productToSource);
  try {
    const res = await api.search(kw);
    for (const l of res.lessons.slice(0, 20)) {
      out.push({
        sourceKind: "lesson",
        productEnid: l.productEnid,
        lessonKind: l.kind,
        lessonEnid: l.enid,
        title: l.title,
        author: l.productTitle,
        snippet: (l.snippet || "").replace(/<\/?mark>/g, ""),
      });
    }
    for (const h of res.highlights.slice(0, 20)) {
      out.push({
        sourceKind: "highlight",
        productEnid: h.productEnid,
        lessonKind: h.lessonKind,
        // 契约：highlight 的 lessonEnid 传划线 id，后端补全为原讲 enid + 划线文本
        lessonEnid: h.id,
        title: h.lessonTitle || h.productTitle,
        author: h.productTitle,
        snippet: h.note ? `${h.text}\n—— ${h.note}` : h.text,
      });
    }
  } catch {
    /* 搜索失败时仅返回书房过滤结果 */
  }
  return out;
}

const defaultTopicsApi: TopicsApi = {
  topics: learnApi.topics,
  createTopic: learnApi.createTopic,
  topic: learnApi.topic,
  updateTopic: learnApi.updateTopic,
  deleteTopic: learnApi.deleteTopic,
  addTopicSources: learnApi.addTopicSources,
  removeTopicSource: learnApi.removeTopicSource,
  synthesizeTopic: (id) => learnApi.synthesizeTopic(id),
  askTopic: learnApi.askTopic,
  searchSources: defaultSearchTopicSources,
};

/* ───────────────────────── 添加资料弹窗 ───────────────────────── */

function AddSourcesDialog({
  open,
  onClose,
  existing,
  search,
  onConfirm,
}: {
  open: boolean;
  onClose: () => void;
  existing: Set<string>;
  search: (q: string) => Promise<NewTopicSource[]>;
  onConfirm: (picked: NewTopicSource[]) => Promise<void>;
}) {
  const [q, setQ] = useState("");
  const [loading, setLoading] = useState(false);
  const [rows, setRows] = useState<NewTopicSource[]>([]);
  const [picked, setPicked] = useState<Map<string, NewTopicSource>>(() => new Map());
  const [kindFilter, setKindFilter] = useState<string>("");
  const [saving, setSaving] = useState(false);
  const searchRef = useRef(search);
  searchRef.current = search;

  useEffect(() => {
    if (!open) return;
    setPicked(new Map());
  }, [open]);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    setLoading(true);
    const t = window.setTimeout(async () => {
      try {
        const r = await searchRef.current(q);
        if (alive) setRows(r);
      } catch {
        if (alive) setRows([]);
      } finally {
        if (alive) setLoading(false);
      }
    }, q ? 260 : 0);
    return () => {
      alive = false;
      window.clearTimeout(t);
    };
  }, [open, q]);

  const visible = kindFilter ? rows.filter((r) => r.sourceKind === kindFilter) : rows;

  const toggle = (r: NewTopicSource) => {
    const k = sourceKey(r);
    setPicked((m) => {
      const next = new Map(m);
      if (next.has(k)) next.delete(k);
      else next.set(k, r);
      return next;
    });
  };

  const confirm = async () => {
    if (picked.size === 0) return;
    setSaving(true);
    try {
      await onConfirm(Array.from(picked.values()));
      onClose();
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      busy={saving}
      width={620}
      title="添加资料到专题"
      subtitle="从书房课程、单讲、听书、电子书或划线中勾选"
      footer={
        <>
          <span style={{ fontSize: 12, color: "var(--muted)" }}>已选 {picked.size} 项</span>
          <Button
            variant="primary"
            size="sm"
            loading={saving}
            disabled={picked.size === 0}
            onClick={() => void confirm()}
            data-testid="topic-add-sources-confirm"
          >
            加入资料篮
          </Button>
        </>
      }
    >
      <div className="dd-tp-picker">
        <div className="dd-tp-search">
          <Search size={13} />
          <input
            autoFocus
            value={q}
            placeholder="搜索课程、单讲正文、电子书或划线"
            onChange={(e) => setQ(e.target.value)}
            data-testid="topic-source-search"
          />
        </div>
        <div className="dd-tp-chips">
          {["", "course", "lesson", "odob", "ebook", "highlight"].map((k) => (
            <button
              key={k || "all"}
              type="button"
              className={`dd-tp-chip ${kindFilter === k ? "is-active" : ""}`}
              onClick={() => setKindFilter(k)}
            >
              {k ? SOURCE_KIND_LABEL[k] : "全部"}
            </button>
          ))}
        </div>
        <div className="dd-tp-picker-list">
          {loading ? (
            <div className="dd-tp-center">
              <Spinner size={14} label="搜索中…" />
            </div>
          ) : visible.length === 0 ? (
            <EmptyState compact title="没有找到资料" description="换个关键词，或先在书房缓存课程文稿" />
          ) : (
            visible.map((r) => {
              const k = sourceKey(r);
              const already = existing.has(k);
              const checked = picked.has(k);
              return (
                <label key={k} className={`dd-tp-pick-row ${already ? "is-disabled" : ""}`}>
                  <input type="checkbox" disabled={already} checked={checked || already} onChange={() => toggle(r)} />
                  <span className="dd-tp-kind">{sourceIcon(r.sourceKind)}</span>
                  <div className="dd-tp-pick-main">
                    <div className="dd-tp-pick-title">
                      {r.title}
                      <span className="dd-tp-kind-label">{SOURCE_KIND_LABEL[r.sourceKind] || r.sourceKind}</span>
                    </div>
                    {(r.author || r.snippet) && (
                      <div className="dd-tp-pick-sub">{r.sourceKind === "highlight" ? r.snippet : r.author || r.snippet}</div>
                    )}
                  </div>
                  {already && <span className="dd-tp-muted">已添加</span>}
                </label>
              );
            })
          )}
        </div>
      </div>
    </Dialog>
  );
}

/* ───────────────────────── 主视图 ───────────────────────── */

/**
 * 「专题研究本（NotebookLM 模式）」：专题列表 · 资料篮 + 认知活文档 · 围绕全部资料的多轮持久化对话。
 */
export function TopicsView({ api: apiOverride, onOpenSource, initialTopicId }: TopicsViewProps = {}) {
  const toast = useAppStore((s) => s.toast);
  const navigate = useAppStore((s) => s.navigate);

  const apiRef = useRef<TopicsApi>({ ...defaultTopicsApi, ...apiOverride });
  apiRef.current = { ...defaultTopicsApi, ...apiOverride };

  const [topics, setTopics] = useState<StudyTopic[]>([]);
  const [listLoading, setListLoading] = useState(true);
  const [activeId, setActiveId] = useState<string | null>(initialTopicId ?? null);
  const [detail, setDetail] = useState<StudyTopicDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  // 新建专题
  const [creating, setCreating] = useState(false);
  const [newTitle, setNewTitle] = useState("");
  const [newDesc, setNewDesc] = useState("");
  const [createBusy, setCreateBusy] = useState(false);

  // 资料篮
  const [pickerOpen, setPickerOpen] = useState(false);

  // 活文档
  const [docOpen, setDocOpen] = useState(true);
  const [docEditing, setDocEditing] = useState(false);
  const [docDraft, setDocDraft] = useState("");
  const [docSaving, setDocSaving] = useState(false);
  const [synthesizing, setSynthesizing] = useState(false);

  // 对话
  const [threadId, setThreadId] = useState<string | undefined>(undefined);
  const [messages, setMessages] = useState<AiThreadMessage[]>([]);
  const [input, setInput] = useState("");
  const [streaming, setStreaming] = useState(false);
  const [streamText, setStreamText] = useState("");
  const [streamCites, setStreamCites] = useState<LearnCitation[]>([]);
  const [chatError, setChatError] = useState<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  const chatEndRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => () => abortRef.current?.abort(), []);

  const loadList = useCallback(async () => {
    setListLoading(true);
    try {
      const r = await apiRef.current.topics();
      const list = r?.topics ?? [];
      setTopics(list);
      setActiveId((cur) => (cur && list.some((t) => t.id === cur) ? cur : list[0]?.id ?? null));
    } catch (e) {
      toast((e as Error).message || "读取专题失败", "error");
    } finally {
      setListLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    void loadList();
  }, [loadList]);

  const applyThread = (t: AiThread | undefined) => {
    setThreadId(t?.id);
    setMessages(t?.messages ?? []);
  };

  const loadDetail = useCallback(
    async (id: string, keepThread = false) => {
      setDetailLoading(true);
      try {
        const d = await apiRef.current.topic(id);
        setDetail(d);
        setDocDraft(d.livingDoc || "");
        if (!keepThread) {
          const latest = (d.threads ?? []).slice().sort((a, b) => b.updatedAt - a.updatedAt)[0];
          applyThread(latest);
        }
      } catch (e) {
        toast((e as Error).message || "读取专题失败", "error");
      } finally {
        setDetailLoading(false);
      }
    },
    [toast],
  );

  useEffect(() => {
    abortRef.current?.abort();
    setStreaming(false);
    setStreamText("");
    setDocEditing(false);
    if (!activeId) {
      setDetail(null);
      applyThread(undefined);
      return;
    }
    void loadDetail(activeId);
  }, [activeId, loadDetail]);

  useEffect(() => {
    chatEndRef.current?.scrollIntoView?.({ block: "end" });
  }, [messages, streamText]);

  const existingKeys = useMemo(() => new Set((detail?.sources ?? []).map((s) => sourceKey(s))), [detail]);

  /* —— 专题 CRUD —— */
  const submitCreate = async () => {
    const title = newTitle.trim();
    if (!title) return;
    setCreateBusy(true);
    try {
      const t = await apiRef.current.createTopic({ title, description: newDesc.trim() });
      setTopics((list) => [t, ...list.filter((x) => x.id !== t.id)]);
      setActiveId(t.id);
      setCreating(false);
      setNewTitle("");
      setNewDesc("");
      toast("专题已创建，先往资料篮里添加资料吧", "success");
    } catch (e) {
      toast((e as Error).message || "创建失败", "error");
    } finally {
      setCreateBusy(false);
    }
  };

  const removeTopic = async (t: StudyTopic) => {
    if (!window.confirm(`删除专题「${t.title}」？资料引用与对话会一并删除，原课程与划线不受影响。`)) return;
    try {
      await apiRef.current.deleteTopic(t.id);
      setTopics((list) => list.filter((x) => x.id !== t.id));
      if (activeId === t.id) setActiveId(null);
      void loadList();
    } catch (e) {
      toast((e as Error).message || "删除失败", "error");
    }
  };

  /* —— 资料篮 —— */
  const addSources = async (picked: NewTopicSource[]) => {
    if (!activeId) return;
    try {
      const r = await apiRef.current.addTopicSources(activeId, picked);
      const added = r?.added?.length ?? picked.length;
      toast(added ? `已加入 ${added} 份资料` : "这些资料已在资料篮中", "success");
      if (Array.isArray(r?.sources)) {
        const sources = r.sources;
        setDetail((d) => (d ? { ...d, sources, sourceCount: sources.length } : d));
        setTopics((list) => list.map((t) => (t.id === activeId ? { ...t, sourceCount: sources.length } : t)));
      } else {
        await loadDetail(activeId, true);
      }
    } catch (e) {
      toast((e as Error).message || "添加失败", "error");
      throw e;
    }
  };

  const removeSource = async (s: TopicSource) => {
    if (!activeId) return;
    try {
      const r = (await apiRef.current.removeTopicSource(activeId, s.id)) as { sources?: TopicSource[] } | undefined;
      const next = Array.isArray(r?.sources) ? r!.sources! : null;
      setDetail((d) => (d ? { ...d, sources: next ?? d.sources.filter((x) => x.id !== s.id) } : d));
      setTopics((list) =>
        list.map((t) =>
          t.id === activeId ? { ...t, sourceCount: next ? next.length : Math.max(0, (t.sourceCount ?? 1) - 1) } : t,
        ),
      );
    } catch (e) {
      toast((e as Error).message || "移除失败", "error");
    }
  };

  const openSource = (src: { sourceKind?: string; productEnid: string; lessonKind?: string; lessonEnid: string; blockIndex?: number }) => {
    if (onOpenSource) return onOpenSource(src);
    const lk = src.lessonKind || "";
    if (src.sourceKind === "ebook" || src.sourceKind === "ebook_chapter" || lk === "ebook") {
      navigate({
        view: "ebookReader",
        enid: src.productEnid,
        chapterId: src.lessonEnid || undefined,
      });
      return;
    }
    if (src.lessonEnid) {
      const kind: LessonKind = lk === "odob" || src.sourceKind === "odob" ? "odob" : "course";
      navigate({
        view: "lesson",
        kind,
        enid: src.lessonEnid,
        productEnid: src.productEnid,
        blockIndex: typeof src.blockIndex === "number" ? src.blockIndex : undefined,
      });
      return;
    }
    navigate({ view: "course", enid: src.productEnid, productKind: src.sourceKind === "odob" ? "odobGroup" : "course" });
  };

  /* —— 活文档 —— */
  const saveDoc = async () => {
    if (!activeId) return;
    setDocSaving(true);
    try {
      const t = await apiRef.current.updateTopic(activeId, { livingDoc: docDraft });
      setDetail((d) => (d ? { ...d, livingDoc: t.livingDoc ?? docDraft, updatedAt: t.updatedAt ?? d.updatedAt } : d));
      setDocEditing(false);
      toast("活文档已保存", "success");
    } catch (e) {
      toast((e as Error).message || "保存失败", "error");
    } finally {
      setDocSaving(false);
    }
  };

  const synthesize = async () => {
    if (!activeId) return;
    setSynthesizing(true);
    try {
      const r = await apiRef.current.synthesizeTopic(activeId);
      const doc = r?.livingDoc ?? r?.topic?.livingDoc ?? "";
      setDetail((d) => (d ? { ...d, livingDoc: doc, updatedAt: r?.topic?.updatedAt ?? d.updatedAt } : d));
      setDocDraft(doc);
      setDocEditing(false);
      setDocOpen(true);
      toast(r?.isFallback ? "未配置 AI，已按资料生成结构化汇总" : "活文档已演进到新版本", "success");
    } catch (e) {
      toast((e as Error).message || "演进失败", "error");
    } finally {
      setSynthesizing(false);
    }
  };

  /* —— 对话 —— */
  const stop = () => {
    abortRef.current?.abort();
    abortRef.current = null;
  };

  const send = async () => {
    const q = input.trim();
    if (!q || !activeId || streaming) return;
    const topicId = activeId;
    const history: ChatTurn[] = messages.map((m) => ({ role: m.role, content: m.content }));
    const userMsg: AiThreadMessage = { role: "user", content: q, createdAt: Math.floor(Date.now() / 1000) };
    setMessages((m) => [...m, userMsg]);
    setInput("");
    setChatError(null);
    setStreaming(true);
    setStreamText("");
    setStreamCites([]);
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    let cites: LearnCitation[] = [];
    let full = "";
    try {
      full = await apiRef.current.askTopic(
        topicId,
        { question: q, history, threadId, newThread: threadId ? undefined : true },
        {
          onCitations: (c) => {
            cites = c;
            setStreamCites(c);
          },
          onDelta: (_d, f) => {
            full = f;
            setStreamText(f);
          },
          onThreadId: (id) => setThreadId(id),
        },
        ctrl.signal,
      );
    } catch (e) {
      if ((e as Error).name !== "AbortError") {
        const msg = (e as Error).message || "对话失败";
        setChatError(msg);
        toast(msg, "error");
      }
    } finally {
      if (abortRef.current === ctrl) abortRef.current = null;
      setStreaming(false);
      setStreamText("");
      setStreamCites([]);
      if (full) {
        setMessages((m) => [
          ...m,
          { role: "assistant", content: full, citations: cites, createdAt: Math.floor(Date.now() / 1000) },
        ]);
      }
    }
  };

  const newThread = () => {
    stop();
    applyThread(undefined);
  };

  const chatErrorGuidance = useMemo(() => classifyAiError(chatError, "ai"), [chatError]);

  const onInputKey = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key !== "Enter") return;
    if (e.nativeEvent.isComposing || e.keyCode === 229) return;
    if (e.metaKey || e.ctrlKey) {
      e.preventDefault();
      void send();
    }
  };

  const threads = useMemo(
    () => (detail?.threads ?? []).slice().sort((a, b) => b.updatedAt - a.updatedAt),
    [detail],
  );
  const sources = detail?.sources ?? [];
  const activeTopic = topics.find((t) => t.id === activeId) ?? detail ?? null;

  const renderCites = (cites?: LearnCitation[]) =>
    cites && cites.length > 0 ? (
      <div className="dd-tp-cites">
        {cites.map((c, i) => (
          <button
            key={`${c.lessonEnid}-${i}`}
            type="button"
            className="dd-tp-cite"
            title={c.snippet}
            onClick={() =>
              openSource({
                sourceKind: c.lessonKind === "ebook" || c.kind === "ebook" ? "ebook" : undefined,
                productEnid: c.productEnid,
                lessonKind: c.lessonKind,
                lessonEnid: c.lessonEnid,
                blockIndex: c.blockIndex,
              })
            }
          >
            <span className="dd-tp-cite-idx">{c.index ?? i + 1}</span>
            <span className="dd-tp-cite-text">{c.lessonTitle || c.productTitle}</span>
          </button>
        ))}
      </div>
    ) : null;

  return (
    <div className="dd-tp-shell" data-testid="topics-view">
      <header className="sip-topbar wails-drag dd-tp-topbar">
        <NotebookPen size={15} style={{ color: "var(--accent)" }} />
        <span className="dd-tp-topbar-title">专题研究</span>
        <span className="dd-tp-topbar-sub">把多门课、多本书、零散划线围绕一个问题汇成一本会成长的研究笔记</span>
      </header>

      <div className="dd-tp-grid">
        {/* 左栏：专题列表 */}
        <aside className="dd-tp-left">
          <div className="dd-tp-left-head">
            <span>我的专题</span>
            <Button
              size="sm"
              variant="ghost"
              icon={<Plus size={13} />}
              onClick={() => setCreating((v) => !v)}
              data-testid="topic-new-btn"
            >
              新建专题
            </Button>
          </div>
          {creating && (
            <div className="dd-tp-create" data-testid="topic-create-form">
              <input
                autoFocus
                value={newTitle}
                placeholder="专题名，如「AI 时代的职业护城河」"
                onChange={(e) => setNewTitle(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.nativeEvent.isComposing) void submitCreate();
                  if (e.key === "Escape") setCreating(false);
                }}
                data-testid="topic-new-title"
              />
              <textarea
                rows={2}
                value={newDesc}
                placeholder="想回答的核心问题（可选）"
                onChange={(e) => setNewDesc(e.target.value)}
              />
              <div className="dd-tp-create-actions">
                <Button size="sm" variant="ghost" onClick={() => setCreating(false)}>
                  取消
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  loading={createBusy}
                  disabled={!newTitle.trim()}
                  onClick={() => void submitCreate()}
                  data-testid="topic-new-submit"
                >
                  创建
                </Button>
              </div>
            </div>
          )}
          <div className="dd-tp-topic-list">
            {listLoading ? (
              <div className="dd-tp-center">
                <Spinner size={14} />
              </div>
            ) : topics.length === 0 ? (
              <EmptyState compact title="还没有专题" description="围绕一个真问题建专题，把散落的课与书串起来" />
            ) : (
              topics.map((t) => (
                <div
                  key={t.id}
                  role="button"
                  tabIndex={0}
                  className={`dd-tp-topic ${t.id === activeId ? "is-active" : ""}`}
                  onClick={() => setActiveId(t.id)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") setActiveId(t.id);
                  }}
                  data-testid={`topic-item-${t.id}`}
                >
                  <div className="dd-tp-topic-title">{t.title}</div>
                  <div className="dd-tp-topic-meta">
                    <span>{t.sourceCount ?? 0} 份资料</span>
                    <span>· {fmtDate(t.updatedAt)}</span>
                  </div>
                  <button
                    type="button"
                    className="dd-tp-topic-del"
                    aria-label="删除专题"
                    onClick={(e) => {
                      e.stopPropagation();
                      void removeTopic(t);
                    }}
                  >
                    <Trash2 size={12} />
                  </button>
                </div>
              ))
            )}
          </div>
        </aside>

        {!activeId ? (
          <div className="dd-tp-empty-main">
            <EmptyState
              title="选择或新建一个专题"
              description="例如「如何做长期投资决策」「组织管理的底层逻辑」，把相关课程、电子书与划线收进资料篮，再让 AI 帮你持续合成认知。"
              action={
                <Button variant="primary" size="sm" icon={<Plus size={13} />} onClick={() => setCreating(true)}>
                  新建专题
                </Button>
              }
            />
          </div>
        ) : (
          <>
            {/* 中栏：资料篮 + 活文档 */}
            <section className="dd-tp-mid">
              <div className="dd-tp-mid-head">
                <div className="dd-tp-mid-title">{activeTopic?.title}</div>
                {activeTopic?.description ? <div className="dd-tp-mid-desc">{activeTopic.description}</div> : null}
              </div>

              <div className="dd-tp-section">
                <div className="dd-tp-section-head">
                  <span>专题资料篮 · {sources.length}</span>
                  <Button
                    size="sm"
                    variant="secondary"
                    icon={<Plus size={12} />}
                    onClick={() => setPickerOpen(true)}
                    data-testid="topic-add-source-btn"
                  >
                    添加资料
                  </Button>
                </div>
                {detailLoading && !detail ? (
                  <div className="dd-tp-center">
                    <Spinner size={14} />
                  </div>
                ) : sources.length === 0 ? (
                  <div className="dd-tp-hint">资料篮还是空的。添加几门课、几本书或一组划线，对话与活文档都只基于这些资料。</div>
                ) : (
                  <ul className="dd-tp-sources" data-testid="topic-sources">
                    {sources.map((s) => (
                      <li key={s.id} className="dd-tp-source">
                        <span className="dd-tp-kind">{sourceIcon(s.sourceKind)}</span>
                        <button type="button" className="dd-tp-source-main" onClick={() => openSource(s)} title={s.snippet || s.title}>
                          <span className="dd-tp-source-title">{s.title}</span>
                          <span className="dd-tp-source-sub">
                            {SOURCE_KIND_LABEL[s.sourceKind] || s.sourceKind}
                            {s.author ? ` · ${s.author}` : ""}
                            {s.sourceKind === "highlight" && s.snippet ? ` · ${s.snippet}` : ""}
                          </span>
                        </button>
                        <button
                          type="button"
                          className="dd-tp-icon-btn"
                          aria-label="移除资料"
                          onClick={() => void removeSource(s)}
                        >
                          <X size={12} />
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </div>

              <div className="dd-tp-section dd-tp-doc">
                <div className="dd-tp-section-head">
                  <button type="button" className="dd-tp-fold" onClick={() => setDocOpen((v) => !v)} aria-expanded={docOpen}>
                    {docOpen ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
                    专题认知活文档
                  </button>
                  <div className="dd-tp-doc-actions">
                    {docEditing ? (
                      <>
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => {
                            setDocEditing(false);
                            setDocDraft(detail?.livingDoc || "");
                          }}
                        >
                          取消
                        </Button>
                        <Button size="sm" variant="primary" loading={docSaving} onClick={() => void saveDoc()} data-testid="topic-doc-save">
                          保存
                        </Button>
                      </>
                    ) : (
                      <>
                        <Button
                          size="sm"
                          variant="ghost"
                          icon={<Pencil size={12} />}
                          onClick={() => {
                            setDocDraft(detail?.livingDoc || "");
                            setDocEditing(true);
                            setDocOpen(true);
                          }}
                          data-testid="topic-doc-edit"
                        >
                          编辑
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          icon={<Sparkles size={12} />}
                          loading={synthesizing}
                          disabled={sources.length === 0}
                          title={sources.length === 0 ? "先添加资料" : undefined}
                          onClick={() => void synthesize()}
                          data-testid="topic-synthesize"
                        >
                          AI 演进更新活文档
                        </Button>
                      </>
                    )}
                  </div>
                </div>
                {docOpen && (
                  <div className="dd-tp-doc-body">
                    {docEditing ? (
                      <textarea
                        className="dd-tp-doc-editor"
                        value={docDraft}
                        onChange={(e) => setDocDraft(e.target.value)}
                        placeholder="用 Markdown 记录你对这个专题的当前理解：核心结论、关键框架、分歧与待验证问题…"
                        data-testid="topic-doc-editor"
                      />
                    ) : detail?.livingDoc ? (
                      <div className="dd-tp-doc-md">
                        <ReadingTools title={detail.title} text={detail.livingDoc} />
                        <MarkdownBody content={detail.livingDoc} />
                      </div>
                    ) : (
                      <div className="dd-tp-hint">
                        活文档是这个专题「当前最好的理解」。添加资料并对话几轮后，点「AI 演进更新活文档」，它会吸收新资料与对话持续迭代。
                      </div>
                    )}
                  </div>
                )}
              </div>
            </section>

            {/* 右栏：持久化多轮对话 */}
            <section className="dd-tp-right">
              <div className="dd-tp-chat-head">
                <span className="dd-tp-chat-title">专题对话</span>
                <span className="dd-tp-muted">基于 {sources.length} 份资料</span>
                <div style={{ flex: 1 }} />
                {threads.length > 1 && (
                  <select
                    className="dd-tp-thread-select"
                    value={threadId ?? ""}
                    onChange={(e) => applyThread(threads.find((t) => t.id === e.target.value))}
                    aria-label="历史会话"
                  >
                    {!threadId && <option value="">新对话</option>}
                    {threads.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.title || "未命名会话"} · {fmtDate(t.updatedAt)}
                      </option>
                    ))}
                  </select>
                )}
                <Button size="sm" variant="ghost" icon={<MessageSquarePlus size={13} />} onClick={newThread} data-testid="topic-new-thread">
                  新对话
                </Button>
              </div>

              <div className="dd-tp-chat-scroll" data-testid="topic-chat">
                {messages.length === 0 && !streaming ? (
                  <div className="dd-tp-chat-empty">
                    <div>围绕本专题全部资料提问，回答会标注出自哪一讲、哪一章。</div>
                    {["这些资料之间的共识与分歧是什么？", "帮我提炼可以直接用在工作中的 3 个方法", "我目前的理解还缺哪些关键拼图？"].map((s) => (
                      <button key={s} type="button" className="dd-tp-chip" onClick={() => setInput(s)}>
                        {s}
                      </button>
                    ))}
                  </div>
                ) : (
                  <>
                    {messages.map((m, i) => (
                      <div key={i} className={`dd-tp-msg dd-tp-msg--${m.role === "user" ? "user" : "ai"}`}>
                        {m.role === "user" ? (
                          <div className="dd-tp-bubble">{m.content}</div>
                        ) : (
                          <>
                            <div className="dd-tp-answer">
                              <MarkdownBody content={m.content} />
                            </div>
                            {renderCites(m.citations)}
                          </>
                        )}
                      </div>
                    ))}
                    {streaming && (
                      <div className="dd-tp-msg dd-tp-msg--ai">
                        {streamCites.length > 0 && (
                          <div className="dd-tp-muted" style={{ fontSize: 11.5 }}>
                            已检索 {streamCites.length} 处资料原文
                          </div>
                        )}
                        <div className="dd-tp-answer">
                          {streamText ? <MarkdownBody content={streamText} streaming /> : <Spinner size={13} label="正在研读资料…" />}
                        </div>
                        {renderCites(streamCites)}
                      </div>
                    )}
                  </>
                )}
                <div ref={chatEndRef} />
              </div>

              <div className="dd-tp-composer">
                {chatError && (
                  <div
                    style={{
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "space-between",
                      gap: 8,
                      padding: "6px 8px",
                      marginBottom: 6,
                      borderRadius: 7,
                      border: "1px solid var(--border)",
                      background: "var(--list)",
                      fontSize: 12,
                      color: "var(--accent)",
                    }}
                    role="alert"
                  >
                    <span>{chatError}</span>
                    {chatErrorGuidance && (
                      <Button
                        size="sm"
                        variant="secondary"
                        icon={<SettingsIcon size={12} />}
                        onClick={() => navigate({ view: "settings", tab: chatErrorGuidance.section })}
                      >
                        {chatErrorGuidance.ctaLabel}
                      </Button>
                    )}
                  </div>
                )}
                <textarea
                  rows={3}
                  value={input}
                  placeholder={sources.length === 0 ? "先在资料篮里添加资料再提问" : "就本专题追问…"}
                  disabled={sources.length === 0 && messages.length === 0}
                  onChange={(e) => setInput(e.target.value)}
                  onKeyDown={onInputKey}
                  data-testid="topic-chat-input"
                />
                <div className="dd-tp-composer-foot">
                  <div style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                    <VoiceDictateButton
                      onTranscript={(t) =>
                        setInput((prev) => (prev.trim() ? `${prev.trimEnd()} ${t}` : t))
                      }
                      disabled={streaming || (sources.length === 0 && messages.length === 0)}
                      size="sm"
                    />
                    <span className="dd-tp-muted">{formatShortcut("Enter")} 发送</span>
                  </div>
                  {streaming ? (
                    <Button size="sm" variant="secondary" icon={<Square size={11} />} onClick={stop}>
                      停止
                    </Button>
                  ) : (
                    <Button
                      size="sm"
                      variant="primary"
                      icon={<Send size={12} />}
                      disabled={!input.trim()}
                      onClick={() => void send()}
                      data-testid="topic-chat-send"
                    >
                      发送
                    </Button>
                  )}
                </div>
              </div>
            </section>
          </>
        )}
      </div>

      <AddSourcesDialog
        open={pickerOpen}
        onClose={() => setPickerOpen(false)}
        existing={existingKeys}
        search={(q) => apiRef.current.searchSources(q)}
        onConfirm={addSources}
      />
    </div>
  );
}

export default TopicsView;

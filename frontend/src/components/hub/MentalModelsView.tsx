import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowUpRight,
  BookmarkPlus,
  Brain,
  Compass,
  ListChecks,
  Pencil,
  Plus,
  Search,
  Sparkles,
  Square,
  Trash2,
  Wand2,
} from "lucide-react";
import { api, type ActionItem, type LessonKind } from "../../api/client";
import {
  learnApi,
  type DiagnoseHandlers,
  type DiagnoseModelRef,
  type DiagnoseReq,
  type ExtractModelsReq,
  type ExtractModelsResp,
  type MentalModel,
  type MentalModelInput,
} from "../../api/learnApi";
import { useAppStore } from "../../stores/app";
import { formatShortcut } from "../../utils/platform";
import { Button, Dialog, EmptyState, Spinner } from "../common";
import { MarkdownBody } from "../companion/markdown";
import "./modelsVault.css";

export interface MentalModelsApi {
  models: (q?: { q?: string; category?: string }) => Promise<{ models: MentalModel[]; categories?: string[] }>;
  createModel: (body: MentalModelInput) => Promise<MentalModel>;
  updateModel: (id: string, body: Partial<MentalModelInput>) => Promise<MentalModel>;
  deleteModel: (id: string) => Promise<unknown>;
  extractModels: (body: ExtractModelsReq) => Promise<ExtractModelsResp>;
  diagnoseModels: (body: DiagnoseReq, handlers: DiagnoseHandlers, signal?: AbortSignal) => Promise<string>;
}

export interface DiagnosisSavePayload {
  dilemma: string;
  report: string;
  models: DiagnoseModelRef[];
}

export interface MentalModelsViewProps {
  api?: Partial<MentalModelsApi>;
  /** 点击来源课程直达（默认跳转原讲或课程） */
  onOpenSource?: (m: MentalModel) => void;
  /** 诊断报告存为知识本笔记（默认写入划线笔记） */
  onSaveNote?: (p: DiagnosisSavePayload) => Promise<void>;
  /** 诊断报告转为行动清单（默认逐条 api.createAction） */
  onCreateActions?: (texts: string[], p: DiagnosisSavePayload) => Promise<number>;
  initialTab?: "vault" | "diagnose";
}

const defaultModelsApi: MentalModelsApi = {
  models: (q) => learnApi.models(q),
  createModel: learnApi.createModel,
  updateModel: learnApi.updateModel,
  deleteModel: learnApi.deleteModel,
  extractModels: learnApi.extractModels,
  diagnoseModels: learnApi.diagnoseModels,
};

const MAX_PICK = 6;

/** 从诊断报告 Markdown 中提取可执行的行动项（导出以便单测） */
export function extractActionLines(markdown: string, limit = 8): string[] {
  const lines = (markdown || "").replace(/\r\n?/g, "\n").split("\n");
  const clean = (s: string) =>
    s
      .replace(/^\s*(?:[-*+]|\d+[.、)])\s*/, "")
      .replace(/^\[[ xX]\]\s*/, "")
      .replace(/\*\*/g, "")
      .trim();
  // 1) 显式待办 - [ ]
  const todos = lines.filter((l) => /^\s*[-*+]\s*\[[ xX]\]\s+/.test(l)).map(clean).filter(Boolean);
  if (todos.length) return todos.slice(0, limit);
  // 2) 「行动」小节下的列表项
  const out: string[] = [];
  let inAction = false;
  for (const l of lines) {
    if (/^\s*#{1,6}\s/.test(l)) {
      inAction = /行动|下一步|建议|执行|action/i.test(l);
      continue;
    }
    if (inAction && /^\s*(?:[-*+]|\d+[.、)])\s+/.test(l)) {
      const t = clean(l);
      if (t) out.push(t);
    }
  }
  return out.slice(0, limit);
}

function emptyDraft(): MentalModelInput {
  return { name: "", category: "", summary: "", boundaries: "", pitfalls: "", myCases: "" };
}

/* ───────────────────────── 模型编辑弹窗 ───────────────────────── */

function ModelEditorDialog({
  open,
  initial,
  categories,
  onClose,
  onSubmit,
}: {
  open: boolean;
  initial: MentalModel | null;
  categories: string[];
  onClose: () => void;
  onSubmit: (draft: MentalModelInput) => Promise<void>;
}) {
  const [draft, setDraft] = useState<MentalModelInput>(emptyDraft());
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) return;
    setDraft(
      initial
        ? {
            name: initial.name,
            category: initial.category,
            summary: initial.summary,
            boundaries: initial.boundaries,
            pitfalls: initial.pitfalls,
            myCases: initial.myCases,
          }
        : emptyDraft(),
    );
  }, [open, initial]);

  const set = (k: keyof MentalModelInput) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
    setDraft((d) => ({ ...d, [k]: e.target.value }));

  const submit = async () => {
    if (!draft.name.trim()) return;
    setSaving(true);
    try {
      await onSubmit({ ...draft, name: draft.name.trim(), category: (draft.category || "").trim() });
      onClose();
    } catch {
      /* 父组件已 toast */
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      busy={saving}
      width={600}
      title={initial ? "编辑思维模型" : "新建思维模型"}
      subtitle="用自己的话写下定义、边界与误区，才真正变成你的工具"
      footer={
        <>
          <span />
          <Button
            variant="primary"
            size="sm"
            loading={saving}
            disabled={!draft.name.trim()}
            onClick={() => void submit()}
            data-testid="model-editor-save"
          >
            保存
          </Button>
        </>
      }
    >
      <div className="dd-mv-form">
        <div className="dd-mv-form-row">
          <label className="dd-mv-field">
            <span>模型名称</span>
            <input value={draft.name} onChange={set("name")} placeholder="如：第一性原理" data-testid="model-editor-name" autoFocus />
          </label>
          <label className="dd-mv-field" style={{ maxWidth: 200 }}>
            <span>分类</span>
            <input value={draft.category ?? ""} onChange={set("category")} placeholder="如：决策 / 投资" list="dd-mv-cats" />
            <datalist id="dd-mv-cats">
              {categories.map((c) => (
                <option key={c} value={c} />
              ))}
            </datalist>
          </label>
        </div>
        <label className="dd-mv-field">
          <span>核心定义</span>
          <textarea rows={3} value={draft.summary ?? ""} onChange={set("summary")} placeholder="一句话说清它是什么、解决什么问题" />
        </label>
        <label className="dd-mv-field">
          <span>适用边界</span>
          <textarea rows={2} value={draft.boundaries ?? ""} onChange={set("boundaries")} placeholder="在什么条件下成立，什么情况下失效" />
        </label>
        <label className="dd-mv-field">
          <span>常见误区</span>
          <textarea rows={2} value={draft.pitfalls ?? ""} onChange={set("pitfalls")} placeholder="最容易怎么用错" />
        </label>
        <label className="dd-mv-field">
          <span>我的实战案例</span>
          <textarea rows={3} value={draft.myCases ?? ""} onChange={set("myCases")} placeholder="我在工作/生活中用它做过什么判断" />
        </label>
      </div>
    </Dialog>
  );
}

/* ───────────────────────── AI 抽取弹窗 ───────────────────────── */

function ExtractDialog({
  open,
  onClose,
  extract,
  onImport,
}: {
  open: boolean;
  onClose: () => void;
  extract: () => Promise<ExtractModelsResp>;
  onImport: (picked: MentalModelInput[]) => Promise<void>;
}) {
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [cands, setCands] = useState<MentalModelInput[]>([]);
  const [fallback, setFallback] = useState(false);
  const [checked, setChecked] = useState<Set<number>>(() => new Set());
  const [importing, setImporting] = useState(false);
  const extractRef = useRef(extract);
  extractRef.current = extract;

  const run = useCallback(async () => {
    setLoading(true);
    setError(null);
    setCands([]);
    try {
      const r = await extractRef.current();
      const list = r?.candidates ?? [];
      setCands(list);
      setFallback(Boolean(r?.isFallback));
      setChecked(new Set(list.map((_, i) => i)));
    } catch (e) {
      setError((e as Error).message || "抽取失败");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (open) void run();
  }, [open, run]);

  const toggle = (i: number) =>
    setChecked((s) => {
      const n = new Set(s);
      if (n.has(i)) n.delete(i);
      else n.add(i);
      return n;
    });

  const doImport = async () => {
    const picked = cands.filter((_, i) => checked.has(i));
    if (!picked.length) return;
    setImporting(true);
    try {
      await onImport(picked);
      onClose();
    } finally {
      setImporting(false);
    }
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      busy={importing}
      width={640}
      title="AI 从近期划线抽取思维模型"
      subtitle={fallback ? "未配置 AI 模型，以下为本地划重点兜底候选" : "预览候选，勾选后一键入库，入库后可再编辑成自己的话"}
      footer={
        <>
          <Button size="sm" variant="ghost" icon={<Sparkles size={12} />} disabled={loading} onClick={() => void run()}>
            重新抽取
          </Button>
          <Button
            size="sm"
            variant="primary"
            loading={importing}
            disabled={loading || checked.size === 0}
            onClick={() => void doImport()}
            data-testid="model-extract-import"
          >
            批量入库（{checked.size}）
          </Button>
        </>
      }
    >
      {loading ? (
        <div className="dd-mv-center">
          <Spinner size={14} label="正在从你的划线里提炼可复用的思维模型…" />
        </div>
      ) : error ? (
        <EmptyState compact title="抽取失败" description={error} />
      ) : cands.length === 0 ? (
        <EmptyState compact title="暂时没有可抽取的模型" description="多划几条线、写几句笔记后再来试试" />
      ) : (
        <div className="dd-mv-cands" data-testid="model-extract-candidates">
          {cands.map((c, i) => (
            <label key={i} className={`dd-mv-cand ${checked.has(i) ? "is-checked" : ""}`}>
              <input type="checkbox" checked={checked.has(i)} onChange={() => toggle(i)} />
              <div className="dd-mv-cand-main">
                <div className="dd-mv-cand-title">
                  {c.name}
                  {c.category ? <span className="dd-mv-cat">{c.category}</span> : null}
                </div>
                {c.summary ? <div className="dd-mv-cand-text">{c.summary}</div> : null}
                {c.boundaries ? <div className="dd-mv-cand-sub">边界：{c.boundaries}</div> : null}
                {c.sourceProductTitle ? <div className="dd-mv-cand-sub">来源：{c.sourceProductTitle}</div> : null}
              </div>
            </label>
          ))}
        </div>
      )}
    </Dialog>
  );
}

/* ───────────────────────── 主视图 ───────────────────────── */

/**
 * 「思维模型库 & 决策诊断台」：把课里学到的框架沉淀成个人工具箱，并用它们诊断真实难题。
 */
export function MentalModelsView({
  api: apiOverride,
  onOpenSource,
  onSaveNote,
  onCreateActions,
  initialTab = "vault",
}: MentalModelsViewProps = {}) {
  const toast = useAppStore((s) => s.toast);
  const navigate = useAppStore((s) => s.navigate);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);

  const apiRef = useRef<MentalModelsApi>({ ...defaultModelsApi, ...apiOverride });
  apiRef.current = { ...defaultModelsApi, ...apiOverride };

  const [tab, setTab] = useState<"vault" | "diagnose">(initialTab);
  const [models, setModels] = useState<MentalModel[]>([]);
  const [loading, setLoading] = useState(true);
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState("");

  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<MentalModel | null>(null);
  const [extractOpen, setExtractOpen] = useState(false);

  // 诊断台
  const [dilemma, setDilemma] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  const [pickQuery, setPickQuery] = useState("");
  const [diagnosing, setDiagnosing] = useState(false);
  const [report, setReport] = useState("");
  const [usedModels, setUsedModels] = useState<DiagnoseModelRef[]>([]);
  const [askedDilemma, setAskedDilemma] = useState("");
  const [savingNote, setSavingNote] = useState(false);
  const [savingActions, setSavingActions] = useState(false);
  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => () => abortRef.current?.abort(), []);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const r = await apiRef.current.models({});
      setModels(r?.models ?? []);
    } catch (e) {
      toast((e as Error).message || "读取思维模型失败", "error");
    } finally {
      setLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    void load();
  }, [load]);

  const categories = useMemo(() => {
    const set = new Set<string>();
    models.forEach((m) => m.category && set.add(m.category));
    return Array.from(set).sort((a, b) => a.localeCompare(b, "zh-CN"));
  }, [models]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return models.filter((m) => {
      if (category && m.category !== category) return false;
      if (!q) return true;
      return `${m.name} ${m.summary} ${m.category} ${m.sourceProductTitle} ${m.myCases}`.toLowerCase().includes(q);
    });
  }, [models, query, category]);

  /* —— CRUD —— */
  const submitModel = async (draft: MentalModelInput) => {
    try {
      if (editing) {
        const m = await apiRef.current.updateModel(editing.id, draft);
        setModels((list) => list.map((x) => (x.id === m.id ? m : x)));
        toast("已更新思维模型", "success");
      } else {
        const m = await apiRef.current.createModel(draft);
        setModels((list) => [m, ...list]);
        toast("已加入思维模型库", "success");
      }
    } catch (e) {
      toast((e as Error).message || "保存失败", "error");
      throw e;
    }
  };

  const removeModel = async (m: MentalModel) => {
    if (!window.confirm(`删除思维模型「${m.name}」？`)) return;
    try {
      await apiRef.current.deleteModel(m.id);
      setModels((list) => list.filter((x) => x.id !== m.id));
      setPicked((p) => p.filter((id) => id !== m.id));
    } catch (e) {
      toast((e as Error).message || "删除失败", "error");
    }
  };

  const importCandidates = async (cands: MentalModelInput[]) => {
    let ok = 0;
    const created: MentalModel[] = [];
    for (const c of cands) {
      try {
        created.push(await apiRef.current.createModel(c));
        ok++;
      } catch {
        /* 单条失败继续 */
      }
    }
    if (created.length) setModels((list) => [...created, ...list]);
    toast(ok === cands.length ? `已入库 ${ok} 个思维模型` : `入库 ${ok}/${cands.length} 个，部分失败`, ok ? "success" : "error");
  };

  const openSource = (m: MentalModel) => {
    if (onOpenSource) return onOpenSource(m);
    if (m.sourceLessonKind === "ebook") {
      navigate({
        view: "ebookReader",
        enid: m.sourceProductEnid,
        chapterId: m.sourceLessonEnid || undefined,
      });
      return;
    }
    if (m.sourceLessonEnid) {
      const kind: LessonKind = m.sourceLessonKind === "odob" ? "odob" : "course";
      navigate({ view: "lesson", kind, enid: m.sourceLessonEnid, productEnid: m.sourceProductEnid });
      return;
    }
    if (m.sourceProductEnid) navigate({ view: "course", enid: m.sourceProductEnid });
  };

  /* —— 诊断 —— */
  const togglePick = (id: string) =>
    setPicked((p) => {
      if (p.includes(id)) return p.filter((x) => x !== id);
      if (p.length >= MAX_PICK) {
        toast(`最多手动选择 ${MAX_PICK} 个模型`, "info");
        return p;
      }
      return [...p, id];
    });

  const runDiagnose = async () => {
    const d = dilemma.trim();
    if (!d || diagnosing) return;
    abortRef.current?.abort();
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    setDiagnosing(true);
    setReport("");
    setUsedModels(picked.map((id) => models.find((m) => m.id === id)).filter(Boolean) as MentalModel[]);
    setAskedDilemma(d);
    try {
      await apiRef.current.diagnoseModels(
        { dilemma: d, modelIds: picked.length ? picked : undefined },
        {
          onModels: (ms) => {
            setUsedModels(ms);
            const used = new Set(ms.map((m) => m.id));
            setModels((list) => list.map((m) => (used.has(m.id) ? { ...m, useCount: (m.useCount || 0) + 1 } : m)));
          },
          onDelta: (_delta, full) => setReport(full),
        },
        ctrl.signal,
      );
    } catch (e) {
      if ((e as Error).name !== "AbortError") toast((e as Error).message || "诊断失败", "error");
    } finally {
      if (abortRef.current === ctrl) abortRef.current = null;
      setDiagnosing(false);
    }
  };

  const stopDiagnose = () => {
    abortRef.current?.abort();
    abortRef.current = null;
    setDiagnosing(false);
  };

  const payload = (): DiagnosisSavePayload => ({ dilemma: askedDilemma, report, models: usedModels });

  const saveNote = async () => {
    if (!report) return;
    setSavingNote(true);
    try {
      if (onSaveNote) await onSaveNote(payload());
      else {
        await api.createHighlight({
          productEnid: "mental-models",
          productTitle: "思维模型 · 决策诊断",
          lessonKind: "course",
          lessonEnid: `diagnose-${Date.now()}`,
          lessonTitle: `决策诊断：${askedDilemma.slice(0, 40)}`,
          author: usedModels.map((m) => m.name).join(" / ") || "思维模型库",
          blockIndex: 0,
          startOffset: 0,
          endOffset: 0,
          text: askedDilemma,
          note: report,
          color: "indigo",
          isQuote: false,
          audioTime: -1,
        });
        bumpHighlights();
      }
      toast("已存为知识本笔记", "success");
    } catch (e) {
      toast((e as Error).message || "保存失败", "error");
    } finally {
      setSavingNote(false);
    }
  };

  const toActions = async () => {
    if (!report) return;
    const texts = extractActionLines(report);
    if (!texts.length) {
      toast("报告里没有识别到明确的行动项，可手动在知识本里添加", "info");
      return;
    }
    setSavingActions(true);
    try {
      let n = 0;
      if (onCreateActions) n = await onCreateActions(texts, payload());
      else {
        const results: ActionItem[] = [];
        for (const text of texts) {
          try {
            results.push(
              await api.createAction({ text, productEnid: "mental-models", productTitle: "思维模型 · 决策诊断", lessonTitle: askedDilemma.slice(0, 60) }),
            );
          } catch {
            /* 单条失败继续 */
          }
        }
        n = results.length;
      }
      toast(`已转为 ${n} 条行动，可在知识本 · 行动清单跟进`, n ? "success" : "error");
    } catch (e) {
      toast((e as Error).message || "转行动失败", "error");
    } finally {
      setSavingActions(false);
    }
  };

  const pickable = useMemo(() => {
    const q = pickQuery.trim().toLowerCase();
    const list = q ? models.filter((m) => `${m.name} ${m.category}`.toLowerCase().includes(q)) : models;
    return list.slice().sort((a, b) => Number(picked.includes(b.id)) - Number(picked.includes(a.id)) || (b.useCount || 0) - (a.useCount || 0));
  }, [models, pickQuery, picked]);

  return (
    <div className="dd-mv-shell" data-testid="mental-models-view">
      <header className="sip-topbar wails-drag dd-mv-topbar">
        <Brain size={15} style={{ color: "var(--accent)" }} />
        <span className="dd-mv-topbar-title">思维模型</span>
        <div className="dd-mv-seg" role="tablist">
          <button
            type="button"
            role="tab"
            aria-selected={tab === "vault"}
            className={`dd-mv-seg-tab ${tab === "vault" ? "is-active" : ""}`}
            onClick={() => setTab("vault")}
            data-testid="models-tab-vault"
          >
            我的模型库
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === "diagnose"}
            className={`dd-mv-seg-tab ${tab === "diagnose" ? "is-active" : ""}`}
            onClick={() => setTab("diagnose")}
            data-testid="models-tab-diagnose"
          >
            决策诊断台
          </button>
        </div>
        <div style={{ flex: 1 }} />
        <Button
          size="sm"
          variant="ghost"
          icon={<Plus size={13} />}
          onClick={() => {
            setEditing(null);
            setEditorOpen(true);
          }}
          data-testid="models-new-btn"
        >
          手动新建模型
        </Button>
        <Button size="sm" variant="secondary" icon={<Wand2 size={12} />} onClick={() => setExtractOpen(true)} data-testid="models-extract-btn">
          AI 从近期划线抽取
        </Button>
      </header>

      {tab === "vault" ? (
        <div className="dd-mv-scroll">
          <div className="dd-mv-inner">
            <div className="dd-mv-toolbar">
              <div className="dd-mv-search">
                <Search size={13} />
                <input value={query} placeholder="搜索模型、定义、案例或来源课程" onChange={(e) => setQuery(e.target.value)} />
              </div>
              <span className="dd-mv-muted">{models.length} 个模型</span>
            </div>
            {categories.length > 0 && (
              <div className="dd-mv-chips">
                <button type="button" className={`dd-mv-chip ${!category ? "is-active" : ""}`} onClick={() => setCategory("")}>
                  全部
                </button>
                {categories.map((c) => (
                  <button
                    key={c}
                    type="button"
                    className={`dd-mv-chip ${category === c ? "is-active" : ""}`}
                    onClick={() => setCategory(category === c ? "" : c)}
                  >
                    {c}
                  </button>
                ))}
              </div>
            )}

            {loading ? (
              <div className="dd-mv-center">
                <Spinner size={14} label="加载中" />
              </div>
            ) : filtered.length === 0 ? (
              <EmptyState
                title={models.length ? "没有匹配的模型" : "思维模型库还是空的"}
                description={
                  models.length
                    ? "换个关键词或分类试试"
                    : "课程里最值钱的是可迁移的思维框架。让 AI 从你的划线里抽取，或手动写下一个你常用的模型。"
                }
                action={
                  models.length ? undefined : (
                    <Button size="sm" variant="primary" icon={<Wand2 size={12} />} onClick={() => setExtractOpen(true)}>
                      AI 从近期划线抽取
                    </Button>
                  )
                }
              />
            ) : (
              <div className="dd-mv-grid" data-testid="models-grid">
                {filtered.map((m) => (
                  <article key={m.id} className="dd-mv-card" data-testid={`model-card-${m.id}`}>
                    <div className="dd-mv-card-head">
                      <h3 className="dd-mv-card-title">{m.name}</h3>
                      {m.category ? <span className="dd-mv-cat">{m.category}</span> : null}
                      <div style={{ flex: 1 }} />
                      <button
                        type="button"
                        className="dd-mv-icon-btn"
                        aria-label="编辑"
                        onClick={() => {
                          setEditing(m);
                          setEditorOpen(true);
                        }}
                      >
                        <Pencil size={12} />
                      </button>
                      <button type="button" className="dd-mv-icon-btn is-danger" aria-label="删除" onClick={() => void removeModel(m)}>
                        <Trash2 size={12} />
                      </button>
                    </div>
                    {m.summary ? <p className="dd-mv-summary">{m.summary}</p> : null}
                    <dl className="dd-mv-dl">
                      {m.boundaries ? (
                        <>
                          <dt>适用边界</dt>
                          <dd>{m.boundaries}</dd>
                        </>
                      ) : null}
                      {m.pitfalls ? (
                        <>
                          <dt>常见误区</dt>
                          <dd>{m.pitfalls}</dd>
                        </>
                      ) : null}
                      {m.myCases ? (
                        <>
                          <dt>我的实战</dt>
                          <dd>{m.myCases}</dd>
                        </>
                      ) : null}
                    </dl>
                    <div className="dd-mv-card-foot">
                      {m.sourceProductTitle || m.sourceLessonTitle ? (
                        <button type="button" className="dd-mv-source" onClick={() => openSource(m)} title="打开来源">
                          <ArrowUpRight size={12} />
                          <span>{[m.sourceProductTitle, m.sourceLessonTitle].filter(Boolean).join(" · ")}</span>
                        </button>
                      ) : (
                        <span className="dd-mv-muted">自建模型</span>
                      )}
                      <span className="dd-mv-muted">用过 {m.useCount || 0} 次</span>
                    </div>
                  </article>
                ))}
              </div>
            )}
          </div>
        </div>
      ) : (
        <div className="dd-mv-scroll">
          <div className="dd-mv-inner dd-mv-diag">
            <div className="dd-mv-composer">
              <div className="dd-mv-composer-label">
                <Compass size={14} />
                你当下面临的真实难题
              </div>
              <textarea
                rows={4}
                value={dilemma}
                placeholder="例如：手上有两个 offer，一个大厂稳定、一个创业公司期权多，我 35 岁，有房贷，该怎么选？"
                onChange={(e) => setDilemma(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && !e.nativeEvent.isComposing) {
                    e.preventDefault();
                    void runDiagnose();
                  }
                }}
                data-testid="diagnose-input"
              />
              <div className="dd-mv-composer-label dd-mv-composer-label--sub">
                选择思维模型（可选，最多 {MAX_PICK} 个；留空则按相关性自动匹配你的模型库）
                {picked.length > 0 && (
                  <button type="button" className="dd-mv-link" onClick={() => setPicked([])}>
                    清空
                  </button>
                )}
              </div>
              {models.length > 8 && (
                <div className="dd-mv-search dd-mv-search--sm">
                  <Search size={12} />
                  <input value={pickQuery} placeholder="筛选模型" onChange={(e) => setPickQuery(e.target.value)} />
                </div>
              )}
              <div className="dd-mv-chips dd-mv-pick" data-testid="diagnose-model-picker">
                {models.length === 0 ? (
                  <span className="dd-mv-muted">模型库为空，诊断时将使用通用思维框架</span>
                ) : (
                  pickable.slice(0, 40).map((m) => (
                    <button
                      key={m.id}
                      type="button"
                      className={`dd-mv-chip ${picked.includes(m.id) ? "is-active" : ""}`}
                      aria-pressed={picked.includes(m.id)}
                      onClick={() => togglePick(m.id)}
                    >
                      {m.name}
                    </button>
                  ))
                )}
              </div>
              <div className="dd-mv-composer-foot">
                <span className="dd-mv-muted">{formatShortcut("Enter")} 开始诊断</span>
                {diagnosing ? (
                  <Button size="sm" variant="secondary" icon={<Square size={11} />} onClick={stopDiagnose}>
                    停止
                  </Button>
                ) : (
                  <Button
                    size="sm"
                    variant="primary"
                    icon={<Sparkles size={12} />}
                    disabled={!dilemma.trim()}
                    onClick={() => void runDiagnose()}
                    data-testid="diagnose-run"
                  >
                    开始多模型诊断
                  </Button>
                )}
              </div>
            </div>

            {(diagnosing || report) && (
              <section className="dd-mv-report" data-testid="diagnose-report">
                <div className="dd-mv-report-head">
                  <span className="dd-mv-report-title">诊断报告</span>
                  {usedModels.length > 0 && (
                    <div className="dd-mv-chips">
                      {usedModels.map((m) => (
                        <span key={m.id} className="dd-mv-chip is-static">
                          {m.name}
                        </span>
                      ))}
                    </div>
                  )}
                </div>
                <div className="dd-mv-report-body">
                  {report ? <MarkdownBody content={report} streaming={diagnosing} /> : <Spinner size={13} label="正在调用你的思维模型逐一剖析…" />}
                </div>
                {!diagnosing && report && (
                  <div className="dd-mv-report-foot">
                    <Button size="sm" variant="secondary" icon={<BookmarkPlus size={12} />} loading={savingNote} onClick={() => void saveNote()} data-testid="diagnose-save-note">
                      存为知识本笔记
                    </Button>
                    <Button size="sm" variant="secondary" icon={<ListChecks size={12} />} loading={savingActions} onClick={() => void toActions()} data-testid="diagnose-to-actions">
                      转为行动清单
                    </Button>
                  </div>
                )}
              </section>
            )}
          </div>
        </div>
      )}

      <ModelEditorDialog
        open={editorOpen}
        initial={editing}
        categories={categories}
        onClose={() => setEditorOpen(false)}
        onSubmit={submitModel}
      />
      <ExtractDialog
        open={extractOpen}
        onClose={() => setExtractOpen(false)}
        extract={() => apiRef.current.extractModels({ sourceType: "highlights" })}
        onImport={importCandidates}
      />
    </div>
  );
}

export default MentalModelsView;

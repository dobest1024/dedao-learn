import React, { useEffect, useMemo, useState } from "react";
import {
  ChevronDown,
  ChevronUp,
  PenLine,
  Plus,
  RotateCcw,
  Search,
  Trash2,
  X,
  Zap,
} from "lucide-react";
import { useAppStore } from "../../stores/app";
import { Button, EmptyState } from "../common";
import "./settingsAi.css";
import "./brainPanels.css";

export type QuickPromptScope = "all" | "course" | "odob" | "ebook";

export interface QuickPromptItem {
  id: string;
  title: string;
  slash?: string;
  category?: string;
  scope: QuickPromptScope;
  body: string;
  builtin?: boolean;
  sortOrder?: number;
}

export const QUICK_PROMPT_SCOPES: { id: QuickPromptScope; label: string }[] = [
  { id: "all", label: "全场景" },
  { id: "course", label: "课程" },
  { id: "odob", label: "听书" },
  { id: "ebook", label: "电子书" },
];

export const DEFAULT_QUICK_PROMPTS: QuickPromptItem[] = [
  {
    id: "builtin-flaws",
    title: "找漏洞与前提",
    slash: "找漏洞",
    category: "批判思考",
    scope: "all",
    body: "请帮我审视本讲的核心论证，指出可能隐含的前提假设、逻辑漏洞与适用边界。",
    builtin: true,
  },
  {
    id: "builtin-action",
    title: "转化为行动清单",
    slash: "行动化",
    category: "行动落地",
    scope: "all",
    body: "结合我的学习画像（MEMORY.md），把本讲方法翻译成我本周可执行的 3 条具体动作。",
    builtin: true,
  },
  {
    id: "builtin-analogy",
    title: "用生活类比讲透",
    slash: "类比",
    category: "精读拆解",
    scope: "all",
    body: "请用 2 个贴近日常工作与生活的具体类比，重新解释本讲最抽象的核心概念。",
    builtin: true,
  },
  {
    id: "builtin-feynman",
    title: "费曼追问检验",
    slash: "费曼",
    category: "主动回忆",
    scope: "all",
    body: "请不要直接总结，而是围绕本讲最关键的 2 个判断向我提问，等我回答后再点评我的盲区。",
    builtin: true,
  },
  {
    id: "builtin-distill",
    title: "三句话精炼卡片",
    slash: "精炼",
    category: "精读拆解",
    scope: "all",
    body: "请把本讲压缩成 3 句话：核心结论、关键依据、以及最值得记住的一条启发。",
    builtin: true,
  },
  {
    id: "builtin-counter",
    title: "寻找反方视角",
    slash: "反方",
    category: "批判思考",
    scope: "all",
    body: "站在严谨的反方学者立场，针对本讲主观点给出最有力的质疑与反例。",
    builtin: true,
  },
];

export interface QuickPromptsResponse {
  prompts: QuickPromptItem[];
}

export interface SettingsQuickPromptsProps {
  /** 外部受控列表（可选） */
  initialItems?: QuickPromptItem[];
  /** 加载快捷指令（接入阶段绑定 api.aiQuickPrompts） */
  loadPrompts?: () => Promise<QuickPromptItem[] | QuickPromptsResponse>;
  /** 持久化完整列表（接入阶段绑定 api.saveAiQuickPrompts） */
  savePrompts?: (items: QuickPromptItem[]) => Promise<QuickPromptItem[] | QuickPromptsResponse | void>;
  /** 恢复默认（接入阶段绑定 PUT /api/ai/quick-prompts {reset:true}） */
  resetPrompts?: () => Promise<QuickPromptItem[] | QuickPromptsResponse>;
}

function unwrapPrompts(res: QuickPromptItem[] | QuickPromptsResponse | void): QuickPromptItem[] | null {
  if (Array.isArray(res)) return res;
  if (res && Array.isArray(res.prompts)) return res.prompts;
  return null;
}

const SCOPE_LABEL: Record<QuickPromptScope, string> = {
  all: "全场景",
  course: "课程",
  odob: "听书",
  ebook: "电子书",
};

function normalizeSlash(raw: string): string | undefined {
  const clean = raw.trim().replace(/^\/+/, "");
  return clean || undefined;
}

/**
 * 自定义 `/` 快捷指令管理面板（参考 Sip SettingsQuickPrompts）。
 * 支持按分类/适用范围/关键词筛选，新建、编辑、删除确认、上移下移与恢复默认。
 */
export function SettingsQuickPrompts({
  initialItems,
  loadPrompts,
  savePrompts,
  resetPrompts,
}: SettingsQuickPromptsProps = {}) {
  const toast = useAppStore((s) => s.toast);

  const [items, setItems] = useState<QuickPromptItem[]>(() =>
    initialItems ? [...initialItems] : [...DEFAULT_QUICK_PROMPTS],
  );
  const [query, setQuery] = useState("");
  const [activeCat, setActiveCat] = useState<string>("all");
  const [activeScope, setActiveScope] = useState<QuickPromptScope | "all_filter">("all_filter");

  const [editorOpen, setEditorOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [draftTitle, setDraftTitle] = useState("");
  const [draftSlash, setDraftSlash] = useState("");
  const [draftCategory, setDraftCategory] = useState("");
  const [draftScope, setDraftScope] = useState<QuickPromptScope>("all");
  const [draftBody, setDraftBody] = useState("");
  const [draftBuiltin, setDraftBuiltin] = useState(false);

  const [saving, setSaving] = useState(false);
  const [resetting, setResetting] = useState(false);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);

  useEffect(() => {
    if (!loadPrompts) return;
    let alive = true;
    void loadPrompts()
      .then((res) => {
        const list = unwrapPrompts(res);
        if (alive && list) setItems(list);
      })
      .catch((err) => {
        if (alive) toast(`读取快捷指令失败：${(err as Error).message || "请求异常"}`, "error");
      });
    return () => {
      alive = false;
    };
  }, [loadPrompts, toast]);

  const categories = useMemo(() => {
    const set = new Set<string>();
    for (const it of items) {
      const c = it.category?.trim();
      if (c) set.add(c);
    }
    return Array.from(set);
  }, [items]);

  const visibleItems = useMemo(() => {
    const q = query.trim().toLowerCase();
    return items.filter((it) => {
      if (activeCat !== "all" && (it.category?.trim() || "") !== activeCat) return false;
      if (activeScope !== "all_filter" && it.scope !== activeScope) return false;
      if (!q) return true;
      return (
        it.title.toLowerCase().includes(q) ||
        (it.slash ?? "").toLowerCase().includes(q) ||
        (it.category ?? "").toLowerCase().includes(q) ||
        it.body.toLowerCase().includes(q)
      );
    });
  }, [items, activeCat, activeScope, query]);

  const persist = async (next: QuickPromptItem[]): Promise<QuickPromptItem[]> => {
    const ordered = next.map((it, idx) => ({ ...it, sortOrder: idx }));
    if (savePrompts) {
      const saved = await savePrompts(ordered);
      const list = unwrapPrompts(saved);
      if (list) {
        setItems(list);
        return list;
      }
    }
    setItems(ordered);
    return ordered;
  };

  const openCreate = () => {
    setEditingId(null);
    setDraftTitle("");
    setDraftSlash("");
    setDraftCategory(activeCat !== "all" ? activeCat : "");
    setDraftScope(activeScope !== "all_filter" ? activeScope : "all");
    setDraftBody("");
    setDraftBuiltin(false);
    setEditorOpen(true);
  };

  const openEdit = (item: QuickPromptItem) => {
    setEditingId(item.id);
    setDraftTitle(item.title);
    setDraftSlash(item.slash ?? "");
    setDraftCategory(item.category ?? "");
    setDraftScope(item.scope);
    setDraftBody(item.body);
    setDraftBuiltin(Boolean(item.builtin));
    setEditorOpen(true);
  };

  const closeEditor = () => {
    setEditorOpen(false);
    setEditingId(null);
  };

  const handleSave = async () => {
    const title = draftTitle.trim();
    const body = draftBody.trim();
    if (!title || !body) {
      toast("请填写指令名称与提示词正文", "error");
      return;
    }
    if (saving) return;
    setSaving(true);
    try {
      const nextItem: QuickPromptItem = {
        id: editingId ?? `qp-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        title,
        slash: normalizeSlash(draftSlash),
        category: draftCategory.trim() || undefined,
        scope: draftScope,
        body,
        builtin: draftBuiltin,
      };
      const next = editingId
        ? items.map((it) => (it.id === editingId ? nextItem : it))
        : [...items, nextItem];
      await persist(next);
      toast(editingId ? `已更新快捷指令「${title}」` : `已新增快捷指令「${title}」`, "success");
      closeEditor();
    } catch (err) {
      toast(`保存失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (item: QuickPromptItem) => {
    try {
      const next = items.filter((it) => it.id !== item.id);
      await persist(next);
      setConfirmDeleteId(null);
      if (editingId === item.id) closeEditor();
      toast(`已删除快捷指令「${item.title}」`, "success");
    } catch (err) {
      toast(`删除失败：${(err as Error).message || "请求异常"}`, "error");
    }
  };

  const handleMove = async (id: string, delta: -1 | 1) => {
    const idx = items.findIndex((it) => it.id === id);
    const target = idx + delta;
    if (idx < 0 || target < 0 || target >= items.length) return;
    const copy = [...items];
    const [moved] = copy.splice(idx, 1);
    copy.splice(target, 0, moved);
    try {
      await persist(copy);
    } catch (err) {
      toast(`调整顺序失败：${(err as Error).message || "请求异常"}`, "error");
    }
  };

  const handleReset = async () => {
    if (resetting) return;
    setResetting(true);
    try {
      if (resetPrompts) {
        const res = await resetPrompts();
        const list = unwrapPrompts(res);
        setItems(list ?? [...DEFAULT_QUICK_PROMPTS]);
      } else {
        await persist([...DEFAULT_QUICK_PROMPTS]);
      }
      setConfirmDeleteId(null);
      setActiveCat("all");
      setActiveScope("all_filter");
      closeEditor();
      toast("已恢复默认快捷指令", "success");
    } catch (err) {
      toast(`恢复默认失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setResetting(false);
    }
  };

  return (
    <div className="dd-ai-card" data-testid="settings-quick-prompts">
      <div className="dd-ai-card-head">
        <div className="dd-ai-card-title-row">
          <Zap size={14} style={{ color: "var(--accent)" }} />
          <span className="dd-ai-card-title">对话快捷指令（{items.length}）</span>
          <span className="dd-ai-card-hint">
            · 在伴读输入框键入 /短词 一键调用，支持按课程、听书、电子书区分适用范围
          </span>
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
          <Button
            variant="secondary"
            size="sm"
            icon={<RotateCcw size={12} />}
            loading={resetting}
            onClick={() => void handleReset()}
          >
            恢复默认
          </Button>
          <Button
            variant="primary"
            size="sm"
            icon={<Plus size={13} />}
            onClick={openCreate}
            data-testid="quick-prompts-add-btn"
          >
            新增指令
          </Button>
        </div>
      </div>

      {editorOpen && (
        <div className="dd-brain-editor-box" data-testid="quick-prompts-editor">
          <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
            <span style={{ fontSize: 13, fontWeight: 600, color: "var(--ink)" }}>
              {editingId ? "编辑快捷指令" : "新增快捷指令"}
            </span>
            <Button variant="ghost" size="icon" onClick={closeEditor} aria-label="收起编辑区">
              <X size={14} />
            </Button>
          </div>

          <div className="dd-brain-grid-2">
            <label className="dd-brain-field">
              <span className="dd-brain-field-label">指令名称 *</span>
              <input
                type="text"
                className="dd-brain-input"
                value={draftTitle}
                onChange={(e) => setDraftTitle(e.target.value)}
                placeholder="例如：提炼核心框架"
              />
            </label>
            <label className="dd-brain-field">
              <span className="dd-brain-field-label">触发短词（可选，不含 /）</span>
              <input
                type="text"
                className="dd-brain-input dd-brain-input--mono"
                value={draftSlash}
                onChange={(e) => setDraftSlash(e.target.value)}
                placeholder="例如：框架 或 framework"
              />
            </label>
          </div>

          <div className="dd-brain-grid-2">
            <label className="dd-brain-field">
              <span className="dd-brain-field-label">自定义分类（可选）</span>
              <input
                type="text"
                className="dd-brain-input"
                value={draftCategory}
                onChange={(e) => setDraftCategory(e.target.value)}
                placeholder="例如：精读拆解 / 行动落地"
              />
            </label>
            <div className="dd-brain-field">
              <span className="dd-brain-field-label">适用范围</span>
              <div className="dd-brain-pills">
                {QUICK_PROMPT_SCOPES.map((sc) => (
                  <button
                    key={sc.id}
                    type="button"
                    className={`dd-brain-pill ${draftScope === sc.id ? "is-active" : ""}`}
                    onClick={() => setDraftScope(sc.id)}
                  >
                    {sc.label}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <label className="dd-brain-field">
            <span className="dd-brain-field-label">提示词正文 *</span>
            <textarea
              className="dd-brain-textarea"
              style={{ minHeight: 96, fontFamily: "var(--font-sans)" }}
              value={draftBody}
              onChange={(e) => setDraftBody(e.target.value)}
              placeholder="输入点击该快捷指令后发送给 AI 伴读的完整提示词…"
            />
          </label>

          <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
            <Button variant="ghost" size="sm" onClick={closeEditor} disabled={saving}>
              取消
            </Button>
            <Button variant="primary" size="sm" loading={saving} onClick={() => void handleSave()}>
              {editingId ? "保存修改" : "添加指令"}
            </Button>
          </div>
        </div>
      )}

      {/* 筛选栏：搜索 + 适用范围 + 自定义分类 */}
      <div className="dd-brain-filter-bar">
        <div className="dd-brain-search-wrap">
          <Search size={13} className="dd-brain-search-icon" />
          <input
            type="text"
            className="dd-brain-search-input"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索指令名、/短词或正文…"
          />
          {query && (
            <button
              type="button"
              className="dd-brain-search-clear"
              onClick={() => setQuery("")}
              aria-label="清空搜索"
            >
              <X size={12} />
            </button>
          )}
        </div>
        <select
          className="dd-brain-select"
          value={activeScope}
          onChange={(e) => setActiveScope(e.target.value as QuickPromptScope | "all_filter")}
          aria-label="按适用范围筛选"
        >
          <option value="all_filter">全部范围</option>
          {QUICK_PROMPT_SCOPES.map((sc) => (
            <option key={sc.id} value={sc.id}>
              {sc.label}
            </option>
          ))}
        </select>
      </div>

      {categories.length > 0 && (
        <div className="dd-brain-pills">
          <button
            type="button"
            className={`dd-brain-pill ${activeCat === "all" ? "is-active" : ""}`}
            onClick={() => setActiveCat("all")}
          >
            全部分类
          </button>
          {categories.map((cat) => (
            <button
              key={cat}
              type="button"
              className={`dd-brain-pill ${activeCat === cat ? "is-active" : ""}`}
              onClick={() => setActiveCat(cat)}
            >
              {cat}
            </button>
          ))}
        </div>
      )}

      {/* 指令列表 */}
      {visibleItems.length === 0 ? (
        <EmptyState
          compact
          icon={<Zap size={20} />}
          title="没有匹配的快捷指令"
          description="尝试清空搜索条件，或点击右上角新增一条专属伴读指令。"
        />
      ) : (
        <div className="dd-brain-list">
          {visibleItems.map((item) => {
            const realIndex = items.findIndex((x) => x.id === item.id);
            const isConfirming = confirmDeleteId === item.id;
            return (
              <div key={item.id} className="dd-brain-list-row">
                <div style={{ flex: 1, minWidth: 0, display: "flex", flexDirection: "column", gap: 5 }}>
                  <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 6 }}>
                    <span style={{ fontSize: 13, fontWeight: 600, color: "var(--ink)" }}>
                      {item.title}
                    </span>
                    {item.slash && <span className="dd-brain-tag dd-brain-tag--mono">/{item.slash}</span>}
                    <span className="dd-brain-tag">{SCOPE_LABEL[item.scope] ?? "全场景"}</span>
                    {item.category && <span className="dd-brain-tag">{item.category}</span>}
                  </div>
                  <div
                    style={{
                      fontSize: 12,
                      color: "var(--muted)",
                      lineHeight: 1.55,
                      display: "-webkit-box",
                      WebkitLineClamp: 2,
                      WebkitBoxOrient: "vertical",
                      overflow: "hidden",
                    }}
                  >
                    {item.body}
                  </div>
                </div>

                <div style={{ display: "flex", alignItems: "center", gap: 3, flexShrink: 0 }}>
                  {isConfirming ? (
                    <>
                      <Button
                        variant="danger"
                        size="sm"
                        onClick={() => void handleDelete(item)}
                      >
                        确认删除
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setConfirmDeleteId(null)}
                      >
                        取消
                      </Button>
                    </>
                  ) : (
                    <>
                      <Button
                        variant="ghost"
                        size="icon"
                        disabled={realIndex <= 0}
                        onClick={() => void handleMove(item.id, -1)}
                        title="上移"
                        aria-label="上移"
                      >
                        <ChevronUp size={14} />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        disabled={realIndex < 0 || realIndex >= items.length - 1}
                        onClick={() => void handleMove(item.id, 1)}
                        title="下移"
                        aria-label="下移"
                      >
                        <ChevronDown size={14} />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        onClick={() => openEdit(item)}
                        title="编辑"
                        aria-label="编辑"
                      >
                        <PenLine size={13} />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        onClick={() => setConfirmDeleteId(item.id)}
                        title="删除"
                        aria-label="删除"
                      >
                        <Trash2 size={13} />
                      </Button>
                    </>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

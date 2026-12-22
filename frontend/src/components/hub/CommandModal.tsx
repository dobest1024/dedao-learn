import { useModalFocus } from "../common/useModalFocus";
import React, { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import {
  BarChart3,
  BookOpen,
  Brain,
  Compass,
  Feather,
  FileText,
  FolderKanban,
  GraduationCap,
  Headphones,
  Highlighter,
  Keyboard,
  Layers,
  LayoutGrid,
  MessageSquare,
  Moon,
  Palette,
  RefreshCw,
  Search,
  Settings,
  Shuffle,
  Sparkles,
  Stethoscope,
  Sun,
  X,
} from "lucide-react";
import { api, type CatalogItem, type SearchResult } from "../../api/client";
import { buildContentRoute, useAppStore } from "../../stores/app";
import { catalogKindLabel, formatCatalogScale, parseCatalogScore } from "../../stores/catalog";
import { SIP_THEMES } from "../../theme/tokens";
import { formatShortcut } from "../../utils/platform";
import { Spinner } from "../common";

/** 安全渲染含 <mark> 的全文检索摘要，剔除任何其他 HTML 标签以防 XSS */
function renderMarkedSnippet(snippet: string): React.ReactNode {
  if (!snippet) return null;
  const parts = snippet.split(/(<mark>.*?<\/mark>)/gi);
  return parts.map((part, idx) => {
    const m = part.match(/^<mark>(.*?)<\/mark>$/i);
    if (m) return <mark key={idx}>{m[1]}</mark>;
    return <React.Fragment key={idx}>{part.replace(/<[^>]+>/g, "")}</React.Fragment>;
  });
}

interface ActionEntry {
  id: string;
  group: string;
  title: string;
  subtitle?: string;
  icon: React.ReactNode;
  snippetNode?: React.ReactNode;
  run: () => void;
}

/**
 * ⌘K 全局搜索与命令面板：
 * 空输入（或 > 前缀）展示快捷命令（切五套主题、明暗、去漫步、同步书房、打开设置）；
 * 输入关键词调用 SQLite FTS5 trigram 搜索课程、单讲文稿与个人划线。
 */
export function CommandModal() {
  const open = useAppStore((s) => s.commandOpen);
  const setOpen = useAppStore((s) => s.setCommandOpen);
  const setAiMemoryOpen = useAppStore((s) => s.setAiMemoryOpen);
  const setActivityCenterOpen = useAppStore((s) => s.setActivityCenterOpen);
  const setShortcutsOpen = useAppStore((s) => s.setShortcutsOpen);
  const navigate = useAppStore((s) => s.navigate);
  const settings = useAppStore((s) => s.settings);
  const setTheme = useAppStore((s) => s.setTheme);
  const setColorMode = useAppStore((s) => s.setColorMode);
  const refreshLibraryCounts = useAppStore((s) => s.refreshLibraryCounts);
  const bumpLibrary = useAppStore((s) => s.bumpLibrary);
  const toast = useAppStore((s) => s.toast);

  const [query, setQuery] = useState("");
  const [searching, setSearching] = useState(false);
  const [results, setResults] = useState<SearchResult | null>(null);
  const [catalogHits, setCatalogHits] = useState<CatalogItem[]>([]);
  const [activeIdx, setActiveIdx] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const runResult = (item: ActionEntry, index: number) => {
    if (query.trim() && !query.trim().startsWith(">")) {
      useAppStore.setState({ searchVisit: { query, index } });
    }
    try {
      item.run();
    } finally {
      useAppStore.setState({ searchVisit: undefined });
    }
  };

  const close = () => {
    useAppStore.setState({ commandOpen: false });
    setQuery("");
    setResults(null);
    setCatalogHits([]);
    setActiveIdx(0);
  };

  const modalRef = useModalFocus(open, () => {
    close();
    setOpen(false);
  });
  useEffect(() => {
    if (open) {
      setQuery(useAppStore.getState().searchVisit?.query ?? "");
      setResults(null);
      setCatalogHits([]);
      setActiveIdx(0);
    }
  }, [open]);

  const rawTrimmed = query.trim();
  const isCommandMode = rawTrimmed === "" || rawTrimmed.startsWith(">");

  // 搜索防抖：并行检索本地知识库与官方全库（课程 / 听书 / 电子书）
  useEffect(() => {
    if (!open || isCommandMode) {
      setResults(null);
      setCatalogHits([]);
      setSearching(false);
      return;
    }
    let cancelled = false;
    setSearching(true);
    const timer = window.setTimeout(async () => {
      try {
        const [localRes, catRes] = await Promise.all([
          api.search(rawTrimmed).catch(() => ({ products: [], lessons: [], highlights: [] } as SearchResult)),
          api.catalogSearch(rawTrimmed).catch(() => ({ hot: [], list: [] as CatalogItem[] })),
        ]);
        if (!cancelled) {
          setResults(localRes);
          setCatalogHits(catRes.list || []);
          const restored = useAppStore.getState().searchVisit;
          setActiveIdx(restored?.query.trim() === rawTrimmed ? restored.index : 0);
          useAppStore.setState({ searchVisit: undefined });
        }
      } finally {
        if (!cancelled) setSearching(false);
      }
    }, 170);

    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [open, rawTrimmed, isCommandMode]);

  const commands = useMemo<ActionEntry[]>(() => {
    const syncLibrary = async () => {
      close();
      toast("正在同步已购书房…");
      try {
        await Promise.all([api.library("bauhinia", true), api.library("odob", true), api.library("ebook", true)]);
        await refreshLibraryCounts(true);
        bumpLibrary();
        toast("已同步全部已购课程、听书与电子书", "success");
      } catch (e) {
        toast((e as Error).message || "同步失败", "error");
      }
    };

    const base: ActionEntry[] = [
      {
        id: "cmd-catalog",
        group: "导航",
        title: "打开官方全库（发现广场）",
        subtitle: "免登录浏览全部官方课程、听书与电子书",
        icon: <LayoutGrid size={14} />,
        run: () => {
          close();
          navigate({ view: "catalog" });
        },
      },
      {
        id: "cmd-ask-library",
        group: "导航",
        title: "打开「问书房」跨课对照",
        subtitle: "跨课程、听书与电子书多视角圆桌对照",
        icon: <Sparkles size={14} />,
        run: () => {
          close();
          navigate({ view: "askLibrary" });
        },
      },
      {
        id: "cmd-topics",
        group: "导航",
        title: "打开「专题研究」工作台",
        subtitle: "组合多门课程、电子书与划线持续演进专题认知活文档",
        icon: <FolderKanban size={14} />,
        run: () => {
          close();
          navigate({ view: "topics" });
        },
      },
      {
        id: "cmd-models",
        group: "导航",
        title: "打开「思维模型」与决策诊断台",
        subtitle: "沉淀跨课可迁移思维模型，遇到难题多框架联合诊断",
        icon: <Brain size={14} />,
        run: () => {
          close();
          navigate({ view: "models" });
        },
      },
      {
        id: "cmd-activity",
        group: "动作",
        title: "打开活动与作品中心",
        subtitle: "集中查看已生成的 AI 视频/图解与实时后台任务进度",
        icon: <Layers size={14} />,
        run: () => {
          close();
          setActivityCenterOpen(true);
        },
      },
      {
        id: "cmd-shortcuts",
        group: "动作",
        title: "查看快捷键 (?)",
        subtitle: "按平台查看全局、阅读与听课快捷键速查表",
        icon: <Keyboard size={14} />,
        run: () => {
          close();
          setShortcutsOpen(true);
        },
      },
      {
        id: "cmd-diagnostics",
        group: "动作",
        title: "运行本地体检",
        subtitle: "一键检查数据库、AI 服务、向量索引、MCP、视频环境与云同步",
        icon: <Stethoscope size={14} />,
        run: () => {
          close();
          navigate({ view: "settings", tab: "diagnostics" });
        },
      },
      {
        id: "cmd-ai-memory",
        group: "动作",
        title: "编辑 AI 阅读记忆 (MEMORY.md)",
        subtitle: "设置职业背景、关注领域与伴读口吻",
        icon: <Feather size={14} />,
        run: () => {
          close();
          setAiMemoryOpen(true);
        },
      },
      {
        id: "cmd-walk",
        group: "导航",
        title: "去随机漫步（一页一遇）",
        subtitle: "重温划线金句与课程划重点",
        icon: <Shuffle size={14} />,
        run: () => {
          close();
          navigate({ view: "walk", tab: "random" });
        },
      },
      {
        id: "cmd-home",
        group: "导航",
        title: "继续学习（最近在学）",
        icon: <Compass size={14} />,
        run: () => {
          close();
          navigate({ view: "home" });
        },
      },
      {
        id: "cmd-knowledge",
        group: "导航",
        title: "打开知识本",
        subtitle: "筛选划线笔记并导出 Markdown",
        icon: <Highlighter size={14} />,
        run: () => {
          close();
          navigate({ view: "knowledge" });
        },
      },
      {
        id: "cmd-stats",
        group: "导航",
        title: "查看学习统计",
        subtitle: "52 周热力图与 24 小时生物钟",
        icon: <BarChart3 size={14} />,
        run: () => {
          close();
          navigate({ view: "stats" });
        },
      },
      {
        id: "cmd-sync",
        group: "动作",
        title: "同步已购书房",
        subtitle: "从得到刷新课程、听书与电子书列表",
        icon: <RefreshCw size={14} />,
        run: () => void syncLibrary(),
      },
      {
        id: "cmd-settings",
        group: "动作",
        title: `打开设置 (${formatShortcut(",")})`,
        subtitle: "外观、排版、AI 伴读与离线任务",
        icon: <Settings size={14} />,
        run: () => {
          close();
          navigate({ view: "settings" });
        },
      },
      {
        id: "cmd-mode-toggle",
        group: "外观",
        title: settings.colorMode === "dark" ? "切换为浅色模式" : "切换为深色模式",
        icon: settings.colorMode === "dark" ? <Sun size={14} /> : <Moon size={14} />,
        run: () => {
          void setColorMode(settings.colorMode === "dark" ? "light" : "dark");
          close();
        },
      },
      ...SIP_THEMES.map<ActionEntry>((t) => ({
        id: `cmd-theme-${t.id}`,
        group: "五套主题",
        title: `切换主题：${t.name}`,
        subtitle: settings.theme === t.id ? `当前使用 · ${t.description}` : t.description,
        icon: <Palette size={14} />,
        run: () => {
          void setTheme(t.id);
          close();
        },
      })),
    ];

    const filterKw = rawTrimmed.startsWith(">") ? rawTrimmed.slice(1).trim().toLowerCase() : "";
    if (!filterKw) return base;
    return base.filter((c) => `${c.title} ${c.subtitle || ""} ${c.group}`.toLowerCase().includes(filterKw));
  }, [settings.colorMode, settings.theme, rawTrimmed]);

  const entries = useMemo<ActionEntry[]>(() => {
    if (isCommandMode) return commands;
    if (!results && catalogHits.length === 0) return [];
    const list: ActionEntry[] = [];

    for (const p of results?.products || []) {
      list.push({
        id: `p-${p.enid}`,
        group: p.inLibrary === false ? "最近浏览（未购）" : "已购课程与书籍",
        title: p.title,
        subtitle: `${p.author}${
          p.inLibrary === false
            ? " · 官方全库"
            : p.category === "ebook"
              ? " · 已购电子书"
              : p.category === "odob"
                ? " · 已购听书"
                : " · 已购课程"
        }`,
        icon:
          p.category === "ebook" ? (
            <BookOpen size={14} />
          ) : p.category === "odob" ? (
            <Headphones size={14} />
          ) : (
            <GraduationCap size={14} />
          ),
        run: () => {
          close();
          navigate(
            buildContentRoute({
              enid: p.enid,
              kind: p.kind,
              category: p.category,
              aliasId: p.aliasId,
              // 浏览过但未购的条目仍按官方全库链路打开
              fromCatalog: p.inLibrary === false,
            }),
          );
        },
      });
    }

    // 本地检索会返回浏览过的未购条目（inLibrary=false），只有已购书房条目才算「已购」
    const localEnids = new Set((results?.products || []).filter((p) => p.inLibrary === true).map((p) => p.enid));
    for (const c of catalogHits.slice(0, 12)) {
      const kindTag = catalogKindLabel(c.kind);
      const scale = formatCatalogScale(c);
      const score = parseCatalogScore(c.score);
      const owned = c.isBuy || localEnids.has(c.enid);
      const metaParts = [
        kindTag,
        owned ? "已购" : "",
        c.author,
        scale,
        score !== null ? `★ ${score.toFixed(1)}` : "",
        c.learnCount > 0 ? `${c.learnCount}人学习` : "",
      ].filter(Boolean);

      list.push({
        id: `cat-${c.kind}-${c.enid}`,
        group: "官方全库（课程 / 听书 / 电子书）",
        title: c.title,
        subtitle: metaParts.join(" · "),
        icon:
          c.kind === "ebook" ? (
            <BookOpen size={14} />
          ) : c.kind === "odob" || c.kind === "odobGroup" ? (
            <Headphones size={14} />
          ) : (
            <GraduationCap size={14} />
          ),
        run: () => {
          close();
          navigate(
            buildContentRoute({
              enid: c.enid,
              kind: c.kind,
              aliasId: c.aliasId,
              // 已购条目按书房链路打开（顶栏返回书房），未购才走官方全库链路
              fromCatalog: !owned,
              preferEbookDetail: true,
            }),
          );
        },
      });
    }

    const localProductByEnid = new Map((results?.products || []).map((p) => [p.enid, p]));
    for (const l of results?.lessons || []) {
      const parentProduct = localProductByEnid.get(l.productEnid);
      const inferredProductKind =
        parentProduct?.kind || (l.kind === "odob" && l.enid === l.productEnid ? "odob" : undefined);
      list.push({
        id: `l-${l.enid}`,
        group: "单讲文稿",
        title: l.title,
        subtitle: `《${l.productTitle}》`,
        snippetNode: l.snippet ? renderMarkedSnippet(l.snippet) : undefined,
        icon: l.kind === "odob" ? <Headphones size={14} /> : <FileText size={14} />,
        run: () => {
          close();
          navigate({
            view: "lesson",
            kind: l.kind,
            enid: l.enid,
            productEnid: l.productEnid,
            productKind: inferredProductKind,
          });
        },
      });
    }

    for (const h of results?.highlights || []) {
      list.push({
        id: `h-${h.id}`,
        group: "划线与笔记",
        title: h.text,
        subtitle: `《${h.productTitle} · ${h.lessonTitle}》${h.note ? ` · 想法：${h.note}` : ""}`,
        icon: <Highlighter size={14} />,
        run: () => {
          close();
          if (h.lessonKind === "ebook" || h.lessonEnid.startsWith("ebook:")) {
            navigate({
              view: "ebookReader",
              enid: h.productEnid,
              chapterId: h.lessonEnid && !h.lessonEnid.startsWith("ebook:") ? h.lessonEnid : undefined,
            });
            return;
          }
          navigate({
            view: "lesson",
            kind: h.lessonKind,
            enid: h.lessonEnid,
            productEnid: h.productEnid,
            blockIndex: h.blockIndex >= 0 ? h.blockIndex : undefined,
            highlightId: h.id,
          });
        },
      });
    }

    for (const c of results?.ebookChapters || []) {
      list.push({
        id: `ec-${c.enid}-${c.chapterId}`,
        group: "电子书章节",
        title: c.title || "电子书章节",
        subtitle: c.productTitle ? `《${c.productTitle}》` : "已读电子书",
        snippetNode: c.snippet ? renderMarkedSnippet(c.snippet) : undefined,
        icon: <BookOpen size={14} />,
        run: () => {
          close();
          navigate({
            view: "ebookReader",
            enid: c.enid,
            chapterId: c.chapterId || undefined,
          });
        },
      });
    }

    for (const m of results?.mentalModels || []) {
      list.push({
        id: `mm-${m.id}`,
        group: "思维模型",
        title: m.name,
        subtitle: m.category ? `分类：${m.category}` : "个人思维模型库",
        snippetNode: m.snippet ? renderMarkedSnippet(m.snippet) : undefined,
        icon: <Brain size={14} />,
        run: () => {
          close();
          navigate({ view: "models" });
        },
      });
    }

    for (const th of results?.aiThreads || []) {
      const kindLabel =
        th.kind === "brain"
          ? "问书房"
          : th.kind === "topic"
            ? "专题研究"
            : th.kind === "diagnose"
              ? "决策诊断"
              : th.kind === "ebook"
                ? "电子书伴读"
                : "课程伴读";
      list.push({
        id: `th-${th.id}`,
        group: "历史 AI 对话",
        title: th.title || "未命名对话",
        subtitle: kindLabel,
        snippetNode: th.snippet ? renderMarkedSnippet(th.snippet) : undefined,
        icon: <MessageSquare size={14} />,
        run: () => {
          close();
          if (th.kind === "brain") {
            navigate({ view: "askLibrary" });
            return;
          }
          if (th.kind === "topic") {
            navigate({ view: "topics", topicId: th.targetKey || undefined });
            return;
          }
          if (th.kind === "diagnose") {
            navigate({ view: "models" });
            return;
          }
          if (th.kind === "ebook" && th.targetKey) {
            const parts = th.targetKey.replace(/^ebook:/, "").split(":");
            navigate({ view: "ebookReader", enid: parts[0], chapterId: parts[1] || undefined });
            return;
          }
          if (th.targetKey) {
            const [k, enid] = th.targetKey.split(":");
            if (enid) {
              navigate({ view: "lesson", kind: k === "odob" ? "odob" : "course", enid });
              return;
            }
          }
          navigate({ view: "askLibrary" });
        },
      });
    }

    return list;
  }, [isCommandMode, commands, results, catalogHits, navigate]);

  useEffect(() => {
    if (activeIdx >= entries.length) setActiveIdx(Math.max(0, entries.length - 1));
  }, [entries.length, activeIdx]);

  if (!open || typeof document === "undefined") return null;

  const grouped = new Map<string, { item: ActionEntry; flatIndex: number }[]>();
  entries.forEach((item, idx) => {
    if (!grouped.has(item.group)) grouped.set(item.group, []);
    grouped.get(item.group)!.push({ item, flatIndex: idx });
  });

  return createPortal(
    <div
      ref={modalRef}
      tabIndex={-1}
      aria-label="搜索与命令"
      role="dialog"
      aria-modal="true"
      data-testid="command-modal"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) {
          close();
          setOpen(false);
        }
      }}
      style={{
        position: "fixed",
        inset: 0,
        zIndex: 1200,
        background: "rgba(10, 12, 16, 0.42)",
        backdropFilter: "blur(3px)",
        display: "flex",
        alignItems: "flex-start",
        justifyContent: "center",
        paddingTop: "11vh",
      }}
    >
      <div
        style={{
          width: 600,
          maxWidth: "92vw",
          maxHeight: "74vh",
          display: "flex",
          flexDirection: "column",
          background: "var(--paper)",
          color: "var(--ink)",
          border: "1px solid var(--border)",
          borderRadius: 12,
          boxShadow: "0 24px 56px rgba(0, 0, 0, 0.25)",
          overflow: "hidden",
          animation: "sip-fade-in 120ms ease-out",
        }}
      >
        {/* 搜索输入栏 */}
        <div
          style={{
            height: 48,
            padding: "0 14px",
            borderBottom: "1px solid var(--border)",
            display: "flex",
            alignItems: "center",
            gap: 10,
            flexShrink: 0,
          }}
        >
          <Search size={16} style={{ color: "var(--muted)", flexShrink: 0 }} />
          <input
            data-initial-focus
            ref={inputRef}
            type="text"
            data-testid="command-input"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setActiveIdx(0);
            }}
            onKeyDown={(e) => {
              if (e.nativeEvent.isComposing || e.nativeEvent.keyCode === 229) return;
              if (e.key === "ArrowDown") {
                e.preventDefault();
                if (entries.length) setActiveIdx((i) => (i + 1) % entries.length);
              } else if (e.key === "ArrowUp") {
                e.preventDefault();
                if (entries.length) setActiveIdx((i) => (i - 1 + entries.length) % entries.length);
              } else if (e.key === "Enter" && entries[activeIdx]) {
                e.preventDefault();
                runResult(entries[activeIdx], activeIdx);
              }
            }}
            placeholder="搜索官方全库课程/听书/电子书、本地文稿与划线，或输入 > 筛选命令…"
            style={{
              flex: 1,
              border: "none",
              outline: "none",
              background: "transparent",
              fontSize: 14,
              color: "var(--ink)",
            }}
          />
          {searching && <Spinner size={14} />}
          {query && (
            <button
              type="button"
              onClick={() => setQuery("")}
              className="sip-btn sip-btn--ghost sip-btn--icon"
              style={{ width: 24, height: 24 }}
            >
              <X size={14} />
            </button>
          )}
        </div>

        {/* 列表结果 */}
        <div style={{ flex: 1, minHeight: 0, overflowY: "auto", padding: "8px 8px 10px" }}>
          {entries.length === 0 ? (
            <div style={{ padding: "32px 16px", textAlign: "center", fontSize: 13, color: "var(--muted)" }}>
              {searching ? "正在检索本地知识库与官方全库…" : "未找到匹配结果"}
            </div>
          ) : (
            [...grouped.entries()].map(([groupName, rows]) => (
              <div key={groupName} style={{ marginBottom: 8, flexShrink: 0 }}>
                <div
                  style={{
                    fontSize: 11,
                    fontWeight: 600,
                    color: "var(--muted)",
                    padding: "4px 10px",
                  }}
                >
                  {groupName}
                </div>
                {rows.map(({ item, flatIndex }) => {
                  const selected = flatIndex === activeIdx;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      onMouseEnter={() => setActiveIdx(flatIndex)}
                      onClick={() => runResult(item,flatIndex)}
                      ref={node => { if (node && selected) node.scrollIntoView?.({ block: "nearest" }); }}
                      style={{
                        width: "100%",
                        flexShrink: 0,
                        display: "flex",
                        alignItems: "flex-start",
                        gap: 10,
                        padding: "8px 10px",
                        borderRadius: 8,
                        background: selected ? "var(--card)" : "transparent",
                        textAlign: "left",
                        color: "var(--ink)",
                      }}
                    >
                      <span
                        style={{
                          marginTop: 2,
                          color: selected ? "var(--accent)" : "var(--muted)",
                          flexShrink: 0,
                          display: "inline-flex",
                        }}
                      >
                        {item.icon}
                      </span>
                      <span style={{ minWidth: 0, flex: 1 }}>
                        <span
                          style={{
                            display: "block",
                            fontSize: 13,
                            fontWeight: selected ? 600 : 500,
                            overflow: "hidden",
                            textOverflow: "ellipsis",
                            whiteSpace: "nowrap",
                          }}
                        >
                          {item.title}
                        </span>
                        {item.subtitle && (
                          <span
                            style={{
                              display: "block",
                              fontSize: 11.5,
                              color: "var(--muted)",
                              marginTop: 1,
                              overflow: "hidden",
                              textOverflow: "ellipsis",
                              whiteSpace: "nowrap",
                            }}
                          >
                            {item.subtitle}
                          </span>
                        )}
                        {item.snippetNode && (
                          <span
                            style={{
                              display: "block",
                              fontSize: 12,
                              color: "var(--muted)",
                              marginTop: 3,
                              lineHeight: 1.45,
                            }}
                          >
                            {item.snippetNode}
                          </span>
                        )}
                      </span>
                    </button>
                  );
                })}
              </div>
            ))
          )}
        </div>

        <div
          style={{
            padding: "7px 14px",
            borderTop: "1px solid var(--border)",
            background: "var(--list)",
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            fontSize: 11.5,
            color: "var(--muted)",
          }}
        >
          <span>↑↓ 选择 · Enter 执行 · Esc 关闭</span>
          <span>输入 &gt; 切换纯命令模式</span>
        </div>
      </div>
    </div>,
    document.body,
  );
}

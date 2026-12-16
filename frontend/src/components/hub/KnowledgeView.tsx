import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  BarChart3,
  Copy,
  Download,
  Edit3,
  ExternalLink,
  Highlighter,
  Image as ImageIcon,
  Search,
  Trash2,
  X,
} from "lucide-react";
import { api, fmtDuration, isMock, type Highlight, type HighlightColor } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { HIGHLIGHT_COLORS, resolveReaderFontFamily } from "../../theme/tokens";
import { Button, EmptyState, Spinner } from "../common";

function buildMockMarkdown(list: Highlight[], courseTitle?: string): string {
  const date = new Date().toISOString().slice(0, 10);
  const header = [
    "---",
    `title: "${(courseTitle || "细品得到 · 全部金句与笔记").replace(/"/g, '\\"')}"`,
    `exported_at: "${date}"`,
    `count: ${list.length}`,
    "---",
    "",
    `# ${courseTitle || "细品得到 · 知识本"}`,
    "",
  ];
  const byCourse = new Map<string, Highlight[]>();
  for (const h of list) {
    const k = h.productTitle || h.productEnid;
    if (!byCourse.has(k)) byCourse.set(k, []);
    byCourse.get(k)!.push(h);
  }
  const lines = [...header];
  for (const [title, items] of byCourse.entries()) {
    lines.push(`## 《${title}》`, "");
    for (const h of items) {
      lines.push(`### ${h.lessonTitle}`);
      lines.push(`> ${h.text}`);
      if (h.audioTime >= 0) lines.push(`- 原声时间：\`${fmtDuration(h.audioTime)}\``);
      if (h.note) lines.push(`- **想法**：${h.note}`);
      lines.push("");
    }
  }
  return lines.join("\n");
}

/**
 * 知识本：按课程 / 4 色 / 关键词检索全部划线，支持行内编辑笔记、改色、做海报与导出 Obsidian Markdown。
 */
export function KnowledgeView() {
  const navigate = useAppStore((s) => s.navigate);
  const settings = useAppStore((s) => s.settings);
  const openPoster = useAppStore((s) => s.openPoster);
  const highlightVersion = useAppStore((s) => s.highlightVersion);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);
  const toast = useAppStore((s) => s.toast);

  const [allHighlights, setAllHighlights] = useState<Highlight[]>([]);
  const [loading, setLoading] = useState(true);

  const [productFilter, setProductFilter] = useState<string>("");
  const [colorFilter, setColorFilter] = useState<HighlightColor | "">("");
  const [query, setQuery] = useState("");

  const [editingId, setEditingId] = useState<string | null>(null);
  const [noteDraft, setNoteDraft] = useState("");
  const [savingNote, setSavingNote] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.highlights({ limit: 500 });
      setAllHighlights(res.list || []);
    } catch (e) {
      toast((e as Error).message || "加载知识本失败", "error");
    } finally {
      setLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    void load();
  }, [load, highlightVersion]);

  const courses = useMemo(() => {
    const map = new Map<string, { enid: string; title: string; count: number }>();
    for (const h of allHighlights) {
      const cur = map.get(h.productEnid);
      if (cur) cur.count++;
      else map.set(h.productEnid, { enid: h.productEnid, title: h.productTitle || h.productEnid, count: 1 });
    }
    return [...map.values()].sort((a, b) => b.count - a.count);
  }, [allHighlights]);

  const visible = useMemo(() => {
    const kw = query.trim().toLowerCase();
    return allHighlights.filter((h) => {
      if (productFilter && h.productEnid !== productFilter) return false;
      if (colorFilter && h.color !== colorFilter) return false;
      if (kw) {
        const hay = `${h.text} ${h.note} ${h.productTitle} ${h.lessonTitle} ${h.author}`.toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });
  }, [allHighlights, productFilter, colorFilter, query]);

  const handleSaveNote = async (h: Highlight) => {
    setSavingNote(true);
    try {
      const updated = await api.updateHighlight(h.id, { note: noteDraft.trim() });
      setAllHighlights((prev) => prev.map((it) => (it.id === h.id ? updated : it)));
      setEditingId(null);
      bumpHighlights();
      toast("笔记已保存", "success");
    } catch (e) {
      toast((e as Error).message || "保存失败", "error");
    } finally {
      setSavingNote(false);
    }
  };

  const handleChangeColor = async (h: Highlight, color: HighlightColor) => {
    if (h.color === color) return;
    try {
      const updated = await api.updateHighlight(h.id, { color });
      setAllHighlights((prev) => prev.map((it) => (it.id === h.id ? updated : it)));
      bumpHighlights();
    } catch (e) {
      toast((e as Error).message || "改色失败", "error");
    }
  };

  const handleDelete = async (h: Highlight) => {
    try {
      await api.deleteHighlight(h.id);
      setAllHighlights((prev) => prev.filter((it) => it.id !== h.id));
      bumpHighlights();
      toast("已删除划线");
    } catch (e) {
      toast((e as Error).message || "删除失败", "error");
    }
  };

  const handleCopy = async (h: Highlight) => {
    const txt = `“${h.text}”${h.note ? `\n想法：${h.note}` : ""}\n——《${h.productTitle} · ${h.lessonTitle}》${h.author ? " " + h.author : ""}`;
    try {
      await navigator.clipboard.writeText(txt);
      toast("已复制到剪贴板", "success");
    } catch {
      toast("复制失败", "error");
    }
  };

  const handleExportMarkdown = () => {
    const courseTitle = courses.find((c) => c.enid === productFilter)?.title;
    if (isMock) {
      const md = buildMockMarkdown(visible, courseTitle);
      const blob = new Blob([md], { type: "text/markdown;charset=utf-8" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `${courseTitle || "dedao-highlights"}.md`;
      a.click();
      URL.revokeObjectURL(url);
      toast("已导出 Markdown 笔记", "success");
      return;
    }
    const url = api.exportMarkdownUrl(productFilter || undefined);
    const a = document.createElement("a");
    a.href = url;
    a.download = `${courseTitle || "dedao-highlights"}.md`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    toast("已开始导出 Markdown 笔记", "success");
  };

  return (
    <div style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "column", background: "var(--paper)" }}>
      {/* 48px 顶栏 */}
      <header className="sip-topbar wails-drag">
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <Highlighter size={15} style={{ color: "var(--accent)" }} />
          <h1 style={{ margin: 0, fontSize: 14.5, fontWeight: 600 }}>知识本</h1>
          <span style={{ fontSize: 12, color: "var(--muted)" }}>
            {visible.length} / {allHighlights.length} 条划线笔记
          </span>
        </div>

        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          <Button variant="ghost" size="md" icon={<BarChart3 size={13.5} />} onClick={() => navigate({ view: "stats" })}>
            学习统计
          </Button>
          <Button
            variant="primary"
            size="md"
            data-testid="export-markdown-btn"
            disabled={visible.length === 0}
            icon={<Download size={13.5} />}
            onClick={handleExportMarkdown}
          >
            {productFilter ? "导出本课 Markdown" : "导出全部 Markdown"}
          </Button>
        </div>
      </header>

      {/* 筛选栏：课程选择 + 4 色筛选 + 搜索 */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          flexWrap: "wrap",
          gap: 12,
          padding: "10px 24px",
          borderBottom: "1px solid var(--border)",
          background: "var(--list)",
          flexShrink: 0,
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 10, flexWrap: "wrap" }}>
          <select
            value={productFilter}
            onChange={(e) => setProductFilter(e.target.value)}
            className="sip-input"
            style={{ height: 28, minWidth: 180, paddingRight: 24 }}
          >
            <option value="">全部课程（{allHighlights.length}）</option>
            {courses.map((c) => (
              <option key={c.enid} value={c.enid}>
                {c.title}（{c.count}）
              </option>
            ))}
          </select>

          <div
            style={{
              display: "inline-flex",
              alignItems: "center",
              gap: 4,
              padding: "3px 6px",
              borderRadius: 7,
              background: "var(--paper)",
              border: "1px solid var(--border)",
            }}
          >
            <button
              type="button"
              onClick={() => setColorFilter("")}
              style={{
                padding: "2px 7px",
                borderRadius: 5,
                fontSize: 12,
                fontWeight: colorFilter === "" ? 600 : 400,
                background: colorFilter === "" ? "var(--card)" : "transparent",
                color: colorFilter === "" ? "var(--ink)" : "var(--muted)",
              }}
            >
              全色
            </button>
            {HIGHLIGHT_COLORS.map((c) => {
              const active = colorFilter === c.id;
              return (
                <button
                  key={c.id}
                  type="button"
                  title={c.name}
                  data-testid={`hl-filter-${c.id}`}
                  onClick={() => setColorFilter(active ? "" : c.id)}
                  style={{
                    width: 22,
                    height: 22,
                    borderRadius: 5,
                    display: "inline-flex",
                    alignItems: "center",
                    justifyContent: "center",
                    background: active ? "var(--card)" : "transparent",
                    border: `1px solid ${active ? "var(--border)" : "transparent"}`,
                  }}
                >
                  <span
                    style={{
                      width: 11,
                      height: 11,
                      borderRadius: "50%",
                      background: c.swatch,
                      display: "inline-block",
                    }}
                  />
                </button>
              );
            })}
          </div>
        </div>

        <div style={{ position: "relative", display: "inline-flex", alignItems: "center" }}>
          <Search size={13} style={{ position: "absolute", left: 9, color: "var(--muted)", pointerEvents: "none" }} />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索划线原文或想法…"
            className="sip-input"
            style={{ height: 28, width: 220, paddingLeft: 28, paddingRight: query ? 24 : 10 }}
          />
          {query && (
            <button
              type="button"
              onClick={() => setQuery("")}
              style={{ position: "absolute", right: 6, color: "var(--muted)", display: "inline-flex" }}
            >
              <X size={13} />
            </button>
          )}
        </div>
      </div>

      {/* 划线卡片列表 */}
      <div style={{ flex: 1, overflowY: "auto", padding: "20px 24px 36px" }}>
        {loading ? (
          <div style={{ padding: "56px 0", display: "flex", justifyContent: "center" }}>
            <Spinner label="加载划线与笔记…" />
          </div>
        ) : visible.length === 0 ? (
          <EmptyState
            title={allHighlights.length === 0 ? "知识本还是空的" : "没有符合筛选条件的划线"}
            description={
              allHighlights.length === 0
                ? "在单讲正文中划选任意段落即可添加 4 色划线与想法，所有摘录会自动汇聚到这里。"
                : "可切换课程、颜色或清空关键词重试。"
            }
          />
        ) : (
          <div style={{ maxWidth: 820, margin: "0 auto", display: "flex", flexDirection: "column", gap: 14 }}>
            {visible.map((h) => {
              const colorSpec = HIGHLIGHT_COLORS.find((c) => c.id === h.color) || HIGHLIGHT_COLORS[0];
              const isEditing = editingId === h.id;

              return (
                <article
                  key={h.id}
                  data-testid={`highlight-card-${h.id}`}
                  style={{
                    padding: "16px 18px",
                    borderRadius: 10,
                    background: "var(--list)",
                    border: "1px solid var(--border)",
                    display: "flex",
                    flexDirection: "column",
                    gap: 12,
                  }}
                >
                  {/* 顶部出处与色点 */}
                  <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 10 }}>
                    <button
                      type="button"
                      onClick={() => {
                        if (h.lessonKind === "ebook" || h.lessonEnid.startsWith("ebook:")) {
                          navigate({
                            view: "ebookReader",
                            enid: h.productEnid,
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
                      }}
                      style={{
                        display: "inline-flex",
                        alignItems: "center",
                        gap: 8,
                        fontSize: 12.5,
                        color: "var(--muted)",
                        minWidth: 0,
                        textAlign: "left",
                      }}
                    >
                      <span
                        style={{
                          width: 9,
                          height: 9,
                          borderRadius: "50%",
                          background: colorSpec.swatch,
                          flexShrink: 0,
                        }}
                      />
                      <span
                        style={{
                          fontWeight: 500,
                          color: "var(--accent)",
                          overflow: "hidden",
                          textOverflow: "ellipsis",
                          whiteSpace: "nowrap",
                        }}
                      >
                        《{h.productTitle}》 · {h.lessonTitle}
                      </span>
                      {h.audioTime >= 0 && (
                        <span style={{ fontFamily: "var(--font-mono)", fontSize: 11.5 }}>
                          {fmtDuration(h.audioTime)}
                        </span>
                      )}
                    </button>

                    {/* 4 色快切 */}
                    <div style={{ display: "inline-flex", alignItems: "center", gap: 5, flexShrink: 0 }}>
                      {HIGHLIGHT_COLORS.map((c) => (
                        <button
                          key={c.id}
                          type="button"
                          title={`改为${c.name}`}
                          onClick={() => void handleChangeColor(h, c.id)}
                          style={{
                            width: 14,
                            height: 14,
                            borderRadius: "50%",
                            background: c.swatch,
                            opacity: h.color === c.id ? 1 : 0.35,
                            outline: h.color === c.id ? "2px solid var(--ink)" : "none",
                            outlineOffset: 1,
                          }}
                        />
                      ))}
                    </div>
                  </div>

                  {/* 原文（细包边纸卡，不用粗左竖线） */}
                  <div
                    style={{
                      padding: "12px 14px",
                      borderRadius: 8,
                      background: `var(--hl-${h.color}-bg)`,
                      fontFamily: resolveReaderFontFamily(settings.readerFont),
                      fontSize: 16,
                      lineHeight: 1.8,
                      color: "var(--ink)",
                      whiteSpace: "pre-wrap",
                    }}
                  >
                    {h.text}
                  </div>

                  {/* 笔记展示或行内编辑 */}
                  {isEditing ? (
                    <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
                      <textarea
                        value={noteDraft}
                        onChange={(e) => setNoteDraft(e.target.value)}
                        placeholder="写下你的思考、关联或行动建议…"
                        rows={3}
                        autoFocus
                        style={{
                          width: "100%",
                          padding: "8px 10px",
                          borderRadius: 8,
                          border: "1px solid var(--accent-dot)",
                          background: "var(--paper)",
                          color: "var(--ink)",
                          fontSize: 13,
                          lineHeight: 1.6,
                          resize: "vertical",
                          outline: "none",
                        }}
                      />
                      <div style={{ display: "flex", justifyContent: "flex-end", gap: 6 }}>
                        <Button variant="ghost" size="sm" onClick={() => setEditingId(null)}>
                          取消
                        </Button>
                        <Button variant="primary" size="sm" loading={savingNote} onClick={() => void handleSaveNote(h)}>
                          保存想法
                        </Button>
                      </div>
                    </div>
                  ) : h.note ? (
                    <div
                      onClick={() => {
                        setEditingId(h.id);
                        setNoteDraft(h.note);
                      }}
                      title="点击编辑笔记"
                      style={{
                        cursor: "pointer",
                        padding: "10px 12px",
                        borderRadius: 8,
                        background: "var(--paper)",
                        border: "1px solid var(--border)",
                        fontSize: 13.5,
                        lineHeight: 1.65,
                        color: "var(--ink)",
                        whiteSpace: "pre-wrap",
                      }}
                    >
                      {h.note}
                    </div>
                  ) : null}

                  {/* 底部操作栏 */}
                  <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
                    <span style={{ fontSize: 11.5, color: "var(--muted)" }}>
                      {h.createdAt ? new Date(h.createdAt * 1000).toLocaleDateString("zh-CN") : ""}
                    </span>
                    <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
                      <Button
                        variant="ghost"
                        size="sm"
                        icon={<Edit3 size={12.5} />}
                        onClick={() => {
                          setEditingId(h.id);
                          setNoteDraft(h.note || "");
                        }}
                      >
                        {h.note ? "改笔记" : "写笔记"}
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        icon={<ImageIcon size={12.5} />}
                        onClick={() =>
                          openPoster({
                            quote: h.text,
                            productTitle: h.productTitle,
                            lessonTitle: h.lessonTitle,
                            author: h.author,
                            note: h.note,
                          })
                        }
                      >
                        海报
                      </Button>
                      <Button variant="ghost" size="sm" icon={<Copy size={12.5} />} onClick={() => void handleCopy(h)}>
                        复制
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        icon={<ExternalLink size={12.5} />}
                        onClick={() => {
                          if (h.lessonKind === "ebook" || h.lessonEnid.startsWith("ebook:")) {
                            navigate({
                              view: "ebookReader",
                              enid: h.productEnid,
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
                        }}
                      >
                        {h.lessonKind === "ebook" || h.lessonEnid.startsWith("ebook:") ? "原书" : "原讲"}
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        icon={<Trash2 size={12.5} />}
                        onClick={() => void handleDelete(h)}
                      >
                        删除
                      </Button>
                    </div>
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}

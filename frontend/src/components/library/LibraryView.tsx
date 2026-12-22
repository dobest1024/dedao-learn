import { useLearningSession } from "../../stores/learningSession";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  BookOpen,
  Database,
  FolderTree,
  LayoutGrid,
  List,
  MoreHorizontal,
  Pin,
  RefreshCw,
  Search,
  Tag,
  X,
} from "lucide-react";
import { api, imgUrl, type Category, type Product } from "../../api/client";
import { buildContentRoute, useAppStore } from "../../stores/app";
import { Button, Dialog, EmptyState, Popover, Spinner } from "../common";
import { BatchPrefetchDrawer } from "./BatchPrefetchDrawer";

const CATEGORY_META: Record<Category, { label: string; emptyHint: string }> = {
  bauhinia: { label: "已购课程", emptyHint: "点击右上角「同步」从得到拉取已购课程列表。" },
  odob: { label: "每天听本书", emptyHint: "点击右上角「同步」拉取已购听书与名家讲书合集。" },
  ebook: { label: "电子书架", emptyHint: "点击右上角「同步」拉取已购电子书列表。" },
};

type ViewMode = "grid" | "list";
type GroupByMode = "none" | "remote" | "custom";

function readSavedViewMode(): ViewMode {
  try {
    const v = window.localStorage?.getItem("dedao-library-view");
    if (v === "list" || v === "grid") return v;
  } catch {}
  return "grid";
}

/**
 * 书房主视图：支持「已购课程 / 每天听本书 / 电子书」三类切换、网格与列表视图、
 * 按远程分组 / 自定义分组聚合与筛选、置顶、搜索过滤。
 */
export function LibraryView({ category }: { category: Category }) {
  const navigate = useAppStore((s) => s.navigate);
  const refreshLibraryCounts = useAppStore((s) => s.refreshLibraryCounts);
  const libraryVersion = useAppStore((s) => s.libraryVersion);
  const toast = useAppStore((s) => s.toast);

  const [items, setItems] = useState<Product[]>([]);
  const [batchOpen, setBatchOpen] = useState(false);
  const [loading, setLoading] = useState(true);
  const [syncing, setSyncing] = useState(false);

  const { library } = useLearningSession();
  const saved = library.get(category);
  const listRef = React.useRef<HTMLDivElement>(null);
  const anchor = React.useRef(saved?.anchor);
  const scroll = React.useRef(saved?.scroll ?? 0);
  const [query, setQuery] = useState(saved?.query ?? "");
  const [viewMode, setViewMode] = useState<ViewMode>(readSavedViewMode);
  const [groupBy, setGroupBy] = useState<GroupByMode>(saved?.groupBy ?? "none");
  const [selectedGroup, setSelectedGroup] = useState<string>(saved?.selectedGroup ?? "__all__");
  const [statusFilter, setStatusFilter] = useState<"all" | "updating" | "finished">(saved?.status ?? "all");

  // 自定义分组编辑弹窗
  const [editingGroupProduct, setEditingGroupProduct] = useState<Product | null>(null);
  const [groupDraft, setGroupDraft] = useState("");

  const load = useCallback(
    async (refresh = false) => {
      if (refresh) setSyncing(true);
      else setLoading(true);
      try {
        const list = await api.library(category, refresh);
        setItems(list || []);
        await refreshLibraryCounts(refresh);
        if (refresh) {
          toast(`已同步${CATEGORY_META[category].label}（共 ${(list || []).length} 项）`, "success");
        }
      } catch (e) {
        toast((e as Error).message || "加载书房失败", "error");
      } finally {
        setLoading(false);
        setSyncing(false);
      }
    },
    [category, refreshLibraryCounts, toast],
  );

  useEffect(() => {
    void load(false);
  }, [category, load, libraryVersion]);

  React.useLayoutEffect(() => {
    const list = listRef.current;
    if (loading || !list) return;
    list.scrollTop = scroll.current;
    if (anchor.current) {
      const card = Array.from(list.querySelectorAll<HTMLElement>("[data-product]"))
        .find(el => el.dataset.product === anchor.current);
      card?.scrollIntoView({ block: "nearest" });
      anchor.current = undefined;
    }
  }, [loading]);

  React.useLayoutEffect(() => () => {
    library.set(category, { query, groupBy, selectedGroup, status: statusFilter, scroll: scroll.current, anchor: anchor.current });
  }, [library, category, query, groupBy, selectedGroup, statusFilter]);

  const changeViewMode = (m: ViewMode) => {
    setViewMode(m);
    try {
      window.localStorage?.setItem("dedao-library-view", m);
    } catch {}
  };

  const handleTogglePin = async (p: Product, e?: React.MouseEvent) => {
    e?.stopPropagation();
    try {
      const updated = await api.patchProduct(p.enid, { pinned: !p.pinned });
      setItems((prev) => prev.map((it) => (it.enid === p.enid ? updated : it)));
      toast(updated.pinned ? `已置顶《${p.title}》` : "已取消置顶");
    } catch (err) {
      toast((err as Error).message || "更新失败", "error");
    }
  };

  const handleSaveCustomGroup = async () => {
    if (!editingGroupProduct) return;
    const clean = groupDraft.trim();
    try {
      const updated = await api.patchProduct(editingGroupProduct.enid, { customGroup: clean });
      setItems((prev) => prev.map((it) => (it.enid === editingGroupProduct.enid ? updated : it)));
      setEditingGroupProduct(null);
      toast(clean ? `已归入分组「${clean}」` : "已移出自定义分组");
    } catch (err) {
      toast((err as Error).message || "保存分组失败", "error");
    }
  };

  // 收集可用分组标签
  const allGroups = useMemo(() => {
    const remote = new Set<string>();
    const custom = new Set<string>();
    for (const p of items) {
      if (p.remoteGroup) remote.add(p.remoteGroup);
      if (p.customGroup) custom.add(p.customGroup);
    }
    return {
      remote: [...remote].sort(),
      custom: [...custom].sort(),
    };
  }, [items]);

  useEffect(() => {
    if (loading || !items.length || selectedGroup === "__all__") return;
    const valid = items.some(p => selectedGroup === "__pinned__" ? p.pinned :
      selectedGroup === "custom:" + p.customGroup || selectedGroup === "remote:" + p.remoteGroup);
    if (!valid) setSelectedGroup("__all__");
  }, [loading, items, selectedGroup]);

  // 过滤 + 置顶优先排序
  const filtered = useMemo(() => {
    const kw = query.trim().toLowerCase();
    return items
      .filter((p) => {
        if (statusFilter === "updating" && p.isFinished) return false;
        if (statusFilter === "finished" && !p.isFinished) return false;
        if (selectedGroup === "__pinned__" && !p.pinned) return false;
        if (selectedGroup.startsWith("custom:") && p.customGroup !== selectedGroup.slice(7)) return false;
        if (selectedGroup.startsWith("remote:") && p.remoteGroup !== selectedGroup.slice(7)) return false;
        if (kw) {
          const hay = `${p.title} ${p.author} ${p.intro} ${p.remoteGroup} ${p.customGroup}`.toLowerCase();
          if (!hay.includes(kw)) return false;
        }
        return true;
      })
      .sort((a, b) => {
        if (a.pinned !== b.pinned) return a.pinned ? -1 : 1;
        return (b.lastStudiedAt || 0) - (a.lastStudiedAt || 0);
      });
  }, [items, query, statusFilter, selectedGroup]);

  // 按分组聚合段落
  const sections = useMemo(() => {
    if (groupBy === "none") {
      return [{ title: "", list: filtered }];
    }
    const pinned = filtered.filter((p) => p.pinned);
    const rest = filtered.filter((p) => !p.pinned);
    const map = new Map<string, Product[]>();
    const ungrouped: Product[] = [];
    for (const p of rest) {
      const g = groupBy === "custom" ? p.customGroup : p.remoteGroup;
      if (!g) {
        ungrouped.push(p);
      } else {
        if (!map.has(g)) map.set(g, []);
        map.get(g)!.push(p);
      }
    }
    const out: { title: string; list: Product[] }[] = [];
    if (pinned.length) out.push({ title: "置顶", list: pinned });
    for (const [g, list] of [...map.entries()].sort((a, b) => a[0].localeCompare(b[0], "zh-CN"))) {
      out.push({ title: g, list });
    }
    if (ungrouped.length) {
      out.push({ title: groupBy === "custom" ? "未设自定义分组" : "未分组", list: ungrouped });
    }
    return out;
  }, [filtered, groupBy]);

  const openProduct = (p: Product) => {
    anchor.current = p.enid;
    navigate(
      buildContentRoute({
        enid: p.enid,
        kind: p.kind,
        category: p.category,
        aliasId: p.aliasId,
      }),
    );
  };

  return (
    <div style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "column", background: "var(--paper)" }}>
      {/* 48px 顶栏 */}
      <header className="sip-topbar wails-drag" style={{ whiteSpace: "nowrap", flexWrap: "wrap", height: "auto", minHeight: 48, gap: 6, paddingBlock: 6 }}>
        <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
          {(["bauhinia", "odob", "ebook"] as Category[]).map((cat) => {
            const active = category === cat;
            return (
              <button
                key={cat}
                type="button"
                onClick={() => navigate({ view: "library", category: cat })}
                style={{
                  height: 28,
                  padding: "0 10px",
                  borderRadius: 6,
                  fontSize: 13,
                  fontWeight: active ? 600 : 500,
                  background: active ? "var(--card)" : "transparent",
                  color: active ? "var(--ink)" : "var(--muted)",
                  border: `1px solid ${active ? "var(--border)" : "transparent"}`,
                }}
              >
                {CATEGORY_META[cat].label}
              </button>
            );
          })}
          <span style={{ fontSize: 12, color: "var(--muted)", marginLeft: 4 }}>
            {filtered.length} / {items.length}
          </span>
        </div>

        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          {/* 搜索框 */}
          <div style={{ position: "relative", display: "inline-flex", alignItems: "center" }}>
            <Search
              size={13}
              style={{ position: "absolute", left: 9, color: "var(--muted)", pointerEvents: "none" }}
            />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={`搜索${CATEGORY_META[category].label}…`}
              className="sip-input"
              style={{ height: 28, width: "clamp(124px, calc(100vw - 950px), 196px)", paddingLeft: 28, paddingRight: query ? 24 : 10 }}
            />
            {query && (
              <button
                type="button"
                aria-label="清空搜索"
                onClick={() => setQuery("")}
                style={{ position: "absolute", right: 6, color: "var(--muted)", display: "inline-flex" }}
              >
                <X size={13} />
              </button>
            )}
          </div>

          {/* 分组聚合切换 */}
          <Popover
            focusFirst
      align="end"
            width={200}
            trigger={
              <Button variant="secondary" size="md" active={groupBy !== "none"} icon={<FolderTree size={13.5} />}>
                {groupBy === "none" ? "分组聚合" : groupBy === "remote" ? "按得到分组" : "按自定义分组"}
              </Button>
            }
          >
            {(close) => (
              <div style={{ display: "flex", flexDirection: "column", gap: 4 }}>
                {(
                  [
                    { id: "none", label: "平铺展示（置顶优先）" },
                    { id: "remote", label: "按得到远程分组聚合" },
                    { id: "custom", label: "按自定义分组聚合" },
                  ] as { id: GroupByMode; label: string }[]
                ).map((opt) => (
                  <button
                    key={opt.id}
                    type="button"
                    onClick={() => {
                      setGroupBy(opt.id);
                      close();
                    }}
                    style={{
                      padding: "7px 8px",
                      borderRadius: 6,
                      textAlign: "left",
                      fontSize: 12.5,
                      fontWeight: groupBy === opt.id ? 600 : 400,
                      background: groupBy === opt.id ? "var(--card)" : "transparent",
                      color: "var(--ink)",
                    }}
                  >
                    {opt.label}
                  </button>
                ))}
              </div>
            )}
          </Popover>

          {/* 核心书房批量建库（课程与听书分类） */}
          {(category === "bauhinia" || category === "odob") && (
            <Button
              variant="secondary"
              size="md"
              data-testid="library-batch-prefetch-btn"
              icon={<Database size={13.5} />}
              onClick={() => setBatchOpen(true)}
            >
              批量建库
            </Button>
          )}

          {/* 电子书双栏书摘入口 */}
          {category === "ebook" && (
            <Button
              variant="secondary"
              size="md"
              icon={<BookOpen size={13.5} />}
              onClick={() => navigate({ view: "ebook" })}
            >
              书摘双栏
            </Button>
          )}

          {/* 网格 / 列表切换 */}
          <div
            style={{
              display: "inline-flex",
              padding: 2,
              borderRadius: 6,
              background: "var(--list)",
              border: "1px solid var(--border)",
            }}
          >
            <button
              type="button"
              title="网格视图"
              data-testid="library-view-grid"
              onClick={() => changeViewMode("grid")}
              style={{
                width: 26,
                height: 22,
                borderRadius: 4,
                display: "inline-flex",
                alignItems: "center",
                justifyContent: "center",
                background: viewMode === "grid" ? "var(--paper)" : "transparent",
                color: viewMode === "grid" ? "var(--ink)" : "var(--muted)",
              }}
            >
              <LayoutGrid size={13} />
            </button>
            <button
              type="button"
              title="列表视图"
              data-testid="library-view-list"
              onClick={() => changeViewMode("list")}
              style={{
                width: 26,
                height: 22,
                borderRadius: 4,
                display: "inline-flex",
                alignItems: "center",
                justifyContent: "center",
                background: viewMode === "list" ? "var(--paper)" : "transparent",
                color: viewMode === "list" ? "var(--ink)" : "var(--muted)",
              }}
            >
              <List size={13.5} />
            </button>
          </div>

          <Button
            variant="secondary"
            size="md"
            data-testid="library-refresh-btn"
            loading={syncing}
            icon={<RefreshCw size={13} />}
            onClick={() => void load(true)}
          >
            同步
          </Button>
        </div>
      </header>

      {/* 分组与完结状态筛选条 */}
      {(allGroups.custom.length > 0 || allGroups.remote.length > 0 || items.some((p) => p.pinned) || category === "bauhinia") && (
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 12,
            padding: "8px 20px",
            borderBottom: "1px solid var(--border)",
            background: "var(--list)",
            overflowX: "auto",
            flexShrink: 0,
          }}
        >
          <div style={{ display: "flex", alignItems: "center", gap: 6, flexWrap: "nowrap" }}>
            <FilterChip active={selectedGroup === "__all__"} onClick={() => setSelectedGroup("__all__")}>
              全部
            </FilterChip>
            {items.some((p) => p.pinned) && (
              <FilterChip active={selectedGroup === "__pinned__"} onClick={() => setSelectedGroup("__pinned__")}>
                置顶
              </FilterChip>
            )}
            {allGroups.custom.map((g) => (
              <FilterChip
                key={`c-${g}`}
                active={selectedGroup === `custom:${g}`}
                onClick={() => setSelectedGroup(`custom:${g}`)}
              >
                ★ {g}
              </FilterChip>
            ))}
            {allGroups.remote.map((g) => (
              <FilterChip
                key={`r-${g}`}
                active={selectedGroup === `remote:${g}`}
                onClick={() => setSelectedGroup(`remote:${g}`)}
              >
                {g}
              </FilterChip>
            ))}
          </div>

          {category === "bauhinia" && (
            <div style={{ display: "flex", alignItems: "center", gap: 4, flexShrink: 0 }}>
              {(
                [
                  { id: "all", label: "全部状态" },
                  { id: "updating", label: "连载中" },
                  { id: "finished", label: "已完结" },
                ] as const
              ).map((st) => (
                <FilterChip key={st.id} active={statusFilter === st.id} onClick={() => setStatusFilter(st.id)}>
                  {st.label}
                </FilterChip>
              ))}
            </div>
          )}
        </div>
      )}

      {/* 内容列表区 */}
      <div ref={listRef} onScroll={e => { scroll.current = e.currentTarget.scrollTop; }}
        style={{ flex: 1, overflowY: "auto", padding: "20px 24px 36px" }}>
        {loading ? (
          <div style={{ padding: "60px 0", display: "flex", justifyContent: "center" }}>
            <Spinner label={`正在加载${CATEGORY_META[category].label}…`} />
          </div>
        ) : filtered.length === 0 ? (
          <EmptyState
            title={items.length === 0 ? `暂无${CATEGORY_META[category].label}` : "没有匹配的内容"}
            description={items.length === 0 ? CATEGORY_META[category].emptyHint : "试试换个搜索词或切换分组筛选。"}
            action={
              items.length === 0 ? (
                <Button variant="primary" loading={syncing} onClick={() => void load(true)}>
                  立即同步书房
                </Button>
              ) : (
                <Button
                  variant="secondary"
                  onClick={() => {
                    setQuery("");
                    setSelectedGroup("__all__");
                    setStatusFilter("all");
                  }}
                >
                  重置筛选
                </Button>
              )
            }
          />
        ) : (
          <div style={{ maxWidth: 1120, margin: "0 auto", display: "flex", flexDirection: "column", gap: 26 }}>
            {sections.map((sec, idx) => (
              <section key={sec.title || idx}>
                {sec.title && (
                  <div
                    style={{
                      display: "flex",
                      alignItems: "center",
                      gap: 8,
                      marginBottom: 12,
                      paddingBottom: 6,
                      borderBottom: "1px solid var(--border)",
                    }}
                  >
                    <span style={{ fontSize: 13.5, fontWeight: 600, color: "var(--ink)" }}>{sec.title}</span>
                    <span style={{ fontSize: 12, color: "var(--muted)" }}>{sec.list.length}</span>
                  </div>
                )}

                {viewMode === "grid" ? (
                  <div
                    style={{
                      display: "grid",
                      gridTemplateColumns:
                        category === "ebook"
                          ? "repeat(auto-fill, minmax(156px, 1fr))"
                          : "repeat(auto-fill, minmax(228px, 1fr))",
                      gap: 14,
                    }}
                  >
                    {sec.list.map((p) => (
                      <ProductGridCard
                        key={p.enid}
                        product={p}
                        onOpen={() => openProduct(p)}
                        onTogglePin={(e) => void handleTogglePin(p, e)}
                        onEditGroup={() => {
                          setEditingGroupProduct(p);
                          setGroupDraft(p.customGroup || "");
                        }}
                      />
                    ))}
                  </div>
                ) : (
                  <div
                    style={{
                      display: "flex",
                      flexDirection: "column",
                      border: "1px solid var(--border)",
                      borderRadius: 10,
                      overflow: "hidden",
                      background: "var(--list)",
                    }}
                  >
                    {sec.list.map((p, rIdx) => (
                      <ProductListRow
                        key={p.enid}
                        product={p}
                        isLast={rIdx === sec.list.length - 1}
                        onOpen={() => openProduct(p)}
                        onTogglePin={(e) => void handleTogglePin(p, e)}
                        onEditGroup={() => {
                          setEditingGroupProduct(p);
                          setGroupDraft(p.customGroup || "");
                        }}
                      />
                    ))}
                  </div>
                )}
              </section>
            ))}
          </div>
        )}
      </div>

      {/* 自定义分组编辑对话框 */}
      <Dialog
        open={Boolean(editingGroupProduct)}
        onClose={() => setEditingGroupProduct(null)}
        title="设置自定义学习分组"
        subtitle={editingGroupProduct?.title}
        width={400}
        footer={
          <>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setGroupDraft("");
              }}
            >
              清空分组
            </Button>
            <div style={{ display: "flex", gap: 8 }}>
              <Button variant="secondary" onClick={() => setEditingGroupProduct(null)}>
                取消
              </Button>
              <Button variant="primary" onClick={() => void handleSaveCustomGroup()}>
                保存
              </Button>
            </div>
          </>
        }
      >
        <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>
          <input
            type="text"
            value={groupDraft}
            onChange={(e) => setGroupDraft(e.target.value)}
            placeholder="例如：本月精读 / 经济学专题 / 睡前听书"
            className="sip-input"
            style={{ width: "100%", height: 34 }}
            data-initial-focus
            onKeyDown={(e) => {
              if (!e.nativeEvent.isComposing && e.nativeEvent.keyCode !== 229 && e.key === "Enter") void handleSaveCustomGroup();
            }}
          />
          {allGroups.custom.length > 0 && (
            <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
              {allGroups.custom.map((g) => (
                <button
                  key={g}
                  type="button"
                  onClick={() => setGroupDraft(g)}
                  style={{
                    padding: "3px 9px",
                    borderRadius: 6,
                    fontSize: 12,
                    background: groupDraft === g ? "var(--card)" : "var(--list)",
                    border: "1px solid var(--border)",
                    color: "var(--ink)",
                  }}
                >
                  {g}
                </button>
              ))}
            </div>
          )}
        </div>
      </Dialog>

      <BatchPrefetchDrawer
        open={batchOpen}
        onClose={() => setBatchOpen(false)}
        category={category === "odob" ? "odob" : "bauhinia"}
      />
    </div>
  );
}

function FilterChip({
  active,
  onClick,
  children,
}: {
  active: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      style={{
        height: 24,
        padding: "0 9px",
        borderRadius: 6,
        fontSize: 12,
        fontWeight: active ? 600 : 400,
        whiteSpace: "nowrap",
        background: active ? "var(--paper)" : "transparent",
        color: active ? "var(--ink)" : "var(--muted)",
        border: `1px solid ${active ? "var(--border)" : "transparent"}`,
      }}
    >
      {children}
    </button>
  );
}

function ProductActionMenu({
  product,
  onTogglePin,
  onEditGroup,
}: {
  product: Product;
  onTogglePin: (e: React.MouseEvent) => void;
  onEditGroup: () => void;
}) {
  return (
    <Popover
      focusFirst
      align="end"
      width={168}
      trigger={
        <button
          type="button"
          aria-label="更多操作"
          className="sip-btn sip-btn--ghost sip-btn--icon"
          style={{ width: 24, height: 24 }}
        >
          <MoreHorizontal size={14} />
        </button>
      }
    >
      {(close) => (
        <div style={{ display: "flex", flexDirection: "column", gap: 4 }}>
          <button
            type="button"
            onClick={(e) => {
              close();
              onTogglePin(e);
            }}
            style={{
              display: "flex",
              alignItems: "center",
              gap: 8,
              padding: "6px 8px",
              borderRadius: 6,
              fontSize: 12.5,
              color: "var(--ink)",
              textAlign: "left",
            }}
          >
            <Pin size={13} />
            <span>{product.pinned ? "取消置顶" : "置顶到书房"}</span>
          </button>
          <button
            type="button"
            onClick={() => {
              close();
              onEditGroup();
            }}
            style={{
              display: "flex",
              alignItems: "center",
              gap: 8,
              padding: "6px 8px",
              borderRadius: 6,
              fontSize: 12.5,
              color: "var(--ink)",
              textAlign: "left",
            }}
          >
            <Tag size={13} />
            <span>设置自定义分组…</span>
          </button>
        </div>
      )}
    </Popover>
  );
}

function ProductGridCard({
  product,
  onOpen,
  onTogglePin,
  onEditGroup,
}: {
  product: Product;
  onOpen: () => void;
  onTogglePin: (e: React.MouseEvent) => void;
  onEditGroup: () => void;
}) {
  const isEbook = product.category === "ebook";

  if (isEbook) {
    return (
      <div
        data-testid={`product-card-${product.enid}`}
        data-product={product.enid} onClick={onOpen}
        style={{
          cursor: "pointer",
          display: "flex",
          flexDirection: "column",
          gap: 8,
          padding: 10,
          borderRadius: 10,
          background: "var(--list)",
          border: "1px solid var(--border)",
        }}
      >
        <div
          style={{
            width: "100%",
            aspectRatio: "3 / 4",
            borderRadius: 7,
            overflow: "hidden",
            background: "var(--card)",
            border: "1px solid var(--border)",
          }}
        >
          {product.cover && (
            <img
              src={imgUrl(product.cover)}
              alt={product.title}
              style={{ width: "100%", height: "100%", objectFit: "cover" }}
            />
          )}
        </div>
        <div style={{ display: "flex", alignItems: "flex-start", justifyContent: "space-between", gap: 4 }}>
          <div style={{ minWidth: 0 }}>
            <div
              style={{
                fontSize: 13,
                fontWeight: 600,
                color: "var(--ink)",
                display: "-webkit-box",
                WebkitLineClamp: 2,
                WebkitBoxOrient: "vertical",
                overflow: "hidden",
              }}
            >
              {product.pinned ? "📌 " : ""}
              <button type="button" onClick={e => { e.stopPropagation(); onOpen(); }}
                style={{ font: "inherit", color: "inherit", maxWidth: "100%", textAlign: "left", display: "-webkit-box", WebkitLineClamp: 2, WebkitBoxOrient: "vertical", overflow: "hidden", verticalAlign: "top" }}>
                {product.title}
              </button>
            </div>
            <div style={{ fontSize: 11.5, color: "var(--muted)", marginTop: 2 }}>{product.author}</div>
          </div>
          <ProductActionMenu product={product} onTogglePin={onTogglePin} onEditGroup={onEditGroup} />
        </div>
      </div>
    );
  }

  return (
    <div
      data-testid={`product-card-${product.enid}`}
      data-product={product.enid} onClick={onOpen}
      style={{
        cursor: "pointer",
        display: "flex",
        flexDirection: "column",
        justifyContent: "space-between",
        gap: 12,
        padding: 14,
        borderRadius: 10,
        background: "var(--list)",
        border: "1px solid var(--border)",
      }}
    >
      <div style={{ display: "flex", gap: 12 }}>
        {product.cover ? (
          <img
            src={imgUrl(product.cover)}
            alt={product.title}
            style={{
              width: 58,
              height: 58,
              borderRadius: 8,
              objectFit: "cover",
              border: "1px solid var(--border)",
              flexShrink: 0,
            }}
          />
        ) : (
          <div
            style={{
              width: 58,
              height: 58,
              borderRadius: 8,
              background: "var(--card)",
              border: "1px solid var(--border)",
              flexShrink: 0,
            }}
          />
        )}
        <div style={{ minWidth: 0, flex: 1 }}>
          <div style={{ display: "flex", alignItems: "flex-start", justifyContent: "space-between", gap: 4 }}>
            <div
              style={{
                fontSize: 13.5,
                fontWeight: 600,
                color: "var(--ink)",
                lineHeight: 1.38,
                display: "-webkit-box",
                WebkitLineClamp: 2,
                WebkitBoxOrient: "vertical",
                overflow: "hidden",
              }}
            >
              <button type="button" onClick={e => { e.stopPropagation(); onOpen(); }}
                style={{ font: "inherit", color: "inherit", maxWidth: "100%", textAlign: "left", display: "-webkit-box", WebkitLineClamp: 2, WebkitBoxOrient: "vertical", overflow: "hidden", verticalAlign: "top" }}>
                {product.title}
              </button>
            </div>
            <ProductActionMenu product={product} onTogglePin={onTogglePin} onEditGroup={onEditGroup} />
          </div>
          <div style={{ fontSize: 12, color: "var(--muted)", marginTop: 4 }}>{product.author}</div>
        </div>
      </div>

      <div>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            fontSize: 11.5,
            color: "var(--muted)",
            marginBottom: 6,
          }}
        >
          <span>
            {product.pinned && <span style={{ color: "var(--accent)", marginRight: 6 }}>置顶</span>}
            {product.customGroup
              ? product.customGroup
              : product.remoteGroup
                ? product.remoteGroup
                : product.totalCount > 1
                  ? `${product.publishCount}/${product.totalCount} 讲`
                  : "单本解读"}
          </span>
          <span>{product.progress || 0}%</span>
        </div>
        <div style={{ height: 3, borderRadius: 99, background: "var(--card)", overflow: "hidden" }}>
          <div
            style={{
              width: `${Math.min(100, Math.max(0, product.progress || 0))}%`,
              height: "100%",
              background: "var(--accent-dot)",
            }}
          />
        </div>
      </div>
    </div>
  );
}

function ProductListRow({
  product,
  isLast,
  onOpen,
  onTogglePin,
  onEditGroup,
}: {
  product: Product;
  isLast: boolean;
  onOpen: () => void;
  onTogglePin: (e: React.MouseEvent) => void;
  onEditGroup: () => void;
}) {
  return (
    <div
      data-testid={`product-row-${product.enid}`}
      data-product={product.enid} onClick={onOpen}
      style={{
        cursor: "pointer",
        display: "flex",
        alignItems: "center",
        justifyContent: "space-between",
        gap: 14,
        padding: "10px 14px",
        background: "var(--paper)",
        borderBottom: isLast ? "none" : "1px solid var(--border)",
      }}
    >
      <div style={{ display: "flex", alignItems: "center", gap: 12, minWidth: 0, flex: 1 }}>
        {product.cover && (
          <img
            src={imgUrl(product.cover)}
            alt={product.title}
            style={{
              width: 38,
              height: product.category === "ebook" ? 50 : 38,
              borderRadius: 6,
              objectFit: "cover",
              border: "1px solid var(--border)",
              flexShrink: 0,
            }}
          />
        )}
        <div style={{ minWidth: 0, flex: 1 }}>
          <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
            {product.pinned && <Pin size={12} style={{ color: "var(--accent)", flexShrink: 0 }} />}
            <span
              style={{
                fontSize: 13.5,
                fontWeight: 600,
                color: "var(--ink)",
                overflow: "hidden",
                textOverflow: "ellipsis",
                whiteSpace: "nowrap",
              }}
            >
              <button type="button" onClick={e => { e.stopPropagation(); onOpen(); }}
                style={{ font: "inherit", color: "inherit", maxWidth: "100%", textAlign: "left", whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis", verticalAlign: "top" }}>
                {product.title}
              </button>
            </span>
          </div>
          <div
            style={{
              fontSize: 12,
              color: "var(--muted)",
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
              marginTop: 2,
            }}
          >
            {product.author}
            {product.intro ? ` · ${product.intro}` : ""}
          </div>
        </div>
      </div>

      <div style={{ display: "flex", alignItems: "center", gap: 14, flexShrink: 0, fontSize: 12, color: "var(--muted)" }}>
        {(product.customGroup || product.remoteGroup) && (
          <span>{product.customGroup || product.remoteGroup}</span>
        )}
        {product.totalCount > 1 && (
          <span>
            {product.publishCount}/{product.totalCount} 讲
          </span>
        )}
        <span style={{ width: 44, textAlign: "right" }}>{product.progress || 0}%</span>
        <ProductActionMenu product={product} onTogglePin={onTogglePin} onEditGroup={onEditGroup} />
      </div>
    </div>
  );
}

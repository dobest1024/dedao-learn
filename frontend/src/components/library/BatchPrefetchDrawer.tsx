import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { CheckSquare, Pause, Search, ShieldCheck, Square, X, Zap } from "lucide-react";
import { api, type Category, type Product } from "../../api/client";
import {
  learnApi,
  type BatchPrefetchItem,
  type BatchPrefetchStatus,
} from "../../api/learnApi";
import { useAppStore } from "../../stores/app";
import { Button, EmptyState, Spinner } from "../common";
import "./batchPrefetch.css";

export interface BatchPrefetchDrawerProps {
  open: boolean;
  onClose: () => void;
  /** 当前书房分类（课程 bauhinia / 听书 odob），默认 bauhinia */
  category?: Category;
  /** 可直接传入书房清单；不传则按 category 读取本地书房缓存 */
  products?: Product[];
  loadProducts?: (category: Category) => Promise<Product[]>;
  loadStatus?: () => Promise<BatchPrefetchStatus>;
  startBatch?: (productEnids: string[]) => Promise<BatchPrefetchStatus>;
  stopBatch?: () => Promise<{ stopped: boolean; status: BatchPrefetchStatus }>;
  pollMs?: number;
}

const CATEGORY_TABS: { id: Category; label: string }[] = [
  { id: "bauhinia", label: "课程" },
  { id: "odob", label: "听书" },
];

function itemStatusLabel(it?: BatchPrefetchItem): string {
  if (!it) return "";
  switch (it.status) {
    case "queued":
      return "排队中";
    case "running":
      return "缓存中";
    case "done":
      return "已完成";
    case "skipped":
      return it.error || "已跳过";
    case "paused":
      return "已暂停";
    case "error":
      return it.error || "失败";
    default:
      return String(it.status);
  }
}

/**
 * 核心书房批量低速建库抽屉：多选课程/听书 → 加入后台缓存队列（单讲间隔 ≥1.8s、跳过未购与已缓存讲）→ 实时进度 / 暂停。
 */
export function BatchPrefetchDrawer({
  open,
  onClose,
  category: initialCategory = "bauhinia",
  products: externalProducts,
  loadProducts,
  loadStatus,
  startBatch,
  stopBatch,
  pollMs = 2000,
}: BatchPrefetchDrawerProps) {
  const toast = useAppStore((s) => s.toast);
  const fns = useRef({ loadProducts, loadStatus, startBatch, stopBatch });
  fns.current = { loadProducts, loadStatus, startBatch, stopBatch };

  const [category, setCategory] = useState<Category>(initialCategory === "odob" ? "odob" : "bauhinia");
  const [list, setList] = useState<Product[]>([]);
  const [loading, setLoading] = useState(false);
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const [status, setStatus] = useState<BatchPrefetchStatus | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) setCategory(initialCategory === "odob" ? "odob" : "bauhinia");
  }, [open, initialCategory]);

  // 读取清单
  useEffect(() => {
    if (!open) return;
    if (externalProducts) {
      setList(externalProducts.filter((p) => p.kind !== "ebook"));
      return;
    }
    let alive = true;
    setLoading(true);
    (async () => {
      try {
        const rows = await (fns.current.loadProducts ?? ((c: Category) => api.library(c)))(category);
        if (alive) setList(rows.filter((p) => p.kind !== "ebook"));
      } catch (e) {
        if (alive) toast((e as Error).message || "读取书房失败", "error");
      } finally {
        if (alive) setLoading(false);
      }
    })();
    return () => {
      alive = false;
    };
  }, [open, category, externalProducts, toast]);

  const refreshStatus = useCallback(async () => {
    try {
      const s = await (fns.current.loadStatus ?? learnApi.batchPrefetchStatus)();
      setStatus(s);
    } catch {
      /* 静默 */
    }
  }, []);

  useEffect(() => {
    if (open) void refreshStatus();
  }, [open, refreshStatus]);

  const running = status?.status === "running";
  useEffect(() => {
    if (!open || !running) return;
    const t = window.setInterval(() => void refreshStatus(), pollMs);
    return () => window.clearInterval(t);
  }, [open, running, pollMs, refreshStatus]);

  // Esc 关闭
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  const itemMap = useMemo(() => {
    const m = new Map<string, BatchPrefetchItem>();
    for (const it of status?.items ?? []) m.set(it.enid, it);
    return m;
  }, [status]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return list;
    return list.filter((p) => `${p.title} ${p.author}`.toLowerCase().includes(q));
  }, [list, query]);

  const allChecked = filtered.length > 0 && filtered.every((p) => selected.has(p.enid));

  const toggleAll = () => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (allChecked) filtered.forEach((p) => next.delete(p.enid));
      else filtered.forEach((p) => next.add(p.enid));
      return next;
    });
  };

  const toggleOne = (enid: string) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(enid)) next.delete(enid);
      else next.add(enid);
      return next;
    });
  };

  const enqueue = async () => {
    if (selected.size === 0 || busy) return;
    setBusy(true);
    try {
      const s = await (fns.current.startBatch ?? learnApi.startBatchPrefetch)(Array.from(selected));
      setStatus(s);
      setSelected(new Set());
      toast(`已加入后台缓存队列，将温和低速逐讲缓存`, "success");
    } catch (e) {
      toast((e as Error).message || "加入队列失败", "error");
    } finally {
      setBusy(false);
    }
  };

  const pause = async () => {
    setBusy(true);
    try {
      const r = await (fns.current.stopBatch ?? learnApi.stopBatchPrefetch)();
      if (r?.status) setStatus(r.status);
      else void refreshStatus();
      toast("已停止并清空队列（已存文稿保留）", "info");
    } catch (e) {
      toast((e as Error).message || "暂停失败", "error");
    } finally {
      setBusy(false);
    }
  };

  if (!open || typeof document === "undefined") return null;

  const doneP = status?.doneProducts ?? (status?.items ?? []).filter((i) => i.status === "done" || i.status === "skipped").length;
  const totalP = status?.totalProducts ?? status?.items?.length ?? 0;
  const cachedL = status?.cachedLessons ?? 0;
  const totalL = status?.totalLessons ?? 0;
  const pct = totalL > 0 ? Math.round((cachedL / totalL) * 100) : totalP > 0 ? Math.round((doneP / totalP) * 100) : 0;
  const currentTitle =
    status?.currentEnid &&
    (itemMap.get(status.currentEnid)?.title || list.find((p) => p.enid === status.currentEnid)?.title);

  return createPortal(
    <div
      className="dd-bp-mask"
      role="dialog"
      aria-modal="true"
      aria-label="批量建库"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <aside className="dd-bp-drawer" data-testid="batch-prefetch-drawer">
        <header className="dd-bp-head">
          <div className="dd-bp-title">批量建库</div>
          <div className="dd-bp-tabs">
            {CATEGORY_TABS.map((t) => (
              <button
                key={t.id}
                type="button"
                className={`dd-bp-tab ${category === t.id ? "is-active" : ""}`}
                onClick={() => setCategory(t.id)}
                disabled={Boolean(externalProducts)}
              >
                {t.label}
              </button>
            ))}
          </div>
          <button type="button" className="sip-btn sip-btn--ghost sip-btn--icon" aria-label="关闭" onClick={onClose}>
            <X size={15} />
          </button>
        </header>

        <div className="dd-bp-note">
          <ShieldCheck size={13} />
          <span>
            后台单实例串行缓存，单讲间隔 ≥1.8 秒并礼让你正在读的内容；自动跳过未购与已缓存讲，遇风控立即暂停。缓存后可离线阅读、并让「问书房」与关联旧知覆盖整门课。
          </span>
        </div>

        {status && status.status !== "idle" && (
          <div className="dd-bp-progress" data-testid="batch-prefetch-progress">
            <div className="dd-bp-progress-row">
              <span>
                {running ? "正在缓存" : status.status === "paused" ? "已暂停" : status.status === "done" ? "全部完成" : status.status}
                {currentTitle ? ` · ${currentTitle}` : ""}
              </span>
              <span className="dd-bp-muted">
                {doneP}/{totalP} 门{totalL > 0 ? ` · ${cachedL}/${totalL} 讲` : ""}
              </span>
            </div>
            <div className="dd-bp-bar">
              <div className="dd-bp-bar-fill" style={{ width: `${pct}%` }} />
            </div>
            {status.error ? <div className="dd-bp-error">{status.error}</div> : null}
          </div>
        )}

        <div className="dd-bp-toolbar">
          <div className="dd-bp-search">
            <Search size={13} />
            <input
              value={query}
              placeholder="搜索书房"
              onChange={(e) => setQuery(e.target.value)}
              data-testid="batch-prefetch-search"
            />
          </div>
          <button type="button" className="dd-bp-all" onClick={toggleAll} disabled={filtered.length === 0}>
            {allChecked ? <CheckSquare size={13} /> : <Square size={13} />}
            全选
          </button>
        </div>

        <div className="dd-bp-list">
          {loading ? (
            <div className="dd-bp-center">
              <Spinner size={14} label="读取书房…" />
            </div>
          ) : filtered.length === 0 ? (
            <EmptyState compact title={query ? "没有匹配的内容" : "书房暂无内容"} />
          ) : (
            filtered.map((p) => {
              const it = itemMap.get(p.enid);
              const checked = selected.has(p.enid);
              const total = it?.totalLessons ?? p.publishCount ?? p.totalCount ?? 0;
              return (
                <label key={p.enid} className={`dd-bp-row ${checked ? "is-checked" : ""}`}>
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() => toggleOne(p.enid)}
                    data-testid={`batch-prefetch-item-${p.enid}`}
                  />
                  <div className="dd-bp-row-main">
                    <div className="dd-bp-row-title" title={p.title}>
                      {p.title}
                    </div>
                    <div className="dd-bp-row-sub">
                      {p.author ? `${p.author} · ` : ""}
                      {typeof it?.cachedLessons === "number" ? `已缓存 ${it.cachedLessons}/${total} 讲` : `共 ${total} 讲`}
                    </div>
                  </div>
                  {it ? <span className="dd-bp-row-status">{itemStatusLabel(it)}</span> : null}
                </label>
              );
            })
          )}
        </div>

        <footer className="dd-bp-foot">
          <span className="dd-bp-muted">已选 {selected.size} 项</span>
          <div className="dd-bp-foot-actions">
            {running && (
              <Button size="sm" variant="secondary" icon={<Pause size={12} />} loading={busy} onClick={() => void pause()}>
                停止并清空队列
              </Button>
            )}
            <Button
              size="sm"
              variant="primary"
              icon={<Zap size={12} />}
              disabled={selected.size === 0}
              loading={busy && !running}
              onClick={() => void enqueue()}
              data-testid="batch-prefetch-enqueue"
            >
              加入后台缓存队列
            </Button>
          </div>
        </footer>
      </aside>
    </div>,
    document.body,
  );
}

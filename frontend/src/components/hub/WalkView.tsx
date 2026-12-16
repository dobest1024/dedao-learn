import React, { useCallback, useEffect, useState } from "react";
import { ArrowLeft, ArrowRight, Copy, ExternalLink, Image as ImageIcon, Shuffle } from "lucide-react";
import { api, type WalkFilter, type WalkItem } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { resolveReaderFontFamily } from "../../theme/tokens";
import { Button, EmptyState, Spinner } from "../common";

const FILTERS: { id: WalkFilter; label: string }[] = [
  { id: "all", label: "全部" },
  { id: "highlight", label: "我的划线" },
  { id: "note", label: "我的笔记" },
  { id: "elite", label: "课程划重点" },
];

/**
 * 随机漫步（Sip「一页一遇」）：
 * 桌面居中 620px 纸感舞台，按空格键换一条，支持上一条回看、复制、做海报与回到原讲。
 */
export function WalkView() {
  const navigate = useAppStore((s) => s.navigate);
  const settings = useAppStore((s) => s.settings);
  const openPoster = useAppStore((s) => s.openPoster);
  const commandOpen = useAppStore((s) => s.commandOpen);
  const posterDraft = useAppStore((s) => s.posterDraft);
  const toast = useAppStore((s) => s.toast);

  const [filter, setFilter] = useState<WalkFilter>("all");
  const [history, setHistory] = useState<WalkItem[]>([]);
  const [cursor, setCursor] = useState(-1);
  const [loading, setLoading] = useState(true);

  const current: WalkItem | null = cursor >= 0 && cursor < history.length ? history[cursor] : null;

  const drawNext = useCallback(
    async (targetFilter: WalkFilter, resetHistory = false) => {
      setLoading(true);
      try {
        const item = await api.walk(targetFilter);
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
          setHistory((prev) => {
            const trimmed = prev.slice(0, cursor + 1);
            const next = [...trimmed, item];
            setCursor(next.length - 1);
            return next;
          });
        }
      } catch (e) {
        toast((e as Error).message || "抽取漫步内容失败", "error");
      } finally {
        setLoading(false);
      }
    },
    [cursor, toast],
  );

  useEffect(() => {
    void drawNext(filter, true);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filter]);

  const handleNext = useCallback(() => {
    if (loading) return;
    if (cursor + 1 < history.length) {
      setCursor((c) => c + 1);
    } else {
      void drawNext(filter, false);
    }
  }, [loading, cursor, history.length, drawNext, filter]);

  const handlePrev = useCallback(() => {
    if (cursor > 0) setCursor((c) => c - 1);
  }, [cursor]);

  // 仅在漫步页且无输入焦点与遮罩弹窗时响应空格键换一条
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (commandOpen || posterDraft) return;
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA" || (e.target as HTMLElement | null)?.isContentEditable) return;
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
  }, [commandOpen, posterDraft, handleNext, handlePrev, cursor]);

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

  const handleJumpOrigin = () => {
    if (!resolved) return;
    if (resolved.lessonKind === "ebook" || resolved.lessonEnid.startsWith("ebook:")) {
      navigate({
        view: "ebookReader",
        enid: resolved.productEnid,
        fromWalk: true,
      });
      return;
    }
    navigate({
      view: "lesson",
      kind: resolved.lessonKind,
      enid: resolved.lessonEnid,
      productEnid: resolved.productEnid,
      blockIndex:
        typeof resolved.blockIndex === "number" && resolved.blockIndex >= 0
          ? resolved.blockIndex
          : undefined,
      highlightId: resolved.highlightId,
      fromWalk: true,
    });
  };

  return (
    <div style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "column", background: "var(--paper)" }}>
      {/* 48px 顶栏 */}
      <header className="sip-topbar wails-drag">
        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          <Shuffle size={15} style={{ color: "var(--accent)" }} />
          <h1 style={{ margin: 0, fontSize: 14.5, fontWeight: 600 }}>随机漫步</h1>
          <span style={{ fontSize: 12, color: "var(--muted)" }}>一页一遇</span>
        </div>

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
      </header>

      {/* 居中 620px 漫步画布 */}
      <div
        style={{
          flex: 1,
          minHeight: 0,
          overflowY: "auto",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          padding: "36px 28px",
        }}
      >
        {loading && !resolved ? (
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
            <div style={{ fontSize: 13, fontWeight: 600, color: "var(--accent)" }}>{resolved.badge}</div>

            <div
              style={{
                fontFamily: resolveReaderFontFamily(settings.readerFont),
                fontSize: 23,
                lineHeight: 1.85,
                color: "var(--ink)",
                letterSpacing: "0.01em",
                whiteSpace: "pre-wrap",
              }}
            >
              {resolved.text}
            </div>

            {resolved.note && (
              <div
                style={{
                  padding: "13px 16px",
                  borderRadius: 10,
                  background: "var(--list)",
                  border: "1px solid var(--border)",
                  fontSize: 14,
                  lineHeight: 1.7,
                  color: "var(--ink)",
                }}
              >
                <div style={{ fontSize: 11.5, color: "var(--muted)", marginBottom: 4 }}>我的想法</div>
                {resolved.note}
              </div>
            )}

            <div style={{ display: "flex", flexDirection: "column", gap: 3, marginTop: 4 }}>
              <div style={{ fontSize: 13.5, fontWeight: 500, color: "var(--accent)" }}>
                《{resolved.productTitle}》 · {resolved.lessonTitle}
              </div>
              {resolved.author && <div style={{ fontSize: 12.5, color: "var(--muted)" }}>{resolved.author}</div>}
            </div>

            <div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap", paddingTop: 4 }}>
              <Button variant="secondary" icon={<ExternalLink size={13} />} onClick={handleJumpOrigin}>
                回到原讲
              </Button>
              <Button variant="ghost" icon={<Copy size={13} />} onClick={() => void handleCopy()}>
                带出处复制
              </Button>
              <Button
                variant="ghost"
                icon={<ImageIcon size={13} />}
                onClick={() =>
                  openPoster({
                    quote: resolved.text,
                    productTitle: resolved.productTitle,
                    lessonTitle: resolved.lessonTitle,
                    author: resolved.author,
                    note: resolved.note,
                  })
                }
              >
                做金句海报
              </Button>
            </div>
          </article>
        )}
      </div>

      {/* 固定底栏：上一条 / 换一条（空格） */}
      <footer
        style={{
          height: 54,
          borderTop: "1px solid var(--border)",
          background: "var(--list)",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          gap: 12,
          padding: "0 20px",
          flexShrink: 0,
        }}
      >
        <Button variant="secondary" disabled={cursor <= 0} icon={<ArrowLeft size={13.5} />} onClick={handlePrev}>
          上一条
        </Button>
        <Button
          variant="primary"
          data-testid="walk-next-btn"
          loading={loading}
          icon={<Shuffle size={13.5} />}
          onClick={handleNext}
        >
          换一条（空格）
        </Button>
        {history.length > 0 && (
          <span style={{ fontSize: 12, color: "var(--muted)", marginLeft: 4 }}>
            {cursor + 1} / {history.length}
          </span>
        )}
      </footer>
    </div>
  );
}

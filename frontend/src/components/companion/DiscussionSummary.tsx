import React, { useState } from "react";
import { api, type Comment, type DiscussionPoint } from "../../api/client";
import { useAppStore } from "../../stores/app";

export function DiscussionSummary({
  comments,
  title,
  onSaveSummary,
}: {
  comments: Comment[];
  title: string;
  onSaveSummary?: (text: string, reference: string) => void;
}) {
  const [points, setPoints] = useState<DiscussionPoint[]>([]);
  const [summarizedItems, setSummarizedItems] = useState<Comment[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const items = comments
    .filter((c) => !c.isPrivate && c.content?.trim())
    .sort((a, b) => Number(!!b.reply) - Number(!!a.reply))
    .slice(0, 36);
  const sourceItems = points.length && summarizedItems.length ? summarizedItems : items;
  if (!items.length && !points.length) return null;
  async function summarize() {
    const snapshot = items;
    setBusy(true);
    setError("");
    try {
      const r = await api.summarizeComments(
        title,
        snapshot.map(({ content, reply }) => ({ content, reply })),
      );
      setSummarizedItems(snapshot);
      setPoints(r.points);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  function locate(c: Comment) {
    const el = Array.from(
      document.querySelectorAll<HTMLElement>(".dd-comment-card"),
    ).find((e) => e.dataset.testid === "comment-card-list-" + c.id);
    el?.scrollIntoView({ behavior: "smooth", block: "center" });
    el?.animate?.(
      [{ background: "var(--list)" }, { background: "transparent" }],
      2000,
    );
  }
  return (
    <section
      style={{
        background: "var(--list)",
        borderRadius: 10,
        padding: 12,
        fontSize: 12,
        lineHeight: 1.7,
      }}
    >
      <div
        style={{
          display: "flex",
          gap: 6,
          alignItems: "center",
          justifyContent: "space-between",
        }}
      >
        <strong>讨论速读</strong>
        <button
          disabled={busy || !items.length}
          onClick={summarize}
          className="sip-btn sip-btn--secondary sip-btn--sm"
        >
          {busy ? "整理中…" : points.length ? "重新生成" : "AI 速读"}
        </button>
      </div>
      <div style={{ color: "var(--muted)" }}>
        从已加载的 {comments.length} 条中选取 {items.length}{" "}
        条公开留言，优先作者回复。点击后发送正文与回复给导读模型。
      </div>
      {error && <div role="alert">{error}</div>}
      {points.map((p, i) => (
        <div
          key={i}
          style={{
            borderTop: "1px solid var(--border)",
            paddingTop: 8,
            marginTop: 8,
          }}
        >
          <b style={{ color: "var(--accent)" }}>{p.category}</b>
          <div>{p.text}</div>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 4 }}>
            {Array.from(new Set(p.sources)).map(
              (n) =>
                sourceItems[n - 1] && (
                  <button
                    className="sip-btn sip-btn--ghost sip-btn--sm"
                    key={n}
                    onClick={() => locate(sourceItems[n - 1])}
                  >
                    原留言 {n} ↗
                  </button>
                ),
            )}
            {onSaveSummary && <button
              className="sip-btn sip-btn--ghost sip-btn--sm"
              onClick={() => onSaveSummary(p.text, "AI 讨论速读 · " + p.category + "\n" +
                Array.from(new Set(p.sources))
                  .map((n) => sourceItems[n - 1])
                  .filter(Boolean)
                  .map((c) => c.author + " · " + c.content.slice(0, 90))
                  .join("\n"))}
            >保存摘录</button>}
            <button
              className="sip-btn sip-btn--ghost sip-btn--sm"
              onClick={() =>
                useAppStore
                  .getState()
                  .askAiWithSelection(
                    p.text,
                    "结合本讲，分析这条讨论结论的适用条件和局限。",
                  )
              }
            >
              追问
            </button>
          </div>
        </div>
      ))}
    </section>
  );
}

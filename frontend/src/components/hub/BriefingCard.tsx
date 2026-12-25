import React, { useCallback, useEffect, useRef, useState } from "react";
import { api, type DailyBriefing } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { classifyAiError } from "../../utils/aiErrorAction";
import { ReadingTools } from "../common/ReadingTools";
import { Newspaper, RefreshCw, Settings as SettingsIcon } from "lucide-react";

export function BriefingCard() {
  const [list, setList] = useState<DailyBriefing[]>([]);
  const [date, setDate] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const req = useRef(0);
  const navigate = useAppStore((s) => s.navigate);
  const load = useCallback(async (narrate?: boolean) => {
    const id = ++req.current;
    setBusy(true);
    setError("");
    try {
      const r = await api.briefings(narrate);
      if (id !== req.current) return;
      const items = r?.list ?? [];
      setList(items);
      setDate(items[0]?.date || "");
    } catch (e) {
      if (id === req.current) setError((e as Error).message);
    } finally {
      if (id === req.current) setBusy(false);
    }
  }, []);
  useEffect(() => {
    void load();
    let day = new Date().toDateString();
    const timer = setInterval(() => {
      const now = new Date().toDateString();
      if (day !== now) {
        day = now;
        void load();
      }
    }, 60000);
    return () => {
      clearInterval(timer);
      req.current++;
    };
  }, [load]);
  const item = list.find((b) => b.date === date);
  const today = item === list[0];
  const open = (l: NonNullable<DailyBriefing["resume"]>) =>
    l.lessonKind === "ebook"
      ? navigate({
          view: "ebookReader",
          enid: l.productEnid,
          chapterId: l.lessonEnid || undefined,
        })
      : navigate({
          view: "lesson",
          kind: l.lessonKind === "odob" ? "odob" : "course",
          enid: l.lessonEnid,
          productEnid: l.productEnid,
        });
  return (
    <section
      style={{
        border: "1px solid var(--border)",
        borderRadius: 14,
        padding: "16px 20px",
        background: "var(--card)",
        fontSize: 13,
      }}
      aria-label="每日学习简报"
    >
      <div
        style={{
          display: "flex",
          gap: 10,
          alignItems: "center",
          flexWrap: "wrap",
        }}
      >
        <Newspaper size={17} color="var(--accent)" />
        <strong style={{ fontSize: 15 }}>每日学习简报</strong>
        <select
          aria-label="往期简报"
          className="sip-input"
          style={{ height: 28 }}
          value={date}
          onChange={(e) => setDate(e.target.value)}
          disabled={busy}
        >
          {list.map((b) => (
            <option key={b.date} value={b.date}>
              {b.date}
            </option>
          ))}
        </select>
        <span style={{ flex: 1 }} />
        {item && (
          <ReadingTools
            title={date + " 学习简报"}
            text={
              item.script ||
              [
                item.text,
                ...(item.updates ?? []).map(
                  (l) => "近期更新　" + l.productTitle + " " + l.lessonTitle,
                ),
              ].join("\n")
            }
          />
        )}
        {today && (
          <>
            <button
              className="sip-btn sip-btn--secondary sip-btn--sm"
              disabled={busy}
              title="将本期复习摘录、行动和课程标题交给配置的 AI 导读模型"
              onClick={() => load(true)}
            >
              {busy
                ? "整理中…"
                : item?.script
                  ? "重新生成口播"
                  : "生成 AI 口播"}
            </button>
            <button
              title="刷新本地简报"
              className="sip-btn sip-btn--ghost sip-btn--icon"
              disabled={busy}
              onClick={() => load(false)}
            >
              <RefreshCw size={14} />
            </button>
          </>
        )}
      </div>
      {error && (() => {
        const guidance = classifyAiError(error, "ai");
        return (
          <div
            role="alert"
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              flexWrap: "wrap",
              gap: 8,
              marginTop: 8,
              fontSize: 12.5,
              color: "var(--accent)",
            }}
          >
            <span>{error}</span>
            {guidance && (
              <button
                type="button"
                className="sip-btn sip-btn--secondary sip-btn--sm"
                onClick={() => navigate({ view: "settings", tab: guidance.section })}
              >
                <SettingsIcon size={12} /> {guidance.ctaLabel}
              </button>
            )}
          </div>
        );
      })()}
      {item && (
        <>
          <div
            style={{
              lineHeight: 1.9,
              whiteSpace: "pre-wrap",
              marginTop: 10,
              overflowWrap: "anywhere",
            }}
          >
            {item.text}
          </div>
          {item.script && (
            <details style={{ marginTop: 10 }}>
              <summary style={{ cursor: "pointer", color: "var(--accent)" }}>
                查看 AI 口播稿
              </summary>
              <p style={{ lineHeight: 1.8, whiteSpace: "pre-wrap" }}>
                {item.script}
              </p>
            </details>
          )}
          {!!(item.updates ?? []).length && (
            <div style={{ marginTop: 12, color: "var(--muted)" }}>
              近 7 天追课更新 · 根据本地目录
              {(item.updates ?? []).map((l) => (
                <button
                  style={{
                    display: "block",
                    maxWidth: "100%",
                    whiteSpace: "normal",
                    height: "auto",
                    textAlign: "left",
                  }}
                  key={l.lessonEnid}
                  className="sip-btn sip-btn--ghost sip-btn--sm"
                  onClick={() => open(l)}
                >
                  {l.productTitle} · {l.lessonTitle} →
                </button>
              ))}
            </div>
          )}
          {item.resume && (
            <button
              className="sip-btn sip-btn--ghost sip-btn--sm"
              style={{ marginTop: 8, color: "var(--accent)" }}
              onClick={() => open(item.resume!)}
            >
              继续学习 →
            </button>
          )}
        </>
      )}
    </section>
  );
}

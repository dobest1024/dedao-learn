import React, { useState } from "react";
import { api, type Highlight } from "../../api/client";
import { useAppStore } from "../../stores/app";

export function TagEditor({
  item,
  tags,
  filter,
}: {
  item: Highlight;
  tags: string[];
  filter: (t: string) => void;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const text = [item.productTitle, item.lessonTitle, item.note, item.text].join(
    " ",
  );
  const suggestions = Array.from(
    new Set(
      [
        ...tags,
        ...text.matchAll(
          /管理|心理学|决策|认知|经济学|沟通|领导力|投资|学习方法|习惯|商业|思维模型|效率|写作|教育|创业|创新|人工智能/g,
        ),
      ].map((x) => (typeof x === "string" ? x : x[0])),
    ),
  )
    .filter((t) => text.includes(t) && !draft?.split(/[，,\s#]+/).includes(t))
    .slice(0, 5);
  async function save() {
    if (busy || draft === null) return;
    const tags = [...new Set(draft.split(/[，,\s#]+/).filter(Boolean))];
    const store = useAppStore.getState();
    if (tags.length > 20 || tags.some((t) => Array.from(t).length > 32))
      return store.toast("最多 20 个标签，每个不超过 32 字", "error");
    setBusy(true);
    try {
      await api.updateHighlight(item.id, { tags });
      store.bumpHighlights();
      setDraft(null);
    } catch (err) {
      store.toast((err as Error).message, "error");
    } finally {
      setBusy(false);
    }
  }
  return (
    <div
      style={{
        display: "flex",
        gap: 6,
        alignItems: "center",
        flexWrap: "wrap",
      }}
    >
      {draft === null ? (
        <>
          {item.tags?.map((t) => (
            <button
              key={t}
              className="sip-btn sip-btn--secondary sip-btn--sm"
              onClick={() => filter(t)}
            >
              #{t}
            </button>
          ))}
          <button
            className="sip-btn sip-btn--ghost sip-btn--sm"
            onClick={() => setDraft(item.tags?.join(" ") || "")}
          >
            {item.tags?.length ? "编辑标签" : "＋ 标签"}
          </button>
        </>
      ) : (
        <>
          <input
            className="sip-input"
            autoFocus
            placeholder="标签用空格或逗号分隔"
            value={draft}
            disabled={busy}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.nativeEvent.isComposing || e.nativeEvent.keyCode === 229) return;
              if (e.key === "Enter") void save();
              if (e.key === "Escape") setDraft(null);
            }}
          />
          <button
            className="sip-btn sip-btn--primary sip-btn--sm"
            disabled={busy}
            onClick={save}
          >
            保存
          </button>
          <button
            className="sip-btn sip-btn--ghost sip-btn--sm"
            disabled={busy}
            onClick={() => setDraft(null)}
          >
            取消
          </button>
          {suggestions.map((t) => (
            <button
              key={t}
              className="sip-btn sip-btn--ghost sip-btn--sm"
              disabled={busy}
              onClick={() => setDraft((draft + " " + t).trim())}
            >
              ＋ {t}
            </button>
          ))}
        </>
      )}
    </div>
  );
}

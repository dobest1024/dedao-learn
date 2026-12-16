import React, { useLayoutEffect, useMemo, useRef, useState } from "react";

/** 单条留言默认最多显示的行数 */
export const COMMENT_CLAMP_LINES = 5;
/** 无法测量排版（如测试环境）时的长度兜底阈值：约 5 行 × 每行 22 字 */
export const COMMENT_CLAMP_FALLBACK_CHARS = 110;

export function splitCommentParagraphs(text: string): string[] {
  return (text || "")
    .split(/\n+/)
    .map((p) => p.trim())
    .filter(Boolean);
}

/**
 * 留言 / 书评正文：14px、行高 1.75、段间距放大；默认最多 5 行，超出显示「展开 / 收起」。
 */
export function CommentBody({ text, testId }: { text: string; testId?: string }) {
  const [expanded, setExpanded] = useState(false);
  const [overflowing, setOverflowing] = useState<boolean | null>(null);
  const bodyRef = useRef<HTMLDivElement | null>(null);
  const paragraphs = useMemo(() => splitCommentParagraphs(text), [text]);

  useLayoutEffect(() => {
    const el = bodyRef.current;
    if (!el || expanded) return;
    // clientHeight 为 0 说明当前环境无法测量排版，退回长度阈值判定
    if (el.clientHeight > 0) {
      setOverflowing(el.scrollHeight - el.clientHeight > 2);
    } else {
      setOverflowing(null);
    }
  }, [text, expanded]);

  const needsToggle =
    overflowing ?? ((text || "").length > COMMENT_CLAMP_FALLBACK_CHARS || paragraphs.length > COMMENT_CLAMP_LINES);

  return (
    <div className="dd-comment-body-wrap">
      <div
        ref={bodyRef}
        data-testid={testId}
        className={`dd-comment-body ${expanded ? "" : "is-clamped"}`}
        data-clamp-lines={expanded ? undefined : COMMENT_CLAMP_LINES}
      >
        {paragraphs.length <= 1 ? (
          text
        ) : (
          paragraphs.map((p, i) => (
            <p key={i} className="dd-comment-p">
              {p}
            </p>
          ))
        )}
      </div>
      {needsToggle || expanded ? (
        <button
          type="button"
          className="dd-comment-toggle"
          data-testid={testId ? `${testId}-toggle` : undefined}
          aria-expanded={expanded}
          onClick={() => setExpanded((v) => !v)}
        >
          {expanded ? "收起" : "展开"}
        </button>
      ) : null}
    </div>
  );
}

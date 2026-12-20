import { ChevronDown, ChevronRight, Sparkles } from "lucide-react";
import React, { useMemo, useState } from "react";
import type { ChatSourceRef } from "../../api/client";
import { usePlayerStore } from "../../stores/player";
import { parseArtifactsFromMarkdown, splitThinkingAndBody } from "../../utils/aiArtifacts";
import { AiArtifactCard } from "./AiArtifactCard";

/**
 * 轻量安全 Markdown 渲染器（用于 AI 导读与 AI 伴读流式输出）。
 * 不使用 dangerouslySetInnerHTML，纯 React 节点渲染。
 * 支持：
 * - `<think>` 思考过程自动折叠胶囊（流式未闭合自动展开）
 * - `mindmap` / `mermaid` / `svg` / `html` 围栏块交互式 Artifact 卡片
 * - `[S1]` / `[S2]` 原文溯源角标点击跳转
 */

export interface MarkdownBodyProps {
  content: string;
  streaming?: boolean;
  sources?: ChatSourceRef[];
  onSourceClick?: (ref: ChatSourceRef) => void;
  onSeekAudio?: (seconds: number) => void;
}

function renderInline(
  text: string,
  sourceMap?: Map<string, ChatSourceRef>,
  onSourceClick?: (ref: ChatSourceRef) => void,
): React.ReactNode[] {
  const out: React.ReactNode[] = [];
  const tokenRe = /(\*\*[^*]+\*\*|`[^`]+`|\*[^*\n]+\*|\[[Ss]\d+\])/g;
  let last = 0;
  let k = 0;
  let m: RegExpExecArray | null;
  while ((m = tokenRe.exec(text)) !== null) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const tok = m[0];
    if (tok.startsWith("**") && tok.endsWith("**")) {
      out.push(<strong key={k++}>{tok.slice(2, -2)}</strong>);
    } else if (tok.startsWith("`") && tok.endsWith("`")) {
      out.push(
        <code key={k++} className="dd-md-inline-code">
          {tok.slice(1, -1)}
        </code>,
      );
    } else if (tok.startsWith("*") && tok.endsWith("*")) {
      out.push(<em key={k++}>{tok.slice(1, -1)}</em>);
    } else if (/^\[[Ss]\d+\]$/.test(tok) && sourceMap && sourceMap.size > 0) {
      const refId = tok.slice(1, -1).toUpperCase();
      const ref = sourceMap.get(refId);
      if (ref) {
        out.push(
          <button
            key={k++}
            type="button"
            className="dd-md-source-ref"
            data-testid={`source-ref-${ref.id}`}
            title={ref.quote ? `${ref.label || ref.id}：${ref.quote}` : ref.label || ref.id}
            onClick={(e) => {
              e.stopPropagation();
              onSourceClick?.(ref);
            }}
          >
            [{ref.id}]
          </button>,
        );
      } else {
        out.push(tok);
      }
    } else {
      out.push(tok);
    }
    last = m.index + tok.length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

function renderMarkdownBlocks(
  content: string,
  keyPrefix: string,
  sourceMap?: Map<string, ChatSourceRef>,
  onSourceClick?: (ref: ChatSourceRef) => void,
): React.ReactNode[] {
  const lines = (content || "").replace(/\r\n?/g, "\n").split("\n");
  const nodes: React.ReactNode[] = [];
  let i = 0;
  let key = 0;

  while (i < lines.length) {
    const raw = lines[i];
    const line = raw.trimEnd();

    if (!line.trim()) {
      i++;
      continue;
    }

    // 围栏代码块
    if (line.trimStart().startsWith("```")) {
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].trimStart().startsWith("```")) {
        codeLines.push(lines[i]);
        i++;
      }
      if (i < lines.length) i++;
      nodes.push(
        <pre key={`${keyPrefix}-${key++}`} className="dd-md-pre">
          <code>{codeLines.join("\n")}</code>
        </pre>,
      );
      continue;
    }

    // 标题
    const hm = /^(#{1,4})\s+(.+)$/.exec(line.trim());
    if (hm) {
      const lvl = hm[1].length;
      const cls = `dd-md-h dd-md-h${lvl}`;
      nodes.push(
        <div key={`${keyPrefix}-${key++}`} className={cls}>
          {renderInline(hm[2], sourceMap, onSourceClick)}
        </div>,
      );
      i++;
      continue;
    }

    // 分隔线
    if (/^(-{3,}|\*{3,})$/.test(line.trim())) {
      nodes.push(<hr key={`${keyPrefix}-${key++}`} className="dd-md-hr" />);
      i++;
      continue;
    }

    // 引用块（无左竖线，细包边纸卡）
    if (line.trimStart().startsWith(">")) {
      const qLines: string[] = [];
      while (i < lines.length && lines[i].trimStart().startsWith(">")) {
        qLines.push(lines[i].trimStart().replace(/^>\s?/, ""));
        i++;
      }
      nodes.push(
        <blockquote key={`${keyPrefix}-${key++}`} className="dd-md-quote">
          {renderInline(qLines.join(" "), sourceMap, onSourceClick)}
        </blockquote>,
      );
      continue;
    }

    // 无序列表
    if (/^\s*[-*•]\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*[-*•]\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*[-*•]\s+/, "").trim());
        i++;
      }
      nodes.push(
        <ul key={`${keyPrefix}-${key++}`} className="dd-md-ul">
          {items.map((it, idx) => (
            <li key={idx}>{renderInline(it, sourceMap, onSourceClick)}</li>
          ))}
        </ul>,
      );
      continue;
    }

    // 有序列表
    if (/^\s*\d+[.)、]\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*\d+[.)、]\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*\d+[.)、]\s+/, "").trim());
        i++;
      }
      nodes.push(
        <ol key={`${keyPrefix}-${key++}`} className="dd-md-ol">
          {items.map((it, idx) => (
            <li key={idx}>{renderInline(it, sourceMap, onSourceClick)}</li>
          ))}
        </ol>,
      );
      continue;
    }

    // GFM 表格（| a | b | + | --- | --- |）
    if (
      line.trim().includes("|") &&
      i + 1 < lines.length &&
      /^\s*\|?(\s*:?-{3,}:?\s*\|)+\s*:?-{3,}:?\s*\|?\s*$/.test(lines[i + 1])
    ) {
      const parseCells = (row: string) =>
        row
          .trim()
          .replace(/^\|/, "")
          .replace(/\|$/, "")
          .split("|")
          .map((c) => c.trim());
      const headers = parseCells(line);
      i += 2;
      const bodyRows: string[][] = [];
      while (i < lines.length && lines[i].trim() && lines[i].includes("|")) {
        bodyRows.push(parseCells(lines[i]));
        i++;
      }
      nodes.push(
        <div key={`${keyPrefix}-${key++}`} className="dd-md-table-wrap">
          <table className="dd-md-table">
            <thead>
              <tr>
                {headers.map((h, ci) => (
                  <th key={ci}>{renderInline(h, sourceMap, onSourceClick)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {bodyRows.map((row, ri) => (
                <tr key={ri}>
                  {headers.map((_, ci) => (
                    <td key={ci}>{renderInline(row[ci] ?? "", sourceMap, onSourceClick)}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>,
      );
      continue;
    }

    // 普通段落
    const pLines: string[] = [line.trim()];
    i++;
    while (
      i < lines.length &&
      lines[i].trim() &&
      !lines[i].trimStart().startsWith("```") &&
      !lines[i].trimStart().startsWith(">") &&
      !/^(#{1,4})\s+/.test(lines[i].trim()) &&
      !/^\s*([-*•]|\d+[.)、])\s+/.test(lines[i])
    ) {
      pLines.push(lines[i].trim());
      i++;
    }
    nodes.push(
      <p key={`${keyPrefix}-${key++}`} className="dd-md-p">
        {renderInline(pLines.join(" "), sourceMap, onSourceClick)}
      </p>,
    );
  }

  return nodes;
}

export function MarkdownBody({
  content,
  streaming,
  sources,
  onSourceClick,
  onSeekAudio,
}: MarkdownBodyProps) {
  const { thinking, body, isThinkingOpen } = useMemo(
    () => splitThinkingAndBody(content || ""),
    [content],
  );
  const [thinkManualOpen, setThinkManualOpen] = useState<boolean | null>(null);

  const hasThinking = Boolean(thinking || isThinkingOpen);
  const isThinkExpanded = thinkManualOpen !== null ? thinkManualOpen : isThinkingOpen;

  const sourceMap = useMemo(() => {
    if (!sources || sources.length === 0) return undefined;
    const map = new Map<string, ChatSourceRef>();
    for (const s of sources) {
      if (s?.id) map.set(s.id.toUpperCase(), s);
    }
    return map;
  }, [sources]);

  const segments = useMemo(() => parseArtifactsFromMarkdown(body), [body]);

  const handleSeekAudio = (sec: number) => {
    if (onSeekAudio) {
      onSeekAudio(sec);
      return;
    }
    const player = usePlayerStore.getState();
    player.seek(sec);
  };

  return (
    <div className="dd-md">
      {hasThinking ? (
        <div className={`dd-md-think ${isThinkExpanded ? "is-open" : ""}`} data-testid="md-thinking-box">
          <button
            type="button"
            className="dd-md-think-toggle"
            data-testid="md-thinking-toggle"
            aria-expanded={isThinkExpanded}
            onClick={() => setThinkManualOpen(!isThinkExpanded)}
          >
            <span className="dd-md-think-toggle-left">
              {isThinkExpanded ? <ChevronDown size={12.5} /> : <ChevronRight size={12.5} />}
              <Sparkles size={11.5} style={{ color: "var(--accent)" }} />
              <span>{isThinkingOpen ? "思考中…" : "思考过程"}</span>
            </span>
            {thinking ? (
              <span className="dd-md-think-meta">{thinking.length} 字</span>
            ) : null}
          </button>
          {isThinkExpanded ? (
            <div className="dd-md-think-body" data-testid="md-thinking-body">
              {thinking || "正在整理推理脉络…"}
            </div>
          ) : null}
        </div>
      ) : null}

      {segments.map((seg, idx) =>
        seg.type === "artifact" ? (
          <AiArtifactCard
            key={seg.artifact.id || `art-${idx}`}
            artifact={seg.artifact}
            onSeekAudio={handleSeekAudio}
          />
        ) : (
          <React.Fragment key={`md-${idx}`}>
            {renderMarkdownBlocks(seg.content, `s${idx}`, sourceMap, onSourceClick)}
          </React.Fragment>
        ),
      )}

      {streaming ? <span className="dd-md-caret" aria-hidden="true" /> : null}
    </div>
  );
}

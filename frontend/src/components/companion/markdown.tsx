import React from "react";

/**
 * 轻量安全 Markdown 渲染器（用于 AI 导读与 AI 伴读流式输出）。
 * 不使用 dangerouslySetInnerHTML，纯 React 节点渲染。
 */

function renderInline(text: string): React.ReactNode[] {
  const out: React.ReactNode[] = [];
  const tokenRe = /(\*\*[^*]+\*\*|`[^`]+`|\*[^*\n]+\*)/g;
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
    } else {
      out.push(tok);
    }
    last = m.index + tok.length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

export function MarkdownBody({ content, streaming }: { content: string; streaming?: boolean }) {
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
        <pre key={key++} className="dd-md-pre">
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
        <div key={key++} className={cls}>
          {renderInline(hm[2])}
        </div>,
      );
      i++;
      continue;
    }

    // 分隔线
    if (/^(-{3,}|\*{3,})$/.test(line.trim())) {
      nodes.push(<hr key={key++} className="dd-md-hr" />);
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
        <blockquote key={key++} className="dd-md-quote">
          {renderInline(qLines.join(" "))}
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
        <ul key={key++} className="dd-md-ul">
          {items.map((it, idx) => (
            <li key={idx}>{renderInline(it)}</li>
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
        <ol key={key++} className="dd-md-ol">
          {items.map((it, idx) => (
            <li key={idx}>{renderInline(it)}</li>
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
        <div key={key++} className="dd-md-table-wrap">
          <table className="dd-md-table">
            <thead>
              <tr>
                {headers.map((h, ci) => (
                  <th key={ci}>{renderInline(h)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {bodyRows.map((row, ri) => (
                <tr key={ri}>
                  {headers.map((_, ci) => (
                    <td key={ci}>{renderInline(row[ci] ?? "")}</td>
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
      <p key={key++} className="dd-md-p">
        {renderInline(pLines.join(" "))}
      </p>,
    );
  }

  return (
    <div className="dd-md">
      {nodes}
      {streaming ? <span className="dd-md-caret" aria-hidden="true" /> : null}
    </div>
  );
}

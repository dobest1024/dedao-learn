/**
 * 细品得到 · AI 伴读思考过程拆分与交互式 Artifact 解析工具。
 *
 * - splitThinkingAndBody / stripThinkingTags：支持流式未闭合 `<think>` 实时折叠与复制剥离
 * - parseArtifactsFromMarkdown：识别 `mindmap` / `mermaid` / `svg` / `html` 围栏块
 * - parseMindmapTree：解析缩进/列表/标题思维导图并自动提取 `[mm:ss]` / `[h:mm:ss]` 时间戳秒数
 * - sanitizeSvgForDisplay：轻量安全过滤 `<script>` / `on*` / 危险协议
 */

// ───────────────────────── 1. <think> 拆分与剥离 ─────────────────────────

export interface ThinkingSplitResult {
  thinking: string;
  body: string;
  isThinkingOpen: boolean;
}

const THINK_OPEN_RE = /<think>/i;
const THINK_CLOSE_RE = /<\/think>/i;

/**
 * 将包含 `<think>...</think>`（含流式期尚未闭合的 `<think>`）的 AI 输出拆分为思考内容与正文。
 */
export function splitThinkingAndBody(text: string): ThinkingSplitResult {
  if (!text) {
    return { thinking: "", body: "", isThinkingOpen: false };
  }

  const thinkingParts: string[] = [];
  const bodyParts: string[] = [];
  let cursor = 0;
  let isThinkingOpen = false;

  while (cursor < text.length) {
    const rest = text.slice(cursor);
    const openMatch = THINK_OPEN_RE.exec(rest);
    if (!openMatch) {
      bodyParts.push(rest);
      break;
    }

    const openIdx = cursor + openMatch.index;
    if (openIdx > cursor) {
      bodyParts.push(text.slice(cursor, openIdx));
    }

    const afterOpen = openIdx + openMatch[0].length;
    const afterRest = text.slice(afterOpen);
    const closeMatch = THINK_CLOSE_RE.exec(afterRest);

    if (!closeMatch) {
      // 流式输出尚未闭合
      const partial = afterRest.trim();
      if (partial) thinkingParts.push(partial);
      isThinkingOpen = true;
      break;
    }

    const closeIdx = afterOpen + closeMatch.index;
    const block = text.slice(afterOpen, closeIdx).trim();
    if (block) thinkingParts.push(block);
    cursor = closeIdx + closeMatch[0].length;
  }

  const thinking = thinkingParts.join("\n\n").trim();
  const body = bodyParts
    .join("")
    .replace(/^\s*\n+/, "")
    .replace(/\n{3,}/g, "\n\n")
    .trimEnd();

  return { thinking, body, isThinkingOpen };
}

/** 复制或存入笔记前剥离全部 `<think>` 思考过程，仅保留纯净正文。 */
export function stripThinkingTags(text: string): string {
  return splitThinkingAndBody(text).body.trim();
}

// ───────────────────────── 2. Artifact 围栏解析 ─────────────────────────

export type AiArtifactKind = "mindmap" | "mermaid" | "svg" | "html";

export interface ParsedAiArtifact {
  id: string;
  kind: AiArtifactKind;
  title: string;
  content: string;
  /** 围栏是否已完整闭合（流式期可能为 false） */
  complete: boolean;
}

export type MarkdownArtifactSegment =
  | { type: "markdown"; content: string }
  | { type: "artifact"; artifact: ParsedAiArtifact };

const ARTIFACT_KINDS = new Set<string>(["mindmap", "mermaid", "svg", "html"]);

const DEFAULT_ARTIFACT_TITLES: Record<AiArtifactKind, string> = {
  mindmap: "思维导图",
  mermaid: "逻辑图示",
  svg: "SVG 图解",
  html: "交互预览",
};

function inferArtifactTitle(kind: AiArtifactKind, infoRest: string, content: string): string {
  const cleanedInfo = infoRest
    .replace(/^title\s*=\s*/i, "")
    .replace(/^["'「]|["'」]$/g, "")
    .trim();
  if (cleanedInfo) return cleanedInfo;

  if (kind === "mindmap") {
    const firstLine = content
      .split(/\r?\n/)
      .map((l) => l.replace(/^\s*(?:[-*+]|\d+[.)]|#+)\s*/, "").trim())
      .find((l) => l && !/^mindmap$/i.test(l));
    if (firstLine) {
      const cleaned = stripTimestampFromLabel(firstLine);
      if (cleaned) return cleaned.slice(0, 32);
    }
  } else if (kind === "svg" || kind === "html") {
    const m = /<title[^>]*>([^<]{1,60})<\/title>/i.exec(content);
    if (m?.[1]?.trim()) return m[1].trim();
  }

  return DEFAULT_ARTIFACT_TITLES[kind];
}

/**
 * 将 Markdown 文本拆分为普通 Markdown 片段与可交互 Artifact 围栏块（`mindmap` / `mermaid` / `svg` / `html`）。
 * 其他普通代码块（如 `ts`、`json`、`sip-image`）保持在 `markdown` 片段内原样透传。
 */
export function parseArtifactsFromMarkdown(text: string): MarkdownArtifactSegment[] {
  if (!text) return [];

  const lines = text.split(/\r?\n/);
  const segments: MarkdownArtifactSegment[] = [];
  let mdBuf: string[] = [];
  let artifactIndex = 0;

  const flushMd = () => {
    if (mdBuf.length === 0) return;
    const joined = mdBuf.join("\n");
    if (joined.trim()) {
      segments.push({ type: "markdown", content: joined });
    }
    mdBuf = [];
  };

  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    const openMatch = /^\s*(`{3,}|~{3,})\s*([a-zA-Z0-9_-]+)(?:\s+(.*))?$/.exec(line);
    if (openMatch) {
      const fence = openMatch[1];
      const fenceChar = fence[0];
      const fenceLen = fence.length;
      const rawLang = openMatch[2].toLowerCase();
      const infoRest = (openMatch[3] || "").trim();

      if (ARTIFACT_KINDS.has(rawLang)) {
        const kind = rawLang as AiArtifactKind;
        const bodyLines: string[] = [];
        let closed = false;
        let j = i + 1;
        while (j < lines.length) {
          const closeRe = new RegExp(`^\\s*${fenceChar === "`" ? "`" : "~"}{${fenceLen},}\\s*$`);
          if (closeRe.test(lines[j])) {
            closed = true;
            break;
          }
          bodyLines.push(lines[j]);
          j++;
        }

        flushMd();
        const content = bodyLines.join("\n").trim();
        artifactIndex += 1;
        segments.push({
          type: "artifact",
          artifact: {
            id: `artifact-${kind}-${artifactIndex}`,
            kind,
            title: inferArtifactTitle(kind, infoRest, content),
            content,
            complete: closed,
          },
        });
        i = closed ? j + 1 : lines.length;
        continue;
      }

      // 非 Artifact 围栏（如普通代码块）整块保留到 mdBuf，避免内部出现疑似关键字被误切
      mdBuf.push(line);
      let j = i + 1;
      const closeRe = new RegExp(`^\\s*${fenceChar === "`" ? "`" : "~"}{${fenceLen},}\\s*$`);
      while (j < lines.length) {
        mdBuf.push(lines[j]);
        if (closeRe.test(lines[j])) {
          j++;
          break;
        }
        j++;
      }
      i = j;
      continue;
    }

    mdBuf.push(line);
    i++;
  }

  flushMd();
  return segments;
}

/** 仅提取文本中的全部 Artifact 对象列表。 */
export function extractArtifactsFromMarkdown(text: string): ParsedAiArtifact[] {
  return parseArtifactsFromMarkdown(text)
    .filter((s): s is { type: "artifact"; artifact: ParsedAiArtifact } => s.type === "artifact")
    .map((s) => s.artifact);
}

// ───────────────────────── 3. 思维导图与时间戳解析 ─────────────────────────

export interface MindmapNode {
  id: string;
  label: string;
  rawText: string;
  depth: number;
  timestampSec?: number;
  timestampLabel?: string;
  children: MindmapNode[];
}

const TIMESTAMP_BRACKET_RE = /\[(\d{1,2}:\d{2}(?::\d{2})?)\]/;

/** 将 `mm:ss` 或 `h:mm:ss` 解析为秒数。 */
export function parseTimestampToSeconds(raw: string): number | undefined {
  const parts = raw.trim().split(":").map((p) => Number(p));
  if (parts.some((n) => !Number.isFinite(n) || n < 0)) return undefined;
  if (parts.length === 2) {
    const [m, s] = parts;
    if (s >= 60) return undefined;
    return m * 60 + s;
  }
  if (parts.length === 3) {
    const [h, m, s] = parts;
    if (m >= 60 || s >= 60) return undefined;
    return h * 3600 + m * 60 + s;
  }
  return undefined;
}

/** 将秒数格式化为 `mm:ss` 或 `h:mm:ss`。 */
export function formatTimestampSec(sec: number): string {
  const total = Math.max(0, Math.floor(sec || 0));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (n: number) => (n < 10 ? `0${n}` : `${n}`);
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}

function extractTimestamp(raw: string): {
  label: string;
  timestampSec?: number;
  timestampLabel?: string;
} {
  const m = TIMESTAMP_BRACKET_RE.exec(raw);
  if (!m) {
    return { label: raw.trim() };
  }
  const sec = parseTimestampToSeconds(m[1]);
  if (sec === undefined) {
    return { label: raw.trim() };
  }
  const label = raw.replace(m[0], "").replace(/\s{2,}/g, " ").trim();
  return {
    label: label || m[1],
    timestampSec: sec,
    timestampLabel: m[1],
  };
}

function stripTimestampFromLabel(raw: string): string {
  return extractTimestamp(raw).label;
}

interface ParsedLine {
  indent: number;
  isHeading: boolean;
  headingLevel: number;
  text: string;
}

function cleanNodeText(text: string): string {
  // 去掉 Mermaid mindmap 常见形状包裹如 root((中心)) / [节点] / (节点)
  let s = text.trim();
  const rootWrap = /^root\s*\(\((.+)\)\)$/i.exec(s);
  if (rootWrap) return rootWrap[1].trim();
  const dblParen = /^\(\((.+)\)\)$/.exec(s);
  if (dblParen) return dblParen[1].trim();
  const paren = /^\((.+)\)$/.exec(s);
  if (paren) return paren[1].trim();
  // 注意保留 `[mm:ss]`，仅在整行被单对方括号包裹且不是纯时间戳时剥离
  const bracket = /^\[([^\]]+)\]$/.exec(s);
  if (bracket && !/^\d{1,2}:\d{2}(?::\d{2})?$/.test(bracket[1])) {
    return bracket[1].trim();
  }
  s = s.replace(/^\*\*(.+)\*\*$/, "$1").trim();
  return s;
}

/**
 * 将缩进大纲、Markdown 列表（`-`/`*`/`+`/`1.`）、Markdown 标题（`#`/`##`/`###`）或 Mermaid `mindmap`
 * 解析为结构化思维导图树，并自动提取节点中的 `[mm:ss]` / `[h:mm:ss]` 时间戳秒数。
 */
export function parseMindmapTree(src: string): MindmapNode | null {
  if (!src || !src.trim()) return null;

  const rawLines = src.split(/\r?\n/);
  const parsed: ParsedLine[] = [];

  for (const raw of rawLines) {
    const expanded = raw.replace(/\t/g, "  ");
    const trimmed = expanded.trim();
    if (!trimmed) continue;
    if (/^mindmap$/i.test(trimmed)) continue;
    if (/^%%/.test(trimmed)) continue;

    const headingMatch = /^(#{1,6})\s+(.+)$/.exec(trimmed);
    if (headingMatch) {
      parsed.push({
        indent: (headingMatch[1].length - 1) * 2,
        isHeading: true,
        headingLevel: headingMatch[1].length,
        text: cleanNodeText(headingMatch[2]),
      });
      continue;
    }

    const leadingSpaces = expanded.length - expanded.trimStart().length;
    const listMatch = /^(?:[-*+]|\d+[.)])\s+(.+)$/.exec(trimmed);
    const content = listMatch ? listMatch[1] : trimmed;
    parsed.push({
      indent: leadingSpaces,
      isHeading: false,
      headingLevel: 0,
      text: cleanNodeText(content),
    });
  }

  if (parsed.length === 0) return null;

  // 如果存在 Markdown 标题与列表混排，将列表挂在最近标题下一级
  const hasHeadings = parsed.some((p) => p.isHeading);
  let lastHeadingDepth = 0;

  let seq = 0;
  const makeNode = (text: string, depth: number): MindmapNode => {
    const ts = extractTimestamp(text);
    return {
      id: `mm-${++seq}`,
      label: ts.label,
      rawText: text,
      depth,
      timestampSec: ts.timestampSec,
      timestampLabel: ts.timestampLabel,
      children: [],
    };
  };

  // 计算每行的层级深度（支持任意缩进宽度：2 空格 / 4 空格 / 混排）
  const indentStack: number[] = [];
  const roots: MindmapNode[] = [];
  const nodeStack: { depth: number; node: MindmapNode }[] = [];

  for (const item of parsed) {
    let depth = 0;
    if (hasHeadings) {
      if (item.isHeading) {
        depth = item.headingLevel - 1;
        lastHeadingDepth = depth;
        indentStack.length = 0;
      } else {
        while (indentStack.length > 0 && indentStack[indentStack.length - 1] >= item.indent) {
          indentStack.pop();
        }
        const subLevel = indentStack.length;
        indentStack.push(item.indent);
        depth = lastHeadingDepth + 1 + subLevel;
      }
    } else {
      while (indentStack.length > 0 && indentStack[indentStack.length - 1] >= item.indent) {
        indentStack.pop();
      }
      depth = indentStack.length;
      indentStack.push(item.indent);
    }

    const node = makeNode(item.text, depth);

    while (nodeStack.length > 0 && nodeStack[nodeStack.length - 1].depth >= depth) {
      nodeStack.pop();
    }

    if (nodeStack.length === 0) {
      node.depth = 0;
      roots.push(node);
    } else {
      const parent = nodeStack[nodeStack.length - 1].node;
      node.depth = parent.depth + 1;
      parent.children.push(node);
    }
    nodeStack.push({ depth, node });
  }

  if (roots.length === 0) return null;
  if (roots.length === 1) return roots[0];

  // 多个顶层分支时自动收拢至统一根节点，便于导图渲染
  const virtualRoot: MindmapNode = {
    id: "mm-root",
    label: "思维导图",
    rawText: "思维导图",
    depth: 0,
    children: roots.map((r) => shiftDepth(r, 1)),
  };
  return virtualRoot;
}

function shiftDepth(node: MindmapNode, delta: number): MindmapNode {
  return {
    ...node,
    depth: node.depth + delta,
    children: node.children.map((c) => shiftDepth(c, delta)),
  };
}

// ───────────────────────── 4. SVG 安全过滤 ─────────────────────────

const SVG_NS = "http://www.w3.org/2000/svg";
const XLINK_NS = "http://www.w3.org/1999/xlink";

const FORBIDDEN_SVG_TAGS = new Set([
  "script",
  "foreignobject",
  "iframe",
  "frame",
  "frameset",
  "object",
  "embed",
  "applet",
  "meta",
  "link",
  "base",
  "form",
  "input",
  "button",
  "textarea",
  "audio",
  "video",
]);

function isDangerousUri(val: string): boolean {
  const compact = val.replace(/[\u0000-\u0020]+/g, "");
  return (
    /^(javascript|vbscript):/i.test(compact) ||
    /^data:(?!image\/(png|jpe?g|gif|webp);base64,)/i.test(compact)
  );
}

function ensureSvgNs(raw: string): string {
  const m = /<svg\b[^>]*>/i.exec(raw);
  if (!m) return raw;
  let tag = m[0];
  if (!/\bxmlns\s*=/i.test(tag)) {
    tag = tag.replace(/^<svg\b/i, `<svg xmlns="${SVG_NS}"`);
  }
  if (/\bxlink:/i.test(raw) && !/\bxmlns:xlink\s*=/i.test(tag)) {
    tag = tag.replace(/^<svg\b/i, `<svg xmlns:xlink="${XLINK_NS}"`);
  }
  return raw.slice(0, m.index) + tag + raw.slice(m.index + m[0].length);
}

function regexSanitizeSvg(raw: string): string {
  let out = raw;
  out = out.replace(/<\s*(script|foreignObject|iframe|object|embed|applet)\b[\s\S]*?<\s*\/\s*\1\s*>/gi, "");
  out = out.replace(/<\s*(script|foreignObject|iframe|object|embed|applet|meta|link|base)\b[^>]*\/?>/gi, "");
  out = out.replace(/\s+on[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/gi, "");
  out = out.replace(/\s+(?:xlink:)?href\s*=\s*(?:"\s*(?:javascript|vbscript|data:text\/html)[^"]*"|'\s*(?:javascript|vbscript|data:text\/html)[^']*')/gi, "");
  return out.trim();
}

/**
 * 轻量安全过滤 SVG，移除 `<script>` / `<foreignObject>` / `<iframe>`、全部 `on*` 事件属性与危险协议。
 */
export function sanitizeSvgForDisplay(svg: string): string {
  const trimmed = (svg || "").trim();
  if (!trimmed) return "";

  const startIdx = trimmed.search(/<svg\b/i);
  const candidate = startIdx >= 0 ? trimmed.slice(startIdx) : trimmed;
  const normalized = ensureSvgNs(candidate);

  if (typeof DOMParser === "undefined" || typeof XMLSerializer === "undefined") {
    return regexSanitizeSvg(normalized);
  }

  const doc = new DOMParser().parseFromString(normalized, "image/svg+xml");
  if (doc.querySelector("parsererror")) {
    // 容错处理轻微非严格 XML 的 SVG（如未闭合标签或 HTML 实体），回退到安全正则清洗
    const htmlDoc = new DOMParser().parseFromString(normalized, "text/html");
    const svgEl = htmlDoc.querySelector("svg");
    if (!svgEl) return regexSanitizeSvg(normalized);
    cleanElementTree(svgEl);
    svgEl.setAttribute("xmlns", SVG_NS);
    return svgEl.outerHTML;
  }

  const root = doc.documentElement;
  if (!root || root.localName.toLowerCase() !== "svg") {
    return "";
  }

  cleanElementTree(root);
  return new XMLSerializer().serializeToString(root);
}

function cleanElementTree(root: Element): void {
  const all = [root, ...Array.from(root.querySelectorAll("*"))];
  for (const el of all) {
    const tag = el.localName.toLowerCase();
    if (el !== root && FORBIDDEN_SVG_TAGS.has(tag)) {
      el.remove();
      continue;
    }

    if (tag === "style" && el.textContent) {
      el.textContent = el.textContent
        .replace(/@import\b[^;]*;?/gi, "")
        .replace(/expression\s*\([^)]*\)/gi, "")
        .replace(/url\s*\(\s*['"]?\s*(?:javascript|vbscript|data:text\/html)[^)]*\)/gi, "");
    }

    for (const attr of Array.from(el.attributes)) {
      const nameLower = attr.name.toLowerCase();
      const localLower = (attr.localName || attr.name).toLowerCase();
      const val = attr.value.trim();

      if (nameLower.startsWith("on") || localLower.startsWith("on") || nameLower === "srcdoc") {
        el.removeAttribute(attr.name);
        continue;
      }

      if (nameLower === "style") {
        if (/expression\s*\(|javascript:|vbscript:|-moz-binding|@import/i.test(val)) {
          el.removeAttribute(attr.name);
        }
        continue;
      }

      if (
        nameLower === "href" ||
        nameLower === "xlink:href" ||
        localLower === "href" ||
        nameLower === "src" ||
        isDangerousUri(val)
      ) {
        if (isDangerousUri(val)) {
          el.removeAttribute(attr.name);
        }
      }
    }
  }
}

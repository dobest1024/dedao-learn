import React, { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import {
  Code2,
  Copy,
  Download,
  Eye,
  FileCode2,
  Image as ImageIcon,
  RotateCcw,
  X,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import {
  parseMindmapTree,
  sanitizeSvgForDisplay,
  type AiArtifactKind,
  type MindmapNode,
  type ParsedAiArtifact,
} from "../../utils/aiArtifacts";
import { Button } from "../common";
import "./aiArtifacts.css";

// ───────────────────────── 思维导图 SVG 布局与渲染 ─────────────────────────

interface LayoutNode {
  node: MindmapNode;
  x: number;
  y: number;
  width: number;
  height: number;
  tsWidth: number;
  children: LayoutNode[];
}

const NODE_PAD_X = 12;
const COL_GAP = 42;
const ROW_GAP = 10;
const CANVAS_PAD = 18;

function estimateTextWidth(text: string, fontSize = 12): number {
  let w = 0;
  for (const ch of text) {
    w += ch.charCodeAt(0) > 0x2e7f ? fontSize * 1.05 : fontSize * 0.62;
  }
  return Math.ceil(w);
}

function measureNode(node: MindmapNode): { width: number; height: number; tsWidth: number } {
  const isRoot = node.depth === 0;
  const labelW = Math.min(230, Math.max(44, estimateTextWidth(node.label, isRoot ? 13 : 12)));
  const tsWidth = node.timestampLabel ? Math.max(46, estimateTextWidth(node.timestampLabel, 10.5) + 12) : 0;
  const gap = tsWidth > 0 ? 8 : 0;
  const width = Math.min(300, Math.max(72, labelW + NODE_PAD_X * 2 + tsWidth + gap));
  const height = isRoot ? 34 : 28;
  return { width, height, tsWidth };
}

function computeSubtreeHeight(node: MindmapNode): number {
  const { height } = measureNode(node);
  if (node.children.length === 0) return height;
  const childrenTotal =
    node.children.reduce((acc, c) => acc + computeSubtreeHeight(c), 0) +
    ROW_GAP * (node.children.length - 1);
  return Math.max(height, childrenTotal);
}

function layoutMindmap(root: MindmapNode): {
  root: LayoutNode;
  width: number;
  height: number;
} {
  let maxX = 0;
  let maxY = 0;

  function place(node: MindmapNode, x: number, topY: number): LayoutNode {
    const { width, height, tsWidth } = measureNode(node);
    const subH = computeSubtreeHeight(node);
    const y = topY + (subH - height) / 2;
    maxX = Math.max(maxX, x + width);
    maxY = Math.max(maxY, y + height);

    const children: LayoutNode[] = [];
    if (node.children.length > 0) {
      const childX = x + width + COL_GAP;
      const childrenTotal =
        node.children.reduce((acc, c) => acc + computeSubtreeHeight(c), 0) +
        ROW_GAP * (node.children.length - 1);
      let cursorY = topY + (subH - childrenTotal) / 2;
      for (const c of node.children) {
        const ch = computeSubtreeHeight(c);
        children.push(place(c, childX, cursorY));
        cursorY += ch + ROW_GAP;
      }
    }

    return { node, x, y, width, height, tsWidth, children };
  }

  const placed = place(root, CANVAS_PAD, CANVAS_PAD);
  return {
    root: placed,
    width: Math.ceil(maxX + CANVAS_PAD),
    height: Math.ceil(maxY + CANVAS_PAD),
  };
}

function collectLayout(root: LayoutNode): {
  nodes: LayoutNode[];
  links: { id: string; d: string }[];
} {
  const nodes: LayoutNode[] = [];
  const links: { id: string; d: string }[] = [];

  function walk(cur: LayoutNode) {
    nodes.push(cur);
    const sx = cur.x + cur.width;
    const sy = cur.y + cur.height / 2;
    for (const child of cur.children) {
      const tx = child.x;
      const ty = child.y + child.height / 2;
      const mx = sx + (tx - sx) * 0.52;
      links.push({
        id: `${cur.node.id}->${child.node.id}`,
        d: `M ${sx} ${sy} C ${mx} ${sy}, ${mx} ${ty}, ${tx} ${ty}`,
      });
      walk(child);
    }
  }

  walk(root);
  return { nodes, links };
}

function escapeXml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&apos;");
}

function truncateLabel(label: string, maxChars = 22): string {
  if (label.length <= maxChars) return label;
  return `${label.slice(0, maxChars - 1)}…`;
}

/** 生成用于独立导出（HTML / PNG）的静态纸感配色 SVG 字符串（不依赖外部 CSS 变量）。 */
export function buildStandaloneMindmapSvg(src: string): string | null {
  const tree = parseMindmapTree(src);
  if (!tree) return null;
  const layout = layoutMindmap(tree);
  const { nodes, links } = collectLayout(layout.root);

  const linkMarkup = links
    .map((l) => `<path d="${l.d}" fill="none" stroke="#D8DEE8" stroke-width="1.5"/>`)
    .join("");

  const nodeMarkup = nodes
    .map((item) => {
      const isRoot = item.node.depth === 0;
      const fill = isRoot ? "#14161A" : item.node.depth === 1 ? "#FFFFFF" : "#F6F7F9";
      const stroke = isRoot ? "#14161A" : "#D8DEE8";
      const textFill = isRoot ? "#FFFFFF" : "#14161A";
      const label = escapeXml(truncateLabel(item.node.label));
      const textY = item.y + item.height / 2 + 4;
      let tsPart = "";
      if (item.node.timestampLabel && item.tsWidth > 0) {
        const pillX = item.x + item.width - NODE_PAD_X - item.tsWidth;
        const pillY = item.y + (item.height - 18) / 2;
        tsPart =
          `<rect x="${pillX}" y="${pillY}" width="${item.tsWidth}" height="18" rx="9" fill="#EFF1F5" stroke="#D8DEE8" stroke-width="1"/>` +
          `<text x="${pillX + item.tsWidth / 2}" y="${pillY + 12.5}" text-anchor="middle" font-family="ui-monospace, Menlo, monospace" font-size="10.5" font-weight="600" fill="#B44508">${escapeXml(item.node.timestampLabel)}</text>`;
      }
      return (
        `<g>` +
        `<rect x="${item.x}" y="${item.y}" width="${item.width}" height="${item.height}" rx="7" fill="${fill}" stroke="${stroke}" stroke-width="1"/>` +
        `<text x="${item.x + NODE_PAD_X}" y="${textY}" font-family="-apple-system, BlinkMacSystemFont, PingFang SC, sans-serif" font-size="${isRoot ? 13 : 12}" font-weight="${isRoot ? 600 : 500}" fill="${textFill}">${label}</text>` +
        tsPart +
        `</g>`
      );
    })
    .join("");

  return (
    `<svg xmlns="http://www.w3.org/2000/svg" width="${layout.width}" height="${layout.height}" viewBox="0 0 ${layout.width} ${layout.height}">` +
    `<rect width="100%" height="100%" fill="#FFFFFF"/>` +
    linkMarkup +
    nodeMarkup +
    `</svg>`
  );
}

export function MindmapSvgView({
  source,
  onSeekAudio,
}: {
  source: string;
  onSeekAudio?: (seconds: number) => void;
}) {
  const layoutData = useMemo(() => {
    const tree = parseMindmapTree(source);
    if (!tree) return null;
    const layout = layoutMindmap(tree);
    const flat = collectLayout(layout.root);
    return { width: layout.width, height: layout.height, ...flat };
  }, [source]);

  if (!layoutData) {
    return <div className="dd-art-empty">暂无可解析的思维导图节点</div>;
  }

  return (
    <svg
      className="dd-mm-svg"
      width={layoutData.width}
      height={layoutData.height}
      viewBox={`0 0 ${layoutData.width} ${layoutData.height}`}
      role="img"
      aria-label="思维导图"
    >
      {layoutData.links.map((l) => (
        <path key={l.id} d={l.d} className="dd-mm-link" />
      ))}
      {layoutData.nodes.map((item) => {
        const isRoot = item.node.depth === 0;
        const isBranch = item.node.depth === 1;
        const textY = item.y + item.height / 2 + 4;
        const tsSec = item.node.timestampSec;
        const pillX = item.x + item.width - NODE_PAD_X - item.tsWidth;
        const pillY = item.y + (item.height - 18) / 2;

        return (
          <g key={item.node.id} data-node-id={item.node.id}>
            <title>{item.node.rawText}</title>
            <rect
              x={item.x}
              y={item.y}
              width={item.width}
              height={item.height}
              rx={7}
              className={`dd-mm-node-rect ${isRoot ? "is-root" : isBranch ? "is-branch" : ""}`}
            />
            <text
              x={item.x + NODE_PAD_X}
              y={textY}
              className={`dd-mm-node-label ${isRoot ? "is-root" : ""}`}
            >
              {truncateLabel(item.node.label)}
            </text>
            {item.node.timestampLabel && tsSec !== undefined && (
              <g
                className="dd-mm-ts"
                role="button"
                tabIndex={0}
                aria-label={`跳转到音频 ${item.node.timestampLabel}`}
                data-testid={`mindmap-ts-${item.node.id}`}
                data-seek-sec={tsSec}
                onMouseDown={(e) => e.stopPropagation()}
                onClick={(e) => {
                  e.stopPropagation();
                  onSeekAudio?.(tsSec);
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    e.stopPropagation();
                    onSeekAudio?.(tsSec);
                  }
                }}
              >
                <rect
                  x={pillX}
                  y={pillY}
                  width={item.tsWidth}
                  height={18}
                  rx={9}
                  className="dd-mm-ts-pill"
                />
                <text
                  x={pillX + item.tsWidth / 2}
                  y={pillY + 12.5}
                  textAnchor="middle"
                  className="dd-mm-ts-text"
                >
                  {item.node.timestampLabel}
                </text>
              </g>
            )}
          </g>
        );
      })}
    </svg>
  );
}

// ───────────────────────── 共享内容预览与导出工具 ─────────────────────────

export const ARTIFACT_KIND_LABELS: Record<AiArtifactKind, string> = {
  mindmap: "思维导图",
  mermaid: "Mermaid",
  svg: "SVG 图解",
  html: "交互 HTML",
};

function detectMermaidType(src: string): string {
  const first = src
    .split(/\r?\n/)
    .map((l) => l.trim())
    .find((l) => l && !l.startsWith("%%"));
  if (!first) return "mermaid";
  return first.split(/\s+/)[0];
}

export function ArtifactPreviewBody({
  artifact,
  showSource,
  onSeekAudio,
  fullHeightIframe = false,
}: {
  artifact: ParsedAiArtifact;
  showSource: boolean;
  onSeekAudio?: (seconds: number) => void;
  fullHeightIframe?: boolean;
}) {
  const safeSvg = useMemo(
    () => (artifact.kind === "svg" ? sanitizeSvgForDisplay(artifact.content) : ""),
    [artifact.kind, artifact.content],
  );

  if (showSource) {
    return <pre className="dd-art-source">{artifact.content}</pre>;
  }

  if (artifact.kind === "mindmap") {
    return (
      <div className="dd-art-svg-wrap">
        <MindmapSvgView source={artifact.content} onSeekAudio={onSeekAudio} />
      </div>
    );
  }

  if (artifact.kind === "svg") {
    if (!safeSvg) {
      return <div className="dd-art-empty">SVG 内容为空或无法安全渲染</div>;
    }
    return (
      <div
        className="dd-art-svg-wrap"
        data-testid="artifact-svg-preview"
        dangerouslySetInnerHTML={{ __html: safeSvg }}
      />
    );
  }

  if (artifact.kind === "html") {
    return (
      <iframe
        className={fullHeightIframe ? "dd-art-stage-iframe" : "dd-art-iframe"}
        sandbox="allow-scripts"
        srcDoc={artifact.content}
        title={artifact.title || "HTML 交互预览"}
        data-testid="artifact-html-iframe"
      />
    );
  }

  // mermaid：若首行为 mindmap 可直接用思维导图 SVG 渲染；否则提供结构化源码降级视图
  const mermaidType = detectMermaidType(artifact.content);
  if (mermaidType.toLowerCase() === "mindmap") {
    return (
      <div className="dd-art-svg-wrap">
        <MindmapSvgView source={artifact.content} onSeekAudio={onSeekAudio} />
      </div>
    );
  }

  return (
    <div className="dd-art-mermaid-fallback" data-testid="artifact-mermaid-fallback">
      <div className="dd-art-mermaid-meta">
        <span>Mermaid 语法：{mermaidType}（内置轻量源码视图，可导出 HTML 或复制源码）</span>
      </div>
      <pre className="dd-art-source">{artifact.content}</pre>
    </div>
  );
}

function safeFileBase(title: string, fallback: string): string {
  const clean = (title || fallback)
    .replace(/[\\/:*?"<>|\u0000-\u001f]+/g, "-")
    .replace(/\s+/g, "-")
    .slice(0, 48)
    .replace(/^-+|-+$/g, "");
  return clean || fallback;
}

function triggerBlobDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/** 导出独立可离线打开的 HTML 文件（纯浏览器实现，零新依赖）。 */
export function exportArtifactAsHtml(artifact: ParsedAiArtifact): void {
  const filename = `${safeFileBase(artifact.title, artifact.kind)}.html`;
  let htmlDoc = "";

  if (artifact.kind === "html" && /<!doctype|<html\b/i.test(artifact.content)) {
    htmlDoc = artifact.content;
  } else {
    let bodyMarkup = "";
    if (artifact.kind === "mindmap" || (artifact.kind === "mermaid" && detectMermaidType(artifact.content).toLowerCase() === "mindmap")) {
      bodyMarkup = buildStandaloneMindmapSvg(artifact.content) || `<pre>${escapeXml(artifact.content)}</pre>`;
    } else if (artifact.kind === "svg") {
      bodyMarkup = sanitizeSvgForDisplay(artifact.content);
    } else if (artifact.kind === "html") {
      bodyMarkup = artifact.content;
    } else {
      bodyMarkup = `<pre style="padding:16px;border:1px solid #d8dee8;border-radius:8px;background:#f6f7f9;overflow:auto;font-family:ui-monospace,Menlo,monospace;font-size:13px;line-height:1.6;">${escapeXml(artifact.content)}</pre>`;
    }

    htmlDoc = [
      "<!doctype html>",
      '<html lang="zh-CN">',
      "<head>",
      '<meta charset="utf-8" />',
      `<title>${escapeXml(artifact.title || "细品得到 Artifact")}</title>`,
      "<style>",
      "body{margin:0;padding:28px;background:#F6F7F9;color:#14161A;font-family:-apple-system,BlinkMacSystemFont,'PingFang SC',sans-serif;}",
      ".sheet{max-width:1080px;margin:0 auto;padding:24px;background:#FFFFFF;border:1px solid #D8DEE8;border-radius:12px;}",
      "h1{margin:0 0 16px;font-size:16px;font-weight:600;}",
      "svg{max-width:100%;height:auto;display:block;}",
      "</style>",
      "</head>",
      "<body>",
      `<main class="sheet"><h1>${escapeXml(artifact.title)}</h1>${bodyMarkup}</main>`,
      "</body>",
      "</html>",
    ].join("\n");
  }

  triggerBlobDownload(new Blob([htmlDoc], { type: "text/html;charset=utf-8" }), filename);
}

function buildTextCardSvg(title: string, content: string): string {
  const lines = content.split(/\r?\n/).slice(0, 28);
  const w = 820;
  const h = Math.max(220, 92 + lines.length * 20);
  const lineNodes = lines
    .map(
      (line, idx) =>
        `<text x="32" y="${78 + idx * 20}" font-family="ui-monospace, Menlo, monospace" font-size="12" fill="#14161A">${escapeXml(line.slice(0, 96))}</text>`,
    )
    .join("");
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}">` +
    `<rect width="100%" height="100%" fill="#FFFFFF"/>` +
    `<rect x="12" y="12" width="${w - 24}" height="${h - 24}" rx="10" fill="#F6F7F9" stroke="#D8DEE8"/>` +
    `<text x="32" y="46" font-family="-apple-system, BlinkMacSystemFont, PingFang SC, sans-serif" font-size="15" font-weight="600" fill="#14161A">${escapeXml(title)}</text>` +
    lineNodes +
    `</svg>`
  );
}

function extractSvgDimensions(svgText: string): { width: number; height: number } {
  const vb = /viewBox\s*=\s*["']\s*[\d.-]+\s+[\d.-]+\s+([\d.]+)\s+([\d.]+)\s*["']/i.exec(svgText);
  if (vb) {
    const w = Number(vb[1]);
    const h = Number(vb[2]);
    if (w > 0 && h > 0) return { width: Math.ceil(w), height: Math.ceil(h) };
  }
  const wm = /\bwidth\s*=\s*["']([\d.]+)/i.exec(svgText);
  const hm = /\bheight\s*=\s*["']([\d.]+)/i.exec(svgText);
  return {
    width: wm && Number(wm[1]) > 0 ? Math.ceil(Number(wm[1])) : 800,
    height: hm && Number(hm[1]) > 0 ? Math.ceil(Number(hm[1])) : 500,
  };
}

/** 纯浏览器 Canvas 2x 高清导出 PNG（零新 npm 依赖）。 */
export async function exportArtifactAsPng(artifact: ParsedAiArtifact): Promise<void> {
  let svgStr: string | null = null;
  if (
    artifact.kind === "mindmap" ||
    (artifact.kind === "mermaid" && detectMermaidType(artifact.content).toLowerCase() === "mindmap")
  ) {
    svgStr = buildStandaloneMindmapSvg(artifact.content);
  } else if (artifact.kind === "svg") {
    svgStr = sanitizeSvgForDisplay(artifact.content);
  } else {
    svgStr = buildTextCardSvg(artifact.title || ARTIFACT_KIND_LABELS[artifact.kind], artifact.content);
  }

  if (!svgStr) {
    throw new Error("当前内容无法转换为 PNG");
  }

  const { width, height } = extractSvgDimensions(svgStr);
  const scale = 2;
  const svgBlob = new Blob([svgStr], { type: "image/svg+xml;charset=utf-8" });
  const url = URL.createObjectURL(svgBlob);

  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image();
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error("SVG 栅格化失败"));
      el.src = url;
    });

    const canvas = document.createElement("canvas");
    canvas.width = Math.min(4096, Math.max(1, Math.round(width * scale)));
    canvas.height = Math.min(4096, Math.max(1, Math.round(height * scale)));
    const ctx = canvas.getContext("2d");
    if (!ctx) throw new Error("浏览器不支持 Canvas 2D");

    ctx.fillStyle = "#FFFFFF";
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    ctx.scale(canvas.width / width, canvas.height / height);
    ctx.drawImage(img, 0, 0, width, height);

    const pngBlob = await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob((b) => (b ? resolve(b) : reject(new Error("PNG 编码失败"))), "image/png");
    });

    triggerBlobDownload(pngBlob, `${safeFileBase(artifact.title, artifact.kind)}.png`);
  } finally {
    URL.revokeObjectURL(url);
  }
}

// ───────────────────────── 全屏缩放拖拽画布弹窗 ─────────────────────────

export interface AiArtifactModalProps {
  open: boolean;
  artifact: ParsedAiArtifact;
  onClose: () => void;
  onSeekAudio?: (seconds: number) => void;
  onNotify?: (message: string, kind?: "info" | "success" | "error") => void;
}

const MIN_SCALE = 0.4;
const MAX_SCALE = 2.6;

export function AiArtifactModal({
  open,
  artifact,
  onClose,
  onSeekAudio,
  onNotify,
}: AiArtifactModalProps) {
  const [scale, setScale] = useState(1);
  const [offset, setOffset] = useState({ x: 0, y: 0 });
  const [dragging, setDragging] = useState(false);
  const [showSource, setShowSource] = useState(false);
  const [exportingPng, setExportingPng] = useState(false);
  const dragStartRef = useRef<{ x: number; y: number; ox: number; oy: number } | null>(null);

  useEffect(() => {
    if (!open) return;
    setScale(1);
    setOffset({ x: 0, y: 0 });
    setShowSource(false);
  }, [open, artifact.id]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open || typeof document === "undefined") return null;

  const isHtmlPreview = artifact.kind === "html" && !showSource;

  const zoomBy = (delta: number) => {
    setScale((prev) => Math.max(MIN_SCALE, Math.min(MAX_SCALE, Number((prev + delta).toFixed(2)))));
  };

  const resetView = () => {
    setScale(1);
    setOffset({ x: 0, y: 0 });
  };

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(artifact.content);
      onNotify?.("已复制源码", "success");
    } catch {
      onNotify?.("复制失败", "error");
    }
  };

  const handleExportHtml = () => {
    try {
      exportArtifactAsHtml(artifact);
      onNotify?.("已导出独立 HTML 文件", "success");
    } catch (e) {
      onNotify?.((e as Error).message || "导出 HTML 失败", "error");
    }
  };

  const handleExportPng = async () => {
    setExportingPng(true);
    try {
      await exportArtifactAsPng(artifact);
      onNotify?.("已导出高清 PNG 图片", "success");
    } catch (e) {
      onNotify?.((e as Error).message || "导出 PNG 失败", "error");
    } finally {
      setExportingPng(false);
    }
  };

  return createPortal(
    <div
      className="dd-art-modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={artifact.title}
      data-testid="ai-artifact-modal"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="dd-art-modal">
        <div className="dd-art-modal-head">
          <div className="dd-art-modal-title">
            <span className="dd-art-kind-tag">{ARTIFACT_KIND_LABELS[artifact.kind]}</span>
            <span className="dd-art-title">{artifact.title}</span>
          </div>

          <div className="dd-art-modal-tools">
            {!isHtmlPreview && (
              <>
                <Button
                  size="sm"
                  variant="ghost"
                  icon={<ZoomOut size={13} />}
                  aria-label="缩小"
                  onClick={() => zoomBy(-0.2)}
                />
                <span className="dd-art-zoom-label" data-testid="artifact-zoom-label">
                  {Math.round(scale * 100)}%
                </span>
                <Button
                  size="sm"
                  variant="ghost"
                  icon={<ZoomIn size={13} />}
                  aria-label="放大"
                  onClick={() => zoomBy(0.2)}
                />
                <Button
                  size="sm"
                  variant="ghost"
                  icon={<RotateCcw size={12} />}
                  aria-label="重置视图"
                  onClick={resetView}
                />
                <span className="dd-art-modal-sep" />
              </>
            )}
            <Button
              size="sm"
              variant="secondary"
              icon={showSource ? <Eye size={12} /> : <Code2 size={12} />}
              onClick={() => setShowSource((v) => !v)}
            >
              {showSource ? "预览" : "源码"}
            </Button>
            <Button size="sm" variant="secondary" icon={<Copy size={12} />} onClick={() => void handleCopy()}>
              复制
            </Button>
            <Button size="sm" variant="secondary" icon={<FileCode2 size={12} />} onClick={handleExportHtml}>
              HTML
            </Button>
            <Button
              size="sm"
              variant="secondary"
              loading={exportingPng}
              icon={<ImageIcon size={12} />}
              onClick={() => void handleExportPng()}
            >
              PNG
            </Button>
            <span className="dd-art-modal-sep" />
            <Button
              size="icon"
              variant="ghost"
              aria-label="关闭画布"
              icon={<X size={15} />}
              onClick={onClose}
            />
          </div>
        </div>

        <div
          className={`dd-art-stage ${dragging ? "is-dragging" : ""}`}
          onWheel={(e) => {
            if (isHtmlPreview) return;
            e.preventDefault();
            zoomBy(e.deltaY < 0 ? 0.12 : -0.12);
          }}
          onMouseDown={(e) => {
            if (isHtmlPreview || e.button !== 0) return;
            setDragging(true);
            dragStartRef.current = { x: e.clientX, y: e.clientY, ox: offset.x, oy: offset.y };
          }}
          onMouseMove={(e) => {
            if (!dragging || !dragStartRef.current) return;
            const d = dragStartRef.current;
            setOffset({ x: d.ox + (e.clientX - d.x), y: d.oy + (e.clientY - d.y) });
          }}
          onMouseUp={() => {
            setDragging(false);
            dragStartRef.current = null;
          }}
          onMouseLeave={() => {
            setDragging(false);
            dragStartRef.current = null;
          }}
        >
          {isHtmlPreview ? (
            <ArtifactPreviewBody
              artifact={artifact}
              showSource={false}
              onSeekAudio={onSeekAudio}
              fullHeightIframe
            />
          ) : (
            <div
              className="dd-art-stage-inner"
              style={{ transform: `translate(${offset.x}px, ${offset.y}px) scale(${scale})` }}
            >
              <ArtifactPreviewBody
                artifact={artifact}
                showSource={showSource}
                onSeekAudio={onSeekAudio}
              />
            </div>
          )}
        </div>

        <div className="dd-art-modal-foot">
          <span>
            {isHtmlPreview
              ? "沙盒隔离预览（allow-scripts）"
              : "滚轮缩放 · 拖拽画布平移 · 点击思维导图 [mm:ss] 可跳转原声"}
          </span>
          <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
            <Download size={11} />
            支持一键导出离线 HTML / PNG
          </span>
        </div>
      </div>
    </div>,
    document.body,
  );
}

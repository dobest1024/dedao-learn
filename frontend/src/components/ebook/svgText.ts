/**
 * 电子书矢量 SVG 页面纯文本提取器。
 * 使用 DOMParser 按阅读顺序提取已加载 pages[].svg 内的 <text> 文本，
 * 智能合并同一基线行（相同或邻近 y 坐标）的逐字/分片 <text> 节点，供右侧伴读栏 AI 对话、知识卡片与章节导读使用。
 */
import type { EbookPage } from "../../api/client";

interface SvgTextRun {
  text: string;
  x: number | null;
  y: number | null;
  order: number;
}

function parseFirstFloat(attr: string | null): number | null {
  if (!attr) return null;
  const m = /-?\d+(?:\.\d+)?/.exec(attr);
  if (!m) return null;
  const n = Number(m[0]);
  return Number.isFinite(n) ? n : null;
}

function isAsciiWordChar(ch: string): boolean {
  return /[A-Za-z0-9]/.test(ch);
}

/** 从单页 SVG 源码中按排版顺序提取可读纯文本。 */
export function extractSvgPageText(svg: string): string {
  const raw = (svg || "").trim();
  if (!raw) return "";

  let textNodes: Element[] = [];
  if (typeof DOMParser !== "undefined") {
    try {
      const parser = new DOMParser();
      let doc = parser.parseFromString(raw, "image/svg+xml");
      if (doc.querySelector("parsererror")) {
        doc = parser.parseFromString(raw, "text/html");
      }
      textNodes = Array.from(doc.querySelectorAll("text"));
    } catch {
      textNodes = [];
    }
  }

  // 无 DOMParser 环境（极端兜底）使用正则剥离 <text>...</text>
  if (textNodes.length === 0) {
    const fallbackMatches = raw.match(/<text\b[^>]*>[\s\S]*?<\/text>/gi) || [];
    if (fallbackMatches.length === 0) return "";
    return fallbackMatches
      .map((chunk) => chunk.replace(/<[^>]+>/g, "").trim())
      .filter(Boolean)
      .join("\n");
  }

  const runs: SvgTextRun[] = [];
  textNodes.forEach((el, idx) => {
    const content = (el.textContent || "").replace(/\s+/g, " ").trim();
    if (!content) return;
    const firstTspan = el.querySelector("tspan");
    const y = parseFirstFloat(el.getAttribute("y")) ?? parseFirstFloat(firstTspan?.getAttribute("y") || null);
    const x = parseFirstFloat(el.getAttribute("x")) ?? parseFirstFloat(firstTspan?.getAttribute("x") || null);
    runs.push({ text: content, x, y, order: idx });
  });

  if (runs.length === 0) return "";

  // 若全部或大多数节点都有 y 坐标，则按基线行（容差 6px）先归并同行节点再按 x 排序
  const withYCount = runs.filter((r) => r.y !== null).length;
  if (withYCount >= Math.ceil(runs.length * 0.6)) {
    const sorted = [...runs].sort((a, b) => {
      if (a.y !== null && b.y !== null && Math.abs(a.y - b.y) > 6) {
        return a.y - b.y;
      }
      if (a.x !== null && b.x !== null && a.x !== b.x) {
        return a.x - b.x;
      }
      return a.order - b.order;
    });

    const lines: { y: number | null; parts: string[] }[] = [];
    for (const r of sorted) {
      const prev = lines[lines.length - 1];
      if (prev && prev.y !== null && r.y !== null && Math.abs(prev.y - r.y) <= 6) {
        const lastPart = prev.parts[prev.parts.length - 1] || "";
        const needSpace =
          lastPart.length > 0 &&
          isAsciiWordChar(lastPart[lastPart.length - 1]) &&
          isAsciiWordChar(r.text[0]);
        prev.parts.push(needSpace ? ` ${r.text}` : r.text);
      } else {
        lines.push({ y: r.y, parts: [r.text] });
      }
    }

    return lines.map((l) => l.parts.join("")).join("\n");
  }

  return runs.map((r) => r.text).join("\n");
}

/** 按页序汇总当前章节已加载 SVG 书页的纯文本（限制最大长度防止超长上下文溢出）。 */
export function extractEbookPagesText(pages: EbookPage[], maxChars = 24000): string {
  if (!Array.isArray(pages) || pages.length === 0) return "";
  const chunks: string[] = [];
  let len = 0;
  for (const p of pages) {
    if (!p?.svg) continue;
    const pageText = extractSvgPageText(p.svg);
    if (!pageText) continue;
    chunks.push(pageText);
    len += pageText.length;
    if (len >= maxChars) break;
  }
  const joined = chunks.join("\n\n").trim();
  return joined.length > maxChars ? joined.slice(0, maxChars) : joined;
}

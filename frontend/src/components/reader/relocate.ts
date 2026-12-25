import type { Highlight, HighlightAnchor } from "../../api/client";
import type { Anchor } from "./offsets";

export function captureAnchor(text: string, a: Anchor): HighlightAnchor {
  const chars = Array.from(text);
  return {
    blockIndex: a.blockIndex,
    startOffset: a.startOffset,
    endOffset: a.endOffset,
    exact: a.text,
    before: chars
      .slice(Math.max(0, a.startOffset - 24), a.startOffset)
      .join(""),
    after: chars.slice(a.endOffset, a.endOffset + 24).join(""),
  };
}

const fold = (s: string) => s.replace(/[\s\p{P}]/gu, "");

interface FoldedText {
  chars: string[];
  offsets: number[];
  plain: string;
}

const foldedBlockCache = new WeakMap<
  object,
  { raw: string; folded: FoldedText }
>();

function buildFoldedText(raw: string): FoldedText {
  const chars = Array.from(raw);
  const offsets: number[] = [];
  let plain = "";
  chars.forEach((c, i) => {
    if (!fold(c)) return;
    for (let j = 0; j < c.length; j++) offsets.push(i);
    plain += c;
  });
  return { chars, offsets, plain };
}

function getFoldedBlock(block: { text?: string }): FoldedText {
  const raw = block.text || "";
  const cached = foldedBlockCache.get(block);
  if (cached && cached.raw === raw) return cached.folded;
  const folded = buildFoldedText(raw);
  foldedBlockCache.set(block, { raw, folded });
  return folded;
}

// 保留码点偏移，按空白/标点折叠后匹配文本（用于 SVG 多行选区定位等）。
export function findFoldedRange(
  source: string,
  query: string,
): { start: number; end: number; repeated: boolean } | null {
  const needle = fold(query);
  if (!needle) return null;
  const chars = Array.from(source);
  const offsets: number[] = [];
  let plain = "";
  chars.forEach((c, i) => {
    if (!fold(c)) return;
    for (let j = 0; j < c.length; j++) offsets.push(i);
    plain += c;
  });
  const at = plain.indexOf(needle);
  if (at < 0) return null;
  const repeated = plain.indexOf(needle, at + 1) >= 0;
  return {
    start: offsets[at],
    end: offsets[at + needle.length - 1] + 1,
    repeated,
  };
}

// 检查数值边界是否与相邻数字冲突（避免匹配到更长数字或带符号数字的局部，如 "10-5" 中的 "-5"）。
export function hasNumericBoundaryConflict(
  chars: string[],
  start: number,
  end: number,
): boolean {
  if (start < 0 || end <= start || end > chars.length) return true;
  if (/[+\-−]/u.test(chars[start]) && /\p{N}/u.test(chars[start - 1] || "")) {
    return true;
  }
  if (
    /\p{N}/u.test(chars[start]) &&
    /\p{N}(?:[.,:/，．\-])?$/u.test(
      chars.slice(Math.max(0, start - 2), start).join(""),
    )
  ) {
    return true;
  }
  if (
    /\p{N}/u.test(chars[end - 1]) &&
    /^[.,:/，．\-]?\p{N}/u.test(chars.slice(end, end + 2).join(""))
  ) {
    return true;
  }
  return false;
}

// 数字中的小数点、分隔符、符号和单位会改变含义，不能按普通标点忽略。
function numericText(text: string) {
  return text
    .match(/[+\-−]?\p{N}+(?:[.,:/，．\-]\p{N}+)*(?:[%％‰])?/gu)
    ?.join("|");
}

function contextScore(a: string, b: string) {
  let i = 0;
  while (i < a.length && a[i] === b[i]) i++;
  return i;
}
const reverse = (s: string) => Array.from(s).reverse().join("");

// 保留码点映射。只有单一命中或上下文足以消歧时恢复，不写回原摘录。
export function locateHighlights(
  blocks: { text?: string }[],
  items: Highlight[],
) {
  const found: Highlight[] = [],
    missing: Highlight[] = [];
  if (!items.length) return { found, missing };
  const docs = blocks.map(getFoldedBlock);
  for (const h of items) {
    if (h.blockIndex < 0 || (!h.anchor && h.endOffset <= h.startOffset))
      continue;
    const a = h.anchor;
    const exact = a?.exact || h.text;
    const numbers = numericText(exact);
    const original = docs[h.blockIndex]?.chars;
    const unchanged =
      original?.slice(h.startOffset, h.endOffset).join("") === exact;
    if (
      unchanged &&
      (!a
        ? !numbers || !hasNumericBoundaryConflict(original, h.startOffset, h.endOffset)
        : original
            .slice(Math.max(0, h.startOffset - 24), h.startOffset)
            .join("") === a.before &&
          original.slice(h.endOffset, h.endOffset + 24).join("") === a.after)
    ) {
      found.push(h);
      continue;
    }
    const needle = fold(exact);
    const candidates: { score: number; mark: Highlight }[] = [];
    if (needle)
      docs.forEach(({ plain, offsets, chars }, blockIndex) => {
        for (
          let i = plain.indexOf(needle);
          i >= 0;
          i = plain.indexOf(needle, i + 1)
        ) {
          let start = offsets[i],
            end = offsets[i + needle.length - 1] + 1;
          if (numbers) {
            // 向两端取回被归一化删去的正负号与百分号，且不能命中更长数字的局部。
            if (/[+\-−]/u.test(chars[start - 1] || "")) start--;
            if (/[%％‰]/u.test(chars[end] || "")) end++;
            if (numericText(chars.slice(start, end).join("")) !== numbers)
              continue;
            if (hasNumericBoundaryConflict(chars, start, end)) continue;
          }
          const before = fold(
            chars.slice(Math.max(0, start - 24), start).join(""),
          );
          const after = fold(chars.slice(end, end + 24).join(""));
          const score =
            contextScore(reverse(before), reverse(fold(a?.before || ""))) +
            contextScore(after, fold(a?.after || ""));
          candidates.push({
            score,
            mark: { ...h, blockIndex, startOffset: start, endOffset: end },
          });
        }
      });
    candidates.sort((x, y) => y.score - x.score);
    if (
      candidates.length === 1 ||
      (candidates.length > 1 && candidates[0].score >= candidates[1].score + 3)
    ) {
      found.push(candidates[0].mark);
    } else missing.push(h);
  }
  return { found, missing };
}

// 文字被改写时只推荐近似段落，需手动选文确认。
export function nearestBlock(blocks: { text?: string }[], text: string) {
  const s = fold(text);
  const pairs = new Set(
    Array.from({ length: s.length - 1 }, (_, i) => s.slice(i, i + 2)),
  );
  let best = -1,
    score = 0;
  blocks.forEach((b, i) => {
    const t = fold(b.text || "");
    const hits = [...pairs].filter((k) => t.includes(k)).length;
    if (hits > score && hits >= pairs.size * 0.5) {
      score = hits;
      best = i;
    }
  });
  return best;
}

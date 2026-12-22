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
  const docs = blocks.map((b) => {
    const chars = Array.from(b.text || "");
    const offsets: number[] = [];
    let plain = "";
    chars.forEach((c, i) => {
      if (!fold(c)) return;
      for (let j = 0; j < c.length; j++) offsets.push(i);
      plain += c;
    });
    return { chars, offsets, plain };
  });
  for (const h of items) {
    if (h.blockIndex < 0 || (!h.anchor && h.endOffset <= h.startOffset))
      continue;
    const a = h.anchor;
    const exact = a?.exact || h.text;
    const original = docs[h.blockIndex]?.chars;
    const unchanged =
      original?.slice(h.startOffset, h.endOffset).join("") === exact;
    if (
      unchanged &&
      (!a ||
        (original
          .slice(Math.max(0, h.startOffset - 24), h.startOffset)
          .join("") === a.before &&
          original.slice(h.endOffset, h.endOffset + 24).join("") === a.after))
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
          const start = offsets[i],
            end = offsets[i + needle.length - 1] + 1;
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

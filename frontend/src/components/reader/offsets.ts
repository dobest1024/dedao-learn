/**
 * 划线偏移纯函数。
 * 契约：Highlight.startOffset/endOffset 是 Block.text 的 rune（Unicode 码点）下标，左闭右开。
 * DOM 中每个块渲染为 [data-block="<index>"] 元素，块内所有计入正文的文本节点按顺序拼接后必须等于 Block.text；
 * 不计入正文的装饰节点（序号、图注按钮等）放在 [data-skip] 元素里。
 */

/** rune 下标 → UTF-16 下标（超界钳制到末尾）。 */
export function runeToUtf16(text: string, rune: number): number {
  if (rune <= 0) return 0;
  let r = 0;
  let i = 0;
  while (i < text.length) {
    if (r === rune) return i;
    const c = text.charCodeAt(i);
    i += c >= 0xd800 && c <= 0xdbff && i + 1 < text.length ? 2 : 1;
    r++;
  }
  return text.length;
}

/** UTF-16 下标 → rune 下标。落在代理对中间时向前取整。 */
export function utf16ToRune(text: string, u16: number): number {
  let r = 0;
  let i = 0;
  const end = Math.min(Math.max(u16, 0), text.length);
  while (i < end) {
    const c = text.charCodeAt(i);
    const step = c >= 0xd800 && c <= 0xdbff && i + 1 < text.length ? 2 : 1;
    if (i + step > end) break;
    i += step;
    r++;
  }
  return r;
}

export function runeLength(text: string): number {
  return utf16ToRune(text, text.length);
}

/** 按 rune 下标切片。 */
export function runeSlice(text: string, start: number, end: number): string {
  return text.slice(runeToUtf16(text, start), runeToUtf16(text, end));
}

// ---------------------------------------------------------------- 分段着色

export interface RunLike {
  text: string;
  bold?: boolean;
  highlight?: boolean;
  link?: string;
}

export interface MarkLike {
  id: string;
  startOffset: number;
  endOffset: number;
  color: string;
  note?: string;
}

export interface Segment<R extends RunLike = RunLike, M extends MarkLike = MarkLike> {
  text: string;
  run: R;
  runIndex: number;
  mark?: M;
  /** 该段是否为某条划线的首段（用于放笔记标记）。 */
  markStart?: boolean;
  /** 该段是否为某条划线的末段。 */
  markEnd?: boolean;
}

/**
 * 把 runs 按划线边界切成若干段。重叠时后出现（数组靠后）的划线覆盖前面的。
 * 偏移为 rune 下标，基于 runs 拼接文本。
 */
export function segmentRuns<R extends RunLike, M extends MarkLike>(runs: R[], marks: M[]): Segment<R, M>[] {
  const full = runs.map((r) => r.text).join("");
  const total = full.length;
  // 每个 UTF-16 位置的覆盖划线（稀疏：仅在边界处变化）
  const bounds = new Set<number>([0, total]);
  const ranges = marks
    .map((m) => ({
      m,
      s: runeToUtf16(full, Math.max(0, m.startOffset)),
      e: runeToUtf16(full, Math.max(0, m.endOffset)),
    }))
    .filter((x) => x.e > x.s);
  for (const r of ranges) {
    bounds.add(r.s);
    bounds.add(r.e);
  }
  let pos = 0;
  runs.forEach((r) => {
    pos += r.text.length;
    bounds.add(pos);
  });
  const cuts = [...bounds].filter((b) => b >= 0 && b <= total).sort((a, b) => a - b);

  const out: Segment<R, M>[] = [];
  let runIndex = 0;
  let runStart = 0;
  for (let k = 0; k + 1 < cuts.length; k++) {
    const s = cuts[k];
    const e = cuts[k + 1];
    if (e <= s) continue;
    while (runIndex < runs.length && runStart + runs[runIndex].text.length <= s) {
      runStart += runs[runIndex].text.length;
      runIndex++;
    }
    if (runIndex >= runs.length) break;
    let mark: M | undefined;
    let mr: (typeof ranges)[number] | undefined;
    for (const r of ranges) {
      if (r.s <= s && r.e >= e) {
        mark = r.m;
        mr = r;
      }
    }
    out.push({
      text: full.slice(s, e),
      run: runs[runIndex],
      runIndex,
      mark,
      markStart: mr ? mr.s === s : undefined,
      markEnd: mr ? mr.e === e : undefined,
    });
  }
  return out;
}

// ---------------------------------------------------------------- 选区 → 锚点

export interface Anchor {
  blockIndex: number;
  startOffset: number;
  endOffset: number;
  text: string;
}

function blockOf(node: Node | null, root: Node): HTMLElement | null {
  let n: Node | null = node;
  while (n && n !== root.parentNode) {
    if (n.nodeType === 1 && (n as HTMLElement).hasAttribute("data-block")) return n as HTMLElement;
    n = n.parentNode;
  }
  return null;
}

function skipped(node: Node, block: Node): boolean {
  let n: Node | null = node.parentNode;
  while (n && n !== block) {
    if (n.nodeType === 1 && (n as HTMLElement).hasAttribute("data-skip")) return true;
    n = n.parentNode;
  }
  return false;
}

/** 计入正文的文本节点。 */
export function textNodes(block: Node): Text[] {
  const out: Text[] = [];
  const walk = (n: Node) => {
    for (let c = n.firstChild; c; c = c.nextSibling) {
      if (c.nodeType === 3) out.push(c as Text);
      else if (c.nodeType === 1 && !(c as HTMLElement).hasAttribute("data-skip")) walk(c);
    }
  };
  walk(block);
  return out;
}

/** 把 DOM 边界点 (container, offset) 换算为块内 UTF-16 偏移。 */
export function pointToOffset(block: Node, container: Node, offset: number): number {
  const nodes = textNodes(block);
  let acc = 0;
  if (container.nodeType === 3) {
    if (skipped(container, block)) {
      // 落在装饰节点里：取该装饰之后第一个正文位置
      for (const t of nodes) {
        if (container.compareDocumentPosition(t) & Node.DOCUMENT_POSITION_FOLLOWING) return acc;
        acc += t.data.length;
      }
      return acc;
    }
    for (const t of nodes) {
      if (t === container) return acc + Math.min(offset, t.data.length);
      acc += t.data.length;
    }
    return acc;
  }
  // 元素边界：offset 指向第 offset 个子节点之前
  const ref: Node | null = container.childNodes[offset] ?? null;
  for (const t of nodes) {
    if (ref) {
      if (ref === t || ref.contains(t) || (ref.compareDocumentPosition(t) & Node.DOCUMENT_POSITION_FOLLOWING)) return acc;
    } else if (!(container.contains(t)) && (container.compareDocumentPosition(t) & Node.DOCUMENT_POSITION_FOLLOWING)) {
      return acc;
    }
    acc += t.data.length;
  }
  return acc;
}

/**
 * 选区 → (blockIndex, rune 偏移)。跨块选择时截断到起始块末尾。
 * blockText 为该块 Block.text（用于把 UTF-16 偏移换算为 rune，并取原文）。
 */
export function rangeToAnchor(
  root: Node,
  range: { startContainer: Node; startOffset: number; endContainer: Node; endOffset: number },
  blockText: (index: number) => string | undefined,
): Anchor | null {
  const sb = blockOf(range.startContainer, root);
  if (!sb || !root.contains(sb)) return null;
  const idx = Number(sb.getAttribute("data-block"));
  const text = blockText(idx);
  if (text == null) return null;
  const eb = blockOf(range.endContainer, root);
  let s = pointToOffset(sb, range.startContainer, range.startOffset);
  let e = eb === sb ? pointToOffset(sb, range.endContainer, range.endOffset) : text.length;
  if (e < s) [s, e] = [e, s];
  s = Math.min(s, text.length);
  e = Math.min(e, text.length);
  // 去掉首尾空白
  while (s < e && /\s/.test(text[s])) s++;
  while (e > s && /\s/.test(text[e - 1])) e--;
  if (e <= s) return null;
  const startOffset = utf16ToRune(text, s);
  const endOffset = utf16ToRune(text, e);
  return { blockIndex: idx, startOffset, endOffset, text: runeSlice(text, startOffset, endOffset) };
}

/** 锚点 → DOM Range（用于定位、滚动、闪烁）。 */
export function anchorToRange(root: ParentNode, a: { blockIndex: number; startOffset: number; endOffset: number }, blockText: string): Range | null {
  const block = root.querySelector(`[data-block="${a.blockIndex}"]`);
  if (!block) return null;
  const s = runeToUtf16(blockText, a.startOffset);
  const e = runeToUtf16(blockText, a.endOffset);
  const nodes = textNodes(block);
  const range = document.createRange();
  let acc = 0;
  let setStart = false;
  for (const t of nodes) {
    const len = t.data.length;
    if (!setStart && s <= acc + len) {
      range.setStart(t, s - acc);
      setStart = true;
    }
    if (setStart && e <= acc + len) {
      range.setEnd(t, e - acc);
      return range;
    }
    acc += len;
  }
  return setStart ? range : null;
}

/** 带出处复制文本。 */
export function citation(text: string, productTitle: string, lessonTitle: string, author?: string): string {
  const src = [productTitle, lessonTitle].filter(Boolean).join(" · ");
  return `“${text.trim()}” ——《${src}》${author ? author : ""}`;
}

export function fmtTime(sec: number): string {
  if (!isFinite(sec) || sec < 0) sec = 0;
  const s = Math.floor(sec);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const ss = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${ss}` : `${String(m).padStart(2, "0")}:${ss}`;
}

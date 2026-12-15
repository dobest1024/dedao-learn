/**
 * 金句海报 Canvas 渲染器：缩略图、预览、导出共用同一渲染器（Sip「弹层和海报」）。
 * 纯绘制逻辑，不依赖 React。逻辑宽度 540，scale=2 时导出 1080px。
 * 海报配色是作品本身，允许写死颜色（契约 §5 例外）。
 */

export type PosterRatio = "3:4" | "1:1" | "9:16";
export type PosterFont = "song" | "kai" | "hei" | "fangsong";

export interface PosterInput {
  quote: string;
  productTitle?: string;
  lessonTitle?: string;
  author?: string;
}

export interface PosterOptions {
  template: string;
  ratio: PosterRatio;
  font: PosterFont;
  showSource: boolean;
  /** 像素倍率，默认 2。 */
  scale?: number;
  /** 逻辑宽度，默认 540。缩略图可传小值。 */
  width?: number;
}

export const FONTS: { id: PosterFont; name: string; family: string }[] = [
  { id: "song", name: "宋体", family: '"Noto Serif SC","Source Han Serif SC","Songti SC","STSong",serif' },
  { id: "kai", name: "楷体", family: '"LXGW WenKai","Kaiti SC","STKaiti","KaiTi",serif' },
  { id: "fangsong", name: "仿宋", family: '"STFangsong","FangSong","Songti SC",serif' },
  { id: "hei", name: "黑体", family: '"PingFang SC","Hiragino Sans GB","Noto Sans SC",sans-serif' },
];

export const RATIOS: PosterRatio[] = ["3:4", "1:1", "9:16"];

export function ratioHeight(ratio: PosterRatio, w: number): number {
  return ratio === "1:1" ? w : ratio === "9:16" ? Math.round((w * 16) / 9) : Math.round((w * 4) / 3);
}

type Ctx = CanvasRenderingContext2D;
interface Frame {
  ctx: Ctx;
  w: number;
  h: number;
  /** 相对 540 宽度的缩放，用于尺寸换算。 */
  u: number;
  font: string;
  input: PosterInput;
  showSource: boolean;
  rand: () => number;
}

interface Template {
  id: string;
  name: string;
  /** 缩略色板：背景、文字、点缀 */
  swatch: [string, string, string];
  /** 默认字体 */
  font: PosterFont;
  draw: (f: Frame) => void;
}

// ------------------------------------------------------------------ 工具

function seeded(seed: number) {
  let s = seed >>> 0 || 1;
  return () => {
    s ^= s << 13;
    s ^= s >>> 17;
    s ^= s << 5;
    return ((s >>> 0) % 100000) / 100000;
  };
}

function hash(str: string): number {
  let h = 2166136261;
  for (let i = 0; i < str.length; i++) {
    h ^= str.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return h >>> 0;
}

const NO_LINE_START = "，。、；：！？）》」』”’…—,.;:!?)%·";
const NO_LINE_END = "（《「『“‘(";

/** 中英混排按字宽断行（英文按单词），带简单避头尾。 */
export function wrapText(ctx: Ctx, text: string, maxWidth: number): string[] {
  const out: string[] = [];
  for (const para of text.replace(/\r/g, "").split("\n")) {
    const tokens = para.match(/[A-Za-z0-9'’\-]+\s*|\s+|./gu) ?? [];
    let line = "";
    for (const tok of tokens) {
      const trial = line + tok;
      if (ctx.measureText(trial.trimEnd()).width <= maxWidth || line === "") {
        line = trial;
        continue;
      }
      // 避头：标点不出现在行首，挤进上一行
      if (NO_LINE_START.includes(tok[0])) {
        line = trial;
        continue;
      }
      // 避尾：行尾的开括号移到下一行
      let carry = "";
      while (line.length > 1 && NO_LINE_END.includes(line[line.length - 1])) {
        carry = line[line.length - 1] + carry;
        line = line.slice(0, -1);
      }
      out.push(line.trimEnd());
      line = (carry + tok).trimStart();
    }
    out.push(line.trimEnd());
  }
  while (out.length > 1 && out[out.length - 1] === "") out.pop();
  return out;
}

/** 在给定区域内寻找最大字号使文字放得下。 */
function fit(ctx: Ctx, text: string, family: string, maxW: number, maxH: number, maxSize: number, minSize: number, lh: number, weight = "400") {
  let size = maxSize;
  let lines: string[] = [];
  for (; size >= minSize; size -= 1) {
    ctx.font = `${weight} ${size}px ${family}`;
    lines = wrapText(ctx, text, maxW);
    if (lines.length * size * lh <= maxH) return { size, lines };
  }
  size = minSize;
  ctx.font = `${weight} ${size}px ${family}`;
  lines = wrapText(ctx, text, maxW);
  const max = Math.max(1, Math.floor(maxH / (size * lh)));
  if (lines.length > max) {
    lines = lines.slice(0, max);
    lines[max - 1] = lines[max - 1].replace(/.$/u, "…");
  }
  return { size, lines };
}

function drawLines(ctx: Ctx, lines: string[], x: number, y: number, size: number, lh: number, align: CanvasTextAlign = "left") {
  ctx.textAlign = align;
  ctx.textBaseline = "alphabetic";
  lines.forEach((l, i) => ctx.fillText(l, x, y + size * 0.88 + i * size * lh));
}

function sourceText(f: Frame): string {
  const { productTitle, lessonTitle } = f.input;
  const s = [productTitle, lessonTitle].filter(Boolean).join(" · ");
  return s ? `《${s}》` : "";
}

function ellipsize(ctx: Ctx, s: string, maxW: number): string {
  if (ctx.measureText(s).width <= maxW) return s;
  let t = s;
  while (t.length > 1 && ctx.measureText(t + "…").width > maxW) t = t.slice(0, -1);
  return t + "…";
}

/** 横排正文 + 出处的通用布局。 */
function horizontal(
  f: Frame,
  o: {
    x: number;
    y: number;
    w: number;
    h: number;
    color: string;
    sub: string;
    align?: CanvasTextAlign;
    maxSize?: number;
    lh?: number;
    weight?: string;
    sourceGap?: number;
  },
) {
  const { ctx, u } = f;
  const lh = o.lh ?? 1.7;
  const srcH = f.showSource ? 70 * u : 0;
  const { size, lines } = fit(ctx, f.input.quote, f.font, o.w, o.h - srcH, (o.maxSize ?? 34) * u, 15 * u, lh, o.weight);
  const blockH = lines.length * size * lh;
  const top = o.y + Math.max(0, (o.h - srcH - blockH) / 2);
  ctx.fillStyle = o.color;
  ctx.font = `${o.weight ?? "400"} ${size}px ${f.font}`;
  const ax = o.align === "center" ? o.x + o.w / 2 : o.align === "right" ? o.x + o.w : o.x;
  drawLines(ctx, lines, ax, top, size, lh, o.align ?? "left");
  if (f.showSource) {
    const sy = top + blockH + (o.sourceGap ?? 26) * u;
    ctx.fillStyle = o.sub;
    ctx.font = `400 ${14 * u}px ${f.font}`;
    const src = ellipsize(ctx, "—— " + sourceText(f), o.w);
    ctx.textAlign = o.align === "center" ? "center" : "right";
    const sx = o.align === "center" ? o.x + o.w / 2 : o.x + o.w;
    ctx.fillText(src, sx, sy + 14 * u);
    if (f.input.author) {
      ctx.font = `400 ${12.5 * u}px ${f.font}`;
      ctx.fillText(ellipsize(ctx, f.input.author, o.w), sx, sy + 36 * u);
    }
  }
}

const VERTICAL: Record<string, string> = {
  "，": "︐", "。": "︒", "、": "︑", "：": "︓", "；": "︔", "！": "︕", "？": "︖",
  "“": "﹁", "”": "﹂", "‘": "﹃", "’": "﹄", "（": "︵", "）": "︶", "《": "︽", "》": "︾",
  "「": "﹁", "」": "﹂", "—": "︱", "…": "︙", "(": "︵", ")": "︶", ",": "︐", ".": "︒",
};

/** 竖排：从右往左，返回实际用掉的宽度。 */
function vertical(
  f: Frame,
  text: string,
  o: { right: number; top: number; h: number; maxW: number; color: string; maxSize?: number; colGap?: number; minSize?: number },
) {
  const { ctx, u } = f;
  const chars = [...text.replace(/\s+/g, "")];
  const gap = o.colGap ?? 0.75;
  let size = (o.maxSize ?? 34) * u;
  const minSize = (o.minSize ?? 15) * u;
  let perCol = 1;
  let cols = 1;
  for (; size >= minSize; size -= 1) {
    perCol = Math.max(1, Math.floor(o.h / (size * 1.12)));
    cols = Math.ceil(chars.length / perCol);
    if (cols * size * (1 + gap) - size * gap <= o.maxW) break;
  }
  size = Math.max(size, minSize);
  const maxCols = Math.max(1, Math.floor((o.maxW + size * gap) / (size * (1 + gap))));
  let list = chars;
  if (cols > maxCols) {
    list = chars.slice(0, maxCols * perCol - 1).concat("…");
    cols = maxCols;
  }
  ctx.fillStyle = o.color;
  ctx.font = `400 ${size}px ${f.font}`;
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  list.forEach((ch, i) => {
    const c = Math.floor(i / perCol);
    const r = i % perCol;
    const x = o.right - size / 2 - c * size * (1 + gap);
    const y = o.top + size * 0.56 + r * size * 1.12;
    ctx.fillText(VERTICAL[ch] ?? ch, x, y);
  });
  ctx.textBaseline = "alphabetic";
  return { width: cols * size * (1 + gap) - size * gap, size };
}

function seal(f: Frame, x: number, y: number, s: number, text: string, color = "#B3261E") {
  const { ctx } = f;
  const chars = [...text.replace(/\s/g, "")].slice(0, 4);
  while (chars.length < 4 && chars.length > 0 && chars.length !== 1) chars.push(chars.length === 2 ? "之" : "印");
  ctx.save();
  ctx.fillStyle = color;
  roundRect(ctx, x, y, s, s, s * 0.08);
  ctx.fill();
  // 斑驳
  ctx.globalCompositeOperation = "destination-out";
  for (let i = 0; i < 26; i++) {
    ctx.globalAlpha = 0.25 + f.rand() * 0.4;
    ctx.beginPath();
    ctx.arc(x + f.rand() * s, y + f.rand() * s, f.rand() * s * 0.03 + 0.4, 0, Math.PI * 2);
    ctx.fill();
  }
  ctx.globalAlpha = 1;
  ctx.globalCompositeOperation = "source-over";
  ctx.strokeStyle = "rgba(255,248,240,.92)";
  ctx.lineWidth = s * 0.04;
  roundRect(ctx, x + s * 0.09, y + s * 0.09, s * 0.82, s * 0.82, s * 0.04);
  ctx.stroke();
  ctx.fillStyle = "rgba(255,248,240,.95)";
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  const fam = FONTS[2].family;
  if (chars.length === 1) {
    ctx.font = `600 ${s * 0.56}px ${fam}`;
    ctx.fillText(chars[0], x + s / 2, y + s / 2);
  } else {
    ctx.font = `600 ${s * 0.32}px ${fam}`;
    // 传统印文：右列从上到下，再左列
    const pos = [
      [0.68, 0.32], [0.68, 0.68], [0.32, 0.32], [0.32, 0.68],
    ];
    chars.forEach((c, i) => ctx.fillText(c, x + s * pos[i][0], y + s * pos[i][1]));
  }
  ctx.restore();
}

function roundRect(ctx: Ctx, x: number, y: number, w: number, h: number, r: number) {
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

function grain(f: Frame, alpha = 0.05, color = "0,0,0", count = 1800) {
  const { ctx, w, h, u } = f;
  ctx.save();
  ctx.fillStyle = `rgba(${color},${alpha})`;
  for (let i = 0; i < count; i++) {
    ctx.fillRect(f.rand() * w, f.rand() * h, u * (0.6 + f.rand()), u * (0.6 + f.rand()));
  }
  ctx.restore();
}

function linear(ctx: Ctx, x0: number, y0: number, x1: number, y1: number, stops: [number, string][]) {
  const g = ctx.createLinearGradient(x0, y0, x1, y1);
  stops.forEach(([o, c]) => g.addColorStop(o, c));
  return g;
}

function brand(f: Frame, color: string, x: number, y: number, align: CanvasTextAlign = "left") {
  const { ctx, u } = f;
  ctx.fillStyle = color;
  ctx.font = `500 ${11 * u}px ${FONTS[3].family}`;
  ctx.textAlign = align;
  ctx.fillText("细品得到", x, y);
}

function bigQuote(f: Frame, x: number, y: number, color: string, size = 96) {
  const { ctx, u } = f;
  ctx.fillStyle = color;
  ctx.font = `700 ${size * u}px Georgia,"Times New Roman",serif`;
  ctx.textAlign = "left";
  ctx.fillText("“", x, y);
}

function sealName(f: Frame): string {
  const a = (f.input.author || "细品").replace(/[\s·•]/g, "");
  const c = [...a];
  return c.length <= 4 ? a : c.slice(0, 4).join("");
}

// ------------------------------------------------------------------ 模板

function mountains(f: Frame, baseY: number) {
  const { ctx, w, h, u } = f;
  const layers = [
    { c: "rgba(120,128,124,.22)", amp: 70, y: baseY - 60 * u },
    { c: "rgba(80,90,86,.32)", amp: 55, y: baseY - 10 * u },
    { c: "rgba(40,46,44,.55)", amp: 40, y: baseY + 40 * u },
  ];
  layers.forEach((l, li) => {
    const p1 = f.rand() * 6;
    const p2 = f.rand() * 6;
    const g = linear(ctx, 0, l.y - l.amp * u, 0, h, [[0, l.c], [1, "rgba(243,237,224,0)"]]);
    ctx.fillStyle = g;
    ctx.beginPath();
    ctx.moveTo(0, h);
    for (let x = 0; x <= w; x += 4 * u) {
      const t = x / w;
      const y =
        l.y -
        l.amp * u * (0.55 * Math.sin(t * (3 + li) + p1) + 0.3 * Math.sin(t * (9 + li * 2) + p2) + 0.15 * Math.sin(t * 23 + p1 * 2)) -
        l.amp * u * 0.4 * Math.exp(-(((t - 0.3 - li * 0.2) * 4) ** 2));
      ctx.lineTo(x, y);
    }
    ctx.lineTo(w, h);
    ctx.closePath();
    ctx.fill();
  });
}

const TEMPLATES: Template[] = [
  {
    id: "shanshui",
    name: "山水竖笺",
    swatch: ["#F3EDE0", "#2A2D2B", "#B3261E"],
    font: "kai",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = "#F3EDE0";
      ctx.fillRect(0, 0, w, h);
      grain(f, 0.045);
      mountains(f, h * 0.8);
      // 远日
      ctx.fillStyle = "rgba(179,38,30,.75)";
      ctx.beginPath();
      ctx.arc(w * 0.22, h * 0.2, 22 * u, 0, Math.PI * 2);
      ctx.fill();
      const top = 62 * u;
      const avail = h * 0.66 - top;
      const right = w - 56 * u;
      const res = vertical(f, f.input.quote, { right, top, h: avail, maxW: w * 0.62, color: "#262826", maxSize: 32 });
      if (f.showSource) {
        const src = sourceText(f) + (f.input.author ? " " + f.input.author : "");
        vertical(f, src, { right: right - res.width - 30 * u, top: top + res.size * 1.2, h: avail * 0.85, maxW: 40 * u, color: "#6C6A63", maxSize: 13, minSize: 9 });
      }
      seal(f, w * 0.14, h * 0.27, 40 * u, sealName(f));
      brand(f, "rgba(243,237,224,.85)", w - 28 * u, h - 24 * u, "right");
    },
  },
  {
    id: "zhusha",
    name: "朱砂漆红",
    swatch: ["#8E1B1B", "#F2D58E", "#F2D58E"],
    font: "song",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = linear(ctx, 0, 0, w, h, [[0, "#A3241F"], [0.55, "#86181A"], [1, "#5E0E12"]]);
      ctx.fillRect(0, 0, w, h);
      // 漆面高光
      const rg = ctx.createRadialGradient(w * 0.3, h * 0.15, 0, w * 0.3, h * 0.15, w * 0.9);
      rg.addColorStop(0, "rgba(255,200,170,.18)");
      rg.addColorStop(1, "rgba(255,200,170,0)");
      ctx.fillStyle = rg;
      ctx.fillRect(0, 0, w, h);
      grain(f, 0.05, "0,0,0", 1200);
      ctx.strokeStyle = "rgba(242,213,142,.85)";
      ctx.lineWidth = 1.6 * u;
      ctx.strokeRect(24 * u, 24 * u, w - 48 * u, h - 48 * u);
      ctx.lineWidth = 0.8 * u;
      ctx.strokeRect(31 * u, 31 * u, w - 62 * u, h - 62 * u);
      // 回纹角
      [[31, 31], [w / u - 31, 31], [31, h / u - 31], [w / u - 31, h / u - 31]].forEach(([cx, cy]) => {
        ctx.fillStyle = "#F2D58E";
        ctx.beginPath();
        ctx.arc(cx * u, cy * u, 3 * u, 0, Math.PI * 2);
        ctx.fill();
      });
      horizontal(f, { x: 70 * u, y: 80 * u, w: w - 140 * u, h: h - 170 * u, color: "#F6DFA4", sub: "rgba(246,223,164,.75)", align: "center", maxSize: 32, weight: "500" });
      brand(f, "rgba(246,223,164,.7)", w / 2, h - 46 * u, "center");
    },
  },
  {
    id: "piaogen",
    name: "文艺票根",
    swatch: ["#2C2B29", "#F4EBDC", "#C8553D"],
    font: "song",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = "#2C2B29";
      ctx.fillRect(0, 0, w, h);
      grain(f, 0.06, "255,255,255", 900);
      const m = 34 * u;
      const cx = m;
      const cy = m;
      const cw = w - 2 * m;
      const ch = h - 2 * m;
      const stub = Math.min(150 * u, ch * 0.24);
      const cut = cy + ch - stub;
      ctx.save();
      ctx.fillStyle = "#F4EBDC";
      roundRect(ctx, cx, cy, cw, ch, 10 * u);
      ctx.fill();
      // 打孔缺口
      ctx.globalCompositeOperation = "destination-out";
      ctx.beginPath();
      ctx.arc(cx, cut, 13 * u, 0, Math.PI * 2);
      ctx.arc(cx + cw, cut, 13 * u, 0, Math.PI * 2);
      ctx.fill();
      ctx.globalCompositeOperation = "source-over";
      ctx.restore();
      ctx.fillStyle = "#2C2B29";
      ctx.beginPath();
      ctx.arc(cx, cut, 13 * u, 0, Math.PI * 2);
      ctx.arc(cx + cw, cut, 13 * u, 0, Math.PI * 2);
      ctx.fill();
      ctx.setLineDash([5 * u, 5 * u]);
      ctx.strokeStyle = "rgba(44,43,41,.35)";
      ctx.lineWidth = 1.2 * u;
      ctx.beginPath();
      ctx.moveTo(cx + 20 * u, cut);
      ctx.lineTo(cx + cw - 20 * u, cut);
      ctx.stroke();
      ctx.setLineDash([]);
      // 票头
      ctx.fillStyle = "#C8553D";
      ctx.font = `600 ${12 * u}px ${FONTS[3].family}`;
      ctx.textAlign = "left";
      ctx.fillText("细品得到 · 入场券", cx + 26 * u, cy + 38 * u);
      ctx.fillStyle = "rgba(44,43,41,.5)";
      ctx.textAlign = "right";
      const no = String(hash(f.input.quote) % 1000000).padStart(6, "0");
      ctx.fillText("NO." + no, cx + cw - 26 * u, cy + 38 * u);
      ctx.fillStyle = "rgba(44,43,41,.18)";
      ctx.fillRect(cx + 26 * u, cy + 52 * u, cw - 52 * u, 1 * u);
      const saved = f.showSource;
      f.showSource = false;
      horizontal(f, { x: cx + 30 * u, y: cy + 66 * u, w: cw - 60 * u, h: cut - cy - 86 * u, color: "#2C2B29", sub: "#6B655D", maxSize: 28 });
      f.showSource = saved;
      // 票根
      ctx.textAlign = "left";
      if (f.showSource) {
        ctx.fillStyle = "#2C2B29";
        ctx.font = `600 ${15 * u}px ${f.font}`;
        ctx.fillText(ellipsize(ctx, sourceText(f) || "《细品》", cw - 150 * u), cx + 28 * u, cut + 44 * u);
        ctx.fillStyle = "#6B655D";
        ctx.font = `400 ${12.5 * u}px ${f.font}`;
        ctx.fillText(ellipsize(ctx, f.input.author || "", cw - 150 * u), cx + 28 * u, cut + 68 * u);
      }
      // 条码
      const bx = cx + cw - 118 * u;
      const by = cut + 26 * u;
      const bh = Math.min(56 * u, stub - 46 * u);
      const r = seeded(hash(f.input.quote));
      let x = bx;
      ctx.fillStyle = "#2C2B29";
      while (x < bx + 92 * u) {
        const bw = (1 + Math.floor(r() * 3)) * u;
        ctx.fillRect(x, by, bw, bh);
        x += bw + (1 + Math.floor(r() * 3)) * u;
      }
    },
  },
  {
    id: "molv",
    name: "墨绿书房",
    swatch: ["#1F3A30", "#EFE6D2", "#C9A96E"],
    font: "song",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = linear(ctx, 0, 0, 0, h, [[0, "#22402F"], [1, "#16291F"]]);
      ctx.fillRect(0, 0, w, h);
      grain(f, 0.05, "255,255,255", 1100);
      bigQuote(f, 46 * u, 140 * u, "rgba(201,169,110,.55)", 110);
      ctx.fillStyle = "#C9A96E";
      ctx.fillRect(56 * u, h - 96 * u, 36 * u, 1.2 * u);
      horizontal(f, { x: 56 * u, y: 140 * u, w: w - 112 * u, h: h - 260 * u, color: "#EFE6D2", sub: "rgba(239,230,210,.6)", maxSize: 30 });
      brand(f, "rgba(201,169,110,.85)", 56 * u, h - 66 * u);
    },
  },
  {
    id: "shuangyin",
    name: "霜银极简",
    swatch: ["#F6F7F9", "#1C1E22", "#B44508"],
    font: "hei",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = linear(ctx, 0, 0, w, h, [[0, "#FFFFFF"], [1, "#EEF0F4"]]);
      ctx.fillRect(0, 0, w, h);
      ctx.fillStyle = "#B44508";
      ctx.fillRect(56 * u, 72 * u, 28 * u, 3 * u);
      horizontal(f, { x: 56 * u, y: 110 * u, w: w - 112 * u, h: h - 200 * u, color: "#1C1E22", sub: "#7A7F88", maxSize: 30, weight: "500", lh: 1.75 });
      ctx.fillStyle = "#D7DAE0";
      ctx.fillRect(56 * u, h - 62 * u, w - 112 * u, 1 * u);
      brand(f, "#9AA0AA", 56 * u, h - 38 * u);
      ctx.fillStyle = "#B44508";
      ctx.beginPath();
      ctx.arc(w - 60 * u, h - 42 * u, 3.5 * u, 0, Math.PI * 2);
      ctx.fill();
    },
  },
  {
    id: "guci",
    name: "骨瓷印章",
    swatch: ["#FAF9F5", "#2B2925", "#9F1239"],
    font: "song",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = "#FAF9F5";
      ctx.fillRect(0, 0, w, h);
      grain(f, 0.025);
      ctx.strokeStyle = "rgba(43,41,37,.14)";
      ctx.lineWidth = 1 * u;
      ctx.strokeRect(36 * u, 36 * u, w - 72 * u, h - 72 * u);
      horizontal(f, { x: 70 * u, y: 80 * u, w: w - 140 * u, h: h - 210 * u, color: "#2B2925", sub: "#857D72", maxSize: 30 });
      seal(f, w - 70 * u - 58 * u, h - 70 * u - 58 * u, 58 * u, sealName(f), "#9F1239");
      brand(f, "#A59C90", 70 * u, h - 74 * u);
    },
  },
  {
    id: "xuanzhi",
    name: "宣纸墨韵",
    swatch: ["#EFE9DC", "#1E1E1C", "#55524C"],
    font: "kai",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = "#EFE9DC";
      ctx.fillRect(0, 0, w, h);
      grain(f, 0.05);
      // 纤维
      ctx.strokeStyle = "rgba(120,100,70,.08)";
      ctx.lineWidth = 0.6 * u;
      for (let i = 0; i < 70; i++) {
        const x = f.rand() * w;
        const y = f.rand() * h;
        ctx.beginPath();
        ctx.moveTo(x, y);
        ctx.quadraticCurveTo(x + (f.rand() - 0.5) * 40 * u, y + (f.rand() - 0.5) * 40 * u, x + (f.rand() - 0.5) * 60 * u, y + (f.rand() - 0.5) * 60 * u);
        ctx.stroke();
      }
      // 墨晕
      const ix = w * (0.62 + f.rand() * 0.15);
      const iy = h * 0.3;
      const rg = ctx.createRadialGradient(ix, iy, 0, ix, iy, w * 0.42);
      rg.addColorStop(0, "rgba(30,30,28,.20)");
      rg.addColorStop(0.6, "rgba(30,30,28,.07)");
      rg.addColorStop(1, "rgba(30,30,28,0)");
      ctx.fillStyle = rg;
      ctx.fillRect(0, 0, w, h);
      horizontal(f, { x: 60 * u, y: 70 * u, w: w - 120 * u, h: h - 160 * u, color: "#1E1E1C", sub: "#5E5A52", maxSize: 34, lh: 1.65 });
      brand(f, "#8B857A", 60 * u, h - 40 * u);
    },
  },
  {
    id: "qingci",
    name: "雨霁天青",
    swatch: ["#DCE8E3", "#163F3A", "#175E56"],
    font: "song",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = linear(ctx, 0, 0, 0, h, [[0, "#E6EFEB"], [1, "#C9DCD5"]]);
      ctx.fillRect(0, 0, w, h);
      // 开片冰裂
      ctx.strokeStyle = "rgba(23,94,86,.10)";
      ctx.lineWidth = 0.8 * u;
      for (let i = 0; i < 28; i++) {
        let x = f.rand() * w;
        let y = f.rand() * h;
        ctx.beginPath();
        ctx.moveTo(x, y);
        for (let k = 0; k < 4; k++) {
          x += (f.rand() - 0.5) * 90 * u;
          y += (f.rand() - 0.5) * 90 * u;
          ctx.lineTo(x, y);
        }
        ctx.stroke();
      }
      ctx.fillStyle = "rgba(255,255,255,.45)";
      roundRect(ctx, 34 * u, 34 * u, w - 68 * u, h - 68 * u, 16 * u);
      ctx.fill();
      horizontal(f, { x: 64 * u, y: 74 * u, w: w - 128 * u, h: h - 170 * u, color: "#163F3A", sub: "#4A7A72", maxSize: 30, align: "center" });
      brand(f, "#4A7A72", w / 2, h - 54 * u, "center");
    },
  },
  {
    id: "shenjing",
    name: "深靛星夜",
    swatch: ["#13275A", "#F2F4FA", "#9DB7F5"],
    font: "song",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = linear(ctx, 0, 0, w * 0.3, h, [[0, "#0D1A3D"], [0.6, "#16306E"], [1, "#1A50B8"]]);
      ctx.fillRect(0, 0, w, h);
      for (let i = 0; i < 140; i++) {
        ctx.fillStyle = `rgba(255,255,255,${0.15 + f.rand() * 0.7})`;
        ctx.beginPath();
        ctx.arc(f.rand() * w, f.rand() * h * 0.75, (f.rand() * 1.2 + 0.2) * u, 0, Math.PI * 2);
        ctx.fill();
      }
      // 月
      ctx.fillStyle = "rgba(242,244,250,.92)";
      ctx.beginPath();
      ctx.arc(w - 90 * u, 92 * u, 24 * u, 0, Math.PI * 2);
      ctx.fill();
      ctx.fillStyle = "#13275A";
      ctx.beginPath();
      ctx.arc(w - 80 * u, 86 * u, 22 * u, 0, Math.PI * 2);
      ctx.fill();
      horizontal(f, { x: 58 * u, y: 140 * u, w: w - 116 * u, h: h - 230 * u, color: "#F2F4FA", sub: "rgba(190,206,245,.8)", maxSize: 30 });
      brand(f, "rgba(190,206,245,.75)", 58 * u, h - 44 * u);
    },
  },
  {
    id: "hupo",
    name: "琥珀暖阳",
    swatch: ["#F7D3A3", "#4A2A12", "#B44508"],
    font: "song",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = linear(ctx, 0, 0, 0, h, [[0, "#FDF0DC"], [0.7, "#F7D3A3"], [1, "#F0B272"]]);
      ctx.fillRect(0, 0, w, h);
      const rg = ctx.createRadialGradient(w * 0.5, h * 1.02, 0, w * 0.5, h * 1.02, w * 0.62);
      rg.addColorStop(0, "rgba(232,110,30,.55)");
      rg.addColorStop(0.45, "rgba(240,150,70,.25)");
      rg.addColorStop(1, "rgba(240,150,70,0)");
      ctx.fillStyle = rg;
      ctx.fillRect(0, 0, w, h);
      grain(f, 0.035);
      horizontal(f, { x: 60 * u, y: 70 * u, w: w - 120 * u, h: h - 190 * u, color: "#4A2A12", sub: "#8A5A33", maxSize: 30, align: "center" });
      brand(f, "rgba(74,42,18,.6)", w / 2, h - 40 * u, "center");
    },
  },
  {
    id: "zhujian",
    name: "竹简清言",
    swatch: ["#D9B97E", "#3B2A16", "#7A2E1C"],
    font: "kai",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = "#2E2A24";
      ctx.fillRect(0, 0, w, h);
      const chars = [...f.input.quote.replace(/\s+/g, "")];
      const top = 46 * u;
      const bottom = h - (f.showSource ? 110 : 54) * u;
      const slipW = 42 * u;
      const gap = 5 * u;
      const avail = w - 60 * u;
      const maxSlips = Math.floor((avail + gap) / (slipW + gap));
      let size = 26 * u;
      let perCol = 1;
      for (; size > 13 * u; size -= 1) {
        perCol = Math.floor((bottom - top - 20 * u) / (size * 1.15));
        if (Math.ceil(chars.length / perCol) <= maxSlips) break;
      }
      const slips = Math.min(maxSlips, Math.max(3, Math.ceil(chars.length / perCol)));
      const total = slips * slipW + (slips - 1) * gap;
      const right = (w + total) / 2;
      for (let i = 0; i < slips; i++) {
        const x = right - (i + 1) * slipW - i * gap;
        ctx.fillStyle = linear(ctx, x, 0, x + slipW, 0, [[0, "#B8955A"], [0.25, "#DCBE84"], [0.7, "#D2B074"], [1, "#A9844B"]]);
        roundRect(ctx, x, top - 14 * u, slipW, bottom - top + 28 * u, 4 * u);
        ctx.fill();
        ctx.fillStyle = "rgba(90,60,25,.12)";
        for (let k = 0; k < 5; k++) ctx.fillRect(x + f.rand() * slipW, top, 0.8 * u, bottom - top);
      }
      // 编绳
      ctx.strokeStyle = "#5B3A1E";
      ctx.lineWidth = 3 * u;
      [top + 6 * u, bottom - 6 * u].forEach((y) => {
        ctx.beginPath();
        ctx.moveTo(right - total - 10 * u, y);
        ctx.lineTo(right + 10 * u, y);
        ctx.stroke();
      });
      ctx.fillStyle = "#3B2A16";
      ctx.font = `400 ${size}px ${f.font}`;
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      const cap = slips * perCol;
      const list = chars.length > cap ? chars.slice(0, cap - 1).concat("…") : chars;
      list.forEach((ch, i) => {
        const c = Math.floor(i / perCol);
        const r = i % perCol;
        const x = right - c * (slipW + gap) - slipW / 2;
        ctx.fillText(VERTICAL[ch] ?? ch, x, top + 18 * u + size * 0.5 + r * size * 1.15);
      });
      ctx.textBaseline = "alphabetic";
      if (f.showSource) {
        ctx.fillStyle = "rgba(230,210,170,.85)";
        ctx.font = `400 ${14 * u}px ${f.font}`;
        ctx.textAlign = "center";
        ctx.fillText(ellipsize(ctx, "—— " + sourceText(f), w - 80 * u), w / 2, h - 66 * u);
        if (f.input.author) {
          ctx.font = `400 ${12 * u}px ${f.font}`;
          ctx.fillText(f.input.author, w / 2, h - 44 * u);
        }
      }
      brand(f, "rgba(230,210,170,.5)", w - 24 * u, h - 18 * u, "right");
    },
  },
  {
    id: "gaozhi",
    name: "方格稿纸",
    swatch: ["#FBF7EE", "#2D2A26", "#B5483A"],
    font: "kai",
    draw(f) {
      const { ctx, w, h, u } = f;
      ctx.fillStyle = "#FBF7EE";
      ctx.fillRect(0, 0, w, h);
      grain(f, 0.025);
      const chars = [...f.input.quote.replace(/\s+/g, "")];
      const mx = 40 * u;
      const top = 70 * u;
      const bottom = h - (f.showSource ? 120 : 70) * u;
      let cols = 12;
      let cell = (w - 2 * mx) / cols;
      let rows = Math.floor((bottom - top) / (cell * 1.25));
      while (cols < 22 && chars.length > cols * rows) {
        cols++;
        cell = (w - 2 * mx) / cols;
        rows = Math.floor((bottom - top) / (cell * 1.25));
      }
      const pitch = cell * 1.25;
      ctx.strokeStyle = "rgba(181,72,58,.55)";
      ctx.lineWidth = 0.9 * u;
      for (let r = 0; r < rows; r++) {
        const y = top + r * pitch;
        for (let c = 0; c < cols; c++) ctx.strokeRect(mx + c * cell, y, cell, cell);
      }
      ctx.strokeRect(mx - 6 * u, top - 8 * u, w - 2 * mx + 12 * u, rows * pitch - (pitch - cell) + 16 * u);
      ctx.fillStyle = "#2D2A26";
      ctx.font = `400 ${cell * 0.66}px ${f.font}`;
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      const cap = cols * rows;
      const list = chars.length > cap ? chars.slice(0, cap - 1).concat("…") : chars;
      list.forEach((ch, i) => {
        const c = i % cols;
        const r = Math.floor(i / cols);
        ctx.fillText(ch, mx + c * cell + cell / 2, top + r * pitch + cell / 2 + 1 * u);
      });
      ctx.textBaseline = "alphabetic";
      ctx.fillStyle = "rgba(181,72,58,.8)";
      ctx.font = `400 ${10.5 * u}px ${FONTS[3].family}`;
      ctx.textAlign = "right";
      ctx.fillText(`${cols}×${rows}=${cols * rows}`, w - mx, top + rows * pitch + 10 * u);
      ctx.textAlign = "left";
      ctx.fillText("细品得到稿纸", mx, 46 * u);
      if (f.showSource) {
        ctx.fillStyle = "#5C564D";
        ctx.font = `400 ${14 * u}px ${f.font}`;
        ctx.textAlign = "right";
        ctx.fillText(ellipsize(ctx, "—— " + sourceText(f), w - 2 * mx), w - mx, h - 72 * u);
        if (f.input.author) {
          ctx.font = `400 ${12 * u}px ${f.font}`;
          ctx.fillText(f.input.author, w - mx, h - 50 * u);
        }
      }
    },
  },
];

export const POSTER_TEMPLATES: { id: string; name: string; swatch: [string, string, string]; font: PosterFont }[] = TEMPLATES.map(
  ({ id, name, swatch, font }) => ({ id, name, swatch, font }),
);

/** 渲染到给定 canvas（会重设尺寸）。 */
export function renderPoster(canvas: HTMLCanvasElement, input: PosterInput, opts: PosterOptions): void {
  const scale = opts.scale ?? 2;
  const lw = opts.width ?? 540;
  const lh = ratioHeight(opts.ratio, lw);
  canvas.width = Math.round(lw * scale);
  canvas.height = Math.round(lh * scale);
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("Canvas 不可用");
  const t = TEMPLATES.find((x) => x.id === opts.template) ?? TEMPLATES[0];
  const family = (FONTS.find((x) => x.id === opts.font) ?? FONTS[0]).family;
  ctx.save();
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  t.draw({
    ctx,
    w: canvas.width,
    h: canvas.height,
    u: (lw * scale) / 540,
    font: family,
    input: { ...input, quote: (input.quote || "").trim() || "……" },
    showSource: opts.showSource,
    rand: seeded(hash(t.id + input.quote)),
  });
  ctx.restore();
}

/** 预加载海报字体，避免首帧回退字体。 */
export async function loadPosterFont(font: PosterFont): Promise<void> {
  const fam = (FONTS.find((x) => x.id === font) ?? FONTS[0]).family;
  try {
    await (document as Document & { fonts?: FontFaceSet }).fonts?.load(`400 32px ${fam}`, "细品得到");
  } catch {
    /* 系统字体无需加载 */
  }
}

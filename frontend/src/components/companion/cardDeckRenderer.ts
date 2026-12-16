/**
 * 知识卡片组（CardDeck）高清 2x HTML5 Canvas 排版渲染器（复刻 Sip MediaCardDeckPanel 出版级 3:4 多页图文卡）。
 * - 6 款精选东方出版卡片主题：霜银杂志、水墨书房、朱砂漆印、雨霁青瓷、暗夜黑曜、暖杏手账
 * - 3 种画幅比例：3:4（默认 1080×1440）、4:5（1080×1350）、1:1（1080×1080）
 * - 三类卡片版式：第 1 张封面大字卡（cover）、中间结构化要点+金句卡（point）、末张核心带走总结卡（summary）
 * - 海报与知识卡片配色属于作品本身（CONTRACT §5 例外），同时在无原生 Canvas 2D 的单测环境自动优雅回退为矢量 SVG Data URI。
 */
import type { CardSlide, CardSlideKind } from "../../api/client";

export type CardAspectRatio = "3:4" | "4:5" | "1:1";

export type CardThemeId =
  | "frost-magazine"
  | "ink-study"
  | "cinnabar-seal"
  | "celadon-rain"
  | "obsidian-night"
  | "apricot-journal";

export interface CardThemeSpec {
  id: CardThemeId;
  name: string;
  tag: string;
  bg: string;
  bgEnd: string;
  surface: string;
  ink: string;
  muted: string;
  accent: string;
  accentSoft: string;
  border: string;
  dark: boolean;
  titleFont: string;
  bodyFont: string;
}

const FONT_SERIF = '"Noto Serif SC", "Source Han Serif SC", "Songti SC", "STSong", Georgia, serif';
const FONT_KAI = '"LXGW WenKai", "Kaiti SC", "STKaiti", "Noto Serif SC", serif';
const FONT_SANS = '-apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Noto Sans SC", sans-serif';
const FONT_MONO = 'ui-monospace, "SF Mono", Menlo, Consolas, monospace';

export const CARD_THEMES: readonly CardThemeSpec[] = [
  {
    id: "frost-magazine",
    name: "霜银杂志",
    tag: "冷银琥珀",
    bg: "#F8F9FB",
    bgEnd: "#ECEFF4",
    surface: "#FFFFFF",
    ink: "#14161A",
    muted: "#5A6270",
    accent: "#B44508",
    accentSoft: "rgba(180, 69, 8, 0.11)",
    border: "rgba(20, 22, 26, 0.12)",
    dark: false,
    titleFont: FONT_SERIF,
    bodyFont: FONT_SANS,
  },
  {
    id: "ink-study",
    name: "水墨书房",
    tag: "宣纸松烟",
    bg: "#F5F1E6",
    bgEnd: "#EAE3D2",
    surface: "rgba(255, 253, 248, 0.78)",
    ink: "#1D201E",
    muted: "#5D615B",
    accent: "#2D6A4F",
    accentSoft: "rgba(45, 106, 79, 0.12)",
    border: "rgba(29, 32, 30, 0.14)",
    dark: false,
    titleFont: FONT_KAI,
    bodyFont: FONT_SERIF,
  },
  {
    id: "cinnabar-seal",
    name: "朱砂漆印",
    tag: "骨瓷朱印",
    bg: "#FAF8F3",
    bgEnd: "#F1ECE1",
    surface: "#FFFFFF",
    ink: "#1F1B18",
    muted: "#675F58",
    accent: "#9F1239",
    accentSoft: "rgba(159, 18, 57, 0.10)",
    border: "rgba(159, 18, 57, 0.20)",
    dark: false,
    titleFont: FONT_SERIF,
    bodyFont: FONT_SERIF,
  },
  {
    id: "celadon-rain",
    name: "雨霁青瓷",
    tag: "宋瓷天青",
    bg: "#EBF4F0",
    bgEnd: "#D6E7E1",
    surface: "rgba(255, 255, 255, 0.80)",
    ink: "#133530",
    muted: "#486B65",
    accent: "#0F766E",
    accentSoft: "rgba(15, 118, 110, 0.12)",
    border: "rgba(15, 118, 110, 0.18)",
    dark: false,
    titleFont: FONT_SERIF,
    bodyFont: FONT_SANS,
  },
  {
    id: "obsidian-night",
    name: "暗夜黑曜",
    tag: "黑金典藏",
    bg: "#12141A",
    bgEnd: "#1A1E28",
    surface: "rgba(255, 255, 255, 0.055)",
    ink: "#F3F4F8",
    muted: "#9CA4B4",
    accent: "#F59E0B",
    accentSoft: "rgba(245, 158, 11, 0.15)",
    border: "rgba(255, 255, 255, 0.13)",
    dark: true,
    titleFont: FONT_SERIF,
    bodyFont: FONT_SANS,
  },
  {
    id: "apricot-journal",
    name: "暖杏手账",
    tag: "柔光手账",
    bg: "#FDF6EC",
    bgEnd: "#F8E7D2",
    surface: "rgba(255, 255, 255, 0.82)",
    ink: "#2C1E14",
    muted: "#755A47",
    accent: "#C2410C",
    accentSoft: "rgba(194, 65, 12, 0.11)",
    border: "rgba(194, 65, 12, 0.16)",
    dark: false,
    titleFont: FONT_KAI,
    bodyFont: FONT_SANS,
  },
] as const;

export const CARD_RATIOS: readonly CardAspectRatio[] = ["3:4", "4:5", "1:1"] as const;

export interface CardDeckMeta {
  title: string;
  sourceTitle: string;
  author?: string;
}

export interface CardRenderOptions {
  themeId: CardThemeId;
  ratio: CardAspectRatio;
  /** 逻辑基准宽度（默认 540，scale=2 时输出 1080px 宽） */
  width?: number;
  /** 高清像素倍率（默认 2） */
  scale?: number;
}

export function getCardTheme(themeId?: string | null): CardThemeSpec {
  return CARD_THEMES.find((t) => t.id === themeId) ?? CARD_THEMES[0];
}

export function cardNumericAspect(ratio: CardAspectRatio): number {
  switch (ratio) {
    case "4:5":
      return 4 / 5;
    case "1:1":
      return 1;
    case "3:4":
    default:
      return 3 / 4;
  }
}

export function cardDimensions(
  ratio: CardAspectRatio,
  logicalWidth = 540,
  scale = 2,
): { logicalW: number; logicalH: number; pixelW: number; pixelH: number } {
  const logicalW = Math.max(240, Math.round(logicalWidth));
  const logicalH =
    ratio === "1:1"
      ? logicalW
      : ratio === "4:5"
        ? Math.round((logicalW * 5) / 4)
        : Math.round((logicalW * 4) / 3);
  return {
    logicalW,
    logicalH,
    pixelW: Math.round(logicalW * scale),
    pixelH: Math.round(logicalH * scale),
  };
}

/** 归一化后端或模型返回的 slides 数组，确保首尾结构、文本清洗与空数组兜底稳健。 */
export function normalizeCardSlides(
  rawSlides: Partial<CardSlide>[] | null | undefined,
  meta: CardDeckMeta,
): CardSlide[] {
  const list = Array.isArray(rawSlides) ? rawSlides : [];
  const cleaned: CardSlide[] = list
    .map((s, idx): CardSlide | null => {
      if (!s || typeof s !== "object") return null;
      const rawKind = String(s.kind || "");
      const kind: CardSlideKind =
        rawKind === "cover" || rawKind === "point" || rawKind === "summary"
          ? rawKind
          : idx === 0
            ? "cover"
            : idx === list.length - 1 && list.length >= 3
              ? "summary"
              : "point";
      const title = String(s.title || "").trim();
      const subtitle = String(s.subtitle || "").trim();
      const kicker = String(s.kicker || "").trim();
      const quote = String(s.quote || "").trim();
      const timestamp = String(s.timestamp || "").trim();
      const bullets = Array.isArray(s.bullets)
        ? s.bullets.map((b) => String(b || "").trim()).filter(Boolean)
        : [];
      if (!title && bullets.length === 0 && !quote) return null;
      return {
        kind,
        kicker: kicker || undefined,
        title: title || meta.title || "核心要点",
        subtitle: subtitle || undefined,
        bullets,
        quote: quote || undefined,
        timestamp: timestamp || undefined,
      };
    })
    .filter((x): x is CardSlide => Boolean(x));

  if (cleaned.length > 0) {
    return cleaned;
  }

  // 空数据最小安全兜底卡
  return [
    {
      kind: "cover",
      kicker: meta.sourceTitle || "细品得到",
      title: meta.title || "知识卡片精粹",
      subtitle: meta.author ? `${meta.author} · 核心脉络提炼` : "核心脉络提炼",
      bullets: ["点击右上角「重新提炼」生成完整多页知识卡片组"],
    },
  ];
}

const NO_LINE_START = "，。、；：！？）》」』”’…—,.;:!?)%·";
const NO_LINE_END = "（《「『“‘(";

/** 中英混排带避头尾断行（接收任意测宽函数，方便纯单测与 Canvas 复用）。 */
export function wrapCardText(
  measureWidth: (s: string) => number,
  text: string,
  maxWidth: number,
): string[] {
  const clean = (text || "").replace(/\r/g, "").trim();
  if (!clean) return [];
  const out: string[] = [];
  for (const para of clean.split("\n")) {
    const trimmed = para.trim();
    if (!trimmed) continue;
    const tokens = trimmed.match(/[A-Za-z0-9'’._/-]+\s*|\s+|./gu) ?? [];
    let line = "";
    for (const tok of tokens) {
      const trial = line + tok;
      if (measureWidth(trial.trimEnd()) <= maxWidth || line === "") {
        line = trial;
        continue;
      }
      if (NO_LINE_START.includes(tok[0])) {
        line = trial;
        continue;
      }
      let carry = "";
      while (line.length > 1 && NO_LINE_END.includes(line[line.length - 1])) {
        carry = line[line.length - 1] + carry;
        line = line.slice(0, -1);
      }
      out.push(line.trimEnd());
      line = (carry + tok).trimStart();
    }
    if (line.trimEnd()) out.push(line.trimEnd());
  }
  return out;
}

function clampLines(lines: string[], maxLines: number): string[] {
  if (lines.length <= maxLines) return lines;
  const sliced = lines.slice(0, maxLines);
  sliced[maxLines - 1] = sliced[maxLines - 1].replace(/.?$/u, "…");
  return sliced;
}

function roundRectPath(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
) {
  const rad = Math.max(0, Math.min(r, w / 2, h / 2));
  ctx.beginPath();
  ctx.moveTo(x + rad, y);
  ctx.arcTo(x + w, y, x + w, y + h, rad);
  ctx.arcTo(x + w, y + h, x, y + h, rad);
  ctx.arcTo(x, y + h, x, y, rad);
  ctx.arcTo(x, y, x + w, y, rad);
  ctx.closePath();
}

function ellipsize(ctx: CanvasRenderingContext2D, text: string, maxW: number): string {
  if (ctx.measureText(text).width <= maxW) return text;
  let cur = text;
  while (cur.length > 1 && ctx.measureText(cur + "…").width > maxW) {
    cur = cur.slice(0, -1);
  }
  return cur + "…";
}

function drawThemeBackdrop(
  ctx: CanvasRenderingContext2D,
  theme: CardThemeSpec,
  w: number,
  h: number,
  u: number,
) {
  const grad = ctx.createLinearGradient(0, 0, w * 0.35, h);
  grad.addColorStop(0, theme.bg);
  grad.addColorStop(1, theme.bgEnd);
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, w, h);

  if (theme.id === "ink-study") {
    // 淡墨远山层叠底纹
    ctx.save();
    const layers = [
      { y: h * 0.84, amp: 26 * u, alpha: 0.055 },
      { y: h * 0.90, amp: 18 * u, alpha: 0.085 },
    ];
    layers.forEach((l, idx) => {
      ctx.fillStyle = `rgba(35, 52, 44, ${l.alpha})`;
      ctx.beginPath();
      ctx.moveTo(0, h);
      for (let x = 0; x <= w; x += 8 * u) {
        const t = x / w;
        const y =
          l.y -
          l.amp * Math.sin(t * Math.PI * (2.2 + idx)) -
          l.amp * 0.5 * Math.cos(t * Math.PI * (4.5 + idx));
        ctx.lineTo(x, y);
      }
      ctx.lineTo(w, h);
      ctx.closePath();
      ctx.fill();
    });
    ctx.restore();
  } else if (theme.id === "cinnabar-seal") {
    // 骨瓷双细线边栏
    ctx.save();
    ctx.strokeStyle = theme.border;
    ctx.lineWidth = 1.2 * u;
    ctx.strokeRect(18 * u, 18 * u, w - 36 * u, h - 36 * u);
    ctx.lineWidth = 0.6 * u;
    ctx.strokeRect(23 * u, 23 * u, w - 46 * u, h - 46 * u);
    ctx.restore();
  } else if (theme.id === "obsidian-night") {
    // 暗夜顶部柔和琥珀日珥光晕
    ctx.save();
    const rg = ctx.createRadialGradient(w * 0.85, h * 0.08, 0, w * 0.85, h * 0.08, w * 0.65);
    rg.addColorStop(0, "rgba(245, 158, 11, 0.16)");
    rg.addColorStop(1, "rgba(245, 158, 11, 0)");
    ctx.fillStyle = rg;
    ctx.fillRect(0, 0, w, h);
    ctx.restore();
  } else if (theme.id === "apricot-journal") {
    // 手账柔和圆点网格
    ctx.save();
    ctx.fillStyle = "rgba(180, 95, 40, 0.09)";
    const step = 22 * u;
    for (let y = 28 * u; y < h - 24 * u; y += step) {
      for (let x = 28 * u; x < w - 24 * u; x += step) {
        ctx.beginPath();
        ctx.arc(x, y, 0.9 * u, 0, Math.PI * 2);
        ctx.fill();
      }
    }
    ctx.restore();
  } else if (theme.id === "celadon-rain") {
    // 温润天青光晕
    ctx.save();
    const rg = ctx.createRadialGradient(w * 0.15, h * 0.12, 0, w * 0.15, h * 0.12, w * 0.7);
    rg.addColorStop(0, "rgba(255, 255, 255, 0.55)");
    rg.addColorStop(1, "rgba(255, 255, 255, 0)");
    ctx.fillStyle = rg;
    ctx.fillRect(0, 0, w, h);
    ctx.restore();
  }
}

function escapeXml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

/** 无原生 Canvas 2D 环境（如 happy-dom 单测）的确定性矢量 SVG 回退渲染。 */
function buildSvgFallbackDataUrl(
  slide: CardSlide,
  index: number,
  total: number,
  meta: CardDeckMeta,
  theme: CardThemeSpec,
  w: number,
  h: number,
): string {
  const pageTag = `${String(index + 1).padStart(2, "0")} / ${String(total).padStart(2, "0")}`;
  const bulletsXml = (slide.bullets || [])
    .slice(0, 4)
    .map(
      (b, idx) =>
        `<text x="48" y="${260 + idx * 44}" fill="${theme.ink}" font-size="18">• ${escapeXml(b.slice(0, 36))}</text>`,
    )
    .join("");
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}">
    <rect width="100%" height="100%" fill="${theme.bg}"/>
    <text x="48" y="64" fill="${theme.accent}" font-size="15" font-weight="600">${escapeXml(slide.kicker || meta.sourceTitle || "细品得到")}</text>
    <text x="${w - 48}" y="64" fill="${theme.muted}" font-size="14" text-anchor="end">${pageTag}</text>
    <text x="48" y="140" fill="${theme.ink}" font-size="30" font-weight="700">${escapeXml(slide.title)}</text>
    ${slide.subtitle ? `<text x="48" y="182" fill="${theme.muted}" font-size="17">${escapeXml(slide.subtitle)}</text>` : ""}
    ${bulletsXml}
    ${slide.quote ? `<text x="48" y="${h - 96}" fill="${theme.accent}" font-size="16">“${escapeXml(slide.quote.slice(0, 40))}”</text>` : ""}
    <text x="48" y="${h - 42}" fill="${theme.muted}" font-size="13">${escapeXml(meta.sourceTitle || meta.title)} · 细品得到</text>
  </svg>`;
  return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
}

/**
 * 在给定 `<canvas>` 上绘制单张知识卡片并返回导出 Data URL。
 */
export function renderCardSlideToCanvas(
  canvas: HTMLCanvasElement,
  slide: CardSlide,
  index: number,
  total: number,
  meta: CardDeckMeta,
  options: CardRenderOptions,
): string {
  const theme = getCardTheme(options.themeId);
  const scale = options.scale ?? 2;
  const { logicalW: w, logicalH: h, pixelW, pixelH } = cardDimensions(
    options.ratio,
    options.width ?? 540,
    scale,
  );

  canvas.width = pixelW;
  canvas.height = pixelH;

  let ctx: CanvasRenderingContext2D | null = null;
  try {
    ctx = canvas.getContext("2d");
  } catch {
    ctx = null;
  }
  if (!ctx) {
    return buildSvgFallbackDataUrl(slide, index, total, meta, theme, pixelW, pixelH);
  }

  ctx.save();
  ctx.scale(scale, scale);

  const u = w / 540;
  const padX = (theme.id === "cinnabar-seal" ? 44 : 40) * u;
  const innerW = w - padX * 2;
  const pageNo = `${String(index + 1).padStart(2, "0")} / ${String(Math.max(1, total)).padStart(2, "0")}`;

  drawThemeBackdrop(ctx, theme, w, h, u);

  // ─────────────── 顶部栏（刊头胶囊 + 页码） ───────────────
  const topY = 38 * u;
  const defaultKicker =
    slide.kind === "cover"
      ? meta.sourceTitle || "细品得到 · 知识精粹"
      : slide.kind === "summary"
        ? "核心带走 · TAKEAWAY"
        : `核心洞察 ${String(index).padStart(2, "0")}`;
  const kickerText = (slide.kicker || defaultKicker).trim();

  ctx.font = `600 ${12 * u}px ${FONT_SANS}`;
  const maxKickerW = innerW - 86 * u;
  const safeKicker = ellipsize(ctx, kickerText, maxKickerW - 22 * u);
  const pillW = Math.min(maxKickerW, ctx.measureText(safeKicker).width + 22 * u);
  const pillH = 25 * u;

  ctx.fillStyle = theme.accentSoft;
  roundRectPath(ctx, padX, topY, pillW, pillH, 12.5 * u);
  ctx.fill();

  ctx.fillStyle = theme.accent;
  ctx.textAlign = "left";
  ctx.textBaseline = "middle";
  ctx.fillText(safeKicker, padX + 11 * u, topY + pillH / 2 + 0.5 * u);

  ctx.font = `600 ${12 * u}px ${FONT_MONO}`;
  ctx.fillStyle = theme.muted;
  ctx.textAlign = "right";
  ctx.fillText(pageNo, w - padX, topY + pillH / 2);
  ctx.textBaseline = "alphabetic";

  const footerY = h - 36 * u;
  const contentBottom = footerY - 24 * u;
  let cursorY = topY + pillH + 24 * u;

  const measure = (s: string) => ctx!.measureText(s).width;

  if (slide.kind === "cover") {
    // ─────────────── 封面大字版式 ───────────────
    ctx.fillStyle = theme.accent;
    ctx.fillRect(padX, cursorY, 38 * u, 3.2 * u);
    cursorY += 22 * u;

    // 自适应主标题字号（36 -> 24）
    let titleSize = (options.ratio === "1:1" ? 31 : 35) * u;
    let titleLines: string[] = [];
    for (; titleSize >= 23 * u; titleSize -= 1.5 * u) {
      ctx.font = `700 ${titleSize}px ${theme.titleFont}`;
      titleLines = wrapCardText(measure, slide.title, innerW);
      if (titleLines.length <= 4) break;
    }
    titleLines = clampLines(titleLines, 4);
    const titleLh = 1.36;
    ctx.fillStyle = theme.ink;
    ctx.font = `700 ${titleSize}px ${theme.titleFont}`;
    ctx.textAlign = "left";
    titleLines.forEach((line, i) => {
      ctx!.fillText(line, padX, cursorY + titleSize * 0.88 + i * titleSize * titleLh);
    });
    cursorY += titleLines.length * titleSize * titleLh + 14 * u;

    if (slide.subtitle) {
      const subSize = 15.5 * u;
      ctx.font = `500 ${subSize}px ${theme.bodyFont}`;
      const subLines = clampLines(wrapCardText(measure, slide.subtitle, innerW), 2);
      ctx.fillStyle = theme.muted;
      subLines.forEach((line, i) => {
        ctx!.fillText(line, padX, cursorY + subSize * 0.88 + i * subSize * 1.55);
      });
      cursorY += subLines.length * subSize * 1.55 + 18 * u;
    } else {
      cursorY += 8 * u;
    }

    // 封面导览卡片（展示核心看点 bullets 或金句 quote）
    const boxTop = Math.max(cursorY, (options.ratio === "1:1" ? h * 0.50 : h * 0.48));
    const availH = contentBottom - boxTop;
    if (availH >= 88 * u) {
      ctx.fillStyle = theme.surface;
      roundRectPath(ctx, padX, boxTop, innerW, availH, 14 * u);
      ctx.fill();
      ctx.strokeStyle = theme.border;
      ctx.lineWidth = 1 * u;
      ctx.stroke();

      let innerY = boxTop + 20 * u;
      const boxPadX = padX + 20 * u;
      const boxW = innerW - 40 * u;

      if (slide.bullets.length > 0) {
        ctx.font = `600 ${11.5 * u}px ${FONT_SANS}`;
        ctx.fillStyle = theme.accent;
        ctx.fillText("本篇核心脉络", boxPadX, innerY + 10 * u);
        innerY += 24 * u;

        const bSize = 14 * u;
        const bLh = 1.52;
        ctx.font = `400 ${bSize}px ${theme.bodyFont}`;
        for (let bi = 0; bi < Math.min(3, slide.bullets.length); bi++) {
          const bLines = clampLines(wrapCardText(measure, slide.bullets[bi], boxW - 22 * u), 2);
          if (innerY + bLines.length * bSize * bLh > boxTop + availH - (slide.quote ? 52 * u : 14 * u)) {
            break;
          }
          ctx.fillStyle = theme.accent;
          ctx.beginPath();
          ctx.arc(boxPadX + 5 * u, innerY + bSize * 0.58, 3 * u, 0, Math.PI * 2);
          ctx.fill();

          ctx.fillStyle = theme.ink;
          bLines.forEach((l, li) => {
            ctx!.fillText(l, boxPadX + 18 * u, innerY + bSize * 0.88 + li * bSize * bLh);
          });
          innerY += bLines.length * bSize * bLh + 10 * u;
        }
      }

      if (slide.quote && boxTop + availH - innerY >= 40 * u) {
        const qSize = 13.5 * u;
        ctx.font = `500 ${qSize}px ${FONT_SERIF}`;
        const qLines = clampLines(wrapCardText(measure, `“${slide.quote}”`, boxW), 2);
        const qTop = boxTop + availH - 16 * u - qLines.length * qSize * 1.5;
        ctx.fillStyle = theme.border;
        ctx.fillRect(boxPadX, qTop - 9 * u, boxW, 0.8 * u);
        ctx.fillStyle = theme.muted;
        qLines.forEach((l, li) => {
          ctx!.fillText(l, boxPadX, qTop + qSize * 0.88 + li * qSize * 1.5);
        });
      }
    }
  } else {
    // ─────────────── 中间要点卡（point）与末张带走总结卡（summary） ───────────────
    const isSummary = slide.kind === "summary";
    let hSize = (options.ratio === "1:1" ? 22 : 24.5) * u;
    ctx.font = `700 ${hSize}px ${theme.titleFont}`;
    let hLines = wrapCardText(measure, slide.title, innerW);
    if (hLines.length > 2) {
      hSize = 21 * u;
      ctx.font = `700 ${hSize}px ${theme.titleFont}`;
      hLines = clampLines(wrapCardText(measure, slide.title, innerW), 3);
    }
    const hLh = 1.35;
    ctx.fillStyle = theme.ink;
    ctx.textAlign = "left";
    hLines.forEach((l, i) => {
      ctx!.fillText(l, padX, cursorY + hSize * 0.88 + i * hSize * hLh);
    });
    cursorY += hLines.length * hSize * hLh + 8 * u;

    if (slide.subtitle) {
      const sSize = 13.5 * u;
      ctx.font = `400 ${sSize}px ${theme.bodyFont}`;
      const sLines = clampLines(wrapCardText(measure, slide.subtitle, innerW), 2);
      ctx.fillStyle = theme.muted;
      sLines.forEach((l, i) => {
        ctx!.fillText(l, padX, cursorY + sSize * 0.88 + i * sSize * 1.48);
      });
      cursorY += sLines.length * sSize * 1.48 + 14 * u;
    } else {
      cursorY += 8 * u;
    }

    // 预留底部金句高度
    let quoteReserve = 0;
    let quoteLines: string[] = [];
    const qFontSize = 13.5 * u;
    if (slide.quote) {
      ctx.font = `500 ${qFontSize}px ${FONT_SERIF}`;
      quoteLines = clampLines(wrapCardText(measure, slide.quote, innerW - 36 * u), 3);
      quoteReserve = quoteLines.length * qFontSize * 1.55 + 34 * u;
    }

    const bulletsAvailH = Math.max(90 * u, contentBottom - cursorY - quoteReserve);
    const bullets = slide.bullets.length > 0 ? slide.bullets.slice(0, 5) : [];

    if (bullets.length > 0) {
      // 动态匹配要点字号以确保完全放入画布不裁切
      let bSize = (options.ratio === "1:1" ? 14 : 15) * u;
      const bLh = 1.55;
      const cardGap = 9 * u;
      const cardPadY = 11 * u;
      let wrappedBullets: string[][] = [];

      for (; bSize >= 12 * u; bSize -= 1 * u) {
        ctx.font = `400 ${bSize}px ${theme.bodyFont}`;
        wrappedBullets = bullets.map((b) =>
          clampLines(wrapCardText(measure, b, innerW - 56 * u), 4),
        );
        const totalNeed = wrappedBullets.reduce(
          (acc, lines) => acc + lines.length * bSize * bLh + cardPadY * 2 + cardGap,
          0,
        );
        if (totalNeed <= bulletsAvailH) break;
      }

      for (let bi = 0; bi < wrappedBullets.length; bi++) {
        const lines = wrappedBullets[bi];
        const cardH = lines.length * bSize * bLh + cardPadY * 2;
        if (cursorY + cardH > contentBottom - quoteReserve + 4 * u && bi > 0) break;

        ctx.fillStyle = theme.surface;
        roundRectPath(ctx, padX, cursorY, innerW, cardH, 11 * u);
        ctx.fill();
        ctx.strokeStyle = theme.border;
        ctx.lineWidth = 1 * u;
        ctx.stroke();

        // 左侧序号或核对徽标
        const badgeSize = 20 * u;
        const badgeX = padX + 13 * u;
        const badgeY = cursorY + cardPadY + 1 * u;
        ctx.fillStyle = theme.accentSoft;
        roundRectPath(ctx, badgeX, badgeY, badgeSize, badgeSize, 6 * u);
        ctx.fill();

        ctx.fillStyle = theme.accent;
        ctx.font = `700 ${11 * u}px ${FONT_MONO}`;
        ctx.textAlign = "center";
        ctx.textBaseline = "middle";
        ctx.fillText(
          isSummary ? "✓" : String(bi + 1).padStart(2, "0"),
          badgeX + badgeSize / 2,
          badgeY + badgeSize / 2 + 0.5 * u,
        );
        ctx.textAlign = "left";
        ctx.textBaseline = "alphabetic";

        ctx.fillStyle = theme.ink;
        ctx.font = `400 ${bSize}px ${theme.bodyFont}`;
        lines.forEach((l, li) => {
          ctx!.fillText(
            l,
            badgeX + badgeSize + 11 * u,
            cursorY + cardPadY + bSize * 0.86 + li * bSize * bLh,
          );
        });

        cursorY += cardH + cardGap;
      }
    }

    // 底部金句点睛块
    if (quoteLines.length > 0 && contentBottom - cursorY >= 42 * u) {
      const qBoxH = Math.min(
        contentBottom - cursorY,
        quoteLines.length * qFontSize * 1.55 + 22 * u,
      );
      const qBoxY = contentBottom - qBoxH;
      ctx.fillStyle = theme.accentSoft;
      roundRectPath(ctx, padX, qBoxY, innerW, qBoxH, 10 * u);
      ctx.fill();

      ctx.fillStyle = theme.accent;
      ctx.font = `700 ${22 * u}px Georgia, serif`;
      ctx.fillText("“", padX + 11 * u, qBoxY + 22 * u);

      ctx.fillStyle = theme.ink;
      ctx.font = `500 ${qFontSize}px ${FONT_SERIF}`;
      quoteLines.forEach((l, li) => {
        ctx!.fillText(
          l,
          padX + 26 * u,
          qBoxY + 11 * u + qFontSize * 0.86 + li * qFontSize * 1.52,
        );
      });
    }
  }

  // ─────────────── 底栏（出处 + 细品得到印记） ───────────────
  ctx.fillStyle = theme.border;
  ctx.fillRect(padX, footerY - 13 * u, innerW, 0.8 * u);

  ctx.font = `400 ${11.5 * u}px ${FONT_SANS}`;
  ctx.fillStyle = theme.muted;
  ctx.textAlign = "left";
  const srcParts = [
    meta.sourceTitle ? `《${meta.sourceTitle}》` : "",
    meta.author || "",
  ].filter(Boolean);
  const leftFoot = ellipsize(ctx, srcParts.join(" · ") || meta.title || "细品得到", innerW - 90 * u);
  ctx.fillText(leftFoot, padX, footerY + 2 * u);

  ctx.font = `600 ${11 * u}px ${FONT_SANS}`;
  ctx.fillStyle = theme.accent;
  ctx.textAlign = "right";
  ctx.fillText("细品得到", w - padX, footerY + 2 * u);

  ctx.restore();

  try {
    const uri = canvas.toDataURL("image/png");
    if (uri && uri.startsWith("data:image/")) {
      return uri;
    }
  } catch {
    // ignore and fallback
  }
  return buildSvgFallbackDataUrl(slide, index, total, meta, theme, pixelW, pixelH);
}

/** 批量渲染整套知识卡片为高清 PNG Data URI 数组。 */
export function renderCardDeckDataUrls(
  slides: CardSlide[],
  meta: CardDeckMeta,
  options: CardRenderOptions,
): string[] {
  const normalized = normalizeCardSlides(slides, meta);
  const canvas =
    typeof document !== "undefined"
      ? document.createElement("canvas")
      : ({ width: 0, height: 0, getContext: () => null } as unknown as HTMLCanvasElement);
  return normalized.map((slide, idx) =>
    renderCardSlideToCanvas(canvas, slide, idx, normalized.length, meta, options),
  );
}

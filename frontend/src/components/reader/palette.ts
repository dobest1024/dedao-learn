/**
 * 四色东方纸感划线色盘（契约 §4：amber | celadon | indigo | crimson）。
 * 内容划线与界面主题独立配色（Sip DESIGN.md §品牌色与五套界面主题），通过 CSS 变量支持明暗模式切换。
 */

export type HighlightColorId = "amber" | "celadon" | "indigo" | "crimson";

export interface HighlightSwatch {
  id: HighlightColorId;
  label: string;
  dotVar: string;
  bgVar: string;
}

export const HIGHLIGHT_COLORS: readonly HighlightSwatch[] = [
  { id: "amber", label: "琥珀", dotVar: "var(--hl-amber-line)", bgVar: "var(--hl-amber-bg)" },
  { id: "celadon", label: "天青", dotVar: "var(--hl-celadon-line)", bgVar: "var(--hl-celadon-bg)" },
  { id: "indigo", label: "深靛", dotVar: "var(--hl-indigo-line)", bgVar: "var(--hl-indigo-bg)" },
  { id: "crimson", label: "朱印", dotVar: "var(--hl-crimson-line)", bgVar: "var(--hl-crimson-bg)" },
];

export const READER_FONTS: readonly { id: string; label: string; family: string }[] = [
  {
    id: "serif",
    label: "宋体",
    family: '"Noto Serif SC", "Source Han Serif SC", "Songti SC", "STSong", serif',
  },
  {
    id: "kai",
    label: "楷体",
    family: '"LXGW WenKai", "Kaiti SC", "STKaiti", "KaiTi", serif',
  },
  {
    id: "sans",
    label: "黑体",
    family: '"PingFang SC", "Hiragino Sans GB", "Noto Sans SC", system-ui, sans-serif',
  },
];

export function resolveReaderFontFamily(id?: string): string {
  if (!id) return READER_FONTS[0].family;
  if (id === "song" || id === "serif") return READER_FONTS[0].family;
  if (id === "kai" || id === "kaiti") return READER_FONTS[1].family;
  if (id === "hei" || id === "sans" || id === "pingfang") return READER_FONTS[2].family;
  const hit = READER_FONTS.find((f) => f.id === id);
  return hit ? hit.family : READER_FONTS[0].family;
}

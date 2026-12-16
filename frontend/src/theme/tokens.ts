/**
 * 细品得到 · 主题与几何令牌（移植自 Sip tokens.ts，纯 DOM + CSS 变量实现）。
 * 五套四字命名主题 × 浅色 / 深色 / 跟随系统，严格三阶表面层级（--paper / --list / --card）。
 */
import type { ColorMode, HighlightColor, ThemeId } from "../api/client";

export type SipThemeId = ThemeId;
export type SipColorMode = ColorMode;

export const DEFAULT_THEME_ID: ThemeId = "frost-amber";
export const DEFAULT_COLOR_MODE: ColorMode = "system";

export interface ThemePalette {
  paper: string;
  list: string;
  card: string;
  border: string;
  ink: string;
  muted: string;
  accent: string;
  accentDot: string;
  btnBg: string;
  btnFg: string;
}

export interface ThemePreset {
  id: ThemeId;
  name: string;
  subtitle: string;
  description: string;
  isDefault?: boolean;
  light: ThemePalette;
  dark: ThemePalette;
}

export const SIP_THEMES: readonly ThemePreset[] = [
  {
    id: "frost-amber",
    name: "霜银琥珀",
    subtitle: "Cool Zinc · Amber",
    description: "冷锌银灰 × 细品琥珀橙，清透克制带一点温润",
    isDefault: true,
    light: {
      paper: "#FFFFFF",
      list: "#F6F7F9",
      card: "#EFF1F5",
      border: "#D8DEE8",
      ink: "#14161A",
      muted: "#545B68",
      accent: "#B44508",
      accentDot: "#D96814",
      btnBg: "#14161A",
      btnFg: "#FFFFFF",
    },
    dark: {
      paper: "#0F1115",
      list: "#15181E",
      card: "#1C2028",
      border: "#2B3240",
      ink: "#F1F3F7",
      muted: "#949DAA",
      accent: "#F59E56",
      accentDot: "#F59E56",
      btnBg: "#F1F3F7",
      btnFg: "#0F1115",
    },
  },
  {
    id: "pure-ink",
    name: "素纸纯墨",
    subtitle: "Swiss Monochrome",
    description: "瑞士纯黑白灰，零彩色干扰，把色彩留给封面与划线",
    light: {
      paper: "#FFFFFF",
      list: "#F5F5F5",
      card: "#ECECEC",
      border: "#D6D6D6",
      ink: "#111111",
      muted: "#525252",
      accent: "#111111",
      accentDot: "#111111",
      btnBg: "#111111",
      btnFg: "#FFFFFF",
    },
    dark: {
      paper: "#0E0E0E",
      list: "#141414",
      card: "#1C1C1C",
      border: "#2E2E2E",
      ink: "#F2F2F2",
      muted: "#9A9A9A",
      accent: "#F2F2F2",
      accentDot: "#F2F2F2",
      btnBg: "#F2F2F2",
      btnFg: "#0E0E0E",
    },
  },
  {
    id: "cloud-indigo",
    name: "云石深靛",
    subtitle: "Graphite · Indigo",
    description: "原生冷银石墨 × 深海出版靛蓝，精密锐利",
    light: {
      paper: "#FFFFFF",
      list: "#F4F6F9",
      card: "#EBEEF3",
      border: "#D2D9E6",
      ink: "#111622",
      muted: "#525C6E",
      accent: "#1A50B8",
      accentDot: "#1D58C9",
      btnBg: "#111622",
      btnFg: "#FFFFFF",
    },
    dark: {
      paper: "#0D1017",
      list: "#131822",
      card: "#1B2230",
      border: "#2A3548",
      ink: "#EEF2F8",
      muted: "#93A0B5",
      accent: "#6AAEFF",
      accentDot: "#6AAEFF",
      btnBg: "#EEF2F8",
      btnFg: "#0D1017",
    },
  },
  {
    id: "bone-seal",
    name: "骨瓷朱印",
    subtitle: "Porcelain · Crimson Seal",
    description: "温润骨瓷暖白 × 官窑朱砂正红，书卷气而不发黄",
    light: {
      paper: "#FAF9F5",
      list: "#F3F1EB",
      card: "#EAE7DF",
      border: "#D6D1C6",
      ink: "#1B1917",
      muted: "#57534E",
      accent: "#9F1239",
      accentDot: "#BE123C",
      btnBg: "#1B1917",
      btnFg: "#FAF9F5",
    },
    dark: {
      paper: "#131211",
      list: "#1A1816",
      card: "#23201E",
      border: "#36322E",
      ink: "#F5F3EE",
      muted: "#A19C94",
      accent: "#F4728A",
      accentDot: "#F4728A",
      btnBg: "#F5F3EE",
      btnFg: "#131211",
    },
  },
  {
    id: "celadon-rain",
    name: "雨霁天青",
    subtitle: "Mineral Celadon",
    description: "极淡矿物青瓷 × 墨玉松青，长文久读更护眼",
    light: {
      paper: "#FFFFFF",
      list: "#F2F6F4",
      card: "#E8EEEC",
      border: "#D2DCD8",
      ink: "#121A18",
      muted: "#4D5D58",
      accent: "#175E56",
      accentDot: "#1C6B5F",
      btnBg: "#121A18",
      btnFg: "#FFFFFF",
    },
    dark: {
      paper: "#0E1312",
      list: "#141A18",
      card: "#1C2422",
      border: "#2B3734",
      ink: "#EEF3F1",
      muted: "#91A39E",
      accent: "#45BDAA",
      accentDot: "#45BDAA",
      btnBg: "#EEF3F1",
      btnFg: "#0E1312",
    },
  },
] as const;

export interface HighlightColorSpec {
  id: HighlightColor;
  name: string;
  swatch: string;
  bgLight: string;
  bgDark: string;
  underline: string;
}

export const HIGHLIGHT_COLORS: readonly HighlightColorSpec[] = [
  {
    id: "amber",
    name: "琥珀",
    swatch: "#D97706",
    bgLight: "rgba(217, 119, 6, 0.18)",
    bgDark: "rgba(245, 158, 11, 0.24)",
    underline: "#D97706",
  },
  {
    id: "celadon",
    name: "天青",
    swatch: "#1C7C6E",
    bgLight: "rgba(28, 124, 110, 0.17)",
    bgDark: "rgba(69, 189, 170, 0.23)",
    underline: "#1C7C6E",
  },
  {
    id: "indigo",
    name: "深靛",
    swatch: "#2563EB",
    bgLight: "rgba(37, 99, 235, 0.16)",
    bgDark: "rgba(96, 165, 250, 0.24)",
    underline: "#2563EB",
  },
  {
    id: "crimson",
    name: "朱印",
    swatch: "#BE123C",
    bgLight: "rgba(190, 18, 60, 0.15)",
    bgDark: "rgba(244, 114, 138, 0.23)",
    underline: "#BE123C",
  },
] as const;

export interface ReaderFontOption {
  id: string;
  name: string;
  family: string;
}

export const READER_FONTS: readonly ReaderFontOption[] = [
  {
    id: "serif",
    name: "思源宋体",
    family: '"Noto Serif SC", "Source Han Serif SC", "Songti SC", "STSong", "SimSun", "NSimSun", Georgia, serif',
  },
  {
    id: "kai",
    name: "霞鹜文楷",
    family: '"LXGW WenKai", "Kaiti SC", "STKaiti", "KaiTi", "FangSong", "Noto Serif SC", serif',
  },
  {
    id: "sans",
    name: "苹方黑体",
    family: '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif',
  },
] as const;

export function resolveReaderFontFamily(fontId?: string | null): string {
  const hit = READER_FONTS.find((f) => f.id === fontId);
  return hit ? hit.family : READER_FONTS[0].family;
}

export const SIP_LAYOUT = {
  TOP_BAR_H: 48,
  TOOLBAR_BTN_H: 28,
  TRAFFIC_LIGHT_SAFE_LEFT: 84,
  COLLAPSED_RAIL_W: 80,
  SIDEBAR_DEFAULT_W: 220,
  MIDDLE_DEFAULT_W: 300,
  MIDDLE_MIN_W: 240,
  MIDDLE_MAX_W: 460,
  COMPANION_W: 340,
} as const;

export function normalizeThemeId(id?: string | null): ThemeId {
  return SIP_THEMES.some((t) => t.id === id) ? (id as ThemeId) : DEFAULT_THEME_ID;
}

export function normalizeColorMode(mode?: string | null): ColorMode {
  return mode === "light" || mode === "dark" || mode === "system" ? mode : DEFAULT_COLOR_MODE;
}

export function getThemePreset(id?: string | null): ThemePreset {
  const norm = normalizeThemeId(id);
  return SIP_THEMES.find((t) => t.id === norm) ?? SIP_THEMES[0];
}

export function resolveEffectiveMode(mode?: ColorMode | null): "light" | "dark" {
  const norm = normalizeColorMode(mode);
  if (norm === "light" || norm === "dark") return norm;
  if (typeof window !== "undefined" && window.matchMedia?.("(prefers-color-scheme: dark)").matches) {
    return "dark";
  }
  return "light";
}

export function getActivePalette(themeId?: string | null, colorMode?: ColorMode | null): ThemePalette {
  const preset = getThemePreset(themeId);
  const resolved = resolveEffectiveMode(colorMode);
  return preset[resolved];
}

let mediaCleanup: (() => void) | null = null;

/**
 * 将主题与明暗模式注入 `<html data-theme data-mode>` 与 CSS 变量。
 * 返回当前解析出的明暗模式（"light" | "dark"）。
 */
export function applyTheme(themeId?: string | null, colorMode?: string | null): "light" | "dark" {
  const nextTheme = normalizeThemeId(themeId);
  const nextMode = normalizeColorMode(colorMode);
  const resolved = resolveEffectiveMode(nextMode);

  if (typeof document !== "undefined") {
    const root = document.documentElement;
    const p = getThemePreset(nextTheme)[resolved];
    root.dataset.theme = nextTheme;
    root.dataset.mode = resolved;
    root.dataset.colorMode = nextMode;
    root.style.colorScheme = resolved;

    root.style.setProperty("--paper", p.paper);
    root.style.setProperty("--list", p.list);
    root.style.setProperty("--card", p.card);
    root.style.setProperty("--border", p.border);
    root.style.setProperty("--ink", p.ink);
    root.style.setProperty("--muted", p.muted);
    root.style.setProperty("--accent", p.accent);
    root.style.setProperty("--accent-dot", p.accentDot);
    root.style.setProperty("--btn-bg", p.btnBg);
    root.style.setProperty("--btn-fg", p.btnFg);

    for (const c of HIGHLIGHT_COLORS) {
      root.style.setProperty(`--hl-${c.id}-bg`, resolved === "dark" ? c.bgDark : c.bgLight);
      root.style.setProperty(`--hl-${c.id}-line`, c.underline);
    }
  }

  if (mediaCleanup) {
    mediaCleanup();
    mediaCleanup = null;
  }
  if (nextMode === "system" && typeof window !== "undefined" && window.matchMedia) {
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const listener = () => {
      applyTheme(nextTheme, "system");
    };
    mq.addEventListener("change", listener);
    mediaCleanup = () => mq.removeEventListener("change", listener);
  }

  return resolved;
}

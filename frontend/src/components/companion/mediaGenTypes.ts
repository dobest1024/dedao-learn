/**
 * 细品得到 · AI 对话生图与 AI 讲解视频共享契约与预设常量。
 * 与后端 `/api/ai/image/*` 和 `/api/ai/video/*` 接口完全对齐。
 */

export type ImageProviderId =
  | "auto"
  | "seedream"
  | "custom"
  | "codex_cli"
  | "gemini"
  | "openai"
  | "siliconflow";

export type ImageAspectRatio = "1:1" | "16:9" | "3:4" | "4:3" | "9:16";

export interface ImageProviderSpec {
  id: ImageProviderId;
  label: string;
  desc: string;
  modelPlaceholder: string;
}

export const IMAGE_PROVIDERS: readonly ImageProviderSpec[] = [
  {
    id: "auto",
    label: "自动选择",
    desc: "优先使用已配置的自定义 / Seedream / Gemini / OpenAI / 硅基流动 / Codex CLI；未配置密钥时自动启用出版级 SVG 概念图解兜底",
    modelPlaceholder: "留空自动选择",
  },
  {
    id: "seedream",
    label: "火山方舟 · Seedream",
    desc: "复用豆包（火山方舟）API Key 或单独填写生图密钥，支持 Seedream 4.0 / 5.0 视觉图解",
    modelPlaceholder: "doubao-seedream-4-0-250828",
  },
  {
    id: "custom",
    label: "自定义生图 API (即梦等)",
    desc: "兼容 OpenAI /v1/images/generations，如自建 jimeng-api 或第三方中转站",
    modelPlaceholder: "jimeng-5.0",
  },
  {
    id: "codex_cli",
    label: "本机 Codex CLI",
    desc: "调用本机已登录的 Codex CLI 生图能力（复用 ChatGPT 套餐额度）",
    modelPlaceholder: "留空使用 Codex 默认模型",
  },
  {
    id: "gemini",
    label: "Google Gemini",
    desc: "原生多模态生图（gemini-2.5-flash-image / Nano Banana），复用 Gemini 密钥",
    modelPlaceholder: "gemini-2.5-flash-image",
  },
  {
    id: "openai",
    label: "OpenAI",
    desc: "gpt-image-1 / dall-e-3，复用 OpenAI 密钥",
    modelPlaceholder: "gpt-image-1",
  },
  {
    id: "siliconflow",
    label: "硅基流动",
    desc: "Kolors / Flux 等开源生图模型，复用硅基流动密钥",
    modelPlaceholder: "Kwai-Kolors/Kolors",
  },
] as const;

export const IMAGE_ASPECT_RATIOS: readonly ImageAspectRatio[] = [
  "1:1",
  "16:9",
  "3:4",
  "4:3",
  "9:16",
] as const;

export interface AiImageProviderStatus {
  id: string;
  name: string;
  defaultModel?: string;
  hasKey: boolean;
  ready: boolean;
  reason?: string;
}

export interface AiImageConfig {
  provider: ImageProviderId;
  model: string;
  aspectRatio: ImageAspectRatio;
  customBaseUrl: string;
  hasCustomKey: boolean;
  hasSeedreamKey?: boolean;
  hasKey?: boolean;
  providers?: AiImageProviderStatus[];
  readyProviders?: Record<string, boolean>;
}

export interface AiImageConfigUpdate {
  provider?: ImageProviderId;
  model?: string;
  aspectRatio?: ImageAspectRatio;
  customBaseUrl?: string;
  customApiKey?: string;
  seedreamApiKey?: string;
  clearCustomKey?: boolean;
  clearSeedreamKey?: boolean;
  clearKey?: boolean;
}

export interface AiImageGenerateReq {
  prompt: string;
  contextText?: string;
  title?: string;
  targetKey?: string;
  provider?: ImageProviderId;
  model?: string;
  aspectRatio?: ImageAspectRatio;
}

export interface AiImageArtifact {
  id: string;
  url: string;
  path?: string;
  mimeType?: string;
  title?: string;
  prompt: string;
  provider?: string;
  model?: string;
  aspectRatio: ImageAspectRatio;
  isSvgFallback?: boolean;
  width?: number;
  height?: number;
  createdAt?: number;
}

// ───────────────────────── 视频讲解契约 ─────────────────────────

export type VideoAspectRatio = "9:16" | "3:4" | "16:9" | "1:1";
export type VideoResolution = "720p" | "1080p";
export type VideoFps = 24 | 30;
export type VideoDurationSec = 30 | 45 | 75;
export type VideoSecondLang = "en" | "ja" | "ko" | "fr";
export type VideoStrategy =
  | "auto"
  | "contrast"
  | "diagram"
  | "magazine"
  | "timeline"
  | "dialogue";

export interface VideoAspectRatioSpec {
  id: VideoAspectRatio;
  label: string;
  hint: string;
}

export const VIDEO_ASPECT_RATIOS: readonly VideoAspectRatioSpec[] = [
  { id: "9:16", label: "9:16 竖屏", hint: "小红书/视频号" },
  { id: "3:4", label: "3:4 竖卡", hint: "小红书图文流" },
  { id: "16:9", label: "16:9 横屏", hint: "大屏/B站/YT" },
  { id: "1:1", label: "1:1 方形", hint: "微信朋友圈/即刻" },
] as const;

export const VIDEO_DURATION_PRESETS: readonly { sec: VideoDurationSec; label: string }[] = [
  { sec: 30, label: "30s 速览" },
  { sec: 45, label: "45s 精讲" },
  { sec: 75, label: "75s 深度" },
] as const;

export const VIDEO_SECOND_LANGS: readonly { id: VideoSecondLang; label: string }[] = [
  { id: "en", label: "English" },
  { id: "ja", label: "日本語" },
  { id: "ko", label: "한국어" },
  { id: "fr", label: "Français" },
] as const;

export const VIDEO_STRATEGIES: readonly { id: VideoStrategy; label: string; desc: string }[] = [
  { id: "auto", label: "每次自由惊喜", desc: "自动匹配最合适结构并避开最近 5 条重复套路" },
  { id: "contrast", label: "对比反转", desc: "常识误区 vs 反直觉真相，强传播钩子" },
  { id: "diagram", label: "动态图解", desc: "SVG 流程演进与结构拆解，直观讲透原理" },
  { id: "magazine", label: "杂志排版", desc: "留白、大字标题与节奏卡点，适合金句书摘" },
  { id: "timeline", label: "时间轴演进", desc: "脉络梳理与关键拐点聚焦，适合人物与案例" },
  { id: "dialogue", label: "对话剧场", desc: "双视角观点碰撞与洞察沉淀，适合听书与书评" },
] as const;

export interface AiVideoConfig {
  modelProvider: string; // "follow_chat" 或 cli-* / providerId
  model: string;
  aspectRatio: VideoAspectRatio;
  durationSec: VideoDurationSec;
  resolution: VideoResolution;
  fps: VideoFps;
  enableTts: boolean;
  showSubtitles: boolean;
  bilingualSubtitles: boolean;
  secondLang: VideoSecondLang;
  ttsVoice?: string;
  strategy: VideoStrategy;
  styleId?: string;
  customStylePrompt?: string;
  bgm?: string;
}

export const DEFAULT_VIDEO_CONFIG: AiVideoConfig = {
  modelProvider: "follow_chat",
  model: "",
  aspectRatio: "9:16",
  durationSec: 45,
  resolution: "720p",
  fps: 24,
  enableTts: true,
  showSubtitles: true,
  bilingualSubtitles: false,
  secondLang: "en",
  ttsVoice: "system",
  strategy: "auto",
  styleId: "auto",
  customStylePrompt: "",
  bgm: "none",
};

export interface VideoGenQuickOptions {
  aspectRatio: VideoAspectRatio;
  durationSec: VideoDurationSec;
  enableTts: boolean;
  showSubtitles: boolean;
  bilingualSubtitles: boolean;
  secondLang: VideoSecondLang;
  strategy: VideoStrategy;
  styleId?: string;
  customStylePrompt?: string;
  bgm?: string;
  promptHint: string;
}

export type VideoJobStatus =
  | "queued"
  | "scripting"
  | "voicing"
  | "rendering"
  | "encoding"
  | "done"
  | "error"
  | "cancelled";

export interface AiVideoSceneInfo {
  id: string;
  title: string;
  narration?: string;
  estSec?: number;
}

export interface AiVideoJob {
  id: string;
  targetKey?: string;
  targetKind?: string;
  targetId?: string;
  status: VideoJobStatus;
  progress: number; // 0..100
  stageLabel?: string;
  strategyUsed?: string;
  styleId?: string;
  styleName?: string;
  customStylePrompt?: string;
  bgm?: string;
  sourceJobId?: string;
  reuseMode?: string;
  archetype?: string;
  title: string;
  sourceTitle?: string;
  aspectRatio: VideoAspectRatio;
  durationSec: number;
  resolution?: VideoResolution;
  videoUrl?: string;
  videoPath?: string;
  posterUrl?: string;
  previewHtmlUrl?: string;
  scenes?: AiVideoSceneInfo[];
  hasAudio?: boolean;
  bilingual?: boolean;
  bilingualSubtitles?: boolean;
  fps?: number;
  warning?: string;
  warnings?: string[];
  error?: string;
  createdAt?: number;
}

export interface AiVideoGenerateReq {
  targetKind: "course" | "odob" | "ebook";
  targetId: string;
  title: string;
  sourceTitle: string;
  author?: string;
  contextText: string;
  prompt?: string;
  aspectRatio?: VideoAspectRatio;
  durationSec?: VideoDurationSec;
  resolution?: VideoResolution;
  fps?: VideoFps;
  enableTts?: boolean;
  showSubtitles?: boolean;
  bilingualSubtitles?: boolean;
  secondLang?: VideoSecondLang;
  strategy?: VideoStrategy;
  styleId?: string;
  customStylePrompt?: string;
  bgm?: string;
  modelProvider?: string;
  model?: string;
}

export const VIDEO_STAGES: readonly { key: VideoJobStatus; label: string }[] = [
  { key: "scripting", label: "创意分镜" },
  { key: "voicing", label: "语音合成" },
  { key: "rendering", label: "舞台渲染" },
  { key: "encoding", label: "硬件编码" },
] as const;

export function formatVideoDuration(sec: number): string {
  const s = Math.max(0, Math.round(sec || 0));
  const m = Math.floor(s / 60);
  const rem = s % 60;
  return `${m}:${rem < 10 ? "0" : ""}${rem}`;
}

export function normalizeImageAspectRatio(raw?: string | null): ImageAspectRatio {
  if (raw === "16:9" || raw === "3:4" || raw === "4:3" || raw === "9:16" || raw === "1:1") {
    return raw;
  }
  return "1:1";
}

export function normalizeVideoAspectRatio(raw?: string | null): VideoAspectRatio {
  if (raw === "9:16" || raw === "3:4" || raw === "16:9" || raw === "1:1") {
    return raw;
  }
  return "9:16";
}

export function strategyLabelOf(id?: string): string {
  if (!id) return "自由创意";
  const found = VIDEO_STRATEGIES.find((s) => s.id === id);
  return found ? found.label : id;
}

export function serializeImageArtifactBlock(art: AiImageArtifact): string {
  return `\`\`\`sip-image\n${JSON.stringify(art)}\n\`\`\``;
}

export function parseImageArtifactBlock(raw: string): AiImageArtifact | null {
  try {
    const parsed = JSON.parse(raw.trim()) as Partial<AiImageArtifact>;
    if (!parsed || typeof parsed !== "object" || !parsed.url) return null;
    return {
      id: String(parsed.id || `img-${Date.now()}`),
      url: String(parsed.url),
      path: typeof parsed.path === "string" ? parsed.path : undefined,
      mimeType: typeof parsed.mimeType === "string" ? parsed.mimeType : undefined,
      title: typeof parsed.title === "string" ? parsed.title : undefined,
      prompt: String(parsed.prompt || ""),
      provider: typeof parsed.provider === "string" ? parsed.provider : undefined,
      model: typeof parsed.model === "string" ? parsed.model : undefined,
      aspectRatio: normalizeImageAspectRatio(parsed.aspectRatio),
      isSvgFallback: Boolean(parsed.isSvgFallback),
      width: typeof parsed.width === "number" ? parsed.width : undefined,
      height: typeof parsed.height === "number" ? parsed.height : undefined,
      createdAt: typeof parsed.createdAt === "number" ? parsed.createdAt : undefined,
    };
  } catch {
    return null;
  }
}

export function serializeVideoArtifactBlock(job: AiVideoJob): string {
  return `\`\`\`sip-video\n${JSON.stringify(job)}\n\`\`\``;
}

export function parseVideoArtifactBlock(raw: string): AiVideoJob | null {
  try {
    const parsed = JSON.parse(raw.trim()) as Partial<AiVideoJob>;
    if (!parsed || typeof parsed !== "object" || !parsed.id) return null;
    return {
      id: String(parsed.id),
      status: (parsed.status as VideoJobStatus) || "done",
      progress: typeof parsed.progress === "number" ? parsed.progress : 100,
      stageLabel: typeof parsed.stageLabel === "string" ? parsed.stageLabel : undefined,
      strategyUsed: typeof parsed.strategyUsed === "string" ? parsed.strategyUsed : undefined,
      title: String(parsed.title || "AI 讲解视频"),
      aspectRatio: normalizeVideoAspectRatio(parsed.aspectRatio),
      durationSec: typeof parsed.durationSec === "number" ? parsed.durationSec : 45,
      videoUrl: typeof parsed.videoUrl === "string" ? parsed.videoUrl : undefined,
      videoPath: typeof parsed.videoPath === "string" ? parsed.videoPath : undefined,
      posterUrl: typeof parsed.posterUrl === "string" ? parsed.posterUrl : undefined,
      previewHtmlUrl: typeof parsed.previewHtmlUrl === "string" ? parsed.previewHtmlUrl : undefined,
      hasAudio: typeof parsed.hasAudio === "boolean" ? parsed.hasAudio : true,
      bilingual: Boolean(parsed.bilingual),
      fps: typeof parsed.fps === "number" ? parsed.fps : 24,
      warning: typeof parsed.warning === "string" ? parsed.warning : undefined,
      error: typeof parsed.error === "string" ? parsed.error : undefined,
      createdAt: typeof parsed.createdAt === "number" ? parsed.createdAt : undefined,
    };
  } catch {
    return null;
  }
}

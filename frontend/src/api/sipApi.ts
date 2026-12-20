/**
 * 细品得到 · Sip 特性扩展 API 客户端（活动与作品中心 / 本地体检 Doctor / AI 视频 v2 / 多端云同步）。
 * 沿用 client.ts 的 resolveBase / apiUrl / ApiError 风格，并在 `?mock=1` 下提供内存 mock 优雅降级。
 */

import {
  ApiError,
  apiUrl,
  getBase,
  isMock,
  resolveBase,
  type ApiErrorCode,
} from "./client";
import type {
  AiVideoJob,
  VideoAspectRatio,
} from "../components/companion/mediaGenTypes";

// ───────────────────────── 伴读原文溯源 ─────────────────────────

export interface ChatSourceRef {
  id: string;
  blockIndex: number;
  quote: string;
  label: string;
}

// ───────────────────────── 活动与作品中心 ─────────────────────────

export type ActivityArtifactKind = "image" | "video" | string;

export interface ActivityArtifact {
  id: string;
  kind: ActivityArtifactKind;
  title: string;
  targetKey?: string;
  productEnid?: string;
  lessonKind?: string;
  lessonEnid?: string;
  url: string;
  thumbUrl?: string;
  durationSec?: number;
  sizeBytes?: number;
  aspectRatio?: string;
  createdAt: number;
}

export type ActivityTaskStatus =
  | "queued"
  | "running"
  | "done"
  | "paused"
  | "error"
  | "cancelled"
  | string;

export interface ActivityTask {
  id: string;
  kind: string;
  title: string;
  status: ActivityTaskStatus;
  progress?: number;
  summary?: string;
  targetKey?: string;
  productEnid?: string;
  lessonKind?: string;
  lessonEnid?: string;
  assetUrl?: string;
  sizeBytes?: number;
  errorMsg?: string;
  error?: string;
  /** 是否来自实时内存任务（未落盘到 activity_history） */
  live?: boolean;
  createdAt: number;
  updatedAt: number;
}

export interface ActivitySnapshot {
  artifacts: ActivityArtifact[];
  tasks: ActivityTask[];
}

export interface ActivityDeleteResp {
  deleted: boolean;
  id?: string;
}

export interface ActivityClearResp {
  cleared: number;
}

// ───────────────────────── 本地体检 Doctor ─────────────────────────

export type DiagnosticStatus = "ok" | "warn" | "error";

export interface DiagnosticCheck {
  id: string;
  category: string;
  name: string;
  status: DiagnosticStatus;
  summary: string;
  detail?: string;
}

export interface DiagnosticsReport {
  generatedAt: number;
  os: string;
  arch: string;
  version?: string;
  checks: DiagnosticCheck[];
  markdown: string;
}

// ───────────────────────── AI 讲解视频 v2 ─────────────────────────

export type VideoBgmId = "none" | "warm_pad" | "paper_pulse" | "calm_piano" | "ambient_air" | string;

export interface VideoStylePreset {
  id: string;
  name: string;
  label?: string;
  tagline?: string;
  description?: string;
  prompt?: string;
  defaultPrompt?: string;
  category?: string;
  palette?: string[];
}

export interface VideoBgmPreset {
  id: VideoBgmId;
  name: string;
  label?: string;
  description?: string;
}

export interface VideoStylesResp {
  styles: VideoStylePreset[];
  bgms: VideoBgmPreset[];
}

export type VideoReuseMode = "restyle" | "reshoot" | "reframe";

export interface VideoReuseReq {
  sourceJobId: string;
  mode: VideoReuseMode;
  styleId?: string;
  customStylePrompt?: string;
  sceneIndex?: number;
  instruction?: string;
  aspectRatio?: VideoAspectRatio;
  bgm?: VideoBgmId;
}

// ───────────────────────── 多端云同步 ─────────────────────────

export type SyncMode = "off" | "local_folder" | "webdav";

export type SyncDomainKey =
  | "highlights"
  | "actions"
  | "reviews"
  | "topics"
  | "models"
  | "ai_threads"
  | "memory";

export type SyncDomains = Record<SyncDomainKey, boolean>;

export const DEFAULT_SYNC_DOMAINS: SyncDomains = {
  highlights: true,
  actions: true,
  reviews: true,
  topics: true,
  models: true,
  ai_threads: true,
  memory: true,
};

export interface SyncConfig {
  enabled: boolean;
  mode: SyncMode;
  localFolder: string;
  webdavUrl: string;
  webdavUser: string;
  hasPassword: boolean;
  autoSync?: boolean;
  intervalMinutes?: number;
  domains: SyncDomains;
}

export interface SyncConfigUpdate {
  enabled?: boolean;
  mode?: SyncMode;
  localFolder?: string;
  webdavUrl?: string;
  webdavUser?: string;
  webdavPassword?: string;
  clearPassword?: boolean;
  autoSync?: boolean;
  intervalMinutes?: number;
  domains?: Partial<SyncDomains>;
}

export interface SyncTestResult {
  ok: boolean;
  message?: string;
  latencyMs?: number;
  detail?: string;
}

export interface SyncDomainSummary {
  domain?: string;
  pulled: number;
  pushed: number;
  skipped: number;
  errors?: string[];
}

export interface SyncRunResult {
  syncedAt: number;
  status?: string;
  domains?: Record<string, SyncDomainSummary>;
  pulled?: number;
  pushed?: number;
  skipped?: number;
  errors?: string[];
  message?: string;
}

export interface SyncStatus {
  enabled: boolean;
  mode: SyncMode;
  lastSyncAt?: number;
  lastStatus?: "idle" | "ok" | "error" | "running" | string;
  lastError?: string;
  running: boolean;
}

// ───────────────────────── Mock 固件与导出 ─────────────────────────

export const MOCK_VIDEO_STYLES: VideoStylePreset[] = [
  { id: "paper_editorial", name: "纸面精编", tagline: "轻纸留白 · 出版排版", description: "温和纸感、衬线标题与克制色块，适合书摘与深度讲稿" },
  { id: "vox_dossier", name: "调查图解", tagline: "数据脉络 · 叙事拆解", description: "强逻辑箭头、对比卡片与高亮标尺，适合剖析复杂机制" },
  { id: "ink_scroll", name: "水墨长卷", tagline: "留白意境 · 东方气韵", description: "淡墨晕染与朱印点缀，适合人文、历史与古典通识" },
  { id: "clay_stage", name: "黏土片场", tagline: "微缩手作 · 温润立体", description: "柔和漫反射与黏土质感模型，适合概念科普与比喻" },
  { id: "cutaway", name: "透明剖面", tagline: "精密分层 · 透视原理", description: "等轴测剖面与结构标注，适合工程、产品与商业模式" },
  { id: "felt_stopmotion", name: "毛毡定格", tagline: "织物肌理 · 温暖叙事", description: "手工毛毡拼贴感与舒缓节奏，适合心理学与人物故事" },
  { id: "hand_drawn", name: "逐格手绘", tagline: "钢笔速写 · 思维推演", description: "手绘线条逐步浮现，像在白板旁听老师拆题" },
  { id: "micro_mechanism", name: "微缩机关", tagline: "齿轮联动 · 因果演示", description: "精密机械联动隐喻系统反馈回路" },
  { id: "shadow_puppet", name: "彩绘皮影", tagline: "剪影层次 · 戏剧张力", description: "多层剪影与光影投射，适合寓言与冲突叙事" },
  { id: "sand_backlight", name: "背光沙画", tagline: "暖光流动 · 情绪渐进", description: "暖金背光与柔和过渡，适合哲思与传记金句" },
  { id: "studio_light", name: "棚拍光影", tagline: "高反差 · 焦点聚焦", description: "柔和聚光灯突出核心论点与数字指标" },
  { id: "pixel_roam", name: "像素漫游", tagline: "复古像素 · 趣味演进", description: "轻量化像素关卡图解，适合方法论与进阶路线" },
];

export const MOCK_VIDEO_BGMS: VideoBgmPreset[] = [
  { id: "none", name: "无背景音", description: "仅保留清晰人声" },
  { id: "warm_pad", name: "暖调氛围", description: "柔和低频铺底，自动人声闪避" },
  { id: "paper_pulse", name: "纸面轻律", description: "轻快克制节拍，适合知识拆解" },
  { id: "calm_piano", name: "静谧钢琴", description: "舒缓钢琴和弦，适合金句与书评" },
  { id: "ambient_air", name: "空气白噪", description: "极轻环境音场，不干扰口播" },
];

export function createMockActivitySnapshot(): ActivitySnapshot {
  const now = Math.floor(Date.now() / 1000);
  return {
    artifacts: [
      {
        id: "art-vid-demo-1",
        kind: "video",
        title: "认知升级：为什么二阶思维更稀缺（45s 精讲）",
        targetKey: "course:demo-lesson-1",
        productEnid: "demo-course-1",
        lessonKind: "course",
        lessonEnid: "demo-lesson-1",
        url: "/api/ai/video/art-vid-demo-1/file",
        thumbUrl: "",
        durationSec: 45,
        sizeBytes: 3_420_160,
        aspectRatio: "9:16",
        createdAt: now - 1800,
      },
      {
        id: "art-img-demo-1",
        kind: "image",
        title: "决策树与护城河结构图解",
        targetKey: "course:demo-lesson-2",
        productEnid: "demo-course-1",
        lessonKind: "course",
        lessonEnid: "demo-lesson-2",
        url: "data:image/svg+xml;utf8," + encodeURIComponent(
          '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 200"><rect width="320" height="200" fill="#F6F7F9"/><rect x="24" y="28" width="272" height="144" rx="10" fill="#FFFFFF" stroke="#D8DEE8"/><text x="160" y="106" text-anchor="middle" font-size="14" fill="#14161A">决策树与护城河结构图解</text></svg>',
        ),
        sizeBytes: 42_100,
        aspectRatio: "16:9",
        createdAt: now - 7200,
      },
    ],
    tasks: [
      {
        id: "task-prefetch-1",
        kind: "course_prefetch",
        title: "离线建库 · 商业洞察力 30 讲",
        status: "running",
        progress: 64,
        summary: "已缓存 19 / 30 讲",
        productEnid: "demo-course-1",
        live: true,
        createdAt: now - 120,
        updatedAt: now - 2,
      },
      {
        id: "task-video-1",
        kind: "ai_video",
        title: "AI 讲解视频 · 认知升级：二阶思维",
        status: "done",
        progress: 100,
        summary: "已完成 · 9:16 · 45s",
        targetKey: "course:demo-lesson-1",
        productEnid: "demo-course-1",
        lessonKind: "course",
        lessonEnid: "demo-lesson-1",
        createdAt: now - 1900,
        updatedAt: now - 1800,
      },
      {
        id: "task-sync-1",
        kind: "sync",
        title: "云盘双向同步",
        status: "error",
        summary: "目标文件夹不可写",
        errorMsg: "请检查云盘目录权限或重新选择目录",
        createdAt: now - 3600,
        updatedAt: now - 3590,
      },
    ],
  };
}

export function createMockDiagnosticsReport(): DiagnosticsReport {
  const now = Math.floor(Date.now() / 1000);
  const checks: DiagnosticCheck[] = [
    { id: "db", category: "数据库", name: "SQLite 本地库", status: "ok", summary: "读写正常 · 14.2 MB", detail: "articles=218 · highlights=64 · reviews=18" },
    { id: "auth", category: "登录态", name: "得到账号会话", status: "ok", summary: "已登录（凭据已脱敏）" },
    { id: "ai", category: "AI 服务", name: "对话与伴读模型", status: "ok", summary: "已配置默认服务商（Key 已脱敏）" },
    { id: "embedding", category: "向量检索", name: "混合语义索引", status: "warn", summary: "未启用语义向量，当前仅使用全文 FTS 检索" },
    { id: "mcp", category: "MCP 服务", name: "本地知识库 MCP", status: "ok", summary: "就绪（仅监听 127.0.0.1）" },
    { id: "video", category: "视频环境", name: "FFmpeg / Chrome / 本地 TTS", status: "warn", summary: "FFmpeg 可用，未检测到 Chrome 无头浏览器", detail: "将自动使用降级预览模式" },
    { id: "sync", category: "云同步", name: "多端同步配置", status: "ok", summary: "未开启（本地单机模式）" },
  ];
  const markdown = [
    "# 细品得到 · 本地体检报告（已脱敏）",
    "",
    `- 生成时间：${new Date(now * 1000).toISOString()}`,
    "- 运行环境：darwin / arm64",
    "",
    ...checks.map((c) => `- [${c.status.toUpperCase()}] **${c.category} · ${c.name}**：${c.summary}${c.detail ? `（${c.detail}）` : ""}`),
  ].join("\n");

  return {
    generatedAt: now,
    os: "darwin",
    arch: "arm64",
    checks,
    markdown,
  };
}

export function createMockSyncConfig(): SyncConfig {
  return {
    enabled: false,
    mode: "off",
    localFolder: "",
    webdavUrl: "",
    webdavUser: "",
    hasPassword: false,
    autoSync: false,
    intervalMinutes: 15,
    domains: { ...DEFAULT_SYNC_DOMAINS },
  };
}

export function createMockSyncStatus(): SyncStatus {
  return {
    enabled: false,
    mode: "off",
    lastSyncAt: 0,
    lastStatus: "idle",
    lastError: "",
    running: false,
  };
}

// 内存 mock 状态（仅 `?mock=1` 时使用）
let mockActivityState: ActivitySnapshot | null = null;
let mockSyncConfigState: SyncConfig | null = null;
let mockSyncStatusState: SyncStatus | null = null;

function ensureMockActivity(): ActivitySnapshot {
  if (!mockActivityState) mockActivityState = createMockActivitySnapshot();
  return mockActivityState;
}

function ensureMockSyncConfig(): SyncConfig {
  if (!mockSyncConfigState) mockSyncConfigState = createMockSyncConfig();
  return mockSyncConfigState;
}

function ensureMockSyncStatus(): SyncStatus {
  if (!mockSyncStatusState) mockSyncStatusState = createMockSyncStatus();
  return mockSyncStatusState;
}

// ───────────────────────── HTTP 请求封装 ─────────────────────────

type Method = "GET" | "POST" | "PUT" | "DELETE";

async function sipRequest<T>(method: Method, path: string, body?: unknown): Promise<T> {
  await resolveBase();
  const base = getBase();
  let res: Response;
  try {
    res = await fetch(base + path, {
      method,
      headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new ApiError("network", "无法连接本地服务");
  }

  let json: unknown = null;
  try {
    json = await res.json();
  } catch {
    throw new ApiError("internal", `服务返回异常（HTTP ${res.status}）`, res.status);
  }

  if (json && typeof json === "object" && "ok" in json) {
    const env = json as { ok?: boolean; data?: T; error?: { code?: ApiErrorCode; message?: string } };
    if (env.ok === true) {
      return env.data as T;
    }
    const err = env.error ?? {};
    throw new ApiError(
      err.code || "internal",
      err.message || `请求失败（HTTP ${res.status}）`,
      res.status,
    );
  }

  if (!res.ok) {
    throw new ApiError("internal", `请求失败（HTTP ${res.status}）`, res.status);
  }
  return json as T;
}

// ───────────────────────── API 客户端 ─────────────────────────

export const sipApi = {
  apiUrl,

  // 活动与作品中心
  async getActivity(): Promise<ActivitySnapshot> {
    if (isMock) {
      const s = ensureMockActivity();
      return { artifacts: [...s.artifacts], tasks: [...s.tasks] };
    }
    const res = await sipRequest<Partial<ActivitySnapshot>>("GET", "/api/activity");
    return {
      artifacts: Array.isArray(res?.artifacts) ? res.artifacts : [],
      tasks: Array.isArray(res?.tasks) ? res.tasks : [],
    };
  },

  async deleteActivityTask(id: string): Promise<ActivityDeleteResp> {
    if (isMock) {
      const s = ensureMockActivity();
      const before = s.tasks.length;
      s.tasks = s.tasks.filter((t) => t.id !== id);
      return { deleted: s.tasks.length < before, id };
    }
    return sipRequest<ActivityDeleteResp>("DELETE", `/api/activity/${encodeURIComponent(id)}`);
  },

  async clearActivityTasks(): Promise<ActivityClearResp> {
    if (isMock) {
      const s = ensureMockActivity();
      const terminal = new Set(["done", "error", "cancelled"]);
      const kept = s.tasks.filter((t) => t.live || !terminal.has(t.status));
      const cleared = s.tasks.length - kept.length;
      s.tasks = kept;
      return { cleared };
    }
    return sipRequest<ActivityClearResp>("POST", "/api/activity/clear", {});
  },

  // 本地体检 Doctor
  async getDiagnostics(): Promise<DiagnosticsReport> {
    if (isMock) {
      return createMockDiagnosticsReport();
    }
    const res = await sipRequest<Partial<DiagnosticsReport>>("GET", "/api/diagnostics");
    return {
      generatedAt: res?.generatedAt ?? Math.floor(Date.now() / 1000),
      os: res?.os ?? "",
      arch: res?.arch ?? "",
      version: res?.version,
      checks: Array.isArray(res?.checks) ? res.checks : [],
      markdown: res?.markdown ?? "",
    };
  },

  // AI 讲解视频 v2
  async getVideoStyles(): Promise<VideoStylesResp> {
    if (isMock) {
      return {
        styles: [...MOCK_VIDEO_STYLES],
        bgms: [...MOCK_VIDEO_BGMS],
      };
    }
    const res = await sipRequest<Partial<VideoStylesResp>>("GET", "/api/ai/video/styles");
    return {
      styles: Array.isArray(res?.styles) ? res.styles : [],
      bgms: Array.isArray(res?.bgms) ? res.bgms : [],
    };
  },

  /** getVideoStyles 的简洁别名 */
  videoStyles(): Promise<VideoStylesResp> {
    return sipApi.getVideoStyles();
  },

  async reuseVideoJob(req: VideoReuseReq): Promise<AiVideoJob> {
    if (isMock) {
      return {
        id: `vid-reuse-${Date.now()}`,
        status: "rendering",
        progress: 25,
        stageLabel: req.mode === "restyle" ? "换风格重绘" : req.mode === "reshoot" ? "单镜重拍" : "画幅重构",
        strategyUsed: req.styleId || "paper_editorial",
        title: "复用渲染任务",
        aspectRatio: req.aspectRatio || "9:16",
        durationSec: 45,
        createdAt: Math.floor(Date.now() / 1000),
      };
    }
    return sipRequest<AiVideoJob>("POST", "/api/ai/video/reuse", req);
  },

  /** reuseVideoJob 的简洁别名 */
  reuseVideo(req: VideoReuseReq): Promise<AiVideoJob> {
    return sipApi.reuseVideoJob(req);
  },

  // 多端云同步
  async getSyncConfig(): Promise<SyncConfig> {
    if (isMock) {
      const cfg = ensureMockSyncConfig();
      return { ...cfg, domains: { ...cfg.domains } };
    }
    const res = await sipRequest<Partial<SyncConfig>>("GET", "/api/sync/config");
    return {
      enabled: Boolean(res?.enabled),
      mode: (res?.mode as SyncMode) || "off",
      localFolder: res?.localFolder || "",
      webdavUrl: res?.webdavUrl || "",
      webdavUser: res?.webdavUser || "",
      hasPassword: Boolean(res?.hasPassword),
      autoSync: res?.autoSync,
      intervalMinutes: res?.intervalMinutes,
      domains: { ...DEFAULT_SYNC_DOMAINS, ...(res?.domains ?? {}) },
    };
  },

  async saveSyncConfig(patch: SyncConfigUpdate): Promise<SyncConfig> {
    if (isMock) {
      const cur = ensureMockSyncConfig();
      const next: SyncConfig = {
        ...cur,
        enabled: patch.enabled ?? cur.enabled,
        mode: patch.mode ?? cur.mode,
        localFolder: patch.localFolder ?? cur.localFolder,
        webdavUrl: patch.webdavUrl ?? cur.webdavUrl,
        webdavUser: patch.webdavUser ?? cur.webdavUser,
        hasPassword: patch.clearPassword
          ? false
          : patch.webdavPassword
            ? true
            : cur.hasPassword,
        autoSync: patch.autoSync ?? cur.autoSync,
        intervalMinutes: patch.intervalMinutes ?? cur.intervalMinutes,
        domains: { ...cur.domains, ...(patch.domains ?? {}) },
      };
      mockSyncConfigState = next;
      const st = ensureMockSyncStatus();
      st.enabled = next.enabled;
      st.mode = next.mode;
      return { ...next, domains: { ...next.domains } };
    }
    const res = await sipRequest<Partial<SyncConfig>>("PUT", "/api/sync/config", patch);
    return {
      enabled: Boolean(res?.enabled),
      mode: (res?.mode as SyncMode) || "off",
      localFolder: res?.localFolder || "",
      webdavUrl: res?.webdavUrl || "",
      webdavUser: res?.webdavUser || "",
      hasPassword: Boolean(res?.hasPassword),
      autoSync: res?.autoSync,
      intervalMinutes: res?.intervalMinutes,
      domains: { ...DEFAULT_SYNC_DOMAINS, ...(res?.domains ?? {}) },
    };
  },

  async testSync(override?: SyncConfigUpdate): Promise<SyncTestResult> {
    if (isMock) {
      const cfg = ensureMockSyncConfig();
      const mode = override?.mode ?? cfg.mode;
      if (mode === "off") {
        return { ok: false, message: "请先选择同步模式（本机云盘文件夹或 WebDAV）" };
      }
      if (mode === "local_folder" && !(override?.localFolder ?? cfg.localFolder).trim()) {
        return { ok: false, message: "请先填写云盘同步文件夹路径" };
      }
      if (mode === "webdav" && !(override?.webdavUrl ?? cfg.webdavUrl).trim()) {
        return { ok: false, message: "请先填写 WebDAV 服务地址" };
      }
      return { ok: true, message: "连通性测试通过（Mock 模式）", latencyMs: 42 };
    }
    return sipRequest<SyncTestResult>("POST", "/api/sync/test", override ?? {});
  },

  async runSync(): Promise<SyncRunResult> {
    if (isMock) {
      const now = Math.floor(Date.now() / 1000);
      const st = ensureMockSyncStatus();
      st.lastSyncAt = now;
      st.lastStatus = "ok";
      st.lastError = "";
      st.running = false;
      return {
        syncedAt: now,
        status: "ok",
        pulled: 2,
        pushed: 3,
        skipped: 5,
        errors: [],
        domains: {
          highlights: { pulled: 1, pushed: 2, skipped: 0 },
          actions: { pulled: 1, pushed: 1, skipped: 0 },
          reviews: { pulled: 0, pushed: 0, skipped: 1 },
          topics: { pulled: 0, pushed: 0, skipped: 1 },
          models: { pulled: 0, pushed: 0, skipped: 1 },
          ai_threads: { pulled: 0, pushed: 0, skipped: 1 },
          memory: { pulled: 0, pushed: 0, skipped: 1 },
        },
      };
    }
    return sipRequest<SyncRunResult>("POST", "/api/sync/run", {});
  },

  async getSyncStatus(): Promise<SyncStatus> {
    if (isMock) {
      return { ...ensureMockSyncStatus() };
    }
    const res = await sipRequest<Partial<SyncStatus>>("GET", "/api/sync/status");
    return {
      enabled: Boolean(res?.enabled),
      mode: (res?.mode as SyncMode) || "off",
      lastSyncAt: res?.lastSyncAt,
      lastStatus: res?.lastStatus,
      lastError: res?.lastError,
      running: Boolean(res?.running),
    };
  },
};

export type SipApi = typeof sipApi;

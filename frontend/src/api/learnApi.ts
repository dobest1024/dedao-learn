/**
 * 细品得到 · AI 时代深度学习升级 API（CONTRACT §4 新增端点的独立客户端）。
 *
 * 本文件由新前端组件阶段独立新建，不修改 `client.ts`：
 * - 复用 `client.ts` 的 `resolveBase` / `getBase` / `ApiError` 与统一 JSON 包约定；
 * - 新组件默认使用这里的 `learnApi`，也都支持通过 props 注入自定义实现（单测 / mock / 接入阶段替换）。
 * 接入阶段可直接把本文件的类型与方法并入 `client.ts` 的 `api` 对象。
 */
import type { ActionItem, LessonKind, ReviewCard } from "./client";
import { ApiError, getBase, resolveBase, type ApiErrorCode } from "./client";

// ───────────────────────── 通用 ─────────────────────────

export interface ChatTurn {
  role: "user" | "assistant" | string;
  content: string;
}

/** 专题对话 / 问书房首帧推送的引用（与 `/api/brain/ask` citations 同结构） */
export interface LearnCitation {
  index?: number;
  kind?: "highlight" | "article" | "elite" | "ebook" | string;
  id?: string;
  productEnid: string;
  productTitle: string;
  lessonKind?: LessonKind | "ebook" | string;
  lessonEnid: string;
  lessonTitle: string;
  author?: string;
  blockIndex?: number;
  snippet: string;
  score?: number;
}

// ───────────────────────── AI 对话持久化 ─────────────────────────

export interface AiThreadMessage extends ChatTurn {
  citations?: LearnCitation[];
  createdAt?: number;
}

export interface AiThread {
  id: string;
  kind: string;
  targetKey: string;
  title: string;
  messages: AiThreadMessage[];
  citations: LearnCitation[];
  productEnids: string[];
  createdAt: number;
  updatedAt: number;
}

// ───────────────────────── 专题研究本 ─────────────────────────

export type TopicSourceKind = "course" | "lesson" | "odob" | "ebook" | "ebook_chapter" | "highlight" | "note" | string;

export interface StudyTopic {
  id: string;
  title: string;
  description: string;
  livingDoc: string;
  sourceCount?: number;
  threadCount?: number;
  createdAt: number;
  updatedAt: number;
}

export interface TopicSource {
  id: string;
  topicId: string;
  sourceKind: TopicSourceKind;
  productEnid: string;
  lessonKind: string;
  lessonEnid: string;
  title: string;
  author: string;
  snippet: string;
  addedAt: number;
}

export type NewTopicSource = Omit<TopicSource, "id" | "topicId" | "addedAt">;

export interface StudyTopicDetail extends StudyTopic {
  sources: TopicSource[];
  threads: AiThread[];
}

export interface TopicAskReq {
  question: string;
  history?: ChatTurn[];
  threadId?: string;
  /** 强制新建对话（不传 threadId 时后端默认续用最近一次专题对话） */
  newThread?: boolean;
  providerId?: string;
  model?: string;
}

export interface TopicSynthesizeResp {
  topic: StudyTopic;
  livingDoc: string;
  isFallback?: boolean;
  modelLabel?: string;
  citations?: LearnCitation[];
}

export interface TopicAskHandlers {
  onCitations?: (citations: LearnCitation[], sourceCount?: number) => void;
  onDelta: (delta: string, full: string) => void;
  onThreadId?: (threadId: string) => void;
}

// ───────────────────────── 思维模型库 ─────────────────────────

export interface MentalModel {
  id: string;
  name: string;
  category: string;
  summary: string;
  boundaries: string;
  pitfalls: string;
  myCases: string;
  sourceProductEnid: string;
  sourceProductTitle: string;
  sourceLessonKind: string;
  sourceLessonEnid: string;
  sourceLessonTitle: string;
  author: string;
  useCount: number;
  createdAt: number;
  updatedAt: number;
}

export type MentalModelInput = Partial<Omit<MentalModel, "id" | "useCount" | "createdAt" | "updatedAt">> & {
  name: string;
};

export interface ExtractModelsReq {
  sourceType: "lesson" | "ebook" | "highlights";
  lessonKind?: string;
  lessonEnid?: string;
  productEnid?: string;
  contextText?: string;
  title?: string;
  sourceTitle?: string;
  author?: string;
  providerId?: string;
  model?: string;
}

export interface ExtractModelsResp {
  candidates: MentalModelInput[];
  isFallback?: boolean;
}

export interface DiagnoseReq {
  dilemma: string;
  modelIds?: string[];
  providerId?: string;
  model?: string;
  saveThread?: boolean;
}

/** 诊断首帧推送的模型摘要 */
export interface DiagnoseModelRef {
  id: string;
  name: string;
  category?: string;
  summary?: string;
  boundaries?: string;
  pitfalls?: string;
  myCases?: string;
  source?: string;
}

export interface DiagnoseHandlers {
  onModels?: (models: DiagnoseModelRef[]) => void;
  onDelta: (delta: string, full: string) => void;
  onThreadId?: (threadId: string) => void;
}

// ───────────────────────── 今日学习台 ─────────────────────────

export interface ResumeLesson {
  productEnid: string;
  productTitle: string;
  productKind?: string;
  cover?: string;
  lessonKind: LessonKind | string;
  lessonEnid: string;
  lessonTitle: string;
  progress?: number;
  listenPosition?: number;
  reason?: "next" | "continue" | string;
}

export interface TodayFocus {
  dueReviewCount: number;
  dueCardsPreview: ReviewCard[];
  openActionsTop: ActionItem[];
  resumeLesson: ResumeLesson | null;
  streakDays: number;
  todaySeconds: number;
  mentalModelCount: number;
  topicCount: number;
}

// ───────────────────────── 混合语义向量检索 ─────────────────────────

export type EmbeddingProviderId = "ollama" | "siliconflow" | "openai" | "custom";

export interface EmbeddingProviderInfo {
  id: string;
  name: string;
  defaultBaseUrl: string;
  defaultModel: string;
  suggestedModels: string[];
  needsKey: boolean;
  isLocal: boolean;
}

export interface EmbeddingConfig {
  enabled: boolean;
  providerId: EmbeddingProviderId | string;
  baseUrl: string;
  model: string;
  hasKey: boolean;
  providers?: EmbeddingProviderInfo[];
}

export interface EmbeddingConfigUpdate {
  enabled?: boolean;
  providerId?: string;
  baseUrl?: string;
  model?: string;
  /** 只写不读 */
  apiKey?: string;
  clearKey?: boolean;
}

export interface EmbeddingStatus {
  enabled: boolean;
  running: boolean;
  indexedCount: number;
  totalDocs: number;
  model: string;
  providerId?: string;
  lastError?: string;
}

// ───────────────────────── 书房批量低速建库 ─────────────────────────

export type BatchItemStatus = "queued" | "running" | "done" | "skipped" | "paused" | "error" | string;

export interface BatchPrefetchItem {
  enid: string;
  title?: string;
  kind?: string;
  status: BatchItemStatus;
  cachedLessons?: number;
  totalLessons?: number;
  error?: string;
}

export interface BatchPrefetchStatus {
  status: "idle" | "running" | "done" | "paused" | string;
  currentEnid?: string;
  items: BatchPrefetchItem[];
  doneProducts?: number;
  totalProducts?: number;
  cachedLessons?: number;
  totalLessons?: number;
  error?: string;
}

// ───────────────────────── 传输层 ─────────────────────────

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
const enc = encodeURIComponent;

function qs(params: Record<string, unknown>): string {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v === undefined || v === null || v === "") continue;
    sp.set(k, String(v));
  }
  const s = sp.toString();
  return s ? "?" + s : "";
}

async function request<T>(method: Method, path: string, body?: unknown): Promise<T> {
  await resolveBase();
  let res: Response;
  try {
    res = await fetch(getBase() + path, {
      method,
      headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new ApiError("network", "无法连接本地服务");
  }
  let json: any = null;
  try {
    json = await res.json();
  } catch {
    throw new ApiError("internal", `服务返回异常（HTTP ${res.status}）`, res.status);
  }
  if (!json || json.ok !== true) {
    const err = json?.error || {};
    throw new ApiError(err.code || "internal", err.message || `请求失败（HTTP ${res.status}）`, res.status);
  }
  return json.data as T;
}

/** 通用 SSE 事件 */
export interface LearnSSEEvent {
  delta?: string;
  done?: boolean;
  error?: string;
  citations?: LearnCitation[];
  models?: DiagnoseModelRef[];
  threadId?: string;
  sourceCount?: number;
  isFallback?: boolean;
  [k: string]: unknown;
}

/** 解析一段 SSE 文本流（导出以便单测）：返回完整事件与剩余缓冲 */
export function parseSSEChunk(buffer: string): { events: LearnSSEEvent[]; rest: string } {
  const events: LearnSSEEvent[] = [];
  let buf = buffer;
  let idx: number;
  while ((idx = buf.indexOf("\n")) >= 0) {
    const line = buf.slice(0, idx).replace(/\r$/, "");
    buf = buf.slice(idx + 1);
    if (!line.startsWith("data:")) continue;
    const payload = line.slice(5).trim();
    if (!payload || payload === "[DONE]") continue;
    try {
      const ev = JSON.parse(payload);
      if (ev && typeof ev === "object") events.push(ev as LearnSSEEvent);
    } catch {
      /* 忽略半包或非 JSON 行 */
    }
  }
  return { events, rest: buf };
}

/** POST 一个 SSE 流并把每帧事件交给 onEvent；返回拼接的完整正文 */
export async function streamLearnSSE(
  path: string,
  body: unknown,
  onEvent: (ev: LearnSSEEvent, full: string) => void,
  signal?: AbortSignal,
): Promise<string> {
  await resolveBase();
  let res: Response;
  try {
    res = await fetch(getBase() + path, {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
      body: JSON.stringify(body ?? {}),
      signal,
    });
  } catch (e) {
    if ((e as Error).name === "AbortError") throw e;
    throw new ApiError("network", "无法连接本地服务");
  }
  const ctype = res.headers.get("content-type") || "";
  if (!res.ok || ctype.includes("application/json")) {
    let msg = `请求失败（HTTP ${res.status}）`;
    let code: ApiErrorCode = "internal";
    try {
      const j = await res.json();
      msg = j?.error?.message || msg;
      code = j?.error?.code || code;
    } catch {
      /* ignore */
    }
    throw new ApiError(code, msg, res.status);
  }
  if (!res.body) return "";
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buf = "";
  let full = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buf += decoder.decode(value, { stream: true });
    const parsed = parseSSEChunk(buf);
    buf = parsed.rest;
    for (const ev of parsed.events) {
      if (ev.error) throw new ApiError("upstream", String(ev.error));
      if (typeof ev.delta === "string" && ev.delta) full += ev.delta;
      onEvent(ev, full);
      if (ev.done) return full;
    }
  }
  return full;
}

// ───────────────────────── API ─────────────────────────

export const learnApi = {
  // AI 对话持久化
  aiThreads: (q: { kind?: string; targetKey?: string; limit?: number } = {}) =>
    request<{ threads: AiThread[] }>("GET", `/api/ai/threads${qs(q)}`),
  aiThread: (id: string) => request<AiThread>("GET", `/api/ai/threads/${enc(id)}`),
  saveAiThread: (body: Partial<AiThread>) => request<AiThread>("POST", "/api/ai/threads", body),
  updateAiThread: (id: string, body: Partial<Pick<AiThread, "title" | "messages" | "citations" | "productEnids">>) =>
    request<AiThread>("PUT", `/api/ai/threads/${enc(id)}`, body),
  deleteAiThread: (id: string) => request<{ deleted: boolean }>("DELETE", `/api/ai/threads/${enc(id)}`),

  // 专题研究本
  topics: () => request<{ topics: StudyTopic[] }>("GET", "/api/topics"),
  createTopic: (body: { title: string; description?: string; sources?: NewTopicSource[] }) =>
    request<StudyTopicDetail>("POST", "/api/topics", body),
  topic: (id: string) => request<StudyTopicDetail>("GET", `/api/topics/${enc(id)}`),
  updateTopic: (id: string, body: { title?: string; description?: string; livingDoc?: string }) =>
    request<StudyTopicDetail>("PATCH", `/api/topics/${enc(id)}`, body),
  deleteTopic: (id: string) => request<{ deleted: boolean; id: string }>("DELETE", `/api/topics/${enc(id)}`),
  addTopicSources: (id: string, sources: NewTopicSource[]) =>
    request<{ added: TopicSource[]; sources: TopicSource[] }>("POST", `/api/topics/${enc(id)}/sources`, { sources }),
  removeTopicSource: (id: string, sourceId: string) =>
    request<{ deleted: boolean; sources: TopicSource[] }>("DELETE", `/api/topics/${enc(id)}/sources/${enc(sourceId)}`),
  synthesizeTopic: (id: string, body: { instruction?: string; providerId?: string; model?: string } = {}) =>
    request<TopicSynthesizeResp>("POST", `/api/topics/${enc(id)}/synthesize`, body),
  askTopic: (
    id: string,
    body: TopicAskReq,
    handlers: TopicAskHandlers,
    signal?: AbortSignal,
  ) =>
    streamLearnSSE(
      `/api/topics/${enc(id)}/ask`,
      body,
      (ev, full) => {
        if (Array.isArray(ev.citations)) handlers.onCitations?.(ev.citations, typeof ev.sourceCount === "number" ? ev.sourceCount : undefined);
        if (typeof ev.delta === "string" && ev.delta) handlers.onDelta(ev.delta, full);
        if (typeof ev.threadId === "string" && ev.threadId) handlers.onThreadId?.(ev.threadId);
      },
      signal,
    ),

  // 思维模型库
  models: (q: { q?: string; category?: string } = {}) =>
    request<{ models: MentalModel[]; categories: string[] }>("GET", `/api/models${qs(q)}`),
  createModel: (body: MentalModelInput) => request<MentalModel>("POST", "/api/models", body),
  updateModel: (id: string, body: Partial<MentalModelInput>) =>
    request<MentalModel>("PATCH", `/api/models/${enc(id)}`, body),
  deleteModel: (id: string) => request<{ deleted: boolean; id: string }>("DELETE", `/api/models/${enc(id)}`),
  extractModels: (body: ExtractModelsReq) => request<ExtractModelsResp>("POST", "/api/models/extract", body),
  diagnoseModels: (body: DiagnoseReq, handlers: DiagnoseHandlers, signal?: AbortSignal) =>
    streamLearnSSE(
      "/api/models/diagnose",
      body,
      (ev, full) => {
        if (Array.isArray(ev.models)) handlers.onModels?.(ev.models as DiagnoseModelRef[]);
        if (typeof ev.threadId === "string" && ev.threadId) handlers.onThreadId?.(ev.threadId);
        if (typeof ev.delta === "string" && ev.delta) handlers.onDelta(ev.delta, full);
      },
      signal,
    ),

  // 今日学习台
  todayFocus: () => request<TodayFocus>("GET", "/api/today/focus"),

  // 混合语义向量检索
  embeddingConfig: () => request<EmbeddingConfig>("GET", "/api/ai/embedding/config"),
  saveEmbeddingConfig: (body: EmbeddingConfigUpdate) =>
    request<EmbeddingConfig>("PUT", "/api/ai/embedding/config", body),
  embeddingStatus: () => request<EmbeddingStatus>("GET", "/api/ai/embedding/status"),
  startEmbeddingIndex: () => request<EmbeddingStatus>("POST", "/api/ai/embedding/index", {}),
  stopEmbeddingIndex: () => request<{ stopped: boolean }>("DELETE", "/api/ai/embedding/index"),

  // 书房批量低速建库
  batchPrefetchStatus: () => request<BatchPrefetchStatus>("GET", "/api/library/batch-prefetch"),
  startBatchPrefetch: (productEnids: string[]) =>
    request<BatchPrefetchStatus>("POST", "/api/library/batch-prefetch", { productEnids }),
  stopBatchPrefetch: () =>
    request<{ stopped: boolean; status: BatchPrefetchStatus }>("DELETE", "/api/library/batch-prefetch"),
};

export type LearnApi = typeof learnApi;

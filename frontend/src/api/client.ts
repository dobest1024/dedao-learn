/**
 * 细品得到 · 前端 API 客户端（CONTRACT §4/§5）。
 * 所有请求经 request() 单点出入：浏览器模式 base=''，Wails 模式取 window.go.main.App.APIBase()。
 * `?mock=1` 时由 ./mock.ts 在前端内存里应答（便于离线开发与演示）。
 */

import type {
  AiImageArtifact,
  AiImageConfig,
  AiImageConfigUpdate,
  AiImageGenerateReq,
  AiVideoConfig,
  AiVideoGenerateReq,
  AiVideoJob,
} from "../components/companion/mediaGenTypes";
import type { AiMemoryPayload } from "../components/settings/AiMemoryDialog";
import type {
  QuickPromptItem,
  QuickPromptScope,
  QuickPromptsResponse,
} from "../components/settings/SettingsQuickPrompts";
import type {
  BrainMcpStatus,
  BrainMcpToolInfo,
} from "../components/settings/SettingsBrainMcpPanel";
import type {
  AnkiConfig,
  AnkiSyncResult,
  AnkiTestResult,
  ObsidianConfig,
  ObsidianSyncResult,
} from "../components/settings/SettingsIntegrationsPanel";
import type {
  AskLibraryCitation,
  AskLibraryStreamHandlers,
} from "../components/hub/AskLibraryView";
import type {
  CourseMapCluster,
  CourseMapData,
  CourseMapQuickStep,
} from "../components/hub/CourseMapModal";
import type {
  FeynmanGradeResult,
  FeynmanQuestion,
  FeynmanQuizResponse,
  FeynmanReviewCardInput,
} from "../components/companion/FeynmanDrawer";
import type {
  WeeklyDigestData,
  WeeklyFinishUpCourse,
} from "../components/hub/WeeklyDigestCard";

export type {
  AiImageArtifact,
  AiImageConfig,
  AiImageConfigUpdate,
  AiImageGenerateReq,
  AiVideoConfig,
  AiVideoGenerateReq,
  AiVideoJob,
  AiMemoryPayload,
  QuickPromptItem,
  QuickPromptScope,
  QuickPromptsResponse,
  BrainMcpStatus,
  BrainMcpToolInfo,
  AnkiConfig,
  AnkiSyncResult,
  AnkiTestResult,
  ObsidianConfig,
  ObsidianSyncResult,
  AskLibraryCitation,
  AskLibraryStreamHandlers,
  CourseMapCluster,
  CourseMapData,
  CourseMapQuickStep,
  FeynmanGradeResult,
  FeynmanQuestion,
  FeynmanQuizResponse,
  FeynmanReviewCardInput,
  WeeklyDigestData,
  WeeklyFinishUpCourse,
};

export interface BrainConnection {
  id: string;
  kind: "highlight" | "article" | "elite";
  productEnid: string;
  productTitle: string;
  lessonKind: LessonKind | "ebook" | string;
  lessonEnid: string;
  lessonTitle: string;
  author?: string;
  blockIndex: number;
  quote: string;
  note?: string;
  score: number;
  matchedTerms: string[];
  createdAt?: number;
}

export interface ReviewCard {
  id: string;
  sourceType: "highlight" | "feynman" | "manual";
  sourceId?: string;
  productEnid: string;
  productTitle: string;
  lessonKind: LessonKind | "ebook" | string;
  lessonEnid: string;
  lessonTitle: string;
  author?: string;
  blockIndex?: number;
  audioTime?: number;
  front: string;
  back: string;
  stability: number;
  difficulty: number;
  reps: number;
  lapses: number;
  state: number;
  dueAt: number;
  lastReviewAt: number;
  createdAt: number;
  intervalPreviews?: {
    "1"?: number;
    "2"?: number;
    "3"?: number;
    "4"?: number;
  };
}

export interface ReviewDueResp {
  dueCount: number;
  reviewedToday: number;
  totalCards: number;
  cards: ReviewCard[];
}

export interface ActionItem {
  id: string;
  highlightId?: string;
  productEnid?: string;
  productTitle?: string;
  lessonKind?: string;
  lessonEnid?: string;
  lessonTitle?: string;
  text: string;
  status: "open" | "done";
  dueDate?: string;
  createdAt: number;
  completedAt?: number;
}

export interface CreateActionReq {
  highlightId?: string;
  productEnid?: string;
  productTitle?: string;
  lessonKind?: string;
  lessonEnid?: string;
  lessonTitle?: string;
  text: string;
  dueDate?: string;
}

export interface FeynmanQuizReq {
  targetKind: string;
  targetId: string;
  title?: string;
  sourceTitle?: string;
  contextText?: string;
  providerId?: string;
  model?: string;
}

export interface FeynmanGradeReq {
  question: string;
  userAnswer: string;
  contextText?: string;
  keyPoints?: string[];
  providerId?: string;
  model?: string;
}

// ───────────────────────── 类型 ─────────────────────────

export type Category = "bauhinia" | "odob" | "ebook";
export type ProductKind = "course" | "odob" | "odobGroup" | "ebook";
export type LessonKind = "course" | "odob";
export type HighlightColor = "amber" | "celadon" | "indigo" | "crimson";
export type Modality = "read" | "listen" | "ebook";

export interface AppInfo {
  version: string;
  dataDir: string;
  loggedIn: boolean;
  ffmpeg: boolean;
  aiConfigured: boolean;
}

export interface User {
  uidHazy: string;
  nickname: string;
  avatar: string;
  todayStudyTime: number;
  studySerialDays: number;
}

export interface Me {
  loggedIn: boolean;
  user?: User;
}

export interface Account {
  uidHazy: string;
  name: string;
  avatar: string;
  active: boolean;
}

export interface QrSession {
  sessionId: string;
  qrImage: string;
  expiresAt: number;
}

export interface QrStatus {
  status: "waiting" | "success" | "expired";
  user?: User;
}

export interface LibraryCount {
  category: Category;
  name: string;
  count: number;
}

export interface Product {
  enid: string;
  category: Category;
  title: string;
  author: string;
  intro: string;
  cover: string;
  progress: number;
  totalCount: number;
  publishCount: number;
  isFinished: boolean;
  remoteGroup: string;
  customGroup: string;
  pinned: boolean;
  inLibrary?: boolean;
  lastStudiedAt: number;
  kind: ProductKind;
  aliasId?: string;
}

export interface RecentItem {
  enid: string;
  category: Category;
  title: string;
  cover: string;
  lastStudiedAt: number;
  lastLesson?: { enid: string; title: string };
  progress: number;
  kind?: ProductKind;
  aliasId?: string;
}

export interface Lesson {
  enid: string;
  kind: LessonKind;
  title: string;
  summary: string;
  orderNum: number;
  duration: number;
  publishTime: number;
  isRead: boolean;
  hasVideo: boolean;
  highlightCount: number;
  audioCached: boolean;
  listenPosition: number;
  isFreeTry?: boolean;
  contentCached?: boolean;
}

export interface Chapter {
  id: string;
  title: string;
  lessons: Lesson[];
}

export interface Lecturer {
  name: string;
  title: string;
  avatar: string;
}

export interface CourseDetail {
  product: Product;
  intro: string;
  lecturer: Lecturer;
  chapters: Chapter[];
}

export type CoursePrefetchState = "idle" | "running" | "done" | "paused";

export interface CoursePrefetchStatus {
  enid: string;
  status: CoursePrefetchState;
  cachedLessons: number;
  totalLessons: number;
  doneLessonEnids: string[];
  error?: string;
}

export interface Run {
  text: string;
  bold?: boolean;
  highlight?: boolean;
  link?: string;
}

export type BlockType =
  | "header"
  | "paragraph"
  | "blockquote"
  | "list"
  | "elite"
  | "image"
  | "audio"
  | "hr"
  | "label";

export interface Block {
  type: BlockType;
  level?: number;
  text: string;
  runs?: Run[];
  items?: Run[][];
  url?: string;
  legend?: string;
  width?: number;
  height?: number;
}

export interface LessonAudio {
  src: string;
  duration: number;
  title: string;
}

export interface LessonVideo {
  src: string;
  caption?: string;
  cover: string;
}

export interface LessonDetail {
  lesson: Lesson;
  productEnid: string;
  productTitle: string;
  author: string;
  blocks: Block[];
  audio?: LessonAudio;
  video?: LessonVideo;
  prevEnid?: string;
  nextEnid?: string;
  hasFullManuscript?: boolean;
  isSummaryFallback?: boolean;
}

export interface CommentImage {
  url: string;
  width: number;
  height: number;
}

export interface CommentTopicRef {
  id: string;
  name: string;
}

/** 0 未关注 | 1 已关注 | 2 粉丝 | 3 互关 */
export type FollowState = 0 | 1 | 2 | 3;

export interface Comment {
  /** note_id_hazy */
  id: string;
  author: string;
  avatar: string;
  /** uid_hazy */
  authorUid?: string;
  /** 认证说明（Vinfo） */
  authorTag?: string;
  isV?: boolean;
  follow?: FollowState;
  content: string;
  images?: CommentImage[];
  likes: number;
  isLiked?: boolean;
  replyCount?: number;
  reply: string;
  replyAuthor: string;
  replyTime?: number;
  createTime: number;
  isElite?: boolean;
  isMine?: boolean;
  isPrivate?: boolean;
  topic?: CommentTopicRef;
}

export type CommentTab = "elite" | "all";
export type CommentSort = "like" | "create";

export interface CommentPage {
  list: Comment[];
  hasMore: boolean;
  total?: number;
  tab?: CommentTab;
  canPost?: boolean;
  postHint?: string;
}

export interface CommentQuery {
  tab?: CommentTab;
  sort?: CommentSort;
  onlyReplied?: boolean;
  page?: number;
  refresh?: boolean;
}

export interface CommentReply {
  id: string;
  author: string;
  avatar: string;
  authorUid?: string;
  replyTo?: string;
  content: string;
  createTime: number;
  replies?: CommentReply[];
  replyCount?: number;
}

export interface CommentReplyPage {
  list: CommentReply[];
  total: number;
  hasMore: boolean;
  cursor: string;
}

export interface NewComment {
  content: string;
  public?: boolean;
  topicId?: string;
}

export interface ReportReason {
  type: number | string;
  info: string;
  isOther: boolean;
}

export interface CommentTopic {
  id: string;
  name: string;
  intro?: string;
  notesCount?: number;
}

export interface Download {
  enid: string;
  title: string;
  status: "queued" | "running" | "done" | "error";
  error?: string;
}

export type HighlightKind = LessonKind | "ebook";

export interface Highlight {
  id: string;
  productEnid: string;
  productTitle: string;
  lessonEnid: string;
  lessonKind: HighlightKind;
  lessonTitle: string;
  author: string;
  blockIndex: number;
  startOffset: number;
  endOffset: number;
  text: string;
  note: string;
  audioTime: number;
  color: HighlightColor;
  isQuote: boolean;
  createdAt: number;
  updatedAt: number;
}

export type NewHighlight = Omit<Highlight, "id" | "createdAt" | "updatedAt">;

export interface HighlightQuery {
  product?: string;
  lesson?: string;
  color?: HighlightColor | "";
  q?: string;
  limit?: number;
  offset?: number;
}

export interface HighlightPage {
  list: Highlight[];
  total: number;
}

export interface Elite {
  text: string;
  lessonEnid: string;
  lessonKind: LessonKind;
  lessonTitle: string;
  productEnid: string;
  productTitle: string;
  author: string;
}

export type WalkFilter = "all" | "highlight" | "note" | "elite";

export interface WalkItem {
  kind: "highlight" | "elite";
  highlight?: Highlight;
  elite?: Elite;
}

export interface SearchLessonHit {
  enid: string;
  kind: LessonKind;
  title: string;
  productEnid: string;
  productTitle: string;
  snippet: string;
}

export interface SearchResult {
  products: Product[];
  lessons: SearchLessonHit[];
  highlights: Highlight[];
}

export interface PulseBody {
  productEnid: string;
  lessonEnid: string;
  modality: Modality;
  seconds: number;
}

export interface TopProductStat {
  enid: string;
  title: string;
  cover: string;
  seconds: number;
  category?: Category;
  kind?: ProductKind;
  aliasId?: string;
  modality?: Modality;
}

export interface Stats {
  totalSeconds: number;
  todaySeconds: number;
  streakDays: number;
  activeDays: number;
  lessonsRead: number;
  highlightCount: number;
  days: { date: string; seconds: number }[];
  hours: number[];
  modalities: { read: number; listen: number; ebook: number };
  topProducts: TopProductStat[];
}

export type ThemeId = "frost-amber" | "pure-ink" | "cloud-indigo" | "bone-seal" | "celadon-rain";
export type ColorMode = "system" | "light" | "dark";

export interface Settings {
  theme: ThemeId;
  colorMode: ColorMode;
  readerFont: string;
  readerFontSize: number;
  readerLineHeight: number;
  readerWidth: number;
  ai: { baseUrl: string; model: string; hasKey: boolean; apiKey?: string };
}

export interface EbookChapter {
  chapterId: string;
  title: string;
  index: number;
  level?: number;
}

export interface EbookInfo {
  title: string;
  author: string;
  cover: string;
  chapters: EbookChapter[];
}

export interface EbookPage {
  svg: string;
  width: number;
  height: number;
}

export interface EbookPagesQuery {
  chapterId: string;
  index?: number;
  w: number;
  h: number;
  fs?: number;
  fl?: number;
  ff?: string;
  onlyCached?: boolean;
  refresh?: boolean;
}

export interface EbookPages {
  pages: EbookPage[];
  isEnd: boolean;
  nextIndex: number;
  cached: boolean;
}

export type EbookPrefetchState = "idle" | "running" | "done" | "paused";

export interface EbookPrefetchLayoutQuery {
  w: number;
  h: number;
  fs?: number;
  fl?: number;
  ff?: string;
}

export interface EbookPrefetchReq extends EbookPrefetchLayoutQuery {
  startChapterIndex: number;
  chapters?: EbookChapter[];
}

export interface EbookPrefetchStatus {
  enid: string;
  layoutKey: string;
  status: EbookPrefetchState;
  cachedChapters: number;
  totalChapters: number;
  cachedPages: number;
  currentChapterIndex: number;
  doneChapterIds: string[];
  error?: string;
}

export interface EbookNote {
  text: string;
  note: string;
  chapterTitle: string;
  createTime: number;
}

export interface EbookComment {
  id: string;
  author: string;
  avatar: string;
  score?: string | number;
  title?: string;
  content: string;
  likes: number;
  createTime: number | string;
}

export interface EbookDetail {
  enid: string;
  title: string;
  author: string;
  cover: string;
  intro: string;
  score: string;
  doubanScore?: string;
  publisher: string;
  publishTime: string | number;
  wordCount: number;
  priceDesc: string;
  isVip: boolean;
  isBuy: boolean;
  canTrialRead?: boolean;
  canRead?: boolean;
  chapters: EbookChapter[];
  comments: EbookComment[];
}

// 官方全库（分类筛选、商品广场与全站搜索）
export type CatalogProductType = "0" | "66" | "13" | "2" | string;
export type CatalogSort = "HOT" | "NEW" | string;

export interface CatalogOption {
  name: string;
  value: string;
  subOptions?: CatalogOption[] | null;
}

export interface CatalogFilterQuery {
  productType?: CatalogProductType;
  navigationId?: string;
  labelId?: string;
  classfcName?: string;
  navType?: number;
  sort?: CatalogSort;
}

export interface CatalogFilterResp {
  total: number;
  productTypes: CatalogOption[];
  navigations: CatalogOption[];
  sorts: CatalogOption[];
}

export interface CatalogProductsQuery extends CatalogFilterQuery {
  page?: number;
  pageSize?: number;
  requestId?: string;
}

export interface CatalogItem {
  enid: string;
  kind: ProductKind;
  itemType: number;
  productType: number;
  title: string;
  intro: string;
  author: string;
  cover: string;
  cornerImg?: string;
  episodeCount: number;
  priceDesc: string;
  duration: number;
  score: string;
  userScoreCount: number;
  learnCount: number;
  isBuy: boolean;
  isVip: boolean;
  hasPlayAuth: boolean;
  inShelf: boolean;
  aliasId?: string;
  ddUrl?: string;
}

export interface CatalogProductsResp {
  list: CatalogItem[];
  total: number;
  hasMore: boolean;
  requestId: string;
}

export interface CatalogSearchResp {
  hot: string[];
  list: CatalogItem[];
}

export interface ChatMessage {
  role: "user" | "assistant" | "system";
  content: string;
}

// ───────────────────────── AI 模型与路由 + 知识卡片 ─────────────────────────

export type AiLoginStatus = "ready" | "needsLogin" | "unknown";

export interface AiAgentModelTier {
  id: string;
  name: string;
}

export interface AiAgentInfo {
  id: string;
  kind: string;
  name: string;
  binary: string;
  version: string;
  loginStatus: AiLoginStatus;
  models: AiAgentModelTier[];
  defaultModel: string;
}

export interface AiAgentsPoolResp {
  concurrency: number;
  active: number;
  queued: number;
  agents: AiAgentInfo[];
}

export interface AiScenarios {
  chatProvider: string;
  chatModel: string;
  guideProvider: string;
  guideModel: string;
  cardsProvider: string;
  cardsModel: string;
}

export interface AiProviderItem {
  id: string;
  name: string;
  protocol: string;
  isLocal: boolean;
  freeNoKey: boolean;
  baseUrl: string;
  defaultBaseUrl: string;
  model: string;
  savedModels: string[];
  hasKey: boolean;
  ready: boolean;
}

export interface AiProvidersResp {
  defaultProvider: string;
  defaultModel: string;
  cliConcurrency: number;
  scenarios: AiScenarios;
  providers: AiProviderItem[];
}

export interface AiProviderUpdatePayload {
  defaultProvider?: string;
  defaultModel?: string;
  cliConcurrency?: number;
  scenarios?: Partial<AiScenarios>;
  providerUpdate?: {
    id: string;
    baseUrl?: string;
    model?: string;
    apiKey?: string;
    clearKey?: boolean;
    savedModels?: string[];
  };
}

export interface AiTestResp {
  ok: boolean;
  reply: string;
  latencyMs: number;
  model?: string;
}

export type AiTargetKind = "course" | "odob" | "ebook";

export type CardSlideKind = "cover" | "point" | "summary";

export interface CardSlide {
  kind: CardSlideKind;
  kicker?: string;
  title: string;
  subtitle?: string;
  bullets: string[];
  quote?: string;
  timestamp?: string;
}

export interface CardDeck {
  targetKey: string;
  title: string;
  sourceTitle: string;
  author?: string;
  modelLabel: string;
  isFallback: boolean;
  updatedAt: number;
  slides: CardSlide[];
}

export interface AiCardsGetResp {
  cached: boolean;
  deck: CardDeck | null;
}

export interface AiCardsGenerateReq {
  targetKind: AiTargetKind;
  targetId: string;
  title: string;
  sourceTitle: string;
  author?: string;
  contextText?: string;
  refresh?: boolean;
  providerId?: string;
  model?: string;
}

export interface AiChatReq {
  lessonKind?: LessonKind;
  lessonEnid?: string;
  targetKind?: AiTargetKind;
  chapterId?: string;
  title?: string;
  contextText?: string;
  providerId?: string;
  model?: string;
  question: string;
  selection?: string;
  history: ChatMessage[];
}

export interface AiGuideReq {
  lessonKind?: LessonKind;
  lessonEnid?: string;
  targetKind?: AiTargetKind;
  chapterId?: string;
  title?: string;
  contextText?: string;
  providerId?: string;
  model?: string;
  refresh?: boolean;
}

export type ApiErrorCode =
  | "unauthorized"
  | "forbidden"
  | "rate_limited"
  | "captcha"
  | "not_found"
  | "bad_request"
  | "upstream"
  | "internal"
  | "network";

export class ApiError extends Error {
  code: ApiErrorCode;
  status: number;
  constructor(code: ApiErrorCode, message: string, status = 0) {
    super(message);
    this.code = code;
    this.status = status;
  }
}

// ───────────────────────── 基础设施 ─────────────────────────

declare global {
  interface Window {
    go?: { main?: { App?: { APIBase?: () => Promise<string> | string } } };
  }
}

export const isMock: boolean =
  typeof window !== "undefined" &&
  (new URLSearchParams(window.location.search).get("mock") === "1" ||
    window.sessionStorage?.getItem("dedao-mock") === "1");
if (isMock && typeof window !== "undefined") window.sessionStorage?.setItem("dedao-mock", "1");

let apiBase = "";
let basePromise: Promise<string> | null = null;

/** 解析 API base：Wails 下由 Go 绑定提供随机端口地址，浏览器模式为空串（同源）。 */
export function resolveBase(): Promise<string> {
  if (basePromise) return basePromise;
  basePromise = (async () => {
    try {
      const fn = window.go?.main?.App?.APIBase;
      if (fn) {
        const v = await fn();
        apiBase = (v || "").replace(/\/$/, "");
      }
    } catch {
      apiBase = "";
    }
    return apiBase;
  })();
  return basePromise;
}

/** 同步拿到已解析的 base（main.tsx 启动时已 await resolveBase）。 */
export function getBase(): string {
  return apiBase;
}

/** 把相对 /api 路径变成可直接用于 <img>/<audio> 的地址。 */
export function apiUrl(path: string): string {
  if (!path) return path;
  if (/^(https?:|data:|blob:)/.test(path)) return path;
  return apiBase + path;
}

/** 图片地址：已是 /api/img 代理或 data: 直接用；外链统一走代理补 Referer。 */
export function imgUrl(u?: string | null): string {
  if (!u) return "";
  if (u.startsWith("data:") || u.startsWith("blob:")) return u;
  if (u.startsWith("/")) return apiUrl(u);
  if (isMock) return u;
  return apiUrl("/api/img?u=" + encodeURIComponent(u));
}

function qs(params: Record<string, unknown>): string {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v === undefined || v === null || v === "") continue;
    sp.set(k, String(v));
  }
  const s = sp.toString();
  return s ? "?" + s : "";
}

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

let mockModule: Promise<typeof import("./mock")> | null = null;
function loadMock() {
  if (!mockModule) mockModule = import("./mock");
  return mockModule;
}

async function request<T>(method: Method, path: string, body?: unknown): Promise<T> {
  if (isMock) {
    const m = await loadMock();
    try {
      return (await m.mockHandle(method, path, body)) as T;
    } catch (e) {
      if (e instanceof ApiError) throw e;
      throw new ApiError("internal", (e as Error).message);
    }
  }
  await resolveBase();
  let res: Response;
  try {
    res = await fetch(apiBase + path, {
      method,
      headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
  } catch (e) {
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

const get = <T>(p: string) => request<T>("GET", p);
const post = <T>(p: string, b: unknown = {}) => request<T>("POST", p, b);
const put = <T>(p: string, b: unknown) => request<T>("PUT", p, b);
const patch = <T>(p: string, b: unknown) => request<T>("PATCH", p, b);
const del = <T>(p: string) => request<T>("DELETE", p);
const enc = encodeURIComponent;

/**
 * POST 一个 SSE 流。每收到 `data: {"delta":"..."}` 调一次 onDelta。
 * 正常结束 resolve 全文；`{"error":...}` 时 reject ApiError。
 */
export async function streamSSE(
  path: string,
  body: unknown,
  onDelta: (delta: string, full: string) => void,
  signal?: AbortSignal,
): Promise<string> {
  if (isMock) {
    const m = await loadMock();
    return m.mockStream(path, body, onDelta, signal);
  }
  await resolveBase();
  let res: Response;
  try {
    res = await fetch(apiBase + path, {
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
    } catch {}
    throw new ApiError(code, msg, res.status);
  }
  const reader = res.body!.getReader();
  const decoder = new TextDecoder();
  let buf = "";
  let full = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buf += decoder.decode(value, { stream: true });
    let idx: number;
    while ((idx = buf.indexOf("\n")) >= 0) {
      const line = buf.slice(0, idx).replace(/\r$/, "");
      buf = buf.slice(idx + 1);
      if (!line.startsWith("data:")) continue;
      const payload = line.slice(5).trim();
      if (!payload || payload === "[DONE]") continue;
      let ev: any;
      try {
        ev = JSON.parse(payload);
      } catch {
        continue;
      }
      if (ev.error) throw new ApiError("upstream", String(ev.error));
      if (typeof ev.delta === "string" && ev.delta) {
        full += ev.delta;
        onDelta(ev.delta, full);
      }
      if (ev.done) return full;
    }
  }
  return full;
}

/**
 * POST /api/brain/ask SSE 流：首帧推送 `{"citations":[...]}`，随后流式推送 `{"delta":"..."}` 与 `{"done":true}`。
 */
export async function streamBrainAsk(
  body: {
    question: string;
    productEnids?: string[];
    history?: { role: string; content: string }[];
    providerId?: string;
    model?: string;
  },
  handlers: AskLibraryStreamHandlers,
  signal?: AbortSignal,
): Promise<string> {
  if (isMock) {
    const m = await loadMock();
    return m.mockBrainAsk(body, handlers, signal);
  }
  await resolveBase();
  let res: Response;
  try {
    res = await fetch(apiBase + "/api/brain/ask", {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
      body: JSON.stringify(body ?? {}),
      signal,
    });
  } catch (e) {
    if ((e as Error).name === "AbortError") throw e;
    const msg = "无法连接本地服务";
    handlers.onError(msg);
    throw new ApiError("network", msg);
  }
  const ctype = res.headers.get("content-type") || "";
  if (!res.ok || ctype.includes("application/json")) {
    let msg = `请求失败（HTTP ${res.status}）`;
    let code: ApiErrorCode = "internal";
    try {
      const j = await res.json();
      msg = j?.error?.message || msg;
      code = j?.error?.code || code;
    } catch {}
    handlers.onError(msg);
    throw new ApiError(code, msg, res.status);
  }
  const reader = res.body!.getReader();
  const decoder = new TextDecoder();
  let buf = "";
  let full = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buf += decoder.decode(value, { stream: true });
    let idx: number;
    while ((idx = buf.indexOf("\n")) >= 0) {
      const line = buf.slice(0, idx).replace(/\r$/, "");
      buf = buf.slice(idx + 1);
      if (!line.startsWith("data:")) continue;
      const payload = line.slice(5).trim();
      if (!payload || payload === "[DONE]") continue;
      let ev: any;
      try {
        ev = JSON.parse(payload);
      } catch {
        continue;
      }
      if (ev.error) {
        handlers.onError(String(ev.error));
        throw new ApiError("upstream", String(ev.error));
      }
      if (Array.isArray(ev.citations)) {
        handlers.onCitations(ev.citations as AskLibraryCitation[]);
      }
      if (typeof ev.delta === "string" && ev.delta) {
        full += ev.delta;
        handlers.onDelta(ev.delta);
      }
      if (ev.done) {
        handlers.onDone();
        return full;
      }
    }
  }
  handlers.onDone();
  return full;
}

// ───────────────────────── API ─────────────────────────

export const api = {
  // 应用与认证
  appInfo: () => get<AppInfo>("/api/app/info"),
  me: () => get<Me>("/api/auth/me"),
  accounts: () => get<Account[]>("/api/auth/accounts"),
  createQr: () => post<QrSession>("/api/auth/qrcode"),
  pollQr: (id: string) => get<QrStatus>(`/api/auth/qrcode/${enc(id)}`),
  loginCookie: (cookie: string) => post<Me>("/api/auth/cookie", { cookie }),
  switchAccount: (uidHazy: string) => post<Me>("/api/auth/switch", { uidHazy }),
  logout: () => post<Me>("/api/auth/logout"),

  // 书房
  libraryCounts: (refresh = false) =>
    get<LibraryCount[]>(`/api/library/counts${qs({ refresh: refresh ? 1 : undefined })}`),
  library: (category: Category, refresh = false) =>
    get<Product[]>(`/api/library${qs({ category, refresh: refresh ? 1 : 0 })}`),
  patchProduct: (enid: string, body: { customGroup?: string; pinned?: boolean }) =>
    patch<Product>(`/api/products/${enc(enid)}`, body),
  recent: (refresh = false) =>
    get<RecentItem[]>(`/api/recent${qs({ refresh: refresh ? 1 : undefined })}`),

  // 官方全库广场与全站搜索
  catalogFilter: (q: CatalogFilterQuery = {}, refresh = false) =>
    get<CatalogFilterResp>(
      `/api/catalog/filter${qs({
        productType: q.productType ?? "0",
        navigationId: q.navigationId,
        labelId: q.labelId,
        classfcName: q.classfcName,
        navType: q.navType ?? 0,
        sort: q.sort ?? "HOT",
        refresh: refresh ? 1 : undefined,
      })}`,
    ),
  catalogProducts: (q: CatalogProductsQuery = {}, refresh = false) =>
    get<CatalogProductsResp>(
      `/api/catalog/products${qs({
        productType: q.productType ?? "0",
        navigationId: q.navigationId,
        labelId: q.labelId,
        classfcName: q.classfcName,
        navType: q.navType ?? 0,
        sort: q.sort ?? "HOT",
        page: q.page ?? 0,
        pageSize: q.pageSize ?? 18,
        requestId: q.requestId,
        refresh: refresh ? 1 : undefined,
      })}`,
    ),
  catalogSearch: async (q = "", refresh = false): Promise<CatalogSearchResp> => {
    const raw = await get<CatalogSearchResp | CatalogItem[]>(
      `/api/catalog/search${qs({ q, refresh: refresh ? 1 : undefined })}`,
    );
    if (Array.isArray(raw)) return { hot: [], list: raw };
    return {
      hot: Array.isArray(raw?.hot) ? raw.hot : [],
      list: Array.isArray(raw?.list) ? raw.list : [],
    };
  },

  // 课程与单讲
  course: (enid: string, refresh = false, kind?: ProductKind) =>
    get<CourseDetail>(`/api/course/${enc(enid)}${qs({ refresh: refresh ? 1 : 0, kind })}`),
  startCoursePrefetch: (enid: string) =>
    post<CoursePrefetchStatus>(`/api/course/${enc(enid)}/prefetch`),
  coursePrefetchStatus: (enid: string) =>
    get<CoursePrefetchStatus>(`/api/course/${enc(enid)}/prefetch`),
  stopCoursePrefetch: (enid: string) =>
    del<{ stopped?: boolean }>(`/api/course/${enc(enid)}/prefetch`),
  lesson: (kind: LessonKind, enid: string, refresh = false) =>
    get<LessonDetail>(`/api/lesson/${kind}/${enc(enid)}${qs({ refresh: refresh ? 1 : 0 })}`),
  /**
   * 单讲评论列表。兼容旧调用：`comments(kind, enid, page, refresh)`；
   * 新调用：`comments(kind, enid, {tab, sort, onlyReplied, page, refresh})`。
   */
  comments: (kind: LessonKind, enid: string, opts: CommentQuery | number = {}, refresh = false) => {
    const o: CommentQuery = typeof opts === "number" ? { page: opts, refresh } : opts;
    return get<CommentPage>(
      `/api/lesson/${kind}/${enc(enid)}/comments${qs({
        tab: o.tab,
        sort: o.sort,
        onlyReplied: o.onlyReplied === undefined ? undefined : o.onlyReplied ? 1 : 0,
        page: o.page ?? 1,
        refresh: o.refresh ? 1 : undefined,
      })}`,
    );
  },
  myComments: (kind: LessonKind, enid: string) =>
    get<{ list: Comment[] }>(`/api/lesson/${kind}/${enc(enid)}/comments/mine`),
  /** 写：发表留言（仅课程单讲；调用前必须经用户确认） */
  createComment: (enid: string, body: NewComment) =>
    post<Comment>(`/api/lesson/course/${enc(enid)}/comments`, body),
  commentReplies: (noteId: string, cursor = "", count = 20) =>
    get<CommentReplyPage>(`/api/comments/${enc(noteId)}/replies${qs({ cursor, count })}`),
  /** 写：点赞 / 取消点赞 */
  likeComment: (noteId: string, like: boolean) =>
    post<{ liked: boolean }>(`/api/comments/${enc(noteId)}/like`, { like }),
  /** 写：删除自己的留言（调用前必须经用户确认） */
  deleteComment: (noteId: string, ctx: { kind?: LessonKind; enid?: string } = {}) =>
    del<{ deleted: boolean }>(`/api/comments/${enc(noteId)}${qs({ kind: ctx.kind, enid: ctx.enid })}`),
  reportReasons: () => get<ReportReason[]>("/api/comments/report-reasons"),
  /** 写：举报留言（调用前必须经用户确认） */
  reportComment: (noteId: string, body: { info: string; authorUid: string }) =>
    post<{}>(`/api/comments/${enc(noteId)}/report`, body),
  /** 写：关注 / 取关 */
  followUser: (uid: string, follow: boolean) =>
    post<{ follow: boolean }>(`/api/users/${enc(uid)}/follow`, { follow }),
  commentTopics: (q = "") => get<CommentTopic[]>(`/api/comments/topics${qs({ q })}`),
  saveProgress: (kind: LessonKind, enid: string, body: { position: number; duration: number; read?: boolean }) =>
    post<{}>(`/api/lesson/${kind}/${enc(enid)}/progress`, body),

  // 媒体
  lessonMediaUrl: (kind: LessonKind, enid: string) => apiUrl(`/api/media/lesson/${kind}/${enc(enid)}`),
  downloadLesson: (kind: LessonKind, enid: string) =>
    post<{ status: string }>(`/api/media/lesson/${kind}/${enc(enid)}/download`),
  downloads: () => get<Download[]>("/api/media/downloads"),

  // 划线与笔记
  highlights: (q: HighlightQuery = {}) => get<HighlightPage>(`/api/highlights${qs(q as Record<string, unknown>)}`),
  createHighlight: (h: NewHighlight) => post<Highlight>("/api/highlights", h),
  updateHighlight: (id: string, body: { note?: string; color?: HighlightColor; isQuote?: boolean }) =>
    patch<Highlight>(`/api/highlights/${enc(id)}`, body),
  deleteHighlight: (id: string) => del<{}>(`/api/highlights/${enc(id)}`),
  exportMarkdownUrl: (product?: string) => apiUrl(`/api/export/markdown${qs({ product })}`),

  // 知识内化
  walk: (filter: WalkFilter = "all") => get<WalkItem | null>(`/api/walk${qs({ filter })}`),
  search: (q: string) => get<SearchResult>(`/api/search${qs({ q })}`),
  pulse: (body: PulseBody) => post<{}>("/api/study/pulse", body),
  stats: () => get<Stats>("/api/stats"),

  // 设置
  settings: () => get<Settings>("/api/settings"),
  saveSettings: (s: Settings) => put<Settings>("/api/settings", s),

  // 海报
  savePoster: (dataUri: string, name?: string) => post<{ path: string }>("/api/posters", { dataUri, name }),
  posterToClipboard: (dataUri: string) => post<{}>("/api/posters/clipboard", { dataUri }),
  reveal: (path: string) => post<{}>("/api/reveal", { path }),

  // 电子书
  ebookDetail: (enid: string, refresh = false) =>
    get<EbookDetail>(`/api/ebook/${enc(enid)}/detail${qs({ refresh: refresh ? 1 : undefined })}`),
  ebookInfo: (enid: string, refresh = false) =>
    get<EbookInfo>(`/api/ebook/${enc(enid)}/info${qs({ refresh: refresh ? 1 : undefined })}`),
  ebookPages: (enid: string, q: EbookPagesQuery) => {
    const { onlyCached, refresh, ...rest } = q;
    return get<EbookPages>(
      `/api/ebook/${enc(enid)}/pages${qs({
        index: 0,
        fs: 16,
        fl: 2,
        ff: "pingfang",
        ...rest,
        onlyCached: onlyCached ? 1 : undefined,
        refresh: refresh ? 1 : undefined,
      } as Record<string, unknown>)}`,
    );
  },
  ebookNotes: (enid: string, refresh = false) =>
    get<EbookNote[]>(`/api/ebook/${enc(enid)}/notes${qs({ refresh: refresh ? 1 : undefined })}`),
  startEbookPrefetch: (enid: string, body: EbookPrefetchReq) =>
    post<EbookPrefetchStatus>(`/api/ebook/${enc(enid)}/prefetch`, {
      fs: 16,
      fl: 2,
      ff: "pingfang",
      ...body,
    }),
  ebookPrefetchStatus: (enid: string, q: EbookPrefetchLayoutQuery) =>
    get<EbookPrefetchStatus>(
      `/api/ebook/${enc(enid)}/prefetch${qs({ fs: 16, fl: 2, ff: "pingfang", ...q } as Record<string, unknown>)}`,
    ),
  stopEbookPrefetch: (enid: string) => del<{ stopped?: boolean }>(`/api/ebook/${enc(enid)}/prefetch`),

  // AI 模型路由、本机 Agent、知识卡片与流式对话/导读
  aiAgents: () => get<AiAgentsPoolResp>("/api/ai/agents"),
  scanAiAgents: () => post<AiAgentsPoolResp>("/api/ai/agents/scan"),
  fetchAiAgentModels: (kind: string) =>
    post<{ models: AiAgentModelTier[] }>(`/api/ai/agents/${enc(kind)}/models`),
  resetAiPool: () => post<AiAgentsPoolResp>("/api/ai/pool/reset"),
  aiProviders: () => get<AiProvidersResp>("/api/ai/providers"),
  saveAiProviders: (body: AiProviderUpdatePayload) => put<AiProvidersResp>("/api/ai/providers", body),
  fetchAiProviderModels: (id: string, body: { baseUrl?: string; apiKey?: string } = {}) =>
    post<{ models: string[] }>(`/api/ai/providers/${enc(id)}/models`, body),
  testAi: (body: { providerId: string; model?: string; baseUrl?: string; apiKey?: string }) =>
    post<AiTestResp>("/api/ai/test", body),
  aiCards: (targetKind: AiTargetKind, targetId: string) =>
    get<AiCardsGetResp>(`/api/ai/cards${qs({ targetKind, targetId })}`),
  generateAiCards: (body: AiCardsGenerateReq) => post<CardDeck>("/api/ai/cards", body),
  aiChat: (
    body: AiChatReq,
    onDelta: (d: string, full: string) => void,
    signal?: AbortSignal,
  ) => streamSSE("/api/ai/chat", body, onDelta, signal),
  aiGuide: (
    body: AiGuideReq,
    onDelta: (d: string, full: string) => void,
    signal?: AbortSignal,
  ) => streamSSE("/api/ai/guide", body, onDelta, signal),

  // AI 对话生图与视觉图解
  aiImageConfig: () => get<AiImageConfig>("/api/ai/image/config"),
  saveAiImageConfig: (body: AiImageConfigUpdate) => put<AiImageConfig>("/api/ai/image/config", body),
  generateAiImage: (body: AiImageGenerateReq) => post<AiImageArtifact>("/api/ai/image/generate", body),
  aiImageList: (targetKey?: string) =>
    get<{ list: AiImageArtifact[] }>(`/api/ai/image/list${qs({ targetKey })}`),

  // AI 讲解视频生成
  aiVideoConfig: () => get<AiVideoConfig>("/api/ai/video/config"),
  saveAiVideoConfig: (body: Partial<AiVideoConfig>) => put<AiVideoConfig>("/api/ai/video/config", body),
  generateAiVideo: (body: AiVideoGenerateReq) =>
    post<{ jobId: string; status: string; job?: AiVideoJob }>("/api/ai/video/generate", body),
  aiVideoJob: (id: string) => get<AiVideoJob>(`/api/ai/video/jobs/${enc(id)}`),
  aiVideoList: (targetKey?: string) =>
    get<{ list: AiVideoJob[] }>(`/api/ai/video/list${qs({ targetKey })}`),
  deleteAiVideoJob: (id: string) => del<{ deleted?: boolean }>(`/api/ai/video/jobs/${enc(id)}`),

  // 终身学习大脑：AI 阅读记忆、快捷指令、无感关联与问书房
  aiMemory: () => get<AiMemoryPayload>("/api/ai/memory"),
  saveAiMemory: (content: string) => put<AiMemoryPayload>("/api/ai/memory", { content }),
  quickPrompts: () => get<QuickPromptsResponse>("/api/ai/quick-prompts"),
  saveQuickPrompts: (body: { prompts?: QuickPromptItem[]; reset?: boolean }) =>
    put<QuickPromptsResponse>("/api/ai/quick-prompts", body),
  brainConnections: (q: { kind?: string; enid?: string; text?: string; limit?: number }) =>
    get<{ connections: BrainConnection[] }>(`/api/brain/connections${qs(q as Record<string, unknown>)}`),
  askLibrary: (
    body: {
      question: string;
      productEnids?: string[];
      history?: { role: string; content: string }[];
      providerId?: string;
      model?: string;
    },
    handlers: AskLibraryStreamHandlers,
    signal?: AbortSignal,
  ) => streamBrainAsk(body, handlers, signal),

  // 本地知识大脑 MCP Server
  mcpStatus: () => get<BrainMcpStatus>("/api/mcp/status"),
  mcpToggle: (enabled: boolean) => post<BrainMcpStatus>("/api/mcp/toggle", { enabled }),
  mcpRevealToken: () => post<{ token: string }>("/api/mcp/token/reveal"),
  mcpRotateToken: () => post<BrainMcpStatus>("/api/mcp/token/rotate"),

  // 外部工具生态直连：Obsidian & AnkiConnect
  obsidianConfig: () => get<ObsidianConfig>("/api/integrations/obsidian"),
  saveObsidianConfig: (cfg: ObsidianConfig) => put<ObsidianConfig>("/api/integrations/obsidian", cfg),
  syncObsidian: (cfg: Partial<ObsidianConfig> = {}) =>
    post<ObsidianSyncResult>("/api/integrations/obsidian/sync", cfg),
  ankiConfig: () => get<AnkiConfig>("/api/integrations/anki"),
  saveAnkiConfig: (cfg: AnkiConfig) => put<AnkiConfig>("/api/integrations/anki", cfg),
  testAnki: (cfg: Partial<AnkiConfig> = {}) =>
    post<AnkiTestResult>("/api/integrations/anki/test", cfg),
  syncAnki: (cfg: Partial<AnkiConfig> = {}) =>
    post<AnkiSyncResult>("/api/integrations/anki/sync", cfg),

  // FSRS-4.5 遗忘曲线复习、行动清单、费曼检验、大课导航图与每周认知复盘
  reviewDue: (limit = 20) => get<ReviewDueResp>(`/api/review/due${qs({ limit })}`),
  rateReviewCard: (id: string, rating: 1 | 2 | 3 | 4) =>
    post<ReviewCard>(`/api/review/${enc(id)}/rate`, { rating }),
  createReviewCard: (body: FeynmanReviewCardInput | { front: string; back: string; sourceType?: "highlight" | "feynman" | "manual"; sourceId?: string; productEnid?: string; productTitle?: string; lessonKind?: string; lessonEnid?: string; lessonTitle?: string; author?: string; blockIndex?: number; audioTime?: number }) =>
    post<ReviewCard>("/api/review/cards", body),

  actions: (q: { status?: "all" | "open" | "done"; product?: string } = {}) =>
    get<{ list: ActionItem[] }>(`/api/actions${qs(q as Record<string, unknown>)}`),
  createAction: (body: CreateActionReq) => post<ActionItem>("/api/actions", body),
  updateAction: (id: string, body: { text?: string; status?: "open" | "done"; dueDate?: string }) =>
    patch<ActionItem>(`/api/actions/${enc(id)}`, body),
  deleteAction: (id: string) => del<{ deleted: boolean }>(`/api/actions/${enc(id)}`),

  feynmanQuiz: (body: FeynmanQuizReq) => post<FeynmanQuizResponse>("/api/ai/feynman/quiz", body),
  feynmanGrade: (body: FeynmanGradeReq) => post<FeynmanGradeResult>("/api/ai/feynman/grade", body),

  courseMap: (enid: string, body: { goal?: string; refresh?: boolean; providerId?: string; model?: string } = {}) =>
    post<CourseMapData>(`/api/course/${enc(enid)}/map`, body),

  weeklyDigest: (refresh = false) =>
    refresh
      ? post<WeeklyDigestData>("/api/stats/weekly-digest", { refresh: true })
      : get<WeeklyDigestData>("/api/stats/weekly-digest"),
};

export type Api = typeof api;

/** 秒 → mm:ss / h:mm:ss */
export function fmtDuration(sec: number): string {
  sec = Math.max(0, Math.floor(sec || 0));
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = sec % 60;
  const p = (n: number) => String(n).padStart(2, "0");
  return h ? `${h}:${p(m)}:${p(s)}` : `${p(m)}:${p(s)}`;
}

/**
 * 细品得到 · AI 时代深度学习升级类型（CONTRACT §4）。
 * 仅含类型声明，由 client.ts 统一 re-export；learnApi.ts 保持兼容出口。
 */
import type { ActionItem, LessonKind, ReviewCard } from "./client";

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

// ───────────────────────── 苏格拉底费曼追问 ─────────────────────────

export interface FeynmanFollowupReq {
  question: string;
  history: ChatTurn[];
  contextText?: string;
  keyPoints?: string[];
  providerId?: string;
  model?: string;
}

export interface FeynmanSuggestedModel {
  name: string;
  summary: string;
  boundaries: string;
  pitfalls: string;
}

export interface FeynmanFollowupResp {
  reply: string;
  followUpQuestion: string;
  readyToGrade: boolean;
  suggestedModel?: FeynmanSuggestedModel;
  isFallback?: boolean;
}

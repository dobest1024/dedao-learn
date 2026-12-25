import { ReadingTools } from "../common/ReadingTools";
import { useLearningSession, type ChatTurn } from "../../stores/learningSession";
import {
  ArrowUpRight,
  BookmarkPlus,
  BookOpen,
  Brain,
  Check,
  ChevronDown,
  ChevronRight,
  Clapperboard,
  Clock,
  Compass,
  Copy,
  Download,
  Edit3,
  Feather,
  Heart,
  Image as ImageIcon,
  Link2,
  Loader2,
  MessageSquare,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Send,
  Settings as SettingsIcon,
  Sparkles,
  Square,
  Trash2,
  X,
  Zap,
} from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { formatShortcut } from "../../utils/platform";
import {
  api,
  apiUrl,
  fmtDuration,
  isMock,
  type AiChatDoneMeta,
  type AiImageArtifact,
  type AiTargetKind,
  type AiThread,
  type AiThreadMessage,
  type AiVideoJob,
  type BrainConnection,
  type ChatMessage,
  type ChatSourceRef,
  type Comment,
  type EbookComment,
  type EbookNote,
  type Highlight,
  type HighlightColor,
  type QuickPromptItem,
} from "../../api/client";
import { sipApi, type VideoReuseReq } from "../../api/sipApi";
import { stripThinkingTags } from "../../utils/aiArtifacts";
import { classifyAiError } from "../../utils/aiErrorAction";
import { copyImageToClipboard } from "../../utils/imageActions";
import { hasAnyAiAvailable, resolveScenarioEngine, useAiStore } from "../../stores/ai";
import { useAppStore, type CompanionTab } from "../../stores/app";
import { trackFromDetail, usePlayerStore } from "../../stores/player";
import { Splitter } from "../common";
import { VoiceDictateButton } from "../common/VoiceDictateButton";
import { useReaderBridge } from "../reader/bridge";
import { runeLength } from "../reader/offsets";
import { HIGHLIGHT_COLORS } from "../reader/palette";
import { AiImageArtifactCard, ImageGenErrorCard, ImageGenProgressCard } from "./AiImageArtifactCard";
import { AiVideoArtifactCard } from "./AiVideoArtifactCard";
import { CardDeckPanel } from "./CardDeckPanel";
import { ChatModelPicker } from "./ChatModelPicker";
import { CommentBody } from "./CommentBody";
import { FeynmanDrawer } from "./FeynmanDrawer";
import { LessonCommentsSection } from "./LessonCommentsSection";
import { MarkdownBody } from "./markdown";
import {
  DEFAULT_VIDEO_CONFIG,
  normalizeImageAspectRatio,
  type ImageAspectRatio,
  type VideoGenQuickOptions,
} from "./mediaGenTypes";
import { VideoGenPopover } from "./VideoGenPopover";
import "./companion.css";

export interface EbookCompanionContext {
  enid: string;
  bookTitle: string;
  author: string;
  chapterId: string;
  chapterTitle: string;
  chapterIndex: number;
  contextText: string;
  loadingPages?: boolean;
  cloudNotes?: EbookNote[];
  notesRefreshNonce?: number;
}

export interface CompanionPanelProps {
  /** 传入 ebookContext 时切换为电子书章节伴读模式；未传时默认服务课程/听书单讲 */
  ebookContext?: EbookCompanionContext;
  onClose?: () => void;
}

const QUICK_PROMPTS = [
  "提炼核心论点与逻辑链",
  "找出最反常识的 3 个洞察",
  "结合现实工作举 2 个应用例子",
  "帮我出 3 道自测思考题",
  "用通俗语言解释核心概念",
  "梳理可直接落地的行动清单",
  "生成本讲思维导图",
  "画一张逻辑流程图",
];

const QUICK_PROMPT_EXPANSIONS: Record<string, string> = {
  生成本讲思维导图:
    "请为当前内容生成一张结构化思维导图，严格使用 ```mindmap 围栏代码块输出，核心节点可标注 [mm:ss] 音频时间戳。",
  画一张逻辑流程图:
    "请为当前内容画一张清晰的逻辑流程图，严格使用 ```mermaid 围栏代码块输出。",
};

function threadMessagesToTurns(thread: AiThread): ChatTurn[] {
  const msgs = Array.isArray(thread.messages) ? thread.messages : [];
  const out: ChatTurn[] = [];
  let lastUserContent = "";
  for (let i = 0; i < msgs.length; i++) {
    const m = msgs[i];
    const role: "user" | "assistant" = m.role === "user" ? "user" : "assistant";
    const content = m.content || "";
    if (role === "user") {
      lastUserContent = content.trim();
      out.push({
        id: `${thread.id}_u_${i}`,
        role: "user",
        content,
      });
    } else {
      out.push({
        id: `${thread.id}_a_${i}`,
        role: "assistant",
        content,
        questionForReply: lastUserContent || undefined,
        streaming: false,
      });
    }
  }
  return out;
}

function turnsToThreadMessages(list: ChatTurn[]): AiThreadMessage[] {
  return list
    .filter((t) => !t.streaming && t.content.trim().length > 0)
    .map((t) => ({
      role: t.role,
      content:
        t.role === "user" && t.selection
          ? `【引用原文】${t.selection}\n\n${t.content}`
          : t.content,
    }));
}

function deriveThreadTitle(list: ChatTurn[], fallback: string): string {
  const firstUser = list.find((t) => t.role === "user" && t.content.trim());
  const raw = (firstUser?.content || fallback || "伴读对话").replace(/\s+/g, " ").trim();
  return raw.length > 36 ? raw.slice(0, 35) + "…" : raw;
}

function formatThreadTime(ts?: number): string {
  if (!ts) return "";
  const ms = ts > 1e12 ? ts : ts * 1000;
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return "";
  const now = new Date();
  const mm = String(d.getMonth() + 1).padStart(2, "0");
  const dd = String(d.getDate()).padStart(2, "0");
  const hh = String(d.getHours()).padStart(2, "0");
  const mi = String(d.getMinutes()).padStart(2, "0");
  if (
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate()
  ) {
    return `${hh}:${mi}`;
  }
  return `${mm}-${dd} ${hh}:${mi}`;
}

function stripMarkdownForPoster(md: string): string {
  const cleaned = stripThinkingTags(md || "")
    .replace(/```[\s\S]*?```/g, "")
    .replace(/^#{1,4}\s+/gm, "")
    .replace(/\*\*([^*]+)\*\*/g, "$1")
    .replace(/\*([^*]+)\*/g, "$1")
    .replace(/`([^`]+)`/g, "$1")
    .replace(/^\s*[-*•]\s+/gm, "• ")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
  return cleaned.length > 210 ? cleaned.slice(0, 208) + "…" : cleaned;
}

function buildLocalMarkdownExport(
  list: Highlight[],
  productTitle: string,
  author?: string,
): string {
  const date = new Date().toISOString().slice(0, 10);
  const lines = [
    "---",
    `title: "${(productTitle || "细品得到笔记").replace(/"/g, '\\"')}"`,
    ...(author ? [`author: "${author.replace(/"/g, '\\"')}"`] : []),
    `exported_at: "${date}"`,
    `count: ${list.length}`,
    "---",
    "",
    `# 《${productTitle || "细品得到"}》笔记与划线`,
    "",
  ];
  for (const h of list) {
    lines.push(`## ${h.lessonTitle || productTitle}`);
    lines.push(`> ${h.text}`);
    if (h.audioTime >= 0) lines.push(`- 音频锚点：\`${fmtDuration(h.audioTime)}\``);
    if (h.note) lines.push("", h.note);
    lines.push("");
  }
  return lines.join("\n");
}

export function CompanionPanel({ ebookContext, onClose }: CompanionPanelProps = {}) {
  const companionOpen = useAppStore((s) => s.companionOpen);
  const setCompanionOpen = useAppStore((s) => s.setCompanionOpen);
  const companionWidth = useAppStore((s) => s.companionWidth);
  const setCompanionWidth = useAppStore((s) => s.setCompanionWidth);
  const tab = useAppStore((s) => s.companionTab);
  const setTab = useAppStore((s) => s.setCompanionTab);
  const settings = useAppStore((s) => s.settings);
  const appInfo = useAppStore((s) => s.appInfo);
  const aiSelectionDraft = useAppStore((s) => s.aiSelectionDraft);
  const clearAiSelectionDraft = useAppStore((s) => s.clearAiSelectionDraft);
  const noteSelectionDraft = useAppStore((s) => s.noteSelectionDraft);
  const clearNoteSelectionDraft = useAppStore((s) => s.clearNoteSelectionDraft);
  const companionConnectionsSignal = useAppStore((s) => s.companionConnectionsSignal);
  const highlightVersion = useAppStore((s) => s.highlightVersion);
  const navigate = useAppStore((s) => s.navigate);
  const openPoster = useAppStore((s) => s.openPoster);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);
  const toast = useAppStore((s) => s.toast);

  // 全局 AI 引擎状态
  const agents = useAiStore((s) => s.agents);
  const providers = useAiStore((s) => s.providers);
  const defaultProvider = useAiStore((s) => s.defaultProvider);
  const defaultModel = useAiStore((s) => s.defaultModel);
  const scenarios = useAiStore((s) => s.scenarios);
  const chatOverride = useAiStore((s) => s.chatOverride);
  const ensureAiLoaded = useAiStore((s) => s.ensureLoaded);

  useEffect(() => {
    void ensureAiLoaded();
  }, [ensureAiLoaded]);

  // 单讲实时桥
  const detail = useReaderBridge((s) => s.detail);
  const lessonHighlights = useReaderBridge((s) => s.highlights);
  const upsertBridgeHighlight = useReaderBridge((s) => s.upsertHighlight);
  const removeBridgeHighlight = useReaderBridge((s) => s.removeHighlight);
  const requestFocusBlock = useReaderBridge((s) => s.requestFocusBlock);

  // 音频播放器锚点
  const loadLesson = usePlayerStore((s) => s.loadLesson);
  const playerLesson = usePlayerStore((s) => s.lesson);
  const playerPlaying = usePlayerStore((s) => s.playing);
  const playerCurrentTime = usePlayerStore((s) => s.currentTime);
  const seek = usePlayerStore((s) => s.seek);
  const play = usePlayerStore((s) => s.play);

  const isEbook = Boolean(ebookContext);
  const hasContext = isEbook ? Boolean(ebookContext?.enid) : Boolean(detail);

  const targetKind: AiTargetKind = isEbook
    ? "ebook"
    : detail?.lesson.kind === "odob"
      ? "odob"
      : "course";

  const targetId = isEbook
    ? `${ebookContext!.enid}:${ebookContext!.chapterId || ebookContext!.chapterIndex}`
    : detail?.lesson.enid || "";

  const contextKey = hasContext ? `${targetKind}:${targetId}` : "";
  const threadKind = isEbook ? "ebook" : "lesson";
  const productEnid = isEbook ? ebookContext!.enid : detail?.productEnid || "";
  const productTitle = isEbook ? ebookContext!.bookTitle : detail?.productTitle || "";
  const itemTitle = isEbook
    ? ebookContext!.chapterTitle || `第 ${ebookContext!.chapterIndex + 1} 章`
    : detail?.lesson.title || "";
  const author = isEbook ? ebookContext!.author : detail?.author || "";

  const effectiveContextText = useMemo(() => {
    if (isEbook) return ebookContext?.contextText || "";
    if (!detail) return "";
    return detail.blocks
      .map((b) => b.text)
      .filter(Boolean)
      .join("\n\n")
      .slice(0, 24000);
  }, [isEbook, ebookContext?.contextText, detail]);

  const aiReady = hasAnyAiAvailable(
    { agents, providers },
    Boolean(settings.ai?.hasKey || appInfo?.aiConfigured),
  );

  const activeChatEngine = useMemo(
    () =>
      resolveScenarioEngine("chat", {
        agents,
        providers,
        defaultProvider,
        defaultModel,
        scenarios,
        chatOverride,
      }),
    [agents, providers, defaultProvider, defaultModel, scenarios, chatOverride],
  );

  const activeGuideEngine = useMemo(
    () =>
      resolveScenarioEngine("guide", {
        agents,
        providers,
        defaultProvider,
        defaultModel,
        scenarios,
        chatOverride: null,
      }),
    [agents, providers, defaultProvider, defaultModel, scenarios],
  );

  // ── 电子书专属本地笔记、云端书摘与书评状态 ──
  const [ebookHighlights, setEbookHighlights] = useState<Highlight[]>([]);
  const [ebookCloudNotes, setEbookCloudNotes] = useState<EbookNote[]>([]);
  const [ebookComments, setEbookComments] = useState<EbookComment[]>([]);
  const [ebookMetaLoadedFor, setEbookMetaLoadedFor] = useState<string>("");

  // ── 终身学习大脑：关联旧知、/ 快捷指令、费曼考考我抽屉 ──
  const [connections, setConnections] = useState<BrainConnection[]>([]);
  const [connectionsOpen, setConnectionsOpen] = useState(true);
  const connectionsCardRef = useRef<HTMLDivElement | null>(null);
  const [slashPrompts, setSlashPrompts] = useState<QuickPromptItem[]>([]);
  const [slashMenuOpen, setSlashMenuOpen] = useState(false);
  const [feynmanOpen, setFeynmanOpen] = useState(false);

  // 响应顶栏「记忆闪电 · N」胶囊：展开并滚至「关联旧知」区
  useEffect(() => {
    if (companionConnectionsSignal <= 0) return;
    setConnectionsOpen(true);
    window.requestAnimationFrame(() => {
      connectionsCardRef.current?.scrollIntoView({ behavior: "smooth", block: "nearest" });
    });
  }, [companionConnectionsSignal]);

  useEffect(() => {
    if (!hasContext || !targetId) {
      setConnections([]);
      return;
    }
    setConnections([]);
    let alive = true;
    void api
      .brainConnections({ kind: targetKind, enid: targetId, limit: 6 })
      .then((res) => {
        if (alive) setConnections(res.connections || []);
      })
      .catch(() => {
        if (alive) setConnections([]);
      });
    return () => {
      alive = false;
    };
  }, [hasContext, targetKind, targetId]);

  useEffect(() => {
    let alive = true;
    void api
      .quickPrompts()
      .then((res) => {
        if (alive && Array.isArray(res?.prompts)) setSlashPrompts(res.prompts);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);

  const loadEbookHighlights = useCallback(async (ebEnid: string) => {
    if (!ebEnid) return;
    try {
      const res = await api.highlights({ product: ebEnid, limit: 500 });
      setEbookHighlights(res.list || []);
    } catch {
      setEbookHighlights([]);
    }
  }, []);

  useEffect(() => {
    if (!isEbook || !ebookContext?.enid) return;
    void loadEbookHighlights(ebookContext.enid);
  }, [isEbook, ebookContext?.enid, highlightVersion, loadEbookHighlights]);

  useEffect(() => {
    if (isEbook && Array.isArray(ebookContext?.cloudNotes)) {
      setEbookCloudNotes(ebookContext!.cloudNotes!);
    }
  }, [isEbook, ebookContext?.cloudNotes, ebookContext?.notesRefreshNonce]);

  useEffect(() => {
    if (!isEbook || !ebookContext?.enid || tab !== "notes") return;
    const ebEnid = ebookContext.enid;
    const cacheTag = `${ebEnid}:${ebookContext.notesRefreshNonce || 0}`;
    if (ebookMetaLoadedFor === cacheTag) return;
    setEbookMetaLoadedFor(cacheTag);
    const notesPromise = Array.isArray(ebookContext.cloudNotes)
      ? Promise.resolve(ebookContext.cloudNotes)
      : api.ebookNotes(ebEnid, false).catch(() => [] as EbookNote[]);
    void Promise.all([notesPromise, api.ebookDetail(ebEnid, false).catch(() => null)]).then(
      ([notes, d]) => {
        setEbookCloudNotes(Array.isArray(notes) ? notes : []);
        setEbookComments(Array.isArray(d?.comments) ? d!.comments : []);
      },
    );
  }, [isEbook, ebookContext?.enid, ebookContext?.cloudNotes, ebookContext?.notesRefreshNonce, tab, ebookMetaLoadedFor]);

  const activeHighlights = isEbook ? ebookHighlights : lessonHighlights;

  const upsertLocalHighlight = useCallback(
    (h: Highlight) => {
      if (isEbook) {
        setEbookHighlights((prev) => {
          const idx = prev.findIndex((x) => x.id === h.id);
          if (idx >= 0) {
            const next = [...prev];
            next[idx] = h;
            return next;
          }
          return [h, ...prev];
        });
      } else {
        upsertBridgeHighlight(h);
      }
      bumpHighlights();
    },
    [isEbook, upsertBridgeHighlight, bumpHighlights],
  );

  const removeLocalHighlight = useCallback(
    (id: string) => {
      if (isEbook) {
        setEbookHighlights((prev) => prev.filter((x) => x.id !== id));
      } else {
        removeBridgeHighlight(id);
      }
      bumpHighlights();
    },
    [isEbook, removeBridgeHighlight, bumpHighlights],
  );

  // ── 导读状态 ──
  const [guideText, setGuideText] = useState("");
  const [guideBusy, setGuideBusy] = useState(false);
  const [guideError, setGuideError] = useState<string | null>(null);
  const [guideSavedNote, setGuideSavedNote] = useState(false);
  const guideAbortRef = useRef<AbortController | null>(null);

  // ── AI 对话状态 ──
  const [turns, setTurns] = useState<ChatTurn[]>([]);
  const [threads, setThreads] = useState<AiThread[]>([]);
  const [activeThreadId, setActiveThreadId] = useState<string | null>(null);
  const [historyOpen, setHistoryOpen] = useState(false);
  const activeThreadIdRef = useRef<string | null>(null);
  activeThreadIdRef.current = activeThreadId;
  const userTouchedThreadRef = useRef(false);
  const historyPopoverWrapRef = useRef<HTMLDivElement | null>(null);
  const { drafts, guideCache, chatCache, threadIdCache } = useLearningSession();
  const draftKey = JSON.stringify([contextKey, activeThreadId]);
  const [, refreshDraft] = useState(0);
  const { question = "", selection: quotedSelection = "" } = drafts.get(draftKey) ?? {};
  const changeDraft = (patch: Partial<{ question: string; selection: string }>) => {
    const draft = { question: "", selection: "", ...drafts.get(draftKey), ...patch };
    if (draft.question || draft.selection) drafts.set(draftKey, draft);
    else drafts.delete(draftKey);
    refreshDraft(n => n + 1);
  };
  const setQuestion = (value: string) => changeDraft({ question: value });
  const setQuotedSelection = (value: string) => changeDraft({ selection: value });
  const scopedSlashPrompts = useMemo(() => {
    const scope = targetKind === "ebook" ? "ebook" : targetKind === "odob" ? "odob" : "course";
    const raw = question.startsWith("/") ? question.slice(1).trim().toLowerCase() : "";
    return slashPrompts.filter((p) => {
      if (p.scope !== "all" && p.scope !== scope) return false;
      if (!raw) return true;
      return (
        p.title.toLowerCase().includes(raw) ||
        (p.slash || "").toLowerCase().includes(raw) ||
        p.body.toLowerCase().includes(raw)
      );
    });
  }, [slashPrompts, targetKind, question]);
  const [chatBusy, setChatBusy] = useState(false);
  const [copiedTurnId, setCopiedTurnId] = useState<string | null>(null);
  const [savedTurnIds, setSavedTurnIds] = useState<Record<string, boolean>>({});
  // S-1: 随文读图开关 & 单条回答一键配图
  const [includeImages, setIncludeImages] = useState(true);
  const [turnImages, setTurnImages] = useState<Record<string, AiImageArtifact>>({});
  const [turnImageBusy, setTurnImageBusy] = useState<Record<string, boolean>>({});
  const [turnImageError, setTurnImageError] = useState<Record<string, string>>({});
  // S-3: 追问建议 & 多选存笔记
  const [followUpSuggestions, setFollowUpSuggestions] = useState<string[]>([]);
  const [multiSelectMode, setMultiSelectMode] = useState(false);
  const [selectedTurnIds, setSelectedTurnIds] = useState<Record<string, boolean>>({});
  const [mergingNotes, setMergingNotes] = useState(false);
  const [turnErrors, setTurnErrors] = useState<Record<string, string>>({});
  const chatAbortRef = useRef<AbortController | null>(null);
  // 新对话、切历史和切讲都会使旧的流与保存响应失效，即使仍是同一讲。
  const leaveConversation = useCallback(() => {
    conversationEpoch.current++;
    setShowMedia(false);
    chatAbortRef.current?.abort();
    chatAbortRef.current = null;
  }, []);
  const chatListRef = useRef<HTMLDivElement | null>(null);
  const chatInputRef = useRef<HTMLTextAreaElement | null>(null);

  // ── 视觉图解 & AI 讲解视频状态 ──
  const [imageGenBusy, setImageGenBusy] = useState(false);
  const [imageGenRatio, setImageGenRatio] = useState<ImageAspectRatio>("1:1");
  const [imageGenError, setImageGenError] = useState<string | null>(null);
  const lastImageReqRef = useRef<{ prompt: string; ratio?: ImageAspectRatio } | null>(null);

  const [videoPopoverOpen, setVideoPopoverOpen] = useState(false);
  const [videoQuickOpts, setVideoQuickOpts] = useState<VideoGenQuickOptions>({
    aspectRatio: DEFAULT_VIDEO_CONFIG.aspectRatio,
    durationSec: DEFAULT_VIDEO_CONFIG.durationSec,
    enableTts: DEFAULT_VIDEO_CONFIG.enableTts,
    showSubtitles: DEFAULT_VIDEO_CONFIG.showSubtitles,
    bilingualSubtitles: DEFAULT_VIDEO_CONFIG.bilingualSubtitles,
    secondLang: DEFAULT_VIDEO_CONFIG.secondLang,
    strategy: DEFAULT_VIDEO_CONFIG.strategy,
    styleId: DEFAULT_VIDEO_CONFIG.styleId || "auto",
    customStylePrompt: DEFAULT_VIDEO_CONFIG.customStylePrompt || "",
    bgm: DEFAULT_VIDEO_CONFIG.bgm || "none",
    promptHint: "",
  });
  const [videoOptsHydrated, setVideoOptsHydrated] = useState(false);
  const [runningVideoJob, setRunningVideoJob] = useState<AiVideoJob | null>(null);
  const [mediaError, setMediaError] = useState(false);
  const [mediaRetry, setMediaRetry] = useState(0);
  const [mediaHistory, setMediaHistory] = useState<ChatTurn[]>([]);
  const [showMedia, setShowMedia] = useState(false);
  const conversationEpoch = useRef(0);
  const mediaEpoch = useRef(0);
  const videoPollTimerRef = useRef<number | null>(null);
  const lastVideoPromptRef = useRef<string>("");
  const contextKeyRef = useRef<string>(contextKey);
  contextKeyRef.current = contextKey;
  const videoPopoverWrapRef = useRef<HTMLDivElement | null>(null);
  const slashPopoverRef = useRef<HTMLDivElement | null>(null);

  // ── 快捷新建笔记与行内编辑状态 ──
  const [quickNoteQuote, setQuickNoteQuote] = useState("");
  const [quickNoteText, setQuickNoteText] = useState("");
  const [quickNoteColor, setQuickNoteColor] = useState<HighlightColor>("amber");
  const [attachAudioAnchor, setAttachAudioAnchor] = useState(true);
  const [savingQuickNote, setSavingQuickNote] = useState(false);
  const [editingNoteId, setEditingNoteId] = useState<string | null>(null);
  const [editingNoteDraft, setEditingNoteDraft] = useState("");
  const quickNoteInputRef = useRef<HTMLTextAreaElement | null>(null);

  // 清理视频轮询定时器
  const stopVideoPoll = useCallback(() => {
    if (videoPollTimerRef.current !== null) {
      window.clearInterval(videoPollTimerRef.current);
      videoPollTimerRef.current = null;
    }
  }, []);

  // 切换单讲或电子书章节时同步缓存、拉取持久化会话并中止旧流/旧视频轮询；卸载时自动取消在途流式请求
  useEffect(() => {
    guideAbortRef.current?.abort();
    leaveConversation();
    stopVideoPoll();
    setRunningVideoJob(null);
    setImageGenBusy(false);
    setImageGenError(null);
    setTurnImages({});
    setTurnImageBusy({});
    setTurnImageError({});
    setFollowUpSuggestions([]);
    setMultiSelectMode(false);
    setSelectedTurnIds({});
    setTurnErrors({});
    setMediaHistory([]);
    mediaEpoch.current++;
    setGuideBusy(false);
    setChatBusy(false);
    setGuideError(null);
    setGuideSavedNote(false);
    setHistoryOpen(false);
    userTouchedThreadRef.current = drafts.has(JSON.stringify([contextKey, null]));
    setGuideText(contextKey ? guideCache.get(contextKey) || "" : "");

    const cachedTurns = contextKey ? chatCache.get(contextKey) : undefined;
    const cachedTid = contextKey ? threadIdCache.get(contextKey) || null : null;
    setTurns(cachedTurns || []);
    setActiveThreadId(cachedTid);
    activeThreadIdRef.current = cachedTid;
    setThreads([]);

    let alive = true;
    if (contextKey) {
      void api
        .aiThreads({ kind: threadKind, targetKey: contextKey, limit: 20 })
        .then((res) => {
          if (!alive || contextKeyRef.current !== contextKey) return;
          const list = Array.isArray(res?.threads) ? res.threads : [];
          setThreads(list);
          if ((!cachedTurns || cachedTurns.length === 0) && !userTouchedThreadRef.current && list.length > 0) {
            const latest = list[0];
            const hydrated = threadMessagesToTurns(latest);
            setActiveThreadId(latest.id);
            activeThreadIdRef.current = latest.id;
            threadIdCache.set(contextKey, latest.id);
            setTurns(hydrated);
            chatCache.set(contextKey, hydrated);
          }
        })
        .catch(() => {
          // 持久化查询失败静默降级至内存态
        });
    }

    return () => {
      alive = false;
      guideAbortRef.current?.abort();
      guideAbortRef.current = null;
      mediaEpoch.current++;
      stopVideoPoll();
      leaveConversation();
    };
  }, [contextKey, threadKind, isEbook, stopVideoPoll]);

  useEffect(() => {
    return () => stopVideoPoll();
  }, [stopVideoPoll]);

  // 首次打开视频配置浮层时读取默认视频设置
  const openVideoPopover = useCallback(() => {
    setVideoPopoverOpen((v) => !v);
    if (!videoOptsHydrated) {
      setVideoOptsHydrated(true);
      void api
        .aiVideoConfig()
        .then((cfg) => {
          setVideoQuickOpts((prev) => ({
            ...prev,
            aspectRatio: cfg.aspectRatio || prev.aspectRatio,
            durationSec: cfg.durationSec || prev.durationSec,
            enableTts: typeof cfg.enableTts === "boolean" ? cfg.enableTts : prev.enableTts,
            showSubtitles:
              typeof cfg.showSubtitles === "boolean" ? cfg.showSubtitles : prev.showSubtitles,
            bilingualSubtitles:
              typeof cfg.bilingualSubtitles === "boolean"
                ? cfg.bilingualSubtitles
                : prev.bilingualSubtitles,
            secondLang: cfg.secondLang || prev.secondLang,
            strategy: cfg.strategy || prev.strategy,
            styleId: cfg.styleId || prev.styleId || "auto",
            customStylePrompt:
              typeof cfg.customStylePrompt === "string"
                ? cfg.customStylePrompt
                : prev.customStylePrompt || "",
            bgm: cfg.bgm || prev.bgm || "none",
          }));
        })
        .catch(() => {});
    }
  }, [videoOptsHydrated]);

  const scrollChatBottom = useCallback(() => {
    const doScroll = () => {
      if (chatListRef.current) {
        chatListRef.current.scrollTop = chatListRef.current.scrollHeight;
      }
    };
    window.requestAnimationFrame(doScroll);
    window.setTimeout(doScroll, 180);
  }, []);

  // 点击外部或按 Esc 关闭视频配置浮层、/指令 浮层与历史会话弹层
  useEffect(() => {
    if (!videoPopoverOpen && !slashMenuOpen && !historyOpen) return;
    const onMouseDown = (e: MouseEvent) => {
      const target = e.target as Node | null;
      if (!target) return;
      if (videoPopoverOpen && videoPopoverWrapRef.current && !videoPopoverWrapRef.current.contains(target)) {
        setVideoPopoverOpen(false);
      }
      if (slashMenuOpen && slashPopoverRef.current && !slashPopoverRef.current.contains(target)) {
        setSlashMenuOpen(false);
      }
      if (historyOpen && historyPopoverWrapRef.current && !historyPopoverWrapRef.current.contains(target)) {
        setHistoryOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        if (videoPopoverOpen) setVideoPopoverOpen(false);
        if (slashMenuOpen) setSlashMenuOpen(false);
        if (historyOpen) setHistoryOpen(false);
      }
    };
    document.addEventListener("mousedown", onMouseDown);
    window.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onMouseDown);
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [videoPopoverOpen, slashMenuOpen, historyOpen]);

  // 接收来自正文或电子书选文的「问 AI」草稿
  useEffect(() => {
    if (!aiSelectionDraft) return;
    userTouchedThreadRef.current = true;
    const key = JSON.stringify([contextKey, activeThreadIdRef.current]);
    drafts.set(key, { question: aiSelectionDraft.question || drafts.get(key)?.question || "", selection: aiSelectionDraft.selection });
    refreshDraft(n => n + 1);
    clearAiSelectionDraft();
    if (!document.querySelector('[aria-modal="true"]')) chatInputRef.current?.focus();
  }, [aiSelectionDraft, clearAiSelectionDraft, contextKey, drafts]);

  // 接收来自电子书选文的「记笔记」草稿
  useEffect(() => {
    if (!noteSelectionDraft) return;
    setQuickNoteQuote(noteSelectionDraft.selection);
    clearNoteSelectionDraft();
    window.setTimeout(() => quickNoteInputRef.current?.focus(), 40);
  }, [noteSelectionDraft, clearNoteSelectionDraft]);

  const eliteBlocks = useMemo(() => {
    if (isEbook || !detail) return [];
    return detail.blocks
      .map((b, index) => ({ block: b, index }))
      .filter((x) => x.block.type === "elite" && x.block.text.trim());
  }, [isEbook, detail]);

  const lessonImageCount = useMemo(() => {
    if (isEbook || !detail) return 0;
    return detail.blocks.filter((b) => b.type === "image").length;
  }, [isEbook, detail]);

  const sortedHighlights = useMemo(() => {
    return [...activeHighlights].sort((a, b) => {
      if (a.blockIndex < 0 || b.blockIndex < 0) {
        return b.createdAt - a.createdAt;
      }
      return a.blockIndex !== b.blockIndex ? a.blockIndex - b.blockIndex : a.startOffset - b.startOffset;
    });
  }, [activeHighlights]);

  const liveAudioSeconds = useMemo(() => {
    if (isEbook || !detail || !playerLesson) return -1;
    if (
      playerLesson.enid === detail.lesson.enid &&
      playerLesson.kind === detail.lesson.kind &&
      (playerPlaying || playerCurrentTime > 0)
    ) {
      return Math.floor(playerCurrentTime);
    }
    return -1;
  }, [isEbook, detail, playerLesson, playerPlaying, playerCurrentTime]);

  // 通用写入本地 highlights 表方法（支持课程单讲与电子书自由笔记/AI 回答/导读收录）
  const persistHighlightRecord = async (opts: {
    text: string;
    note?: string;
    blockIndex?: number;
    endOffset?: number;
    color?: HighlightColor;
    isQuote?: boolean;
    audioTime?: number;
    successToast?: string;
  }): Promise<Highlight | null> => {
    if (!hasContext) return null;
    const cleanText = opts.text.trim();
    if (!cleanText) return null;
    const lessonEnidVal = isEbook
      ? ebookContext!.chapterId || ebookContext!.enid
      : detail!.lesson.enid;
    const lessonKindVal = isEbook ? ("ebook" as const) : detail!.lesson.kind;
    try {
      const created = await api.createHighlight({
        productEnid,
        productTitle,
        lessonEnid: lessonEnidVal,
        lessonKind: lessonKindVal,
        lessonTitle: itemTitle,
        author,
        blockIndex: opts.blockIndex ?? -1,
        startOffset: 0,
        endOffset: opts.endOffset ?? 0,
        text: cleanText,
        note: (opts.note || "").trim(),
        audioTime: opts.audioTime ?? -1,
        color: opts.color || "amber",
        isQuote: Boolean(opts.isQuote),
      });
      upsertLocalHighlight(created);
      if (opts.successToast) toast(opts.successToast, "success");
      return created;
    } catch (e) {
      toast((e as Error).message || "保存笔记失败", "error");
      return null;
    }
  };

  // 生成 AI 导读（SSE 流式）
  const runAiGuide = async (refresh = false) => {
    if (!hasContext || guideBusy) return;
    const ctrl = new AbortController();
    guideAbortRef.current = ctrl;
    setGuideBusy(true);
    setGuideError(null);
    setGuideSavedNote(false);
    setGuideText("");
    try {
      const full = await api.aiGuide(
        {
          targetKind,
          lessonKind: isEbook ? "course" : detail!.lesson.kind,
          lessonEnid: isEbook ? ebookContext!.enid : detail!.lesson.enid,
          chapterId: isEbook ? ebookContext!.chapterId : undefined,
          title: productTitle && itemTitle ? `${productTitle} · ${itemTitle}` : itemTitle,
          contextText: isEbook ? effectiveContextText : undefined,
          providerId: activeGuideEngine.providerId || undefined,
          model: activeGuideEngine.model || undefined,
          refresh,
        },
        (_delta, acc) => {
          if (!ctrl.signal.aborted) setGuideText(acc);
        },
        ctrl.signal,
      );
      if (ctrl.signal.aborted) return;
      setGuideText(full);
      if (contextKey) guideCache.set(contextKey, full);
    } catch (e) {
      if (guideAbortRef.current !== ctrl) return;
      setGuideText("");
      if ((e as Error).name !== "AbortError") {
        setGuideError((e as Error).message || "导读生成失败，请检查 AI 模型设置");
      }
    } finally {
      if (guideAbortRef.current === ctrl) {
        guideAbortRef.current = null;
        if (ctrl.signal.aborted) setGuideText("");
        setGuideBusy(false);
      }
    }
  };

  // 持久化当前伴读对话到 SQLite ai_threads（失败静默降级）
  const persistThreadTurns = useCallback(
    async (
      finalTurns: ChatTurn[],
      meta: {
        key: string;
        kind: string;
        prodEnid: string;
        fallbackTitle: string;
        threadId: string | null;
        request: AbortController;
      },
    ) => {
      if (!meta.key) return;
      const messages = turnsToThreadMessages(finalTurns);
      if (messages.length === 0) return;
      const productEnids = meta.prodEnid ? [meta.prodEnid] : [];
      try {
        if (meta.threadId) {
          const updated = await api.updateAiThread(meta.threadId, {
            messages,
            productEnids,
          });
          if (updated?.id && contextKeyRef.current === meta.key) {
            setThreads((prev) => [updated, ...prev.filter((x) => x.id !== updated.id)]);
          }
        } else {
          const created = await api.saveAiThread({
            kind: meta.kind,
            targetKey: meta.key,
            title: deriveThreadTitle(finalTurns, meta.fallbackTitle),
            messages,
            productEnids,
          });
          if (created?.id) {
            if (contextKeyRef.current !== meta.key) return;
            setThreads((prev) => [created, ...prev.filter((x) => x.id !== created.id)]);
            if (chatAbortRef.current !== meta.request) return;
            const unsavedKey = JSON.stringify([meta.key, null]);
            const pending = drafts.get(unsavedKey);
            if (pending) {
              drafts.set(JSON.stringify([meta.key, created.id]), pending);
              drafts.delete(unsavedKey);
            }
            threadIdCache.set(meta.key, created.id);
            setActiveThreadId(created.id);
            activeThreadIdRef.current = created.id;
          }
        }
      } catch {
        // 保存失败静默降级，不中断伴读体验
      }
    },
    [],
  );

  // 开启新对话（清空当前消息并解除旧线程绑定）
  const handleStartNewThread = useCallback(() => {
    drafts.delete(JSON.stringify([contextKey, null]));
    refreshDraft(n => n + 1);
    leaveConversation();
    userTouchedThreadRef.current = true;
    setChatBusy(false);
    setTurns([]);
    setActiveThreadId(null);
    activeThreadIdRef.current = null;
    setHistoryOpen(false);
    setFollowUpSuggestions([]);
    setMultiSelectMode(false);
    setSelectedTurnIds({});
    setTurnErrors({});
    if (contextKey) {
      chatCache.delete(contextKey);
      threadIdCache.delete(contextKey);
    }
  }, [contextKey]);

  // 切换到指定历史会话
  const handleSelectThread = useCallback(
    async (thread: AiThread) => {
      leaveConversation();
      userTouchedThreadRef.current = true;
      setChatBusy(false);
      setHistoryOpen(false);
      setActiveThreadId(thread.id);
      activeThreadIdRef.current = thread.id;
      if (contextKey) threadIdCache.set(contextKey, thread.id);

      let source = thread;
      if (!Array.isArray(thread.messages) || thread.messages.length === 0) {
        try {
          const full = await api.aiThread(thread.id);
          if (full?.id) source = full;
        } catch {
          // 静默降级使用列表项
        }
      }
      if (activeThreadIdRef.current !== thread.id) return;
      const hydrated = threadMessagesToTurns(source);
      setTurns(hydrated);
      if (contextKey) chatCache.set(contextKey, hydrated);
    },
    [contextKey],
  );

  // 删除指定历史会话
  const handleDeleteThread = useCallback(
    async (e: React.MouseEvent, threadId: string) => {
      e.stopPropagation();
      try {
        await api.deleteAiThread(threadId);
      } catch {
        toast("删除会话失败", "error");
        return;
      }
      drafts.delete(JSON.stringify([contextKey, threadId]));
      setThreads((prev) => prev.filter((x) => x.id !== threadId));
      if (activeThreadIdRef.current === threadId) {
        leaveConversation();
        setChatBusy(false);
        userTouchedThreadRef.current = true;
        setActiveThreadId(null);
        activeThreadIdRef.current = null;
        setTurns([]);
        if (contextKey) {
          chatCache.delete(contextKey);
          threadIdCache.delete(contextKey);
        }
      }
    },
    [contextKey, toast],
  );

  // 发送多轮 AI 伴读提问（SSE 流式）
  const sendChat = async (overrideQuestion?: string) => {
    if (!hasContext || chatBusy) return;
    const q = (overrideQuestion ?? question).trim();
    if (!q) return;

    userTouchedThreadRef.current = true;
    const saveContextKey = contextKey;
    const saveThreadKind = threadKind;
    const saveProductEnid = productEnid;
    const saveItemTitle = itemTitle;
    const saveThreadId = activeThreadIdRef.current;

    const sel = quotedSelection.trim() || undefined;
    const history: ChatMessage[] = turns
      .filter((t) => !t.streaming && t.content.trim())
      .map((t) => ({
        role: t.role,
        content: t.selection ? `【引用原文】${t.selection}\n\n${t.content}` : t.content,
      }));

    const userTurn: ChatTurn = {
      id: `u_${Date.now()}`,
      role: "user",
      content: q,
      selection: sel,
    };
    const botId = `a_${Date.now()}`;
    const assistantTurn: ChatTurn = {
      id: botId,
      role: "assistant",
      content: "",
      questionForReply: q,
      selection: sel,
      modelLabel: activeChatEngine.label,
      streaming: true,
    };

    const nextTurns = [...turns, userTurn, assistantTurn];
    setTurns(nextTurns);
    if (!overrideQuestion) setQuestion("");
    setQuotedSelection("");

    const ctrl = new AbortController();
    chatAbortRef.current = ctrl;
    setChatBusy(true);
    setFollowUpSuggestions([]);
    setTurnErrors((prev) => {
      if (!prev[botId]) return prev;
      const next = { ...prev };
      delete next[botId];
      return next;
    });

    const scrollBottom = () => {
      window.requestAnimationFrame(() => {
        if (chatListRef.current) {
          chatListRef.current.scrollTop = chatListRef.current.scrollHeight;
        }
      });
    };
    scrollBottom();

    let capturedSources: ChatSourceRef[] | undefined;
    try {
      const full = await api.aiChat(
        {
          targetKind,
          lessonKind: isEbook ? "course" : detail!.lesson.kind,
          lessonEnid: isEbook ? ebookContext!.enid : detail!.lesson.enid,
          chapterId: isEbook ? ebookContext!.chapterId : undefined,
          title: productTitle && itemTitle ? `${productTitle} · ${itemTitle}` : itemTitle,
          contextText: isEbook ? effectiveContextText : undefined,
          providerId: activeChatEngine.providerId || undefined,
          model: activeChatEngine.model || undefined,
          question: q,
          selection: sel,
          history,
          includeImages: lessonImageCount > 0 && includeImages,
        },
        (_delta, acc) => {
          if (chatAbortRef.current !== ctrl) return;
          setTurns((cur) =>
            cur.map((t) =>
              t.id === botId
                ? { ...t, content: acc, streaming: true, sources: capturedSources ?? t.sources }
                : t,
            ),
          );
          scrollBottom();
        },
        ctrl.signal,
        (srcList) => {
          if (chatAbortRef.current !== ctrl) return;
          capturedSources = srcList;
          setTurns((cur) =>
            cur.map((t) => (t.id === botId ? { ...t, sources: srcList } : t)),
          );
        },
        (meta: AiChatDoneMeta) => {
          if (chatAbortRef.current !== ctrl) return;
          if (Array.isArray(meta.suggestions)) {
            setFollowUpSuggestions(
              meta.suggestions.filter((s) => typeof s === "string" && s.trim()).slice(0, 2),
            );
          }
        },
      );
      if (chatAbortRef.current !== ctrl) return;
      const finalizedTurns = nextTurns.map((t) =>
        t.id === botId
          ? { ...t, content: full, streaming: false, sources: capturedSources ?? t.sources }
          : t,
      );
      if (saveContextKey) chatCache.set(saveContextKey, finalizedTurns);
      if (contextKeyRef.current === saveContextKey) {
        setTurns(finalizedTurns);
      }
      // 当前会话保存结束后才允许追问，避免连续两轮各自创建新线程。
      await persistThreadTurns(finalizedTurns, {
        request: ctrl,
        key: saveContextKey,
        kind: saveThreadKind,
        prodEnid: saveProductEnid,
        fallbackTitle: saveItemTitle,
        threadId: saveThreadId,
      });
    } catch (e) {
      if (chatAbortRef.current !== ctrl) return;
      if (!overrideQuestion && !drafts.has(draftKey)) changeDraft({ question: q, selection: sel || "" });
      const aborted = (e as Error).name === "AbortError";
      const errText = (e as Error).message || "请检查 AI 模型或本机 Agent 状态";
      if (!aborted) {
        setTurnErrors((prev) => ({ ...prev, [botId]: errText }));
      }
      setTurns((cur) => {
        const fin = cur.map((t) =>
          t.id === botId
            ? {
                ...t,
                content: aborted
                  ? t.content || "（已停止生成）"
                  : `请求失败：${errText}`,
                streaming: false,
              }
            : t,
        );
        if (saveContextKey) chatCache.set(saveContextKey, fin);
        return fin;
      });
    } finally {
      if (chatAbortRef.current === ctrl) {
        chatAbortRef.current = null;
        setChatBusy(false);
      }
    }
  };

  const handleSaveTurnAsNote = async (turn: ChatTurn) => {
    const cleanBody = stripThinkingTags(turn.content);
    if (!cleanBody || savedTurnIds[turn.id]) return;
    const anchorQuote = turn.selection
      ? turn.selection
      : turn.questionForReply
        ? `AI 问答：${turn.questionForReply}`
        : `AI 伴读笔记 · ${itemTitle}`;
    const saved = await persistHighlightRecord({
      text: anchorQuote,
      note: cleanBody,
      blockIndex: -1,
      color: "indigo",
      isQuote: false,
      successToast: "已存入本地笔记（可在「笔记」标签查看）",
    });
    if (saved) {
      setSavedTurnIds((prev) => ({ ...prev, [turn.id]: true }));
    }
  };

  // S-1: 基于当前 AI 回答一键配图（不阻塞对话）
  const handleDrawFromTurn = async (turn: ChatTurn) => {
    if (turnImageBusy[turn.id] || !hasContext) return;
    const clean = stripThinkingTags(turn.content).replace(/\s+/g, " ").trim();
    if (!clean) return;
    const prompt = `将以下 AI 回答的核心结构与要点绘成清晰易懂的知识图解：\n${clean.slice(0, 600)}`;
    const capturedKey = contextKey;
    setTurnImageBusy((prev) => ({ ...prev, [turn.id]: true }));
    setTurnImageError((prev) => {
      const next = { ...prev };
      delete next[turn.id];
      return next;
    });
    try {
      const res = await api.generateAiImage({
        prompt,
        contextText: clean.slice(0, 2000),
        title: turn.questionForReply ? `图解 · ${turn.questionForReply.slice(0, 20)}` : itemTitle,
        targetKey: capturedKey,
      });
      if (contextKeyRef.current !== capturedKey) return;
      const art: AiImageArtifact = {
        ...res,
        url: apiUrl(res.url),
        aspectRatio: normalizeImageAspectRatio(res.aspectRatio || "1:1"),
      };
      setTurnImages((prev) => ({ ...prev, [turn.id]: art }));
      setMediaHistory((prev) => [
        {
          id: `a-img-${art.id}`,
          role: "assistant",
          content: `已生成配图：${art.title || itemTitle}`,
          imageArtifact: art,
        },
        ...prev.filter((t) => t.imageArtifact?.id !== art.id),
      ]);
      toast("配图已生成", "success");
    } catch (e) {
      if (contextKeyRef.current !== capturedKey) return;
      setTurnImageError((prev) => ({
        ...prev,
        [turn.id]: (e as Error).message || "配图生成失败",
      }));
    } finally {
      if (contextKeyRef.current === capturedKey) {
        setTurnImageBusy((prev) => ({ ...prev, [turn.id]: false }));
      }
    }
  };

  // S-3: 捕获当前课程上下文快照（防止合并存笔记期间切换课程导致错归属）
  const captureNoteTarget = () => {
    if (!hasContext) return null;
    return {
      key: contextKey,
      productEnid,
      productTitle,
      lessonEnid: isEbook ? ebookContext!.chapterId || ebookContext!.enid : detail!.lesson.enid,
      lessonKind: (isEbook ? "ebook" : detail!.lesson.kind) as "course" | "odob" | "ebook",
      lessonTitle: itemTitle,
      author,
    };
  };

  const selectedAssistantTurns = useMemo(
    () =>
      turns.filter(
        (t) =>
          t.role === "assistant" &&
          !t.streaming &&
          !t.imageArtifact &&
          !t.videoArtifact &&
          t.content.trim() &&
          selectedTurnIds[t.id],
      ),
    [turns, selectedTurnIds],
  );

  const handleBatchSaveSeparately = async () => {
    const snap = captureNoteTarget();
    if (!snap || selectedAssistantTurns.length === 0 || mergingNotes) return;
    setMergingNotes(true);
    let okCount = 0;
    try {
      for (const turn of selectedAssistantTurns) {
        const cleanBody = stripThinkingTags(turn.content);
        if (!cleanBody) continue;
        const anchorQuote = turn.selection
          ? turn.selection
          : turn.questionForReply
            ? `AI 问答：${turn.questionForReply}`
            : `AI 伴读笔记 · ${snap.lessonTitle}`;
        const created = await api.createHighlight({
          productEnid: snap.productEnid,
          productTitle: snap.productTitle,
          lessonEnid: snap.lessonEnid,
          lessonKind: snap.lessonKind,
          lessonTitle: snap.lessonTitle,
          author: snap.author,
          blockIndex: -1,
          startOffset: 0,
          endOffset: 0,
          text: anchorQuote,
          note: cleanBody,
          audioTime: -1,
          color: "indigo",
          isQuote: false,
        });
        okCount += 1;
        if (contextKeyRef.current === snap.key) {
          upsertLocalHighlight(created);
          setSavedTurnIds((prev) => ({ ...prev, [turn.id]: true }));
        }
      }
      if (okCount > 0) {
        bumpHighlights();
        toast(`已逐条存入 ${okCount} 条笔记到《${snap.lessonTitle}》`, "success");
      }
      setMultiSelectMode(false);
      setSelectedTurnIds({});
    } catch (e) {
      toast((e as Error).message || "批量保存笔记失败", "error");
    } finally {
      setMergingNotes(false);
    }
  };

  const handleBatchMergeAndSave = async () => {
    const snap = captureNoteTarget();
    if (!snap || selectedAssistantTurns.length === 0 || mergingNotes) return;
    const items = selectedAssistantTurns
      .map((t) => ({
        question: t.questionForReply || undefined,
        answer: stripThinkingTags(t.content),
      }))
      .filter((it) => it.answer.trim());
    if (items.length === 0) return;

    setMergingNotes(true);
    try {
      const merged = await api.mergeNotes({
        title: `精选伴读笔记 · ${snap.lessonTitle}`,
        sourceTitle: snap.productTitle || snap.lessonTitle,
        items,
        providerId: activeGuideEngine.providerId || undefined,
        model: activeGuideEngine.model || undefined,
      });
      const created = await api.createHighlight({
        productEnid: snap.productEnid,
        productTitle: snap.productTitle,
        lessonEnid: snap.lessonEnid,
        lessonKind: snap.lessonKind,
        lessonTitle: snap.lessonTitle,
        author: snap.author,
        blockIndex: -1,
        startOffset: 0,
        endOffset: 0,
        text: `AI 提炼合并笔记（${items.length} 条问答）· ${snap.lessonTitle}`,
        note: merged.markdown,
        audioTime: -1,
        color: "celadon",
        isQuote: false,
      });
      if (contextKeyRef.current === snap.key) {
        upsertLocalHighlight(created);
        const savedPatch: Record<string, boolean> = {};
        for (const t of selectedAssistantTurns) savedPatch[t.id] = true;
        setSavedTurnIds((prev) => ({ ...prev, ...savedPatch }));
        setMultiSelectMode(false);
        setSelectedTurnIds({});
      } else {
        bumpHighlights();
      }
      toast(
        merged.isFallback
          ? `已合并存入 ${items.length} 条笔记（本地拼接）到《${snap.lessonTitle}》`
          : `已 AI 提炼合并存入《${snap.lessonTitle}》`,
        "success",
      );
    } catch (e) {
      toast((e as Error).message || "合并保存笔记失败", "error");
    } finally {
      setMergingNotes(false);
    }
  };

  const handleCopyTurn = async (turn: ChatTurn) => {
    const cleanBody = stripThinkingTags(turn.content);
    try {
      await navigator.clipboard.writeText(cleanBody);
      setCopiedTurnId(turn.id);
      toast("回答已复制到剪贴板", "success");
      window.setTimeout(() => {
        setCopiedTurnId((cur) => (cur === turn.id ? null : cur));
      }, 2000);
    } catch {
      toast("复制失败", "error");
    }
  };

  const handleSourceClick = (ref: ChatSourceRef) => {
    if (isEbook) {
      if (ebookContext?.enid) {
        navigate({
          view: "ebookReader",
          enid: ebookContext.enid,
          chapterId: ebookContext.chapterId || undefined,
        });
      }
      toast(`已定位引用 [${ref.id}] ${ref.label || ""}`.trim(), "info");
      return;
    }
    if (typeof ref.blockIndex === "number" && ref.blockIndex >= 0) {
      requestFocusBlock(ref.blockIndex);
      const targetEl = document.querySelector(`[data-block="${ref.blockIndex}"]`) as HTMLElement | null;
      if (targetEl && typeof targetEl.scrollIntoView === "function") {
        targetEl.scrollIntoView({ behavior: "smooth", block: "center" });
      }
    }
  };

  const handleSeekAudioFromArtifact = (seconds: number) => {
    if (!isEbook && detail) {
      const isSame =
        playerLesson &&
        playerLesson.enid === detail.lesson.enid &&
        playerLesson.kind === detail.lesson.kind;
      if (isSame) {
        seek(seconds);
        play();
      } else {
        const tr = trackFromDetail(detail);
        if (tr) loadLesson(tr, { autoPlay: true, startAt: seconds });
        else seek(seconds);
      }
      return;
    }
    seek(seconds);
  };

  const handleCompareConnection = (c: BrainConnection) => {
    const titleText = [c.productTitle, c.lessonTitle].filter(Boolean).join(" · ") || "之前学过的内容";
    const quoteText = (c.quote || "").trim().slice(0, 120);
    const comparePrompt = `请先用一句话给出关联理由，并判断属于相互印证、观点冲突、认知演进、补充还是仅有主题重合。不要假设我读过延伸材料。请结合《${titleText}》摘录“${quoteText}”与当前这一讲做观点对照：有哪些共识、补充与分歧？`;
    void sendChat(comparePrompt);
  };

  const handleCreateQuickNote = async () => {
    const thought = quickNoteText.trim();
    const quote = quickNoteQuote.trim();
    if ((!thought && !quote) || savingQuickNote) return;
    setSavingQuickNote(true);
    try {
      const audioTime =
        !isEbook && attachAudioAnchor && liveAudioSeconds >= 0 ? liveAudioSeconds : -1;
      const saved = await persistHighlightRecord({
        text: quote || thought,
        note: quote ? thought : "",
        blockIndex: -1,
        color: quickNoteColor,
        isQuote: false,
        audioTime,
        successToast: isEbook ? "已记入本章笔记" : "已记入本讲笔记",
      });
      if (saved) {
        setQuickNoteText("");
        setQuickNoteQuote("");
      }
    } finally {
      setSavingQuickNote(false);
    }
  };

  const handleSaveEditedNote = async (h: Highlight) => {
    try {
      const updated = await api.updateHighlight(h.id, { note: editingNoteDraft.trim() });
      upsertLocalHighlight(updated);
      setEditingNoteId(null);
      toast("笔记已更新", "success");
    } catch (e) {
      toast((e as Error).message || "更新笔记失败", "error");
    }
  };

  const handleChangeHighlightColor = async (h: Highlight, color: HighlightColor) => {
    if (h.color === color) return;
    try {
      const updated = await api.updateHighlight(h.id, { color });
      upsertLocalHighlight(updated);
    } catch (e) {
      toast((e as Error).message || "切换颜色失败", "error");
    }
  };

  const handleExportMarkdown = () => {
    if (isMock) {
      const md = buildLocalMarkdownExport(sortedHighlights, productTitle, author);
      const blob = new Blob([md], { type: "text/markdown;charset=utf-8" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `${productTitle || "dedao-notes"}.md`;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      toast("已导出 Markdown 笔记", "success");
      return;
    }
    const url = api.exportMarkdownUrl(productEnid);
    const a = document.createElement("a");
    a.href = url;
    a.download = `${productTitle || "dedao-notes"}.md`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    toast("已开始导出 Markdown 笔记", "success");
  };

  const handleJumpPlay = (h: Highlight) => {
    if (!isEbook && h.blockIndex >= 0) {
      requestFocusBlock(h.blockIndex, h.id);
    }
    if (!isEbook && h.audioTime >= 0 && detail) {
      const isSame =
        playerLesson &&
        playerLesson.enid === detail.lesson.enid &&
        playerLesson.kind === detail.lesson.kind;
      if (isSame) {
        seek(h.audioTime);
        play();
      } else {
        const tr = trackFromDetail(detail);
        if (tr) loadLesson(tr, { autoPlay: true, startAt: h.audioTime });
      }
    }
  };

  // ── 1. 生成视觉图解 ──
  const handleGenerateVisualDiagram = async (
    overridePrompt?: string,
    overrideRatio?: ImageAspectRatio,
  ) => {
    if (!hasContext || imageGenBusy) return;
    const rawPrompt = (
      overridePrompt ||
      question.trim() ||
      (quotedSelection ? `将这段内容提炼为概念图解：${quotedSelection}` : "") ||
      `为《${itemTitle}》提炼一张核心逻辑与概念视觉图解`
    ).trim();
    const ratioToUse = overrideRatio || imageGenRatio;
    lastImageReqRef.current = { prompt: rawPrompt, ratio: ratioToUse };
    setImageGenError(null);
    const epoch = mediaEpoch.current;
    const conversation = conversationEpoch.current;
    setImageGenBusy(true);
    setImageGenRatio(ratioToUse);
    if (!overridePrompt && question.trim()) setQuestion("");

    const userId = `u-img-${Date.now()}`;
    const userTurn: ChatTurn = {
      id: userId,
      role: "user",
      content: `生成视觉图解：${rawPrompt}`,
      selection: quotedSelection.trim() || undefined,
    };
    setTurns((cur) => {
      const next = [...cur, userTurn];
      if (contextKey) chatCache.set(contextKey, next);
      return next;
    });
    if (quotedSelection) setQuotedSelection("");
    scrollChatBottom();

    try {
      const res = await api.generateAiImage({
        prompt: rawPrompt,
        contextText: effectiveContextText.slice(0, 8000),
        title: itemTitle,
        targetKey: contextKey,
        aspectRatio: overrideRatio,
      });
      if (epoch !== mediaEpoch.current) return;
      const resolvedArt: AiImageArtifact = {
        ...res,
        url: apiUrl(res.url),
        aspectRatio: normalizeImageAspectRatio(res.aspectRatio || ratioToUse),
      };
      const botTurn: ChatTurn = {
        id: `a-img-${Date.now()}`,
        role: "assistant",
        content: `已生成视觉图解：${resolvedArt.title || itemTitle}`,
        modelLabel: [resolvedArt.provider, resolvedArt.model].filter(Boolean).join(" · "),
        imageArtifact: resolvedArt,
      };
      setMediaHistory(prev => [botTurn, ...prev.filter(t => t.imageArtifact?.id !== res.id)]);
      const sameConversation = conversation === conversationEpoch.current;
      toast(
        sameConversation ? "视觉图解已生成" : "视觉图解已生成，可在「图解与视频」查看",
        "success",
      );
      if (!sameConversation) return;
      setTurns((cur) => {
        const next = [...cur, botTurn];
        if (contextKey) chatCache.set(contextKey, next);
        return next;
      });
      scrollChatBottom();
    } catch (e) {
      const msg = (e as Error).message || "生图失败，请检查生图配置";
      if (epoch !== mediaEpoch.current) return;
      setImageGenError(msg);
      toast(msg, "error");
    } finally {
      if (epoch === mediaEpoch.current) setImageGenBusy(false);
    }
  };

  const handleSaveImageAsNote = async (img: AiImageArtifact) => {
    await persistHighlightRecord({
      text: `AI 视觉图解 · ${img.title || itemTitle}`,
      note: `${img.prompt}\n\n图解链接：${new URL(img.url, window.location.href).pathname}`,
      blockIndex: -1,
      color: "celadon",
      successToast: "已将视觉图解存入本地笔记",
    });
  };

  // ── 2. 生成讲解视频（异步轮询四阶段进度） ──
  const normalizeVideoJobUrls = (job: AiVideoJob): AiVideoJob => ({
    ...job,
    videoUrl: job.videoUrl ? apiUrl(job.videoUrl) : undefined,
    posterUrl: job.posterUrl ? apiUrl(job.posterUrl) : undefined,
    previewHtmlUrl: job.previewHtmlUrl ? apiUrl(job.previewHtmlUrl) : undefined,
  });

  const handleCancelVideo = async (jobId: string) => {
    stopVideoPoll();
    setRunningVideoJob(null);
    try {
      await api.deleteAiVideoJob(jobId);
      toast("已取消视频生成", "info");
    } catch {
      // ignore cancel error
    }
  };

  const watchVideo = (jobId: string, pollContextKey: string, conversation?: number) => {
    stopVideoPoll();
    let pending = false;
    const current = () => videoPollTimerRef.current === timer && contextKeyRef.current === pollContextKey;
    const timer = window.setInterval(async () => {
      if (pending) return;
      pending = true;
      try {
        const latest = await api.aiVideoJob(jobId);
        if (!current()) return;
        const job = normalizeVideoJobUrls(latest);
        if (job.status === "done") {
          stopVideoPoll();
          setRunningVideoJob(null);
          const turn: ChatTurn = {
            id: "a-vid-" + job.id,
            role: "assistant",
            content: `已生成讲解视频：《${job.title}》`,
            videoArtifact: job,
          };
          setMediaHistory(prev => [turn, ...prev.filter(t => t.videoArtifact?.id !== job.id)]);
          const sameConversation = conversation === conversationEpoch.current;
          toast(
            sameConversation ? turn.content : "视频讲解已生成，可在「图解与视频」查看",
            "success",
          );
          if (!sameConversation) return;
          setTurns(cur => {
            const next = [...cur, turn];
            chatCache.set(pollContextKey, next);
            return next;
          });
          scrollChatBottom();
        } else if (job.status === "cancelled") {
          stopVideoPoll();
          setRunningVideoJob(null);
        } else {
          if (job.status === "error") {
            stopVideoPoll();
            toast(job.error || "视频生成失败", "error");
          }
          setRunningVideoJob(job);
        }
      } catch (err) {
        if (!current()) return;
        stopVideoPoll();
        setRunningVideoJob(prev => prev && {
          ...prev, status: "error", error: (err as Error).message || "查询视频进度失败",
        });
      } finally {
        pending = false;
      }
    }, 800);
    videoPollTimerRef.current = timer;
  };

  useEffect(() => {
    if (!contextKey) return;
    let alive = true;
    setMediaError(false);
    const mediaFailed = () => { if (alive) setMediaError(true); };
    void api.aiImageList?.(contextKey).then(({ images }) => {
      if (!alive) return;
      if (!Array.isArray(images) || images.some(item => !item?.id)) return mediaFailed();
      setMediaHistory(prev => [...prev, ...images.filter(img => !prev.some(t => t.imageArtifact?.id === img.id)).map((img): ChatTurn => ({
        id: "img-" + img.id, role: "assistant", content: img.title || "视觉图解",
        imageArtifact: { ...img, url: apiUrl(img.url) },
      }))]);
    }).catch(mediaFailed);
    void api.aiVideoList?.(contextKey).then(({ videos }) => {
      if (!alive) return;
      if (!Array.isArray(videos) || videos.some(item => !item?.id)) return mediaFailed();
      setMediaHistory(prev => [...prev, ...videos.filter(v => v.status === "done" && !prev.some(t => t.videoArtifact?.id === v.id)).map((v): ChatTurn => ({
        id: "vid-" + v.id, role: "assistant", content: v.title, videoArtifact: normalizeVideoJobUrls(v),
      }))]);
      const pending = videos.find(v => !["done","error","cancelled"].includes(v.status));
      if (pending && videoPollTimerRef.current === null) {
        setRunningVideoJob(normalizeVideoJobUrls(pending));
        watchVideo(pending.id, contextKey);
      }
    }).catch(mediaFailed);
    return () => { alive = false; };
  }, [contextKey, mediaRetry]);

  const handleReuseVideo = async (req: VideoReuseReq) => {
    const epoch = mediaEpoch.current;
    const conversation = conversationEpoch.current;
    if (!hasContext) return;
    const reused = await sipApi.reuseVideo(req);
    if (epoch !== mediaEpoch.current) return;
    const normalized = normalizeVideoJobUrls(reused);
    setRunningVideoJob(normalized);
    scrollChatBottom();
    watchVideo(normalized.id, contextKey, conversation);
    toast(
      req.mode === "restyle"
        ? "已启动换风格重绘任务"
        : req.mode === "reshoot"
          ? "已启动单镜重做任务"
          : "已启动换画幅重构任务",
      "info",
    );
  };

  const renderMedia = (t: ChatTurn) =>
    t.imageArtifact ? (
      <AiImageArtifactCard
        image={t.imageArtifact}
        onSaveAsNote={handleSaveImageAsNote}
        onRedrawWithRatio={(img, nextRatio) =>
          void handleGenerateVisualDiagram(img.prompt, nextRatio)
        }
        onTurnIntoVideo={(img) => {
          setVideoQuickOpts((prev) => ({
            ...prev,
            promptHint: img.prompt || img.title || "",
          }));
          openVideoPopover();
        }}
      />
    ) : t.videoArtifact ? (
      <AiVideoArtifactCard
        job={t.videoArtifact}
        onReveal={async (p) => {
          await api.reveal(p);
        }}
        onRegenerate={() => void handleStartVideoGen()}
        onReuse={handleReuseVideo}
      />
    ) : null;

  const handleStartVideoGen = async (overridePrompt?: string) => {
    const epoch = mediaEpoch.current;
    const conversation = conversationEpoch.current;
    if (!hasContext) return;
    if (runningVideoJob && runningVideoJob.status !== "done" && runningVideoJob.status !== "error") {
      toast("当前内容正在制作讲解视频，请稍候", "info");
      return;
    }

    setVideoPopoverOpen(false);
    const promptText = (
      overridePrompt ??
      videoQuickOpts.promptHint.trim() ??
      question.trim()
    ).trim();
    lastVideoPromptRef.current = promptText;

    const userTurn: ChatTurn = {
      id: `u-vid-${Date.now()}`,
      role: "user",
      content: promptText
        ? `生成讲解视频（${videoQuickOpts.aspectRatio} · ${videoQuickOpts.durationSec}s）：${promptText}`
        : `为《${itemTitle}》生成讲解视频（${videoQuickOpts.aspectRatio} · ${videoQuickOpts.durationSec}s）`,
    };
    setTurns((cur) => {
      const next = [...cur, userTurn];
      if (contextKey) chatCache.set(contextKey, next);
      return next;
    });
    scrollChatBottom();

    try {
      const started = await api.generateAiVideo({
        targetKind,
        targetId,
        title: itemTitle,
        sourceTitle: productTitle || itemTitle,
        author,
        contextText: effectiveContextText.slice(0, 12000),
        prompt: promptText || undefined,
        aspectRatio: videoQuickOpts.aspectRatio,
        durationSec: videoQuickOpts.durationSec,
        enableTts: videoQuickOpts.enableTts,
        showSubtitles: videoQuickOpts.showSubtitles,
        bilingualSubtitles: videoQuickOpts.bilingualSubtitles,
        secondLang: videoQuickOpts.secondLang,
        strategy: videoQuickOpts.strategy,
        styleId: videoQuickOpts.styleId && videoQuickOpts.styleId !== "auto" ? videoQuickOpts.styleId : undefined,
        customStylePrompt: videoQuickOpts.customStylePrompt?.trim() || undefined,
        bgm: videoQuickOpts.bgm && videoQuickOpts.bgm !== "none" ? videoQuickOpts.bgm : undefined,
      });

      if (epoch !== mediaEpoch.current) return;
      const jobId = started.jobId;
      const initialJob: AiVideoJob = normalizeVideoJobUrls(
        started.job || {
          id: jobId,
          status: "queued",
          progress: 6,
          stageLabel: "正在启动创意导演与分镜规划…",
          title: itemTitle,
          aspectRatio: videoQuickOpts.aspectRatio,
          durationSec: videoQuickOpts.durationSec,
        },
      );
      setRunningVideoJob(initialJob);
      scrollChatBottom();

      watchVideo(jobId, contextKey, conversation);
    } catch (e) {
      if (epoch !== mediaEpoch.current) return;
      const msg = (e as Error).message || "视频生成启动失败";
      setRunningVideoJob({
        id: `vid-err-${Date.now()}`,
        status: "error",
        progress: 0,
        title: itemTitle,
        aspectRatio: videoQuickOpts.aspectRatio,
        durationSec: videoQuickOpts.durationSec,
        error: msg,
      });
      toast(msg, "error");
    }
  };

  const handleClose = () => {
    if (onClose) onClose();
    else setCompanionOpen(false);
  };

  if (!companionOpen) return null;

  return (
    <>
      <Splitter
        testId={isEbook ? "ebook-companion-splitter" : "lesson-companion-splitter"}
        value={companionWidth}
        min={340}
        max={440}
        defaultValue={380}
        edge="left"
        onChange={setCompanionWidth}
      />

      <aside
        className="dd-companion"
        data-testid="companion-panel"
        style={{ width: companionWidth, minWidth: companionWidth, maxWidth: companionWidth }}
      >
        {/* 48px 顶栏：四个清爽下划线 Tab（对话 | 卡片 | 导读 | 笔记）+ 关闭 */}
        <div className="dd-companion-topbar wails-drag">
          <div className="dd-companion-tabs wails-no-drag" role="tablist" aria-label="伴读工作台标签">
            {(
              [
                { id: "ai", label: "对话" },
                { id: "cards", label: "卡片" },
                { id: "guide", label: "导读" },
                { id: "notes", label: "笔记", count: activeHighlights.length },
              ] as { id: CompanionTab; label: string; count?: number }[]
            ).map((t) => (
              <button
                key={t.id}
                type="button"
                role="tab"
                aria-selected={tab === t.id}
                data-testid={`companion-tab-${t.id}`}
                className={`dd-companion-tab ${tab === t.id ? "is-active" : ""}`}
                onClick={() => setTab(t.id)}
              >
                <span>{t.label}</span>
                {t.count && t.count > 0 ? (
                  <span className="dd-companion-tab-badge">{t.count}</span>
                ) : null}
              </button>
            ))}
          </div>

          <div style={{ display: "flex", alignItems: "center", gap: 4 }} className="wails-no-drag">
            {hasContext && (
              <button
                type="button"
                data-testid="companion-feynman-btn"
                className="sip-btn sip-btn--ghost sip-btn--sm"
                title="考考我 · 费曼主动回忆检验"
                onClick={() => setFeynmanOpen(true)}
                style={{ padding: "0 7px", gap: 4 }}
              >
                <Brain size={13} style={{ color: "var(--accent)" }} />
                <span>考考我</span>
              </button>
            )}
            <button
              type="button"
              data-testid="companion-close-btn"
              className="sip-btn sip-btn--ghost sip-btn--icon"
              aria-label="收起伴读栏"
              title="收起伴读栏"
              onClick={handleClose}
            >
              <X size={14} />
            </button>
          </div>
        </div>

        {!hasContext ? (
          <div
            className="dd-companion-body"
            style={{ justifyContent: "center", alignItems: "center", textAlign: "center" }}
          >
            <Compass size={26} style={{ color: "var(--muted)", opacity: 0.6 }} />
            <div style={{ fontSize: 13, color: "var(--muted)", lineHeight: 1.6 }}>
              打开任意课程单讲、听书或电子书章节后，这里提供 AI 伴读对话、3:4 知识卡片组生成、重点导读与随手笔记。
            </div>
          </div>
        ) : tab === "ai" ? (
          /* ═══════════════════════ 标签一：对话（AI 伴读问答） ═══════════════════════ */
          <div className="dd-chat-wrap">
            {turns.length>0 && !chatBusy && <ReadingTools title="伴读问答" text={()=>turns.map(t=>(t.role==="user"?"提问":"回答")+"　"+t.content).join("\n\n")} />}
            {/* 伴读会话顶栏：新对话 & 历史会话 */}
            <div className="dd-chat-thread-bar" ref={historyPopoverWrapRef}>
              <span className="dd-chat-thread-current" title={threads.find((x) => x.id === activeThreadId)?.title || "当前新对话"}>
                {threads.find((x) => x.id === activeThreadId)?.title || "新对话"}
              </span>
              <div className="dd-chat-thread-actions">
                {turns.some((t) => t.role === "assistant" && !t.streaming && !t.imageArtifact && !t.videoArtifact && t.content.trim()) && (
                  <button
                    type="button"
                    data-testid="ai-multi-select-toggle"
                    className={`dd-chat-thread-btn ${multiSelectMode ? "is-open" : ""}`}
                    title="多选多条 AI 回答逐条或合并存入笔记"
                    onClick={() => {
                      setMultiSelectMode((v) => !v);
                      setSelectedTurnIds({});
                    }}
                  >
                    <BookmarkPlus size={12} />
                    <span>{multiSelectMode ? "退出多选" : "多选存笔记"}</span>
                  </button>
                )}
                <button
                  type="button"
                  data-testid="ai-thread-history-btn"
                  className={`dd-chat-thread-btn ${historyOpen ? "is-open" : ""}`}
                  title="查看本讲/本章历史会话"
                  onClick={() => setHistoryOpen((v) => !v)}
                >
                  <Clock size={12} />
                  <span>历史会话</span>
                  {threads.length > 0 ? <span className="dd-chat-thread-count">{threads.length}</span> : null}
                </button>
                <button
                  type="button"
                  data-testid="ai-new-thread-btn"
                  className="dd-chat-thread-btn"
                  title="开启新对话"
                  onClick={handleStartNewThread}
                >
                  <Plus size={12.5} />
                  <span>新对话</span>
                </button>
              </div>

              {historyOpen ? (
                <div className="dd-chat-history-popover" data-testid="ai-thread-history-popover">
                  {threads.length === 0 ? (
                    <div className="dd-chat-history-empty">暂无历史会话</div>
                  ) : (
                    threads.map((th) => {
                      const isActive = th.id === activeThreadId;
                      return (
                        <div
                          key={th.id}
                          data-testid={`ai-thread-item-${th.id}`}
                          className={`dd-chat-history-item ${isActive ? "is-active" : ""}`}
                          role="button"
                          tabIndex={0}
                          onClick={() => void handleSelectThread(th)}
                          onKeyDown={(e) => {
                            if (e.key === "Enter" || e.key === " ") {
                              e.preventDefault();
                              void handleSelectThread(th);
                            }
                          }}
                        >
                          <div className="dd-chat-history-main">
                            <span className="dd-chat-history-title">{th.title || "未命名对话"}</span>
                            <span className="dd-chat-history-time">
                              {formatThreadTime(th.updatedAt || th.createdAt)}
                            </span>
                          </div>
                          <button
                            type="button"
                            data-testid={`ai-thread-delete-${th.id}`}
                            className="dd-chat-history-del"
                            aria-label="删除会话"
                            title="删除会话"
                            onClick={(e) => void handleDeleteThread(e, th.id)}
                          >
                            <Trash2 size={12} />
                          </button>
                        </div>
                      );
                    })
                  )}
                </div>
              ) : null}
            </div>

            {!aiReady && !isMock ? (
              <div style={{ padding: "12px 13px 0" }}>
                <div className="dd-section-card">
                  <div style={{ fontSize: 12.5, fontWeight: 600 }}>启用本机 AI Agent 或模型服务</div>
                  <div style={{ fontSize: 12, color: "var(--muted)", lineHeight: 1.55 }}>
                    可在左下角选择器直接选用已登录的本机 CLI Agent（如 Codex / Claude Code / Antigravity）或本地 Ollama，也可前往设置配置云端密钥。
                  </div>
                  <button
                    type="button"
                    data-testid="ai-goto-settings"
                    className="sip-btn sip-btn--secondary sip-btn--sm"
                    style={{ alignSelf: "flex-start" }}
                    onClick={() => navigate({ view: "settings", tab: "ai" })}
                  >
                    <SettingsIcon size={12.5} /> 前往 AI 模型与路由设置
                  </button>
                </div>
              </div>
            ) : null}

            {mediaError && (
              <button type="button" className="dd-chat-thread-btn" onClick={() => setMediaRetry(n => n + 1)}>
                媒体历史加载失败，点击重试
              </button>
            )}
            {mediaHistory.length > 0 && (
              <div style={{ maxHeight: "45%", overflowY: "auto", padding: "4px 12px" }}>
                <button type="button" className="dd-chat-thread-btn" data-testid="ai-media-history"
                  aria-expanded={showMedia} onClick={() => setShowMedia(open => !open)}>
                  <ImageIcon size={13} /> {showMedia ? "收起" : "查看"}图解与视频（{mediaHistory.length}）
                </button>
                {showMedia && mediaHistory.map(t => <div key={t.id}>{renderMedia(t)}</div>)}
              </div>
            )}
            <div ref={chatListRef} className="dd-chat-list" data-testid="ai-chat-list">
              {turns.length === 0 ? (
                <div className="dd-chat-empty">
                  <div
                    style={{
                      display: "flex",
                      alignItems: "flex-start",
                      gap: 7,
                      fontSize: 12.5,
                      color: "var(--muted)",
                      lineHeight: 1.55,
                    }}
                  >
                    <Feather size={14} style={{ color: "var(--accent)", marginTop: 2, flexShrink: 0 }} />
                    <span>
                      围绕《{itemTitle}》自由追问，或在{isEbook ? "书页" : "正文"}中划选句子引用提问：
                    </span>
                  </div>

                  <div className="dd-quick-prompts" data-testid="ai-quick-prompts">
                    {QUICK_PROMPTS.map((p, idx) => (
                      <button
                        key={p}
                        type="button"
                        data-testid={`ai-quick-prompt-${idx}`}
                        className="dd-prompt-chip"
                        disabled={isEbook && Boolean(ebookContext?.loadingPages) && !effectiveContextText}
                        onClick={() => void sendChat(QUICK_PROMPT_EXPANSIONS[p] || p)}
                      >
                        {p}
                      </button>
                    ))}
                  </div>
                </div>
              ) : (
                turns.map((t) => (
                  <div
                    key={t.id}
                    data-testid={`ai-chat-turn-${t.role}`}
                    className={`dd-chat-msg ${t.role === "user" ? "is-user" : "is-assistant"}`}
                  >
                    {t.role === "user" && t.selection ? (
                      <div
                        style={{
                          fontSize: 11.5,
                          color: "var(--muted)",
                          fontFamily: "var(--font-serif)",
                          paddingBottom: 6,
                          borderBottom: "1px solid var(--border)",
                        }}
                      >
                        「{t.selection}」
                      </div>
                    ) : null}

                    {t.role === "assistant" ? (
                      t.imageArtifact || t.videoArtifact ? renderMedia(t) : (
                      <>
                        {multiSelectMode && !t.streaming && t.content.trim() ? (
                          <label className="dd-chat-select-row">
                            <input
                              type="checkbox"
                              checked={Boolean(selectedTurnIds[t.id])}
                              onChange={(e) =>
                                setSelectedTurnIds((prev) => ({
                                  ...prev,
                                  [t.id]: e.target.checked,
                                }))
                              }
                            />
                            <span>选中此条回答</span>
                          </label>
                        ) : null}
                        <MarkdownBody
                          content={t.content}
                          streaming={t.streaming}
                          sources={t.sources}
                          onSourceClick={handleSourceClick}
                          onSeekAudio={handleSeekAudioFromArtifact}
                        />
                        {turnErrors[t.id] ? (() => {
                          const guidance = classifyAiError(turnErrors[t.id], "ai");
                          return guidance ? (
                            <div className="dd-chat-err-cta-row">
                              <button
                                type="button"
                                className="sip-btn sip-btn--secondary sip-btn--sm"
                                data-testid="ai-turn-error-cta"
                                onClick={() => navigate({ view: "settings", tab: guidance.section })}
                              >
                                <SettingsIcon size={12} /> {guidance.ctaLabel}
                              </button>
                            </div>
                          ) : null;
                        })() : null}
                        {!t.streaming && t.content.trim() ? (
                          <div className="dd-chat-answer-actions">
                            <div style={{ display: "inline-flex", alignItems: "center", gap: 2, flexWrap: "wrap" }}>
                              <button
                                type="button"
                                data-testid="ai-answer-copy-btn"
                                className={`dd-chat-action-btn ${copiedTurnId === t.id ? "is-done" : ""}`}
                                onClick={() => void handleCopyTurn(t)}
                              >
                                {copiedTurnId === t.id ? <Check size={11.5} /> : <Copy size={11.5} />}
                                <span>{copiedTurnId === t.id ? "已复制" : "复制"}</span>
                              </button>

                              <button
                                type="button"
                                data-testid="ai-answer-save-note-btn"
                                className={`dd-chat-action-btn ${savedTurnIds[t.id] ? "is-done" : ""}`}
                                onClick={() => void handleSaveTurnAsNote(t)}
                              >
                                {savedTurnIds[t.id] ? <Check size={11.5} /> : <BookmarkPlus size={11.5} />}
                                <span>{savedTurnIds[t.id] ? "已存笔记" : "存为笔记"}</span>
                              </button>

                              <button
                                type="button"
                                data-testid="ai-answer-draw-btn"
                                className="dd-chat-action-btn"
                                disabled={Boolean(turnImageBusy[t.id])}
                                onClick={() => void handleDrawFromTurn(t)}
                              >
                                {turnImageBusy[t.id] ? (
                                  <Loader2 size={11.5} className="sip-spin" />
                                ) : (
                                  <Sparkles size={11.5} />
                                )}
                                <span>{turnImageBusy[t.id] ? "配图中…" : "一键配图"}</span>
                              </button>

                              <button
                                type="button"
                                data-testid="ai-answer-poster-btn"
                                className="dd-chat-action-btn"
                                onClick={() =>
                                  openPoster({
                                    text: stripMarkdownForPoster(t.content),
                                    productTitle,
                                    lessonTitle: itemTitle,
                                    author: author ? `${author} · AI 伴读提炼` : "AI 伴读提炼",
                                  })
                                }
                              >
                                <ImageIcon size={11.5} />
                                <span>做金句海报</span>
                              </button>
                            </div>

                            {t.modelLabel ? (
                              <span
                                style={{
                                  fontSize: 10.5,
                                  fontFamily: "var(--font-mono)",
                                  color: "var(--muted)",
                                  overflow: "hidden",
                                  textOverflow: "ellipsis",
                                  whiteSpace: "nowrap",
                                  maxWidth: 110,
                                }}
                                title={t.modelLabel}
                              >
                                {t.modelLabel}
                              </span>
                            ) : null}
                          </div>
                        ) : null}
                        {turnImageError[t.id] ? (() => {
                          const imgGuidance = classifyAiError(turnImageError[t.id], "image");
                          return (
                            <div className="dd-chat-inline-img-err">
                              <span>{turnImageError[t.id]}</span>
                              {imgGuidance ? (
                                <button
                                  type="button"
                                  className="sip-btn sip-btn--secondary sip-btn--sm"
                                  onClick={() => navigate({ view: "settings", tab: imgGuidance.section })}
                                >
                                  <SettingsIcon size={11.5} /> {imgGuidance.ctaLabel}
                                </button>
                              ) : null}
                            </div>
                          );
                        })() : null}
                        {turnImages[t.id] ? (
                          <div className="dd-chat-inline-img-wrap" data-testid={`ai-turn-image-${t.id}`}>
                            <AiImageArtifactCard
                              image={turnImages[t.id]}
                              onSaveAsNote={handleSaveImageAsNote}
                              onRedrawWithRatio={(img, nextRatio) =>
                                void handleGenerateVisualDiagram(img.prompt, nextRatio)
                              }
                            />
                            <div style={{ display: "flex", justifyContent: "flex-end", marginTop: 4 }}>
                              <button
                                type="button"
                                className="dd-chat-action-btn"
                                onClick={async () => {
                                  try {
                                    await copyImageToClipboard(turnImages[t.id].url);
                                    toast("配图已复制到剪贴板", "success");
                                  } catch (err) {
                                    toast((err as Error).message || "复制图片失败", "error");
                                  }
                                }}
                              >
                                <Copy size={11} />
                                <span>复制图片</span>
                              </button>
                            </div>
                          </div>
                        ) : null}
                      </>
                      )
                    ) : (
                      <div>{t.content}</div>
                    )}
                  </div>
                ))
              )}

              {imageGenBusy ? (
                <ImageGenProgressCard aspectRatio={imageGenRatio} />
              ) : null}

              {imageGenError ? (() => {
                const imgGuidance = classifyAiError(imageGenError, "image");
                return (
                  <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                    <ImageGenErrorCard
                      message={imageGenError}
                      onRetry={() => {
                        const last = lastImageReqRef.current;
                        if (last) void handleGenerateVisualDiagram(last.prompt, last.ratio);
                      }}
                      onDismiss={() => setImageGenError(null)}
                    />
                    {imgGuidance ? (
                      <button
                        type="button"
                        className="sip-btn sip-btn--secondary sip-btn--sm"
                        style={{ alignSelf: "flex-start" }}
                        onClick={() => navigate({ view: "settings", tab: imgGuidance.section })}
                      >
                        <SettingsIcon size={12} /> {imgGuidance.ctaLabel}
                      </button>
                    ) : null}
                  </div>
                );
              })() : null}

              {runningVideoJob ? (
                <AiVideoArtifactCard
                  job={runningVideoJob}
                  onCancel={(id) => void handleCancelVideo(id)}
                  onRetry={() => {
                    setRunningVideoJob(null);
                    void handleStartVideoGen(lastVideoPromptRef.current);
                  }}
                  onDismiss={() => setRunningVideoJob(null)}
                />
              ) : null}
            </div>

            {videoPopoverOpen ? (
              <div ref={videoPopoverWrapRef}>
                <VideoGenPopover
                  options={videoQuickOpts}
                  onChange={(patch) => setVideoQuickOpts((prev) => ({ ...prev, ...patch }))}
                  onGenerate={() => void handleStartVideoGen()}
                  onClose={() => setVideoPopoverOpen(false)}
                  busy={Boolean(
                    runningVideoJob &&
                      runningVideoJob.status !== "done" &&
                      runningVideoJob.status !== "error",
                  )}
                />
              </div>
            ) : null}

            <div className="dd-chat-compose" style={{ position: "relative" }}>
              {/* S-3 多选存笔记操作条 */}
              {multiSelectMode ? (
                <div className="dd-chat-multiselect-bar" data-testid="ai-multiselect-bar">
                  <span style={{ fontSize: 12, color: "var(--muted)" }}>
                    已选 {selectedAssistantTurns.length} 条
                  </span>
                  <div style={{ display: "inline-flex", alignItems: "center", gap: 6, flexWrap: "wrap" }}>
                    <button
                      type="button"
                      className="sip-btn sip-btn--secondary sip-btn--sm"
                      disabled={mergingNotes || selectedAssistantTurns.length === 0}
                      onClick={() => void handleBatchSaveSeparately()}
                      data-testid="ai-batch-save-sep"
                    >
                      逐条存笔记
                    </button>
                    <button
                      type="button"
                      className="sip-btn sip-btn--primary sip-btn--sm"
                      disabled={mergingNotes || selectedAssistantTurns.length === 0}
                      onClick={() => void handleBatchMergeAndSave()}
                      data-testid="ai-batch-merge-save"
                    >
                      {mergingNotes ? "合并中…" : "AI 提炼合并存笔记"}
                    </button>
                  </div>
                </div>
              ) : null}

              {/* S-3 追问建议胶囊（最多 2 条，点击或 Tab 填入） */}
              {!chatBusy && followUpSuggestions.length > 0 ? (
                <div className="dd-chat-suggestions" data-testid="ai-followup-suggestions">
                  {followUpSuggestions.slice(0, 2).map((sg, idx) => (
                    <button
                      key={`${idx}-${sg}`}
                      type="button"
                      className="dd-prompt-chip"
                      data-testid={`ai-suggestion-pill-${idx}`}
                      title="点击或按 Tab 填入输入框"
                      onClick={() => {
                        userTouchedThreadRef.current = true;
                        setQuestion(sg);
                        chatInputRef.current?.focus();
                      }}
                    >
                      {sg}
                    </button>
                  ))}
                </div>
              ) : null}

              {/* 关联旧知折叠卡 */}
              {connections.length > 0 && (
                <div
                  ref={connectionsCardRef}
                  data-testid="companion-connections-card"
                  style={{
                    marginBottom: 8,
                    borderRadius: 9,
                    border: "1px solid var(--border)",
                    background: "var(--list)",
                    overflow: "hidden",
                  }}
                >
                  <button
                    type="button"
                    onClick={() => setConnectionsOpen((v) => !v)}
                    style={{
                      width: "100%",
                      padding: "7px 10px",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "space-between",
                      fontSize: 12,
                      fontWeight: 600,
                      color: "var(--ink)",
                    }}
                  >
                    <span style={{ display: "inline-flex", alignItems: "center", gap: 5 }}>
                      <Link2 size={12.5} style={{ color: "var(--accent)" }} />
                      <span>关联旧知（{connections.length}）</span>
                    </span>
                    {connectionsOpen ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
                  </button>
                  {connectionsOpen && (
                    <div style={{ borderTop: "1px solid var(--border)", maxHeight: 168, overflowY: "auto" }}>
                      {connections.map((c) => {
                        const isEbookConn =
                          c.kind === "ebook" || c.kind === "ebook_note" || c.lessonKind === "ebook";
                        const labelParts = [c.productTitle, c.lessonTitle].filter(Boolean);
                        return (
                          <div key={c.id} className="dd-conn-row">
                            <button
                              type="button"
                              data-testid={`companion-connection-${c.id}`}
                              className="dd-conn-main"
                              onClick={() => {
                                if (isEbookConn) {
                                  const targetEnid = c.productEnid || c.lessonEnid;
                                  const chapterId =
                                    c.lessonEnid && c.lessonEnid !== targetEnid ? c.lessonEnid : undefined;
                                  navigate(
                                    chapterId
                                      ? { view: "ebookReader", enid: targetEnid, chapterId }
                                      : { view: "ebookReader", enid: targetEnid },
                                  );
                                  return;
                                }
                                navigate({
                                  view: "lesson",
                                  kind: c.lessonKind === "odob" ? "odob" : "course",
                                  enid: c.lessonEnid,
                                  productEnid: c.productEnid,
                                  blockIndex: typeof c.blockIndex === "number" ? c.blockIndex : undefined,
                                });
                              }}
                            >
                              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 6, fontSize: 11.5, color: "var(--muted)" }}>
                                <span style={{ display: "inline-flex", alignItems: "center", gap: 4, minWidth: 0, overflow: "hidden" }}>
                                  {isEbookConn ? <BookOpen size={11} style={{ flexShrink: 0, color: "var(--muted)" }} /> : null}
                                  <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                                    {c.memory || "相关资料"} · {labelParts.join(" · ")}
                                  </span>
                                </span>
                                <ArrowUpRight size={11.5} style={{ flexShrink: 0, color: "var(--accent)" }} />
                              </div>
                              <div style={{ fontSize: 12, color: "var(--ink)", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                                {c.quote}
                              </div>
                              <div style={{fontSize:11,color:"var(--muted)",whiteSpace:"normal"}}>
                                {c.studiedAt ? new Date(c.studiedAt*1000).toLocaleDateString()+" · " : ""}
                                {c.note || c.matchedTerms?.slice(0,3).join(" · ")}
                              </div>
                            </button>
                            <button
                              type="button"
                              data-testid={`companion-connection-compare-${c.id}`}
                              className="dd-conn-compare-btn"
                              disabled={chatBusy}
                              title="结合这条旧知与当前内容做观点对照"
                              onClick={() => handleCompareConnection(c)}
                            >
                              对照追问
                            </button>
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              )}

              {/* / 快捷指令浮层 */}
              {(slashMenuOpen || question.startsWith("/")) && scopedSlashPrompts.length > 0 && (
                <div
                  ref={slashPopoverRef}
                  data-testid="companion-slash-popover"
                  style={{
                    position: "absolute",
                    left: 10,
                    right: 10,
                    bottom: "calc(100% + 4px)",
                    zIndex: 40,
                    maxHeight: 220,
                    overflowY: "auto",
                    borderRadius: 10,
                    border: "1px solid var(--border)",
                    background: "var(--paper)",
                    boxShadow: "0 10px 28px rgba(0, 0, 0, 0.16)",
                    padding: 5,
                    display: "flex",
                    flexDirection: "column",
                    gap: 2,
                  }}
                >
                  {scopedSlashPrompts.map((sp) => (
                    <button
                      key={sp.id}
                      type="button"
                      onClick={() => {
                        setSlashMenuOpen(false);
                        setQuestion(sp.body);
                        chatInputRef.current?.focus();
                      }}
                      style={{
                        width: "100%",
                        textAlign: "left",
                        padding: "7px 9px",
                        borderRadius: 7,
                        display: "flex",
                        flexDirection: "column",
                        gap: 2,
                      }}
                      onMouseEnter={(e) => {
                        e.currentTarget.style.background = "var(--list)";
                      }}
                      onMouseLeave={(e) => {
                        e.currentTarget.style.background = "transparent";
                      }}
                    >
                      <div style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 12.5, fontWeight: 600, color: "var(--ink)" }}>
                        {sp.slash && <span style={{ fontFamily: "var(--font-mono)", color: "var(--accent)" }}>/{sp.slash}</span>}
                        <span>{sp.title}</span>
                      </div>
                      <div style={{ fontSize: 11.5, color: "var(--muted)", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                        {sp.body}
                      </div>
                    </button>
                  ))}
                </div>
              )}

              {quotedSelection ? (
                <div className="dd-chat-quote" data-testid="ai-chat-quote-card">
                  <div className="dd-chat-quote-text">引用：「{quotedSelection}」</div>
                  <button
                    type="button"
                    data-testid="ai-remove-quote-btn"
                    className="sip-btn sip-btn--ghost sip-btn--icon sip-btn--sm"
                    aria-label="移除引用"
                    onClick={() => setQuotedSelection("")}
                  >
                    <X size={12} />
                  </button>
                </div>
              ) : null}

              <div className="dd-chat-composer-box">
                <textarea
                  ref={chatInputRef}
                  data-testid="ai-chat-input"
                  className="dd-chat-textarea"
                  rows={2}
                  placeholder={`围绕《${itemTitle}》提问（Enter 发送，Shift+Enter 换行）…`}
                  value={question}
                  onChange={(e) => { userTouchedThreadRef.current = true; setQuestion(e.target.value); }}
                  onKeyDown={(e) => {
                    if (
                      e.key === "Tab" &&
                      !e.shiftKey &&
                      !question.trim() &&
                      followUpSuggestions.length > 0
                    ) {
                      e.preventDefault();
                      userTouchedThreadRef.current = true;
                      setQuestion(followUpSuggestions[0]);
                      return;
                    }
                    if (
                      e.key === "Enter" &&
                      !e.shiftKey &&
                      !e.nativeEvent.isComposing &&
                      e.keyCode !== 229
                    ) {
                      e.preventDefault();
                      void sendChat();
                    }
                  }}
                />

                <div className="dd-chat-composer-foot">
                  <div style={{ display: "inline-flex", alignItems: "center", gap: 4, flexWrap: "wrap" }}>
                    <ChatModelPicker />
                    {lessonImageCount > 0 ? (
                      <button
                        type="button"
                        data-testid="ai-vision-toggle"
                        className={`dd-chat-action-btn ${includeImages ? "is-done" : ""}`}
                        aria-pressed={includeImages}
                        title="开启后将本讲正文配图一并附带给支持视觉的 AI 模型"
                        onClick={() => setIncludeImages((v) => !v)}
                      >
                        <ImageIcon size={12} style={{ color: includeImages ? "var(--accent)" : "var(--muted)" }} />
                        <span>随文读图 · {lessonImageCount}</span>
                      </button>
                    ) : null}
                    <button
                      type="button"
                      data-testid="ai-slash-prompts-btn"
                      className={`dd-chat-action-btn ${slashMenuOpen ? "is-done" : ""}`}
                      title="插入自定义 / 快捷指令"
                      onClick={() => setSlashMenuOpen((v) => !v)}
                    >
                      <Zap size={12} style={{ color: "var(--accent)" }} />
                      <span>/指令</span>
                    </button>
                    <button
                      type="button"
                      data-testid="ai-gen-image-btn"
                      className="dd-chat-action-btn"
                      title="基于当前内容或提问生成概念视觉图解"
                      disabled={imageGenBusy}
                      onClick={() => void handleGenerateVisualDiagram()}
                    >
                      <ImageIcon size={12} style={{ color: "var(--accent)" }} />
                      <span>视觉图解</span>
                    </button>
                    <button
                      type="button"
                      data-testid="ai-gen-video-btn"
                      className={`dd-chat-action-btn ${videoPopoverOpen ? "is-done" : ""}`}
                      title="为当前课程/听书/电子书生成 AI 讲解视频（MP4）"
                      onClick={openVideoPopover}
                    >
                      <Clapperboard size={12} style={{ color: "var(--accent)" }} />
                      <span>讲解视频</span>
                    </button>
                  </div>

                  <div style={{ display: "inline-flex", alignItems: "center", gap: 5 }}>
                    <VoiceDictateButton
                      onTranscript={(t) => {
                        userTouchedThreadRef.current = true;
                        const cur = drafts.get(draftKey)?.question ?? "";
                        setQuestion(cur.trim() ? `${cur.trimEnd()} ${t}` : t);
                      }}
                      disabled={chatBusy}
                      size="sm"
                    />
                    {turns.length > 0 && !chatBusy ? (
                      <button
                        type="button"
                        className="sip-btn sip-btn--ghost sip-btn--sm"
                        title="清空当前对话"
                        onClick={handleStartNewThread}
                      >
                        <RotateCcw size={11.5} />
                      </button>
                    ) : null}

                    {chatBusy ? (
                      <button
                        type="button"
                        data-testid="ai-chat-stop"
                        className="sip-btn sip-btn--secondary sip-btn--sm"
                        title="停止回答"
                        onClick={() => chatAbortRef.current?.abort()}
                      >
                        <Square size={11.5} /> 停止
                      </button>
                    ) : (
                      <button
                        type="button"
                        data-testid="ai-chat-send"
                        className="sip-btn sip-btn--primary sip-btn--sm"
                        title="发送"
                        disabled={!question.trim()}
                        onClick={() => void sendChat()}
                      >
                        <Send size={12} /> 发送
                      </button>
                    )}
                  </div>
                </div>
              </div>
            </div>
          </div>
        ) : tab === "cards" ? (
          /* ═══════════════════════ 标签二：卡片（3:4 知识卡片生成） ═══════════════════════ */
          <div style={{ display: "flex", flexDirection: "column", flex: 1, minHeight: 0 }}>
            <div
              style={{
                padding: "9px 13px",
                borderBottom: "1px solid var(--border)",
                background: "var(--list)",
                display: "flex",
                alignItems: "center",
                justifyContent: "space-between",
                gap: 8,
                flexShrink: 0,
              }}
            >
              <span style={{ fontSize: 11.5, color: "var(--muted)" }}>
                也可将本{isEbook ? "章" : "讲"}做成带配音与字幕的讲解短视频
              </span>
              <button
                type="button"
                data-testid="cards-gen-video-btn"
                className="sip-btn sip-btn--secondary sip-btn--sm"
                onClick={() => {
                  setTab("ai");
                  openVideoPopover();
                }}
              >
                <Clapperboard size={12} style={{ color: "var(--accent)" }} />
                <span>生成讲解视频</span>
              </button>
            </div>
            <CardDeckPanel
              targetKind={targetKind}
              targetId={targetId}
              title={itemTitle}
              sourceTitle={productTitle}
              author={author}
              contextText={effectiveContextText}
            />
          </div>
        ) : tab === "guide" ? (
          /* ═══════════════════════ 标签三：导读（重点与 AI 导读） ═══════════════════════ */
          <div className="dd-companion-body">
            <section className="dd-section-card" data-testid="companion-guide-section">
              <div className="dd-section-head">
                <span className="dd-section-title">
                  <Sparkles size={13} style={{ color: "var(--accent)" }} />
                  <span>{isEbook ? "AI 本章导读" : "AI 本讲导读"}</span>
                </span>
                <div style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
                  {guideText && !guideBusy ? (
                    <button
                      type="button"
                      data-testid="guide-save-note-btn"
                      className="sip-btn sip-btn--ghost sip-btn--sm"
                      disabled={guideSavedNote}
                      onClick={async () => {
                        const saved = await persistHighlightRecord({
                          text: `AI 导读 · 《${itemTitle}》`,
                          note: guideText,
                          blockIndex: -1,
                          color: "celadon",
                          successToast: "已将导读存入本地笔记",
                        });
                        if (saved) setGuideSavedNote(true);
                      }}
                    >
                      {guideSavedNote ? <Check size={12} /> : <BookmarkPlus size={12} />}
                      <span>{guideSavedNote ? "已存笔记" : "存为笔记"}</span>
                    </button>
                  ) : null}

                  {guideBusy ? (
                    <button
                      type="button"
                      className="sip-btn sip-btn--ghost sip-btn--sm"
                      onClick={() => guideAbortRef.current?.abort()}
                    >
                      <Square size={11} /> 停止
                    </button>
                  ) : guideText ? (
                    <button
                      type="button"
                      className="sip-btn sip-btn--ghost sip-btn--sm"
                      onClick={() => void runAiGuide(true)}
                    >
                      <RefreshCw size={12} /> 重新生成
                    </button>
                  ) : null}
                </div>
              </div>

              {guideText && !guideBusy && <ReadingTools title="学习导读" text={guideText} />}
              {guideText || guideBusy ? (
                <MarkdownBody content={guideText} streaming={guideBusy} />
              ) : (
                <div style={{ display: "flex", flexDirection: "column", gap: 9 }}>
                  {guideError ? (() => {
                    const guideGuidance = classifyAiError(guideError, "ai");
                    return (
                      <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                        <div style={{ fontSize: 12, color: "var(--hl-crimson-line)" }}>{guideError}</div>
                        {guideGuidance ? (
                          <button
                            type="button"
                            className="sip-btn sip-btn--secondary sip-btn--sm"
                            style={{ alignSelf: "flex-start" }}
                            onClick={() => navigate({ view: "settings", tab: guideGuidance.section })}
                          >
                            <SettingsIcon size={12} /> {guideGuidance.ctaLabel}
                          </button>
                        ) : null}
                      </div>
                    );
                  })() : (
                    <div style={{ fontSize: 12.5, color: "var(--muted)", lineHeight: 1.58 }}>
                      一键提炼《{itemTitle}》的核心论点、结构脉络与行动建议（使用 {activeGuideEngine.label}）。
                    </div>
                  )}
                  <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                    <button
                      type="button"
                      data-testid="generate-ai-guide"
                      className="sip-btn sip-btn--primary"
                      disabled={isEbook && !effectiveContextText.trim()}
                      onClick={() => void runAiGuide(false)}
                    >
                      <Sparkles size={13} /> {isEbook ? "生成本章导读" : "生成 AI 导读"}
                    </button>
                    {!aiReady && !isMock ? (
                      <button
                        type="button"
                        className="sip-btn sip-btn--secondary"
                        onClick={() => navigate({ view: "settings", tab: "ai" })}
                      >
                        <SettingsIcon size={12.5} /> AI 设置
                      </button>
                    ) : null}
                  </div>
                </div>
              )}
            </section>

            {isEbook ? (
              <section className="dd-section-card">
                <div className="dd-section-head">
                  <span className="dd-section-title">
                    <BookOpen size={13} /> 当前章节脉络摘录
                  </span>
                  <span style={{ fontSize: 11, fontFamily: "var(--font-mono)", color: "var(--muted)" }}>
                    {effectiveContextText ? `已提取 ${effectiveContextText.length} 字` : "等待书页加载"}
                  </span>
                </div>
                {!effectiveContextText.trim() ? (
                  <div style={{ fontSize: 12.5, color: "var(--muted)" }}>
                    正在从当前章节矢量 SVG 书页提取正文文本…
                  </div>
                ) : (
                  effectiveContextText
                    .split(/\n+/)
                    .map((line) => line.trim())
                    .filter((line) => line.length >= 18)
                    .slice(0, 4)
                    .map((para, idx) => (
                      <div key={idx} className="dd-elite-item">
                        <div>{para.length > 140 ? `${para.slice(0, 140)}…` : para}</div>
                        <div className="dd-elite-item-actions">
                          <button
                            type="button"
                            className="sip-btn sip-btn--ghost sip-btn--sm"
                            onClick={() => {
                              setQuotedSelection(para.slice(0, 220));
                              setTab("ai");
                            }}
                          >
                            问 AI
                          </button>
                          <button
                            type="button"
                            className="sip-btn sip-btn--ghost sip-btn--sm"
                            onClick={() =>
                              openPoster({
                                text: para.slice(0, 180),
                                productTitle,
                                lessonTitle: itemTitle,
                                author,
                              })
                            }
                          >
                            海报
                          </button>
                        </div>
                      </div>
                    ))
                )}
              </section>
            ) : (
              <section className="dd-section-card">
                <div className="dd-section-head">
                  <span className="dd-section-title">本讲划重点（{eliteBlocks.length}）</span>
                </div>
                {eliteBlocks.length === 0 ? (
                  <div style={{ fontSize: 12.5, color: "var(--muted)" }}>本讲暂无官方划重点段落。</div>
                ) : (
                  eliteBlocks.map(({ block, index }) => {
                    const cleanText = block.text.replace(/^划重点[：:]\s*/, "");
                    return (
                      <div key={index} className="dd-elite-item">
                        <div
                          role="button"
                          tabIndex={0}
                          style={{ cursor: "pointer" }}
                          title="点击定位到正文段落"
                          onClick={() => requestFocusBlock(index)}
                          onKeyDown={(e) => e.key === "Enter" && requestFocusBlock(index)}
                        >
                          {cleanText}
                        </div>
                        <div className="dd-elite-item-actions">
                          <button
                            type="button"
                            className="sip-btn sip-btn--ghost sip-btn--sm"
                            onClick={() =>
                              void persistHighlightRecord({
                                text: block.text,
                                blockIndex: index,
                                endOffset: runeLength(block.text),
                                isQuote: true,
                                successToast: "已收录到金句库",
                              })
                            }
                          >
                            <BookmarkPlus size={12} /> 收金句
                          </button>
                          <button
                            type="button"
                            className="sip-btn sip-btn--ghost sip-btn--sm"
                            onClick={() =>
                              openPoster({
                                text: cleanText,
                                productTitle,
                                lessonTitle: itemTitle,
                                author,
                              })
                            }
                          >
                            海报
                          </button>
                        </div>
                      </div>
                    );
                  })
                )}
              </section>
            )}
          </div>
        ) : (
          /* ═══════════════════════ 标签四：笔记（新建自由笔记 + 划线 + 书摘/留言） ═══════════════════════ */
          <div className="dd-companion-body">
            {/* 顶部「+ 记一条笔记」快捷输入区（无需强制先在正文划词） */}
            <section className="dd-quick-note-box" data-testid="quick-note-composer">
              <div className="dd-section-head">
                <span className="dd-section-title" style={{ color: "var(--ink)" }}>
                  <Plus size={13.5} style={{ color: "var(--accent)" }} />
                  <span>记一条笔记</span>
                </span>

                {isEbook ? (
                  <span
                    style={{
                      fontSize: 11,
                      color: "var(--muted)",
                      maxWidth: 180,
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                    title={itemTitle}
                  >
                    {itemTitle}
                  </span>
                ) : liveAudioSeconds >= 0 ? (
                  <button
                    type="button"
                    className={`dd-ai-pill ${attachAudioAnchor ? "is-ready" : ""}`}
                    onClick={() => setAttachAudioAnchor((v) => !v)}
                    title="点击切换是否附带当前音频秒数锚点"
                  >
                    <Clock size={10.5} />
                    <span>{attachAudioAnchor ? fmtDuration(liveAudioSeconds) : "不附时间"}</span>
                  </button>
                ) : null}
              </div>

              {quickNoteQuote ? (
                <div className="dd-chat-quote">
                  <div className="dd-chat-quote-text">摘录：「{quickNoteQuote}」</div>
                  <button
                    type="button"
                    className="sip-btn sip-btn--ghost sip-btn--icon sip-btn--sm"
                    onClick={() => setQuickNoteQuote("")}
                  >
                    <X size={11.5} />
                  </button>
                </div>
              ) : null}

              <textarea
                ref={quickNoteInputRef}
                data-testid="quick-note-input"
                className="dd-quick-note-textarea"
                rows={2}
                placeholder={
                  isEbook
                    ? `随手记下读《${itemTitle}》的想法或摘录（${formatShortcut("Enter")} 保存）…`
                    : `无需先在正文划词，随手记下启发、疑问或行动项（${formatShortcut("Enter")} 保存）…`
                }
                value={quickNoteText}
                onChange={(e) => setQuickNoteText(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
                    e.preventDefault();
                    void handleCreateQuickNote();
                  }
                }}
              />

              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
                <div style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                  {HIGHLIGHT_COLORS.map((c) => (
                    <button
                      key={c.id}
                      type="button"
                      title={c.label}
                      onClick={() => setQuickNoteColor(c.id)}
                      style={{
                        width: 13,
                        height: 13,
                        borderRadius: "50%",
                        background: c.dotVar,
                        opacity: quickNoteColor === c.id ? 1 : 0.36,
                        outline: quickNoteColor === c.id ? "2px solid var(--ink)" : "none",
                        outlineOffset: 1,
                      }}
                    />
                  ))}
                </div>

                <button
                  type="button"
                  data-testid="quick-note-submit"
                  className="sip-btn sip-btn--primary sip-btn--sm"
                  disabled={savingQuickNote || (!quickNoteText.trim() && !quickNoteQuote.trim())}
                  onClick={() => void handleCreateQuickNote()}
                >
                  保存笔记
                </button>
              </div>
            </section>

            {/* 本讲 / 本书个人笔记与划线 */}
            <section className="dd-section-card" data-testid="companion-local-notes">
              <div className="dd-section-head">
                <span className="dd-section-title">
                  {isEbook ? "本书个人笔记" : "本讲笔记与划线"}（{sortedHighlights.length}）
                </span>
                {sortedHighlights.length > 0 ? (
                  <button
                    type="button"
                    data-testid="notes-export-md-btn"
                    className="sip-btn sip-btn--ghost sip-btn--sm"
                    onClick={handleExportMarkdown}
                    title="导出为 Obsidian 友好 Markdown"
                  >
                    <Download size={11.5} /> 导出 MD
                  </button>
                ) : null}
              </div>

              {sortedHighlights.length === 0 ? (
                <div style={{ fontSize: 12.5, color: "var(--muted)", lineHeight: 1.55 }}>
                  上方可直接新建随手笔记，也可在阅读区划选句子或从 AI 对话一键「存为笔记」。
                </div>
              ) : (
                sortedHighlights.map((h) => {
                  const isFreeNote = h.blockIndex < 0;
                  const canJump = !isEbook && h.blockIndex >= 0;
                  const isEditing = editingNoteId === h.id;

                  return (
                    <div key={h.id} className="dd-note-card" data-testid="companion-note-item">
                      {isEbook && h.lessonTitle ? (
                        <div style={{ fontSize: 11, fontWeight: 500, color: "var(--accent)" }}>
                          {h.lessonTitle}
                        </div>
                      ) : null}

                      <div
                        className={`dd-note-quote ${canJump ? "is-clickable" : ""}`}
                        title={canJump ? "点击定位到正文段落" : undefined}
                        onClick={() => {
                          if (canJump) requestFocusBlock(h.blockIndex, h.id);
                        }}
                      >
                        {h.text}
                      </div>

                      {isEditing ? (
                        <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                          <textarea
                            value={editingNoteDraft}
                            onChange={(e) => setEditingNoteDraft(e.target.value)}
                            placeholder="补充你的想法…"
                            rows={2}
                            className="dd-quick-note-textarea"
                            autoFocus
                          />
                          <div style={{ display: "flex", justifyContent: "flex-end", gap: 5 }}>
                            <button
                              type="button"
                              className="sip-btn sip-btn--ghost sip-btn--sm"
                              onClick={() => setEditingNoteId(null)}
                            >
                              取消
                            </button>
                            <button
                              type="button"
                              className="sip-btn sip-btn--primary sip-btn--sm"
                              onClick={() => void handleSaveEditedNote(h)}
                            >
                              保存
                            </button>
                          </div>
                        </div>
                      ) : h.note ? (
                        <div className="dd-note-thought">
                          <MarkdownBody content={h.note} />
                        </div>
                      ) : null}

                      <div className="dd-note-foot">
                        <div style={{ display: "inline-flex", alignItems: "center", gap: 5 }}>
                          {HIGHLIGHT_COLORS.map((c) => (
                            <button
                              key={c.id}
                              type="button"
                              title={`改为${c.label}`}
                              className="dd-note-color-dot"
                              style={{
                                background: c.dotVar,
                                opacity: h.color === c.id ? 1 : 0.3,
                                transform: h.color === c.id ? "scale(1.1)" : "scale(0.92)",
                              }}
                              onClick={() => void handleChangeHighlightColor(h, c.id)}
                            />
                          ))}
                          {isFreeNote ? (
                            <span style={{ fontSize: 10.5, color: "var(--muted)", marginLeft: 3 }}>
                              笔记
                            </span>
                          ) : null}
                          {!isEbook && h.audioTime >= 0 ? (
                            <button
                              type="button"
                              className="sip-btn sip-btn--ghost sip-btn--sm"
                              style={{ height: 20, padding: "0 6px", color: "var(--accent)" }}
                              title="跳转到该音频位置播放"
                              onClick={() => handleJumpPlay(h)}
                            >
                              <Play size={10} /> {fmtDuration(h.audioTime)}
                            </button>
                          ) : null}
                        </div>

                        <div style={{ display: "inline-flex", alignItems: "center", gap: 3 }}>
                          <button
                            type="button"
                            data-testid={`note-edit-btn-${h.id}`}
                            className="sip-btn sip-btn--ghost sip-btn--icon"
                            style={{ width: 22, height: 22 }}
                            title="编辑想法"
                            onClick={() => {
                              setEditingNoteId(h.id);
                              setEditingNoteDraft(h.note || "");
                            }}
                          >
                            <Edit3 size={11.5} />
                          </button>
                          <button
                            type="button"
                            className="sip-btn sip-btn--ghost sip-btn--sm"
                            style={{ height: 22, padding: "0 6px" }}
                            onClick={() =>
                              openPoster({
                                text: h.text,
                                productTitle,
                                lessonTitle: h.lessonTitle || itemTitle,
                                author,
                                note: h.note,
                              })
                            }
                          >
                            海报
                          </button>
                          <button
                            type="button"
                            className="sip-btn sip-btn--ghost sip-btn--icon"
                            style={{ width: 22, height: 22 }}
                            title="删除笔记"
                            onClick={async () => {
                              try {
                                await api.deleteHighlight(h.id);
                                removeLocalHighlight(h.id);
                                toast("已删除笔记", "info");
                              } catch (e) {
                                toast((e as Error).message || "删除失败", "error");
                              }
                            }}
                          >
                            <Trash2 size={11.5} />
                          </button>
                        </div>
                      </div>
                    </div>
                  );
                })
              )}
            </section>

            {/* 电子书云端书摘 */}
            {isEbook && ebookCloudNotes.length > 0 ? (
              <section className="dd-section-card">
                <div className="dd-section-head">
                  <span className="dd-section-title">云端同步书摘（{ebookCloudNotes.length}）</span>
                </div>
                {ebookCloudNotes.map((n, idx) => (
                  <div key={idx} className="dd-note-card">
                    {n.chapterTitle ? (
                      <div style={{ fontSize: 11, color: "var(--accent)", fontWeight: 500 }}>
                        {n.chapterTitle}
                      </div>
                    ) : null}
                    <div className="dd-note-quote">{n.text}</div>
                    {n.note ? <div className="dd-note-thought">{n.note}</div> : null}
                    <div style={{ display: "flex", justifyContent: "flex-end", gap: 4 }}>
                      <button
                        type="button"
                        className="sip-btn sip-btn--ghost sip-btn--sm"
                        onClick={() =>
                          void persistHighlightRecord({
                            text: n.text,
                            note: n.note,
                            isQuote: true,
                            successToast: "已转存至本地知识库",
                          })
                        }
                      >
                        <BookmarkPlus size={12} /> 收金句
                      </button>
                      <button
                        type="button"
                        className="sip-btn sip-btn--ghost sip-btn--sm"
                        onClick={() =>
                          openPoster({
                            text: n.text,
                            productTitle,
                            lessonTitle: n.chapterTitle || itemTitle,
                            author,
                            note: n.note,
                          })
                        }
                      >
                        海报
                      </button>
                    </div>
                  </div>
                ))}
              </section>
            ) : null}

            {/* 课程热门留言 / 电子书热门书评 */}
            {isEbook ? (
              <section className="dd-section-card">
                <div className="dd-section-head">
                  <span className="dd-section-title">
                    <MessageSquare size={13} /> 热门书评（{ebookComments.length}）
                  </span>
                </div>
                {ebookComments.length === 0 ? (
                  <div style={{ fontSize: 12.5, color: "var(--muted)" }}>暂无热门书评。</div>
                ) : (
                  ebookComments.map((c) => (
                    <div key={c.id} className="dd-comment-card">
                      <div className="dd-comment-head">
                        <span className="dd-comment-author">{c.author}</span>
                        {c.likes > 0 ? (
                          <span style={{ display: "inline-flex", alignItems: "center", gap: 3 }}>
                            <Heart size={11} /> {c.likes}
                          </span>
                        ) : null}
                      </div>
                      <CommentBody text={c.content} testId={`comment-body-${c.id}`} />
                      <div style={{ display: "flex", justifyContent: "flex-end", gap: 4 }}>
                        <button
                          type="button"
                          className="sip-btn sip-btn--ghost sip-btn--sm"
                          onClick={() =>
                            void persistHighlightRecord({
                              text: c.content,
                              note: `来自读者「${c.author}」书评`,
                              isQuote: true,
                              successToast: "已收录到金句库",
                            })
                          }
                        >
                          <BookmarkPlus size={12} /> 收金句
                        </button>
                        <button
                          type="button"
                          className="sip-btn sip-btn--ghost sip-btn--sm"
                          onClick={() =>
                            openPoster({
                              text: c.content,
                              productTitle,
                              lessonTitle: itemTitle,
                              author: `${c.author} · 书评`,
                            })
                          }
                        >
                          海报
                        </button>
                      </div>
                    </div>
                  ))
                )}
              </section>
            ) : detail ? (
              <LessonCommentsSection
                kind={detail.lesson.kind}
                enid={detail.lesson.enid}
                productTitle={productTitle}
                lessonTitle={itemTitle}
                active={companionOpen && tab === "notes" && !isEbook}
                onSaveSummary={(text, note) =>
                  void persistHighlightRecord({ text, note, blockIndex: -1, successToast: "已保存讨论摘要与留言出处" })
                }
                onSaveQuote={(c: Comment) =>
                  void persistHighlightRecord({
                    text: c.content,
                    note: c.reply
                      ? `${c.replyAuthor || "作者"}回复：${c.reply}`
                      : `来自学员「${c.author}」留言`,
                    isQuote: true,
                    successToast: "已收录到金句库",
                  })
                }
                onOpenPoster={(c: Comment) =>
                  openPoster({
                    text: c.content,
                    productTitle,
                    lessonTitle: itemTitle,
                    author: `${c.author} · 留言`,
                  })
                }
              />
            ) : null}
          </div>
        )}
      </aside>

      {/* 「考考我」费曼主动回忆抽屉 */}
      <FeynmanDrawer
        open={feynmanOpen}
        onClose={() => setFeynmanOpen(false)}
        lessonKind={targetKind}
        lessonEnid={targetId}
        lessonTitle={itemTitle}
        productEnid={productEnid}
        productTitle={productTitle}
        author={author}
        onGenerateQuestions={() =>
          api.feynmanQuiz({
            targetKind,
            targetId,
            title: itemTitle,
            sourceTitle: productTitle,
            contextText: effectiveContextText,
            providerId: activeChatEngine.providerId,
            model: activeChatEngine.model,
          })
        }
        onEvaluateAnswer={(q, userAnswer) =>
          api.feynmanGrade({
            question: q.question,
            userAnswer,
            contextText: effectiveContextText,
            keyPoints: q.keyPoints,
            providerId: activeChatEngine.providerId,
            model: activeChatEngine.model,
          })
        }
        onAddToReview={async (payload) => {
          await api.createReviewCard(payload);
        }}
      />
    </>
  );
}

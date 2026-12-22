/**
 * 细品得到 · 全局应用状态（CONTRACT §5）。
 * 维护路由、认证用户、外观与阅读排版设置、三栏开关、海报/AI 伴读跨栏联动与全局 Toast。
 */
import { create } from "zustand";
import { usePlayerStore, resetPlayerAudioHealCache } from "./player";
import { useCatalogStore } from "./catalog";
import { useReaderBridge } from "../components/reader/bridge";
import {
  api,
  setLearningUid,
  type Account,
  type AppInfo,
  type Category,
  type ColorMode,
  type LessonKind,
  type LibraryCount,
  type ProductKind,
  type Settings,
  type ThemeId,
  type User,
} from "../api/client";
import { applyTheme, DEFAULT_COLOR_MODE, DEFAULT_THEME_ID, SIP_LAYOUT } from "../theme/tokens";

export type RouteView =
  | "catalog"
  | "home"
  | "library"
  | "course"
  | "lesson"
  | "walk"
  | "askLibrary"
  | "topics"
  | "models"
  | "knowledge"
  | "stats"
  | "ebook"
  | "ebookDetail"
  | "ebookReader"
  | "settings";

interface Visit {
  route: AppRoute;
  companionTab: CompanionTab;
  companionOpen: boolean;
  search?: { query: string; index: number };
}

export interface AppRoute {
  view: RouteView;
  /** library 分类：bauhinia | odob | ebook */
  category?: Category;
  /** course / lesson / ebook / ebookDetail / ebookReader 的目标 enid */
  enid?: string;
  /** lesson 视图单讲类型 */
  kind?: LessonKind;
  /** course 视图产品类型（course | odob | odobGroup），供 /api/course/{enid}?kind=... 使用 */
  productKind?: ProductKind;
  /** lesson 所属课程 enid（便于中栏保持展开对应课程目录） */
  productEnid?: string;
  /** 跳转到单讲时定位的块下标或划线 ID */
  blockIndex?: number;
  highlightId?: string;
  /** 是否从随机漫步跳入原讲（顶栏可提供返回漫步按钮） */
  fromWalk?: boolean;
  /** 是否从官方全库进入（详情/单讲/阅读器提供「← 返回官方全库」并保留列表状态） */
  fromCatalog?: boolean;
  /** 是否从电子书详情页进入电子书阅读器 */
  fromEbookDetail?: boolean;
  /** 子面板标签（如 settings / knowledge） */
  tab?: string;
  /** ebookReader 直达指定章节（电子书章节引用 / 关联旧知 / ⌘K 命中） */
  chapterId?: string;
  bookPosition?: { top: number; page: number };
  /** topics 视图直达指定专题 */
  topicId?: string;
}

export interface ContentNavigationTarget {
  enid: string;
  kind?: ProductKind;
  category?: Category;
  aliasId?: string;
  fromCatalog?: boolean;
  /** 官方全库电子书卡片优先跳公开详情页，已购书架/续学直接进阅读器 */
  preferEbookDetail?: boolean;
}

/**
 * 统一内容跳转路由构造器：
 * - 单本听书（kind === "odob" 或 category === "odob" 且非 odobGroup）直接打开 LessonView 听书文稿阅读器；
 * - 名家讲书合集（kind === "odobGroup"）与多讲课程打开课程/合集目录；
 * - 电子书按场景进入公开详情页或在线阅读器。
 */
export function buildContentRoute(target: ContentNavigationTarget): AppRoute {
  const fromCatalog = Boolean(target.fromCatalog);
  const isEbook = target.kind === "ebook" || target.category === "ebook";
  if (isEbook) {
    return target.preferEbookDetail
      ? { view: "ebookDetail", enid: target.enid, fromCatalog }
      : { view: "ebookReader", enid: target.enid, ...(fromCatalog ? { fromCatalog: true } : {}) };
  }

  const isSingleOdob =
    target.kind === "odob" || (target.category === "odob" && target.kind !== "odobGroup");
  if (isSingleOdob) {
    return {
      view: "lesson",
      kind: "odob",
      enid: target.aliasId || target.enid,
      productEnid: target.enid,
      productKind: "odob",
      fromCatalog,
    };
  }

  const productKind: ProductKind | undefined =
    target.kind || (target.category === "bauhinia" ? "course" : undefined);
  return {
    view: "course",
    enid: target.enid,
    productKind,
    fromCatalog,
  };
}

export interface ContentBackTarget {
  label: string;
  route: AppRoute;
  testId: string;
}

/**
 * 课程 / 单讲 / 听书顶栏「返回」目标统一判定：
 * - 只有真正从官方全库进入、且该内容不在已购书房时才返回官方全库；
 * - 已购（inLibrary）或非全库链路：听书返回听书书架，其余返回书房对应分类。
 */
export function resolveContentBackTarget(opts: {
  fromCatalog?: boolean;
  inLibrary?: boolean | null;
  category?: Category | null;
  kind?: ProductKind | LessonKind | null;
}): ContentBackTarget {
  if (opts.fromCatalog && !opts.inLibrary) {
    return { label: "返回官方全库", route: { view: "catalog" }, testId: "back-to-catalog-btn" };
  }
  const isOdob =
    opts.category === "odob" || (!opts.category && (opts.kind === "odob" || opts.kind === "odobGroup"));
  if (isOdob) {
    return {
      label: "返回听书书架",
      route: { view: "library", category: "odob" },
      testId: "back-to-odob-shelf-btn",
    };
  }
  return {
    label: "返回书房",
    route: { view: "library", category: opts.category === "ebook" ? "ebook" : "bauhinia" },
    testId: "back-to-library-btn",
  };
}

/** 阅读视图（进入时触发专注模式：左侧导航自动收为图标栏） */
export function isReadingView(view: RouteView): boolean {
  return view === "lesson" || view === "ebookReader";
}

const FOCUS_AUTO_COLLAPSE_KEY = "dedao-focus-auto-collapse";
const OUTLINE_COLLAPSED_KEY = "dedao-outline-collapsed";

function readLocalBool(key: string, fallback: boolean): boolean {
  try {
    const raw = window.localStorage?.getItem(key);
    if (raw === "1") return true;
    if (raw === "0") return false;
  } catch {}
  return fallback;
}

function writeLocalBool(key: string, value: boolean) {
  try {
    window.localStorage?.setItem(key, value ? "1" : "0");
  } catch {}
}

export type ToastKind = "info" | "success" | "error";

export interface ToastItem {
  id: string;
  message: string;
  kind: ToastKind;
}

export interface PosterDraft {
  quote: string;
  text: string;
  productTitle?: string;
  lessonTitle?: string;
  author?: string;
  note?: string;
}

export type PosterDraftInput = {
  quote?: string;
  text?: string;
  productTitle?: string;
  lessonTitle?: string;
  author?: string;
  note?: string;
};

export type CompanionTab = "ai" | "cards" | "guide" | "notes";

export interface AiSelectionDraft {
  selection: string;
  question?: string;
  nonce: number;
}

export interface NoteSelectionDraft {
  selection: string;
  nonce: number;
}

export const DEFAULT_SETTINGS: Settings = {
  theme: DEFAULT_THEME_ID,
  colorMode: DEFAULT_COLOR_MODE,
  readerFont: "serif",
  readerFontSize: 18,
  readerLineHeight: 1.85,
  readerWidth: 680,
  ai: {
    baseUrl: "https://api.deepseek.com/v1",
    model: "deepseek-chat",
    hasKey: false,
  },
};

function readInitialTheme(): { theme: ThemeId; colorMode: ColorMode } {
  try {
    const raw = window.localStorage?.getItem("dedao-appearance");
    if (raw) {
      const parsed = JSON.parse(raw);
      return {
        theme: parsed.theme || DEFAULT_THEME_ID,
        colorMode: parsed.colorMode || DEFAULT_COLOR_MODE,
      };
    }
  } catch {}
  return { theme: DEFAULT_THEME_ID, colorMode: DEFAULT_COLOR_MODE };
}

function persistLocalAppearance(theme: ThemeId, colorMode: ColorMode) {
  try {
    window.localStorage?.setItem("dedao-appearance", JSON.stringify({ theme, colorMode }));
  } catch {}
}

export function detectWailsHost(): boolean {
  if (typeof window === "undefined") return false;
  if (window.go?.main?.App) return true;
  if (/wails/i.test(window.location.origin)) return true;
  if (new URLSearchParams(window.location.search).get("wails") === "1") return true;
  return false;
}

export interface AppState {
  booting: boolean;
  appInfo: AppInfo | null;
  loggedIn: boolean;
  user: User | null;
  accounts: Account[];
  libraryCounts: LibraryCount[];

  route: AppRoute;
  prevRoute: AppRoute | null;
  past: Visit[];
  future: Visit[];
  bookPosition?: { enid: string; chapterId: string; top: number; page: number };
  searchVisit?: Visit["search"];
  focused: boolean;
  toggleFocus: () => void;
  goForward: () => void;
  /** 当前中栏驻留的课程 enid（进入单讲后仍保留中栏章节流） */
  activeCourseEnid: string | null;
  activeCourseKind: ProductKind | null;
  activeCourseFromCatalog: boolean;

  settings: Settings;
  sidebarCollapsed: boolean;
  /** 进入阅读视图前用户的侧栏折叠状态（专注模式离开阅读视图时恢复；null 表示未处于自动收起） */
  sidebarBeforeFocus: boolean | null;
  /** 阅读时自动收起左侧导航（本机偏好，默认开） */
  focusAutoCollapse: boolean;
  /** 阅读页课程目录中栏是否收起（本机偏好） */
  outlineCollapsed: boolean;
  middleWidth: number;
  companionOpen: boolean;
  companionWidth: number;
  companionTab: CompanionTab;

  commandOpen: boolean;
  aiMemoryOpen: boolean;
  activityCenterOpen: boolean;
  shortcutsOpen: boolean;
  companionConnectionsSignal: number;
  loginModalOpen: boolean;
  posterDraft: PosterDraft | null;
  aiSelectionDraft: AiSelectionDraft | null;
  noteSelectionDraft: NoteSelectionDraft | null;

  highlightVersion: number;
  libraryVersion: number;
  toasts: ToastItem[];

  // Actions
  bootstrap: () => Promise<void>;
  refreshAuth: () => Promise<void>;
  refreshLibraryCounts: (refresh?: boolean) => Promise<void>;
  navigate: (next: AppRoute, direction?: "back" | "forward") => void;
  goBack: () => void;

  setSidebarCollapsed: (collapsed: boolean) => void;
  toggleSidebar: () => void;
  setFocusAutoCollapse: (on: boolean) => void;
  setOutlineCollapsed: (collapsed: boolean) => void;
  toggleOutline: () => void;
  setMiddleWidth: (w: number) => void;
  setCompanionOpen: (open: boolean) => void;
  setCompanionWidth: (w: number) => void;
  toggleCompanion: () => void;
  setCompanionTab: (tab: CompanionTab) => void;

  setCommandOpen: (open: boolean) => void;
  setAiMemoryOpen: (open: boolean) => void;
  setActivityCenterOpen: (open: boolean) => void;
  setShortcutsOpen: (open: boolean) => void;
  openCompanionConnections: () => void;
  setLoginModalOpen: (open: boolean) => void;
  openPoster: (draft: PosterDraftInput) => void;
  closePoster: () => void;
  askAiWithSelection: (selection: string, question?: string) => void;
  clearAiSelectionDraft: () => void;
  openNoteWithSelection: (selection: string) => void;
  clearNoteSelectionDraft: () => void;

  updateSettings: (patch: Partial<Settings>) => Promise<Settings>;
  setTheme: (theme: ThemeId) => Promise<void>;
  setColorMode: (colorMode: ColorMode) => Promise<void>;

  bumpHighlights: () => void;
  bumpLibrary: () => void;
  toast: (message: string, kind?: ToastKind) => void;
  dismissToast: (id: string) => void;
}

let toastSeq = 0;
const initialAppearance = typeof window !== "undefined" ? readInitialTheme() : { theme: DEFAULT_THEME_ID, colorMode: DEFAULT_COLOR_MODE };

export const useAppStore = create<AppState>((set, get) => ({
  booting: true,
  appInfo: null,
  loggedIn: false,
  user: null,
  accounts: [],
  libraryCounts: [],

  route: { view: "catalog" },
  prevRoute: null,
  past: [], future: [], focused: false,
  toggleFocus: () => set(s => ({ focused: !s.focused })) ,
  activeCourseEnid: null,
  activeCourseKind: null,
  activeCourseFromCatalog: false,

  settings: {
    ...DEFAULT_SETTINGS,
    theme: initialAppearance.theme,
    colorMode: initialAppearance.colorMode,
  },
  sidebarCollapsed: false,
  sidebarBeforeFocus: null,
  focusAutoCollapse: typeof window !== "undefined" ? readLocalBool(FOCUS_AUTO_COLLAPSE_KEY, true) : true,
  outlineCollapsed: typeof window !== "undefined" ? readLocalBool(OUTLINE_COLLAPSED_KEY, false) : false,
  middleWidth: SIP_LAYOUT.MIDDLE_DEFAULT_W,
  companionOpen: false,
  companionWidth: 380,
  companionTab: "ai",

  commandOpen: false,
  aiMemoryOpen: false,
  activityCenterOpen: false,
  shortcutsOpen: false,
  companionConnectionsSignal: 0,
  loginModalOpen: false,
  posterDraft: null,
  aiSelectionDraft: null,
  noteSelectionDraft: null,

  highlightVersion: 0,
  libraryVersion: 0,
  toasts: [],

  bootstrap: async () => {
    const cur = get().settings;
    applyTheme(cur.theme, cur.colorMode);
    try {
      const [info, meRes] = await Promise.all([
        api.appInfo().catch(() => null),
        api.me().catch(() => ({ loggedIn: false } as { loggedIn: boolean; user?: User })),
      ]);
      const loggedIn = Boolean(meRes?.loggedIn);
      setLearningUid(meRes.user?.uidHazy ?? "");
      set({
        appInfo: info,
        loggedIn,
        user: meRes?.user ?? null,
      });

      const remoteSettings = await api.settings().catch(() => null);
      if (remoteSettings) {
        const merged: Settings = {
          ...DEFAULT_SETTINGS,
          ...remoteSettings,
          ai: { ...DEFAULT_SETTINGS.ai, ...(remoteSettings.ai || {}) },
        };
        applyTheme(merged.theme, merged.colorMode);
        persistLocalAppearance(merged.theme, merged.colorMode);
        set({ settings: merged });
      }

      if (loggedIn) {
        const [accounts, counts] = await Promise.all([
          api.accounts().catch(() => []),
          api.libraryCounts().catch(() => []),
        ]);
        set({ accounts, libraryCounts: counts });
      }
    } finally {
      set({ booting: false });
    }
  },

  refreshAuth: async () => {
    const [info, meRes] = await Promise.all([
      api.appInfo().catch(() => get().appInfo),
      api.me().catch(() => ({ loggedIn: false }) as { loggedIn: boolean; user?: User }),
    ]);
    const loggedIn = Boolean(meRes?.loggedIn);
    const changed = get().user?.uidHazy !== meRes.user?.uidHazy || loggedIn !== get().loggedIn;
    const reset: Partial<AppState> = changed ? {
      route: { view: "catalog" }, activeCourseEnid: null, activeCourseKind: null, activeCourseFromCatalog: false,
      bookPosition: undefined, past: [], future: [], prevRoute: null, searchVisit: undefined,
      commandOpen: false, aiMemoryOpen: false, activityCenterOpen: false, shortcutsOpen: false,
      focused: false, aiSelectionDraft: null, noteSelectionDraft: null, posterDraft: null,
      sidebarCollapsed: get().sidebarBeforeFocus ?? get().sidebarCollapsed, sidebarBeforeFocus: null,
    } : {};
    if (changed) {
      const player = usePlayerStore.getState();
      player.close();
      player.clearQueue();
      resetPlayerAudioHealCache();
      useCatalogStore.setState({
        initialized: false,
        items: [],
        searchResults: [],
        total: 0,
        hasMore: false,
        page: 0,
        requestId: "",
        filterData: null,
        error: null,
        searchInput: "",
        activeSearchQuery: "",
        searching: false,
        searchError: null,
        scrollTop: 0,
      });
    }
    if (loggedIn) {
      const [accounts, counts] = await Promise.all([
        api.accounts().catch(() => []),
        api.libraryCounts().catch(() => []),
      ]);
      setLearningUid(meRes.user?.uidHazy ?? "");
      if (changed) {
        useReaderBridge.setState({ detail: null, highlights: [], loading: false, focusReq: null });
      }
      set({
        appInfo: info,
        ...reset,
        loggedIn: true,
        user: meRes?.user ?? null,
        accounts,
        libraryCounts: counts,
      });
    } else {
      setLearningUid(meRes.user?.uidHazy ?? "");
      if (changed) {
        useReaderBridge.setState({ detail: null, highlights: [], loading: false, focusReq: null });
      }
      set({
        appInfo: info,
        ...reset,
        loggedIn: false,
        user: null,
        accounts: [],
        libraryCounts: [],
      });
    }
  },

  refreshLibraryCounts: async (refresh = false) => {
    try {
      const counts = await api.libraryCounts(refresh);
      set({ libraryCounts: counts });
    } catch {}
  },

  navigate: (next, direction?: "back" | "forward") => {
    const state = get();
    const prev = state.route;
    let nextActiveCourse = state.activeCourseEnid;
    let nextActiveKind = state.activeCourseKind;
    let nextFromCatalog = state.activeCourseFromCatalog;
    let normalizedNext: AppRoute = { ...next };
    // 仅当上一视图就是同一课程的概览/单讲链路时才继承「从官方全库进入」，
    // 防止从书房 / 继续学习 / 统计 / ⌘K 等入口打开同一课程时残留「返回官方全库」
    const prevChainCourse =
      prev.view === "course" ? prev.enid : prev.view === "lesson" ? prev.productEnid || state.activeCourseEnid : null;
    const inheritFromCatalog = (target: string | null | undefined) =>
      Boolean(target && prevChainCourse && target === prevChainCourse && prev.fromCatalog);

    if (next.view === "course" && next.enid) {
      const sameCourse = next.enid === state.activeCourseEnid;
      nextActiveCourse = next.enid;
      nextActiveKind = next.productKind ?? (sameCourse ? state.activeCourseKind : null);
      nextFromCatalog = next.fromCatalog ?? inheritFromCatalog(next.enid);
      normalizedNext = {
        ...normalizedNext,
        productKind: nextActiveKind ?? undefined,
        fromCatalog: nextFromCatalog,
      };
    } else if (next.view === "lesson") {
      const targetCourse = next.productEnid || state.activeCourseEnid;
      const sameCourse = Boolean(targetCourse && targetCourse === state.activeCourseEnid);
      if (targetCourse) nextActiveCourse = targetCourse;
      nextActiveKind = next.productKind ?? (sameCourse ? state.activeCourseKind : null);
      nextFromCatalog = next.fromCatalog ?? inheritFromCatalog(targetCourse);
      normalizedNext = {
        ...normalizedNext,
        productEnid: targetCourse ?? next.productEnid,
        productKind: nextActiveKind ?? undefined,
        fromCatalog: nextFromCatalog,
      };
    } else if (next.view === "catalog" || next.view === "library" || next.view === "home") {
      nextFromCatalog = next.view === "catalog";
    }

    // 专注模式：进入阅读视图自动收起左侧导航，离开时恢复进入前的状态（不改写用户偏好）
    const focusPatch: Partial<AppState> = {};
    const wasReading = isReadingView(prev.view);
    const willRead = isReadingView(normalizedNext.view);
    if (willRead && !wasReading && state.focusAutoCollapse && state.sidebarBeforeFocus === null) {
      focusPatch.sidebarBeforeFocus = state.sidebarCollapsed;
      focusPatch.sidebarCollapsed = true;
    } else if (!willRead && state.sidebarBeforeFocus !== null) {
      focusPatch.sidebarCollapsed = state.sidebarBeforeFocus;
      focusPatch.sidebarBeforeFocus = null;
    }

    const current: Visit = {
      route:
        prev.view === "ebookReader" && state.bookPosition && state.bookPosition.enid === prev.enid
          ? { ...prev, chapterId: state.bookPosition.chapterId, bookPosition: state.bookPosition }
          : prev,
      companionTab: state.companionTab,
      companionOpen: state.companionOpen,
      search: state.searchVisit,
    };
    const visit = direction === "back" ? state.past.at(-1) : direction === "forward" ? state.future.at(-1) : undefined;
    const same =
      !direction &&
      !state.searchVisit &&
      (Object.keys({ ...prev, ...normalizedNext }) as (keyof AppRoute)[]).every((k) => prev[k] === normalizedNext[k]);
    const past =
      direction === "back" ? state.past.slice(0, -1) : same ? state.past : [...state.past.slice(-31), current];
    const future =
      direction === "forward"
        ? state.future.slice(0, -1)
        : direction === "back"
          ? [...state.future.slice(-31), current]
          : same
            ? state.future
            : [];
    if (visit && normalizedNext.view === "lesson") {
      // 回访优先恢复离开时的阅读位置，避免旧引用再次抢占滚动。
      delete normalizedNext.blockIndex;
      delete normalizedNext.highlightId;
    }
    if (visit && normalizedNext.bookPosition) delete normalizedNext.highlightId;
    set({
      bookPosition: undefined,
      past,
      future,
      prevRoute: past.at(-1)?.route ?? null,
      searchVisit: visit?.search,
      commandOpen: !!visit?.search,
      focused: willRead && state.focused,
      ...(visit && { companionTab: visit.companionTab, companionOpen: visit.companionOpen }),
      route: normalizedNext,
      activeCourseEnid: nextActiveCourse,
      activeCourseKind: nextActiveKind,
      activeCourseFromCatalog: nextFromCatalog,
      ...focusPatch,
    });
  },

  goBack: () => {
    const state = get();
    const prev = state.past.at(-1);
    if (prev) {
      state.navigate(prev.route, "back");
      return;
    }
    if (state.route.view !== "catalog") {
      const focusPatch: Partial<AppState> =
        state.sidebarBeforeFocus !== null
          ? { sidebarCollapsed: state.sidebarBeforeFocus, sidebarBeforeFocus: null }
          : {};
      set({
        route: { view: "catalog" },
        prevRoute: null,
        future: [],
        focused: false,
        bookPosition: undefined,
        activeCourseFromCatalog: true,
        ...focusPatch,
      });
    }
  },
  goForward: () => {
    const state = get();
    const target = state.future.at(-1);
    if (target) state.navigate(target.route, "forward");
  },

  setSidebarCollapsed: (collapsed) => set({ sidebarCollapsed: collapsed }),
  toggleSidebar: () => set((s) => ({ sidebarCollapsed: !s.sidebarCollapsed })),
  setFocusAutoCollapse: (on) => {
    writeLocalBool(FOCUS_AUTO_COLLAPSE_KEY, on);
    const s = get();
    if (!on && s.sidebarBeforeFocus !== null) {
      // 关闭自动收起时立即还原进入阅读前的侧栏状态
      set({ focusAutoCollapse: false, sidebarCollapsed: s.sidebarBeforeFocus, sidebarBeforeFocus: null });
      return;
    }
    set({ focusAutoCollapse: on });
  },
  setOutlineCollapsed: (collapsed) => {
    writeLocalBool(OUTLINE_COLLAPSED_KEY, collapsed);
    set({ outlineCollapsed: collapsed });
  },
  toggleOutline: () => get().setOutlineCollapsed(!get().outlineCollapsed),
  setMiddleWidth: (w) => set({ middleWidth: w }),
  setCompanionOpen: (open) => set({ companionOpen: open }),
  setCompanionWidth: (w) => set({ companionWidth: Math.round(Math.min(440, Math.max(340, w))) }),
  toggleCompanion: () => set((s) => ({ focused: false, companionOpen: s.focused || !s.companionOpen })),
  setCompanionTab: (tab) => set({ companionTab: tab }),

  setCommandOpen: (open) => set({ commandOpen: open, searchVisit: undefined }),
  setAiMemoryOpen: (open) => set({ aiMemoryOpen: open }),
  setActivityCenterOpen: (open) => set({ activityCenterOpen: open }),
  setShortcutsOpen: (open) => set({ shortcutsOpen: open }),
  openCompanionConnections: () =>
    set((s) => ({
      focused: false,
      companionOpen: true,
      companionTab: "ai",
      companionConnectionsSignal: s.companionConnectionsSignal + 1,
    })),
  setLoginModalOpen: (open) => set({ loginModalOpen: open }),
  openPoster: (draft) => {
    const q = draft.quote ?? draft.text ?? "";
    set({
      posterDraft: {
        ...draft,
        quote: q,
        text: q,
      },
    });
  },
  closePoster: () => set({ posterDraft: null }),

  askAiWithSelection: (selection, question) =>
    set({
      focused: false,
      companionOpen: true,
      companionTab: "ai",
      aiSelectionDraft: { selection, question, nonce: Date.now() },
    }),
  clearAiSelectionDraft: () => set({ aiSelectionDraft: null }),
  openNoteWithSelection: (selection) =>
    set({
      focused: false,
      companionOpen: true,
      companionTab: "notes",
      noteSelectionDraft: { selection, nonce: Date.now() },
    }),
  clearNoteSelectionDraft: () => set({ noteSelectionDraft: null }),

  updateSettings: async (patch) => {
    const prev = get().settings;
    const optimistic: Settings = {
      ...prev,
      ...patch,
      ai: patch.ai ? { ...prev.ai, ...patch.ai } : prev.ai,
    };
    applyTheme(optimistic.theme, optimistic.colorMode);
    persistLocalAppearance(optimistic.theme, optimistic.colorMode);
    set({ settings: optimistic });
    try {
      const saved = await api.saveSettings(optimistic);
      const clean: Settings = {
        ...optimistic,
        ...saved,
        ai: { ...optimistic.ai, ...(saved.ai || {}), apiKey: undefined },
      };
      set({ settings: clean });
      if (patch.ai?.apiKey) {
        const info = await api.appInfo().catch(() => null);
        if (info) set({ appInfo: info });
      }
      return clean;
    } catch (e) {
      return optimistic;
    }
  },

  setTheme: async (theme) => {
    await get().updateSettings({ theme });
  },

  setColorMode: async (colorMode) => {
    await get().updateSettings({ colorMode });
  },

  bumpHighlights: () => set((s) => ({ highlightVersion: s.highlightVersion + 1 })),
  bumpLibrary: () => set((s) => ({ libraryVersion: s.libraryVersion + 1 })),

  toast: (message, kind = "info") => {
    const id = `t_${++toastSeq}_${Date.now()}`;
    set((s) => ({ toasts: [...s.toasts.slice(-3), { id, message, kind }] }));
    setTimeout(() => {
      set((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) }));
    }, 3200);
  },

  dismissToast: (id) => set((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) })),
}));

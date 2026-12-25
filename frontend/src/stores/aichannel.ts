/**
 * 得到 AI 学习圈持久状态库。
 * 缓存总览数据、当前一/二级分类、专题条目缓存、难度筛选、实时搜索词与滚动位置，
 * 以便从学习圈进入单讲/课程后返回时完整保留浏览上下文。
 */
import { create } from "zustand";
import {
  api,
  type AIChannelOverview,
  type AIChannelTopic,
} from "../api/client";

export type AIChannelDifficulty = 0 | 1 | 2 | 3;

export interface AIChannelState {
  overview: AIChannelOverview | null;
  activeCategoryId: number | null;
  activeTopicId: number | null;
  topicItems: Record<number, AIChannelTopic>;
  difficulty: AIChannelDifficulty;
  searchQuery: string;
  scrollTop: number;

  loadingOverview: boolean;
  loadingTopicId: number | null;
  error: string | null;
  topicError: string | null;

  loadOverview: (refresh?: boolean) => Promise<void>;
  loadTopic: (id: number, refresh?: boolean) => Promise<AIChannelTopic | null>;
  setActiveCategoryId: (id: number) => void;
  setActiveTopicId: (id: number) => void;
  setDifficulty: (d: AIChannelDifficulty) => void;
  setSearchQuery: (q: string) => void;
  setScrollTop: (top: number) => void;
  reset: () => void;
}

let overviewReqGen = 0;
const topicReqGen = new Map<number, number>();

const INITIAL_STATE = {
  overview: null as AIChannelOverview | null,
  activeCategoryId: null as number | null,
  activeTopicId: null as number | null,
  topicItems: {} as Record<number, AIChannelTopic>,
  difficulty: 0 as AIChannelDifficulty,
  searchQuery: "",
  scrollTop: 0,
  loadingOverview: false,
  loadingTopicId: null as number | null,
  error: null as string | null,
  topicError: null as string | null,
};

export const useAIChannelStore = create<AIChannelState>((set, get) => ({
  ...INITIAL_STATE,

  loadOverview: async (refresh = false) => {
    if (!refresh && get().overview) return;
    const gen = ++overviewReqGen;
    set({ loadingOverview: true, error: null });
    try {
      const data = await api.aiChannelOverview(refresh);
      if (gen !== overviewReqGen) return;
      const cats = Array.isArray(data?.categories) ? data.categories : [];
      const curCatId = get().activeCategoryId;
      const nextCat =
        cats.find((c) => c.categoryId === curCatId) ?? cats[0] ?? null;
      const nextTopics = Array.isArray(nextCat?.list) ? nextCat!.list : [];
      const curTopicId = get().activeTopicId;
      const nextTopic =
        nextTopics.find((t) => t.id === curTopicId) ?? nextTopics[0] ?? null;

      // 预填总览中已携带的 topic items 缓存（若 refresh 则覆盖）
      const seededCache: Record<number, AIChannelTopic> = refresh
        ? {}
        : { ...get().topicItems };
      for (const c of cats) {
        for (const t of c.list || []) {
          if (Array.isArray(t.items) && t.items.length > 0) {
            seededCache[t.id] = t;
          }
        }
      }

      set({
        overview: data,
        activeCategoryId: nextCat ? nextCat.categoryId : null,
        activeTopicId: nextTopic ? nextTopic.id : null,
        topicItems: seededCache,
        loadingOverview: false,
      });

      if (nextTopic && (!seededCache[nextTopic.id]?.items?.length || refresh)) {
        void get().loadTopic(nextTopic.id, refresh);
      }
    } catch (e) {
      if (gen !== overviewReqGen) return;
      set({
        loadingOverview: false,
        error: (e as Error).message || "加载 AI 学习圈失败",
      });
    }
  },

  loadTopic: async (id: number, refresh = false) => {
    const existing = get().topicItems[id];
    if (!refresh && existing && Array.isArray(existing.items) && existing.items.length > 0) {
      return existing;
    }
    const gen = (topicReqGen.get(id) ?? 0) + 1;
    topicReqGen.set(id, gen);
    set({ loadingTopicId: id, topicError: null });
    try {
      const res = await api.aiChannelTopic(id, refresh);
      if (topicReqGen.get(id) !== gen) return null;
      const topic = res?.topic;
      if (topic) {
        set((s) => ({
          topicItems: { ...s.topicItems, [id]: topic },
          loadingTopicId: s.loadingTopicId === id ? null : s.loadingTopicId,
        }));
        return topic;
      }
      set((s) => ({
        loadingTopicId: s.loadingTopicId === id ? null : s.loadingTopicId,
      }));
      return null;
    } catch (e) {
      if (topicReqGen.get(id) !== gen) return null;
      set((s) => ({
        loadingTopicId: s.loadingTopicId === id ? null : s.loadingTopicId,
        topicError: (e as Error).message || "加载专题内容失败",
      }));
      return null;
    }
  },

  setActiveCategoryId: (id: number) => {
    const ov = get().overview;
    const cat = ov?.categories?.find((c) => c.categoryId === id);
    const firstTopic = cat?.list?.[0] ?? null;
    set({
      activeCategoryId: id,
      activeTopicId: firstTopic ? firstTopic.id : null,
      scrollTop: 0,
      topicError: null,
    });
    if (firstTopic && !get().topicItems[firstTopic.id]?.items?.length) {
      void get().loadTopic(firstTopic.id, false);
    }
  },

  setActiveTopicId: (id: number) => {
    set({ activeTopicId: id, scrollTop: 0, topicError: null });
    if (!get().topicItems[id]?.items?.length) {
      void get().loadTopic(id, false);
    }
  },

  setDifficulty: (d: AIChannelDifficulty) => set({ difficulty: d, scrollTop: 0 }),
  setSearchQuery: (q: string) => set({ searchQuery: q, scrollTop: 0 }),
  setScrollTop: (top: number) => set({ scrollTop: top }),

  reset: () => {
    overviewReqGen++;
    topicReqGen.clear();
    set({ ...INITIAL_STATE });
  },
}));

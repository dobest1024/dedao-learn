/**
 * 细品得到 · 官方全库广场持久状态库。
 * 驻留类型/分类/二级标签/排序/分页列表与滚动位置，支持从课程/听书/电子书详情一键返回并完整恢复上下文。
 * 内置 requestGen 请求代际号（防快速切分类旧响应覆盖）与 ${kind}-${enid} 翻页去重。
 */
import { create } from "zustand";
import {
  api,
  fmtDuration,
  type CatalogFilterResp,
  type CatalogItem,
  type CatalogOption,
  type ProductKind,
} from "../api/client";

export const DEFAULT_PRODUCT_TYPES: CatalogOption[] = [
  { name: "全部", value: "0" },
  { name: "课程", value: "66" },
  { name: "听书", value: "13" },
  { name: "电子书", value: "2" },
];

export const DEFAULT_SORTS: CatalogOption[] = [
  { name: "最热", value: "HOT" },
  { name: "最新", value: "NEW" },
];

const PAGE_SIZE = 18;

/** 按 `${item.kind}-${item.enid}` 严格去重，同时处理单页内重复与翻页边界重叠。 */
export function dedupeCatalogItems(existing: CatalogItem[], incoming: CatalogItem[]): CatalogItem[] {
  const seen = new Set<string>();
  const out: CatalogItem[] = [];
  for (const item of existing) {
    if (!item?.enid) continue;
    const key = `${item.kind}-${item.enid}`;
    if (!seen.has(key)) {
      seen.add(key);
      out.push(item);
    }
  }
  for (const item of incoming) {
    if (!item?.enid) continue;
    const key = `${item.kind}-${item.enid}`;
    if (!seen.has(key)) {
      seen.add(key);
      out.push(item);
    }
  }
  return out;
}

/** 解析评分字符串：无评分、0 或 0.0 返回 null，有效正数返回数值（钳制在 0..5）。 */
export function parseCatalogScore(raw?: string | number | null): number | null {
  if (raw === undefined || raw === null) return null;
  const s = String(raw).trim();
  if (!s) return null;
  const n = Number.parseFloat(s);
  if (!Number.isFinite(n) || n <= 0) return null;
  return Math.min(5, Math.round(n * 10) / 10);
}

/** 卡片类型角标文案 */
export function catalogKindLabel(kind: ProductKind): string {
  switch (kind) {
    case "course":
      return "课程";
    case "odob":
      return "听书";
    case "odobGroup":
      return "讲书";
    case "ebook":
      return "电子书";
    default:
      return "内容";
  }
}

/** 格式化内容规模（共N讲 / 听书时长） */
export function formatCatalogScale(item: Pick<CatalogItem, "kind" | "episodeCount" | "priceDesc" | "duration">): string {
  if (item.episodeCount > 0 && (item.kind === "course" || item.kind === "odobGroup")) {
    const unit = item.priceDesc && /^[讲期集篇节册部]$/.test(item.priceDesc.trim()) ? item.priceDesc.trim() : "讲";
    return `共${item.episodeCount}${unit}`;
  }
  if (item.duration > 0) {
    return `时长 ${fmtDuration(item.duration)}`;
  }
  if (item.episodeCount > 1) {
    return `共${item.episodeCount}讲`;
  }
  return "";
}

export interface CatalogState {
  initialized: boolean;
  productType: string;
  navigationId: string;
  classfcName: string;
  labelId: string;
  sort: string;

  filterData: CatalogFilterResp | null;
  items: CatalogItem[];
  total: number;
  hasMore: boolean;
  page: number;
  requestId: string;

  loadingFilter: boolean;
  loadingProducts: boolean;
  loadingMore: boolean;
  error: string | null;

  // 官方全库搜索状态
  searchInput: string;
  activeSearchQuery: string;
  hotWords: string[];
  searchResults: CatalogItem[];
  searching: boolean;
  searchError: string | null;

  // 列表滚动位置（从详情页返回时恢复）
  scrollTop: number;

  // Actions
  ensureInitialized: () => Promise<void>;
  reloadAll: (refresh?: boolean) => Promise<void>;
  selectProductType: (productType: string) => Promise<void>;
  selectNavigation: (option: CatalogOption) => Promise<void>;
  selectSubOption: (option: CatalogOption) => Promise<void>;
  selectSort: (sort: string) => Promise<void>;
  loadMore: () => Promise<void>;

  setSearchInput: (val: string) => void;
  loadHotWords: (refresh?: boolean) => Promise<void>;
  runSearch: (q: string, refresh?: boolean) => Promise<void>;
  clearSearch: () => void;
  setScrollTop: (top: number) => void;
}

// 模块级请求代际号与并发锁：每次替换式筛选递增，迟到的旧响应直接丢弃
let requestGen = 0;
let searchGen = 0;
let loadMoreLock = false;

export const useCatalogStore = create<CatalogState>((set, get) => {
  const fetchCategoryFlow = async (
    next: {
      productType: string;
      navigationId: string;
      classfcName: string;
      labelId: string;
      sort: string;
    },
    withFilter: boolean,
    refresh = false,
  ) => {
    const gen = ++requestGen;
    loadMoreLock = false;

    set({
      ...next,
      items: [],
      hasMore: false,
      page: 0,
      requestId: "",
      scrollTop: 0,
      error: null,
      loadingFilter: withFilter,
      loadingProducts: true,
      loadingMore: false,
    });

    const queryBase = {
      productType: next.productType,
      navigationId: next.navigationId,
      labelId: next.labelId,
      classfcName: next.classfcName,
      navType: 0,
      sort: next.sort,
    };

    try {
      const filterPromise = withFilter
        ? api.catalogFilter(queryBase, refresh).catch((err) => {
            // 若仅 filter 偶发抖动但已有旧导航选项，不中断列表加载；若首次加载则向外抛出
            if (!get().filterData) throw err;
            return null;
          })
        : Promise.resolve(null);

      const productsPromise = api.catalogProducts(
        {
          ...queryBase,
          page: 0,
          pageSize: PAGE_SIZE,
          requestId: "",
        },
        refresh,
      );

      const [filterRes, prodRes] = await Promise.all([filterPromise, productsPromise]);
      if (gen !== requestGen) return;

      const deduped = dedupeCatalogItems([], prodRes.list || []);
      set((state) => ({
        initialized: true,
        filterData: filterRes ?? state.filterData,
        items: deduped,
        total: typeof prodRes.total === "number" ? prodRes.total : (filterRes?.total ?? deduped.length),
        hasMore: Boolean(prodRes.hasMore),
        page: 0,
        requestId: prodRes.requestId || "",
        loadingFilter: false,
        loadingProducts: false,
        error: null,
      }));
    } catch (e) {
      if (gen !== requestGen) return;
      set({
        initialized: true,
        items: [],
        hasMore: false,
        loadingFilter: false,
        loadingProducts: false,
        error: (e as Error).message || "加载官方全库失败",
      });
    }
  };

  return {
    initialized: false,
    productType: "0",
    navigationId: "",
    classfcName: "全部分类",
    labelId: "",
    sort: "HOT",

    filterData: null,
    items: [],
    total: 0,
    hasMore: false,
    page: 0,
    requestId: "",

    loadingFilter: false,
    loadingProducts: false,
    loadingMore: false,
    error: null,

    searchInput: "",
    activeSearchQuery: "",
    hotWords: [],
    searchResults: [],
    searching: false,
    searchError: null,

    scrollTop: 0,

    ensureInitialized: async () => {
      const s = get();
      if (s.initialized || s.loadingProducts) return;
      void s.loadHotWords();
      await fetchCategoryFlow(
        {
          productType: s.productType,
          navigationId: s.navigationId,
          classfcName: s.classfcName,
          labelId: s.labelId,
          sort: s.sort,
        },
        true,
      );
    },

    reloadAll: async (refresh = false) => {
      const s = get();
      if (s.activeSearchQuery) {
        await s.runSearch(s.activeSearchQuery, refresh);
        return;
      }
      await fetchCategoryFlow(
        {
          productType: s.productType,
          navigationId: s.navigationId,
          classfcName: s.classfcName,
          labelId: s.labelId,
          sort: s.sort,
        },
        true,
        refresh,
      );
    },

    selectProductType: async (productType) => {
      const s = get();
      // 若已在同类型且非搜索态且已加载，仅回到顶部无需重复刷接口
      if (
        s.initialized &&
        s.productType === productType &&
        s.navigationId === "" &&
        s.labelId === "" &&
        !s.activeSearchQuery &&
        s.items.length > 0 &&
        !s.error
      ) {
        return;
      }
      set({ searchInput: "", activeSearchQuery: "", searchResults: [], searchError: null });
      await fetchCategoryFlow(
        {
          productType,
          navigationId: "",
          classfcName: "全部分类",
          labelId: "",
          sort: s.sort,
        },
        true,
      );
    },

    selectNavigation: async (option) => {
      const s = get();
      set({ searchInput: "", activeSearchQuery: "", searchResults: [], searchError: null });
      await fetchCategoryFlow(
        {
          productType: s.productType,
          navigationId: option.value,
          classfcName: option.name || "全部分类",
          labelId: "",
          sort: s.sort,
        },
        true,
      );
    },

    selectSubOption: async (option) => {
      const s = get();
      set({ searchInput: "", activeSearchQuery: "", searchResults: [], searchError: null });
      await fetchCategoryFlow(
        {
          productType: s.productType,
          navigationId: s.navigationId,
          classfcName: s.classfcName,
          labelId: option.value,
          sort: s.sort,
        },
        false,
      );
    },

    selectSort: async (sort) => {
      const s = get();
      if (s.sort === sort && !s.error) return;
      await fetchCategoryFlow(
        {
          productType: s.productType,
          navigationId: s.navigationId,
          classfcName: s.classfcName,
          labelId: s.labelId,
          sort,
        },
        false,
      );
    },

    loadMore: async () => {
      const s = get();
      if (
        loadMoreLock ||
        s.loadingMore ||
        s.loadingProducts ||
        !s.hasMore ||
        Boolean(s.activeSearchQuery)
      ) {
        return;
      }
      loadMoreLock = true;
      const gen = requestGen;
      const nextPage = s.page + 1;
      set({ loadingMore: true, error: null });

      try {
        const res = await api.catalogProducts({
          productType: s.productType,
          navigationId: s.navigationId,
          labelId: s.labelId,
          classfcName: s.classfcName,
          navType: 0,
          sort: s.sort,
          page: nextPage,
          pageSize: PAGE_SIZE,
          requestId: s.requestId,
        });
        if (gen !== requestGen) return;

        set((cur) => ({
          items: dedupeCatalogItems(cur.items, res.list || []),
          total: typeof res.total === "number" && res.total > 0 ? res.total : cur.total,
          hasMore: Boolean(res.hasMore),
          page: nextPage,
          requestId: res.requestId || cur.requestId,
          loadingMore: false,
        }));
      } catch (e) {
        if (gen !== requestGen) return;
        set({
          loadingMore: false,
          error: (e as Error).message || "加载更多内容失败",
        });
      } finally {
        loadMoreLock = false;
      }
    },

    setSearchInput: (val) => set({ searchInput: val }),

    loadHotWords: async (refresh = false) => {
      if (!refresh && get().hotWords.length > 0) return;
      try {
        const res = await api.catalogSearch("", refresh);
        if (res.hot && res.hot.length > 0) {
          set({ hotWords: res.hot });
        }
      } catch {
        // 热搜词加载失败不阻塞主视图
      }
    },

    runSearch: async (q, refresh = false) => {
      const kw = q.trim();
      if (!kw) {
        get().clearSearch();
        return;
      }
      const gen = ++searchGen;
      set({
        searchInput: q,
        activeSearchQuery: kw,
        searching: true,
        searchError: null,
        scrollTop: 0,
      });
      try {
        const res = await api.catalogSearch(kw, refresh);
        if (gen !== searchGen) return;
        const deduped = dedupeCatalogItems([], res.list || []);
        set((cur) => ({
          hotWords: res.hot && res.hot.length > 0 ? res.hot : cur.hotWords,
          searchResults: deduped,
          searching: false,
          searchError: null,
        }));
      } catch (e) {
        if (gen !== searchGen) return;
        set({
          searchResults: [],
          searching: false,
          searchError: (e as Error).message || "全库搜索失败",
        });
      }
    },

    clearSearch: () => {
      ++searchGen;
      set({
        searchInput: "",
        activeSearchQuery: "",
        searchResults: [],
        searching: false,
        searchError: null,
      });
      if (!get().initialized) {
        void get().ensureInitialized();
      }
    },

    setScrollTop: (top) => set({ scrollTop: top }),
  };
});

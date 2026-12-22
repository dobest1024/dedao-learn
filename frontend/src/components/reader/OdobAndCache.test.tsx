// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type CourseDetail, type LessonDetail, type Product } from "../../api/client";
import { DEFAULT_SETTINGS, useAppStore } from "../../stores/app";
import { useCatalogStore } from "../../stores/catalog";
import {
  getPlayerAudioElementForTest,
  resetPlayerAudioHealCache,
  usePlayerStore,
} from "../../stores/player";
import { LoginPanel } from "../auth/LoginView";
import { CatalogView } from "../catalog/CatalogView";
import { EbookDetailView } from "../ebook/EbookDetailView";
import { WalkView } from "../hub/WalkView";
import { KnowledgeView, ebookChapterId } from "../hub/KnowledgeView";
import { EbookReader } from "../ebook/EbookReader";
import { EbookShelf } from "../ebook/EbookShelf";
import { CommandModal } from "../hub/CommandModal";
import { StatsView } from "../hub/StatsView";
import { SipShell } from "../layout/SipShell";
import { COURSE_PREFETCH_POLL_MS, CourseOutlinePane } from "../library/CourseOutlinePane";
import { CourseOverviewView } from "../library/CourseOverviewView";
import { HomeView } from "../library/HomeView";
import { LibraryView } from "../library/LibraryView";
import { useReaderBridge } from "./bridge";
import { LessonView } from "./LessonView";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

function mkProduct(overrides: Partial<Product>): Product {
  return {
    enid: "p_1",
    category: "odob",
    title: "人类简史",
    author: "尤瓦尔·赫拉利",
    intro: "从认知革命到科学革命的人类演化史。",
    cover: "data:image/png;base64,iVBORw0KGgo=",
    progress: 35,
    totalCount: 1,
    publishCount: 1,
    isFinished: true,
    remoteGroup: "",
    customGroup: "",
    pinned: false,
    lastStudiedAt: 1700000000,
    kind: "odob",
    aliasId: "alias_sapiens",
    ...overrides,
  };
}

function mkOdobLessonDetail(overrides: Partial<LessonDetail> = {}): LessonDetail {
  return {
    lesson: {
      enid: "alias_sapiens",
      kind: "odob",
      title: "《人类简史》精华解读",
      summary: "认知革命让智人能够虚构故事并大规模协作。",
      orderNum: 1,
      duration: 1620,
      publishTime: 1700000000,
      isRead: false,
      hasVideo: false,
      highlightCount: 0,
      audioCached: false,
      listenPosition: 0,
      contentCached: true,
    },
    productEnid: "odob_sapiens",
    productTitle: "人类简史",
    author: "尤瓦尔·赫拉利 著 · 王烁 解读",
    blocks: [
      { type: "header", level: 2, text: "第一部分：认知革命" },
      {
        type: "paragraph",
        text: "大约七万年前，智人发展出虚构共同信念的能力，这是人类大规模协作的起点。",
      },
      {
        type: "elite",
        text: "核心洞察：虚构故事让成千上万陌生人得以围绕共同规则协作。",
      },
    ],
    audio: {
      src: "/api/media?u=https%3A%2F%2Fcdn.example.com%2Fsapiens.mp3",
      duration: 1620,
      title: "《人类简史》精华解读",
    },
    hasFullManuscript: true,
    isSummaryFallback: false,
    ...overrides,
  };
}

describe("Round 5: SQLite cache-first refresh contract, Odob direct manuscript, & auth cleanup", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    window.localStorage.clear();
    resetPlayerAudioHealCache();
    usePlayerStore.getState().close();
    useReaderBridge.setState({ detail: null, loading: false, highlights: [], focusReq: null });
    useAppStore.setState({
      booting: false,
      loggedIn: true,
      route: { view: "catalog" },
      prevRoute: null,
      activeCourseEnid: null,
      activeCourseKind: null,
      activeCourseFromCatalog: false,
      companionOpen: false,
      commandOpen: false,
      loginModalOpen: false,
      toasts: [],
      settings: { ...DEFAULT_SETTINGS },
    });
    useCatalogStore.setState({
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
    });
    vi.spyOn(api, "legacyData").mockResolvedValue({
      hasLegacy: false,
      canClaim: false,
      counts: {
        highlights: 0,
        reviewCards: 0,
        actionItems: 0,
        studyPulses: 0,
        topics: 0,
        mentalModels: 0,
        aiThreads: 0,
        activities: 0,
        articleProgress: 0,
        productProgress: 0,
        hasMemory: false,
      },
    });
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    host.remove();
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it.each([31, 61])("loads every page of %i due cards", async (total) => {
    let rated = 0;
    const due = vi.spyOn(api, "reviewDue").mockImplementation(async () => ({
      reviewedToday: rated, dueCount: total - rated, totalCards: total,
      cards: Array.from({ length: Math.min(30, total - rated) }, (_, i) => ({
        id: String(rated + i), front: "卡片" + (rated + i), back: "回答",
      })),
    } as Awaited<ReturnType<typeof api.reviewDue>>));
    vi.spyOn(api, "rateReviewCard").mockImplementation(async (id) => {
      expect(id).toBe(String(rated++));
      return {} as Awaited<ReturnType<typeof api.rateReviewCard>>;
    });
    await act(async () => root.render(<WalkView />));
    for (let i = 0; i < total; i++) {
      expect(host.textContent).not.toContain("今日复习已全部清空");
      await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="fsrs-flip-btn"]')!.click());
      await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="fsrs-rate-3"]')!.click());
    }
    expect(due).toHaveBeenCalledTimes(Math.ceil(total / 30) + 1);
    expect(host.textContent).toContain("今日复习已全部清空");
  });

  it("知识本标题和原书按钮都携带书摘定位", async () => {
    useAppStore.setState({ route: { view: "knowledge" } });
    vi.spyOn(api, "actions").mockResolvedValue({ list: [] });
    vi.spyOn(api, "highlights").mockResolvedValue({
      total: 1,
      list: [{
        id: "mark", lessonKind: "ebook", productEnid: "book", lessonEnid: "ch8",
        productTitle: "原著", lessonTitle: "第八章", text: "书摘", author: "作者", note: "",
        createdAt: 1, updatedAt: 1, audioTime: -1, blockIndex: 6, startOffset: 0,
        endOffset: 2, color: "amber", isQuote: false,
      }],
    });
    await act(async () => root.render(<KnowledgeView />));
    for (const label of ["第八章", "原书"]) {
      const button = Array.from(host.querySelectorAll("article button")).find(b => b.textContent?.includes(label));
      await act(async () => (button as HTMLButtonElement).click());
      expect(useAppStore.getState().route).toMatchObject({
        view: "ebookReader", enid: "book", chapterId: "ch8", highlightId: "mark",
      });
    }
  });

  it("opens legacy and current ebook notes in the same chapter", () => {
    for (const lessonEnid of ["ebook:book:ch:1", "ch:1"]) {
      expect(ebookChapterId({ productEnid: "book", lessonEnid })).toBe("ch:1");
    }
  });

  it("consumes a manually selected track from the pending queue", () => {
    const track = (enid: string) => ({ enid, title: enid, kind: "course" as const, productEnid: "p", productTitle: "P", duration: 20, src: "" });
    usePlayerStore.setState({ lesson: track("a"), queue: [track("b"), track("c")] });
    usePlayerStore.getState().loadLesson(track("b"));
    expect(usePlayerStore.getState().queue.map(q => q.enid)).toEqual(["c"]);
    usePlayerStore.getState().playNext();
    expect(usePlayerStore.getState().lesson?.enid).toBe("c");
    expect(usePlayerStore.getState().queue).toEqual([]);
  });

  it("ignores a slow previous lesson when switching to a new lesson", async () => {
    const a = mkOdobLessonDetail();
    const b = mkOdobLessonDetail({ lesson: { ...a.lesson, enid: "new", title: "第二讲" } });
    let finish!: (v: LessonDetail) => void;
    vi.spyOn(api, "lesson").mockImplementationOnce(() => new Promise<LessonDetail>((resolve) => { finish = resolve; })).mockResolvedValue(b);
    vi.spyOn(api, "highlights").mockResolvedValue({ list: [], total: 0 });
    await act(async () => root.render(<LessonView kind="odob" enid={a.lesson.enid} />));
    await act(async () => root.render(<LessonView kind="odob" enid="new" />));
    expect(useReaderBridge.getState().detail?.lesson.enid).toBe("new");
    await act(async () => finish(a));
    expect(useReaderBridge.getState().detail?.lesson.enid).toBe("new");
    expect(host.textContent).toContain("第二讲");
    const save = vi.spyOn(api, "saveProgress").mockRejectedValueOnce(new Error("offline"));
    await act(async () => host.querySelector<HTMLButtonElement>(".dd-read-pill")!.click());
    expect(save).toHaveBeenCalled();
    expect(host.textContent).toContain("标记为已读");
  });

  it("omits refresh=1 by default (SQLite cache-first) and appends refresh=1 on manual refresh across all read APIs", async () => {
    const calls: Array<{ method: string; url: string }> = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = typeof input === "string" ? input : input.toString();
      calls.push({ method: init?.method || "GET", url });
      return new Response(JSON.stringify({ ok: true, data: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    });

    await api.libraryCounts();
    await api.libraryCounts(true);
    await api.library("odob");
    await api.library("odob", true);
    await api.recent();
    await api.recent(true);
    await api.catalogFilter({ productType: "13" });
    await api.catalogFilter({ productType: "13" }, true);
    await api.catalogProducts({ productType: "13", page: 0 });
    await api.catalogProducts({ productType: "13", page: 0 }, true);
    await api.catalogSearch("人类简史");
    await api.catalogSearch("人类简史", true);
    await api.course("c_1");
    await api.course("c_1", true, "course");
    await api.lesson("odob", "alias_1");
    await api.lesson("odob", "alias_1", true);
    await api.comments("odob", "alias_1", 1);
    await api.comments("odob", "alias_1", 1, true);
    await api.ebookDetail("eb_1");
    await api.ebookDetail("eb_1", true);
    await api.ebookInfo("eb_1");
    await api.ebookInfo("eb_1", true);
    await api.ebookPages("eb_1", { chapterId: "ch_1", w: 800, h: 900 });
    await api.ebookPages("eb_1", { chapterId: "ch_1", w: 800, h: 900, refresh: true });
    await api.ebookNotes("eb_1");
    await api.ebookNotes("eb_1", true);
    await api.startCoursePrefetch("c_1");
    await api.coursePrefetchStatus("c_1");
    await api.stopCoursePrefetch("c_1");

    const pairs = calls.slice(0, 26);
    for (let i = 0; i < pairs.length; i += 2) {
      const cachedCall = pairs[i];
      const refreshCall = pairs[i + 1];
      expect(cachedCall.url).not.toContain("refresh=1");
      expect(refreshCall.url).toContain("refresh=1");
    }

    expect(calls.slice(26)).toEqual([
      { method: "POST", url: "/api/course/c_1/prefetch" },
      { method: "GET", url: "/api/course/c_1/prefetch" },
      { method: "DELETE", url: "/api/course/c_1/prefetch" },
    ]);
  });

  it("navigates single odob directly to LessonView manuscript across Library, Catalog, Home, Stats, CommandModal, and CourseOverview fallback", async () => {
    // 1) LibraryView: single odob -> lesson; odobGroup -> course
    const libSpy = vi.spyOn(api, "library").mockResolvedValue([
      mkProduct({ enid: "odob_1", kind: "odob", aliasId: "alias_1", title: "被讨厌的勇气" }),
      mkProduct({ enid: "og_1", kind: "odobGroup", aliasId: undefined, title: "名家讲书·资治通鉴", totalCount: 12 }),
    ]);
    const countsSpy = vi.spyOn(api, "libraryCounts").mockResolvedValue([]);

    await act(async () => {
      root.render(<LibraryView category="odob" />);
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(libSpy).toHaveBeenCalledWith("odob", false);
    const singleCard = host.querySelector('[data-testid="product-card-odob_1"]') as HTMLElement;
    expect(singleCard).toBeTruthy();
    await act(async () => {
      singleCard.click();
    });
    expect(useAppStore.getState().route).toMatchObject({
      view: "lesson",
      kind: "odob",
      enid: "alias_1",
      productEnid: "odob_1",
      productKind: "odob",
      fromCatalog: false,
    });

    const groupCard = host.querySelector('[data-testid="product-card-og_1"]') as HTMLElement;
    await act(async () => {
      groupCard.click();
    });
    expect(useAppStore.getState().route).toMatchObject({
      view: "course",
      enid: "og_1",
      productKind: "odobGroup",
    });

    const libRefreshBtn = host.querySelector('[data-testid="library-refresh-btn"]') as HTMLButtonElement;
    await act(async () => {
      libRefreshBtn.click();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(libSpy).toHaveBeenCalledWith("odob", true);
    expect(countsSpy).toHaveBeenCalledWith(true);

    // 2) CatalogView: single odob -> lesson (fromCatalog: true) & topbar refresh passes refresh=true
    const catFilterSpy = vi.spyOn(api, "catalogFilter").mockResolvedValue({
      total: 1,
      productTypes: [{ name: "听书", value: "13" }],
      navigations: [{ name: "全部分类", value: "" }],
      sorts: [{ name: "最热", value: "HOT" }],
    });
    const catProdSpy = vi.spyOn(api, "catalogProducts").mockResolvedValue({
      list: [
        {
          enid: "cat_odob_1",
          kind: "odob",
          itemType: 13,
          productType: 13,
          title: "为什么要睡觉",
          intro: "睡眠科学代表作",
          author: "马修·沃克",
          cover: "",
          episodeCount: 1,
          priceDesc: "VIP",
          duration: 1500,
          score: "4.9",
          userScoreCount: 100,
          learnCount: 5000,
          isBuy: false,
          isVip: true,
          hasPlayAuth: true,
          inShelf: false,
          aliasId: "alias_sleep",
        },
      ],
      total: 1,
      hasMore: false,
      requestId: "r1",
    });
    vi.spyOn(api, "catalogSearch").mockResolvedValue({ hot: [], list: [] });

    await act(async () => {
      root.render(<CatalogView />);
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(catFilterSpy).toHaveBeenCalledWith(expect.any(Object), false);
    expect(catProdSpy).toHaveBeenCalledWith(expect.any(Object), false);

    const catOdobCard = host.querySelector('[data-testid="catalog-card-odob-cat_odob_1"]') as HTMLButtonElement;
    expect(catOdobCard).toBeTruthy();
    await act(async () => {
      catOdobCard.click();
    });
    expect(useAppStore.getState().route).toMatchObject({
      view: "lesson",
      kind: "odob",
      enid: "alias_sleep",
      productEnid: "cat_odob_1",
      productKind: "odob",
      fromCatalog: true,
    });

    const catRefreshBtn = host.querySelector('[data-testid="catalog-refresh-btn"]') as HTMLButtonElement;
    await act(async () => {
      catRefreshBtn.click();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(catFilterSpy).toHaveBeenCalledWith(expect.any(Object), true);
    expect(catProdSpy).toHaveBeenCalledWith(expect.any(Object), true);
    expect(useAppStore.getState().toasts.some((t) => t.message === "已刷新当前目录")).toBe(true);

    // 3) HomeView: recent odob without lastLesson -> lesson (enid=item.enid) + refresh button
    const recentSpy = vi.spyOn(api, "recent").mockResolvedValue([
      {
        enid: "recent_odob_topic",
        category: "odob",
        title: "反脆弱",
        cover: "",
        lastStudiedAt: 1700000000,
        progress: 50,
      },
    ]);
    await act(async () => {
      root.render(<HomeView />);
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(recentSpy).toHaveBeenCalledWith(false);
    const homePlayBtn = Array.from(host.querySelectorAll("button")).find((b) =>
      b.textContent?.includes("打开"),
    ) as HTMLButtonElement;
    expect(homePlayBtn).toBeTruthy();
    await act(async () => {
      homePlayBtn.click();
    });
    expect(useAppStore.getState().route).toMatchObject({
      view: "lesson",
      kind: "odob",
      enid: "recent_odob_topic",
      productEnid: "recent_odob_topic",
      productKind: "odob",
    });

    const homeRefreshBtn = host.querySelector('[data-testid="home-refresh-btn"]') as HTMLButtonElement;
    await act(async () => {
      homeRefreshBtn.click();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(recentSpy).toHaveBeenCalledWith(true);

    // 4) StatsView: topProducts with category === "odob" -> lesson
    vi.spyOn(api, "stats").mockResolvedValue({
      totalSeconds: 1800,
      todaySeconds: 600,
      streakDays: 2,
      activeDays: 2,
      lessonsRead: 1,
      highlightCount: 0,
      days: [],
      hours: Array.from({ length: 24 }, () => 0),
      modalities: { read: 0, listen: 1800, ebook: 0 },
      topProducts: [
        {
          enid: "stats_odob_1",
          title: "原则",
          cover: "",
          seconds: 1800,
          category: "odob",
          modality: "listen",
        },
      ],
    });
    await act(async () => {
      root.render(<StatsView />);
      await Promise.resolve();
      await Promise.resolve();
    });
    const statsOdobBtn = host.querySelector('[data-testid="stats-top-item-stats_odob_1"]') as HTMLButtonElement;
    await act(async () => {
      statsOdobBtn.click();
    });
    expect(useAppStore.getState().route).toMatchObject({
      view: "lesson",
      kind: "odob",
      enid: "stats_odob_1",
      productEnid: "stats_odob_1",
      productKind: "odob",
    });

    // 5) CommandModal: hitting odob product jumps directly to lesson
    vi.useFakeTimers();
    vi.spyOn(api, "search").mockResolvedValue({
      products: [mkProduct({ enid: "cmd_odob", kind: "odob", aliasId: "cmd_alias", title: "思考快与慢" })],
      lessons: [],
      highlights: [],
    });
    useAppStore.setState({ commandOpen: true });
    await act(async () => {
      root.render(<CommandModal />);
      await Promise.resolve();
    });
    const cmdInput = document.body.querySelector('[data-testid="command-input"]') as HTMLInputElement;
    expect(cmdInput).toBeTruthy();
    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set;
      setter?.call(cmdInput, "思考");
      cmdInput.dispatchEvent(new Event("input", { bubbles: true }));
      cmdInput.dispatchEvent(new Event("change", { bubbles: true }));
      vi.advanceTimersByTime(220);
      await Promise.resolve();
      await Promise.resolve();
    });
    const cmdEntryBtn = Array.from(document.body.querySelectorAll('[data-testid="command-modal"] button')).find(
      (b) => b.textContent?.includes("思考快与慢"),
    ) as HTMLButtonElement;
    expect(cmdEntryBtn).toBeTruthy();
    await act(async () => {
      cmdEntryBtn.click();
    });
    expect(useAppStore.getState().route).toMatchObject({
      view: "lesson",
      kind: "odob",
      enid: "cmd_alias",
      productEnid: "cmd_odob",
      productKind: "odob",
    });
    vi.useRealTimers();

    // 6) CourseOverviewView fallback: single-lesson odob immediately redirects to lesson
    useAppStore.setState({ route: { view: "course", enid: "legacy_odob", fromCatalog: true } });
    const singleOdobDetail: CourseDetail = {
      product: mkProduct({ enid: "legacy_odob", kind: "odob", aliasId: "legacy_alias" }),
      intro: "简介",
      lecturer: { name: "解读人", title: "", avatar: "" },
      chapters: [
        {
          id: "",
          title: "",
          lessons: [mkOdobLessonDetail().lesson],
        },
      ],
    };
    await act(async () => {
      root.render(<CourseOverviewView detail={singleOdobDetail} />);
      await Promise.resolve();
    });
    expect(useAppStore.getState().route).toMatchObject({
      view: "lesson",
      kind: "odob",
      enid: "alias_sapiens",
      productEnid: "legacy_odob",
      productKind: "odob",
      fromCatalog: true,
    });
  });

  it("hides redundant 1-item middle column for single Odob in SipShell, shows full manuscript, and upgrades isSummaryFallback on refresh", async () => {
    vi.spyOn(api, "highlights").mockResolvedValue({ list: [], total: 0 });
    const lessonSpy = vi
      .spyOn(api, "lesson")
      .mockResolvedValueOnce(
        mkOdobLessonDetail({
          isSummaryFallback: true,
          hasFullManuscript: false,
          blocks: [
            { type: "header", level: 2, text: "音频导读提纲" },
            { type: "paragraph", text: "公开摘要导读简介。" },
          ],
        }),
      )
      .mockResolvedValueOnce(mkOdobLessonDetail({ isSummaryFallback: false, hasFullManuscript: true }));

    useAppStore.setState({
      loggedIn: false,
      route: {
        view: "lesson",
        kind: "odob",
        enid: "alias_sapiens",
        productEnid: "odob_sapiens",
        productKind: "odob",
        fromCatalog: true,
      },
      activeCourseEnid: "odob_sapiens",
      activeCourseKind: "odob",
      activeCourseFromCatalog: true,
    });

    await act(async () => {
      root.render(<SipShell />);
      await Promise.resolve();
      await Promise.resolve();
    });

    // 单本听书隐藏冗余中栏 CourseOutlinePane
    expect(host.querySelector('[data-testid="course-outline-pane"]')).toBeNull();
    // 顶栏含返回官方全库按钮、听书文稿标签、刷新文稿按钮与播放器
    expect(host.querySelector('[data-testid="back-to-catalog-btn"]')?.textContent).toContain("返回官方全库");
    expect(host.querySelector('[data-testid="odob-manuscript-tag"]')?.textContent).toBe("听书文稿");
    expect(host.querySelector('[data-testid="companion-player"]')).toBeTruthy();

    // 未登录摘要回退态展示温润提示卡与「登录账号」「刷新文稿」按钮
    const fallbackCard = host.querySelector('[data-testid="odob-summary-fallback-card"]');
    expect(fallbackCard).toBeTruthy();
    expect(fallbackCard?.textContent).toContain(
      "当前展示公开音频导读提纲 · 登录已购或开通听书会员可加载完整听书逐字文稿",
    );
    expect(host.querySelector('[data-testid="odob-fallback-login-btn"]')).toBeTruthy();
    expect(lessonSpy).toHaveBeenCalledWith("odob", "alias_sapiens", false);

    // 点击「刷新文稿」传 refresh=true，升级为完整听书逐字文稿并隐藏提示条
    const refreshBtn = host.querySelector('[data-testid="lesson-refresh-btn"]') as HTMLButtonElement;
    expect(refreshBtn).toBeTruthy();
    await act(async () => {
      refreshBtn.click();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(lessonSpy).toHaveBeenCalledWith("odob", "alias_sapiens", true);
    expect(host.querySelector('[data-testid="odob-summary-fallback-card"]')).toBeNull();
    const articleBody = host.querySelector('[data-testid="lesson-article-body"]');
    expect(articleBody?.textContent).toContain("第一部分：认知革命");
    expect(articleBody?.textContent).toContain("核心洞察：虚构故事让成千上万陌生人得以围绕共同规则协作。");
    expect(useAppStore.getState().toasts.some((t) => t.message === "已刷新文稿内容")).toBe(true);

    // 非官方全库（已购听书）进入时显示「返回听书书架」按钮
    vi.spyOn(api, "lesson").mockResolvedValue(mkOdobLessonDetail());
    await act(async () => {
      useAppStore.setState({
        loggedIn: true,
        route: {
          view: "lesson",
          kind: "odob",
          enid: "alias_sapiens",
          productEnid: "odob_sapiens",
          productKind: "odob",
          fromCatalog: false,
        },
        activeCourseFromCatalog: false,
      });
      root.render(<LessonView kind="odob" enid="alias_sapiens" hasOutlinePane={false} />);
      await Promise.resolve();
      await Promise.resolve();
    });
    const backShelfBtn = host.querySelector('[data-testid="back-to-odob-shelf-btn"]') as HTMLButtonElement;
    expect(backShelfBtn?.textContent).toContain("返回听书书架");
    await act(async () => {
      backShelfBtn.click();
    });
    expect(useAppStore.getState().route).toMatchObject({ view: "library", category: "odob" });

    // 多集名家讲书合集（odobGroup）在 SipShell 中保留中栏分集目录
    vi.spyOn(api, "course").mockResolvedValue({
      product: mkProduct({ enid: "og_hist", kind: "odobGroup", title: "名家讲书合集", totalCount: 2 }),
      intro: "合集简介",
      lecturer: { name: "名家", title: "", avatar: "" },
      chapters: [
        {
          id: "",
          title: "",
          lessons: [
            { ...mkOdobLessonDetail().lesson, enid: "og_ep1", title: "第 1 集" },
            { ...mkOdobLessonDetail().lesson, enid: "og_ep2", title: "第 2 集" },
          ],
        },
      ],
    });
    vi.spyOn(api, "coursePrefetchStatus").mockResolvedValue({
      enid: "og_hist",
      status: "idle",
      cachedLessons: 0,
      totalLessons: 2,
      doneLessonEnids: [],
    });
    await act(async () => {
      useAppStore.setState({
        route: {
          view: "lesson",
          kind: "odob",
          enid: "og_ep1",
          productEnid: "og_hist",
          productKind: "odobGroup",
        },
        activeCourseEnid: "og_hist",
        activeCourseKind: "odobGroup",
      });
      root.render(<SipShell />);
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(host.querySelector('[data-testid="course-outline-pane"]')).toBeTruthy();
  });

  it("runs CourseOutlinePane course prefetch capsule to 全课已存 ✓ and displays 文稿已存 icons", async () => {
    vi.useFakeTimers();

    vi.spyOn(api, "course").mockResolvedValue({
      product: mkProduct({ enid: "c_econ", category: "bauhinia", kind: "course", totalCount: 2 }),
      intro: "经济学导论",
      lecturer: { name: "薛兆丰", title: "学者", avatar: "" },
      chapters: [
        {
          id: "ch1",
          title: "第一章",
          lessons: [
            {
              ...mkOdobLessonDetail().lesson,
              enid: "c_econ_l1",
              kind: "course",
              title: "01｜稀缺",
              contentCached: true,
            },
            {
              ...mkOdobLessonDetail().lesson,
              enid: "c_econ_l2",
              kind: "course",
              title: "02｜成本",
              contentCached: false,
            },
          ],
        },
      ],
    });

    let pollStep = 0;
    vi.spyOn(api, "coursePrefetchStatus").mockImplementation(async (enid) => {
      if (pollStep === 0) {
        return {
          enid,
          status: "idle",
          cachedLessons: 1,
          totalLessons: 2,
          doneLessonEnids: ["c_econ_l1"],
        };
      }
      return {
        enid,
        status: "done",
        cachedLessons: 2,
        totalLessons: 2,
        doneLessonEnids: ["c_econ_l1", "c_econ_l2"],
      };
    });
    const startSpy = vi.spyOn(api, "startCoursePrefetch").mockImplementation(async (enid) => {
      pollStep = 1;
      return {
        enid,
        status: "running",
        cachedLessons: 1,
        totalLessons: 2,
        doneLessonEnids: ["c_econ_l1"],
      };
    });

    await act(async () => {
      root.render(<CourseOutlinePane courseEnid="c_econ" width={300} />);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(host.querySelector('[data-testid="lesson-cached-c_econ_l1"]')?.getAttribute("title")).toBe("文稿已存本地");
    expect(host.querySelector('[data-testid="lesson-cached-c_econ_l2"]')).toBeNull();

    const prefetchBtn = host.querySelector('[data-testid="course-prefetch-btn"]') as HTMLButtonElement;
    expect(prefetchBtn?.textContent).toContain("缓存全课");

    await act(async () => {
      prefetchBtn.click();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(startSpy).toHaveBeenCalledWith("c_econ");
    expect(prefetchBtn.textContent).toContain("缓存中 1/2 讲");

    await act(async () => {
      vi.advanceTimersByTime(COURSE_PREFETCH_POLL_MS + 50);
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(prefetchBtn.textContent).toContain("全课已存 ✓");
    expect(host.querySelector('[data-testid="lesson-cached-c_econ_l2"]')?.getAttribute("title")).toBe("文稿已存本地");
  });

  it("wires explicit refresh buttons in EbookDetailView & EbookReader and self-heals expired audio URL once per lesson", async () => {
    // 1) EbookDetailView cache-first & in-place manual refresh (keeps DOM visible while in-flight)
    const mockBookDetail = {
      enid: "eb_1",
      title: "三体",
      author: "刘慈欣",
      cover: "",
      intro: "宇宙社会学",
      score: "4.9",
      publisher: "重庆出版社",
      publishTime: "2008",
      wordCount: 190000,
      priceDesc: "VIP",
      isVip: true,
      isBuy: true,
      canRead: true,
      chapters: [{ chapterId: "ec1", title: "第一章", index: 1 }],
      comments: [],
    };
    let resolveDetailRefresh!: (v: typeof mockBookDetail) => void;
    const detailSpy = vi
      .spyOn(api, "ebookDetail")
      .mockResolvedValueOnce(mockBookDetail)
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveDetailRefresh = resolve;
          }),
      );

    await act(async () => {
      root.render(<EbookDetailView enid="eb_1" />);
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(detailSpy).toHaveBeenCalledWith("eb_1", false);
    expect(host.querySelector('[data-testid="ebook-start-read-btn"]')).toBeTruthy();

    const detailRefreshBtn = host.querySelector('[data-testid="ebook-detail-refresh-btn"]') as HTMLButtonElement;
    expect(detailRefreshBtn).toBeTruthy();
    await act(async () => {
      detailRefreshBtn.click();
      await Promise.resolve();
    });
    expect(detailSpy).toHaveBeenCalledWith("eb_1", true);
    // 刷新进行中保持原详情 DOM 可见，绝不白屏转圈
    expect(host.querySelector('[data-testid="ebook-start-read-btn"]')).toBeTruthy();
    expect(detailRefreshBtn.disabled).toBe(true);

    await act(async () => {
      resolveDetailRefresh({ ...mockBookDetail, intro: "宇宙社会学（已刷新）" });
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(host.textContent).toContain("宇宙社会学（已刷新）");

    // 1b) EbookShelf: 首屏选中与点击切换书籍绝不重复触发 api.library("ebook", false)
    const shelfLibSpy = vi.spyOn(api, "library").mockResolvedValue([
      mkProduct({ enid: "eb_s1", category: "ebook", kind: "ebook", title: "三体" }),
      mkProduct({ enid: "eb_s2", category: "ebook", kind: "ebook", title: "乡土中国" }),
    ]);
    vi.spyOn(api, "ebookNotes").mockResolvedValue([]);
    await act(async () => {
      root.render(<EbookShelf />);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(shelfLibSpy).toHaveBeenCalledTimes(1);
    const secondBookCard = host.querySelector('[data-testid="ebook-card-eb_s2"]') as HTMLElement;
    expect(secondBookCard).toBeTruthy();
    await act(async () => {
      secondBookCard.click();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(shelfLibSpy).toHaveBeenCalledTimes(1);

    // 2) EbookReader cache-first & manual refresh (must NOT cancel refreshed pages when setChapters produces new object refs)
    const infoSpy = vi.spyOn(api, "ebookInfo").mockImplementation(async (_enid, refresh) => ({
      title: "三体",
      author: "刘慈欣",
      cover: "",
      chapters: [{ chapterId: "ec1", title: refresh ? "第一章（已同步）" : "第一章", index: 0 }, { chapterId: "ec2", title: "第二章", index: 1 }],
    }));
    const notesSpy = vi.spyOn(api, "ebookNotes").mockResolvedValue([]);
    let resolveRefreshedPages!: (v: Awaited<ReturnType<typeof api.ebookPages>>) => void;
    const pagesSpy = vi.spyOn(api, "ebookPages").mockImplementation((_enid, q) => {
      if (q.refresh) {
        return new Promise((resolve) => {
          resolveRefreshedPages = resolve;
        });
      }
      return Promise.resolve({
        pages: [{ svg: "<svg viewBox='0 0 820 832'><text>OLD_CACHED_SVG</text></svg>", width: 820, height: 832 }],
        isEnd: true,
        nextIndex: 1,
        cached: true,
      });
    });
    vi.spyOn(api, "startEbookPrefetch").mockResolvedValue({
      enid: "eb_1",
      layoutKey: "v2",
      status: "done",
      cachedChapters: 1,
      totalChapters: 1,
      cachedPages: 1,
      currentChapterIndex: 0,
      doneChapterIds: ["ec1"],
    });

    await act(async () => {
      root.render(<EbookReader enid="eb_1" />);
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(infoSpy).toHaveBeenCalledWith("eb_1", false);
    expect(notesSpy).toHaveBeenCalledWith("eb_1", false);
    expect(pagesSpy).toHaveBeenCalledTimes(1);
    expect(pagesSpy.mock.calls[0][1].refresh).toBeUndefined();

    const readerRefreshBtn = host.querySelector('[data-testid="ebook-reader-refresh-btn"]') as HTMLButtonElement;
    expect(readerRefreshBtn).toBeTruthy();
    await act(async () => {
      readerRefreshBtn.click();
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(infoSpy).toHaveBeenCalledWith("eb_1", true);
    expect(notesSpy).toHaveBeenCalledWith("eb_1", true);
    // 严格只有第 2 次 refresh:true 请求，绝不被自身 useEffect 抢发第 3 次无 refresh 请求覆盖
    expect(pagesSpy).toHaveBeenCalledTimes(2);
    expect(pagesSpy).toHaveBeenLastCalledWith("eb_1", expect.objectContaining({ chapterId: "ec1", refresh: true }));

    await act(async () => {
      resolveRefreshedPages({
        pages: [
          { svg: "<svg viewBox='0 0 820 832'><text>FRESH_REFRESHED_SVG</text></svg>", width: 820, height: 832 },
          { svg: "<svg viewBox='0 0 820 832'><text>SECOND_REFRESHED_SVG</text></svg>", width: 820, height: 832 },
        ],
        isEnd: true,
        nextIndex: 2,
        cached: false,
      });
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(pagesSpy).toHaveBeenCalledTimes(2);
    expect(host.querySelectorAll('[data-testid="ebook-svg-page"]').length).toBe(2);

    await act(async () => readerRefreshBtn.click());
    const next = Array.from(host.querySelectorAll("button")).find(btn => btn.textContent?.trim() === "下一章");
    await act(async () => next!.click());
    expect(pagesSpy).toHaveBeenLastCalledWith("eb_1", expect.objectContaining({ chapterId: "ec2" }));
    await act(async () => resolveRefreshedPages({ pages: [], isEnd: true, nextIndex: 0, cached: false }));
    expect(host.querySelectorAll('[data-testid="ebook-svg-page"]').length).toBe(1);

    // 2b) LessonView: 通过 topic_encode_id 打开单本 odob 时，自动补查并合并解析后 alias_id 下的划线列表
    vi.spyOn(api, "lesson").mockResolvedValue(mkOdobLessonDetail());
    const hlSpy = vi.spyOn(api, "highlights").mockImplementation(async (q) => {
      if (q?.lesson === "alias_sapiens") {
        return {
          list: [
            {
              id: "hl_alias_1",
              productEnid: "odob_sapiens",
              productTitle: "人类简史",
              lessonEnid: "alias_sapiens",
              lessonKind: "odob",
              lessonTitle: "《人类简史》精华解读",
              author: "尤瓦尔·赫拉利",
              blockIndex: 1,
              startOffset: 0,
              endOffset: 6,
              text: "大约七万年前",
              note: "认知革命起点",
              audioTime: -1,
              color: "amber",
              isQuote: false,
              createdAt: 1700000100,
              updatedAt: 1700000100,
            },
          ],
          total: 1,
        };
      }
      return { list: [], total: 0 };
    });

    await act(async () => {
      useAppStore.setState({
        route: {
          view: "lesson",
          kind: "odob",
          enid: "odob_sapiens_topic_id",
          productEnid: "odob_sapiens_topic_id",
          productKind: "odob",
        },
      });
      root.render(<LessonView kind="odob" enid="odob_sapiens_topic_id" hasOutlinePane={false} />);
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(hlSpy).toHaveBeenCalledWith(expect.objectContaining({ lesson: "alias_sapiens" }));
    expect(useReaderBridge.getState().highlights.map((h) => h.id)).toEqual(["hl_alias_1"]);
    expect(host.querySelector('[data-hl-id="hl_alias_1"]')).toBeTruthy();

    // highlightVersion 变更重拉时同样使用已解析的 alias_sapiens
    hlSpy.mockClear();
    await act(async () => {
      useAppStore.getState().bumpHighlights();
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(hlSpy).toHaveBeenCalledWith(expect.objectContaining({ lesson: "alias_sapiens" }));

    // 3) Player audio URL self-heal (max 1 auto-refresh per lesson)
    const healSpy = vi.spyOn(api, "lesson").mockResolvedValue(
      mkOdobLessonDetail({
        audio: {
          src: "/api/media?u=https%3A%2F%2Fcdn.example.com%2Fsapiens_refreshed.mp3",
          duration: 1620,
          title: "《人类简史》精华解读",
        },
      }),
    );
    healSpy.mockClear();

    await act(async () => {
      usePlayerStore.getState().loadLesson(
        {
          enid: "alias_sapiens",
          kind: "odob",
          title: "《人类简史》精华解读",
          productEnid: "odob_sapiens",
          productTitle: "人类简史",
          src: "/api/media?u=https%3A%2F%2Fcdn.example.com%2Fsapiens_expired.mp3",
          duration: 1620,
        },
        { autoPlay: false },
      );
    });

    const audioEl = getPlayerAudioElementForTest();
    expect(audioEl).toBeTruthy();

    await act(async () => {
      audioEl!.dispatchEvent(new Event("error"));
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(healSpy).toHaveBeenCalledTimes(1);
    expect(healSpy).toHaveBeenCalledWith("odob", "alias_sapiens", true);
    expect(usePlayerStore.getState().lesson?.src).toContain("sapiens_refreshed.mp3");

    // 同一讲第二次报错不会死循环重刷
    await act(async () => {
      audioEl!.dispatchEvent(new Event("error"));
      await Promise.resolve();
    });
    expect(healSpy).toHaveBeenCalledTimes(1);
    expect(usePlayerStore.getState().error).toBe("音频加载失败");
  });

  it("renders LoginPanel with only QR code (default active) and Cookie login tabs, without local session import", async () => {
    const qrSpy = vi.spyOn(api, "createQr").mockResolvedValue({
      sessionId: "qr_test",
      qrImage: "data:image/png;base64,iVBORw0KGgo=",
      expiresAt: Math.floor(Date.now() / 1000) + 120,
    });

    await act(async () => {
      root.render(<LoginPanel embedded />);
      await Promise.resolve();
      await Promise.resolve();
    });

    const switcher = host.querySelector('[data-testid="login-tab-switcher"]') as HTMLElement;
    expect(switcher).toBeTruthy();
    expect(switcher.querySelectorAll("button").length).toBe(2);
    expect(host.textContent).not.toContain("本机账号导入");
    expect(host.textContent).not.toContain("dedao-dl");
    expect(host.querySelector('[data-testid="login-tab-qrcode"]')).toBeTruthy();
    expect(host.querySelector('[data-testid="login-tab-cookie"]')).toBeTruthy();
    expect(qrSpy).toHaveBeenCalledTimes(1);
    expect("localSessions" in api).toBe(false);
    expect("importSession" in api).toBe(false);
  });
});

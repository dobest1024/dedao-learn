import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Flame, Loader2, LogIn, RefreshCw, Search, X } from "lucide-react";
import { imgUrl, type CatalogItem, type CatalogOption } from "../../api/client";
import { buildContentRoute, useAppStore } from "../../stores/app";
import {
  catalogKindLabel,
  DEFAULT_PRODUCT_TYPES,
  DEFAULT_SORTS,
  formatCatalogScale,
  parseCatalogScore,
  useCatalogStore,
} from "../../stores/catalog";
import { Button, EmptyState, Spinner } from "../common";

/** 渲染五颗星级与分数（无刺眼杂色，跟随当前主题 --accent-dot） */
function StarRating({ scoreRaw }: { scoreRaw?: string | number | null }) {
  const score = parseCatalogScore(scoreRaw);
  if (score === null) {
    return <span style={{ fontSize: 11, color: "var(--muted)", opacity: 0.62 }}>暂无评分</span>;
  }
  const pct = Math.max(0, Math.min(100, (score / 5) * 100));
  return (
    <span
      style={{
        display: "inline-flex",
        alignItems: "center",
        gap: 5,
        lineHeight: 1,
      }}
      aria-label={`评分 ${score.toFixed(1)}`}
    >
      <span
        style={{
          position: "relative",
          display: "inline-block",
          fontSize: 11.5,
          letterSpacing: "1px",
          color: "color-mix(in srgb, var(--muted) 28%, transparent)",
          userSelect: "none",
        }}
      >
        ★★★★★
        <span
          style={{
            position: "absolute",
            left: 0,
            top: 0,
            width: `${pct}%`,
            overflow: "hidden",
            whiteSpace: "nowrap",
            color: "var(--accent-dot)",
          }}
        >
          ★★★★★
        </span>
      </span>
      <span
        style={{
          fontSize: 11.5,
          fontWeight: 600,
          fontFamily: "var(--font-mono)",
          color: "var(--accent)",
        }}
      >
        {score.toFixed(1)}
      </span>
    </span>
  );
}

/** 筛选胶囊按钮（遵循 Sip 纸感胶囊规范） */
function FilterPill({
  active,
  onClick,
  testId,
  children,
}: {
  active: boolean;
  onClick: () => void;
  testId?: string;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      data-testid={testId}
      onClick={onClick}
      style={{
        height: 27,
        padding: "0 11px",
        borderRadius: 999,
        fontSize: 12.5,
        fontWeight: active ? 600 : 400,
        lineHeight: 1,
        whiteSpace: "nowrap",
        background: active ? "color-mix(in srgb, var(--accent-dot) 13%, var(--paper))" : "transparent",
        color: active ? "var(--accent)" : "var(--ink)",
        border: active
          ? "1px solid color-mix(in srgb, var(--accent-dot) 42%, var(--border))"
          : "1px solid transparent",
        transition: "background-color 120ms ease, color 120ms ease, border-color 120ms ease",
      }}
      onMouseEnter={(e) => {
        if (!active) e.currentTarget.style.background = "var(--card)";
      }}
      onMouseLeave={(e) => {
        if (!active) e.currentTarget.style.background = "transparent";
      }}
    >
      {children}
    </button>
  );
}

/** 从电子书原始出版日期字符串中提取 4 位年份 */
function parsePublishYear(raw?: string): string | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  const match = trimmed.match(/^((?:19|20)\d{2})(?:\b|[-/年.])/);
  if (match) return match[1];
  if (/^\d{10,13}$/.test(trimmed)) {
    const n = Number(trimmed);
    const ms = trimmed.length === 13 ? n : n * 1000;
    const y = new Date(ms).getUTCFullYear();
    if (y >= 1900 && y <= 2099) return String(y);
  }
  return null;
}

/** 单张官方全库内容卡片（出版级克制排版，零写接口操作） */
function CatalogCard({ item, onOpen }: { item: CatalogItem; onOpen: (item: CatalogItem) => void }) {
  const [imgBroken, setImgBroken] = useState(false);
  const coverSrc = item.cover ? imgUrl(item.cover) : "";
  const scaleText = formatCatalogScale(item);
  const publishYear = item.kind === "ebook" ? parsePublishYear(item.publishTime) : null;
  const badgeText = catalogKindLabel(item.kind);

  return (
    <button
      type="button"
      data-testid={`catalog-card-${item.kind}-${item.enid}`}
      onClick={() => onOpen(item)}
      style={{
        width: "100%",
        display: "flex",
        alignItems: "stretch",
        gap: 13,
        padding: 13,
        borderRadius: 10,
        background: "var(--list)",
        border: "1px solid var(--border)",
        textAlign: "left",
        color: "var(--ink)",
        transition: "background-color 140ms ease, border-color 140ms ease, transform 140ms ease",
      }}
      onMouseEnter={(e) => {
        e.currentTarget.style.background = "var(--paper)";
        e.currentTarget.style.borderColor = "color-mix(in srgb, var(--accent-dot) 45%, var(--border))";
      }}
      onMouseLeave={(e) => {
        e.currentTarget.style.background = "var(--list)";
        e.currentTarget.style.borderColor = "var(--border)";
      }}
    >
      {/* 封面区：3:4 出版物比例 + 温润磨砂类型角标 */}
      <div
        style={{
          width: 82,
          height: 110,
          borderRadius: 7,
          overflow: "hidden",
          position: "relative",
          flexShrink: 0,
          background: "var(--card)",
          border: "1px solid var(--border)",
        }}
      >
        {coverSrc && !imgBroken ? (
          <img
            src={coverSrc}
            alt={item.title}
            loading="lazy"
            onError={() => setImgBroken(true)}
            style={{
              width: "100%",
              height: "100%",
              objectFit: "cover",
              display: "block",
            }}
          />
        ) : (
          <div
            style={{
              width: "100%",
              height: "100%",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              padding: 8,
              textAlign: "center",
              fontFamily: "var(--font-serif)",
              fontSize: 13,
              fontWeight: 600,
              color: "var(--muted)",
            }}
          >
            {(item.title || "得到").slice(0, 4)}
          </div>
        )}

        {/* 左下温润磨砂类型角标 */}
        <span
          style={{
            position: "absolute",
            left: 5,
            bottom: 5,
            padding: "1.5px 6px",
            borderRadius: 4,
            fontSize: 10.5,
            fontWeight: 500,
            lineHeight: 1.35,
            background: "rgba(20, 22, 26, 0.74)",
            backdropFilter: "blur(6px)",
            color: "#FAF9F5",
          }}
        >
          {badgeText}
        </span>

        {/* 右上已购标识 */}
        {item.isBuy && (
          <span
            style={{
              position: "absolute",
              right: 5,
              top: 5,
              padding: "1px 5px",
              borderRadius: 4,
              fontSize: 10,
              fontWeight: 600,
              lineHeight: 1.35,
              background: "rgba(250, 249, 245, 0.92)",
              color: "#1B1917",
              border: "1px solid rgba(0, 0, 0, 0.08)",
            }}
          >
            已购
          </span>
        )}
      </div>

      {/* 右侧高信息密度排版区 */}
      <div
        style={{
          flex: 1,
          minWidth: 0,
          display: "flex",
          flexDirection: "column",
          justifyContent: "space-between",
          gap: 5,
        }}
      >
        <div>
          <h3
            title={item.title}
            style={{
              margin: 0,
              fontSize: 14.5,
              fontWeight: 600,
              color: "var(--ink)",
              lineHeight: 1.36,
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
            }}
          >
            {item.title || "未命名内容"}
          </h3>

          <p
            title={item.intro}
            style={{
              margin: "4px 0 0",
              fontSize: 12,
              color: "var(--muted)",
              lineHeight: 1.46,
              display: "-webkit-box",
              WebkitLineClamp: 2,
              WebkitBoxOrient: "vertical",
              overflow: "hidden",
              minHeight: "2.9em",
            }}
          >
            {item.intro || item.author || "点击查看详情与章节试读"}
          </p>
        </div>

        <div style={{ display: "flex", flexDirection: "column", gap: 4 }}>
          {/* 主讲人/作者 + 规模 */}
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              gap: 8,
              fontSize: 11.5,
              color: "var(--muted)",
            }}
          >
            <span
              title={item.author}
              style={{
                overflow: "hidden",
                textOverflow: "ellipsis",
                whiteSpace: "nowrap",
                minWidth: 0,
                flex: 1,
              }}
            >
              {item.author || "得到官方出品"}
            </span>
            {publishYear && (
              <span
                style={{
                  flexShrink: 0,
                  fontSize: 11,
                  color: "var(--muted)",
                  opacity: 0.85,
                  whiteSpace: "nowrap",
                }}
              >
                {publishYear} 年出版
              </span>
            )}
            {scaleText && (
              <span
                style={{
                  flexShrink: 0,
                  fontWeight: 500,
                  color: "var(--ink)",
                  opacity: 0.82,
                }}
              >
                {scaleText}
              </span>
            )}
          </div>

          {/* 星级评分 + 学习人数 */}
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              gap: 8,
            }}
          >
            <StarRating scoreRaw={item.score} />
            {item.learnCount > 0 && (
              <span
                style={{
                  fontSize: 11,
                  color: "var(--muted)",
                  fontFamily: "var(--font-sans)",
                  flexShrink: 0,
                }}
              >
                {item.learnCount}人加入学习
              </span>
            )}
          </div>
        </div>
      </div>
    </button>
  );
}

/**
 * 官方全库分类广场：
 * - 对齐得到官方网页版三级筛选结构（类型 -> 20+ 学科分类 -> 二级子标签）+ 最热/最新排序
 * - 顶栏内置官方全库搜索框与热门搜索词胶囊
 * - 三列自适应出版级卡片网格，支持滚动续载 + 底部「加载更多」，进详情返回完整保留上下文
 */
export function CatalogView() {
  const loggedIn = useAppStore((s) => s.loggedIn);
  const navigate = useAppStore((s) => s.navigate);
  const setLoginModalOpen = useAppStore((s) => s.setLoginModalOpen);
  const toast = useAppStore((s) => s.toast);

  const initialized = useCatalogStore((s) => s.initialized);
  const productType = useCatalogStore((s) => s.productType);
  const navigationId = useCatalogStore((s) => s.navigationId);
  const classfcName = useCatalogStore((s) => s.classfcName);
  const labelId = useCatalogStore((s) => s.labelId);
  const sort = useCatalogStore((s) => s.sort);
  const filterData = useCatalogStore((s) => s.filterData);
  const items = useCatalogStore((s) => s.items);
  const total = useCatalogStore((s) => s.total);
  const hasMore = useCatalogStore((s) => s.hasMore);
  const loadingFilter = useCatalogStore((s) => s.loadingFilter);
  const loadingProducts = useCatalogStore((s) => s.loadingProducts);
  const loadingMore = useCatalogStore((s) => s.loadingMore);
  const error = useCatalogStore((s) => s.error);

  const searchInput = useCatalogStore((s) => s.searchInput);
  const activeSearchQuery = useCatalogStore((s) => s.activeSearchQuery);
  const hotWords = useCatalogStore((s) => s.hotWords);
  const searchResults = useCatalogStore((s) => s.searchResults);
  const searching = useCatalogStore((s) => s.searching);
  const searchError = useCatalogStore((s) => s.searchError);

  const ensureInitialized = useCatalogStore((s) => s.ensureInitialized);
  const reloadAll = useCatalogStore((s) => s.reloadAll);
  const selectProductType = useCatalogStore((s) => s.selectProductType);
  const selectNavigation = useCatalogStore((s) => s.selectNavigation);
  const selectSubOption = useCatalogStore((s) => s.selectSubOption);
  const selectSort = useCatalogStore((s) => s.selectSort);
  const loadMore = useCatalogStore((s) => s.loadMore);
  const setSearchInput = useCatalogStore((s) => s.setSearchInput);
  const loadHotWords = useCatalogStore((s) => s.loadHotWords);
  const runSearch = useCatalogStore((s) => s.runSearch);
  const clearSearch = useCatalogStore((s) => s.clearSearch);
  const setScrollTop = useCatalogStore((s) => s.setScrollTop);

  const scrollRef = useRef<HTMLDivElement | null>(null);
  const searchBoxRef = useRef<HTMLDivElement | null>(null);
  const debounceRef = useRef<number | null>(null);
  const [hotOpen, setHotOpen] = useState(false);

  useEffect(() => {
    void ensureInitialized();
  }, [ensureInitialized]);

  // 从详情页返回时精准恢复之前的列表滚动位置
  useLayoutEffect(() => {
    const el = scrollRef.current;
    const saved = useCatalogStore.getState().scrollTop;
    if (el && saved > 0) {
      el.scrollTop = saved;
    }
  }, [initialized]);

  // 点击外部收起热搜气泡
  useEffect(() => {
    if (!hotOpen) return;
    const onDown = (e: MouseEvent) => {
      if (!searchBoxRef.current?.contains(e.target as Node)) {
        setHotOpen(false);
      }
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [hotOpen]);

  useEffect(() => {
    return () => {
      if (debounceRef.current !== null) window.clearTimeout(debounceRef.current);
    };
  }, []);

  const productTypes = useMemo<CatalogOption[]>(
    () => (filterData?.productTypes?.length ? filterData.productTypes : DEFAULT_PRODUCT_TYPES),
    [filterData],
  );

  const navigations = useMemo<CatalogOption[]>(() => filterData?.navigations || [], [filterData]);

  const sorts = useMemo<CatalogOption[]>(
    () => (filterData?.sorts?.length ? filterData.sorts : DEFAULT_SORTS),
    [filterData],
  );

  const activeNavOption = useMemo<CatalogOption | null>(() => {
    if (!navigations.length) return null;
    const exact = navigations.find((n) => n.value === navigationId);
    if (exact) return exact;
    if (navigationId === "") return navigations[0];
    return null;
  }, [navigations, navigationId]);

  const subOptions = useMemo<CatalogOption[]>(
    () => (activeNavOption?.subOptions && activeNavOption.subOptions.length > 0 ? activeNavOption.subOptions : []),
    [activeNavOption],
  );

  const activeTypeName = useMemo(
    () => productTypes.find((t) => t.value === productType)?.name || "全部",
    [productTypes, productType],
  );

  const handleSearchChange = (val: string) => {
    setSearchInput(val);
    if (debounceRef.current !== null) window.clearTimeout(debounceRef.current);
    const trimmed = val.trim();
    if (!trimmed) {
      clearSearch();
      return;
    }
    setHotOpen(false);
    debounceRef.current = window.setTimeout(() => {
      void runSearch(trimmed);
    }, 240);
  };

  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (debounceRef.current !== null) window.clearTimeout(debounceRef.current);
    const trimmed = searchInput.trim();
    if (!trimmed) {
      clearSearch();
      return;
    }
    setHotOpen(false);
    void runSearch(trimmed);
  };

  const handlePickHotWord = (word: string) => {
    if (debounceRef.current !== null) window.clearTimeout(debounceRef.current);
    setHotOpen(false);
    void runSearch(word);
  };

  const handleOpenCard = (item: CatalogItem) => {
    if (scrollRef.current) {
      setScrollTop(scrollRef.current.scrollTop);
    }
    navigate(
      buildContentRoute({
        enid: item.enid,
        kind: item.kind,
        aliasId: item.aliasId,
        fromCatalog: true,
        preferEbookDetail: true,
      }),
    );
  };

  const isSearchMode = Boolean(activeSearchQuery);
  const displayList = isSearchMode ? searchResults : items;
  const displayTotal = isSearchMode ? searchResults.length : total;
  const isInitialLoading = isSearchMode ? searching && searchResults.length === 0 : loadingProducts && items.length === 0;
  const activeError = isSearchMode ? searchError : error;

  return (
    <div
      data-testid="catalog-view"
      style={{
        flex: 1,
        minWidth: 0,
        height: "100%",
        display: "flex",
        flexDirection: "column",
        background: "var(--paper)",
        color: "var(--ink)",
      }}
    >
      {/* 48px 顶栏 */}
      <header className="sip-topbar wails-drag">
        <div style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0 }}>
          <h1
            style={{
              margin: 0,
              fontFamily: "var(--font-serif)",
              fontSize: 15,
              fontWeight: 600,
              color: "var(--ink)",
              whiteSpace: "nowrap",
            }}
          >
            官方全库
          </h1>
          <span
            style={{
              fontSize: 12,
              color: "var(--muted)",
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
            }}
          >
            {isSearchMode
              ? `· 搜索「${activeSearchQuery}」`
              : `· ${activeTypeName}${classfcName && classfcName !== "全部分类" && classfcName !== "全部" ? ` / ${classfcName}` : ""}`}
          </span>
        </div>

        <div className="wails-no-drag" style={{ display: "flex", alignItems: "center", gap: 8 }}>
          {/* 官方全库搜索框 + 热门搜索词气泡 */}
          <div ref={searchBoxRef} style={{ position: "relative" }}>
            <form onSubmit={handleSearchSubmit} style={{ display: "flex", alignItems: "center", position: "relative" }}>
              <Search
                size={13.5}
                style={{ position: "absolute", left: 9, color: "var(--muted)", pointerEvents: "none" }}
              />
              <input
                type="text"
                data-testid="catalog-search-input"
                value={searchInput}
                onFocus={() => {
                  void loadHotWords();
                  setHotOpen(true);
                }}
                onChange={(e) => handleSearchChange(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Escape") {
                    setHotOpen(false);
                    if (searchInput) {
                      e.preventDefault();
                      clearSearch();
                    }
                  }
                }}
                placeholder="搜索全库课程、听书、电子书、讲师…"
                className="sip-input"
                style={{
                  width: 248,
                  height: 29,
                  paddingLeft: 28,
                  paddingRight: searchInput ? 26 : 10,
                  fontSize: 12.5,
                  background: "var(--list)",
                }}
              />
              {searchInput && (
                <button
                  type="button"
                  data-testid="catalog-search-clear"
                  aria-label="清除搜索"
                  onClick={() => {
                    if (debounceRef.current !== null) window.clearTimeout(debounceRef.current);
                    clearSearch();
                  }}
                  style={{
                    position: "absolute",
                    right: 7,
                    color: "var(--muted)",
                    display: "inline-flex",
                    alignItems: "center",
                    justifyContent: "center",
                  }}
                >
                  <X size={13} />
                </button>
              )}
            </form>

            {/* 空输入聚焦时展示热门搜索词胶囊 */}
            {hotOpen && !searchInput.trim() && hotWords.length > 0 && (
              <div
                data-testid="catalog-hot-popover"
                style={{
                  position: "absolute",
                  top: "calc(100% + 6px)",
                  right: 0,
                  width: 284,
                  padding: "10px 12px",
                  borderRadius: 10,
                  background: "var(--paper)",
                  border: "1px solid var(--border)",
                  boxShadow: "0 12px 32px rgba(0, 0, 0, 0.14)",
                  zIndex: 40,
                  animation: "sip-fade-in 120ms ease-out",
                }}
              >
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: 5,
                    fontSize: 11.5,
                    fontWeight: 600,
                    color: "var(--muted)",
                    marginBottom: 8,
                  }}
                >
                  <Flame size={12} style={{ color: "var(--accent-dot)" }} />
                  <span>热门搜索</span>
                </div>
                <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
                  {hotWords.slice(0, 12).map((w) => (
                    <button
                      key={w}
                      type="button"
                      onClick={() => handlePickHotWord(w)}
                      style={{
                        height: 24,
                        padding: "0 9px",
                        borderRadius: 999,
                        fontSize: 12,
                        background: "var(--list)",
                        border: "1px solid var(--border)",
                        color: "var(--ink)",
                      }}
                    >
                      {w}
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>

          <Button
            variant="ghost"
            size="icon"
            title="刷新列表"
            data-testid="catalog-refresh-btn"
            disabled={loadingProducts || searching}
            onClick={async () => {
              if (activeSearchQuery) {
                await runSearch(activeSearchQuery, true);
              } else {
                await reloadAll(true);
              }
              const st = useCatalogStore.getState();
              if (!st.error && !st.searchError) {
                toast("已刷新当前目录", "success");
              }
            }}
          >
            <RefreshCw
              size={13.5}
              style={loadingProducts || searching ? { animation: "sip-spin 780ms linear infinite" } : undefined}
            />
          </Button>

          {!loggedIn && (
            <Button
              variant="secondary"
              size="sm"
              icon={<LogIn size={12.5} />}
              onClick={() => setLoginModalOpen(true)}
            >
              登录同步已购
            </Button>
          )}
        </div>
      </header>

      {/* 主滚动区 */}
      <div
        ref={scrollRef}
        onScroll={(e) => {
          const el = e.currentTarget;
          setScrollTop(el.scrollTop);
          if (isSearchMode || !hasMore || loadingMore || loadingProducts || activeError) return;
          const remaining = el.scrollHeight - el.scrollTop - el.clientHeight;
          if (el.scrollTop > 40 && remaining < 260) {
            void loadMore();
          }
        }}
        style={{
          flex: 1,
          overflowY: "auto",
          padding: "18px 24px 40px",
        }}
      >
        <div style={{ maxWidth: 1180, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
          {/* 搜索模式提示条 vs 分类筛选面板 */}
          {isSearchMode ? (
            <section
              style={{
                display: "flex",
                flexWrap: "wrap",
                alignItems: "center",
                justifyContent: "space-between",
                gap: 12,
                padding: "12px 16px",
                borderRadius: 10,
                background: "var(--list)",
                border: "1px solid var(--border)",
              }}
            >
              <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
                <span style={{ fontSize: 13, color: "var(--ink)" }}>
                  全库搜索「<strong style={{ color: "var(--accent)" }}>{activeSearchQuery}</strong>」
                </span>
                {hotWords.length > 0 && (
                  <div style={{ display: "inline-flex", alignItems: "center", flexWrap: "wrap", gap: 5, marginLeft: 6 }}>
                    <span style={{ fontSize: 11.5, color: "var(--muted)" }}>热搜：</span>
                    {hotWords.slice(0, 6).map((w) => (
                      <button
                        key={w}
                        type="button"
                        onClick={() => handlePickHotWord(w)}
                        style={{
                          height: 22,
                          padding: "0 8px",
                          borderRadius: 999,
                          fontSize: 11.5,
                          background: w === activeSearchQuery ? "var(--card)" : "var(--paper)",
                          border: "1px solid var(--border)",
                          color: w === activeSearchQuery ? "var(--accent)" : "var(--muted)",
                        }}
                      >
                        {w}
                      </button>
                    ))}
                  </div>
                )}
              </div>
              <Button variant="secondary" size="sm" icon={<X size={12.5} />} onClick={clearSearch}>
                清除搜索，返回分类列表
              </Button>
            </section>
          ) : (
            <section
              aria-label="官方全库分类筛选"
              data-testid="catalog-filter-panel"
              style={{
                padding: "14px 18px",
                borderRadius: 11,
                background: "var(--list)",
                border: "1px solid var(--border)",
                display: "flex",
                flexDirection: "column",
                gap: 10,
              }}
            >
              {/* 第一行：类型（全部 | 课程 | 听书 | 电子书） */}
              <div style={{ display: "flex", alignItems: "flex-start", gap: 12 }}>
                <span
                  style={{
                    width: 42,
                    flexShrink: 0,
                    fontSize: 12.5,
                    fontWeight: 600,
                    color: "var(--muted)",
                    lineHeight: "27px",
                  }}
                >
                  类型
                </span>
                <div style={{ display: "flex", flexWrap: "wrap", gap: 6, flex: 1 }}>
                  {productTypes.map((opt) => (
                    <FilterPill
                      key={opt.value}
                      testId={`catalog-type-${opt.value}`}
                      active={productType === opt.value}
                      onClick={() => void selectProductType(opt.value)}
                    >
                      {opt.name}
                    </FilterPill>
                  ))}
                </div>
              </div>

              <div style={{ height: 1, background: "var(--border)", opacity: 0.65 }} />

              {/* 第二行：分类（全部分类 | 心理学 | 自然科学 | 年度日更 | 金融学 ...） */}
              <div style={{ display: "flex", alignItems: "flex-start", gap: 12 }}>
                <span
                  style={{
                    width: 42,
                    flexShrink: 0,
                    fontSize: 12.5,
                    fontWeight: 600,
                    color: "var(--muted)",
                    lineHeight: "27px",
                  }}
                >
                  分类
                </span>
                <div style={{ display: "flex", flexWrap: "wrap", gap: 5, flex: 1 }}>
                  {navigations.length === 0 && loadingFilter ? (
                    <span style={{ fontSize: 12, color: "var(--muted)", lineHeight: "27px" }}>正在加载学科分类…</span>
                  ) : (
                    navigations.map((opt, idx) => {
                      const active =
                        navigationId === opt.value ||
                        (navigationId === "" &&
                          idx === 0 &&
                          (opt.value === "" || opt.name === "全部分类" || opt.name === "全部"));
                      return (
                        <FilterPill
                          key={`${opt.value || "all"}-${opt.name}`}
                          testId={`catalog-nav-${opt.name}`}
                          active={active}
                          onClick={() => void selectNavigation(opt)}
                        >
                          {opt.name}
                        </FilterPill>
                      );
                    })
                  )}
                </div>
              </div>

              {/* 第三行：二级细分标签（所选分类含 subOptions 时平滑展示） */}
              {subOptions.length > 0 && (
                <div
                  data-testid="catalog-sub-options"
                  style={{
                    display: "flex",
                    alignItems: "flex-start",
                    gap: 12,
                    animation: "sip-fade-in 140ms ease-out",
                  }}
                >
                  <span
                    style={{
                      width: 42,
                      flexShrink: 0,
                      fontSize: 12,
                      fontWeight: 500,
                      color: "var(--muted)",
                      lineHeight: "29px",
                    }}
                  >
                    细分
                  </span>
                  <div
                    style={{
                      display: "flex",
                      flexWrap: "wrap",
                      gap: 5,
                      flex: 1,
                      padding: "5px 8px",
                      borderRadius: 8,
                      background: "var(--paper)",
                      border: "1px solid var(--border)",
                    }}
                  >
                    {subOptions.map((sub, subIdx) => {
                      const active =
                        labelId === sub.value ||
                        (labelId === "" && subIdx === 0 && (sub.value === "" || sub.name === "全部"));
                      return (
                        <FilterPill
                          key={`${sub.value || "suball"}-${sub.name}`}
                          testId={`catalog-sub-${sub.name}`}
                          active={active}
                          onClick={() => void selectSubOption(sub)}
                        >
                          {sub.name}
                        </FilterPill>
                      );
                    })}
                  </div>
                </div>
              )}
            </section>
          )}

          {/* 结果统计与排序栏 */}
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              gap: 12,
              paddingBottom: 8,
              borderBottom: "1px solid var(--border)",
            }}
          >
            <div data-testid="catalog-result-count" style={{ fontSize: 13, color: "var(--muted)" }}>
              已为你找到{" "}
              <span
                style={{
                  fontWeight: 600,
                  fontFamily: "var(--font-mono)",
                  color: "var(--accent)",
                }}
              >
                {displayTotal}
              </span>{" "}
              个内容
            </div>

            {!isSearchMode && (
              <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                {sort === "NEW" && (productType === "2" || productType === "0") && (
                  <span
                    data-testid="catalog-sort-new-hint"
                    style={{
                      fontSize: 11.5,
                      color: "var(--muted)",
                      opacity: 0.8,
                      marginRight: 4,
                      whiteSpace: "nowrap",
                    }}
                  >
                    按得到上架时间排序
                  </span>
                )}
                {sorts.map((s) => {
                  const active = sort === s.value;
                  return (
                    <button
                      key={s.value}
                      type="button"
                      data-testid={`catalog-sort-${s.value}`}
                      title={s.value === "NEW" ? "按得到官方最新上架/入库时间排序" : undefined}
                      onClick={() => void selectSort(s.value)}
                      style={{
                        height: 26,
                        padding: "0 10px",
                        borderRadius: 6,
                        fontSize: 12.5,
                        fontWeight: active ? 600 : 400,
                        background: active ? "var(--card)" : "transparent",
                        color: active ? "var(--accent)" : "var(--muted)",
                        border: `1px solid ${active ? "var(--border)" : "transparent"}`,
                      }}
                    >
                      {s.name}
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          {/* 错误提示条 */}
          {activeError && (
            <div
              style={{
                display: "flex",
                alignItems: "center",
                justifyContent: "space-between",
                gap: 12,
                padding: "12px 16px",
                borderRadius: 9,
                background: "var(--list)",
                border: "1px solid var(--border)",
                fontSize: 13,
                color: "var(--ink)",
              }}
            >
              <span>{activeError}</span>
              <Button variant="secondary" size="sm" icon={<RefreshCw size={12.5} />} onClick={() => void reloadAll()}>
                重试
              </Button>
            </div>
          )}

          {/* 卡片列表网格 */}
          {isInitialLoading ? (
            <div style={{ padding: "56px 0", display: "flex", justifyContent: "center" }}>
              <Spinner label={isSearchMode ? `正在搜索「${activeSearchQuery}」…` : "正在加载官方全库内容…"} />
            </div>
          ) : displayList.length === 0 ? (
            <EmptyState
              title={isSearchMode ? `未找到与「${activeSearchQuery}」相关的内容` : "当前筛选下暂无内容"}
              description={
                isSearchMode
                  ? "试试换个书名、课程名或讲师关键词，或返回全部分类浏览。"
                  : "可切换其他学科分类、内容类型或排序方式。"
              }
              action={
                isSearchMode ? (
                  <Button variant="secondary" onClick={clearSearch}>
                    返回全部分类
                  </Button>
                ) : (
                  <Button variant="secondary" onClick={() => void selectProductType("0")}>
                    重置为全部内容
                  </Button>
                )
              }
            />
          ) : (
            <>
              <section
                data-testid="catalog-grid"
                style={{
                  display: "grid",
                  gridTemplateColumns: "repeat(auto-fill, minmax(308px, 1fr))",
                  gap: 14,
                  opacity: loadingProducts || searching ? 0.62 : 1,
                  transition: "opacity 140ms ease",
                }}
              >
                {displayList.map((item) => (
                  <CatalogCard key={`${item.kind}-${item.enid}`} item={item} onOpen={handleOpenCard} />
                ))}
              </section>

              {/* 分页底栏：手动「加载更多」按钮 + 滚动到底部自动触发 */}
              {!isSearchMode && hasMore && (
                <div style={{ display: "flex", justifyContent: "center", paddingTop: 10 }}>
                  <Button
                    variant="secondary"
                    size="lg"
                    data-testid="catalog-load-more"
                    disabled={loadingMore}
                    onClick={() => void loadMore()}
                  >
                    {loadingMore ? (
                      <>
                        <Loader2 size={14} style={{ animation: "sip-spin 800ms linear infinite" }} />
                        <span>正在加载更多…</span>
                      </>
                    ) : (
                      <span>加载更多</span>
                    )}
                  </Button>
                </div>
              )}

              {!isSearchMode && !hasMore && displayList.length >= 12 && (
                <div style={{ textAlign: "center", fontSize: 12, color: "var(--muted)", paddingTop: 8, opacity: 0.75 }}>
                  — 已展示当前分类全部 {displayList.length} 项内容 —
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}

export default CatalogView;

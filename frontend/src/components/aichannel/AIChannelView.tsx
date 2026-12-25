import React, { useEffect, useLayoutEffect, useMemo, useRef } from "react";
import { BookOpen, Clock, PlayCircle, RefreshCw, Search, Sparkles, X } from "lucide-react";
import { fmtDuration, imgUrl, type AIChannelItem, type AIChannelTopic } from "../../api/client";
import { useAIChannelStore, type AIChannelDifficulty } from "../../stores/aichannel";
import { useAppStore } from "../../stores/app";
import { Button, EmptyState, Spinner } from "../common";
import "./aichannel.css";

const DIFFICULTY_OPTIONS: { value: AIChannelDifficulty; label: string }[] = [
  { value: 0, label: "全部" },
  { value: 1, label: "入门" },
  { value: 2, label: "进阶" },
  { value: 3, label: "高阶" },
];

function difficultyText(level?: number): string {
  switch (level) {
    case 1:
      return "入门";
    case 2:
      return "进阶";
    case 3:
      return "高阶";
    default:
      return "";
  }
}

function itemTypeLabel(item: AIChannelItem): string {
  if (item.hasVideo || item.productType === 65) return "视频";
  return "课程";
}

function formatSubscribers(n?: number): string {
  if (!n || n <= 0) return "";
  if (n >= 10000) return `${(n / 10000).toFixed(1).replace(/\.0$/, "")} 万人订阅`;
  return `${n.toLocaleString()} 人订阅`;
}

function itemUniqueKey(item: AIChannelItem): string {
  return `${item.productType}-${item.productId}-${item.enId || item.classEnId || item.title}`;
}

export function AIChannelView() {
  const navigate = useAppStore((s) => s.navigate);

  const overview = useAIChannelStore((s) => s.overview);
  const activeCategoryId = useAIChannelStore((s) => s.activeCategoryId);
  const activeTopicId = useAIChannelStore((s) => s.activeTopicId);
  const topicItems = useAIChannelStore((s) => s.topicItems);
  const difficulty = useAIChannelStore((s) => s.difficulty);
  const searchQuery = useAIChannelStore((s) => s.searchQuery);
  const scrollTop = useAIChannelStore((s) => s.scrollTop);
  const loadingOverview = useAIChannelStore((s) => s.loadingOverview);
  const loadingTopicId = useAIChannelStore((s) => s.loadingTopicId);
  const error = useAIChannelStore((s) => s.error);
  const topicError = useAIChannelStore((s) => s.topicError);

  const loadOverview = useAIChannelStore((s) => s.loadOverview);
  const loadTopic = useAIChannelStore((s) => s.loadTopic);
  const setActiveCategoryId = useAIChannelStore((s) => s.setActiveCategoryId);
  const setActiveTopicId = useAIChannelStore((s) => s.setActiveTopicId);
  const setDifficulty = useAIChannelStore((s) => s.setDifficulty);
  const setSearchQuery = useAIChannelStore((s) => s.setSearchQuery);
  const setScrollTop = useAIChannelStore((s) => s.setScrollTop);

  const stageRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    void loadOverview(false);
  }, [loadOverview]);

  useLayoutEffect(() => {
    if (stageRef.current && scrollTop > 0) {
      stageRef.current.scrollTop = scrollTop;
    }
  }, [scrollTop, activeCategoryId, activeTopicId]);

  const categories = overview?.categories ?? [];
  const activeCategory = useMemo(
    () => categories.find((c) => c.categoryId === activeCategoryId) ?? categories[0] ?? null,
    [categories, activeCategoryId],
  );

  const topics: AIChannelTopic[] = activeCategory?.list ?? [];
  const activeTopic = useMemo(
    () => topics.find((t) => t.id === activeTopicId) ?? topics[0] ?? null,
    [topics, activeTopicId],
  );

  const trimmedQuery = searchQuery.trim().toLowerCase();

  // 当前专题或当前分类已加载专题聚合（支持实时搜索跨专题检索）
  const visibleItems = useMemo(() => {
    const matchesFilters = (item: AIChannelItem, topicTitle = "") => {
      if (difficulty !== 0 && item.difficultyLevel !== difficulty) return false;
      if (!trimmedQuery) return true;
      const haystack = `${item.title || ""} ${item.summary || ""} ${item.sourceName || ""} ${topicTitle}`.toLowerCase();
      return haystack.includes(trimmedQuery);
    };

    if (trimmedQuery) {
      const seen = new Set<string>();
      const out: AIChannelItem[] = [];
      for (const t of topics) {
        const resolved = topicItems[t.id] ?? t;
        const list = Array.isArray(resolved.items) ? resolved.items : [];
        for (const item of list) {
          if (!matchesFilters(item, t.title)) continue;
          const k = itemUniqueKey(item);
          if (seen.has(k)) continue;
          seen.add(k);
          out.push(item);
        }
      }
      return out;
    }

    if (!activeTopic) return [];
    const resolved = topicItems[activeTopic.id] ?? activeTopic;
    const list = Array.isArray(resolved.items) ? resolved.items : [];
    return list.filter((item) => matchesFilters(item, activeTopic.title));
  }, [activeTopic, difficulty, topicItems, topics, trimmedQuery]);

  const handleOpenItem = (item: AIChannelItem) => {
    if (item.productType === 65 && item.enId) {
      navigate({
        view: "lesson",
        kind: "course",
        enid: item.enId,
        productEnid: item.classEnId || undefined,
        fromAIChannel: true,
      });
      return;
    }
    if (item.classEnId) {
      navigate({
        view: "course",
        enid: item.classEnId,
        fromAIChannel: true,
      });
      return;
    }
    if (item.enId) {
      navigate({
        view: "lesson",
        kind: "course",
        enid: item.enId,
        fromAIChannel: true,
      });
    }
  };

  const info = overview?.info;
  const vip = overview?.vip;
  const vipTip = vip?.tip || info?.tips?.[0] || (vip?.isVip ? "VIP 会员有效" : "");
  const isVip = Boolean(vip?.isVip ?? info?.isVip);
  const subscribersText = formatSubscribers(info?.totalSubscribers);
  const isTopicLoading = Boolean(activeTopic && loadingTopicId === activeTopic.id && visibleItems.length === 0);

  return (
    <div className="dd-aic-shell" data-testid="aichannel-view">
      {/* 紧凑纸感顶栏：Logo + 标题 + 订阅数 + VIP + 刷新 + 搜索 + 一级分类 + 难度筛选 */}
      <header className="dd-aic-header">
        <div className="dd-aic-head-top">
          <div className="dd-aic-brand">
            {info?.logo ? (
              <img src={imgUrl(info.logo)} alt={info.title || "AI 学习圈"} className="dd-aic-logo" />
            ) : (
              <span className="dd-aic-logo-fallback" aria-hidden>
                <Sparkles size={16} />
              </span>
            )}
            <div className="dd-aic-title-group">
              <div className="dd-aic-title-row">
                <h1 className="dd-aic-title">{info?.title || "AI 学习圈"}</h1>
                {subscribersText ? (
                  <span className="dd-aic-meta-pill" data-testid="aichannel-subscribers">
                    {subscribersText}
                  </span>
                ) : null}
                {vipTip ? (
                  <span
                    className={`dd-aic-meta-pill ${isVip ? "is-vip" : ""}`}
                    data-testid="aichannel-vip-tip"
                  >
                    {vipTip}
                  </span>
                ) : null}
              </div>
              {info?.description ? (
                <div className="dd-aic-subtitle" title={info.description}>
                  {info.description}
                </div>
              ) : null}
            </div>
          </div>

          <div className="dd-aic-head-actions">
            <div className="dd-aic-search-wrap">
              <Search size={13} style={{ color: "var(--muted)", flexShrink: 0 }} />
              <input
                type="text"
                className="dd-aic-search-input"
                placeholder="筛选当前分类专题与课程…"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                data-testid="aichannel-search-input"
              />
              {searchQuery ? (
                <button
                  type="button"
                  className="dd-aic-search-clear"
                  aria-label="清空搜索"
                  onClick={() => setSearchQuery("")}
                >
                  <X size={12} />
                </button>
              ) : null}
            </div>
            <Button
              size="sm"
              variant="ghost"
              loading={loadingOverview}
              icon={<RefreshCw size={13} />}
              onClick={() => void loadOverview(true)}
              data-testid="aichannel-refresh-btn"
            >
              刷新
            </Button>
          </div>
        </div>

        <div className="dd-aic-nav-row">
          <div className="dd-aic-cat-tabs" role="tablist" aria-label="AI 学习圈分类">
            {categories.map((cat) => {
              const active = activeCategory?.categoryId === cat.categoryId;
              return (
                <button
                  key={cat.categoryId}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  data-testid={`aichannel-cat-${cat.categoryId}`}
                  className={`dd-aic-cat-tab ${active ? "is-active" : ""}`}
                  onClick={() => setActiveCategoryId(cat.categoryId)}
                >
                  {cat.categoryName}
                </button>
              );
            })}
          </div>

          <div className="dd-aic-diff-pills" role="group" aria-label="难度筛选">
            {DIFFICULTY_OPTIONS.map((opt) => {
              const active = difficulty === opt.value;
              return (
                <button
                  key={opt.value}
                  type="button"
                  data-testid={`aichannel-diff-${opt.value}`}
                  className={`dd-aic-diff-pill ${active ? "is-active" : ""}`}
                  onClick={() => setDifficulty(opt.value)}
                >
                  {opt.label}
                </button>
              );
            })}
          </div>
        </div>
      </header>

      {/* 主体：未就绪 / 错误 / 双栏专题+卡片 */}
      {loadingOverview && !overview ? (
        <div className="dd-aic-center">
          <Spinner size={18} label="正在加载 AI 学习圈…" />
        </div>
      ) : error && !overview ? (
        <div className="dd-aic-center">
          <EmptyState
            title="加载 AI 学习圈失败"
            description={error}
            action={
              <Button size="sm" variant="primary" onClick={() => void loadOverview(true)}>
                重试
              </Button>
            }
          />
        </div>
      ) : categories.length === 0 ? (
        <div className="dd-aic-center">
          <EmptyState title="暂无可展示的专题" description="请点击右上角刷新重试。" />
        </div>
      ) : (
        <div className="dd-aic-body">
          {/* 左栏二级专题 */}
          <aside className="dd-aic-topics" data-testid="aichannel-topic-list">
            {topics.map((topic) => {
              const cached = topicItems[topic.id];
              const count = topic.length || cached?.items?.length || topic.items?.length || 0;
              const active = activeTopic?.id === topic.id;
              return (
                <button
                  key={topic.id}
                  type="button"
                  data-testid={`aichannel-topic-${topic.id}`}
                  className={`dd-aic-topic-btn ${active ? "is-active" : ""}`}
                  onClick={() => setActiveTopicId(topic.id)}
                >
                  <span className="dd-aic-topic-name" title={topic.title}>
                    {topic.title}
                  </span>
                  <span className="dd-aic-topic-count">{count}</span>
                </button>
              );
            })}
          </aside>

          {/* 右栏卡片网格 */}
          <div
            ref={stageRef}
            className="dd-aic-stage"
            onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
          >
            <div className="dd-aic-stage-head">
              <div style={{ display: "flex", alignItems: "baseline", gap: 10, flexWrap: "wrap" }}>
                <h2 className="dd-aic-stage-title">
                  {trimmedQuery
                    ? `搜索「${searchQuery.trim()}」`
                    : activeTopic?.title || activeCategory?.categoryName || "精选内容"}
                </h2>
                {!trimmedQuery && activeTopic?.intro ? (
                  <span className="dd-aic-stage-desc">{activeTopic.intro}</span>
                ) : null}
              </div>
              <span className="dd-aic-topic-count">{visibleItems.length} 项</span>
            </div>

            {isTopicLoading ? (
              <div className="dd-aic-center">
                <Spinner size={16} label="正在加载专题内容…" />
              </div>
            ) : topicError && visibleItems.length === 0 && activeTopic ? (
              <div className="dd-aic-center">
                <EmptyState
                  compact
                  title="专题内容加载失败"
                  description={topicError}
                  action={
                    <Button size="sm" variant="secondary" onClick={() => void loadTopic(activeTopic.id, true)}>
                      重试
                    </Button>
                  }
                />
              </div>
            ) : visibleItems.length === 0 ? (
              <div className="dd-aic-center">
                <EmptyState
                  compact
                  title="没有符合条件的内容"
                  description={trimmedQuery || difficulty !== 0 ? "试试切换难度或清空搜索词。" : "该专题暂无内容。"}
                />
              </div>
            ) : (
              <div className="dd-aic-grid" data-testid="aichannel-grid">
                {visibleItems.map((item) => {
                  const typeText = itemTypeLabel(item);
                  const diffLabel = difficultyText(item.difficultyLevel);
                  const done = item.isRead || item.progress >= 100;
                  const progLabel = done
                    ? "已学"
                    : item.progress > 0
                      ? `已学 ${item.progress}%`
                      : "";
                  return (
                    <button
                      key={itemUniqueKey(item)}
                      type="button"
                      className="dd-aic-card"
                      data-testid={`aichannel-item-${item.enId || item.productId}`}
                      onClick={() => handleOpenItem(item)}
                    >
                      <div className="dd-aic-cover-wrap">
                        {item.cover ? (
                          <img src={imgUrl(item.cover)} alt={item.title} className="dd-aic-cover" loading="lazy" />
                        ) : (
                          <div className="dd-aic-cover-fallback">
                            {typeText === "视频" ? <PlayCircle size={22} /> : <BookOpen size={22} />}
                          </div>
                        )}
                        <span className="dd-aic-type-tag">
                          {typeText === "视频" ? <PlayCircle size={11} /> : <BookOpen size={11} />}
                          {typeText}
                        </span>
                      </div>

                      <div className="dd-aic-card-body">
                        <div className="dd-aic-card-title">{item.title}</div>
                        {item.summary ? (
                          <div className="dd-aic-card-summary">{item.summary}</div>
                        ) : null}
                        <div className="dd-aic-card-foot">
                          <span className="dd-aic-card-meta-left">
                            {diffLabel ? <span>{diffLabel}</span> : null}
                            {item.duration > 0 ? (
                              <span style={{ display: "inline-flex", alignItems: "center", gap: 3 }}>
                                <Clock size={11} />
                                {fmtDuration(item.duration)}
                              </span>
                            ) : null}
                          </span>
                          {progLabel ? (
                            <span className={`dd-aic-card-progress ${done ? "is-done" : ""}`}>
                              {progLabel}
                            </span>
                          ) : null}
                        </div>
                      </div>
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export default AIChannelView;

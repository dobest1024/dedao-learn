import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowLeft,
  BookOpen,
  ChevronDown,
  ChevronUp,
  Heart,
  Lock,
  LogIn,
  MessageSquareQuote,
  RefreshCw,
} from "lucide-react";
import { api, imgUrl, type EbookDetail } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { parseCatalogScore } from "../../stores/catalog";
import { Button, EmptyState, Spinner } from "../common";

export interface EbookDetailViewProps {
  enid?: string;
}

/** 安全清洗简介或书评文本：将常见段落/换行 HTML 转为换行并剥离全部标签，杜绝 XSS 与裸标签 */
export function cleanBookText(raw?: string | null): string {
  if (!raw) return "";
  return raw
    .replace(/<br\s*\/?>/gi, "\n")
    .replace(/<\/(p|div|li|h[1-6])>/gi, "\n")
    .replace(/<[^>]+>/g, "")
    .replace(/&nbsp;/gi, " ")
    .replace(/&quot;/gi, '"')
    .replace(/&#39;/gi, "'")
    .replace(/&lt;/gi, "<")
    .replace(/&gt;/gi, ">")
    .replace(/&amp;/gi, "&")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

function formatWordCount(count?: number): string {
  if (!count || count <= 0) return "";
  if (count >= 10000) {
    return `${(count / 10000).toFixed(1).replace(/\.0$/, "")} 万字`;
  }
  if (count >= 1000) {
    return `${(count / 1000).toFixed(1).replace(/\.0$/, "")} 千字`;
  }
  return `${count} 字`;
}

function formatFlexibleTime(val?: string | number | null): string {
  if (val === undefined || val === null || val === "") return "";
  if (typeof val === "number") {
    if (val <= 0) return "";
    const ms = val > 1e12 ? val : val * 1000;
    const d = new Date(ms);
    if (Number.isNaN(d.getTime())) return "";
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  }
  const s = String(val).trim();
  if (/^\d{10,13}$/.test(s)) {
    return formatFlexibleTime(Number(s));
  }
  return s;
}

function DetailStars({ scoreRaw }: { scoreRaw?: string | number | null }) {
  const score = parseCatalogScore(scoreRaw);
  if (score === null) return null;
  const pct = Math.max(0, Math.min(100, (score / 5) * 100));
  return (
    <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
      <span
        style={{
          position: "relative",
          display: "inline-block",
          fontSize: 13,
          letterSpacing: "1.5px",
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
          fontSize: 13.5,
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

/**
 * 电子书公开详情页（`GET /api/ebook/{enid}/detail`）：
 * 展示高清封面、作者、出版社、评分、字数、完整简介、目录预览与热门书评列表，
 * 支持一键进入 `EbookReader` 在线阅读/试读，以及返回「官方全库」恢复列表上下文。
 */
export function EbookDetailView(props: EbookDetailViewProps) {
  const route = useAppStore((s) => s.route);
  const loggedIn = useAppStore((s) => s.loggedIn);
  const navigate = useAppStore((s) => s.navigate);
  const goBack = useAppStore((s) => s.goBack);
  const setLoginModalOpen = useAppStore((s) => s.setLoginModalOpen);
  const toast = useAppStore((s) => s.toast);

  const enid = props.enid || route.enid || "";
  const fromCatalog = Boolean(route.fromCatalog);

  const [detail, setDetail] = useState<EbookDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [tocExpanded, setTocExpanded] = useState(false);
  const [permPromptOpen, setPermPromptOpen] = useState(false);
  const [coverBroken, setCoverBroken] = useState(false);
  const hasDetailForEnidRef = useRef<string>("");

  const load = useCallback(
    async (refresh = false) => {
      if (!enid) return;
      const keepVisible = refresh && hasDetailForEnidRef.current === enid;
      if (keepVisible) {
        setRefreshing(true);
      } else {
        hasDetailForEnidRef.current = "";
        setLoading(true);
      }
      setError(null);
      setPermPromptOpen(false);
      if (!keepVisible) setCoverBroken(false);
      try {
        const res = await api.ebookDetail(enid, refresh);
        hasDetailForEnidRef.current = enid;
        setDetail(res);
        if (refresh) {
          toast("已刷新电子书详情", "success");
        }
      } catch (e) {
        if (keepVisible) {
          toast((e as Error).message || "刷新电子书详情失败", "error");
        } else {
          hasDetailForEnidRef.current = "";
          setError((e as Error).message || "加载电子书详情失败");
        }
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [enid, toast],
  );

  useEffect(() => {
    setTocExpanded(false);
    void load(false);
  }, [load, loggedIn]);

  const handleBack = () => {
    if (fromCatalog) {
      navigate({ view: "catalog" });
    } else {
      goBack();
    }
  };

  const canEnterReader = useMemo(() => {
    if (!detail) return false;
    if (detail.canRead === true || detail.isBuy) return true;
    if (detail.canRead === false) return false;
    return Boolean(detail.chapters && detail.chapters.length > 0);
  }, [detail]);

  const openReader = (chapterIdx?: number) => {
    if (!detail) return;
    if (!canEnterReader) {
      setPermPromptOpen(true);
      return;
    }
    navigate({
      view: "ebookReader",
      enid: detail.enid,
      fromCatalog,
      fromEbookDetail: true,
      tab: chapterIdx !== undefined ? String(chapterIdx) : undefined,
    });
  };

  const cleanIntro = useMemo(() => cleanBookText(detail?.intro), [detail?.intro]);
  const chapters = detail?.chapters || [];
  const visibleChapters = tocExpanded ? chapters : chapters.slice(0, 16);
  const comments = detail?.comments || [];

  return (
    <div
      data-testid="ebook-detail-view"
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
        <div className="wails-no-drag" style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0 }}>
          <button
            type="button"
            data-testid="back-to-catalog-btn"
            onClick={handleBack}
            className="sip-btn sip-btn--secondary sip-btn--sm"
            style={{ gap: 5 }}
          >
            <ArrowLeft size={13} />
            <span>{fromCatalog ? "返回官方全库" : "返回"}</span>
          </button>
          <span
            style={{
              fontSize: 13,
              fontWeight: 600,
              color: "var(--ink)",
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
            }}
          >
            {detail?.title || "电子书详情"}
          </span>
        </div>

        <div className="wails-no-drag" style={{ display: "flex", alignItems: "center", gap: 8 }}>
          <Button
            variant="ghost"
            size="icon"
            title="刷新详情"
            data-testid="ebook-detail-refresh-btn"
            disabled={loading || refreshing}
            onClick={() => void load(true)}
          >
            <RefreshCw
              size={13.5}
              style={loading || refreshing ? { animation: "sip-spin 760ms linear infinite" } : undefined}
            />
          </Button>
          {detail && (
            <Button
              variant="primary"
              size="sm"
              icon={<BookOpen size={13} />}
              onClick={() => openReader()}
            >
              {detail.isBuy ? "开始阅读" : "在线试读"}
            </Button>
          )}
        </div>
      </header>

      {/* 主体区 */}
      <div style={{ flex: 1, minHeight: 0, overflowY: "auto", padding: "30px 28px 52px" }}>
        {loading ? (
          <div style={{ padding: "64px 0", display: "flex", justifyContent: "center" }}>
            <Spinner label="正在加载电子书详情与书评…" />
          </div>
        ) : error || !detail ? (
          <div style={{ maxWidth: 520, margin: "40px auto" }}>
            <EmptyState
              title="电子书详情加载失败"
              description={error || "未找到该电子书信息"}
              action={
                <div style={{ display: "flex", gap: 8 }}>
                  <Button variant="secondary" onClick={handleBack}>
                    {fromCatalog ? "返回官方全库" : "返回"}
                  </Button>
                  <Button variant="primary" onClick={() => void load(true)}>
                    重试
                  </Button>
                </div>
              }
            />
          </div>
        ) : (
          <div style={{ maxWidth: 800, margin: "0 auto", display: "flex", flexDirection: "column", gap: 28 }}>
            {/* 头部书籍卡片 */}
            <section
              style={{
                display: "flex",
                gap: 24,
                alignItems: "flex-start",
                padding: "22px 24px",
                borderRadius: 12,
                background: "var(--list)",
                border: "1px solid var(--border)",
              }}
            >
              {/* 高清 3:4 书封 */}
              <div
                style={{
                  width: 128,
                  height: 172,
                  borderRadius: 8,
                  overflow: "hidden",
                  flexShrink: 0,
                  background: "var(--card)",
                  border: "1px solid var(--border)",
                  boxShadow: "0 6px 18px rgba(0, 0, 0, 0.08)",
                }}
              >
                {detail.cover && !coverBroken ? (
                  <img
                    src={imgUrl(detail.cover)}
                    alt={detail.title}
                    onError={() => setCoverBroken(true)}
                    style={{ width: "100%", height: "100%", objectFit: "cover", display: "block" }}
                  />
                ) : (
                  <div
                    style={{
                      width: "100%",
                      height: "100%",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      padding: 12,
                      textAlign: "center",
                      fontFamily: "var(--font-serif)",
                      fontSize: 16,
                      fontWeight: 600,
                      color: "var(--muted)",
                    }}
                  >
                    {detail.title}
                  </div>
                )}
              </div>

              {/* 书目信息 */}
              <div style={{ flex: 1, minWidth: 0, display: "flex", flexDirection: "column", gap: 10 }}>
                <div>
                  <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 6, marginBottom: 6 }}>
                    <span
                      style={{
                        padding: "2px 7px",
                        borderRadius: 4,
                        fontSize: 11,
                        fontWeight: 600,
                        background: "var(--paper)",
                        border: "1px solid var(--border)",
                        color: "var(--muted)",
                      }}
                    >
                      电子书
                    </span>
                    {detail.isVip && (
                      <span
                        style={{
                          padding: "2px 7px",
                          borderRadius: 4,
                          fontSize: 11,
                          fontWeight: 600,
                          background: "color-mix(in srgb, var(--accent-dot) 12%, var(--paper))",
                          border: "1px solid color-mix(in srgb, var(--accent-dot) 35%, var(--border))",
                          color: "var(--accent)",
                        }}
                      >
                        电子书会员可读
                      </span>
                    )}
                    {detail.isBuy && (
                      <span
                        style={{
                          padding: "2px 7px",
                          borderRadius: 4,
                          fontSize: 11,
                          fontWeight: 600,
                          background: "var(--paper)",
                          border: "1px solid var(--border)",
                          color: "var(--ink)",
                        }}
                      >
                        已购
                      </span>
                    )}
                  </div>

                  <h1
                    style={{
                      margin: 0,
                      fontFamily: "var(--font-serif)",
                      fontSize: 23,
                      fontWeight: 600,
                      lineHeight: 1.35,
                      color: "var(--ink)",
                    }}
                  >
                    {detail.title}
                  </h1>
                </div>

                <div
                  style={{
                    display: "flex",
                    flexDirection: "column",
                    gap: 4,
                    fontSize: 13,
                    color: "var(--muted)",
                  }}
                >
                  {detail.author && <div>作者：{detail.author}</div>}
                  {(detail.publisher || detail.publishTime) && (
                    <div>
                      {detail.publisher ? `出版社：${detail.publisher}` : ""}
                      {detail.publisher && detail.publishTime ? " · " : ""}
                      {detail.publishTime ? `出版：${formatFlexibleTime(detail.publishTime)}` : ""}
                    </div>
                  )}
                </div>

                {/* 评分与字数指标条 */}
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    flexWrap: "wrap",
                    gap: 14,
                    paddingTop: 2,
                    fontSize: 12.5,
                    color: "var(--muted)",
                  }}
                >
                  <DetailStars scoreRaw={detail.score} />
                  {detail.doubanScore && parseCatalogScore(detail.doubanScore) !== null && (
                    <span>豆瓣 {detail.doubanScore}</span>
                  )}
                  {formatWordCount(detail.wordCount) && <span>篇幅 {formatWordCount(detail.wordCount)}</span>}
                  {detail.priceDesc && !detail.isBuy && <span>{detail.priceDesc}</span>}
                </div>

                {/* 操作按钮栏 */}
                <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 10, paddingTop: 6 }}>
                  <Button
                    variant="primary"
                    size="lg"
                    data-testid="ebook-start-read-btn"
                    icon={<BookOpen size={14} />}
                    onClick={() => openReader()}
                  >
                    {detail.isBuy ? "开始阅读" : canEnterReader ? "开始阅读 / 在线试读" : "在线试读"}
                  </Button>

                  {!canEnterReader && !loggedIn && (
                    <Button
                      variant="secondary"
                      size="lg"
                      icon={<LogIn size={14} />}
                      onClick={() => setLoginModalOpen(true)}
                    >
                      登录会员 / 已购账号阅读
                    </Button>
                  )}
                </div>

                {/* 无阅读权限时的友好内嵌提示卡 */}
                {(permPromptOpen || !canEnterReader) && (
                  <div
                    data-testid="ebook-permission-hint"
                    style={{
                      marginTop: 4,
                      padding: "10px 13px",
                      borderRadius: 8,
                      background: "var(--paper)",
                      border: "1px solid var(--border)",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "space-between",
                      flexWrap: "wrap",
                      gap: 10,
                      fontSize: 12.5,
                      color: "var(--muted)",
                    }}
                  >
                    <span style={{ display: "inline-flex", alignItems: "center", gap: 7 }}>
                      <Lock size={13.5} style={{ color: "var(--accent)", flexShrink: 0 }} />
                      <span>
                        {!loggedIn
                          ? "当前为免登录浏览模式，登录已购或电子书会员账号后即可在线阅读矢量排版正文。"
                          : "当前账号暂未购买本书或未开通电子书会员，暂时无法加载完整书页。"}
                      </span>
                    </span>
                    {!loggedIn && (
                      <Button variant="secondary" size="sm" onClick={() => setLoginModalOpen(true)}>
                        立即登录
                      </Button>
                    )}
                  </div>
                )}
              </div>
            </section>

            {/* 内容简介 */}
            {cleanIntro && (
              <section>
                <h2
                  style={{
                    margin: "0 0 12px",
                    fontSize: 15,
                    fontWeight: 600,
                    fontFamily: "var(--font-serif)",
                    color: "var(--ink)",
                  }}
                >
                  内容简介
                </h2>
                <div
                  style={{
                    padding: "18px 22px",
                    borderRadius: 10,
                    background: "var(--paper)",
                    border: "1px solid var(--border)",
                    fontFamily: "var(--font-serif)",
                    fontSize: 15,
                    lineHeight: 1.85,
                    color: "var(--ink)",
                    whiteSpace: "pre-wrap",
                  }}
                >
                  {cleanIntro}
                </div>
              </section>
            )}

            {/* 目录预览 */}
            <section>
              <div
                style={{
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  marginBottom: 12,
                }}
              >
                <h2
                  style={{
                    margin: 0,
                    fontSize: 15,
                    fontWeight: 600,
                    fontFamily: "var(--font-serif)",
                    color: "var(--ink)",
                  }}
                >
                  目录预览 {chapters.length > 0 ? `（共 ${chapters.length} 章）` : ""}
                </h2>
                {chapters.length > 16 && (
                  <Button
                    variant="ghost"
                    size="sm"
                    icon={tocExpanded ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
                    onClick={() => setTocExpanded((v) => !v)}
                  >
                    {tocExpanded ? "收起目录" : `展开全部 ${chapters.length} 章`}
                  </Button>
                )}
              </div>

              {chapters.length === 0 ? (
                <div
                  style={{
                    padding: "16px 20px",
                    borderRadius: 10,
                    background: "var(--list)",
                    border: "1px solid var(--border)",
                    fontSize: 13,
                    color: "var(--muted)",
                  }}
                >
                  {!loggedIn
                    ? "登录得到账号（已购或电子书会员）后即可拉取完整交互章节目录与矢量排版书页。"
                    : "本书暂未公开在线章节目录预览。"}
                </div>
              ) : (
                <div
                  data-testid="ebook-detail-toc"
                  style={{
                    borderRadius: 10,
                    background: "var(--list)",
                    border: "1px solid var(--border)",
                    padding: "8px 10px",
                    display: "grid",
                    gridTemplateColumns: "repeat(auto-fill, minmax(260px, 1fr))",
                    gap: 4,
                  }}
                >
                  {visibleChapters.map((ch, idx) => {
                    const indent = ch.level && ch.level > 1 ? Math.min(2, ch.level - 1) * 12 : 0;
                    return (
                      <button
                        key={`${ch.chapterId}-${idx}`}
                        type="button"
                        onClick={() => openReader(idx)}
                        style={{
                          padding: `8px 10px 8px ${10 + indent}px`,
                          borderRadius: 7,
                          textAlign: "left",
                          fontSize: ch.level && ch.level > 1 ? 12.5 : 13,
                          fontWeight: !ch.level || ch.level <= 1 ? 500 : 400,
                          color: ch.level && ch.level > 1 ? "var(--muted)" : "var(--ink)",
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "space-between",
                          gap: 8,
                          background: "transparent",
                        }}
                        onMouseEnter={(e) => (e.currentTarget.style.background = "var(--paper)")}
                        onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                      >
                        <span
                          style={{
                            overflow: "hidden",
                            textOverflow: "ellipsis",
                            whiteSpace: "nowrap",
                          }}
                        >
                          {ch.title || `第 ${idx + 1} 章`}
                        </span>
                      </button>
                    );
                  })}
                </div>
              )}
            </section>

            {/* 热门书评 */}
            <section>
              <h2
                style={{
                  margin: "0 0 12px",
                  fontSize: 15,
                  fontWeight: 600,
                  fontFamily: "var(--font-serif)",
                  color: "var(--ink)",
                  display: "flex",
                  alignItems: "center",
                  gap: 7,
                }}
              >
                <MessageSquareQuote size={15} style={{ color: "var(--accent)" }} />
                <span>热门书评 {comments.length > 0 ? `（${comments.length}）` : ""}</span>
              </h2>

              {comments.length === 0 ? (
                <div
                  style={{
                    padding: "20px",
                    borderRadius: 10,
                    background: "var(--list)",
                    border: "1px solid var(--border)",
                    fontSize: 13,
                    color: "var(--muted)",
                    textAlign: "center",
                  }}
                >
                  暂无公开书评
                </div>
              ) : (
                <div
                  data-testid="ebook-detail-comments"
                  style={{ display: "flex", flexDirection: "column", gap: 10 }}
                >
                  {comments.map((c, idx) => {
                    const text = cleanBookText(c.content);
                    const dateStr = formatFlexibleTime(c.createTime);
                    return (
                      <article
                        key={c.id || idx}
                        style={{
                          padding: "14px 18px",
                          borderRadius: 10,
                          background: "var(--list)",
                          border: "1px solid var(--border)",
                          display: "flex",
                          flexDirection: "column",
                          gap: 8,
                        }}
                      >
                        <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 10 }}>
                          <div style={{ display: "flex", alignItems: "center", gap: 9, minWidth: 0 }}>
                            {c.avatar ? (
                              <img
                                src={imgUrl(c.avatar)}
                                alt={c.author}
                                style={{
                                  width: 26,
                                  height: 26,
                                  borderRadius: "50%",
                                  objectFit: "cover",
                                  border: "1px solid var(--border)",
                                  flexShrink: 0,
                                }}
                              />
                            ) : (
                              <span
                                style={{
                                  width: 26,
                                  height: 26,
                                  borderRadius: "50%",
                                  background: "var(--paper)",
                                  border: "1px solid var(--border)",
                                  display: "inline-flex",
                                  alignItems: "center",
                                  justifyContent: "center",
                                  fontSize: 11.5,
                                  fontWeight: 600,
                                  color: "var(--muted)",
                                  flexShrink: 0,
                                }}
                              >
                                {(c.author || "读").slice(0, 1)}
                              </span>
                            )}
                            <span
                              style={{
                                fontSize: 13,
                                fontWeight: 600,
                                color: "var(--ink)",
                                overflow: "hidden",
                                textOverflow: "ellipsis",
                                whiteSpace: "nowrap",
                              }}
                            >
                              {c.author || "得到读者"}
                            </span>
                            {c.score && <DetailStars scoreRaw={c.score} />}
                          </div>

                          <div
                            style={{
                              display: "flex",
                              alignItems: "center",
                              gap: 10,
                              fontSize: 11.5,
                              color: "var(--muted)",
                              flexShrink: 0,
                            }}
                          >
                            {dateStr && <span>{dateStr}</span>}
                            {c.likes > 0 && (
                              <span style={{ display: "inline-flex", alignItems: "center", gap: 3 }}>
                                <Heart size={11.5} />
                                {c.likes}
                              </span>
                            )}
                          </div>
                        </div>

                        {c.title && (
                          <div style={{ fontSize: 13.5, fontWeight: 600, color: "var(--ink)" }}>
                            {cleanBookText(c.title)}
                          </div>
                        )}
                        <div
                          style={{
                            fontSize: 13.5,
                            lineHeight: 1.7,
                            color: "var(--ink)",
                            whiteSpace: "pre-wrap",
                          }}
                        >
                          {text}
                        </div>
                      </article>
                    );
                  })}
                </div>
              )}
            </section>
          </div>
        )}
      </div>
    </div>
  );
}

export default EbookDetailView;

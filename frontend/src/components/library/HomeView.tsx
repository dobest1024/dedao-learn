import { BriefingCard } from "../hub/BriefingCard";
import { LegacyClaimBanner } from "../settings/LegacyClaimBanner";
import React, { useCallback, useEffect, useState } from "react";
import { ArrowRight, BookOpen, Clock, Flame, GraduationCap, Headphones, Play, RefreshCw, Shuffle } from "lucide-react";
import { api, imgUrl, type Category, type RecentItem } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { Button, EmptyState, Spinner } from "../common";
import { TodayFocusCard } from "../hub/TodayFocusCard";

function formatRelative(ts: number): string {
  if (!ts) return "";
  const diff = Math.max(0, Math.floor(Date.now() / 1000) - ts);
  if (diff < 60) return "刚刚";
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`;
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`;
  const days = Math.floor(diff / 86400);
  if (days < 30) return `${days} 天前`;
  return new Date(ts * 1000).toLocaleDateString("zh-CN");
}

function formatMinutes(sec: number): string {
  const m = Math.round((sec || 0) / 60);
  if (m < 60) return `${m} 分钟`;
  const h = Math.floor(m / 60);
  const rem = m % 60;
  return rem ? `${h} 小时 ${rem} 分` : `${h} 小时`;
}

/**
 * 首页「继续学习」：聚合本地与远程最近学习记录，一键续读续听。
 */
export function HomeView() {
  const loggedIn = useAppStore((s) => s.loggedIn);
  const setLoginModalOpen = useAppStore((s) => s.setLoginModalOpen);
  const user = useAppStore((s) => s.user);
  const libraryCounts = useAppStore((s) => s.libraryCounts);
  const libraryVersion = useAppStore((s) => s.libraryVersion);
  const refreshLibraryCounts = useAppStore((s) => s.refreshLibraryCounts);
  const navigate = useAppStore((s) => s.navigate);
  const toast = useAppStore((s) => s.toast);

  const [recent, setRecent] = useState<RecentItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [claimVersion, setClaimVersion] = useState(0);

  const load = useCallback(
    async (refresh = false) => {
      if (!loggedIn) {
        setRecent([]);
        setLoading(false);
        setRefreshing(false);
        return;
      }
      if (refresh) setRefreshing(true);
      else setLoading(true);
      try {
        const list = await api.recent(refresh);
        setRecent(list || []);
        if (refresh) {
          await refreshLibraryCounts(true);
          toast("已刷新最近学习记录", "success");
        }
      } catch (e) {
        if (!refresh) setRecent([]);
        else toast((e as Error).message || "刷新学习记录失败", "error");
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [loggedIn, refreshLibraryCounts, toast],
  );

  useEffect(() => {
    void load(false);
  }, [load, libraryVersion]);

  const openRecentItem = (item: RecentItem, directLesson: boolean) => {
    if (item.category === "ebook") {
      navigate({ view: "ebookReader", enid: item.enid });
      return;
    }
    if (item.category === "odob") {
      if (item.kind === "odobGroup") {
        if (directLesson && item.lastLesson?.enid) {
          navigate({
            view: "lesson",
            kind: "odob",
            enid: item.lastLesson.enid,
            productEnid: item.enid,
            productKind: "odobGroup",
          });
        } else {
          navigate({ view: "course", enid: item.enid, productKind: "odobGroup" });
        }
        return;
      }
      navigate({
        view: "lesson",
        kind: "odob",
        enid: item.lastLesson?.enid || item.aliasId || item.enid,
        productEnid: item.enid,
        productKind: "odob",
      });
      return;
    }
    if (directLesson && item.lastLesson?.enid) {
      navigate({
        view: "lesson",
        kind: "course",
        enid: item.lastLesson.enid,
        productEnid: item.enid,
        productKind: "course",
      });
      return;
    }
    navigate({ view: "course", enid: item.enid, productKind: "course" });
  };

  const countOf = (cat: Category) => libraryCounts.find((c) => c.category === cat)?.count ?? 0;

  return (
    <div style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "column", background: "var(--paper)" }}>
      <header className="sip-topbar wails-drag">
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <h1 style={{ margin: 0, fontSize: 14.5, fontWeight: 600 }}>继续学习</h1>
          {user && (
            <span style={{ fontSize: 12, color: "var(--muted)", display: "inline-flex", alignItems: "center", gap: 12 }}>
              {user.todayStudyTime > 0 && (
                <span style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
                  <Clock size={12.5} />
                  今日 {formatMinutes(user.todayStudyTime)}
                </span>
              )}
              {user.studySerialDays > 0 && (
                <span style={{ display: "inline-flex", alignItems: "center", gap: 4, color: "var(--accent)" }}>
                  <Flame size={12.5} />
                  连续 {user.studySerialDays} 天
                </span>
              )}
            </span>
          )}
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
          <Button
            variant="ghost"
            size="sm"
            icon={<Shuffle size={13} />}
            onClick={() => navigate({ view: "walk", tab: "random" })}
          >
            随机漫步
          </Button>
          <Button
            variant="ghost"
            size="icon"
            title="刷新"
            data-testid="home-refresh-btn"
            disabled={loading || refreshing}
            onClick={() => void load(true)}
          >
            <RefreshCw
              size={14}
              style={refreshing ? { animation: "sip-spin 780ms linear infinite" } : undefined}
            />
          </Button>
        </div>
      </header>

      <div style={{ flex: 1, overflowY: "auto", padding: "24px 28px 36px" }}>
        <div style={{ maxWidth: 960, margin: "0 auto", display: "flex", flexDirection: "column", gap: 28 }}>
          <LegacyClaimBanner
            onClaimed={() => {
              setClaimVersion((v) => v + 1);
              void load(false);
            }}
          />
          {/* 今日 5 分钟学习台 */}
          <TodayFocusCard key={`focus-${claimVersion}`} />
          <BriefingCard key={`briefing-${claimVersion}`} />

          {/* 三类书房概览入口 */}
          <section
            style={{
              display: "grid",
              gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))",
              gap: 12,
            }}
          >
            {(
              [
                { cat: "bauhinia" as Category, title: "已购课程", desc: "专栏 · 大师课 · 年度日课", icon: <GraduationCap size={17} /> },
                { cat: "odob" as Category, title: "每天听本书", desc: "精华解读与名家讲书合集", icon: <Headphones size={17} /> },
                { cat: "ebook" as Category, title: "电子书架", desc: "矢量原版排版与云端书摘", icon: <BookOpen size={17} /> },
              ]
            ).map((card) => (
              <button
                key={card.cat}
                type="button"
                onClick={() => navigate({ view: "library", category: card.cat })}
                style={{
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  padding: "14px 16px",
                  borderRadius: 10,
                  background: "var(--list)",
                  border: "1px solid var(--border)",
                  textAlign: "left",
                }}
              >
                <div>
                  <div style={{ display: "flex", alignItems: "center", gap: 7, fontSize: 13.5, fontWeight: 600, color: "var(--ink)" }}>
                    <span style={{ color: "var(--accent)", display: "inline-flex" }}>{card.icon}</span>
                    <span>{card.title}</span>
                  </div>
                  <div style={{ fontSize: 12, color: "var(--muted)", marginTop: 4 }}>{card.desc}</div>
                </div>
                <div style={{ textAlign: "right" }}>
                  <div style={{ fontSize: 18, fontWeight: 600, fontFamily: "var(--font-serif)", color: "var(--ink)" }}>
                    {countOf(card.cat)}
                  </div>
                  <div style={{ fontSize: 11, color: "var(--muted)" }}>去书房 →</div>
                </div>
              </button>
            ))}
          </section>

          {/* 最近在学 */}
          <section>
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 12 }}>
              <h2 style={{ margin: 0, fontSize: 14, fontWeight: 600, color: "var(--ink)" }}>最近在学</h2>
              <Button variant="ghost" size="sm" onClick={() => navigate({ view: "library", category: "bauhinia" })}>
                全部课程 <ArrowRight size={12.5} />
              </Button>
            </div>

            {loading ? (
              <div style={{ padding: "48px 0", display: "flex", justifyContent: "center" }}>
                <Spinner label="正在加载学习记录…" />
              </div>
            ) : recent.length === 0 ? (
              <EmptyState
                title={loggedIn ? "还没有最近学习记录" : "登录得到账号同步最近在学"}
                description={
                  loggedIn
                    ? "去「已购课程」或「每天听本书」挑一门感兴趣的课开始细品吧。"
                    : "本地学习台（今日复习、行动清单、思维模型与专题研究）已就绪；登录账号即可同步云端学习记录与已购书房。"
                }
                action={
                  loggedIn ? (
                    <Button variant="primary" onClick={() => navigate({ view: "library", category: "bauhinia" })}>
                      浏览已购课程
                    </Button>
                  ) : (
                    <Button variant="primary" onClick={() => setLoginModalOpen(true)}>
                      登录得到账号
                    </Button>
                  )
                }
              />
            ) : (
              <div
                style={{
                  display: "grid",
                  gridTemplateColumns: "repeat(auto-fill, minmax(280px, 1fr))",
                  gap: 12,
                }}
              >
                {recent.map((item) => (
                  <div
                    key={item.enid}
                    style={{
                      display: "flex",
                      flexDirection: "column",
                      justifyContent: "space-between",
                      gap: 12,
                      padding: 14,
                      borderRadius: 10,
                      background: "var(--list)",
                      border: "1px solid var(--border)",
                    }}
                  >
                    <div
                      onClick={() => openRecentItem(item, false)}
                      style={{ display: "flex", gap: 12, cursor: "pointer" }}
                    >
                      {item.cover ? (
                        <img
                          src={imgUrl(item.cover)}
                          alt={item.title}
                          style={{
                            width: 54,
                            height: item.category === "ebook" ? 72 : 54,
                            borderRadius: 7,
                            objectFit: "cover",
                            border: "1px solid var(--border)",
                            flexShrink: 0,
                          }}
                        />
                      ) : (
                        <div
                          style={{
                            width: 54,
                            height: 54,
                            borderRadius: 7,
                            background: "var(--card)",
                            border: "1px solid var(--border)",
                            flexShrink: 0,
                          }}
                        />
                      )}
                      <div style={{ minWidth: 0, flex: 1 }}>
                        <div
                          style={{
                            fontSize: 13.5,
                            fontWeight: 600,
                            color: "var(--ink)",
                            lineHeight: 1.4,
                            display: "-webkit-box",
                            WebkitLineClamp: 2,
                            WebkitBoxOrient: "vertical",
                            overflow: "hidden",
                          }}
                        >
                          {item.title}
                        </div>
                        <div style={{ fontSize: 11.5, color: "var(--muted)", marginTop: 4 }}>
                          {formatRelative(item.lastStudiedAt)} · 进度 {item.progress || 0}%
                        </div>
                      </div>
                    </div>

                    {/* 进度细线 + 一键续学 */}
                    <div>
                      <div
                        style={{
                          height: 3,
                          borderRadius: 99,
                          background: "var(--card)",
                          overflow: "hidden",
                          marginBottom: 10,
                        }}
                      >
                        <div
                          style={{
                            width: `${Math.min(100, Math.max(0, item.progress || 0))}%`,
                            height: "100%",
                            background: "var(--accent-dot)",
                          }}
                        />
                      </div>

                      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
                        <span
                          style={{
                            fontSize: 12,
                            color: "var(--muted)",
                            overflow: "hidden",
                            textOverflow: "ellipsis",
                            whiteSpace: "nowrap",
                            minWidth: 0,
                          }}
                        >
                          {item.lastLesson
                            ? item.lastLesson.title
                            : item.category === "ebook"
                              ? "电子书"
                              : item.category === "odob" && item.kind !== "odobGroup"
                                ? "听书文稿"
                                : "查看章节目录"}
                        </span>
                        <Button
                          variant="secondary"
                          size="sm"
                          icon={<Play size={11.5} />}
                          onClick={() => openRecentItem(item, true)}
                        >
                          {item.lastLesson ? "续学" : "打开"}
                        </Button>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>
        </div>
      </div>
    </div>
  );
}

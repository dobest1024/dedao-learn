import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { BarChart3, BookOpen, Clock, Flame, GraduationCap, Headphones, Highlighter, RefreshCw } from "lucide-react";
import { api, imgUrl, type Stats, type WeeklyDigestData } from "../../api/client";
import { buildContentRoute, useAppStore } from "../../stores/app";
import { Button, EmptyState, Spinner } from "../common";
import { WeeklyDigestCard } from "./WeeklyDigestCard";

function formatSpan(seconds: number): string {
  const s = Math.max(0, Math.round(seconds || 0));
  if (s < 60) return `${s} 秒`;
  const m = Math.round(s / 60);
  if (m < 60) return `${m} 分钟`;
  const h = Math.floor(m / 60);
  const rem = m % 60;
  return rem ? `${h} 小时 ${rem} 分` : `${h} 小时`;
}

function equivalentNarrative(totalSec: number): string {
  if (totalSec >= 13 * 3600) {
    const n = Math.round((totalSec / (13 * 3600)) * 10) / 10;
    return `相当于 ${n} 趟跨洋长途飞行`;
  }
  if (totalSec >= 4.5 * 3600) {
    const n = Math.round((totalSec / (4.5 * 3600)) * 10) / 10;
    return `相当于 ${n} 趟京沪高铁旅程`;
  }
  if (totalSec >= 2 * 3600) {
    const n = Math.round((totalSec / (2 * 3600)) * 10) / 10;
    return `相当于细品了 ${n} 部电影的时长`;
  }
  return "每一次打开课程，都在为长期认知复利蓄力";
}

const PERSONAS: { from: number; name: string; line: string }[] = [
  { from: 0, name: "深夜守灯人", line: "万籁俱寂时，你在书房与思想对谈。" },
  { from: 5, name: "晨读者", line: "一天尚未喧嚣，你已先吸收了一段新知。" },
  { from: 9, name: "上午派", line: "你把一天最清醒的专注留给了深度学习。" },
  { from: 12, name: "午后漫步者", line: "午后时光，是你与文稿和书页的约会。" },
  { from: 17, name: "归途听客", line: "暮色归途中，把碎片时间织成完整思考。" },
  { from: 20, name: "夜航者", line: "夜晚安静，最适合把一讲好课细品透彻。" },
];

function personaOf(peakHour: number) {
  return [...PERSONAS].reverse().find((p) => peakHour >= p.from) ?? PERSONAS[5];
}

/**
 * 24 小时径向学习生物钟（读取当前 CSS 主题变量绘制 Canvas，随五套主题与明暗即时重绘）。
 */
function BioClockCanvas({ hours, peakHour, themeKey }: { hours: number[]; peakHour: number; themeKey: string }) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  useEffect(() => {
    const el = canvasRef.current;
    if (!el) return;
    const dpr = window.devicePixelRatio || 1;
    const size = 210;
    el.width = size * dpr;
    el.height = size * dpr;
    const cx = el.getContext("2d");
    if (!cx) return;
    cx.scale(dpr, dpr);

    const styles = getComputedStyle(document.documentElement);
    const card = styles.getPropertyValue("--card").trim() || "#EFF1F5";
    const border = styles.getPropertyValue("--border").trim() || "#D8DEE8";
    const muted = styles.getPropertyValue("--muted").trim() || "#545B68";
    const accent = styles.getPropertyValue("--accent-dot").trim() || "#D96814";

    const max = Math.max(1, ...hours);
    const c = size / 2;
    const r0 = 42;
    const maxLen = 52;

    cx.clearRect(0, 0, size, size);

    // 内盘
    cx.beginPath();
    cx.arc(c, c, r0 - 5, 0, Math.PI * 2);
    cx.fillStyle = card;
    cx.fill();
    cx.lineWidth = 1;
    cx.strokeStyle = border;
    cx.stroke();

    // 外参考环
    cx.beginPath();
    cx.arc(c, c, r0 + maxLen * 0.55, 0, Math.PI * 2);
    cx.strokeStyle = border;
    cx.globalAlpha = 0.5;
    cx.stroke();
    cx.globalAlpha = 1;

    cx.lineCap = "round";
    for (let h = 0; h < 24; h++) {
      const v = hours[h] ?? 0;
      const a = (h / 24) * Math.PI * 2 - Math.PI / 2 + Math.PI / 24;
      const len = v > 0 ? 7 + (maxLen - 7) * Math.sqrt(v / max) : 3;
      const inPeak = (h - peakHour + 24) % 24 < 3;

      cx.beginPath();
      cx.moveTo(c + Math.cos(a) * r0, c + Math.sin(a) * r0);
      cx.lineTo(c + Math.cos(a) * (r0 + len), c + Math.sin(a) * (r0 + len));
      cx.lineWidth = v > 0 ? (inPeak ? 5.2 : 4.2) : 2.2;
      cx.strokeStyle = v <= 0 ? border : inPeak ? accent : muted;
      cx.globalAlpha = v <= 0 ? 0.65 : inPeak ? 1 : 0.62;
      cx.stroke();
      cx.globalAlpha = 1;
    }

    // 0 / 6 / 12 / 18 刻度
    cx.fillStyle = muted;
    cx.font = "600 10px -apple-system, BlinkMacSystemFont, sans-serif";
    cx.textAlign = "center";
    cx.textBaseline = "middle";
    for (const h of [0, 6, 12, 18]) {
      const a = (h / 24) * Math.PI * 2 - Math.PI / 2;
      cx.fillText(String(h), c + Math.cos(a) * (r0 - 15), c + Math.sin(a) * (r0 - 15));
    }
  }, [hours, peakHour, themeKey]);

  return <canvas ref={canvasRef} style={{ width: 210, height: 210, flexShrink: 0 }} />;
}

/**
 * 学习统计：六维指标、52 周热力图、24 小时生物钟、阅读/收听/电子书三模态占比、Top 课程排行。
 */
export function StatsView() {
  const navigate = useAppStore((s) => s.navigate);
  const settings = useAppStore((s) => s.settings);
  const toast = useAppStore((s) => s.toast);

  const [stats, setStats] = useState<Stats | null>(null);
  const [loading, setLoading] = useState(true);
  const [digest, setDigest] = useState<WeeklyDigestData | null>(null);
  const [digestLoading, setDigestLoading] = useState(false);
  const [selectedDay, setSelectedDay] = useState<{ date: string; seconds: number } | null>(null);
  const [brokenCovers, setBrokenCovers] = useState<Record<string, boolean>>({});

  const loadDigest = useCallback(
    async (refresh = false) => {
      setDigestLoading(true);
      try {
        const res = await api.weeklyDigest(refresh);
        setDigest(res);
      } catch {
        // 周度复盘失败不阻断统计页主视图
      } finally {
        setDigestLoading(false);
      }
    },
    [],
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.stats();
      setStats(res);
    } catch (e) {
      toast((e as Error).message || "加载学习统计失败", "error");
    } finally {
      setLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    void load();
    void loadDigest(false);
  }, [load, loadDigest]);

  // 计算活跃峰值 3 小时窗口起点
  const peakHour = useMemo(() => {
    const hrs = stats?.hours || [];
    if (!hrs.length) return 20;
    let bestH = 0;
    let bestSum = -1;
    for (let h = 0; h < 24; h++) {
      const sum = (hrs[h] || 0) + (hrs[(h + 1) % 24] || 0) + (hrs[(h + 2) % 24] || 0);
      if (sum > bestSum) {
        bestSum = sum;
        bestH = h;
      }
    }
    return bestH;
  }, [stats]);

  // 52 周热力图矩阵（52 列 × 7 行）
  const heatmap = useMemo(() => {
    const days = stats?.days || [];
    const padded = days.slice(-364);
    const maxSec = Math.max(1, ...padded.map((d) => d.seconds));
    const weeks: { date: string; seconds: number; level: 0 | 1 | 2 | 3 | 4 }[][] = [];
    for (let w = 0; w < 52; w++) {
      const col = padded.slice(w * 7, w * 7 + 7).map((d) => {
        const r = d.seconds / maxSec;
        const level: 0 | 1 | 2 | 3 | 4 =
          d.seconds <= 0 ? 0 : r < 0.25 ? 1 : r < 0.5 ? 2 : r < 0.78 ? 3 : 4;
        return { ...d, level };
      });
      if (col.length) weeks.push(col);
    }
    return weeks;
  }, [stats]);

  const [systemDarkTick, setSystemDarkTick] = useState(0);
  useEffect(() => {
    if (settings.colorMode !== "system" || typeof window === "undefined" || !window.matchMedia) return;
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = () => setSystemDarkTick((n) => n + 1);
    mq.addEventListener?.("change", onChange);
    return () => mq.removeEventListener?.("change", onChange);
  }, [settings.colorMode]);

  const persona = personaOf(peakHour);
  const themeKey = `${settings.theme}-${settings.colorMode}-${systemDarkTick}`;

  return (
    <div style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "column", background: "var(--paper)" }}>
      <header className="sip-topbar wails-drag">
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <BarChart3 size={15} style={{ color: "var(--accent)" }} />
          <h1 style={{ margin: 0, fontSize: 14.5, fontWeight: 600 }}>学习统计</h1>
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          <Button variant="ghost" size="md" icon={<Highlighter size={13.5} />} onClick={() => navigate({ view: "knowledge" })}>
            知识本
          </Button>
          <Button variant="ghost" size="icon" title="刷新统计" onClick={() => void load()}>
            <RefreshCw size={14} />
          </Button>
        </div>
      </header>

      <div style={{ flex: 1, overflowY: "auto", padding: "24px 28px 40px" }}>
        {loading ? (
          <div style={{ padding: "60px 0", display: "flex", justifyContent: "center" }}>
            <Spinner label="正在汇总学习轨迹…" />
          </div>
        ) : !stats ? (
          <EmptyState title="暂无统计数据" description="开始阅读课程或收听音频后，这里会自动记录你的学习心流。" />
        ) : (
          <div style={{ maxWidth: 980, margin: "0 auto", display: "flex", flexDirection: "column", gap: 22 }}>
            {/* 等效时长总览与六维指标 */}
            <section
              style={{
                padding: "20px 22px",
                borderRadius: 12,
                background: "var(--list)",
                border: "1px solid var(--border)",
                display: "flex",
                flexDirection: "column",
                gap: 18,
              }}
            >
              <div>
                <div style={{ fontSize: 12, color: "var(--muted)" }}>累计投入学习</div>
                <div style={{ display: "flex", alignItems: "baseline", gap: 12, flexWrap: "wrap", marginTop: 4 }}>
                  <span style={{ fontFamily: "var(--font-serif)", fontSize: 28, fontWeight: 600, color: "var(--ink)" }}>
                    {formatSpan(stats.totalSeconds)}
                  </span>
                  <span style={{ fontSize: 13, color: "var(--accent)" }}>
                    {equivalentNarrative(stats.totalSeconds)}
                  </span>
                </div>
              </div>

              <div
                style={{
                  display: "grid",
                  gridTemplateColumns: "repeat(auto-fit, minmax(135px, 1fr))",
                  gap: 10,
                }}
              >
                {[
                  { label: "今日学习", value: formatSpan(stats.todaySeconds), icon: <Clock size={13.5} /> },
                  { label: "连续学习", value: `${stats.streakDays} 天`, icon: <Flame size={13.5} /> },
                  { label: "活跃天数", value: `${stats.activeDays} 天`, icon: <BarChart3 size={13.5} /> },
                  { label: "已学单讲", value: `${stats.lessonsRead} 讲`, icon: <GraduationCap size={13.5} /> },
                  { label: "划线与笔记", value: `${stats.highlightCount} 条`, icon: <Highlighter size={13.5} /> },
                ].map((m) => (
                  <div
                    key={m.label}
                    style={{
                      padding: "11px 13px",
                      borderRadius: 9,
                      background: "var(--paper)",
                      border: "1px solid var(--border)",
                    }}
                  >
                    <div
                      style={{
                        display: "flex",
                        alignItems: "center",
                        gap: 5,
                        fontSize: 11.5,
                        color: "var(--muted)",
                      }}
                    >
                      <span style={{ color: "var(--accent)", display: "inline-flex" }}>{m.icon}</span>
                      <span>{m.label}</span>
                    </div>
                    <div style={{ fontSize: 17, fontWeight: 600, color: "var(--ink)", marginTop: 5 }}>{m.value}</div>
                  </div>
                ))}
              </div>
            </section>

            {/* 每周认知复盘卡片 */}
            <WeeklyDigestCard
              digest={digest}
              loading={digestLoading}
              onRefresh={async () => {
                const res = await api.weeklyDigest(true);
                setDigest(res);
                return res;
              }}
              onOpenCourse={(c) =>
                navigate(
                  buildContentRoute({
                    enid: c.enid,
                    kind: (c.kind as "course" | "odob" | "odobGroup" | "ebook" | undefined) || "course",
                  }),
                )
              }
            />

            {/* 52 周学习热力图 */}
            <section
              data-testid="stats-heatmap"
              style={{
                padding: "18px 22px",
                borderRadius: 12,
                background: "var(--list)",
                border: "1px solid var(--border)",
              }}
            >
              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 14 }}>
                <div>
                  <div style={{ fontSize: 13.5, fontWeight: 600, color: "var(--ink)" }}>近 52 周学习热力图</div>
                  <div style={{ fontSize: 12, color: "var(--muted)", marginTop: 2 }}>
                    {selectedDay
                      ? `${selectedDay.date} · ${selectedDay.seconds > 0 ? formatSpan(selectedDay.seconds) : "当日未学习"}`
                      : "移动鼠标或点击方格查看单日学习时长"}
                  </div>
                </div>
                <div style={{ display: "flex", alignItems: "center", gap: 4, fontSize: 11, color: "var(--muted)" }}>
                  <span>少</span>
                  {[0, 1, 2, 3, 4].map((lv) => (
                    <span
                      key={lv}
                      style={{
                        width: 11,
                        height: 11,
                        borderRadius: 2.5,
                        background: heatColor(lv as 0 | 1 | 2 | 3 | 4),
                        border: "1px solid var(--border)",
                        display: "inline-block",
                      }}
                    />
                  ))}
                  <span>多</span>
                </div>
              </div>

              <div style={{ overflowX: "auto", paddingBottom: 4 }}>
                <div style={{ display: "inline-flex", gap: 3 }}>
                  {heatmap.map((week, wIdx) => (
                    <div key={wIdx} style={{ display: "flex", flexDirection: "column", gap: 3 }}>
                      {week.map((day) => (
                        <button
                          key={day.date}
                          type="button"
                          title={`${day.date}：${formatSpan(day.seconds)}`}
                          onMouseEnter={() => setSelectedDay(day)}
                          onClick={() => setSelectedDay(day)}
                          style={{
                            width: 12,
                            height: 12,
                            borderRadius: 2.5,
                            background: heatColor(day.level),
                            border:
                              selectedDay?.date === day.date
                                ? "1px solid var(--ink)"
                                : "1px solid color-mix(in srgb, var(--border) 55%, transparent)",
                          }}
                        />
                      ))}
                    </div>
                  ))}
                </div>
              </div>
            </section>

            {/* 双栏：24 小时生物钟 + 三模态知识食谱 */}
            <div
              style={{
                display: "grid",
                gridTemplateColumns: "repeat(auto-fit, minmax(340px, 1fr))",
                gap: 16,
              }}
            >
              {/* 24 小时生物钟 */}
              <section
                data-testid="stats-bioclock"
                style={{
                  padding: "18px 20px",
                  borderRadius: 12,
                  background: "var(--list)",
                  border: "1px solid var(--border)",
                  display: "flex",
                  alignItems: "center",
                  gap: 18,
                }}
              >
                <BioClockCanvas hours={stats.hours || []} peakHour={peakHour} themeKey={themeKey} />
                <div style={{ minWidth: 0 }}>
                  <div style={{ fontSize: 11.5, color: "var(--muted)" }}>24 小时学习生物钟</div>
                  <div
                    style={{
                      fontFamily: "var(--font-serif)",
                      fontSize: 19,
                      fontWeight: 600,
                      color: "var(--ink)",
                      marginTop: 4,
                    }}
                  >
                    {persona.name}
                  </div>
                  <div style={{ fontSize: 12.5, color: "var(--accent)", marginTop: 4 }}>
                    黄金时段 {String(peakHour).padStart(2, "0")}:00 – {String((peakHour + 3) % 24).padStart(2, "0")}:00
                  </div>
                  <p style={{ fontSize: 12.5, color: "var(--muted)", lineHeight: 1.6, margin: "8px 0 0" }}>
                    {persona.line}
                  </p>
                </div>
              </section>

              {/* 模态占比 */}
              <section
                style={{
                  padding: "18px 20px",
                  borderRadius: 12,
                  background: "var(--list)",
                  border: "1px solid var(--border)",
                  display: "flex",
                  flexDirection: "column",
                  justifyContent: "space-between",
                  gap: 14,
                }}
              >
                <div>
                  <div style={{ fontSize: 13.5, fontWeight: 600, color: "var(--ink)" }}>跨模态学习占比</div>
                  <div style={{ fontSize: 12, color: "var(--muted)", marginTop: 2 }}>
                    文稿精读 · 音频伴听 · 电子书
                  </div>
                </div>

                {(() => {
                  const m = stats.modalities || { read: 0, listen: 0, ebook: 0 };
                  const sum = Math.max(1, m.read + m.listen + m.ebook);
                  const rows = [
                    {
                      id: "read",
                      label: "文稿精读",
                      sec: m.read,
                      pct: Math.round((m.read / sum) * 100),
                      color: "var(--accent-dot)",
                      icon: <GraduationCap size={13.5} />,
                    },
                    {
                      id: "listen",
                      label: "音频伴听",
                      sec: m.listen,
                      pct: Math.round((m.listen / sum) * 100),
                      color: "color-mix(in srgb, var(--accent-dot) 58%, var(--ink))",
                      icon: <Headphones size={13.5} />,
                    },
                    {
                      id: "ebook",
                      label: "电子书阅读",
                      sec: m.ebook,
                      pct: Math.max(0, 100 - Math.round((m.read / sum) * 100) - Math.round((m.listen / sum) * 100)),
                      color: "var(--muted)",
                      icon: <BookOpen size={13.5} />,
                    },
                  ];

                  return (
                    <>
                      <div
                        style={{
                          height: 10,
                          borderRadius: 99,
                          background: "var(--card)",
                          overflow: "hidden",
                          display: "flex",
                        }}
                      >
                        {rows.map((r) => (
                          <div
                            key={r.id}
                            style={{
                              width: `${(r.sec / sum) * 100}%`,
                              background: r.color,
                              height: "100%",
                            }}
                          />
                        ))}
                      </div>

                      <div style={{ display: "flex", flexDirection: "column", gap: 9 }}>
                        {rows.map((r) => (
                          <div
                            key={r.id}
                            style={{
                              display: "flex",
                              alignItems: "center",
                              justifyContent: "space-between",
                              fontSize: 12.5,
                            }}
                          >
                            <span style={{ display: "inline-flex", alignItems: "center", gap: 8, color: "var(--ink)" }}>
                              <span
                                style={{
                                  width: 9,
                                  height: 9,
                                  borderRadius: "50%",
                                  background: r.color,
                                  display: "inline-block",
                                }}
                              />
                              {r.icon}
                              <span>{r.label}</span>
                            </span>
                            <span style={{ color: "var(--muted)" }}>
                              {formatSpan(r.sec)} · {r.pct}%
                            </span>
                          </div>
                        ))}
                      </div>
                    </>
                  );
                })()}
              </section>
            </div>

            {/* Top 课程排行 */}
            {stats.topProducts?.length > 0 && (
              <section
                style={{
                  padding: "18px 22px",
                  borderRadius: 12,
                  background: "var(--list)",
                  border: "1px solid var(--border)",
                }}
              >
                <div style={{ fontSize: 13.5, fontWeight: 600, color: "var(--ink)", marginBottom: 14 }}>
                  投入最多的课程与书籍
                </div>
                <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
                  {(() => {
                    const maxTop = Math.max(1, ...stats.topProducts.map((p) => p.seconds));
                    return stats.topProducts.map((p, idx) => {
                      const isEbook = p.category === "ebook" || p.modality === "ebook";
                      const isOdob = !isEbook && (p.category === "odob" || p.modality === "listen");
                      const isSingleOdob =
                        !isEbook && (p.kind === "odob" || (p.category === "odob" && p.kind !== "odobGroup"));
                      const showCover = Boolean(p.cover && !brokenCovers[p.enid]);
                      return (
                        <button
                          key={p.enid}
                          type="button"
                          data-testid={`stats-top-item-${p.enid}`}
                          onClick={() =>
                            navigate(
                              isEbook
                                ? { view: "ebookReader", enid: p.enid }
                                : isSingleOdob
                                  ? buildContentRoute({
                                      enid: p.enid,
                                      kind: "odob",
                                      category: "odob",
                                      aliasId: p.aliasId,
                                    })
                                  : { view: "course", enid: p.enid, productKind: p.kind },
                            )
                          }
                          style={{
                            display: "flex",
                            alignItems: "center",
                            gap: 12,
                            padding: "8px 10px",
                            borderRadius: 8,
                            background: "var(--paper)",
                            border: "1px solid var(--border)",
                            textAlign: "left",
                          }}
                        >
                          <span
                            style={{
                              width: 18,
                              fontSize: 12,
                              fontWeight: 600,
                              color: idx < 3 ? "var(--accent)" : "var(--muted)",
                              textAlign: "center",
                              flexShrink: 0,
                            }}
                          >
                            {idx + 1}
                          </span>
                          {showCover ? (
                            <img
                              src={imgUrl(p.cover)}
                              alt={p.title}
                              onError={() =>
                                setBrokenCovers((prev) => ({ ...prev, [p.enid]: true }))
                              }
                              style={{
                                width: 34,
                                height: 34,
                                borderRadius: 6,
                                objectFit: "cover",
                                border: "1px solid var(--border)",
                                flexShrink: 0,
                              }}
                            />
                          ) : (
                            <span
                              data-testid={`stats-top-placeholder-${p.enid}`}
                              aria-hidden="true"
                              style={{
                                width: 34,
                                height: 34,
                                borderRadius: 6,
                                background: "var(--card)",
                                border: "1px solid var(--border)",
                                color: "var(--muted)",
                                display: "inline-flex",
                                alignItems: "center",
                                justifyContent: "center",
                                flexShrink: 0,
                              }}
                            >
                              {isEbook ? (
                                <BookOpen size={15} />
                              ) : isOdob ? (
                                <Headphones size={15} />
                              ) : (
                                <GraduationCap size={15} />
                              )}
                            </span>
                          )}
                          <div style={{ flex: 1, minWidth: 0 }}>
                            <div style={{ display: "flex", justifyContent: "space-between", gap: 8, marginBottom: 5 }}>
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
                                {p.title}
                              </span>
                              <span style={{ fontSize: 12, color: "var(--muted)", flexShrink: 0 }}>
                                {formatSpan(p.seconds)}
                              </span>
                            </div>
                            <div style={{ height: 4, borderRadius: 99, background: "var(--card)", overflow: "hidden" }}>
                              <div
                                style={{
                                  width: `${(p.seconds / maxTop) * 100}%`,
                                  height: "100%",
                                  background: "var(--accent-dot)",
                                }}
                              />
                            </div>
                          </div>
                        </button>
                      );
                    });
                  })()}
                </div>
              </section>
            )}
          </div>
        )}
      </div>
    </div>
  );
}

function heatColor(level: 0 | 1 | 2 | 3 | 4): string {
  switch (level) {
    case 0:
      return "var(--card)";
    case 1:
      return "color-mix(in srgb, var(--accent-dot) 24%, var(--card))";
    case 2:
      return "color-mix(in srgb, var(--accent-dot) 46%, var(--card))";
    case 3:
      return "color-mix(in srgb, var(--accent-dot) 72%, var(--card))";
    case 4:
      return "var(--accent-dot)";
  }
}

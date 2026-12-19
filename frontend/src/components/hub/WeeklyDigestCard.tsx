import React, { useState } from "react";
import { ArrowUpRight, BookOpenCheck, RefreshCw, Sparkles } from "lucide-react";
import { useAppStore } from "../../stores/app";
import { Button, Spinner } from "../common";
import { MarkdownBody } from "../companion/markdown";
import "./brainHub.css";

/** 对应 docs/CONTRACT.md §4 GET/POST /api/stats/weekly-digest 中的 recommendedFinishUp 项 */
export interface WeeklyFinishUpCourse {
  enid: string;
  title: string;
  author?: string;
  kind?: string;
  progress: number;
  lastStudiedAt?: number;
}

/** 对应 docs/CONTRACT.md §4 GET/POST /api/stats/weekly-digest */
export interface WeeklyDigestData {
  weekKey: string;
  startDate: string;
  endDate: string;
  totalSeconds: number;
  activeDays: number;
  lessonsStudied: number;
  highlightsAdded: number;
  notesAdded: number;
  actionsCompleted: number;
  actionsOpen: number;
  summaryMarkdown: string;
  recommendedFinishUp: WeeklyFinishUpCourse[];
  isFallback?: boolean;
  updatedAt?: number;
}

export interface WeeklyDigestCardProps {
  digest?: WeeklyDigestData | null;
  loading?: boolean;
  /** 刷新周度复盘（POST /api/stats/weekly-digest {refresh:true}） */
  onRefresh?: () => Promise<WeeklyDigestData | void>;
  /** 点击建议收尾的课程直达学习 */
  onOpenCourse?: (course: WeeklyFinishUpCourse) => void;
}

function formatStudySpan(seconds: number): string {
  const s = Math.max(0, Math.round(seconds || 0));
  if (s < 60) return `${s} 秒`;
  const m = Math.round(s / 60);
  if (m < 60) return `${m} 分钟`;
  const h = Math.floor(m / 60);
  const rem = m % 60;
  return rem ? `${h}h ${rem}m` : `${h} 小时`;
}

/**
 * 《每周认知复盘》编辑感卡片（嵌入 StatsView 顶部/中段）。
 * 展示本周学习时长、新读讲数、新增划线、行动清单完成进度、AI 周度洞察与下周收尾课程推荐。
 */
export function WeeklyDigestCard({
  digest,
  loading = false,
  onRefresh,
  onOpenCourse,
}: WeeklyDigestCardProps) {
  const toast = useAppStore((s) => s.toast);
  const [refreshing, setRefreshing] = useState(false);

  const busy = loading || refreshing;

  const handleRefresh = async () => {
    if (!onRefresh || busy) return;
    setRefreshing(true);
    try {
      await onRefresh();
      toast("已刷新本周认知复盘", "success");
    } catch (err) {
      toast(`刷新复盘失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setRefreshing(false);
    }
  };

  const actionTotal = digest ? digest.actionsCompleted + digest.actionsOpen : 0;
  const actionRatio =
    digest && actionTotal > 0
      ? Math.min(100, Math.round((digest.actionsCompleted / actionTotal) * 100))
      : 0;

  const rangeLabel = digest
    ? digest.startDate && digest.endDate
      ? `${digest.weekKey} · ${digest.startDate} ~ ${digest.endDate}`
      : digest.weekKey
    : "";

  return (
    <section className="dd-digest-card" data-testid="weekly-digest-card">
      <div className="dd-digest-head">
        <div style={{ display: "flex", flexDirection: "column", gap: 3 }}>
          <div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
            <Sparkles size={15} style={{ color: "var(--accent)" }} />
            <span className="dd-digest-title">每周认知复盘</span>
            {rangeLabel && (
              <span
                style={{
                  fontSize: 11.5,
                  color: "var(--muted)",
                  padding: "2px 8px",
                  borderRadius: 999,
                  border: "1px solid var(--border)",
                  background: "var(--list)",
                }}
              >
                {rangeLabel}
              </span>
            )}
          </div>
          <span style={{ fontSize: 12, color: "var(--muted)" }}>
            每周一次把碎片阅读沉淀为结构化复利，并为下周挑出最值得收尾的课程。
          </span>
        </div>

        <Button
          variant="secondary"
          size="sm"
          icon={<RefreshCw size={12} />}
          loading={busy}
          onClick={() => void handleRefresh()}
          data-testid="weekly-digest-refresh-btn"
        >
          {busy ? "复盘中…" : "刷新复盘"}
        </Button>
      </div>

      {!digest && busy ? (
        <div style={{ display: "flex", alignItems: "center", gap: 8, padding: "20px 0", color: "var(--muted)", fontSize: 12.5 }}>
          <Spinner size={15} />
          <span>正在汇总本周学习记录与认知洞察…</span>
        </div>
      ) : !digest ? (
        <div
          style={{
            padding: "16px",
            borderRadius: 10,
            border: "1px solid var(--border)",
            background: "var(--list)",
            fontSize: 12.5,
            color: "var(--muted)",
            lineHeight: 1.6,
          }}
        >
          本周尚无复盘快照。点击右上角「刷新复盘」，AI 会结合你本周的阅读时长、划重点与行动清单生成周度认知总结。
        </div>
      ) : (
        <>
          {/* 四项周度核心指标 */}
          <div className="dd-digest-kpis">
            <div className="dd-digest-kpi">
              <span className="dd-digest-kpi-label">
                本周学习时长{digest.activeDays > 0 ? ` · 活跃 ${digest.activeDays} 天` : ""}
              </span>
              <span className="dd-digest-kpi-val">{formatStudySpan(digest.totalSeconds)}</span>
            </div>
            <div className="dd-digest-kpi">
              <span className="dd-digest-kpi-label">新读讲数</span>
              <span className="dd-digest-kpi-val">{digest.lessonsStudied} 讲</span>
            </div>
            <div className="dd-digest-kpi">
              <span className="dd-digest-kpi-label">
                新增划重点{digest.notesAdded > 0 ? ` · 批注 ${digest.notesAdded}` : ""}
              </span>
              <span className="dd-digest-kpi-val">{digest.highlightsAdded} 条</span>
            </div>
            <div className="dd-digest-kpi">
              <span className="dd-digest-kpi-label">行动清单完成</span>
              <span className="dd-digest-kpi-val">
                {digest.actionsCompleted} / {actionTotal}
              </span>
              <div className="dd-digest-progress-track">
                <div className="dd-digest-progress-fill" style={{ width: `${actionRatio}%` }} />
              </div>
            </div>
          </div>

          {/* AI 周度洞察总结 */}
          {digest.summaryMarkdown && (
            <div className="dd-digest-insight" data-testid="weekly-digest-insight">
              <div style={{ fontSize: 12, fontWeight: 600, color: "var(--muted)", marginBottom: 8 }}>
                {digest.isFallback ? "本周学习摘要（本地汇总）" : "AI 周度洞察总结"}
                {!digest.isFallback && digest.updatedAt ? " · 生成于 " + new Date(digest.updatedAt * 1000).toLocaleString() : null}
              </div>
              <MarkdownBody content={digest.summaryMarkdown} />
            </div>
          )}

          {/* 建议下周收尾的课程 */}
          {digest.recommendedFinishUp.length > 0 && (
            <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
              <div style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 12.5, fontWeight: 600, color: "var(--ink)" }}>
                <BookOpenCheck size={14} style={{ color: "var(--accent)" }} />
                <span>建议下周收尾的课程</span>
              </div>
              <div className="dd-digest-courses">
                {digest.recommendedFinishUp.map((course) => {
                  const pct = Math.max(0, Math.min(100, Math.round(course.progress || 0)));
                  return (
                    <button
                      key={course.enid}
                      type="button"
                      className="dd-digest-course-btn"
                      onClick={() => onOpenCourse?.(course)}
                      data-testid={`digest-course-${course.enid}`}
                    >
                      <div style={{ display: "flex", alignItems: "flex-start", justifyContent: "space-between", gap: 8 }}>
                        <span style={{ fontSize: 13, fontWeight: 600, color: "var(--ink)", lineHeight: 1.4 }}>
                          {course.title}
                        </span>
                        <ArrowUpRight size={14} style={{ color: "var(--accent)", flexShrink: 0, marginTop: 2 }} />
                      </div>
                      {course.author && (
                        <div style={{ fontSize: 11.5, color: "var(--muted)" }}>{course.author}</div>
                      )}
                      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", fontSize: 11.5, color: "var(--muted)", marginTop: 2 }}>
                        <span>当前进度 {pct}%</span>
                        <span>点击继续收尾</span>
                      </div>
                      <div className="dd-digest-progress-track">
                        <div className="dd-digest-progress-fill" style={{ width: `${pct}%` }} />
                      </div>
                    </button>
                  );
                })}
              </div>
            </div>
          )}
        </>
      )}
    </section>
  );
}

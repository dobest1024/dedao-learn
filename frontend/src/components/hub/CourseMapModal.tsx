import React, { useEffect, useRef, useState } from "react";
import {
  ArrowUpRight,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Compass,
  Map as MapIcon,
  RefreshCw,
} from "lucide-react";
import { useAppStore } from "../../stores/app";
import { Button, Dialog, EmptyState, Spinner } from "../common";
import "./brainHub.css";

export interface CourseMapLessonMeta {
  title: string;
  orderNum?: number;
  duration?: number;
  isRead?: boolean;
}

/** 对应 docs/CONTRACT.md §4 POST /api/course/{enid}/map */
export interface CourseMapCluster {
  title: string;
  summary: string;
  lessonEnids: string[];
}

export interface CourseMapQuickStep {
  lessonEnid: string;
  title: string;
  reason: string;
}

export interface CourseMapData {
  courseEnid: string;
  courseTitle: string;
  goal: string;
  clusters: CourseMapCluster[];
  quickPath: CourseMapQuickStep[];
  isFallback?: boolean;
  updatedAt?: number;
  stale?: boolean;
}

export interface CourseMapModalProps {
  open: boolean;
  onClose: () => void;
  courseEnid: string;
  courseTitle: string;
  /** 可选：用于将 cluster.lessonEnids 映射为真实单讲标题、序号与已读状态 */
  lessonLookup?: Record<string, CourseMapLessonMeta>;
  initialData?: CourseMapData | null;
  /** POST /api/course/{enid}/map {goal, refresh} */
  onGenerate?: (courseEnid: string, goal: string, refresh?: boolean) => Promise<CourseMapData>;
  /** 点击任意单讲直达阅读 */
  onJumpLesson?: (lessonEnid: string) => void;
}

const PRESET_GOALS = [
  "如果我只读 10 讲，帮我挑出最精华的速通主线",
  "聚焦宏观趋势与资产配置相关的核心讲次",
  "偏向一线实战案例与可立刻落地的方法论",
];

function formatDurationMin(sec?: number): string {
  if (!sec || sec <= 0) return "";
  return `${Math.max(1, Math.round(sec / 60))} 分钟`;
}

/**
 * 「大课导航图」弹窗：5–8 个核心主题脉络卡片（clusters）+ 精华速通推荐路线（quickPath）。
 */
export function CourseMapModal({
  open,
  onClose,
  courseEnid,
  courseTitle,
  lessonLookup = {},
  initialData = null,
  onGenerate,
  onJumpLesson,
}: CourseMapModalProps) {
  const toast = useAppStore((s) => s.toast);

  const [goal, setGoal] = useState(initialData?.goal || "");
  const [data, setData] = useState<CourseMapData | null>(initialData);
  const [loading, setLoading] = useState(false);
  const [expandedClusters, setExpandedClusters] = useState<Record<string, boolean>>({});

  const onGenerateRef = useRef(onGenerate);
  onGenerateRef.current = onGenerate;

  useEffect(() => {
    if (!open) return;
    setData(initialData);
    setGoal(initialData?.goal || "");
    if (!initialData && onGenerateRef.current && courseEnid) {
      let alive = true;
      setLoading(true);
      void onGenerateRef
        .current(courseEnid, "", false)
        .then((res) => {
          if (alive) setData(res);
        })
        .catch((err) => {
          if (alive) toast(`生成大课导航图失败：${(err as Error).message || "请求异常"}`, "error");
        })
        .finally(() => {
          if (alive) setLoading(false);
        });
      return () => {
        alive = false;
      };
    }
  }, [open, courseEnid, initialData, toast]);

  const handlePlan = async (customGoal?: string, refresh = true) => {
    if (loading) return;
    const g = (customGoal ?? goal).trim();
    if (customGoal !== undefined) setGoal(customGoal);
    if (!onGenerate) {
      toast("大课导航图接口尚未接入", "error");
      return;
    }
    setLoading(true);
    try {
      const res = await onGenerate(courseEnid, g, refresh);
      setData(res);
      toast("已为你重新规划大课导航图", "success");
    } catch (err) {
      toast(`规划失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setLoading(false);
    }
  };

  const toggleCluster = (key: string) => {
    setExpandedClusters((prev) => ({ ...prev, [key]: !prev[key] }));
  };

  const handleJump = (lessonEnid: string) => {
    onJumpLesson?.(lessonEnid);
    onClose();
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      busy={loading}
      width={860}
      title={
        <span style={{ display: "inline-flex", alignItems: "center", gap: 7 }}>
          <MapIcon size={15} style={{ color: "var(--accent)" }} />
          <span>大课导航图 · {data?.courseTitle || courseTitle}</span>
        </span>
      }
      subtitle="先看全局脉络再按需深入，避免面对上百讲大课无从下手。"
    >
      <div data-testid="course-map-modal">
        {data?.stale && <p role="status">课程目录已变化，当前导航图已过期。点击「重新规划」更新。</p>}
        <form
          className="dd-cmap-goal-bar"
          onSubmit={(e) => {
            e.preventDefault();
            void handlePlan(undefined, true);
          }}
        >
          <input
            type="text"
            className="dd-ask-input"
            style={{ height: 32, fontSize: 12.5 }}
            value={goal}
            disabled={loading}
            onChange={(e) => setGoal(e.target.value)}
            placeholder="输入你的当前学习目标，例如：如果我只读 10 讲，聚焦宏观趋势与资产配置"
            data-testid="course-map-goal-input"
          />
          <Button
            type="submit"
            variant="primary"
            size="md"
            icon={<RefreshCw size={13} />}
            loading={loading}
            data-testid="course-map-replan-btn"
          >
            重新规划
          </Button>
        </form>

        <div className="dd-ask-chips" style={{ marginBottom: 14 }}>
          {PRESET_GOALS.map((pg) => (
            <button
              key={pg}
              type="button"
              className="dd-ask-chip"
              disabled={loading}
              onClick={() => void handlePlan(pg, true)}
            >
              {pg}
            </button>
          ))}
        </div>

        {loading && !data ? (
          <div style={{ display: "flex", alignItems: "center", justifyContent: "center", gap: 10, padding: "44px 0", color: "var(--muted)" }}>
            <Spinner size={16} />
            <span>正在梳理全课目录与主题脉络…</span>
          </div>
        ) : !data ? (
          <EmptyState
            compact
            icon={<Compass size={22} />}
            title="尚未生成本课导航图"
            description="输入你的学习目标，或直接点击「重新规划」，AI 会为你整理核心主题脉络与速通路线。"
          />
        ) : (
          <>
            {data.isFallback && (
              <div
                style={{
                  padding: "9px 12px",
                  borderRadius: 9,
                  border: "1px solid var(--border)",
                  background: "var(--list)",
                  fontSize: 12,
                  color: "var(--muted)",
                }}
              >
                当前未配置可用大模型，已基于课程章节结构生成本地脉络导航；配置 AI 模型后可按目标深度重排。
              </div>
            )}

            {/* 精华速通推荐路线 */}
            {data.quickPath.length > 0 && (
              <section>
                <div className="dd-cmap-section-title">
                  <span>精华速通推荐路线（{data.quickPath.length} 讲）</span>
                  <span style={{ fontSize: 11.5, fontWeight: 400, color: "var(--muted)" }}>
                    按推荐阅读顺序排列 · 点击直达
                  </span>
                </div>
                <div className="dd-cmap-route-list">
                  {data.quickPath.map((step, idx) => {
                    const meta = lessonLookup[step.lessonEnid];
                    return (
                      <button
                        key={`${step.lessonEnid}-${idx}`}
                        type="button"
                        className="dd-cmap-route-item"
                        onClick={() => handleJump(step.lessonEnid)}
                        data-testid={`course-map-route-${idx}`}
                      >
                        <span className="dd-cmap-step-num">{idx + 1}</span>
                        <div style={{ flex: 1, minWidth: 0, display: "flex", flexDirection: "column", gap: 3 }}>
                          <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                            <span style={{ fontSize: 13, fontWeight: 600, color: "var(--ink)" }}>
                              {step.title || meta?.title || step.lessonEnid}
                            </span>
                            {meta?.isRead && (
                              <CheckCircle2 size={13} style={{ color: "var(--accent)", flexShrink: 0 }} />
                            )}
                            {meta?.duration ? (
                              <span style={{ fontSize: 11.5, color: "var(--muted)", marginLeft: "auto" }}>
                                {formatDurationMin(meta.duration)}
                              </span>
                            ) : null}
                          </div>
                          <div style={{ fontSize: 12, color: "var(--muted)", lineHeight: 1.5 }}>
                            {step.reason}
                          </div>
                        </div>
                        <ArrowUpRight size={14} style={{ color: "var(--muted)", flexShrink: 0, marginTop: 2 }} />
                      </button>
                    );
                  })}
                </div>
              </section>
            )}

            {/* 5-8 个核心主题脉络卡片 */}
            {data.clusters.length > 0 && (
              <section>
                <div className="dd-cmap-section-title">
                  <span>核心主题脉络（{data.clusters.length} 个模块）</span>
                  <span style={{ fontSize: 11.5, fontWeight: 400, color: "var(--muted)" }}>
                    点击卡片展开对应单讲
                  </span>
                </div>
                <div className="dd-cmap-themes">
                  {data.clusters.map((cluster, idx) => {
                    const key = `cluster-${idx}`;
                    const expanded = Boolean(expandedClusters[key]);
                    return (
                      <div key={key} className="dd-cmap-theme-card">
                        <button
                          type="button"
                          className="dd-cmap-theme-head"
                          onClick={() => toggleCluster(key)}
                        >
                          <div style={{ flex: 1, minWidth: 0, display: "flex", flexDirection: "column", gap: 4 }}>
                            <div style={{ fontSize: 13, fontWeight: 600, color: "var(--ink)" }}>
                              {cluster.title}
                            </div>
                            <div style={{ fontSize: 12, color: "var(--muted)", lineHeight: 1.5 }}>
                              {cluster.summary}
                            </div>
                          </div>
                          <div style={{ display: "inline-flex", alignItems: "center", gap: 4, flexShrink: 0, color: "var(--muted)", fontSize: 11.5 }}>
                            <span>{cluster.lessonEnids.length} 讲</span>
                            {expanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                          </div>
                        </button>

                        {expanded && cluster.lessonEnids.length > 0 && (
                          <div className="dd-cmap-theme-lessons">
                            {cluster.lessonEnids.map((enid) => {
                              const meta = lessonLookup[enid];
                              return (
                                <button
                                  key={enid}
                                  type="button"
                                  className="dd-cmap-lesson-btn"
                                  onClick={() => handleJump(enid)}
                                >
                                  <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                                    {meta?.orderNum ? `${meta.orderNum}. ` : ""}
                                    {meta?.title || enid}
                                  </span>
                                  <span style={{ display: "inline-flex", alignItems: "center", gap: 4, flexShrink: 0, color: "var(--muted)", fontSize: 11 }}>
                                    {meta?.isRead && <CheckCircle2 size={12} style={{ color: "var(--accent)" }} />}
                                    <ArrowUpRight size={12} />
                                  </span>
                                </button>
                              );
                            })}
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              </section>
            )}
          </>
        )}
      </div>
    </Dialog>
  );
}

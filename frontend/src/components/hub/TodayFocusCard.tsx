import React, { useCallback, useEffect, useRef, useState } from "react";
import { BookOpenText, Check, ChevronDown, ChevronRight, Layers, ListChecks, Play } from "lucide-react";
import { api, type ActionItem } from "../../api/client";
import { learnApi, type ResumeLesson, type TodayFocus } from "../../api/learnApi";
import { useAppStore } from "../../stores/app";
import { Spinner } from "../common";
import "./todayFocus.css";

export interface TodayFocusCardProps {
  /** 加载今日聚合数据（默认 learnApi.todayFocus） */
  loadFocus?: () => Promise<TodayFocus>;
  /** 原地勾选完成行动项（默认 api.updateAction） */
  completeAction?: (id: string) => Promise<unknown>;
  /** 点击「今日复习」（默认跳转 walk 的 FSRS 复习流） */
  onOpenReview?: () => void;
  /** 点击「全部行动」（默认跳转知识本行动清单） */
  onOpenActions?: () => void;
  /** 点击「继续阅读」（默认跳转对应单讲） */
  onResume?: (lesson: ResumeLesson) => void;
  /** 初始折叠状态（默认读取本地记忆，首次展开） */
  defaultCollapsed?: boolean;
}

const COLLAPSE_KEY = "dedao-today-focus-collapsed";

function readCollapsed(fallback: boolean): boolean {
  try {
    const v = window.localStorage?.getItem(COLLAPSE_KEY);
    if (v === "1") return true;
    if (v === "0") return false;
  } catch {
    /* ignore */
  }
  return fallback;
}

function fmtMinutes(sec: number): string {
  const m = Math.round((sec || 0) / 60);
  if (m < 60) return `${m} 分钟`;
  return `${Math.floor(m / 60)} 小时 ${m % 60} 分`;
}

/**
 * 「今日 5 分钟学习台」：复习 → 行动 → 追课 三卡闭环，极轻量可折叠，嵌入「继续学习」顶部。
 */
export function TodayFocusCard({
  loadFocus,
  completeAction,
  onOpenReview,
  onOpenActions,
  onResume,
  defaultCollapsed,
}: TodayFocusCardProps = {}) {
  const navigate = useAppStore((s) => s.navigate);
  const toast = useAppStore((s) => s.toast);

  const [collapsed, setCollapsed] = useState(() => readCollapsed(defaultCollapsed ?? false));
  const [focus, setFocus] = useState<TodayFocus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [doneIds, setDoneIds] = useState<Set<string>>(() => new Set());
  const [pendingId, setPendingId] = useState<string | null>(null);

  const loadRef = useRef(loadFocus);
  loadRef.current = loadFocus;

  const reload = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await (loadRef.current ?? learnApi.todayFocus)();
      setFocus(data);
    } catch (e) {
      setError((e as Error).message || "加载失败");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  const toggleCollapsed = () => {
    setCollapsed((c) => {
      const next = !c;
      try {
        window.localStorage?.setItem(COLLAPSE_KEY, next ? "1" : "0");
      } catch {
        /* ignore */
      }
      return next;
    });
  };

  const openReview = () => (onOpenReview ? onOpenReview() : navigate({ view: "walk", tab: "fsrs" }));
  const openActions = () => (onOpenActions ? onOpenActions() : navigate({ view: "knowledge", tab: "actions" }));
  const resume = (l: ResumeLesson) => {
    if (onResume) return onResume(l);
    if (l.lessonKind === "ebook") {
      navigate({ view: "ebookReader", enid: l.productEnid });
      return;
    }
    navigate({
      view: "lesson",
      kind: l.lessonKind === "odob" ? "odob" : "course",
      enid: l.lessonEnid,
      productEnid: l.productEnid,
    });
  };

  const finishAction = async (item: ActionItem) => {
    if (pendingId) return;
    setPendingId(item.id);
    try {
      if (completeAction) await completeAction(item.id);
      else await api.updateAction(item.id, { status: "done" });
      setDoneIds((s) => new Set(s).add(item.id));
      toast("已完成一条行动，知行合一 +1", "success");
    } catch (e) {
      toast((e as Error).message || "操作失败", "error");
    } finally {
      setPendingId(null);
    }
  };

  const due = focus?.dueReviewCount ?? 0;
  const actions = (focus?.openActionsTop ?? []).slice(0, 2);
  const openLeft = actions.filter((a) => !doneIds.has(a.id)).length;
  const resumeLesson = focus?.resumeLesson ?? null;

  const summary = loading
    ? "正在整理今天的学习台…"
    : error
      ? "学习台暂不可用"
      : `${due} 张待复习 · ${openLeft} 条行动 · 今日已学 ${fmtMinutes(focus?.todaySeconds ?? 0)}`;

  return (
    <section className="dd-tf" data-testid="today-focus-card" aria-label="今日 5 分钟学习台">
      <button type="button" className="dd-tf-head" onClick={toggleCollapsed} aria-expanded={!collapsed}>
        {collapsed ? <ChevronRight size={14} /> : <ChevronDown size={14} />}
        <span className="dd-tf-title">今日 5 分钟</span>
        <span className="dd-tf-summary">{summary}</span>
        {!!focus?.streakDays && <span className="dd-tf-streak">连续 {focus.streakDays} 天</span>}
      </button>

      {!collapsed && (
        <div className="dd-tf-body">
          {loading && !focus ? (
            <div className="dd-tf-loading">
              <Spinner size={14} label="加载中" />
            </div>
          ) : error && !focus ? (
            <div className="dd-tf-loading">
              <span>{error}</span>
              <button type="button" className="dd-tf-link" onClick={() => void reload()}>
                重试
              </button>
            </div>
          ) : (
            <div className="dd-tf-grid">
              {/* ① 今日复习 */}
              <button
                type="button"
                className="dd-tf-cell dd-tf-cell--click"
                onClick={openReview}
                data-testid="today-focus-review"
              >
                <div className="dd-tf-cell-head">
                  <Layers size={13} />
                  <span>今日复习</span>
                </div>
                <div className="dd-tf-big">
                  {due > 0 ? (
                    <>
                      <b>{due}</b> 张待复习
                    </>
                  ) : (
                    "今日复习已清空"
                  )}
                </div>
                <div className="dd-tf-sub">
                  {due > 0 && focus?.dueCardsPreview?.[0]
                    ? focus.dueCardsPreview[0].front
                    : "遗忘曲线会在合适的时候再提醒你"}
                </div>
              </button>

              {/* ② 待办行动 */}
              <div className="dd-tf-cell" data-testid="today-focus-actions">
                <div className="dd-tf-cell-head">
                  <ListChecks size={13} />
                  <span>待办行动</span>
                  <button type="button" className="dd-tf-link" onClick={openActions}>
                    全部
                  </button>
                </div>
                {actions.length === 0 ? (
                  <div className="dd-tf-sub">暂无待办，读到好方法时点「转行动」</div>
                ) : (
                  <ul className="dd-tf-actions">
                    {actions.map((a) => {
                      const done = doneIds.has(a.id);
                      return (
                        <li key={a.id} className={done ? "is-done" : ""}>
                          <button
                            type="button"
                            className="dd-tf-check"
                            aria-label={done ? "已完成" : "标记完成"}
                            disabled={done || pendingId === a.id}
                            onClick={() => void finishAction(a)}
                            data-testid={`today-focus-action-${a.id}`}
                          >
                            {done ? <Check size={11} /> : null}
                          </button>
                          <span className="dd-tf-action-text" title={a.text}>
                            {a.text}
                          </span>
                        </li>
                      );
                    })}
                  </ul>
                )}
              </div>

              {/* ③ 继续追课 */}
              <div className="dd-tf-cell" data-testid="today-focus-resume">
                <div className="dd-tf-cell-head">
                  <BookOpenText size={13} />
                  <span>继续追课</span>
                </div>
                {resumeLesson ? (
                  <>
                    <div className="dd-tf-lesson" title={resumeLesson.lessonTitle}>
                      {resumeLesson.lessonTitle}
                    </div>
                    <div className="dd-tf-sub" title={resumeLesson.productTitle}>
                      {resumeLesson.productTitle}
                    </div>
                    <button type="button" className="dd-tf-resume" onClick={() => resume(resumeLesson)}>
                      <Play size={11} />
                      {resumeLesson.reason === "continue" ? "继续学习" : "继续阅读"}
                    </button>
                  </>
                ) : (
                  <div className="dd-tf-sub">还没有在追的课，去书房挑一门开始吧</div>
                )}
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  );
}

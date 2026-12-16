import React, { useEffect, useState } from "react";
import {
  Brain,
  CalendarPlus,
  Check,
  ChevronDown,
  ChevronUp,
  Lightbulb,
  RefreshCw,
  Send,
  X,
} from "lucide-react";
import { createPortal } from "react-dom";
import { useAppStore } from "../../stores/app";
import { Button, EmptyState, Spinner } from "../common";
import { MarkdownBody } from "./markdown";
import "../hub/brainHub.css";

/** 对应 docs/CONTRACT.md §4 POST /api/ai/feynman/quiz */
export interface FeynmanQuestion {
  id: string;
  question: string;
  hint?: string;
  keyPoints?: string[];
}

export interface FeynmanQuizResponse {
  questions: FeynmanQuestion[];
  isFallback?: boolean;
}

/** 对应 docs/CONTRACT.md §4 POST /api/ai/feynman/grade */
export interface FeynmanGradeResult {
  score: number;
  strengths: string[];
  blindSpots: string[];
  modelAnswer: string;
  suggestedCard?: {
    front: string;
    back: string;
  };
  isFallback?: boolean;
}

/** 对应 docs/CONTRACT.md §4 POST /api/review/cards */
export interface FeynmanReviewCardInput {
  sourceType: "feynman";
  sourceId?: string;
  productEnid?: string;
  productTitle?: string;
  lessonKind?: string;
  lessonEnid?: string;
  lessonTitle?: string;
  author?: string;
  front: string;
  back: string;
}

export interface FeynmanDrawerProps {
  open: boolean;
  onClose: () => void;
  lessonKind?: string;
  lessonEnid?: string;
  lessonTitle?: string;
  productEnid?: string;
  productTitle?: string;
  author?: string;
  /** POST /api/ai/feynman/quiz */
  onGenerateQuestions?: () => Promise<FeynmanQuestion[] | FeynmanQuizResponse>;
  /** POST /api/ai/feynman/grade */
  onEvaluateAnswer?: (
    question: FeynmanQuestion,
    userAnswer: string,
  ) => Promise<FeynmanGradeResult>;
  /** POST /api/review/cards */
  onAddToReview?: (payload: FeynmanReviewCardInput) => Promise<void>;
}

/**
 * 「考考我」费曼 / 苏格拉底主动回忆检验抽屉。
 * 基于当前讲与 MEMORY.md 出 2–3 道场景题，用户作答后给出评分、亮点、盲区与优化参考答案，支持一键加入 FSRS 复习。
 */
export function FeynmanDrawer({
  open,
  onClose,
  lessonKind,
  lessonEnid,
  lessonTitle,
  productEnid,
  productTitle,
  author,
  onGenerateQuestions,
  onEvaluateAnswer,
  onAddToReview,
}: FeynmanDrawerProps) {
  const toast = useAppStore((s) => s.toast);

  const [questions, setQuestions] = useState<FeynmanQuestion[]>([]);
  const [activeIndex, setActiveIndex] = useState(0);
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [evaluations, setEvaluations] = useState<Record<string, FeynmanGradeResult>>({});
  const [addedReview, setAddedReview] = useState<Record<string, boolean>>({});
  const [hintOpen, setHintOpen] = useState<Record<string, boolean>>({});

  const [loadingQuestions, setLoadingQuestions] = useState(false);
  const [evaluating, setEvaluating] = useState(false);
  const [addingReview, setAddingReview] = useState(false);

  const resetQuizState = () => {
    setQuestions([]);
    setActiveIndex(0);
    setAnswers({});
    setEvaluations({});
    setAddedReview({});
    setHintOpen({});
  };

  const loadQuestions = async () => {
    if (!onGenerateQuestions || loadingQuestions) return;
    setLoadingQuestions(true);
    setAnswers({});
    setEvaluations({});
    setAddedReview({});
    setHintOpen({});
    try {
      const res = await onGenerateQuestions();
      const list = Array.isArray(res) ? res : res?.questions ?? [];
      setQuestions(list);
      setActiveIndex(0);
    } catch (err) {
      toast(`出题失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setLoadingQuestions(false);
    }
  };

  // 切换讲次时重置旧题与作答记录，避免跨课串题
  useEffect(() => {
    resetQuizState();
  }, [lessonEnid]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !evaluating) {
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, evaluating, onClose]);

  useEffect(() => {
    if (!open) return;
    if (questions.length === 0 && onGenerateQuestions) {
      void loadQuestions();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, lessonEnid]);

  if (!open || typeof document === "undefined") return null;

  const current = questions[activeIndex];
  const currentAnswer = current ? answers[current.id] ?? "" : "";
  const currentEval = current ? evaluations[current.id] : undefined;
  const isHintShown = current ? Boolean(hintOpen[current.id]) : false;
  const isReviewed = current ? Boolean(addedReview[current.id]) : false;

  const handleEvaluate = async () => {
    if (!current || !currentAnswer.trim() || evaluating) return;
    if (!onEvaluateAnswer) {
      toast("费曼点评接口尚未接入", "error");
      return;
    }
    setEvaluating(true);
    try {
      const res = await onEvaluateAnswer(current, currentAnswer.trim());
      setEvaluations((prev) => ({ ...prev, [current.id]: res }));
    } catch (err) {
      toast(`提交评估失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setEvaluating(false);
    }
  };

  const handleAddToReview = async () => {
    if (!current || !currentEval || addingReview || isReviewed) return;
    setAddingReview(true);
    try {
      if (onAddToReview) {
        await onAddToReview({
          sourceType: "feynman",
          sourceId: current.id,
          productEnid,
          productTitle,
          lessonKind,
          lessonEnid,
          lessonTitle,
          author,
          front: currentEval.suggestedCard?.front || current.question,
          back: currentEval.suggestedCard?.back || currentEval.modelAnswer,
        });
      }
      setAddedReview((prev) => ({ ...prev, [current.id]: true }));
      toast("已加入今日复习（FSRS）队列", "success");
    } catch (err) {
      toast(`加入复习失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setAddingReview(false);
    }
  };

  return createPortal(
    <div
      className="dd-feynman-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label="考考我费曼主动回忆检验"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget && !evaluating) onClose();
      }}
      data-testid="feynman-drawer"
    >
      <div className="dd-feynman-sheet">
        {/* 48px 顶栏 */}
        <div className="sip-topbar">
          <div style={{ display: "flex", alignItems: "center", gap: 7, minWidth: 0 }}>
            <Brain size={15} style={{ color: "var(--accent)", flexShrink: 0 }} />
            <span style={{ fontSize: 13.5, fontWeight: 600, color: "var(--ink)" }}>
              考考我 · 费曼主动回忆
            </span>
          </div>
          <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
            <Button
              variant="ghost"
              size="sm"
              icon={<RefreshCw size={12} />}
              loading={loadingQuestions}
              onClick={() => void loadQuestions()}
              title="重新生成思考题"
            >
              换一组题
            </Button>
            <Button variant="ghost" size="icon" onClick={onClose} aria-label="关闭抽屉">
              <X size={15} />
            </Button>
          </div>
        </div>

        <div className="dd-feynman-body">
          {(lessonTitle || productTitle) && (
            <div style={{ fontSize: 12, color: "var(--muted)", lineHeight: 1.5 }}>
              当前检验：{productTitle ? `${productTitle} · ` : ""}
              <span style={{ color: "var(--ink)", fontWeight: 500 }}>{lessonTitle || "当前讲稿"}</span>
            </div>
          )}

          {loadingQuestions ? (
            <div style={{ display: "flex", alignItems: "center", justifyContent: "center", gap: 10, padding: "48px 0", color: "var(--muted)" }}>
              <Spinner size={16} />
              <span>正在结合本讲要点与你的 MEMORY.md 出题…</span>
            </div>
          ) : questions.length === 0 ? (
            <EmptyState
              compact
              icon={<Brain size={22} />}
              title="准备好了吗？用自己的话讲一遍"
              description="点击上方「换一组题」，AI 会基于本讲内容和你的学习画像生成 2–3 道场景思考题。"
              action={
                <Button variant="primary" size="sm" onClick={() => void loadQuestions()}>
                  开始出题
                </Button>
              }
            />
          ) : (
            <>
              {/* 题号切换条 */}
              <div style={{ display: "flex", alignItems: "center", gap: 6, flexWrap: "wrap" }}>
                {questions.map((q, idx) => {
                  const active = idx === activeIndex;
                  const scored = evaluations[q.id];
                  return (
                    <button
                      key={q.id}
                      type="button"
                      onClick={() => setActiveIndex(idx)}
                      style={{
                        height: 28,
                        padding: "0 11px",
                        borderRadius: 7,
                        border: "1px solid",
                        borderColor: active ? "var(--btn-bg)" : "var(--border)",
                        background: active ? "var(--btn-bg)" : "var(--paper)",
                        color: active ? "var(--btn-fg)" : "var(--ink)",
                        fontSize: 12,
                        fontWeight: 500,
                        display: "inline-flex",
                        alignItems: "center",
                        gap: 6,
                      }}
                    >
                      <span>第 {idx + 1} 题</span>
                      {scored && (
                        <span style={{ fontFamily: "var(--font-mono)", fontSize: 11, opacity: 0.85 }}>
                          {scored.score}分
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>

              {current && (
                <>
                  {/* 题目卡片 */}
                  <div className="dd-feynman-card" data-testid="feynman-question-card">
                    <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
                      <span style={{ fontSize: 11.5, color: "var(--muted)" }}>
                        场景思考题 {activeIndex + 1} / {questions.length}
                      </span>
                      {current.hint && (
                        <Button
                          variant="ghost"
                          size="sm"
                          icon={isHintShown ? <ChevronUp size={12} /> : <ChevronDown size={12} />}
                          onClick={() =>
                            setHintOpen((prev) => ({ ...prev, [current.id]: !prev[current.id] }))
                          }
                        >
                          {isHintShown ? "收起提示" : "查看提示"}
                        </Button>
                      )}
                    </div>

                    <div style={{ fontSize: 13.5, fontWeight: 600, color: "var(--ink)", lineHeight: 1.6 }}>
                      {current.question}
                    </div>

                    {current.hint && isHintShown && (
                      <div
                        style={{
                          padding: "9px 11px",
                          borderRadius: 8,
                          border: "1px solid var(--border)",
                          background: "var(--paper)",
                          fontSize: 12,
                          color: "var(--muted)",
                          lineHeight: 1.55,
                          display: "flex",
                          gap: 7,
                        }}
                      >
                        <Lightbulb size={14} style={{ color: "var(--accent)", flexShrink: 0, marginTop: 2 }} />
                        <span>{current.hint}</span>
                      </div>
                    )}
                  </div>

                  {/* 作答输入区 */}
                  <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
                    <textarea
                      value={currentAnswer}
                      disabled={evaluating}
                      onChange={(e) =>
                        setAnswers((prev) => ({ ...prev, [current.id]: e.target.value }))
                      }
                      placeholder="试着用自己的语言回答这道题——不需要背诵原文，重点说出你的理解与迁移思路…"
                      rows={5}
                      style={{
                        width: "100%",
                        padding: "11px 13px",
                        borderRadius: 10,
                        border: "1px solid var(--border)",
                        background: "var(--list)",
                        color: "var(--ink)",
                        fontSize: 13,
                        lineHeight: 1.6,
                        resize: "vertical",
                        outline: "none",
                      }}
                      data-testid="feynman-answer-input"
                    />
                    <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
                      <span style={{ fontSize: 11.5, color: "var(--muted)" }}>
                        {currentAnswer.trim().length} 字
                      </span>
                      <Button
                        variant="primary"
                        size="sm"
                        icon={<Send size={13} />}
                        loading={evaluating}
                        disabled={!currentAnswer.trim()}
                        onClick={() => void handleEvaluate()}
                        data-testid="feynman-submit-btn"
                      >
                        {evaluating ? "正在点评…" : currentEval ? "重新提交点评" : "提交作答"}
                      </Button>
                    </div>
                  </div>

                  {/* 点评结果纸卡 */}
                  {currentEval && (
                    <div className="dd-feynman-eval-box" data-testid="feynman-evaluation">
                      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 10 }}>
                        <div>
                          <div style={{ fontSize: 11.5, color: "var(--muted)" }}>主动回忆评估</div>
                          <div style={{ display: "flex", alignItems: "baseline", gap: 6, marginTop: 2 }}>
                            <span className="dd-feynman-score">{currentEval.score}</span>
                            <span style={{ fontSize: 12, color: "var(--muted)" }}>/ 100</span>
                          </div>
                        </div>
                        <Button
                          variant={isReviewed ? "secondary" : "primary"}
                          size="sm"
                          icon={isReviewed ? <Check size={13} /> : <CalendarPlus size={13} />}
                          loading={addingReview}
                          disabled={isReviewed}
                          onClick={() => void handleAddToReview()}
                          data-testid="feynman-add-fsrs-btn"
                        >
                          {isReviewed ? "已加入今日复习" : "加入今日复习（FSRS）"}
                        </Button>
                      </div>

                      {currentEval.strengths.length > 0 && (
                        <div style={{ display: "flex", flexDirection: "column", gap: 5 }}>
                          <div style={{ fontSize: 12, fontWeight: 600, color: "var(--ink)" }}>你的亮点</div>
                          <ul className="dd-feynman-ul">
                            {currentEval.strengths.map((s, i) => (
                              <li key={i}>{s}</li>
                            ))}
                          </ul>
                        </div>
                      )}

                      {currentEval.blindSpots.length > 0 && (
                        <div style={{ display: "flex", flexDirection: "column", gap: 5 }}>
                          <div style={{ fontSize: 12, fontWeight: 600, color: "var(--ink)" }}>盲区与可加深处</div>
                          <ul className="dd-feynman-ul">
                            {currentEval.blindSpots.map((b, i) => (
                              <li key={i}>{b}</li>
                            ))}
                          </ul>
                        </div>
                      )}

                      {currentEval.modelAnswer && (
                        <div
                          style={{
                            padding: "11px 13px",
                            borderRadius: 8,
                            border: "1px solid var(--border)",
                            background: "var(--list)",
                            display: "flex",
                            flexDirection: "column",
                            gap: 6,
                          }}
                        >
                          <div style={{ fontSize: 12, fontWeight: 600, color: "var(--ink)" }}>
                            优化版参考答案
                          </div>
                          <MarkdownBody content={currentEval.modelAnswer} />
                        </div>
                      )}
                    </div>
                  )}
                </>
              )}
            </>
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
}

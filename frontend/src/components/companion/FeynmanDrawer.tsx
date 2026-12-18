import React, { useEffect, useRef, useState } from "react";
import {
  Award,
  Brain,
  CalendarPlus,
  Check,
  ChevronDown,
  ChevronUp,
  Layers,
  Lightbulb,
  Mic,
  MicOff,
  RefreshCw,
  Send,
  X,
} from "lucide-react";
import { createPortal } from "react-dom";
import { api, type ChatTurn, type FeynmanSuggestedModel } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { useSpeechInput } from "../../utils/speechInput";
import { Button, EmptyState, Spinner } from "../common";
import { MarkdownBody } from "./markdown";
import "../hub/brainHub.css";
import "./feynman.css";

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

interface SocraticTurn {
  role: "user" | "assistant";
  content: string;
  followUpQuestion?: string;
}

const MAX_SOCRATIC_ROUNDS = 3;

function toChatHistory(turns: SocraticTurn[], nextUserText?: string): ChatTurn[] {
  const list: ChatTurn[] = turns.map((t) => ({
    role: t.role,
    content:
      t.role === "assistant" && t.followUpQuestion
        ? [t.content, t.followUpQuestion].filter(Boolean).join("\n")
        : t.content,
  }));
  if (nextUserText && nextUserText.trim()) {
    list.push({ role: "user", content: nextUserText.trim() });
  }
  return list;
}

function buildCombinedAnswer(turns: SocraticTurn[], draft: string): string {
  const cleanDraft = draft.trim();
  if (turns.length === 0) return cleanDraft;
  const parts: string[] = [];
  let round = 0;
  for (const t of turns) {
    if (t.role === "user") {
      round += 1;
      parts.push(`【第 ${round} 轮回答】\n${t.content}`);
    } else {
      const text = [t.content, t.followUpQuestion ? `追问：${t.followUpQuestion}` : ""]
        .filter(Boolean)
        .join("\n");
      parts.push(`【苏格拉底追问】\n${text}`);
    }
  }
  if (cleanDraft) {
    round += 1;
    parts.push(`【第 ${round} 轮回答】\n${cleanDraft}`);
  }
  return parts.join("\n\n");
}

/**
 * 「考考我」费曼 / 苏格拉底主动回忆检验抽屉。
 * 基于当前讲与 MEMORY.md 出 2–3 道场景题，支持语音口述、1–3 轮苏格拉底追问、综合评分、加入 FSRS 复习与沉淀思维模型。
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
  const [dialogs, setDialogs] = useState<Record<string, SocraticTurn[]>>({});
  const [readyMap, setReadyMap] = useState<Record<string, boolean>>({});
  const [suggestedModels, setSuggestedModels] = useState<Record<string, FeynmanSuggestedModel | undefined>>({});
  const [evaluations, setEvaluations] = useState<Record<string, FeynmanGradeResult>>({});
  const [addedReview, setAddedReview] = useState<Record<string, boolean>>({});
  const [savedModels, setSavedModels] = useState<Record<string, boolean>>({});
  const [hintOpen, setHintOpen] = useState<Record<string, boolean>>({});

  const [loadingQuestions, setLoadingQuestions] = useState(false);
  const [followingUp, setFollowingUp] = useState(false);
  const [evaluating, setEvaluating] = useState(false);
  const [addingReview, setAddingReview] = useState(false);
  const [savingModel, setSavingModel] = useState(false);

  const activeQuestionIdRef = useRef<string | undefined>(undefined);

  const speech = useSpeechInput({
    onFinal: (text) => {
      const qid = activeQuestionIdRef.current;
      if (!qid) return;
      setAnswers((prev) => {
        const existing = prev[qid] ?? "";
        const sep = existing && !/[\s\n]$/.test(existing) ? " " : "";
        return { ...prev, [qid]: `${existing}${sep}${text}` };
      });
    },
  });

  const resetQuizState = () => {
    speech.stop();
    setQuestions([]);
    setActiveIndex(0);
    setAnswers({});
    setDialogs({});
    setReadyMap({});
    setSuggestedModels({});
    setEvaluations({});
    setAddedReview({});
    setSavedModels({});
    setHintOpen({});
  };

  const loadQuestions = async () => {
    if (!onGenerateQuestions || loadingQuestions) return;
    speech.stop();
    setLoadingQuestions(true);
    setAnswers({});
    setDialogs({});
    setReadyMap({});
    setSuggestedModels({});
    setEvaluations({});
    setAddedReview({});
    setSavedModels({});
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
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lessonEnid]);

  // 关闭抽屉或切换题号时停止语音收音
  useEffect(() => {
    if (!open) speech.stop();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, activeIndex]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !evaluating && !followingUp) {
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, evaluating, followingUp, onClose]);

  useEffect(() => {
    if (!open) return;
    if (questions.length === 0 && onGenerateQuestions) {
      void loadQuestions();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, lessonEnid]);

  const current = questions[activeIndex];
  activeQuestionIdRef.current = current?.id;

  if (!open || typeof document === "undefined") return null;

  const currentAnswer = current ? answers[current.id] ?? "" : "";
  const currentTurns = current ? dialogs[current.id] ?? [] : [];
  const userRounds = currentTurns.filter((t) => t.role === "user").length;
  const isReadyToGrade = Boolean(current && (readyMap[current.id] || userRounds >= MAX_SOCRATIC_ROUNDS));
  const currentEval = current ? evaluations[current.id] : undefined;
  const isHintShown = current ? Boolean(hintOpen[current.id]) : false;
  const isReviewed = current ? Boolean(addedReview[current.id]) : false;
  const isModelSaved = current ? Boolean(savedModels[current.id]) : false;
  const busy = evaluating || followingUp;

  const handleGrade = async (overrideAnswer?: string) => {
    if (!current || evaluating) return;
    speech.stop();
    const combined =
      overrideAnswer !== undefined ? overrideAnswer.trim() : buildCombinedAnswer(currentTurns, currentAnswer);
    if (!combined) return;
    if (!onEvaluateAnswer) {
      toast("费曼点评接口尚未接入", "error");
      return;
    }
    setEvaluating(true);
    try {
      const res = await onEvaluateAnswer(current, combined);
      setEvaluations((prev) => ({ ...prev, [current.id]: res }));
    } catch (err) {
      toast(`提交评估失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setEvaluating(false);
    }
  };

  const handleFollowupSubmit = async () => {
    if (!current || !currentAnswer.trim() || busy || userRounds >= MAX_SOCRATIC_ROUNDS) return;
    speech.stop();
    const draft = currentAnswer.trim();
    const history = toChatHistory(currentTurns, draft);
    setFollowingUp(true);
    try {
      const res = await api.feynmanFollowup({
        question: current.question,
        history,
        keyPoints: current.keyPoints,
      });
      const nextTurns: SocraticTurn[] = [
        ...currentTurns,
        { role: "user", content: draft },
        {
          role: "assistant",
          content: res.reply || "",
          followUpQuestion: res.followUpQuestion || undefined,
        },
      ];
      setDialogs((prev) => ({ ...prev, [current.id]: nextTurns }));
      setAnswers((prev) => ({ ...prev, [current.id]: "" }));
      if (res.readyToGrade || userRounds + 1 >= MAX_SOCRATIC_ROUNDS) {
        setReadyMap((prev) => ({ ...prev, [current.id]: true }));
      }
      if (res.suggestedModel) {
        setSuggestedModels((prev) => ({ ...prev, [current.id]: res.suggestedModel }));
      }
    } catch (err) {
      // 首轮若追问接口不可用且存在评分回调，降级为直接评分
      if (currentTurns.length === 0 && onEvaluateAnswer) {
        setFollowingUp(false);
        await handleGrade(draft);
        return;
      }
      toast(`苏格拉底追问失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setFollowingUp(false);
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

  const handleSaveModel = async () => {
    if (!current || !currentEval || savingModel || isModelSaved) return;
    setSavingModel(true);
    try {
      const suggested = suggestedModels[current.id];
      const name =
        suggested?.name?.trim() ||
        current.question.replace(/[？?！!。]+$/, "").trim().slice(0, 40) ||
        lessonTitle ||
        "费曼思维模型";
      const summary = suggested?.summary?.trim() || currentEval.modelAnswer || current.question;
      const boundaries =
        suggested?.boundaries?.trim() ||
        currentEval.strengths.join("；") ||
        "适用于本讲讨论的核心问题与迁移场景";
      const pitfalls =
        suggested?.pitfalls?.trim() ||
        currentEval.blindSpots.join("；") ||
        "避免忽视前提边界与反例";

      await api.createModel({
        name,
        summary,
        boundaries,
        pitfalls,
        sourceProductEnid: productEnid,
        sourceProductTitle: productTitle,
        sourceLessonKind: lessonKind,
        sourceLessonEnid: lessonEnid,
        sourceLessonTitle: lessonTitle,
        author,
      });
      setSavedModels((prev) => ({ ...prev, [current.id]: true }));
      toast(`已沉淀为思维模型「${name}」`, "success");
    } catch (err) {
      toast(`沉淀思维模型失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setSavingModel(false);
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

                  {/* 多轮苏格拉底对话记录 */}
                  {currentTurns.length > 0 && (
                    <div className="dd-feynman-dialog" data-testid="feynman-dialog">
                      {currentTurns.map((turn, idx) => {
                        const roundNum = currentTurns
                          .slice(0, idx + 1)
                          .filter((item) => item.role === "user").length;
                        return (
                          <div
                            key={idx}
                            className={`dd-feynman-turn ${turn.role === "user" ? "is-user" : "is-assistant"}`}
                            data-testid={
                              turn.role === "user" ? "feynman-turn-user" : "feynman-turn-assistant"
                            }
                          >
                            <div className="dd-feynman-turn-meta">
                              <span>
                                {turn.role === "user"
                                  ? `第 ${roundNum} 轮 · 你的回答`
                                  : `第 ${roundNum} 轮 · 苏格拉底追问`}
                              </span>
                            </div>
                            {turn.content ? <div>{turn.content}</div> : null}
                            {turn.followUpQuestion ? (
                              <div
                                className="dd-feynman-followup-q"
                                data-testid="feynman-followup-question"
                              >
                                {turn.followUpQuestion}
                              </div>
                            ) : null}
                          </div>
                        );
                      })}
                    </div>
                  )}

                  {isReadyToGrade && !currentEval && (
                    <div className="dd-feynman-ready-hint" data-testid="feynman-ready-hint">
                      已完成充分追问，现在可以点击「结束并评分」查看综合评估。
                    </div>
                  )}

                  {/* 作答输入区 */}
                  <div className="dd-feynman-input-wrap">
                    <div className="dd-feynman-textarea-row">
                      <textarea
                        value={currentAnswer}
                        disabled={busy || (userRounds >= MAX_SOCRATIC_ROUNDS && !currentEval)}
                        onChange={(e) =>
                          setAnswers((prev) => ({ ...prev, [current.id]: e.target.value }))
                        }
                        placeholder={
                          userRounds === 0
                            ? "试着用自己的语言回答这道题——不需要背诵原文，重点说出你的理解与迁移思路…"
                            : userRounds >= MAX_SOCRATIC_ROUNDS
                              ? "已达 3 轮追问上限，请点击下方「结束并评分」查看综合点评。"
                              : "针对上面的追问继续补充你的思考，或直接点击「结束并评分」…"
                        }
                        rows={userRounds > 0 ? 4 : 5}
                        className="dd-feynman-textarea"
                        data-testid="feynman-answer-input"
                      />
                      {speech.supported ? (
                        <button
                          type="button"
                          className={`dd-feynman-mic-btn ${speech.listening ? "is-listening" : ""}`}
                          title={speech.listening ? "停止语音口述" : "语音口述回答"}
                          aria-label={speech.listening ? "停止语音口述" : "语音口述回答"}
                          aria-pressed={speech.listening}
                          disabled={busy}
                          onClick={speech.toggle}
                          data-testid="feynman-mic-btn"
                        >
                          {speech.listening ? <MicOff size={15} /> : <Mic size={15} />}
                        </button>
                      ) : null}
                    </div>

                    {(speech.listening || speech.interimTranscript) && (
                      <div className="dd-feynman-speech-interim" data-testid="feynman-speech-interim">
                        {speech.interimTranscript || "正在聆听，请直接说出你的理解…"}
                      </div>
                    )}
                    {speech.error ? (
                      <div className="dd-feynman-speech-error" data-testid="feynman-speech-error">
                        {speech.error}
                      </div>
                    ) : null}

                    <div className="dd-feynman-action-bar">
                      <span style={{ fontSize: 11.5, color: "var(--muted)" }}>
                        {currentAnswer.trim().length} 字
                        {userRounds > 0 ? ` · 第 ${userRounds}/${MAX_SOCRATIC_ROUNDS} 轮` : ""}
                      </span>
                      <div className="dd-feynman-action-group">
                        {(currentTurns.length > 0 || currentAnswer.trim().length > 0) && (
                          <Button
                            variant={isReadyToGrade ? "primary" : "secondary"}
                            size="sm"
                            icon={<Award size={13} />}
                            loading={evaluating}
                            disabled={followingUp || (!currentTurns.length && !currentAnswer.trim())}
                            onClick={() => void handleGrade()}
                            data-testid="feynman-grade-btn"
                          >
                            {evaluating ? "正在评分…" : currentEval ? "重新评分" : "结束并评分"}
                          </Button>
                        )}
                        {userRounds < MAX_SOCRATIC_ROUNDS && (
                          <Button
                            variant={isReadyToGrade ? "secondary" : "primary"}
                            size="sm"
                            icon={<Send size={13} />}
                            loading={followingUp}
                            disabled={!currentAnswer.trim() || evaluating}
                            onClick={() => void handleFollowupSubmit()}
                            data-testid="feynman-submit-btn"
                          >
                            {followingUp
                              ? "思考追问中…"
                              : userRounds === 0
                                ? "提交回答"
                                : "继续回答"}
                          </Button>
                        )}
                      </div>
                    </div>
                  </div>

                  {/* 点评结果纸卡 */}
                  {currentEval && (
                    <div className="dd-feynman-eval-box" data-testid="feynman-evaluation">
                      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 10, flexWrap: "wrap" }}>
                        <div>
                          <div style={{ fontSize: 11.5, color: "var(--muted)" }}>主动回忆评估</div>
                          <div style={{ display: "flex", alignItems: "baseline", gap: 6, marginTop: 2 }}>
                            <span className="dd-feynman-score">{currentEval.score}</span>
                            <span style={{ fontSize: 12, color: "var(--muted)" }}>/ 100</span>
                          </div>
                        </div>
                        <div className="dd-feynman-eval-actions">
                          <Button
                            variant="secondary"
                            size="sm"
                            icon={isModelSaved ? <Check size={13} /> : <Layers size={13} />}
                            loading={savingModel}
                            disabled={isModelSaved}
                            onClick={() => void handleSaveModel()}
                            data-testid="feynman-save-model-btn"
                          >
                            {isModelSaved ? "已沉淀思维模型" : "沉淀为思维模型"}
                          </Button>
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

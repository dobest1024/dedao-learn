import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  ArrowUpRight,
  BookmarkPlus,
  BookOpen,
  Copy,
  Library,
  Send,
  Sparkles,
  Square,
} from "lucide-react";
import { useAppStore } from "../../stores/app";
import { Button, EmptyState, Spinner } from "../common";
import { MarkdownBody } from "../companion/markdown";
import "./brainHub.css";

/** 对应 docs/CONTRACT.md §4 POST /api/brain/ask 首帧 citations 项 */
export interface AskLibraryCitation {
  index?: number;
  kind?: "highlight" | "article" | "elite" | string;
  id?: string;
  productEnid: string;
  productTitle: string;
  lessonKind?: "course" | "odob" | "ebook" | string;
  lessonEnid: string;
  lessonTitle: string;
  author?: string;
  blockIndex?: number;
  snippet: string;
  score?: number;
}

export interface AskLibraryStreamHandlers {
  onDelta: (chunk: string) => void;
  onCitations: (citations: AskLibraryCitation[]) => void;
  onDone: () => void;
  onError: (message: string) => void;
}

export interface AskLibrarySavePayload {
  question: string;
  title: string;
  content: string;
  citations: AskLibraryCitation[];
}

export interface AskLibraryViewProps {
  /** 发起跨书房流式追问（接入阶段绑定 api.askLibraryStream） */
  onAsk?: (
    question: string,
    handlers: AskLibraryStreamHandlers,
    signal: AbortSignal,
  ) => Promise<void> | void;
  /** 点击引用卡片，直达对应课程单讲与段落 */
  onOpenCitation?: (citation: AskLibraryCitation) => void;
  /** 一键存为知识本笔记 */
  onSaveNote?: (payload: AskLibrarySavePayload) => Promise<void>;
  /** 自定义推荐示例问题胶囊 */
  sampleQuestions?: string[];
  /** 外部初始问题（例如从 Cmd+K 传入） */
  initialQuestion?: string;
}

const DEFAULT_SAMPLE_QUESTIONS = [
  "对比我买过的课里各位老师怎么看人口老龄化",
  "各位老师如何看 AI 产业周期与个人职业应对？",
  "不同课程里关于资产配置与风险控制有哪些共识与分歧？",
  "汇总我书房里关于组织管理、沟通协作与决策的方法论",
];

/**
 * 「问我的整个书房」跨课程 / 跨听书 / 跨电子书多视角圆桌对照主视图。
 */
export function AskLibraryView({
  onAsk,
  onOpenCitation,
  onSaveNote,
  sampleQuestions = DEFAULT_SAMPLE_QUESTIONS,
  initialQuestion = "",
}: AskLibraryViewProps = {}) {
  const toast = useAppStore((s) => s.toast);

  const [question, setQuestion] = useState(initialQuestion);
  const [askedQuestion, setAskedQuestion] = useState("");
  const [answer, setAnswer] = useState("");
  const [citations, setCitations] = useState<AskLibraryCitation[]>([]);
  const [streaming, setStreaming] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [savingNote, setSavingNote] = useState(false);
  const [savedNote, setSavedNote] = useState(false);

  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    return () => {
      abortRef.current?.abort();
    };
  }, []);

  const stopStream = useCallback(() => {
    abortRef.current?.abort();
    abortRef.current = null;
    setStreaming(false);
  }, []);

  const runAsk = useCallback(
    async (rawQ: string) => {
      const q = rawQ.trim();
      if (!q) return;
      abortRef.current?.abort();
      const ctrl = new AbortController();
      abortRef.current = ctrl;

      setQuestion(q);
      setAskedQuestion(q);
      setAnswer("");
      setCitations([]);
      setErrorMsg(null);
      setSavedNote(false);
      setStreaming(true);

      if (!onAsk) {
        setStreaming(false);
        setErrorMsg("跨书房检索服务尚未连接，请等待后端接口接入。");
        return;
      }

      try {
        await onAsk(
          q,
          {
            onDelta: (chunk) => {
              if (!ctrl.signal.aborted) setAnswer((prev) => prev + chunk);
            },
            onCitations: (list) => {
              if (!ctrl.signal.aborted) setCitations(list);
            },
            onDone: () => {
              if (!ctrl.signal.aborted) setStreaming(false);
            },
            onError: (msg) => {
              if (!ctrl.signal.aborted) {
                setErrorMsg(msg || "检索与综合分析失败");
                setStreaming(false);
              }
            },
          },
          ctrl.signal,
        );
        if (!ctrl.signal.aborted) setStreaming(false);
      } catch (err) {
        if (!ctrl.signal.aborted) {
          setErrorMsg((err as Error).message || "请求异常");
          setStreaming(false);
        }
      }
    },
    [onAsk],
  );

  const handleCopyReport = async () => {
    if (!answer.trim()) return;
    try {
      await navigator.clipboard.writeText(answer);
      toast("已复制综合对照报告", "success");
    } catch {
      toast("复制失败", "error");
    }
  };

  const handleSaveNote = async () => {
    if (!answer.trim() || savingNote) return;
    setSavingNote(true);
    try {
      if (onSaveNote) {
        await onSaveNote({
          question: askedQuestion || question,
          title: `书房圆桌：${(askedQuestion || question).slice(0, 36)}`,
          content: answer,
          citations,
        });
      }
      setSavedNote(true);
      toast("已存为知识本笔记", "success");
    } catch (err) {
      toast(`保存笔记失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setSavingNote(false);
    }
  };

  const hasResult = Boolean(askedQuestion || answer || citations.length > 0 || errorMsg);

  return (
    <div className="dd-ask-shell" data-testid="ask-library-view">
      {/* 48px 统一顶栏 */}
      <div className="sip-topbar wails-drag">
        <div style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0 }}>
          <Library size={16} style={{ color: "var(--accent)", flexShrink: 0 }} />
          <span style={{ fontSize: 14, fontWeight: 600, color: "var(--ink)" }}>问我的整个书房</span>
          <span style={{ fontSize: 12, color: "var(--muted)", whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>
            · 跨课程、听书与电子书的多视角圆桌对照
          </span>
        </div>
        <div className="wails-no-drag" style={{ display: "flex", alignItems: "center", gap: 6 }}>
          {answer.trim() && !streaming && (
            <>
              <Button variant="ghost" size="sm" icon={<Copy size={13} />} onClick={() => void handleCopyReport()}>
                复制报告
              </Button>
              <Button
                variant={savedNote ? "secondary" : "primary"}
                size="sm"
                icon={<BookmarkPlus size={13} />}
                loading={savingNote}
                disabled={savedNote}
                onClick={() => void handleSaveNote()}
                data-testid="ask-library-save-note-btn"
              >
                {savedNote ? "已存入知识本" : "存为知识本笔记"}
              </Button>
            </>
          )}
        </div>
      </div>

      <div className="dd-ask-scroll">
        <div className="dd-ask-inner">
          {/* 顶部输入与示例问题胶囊 */}
          <form
            className="dd-ask-composer"
            onSubmit={(e) => {
              e.preventDefault();
              void runAsk(question);
            }}
          >
            <div className="dd-ask-input-row">
              <input
                type="text"
                className="dd-ask-input"
                value={question}
                onChange={(e) => setQuestion(e.target.value)}
                placeholder="输入你想跨课程对比的问题，例如：各位老师怎么看人口老龄化与资产配置？"
                data-testid="ask-library-input"
              />
              {streaming ? (
                <Button
                  variant="secondary"
                  size="md"
                  icon={<Square size={12} />}
                  onClick={stopStream}
                >
                  停止生成
                </Button>
              ) : (
                <Button
                  type="submit"
                  variant="primary"
                  size="md"
                  icon={<Send size={13} />}
                  disabled={!question.trim()}
                  data-testid="ask-library-submit-btn"
                >
                  开始对照
                </Button>
              )}
            </div>

            <div className="dd-ask-chips">
              <span style={{ fontSize: 11.5, color: "var(--muted)", marginRight: 2 }}>试试这样问：</span>
              {sampleQuestions.map((sq) => (
                <button
                  key={sq}
                  type="button"
                  className="dd-ask-chip"
                  disabled={streaming}
                  onClick={() => void runAsk(sq)}
                >
                  {sq}
                </button>
              ))}
            </div>
          </form>

          {/* 主内容区：综合对照报告 + 原讲引用来源 */}
          {!hasResult ? (
            <EmptyState
              icon={<Sparkles size={22} />}
              title="把你买过的课、听过的书请到同一张圆桌"
              description="先基于本地已缓存文稿与划重点做全文检索，再综合不同讲师与作者的观点给出对照报告，并附可点击直达的原讲引用。"
            />
          ) : (
            <div className="dd-ask-grid">
              {/* 左侧：综合对照报告 */}
              <div className="dd-ask-report" data-testid="ask-library-report">
                <div className="dd-ask-report-head">
                  <div style={{ minWidth: 0 }}>
                    <div style={{ fontSize: 14, fontWeight: 600, color: "var(--ink)" }}>
                      {askedQuestion}
                    </div>
                    <div style={{ fontSize: 11.5, color: "var(--muted)", marginTop: 2 }}>
                      {streaming
                        ? "正在检索本地书房并综合多位讲师视角…"
                        : `综合对照报告 · 参考 ${citations.length} 处原讲来源`}
                    </div>
                  </div>
                  {streaming && <Spinner size={15} />}
                </div>

                {errorMsg ? (
                  <div style={{ fontSize: 13, color: "var(--accent)", lineHeight: 1.6 }}>
                    {errorMsg}
                  </div>
                ) : answer ? (
                  <MarkdownBody content={answer} streaming={streaming} />
                ) : (
                  <div style={{ fontSize: 12.5, color: "var(--muted)", padding: "12px 0" }}>
                    正在汇总相关讲稿与划重点…
                  </div>
                )}
              </div>

              {/* 右侧：原讲引用来源卡片列表 */}
              <aside className="dd-ask-citations" data-testid="ask-library-citations">
                <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                  <span style={{ fontSize: 13, fontWeight: 600, color: "var(--ink)", display: "inline-flex", alignItems: "center", gap: 6 }}>
                    <BookOpen size={14} style={{ color: "var(--accent)" }} />
                    原讲引用来源（{citations.length}）
                  </span>
                  <span style={{ fontSize: 11, color: "var(--muted)" }}>点击直达段落</span>
                </div>

                {citations.length === 0 ? (
                  <div style={{ fontSize: 12, color: "var(--muted)", padding: "10px 2px", lineHeight: 1.6 }}>
                    {streaming
                      ? "正在匹配最相关的课程单讲与原文片段…"
                      : "暂未检索到可定位的原讲片段，请先缓存相关课程文稿。"}
                  </div>
                ) : (
                  citations.map((cite, idx) => (
                    <button
                      key={cite.id || `${cite.productEnid}-${cite.lessonEnid || idx}-${idx}`}
                      type="button"
                      className="dd-ask-cite-card"
                      onClick={() => onOpenCitation?.(cite)}
                      data-testid={`ask-citation-${idx}`}
                    >
                      <div className="dd-ask-cite-meta">
                        <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                          {typeof cite.index === "number" ? `[${cite.index}] ` : `[${idx + 1}] `}
                          {cite.productTitle}
                          {cite.author ? ` · ${cite.author}` : ""}
                        </span>
                        <ArrowUpRight size={13} style={{ flexShrink: 0, color: "var(--accent)" }} />
                      </div>
                      <div style={{ fontSize: 12.5, fontWeight: 600, color: "var(--ink)", lineHeight: 1.4 }}>
                        {cite.lessonTitle}
                      </div>
                      {cite.snippet && <div className="dd-ask-cite-snippet">{cite.snippet}</div>}
                    </button>
                  ))
                )}
              </aside>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

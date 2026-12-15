import {
  BookmarkPlus,
  Compass,
  Feather,
  Heart,
  Loader2,
  MessageSquare,
  Play,
  RefreshCw,
  Send,
  Settings as SettingsIcon,
  Sparkles,
  Square,
  Trash2,
  X,
} from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  api,
  fmtDuration,
  isMock,
  type ChatMessage,
  type Comment,
  type Highlight,
} from "../../api/client";
import { useAppStore, type CompanionTab } from "../../stores/app";
import { trackFromDetail, usePlayerStore } from "../../stores/player";
import { useReaderBridge } from "../reader/bridge";
import { runeLength } from "../reader/offsets";
import { HIGHLIGHT_COLORS } from "../reader/palette";
import { MarkdownBody } from "./markdown";
import "./companion.css";

interface ChatTurn {
  id: string;
  role: "user" | "assistant";
  content: string;
  selection?: string;
  streaming?: boolean;
}

const QUICK_PROMPTS = [
  "提炼本讲最核心的 3 个观点",
  "用一个生活中的例子解释这段话",
  "这一讲可以怎样应用到日常决策？",
];

// 会话级内存缓存（切换标签不丢失已生成的导读与多轮对话）
const guideCache = new Map<string, string>();
const chatCache = new Map<string, ChatTurn[]>();

export function CompanionPanel() {
  const companionOpen = useAppStore((s) => s.companionOpen);
  const setCompanionOpen = useAppStore((s) => s.setCompanionOpen);
  const tab = useAppStore((s) => s.companionTab);
  const setTab = useAppStore((s) => s.setCompanionTab);
  const settings = useAppStore((s) => s.settings);
  const appInfo = useAppStore((s) => s.appInfo);
  const aiSelectionDraft = useAppStore((s) => s.aiSelectionDraft);
  const clearAiSelectionDraft = useAppStore((s) => s.clearAiSelectionDraft);
  const navigate = useAppStore((s) => s.navigate);
  const openPoster = useAppStore((s) => s.openPoster);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);
  const toast = useAppStore((s) => s.toast);

  const detail = useReaderBridge((s) => s.detail);
  const highlights = useReaderBridge((s) => s.highlights);
  const upsertHighlight = useReaderBridge((s) => s.upsertHighlight);
  const removeHighlight = useReaderBridge((s) => s.removeHighlight);
  const requestFocusBlock = useReaderBridge((s) => s.requestFocusBlock);

  const loadLesson = usePlayerStore((s) => s.loadLesson);
  const playerLesson = usePlayerStore((s) => s.lesson);
  const seek = usePlayerStore((s) => s.seek);
  const play = usePlayerStore((s) => s.play);

  const lessonKey = detail ? `${detail.lesson.kind}:${detail.lesson.enid}` : "";
  const aiConfigured = Boolean(settings.ai?.hasKey || appInfo?.aiConfigured);

  // ── 导读状态 ──
  const [guideText, setGuideText] = useState("");
  const [guideBusy, setGuideBusy] = useState(false);
  const [guideError, setGuideError] = useState<string | null>(null);
  const guideAbortRef = useRef<AbortController | null>(null);

  // ── AI 对话状态 ──
  const [turns, setTurns] = useState<ChatTurn[]>([]);
  const [quotedSelection, setQuotedSelection] = useState<string>("");
  const [question, setQuestion] = useState("");
  const [chatBusy, setChatBusy] = useState(false);
  const chatAbortRef = useRef<AbortController | null>(null);
  const chatListRef = useRef<HTMLDivElement | null>(null);
  const chatInputRef = useRef<HTMLTextAreaElement | null>(null);

  // ── 热门留言状态 ──
  const [comments, setComments] = useState<Comment[]>([]);
  const [commentPage, setCommentPage] = useState(1);
  const [commentsHasMore, setCommentsHasMore] = useState(false);
  const [commentsLoading, setCommentsLoading] = useState(false);

  // 切换单讲时同步缓存
  useEffect(() => {
    guideAbortRef.current?.abort();
    chatAbortRef.current?.abort();
    setGuideBusy(false);
    setChatBusy(false);
    setGuideError(null);
    setGuideText(lessonKey ? guideCache.get(lessonKey) || "" : "");
    setTurns(lessonKey ? chatCache.get(lessonKey) || [] : []);
    setComments([]);
    setCommentPage(1);
    setCommentsHasMore(false);
  }, [lessonKey]);

  // 接收来自正文的「问 AI」选文草稿
  useEffect(() => {
    if (!aiSelectionDraft) return;
    setQuotedSelection(aiSelectionDraft.selection);
    if (aiSelectionDraft.question) {
      setQuestion(aiSelectionDraft.question);
    }
    clearAiSelectionDraft();
    window.setTimeout(() => chatInputRef.current?.focus(), 40);
  }, [aiSelectionDraft, clearAiSelectionDraft]);

  // 切到「笔记·留言」时自动加载热门留言
  const loadComments = useCallback(
    async (page: number, append: boolean) => {
      if (!detail || commentsLoading) return;
      setCommentsLoading(true);
      try {
        const res = await api.comments(detail.lesson.kind, detail.lesson.enid, page);
        setComments((prev) => (append ? [...prev, ...(res.list || [])] : res.list || []));
        setCommentsHasMore(Boolean(res.hasMore));
        setCommentPage(page);
      } catch {
        if (!append) setComments([]);
      } finally {
        setCommentsLoading(false);
      }
    },
    [detail, commentsLoading],
  );

  useEffect(() => {
    if (companionOpen && tab === "notes" && detail && comments.length === 0 && !commentsLoading) {
      void loadComments(1, false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [companionOpen, tab, lessonKey]);

  // 汇总本讲官方 elite 划重点
  const eliteBlocks = useMemo(() => {
    if (!detail) return [];
    return detail.blocks
      .map((b, index) => ({ block: b, index }))
      .filter((x) => x.block.type === "elite" && x.block.text.trim());
  }, [detail]);

  // 按段落顺序排列本讲划线
  const sortedHighlights = useMemo(() => {
    return [...highlights].sort((a, b) =>
      a.blockIndex !== b.blockIndex ? a.blockIndex - b.blockIndex : a.startOffset - b.startOffset,
    );
  }, [highlights]);

  // 生成 AI 导读（SSE 流式）
  const runAiGuide = async (refresh = false) => {
    if (!detail || guideBusy) return;
    const ctrl = new AbortController();
    guideAbortRef.current = ctrl;
    setGuideBusy(true);
    setGuideError(null);
    setGuideText("");
    try {
      const full = await api.aiGuide(
        { lessonKind: detail.lesson.kind, lessonEnid: detail.lesson.enid, refresh },
        (_delta, acc) => {
          setGuideText(acc);
        },
        ctrl.signal,
      );
      setGuideText(full);
      if (lessonKey) guideCache.set(lessonKey, full);
    } catch (e) {
      if ((e as Error).name !== "AbortError") {
        setGuideError((e as Error).message || "导读生成失败");
      }
    } finally {
      setGuideBusy(false);
    }
  };

  // 发送多轮 AI 伴读提问（SSE 流式）
  const sendChat = async (overrideQuestion?: string) => {
    if (!detail || chatBusy) return;
    const q = (overrideQuestion ?? question).trim();
    if (!q) return;

    const sel = quotedSelection.trim() || undefined;
    const history: ChatMessage[] = turns
      .filter((t) => !t.streaming && t.content.trim())
      .map((t) => ({
        role: t.role,
        content: t.selection ? `【引用原文】${t.selection}\n\n${t.content}` : t.content,
      }));

    const userTurn: ChatTurn = {
      id: `u_${Date.now()}`,
      role: "user",
      content: q,
      selection: sel,
    };
    const botId = `a_${Date.now()}`;
    const assistantTurn: ChatTurn = {
      id: botId,
      role: "assistant",
      content: "",
      streaming: true,
    };

    const nextTurns = [...turns, userTurn, assistantTurn];
    setTurns(nextTurns);
    if (!overrideQuestion) setQuestion("");
    setQuotedSelection("");

    const ctrl = new AbortController();
    chatAbortRef.current = ctrl;
    setChatBusy(true);

    const scrollBottom = () => {
      window.requestAnimationFrame(() => {
        if (chatListRef.current) {
          chatListRef.current.scrollTop = chatListRef.current.scrollHeight;
        }
      });
    };
    scrollBottom();

    try {
      const full = await api.aiChat(
        {
          lessonKind: detail.lesson.kind,
          lessonEnid: detail.lesson.enid,
          question: q,
          selection: sel,
          history,
        },
        (_delta, acc) => {
          setTurns((cur) =>
            cur.map((t) => (t.id === botId ? { ...t, content: acc, streaming: true } : t)),
          );
          scrollBottom();
        },
        ctrl.signal,
      );
      setTurns((cur) => {
        const fin = cur.map((t) => (t.id === botId ? { ...t, content: full, streaming: false } : t));
        if (lessonKey) chatCache.set(lessonKey, fin);
        return fin;
      });
    } catch (e) {
      const aborted = (e as Error).name === "AbortError";
      setTurns((cur) => {
        const fin = cur.map((t) =>
          t.id === botId
            ? {
                ...t,
                content: aborted
                  ? t.content || "（已停止生成）"
                  : `请求失败：${(e as Error).message || "请检查 AI 设置"}`,
                streaming: false,
              }
            : t,
        );
        if (lessonKey) chatCache.set(lessonKey, fin);
        return fin;
      });
    } finally {
      setChatBusy(false);
    }
  };

  // 将划重点或热门留言收录到金句库
  const collectToQuote = async (text: string, blockIndex: number, endOffset: number, note = "") => {
    if (!detail) return;
    try {
      const created = await api.createHighlight({
        productEnid: detail.productEnid,
        productTitle: detail.productTitle,
        lessonEnid: detail.lesson.enid,
        lessonKind: detail.lesson.kind,
        lessonTitle: detail.lesson.title,
        author: detail.author,
        blockIndex,
        startOffset: 0,
        endOffset,
        text,
        note,
        audioTime: -1,
        color: "amber",
        isQuote: true,
      });
      upsertHighlight(created);
      bumpHighlights();
      toast("已收录到金句库", "success");
    } catch (e) {
      toast((e as Error).message || "收录失败", "error");
    }
  };

  const handleJumpPlay = (h: Highlight) => {
    requestFocusBlock(h.blockIndex, h.id);
    if (h.audioTime >= 0 && detail) {
      const isSame =
        playerLesson &&
        playerLesson.enid === detail.lesson.enid &&
        playerLesson.kind === detail.lesson.kind;
      if (isSame) {
        seek(h.audioTime);
        play();
      } else {
        const tr = trackFromDetail(detail);
        if (tr) loadLesson(tr, { autoPlay: true, startAt: h.audioTime });
      }
    }
  };

  if (!companionOpen) return null;

  return (
    <aside className="dd-companion" data-testid="companion-panel">
      {/* 48px 顶栏：三标签切换 + 关闭 */}
      <div className="sip-topbar wails-drag" style={{ padding: "0 10px", gap: 6 }}>
        <div className="dd-companion-tabs wails-no-drag" role="tablist" aria-label="伴读栏标签">
          {(
            [
              { id: "guide", label: "导读·重点" },
              { id: "ai", label: "AI 伴读" },
              { id: "notes", label: `笔记·留言${highlights.length ? ` (${highlights.length})` : ""}` },
            ] as { id: CompanionTab; label: string }[]
          ).map((t) => (
            <button
              key={t.id}
              type="button"
              role="tab"
              aria-selected={tab === t.id}
              data-testid={`companion-tab-${t.id}`}
              className={`dd-companion-tab ${tab === t.id ? "is-active" : ""}`}
              onClick={() => setTab(t.id)}
            >
              {t.label}
            </button>
          ))}
        </div>
        <button
          type="button"
          className="sip-btn sip-btn--ghost sip-btn--icon wails-no-drag"
          aria-label="收起伴读栏"
          title="收起伴读栏"
          onClick={() => setCompanionOpen(false)}
        >
          <X size={14} />
        </button>
      </div>

      {!detail ? (
        <div className="dd-companion-body" style={{ justifyContent: "center", alignItems: "center", textAlign: "center" }}>
          <Compass size={26} style={{ color: "var(--muted)", opacity: 0.6 }} />
          <div style={{ fontSize: 13, color: "var(--muted)", lineHeight: 1.6 }}>
            打开任意一讲文稿后，这里会展示本讲划重点、AI 伴读问答与热门留言。
          </div>
        </div>
      ) : tab === "guide" ? (
        /* ─────────────── 标签一：导读·重点 ─────────────── */
        <div className="dd-companion-body">
          <section className="dd-section-card">
            <div className="dd-section-head">
              <span className="dd-section-title">
                <Sparkles size={13} /> AI 本讲导读
              </span>
              <div style={{ display: "flex", gap: 4 }}>
                {guideBusy ? (
                  <button
                    type="button"
                    className="sip-btn sip-btn--ghost sip-btn--sm"
                    onClick={() => guideAbortRef.current?.abort()}
                  >
                    <Square size={11} /> 停止
                  </button>
                ) : guideText ? (
                  <button
                    type="button"
                    className="sip-btn sip-btn--ghost sip-btn--sm"
                    onClick={() => void runAiGuide(true)}
                  >
                    <RefreshCw size={12} /> 重新生成
                  </button>
                ) : null}
              </div>
            </div>

            {!aiConfigured ? (
              <div
                style={{
                  padding: "8px 10px",
                  borderRadius: "var(--radius-md)",
                  background: "var(--list)",
                  border: "1px solid var(--border)",
                  fontSize: 12,
                  color: "var(--muted)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  gap: 8,
                }}
              >
                <span>尚未配置 AI 模型密钥{isMock ? "（当前可体验演示导读）" : ""}</span>
                <button
                  type="button"
                  className="sip-btn sip-btn--secondary sip-btn--sm"
                  onClick={() => navigate({ view: "settings", tab: "ai" })}
                >
                  <SettingsIcon size={12} /> 去设置
                </button>
              </div>
            ) : null}

            {guideText || guideBusy ? (
              <MarkdownBody content={guideText} streaming={guideBusy} />
            ) : (
              <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
                {guideError ? (
                  <div style={{ fontSize: 12, color: "var(--hl-crimson-line)" }}>{guideError}</div>
                ) : (
                  <div style={{ fontSize: 12.5, color: "var(--muted)", lineHeight: 1.55 }}>
                    一键提炼《{detail.lesson.title}》的核心论点、逻辑脉络与行动建议。
                  </div>
                )}
                {(aiConfigured || isMock) && (
                  <button
                    type="button"
                    data-testid="generate-ai-guide"
                    className="sip-btn sip-btn--primary"
                    onClick={() => void runAiGuide(false)}
                  >
                    <Sparkles size={13} /> 生成 AI 导读
                  </button>
                )}
              </div>
            )}
          </section>

          <section className="dd-section-card">
            <div className="dd-section-head">
              <span className="dd-section-title">本讲划重点（{eliteBlocks.length}）</span>
            </div>
            {eliteBlocks.length === 0 ? (
              <div style={{ fontSize: 12.5, color: "var(--muted)" }}>本讲暂无官方划重点段落。</div>
            ) : (
              eliteBlocks.map(({ block, index }) => {
                const cleanText = block.text.replace(/^划重点[：:]\s*/, "");
                return (
                  <div key={index} className="dd-elite-item">
                    <div
                      role="button"
                      tabIndex={0}
                      style={{ cursor: "pointer" }}
                      title="点击定位到正文段落"
                      onClick={() => requestFocusBlock(index)}
                      onKeyDown={(e) => e.key === "Enter" && requestFocusBlock(index)}
                    >
                      {cleanText}
                    </div>
                    <div className="dd-elite-item-actions">
                      <button
                        type="button"
                        className="sip-btn sip-btn--ghost sip-btn--sm"
                        onClick={() =>
                          void collectToQuote(block.text, index, runeLength(block.text))
                        }
                      >
                        <BookmarkPlus size={12} /> 收金句
                      </button>
                      <button
                        type="button"
                        className="sip-btn sip-btn--ghost sip-btn--sm"
                        onClick={() =>
                          openPoster({
                            text: cleanText,
                            productTitle: detail.productTitle,
                            lessonTitle: detail.lesson.title,
                            author: detail.author,
                          })
                        }
                      >
                        海报
                      </button>
                    </div>
                  </div>
                );
              })
            )}
          </section>
        </div>
      ) : tab === "ai" ? (
        /* ─────────────── 标签二：AI 伴读 ─────────────── */
        <div className="dd-chat-wrap">
          {!aiConfigured ? (
            <div style={{ padding: "12px 14px 0" }}>
              <div className="dd-section-card">
                <div style={{ fontSize: 12.5, fontWeight: 600 }}>配置 AI 伴读助手</div>
                <div style={{ fontSize: 12, color: "var(--muted)", lineHeight: 1.55 }}>
                  在设置中填写兼容 OpenAI 的接口地址与 API Key（如 DeepSeek / OpenRouter / 本地 Ollama），即可结合当前课程全文多轮追问。
                  {isMock ? "（当前处于演示模式，可直接发送提问体验流式回答）" : ""}
                </div>
                <button
                  type="button"
                  data-testid="ai-goto-settings"
                  className="sip-btn sip-btn--secondary"
                  onClick={() => navigate({ view: "settings", tab: "ai" })}
                >
                  <SettingsIcon size={13} /> 前往设置配置 AI
                </button>
              </div>
            </div>
          ) : null}

          <div ref={chatListRef} className="dd-chat-list">
            {turns.length === 0 ? (
              <div style={{ margin: "auto 0", display: "flex", flexDirection: "column", gap: 10 }}>
                <div style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 12.5, color: "var(--muted)" }}>
                  <Feather size={14} /> 围绕《{detail.lesson.title}》自由提问，或在正文中划选句子点「问 AI」：
                </div>
                <div className="dd-quick-prompts">
                  {QUICK_PROMPTS.map((p) => (
                    <button
                      key={p}
                      type="button"
                      className="dd-prompt-chip"
                      disabled={!aiConfigured && !isMock}
                      onClick={() => void sendChat(p)}
                    >
                      {p}
                    </button>
                  ))}
                </div>
              </div>
            ) : (
              turns.map((t) => (
                <div
                  key={t.id}
                  className={`dd-chat-msg ${t.role === "user" ? "is-user" : "is-assistant"}`}
                >
                  {t.selection ? (
                    <div
                      style={{
                        fontSize: 11.5,
                        color: "var(--muted)",
                        fontFamily: "var(--font-serif)",
                        paddingBottom: 6,
                        marginBottom: 6,
                        borderBottom: "1px solid var(--border)",
                      }}
                    >
                      「{t.selection}」
                    </div>
                  ) : null}
                  {t.role === "assistant" ? (
                    <MarkdownBody content={t.content} streaming={t.streaming} />
                  ) : (
                    <div>{t.content}</div>
                  )}
                </div>
              ))
            )}
          </div>

          <div className="dd-chat-compose">
            {quotedSelection ? (
              <div className="dd-chat-quote">
                <div className="dd-chat-quote-text">引用：「{quotedSelection}」</div>
                <button
                  type="button"
                  className="sip-btn sip-btn--ghost sip-btn--icon sip-btn--sm"
                  aria-label="移除引用"
                  onClick={() => setQuotedSelection("")}
                >
                  <X size={12} />
                </button>
              </div>
            ) : null}

            <div className="dd-chat-input-row">
              <textarea
                ref={chatInputRef}
                data-testid="ai-chat-input"
                className="dd-chat-textarea"
                rows={2}
                disabled={!aiConfigured && !isMock}
                placeholder={
                  aiConfigured || isMock
                    ? "向 AI 伴读提问（Enter 发送，Shift+Enter 换行）…"
                    : "请先在设置中配置 AI API Key"
                }
                value={question}
                onChange={(e) => setQuestion(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.shiftKey) {
                    e.preventDefault();
                    void sendChat();
                  }
                }}
              />
              {chatBusy ? (
                <button
                  type="button"
                  className="sip-btn sip-btn--secondary sip-btn--icon"
                  style={{ height: 36, width: 36 }}
                  title="停止回答"
                  onClick={() => chatAbortRef.current?.abort()}
                >
                  <Square size={14} />
                </button>
              ) : (
                <button
                  type="button"
                  data-testid="ai-chat-send"
                  className="sip-btn sip-btn--primary sip-btn--icon"
                  style={{ height: 36, width: 36 }}
                  title="发送"
                  disabled={(!aiConfigured && !isMock) || !question.trim()}
                  onClick={() => void sendChat()}
                >
                  <Send size={14} />
                </button>
              )}
            </div>
          </div>
        </div>
      ) : (
        /* ─────────────── 标签三：笔记·留言 ─────────────── */
        <div className="dd-companion-body">
          <section className="dd-section-card">
            <div className="dd-section-head">
              <span className="dd-section-title">本讲划线与笔记（{sortedHighlights.length}）</span>
            </div>
            {sortedHighlights.length === 0 ? (
              <div style={{ fontSize: 12.5, color: "var(--muted)", lineHeight: 1.55 }}>
                在正文中划选任意句子即可添加 4 色划线、个人想法或音频时间锚点。
              </div>
            ) : (
              sortedHighlights.map((h) => {
                const sw = HIGHLIGHT_COLORS.find((c) => c.id === h.color) || HIGHLIGHT_COLORS[0];
                return (
                  <div key={h.id} className="dd-note-card">
                    <div
                      className="dd-note-quote"
                      title="点击定位到正文段落"
                      onClick={() => requestFocusBlock(h.blockIndex, h.id)}
                    >
                      {h.text}
                    </div>
                    {h.note ? <div className="dd-note-thought">{h.note}</div> : null}
                    <div className="dd-note-foot">
                      <div style={{ display: "inline-flex", alignItems: "center", gap: 8 }}>
                        <span className="dd-note-color-dot" style={{ background: sw.dotVar }} />
                        {h.audioTime >= 0 ? (
                          <button
                            type="button"
                            className="sip-btn sip-btn--ghost sip-btn--sm"
                            style={{ height: 20, padding: "0 6px", color: "var(--accent)" }}
                            title="跳转到该音频位置播放"
                            onClick={() => handleJumpPlay(h)}
                          >
                            <Play size={10} /> {fmtDuration(h.audioTime)}
                          </button>
                        ) : null}
                      </div>
                      <div style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
                        <button
                          type="button"
                          className="sip-btn sip-btn--ghost sip-btn--sm"
                          style={{ height: 22, padding: "0 6px" }}
                          onClick={() =>
                            openPoster({
                              text: h.text,
                              productTitle: detail.productTitle,
                              lessonTitle: detail.lesson.title,
                              author: detail.author,
                              note: h.note,
                            })
                          }
                        >
                          海报
                        </button>
                        <button
                          type="button"
                          className="sip-btn sip-btn--ghost sip-btn--icon"
                          style={{ width: 22, height: 22 }}
                          title="删除划线"
                          onClick={async () => {
                            try {
                              await api.deleteHighlight(h.id);
                              removeHighlight(h.id);
                              bumpHighlights();
                              toast("已删除划线", "info");
                            } catch (e) {
                              toast((e as Error).message || "删除失败", "error");
                            }
                          }}
                        >
                          <Trash2 size={12} />
                        </button>
                      </div>
                    </div>
                  </div>
                );
              })
            )}
          </section>

          <section className="dd-section-card">
            <div className="dd-section-head">
              <span className="dd-section-title">
                <MessageSquare size={13} /> 热门留言
              </span>
              <button
                type="button"
                className="sip-btn sip-btn--ghost sip-btn--icon sip-btn--sm"
                title="刷新留言"
                disabled={commentsLoading}
                onClick={() => void loadComments(1, false)}
              >
                <RefreshCw
                  size={12}
                  style={commentsLoading ? { animation: "sip-spin 0.9s linear infinite" } : undefined}
                />
              </button>
            </div>

            {commentsLoading && comments.length === 0 ? (
              <div style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 12, color: "var(--muted)" }}>
                <Loader2 size={14} style={{ animation: "sip-spin 0.9s linear infinite" }} /> 正在拉取留言…
              </div>
            ) : comments.length === 0 ? (
              <div style={{ fontSize: 12.5, color: "var(--muted)" }}>暂无热门留言。</div>
            ) : (
              <>
                {comments.map((c) => (
                  <div key={c.id} className="dd-comment-card">
                    <div className="dd-comment-head">
                      <span className="dd-comment-author">{c.author}</span>
                      {c.likes > 0 ? (
                        <span style={{ display: "inline-flex", alignItems: "center", gap: 3 }}>
                          <Heart size={11} /> {c.likes}
                        </span>
                      ) : null}
                    </div>
                    <div className="dd-comment-body">{c.content}</div>
                    {c.reply ? (
                      <div className="dd-comment-reply">
                        <strong style={{ color: "var(--ink)" }}>{c.replyAuthor || "作者"}：</strong>
                        {c.reply}
                      </div>
                    ) : null}
                    <div style={{ display: "flex", justifyContent: "flex-end", gap: 4 }}>
                      <button
                        type="button"
                        className="sip-btn sip-btn--ghost sip-btn--sm"
                        onClick={() =>
                          void collectToQuote(
                            c.content,
                            0,
                            0,
                            c.reply
                              ? `${c.replyAuthor || "作者"}回复：${c.reply}`
                              : `来自学员「${c.author}」留言`,
                          )
                        }
                      >
                        <BookmarkPlus size={12} /> 收金句
                      </button>
                      <button
                        type="button"
                        className="sip-btn sip-btn--ghost sip-btn--sm"
                        onClick={() =>
                          openPoster({
                            text: c.content,
                            productTitle: detail.productTitle,
                            lessonTitle: detail.lesson.title,
                            author: `${c.author} · 留言`,
                          })
                        }
                      >
                        海报
                      </button>
                    </div>
                  </div>
                ))}
                {commentsHasMore ? (
                  <button
                    type="button"
                    className="sip-btn sip-btn--secondary sip-btn--sm"
                    disabled={commentsLoading}
                    onClick={() => void loadComments(commentPage + 1, true)}
                  >
                    {commentsLoading ? "加载中…" : "加载更多留言"}
                  </button>
                ) : null}
              </>
            )}
          </section>
        </div>
      )}
    </aside>
  );
}

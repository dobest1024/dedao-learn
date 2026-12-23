import { DiscussionSummary } from "./DiscussionSummary";
import {
  BookmarkPlus,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
  Copy,
  Download,
  Flag,
  Hash,
  Heart,
  Loader2,
  Lock,
  Maximize2,
  MessageSquare,
  MoreVertical,
  RefreshCw,
  SlidersHorizontal,
  Trash2,
  UserPlus,
  X,
} from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  api,
  imgUrl,
  type Comment,
  type CommentImage,
  type CommentReply,
  type CommentSort,
  type CommentTab,
  type CommentTopic,
  type FollowState,
  type LessonKind,
  type ReportReason,
} from "../../api/client";
import { useAppStore } from "../../stores/app";
import { copyImageToClipboard, saveImageToDisk } from "../../utils/imageActions";
import { Dialog, Popover } from "../common";
import { CommentBody } from "./CommentBody";

const MAX_COMMENT_LENGTH = 5000;
const DEBOUNCE_MS = 1000;

/** 格式化留言日期：今年显示 MM-DD，往年显示 YYYY-MM-DD */
export function formatCommentDate(ts: number, nowDate: Date = new Date()): string {
  if (!ts || !Number.isFinite(ts)) return "";
  const ms = ts > 1e12 ? ts : ts * 1000;
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return "";
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return y === nowDate.getFullYear() ? `${m}-${day}` : `${y}-${m}-${day}`;
}

/** 28px 圆形头像；图片加载失败或为空时回退首字母头像 */
export function CommentAvatar({
  src,
  name,
  size = 28,
  testId,
}: {
  src?: string;
  name: string;
  size?: number;
  testId?: string;
}) {
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    setFailed(false);
  }, [src]);

  const resolved = src ? imgUrl(src) : "";
  const initial = (name || "友").trim().slice(0, 1).toUpperCase();

  if (!resolved || failed) {
    return (
      <span
        className="dd-comment-avatar dd-comment-avatar--fallback"
        data-testid={testId ? `${testId}-fallback` : undefined}
        style={{ width: size, height: size, fontSize: Math.max(11, Math.round(size * 0.43)) }}
        aria-hidden="true"
      >
        {initial}
      </span>
    );
  }

  return (
    <img
      src={resolved}
      alt={name}
      width={size}
      height={size}
      className="dd-comment-avatar"
      data-testid={testId}
      style={{ width: size, height: size }}
      onError={() => setFailed(true)}
    />
  );
}

interface ReplyThreadState {
  open: boolean;
  loading: boolean;
  loaded: boolean;
  list: CommentReply[];
  hasMore: boolean;
  cursor: string;
  total: number;
}

export interface LessonCommentsSectionProps {
  kind: LessonKind;
  enid: string;
  productTitle: string;
  lessonTitle: string;
  active: boolean;
  onSaveSummary?: (text: string, reference: string) => void;
  onSaveQuote: (c: Comment) => void;
  onOpenPoster: (c: Comment) => void;
}

export function LessonCommentsSection(props: LessonCommentsSectionProps) {
  const uid = useAppStore((s) => s.user?.uidHazy);
  return <CommentSession key={JSON.stringify([uid, props.kind, props.enid])} {...props} />;
}

function CommentSession({
  kind,
  enid,
  productTitle,
  lessonTitle,
  active,
  onSaveSummary,
  onSaveQuote,
  onOpenPoster,
}: LessonCommentsSectionProps) {
  const user = useAppStore((s) => s.user);
  const toast = useAppStore((s) => s.toast);

  // ── 列表状态 ──
  const [tab, setTab] = useState<CommentTab>("elite");
  const [sort, setSort] = useState<CommentSort>("like");
  const [onlyReplied, setOnlyReplied] = useState(false);
  const [comments, setComments] = useState<Comment[]>([]);
  const [myComments, setMyComments] = useState<Comment[]>([]);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState(false);
  const [initialized, setInitialized] = useState(false);
  const [canPost, setCanPost] = useState<boolean>(false);
  const [postHint, setPostHint] = useState<string>("");
  const [tabTotals, setTabTotals] = useState<{ elite?: number; all?: number }>({});

  // ── 发布输入状态 ──
  const [draft, setDraft] = useState("");
  const [isPublic, setIsPublic] = useState(true);
  const [selectedTopic, setSelectedTopic] = useState<CommentTopic | null>(null);
  const [topicPopoverOpen, setTopicPopoverOpen] = useState(false);
  const [topicQuery, setTopicQuery] = useState("");
  const [topics, setTopics] = useState<CommentTopic[]>([]);
  const [topicsLoading, setTopicsLoading] = useState(false);
  const [fullscreenOpen, setFullscreenOpen] = useState(false);
  const [publishConfirmOpen, setPublishConfirmOpen] = useState(false);
  const [publishing, setPublishing] = useState(false);

  // ── 筛选、菜单、删除、举报、灯箱、楼中楼 ──
  const [filterOpen, setFilterOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Comment | null>(null);
  const [deleting, setDeleting] = useState(false);

  const [reportTarget, setReportTarget] = useState<Comment | null>(null);
  const [reportReasons, setReportReasons] = useState<ReportReason[]>([]);
  const [reportReasonsLoading, setReportReasonsLoading] = useState(false);
  const [selectedReasonType, setSelectedReasonType] = useState<string>("");
  const [reportOtherText, setReportOtherText] = useState("");
  const [reporting, setReporting] = useState(false);

  const [lightbox, setLightbox] = useState<{ images: CommentImage[]; index: number } | null>(null);
  const [replyThreads, setReplyThreads] = useState<Record<string, ReplyThreadState>>({});

  // 防抖时间表（同一对象 1 秒内只发 1 次）
  const likeStampRef = useRef<Map<string, number>>(new Map());
  const followStampRef = useRef<Map<string, number>>(new Map());
  const requestSeqRef = useRef(0);

  const expectedUid = user?.uidHazy;
  useEffect(() => () => { requestSeqRef.current++; }, []);

  // 灯箱 Esc / 左右键
  useEffect(() => {
    if (!lightbox) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        setLightbox(null);
      } else if (e.key === "ArrowLeft") {
        setLightbox((prev) =>
          prev && prev.images.length > 1
            ? { ...prev, index: (prev.index - 1 + prev.images.length) % prev.images.length }
            : prev,
        );
      } else if (e.key === "ArrowRight") {
        setLightbox((prev) =>
          prev && prev.images.length > 1
            ? { ...prev, index: (prev.index + 1) % prev.images.length }
            : prev,
        );
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [lightbox]);

  const fetchMyComments = useCallback(async () => {
    try {
      const res = await api.myComments(kind, enid);
      setMyComments(Array.isArray(res?.list) ? res.list : []);
    } catch {
      setMyComments([]);
    }
  }, [kind, enid]);

  const fetchComments = useCallback(
    async (opts: {
      tab: CommentTab;
      sort: CommentSort;
      onlyReplied: boolean;
      page: number;
      append?: boolean;
      refresh?: boolean;
      prependComment?: Comment;
    }) => {
      const seq = ++requestSeqRef.current;
      setLoading(true);
      try {
        const res = await api.comments(kind, enid, {
          tab: opts.tab,
          sort: opts.sort,
          onlyReplied: opts.onlyReplied,
          page: opts.page,
          refresh: opts.refresh,
        });
        if (seq !== requestSeqRef.current) return;
        const incoming = Array.isArray(res?.list) ? res.list : [];
        let nextList = incoming;
        if (opts.prependComment) {
          const rest = incoming.filter((c) => c.id !== opts.prependComment!.id);
          nextList = [opts.prependComment, ...rest];
        }
        setComments((prev) => (opts.append ? [...prev, ...nextList] : nextList));
        setHasMore(Boolean(res?.hasMore));
        setPage(opts.page);
        if (typeof res?.canPost === "boolean") {
          setCanPost(res.canPost);
        }
        setPostHint(res?.postHint || "");
        if (typeof res?.total === "number") {
          setTabTotals((prev) => ({
            ...prev,
            [opts.tab]: res.total,
          }));
        }
        setInitialized(true);
        if (opts.refresh) {
          toast("已刷新留言", "success");
        }
      } catch (e: any) {
        if (seq !== requestSeqRef.current) return;
        if (!opts.append) setComments([]);
        setInitialized(true);
        if (opts.refresh) {
          toast(e?.message || "刷新留言失败", "error");
        }
      } finally {
        if (seq === requestSeqRef.current) {
          setLoading(false);
        }
      }
    },
    [kind, enid, toast],
  );

  // 面板激活时自动加载
  useEffect(() => {
    if (!active || initialized) return;
    void fetchComments({ tab, sort, onlyReplied, page: 1 });
    void fetchMyComments();
  }, [active, initialized, tab, sort, onlyReplied, fetchComments, fetchMyComments]);

  // 话题列表加载（打开弹出框或输入搜索关键词）
  useEffect(() => {
    if (!topicPopoverOpen) return;
    let cancelled = false;
    setTopicsLoading(true);
    const timer = window.setTimeout(() => {
      api
        .commentTopics(topicQuery.trim())
        .then((res) => {
          if (!cancelled) setTopics(Array.isArray(res) ? res : []);
        })
        .catch(() => {
          if (!cancelled) setTopics([]);
        })
        .finally(() => {
          if (!cancelled) setTopicsLoading(false);
        });
    }, topicQuery.trim() ? 180 : 0);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [topicPopoverOpen, topicQuery]);

  // 切标签
  const handleSwitchTab = (nextTab: CommentTab) => {
    if (nextTab === tab) return;
    setTab(nextTab);
    void fetchComments({ tab: nextTab, sort, onlyReplied, page: 1 });
  };

  // 切排序
  const handleSwitchSort = (nextSort: CommentSort) => {
    setSort(nextSort);
    setFilterOpen(false);
    void fetchComments({ tab, sort: nextSort, onlyReplied, page: 1 });
  };

  // 切「只看作者回复」
  const handleToggleOnlyReplied = () => {
    const next = !onlyReplied;
    setOnlyReplied(next);
    void fetchComments({ tab, sort, onlyReplied: next, page: 1 });
  };

  // 手动刷新
  const handleRefresh = () => {
    void fetchComments({ tab, sort, onlyReplied, page: 1, refresh: true });
    void fetchMyComments();
  };

  // 触发发布（仅弹确认框，不直接发请求）
  const trimmedDraft = draft.trim();
  const canSubmitDraft = trimmedDraft.length > 0 && trimmedDraft.length <= MAX_COMMENT_LENGTH && !publishing;

  const requestPublish = () => {
    if (!canSubmitDraft) return;
    setPublishConfirmOpen(true);
  };

  const confirmPublish = async () => {
    if (!canSubmitDraft || !expectedUid || useAppStore.getState().user?.uidHazy !== expectedUid) return;
    setPublishing(true);
    try {
      const created = await api.createComment(enid, {
        content: trimmedDraft,
        public: isPublic,
        topicId: selectedTopic?.id,
      }, expectedUid, kind);
      toast("已发表", "success");
      setDraft("");
      setSelectedTopic(null);
      setPublishConfirmOpen(false);
      setFullscreenOpen(false);
      setTab("all");
      void fetchComments({
        tab: "all",
        sort,
        onlyReplied,
        page: 1,
        refresh: false,
        prependComment: created,
      });
      void fetchMyComments();
    } catch (e: any) {
      toast(e?.message || "发表留言失败", "error");
    } finally {
      setPublishing(false);
    }
  };

  // 点赞 / 取消点赞（乐观更新 + 1 秒防抖 + 失败回滚）
  const handleToggleLike = async (c: Comment) => {
    const nowMs = Date.now();
    const last = likeStampRef.current.get(c.id) ?? 0;
    if (nowMs - last < DEBOUNCE_MS) return;
    likeStampRef.current.set(c.id, nowMs);

    const prevLiked = Boolean(c.isLiked);
    const prevLikes = c.likes;
    const nextLiked = !prevLiked;
    const nextLikes = Math.max(0, prevLikes + (nextLiked ? 1 : -1));

    const applyUpdate = (list: Comment[]) =>
      list.map((item) => (item.id === c.id ? { ...item, isLiked: nextLiked, likes: nextLikes } : item));
    const applyRollback = (list: Comment[]) =>
      list.map((item) => (item.id === c.id ? { ...item, isLiked: prevLiked, likes: prevLikes } : item));

    setComments(applyUpdate);
    setMyComments(applyUpdate);

    try {
      await api.likeComment(c.id, nextLiked, expectedUid);
    } catch (e: any) {
      setComments(applyRollback);
      setMyComments(applyRollback);
      toast(e?.message || "点赞操作失败，已还原", "error");
    }
  };

  // 关注（即点即生效 + 1 秒防抖 + 失败回滚）
  const handleFollow = async (c: Comment) => {
    const uid = c.authorUid;
    if (!uid) return;
    const nowMs = Date.now();
    const last = followStampRef.current.get(uid) ?? 0;
    if (nowMs - last < DEBOUNCE_MS) return;
    followStampRef.current.set(uid, nowMs);

    const prevFollow: FollowState = c.follow ?? 0;
    const nextFollow: FollowState = prevFollow === 2 ? 3 : 1;

    const applyFollow = (state: FollowState) => (list: Comment[]) =>
      list.map((item) => (item.authorUid === uid ? { ...item, follow: state } : item));

    setComments(applyFollow(nextFollow));
    setMyComments(applyFollow(nextFollow));

    try {
      await api.followUser(uid, true, expectedUid);
      toast(`已关注 ${c.author}`, "success");
    } catch (e: any) {
      setComments(applyFollow(prevFollow));
      setMyComments(applyFollow(prevFollow));
      toast(e?.message || "关注失败，已还原", "error");
    }
  };

  // 删除自己的留言（确认后发送）
  const confirmDelete = async () => {
    if (!deleteTarget || deleting) return;
    setDeleting(true);
    const targetId = deleteTarget.id;
    try {
      await api.deleteComment(targetId, { kind, enid }, expectedUid);
      setComments((prev) => prev.filter((item) => item.id !== targetId));
      setMyComments((prev) => prev.filter((item) => item.id !== targetId));
      setDeleteTarget(null);
      toast("已删除留言", "success");
    } catch (e: any) {
      toast(e?.message || "删除留言失败", "error");
    } finally {
      setDeleting(false);
    }
  };

  // 打开举报对话框
  const openReportDialog = async (c: Comment) => {
    setReportTarget(c);
    setSelectedReasonType("");
    setReportOtherText("");
    if (reportReasons.length === 0) {
      setReportReasonsLoading(true);
      try {
        const list = await api.reportReasons();
        const normalized = Array.isArray(list) ? list : [];
        setReportReasons(normalized);
        if (normalized.length > 0) {
          setSelectedReasonType(String(normalized[0].type));
        }
      } catch (e: any) {
        toast(e?.message || "获取举报原因失败", "error");
      } finally {
        setReportReasonsLoading(false);
      }
    } else {
      setSelectedReasonType(String(reportReasons[0].type));
    }
  };

  const selectedReasonObj = useMemo(
    () => reportReasons.find((r) => String(r.type) === selectedReasonType) || null,
    [reportReasons, selectedReasonType],
  );

  const confirmReport = async () => {
    if (!reportTarget || !selectedReasonObj || reporting) return;
    const info = selectedReasonObj.isOther ? reportOtherText.trim() : selectedReasonObj.info;
    if (!info) {
      toast("请填写举报原因", "error");
      return;
    }
    setReporting(true);
    try {
      await api.reportComment(reportTarget.id, {
        info,
        authorUid: reportTarget.authorUid || "",
      }, expectedUid);
      setReportTarget(null);
      toast("已提交举报", "success");
    } catch (e: any) {
      toast(e?.message || "举报失败", "error");
    } finally {
      setReporting(false);
    }
  };

  // 复制文本
  const handleCopyContent = async (text: string) => {
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
      }
      toast("已复制留言内容", "success");
    } catch {
      toast("复制失败", "error");
    }
  };

  // 楼中楼展开 / 加载更多
  const loadReplies = async (noteId: string, cursor = "", append = false) => {
    setReplyThreads((prev) => ({
      ...prev,
      [noteId]: {
        open: true,
        loading: true,
        loaded: prev[noteId]?.loaded ?? false,
        list: prev[noteId]?.list ?? [],
        hasMore: prev[noteId]?.hasMore ?? false,
        cursor: prev[noteId]?.cursor ?? "",
        total: prev[noteId]?.total ?? 0,
      },
    }));
    try {
      const res = await api.commentReplies(noteId, cursor, 20);
      setReplyThreads((prev) => {
        const cur = prev[noteId];
        const incoming = Array.isArray(res?.list) ? res.list : [];
        return {
          ...prev,
          [noteId]: {
            open: true,
            loading: false,
            loaded: true,
            list: append && cur ? [...cur.list, ...incoming] : incoming,
            hasMore: Boolean(res?.hasMore),
            cursor: res?.cursor || "",
            total: res?.total ?? incoming.length,
          },
        };
      });
    } catch (e: any) {
      setReplyThreads((prev) => ({
        ...prev,
        [noteId]: {
          ...(prev[noteId] || { open: true, loaded: false, list: [], hasMore: false, cursor: "", total: 0 }),
          loading: false,
        },
      }));
      toast(e?.message || "加载回复失败", "error");
    }
  };

  const toggleReplies = (noteId: string) => {
    const cur = replyThreads[noteId];
    if (cur?.open) {
      setReplyThreads((prev) => ({ ...prev, [noteId]: { ...cur, open: false } }));
      return;
    }
    if (cur?.loaded) {
      setReplyThreads((prev) => ({ ...prev, [noteId]: { ...cur, open: true } }));
      return;
    }
    void loadReplies(noteId, "", false);
  };

  const myDisplayName = user?.nickname || "我";
  const hasActiveFilter = sort !== "like" || onlyReplied;

  const renderComposerControls = (inFullscreen = false) => (
    <div className="dd-comment-composer-bar">
      <div className="dd-comment-composer-tools">
        <Popover
          open={topicPopoverOpen}
          onOpenChange={setTopicPopoverOpen}
          align="start"
          side="top"
          width={260}
          trigger={
            <button
              type="button"
              data-testid={inFullscreen ? "comment-topic-btn-fs" : "comment-topic-btn"}
              className={`sip-btn sip-btn--ghost sip-btn--sm ${selectedTopic ? "is-active" : ""}`}
              title="添加话题"
            >
              <Hash size={13} /> 话题
            </button>
          }
        >
          {(close) => (
            <div className="dd-comment-topic-pop" data-testid="comment-topic-popover">
              <input
                type="text"
                className="dd-comment-topic-search"
                data-testid="comment-topic-search"
                placeholder="搜索话题…"
                value={topicQuery}
                onChange={(e) => setTopicQuery(e.target.value)}
              />
              <div className="dd-comment-topic-list">
                {topicsLoading ? (
                  <div className="dd-comment-topic-empty">
                    <Loader2 size={12} style={{ animation: "sip-spin 0.9s linear infinite" }} /> 加载中…
                  </div>
                ) : topics.length === 0 ? (
                  <div className="dd-comment-topic-empty">暂无匹配话题</div>
                ) : (
                  topics.map((t) => (
                    <button
                      key={t.id}
                      type="button"
                      className={`dd-comment-topic-item ${selectedTopic?.id === t.id ? "is-selected" : ""}`}
                      onClick={() => {
                        setSelectedTopic(t);
                        close();
                      }}
                    >
                      <span className="dd-comment-topic-name"># {t.name}</span>
                      {t.intro ? <span className="dd-comment-topic-intro">{t.intro}</span> : null}
                    </button>
                  ))
                )}
              </div>
            </div>
          )}
        </Popover>

        <button
          type="button"
          data-testid={inFullscreen ? "comment-visibility-btn-fs" : "comment-visibility-btn"}
          className={`sip-btn sip-btn--ghost sip-btn--sm ${!isPublic ? "is-active" : ""}`}
          onClick={() => setIsPublic((v) => !v)}
          title={isPublic ? "当前公开，点击切换为仅自己可见" : "当前私密，点击切换为公开"}
        >
          {isPublic ? "公开" : (
            <>
              <Lock size={12} /> 私密
            </>
          )}
        </button>
      </div>

      <div className="dd-comment-composer-submit">
        <span className="dd-comment-counter" data-testid="comment-char-count">
          {draft.length}/{MAX_COMMENT_LENGTH}
        </span>
        <button
          type="button"
          data-testid={inFullscreen ? "comment-publish-btn-fs" : "comment-publish-btn"}
          className="sip-btn sip-btn--primary sip-btn--sm"
          disabled={!canSubmitDraft}
          onClick={requestPublish}
        >
          {publishing ? "发布中…" : "发布"}
        </button>
      </div>
    </div>
  );

  const renderReplyItem = (r: CommentReply, nested = false) => (
    <div key={r.id} className={`dd-comment-subreply ${nested ? "is-nested" : ""}`}>
      <CommentAvatar src={r.avatar} name={r.author} size={22} />
      <div className="dd-comment-subreply-body">
        <div className="dd-comment-subreply-head">
          <span className="dd-comment-subreply-author">{r.author}</span>
          {r.replyTo ? <span className="dd-comment-subreply-to">回复 {r.replyTo}</span> : null}
          <span className="dd-comment-date">{formatCommentDate(r.createTime)}</span>
        </div>
        <div className="dd-comment-subreply-text">{r.content}</div>
        {Array.isArray(r.replies) && r.replies.length > 0 ? (
          <div className="dd-comment-subreply-children">
            {r.replies.map((child) => renderReplyItem(child, true))}
          </div>
        ) : null}
      </div>
    </div>
  );

  const renderCommentCard = (c: Comment, sectionPrefix: "mine" | "list") => {
    const showFollow = !c.isMine && Boolean(c.authorUid) && (c.follow === 0 || c.follow === 2);
    const thread = replyThreads[c.id];
    const replyCount = c.replyCount ?? 0;

    return (
      <article
        key={`${sectionPrefix}-${c.id}`}
        className="dd-comment-card"
        data-testid={`comment-card-${sectionPrefix}-${c.id}`}
      >
        <div className="dd-comment-head">
          <div className="dd-comment-author-row">
            <CommentAvatar src={c.avatar} name={c.author} size={28} testId={`comment-avatar-${c.id}`} />
            <div className="dd-comment-author-meta">
              <div className="dd-comment-author-line">
                <span className="dd-comment-author">{c.author}</span>
                {c.isMine ? (
                  <span className="dd-comment-tag" data-testid={`comment-mine-tag-${c.id}`}>
                    我
                  </span>
                ) : null}
                {c.isPrivate ? (
                  <span className="dd-comment-tag" data-testid={`comment-private-tag-${c.id}`}>
                    <Lock size={10} /> 私密
                  </span>
                ) : null}
              </div>
              <div className="dd-comment-subline">
                <span className="dd-comment-date">{formatCommentDate(c.createTime)}</span>
                {c.authorTag ? <span className="dd-comment-vinfo">{c.authorTag}</span> : null}
              </div>
            </div>
          </div>

          <div className="dd-comment-head-right">
            {c.isElite ? (
              <span className="dd-comment-elite" data-testid={`comment-elite-${c.id}`}>
                精选
              </span>
            ) : null}
            {showFollow ? (
              <button
                type="button"
                data-testid={`comment-follow-btn-${c.id}`}
                className="sip-btn sip-btn--ghost sip-btn--sm"
                onClick={() => void handleFollow(c)}
              >
                <UserPlus size={12} /> 关注
              </button>
            ) : null}
            <Popover
              align="end"
              side="bottom"
              width={136}
              trigger={
                <button
                  type="button"
                  data-testid={`comment-more-btn-${c.id}`}
                  className="sip-btn sip-btn--ghost sip-btn--icon sip-btn--sm"
                  aria-label="更多操作"
                  title="更多操作"
                >
                  <MoreVertical size={13} />
                </button>
              }
            >
              {(close) => (
                <div className="dd-comment-menu" data-testid={`comment-more-menu-${c.id}`}>
                  <button
                    type="button"
                    className="dd-comment-menu-item"
                    onClick={() => {
                      close();
                      void handleCopyContent(c.content);
                    }}
                  >
                    <Copy size={12} /> 复制文本
                  </button>
                  {c.isMine ? (
                    <button
                      type="button"
                      data-testid={`comment-delete-action-${c.id}`}
                      className="dd-comment-menu-item is-danger"
                      onClick={() => {
                        close();
                        setDeleteTarget(c);
                      }}
                    >
                      <Trash2 size={12} /> 删除
                    </button>
                  ) : (
                    <button
                      type="button"
                      data-testid={`comment-report-action-${c.id}`}
                      className="dd-comment-menu-item"
                      onClick={() => {
                        close();
                        void openReportDialog(c);
                      }}
                    >
                      <Flag size={12} /> 举报
                    </button>
                  )}
                </div>
              )}
            </Popover>
          </div>
        </div>

        {c.topic?.name ? (
          <div className="dd-comment-topic-inline"># {c.topic.name}</div>
        ) : null}

        <CommentBody text={c.content} testId={`comment-body-${c.id}`} />

        {Array.isArray(c.images) && c.images.length > 0 ? (
          <div
            className={`dd-comment-images dd-comment-images--n${Math.min(c.images.length, 3)}`}
            data-testid={`comment-images-${c.id}`}
          >
            {c.images.map((img, idx) => (
              <button
                key={`${c.id}-img-${idx}`}
                type="button"
                className="dd-comment-image-btn"
                data-testid={`comment-image-${c.id}-${idx}`}
                onClick={() => setLightbox({ images: c.images!, index: idx })}
                title="点击放大查看"
              >
                <img src={imgUrl(img.url)} alt={`留言配图 ${idx + 1}`} loading="lazy" />
              </button>
            ))}
          </div>
        ) : null}

        {c.reply ? (
          <div className="dd-comment-reply" data-testid={`comment-author-reply-${c.id}`}>
            <strong style={{ color: "var(--ink)" }}>{c.replyAuthor || "作者"}回复：</strong>
            {c.reply}
          </div>
        ) : null}

        {replyCount > 0 ? (
          <div className="dd-comment-replies-block">
            <button
              type="button"
              className="dd-comment-replies-toggle"
              data-testid={`comment-replies-toggle-${c.id}`}
              onClick={() => toggleReplies(c.id)}
            >
              {thread?.open ? (
                <>
                  收起回复 <ChevronUp size={12} />
                </>
              ) : (
                <>
                  查看 {replyCount} 条回复 <ChevronDown size={12} />
                </>
              )}
            </button>
            {thread?.open ? (
              <div className="dd-comment-replies-list" data-testid={`comment-replies-list-${c.id}`}>
                {thread.loading && thread.list.length === 0 ? (
                  <div className="dd-comment-topic-empty">
                    <Loader2 size={12} style={{ animation: "sip-spin 0.9s linear infinite" }} /> 加载回复中…
                  </div>
                ) : thread.list.length === 0 ? (
                  <div className="dd-comment-topic-empty">暂无回复</div>
                ) : (
                  <>
                    {thread.list.map((r) => renderReplyItem(r))}
                    {thread.hasMore ? (
                      <button
                        type="button"
                        className="dd-comment-replies-more"
                        disabled={thread.loading}
                        onClick={() => void loadReplies(c.id, thread.cursor, true)}
                      >
                        {thread.loading ? "加载中…" : "加载更多回复"}
                      </button>
                    ) : null}
                  </>
                )}
              </div>
            ) : null}
          </div>
        ) : null}

        <div className="dd-comment-foot">
          <button
            type="button"
            data-testid={`comment-like-btn-${c.id}`}
            className={`sip-btn sip-btn--ghost sip-btn--sm dd-comment-like-btn ${c.isLiked ? "is-liked" : ""}`}
            aria-pressed={Boolean(c.isLiked)}
            onClick={() => void handleToggleLike(c)}
          >
            <Heart size={12} fill={c.isLiked ? "currentColor" : "none"} />
            <span data-testid={`comment-like-count-${c.id}`}>{c.likes > 0 ? c.likes : "赞"}</span>
          </button>

          <div className="dd-comment-foot-actions">
            <button
              type="button"
              className="sip-btn sip-btn--ghost sip-btn--sm"
              onClick={() => onSaveQuote(c)}
            >
              <BookmarkPlus size={12} /> 收金句
            </button>
            <button
              type="button"
              className="sip-btn sip-btn--ghost sip-btn--sm"
              onClick={() => onOpenPoster(c)}
            >
              海报
            </button>
          </div>
        </div>
      </article>
    );
  };

  return (
    <div className="dd-comments-root" data-testid="lesson-comments-section">
      {/* ── 我的留言区 ── */}
      <section className="dd-section-card" data-testid="my-comments-section">
        <div className="dd-section-head">
          <span className="dd-section-title">
            <MessageSquare size={13} /> 我的留言
          </span>
          {canPost ? (
            <button
              type="button"
              data-testid="comment-fullscreen-btn"
              className="sip-btn sip-btn--ghost sip-btn--icon sip-btn--sm"
              title="全屏编辑"
              aria-label="全屏编辑"
              onClick={() => setFullscreenOpen(true)}
            >
              <Maximize2 size={12} />
            </button>
          ) : null}
        </div>

        {canPost ? (
          <div className="dd-comment-composer" data-testid="comment-composer">
            <div className="dd-comment-me-row">
              <CommentAvatar src={user?.avatar} name={myDisplayName} size={28} testId="comment-me-avatar" />
              <span className="dd-comment-author">{myDisplayName}</span>
            </div>

            {selectedTopic ? (
              <div className="dd-comment-selected-topic" data-testid="comment-selected-topic">
                <span># {selectedTopic.name}</span>
                <button
                  type="button"
                  aria-label="移除话题"
                  onClick={() => setSelectedTopic(null)}
                >
                  <X size={11} />
                </button>
              </div>
            ) : null}

            <textarea
              className="dd-comment-textarea"
              data-testid="comment-textarea"
              placeholder="写留言，与作者互动"
              rows={3}
              maxLength={MAX_COMMENT_LENGTH}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
                  e.preventDefault();
                  requestPublish();
                }
              }}
            />

            {renderComposerControls(false)}
          </div>
        ) : (
          <div className="dd-comment-post-hint" data-testid="comment-post-hint">
            {postHint || (kind === "odob" ? "仅已购或听书会员可发表评论" : "仅已购课程可发表评论")}
          </div>
        )}

        {myComments.length > 0 ? (
          <div className="dd-comment-mine-list" data-testid="my-comments-list">
            <div className="dd-comment-mine-caption">我在本讲的留言（{myComments.length}）</div>
            {myComments.map((c) => renderCommentCard(c, "mine"))}
          </div>
        ) : null}
      </section>

      {/* ── 用户留言区 ── */}
      <section className="dd-section-card" data-testid="user-comments-section">
        <div className="dd-comments-toolbar">
          <div className="dd-comments-tabs" role="tablist" aria-label="留言分类">
            <button
              type="button"
              role="tab"
              aria-selected={tab === "elite"}
              data-testid="comments-tab-elite"
              className={`dd-comments-tab ${tab === "elite" ? "is-active" : ""}`}
              onClick={() => handleSwitchTab("elite")}
            >
              精选{typeof tabTotals.elite === "number" ? ` (${tabTotals.elite})` : ""}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === "all"}
              data-testid="comments-tab-all"
              className={`dd-comments-tab ${tab === "all" ? "is-active" : ""}`}
              onClick={() => handleSwitchTab("all")}
            >
              全部{typeof tabTotals.all === "number" ? ` (${tabTotals.all})` : ""}
            </button>
          </div>

          <div className="dd-comments-toolbar-right">
            <Popover
              open={filterOpen}
              onOpenChange={setFilterOpen}
              align="end"
              side="bottom"
              width={184}
              trigger={
                <button
                  type="button"
                  data-testid="comments-filter-btn"
                  className={`sip-btn sip-btn--ghost sip-btn--sm ${hasActiveFilter ? "is-active" : ""}`}
                >
                  <SlidersHorizontal size={12} /> 筛选
                  {hasActiveFilter ? <span className="dd-comment-filter-dot" aria-hidden="true" /> : null}
                </button>
              }
            >
              <div className="dd-comment-filter-pop" data-testid="comments-filter-popover">
                <div className="dd-comment-filter-group">排序方式</div>
                <button
                  type="button"
                  data-testid="comments-sort-like"
                  className={`dd-comment-menu-item dd-comment-menu-item--split ${sort === "like" ? "is-selected" : ""}`}
                  onClick={() => handleSwitchSort("like")}
                >
                  <span>综合排序</span>
                  {sort === "like" ? <Check size={12} /> : null}
                </button>
                <button
                  type="button"
                  data-testid="comments-sort-create"
                  className={`dd-comment-menu-item dd-comment-menu-item--split ${sort === "create" ? "is-selected" : ""}`}
                  onClick={() => handleSwitchSort("create")}
                >
                  <span>最新发布</span>
                  {sort === "create" ? <Check size={12} /> : null}
                </button>
                <div className="dd-comment-filter-divider" />
                <label className="dd-comment-filter-check" data-testid="comments-only-replied-toggle">
                  <input
                    type="checkbox"
                    checked={onlyReplied}
                    onChange={handleToggleOnlyReplied}
                  />
                  <span>只看作者回复</span>
                </label>
              </div>
            </Popover>

            <button
              type="button"
              data-testid="comments-refresh-btn"
              className="sip-btn sip-btn--ghost sip-btn--icon sip-btn--sm"
              title="刷新留言"
              disabled={loading}
              onClick={handleRefresh}
            >
              <RefreshCw
                size={12}
                style={loading ? { animation: "sip-spin 0.9s linear infinite" } : undefined}
              />
            </button>
          </div>
        </div>

        {comments.length > 0 && (
          <DiscussionSummary
            key={JSON.stringify([enid, tab, sort, onlyReplied])}
            comments={comments}
            title={lessonTitle}
            onSaveSummary={onSaveSummary}
          />
        )}
        {loading && comments.length === 0 ? (
          <div style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 12, color: "var(--muted)" }}>
            <Loader2 size={14} style={{ animation: "sip-spin 0.9s linear infinite" }} /> 正在拉取留言…
          </div>
        ) : comments.length === 0 ? (
          <div style={{ fontSize: 12.5, color: "var(--muted)" }} data-testid="comments-empty">
            {onlyReplied ? "暂无作者回复的留言。" : tab === "elite" ? "暂无精选留言。" : "暂无留言。"}
          </div>
        ) : (
          <div className="dd-comments-list">
            {comments.map((c) => renderCommentCard(c, "list"))}
            {hasMore ? (
              <button
                type="button"
                data-testid="comments-load-more"
                className="sip-btn sip-btn--secondary"
                disabled={loading}
                onClick={() => void fetchComments({ tab, sort, onlyReplied, page: page + 1, append: true })}
              >
                {loading ? "加载中…" : "加载更多留言"}
              </button>
            ) : null}
          </div>
        )}
      </section>

      {/* ── 全屏编辑对话框 ── */}
      <Dialog
        open={fullscreenOpen}
        onClose={() => setFullscreenOpen(false)}
        title="写留言"
        subtitle={`${productTitle} · ${lessonTitle}`}
        width={640}
        busy={publishing}
      >
        <div className="dd-comment-composer">
          {selectedTopic ? (
            <div className="dd-comment-selected-topic">
              <span># {selectedTopic.name}</span>
              <button type="button" aria-label="移除话题" onClick={() => setSelectedTopic(null)}>
                <X size={11} />
              </button>
            </div>
          ) : null}
          <textarea
            className="dd-comment-textarea dd-comment-textarea--fs"
            data-testid="comment-textarea-fs"
            placeholder="写留言，与作者互动"
            rows={10}
            maxLength={MAX_COMMENT_LENGTH}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => {
              if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
                e.preventDefault();
                requestPublish();
              }
            }}
          />
          {renderComposerControls(true)}
        </div>
      </Dialog>

      {/* ── 发表确认对话框 ── */}
      <Dialog
        open={publishConfirmOpen}
        onClose={() => !publishing && setPublishConfirmOpen(false)}
        title="确认发表留言"
        width={420}
        busy={publishing}
        footer={
          <>
            <button
              type="button"
              data-testid="publish-cancel-btn"
              className="sip-btn sip-btn--secondary"
              disabled={publishing}
              onClick={() => setPublishConfirmOpen(false)}
            >
              取消
            </button>
            <button
              type="button"
              data-testid="publish-confirm-btn"
              className="sip-btn sip-btn--primary"
              disabled={publishing}
              onClick={() => void confirmPublish()}
            >
              {publishing ? "发送中…" : "确定发送"}
            </button>
          </>
        }
      >
        <div className="dd-comment-confirm-text" data-testid="publish-confirm-text">
          {isPublic
            ? `将以 ${myDisplayName} 的身份公开发表到得到，确定发送？`
            : `将以 ${myDisplayName} 的身份私密发表到得到（仅自己可见），确定发送？`}
        </div>
      </Dialog>

      {/* ── 删除确认对话框 ── */}
      <Dialog
        open={Boolean(deleteTarget)}
        onClose={() => !deleting && setDeleteTarget(null)}
        title="确认删除留言"
        width={400}
        busy={deleting}
        footer={
          <>
            <button
              type="button"
              data-testid="delete-cancel-btn"
              className="sip-btn sip-btn--secondary"
              disabled={deleting}
              onClick={() => setDeleteTarget(null)}
            >
              取消
            </button>
            <button
              type="button"
              data-testid="delete-confirm-btn"
              className="sip-btn sip-btn--danger"
              disabled={deleting}
              onClick={() => void confirmDelete()}
            >
              {deleting ? "删除中…" : "确认删除"}
            </button>
          </>
        }
      >
        <div className="dd-comment-confirm-text" data-testid="delete-confirm-text">
          删除后将同步从得到移除且无法恢复，确定删除这条留言吗？
        </div>
      </Dialog>

      {/* ── 举报对话框 ── */}
      <Dialog
        open={Boolean(reportTarget)}
        onClose={() => !reporting && setReportTarget(null)}
        title="举报留言"
        subtitle={reportTarget ? `举报 ${reportTarget.author} 的留言` : undefined}
        width={440}
        busy={reporting}
        footer={
          <>
            <button
              type="button"
              data-testid="report-cancel-btn"
              className="sip-btn sip-btn--secondary"
              disabled={reporting}
              onClick={() => setReportTarget(null)}
            >
              取消
            </button>
            <button
              type="button"
              data-testid="report-confirm-btn"
              className="sip-btn sip-btn--primary"
              disabled={
                reporting ||
                !selectedReasonObj ||
                (selectedReasonObj.isOther && !reportOtherText.trim())
              }
              onClick={() => void confirmReport()}
            >
              {reporting ? "提交中…" : "确认举报"}
            </button>
          </>
        }
      >
        {reportReasonsLoading ? (
          <div style={{ display: "flex", alignItems: "center", gap: 6, fontSize: 13, color: "var(--muted)" }}>
            <Loader2 size={14} style={{ animation: "sip-spin 0.9s linear infinite" }} /> 加载举报原因…
          </div>
        ) : (
          <div className="dd-comment-report-list" data-testid="report-reasons-list">
            {reportReasons.map((r) => {
              const val = String(r.type);
              return (
                <label key={val} className="dd-comment-report-option">
                  <input
                    type="radio"
                    name="comment-report-reason"
                    value={val}
                    checked={selectedReasonType === val}
                    onChange={() => setSelectedReasonType(val)}
                  />
                  <span>{r.info}</span>
                </label>
              );
            })}
            {selectedReasonObj?.isOther ? (
              <textarea
                className="dd-comment-textarea"
                data-testid="report-other-input"
                placeholder="请补充说明举报原因…"
                rows={3}
                maxLength={300}
                value={reportOtherText}
                onChange={(e) => setReportOtherText(e.target.value)}
              />
            ) : null}
          </div>
        )}
      </Dialog>

      {/* ── 图片放大预览灯箱 ── */}
      {lightbox ? (
        <div
          className="dd-comment-lightbox"
          data-testid="comment-image-lightbox"
          role="dialog"
          aria-modal="true"
          onClick={() => setLightbox(null)}
        >
          <div className="dd-lightbox-actions" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              data-testid="comment-lightbox-copy-btn"
              className="dd-lightbox-action-btn"
              onClick={(e) => {
                e.stopPropagation();
                const url = imgUrl(lightbox.images[lightbox.index]?.url);
                void copyImageToClipboard(url)
                  .then(() => toast("已复制图片到剪贴板", "success"))
                  .catch((err: unknown) => toast((err as Error)?.message || "复制图片失败", "error"));
              }}
            >
              <Copy size={13} />
              <span>复制图片</span>
            </button>
            <button
              type="button"
              data-testid="comment-lightbox-save-btn"
              className="dd-lightbox-action-btn"
              onClick={(e) => {
                e.stopPropagation();
                const url = imgUrl(lightbox.images[lightbox.index]?.url);
                void saveImageToDisk(url, `留言配图_${lightbox.index + 1}`)
                  .then((saved) => {
                    if (saved) toast("图片已保存", "success");
                  })
                  .catch((err: unknown) => toast((err as Error)?.message || "保存图片失败", "error"));
              }}
            >
              <Download size={13} />
              <span>保存图片</span>
            </button>
            <button
              type="button"
              className="dd-comment-lightbox-close"
              aria-label="关闭预览"
              onClick={(e) => {
                e.stopPropagation();
                setLightbox(null);
              }}
            >
              <X size={18} />
            </button>
          </div>
          {lightbox.images.length > 1 ? (
            <button
              type="button"
              className="dd-comment-lightbox-nav is-prev"
              aria-label="上一张"
              onClick={(e) => {
                e.stopPropagation();
                setLightbox((prev) =>
                  prev
                    ? { ...prev, index: (prev.index - 1 + prev.images.length) % prev.images.length }
                    : null,
                );
              }}
            >
              <ChevronLeft size={20} />
            </button>
          ) : null}
          <img
            src={imgUrl(lightbox.images[lightbox.index]?.url)}
            alt={`配图预览 ${lightbox.index + 1}`}
            className="dd-comment-lightbox-img"
            onClick={(e) => e.stopPropagation()}
          />
          {lightbox.images.length > 1 ? (
            <button
              type="button"
              className="dd-comment-lightbox-nav is-next"
              aria-label="下一张"
              onClick={(e) => {
                e.stopPropagation();
                setLightbox((prev) =>
                  prev ? { ...prev, index: (prev.index + 1) % prev.images.length } : null,
                );
              }}
            >
              <ChevronRight size={20} />
            </button>
          ) : null}
          {lightbox.images.length > 1 ? (
            <div className="dd-comment-lightbox-index">
              {lightbox.index + 1} / {lightbox.images.length}
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

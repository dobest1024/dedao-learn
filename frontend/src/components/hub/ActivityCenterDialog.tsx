import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowUpRight,
  Download,
  ExternalLink,
  FileText,
  Film,
  Image as ImageIcon,
  Layers,
  ListChecks,
  RefreshCw,
  Settings as SettingsIcon,
  Trash2,
} from "lucide-react";
import { apiUrl, imgUrl } from "../../api/client";
import {
  sipApi,
  type ActivityArtifact,
  type ActivityClearResp,
  type ActivityDeleteResp,
  type ActivitySnapshot,
  type ActivityTask,
} from "../../api/sipApi";
import { useAppStore } from "../../stores/app";
import { classifyAiError } from "../../utils/aiErrorAction";
import { Button, Dialog } from "../common";
import "./activity.css";

export type ActivityCenterTab = "artifacts" | "tasks";
export type ArtifactFilterKind = "all" | "video" | "image" | "pdf_export";

export interface ActivityJumpTarget {
  targetKey?: string;
  productEnid?: string;
  lessonKind?: string;
  lessonEnid?: string;
  title?: string;
}

export interface ActivityCenterDialogProps {
  open: boolean;
  onClose: () => void;
  initialTab?: ActivityCenterTab;
  /** 点击「跳回原讲」时由宿主处理路由跳转 */
  onJumpTarget?: (target: ActivityJumpTarget) => void;
  /** 可注入数据接口，默认使用 sipApi */
  loadActivity?: () => Promise<ActivitySnapshot>;
  deleteTask?: (id: string) => Promise<ActivityDeleteResp>;
  clearTasks?: () => Promise<ActivityClearResp>;
  /** 存在运行中任务时的轮询间隔（毫秒），默认 3000；设为 0 关闭轮询 */
  pollMs?: number;
}

function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return "";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function formatDuration(sec?: number): string {
  if (!sec || sec <= 0) return "";
  const s = Math.round(sec);
  const m = Math.floor(s / 60);
  const r = s % 60;
  return `${m}:${r < 10 ? "0" : ""}${r}`;
}

function formatTimeLabel(unixSec?: number): string {
  if (!unixSec) return "";
  const ms = unixSec > 1e12 ? unixSec : unixSec * 1000;
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => (n < 10 ? `0${n}` : `${n}`);
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function statusMeta(status: string): { label: string; className: string } {
  switch (status) {
    case "running":
      return { label: "进行中", className: "is-running" };
    case "queued":
      return { label: "排队中", className: "is-running" };
    case "done":
      return { label: "已完成", className: "is-done" };
    case "paused":
      return { label: "已暂停", className: "" };
    case "error":
      return { label: "失败", className: "is-error" };
    case "cancelled":
      return { label: "已取消", className: "" };
    default:
      return { label: status || "未知", className: "" };
  }
}

function hasJumpInfo(item: ActivityJumpTarget): boolean {
  return Boolean(item.targetKey || item.lessonEnid || item.productEnid);
}

function triggerAssetDownload(artifact: ActivityArtifact) {
  const href = apiUrl(artifact.url);
  if (!href) return;
  const a = document.createElement("a");
  a.href = href;
  const ext =
    artifact.kind === "pdf_export"
      ? "pdf"
      : artifact.kind === "video"
        ? "mp4"
        : artifact.url.startsWith("data:image/svg")
          ? "svg"
          : "png";
  const safeName = (artifact.title || artifact.id)
    .replace(/[\\/:*?"<>|\u0000-\u001f]+/g, "-")
    .slice(0, 48);
  a.download = `${safeName || artifact.id}.${ext}`;
  a.rel = "noopener";
  document.body.appendChild(a);
  a.click();
  a.remove();
}

function taskDefaultSection(kind: string): "ai" | "image" | "video" | "embedding" {
  if (kind.includes("image")) return "image";
  if (kind.includes("video")) return "video";
  if (kind.includes("embed")) return "embedding";
  return "ai";
}

function artifactKindLabel(kind: string): string {
  if (kind === "video") return "讲解视频";
  if (kind === "pdf_export") return "A4 学习资料 PDF";
  return "视觉图解";
}

function taskKindLabel(kind: string): string {
  if (kind === "pdf_export") return "A4 学习资料 PDF";
  return kind;
}

/**
 * 全局「活动与作品中心」弹窗：
 * - Tab 1「生成产出」：集中展示 AI 视频/视觉图解，支持类型筛选、另存下载与跳回原讲
 * - Tab 2「后台任务」：展示实时任务进度与持久化任务日志，支持单条忽略/删除与安全清空已完成日志
 */
export function ActivityCenterDialog({
  open,
  onClose,
  initialTab = "artifacts",
  onJumpTarget,
  loadActivity,
  deleteTask,
  clearTasks,
  pollMs = 3000,
}: ActivityCenterDialogProps) {
  const toast = useAppStore((s) => s.toast);
  const navigate = useAppStore((s) => s.navigate);

  const fns = useRef({ loadActivity, deleteTask, clearTasks });
  fns.current = { loadActivity, deleteTask, clearTasks };

  const [tab, setTab] = useState<ActivityCenterTab>(initialTab);
  const [filterKind, setFilterKind] = useState<ArtifactFilterKind>("all");
  const [data, setData] = useState<ActivitySnapshot>({ artifacts: [], tasks: [] });
  const [loading, setLoading] = useState(false);
  const [clearing, setClearing] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  useEffect(() => {
    if (open) setTab(initialTab);
  }, [open, initialTab]);

  const refresh = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const snap = await (fns.current.loadActivity ?? sipApi.getActivity)();
      setData({
        artifacts: Array.isArray(snap?.artifacts) ? snap.artifacts : [],
        tasks: Array.isArray(snap?.tasks) ? snap.tasks : [],
      });
    } catch (e) {
      if (!silent) toast((e as Error).message || "读取活动中心数据失败", "error");
    } finally {
      if (!silent) setLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    if (!open) return;
    void refresh(false);
  }, [open, refresh]);

  const hasActiveTasks = useMemo(
    () => data.tasks.some((t) => t.status === "running" || t.status === "queued"),
    [data.tasks],
  );

  useEffect(() => {
    if (!open || !hasActiveTasks || pollMs <= 0) return;
    const timer = window.setInterval(() => {
      void refresh(true);
    }, pollMs);
    return () => window.clearInterval(timer);
  }, [open, hasActiveTasks, pollMs, refresh]);

  const artifactCounts = useMemo(() => {
    let video = 0;
    let image = 0;
    let pdf = 0;
    for (const a of data.artifacts) {
      if (a.kind === "video") video += 1;
      else if (a.kind === "pdf_export") pdf += 1;
      else if (a.kind === "image") image += 1;
    }
    return { all: data.artifacts.length, video, image, pdf };
  }, [data.artifacts]);

  const filteredArtifacts = useMemo(() => {
    if (filterKind === "all") return data.artifacts;
    return data.artifacts.filter((a) => a.kind === filterKind);
  }, [data.artifacts, filterKind]);

  const clearableCount = useMemo(
    () =>
      data.tasks.filter(
        (t) => !t.live && (t.status === "done" || t.status === "error" || t.status === "cancelled"),
      ).length,
    [data.tasks],
  );

  const handleDeleteTask = async (task: ActivityTask) => {
    setDeletingId(task.id);
    try {
      await (fns.current.deleteTask ?? sipApi.deleteActivityTask)(task.id);
      setData((prev) => ({
        ...prev,
        tasks: prev.tasks.filter((t) => t.id !== task.id),
      }));
      toast("已移除该条任务日志", "info");
    } catch (e) {
      toast((e as Error).message || "删除任务失败", "error");
    } finally {
      setDeletingId(null);
    }
  };

  const handleClearCompleted = async () => {
    setClearing(true);
    try {
      const res = await (fns.current.clearTasks ?? sipApi.clearActivityTasks)();
      await refresh(true);
      toast(`已安全清空 ${res?.cleared ?? clearableCount} 条已完成任务日志（保留真实作品文件）`, "success");
    } catch (e) {
      toast((e as Error).message || "清空任务日志失败", "error");
    } finally {
      setClearing(false);
    }
  };

  const handleJump = (target: ActivityJumpTarget) => {
    if (!onJumpTarget) return;
    onJumpTarget(target);
    onClose();
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="活动与作品中心"
      subtitle="查看 AI 生成的讲解视频与图解，或追踪后台建库与同步任务"
      width={760}
      headerExtra={
        <Button
          size="sm"
          variant="ghost"
          loading={loading}
          icon={<RefreshCw size={12} />}
          onClick={() => void refresh(false)}
          data-testid="activity-refresh-btn"
        >
          刷新
        </Button>
      }
      footer={
        <>
          <span className="dd-act-foot-hint">
            {tab === "artifacts"
              ? `共 ${artifactCounts.all} 份本地产出 · 另存导出不影响原缓存`
              : "清空日志仅清理已完成/失败记录，不会删除已生成的 AI 视频与图解"}
          </span>
          <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
            {tab === "tasks" && (
              <Button
                size="sm"
                variant="secondary"
                loading={clearing}
                disabled={clearableCount === 0}
                icon={<Trash2 size={12} />}
                onClick={() => void handleClearCompleted()}
                data-testid="activity-clear-tasks-btn"
              >
                清空已完成日志{clearableCount > 0 ? ` (${clearableCount})` : ""}
              </Button>
            )}
            <Button size="sm" variant="primary" onClick={onClose}>
              关闭
            </Button>
          </div>
        </>
      }
    >
      <div className="dd-act-shell" data-testid="activity-center-dialog">
        <div className="dd-act-toolbar">
          <div className="dd-act-tabs" role="tablist">
            <button
              type="button"
              role="tab"
              aria-selected={tab === "artifacts"}
              className={`dd-act-tab ${tab === "artifacts" ? "is-active" : ""}`}
              onClick={() => setTab("artifacts")}
              data-testid="activity-tab-artifacts"
            >
              <Layers size={13} />
              <span>生成产出</span>
              <span className="dd-act-tab-count">{data.artifacts.length}</span>
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === "tasks"}
              className={`dd-act-tab ${tab === "tasks" ? "is-active" : ""}`}
              onClick={() => setTab("tasks")}
              data-testid="activity-tab-tasks"
            >
              <ListChecks size={13} />
              <span>后台任务</span>
              <span className="dd-act-tab-count">{data.tasks.length}</span>
            </button>
          </div>

          {tab === "artifacts" && (
            <div className="dd-act-filters" role="group" aria-label="作品类型筛选">
              <button
                type="button"
                className={`dd-act-filter-pill ${filterKind === "all" ? "is-active" : ""}`}
                onClick={() => setFilterKind("all")}
                data-testid="activity-filter-all"
              >
                全部 ({artifactCounts.all})
              </button>
              <button
                type="button"
                className={`dd-act-filter-pill ${filterKind === "video" ? "is-active" : ""}`}
                onClick={() => setFilterKind("video")}
                data-testid="activity-filter-video"
              >
                讲解视频 ({artifactCounts.video})
              </button>
              <button
                type="button"
                className={`dd-act-filter-pill ${filterKind === "image" ? "is-active" : ""}`}
                onClick={() => setFilterKind("image")}
                data-testid="activity-filter-image"
              >
                视觉图解 ({artifactCounts.image})
              </button>
              {artifactCounts.pdf > 0 && (
                <button
                  type="button"
                  className={`dd-act-filter-pill ${filterKind === "pdf_export" ? "is-active" : ""}`}
                  onClick={() => setFilterKind("pdf_export")}
                  data-testid="activity-filter-pdf"
                >
                  A4 PDF ({artifactCounts.pdf})
                </button>
              )}
            </div>
          )}
        </div>

        {tab === "artifacts" ? (
          filteredArtifacts.length === 0 ? (
            <div className="dd-act-empty" data-testid="activity-artifacts-empty">
              {filterKind === "all"
                ? "还没有生成作品。在任意单讲的 AI 伴读面板中生成视觉图解或讲解视频后，会自动汇总在这里。"
                : "当前筛选类型下暂无作品。"}
            </div>
          ) : (
            <div className="dd-act-grid" data-testid="activity-artifacts-grid">
              {filteredArtifacts.map((art) => {
                const previewSrc = art.thumbUrl
                  ? imgUrl(art.thumbUrl)
                  : art.kind === "image" && art.url
                    ? imgUrl(art.url)
                    : "";
                const dur = formatDuration(art.durationSec);
                const sizeText = formatBytes(art.sizeBytes);
                const timeText = formatTimeLabel(art.createdAt);
                const canJump = Boolean(onJumpTarget && hasJumpInfo(art));

                return (
                  <article
                    key={art.id}
                    className="dd-act-art-card"
                    data-testid={`activity-artifact-${art.id}`}
                  >
                    <div className="dd-act-thumb">
                      {previewSrc ? (
                        <img src={previewSrc} alt={art.title} loading="lazy" />
                      ) : (
                        <div className="dd-act-thumb-placeholder">
                          {art.kind === "video" ? (
                            <Film size={22} />
                          ) : art.kind === "pdf_export" ? (
                            <FileText size={22} />
                          ) : (
                            <ImageIcon size={22} />
                          )}
                          <span>{artifactKindLabel(art.kind)}</span>
                        </div>
                      )}
                      {dur && <span className="dd-act-thumb-badge">{dur}</span>}
                    </div>

                    <div className="dd-act-art-body">
                      <div className="dd-act-art-title" title={art.title}>
                        {art.title}
                      </div>
                      <div className="dd-act-art-meta">
                        <span>{artifactKindLabel(art.kind)}</span>
                        {art.aspectRatio && <span>· {art.aspectRatio}</span>}
                        {sizeText && <span>· {sizeText}</span>}
                        {timeText && <span>· {timeText}</span>}
                      </div>
                      <div className="dd-act-art-actions">
                        <Button
                          size="sm"
                          variant="secondary"
                          icon={<Download size={12} />}
                          disabled={!art.url}
                          onClick={() => triggerAssetDownload(art)}
                          data-testid={`activity-download-${art.id}`}
                        >
                          另存下载
                        </Button>
                        {canJump && (
                          <Button
                            size="sm"
                            variant="ghost"
                            icon={<ArrowUpRight size={12} />}
                            onClick={() => handleJump(art)}
                            data-testid={`activity-jump-${art.id}`}
                          >
                            跳回原讲
                          </Button>
                        )}
                      </div>
                    </div>
                  </article>
                );
              })}
            </div>
          )
        ) : data.tasks.length === 0 ? (
          <div className="dd-act-empty" data-testid="activity-tasks-empty">
            暂无后台任务记录。离线建库、向量索引、视频生成或云同步执行时会实时出现在这里。
          </div>
        ) : (
          <div className="dd-act-task-list" data-testid="activity-tasks-list">
            {data.tasks.map((task) => {
              const st = statusMeta(task.status);
              const pct =
                typeof task.progress === "number"
                  ? Math.max(0, Math.min(100, Math.round(task.progress)))
                  : undefined;
              const errMsg = task.errorMsg || task.error;
              const isAiTask =
                task.kind.includes("ai") ||
                task.kind.includes("video") ||
                task.kind.includes("image") ||
                task.kind.includes("embed");
              const errGuidance =
                task.status === "error" && errMsg && isAiTask
                  ? classifyAiError(errMsg, taskDefaultSection(task.kind))
                  : null;
              const assetHref = task.assetUrl ? apiUrl(task.assetUrl) : "";
              const isPdfTask = task.kind === "pdf_export";
              const canJump = Boolean(onJumpTarget && hasJumpInfo(task));
              const canDelete = !task.live;

              return (
                <div
                  key={task.id}
                  className="dd-act-task-row"
                  data-testid={`activity-task-${task.id}`}
                >
                  <div className="dd-act-task-head">
                    <div className="dd-act-task-left">
                      <span className={`dd-act-status-pill ${st.className}`}>
                        <span className="dd-act-status-dot" aria-hidden />
                        {st.label}
                      </span>
                      <span className="dd-act-task-title" title={task.title}>
                        {isPdfTask && !task.title.includes("PDF")
                          ? `A4 学习资料 PDF · ${task.title}`
                          : task.title}
                      </span>
                    </div>

                    <div className="dd-act-task-actions">
                      {assetHref && isPdfTask && (
                        <>
                          <a
                            href={assetHref}
                            target="_blank"
                            rel="noreferrer"
                            className="sip-btn sip-btn--ghost sip-btn--sm"
                            style={{ textDecoration: "none", display: "inline-flex", alignItems: "center", gap: 4 }}
                            data-testid={`activity-task-open-${task.id}`}
                          >
                            <ExternalLink size={12} />
                            打开
                          </a>
                          <a
                            href={assetHref}
                            download
                            className="sip-btn sip-btn--secondary sip-btn--sm"
                            style={{ textDecoration: "none", display: "inline-flex", alignItems: "center", gap: 4 }}
                            data-testid={`activity-task-download-${task.id}`}
                          >
                            <Download size={12} />
                            下载
                          </a>
                        </>
                      )}
                      {canJump && (
                        <Button
                          size="sm"
                          variant="ghost"
                          icon={<ArrowUpRight size={12} />}
                          onClick={() => handleJump(task)}
                          data-testid={`activity-task-jump-${task.id}`}
                        >
                          定位
                        </Button>
                      )}
                      {canDelete && (
                        <Button
                          size="sm"
                          variant="ghost"
                          loading={deletingId === task.id}
                          icon={<Trash2 size={12} />}
                          aria-label={`忽略或删除任务 ${task.title}`}
                          onClick={() => void handleDeleteTask(task)}
                          data-testid={`activity-task-delete-${task.id}`}
                        >
                          忽略
                        </Button>
                      )}
                    </div>
                  </div>

                  {pct !== undefined && (task.status === "running" || task.status === "queued") && (
                    <div className="dd-act-progress" aria-label={`进度 ${pct}%`}>
                      <div className="dd-act-progress-fill" style={{ width: `${pct}%` }} />
                    </div>
                  )}

                  <div className="dd-act-task-meta">
                    <span>
                      {task.summary || taskKindLabel(task.kind)}
                      {task.sizeBytes ? ` · ${formatBytes(task.sizeBytes)}` : ""}
                      {pct !== undefined && (task.status === "running" || task.status === "queued")
                        ? ` · ${pct}%`
                        : ""}
                    </span>
                    <span>{formatTimeLabel(task.updatedAt || task.createdAt)}</span>
                  </div>

                  {errMsg && (
                    <div
                      className="dd-act-task-error"
                      style={{
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "space-between",
                        flexWrap: "wrap",
                        gap: 8,
                      }}
                    >
                      <span>{errMsg}</span>
                      {errGuidance && (
                        <Button
                          size="sm"
                          variant="secondary"
                          icon={<SettingsIcon size={12} />}
                          onClick={() => {
                            onClose();
                            navigate({ view: "settings", tab: errGuidance.section });
                          }}
                          data-testid={`activity-task-cta-${task.id}`}
                        >
                          {errGuidance.ctaLabel}
                        </Button>
                      )}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </Dialog>
  );
}

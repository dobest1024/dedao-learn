import {
  Clapperboard,
  Crop,
  Download,
  Film,
  FolderOpen,
  Layers,
  Loader2,
  Maximize2,
  Palette,
  Play,
  RefreshCw,
  X,
} from "lucide-react";
import React, { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import {
  MOCK_VIDEO_BGMS,
  MOCK_VIDEO_STYLES,
  sipApi,
  type VideoBgmPreset,
  type VideoReuseMode,
  type VideoReuseReq,
  type VideoStylePreset,
} from "../../api/sipApi";
import { useAppStore } from "../../stores/app";
import { fileManagerName, revealFolderLabel } from "../../utils/platform";
import { Button } from "../common";
import {
  formatVideoDuration,
  strategyLabelOf,
  VIDEO_ASPECT_RATIOS,
  VIDEO_STAGES,
  type AiVideoJob,
  type VideoAspectRatio,
  type VideoJobStatus,
} from "./mediaGenTypes";
import "./mediaGen.css";

export interface AiVideoArtifactCardProps {
  job: AiVideoJob;
  onCancel?: (jobId: string) => void;
  onReveal?: (path: string) => Promise<void> | void;
  onRegenerate?: (job: AiVideoJob) => void;
  onReuse?: (req: VideoReuseReq) => Promise<void> | void;
  onRetry?: (job: AiVideoJob) => void;
  onDismiss?: (jobId: string) => void;
}

const STAGE_ORDER: VideoJobStatus[] = ["scripting", "voicing", "rendering", "encoding"];

function stageIndexOf(status: VideoJobStatus): number {
  if (status === "queued") return 0;
  if (status === "done") return STAGE_ORDER.length;
  const idx = STAGE_ORDER.indexOf(status);
  return idx >= 0 ? idx : 0;
}

function sanitizeFileName(name: string): string {
  return (
    (name || "explainer-video")
      .replace(/[\\/:*?"<>|\s]+/g, "-")
      .replace(/-+/g, "-")
      .replace(/^-|-$/g, "")
      .slice(0, 40) || "explainer-video"
  );
}

export function AiVideoArtifactCard({
  job,
  onCancel,
  onReveal,
  onRegenerate,
  onReuse,
  onRetry,
  onDismiss,
}: AiVideoArtifactCardProps) {
  const toast = useAppStore((s) => s.toast);
  const [viewMode, setViewMode] = useState<"video" | "stage">(
    job.videoUrl ? "video" : "stage",
  );
  const [lightboxOpen, setLightboxOpen] = useState(false);

  // 原声复用轻量微调栏状态（换风格 / 单镜重做 / 换画幅）
  const [reuseMode, setReuseMode] = useState<VideoReuseMode | null>(null);
  const [reuseSubmitting, setReuseSubmitting] = useState(false);
  const [styles, setStyles] = useState<VideoStylePreset[]>(MOCK_VIDEO_STYLES);
  const [bgms, setBgms] = useState<VideoBgmPreset[]>(MOCK_VIDEO_BGMS);
  const [restyleId, setRestyleId] = useState<string>(job.styleId || "paper_editorial");
  const [restylePrompt, setRestylePrompt] = useState<string>(job.customStylePrompt || "");
  const [restyleBgm, setRestyleBgm] = useState<string>(job.bgm || "none");
  const [reshootSceneIdx, setReshootSceneIdx] = useState<number>(0);
  const [reshootInstruction, setReshootInstruction] = useState<string>("");
  const [reframeRatio, setReframeRatio] = useState<VideoAspectRatio>(
    job.aspectRatio === "16:9" ? "9:16" : "16:9",
  );

  useEffect(() => {
    if (job.videoUrl) {
      setViewMode("video");
    } else if (job.previewHtmlUrl) {
      setViewMode("stage");
    }
  }, [job.videoUrl, job.previewHtmlUrl]);

  useEffect(() => {
    if (reuseMode !== "restyle") return;
    let alive = true;
    void sipApi
      .videoStyles()
      .then((res) => {
        if (!alive) return;
        if (Array.isArray(res?.styles) && res.styles.length > 0) setStyles(res.styles);
        if (Array.isArray(res?.bgms) && res.bgms.length > 0) setBgms(res.bgms);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [reuseMode]);

  useEffect(() => {
    if (!lightboxOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setLightboxOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [lightboxOpen]);

  // ── 1. 错误态 ──
  if (job.status === "error") {
    return (
      <div className="dd-art-error-card" data-testid={`ai-video-error-${job.id}`}>
        <span style={{ flex: 1, minWidth: 0 }}>
          视频生成失败：{job.error || "请检查 AI 模型配置或稍后重试"}
        </span>
        <div className="dd-art-action-group">
          {onRetry ? (
            <Button size="sm" variant="primary" onClick={() => onRetry(job)}>
              重试
            </Button>
          ) : null}
          {onDismiss ? (
            <Button size="sm" variant="secondary" onClick={() => onDismiss(job.id)}>
              关闭
            </Button>
          ) : null}
        </div>
      </div>
    );
  }

  // ── 2. 进行中：实时阶段进度条（创意分镜 → 语音合成 → 舞台渲染 → 硬件编码） ──
  if (job.status !== "done") {
    const pct = Math.max(4, Math.min(99, Math.round(job.progress || 0)));
    const curStageIdx = stageIndexOf(job.status);

    return (
      <div className="dd-art-progress-card" data-testid={`ai-video-progress-${job.id}`}>
        <div className="dd-mg-row-between">
          <div className="dd-art-title-wrap">
            <Loader2 size={13} className="spin" style={{ color: "var(--accent)", flexShrink: 0 }} />
            <span className="dd-art-title">
              {job.stageLabel || "正在后台制作讲解视频…"}
            </span>
          </div>
          <div className="dd-art-action-group">
            <span className="dd-art-tag">{pct}%</span>
            {onCancel ? (
              <button
                type="button"
                data-testid="ai-video-cancel-btn"
                className="dd-art-btn"
                onClick={() => onCancel(job.id)}
              >
                取消
              </button>
            ) : null}
          </div>
        </div>

        {/* 进度条 */}
        <div className="dd-art-progress-track">
          <div className="dd-art-progress-fill" style={{ width: `${pct}%` }} />
        </div>

        {/* 四阶段指示 */}
        <div className="dd-vg-stages" data-testid="ai-video-stages">
          {VIDEO_STAGES.map((st, idx) => {
            const cls =
              idx < curStageIdx
                ? "is-done"
                : idx === curStageIdx
                  ? "is-active"
                  : "";
            return (
              <div key={st.key} className={`dd-vg-stage-step ${cls}`}>
                {st.label}
              </div>
            );
          })}
        </div>

        <span className="dd-mg-sublabel" style={{ fontSize: 10.5 }}>
          后台独立制片中，可继续提问或切换课程，完成后自动回写本对话
        </span>
      </div>
    );
  }

  // ── 3. 完成态：内嵌 MP4 播放器 / 交互式 HTML 舞台切换 ──
  const canShowVideo = Boolean(job.videoUrl);
  const canShowStage = Boolean(job.previewHtmlUrl);
  const showingStage = viewMode === "stage" && canShowStage;

  const warningsList = [
    ...(Array.isArray(job.warnings) ? job.warnings : []),
    ...(job.warning && !(job.warnings || []).includes(job.warning) ? [job.warning] : []),
  ].filter(Boolean);

  const sceneOptions =
    Array.isArray(job.scenes) && job.scenes.length > 0
      ? job.scenes.map((sc, idx) => ({
          index: idx,
          label: `第 ${idx + 1} 镜${sc.title ? ` · ${sc.title}` : ""}`,
        }))
      : [0, 1, 2, 3, 4].map((idx) => ({
          index: idx,
          label: `第 ${idx + 1} 镜`,
        }));

  const submitReuse = async () => {
    if (!reuseMode || reuseSubmitting) return;
    let req: VideoReuseReq;
    if (reuseMode === "restyle") {
      req = {
        sourceJobId: job.id,
        mode: "restyle",
        styleId: restyleId,
        customStylePrompt: restylePrompt.trim() || undefined,
        bgm: restyleBgm || undefined,
      };
    } else if (reuseMode === "reshoot") {
      req = {
        sourceJobId: job.id,
        mode: "reshoot",
        sceneIndex: reshootSceneIdx,
        instruction: reshootInstruction.trim() || "强化这一镜的画面构图与关键视觉记忆点",
      };
    } else {
      req = {
        sourceJobId: job.id,
        mode: "reframe",
        aspectRatio: reframeRatio,
      };
    }

    setReuseSubmitting(true);
    try {
      if (onReuse) {
        await onReuse(req);
      } else {
        await sipApi.reuseVideo(req);
        toast("已提交视频微调任务", "success");
      }
      setReuseMode(null);
      setReshootInstruction("");
    } catch (e) {
      toast((e as Error).message || "提交视频微调失败", "error");
    } finally {
      setReuseSubmitting(false);
    }
  };

  const handleExport = async () => {
    const targetUrl = job.videoUrl || job.previewHtmlUrl;
    if (!targetUrl) return;
    const ext = job.videoUrl ? "mp4" : "html";
    const filename = `${sanitizeFileName(job.title || "讲解视频")}.${ext}`;
    try {
      const res = await fetch(targetUrl);
      const blob = await res.blob();
      const objUrl = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = objUrl;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      window.setTimeout(() => URL.revokeObjectURL(objUrl), 1000);
      toast(`已导出 ${filename}`, "success");
    } catch {
      const a = document.createElement("a");
      a.href = targetUrl;
      a.download = filename;
      a.target = "_blank";
      a.rel = "noreferrer";
      a.click();
    }
  };

  const handleReveal = async () => {
    if (!onReveal) return;
    const target = job.videoPath || job.videoUrl || "";
    if (!target) {
      toast("暂无可定位的本地文件路径", "info");
      return;
    }
    try {
      await onReveal(target);
    } catch (e) {
      toast((e as Error).message || `${revealFolderLabel()}失败`, "error");
    }
  };

  return (
    <div className="dd-art-card" data-testid={`ai-video-card-${job.id}`}>
      {/* 顶栏 */}
      <div className="dd-art-head">
        <div className="dd-art-title-wrap">
          <Clapperboard size={13} style={{ color: "var(--accent)", flexShrink: 0 }} />
          <span className="dd-art-title">{job.title || "AI 讲解视频"}</span>
        </div>
        <div className="dd-art-tags">
          {job.styleName ? <span className="dd-art-tag">{job.styleName}</span> : null}
          <span className="dd-art-tag">{job.aspectRatio}</span>
          <span className="dd-art-tag">{formatVideoDuration(job.durationSec)}</span>
        </div>
      </div>

      {/* 播放舞台 */}
      <div className="dd-art-video-stage" data-testid="ai-video-player-stage">
        {showingStage ? (
          <iframe
            title={`${job.title || "讲解视频"} 交互式 HTML 舞台`}
            src={job.previewHtmlUrl}
            sandbox="allow-scripts allow-same-origin"
            data-testid="ai-video-stage-iframe"
          />
        ) : canShowVideo ? (
          <video
            controls
            playsInline
            preload="metadata"
            src={job.videoUrl}
            poster={job.posterUrl || undefined}
            data-testid="ai-video-player"
          />
        ) : (
          <div
            style={{
              padding: "32px 16px",
              color: "var(--muted)",
              fontSize: 12,
              textAlign: "center",
            }}
          >
            暂无可播放的视频流
          </div>
        )}
      </div>

      {/* 底部元信息与操作 */}
      <div className="dd-art-footer">
        <div className="dd-mg-row-between">
          <span className="dd-mg-sublabel" style={{ fontSize: 11 }}>
            {[
              job.styleName || strategyLabelOf(job.strategyUsed),
              job.hasAudio === false ? "静音" : "配音",
              job.bilingual || job.bilingualSubtitles ? "双语字幕" : "单语字幕",
              job.fps ? `${job.fps}fps` : "",
            ]
              .filter(Boolean)
              .join(" · ")}
          </span>
        </div>

        {warningsList.length > 0 ? (
          <div className="dd-vg-warnings" data-testid="ai-video-warnings">
            {warningsList.map((w, idx) => (
              <div key={idx} className="dd-vg-warning-line">
                {w}
              </div>
            ))}
          </div>
        ) : null}

        <div className="dd-art-actions">
          <div className="dd-art-action-group">
            <button
              type="button"
              data-testid="ai-video-lightbox-btn"
              className="dd-art-btn"
              onClick={() => setLightboxOpen(true)}
            >
              <Maximize2 size={11} />
              <span>放大</span>
            </button>

            {canShowVideo && canShowStage ? (
              <button
                type="button"
                data-testid="ai-video-toggle-stage-btn"
                className="dd-art-btn"
                onClick={() => setViewMode((m) => (m === "video" ? "stage" : "video"))}
              >
                {showingStage ? <Play size={11} /> : <Layers size={11} />}
                <span>{showingStage ? "切换 MP4" : "交互舞台"}</span>
              </button>
            ) : null}

            <button
              type="button"
              data-testid="ai-video-export-btn"
              className="dd-art-btn"
              onClick={() => void handleExport()}
            >
              <Download size={11} />
              <span>导出</span>
            </button>

            {onReveal && (job.videoPath || job.videoUrl) ? (
              <button
                type="button"
                data-testid="ai-video-reveal-btn"
                className="dd-art-btn"
                onClick={() => void handleReveal()}
              >
                <FolderOpen size={11} />
                <span>{fileManagerName()}</span>
              </button>
            ) : null}
          </div>

          {onRegenerate ? (
            <button
              type="button"
              data-testid="ai-video-regenerate-btn"
              className="dd-art-btn"
              onClick={() => onRegenerate(job)}
            >
              <RefreshCw size={11} />
              <span>重新生成</span>
            </button>
          ) : null}
        </div>

        {/* 原声复用轻量微调栏：换风格 / 单镜重做 / 换画幅 */}
        <div className="dd-vg-reuse-bar" data-testid="ai-video-reuse-bar">
          <span className="dd-mg-sublabel" style={{ fontSize: 10.5 }}>
            原声复用微调
          </span>
          <div className="dd-art-action-group">
            <button
              type="button"
              data-testid="ai-video-reuse-restyle-btn"
              className={`dd-art-btn ${reuseMode === "restyle" ? "is-active" : ""}`}
              onClick={() => setReuseMode((m) => (m === "restyle" ? null : "restyle"))}
            >
              <Palette size={11} />
              <span>换风格</span>
            </button>
            <button
              type="button"
              data-testid="ai-video-reuse-reshoot-btn"
              className={`dd-art-btn ${reuseMode === "reshoot" ? "is-active" : ""}`}
              onClick={() => setReuseMode((m) => (m === "reshoot" ? null : "reshoot"))}
            >
              <Film size={11} />
              <span>单镜重做</span>
            </button>
            <button
              type="button"
              data-testid="ai-video-reuse-reframe-btn"
              className={`dd-art-btn ${reuseMode === "reframe" ? "is-active" : ""}`}
              onClick={() => setReuseMode((m) => (m === "reframe" ? null : "reframe"))}
            >
              <Crop size={11} />
              <span>换画幅</span>
            </button>
          </div>
        </div>

        {reuseMode ? (
          <div className="dd-vg-reuse-panel" data-testid={`ai-video-reuse-panel-${reuseMode}`}>
            {reuseMode === "restyle" ? (
              <>
                <div className="dd-vg-style-grid">
                  {styles.map((st) => (
                    <button
                      key={st.id}
                      type="button"
                      data-testid={`reuse-style-${st.id}`}
                      className={`dd-mg-chip dd-mg-chip--sm ${restyleId === st.id ? "is-active" : ""}`}
                      onClick={() => {
                        setRestyleId(st.id);
                        if (!restylePrompt.trim() && (st.prompt || st.defaultPrompt)) {
                          setRestylePrompt(st.prompt || st.defaultPrompt || "");
                        }
                      }}
                    >
                      {st.name || st.label}
                    </button>
                  ))}
                </div>
                <input
                  type="text"
                  data-testid="reuse-style-prompt-input"
                  className="sip-input"
                  style={{ height: 26, fontSize: 11.5 }}
                  value={restylePrompt}
                  onChange={(e) => setRestylePrompt(e.target.value)}
                  placeholder="可选：微调风格提示词（保留原配音与时间轴）"
                />
                <div className="dd-mg-row" style={{ gap: 4 }}>
                  {bgms.map((b) => (
                    <button
                      key={b.id}
                      type="button"
                      className={`dd-mg-chip dd-mg-chip--sm ${restyleBgm === b.id ? "is-active" : ""}`}
                      onClick={() => setRestyleBgm(b.id)}
                    >
                      {b.name || b.label}
                    </button>
                  ))}
                </div>
              </>
            ) : reuseMode === "reshoot" ? (
              <>
                <div className="dd-mg-row" style={{ gap: 4 }}>
                  {sceneOptions.map((sc) => (
                    <button
                      key={sc.index}
                      type="button"
                      data-testid={`reuse-scene-${sc.index}`}
                      className={`dd-mg-chip dd-mg-chip--sm ${reshootSceneIdx === sc.index ? "is-active" : ""}`}
                      onClick={() => setReshootSceneIdx(sc.index)}
                    >
                      {sc.label}
                    </button>
                  ))}
                </div>
                <input
                  type="text"
                  data-testid="reuse-reshoot-instruction-input"
                  className="sip-input"
                  style={{ height: 26, fontSize: 11.5 }}
                  value={reshootInstruction}
                  onChange={(e) => setReshootInstruction(e.target.value)}
                  placeholder="输入重做要求（例如：突出对比箭头、加大数字重点）"
                />
              </>
            ) : (
              <div className="dd-mg-row" style={{ gap: 5 }}>
                {VIDEO_ASPECT_RATIOS.map((r) => (
                  <button
                    key={r.id}
                    type="button"
                    data-testid={`reuse-ratio-${r.id}`}
                    className={`dd-mg-chip dd-mg-chip--sm ${reframeRatio === r.id ? "is-active" : ""}`}
                    onClick={() => setReframeRatio(r.id)}
                  >
                    {r.label}
                  </button>
                ))}
              </div>
            )}

            <div className="dd-mg-row-between">
              <span className="dd-mg-sublabel" style={{ fontSize: 10.5 }}>
                复用既有配音与脚本，生成新版本成片
              </span>
              <div className="dd-art-action-group">
                <Button size="sm" variant="ghost" onClick={() => setReuseMode(null)}>
                  取消
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  loading={reuseSubmitting}
                  data-testid="ai-video-reuse-submit-btn"
                  onClick={() => void submitReuse()}
                >
                  {reuseMode === "restyle"
                    ? "应用新风格"
                    : reuseMode === "reshoot"
                      ? "重做该镜头"
                      : "转换画幅"}
                </Button>
              </div>
            </div>
          </div>
        ) : null}
      </div>

      {/* 全屏灯箱 */}
      {lightboxOpen && typeof document !== "undefined"
        ? createPortal(
            <div
              className="dd-mg-lightbox-backdrop"
              data-testid="ai-video-lightbox"
              onClick={() => setLightboxOpen(false)}
            >
              <div
                className="dd-mg-lightbox-dialog"
                onClick={(e) => e.stopPropagation()}
              >
                <div className="dd-mg-lightbox-head">
                  <div className="dd-art-title-wrap">
                    <Clapperboard size={14} style={{ color: "var(--accent)" }} />
                    <span className="dd-art-title" style={{ fontSize: 13.5 }}>
                      {job.title || "AI 讲解视频"}
                    </span>
                    <span className="dd-art-tag">{job.aspectRatio}</span>
                    <span className="dd-art-tag">{formatVideoDuration(job.durationSec)}</span>
                  </div>
                  <button
                    type="button"
                    aria-label="关闭视频预览"
                    className="dd-vg-close-btn"
                    onClick={() => setLightboxOpen(false)}
                  >
                    <X size={15} />
                  </button>
                </div>

                <div className="dd-mg-lightbox-body">
                  {showingStage ? (
                    <iframe
                      title={`${job.title || "讲解视频"} 交互式 HTML 舞台`}
                      src={job.previewHtmlUrl}
                      sandbox="allow-scripts allow-same-origin"
                    />
                  ) : canShowVideo ? (
                    <video
                      controls
                      autoPlay
                      playsInline
                      src={job.videoUrl}
                      poster={job.posterUrl || undefined}
                    />
                  ) : null}
                </div>

                <div className="dd-mg-lightbox-foot">
                  <span className="dd-mg-sublabel">
                    标准 H.264/AAC MP4 · 可直接转发小红书 / 微信
                  </span>
                  <div className="dd-art-action-group">
                    {onReveal && (job.videoPath || job.videoUrl) ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        icon={<FolderOpen size={12} />}
                        onClick={() => void handleReveal()}
                      >
                        {revealFolderLabel()}
                      </Button>
                    ) : null}
                    <Button
                      size="sm"
                      variant="primary"
                      icon={<Download size={12} />}
                      onClick={() => void handleExport()}
                    >
                      导出 MP4
                    </Button>
                  </div>
                </div>
              </div>
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}

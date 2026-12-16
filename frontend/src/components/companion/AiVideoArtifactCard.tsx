import {
  Clapperboard,
  Download,
  FolderOpen,
  Layers,
  Loader2,
  Maximize2,
  Play,
  RefreshCw,
  X,
} from "lucide-react";
import React, { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { useAppStore } from "../../stores/app";
import { fileManagerName, revealFolderLabel } from "../../utils/platform";
import { Button } from "../common";
import {
  formatVideoDuration,
  strategyLabelOf,
  VIDEO_STAGES,
  type AiVideoJob,
  type VideoJobStatus,
} from "./mediaGenTypes";
import "./mediaGen.css";

export interface AiVideoArtifactCardProps {
  job: AiVideoJob;
  onCancel?: (jobId: string) => void;
  onReveal?: (path: string) => Promise<void> | void;
  onRegenerate?: (job: AiVideoJob) => void;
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
  onRetry,
  onDismiss,
}: AiVideoArtifactCardProps) {
  const toast = useAppStore((s) => s.toast);
  const [viewMode, setViewMode] = useState<"video" | "stage">(
    job.videoUrl ? "video" : "stage",
  );
  const [lightboxOpen, setLightboxOpen] = useState(false);

  useEffect(() => {
    if (job.videoUrl) {
      setViewMode("video");
    } else if (job.previewHtmlUrl) {
      setViewMode("stage");
    }
  }, [job.videoUrl, job.previewHtmlUrl]);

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
              strategyLabelOf(job.strategyUsed),
              job.hasAudio === false ? "静音" : "配音",
              job.bilingual || job.bilingualSubtitles ? "双语字幕" : "单语字幕",
              job.fps ? `${job.fps}fps` : "",
            ]
              .filter(Boolean)
              .join(" · ")}
          </span>
          {job.warning ? (
            <span className="dd-mg-sublabel" style={{ fontSize: 10.5 }}>
              {job.warning}
            </span>
          ) : null}
        </div>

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

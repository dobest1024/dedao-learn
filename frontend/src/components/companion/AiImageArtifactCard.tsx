import {
  BookmarkPlus,
  Check,
  Clapperboard,
  Download,
  Image as ImageIcon,
  Loader2,
  Maximize2,
  RefreshCw,
  X,
} from "lucide-react";
import React, { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { useAppStore } from "../../stores/app";
import { Button } from "../common";
import {
  IMAGE_ASPECT_RATIOS,
  type AiImageArtifact,
  type ImageAspectRatio,
} from "./mediaGenTypes";
import "./mediaGen.css";

export interface AiImageArtifactCardProps {
  image: AiImageArtifact;
  onSaveAsNote?: (image: AiImageArtifact) => Promise<void> | void;
  onRedrawWithRatio?: (image: AiImageArtifact, nextRatio: ImageAspectRatio) => void;
  onTurnIntoVideo?: (image: AiImageArtifact) => void;
}

function sanitizeFileName(name: string): string {
  return (
    (name || "visual-diagram")
      .replace(/[\\/:*?"<>|\s]+/g, "-")
      .replace(/-+/g, "-")
      .replace(/^-|-$/g, "")
      .slice(0, 40) || "visual-diagram"
  );
}

export function AiImageArtifactCard({
  image,
  onSaveAsNote,
  onRedrawWithRatio,
  onTurnIntoVideo,
}: AiImageArtifactCardProps) {
  const toast = useAppStore((s) => s.toast);
  const [lightboxOpen, setLightboxOpen] = useState(false);
  const [savingNote, setSavingNote] = useState(false);
  const [savedNote, setSavedNote] = useState(false);

  useEffect(() => {
    if (!lightboxOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setLightboxOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [lightboxOpen]);

  const handleDownload = async () => {
    const ext =
      image.isSvgFallback || image.mimeType?.includes("svg") || image.url.endsWith(".svg")
        ? "svg"
        : "png";
    const filename = `${sanitizeFileName(image.title || "概念图解")}.${ext}`;
    try {
      const res = await fetch(image.url);
      const blob = await res.blob();
      const objUrl = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = objUrl;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      window.setTimeout(() => URL.revokeObjectURL(objUrl), 1000);
      toast(`已下载 ${filename}`, "success");
    } catch {
      const a = document.createElement("a");
      a.href = image.url;
      a.download = filename;
      a.target = "_blank";
      a.rel = "noreferrer";
      a.click();
    }
  };

  const handleSaveAsNote = async () => {
    if (!onSaveAsNote || savingNote) return;
    setSavingNote(true);
    try {
      await onSaveAsNote(image);
      setSavedNote(true);
    } catch (e) {
      toast((e as Error).message || "存为笔记失败", "error");
    } finally {
      setSavingNote(false);
    }
  };

  return (
    <div className="dd-art-card" data-testid={`ai-image-card-${image.id}`}>
      {/* 顶栏 */}
      <div className="dd-art-head">
        <div className="dd-art-title-wrap">
          <ImageIcon size={13} style={{ color: "var(--accent)", flexShrink: 0 }} />
          <span className="dd-art-title">{image.title || "AI 视觉图解"}</span>
        </div>
        <div className="dd-art-tags">
          <span className="dd-art-tag">{image.aspectRatio}</span>
          {image.isSvgFallback ? <span className="dd-art-tag">SVG 图解</span> : null}
        </div>
      </div>

      {/* 可点击放大预览图 */}
      <div
        role="button"
        tabIndex={0}
        aria-label="点击放大查看图解"
        data-testid="ai-image-preview-btn"
        className="dd-art-img-stage"
        onClick={() => setLightboxOpen(true)}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            setLightboxOpen(true);
          }
        }}
      >
        <img src={image.url} alt={image.title || image.prompt || "AI 视觉图解"} />
      </div>

      {/* 底部操作栏 */}
      <div className="dd-art-footer">
        {onRedrawWithRatio ? (
          <div className="dd-art-actions">
            <span
              style={{
                fontSize: 10.5,
                color: "var(--muted)",
                display: "inline-flex",
                alignItems: "center",
                gap: 4,
              }}
            >
              <RefreshCw size={10.5} />
              换比例重画
            </span>
            <div className="dd-art-action-group">
              {IMAGE_ASPECT_RATIOS.map((r) => {
                const active = image.aspectRatio === r;
                return (
                  <button
                    key={r}
                    type="button"
                    data-testid={`ai-image-redraw-${r}`}
                    className={`dd-mg-chip dd-mg-chip--sm ${active ? "is-active" : ""}`}
                    onClick={() => onRedrawWithRatio(image, r)}
                  >
                    {r}
                  </button>
                );
              })}
            </div>
          </div>
        ) : null}

        <div className="dd-art-actions">
          <div className="dd-art-action-group">
            <button
              type="button"
              data-testid="ai-image-zoom-btn"
              className="dd-art-btn"
              onClick={() => setLightboxOpen(true)}
            >
              <Maximize2 size={11} />
              <span>放大</span>
            </button>
            <button
              type="button"
              data-testid="ai-image-download-btn"
              className="dd-art-btn"
              onClick={() => void handleDownload()}
            >
              <Download size={11} />
              <span>下载保存</span>
            </button>
            {onSaveAsNote ? (
              <button
                type="button"
                data-testid="ai-image-save-note-btn"
                className={`dd-art-btn ${savedNote ? "is-done" : ""}`}
                disabled={savingNote}
                onClick={() => void handleSaveAsNote()}
              >
                {savedNote ? <Check size={11} /> : <BookmarkPlus size={11} />}
                <span>{savingNote ? "保存中…" : savedNote ? "已存为笔记" : "存为笔记"}</span>
              </button>
            ) : null}
          </div>

          {onTurnIntoVideo ? (
            <button
              type="button"
              data-testid="ai-image-to-video-btn"
              className="dd-art-btn is-accent"
              onClick={() => onTurnIntoVideo(image)}
            >
              <Clapperboard size={11} style={{ color: "var(--accent)" }} />
              <span>做讲解视频</span>
            </button>
          ) : null}
        </div>
      </div>

      {/* 全屏灯箱 */}
      {lightboxOpen && typeof document !== "undefined"
        ? createPortal(
            <div
              className="dd-mg-lightbox-backdrop"
              data-testid="ai-image-lightbox"
              onClick={() => setLightboxOpen(false)}
            >
              <div
                className="dd-mg-lightbox-dialog"
                onClick={(e) => e.stopPropagation()}
              >
                <div className="dd-mg-lightbox-head">
                  <div className="dd-art-title-wrap">
                    <ImageIcon size={14} style={{ color: "var(--accent)" }} />
                    <span className="dd-art-title" style={{ fontSize: 13.5 }}>
                      {image.title || "AI 视觉图解"}
                    </span>
                    <span className="dd-art-tag">{image.aspectRatio}</span>
                  </div>
                  <button
                    type="button"
                    aria-label="关闭预览"
                    data-testid="ai-image-lightbox-close"
                    className="dd-vg-close-btn"
                    onClick={() => setLightboxOpen(false)}
                  >
                    <X size={15} />
                  </button>
                </div>

                <div className="dd-mg-lightbox-body">
                  <img src={image.url} alt={image.title || image.prompt || "AI 视觉图解"} />
                </div>

                <div className="dd-mg-lightbox-foot">
                  <span className="dd-mg-sublabel">
                    {[image.provider, image.model].filter(Boolean).join(" · ") ||
                      "细品得到 · AI 视觉图解"}
                  </span>
                  <div className="dd-art-action-group">
                    {onSaveAsNote ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        icon={savedNote ? <Check size={12} /> : <BookmarkPlus size={12} />}
                        onClick={() => void handleSaveAsNote()}
                      >
                        {savedNote ? "已存为笔记" : "存为笔记"}
                      </Button>
                    ) : null}
                    <Button
                      size="sm"
                      variant="primary"
                      icon={<Download size={12} />}
                      onClick={() => void handleDownload()}
                    >
                      下载保存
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

export function ImageGenProgressCard({
  message,
  aspectRatio,
}: {
  message?: string;
  aspectRatio?: ImageAspectRatio;
}) {
  return (
    <div className="dd-art-progress-card" data-testid="ai-image-progress-card">
      <div className="dd-mg-row-between">
        <span
          style={{
            display: "inline-flex",
            alignItems: "center",
            gap: 6,
            fontSize: 12,
            fontWeight: 500,
            color: "var(--ink)",
          }}
        >
          <Loader2 size={13} className="spin" style={{ color: "var(--accent)" }} />
          {message || "正在绘制视觉图解…"}
        </span>
        {aspectRatio ? <span className="dd-art-tag">{aspectRatio}</span> : null}
      </div>
      <span className="dd-mg-sublabel">
        后台生图中，可继续提问或阅读，完成后自动回写本对话
      </span>
    </div>
  );
}

export function ImageGenErrorCard({
  message,
  onRetry,
  onDismiss,
}: {
  message: string;
  onRetry?: () => void;
  onDismiss?: () => void;
}) {
  return (
    <div className="dd-art-error-card" data-testid="ai-image-error-card">
      <span style={{ flex: 1, minWidth: 0 }}>{message}</span>
      <div className="dd-art-action-group">
        {onRetry ? (
          <Button size="sm" variant="primary" onClick={onRetry}>
            重试
          </Button>
        ) : null}
        {onDismiss ? (
          <Button size="sm" variant="secondary" onClick={onDismiss}>
            关闭
          </Button>
        ) : null}
      </div>
    </div>
  );
}

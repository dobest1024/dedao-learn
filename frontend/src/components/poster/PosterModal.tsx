import { Check, Copy, Download, FolderOpen, Loader2, X } from "lucide-react";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { api } from "../../api/client";
import { useAppStore, type PosterDraftInput } from "../../stores/app";
import {
  FONTS,
  loadPosterFont,
  POSTER_TEMPLATES,
  RATIOS,
  ratioHeight,
  renderPoster,
  type PosterFont,
  type PosterInput,
  type PosterRatio,
} from "./render";
import "./poster.css";

export interface OpenPosterPayload {
  quote?: string;
  text?: string;
  productTitle?: string;
  lessonTitle?: string;
  author?: string;
  note?: string;
}

/** 供任意模块唤起金句海报工坊（与 useAppStore.openPoster 同源）。 */
export function openPoster(payload: OpenPosterPayload) {
  const draft: PosterDraftInput = {
    quote: payload.quote ?? payload.text ?? "",
    productTitle: payload.productTitle,
    lessonTitle: payload.lessonTitle,
    author: payload.author,
    note: payload.note,
  };
  useAppStore.getState().openPoster(draft);
}

function dataUriToBlob(dataUri: string): Blob {
  const [meta, b64] = dataUri.split(",");
  const mime = /:(.*?);/.exec(meta)?.[1] || "image/png";
  const bin = atob(b64 || "");
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return new Blob([bytes], { type: mime });
}

/**
 * 12 款东方出版风金句海报弹窗（Sip DESIGN.md §弹层和海报）：
 * - 缩略图、预览、2x 高清导出共用同一 Canvas 渲染器
 * - 支持 3:4 / 1:1 / 9:16 比例、宋/楷/仿宋/黑四体切换、课程出处开关
 * - 复制图片（前端 ClipboardItem 失败自动兜底 api.posterToClipboard）
 * - 保存图片（api.savePoster + api.reveal 在访达定位）
 */
export function PosterModal() {
  const draft = useAppStore((s) => s.posterDraft);
  const closePoster = useAppStore((s) => s.closePoster);
  const toast = useAppStore((s) => s.toast);

  const [templateId, setTemplateId] = useState<string>(POSTER_TEMPLATES[0].id);
  const [ratio, setRatio] = useState<PosterRatio>("3:4");
  const [font, setFont] = useState<PosterFont>(POSTER_TEMPLATES[0].font);
  const [fontLocked, setFontLocked] = useState(false);
  const [showSource, setShowSource] = useState(true);

  const [previewUri, setPreviewUri] = useState<string>("");
  const [thumbs, setThumbs] = useState<Record<string, string>>({});
  const [renderErr, setRenderErr] = useState<string | null>(null);

  const [copying, setCopying] = useState(false);
  const [copied, setCopied] = useState(false);
  const [saving, setSaving] = useState(false);
  const [savedPath, setSavedPath] = useState<string>("");

  const input: PosterInput | null = useMemo(() => {
    if (!draft) return null;
    return {
      quote: draft.quote || draft.text || "",
      productTitle: draft.productTitle,
      lessonTitle: draft.lessonTitle,
      author: draft.author,
    };
  }, [draft]);

  // 每次打开新金句时重置状态
  useEffect(() => {
    if (!draft) return;
    const defaultTpl = POSTER_TEMPLATES[0];
    setTemplateId(defaultTpl.id);
    setFont(defaultTpl.font);
    setFontLocked(false);
    setRatio("3:4");
    setShowSource(true);
    setSavedPath("");
    setCopied(false);
    setRenderErr(null);
  }, [draft]);

  // 生成 12 款同源缩略图
  useEffect(() => {
    if (!input) return;
    let cancelled = false;
    const run = async () => {
      await loadPosterFont("song");
      if (cancelled) return;
      const map: Record<string, string> = {};
      const canvas = document.createElement("canvas");
      for (const tpl of POSTER_TEMPLATES) {
        try {
          renderPoster(canvas, input, {
            template: tpl.id,
            ratio: "3:4",
            font: tpl.font,
            showSource: true,
            width: 135,
            scale: 1,
          });
          map[tpl.id] = canvas.toDataURL("image/png");
        } catch {}
      }
      if (!cancelled) setThumbs(map);
    };
    void run();
    return () => {
      cancelled = true;
    };
  }, [input]);

  // 渲染 2x 高清主预览（1080px 宽）
  const regeneratePreview = useCallback(async () => {
    if (!input) return;
    setRenderErr(null);
    setSavedPath("");
    setCopied(false);
    try {
      await loadPosterFont(font);
      const canvas = document.createElement("canvas");
      renderPoster(canvas, input, {
        template: templateId,
        ratio,
        font,
        showSource,
        width: 540,
        scale: 2,
      });
      setPreviewUri(canvas.toDataURL("image/png"));
    } catch (e) {
      setRenderErr((e as Error).message || "海报排版失败");
    }
  }, [input, templateId, ratio, font, showSource]);

  useEffect(() => {
    void regeneratePreview();
  }, [regeneratePreview]);

  // Esc 关闭（忙态锁止防误关）
  useEffect(() => {
    if (!draft) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !copying && !saving) {
        e.stopPropagation();
        closePoster();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [draft, copying, saving, closePoster]);

  if (!draft || !input || typeof document === "undefined") return null;

  const outWidth = 1080;
  const outHeight = ratioHeight(ratio, 540) * 2;

  const handleCopyImage = async () => {
    if (!previewUri || copying) return;
    setCopying(true);
    try {
      let wroteWeb = false;
      try {
        if (navigator.clipboard?.write && typeof ClipboardItem !== "undefined") {
          const blob = dataUriToBlob(previewUri);
          await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
          wroteWeb = true;
        }
      } catch {
        wroteWeb = false;
      }
      if (!wroteWeb) {
        await api.posterToClipboard(previewUri);
      }
      setCopied(true);
      toast("海报图片已复制到剪贴板", "success");
    } catch (e) {
      toast((e as Error).message || "复制图片失败", "error");
    } finally {
      setCopying(false);
    }
  };

  const handleSaveImage = async () => {
    if (!previewUri || saving) return;
    setSaving(true);
    try {
      const safeName = `dedao-${templateId}-${Date.now()}.png`;
      const res = await api.savePoster(previewUri, safeName);
      setSavedPath(res.path || safeName);
      toast("海报已保存至本地目录", "success");
    } catch {
      // 浏览器端无后端时回退 <a download>
      try {
        const a = document.createElement("a");
        a.href = previewUri;
        a.download = `dedao-poster-${templateId}.png`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        setSavedPath("浏览器下载目录");
        toast("已触发浏览器下载海报", "success");
      } catch (err) {
        toast((err as Error).message || "保存海报失败", "error");
      }
    } finally {
      setSaving(false);
    }
  };

  const handleReveal = async () => {
    if (!savedPath) return;
    try {
      await api.reveal(savedPath);
    } catch (e) {
      toast((e as Error).message || "无法在访达中定位该文件", "error");
    }
  };

  return createPortal(
    <div
      className="dd-poster-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label="金句海报"
      data-testid="poster-modal"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget && !copying && !saving) closePoster();
      }}
    >
      <div className="dd-poster-dialog">
        {/* 顶栏 */}
        <header className="dd-poster-head">
          <span className="dd-poster-title">金句海报工坊</span>
          <button
            type="button"
            data-testid="poster-close"
            className="sip-btn sip-btn--ghost sip-btn--icon"
            aria-label="关闭海报弹窗"
            disabled={copying || saving}
            onClick={closePoster}
          >
            <X size={16} />
          </button>
        </header>

        {/* 主体：左预览舞台 + 右模板控制栏 */}
        <div className="dd-poster-body">
          <div className="dd-poster-stage">
            {renderErr ? (
              <div style={{ textAlign: "center", color: "var(--muted)" }}>
                <div style={{ marginBottom: 10 }}>{renderErr}</div>
                <button
                  type="button"
                  className="sip-btn sip-btn--secondary"
                  onClick={() => void regeneratePreview()}
                >
                  重试渲染
                </button>
              </div>
            ) : previewUri ? (
              <img
                data-testid="poster-preview-image"
                className="dd-poster-preview-img"
                src={previewUri}
                alt="金句海报预览"
              />
            ) : (
              <div style={{ display: "flex", alignItems: "center", gap: 8, color: "var(--muted)" }}>
                <Loader2 size={18} style={{ animation: "sip-spin 0.9s linear infinite" }} />
                <span>正在排版…</span>
              </div>
            )}
          </div>

          <aside className="dd-poster-sidebar">
            <div className="dd-poster-field">
              <span className="dd-poster-label">东方出版模板（12 款）</span>
              <div className="dd-poster-grid">
                {POSTER_TEMPLATES.map((tpl) => {
                  const active = templateId === tpl.id;
                  return (
                    <button
                      key={tpl.id}
                      type="button"
                      data-testid={`poster-tpl-${tpl.id}`}
                      className={`dd-poster-tpl ${active ? "is-active" : ""}`}
                      onClick={() => {
                        setTemplateId(tpl.id);
                        if (!fontLocked) setFont(tpl.font);
                      }}
                    >
                      {thumbs[tpl.id] ? (
                        <img className="dd-poster-thumb" src={thumbs[tpl.id]} alt={tpl.name} />
                      ) : (
                        <div
                          className="dd-poster-thumb"
                          style={{
                            background: tpl.swatch[0],
                            color: tpl.swatch[1],
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "center",
                            fontSize: 12,
                          }}
                        >
                          {tpl.name.slice(0, 2)}
                        </div>
                      )}
                      <span className="dd-poster-tpl-name">{tpl.name}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="dd-poster-field">
              <span className="dd-poster-label">排版字体</span>
              <div className="dd-seg" style={{ width: "100%", display: "flex" }}>
                {FONTS.map((f) => (
                  <button
                    key={f.id}
                    type="button"
                    style={{ flex: 1 }}
                    className={`dd-seg-btn ${font === f.id ? "is-active" : ""}`}
                    onClick={() => {
                      setFont(f.id);
                      setFontLocked(true);
                    }}
                  >
                    {f.name}
                  </button>
                ))}
              </div>
            </div>

            <div className="dd-poster-field-row">
              <span className="dd-poster-label">画幅比例</span>
              <div className="dd-seg">
                {RATIOS.map((r) => (
                  <button
                    key={r}
                    type="button"
                    data-testid={`poster-ratio-${r}`}
                    className={`dd-seg-btn ${ratio === r ? "is-active" : ""}`}
                    onClick={() => setRatio(r)}
                  >
                    {r}
                  </button>
                ))}
              </div>
            </div>

            <div className="dd-poster-field-row">
              <span className="dd-poster-label">展示课程出处</span>
              <button
                type="button"
                role="switch"
                aria-checked={showSource}
                data-testid="poster-source-toggle"
                className={`sip-btn sip-btn--sm ${showSource ? "sip-btn--primary" : "sip-btn--secondary"}`}
                onClick={() => setShowSource((v) => !v)}
              >
                {showSource ? "显示" : "隐藏"}
              </button>
            </div>
          </aside>
        </div>

        {/* 底栏：左辅右主 */}
        <footer className="dd-poster-foot">
          <div className="dd-poster-meta">
            <span style={{ fontFamily: "var(--font-mono)", color: "var(--ink)" }}>
              PNG · {outWidth} × {outHeight} (2x)
            </span>
            <span>{savedPath ? `已保存：${savedPath}` : "仅预览，复制或保存后落盘"}</span>
          </div>

          <div className="dd-poster-actions">
            {savedPath && savedPath !== "浏览器下载目录" ? (
              <button type="button" className="sip-btn sip-btn--ghost" onClick={() => void handleReveal()}>
                <FolderOpen size={14} /> 在访达中显示
              </button>
            ) : null}

            <button
              type="button"
              data-testid="poster-save"
              className="sip-btn sip-btn--secondary"
              disabled={!previewUri || saving}
              onClick={() => void handleSaveImage()}
            >
              {saving ? (
                <Loader2 size={14} style={{ animation: "sip-spin 0.9s linear infinite" }} />
              ) : savedPath ? (
                <Check size={14} />
              ) : (
                <Download size={14} />
              )}
              <span>{savedPath ? "已保存" : "保存图片"}</span>
            </button>

            <button
              type="button"
              data-testid="poster-copy"
              className="sip-btn sip-btn--primary"
              disabled={!previewUri || copying}
              onClick={() => void handleCopyImage()}
            >
              {copying ? (
                <Loader2 size={14} style={{ animation: "sip-spin 0.9s linear infinite" }} />
              ) : copied ? (
                <Check size={14} />
              ) : (
                <Copy size={14} />
              )}
              <span>{copied ? "已复制" : "复制图片"}</span>
            </button>
          </div>
        </footer>
      </div>
    </div>,
    document.body,
  );
}

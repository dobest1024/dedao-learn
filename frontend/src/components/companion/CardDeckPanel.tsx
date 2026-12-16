import {
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  Download,
  FolderOpen,
  Layers,
  Loader2,
  Maximize2,
  RefreshCw,
  Sparkles,
  X,
} from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { api, type AiTargetKind, type CardDeck } from "../../api/client";
import { hasAnyAiAvailable, resolveScenarioEngine, useAiStore } from "../../stores/ai";
import { useAppStore } from "../../stores/app";
import {
  CARD_RATIOS,
  CARD_THEMES,
  cardNumericAspect,
  normalizeCardSlides,
  renderCardDeckDataUrls,
  type CardAspectRatio,
  type CardThemeId,
} from "./cardDeckRenderer";
import { ChatModelPicker } from "./ChatModelPicker";

export interface CardDeckPanelProps {
  targetKind: AiTargetKind;
  targetId: string;
  title: string;
  sourceTitle: string;
  author?: string;
  contextText?: string;
}

interface DeckMemoryEntry {
  deck: CardDeck;
  themeId: CardThemeId;
  ratio: CardAspectRatio;
  images: string[];
  currentIdx: number;
  engineKey: string;
}

const deckMemoryCache = new Map<string, DeckMemoryEntry>();

function dataUriToBlob(dataUri: string): Blob {
  const [meta, payload = ""] = dataUri.split(",");
  const mime = /:(.*?);/.exec(meta)?.[1] || "image/png";
  if (meta.includes(";base64")) {
    const bin = atob(payload);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    return new Blob([bytes], { type: mime });
  }
  return new Blob([decodeURIComponent(payload)], { type: mime });
}

function sanitizeFileSlug(s: string): string {
  return (s || "cards")
    .replace(/[\\/:*?"<>|\s]+/g, "-")
    .replace(/-+/g, "-")
    .replace(/^-|-$/g, "")
    .slice(0, 32) || "cards";
}

export function CardDeckPanel({
  targetKind,
  targetId,
  title,
  sourceTitle,
  author,
  contextText,
}: CardDeckPanelProps) {
  const toast = useAppStore((s) => s.toast);
  const appInfo = useAppStore((s) => s.appInfo);
  const settings = useAppStore((s) => s.settings);

  const agents = useAiStore((s) => s.agents);
  const providers = useAiStore((s) => s.providers);
  const defaultProvider = useAiStore((s) => s.defaultProvider);
  const defaultModel = useAiStore((s) => s.defaultModel);
  const scenarios = useAiStore((s) => s.scenarios);

  const [themeId, setThemeId] = useState<CardThemeId>("frost-magazine");
  const [ratio, setRatio] = useState<CardAspectRatio>("3:4");
  const [customEngine, setCustomEngine] = useState<{ providerId: string; model: string } | null>(
    null,
  );

  const [deck, setDeck] = useState<CardDeck | null>(null);
  const [images, setImages] = useState<string[]>([]);
  const [currentIdx, setCurrentIdx] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [lightboxOpen, setLightboxOpen] = useState(false);

  const [copying, setCopying] = useState(false);
  const [savingSingle, setSavingSingle] = useState(false);
  const [exportingAll, setExportingAll] = useState(false);
  const [lastSavedPath, setLastSavedPath] = useState<string>("");

  const reqSeqRef = useRef(0);
  const contextTextRef = useRef(contextText);
  contextTextRef.current = contextText;

  const targetKey = `${targetKind}:${targetId}`;
  const aiReady = hasAnyAiAvailable(
    { agents, providers },
    Boolean(settings.ai?.hasKey || appInfo?.aiConfigured),
  );

  const activeCardsEngine = useMemo(() => {
    if (customEngine?.providerId) {
      return resolveScenarioEngine("chat", {
        agents,
        providers,
        defaultProvider,
        defaultModel,
        scenarios,
        chatOverride: customEngine,
      });
    }
    return resolveScenarioEngine("cards", {
      agents,
      providers,
      defaultProvider,
      defaultModel,
      scenarios,
      chatOverride: null,
    });
  }, [customEngine, agents, providers, defaultProvider, defaultModel, scenarios]);

  const meta = useMemo(
    () => ({
      title: deck?.title || title,
      sourceTitle: deck?.sourceTitle || sourceTitle,
      author: deck?.author || author,
    }),
    [deck, title, sourceTitle, author],
  );

  const activeEngineKey = `${activeCardsEngine.providerId}|${activeCardsEngine.model}`;

  const renderDeckImages = useCallback(
    (
      d: CardDeck,
      nextTheme: CardThemeId,
      nextRatio: CardAspectRatio,
      keepIdx = 0,
      engKey = activeEngineKey,
    ) => {
      const normalized = normalizeCardSlides(d.slides, {
        title: d.title || title,
        sourceTitle: d.sourceTitle || sourceTitle,
        author: d.author || author,
      });
      const uris = renderCardDeckDataUrls(
        normalized,
        {
          title: d.title || title,
          sourceTitle: d.sourceTitle || sourceTitle,
          author: d.author || author,
        },
        { themeId: nextTheme, ratio: nextRatio, width: 540, scale: 2 },
      );
      const clampedIdx = Math.max(0, Math.min(keepIdx, Math.max(0, uris.length - 1)));
      setImages(uris);
      setCurrentIdx(clampedIdx);
      deckMemoryCache.set(`${targetKind}:${targetId}`, {
        deck: d,
        themeId: nextTheme,
        ratio: nextRatio,
        images: uris,
        currentIdx: clampedIdx,
        engineKey: engKey,
      });
    },
    [title, sourceTitle, author, targetKind, targetId, activeEngineKey],
  );

  const generateDeck = useCallback(
    async (refresh: boolean, overrideEngine?: { providerId: string; model: string } | null) => {
      if (!targetId) return;
      const seq = ++reqSeqRef.current;
      setLoading(true);
      setError(null);
      setLastSavedPath("");
      try {
        const chosen = overrideEngine ?? customEngine;
        const usedKey = chosen?.providerId
          ? `${chosen.providerId}|${chosen.model}`
          : activeEngineKey;
        const created = await api.generateAiCards({
          targetKind,
          targetId,
          title,
          sourceTitle,
          author,
          contextText: contextTextRef.current,
          refresh,
          // 仅在卡片栏显式选择了临时覆盖模型时传 providerId/model，否则交由后端按 cards 场景路由决议
          providerId: chosen?.providerId || undefined,
          model: chosen?.model || undefined,
        });
        if (seq !== reqSeqRef.current) return;
        setDeck(created);
        renderDeckImages(created, themeId, ratio, 0, usedKey);
      } catch (e) {
        if (seq !== reqSeqRef.current) return;
        setError((e as Error).message || "生成知识卡片失败");
      } finally {
        if (seq === reqSeqRef.current) {
          setLoading(false);
        }
      }
    },
    [
      targetId,
      targetKind,
      title,
      sourceTitle,
      author,
      customEngine,
      activeEngineKey,
      themeId,
      ratio,
      renderDeckImages,
    ],
  );

  // 切换单讲/章节时：优先读内存与后端 SQLite 缓存；仅当当前 cards 场景引擎确实已就绪（activeCardsEngine.ready）且引擎发生变化时才对历史回退卡执行一次性自愈重生成
  useEffect(() => {
    if (!targetId) return;
    // 电子书模式下等待章节 SVG 文本加载就绪再首次自动生成，避免空文本提炼
    if (targetKind === "ebook" && !contextText?.trim() && !deckMemoryCache.has(targetKey)) {
      setDeck(null);
      setImages([]);
      return;
    }

    const mem = deckMemoryCache.get(targetKey);
    const shouldHealMem = Boolean(
      mem?.deck.isFallback && activeCardsEngine.ready && mem.engineKey !== activeEngineKey,
    );
    if (mem && !shouldHealMem) {
      setDeck(mem.deck);
      setThemeId(mem.themeId);
      setRatio(mem.ratio);
      setImages(mem.images);
      setCurrentIdx(mem.currentIdx);
      setError(null);
      return;
    }

    const seq = ++reqSeqRef.current;
    setLoading(true);
    setError(null);
    setLastSavedPath("");

    const run = async () => {
      try {
        const cachedRes = await api.aiCards(targetKind, targetId).catch(() => null);
        if (seq !== reqSeqRef.current) return;
        if (cachedRes?.cached && cachedRes.deck && cachedRes.deck.slides?.length > 0) {
          // 仅当 cards 场景实际决议到的引擎真正就绪（activeCardsEngine.ready）时，才自动升级历史本地兜底卡
          if (cachedRes.deck.isFallback && activeCardsEngine.ready) {
            await generateDeck(true);
            return;
          }
          setDeck(cachedRes.deck);
          renderDeckImages(cachedRes.deck, themeId, ratio, 0, activeEngineKey);
          setLoading(false);
          return;
        }
        await generateDeck(false);
      } catch (e) {
        if (seq === reqSeqRef.current) {
          setError((e as Error).message || "加载知识卡片失败");
          setLoading(false);
        }
      }
    };
    void run();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [targetKey, activeEngineKey, activeCardsEngine.ready, targetKind === "ebook" ? Boolean(contextText?.trim()) : true]);

  const handleSwitchTheme = (nextTheme: CardThemeId) => {
    setThemeId(nextTheme);
    setLastSavedPath("");
    if (deck) {
      renderDeckImages(deck, nextTheme, ratio, currentIdx);
    }
  };

  const handleSwitchRatio = (nextRatio: CardAspectRatio) => {
    setRatio(nextRatio);
    setLastSavedPath("");
    if (deck) {
      renderDeckImages(deck, themeId, nextRatio, currentIdx);
    }
  };

  const stepSlide = useCallback(
    (delta: -1 | 1) => {
      if (images.length <= 1) return;
      setCurrentIdx((prev) => {
        const next = (prev + delta + images.length) % images.length;
        const mem = deckMemoryCache.get(targetKey);
        if (mem) mem.currentIdx = next;
        return next;
      });
    },
    [images.length, targetKey],
  );

  // 键盘 ← / → 翻页，Esc 关闭全屏灯箱（避开输入框焦点）
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (
        tag === "INPUT" ||
        tag === "TEXTAREA" ||
        tag === "SELECT" ||
        (e.target as HTMLElement | null)?.isContentEditable
      ) {
        return;
      }
      if (e.key === "Escape" && lightboxOpen) {
        e.preventDefault();
        setLightboxOpen(false);
      } else if (e.key === "ArrowLeft" && images.length > 1) {
        e.preventDefault();
        stepSlide(-1);
      } else if (e.key === "ArrowRight" && images.length > 1) {
        e.preventDefault();
        stepSlide(1);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [lightboxOpen, images.length, stepSlide]);

  const currentImage = images[currentIdx] || "";

  const handleCopyCurrent = async () => {
    if (!currentImage || copying) return;
    setCopying(true);
    try {
      let wroteWeb = false;
      try {
        if (
          currentImage.startsWith("data:image/png") &&
          navigator.clipboard?.write &&
          typeof ClipboardItem !== "undefined"
        ) {
          const blob = dataUriToBlob(currentImage);
          await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
          wroteWeb = true;
        }
      } catch {
        wroteWeb = false;
      }
      if (!wroteWeb) {
        await api.posterToClipboard(currentImage);
      }
      toast(`已复制第 ${currentIdx + 1} 张知识卡片到剪贴板`, "success");
    } catch (e) {
      toast((e as Error).message || "复制卡片失败", "error");
    } finally {
      setCopying(false);
    }
  };

  const saveOneImage = async (uri: string, slideIndex: number): Promise<string> => {
    const slug = sanitizeFileSlug(meta.title || meta.sourceTitle);
    const filename = `dedao-card-${slug}-${String(slideIndex + 1).padStart(2, "0")}.png`;
    try {
      const res = await api.savePoster(uri, filename);
      return res.path || filename;
    } catch {
      const a = document.createElement("a");
      a.href = uri;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      return "";
    }
  };

  const handleSaveCurrent = async () => {
    if (!currentImage || savingSingle) return;
    setSavingSingle(true);
    try {
      const path = await saveOneImage(currentImage, currentIdx);
      if (path) setLastSavedPath(path);
      toast(`已保存第 ${currentIdx + 1} 张卡片 PNG`, "success");
    } catch (e) {
      toast((e as Error).message || "保存 PNG 失败", "error");
    } finally {
      setSavingSingle(false);
    }
  };

  const handleExportAll = async () => {
    if (images.length === 0 || exportingAll) return;
    setExportingAll(true);
    try {
      let lastPath = "";
      for (let i = 0; i < images.length; i++) {
        const p = await saveOneImage(images[i], i);
        if (p) lastPath = p;
      }
      if (lastPath) setLastSavedPath(lastPath);
      toast(`已导出整套 ${images.length} 张高清知识卡片至 posters/`, "success");
    } catch (e) {
      toast((e as Error).message || "批量导出卡片失败", "error");
    } finally {
      setExportingAll(false);
    }
  };

  const handleReveal = async () => {
    if (!lastSavedPath) return;
    try {
      await api.reveal(lastSavedPath);
    } catch (e) {
      toast((e as Error).message || "无法在访达中定位文件", "error");
    }
  };

  const aspectNum = cardNumericAspect(ratio);

  return (
    <div className="dd-card-deck" data-testid="card-deck-panel">
      {/* 顶部控制条：6 款主题 + 3 种画幅比例 + 模型选择与重新提炼 */}
      <div className="dd-card-toolbar">
        <div className="dd-card-toolbar-top">
          <div style={{ display: "inline-flex", alignItems: "center", gap: 6, minWidth: 0 }}>
            <span
              data-testid="card-page-indicator"
              style={{ fontSize: 12, fontWeight: 600, fontFamily: "var(--font-mono)" }}
            >
              {images.length > 0 ? `${currentIdx + 1} / ${images.length}` : "知识卡片"}
            </span>
            <div className="dd-card-ratio-pills" role="group" aria-label="卡片比例">
              {CARD_RATIOS.map((r) => (
                <button
                  key={r}
                  type="button"
                  data-testid={`card-ratio-${r}`}
                  className={`dd-card-mini-pill ${ratio === r ? "is-active" : ""}`}
                  onClick={() => handleSwitchRatio(r)}
                >
                  {r}
                </button>
              ))}
            </div>
          </div>

          <div style={{ display: "inline-flex", alignItems: "center", gap: 5, flexShrink: 0 }}>
            <ChatModelPicker
              scenario="cards"
              compact
              testId="cards-model-picker-btn"
              customSelection={customEngine}
              onSelectCustom={(pid, mdl, label) => {
                const next = { providerId: pid, model: mdl };
                setCustomEngine(next);
                toast(`已选用 ${label} 重新提炼卡片`, "info");
                void generateDeck(true, next);
              }}
            />
            <button
              type="button"
              data-testid="cards-regenerate-btn"
              className="sip-btn sip-btn--secondary sip-btn--sm"
              disabled={loading || (targetKind === "ebook" && !contextText?.trim())}
              onClick={() => void generateDeck(true)}
            >
              <RefreshCw
                size={11.5}
                style={loading ? { animation: "sip-spin 0.9s linear infinite" } : undefined}
              />
              <span>{loading ? "提炼中" : "重新提炼"}</span>
            </button>
          </div>
        </div>

        {/* 6 款精选东方出版卡片主题切换 */}
        <div className="dd-card-theme-strip" role="radiogroup" aria-label="卡片视觉主题">
          {CARD_THEMES.map((t) => {
            const active = themeId === t.id;
            return (
              <button
                key={t.id}
                type="button"
                role="radio"
                aria-checked={active}
                data-testid={`card-theme-${t.id}`}
                className={`dd-card-theme-pill ${active ? "is-active" : ""}`}
                onClick={() => handleSwitchTheme(t.id)}
              >
                <span
                  className="dd-card-theme-dot"
                  style={{ background: t.accent }}
                />
                <span>{t.name}</span>
              </button>
            );
          })}
        </div>
      </div>

      {/* 主画布区 */}
      <div className="dd-card-stage-scroll">
        {loading && images.length === 0 ? (
          <div className="dd-card-empty">
            <Loader2
              size={22}
              style={{ color: "var(--accent)", animation: "sip-spin 0.9s linear infinite" }}
            />
            <div style={{ fontSize: 13, fontWeight: 600 }}>正在提炼多页知识卡片…</div>
            <div style={{ fontSize: 11.5, color: "var(--muted)" }}>
              使用 {activeCardsEngine.label} 拆解封面、核心洞察与行动带走卡
            </div>
          </div>
        ) : error && images.length === 0 ? (
          <div className="dd-card-empty">
            <div style={{ fontSize: 12.5, color: "var(--hl-crimson-line)", lineHeight: 1.5 }}>
              {error}
            </div>
            <button
              type="button"
              data-testid="cards-generate-btn"
              className="sip-btn sip-btn--primary"
              onClick={() => void generateDeck(true)}
            >
              <RefreshCw size={12.5} /> 重试生成卡片
            </button>
          </div>
        ) : images.length === 0 ? (
          <div className="dd-card-empty">
            <Layers size={24} style={{ color: "var(--muted)", opacity: 0.7 }} />
            <div style={{ fontSize: 13, fontWeight: 600 }}>3:4 多页图文知识卡片</div>
            <div style={{ fontSize: 12, color: "var(--muted)", lineHeight: 1.55 }}>
              {targetKind === "ebook" && !contextText?.trim()
                ? "等待当前章节书页加载完成后，即可一键提炼本章知识卡片组。"
                : `将《${title}》提炼为 5~9 张高清知识卡片，支持一键导出 PNG。`}
            </div>
            <button
              type="button"
              data-testid="cards-generate-btn"
              className="sip-btn sip-btn--primary"
              disabled={targetKind === "ebook" && !contextText?.trim()}
              onClick={() => void generateDeck(false)}
            >
              <Sparkles size={13} /> 生成知识卡片
            </button>
          </div>
        ) : (
          <div className="dd-card-canvas-wrap">
            {deck?.isFallback ? (
              <div className="dd-card-fallback-bar">
                <span>
                  {activeCardsEngine.ready
                    ? "当前为本地结构提炼预览，可点击右侧用 AI 深度提炼"
                    : aiReady
                      ? "当前为本地结构提炼预览，可在右上角切换已就绪模型重新提炼"
                      : "当前为本地结构提炼预览（配置本机 Agent 或模型后可深度提炼）"}
                </span>
                {activeCardsEngine.ready ? (
                  <button
                    type="button"
                    className="sip-btn sip-btn--secondary sip-btn--sm"
                    onClick={() => void generateDeck(true)}
                  >
                    AI 深度提炼
                  </button>
                ) : null}
              </div>
            ) : null}

            {/* 2x 高清卡片主预览框（点击打开全屏灯箱） */}
            <div
              className="dd-card-frame"
              style={{ aspectRatio: String(aspectNum) }}
            >
              <button
                type="button"
                data-testid="card-open-lightbox-btn"
                className="dd-card-image-btn"
                title="点击打开全屏灯箱大图预览"
                onClick={() => setLightboxOpen(true)}
              >
                <img
                  data-testid="card-deck-image"
                  src={currentImage}
                  alt={`知识卡片第 ${currentIdx + 1} 张`}
                  className="dd-card-img"
                />
                <span className="dd-card-zoom-pill">
                  <Maximize2 size={11} /> 全屏
                </span>
              </button>
            </div>

            {/* 翻页控制条：← / 页码胶囊 / → */}
            <div className="dd-card-pager">
              <button
                type="button"
                data-testid="card-prev-btn"
                className="sip-btn sip-btn--secondary sip-btn--icon sip-btn--sm"
                aria-label="上一张卡片"
                disabled={images.length <= 1}
                onClick={() => stepSlide(-1)}
              >
                <ChevronLeft size={14} />
              </button>

              <div className="dd-card-page-dots">
                {images.map((_, idx) => (
                  <button
                    key={idx}
                    type="button"
                    data-testid={`card-page-pill-${idx}`}
                    className={`dd-card-page-dot ${idx === currentIdx ? "is-active" : ""}`}
                    onClick={() => setCurrentIdx(idx)}
                  >
                    {idx + 1}
                  </button>
                ))}
              </div>

              <button
                type="button"
                data-testid="card-next-btn"
                className="sip-btn sip-btn--secondary sip-btn--icon sip-btn--sm"
                aria-label="下一张卡片"
                disabled={images.length <= 1}
                onClick={() => stepSlide(1)}
              >
                <ChevronRight size={14} />
              </button>
            </div>
          </div>
        )}
      </div>

      {/* 底部导出栏：提炼引擎标签 + 复制当前卡 + 保存当前 PNG + 导出整套卡片 */}
      <div className="dd-card-footer">
        <div className="dd-card-footer-meta">
          <span className="dd-card-engine-badge" data-testid="card-engine-label">
            {deck?.modelLabel || activeCardsEngine.label}
          </span>
          {lastSavedPath ? (
            <button
              type="button"
              data-testid="card-reveal-btn"
              className="sip-btn sip-btn--ghost sip-btn--sm"
              onClick={() => void handleReveal()}
              title={lastSavedPath}
            >
              <FolderOpen size={12} /> 访达查看
            </button>
          ) : null}
        </div>

        <div className="dd-card-footer-actions">
          <button
            type="button"
            data-testid="card-copy-current-btn"
            className="sip-btn sip-btn--secondary sip-btn--sm"
            disabled={!currentImage || copying || loading}
            onClick={() => void handleCopyCurrent()}
          >
            <Copy size={11.5} />
            <span>复制当前卡</span>
          </button>

          <button
            type="button"
            data-testid="card-save-current-btn"
            className="sip-btn sip-btn--secondary sip-btn--sm"
            disabled={!currentImage || savingSingle || loading}
            onClick={() => void handleSaveCurrent()}
          >
            <Download size={11.5} />
            <span>保存当前 PNG</span>
          </button>

          <button
            type="button"
            data-testid="card-export-all-btn"
            className="sip-btn sip-btn--primary sip-btn--sm"
            disabled={images.length === 0 || exportingAll || loading}
            onClick={() => void handleExportAll()}
          >
            {exportingAll ? (
              <Loader2 size={11.5} style={{ animation: "sip-spin 0.9s linear infinite" }} />
            ) : lastSavedPath ? (
              <Check size={11.5} />
            ) : (
              <Download size={11.5} />
            )}
            <span>{exportingAll ? "导出中…" : `导出整套 (${images.length})`}</span>
          </button>
        </div>
      </div>

      {/* 全屏灯箱大图预览 */}
      {lightboxOpen && currentImage && typeof document !== "undefined"
        ? createPortal(
            <div
              className="dd-card-lightbox"
              role="dialog"
              aria-modal="true"
              aria-label="知识卡片全屏预览"
              data-testid="card-deck-lightbox"
              onMouseDown={(e) => {
                if (e.target === e.currentTarget) setLightboxOpen(false);
              }}
            >
              <div className="dd-card-lightbox-top">
                <div style={{ display: "flex", alignItems: "center", gap: 10, minWidth: 0 }}>
                  <span
                    style={{
                      fontSize: 14,
                      fontWeight: 600,
                      color: "#F5F5F7",
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                  >
                    {meta.title}
                  </span>
                  <span
                    style={{
                      fontSize: 12,
                      fontFamily: "var(--font-mono)",
                      color: "rgba(255,255,255,0.78)",
                      padding: "2px 9px",
                      borderRadius: 999,
                      background: "rgba(255,255,255,0.14)",
                    }}
                  >
                    {currentIdx + 1} / {images.length}
                  </span>
                </div>

                <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                  <button
                    type="button"
                    className="dd-lightbox-btn"
                    onClick={() => void handleCopyCurrent()}
                  >
                    <Copy size={13} /> 复制当前卡
                  </button>
                  <button
                    type="button"
                    className="dd-lightbox-btn"
                    onClick={() => void handleExportAll()}
                  >
                    <Download size={13} /> 导出整套 ({images.length})
                  </button>
                  <button
                    type="button"
                    data-testid="card-lightbox-close"
                    className="dd-lightbox-close"
                    aria-label="关闭全屏预览"
                    onClick={() => setLightboxOpen(false)}
                  >
                    <X size={16} />
                  </button>
                </div>
              </div>

              <div
                className="dd-card-lightbox-stage"
                onMouseDown={(e) => {
                  if (e.target === e.currentTarget) setLightboxOpen(false);
                }}
              >
                <button
                  type="button"
                  className="dd-lightbox-nav"
                  aria-label="上一张"
                  disabled={images.length <= 1}
                  onClick={() => stepSlide(-1)}
                >
                  <ChevronLeft size={22} />
                </button>

                <img
                  src={currentImage}
                  alt={`知识卡片全屏预览 ${currentIdx + 1}`}
                  className="dd-card-lightbox-img"
                />

                <button
                  type="button"
                  className="dd-lightbox-nav"
                  aria-label="下一张"
                  disabled={images.length <= 1}
                  onClick={() => stepSlide(1)}
                >
                  <ChevronRight size={22} />
                </button>
              </div>

              <div className="dd-card-lightbox-bottom">
                <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "center", gap: 6 }}>
                  {CARD_THEMES.map((t) => (
                    <button
                      key={t.id}
                      type="button"
                      className={`dd-lightbox-theme-pill ${themeId === t.id ? "is-active" : ""}`}
                      onClick={() => handleSwitchTheme(t.id)}
                    >
                      <span
                        className="dd-card-theme-dot"
                        style={{ background: t.accent }}
                      />
                      <span>{t.name}</span>
                    </button>
                  ))}
                </div>
                <span style={{ fontSize: 11.5, color: "rgba(255,255,255,0.55)" }}>
                  按 ← / → 键切换卡片 · 按 Esc 或点击空白处退出全屏
                </span>
              </div>
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}

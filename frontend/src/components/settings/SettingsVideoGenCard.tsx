import { Check, Clapperboard, Music, Palette, Volume2 } from "lucide-react";
import React, { useEffect, useState } from "react";
import { api } from "../../api/client";
import {
  MOCK_VIDEO_BGMS,
  MOCK_VIDEO_STYLES,
  sipApi,
  type VideoBgmPreset,
  type VideoStylePreset,
} from "../../api/sipApi";
import { useAiStore } from "../../stores/ai";
import { useAppStore } from "../../stores/app";
import { localTtsLabel } from "../../utils/platform";
import { Button } from "../common";
import {
  DEFAULT_VIDEO_CONFIG,
  normalizeVideoAspectRatio,
  VIDEO_ASPECT_RATIOS,
  VIDEO_DURATION_PRESETS,
  VIDEO_SECOND_LANGS,
  VIDEO_STRATEGIES,
  type AiVideoConfig,
  type VideoAspectRatio,
  type VideoDurationSec,
  type VideoFps,
  type VideoResolution,
  type VideoSecondLang,
  type VideoStrategy,
} from "../companion/mediaGenTypes";
import "../companion/mediaGen.css";

export interface SettingsVideoGenCardProps {
  /** 可选自定义加载器（Phase 2 接入 api.aiVideoConfig，单测亦可注入） */
  loadConfig?: () => Promise<AiVideoConfig>;
  /** 可选自定义保存器（Phase 2 接入 api.saveAiVideoConfig，单测亦可注入） */
  saveConfig?: (patch: Partial<AiVideoConfig>) => Promise<AiVideoConfig>;
}

async function fallbackLoadVideoConfig(): Promise<AiVideoConfig> {
  return api.aiVideoConfig();
}

async function fallbackSaveVideoConfig(patch: Partial<AiVideoConfig>): Promise<AiVideoConfig> {
  return api.saveAiVideoConfig(patch);
}

export function SettingsVideoGenCard({
  loadConfig,
  saveConfig,
}: SettingsVideoGenCardProps = {}) {
  const toast = useAppStore((s) => s.toast);
  const agents = useAiStore((s) => s.agents);
  const providers = useAiStore((s) => s.providers);

  const [modelProvider, setModelProvider] = useState<string>("follow_chat");
  const [model, setModel] = useState<string>("");
  const [aspectRatio, setAspectRatio] = useState<VideoAspectRatio>("9:16");
  const [durationSec, setDurationSec] = useState<VideoDurationSec>(45);
  const [resolution, setResolution] = useState<VideoResolution>("720p");
  const [fps, setFps] = useState<VideoFps>(24);
  const [enableTts, setEnableTts] = useState<boolean>(true);
  const [showSubtitles, setShowSubtitles] = useState<boolean>(true);
  const [bilingualSubtitles, setBilingualSubtitles] = useState<boolean>(false);
  const [secondLang, setSecondLang] = useState<VideoSecondLang>("en");
  const [strategy, setStrategy] = useState<VideoStrategy>("auto");
  const [styleId, setStyleId] = useState<string>("auto");
  const [customStylePrompt, setCustomStylePrompt] = useState<string>("");
  const [bgm, setBgm] = useState<string>("none");
  const [stylePresets, setStylePresets] = useState<VideoStylePreset[]>(MOCK_VIDEO_STYLES);
  const [bgmPresets, setBgmPresets] = useState<VideoBgmPreset[]>(MOCK_VIDEO_BGMS);

  const [saving, setSaving] = useState(false);
  const [savedDone, setSavedDone] = useState(false);

  const applyConfig = (cfg: Partial<AiVideoConfig> | null | undefined) => {
    if (!cfg) return;
    setModelProvider(
      typeof cfg.modelProvider === "string" && cfg.modelProvider.trim()
        ? cfg.modelProvider.trim()
        : "follow_chat",
    );
    setModel(typeof cfg.model === "string" ? cfg.model : "");
    setAspectRatio(normalizeVideoAspectRatio(cfg.aspectRatio));
    setDurationSec(cfg.durationSec === 30 || cfg.durationSec === 75 ? cfg.durationSec : 45);
    setResolution(cfg.resolution === "1080p" ? "1080p" : "720p");
    setFps(cfg.fps === 30 ? 30 : 24);
    setEnableTts(typeof cfg.enableTts === "boolean" ? cfg.enableTts : true);
    setShowSubtitles(typeof cfg.showSubtitles === "boolean" ? cfg.showSubtitles : true);
    setBilingualSubtitles(
      typeof cfg.bilingualSubtitles === "boolean" ? cfg.bilingualSubtitles : false,
    );
    if (
      cfg.secondLang === "en" ||
      cfg.secondLang === "ja" ||
      cfg.secondLang === "ko" ||
      cfg.secondLang === "fr"
    ) {
      setSecondLang(cfg.secondLang);
    }
    if (VIDEO_STRATEGIES.some((s) => s.id === cfg.strategy)) {
      setStrategy(cfg.strategy as VideoStrategy);
    }
    if (typeof cfg.styleId === "string" && cfg.styleId.trim()) {
      setStyleId(cfg.styleId.trim());
    }
    if (typeof cfg.customStylePrompt === "string") {
      setCustomStylePrompt(cfg.customStylePrompt);
    }
    if (typeof cfg.bgm === "string" && cfg.bgm.trim()) {
      setBgm(cfg.bgm.trim());
    }
  };

  useEffect(() => {
    let alive = true;
    const loader = loadConfig ?? fallbackLoadVideoConfig;
    void loader()
      .then((cfg) => {
        if (alive) applyConfig(cfg);
      })
      .catch(() => {
        if (alive) applyConfig(DEFAULT_VIDEO_CONFIG);
      });
    void sipApi
      .videoStyles()
      .then((res) => {
        if (!alive) return;
        if (Array.isArray(res?.styles) && res.styles.length > 0) setStylePresets(res.styles);
        if (Array.isArray(res?.bgms) && res.bgms.length > 0) setBgmPresets(res.bgms);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [loadConfig]);

  const handleSave = async () => {
    if (saving) return;
    setSaving(true);
    try {
      const saver = saveConfig ?? fallbackSaveVideoConfig;
      const saved = await saver({
        modelProvider: modelProvider || "follow_chat",
        model: model.trim(),
        aspectRatio,
        durationSec,
        resolution,
        fps,
        enableTts,
        showSubtitles,
        bilingualSubtitles,
        secondLang,
        strategy,
        styleId: styleId || "auto",
        customStylePrompt: customStylePrompt.trim(),
        bgm: bgm || "none",
      });
      applyConfig(saved);
      setSavedDone(true);
      window.setTimeout(() => setSavedDone(false), 2200);
      toast("AI 讲解视频配置已保存", "success");
    } catch (e) {
      toast(`保存视频配置失败：${(e as Error).message || "请求异常"}`, "error");
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="dd-ai-card" data-testid="settings-video-gen-card">
      <div className="dd-ai-card-head">
        <div className="dd-ai-card-title-row">
          <Clapperboard size={14.5} style={{ color: "var(--accent)" }} />
          <span className="dd-ai-card-title">AI 讲解视频生成（纯客户端 MP4）</span>
        </div>
        <span className="dd-ai-card-hint">
          HTML/SVG 自由创意舞台 · 原生硬件编码 · 可直接转发小红书/微信
        </span>
      </div>

      {/* 1. 创意导演与舞台模型 */}
      <div className="dd-mg-section">
        <span className="dd-mg-label">创意导演与舞台模型</span>
        <div className="dd-mg-row" data-testid="video-model-provider-list">
          <button
            type="button"
            data-testid="video-provider-follow_chat"
            className={`dd-mg-chip ${modelProvider === "follow_chat" ? "is-active" : ""}`}
            onClick={() => {
              setModelProvider("follow_chat");
              setModel("");
            }}
          >
            跟随当前对话模型 (默认)
          </button>

          {agents.map((ag) => {
            const active = modelProvider === ag.id;
            return (
              <button
                key={ag.id}
                type="button"
                data-testid={`video-provider-${ag.id}`}
                className={`dd-mg-chip ${active ? "is-active" : ""}`}
                onClick={() => {
                  setModelProvider(ag.id);
                  setModel(ag.defaultModel || "");
                }}
              >
                {ag.name.includes("CLI") ? ag.name : `${ag.name} · CLI`}
              </button>
            );
          })}

          {providers.map((p) => {
            const active = modelProvider === p.id;
            const ready = Boolean(p.ready || p.hasKey || p.freeNoKey);
            return (
              <button
                key={p.id}
                type="button"
                data-testid={`video-provider-${p.id}`}
                className={`dd-mg-chip ${active ? "is-active" : ""}`}
                onClick={() => {
                  setModelProvider(p.id);
                  setModel(p.model || "");
                }}
              >
                <span>{p.name}</span>
                {ready ? <Check size={11} style={{ color: "var(--accent-dot)" }} /> : null}
              </button>
            );
          })}
        </div>

        {modelProvider !== "follow_chat" ? (
          <div className="dd-mg-row" style={{ marginTop: 2 }}>
            <span className="dd-mg-sublabel">指定模型（可选）：</span>
            <input
              type="text"
              data-testid="video-model-override-input"
              value={model}
              onChange={(e) => setModel(e.target.value)}
              placeholder="留空则使用该服务默认模型"
              className="sip-input"
              style={{ height: 28, flex: 1, minWidth: 200, fontFamily: "var(--font-mono)" }}
            />
          </div>
        ) : null}
      </div>

      {/* 2. 默认画幅比例 + 时长 + 画质与帧率 */}
      <div className="dd-mg-section dd-mg-section-divider" style={{ gap: 12 }}>
        <div className="dd-mg-section">
          <span className="dd-mg-label">默认画幅比例</span>
          <div className="dd-mg-ratio-grid" data-testid="video-aspect-ratio-grid">
            {VIDEO_ASPECT_RATIOS.map((r) => {
              const active = aspectRatio === r.id;
              return (
                <button
                  key={r.id}
                  type="button"
                  data-testid={`video-ratio-${r.id}`}
                  className={`dd-mg-ratio-card ${active ? "is-active" : ""}`}
                  onClick={() => setAspectRatio(r.id)}
                >
                  <span className="dd-mg-ratio-title">{r.label}</span>
                  <span className="dd-mg-ratio-hint">{r.hint}</span>
                </button>
              );
            })}
          </div>
        </div>

        <div className="dd-mg-inline-groups">
          <div className="dd-mg-section">
            <span className="dd-mg-label">默认时长</span>
            <div className="dd-mg-row">
              {VIDEO_DURATION_PRESETS.map((d) => (
                <button
                  key={d.sec}
                  type="button"
                  data-testid={`video-duration-${d.sec}`}
                  className={`dd-mg-chip ${durationSec === d.sec ? "is-active" : ""}`}
                  onClick={() => setDurationSec(d.sec)}
                >
                  {d.label}
                </button>
              ))}
            </div>
          </div>

          <div className="dd-mg-section">
            <span className="dd-mg-label">画质与帧率</span>
            <div className="dd-mg-row">
              {(["720p", "1080p"] as const).map((q) => (
                <button
                  key={q}
                  type="button"
                  data-testid={`video-resolution-${q}`}
                  className={`dd-mg-chip ${resolution === q ? "is-active" : ""}`}
                  onClick={() => setResolution(q)}
                >
                  {q === "720p" ? "720p 极速" : "1080p 超清"}
                </button>
              ))}
              {([24, 30] as const).map((f) => (
                <button
                  key={f}
                  type="button"
                  data-testid={`video-fps-${f}`}
                  className={`dd-mg-chip ${fps === f ? "is-active" : ""}`}
                  onClick={() => setFps(f)}
                >
                  {f}fps
                </button>
              ))}
            </div>
          </div>
        </div>
      </div>

      {/* 3. 配音与双语字幕 */}
      <div className="dd-mg-section dd-mg-section-divider">
        <div className="dd-mg-row-between">
          <span
            className="dd-mg-label"
            style={{ display: "inline-flex", alignItems: "center", gap: 6 }}
          >
            <Volume2 size={13} style={{ color: "var(--accent)" }} />
            配音与双语字幕
          </span>
          <span className="dd-mg-sublabel">{localTtsLabel()} · 自动对齐每幕时长</span>
        </div>

        <div className="dd-mg-row" style={{ gap: 8 }}>
          <button
            type="button"
            data-testid="video-toggle-tts"
            className={`dd-mg-chip ${enableTts ? "is-active" : ""}`}
            onClick={() => setEnableTts((v) => !v)}
          >
            {enableTts ? "✓ 开启 TTS 配音" : "静音模式（仅动效+文字）"}
          </button>

          <button
            type="button"
            data-testid="video-toggle-subtitles"
            className={`dd-mg-chip ${showSubtitles ? "is-active" : ""}`}
            onClick={() => setShowSubtitles((v) => !v)}
          >
            {showSubtitles ? "✓ 显示字幕" : "隐藏字幕"}
          </button>

          {showSubtitles ? (
            <button
              type="button"
              data-testid="video-toggle-bilingual"
              className={`dd-mg-chip ${bilingualSubtitles ? "is-active" : ""}`}
              onClick={() => setBilingualSubtitles((v) => !v)}
            >
              {bilingualSubtitles ? "✓ 双语字幕" : "仅中文单语字幕"}
            </button>
          ) : null}

          {showSubtitles && bilingualSubtitles ? (
            <div className="dd-mg-row" style={{ gap: 4 }}>
              {VIDEO_SECOND_LANGS.map((lang) => (
                <button
                  key={lang.id}
                  type="button"
                  data-testid={`video-lang-${lang.id}`}
                  className={`dd-mg-chip dd-mg-chip--sm ${secondLang === lang.id ? "is-active" : ""}`}
                  onClick={() => setSecondLang(lang.id)}
                >
                  {lang.label}
                </button>
              ))}
            </div>
          ) : null}
        </div>
      </div>

      {/* 4. 默认创意与叙事策略 */}
      <div className="dd-mg-section dd-mg-section-divider">
        <span className="dd-mg-label">
          默认创意与叙事策略（每次自动规避最近 5 条重复套路）
        </span>
        <div className="dd-mg-row" data-testid="video-strategy-list">
          {VIDEO_STRATEGIES.map((st) => (
            <button
              key={st.id}
              type="button"
              data-testid={`video-strategy-${st.id}`}
              title={st.desc}
              className={`dd-mg-chip ${strategy === st.id ? "is-active" : ""}`}
              onClick={() => setStrategy(st.id)}
            >
              {st.label}
            </button>
          ))}
        </div>
      </div>

      {/* 5. 默认视觉风格（12 套原创预设）+ 自定义风格提示词 */}
      <div className="dd-mg-section dd-mg-section-divider">
        <span
          className="dd-mg-label"
          style={{ display: "inline-flex", alignItems: "center", gap: 6 }}
        >
          <Palette size={13} style={{ color: "var(--accent)" }} />
          默认视觉风格（12 套原创预设）
        </span>
        <div className="dd-mg-row" data-testid="video-style-preset-list">
          <button
            type="button"
            data-testid="video-style-auto"
            className={`dd-mg-chip ${styleId === "auto" ? "is-active" : ""}`}
            onClick={() => setStyleId("auto")}
          >
            自动匹配
          </button>
          {stylePresets.map((st) => (
            <button
              key={st.id}
              type="button"
              data-testid={`video-style-${st.id}`}
              title={st.description || st.tagline || st.name}
              className={`dd-mg-chip ${styleId === st.id ? "is-active" : ""}`}
              onClick={() => {
                setStyleId(st.id);
                if (!customStylePrompt.trim() && (st.prompt || st.defaultPrompt)) {
                  setCustomStylePrompt(st.prompt || st.defaultPrompt || "");
                }
              }}
            >
              {st.name || st.label}
            </button>
          ))}
        </div>
        <textarea
          rows={2}
          data-testid="video-custom-style-prompt-input"
          className="dd-vg-style-textarea"
          value={customStylePrompt}
          onChange={(e) => setCustomStylePrompt(e.target.value)}
          placeholder="可选：自定义默认风格提示词（留空则使用所选预设的默认导演风格）"
        />
      </div>

      {/* 6. 氛围背景音（BGM） */}
      <div className="dd-mg-section dd-mg-section-divider">
        <span
          className="dd-mg-label"
          style={{ display: "inline-flex", alignItems: "center", gap: 6 }}
        >
          <Music size={13} style={{ color: "var(--accent)" }} />
          默认氛围背景音（纯客户端合成 · 自动人声闪避）
        </span>
        <div className="dd-mg-row" data-testid="video-bgm-list">
          {bgmPresets.map((b) => (
            <button
              key={b.id}
              type="button"
              data-testid={`video-bgm-${b.id}`}
              title={b.description || b.name}
              className={`dd-mg-chip ${bgm === b.id ? "is-active" : ""}`}
              onClick={() => setBgm(b.id)}
            >
              {b.name || b.label}
            </button>
          ))}
        </div>
      </div>

      {/* 保存按钮 */}
      <div className="dd-mg-row" style={{ justifyContent: "flex-end", paddingTop: 2 }}>
        <Button
          size="sm"
          variant="primary"
          data-testid="video-config-save-btn"
          loading={saving}
          icon={savedDone ? <Check size={12.5} /> : undefined}
          onClick={() => void handleSave()}
        >
          {savedDone ? "已保存视频配置" : "保存视频配置"}
        </Button>
      </div>
    </div>
  );
}

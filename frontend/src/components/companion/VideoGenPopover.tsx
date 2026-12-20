import { Clapperboard, Music, Palette, Play, X } from "lucide-react";
import React, { useEffect, useState } from "react";
import {
  MOCK_VIDEO_BGMS,
  MOCK_VIDEO_STYLES,
  sipApi,
  type VideoBgmPreset,
  type VideoStylePreset,
} from "../../api/sipApi";
import { Button } from "../common";
import {
  VIDEO_ASPECT_RATIOS,
  VIDEO_DURATION_PRESETS,
  VIDEO_STRATEGIES,
  type VideoGenQuickOptions,
} from "./mediaGenTypes";
import "./mediaGen.css";

export interface VideoGenPopoverProps {
  options: VideoGenQuickOptions;
  onChange: (patch: Partial<VideoGenQuickOptions>) => void;
  onGenerate: () => void;
  onClose: () => void;
  busy?: boolean;
}

export function VideoGenPopover({
  options,
  onChange,
  onGenerate,
  onClose,
  busy = false,
}: VideoGenPopoverProps) {
  const [styles, setStyles] = useState<VideoStylePreset[]>(MOCK_VIDEO_STYLES);
  const [bgms, setBgms] = useState<VideoBgmPreset[]>(MOCK_VIDEO_BGMS);

  useEffect(() => {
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
  }, []);

  const currentStyleId = options.styleId || "auto";
  const currentBgm = options.bgm || "none";
  const selectedPreset = styles.find((s) => s.id === currentStyleId);

  return (
    <div className="dd-vg-popover" data-testid="video-gen-popover">
      <div className="dd-vg-popover-head">
        <span className="dd-vg-popover-title">
          <Clapperboard size={13.5} style={{ color: "var(--accent)" }} />
          生成讲解视频（快速配置）
        </span>
        <button
          type="button"
          aria-label="关闭快速配置"
          data-testid="video-popover-close"
          className="dd-vg-close-btn"
          onClick={onClose}
        >
          <X size={13.5} />
        </button>
      </div>

      {/* 画幅比例 */}
      <div className="dd-mg-section" style={{ gap: 5 }}>
        <span className="dd-mg-sublabel">画幅比例</span>
        <div className="dd-mg-row" style={{ gap: 5 }}>
          {VIDEO_ASPECT_RATIOS.map((r) => (
            <button
              key={r.id}
              type="button"
              data-testid={`video-popover-ratio-${r.id}`}
              className={`dd-mg-chip dd-mg-chip--sm ${options.aspectRatio === r.id ? "is-active" : ""}`}
              onClick={() => onChange({ aspectRatio: r.id })}
            >
              {r.label}
            </button>
          ))}
        </div>
      </div>

      {/* 时长 + 配音 + 双语 */}
      <div className="dd-mg-row" style={{ gap: 5 }}>
        {VIDEO_DURATION_PRESETS.map((d) => (
          <button
            key={d.sec}
            type="button"
            data-testid={`video-popover-duration-${d.sec}`}
            className={`dd-mg-chip dd-mg-chip--sm ${options.durationSec === d.sec ? "is-active" : ""}`}
            onClick={() => onChange({ durationSec: d.sec })}
          >
            {d.label}
          </button>
        ))}

        <button
          type="button"
          data-testid="video-popover-tts"
          className={`dd-mg-chip dd-mg-chip--sm ${options.enableTts ? "is-active" : ""}`}
          onClick={() => onChange({ enableTts: !options.enableTts })}
        >
          {options.enableTts ? "✓ 配音" : "静音"}
        </button>

        <button
          type="button"
          data-testid="video-popover-bilingual"
          className={`dd-mg-chip dd-mg-chip--sm ${options.bilingualSubtitles ? "is-active" : ""}`}
          onClick={() =>
            onChange({
              showSubtitles: true,
              bilingualSubtitles: !options.bilingualSubtitles,
            })
          }
        >
          {options.bilingualSubtitles ? "✓ 双语字幕" : "单语字幕"}
        </button>
      </div>

      {/* 12 套原创视觉风格 + 自定义风格提示词 */}
      <div className="dd-mg-section" style={{ gap: 5 }}>
        <span className="dd-mg-sublabel" style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
          <Palette size={11.5} style={{ color: "var(--accent)" }} />
          视觉风格（12 套原创预设）
        </span>
        <div className="dd-vg-style-grid" data-testid="video-popover-style-list">
          <button
            type="button"
            data-testid="video-popover-style-auto"
            className={`dd-mg-chip dd-mg-chip--sm ${currentStyleId === "auto" ? "is-active" : ""}`}
            title="根据课程内容自动匹配最合适视觉风格"
            onClick={() => onChange({ styleId: "auto" })}
          >
            自动匹配
          </button>
          {styles.map((st) => (
            <button
              key={st.id}
              type="button"
              data-testid={`video-popover-style-${st.id}`}
              className={`dd-mg-chip dd-mg-chip--sm ${currentStyleId === st.id ? "is-active" : ""}`}
              title={st.description || st.tagline || st.name}
              onClick={() => {
                const defaultPrompt = st.prompt || st.defaultPrompt || "";
                onChange({
                  styleId: st.id,
                  customStylePrompt: options.customStylePrompt?.trim()
                    ? options.customStylePrompt
                    : defaultPrompt,
                });
              }}
            >
              {st.name || st.label}
            </button>
          ))}
        </div>
        <textarea
          rows={2}
          data-testid="video-popover-custom-style-input"
          value={options.customStylePrompt || ""}
          onChange={(e) => onChange({ customStylePrompt: e.target.value })}
          placeholder={
            selectedPreset?.prompt ||
            selectedPreset?.description ||
            "可选：自定义风格提示词（如材质、光线、节奏偏好，留空遵循所选风格）"
          }
          className="dd-vg-style-textarea"
        />
      </div>

      {/* 氛围 BGM */}
      <div className="dd-mg-section" style={{ gap: 5 }}>
        <span className="dd-mg-sublabel" style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
          <Music size={11.5} style={{ color: "var(--accent)" }} />
          氛围背景音（自动人声闪避）
        </span>
        <div className="dd-mg-row" style={{ gap: 5 }} data-testid="video-popover-bgm-list">
          {bgms.map((b) => (
            <button
              key={b.id}
              type="button"
              data-testid={`video-popover-bgm-${b.id}`}
              title={b.description || b.name}
              className={`dd-mg-chip dd-mg-chip--sm ${currentBgm === b.id ? "is-active" : ""}`}
              onClick={() => onChange({ bgm: b.id })}
            >
              {b.name || b.label}
            </button>
          ))}
        </div>
      </div>

      {/* 叙事策略 + 可选创意想法 */}
      <div className="dd-mg-section" style={{ gap: 6 }}>
        <div className="dd-mg-row" style={{ gap: 5 }}>
          {VIDEO_STRATEGIES.map((st) => (
            <button
              key={st.id}
              type="button"
              data-testid={`video-popover-strategy-${st.id}`}
              className={`dd-mg-chip dd-mg-chip--sm ${options.strategy === st.id ? "is-active" : ""}`}
              onClick={() => onChange({ strategy: st.id })}
            >
              {st.label}
            </button>
          ))}
        </div>

        <input
          type="text"
          data-testid="video-popover-prompt-input"
          value={options.promptHint}
          onChange={(e) => onChange({ promptHint: e.target.value })}
          placeholder="可选：一句话创意或侧重点（留空按当前内容自动导演）"
          className="sip-input"
          style={{ height: 28, fontSize: 11.5 }}
        />
      </div>

      <div className="dd-mg-row-between">
        <span className="dd-mg-sublabel" style={{ fontSize: 10.5 }}>
          自动融合原文事实 · 纯客户端输出标准 MP4
        </span>
        <Button
          size="sm"
          variant="primary"
          data-testid="video-popover-start-btn"
          loading={busy}
          icon={<Play size={11.5} />}
          onClick={onGenerate}
        >
          开始生成
        </Button>
      </div>
    </div>
  );
}

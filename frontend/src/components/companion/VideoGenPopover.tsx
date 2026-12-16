import { Clapperboard, Play, X } from "lucide-react";
import React from "react";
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

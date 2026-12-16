import {
  Check,
  Loader2,
  Pause,
  Play,
  RotateCcw,
  RotateCw,
  SkipForward,
  X,
} from "lucide-react";
import React, { useEffect, useRef, useState } from "react";
import { fmtDuration } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { isSameTrack, PLAYER_RATES, usePlayerStore } from "../../stores/player";
import { SeekBar } from "./SeekBar";
import "./player.css";

/**
 * 全局底部迷你播放条（CONTRACT §5：切讲与跨视图漫游时持久驻留不断播）。
 */
export function MiniPlayer() {
  const lesson = usePlayerStore((s) => s.lesson);
  const playing = usePlayerStore((s) => s.playing);
  const loading = usePlayerStore((s) => s.loading);
  const currentTime = usePlayerStore((s) => s.currentTime);
  const duration = usePlayerStore((s) => s.duration);
  const rate = usePlayerStore((s) => s.rate);
  const queue = usePlayerStore((s) => s.queue);
  const readingTrack = usePlayerStore((s) => s.readingTrack);
  const loadLesson = usePlayerStore((s) => s.loadLesson);

  const toggle = usePlayerStore((s) => s.toggle);
  const seek = usePlayerStore((s) => s.seek);
  const skip = usePlayerStore((s) => s.skip);
  const setRate = usePlayerStore((s) => s.setRate);
  const playNext = usePlayerStore((s) => s.playNext);
  const close = usePlayerStore((s) => s.close);

  const route = useAppStore((s) => s.route);
  const navigate = useAppStore((s) => s.navigate);

  const [previewSec, setPreviewSec] = useState<number | null>(null);
  const [rateOpen, setRateOpen] = useState(false);
  const hostRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!rateOpen) return;
    const onDown = (e: MouseEvent) => {
      if (!hostRef.current?.contains(e.target as Node)) setRateOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [rateOpen]);

  if (!lesson) return null;

  // 若用户正在阅读该讲，且未开始播放且进度为 0，隐藏底部条避免与顶部伴听卡视觉重复；一旦播放过或切到别处则始终驻留
  const readingActive = route.view === "lesson" && Boolean(readingTrack);
  const onSameLesson = readingActive
    ? isSameTrack(readingTrack, lesson)
    : route.view === "lesson" && route.enid === lesson.enid && route.kind === lesson.kind;
  if (onSameLesson && !playing && currentTime <= 0) {
    return null;
  }
  // 正在阅读另一讲而播放器停在其他讲：明确标注（播放中 / 已暂停）并提供「切到本讲」
  const playingOther = readingActive && !onSameLesson && readingTrack !== null;

  const effDur = duration || lesson.duration || 0;
  const shownTime = previewSec ?? currentTime;

  return (
    <div ref={hostRef} className="dd-mini-player" data-testid="mini-player">
      <button
        type="button"
        className="dd-play-toggle"
        style={{ width: 30, height: 30 }}
        aria-label={playing ? "暂停" : "播放"}
        onClick={toggle}
      >
        {loading ? (
          <Loader2 size={14} style={{ animation: "sip-spin 0.9s linear infinite" }} />
        ) : playing ? (
          <Pause size={14} />
        ) : (
          <Play size={14} style={{ marginLeft: 1 }} />
        )}
      </button>

      <button
        type="button"
        className="dd-mini-info"
        title="点击回到正在播放的单讲"
        onClick={() =>
          navigate({
            view: "lesson",
            kind: lesson.kind,
            enid: lesson.enid,
            productEnid: lesson.productEnid,
          })
        }
      >
        <span className="dd-mini-title">
          {playingOther ? (
            <span className="dd-mini-other-tag" data-testid="mini-player-other-tag">
              {playing || loading ? "正在播放：其他讲" : "上次播放：其他讲"}
            </span>
          ) : null}
          {lesson.title}
        </span>
        <span className="dd-mini-sub">
          {lesson.productTitle}
          {lesson.author ? ` · ${lesson.author}` : ""}
        </span>
      </button>

      {playingOther && readingTrack ? (
        <button
          type="button"
          data-testid="mini-player-switch-btn"
          className="sip-btn sip-btn--secondary sip-btn--sm"
          title={`切换为正在阅读的：${readingTrack.title}`}
          onClick={() => loadLesson(readingTrack, { autoPlay: true })}
        >
          切到本讲
        </button>
      ) : null}

      <div className="dd-player-controls">
        <button
          type="button"
          className="sip-btn sip-btn--ghost sip-btn--icon"
          title="后退 15 秒"
          aria-label="后退 15 秒"
          onClick={() => skip(-15)}
        >
          <RotateCcw size={14} />
        </button>
        <button
          type="button"
          className="sip-btn sip-btn--ghost sip-btn--icon"
          title="前进 15 秒"
          aria-label="前进 15 秒"
          onClick={() => skip(15)}
        >
          <RotateCw size={14} />
        </button>
        {queue.length > 0 ? (
          <button
            type="button"
            className="sip-btn sip-btn--ghost sip-btn--icon"
            title={`下一讲：${queue[0].title}`}
            aria-label="下一讲"
            onClick={playNext}
          >
            <SkipForward size={14} />
          </button>
        ) : null}
      </div>

      <div className="dd-mini-progress">
        <span className="dd-player-time">{fmtDuration(shownTime)}</span>
        <div style={{ flex: 1 }}>
          <SeekBar currentTime={currentTime} duration={effDur} onSeek={seek} onPreview={setPreviewSec} />
        </div>
        <span className="dd-player-time">{fmtDuration(effDur)}</span>
      </div>

      <div className="dd-player-menu-wrap">
        <button
          type="button"
          className="sip-btn sip-btn--secondary sip-btn--sm dd-rate-btn"
          title="播放倍速"
          onClick={() => setRateOpen((v) => !v)}
        >
          {rate}×
        </button>
        {rateOpen ? (
          <div className="dd-player-menu is-up" role="menu">
            {[...PLAYER_RATES].reverse().map((r) => (
              <button
                key={r}
                type="button"
                className={`dd-player-menu-item ${rate === r ? "is-active" : ""}`}
                onClick={() => {
                  setRate(r);
                  setRateOpen(false);
                }}
              >
                <span>{r === 1 ? "1.0× 正常" : `${r}×`}</span>
                {rate === r ? <Check size={13} /> : null}
              </button>
            ))}
          </div>
        ) : null}
      </div>

      <button
        type="button"
        className="sip-btn sip-btn--ghost sip-btn--icon"
        title="关闭播放条"
        aria-label="关闭播放条"
        onClick={close}
      >
        <X size={14} />
      </button>
    </div>
  );
}

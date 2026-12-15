import React, { useRef, useState } from "react";

export interface SeekBarProps {
  currentTime: number;
  duration: number;
  onSeek: (sec: number) => void;
  onPreview?: (sec: number | null) => void;
  ariaLabel?: string;
}

/**
 * 进度拖动条（移植自 Sip PlaybackControls.tsx SeekBar：拖动中实时预览，松手定位一次）。
 */
export function SeekBar({ currentTime, duration, onSeek, onPreview, ariaLabel = "播放进度" }: SeekBarProps) {
  const barRef = useRef<HTMLDivElement | null>(null);
  const [dragRatio, setDragRatio] = useState<number | null>(null);

  const safeDur = duration > 0 ? duration : 0;
  const liveRatio = safeDur > 0 ? Math.min(1, Math.max(0, currentTime / safeDur)) : 0;
  const shownRatio = dragRatio ?? liveRatio;

  const calcRatio = (clientX: number): number => {
    const el = barRef.current;
    if (!el) return 0;
    const rect = el.getBoundingClientRect();
    if (rect.width <= 0) return 0;
    return Math.min(1, Math.max(0, (clientX - rect.left) / rect.width));
  };

  const onPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (safeDur <= 0) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    const r = calcRatio(e.clientX);
    setDragRatio(r);
    onPreview?.(r * safeDur);
  };

  const onPointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    if (dragRatio === null || safeDur <= 0) return;
    const r = calcRatio(e.clientX);
    setDragRatio(r);
    onPreview?.(r * safeDur);
  };

  const finish = (e: React.PointerEvent<HTMLDivElement>, commit: boolean) => {
    if (dragRatio === null) return;
    const r = calcRatio(e.clientX);
    setDragRatio(null);
    onPreview?.(null);
    if (commit && safeDur > 0) {
      onSeek(r * safeDur);
    }
  };

  return (
    <div
      ref={barRef}
      role="slider"
      tabIndex={0}
      aria-label={ariaLabel}
      aria-valuemin={0}
      aria-valuemax={Math.floor(safeDur)}
      aria-valuenow={Math.floor(shownRatio * safeDur)}
      className={`dd-seek ${dragRatio !== null ? "is-dragging" : ""}`}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={(e) => finish(e, true)}
      onPointerCancel={(e) => finish(e, false)}
      onKeyDown={(e) => {
        if (e.key === "ArrowRight") {
          e.preventDefault();
          onSeek(Math.min(safeDur, currentTime + 5));
        } else if (e.key === "ArrowLeft") {
          e.preventDefault();
          onSeek(Math.max(0, currentTime - 5));
        }
      }}
    >
      <div className="dd-seek-track">
        <div className="dd-seek-fill" style={{ width: `${shownRatio * 100}%` }} />
      </div>
      <div className="dd-seek-thumb" style={{ left: `${shownRatio * 100}%` }} />
    </div>
  );
}

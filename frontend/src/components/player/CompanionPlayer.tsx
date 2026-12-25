import Hls from "hls.js";
import {
  Check,
  ListMusic,
  ListPlus,
  Loader2,
  Maximize2,
  Moon,
  Pause,
  Play,
  RotateCcw,
  RotateCw,
  Subtitles,
  Trash2,
  Volume2,
  VolumeX,
  X,
} from "lucide-react";
import React, { useEffect, useMemo, useRef, useState } from "react";
import { api, apiUrl, fmtDuration, imgUrl, type LessonDetail } from "../../api/client";
import { useAppStore } from "../../stores/app";
import {
  PLAYER_RATES,
  trackFromDetail,
  usePlayerStore,
  type SleepOption,
} from "../../stores/player";
import { SeekBar } from "./SeekBar";
import { cacheLessonBlocks, CaptureMomentControl } from "./MiniPlayer";
import { findActiveCueIndex, parseVtt, type VttCue } from "./vtt";
import "./player.css";

const SLEEP_CHOICES: { value: SleepOption; label: string }[] = [
  { value: null, label: "关闭定时" },
  { value: 15, label: "15 分钟" },
  { value: 30, label: "30 分钟" },
  { value: 45, label: "45 分钟" },
  { value: 60, label: "60 分钟" },
  { value: "end", label: "播完本讲" },
];

export function CompanionPlayer({ detail }: { detail: LessonDetail }) {
  const track = useMemo(() => trackFromDetail(detail), [detail]);
  const lesson = usePlayerStore((s) => s.lesson);
  const playing = usePlayerStore((s) => s.playing);
  const loading = usePlayerStore((s) => s.loading);
  const currentTime = usePlayerStore((s) => s.currentTime);
  const duration = usePlayerStore((s) => s.duration);
  const rate = usePlayerStore((s) => s.rate);
  const muted = usePlayerStore((s) => s.muted);
  const queue = usePlayerStore((s) => s.queue);
  const sleepMode = usePlayerStore((s) => s.sleepMode);
  const sleepRemainingSec = usePlayerStore((s) => s.sleepRemainingSec);
  const error = usePlayerStore((s) => s.error);

  const loadLesson = usePlayerStore((s) => s.loadLesson);
  const toggle = usePlayerStore((s) => s.toggle);
  const seek = usePlayerStore((s) => s.seek);
  const skip = usePlayerStore((s) => s.skip);
  const setRate = usePlayerStore((s) => s.setRate);
  const toggleMute = usePlayerStore((s) => s.toggleMute);
  const enqueue = usePlayerStore((s) => s.enqueue);
  const removeFromQueue = usePlayerStore((s) => s.removeFromQueue);
  const clearQueue = usePlayerStore((s) => s.clearQueue);
  const setSleep = usePlayerStore((s) => s.setSleep);

  const toast = useAppStore((s) => s.toast);

  const [previewSec, setPreviewSec] = useState<number | null>(null);
  const [openMenu, setOpenMenu] = useState<"rate" | "sleep" | null>(null);
  const [queueOpen, setQueueOpen] = useState(false);
  const cardRef = useRef<HTMLDivElement | null>(null);

  const isCurrent = Boolean(track && lesson && lesson.enid === track.enid && lesson.kind === track.kind);

  const syncReadingTrack = usePlayerStore((s) => s.syncReadingTrack);
  const clearReadingTrack = usePlayerStore((s) => s.clearReadingTrack);

  // 打开单讲时：全局播放器空闲或已暂停 → 切到本讲（只加载元数据与断点，不自动播放）；
  // 正在播放其他讲 → 不打断，仅登记正在阅读的这一讲，由播放条提示「切到本讲」
  useEffect(() => {
    if (!track) return;
    syncReadingTrack(track);
    return () => clearReadingTrack(track);
  }, [track, syncReadingTrack, clearReadingTrack]);

  // 缓存本讲正文块，供「此刻记一笔」在任意播放器按播放进度估算摘录
  useEffect(() => {
    if (detail.blocks?.length) {
      cacheLessonBlocks(detail.lesson.kind, detail.lesson.enid, detail.blocks);
    }
  }, [detail.lesson.kind, detail.lesson.enid, detail.blocks]);

  // 点击外部收起弹出菜单
  useEffect(() => {
    if (!openMenu) return;
    const onDown = (e: MouseEvent) => {
      if (!cardRef.current?.contains(e.target as Node)) setOpenMenu(null);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [openMenu]);

  const effectiveTime = isCurrent ? previewSec ?? currentTime : previewSec ?? (track?.resumePosition || 0);
  const effectiveDur = isCurrent ? duration || track?.duration || 0 : track?.duration || 0;

  const handlePrimaryPlay = () => {
    if (!track) return;
    if (isCurrent) {
      toggle();
    } else {
      loadLesson(track, { autoPlay: true });
    }
  };

  const handleSeek = (sec: number) => {
    if (!track) return;
    if (isCurrent) {
      seek(sec);
    } else {
      loadLesson(track, { autoPlay: true, startAt: sec });
    }
  };

  return (
    <>
      {detail.video?.src ? <LessonVideoCard detail={detail} /> : null}
      {track ? (
        <div ref={cardRef} className="dd-player-card" data-testid="companion-player">
          {!isCurrent && lesson && (playing || loading) ? (
            <div className="dd-player-other-bar" data-testid="companion-other-playing">
              <span className="dd-player-other-text" title={lesson.title}>
                正在播放：其他讲 ·《{lesson.title}》
              </span>
              <button
                type="button"
                data-testid="companion-switch-btn"
                className="sip-btn sip-btn--secondary sip-btn--sm"
                onClick={() => loadLesson(track, { autoPlay: true })}
              >
                切到本讲
              </button>
            </div>
          ) : null}
          <div className="dd-player-main">
            <button
              type="button"
              className="dd-play-toggle"
              aria-label={isCurrent && playing ? "暂停" : "播放"}
              data-testid="player-toggle"
              onClick={handlePrimaryPlay}
            >
              {isCurrent && loading ? (
                <Loader2 size={16} style={{ animation: "sip-spin 0.9s linear infinite" }} />
              ) : isCurrent && playing ? (
                <Pause size={16} />
              ) : (
                <Play size={16} style={{ marginLeft: 1 }} />
              )}
            </button>

            <div className="dd-player-center">
              <div className="dd-player-title-row">
                <span className="dd-player-title" title={track.title}>
                  {track.title}
                  {!isCurrent && (track.resumePosition || 0) > 5
                    ? ` · 上次听到 ${fmtDuration(track.resumePosition || 0)}`
                    : ""}
                  {isCurrent && error ? ` · ${error}` : ""}
                </span>
                <span className="dd-player-time">
                  {fmtDuration(effectiveTime)} / {fmtDuration(effectiveDur)}
                </span>
              </div>
              <SeekBar
                currentTime={isCurrent ? currentTime : track.resumePosition || 0}
                duration={effectiveDur}
                onSeek={handleSeek}
                onPreview={setPreviewSec}
              />
            </div>

            <div className="dd-player-controls">
              <button
                type="button"
                className="sip-btn sip-btn--ghost sip-btn--icon"
                title="后退 15 秒"
                aria-label="后退 15 秒"
                disabled={!isCurrent}
                onClick={() => skip(-15)}
              >
                <RotateCcw size={14} />
              </button>
              <button
                type="button"
                className="sip-btn sip-btn--ghost sip-btn--icon"
                title="前进 15 秒"
                aria-label="前进 15 秒"
                disabled={!isCurrent}
                onClick={() => skip(15)}
              >
                <RotateCw size={14} />
              </button>

              {/* 此刻记一笔 */}
              <CaptureMomentControl
                fallbackTrack={track}
                detailBlocks={detail.blocks}
                detailKey={`${detail.lesson.kind}:${detail.lesson.enid}`}
                shortcutPriority={2}
                popoverDirection="down"
                testId="companion-capture-btn"
              />

              {!isCurrent ? (
                <button
                  type="button"
                  className="sip-btn sip-btn--secondary sip-btn--sm"
                  title="加入待播队列"
                  onClick={() => {
                    const added = enqueue(track);
                    toast(added ? "已加入待播队列" : "已在待播队列中", "info");
                  }}
                >
                  <ListPlus size={13} />
                  待播
                </button>
              ) : null}

              {/* 倍速菜单 */}
              <div className="dd-player-menu-wrap">
                <button
                  type="button"
                  className="sip-btn sip-btn--secondary sip-btn--sm dd-rate-btn"
                  title="播放倍速"
                  data-testid="player-rate"
                  onClick={() => setOpenMenu((m) => (m === "rate" ? null : "rate"))}
                >
                  {rate}×
                </button>
                {openMenu === "rate" ? (
                  <div className="dd-player-menu" role="menu">
                    {[...PLAYER_RATES].reverse().map((r) => (
                      <button
                        key={r}
                        type="button"
                        className={`dd-player-menu-item ${rate === r ? "is-active" : ""}`}
                        onClick={() => {
                          setRate(r);
                          setOpenMenu(null);
                        }}
                      >
                        <span>{r === 1 ? "1.0× 正常" : `${r}×`}</span>
                        {rate === r ? <Check size={13} /> : null}
                      </button>
                    ))}
                  </div>
                ) : null}
              </div>

              {/* 睡眠定时 */}
              <div className="dd-player-menu-wrap">
                <button
                  type="button"
                  className={`sip-btn sip-btn--ghost ${sleepMode ? "is-active" : "sip-btn--icon"}`}
                  title="睡眠定时"
                  aria-label="睡眠定时"
                  onClick={() => setOpenMenu((m) => (m === "sleep" ? null : "sleep"))}
                >
                  <Moon size={14} />
                  {sleepMode === "end" ? (
                    <span style={{ fontSize: 11 }}>本讲</span>
                  ) : sleepMode ? (
                    <span style={{ fontSize: 11, fontFamily: "var(--font-mono)" }}>
                      {fmtDuration(sleepRemainingSec)}
                    </span>
                  ) : null}
                </button>
                {openMenu === "sleep" ? (
                  <div className="dd-player-menu" role="menu">
                    {SLEEP_CHOICES.map((opt) => (
                      <button
                        key={String(opt.value)}
                        type="button"
                        className={`dd-player-menu-item ${sleepMode === opt.value ? "is-active" : ""}`}
                        onClick={() => {
                          setSleep(opt.value);
                          setOpenMenu(null);
                        }}
                      >
                        <span>{opt.label}</span>
                        {sleepMode === opt.value ? <Check size={13} /> : null}
                      </button>
                    ))}
                  </div>
                ) : null}
              </div>

              {/* 静音 */}
              <button
                type="button"
                className="sip-btn sip-btn--ghost sip-btn--icon"
                title={muted ? "取消静音" : "静音"}
                aria-label={muted ? "取消静音" : "静音"}
                onClick={toggleMute}
              >
                {muted ? <VolumeX size={14} /> : <Volume2 size={14} />}
              </button>

              {/* 待播队列开关 */}
              <button
                type="button"
                className={`sip-btn sip-btn--ghost ${queueOpen ? "is-active" : ""} ${queue.length ? "" : "sip-btn--icon"}`}
                title="待播队列"
                aria-label="待播队列"
                onClick={() => setQueueOpen((v) => !v)}
              >
                <ListMusic size={14} />
                {queue.length > 0 ? <span style={{ fontSize: 11 }}>{queue.length}</span> : null}
              </button>
            </div>
          </div>

          {queueOpen ? (
            <div className="dd-queue-panel">
              <div className="dd-queue-head">
                <span>待播队列（{queue.length}）</span>
                <div style={{ display: "flex", gap: 6 }}>
                  {!isCurrent && !queue.some((q) => q.enid === track.enid) ? (
                    <button
                      type="button"
                      className="sip-btn sip-btn--ghost sip-btn--sm"
                      onClick={() => {
                        enqueue(track);
                        toast("已加入待播队列", "info");
                      }}
                    >
                      + 加入本讲
                    </button>
                  ) : null}
                  {queue.length > 0 ? (
                    <button type="button" className="sip-btn sip-btn--ghost sip-btn--sm" onClick={clearQueue}>
                      <Trash2 size={12} /> 清空
                    </button>
                  ) : null}
                </div>
              </div>
              {lesson ? (
                <div className="dd-queue-item is-current">
                  <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                    正在播放：{lesson.title}
                  </span>
                  <span style={{ fontFamily: "var(--font-mono)", fontSize: 11 }}>
                    {fmtDuration(duration || lesson.duration)}
                  </span>
                </div>
              ) : null}
              {queue.length === 0 ? (
                <div style={{ padding: "8px 4px", fontSize: 12, color: "var(--muted)" }}>
                  队列为空，浏览其他单讲时可点「待播」顺序收听。
                </div>
              ) : (
                queue.map((item) => (
                  <div key={`${item.kind}:${item.enid}`} className="dd-queue-item">
                    <button
                      type="button"
                      style={{
                        flex: 1,
                        minWidth: 0,
                        textAlign: "left",
                        overflow: "hidden",
                        textOverflow: "ellipsis",
                        whiteSpace: "nowrap",
                      }}
                      onClick={() => {
                        removeFromQueue(item.enid);
                        loadLesson(item, { autoPlay: true });
                      }}
                    >
                      {item.title}
                    </button>
                    <button
                      type="button"
                      className="sip-btn sip-btn--ghost sip-btn--icon"
                      style={{ width: 22, height: 22 }}
                      aria-label="移出队列"
                      onClick={() => removeFromQueue(item.enid)}
                    >
                      <X size={12} />
                    </button>
                  </div>
                ))
              )}
            </div>
          ) : null}
        </div>
      ) : null}
    </>
  );
}

// 每讲仅自动刷新一次播放签名，避免失效源反复请求上游
const autoRefreshedVideoKeys = new Set<string>();

/** 测试用：清空视频签名自愈记录 */
export function resetVideoHealCache() {
  autoRefreshedVideoKeys.clear();
}

/**
 * 视频播放与 VTT 字幕跟随（Sip DESIGN.md §频道与播客：点击暂停/播放、双击全屏、音频互斥、点字幕句定位）。
 */
export function LessonVideoCard({ detail }: { detail: LessonDetail }) {
  const video = detail.video;
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const stageRef = useRef<HTMLDivElement | null>(null);
  const [cues, setCues] = useState<VttCue[]>([]);
  const [currentTime, setCurrentTime] = useState(0);
  const [showTranscript, setShowTranscript] = useState(true);
  // 播放签名过期自愈：首次失败自动强制刷新一次单讲详情换取新签名，仍失败则展示手动重试
  const [overrideSrc, setOverrideSrc] = useState<string | null>(null);
  const [overrideCaption, setOverrideCaption] = useState<string | null>(null);
  const [reloadNonce, setReloadNonce] = useState(0);
  const [videoError, setVideoError] = useState<string | null>(null);
  const [refreshingVideo, setRefreshingVideo] = useState(false);
  const failureHandledRef = useRef(false);

  const healKey = `${detail.lesson.kind}:${detail.lesson.enid}`;
  const effectiveSrc = overrideSrc || video?.src || "";
  const effectiveCaption = overrideCaption ?? video?.caption;

  useEffect(() => {
    setOverrideSrc(null);
    setOverrideCaption(null);
    setVideoError(null);
    setRefreshingVideo(false);
  }, [detail.lesson.enid, video?.src]);

  const refreshVideoSource = async (): Promise<boolean> => {
    setRefreshingVideo(true);
    try {
      const fresh = await api.lesson(detail.lesson.kind, detail.lesson.enid, true);
      const freshSrc = fresh?.video?.src;
      if (!freshSrc) return false;
      setOverrideSrc(freshSrc);
      if (fresh.video?.caption && fresh.video.caption !== video?.caption) {
        setOverrideCaption(fresh.video.caption);
      }
      setReloadNonce((n) => n + 1);
      setVideoError(null);
      return true;
    } catch {
      return false;
    } finally {
      setRefreshingVideo(false);
    }
  };

  const handleVideoFailure = async () => {
    if (failureHandledRef.current) return;
    failureHandledRef.current = true;
    if (!autoRefreshedVideoKeys.has(healKey)) {
      autoRefreshedVideoKeys.add(healKey);
      if (await refreshVideoSource()) return;
    }
    setVideoError("视频加载失败，播放签名可能已过期");
  };
  const failureRef = useRef(handleVideoFailure);
  failureRef.current = handleVideoFailure;

  const handleManualRetry = async () => {
    if (!(await refreshVideoSource())) {
      setVideoError("视频加载失败，播放签名可能已过期");
    }
  };

  // 加载 VTT 字幕
  useEffect(() => {
    let cancelled = false;
    const captionUrl = effectiveCaption;
    if (!captionUrl) {
      setCues([]);
      return;
    }
    fetch(apiUrl(captionUrl))
      .then((r) => (r.ok ? r.text() : ""))
      .then((txt) => {
        if (!cancelled) setCues(parseVtt(txt));
      })
      .catch(() => {
        if (!cancelled) setCues([]);
      });
    return () => {
      cancelled = true;
    };
  }, [effectiveCaption]);

  // 挂载 HLS / 原生视频源 + 声音互斥
  useEffect(() => {
    const el = videoRef.current;
    const rawSrc = effectiveSrc;
    if (!el || !rawSrc) return;
    failureHandledRef.current = false;
    const url = apiUrl(rawSrc);
    let hls: Hls | null = null;
    const isHls = /\.m3u8(\?|#|$)/i.test(url) || /[?&]u=[^&]*\.m3u8/i.test(decodeURIComponent(url));
    const nativeHls = Boolean(el.canPlayType("application/vnd.apple.mpegurl"));

    if (isHls && !nativeHls && Hls.isSupported()) {
      hls = new Hls({ enableWorker: true });
      hls.on(Hls.Events.ERROR, (_evt, data) => {
        if (!data?.fatal) return;
        hls?.destroy();
        hls = null;
        void failureRef.current();
      });
      hls.loadSource(url);
      hls.attachMedia(el);
    } else {
      el.src = url;
    }

    const onAudioPlay = () => {
      if (!el.paused) el.pause();
    };
    window.addEventListener("dedao:audio-play", onAudioPlay);

    return () => {
      window.removeEventListener("dedao:audio-play", onAudioPlay);
      if (hls) hls.destroy();
    };
  }, [effectiveSrc, reloadNonce]);

  // 视频播放期间同样每 5s 存进度、每 15s 记脉冲
  useEffect(() => {
    const el = videoRef.current;
    if (!el) return;
    let secAcc = 0;
    let pulseAcc = 0;
    const timer = window.setInterval(() => {
      if (el.paused || el.ended) return;
      secAcc += 1;
      pulseAcc += 1;
      if (secAcc >= 5) {
        secAcc = 0;
        void api
          .saveProgress(detail.lesson.kind, detail.lesson.enid, {
            position: Math.floor(el.currentTime),
            duration: Math.floor(el.duration || detail.lesson.duration || 0),
          })
          .catch(() => {});
      }
      if (pulseAcc >= 15) {
        pulseAcc = 0;
        void api
          .pulse({
            productEnid: detail.productEnid,
            lessonEnid: detail.lesson.enid,
            modality: "listen",
            seconds: 15,
          })
          .catch(() => {});
      }
    }, 1000);
    return () => window.clearInterval(timer);
  }, [detail.lesson.enid, detail.lesson.kind, detail.lesson.duration, detail.productEnid]);

  if (!effectiveSrc) return null;

  const activeIdx = findActiveCueIndex(cues, currentTime);
  const activeCue = activeIdx >= 0 ? cues[activeIdx] : null;

  const toggleFullScreen = () => {
    const host = stageRef.current;
    if (!host) return;
    if (document.fullscreenElement) {
      void document.exitFullscreen().catch(() => {});
    } else {
      void host.requestFullscreen?.().catch(() => {});
    }
  };

  return (
    <div className="dd-video-card" data-testid="lesson-video">
      <div ref={stageRef} className="dd-video-stage" onDoubleClick={toggleFullScreen}>
        <video
          ref={videoRef}
          className="dd-video-el"
          controls
          playsInline
          poster={video?.cover ? imgUrl(video.cover) : undefined}
          data-testid="lesson-video-el"
          onPlay={() => usePlayerStore.getState().pause()}
          onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime)}
          onError={() => void failureRef.current()}
          onLoadedData={() => setVideoError(null)}
          onCanPlay={() => setVideoError(null)}
        />
        {videoError || refreshingVideo ? (
          <div className="dd-video-error" data-testid="video-error" role="alert">
            <span>{refreshingVideo ? "正在刷新视频源…" : videoError}</span>
            {!refreshingVideo ? (
              <button
                type="button"
                className="sip-btn sip-btn--secondary sip-btn--sm"
                data-testid="video-retry-btn"
                onClick={() => void handleManualRetry()}
              >
                <RotateCw size={13} /> 刷新视频源
              </button>
            ) : null}
          </div>
        ) : null}
        {activeCue ? (
          <div className="dd-vtt-overlay">
            <span className="dd-vtt-pill">{activeCue.text}</span>
          </div>
        ) : null}
      </div>

      {cues.length > 0 ? (
        <>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              padding: "6px 12px",
              borderTop: "1px solid var(--border)",
              fontSize: 12,
              color: "var(--muted)",
            }}
          >
            <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
              <Subtitles size={14} /> 同步字幕（{cues.length} 句，点击跳转）
            </span>
            <div style={{ display: "flex", gap: 4 }}>
              <button
                type="button"
                className="sip-btn sip-btn--ghost sip-btn--sm"
                onClick={() => setShowTranscript((v) => !v)}
              >
                {showTranscript ? "收起字幕" : "展开字幕"}
              </button>
              <button
                type="button"
                className="sip-btn sip-btn--ghost sip-btn--icon sip-btn--sm"
                title="全屏"
                onClick={toggleFullScreen}
              >
                <Maximize2 size={13} />
              </button>
            </div>
          </div>
          {showTranscript ? (
            <div className="dd-vtt-list">
              {cues.map((cue, idx) => (
                <button
                  key={cue.index}
                  type="button"
                  className={`dd-vtt-cue ${idx === activeIdx ? "is-active" : ""}`}
                  onClick={() => {
                    const el = videoRef.current;
                    if (!el) return;
                    el.currentTime = cue.start;
                    void el.play().catch(() => {});
                  }}
                >
                  <span className="dd-vtt-time">{fmtDuration(cue.start)}</span>
                  <span>{cue.text}</span>
                </button>
              ))}
            </div>
          ) : null}
        </>
      ) : null}
    </div>
  );
}

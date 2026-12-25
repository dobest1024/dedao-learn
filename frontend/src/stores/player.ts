/**
 * 全局伴听播放器状态与持久化音频引擎（CONTRACT §5）。
 * 单例 HTMLAudioElement + hls.js 驻留内存，保证切换单讲或离开阅读页时不断播。
 * - Safari / WKWebView 原生播放 m3u8，其他内核走 hls.js
 * - 每 5 秒持久化播放进度 saveProgress，打开时断点续播
 * - 收听时每 15 秒上报学习脉冲 api.pulse(modality: "listen")
 * - `?mock=1` 且无真实音频地址时采用合成时钟驱动，完整保留交互闭环
 */
import Hls from "hls.js";
import { create } from "zustand";
import { api, apiUrl, isMock, type LessonDetail, type LessonKind } from "../api/client";
import { useReaderBridge } from "../components/reader/bridge";

export const PLAYER_RATES = [0.75, 1, 1.25, 1.5, 1.75, 2, 2.5] as const;
export type SleepOption = null | 15 | 30 | 45 | 60 | "end";

export interface PlayerTrack {
  enid: string;
  kind: LessonKind;
  title: string;
  productEnid: string;
  productTitle: string;
  author?: string;
  src: string;
  duration: number;
  resumePosition?: number;
}

export function trackFromDetail(d: LessonDetail): PlayerTrack | null {
  const hasDirectAudio = Boolean(d.audio?.src);
  const hasCachedAudio = Boolean(d.lesson.audioCached);
  if (!hasDirectAudio && !hasCachedAudio) {
    // 纯视频课（无音频流且无离线 MP3）不伪造音频轨，避免出现「音频加载失败」；mock 模式保留合成音频演示
    if (!isMock || d.lesson.duration <= 0 || Boolean(d.video?.src)) return null;
  }
  const rawSrc = d.audio?.src || (!isMock ? api.lessonMediaUrl(d.lesson.kind, d.lesson.enid) : "");
  return {
    enid: d.lesson.enid,
    kind: d.lesson.kind,
    title: d.audio?.title || d.lesson.title,
    productEnid: d.productEnid,
    productTitle: d.productTitle,
    author: d.author,
    src: rawSrc,
    duration: d.audio?.duration || d.lesson.duration || 0,
    resumePosition: d.lesson.listenPosition || 0,
  };
}

export type ReadingSyncDecision = "load" | "same" | "keep";

/**
 * 打开单讲时全局播放器与正在阅读的这一讲如何同步：
 * - 播放器空闲 / 已暂停：切到本讲（加载元数据不自动播放，进度用本讲 listenPosition）→ "load"
 * - 已是本讲 → "same"
 * - 正在播放（或缓冲中）其他讲：保持播放不打断 → "keep"
 */
export function decideReadingSync(
  cur: Pick<PlayerTrack, "enid" | "kind"> | null,
  playing: boolean,
  loading: boolean,
  track: Pick<PlayerTrack, "enid" | "kind">,
): ReadingSyncDecision {
  if (!cur) return "load";
  if (cur.enid === track.enid && cur.kind === track.kind) return "same";
  if (playing || loading) return "keep";
  return "load";
}

export function isSameTrack(
  a: Pick<PlayerTrack, "enid" | "kind"> | null | undefined,
  b: Pick<PlayerTrack, "enid" | "kind"> | null | undefined,
): boolean {
  return Boolean(a && b && a.enid === b.enid && a.kind === b.kind);
}

function readSavedRate(): number {
  try {
    const v = Number(window.localStorage?.getItem("dedao-player-rate"));
    if (PLAYER_RATES.includes(v as (typeof PLAYER_RATES)[number])) return v;
  } catch {}
  return 1;
}

function persistRate(rate: number) {
  try {
    window.localStorage?.setItem("dedao-player-rate", String(rate));
  } catch {}
}

export interface PlayerState {
  lesson: PlayerTrack | null;
  /** 当前正在阅读的单讲音轨（阅读页挂载时登记，离开时清空），供播放条判断「正在播放其他讲」 */
  readingTrack: PlayerTrack | null;
  queue: PlayerTrack[];
  rate: number;
  currentTime: number;
  duration: number;
  playing: boolean;
  loading: boolean;
  muted: boolean;
  error: string | null;
  sleepMode: SleepOption;
  sleepUntil: number | null;
  sleepRemainingSec: number;

  // Actions
  /** 登记正在阅读的单讲并按 decideReadingSync 同步播放器（暂停/空闲时切曲目不自动播放；播放中不打断） */
  syncReadingTrack: (track: PlayerTrack) => ReadingSyncDecision;
  clearReadingTrack: (track?: Pick<PlayerTrack, "enid" | "kind">) => void;
  loadLesson: (track: PlayerTrack, opts?: { autoPlay?: boolean; startAt?: number }) => void;
  play: () => void;
  pause: () => void;
  toggle: () => void;
  seek: (sec: number) => void;
  skip: (deltaSec: number) => void;
  setRate: (rate: number) => void;
  toggleMute: () => void;
  enqueue: (track: PlayerTrack) => boolean;
  removeFromQueue: (enid: string) => void;
  clearQueue: () => void;
  playNext: () => void;
  setSleep: (opt: SleepOption) => void;
  close: () => void;
}

// ───────────────────── 单例音频宿主 ─────────────────────

let audioEl: HTMLAudioElement | null = null;
let hlsInstance: Hls | null = null;
let mockTimer: number | null = null;
let tickTimer: number | null = null;
let pendingSeek: number | null = null;
let hlsFallbackTried = false;

// 音频 CDN 签名 URL 过期无感自愈：记录已自动刷新过 1 次的单讲 key，严防死循环
const autoRefreshedAudioKeys = new Set<string>();
let autoRefreshingAudioKey: string | null = null;

export function resetPlayerAudioHealCache(): void {
  autoRefreshedAudioKeys.clear();
  autoRefreshingAudioKey = null;
}

export function getPlayerAudioElementForTest(): HTMLAudioElement | null {
  return audioEl;
}

let progressAccumSec = 0;
let pulseAccumSec = 0;
let lastTickAt = 0;

function stopMockClock() {
  if (mockTimer !== null && typeof window !== "undefined") {
    window.clearInterval(mockTimer);
    mockTimer = null;
  }
}

function destroyHls() {
  if (hlsInstance) {
    try {
      hlsInstance.destroy();
    } catch {}
    hlsInstance = null;
  }
}

function flushProgressNow(track: PlayerTrack | null, position: number, duration: number) {
  if (!track || position <= 0) return;
  void api
    .saveProgress(track.kind, track.enid, {
      position: Math.floor(position),
      duration: Math.floor(duration || track.duration || 0),
    })
    .catch(() => {});
}

function isSyntheticTrack(track: PlayerTrack | null): boolean {
  return Boolean(track && isMock && !track.src);
}

function looksLikeHls(url: string): boolean {
  return /\.m3u8(\?|#|$)/i.test(url) || /[?&]u=[^&]*\.m3u8/i.test(decodeURIComponent(url));
}

function canPlayNativeHls(el: HTMLAudioElement): boolean {
  const c1 = el.canPlayType("application/vnd.apple.mpegurl");
  const c2 = el.canPlayType("audio/mpegurl");
  return Boolean(c1 || c2);
}

export const usePlayerStore = create<PlayerState>((set, get) => {
  function ensureHeartbeat() {
    if (tickTimer !== null || typeof window === "undefined") return;
    lastTickAt = Date.now();
    tickTimer = window.setInterval(() => {
      const now = Date.now();
      const dt = Math.min(2.5, Math.max(0, (now - lastTickAt) / 1000));
      lastTickAt = now;

      const st = get();
      // 睡眠定时倒计时
      if (st.sleepUntil !== null) {
        const rem = Math.max(0, Math.ceil((st.sleepUntil - now) / 1000));
        if (rem <= 0) {
          get().pause();
          set({ sleepMode: null, sleepUntil: null, sleepRemainingSec: 0 });
          return;
        }
        if (rem !== st.sleepRemainingSec) {
          set({ sleepRemainingSec: rem });
        }
      }

      if (!st.playing || !st.lesson) return;
      progressAccumSec += dt;
      pulseAccumSec += dt;

      if (progressAccumSec >= 5) {
        progressAccumSec = 0;
        flushProgressNow(st.lesson, st.currentTime, st.duration);
      }
      if (pulseAccumSec >= 15) {
        pulseAccumSec -= 15;
        void api
          .pulse({
            productEnid: st.lesson.productEnid,
            lessonEnid: st.lesson.enid,
            modality: "listen",
            seconds: 15,
          })
          .catch(() => {});
      }
    }, 1000);
  }

  function handleTrackEnded() {
    const st = get();
    if (st.lesson) {
      flushProgressNow(st.lesson, st.duration || st.lesson.duration, st.duration || st.lesson.duration);
    }
    stopMockClock();
    if (st.sleepMode === "end") {
      set({ playing: false, sleepMode: null, sleepUntil: null, sleepRemainingSec: 0 });
      return;
    }
    if (st.queue.length > 0) {
      get().playNext();
    } else {
      set({ playing: false });
    }
  }

  function startMockClock() {
    stopMockClock();
    if (typeof window === "undefined") return;
    let prev = Date.now();
    mockTimer = window.setInterval(() => {
      const now = Date.now();
      const dt = Math.min(1, (now - prev) / 1000);
      prev = now;
      const st = get();
      if (!st.playing || !isSyntheticTrack(st.lesson)) {
        stopMockClock();
        return;
      }
      const dur = st.duration || st.lesson?.duration || 600;
      const next = st.currentTime + dt * st.rate;
      if (next >= dur) {
        set({ currentTime: dur });
        handleTrackEnded();
      } else {
        set({ currentTime: next });
      }
    }, 250);
  }

  function ensureAudio(): HTMLAudioElement | null {
    if (typeof window === "undefined") return null;
    ensureHeartbeat();
    if (audioEl) return audioEl;
    const el = new Audio();
    el.preload = "metadata";
    el.playbackRate = get().rate;
    el.muted = get().muted;

    el.addEventListener("loadedmetadata", () => {
      const dur = Number.isFinite(el.duration) && el.duration > 0 ? el.duration : get().lesson?.duration || 0;
      set({ duration: dur, loading: false });
      if (pendingSeek !== null) {
        const target = Math.max(0, dur > 0 ? Math.min(pendingSeek, Math.max(0, dur - 1)) : pendingSeek);
        pendingSeek = null;
        try {
          el.currentTime = target;
          set({ currentTime: target });
        } catch {}
      }
    });

    el.addEventListener("timeupdate", () => {
      if (isSyntheticTrack(get().lesson)) return;
      const dur = Number.isFinite(el.duration) && el.duration > 0 ? el.duration : get().duration;
      set({ currentTime: el.currentTime, duration: dur });
    });

    el.addEventListener("play", () => set({ playing: true, loading: false, error: null }));
    el.addEventListener("playing", () => set({ playing: true, loading: false, error: null }));
    el.addEventListener("waiting", () => set({ loading: true }));
    el.addEventListener("pause", () => {
      if (!el.ended) {
        set({ playing: false, loading: false });
        flushProgressNow(get().lesson, el.currentTime, get().duration);
      }
    });
    el.addEventListener("ended", () => handleTrackEnded());
    el.addEventListener("error", () => {
      const track = get().lesson;
      if (!track || isSyntheticTrack(track)) return;
      const wasPlaying = get().playing || get().loading;
      const resolved = apiUrl(track.src || api.lessonMediaUrl(track.kind, track.enid));
      // 若代理流 302 到 m3u8 且浏览器原生不支持 HLS，自动回退 hls.js 重试一次
      if (!hlsFallbackTried && !hlsInstance && Hls.isSupported() && !canPlayNativeHls(el)) {
        hlsFallbackTried = true;
        attachHlsSource(el, resolved, get().playing);
        return;
      }
      // 音频签名 URL 过期无感自愈（每讲限自动刷新 1 次）
      if (trySelfHealAudioUrl(track, wasPlaying)) {
        return;
      }
      set({ playing: false, loading: false, error: "音频加载失败" });
    });

    window.addEventListener("beforeunload", () => {
      const st = get();
      flushProgressNow(st.lesson, st.currentTime, st.duration);
    });

    audioEl = el;
    return el;
  }

  function trySelfHealAudioUrl(track: PlayerTrack, shouldAutoPlay: boolean): boolean {
    if (!track || isSyntheticTrack(track)) return false;
    const healKey = `${track.kind}:${track.enid}`;
    if (autoRefreshedAudioKeys.has(healKey) || autoRefreshingAudioKey === healKey) {
      return false;
    }
    autoRefreshedAudioKeys.add(healKey);
    autoRefreshingAudioKey = healKey;
    set({ loading: true, error: null });

    void api
      .lesson(track.kind, track.enid, true)
      .then((freshDetail) => {
        if (autoRefreshingAudioKey === healKey) autoRefreshingAudioKey = null;
        const cur = get().lesson;
        if (!cur || cur.enid !== track.enid || cur.kind !== track.kind) return;

        const freshTrack = trackFromDetail(freshDetail);
        const nextSrc =
          freshTrack?.src || api.lessonMediaUrl(freshDetail.lesson.kind, freshDetail.lesson.enid);
        if (!nextSrc) {
          set({ playing: false, loading: false, error: "音频加载失败" });
          return;
        }

        const bridge = useReaderBridge.getState();
        if (
          bridge.detail &&
          (bridge.detail.lesson.enid === track.enid ||
            bridge.detail.lesson.enid === freshDetail.lesson.enid)
        ) {
          bridge.setDetail(freshDetail, false);
        }

        const mergedTrack: PlayerTrack = {
          ...cur,
          ...(freshTrack || {}),
          enid: cur.enid,
          kind: cur.kind,
          src: nextSrc,
        };
        const el = ensureAudio();
        if (!el) return;
        destroyHls();
        hlsFallbackTried = false;
        const resumeSec = get().currentTime;
        pendingSeek = resumeSec > 0 ? resumeSec : null;
        set({ lesson: mergedTrack, loading: shouldAutoPlay, error: null });

        const resolvedUrl = apiUrl(nextSrc);
        if (looksLikeHls(resolvedUrl) && !canPlayNativeHls(el) && Hls.isSupported()) {
          attachHlsSource(el, resolvedUrl, shouldAutoPlay);
        } else {
          el.src = resolvedUrl;
          el.load();
          if (shouldAutoPlay) {
            void el.play().catch(() => set({ playing: false, loading: false }));
          } else {
            set({ loading: false });
          }
        }
      })
      .catch(() => {
        if (autoRefreshingAudioKey === healKey) autoRefreshingAudioKey = null;
        const cur = get().lesson;
        if (cur && cur.enid === track.enid && cur.kind === track.kind) {
          set({ playing: false, loading: false, error: "音频加载失败" });
        }
      });

    return true;
  }

  function attachHlsSource(el: HTMLAudioElement, url: string, autoPlay: boolean) {
    destroyHls();
    const hls = new Hls({ enableWorker: true });
    hlsInstance = hls;
    hls.loadSource(url);
    hls.attachMedia(el);
    hls.on(Hls.Events.MANIFEST_PARSED, () => {
      set({ loading: false });
      el.playbackRate = get().rate;
      if (pendingSeek !== null) {
        try {
          el.currentTime = pendingSeek;
          set({ currentTime: pendingSeek });
        } catch {}
        pendingSeek = null;
      }
      if (autoPlay) {
        void el.play().catch(() => set({ playing: false, loading: false }));
      }
    });
    hls.on(Hls.Events.ERROR, (_ev, data) => {
      if (data.fatal) {
        const track = get().lesson;
        const wasPlaying = get().playing || get().loading;
        if (track && trySelfHealAudioUrl(track, wasPlaying)) {
          return;
        }
        set({ playing: false, loading: false, error: "音频流解析失败" });
      }
    });
  }

  return {
    lesson: null,
    readingTrack: null,
    queue: [],
    rate: typeof window !== "undefined" ? readSavedRate() : 1,
    currentTime: 0,
    duration: 0,
    playing: false,
    loading: false,
    muted: false,
    error: null,
    sleepMode: null,
    sleepUntil: null,
    sleepRemainingSec: 0,

    syncReadingTrack: (track) => {
      const st = get();
      const decision = decideReadingSync(st.lesson, st.playing, st.loading, track);
      set({ readingTrack: track });
      if (decision === "load") {
        get().loadLesson(track, { autoPlay: false });
      }
      return decision;
    },

    clearReadingTrack: (track) => {
      const cur = get().readingTrack;
      if (!cur) return;
      if (track && !isSameTrack(cur, track)) return;
      set({ readingTrack: null });
    },

    loadLesson: (track, opts) => {
      const { lesson: cur, queue } = get();
      const remaining = queue.filter(q => q.enid !== track.enid || q.kind !== track.kind);
      if (remaining.length !== queue.length) set({ queue: remaining });
      const autoPlay = opts?.autoPlay ?? false;
      ensureHeartbeat();

      // 已是当前音轨：不重载不打断，仅按需定位或恢复播放
      if (cur && cur.enid === track.enid && cur.kind === track.kind) {
        set({ lesson: { ...cur, ...track } });
        if (typeof opts?.startAt === "number") {
          get().seek(opts.startAt);
        }
        if (autoPlay && !get().playing) {
          get().play();
        }
        return;
      }

      // 切换前保存上一讲进度
      if (cur) {
        flushProgressNow(cur, get().currentTime, get().duration);
      }

      stopMockClock();
      destroyHls();
      hlsFallbackTried = false;
      progressAccumSec = 0;
      pulseAccumSec = 0;

      const dur = track.duration || 0;
      const rawResume = opts?.startAt ?? track.resumePosition ?? 0;
      const startAt = dur > 0 && rawResume >= dur - 3 ? 0 : Math.max(0, rawResume);

      set({
        lesson: track,
        currentTime: startAt,
        duration: dur,
        playing: false,
        loading: Boolean(!isSyntheticTrack(track) && autoPlay),
        error: null,
      });

      // 视频互斥通知
      if (autoPlay && typeof window !== "undefined") {
        window.dispatchEvent(new CustomEvent("dedao:audio-play"));
      }

      if (isSyntheticTrack(track)) {
        if (autoPlay) {
          set({ playing: true, loading: false });
          startMockClock();
        }
        return;
      }

      const el = ensureAudio();
      if (!el) return;
      el.pause();
      el.playbackRate = get().rate;
      el.muted = get().muted;
      pendingSeek = startAt > 0 ? startAt : null;

      const url = apiUrl(track.src || api.lessonMediaUrl(track.kind, track.enid));
      if (looksLikeHls(url) && !canPlayNativeHls(el) && Hls.isSupported()) {
        attachHlsSource(el, url, autoPlay);
      } else {
        el.src = url;
        el.load();
        if (autoPlay) {
          void el.play().catch(() => set({ playing: false, loading: false }));
        }
      }
    },

    play: () => {
      const st = get();
      if (!st.lesson) return;
      if (typeof window !== "undefined") {
        window.dispatchEvent(new CustomEvent("dedao:audio-play"));
      }
      ensureHeartbeat();
      if (isSyntheticTrack(st.lesson)) {
        const dur = st.duration || st.lesson.duration || 600;
        if (st.currentTime >= dur - 0.5) set({ currentTime: 0 });
        set({ playing: true, loading: false, error: null });
        startMockClock();
        return;
      }
      const el = ensureAudio();
      if (!el) return;
      el.playbackRate = st.rate;
      set({ loading: true, error: null });
      void el.play().catch(() => set({ playing: false, loading: false }));
    },

    pause: () => {
      const st = get();
      stopMockClock();
      if (audioEl && !audioEl.paused) {
        audioEl.pause();
      }
      if (st.playing) {
        flushProgressNow(st.lesson, st.currentTime, st.duration);
      }
      set({ playing: false, loading: false });
    },

    toggle: () => {
      if (get().playing) get().pause();
      else get().play();
    },

    seek: (sec) => {
      const st = get();
      if (!st.lesson) return;
      const dur = st.duration || st.lesson.duration || 0;
      const clamped = dur > 0 ? Math.min(Math.max(0, sec), dur) : Math.max(0, sec);
      set({ currentTime: clamped });
      if (!isSyntheticTrack(st.lesson) && audioEl) {
        try {
          if (audioEl.readyState >= 1) {
            audioEl.currentTime = clamped;
          } else {
            pendingSeek = clamped;
          }
        } catch {
          pendingSeek = clamped;
        }
      }
      flushProgressNow(st.lesson, clamped, dur);
    },

    skip: (deltaSec) => {
      get().seek(get().currentTime + deltaSec);
    },

    setRate: (rate) => {
      persistRate(rate);
      set({ rate });
      if (audioEl) {
        audioEl.playbackRate = rate;
      }
    },

    toggleMute: () => {
      const next = !get().muted;
      set({ muted: next });
      if (audioEl) audioEl.muted = next;
    },

    enqueue: (track) => {
      const st = get();
      if (st.lesson?.enid === track.enid && st.lesson.kind === track.kind) return false;
      if (st.queue.some((q) => q.enid === track.enid && q.kind === track.kind)) {
        return false;
      }
      if (!st.lesson) {
        get().loadLesson(track, { autoPlay: false });
        return true;
      }
      set({ queue: [...st.queue, track] });
      return true;
    },

    removeFromQueue: (enid) => {
      set((s) => ({ queue: s.queue.filter((q) => q.enid !== enid) }));
    },

    clearQueue: () => set({ queue: [] }),

    playNext: () => {
      const [next, ...rest] = get().queue;
      if (!next) return;
      set({ queue: rest });
      get().loadLesson(next, { autoPlay: true });
    },

    setSleep: (opt) => {
      ensureHeartbeat();
      if (opt === null) {
        set({ sleepMode: null, sleepUntil: null, sleepRemainingSec: 0 });
      } else if (opt === "end") {
        set({ sleepMode: "end", sleepUntil: null, sleepRemainingSec: 0 });
      } else {
        const until = Date.now() + opt * 60 * 1000;
        set({ sleepMode: opt, sleepUntil: until, sleepRemainingSec: opt * 60 });
      }
    },

    close: () => {
      const st = get();
      flushProgressNow(st.lesson, st.currentTime, st.duration);
      stopMockClock();
      destroyHls();
      if (audioEl) {
        audioEl.pause();
        audioEl.removeAttribute("src");
        audioEl.load();
      }
      set({
        lesson: null,
        playing: false,
        loading: false,
        currentTime: 0,
        duration: 0,
        error: null,
        sleepMode: null,
        sleepUntil: null,
        sleepRemainingSec: 0,
      });
    },
  };
});

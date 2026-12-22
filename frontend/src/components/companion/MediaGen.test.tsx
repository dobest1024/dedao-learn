// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type LessonDetail } from "../../api/client";
import { useAiStore } from "../../stores/ai";
import { useAppStore } from "../../stores/app";
import { useReaderBridge } from "../reader/bridge";
import { SettingsImageGenCard } from "../settings/SettingsImageGenCard";
import { SettingsVideoGenCard } from "../settings/SettingsVideoGenCard";
import { AiImageArtifactCard } from "./AiImageArtifactCard";
import { AiVideoArtifactCard } from "./AiVideoArtifactCard";
import { CompanionPanel } from "./CompanionPanel";
import {
  DEFAULT_VIDEO_CONFIG,
  parseImageArtifactBlock,
  parseVideoArtifactBlock,
  serializeImageArtifactBlock,
  serializeVideoArtifactBlock,
  type AiImageArtifact,
  type AiImageConfig,
  type AiVideoConfig,
  type AiVideoJob,
  type VideoGenQuickOptions,
} from "./mediaGenTypes";
import { VideoGenPopover } from "./VideoGenPopover";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

let container: HTMLDivElement;
let root: Root;

beforeEach(() => {
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
});

afterEach(() => {
  act(() => {
    root.unmount();
  });
  container.remove();
});

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
}

describe("SettingsImageGenCard", () => {
  it("loads config, switches to custom provider, sets ratio and saves without leaking key", async () => {
    const initial: AiImageConfig = {
      provider: "auto",
      model: "",
      aspectRatio: "1:1",
      customBaseUrl: "",
      hasCustomKey: false,
      readyProviders: { seedream: true },
    };
    const loadConfig = vi.fn().mockResolvedValue(initial);
    const saveConfig = vi.fn().mockImplementation(async (patch) => ({
      ...initial,
      ...patch,
      hasCustomKey: Boolean(patch.customApiKey),
    }));

    await act(async () => {
      root.render(<SettingsImageGenCard loadConfig={loadConfig} saveConfig={saveConfig} />);
    });
    await flush();

    // Click custom provider chip
    const customChip = container.querySelector('[data-testid="image-provider-custom"]') as HTMLButtonElement;
    expect(customChip).toBeTruthy();
    await act(async () => {
      customChip.click();
    });

    // Base URL & API key inputs should appear
    const baseUrlInput = container.querySelector('[data-testid="image-custom-baseurl-input"]') as HTMLInputElement;
    const keyInput = container.querySelector('[data-testid="image-custom-apikey-input"]') as HTMLInputElement;
    const modelInput = container.querySelector('[data-testid="image-model-input"]') as HTMLInputElement;
    expect(baseUrlInput).toBeTruthy();
    expect(keyInput).toBeTruthy();

    await act(async () => {
      const setVal = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!;
      setVal.call(baseUrlInput, "https://jimeng.example/v1");
      baseUrlInput.dispatchEvent(new Event("input", { bubbles: true }));
      setVal.call(keyInput, "jm_secret_test");
      keyInput.dispatchEvent(new Event("input", { bubbles: true }));
      setVal.call(modelInput, "jimeng-5.0");
      modelInput.dispatchEvent(new Event("input", { bubbles: true }));
    });

    // Pick 3:4 aspect ratio
    const ratioBtn = container.querySelector('[data-testid="image-ratio-3:4"]') as HTMLButtonElement;
    await act(async () => {
      ratioBtn.click();
    });

    // Save
    const saveBtn = container.querySelector('[data-testid="image-config-save-btn"]') as HTMLButtonElement;
    await act(async () => {
      saveBtn.click();
    });
    await flush();

    expect(saveConfig).toHaveBeenCalledTimes(1);
    expect(saveConfig).toHaveBeenCalledWith(
      expect.objectContaining({
        provider: "custom",
        customBaseUrl: "https://jimeng.example/v1",
        customApiKey: "jm_secret_test",
        model: "jimeng-5.0",
        aspectRatio: "3:4",
      }),
    );

    // After save, write-only readonly mask should appear
    expect(container.querySelector('[data-testid="image-custom-key-saved"]')).toBeTruthy();
  });
});

describe("SettingsVideoGenCard", () => {
  it("loads config, updates video options including bilingual & strategy, and saves", async () => {
    useAiStore.setState({
      agents: [
        {
          id: "cli-codex",
          kind: "codex",
          name: "Codex CLI",
          binary: "/usr/local/bin/codex",
          version: "1.0.0",
          loginStatus: "ready",
          defaultModel: "gpt-5",
          models: [],
        },
      ],
      providers: [
        {
          id: "deepseek",
          name: "DeepSeek",
          protocol: "openai",
          isLocal: false,
          freeNoKey: false,
          baseUrl: "https://api.deepseek.com/v1",
          defaultBaseUrl: "https://api.deepseek.com/v1",
          model: "deepseek-chat",
          savedModels: ["deepseek-chat"],
          hasKey: true,
          ready: true,
        },
      ],
    });

    const loadConfig = vi.fn().mockResolvedValue(DEFAULT_VIDEO_CONFIG);
    const saveConfig = vi.fn().mockImplementation(async (patch: Partial<AiVideoConfig>) => ({
      ...DEFAULT_VIDEO_CONFIG,
      ...patch,
    }));

    await act(async () => {
      root.render(<SettingsVideoGenCard loadConfig={loadConfig} saveConfig={saveConfig} />);
    });
    await flush();

    await act(async () => {
      (container.querySelector('[data-testid="video-provider-cli-codex"]') as HTMLButtonElement).click();
      (container.querySelector('[data-testid="video-ratio-16:9"]') as HTMLButtonElement).click();
      (container.querySelector('[data-testid="video-duration-75"]') as HTMLButtonElement).click();
      (container.querySelector('[data-testid="video-resolution-1080p"]') as HTMLButtonElement).click();
      (container.querySelector('[data-testid="video-fps-30"]') as HTMLButtonElement).click();
      (container.querySelector('[data-testid="video-toggle-bilingual"]') as HTMLButtonElement).click();
      (container.querySelector('[data-testid="video-strategy-diagram"]') as HTMLButtonElement).click();
    });

    await act(async () => {
      (container.querySelector('[data-testid="video-lang-ja"]') as HTMLButtonElement).click();
    });

    await act(async () => {
      (container.querySelector('[data-testid="video-config-save-btn"]') as HTMLButtonElement).click();
    });
    await flush();

    expect(saveConfig).toHaveBeenCalledWith(
      expect.objectContaining({
        modelProvider: "cli-codex",
        aspectRatio: "16:9",
        durationSec: 75,
        resolution: "1080p",
        fps: 30,
        enableTts: true,
        showSubtitles: true,
        bilingualSubtitles: true,
        secondLang: "ja",
        strategy: "diagram",
      }),
    );
  });
});

describe("AiImageArtifactCard", () => {
  it("renders image artifact, opens lightbox, and supports save-as-note", async () => {
    const img: AiImageArtifact = {
      id: "img-1",
      url: "/api/ai/media/images/img-1.svg",
      title: "第一性原理概念图解",
      prompt: "画出第一性原理框架",
      aspectRatio: "3:4",
      isSvgFallback: true,
      provider: "auto",
      model: "svg-fallback",
    };
    const onSaveAsNote = vi.fn().mockResolvedValue(undefined);

    await act(async () => {
      root.render(<AiImageArtifactCard image={img} onSaveAsNote={onSaveAsNote} />);
    });

    expect(container.textContent).toContain("第一性原理概念图解");
    expect(container.textContent).toContain("SVG 图解");

    // Open lightbox
    await act(async () => {
      (container.querySelector('[data-testid="ai-image-preview-btn"]') as HTMLElement).click();
    });
    expect(document.body.querySelector('[data-testid="ai-image-lightbox"]')).toBeTruthy();

    // Close via Escape
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    });
    expect(document.body.querySelector('[data-testid="ai-image-lightbox"]')).toBeFalsy();

    // Save as note
    await act(async () => {
      (container.querySelector('[data-testid="ai-image-save-note-btn"]') as HTMLButtonElement).click();
    });
    await flush();
    expect(onSaveAsNote).toHaveBeenCalledWith(img);
    expect(container.textContent).toContain("已存为笔记");
  });
});

describe("AiVideoArtifactCard & VideoGenPopover", () => {
  it("renders in-progress 4-stage pipeline and allows cancel", async () => {
    const runningJob: AiVideoJob = {
      id: "vid-run-1",
      status: "rendering",
      progress: 64,
      stageLabel: "正在渲染第 3/5 幕舞台…",
      title: "宏观经济周期拆解",
      aspectRatio: "9:16",
      durationSec: 45,
    };
    const onCancel = vi.fn();

    await act(async () => {
      root.render(<AiVideoArtifactCard job={runningJob} onCancel={onCancel} />);
    });

    const stages = container.querySelector('[data-testid="ai-video-stages"]');
    expect(stages?.textContent).toContain("创意分镜");
    expect(stages?.textContent).toContain("语音合成");
    expect(stages?.textContent).toContain("舞台渲染");
    expect(stages?.textContent).toContain("硬件编码");
    expect(container.textContent).toContain("64%");

    await act(async () => {
      (container.querySelector('[data-testid="ai-video-cancel-btn"]') as HTMLButtonElement).click();
    });
    expect(onCancel).toHaveBeenCalledWith("vid-run-1");
  });

  it("renders completed MP4 player and toggles to interactive HTML stage", async () => {
    const doneJob: AiVideoJob = {
      id: "vid-done-1",
      status: "done",
      progress: 100,
      title: "为什么复利是世界第八大奇迹",
      strategyUsed: "contrast",
      aspectRatio: "9:16",
      durationSec: 45,
      videoUrl: "/api/ai/media/videos/vid-done-1.mp4",
      videoPath: "/tmp/vid-done-1.mp4",
      posterUrl: "/api/ai/media/videos/vid-done-1.png",
      previewHtmlUrl: "/api/ai/media/videos/vid-done-1.html",
      hasAudio: true,
      bilingual: true,
      fps: 24,
    };
    const onRegenerate = vi.fn();

    await act(async () => {
      root.render(<AiVideoArtifactCard job={doneJob} onRegenerate={onRegenerate} />);
    });

    const videoEl = container.querySelector('[data-testid="ai-video-player"]') as HTMLVideoElement;
    expect(videoEl).toBeTruthy();
    expect(videoEl.getAttribute("src")).toBe("/api/ai/media/videos/vid-done-1.mp4");

    // 仅检查切换和 iframe 地址，在离线 DOM 中避免实际请求预览页。
    container.remove();
    // Toggle to interactive HTML stage
    await act(async () => {
      (container.querySelector('[data-testid="ai-video-toggle-stage-btn"]') as HTMLButtonElement).click();
    });
    const iframe = container.querySelector('[data-testid="ai-video-stage-iframe"]') as HTMLIFrameElement;
    expect(iframe).toBeTruthy();
    expect(iframe.getAttribute("src")).toBe("/api/ai/media/videos/vid-done-1.html");

    // Regenerate
    await act(async () => {
      (container.querySelector('[data-testid="ai-video-regenerate-btn"]') as HTMLButtonElement).click();
    });
    expect(onRegenerate).toHaveBeenCalledWith(doneJob);
  });

  it("VideoGenPopover updates quick options and triggers generate", async () => {
    const opts: VideoGenQuickOptions = {
      aspectRatio: "9:16",
      durationSec: 45,
      enableTts: true,
      showSubtitles: true,
      bilingualSubtitles: false,
      secondLang: "en",
      strategy: "auto",
      promptHint: "",
    };
    const onChange = vi.fn();
    const onGenerate = vi.fn();
    const onClose = vi.fn();

    await act(async () => {
      root.render(
        <VideoGenPopover
          options={opts}
          onChange={onChange}
          onGenerate={onGenerate}
          onClose={onClose}
        />,
      );
    });

    await act(async () => {
      (container.querySelector('[data-testid="video-popover-ratio-3:4"]') as HTMLButtonElement).click();
      (container.querySelector('[data-testid="video-popover-start-btn"]') as HTMLButtonElement).click();
    });

    expect(onChange).toHaveBeenCalledWith({ aspectRatio: "3:4" });
    expect(onGenerate).toHaveBeenCalledTimes(1);
  });

  it("serializes and parses sip-image and sip-video artifact blocks", () => {
    const img: AiImageArtifact = {
      id: "i1",
      url: "/api/ai/media/images/i1.png",
      prompt: "test",
      aspectRatio: "16:9",
    };
    const imgMd = serializeImageArtifactBlock(img);
    const imgJson = imgMd.replace(/^```sip-image\n/, "").replace(/\n```$/, "");
    expect(parseImageArtifactBlock(imgJson)?.url).toBe(img.url);

    const vid: AiVideoJob = {
      id: "v1",
      status: "done",
      progress: 100,
      title: "Test Video",
      aspectRatio: "9:16",
      durationSec: 30,
      videoUrl: "/api/ai/media/videos/v1.mp4",
    };
    const vidMd = serializeVideoArtifactBlock(vid);
    const vidJson = vidMd.replace(/^```sip-video\n/, "").replace(/\n```$/, "");
    expect(parseVideoArtifactBlock(vidJson)?.videoUrl).toBe(vid.videoUrl);
  });
});

describe("CompanionPanel media generation integration", () => {
  const sampleDetail: LessonDetail = {
    lesson: {
      enid: "l-mg-1",
      kind: "course",
      title: "第一性原理与复利思维",
      summary: "",
      orderNum: 1,
      duration: 600,
      publishTime: 0,
      isRead: false,
      hasVideo: false,
      highlightCount: 0,
      audioCached: false,
      listenPosition: 0,
    },
    productEnid: "c-mg-1",
    productTitle: "思维模型 30 讲",
    author: "测试讲师",
    blocks: [{ type: "paragraph", text: "第一性原理要求我们回归事物最基本的条件，将其拆分成各要素进行解构分析。" }],
  };

  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it("triggers visual diagram generation from chat toolbar and renders AiImageArtifactCard", async () => {
    useAppStore.setState({ companionOpen: true, companionTab: "ai" });
    useReaderBridge.setState({ detail: sampleDetail, highlights: [] });
    vi.spyOn(useAiStore.getState(), "ensureLoaded").mockResolvedValue();

    const genImgSpy = vi.spyOn(api, "generateAiImage").mockResolvedValue({
      id: "img-int-1",
      url: "/api/ai/media/images/img-int-1.svg",
      mimeType: "image/svg+xml",
      title: "第一性原理概念图解",
      prompt: "为《第一性原理与复利思维》提炼一张核心逻辑与概念视觉图解",
      provider: "auto",
      model: "svg-fallback",
      aspectRatio: "1:1",
      isSvgFallback: true,
    });

    await act(async () => {
      root.render(<CompanionPanel />);
    });
    await flush();

    const imgBtn = container.querySelector('[data-testid="ai-gen-image-btn"]') as HTMLButtonElement;
    expect(imgBtn).toBeTruthy();

    await act(async () => {
      imgBtn.click();
    });
    await flush();

    expect(genImgSpy).toHaveBeenCalledTimes(1);
    expect(container.querySelector('[data-testid="ai-image-card-img-int-1"]')).toBeTruthy();
  });

  it("triggers explainer video generation, polls stages, and renders completed MP4 player", async () => {
    vi.useFakeTimers();
    useAppStore.setState({ companionOpen: true, companionTab: "ai" });
    useReaderBridge.setState({ detail: sampleDetail, highlights: [] });
    vi.spyOn(useAiStore.getState(), "ensureLoaded").mockResolvedValue();
    vi.spyOn(api, "aiVideoConfig").mockResolvedValue(DEFAULT_VIDEO_CONFIG);

    const startSpy = vi.spyOn(api, "generateAiVideo").mockResolvedValue({
      jobId: "vid-int-1",
      status: "queued",
      job: {
        id: "vid-int-1",
        status: "scripting",
        progress: 15,
        stageLabel: "正在构思创意分镜…",
        title: "第一性原理与复利思维",
        aspectRatio: "9:16",
        durationSec: 45,
      },
    });

    const pollSpy = vi
      .spyOn(api, "aiVideoJob")
      .mockResolvedValueOnce({
        id: "vid-int-1",
        status: "rendering",
        progress: 65,
        stageLabel: "正在渲染舞台画面…",
        title: "第一性原理与复利思维",
        aspectRatio: "9:16",
        durationSec: 45,
      })
      .mockResolvedValueOnce({
        id: "vid-int-1",
        status: "done",
        progress: 100,
        stageLabel: "已完成",
        title: "第一性原理与复利思维",
        strategyUsed: "diagram",
        aspectRatio: "9:16",
        durationSec: 45,
        videoUrl: "/api/ai/media/videos/vid-int-1.mp4",
        previewHtmlUrl: "/api/ai/media/videos/vid-int-1-stage.html",
        hasAudio: true,
        bilingualSubtitles: false,
        fps: 24,
      });

    await act(async () => {
      root.render(<CompanionPanel />);
    });
    await flush();

    // Open popover
    await act(async () => {
      (container.querySelector('[data-testid="ai-gen-video-btn"]') as HTMLButtonElement).click();
    });
    await flush();
    expect(container.querySelector('[data-testid="video-gen-popover"]')).toBeTruthy();

    // Start video generation
    await act(async () => {
      (container.querySelector('[data-testid="video-popover-start-btn"]') as HTMLButtonElement).click();
    });
    await flush();
    expect(startSpy).toHaveBeenCalledTimes(1);
    expect(container.querySelector('[data-testid="ai-video-progress-vid-int-1"]')).toBeTruthy();

    // First poll -> rendering
    await act(async () => {
      vi.advanceTimersByTime(850);
    });
    await flush();
    expect(pollSpy).toHaveBeenCalledTimes(1);
    expect(container.textContent).toContain("65%");

    // Second poll -> done -> MP4 player rendered
    await act(async () => {
      vi.advanceTimersByTime(850);
    });
    await flush();
    expect(pollSpy).toHaveBeenCalledTimes(2);
    const doneCard = container.querySelector('[data-testid="ai-video-card-vid-int-1"]');
    expect(doneCard).toBeTruthy();
    const videoEl = doneCard?.querySelector('[data-testid="ai-video-player"]') as HTMLVideoElement;
    expect(videoEl?.getAttribute("src")).toBe("/api/ai/media/videos/vid-int-1.mp4");
  });
});

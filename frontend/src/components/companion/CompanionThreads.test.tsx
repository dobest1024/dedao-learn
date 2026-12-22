// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  api,
  type AiThread,
  type BrainConnection,
  type LessonDetail,
} from "../../api/client";
import { createLearningSession, LearningSession } from "../../stores/learningSession";
import { useAiStore } from "../../stores/ai";
import { useAppStore } from "../../stores/app";
import { useReaderBridge } from "../reader/bridge";
import { CompanionPanel, type EbookCompanionContext } from "./CompanionPanel";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

let container: HTMLDivElement;
let root: Root;

function makeLessonDetail(enid: string, title = "复利与第一性原理"): LessonDetail {
  return {
    productEnid: "prod-1",
    productTitle: "底层逻辑课",
    author: "测试讲师",
    lesson: {
      id: 1,
      enid,
      kind: "course",
      title,
      duration: 600,
      hasAudio: false,
      hasArticle: true,
    },
    blocks: [{ type: "p", text: "这是一段用于伴读测试的正文内容。" }],
    audio: null,
    highlights: [],
  } as unknown as LessonDetail;
}

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
  });
}

function setTextareaValue(el: HTMLTextAreaElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!;
  setter.call(el, value);
  el.dispatchEvent(new Event("input", { bubbles: true }));
}

beforeEach(() => {
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);

  useAppStore.setState({
    companionOpen: true,
    companionTab: "ai",
    settings: { ai: { hasKey: true } } as unknown as ReturnType<typeof useAppStore.getState>["settings"],
  });
  vi.spyOn(useAiStore.getState(), "ensureLoaded").mockResolvedValue();
  vi.spyOn(api, "aiImageList").mockResolvedValue({ images: [] });
  vi.spyOn(api, "aiVideoList").mockResolvedValue({ videos: [] });
  vi.spyOn(api, "quickPrompts").mockResolvedValue({ prompts: [] });
  vi.spyOn(api, "brainConnections").mockResolvedValue({ connections: [] });
});

afterEach(() => {
  act(() => {
    root.unmount();
  });
  container.remove();
  vi.restoreAllMocks();
});

describe("CompanionPanel AI threads persistence & ebook connections", () => {
  it("rejects a truncated guide and accepts a complete retry", async () => {
    useAppStore.setState({ companionTab: "guide" });
    useReaderBridge.setState({ detail: makeLessonDetail("guide-cut"), highlights: [] });
    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
    const response = (body: string) => new Response(body, { headers: { "Content-Type": "text/event-stream" } });
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(response('data: {"delta":"半截导读"}\n\n'))
      .mockResolvedValueOnce(response('data: {"delta":"完整导读"}\n\ndata: {"done":true}\n\n'));
    await act(async () => root.render(<CompanionPanel />));
    const generate = () => container.querySelector<HTMLButtonElement>('[data-testid="generate-ai-guide"]')!;
    await act(async () => generate().click());
    await flush();
    expect(container.textContent).not.toContain("半截导读");
    expect(container.textContent).toContain("提前中断");
    await act(async () => generate().click());
    await flush();
    expect(container.textContent).toContain("完整导读");
  });

  it("restores drafts on reopening the panel but isolates the next account", async () => {
    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
    useReaderBridge.setState({ detail: makeLessonDetail("shared"), highlights: [] });
    const session = createLearningSession();
    const renderPanel = async (value: typeof session) => {
      await act(async () => root.render(
        <LearningSession.Provider value={value}><CompanionPanel /></LearningSession.Provider>,
      ));
      return container.querySelector<HTMLTextAreaElement>('[data-testid="ai-chat-input"]')!;
    };
    const input = await renderPanel(session);
    await act(async () => setTextareaValue(input, "我的问题"));
    await act(async () => root.render(null));
    expect((await renderPanel(session)).value).toBe("我的问题");
    await act(async () => root.render(null));
    expect((await renderPanel(createLearningSession())).value).toBe("");
  });

  it("keeps unsent questions per lesson and clears only the current new conversation", async () => {
    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
    const switchTo = async (id: string) => {
      await act(async () => {
        useReaderBridge.setState({ detail: makeLessonDetail(id), highlights: [] });
        root.render(<CompanionPanel />);
      });
      return container.querySelector<HTMLTextAreaElement>('[data-testid="ai-chat-input"]')!;
    };
    const a = await switchTo("draft-a");
    await act(async () => setTextareaValue(a, "问题 A"));
    const b = await switchTo("draft-b");
    expect(b.value).toBe("");
    await act(async () => setTextareaValue(b, "问题 B"));
    expect((await switchTo("draft-a")).value).toBe("问题 A");
    await act(async () => container.querySelector<HTMLButtonElement>('[data-testid="ai-new-thread-btn"]')!.click());
    expect((await switchTo("draft-b")).value).toBe("问题 B");
    expect((await switchTo("draft-a")).value).toBe("");
  });

  it("survives malformed media and retries without losing the current question", async () => {
    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
    vi.mocked(api.aiImageList).mockResolvedValueOnce({ images: [null as never] });
    vi.mocked(api.aiVideoList).mockRejectedValueOnce(new Error("offline"));
    useReaderBridge.setState({ detail: makeLessonDetail("retry"), highlights: [] });
    await act(async () => root.render(<CompanionPanel />));
    const input = container.querySelector<HTMLTextAreaElement>('[data-testid="ai-chat-input"]')!;
    await act(async () => setTextareaValue(input, "保留"));
    const retry = Array.from(container.querySelectorAll("button")).find(b => b.textContent?.includes("媒体历史加载失败"));
    await act(async () => retry!.click());
    expect(container.textContent).not.toContain("媒体历史加载失败");
    expect(input.value).toBe("保留");
    expect(api.aiVideoList).toHaveBeenCalledTimes(2);
  });

  it("discards late media history and restores the original lesson's images and video", async () => {
    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
    const images = [{ id: "old", title: "原讲图解", prompt: "test", aspectRatio: "1:1" as const, url: "/api/ai/media/images/img-old.svg" }];
    let resolve!: () => void;
    vi.mocked(api.aiImageList)
      .mockImplementationOnce(() => new Promise(done => { resolve = () => done({ images }); }))
      .mockImplementation(async key => ({ images: key === "course:media-a" ? images : [] }));
    vi.mocked(api.aiVideoList).mockImplementation(async key => ({ videos: key === "course:media-a" ? [{
      id: "old", status: "done", progress: 100, title: "原讲视频", aspectRatio: "16:9", durationSec: 10,
    }] : [] }));
    const switchTo = async (id: string) => {
      await act(async () => {
        useReaderBridge.setState({ detail: makeLessonDetail(id), highlights: [] });
        root.render(<CompanionPanel />);
      });
      await flush();
    };
    await switchTo("media-a");
    await switchTo("media-b");
    await act(async () => resolve());
    expect(container.textContent).not.toContain("原讲图解");
    expect(container.querySelector('[data-testid="ai-video-card-old"]')).toBeNull();
    await switchTo("media-a");
    const toggle = container.querySelector<HTMLButtonElement>('[data-testid="ai-media-history"]')!;
    await act(async () => toggle.click());
    expect(container.textContent).toContain("原讲图解");
    expect(container.querySelector('[data-testid="ai-video-card-old"]')).toBeTruthy();
    expect(container.querySelector('[data-testid="ai-chat-list"]')?.textContent).not.toContain("原讲图解");
    await act(async () => container.querySelector<HTMLButtonElement>('[data-testid="ai-new-thread-btn"]')!.click());
    expect(container.textContent).not.toContain("原讲图解");
    expect(container.querySelector('[data-testid="ai-video-card-old"]')).toBeNull();
    await act(async () => toggle.click());
    expect(container.textContent).toContain("原讲图解");
  });

  it("loads the most recent persisted thread on open and supports switching/deleting in history popover", async () => {
    const lessonEnid = "lesson-load-1";
    useReaderBridge.setState({ detail: makeLessonDetail(lessonEnid), highlights: [] });

    const threadLatest: AiThread = {
      id: "th-latest",
      kind: "lesson",
      targetKey: `course:${lessonEnid}`,
      title: "核心论点是什么？",
      messages: [
        { role: "user", content: "核心论点是什么？" },
        { role: "assistant", content: "核心论点是长期主义与复利效应。" },
      ],
      citations: [],
      productEnids: ["prod-1"],
      createdAt: 1700000100,
      updatedAt: 1700000200,
    };
    const threadOlder: AiThread = {
      id: "th-older",
      kind: "lesson",
      targetKey: `course:${lessonEnid}`,
      title: "有哪些反常识洞察？",
      messages: [
        { role: "user", content: "有哪些反常识洞察？" },
        { role: "assistant", content: "慢就是快。" },
      ],
      citations: [],
      productEnids: ["prod-1"],
      createdAt: 1700000000,
      updatedAt: 1700000050,
    };

    const listSpy = vi
      .spyOn(api, "aiThreads")
      .mockResolvedValue({ threads: [threadLatest, threadOlder] });
    const delSpy = vi.spyOn(api, "deleteAiThread").mockResolvedValue({ deleted: true });

    await act(async () => {
      root.render(<CompanionPanel />);
    });
    await flush();

    expect(listSpy).toHaveBeenCalledWith({
      kind: "lesson",
      targetKey: `course:${lessonEnid}`,
      limit: 20,
    });
    expect(container.textContent).toContain("核心论点是长期主义与复利效应。");

    // Open history popover and switch to older thread
    const historyBtn = container.querySelector('[data-testid="ai-thread-history-btn"]') as HTMLButtonElement;
    expect(historyBtn).toBeTruthy();
    await act(async () => {
      historyBtn.click();
    });
    await flush();

    expect(container.querySelector('[data-testid="ai-thread-history-popover"]')).toBeTruthy();
    const olderItem = container.querySelector('[data-testid="ai-thread-item-th-older"]') as HTMLElement;
    expect(olderItem).toBeTruthy();
    await act(async () => {
      olderItem.click();
    });
    await flush();
    expect(container.textContent).toContain("慢就是快。");

    // Re-open history popover and delete older thread (currently active)
    await act(async () => {
      historyBtn.click();
    });
    await flush();
    const delBtn = container.querySelector('[data-testid="ai-thread-delete-th-older"]') as HTMLButtonElement;
    await act(async () => {
      delBtn.click();
    });
    await flush();

    expect(delSpy).toHaveBeenCalledWith("th-older");
    expect(container.querySelector('[data-testid="ai-thread-item-th-older"]')).toBeNull();
  });

  it("never attaches a delayed first save to a new conversation in the same lesson", async () => {
    useReaderBridge.setState({ detail: makeLessonDetail("delayed-save"), highlights: [] });
    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
    vi.spyOn(api, "aiChat").mockResolvedValue("回答");
    let finish!: (v: AiThread) => void;
    const create = vi.spyOn(api, "saveAiThread")
      .mockImplementationOnce(() => new Promise<AiThread>((resolve) => { finish = resolve; }))
      .mockResolvedValue({ id: "second", title: "第二问" } as AiThread);
    const update = vi.spyOn(api, "updateAiThread").mockResolvedValue({ id: "first" } as AiThread);
    await act(async () => root.render(<CompanionPanel />));
    const send = async (text: string) => {
      await act(async () => setTextareaValue(container.querySelector<HTMLTextAreaElement>('[data-testid="ai-chat-input"]')!, text));
      await act(async () => container.querySelector<HTMLButtonElement>('[data-testid="ai-chat-send"]')!.click());
    };
    await send("第一问");
    expect(create).toHaveBeenCalledTimes(1);
    await act(async () => container.querySelector<HTMLButtonElement>('[data-testid="ai-new-thread-btn"]')!.click());
    await act(async () => finish({ id: "first", title: "第一问" } as AiThread));
    await send("第二问");
    expect(update).not.toHaveBeenCalled();
    expect(create).toHaveBeenCalledTimes(2);
    expect(create.mock.calls[1][0].messages?.map(m => m.content)).toEqual(["第二问", "回答"]);
  });

  it("calls saveAiThread after first reply and updateAiThread on subsequent reply", async () => {
    const lessonEnid = "lesson-save-2";
    useReaderBridge.setState({ detail: makeLessonDetail(lessonEnid), highlights: [] });

    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
    vi.spyOn(api, "aiChat")
      .mockResolvedValueOnce("第一轮回答内容")
      .mockResolvedValueOnce("第二轮追问回答");

    const saveSpy = vi.spyOn(api, "saveAiThread").mockResolvedValue({
      id: "th-new-1",
      kind: "lesson",
      targetKey: `course:${lessonEnid}`,
      title: "第一轮问题",
      messages: [
        { role: "user", content: "第一轮问题" },
        { role: "assistant", content: "第一轮回答内容" },
      ],
      citations: [],
      productEnids: ["prod-1"],
      createdAt: 1700001000,
      updatedAt: 1700001000,
    });
    const updateSpy = vi.spyOn(api, "updateAiThread").mockResolvedValue({
      id: "th-new-1",
      kind: "lesson",
      targetKey: `course:${lessonEnid}`,
      title: "第一轮问题",
      messages: [
        { role: "user", content: "第一轮问题" },
        { role: "assistant", content: "第一轮回答内容" },
        { role: "user", content: "继续展开讲讲" },
        { role: "assistant", content: "第二轮追问回答" },
      ],
      citations: [],
      productEnids: ["prod-1"],
      createdAt: 1700001000,
      updatedAt: 1700001100,
    });

    await act(async () => {
      root.render(<CompanionPanel />);
    });
    await flush();

    const input = container.querySelector('[data-testid="ai-chat-input"]') as HTMLTextAreaElement;
    const sendBtn = container.querySelector('[data-testid="ai-chat-send"]') as HTMLButtonElement;

    // First turn -> saveAiThread
    await act(async () => {
      setTextareaValue(input, "第一轮问题");
    });
    await act(async () => {
      sendBtn.click();
    });
    await flush();

    expect(saveSpy).toHaveBeenCalledTimes(1);
    expect(saveSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        kind: "lesson",
        targetKey: `course:${lessonEnid}`,
        title: "第一轮问题",
        productEnids: ["prod-1"],
        messages: [
          { role: "user", content: "第一轮问题" },
          { role: "assistant", content: "第一轮回答内容" },
        ],
      }),
    );

    // Second turn -> updateAiThread
    await act(async () => {
      setTextareaValue(input, "继续展开讲讲");
    });
    await act(async () => {
      sendBtn.click();
    });
    await flush();

    expect(updateSpy).toHaveBeenCalledTimes(1);
    expect(updateSpy).toHaveBeenCalledWith(
      "th-new-1",
      expect.objectContaining({
        productEnids: ["prod-1"],
        messages: expect.arrayContaining([
          { role: "user", content: "继续展开讲讲" },
          { role: "assistant", content: "第二轮追问回答" },
        ]),
      }),
    );
  });

  it("clears turns and detaches thread when clicking 新对话", async () => {
    const lessonEnid = "lesson-clear-3";
    useReaderBridge.setState({ detail: makeLessonDetail(lessonEnid), highlights: [] });

    vi.spyOn(api, "aiThreads").mockResolvedValue({
      threads: [
        {
          id: "th-existing",
          kind: "lesson",
          targetKey: `course:${lessonEnid}`,
          title: "旧会话",
          messages: [
            { role: "user", content: "旧问题" },
            { role: "assistant", content: "旧回答" },
          ],
          citations: [],
          productEnids: ["prod-1"],
          createdAt: 1700000000,
          updatedAt: 1700000000,
        },
      ],
    });

    await act(async () => {
      root.render(<CompanionPanel />);
    });
    await flush();

    expect(container.textContent).toContain("旧回答");
    expect(container.querySelectorAll('[data-testid^="ai-chat-turn-"]').length).toBe(2);

    const newBtn = container.querySelector('[data-testid="ai-new-thread-btn"]') as HTMLButtonElement;
    expect(newBtn).toBeTruthy();
    await act(async () => {
      newBtn.click();
    });
    await flush();

    expect(container.querySelectorAll('[data-testid^="ai-chat-turn-"]').length).toBe(0);
    expect(container.querySelector('[data-testid="ai-quick-prompts"]')).toBeTruthy();
  });

  it("navigates to ebookReader with chapterId for ebook connections and without chapterId for ebook_note", async () => {
    const lessonEnid = "lesson-conn-4";
    useReaderBridge.setState({ detail: makeLessonDetail(lessonEnid), highlights: [] });

    const navSpy = vi.fn();
    useAppStore.setState({ navigate: navSpy });

    const ebookConn: BrainConnection = {
      id: "conn-eb-1",
      kind: "ebook",
      productEnid: "book-enid-99",
      productTitle: "思考，快与慢",
      lessonKind: "ebook",
      lessonEnid: "chap-07",
      lessonTitle: "第七章：锚定效应",
      blockIndex: 0,
      quote: "人们在做判断时会不自觉地受到初始数字的影响。",
      score: 0.92,
      matchedTerms: ["锚定效应"],
    };
    const ebookNoteConn: BrainConnection = {
      id: "conn-ebnote-2",
      kind: "ebook_note",
      productEnid: "book-enid-88",
      productTitle: "原则",
      lessonKind: "ebook",
      lessonEnid: "",
      lessonTitle: "生活原则",
      blockIndex: -1,
      quote: "痛苦 + 反思 = 进步。",
      score: 0.85,
      matchedTerms: ["反思"],
    };

    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
    vi.spyOn(api, "brainConnections").mockResolvedValue({
      connections: [ebookConn, ebookNoteConn],
    });

    await act(async () => {
      root.render(<CompanionPanel />);
    });
    await flush();

    const card = container.querySelector('[data-testid="companion-connections-card"]');
    expect(card).toBeTruthy();
    expect(card?.textContent).toContain("思考，快与慢 · 第七章：锚定效应");
    expect(card?.textContent).toContain("人们在做判断时会不自觉地受到初始数字的影响。");

    // Click ebook chapter connection -> navigates with chapterId
    const ebBtn = container.querySelector('[data-testid="companion-connection-conn-eb-1"]') as HTMLButtonElement;
    expect(ebBtn).toBeTruthy();
    await act(async () => {
      ebBtn.click();
    });
    expect(navSpy).toHaveBeenCalledWith({
      view: "ebookReader",
      enid: "book-enid-99",
      chapterId: "chap-07",
    });

    // Click ebook_note connection (no chapterId) -> navigates with only enid
    const noteBtn = container.querySelector('[data-testid="companion-connection-conn-ebnote-2"]') as HTMLButtonElement;
    expect(noteBtn).toBeTruthy();
    await act(async () => {
      noteBtn.click();
    });
    expect(navSpy).toHaveBeenCalledWith({
      view: "ebookReader",
      enid: "book-enid-88",
    });
  });

  it("uses kind='ebook' and ebook targetKey when mounted with ebookContext", async () => {
    const ebookCtx: EbookCompanionContext = {
      enid: "eb-book-7",
      bookTitle: "穷查理宝典",
      author: "查理·芒格",
      chapterId: "ch-3",
      chapterTitle: "第三讲：多元思维模型",
      chapterIndex: 2,
      contextText: "你需要拥有多元思维模型。",
    };
    const listSpy = vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });

    await act(async () => {
      root.render(<CompanionPanel ebookContext={ebookCtx} />);
    });
    await flush();

    expect(listSpy).toHaveBeenCalledWith({
      kind: "ebook",
      targetKey: "ebook:eb-book-7:ch-3",
      limit: 20,
    });
  });

  it("toggles companionOpen repeatedly without violating Rules of Hooks", async () => {
    useAppStore.setState({ companionOpen: false, toasts: [] });
    useReaderBridge.setState({ detail: makeLessonDetail("hooks-toggle-1"), highlights: [] });
    vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });

    await act(async () => {
      root.render(<CompanionPanel />);
    });
    expect(container.querySelector('[data-testid="companion-panel"]')).toBeNull();

    await act(async () => {
      useAppStore.getState().setCompanionOpen(true);
    });
    await flush();
    expect(container.querySelector('[data-testid="companion-panel"]')).toBeTruthy();

    await act(async () => {
      useAppStore.getState().setCompanionOpen(false);
    });
    expect(container.querySelector('[data-testid="companion-panel"]')).toBeNull();

    await act(async () => {
      useAppStore.getState().setCompanionOpen(true);
    });
    await flush();
    expect(container.querySelector('[data-testid="companion-panel"]')).toBeTruthy();
  });

  it("toasts completion for resumed background video jobs and cross-conversation diagrams", async () => {
    vi.useFakeTimers();
    try {
      useAppStore.setState({ companionOpen: true, companionTab: "ai", toasts: [] });
      useReaderBridge.setState({ detail: makeLessonDetail("bg-media-1"), highlights: [] });
      vi.spyOn(api, "aiThreads").mockResolvedValue({ threads: [] });
      vi.mocked(api.aiVideoList).mockResolvedValue({
        videos: [
          {
            id: "vid-resume-1",
            status: "rendering",
            progress: 70,
            stageLabel: "渲染中",
            title: "复利后台视频",
            aspectRatio: "16:9",
            durationSec: 30,
          },
        ],
      });
      vi.spyOn(api, "aiVideoJob").mockResolvedValue({
        id: "vid-resume-1",
        status: "done",
        progress: 100,
        stageLabel: "已完成",
        title: "复利后台视频",
        aspectRatio: "16:9",
        durationSec: 30,
        videoUrl: "/api/ai/media/videos/vid-resume-1.mp4",
      });

      let resolveImg!: (v: Awaited<ReturnType<typeof api.generateAiImage>>) => void;
      vi.spyOn(api, "generateAiImage").mockImplementation(
        () => new Promise((resolve) => { resolveImg = resolve; }),
      );

      await act(async () => {
        root.render(<CompanionPanel />);
      });
      await flush();

      // 1) Resumed background video completes -> success toast even though conversation is undefined
      await act(async () => {
        vi.advanceTimersByTime(850);
      });
      await flush();
      expect(
        useAppStore
          .getState()
          .toasts.some((t) => t.kind === "success" && t.message === "视频讲解已生成，可在「图解与视频」查看"),
      ).toBe(true);
      expect(container.querySelector('[data-testid="ai-media-history"]')?.textContent).toContain("（1）");

      // 2) Start diagram generation, click 新对话 before it resolves -> success toast & media history updated, turns untouched
      useAppStore.setState({ toasts: [] });
      await act(async () => {
        container.querySelector<HTMLButtonElement>('[data-testid="ai-gen-image-btn"]')!.click();
      });
      await act(async () => {
        container.querySelector<HTMLButtonElement>('[data-testid="ai-new-thread-btn"]')!.click();
      });
      await act(async () => {
        resolveImg({
          id: "img-cross-1",
          url: "/api/ai/media/images/img-cross-1.svg",
          mimeType: "image/svg+xml",
          title: "跨会话图解",
          prompt: "test",
          provider: "auto",
          model: "svg-fallback",
          aspectRatio: "1:1",
          isSvgFallback: true,
        });
      });
      await flush();

      expect(
        useAppStore
          .getState()
          .toasts.some((t) => t.kind === "success" && t.message === "视觉图解已生成，可在「图解与视频」查看"),
      ).toBe(true);
      expect(container.querySelector('[data-testid="ai-media-history"]')?.textContent).toContain("（2）");
      expect(container.querySelectorAll('[data-testid^="ai-chat-turn-"]').length).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });
});

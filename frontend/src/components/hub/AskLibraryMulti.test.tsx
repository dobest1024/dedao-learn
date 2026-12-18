// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AiThread, BrainAskHandlers, BrainAskReq, Category, Product } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { AskLibraryView } from "./AskLibraryView";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

let container: HTMLDivElement;
let root: Root;

beforeEach(() => {
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
  useAppStore.setState({ route: { view: "askLibrary" } });
});

afterEach(() => {
  act(() => {
    root.unmount();
  });
  container.remove();
  vi.restoreAllMocks();
});

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await new Promise((r) => setTimeout(r, 10));
  });
}

function setInputValue(el: HTMLInputElement, val: string) {
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set;
  setter?.call(el, val);
  el.dispatchEvent(new Event("input", { bubbles: true }));
}

function makeProduct(enid: string, title: string, category: Category, author = "讲师"): Product {
  return {
    enid,
    category,
    title,
    author,
    intro: "",
    cover: "",
    progress: 0,
    totalCount: 10,
    publishCount: 10,
    isFinished: false,
    remoteGroup: "",
    customGroup: "",
    pinned: false,
    lastStudiedAt: 0,
    kind: category === "ebook" ? "ebook" : category === "odob" ? "odob" : "course",
  };
}

describe("AskLibraryView 多轮对话、范围过滤、电子书引用与历史线程", () => {
  it("多轮第二问携带上一轮 history 与 onThreadId 回传的 threadId", async () => {
    const calls: BrainAskReq[] = [];
    const askLibraryApi = vi.fn().mockImplementation(
      async (body: BrainAskReq, handlers: BrainAskHandlers) => {
        calls.push(body);
        if (calls.length === 1) {
          handlers.onCitations([
            {
              index: 1,
              kind: "article",
              productEnid: "p1",
              productTitle: "薛兆丰的经济学课",
              lessonKind: "course",
              lessonEnid: "a1",
              lessonTitle: "第 1 讲 · 稀缺",
              blockIndex: 3,
              snippet: "成本是放弃了的最大代价。",
            },
          ]);
          handlers.onDelta("第一轮回答：机会成本决定选择。");
          handlers.onThreadId?.("th_brain_001");
          handlers.onDone();
        } else {
          handlers.onDelta("第二轮追问回答：沉没成本不是成本。");
          handlers.onThreadId?.("th_brain_001");
          handlers.onDone();
        }
      },
    );
    const listThreadsApi = vi.fn().mockResolvedValue({ threads: [] });
    const listLibraryApi = vi.fn().mockResolvedValue([]);

    act(() => {
      root.render(
        <AskLibraryView
          askLibraryApi={askLibraryApi}
          listThreadsApi={listThreadsApi}
          listLibraryApi={listLibraryApi}
        />,
      );
    });
    await flush();

    // 第一轮提问
    const input = container.querySelector<HTMLInputElement>('[data-testid="ask-library-input"]')!;
    act(() => {
      setInputValue(input, "各位老师怎么看机会成本？");
    });
    act(() => {
      container.querySelector<HTMLButtonElement>('[data-testid="ask-library-submit-btn"]')!.click();
    });
    await flush();

    expect(calls).toHaveLength(1);
    expect(calls[0]).toMatchObject({
      question: "各位老师怎么看机会成本？",
      saveThread: true,
    });
    expect(calls[0].threadId).toBeUndefined();
    expect(calls[0].history).toBeUndefined();

    // 第二轮追问
    act(() => {
      setInputValue(input, "那沉没成本呢？");
    });
    act(() => {
      container.querySelector<HTMLButtonElement>('[data-testid="ask-library-submit-btn"]')!.click();
    });
    await flush();

    expect(calls).toHaveLength(2);
    expect(calls[1]).toMatchObject({
      question: "那沉没成本呢？",
      threadId: "th_brain_001",
      history: [
        { role: "user", content: "各位老师怎么看机会成本？" },
        { role: "assistant", content: "第一轮回答：机会成本决定选择。" },
      ],
    });
    const reportText = container.querySelector('[data-testid="ask-library-report"]')?.textContent || "";
    expect(reportText).toContain("第一轮回答：机会成本决定选择。");
    expect(reportText).toContain("第二轮追问回答：沉没成本不是成本。");
  });

  it("限定范围过滤器支持搜索与多选课程/书籍，提问时传递 productEnids", async () => {
    const askLibraryApi = vi.fn().mockImplementation(
      async (_body: BrainAskReq, handlers: BrainAskHandlers) => {
        handlers.onDelta("限定范围回答");
        handlers.onDone();
      },
    );
    const listThreadsApi = vi.fn().mockResolvedValue({ threads: [] });
    const listLibraryApi = vi.fn().mockImplementation(async (cat: Category) => {
      if (cat === "bauhinia") return [makeProduct("course_1", "经济学课", "bauhinia", "薛兆丰")];
      if (cat === "odob") return [makeProduct("odob_1", "人类简史（听书）", "odob", "尤瓦尔")];
      if (cat === "ebook") return [makeProduct("ebook_1", "置身事内", "ebook", "兰小欢")];
      return [];
    });

    act(() => {
      root.render(
        <AskLibraryView
          askLibraryApi={askLibraryApi}
          listThreadsApi={listThreadsApi}
          listLibraryApi={listLibraryApi}
        />,
      );
    });
    await flush();

    // 打开范围过滤器
    act(() => {
      container.querySelector<HTMLButtonElement>('[data-testid="ask-scope-toggle"]')!.click();
    });
    await flush();

    // 勾选课程与电子书
    act(() => {
      container.querySelector<HTMLButtonElement>('[data-testid="ask-scope-item-course_1"]')!.click();
      container.querySelector<HTMLButtonElement>('[data-testid="ask-scope-item-ebook_1"]')!.click();
    });
    await flush();

    // 已选 chip 应渲染
    expect(container.querySelector('[data-testid="ask-scope-chip-course_1"]')?.textContent).toContain("经济学课");
    expect(container.querySelector('[data-testid="ask-scope-chip-ebook_1"]')?.textContent).toContain("置身事内");

    // 发起提问
    const input = container.querySelector<HTMLInputElement>('[data-testid="ask-library-input"]')!;
    act(() => {
      setInputValue(input, "对比两本作品对财政与市场的看法");
    });
    act(() => {
      container.querySelector<HTMLButtonElement>('[data-testid="ask-library-submit-btn"]')!.click();
    });
    await flush();

    expect(askLibraryApi).toHaveBeenCalledWith(
      expect.objectContaining({
        question: "对比两本作品对财政与市场的看法",
        productEnids: ["course_1", "ebook_1"],
      }),
      expect.any(Object),
      expect.any(AbortSignal),
    );
  });

  it("点击 ebook 引用跳转 ebookReader 并携带 chapterId，点击课程引用带 blockIndex", async () => {
    const navigateSpy = vi.fn();
    useAppStore.setState({ navigate: navigateSpy });

    const askLibraryApi = vi.fn().mockImplementation(
      async (_body: BrainAskReq, handlers: BrainAskHandlers) => {
        handlers.onCitations([
          {
            index: 1,
            kind: "ebook",
            productEnid: "eb_100",
            productTitle: "置身事内",
            lessonKind: "ebook",
            lessonEnid: "ch_04",
            lessonTitle: "第四章 · 工业化中的政府角色",
            author: "兰小欢",
            snippet: "地方政府在招商引资中扮演关键角色。",
          },
          {
            index: 2,
            kind: "article",
            productEnid: "c_200",
            productTitle: "香帅北大金融学课",
            lessonKind: "course",
            lessonEnid: "les_09",
            lessonTitle: "第 9 讲 · 资产定价",
            blockIndex: 5,
            snippet: "风险溢价来自不确定性。",
          },
        ]);
        handlers.onDelta("综合对照报告 [1][2]");
        handlers.onDone();
      },
    );

    act(() => {
      root.render(
        <AskLibraryView
          initialQuestion="地方财政与金融定价"
          askLibraryApi={askLibraryApi}
          listThreadsApi={vi.fn().mockResolvedValue({ threads: [] })}
          listLibraryApi={vi.fn().mockResolvedValue([])}
        />,
      );
    });
    await flush();

    act(() => {
      container.querySelector<HTMLButtonElement>('[data-testid="ask-library-submit-btn"]')!.click();
    });
    await flush();

    // 点击电子书引用
    act(() => {
      container.querySelector<HTMLButtonElement>('[data-testid="ask-citation-0"]')!.click();
    });
    expect(navigateSpy).toHaveBeenCalledWith({
      view: "ebookReader",
      enid: "eb_100",
      chapterId: "ch_04",
    });

    // 点击课程引用
    act(() => {
      container.querySelector<HTMLButtonElement>('[data-testid="ask-citation-1"]')!.click();
    });
    expect(navigateSpy).toHaveBeenCalledWith({
      view: "lesson",
      kind: "course",
      enid: "les_09",
      productEnid: "c_200",
      blockIndex: 5,
    });
  });

  it("加载历史提问线程列表、点击回放消息与引用，支持删除线程", async () => {
    const savedThread: AiThread = {
      id: "th_hist_1",
      kind: "brain",
      targetKey: "library",
      title: "各位老师如何看 AI 产业周期",
      messages: [
        { role: "user", content: "各位老师如何看 AI 产业周期" },
        { role: "assistant", content: "历史回放：算力、模型与应用三阶段演进 [1]。" },
      ],
      citations: [
        {
          index: 1,
          kind: "ebook_note",
          productEnid: "eb_ai",
          productTitle: "AI 时代生存手册",
          lessonKind: "ebook",
          lessonEnid: "ch_02",
          lessonTitle: "第二章 · 基础设施浪潮",
          snippet: "每一轮技术革命都先建基础设施。",
        },
      ],
      productEnids: ["eb_ai"],
      createdAt: 1734400000,
      updatedAt: 1734400500,
    };

    const listThreadsApi = vi.fn().mockResolvedValue({
      threads: [{ ...savedThread, messages: [], citations: [] }],
    });
    const getThreadApi = vi.fn().mockResolvedValue(savedThread);
    const deleteThreadApi = vi.fn().mockResolvedValue({ deleted: true });

    act(() => {
      root.render(
        <AskLibraryView
          listThreadsApi={listThreadsApi}
          getThreadApi={getThreadApi}
          deleteThreadApi={deleteThreadApi}
          listLibraryApi={vi.fn().mockResolvedValue([makeProduct("eb_ai", "AI 时代生存手册", "ebook")])}
        />,
      );
    });
    await flush();

    expect(listThreadsApi).toHaveBeenCalledWith({ kind: "brain", limit: 50 });
    const threadRow = container.querySelector<HTMLElement>('[data-testid="ask-thread-th_hist_1"]');
    expect(threadRow?.textContent).toContain("各位老师如何看 AI 产业周期");

    // 点击加载历史线程
    act(() => {
      threadRow!.click();
    });
    await flush();

    expect(getThreadApi).toHaveBeenCalledWith("th_hist_1");
    expect(container.querySelector('[data-testid="ask-library-report"]')?.textContent).toContain(
      "历史回放：算力、模型与应用三阶段演进",
    );
    expect(container.querySelector('[data-testid="ask-citation-0"]')?.textContent).toContain(
      "AI 时代生存手册",
    );
    expect(container.querySelector('[data-testid="ask-scope-chip-eb_ai"]')?.textContent).toContain(
      "AI 时代生存手册",
    );

    // 删除该历史线程
    act(() => {
      container.querySelector<HTMLButtonElement>('[data-testid="ask-thread-delete-th_hist_1"]')!.click();
    });
    await flush();

    expect(deleteThreadApi).toHaveBeenCalledWith("th_hist_1");
    expect(container.querySelector('[data-testid="ask-thread-th_hist_1"]')).toBeNull();
  });
});

// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type AIChannelOverview } from "../../api/client";
import { useAIChannelStore } from "../../stores/aichannel";
import { useAppStore } from "../../stores/app";
import { AIChannelView } from "./AIChannelView";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

const SAMPLE_OVERVIEW: AIChannelOverview = {
  info: {
    channelId: 1000,
    title: "得到 AI 学习圈",
    description: "精选 AI 实战课与工具指南",
    logo: "",
    isVip: true,
    totalSubscribers: 86420,
    sellingPoints: [{ countDesc: "120+", name: "实战课" }],
    tips: ["会员有效期至 2027-01-09"],
  },
  vip: {
    isVip: true,
    surplusDays: 180,
    isEverSubscribed: true,
    expireTime: 1800000000,
    tip: "会员有效期至 2027-01-09",
  },
  categories: [
    {
      categoryId: 1,
      categoryName: "主题找课",
      list: [
        {
          id: 101,
          title: "提示词工程",
          intro: "掌握结构化提问",
          description: "",
          length: 2,
          contentType: 1,
          items: [
            {
              productType: 65,
              productId: 1,
              enId: "ai_lesson_1",
              classId: 10,
              classEnId: "ai_cls_1",
              title: "结构化提示词五要素",
              cover: "",
              summary: "入门级提示词拆解",
              difficultyLevel: 1,
              hasVideo: true,
              hasLive: false,
              duration: 600,
              progress: 100,
              publishTime: 1700000000,
              learnCount: 1500,
              isRead: true,
              sourceName: "得到 AI 学习圈",
            },
            {
              productType: 66,
              productId: 2,
              enId: "ai_course_2",
              classId: 11,
              classEnId: "ai_cls_2",
              title: "高阶多智能体编排",
              cover: "",
              summary: "复杂工作流编排实践",
              difficultyLevel: 3,
              hasVideo: false,
              hasLive: false,
              duration: 1800,
              progress: 40,
              publishTime: 1700000100,
              learnCount: 900,
              isRead: false,
              sourceName: "得到 AI 学习圈",
            },
          ],
        },
        {
          id: 102,
          title: "AI 写作工作流",
          intro: "长文整理与提效",
          description: "",
          length: 1,
          contentType: 1,
          items: [
            {
              productType: 65,
              productId: 3,
              enId: "ai_lesson_3",
              classId: 12,
              classEnId: "ai_cls_3",
              title: "文献精读与卡片笔记",
              cover: "",
              summary: "快速生成知识卡片",
              difficultyLevel: 2,
              hasVideo: true,
              hasLive: false,
              duration: 500,
              progress: 0,
              publishTime: 1700000200,
              learnCount: 700,
              isRead: false,
              sourceName: "得到 AI 学习圈",
            },
          ],
        },
      ],
    },
    {
      categoryId: 2,
      categoryName: "工具找课",
      list: [
        {
          id: 201,
          title: "知识管理",
          intro: "搭建个人大脑",
          description: "",
          length: 1,
          contentType: 1,
          items: [
            {
              productType: 65,
              productId: 4,
              enId: "ai_lesson_4",
              classId: 13,
              classEnId: "ai_cls_4",
              title: "Obsidian 与 AI 联动",
              cover: "",
              summary: "本地知识库检索",
              difficultyLevel: 2,
              hasVideo: true,
              hasLive: false,
              duration: 420,
              progress: 0,
              publishTime: 1700000300,
              learnCount: 600,
              isRead: false,
              sourceName: "得到 AI 学习圈",
            },
          ],
        },
      ],
    },
  ],
};

let container: HTMLDivElement;
let root: Root;

async function flushPromises() {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
}

function setInputValue(el: HTMLInputElement, value: string) {
  const nativeSetter = Object.getOwnPropertyDescriptor(
    window.HTMLInputElement.prototype,
    "value",
  )?.set;
  nativeSetter?.call(el, value);
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.dispatchEvent(new Event("change", { bubbles: true }));
}

describe("AIChannelView", () => {
  beforeEach(() => {
    container = document.createElement("div");
    document.body.appendChild(container);
    root = createRoot(container);
    useAIChannelStore.getState().reset();
    vi.restoreAllMocks();
    vi.spyOn(api, "aiChannelOverview").mockResolvedValue(SAMPLE_OVERVIEW);
    useAppStore.setState({ route: { view: "aichannel" } });
  });

  afterEach(() => {
    act(() => root.unmount());
    container.remove();
  });

  it("loads overview, renders header metadata and default topic items", async () => {
    await act(async () => {
      root.render(<AIChannelView />);
    });
    await flushPromises();

    expect(container.textContent).toContain("结构化提示词五要素");
    expect(container.querySelector('[data-testid="aichannel-subscribers"]')?.textContent).toContain(
      "8.6 万人订阅",
    );
    expect(container.querySelector('[data-testid="aichannel-vip-tip"]')?.textContent).toContain(
      "2027-01-09",
    );
    expect(container.textContent).toContain("高阶多智能体编排");
    expect(container.textContent).toContain("已学");
    expect(container.textContent).toContain("已学 40%");
  });

  it("switches level-1 category tabs", async () => {
    await act(async () => {
      root.render(<AIChannelView />);
    });
    await flushPromises();

    const tab2 = container.querySelector<HTMLButtonElement>('[data-testid="aichannel-cat-2"]')!;
    expect(tab2).toBeTruthy();
    await act(async () => {
      tab2.click();
    });
    await flushPromises();

    expect(container.textContent).toContain("Obsidian 与 AI 联动");
    expect(container.textContent).not.toContain("结构化提示词五要素");
  });

  it("filters items by difficulty pills", async () => {
    await act(async () => {
      root.render(<AIChannelView />);
    });
    await flushPromises();

    const diff3 = container.querySelector<HTMLButtonElement>('[data-testid="aichannel-diff-3"]')!;
    await act(async () => {
      diff3.click();
    });
    expect(container.textContent).toContain("高阶多智能体编排");
    expect(container.textContent).not.toContain("结构化提示词五要素");

    const diff0 = container.querySelector<HTMLButtonElement>('[data-testid="aichannel-diff-0"]')!;
    await act(async () => {
      diff0.click();
    });
    expect(container.textContent).toContain("结构化提示词五要素");
  });

  it("filters items live across loaded topics in current category", async () => {
    await act(async () => {
      root.render(<AIChannelView />);
    });
    await flushPromises();

    const input = container.querySelector<HTMLInputElement>('[data-testid="aichannel-search-input"]')!;
    await act(async () => {
      setInputValue(input, "卡片笔记");
    });

    expect(container.textContent).toContain("文献精读与卡片笔记");
    expect(container.textContent).not.toContain("结构化提示词五要素");
  });

  it("navigates to lesson view when clicking a productType=65 item", async () => {
    const navSpy = vi.fn();
    useAppStore.setState({ navigate: navSpy });

    await act(async () => {
      root.render(<AIChannelView />);
    });
    await flushPromises();

    const item = container.querySelector<HTMLButtonElement>(
      '[data-testid="aichannel-item-ai_lesson_1"]',
    )!;
    await act(async () => {
      item.click();
    });

    expect(navSpy).toHaveBeenCalledWith({
      view: "lesson",
      kind: "course",
      enid: "ai_lesson_1",
      productEnid: "ai_cls_1",
      fromAIChannel: true,
    });
  });

  it("navigates to course view when clicking a non-65 item with classEnId", async () => {
    const navSpy = vi.fn();
    useAppStore.setState({ navigate: navSpy });

    await act(async () => {
      root.render(<AIChannelView />);
    });
    await flushPromises();

    const item = container.querySelector<HTMLButtonElement>(
      '[data-testid="aichannel-item-ai_course_2"]',
    )!;
    await act(async () => {
      item.click();
    });

    expect(navSpy).toHaveBeenCalledWith({
      view: "course",
      enid: "ai_cls_2",
      fromAIChannel: true,
    });
  });
});

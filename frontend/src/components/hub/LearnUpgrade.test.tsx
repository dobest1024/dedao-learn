// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  ApiError,
  streamBrainAsk,
  streamLearnSSE,
  streamSSE,
  type Product,
} from "../../api/client";
import {
  parseSSEChunk,
  type MentalModel,
  type StudyTopic,
  type StudyTopicDetail,
  type TodayFocus,
} from "../../api/learnApi";
import { BatchPrefetchDrawer } from "../library/BatchPrefetchDrawer";
import { SettingsEmbeddingCard } from "../settings/SettingsEmbeddingCard";
import { MentalModelsView, extractActionLines } from "./MentalModelsView";
import { TodayFocusCard } from "./TodayFocusCard";
import { TopicsView } from "./TopicsView";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

let container: HTMLDivElement;
let root: Root;

beforeEach(() => {
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
  window.localStorage?.clear();
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
  document.body.innerHTML = "";
});

async function flush(ms = 10) {
  await act(async () => {
    await Promise.resolve();
    await new Promise((r) => setTimeout(r, ms));
  });
}

const $ = <T extends Element = HTMLElement>(sel: string) => document.querySelector<T>(sel);

function setValue(el: HTMLInputElement | HTMLTextAreaElement, value: string) {
  const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  Object.getOwnPropertyDescriptor(proto, "value")!.set!.call(el, value);
  el.dispatchEvent(new Event("input", { bubbles: true }));
}

function click(el: Element | null) {
  expect(el).toBeTruthy();
  act(() => {
    (el as HTMLElement).dispatchEvent(new MouseEvent("click", { bubbles: true }));
  });
}

const mkModel = (id: string, name: string, extra: Partial<MentalModel> = {}): MentalModel => ({
  id,
  name,
  category: "决策",
  summary: `${name} 的定义`,
  boundaries: "",
  pitfalls: "",
  myCases: "",
  sourceProductEnid: "p1",
  sourceProductTitle: "课程甲",
  sourceLessonKind: "course",
  sourceLessonEnid: "l1",
  sourceLessonTitle: "第一讲",
  author: "",
  useCount: 0,
  createdAt: 1,
  updatedAt: 1,
  ...extra,
});

describe("learnApi.parseSSEChunk", () => {
  it("解析多帧事件并保留半包", () => {
    const { events, rest } = parseSSEChunk(
      'data: {"citations":[{"productEnid":"p","productTitle":"t","lessonEnid":"l","lessonTitle":"x","snippet":"s"}]}\n\ndata: {"delta":"你好"}\n\ndata: {"thr',
    );
    expect(events).toHaveLength(2);
    expect(events[0].citations?.[0].lessonEnid).toBe("l");
    expect(events[1].delta).toBe("你好");
    expect(rest).toBe('data: {"thr');
  });

  it("flushes trailing done/[DONE] frames without final newline and rejects premature EOF across all SSE streams", async () => {
    const sseResp = (body: string) =>
      new Response(body, { status: 200, headers: { "Content-Type": "text/event-stream" } });

    const fetchSpy = vi.spyOn(globalThis, "fetch");
    try {
      // 1) streamSSE: trailing {"done":true} without newline succeeds; premature EOF throws network ApiError
      fetchSpy
        .mockResolvedValueOnce(sseResp('data: {"delta":"第一段"}\ndata: {"done":true}'))
        .mockResolvedValueOnce(sseResp('data: {"delta":"半截"}'));
      const sseRes = await streamSSE("/api/ai/chat", {}, () => {});
      expect(sseRes).toBe("第一段");
      await expect(streamSSE("/api/ai/chat", {}, () => {})).rejects.toMatchObject({
        code: "network",
        message: "AI 响应提前中断，请重试",
      });

      // 2) streamBrainAsk: trailing [DONE] without newline succeeds & calls onDone; premature EOF calls onError & throws
      fetchSpy
        .mockResolvedValueOnce(sseResp('data: {"delta":"书房答案"}\ndata: [DONE]'))
        .mockResolvedValueOnce(sseResp('data: {"delta":"断流答案"}\n\n'));
      const onDoneOk = vi.fn();
      const onErrorOk = vi.fn();
      const brainRes = await streamBrainAsk(
        { question: "q" },
        { onCitations: vi.fn(), onDelta: vi.fn(), onDone: onDoneOk, onError: onErrorOk },
      );
      expect(brainRes).toBe("书房答案");
      expect(onDoneOk).toHaveBeenCalledTimes(1);
      expect(onErrorOk).not.toHaveBeenCalled();

      const onDoneFail = vi.fn();
      const onErrorFail = vi.fn();
      await expect(
        streamBrainAsk(
          { question: "q" },
          { onCitations: vi.fn(), onDelta: vi.fn(), onDone: onDoneFail, onError: onErrorFail },
        ),
      ).rejects.toMatchObject({
        code: "network",
        message: "AI 响应提前中断，请重试",
      });
      expect(onDoneFail).not.toHaveBeenCalled();
      expect(onErrorFail).toHaveBeenCalledWith("AI 响应提前中断，请重试");

      // 3) streamLearnSSE: trailing {"done":true} without newline succeeds; premature EOF throws network ApiError
      fetchSpy
        .mockResolvedValueOnce(sseResp('data: {"delta":"专题结论"}\ndata: {"done":true}'))
        .mockResolvedValueOnce(sseResp('data: {"delta":"半截结论"}\n\n'));
      const learnRes = await streamLearnSSE("/api/topics/t1/ask", {}, () => {});
      expect(learnRes).toBe("专题结论");
      await expect(streamLearnSSE("/api/topics/t1/ask", {}, () => {})).rejects.toBeInstanceOf(ApiError);
    } finally {
      fetchSpy.mockRestore();
    }
  });
});

describe("TodayFocusCard 今日 5 分钟学习台", () => {
  it("展示复习数、原地勾选行动、继续追课", async () => {
    const focus: TodayFocus = {
      dueReviewCount: 7,
      dueCardsPreview: [],
      openActionsTop: [
        { id: "a1", text: "每天复盘一次决策", status: "open" } as any,
        { id: "a2", text: "写一页周报", status: "open" } as any,
        { id: "a3", text: "第三条不展示", status: "open" } as any,
      ],
      resumeLesson: {
        productEnid: "p1",
        productTitle: "课程甲",
        lessonKind: "course",
        lessonEnid: "l9",
        lessonTitle: "第九讲",
        reason: "next",
      },
      streakDays: 3,
      todaySeconds: 600,
      mentalModelCount: 2,
      topicCount: 1,
    };
    const completeAction = vi.fn().mockResolvedValue({});
    const onOpenReview = vi.fn();
    const onResume = vi.fn();
    act(() =>
      root.render(
        <TodayFocusCard
          loadFocus={() => Promise.resolve(focus)}
          completeAction={completeAction}
          onOpenReview={onOpenReview}
          onResume={onResume}
        />,
      ),
    );
    await flush();
    expect($('[data-testid="today-focus-card"]')!.textContent).toContain("7 张待复习");
    expect($('[data-testid="today-focus-actions"]')!.textContent).not.toContain("第三条不展示");

    click($('[data-testid="today-focus-review"]'));
    expect(onOpenReview).toHaveBeenCalled();

    click($('[data-testid="today-focus-action-a1"]'));
    await flush();
    expect(completeAction).toHaveBeenCalledWith("a1");
    expect($<HTMLButtonElement>('[data-testid="today-focus-action-a1"]')!.disabled).toBe(true);

    click(Array.from(document.querySelectorAll("button")).find((b) => b.textContent?.includes("继续阅读"))!);
    expect(onResume).toHaveBeenCalledWith(expect.objectContaining({ lessonEnid: "l9" }));
  });
});

describe("TopicsView 专题研究本", () => {
  it("新建专题、添加资料、流式多轮对话并持久化 threadId、演进活文档", async () => {
    const topic: StudyTopic = { id: "t1", title: "长期投资", description: "", livingDoc: "", sourceCount: 0, createdAt: 1, updatedAt: 1 };
    let detail: StudyTopicDetail = { ...topic, sources: [], threads: [] };
    const createTopic = vi.fn().mockResolvedValue(topic);
    const addTopicSources = vi.fn().mockImplementation(async (_id: string, srcs: any[]) => {
      detail = {
        ...detail,
        sources: srcs.map((s, i) => ({ ...s, id: `s${i}`, topicId: "t1", addedAt: 1 })),
      };
      return { sources: detail.sources };
    });
    const askTopic = vi.fn().mockImplementation(async (_id, body, handlers) => {
      handlers.onCitations?.([
        { index: 1, productEnid: "p1", productTitle: "课程甲", lessonKind: "course", lessonEnid: "l1", lessonTitle: "复利一讲", snippet: "复利" },
      ]);
      handlers.onDelta("复利", "复利");
      handlers.onDelta("是时间的朋友", "复利是时间的朋友");
      handlers.onThreadId?.("th1");
      return "复利是时间的朋友";
    });
    const synthesizeTopic = vi.fn().mockResolvedValue({ topic: { ...topic, updatedAt: 2 }, livingDoc: "# 认知 v2\n\n长期主义", isFallback: false });
    const onOpenSource = vi.fn();

    act(() =>
      root.render(
        <TopicsView
          onOpenSource={onOpenSource}
          api={{
            topics: vi.fn().mockResolvedValue({ topics: [] }),
            createTopic,
            topic: vi.fn().mockImplementation(async () => detail),
            addTopicSources,
            askTopic,
            synthesizeTopic,
            searchSources: vi.fn().mockResolvedValue([
              { sourceKind: "course", productEnid: "p1", lessonKind: "", lessonEnid: "", title: "课程甲", author: "某老师", snippet: "" },
            ]),
          }}
        />,
      ),
    );
    await flush();

    click($('[data-testid="topic-new-btn"]'));
    act(() => setValue($<HTMLInputElement>('[data-testid="topic-new-title"]')!, "长期投资"));
    click($('[data-testid="topic-new-submit"]'));
    await flush();
    expect(createTopic).toHaveBeenCalledWith({ title: "长期投资", description: "" });
    expect($('[data-testid="topic-item-t1"]')).toBeTruthy();

    click($('[data-testid="topic-add-source-btn"]'));
    await flush(30);
    const box = document.querySelector<HTMLInputElement>('.dd-tp-pick-row input[type="checkbox"]');
    click(box);
    click($('[data-testid="topic-add-sources-confirm"]'));
    await flush();
    expect(addTopicSources).toHaveBeenCalledWith("t1", [expect.objectContaining({ productEnid: "p1" })]);
    expect($('[data-testid="topic-sources"]')!.textContent).toContain("课程甲");

    act(() => setValue($<HTMLTextAreaElement>('[data-testid="topic-chat-input"]')!, "复利是什么？"));
    click($('[data-testid="topic-chat-send"]'));
    await flush();
    expect(askTopic).toHaveBeenCalledWith("t1", expect.objectContaining({ question: "复利是什么？", history: [], newThread: true }), expect.any(Object), expect.any(AbortSignal));
    expect($('[data-testid="topic-chat"]')!.textContent).toContain("复利是时间的朋友");

    // 第二轮带上 history 与 threadId
    act(() => setValue($<HTMLTextAreaElement>('[data-testid="topic-chat-input"]')!, "那怎么用？"));
    click($('[data-testid="topic-chat-send"]'));
    await flush();
    const second = askTopic.mock.calls[1][1];
    expect(second.threadId).toBe("th1");
    expect(second.newThread).toBeUndefined();
    expect(second.history).toHaveLength(2);

    click(document.querySelector(".dd-tp-cite"));
    expect(onOpenSource).toHaveBeenCalledWith(expect.objectContaining({ lessonEnid: "l1" }));

    click($('[data-testid="topic-synthesize"]'));
    await flush();
    expect(synthesizeTopic).toHaveBeenCalledWith("t1");
    expect(document.querySelector(".dd-tp-doc-md")!.textContent).toContain("长期主义");
  });
});

describe("MentalModelsView 思维模型库 & 决策诊断台", () => {
  it("extractActionLines 优先识别待办，其次识别行动小节", () => {
    expect(extractActionLines("- [ ] 列出两个选项\n- [x] **算清现金流**")).toEqual(["列出两个选项", "算清现金流"]);
    expect(extractActionLines("## 分析\n- 不是行动\n## 行动矩阵\n1. 本周和家人谈\n2. 设止损线")).toEqual([
      "本周和家人谈",
      "设止损线",
    ]);
  });

  it("模型库筛选、AI 抽取批量入库、多模型流式诊断并转行动", async () => {
    const list = [mkModel("m1", "第一性原理"), mkModel("m2", "机会成本", { category: "投资" })];
    const createModel = vi.fn().mockImplementation(async (b) => mkModel(`n-${b.name}`, b.name));
    const diagnoseModels = vi.fn().mockImplementation(async (_b, h) => {
      h.onModels?.([list[1]]);
      h.onDelta("## 行动矩阵\n", "## 行动矩阵\n");
      h.onDelta("- [ ] 先算清机会成本", "## 行动矩阵\n- [ ] 先算清机会成本");
      return "";
    });
    const onCreateActions = vi.fn().mockResolvedValue(1);
    act(() =>
      root.render(
        <MentalModelsView
          onCreateActions={onCreateActions}
          api={{
            models: vi.fn().mockResolvedValue({ models: list, categories: ["决策", "投资"] }),
            createModel,
            extractModels: vi.fn().mockResolvedValue({ candidates: [{ name: "飞轮效应", summary: "正循环" }] }),
            diagnoseModels,
          }}
        />,
      ),
    );
    await flush();
    expect($('[data-testid="models-grid"]')!.textContent).toContain("第一性原理");

    click(Array.from(document.querySelectorAll(".dd-mv-chip")).find((b) => b.textContent === "投资")!);
    expect($('[data-testid="models-grid"]')!.textContent).not.toContain("第一性原理");

    click($('[data-testid="models-extract-btn"]'));
    await flush();
    expect($('[data-testid="model-extract-candidates"]')!.textContent).toContain("飞轮效应");
    click($('[data-testid="model-extract-import"]'));
    await flush();
    expect(createModel).toHaveBeenCalledWith(expect.objectContaining({ name: "飞轮效应" }));

    click($('[data-testid="models-tab-diagnose"]'));
    act(() => setValue($<HTMLTextAreaElement>('[data-testid="diagnose-input"]')!, "要不要换工作？"));
    click(Array.from(document.querySelectorAll('[data-testid="diagnose-model-picker"] button')).find((b) => b.textContent === "机会成本")!);
    click($('[data-testid="diagnose-run"]'));
    await flush();
    expect(diagnoseModels).toHaveBeenCalledWith(
      { dilemma: "要不要换工作？", modelIds: ["m2"] },
      expect.any(Object),
      expect.any(AbortSignal),
    );
    expect($('[data-testid="diagnose-report"]')!.textContent).toContain("先算清机会成本");

    click($('[data-testid="diagnose-to-actions"]'));
    await flush();
    expect(onCreateActions).toHaveBeenCalledWith(["先算清机会成本"], expect.objectContaining({ dilemma: "要不要换工作？" }));
  });
});

describe("SettingsEmbeddingCard 混合语义向量检索", () => {
  it("加载配置、切换服务商、只写 Key 保存并可启动建索引", async () => {
    const saveConfig = vi.fn().mockImplementation(async (p) => ({
      enabled: p.enabled,
      providerId: p.providerId,
      baseUrl: p.baseUrl,
      model: p.model,
      hasKey: Boolean(p.apiKey),
    }));
    const startIndex = vi.fn().mockResolvedValue({ enabled: true, running: true, indexedCount: 3, totalDocs: 10, model: "BAAI/bge-m3" });
    act(() =>
      root.render(
        <SettingsEmbeddingCard
          pollMs={60_000}
          loadConfig={() => Promise.resolve({ enabled: false, providerId: "ollama", baseUrl: "", model: "nomic-embed-text", hasKey: false })}
          loadStatus={() => Promise.resolve({ enabled: true, running: false, indexedCount: 0, totalDocs: 10, model: "" })}
          saveConfig={saveConfig}
          startIndex={startIndex}
        />,
      ),
    );
    await flush();
    expect($('[data-testid="embedding-status"]')!.textContent).toContain("0/10");
    expect($('[data-testid="embedding-api-key"]')).toBeNull(); // Ollama 无需密钥

    click($('[data-testid="embedding-enabled"]'));
    click($('[data-testid="embedding-provider-siliconflow"]'));
    expect($<HTMLInputElement>('[data-testid="embedding-model"]')!.value).toBe("BAAI/bge-m3");
    act(() => setValue($<HTMLInputElement>('[data-testid="embedding-api-key"]')!, "sk-test"));
    click($('[data-testid="embedding-save"]'));
    await flush();
    expect(saveConfig).toHaveBeenCalledWith(
      expect.objectContaining({ enabled: true, providerId: "siliconflow", model: "BAAI/bge-m3", apiKey: "sk-test" }),
    );
    // 保存后密钥不回显
    expect($('[data-testid="embedding-api-key"]')).toBeNull();

    click($('[data-testid="embedding-index-toggle"]'));
    await flush();
    expect(startIndex).toHaveBeenCalled();
    expect($('[data-testid="embedding-status"]')!.textContent).toContain("3/10");
  });
});

describe("BatchPrefetchDrawer 批量低速建库", () => {
  it("搜索、多选并加入后台缓存队列，展示进度", async () => {
    const products = [
      { enid: "c1", title: "经济学课", author: "甲", kind: "course", category: "bauhinia", totalCount: 10, publishCount: 10 },
      { enid: "c2", title: "管理学课", author: "乙", kind: "course", category: "bauhinia", totalCount: 8, publishCount: 8 },
    ] as unknown as Product[];
    const startBatch = vi.fn().mockResolvedValue({
      status: "running",
      currentEnid: "c1",
      items: [{ enid: "c1", title: "经济学课", status: "running", cachedLessons: 2, totalLessons: 10 }],
      doneProducts: 0,
      totalProducts: 1,
      cachedLessons: 2,
      totalLessons: 10,
    });
    act(() =>
      root.render(
        <BatchPrefetchDrawer
          open
          onClose={() => {}}
          products={products}
          pollMs={60_000}
          loadStatus={() => Promise.resolve({ status: "idle", items: [] })}
          startBatch={startBatch}
        />,
      ),
    );
    await flush();
    act(() => setValue($<HTMLInputElement>('[data-testid="batch-prefetch-search"]')!, "经济"));
    expect($('[data-testid="batch-prefetch-item-c2"]')).toBeNull();
    click($('[data-testid="batch-prefetch-item-c1"]'));
    click($('[data-testid="batch-prefetch-enqueue"]'));
    await flush();
    expect(startBatch).toHaveBeenCalledWith(["c1"]);
    const prog = $('[data-testid="batch-prefetch-progress"]')!.textContent!;
    expect(prog).toContain("正在缓存");
    expect(prog).toContain("2/10 讲");
  });
});

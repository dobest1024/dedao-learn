// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type MentalModel } from "../../api/client";
import { useAppStore } from "../../stores/app";
import type { SpeechRecognitionLike } from "../../utils/speechInput";
import { FeynmanDrawer } from "./FeynmanDrawer";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

let container: HTMLDivElement;
let root: Root;

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await new Promise((r) => setTimeout(r, 10));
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
  useAppStore.setState({ toasts: [] });
  delete (window as unknown as Record<string, unknown>).SpeechRecognition;
  delete (window as unknown as Record<string, unknown>).webkitSpeechRecognition;
});

afterEach(() => {
  act(() => {
    root.unmount();
  });
  container.remove();
  delete (window as unknown as Record<string, unknown>).SpeechRecognition;
  delete (window as unknown as Record<string, unknown>).webkitSpeechRecognition;
  vi.restoreAllMocks();
});

describe("FeynmanDrawer 苏格拉底多轮追问、语音口述与思维模型沉淀", () => {
  it("提交→followup→第二轮带 history→结束并评分→沉淀为思维模型调用 createModel", async () => {
    const followupSpy = vi
      .spyOn(api, "feynmanFollowup")
      .mockResolvedValueOnce({
        reply: "你抓住了放弃代价的核心。",
        followUpQuestion: "那已经花出去、收不回来的钱算机会成本吗？",
        readyToGrade: false,
      })
      .mockResolvedValueOnce({
        reply: "区分得很清晰，沉没成本不参与边际决策。",
        followUpQuestion: "",
        readyToGrade: true,
        suggestedModel: {
          name: "机会成本决策法",
          summary: "所有选择的真实成本等于放弃了的最大代价，决策只看未来增量不看沉没成本。",
          boundaries: "适用于资源稀缺、多方案互斥的个人与商业决策。",
          pitfalls: "把沉没成本算进当前选择导致持续止损失败。",
        },
      });

    const onEvaluateAnswer = vi.fn().mockResolvedValue({
      score: 92,
      strengths: ["准确区分机会成本与沉没成本"],
      blindSpots: ["可补充时间成本案例"],
      modelAnswer: "成本是放弃了的最大代价，沉没成本不是成本。",
      suggestedCard: { front: "什么是机会成本？", back: "放弃了的最大代价。" },
    });

    const createdModel: MentalModel = {
      id: "m1",
      name: "机会成本决策法",
      category: "",
      summary: "所有选择的真实成本等于放弃了的最大代价，决策只看未来增量不看沉没成本。",
      boundaries: "适用于资源稀缺、多方案互斥的个人与商业决策。",
      pitfalls: "把沉没成本算进当前选择导致持续止损失败。",
      myCases: "",
      sourceProductEnid: "p1",
      sourceProductTitle: "经济学课",
      sourceLessonKind: "course",
      sourceLessonEnid: "a1",
      sourceLessonTitle: "稀缺与选择",
      author: "薛兆丰",
      useCount: 0,
      createdAt: Date.now(),
      updatedAt: Date.now(),
    };
    const createModelSpy = vi.spyOn(api, "createModel").mockResolvedValue(createdModel);

    act(() => {
      root.render(
        <FeynmanDrawer
          open
          onClose={() => {}}
          lessonKind="course"
          lessonEnid="a1"
          lessonTitle="稀缺与选择"
          productEnid="p1"
          productTitle="经济学课"
          author="薛兆丰"
          onGenerateQuestions={async () => ({
            questions: [
              {
                id: "q1",
                question: "什么是机会成本？",
                hint: "想想放弃的代价",
                keyPoints: ["放弃的最大代价", "与沉没成本区别"],
              },
            ],
          })}
          onEvaluateAnswer={onEvaluateAnswer}
        />,
      );
    });
    await flush();

    // 不支持 SpeechRecognition 时不显示麦克风按钮
    expect(document.querySelector('[data-testid="feynman-mic-btn"]')).toBeNull();

    // 第 1 轮提交
    const ta = document.querySelector<HTMLTextAreaElement>('[data-testid="feynman-answer-input"]')!;
    act(() => {
      setTextareaValue(ta, "机会成本是我做选择时放弃的最大代价。");
    });
    const submitBtn = document.querySelector<HTMLButtonElement>('[data-testid="feynman-submit-btn"]')!;
    act(() => {
      submitBtn.click();
    });
    await flush();

    expect(followupSpy).toHaveBeenCalledTimes(1);
    expect(followupSpy).toHaveBeenNthCalledWith(
      1,
      expect.objectContaining({
        question: "什么是机会成本？",
        history: [{ role: "user", content: "机会成本是我做选择时放弃的最大代价。" }],
      }),
    );
    expect(document.querySelector('[data-testid="feynman-dialog"]')?.textContent).toContain(
      "那已经花出去、收不回来的钱算机会成本吗？",
    );

    // 第 2 轮继续答（带完整 history）
    const ta2 = document.querySelector<HTMLTextAreaElement>('[data-testid="feynman-answer-input"]')!;
    act(() => {
      setTextareaValue(ta2, "不算，那是沉没成本，决策只看未来收益和未来代价。");
    });
    act(() => {
      document.querySelector<HTMLButtonElement>('[data-testid="feynman-submit-btn"]')!.click();
    });
    await flush();

    expect(followupSpy).toHaveBeenCalledTimes(2);
    expect(followupSpy).toHaveBeenNthCalledWith(
      2,
      expect.objectContaining({
        question: "什么是机会成本？",
        history: [
          { role: "user", content: "机会成本是我做选择时放弃的最大代价。" },
          {
            role: "assistant",
            content: "你抓住了放弃代价的核心。\n那已经花出去、收不回来的钱算机会成本吗？",
          },
          { role: "user", content: "不算，那是沉没成本，决策只看未来收益和未来代价。" },
        ],
      }),
    );
    expect(document.querySelector('[data-testid="feynman-ready-hint"]')).not.toBeNull();

    // 结束并评分
    const gradeBtn = document.querySelector<HTMLButtonElement>('[data-testid="feynman-grade-btn"]')!;
    act(() => {
      gradeBtn.click();
    });
    await flush();

    expect(onEvaluateAnswer).toHaveBeenCalledTimes(1);
    const passedAnswer = onEvaluateAnswer.mock.calls[0][1] as string;
    expect(passedAnswer).toContain("机会成本是我做选择时放弃的最大代价。");
    expect(passedAnswer).toContain("不算，那是沉没成本，决策只看未来收益和未来代价。");
    expect(document.querySelector('[data-testid="feynman-evaluation"]')?.textContent).toContain("92");

    // 沉淀为思维模型
    const saveModelBtn = document.querySelector<HTMLButtonElement>(
      '[data-testid="feynman-save-model-btn"]',
    )!;
    act(() => {
      saveModelBtn.click();
    });
    await flush();

    expect(createModelSpy).toHaveBeenCalledTimes(1);
    expect(createModelSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        name: "机会成本决策法",
        summary: "所有选择的真实成本等于放弃了的最大代价，决策只看未来增量不看沉没成本。",
        boundaries: "适用于资源稀缺、多方案互斥的个人与商业决策。",
        pitfalls: "把沉没成本算进当前选择导致持续止损失败。",
        sourceProductEnid: "p1",
        sourceProductTitle: "经济学课",
        sourceLessonKind: "course",
        sourceLessonEnid: "a1",
        sourceLessonTitle: "稀缺与选择",
        author: "薛兆丰",
      }),
    );
    expect(
      useAppStore.getState().toasts.some((t) => t.message.includes("已沉淀为思维模型「机会成本决策法」")),
    ).toBe(true);
  });

  it("支持 SpeechRecognition 时显示麦克风按钮，实时展示 interim 并将 final 追加到答案", async () => {
    let instance: SpeechRecognitionLike | null = null;
    class FakeSpeechRecognition implements SpeechRecognitionLike {
      lang = "";
      continuous = false;
      interimResults = false;
      maxAlternatives = 1;
      onresult: SpeechRecognitionLike["onresult"] = null;
      onerror: SpeechRecognitionLike["onerror"] = null;
      onend: SpeechRecognitionLike["onend"] = null;
      start = vi.fn();
      stop = vi.fn(() => {
        this.onend?.();
      });
      constructor() {
        instance = this;
      }
    }
    (window as unknown as Record<string, unknown>).SpeechRecognition = FakeSpeechRecognition;

    act(() => {
      root.render(
        <FeynmanDrawer
          open
          onClose={() => {}}
          lessonKind="course"
          lessonEnid="a2"
          lessonTitle="边际思维"
          onGenerateQuestions={async () => ({
            questions: [{ id: "q2", question: "什么是边际成本？" }],
          })}
        />,
      );
    });
    await flush();

    const micBtn = document.querySelector<HTMLButtonElement>('[data-testid="feynman-mic-btn"]');
    expect(micBtn).not.toBeNull();

    act(() => {
      micBtn!.click();
    });
    expect(instance).not.toBeNull();
    expect(instance!.start).toHaveBeenCalledTimes(1);

    // 临时识别文本实时展示
    act(() => {
      instance!.onresult?.({
        resultIndex: 0,
        results: {
          length: 1,
          0: { isFinal: false, length: 1, 0: { transcript: "每增加一单位" } },
        },
      });
    });
    expect(document.querySelector('[data-testid="feynman-speech-interim"]')?.textContent).toContain(
      "每增加一单位",
    );

    // 终稿文本追加到答题框
    act(() => {
      instance!.onresult?.({
        resultIndex: 0,
        results: {
          length: 1,
          0: { isFinal: true, length: 1, 0: { transcript: "每增加一单位产出所增加的成本。" } },
        },
      });
    });
    const ta = document.querySelector<HTMLTextAreaElement>('[data-testid="feynman-answer-input"]')!;
    expect(ta.value).toBe("每增加一单位产出所增加的成本。");
  });
});

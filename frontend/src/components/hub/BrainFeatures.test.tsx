// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AiMemoryDialog } from "../settings/AiMemoryDialog";
import { SettingsBrainMcpPanel } from "../settings/SettingsBrainMcpPanel";
import { SettingsIntegrationsPanel } from "../settings/SettingsIntegrationsPanel";
import { SettingsQuickPrompts } from "../settings/SettingsQuickPrompts";
import { AskLibraryView } from "./AskLibraryView";
import { CourseMapModal } from "./CourseMapModal";
import { WeeklyDigestCard } from "./WeeklyDigestCard";
import { FeynmanDrawer } from "../companion/FeynmanDrawer";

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
    await new Promise((r) => setTimeout(r, 10));
  });
}

describe("终身学习大脑前端组件集成单测", () => {
  it("AiMemoryDialog 加载、编辑并保存 MEMORY.md", async () => {
    const loadMemory = vi.fn().mockResolvedValue({ content: "# 原始画像", updatedAt: 100 });
    const saveMemory = vi.fn().mockResolvedValue({ content: "# 更新画像", updatedAt: 200 });
    const onClose = vi.fn();

    act(() => {
      root.render(
        <AiMemoryDialog
          open
          onClose={onClose}
          loadMemory={loadMemory}
          saveMemory={saveMemory}
        />,
      );
    });
    await flush();

    const ta = document.querySelector<HTMLTextAreaElement>('[data-testid="ai-memory-input"]');
    expect(ta).toBeTruthy();
    expect(ta!.value).toBe("# 原始画像");

    act(() => {
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!;
      setter.call(ta, "# 更新画像");
      ta!.dispatchEvent(new Event("input", { bubbles: true }));
    });

    const saveBtn = document.querySelector<HTMLButtonElement>('[data-testid="ai-memory-save-btn"]');
    act(() => {
      saveBtn!.click();
    });
    await flush();

    expect(saveMemory).toHaveBeenCalledWith("# 更新画像");
    expect(onClose).toHaveBeenCalled();
  });

  it("SettingsQuickPrompts 展示默认指令并支持新增持久化", async () => {
    const savePrompts = vi.fn().mockImplementation(async (list) => ({ prompts: list }));
    act(() => {
      root.render(<SettingsQuickPrompts savePrompts={savePrompts} />);
    });
    await flush();

    expect(container.textContent).toContain("找漏洞");
    const addBtn = container.querySelector<HTMLButtonElement>('[data-testid="quick-prompts-add-btn"]');
    act(() => {
      addBtn!.click();
    });
    expect(container.querySelector('[data-testid="quick-prompts-editor"]')).toBeTruthy();
  });

  it("SettingsBrainMcpPanel 展示脱敏 Token 与 5 个只读工具，支持开关切换", async () => {
    const toggleEnabled = vi.fn().mockResolvedValue({
      enabled: true,
      running: true,
      endpointUrl: "http://127.0.0.1:41937/mcp",
      tokenMasked: "ddmcp_••••1234",
      hasToken: true,
      tools: [
        { name: "search_library", description: "search" },
        { name: "get_lesson", description: "lesson" },
        { name: "list_highlights", description: "highlights" },
        { name: "get_connections", description: "connections" },
        { name: "get_reading_memory", description: "memory" },
      ],
    });

    act(() => {
      root.render(<SettingsBrainMcpPanel toggleEnabled={toggleEnabled} />);
    });
    await flush();

    const sw = container.querySelector<HTMLButtonElement>('[data-testid="mcp-enable-switch"]');
    act(() => {
      sw!.click();
    });
    await flush();

    expect(toggleEnabled).toHaveBeenCalledWith(true);
    expect(container.textContent).toContain("search_library");
    expect(container.textContent).toContain("get_reading_memory");
  });

  it("SettingsIntegrationsPanel 支持 Obsidian 同步与 Anki 测试连接", async () => {
    const syncObsidian = vi.fn().mockResolvedValue({
      writtenFiles: 4,
      totalHighlights: 11,
      targetDir: "/tmp/vault/DedaoSip",
    });
    const testAnki = vi.fn().mockResolvedValue({
      ok: true,
      version: 6,
      deck: "细品得到 · 知识复习",
    });

    act(() => {
      root.render(
        <SettingsIntegrationsPanel
          loadObsidianConfig={async () => ({
            vaultPath: "/tmp/vault",
            folderName: "DedaoSip",
            includeElites: true,
          })}
          syncObsidian={syncObsidian}
          testAnki={testAnki}
        />,
      );
    });
    await flush();

    const syncBtn = container.querySelector<HTMLButtonElement>('[data-testid="obsidian-sync-btn"]');
    act(() => {
      syncBtn!.click();
    });
    await flush();
    expect(syncObsidian).toHaveBeenCalled();
    expect(container.querySelector('[data-testid="obsidian-feedback"]')?.textContent).toContain("写入 4 篇");

    const ankiBtn = container.querySelector<HTMLButtonElement>('[data-testid="anki-test-btn"]');
    act(() => {
      ankiBtn!.click();
    });
    await flush();
    expect(testAnki).toHaveBeenCalled();
    expect(container.querySelector('[data-testid="anki-feedback"]')?.textContent).toContain("AnkiConnect v6");
  });

  it("AskLibraryView 渲染流式对照报告、引用直达与存笔记", async () => {
    const onOpenCitation = vi.fn();
    const onSaveNote = vi.fn().mockResolvedValue(undefined);
    const onAsk = vi.fn().mockImplementation(async (_q, handlers) => {
      handlers.onCitations([
        {
          index: 1,
          productEnid: "p1",
          productTitle: "薛兆丰的经济学课",
          lessonKind: "course",
          lessonEnid: "a1",
          lessonTitle: "第 1 讲 · 稀缺与选择",
          author: "薛兆丰",
          blockIndex: 2,
          snippet: "成本是放弃了的最大代价。",
        },
      ]);
      handlers.onDelta("### 跨课结论\n\n机会成本决定选择 [1]。");
      handlers.onDone();
    });

    act(() => {
      root.render(
        <AskLibraryView
          initialQuestion="各位老师怎么看成本？"
          onAsk={onAsk}
          onOpenCitation={onOpenCitation}
          onSaveNote={onSaveNote}
        />,
      );
    });
    await flush();

    const submit = container.querySelector<HTMLButtonElement>('[data-testid="ask-library-submit-btn"]');
    act(() => {
      submit!.click();
    });
    await flush();

    expect(container.querySelector('[data-testid="ask-library-report"]')?.textContent).toContain("机会成本决定选择");
    const citeBtn = container.querySelector<HTMLButtonElement>('[data-testid="ask-citation-0"]');
    act(() => {
      citeBtn!.click();
    });
    expect(onOpenCitation).toHaveBeenCalledWith(expect.objectContaining({ lessonEnid: "a1", blockIndex: 2 }));

    const saveBtn = container.querySelector<HTMLButtonElement>('[data-testid="ask-library-save-note-btn"]');
    act(() => {
      saveBtn!.click();
    });
    await flush();
    expect(onSaveNote).toHaveBeenCalled();
  });

  it("CourseMapModal 展示速通路线与主题模块并支持跳转单讲", async () => {
    const onJumpLesson = vi.fn();
    const onClose = vi.fn();
    act(() => {
      root.render(
        <CourseMapModal
          open
          onClose={onClose}
          courseEnid="p1"
          courseTitle="经济学课"
          lessonLookup={{ a1: { title: "第 1 讲 · 稀缺与选择", orderNum: 1, isRead: true } }}
          initialData={{
            courseEnid: "p1",
            courseTitle: "经济学课",
            goal: "速通",
            clusters: [{ title: "基础框架", summary: "稀缺与成本", lessonEnids: ["a1"] }],
            quickPath: [{ lessonEnid: "a1", title: "第 1 讲 · 稀缺与选择", reason: "全课总纲" }],
          }}
          onJumpLesson={onJumpLesson}
        />,
      );
    });
    await flush();

    const routeBtn = document.querySelector<HTMLButtonElement>('[data-testid="course-map-route-0"]');
    act(() => {
      routeBtn!.click();
    });
    expect(onJumpLesson).toHaveBeenCalledWith("a1");
    expect(onClose).toHaveBeenCalled();
  });

  it("FeynmanDrawer 出题、提交点评并加入 FSRS 复习队列", async () => {
    const onAddToReview = vi.fn().mockResolvedValue(undefined);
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
          onGenerateQuestions={async () => ({
            questions: [{ id: "q1", question: "什么是机会成本？", hint: "想想放弃的代价" }],
          })}
          onEvaluateAnswer={async () => ({
            score: 90,
            strengths: ["定义准确"],
            blindSpots: ["可补充沉没成本区别"],
            modelAnswer: "成本是放弃了的最大代价。",
            suggestedCard: { front: "什么是机会成本？", back: "成本是放弃了的最大代价。" },
          })}
          onAddToReview={onAddToReview}
        />,
      );
    });
    await flush();

    const ta = document.querySelector<HTMLTextAreaElement>('[data-testid="feynman-answer-input"]');
    act(() => {
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!;
      setter.call(ta, "机会成本是做选择时放弃的最大代价。");
      ta!.dispatchEvent(new Event("input", { bubbles: true }));
    });

    const submitBtn = document.querySelector<HTMLButtonElement>('[data-testid="feynman-submit-btn"]');
    act(() => {
      submitBtn!.click();
    });
    await flush();

    expect(document.querySelector('[data-testid="feynman-evaluation"]')?.textContent).toContain("90");
    const addFsrsBtn = document.querySelector<HTMLButtonElement>('[data-testid="feynman-add-fsrs-btn"]');
    act(() => {
      addFsrsBtn!.click();
    });
    await flush();
    expect(onAddToReview).toHaveBeenCalledWith(
      expect.objectContaining({ sourceType: "feynman", front: "什么是机会成本？" }),
    );
  });

  it("WeeklyDigestCard 渲染周度指标、洞察与推荐收尾课程", async () => {
    const onOpenCourse = vi.fn();
    act(() => {
      root.render(
        <WeeklyDigestCard
          digest={{
            weekKey: "2026-W51",
            startDate: "2026-12-10",
            endDate: "2026-12-16",
            totalSeconds: 5400,
            activeDays: 4,
            lessonsStudied: 5,
            highlightsAdded: 9,
            notesAdded: 3,
            actionsCompleted: 2,
            actionsOpen: 1,
            summaryMarkdown: "本周重点围绕**经济学思维**展开。",
            recommendedFinishUp: [
              { enid: "p1", title: "薛兆丰的经济学课", author: "薛兆丰", kind: "course", progress: 65 },
            ],
          }}
          onOpenCourse={onOpenCourse}
        />,
      );
    });
    await flush();

    expect(container.textContent).toContain("2026-W51");
    expect(container.textContent).toContain("2 / 3");
    const courseBtn = container.querySelector<HTMLButtonElement>('[data-testid="digest-course-p1"]');
    act(() => {
      courseBtn!.click();
    });
    expect(onOpenCourse).toHaveBeenCalledWith(expect.objectContaining({ enid: "p1" }));
  });
});

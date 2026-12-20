// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  createMockActivitySnapshot,
  createMockDiagnosticsReport,
  createMockSyncConfig,
  createMockSyncStatus,
  type ActivitySnapshot,
} from "../../api/sipApi";
import type { StorageLike } from "../../utils/whatsNew";
import { AiArtifactCard } from "../companion/AiArtifactCard";
import { SettingsDiagnosticsCard } from "../settings/SettingsDiagnosticsCard";
import { SettingsSyncCard } from "../settings/SettingsSyncCard";
import { ActivityCenterDialog } from "./ActivityCenterDialog";
import { ShortcutsModal } from "./ShortcutsModal";
import { UpdateWhatsNewCard } from "./UpdateWhatsNewCard";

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
  document.body.innerHTML = "";
});

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await new Promise((r) => setTimeout(r, 10));
  });
}

describe("ActivityCenterDialog 活动与作品中心", () => {
  it("展示生成产出、支持按类型筛选与跳回原讲", async () => {
    const snap: ActivitySnapshot = createMockActivitySnapshot();
    const loadActivity = vi.fn().mockResolvedValue(snap);
    const onJumpTarget = vi.fn();
    const onClose = vi.fn();

    act(() => {
      root.render(
        <ActivityCenterDialog
          open
          onClose={onClose}
          onJumpTarget={onJumpTarget}
          loadActivity={loadActivity}
          pollMs={0}
        />,
      );
    });
    await flush();

    expect(loadActivity).toHaveBeenCalledTimes(1);
    expect(document.body.textContent).toContain("认知升级：为什么二阶思维更稀缺");
    expect(document.body.textContent).toContain("决策树与护城河结构图解");

    // 筛选仅视觉图解
    const imgFilter = document.querySelector<HTMLButtonElement>('[data-testid="activity-filter-image"]');
    act(() => {
      imgFilter!.click();
    });
    expect(document.querySelector('[data-testid="activity-artifact-art-vid-demo-1"]')).toBeNull();
    expect(document.querySelector('[data-testid="activity-artifact-art-img-demo-1"]')).toBeTruthy();

    // 跳回原讲
    const jumpBtn = document.querySelector<HTMLButtonElement>('[data-testid="activity-jump-art-img-demo-1"]');
    act(() => {
      jumpBtn!.click();
    });
    expect(onJumpTarget).toHaveBeenCalledWith(
      expect.objectContaining({
        targetKey: "course:demo-lesson-2",
        lessonEnid: "demo-lesson-2",
      }),
    );
    expect(onClose).toHaveBeenCalled();
  });

  it("切换至后台任务 Tab 后支持单条删除与安全清空已完成日志", async () => {
    let currentSnap: ActivitySnapshot = createMockActivitySnapshot();
    const loadActivity = vi.fn().mockImplementation(async () => ({
      artifacts: [...currentSnap.artifacts],
      tasks: [...currentSnap.tasks],
    }));
    const deleteTask = vi.fn().mockImplementation(async (id: string) => {
      currentSnap = {
        ...currentSnap,
        tasks: currentSnap.tasks.filter((t) => t.id !== id),
      };
      return { deleted: true, id };
    });
    const clearTasks = vi.fn().mockImplementation(async () => {
      const before = currentSnap.tasks.length;
      currentSnap = {
        ...currentSnap,
        tasks: currentSnap.tasks.filter((t) => t.live || t.status === "running"),
      };
      return { cleared: before - currentSnap.tasks.length };
    });

    act(() => {
      root.render(
        <ActivityCenterDialog
          open
          onClose={() => {}}
          loadActivity={loadActivity}
          deleteTask={deleteTask}
          clearTasks={clearTasks}
          pollMs={0}
        />,
      );
    });
    await flush();

    // 切到后台任务 Tab
    const tasksTab = document.querySelector<HTMLButtonElement>('[data-testid="activity-tab-tasks"]');
    act(() => {
      tasksTab!.click();
    });

    expect(document.body.textContent).toContain("离线建库 · 商业洞察力 30 讲");
    expect(document.body.textContent).toContain("云盘双向同步");

    // 删除单条持久化错误任务
    const delBtn = document.querySelector<HTMLButtonElement>('[data-testid="activity-task-delete-task-sync-1"]');
    expect(delBtn).toBeTruthy();
    act(() => {
      delBtn!.click();
    });
    await flush();
    expect(deleteTask).toHaveBeenCalledWith("task-sync-1");
    expect(document.querySelector('[data-testid="activity-task-task-sync-1"]')).toBeNull();

    // 安全清空已完成日志
    const clearBtn = document.querySelector<HTMLButtonElement>('[data-testid="activity-clear-tasks-btn"]');
    expect(clearBtn).toBeTruthy();
    act(() => {
      clearBtn!.click();
    });
    await flush();
    expect(clearTasks).toHaveBeenCalledTimes(1);
    expect(document.querySelector('[data-testid="activity-task-task-video-1"]')).toBeNull();
    // 实时运行中任务不受影响
    expect(document.querySelector('[data-testid="activity-task-task-prefetch-1"]')).toBeTruthy();
  });
});

describe("Sip Wave 1 新增交互组件集成单测", () => {
  it("AiArtifactCard 渲染思维导图，点击 [mm:ss] 回调 onSeekAudio 并可打开全屏画布", async () => {
    const onSeekAudio = vi.fn();
    act(() => {
      root.render(
        <AiArtifactCard
          artifact={{
            id: "art-mm-1",
            kind: "mindmap",
            title: "核心方法论",
            content: "- 核心方法论\n  - 第一步：界定问题 [03:20]\n  - 第二步：验证假设 [08:05]",
            complete: true,
          }}
          onSeekAudio={onSeekAudio}
        />,
      );
    });
    await flush();

    const tsBtn = container.querySelector<SVGGElement>('[data-seek-sec="200"]');
    expect(tsBtn).toBeTruthy();
    act(() => {
      tsBtn!.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });
    expect(onSeekAudio).toHaveBeenCalledWith(200);

    // 打开全屏画布弹窗
    const modalBtn = container.querySelector<HTMLButtonElement>('[data-testid="artifact-open-modal"]');
    act(() => {
      modalBtn!.click();
    });
    expect(document.querySelector('[data-testid="ai-artifact-modal"]')).toBeTruthy();
  });

  it("AiArtifactCard 的 HTML 预览使用沙盒 iframe（仅 allow-scripts）", () => {
    act(() => {
      root.render(
        <AiArtifactCard
          artifact={{
            id: "art-html-1",
            kind: "html",
            title: "计算器",
            content: "<p>Hello Sandbox</p>",
            complete: true,
          }}
        />,
      );
    });
    const iframe = container.querySelector<HTMLIFrameElement>('[data-testid="artifact-html-iframe"]');
    expect(iframe).toBeTruthy();
    expect(iframe!.getAttribute("sandbox")).toBe("allow-scripts");
  });

  it("SettingsSyncCard 支持模式切换、WebDAV 密码脱敏与连通性测试", async () => {
    const loadConfig = vi.fn().mockResolvedValue({
      ...createMockSyncConfig(),
      enabled: true,
      mode: "webdav",
      webdavUrl: "https://dav.jianguoyun.com/dav/DedaoSip/",
      webdavUser: "reader@example.com",
      hasPassword: true,
    });
    const loadStatus = vi.fn().mockResolvedValue(createMockSyncStatus());
    const testSync = vi.fn().mockResolvedValue({ ok: true, message: "WebDAV 连通正常", latencyMs: 68 });
    const saveConfig = vi.fn().mockImplementation(async (patch) => ({
      ...createMockSyncConfig(),
      ...patch,
      hasPassword: true,
    }));

    act(() => {
      root.render(
        <SettingsSyncCard
          loadConfig={loadConfig}
          loadStatus={loadStatus}
          testSync={testSync}
          saveConfig={saveConfig}
        />,
      );
    });
    await flush();

    expect(container.querySelector('[data-testid="sync-password-masked"]')).toBeTruthy();
    const testBtn = container.querySelector<HTMLButtonElement>('[data-testid="sync-test-btn"]');
    act(() => {
      testBtn!.click();
    });
    await flush();

    expect(testSync).toHaveBeenCalledTimes(1);
    expect(container.querySelector('[data-testid="sync-test-result"]')?.textContent).toContain("WebDAV 连通正常");
  });

  it("SettingsDiagnosticsCard 运行体检并分组展示 ok/warn/error 状态项", async () => {
    const report = createMockDiagnosticsReport();
    const runDiagnostics = vi.fn().mockResolvedValue(report);

    act(() => {
      root.render(<SettingsDiagnosticsCard runDiagnostics={runDiagnostics} />);
    });

    const runBtn = container.querySelector<HTMLButtonElement>('[data-testid="diagnostics-run-btn"]');
    act(() => {
      runBtn!.click();
    });
    await flush();

    expect(runDiagnostics).toHaveBeenCalledTimes(1);
    expect(container.querySelector('[data-testid="diagnostics-summary"]')?.textContent).toContain("正常 5");
    expect(container.querySelector('[data-testid="diagnostics-summary"]')?.textContent).toContain("提醒 2");
    expect(container.querySelector('[data-testid="diagnostics-copy-btn"]')).toBeTruthy();
  });

  it("ShortcutsModal 按平台适配 ⌘ 与 Ctrl 键帽，UpdateWhatsNewCard 记住已读版本", async () => {
    act(() => {
      root.render(<ShortcutsModal open onClose={() => {}} isMac={false} />);
    });
    expect(document.body.textContent).toContain("Ctrl");
    expect(document.body.textContent).not.toContain("⌘");

    const store = new Map<string, string>();
    const fakeStorage: StorageLike = {
      getItem: (k) => store.get(k) ?? null,
      setItem: (k, v) => void store.set(k, v),
    };

    act(() => {
      root.render(<UpdateWhatsNewCard currentVersion="1.4.0" storage={fakeStorage} />);
    });
    expect(container.querySelector('[data-testid="update-whats-new-card"]')).toBeTruthy();

    const ackBtn = container.querySelector<HTMLButtonElement>('[data-testid="whats-new-ack-btn"]');
    act(() => {
      ackBtn!.click();
    });
    expect(container.querySelector('[data-testid="update-whats-new-card"]')).toBeNull();
    expect(store.get("dedao-whats-new-seen-version")).toBe("1.4.0");
  });
});

// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type Highlight } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { KnowledgeView } from "../hub/KnowledgeView";
import { SettingsView } from "./SettingsView";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

let container: HTMLDivElement;
let root: Root;

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await new Promise((r) => setTimeout(r, 15));
  });
}

beforeEach(() => {
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
  useAppStore.setState({
    route: { view: "settings" },
    appInfo: { version: "1.0.0", dataDir: "~/.dedao-learn", loggedIn: true, ffmpeg: true, aiConfigured: false },
    toasts: [],
  });
});

afterEach(() => {
  act(() => {
    root.unmount();
  });
  container.remove();
  vi.restoreAllMocks();
});

describe("v1.0.0 release readiness interactions", () => {
  it("SettingsView checks for updates and shows download CTA when a newer version exists", async () => {
    vi.spyOn(api, "downloads").mockResolvedValue([]);
    vi.spyOn(api, "accounts").mockResolvedValue([]);
    vi.spyOn(api, "legacyData").mockResolvedValue({ hasLegacy: false, counts: {} } as never);
    const checkSpy = vi.spyOn(api, "checkUpdate").mockResolvedValue({
      currentVersion: "1.0.0",
      latestVersion: "1.1.0",
      hasUpdate: true,
      releasedAt: "2026-12-27",
      downloadUrl: "https://dedao.gundy.cn/downloads/DedaoSip-1.1.0-arm64.dmg",
      releasePageUrl: "https://dedao.gundy.cn/#download",
      checkedAt: 1798270000,
    });

    await act(async () => {
      root.render(<SettingsView />);
    });
    await flush();

    const btn = container.querySelector('[data-testid="check-update-btn"]') as HTMLButtonElement;
    expect(btn).not.toBeNull();
    expect(container.textContent).toContain("v1.0.0");

    await act(async () => {
      btn.click();
    });
    await flush();

    expect(checkSpy).toHaveBeenCalledWith(true);
    expect(container.textContent).toContain("发现新版本 v1.1.0");
    expect(container.textContent).toContain("下载 v1.1.0");
  });

  it("KnowledgeView requires inline confirmation before deleting a highlight that has a note", async () => {
    const notedHighlight: Highlight = {
      id: "hl_noted_1",
      productEnid: "p1",
      productTitle: "测试课程",
      lessonEnid: "l1",
      lessonKind: "course",
      lessonTitle: "第 1 讲",
      author: "作者",
      blockIndex: 0,
      startOffset: 0,
      endOffset: 8,
      text: "重要核心观点摘录",
      note: "这是不能误删的个人深度思考笔记",
      color: "amber",
      isQuote: false,
      audioTime: -1,
      createdAt: 1798270000,
      updatedAt: 1798270000,
    };
    vi.spyOn(api, "highlights").mockResolvedValue({ list: [notedHighlight], total: 1 });
    vi.spyOn(api, "actions").mockResolvedValue({ list: [], total: 0 } as never);
    const delSpy = vi.spyOn(api, "deleteHighlight").mockResolvedValue({} as never);
    useAppStore.setState({ route: { view: "knowledge" } });

    await act(async () => {
      root.render(<KnowledgeView />);
    });
    await flush();

    // 第 1 次点击删除：进入二次确认，不立即发删除请求
    const firstDel = container.querySelector('[data-testid="hl-delete-btn-hl_noted_1"]') as HTMLButtonElement;
    expect(firstDel).not.toBeNull();
    await act(async () => {
      firstDel.click();
    });
    await flush();
    expect(delSpy).not.toHaveBeenCalled();

    const confirmBtn = container.querySelector('[data-testid="hl-delete-confirm-hl_noted_1"]') as HTMLButtonElement;
    expect(confirmBtn).not.toBeNull();
    await act(async () => {
      confirmBtn.click();
    });
    await flush();
    expect(delSpy).toHaveBeenCalledTimes(1);
    expect(delSpy).toHaveBeenCalledWith("hl_noted_1");
  });
});

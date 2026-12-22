// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { LegacyClaimBanner } from "./LegacyClaimBanner";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

describe("LegacyClaimBanner", () => {
  let host: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    useAppStore.setState({
      loggedIn: true,
      user: { uidHazy: "u_1", nickname: "测试", avatar: "", todayStudyTime: 0, studySerialDays: 0 },
      toasts: [],
      highlightVersion: 0,
      libraryVersion: 0,
    });
    host = document.createElement("div");
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => root.unmount());
    host.remove();
    vi.restoreAllMocks();
  });

  it("renders banner when claimable, confirms via dialog, claims and hides banner", async () => {
    vi.spyOn(api, "legacyData").mockResolvedValue({
      hasLegacy: true,
      canClaim: true,
      counts: {
        highlights: 12,
        reviewCards: 3,
        actionItems: 2,
        studyPulses: 0,
        topics: 1,
        mentalModels: 0,
        aiThreads: 0,
        activities: 0,
        articleProgress: 0,
        productProgress: 0,
        hasMemory: true,
      },
    });
    const claimSpy = vi.spyOn(api, "claimLegacyData").mockResolvedValue({
      backupPath: "/data/backups/legacy-2026.db",
      claimed: {
        highlights: 12,
        reviewCards: 3,
        actionItems: 2,
        studyPulses: 0,
        topics: 1,
        mentalModels: 0,
        aiThreads: 0,
        activities: 0,
        articleProgress: 0,
        productProgress: 0,
        memoryClaimed: true,
      },
    });
    vi.spyOn(api, "libraryCounts").mockResolvedValue([]);
    const onClaimed = vi.fn();

    await act(async () => {
      root.render(<LegacyClaimBanner onClaimed={onClaimed} />);
      await Promise.resolve();
      await Promise.resolve();
    });

    const banner = host.querySelector('[data-testid="legacy-claim-banner"]');
    expect(banner).toBeTruthy();
    expect(banner?.textContent).toContain("12 条划线");
    expect(banner?.textContent).toContain("3 张复习卡");
    expect(banner?.textContent).toContain("AI 阅读记忆");

    await act(async () => {
      (host.querySelector('[data-testid="legacy-claim-open-btn"]') as HTMLButtonElement).click();
    });

    const dialog = document.body.querySelector('[role="dialog"]');
    expect(dialog).toBeTruthy();
    expect(dialog?.textContent).toContain("单人使用的旧版数据库");
    expect(dialog?.textContent).toContain("先创建本地数据库备份文件");

    await act(async () => {
      (document.body.querySelector('[data-testid="legacy-claim-confirm-btn"]') as HTMLButtonElement).click();
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(claimSpy).toHaveBeenCalledTimes(1);
    expect(host.querySelector('[data-testid="legacy-claim-banner"]')).toBeNull();
    expect(onClaimed).toHaveBeenCalledTimes(1);
    expect(useAppStore.getState().toasts.some((t) => t.message.includes("/data/backups/legacy-2026.db"))).toBe(true);
    expect(useAppStore.getState().highlightVersion).toBe(1);
    expect(useAppStore.getState().libraryVersion).toBe(1);
  });

  it("stays hidden when canClaim is false or logged out", async () => {
    vi.spyOn(api, "legacyData").mockResolvedValue({
      hasLegacy: true,
      canClaim: false,
      counts: {
        highlights: 5,
        reviewCards: 0,
        actionItems: 0,
        studyPulses: 0,
        topics: 0,
        mentalModels: 0,
        aiThreads: 0,
        activities: 0,
        articleProgress: 0,
        productProgress: 0,
        hasMemory: false,
      },
    });
    await act(async () => {
      root.render(<LegacyClaimBanner />);
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(host.querySelector('[data-testid="legacy-claim-banner"]')).toBeNull();
  });
});

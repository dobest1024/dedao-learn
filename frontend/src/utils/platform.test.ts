import { describe, expect, it } from "vitest";
import {
  fileManagerName,
  formatShortcut,
  isMacPlatform,
  isMacWails,
  isWindowsPlatform,
  localTtsLabel,
  modKeyLabel,
  obsidianVaultPlaceholder,
  revealFolderLabel,
} from "./platform";

describe("platform utils", () => {
  const macNav = { platform: "MacIntel", userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)" };
  const winNav = { platform: "Win32", userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64)" };
  const linuxNav = { platform: "Linux x86_64", userAgent: "Mozilla/5.0 (X11; Linux x86_64)" };

  it("detects macOS and Windows accurately", () => {
    expect(isMacPlatform(macNav)).toBe(true);
    expect(isWindowsPlatform(macNav)).toBe(false);
    expect(isMacPlatform(winNav)).toBe(false);
    expect(isWindowsPlatform(winNav)).toBe(true);
    expect(isMacPlatform(linuxNav)).toBe(false);
    expect(isWindowsPlatform(linuxNav)).toBe(false);
  });

  it("applies traffic-light inset only on macOS Wails", () => {
    expect(isMacWails(true, macNav)).toBe(true);
    expect(isMacWails(false, macNav)).toBe(false);
    expect(isMacWails(true, winNav)).toBe(false);
    expect(isMacWails(true, linuxNav)).toBe(false);
  });

  it("formats shortcuts and labels per platform", () => {
    expect(modKeyLabel(macNav)).toBe("⌘");
    expect(modKeyLabel(winNav)).toBe("Ctrl+");
    expect(formatShortcut("K", macNav)).toBe("⌘K");
    expect(formatShortcut("K", winNav)).toBe("Ctrl+K");
    expect(formatShortcut("Enter", macNav)).toBe("⌘+Enter");
    expect(formatShortcut("Enter", winNav)).toBe("Ctrl+Enter");

    expect(fileManagerName(macNav)).toBe("Finder");
    expect(fileManagerName(winNav)).toBe("资源管理器");
    expect(revealFolderLabel(winNav)).toBe("在 资源管理器 中显示");

    expect(obsidianVaultPlaceholder(macNav)).toContain("/Users/");
    expect(obsidianVaultPlaceholder(winNav)).toContain("C:\\Users\\");

    expect(localTtsLabel(macNav)).toContain("macOS");
    expect(localTtsLabel(winNav)).toContain("Windows");
  });
});

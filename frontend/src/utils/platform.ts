/** 跨平台（macOS / Windows / Linux）检测与文案适配工具 */

interface NavigatorLike {
  platform?: string;
  userAgent?: string;
  userAgentData?: { platform?: string };
}

function readPlatformString(nav?: NavigatorLike): string {
  const n: NavigatorLike | undefined =
    nav ?? (typeof navigator !== "undefined" ? (navigator as NavigatorLike) : undefined);
  if (!n) return "";
  return `${n.userAgentData?.platform ?? ""} ${n.platform ?? ""} ${n.userAgent ?? ""}`;
}

export function isMacPlatform(nav?: NavigatorLike): boolean {
  const s = readPlatformString(nav);
  return /mac|iphone|ipad|ipod|darwin/i.test(s);
}

export function isWindowsPlatform(nav?: NavigatorLike): boolean {
  const s = readPlatformString(nav);
  return /win/i.test(s);
}

export function detectWailsHost(): boolean {
  if (typeof window === "undefined") return false;
  if ((window as unknown as { go?: { main?: { App?: unknown } } }).go?.main?.App) return true;
  if (/wails/i.test(window.location.origin)) return true;
  if (new URLSearchParams(window.location.search).get("wails") === "1") return true;
  return false;
}

/** 仅 macOS Wails 桌面端需要为左上角红绿灯留出 84px 安全边距；Windows 窗口控制键在右上角 */
export function isMacWails(isWails?: boolean, nav?: NavigatorLike): boolean {
  const wails = isWails ?? detectWailsHost();
  return wails && isMacPlatform(nav);
}

export function modKeyLabel(nav?: NavigatorLike): string {
  return isMacPlatform(nav) ? "⌘" : "Ctrl+";
}

export function formatShortcut(key: string, nav?: NavigatorLike): string {
  const isMac = isMacPlatform(nav);
  if (isMac) {
    return key.length > 1 ? `⌘+${key}` : `⌘${key}`;
  }
  return `Ctrl+${key}`;
}

export function fileManagerName(nav?: NavigatorLike): string {
  if (isMacPlatform(nav)) return "Finder";
  if (isWindowsPlatform(nav)) return "资源管理器";
  return "文件管理器";
}

export function revealFolderLabel(nav?: NavigatorLike): string {
  return `在 ${fileManagerName(nav)} 中显示`;
}

export function obsidianVaultPlaceholder(nav?: NavigatorLike): string {
  return isWindowsPlatform(nav)
    ? "C:\\Users\\you\\Documents\\ObsidianVault"
    : "/Users/you/Documents/ObsidianVault";
}

export function localTtsLabel(nav?: NavigatorLike): string {
  if (isMacPlatform(nav)) return "macOS 本地语音合成";
  if (isWindowsPlatform(nav)) return "Windows 本地语音合成";
  return "系统本地语音合成";
}

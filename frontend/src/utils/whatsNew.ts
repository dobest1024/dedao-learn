/**
 * 细品得到 · 版本更新亮点数据与已读状态持久化（localStorage）。
 */

export interface WhatsNewItem {
  title: string;
  description: string;
}

export interface WhatsNewRelease {
  version: string;
  date: string;
  headline: string;
  summary: string;
  items: WhatsNewItem[];
}

export const WHATS_NEW_STORAGE_KEY = "dedao-whats-new-seen-version";

export const WHATS_NEW_RELEASES: readonly WhatsNewRelease[] = [
  {
    version: "1.4.0",
    date: "2026-12",
    headline: "交互图解、多端云同步与本地体检上线",
    summary: "借鉴 Sip 轻纸感阅读体验，新增思维导图溯源、作品任务中心、零服务器云同步与一键体检。",
    items: [
      {
        title: "AI 交互式思维导图与思考折叠",
        description: "伴读输出自动折叠思考过程，支持导图/SVG/HTML 卡片预览、点击 [mm:ss] 跳回原声与一键导出 PNG/HTML。",
      },
      {
        title: "活动与作品中心",
        description: "集中查看已生成的讲解视频与视觉图解，实时追踪离线建库、同步等后台任务并一键跳回原讲。",
      },
      {
        title: "零服务器多端云同步",
        description: "支持 iCloud / OneDrive / 坚果云本机云盘文件夹与标准 WebDAV，分域增量双向合并。",
      },
      {
        title: "本地体检（Doctor）与快捷键速查",
        description: "设置页一键检查数据库、AI、向量检索、视频环境与同步状态，按 ? 随时查看快捷键。",
      },
    ],
  },
] as const;

export const LATEST_WHATS_NEW: WhatsNewRelease = WHATS_NEW_RELEASES[0];

export interface StorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

function resolveStorage(storage?: StorageLike | null): StorageLike | null {
  if (storage !== undefined) return storage;
  if (typeof window === "undefined") return null;
  try {
    return window.localStorage ?? null;
  } catch {
    return null;
  }
}

export function getWhatsNewForVersion(version?: string): WhatsNewRelease {
  if (version) {
    const exact = WHATS_NEW_RELEASES.find((r) => r.version === version);
    if (exact) return exact;
  }
  return LATEST_WHATS_NEW;
}

export function getSeenWhatsNewVersion(storage?: StorageLike | null): string | null {
  const s = resolveStorage(storage);
  if (!s) return null;
  try {
    return s.getItem(WHATS_NEW_STORAGE_KEY);
  } catch {
    return null;
  }
}

export function markWhatsNewSeen(version: string, storage?: StorageLike | null): void {
  const s = resolveStorage(storage);
  if (!s) return;
  try {
    s.setItem(WHATS_NEW_STORAGE_KEY, version);
  } catch {
    // 忽略隐私模式或配额异常
  }
}

export function hasUnreadWhatsNew(
  currentVersion: string = LATEST_WHATS_NEW.version,
  storage?: StorageLike | null,
): boolean {
  const seen = getSeenWhatsNewVersion(storage);
  return seen !== currentVersion;
}

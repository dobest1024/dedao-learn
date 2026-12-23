/**
 * Wails v3 桌面桥接层。
 * - 优先使用 window.go?.main?.App（兼容单测 mock）；
 * - Wails v3 宿主下按需动态导入 @wailsio/runtime（避免浏览器模式静态导入时初始化 window._wails）；
 * - 浏览器模式（cmd/server）安全返回 null/undefined，不抛错。
 */

interface LegacyDesktopApp {
  APIBase?: () => Promise<string> | string;
  ReadClip?: (text: string) => Promise<string>;
  CancelRead?: () => Promise<void> | void;
  SaveStudyPDF?: (title: string, data: string) => Promise<boolean>;
  SaveImage?: (filename: string, data: string) => Promise<boolean>;
}

function getLegacyApp(): LegacyDesktopApp | undefined {
  if (typeof window === "undefined") return undefined;
  return window.go?.main?.App;
}

/** 检测是否运行在 Wails v3 桌面宿主或已注入 desktop mock 中 */
export function isWailsRuntime(): boolean {
  if (typeof window === "undefined") return false;
  if (getLegacyApp()) return true;
  const w = window as unknown as { _wails?: unknown; wails?: unknown };
  if (w._wails || w.wails) return true;
  if (/wails/i.test(window.location.origin)) return true;
  if (new URLSearchParams(window.location.search).get("wails") === "1") return true;
  return false;
}

/** 判断当前环境是否处于需要走 @wailsio/runtime 的 Wails v3 原生宿主 */
function isWailsV3Host(): boolean {
  if (typeof window === "undefined") return false;
  if (getLegacyApp()) return false;
  return isWailsRuntime();
}

let runtimeCallPromise: Promise<typeof import("@wailsio/runtime").Call> | null = null;

async function getRuntimeCall(): Promise<typeof import("@wailsio/runtime").Call> {
  if (!runtimeCallPromise) {
    runtimeCallPromise = import("@wailsio/runtime")
      .then((mod) => mod.Call)
      .catch((err) => {
        runtimeCallPromise = null;
        throw err;
      });
  }
  return runtimeCallPromise;
}

async function callByName<T>(methodName: string, ...args: unknown[]): Promise<T> {
  const Call = await getRuntimeCall();
  return (await Call.ByName(methodName, ...args)) as T;
}

/** 获取桌面端内嵌 HTTP 服务根地址；浏览器模式返回 null */
export async function getDesktopApiBase(): Promise<string | null> {
  const legacy = getLegacyApp()?.APIBase;
  if (legacy) {
    const val = await legacy();
    return val ? String(val) : null;
  }
  if (!isWailsV3Host()) return null;
  try {
    const val = await callByName<string>("main.App.APIBase");
    return val ? String(val) : null;
  } catch {
    return null;
  }
}

export function hasDesktopReadClip(): boolean {
  return Boolean(getLegacyApp()?.ReadClip) || isWailsV3Host();
}

/** 调用桌面端本地 TTS 合成单段音频（返回 base64 WAV）；浏览器模式返回 null */
export async function readDesktopClip(text: string): Promise<string | null> {
  const legacy = getLegacyApp()?.ReadClip;
  if (legacy) {
    return await legacy(text);
  }
  if (!isWailsV3Host()) return null;
  return await callByName<string>("main.App.ReadClip", text);
}

/** 取消正在进行的桌面端 TTS 合成任务 */
export function cancelDesktopRead(): void {
  const legacy = getLegacyApp()?.CancelRead;
  if (legacy) {
    try {
      const res = legacy();
      if (res && typeof (res as Promise<void>).catch === "function") {
        void (res as Promise<void>).catch(() => {});
      }
    } catch {}
    return;
  }
  if (!isWailsV3Host()) return;
  void callByName<void>("main.App.CancelRead").catch(() => {});
}

export function hasDesktopSaveStudyPdf(): boolean {
  return Boolean(getLegacyApp()?.SaveStudyPDF) || isWailsV3Host();
}

/** 调用桌面端原生保存对话框写入 PDF；返回 null 表示非桌面环境，返回 false 表示用户取消 */
export async function saveDesktopStudyPdf(title: string, base64: string): Promise<boolean | null> {
  const legacy = getLegacyApp()?.SaveStudyPDF;
  if (legacy) {
    return await legacy(title, base64);
  }
  if (!isWailsV3Host()) return null;
  return await callByName<boolean>("main.App.SaveStudyPDF", title, base64);
}

/** 调用桌面端原生保存对话框写入图片；返回 null 表示非桌面环境，返回 false 表示用户取消 */
export async function saveDesktopImage(filename: string, base64: string): Promise<boolean | null> {
  const legacy = getLegacyApp()?.SaveImage;
  if (legacy) {
    return await legacy(filename, base64);
  }
  if (!isWailsV3Host()) return null;
  return await callByName<boolean>("main.App.SaveImage", filename, base64);
}

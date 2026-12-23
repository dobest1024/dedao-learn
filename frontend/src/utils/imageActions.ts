/**
 * 图片复制与保存工具：
 * - buildImageFilename：根据 alt、URL 路径与 MIME 类型生成跨平台安全文件名（上限 64 字符）；
 * - copyImageToClipboard：转为 PNG 后写入剪贴板（Wails 宿主直走原生后端，浏览器优先 ClipboardItem）；
 * - saveImageToDisk：保留原始格式与画质保存（Wails 走原生保存对话框，浏览器触发下载）。
 */

import { api } from "../api/client";
import { isWailsRuntime, saveDesktopImage } from "./desktopBridge";

const MIME_TO_EXT: Record<string, string> = {
  "image/png": ".png",
  "image/jpeg": ".jpg",
  "image/jpg": ".jpg",
  "image/webp": ".webp",
  "image/gif": ".gif",
  "image/svg+xml": ".svg",
};

const KNOWN_EXT_RE = /\.(png|jpe?g|webp|gif|svg)$/i;
const INVALID_FS_CHARS_RE = /[\\/:*?"<>|\u0000-\u001f]+/g;

function normalizeMime(mimeType?: string): string {
  return (mimeType || "").split(";")[0].trim().toLowerCase();
}

function extractUrlBasename(src: string): string {
  const raw = (src || "").trim();
  if (!raw || raw.startsWith("data:") || raw.startsWith("blob:")) return "";
  try {
    let parsed = new URL(raw, "http://localhost");
    if (parsed.pathname === "/api/img") {
      const proxied = parsed.searchParams.get("u");
      if (proxied) {
        parsed = new URL(proxied, "http://localhost");
      }
    }
    const seg = parsed.pathname.split("/").filter(Boolean).pop() || "";
    try {
      return decodeURIComponent(seg);
    } catch {
      return seg;
    }
  } catch {
    return "";
  }
}

/** 生成跨平台安全的图片文件名（最多 64 字符，默认回退 "图片.<ext>"）。 */
export function buildImageFilename(src: string, alt?: string, mimeType?: string): string {
  const mime = normalizeMime(mimeType);
  const urlBase = extractUrlBasename(src);
  const urlExtMatch = urlBase.match(KNOWN_EXT_RE);

  let ext = MIME_TO_EXT[mime];
  if (!ext) {
    if (urlExtMatch) {
      const lower = urlExtMatch[1].toLowerCase();
      ext = lower === "jpeg" ? ".jpg" : `.${lower}`;
    } else {
      ext = ".png";
    }
  }

  let stem = (alt || "").trim() || urlBase;
  stem = stem.replace(KNOWN_EXT_RE, "");
  stem = stem.replace(INVALID_FS_CHARS_RE, "").trim();
  stem = stem.replace(/^[.\s]+|[.\s]+$/g, "");

  const maxStemLen = Math.max(1, 64 - ext.length);
  const chars = Array.from(stem);
  if (chars.length > maxStemLen) {
    stem = chars.slice(0, maxStemLen).join("").replace(/[.\s]+$/g, "");
  }

  if (!stem) {
    stem = "图片";
  }
  return `${stem}${ext}`;
}

function blobToDataUri(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(typeof reader.result === "string" ? reader.result : "");
    reader.onerror = () => reject(reader.error || new Error("读取图片数据失败"));
    reader.readAsDataURL(blob);
  });
}

async function blobToPng(blob: Blob): Promise<{ pngBlob: Blob; pngDataUri: string }> {
  const mime = normalizeMime(blob.type);
  if (mime === "image/png") {
    const pngDataUri = await blobToDataUri(blob);
    return { pngBlob: blob, pngDataUri };
  }

  const objectUrl = URL.createObjectURL(blob);
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image();
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error("图片解码失败"));
      el.src = objectUrl;
    });
    const width = img.naturalWidth || img.width;
    const height = img.naturalHeight || img.height;
    if (!width || !height) {
      throw new Error("无法获取图片尺寸");
    }
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      throw new Error("浏览器不支持画布转换");
    }
    ctx.drawImage(img, 0, 0, width, height);
    const pngDataUri = canvas.toDataURL("image/png");
    const pngBlob = await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob(
        (b) => (b ? resolve(b) : reject(new Error("PNG 编码失败"))),
        "image/png",
      );
    });
    return { pngBlob, pngDataUri };
  } finally {
    URL.revokeObjectURL(objectUrl);
  }
}

/** 将图片以 PNG 格式写入系统剪贴板。 */
export async function copyImageToClipboard(src: string): Promise<void> {
  const resp = await fetch(src);
  if (!resp.ok) {
    throw new Error(`图片获取失败（${resp.status}）`);
  }
  const blob = await resp.blob();
  const { pngBlob, pngDataUri } = await blobToPng(blob);

  if (isWailsRuntime()) {
    await api.posterToClipboard(pngDataUri);
    return;
  }

  if (typeof navigator !== "undefined" && navigator.clipboard?.write && typeof ClipboardItem !== "undefined") {
    try {
      await navigator.clipboard.write([new ClipboardItem({ "image/png": pngBlob })]);
      return;
    } catch {
      // 浏览器权限或格式受限时回退到后端原生剪贴板接口
    }
  }

  await api.posterToClipboard(pngDataUri);
}

/** 保存原始图片到本地；返回 true 表示已保存/已触发下载，false 表示用户取消。 */
export async function saveImageToDisk(src: string, alt?: string): Promise<boolean> {
  const resp = await fetch(src);
  if (!resp.ok) {
    throw new Error(`图片获取失败（${resp.status}）`);
  }
  const blob = await resp.blob();
  const mime = resp.headers?.get("content-type") || blob.type || "";
  const filename = buildImageFilename(src, alt, mime);
  const dataUri = await blobToDataUri(blob);
  const commaIdx = dataUri.indexOf(",");
  const base64 = commaIdx >= 0 ? dataUri.slice(commaIdx + 1) : dataUri;

  const res = await saveDesktopImage(filename, base64);
  if (typeof res === "boolean") {
    return res;
  }

  const objectUrl = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = objectUrl;
  a.download = filename;
  a.style.display = "none";
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(objectUrl), 0);
  return true;
}

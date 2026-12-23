// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import * as desktopBridge from "./desktopBridge";
import { buildImageFilename, copyImageToClipboard, saveImageToDisk } from "./imageActions";

describe("imageActions", () => {
  const origFetch = globalThis.fetch;
  const origClipboard = navigator.clipboard;
  const origClipboardItem = (globalThis as Record<string, unknown>).ClipboardItem;
  const origCreateObjectURL = URL.createObjectURL;
  const origRevokeObjectURL = URL.revokeObjectURL;

  afterEach(() => {
    vi.restoreAllMocks();
    globalThis.fetch = origFetch;
    Object.defineProperty(navigator, "clipboard", { value: origClipboard, configurable: true });
    if (origClipboardItem === undefined) {
      delete (globalThis as Record<string, unknown>).ClipboardItem;
    } else {
      (globalThis as Record<string, unknown>).ClipboardItem = origClipboardItem;
    }
    URL.createObjectURL = origCreateObjectURL;
    URL.revokeObjectURL = origRevokeObjectURL;
  });

  describe("buildImageFilename", () => {
    it("prefers alt text, strips invalid FS chars, and maps mime type", () => {
      expect(buildImageFilename("https://cdn.test/a.webp", '思考:框架/图*?"<>|', "image/png")).toBe(
        "思考框架图.png",
      );
      expect(buildImageFilename("https://cdn.test/photo", "封面", "image/jpeg; charset=utf-8")).toBe(
        "封面.jpg",
      );
      expect(buildImageFilename("https://cdn.test/anim", "动图", "image/gif")).toBe("动图.gif");
      expect(buildImageFilename("https://cdn.test/vec", "矢量", "image/svg+xml")).toBe("矢量.svg");
      expect(buildImageFilename("https://cdn.test/pic", "网页图", "image/webp")).toBe("网页图.webp");
    });

    it("falls back to URL pathname (including /api/img?u= proxy) and defaults to 图片.<ext>", () => {
      expect(
        buildImageFilename("/api/img?u=" + encodeURIComponent("https://img.test/notes/机会成本.png"), "", "image/jpeg"),
      ).toBe("机会成本.jpg");
      expect(buildImageFilename("data:image/webp;base64,AAAA", "", "image/webp")).toBe("图片.webp");
      expect(buildImageFilename("https://img.test/", ':*?"<>|', "image/png")).toBe("图片.png");
    });

    it("caps filename length at 64 chars including extension", () => {
      const longAlt = "这是一段非常非常长的图片说明文字".repeat(6);
      const name = buildImageFilename("https://img.test/x.png", longAlt, "image/webp");
      expect(Array.from(name).length).toBeLessThanOrEqual(64);
      expect(name.endsWith(".webp")).toBe(true);
    });
  });

  describe("copyImageToClipboard", () => {
    it("calls api.posterToClipboard directly in Wails desktop mode", async () => {
      const pngBlob = new Blob([new Uint8Array([137, 80, 78, 71])], { type: "image/png" });
      globalThis.fetch = vi.fn().mockResolvedValue(
        new Response(pngBlob, { status: 200, headers: { "content-type": "image/png" } }),
      );
      vi.spyOn(desktopBridge, "isWailsRuntime").mockReturnValue(true);
      const clipSpy = vi.spyOn(api, "posterToClipboard").mockResolvedValue({});

      await copyImageToClipboard("https://img.test/a.png");
      expect(clipSpy).toHaveBeenCalledTimes(1);
      expect(clipSpy.mock.calls[0][0]).toMatch(/^data:image\/png;base64,/);
    });

    it("uses navigator.clipboard.write in browser mode and falls back on error", async () => {
      const pngBlob = new Blob([new Uint8Array([137, 80, 78, 71])], { type: "image/png" });
      globalThis.fetch = vi.fn().mockImplementation(() =>
        Promise.resolve(new Response(pngBlob, { status: 200, headers: { "content-type": "image/png" } })),
      );
      vi.spyOn(desktopBridge, "isWailsRuntime").mockReturnValue(false);

      const writeMock = vi.fn().mockResolvedValue(undefined);
      Object.defineProperty(navigator, "clipboard", {
        value: { write: writeMock },
        configurable: true,
      });
      class MockClipboardItem {
        data: Record<string, Blob>;
        constructor(data: Record<string, Blob>) {
          this.data = data;
        }
      }
      (globalThis as Record<string, unknown>).ClipboardItem = MockClipboardItem;
      const clipSpy = vi.spyOn(api, "posterToClipboard").mockResolvedValue({});

      await copyImageToClipboard("https://img.test/b.png");
      expect(writeMock).toHaveBeenCalledTimes(1);
      expect(clipSpy).not.toHaveBeenCalled();

      // 浏览器写入失败时自动回退到 posterToClipboard
      writeMock.mockRejectedValueOnce(new Error("permission denied"));
      await copyImageToClipboard("https://img.test/b.png");
      expect(clipSpy).toHaveBeenCalledTimes(1);
    });
  });

  describe("saveImageToDisk", () => {
    it("returns desktop save boolean directly (false when canceled)", async () => {
      const jpgBlob = new Blob([new Uint8Array([255, 216, 255])], { type: "image/jpeg" });
      globalThis.fetch = vi.fn().mockResolvedValue(
        new Response(jpgBlob, { status: 200, headers: { "content-type": "image/jpeg" } }),
      );
      const saveSpy = vi.spyOn(desktopBridge, "saveDesktopImage").mockResolvedValue(false);

      const result = await saveImageToDisk("https://img.test/photo.jpg", "我的照片");
      expect(result).toBe(false);
      expect(saveSpy).toHaveBeenCalledTimes(1);
      expect(saveSpy.mock.calls[0][0]).toBe("我的照片.jpg");
      expect(saveSpy.mock.calls[0][1]).toBeTruthy();
    });

    it("triggers anchor download and returns true in browser mode", async () => {
      const webpBlob = new Blob([new Uint8Array([82, 73, 70, 70])], { type: "image/webp" });
      globalThis.fetch = vi.fn().mockResolvedValue(
        new Response(webpBlob, { status: 200, headers: { "content-type": "image/webp" } }),
      );
      vi.spyOn(desktopBridge, "saveDesktopImage").mockResolvedValue(null);
      URL.createObjectURL = vi.fn().mockReturnValue("blob:mock-url");
      URL.revokeObjectURL = vi.fn();

      const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
      const result = await saveImageToDisk("https://img.test/cover.webp", "封面");
      expect(result).toBe(true);
      expect(clickSpy).toHaveBeenCalledTimes(1);
    });
  });
});

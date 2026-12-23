// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";

const byNameMock = vi.fn();

vi.mock("@wailsio/runtime", () => ({
  Call: {
    ByName: (...args: unknown[]) => byNameMock(...args),
  },
}));

import {
  cancelDesktopRead,
  getDesktopApiBase,
  hasDesktopReadClip,
  hasDesktopSaveStudyPdf,
  isWailsRuntime,
  readDesktopClip,
  saveDesktopImage,
  saveDesktopStudyPdf,
} from "./desktopBridge";

type WailsWindow = Window & { _wails?: unknown; wails?: unknown };

describe("desktopBridge", () => {
  const origGo = window.go;
  const origWails = (window as WailsWindow)._wails;
  const origWailsLower = (window as WailsWindow).wails;

  afterEach(() => {
    vi.clearAllMocks();
    window.go = origGo;
    (window as WailsWindow)._wails = origWails;
    (window as WailsWindow).wails = origWailsLower;
    window.history.replaceState({}, "", "/");
  });

  it("returns safe nulls in browser mode without invoking @wailsio/runtime", async () => {
    window.go = undefined;
    delete (window as WailsWindow)._wails;
    delete (window as WailsWindow).wails;

    expect(isWailsRuntime()).toBe(false);
    expect(hasDesktopReadClip()).toBe(false);
    expect(hasDesktopSaveStudyPdf()).toBe(false);
    expect(await getDesktopApiBase()).toBeNull();
    expect(await readDesktopClip("你好")).toBeNull();
    expect(await saveDesktopStudyPdf("标题", "JVBERi0=")).toBeNull();
    expect(await saveDesktopImage("图.png", "iVBORw0KGgo=")).toBeNull();
    cancelDesktopRead();
    expect(byNameMock).not.toHaveBeenCalled();
  });

  it("prefers window.go.main.App when present (unit test compatibility)", async () => {
    const apiBase = vi.fn().mockResolvedValue("http://127.0.0.1:54321");
    const readClip = vi.fn().mockResolvedValue("UklGRg==");
    const cancelRead = vi.fn().mockResolvedValue(undefined);
    const savePdf = vi.fn().mockResolvedValue(true);
    const saveImage = vi.fn().mockResolvedValue(true);

    delete (window as WailsWindow)._wails;
    window.go = {
      main: {
        App: {
          APIBase: apiBase,
          ReadClip: readClip,
          CancelRead: cancelRead,
          SaveStudyPDF: savePdf,
          SaveImage: saveImage,
        },
      },
    };

    expect(isWailsRuntime()).toBe(true);
    expect(hasDesktopReadClip()).toBe(true);
    expect(hasDesktopSaveStudyPdf()).toBe(true);
    expect(await getDesktopApiBase()).toBe("http://127.0.0.1:54321");
    expect(await readDesktopClip("测试朗读")).toBe("UklGRg==");
    cancelDesktopRead();
    expect(await saveDesktopStudyPdf("讲义", "JVBERi0=")).toBe(true);
    expect(await saveDesktopImage("配图.png", "iVBORw0KGgo=")).toBe(true);

    expect(apiBase).toHaveBeenCalledTimes(1);
    expect(readClip).toHaveBeenCalledWith("测试朗读");
    expect(cancelRead).toHaveBeenCalledTimes(1);
    expect(savePdf).toHaveBeenCalledWith("讲义", "JVBERi0=");
    expect(saveImage).toHaveBeenCalledWith("配图.png", "iVBORw0KGgo=");
    expect(byNameMock).not.toHaveBeenCalled();
  });

  it("invokes @wailsio/runtime Call.ByName in Wails v3 host mode", async () => {
    window.go = undefined;
    (window as WailsWindow)._wails = { environment: { OS: "darwin" } };
    byNameMock.mockImplementation(async (name: string) => {
      if (name === "main.App.APIBase") return "http://127.0.0.1:60001";
      if (name === "main.App.ReadClip") return "V0FW";
      if (name === "main.App.SaveStudyPDF") return false;
      if (name === "main.App.SaveImage") return true;
      return undefined;
    });

    expect(isWailsRuntime()).toBe(true);
    expect(hasDesktopReadClip()).toBe(true);
    expect(hasDesktopSaveStudyPdf()).toBe(true);
    expect(await getDesktopApiBase()).toBe("http://127.0.0.1:60001");
    expect(await readDesktopClip("文稿")).toBe("V0FW");
    expect(await saveDesktopStudyPdf("导出", "JVBERi0=")).toBe(false);
    expect(await saveDesktopImage("配图.jpg", "/9j/4AAQ")).toBe(true);
    cancelDesktopRead();

    await vi.waitFor(() => {
      expect(byNameMock).toHaveBeenCalledWith("main.App.CancelRead");
    });
    expect(byNameMock).toHaveBeenCalledWith("main.App.APIBase");
    expect(byNameMock).toHaveBeenCalledWith("main.App.ReadClip", "文稿");
    expect(byNameMock).toHaveBeenCalledWith("main.App.SaveStudyPDF", "导出", "JVBERi0=");
    expect(byNameMock).toHaveBeenCalledWith("main.App.SaveImage", "配图.jpg", "/9j/4AAQ");
  });

  it("detects ?wails=1 query parameter and window.wails", () => {
    window.go = undefined;
    delete (window as WailsWindow)._wails;
    (window as WailsWindow).wails = {};
    expect(isWailsRuntime()).toBe(true);

    delete (window as WailsWindow).wails;
    window.history.replaceState({}, "", "/?wails=1");
    expect(isWailsRuntime()).toBe(true);
  });

  it("returns null from getDesktopApiBase if v3 runtime call throws", async () => {
    window.go = undefined;
    (window as WailsWindow)._wails = {};
    byNameMock.mockRejectedValueOnce(new Error("boom"));
    expect(await getDesktopApiBase()).toBeNull();
  });
});

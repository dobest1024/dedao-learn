// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useAppStore } from "../../stores/app";
import * as imageActions from "../../utils/imageActions";
import { ImageContextMenu } from "./ImageContextMenu";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

function setRect(el: Element, width: number, height: number) {
  Object.defineProperty(el, "getBoundingClientRect", {
    configurable: true,
    value: () => ({
      x: 0,
      y: 0,
      left: 0,
      top: 0,
      right: width,
      bottom: height,
      width,
      height,
      toJSON: () => ({}),
    }),
  });
}

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
}

describe("ImageContextMenu", () => {
  let container: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    container = document.createElement("div");
    document.body.appendChild(container);
    root = createRoot(container);
    useAppStore.setState({ toasts: [] });
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    container.remove();
    vi.restoreAllMocks();
  });

  it("ignores avatars, [data-no-image-menu='1'], and small icons (< 48px)", async () => {
    await act(async () => {
      root.render(
        <div>
          <ImageContextMenu />
          <img className="dd-comment-avatar" src="https://img.test/av.png" alt="头像" />
          <img className="dd-avatar" src="https://img.test/av2.png" alt="头像2" />
          <img data-no-image-menu="1" src="https://img.test/skip.png" alt="跳过" />
          <img className="tiny-icon" src="https://img.test/icon.png" alt="图标" />
        </div>,
      );
    });

    for (const img of Array.from(container.querySelectorAll("img"))) {
      setRect(img, img.classList.contains("tiny-icon") ? 24 : 80, img.classList.contains("tiny-icon") ? 24 : 80);
      await act(async () => {
        img.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 40, clientY: 40 }));
      });
      expect(document.body.querySelector('[data-testid="image-context-menu"]')).toBeNull();
    }
  });

  it("opens on article image, supports copy, save (with cancel silence), zoom, and Escape close", async () => {
    const copySpy = vi.spyOn(imageActions, "copyImageToClipboard").mockResolvedValue(undefined);
    const saveSpy = vi.spyOn(imageActions, "saveImageToDisk").mockResolvedValue(true);
    const imgClickSpy = vi.fn();

    await act(async () => {
      root.render(
        <div>
          <ImageContextMenu />
          <div className="dd-article-body">
            <img src="https://img.test/diagram.png" alt="架构图" onClick={imgClickSpy} />
          </div>
        </div>,
      );
    });

    const img = container.querySelector("img")!;
    setRect(img, 320, 200);

    // 打开菜单
    await act(async () => {
      const ev = new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 120, clientY: 140 });
      img.dispatchEvent(ev);
      expect(ev.defaultPrevented).toBe(true);
    });
    expect(document.body.querySelector('[data-testid="image-context-menu"]')).not.toBeNull();
    expect(document.body.querySelector('[data-testid="image-ctx-zoom"]')).not.toBeNull();

    // 点击「复制图片」
    await act(async () => {
      document.body.querySelector<HTMLButtonElement>('[data-testid="image-ctx-copy"]')!.click();
    });
    await flush();
    expect(copySpy).toHaveBeenCalledWith("https://img.test/diagram.png");
    expect(useAppStore.getState().toasts.some((t) => t.message === "已复制图片到剪贴板")).toBe(true);
    expect(document.body.querySelector('[data-testid="image-context-menu"]')).toBeNull();

    // 再次打开并点击「保存图片…」
    useAppStore.setState({ toasts: [] });
    await act(async () => {
      img.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 100, clientY: 100 }));
    });
    await act(async () => {
      document.body.querySelector<HTMLButtonElement>('[data-testid="image-ctx-save"]')!.click();
    });
    await flush();
    expect(saveSpy).toHaveBeenCalledWith("https://img.test/diagram.png", "架构图");
    expect(useAppStore.getState().toasts.some((t) => t.message === "图片已保存")).toBe(true);

    // 用户取消保存（返回 false）时不弹提示
    useAppStore.setState({ toasts: [] });
    saveSpy.mockResolvedValueOnce(false);
    await act(async () => {
      img.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 100, clientY: 100 }));
    });
    await act(async () => {
      document.body.querySelector<HTMLButtonElement>('[data-testid="image-ctx-save"]')!.click();
    });
    await flush();
    expect(useAppStore.getState().toasts).toHaveLength(0);

    // 点击「查看大图」会触发 img.click()
    await act(async () => {
      img.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 100, clientY: 100 }));
    });
    await act(async () => {
      document.body.querySelector<HTMLButtonElement>('[data-testid="image-ctx-zoom"]')!.click();
    });
    expect(imgClickSpy).toHaveBeenCalledTimes(1);

    // Escape 关闭菜单
    await act(async () => {
      img.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 100, clientY: 100 }));
    });
    expect(document.body.querySelector('[data-testid="image-context-menu"]')).not.toBeNull();
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    });
    expect(document.body.querySelector('[data-testid="image-context-menu"]')).toBeNull();
  });

  it("hides zoom action when image is inside a dialog", async () => {
    await act(async () => {
      root.render(
        <div>
          <ImageContextMenu />
          <div role="dialog" className="dd-article-body">
            <img src="https://img.test/large.png" alt="灯箱图" />
          </div>
        </div>,
      );
    });
    const img = container.querySelector("img")!;
    Object.defineProperty(img, "naturalWidth", { configurable: true, value: 800 });
    Object.defineProperty(img, "naturalHeight", { configurable: true, value: 600 });

    await act(async () => {
      img.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 80, clientY: 80 }));
    });
    expect(document.body.querySelector('[data-testid="image-context-menu"]')).not.toBeNull();
    expect(document.body.querySelector('[data-testid="image-ctx-zoom"]')).toBeNull();
  });
});

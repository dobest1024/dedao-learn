// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { Dialog } from "./Dialog";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

it("keeps focus inside the dialog and restores the opener after Escape", async () => {
  const opener = document.createElement("button");
  document.body.append(opener);
  opener.focus();
  const root = createRoot(document.createElement("div"));
  const close = vi.fn();
  const key = (key: string, options: KeyboardEventInit = {}) =>
    document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...options }));
  try {
    await act(async () => root.render(
      <Dialog open onClose={close}>
        <input data-initial-focus />
        <button>确认</button>
      </Dialog>,
    ));
    const dialog = document.querySelector('[role="dialog"]')!;
    const input = dialog.querySelector("input")!;
    expect(document.activeElement).toBe(input);
    key("Tab", { shiftKey: true });
    expect(dialog.contains(document.activeElement)).toBe(true);
    opener.focus();
    expect(key("Enter")).toBe(false);
    expect(document.activeElement).toBe(input);
    key("Escape", { isComposing: true });
    expect(close).not.toHaveBeenCalled();
    key("Escape");
    expect(close).toHaveBeenCalledOnce();
    await act(async () => root.render(null));
    expect(document.activeElement).toBe(opener);
  } finally {
    await act(async () => root.unmount());
    opener.remove();
  }
});

import { useLayoutEffect, useRef } from "react";

const dialogs: HTMLElement[] = [];

// 弹窗通过 portal 挂载。只由最上层处理键盘，防止操作穿透到页面。
export function useModalFocus(open: boolean, close: () => void) {
  const root = useRef<HTMLDivElement>(null);
  const closeRef = useRef(close);
  closeRef.current = close;
  useLayoutEffect(() => {
    const dialog = root.current;
    if (!open || !dialog) return;
    dialogs.push(dialog);
    const previous = document.activeElement;
    const targets = () => Array.from(dialog.querySelectorAll<HTMLElement>(
      'button:not(:disabled),input:not(:disabled),textarea:not(:disabled),select:not(:disabled),a[href],[tabindex="0"]',
    )).filter(el => el.tabIndex >= 0 && !el.closest('[hidden],[inert]') && el.getClientRects().length);
    const first = dialog.querySelector<HTMLElement>('[data-initial-focus]') ?? targets()[0] ?? dialog;
    if (!dialog.contains(previous)) first.focus({ preventScroll: true });
    const onKey = (e: KeyboardEvent) => {
      if (dialogs[dialogs.length - 1] !== dialog || e.isComposing || e.keyCode === 229) return;
      const active = document.activeElement;
      if (!dialog.contains(active) && active?.closest('[role="dialog"]:not([aria-modal="true"])')) return;
      if (e.key === "Escape") {
        // 若存在非模态浮层（如 Popover）则优先交由浮层自身处理 Escape，避免连带关闭外层对话框
        if (document.querySelector('[role="dialog"]:not([aria-modal="true"])')) return;
        e.preventDefault();
        e.stopPropagation();
        closeRef.current();
      } else if (e.key === "Tab") {
        e.preventDefault();
        e.stopPropagation();
        const items = targets();
        const i = items.indexOf(active as HTMLElement);
        const next = i < 0 ? (e.shiftKey ? items.length - 1 : 0) : (i + (e.shiftKey ? -1 : 1) + items.length) % items.length;
        (items[next] ?? dialog).focus();
      } else if (!dialog.contains(active) && (e.key === "Enter" || e.key === " ")) {
        e.preventDefault();
        e.stopPropagation();
        first.focus();
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => {
      window.removeEventListener("keydown", onKey, true);
      const wasTop = dialogs[dialogs.length - 1] === dialog;
      const idx = dialogs.indexOf(dialog);
      if (idx >= 0) dialogs.splice(idx, 1);
      if (wasTop && previous instanceof HTMLElement && previous.isConnected) previous.focus({ preventScroll: true });
    };
  }, [open]);
  return root;
}

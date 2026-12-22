import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

export interface PopoverProps {
  /** 触发元素（点击切换开合） */
  trigger: React.ReactNode;
  focusFirst?: boolean;
  /** 受控开关（可选，不传则内部自管理） */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  align?: "start" | "center" | "end";
  side?: "bottom" | "top";
  width?: number | string;
  offset?: number;
  children: React.ReactNode | ((close: () => void) => React.ReactNode);
}

export function Popover({
  trigger,
  focusFirst,
  open: controlledOpen,
  onOpenChange,
  align = "end",
  side = "bottom",
  width,
  offset = 6,
  children,
}: PopoverProps) {
  const [innerOpen, setInnerOpen] = useState(false);
  const isControlled = controlledOpen !== undefined;
  const open = isControlled ? controlledOpen : innerOpen;
  const setOpen = (v: boolean) => {
    if (!isControlled) setInnerOpen(v);
    onOpenChange?.(v);
  };

  const anchorRef = useRef<HTMLSpanElement | null>(null);
  const panelRef = useRef<HTMLDivElement | null>(null);
  const [pos, setPos] = useState<{ top: number; left: number }>({ top: -9999, left: -9999 });

  useLayoutEffect(() => {
    if (!open) return;
    const update = () => {
      const anchor = anchorRef.current;
      const panel = panelRef.current;
      if (!anchor || !panel) return;
      const rect = anchor.getBoundingClientRect();
      const pw = panel.offsetWidth || 240;
      const ph = panel.offsetHeight || 160;

      let left = rect.left;
      if (align === "end") left = rect.right - pw;
      else if (align === "center") left = rect.left + rect.width / 2 - pw / 2;

      left = Math.max(10, Math.min(window.innerWidth - pw - 10, left));

      let top = side === "top" ? rect.top - ph - offset : rect.bottom + offset;
      if (side === "bottom" && top + ph > window.innerHeight - 10 && rect.top - ph - offset > 10) {
        top = rect.top - ph - offset;
      } else if (side === "top" && top < 10) {
        top = rect.bottom + offset;
      }
      setPos({ top, left });
    };
    update();
    window.addEventListener("resize", update);
    window.addEventListener("scroll", update, true);
    return () => {
      window.removeEventListener("resize", update);
      window.removeEventListener("scroll", update, true);
    };
  }, [open, align, side, offset]);

  useEffect(() => {
    if (!open) return;
    if (focusFirst) panelRef.current?.querySelector<HTMLElement>("button:not(:disabled)")?.focus();
    const onDown = (e: MouseEvent) => {
      const t = e.target as Node;
      if (panelRef.current?.contains(t) || anchorRef.current?.contains(t)) return;
      setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !e.isComposing) {
        setOpen(false);
        if (focusFirst) anchorRef.current?.querySelector("button")?.focus();
      }
    };
    document.addEventListener("mousedown", onDown);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      window.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const close = () => setOpen(false);

  return (
    <>
      <span
        ref={anchorRef}
        onClick={(e) => {
          e.stopPropagation();
          setOpen(!open);
        }}
        style={{ display: "inline-flex", alignItems: "center" }}
      >
        {trigger}
      </span>
      {open &&
        typeof document !== "undefined" &&
        createPortal(
          <div
            ref={panelRef}
            onClick={e => e.stopPropagation()}
            role="dialog"
            style={{
              position: "fixed",
              top: pos.top,
              left: pos.left,
              width,
              zIndex: 1100,
              background: "var(--paper)",
              color: "var(--ink)",
              border: "1px solid var(--border)",
              borderRadius: 10,
              boxShadow: "0 14px 36px rgba(0, 0, 0, 0.18)",
              padding: 12,
              animation: "sip-fade-in 120ms ease-out",
            }}
          >
            {typeof children === "function" ? children(close) : children}
          </div>,
          document.body,
        )}
    </>
  );
}

import React, { useEffect } from "react";
import { createPortal } from "react-dom";
import { X } from "lucide-react";

export interface DialogProps {
  open: boolean;
  onClose: () => void;
  title?: React.ReactNode;
  subtitle?: React.ReactNode;
  headerExtra?: React.ReactNode;
  footer?: React.ReactNode;
  width?: number | string;
  maxWidth?: number | string;
  busy?: boolean;
  noPadding?: boolean;
  children: React.ReactNode;
}

/**
 * Sip 风格模态对话框（DESIGN.md：顶部 × 关闭，Esc 与遮罩点击关闭，busy 态防误关，底栏左辅右主）。
 */
export function Dialog({
  open,
  onClose,
  title,
  subtitle,
  headerExtra,
  footer,
  width = 520,
  maxWidth = "92vw",
  busy = false,
  noPadding = false,
  children,
}: DialogProps) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !busy) {
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, busy, onClose]);

  if (!open || typeof document === "undefined") return null;

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget && !busy) onClose();
      }}
      style={{
        position: "fixed",
        inset: 0,
        zIndex: 1000,
        background: "rgba(10, 12, 16, 0.42)",
        backdropFilter: "blur(3px)",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        padding: 20,
      }}
    >
      <div
        style={{
          width,
          maxWidth,
          maxHeight: "86vh",
          display: "flex",
          flexDirection: "column",
          background: "var(--paper)",
          color: "var(--ink)",
          border: "1px solid var(--border)",
          borderRadius: 12,
          boxShadow: "0 20px 48px rgba(0, 0, 0, 0.22)",
          overflow: "hidden",
          animation: "sip-fade-in 140ms ease-out",
        }}
      >
        {(title || headerExtra) && (
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              gap: 12,
              padding: "13px 16px",
              borderBottom: "1px solid var(--border)",
              flexShrink: 0,
            }}
          >
            <div style={{ minWidth: 0 }}>
              {title && <div style={{ fontSize: 14, fontWeight: 600, color: "var(--ink)" }}>{title}</div>}
              {subtitle && (
                <div style={{ fontSize: 12, color: "var(--muted)", marginTop: 2 }}>{subtitle}</div>
              )}
            </div>
            <div style={{ display: "flex", alignItems: "center", gap: 8, flexShrink: 0 }}>
              {headerExtra}
              {headerExtra && (
                <span style={{ width: 1, height: 14, background: "var(--border)", display: "inline-block" }} />
              )}
              <button
                type="button"
                aria-label="关闭"
                disabled={busy}
                onClick={() => !busy && onClose()}
                className="sip-btn sip-btn--ghost sip-btn--icon"
              >
                <X size={15} />
              </button>
            </div>
          </div>
        )}

        <div
          style={{
            flex: 1,
            minHeight: 0,
            overflowY: "auto",
            padding: noPadding ? 0 : 16,
          }}
        >
          {children}
        </div>

        {footer && (
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              gap: 8,
              padding: "11px 16px",
              borderTop: "1px solid var(--border)",
              background: "var(--list)",
              flexShrink: 0,
            }}
          >
            {footer}
          </div>
        )}
      </div>
    </div>,
    document.body,
  );
}

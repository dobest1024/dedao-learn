import React from "react";
import { useAppStore } from "../../stores/app";

/**
 * 悬浮 Toast 宿主（DESIGN.md：错误态深红底白字，常规态跟随主题 btn-bg / btn-fg）。
 */
export function ToastHost() {
  const toasts = useAppStore((s) => s.toasts);
  const dismiss = useAppStore((s) => s.dismissToast);

  if (!toasts.length) return null;

  return (
    <div
      style={{
        position: "fixed",
        right: 20,
        bottom: 20,
        zIndex: 1300,
        display: "flex",
        flexDirection: "column",
        alignItems: "flex-end",
        gap: 8,
        pointerEvents: "none",
      }}
    >
      {toasts.map((t) => {
        const isErr = t.kind === "error";
        return (
          <div
            key={t.id}
            role="status"
            onClick={() => dismiss(t.id)}
            style={{
              pointerEvents: "auto",
              cursor: "pointer",
              maxWidth: 420,
              padding: "9px 14px",
              borderRadius: 10,
              fontSize: 12.5,
              fontWeight: 500,
              lineHeight: 1.45,
              background: isErr ? "#991B1B" : "var(--btn-bg)",
              color: isErr ? "#FFFFFF" : "var(--btn-fg)",
              border: `1px solid ${isErr ? "rgba(248, 113, 113, 0.4)" : "var(--border)"}`,
              boxShadow: "0 10px 28px rgba(0, 0, 0, 0.2)",
              animation: "sip-fade-in 150ms ease-out",
            }}
          >
            {t.message}
          </div>
        );
      })}
    </div>
  );
}

export { ToastHost as Toast };

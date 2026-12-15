import React from "react";

export interface EmptyStateProps {
  icon?: React.ReactNode;
  title: string;
  description?: string;
  action?: React.ReactNode;
  compact?: boolean;
}

/**
 * Sip 纸感空状态（DESIGN.md：克制书卷陪伴图案、图后不加光圈、中等字重标题、1~2 行说明）。
 */
export function EmptyState({ icon, title, description, action, compact = false }: EmptyStateProps) {
  return (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        justifyContent: "center",
        textAlign: "center",
        padding: compact ? "28px 16px" : "56px 24px",
        gap: 10,
        color: "var(--muted)",
      }}
    >
      <div style={{ color: "var(--muted)", opacity: 0.72 }}>
        {icon ?? (
          <svg width={compact ? 44 : 60} height={compact ? 44 : 60} viewBox="0 0 64 64" fill="none">
            <rect x="14" y="12" width="36" height="42" rx="4" stroke="currentColor" strokeWidth="1.8" />
            <path d="M22 23h20M22 31h16M22 39h12" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
            <path d="M40 12v13l-4-2.6-4 2.6V12" stroke="var(--accent-dot)" strokeWidth="1.8" strokeLinejoin="round" />
          </svg>
        )}
      </div>
      <div style={{ fontSize: compact ? 13 : 14.5, fontWeight: 500, color: "var(--ink)" }}>{title}</div>
      {description && (
        <div style={{ fontSize: 12.5, color: "var(--muted)", maxWidth: 320, lineHeight: 1.6 }}>
          {description}
        </div>
      )}
      {action && <div style={{ marginTop: 6 }}>{action}</div>}
    </div>
  );
}

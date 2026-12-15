import React, { useRef, useState } from "react";

export interface SplitterProps {
  value: number;
  min: number;
  max: number;
  defaultValue: number;
  /** "right" = 分隔线位于目标栏右侧（向右拖变宽）；"left" = 位于左侧（向左拖变宽） */
  edge?: "right" | "left";
  onChange: (next: number) => void;
  onCommit?: (next: number) => void;
  testId?: string;
}

/**
 * 可拖拽分栏分隔线（移植自 Sip Splitter.tsx，双击还原默认宽度）。
 */
export function Splitter({
  value,
  min,
  max,
  defaultValue,
  edge = "right",
  onChange,
  onCommit,
  testId,
}: SplitterProps) {
  const [dragging, setDragging] = useState(false);
  const [hovered, setHovered] = useState(false);
  const latestRef = useRef(value);
  latestRef.current = value;

  const clamp = (w: number) => Math.round(Math.min(max, Math.max(min, w)));

  const handleMouseDown = (e: React.MouseEvent) => {
    if (e.button !== 0) return;
    e.preventDefault();
    const startX = e.clientX;
    const startW = latestRef.current;
    let lastW = startW;
    setDragging(true);

    const prevCursor = document.body.style.cursor;
    const prevSelect = document.body.style.userSelect;
    document.body.style.cursor = "col-resize";
    document.body.style.userSelect = "none";

    const onMove = (ev: MouseEvent) => {
      const dx = ev.clientX - startX;
      const next = clamp(edge === "right" ? startW + dx : startW - dx);
      if (next !== lastW) {
        lastW = next;
        onChange(next);
      }
    };

    const onUp = () => {
      setDragging(false);
      document.body.style.cursor = prevCursor;
      document.body.style.userSelect = prevSelect;
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
      onCommit?.(lastW);
    };

    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
  };

  return (
    <div
      data-testid={testId}
      role="separator"
      aria-orientation="vertical"
      onMouseDown={handleMouseDown}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      onDoubleClick={() => {
        onChange(defaultValue);
        onCommit?.(defaultValue);
      }}
      title="拖动调整宽度，双击还原"
      style={{
        width: 7,
        marginLeft: -3,
        marginRight: -3,
        zIndex: 15,
        cursor: "col-resize",
        display: "flex",
        alignItems: "stretch",
        justifyContent: "center",
        flexShrink: 0,
      }}
    >
      <div
        style={{
          width: 1,
          height: "100%",
          background: dragging || hovered ? "var(--accent-dot)" : "var(--border)",
          opacity: dragging ? 1 : hovered ? 0.85 : 1,
          transition: "background-color 120ms ease",
        }}
      />
    </div>
  );
}

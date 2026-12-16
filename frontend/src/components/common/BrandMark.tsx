import React from "react";

/** 「书与茶烟」品牌标志（无底板），源文件见 assets/logo/mark.svg。
 *  书随主题墨色，热气用点睛色，五套主题与深色模式下自动适配。 */
export function BrandMark({ size = 16, style }: { size?: number; style?: React.CSSProperties }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="206 184 612 612"
      aria-hidden="true"
      data-testid="brand-mark"
      style={{ flexShrink: 0, display: "block", ...style }}
    >
      <path
        d="M512 610 C 446 566 338 560 236 590 L 236 760 C 338 732 446 738 512 782 Z"
        transform="translate(-18 0)"
        fill="var(--ink)"
      />
      <path
        d="M512 610 C 578 566 686 560 788 590 L 788 760 C 686 732 578 738 512 782 Z"
        transform="translate(18 0)"
        fill="var(--ink)"
      />
      <path
        d="M512 540 C 446 488 446 432 512 384 C 572 340 562 280 514 234"
        fill="none"
        stroke="var(--accent-dot)"
        strokeWidth={88}
        strokeLinecap="round"
      />
    </svg>
  );
}

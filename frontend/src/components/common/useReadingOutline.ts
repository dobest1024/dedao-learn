import { useEffect, useState } from "react";
import { useAppStore } from "../../stores/app";
import { SIP_LAYOUT } from "../../theme/tokens";

// 空间不足时临时覆盖正文，保留用户在宽窗口中选择的目录状态和宽度。
export function useReadingOutline(width: number, page: string, enabled = true) {
  const collapsed = useAppStore(s => s.sidebarCollapsed);
  const companion = useAppStore(s => s.companionOpen ? s.companionWidth : 0);
  const [viewport, setViewport] = useState(window.innerWidth);
  const [open, setOpen] = useState(false);
  const sidebar = collapsed ? SIP_LAYOUT.COLLAPSED_RAIL_W : SIP_LAYOUT.SIDEBAR_DEFAULT_W;
  const overlay = enabled && viewport - sidebar - width - companion - 2 < 440;
  useEffect(() => {
    const resize = () => setViewport(window.innerWidth);
    window.addEventListener("resize", resize);
    return () => window.removeEventListener("resize", resize);
  }, []);
  useEffect(() => setOpen(false), [page, overlay]);
  useEffect(() => {
    if (!open) return;
    const dismiss = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !document.querySelector('[aria-modal="true"]')) setOpen(false);
    };
    window.addEventListener("keydown", dismiss);
    return () => window.removeEventListener("keydown", dismiss);
  }, [open]);
  return { overlay, open, setOpen };
}

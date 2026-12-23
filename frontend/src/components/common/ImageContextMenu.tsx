import { Copy, Download, ZoomIn } from "lucide-react";
import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useAppStore } from "../../stores/app";
import { copyImageToClipboard, saveImageToDisk } from "../../utils/imageActions";

interface MenuState {
  img: HTMLImageElement;
  src: string;
  alt: string;
  x: number;
  y: number;
  canZoom: boolean;
}

const MIN_IMAGE_EDGE = 48;
const VIEWPORT_PAD = 8;

function resolveMenuImage(target: EventTarget | null): HTMLImageElement | null {
  if (!target || typeof Element === "undefined") return null;
  const el = target instanceof Element ? target : null;
  if (!el) return null;

  if (el.tagName === "IMG") return el as HTMLImageElement;
  const ancestorImg = el.closest("img");
  if (ancestorImg) return ancestorImg as HTMLImageElement;

  if (el.matches(".dd-figure-frame, .dd-comment-image-btn")) {
    return el.querySelector("img");
  }
  return null;
}

function shouldSkipImage(img: HTMLImageElement): boolean {
  if (img.closest('[data-no-image-menu="1"]')) return true;
  if (
    img.classList.contains("dd-comment-avatar") ||
    img.classList.contains("dd-avatar") ||
    img.closest(".dd-comment-avatar, .dd-avatar")
  ) {
    return true;
  }

  const rect = img.getBoundingClientRect();
  const maxRect = Math.max(rect.width, rect.height);
  const maxNatural = Math.max(img.naturalWidth || 0, img.naturalHeight || 0);
  const effectiveSize = maxRect > 0 ? maxRect : maxNatural;
  if (effectiveSize < MIN_IMAGE_EDGE) return true;

  return false;
}

function clampPosition(x: number, y: number, w: number, h: number): { x: number; y: number } {
  const vw = typeof window !== "undefined" ? window.innerWidth || 1024 : 1024;
  const vh = typeof window !== "undefined" ? window.innerHeight || 768 : 768;
  return {
    x: Math.max(VIEWPORT_PAD, Math.min(x, vw - w - VIEWPORT_PAD)),
    y: Math.max(VIEWPORT_PAD, Math.min(y, vh - h - VIEWPORT_PAD)),
  };
}

/**
 * 全局图片右键菜单（复制图片 / 保存图片… / 查看大图）。
 * 挂载在 SipShell 顶层，自动忽略头像、小图标与 [data-no-image-menu="1"] 元素。
 */
export function ImageContextMenu() {
  const toast = useAppStore((s) => s.toast);
  const [menu, setMenu] = useState<MenuState | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);

  const close = useCallback(() => setMenu(null), []);

  useEffect(() => {
    const onContextMenu = (e: MouseEvent) => {
      const img = resolveMenuImage(e.target);
      if (!img) return;
      const src = img.currentSrc || img.src || img.getAttribute("src") || "";
      if (!src || shouldSkipImage(img)) return;

      const canZoom =
        !img.closest('[role="dialog"]') &&
        Boolean(img.closest(".dd-article-body, .dd-comment-images"));

      e.preventDefault();
      const pos = clampPosition(e.clientX, e.clientY, 168, canZoom ? 120 : 84);
      setMenu({
        img,
        src,
        alt: img.alt || "",
        x: pos.x,
        y: pos.y,
        canZoom,
      });
    };

    window.addEventListener("contextmenu", onContextMenu);
    return () => window.removeEventListener("contextmenu", onContextMenu);
  }, []);

  // 根据真实渲染尺寸修正视口边界，避免右下角溢出
  useLayoutEffect(() => {
    if (!menu || !menuRef.current) return;
    const rect = menuRef.current.getBoundingClientRect();
    if (!rect.width && !rect.height) return;
    const next = clampPosition(menu.x, menu.y, rect.width, rect.height);
    if (next.x !== menu.x || next.y !== menu.y) {
      setMenu((prev) => (prev ? { ...prev, x: next.x, y: next.y } : null));
    }
  }, [menu]);

  useEffect(() => {
    if (!menu) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        close();
      }
    };
    const onPointerDown = (e: Event) => {
      const node = e.target as Node | null;
      if (menuRef.current && node && menuRef.current.contains(node)) return;
      close();
    };
    const onViewportChange = () => close();

    window.addEventListener("keydown", onKeyDown, true);
    window.addEventListener("pointerdown", onPointerDown, true);
    window.addEventListener("mousedown", onPointerDown, true);
    window.addEventListener("resize", onViewportChange);
    window.addEventListener("scroll", onViewportChange, true);
    return () => {
      window.removeEventListener("keydown", onKeyDown, true);
      window.removeEventListener("pointerdown", onPointerDown, true);
      window.removeEventListener("mousedown", onPointerDown, true);
      window.removeEventListener("resize", onViewportChange);
      window.removeEventListener("scroll", onViewportChange, true);
    };
  }, [menu, close]);

  const handleCopy = () => {
    if (!menu) return;
    const { src } = menu;
    close();
    void copyImageToClipboard(src)
      .then(() => {
        toast("已复制图片到剪贴板", "success");
      })
      .catch((err: unknown) => {
        toast((err as Error)?.message || "复制图片失败", "error");
      });
  };

  const handleSave = () => {
    if (!menu) return;
    const { src, alt } = menu;
    close();
    void saveImageToDisk(src, alt)
      .then((saved) => {
        if (saved) {
          toast("图片已保存", "success");
        }
      })
      .catch((err: unknown) => {
        toast((err as Error)?.message || "保存图片失败", "error");
      });
  };

  const handleZoom = () => {
    if (!menu) return;
    const { img } = menu;
    close();
    img.click();
  };

  if (!menu || typeof document === "undefined") return null;

  return createPortal(
    <div
      ref={menuRef}
      role="menu"
      aria-label="图片操作"
      data-testid="image-context-menu"
      className="dd-img-ctx-menu"
      style={{ left: menu.x, top: menu.y }}
      onContextMenu={(e) => e.preventDefault()}
    >
      <button
        type="button"
        role="menuitem"
        data-testid="image-ctx-copy"
        className="dd-img-ctx-item"
        onClick={handleCopy}
      >
        <Copy size={14} />
        <span>复制图片</span>
      </button>
      <button
        type="button"
        role="menuitem"
        data-testid="image-ctx-save"
        className="dd-img-ctx-item"
        onClick={handleSave}
      >
        <Download size={14} />
        <span>保存图片…</span>
      </button>
      {menu.canZoom ? (
        <>
          <div className="dd-img-ctx-sep" role="separator" />
          <button
            type="button"
            role="menuitem"
            data-testid="image-ctx-zoom"
            className="dd-img-ctx-item"
            onClick={handleZoom}
          >
            <ZoomIn size={14} />
            <span>查看大图</span>
          </button>
        </>
      ) : null}
    </div>,
    document.body,
  );
}

import React, { useMemo } from "react";
import { ArrowLeft, Pin, Play } from "lucide-react";
import { api, imgUrl, type CourseDetail, type Lesson } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { Button, EmptyState, Spinner } from "../common";

export interface CourseOverviewViewProps {
  detail: CourseDetail | null;
  onDetailPatch?: (next: CourseDetail) => void;
}

/**
 * 选中课程尚未点开具体单讲时的右侧纸感概览页（表面 --paper）。
 */
export function CourseOverviewView({ detail, onDetailPatch }: CourseOverviewViewProps) {
  const route = useAppStore((s) => s.route);
  const loggedIn = useAppStore((s) => s.loggedIn);
  const activeCourseFromCatalog = useAppStore((s) => s.activeCourseFromCatalog);
  const navigate = useAppStore((s) => s.navigate);
  const bumpLibrary = useAppStore((s) => s.bumpLibrary);
  const toast = useAppStore((s) => s.toast);

  const fromCatalog = Boolean(route.fromCatalog ?? activeCourseFromCatalog);

  const nextLesson = useMemo<Lesson | null>(() => {
    if (!detail) return null;
    const all = detail.chapters.flatMap((c) => c.lessons);
    if (!all.length) return null;
    if (fromCatalog && !detail.product.progress) {
      const freeFirst = all.find((l) => l.isFreeTry);
      if (freeFirst) return freeFirst;
    }
    return (
      all.find((l) => l.listenPosition > 0 && !l.isRead) ||
      all.find((l) => !l.isRead) ||
      all[0]
    );
  }, [detail, fromCatalog]);

  if (!detail) {
    return (
      <div style={{ flex: 1, display: "flex", alignItems: "center", justifyContent: "center", background: "var(--paper)" }}>
        <Spinner label="正在加载课程详情…" />
      </div>
    );
  }

  const { product, lecturer, intro } = detail;

  const togglePin = async () => {
    try {
      const updated = await api.patchProduct(product.enid, { pinned: !product.pinned });
      onDetailPatch?.({ ...detail, product: updated });
      bumpLibrary();
      toast(updated.pinned ? "已置顶课程" : "已取消置顶");
    } catch (e) {
      toast((e as Error).message || "操作失败", "error");
    }
  };

  return (
    <div style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "column", background: "var(--paper)" }}>
      <header className="sip-topbar wails-drag">
        <div className="wails-no-drag" style={{ display: "flex", alignItems: "center", gap: 8 }}>
          {fromCatalog && (
            <button
              type="button"
              data-testid="back-to-catalog-btn"
              onClick={() => navigate({ view: "catalog" })}
              className="sip-btn sip-btn--secondary sip-btn--sm"
              style={{ gap: 5 }}
            >
              <ArrowLeft size={13} />
              <span>返回官方全库</span>
            </button>
          )}
          <div style={{ fontSize: 13, color: "var(--muted)" }}>
            {product.kind === "odob" ? "听书概览" : product.kind === "odobGroup" ? "讲书合集概览" : "课程概览"}
          </div>
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          {loggedIn && !fromCatalog && (
            <Button
              variant="ghost"
              size="sm"
              active={product.pinned}
              icon={<Pin size={13} />}
              onClick={() => void togglePin()}
            >
              {product.pinned ? "已置顶" : "置顶"}
            </Button>
          )}
        </div>
      </header>

      <div style={{ flex: 1, overflowY: "auto", padding: "36px 32px 48px" }}>
        <div style={{ maxWidth: 660, margin: "0 auto", display: "flex", flexDirection: "column", gap: 24 }}>
          <div style={{ display: "flex", gap: 20, alignItems: "flex-start" }}>
            {product.cover && (
              <img
                src={imgUrl(product.cover)}
                alt={product.title}
                style={{
                  width: 96,
                  height: 96,
                  borderRadius: 12,
                  objectFit: "cover",
                  border: "1px solid var(--border)",
                  flexShrink: 0,
                }}
              />
            )}
            <div style={{ minWidth: 0, flex: 1 }}>
              <h1
                style={{
                  margin: 0,
                  fontFamily: "var(--font-serif)",
                  fontSize: 23,
                  fontWeight: 600,
                  lineHeight: 1.35,
                  color: "var(--ink)",
                }}
              >
                {product.title}
              </h1>
              <div style={{ fontSize: 13, color: "var(--muted)", marginTop: 6 }}>
                {lecturer?.name || product.author}
                {lecturer?.title ? ` · ${lecturer.title}` : ""}
              </div>
              <div style={{ fontSize: 12, color: "var(--muted)", marginTop: 6 }}>
                {product.totalCount > 1
                  ? `${product.isFinished ? "已完结" : "连载中"} · ${product.publishCount}/${product.totalCount} 讲 · 已学 ${product.progress || 0}%`
                  : `已学 ${product.progress || 0}%`}
              </div>
            </div>
          </div>

          {nextLesson ? (
            <div
              style={{
                display: "flex",
                alignItems: "center",
                justifyContent: "space-between",
                gap: 16,
                padding: "14px 16px",
                borderRadius: 10,
                background: "var(--list)",
                border: "1px solid var(--border)",
              }}
            >
              <div style={{ minWidth: 0 }}>
                <div style={{ fontSize: 11.5, color: "var(--muted)" }}>
                  {nextLesson.isFreeTry ? "免费试读 / 试听" : "推荐继续"}
                </div>
                <div
                  style={{
                    fontSize: 13.5,
                    fontWeight: 600,
                    color: "var(--ink)",
                    marginTop: 2,
                    overflow: "hidden",
                    textOverflow: "ellipsis",
                    whiteSpace: "nowrap",
                  }}
                >
                  {nextLesson.title}
                </div>
              </div>
              <Button
                variant="primary"
                icon={<Play size={13} />}
                onClick={() =>
                  navigate({
                    view: "lesson",
                    kind: nextLesson.kind,
                    enid: nextLesson.enid,
                    productEnid: product.enid,
                    fromCatalog,
                  })
                }
              >
                {nextLesson.isFreeTry ? "立即试读" : "开始学习"}
              </Button>
            </div>
          ) : (
            <EmptyState compact title="暂无单讲" description="请点击中栏刷新按钮重新同步目录。" />
          )}

          {intro && (
            <div
              style={{
                padding: "18px 20px",
                borderRadius: 10,
                border: "1px solid var(--border)",
                background: "var(--paper)",
                fontFamily: "var(--font-serif)",
                fontSize: 15.5,
                lineHeight: 1.85,
                color: "var(--ink)",
                whiteSpace: "pre-wrap",
              }}
            >
              {intro}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

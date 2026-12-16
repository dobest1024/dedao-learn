import React, { useEffect, useMemo, useState } from "react";
import { ArrowLeft, FileText, Map as MapIcon, Pin, Play } from "lucide-react";
import { api, fmtDuration, imgUrl, type CourseDetail, type Lesson } from "../../api/client";
import { resolveContentBackTarget, useAppStore } from "../../stores/app";
import { Button, EmptyState, Spinner } from "../common";
import { CourseMapModal, type CourseMapLessonMeta } from "../hub/CourseMapModal";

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
  const navigate = useAppStore((s) => s.navigate);
  const bumpLibrary = useAppStore((s) => s.bumpLibrary);
  const toast = useAppStore((s) => s.toast);

  const fromCatalog = Boolean(route.fromCatalog);
  const [mapOpen, setMapOpen] = useState(false);

  const allLessons = useMemo<Lesson[]>(
    () => (detail ? detail.chapters.flatMap((c) => c.lessons) : []),
    [detail],
  );

  const lessonLookup = useMemo<Record<string, CourseMapLessonMeta>>(() => {
    const map: Record<string, CourseMapLessonMeta> = {};
    for (const l of allLessons) {
      map[l.enid] = {
        title: l.title,
        orderNum: l.orderNum,
        duration: l.duration,
        isRead: l.isRead,
      };
    }
    return map;
  }, [allLessons]);

  // 兜底直达文稿：若任何旧链接/回退进入了单本听书（kind === "odob" 且单讲数 === 1）的概览页，立即自动跳转至听书文稿阅读器
  useEffect(() => {
    if (!detail) return;
    if (detail.product.kind === "odob" && allLessons.length === 1) {
      const firstLesson = allLessons[0];
      navigate({
        view: "lesson",
        kind: "odob",
        enid: firstLesson.enid,
        productEnid: detail.product.enid,
        productKind: "odob",
        fromCatalog,
      });
    }
  }, [detail, allLessons, navigate, fromCatalog]);

  const nextLesson = useMemo<Lesson | null>(() => {
    if (!detail || !allLessons.length) return null;
    if (fromCatalog && !detail.product.inLibrary && !detail.product.progress) {
      const freeFirst = allLessons.find((l) => l.isFreeTry);
      if (freeFirst) return freeFirst;
    }
    return (
      allLessons.find((l) => l.listenPosition > 0 && !l.isRead) ||
      allLessons.find((l) => !l.isRead) ||
      allLessons[0]
    );
  }, [detail, allLessons, fromCatalog]);

  if (!detail || (detail.product.kind === "odob" && allLessons.length === 1)) {
    return (
      <div style={{ flex: 1, display: "flex", alignItems: "center", justifyContent: "center", background: "var(--paper)" }}>
        <Spinner label={detail?.product.kind === "odob" ? "正在打开听书文稿…" : "正在加载课程详情…"} />
      </div>
    );
  }

  const { product, lecturer, intro } = detail;
  const backTarget = resolveContentBackTarget({
    fromCatalog,
    inLibrary: Boolean(product.inLibrary),
    category: product.category,
    kind: product.kind,
  });
  const showCatalogMode = backTarget.route.view === "catalog";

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
          <button
            type="button"
            data-testid={backTarget.testId}
            onClick={() => navigate(backTarget.route)}
            className="sip-btn sip-btn--secondary sip-btn--sm"
            style={{ gap: 5 }}
          >
            <ArrowLeft size={13} />
            <span>{backTarget.label}</span>
          </button>
          <div style={{ fontSize: 13, color: "var(--muted)" }}>
            {product.kind === "odob" ? "听书概览" : product.kind === "odobGroup" ? "讲书合集概览" : "课程概览"}
          </div>
        </div>
        <div className="wails-no-drag" style={{ display: "flex", alignItems: "center", gap: 8 }}>
          <Button
            variant="secondary"
            size="sm"
            data-testid="overview-course-map-btn"
            icon={<MapIcon size={13} />}
            onClick={() => setMapOpen(true)}
          >
            课程地图
          </Button>
          {loggedIn && !showCatalogMode && (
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

      <CourseMapModal
        open={mapOpen}
        onClose={() => setMapOpen(false)}
        courseEnid={product.enid}
        courseTitle={product.title}
        lessonLookup={lessonLookup}
        onGenerate={(enid, goal, refresh) => api.courseMap(enid, { goal, refresh })}
        onJumpLesson={(lessonEnid) => {
          const found = allLessons.find((l) => l.enid === lessonEnid);
          navigate({
            view: "lesson",
            kind: found?.kind || (product.kind === "odobGroup" ? "odob" : "course"),
            enid: lessonEnid,
            productEnid: product.enid,
            productKind: product.kind,
            fromCatalog,
          });
        }}
      />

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
                  {nextLesson.isFreeTry && !detail.product.inLibrary ? "免费试读 / 试听" : "推荐继续"}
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
                    productKind: product.kind,
                    fromCatalog,
                  })
                }
              >
                {nextLesson.isFreeTry && !detail.product.inLibrary
                  ? "立即试读"
                  : product.kind === "odobGroup"
                    ? "阅读文稿"
                    : "开始学习"}
              </Button>
            </div>
          ) : (
            <EmptyState compact title="暂无单讲" description="请点击中栏刷新按钮重新同步目录。" />
          )}

          {product.kind === "odobGroup" && allLessons.length > 0 && (
            <section
              data-testid="odob-group-episodes"
              style={{
                borderRadius: 10,
                border: "1px solid var(--border)",
                background: "var(--list)",
                overflow: "hidden",
              }}
            >
              <div
                style={{
                  padding: "10px 14px",
                  borderBottom: "1px solid var(--border)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  fontSize: 12.5,
                  fontWeight: 600,
                  color: "var(--ink)",
                }}
              >
                <span>分集听书文稿（共 {allLessons.length} 集）</span>
                <span style={{ fontSize: 11.5, fontWeight: 400, color: "var(--muted)" }}>点击任一分集阅读逐字文稿</span>
              </div>
              <div style={{ display: "flex", flexDirection: "column" }}>
                {allLessons.map((ep, idx) => (
                  <button
                    key={ep.enid}
                    type="button"
                    data-testid={`odob-group-ep-${ep.enid}`}
                    onClick={() =>
                      navigate({
                        view: "lesson",
                        kind: ep.kind,
                        enid: ep.enid,
                        productEnid: product.enid,
                        productKind: "odobGroup",
                        fromCatalog,
                      })
                    }
                    style={{
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "space-between",
                      gap: 12,
                      padding: "10px 14px",
                      background: "var(--paper)",
                      borderBottom: idx === allLessons.length - 1 ? "none" : "1px solid var(--border)",
                      textAlign: "left",
                      color: "var(--ink)",
                    }}
                  >
                    <span style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0, flex: 1 }}>
                      <FileText size={13.5} style={{ color: "var(--accent)", flexShrink: 0 }} />
                      <span
                        style={{
                          fontSize: 13,
                          fontWeight: 500,
                          overflow: "hidden",
                          textOverflow: "ellipsis",
                          whiteSpace: "nowrap",
                        }}
                      >
                        {ep.title}
                      </span>
                    </span>
                    <span
                      style={{
                        display: "inline-flex",
                        alignItems: "center",
                        gap: 8,
                        fontSize: 11.5,
                        color: "var(--muted)",
                        flexShrink: 0,
                      }}
                    >
                      {ep.contentCached && <span>文稿已存</span>}
                      {ep.duration > 0 && <span>{fmtDuration(ep.duration)}</span>}
                    </span>
                  </button>
                ))}
              </div>
            </section>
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

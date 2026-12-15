import React, { useEffect, useState } from "react";
import type { CourseDetail, LessonKind } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { SIP_LAYOUT } from "../../theme/tokens";
import { EmptyState, Splitter } from "../common";
import { CommandModal } from "../hub/CommandModal";
import { KnowledgeView } from "../hub/KnowledgeView";
import { StatsView } from "../hub/StatsView";
import { WalkView } from "../hub/WalkView";
import { CourseOutlinePane } from "../library/CourseOutlinePane";
import { CourseOverviewView } from "../library/CourseOverviewView";
import { HomeView } from "../library/HomeView";
import { LibraryView } from "../library/LibraryView";
import { SettingsView } from "../settings/SettingsView";
import { Sidebar } from "./Sidebar";

// 通过 Vite eager glob 动态接入 reader 模块导出：未就绪时平滑降级为纸感占位，文件落盘即刻生效
const readerModules = import.meta.glob<Record<string, any>>(
  [
    "../reader/LessonView*.tsx",
    "../player/MiniPlayer*.tsx",
    "../companion/CompanionPanel*.tsx",
    "../poster/PosterModal*.tsx",
    "../ebook/EbookShelf*.tsx",
    "../ebook/EbookReader*.tsx",
  ],
  { eager: true },
);

function pickExport<P = any>(fileHint: string, exportName: string): React.ComponentType<P> | null {
  for (const [key, mod] of Object.entries(readerModules)) {
    if (key.includes(fileHint) && mod) {
      const comp = mod[exportName] || mod.default;
      if (typeof comp === "function") return comp as React.ComponentType<P>;
    }
  }
  return null;
}

const LessonViewComp = pickExport<{ kind: LessonKind; enid: string }>("/LessonView.tsx", "LessonView");
const MiniPlayerComp = pickExport<{}>("/MiniPlayer.tsx", "MiniPlayer");
const CompanionPanelComp = pickExport<{}>("/CompanionPanel.tsx", "CompanionPanel");
const PosterModalComp = pickExport<{}>("/PosterModal.tsx", "PosterModal");
const EbookShelfComp = pickExport<{}>("/EbookShelf.tsx", "EbookShelf");
const EbookReaderComp = pickExport<{ enid: string }>("/EbookReader.tsx", "EbookReader");

function PlaceholderStage({ title, desc }: { title: string; desc: string }) {
  return (
    <div style={{ flex: 1, height: "100%", display: "flex", alignItems: "center", justifyContent: "center", background: "var(--paper)" }}>
      <EmptyState title={title} description={desc} />
    </div>
  );
}

/**
 * SipShell 三栏纸感工作台：
 * - 左栏 Sidebar（220px / 折叠 80px，表面 --card）
 * - 中栏 CourseOutlinePane（默认 300px，Splitter 可拖拽 240..460px，双击还原，表面 --list）
 * - 右主舞台（表面 --paper）+ 可开关 340px 伴读栏 CompanionPanel
 * - 底部全局持久 MiniPlayer + 全局浮层（⌘K CommandModal、PosterModal）
 */
export function SipShell() {
  const route = useAppStore((s) => s.route);
  const activeCourseEnid = useAppStore((s) => s.activeCourseEnid);
  const middleWidth = useAppStore((s) => s.middleWidth);
  const setMiddleWidth = useAppStore((s) => s.setMiddleWidth);
  const companionOpen = useAppStore((s) => s.companionOpen);
  const toggleSidebar = useAppStore((s) => s.toggleSidebar);
  const commandOpen = useAppStore((s) => s.commandOpen);
  const setCommandOpen = useAppStore((s) => s.setCommandOpen);
  const navigate = useAppStore((s) => s.navigate);

  const [courseDetail, setCourseDetail] = useState<CourseDetail | null>(null);

  // 全局快捷键：⌘K 搜索/命令面板，⌘, 设置，⌘\ 折叠侧栏
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const mod = e.metaKey || e.ctrlKey;
      if (!mod) return;
      const k = e.key.toLowerCase();
      if (k === "k") {
        e.preventDefault();
        setCommandOpen(!useAppStore.getState().commandOpen);
      } else if (e.key === ",") {
        e.preventDefault();
        setCommandOpen(false);
        navigate({ view: "settings" });
      } else if (e.key === "\\") {
        e.preventDefault();
        toggleSidebar();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [setCommandOpen, navigate, toggleSidebar]);

  const outlineCourseEnid =
    route.view === "course"
      ? route.enid || activeCourseEnid
      : route.view === "lesson"
        ? route.productEnid || activeCourseEnid
        : null;

  const showMiddleColumn = (route.view === "course" || route.view === "lesson") && Boolean(outlineCourseEnid);

  return (
    <div
      data-testid="sip-shell"
      style={{
        width: "100%",
        height: "100%",
        display: "flex",
        flexDirection: "column",
        overflow: "hidden",
        background: "var(--paper)",
        color: "var(--ink)",
      }}
    >
      {/* 上半主工作区：左栏 + 可选中栏 + 右主区 + 可选伴读栏 */}
      <div style={{ flex: 1, minHeight: 0, display: "flex", flexDirection: "row", overflow: "hidden" }}>
        <Sidebar />

        {showMiddleColumn && outlineCourseEnid && (
          <>
            <CourseOutlinePane
              courseEnid={outlineCourseEnid}
              activeLessonEnid={route.view === "lesson" ? route.enid : undefined}
              width={middleWidth}
              onLoaded={setCourseDetail}
            />
            <Splitter
              testId="splitter-middle"
              value={middleWidth}
              min={SIP_LAYOUT.MIDDLE_MIN_W}
              max={SIP_LAYOUT.MIDDLE_MAX_W}
              defaultValue={SIP_LAYOUT.MIDDLE_DEFAULT_W}
              edge="right"
              onChange={setMiddleWidth}
            />
          </>
        )}

        {/* 右主区 + 伴读栏 */}
        <main style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "row", overflow: "hidden" }}>
          {route.view === "home" && <HomeView />}

          {route.view === "library" && <LibraryView category={route.category || "bauhinia"} />}

          {route.view === "course" && (
            <CourseOverviewView detail={courseDetail} onDetailPatch={setCourseDetail} />
          )}

          {route.view === "lesson" && (
            <>
              <div style={{ flex: 1, minWidth: 0, height: "100%", overflow: "hidden" }}>
                {LessonViewComp ? (
                  <LessonViewComp kind={route.kind || "course"} enid={route.enid || ""} />
                ) : (
                  <PlaceholderStage title="文稿阅读器加载中" desc="正在接入 LessonView 组件…" />
                )}
              </div>
              {companionOpen &&
                (CompanionPanelComp ? (
                  <CompanionPanelComp />
                ) : (
                  <aside
                    style={{
                      width: SIP_LAYOUT.COMPANION_W,
                      flexShrink: 0,
                      height: "100%",
                      background: "var(--card)",
                      borderLeft: "1px solid var(--border)",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                    }}
                  >
                    <EmptyState compact title="伴读栏准备中" description="AI 导读与笔记面板即将就绪。" />
                  </aside>
                ))}
            </>
          )}

          {route.view === "walk" && <WalkView />}
          {route.view === "knowledge" && <KnowledgeView />}
          {route.view === "stats" && <StatsView />}
          {route.view === "settings" && <SettingsView />}

          {route.view === "ebook" &&
            (EbookShelfComp ? (
              <div style={{ flex: 1, minWidth: 0, height: "100%", overflow: "hidden" }}>
                <EbookShelfComp />
              </div>
            ) : (
              <LibraryView category="ebook" />
            ))}

          {route.view === "ebookReader" &&
            (EbookReaderComp ? (
              <div style={{ flex: 1, minWidth: 0, height: "100%", overflow: "hidden" }}>
                <EbookReaderComp enid={route.enid || ""} />
              </div>
            ) : (
              <PlaceholderStage title="电子书阅读器加载中" desc={`正在打开电子书 ${route.enid || ""}…`} />
            ))}
        </main>
      </div>

      {/* 底部全局持久迷你播放条 */}
      {MiniPlayerComp ? <MiniPlayerComp /> : null}

      {/* 全局模态框：⌘K 搜索与金句海报工坊 */}
      {commandOpen || true ? <CommandModal /> : null}
      {PosterModalComp ? <PosterModalComp /> : null}
    </div>
  );
}

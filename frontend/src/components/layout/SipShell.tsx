import { ReadingBar } from "../common/ReadingTools";
import React, { useEffect, useState } from "react";
import { api, type Category, type CourseDetail, type LessonKind } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { SIP_LAYOUT } from "../../theme/tokens";
import { LoginPanel, LoginView } from "../auth/LoginView";
import { Dialog, EmptyState, ImageContextMenu, Splitter } from "../common";
import { ActivityCenterDialog, type ActivityJumpTarget } from "../hub/ActivityCenterDialog";
import { AIChannelView } from "../aichannel/AIChannelView";
import { AskLibraryView } from "../hub/AskLibraryView";
import { CommandModal } from "../hub/CommandModal";
import { KnowledgeView } from "../hub/KnowledgeView";
import { MentalModelsView } from "../hub/MentalModelsView";
import { ShortcutsModal } from "../hub/ShortcutsModal";
import { TopicsView } from "../hub/TopicsView";
import { StatsView } from "../hub/StatsView";
import { UpdateWhatsNewCard } from "../hub/UpdateWhatsNewCard";
import { WalkView } from "../hub/WalkView";
import { CourseOutlinePane } from "../library/CourseOutlinePane";
import { CourseOverviewView } from "../library/CourseOverviewView";
import { HomeView } from "../library/HomeView";
import { LibraryView } from "../library/LibraryView";
import { AiMemoryDialog } from "../settings/AiMemoryDialog";
import { SettingsView } from "../settings/SettingsView";
import { LearningSession, createLearningSession } from "../../stores/learningSession";
import { useReadingOutline } from "../common/useReadingOutline";
import { Sidebar } from "./Sidebar";

// 通过 Vite eager glob 动态接入模块导出（精确匹配组件文件并显式排除 *.test.tsx / *.spec.tsx，防止测试代码与 vitest 打入生产包）
const readerModules = import.meta.glob<Record<string, any>>(
  [
    "../catalog/CatalogView.tsx",
    "../reader/LessonView.tsx",
    "../player/MiniPlayer.tsx",
    "../companion/CompanionPanel.tsx",
    "../poster/PosterModal.tsx",
    "../ebook/EbookShelf.tsx",
    "../ebook/EbookDetailView.tsx",
    "../ebook/EbookReader.tsx",
    "!**/*.test.tsx",
    "!**/*.spec.tsx",
  ],
  { eager: true },
);

function pickExport<P = any>(fileHint: string, exportName: string): React.ComponentType<P> | null {
  for (const [key, mod] of Object.entries(readerModules)) {
    if (key.endsWith(fileHint) && mod) {
      const comp = mod[exportName] || mod.default;
      if (typeof comp === "function") return comp as React.ComponentType<P>;
    }
  }
  return null;
}

const CatalogViewComp = pickExport<{}>("/CatalogView.tsx", "CatalogView");
const LessonViewComp = pickExport<{
  kind: LessonKind;
  enid: string;
  hasOutlinePane?: boolean;
  outlineHidden?: boolean;
  onToggleOutline?: () => void;
  courseInLibrary?: boolean | null;
  courseCategory?: Category | null;
}>(
  "/LessonView.tsx",
  "LessonView",
);
const MiniPlayerComp = pickExport<{}>("/MiniPlayer.tsx", "MiniPlayer");
const CompanionPanelComp = pickExport<{}>("/CompanionPanel.tsx", "CompanionPanel");
const PosterModalComp = pickExport<{}>("/PosterModal.tsx", "PosterModal");
const EbookShelfComp = pickExport<{}>("/EbookShelf.tsx", "EbookShelf");
const EbookDetailViewComp = pickExport<{ enid: string }>("/EbookDetailView.tsx", "EbookDetailView");
const EbookReaderComp = pickExport<{ enid: string; chapterId?: string }>("/EbookReader.tsx", "EbookReader");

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
  const [session] = useState(createLearningSession);
  const route = useAppStore((s) => s.route);
  const focused = useAppStore(s => s.focused);
  const loggedIn = useAppStore((s) => s.loggedIn);
  const activeCourseEnid = useAppStore((s) => s.activeCourseEnid);
  const activeCourseKind = useAppStore((s) => s.activeCourseKind);
  const middleWidth = useAppStore((s) => s.middleWidth);
  const setMiddleWidth = useAppStore((s) => s.setMiddleWidth);
  const companionOpen = useAppStore((s) => s.companionOpen);
  const outlineCollapsed = useAppStore((s) => s.outlineCollapsed);
  const toggleSidebar = useAppStore((s) => s.toggleSidebar);
  const commandOpen = useAppStore((s) => s.commandOpen);
  const setCommandOpen = useAppStore((s) => s.setCommandOpen);
  const aiMemoryOpen = useAppStore((s) => s.aiMemoryOpen);
  const setAiMemoryOpen = useAppStore((s) => s.setAiMemoryOpen);
  const activityCenterOpen = useAppStore((s) => s.activityCenterOpen);
  const setActivityCenterOpen = useAppStore((s) => s.setActivityCenterOpen);
  const shortcutsOpen = useAppStore((s) => s.shortcutsOpen);
  const setShortcutsOpen = useAppStore((s) => s.setShortcutsOpen);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);
  const loginModalOpen = useAppStore((s) => s.loginModalOpen);
  const setLoginModalOpen = useAppStore((s) => s.setLoginModalOpen);
  const bumpLibrary = useAppStore((s) => s.bumpLibrary);
  const navigate = useAppStore((s) => s.navigate);

  const [courseDetail, setCourseDetail] = useState<CourseDetail | null>(null);

  // 全局快捷键：⌘K 搜索/命令面板，⌘, 设置，⌘\ 折叠侧栏，? 快捷键速查
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const mod = e.metaKey || e.ctrlKey;
      const s = useAppStore.getState();
      const target = e.target as HTMLElement | null;
      const input = Boolean(target?.isContentEditable || target?.closest?.("input,textarea,select"));
      const overlay = document.querySelector('[aria-modal="true"],[role="dialog"],.dd-lightbox,.sip-popover');
      if (!input && !overlay && !e.defaultPrevented && !e.isComposing) {
        if ((mod && ["[","]"].includes(e.key)) || (e.altKey && ["ArrowLeft","ArrowRight"].includes(e.key))) {
          e.preventDefault();
          e.stopImmediatePropagation();
          if (e.key === "[" || e.key === "ArrowLeft") { if (s.past.length) s.goBack(); }
          else s.goForward();
          return;
        }
        if (!mod && !e.altKey && !e.shiftKey && ["lesson","ebookReader"].includes(s.route.view) &&
            (e.key.toLowerCase() === "f" || (s.focused && e.key === "Escape"))) {
          e.preventDefault();
          s.toggleFocus();
          return;
        }
      }
      if (!mod) {
        if (!e.altKey && e.key === "?") {
          const target = e.target as HTMLElement | null;
          if (
            target &&
            (target.tagName === "INPUT" ||
              target.tagName === "TEXTAREA" ||
              target.tagName === "SELECT" ||
              target.isContentEditable)
          ) {
            return;
          }
          e.preventDefault();
          setShortcutsOpen(!useAppStore.getState().shortcutsOpen);
        }
        return;
      }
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
  }, [setCommandOpen, setShortcutsOpen, navigate, toggleSidebar]);

  const outlineCourseEnid =
    route.view === "course"
      ? route.enid || activeCourseEnid
      : route.view === "lesson"
        ? route.productEnid || activeCourseEnid
        : null;

  const matchingCourseDetail =
    courseDetail && outlineCourseEnid && courseDetail.product.enid === outlineCourseEnid
      ? courseDetail
      : null;

  const isSingleOdobLesson =
    route.view === "lesson" &&
    route.kind === "odob" &&
    (route.productKind === "odob" ||
      activeCourseKind === "odob" ||
      matchingCourseDetail?.product.kind === "odob");

  // 课程目录中栏是否可用；阅读单讲时可一键收起（收起后仍保持挂载以继续加载课程元信息）
  const showMiddleColumn =
    (route.view === "course" || route.view === "lesson") &&
    Boolean(outlineCourseEnid) &&
    !isSingleOdobLesson;
  const outline = useReadingOutline(middleWidth, route.enid || "", showMiddleColumn && route.view === "lesson");
  const middleCollapsed = focused || (outline.overlay ? !outline.open : route.view === "lesson" && outlineCollapsed);

  // 活动与作品中心「跳回原讲 / 原书」统一跳转
  const handleActivityJump = (target: ActivityJumpTarget) => {
    setActivityCenterOpen(false);
    let lk = (target.lessonKind || "").trim();
    let le = (target.lessonEnid || "").trim();
    let pe = (target.productEnid || "").trim();
    if (!lk && target.targetKey) {
      const parts = target.targetKey.trim().split(":");
      if (parts.length >= 2) {
        lk = parts[0];
        if (lk === "ebook") {
          pe = pe || parts[1];
          le = le || parts.slice(2).join(":");
        } else {
          le = le || parts.slice(1).join(":");
        }
      }
    }
    if (lk === "ebook") {
      const bookId = pe || le.split(":")[0];
      const chapterId = le.includes(":") ? le.split(":").slice(1).join(":") : le !== bookId ? le : undefined;
      if (bookId) {
        navigate({ view: "ebookReader", enid: bookId, chapterId: chapterId || undefined });
      }
      return;
    }
    if (le) {
      navigate({
        view: "lesson",
        kind: lk === "odob" ? "odob" : "course",
        enid: le,
        productEnid: pe || undefined,
      });
      return;
    }
    if (pe) {
      navigate({ view: "course", enid: pe });
    }
  };

  // 专题研究 / 思维模型等来源卡片统一跳转（支持电子书章节 chapterId 直达）
  const openLearnSource = (src: {
    sourceKind?: string;
    productEnid: string;
    lessonKind?: string;
    lessonEnid: string;
    blockIndex?: number;
  }) => {
    const lk = src.lessonKind || "";
    if (src.sourceKind === "ebook" || src.sourceKind === "ebook_chapter" || lk === "ebook") {
      navigate({
        view: "ebookReader",
        enid: src.productEnid,
        chapterId: src.lessonEnid || undefined,
      });
      return;
    }
    if (src.lessonEnid) {
      const kind: LessonKind = lk === "odob" || src.sourceKind === "odob" ? "odob" : "course";
      navigate({
        view: "lesson",
        kind,
        enid: src.lessonEnid,
        productEnid: src.productEnid,
        blockIndex: typeof src.blockIndex === "number" ? src.blockIndex : undefined,
      });
      return;
    }
    if (src.productEnid) {
      navigate({
        view: "course",
        enid: src.productEnid,
        productKind: src.sourceKind === "odob" ? "odobGroup" : "course",
      });
    }
  };

  return (
    <LearningSession.Provider value={session}>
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
      <div style={{ position: "relative", flex: 1, minHeight: 0, display: "flex", flexDirection: "row", overflow: "hidden" }}>
        {!focused && <Sidebar />}

        {showMiddleColumn && outlineCourseEnid && (
          <>
            {!focused && outline.overlay && outline.open && (
              <button type="button" aria-label="关闭目录遮罩" onClick={() => outline.setOpen(false)}
                style={{ position: "absolute", inset: 0, background: "rgba(0,0,0,.18)", zIndex: 30 }} />
            )}
            <CourseOutlinePane
              overlay={outline.overlay}
              onSelected={() => outline.setOpen(false)}
              courseEnid={outlineCourseEnid}
              activeLessonEnid={route.view === "lesson" ? route.enid : undefined}
              width={middleWidth}
              collapsed={middleCollapsed}
              onLoaded={setCourseDetail}
            />
            {middleCollapsed || outline.overlay ? null : (
            <Splitter
              testId="splitter-middle"
              value={middleWidth}
              min={SIP_LAYOUT.MIDDLE_MIN_W}
              max={SIP_LAYOUT.MIDDLE_MAX_W}
              defaultValue={SIP_LAYOUT.MIDDLE_DEFAULT_W}
              edge="right"
              onChange={setMiddleWidth}
            />
            )}
          </>
        )}

        {/* 右主区 + 伴读栏 */}
        <main style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "row", overflow: "hidden" }}>
          {route.view === "catalog" &&
            (CatalogViewComp ? (
              <CatalogViewComp />
            ) : (
              <PlaceholderStage title="官方全库加载中" desc="正在铺开全部课程、听书与电子书分类广场…" />
            ))}

          {route.view === "aichannel" && <AIChannelView />}

          {route.view === "home" && <HomeView />}

          {route.view === "library" &&
            (loggedIn ? (
              <LibraryView key={route.category} category={route.category || "bauhinia"} />
            ) : (
              <LoginView
                inShell
                sectionLabel={
                  route.category === "odob"
                    ? "已购听书 · 需登录同步"
                    : route.category === "ebook"
                      ? "已购电子书 · 需登录同步"
                      : "已购课程 · 需登录同步"
                }
              />
            ))}

          {route.view === "course" && (
            <CourseOverviewView detail={matchingCourseDetail} onDetailPatch={setCourseDetail} />
          )}

          {route.view === "lesson" && (
            <>
              <div style={{ flex: 1, minWidth: 0, height: "100%", overflow: "hidden" }}>
                {LessonViewComp ? (
                  <LessonViewComp
                    kind={route.kind || "course"}
                    enid={route.enid || ""}
                    hasOutlinePane={showMiddleColumn}
                    outlineHidden={middleCollapsed}
                    onToggleOutline={outline.overlay ? () => outline.setOpen(!outline.open) : undefined}
                    courseInLibrary={matchingCourseDetail ? Boolean(matchingCourseDetail.product.inLibrary) : null}
                    courseCategory={matchingCourseDetail?.product.category ?? null}
                  />
                ) : (
                  <PlaceholderStage title="文稿阅读器加载中" desc="正在接入 LessonView 组件…" />
                )}
              </div>
              {!focused && companionOpen &&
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
          {route.view === "askLibrary" && (
            <div style={{ flex: 1, minWidth: 0, height: "100%", overflow: "hidden" }}>
              <AskLibraryView
                onSaveNote={async (payload) => {
                  const first = payload.citations[0];
                  await api.createHighlight({
                    productEnid: first?.productEnid || "brain-ask",
                    productTitle: first?.productTitle || "问我的整个书房",
                    lessonKind: first?.lessonKind === "ebook" || first?.kind === "ebook" || first?.kind === "ebook_note" ? "ebook" : first?.lessonKind === "odob" ? "odob" : "course",
                    lessonEnid: first?.lessonEnid || `ask-${Date.now()}`,
                    lessonTitle: payload.title,
                    author: first?.author || "AI 书房圆桌",
                    blockIndex: first?.blockIndex ?? 0,
                    startOffset: 0,
                    endOffset: 0,
                    text: payload.question,
                    note: payload.content,
                    color: "celadon",
                    isQuote: false,
                    audioTime: -1,
                  });
                  bumpHighlights();
                }}
              />
            </div>
          )}
          {route.view === "topics" && (
            <div style={{ flex: 1, minWidth: 0, height: "100%", overflow: "hidden" }}>
              <TopicsView initialTopicId={route.topicId} onOpenSource={openLearnSource} />
            </div>
          )}
          {route.view === "models" && (
            <div style={{ flex: 1, minWidth: 0, height: "100%", overflow: "hidden" }}>
              <MentalModelsView />
            </div>
          )}
          {route.view === "knowledge" && <KnowledgeView />}
          {route.view === "stats" && <StatsView />}
          {route.view === "settings" && <SettingsView />}

          {route.view === "ebook" &&
            (!loggedIn ? (
              <LoginView inShell sectionLabel="已购电子书架 · 需登录同步" />
            ) : EbookShelfComp ? (
              <div style={{ flex: 1, minWidth: 0, height: "100%", overflow: "hidden" }}>
                <EbookShelfComp />
              </div>
            ) : (
              <LibraryView category="ebook" />
            ))}

          {route.view === "ebookDetail" &&
            (EbookDetailViewComp ? (
              <div style={{ flex: 1, minWidth: 0, height: "100%", overflow: "hidden" }}>
                <EbookDetailViewComp enid={route.enid || ""} />
              </div>
            ) : (
              <PlaceholderStage title="电子书详情加载中" desc={`正在打开电子书详情 ${route.enid || ""}…`} />
            ))}

          {route.view === "ebookReader" &&
            (EbookReaderComp ? (
              <div style={{ flex: 1, minWidth: 0, height: "100%", overflow: "hidden" }}>
                <EbookReaderComp enid={route.enid || ""} chapterId={route.chapterId} />
              </div>
            ) : (
              <PlaceholderStage title="电子书阅读器加载中" desc={`正在打开电子书 ${route.enid || ""}…`} />
            ))}
        </main>
      </div>

      {/* 底部全局持久迷你播放条 */}
      <ReadingBar />
      {MiniPlayerComp ? <MiniPlayerComp /> : null}

      {/* 全局模态框：⌘K 搜索、活动与作品中心、快捷键速查、AI 阅读记忆、金句海报工坊与账号登录弹窗 */}
      {commandOpen || true ? <CommandModal /> : null}
      <ActivityCenterDialog
        open={activityCenterOpen}
        onClose={() => setActivityCenterOpen(false)}
        onJumpTarget={handleActivityJump}
      />
      <ShortcutsModal
        open={shortcutsOpen}
        onClose={() => setShortcutsOpen(false)}
      />
      <AiMemoryDialog
        open={aiMemoryOpen}
        onClose={() => setAiMemoryOpen(false)}
        loadMemory={() => api.aiMemory()}
        saveMemory={(content) => api.saveAiMemory(content)}
      />
      {PosterModalComp ? <PosterModalComp /> : null}
      <ImageContextMenu />
      {!focused && <UpdateWhatsNewCard />}
      <Dialog
        open={loginModalOpen}
        onClose={() => setLoginModalOpen(false)}
        title="登录得到账号 · 同步已购书房"
        width={480}
      >
        <LoginPanel
          embedded
          onSuccess={() => {
            setLoginModalOpen(false);
            bumpLibrary();
          }}
        />
      </Dialog>
    </div>
    </LearningSession.Provider>
  );
}

import React from "react";
import {
  BarChart3,
  BookOpen,
  Brain,
  Compass,
  FolderKanban,
  GraduationCap,
  Headphones,
  Highlighter,
  Keyboard,
  Layers,
  LayoutGrid,
  Monitor,
  Moon,
  Palette,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Settings,
  Shuffle,
  Sparkles,
  Sun,
} from "lucide-react";
import type { Category, ColorMode } from "../../api/client";
import { detectWailsHost, useAppStore, type RouteView } from "../../stores/app";
import { useCatalogStore } from "../../stores/catalog";
import { SIP_LAYOUT, SIP_THEMES } from "../../theme/tokens";
import { formatShortcut, isMacWails } from "../../utils/platform";
import { AccountSwitcher } from "../auth/AccountSwitcher";
import { BrandMark, Popover } from "../common";

function HistoryButtons() {
  const back = useAppStore((s) => s.past.length > 0);
  const forward = useAppStore((s) => s.future.length > 0);
  return (
    <div style={{ display: "flex", justifyContent: "center", gap: 4 }}>
      <button
        className="sip-btn sip-btn--ghost sip-btn--icon"
        disabled={!back}
        title="后退 (Alt + ←)"
        onClick={() => useAppStore.getState().goBack()}
      >
        ←
      </button>
      <button
        className="sip-btn sip-btn--ghost sip-btn--icon"
        disabled={!forward}
        title="前进 (Alt + →)"
        onClick={() => useAppStore.getState().goForward()}
      >
        →
      </button>
    </div>
  );
}

export function Sidebar() {
  const route = useAppStore((s) => s.route);
  const loggedIn = useAppStore((s) => s.loggedIn);
  const navigate = useAppStore((s) => s.navigate);
  const collapsed = useAppStore((s) => s.sidebarCollapsed);
  const toggleSidebar = useAppStore((s) => s.toggleSidebar);
  const setCommandOpen = useAppStore((s) => s.setCommandOpen);
  const setActivityCenterOpen = useAppStore((s) => s.setActivityCenterOpen);
  const setShortcutsOpen = useAppStore((s) => s.setShortcutsOpen);
  const libraryCounts = useAppStore((s) => s.libraryCounts);
  const settings = useAppStore((s) => s.settings);
  const setTheme = useAppStore((s) => s.setTheme);
  const setColorMode = useAppStore((s) => s.setColorMode);

  const catalogProductType = useCatalogStore((s) => s.productType);
  const selectCatalogProductType = useCatalogStore((s) => s.selectProductType);

  const macTrafficInset = isMacWails(detectWailsHost());
  const scToggleSidebar = formatShortcut("\\");
  const scSearch = formatShortcut("K");
  const scSettings = formatShortcut(",");

  const countOf = (cat: Category): number | undefined =>
    loggedIn ? libraryCounts.find((c) => c.category === cat)?.count : undefined;

  const isView = (v: RouteView, cat?: Category) => {
    if (cat) {
      if (cat === "ebook" && !route.fromCatalog && (route.view === "ebook" || route.view === "ebookReader")) {
        return true;
      }
      return route.view === v && (route.category || "bauhinia") === cat;
    }
    return route.view === v;
  };

  const inCatalogContext = route.view === "catalog" || Boolean(route.fromCatalog);

  const catalogItems: {
    id: string;
    productType: string;
    testId: string;
    label: string;
    icon: React.ReactNode;
    active: boolean;
    onClick: () => void;
  }[] = [
    {
      id: "catalog-all",
      productType: "0",
      testId: "nav-catalog-all",
      label: "全部内容",
      icon: <LayoutGrid size={15} />,
      active: inCatalogContext && catalogProductType === "0",
      onClick: () => {
        navigate({ view: "catalog" });
        void selectCatalogProductType("0");
      },
    },
    {
      id: "catalog-course",
      productType: "66",
      testId: "nav-catalog-course",
      label: "官方课程",
      icon: <GraduationCap size={15} />,
      active: inCatalogContext && catalogProductType === "66",
      onClick: () => {
        navigate({ view: "catalog" });
        void selectCatalogProductType("66");
      },
    },
    {
      id: "catalog-odob",
      productType: "13",
      testId: "nav-catalog-odob",
      label: "官方听书",
      icon: <Headphones size={15} />,
      active: inCatalogContext && catalogProductType === "13",
      onClick: () => {
        navigate({ view: "catalog" });
        void selectCatalogProductType("13");
      },
    },
    {
      id: "catalog-ebook",
      productType: "2",
      testId: "nav-catalog-ebook",
      label: "官方电子书",
      icon: <BookOpen size={15} />,
      active: inCatalogContext && catalogProductType === "2",
      onClick: () => {
        navigate({ view: "catalog" });
        void selectCatalogProductType("2");
      },
    },
  ];

  const studyItems: {
    id: string;
    label: string;
    icon: React.ReactNode;
    active: boolean;
    onClick: () => void;
  }[] = [
    {
      id: "home",
      label: "继续学习",
      icon: <Compass size={15} />,
      active: isView("home"),
      onClick: () => navigate({ view: "home" }),
    },
    {
      id: "walk",
      label: "今日复习",
      icon: <Shuffle size={15} />,
      active: isView("walk"),
      onClick: () => navigate({ view: "walk" }),
    },
    {
      id: "askLibrary",
      label: "问书房",
      icon: <Sparkles size={15} />,
      active: isView("askLibrary"),
      onClick: () => navigate({ view: "askLibrary" }),
    },
    {
      id: "topics",
      label: "专题研究",
      icon: <FolderKanban size={15} />,
      active: isView("topics"),
      onClick: () => navigate({ view: "topics" }),
    },
    {
      id: "models",
      label: "思维模型",
      icon: <Brain size={15} />,
      active: isView("models"),
      onClick: () => navigate({ view: "models" }),
    },
    {
      id: "knowledge",
      label: "知识本",
      icon: <Highlighter size={15} />,
      active: isView("knowledge"),
      onClick: () => navigate({ view: "knowledge" }),
    },
    {
      id: "stats",
      label: "学习统计",
      icon: <BarChart3 size={15} />,
      active: isView("stats"),
      onClick: () => navigate({ view: "stats" }),
    },
  ];

  const shelfItems: {
    id: Category;
    label: string;
    icon: React.ReactNode;
    count?: number;
    active: boolean;
    onClick: () => void;
  }[] = [
    {
      id: "bauhinia",
      label: "已购课程",
      icon: <GraduationCap size={15} />,
      count: countOf("bauhinia"),
      active: isView("library", "bauhinia"),
      onClick: () => navigate({ view: "library", category: "bauhinia" }),
    },
    {
      id: "odob",
      label: "已购听书",
      icon: <Headphones size={15} />,
      count: countOf("odob"),
      active: isView("library", "odob"),
      onClick: () => navigate({ view: "library", category: "odob" }),
    },
    {
      id: "ebook",
      label: "已购电子书",
      icon: <BookOpen size={15} />,
      count: countOf("ebook"),
      active: isView("library", "ebook"),
      onClick: () => navigate({ view: "library", category: "ebook" }),
    },
  ];

  const themePicker = (
    <Popover
      side="top"
      align="start"
      width={236}
      trigger={
        <button
          type="button"
          title="切换主题与明暗"
          data-testid="sidebar-theme-btn"
          className="sip-btn sip-btn--ghost sip-btn--icon"
          style={collapsed ? { width: 34, height: 34, borderRadius: 9 } : undefined}
        >
          <Palette size={15} />
        </button>
      }
    >
      {() => (
        <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
          <div style={{ fontSize: 11.5, fontWeight: 600, color: "var(--muted)" }}>外观模式</div>
          <div
            style={{
              display: "grid",
              gridTemplateColumns: "repeat(3, 1fr)",
              gap: 4,
              padding: 3,
              borderRadius: 7,
              background: "var(--card)",
              border: "1px solid var(--border)",
            }}
          >
            {(
              [
                { id: "light", label: "浅色", icon: <Sun size={12} /> },
                { id: "dark", label: "深色", icon: <Moon size={12} /> },
                { id: "system", label: "系统", icon: <Monitor size={12} /> },
              ] as { id: ColorMode; label: string; icon: React.ReactNode }[]
            ).map((m) => {
              const active = settings.colorMode === m.id;
              return (
                <button
                  key={m.id}
                  type="button"
                  onClick={() => void setColorMode(m.id)}
                  style={{
                    height: 26,
                    borderRadius: 5,
                    display: "inline-flex",
                    alignItems: "center",
                    justifyContent: "center",
                    gap: 4,
                    fontSize: 11.5,
                    fontWeight: active ? 600 : 400,
                    background: active ? "var(--paper)" : "transparent",
                    color: active ? "var(--ink)" : "var(--muted)",
                  }}
                >
                  {m.icon}
                  {m.label}
                </button>
              );
            })}
          </div>
          <div style={{ fontSize: 11.5, fontWeight: 600, color: "var(--muted)", marginTop: 2 }}>五套东方主题</div>
          <div style={{ display: "flex", flexDirection: "column", gap: 4 }}>
            {SIP_THEMES.map((t) => {
              const active = settings.theme === t.id;
              return (
                <button
                  key={t.id}
                  type="button"
                  data-testid={`theme-option-${t.id}`}
                  onClick={() => void setTheme(t.id)}
                  style={{
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "space-between",
                    padding: "6px 8px",
                    borderRadius: 7,
                    background: active ? "var(--card)" : "transparent",
                    border: `1px solid ${active ? "var(--border)" : "transparent"}`,
                    color: "var(--ink)",
                  }}
                >
                  <span style={{ display: "flex", alignItems: "center", gap: 8 }}>
                    <span
                      style={{
                        width: 12,
                        height: 12,
                        borderRadius: "50%",
                        background: t.light.accentDot,
                        border: "1px solid var(--border)",
                        display: "inline-block",
                      }}
                    />
                    <span style={{ fontSize: 12.5, fontWeight: active ? 600 : 400 }}>{t.name}</span>
                  </span>
                  <span style={{ fontSize: 11, color: "var(--muted)" }}>{t.subtitle.split("·")[0]}</span>
                </button>
              );
            })}
          </div>
        </div>
      )}
    </Popover>
  );

  // ─────────────── 80px 折叠图标轨 ───────────────
  if (collapsed) {
    return (
      <aside
        data-testid="sidebar-collapsed"
        style={{
          width: SIP_LAYOUT.COLLAPSED_RAIL_W,
          flexShrink: 0,
          height: "100%",
          background: "var(--card)",
          borderRight: "1px solid var(--border)",
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          justifyContent: "space-between",
        }}
      >
        <div style={{ width: "100%", display: "flex", flexDirection: "column", alignItems: "center", minHeight: 0, overflowY: "auto" }}>
          {/* 48px 顶栏：仅 macOS Wails 下让出左上角红绿灯热区；Windows/浏览器模式居中放置展开键 */}
          <div
            className="sip-topbar wails-drag"
            style={{
              width: "100%",
              justifyContent: "center",
              padding: 0,
            }}
          >
            {!macTrafficInset && (
              <button
                type="button"
                title={`展开侧栏 (${scToggleSidebar})`}
                data-testid="sidebar-toggle"
                onClick={toggleSidebar}
                className="sip-btn sip-btn--ghost sip-btn--icon"
              >
                <PanelLeftOpen size={16} />
              </button>
            )}
          </div>

          <div
            style={{
              display: "flex",
              flexDirection: "column",
              alignItems: "center",
              gap: 6,
              padding: "10px 0",
              width: "100%",
            }}
          >
            <HistoryButtons />
            {macTrafficInset && (
              <button
                type="button"
                title={`展开侧栏 (${scToggleSidebar})`}
                data-testid="sidebar-toggle"
                onClick={toggleSidebar}
                className="sip-btn sip-btn--ghost sip-btn--icon"
                style={{ width: 36, height: 36, borderRadius: 9 }}
              >
                <PanelLeftOpen size={16} />
              </button>
            )}
            <button
              type="button"
              title={`搜索与命令 (${scSearch})`}
              onClick={() => setCommandOpen(true)}
              className="sip-btn sip-btn--ghost sip-btn--icon"
              style={{ width: 36, height: 36, borderRadius: 9 }}
            >
              <Search size={16} />
            </button>

            <div style={{ width: 28, height: 1, background: "var(--border)", margin: "4px 0" }} />

            <button
              type="button"
              title="官方全库（发现广场）"
              data-testid="nav-catalog-rail"
              onClick={() => navigate({ view: "catalog" })}
              style={{
                width: 36,
                height: 36,
                borderRadius: 9,
                display: "inline-flex",
                alignItems: "center",
                justifyContent: "center",
                background: inCatalogContext ? "var(--paper)" : "transparent",
                color: inCatalogContext ? "var(--accent)" : "var(--muted)",
                border: `1px solid ${inCatalogContext ? "var(--border)" : "transparent"}`,
              }}
            >
              <LayoutGrid size={15} />
            </button>
            <button
              type="button"
              title="AI 学习圈"
              data-testid="nav-aichannel-rail"
              onClick={() => navigate({ view: "aichannel" })}
              style={{
                width: 36,
                height: 36,
                borderRadius: 9,
                display: "inline-flex",
                alignItems: "center",
                justifyContent: "center",
                background: isView("aichannel") ? "var(--paper)" : "transparent",
                color: isView("aichannel") ? "var(--accent)" : "var(--muted)",
                border: `1px solid ${isView("aichannel") ? "var(--border)" : "transparent"}`,
              }}
            >
              <Sparkles size={15} />
            </button>

            <div style={{ width: 28, height: 1, background: "var(--border)", margin: "2px 0" }} />

            {[...studyItems, ...shelfItems].map((item) => (
              <button
                key={item.id}
                type="button"
                title={item.label}
                onClick={item.onClick}
                style={{
                  width: 36,
                  height: 36,
                  borderRadius: 9,
                  display: "inline-flex",
                  alignItems: "center",
                  justifyContent: "center",
                  background: item.active ? "var(--paper)" : "transparent",
                  color: item.active ? "var(--accent)" : "var(--muted)",
                  border: `1px solid ${item.active ? "var(--border)" : "transparent"}`,
                }}
              >
                {item.icon}
              </button>
            ))}
          </div>
        </div>

        <div
          style={{
            display: "flex",
            flexDirection: "column",
            alignItems: "center",
            gap: 6,
            padding: "10px 0 12px",
            borderTop: "1px solid var(--border)",
            width: "100%",
          }}
        >
          <button
            type="button"
            data-testid="sidebar-activity-btn"
            title="活动与作品中心"
            onClick={() => setActivityCenterOpen(true)}
            className="sip-btn sip-btn--ghost sip-btn--icon"
            style={{ width: 34, height: 34, borderRadius: 9 }}
          >
            <Layers size={15} />
          </button>
          <button
            type="button"
            data-testid="sidebar-shortcuts-btn"
            title="快捷键速查 (?)"
            onClick={() => setShortcutsOpen(true)}
            className="sip-btn sip-btn--ghost sip-btn--icon"
            style={{ width: 34, height: 34, borderRadius: 9 }}
          >
            <Keyboard size={15} />
          </button>
          {themePicker}
          <button
            type="button"
            title={`设置 (${scSettings})`}
            onClick={() => navigate({ view: "settings" })}
            style={{
              width: 34,
              height: 34,
              borderRadius: 9,
              display: "inline-flex",
              alignItems: "center",
              justifyContent: "center",
              background: isView("settings") ? "var(--paper)" : "transparent",
              color: isView("settings") ? "var(--accent)" : "var(--muted)",
              border: `1px solid ${isView("settings") ? "var(--border)" : "transparent"}`,
            }}
          >
            <Settings size={15} />
          </button>
          <AccountSwitcher collapsed />
        </div>
      </aside>
    );
  }

  // ─────────────── 220px 展开侧栏 ───────────────
  return (
    <aside
      data-testid="sidebar-expanded"
      style={{
        width: SIP_LAYOUT.SIDEBAR_DEFAULT_W,
        flexShrink: 0,
        height: "100%",
        background: "var(--card)",
        borderRight: "1px solid var(--border)",
        display: "flex",
        flexDirection: "column",
        userSelect: "none",
      }}
    >
      {/* 48px 顶栏：仅 macOS Wails 下左留 84px 避让红绿灯 */}
      <div
        className="sip-topbar wails-drag"
        style={{
          paddingLeft: macTrafficInset ? SIP_LAYOUT.TRAFFIC_LIGHT_SAFE_LEFT : 14,
          paddingRight: 10,
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 7, minWidth: 0 }}>
          <BrandMark size={18} />
          <span
            style={{
              fontFamily: "var(--font-serif)",
              fontSize: 15,
              fontWeight: 600,
              color: "var(--ink)",
              letterSpacing: "0.02em",
              whiteSpace: "nowrap",
            }}
          >
            细品得到
          </span>
        </div>
        <button
          type="button"
          title={`折叠侧栏 (${scToggleSidebar})`}
          data-testid="sidebar-toggle"
          onClick={toggleSidebar}
          className="sip-btn sip-btn--ghost sip-btn--icon"
        >
          <PanelLeftClose size={15} />
        </button>
      </div>

      <HistoryButtons />
      {/* 快捷搜索触发条 */}
      <div style={{ padding: "10px 10px 4px" }}>
        <button
          type="button"
          data-testid="sidebar-search-btn"
          onClick={() => setCommandOpen(true)}
          style={{
            width: "100%",
            height: 30,
            padding: "0 10px",
            borderRadius: 7,
            background: "var(--list)",
            border: "1px solid var(--border)",
            color: "var(--muted)",
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            fontSize: 12.5,
          }}
        >
          <span style={{ display: "inline-flex", alignItems: "center", gap: 7 }}>
            <Search size={13.5} />
            <span>搜索课程、文稿、划线…</span>
          </span>
          <kbd
            style={{
              fontSize: 11,
              fontFamily: "var(--font-sans)",
              color: "var(--muted)",
              opacity: 0.8,
            }}
          >
            {scSearch}
          </kbd>
        </button>
      </div>

      {/* 主导航列表 */}
      <nav style={{ flex: 1, minHeight: 0, overflowY: "auto", padding: "8px 10px", display: "flex", flexDirection: "column", gap: 15 }}>
        <div style={{ flexShrink: 0 }}>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              fontSize: 11,
              fontWeight: 600,
              color: "var(--muted)",
              padding: "0 8px 6px",
              letterSpacing: "0.04em",
            }}
          >
            <span>官方全库</span>
            <span style={{ fontSize: 10, fontWeight: 500, opacity: 0.78 }}>免登录</span>
          </div>
          <div style={{ display: "flex", flexDirection: "column", gap: 2 }}>
            {catalogItems.map((item) => (
              <SidebarRow
                key={item.id}
                testId={item.testId}
                icon={item.icon}
                label={item.label}
                active={item.active}
                onClick={item.onClick}
              />
            ))}
            <SidebarRow
              testId="nav-aichannel"
              icon={<Sparkles size={15} />}
              label="AI 学习圈"
              active={isView("aichannel") || Boolean(route.fromAIChannel)}
              onClick={() => navigate({ view: "aichannel" })}
            />
          </div>
        </div>

        <div style={{ flexShrink: 0 }}>
          <div
            style={{
              fontSize: 11,
              fontWeight: 600,
              color: "var(--muted)",
              padding: "0 8px 6px",
              letterSpacing: "0.04em",
            }}
          >
            我的学习
          </div>
          <div style={{ display: "flex", flexDirection: "column", gap: 2 }}>
            {studyItems.map((item) => (
              <SidebarRow
                key={item.id}
                testId={`nav-${item.id}`}
                icon={item.icon}
                label={item.label}
                active={item.active}
                onClick={item.onClick}
              />
            ))}
          </div>
        </div>

        <div style={{ flexShrink: 0 }}>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              fontSize: 11,
              fontWeight: 600,
              color: "var(--muted)",
              padding: "0 8px 6px",
              letterSpacing: "0.04em",
            }}
          >
            <span>已购书房</span>
            {!loggedIn && <span style={{ fontSize: 10, fontWeight: 500, opacity: 0.75 }}>需登录</span>}
          </div>
          <div style={{ display: "flex", flexDirection: "column", gap: 2 }}>
            {shelfItems.map((item) => (
              <SidebarRow
                key={item.id}
                testId={`nav-shelf-${item.id}`}
                icon={item.icon}
                label={item.label}
                badge={item.count !== undefined ? String(item.count) : undefined}
                active={item.active}
                onClick={item.onClick}
              />
            ))}
          </div>
        </div>
      </nav>

      {/* 底栏：活动与作品 + 账号切换 + 主题色盘 + 快捷键 + 设置 */}
      <div
        style={{
          padding: "8px 10px 10px",
          borderTop: "1px solid var(--border)",
          display: "flex",
          flexDirection: "column",
          gap: 6,
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
          <button
            type="button"
            data-testid="sidebar-activity-btn"
            title="打开活动与作品中心"
            onClick={() => setActivityCenterOpen(true)}
            className="sip-btn sip-btn--ghost"
            style={{
              flex: 1,
              justifyContent: "flex-start",
              gap: 7,
              height: 30,
              padding: "0 8px",
              fontSize: 12.5,
            }}
          >
            <Layers size={14} style={{ color: "var(--accent)", flexShrink: 0 }} />
            <span>活动与作品</span>
          </button>
          <button
            type="button"
            data-testid="sidebar-shortcuts-btn"
            title="查看快捷键 (?)"
            onClick={() => setShortcutsOpen(true)}
            className="sip-btn sip-btn--ghost"
            style={{
              height: 30,
              padding: "0 7px",
              gap: 4,
              fontSize: 12,
              flexShrink: 0,
            }}
          >
            <Keyboard size={13.5} />
            <kbd
              style={{
                fontSize: 10.5,
                fontFamily: "var(--font-mono)",
                color: "var(--muted)",
              }}
            >
              ?
            </kbd>
          </button>
        </div>
        <AccountSwitcher />
        <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", padding: "0 2px" }}>
          <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
            {themePicker}
            <button
              type="button"
              title={`搜索与命令 (${scSearch})`}
              onClick={() => setCommandOpen(true)}
              className="sip-btn sip-btn--ghost sip-btn--icon"
            >
              <Search size={14.5} />
            </button>
          </div>
          <button
            type="button"
            data-testid="nav-settings"
            title={`设置 (${scSettings})`}
            onClick={() => navigate({ view: "settings" })}
            className={`sip-btn sip-btn--ghost ${isView("settings") ? "is-active" : ""}`}
            style={{ gap: 5, padding: "0 8px" }}
          >
            <Settings size={14} />
            <span>设置</span>
          </button>
        </div>
      </div>
    </aside>
  );
}

function SidebarRow({
  icon,
  label,
  badge,
  active,
  onClick,
  testId,
}: {
  icon: React.ReactNode;
  label: string;
  badge?: string;
  active: boolean;
  onClick: () => void;
  testId?: string;
}) {
  return (
    <button
      type="button"
      data-testid={testId}
      onClick={onClick}
      style={{
        width: "100%",
        minHeight: 32,
        flexShrink: 0,
        padding: "0 10px",
        borderRadius: 7,
        display: "flex",
        alignItems: "center",
        justifyContent: "space-between",
        gap: 8,
        background: active ? "var(--paper)" : "transparent",
        border: `1px solid ${active ? "var(--border)" : "transparent"}`,
        color: active ? "var(--ink)" : "var(--muted)",
        fontWeight: active ? 600 : 500,
        fontSize: 13,
        textAlign: "left",
      }}
    >
      <span style={{ display: "inline-flex", alignItems: "center", gap: 9, minWidth: 0 }}>
        <span style={{ color: active ? "var(--accent)" : "var(--muted)", display: "inline-flex", flexShrink: 0 }}>
          {icon}
        </span>
        <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{label}</span>
      </span>
      {badge !== undefined && (
        <span style={{ fontSize: 11.5, color: "var(--muted)", fontWeight: 400, flexShrink: 0 }}>{badge}</span>
      )}
    </button>
  );
}

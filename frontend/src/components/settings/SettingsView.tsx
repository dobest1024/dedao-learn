import React, { useCallback, useEffect, useState } from "react";
import {
  Check,
  CheckCircle2,
  Cpu,
  Download,
  FolderOpen,
  HardDrive,
  Monitor,
  Moon,
  Palette,
  RefreshCw,
  RotateCcw,
  Settings as SettingsIcon,
  ShieldCheck,
  Sparkles,
  Sun,
  Type,
} from "lucide-react";
import { api, type ColorMode, type Download as DownloadTask } from "../../api/client";
import { DEFAULT_SETTINGS, useAppStore } from "../../stores/app";
import { READER_FONTS, resolveEffectiveMode, resolveReaderFontFamily, SIP_THEMES } from "../../theme/tokens";
import { AccountSwitcher } from "../auth/AccountSwitcher";
import { Button, EmptyState, Spinner } from "../common";

const AI_PRESETS = [
  { label: "DeepSeek", baseUrl: "https://api.deepseek.com/v1", model: "deepseek-chat" },
  { label: "OpenAI", baseUrl: "https://api.openai.com/v1", model: "gpt-4o-mini" },
  { label: "OpenRouter", baseUrl: "https://openrouter.ai/api/v1", model: "anthropic/claude-3.5-haiku" },
  { label: "Ollama 本地", baseUrl: "http://127.0.0.1:11434/v1", model: "qwen2.5:7b" },
];

/**
 * 设置页：
 * 1. 外观（五套四字主题 + 浅色/深色/跟随系统）
 * 2. 阅读排版默认值（字体、字号、行高、版心宽度 + 实时纸面预览）
 * 3. AI 伴读配置（baseUrl / model / apiKey 只写不读）
 * 4. 数据目录、账号与离线音频任务队列
 */
export function SettingsView() {
  const appInfo = useAppStore((s) => s.appInfo);
  const settings = useAppStore((s) => s.settings);
  const updateSettings = useAppStore((s) => s.updateSettings);
  const toast = useAppStore((s) => s.toast);

  // AI 表单本地草稿（apiKey 只写不读，保存后立刻清空内存）
  const [baseUrl, setBaseUrl] = useState(settings.ai.baseUrl || "");
  const [model, setModel] = useState(settings.ai.model || "");
  const [apiKeyDraft, setApiKeyDraft] = useState("");
  const [savingAi, setSavingAi] = useState(false);

  // 离线下载任务
  const [downloads, setDownloads] = useState<DownloadTask[]>([]);
  const [loadingDownloads, setLoadingDownloads] = useState(true);

  useEffect(() => {
    setBaseUrl(settings.ai.baseUrl || "");
    setModel(settings.ai.model || "");
  }, [settings.ai.baseUrl, settings.ai.model]);

  const loadDownloads = useCallback(async () => {
    try {
      const list = await api.downloads();
      setDownloads(list || []);
    } catch {
      setDownloads([]);
    } finally {
      setLoadingDownloads(false);
    }
  }, []);

  useEffect(() => {
    void loadDownloads();
  }, [loadDownloads]);

  // 有进行中的离线任务时每 2.5 秒轮询，否则静止
  useEffect(() => {
    const hasActive = downloads.some((d) => d.status === "queued" || d.status === "running");
    if (!hasActive) return;
    const t = window.setInterval(() => {
      void loadDownloads();
    }, 2500);
    return () => window.clearInterval(t);
  }, [downloads, loadDownloads]);

  const handleSaveAi = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingAi(true);
    try {
      const cleanKey = apiKeyDraft.trim();
      await updateSettings({
        ai: {
          baseUrl: baseUrl.trim(),
          model: model.trim(),
          hasKey: settings.ai.hasKey || Boolean(cleanKey),
          ...(cleanKey ? { apiKey: cleanKey } : {}),
        },
      });
      setApiKeyDraft("");
      toast("AI 伴读设置已保存", "success");
    } catch (err) {
      toast((err as Error).message || "保存 AI 设置失败", "error");
    } finally {
      setSavingAi(false);
    }
  };

  const handleResetTypography = async () => {
    await updateSettings({
      readerFont: DEFAULT_SETTINGS.readerFont,
      readerFontSize: DEFAULT_SETTINGS.readerFontSize,
      readerLineHeight: DEFAULT_SETTINGS.readerLineHeight,
      readerWidth: DEFAULT_SETTINGS.readerWidth,
    });
    toast("已恢复默认阅读排版");
  };

  const handleRevealDataDir = async () => {
    if (!appInfo?.dataDir) return;
    try {
      await api.reveal(appInfo.dataDir);
    } catch (e) {
      toast((e as Error).message || "无法打开目录", "error");
    }
  };

  const effectiveScheme = resolveEffectiveMode(settings.colorMode);

  return (
    <div style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "column", background: "var(--paper)" }}>
      <header className="sip-topbar wails-drag">
        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          <SettingsIcon size={15} style={{ color: "var(--accent)" }} />
          <h1 style={{ margin: 0, fontSize: 14.5, fontWeight: 600 }}>设置</h1>
        </div>
        {appInfo && (
          <span style={{ fontSize: 12, color: "var(--muted)" }}>细品得到 v{appInfo.version}</span>
        )}
      </header>

      <div style={{ flex: 1, overflowY: "auto", padding: "24px 28px 48px" }}>
        <div style={{ maxWidth: 760, margin: "0 auto", display: "flex", flexDirection: "column", gap: 24 }}>
          {/* 1. 外观与五套主题 */}
          <SettingsCard
            icon={<Palette size={15} />}
            title="外观与五套东方主题"
            subtitle="全局严格遵循三阶纸感表面（正文 / 列表 / 卡片），零杂色干扰"
            extra={
              <div
                style={{
                  display: "inline-flex",
                  gap: 3,
                  padding: 3,
                  borderRadius: 7,
                  background: "var(--card)",
                  border: "1px solid var(--border)",
                }}
              >
                {(
                  [
                    { id: "light", label: "浅色", icon: <Sun size={12.5} /> },
                    { id: "dark", label: "深色", icon: <Moon size={12.5} /> },
                    { id: "system", label: "跟随系统", icon: <Monitor size={12.5} /> },
                  ] as { id: ColorMode; label: string; icon: React.ReactNode }[]
                ).map((m) => {
                  const active = settings.colorMode === m.id;
                  return (
                    <button
                      key={m.id}
                      type="button"
                      data-testid={`settings-mode-${m.id}`}
                      onClick={() => void updateSettings({ colorMode: m.id })}
                      style={{
                        height: 26,
                        padding: "0 10px",
                        borderRadius: 5,
                        display: "inline-flex",
                        alignItems: "center",
                        gap: 5,
                        fontSize: 12,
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
            }
          >
            <div
              style={{
                display: "grid",
                gridTemplateColumns: "repeat(auto-fill, minmax(216px, 1fr))",
                gap: 10,
              }}
            >
              {SIP_THEMES.map((t) => {
                const active = settings.theme === t.id;
                const p = t[effectiveScheme];
                return (
                  <button
                    key={t.id}
                    type="button"
                    data-testid={`settings-theme-${t.id}`}
                    onClick={() => void updateSettings({ theme: t.id })}
                    style={{
                      display: "flex",
                      flexDirection: "column",
                      gap: 10,
                      padding: 12,
                      borderRadius: 10,
                      background: "var(--paper)",
                      border: `1.5px solid ${active ? "var(--accent-dot)" : "var(--border)"}`,
                      textAlign: "left",
                    }}
                  >
                    {/* 三阶表面预览色块 */}
                    <div
                      style={{
                        height: 36,
                        borderRadius: 6,
                        border: `1px solid ${p.border}`,
                        overflow: "hidden",
                        display: "grid",
                        gridTemplateColumns: "1fr 1.2fr 2fr",
                      }}
                    >
                      <div style={{ background: p.card }} />
                      <div style={{ background: p.list, borderLeft: `1px solid ${p.border}` }} />
                      <div
                        style={{
                          background: p.paper,
                          borderLeft: `1px solid ${p.border}`,
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "space-between",
                          padding: "0 8px",
                        }}
                      >
                        <span
                          style={{
                            fontSize: 11,
                            fontFamily: "var(--font-serif)",
                            color: p.ink,
                            fontWeight: 600,
                          }}
                        >
                          细品
                        </span>
                        <span
                          style={{
                            width: 8,
                            height: 8,
                            borderRadius: "50%",
                            background: p.accentDot,
                          }}
                        />
                      </div>
                    </div>

                    <div>
                      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                        <span style={{ fontSize: 13.5, fontWeight: 600, color: "var(--ink)" }}>{t.name}</span>
                        {active && <Check size={14} style={{ color: "var(--accent-dot)" }} />}
                      </div>
                      <div style={{ fontSize: 11.5, color: "var(--muted)", marginTop: 3, lineHeight: 1.45 }}>
                        {t.description}
                      </div>
                    </div>
                  </button>
                );
              })}
            </div>
          </SettingsCard>

          {/* 2. 阅读排版默认值 */}
          <SettingsCard
            icon={<Type size={15} />}
            title="阅读排版默认值"
            subtitle="单讲阅读器顶栏 Aa 浮层与此处共用同一套排版配置"
            extra={
              <Button variant="ghost" size="sm" icon={<RotateCcw size={12.5} />} onClick={() => void handleResetTypography()}>
                恢复默认
              </Button>
            }
          >
            <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
              {/* 字体 */}
              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12 }}>
                <span style={{ fontSize: 13, fontWeight: 500 }}>正文字体</span>
                <div style={{ display: "inline-flex", gap: 6 }}>
                  {READER_FONTS.map((f) => {
                    const active = settings.readerFont === f.id;
                    return (
                      <button
                        key={f.id}
                        type="button"
                        onClick={() => void updateSettings({ readerFont: f.id })}
                        style={{
                          height: 30,
                          padding: "0 12px",
                          borderRadius: 7,
                          fontFamily: f.family,
                          fontSize: 13,
                          fontWeight: active ? 600 : 400,
                          background: active ? "var(--card)" : "var(--paper)",
                          border: `1px solid ${active ? "var(--accent-dot)" : "var(--border)"}`,
                          color: "var(--ink)",
                        }}
                      >
                        {f.name}
                      </button>
                    );
                  })}
                </div>
              </div>

              {/* 字号 / 行高 / 版心宽度 */}
              <SliderRow
                label="正文字号"
                valueText={`${settings.readerFontSize} px`}
                min={14}
                max={26}
                step={1}
                value={settings.readerFontSize}
                onChange={(v) => void updateSettings({ readerFontSize: v })}
              />
              <SliderRow
                label="段落行高"
                valueText={settings.readerLineHeight.toFixed(2)}
                min={1.5}
                max={2.3}
                step={0.05}
                value={settings.readerLineHeight}
                onChange={(v) => void updateSettings({ readerLineHeight: Number(v.toFixed(2)) })}
              />

              {/* 版心宽度四档预设：窄版 / 标准 / 宽屏 / 全面撑开 */}
              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12 }}>
                <span style={{ fontSize: 13, fontWeight: 500 }}>版心宽度</span>
                <div style={{ display: "inline-flex", gap: 6, flexWrap: "wrap" }}>
                  {[
                    { w: 600, label: "窄版" },
                    { w: 680, label: "标准" },
                    { w: 820, label: "宽屏" },
                    { w: 0, label: "全面撑开" },
                  ].map((opt) => {
                    const active =
                      opt.w === 0
                        ? settings.readerWidth === 0
                        : settings.readerWidth > 0 && Math.abs(settings.readerWidth - opt.w) <= 35;
                    return (
                      <button
                        key={opt.w}
                        type="button"
                        data-testid={`settings-width-${opt.w}`}
                        onClick={() => void updateSettings({ readerWidth: opt.w })}
                        style={{
                          height: 30,
                          padding: "0 12px",
                          borderRadius: 7,
                          fontSize: 13,
                          fontWeight: active ? 600 : 400,
                          background: active ? "var(--card)" : "var(--paper)",
                          border: `1px solid ${active ? "var(--accent-dot)" : "var(--border)"}`,
                          color: "var(--ink)",
                        }}
                      >
                        {opt.label}
                      </button>
                    );
                  })}
                </div>
              </div>

              <SliderRow
                label="自定义版心最大宽度"
                valueText={settings.readerWidth === 0 ? "全面撑开 (100%)" : `${settings.readerWidth} px`}
                min={540}
                max={860}
                step={20}
                value={settings.readerWidth === 0 ? 860 : settings.readerWidth}
                onChange={(v) => void updateSettings({ readerWidth: v })}
              />

              {/* 实时纸样预览 */}
              <div
                style={{
                  padding: "16px 20px",
                  borderRadius: 9,
                  background: "var(--paper)",
                  border: "1px solid var(--border)",
                  fontFamily: resolveReaderFontFamily(settings.readerFont),
                  fontSize: settings.readerFontSize,
                  lineHeight: settings.readerLineHeight,
                  color: "var(--ink)",
                }}
              >
                真正的学习不是把知识装进脑袋，而是让它改变你看待世界的方式。选择意味着放弃，放弃掉的最大价值就是成本。
              </div>
            </div>
          </SettingsCard>

          {/* 3. AI 伴读接口配置 */}
          <SettingsCard
            icon={<Sparkles size={15} />}
            title="AI 伴读与导读模型"
            subtitle="支持任意 OpenAI 兼容 /chat/completions 接口（API Key 只写不读，绝不回显）"
            extra={
              settings.ai.hasKey ? (
                <span
                  style={{
                    fontSize: 12,
                    color: "var(--accent)",
                    display: "inline-flex",
                    alignItems: "center",
                    gap: 4,
                  }}
                >
                  <CheckCircle2 size={13} /> 已配置密钥
                </span>
              ) : (
                <span style={{ fontSize: 12, color: "var(--muted)" }}>未配置密钥</span>
              )
            }
          >
            <form onSubmit={handleSaveAi} style={{ display: "flex", flexDirection: "column", gap: 12 }}>
              <div style={{ display: "flex", alignItems: "center", gap: 6, flexWrap: "wrap" }}>
                <span style={{ fontSize: 12, color: "var(--muted)" }}>常用预设：</span>
                {AI_PRESETS.map((p) => (
                  <button
                    key={p.label}
                    type="button"
                    onClick={() => {
                      setBaseUrl(p.baseUrl);
                      setModel(p.model);
                    }}
                    style={{
                      padding: "3px 9px",
                      borderRadius: 6,
                      fontSize: 12,
                      background: "var(--paper)",
                      border: "1px solid var(--border)",
                      color: "var(--ink)",
                    }}
                  >
                    {p.label}
                  </button>
                ))}
              </div>

              <div style={{ display: "grid", gridTemplateColumns: "1.4fr 1fr", gap: 10 }}>
                <label style={{ display: "flex", flexDirection: "column", gap: 5 }}>
                  <span style={{ fontSize: 12, color: "var(--muted)" }}>Base URL</span>
                  <input
                    type="text"
                    value={baseUrl}
                    onChange={(e) => setBaseUrl(e.target.value)}
                    placeholder="https://api.deepseek.com/v1"
                    className="sip-input"
                    style={{ height: 32 }}
                  />
                </label>

                <label style={{ display: "flex", flexDirection: "column", gap: 5 }}>
                  <span style={{ fontSize: 12, color: "var(--muted)" }}>模型名称 (Model)</span>
                  <input
                    type="text"
                    value={model}
                    onChange={(e) => setModel(e.target.value)}
                    placeholder="deepseek-chat"
                    className="sip-input"
                    style={{ height: 32 }}
                  />
                </label>
              </div>

              <label style={{ display: "flex", flexDirection: "column", gap: 5 }}>
                <span style={{ fontSize: 12, color: "var(--muted)" }}>
                  API Key {settings.ai.hasKey ? "（已存储，留空则保持原密钥不变）" : "（本地 Ollama 可随便填或留空）"}
                </span>
                <input
                  type="password"
                  value={apiKeyDraft}
                  onChange={(e) => setApiKeyDraft(e.target.value)}
                  placeholder={settings.ai.hasKey ? "••••••••••••••••（输入新 Key 以替换）" : "sk-..."}
                  autoComplete="new-password"
                  spellCheck={false}
                  className="sip-input"
                  style={{ height: 32, fontFamily: "var(--font-mono)" }}
                />
              </label>

              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginTop: 4 }}>
                <span style={{ fontSize: 11.5, color: "var(--muted)", display: "inline-flex", alignItems: "center", gap: 5 }}>
                  <ShieldCheck size={13} style={{ color: "var(--accent-dot)" }} />
                  密钥仅写入本机数据库，前端读取设置时永不返回明文
                </span>
                <Button type="submit" variant="primary" loading={savingAi}>
                  保存 AI 配置
                </Button>
              </div>
            </form>
          </SettingsCard>

          {/* 4. 本地数据目录、账号与离线任务 */}
          <SettingsCard
            icon={<HardDrive size={15} />}
            title="本地数据目录与离线音频任务"
            subtitle="所有课程文稿缓存、SQLite 数据库与离线 MP3 均存储在本机目录"
            extra={
              <Button variant="ghost" size="sm" icon={<RefreshCw size={12.5} />} onClick={() => void loadDownloads()}>
                刷新任务
              </Button>
            }
          >
            <div style={{ display: "flex", flexDirection: "column", gap: 14 }}>
              <div
                style={{
                  display: "grid",
                  gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))",
                  gap: 10,
                }}
              >
                <div
                  style={{
                    padding: "11px 13px",
                    borderRadius: 8,
                    background: "var(--paper)",
                    border: "1px solid var(--border)",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "space-between",
                    gap: 8,
                  }}
                >
                  <div style={{ minWidth: 0 }}>
                    <div style={{ fontSize: 11.5, color: "var(--muted)" }}>数据存储目录</div>
                    <div
                      style={{
                        fontSize: 12.5,
                        fontFamily: "var(--font-mono)",
                        color: "var(--ink)",
                        marginTop: 3,
                        overflow: "hidden",
                        textOverflow: "ellipsis",
                        whiteSpace: "nowrap",
                      }}
                    >
                      {appInfo?.dataDir || "~/.dedao-learn"}
                    </div>
                  </div>
                  <Button variant="secondary" size="sm" icon={<FolderOpen size={12.5} />} onClick={() => void handleRevealDataDir()}>
                    打开
                  </Button>
                </div>

                <div
                  style={{
                    padding: "11px 13px",
                    borderRadius: 8,
                    background: "var(--paper)",
                    border: "1px solid var(--border)",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "space-between",
                    gap: 8,
                  }}
                >
                  <div>
                    <div style={{ fontSize: 11.5, color: "var(--muted)" }}>离线转码引擎 (ffmpeg)</div>
                    <div style={{ fontSize: 12.5, color: "var(--ink)", marginTop: 3, display: "flex", alignItems: "center", gap: 6 }}>
                      <Cpu size={13} style={{ color: appInfo?.ffmpeg ? "var(--accent)" : "var(--muted)" }} />
                      <span>{appInfo?.ffmpeg ? "已就绪（支持 HLS 离线转 MP3）" : "未检测到本机 ffmpeg"}</span>
                    </div>
                  </div>
                </div>
              </div>

              {/* 账号快速管理 */}
              <div
                style={{
                  padding: "8px 10px",
                  borderRadius: 8,
                  background: "var(--paper)",
                  border: "1px solid var(--border)",
                }}
              >
                <AccountSwitcher />
              </div>

              {/* 离线下载队列 */}
              <div>
                <div style={{ fontSize: 12.5, fontWeight: 600, color: "var(--ink)", marginBottom: 8 }}>
                  离线音频缓存队列（{downloads.length}）
                </div>
                {loadingDownloads ? (
                  <Spinner size={15} label="读取离线任务…" />
                ) : downloads.length === 0 ? (
                  <EmptyState
                    compact
                    icon={<Download size={28} />}
                    title="暂无离线下载任务"
                    description="在任意单讲顶栏点击「离线」即可将音频合并缓存到本地。"
                  />
                ) : (
                  <div
                    style={{
                      display: "flex",
                      flexDirection: "column",
                      borderRadius: 8,
                      border: "1px solid var(--border)",
                      overflow: "hidden",
                      background: "var(--paper)",
                    }}
                  >
                    {downloads.map((d, idx) => (
                      <div
                        key={d.enid}
                        style={{
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "space-between",
                          gap: 12,
                          padding: "9px 12px",
                          borderBottom: idx === downloads.length - 1 ? "none" : "1px solid var(--border)",
                          fontSize: 12.5,
                        }}
                      >
                        <div style={{ minWidth: 0, flex: 1 }}>
                          <div
                            style={{
                              fontWeight: 500,
                              color: "var(--ink)",
                              overflow: "hidden",
                              textOverflow: "ellipsis",
                              whiteSpace: "nowrap",
                            }}
                          >
                            {d.title || d.enid}
                          </div>
                          {d.error && <div style={{ fontSize: 11.5, color: "#B91C1C", marginTop: 2 }}>{d.error}</div>}
                        </div>
                        <span
                          style={{
                            fontSize: 11.5,
                            fontWeight: 500,
                            color:
                              d.status === "done"
                                ? "var(--accent)"
                                : d.status === "error"
                                  ? "#B91C1C"
                                  : "var(--muted)",
                            display: "inline-flex",
                            alignItems: "center",
                            gap: 5,
                            flexShrink: 0,
                          }}
                        >
                          {(d.status === "running" || d.status === "queued") && <Spinner size={12} />}
                          {d.status === "done"
                            ? "已离线"
                            : d.status === "running"
                              ? "转码中…"
                              : d.status === "queued"
                                ? "排队中"
                                : "失败"}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          </SettingsCard>
        </div>
      </div>
    </div>
  );
}

function SettingsCard({
  icon,
  title,
  subtitle,
  extra,
  children,
}: {
  icon: React.ReactNode;
  title: string;
  subtitle?: string;
  extra?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section
      style={{
        padding: "18px 20px",
        borderRadius: 12,
        background: "var(--list)",
        border: "1px solid var(--border)",
        display: "flex",
        flexDirection: "column",
        gap: 16,
      }}
    >
      <div style={{ display: "flex", alignItems: "flex-start", justifyContent: "space-between", gap: 12, flexWrap: "wrap" }}>
        <div>
          <div style={{ display: "flex", alignItems: "center", gap: 7, fontSize: 14, fontWeight: 600, color: "var(--ink)" }}>
            <span style={{ color: "var(--accent)", display: "inline-flex" }}>{icon}</span>
            <span>{title}</span>
          </div>
          {subtitle && <div style={{ fontSize: 12, color: "var(--muted)", marginTop: 3 }}>{subtitle}</div>}
        </div>
        {extra}
      </div>
      {children}
    </section>
  );
}

function SliderRow({
  label,
  valueText,
  min,
  max,
  step,
  value,
  onChange,
}: {
  label: string;
  valueText: string;
  min: number;
  max: number;
  step: number;
  value: number;
  onChange: (next: number) => void;
}) {
  return (
    <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 16 }}>
      <span style={{ fontSize: 13, fontWeight: 500, minWidth: 110 }}>{label}</span>
      <input
        type="range"
        min={min}
        max={max}
        step={step}
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
        style={{ flex: 1, maxWidth: 320, accentColor: "var(--accent-dot)", cursor: "pointer" }}
      />
      <span
        style={{
          fontSize: 12.5,
          fontFamily: "var(--font-mono)",
          color: "var(--muted)",
          width: 68,
          textAlign: "right",
        }}
      >
        {valueText}
      </span>
    </div>
  );
}

import React, { useEffect, useRef, useState } from "react";
import { BookMarked, Check, FolderSync, Layers, PlugZap, Send } from "lucide-react";
import { useAppStore } from "../../stores/app";
import { obsidianVaultPlaceholder } from "../../utils/platform";
import { Button } from "../common";
import { SettingsDiagnosticsCard } from "./SettingsDiagnosticsCard";
import { SettingsSyncCard } from "./SettingsSyncCard";
import "./settingsAi.css";
import "./brainPanels.css";

/** 对应 docs/CONTRACT.md §4 GET/PUT /api/integrations/obsidian */
export interface ObsidianConfig {
  vaultPath: string;
  folderName: string;
  includeElites: boolean;
}

/** 对应 docs/CONTRACT.md §4 POST /api/integrations/obsidian/sync */
export interface ObsidianSyncResult {
  writtenFiles: number;
  totalHighlights: number;
  targetDir: string;
}

/** 对应 docs/CONTRACT.md §4 GET/PUT /api/integrations/anki */
export interface AnkiConfig {
  url: string;
  deck: string;
}

/** 对应 docs/CONTRACT.md §4 POST /api/integrations/anki/test */
export interface AnkiTestResult {
  ok: boolean;
  version: number;
  deck: string;
}

/** 对应 docs/CONTRACT.md §4 POST /api/integrations/anki/sync */
export interface AnkiSyncResult {
  added: number;
  skipped: number;
  total: number;
}

export interface SettingsIntegrationsPanelProps {
  loadObsidianConfig?: () => Promise<ObsidianConfig>;
  saveObsidianConfig?: (cfg: ObsidianConfig) => Promise<ObsidianConfig | void>;
  syncObsidian?: (cfg: Partial<ObsidianConfig>) => Promise<ObsidianSyncResult>;
  loadAnkiConfig?: () => Promise<AnkiConfig>;
  saveAnkiConfig?: (cfg: AnkiConfig) => Promise<AnkiConfig | void>;
  testAnki?: (cfg: Partial<AnkiConfig>) => Promise<AnkiTestResult>;
  syncAnki?: (cfg: Partial<AnkiConfig>) => Promise<AnkiSyncResult>;
}

/**
 * 外部知识库集成面板：Obsidian Vault 直连同步 + AnkiConnect 间隔重复推送。
 * 参考 Sip SettingsObsidianPanel 与 SettingsAnkiCard。
 */
export function SettingsIntegrationsPanel({
  loadObsidianConfig,
  saveObsidianConfig,
  syncObsidian,
  loadAnkiConfig,
  saveAnkiConfig,
  testAnki,
  syncAnki,
}: SettingsIntegrationsPanelProps = {}) {
  const toast = useAppStore((s) => s.toast);

  // Obsidian 状态
  const [vaultPath, setVaultPath] = useState("");
  const [folderName, setFolderName] = useState("DedaoSip");
  const [includeElites, setIncludeElites] = useState(true);
  const [obsidianSaving, setObsidianSaving] = useState(false);
  const [obsidianSyncing, setObsidianSyncing] = useState(false);
  const [obsidianFeedback, setObsidianFeedback] = useState<string | null>(null);

  // AnkiConnect 状态
  const [ankiUrl, setAnkiUrl] = useState("http://127.0.0.1:8765");
  const [ankiDeck, setAnkiDeck] = useState("细品得到 · 知识复习");
  const [ankiTesting, setAnkiTesting] = useState(false);
  const [ankiSyncing, setAnkiSyncing] = useState(false);
  const [ankiFeedback, setAnkiFeedback] = useState<string | null>(null);

  const loadObsidianRef = useRef(loadObsidianConfig);
  const loadAnkiRef = useRef(loadAnkiConfig);
  loadObsidianRef.current = loadObsidianConfig;
  loadAnkiRef.current = loadAnkiConfig;

  useEffect(() => {
    let alive = true;
    if (loadObsidianRef.current) {
      void loadObsidianRef.current()
        .then((cfg) => {
          if (!alive || !cfg) return;
          setVaultPath(cfg.vaultPath || "");
          setFolderName(cfg.folderName || "DedaoSip");
          setIncludeElites(cfg.includeElites ?? true);
        })
        .catch(() => {});
    }
    if (loadAnkiRef.current) {
      void loadAnkiRef.current()
        .then((cfg) => {
          if (!alive || !cfg) return;
          if (cfg.url) setAnkiUrl(cfg.url);
          if (cfg.deck) setAnkiDeck(cfg.deck);
        })
        .catch(() => {});
    }
    return () => {
      alive = false;
    };
  }, []);

  const currentObsidianConfig = (): ObsidianConfig => ({
    vaultPath: vaultPath.trim(),
    folderName: folderName.trim() || "DedaoSip",
    includeElites,
  });

  const handleSaveObsidian = async () => {
    if (obsidianSaving) return;
    setObsidianSaving(true);
    try {
      const cfg = currentObsidianConfig();
      if (saveObsidianConfig) {
        await saveObsidianConfig(cfg);
      }
      toast("Obsidian 同步配置已保存", "success");
    } catch (err) {
      toast(`保存失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setObsidianSaving(false);
    }
  };

  const handleSyncObsidian = async () => {
    const cfg = currentObsidianConfig();
    if (!cfg.vaultPath) {
      toast("请先填写本地 Obsidian Vault 根目录路径", "error");
      return;
    }
    if (obsidianSyncing) return;
    setObsidianSyncing(true);
    setObsidianFeedback(null);
    try {
      if (saveObsidianConfig) await saveObsidianConfig(cfg);
      if (syncObsidian) {
        const res = await syncObsidian(cfg);
        const detail = `同步完成：写入 ${res.writtenFiles} 篇 Markdown（含 ${res.totalHighlights} 条划重点）→ ${res.targetDir}`;
        setObsidianFeedback(detail);
        toast(`已同步 ${res.writtenFiles} 篇笔记到 Obsidian`, "success");
      } else {
        setObsidianFeedback("请等待后端 Obsidian 同步接口接入后执行。");
      }
    } catch (err) {
      const msg = `同步失败：${(err as Error).message || "请求异常"}`;
      setObsidianFeedback(msg);
      toast(msg, "error");
    } finally {
      setObsidianSyncing(false);
    }
  };

  const currentAnkiConfig = (): AnkiConfig => ({
    url: ankiUrl.trim() || "http://127.0.0.1:8765",
    deck: ankiDeck.trim() || "细品得到 · 知识复习",
  });

  const handleTestAnki = async () => {
    if (ankiTesting) return;
    const cfg = currentAnkiConfig();
    setAnkiTesting(true);
    setAnkiFeedback(null);
    try {
      if (saveAnkiConfig) await saveAnkiConfig(cfg);
      if (testAnki) {
        const res = await testAnki(cfg);
        if (res.ok) {
          setAnkiFeedback(`连接成功（AnkiConnect v${res.version}，目标牌组：${res.deck || cfg.deck}）`);
          toast("AnkiConnect 连接正常", "success");
        } else {
          setAnkiFeedback("连接失败，请确认桌面端 Anki 已打开并安装 AnkiConnect 插件。");
        }
      } else {
        setAnkiFeedback("请等待后端 AnkiConnect 接口接入后测试。");
      }
    } catch (err) {
      setAnkiFeedback(`连接失败：${(err as Error).message || "请求异常"}`);
    } finally {
      setAnkiTesting(false);
    }
  };

  const handleSyncAnki = async () => {
    if (ankiSyncing) return;
    const cfg = currentAnkiConfig();
    setAnkiSyncing(true);
    setAnkiFeedback(null);
    try {
      if (saveAnkiConfig) await saveAnkiConfig(cfg);
      if (syncAnki) {
        const res = await syncAnki(cfg);
        const msg = `推送完成：共 ${res.total} 张卡片，新增 ${res.added} 张，跳过已存在 ${res.skipped} 张`;
        setAnkiFeedback(msg);
        toast(`已推送 ${res.added} 张学习卡片到 Anki`, "success");
      } else {
        setAnkiFeedback("请等待后端 AnkiConnect 推送接口接入后执行。");
      }
    } catch (err) {
      const msg = `推送失败：${(err as Error).message || "请求异常"}`;
      setAnkiFeedback(msg);
      toast(msg, "error");
    } finally {
      setAnkiSyncing(false);
    }
  };

  return (
    <div className="dd-brain-stack" data-testid="settings-integrations-panel">
      {/* 卡片 1：Obsidian Vault 直连同步 */}
      <div className="dd-ai-card" data-testid="obsidian-sync-card">
        <div className="dd-ai-card-head">
          <div className="dd-ai-card-title-row">
            <BookMarked size={14} style={{ color: "var(--accent)" }} />
            <span className="dd-ai-card-title">Obsidian Vault 直连同步</span>
            <span className="dd-ai-card-hint">
              · 将课程笔记、划重点与行动清单导出为本地双向链接 Markdown
            </span>
          </div>
        </div>

        <div className="dd-brain-grid-2">
          <label className="dd-brain-field">
            <span className="dd-brain-field-label">本地 Obsidian Vault 目录</span>
            <input
              type="text"
              className="dd-brain-input dd-brain-input--mono"
              value={vaultPath}
              onChange={(e) => setVaultPath(e.target.value)}
              placeholder={obsidianVaultPlaceholder()}
              data-testid="obsidian-vault-input"
            />
          </label>
          <label className="dd-brain-field">
            <span className="dd-brain-field-label">子目录名</span>
            <input
              type="text"
              className="dd-brain-input dd-brain-input--mono"
              value={folderName}
              onChange={(e) => setFolderName(e.target.value)}
              placeholder="DedaoSip"
              data-testid="obsidian-subfolder-input"
            />
          </label>
        </div>

        <div className="dd-brain-toggle-row">
          <div style={{ display: "flex", flexDirection: "column", gap: 2 }}>
            <span style={{ fontSize: 12.5, fontWeight: 500, color: "var(--ink)" }}>
              同步包含划重点与精华片段
            </span>
            <span style={{ fontSize: 11.5, color: "var(--muted)" }}>
              仅写入指定子目录内文件，绝不修改 Vault 中其他笔记。
            </span>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={includeElites}
            onClick={() => setIncludeElites((v) => !v)}
            className={`dd-brain-switch ${includeElites ? "is-on" : ""}`}
            data-testid="obsidian-highlights-switch"
          >
            <span className="dd-brain-switch-thumb" />
          </button>
        </div>

        <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <Button
            variant="primary"
            size="sm"
            icon={<FolderSync size={13} />}
            loading={obsidianSyncing}
            onClick={() => void handleSyncObsidian()}
            data-testid="obsidian-sync-btn"
          >
            {obsidianSyncing ? "同步中…" : "立即同步到 Obsidian"}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            icon={<Check size={13} />}
            loading={obsidianSaving}
            onClick={() => void handleSaveObsidian()}
          >
            仅保存路径
          </Button>
        </div>

        {obsidianFeedback && (
          <div className="dd-brain-status-note" data-testid="obsidian-feedback">
            {obsidianFeedback}
          </div>
        )}
      </div>

      {/* 卡片 2：AnkiConnect 间隔重复推送 */}
      <div className="dd-ai-card" data-testid="anki-sync-card">
        <div className="dd-ai-card-head">
          <div className="dd-ai-card-title-row">
            <Layers size={14} style={{ color: "var(--accent)" }} />
            <span className="dd-ai-card-title">AnkiConnect 间隔重复推送</span>
            <span className="dd-ai-card-hint">· 插件码 2055492159 · 推送划线与费曼问答卡</span>
          </div>
        </div>

        <div className="dd-brain-grid-2">
          <label className="dd-brain-field">
            <span className="dd-brain-field-label">AnkiConnect 地址（仅限本机）</span>
            <input
              type="text"
              className="dd-brain-input dd-brain-input--mono"
              value={ankiUrl}
              onChange={(e) => setAnkiUrl(e.target.value)}
              placeholder="http://127.0.0.1:8765"
              data-testid="anki-url-input"
            />
          </label>
          <label className="dd-brain-field">
            <span className="dd-brain-field-label">目标牌组名</span>
            <input
              type="text"
              className="dd-brain-input"
              value={ankiDeck}
              onChange={(e) => setAnkiDeck(e.target.value)}
              placeholder="细品得到 · 知识复习"
              data-testid="anki-deck-input"
            />
          </label>
        </div>

        <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <Button
            variant="secondary"
            size="sm"
            icon={<PlugZap size={13} />}
            loading={ankiTesting}
            onClick={() => void handleTestAnki()}
            data-testid="anki-test-btn"
          >
            测试连接
          </Button>
          <Button
            variant="primary"
            size="sm"
            icon={<Send size={13} />}
            loading={ankiSyncing}
            onClick={() => void handleSyncAnki()}
            data-testid="anki-sync-btn"
          >
            {ankiSyncing ? "推送中…" : "一键推送划线与问答卡到 Anki"}
          </Button>
        </div>

        {ankiFeedback && (
          <div className="dd-brain-status-note" data-testid="anki-feedback">
            {ankiFeedback}
          </div>
        )}
      </div>

      {/* 卡片 3：零服务器多端云同步 */}
      <SettingsSyncCard />

      {/* 卡片 4：本地体检（Doctor） */}
      <SettingsDiagnosticsCard />
    </div>
  );
}

import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  Check,
  Cloud,
  CloudOff,
  FolderSync,
  Globe,
  KeyRound,
  PlugZap,
  RefreshCw,
} from "lucide-react";
import {
  DEFAULT_SYNC_DOMAINS,
  sipApi,
  type SyncConfig,
  type SyncConfigUpdate,
  type SyncDomainKey,
  type SyncDomains,
  type SyncMode,
  type SyncRunResult,
  type SyncStatus,
  type SyncTestResult,
} from "../../api/sipApi";
import { isWindowsPlatform } from "../../utils/platform";
import { useAppStore } from "../../stores/app";
import { Button } from "../common";
import "./settingsAi.css";
import "./sync.css";

export interface SettingsSyncCardProps {
  loadConfig?: () => Promise<SyncConfig>;
  saveConfig?: (patch: SyncConfigUpdate) => Promise<SyncConfig>;
  loadStatus?: () => Promise<SyncStatus>;
  testSync?: (override?: SyncConfigUpdate) => Promise<SyncTestResult>;
  runSync?: () => Promise<SyncRunResult>;
}

const SYNC_DOMAIN_ITEMS: readonly { key: SyncDomainKey; label: string }[] = [
  { key: "highlights", label: "划线与笔记" },
  { key: "actions", label: "行动清单" },
  { key: "reviews", label: "FSRS 复习卡" },
  { key: "topics", label: "专题研究本" },
  { key: "models", label: "思维模型库" },
  { key: "ai_threads", label: "AI 对话线程" },
  { key: "memory", label: "个人记忆 MEMORY.md" },
] as const;

function formatSyncTime(unixSec?: number): string {
  if (!unixSec) return "尚未同步";
  const ms = unixSec > 1e12 ? unixSec : unixSec * 1000;
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return "尚未同步";
  const pad = (n: number) => (n < 10 ? `0${n}` : `${n}`);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function summarizeRunResult(res: SyncRunResult): string {
  let pulled = res.pulled ?? 0;
  let pushed = res.pushed ?? 0;
  let skipped = res.skipped ?? 0;
  if (res.domains && res.pulled === undefined && res.pushed === undefined) {
    for (const d of Object.values(res.domains)) {
      pulled += d.pulled || 0;
      pushed += d.pushed || 0;
      skipped += d.skipped || 0;
    }
  }
  return `拉取 ${pulled} · 推送 ${pushed} · 跳过 ${skipped}`;
}

/**
 * 「多端云同步」设置卡：
 * - 模式切换：关闭 / 本机云盘文件夹（iCloud·OneDrive·坚果云） / WebDAV
 * - WebDAV 密码脱敏管理（hasPassword + 留空保留 / clearPassword 清空）
 * - 7 个同步域按需开关
 * - 连通性测试、立即同步与上次同步状态摘要
 */
export function SettingsSyncCard({
  loadConfig,
  saveConfig,
  loadStatus,
  testSync,
  runSync,
}: SettingsSyncCardProps = {}) {
  const toast = useAppStore((s) => s.toast);

  const fns = useRef({ loadConfig, saveConfig, loadStatus, testSync, runSync });
  fns.current = { loadConfig, saveConfig, loadStatus, testSync, runSync };

  const [loaded, setLoaded] = useState(false);
  const [mode, setMode] = useState<SyncMode>("off");
  const [localFolder, setLocalFolder] = useState("");
  const [webdavUrl, setWebdavUrl] = useState("");
  const [webdavUser, setWebdavUser] = useState("");
  const [webdavPassword, setWebdavPassword] = useState("");
  const [hasPassword, setHasPassword] = useState(false);
  const [editingPassword, setEditingPassword] = useState(false);
  const [clearPassword, setClearPassword] = useState(false);
  const [domains, setDomains] = useState<SyncDomains>({ ...DEFAULT_SYNC_DOMAINS });

  const [status, setStatus] = useState<SyncStatus | null>(null);
  const [lastRunSummary, setLastRunSummary] = useState<string>("");
  const [testBanner, setTestBanner] = useState<{ ok: boolean; text: string } | null>(null);

  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [testing, setTesting] = useState(false);
  const [syncing, setSyncing] = useState(false);

  const applyConfig = (cfg: SyncConfig) => {
    const resolvedMode: SyncMode = cfg.enabled === false && cfg.mode === "off" ? "off" : cfg.mode || "off";
    setMode(resolvedMode);
    setLocalFolder(cfg.localFolder || "");
    setWebdavUrl(cfg.webdavUrl || "");
    setWebdavUser(cfg.webdavUser || "");
    setHasPassword(Boolean(cfg.hasPassword));
    setWebdavPassword("");
    setEditingPassword(false);
    setClearPassword(false);
    setDomains({ ...DEFAULT_SYNC_DOMAINS, ...(cfg.domains ?? {}) });
  };

  const refreshStatus = useCallback(async () => {
    try {
      const st = await (fns.current.loadStatus ?? sipApi.getSyncStatus)();
      setStatus(st);
      return st;
    } catch {
      return null;
    }
  }, []);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const cfg = await (fns.current.loadConfig ?? sipApi.getSyncConfig)();
        if (alive) applyConfig(cfg);
      } catch (e) {
        if (alive) toast((e as Error).message || "读取云同步配置失败", "error");
      } finally {
        if (alive) setLoaded(true);
      }
      if (alive) void refreshStatus();
    })();
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const buildPatch = (): SyncConfigUpdate => {
    const patch: SyncConfigUpdate = {
      enabled: mode !== "off",
      mode,
      localFolder: localFolder.trim(),
      webdavUrl: webdavUrl.trim(),
      webdavUser: webdavUser.trim(),
      domains: { ...domains },
    };
    if (clearPassword) {
      patch.clearPassword = true;
    } else if (editingPassword && webdavPassword) {
      patch.webdavPassword = webdavPassword;
    }
    return patch;
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      const next = await (fns.current.saveConfig ?? sipApi.saveSyncConfig)(buildPatch());
      applyConfig(next);
      setSaved(true);
      toast("云同步配置已保存", "success");
      void refreshStatus();
    } catch (e) {
      toast((e as Error).message || "保存云同步配置失败", "error");
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async () => {
    setTesting(true);
    setTestBanner(null);
    try {
      const res = await (fns.current.testSync ?? sipApi.testSync)(buildPatch());
      const ok = Boolean(res?.ok);
      const latency = res?.latencyMs ? `（${res.latencyMs}ms）` : "";
      const text = (res?.message || (ok ? "连通性测试通过" : "连通性测试失败")) + latency;
      setTestBanner({ ok, text });
      toast(text, ok ? "success" : "error");
    } catch (e) {
      const msg = (e as Error).message || "连通性测试失败";
      setTestBanner({ ok: false, text: msg });
      toast(msg, "error");
    } finally {
      setTesting(false);
    }
  };

  const handleRunSync = async () => {
    setSyncing(true);
    try {
      const res = await (fns.current.runSync ?? sipApi.runSync)();
      const summary = summarizeRunResult(res);
      setLastRunSummary(summary);
      toast(`同步完成：${summary}`, "success");
      void refreshStatus();
    } catch (e) {
      toast((e as Error).message || "执行同步失败", "error");
      void refreshStatus();
    } finally {
      setSyncing(false);
    }
  };

  const toggleDomain = (key: SyncDomainKey) => {
    setDomains((prev) => ({ ...prev, [key]: !prev[key] }));
    setSaved(false);
  };

  const folderPlaceholder = isWindowsPlatform()
    ? "C:\\Users\\you\\OneDrive\\DedaoSip"
    : "~/Library/Mobile Documents/com~apple~CloudDocs/DedaoSip";

  return (
    <div className="dd-ai-card" data-testid="settings-sync-card">
      <div className="dd-ai-card-head">
        <div className="dd-ai-card-title-row">
          <Cloud size={14} style={{ color: "var(--accent)" }} />
          <span className="dd-ai-card-title">多端云同步</span>
          <span className="dd-ai-card-hint">
            · 零服务器设计，经本机云盘文件夹或 WebDAV 双向增量合并学习数据
          </span>
        </div>
      </div>

      <div className="dd-sync-modes" role="radiogroup" aria-label="同步模式">
        <button
          type="button"
          role="radio"
          aria-checked={mode === "off"}
          className={`dd-sync-mode-btn ${mode === "off" ? "is-active" : ""}`}
          onClick={() => {
            setMode("off");
            setSaved(false);
            setTestBanner(null);
          }}
          data-testid="sync-mode-off"
        >
          <span className="dd-sync-mode-title">
            <CloudOff size={13} /> 关闭
          </span>
          <span className="dd-sync-mode-hint">仅存储在当前设备本地数据库</span>
        </button>

        <button
          type="button"
          role="radio"
          aria-checked={mode === "local_folder"}
          className={`dd-sync-mode-btn ${mode === "local_folder" ? "is-active" : ""}`}
          onClick={() => {
            setMode("local_folder");
            setSaved(false);
            setTestBanner(null);
          }}
          data-testid="sync-mode-local_folder"
        >
          <span className="dd-sync-mode-title">
            <FolderSync size={13} /> 本机云盘文件夹
          </span>
          <span className="dd-sync-mode-hint">iCloud Drive · OneDrive · 坚果云 · Dropbox</span>
        </button>

        <button
          type="button"
          role="radio"
          aria-checked={mode === "webdav"}
          className={`dd-sync-mode-btn ${mode === "webdav" ? "is-active" : ""}`}
          onClick={() => {
            setMode("webdav");
            setSaved(false);
            setTestBanner(null);
          }}
          data-testid="sync-mode-webdav"
        >
          <span className="dd-sync-mode-title">
            <Globe size={13} /> WebDAV
          </span>
          <span className="dd-sync-mode-hint">坚果云 / Nextcloud / 群晖（RFC 4918）</span>
        </button>
      </div>

      {mode === "local_folder" && (
        <div className="dd-sync-form" data-testid="sync-local-form">
          <div className="dd-sync-field">
            <label className="dd-sync-label" htmlFor="dd-sync-local-folder">
              <span>云盘同步根目录</span>
              <span className="dd-sync-subhint">将在其下读写 _dedaosip/sync/</span>
            </label>
            <input
              id="dd-sync-local-folder"
              className="sip-input"
              value={localFolder}
              placeholder={folderPlaceholder}
              data-testid="sync-local-folder-input"
              onChange={(e) => {
                setLocalFolder(e.target.value);
                setSaved(false);
              }}
            />
          </div>
        </div>
      )}

      {mode === "webdav" && (
        <div className="dd-sync-form" data-testid="sync-webdav-form">
          <div className="dd-sync-field">
            <label className="dd-sync-label" htmlFor="dd-sync-webdav-url">
              <span>WebDAV 服务地址</span>
              <span className="dd-sync-subhint">建议使用 HTTPS 专用目录</span>
            </label>
            <input
              id="dd-sync-webdav-url"
              className="sip-input"
              value={webdavUrl}
              placeholder="https://dav.jianguoyun.com/dav/DedaoSip/"
              data-testid="sync-webdav-url-input"
              onChange={(e) => {
                setWebdavUrl(e.target.value);
                setSaved(false);
              }}
            />
          </div>

          <div className="dd-sync-grid">
            <div className="dd-sync-field">
              <label className="dd-sync-label" htmlFor="dd-sync-webdav-user">
                用户名
              </label>
              <input
                id="dd-sync-webdav-user"
                className="sip-input"
                autoComplete="username"
                value={webdavUser}
                placeholder="you@example.com"
                data-testid="sync-webdav-user-input"
                onChange={(e) => {
                  setWebdavUser(e.target.value);
                  setSaved(false);
                }}
              />
            </div>

            <div className="dd-sync-field">
              <div className="dd-sync-label">
                <span>应用专用密码（脱敏保存）</span>
              </div>
              {hasPassword && !editingPassword && !clearPassword ? (
                <div className="dd-sync-secret" data-testid="sync-password-masked">
                  <span className="dd-sync-secret-left">
                    <KeyRound size={12} />
                    已保存密码 · ••••••••
                  </span>
                  <span className="dd-sync-link-row">
                    <button
                      type="button"
                      className="dd-sync-link"
                      onClick={() => {
                        setEditingPassword(true);
                        setClearPassword(false);
                      }}
                    >
                      更换
                    </button>
                    <button
                      type="button"
                      className="dd-sync-link dd-sync-link--danger"
                      onClick={() => {
                        setClearPassword(true);
                        setHasPassword(false);
                        setWebdavPassword("");
                        setSaved(false);
                      }}
                    >
                      清除
                    </button>
                  </span>
                </div>
              ) : (
                <input
                  className="sip-input"
                  type="password"
                  autoComplete="new-password"
                  value={webdavPassword}
                  placeholder={clearPassword ? "已标记清空，输入新密码可取消清空" : "留空则保留原密码"}
                  data-testid="sync-webdav-password-input"
                  onChange={(e) => {
                    setWebdavPassword(e.target.value);
                    setEditingPassword(true);
                    setClearPassword(false);
                    setSaved(false);
                  }}
                />
              )}
            </div>
          </div>
        </div>
      )}

      {mode !== "off" && (
        <div className="dd-sync-field">
          <div className="dd-sync-label">
            <span>同步数据域</span>
            <span className="dd-sync-subhint">按更新时间与删除墓碑自动双向合并</span>
          </div>
          <div className="dd-sync-domains">
            {SYNC_DOMAIN_ITEMS.map((item) => (
              <label key={item.key} className="dd-sync-domain-item">
                <input
                  type="checkbox"
                  checked={Boolean(domains[item.key])}
                  onChange={() => toggleDomain(item.key)}
                  data-testid={`sync-domain-${item.key}`}
                />
                <span>{item.label}</span>
              </label>
            ))}
          </div>
        </div>
      )}

      {testBanner && (
        <div
          className={`dd-sync-banner ${testBanner.ok ? "" : "is-error"}`}
          role="status"
          data-testid="sync-test-result"
        >
          {testBanner.text}
        </div>
      )}

      <div className="dd-sync-footer">
        <div className="dd-sync-status" data-testid="sync-status-summary">
          <span>
            上次同步：{formatSyncTime(status?.lastSyncAt)}
            {status?.running ? " · 正在同步…" : ""}
          </span>
          {lastRunSummary ? (
            <span className="dd-sync-status-muted">最近结果：{lastRunSummary}</span>
          ) : status?.lastStatus && status.lastStatus !== "idle" ? (
            <span className="dd-sync-status-muted">状态：{status.lastStatus === "ok" ? "正常" : status.lastStatus}</span>
          ) : null}
          {status?.lastError ? <span className="dd-sync-status-err">{status.lastError}</span> : null}
        </div>

        <div className="dd-sync-actions">
          {mode !== "off" && (
            <>
              <Button
                size="sm"
                variant="secondary"
                loading={testing}
                disabled={!loaded}
                icon={<PlugZap size={12} />}
                onClick={() => void handleTest()}
                data-testid="sync-test-btn"
              >
                测试连通性
              </Button>
              <Button
                size="sm"
                variant="secondary"
                loading={syncing || Boolean(status?.running)}
                disabled={!loaded}
                icon={<RefreshCw size={12} />}
                onClick={() => void handleRunSync()}
                data-testid="sync-run-btn"
              >
                立即同步
              </Button>
            </>
          )}
          <Button
            size="sm"
            variant="primary"
            loading={saving}
            disabled={!loaded}
            icon={saved ? <Check size={12} /> : undefined}
            onClick={() => void handleSave()}
            data-testid="sync-save-btn"
          >
            {saved ? "已保存" : "保存配置"}
          </Button>
        </div>
      </div>
    </div>
  );
}

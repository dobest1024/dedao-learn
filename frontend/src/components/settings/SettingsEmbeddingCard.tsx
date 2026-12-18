import React, { useCallback, useEffect, useRef, useState } from "react";
import { Check, Database, KeyRound, Play, Square } from "lucide-react";
import {
  learnApi,
  type EmbeddingConfig,
  type EmbeddingConfigUpdate,
  type EmbeddingProviderId,
  type EmbeddingProviderInfo,
  type EmbeddingStatus,
} from "../../api/learnApi";
import { useAppStore } from "../../stores/app";
import { Button } from "../common";
import "./settingsAi.css";
import "./embedding.css";

export interface SettingsEmbeddingCardProps {
  loadConfig?: () => Promise<EmbeddingConfig>;
  saveConfig?: (patch: EmbeddingConfigUpdate) => Promise<EmbeddingConfig>;
  loadStatus?: () => Promise<EmbeddingStatus>;
  startIndex?: () => Promise<EmbeddingStatus>;
  stopIndex?: () => Promise<EmbeddingStatus | { stopped: boolean }>;
  /** 索引运行中轮询间隔（毫秒），默认 2000 */
  pollMs?: number;
}

export interface EmbeddingProviderPreset {
  id: EmbeddingProviderId;
  name: string;
  hint: string;
  defaultBaseUrl: string;
  defaultModel: string;
  needsKey: boolean;
  models: string[];
}

export const EMBEDDING_PROVIDERS: EmbeddingProviderPreset[] = [
  {
    id: "ollama",
    name: "Ollama 本地",
    hint: "零成本、数据不出本机",
    defaultBaseUrl: "http://127.0.0.1:11434/v1",
    defaultModel: "nomic-embed-text",
    needsKey: false,
    models: ["nomic-embed-text", "bge-m3", "mxbai-embed-large"],
  },
  {
    id: "siliconflow",
    name: "硅基流动",
    hint: "国内直连，中文效果好",
    defaultBaseUrl: "https://api.siliconflow.cn/v1",
    defaultModel: "BAAI/bge-m3",
    needsKey: true,
    models: ["BAAI/bge-m3", "BAAI/bge-large-zh-v1.5", "netease-youdao/bce-embedding-base_v1"],
  },
  {
    id: "openai",
    name: "OpenAI",
    hint: "多语种稳定",
    defaultBaseUrl: "https://api.openai.com/v1",
    defaultModel: "text-embedding-3-small",
    needsKey: true,
    models: ["text-embedding-3-small", "text-embedding-3-large"],
  },
  {
    id: "custom",
    name: "自定义",
    hint: "任意 OpenAI 兼容 /embeddings",
    defaultBaseUrl: "",
    defaultModel: "",
    needsKey: true,
    models: ["nomic-embed-text", "bge-m3", "text-embedding-3-small"],
  },
];

function presetOf(id: string, server?: EmbeddingProviderInfo[]): EmbeddingProviderPreset {
  const base = EMBEDDING_PROVIDERS.find((p) => p.id === id) ?? EMBEDDING_PROVIDERS[0];
  const s = server?.find((p) => p.id === base.id);
  if (!s) return base;
  return {
    ...base,
    name: s.name || base.name,
    defaultBaseUrl: s.defaultBaseUrl ?? base.defaultBaseUrl,
    defaultModel: s.defaultModel || base.defaultModel,
    needsKey: typeof s.needsKey === "boolean" ? s.needsKey : base.needsKey,
    models: s.suggestedModels?.length ? s.suggestedModels : base.models,
  };
}

/**
 * 「混合语义向量检索（Hybrid Embedding）」配置卡：启用开关 + 服务商 + 模型 + BaseURL + 只写 Key + 实时索引状态条。
 */
export function SettingsEmbeddingCard({
  loadConfig,
  saveConfig,
  loadStatus,
  startIndex,
  stopIndex,
  pollMs = 2000,
}: SettingsEmbeddingCardProps = {}) {
  const toast = useAppStore((s) => s.toast);

  // 用 ref 持有注入函数，避免父组件内联回调导致 effect 反复执行覆盖未保存输入
  const fns = useRef({ loadConfig, saveConfig, loadStatus, startIndex, stopIndex });
  fns.current = { loadConfig, saveConfig, loadStatus, startIndex, stopIndex };

  const [loaded, setLoaded] = useState(false);
  const [enabled, setEnabled] = useState(false);
  const [providerId, setProviderId] = useState<string>("ollama");
  const [model, setModel] = useState("");
  const [baseUrl, setBaseUrl] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [hasKey, setHasKey] = useState(false);
  const [editingKey, setEditingKey] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);

  const [status, setStatus] = useState<EmbeddingStatus | null>(null);
  const [toggling, setToggling] = useState(false);

  const [serverProviders, setServerProviders] = useState<EmbeddingProviderInfo[] | undefined>(undefined);

  const applyConfig = (cfg: EmbeddingConfig) => {
    if (cfg.providers?.length) setServerProviders(cfg.providers);
    setEnabled(Boolean(cfg.enabled));
    setProviderId(cfg.providerId || "ollama");
    setModel(cfg.model || "");
    setBaseUrl(cfg.baseUrl || "");
    setHasKey(Boolean(cfg.hasKey));
    setApiKey("");
    setEditingKey(false);
  };

  const refreshStatus = useCallback(async () => {
    try {
      const s = await (fns.current.loadStatus ?? learnApi.embeddingStatus)();
      setStatus(s);
      return s;
    } catch {
      return null;
    }
  }, []);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const cfg = await (fns.current.loadConfig ?? learnApi.embeddingConfig)();
        if (alive) applyConfig(cfg);
      } catch (e) {
        if (alive) toast((e as Error).message || "读取向量检索配置失败", "error");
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

  // 索引运行中轮询进度
  const running = Boolean(status?.running);
  useEffect(() => {
    if (!running) return;
    const t = window.setInterval(() => void refreshStatus(), pollMs);
    return () => window.clearInterval(t);
  }, [running, pollMs, refreshStatus]);

  const preset = presetOf(providerId, serverProviders);

  const pickProvider = (id: string) => {
    const next = presetOf(id, serverProviders);
    setProviderId(id);
    setModel(next.defaultModel);
    setBaseUrl(next.defaultBaseUrl);
    setSaved(false);
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      const patch: EmbeddingConfigUpdate = {
        enabled,
        providerId,
        model: model.trim() || preset.defaultModel,
        baseUrl: baseUrl.trim(),
      };
      if (editingKey && apiKey.trim()) patch.apiKey = apiKey.trim();
      const cfg = await (fns.current.saveConfig ?? learnApi.saveEmbeddingConfig)(patch);
      applyConfig(cfg);
      setSaved(true);
      toast("语义向量检索配置已保存", "success");
      void refreshStatus();
    } catch (e) {
      toast((e as Error).message || "保存失败", "error");
    } finally {
      setSaving(false);
    }
  };

  const handleToggleIndex = async () => {
    setToggling(true);
    try {
      const s = running
        ? await (fns.current.stopIndex ?? learnApi.stopEmbeddingIndex)()
        : await (fns.current.startIndex ?? learnApi.startEmbeddingIndex)();
      if (s && typeof (s as EmbeddingStatus).indexedCount === "number") setStatus(s as EmbeddingStatus);
      else await refreshStatus();
      if (!running) toast("已开始增量建索引，可继续正常使用", "info");
    } catch (e) {
      toast((e as Error).message || "操作失败", "error");
    } finally {
      setToggling(false);
    }
  };

  const indexed = status?.indexedCount ?? 0;
  const total = status?.totalDocs ?? 0;
  const pct = total > 0 ? Math.min(100, Math.round((indexed / total) * 100)) : 0;

  return (
    <div className="dd-ai-card" data-testid="settings-embedding-card">
      <div className="dd-ai-card-head">
        <div className="dd-ai-card-title-row">
          <Database size={14} style={{ color: "var(--accent)" }} />
          <span className="dd-ai-card-title">语义向量检索</span>
          <span className="dd-ai-card-hint">· 可选，与全文检索 RRF 融合，按意思而非字面找到相关讲稿</span>
        </div>
        <label className="dd-emb-switch">
          <input
            type="checkbox"
            checked={enabled}
            disabled={!loaded}
            data-testid="embedding-enabled"
            onChange={(e) => {
              setEnabled(e.target.checked);
              setSaved(false);
            }}
          />
          <span className="dd-emb-switch-track" aria-hidden />
          <span>{enabled ? "已启用" : "未启用"}</span>
        </label>
      </div>

      <div className={`dd-emb-body ${enabled ? "" : "is-dim"}`}>
        <div className="dd-ai-field">
          <div className="dd-ai-field-head">Embedding 服务商</div>
          <div className="dd-emb-providers" role="radiogroup">
            {EMBEDDING_PROVIDERS.map((p) => (
              <button
                key={p.id}
                type="button"
                role="radio"
                aria-checked={providerId === p.id}
                className={`dd-emb-provider ${providerId === p.id ? "is-active" : ""}`}
                onClick={() => pickProvider(p.id)}
                data-testid={`embedding-provider-${p.id}`}
              >
                <span className="dd-emb-provider-name">{p.name}</span>
                <span className="dd-emb-provider-hint">{p.hint}</span>
              </button>
            ))}
          </div>
        </div>

        <div className="dd-emb-grid">
          <div className="dd-ai-field">
            <div className="dd-ai-field-head">模型名</div>
            <input
              className="dd-emb-input"
              value={model}
              placeholder={preset.defaultModel || "embedding 模型名"}
              data-testid="embedding-model"
              onChange={(e) => {
                setModel(e.target.value);
                setSaved(false);
              }}
            />
            <div className="dd-emb-chips">
              {preset.models.map((m) => (
                <button
                  key={m}
                  type="button"
                  className={`dd-emb-chip ${model === m ? "is-active" : ""}`}
                  onClick={() => {
                    setModel(m);
                    setSaved(false);
                  }}
                >
                  {m}
                </button>
              ))}
            </div>
          </div>

          <div className="dd-ai-field">
            <div className="dd-ai-field-head">Base URL</div>
            <input
              className="dd-emb-input"
              value={baseUrl}
              placeholder={preset.defaultBaseUrl || "https://your-host/v1"}
              data-testid="embedding-base-url"
              onChange={(e) => {
                setBaseUrl(e.target.value);
                setSaved(false);
              }}
            />
          </div>

          {preset.needsKey && (
            <div className="dd-ai-field">
              <div className="dd-ai-field-head">
                <span>API Key（只写不读）</span>
                {hasKey && !editingKey && (
                  <button type="button" className="dd-emb-link" onClick={() => setEditingKey(true)}>
                    更换
                  </button>
                )}
              </div>
              {hasKey && !editingKey ? (
                <div className="dd-emb-secret">
                  <KeyRound size={12} />
                  已保存密钥 · ••••••••
                </div>
              ) : (
                <input
                  className="dd-emb-input"
                  type="password"
                  autoComplete="off"
                  value={apiKey}
                  placeholder="sk-…（保存后不会再显示）"
                  data-testid="embedding-api-key"
                  onChange={(e) => {
                    setApiKey(e.target.value);
                    setEditingKey(true);
                    setSaved(false);
                  }}
                />
              )}
            </div>
          )}
        </div>
      </div>

      <div className="dd-emb-footer">
        <div className="dd-emb-status" data-testid="embedding-status">
          <div className="dd-emb-status-text">
            {status ? (
              <>
                已向量化 <b>{indexed}</b>/{total} 篇内容
                {status.model ? <span className="dd-emb-muted"> · {status.model}</span> : null}
                {running ? <span className="dd-emb-muted"> · 建索引中…</span> : null}
              </>
            ) : (
              <span className="dd-emb-muted">索引状态未知</span>
            )}
          </div>
          <div className="dd-emb-bar" aria-hidden>
            <div className="dd-emb-bar-fill" style={{ width: `${pct}%` }} />
          </div>
          {status?.lastError ? <div className="dd-emb-error">{status.lastError}</div> : null}
        </div>
        <div className="dd-emb-actions">
          <Button
            size="sm"
            variant="secondary"
            loading={toggling}
            disabled={!status?.enabled && !running}
            icon={running ? <Square size={11} /> : <Play size={11} />}
            onClick={() => void handleToggleIndex()}
            data-testid="embedding-index-toggle"
            title={!status?.enabled && !running ? "请先启用并保存配置" : undefined}
          >
            {running ? "停止" : "一键增量建索引"}
          </Button>
          <Button
            size="sm"
            variant="primary"
            loading={saving}
            disabled={!loaded}
            icon={saved ? <Check size={12} /> : undefined}
            onClick={() => void handleSave()}
            data-testid="embedding-save"
          >
            {saved ? "已保存" : "保存配置"}
          </Button>
        </div>
      </div>
    </div>
  );
}

import { Check, Image as ImageIcon, KeyRound, ShieldCheck } from "lucide-react";
import React, { useEffect, useMemo, useState } from "react";
import { api } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { Button } from "../common";
import {
  IMAGE_ASPECT_RATIOS,
  IMAGE_PROVIDERS,
  normalizeImageAspectRatio,
  type AiImageConfig,
  type AiImageConfigUpdate,
  type ImageAspectRatio,
  type ImageProviderId,
} from "../companion/mediaGenTypes";
import "../companion/mediaGen.css";

export interface SettingsImageGenCardProps {
  /** 可选自定义加载器（Phase 2 接入 api.aiImageConfig，单测亦可注入） */
  loadConfig?: () => Promise<AiImageConfig>;
  /** 可选自定义保存器（Phase 2 接入 api.saveAiImageConfig，单测亦可注入） */
  saveConfig?: (patch: AiImageConfigUpdate) => Promise<AiImageConfig>;
}

const DEFAULT_IMAGE_CONFIG: AiImageConfig = {
  provider: "auto",
  model: "",
  aspectRatio: "1:1",
  customBaseUrl: "",
  hasCustomKey: false,
  hasSeedreamKey: false,
  readyProviders: {},
};

async function fallbackLoadImageConfig(): Promise<AiImageConfig> {
  return api.aiImageConfig();
}

async function fallbackSaveImageConfig(patch: AiImageConfigUpdate): Promise<AiImageConfig> {
  return api.saveAiImageConfig(patch);
}

export function SettingsImageGenCard({
  loadConfig,
  saveConfig,
}: SettingsImageGenCardProps = {}) {
  const toast = useAppStore((s) => s.toast);

  const [provider, setProvider] = useState<ImageProviderId>("auto");
  const [model, setModel] = useState("");
  const [aspectRatio, setAspectRatio] = useState<ImageAspectRatio>("1:1");
  const [customBaseUrl, setCustomBaseUrl] = useState("");
  const [customApiKey, setCustomApiKey] = useState("");
  const [hasCustomKey, setHasCustomKey] = useState(false);
  const [editingCustomKey, setEditingCustomKey] = useState(false);
  const [readyProviders, setReadyProviders] = useState<Record<string, boolean>>({});

  const [saving, setSaving] = useState(false);
  const [savedDone, setSavedDone] = useState(false);

  const applyConfig = (cfg: Partial<AiImageConfig> | null | undefined) => {
    if (!cfg) return;
    const validProvider = IMAGE_PROVIDERS.some((p) => p.id === cfg.provider)
      ? (cfg.provider as ImageProviderId)
      : "auto";
    setProvider(validProvider);
    setModel(typeof cfg.model === "string" ? cfg.model : "");
    setAspectRatio(normalizeImageAspectRatio(cfg.aspectRatio));
    setCustomBaseUrl(typeof cfg.customBaseUrl === "string" ? cfg.customBaseUrl : "");
    setHasCustomKey(Boolean(cfg.hasCustomKey));
    const map: Record<string, boolean> = { ...(cfg.readyProviders ?? {}) };
    if (Array.isArray(cfg.providers)) {
      for (const p of cfg.providers) {
        if (p && p.id) map[p.id] = Boolean(p.ready);
      }
    }
    setReadyProviders(map);
  };

  useEffect(() => {
    let alive = true;
    const loader = loadConfig ?? fallbackLoadImageConfig;
    void loader()
      .then((cfg) => {
        if (alive) applyConfig(cfg);
      })
      .catch(() => {
        if (alive) applyConfig(DEFAULT_IMAGE_CONFIG);
      });
    return () => {
      alive = false;
    };
  }, [loadConfig]);

  const activeMeta = useMemo(
    () => IMAGE_PROVIDERS.find((p) => p.id === provider) ?? IMAGE_PROVIDERS[0],
    [provider],
  );

  const handleSave = async (clearCustomKey = false) => {
    if (saving) return;
    setSaving(true);
    try {
      const saver = saveConfig ?? fallbackSaveImageConfig;
      const patch: AiImageConfigUpdate = {
        provider,
        model: model.trim(),
        aspectRatio,
        customBaseUrl: customBaseUrl.trim(),
        ...(provider === "custom" && customApiKey.trim()
          ? { customApiKey: customApiKey.trim() }
          : {}),
        ...(clearCustomKey ? { clearCustomKey: true, clearKey: true } : {}),
      };
      const saved = await saver(patch);
      applyConfig(saved);
      setCustomApiKey("");
      setEditingCustomKey(false);
      setSavedDone(true);
      window.setTimeout(() => setSavedDone(false), 2200);
      toast(clearCustomKey ? "已清除自定义生图密钥" : "对话生图与视觉图解配置已保存", "success");
    } catch (e) {
      toast(`保存生图配置失败：${(e as Error).message || "请求异常"}`, "error");
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="dd-ai-card" data-testid="settings-image-gen-card">
      <div className="dd-ai-card-head">
        <div className="dd-ai-card-title-row">
          <ImageIcon size={14} style={{ color: "var(--accent)" }} />
          <span className="dd-ai-card-title">对话生图与视觉图解</span>
          <span className="dd-ai-card-hint">
            · 在课程、听书和电子书问答中直接生成概念图与配图
          </span>
        </div>
      </div>

      {/* 服务商胶囊墙 */}
      <div className="dd-ai-provider-wall" data-testid="image-gen-provider-wall">
        {IMAGE_PROVIDERS.map((eng) => {
          const active = provider === eng.id;
          const isReady = Boolean(readyProviders[eng.id]);
          return (
            <button
              key={eng.id}
              type="button"
              data-testid={`image-provider-${eng.id}`}
              className={`dd-ai-provider-chip ${active ? "is-active" : ""}`}
              onClick={() => setProvider(eng.id)}
            >
              <span>{eng.label}</span>
              {isReady && eng.id !== "auto" ? (
                <span className="dd-ai-provider-check" title="已就绪">
                  <Check size={12} />
                </span>
              ) : null}
            </button>
          );
        })}
      </div>

      {/* 内部配置纸卡 */}
      <div className="dd-ai-editor">
        <div className="dd-mg-sublabel" data-testid="image-provider-desc">
          {activeMeta.desc}
        </div>

        {/* 自定义生图 API 专属配置 */}
        {provider === "custom" ? (
          <div className="dd-mg-section">
            <label className="dd-ai-field">
              <span className="dd-ai-field-head">
                <span>生图接口地址 (Base URL，自动拼接 /images/generations)</span>
              </span>
              <input
                type="text"
                data-testid="image-custom-baseurl-input"
                value={customBaseUrl}
                onChange={(e) => setCustomBaseUrl(e.target.value)}
                placeholder="https://example.com/jimeng-api/v1"
                className="sip-input"
                style={{ height: 32, fontFamily: "var(--font-mono)" }}
              />
            </label>

            <div className="dd-ai-field">
              <div className="dd-ai-field-head">
                <span>生图 API Key（仅在修改时填写，前端永不读取明文）</span>
                {hasCustomKey ? (
                  <div style={{ display: "inline-flex", gap: 8 }}>
                    <button
                      type="button"
                      style={{ fontSize: 11.5, color: "var(--accent)", cursor: "pointer" }}
                      onClick={() => {
                        setEditingCustomKey((v) => !v);
                        setCustomApiKey("");
                      }}
                    >
                      {editingCustomKey ? "取消修改" : "替换密钥"}
                    </button>
                    <button
                      type="button"
                      style={{ fontSize: 11.5, color: "var(--muted)", cursor: "pointer" }}
                      onClick={() => void handleSave(true)}
                    >
                      清除已存密钥
                    </button>
                  </div>
                ) : null}
              </div>

              {hasCustomKey && !editingCustomKey ? (
                <div className="dd-ai-secret-readonly" data-testid="image-custom-key-saved">
                  <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                    <KeyRound size={12.5} style={{ color: "var(--accent)" }} />
                    <span style={{ fontFamily: "var(--font-mono)" }}>••••••••••••••••••••</span>
                    <span>（仅在修改时填写）</span>
                  </span>
                  <Button size="sm" variant="ghost" onClick={() => setEditingCustomKey(true)}>
                    修改
                  </Button>
                </div>
              ) : (
                <input
                  type="password"
                  data-testid="image-custom-apikey-input"
                  value={customApiKey}
                  onChange={(e) => setCustomApiKey(e.target.value)}
                  placeholder="jm_... 或 sk-..."
                  autoComplete="new-password"
                  spellCheck={false}
                  className="sip-input"
                  style={{ height: 32, fontFamily: "var(--font-mono)" }}
                />
              )}
            </div>
          </div>
        ) : null}

        {/* 生图模型 ID */}
        <label className="dd-ai-field">
          <span className="dd-ai-field-head">
            <span>生图模型 ID（留空使用该服务商推荐默认模型）</span>
          </span>
          <input
            type="text"
            data-testid="image-model-input"
            value={model}
            onChange={(e) => setModel(e.target.value)}
            placeholder={activeMeta.modelPlaceholder}
            className="sip-input"
            style={{ height: 32, fontFamily: "var(--font-mono)" }}
          />
        </label>

        {/* 默认比例 + 保存按钮 */}
        <div className="dd-mg-row-between" style={{ paddingTop: 2 }}>
          <div className="dd-mg-row">
            <span className="dd-mg-sublabel" style={{ fontWeight: 500 }}>
              默认比例
            </span>
            {IMAGE_ASPECT_RATIOS.map((r) => {
              const active = aspectRatio === r;
              return (
                <button
                  key={r}
                  type="button"
                  data-testid={`image-ratio-${r}`}
                  className={`dd-mg-chip dd-mg-chip--sm dd-mg-chip--solid ${active ? "is-active" : ""}`}
                  onClick={() => setAspectRatio(r)}
                >
                  {r}
                </button>
              );
            })}
          </div>

          <div className="dd-mg-row" style={{ gap: 10 }}>
            <span
              style={{
                fontSize: 11,
                color: "var(--muted)",
                display: "inline-flex",
                alignItems: "center",
                gap: 4,
              }}
            >
              <ShieldCheck size={12} style={{ color: "var(--accent-dot)" }} />
              无密钥自动降级为 SVG 概念图解
            </span>
            <Button
              size="sm"
              variant="primary"
              data-testid="image-config-save-btn"
              loading={saving}
              icon={<Check size={12.5} />}
              onClick={() => void handleSave(false)}
            >
              {savedDone ? "已保存" : "保存生图配置"}
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
}

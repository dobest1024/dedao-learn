import {
  Check,
  ChevronsUpDown,
  Cpu,
  RefreshCw,
  Search,
  Settings as SettingsIcon,
  Terminal,
  X,
} from "lucide-react";
import React, { useEffect, useMemo, useState } from "react";
import {
  resolveScenarioEngine,
  splitModelId,
  useAiStore,
} from "../../stores/ai";
import { useAppStore } from "../../stores/app";
import { Popover } from "../common";

export interface ChatModelPickerOption {
  id: string;
  providerId: string;
  model: string;
  label: string;
  subLabel: string;
  isAgent: boolean;
  ready: boolean;
}

export interface ChatModelPickerProps {
  /** 默认绑定 chat 场景并同步全局；若传 customValue/onSelect 则可作为独立模型选择器（如卡片重提炼） */
  scenario?: "chat" | "cards" | "guide";
  customSelection?: { providerId: string; model: string } | null;
  onSelectCustom?: (providerId: string, model: string, displayLabel: string) => void;
  compact?: boolean;
  testId?: string;
}

export function ChatModelPicker({
  scenario = "chat",
  customSelection,
  onSelectCustom,
  compact = false,
  testId = "chat-model-picker-btn",
}: ChatModelPickerProps) {
  const navigate = useAppStore((s) => s.navigate);
  const toast = useAppStore((s) => s.toast);

  const agents = useAiStore((s) => s.agents);
  const providers = useAiStore((s) => s.providers);
  const defaultProvider = useAiStore((s) => s.defaultProvider);
  const defaultModel = useAiStore((s) => s.defaultModel);
  const scenarios = useAiStore((s) => s.scenarios);
  const chatOverride = useAiStore((s) => s.chatOverride);
  const scanningAgents = useAiStore((s) => s.scanningAgents);
  const ensureLoaded = useAiStore((s) => s.ensureLoaded);
  const scanAgents = useAiStore((s) => s.scanAgents);
  const switchChatModel = useAiStore((s) => s.switchChatModel);

  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");

  useEffect(() => {
    void ensureLoaded();
  }, [ensureLoaded]);

  const activeEngine = useMemo(() => {
    if (customSelection?.providerId) {
      return resolveScenarioEngine("chat", {
        agents,
        providers,
        defaultProvider,
        defaultModel,
        scenarios,
        chatOverride: customSelection,
      });
    }
    return resolveScenarioEngine(scenario, {
      agents,
      providers,
      defaultProvider,
      defaultModel,
      scenarios,
      chatOverride: scenario === "chat" ? chatOverride : null,
    });
  }, [
    customSelection,
    scenario,
    agents,
    providers,
    defaultProvider,
    defaultModel,
    scenarios,
    chatOverride,
  ]);

  const { agentOptions, providerOptions } = useMemo(() => {
    const agOpts: ChatModelPickerOption[] = [];
    for (const ag of agents) {
      const ready = ag.loginStatus !== "needsLogin";
      agOpts.push({
        id: `${ag.id}::`,
        providerId: ag.id,
        model: "",
        label: `${ag.name}（默认${ag.defaultModel ? ` · ${splitModelId(ag.defaultModel).shortName}` : ""}）`,
        subLabel:
          ag.loginStatus === "needsLogin"
            ? "本机 Agent · 需先登录"
            : "本机 Agent · 免 Key",
        isAgent: true,
        ready,
      });
      for (const tier of ag.models || []) {
        if (!tier.id || tier.id === "default") continue;
        agOpts.push({
          id: `${ag.id}::${tier.id}`,
          providerId: ag.id,
          model: tier.id,
          label: `${ag.name} · ${splitModelId(tier.id).shortName}`,
          subLabel: tier.name && tier.name !== tier.id ? tier.name : `via ${ag.name}`,
          isAgent: true,
          ready,
        });
      }
    }

    const provOpts: ChatModelPickerOption[] = [];
    // 优先展示已就绪/免密钥或当前选中的服务商，再展示其余预设以便快速切换
    const sortedProviders = [...providers].sort((a, b) => {
      const ar = Number(Boolean(a.ready || a.hasKey || a.freeNoKey || a.id === activeEngine.providerId));
      const br = Number(Boolean(b.ready || b.hasKey || b.freeNoKey || b.id === activeEngine.providerId));
      return br - ar;
    });

    for (const p of sortedProviders) {
      const ready = Boolean(p.ready || p.hasKey || p.freeNoKey);
      const models = Array.from(new Set([p.model, ...(p.savedModels || [])].filter(Boolean)));
      const list = models.length > 0 ? models : [""];
      for (const m of list.slice(0, 8)) {
        const shortM = splitModelId(m).shortName;
        provOpts.push({
          id: `${p.id}::${m}`,
          providerId: p.id,
          model: m,
          label: shortM ? `${p.name} · ${shortM}` : p.name,
          subLabel: p.freeNoKey
            ? "本机免密钥"
            : p.hasKey
              ? "已配置密钥"
              : "未配置密钥",
          isAgent: false,
          ready,
        });
      }
    }

    const kw = query.trim().toLowerCase();
    if (!kw) {
      return { agentOptions: agOpts, providerOptions: provOpts };
    }
    const match = (o: ChatModelPickerOption) =>
      `${o.label} ${o.subLabel} ${o.providerId} ${o.model}`.toLowerCase().includes(kw);
    return {
      agentOptions: agOpts.filter(match),
      providerOptions: provOpts.filter(match),
    };
  }, [agents, providers, activeEngine.providerId, query]);

  const handlePick = async (opt: ChatModelPickerOption, close: () => void) => {
    close();
    setQuery("");
    if (onSelectCustom) {
      onSelectCustom(opt.providerId, opt.model, opt.label);
      return;
    }
    await switchChatModel(opt.providerId, opt.model);
    toast(`已切换模型为：${opt.label}`, "info");
  };

  const triggerLabel = useMemo(() => {
    const shortM = splitModelId(activeEngine.model).shortName;
    if (compact) {
      return shortM && shortM !== "default" ? shortM : activeEngine.providerName;
    }
    if (activeEngine.isAgent) {
      return shortM && shortM !== "default"
        ? `${activeEngine.providerName} · ${shortM}`
        : activeEngine.providerName;
    }
    return shortM || activeEngine.providerName;
  }, [activeEngine, compact]);

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) setQuery("");
      }}
      side="top"
      align="start"
      width={324}
      trigger={
        <button
          type="button"
          data-testid={testId}
          className="dd-model-picker-trigger"
          title={`当前模型：${activeEngine.label}（点击切换本机 Agent 或云端/本地模型）`}
        >
          {activeEngine.isAgent ? (
            <Terminal size={12} style={{ color: "var(--accent)", flexShrink: 0 }} />
          ) : (
            <Cpu size={12} style={{ color: "var(--accent)", flexShrink: 0 }} />
          )}
          <span className="dd-model-picker-label">{triggerLabel}</span>
          <ChevronsUpDown size={11} style={{ color: "var(--muted)", flexShrink: 0 }} />
        </button>
      }
    >
      {(close) => (
        <div className="dd-model-picker-menu" data-testid="chat-model-picker-menu">
          {/* 顶部搜索与本机重扫 */}
          <div className="dd-model-picker-search">
            <Search size={12.5} style={{ color: "var(--muted)", flexShrink: 0 }} />
            <input
              type="text"
              data-testid="chat-picker-search-input"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="筛选本机 Agent、Ollama 或云端模型…"
              className="dd-model-picker-input"
              autoFocus
            />
            {query ? (
              <button
                type="button"
                onClick={() => setQuery("")}
                style={{ color: "var(--muted)", display: "inline-flex" }}
              >
                <X size={12} />
              </button>
            ) : null}
            <button
              type="button"
              data-testid="chat-picker-scan-btn"
              className="dd-model-picker-scan"
              onClick={() => void scanAgents()}
              title="重新扫描本机 CLI Agent"
            >
              <RefreshCw
                size={11}
                style={scanningAgents ? { animation: "sip-spin 0.9s linear infinite" } : undefined}
              />
              <span>{scanningAgents ? "扫描中" : "扫描"}</span>
            </button>
          </div>

          {/* 滚动分组列表 */}
          <div className="dd-model-picker-scroll">
            {agentOptions.length === 0 && providerOptions.length === 0 ? (
              <div style={{ padding: "18px 12px", textAlign: "center", fontSize: 12, color: "var(--muted)" }}>
                没有匹配的模型或本机 Agent
              </div>
            ) : (
              <>
                {agentOptions.length > 0 ? (
                  <div className="dd-model-picker-group">
                    <div className="dd-model-picker-group-head">本机 CLI AI Agent</div>
                    {agentOptions.map((opt) => {
                      const selected =
                        activeEngine.providerId === opt.providerId &&
                        ((!opt.model && !chatOverride?.model && !scenarios.chatModel) ||
                          activeEngine.model === opt.model);
                      return (
                        <button
                          key={opt.id}
                          type="button"
                          data-testid={`chat-picker-opt-${opt.providerId}${opt.model ? `-${opt.model}` : ""}`}
                          className={`dd-model-picker-item ${selected ? "is-selected" : ""}`}
                          onClick={() => void handlePick(opt, close)}
                        >
                          <span
                            className={`dd-ai-status-dot ${opt.ready ? "is-ready" : "is-warn"}`}
                          />
                          <div className="dd-model-picker-item-body">
                            <span className="dd-model-picker-item-title">{opt.label}</span>
                            <span className="dd-model-picker-item-sub">{opt.subLabel}</span>
                          </div>
                          {selected ? (
                            <Check size={12.5} style={{ color: "var(--accent)", flexShrink: 0 }} />
                          ) : null}
                        </button>
                      );
                    })}
                  </div>
                ) : null}

                {providerOptions.length > 0 ? (
                  <div className="dd-model-picker-group">
                    <div className="dd-model-picker-group-head">本地与云端模型</div>
                    {providerOptions.map((opt) => {
                      const selected =
                        activeEngine.providerId === opt.providerId &&
                        activeEngine.model === opt.model;
                      return (
                        <button
                          key={opt.id}
                          type="button"
                          data-testid={`chat-picker-opt-${opt.providerId}${opt.model ? `-${opt.model}` : ""}`}
                          className={`dd-model-picker-item ${selected ? "is-selected" : ""}`}
                          onClick={() => void handlePick(opt, close)}
                        >
                          <span
                            className={`dd-ai-status-dot ${opt.ready ? "is-ready" : "is-unknown"}`}
                          />
                          <div className="dd-model-picker-item-body">
                            <span className="dd-model-picker-item-title">{opt.label}</span>
                            <span className="dd-model-picker-item-sub">{opt.subLabel}</span>
                          </div>
                          {selected ? (
                            <Check size={12.5} style={{ color: "var(--accent)", flexShrink: 0 }} />
                          ) : null}
                        </button>
                      );
                    })}
                  </div>
                ) : null}
              </>
            )}
          </div>

          {/* 底部直达 AI 模型与路由设置 */}
          <div className="dd-model-picker-foot">
            <button
              type="button"
              data-testid="chat-picker-goto-settings"
              className="dd-model-picker-settings-link"
              onClick={() => {
                close();
                navigate({ view: "settings", tab: "ai" });
              }}
            >
              <SettingsIcon size={12} />
              <span>管理全部 AI 模型、本机 Agent 与密钥…</span>
            </button>
          </div>
        </div>
      )}
    </Popover>
  );
}

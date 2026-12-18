import {
  Check,
  Cpu,
  Feather,
  KeyRound,
  Layers,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldCheck,
  Sparkles,
  Terminal,
  X,
} from "lucide-react";
import React, { useEffect, useMemo, useState } from "react";
import { api, type AiAgentInfo, type AiProviderItem, type AiScenarios } from "../../api/client";
import {
  resolveProviderLabel,
  resolveScenarioEngine,
  splitModelId,
  useAiStore,
} from "../../stores/ai";
import { useAppStore } from "../../stores/app";
import { Button } from "../common";
import { SettingsEmbeddingCard } from "./SettingsEmbeddingCard";
import { SettingsImageGenCard } from "./SettingsImageGenCard";
import { SettingsQuickPrompts } from "./SettingsQuickPrompts";
import { SettingsVideoGenCard } from "./SettingsVideoGenCard";
import "./settingsAi.css";

type AiSettingsSubTab = "engines" | "scenarios";

interface TestResultBanner {
  ok: boolean;
  text: string;
}

const SCENARIO_DEFS: {
  id: "default" | "chat" | "guide" | "cards";
  title: string;
  desc: string;
  pKey?: keyof AiScenarios;
  mKey?: keyof AiScenarios;
}[] = [
  {
    id: "default",
    title: "全局默认",
    desc: "未单独指定的 AI 功能均使用此全局兜底引擎与模型",
  },
  {
    id: "chat",
    title: "AI 伴读对话",
    desc: "课程单讲、听书与电子书多轮问答、选文追问（也可在对话框左下角随时切换）",
    pKey: "chatProvider",
    mKey: "chatModel",
  },
  {
    id: "guide",
    title: "课程/章节导读",
    desc: "单讲、听书及电子书当前章节的核心论点、逻辑脉络与行动建议提炼",
    pKey: "guideProvider",
    mKey: "guideModel",
  },
  {
    id: "cards",
    title: "知识卡片生成",
    desc: "提炼 5~9 张 3:4 出版级多页图文知识卡片组（封面大字卡 + 核心洞察卡 + 带走总结卡）",
    pKey: "cardsProvider",
    mKey: "cardsModel",
  },
];

function cleanVersionText(ver: string): string {
  return (ver || "")
    .replace(/\([^)]*\)/g, "")
    .replace(/^[a-zA-Z0-9._-]+\s+/, "")
    .trim();
}

export function SettingsAiPanel() {
  const toast = useAppStore((s) => s.toast);
  const setAiMemoryOpen = useAppStore((s) => s.setAiMemoryOpen);

  const agents = useAiStore((s) => s.agents);
  const concurrency = useAiStore((s) => s.concurrency);
  const activeTasks = useAiStore((s) => s.activeTasks);
  const queuedTasks = useAiStore((s) => s.queuedTasks);
  const scanningAgents = useAiStore((s) => s.scanningAgents);
  const defaultProvider = useAiStore((s) => s.defaultProvider);
  const defaultModel = useAiStore((s) => s.defaultModel);
  const scenarios = useAiStore((s) => s.scenarios);
  const providers = useAiStore((s) => s.providers);

  const reloadAll = useAiStore((s) => s.reloadAll);
  const refreshPoolOnly = useAiStore((s) => s.refreshPoolOnly);
  const scanAgents = useAiStore((s) => s.scanAgents);
  const pullAgentModels = useAiStore((s) => s.pullAgentModels);
  const resetPool = useAiStore((s) => s.resetPool);
  const saveProviders = useAiStore((s) => s.saveProviders);

  const [subTab, setSubTab] = useState<AiSettingsSubTab>("engines");
  const [selectedProviderId, setSelectedProviderId] = useState<string>("deepseek");
  const [hydratedSelection, setHydratedSelection] = useState(false);

  // 本机 Agent 操作态
  const [resettingPool, setResettingPool] = useState(false);
  const [fetchingAgentKind, setFetchingAgentKind] = useState<string | null>(null);
  const [testingAgentId, setTestingAgentId] = useState<string | null>(null);
  const [switchingDefaultId, setSwitchingDefaultId] = useState<string | null>(null);
  const [agentTestResults, setAgentTestResults] = useState<Record<string, TestResultBanner>>({});

  // 云端/本机服务商编辑器草稿（apiKey 只写不读，绝不回显）
  const [baseUrlDraft, setBaseUrlDraft] = useState("");
  const [modelDraft, setModelDraft] = useState("");
  const [apiKeyDraft, setApiKeyDraft] = useState("");
  const [editingKey, setEditingKey] = useState(false);
  const [pulledModels, setPulledModels] = useState<string[]>([]);
  const [modelFilter, setModelFilter] = useState("");
  const [pullingProviderModels, setPullingProviderModels] = useState(false);
  const [testingProvider, setTestingProvider] = useState(false);
  const [savingMode, setSavingMode] = useState<"none" | "save" | "default">("none");
  const [providerTestResult, setProviderTestResult] = useState<TestResultBanner | null>(null);

  useEffect(() => {
    void reloadAll();
  }, [reloadAll]);

  // 引擎页打开期间每 3 秒轻量刷新连接池活跃/排队数
  useEffect(() => {
    if (subTab !== "engines") return;
    const timer = window.setInterval(() => {
      void refreshPoolOnly();
    }, 3000);
    return () => window.clearInterval(timer);
  }, [subTab, refreshPoolOnly]);

  // 初始选中默认云端/本地服务商（若全局默认是 cli-*，下方芯片墙默认展开第一个就绪服务商或 DeepSeek）
  useEffect(() => {
    if (hydratedSelection || providers.length === 0) return;
    setHydratedSelection(true);
    const direct = !defaultProvider.startsWith("cli-")
      ? providers.find((p) => p.id === defaultProvider)
      : null;
    const initial =
      direct ||
      providers.find((p) => p.hasKey) ||
      providers.find((p) => p.id === "deepseek") ||
      providers[0];
    if (initial) {
      selectProviderCard(initial);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [providers, defaultProvider, hydratedSelection]);

  const activeProvider: AiProviderItem | undefined = useMemo(
    () => providers.find((p) => p.id === selectedProviderId) || providers[0],
    [providers, selectedProviderId],
  );

  const selectProviderCard = (p: AiProviderItem) => {
    setSelectedProviderId(p.id);
    setBaseUrlDraft(p.baseUrl || p.defaultBaseUrl || "");
    setModelDraft(p.model || "");
    setApiKeyDraft("");
    setEditingKey(false);
    setPulledModels([]);
    setModelFilter("");
    setProviderTestResult(null);
  };

  const defaultEngine = useMemo(
    () =>
      resolveScenarioEngine("default", {
        agents,
        providers,
        defaultProvider,
        defaultModel,
        scenarios,
        chatOverride: null,
      }),
    [agents, providers, defaultProvider, defaultModel, scenarios],
  );

  const readyCloudLocalCount = useMemo(
    () => providers.filter((p) => p.ready || p.hasKey || p.freeNoKey).length,
    [providers],
  );

  const firstReadyAgent = useMemo(
    () => agents.find((a) => a.loginStatus === "ready") || null,
    [agents],
  );

  const customScenarioCount = useMemo(
    () =>
      [scenarios.chatProvider, scenarios.guideProvider, scenarios.cardsProvider].filter((x) =>
        Boolean(x && x.trim()),
      ).length,
    [scenarios],
  );

  // ─────────────────── 本机 Agent 交互 ───────────────────

  const handleSetConcurrency = async (n: number) => {
    try {
      await saveProviders({ cliConcurrency: n });
      toast(`本机 Agent 并发上限已设为 ${n} 路`, "success");
    } catch (e) {
      toast((e as Error).message || "更新并发上限失败", "error");
    }
  };

  const handleResetPool = async () => {
    if (resettingPool) return;
    setResettingPool(true);
    try {
      await resetPool();
      toast("已重置本机 AI 连接池并释放所有挂起并发锁", "success");
    } catch (e) {
      toast((e as Error).message || "重置连接池失败", "error");
    } finally {
      setResettingPool(false);
    }
  };

  const handleScanAgents = async () => {
    try {
      const list = await scanAgents();
      toast(`已完成本机扫描，发现 ${list.length} 个 CLI Agent`, "success");
    } catch (e) {
      toast((e as Error).message || "扫描本机 Agent 失败", "error");
    }
  };

  const handlePullAgentModels = async (ag: AiAgentInfo) => {
    if (fetchingAgentKind) return;
    setFetchingAgentKind(ag.kind);
    try {
      const tiers = await pullAgentModels(ag.kind);
      toast(`已拉取 ${ag.name} ${tiers.length} 个模型档位`, "success");
    } catch (e) {
      toast((e as Error).message || `拉取 ${ag.name} 模型失败`, "error");
    } finally {
      setFetchingAgentKind(null);
    }
  };

  const handleSelectAgentTier = async (ag: AiAgentInfo, modelId: string) => {
    try {
      const isDef = defaultProvider === ag.id;
      await saveProviders({
        ...(isDef ? { defaultModel: modelId } : {}),
        providerUpdate: { id: ag.id, model: modelId },
      });
      useAiStore.setState((s) => ({
        agents: s.agents.map((x) => (x.id === ag.id ? { ...x, defaultModel: modelId } : x)),
      }));
      toast(
        modelId
          ? `已将 ${ag.name} 默认档位切换为 ${splitModelId(modelId).shortName}`
          : `已恢复 ${ag.name} 自带默认档位`,
        "success",
      );
    } catch (e) {
      toast((e as Error).message || "切换模型档位失败", "error");
    }
  };

  const handleSetAgentAsDefault = async (ag: AiAgentInfo) => {
    if (switchingDefaultId) return;
    setSwitchingDefaultId(ag.id);
    try {
      await saveProviders({
        defaultProvider: ag.id,
        defaultModel: ag.defaultModel || "",
      });
      toast(`已将全局默认切换为本机 Agent：${ag.name}`, "success");
    } catch (e) {
      toast((e as Error).message || "设为默认失败", "error");
    } finally {
      setSwitchingDefaultId(null);
    }
  };

  const handleTestAgent = async (ag: AiAgentInfo) => {
    if (testingAgentId) return;
    setTestingAgentId(ag.id);
    setAgentTestResults((prev) => {
      const next = { ...prev };
      delete next[ag.id];
      return next;
    });
    try {
      const res = await api.testAi({
        providerId: ag.id,
        model: ag.defaultModel || undefined,
      });
      const text = `${res.ok ? "连接成功" : "需检查"} · ${res.latencyMs} ms${
        res.reply ? ` — ${res.reply}` : ""
      }`;
      setAgentTestResults((prev) => ({ ...prev, [ag.id]: { ok: res.ok, text } }));
      toast(res.ok ? `${ag.name} 测试连通（${res.latencyMs} ms）` : text, res.ok ? "success" : "error");
    } catch (e) {
      const text = `连接失败：${(e as Error).message || "调用异常"}`;
      setAgentTestResults((prev) => ({ ...prev, [ag.id]: { ok: false, text } }));
      toast(text, "error");
    } finally {
      setTestingAgentId(null);
    }
  };

  // ─────────────────── 云端与本机 HTTP 模型交互 ───────────────────

  const availableProviderModels = useMemo(() => {
    const base = activeProvider?.savedModels || [];
    const cur = modelDraft.trim() || activeProvider?.model || "";
    const merged = Array.from(new Set([cur, ...pulledModels, ...base].filter(Boolean)));
    const kw = modelFilter.trim().toLowerCase();
    if (!kw) return merged;
    return merged.filter((m) => m.toLowerCase().includes(kw));
  }, [activeProvider, modelDraft, pulledModels, modelFilter]);

  const handlePullProviderModels = async () => {
    if (!activeProvider || pullingProviderModels) return;
    setPullingProviderModels(true);
    try {
      const res = await api.fetchAiProviderModels(activeProvider.id, {
        baseUrl: baseUrlDraft.trim() || activeProvider.baseUrl,
        ...(apiKeyDraft.trim() ? { apiKey: apiKeyDraft.trim() } : {}),
      });
      const list = Array.isArray(res?.models) ? res.models.filter(Boolean) : [];
      setPulledModels(list);
      if (list.length > 0 && !modelDraft.trim()) {
        setModelDraft(list[0]);
      }
      toast(
        list.length > 0
          ? `已拉取 ${activeProvider.name} ${list.length} 个可用模型`
          : `未返回新模型列表，可手动输入模型名`,
        list.length > 0 ? "success" : "info",
      );
    } catch (e) {
      toast((e as Error).message || "拉取模型列表失败", "error");
    } finally {
      setPullingProviderModels(false);
    }
  };

  const handleSaveProvider = async (setAsDefault: boolean, clearKey = false) => {
    if (!activeProvider || savingMode !== "none") return;
    const mode = setAsDefault ? "default" : "save";
    setSavingMode(mode);
    try {
      const cleanBase = baseUrlDraft.trim() || activeProvider.defaultBaseUrl || activeProvider.baseUrl;
      const cleanModel = modelDraft.trim() || activeProvider.model;
      const cleanKey = apiKeyDraft.trim();
      const mergedSaved = Array.from(
        new Set([cleanModel, ...pulledModels, ...(activeProvider.savedModels || [])].filter(Boolean)),
      ).slice(0, 60);

      await saveProviders({
        ...(setAsDefault
          ? {
              defaultProvider: activeProvider.id,
              defaultModel: cleanModel,
            }
          : {}),
        providerUpdate: {
          id: activeProvider.id,
          baseUrl: cleanBase,
          model: cleanModel,
          savedModels: mergedSaved,
          ...(cleanKey ? { apiKey: cleanKey } : {}),
          ...(clearKey ? { clearKey: true } : {}),
        },
      });
      setApiKeyDraft("");
      setEditingKey(false);
      toast(
        clearKey
          ? `已清除 ${activeProvider.name} 密钥`
          : setAsDefault
            ? `已保存并将默认模型切换为 ${activeProvider.name}`
            : `已保存 ${activeProvider.name} 配置`,
        "success",
      );
    } catch (e) {
      toast((e as Error).message || "保存模型配置失败", "error");
    } finally {
      setSavingMode("none");
    }
  };

  const handleTestProvider = async () => {
    if (!activeProvider || testingProvider) return;
    setTestingProvider(true);
    setProviderTestResult(null);
    try {
      if (apiKeyDraft.trim()) {
        await handleSaveProvider(false);
      }
      const res = await api.testAi({
        providerId: activeProvider.id,
        model: modelDraft.trim() || activeProvider.model || undefined,
        baseUrl: baseUrlDraft.trim() || activeProvider.baseUrl || undefined,
      });
      const text = `${res.ok ? "连接成功" : "需检查"} · ${res.latencyMs} ms${
        res.reply ? ` — ${res.reply}` : ""
      }`;
      setProviderTestResult({ ok: res.ok, text });
      toast(
        res.ok ? `${activeProvider.name} 测试连通（${res.latencyMs} ms）` : text,
        res.ok ? "success" : "error",
      );
    } catch (e) {
      const text = `连接失败：${(e as Error).message || "无法连接目标接口"}`;
      setProviderTestResult({ ok: false, text });
      toast(text, "error");
    } finally {
      setTestingProvider(false);
    }
  };

  const handleQuickSwitchDeepSeek = async () => {
    try {
      const ds = providers.find((p) => p.id === "deepseek");
      await saveProviders({
        defaultProvider: "deepseek",
        defaultModel: ds?.model || "deepseek-chat",
      });
      if (ds) selectProviderCard(ds);
      toast("已将全局默认切换为 DeepSeek", "success");
    } catch (e) {
      toast((e as Error).message || "切换失败", "error");
    }
  };

  // ─────────────────── 按场景分配辅助 ───────────────────

  const modelsForEngine = (providerId: string): string[] => {
    if (!providerId) return [];
    if (providerId.startsWith("cli-")) {
      const ag = agents.find((a) => a.id === providerId || `cli-${a.kind}` === providerId);
      const list = (ag?.models || []).map((m) => m.id).filter(Boolean);
      if (ag?.defaultModel && !list.includes(ag.defaultModel)) {
        list.unshift(ag.defaultModel);
      }
      return list;
    }
    const prov = providers.find((p) => p.id === providerId);
    if (!prov) return [];
    return Array.from(new Set([prov.model, ...(prov.savedModels || [])].filter(Boolean)));
  };

  return (
    <div className="dd-ai-panel" data-testid="settings-ai-panel">
      {/* 1. 顶部当前默认引擎概览卡 */}
      <div className="dd-ai-overview" data-testid="ai-default-overview">
        <div className="dd-ai-overview-main">
          <div className="dd-ai-overview-title">
            {defaultEngine.isAgent ? (
              <Terminal size={15} style={{ color: "var(--accent)", flexShrink: 0 }} />
            ) : (
              <Cpu size={15} style={{ color: "var(--accent)", flexShrink: 0 }} />
            )}
            <span>当前默认：{defaultEngine.label}</span>
          </div>
          <div className="dd-ai-overview-sub">
            <span>
              已发现 {agents.length} 个本机 Agent · {readyCloudLocalCount} 个可用云端/本地接口
            </span>
            <button
              type="button"
              className="dd-ai-pill"
              onClick={() => setSubTab("scenarios")}
              style={{ cursor: "pointer" }}
            >
              <Layers size={11} style={{ color: "var(--accent)" }} />
              <span>
                {customScenarioCount > 0
                  ? `${customScenarioCount} 个场景已独立指定`
                  : "全部场景跟随全局默认"}
              </span>
            </button>
          </div>
        </div>

        <div className="dd-ai-overview-actions">
          <Button
            size="sm"
            variant="secondary"
            data-testid="ai-memory-open-btn"
            icon={<Feather size={12.5} />}
            onClick={() => setAiMemoryOpen(true)}
          >
            编辑 AI 阅读记忆（MEMORY.md）
          </Button>
          {firstReadyAgent && defaultProvider !== firstReadyAgent.id ? (
            <Button
              size="sm"
              variant="secondary"
              data-testid="ai-quick-local-agent"
              icon={<Terminal size={12.5} />}
              onClick={() => void handleSetAgentAsDefault(firstReadyAgent)}
            >
              用本机 {firstReadyAgent.name}
            </Button>
          ) : null}
          {defaultProvider !== "deepseek" ? (
            <Button
              size="sm"
              variant="secondary"
              data-testid="ai-quick-deepseek"
              onClick={() => void handleQuickSwitchDeepSeek()}
            >
              一键切 DeepSeek
            </Button>
          ) : null}
        </div>
      </div>

      {/* 2. 顶部分段切换 Tab */}
      <div className="dd-ai-seg-tabs" role="tablist" aria-label="AI 模型与路由标签">
        <button
          type="button"
          role="tab"
          aria-selected={subTab === "engines"}
          data-testid="ai-subtab-engines"
          className={`dd-ai-seg-tab ${subTab === "engines" ? "is-active" : ""}`}
          onClick={() => setSubTab("engines")}
        >
          <Terminal size={13} />
          <span>模型与 Agent</span>
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={subTab === "scenarios"}
          data-testid="ai-subtab-scenarios"
          className={`dd-ai-seg-tab ${subTab === "scenarios" ? "is-active" : ""}`}
          onClick={() => setSubTab("scenarios")}
        >
          <Layers size={13} />
          <span>按场景分配</span>
        </button>
      </div>

      {subTab === "engines" ? (
        <>
          {/* 卡片一：本机 AI Agent */}
          <div className="dd-ai-card" data-testid="settings-ai-agents-card">
            <div className="dd-ai-card-head">
              <div className="dd-ai-card-title-row">
                <Terminal size={14} style={{ color: "var(--accent)" }} />
                <span className="dd-ai-card-title">本机 AI Agent</span>
                <span className="dd-ai-card-hint">· 使用已登录的账号</span>
              </div>
              <Button
                size="sm"
                variant="secondary"
                data-testid="ai-scan-agents-btn"
                loading={scanningAgents}
                icon={<RefreshCw size={12} />}
                onClick={() => void handleScanAgents()}
              >
                {scanningAgents ? "扫描中…" : "重新扫描"}
              </Button>
            </div>

            {/* 并发控制条 */}
            <div className="dd-ai-pool-bar">
              <div className="dd-ai-pool-left">
                <span style={{ fontSize: 12, fontWeight: 500, color: "var(--muted)" }}>并发上限</span>
                <div className="dd-ai-conc-group" role="group" aria-label="本机 Agent 并发上限">
                  {[1, 2, 3, 4, 5, 6].map((n) => (
                    <button
                      key={n}
                      type="button"
                      data-testid={`ai-concurrency-${n}`}
                      className={`dd-ai-conc-btn ${concurrency === n ? "is-active" : ""}`}
                      onClick={() => void handleSetConcurrency(n)}
                    >
                      {n}
                    </button>
                  ))}
                </div>
                <span style={{ fontSize: 11.5, color: "var(--muted)" }} data-testid="ai-pool-status">
                  {activeTasks > 0 || queuedTasks > 0
                    ? `运行中 ${activeTasks} · 排队 ${queuedTasks}`
                    : "连接正常 · 超限自动排队"}
                </span>
              </div>

              <Button
                size="sm"
                variant="secondary"
                data-testid="ai-pool-reset-btn"
                loading={resettingPool}
                icon={<RotateCcw size={12} />}
                onClick={() => void handleResetPool()}
              >
                重置 AI 连接
              </Button>
            </div>

            {/* 本机扫描到的 Agent 列表 */}
            {agents.length === 0 ? (
              <div
                style={{
                  padding: "14px 16px",
                  borderRadius: 10,
                  border: "1px dashed var(--border)",
                  background: "var(--list)",
                  fontSize: 12.5,
                  color: "var(--muted)",
                }}
              >
                {scanningAgents
                  ? "正在扫描本机 CLI Agent（Claude Code / Codex / Antigravity / Gemini / Kimi / Qwen / OpenCode）…"
                  : "暂未探测到本机 CLI Agent，可点击右上角「重新扫描」或在下方配置 Ollama / 云端模型。"}
              </div>
            ) : (
              <div className="dd-ai-agent-list" data-testid="ai-agent-list">
                {agents.map((ag) => {
                  const isDef = defaultProvider === ag.id;
                  const testRes = agentTestResults[ag.id];
                  const ver = cleanVersionText(ag.version);
                  const dotCls =
                    testRes?.ok === false || ag.loginStatus === "needsLogin"
                      ? "is-warn"
                      : testRes?.ok === true || ag.loginStatus === "ready"
                        ? "is-ready"
                        : "is-unknown";
                  const tiers = ag.models || [];

                  return (
                    <div
                      key={ag.id}
                      className="dd-ai-agent-row"
                      data-testid={`ai-agent-row-${ag.id}`}
                    >
                      <div className="dd-ai-agent-top">
                        <div className="dd-ai-agent-meta">
                          <span className={`dd-ai-status-dot ${dotCls}`} />
                          <span className="dd-ai-agent-name">{ag.name}</span>
                          {ver ? <span className="dd-ai-agent-ver">{ver}</span> : null}
                          {ag.loginStatus === "needsLogin" ? (
                            <span className="dd-ai-pill is-warn">需先登录</span>
                          ) : ag.loginStatus === "ready" ? (
                            <span className="dd-ai-pill is-ready">已就绪</span>
                          ) : null}
                        </div>

                        <div className="dd-ai-agent-actions">
                          <Button
                            size="sm"
                            variant="secondary"
                            data-testid={`ai-agent-pull-${ag.kind}`}
                            loading={fetchingAgentKind === ag.kind}
                            disabled={Boolean(fetchingAgentKind && fetchingAgentKind !== ag.kind)}
                            onClick={() => void handlePullAgentModels(ag)}
                          >
                            拉取模型
                          </Button>
                          <Button
                            size="sm"
                            variant="secondary"
                            data-testid={`ai-agent-test-${ag.id}`}
                            loading={testingAgentId === ag.id}
                            disabled={Boolean(testingAgentId && testingAgentId !== ag.id)}
                            onClick={() => void handleTestAgent(ag)}
                          >
                            测试
                          </Button>
                          <Button
                            size="sm"
                            variant={isDef ? "accent" : "primary"}
                            data-testid={`ai-agent-default-${ag.id}`}
                            loading={switchingDefaultId === ag.id}
                            disabled={isDef}
                            icon={isDef ? <Check size={12} /> : undefined}
                            onClick={() => void handleSetAgentAsDefault(ag)}
                          >
                            {isDef ? "当前默认" : "设为默认"}
                          </Button>
                        </div>
                      </div>

                      {/* 可用模型档位胶囊切换 */}
                      <div className="dd-ai-tier-row">
                        <span className="dd-ai-tier-label">模型档位：</span>
                        <button
                          type="button"
                          className={`dd-ai-tier-chip ${!ag.defaultModel ? "is-active" : ""}`}
                          onClick={() => void handleSelectAgentTier(ag, "")}
                        >
                          自带默认
                        </button>
                        {tiers.map((m) => {
                          const active = ag.defaultModel === m.id;
                          return (
                            <button
                              key={m.id}
                              type="button"
                              data-testid={`ai-agent-tier-${ag.id}-${m.id}`}
                              className={`dd-ai-tier-chip ${active ? "is-active" : ""}`}
                              title={m.name !== m.id ? `${m.name} (${m.id})` : m.id}
                              onClick={() => void handleSelectAgentTier(ag, m.id)}
                            >
                              {splitModelId(m.id).shortName}
                            </button>
                          );
                        })}
                      </div>

                      {testRes ? (
                        <div
                          data-testid={`ai-agent-test-result-${ag.id}`}
                          className={`dd-ai-test-banner ${testRes.ok ? "is-ok" : "is-err"}`}
                        >
                          {testRes.text}
                        </div>
                      ) : null}
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* 卡片二：云端与本机模型 */}
          <div className="dd-ai-card" data-testid="settings-ai-providers-card">
            <div className="dd-ai-card-head">
              <div className="dd-ai-card-title-row">
                <Cpu size={14} style={{ color: "var(--accent)" }} />
                <span className="dd-ai-card-title">云端与本机模型</span>
                <span className="dd-ai-card-hint">
                  · 支持 OpenRouter、OpenAI、Anthropic 及 Ollama / LM Studio
                </span>
              </div>
            </div>

            {/* 15 款预设多行圆角芯片墙 */}
            <div className="dd-ai-provider-wall" data-testid="ai-provider-chip-wall">
              {providers.map((p) => {
                const active = activeProvider?.id === p.id;
                const isReady = Boolean(p.ready || p.hasKey || p.freeNoKey);
                return (
                  <button
                    key={p.id}
                    type="button"
                    data-testid={`ai-provider-chip-${p.id}`}
                    className={`dd-ai-provider-chip ${active ? "is-active" : ""}`}
                    onClick={() => selectProviderCard(p)}
                  >
                    <span>{p.name}</span>
                    {isReady ? (
                      <span className="dd-ai-provider-check" title={p.freeNoKey ? "免密钥本机服务" : "已就绪"}>
                        <Check size={12.5} />
                      </span>
                    ) : null}
                  </button>
                );
              })}
            </div>

            {/* 当前选中项的配置卡 */}
            {activeProvider ? (
              <div className="dd-ai-editor" data-testid="ai-provider-editor">
                <div className="dd-ai-card-head">
                  <div className="dd-ai-card-title-row">
                    <Sparkles size={13.5} style={{ color: "var(--accent)" }} />
                    <span style={{ fontSize: 13, fontWeight: 600 }}>{activeProvider.name} 配置</span>
                    {defaultProvider === activeProvider.id ? (
                      <span className="dd-ai-pill is-ready">当前全局默认</span>
                    ) : null}
                  </div>
                  {activeProvider.hasKey ? (
                    <span className="dd-ai-pill is-ready">
                      <Check size={11} /> 已配置密钥
                    </span>
                  ) : activeProvider.freeNoKey ? (
                    <span className="dd-ai-pill is-ready">免密钥（本机推理服务）</span>
                  ) : (
                    <span className="dd-ai-pill">未配置密钥</span>
                  )}
                </div>

                {/* API Key 只写不读密码框 */}
                <div className="dd-ai-field">
                  <div className="dd-ai-field-head">
                    <span>
                      API Key{" "}
                      {activeProvider.freeNoKey
                        ? "（本机免密钥服务，除非开启了本地鉴权否则留空即可）"
                        : "（仅在修改时填写，前端永不读取明文）"}
                    </span>
                    {activeProvider.hasKey ? (
                      <div style={{ display: "inline-flex", gap: 8 }}>
                        <button
                          type="button"
                          style={{ fontSize: 11.5, color: "var(--accent)" }}
                          onClick={() => {
                            setEditingKey((v) => !v);
                            setApiKeyDraft("");
                          }}
                        >
                          {editingKey ? "取消修改" : "替换密钥"}
                        </button>
                        <button
                          type="button"
                          style={{ fontSize: 11.5, color: "var(--muted)" }}
                          onClick={() => void handleSaveProvider(false, true)}
                        >
                          清除已存密钥
                        </button>
                      </div>
                    ) : null}
                  </div>

                  {activeProvider.hasKey && !editingKey ? (
                    <div className="dd-ai-secret-readonly" data-testid="ai-provider-key-saved">
                      <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                        <KeyRound size={12.5} style={{ color: "var(--accent)" }} />
                        <span style={{ fontFamily: "var(--font-mono)" }}>••••••••••••••••••••</span>
                        <span>（仅在修改时填写）</span>
                      </span>
                      <Button size="sm" variant="ghost" onClick={() => setEditingKey(true)}>
                        修改
                      </Button>
                    </div>
                  ) : (
                    <input
                      type="password"
                      data-testid="ai-provider-apikey-input"
                      value={apiKeyDraft}
                      onChange={(e) => setApiKeyDraft(e.target.value)}
                      placeholder={
                        activeProvider.freeNoKey
                          ? "免密钥（如 Ollama / LM Studio 默认无需填写）"
                          : "sk-...（仅在新增或修改时填写）"
                      }
                      autoComplete="new-password"
                      spellCheck={false}
                      className="sip-input"
                      style={{ height: 32, fontFamily: "var(--font-mono)" }}
                    />
                  )}
                </div>

                {/* Base URL + 默认模型 */}
                <div className="dd-ai-editor-grid">
                  <label className="dd-ai-field">
                    <span className="dd-ai-field-head">
                      <span>接口地址 (Base URL)</span>
                      {activeProvider.defaultBaseUrl &&
                      baseUrlDraft.trim() &&
                      baseUrlDraft.trim() !== activeProvider.defaultBaseUrl ? (
                        <button
                          type="button"
                          style={{ fontSize: 11, color: "var(--accent)" }}
                          onClick={() => setBaseUrlDraft(activeProvider.defaultBaseUrl)}
                        >
                          恢复默认
                        </button>
                      ) : null}
                    </span>
                    <input
                      type="text"
                      data-testid="ai-provider-baseurl-input"
                      value={baseUrlDraft}
                      onChange={(e) => setBaseUrlDraft(e.target.value)}
                      placeholder={activeProvider.defaultBaseUrl || "https://.../v1"}
                      className="sip-input"
                      style={{ height: 32, fontFamily: "var(--font-mono)" }}
                    />
                  </label>

                  <label className="dd-ai-field">
                    <span className="dd-ai-field-head">
                      <span>默认模型名 (Model)</span>
                    </span>
                    <input
                      type="text"
                      data-testid="ai-provider-model-input"
                      value={modelDraft}
                      onChange={(e) => setModelDraft(e.target.value)}
                      placeholder={activeProvider.model || "如 deepseek-chat / qwen2.5:7b"}
                      className="sip-input"
                      style={{ height: 32, fontFamily: "var(--font-mono)" }}
                    />
                  </label>
                </div>

                {/* 可选模型芯片目录 + 拉取可用模型 */}
                <div className="dd-ai-model-catalog">
                  <div className="dd-ai-card-head">
                    <span style={{ fontSize: 11.5, color: "var(--muted)", fontWeight: 500 }}>
                      可用模型（点击芯片即选为当前模型）
                    </span>
                    <div style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                      {(pulledModels.length + (activeProvider.savedModels?.length || 0) > 8 ||
                        modelFilter) && (
                        <div style={{ position: "relative", display: "inline-flex", alignItems: "center" }}>
                          <Search
                            size={11.5}
                            style={{ position: "absolute", left: 8, color: "var(--muted)", pointerEvents: "none" }}
                          />
                          <input
                            type="text"
                            value={modelFilter}
                            onChange={(e) => setModelFilter(e.target.value)}
                            placeholder="筛选模型…"
                            className="sip-input"
                            style={{ height: 24, width: 136, paddingLeft: 24, paddingRight: 20, fontSize: 11.5 }}
                          />
                          {modelFilter ? (
                            <button
                              type="button"
                              onClick={() => setModelFilter("")}
                              style={{ position: "absolute", right: 5, color: "var(--muted)" }}
                            >
                              <X size={11} />
                            </button>
                          ) : null}
                        </div>
                      )}
                      <Button
                        size="sm"
                        variant="secondary"
                        data-testid="ai-provider-pull-models"
                        loading={pullingProviderModels}
                        icon={<RefreshCw size={11.5} />}
                        onClick={() => void handlePullProviderModels()}
                      >
                        拉取可用模型
                      </Button>
                    </div>
                  </div>

                  {availableProviderModels.length === 0 ? (
                    <span style={{ fontSize: 11.5, color: "var(--muted)" }}>
                      暂无匹配模型，可点击右上角「拉取可用模型」或直接在输入框填写模型 ID。
                    </span>
                  ) : (
                    <div className="dd-ai-tier-row">
                      {availableProviderModels.slice(0, 36).map((m) => {
                        const active = modelDraft.trim() === m;
                        return (
                          <button
                            key={m}
                            type="button"
                            data-testid={`ai-provider-model-chip-${m}`}
                            className={`dd-ai-tier-chip ${active ? "is-active" : ""}`}
                            title={m}
                            onClick={() => setModelDraft(m)}
                          >
                            {splitModelId(m).shortName}
                          </button>
                        );
                      })}
                    </div>
                  )}
                </div>

                {providerTestResult ? (
                  <div
                    data-testid="ai-provider-test-result"
                    className={`dd-ai-test-banner ${providerTestResult.ok ? "is-ok" : "is-err"}`}
                  >
                    {providerTestResult.text}
                  </div>
                ) : null}

                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "space-between",
                    flexWrap: "wrap",
                    gap: 8,
                    paddingTop: 2,
                  }}
                >
                  <div style={{ display: "inline-flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
                    <Button
                      size="sm"
                      variant="secondary"
                      data-testid="ai-provider-test-btn"
                      loading={testingProvider}
                      onClick={() => void handleTestProvider()}
                    >
                      测试连接
                    </Button>
                    <span
                      style={{
                        fontSize: 11.5,
                        color: "var(--muted)",
                        display: "inline-flex",
                        alignItems: "center",
                        gap: 4,
                      }}
                    >
                      <ShieldCheck size={12.5} style={{ color: "var(--accent-dot)" }} />
                      密钥仅存本机，绝不外传或明文回显
                    </span>
                  </div>

                  <div style={{ display: "inline-flex", alignItems: "center", gap: 8 }}>
                    <Button
                      size="sm"
                      variant="secondary"
                      data-testid="ai-provider-save-btn"
                      loading={savingMode === "save"}
                      onClick={() => void handleSaveProvider(false)}
                    >
                      保存配置
                    </Button>
                    <Button
                      size="sm"
                      variant={defaultProvider === activeProvider.id ? "accent" : "primary"}
                      data-testid="ai-provider-default-btn"
                      loading={savingMode === "default"}
                      onClick={() => void handleSaveProvider(true)}
                    >
                      {defaultProvider === activeProvider.id ? "保存并保持默认" : "设为默认"}
                    </Button>
                  </div>
                </div>
              </div>
            ) : null}
          </div>
        </>
      ) : (
        /* Tab 2：按场景分配 */
        <div className="dd-ai-card" data-testid="settings-ai-scenarios-card">
          <div className="dd-ai-card-head">
            <div className="dd-ai-card-title-row">
              <Layers size={14} style={{ color: "var(--accent)" }} />
              <span className="dd-ai-card-title">按场景分配模型</span>
              <span className="dd-ai-card-hint">
                · 为伴读对话、课程/章节导读与知识卡片生成独立指定本机 Agent 或云端/本地模型
              </span>
            </div>
          </div>

          <div className="dd-ai-scenario-list">
            {SCENARIO_DEFS.map((row) => {
              const isDefaultRow = row.id === "default";
              const rawProv = isDefaultRow
                ? defaultProvider
                : (row.pKey ? scenarios[row.pKey] : "") || "";
              const rawModel = isDefaultRow
                ? defaultModel
                : (row.mKey ? scenarios[row.mKey] : "") || "";
              const effectiveProv = isDefaultRow ? defaultProvider : rawProv || defaultProvider;
              const modelChoices = modelsForEngine(effectiveProv);
              const fallbackModelLabel =
                (!isDefaultRow && !rawProv && defaultModel) ||
                modelChoices[0] ||
                "引擎默认";

              return (
                <div
                  key={row.id}
                  className="dd-ai-scenario-row"
                  data-testid={`ai-scenario-row-${row.id}`}
                >
                  <div className="dd-ai-scenario-info">
                    <div className="dd-ai-scenario-title">
                      {effectiveProv.startsWith("cli-") ? (
                        <Terminal
                          size={12.5}
                          style={{ color: isDefaultRow ? "var(--accent)" : "var(--muted)" }}
                        />
                      ) : (
                        <Cpu
                          size={12.5}
                          style={{ color: isDefaultRow ? "var(--accent)" : "var(--muted)" }}
                        />
                      )}
                      <span>{row.title}</span>
                    </div>
                    <span className="dd-ai-scenario-desc">{row.desc}</span>
                  </div>

                  <div className="dd-ai-scenario-selects">
                    {/* 服务商/Agent 下拉 */}
                    <select
                      aria-label={`${row.title}引擎选择`}
                      data-testid={`scenario-provider-${row.id}`}
                      className="dd-ai-select"
                      value={isDefaultRow ? defaultProvider : rawProv}
                      onChange={async (e) => {
                        const val = e.target.value;
                        try {
                          if (isDefaultRow) {
                            await saveProviders({
                              defaultProvider: val,
                              defaultModel: "",
                            });
                          } else if (row.pKey && row.mKey) {
                            await saveProviders({
                              scenarios: {
                                ...scenarios,
                                [row.pKey]: val,
                                [row.mKey]: "",
                              },
                            });
                          }
                          toast(`已更新「${row.title}」引擎配置`, "success");
                        } catch (err) {
                          toast((err as Error).message || "更新场景失败", "error");
                        }
                      }}
                    >
                      {!isDefaultRow ? (
                        <option value="">
                          跟随全局默认（{resolveProviderLabel(defaultProvider, agents, providers)}）
                        </option>
                      ) : null}
                      {agents.length > 0 ? (
                        <optgroup label="本机 CLI AI Agent">
                          {agents.map((ag) => (
                            <option key={ag.id} value={ag.id}>
                              {ag.name}
                              {ag.loginStatus === "needsLogin" ? "（需先登录）" : "（本机免 Key）"}
                            </option>
                          ))}
                        </optgroup>
                      ) : null}
                      <optgroup label="云端与本机 HTTP 模型">
                        {providers.map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.name}
                            {p.freeNoKey ? "（免密钥）" : p.hasKey ? " ✓" : ""}
                          </option>
                        ))}
                      </optgroup>
                    </select>

                    {/* 模型档位下拉 */}
                    <select
                      aria-label={`${row.title}模型档位`}
                      data-testid={`scenario-model-${row.id}`}
                      className="dd-ai-select"
                      value={rawModel}
                      onChange={async (e) => {
                        const val = e.target.value;
                        try {
                          if (isDefaultRow) {
                            await saveProviders({ defaultModel: val });
                          } else if (row.mKey) {
                            await saveProviders({
                              scenarios: {
                                ...scenarios,
                                [row.mKey]: val,
                              },
                            });
                          }
                          toast(`已更新「${row.title}」模型档位`, "success");
                        } catch (err) {
                          toast((err as Error).message || "更新模型档位失败", "error");
                        }
                      }}
                    >
                      <option value="">
                        默认（{splitModelId(fallbackModelLabel).shortName || "自带默认"}）
                      </option>
                      {rawModel && !modelChoices.includes(rawModel) ? (
                        <option value={rawModel}>{splitModelId(rawModel).shortName}</option>
                      ) : null}
                      {modelChoices.map((m) => (
                        <option key={m} value={m}>
                          {splitModelId(m).shortName}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* 混合语义向量检索 + 对话生图与视觉图解 + AI 讲解视频生成 + 快捷指令管理 */}
      <SettingsEmbeddingCard />
      <SettingsImageGenCard />
      <SettingsVideoGenCard />
      <SettingsQuickPrompts
        loadPrompts={() => api.quickPrompts()}
        savePrompts={(prompts) => api.saveQuickPrompts({ prompts })}
        resetPrompts={() => api.saveQuickPrompts({ reset: true })}
      />
    </div>
  );
}

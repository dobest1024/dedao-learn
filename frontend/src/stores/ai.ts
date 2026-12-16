/**
 * 细品得到 · 全局 AI 引擎与多场景路由状态仓（参考 Sip appStore AI 子状态）。
 * 统一管理：
 * 1) 本机 7 种 CLI AI Agent 探测结果、模型档位与并发连接池状态（1..6）
 * 2) 15 个云端/本机 HTTP 模型服务商目录（DeepSeek / Ollama / LM Studio / OpenRouter / Claude 等）
 * 3) 四大场景模型分配（全局默认 / AI 伴读对话 / 课程与章节导读 / 知识卡片生成）及聊天框即时模型切换
 */
import { create } from "zustand";
import {
  api,
  type AiAgentInfo,
  type AiAgentModelTier,
  type AiAgentsPoolResp,
  type AiProviderItem,
  type AiProvidersResp,
  type AiProviderUpdatePayload,
  type AiScenarios,
} from "../api/client";

export const FALLBACK_AI_PROVIDERS: AiProviderItem[] = [
  {
    id: "deepseek",
    name: "DeepSeek",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://api.deepseek.com/v1",
    defaultBaseUrl: "https://api.deepseek.com/v1",
    model: "deepseek-chat",
    savedModels: ["deepseek-chat", "deepseek-reasoner"],
    hasKey: false,
    ready: false,
  },
  {
    id: "siliconflow",
    name: "硅基流动",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://api.siliconflow.cn/v1",
    defaultBaseUrl: "https://api.siliconflow.cn/v1",
    model: "deepseek-ai/DeepSeek-V3",
    savedModels: ["deepseek-ai/DeepSeek-V3", "deepseek-ai/DeepSeek-R1", "Qwen/Qwen2.5-72B-Instruct"],
    hasKey: false,
    ready: false,
  },
  {
    id: "openrouter",
    name: "OpenRouter",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://openrouter.ai/api/v1",
    defaultBaseUrl: "https://openrouter.ai/api/v1",
    model: "anthropic/claude-3.5-sonnet",
    savedModels: ["anthropic/claude-3.5-sonnet", "google/gemini-2.5-pro", "openai/gpt-4o-mini"],
    hasKey: false,
    ready: false,
  },
  {
    id: "anthropic",
    name: "Claude (Anthropic)",
    protocol: "anthropic",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://api.anthropic.com/v1",
    defaultBaseUrl: "https://api.anthropic.com/v1",
    model: "claude-sonnet-4-20250514",
    savedModels: ["claude-sonnet-4-20250514", "claude-3-5-haiku-20241022"],
    hasKey: false,
    ready: false,
  },
  {
    id: "openai",
    name: "OpenAI",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://api.openai.com/v1",
    defaultBaseUrl: "https://api.openai.com/v1",
    model: "gpt-4o-mini",
    savedModels: ["gpt-4o-mini", "gpt-4o", "o4-mini"],
    hasKey: false,
    ready: false,
  },
  {
    id: "gemini",
    name: "Google Gemini",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://generativelanguage.googleapis.com/v1beta/openai",
    defaultBaseUrl: "https://generativelanguage.googleapis.com/v1beta/openai",
    model: "gemini-2.5-flash",
    savedModels: ["gemini-2.5-flash", "gemini-2.5-pro"],
    hasKey: false,
    ready: false,
  },
  {
    id: "kimi",
    name: "Kimi (月之暗面)",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://api.moonshot.cn/v1",
    defaultBaseUrl: "https://api.moonshot.cn/v1",
    model: "moonshot-v1-32k",
    savedModels: ["moonshot-v1-32k", "kimi-k2-0711-preview"],
    hasKey: false,
    ready: false,
  },
  {
    id: "zhipu",
    name: "智谱 GLM",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://open.bigmodel.cn/api/paas/v4",
    defaultBaseUrl: "https://open.bigmodel.cn/api/paas/v4",
    model: "glm-4-flash",
    savedModels: ["glm-4-flash", "glm-4-plus"],
    hasKey: false,
    ready: false,
  },
  {
    id: "qwen",
    name: "通义千问 (百炼)",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://dashscope.aliyuncs.com/compatible-mode/v1",
    defaultBaseUrl: "https://dashscope.aliyuncs.com/compatible-mode/v1",
    model: "qwen-plus",
    savedModels: ["qwen-plus", "qwen-max", "qwen-turbo"],
    hasKey: false,
    ready: false,
  },
  {
    id: "doubao",
    name: "豆包 (火山方舟)",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://ark.cn-beijing.volces.com/api/v3",
    defaultBaseUrl: "https://ark.cn-beijing.volces.com/api/v3",
    model: "doubao-1-5-pro-32k-250115",
    savedModels: ["doubao-1-5-pro-32k-250115"],
    hasKey: false,
    ready: false,
  },
  {
    id: "minimax",
    name: "MiniMax",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://api.minimax.chat/v1",
    defaultBaseUrl: "https://api.minimax.chat/v1",
    model: "MiniMax-Text-01",
    savedModels: ["MiniMax-Text-01"],
    hasKey: false,
    ready: false,
  },
  {
    id: "groq",
    name: "Groq",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://api.groq.com/openai/v1",
    defaultBaseUrl: "https://api.groq.com/openai/v1",
    model: "llama-3.3-70b-versatile",
    savedModels: ["llama-3.3-70b-versatile"],
    hasKey: false,
    ready: false,
  },
  {
    id: "ollama",
    name: "Ollama",
    protocol: "openai",
    isLocal: true,
    freeNoKey: true,
    baseUrl: "http://127.0.0.1:11434/v1",
    defaultBaseUrl: "http://127.0.0.1:11434/v1",
    model: "qwen2.5:7b",
    savedModels: ["qwen2.5:7b", "deepseek-r1:14b", "llama3.2:latest"],
    hasKey: false,
    ready: false,
  },
  {
    id: "lmstudio",
    name: "LM Studio",
    protocol: "openai",
    isLocal: true,
    freeNoKey: true,
    baseUrl: "http://127.0.0.1:1234/v1",
    defaultBaseUrl: "http://127.0.0.1:1234/v1",
    model: "qwen2.5-7b-instruct",
    savedModels: ["qwen2.5-7b-instruct"],
    hasKey: false,
    ready: false,
  },
  {
    id: "custom",
    name: "其他 (OpenAI 兼容)",
    protocol: "openai",
    isLocal: false,
    freeNoKey: false,
    baseUrl: "https://api.openai.com/v1",
    defaultBaseUrl: "https://api.openai.com/v1",
    model: "gpt-4o-mini",
    savedModels: ["gpt-4o-mini"],
    hasKey: false,
    ready: false,
  },
];

export const DEFAULT_SCENARIOS: AiScenarios = {
  chatProvider: "",
  chatModel: "",
  guideProvider: "",
  guideModel: "",
  cardsProvider: "",
  cardsModel: "",
};

export function splitModelId(raw: string): { namespace: string; shortName: string } {
  const clean = (raw || "").trim();
  if (!clean) return { namespace: "", shortName: "" };
  const idx = clean.indexOf("/");
  if (idx <= 0 || idx === clean.length - 1) {
    return { namespace: "", shortName: clean };
  }
  return {
    namespace: clean.slice(0, idx),
    shortName: clean.slice(idx + 1),
  };
}

export function normalizeAgentModels(raw: unknown): AiAgentModelTier[] {
  if (!Array.isArray(raw)) return [];
  const out: AiAgentModelTier[] = [];
  const seen = new Set<string>();
  for (const item of raw) {
    if (typeof item === "string" && item.trim()) {
      const id = item.trim();
      if (!seen.has(id)) {
        seen.add(id);
        out.push({ id, name: id });
      }
    } else if (item && typeof item === "object") {
      const rec = item as Record<string, unknown>;
      const id = typeof rec.id === "string" ? rec.id.trim() : "";
      const name = typeof rec.name === "string" && rec.name.trim() ? rec.name.trim() : id;
      if (id && !seen.has(id)) {
        seen.add(id);
        out.push({ id, name });
      }
    }
  }
  return out;
}

function normalizeAgentsResp(res: AiAgentsPoolResp | null | undefined): {
  concurrency: number;
  active: number;
  queued: number;
  agents: AiAgentInfo[];
} {
  const concurrency =
    typeof res?.concurrency === "number" && res.concurrency >= 1
      ? Math.min(6, Math.max(1, Math.round(res.concurrency)))
      : 3;
  const active = typeof res?.active === "number" ? Math.max(0, res.active) : 0;
  const queued = typeof res?.queued === "number" ? Math.max(0, res.queued) : 0;
  const agents = Array.isArray(res?.agents)
    ? res!.agents.map((a) => ({
        ...a,
        id: a.id || `cli-${a.kind}`,
        models: normalizeAgentModels(a.models),
        defaultModel: a.defaultModel || "",
        loginStatus:
          a.loginStatus === "ready" || a.loginStatus === "needsLogin"
            ? a.loginStatus
            : ("unknown" as const),
      }))
    : [];
  return { concurrency, active, queued, agents };
}

export function mergeProvidersList(incoming?: AiProviderItem[] | null): AiProviderItem[] {
  if (!Array.isArray(incoming) || incoming.length === 0) {
    return FALLBACK_AI_PROVIDERS;
  }
  const byId = new Map<string, AiProviderItem>();
  for (const p of incoming) {
    if (!p?.id) continue;
    byId.set(p.id, {
      ...p,
      savedModels: Array.isArray(p.savedModels) ? p.savedModels.filter(Boolean) : [],
      // 严格保留后端对本地服务（Ollama / LM Studio）的真实在线探测结果 p.ready，不将离线的 freeNoKey 误标为 ready
      ready: Boolean(p.ready || p.hasKey),
    });
  }
  const merged: AiProviderItem[] = [];
  const seen = new Set<string>();
  for (const preset of FALLBACK_AI_PROVIDERS) {
    const hit = byId.get(preset.id);
    seen.add(preset.id);
    if (hit) {
      merged.push({
        ...preset,
        ...hit,
        savedModels:
          hit.savedModels.length > 0
            ? hit.savedModels
            : hit.model
              ? Array.from(new Set([hit.model, ...preset.savedModels]))
              : preset.savedModels,
      });
    } else {
      merged.push(preset);
    }
  }
  for (const p of incoming) {
    if (p?.id && !seen.has(p.id)) {
      seen.add(p.id);
      merged.push({
        ...p,
        savedModels: Array.isArray(p.savedModels) ? p.savedModels.filter(Boolean) : [],
      });
    }
  }
  return merged;
}

export interface ResolvedEngine {
  providerId: string;
  model: string;
  providerName: string;
  label: string;
  isAgent: boolean;
  ready: boolean;
}

export interface AiStoreState {
  loaded: boolean;
  loading: boolean;
  scanningAgents: boolean;

  agents: AiAgentInfo[];
  concurrency: number;
  activeTasks: number;
  queuedTasks: number;

  defaultProvider: string;
  defaultModel: string;
  scenarios: AiScenarios;
  providers: AiProviderItem[];

  /** 聊天框左下角临时或快捷选中的覆盖项 */
  chatOverride: { providerId: string; model: string } | null;

  ensureLoaded: () => Promise<void>;
  reloadAll: () => Promise<void>;
  refreshPoolOnly: () => Promise<void>;
  scanAgents: () => Promise<AiAgentInfo[]>;
  pullAgentModels: (kind: string) => Promise<AiAgentModelTier[]>;
  resetPool: () => Promise<void>;
  applyProvidersResp: (res: AiProvidersResp) => void;
  saveProviders: (payload: AiProviderUpdatePayload) => Promise<AiProvidersResp>;
  switchChatModel: (providerId: string, model: string) => Promise<void>;
}

let inflightLoad: Promise<void> | null = null;

export const useAiStore = create<AiStoreState>((set, get) => ({
  loaded: false,
  loading: false,
  scanningAgents: false,

  agents: [],
  concurrency: 3,
  activeTasks: 0,
  queuedTasks: 0,

  defaultProvider: "deepseek",
  defaultModel: "deepseek-chat",
  scenarios: { ...DEFAULT_SCENARIOS },
  providers: FALLBACK_AI_PROVIDERS,

  chatOverride: null,

  applyProvidersResp: (res) => {
    const mergedProviders = mergeProvidersList(res.providers);
    const nextConc =
      typeof res.cliConcurrency === "number" && res.cliConcurrency >= 1
        ? Math.min(6, Math.max(1, Math.round(res.cliConcurrency)))
        : get().concurrency;
    set({
      defaultProvider: res.defaultProvider || "deepseek",
      defaultModel: res.defaultModel || "",
      concurrency: nextConc,
      scenarios: {
        ...DEFAULT_SCENARIOS,
        ...(res.scenarios || {}),
      },
      providers: mergedProviders,
    });
  },

  ensureLoaded: async () => {
    if (get().loaded) return;
    if (inflightLoad) return inflightLoad;
    inflightLoad = get()
      .reloadAll()
      .finally(() => {
        inflightLoad = null;
      });
    return inflightLoad;
  },

  reloadAll: async () => {
    set({ loading: true });
    try {
      const [agentsRes, provRes] = await Promise.all([
        api.aiAgents().catch(() => null),
        api.aiProviders().catch(() => null),
      ]);
      if (agentsRes) {
        const norm = normalizeAgentsResp(agentsRes);
        set({
          agents: norm.agents,
          concurrency: norm.concurrency,
          activeTasks: norm.active,
          queuedTasks: norm.queued,
        });
      }
      if (provRes) {
        get().applyProvidersResp(provRes);
      }
      set({ loaded: true });
    } finally {
      set({ loading: false });
    }
  },

  refreshPoolOnly: async () => {
    const res = await api.aiAgents().catch(() => null);
    if (!res) return;
    const norm = normalizeAgentsResp(res);
    set({
      agents: norm.agents,
      concurrency: norm.concurrency,
      activeTasks: norm.active,
      queuedTasks: norm.queued,
    });
  },

  scanAgents: async () => {
    set({ scanningAgents: true });
    try {
      const res = await api.scanAiAgents();
      const norm = normalizeAgentsResp(res);
      set({
        agents: norm.agents,
        concurrency: norm.concurrency,
        activeTasks: norm.active,
        queuedTasks: norm.queued,
        loaded: true,
      });
      return norm.agents;
    } finally {
      set({ scanningAgents: false });
    }
  },

  pullAgentModels: async (kind) => {
    const res = await api.fetchAiAgentModels(kind);
    const tiers = normalizeAgentModels(res?.models);
    set((s) => ({
      agents: s.agents.map((ag) =>
        ag.kind === kind || ag.id === `cli-${kind}`
          ? {
              ...ag,
              models: tiers.length > 0 ? tiers : ag.models,
              defaultModel: ag.defaultModel || tiers[0]?.id || "",
            }
          : ag,
      ),
    }));
    return tiers;
  },

  resetPool: async () => {
    const res = await api.resetAiPool();
    const norm = normalizeAgentsResp(res);
    set({
      agents: norm.agents,
      concurrency: norm.concurrency,
      activeTasks: norm.active,
      queuedTasks: norm.queued,
    });
  },

  saveProviders: async (payload) => {
    const res = await api.saveAiProviders(payload);
    get().applyProvidersResp(res);
    // 若显式修改了 chat 场景或全局默认，清理旧的临时覆盖以免界面展示滞后
    if (
      payload.defaultProvider !== undefined ||
      payload.defaultModel !== undefined ||
      payload.scenarios?.chatProvider !== undefined ||
      payload.scenarios?.chatModel !== undefined
    ) {
      set({ chatOverride: null });
    }
    return res;
  },

  switchChatModel: async (providerId, model) => {
    set({ chatOverride: { providerId, model } });
    try {
      const curScenarios = get().scenarios;
      const res = await api.saveAiProviders({
        scenarios: {
          ...curScenarios,
          chatProvider: providerId,
          chatModel: model,
        },
      });
      get().applyProvidersResp(res);
      set({ chatOverride: { providerId, model } });
    } catch {
      // 后端尚未就绪或离线时保留前端内存选择
    }
  },
}));

export function resolveProviderLabel(
  providerId: string,
  agents: AiAgentInfo[],
  providers: AiProviderItem[],
): string {
  if (!providerId) return "未指定";
  if (providerId.startsWith("cli-")) {
    const ag = agents.find((a) => a.id === providerId || `cli-${a.kind}` === providerId);
    return ag?.name || providerId.replace(/^cli-/, "");
  }
  const prov = providers.find((p) => p.id === providerId);
  return prov?.name || providerId;
}

export function isProviderReady(
  providerId: string,
  agents: AiAgentInfo[],
  providers: AiProviderItem[],
): boolean {
  if (!providerId) return false;
  if (providerId.startsWith("cli-")) {
    const ag = agents.find((a) => a.id === providerId || `cli-${a.kind}` === providerId);
    return Boolean(ag && ag.loginStatus !== "needsLogin");
  }
  const prov = providers.find((p) => p.id === providerId);
  return Boolean(prov && (prov.ready || prov.hasKey));
}

export function hasAnyAiAvailable(
  state: Pick<AiStoreState, "agents" | "providers">,
  legacyConfigured?: boolean,
): boolean {
  if (legacyConfigured) return true;
  if (state.agents.some((a) => a.loginStatus === "ready")) return true;
  if (state.providers.some((p) => p.ready || p.hasKey)) return true;
  return false;
}

export function resolveScenarioEngine(
  scenario: "default" | "chat" | "guide" | "cards",
  state: Pick<
    AiStoreState,
    "agents" | "providers" | "defaultProvider" | "defaultModel" | "scenarios" | "chatOverride"
  >,
): ResolvedEngine {
  const defProv = state.defaultProvider || "deepseek";
  const defModel = state.defaultModel || "";
  let pid = defProv;
  let mdl = defModel;
  let isExplicitOverride = false;

  if (scenario === "chat") {
    if (state.chatOverride?.providerId) {
      pid = state.chatOverride.providerId;
      mdl = state.chatOverride.model;
      isExplicitOverride = true;
    } else if (state.scenarios.chatProvider) {
      pid = state.scenarios.chatProvider;
      mdl = state.scenarios.chatModel || "";
    } else if (state.scenarios.chatModel) {
      mdl = state.scenarios.chatModel;
    }
  } else if (scenario === "guide") {
    if (state.scenarios.guideProvider) {
      pid = state.scenarios.guideProvider;
      mdl = state.scenarios.guideModel || "";
    } else if (state.scenarios.guideModel) {
      mdl = state.scenarios.guideModel;
    }
  } else if (scenario === "cards") {
    if (state.scenarios.cardsProvider) {
      pid = state.scenarios.cardsProvider;
      mdl = state.scenarios.cardsModel || "";
    } else if (state.scenarios.cardsModel) {
      mdl = state.scenarios.cardsModel;
    }
  }

  // 与后端 ResolveScenarioTarget 对齐：若场景指定了未就绪的服务商，而全局默认已就绪，则自动回退全局默认
  if (
    scenario !== "default" &&
    !isExplicitOverride &&
    pid !== defProv &&
    !isProviderReady(pid, state.agents, state.providers) &&
    isProviderReady(defProv, state.agents, state.providers)
  ) {
    pid = defProv;
    mdl = defModel;
  }

  const isAgent = pid.startsWith("cli-");
  const ag = isAgent ? state.agents.find((a) => a.id === pid || `cli-${a.kind}` === pid) : undefined;
  const prov = !isAgent ? state.providers.find((p) => p.id === pid) : undefined;

  const resolvedModel = mdl || ag?.defaultModel || prov?.model || "";
  const providerName = ag?.name || prov?.name || pid.replace(/^cli-/, "");
  const shortMdl = splitModelId(resolvedModel).shortName;
  const label = shortMdl && shortMdl !== "default" ? `${providerName} · ${shortMdl}` : providerName;
  const ready = isProviderReady(pid, state.agents, state.providers);

  return {
    providerId: pid,
    model: resolvedModel,
    providerName,
    label,
    isAgent,
    ready,
  };
}

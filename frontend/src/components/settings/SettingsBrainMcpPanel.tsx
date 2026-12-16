import React, { useEffect, useRef, useState } from "react";
import { Copy, Cpu, KeyRound, RefreshCw, ShieldCheck, Terminal } from "lucide-react";
import { useAppStore } from "../../stores/app";
import { Button } from "../common";
import "./settingsAi.css";
import "./brainPanels.css";

export interface BrainMcpToolInfo {
  name: string;
  description: string;
  inputSchema?: Record<string, unknown>;
}

/** 对应 docs/CONTRACT.md §4 GET /api/mcp/status */
export interface BrainMcpStatus {
  enabled: boolean;
  running: boolean;
  endpointUrl: string;
  tokenMasked: string;
  hasToken: boolean;
  tools: BrainMcpToolInfo[];
}

const TOOL_META: Record<string, { title: string; zhDesc: string; example: string }> = {
  search_library: {
    title: "搜索我的书房",
    zhDesc: "按关键词双语混合检索已缓存的课程讲稿、听书文稿、电子书与划重点。",
    example: "帮我查一下我买过的得到课里，有哪些老师谈过周期与资产配置。",
  },
  get_lesson: {
    title: "读取指定单讲全文",
    zhDesc: "按 kind 与 enid 获取某一讲的完整文稿与你的批注上下文（只读）。",
    example: "读一下刚才找到的那一讲原文，结合我的批注提炼 3 条行动建议。",
  },
  list_highlights: {
    title: "读取划重点与笔记",
    zhDesc: "按关键词或课程筛选列出你保存的划重点与个人批注。",
    example: "把我最近在得到里的划重点按主题整理成一份复习清单。",
  },
  get_connections: {
    title: "查找跨课无感关联",
    zhDesc: "给定一段文字或想法，从你的书房旧笔记与已学课程中找出相关脉络。",
    example: "我在写一份关于组织协作的方案，书房里有哪些旧笔记和讲稿值得参考？",
  },
  get_reading_memory: {
    title: "读取学习画像 MEMORY.md",
    zhDesc: "读取你在细品得到中维护的个人职业背景、关注领域与伴读偏好。",
    example: "结合我的 MEMORY.md，评估最近学的课里哪些最值得立刻落地。",
  },
};

export const DEFAULT_BRAIN_MCP_TOOLS: BrainMcpToolInfo[] = Object.entries(TOOL_META).map(
  ([name, meta]) => ({
    name,
    description: meta.zhDesc,
  }),
);

export interface SettingsBrainMcpPanelProps {
  /** GET /api/mcp/status */
  loadStatus?: () => Promise<BrainMcpStatus>;
  /** POST /api/mcp/toggle {enabled} */
  toggleEnabled?: (enabled: boolean) => Promise<BrainMcpStatus>;
  /** POST /api/mcp/token/reveal -> {token}（仅在点击复制配置时按需读取一次） */
  revealToken?: () => Promise<{ token: string } | string>;
  /** POST /api/mcp/token/rotate */
  rotateToken?: () => Promise<BrainMcpStatus>;
}

const FALLBACK_STATUS: BrainMcpStatus = {
  enabled: false,
  running: false,
  endpointUrl: "http://127.0.0.1:41937/mcp",
  tokenMasked: "••••••••••••",
  hasToken: false,
  tools: DEFAULT_BRAIN_MCP_TOOLS,
};

/**
 * 本地知识大脑 MCP Server 状态卡片（参考 Sip SettingsBrainMcpPanel）。
 * 仅监听 127.0.0.1，只读暴露个人书房知识给 Antigravity / Claude Code / Codex / Cursor。
 */
export function SettingsBrainMcpPanel({
  loadStatus,
  toggleEnabled,
  revealToken,
  rotateToken,
}: SettingsBrainMcpPanelProps = {}) {
  const toast = useAppStore((s) => s.toast);
  const [status, setStatus] = useState<BrainMcpStatus>(FALLBACK_STATUS);
  const [toggling, setToggling] = useState(false);
  const [copying, setCopying] = useState(false);
  const [rotating, setRotating] = useState(false);
  const [confirmRotate, setConfirmRotate] = useState(false);

  const loadStatusRef = useRef(loadStatus);
  loadStatusRef.current = loadStatus;

  useEffect(() => {
    if (!loadStatusRef.current) return;
    let alive = true;
    void loadStatusRef
      .current()
      .then((res) => {
        if (alive && res) setStatus(res);
      })
      .catch((err) => {
        if (alive) toast(`读取 MCP 状态失败：${(err as Error).message || "请求异常"}`, "error");
      });
    return () => {
      alive = false;
    };
  }, [toast]);

  const tools = status.tools && status.tools.length > 0 ? status.tools : DEFAULT_BRAIN_MCP_TOOLS;

  const copyText = async (value: string, label: string) => {
    try {
      await navigator.clipboard.writeText(value);
      toast(`已复制${label}`, "success");
    } catch {
      toast("复制失败，请检查剪贴板权限", "error");
    }
  };

  const resolveBearerToken = async (): Promise<string> => {
    if (!revealToken) return "<YOUR_LOCAL_MCP_TOKEN>";
    const res = await revealToken();
    return typeof res === "string" ? res : res.token;
  };

  const handleToggle = async () => {
    if (toggling) return;
    const next = !status.enabled;
    setToggling(true);
    try {
      if (toggleEnabled) {
        const updated = await toggleEnabled(next);
        setStatus(updated);
      } else {
        setStatus((prev) => ({ ...prev, enabled: next, running: next }));
      }
      toast(next ? "已开启本地知识大脑 MCP 服务" : "已关闭本地知识大脑 MCP 服务", "success");
    } catch (err) {
      toast(`切换 MCP 状态失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setToggling(false);
    }
  };

  const handleRotate = async () => {
    if (rotating) return;
    setRotating(true);
    try {
      if (rotateToken) {
        const updated = await rotateToken();
        setStatus(updated);
      }
      setConfirmRotate(false);
      toast("已轮换访问 Token，旧配置将立即失效", "success");
    } catch (err) {
      toast(`轮换 Token 失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setRotating(false);
    }
  };

  const handleCopyConfigJson = async () => {
    if (copying) return;
    setCopying(true);
    try {
      const bearer = await resolveBearerToken();
      const cfg = {
        mcpServers: {
          "dedao-sip-brain": {
            url: status.endpointUrl,
            headers: {
              Authorization: `Bearer ${bearer}`,
            },
          },
        },
      };
      await copyText(JSON.stringify(cfg, null, 2), " MCP 配置 JSON（通用格式）");
    } catch (err) {
      toast(`读取配置密钥失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setCopying(false);
    }
  };

  const handleCopyClaudeCmd = async () => {
    if (copying) return;
    setCopying(true);
    try {
      const bearer = await resolveBearerToken();
      const cmd = `claude mcp add --transport http dedao-sip-brain "${status.endpointUrl}" --header "Authorization: Bearer ${bearer}"`;
      await copyText(cmd, " Claude Code 接入命令");
    } catch (err) {
      toast(`读取配置密钥失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setCopying(false);
    }
  };

  return (
    <div className="dd-brain-stack" data-testid="settings-brain-mcp-panel">
      <div className="dd-ai-card">
        <div className="dd-ai-card-head">
          <div className="dd-ai-card-title-row">
            <Cpu size={14} style={{ color: "var(--accent)" }} />
            <span className="dd-ai-card-title">本地知识大脑 MCP Server</span>
            <span className="dd-ai-card-hint">
              · 让 Antigravity / Claude Code / Codex / Cursor 只读检索你的得到书房
            </span>
          </div>
          <span className="dd-brain-tag">
            {status.enabled ? (status.running ? "运行中 · 仅本机" : "待启动") : "已停用"}
          </span>
        </div>

        <div className="dd-brain-toggle-row">
          <div style={{ display: "flex", flexDirection: "column", gap: 2 }}>
            <span style={{ fontSize: 13, fontWeight: 500, color: "var(--ink)" }}>
              启用本机只读 MCP 接口
            </span>
            <span style={{ fontSize: 12, color: "var(--muted)" }}>
              仅绑定 127.0.0.1，需携带 Bearer Token 访问；不会对外网开放，也不写入得到账号。
            </span>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={status.enabled}
            disabled={toggling}
            onClick={() => void handleToggle()}
            className={`dd-brain-switch ${status.enabled ? "is-on" : ""}`}
            data-testid="mcp-enable-switch"
          >
            <span className="dd-brain-switch-thumb" />
          </button>
        </div>

        <div className="dd-brain-stack" style={{ gap: 8 }}>
          <div className="dd-brain-kv">
            <span className="dd-brain-kv-label">Endpoint 地址</span>
            <span className="dd-brain-kv-val" title={status.endpointUrl}>
              {status.endpointUrl}
            </span>
          </div>
          <div className="dd-brain-kv">
            <span className="dd-brain-kv-label" style={{ display: "inline-flex", alignItems: "center", gap: 5 }}>
              <KeyRound size={12} />
              访问 Token（已脱敏）
            </span>
            <span className="dd-brain-kv-val">{status.tokenMasked || "未生成"}</span>
          </div>
        </div>

        <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <Button
            variant="primary"
            size="sm"
            icon={<Copy size={13} />}
            loading={copying}
            disabled={!status.enabled}
            onClick={() => void handleCopyConfigJson()}
            data-testid="mcp-copy-json-btn"
          >
            复制 MCP 配置 JSON
          </Button>
          <Button
            variant="secondary"
            size="sm"
            icon={<Terminal size={13} />}
            loading={copying}
            disabled={!status.enabled}
            onClick={() => void handleCopyClaudeCmd()}
          >
            复制 Claude Code 命令
          </Button>

          {confirmRotate ? (
            <>
              <Button
                variant="danger"
                size="sm"
                loading={rotating}
                onClick={() => void handleRotate()}
              >
                确认轮换 Token
              </Button>
              <Button
                variant="ghost"
                size="sm"
                disabled={rotating}
                onClick={() => setConfirmRotate(false)}
              >
                取消
              </Button>
            </>
          ) : (
            <Button
              variant="ghost"
              size="sm"
              icon={<RefreshCw size={12} />}
              onClick={() => setConfirmRotate(true)}
              data-testid="mcp-rotate-token-btn"
            >
              轮换 Token
            </Button>
          )}
        </div>

        <div className="dd-brain-status-note" style={{ display: "flex", alignItems: "center", gap: 6 }}>
          <ShieldCheck size={14} style={{ color: "var(--accent)", flexShrink: 0 }} />
          <span>
            配置 JSON 适用于 Antigravity、Claude Code、Codex 与 Cursor，含本机访问密钥，请仅粘贴到本机配置文件，切勿提交到仓库或公开分享。
          </span>
        </div>
      </div>

      {/* 5 个只读工具说明 */}
      <div className="dd-ai-card">
        <div className="dd-ai-card-head">
          <div className="dd-ai-card-title-row">
            <span className="dd-ai-card-title">已暴露的只读工具（{tools.length}）</span>
            <span className="dd-ai-card-hint">· 连接后可直接这样向你的外部 Agent 提问</span>
          </div>
        </div>

        <div className="dd-brain-list">
          {tools.map((tool) => {
            const meta = TOOL_META[tool.name];
            return (
              <div key={tool.name} className="dd-brain-list-row">
                <div style={{ flex: 1, minWidth: 0, display: "flex", flexDirection: "column", gap: 4 }}>
                  <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 6 }}>
                    <span style={{ fontSize: 13, fontWeight: 600, color: "var(--ink)" }}>
                      {meta?.title || tool.name}
                    </span>
                    <span className="dd-brain-tag dd-brain-tag--mono">{tool.name}</span>
                  </div>
                  <div style={{ fontSize: 12, color: "var(--muted)", lineHeight: 1.5 }}>
                    {meta?.zhDesc || tool.description}
                  </div>
                  {meta?.example && (
                    <div style={{ fontSize: 11.5, color: "var(--ink)", opacity: 0.85, marginTop: 2 }}>
                      示例：「{meta.example}」
                    </div>
                  )}
                </div>
                {meta?.example && (
                  <Button
                    variant="ghost"
                    size="sm"
                    icon={<Copy size={12} />}
                    onClick={() => void copyText(meta.example, "示例提问")}
                  >
                    复制提问
                  </Button>
                )}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

import React, { useEffect, useState } from "react";
import { Copy, Feather, RotateCcw } from "lucide-react";
import { useAppStore } from "../../stores/app";
import { Button, Dialog } from "../common";
import "./brainPanels.css";

export const DEFAULT_AI_MEMORY_TEMPLATE = `# 我的学习画像（MEMORY.md）

## 职业与背景
- 角色：产品 / 技术 / 管理者（可替换为你的真实背景）
- 行业：互联网 / 消费 / 金融 / 制造

## 长期关注领域
- 宏观经济与产业周期
- 组织管理、沟通协作与决策方法
- AI 应用与个人知识体系构建

## 伴读口吻与输出偏好
- 先给核心结论与结构框架，再展开原讲细节与案例
- 多结合我的工作场景举可落地的反例与迁移建议
- 遇到关键概念时，顺手提示我之前学过的相关视角
`;

export interface AiMemoryPayload {
  content: string;
  updatedAt?: number;
  defaultTemplate?: string;
}

export interface AiMemoryDialogProps {
  open: boolean;
  onClose: () => void;
  /** 外部初始内容（未传 loadMemory 时生效） */
  initialContent?: string;
  /** 读取 MEMORY.md（接入阶段绑定 api.getAiMemory） */
  loadMemory?: () => Promise<string | AiMemoryPayload>;
  /** 保存 MEMORY.md（接入阶段绑定 api.saveAiMemory） */
  saveMemory?: (content: string) => Promise<string | AiMemoryPayload | void>;
}

function unwrapContent(res: string | AiMemoryPayload | void): string {
  if (typeof res === "string") return res;
  if (res && typeof res.content === "string") return res.content;
  return "";
}

/**
 * AI 阅读记忆（MEMORY.md）透明 Markdown 编辑器弹窗。
 * 参考 Sip AiMemoryDialog：纯文本透明编辑，支持填入示例模板、复制与持久化保存。
 */
export function AiMemoryDialog({
  open,
  onClose,
  initialContent = "",
  loadMemory,
  saveMemory,
}: AiMemoryDialogProps) {
  const toast = useAppStore((s) => s.toast);
  const [draft, setDraft] = useState(initialContent);
  const [template, setTemplate] = useState(DEFAULT_AI_MEMORY_TEMPLATE);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    if (!loadMemory) {
      setDraft(initialContent);
      return;
    }
    setLoading(true);
    void loadMemory()
      .then((res) => {
        if (!alive) return;
        setDraft(unwrapContent(res));
        if (typeof res !== "string" && res?.defaultTemplate) {
          setTemplate(res.defaultTemplate);
        }
      })
      .catch((err) => {
        if (alive) {
          toast(`读取阅读记忆失败：${(err as Error).message || "请求异常"}`, "error");
        }
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [open, initialContent, loadMemory, toast]);

  const handleCopy = async () => {
    if (!draft.trim()) return;
    try {
      await navigator.clipboard.writeText(draft);
      toast("已复制 MEMORY.md 内容", "success");
    } catch {
      toast("复制失败，请手动选中复制", "error");
    }
  };

  const handleSave = async () => {
    if (saving) return;
    setSaving(true);
    try {
      if (saveMemory) {
        await saveMemory(draft);
      }
      toast(draft.trim() ? "已保存 AI 阅读记忆" : "已清空并停用长期记忆注入", "success");
      onClose();
    } catch (err) {
      toast(`保存阅读记忆失败：${(err as Error).message || "请求异常"}`, "error");
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      busy={saving}
      width={620}
      title={
        <span style={{ display: "inline-flex", alignItems: "center", gap: 7 }}>
          <Feather size={15} style={{ color: "var(--accent)" }} />
          <span>AI 阅读记忆（MEMORY.md）</span>
        </span>
      }
      subtitle="用纯 Markdown 写下你的职业背景、关注领域与伴读口吻，所有精读、费曼考考我与跨书房追问都会自动遵循。"
      footer={
        <>
          <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
            <Button
              variant="ghost"
              size="sm"
              icon={<RotateCcw size={13} />}
              disabled={saving || loading}
              onClick={() => setDraft(template)}
            >
              填入示例模板
            </Button>
            <Button
              variant="ghost"
              size="sm"
              icon={<Copy size={13} />}
              disabled={!draft.trim() || loading}
              onClick={() => void handleCopy()}
            >
              复制
            </Button>
          </div>
          <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
            <Button variant="ghost" size="sm" disabled={saving} onClick={onClose}>
              取消
            </Button>
            <Button
              variant="primary"
              size="sm"
              loading={saving}
              disabled={loading}
              onClick={() => void handleSave()}
              data-testid="ai-memory-save-btn"
            >
              {saving ? "保存中…" : "保存"}
            </Button>
          </div>
        </>
      }
    >
      <div data-testid="ai-memory-dialog">
        <textarea
          className="dd-brain-textarea"
          data-testid="ai-memory-input"
          value={draft}
          disabled={loading || saving}
          onChange={(e) => setDraft(e.target.value)}
          placeholder={loading ? "正在读取 MEMORY.md…" : DEFAULT_AI_MEMORY_TEMPLATE}
          rows={13}
        />
        <div className="dd-brain-meta-bar">
          <span>纯文本持久化在本机数据目录中，留空即停用长期记忆注入。</span>
          <span style={{ fontFamily: "var(--font-mono)" }}>{draft.trim().length} 字</span>
        </div>
      </div>
    </Dialog>
  );
}

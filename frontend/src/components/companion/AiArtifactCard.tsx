import React, { useState } from "react";
import {
  ChevronDown,
  ChevronRight,
  Code2,
  Eye,
  FileCode2,
  GitBranch,
  Globe,
  Image as ImageIcon,
  Maximize2,
  Network,
  Shapes,
} from "lucide-react";
import type { AiArtifactKind, ParsedAiArtifact } from "../../utils/aiArtifacts";
import { useAppStore } from "../../stores/app";
import { Button } from "../common";
import {
  AiArtifactModal,
  ARTIFACT_KIND_LABELS,
  ArtifactPreviewBody,
  exportArtifactAsHtml,
  exportArtifactAsPng,
} from "./AiArtifactModal";
import "./aiArtifacts.css";

export interface AiArtifactCardProps {
  artifact: ParsedAiArtifact;
  /** 点击思维导图节点上的 [mm:ss] 时间戳时触发，用于跳转原声播放进度 */
  onSeekAudio?: (seconds: number) => void;
  /** 默认是否折叠，默认 false */
  defaultCollapsed?: boolean;
  /** 自定义提示回调（未传则使用全局 toast） */
  onNotify?: (message: string, kind?: "info" | "success" | "error") => void;
}

function KindIcon({ kind }: { kind: AiArtifactKind }) {
  switch (kind) {
    case "mindmap":
      return <Network size={13} style={{ color: "var(--accent)", flexShrink: 0 }} />;
    case "mermaid":
      return <GitBranch size={13} style={{ color: "var(--accent)", flexShrink: 0 }} />;
    case "svg":
      return <Shapes size={13} style={{ color: "var(--accent)", flexShrink: 0 }} />;
    case "html":
      return <Globe size={13} style={{ color: "var(--accent)", flexShrink: 0 }} />;
  }
}

/**
 * AI 伴读内联交互 Artifact 卡片：
 * - 思维导图 SVG 渲染（节点 [mm:ss] 点击回调 onSeekAudio）
 * - Mermaid 源码/渲染降级视图
 * - 安全过滤后的 SVG 内联渲染
 * - 沙盒 iframe（sandbox="allow-scripts"）HTML 预览
 * - 折叠/展开、全屏画布弹窗、一键导出独立 HTML / PNG
 */
export function AiArtifactCard({
  artifact,
  onSeekAudio,
  defaultCollapsed = false,
  onNotify,
}: AiArtifactCardProps) {
  const toast = useAppStore((s) => s.toast);
  const notify = onNotify ?? toast;

  const [collapsed, setCollapsed] = useState(defaultCollapsed);
  const [showSource, setShowSource] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [exportingPng, setExportingPng] = useState(false);

  const handleExportHtml = () => {
    try {
      exportArtifactAsHtml(artifact);
      notify("已导出独立 HTML 文件", "success");
    } catch (e) {
      notify((e as Error).message || "导出 HTML 失败", "error");
    }
  };

  const handleExportPng = async () => {
    setExportingPng(true);
    try {
      await exportArtifactAsPng(artifact);
      notify("已导出高清 PNG 图片", "success");
    } catch (e) {
      notify((e as Error).message || "导出 PNG 失败", "error");
    } finally {
      setExportingPng(false);
    }
  };

  return (
    <>
      <div
        className={`dd-art-card ${collapsed ? "is-collapsed" : ""}`}
        data-testid={`ai-artifact-card-${artifact.kind}`}
      >
        <div className="dd-art-head">
          <div className="dd-art-head-left">
            <button
              type="button"
              className="dd-art-collapse-btn"
              aria-label={collapsed ? "展开卡片" : "折叠卡片"}
              aria-expanded={!collapsed}
              data-testid="artifact-toggle-collapse"
              onClick={() => setCollapsed((v) => !v)}
            >
              {collapsed ? <ChevronRight size={14} /> : <ChevronDown size={14} />}
            </button>
            <KindIcon kind={artifact.kind} />
            <span className="dd-art-title" title={artifact.title}>
              {artifact.title}
            </span>
            <span className="dd-art-kind-tag">{ARTIFACT_KIND_LABELS[artifact.kind]}</span>
            {!artifact.complete && <span className="dd-art-streaming">生成中…</span>}
          </div>

          <div className="dd-art-actions">
            <Button
              size="sm"
              variant="ghost"
              title={showSource ? "切回可视化预览" : "查看源码"}
              icon={showSource ? <Eye size={12} /> : <Code2 size={12} />}
              data-testid="artifact-toggle-source"
              onClick={() => {
                setCollapsed(false);
                setShowSource((v) => !v);
              }}
            >
              {showSource ? "预览" : "源码"}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              title="导出独立 HTML"
              icon={<FileCode2 size={12} />}
              data-testid="artifact-export-html"
              onClick={handleExportHtml}
            />
            <Button
              size="sm"
              variant="ghost"
              title="导出 PNG 图片"
              loading={exportingPng}
              icon={<ImageIcon size={12} />}
              data-testid="artifact-export-png"
              onClick={() => void handleExportPng()}
            />
            <Button
              size="sm"
              variant="secondary"
              title="全屏画布预览"
              icon={<Maximize2 size={12} />}
              data-testid="artifact-open-modal"
              onClick={() => setModalOpen(true)}
            >
              画布
            </Button>
          </div>
        </div>

        {!collapsed && (
          <div className={`dd-art-body ${artifact.kind === "html" && !showSource ? "dd-art-body--iframe" : ""}`}>
            <ArtifactPreviewBody
              artifact={artifact}
              showSource={showSource}
              onSeekAudio={onSeekAudio}
            />
          </div>
        )}
      </div>

      <AiArtifactModal
        open={modalOpen}
        artifact={artifact}
        onClose={() => setModalOpen(false)}
        onSeekAudio={onSeekAudio}
        onNotify={notify}
      />
    </>
  );
}

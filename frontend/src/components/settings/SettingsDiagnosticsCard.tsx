import React, { useMemo, useRef, useState } from "react";
import { Check, Copy, Play, Stethoscope } from "lucide-react";
import {
  sipApi,
  type DiagnosticCheck,
  type DiagnosticsReport,
  type DiagnosticStatus,
} from "../../api/sipApi";
import { useAppStore } from "../../stores/app";
import { Button } from "../common";
import "./settingsAi.css";
import "./diagnostics.css";

export interface SettingsDiagnosticsCardProps {
  runDiagnostics?: () => Promise<DiagnosticsReport>;
}

const STATUS_LABELS: Record<DiagnosticStatus, string> = {
  ok: "正常",
  warn: "提醒",
  error: "异常",
};

function buildFallbackMarkdown(report: DiagnosticsReport): string {
  const ts = report.generatedAt ? new Date(report.generatedAt * 1000).toISOString() : new Date().toISOString();
  const lines = [
    "# 细品得到 · 本地体检报告（已脱敏）",
    "",
    `- 生成时间：${ts}`,
    `- 运行环境：${report.os || "unknown"} / ${report.arch || "unknown"}`,
    "",
    ...report.checks.map(
      (c) =>
        `- [${c.status.toUpperCase()}] **${c.category || "综合"} · ${c.name}**：${c.summary}${c.detail ? `（${c.detail}）` : ""}`,
    ),
  ];
  return lines.join("\n");
}

function formatDiagTime(unixSec?: number): string {
  if (!unixSec) return "";
  const ms = unixSec > 1e12 ? unixSec : unixSec * 1000;
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => (n < 10 ? `0${n}` : `${n}`);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/**
 * 「本地体检（Doctor）」设置卡：
 * - 一键运行全站体检（DB / 登录态 / AI / 向量 / MCP / 视频环境 / 云同步）
 * - 分类展示 ok / warn / error 状态项
 * - 一键复制脱敏 Markdown 体检报告
 */
export function SettingsDiagnosticsCard({ runDiagnostics }: SettingsDiagnosticsCardProps = {}) {
  const toast = useAppStore((s) => s.toast);
  const fnRef = useRef(runDiagnostics);
  fnRef.current = runDiagnostics;

  const [report, setReport] = useState<DiagnosticsReport | null>(null);
  const [running, setRunning] = useState(false);
  const [copied, setCopied] = useState(false);

  const handleRun = async () => {
    setRunning(true);
    setCopied(false);
    try {
      const res = await (fnRef.current ?? sipApi.getDiagnostics)();
      setReport(res);
      toast("本地体检已完成", "success");
    } catch (e) {
      toast((e as Error).message || "运行体检失败", "error");
    } finally {
      setRunning(false);
    }
  };

  const handleCopyReport = async () => {
    if (!report) return;
    const md = report.markdown?.trim() || buildFallbackMarkdown(report);
    try {
      await navigator.clipboard.writeText(md);
      setCopied(true);
      toast("已复制脱敏 Markdown 体检报告", "success");
      setTimeout(() => setCopied(false), 2000);
    } catch {
      toast("复制失败，请检查剪贴板权限", "error");
    }
  };

  const counts = useMemo(() => {
    const c = { ok: 0, warn: 0, error: 0 };
    if (!report) return c;
    for (const item of report.checks) {
      if (item.status === "ok" || item.status === "warn" || item.status === "error") {
        c[item.status] += 1;
      }
    }
    return c;
  }, [report]);

  const grouped = useMemo(() => {
    if (!report) return [];
    const map = new Map<string, DiagnosticCheck[]>();
    for (const item of report.checks) {
      const cat = item.category || "综合";
      const list = map.get(cat);
      if (list) list.push(item);
      else map.set(cat, [item]);
    }
    return Array.from(map.entries());
  }, [report]);

  return (
    <div className="dd-ai-card" data-testid="settings-diagnostics-card">
      <div className="dd-ai-card-head">
        <div className="dd-ai-card-title-row">
          <Stethoscope size={14} style={{ color: "var(--accent)" }} />
          <span className="dd-ai-card-title">本地体检（Doctor）</span>
          <span className="dd-ai-card-hint">
            · 检查数据库、登录态、AI 服务、向量检索、MCP、视频环境与云同步
          </span>
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          {report && (
            <Button
              size="sm"
              variant="secondary"
              icon={copied ? <Check size={12} /> : <Copy size={12} />}
              onClick={() => void handleCopyReport()}
              data-testid="diagnostics-copy-btn"
            >
              {copied ? "已复制报告" : "复制脱敏报告"}
            </Button>
          )}
          <Button
            size="sm"
            variant="primary"
            loading={running}
            icon={<Play size={11} />}
            onClick={() => void handleRun()}
            data-testid="diagnostics-run-btn"
          >
            {report ? "重新体检" : "一键体检"}
          </Button>
        </div>
      </div>

      {!report ? (
        <div className="dd-doc-empty" data-testid="diagnostics-empty">
          点击「一键体检」快速排查本机运行环境，生成的报告自动隐藏 Cookie、API Key 与同步密码，可直接用于反馈排查。
        </div>
      ) : (
        <>
          <div className="dd-doc-summary" data-testid="diagnostics-summary">
            <div className="dd-doc-counts">
              <span className="dd-doc-count-item">
                <span className="dd-doc-dot" /> 正常 {counts.ok}
              </span>
              <span className="dd-doc-count-item" style={{ color: counts.warn > 0 ? "var(--accent)" : undefined }}>
                <span className="dd-doc-dot" style={{ background: "var(--accent)" }} /> 提醒 {counts.warn}
              </span>
              <span className="dd-doc-count-item" style={{ color: counts.error > 0 ? "var(--danger)" : undefined }}>
                <span className="dd-doc-dot" style={{ background: "var(--danger)" }} /> 异常 {counts.error}
              </span>
            </div>
            <span className="dd-doc-meta">
              {[report.os, report.arch].filter(Boolean).join("/")}
              {report.generatedAt ? ` · ${formatDiagTime(report.generatedAt)}` : ""}
            </span>
          </div>

          <div className="dd-doc-groups" data-testid="diagnostics-groups">
            {grouped.map(([category, checks]) => (
              <div key={category} className="dd-doc-group">
                <div className="dd-doc-group-title">{category}</div>
                {checks.map((item) => (
                  <div
                    key={item.id || `${category}-${item.name}`}
                    className="dd-doc-row"
                    data-testid={`diagnostic-check-${item.id}`}
                  >
                    <div className="dd-doc-row-main">
                      <div className="dd-doc-row-name">{item.name}</div>
                      <div className="dd-doc-row-summary">{item.summary}</div>
                      {item.detail && <div className="dd-doc-row-detail">{item.detail}</div>}
                    </div>
                    <span className={`dd-doc-badge is-${item.status}`}>
                      <span className="dd-doc-dot" aria-hidden />
                      {STATUS_LABELS[item.status] || item.status}
                    </span>
                  </div>
                ))}
              </div>
            ))}
          </div>
        </>
      )}
    </div>
  );
}

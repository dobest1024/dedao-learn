import React, { useCallback, useEffect, useState } from "react";
import { ArchiveRestore } from "lucide-react";
import { api, type LegacyDataCounts, type LegacyDataInfo } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { Button, Dialog } from "../common";

function formatLegacyCounts(c: LegacyDataCounts): string {
  const parts: string[] = [];
  if (c.highlights > 0) parts.push(`${c.highlights} 条划线`);
  if (c.reviewCards > 0) parts.push(`${c.reviewCards} 张复习卡`);
  if (c.actionItems > 0) parts.push(`${c.actionItems} 条行动`);
  if (c.studyPulses > 0) parts.push(`${c.studyPulses} 条学习记录`);
  if (c.topics > 0) parts.push(`${c.topics} 个专题`);
  if (c.mentalModels > 0) parts.push(`${c.mentalModels} 个思维模型`);
  if (c.aiThreads > 0) parts.push(`${c.aiThreads} 段 AI 对话`);
  if (c.activities > 0) parts.push(`${c.activities} 条活动`);
  if (c.articleProgress > 0) parts.push(`${c.articleProgress} 讲进度`);
  if (c.productProgress > 0) parts.push(`${c.productProgress} 门课进度`);
  if (c.hasMemory) parts.push("AI 阅读记忆");
  return parts.length > 0 ? parts.join("、") : "旧版学习数据";
}

export interface LegacyClaimBannerProps {
  compact?: boolean;
  onClaimed?: () => void;
}

/**
 * 单人旧版数据库认领提示条：仅在登录且检测到可认领旧数据时静默显示。
 * 点击「备份并认领」需经确认对话框，后端会先备份再认领到当前账号。
 */
export function LegacyClaimBanner({ compact = false, onClaimed }: LegacyClaimBannerProps) {
  const loggedIn = useAppStore((s) => s.loggedIn);
  const uid = useAppStore((s) => s.user?.uidHazy);
  const bumpLibrary = useAppStore((s) => s.bumpLibrary);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);
  const refreshLibraryCounts = useAppStore((s) => s.refreshLibraryCounts);
  const toast = useAppStore((s) => s.toast);

  const [legacy, setLegacy] = useState<LegacyDataInfo | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [claiming, setClaiming] = useState(false);

  const loadLegacy = useCallback(async () => {
    if (!loggedIn) {
      setLegacy(null);
      return;
    }
    try {
      const info = await api.legacyData();
      setLegacy(info);
    } catch {
      setLegacy(null);
    }
  }, [loggedIn]);

  useEffect(() => {
    void loadLegacy();
  }, [loadLegacy, uid]);

  if (!loggedIn || !legacy?.hasLegacy || !legacy?.canClaim) {
    return null;
  }

  const summary = formatLegacyCounts(legacy.counts);

  const handleConfirmClaim = async () => {
    if (claiming) return;
    setClaiming(true);
    try {
      const res = await api.claimLegacyData();
      setLegacy(null);
      setConfirmOpen(false);
      toast(
        res?.backupPath
          ? `已认领旧版学习数据（备份：${res.backupPath}）`
          : "已备份并认领旧版学习数据",
        "success",
      );
      bumpHighlights();
      bumpLibrary();
      await refreshLibraryCounts(false);
      onClaimed?.();
    } catch (e) {
      toast((e as Error).message || "认领旧版学习数据失败", "error");
    } finally {
      setClaiming(false);
    }
  };

  return (
    <>
      <section
        data-testid="legacy-claim-banner"
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          gap: 12,
          flexWrap: "wrap",
          padding: compact ? "10px 12px" : "12px 16px",
          borderRadius: compact ? 8 : 10,
          background: "var(--list)",
          border: "1px solid var(--border)",
        }}
      >
        <div style={{ display: "flex", alignItems: "flex-start", gap: 10, minWidth: 0, flex: 1 }}>
          <ArchiveRestore
            size={15}
            style={{ color: "var(--accent)", flexShrink: 0, marginTop: 2 }}
          />
          <div style={{ minWidth: 0 }}>
            <div style={{ fontSize: 13, fontWeight: 600, color: "var(--ink)" }}>
              发现可认领的旧版学习数据
            </div>
            <div style={{ fontSize: 12, color: "var(--muted)", marginTop: 2, lineHeight: 1.55 }}>
              本地检测到未归属账号的历史数据（{summary}）。确认后会先自动备份再归入当前账号。
            </div>
          </div>
        </div>
        <Button
          variant="secondary"
          size="sm"
          data-testid="legacy-claim-open-btn"
          onClick={() => setConfirmOpen(true)}
        >
          备份并认领
        </Button>
      </section>

      <Dialog
        open={confirmOpen}
        onClose={() => !claiming && setConfirmOpen(false)}
        title="备份并认领旧版学习数据"
        width={460}
        busy={claiming}
        footer={
          <>
            <Button
              variant="secondary"
              size="sm"
              disabled={claiming}
              onClick={() => setConfirmOpen(false)}
            >
              取消
            </Button>
            <Button
              variant="primary"
              size="sm"
              loading={claiming}
              data-testid="legacy-claim-confirm-btn"
              onClick={() => void handleConfirmClaim()}
            >
              确认备份并认领
            </Button>
          </>
        }
      >
        <div style={{ display: "flex", flexDirection: "column", gap: 10, fontSize: 13, lineHeight: 1.7, color: "var(--ink)" }}>
          <p style={{ margin: 0 }}>
            此操作仅适用于<strong>单人使用的旧版数据库</strong>（账号隔离升级前产生的未归属数据）。如果这台设备曾登录过多个不同得到账号，请勿误认领到错误账号。
          </p>
          <p style={{ margin: 0, color: "var(--muted)" }}>
            点击确认后，系统会<strong>先创建本地数据库备份文件</strong>，再将以下数据归属到当前登录账号：
          </p>
          <div
            style={{
              padding: "10px 12px",
              borderRadius: 8,
              background: "var(--list)",
              border: "1px solid var(--border)",
              fontSize: 12.5,
              color: "var(--ink)",
            }}
          >
            {summary}
          </div>
        </div>
      </Dialog>
    </>
  );
}

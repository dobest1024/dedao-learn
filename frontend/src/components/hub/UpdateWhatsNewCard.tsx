import React, { useEffect, useState } from "react";
import { Sparkles, X } from "lucide-react";
import {
  getWhatsNewForVersion,
  hasUnreadWhatsNew,
  markWhatsNewSeen,
  type StorageLike,
  type WhatsNewRelease,
} from "../../utils/whatsNew";
import { Button } from "../common";
import "./whatsNew.css";

export interface UpdateWhatsNewCardProps {
  /** 当前应用版本号（未传则使用 LATEST_WHATS_NEW.version） */
  currentVersion?: string;
  /** 可选自定义展示数据（默认按 currentVersion 查找） */
  release?: WhatsNewRelease;
  /** 强制展示（例如从设置/帮助手动回看更新亮点） */
  forceOpen?: boolean;
  /** 覆盖存储实现（便于单测） */
  storage?: StorageLike | null;
  onDismiss?: (version: string) => void;
}

/**
 * 右下角非模态版本更新亮点卡片：
 * - 不遮挡阅读与操作，首次遇到新版本时轻柔提示
 * - 点击「知道了」或关闭按钮后在 localStorage 记住已读版本，不再重复打扰
 */
export function UpdateWhatsNewCard({
  currentVersion,
  release,
  forceOpen = false,
  storage,
  onDismiss,
}: UpdateWhatsNewCardProps = {}) {
  const activeRelease = release ?? getWhatsNewForVersion(currentVersion);
  const versionKey = currentVersion || activeRelease.version;

  const [visible, setVisible] = useState<boolean>(() =>
    forceOpen ? true : hasUnreadWhatsNew(versionKey, storage),
  );
  const [expanded, setExpanded] = useState(false);

  useEffect(() => {
    if (forceOpen) {
      setVisible(true);
    } else {
      setVisible(hasUnreadWhatsNew(versionKey, storage));
    }
  }, [forceOpen, versionKey, storage]);

  if (!visible) return null;

  const shownItems = expanded ? activeRelease.items : activeRelease.items.slice(0, 3);
  const hasMore = activeRelease.items.length > 3;

  const handleDismiss = () => {
    markWhatsNewSeen(versionKey, storage);
    setVisible(false);
    onDismiss?.(versionKey);
  };

  return (
    <aside
      className="dd-wn-card"
      role="region"
      aria-label="版本更新亮点"
      data-testid="update-whats-new-card"
    >
      <div className="dd-wn-head">
        <div className="dd-wn-head-text">
          <span className="dd-wn-kicker">
            <Sparkles size={12} />
            <span>版本更新亮点</span>
            <span className="dd-wn-version">v{activeRelease.version}</span>
          </span>
          <div className="dd-wn-title">{activeRelease.headline}</div>
        </div>
        <Button
          size="icon"
          variant="ghost"
          aria-label="关闭更新提示"
          icon={<X size={14} />}
          onClick={handleDismiss}
          data-testid="whats-new-close-btn"
        />
      </div>

      <div className="dd-wn-body">
        <p className="dd-wn-summary">{activeRelease.summary}</p>
        <ul className="dd-wn-list">
          {shownItems.map((item) => (
            <li key={item.title} className="dd-wn-item">
              <span className="dd-wn-item-title">{item.title}</span>
              <span className="dd-wn-item-desc">{item.description}</span>
            </li>
          ))}
        </ul>
      </div>

      <div className="dd-wn-foot">
        {hasMore ? (
          <Button
            size="sm"
            variant="ghost"
            onClick={() => setExpanded((v) => !v)}
            data-testid="whats-new-toggle-more"
          >
            {expanded ? "收起" : `展开全部 (${activeRelease.items.length})`}
          </Button>
        ) : (
          <span style={{ fontSize: 11.5, color: "var(--muted)" }}>{activeRelease.date}</span>
        )}
        <Button
          size="sm"
          variant="primary"
          onClick={handleDismiss}
          data-testid="whats-new-ack-btn"
        >
          知道了
        </Button>
      </div>
    </aside>
  );
}

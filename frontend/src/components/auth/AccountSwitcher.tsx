import React, { useState } from "react";
import { Check, LogIn, LogOut, Plus, UserCheck } from "lucide-react";
import { api, imgUrl } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { Button, Popover } from "../common";

export interface AccountSwitcherProps {
  collapsed?: boolean;
}

/**
 * 侧栏底部账号胶囊与弹出切换器：
 * - 未登录时显示醒目温润的「登录同步已购」按钮，点击唤起全局登录弹窗；
 * - 已登录时支持多账号切换、新增登录账号、退出登录。
 */
export function AccountSwitcher({ collapsed = false }: AccountSwitcherProps) {
  const loggedIn = useAppStore((s) => s.loggedIn);
  const user = useAppStore((s) => s.user);
  const accounts = useAppStore((s) => s.accounts);
  const refreshAuth = useAppStore((s) => s.refreshAuth);
  const bumpLibrary = useAppStore((s) => s.bumpLibrary);
  const setLoginModalOpen = useAppStore((s) => s.setLoginModalOpen);
  const toast = useAppStore((s) => s.toast);

  const [busyUid, setBusyUid] = useState<string | null>(null);

  if (!loggedIn) {
    if (collapsed) {
      return (
        <button
          type="button"
          data-testid="sidebar-login-btn"
          title="登录同步已购"
          onClick={() => setLoginModalOpen(true)}
          className="sip-btn sip-btn--secondary sip-btn--icon"
          style={{ width: 34, height: 34, borderRadius: 9, color: "var(--accent)" }}
        >
          <LogIn size={15} />
        </button>
      );
    }

    return (
      <button
        type="button"
        data-testid="sidebar-login-btn"
        onClick={() => setLoginModalOpen(true)}
        style={{
          width: "100%",
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          gap: 8,
          padding: "7px 10px",
          borderRadius: 8,
          background: "var(--paper)",
          border: "1px solid var(--border)",
          color: "var(--ink)",
          textAlign: "left",
        }}
      >
        <span style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0 }}>
          <span
            style={{
              width: 24,
              height: 24,
              borderRadius: "50%",
              background: "var(--list)",
              border: "1px solid var(--border)",
              display: "inline-flex",
              alignItems: "center",
              justifyContent: "center",
              color: "var(--accent)",
              flexShrink: 0,
            }}
          >
            <LogIn size={12.5} />
          </span>
          <span style={{ minWidth: 0 }}>
            <span style={{ display: "block", fontSize: 12.5, fontWeight: 600, color: "var(--ink)" }}>
              登录同步已购
            </span>
            <span style={{ display: "block", fontSize: 10.5, color: "var(--muted)" }}>
              本机导入 · 扫码 · Cookie
            </span>
          </span>
        </span>
      </button>
    );
  }

  const displayName = user?.nickname || accounts.find((a) => a.active)?.name || "已登录账号";
  const avatar = user?.avatar || accounts.find((a) => a.active)?.avatar || "";

  const handleSwitch = async (uidHazy: string, close: () => void) => {
    setBusyUid(uidHazy);
    try {
      await api.switchAccount(uidHazy);
      await refreshAuth();
      bumpLibrary();
      toast("已切换账号", "success");
      close();
    } catch (e) {
      toast((e as Error).message || "切换账号失败", "error");
    } finally {
      setBusyUid(null);
    }
  };

  const handleLogout = async (close: () => void) => {
    try {
      await api.logout();
      await refreshAuth();
      toast("已退出登录");
      close();
    } catch (e) {
      toast((e as Error).message || "退出失败", "error");
    }
  };

  const avatarNode = avatar ? (
    <img
      src={imgUrl(avatar)}
      alt={displayName}
      style={{ width: 24, height: 24, borderRadius: "50%", objectFit: "cover", flexShrink: 0 }}
    />
  ) : (
    <span
      style={{
        width: 24,
        height: 24,
        borderRadius: "50%",
        background: "var(--paper)",
        border: "1px solid var(--border)",
        display: "inline-flex",
        alignItems: "center",
        justifyContent: "center",
        fontSize: 11.5,
        fontWeight: 600,
        color: "var(--ink)",
        flexShrink: 0,
      }}
    >
      {displayName.slice(0, 1)}
    </span>
  );

  return (
    <>
      <Popover
        side="top"
        align="start"
        width={248}
        trigger={
          collapsed ? (
            <button
              type="button"
              title={`账号：${displayName}`}
              className="sip-btn sip-btn--ghost sip-btn--icon"
              style={{ width: 34, height: 34, borderRadius: 9 }}
            >
              {avatarNode}
            </button>
          ) : (
            <button
              type="button"
              style={{
                width: "100%",
                display: "flex",
                alignItems: "center",
                justifyContent: "space-between",
                gap: 8,
                padding: "6px 8px",
                borderRadius: 8,
                background: "transparent",
                color: "var(--ink)",
                textAlign: "left",
              }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--list)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
            >
              <span style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0 }}>
                {avatarNode}
                <span style={{ minWidth: 0 }}>
                  <span
                    style={{
                      display: "block",
                      fontSize: 12.5,
                      fontWeight: 500,
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                  >
                    {displayName}
                  </span>
                  {user && user.studySerialDays > 0 && (
                    <span style={{ display: "block", fontSize: 11, color: "var(--muted)" }}>
                      连续学习 {user.studySerialDays} 天
                    </span>
                  )}
                </span>
              </span>
              <UserCheck size={13} style={{ color: "var(--muted)", flexShrink: 0 }} />
            </button>
          )
        }
      >
        {(close) => (
          <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
            <div style={{ fontSize: 11.5, fontWeight: 600, color: "var(--muted)", padding: "2px 4px" }}>
              已登录账号
            </div>
            {accounts.map((acc) => (
              <button
                key={acc.uidHazy}
                type="button"
                disabled={acc.active || busyUid !== null}
                onClick={() => void handleSwitch(acc.uidHazy, close)}
                style={{
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  gap: 8,
                  padding: "7px 8px",
                  borderRadius: 6,
                  background: acc.active ? "var(--card)" : "transparent",
                  color: "var(--ink)",
                  opacity: busyUid && busyUid !== acc.uidHazy ? 0.5 : 1,
                }}
              >
                <span
                  style={{
                    fontSize: 12.5,
                    fontWeight: acc.active ? 600 : 400,
                    overflow: "hidden",
                    textOverflow: "ellipsis",
                    whiteSpace: "nowrap",
                  }}
                >
                  {acc.name || acc.uidHazy}
                </span>
                {acc.active && <Check size={13} style={{ color: "var(--accent-dot)", flexShrink: 0 }} />}
              </button>
            ))}

            <div style={{ height: 1, background: "var(--border)", margin: "2px 0" }} />

            <Button
              variant="ghost"
              size="sm"
              icon={<Plus size={13} />}
              style={{ justifyContent: "flex-start" }}
              onClick={() => {
                close();
                setLoginModalOpen(true);
              }}
            >
              添加 / 导入其他账号
            </Button>

            <Button
              variant="ghost"
              size="sm"
              icon={<LogOut size={13} />}
              style={{ justifyContent: "flex-start", color: "#B91C1C" }}
              onClick={() => void handleLogout(close)}
            >
              退出当前账号
            </Button>
          </div>
        )}
      </Popover>
    </>
  );
}

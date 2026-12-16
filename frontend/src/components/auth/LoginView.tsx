import React, { useCallback, useEffect, useRef, useState } from "react";
import { ArrowLeft, Cookie, QrCode, RefreshCw, ShieldCheck } from "lucide-react";
import { api, type QrSession } from "../../api/client";
import { detectWailsHost, useAppStore } from "../../stores/app";
import { SIP_THEMES } from "../../theme/tokens";
import { Button, Spinner } from "../common";

export interface LoginPanelProps {
  /** 作为弹窗嵌入（添加新账号）时隐藏外层全屏顶栏 */
  embedded?: boolean;
  onSuccess?: () => void;
}

type LoginTab = "qrcode" | "cookie";

/**
 * 登录面板：支持扫码登录（默认激活，2 秒轮询）与 Cookie 登录。
 * 严格遵守红线：绝不打印或持久化明文 Cookie，提交后立即清空输入内存。
 */
export function LoginPanel({ embedded = false, onSuccess }: LoginPanelProps) {
  const refreshAuth = useAppStore((s) => s.refreshAuth);
  const toast = useAppStore((s) => s.toast);

  const [tab, setTab] = useState<LoginTab>("qrcode");

  // 扫码登录
  const [qr, setQr] = useState<QrSession | null>(null);
  const [qrStatus, setQrStatus] = useState<"idle" | "loading" | "waiting" | "expired" | "error">("idle");
  const [qrError, setQrError] = useState("");
  const pollTimerRef = useRef<number | null>(null);

  // Cookie 登录
  const [cookieInput, setCookieInput] = useState("");
  const [submittingCookie, setSubmittingCookie] = useState(false);

  const finishLogin = useCallback(
    async (welcomeName?: string) => {
      await refreshAuth();
      toast(welcomeName ? `欢迎回来，${welcomeName}` : "登录成功", "success");
      onSuccess?.();
    },
    [refreshAuth, toast, onSuccess],
  );

  const stopPolling = useCallback(() => {
    if (pollTimerRef.current !== null) {
      window.clearInterval(pollTimerRef.current);
      pollTimerRef.current = null;
    }
  }, []);

  const startQrFlow = useCallback(async () => {
    stopPolling();
    setQrStatus("loading");
    setQrError("");
    try {
      const session = await api.createQr();
      setQr(session);
      setQrStatus("waiting");
    } catch (e) {
      setQrStatus("error");
      setQrError((e as Error).message || "获取二维码失败");
    }
  }, [stopPolling]);

  // 切到扫码页时自动拉取二维码并开启 2 秒轮询
  useEffect(() => {
    if (tab !== "qrcode") {
      stopPolling();
      return;
    }
    void startQrFlow();
    return () => stopPolling();
  }, [tab, startQrFlow, stopPolling]);

  useEffect(() => {
    if (tab !== "qrcode" || qrStatus !== "waiting" || !qr?.sessionId) return;
    const sessionId = qr.sessionId;
    const expiresAt = qr.expiresAt;

    pollTimerRef.current = window.setInterval(async () => {
      if (expiresAt && Math.floor(Date.now() / 1000) >= expiresAt) {
        stopPolling();
        setQrStatus("expired");
        return;
      }
      try {
        const res = await api.pollQr(sessionId);
        if (res.status === "success") {
          stopPolling();
          await finishLogin(res.user?.nickname);
        } else if (res.status === "expired") {
          stopPolling();
          setQrStatus("expired");
        }
      } catch {
        // 网络抖动保持下一次轮询
      }
    }, 2000);

    return () => stopPolling();
  }, [tab, qrStatus, qr, stopPolling, finishLogin]);

  const handleCookieSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const raw = cookieInput.trim();
    if (!raw) {
      toast("请粘贴得到网页端 Cookie", "error");
      return;
    }
    setSubmittingCookie(true);
    try {
      const me = await api.loginCookie(raw);
      setCookieInput("");
      if (me.loggedIn) {
        await finishLogin(me.user?.nickname);
      } else {
        toast("Cookie 无效或已过期", "error");
      }
    } catch (err) {
      toast((err as Error).message || "Cookie 登录失败", "error");
    } finally {
      setSubmittingCookie(false);
    }
  };

  const tabs: { id: LoginTab; label: string; icon: React.ReactNode }[] = [
    { id: "qrcode", label: "扫码登录", icon: <QrCode size={13.5} /> },
    { id: "cookie", label: "Cookie 登录", icon: <Cookie size={13.5} /> },
  ];

  return (
    <div style={{ width: "100%", maxWidth: 440, margin: "0 auto" }}>
      {/* 登录方式切换 */}
      <div
        data-testid="login-tab-switcher"
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(2, 1fr)",
          gap: 4,
          padding: 4,
          borderRadius: 8,
          background: "var(--card)",
          border: "1px solid var(--border)",
          marginBottom: 18,
        }}
      >
        {tabs.map((t) => {
          const active = tab === t.id;
          return (
            <button
              key={t.id}
              type="button"
              data-testid={`login-tab-${t.id}`}
              onClick={() => setTab(t.id)}
              style={{
                height: 30,
                borderRadius: 6,
                display: "inline-flex",
                alignItems: "center",
                justifyContent: "center",
                gap: 6,
                fontSize: 12.5,
                fontWeight: active ? 600 : 500,
                background: active ? "var(--paper)" : "transparent",
                color: active ? "var(--ink)" : "var(--muted)",
                border: active ? "1px solid var(--border)" : "1px solid transparent",
              }}
            >
              {t.icon}
              <span>{t.label}</span>
            </button>
          );
        })}
      </div>

      {/* 1. 扫码登录 */}
      {tab === "qrcode" && (
        <div
          style={{
            background: "var(--list)",
            border: "1px solid var(--border)",
            borderRadius: 10,
            padding: "24px 16px",
            display: "flex",
            flexDirection: "column",
            alignItems: "center",
            gap: 14,
          }}
        >
          <div
            style={{
              width: 188,
              height: 188,
              borderRadius: 10,
              background: "#FFFFFF",
              border: "1px solid var(--border)",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              position: "relative",
              overflow: "hidden",
            }}
          >
            {qrStatus === "loading" && <Spinner size={22} />}
            {qr?.qrImage && qrStatus !== "loading" && (
              <img
                src={qr.qrImage}
                alt="扫码登录二维码"
                style={{
                  width: 172,
                  height: 172,
                  objectFit: "contain",
                  opacity: qrStatus === "expired" ? 0.22 : 1,
                }}
              />
            )}
            {(qrStatus === "expired" || qrStatus === "error") && (
              <div
                style={{
                  position: "absolute",
                  inset: 0,
                  display: "flex",
                  flexDirection: "column",
                  alignItems: "center",
                  justifyContent: "center",
                  gap: 8,
                  background: "rgba(255,255,255,0.88)",
                  color: "#14161A",
                  padding: 12,
                  textAlign: "center",
                }}
              >
                <span style={{ fontSize: 12.5, fontWeight: 600 }}>
                  {qrStatus === "expired" ? "二维码已过期" : qrError || "加载失败"}
                </span>
                <Button variant="primary" size="sm" icon={<RefreshCw size={12} />} onClick={() => void startQrFlow()}>
                  刷新二维码
                </Button>
              </div>
            )}
          </div>
          <div style={{ textAlign: "center" }}>
            <div style={{ fontSize: 13, fontWeight: 500, color: "var(--ink)" }}>
              请使用得到 App 或微信扫码登录
            </div>
            <div style={{ fontSize: 12, color: "var(--muted)", marginTop: 4 }}>
              每 2 秒自动检测扫码状态，扫码确认后自动进入书房
            </div>
          </div>
        </div>
      )}

      {/* 3. Cookie 登录 */}
      {tab === "cookie" && (
        <form
          onSubmit={handleCookieSubmit}
          style={{
            background: "var(--list)",
            border: "1px solid var(--border)",
            borderRadius: 10,
            padding: 16,
            display: "flex",
            flexDirection: "column",
            gap: 12,
          }}
        >
          <div style={{ fontSize: 12.5, color: "var(--muted)", lineHeight: 1.6 }}>
            在浏览器登录 <code>dedao.cn</code> 后，从开发者工具复制请求头中的完整 <code>Cookie</code> 字符串粘贴至下方：
          </div>
          <textarea
            value={cookieInput}
            onChange={(e) => setCookieInput(e.target.value)}
            placeholder="粘贴 Cookie（含 GAT / ISID / _sid 等字段，仅存本机 0600 凭据库）"
            rows={4}
            autoComplete="off"
            spellCheck={false}
            style={{
              width: "100%",
              padding: "9px 10px",
              borderRadius: 8,
              border: "1px solid var(--border)",
              background: "var(--paper)",
              color: "var(--ink)",
              fontFamily: "var(--font-mono)",
              fontSize: 12,
              resize: "vertical",
              outline: "none",
            }}
          />
          <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
            <span style={{ fontSize: 11.5, color: "var(--muted)", display: "inline-flex", alignItems: "center", gap: 5 }}>
              <ShieldCheck size={13} style={{ color: "var(--accent-dot)" }} />
              凭据仅保存于本地数据目录
            </span>
            <Button type="submit" variant="primary" loading={submittingCookie}>
              验证并登录
            </Button>
          </div>
        </form>
      )}

      {!embedded && (
        <div style={{ marginTop: 18, textAlign: "center", fontSize: 11.5, color: "var(--muted)" }}>
          细品得到仅对你的得到账号执行只读查询，所有划线、笔记与学习进度均保存在本地 SQLite。
        </div>
      )}
    </div>
  );
}

export interface LoginViewProps {
  /** 作为三栏主舞台内嵌页渲染（未登录切到「我的已购」或「继续学习」时展示） */
  inShell?: boolean;
  sectionLabel?: string;
}

/**
 * 登录入口页：支持三栏主舞台内嵌模式（不锁死侧栏，随时可回官方全库）与独立全屏模式。
 */
export function LoginView({ inShell = false, sectionLabel = "已购书房" }: LoginViewProps = {}) {
  const settings = useAppStore((s) => s.settings);
  const setTheme = useAppStore((s) => s.setTheme);
  const navigate = useAppStore((s) => s.navigate);
  const bumpLibrary = useAppStore((s) => s.bumpLibrary);
  const isWails = detectWailsHost();

  return (
    <div
      data-testid="login-view"
      style={{
        flex: 1,
        minWidth: 0,
        width: "100%",
        height: "100%",
        display: "flex",
        flexDirection: "column",
        background: "var(--paper)",
        color: "var(--ink)",
      }}
    >
      <header
        className="sip-topbar wails-drag"
        style={{
          paddingLeft: !inShell && isWails ? 84 : 16,
          background: inShell ? "var(--paper)" : "var(--list)",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
          {inShell ? (
            <span style={{ fontSize: 13.5, fontWeight: 600, color: "var(--ink)" }}>{sectionLabel}</span>
          ) : (
            <>
              <span
                style={{
                  width: 8,
                  height: 8,
                  borderRadius: "50%",
                  background: "var(--accent-dot)",
                  display: "inline-block",
                }}
              />
              <span style={{ fontFamily: "var(--font-serif)", fontSize: 15, fontWeight: 600 }}>细品得到</span>
            </>
          )}
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
          {inShell ? (
            <Button
              variant="secondary"
              size="sm"
              icon={<ArrowLeft size={13} />}
              onClick={() => navigate({ view: "catalog" })}
            >
              返回官方全库
            </Button>
          ) : (
            SIP_THEMES.map((t) => (
              <button
                key={t.id}
                type="button"
                title={t.name}
                onClick={() => void setTheme(t.id)}
                style={{
                  padding: "3px 8px",
                  borderRadius: 6,
                  fontSize: 11.5,
                  background: settings.theme === t.id ? "var(--card)" : "transparent",
                  color: settings.theme === t.id ? "var(--ink)" : "var(--muted)",
                  border: `1px solid ${settings.theme === t.id ? "var(--border)" : "transparent"}`,
                }}
              >
                {t.name}
              </button>
            ))
          )}
        </div>
      </header>

      <main
        style={{
          flex: 1,
          minHeight: 0,
          overflowY: "auto",
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          justifyContent: "center",
          padding: "32px 20px",
        }}
      >
        <div style={{ textAlign: "center", marginBottom: 24, maxWidth: 440, flexShrink: 0 }}>
          <h1
            style={{
              margin: 0,
              fontFamily: "var(--font-serif)",
              fontSize: inShell ? 23 : 26,
              fontWeight: 600,
              letterSpacing: "0.02em",
            }}
          >
            {inShell ? "登录同步你的已购书房" : "细品得到"}
          </h1>
          <p style={{ margin: "8px 0 0", fontSize: 13, color: "var(--muted)", lineHeight: 1.6 }}>
            {inShell
              ? "免登录即可在左侧「官方全库」畅览全部课程、听书与电子书；登录账号后可同步个人已购内容与学习记录。"
              : "把买过的课程真正学进去、划下来、再遇见"}
          </p>
        </div>

        <LoginPanel onSuccess={() => bumpLibrary()} />
      </main>
    </div>
  );
}

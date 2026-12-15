import React, { useEffect } from "react";
import { LoginView } from "./components/auth/LoginView";
import { Spinner, ToastHost } from "./components/common";
import { SipShell } from "./components/layout/SipShell";
import { useAppStore } from "./stores/app";

export function App() {
  const booting = useAppStore((s) => s.booting);
  const loggedIn = useAppStore((s) => s.loggedIn);
  const bootstrap = useAppStore((s) => s.bootstrap);

  useEffect(() => {
    void bootstrap();
  }, [bootstrap]);

  return (
    <div style={{ width: "100%", height: "100%", overflow: "hidden", background: "var(--paper)", color: "var(--ink)" }}>
      {booting ? (
        <div style={{ width: "100%", height: "100%", display: "flex", alignItems: "center", justifyContent: "center" }}>
          <Spinner size={20} label="正在打开书房…" />
        </div>
      ) : loggedIn ? (
        <SipShell />
      ) : (
        <LoginView />
      )}
      <ToastHost />
    </div>
  );
}

export default App;

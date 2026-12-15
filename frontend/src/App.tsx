import React, { useEffect } from "react";
import { useAppStore } from "./stores/app";
import { Spinner, ToastHost } from "./components/common";

export function App() {
  const booting = useAppStore((s) => s.booting);
  const bootstrap = useAppStore((s) => s.bootstrap);

  useEffect(() => {
    void bootstrap();
  }, [bootstrap]);

  return (
    <div style={{ width: "100%", height: "100%", display: "flex", flexDirection: "column", background: "var(--paper)" }}>
      {booting ? (
        <div style={{ flex: 1, display: "flex", alignItems: "center", justifyContent: "center" }}>
          <Spinner size={20} label="正在启动细品得到…" />
        </div>
      ) : (
        <div style={{ flex: 1, display: "flex", alignItems: "center", justifyContent: "center", color: "var(--muted)" }}>
          细品得到 · 前端底座已就绪
        </div>
      )}
      <ToastHost />
    </div>
  );
}

export default App;

import React from "react";
import { createRoot } from "react-dom/client";
import "./styles/global.css";
import { resolveBase } from "./api/client";
import { applyTheme } from "./theme/tokens";
import { useAppStore } from "./stores/app";
import { App } from "./App";

async function start() {
  const { theme, colorMode } = useAppStore.getState().settings;
  applyTheme(theme, colorMode);
  await resolveBase();
  const rootEl = document.getElementById("root");
  if (!rootEl) return;
  createRoot(rootEl).render(
    <React.StrictMode>
      <App />
    </React.StrictMode>,
  );
}

void start();

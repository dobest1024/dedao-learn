import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// 开发时 /api 代理到集成后端（CONTRACT §6：5280）。可用 DEDAO_API 覆盖。
const target = process.env.DEDAO_API || "http://127.0.0.1:5280";

export default defineConfig({
  plugins: [react()],
  server: {
    host: "127.0.0.1",
    port: 5173,
    proxy: {
      "/api": { target, changeOrigin: false },
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: false,
    chunkSizeWarningLimit: 1500,
  },
});

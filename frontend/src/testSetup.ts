import { afterEach, expect } from "vitest";

// 组件测试不依赖开发服务器。只给已有的后台请求提供离线响应，新增请求必须显式模拟。
const unexpected: string[] = [];
const optionalReads = new Set([
  "/api/ai/agents", "/api/ai/embedding/config", "/api/ai/embedding/status",
  "/api/ai/image/config", "/api/ai/image/list", "/api/ai/providers",
  "/api/ai/quick-prompts", "/api/ai/threads", "/api/ai/video/config",
  "/api/ai/video/list", "/api/ai/video/styles", "/api/brain/connections",
  "/api/highlights", "/api/integrations/anki", "/api/integrations/obsidian",
  "/api/mcp/status", "/api/stats/weekly-digest", "/api/sync/config",
  "/api/sync/status", "/api/today/briefings", "/api/today/focus",
]);

globalThis.fetch = async (input, init) => {
  const path = String(input).split("?")[0];
  const method = init?.method || "GET";
  if (method === "POST" && (path === "/api/study/pulse" || /^\/api\/lesson\/[^/]+\/[^/]+\/progress$/.test(path))) {
    return Response.json({ ok: true, data: {} });
  }
  if (method !== "GET" || !optionalReads.has(path)) unexpected.push(method + " " + path);
  throw new TypeError("测试环境未启动后端");
};

afterEach(() => {
  expect(unexpected.splice(0), "请为未模拟的请求添加测试响应").toEqual([]);
});

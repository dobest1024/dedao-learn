import { afterEach, beforeEach, expect } from "vitest";

// 组件测试不依赖开发服务器。只给已有的后台请求提供离线响应，新增请求必须显式模拟。
let unexpected: Array<{ req: string; test: string }> = [];
const optionalReads = new Set([
  "/api/ai/agents", "/api/ai/embedding/config", "/api/ai/embedding/status",
  "/api/ai/image/config", "/api/ai/image/list", "/api/ai/providers",
  "/api/ai/quick-prompts", "/api/ai/threads", "/api/ai/video/config",
  "/api/ai/video/list", "/api/ai/video/styles", "/api/brain/connections",
  "/api/highlights", "/api/integrations/anki", "/api/integrations/obsidian",
  "/api/mcp/status", "/api/stats/weekly-digest", "/api/sync/config",
  "/api/sync/status", "/api/today/briefings", "/api/today/focus",
]);

beforeEach(() => {
  unexpected = [];
});

globalThis.fetch = async (input, init) => {
  const bucket = unexpected;
  const raw =
    typeof input === "string"
      ? input
      : input instanceof URL
        ? input.toString()
        : input.url;
  const path = new URL(raw, "http://localhost").pathname;
  const method = (
    init?.method || (input instanceof Request ? input.method : "GET")
  ).toUpperCase();
  const testName = expect.getState().currentTestName || "unknown";
  if (
    method === "POST" &&
    (path === "/api/study/pulse" ||
      /^\/api\/lesson\/[^/]+\/[^/]+\/progress$/.test(path))
  ) {
    return Response.json({ ok: true, data: {} });
  }
  if (method !== "GET" || !optionalReads.has(path)) {
    bucket.push({ req: `${method} ${path}`, test: testName });
  }
  throw new TypeError("测试环境未启动后端");
};

afterEach(() => {
  const leaked = unexpected;
  unexpected = [];
  expect(
    leaked.map((x) => `${x.req} (in ${x.test})`),
    "请为未模拟的请求添加测试响应",
  ).toEqual([]);
});

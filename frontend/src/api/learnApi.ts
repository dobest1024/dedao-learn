/**
 * 细品得到 · AI 时代深度学习升级 API 兼容出口。
 *
 * 实现与类型已并入 `client.ts`（`api.*` + `streamLearnSSE` / `parseSSEChunk`，`?mock=1` 自动走 mock.ts）；
 * 本文件保留 `learnApi` 名称供新组件默认依赖与单测注入。
 */
import { api, type Api } from "./client";

export type * from "./learnTypes";
export { parseSSEChunk, streamLearnSSE } from "./client";

export const learnApi = api;
export type LearnApi = Api;

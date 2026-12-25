import { describe, expect, test } from "vitest";
import { classifyAiError } from "./aiErrorAction";

describe("classifyAiError", () => {
  test("returns null for empty or ordinary network/content errors", () => {
    expect(classifyAiError("")).toBeNull();
    expect(classifyAiError(null)).toBeNull();
    expect(classifyAiError(undefined)).toBeNull();
    expect(classifyAiError("network timeout while loading lesson")).toBeNull();
    expect(classifyAiError("ECONNREFUSED 127.0.0.1:8080")).toBeNull();
    expect(classifyAiError("正文内容为空，无法生成摘要")).toBeNull();
  });

  test("classifies cli_login errors", () => {
    expect(classifyAiError("claude is not logged in")).toMatchObject({
      kind: "cli_login",
      section: "ai",
      ctaLabel: "前往重新登录 CLI",
    });
    expect(classifyAiError("codex needs login before running")).toMatchObject({
      kind: "cli_login",
      section: "ai",
    });
    expect(classifyAiError("gemini OAuth expired")).toMatchObject({
      kind: "cli_login",
      section: "ai",
    });
    expect(classifyAiError("agy 未登录，请先完成授权")).toMatchObject({
      kind: "cli_login",
      section: "ai",
    });
  });

  test("classifies auth errors", () => {
    expect(classifyAiError("HTTP 401 Unauthorized")).toMatchObject({
      kind: "auth",
      section: "ai",
      ctaLabel: "前往检查密钥",
    });
    expect(classifyAiError("403 forbidden: invalid api key")).toMatchObject({
      kind: "auth",
      section: "ai",
    });
    expect(classifyAiError("token expired, please rotate key")).toMatchObject({
      kind: "auth",
      section: "ai",
    });
  });

  test("classifies quota errors", () => {
    expect(classifyAiError("HTTP 429 rate limit exceeded")).toMatchObject({
      kind: "quota",
      section: "ai",
      ctaLabel: "前往切换模型",
    });
    expect(classifyAiError("Insufficient balance on account")).toMatchObject({
      kind: "quota",
      section: "ai",
    });
    expect(classifyAiError("quota exceeded for this billing cycle")).toMatchObject({
      kind: "quota",
      section: "ai",
    });
  });

  test("classifies unconfigured errors", () => {
    expect(classifyAiError("尚未配置 AI 模型服务")).toMatchObject({
      kind: "unconfigured",
      section: "ai",
      ctaLabel: "前往配置 AI",
    });
    expect(classifyAiError("no ai provider configured")).toMatchObject({
      kind: "unconfigured",
      section: "ai",
    });
    expect(classifyAiError("missing api key for request")).toMatchObject({
      kind: "unconfigured",
      section: "ai",
    });
  });

  test("respects defaultSection and infers specialized sections from message", () => {
    expect(classifyAiError("401 invalid api key", "image")).toMatchObject({
      kind: "auth",
      section: "image",
      ctaLabel: "前往生图设置",
    });
    expect(classifyAiError("尚未配置模型", "video")).toMatchObject({
      kind: "unconfigured",
      section: "video",
      ctaLabel: "前往视频设置",
    });
    expect(classifyAiError("429 rate limit", "embedding")).toMatchObject({
      kind: "quota",
      section: "embedding",
      ctaLabel: "前往向量设置",
    });

    expect(classifyAiError("生图模型未配置")).toMatchObject({
      kind: "unconfigured",
      section: "image",
      ctaLabel: "前往生图设置",
    });
    expect(classifyAiError("视频生成服务 401 鉴权失败")).toMatchObject({
      kind: "auth",
      section: "video",
      ctaLabel: "前往视频设置",
    });
    expect(classifyAiError("embedding API quota exceeded")).toMatchObject({
      kind: "quota",
      section: "embedding",
      ctaLabel: "前往向量设置",
    });
  });
});

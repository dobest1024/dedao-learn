// @vitest-environment happy-dom
import { expect, test } from "vitest";
import { segments } from "./ReadingTools";
test("长文朗读保留 emoji，跳过思考过程并按段合成", () => {
  const text = "读书🎧".repeat(180);
  const clips = segments("<think>不应朗读</think>" + text);
  expect(clips.length).toBeGreaterThan(1);
  expect(clips.join("")).toBe(text);
  expect(clips.every((s) => Array.from(s).length <= 180)).toBe(true);
});

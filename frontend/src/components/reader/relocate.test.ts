import { test, expect } from "vitest";
import { captureAnchor, locateHighlights } from "./relocate";
import type { Highlight } from "../../api/client";

test("变更段落、标点与 emoji 后按上下文定位，重复或消失时保留待修复", () => {
  const a = { blockIndex: 0, startOffset: 4, endOffset: 8, text: "独立思考" };
  const h = { ...a, anchor: captureAnchor("要坚持：独立思考", a) } as Highlight;
  const r = locateHighlights(
    [{ text: "😀独立思考" }, { text: "😀要坚持：独立，思考" }],
    [h],
  );
  expect(r.found[0]).toMatchObject({
    blockIndex: 1,
    startOffset: 5,
    endOffset: 10,
  });
  expect(locateHighlights([{ text: "独立思考独立思考" }], [h]).missing).toEqual(
    [h],
  );
  expect(locateHighlights([{ text: "完全改写" }], [h]).missing).toEqual([h]);
});

test.each([
  ["1.25", "125"], ["125", "1.25"], ["25", "125"], ["25", "1.25"],
  ["1.25元", "125元"], ["25%", "25"], ["-25", "25"], ["1:20", "120"],
])("数值 %s 变为 %s 时不自动迁移", (from, to) => {
  const a = { blockIndex: 0, startOffset: 0, endOffset: from.length, text: from };
  const h = { ...a, anchor: captureAnchor(from, a) } as Highlight;
  expect(locateHighlights([{ text: "现为" + to }], [h]).missing).toEqual([h]);
});

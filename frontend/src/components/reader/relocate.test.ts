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

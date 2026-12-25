import { test, expect } from "vitest";
import {
  captureAnchor,
  findFoldedRange,
  hasNumericBoundaryConflict,
  locateHighlights,
} from "./relocate";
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

test("旧版无 anchor 划线含年份/步骤数字且无边界冲突时走快速路径保留", () => {
  const year = { blockIndex: 0, startOffset: 2, endOffset: 7, text: "2024年" } as Highlight;
  const step = { blockIndex: 0, startOffset: 0, endOffset: 4, text: "第1步：" } as Highlight;
  expect(locateHighlights([{ text: "截至2024年，进展顺利" }], [year]).found).toEqual([year]);
  expect(locateHighlights([{ text: "第1步：先明确问题" }], [step]).found).toEqual([step]);
});

test("带符号数字 -5 不匹配 10-5 或 2024-5 的局部，但匹配独立负数", () => {
  const a = { blockIndex: 0, startOffset: 0, endOffset: 2, text: "-5" };
  const h = { ...a, anchor: captureAnchor("-5", a) } as Highlight;
  expect(locateHighlights([{ text: "算式 10-5 的结果" }], [h]).missing).toEqual([h]);
  expect(locateHighlights([{ text: "日期 2024-5 记录" }], [h]).missing).toEqual([h]);
  expect(hasNumericBoundaryConflict(Array.from("10-5"), 2, 4)).toBe(true);
  expect(hasNumericBoundaryConflict(Array.from("2024-5"), 4, 6)).toBe(true);
  expect(locateHighlights([{ text: "气温-5℃" }], [h]).found[0]).toMatchObject({
    blockIndex: 0,
    startOffset: 2,
    endOffset: 4,
  });
});

test("findFoldedRange 支持跨行空白标点折叠查找并标记重复命中", () => {
  const src = "第一行，\n第二行  独立思考！";
  const r1 = findFoldedRange(src, "第一行 第二行 独立思考");
  expect(r1).toMatchObject({ repeated: false });
  expect(Array.from(src).slice(r1!.start, r1!.end).join("")).toBe("第一行，\n第二行  独立思考");

  const dup = "重复 句子 重复句子";
  expect(findFoldedRange(dup, "重复句子")?.repeated).toBe(true);
  expect(findFoldedRange(src, "不存在的片段")).toBeNull();
});

test("locateHighlights WeakMap 缓存命中且在同对象 text 变更时自动失效", () => {
  const block = { text: "先学习，再实践。" };
  const a1 = { blockIndex: 0, startOffset: 1, endOffset: 3, text: "学习" };
  const h1 = { ...a1, id: "h1", anchor: captureAnchor("先学习，再实践。", a1) } as Highlight;
  expect(locateHighlights([block], [h1]).found[0]).toMatchObject({
    blockIndex: 0,
    startOffset: 1,
    endOffset: 3,
  });

  // 同一 block 对象原地更新 text，必须使缓存失效并重新定位
  block.text = "前置内容，先学习，再实践。";
  expect(locateHighlights([block], [h1]).found[0]).toMatchObject({
    blockIndex: 0,
    startOffset: 6,
    endOffset: 8,
  });
});

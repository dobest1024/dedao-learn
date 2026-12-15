// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { anchorToRange, citation, rangeToAnchor, runeSlice, runeToUtf16, segmentRuns, utf16ToRune } from "./offsets";

describe("rune 换算", () => {
  const s = "a😀中b"; // 😀 占 2 个 UTF-16
  it("rune → utf16", () => {
    expect(runeToUtf16(s, 0)).toBe(0);
    expect(runeToUtf16(s, 1)).toBe(1);
    expect(runeToUtf16(s, 2)).toBe(3);
    expect(runeToUtf16(s, 4)).toBe(5);
    expect(runeToUtf16(s, 99)).toBe(5);
  });
  it("utf16 → rune", () => {
    expect(utf16ToRune(s, 3)).toBe(2);
    expect(utf16ToRune(s, 2)).toBe(1); // 代理对中间向前取整
    expect(utf16ToRune(s, 5)).toBe(4);
  });
  it("切片", () => {
    expect(runeSlice(s, 1, 3)).toBe("😀中");
  });
});

describe("segmentRuns", () => {
  const runs = [{ text: "学而时习之，" }, { text: "不亦说乎", bold: true }];
  it("无划线时按 run 原样", () => {
    const segs = segmentRuns(runs, []);
    expect(segs.map((x) => x.text)).toEqual(["学而时习之，", "不亦说乎"]);
  });
  it("跨 run 的划线被切开且标记首末段", () => {
    const segs = segmentRuns(runs, [{ id: "h1", startOffset: 3, endOffset: 8, color: "amber" }]);
    expect(segs.map((x) => x.text)).toEqual(["学而时", "习之，", "不亦", "说乎"]);
    expect(segs[1].mark?.id).toBe("h1");
    expect(segs[1].markStart).toBe(true);
    expect(segs[2].mark?.id).toBe("h1");
    expect(segs[2].run.bold).toBe(true);
    expect(segs[2].markEnd).toBe(true);
    expect(segs[3].mark).toBeUndefined();
  });
  it("重叠时靠后的覆盖", () => {
    const segs = segmentRuns(runs, [
      { id: "a", startOffset: 0, endOffset: 4, color: "amber" },
      { id: "b", startOffset: 2, endOffset: 6, color: "indigo" },
    ]);
    expect(segs.map((x) => [x.text, x.mark?.id])).toEqual([
      ["学而", "a"],
      ["时习", "b"],
      ["之，", "b"],
      ["不亦说乎", undefined],
    ]);
  });
  it("含 emoji 的 rune 偏移", () => {
    const segs = segmentRuns([{ text: "😀好😀" }], [{ id: "x", startOffset: 1, endOffset: 2, color: "amber" }]);
    expect(segs.map((x) => x.text)).toEqual(["😀", "好", "😀"]);
  });
});

describe("rangeToAnchor", () => {
  function setup() {
    const root = document.createElement("div");
    root.innerHTML =
      '<p data-block="0"><span>第一段</span></p>' +
      '<p data-block="1"><span>你好，</span><b>世界😀</b><span data-skip>①</span><span>再见</span></p>' +
      '<ul data-block="2"><li><span data-skip>•</span>甲乙\n</li><li><span data-skip>•</span>丙丁</li></ul>';
    document.body.appendChild(root);
    const texts: Record<number, string> = { 0: "第一段", 1: "你好，世界😀再见", 2: "甲乙\n丙丁" };
    return { root, bt: (i: number) => texts[i] };
  }

  it("同块跨元素选择", () => {
    const { root, bt } = setup();
    const p = root.querySelector('[data-block="1"]')!;
    const r = { startContainer: p.childNodes[0].firstChild!, startOffset: 1, endContainer: p.childNodes[1].firstChild!, endOffset: 4 };
    const a = rangeToAnchor(root, r, bt)!;
    expect(a).toEqual({ blockIndex: 1, startOffset: 1, endOffset: 6, text: "好，世界😀" });
  });

  it("跳过装饰节点", () => {
    const { root, bt } = setup();
    const p = root.querySelector('[data-block="1"]')!;
    const r = { startContainer: p.childNodes[1].firstChild!, startOffset: 0, endContainer: p.childNodes[3].firstChild!, endOffset: 2 };
    expect(rangeToAnchor(root, r, bt)!.text).toBe("世界😀再见");
  });

  it("跨块截断到起始块末尾", () => {
    const { root, bt } = setup();
    const p0 = root.querySelector('[data-block="0"]')!;
    const p1 = root.querySelector('[data-block="1"]')!;
    const r = { startContainer: p0.firstChild!.firstChild!, startOffset: 1, endContainer: p1.firstChild!.firstChild!, endOffset: 2 };
    expect(rangeToAnchor(root, r, bt)).toEqual({ blockIndex: 0, startOffset: 1, endOffset: 3, text: "一段" });
  });

  it("元素边界点与列表换行", () => {
    const { root, bt } = setup();
    const ul = root.querySelector('[data-block="2"]')!;
    const li2 = ul.childNodes[1];
    // 从第二个 li 的开头（元素边界，指向装饰节点）到末尾
    const r = { startContainer: li2, startOffset: 0, endContainer: li2, endOffset: li2.childNodes.length };
    expect(rangeToAnchor(root, r, bt)).toEqual({ blockIndex: 2, startOffset: 3, endOffset: 5, text: "丙丁" });
  });

  it("纯空白返回 null", () => {
    const { root, bt } = setup();
    const ul = root.querySelector('[data-block="2"]')!;
    const t = ul.childNodes[0].childNodes[1] as Text; // "甲乙\n"
    expect(rangeToAnchor(root, { startContainer: t, startOffset: 2, endContainer: t, endOffset: 3 }, bt)).toBeNull();
  });

  it("anchorToRange 往返", () => {
    const { root, bt } = setup();
    const range = anchorToRange(root, { blockIndex: 1, startOffset: 3, endOffset: 7 }, bt(1))!;
    expect(range.toString()).toBe("世界😀①再");
    const back = rangeToAnchor(root, range, bt)!;
    expect(back.text).toBe("世界😀再");
  });
});

describe("citation", () => {
  it("带出处", () => {
    expect(citation(" 知行合一 ", "王阳明心学", "第 3 讲", "张三")).toBe("“知行合一” ——《王阳明心学 · 第 3 讲》张三");
  });
});

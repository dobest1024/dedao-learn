// @vitest-environment happy-dom
import { describe, expect, test, vi } from "vitest";
import {
  cleanStudyMarkdown,
  prepareStudyParagraphs,
  saveStudyPdf,
  stripThinkTags,
  wrapTextLines,
} from "./studyPdf";

describe("studyPdf helpers", () => {
  test("strips closed and unclosed think tags", () => {
    expect(stripThinkTags("<think>思考1</think>正文")).toBe("正文");
    expect(stripThinkTags("前文<think>未闭合的思考")).toBe("前文");
    expect(stripThinkTags("<THINK>大小写</THINK>保留")).toBe("保留");
  });

  test("cleans markdown syntax without mangling snake_case", () => {
    expect(cleanStudyMarkdown("## 标题 **重点**")).toBe("标题 重点");
    expect(cleanStudyMarkdown("> > 引用 *斜体* `code_name`")).toBe(
      "引用 斜体 code_name",
    );
    expect(
      cleanStudyMarkdown("- 参见 [官网](https://example.com/a) 了解"),
    ).toBe("参见 官网 了解");
    expect(cleanStudyMarkdown("* 项目一")).toBe("项目一");
    expect(cleanStudyMarkdown("12. 第十二条")).toBe("第十二条");
    expect(cleanStudyMarkdown("keep foo_bar_baz intact")).toBe(
      "keep foo_bar_baz intact",
    );
  });

  test("prepareStudyParagraphs preserves headings and drops empty/think-only lines", () => {
    const paras = prepareStudyParagraphs(
      "<think>内部推理</think>\n# 标题\n\n- 正文一\n```mermaid\n---\n> 引用\n<think>尾部未闭合",
    );
    expect(paras).toEqual([
      { text: "标题", heading: true },
      { text: "正文一", heading: false },
      { text: "引用", heading: false },
    ]);
  });

  test("wrapTextLines keeps English words and numbers intact", () => {
    const measure = (s: string) => s.length * 10;
    const lines = wrapTextLines("Learn TypeScript 2026 fast", 120, measure);
    expect(lines).toEqual(["Learn", "TypeScript", "2026 fast"]);
  });

  test("wrapTextLines applies CJK kinsoku for closing punctuation", () => {
    const measure = (s: string) => Array.from(s).length * 10;
    const lines = wrapTextLines("你好世界，继续阅读。", 40, measure);
    expect(lines[0]).toBe("你好世");
    expect(lines[1].startsWith("，")).toBe(false);
    expect(lines.every((l) => !/^[，。！？、；：）》】]/.test(l))).toBe(true);
    expect(lines.join("")).toBe("你好世界，继续阅读。");
  });

  test("wrapTextLines breaks single oversized token without infinite loop", () => {
    const measure = (s: string) => s.length * 10;
    const lines = wrapTextLines("abcdefghij", 40, measure);
    expect(lines).toEqual(["abcd", "efgh", "ij"]);
  });

  test("saveStudyPdf rejects empty cleaned text", async () => {
    await expect(
      saveStudyPdf("标题", "<think>只有思考过程</think>\n   \n"),
    ).rejects.toThrow("没有可导出的正文内容");
  });

  test("saveStudyPdf falls back title, passes (title, base64) to desktop save, and releases canvas", async () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch").mockRejectedValue(new Error("offline"));
    const canvas = {
      width: 0,
      height: 0,
      getContext: () => ({
        fillStyle: "",
        font: "",
        fillRect: vi.fn(),
        fillText: vi.fn(),
        measureText: (s: string) => ({ width: Array.from(s).length * 20 }),
      }),
      toDataURL: () =>
        "data:image/jpeg;base64,/9j/4AAQSkZJRgABAQEASABIAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////wgALCAABAAEBAREA/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPxA=",
    };
    const origCreate = document.createElement.bind(document);
    const spy = vi
      .spyOn(document, "createElement")
      .mockImplementation((tag: string) =>
        tag === "canvas" ? (canvas as unknown as HTMLCanvasElement) : origCreate(tag),
      );
    const save = vi.fn().mockResolvedValue(true);
    const prevGo = window.go;
    window.go = { main: { App: { SaveStudyPDF: save } } };
    try {
      const ok = await saveStudyPdf("", "正文内容");
      expect(ok).toBe(true);
      expect(save).toHaveBeenCalledTimes(1);
      expect(save.mock.calls[0][0]).toBe("学习资料");
      expect(typeof save.mock.calls[0][1]).toBe("string");
      expect(save.mock.calls[0][1].length).toBeGreaterThan(20);
      expect(canvas.width).toBe(0);
      expect(canvas.height).toBe(0);
    } finally {
      window.go = prevGo;
      spy.mockRestore();
      fetchSpy.mockRestore();
    }
  });

  test("saveStudyPdf uses backend vector PDF when available (desktop & browser)", async () => {
    const fakeB64 = btoa("%PDF-1.4\n%fake\n");
    const fetchSpy = vi.spyOn(globalThis, "fetch").mockResolvedValue({
      ok: true,
      json: async () => ({ ok: true, data: { vector: true, base64: fakeB64 } }),
    } as Response);
    const save = vi.fn().mockResolvedValue(true);
    const prevGo = window.go;
    window.go = { main: { App: { SaveStudyPDF: save } } };
    try {
      const ok = await saveStudyPdf("矢量导出", "第一段内容", {
        fontFamily: "serif",
        lessonKind: "course",
        lessonEnid: "l1",
      });
      expect(ok).toBe(true);
      expect(fetchSpy).toHaveBeenCalledTimes(1);
      const [url, init] = fetchSpy.mock.calls[0];
      expect(String(url)).toContain("/api/export/pdf");
      expect(JSON.parse(String(init?.body))).toMatchObject({
        title: "矢量导出",
        text: "第一段内容",
        fontFamily: "serif",
        lessonKind: "course",
        lessonEnid: "l1",
      });
      expect(save).toHaveBeenCalledWith("矢量导出", fakeB64);

      // Browser path (no desktop bridge)
      window.go = undefined;
      const createObjectUrl = vi.fn(() => "blob:mock-pdf");
      const revokeObjectUrl = vi.fn();
      const origCreateObj = URL.createObjectURL;
      const origRevokeObj = URL.revokeObjectURL;
      URL.createObjectURL = createObjectUrl;
      URL.revokeObjectURL = revokeObjectUrl;
      const clickSpy = vi
        .spyOn(HTMLAnchorElement.prototype, "click")
        .mockImplementation(() => {});
      try {
        const okBrowser = await saveStudyPdf("浏览器导出", "正文内容");
        expect(okBrowser).toBe(true);
        expect(createObjectUrl).toHaveBeenCalledTimes(1);
        expect(clickSpy).toHaveBeenCalledTimes(1);
      } finally {
        URL.createObjectURL = origCreateObj;
        URL.revokeObjectURL = origRevokeObj;
        clickSpy.mockRestore();
      }
    } finally {
      window.go = prevGo;
      fetchSpy.mockRestore();
    }
  });

  test("saveStudyPdf falls back seamlessly to pdf-lib canvas when backend returns vector: false", async () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch").mockResolvedValue({
      ok: true,
      json: async () => ({ ok: true, data: { vector: false } }),
    } as Response);
    const canvas = {
      width: 0,
      height: 0,
      getContext: () => ({
        fillStyle: "",
        font: "",
        fillRect: vi.fn(),
        fillText: vi.fn(),
        measureText: (s: string) => ({ width: Array.from(s).length * 20 }),
      }),
      toDataURL: () =>
        "data:image/jpeg;base64,/9j/4AAQSkZJRgABAQEASABIAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////wgALCAABAAEBAREA/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPxA=",
    };
    const origCreate = document.createElement.bind(document);
    const createSpy = vi
      .spyOn(document, "createElement")
      .mockImplementation((tag: string) =>
        tag === "canvas" ? (canvas as unknown as HTMLCanvasElement) : origCreate(tag),
      );
    const save = vi.fn().mockResolvedValue(true);
    const prevGo = window.go;
    window.go = { main: { App: { SaveStudyPDF: save } } };
    try {
      const ok = await saveStudyPdf("回退标题", "回退正文");
      expect(ok).toBe(true);
      expect(fetchSpy).toHaveBeenCalledTimes(1);
      expect(save).toHaveBeenCalledTimes(1);
      expect(save.mock.calls[0][0]).toBe("回退标题");
      expect(canvas.width).toBe(0);
    } finally {
      window.go = prevGo;
      fetchSpy.mockRestore();
      createSpy.mockRestore();
    }
  });
});

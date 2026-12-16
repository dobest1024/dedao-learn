// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { api, type CatalogItem } from "../api/client";
import { cleanBookText } from "../components/ebook/EbookDetailView";
import {
  catalogKindLabel,
  dedupeCatalogItems,
  formatCatalogScale,
  parseCatalogScore,
  useCatalogStore,
} from "./catalog";

function mkCatalogItem(overrides: Partial<CatalogItem>): CatalogItem {
  return {
    enid: "enid_1",
    kind: "course",
    itemType: 66,
    productType: 66,
    title: "测试课程",
    intro: "一句话简介",
    author: "主讲人",
    cover: "https://pic.dedao.cn/c.jpg",
    episodeCount: 30,
    priceDesc: "讲",
    duration: 0,
    score: "4.8",
    userScoreCount: 120,
    learnCount: 8500,
    isBuy: false,
    isVip: false,
    hasPlayAuth: false,
    inShelf: false,
    ...overrides,
  };
}

describe("catalog helpers", () => {
  it("dedupes items strictly by ${kind}-${enid} across pages", () => {
    const page1 = [
      mkCatalogItem({ kind: "course", enid: "x1", title: "课程A" }),
      mkCatalogItem({ kind: "ebook", enid: "x1", title: "同名enid不同类型电子书" }),
    ];
    const page2 = [
      mkCatalogItem({ kind: "course", enid: "x1", title: "翻页重叠课程A" }),
      mkCatalogItem({ kind: "odob", enid: "x2", title: "听书B" }),
      mkCatalogItem({ kind: "odob", enid: "x2", title: "同页重复听书B" }),
    ];
    const merged = dedupeCatalogItems(page1, page2);
    expect(merged.map((i) => `${i.kind}-${i.enid}`)).toEqual(["course-x1", "ebook-x1", "odob-x2"]);
    expect(merged[0].title).toBe("课程A");
  });

  it("parses valid catalog scores and ignores empty or zero ratings", () => {
    expect(parseCatalogScore("")).toBeNull();
    expect(parseCatalogScore("0")).toBeNull();
    expect(parseCatalogScore("0.0")).toBeNull();
    expect(parseCatalogScore(undefined)).toBeNull();
    expect(parseCatalogScore("4.8")).toBe(4.8);
    expect(parseCatalogScore(5.5)).toBe(5);
  });

  it("formats catalog scale and kind badge labels", () => {
    expect(catalogKindLabel("course")).toBe("课程");
    expect(catalogKindLabel("odob")).toBe("听书");
    expect(catalogKindLabel("odobGroup")).toBe("讲书");
    expect(catalogKindLabel("ebook")).toBe("电子书");

    expect(formatCatalogScale({ kind: "course", episodeCount: 261, priceDesc: "讲", duration: 0 })).toBe("共261讲");
    expect(formatCatalogScale({ kind: "course", episodeCount: 45, priceDesc: "¥129", duration: 0 })).toBe("共45讲");
    expect(formatCatalogScale({ kind: "odob", episodeCount: 1, priceDesc: "", duration: 1560 })).toBe("时长 26:00");
    expect(formatCatalogScale({ kind: "ebook", episodeCount: 0, priceDesc: "电子书", duration: 0 })).toBe("");
  });

  it("sanitizes book intro / comment HTML into safe plain text with clean line breaks", () => {
    const dirty = `<p>第一段文字<br/>换行内容</p><script>window.__XSS=1</script><div>第二段&nbsp;&quot;引用&quot;</div>`;
    const clean = cleanBookText(dirty);
    expect(clean).not.toContain("<p>");
    expect(clean).not.toContain("<br");
    expect(clean).not.toContain("<script>");
    expect(clean).toContain("第一段文字\n换行内容");
    expect(clean).toContain('第二段 "引用"');
  });

  it("discards stale out-of-order responses via requestGen when rapidly switching types", async () => {
    let resolveSlowProducts!: (v: any) => void;
    const slowPromise = new Promise((r) => {
      resolveSlowProducts = r;
    });

    const filterSpy = vi.spyOn(api, "catalogFilter").mockResolvedValue({
      total: 1,
      productTypes: [
        { name: "全部", value: "0" },
        { name: "课程", value: "66" },
        { name: "电子书", value: "2" },
      ],
      navigations: [{ name: "全部分类", value: "" }],
      sorts: [{ name: "最热", value: "HOT" }],
    });

    const prodSpy = vi
      .spyOn(api, "catalogProducts")
      .mockImplementationOnce(() => slowPromise as any)
      .mockResolvedValueOnce({
        list: [mkCatalogItem({ kind: "ebook", enid: "eb_new", title: "最新电子书结果" })],
        total: 1,
        hasMore: false,
        requestId: "req_new",
      });

    const p1 = useCatalogStore.getState().selectProductType("66");
    const p2 = useCatalogStore.getState().selectProductType("2");
    await p2;

    // 迟到的旧请求返回课程数据，应被 requestGen 丢弃
    resolveSlowProducts({
      list: [mkCatalogItem({ kind: "course", enid: "c_old", title: "旧课程脏数据" })],
      total: 99,
      hasMore: true,
      requestId: "req_old",
    });
    await p1;

    const state = useCatalogStore.getState();
    expect(state.productType).toBe("2");
    expect(state.items.map((x) => x.enid)).toEqual(["eb_new"]);
    expect(state.total).toBe(1);

    filterSpy.mockRestore();
    prodSpy.mockRestore();
  });
});

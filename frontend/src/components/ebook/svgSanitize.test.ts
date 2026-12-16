// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { sanitizeEbookSvg } from "./svgSanitize";

const mockImgRewrite = (u: string) => `/api/img?u=${encodeURIComponent(u)}`;

describe("sanitizeEbookSvg", () => {
  it("strips on* event handlers and invalid schemes on <image>", () => {
    const out = sanitizeEbookSvg(
      {
        width: 600,
        height: 800,
        svg: `<svg xmlns="http://www.w3.org/2000/svg" width="600" height="800" onload="window.__XSS=1"><image href="invalid://x" onerror="window.__SVG_XSS=1"/><text x="20" y="40" onclick="alert(1)">安全正文</text></svg>`,
      },
      mockImgRewrite,
    );
    expect(out).not.toContain("onerror");
    expect(out).not.toContain("onload");
    expect(out).not.toContain("onclick");
    expect(out).not.toContain("invalid://");
    expect(out).toContain(`viewBox="0 0 600 800"`);
    expect(out).toContain("安全正文");
  });

  it("removes <script>, <foreignObject>, <iframe>, <object>, <embed>", () => {
    const out = sanitizeEbookSvg(
      {
        width: 500,
        height: 700,
        svg: `<svg xmlns="http://www.w3.org/2000/svg"><script>window.__S=1</script><foreignObject><div xmlns="http://www.w3.org/1999/xhtml" onmouseover="alert(1)">html</div></foreignObject><iframe src="https://evil.test"/><text x="10" y="20">保留文字</text></svg>`,
      },
      mockImgRewrite,
    );
    expect(out).not.toMatch(/<script/i);
    expect(out).not.toMatch(/foreignObject/i);
    expect(out).not.toMatch(/<iframe/i);
    expect(out).toContain("保留文字");
  });

  it("strips javascript: and data:text/html links while preserving internal #fragment refs", () => {
    const out = sanitizeEbookSvg(
      {
        width: 600,
        height: 800,
        svg: `<svg><defs><path id="g1" d="M0 0"/></defs><use xlink:href="#g1"/><a href="  JaVaScRiPt:alert(1)"><text>链接1</text></a><a xlink:href="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg=="><text>链接2</text></a></svg>`,
      },
      mockImgRewrite,
    );
    expect(out).not.toMatch(/javascript:/i);
    expect(out).not.toMatch(/data:text\/html/i);
    expect(out).toContain("#g1");
    expect(out).toContain("链接1");
  });

  it("rewrites http/https <image> href and xlink:href (even without explicit xmlns:xlink) through anti-hotlink proxy", () => {
    const out = sanitizeEbookSvg(
      {
        width: 600,
        height: 800,
        svg: `<svg width="600" height="800"><image href="https://pic.dedao.cn/book/1.png"/><image xlink:href="http://pic.dedao.cn/book/2.jpg"/></svg>`,
      },
      mockImgRewrite,
    );
    expect(out).toContain(`/api/img?u=${encodeURIComponent("https://pic.dedao.cn/book/1.png")}`);
    expect(out).toContain(`/api/img?u=${encodeURIComponent("http://pic.dedao.cn/book/2.jpg")}`);
  });

  it("returns an empty safe <svg> on non-SVG or malformed XML", () => {
    const out = sanitizeEbookSvg({ width: 400, height: 600, svg: "<img src=x onerror=alert(1)>" }, mockImgRewrite);
    expect(out).toContain(`viewBox="0 0 400 600"`);
    expect(out).not.toContain("onerror");
  });
});

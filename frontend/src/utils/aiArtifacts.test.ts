// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import {
  extractArtifactsFromMarkdown,
  formatTimestampSec,
  parseArtifactsFromMarkdown,
  parseMindmapTree,
  parseTimestampToSeconds,
  sanitizeSvgForDisplay,
  splitThinkingAndBody,
  stripThinkingTags,
} from "./aiArtifacts";
import {
  getSeenWhatsNewVersion,
  hasUnreadWhatsNew,
  LATEST_WHATS_NEW,
  markWhatsNewSeen,
  type StorageLike,
} from "./whatsNew";

describe("aiArtifacts: <think> 拆分与剥离", () => {
  it("拆分完整的 <think>...</think> 与正文", () => {
    const raw = "<think>先梳理讲稿三层论证结构。\n再核对例子。</think>\n\n# 核心结论\n二阶思维更稀缺。";
    const res = splitThinkingAndBody(raw);
    expect(res.isThinkingOpen).toBe(false);
    expect(res.thinking).toBe("先梳理讲稿三层论证结构。\n再核对例子。");
    expect(res.body).toBe("# 核心结论\n二阶思维更稀缺。");
    expect(stripThinkingTags(raw)).toBe("# 核心结论\n二阶思维更稀缺。");
  });

  it("支持流式期未闭合 <think> 实时折叠", () => {
    const partial = "<think>正在思考第一段逻辑...";
    const res = splitThinkingAndBody(partial);
    expect(res.isThinkingOpen).toBe(true);
    expect(res.thinking).toBe("正在思考第一段逻辑...");
    expect(res.body).toBe("");
    expect(stripThinkingTags(partial)).toBe("");
  });

  it("支持多个 <think> 块并保留前后正文", () => {
    const raw = "前言\n<think>思考A</think>\n中段\n<think>思考B</think>\n结尾";
    const res = splitThinkingAndBody(raw);
    expect(res.isThinkingOpen).toBe(false);
    expect(res.thinking).toBe("思考A\n\n思考B");
    expect(res.body).toContain("前言");
    expect(res.body).toContain("中段");
    expect(res.body).toContain("结尾");
    expect(res.body).not.toContain("思考A");
  });

  it("不含 <think> 时原样返回正文", () => {
    const raw = "普通回答内容";
    expect(splitThinkingAndBody(raw)).toEqual({
      thinking: "",
      body: "普通回答内容",
      isThinkingOpen: false,
    });
  });
});

describe("aiArtifacts: Markdown 围栏解析", () => {
  it("识别 mindmap / mermaid / svg / html 围栏块并透传普通代码块", () => {
    const md = [
      "开头说明",
      "```mindmap 课程脉络",
      "- 商业洞察 [01:10]",
      "  - 供需错配 [03:45]",
      "```",
      "中间文字",
      "```ts",
      "const x = 1;",
      "```",
      "```mermaid",
      "flowchart LR",
      "  A --> B",
      "```",
      "```svg",
      '<svg viewBox="0 0 100 100"><title>简图</title><circle cx="50" cy="50" r="30"/></svg>',
      "```",
      "```html",
      "<div><title>交互卡片</title><p>Hello</p></div>",
      "```",
    ].join("\n");

    const segments = parseArtifactsFromMarkdown(md);
    const artifacts = extractArtifactsFromMarkdown(md);

    expect(artifacts.map((a) => a.kind)).toEqual(["mindmap", "mermaid", "svg", "html"]);
    expect(artifacts[0].title).toBe("课程脉络");
    expect(artifacts[0].complete).toBe(true);
    expect(artifacts[2].title).toBe("简图");
    expect(artifacts[3].title).toBe("交互卡片");

    const mdChunks = segments.filter((s) => s.type === "markdown").map((s) => s.content);
    expect(mdChunks.some((c) => c.includes("const x = 1;"))).toBe(true);
  });

  it("流式未闭合 Artifact 围栏标记 complete=false 且不崩溃", () => {
    const streaming = "导图生成中：\n```mindmap\n- 根节点\n  - 子节点 [02:00]";
    const artifacts = extractArtifactsFromMarkdown(streaming);
    expect(artifacts).toHaveLength(1);
    expect(artifacts[0].kind).toBe("mindmap");
    expect(artifacts[0].complete).toBe(false);
    expect(artifacts[0].title).toBe("根节点");
  });
});

describe("aiArtifacts: parseMindmapTree 与时间戳提取", () => {
  it("解析缩进列表并提取 [mm:ss] 与 [h:mm:ss] 秒数", () => {
    const src = [
      "- 二阶思维模型 [00:45]",
      "  - 一阶直觉 [02:30]",
      "    - 忽略延迟反馈 [04:05]",
      "  - 二阶推演 [1:02:15]",
    ].join("\n");

    const root = parseMindmapTree(src);
    expect(root).toBeTruthy();
    expect(root!.label).toBe("二阶思维模型");
    expect(root!.timestampSec).toBe(45);
    expect(root!.timestampLabel).toBe("00:45");
    expect(root!.children).toHaveLength(2);
    expect(root!.children[0].label).toBe("一阶直觉");
    expect(root!.children[0].timestampSec).toBe(150);
    expect(root!.children[0].children[0].timestampSec).toBe(245);
    expect(root!.children[1].label).toBe("二阶推演");
    expect(root!.children[1].timestampSec).toBe(3735);
    expect(root!.children[1].timestampLabel).toBe("1:02:15");
  });

  it("支持 Markdown 标题层级与多顶层分支收拢", () => {
    const src = [
      "# 主题 A [01:00]",
      "- 要点 1",
      "# 主题 B [05:20]",
      "- 要点 2",
    ].join("\n");

    const root = parseMindmapTree(src);
    expect(root).toBeTruthy();
    expect(root!.depth).toBe(0);
    expect(root!.children).toHaveLength(2);
    expect(root!.children[0].label).toBe("主题 A");
    expect(root!.children[0].children[0].label).toBe("要点 1");
    expect(root!.children[1].timestampSec).toBe(320);
  });

  it("正确解析与格式化时间戳边界值", () => {
    expect(parseTimestampToSeconds("03:09")).toBe(189);
    expect(parseTimestampToSeconds("1:00:05")).toBe(3605);
    expect(parseTimestampToSeconds("03:99")).toBeUndefined();
    expect(formatTimestampSec(189)).toBe("03:09");
    expect(formatTimestampSec(3605)).toBe("1:00:05");
  });
});

describe("aiArtifacts: sanitizeSvgForDisplay 安全清洗", () => {
  it("移除 <script>、<foreignObject>、on* 事件属性与 javascript: 协议", () => {
    const dirty = [
      '<svg viewBox="0 0 200 100" onload="alert(1)">',
      "<script>alert('xss')</script>",
      '<foreignObject><div>evil</div></foreignObject>',
      '<a href="javascript:alert(2)"><rect x="10" y="10" width="80" height="40" onclick="evil()"/></a>',
      '<text x="20" y="35">安全文本</text>',
      "</svg>",
    ].join("");

    const clean = sanitizeSvgForDisplay(dirty);
    expect(clean).toContain("<svg");
    expect(clean).toContain("安全文本");
    expect(clean).not.toMatch(/<script/i);
    expect(clean).not.toMatch(/foreignObject/i);
    expect(clean).not.toMatch(/onload/i);
    expect(clean).not.toMatch(/onclick/i);
    expect(clean).not.toMatch(/javascript:/i);
  });
});

describe("whatsNew: 版本更新已读持久化", () => {
  it("通过存储接口读写已读版本", () => {
    const map = new Map<string, string>();
    const fakeStorage: StorageLike = {
      getItem: (k) => map.get(k) ?? null,
      setItem: (k, v) => void map.set(k, v),
    };

    expect(getSeenWhatsNewVersion(fakeStorage)).toBeNull();
    expect(hasUnreadWhatsNew(LATEST_WHATS_NEW.version, fakeStorage)).toBe(true);

    markWhatsNewSeen(LATEST_WHATS_NEW.version, fakeStorage);
    expect(getSeenWhatsNewVersion(fakeStorage)).toBe(LATEST_WHATS_NEW.version);
    expect(hasUnreadWhatsNew(LATEST_WHATS_NEW.version, fakeStorage)).toBe(false);
    expect(hasUnreadWhatsNew("9.9.9", fakeStorage)).toBe(true);
  });
});

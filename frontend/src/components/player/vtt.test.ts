import { describe, expect, it } from "vitest";
import { findActiveCueIndex, parseTimestamp, parseVtt } from "./vtt";

describe("parseVtt & findActiveCueIndex", () => {
  it("parses mm:ss.mmm and hh:mm:ss,mmm timestamps", () => {
    expect(parseTimestamp("01:30.500")).toBeCloseTo(90.5);
    expect(parseTimestamp("01:02:03,250")).toBeCloseTo(3723.25);
  });

  it("parses WEBVTT blocks and locates active cue", () => {
    const raw = `WEBVTT

1
00:00.000 --> 00:04.200 align:start
欢迎来到<b>经济学</b>第一讲

00:05.000 --> 00:09.500
资源是稀缺的，
选择意味着放弃。
`;
    const cues = parseVtt(raw);
    expect(cues).toHaveLength(2);
    expect(cues[0]).toMatchObject({ start: 0, end: 4.2, text: "欢迎来到经济学第一讲" });
    expect(cues[1].text).toBe("资源是稀缺的， 选择意味着放弃。");
    expect(findActiveCueIndex(cues, 2.1)).toBe(0);
    expect(findActiveCueIndex(cues, 4.7)).toBe(-1);
    expect(findActiveCueIndex(cues, 6.0)).toBe(1);
  });
});

/**
 * WebVTT 字幕解析与时间轴二分定位（纯函数）。
 * 支持 hh:mm:ss.mmm / mm:ss.mmm（小数点兼容 . 和 ,）。
 */

export interface VttCue {
  index: number;
  start: number;
  end: number;
  text: string;
}

export function parseTimestamp(raw: string): number | null {
  const s = raw.trim().replace(",", ".");
  const parts = s.split(":");
  if (parts.length < 2 || parts.length > 3) return null;
  const nums = parts.map(Number);
  if (nums.some((n) => Number.isNaN(n) || n < 0)) return null;
  if (nums.length === 3) return nums[0] * 3600 + nums[1] * 60 + nums[2];
  return nums[0] * 60 + nums[1];
}

function stripTags(line: string): string {
  return line
    .replace(/<[^>]+>/g, "")
    .replace(/&nbsp;/g, " ")
    .replace(/&amp;/g, "&")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .trim();
}

export function parseVtt(raw: string): VttCue[] {
  if (!raw) return [];
  const blocks = raw
    .replace(/^\uFEFF/, "")
    .replace(/\r\n?/g, "\n")
    .split(/\n{2,}/);
  const cues: VttCue[] = [];
  for (const block of blocks) {
    const lines = block
      .split("\n")
      .map((l) => l.trim())
      .filter(Boolean);
    if (!lines.length) continue;
    if (/^(WEBVTT|NOTE|STYLE|REGION)\b/i.test(lines[0])) continue;
    let arrowLineIdx = lines.findIndex((l) => l.includes("-->"));
    if (arrowLineIdx < 0) continue;
    const arrowLine = lines[arrowLineIdx];
    const [lhs, rhsRest] = arrowLine.split("-->");
    if (!lhs || !rhsRest) continue;
    const rhs = rhsRest.trim().split(/\s+/)[0];
    const start = parseTimestamp(lhs);
    const end = parseTimestamp(rhs);
    if (start === null || end === null || end < start) continue;
    const body = lines
      .slice(arrowLineIdx + 1)
      .map(stripTags)
      .filter(Boolean)
      .join(" ");
    if (!body) continue;
    cues.push({ index: cues.length, start, end, text: body });
  }
  return cues;
}

export function findActiveCueIndex(cues: VttCue[], currentTime: number): number {
  if (!cues.length || !Number.isFinite(currentTime)) return -1;
  let lo = 0;
  let hi = cues.length - 1;
  let candidate = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (cues[mid].start <= currentTime) {
      candidate = mid;
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  if (candidate >= 0 && currentTime <= cues[candidate].end + 0.25) {
    return candidate;
  }
  return -1;
}

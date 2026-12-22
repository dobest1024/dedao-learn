// 使用系统字体绘制中文，生成离线可打印的 A4 页面。不解析来自笔记的 HTML。
import {
  hasDesktopSaveStudyPdf,
  saveDesktopStudyPdf,
} from "../../utils/desktopBridge";

const NO_LINE_START = new Set(
  Array.from("，。！？、；：）》】”’」』〉〕〗〙〛.,!?;:)]}%‰…—"),
);

export function stripThinkTags(text: string): string {
  return text
    .replace(/<think>[\s\S]*?<\/think>/gi, "")
    .replace(/<think>[\s\S]*$/gi, "");
}

export function cleanStudyMarkdown(line: string): string {
  return line
    .replace(/^\s*#{1,6}\s+/, "")
    .replace(/^\s*(?:>\s*)+/, "")
    .replace(/^\s*(?:[-*+]\s+|\d+[.)]\s+)/, "")
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/`([^`]*)`/g, "$1")
    .replace(/`/g, "")
    .replace(/~~([^~]+)~~/g, "$1")
    .replace(/\*\*\*([^*]+)\*\*\*/g, "$1")
    .replace(/\*\*([^*]+)\*\*/g, "$1")
    .replace(/(^|[^\w])__([^_]+)__(?=$|[^\w])/g, "$1$2")
    .replace(/\*([^*\n]+)\*/g, "$1")
    .replace(/(^|[^\w])_([^_\n]+)_(?=$|[^\w])/g, "$1$2")
    .trim();
}

export interface StudyParagraph {
  text: string;
  heading: boolean;
}

export function prepareStudyParagraphs(text: string): StudyParagraph[] {
  const withoutThink = stripThinkTags(text);
  const result: StudyParagraph[] = [];
  for (const raw of withoutThink.split(/\r?\n/)) {
    const trimmed = raw.trim();
    if (!trimmed) continue;
    if (/^```/.test(trimmed)) continue;
    if (/^(?:[-*_]\s*){3,}$/.test(trimmed)) continue;
    const heading = /^\s*#{1,6}\s+/.test(raw);
    const cleaned = cleanStudyMarkdown(raw);
    if (!cleaned) continue;
    result.push({ text: cleaned, heading });
  }
  return result;
}

function tokenizeForWrap(text: string): string[] {
  const tokens: string[] = [];
  const re = /\s+|[A-Za-z0-9]+(?:['’._-][A-Za-z0-9]+)*/g;
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text)) !== null) {
    if (m.index > last) {
      for (const ch of Array.from(text.slice(last, m.index))) {
        tokens.push(ch);
      }
    }
    tokens.push(m[0]);
    last = m.index + m[0].length;
  }
  if (last < text.length) {
    for (const ch of Array.from(text.slice(last))) {
      tokens.push(ch);
    }
  }
  return tokens;
}

export function wrapTextLines(
  text: string,
  maxWidth: number,
  measureText: (s: string) => number,
): string[] {
  const tokens = tokenizeForWrap(text);
  const lines: string[] = [];
  let lineTokens: string[] = [];

  const pushCurrent = () => {
    const joined = lineTokens.join("").trimEnd();
    if (joined) lines.push(joined);
    lineTokens = [];
  };

  const pushBrokenToken = (token: string) => {
    let chunk = "";
    for (const ch of Array.from(token)) {
      const next = chunk + ch;
      if (chunk && measureText(next) > maxWidth) {
        lines.push(chunk);
        chunk = ch;
      } else {
        chunk = next;
      }
    }
    lineTokens = chunk ? [chunk] : [];
  };

  for (const token of tokens) {
    const isSpace = /^\s+$/.test(token);
    if (lineTokens.length === 0 && isSpace) continue;

    const current = lineTokens.join("");
    const candidate = current + token;
    if (measureText(candidate) <= maxWidth) {
      lineTokens.push(token);
      continue;
    }

    if (lineTokens.length === 0) {
      if (!isSpace) pushBrokenToken(token);
      continue;
    }

    if (isSpace) {
      pushCurrent();
      continue;
    }

    const firstChar = Array.from(token)[0];
    if (firstChar && NO_LINE_START.has(firstChar)) {
      while (
        lineTokens.length > 1 &&
        /^\s+$/.test(lineTokens[lineTokens.length - 1])
      ) {
        lineTokens.pop();
      }
      if (lineTokens.length > 1) {
        const carried = lineTokens[lineTokens.length - 1];
        if (measureText(carried + token) <= maxWidth) {
          lineTokens.pop();
          pushCurrent();
          lineTokens = [carried, token];
          continue;
        }
      }
    }

    pushCurrent();
    if (measureText(token) <= maxWidth) {
      lineTokens = [token];
    } else {
      pushBrokenToken(token);
    }
  }

  pushCurrent();
  return lines;
}

export async function saveStudyPdf(title: string, text: string) {
  const cleanTitle =
    cleanStudyMarkdown(stripThinkTags(title)).trim() || "学习资料";
  const paragraphs = prepareStudyParagraphs(text);
  if (paragraphs.length === 0) {
    throw new Error("没有可导出的正文内容");
  }

  const { PDFDocument, PageSizes } = await import("pdf-lib");
  const pdf = await PDFDocument.create();
  pdf.setTitle(cleanTitle);
  const canvas = document.createElement("canvas");
  canvas.width = 1240;
  canvas.height = 1754;
  const ctx = canvas.getContext("2d");
  if (!ctx) {
    canvas.width = 0;
    canvas.height = 0;
    throw new Error("当前设备无法绘制 PDF");
  }

  const marginX = 96;
  const contentWidth = 1048;
  let y = 0;

  function start() {
    ctx!.fillStyle = "white";
    ctx!.fillRect(0, 0, 1240, 1754);
    ctx!.fillStyle = "#846638";
    ctx!.font = "bold 23px sans-serif";
    ctx!.fillText("细品得到    /    学习资料", marginX, 90);
    ctx!.fillText(String(pdf.getPageCount() + 1).padStart(2, "0"), 1090, 1666);
    ctx!.fillStyle = "#dfd9ce";
    ctx!.fillRect(marginX, 114, contentWidth, 2);
    y = 189;
  }

  async function finish() {
    const img = await pdf.embedJpg(canvas.toDataURL("image/jpeg", 0.94));
    const page = pdf.addPage(PageSizes.A4);
    page.drawImage(img, {
      x: 0,
      y: 0,
      width: page.getWidth(),
      height: page.getHeight(),
    });
  }

  try {
    start();
    const blocks: Array<{ text: string; heading: boolean; isTitle?: boolean }> =
      [{ text: cleanTitle, heading: true, isTitle: true }, ...paragraphs];
    for (const block of blocks) {
      const size = block.isTitle ? 46 : block.heading ? 34 : 29;
      ctx.font = (block.heading ? "bold " : "") + size + "px sans-serif";
      const lines = wrapTextLines(
        block.text,
        contentWidth,
        (s) => ctx.measureText(s).width,
      );
      for (const line of lines) {
        if (y > (block.heading ? 1510 : 1604)) {
          await finish();
          start();
          ctx.font = (block.heading ? "bold " : "") + size + "px sans-serif";
        }
        ctx.fillStyle = "#29261f";
        ctx.fillText(line, marginX, y);
        y += size * 1.65;
      }
      y += block.heading ? 22 : 10;
    }
    await finish();
  } finally {
    canvas.width = 0;
    canvas.height = 0;
  }

  if (hasDesktopSaveStudyPdf()) {
    const saved = await saveDesktopStudyPdf(
      cleanTitle,
      await pdf.saveAsBase64(),
    );
    if (saved !== null) return saved;
  }
  const url = URL.createObjectURL(
    new Blob([new Uint8Array(await pdf.save())], { type: "application/pdf" }),
  );
  const a = document.createElement("a");
  a.href = url;
  const safeName =
    cleanTitle
      .replace(/[\\/:*?"<>|]/g, "_")
      .replace(/\.pdf$/i, "")
      .trim()
      .slice(0, 64) || "学习资料";
  a.download = safeName + ".pdf";
  a.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 30000);
  return true;
}

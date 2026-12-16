import { imgUrl, type EbookPage } from "../../api/client";

const SVG_NS = "http://www.w3.org/2000/svg";
const XLINK_NS = "http://www.w3.org/1999/xlink";

const FORBIDDEN_TAGS = new Set([
  "script",
  "foreignobject",
  "iframe",
  "frame",
  "frameset",
  "object",
  "embed",
  "applet",
  "audio",
  "video",
  "meta",
  "link",
  "base",
  "form",
  "input",
  "button",
  "textarea",
]);

const URL_ATTRS = new Set(["href", "xlink:href", "src", "action", "formaction"]);

function isSafeDataImage(v: string): boolean {
  return /^data:image\/(png|jpe?g|gif|webp);base64,[a-z0-9+/=\s]+$/i.test(v);
}

function isDangerousUri(v: string): boolean {
  const compact = v.replace(/[\u0000-\u0020]+/g, "");
  return (
    /^(javascript|vbscript):/i.test(compact) ||
    /^data:(?!image\/(png|jpe?g|gif|webp);base64,)/i.test(compact)
  );
}

/** 补齐 HTML 风格 SVG 缺失的命名空间声明，避免严格 XML 解析因未声明 xlink: 报错。 */
function ensureSvgNamespaces(raw: string): string {
  const match = /<svg\b[^>]*>/i.exec(raw);
  if (!match) return raw;
  let openTag = match[0];
  if (!/\bxmlns\s*=/i.test(openTag)) {
    openTag = openTag.replace(/^<svg\b/i, `<svg xmlns="${SVG_NS}"`);
  }
  if (/\bxlink:/i.test(raw) && !/\bxmlns:xlink\s*=/i.test(openTag)) {
    openTag = openTag.replace(/^<svg\b/i, `<svg xmlns:xlink="${XLINK_NS}"`);
  }
  if (openTag === match[0]) return raw;
  return raw.slice(0, match.index) + openTag + raw.slice(match.index + match[0].length);
}

function removeAttr(el: Element, attr: Attr) {
  if (attr.namespaceURI && attr.localName) {
    try {
      el.removeAttributeNS(attr.namespaceURI, attr.localName);
    } catch {}
  }
  el.removeAttribute(attr.name);
}

function setAttr(el: Element, attr: Attr, value: string) {
  if (attr.namespaceURI) {
    el.setAttributeNS(attr.namespaceURI, attr.name, value);
  } else {
    el.setAttribute(attr.name, value);
  }
}

/**
 * 清洗电子书 SVG 页面并注入自适应 viewBox：
 * 1. 使用 DOMParser 按 image/svg+xml 解析，解析失败或根节点非 <svg> 时返回空白安全画布
 * 2. 移除 script / foreignObject / iframe / object / embed 等可执行与嵌入节点
 * 3. 移除所有 on* 事件属性、危险 style 表达式及 javascript: / data:text/html 等非白名单协议
 * 4. 将 <image> / <feImage> 的 http(s):// 图片外链统一改写为 imgUrl(...) 防盗链代理地址
 */
export function sanitizeEbookSvg(
  page: EbookPage,
  rewriteImage: (u: string) => string = imgUrl,
): string {
  const safeW = Number.isFinite(page.width) && page.width > 0 ? page.width : 640;
  const safeH = Number.isFinite(page.height) && page.height > 0 ? page.height : 860;
  const emptySvg = `<svg xmlns="${SVG_NS}" viewBox="0 0 ${safeW} ${safeH}" preserveAspectRatio="xMidYMin meet"></svg>`;

  if (!page.svg || typeof DOMParser === "undefined") {
    return emptySvg;
  }

  const normalized = ensureSvgNamespaces(page.svg.trim());
  const doc = new DOMParser().parseFromString(normalized, "image/svg+xml");
  if (doc.querySelector("parsererror")) {
    return emptySvg;
  }

  const root = doc.documentElement;
  if (!root || root.localName.toLowerCase() !== "svg") {
    return emptySvg;
  }

  // 先快照全部后代元素，避免边遍历边删除跳过兄弟节点
  const elements = [root, ...Array.from(root.querySelectorAll("*"))];
  for (const el of elements) {
    const tag = el.localName.toLowerCase();
    if (el !== root && FORBIDDEN_TAGS.has(tag)) {
      el.remove();
      continue;
    }

    if (tag === "style" && el.textContent) {
      el.textContent = el.textContent
        .replace(/@import\b[^;]*;?/gi, "")
        .replace(/expression\s*\([^)]*\)/gi, "")
        .replace(/url\s*\(\s*['"]?\s*(?:javascript|vbscript|data:text\/html)[^)]*\)/gi, "");
    }

    for (const attr of Array.from(el.attributes)) {
      const lowerName = attr.name.toLowerCase();
      const localLower = (attr.localName || attr.name).toLowerCase();
      const val = attr.value.trim();

      if (lowerName.startsWith("on") || localLower.startsWith("on") || lowerName === "srcdoc") {
        removeAttr(el, attr);
        continue;
      }

      if (lowerName === "style") {
        if (/expression\s*\(|javascript:|vbscript:|-moz-binding|@import/i.test(val)) {
          removeAttr(el, attr);
        }
        continue;
      }

      const isHref = lowerName === "href" || lowerName === "xlink:href" || localLower === "href";
      if (isHref || URL_ATTRS.has(lowerName)) {
        if (isDangerousUri(val)) {
          removeAttr(el, attr);
          continue;
        }

        if (tag === "image" || tag === "feimage") {
          if (/^https?:\/\//i.test(val)) {
            setAttr(el, attr, rewriteImage(val));
          } else if (/^\/api\/img\b/.test(val) || isSafeDataImage(val)) {
            setAttr(el, attr, val);
          } else {
            removeAttr(el, attr);
          }
          continue;
        }

        // 其他元素（如 <use href="#glyph"> / <a href="https://...">）：仅允许页内 #锚点 或 http(s)://
        if (val.startsWith("#") || /^https?:\/\//i.test(val)) {
          continue;
        }
        removeAttr(el, attr);
        continue;
      }

      // 防止在 SVG 动画属性（values / from / to 等）中夹带危险 URI
      if (isDangerousUri(val)) {
        removeAttr(el, attr);
      }
    }
  }

  root.removeAttribute("width");
  root.removeAttribute("height");
  root.setAttribute("viewBox", `0 0 ${safeW} ${safeH}`);
  root.setAttribute("preserveAspectRatio", "xMidYMin meet");

  return new XMLSerializer().serializeToString(root);
}

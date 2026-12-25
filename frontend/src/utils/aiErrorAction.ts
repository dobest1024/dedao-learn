/**
 * 将 AI / 生图 / 视频 / 向量调用的错误文本分类为可直达设置的引导动作（S-5）。
 * 严禁在 detail 或返回值中透出密钥、Token 或完整报错堆栈。
 */

export type AiSettingsSection = "ai" | "image" | "video" | "embedding";

export interface AiErrorGuidance {
  kind: "unconfigured" | "auth" | "quota" | "cli_login";
  section: AiSettingsSection;
  ctaLabel: string;
  detail?: string;
}

const IMAGE_HINT_RE = /(生图|绘图|图像生成|文生图|image[\s_-]*gen|dall-?e|flux|imagen|cogview|sdxl)/i;
const VIDEO_HINT_RE = /(视频生成|讲解视频|文生视频|video[\s_-]*gen|sora|kling|veo|runway|seedance)/i;
const EMBEDDING_HINT_RE = /(向量模型|语义向量|embedding|embeddings|rerank)/i;

const CLI_AGENT_RE = /\b(claude|codex|gemini|agy|antigravity|kimi|qwen|opencode|cli)\b/i;
const CLI_LOGIN_STATE_RE =
  /(not\s+logged\s+in|needs?\s+login|login\s+required|please\s+log\s*in|oauth\s*(expired|invalid|required|failed)?|unauthenticated|sign\s+in|未登录|需先登录|请先登录|登录已过期|重新登录|授权已?过期)/i;
const STRONG_CLI_LOGIN_RE = /(oauth[\s_-]*(expired|invalid|required|revoked)|登录已过期|需先登录|授权已?过期)/i;

const AUTH_RE =
  /(\b401\b|\b403\b|invalid[\s_-]*api[\s_-]*key|incorrect[\s_-]*api[\s_-]*key|api[\s_-]*key.{0,16}(invalid|expired|wrong|incorrect|unauthorized|forbidden|无效|错误|过期|不合法)|unauthorized|forbidden|authentication\s*(failed|error)|token\s*(expired|invalid)|jwt\s*expired|permission\s*denied|access\s*denied|鉴权失败|认证失败|密钥无效|密钥错误|无权限|身份验证失败)/i;

const QUOTA_RE =
  /(\b429\b|rate[\s_-]*limit|too\s+many\s+requests|quota[\s_-]*(exceeded|exhausted|insufficient)?|insufficient[\s_-]*(quota|balance|credit|funds)|balance.{0,10}(insufficient|low|empty)|billing|arrearage|exceeded\s+your\s+current\s+quota|余额不足|额度不足|配额不足|配额已用尽|请求过于频繁|触发限流|限流|欠费|调用次数上限)/i;

const UNCONFIGURED_RE =
  /(未配置|尚未配置|请先配置|没有配置|未设置|未填写.{0,8}(key|密钥|地址)|请先填写|not\s+configured|no\s+(ai\s+)?provider|missing\s+api\s*key|api[\s_-]*key\s+is\s+(required|missing)|no\s+api\s*key|model\s+not\s+configured)/i;

function resolveSection(message: string, defaultSection: AiSettingsSection): AiSettingsSection {
  if (defaultSection !== "ai") return defaultSection;
  if (VIDEO_HINT_RE.test(message)) return "video";
  if (IMAGE_HINT_RE.test(message)) return "image";
  if (EMBEDDING_HINT_RE.test(message)) return "embedding";
  return "ai";
}

function ctaFor(kind: AiErrorGuidance["kind"], section: AiSettingsSection): string {
  switch (section) {
    case "image":
      return "前往生图设置";
    case "video":
      return "前往视频设置";
    case "embedding":
      return "前往向量设置";
    case "ai":
    default:
      if (kind === "cli_login") return "前往重新登录 CLI";
      if (kind === "auth") return "前往检查密钥";
      if (kind === "quota") return "前往切换模型";
      return "前往配置 AI";
  }
}

export function classifyAiError(
  message?: string | null,
  defaultSection: AiSettingsSection = "ai",
): AiErrorGuidance | null {
  const text = (message || "").trim();
  if (!text) return null;

  const section = resolveSection(text, defaultSection);

  // 1. CLI Agent 登录/授权失效优先识别，避免被宽泛的 auth 规则抢占
  if ((CLI_AGENT_RE.test(text) && CLI_LOGIN_STATE_RE.test(text)) || STRONG_CLI_LOGIN_RE.test(text)) {
    return {
      kind: "cli_login",
      section,
      ctaLabel: ctaFor("cli_login", section),
      detail: "本机 CLI Agent 需要登录或授权已过期，请在设置中重新登录后重试。",
    };
  }

  // 2. 限流 / 余额 / 配额
  if (QUOTA_RE.test(text)) {
    return {
      kind: "quota",
      section,
      ctaLabel: ctaFor("quota", section),
      detail: "当前模型配额不足、余额耗尽或触发限流，可在设置中切换模型或稍后再试。",
    };
  }

  // 3. 未配置（放在 auth 前，防止 "api key is missing" 被误判为 401）
  if (UNCONFIGURED_RE.test(text)) {
    return {
      kind: "unconfigured",
      section,
      ctaLabel: ctaFor("unconfigured", section),
      detail: "尚未完成对应模型服务配置，点击前往设置即可开启。",
    };
  }

  // 4. 鉴权失败 / 密钥无效
  if (AUTH_RE.test(text)) {
    return {
      kind: "auth",
      section,
      ctaLabel: ctaFor("auth", section),
      detail: "API Key 无效、已过期或权限不足，请在设置中重新核对密钥。",
    };
  }

  return null;
}

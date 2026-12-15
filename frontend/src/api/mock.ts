/**
 * 前端内存 mock 后端（`?mock=1` 开启）。只用于开发与演示，数据纯虚构。
 * 实现与 CONTRACT §4 同形的路由，供 client.ts 的 request() 调用。
 */
import type {
  Account,
  Block,
  Category,
  Chapter,
  CourseDetail,
  Highlight,
  HighlightColor,
  Lesson,
  LessonDetail,
  LessonKind,
  Product,
  RecentItem,
  Settings,
  Stats,
  User,
} from "./client";
import { ApiError } from "./client";

const now = () => Math.floor(Date.now() / 1000);
const DAY = 86400;

let seed = 7;
function rand() {
  seed = (seed * 16807) % 2147483647;
  return (seed - 1) / 2147483646;
}

const COVER_COLORS = ["#2f4858", "#86624a", "#3b5d50", "#6b4c7a", "#a0522d", "#33415c", "#5c6b3b", "#7a3b3b"];
function cover(title: string, i: number, tall = false): string {
  const c = COVER_COLORS[i % COVER_COLORS.length];
  const w = 300;
  const h = tall ? 420 : 300;
  const t = title.slice(0, 6);
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}"><rect width="100%" height="100%" fill="${c}"/><rect x="18" y="18" width="${w - 36}" height="${h - 36}" fill="none" stroke="rgba(255,255,255,.35)"/><text x="50%" y="46%" font-family="Songti SC, serif" font-size="34" fill="#fff" text-anchor="middle">${t}</text><text x="50%" y="${h - 40}" font-family="sans-serif" font-size="14" fill="rgba(255,255,255,.7)" text-anchor="middle">DEDAO</text></svg>`;
  return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
}

const COURSE_TITLES = [
  ["薛兆丰的经济学课", "薛兆丰", "经济学"],
  ["吴军·科技史纲60讲", "吴军", "科技"],
  ["刘润·5分钟商学院", "刘润", "商业"],
  ["万维钢·精英日课", "万维钢", "认知"],
  ["卓克·科学思维课", "卓克", "科学"],
  ["何帆·变量", "何帆", "经济学"],
  ["香帅的北大金融学课", "香帅", "经济学"],
  ["梁宁·产品思维30讲", "梁宁", "商业"],
  ["施展·中国史纲", "施展", "历史"],
  ["王立铭·生命科学50讲", "王立铭", "科学"],
];
const ODOB_TITLES = [
  ["人类简史", "尤瓦尔·赫拉利"],
  ["思考，快与慢", "丹尼尔·卡尼曼"],
  ["原则", "瑞·达利欧"],
  ["枪炮、病菌与钢铁", "贾雷德·戴蒙德"],
  ["反脆弱", "纳西姆·塔勒布"],
  ["置身事内", "兰小欢"],
];
const EBOOK_TITLES = [
  ["三体", "刘慈欣"],
  ["穷查理宝典", "彼得·考夫曼"],
  ["人生的智慧", "叔本华"],
  ["乡土中国", "费孝通"],
];

const products: Product[] = [];
COURSE_TITLES.forEach(([title, author, group], i) => {
  const total = 30 + Math.floor(rand() * 200);
  products.push({
    enid: `c${i + 1}`,
    category: "bauhinia",
    title,
    author,
    intro: `${author}老师带你系统学习${group}的核心思想，用一年时间建立完整的知识框架。`,
    cover: cover(title, i),
    progress: Math.floor(rand() * 100),
    totalCount: total,
    publishCount: i % 3 === 0 ? Math.floor(total * 0.7) : total,
    isFinished: i % 3 !== 0,
    remoteGroup: i < 7 ? group : "",
    customGroup: i === 1 ? "本月在学" : "",
    pinned: i === 0,
    lastStudiedAt: now() - i * DAY * 2,
    kind: "course",
  });
});
ODOB_TITLES.forEach(([title, author], i) => {
  products.push({
    enid: `o${i + 1}`,
    category: "odob",
    title,
    author,
    intro: `用 30 分钟听懂《${title}》的核心内容。`,
    cover: cover(title, i + 3),
    progress: i % 2 ? 100 : Math.floor(rand() * 90),
    totalCount: 1,
    publishCount: 1,
    isFinished: true,
    remoteGroup: i < 3 ? "社科经典" : "",
    customGroup: "",
    pinned: false,
    lastStudiedAt: now() - (i + 3) * DAY,
    kind: i === 5 ? "odobGroup" : "odob",
    aliasId: `alias${i + 1}`,
  });
});
EBOOK_TITLES.forEach(([title, author], i) => {
  products.push({
    enid: `e${i + 1}`,
    category: "ebook",
    title,
    author,
    intro: `电子书《${title}》`,
    cover: cover(title, i + 5, true),
    progress: Math.floor(rand() * 60),
    totalCount: 0,
    publishCount: 0,
    isFinished: true,
    remoteGroup: "",
    customGroup: "",
    pinned: false,
    lastStudiedAt: now() - (i + 5) * DAY,
    kind: "ebook",
  });
});

const PARAS = [
  "真正的学习不是把知识装进脑袋，而是让它改变你看待世界的方式。每一次理解，都是对旧有观念的一次修订。",
  "经济学的第一课是：资源是稀缺的。正因为稀缺，我们才必须选择；而每一个选择，都意味着放弃。放弃掉的最大价值，就是成本。",
  "科学思维的核心不是记住结论，而是知道结论是怎么来的，以及在什么条件下它会失效。",
  "复利不仅存在于金钱里，也存在于知识里。今天多理解一个概念，明天就能多连接一片网络。",
  "我们常常高估一年能做成的事，却低估十年能做成的事。长期主义，本质上是对时间的信任。",
  "好的问题比好的答案更稀缺。一个好问题能让你在信息的海洋里迅速找到方向。",
];

function lessonsFor(p: Product): Chapter[] {
  if (p.category === "odob" && p.kind === "odob") {
    return [
      {
        id: "",
        title: "",
        lessons: [mkLesson(p, 0, p.aliasId || p.enid, `《${p.title}》精华解读`, "odob")],
      },
    ];
  }
  if (p.kind === "odobGroup") {
    return [
      {
        id: "",
        title: "",
        lessons: [0, 1, 2, 3].map((i) => mkLesson(p, i, `${p.enid}-l${i + 1}`, `名家讲书 · 第 ${i + 1} 讲`, "odob")),
      },
    ];
  }
  const chapters: Chapter[] = [];
  let n = 0;
  for (let c = 0; c < 4; c++) {
    const lessons: Lesson[] = [];
    for (let j = 0; j < 6; j++) {
      lessons.push(mkLesson(p, n, `${p.enid}-l${n + 1}`, `${String(n + 1).padStart(2, "0")}｜${LESSON_NAMES[n % LESSON_NAMES.length]}`, "course"));
      n++;
    }
    chapters.push({ id: `ch${c + 1}`, title: `第${"一二三四"[c]}章 · ${CHAPTER_NAMES[c]}`, lessons });
  }
  return chapters;
}
const CHAPTER_NAMES = ["基本框架", "核心概念", "方法与工具", "实践与应用"];
const LESSON_NAMES = [
  "为什么要学这门课",
  "稀缺与选择",
  "成本是放弃的最大代价",
  "边际思维",
  "看不见的手",
  "价格的本质",
  "信息与信任",
  "复利的力量",
  "长期主义",
  "第一性原理",
  "如何提出好问题",
  "认知的边界",
];

function mkLesson(p: Product, i: number, enid: string, title: string, kind: LessonKind): Lesson {
  return {
    enid,
    kind,
    title,
    summary: PARAS[i % PARAS.length].slice(0, 40),
    orderNum: i + 1,
    duration: 600 + ((i * 97) % 900),
    publishTime: now() - (100 - i) * DAY,
    isRead: i < 5,
    hasVideo: i === 2,
    highlightCount: i % 4 === 1 ? 2 : 0,
    audioCached: i % 5 === 0,
    listenPosition: i === 5 ? 120 : 0,
  };
}

const lessonIndex = new Map<string, { p: Product; l: Lesson }>();
for (const p of products) {
  if (p.category === "ebook") continue;
  for (const ch of lessonsFor(p)) for (const l of ch.lessons) lessonIndex.set(l.enid, { p, l });
}

function blocksFor(l: Lesson): Block[] {
  const blocks: Block[] = [
    { type: "paragraph", text: "你好，欢迎来到今天的课程。", runs: [{ text: "你好，欢迎来到今天的课程。" }] },
    { type: "header", level: 2, text: "一、问题的提出", runs: [{ text: "一、问题的提出" }] },
  ];
  for (let i = 0; i < 3; i++) {
    const t = PARAS[(l.orderNum + i) % PARAS.length];
    blocks.push({ type: "paragraph", text: t, runs: [{ text: t }] });
  }
  blocks.push({
    type: "elite",
    text: "划重点：选择意味着放弃，放弃的最大价值就是成本。",
    runs: [{ text: "划重点：选择意味着放弃，放弃的最大价值就是成本。", bold: true }],
  });
  blocks.push({ type: "header", level: 2, text: "二、深入理解", runs: [{ text: "二、深入理解" }] });
  for (let i = 3; i < 6; i++) {
    const t = PARAS[(l.orderNum + i) % PARAS.length];
    blocks.push({ type: "paragraph", text: t, runs: [{ text: t }] });
  }
  blocks.push({ type: "blockquote", text: "知识的价值在于连接。", runs: [{ text: "知识的价值在于连接。" }] });
  return blocks;
}

const COLORS: HighlightColor[] = ["amber", "celadon", "indigo", "crimson"];
let hlSeq = 0;
const highlights: Highlight[] = [];
{
  const entries = [...lessonIndex.values()].slice(0, 40);
  entries.forEach(({ p, l }, i) => {
    if (i % 3) return;
    const text = PARAS[i % PARAS.length];
    const start = 0;
    const end = Math.min(text.length, 20 + (i % 10));
    highlights.push({
      id: `h${++hlSeq}`,
      productEnid: p.enid,
      productTitle: p.title,
      lessonEnid: l.enid,
      lessonKind: l.kind,
      lessonTitle: l.title,
      author: p.author,
      blockIndex: 2,
      startOffset: start,
      endOffset: end,
      text: text.slice(start, end),
      note: i % 2 ? "这句话值得反复读。和之前学到的机会成本概念呼应。" : "",
      audioTime: i % 4 === 0 ? 125 + i : -1,
      color: COLORS[i % 4],
      isQuote: i % 2 === 0,
      createdAt: now() - i * DAY,
      updatedAt: now() - i * DAY,
    });
  });
}

let loggedIn = true;
const user: User = { uidHazy: "u_mock", nickname: "细品同学", avatar: "", todayStudyTime: 1260, studySerialDays: 12 };
let accounts: Account[] = [
  { uidHazy: "u_mock", name: "细品同学", avatar: "", active: true },
  { uidHazy: "u_mock2", name: "备用账号", avatar: "", active: false },
];
let settings: Settings = {
  theme: "frost-amber",
  colorMode: "light",
  readerFont: "serif",
  readerFontSize: 18,
  readerLineHeight: 1.9,
  readerWidth: 680,
  ai: { baseUrl: "https://api.deepseek.com/v1", model: "deepseek-chat", hasKey: false },
};
let qrPolls = 0;

function me() {
  return loggedIn ? { loggedIn: true, user } : { loggedIn: false };
}

function statsData(): Stats {
  const days = [];
  const today = new Date();
  for (let i = 363; i >= 0; i--) {
    const d = new Date(today.getTime() - i * DAY * 1000);
    const r = rand();
    const seconds = r < 0.35 ? 0 : Math.floor(r * r * 5400);
    days.push({ date: d.toISOString().slice(0, 10), seconds });
  }
  const hours = Array.from({ length: 24 }, (_, h) =>
    Math.floor((Math.exp(-((h - 8) ** 2) / 6) + Math.exp(-((h - 22) ** 2) / 4) * 1.2 + 0.05) * 20000),
  );
  const total = days.reduce((a, b) => a + b.seconds, 0);
  return {
    totalSeconds: total,
    todaySeconds: 1260,
    streakDays: 12,
    activeDays: days.filter((d) => d.seconds > 0).length,
    lessonsRead: 186,
    highlightCount: highlights.length,
    days,
    hours,
    modalities: { read: Math.floor(total * 0.45), listen: Math.floor(total * 0.42), ebook: Math.floor(total * 0.13) },
    topProducts: products.slice(0, 5).map((p, i) => ({ enid: p.enid, title: p.title, cover: p.cover, seconds: 40000 - i * 6000 })),
  };
}

const delay = (ms: number) => new Promise((r) => setTimeout(r, ms));

export async function mockHandle(method: string, fullPath: string, body: any): Promise<unknown> {
  await delay(80);
  const [path, query = ""] = fullPath.split("?");
  const q = new URLSearchParams(query);
  const seg = path.split("/").filter(Boolean).slice(1).map(decodeURIComponent); // drop 'api'
  const key = `${method} /${seg.join("/")}`;

  const needAuth = !["app", "auth"].includes(seg[0]);
  if (needAuth && !loggedIn) throw new ApiError("unauthorized", "请先登录");

  switch (true) {
    case key === "GET /app/info":
      return { version: "0.1.0-mock", dataDir: "~/.dedao-learn", loggedIn, ffmpeg: true, aiConfigured: settings.ai.hasKey };
    case key === "GET /auth/me":
      return me();
    case key === "GET /auth/accounts":
      return loggedIn ? accounts : [];
    case key === "POST /auth/qrcode":
      qrPolls = 0;
      return { sessionId: "qr1", qrImage: cover("扫码登录", 0), expiresAt: now() + 120 };
    case seg[0] === "auth" && seg[1] === "qrcode" && method === "GET":
      qrPolls++;
      return { status: "waiting" };
    case key === "POST /auth/cookie":
    case key === "POST /auth/import":
      loggedIn = true;
      return me();
    case key === "GET /auth/local-sessions":
      return [
        { uidHazy: "u_mock", name: "细品同学", avatar: "", source: "~/tools/dedao-dl/config.json" },
        { uidHazy: "u_mock2", name: "备用账号", avatar: "", source: "~/tools/dedao-dl/config.json" },
      ];
    case key === "POST /auth/switch":
      accounts = accounts.map((a) => ({ ...a, active: a.uidHazy === body?.uidHazy }));
      return me();
    case key === "POST /auth/logout":
      loggedIn = false;
      return me();

    case key === "GET /library/counts":
      return (["bauhinia", "odob", "ebook"] as Category[]).map((c) => ({
        category: c,
        name: { bauhinia: "课程", odob: "听书", ebook: "电子书" }[c],
        count: products.filter((p) => p.category === c).length,
      }));
    case key === "GET /library": {
      await delay(q.get("refresh") === "1" ? 600 : 0);
      return products.filter((p) => p.category === q.get("category"));
    }
    case seg[0] === "products" && method === "PATCH": {
      const p = products.find((x) => x.enid === seg[1]);
      if (!p) throw new ApiError("not_found", "课程不存在");
      Object.assign(p, body);
      return p;
    }
    case key === "GET /recent":
      return [...products]
        .sort((a, b) => b.lastStudiedAt - a.lastStudiedAt)
        .slice(0, 8)
        .map<RecentItem>((p) => {
          const first = p.category === "ebook" ? undefined : lessonsFor(p)[0]?.lessons[Math.min(3, lessonsFor(p)[0].lessons.length - 1)];
          return {
            enid: p.enid,
            category: p.category,
            title: p.title,
            cover: p.cover,
            lastStudiedAt: p.lastStudiedAt,
            lastLesson: first ? { enid: first.enid, title: first.title } : undefined,
            progress: p.progress,
          };
        });

    case seg[0] === "course" && method === "GET": {
      const p = products.find((x) => x.enid === seg[1]);
      if (!p) throw new ApiError("not_found", "课程不存在");
      const d: CourseDetail = {
        product: p,
        intro: p.intro,
        lecturer: { name: p.author, title: "得到 App 主讲人", avatar: "" },
        chapters: lessonsFor(p),
      };
      return d;
    }
    case seg[0] === "lesson" && seg.length === 3 && method === "GET": {
      const hit = lessonIndex.get(seg[2]);
      if (!hit) throw new ApiError("not_found", "单讲不存在");
      const all = lessonsFor(hit.p).flatMap((c) => c.lessons);
      const idx = all.findIndex((l) => l.enid === hit.l.enid);
      const d: LessonDetail = {
        lesson: hit.l,
        productEnid: hit.p.enid,
        productTitle: hit.p.title,
        author: hit.p.author,
        blocks: blocksFor(hit.l),
        audio: { src: "", duration: hit.l.duration, title: hit.l.title },
        prevEnid: all[idx - 1]?.enid,
        nextEnid: all[idx + 1]?.enid,
      };
      return d;
    }
    case seg[0] === "lesson" && seg[3] === "comments":
      return {
        list: [1, 2, 3].map((i) => ({
          id: `cm${i}`,
          author: `学员${i}`,
          avatar: "",
          content: "这一讲让我重新理解了成本的含义，原来放弃的东西才是真正的代价。",
          likes: 120 - i * 30,
          reply: i === 1 ? "说得好，继续保持思考。" : "",
          replyAuthor: i === 1 ? "主讲人" : "",
          createTime: now() - i * DAY,
        })),
        hasMore: false,
      };
    case seg[0] === "lesson" && seg[3] === "progress":
      return {};
    case seg[0] === "media" && seg[1] === "downloads":
      return [
        { enid: "c1-l1", title: "01｜为什么要学这门课", status: "done" },
        { enid: "c1-l2", title: "02｜稀缺与选择", status: "running" },
      ];
    case seg[0] === "media" && seg[4] === "download":
      return { status: "queued" };

    case key === "GET /highlights": {
      let list = [...highlights];
      const prod = q.get("product"),
        les = q.get("lesson"),
        color = q.get("color"),
        kw = q.get("q");
      if (prod) list = list.filter((h) => h.productEnid === prod);
      if (les) list = list.filter((h) => h.lessonEnid === les);
      if (color) list = list.filter((h) => h.color === color);
      if (kw) list = list.filter((h) => h.text.includes(kw) || h.note.includes(kw));
      const total = list.length;
      const off = Number(q.get("offset") || 0);
      const lim = Number(q.get("limit") || 200);
      return { list: list.slice(off, off + lim), total };
    }
    case key === "POST /highlights": {
      const h: Highlight = { ...body, id: `h${++hlSeq}`, createdAt: now(), updatedAt: now() };
      highlights.unshift(h);
      return h;
    }
    case seg[0] === "highlights" && method === "PATCH": {
      const h = highlights.find((x) => x.id === seg[1]);
      if (!h) throw new ApiError("not_found", "划线不存在");
      Object.assign(h, body, { updatedAt: now() });
      return h;
    }
    case seg[0] === "highlights" && method === "DELETE": {
      const i = highlights.findIndex((x) => x.id === seg[1]);
      if (i >= 0) highlights.splice(i, 1);
      return {};
    }

    case key === "GET /walk": {
      const f = q.get("filter") || "all";
      const pool = highlights.filter((h) => (f === "note" ? !!h.note : true));
      if (f === "elite" || (f === "all" && rand() < 0.3)) {
        const [first] = [...lessonIndex.values()].slice(Math.floor(rand() * 20));
        return {
          kind: "elite",
          elite: {
            text: "选择意味着放弃，放弃的最大价值就是成本。",
            lessonEnid: first.l.enid,
            lessonKind: first.l.kind,
            lessonTitle: first.l.title,
            productEnid: first.p.enid,
            productTitle: first.p.title,
            author: first.p.author,
          },
        };
      }
      if (!pool.length) return null;
      return { kind: "highlight", highlight: pool[Math.floor(rand() * pool.length)] };
    }
    case key === "GET /search": {
      const kw = q.get("q") || "";
      return {
        products: products.filter((p) => p.title.includes(kw) || p.author.includes(kw)).slice(0, 5),
        lessons: [...lessonIndex.values()]
          .filter(({ l }) => l.title.includes(kw))
          .slice(0, 8)
          .map(({ p, l }) => ({
            enid: l.enid,
            kind: l.kind,
            title: l.title,
            productEnid: p.enid,
            productTitle: p.title,
            snippet: l.summary.replace(kw, `<mark>${kw}</mark>`),
          })),
        highlights: highlights.filter((h) => h.text.includes(kw) || h.note.includes(kw)).slice(0, 6),
      };
    }
    case key === "POST /study/pulse":
      return {};
    case key === "GET /stats":
      seed = 11;
      return statsData();
    case key === "GET /settings":
      return settings;
    case key === "PUT /settings": {
      const { apiKey, ...ai } = body.ai || {};
      settings = { ...settings, ...body, ai: { ...settings.ai, ...ai, hasKey: settings.ai.hasKey || !!apiKey } };
      return settings;
    }
    case key === "POST /posters":
      return { path: "~/.dedao-learn/posters/mock.png" };
    case key === "POST /posters/clipboard":
    case key === "POST /reveal":
      return {};

    case seg[0] === "ebook" && seg[2] === "info": {
      const p = products.find((x) => x.enid === seg[1]);
      return {
        title: p?.title || "电子书",
        author: p?.author || "",
        cover: p?.cover || "",
        chapters: [1, 2, 3, 4, 5].map((i) => ({ chapterId: `ec${i}`, title: `第 ${i} 章`, index: i })),
      };
    }
    case seg[0] === "ebook" && seg[2] === "pages": {
      const w = Number(q.get("w") || 600),
        h = Number(q.get("h") || 800);
      const page = (n: number) => ({
        svg: `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}"><text x="40" y="80" font-size="22" font-family="serif">${q.get("chapterId")} · 第 ${n} 页</text><text x="40" y="130" font-size="16" font-family="serif">${PARAS[n % PARAS.length]}</text></svg>`,
        width: w,
        height: h,
      });
      return { pages: [1, 2, 3].map(page), isEnd: true, nextIndex: 0, cached: true };
    }
    case seg[0] === "ebook" && seg[2] === "notes":
      return [{ text: PARAS[0], note: "好句", chapterTitle: "第 1 章", createTime: now() - DAY }];
  }
  throw new ApiError("not_found", `mock 未实现：${key}`);
}

export async function mockStream(
  _path: string,
  body: any,
  onDelta: (d: string, full: string) => void,
  signal?: AbortSignal,
): Promise<string> {
  const text = body?.question
    ? `关于「${String(body.question).slice(0, 20)}」：这一讲的核心是**机会成本**。\n\n1. 选择意味着放弃；\n2. 放弃的最大价值就是成本；\n3. 沉没成本不是成本。\n\n（mock 回答）`
    : `## 本讲导读\n\n- **核心论点**：资源稀缺，选择即放弃。\n- **行动建议**：下次决策前，写下你放弃了什么。\n\n（mock 导读）`;
  let full = "";
  for (const ch of text.match(/.{1,4}/gs) || []) {
    if (signal?.aborted) throw new DOMException("aborted", "AbortError");
    await delay(25);
    full += ch;
    onDelta(ch, full);
  }
  return full;
}

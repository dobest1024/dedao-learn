/**
 * 前端内存 mock 后端（`?mock=1` 开启）。只用于开发与演示，数据纯虚构。
 * 实现与 CONTRACT §4 同形的路由，供 client.ts 的 request() 调用。
 */
import type {
  Account,
  ActionItem,
  ReviewCard,
  AiAgentInfo,
  AiImageArtifact,
  AiImageConfig,
  AiProviderItem,
  AiProvidersResp,
  AiVideoConfig,
  AiVideoJob,
  Block,
  CardDeck,
  CardSlide,
  CatalogFilterResp,
  CatalogItem,
  CatalogOption,
  Category,
  Chapter,
  Comment,
  CommentPage,
  CommentReply,
  CommentReplyPage,
  CommentTab,
  CommentTopic,
  CourseDetail,
  CoursePrefetchStatus,
  EbookDetail,
  FollowState,
  Highlight,
  HighlightColor,
  Lesson,
  LessonDetail,
  LessonKind,
  Product,
  ProductKind,
  RecentItem,
  ReportReason,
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
    inLibrary: true,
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
    inLibrary: true,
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
    inLibrary: true,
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

function mkLesson(p: Product, i: number, enid: string, title: string, kind: LessonKind, isFreeTry?: boolean): Lesson {
  const isRead = i < 5 && p.progress > 0;
  return {
    enid,
    kind,
    title,
    summary: PARAS[i % PARAS.length].slice(0, 40),
    orderNum: i + 1,
    duration: 600 + ((i * 97) % 900),
    publishTime: now() - (100 - i) * DAY,
    isRead,
    hasVideo: i === 2,
    highlightCount: i % 4 === 1 && p.progress > 0 ? 2 : 0,
    audioCached: i % 5 === 0 && p.progress > 0,
    listenPosition: i === 5 && p.progress > 0 ? 120 : 0,
    isFreeTry,
    contentCached: isRead,
  };
}

// ───────────────────── 官方全库 Mock 数据 ─────────────────────

const CATALOG_NAVIGATIONS: CatalogOption[] = [
  { name: "全部分类", value: "" },
  {
    name: "心理学",
    value: "nav_psych",
    subOptions: [
      { name: "全部", value: "" },
      { name: "认知与行为", value: "lbl_psych_cog" },
      { name: "情绪与压力", value: "lbl_psych_emo" },
      { name: "亲密与人际", value: "lbl_psych_rel" },
      { name: "社会心理学", value: "lbl_psych_soc" },
    ],
  },
  { name: "自然科学", value: "nav_science" },
  { name: "年度日更", value: "nav_daily" },
  {
    name: "金融学",
    value: "nav_finance",
    subOptions: [
      { name: "全部", value: "" },
      { name: "投资理财", value: "lbl_fin_inv" },
      { name: "宏观与货币", value: "lbl_fin_macro" },
      { name: "公司金融", value: "lbl_fin_corp" },
    ],
  },
  { name: "家庭亲子", value: "nav_family" },
  { name: "经济学", value: "nav_econ" },
  { name: "法律", value: "nav_law" },
  { name: "政治学", value: "nav_politics" },
  { name: "管理学", value: "nav_mgmt" },
  { name: "自我提升", value: "nav_growth" },
  { name: "医学与健康", value: "nav_health" },
  { name: "职场", value: "nav_career" },
  { name: "历史", value: "nav_history" },
  { name: "中国历史", value: "nav_cnhistory" },
  { name: "社会学", value: "nav_sociology" },
  { name: "哲学", value: "nav_philo" },
  { name: "科技", value: "nav_tech" },
  { name: "科幻", value: "nav_scifi" },
  { name: "艺术", value: "nav_art" },
  { name: "文学", value: "nav_lit" },
  { name: "互联网", value: "nav_internet" },
  { name: "品牌营销", value: "nav_brand" },
  { name: "商业", value: "nav_biz" },
  { name: "创业", value: "nav_startup" },
];

interface MockCatalogRecord extends CatalogItem {
  navId: string;
  subLabelId: string;
  createdRank: number;
}

const CATALOG_EXTRA_SEED: Array<{
  enid: string;
  kind: ProductKind;
  title: string;
  author: string;
  intro: string;
  navId: string;
  subLabelId?: string;
  episodes: number;
  duration: number;
  score: string;
  learners: number;
  isBuy?: boolean;
}> = [
  {
    enid: "cat_c_psych1",
    kind: "course",
    title: "武志红的心理学课",
    author: "武志红 · 资深心理咨询师",
    intro: "拥有自己说了算的人生，从看见内在关系模式开始。",
    navId: "nav_psych",
    subLabelId: "lbl_psych_rel",
    episodes: 261,
    duration: 0,
    score: "4.8",
    learners: 186420,
  },
  {
    enid: "cat_c_psych2",
    kind: "course",
    title: "陈海贤·自我发展心理学",
    author: "陈海贤 · 浙江大学心理学博士",
    intro: "突破人生瓶颈的心理行动指南，完成从知道到做到的跨越。",
    navId: "nav_psych",
    subLabelId: "lbl_psych_cog",
    episodes: 62,
    duration: 0,
    score: "4.9",
    learners: 98310,
  },
  {
    enid: "cat_o_psych3",
    kind: "odob",
    title: "被讨厌的勇气",
    author: "岸见一郎 / 古贺史健 著 · 成甲 解读",
    intro: "阿德勒心理学哲学课：课题分离，决定我们自身的不是过去的经历。",
    navId: "nav_psych",
    subLabelId: "lbl_psych_emo",
    episodes: 1,
    duration: 1680,
    score: "4.9",
    learners: 214500,
  },
  {
    enid: "cat_e_psych4",
    kind: "ebook",
    title: "蛤蟆先生去看心理医生",
    author: "罗伯特·戴博德",
    intro: "英国经典心理咨询入门书，见证心理疗愈与自我觉醒的真实过程。",
    navId: "nav_psych",
    subLabelId: "lbl_psych_emo",
    episodes: 0,
    duration: 0,
    score: "4.9",
    learners: 142300,
  },
  {
    enid: "cat_c_philo1",
    kind: "course",
    title: "刘擎西方现代思想讲义",
    author: "刘擎 · 华东师范大学政治学系教授",
    intro: "带你理解现代世界的思想底色，回应今天的精神困境。",
    navId: "nav_philo",
    episodes: 45,
    duration: 0,
    score: "4.9",
    learners: 120540,
  },
  {
    enid: "cat_e_lit1",
    kind: "ebook",
    title: "红楼梦（人民文学出版社校注本）",
    author: "曹雪芹 著 / 高鹗 续",
    intro: "中国古典小说巅峰之作，字字看来皆是血，十年辛苦不寻常。",
    navId: "nav_lit",
    episodes: 0,
    duration: 0,
    score: "5.0",
    learners: 88600,
  },
  {
    enid: "cat_og_hist1",
    kind: "odobGroup",
    title: "名家讲书 · 资治通鉴精讲合集",
    author: "张宏杰 等名家联袂解读",
    intro: "12 期深度讲书带你读透中国古代政治智慧与历史得失。",
    navId: "nav_cnhistory",
    episodes: 12,
    duration: 21600,
    score: "4.8",
    learners: 46200,
  },
  {
    enid: "cat_c_fin1",
    kind: "course",
    title: "陆铭·大国经济30讲",
    author: "陆铭 · 上海交通大学特聘教授",
    intro: "从空间政治经济学视角看懂区域经济与城市未来。",
    navId: "nav_finance",
    subLabelId: "lbl_fin_macro",
    episodes: 32,
    duration: 0,
    score: "4.8",
    learners: 54120,
  },
  {
    enid: "cat_c_law1",
    kind: "course",
    title: "何兵的法律思维课",
    author: "何兵 · 中国政法大学教授",
    intro: "用真实案例拆解法律人的证据意识、程序意识与边界意识。",
    navId: "nav_law",
    episodes: 35,
    duration: 0,
    score: "4.7",
    learners: 39800,
  },
  {
    enid: "cat_o_health1",
    kind: "odob",
    title: "为什么要睡觉",
    author: "马修·沃克 著",
    intro: "加州大学伯克利分校睡眠科学家的权威睡眠科普代表作。",
    navId: "nav_health",
    episodes: 1,
    duration: 1540,
    score: "4.9",
    learners: 163200,
  },
  {
    enid: "cat_e_mgmt1",
    kind: "ebook",
    title: "卓有成效的管理者",
    author: "彼得·德鲁克",
    intro: "现代管理学奠基之作：有效性是可以学会的习惯。",
    navId: "nav_mgmt",
    episodes: 0,
    duration: 0,
    score: "4.8",
    learners: 73400,
  },
  {
    enid: "cat_c_daily1",
    kind: "course",
    title: "得到头条 · 年度日更专栏",
    author: "李翔 · 资深商业观察家",
    intro: "每天 10 分钟，洞察全球值得关注的商业、科技与认知新变量。",
    navId: "nav_daily",
    episodes: 365,
    duration: 0,
    score: "",
    learners: 91200,
  },
];

const NAV_MAP_BY_GROUP: Record<string, string> = {
  经济学: "nav_econ",
  科技: "nav_tech",
  商业: "nav_biz",
  认知: "nav_growth",
  科学: "nav_science",
  历史: "nav_cnhistory",
};

const catalogItems: MockCatalogRecord[] = [];
{
  let rank = 1;
  for (const p of products) {
    const itemType = p.kind === "course" ? 66 : p.kind === "ebook" ? 2 : 13;
    const productType = p.kind === "odobGroup" ? 1013 : itemType;
    const navId =
      NAV_MAP_BY_GROUP[p.remoteGroup] ||
      (p.title.includes("三体")
        ? "nav_scifi"
        : p.title.includes("金融") || p.title.includes("查理")
          ? "nav_finance"
          : p.title.includes("叔本华")
            ? "nav_philo"
            : p.title.includes("乡土")
              ? "nav_sociology"
              : p.title.includes("思考")
                ? "nav_psych"
                : "nav_econ");
    catalogItems.push({
      enid: p.enid,
      kind: p.kind,
      itemType,
      productType,
      title: p.title,
      intro: p.intro,
      author: p.kind === "course" ? `${p.author} · 得到主讲人` : p.author,
      cover: p.cover,
      episodeCount: p.kind === "course" ? p.totalCount : p.kind === "odobGroup" ? 4 : 0,
      priceDesc: p.kind === "course" ? "讲" : p.kind === "ebook" ? "电子书会员可读" : "VIP 免费听",
      duration: p.kind === "odob" ? 1560 : 0,
      score: (4.7 + ((rank % 3) * 0.1)).toFixed(1),
      userScoreCount: 320 + rank * 47,
      learnCount: 18500 + rank * 6130,
      isBuy: true,
      isVip: p.kind !== "course",
      hasPlayAuth: true,
      inShelf: true,
      aliasId: p.aliasId,
      navId,
      subLabelId: navId === "nav_psych" ? "lbl_psych_cog" : navId === "nav_finance" ? "lbl_fin_inv" : "",
      createdRank: rank++,
    });
  }

  CATALOG_EXTRA_SEED.forEach((item, idx) => {
    const itemType = item.kind === "course" ? 66 : item.kind === "ebook" ? 2 : 13;
    const productType = item.kind === "odobGroup" ? 1013 : itemType;
    catalogItems.push({
      enid: item.enid,
      kind: item.kind,
      itemType,
      productType,
      title: item.title,
      intro: item.intro,
      author: item.author,
      cover: cover(item.title, idx + 2, item.kind === "ebook" || item.kind === "odob"),
      episodeCount: item.episodes,
      priceDesc: item.kind === "course" ? "讲" : item.kind === "ebook" ? "¥39.99" : "每天听本书",
      duration: item.duration,
      score: item.score,
      userScoreCount: item.score ? 540 + idx * 83 : 0,
      learnCount: item.learners,
      isBuy: Boolean(item.isBuy),
      isVip: item.kind !== "course",
      hasPlayAuth: item.kind !== "course",
      inShelf: false,
      aliasId: item.kind === "odob" ? `alias_${item.enid}` : undefined,
      navId: item.navId,
      subLabelId: item.subLabelId || "",
      createdRank: 100 + idx,
    });
  });
}

const lessonIndex = new Map<string, { p: Product; l: Lesson }>();
const odobProductLessonIndex = new Map<string, { p: Product; l: Lesson }>();
const mockCachedLessonEnids = new Set<string>();
const mockCoursePrefetchStates = new Map<string, "idle" | "running" | "done" | "paused">();
for (const p of products) {
  if (p.category === "ebook") continue;
  for (const ch of lessonsFor(p)) {
    for (const l of ch.lessons) {
      lessonIndex.set(l.enid, { p, l });
      if (l.contentCached) mockCachedLessonEnids.add(l.enid);
      if (p.kind === "odob") odobProductLessonIndex.set(p.enid, { p, l });
    }
  }
}

const catalogProductMap = new Map<string, { product: Product; chapters: Chapter[]; lockedAfter: number }>();
for (const c of catalogItems) {
  if (products.some((p) => p.enid === c.enid)) continue;
  const cat: Category = c.kind === "ebook" ? "ebook" : c.kind === "course" ? "bauhinia" : "odob";
  const fakeProd: Product = {
    enid: c.enid,
    category: cat,
    title: c.title,
    author: c.author.split("·")[0].trim(),
    intro: c.intro,
    cover: c.cover,
    progress: 0,
    totalCount: c.episodeCount || 1,
    publishCount: c.episodeCount || 1,
    isFinished: true,
    remoteGroup: "",
    customGroup: "",
    pinned: false,
    lastStudiedAt: 0,
    kind: c.kind,
    aliasId: c.aliasId,
  };
  let chs: Chapter[] = [];
  if (c.kind === "odob") {
    const l = mkLesson(fakeProd, 0, c.aliasId || `${c.enid}_audio`, `《${c.title}》音频精讲`, "odob", true);
    l.duration = c.duration || 1620;
    chs = [{ id: "", title: "", lessons: [l] }];
  } else if (c.kind === "odobGroup") {
    const ls = [0, 1, 2, 3, 4, 5].map((i) =>
      mkLesson(fakeProd, i, `${c.enid}_g${i + 1}`, `第 ${i + 1} 期｜《${c.title.replace(/^.*·\s*/, "")}》核心导读`, "odob", i < 2),
    );
    chs = [{ id: "", title: "", lessons: ls }];
  } else if (c.kind === "course") {
    chs = [0, 1].map((ci) => ({
      id: `${c.enid}_ch${ci + 1}`,
      title: `第${"一二"[ci]}部分 · ${CHAPTER_NAMES[ci]}`,
      lessons: [0, 1, 2, 3].map((li) => {
        const ord = ci * 4 + li;
        const labelPrefix = ord === 0 ? "发刊词" : `${String(ord).padStart(2, "0")}`;
        return mkLesson(
          fakeProd,
          ord,
          `${c.enid}_l${ord + 1}`,
          `${labelPrefix}｜${LESSON_NAMES[ord % LESSON_NAMES.length]}`,
          "course",
          ord < 2,
        );
      }),
    }));
  }
  const lockedAfter = c.isBuy || c.kind === "odob" ? 999 : 2;
  catalogProductMap.set(c.enid, { product: fakeProd, chapters: chs, lockedAfter });
  for (const ch of chs) {
    for (const l of ch.lessons) {
      lessonIndex.set(l.enid, { p: fakeProd, l });
      if (fakeProd.kind === "odob") odobProductLessonIndex.set(fakeProd.enid, { p: fakeProd, l });
    }
  }
}

function filterCatalogItems(q: URLSearchParams): MockCatalogRecord[] {
  const pt = q.get("productType") || "0";
  const navId = q.get("navigationId") || "";
  const labelId = q.get("labelId") || "";
  const sort = q.get("sort") || "HOT";

  let list = catalogItems.filter((item) => {
    if (pt && pt !== "0") {
      if (pt === "66" && item.itemType !== 66) return false;
      if (pt === "13" && item.itemType !== 13) return false;
      if (pt === "2" && item.itemType !== 2) return false;
    }
    if (navId && item.navId !== navId) return false;
    if (labelId && item.subLabelId !== labelId) return false;
    return true;
  });

  if (sort === "NEW") {
    list = [...list].sort((a, b) => b.createdRank - a.createdRank);
  } else {
    list = [...list].sort((a, b) => b.learnCount - a.learnCount);
  }
  return list;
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
let highlights: Highlight[] = [];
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

let loggedIn =
  typeof window === "undefined" || new URLSearchParams(window.location.search).get("anon") !== "1";
const user: User = { uidHazy: "u_mock", nickname: "细品同学", avatar: "", todayStudyTime: 1260, studySerialDays: 12 };

function mockAvatarSvg(label: string, bg: string): string {
  const ch = label.slice(0, 1);
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="80" viewBox="0 0 80 80"><rect width="80" height="80" rx="40" fill="${bg}"/><text x="50%" y="54%" font-family="sans-serif" font-size="32" font-weight="600" fill="#fff" text-anchor="middle" dominant-baseline="middle">${ch}</text></svg>`;
  return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
}

function mockPhotoSvg(title: string, subtitle: string, bg: string): string {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="640" height="420" viewBox="0 0 640 420"><rect width="640" height="420" fill="${bg}"/><rect x="28" y="28" width="584" height="364" rx="12" fill="rgba(255,255,255,0.12)" stroke="rgba(255,255,255,0.28)"/><text x="320" y="195" font-family="Songti SC, serif" font-size="30" fill="#fff" text-anchor="middle">${title}</text><text x="320" y="242" font-family="sans-serif" font-size="16" fill="rgba(255,255,255,0.8)" text-anchor="middle">${subtitle}</text></svg>`;
  return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
}

const mockTopics: CommentTopic[] = [
  { id: "tp_1", name: "经济学思维", intro: "用成本与激励看日常选择", notesCount: 1842 },
  { id: "tp_2", name: "每日读书打卡", intro: "每天坚持细品一讲", notesCount: 9320 },
  { id: "tp_3", name: "职场与决策", intro: "把课程方法用到工作里", notesCount: 3105 },
  { id: "tp_4", name: "手写笔记分享", intro: "拍下你的纸质或思维导图笔记", notesCount: 764 },
  { id: "tp_5", name: "我的提问", intro: "向主讲人与同学请教", notesCount: 521 },
];

const mockReportReasons: ReportReason[] = [
  { type: 1, info: "广告或垃圾信息", isOther: false },
  { type: 2, info: "人身攻击或不友善内容", isOther: false },
  { type: 3, info: "与课程无关的水贴", isOther: false },
  { type: 4, info: "涉嫌抄袭或侵权", isOther: false },
  { type: 99, info: "其他原因", isOther: true },
];

const mockFollowMap = new Map<string, FollowState>([
  ["u_lin", 0],
  ["u_chen", 1],
  ["u_zhou", 2],
  ["u_wu", 0],
]);

function makeInitialLessonComments(): Comment[] {
  return [
    {
      id: "cm_elite_1",
      author: "林知秋",
      avatar: mockAvatarSvg("林", "#3b5d50"),
      authorUid: "u_lin",
      authorTag: "得到高研院同学",
      isV: true,
      follow: 0,
      content:
        "这一讲把「机会成本」讲透了：成本不是你已经花出去的钱，而是你为了做这件事而放弃的最大价值。\n\n前几天做项目排期，团队一直纠结沉没成本，听完这一讲立刻把视角切换成「接下来两周最值钱的投入是什么」，整个讨论效率高了一倍。",
      images: [
        {
          url: mockPhotoSvg("机会成本 · 思维导图", "手绘课堂笔记 #1", "#2f4858"),
          width: 640,
          height: 420,
        },
        {
          url: mockPhotoSvg("决策对比表", "放弃的最大价值 = 真实成本", "#5c6b3b"),
          width: 640,
          height: 420,
        },
      ],
      likes: 186,
      isLiked: false,
      replyCount: 3,
      reply: "说得非常到位！沉没成本不是成本，能把团队拉回到「面向未来的替代方案」上，就是学以致用。",
      replyAuthor: "主讲人",
      replyTime: now() - DAY,
      createTime: now() - 2 * DAY,
      isElite: true,
      isMine: false,
      isPrivate: false,
      topic: { id: "tp_1", name: "经济学思维" },
    },
    {
      id: "cm_mine_1",
      author: user.nickname,
      avatar: "",
      authorUid: user.uidHazy,
      follow: 0,
      content: "记一条自己的复盘：以后每次做重要决定前，先写下被我放弃的次优选项是什么，再判断是否值得投入。",
      images: [],
      likes: 12,
      isLiked: true,
      replyCount: 0,
      reply: "",
      replyAuthor: "",
      createTime: now() - 3 * 3600,
      isElite: false,
      isMine: true,
      isPrivate: false,
      topic: { id: "tp_2", name: "每日读书打卡" },
    },
    {
      id: "cm_elite_2",
      author: "陈默言",
      avatar: mockAvatarSvg("陈", "#86624a"),
      authorUid: "u_chen",
      follow: 1,
      content:
        "补充一个日常生活里的例子：周末去排队两小时吃一家网红店，标价 88 元，但真实成本是 88 元加上这两小时本来可以陪家人或看书的价值。",
      images: [],
      likes: 94,
      isLiked: false,
      replyCount: 1,
      reply: "",
      replyAuthor: "",
      createTime: now() - 5 * DAY,
      isElite: true,
      isMine: false,
      isPrivate: false,
    },
    {
      id: "cm_all_1",
      author: "周远山",
      avatar: "",
      authorUid: "u_zhou",
      follow: 2,
      content: "反复听了两遍，这一讲的案例特别接地气，准备周末和孩子一起讨论一下零花钱怎么分配。",
      images: [],
      likes: 23,
      isLiked: false,
      replyCount: 0,
      reply: "",
      replyAuthor: "",
      createTime: now() - 400 * DAY,
      isElite: false,
      isMine: false,
      isPrivate: false,
    },
  ];
}

const mockLessonComments = new Map<string, Comment[]>();
function getLessonCommentList(enid: string): Comment[] {
  let list = mockLessonComments.get(enid);
  if (!list) {
    list = makeInitialLessonComments();
    mockLessonComments.set(enid, list);
  }
  return list.map((c) => ({
    ...c,
    follow: c.authorUid && mockFollowMap.has(c.authorUid) ? mockFollowMap.get(c.authorUid)! : c.follow ?? 0,
  }));
}

const mockRepliesMap = new Map<string, CommentReply[]>([
  [
    "cm_elite_1",
    [
      {
        id: "rp_1",
        author: "苏小禾",
        avatar: mockAvatarSvg("苏", "#6b4c7a"),
        authorUid: "u_su",
        content: "这张思维导图画得真清晰，请问用的是什么工具？",
        createTime: now() - 36000,
        replyCount: 1,
        replies: [
          {
            id: "rp_1_1",
            author: "林知秋",
            avatar: mockAvatarSvg("林", "#3b5d50"),
            authorUid: "u_lin",
            replyTo: "苏小禾",
            content: "谢谢！就是纸笔手绘完拍照整理的，手写一遍记得更牢。",
            createTime: now() - 32000,
          },
        ],
      },
      {
        id: "rp_2",
        author: "陆明",
        avatar: "",
        authorUid: "u_lu",
        content: "同感，开项目复盘会的时候最容易陷入沉没成本谬误。",
        createTime: now() - 18000,
      },
      {
        id: "rp_3",
        author: "许安",
        avatar: mockAvatarSvg("许", "#33415c"),
        authorUid: "u_xu",
        content: "已收藏，明天团队周会就用这个方法。",
        createTime: now() - 7200,
      },
    ],
  ],
  [
    "cm_elite_2",
    [
      {
        id: "rp_4",
        author: "吴思远",
        avatar: "",
        authorUid: "u_wu",
        content: "这么一算，排队超过半小时的店我基本都放弃了哈哈。",
        createTime: now() - 2 * DAY,
      },
    ],
  ],
]);

let mockCommentSeq = 100;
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

let mockCliConcurrency = 3;
let mockAgents: AiAgentInfo[] = [
  {
    id: "cli-claude",
    kind: "claude",
    name: "Claude Code",
    binary: "/Users/mock/.local/bin/claude",
    version: "1.0.28",
    loginStatus: "ready",
    models: [
      { id: "sonnet", name: "Claude Sonnet" },
      { id: "opus", name: "Claude Opus" },
      { id: "haiku", name: "Claude Haiku" },
    ],
    defaultModel: "sonnet",
  },
  {
    id: "cli-codex",
    kind: "codex",
    name: "Codex",
    binary: "/opt/homebrew/bin/codex",
    version: "0.42.0",
    loginStatus: "ready",
    models: [
      { id: "gpt-5.3-codex", name: "gpt-5.3-codex" },
      { id: "gpt-5.2", name: "gpt-5.2" },
      { id: "o4-mini", name: "o4-mini" },
    ],
    defaultModel: "gpt-5.3-codex",
  },
  {
    id: "cli-antigravity",
    kind: "antigravity",
    name: "Antigravity CLI",
    binary: "/Users/mock/.local/bin/agy",
    version: "0.9.4",
    loginStatus: "ready",
    models: [
      { id: "gemini-2.5-pro", name: "Gemini 2.5 Pro" },
      { id: "claude-sonnet-4-5", name: "Claude Sonnet 4.5" },
    ],
    defaultModel: "gemini-2.5-pro",
  },
  {
    id: "cli-gemini",
    kind: "gemini",
    name: "Gemini CLI",
    binary: "/opt/homebrew/bin/gemini",
    version: "0.6.1",
    loginStatus: "ready",
    models: [
      { id: "gemini-2.5-pro", name: "gemini-2.5-pro" },
      { id: "gemini-2.5-flash", name: "gemini-2.5-flash" },
    ],
    defaultModel: "gemini-2.5-pro",
  },
  {
    id: "cli-kimi",
    kind: "kimi",
    name: "Kimi Code",
    binary: "/Users/mock/.local/bin/kimi",
    version: "0.3.2",
    loginStatus: "needsLogin",
    models: [{ id: "kimi-k2", name: "Kimi K2" }],
    defaultModel: "kimi-k2",
  },
  {
    id: "cli-opencode",
    kind: "opencode",
    name: "OpenCode",
    binary: "/opt/homebrew/bin/opencode",
    version: "0.2.9",
    loginStatus: "unknown",
    models: [{ id: "default", name: "默认档位" }],
    defaultModel: "default",
  },
];

function mkMockProvider(
  id: string,
  name: string,
  defaultBaseUrl: string,
  model: string,
  savedModels: string[],
  opts: { protocol?: string; isLocal?: boolean; freeNoKey?: boolean } = {},
): AiProviderItem {
  const freeNoKey = Boolean(opts.freeNoKey);
  return {
    id,
    name,
    protocol: opts.protocol || "openai",
    isLocal: Boolean(opts.isLocal),
    freeNoKey,
    baseUrl: defaultBaseUrl,
    defaultBaseUrl,
    model,
    savedModels,
    hasKey: false,
    ready: freeNoKey,
  };
}

let mockAiConfig: AiProvidersResp = {
  defaultProvider: "cli-codex",
  defaultModel: "gpt-5.3-codex",
  cliConcurrency: 3,
  scenarios: {
    chatProvider: "",
    chatModel: "",
    guideProvider: "",
    guideModel: "",
    cardsProvider: "",
    cardsModel: "",
  },
  providers: [
    mkMockProvider("deepseek", "DeepSeek", "https://api.deepseek.com/v1", "deepseek-chat", [
      "deepseek-chat",
      "deepseek-reasoner",
    ]),
    mkMockProvider("siliconflow", "硅基流动", "https://api.siliconflow.cn/v1", "deepseek-ai/DeepSeek-V3", [
      "deepseek-ai/DeepSeek-V3",
      "deepseek-ai/DeepSeek-R1",
      "Qwen/Qwen2.5-72B-Instruct",
    ]),
    mkMockProvider("openrouter", "OpenRouter", "https://openrouter.ai/api/v1", "anthropic/claude-3.5-sonnet", [
      "anthropic/claude-3.5-sonnet",
      "google/gemini-2.5-pro",
      "deepseek/deepseek-chat-v3-0324:free",
    ]),
    mkMockProvider(
      "anthropic",
      "Claude (Anthropic)",
      "https://api.anthropic.com/v1",
      "claude-sonnet-4-20250514",
      ["claude-sonnet-4-20250514", "claude-3-5-haiku-20241022"],
      { protocol: "anthropic" },
    ),
    mkMockProvider("openai", "OpenAI", "https://api.openai.com/v1", "gpt-4o-mini", ["gpt-4o-mini", "gpt-4o", "o4-mini"]),
    mkMockProvider(
      "gemini",
      "Google Gemini",
      "https://generativelanguage.googleapis.com/v1beta/openai",
      "gemini-2.5-flash",
      ["gemini-2.5-flash", "gemini-2.5-pro"],
    ),
    mkMockProvider("kimi", "Kimi (月之暗面)", "https://api.moonshot.cn/v1", "moonshot-v1-32k", [
      "moonshot-v1-32k",
      "kimi-k2-0711-preview",
    ]),
    mkMockProvider("zhipu", "智谱 GLM", "https://open.bigmodel.cn/api/paas/v4", "glm-4-flash", [
      "glm-4-flash",
      "glm-4-plus",
    ]),
    mkMockProvider(
      "qwen",
      "通义千问 (百炼)",
      "https://dashscope.aliyuncs.com/compatible-mode/v1",
      "qwen-plus",
      ["qwen-plus", "qwen-max", "qwen-turbo"],
    ),
    mkMockProvider(
      "doubao",
      "豆包 (火山方舟)",
      "https://ark.cn-beijing.volces.com/api/v3",
      "doubao-1-5-pro-32k-250115",
      ["doubao-1-5-pro-32k-250115"],
    ),
    mkMockProvider("minimax", "MiniMax", "https://api.minimax.chat/v1", "MiniMax-Text-01", ["MiniMax-Text-01"]),
    mkMockProvider("groq", "Groq", "https://api.groq.com/openai/v1", "llama-3.3-70b-versatile", [
      "llama-3.3-70b-versatile",
    ]),
    mkMockProvider(
      "ollama",
      "Ollama",
      "http://127.0.0.1:11434/v1",
      "qwen2.5:7b",
      ["qwen2.5:7b", "deepseek-r1:14b", "llama3.2:latest"],
      { isLocal: true, freeNoKey: true },
    ),
    mkMockProvider(
      "lmstudio",
      "LM Studio",
      "http://127.0.0.1:1234/v1",
      "qwen2.5-7b-instruct",
      ["qwen2.5-7b-instruct"],
      { isLocal: true, freeNoKey: true },
    ),
    mkMockProvider("custom", "其他 (OpenAI 兼容)", "https://api.openai.com/v1", "gpt-4o-mini", ["gpt-4o-mini"]),
  ],
};

const mockCardDecks = new Map<string, CardDeck>();

let mockImageConfig: AiImageConfig = {
  provider: "auto",
  model: "",
  aspectRatio: "1:1",
  customBaseUrl: "",
  hasCustomKey: false,
  hasSeedreamKey: false,
  hasKey: false,
  providers: [
    { id: "seedream", name: "火山方舟 · Seedream", hasKey: false, ready: false },
    { id: "custom", name: "自定义生图 API", hasKey: false, ready: false },
    { id: "codex_cli", name: "本机 Codex CLI", hasKey: false, ready: true },
    { id: "gemini", name: "Google Gemini", hasKey: false, ready: false },
    { id: "openai", name: "OpenAI", hasKey: false, ready: false },
    { id: "siliconflow", name: "硅基流动", hasKey: false, ready: false },
  ],
};
const mockImages: (AiImageArtifact & { targetKey: string })[] = [];

let mockVideoConfig: AiVideoConfig = {
  modelProvider: "follow_chat",
  model: "",
  aspectRatio: "9:16",
  durationSec: 45,
  resolution: "720p",
  fps: 24,
  enableTts: true,
  showSubtitles: true,
  bilingualSubtitles: false,
  secondLang: "en",
  ttsVoice: "system",
  strategy: "auto",
};
const mockVideoJobs = new Map<string, { job: AiVideoJob; polls: number }>();

function makeMockDiagramDataUri(title: string, prompt: string, ratio: string): string {
  const safeTitle = (title || "概念图解").slice(0, 18).replace(/[<>&"]/g, "");
  const safePrompt = (prompt || "核心逻辑脉络拆解").slice(0, 26).replace(/[<>&"]/g, "");
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="600" height="450" viewBox="0 0 600 450"><rect width="600" height="450" fill="#F7F5F0"/><rect x="24" y="24" width="552" height="402" rx="14" fill="#FFFFFF" stroke="#E4DDD3"/><text x="48" y="76" font-family="sans-serif" font-size="22" font-weight="600" fill="#1C1917">${safeTitle}</text><text x="48" y="106" font-family="sans-serif" font-size="13" fill="#78716C">${safePrompt} · ${ratio}</text><rect x="48" y="138" width="150" height="190" rx="10" fill="#F5F2EC" stroke="#E4DDD3"/><text x="123" y="180" font-family="sans-serif" font-size="15" font-weight="600" fill="#B45309" text-anchor="middle">核心论点</text><rect x="225" y="138" width="150" height="190" rx="10" fill="#F5F2EC" stroke="#E4DDD3"/><text x="300" y="180" font-family="sans-serif" font-size="15" font-weight="600" fill="#1C1917" text-anchor="middle">因果拆解</text><rect x="402" y="138" width="150" height="190" rx="10" fill="#F5F2EC" stroke="#E4DDD3"/><text x="477" y="180" font-family="sans-serif" font-size="15" font-weight="600" fill="#1C1917" text-anchor="middle">行动建议</text></svg>`;
  return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
}

function buildMockSlides(title: string, sourceTitle: string, author?: string): CardSlide[] {
  return [
    {
      kind: "cover",
      kicker: sourceTitle || "细品得到 · 核心精读",
      title: title || "机会成本与边际决策框架",
      subtitle: author ? `${author} · 用底层思维穿透复杂表象` : "用底层思维穿透复杂表象",
      bullets: ["每一次选择背后真正放弃了什么", "从存量纠结转向增量边际判断"],
      quote: "真正的学习不是把知识装进脑袋，而是让它改变你看待世界的方式。",
    },
    {
      kind: "point",
      kicker: "核心洞察 01",
      title: "成本是放弃掉的最大代价",
      subtitle: "没有稀缺就没有选择，没有选择就没有成本",
      bullets: [
        "衡量一项决策的成本，不看已经花了多少钱，而看如果不做这件事还能获得的最高回报",
        "时间与注意力的机会成本往往远高于账面显性支出",
        "做减法的本质是把稀缺资源集中投向高复利方向",
      ],
      quote: "选择意味着放弃，放弃的最大价值就是成本。",
    },
    {
      kind: "point",
      kicker: "核心洞察 02",
      title: "沉没成本不是成本",
      subtitle: "不要让昨天的错误绑架今天的行动",
      bullets: [
        "凡是无法收回的过去投入，都不应进入当下的决策天平",
        "及时止损不是承认失败，而是重新夺回未来的选择权",
        "问自己：如果今天从零开始，我还会做同样的决定吗？",
      ],
      quote: "往者不可谏，来者犹可追。",
    },
    {
      kind: "point",
      kicker: "核心洞察 03",
      title: "边际思维：在新增处找最优解",
      subtitle: "决定下一步的不是历史平均，而是下一单位的得失",
      bullets: [
        "每多投入一小时，带来的新增收获是否仍大于其他选项？",
        "高手通过高频微调边际投入，持续逼近动态均衡",
      ],
    },
    {
      kind: "point",
      kicker: "实践迁移 04",
      title: "知识复利与长期主义坐标系",
      subtitle: "把孤立概念织成可迁移的认知网络",
      bullets: [
        "每天多打通一个底层概念，未来就能多连接一片跨学科网络",
        "人们常高估一年的短期变化，却低估十年的复利累积",
      ],
      quote: "知识的价值在于连接，长期主义本质上是对时间的信任。",
    },
    {
      kind: "summary",
      kicker: "行动清单 · TAKEAWAY",
      title: "今天就能用上的三步决策自检",
      subtitle: `源自《${sourceTitle || title}》`,
      bullets: [
        "列备选：写下做这件事所放弃的最佳替代方案（机会成本）",
        "清沉没：划掉所有「已经投入所以不甘心」的历史包袱",
        "看边际：只评估下一步新增投入与新增产出的性价比",
      ],
      quote: "好问题比好答案更稀缺，换个坐标系世界便豁然开朗。",
    },
  ];
}

// 演示环境也分开保存各账号的手动学习数据，便于验证切号。
const mockLearning = new Map<string, {
  highlights: Highlight[];
  actions: ActionItem[];
  reviewCards: ReviewCard[];
  reviewedToday: number;
}>();
function switchMockLearning(uid: string) {
  const active = loggedIn ? accounts.find((a) => a.active)?.uidHazy : "";
  mockLearning.set(active || "", {
    highlights, actions: mockState.actions, reviewCards: mockState.reviewCards,
    reviewedToday: mockState.reviewedToday,
  });
  const data = mockLearning.get(uid);
  highlights = data?.highlights ?? [];
  mockState.actions = data?.actions ?? [];
  mockState.reviewCards = data?.reviewCards ?? [];
  mockState.reviewedToday = data?.reviewedToday ?? 0;
}

function me() {
  const active = accounts.find((a) => a.active);
  return loggedIn
    ? { loggedIn: true, user: active ? { ...user, uidHazy: active.uidHazy, nickname: active.name } : user }
    : { loggedIn: false };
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
    topProducts: [
      ...products.slice(0, 3),
      ...products.filter((p) => p.category === "ebook").slice(0, 1),
      ...products.filter((p) => p.category === "odob").slice(0, 1),
    ].map((p, i) => ({
      enid: p.enid,
      title: p.title,
      cover: p.cover,
      seconds: 40000 - i * 6000,
      category: p.category,
      modality: p.category === "ebook" ? "ebook" : p.category === "odob" ? "listen" : "read",
    })),
  };
}

const delay = (ms: number) => new Promise((r) => setTimeout(r, ms));

export async function mockHandle(method: string, fullPath: string, body: any): Promise<unknown> {
  await delay(80);
  const [path, query = ""] = fullPath.split("?");
  const q = new URLSearchParams(query);
  const seg = path.split("/").filter(Boolean).slice(1).map(decodeURIComponent); // drop 'api'
  const key = `${method} /${seg.join("/")}`;

  // 仅个人已购书房与最近在学同步要求登录；官方全库、试读单讲、电子书详情与本地知识库均支持免登录访问
  const needAuth = seg[0] === "library" || seg[0] === "recent";
  if (needAuth && !loggedIn) throw new ApiError("unauthorized", "请先登录得到账号以同步已购书房", 401);

  const learned = mockLearnHandle(method, seg, q, body);
  if (learned !== MOCK_UNHANDLED) return learned;

  switch (true) {
    case key === "GET /today/briefings" || key === "POST /today/briefings": {
      const focus=mockLearnHandle("GET",["today","focus"],q,{}) as {resumeLesson:unknown};
      return {list:[{date:new Date().toLocaleDateString("sv-SE"),text:"回顾昨天的笔记，试着用一句话解释机会成本。",script:body?.narrate?"早上好。今天的练习是思考一个取舍。如果你把一个小时用来阅读，就放弃了哪些选择？":"",resume:focus.resumeLesson,updates:[]}]};
    }
    case key === "POST /ai/discussion": {
      return {points:[{category:"学员观点",text:body.comments[0].content.slice(0,90),sources:[1]}]};
    }
    case key === "GET /app/info":
      return {
        version: "1.0.0-mock",
        dataDir: "~/.dedao-learn",
        loggedIn,
        ffmpeg: true,
        aiConfigured:
          settings.ai.hasKey ||
          mockAgents.some((a) => a.loginStatus === "ready") ||
          mockAiConfig.providers.some((p) => p.ready || p.hasKey),
      };
    case key === "GET /update/check":
      return {
        currentVersion: "1.0.0",
        latestVersion: "1.0.0",
        hasUpdate: false,
        releasedAt: "2026-12-26",
        releasePageUrl: "https://dedao.gundy.cn/#download",
        checkedAt: now(),
      };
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
      switchMockLearning(accounts.find((a) => a.active)?.uidHazy || "u_mock");
      loggedIn = true;
      return me();
    case key === "POST /auth/switch":
      switchMockLearning(body.uidHazy);
      accounts = accounts.map((a) => ({ ...a, active: a.uidHazy === body?.uidHazy }));
      return me();
    case key === "POST /auth/logout":
      switchMockLearning("");
      loggedIn = false;
      return me();
    case key === "GET /account/legacy-data":
      return {
        hasLegacy: false,
        canClaim: false,
        counts: {
          highlights: 0,
          reviewCards: 0,
          actionItems: 0,
          studyPulses: 0,
          topics: 0,
          mentalModels: 0,
          aiThreads: 0,
          activities: 0,
          articleProgress: 0,
          productProgress: 0,
          hasMemory: false,
        },
      };
    case key === "POST /account/claim-legacy":
      return {
        backupPath: "~/.dedao-learn/backups/legacy-mock.db",
        claimed: {
          highlights: 0,
          reviewCards: 0,
          actionItems: 0,
          studyPulses: 0,
          topics: 0,
          mentalModels: 0,
          aiThreads: 0,
          activities: 0,
          articleProgress: 0,
          productProgress: 0,
          memoryClaimed: false,
        },
      };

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

    case key === "GET /catalog/filter": {
      const matched = filterCatalogItems(q);
      const resp: CatalogFilterResp = {
        total: matched.length,
        productTypes: [
          { name: "全部", value: "0" },
          { name: "课程", value: "66" },
          { name: "听书", value: "13" },
          { name: "电子书", value: "2" },
        ],
        navigations: CATALOG_NAVIGATIONS,
        sorts: [
          { name: "最热", value: "HOT" },
          { name: "最新", value: "NEW" },
        ],
      };
      return resp;
    }
    case key === "GET /catalog/products": {
      const matched = filterCatalogItems(q);
      const page = Math.max(0, Number(q.get("page") || 0));
      const pageSize = Math.max(1, Number(q.get("pageSize") || 18));
      const start = page * pageSize;
      // 模拟上游翻页偶发 1 条边界重叠，以验证前端 ${kind}-${enid} 去重
      const sliceStart = page > 0 && start > 0 ? start - 1 : start;
      const list = matched.slice(sliceStart, start + pageSize);
      return {
        list,
        total: matched.length,
        hasMore: start + pageSize < matched.length,
        requestId: q.get("requestId") || `req_mock_${Date.now()}`,
      };
    }
    case key === "GET /catalog/search": {
      const kw = (q.get("q") || "").trim().toLowerCase();
      const hot = ["心理学", "经济学", "刘擎", "红楼梦", "三体", "人类简史", "薛兆丰"];
      if (!kw) {
        return { hot, list: [] };
      }
      const hits = catalogItems.filter((c) =>
        `${c.title} ${c.author} ${c.intro}`.toLowerCase().includes(kw),
      );
      return { hot, list: hits };
    }

    case seg[0] === "course" && seg.length === 2 && method === "GET": {
      const p = products.find((x) => x.enid === seg[1]);
      const stampCached = (chs: Chapter[]): Chapter[] =>
        chs.map((ch) => ({
          ...ch,
          lessons: ch.lessons.map((l) => ({
            ...l,
            contentCached: Boolean(l.contentCached || mockCachedLessonEnids.has(l.enid)),
          })),
        }));
      if (p) {
        const d: CourseDetail = {
          product: p,
          intro: p.intro,
          lecturer: { name: p.author, title: "得到 App 主讲人", avatar: "" },
          chapters: stampCached(lessonsFor(p)),
        };
        return d;
      }
      const catEntry = catalogProductMap.get(seg[1]);
      if (!catEntry) throw new ApiError("not_found", "课程不存在", 404);
      const rawAuthor = catalogItems.find((x) => x.enid === seg[1])?.author || catEntry.product.author;
      const [lecName, lecTitle = "得到官方特邀讲师"] = rawAuthor.split("·").map((s) => s.trim());
      return {
        product: catEntry.product,
        intro: `${catEntry.product.intro}\n\n本课程为你系统梳理学科底层逻辑，支持前两讲免费试读与音频试听，帮助你快速建立全局认知坐标系。`,
        lecturer: { name: lecName || catEntry.product.author, title: lecTitle, avatar: "" },
        chapters: stampCached(catEntry.chapters),
      } satisfies CourseDetail;
    }
    case seg[0] === "course" && seg[2] === "prefetch": {
      const courseId = seg[1];
      const p = products.find((x) => x.enid === courseId);
      const catEntry = catalogProductMap.get(courseId);
      if (!p && !catEntry) throw new ApiError("not_found", "课程不存在", 404);
      const allLessons = (p ? lessonsFor(p) : catEntry!.chapters).flatMap((c) => c.lessons);
      if (method === "DELETE") {
        mockCoursePrefetchStates.set(courseId, "paused");
        return { stopped: true };
      }
      if (method === "POST") {
        for (const l of allLessons) mockCachedLessonEnids.add(l.enid);
        mockCoursePrefetchStates.set(courseId, "done");
      }
      const doneLessonEnids = allLessons
        .filter((l) => l.contentCached || mockCachedLessonEnids.has(l.enid))
        .map((l) => l.enid);
      const allDone = allLessons.length > 0 && doneLessonEnids.length >= allLessons.length;
      const status: CoursePrefetchStatus["status"] = allDone
        ? "done"
        : mockCoursePrefetchStates.get(courseId) || "idle";
      return {
        enid: courseId,
        status,
        cachedLessons: doneLessonEnids.length,
        totalLessons: allLessons.length,
        doneLessonEnids,
      } satisfies CoursePrefetchStatus;
    }
    case seg[0] === "lesson" && seg.length === 3 && method === "GET": {
      const hit =
        lessonIndex.get(seg[2]) || (seg[1] === "odob" ? odobProductLessonIndex.get(seg[2]) : undefined);
      if (!hit) throw new ApiError("not_found", "单讲不存在", 404);
      const catEntry = catalogProductMap.get(hit.p.enid);
      if (catEntry && hit.l.orderNum > catEntry.lockedAfter && !loggedIn) {
        throw new ApiError("forbidden", "该讲为付费内容，登录已购或开通会员后可学习", 403);
      }
      if (catEntry && hit.l.orderNum > catEntry.lockedAfter) {
        throw new ApiError("forbidden", "该讲为付费内容，登录已购或开通会员后可学习", 403);
      }
      const all = (catEntry ? catEntry.chapters : lessonsFor(hit.p)).flatMap((c) => c.lessons);
      const idx = all.findIndex((l) => l.enid === hit.l.enid);
      const isAnonUnownedOdob = Boolean(catEntry && hit.l.kind === "odob" && !loggedIn);
      if (!isAnonUnownedOdob) {
        mockCachedLessonEnids.add(hit.l.enid);
      }
      const blocks: Block[] = isAnonUnownedOdob
        ? [
            {
              type: "header",
              level: 2,
              text: "音频导读提纲",
              runs: [{ text: "音频导读提纲" }],
            },
            {
              type: "paragraph",
              text: hit.p.intro || "登录已购或开通每天听本书会员，即可查看完整万字逐字听书文稿。",
              runs: [{ text: hit.p.intro || "登录已购或开通每天听本书会员，即可查看完整万字逐字听书文稿。" }],
            },
          ]
        : blocksFor(hit.l);
      const d: LessonDetail = {
        lesson: { ...hit.l, contentCached: !isAnonUnownedOdob },
        productEnid: hit.p.enid,
        productTitle: hit.p.title,
        author: hit.p.author,
        blocks,
        audio: { src: "", duration: hit.l.duration, title: hit.l.title },
        prevEnid: all[idx - 1]?.enid,
        nextEnid: all[idx + 1]?.enid,
        hasFullManuscript: !isAnonUnownedOdob,
        isSummaryFallback: isAnonUnownedOdob,
      };
      return d;
    }
    case seg[0] === "lesson" && seg[3] === "comments" && seg[4] === "mine" && method === "GET": {
      if (!loggedIn) return { list: [] };
      const enid = seg[2];
      const list = getLessonCommentList(enid).filter((c) => c.isMine);
      return { list };
    }
    case seg[0] === "lesson" && seg[3] === "comments" && seg.length === 4 && method === "GET": {
      const kind = seg[1] as LessonKind;
      const enid = seg[2];
      const tab = (q.get("tab") === "all" ? "all" : "elite") as CommentTab;
      const sort = q.get("sort") === "create" ? "create" : "like";
      const onlyReplied = q.get("onlyReplied") === "1";
      const all = getLessonCommentList(enid).filter((c) => !c.isPrivate || c.isMine);
      let list = tab === "elite" ? all.filter((c) => c.isElite) : [...all];
      if (onlyReplied) {
        list = list.filter((c) => Boolean(c.reply && c.reply.trim()));
      }
      if (sort === "create") {
        list.sort((a, b) => b.createTime - a.createTime);
      } else {
        list.sort((a, b) => b.likes - a.likes);
      }
      const canPost = loggedIn && kind === "course";
      const postHint = !loggedIn
        ? "登录后可发表评论"
        : kind !== "course"
          ? "仅已购课程可发表评论"
          : "";
      const resp: CommentPage = {
        list,
        total: tab === "elite" ? list.length : all.length,
        hasMore: false,
        tab,
        canPost,
        postHint,
      };
      return resp;
    }
    case seg[0] === "lesson" && (seg[1] === "course" || seg[1] === "odob") && seg[3] === "comments" && method === "POST": {
      if (!loggedIn) throw new ApiError("unauthorized", "登录后可发表评论", 401);
      const enid = seg[2];
      const content = String(body?.content ?? "").trim();
      if (!content || content.length > 5000) {
        throw new ApiError("bad_request", "留言内容需在 1–5000 字之间", 400);
      }
      const isPublic = body?.public !== false;
      const topicObj = body?.topicId ? mockTopics.find((t) => t.id === body.topicId) : undefined;
      const created: Comment = {
        id: `cm_new_${++mockCommentSeq}`,
        author: user.nickname,
        avatar: user.avatar,
        authorUid: user.uidHazy,
        follow: 0,
        content,
        images: [],
        likes: 0,
        isLiked: false,
        replyCount: 0,
        reply: "",
        replyAuthor: "",
        createTime: now(),
        isElite: false,
        isMine: true,
        isPrivate: !isPublic,
        topic: topicObj ? { id: topicObj.id, name: topicObj.name } : undefined,
      };
      const list = mockLessonComments.get(enid) || makeInitialLessonComments();
      mockLessonComments.set(enid, [created, ...list]);
      return created;
    }
    case seg[0] === "comments" && seg[1] === "report-reasons" && method === "GET":
      return mockReportReasons;
    case seg[0] === "comments" && seg[1] === "topics" && method === "GET": {
      const kw = (q.get("q") || "").trim().toLowerCase();
      if (!kw) return mockTopics;
      return mockTopics.filter(
        (t) => t.name.toLowerCase().includes(kw) || (t.intro || "").toLowerCase().includes(kw),
      );
    }
    case seg[0] === "comments" && seg[2] === "replies" && method === "GET": {
      const noteId = seg[1];
      const allReplies = mockRepliesMap.get(noteId) || [];
      const cursorNum = Number(q.get("cursor") || "0") || 0;
      const count = Math.max(1, Number(q.get("count") || "20") || 20);
      const slice = allReplies.slice(cursorNum, cursorNum + count);
      const nextCursor = cursorNum + slice.length;
      const page: CommentReplyPage = {
        list: slice,
        total: allReplies.length,
        hasMore: nextCursor < allReplies.length,
        cursor: nextCursor < allReplies.length ? String(nextCursor) : "",
      };
      return page;
    }
    case seg[0] === "comments" && seg[2] === "like" && method === "POST": {
      const noteId = seg[1];
      const like = Boolean(body?.like);
      for (const [, list] of mockLessonComments) {
        const hit = list.find((c) => c.id === noteId);
        if (hit) {
          if (Boolean(hit.isLiked) !== like) {
            hit.isLiked = like;
            hit.likes = Math.max(0, hit.likes + (like ? 1 : -1));
          }
        }
      }
      return { liked: like };
    }
    case seg[0] === "comments" && seg[2] === "report" && method === "POST":
      return {};
    case seg[0] === "comments" && seg.length === 2 && method === "DELETE": {
      const noteId = seg[1];
      for (const [k, list] of mockLessonComments) {
        mockLessonComments.set(
          k,
          list.filter((c) => c.id !== noteId),
        );
      }
      return { deleted: true };
    }
    case seg[0] === "users" && seg[2] === "follow" && method === "POST": {
      const uid = seg[1];
      const follow = Boolean(body?.follow);
      const prev = mockFollowMap.get(uid) ?? 0;
      let next: FollowState;
      if (follow) {
        next = prev === 2 || prev === 3 ? 3 : 1;
      } else {
        next = prev === 3 || prev === 2 ? 2 : 0;
      }
      mockFollowMap.set(uid, next);
      return { follow };
    }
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
        ebookChapters: products
          .filter((p) => p.kind === "ebook" && (p.title.includes(kw) || kw.includes("电子书") || kw.includes("成本")))
          .slice(0, 3)
          .map((p) => ({
            enid: p.enid,
            chapterId: "ch1",
            title: "第 1 章 · 核心框架",
            productTitle: p.title,
            snippet: `关于 <mark>${kw}</mark> 的电子书原文章节摘录。`,
          })),
        aiThreads: mockThreads
          .filter((t) => `${t.title} ${(t.messages || []).map((m: any) => m.content).join(" ")}`.includes(kw))
          .slice(0, 5)
          .map((t) => ({
            id: t.id,
            kind: t.kind,
            targetKey: t.targetKey,
            title: t.title,
            snippet: String(t.messages?.[0]?.content || t.title).slice(0, 60),
            updatedAt: t.updatedAt,
          })),
        mentalModels: mockModels
          .filter((m) => `${m.name} ${m.summary} ${m.category}`.includes(kw))
          .slice(0, 5)
          .map((m) => ({
            id: m.id,
            name: m.name,
            category: m.category,
            snippet: m.summary,
          })),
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

    case key === "GET /ai/agents" || key === "POST /ai/agents/scan" || key === "POST /ai/pool/reset":
      return {
        concurrency: mockCliConcurrency,
        active: 0,
        queued: 0,
        agents: mockAgents,
      };
    case seg[0] === "ai" && seg[1] === "agents" && seg[3] === "models" && method === "POST": {
      const kind = seg[2];
      const ag = mockAgents.find((a) => a.kind === kind || a.id === `cli-${kind}`);
      const extra =
        kind === "codex"
          ? [
              { id: "gpt-5.3-codex", name: "gpt-5.3-codex" },
              { id: "gpt-5.2", name: "gpt-5.2" },
              { id: "o4-mini", name: "o4-mini" },
            ]
          : ag?.models || [{ id: "default", name: "默认档位" }];
      if (ag) ag.models = extra;
      return { models: extra };
    }
    case key === "GET /ai/providers":
      return { ...mockAiConfig, cliConcurrency: mockCliConcurrency };
    case key === "PUT /ai/providers": {
      if (typeof body?.defaultProvider === "string") {
        mockAiConfig.defaultProvider = body.defaultProvider;
      }
      if (typeof body?.defaultModel === "string") {
        mockAiConfig.defaultModel = body.defaultModel;
      }
      if (typeof body?.cliConcurrency === "number") {
        mockCliConcurrency = Math.min(6, Math.max(1, Math.round(body.cliConcurrency)));
        mockAiConfig.cliConcurrency = mockCliConcurrency;
      }
      if (body?.scenarios && typeof body.scenarios === "object") {
        mockAiConfig.scenarios = {
          ...mockAiConfig.scenarios,
          ...body.scenarios,
        };
      }
      if (body?.providerUpdate && typeof body.providerUpdate === "object") {
        const up = body.providerUpdate;
        const ag = mockAgents.find((a) => a.id === up.id);
        if (ag && typeof up.model === "string") {
          ag.defaultModel = up.model;
        }
        mockAiConfig.providers = mockAiConfig.providers.map((p) => {
          if (p.id !== up.id) return p;
          const nextHasKey = up.clearKey ? false : Boolean(p.hasKey || (up.apiKey && String(up.apiKey).trim()));
          const nextModel = typeof up.model === "string" ? up.model : p.model;
          const nextSaved = Array.isArray(up.savedModels)
            ? up.savedModels
            : nextModel && !p.savedModels.includes(nextModel)
              ? [nextModel, ...p.savedModels]
              : p.savedModels;
          return {
            ...p,
            baseUrl: typeof up.baseUrl === "string" && up.baseUrl.trim() ? up.baseUrl.trim() : p.baseUrl,
            model: nextModel,
            savedModels: nextSaved,
            hasKey: nextHasKey,
            ready: p.freeNoKey || nextHasKey,
          };
        });
      }
      return { ...mockAiConfig, cliConcurrency: mockCliConcurrency };
    }
    case seg[0] === "ai" && seg[1] === "providers" && seg[3] === "models" && method === "POST": {
      const pid = seg[2];
      const hit = mockAiConfig.providers.find((p) => p.id === pid);
      const list = hit?.savedModels?.length
        ? hit.savedModels
        : pid === "ollama"
          ? ["qwen2.5:7b", "deepseek-r1:14b", "llama3.2:latest"]
          : ["deepseek-chat", "deepseek-reasoner"];
      return { models: list };
    }
    case key === "POST /ai/test": {
      const pid = String(body?.providerId || mockAiConfig.defaultProvider || "deepseek");
      const ag = mockAgents.find((a) => a.id === pid);
      if (ag) {
        if (ag.loginStatus === "needsLogin") {
          return { ok: false, reply: `${ag.name} 尚未登录，请先在终端完成登录`, latencyMs: 42, model: ag.defaultModel };
        }
        return {
          ok: true,
          reply: `你好！我是本机 ${ag.name}（${body?.model || ag.defaultModel || "默认档位"}），连接就绪。`,
          latencyMs: 168,
          model: body?.model || ag.defaultModel,
        };
      }
      const prov = mockAiConfig.providers.find((p) => p.id === pid);
      const hasTempKey = Boolean(body?.apiKey && String(body.apiKey).trim());
      if (prov && !prov.freeNoKey && !prov.hasKey && !hasTempKey) {
        return { ok: false, reply: `请先填写 ${prov.name} 的 API Key`, latencyMs: 18, model: body?.model || prov.model };
      }
      return {
        ok: true,
        reply: `连接成功 · ${prov?.name || pid} (${body?.model || prov?.model || "default"}) 响应正常`,
        latencyMs: 215,
        model: body?.model || prov?.model,
      };
    }
    case key === "GET /ai/cards": {
      const tk = q.get("targetKind") || "course";
      const tid = q.get("targetId") || "";
      const targetKey = `${tk}:${tid}`;
      const deck = mockCardDecks.get(targetKey) || null;
      return { cached: Boolean(deck), deck };
    }
    case key === "POST /ai/cards": {
      const tk = String(body?.targetKind || "course");
      const tid = String(body?.targetId || "default");
      const targetKey = `${tk}:${tid}`;
      const pid = String(
        body?.providerId ||
          mockAiConfig.scenarios.cardsProvider ||
          mockAiConfig.defaultProvider ||
          "cli-codex",
      );
      const ag = mockAgents.find((a) => a.id === pid);
      const prov = mockAiConfig.providers.find((p) => p.id === pid);
      const mdl = String(
        body?.model ||
          mockAiConfig.scenarios.cardsModel ||
          mockAiConfig.defaultModel ||
          ag?.defaultModel ||
          prov?.model ||
          "",
      );
      const engineName = ag?.name || prov?.name || pid;
      const deck: CardDeck = {
        targetKey,
        title: String(body?.title || "核心知识精粹"),
        sourceTitle: String(body?.sourceTitle || "细品得到"),
        author: body?.author ? String(body.author) : undefined,
        modelLabel: mdl ? `${engineName} · ${mdl}` : engineName,
        isFallback: false,
        updatedAt: now(),
        slides: buildMockSlides(
          String(body?.title || "核心知识精粹"),
          String(body?.sourceTitle || "细品得到"),
          body?.author ? String(body.author) : undefined,
        ),
      };
      mockCardDecks.set(targetKey, deck);
      return deck;
    }
    case key === "POST /posters":
      return { path: "~/.dedao-learn/posters/mock.png" };
    case key === "POST /posters/clipboard":
    case key === "POST /reveal":
      return {};

    case seg[0] === "ai" && seg[1] === "image" && seg[2] === "config" && method === "GET":
      return { ...mockImageConfig };
    case seg[0] === "ai" && seg[1] === "image" && seg[2] === "config" && method === "PUT": {
      if (typeof body?.provider === "string") mockImageConfig.provider = body.provider as AiImageConfig["provider"];
      if (typeof body?.model === "string") mockImageConfig.model = body.model;
      if (typeof body?.aspectRatio === "string") mockImageConfig.aspectRatio = body.aspectRatio as AiImageConfig["aspectRatio"];
      if (typeof body?.customBaseUrl === "string") mockImageConfig.customBaseUrl = body.customBaseUrl;
      if (body?.clearCustomKey || body?.clearKey) mockImageConfig.hasCustomKey = false;
      else if (typeof body?.customApiKey === "string" && body.customApiKey.trim()) mockImageConfig.hasCustomKey = true;
      return { ...mockImageConfig };
    }
    case seg[0] === "ai" && seg[1] === "image" && seg[2] === "generate" && method === "POST": {
      const id = `mock-img-${Date.now()}`;
      const ratio = (body?.aspectRatio || mockImageConfig.aspectRatio || "1:1") as AiImageArtifact["aspectRatio"];
      const art: AiImageArtifact = {
        id,
        url: makeMockDiagramDataUri(String(body?.title || "概念图解"), String(body?.prompt || ""), ratio),
        mimeType: "image/svg+xml",
        title: String(body?.title || "AI 概念图解"),
        prompt: String(body?.prompt || ""),
        provider: mockImageConfig.provider,
        model: mockImageConfig.model || "svg-fallback",
        aspectRatio: ratio,
        isSvgFallback: true,
        width: 600,
        height: 450,
        createdAt: now(),
      };
      mockImages.unshift({ ...art, targetKey: body?.targetKey || '' });
      return art;
    }
    case seg[0] === "ai" && seg[1] === "image" && seg[2] === "list" && method === "GET":
      return { images: mockImages.filter(img => img.targetKey === (q.get("targetKey") || "")) };

    case seg[0] === "ai" && seg[1] === "video" && seg[2] === "config" && method === "GET":
      return { ...mockVideoConfig };
    case seg[0] === "ai" && seg[1] === "video" && seg[2] === "config" && method === "PUT": {
      mockVideoConfig = { ...mockVideoConfig, ...(body || {}) };
      return { ...mockVideoConfig };
    }
    case seg[0] === "ai" && seg[1] === "video" && seg[2] === "generate" && method === "POST": {
      const id = `mock-vid-${Date.now()}`;
      const job: AiVideoJob = {
        id,
        targetKey: `${body?.targetKind || "course"}:${body?.targetId || ""}`,
        targetKind: body?.targetKind || "course",
        targetId: body?.targetId || "",
        status: "queued",
        progress: 10,
        stageLabel: "正在构思创意分镜…",
        strategyUsed: body?.strategy && body.strategy !== "auto" ? body.strategy : "diagram",
        title: String(body?.title || "AI 讲解视频"),
        aspectRatio: body?.aspectRatio || mockVideoConfig.aspectRatio,
        durationSec: Number(body?.durationSec || mockVideoConfig.durationSec),
        resolution: body?.resolution || mockVideoConfig.resolution,
        fps: Number(body?.fps || mockVideoConfig.fps),
        hasAudio: typeof body?.enableTts === "boolean" ? body.enableTts : mockVideoConfig.enableTts,
        bilingualSubtitles:
          typeof body?.bilingualSubtitles === "boolean"
            ? body.bilingualSubtitles
            : mockVideoConfig.bilingualSubtitles,
        createdAt: now(),
      };
      mockVideoJobs.set(id, { job, polls: 0 });
      return { jobId: id, status: "queued", job };
    }
    case seg[0] === "ai" && seg[1] === "video" && seg[2] === "jobs" && seg[3] && method === "GET": {
      const entry = mockVideoJobs.get(seg[3]);
      if (!entry) throw new ApiError("not_found", "视频任务不存在", 404);
      entry.polls += 1;
      if (entry.polls === 1) {
        entry.job = { ...entry.job, status: "voicing", progress: 42, stageLabel: "正在合成语音配音…" };
      } else if (entry.polls === 2) {
        entry.job = { ...entry.job, status: "encoding", progress: 78, stageLabel: "正在硬件编码 MP4…" };
      } else {
        const html = `<!doctype html><html><body style="margin:0;display:flex;align-items:center;justify-content:center;height:100vh;background:#F7F5F0;font-family:sans-serif;color:#1C1917"><div style="text-align:center;padding:24px"><h2 style="margin:0 0 8px">${entry.job.title}</h2><p style="color:#78716C;margin:0">交互式 HTML 舞台预览（Mock）</p></div></body></html>`;
        entry.job = {
          ...entry.job,
          status: "done",
          progress: 100,
          stageLabel: "已完成",
          previewHtmlUrl: "data:text/html;charset=utf-8," + encodeURIComponent(html),
        };
      }
      return { ...entry.job };
    }
    case seg[0] === "ai" && seg[1] === "video" && seg[2] === "list" && method === "GET":
      return { videos: Array.from(mockVideoJobs.values(), x => x.job).filter(job => !q.get("targetKey") || job.targetKey === q.get("targetKey")) };
    case seg[0] === "ai" && seg[1] === "video" && seg[2] === "jobs" && seg[3] && method === "DELETE":
      mockVideoJobs.delete(seg[3]);
      return { deleted: true };

    case seg[0] === "ebook" && seg[2] === "detail": {
      const c = catalogItems.find((x) => x.enid === seg[1] && x.kind === "ebook");
      const p = products.find((x) => x.enid === seg[1]);
      if (!c && !p) throw new ApiError("not_found", "电子书不存在", 404);
      const title = c?.title || p?.title || "电子书";
      const author = c?.author || p?.author || "佚名";
      const isBuy = Boolean(c?.isBuy || p);
      const canRead = isBuy || loggedIn;
      const chapters = [
        { chapterId: "ec1", title: "序言 · 推开思想之门", index: 1 },
        { chapterId: "ec2", title: "第一章 · 问题的起源", index: 2 },
        { chapterId: "ec3", title: "第二章 · 结构与演化", index: 3 },
        { chapterId: "ec4", title: "第三章 · 实践的智慧", index: 4 },
        { chapterId: "ec5", title: "结语 · 走向更广阔的世界", index: 5 },
      ];
      const detail: EbookDetail = {
        enid: seg[1],
        title,
        author,
        cover: c?.cover || p?.cover || cover(title, 5, true),
        intro: `${c?.intro || p?.intro || ""}\n\n本书收录权威校订全本，兼具学术深度与可读性。通过层层递进的论述与鲜活案例，帮助读者建立跨越周期的独立思考框架。`,
        score: c?.score || "4.9",
        doubanScore: "9.1",
        publisher: "中信出版集团 · 新思文化",
        publishTime: "2024-06",
        wordCount: 186000,
        priceDesc: c?.priceDesc || "电子书会员免费读",
        isVip: true,
        isBuy,
        canTrialRead: true,
        canRead,
        chapters: canRead ? chapters : chapters.slice(0, 3),
        comments: [
          {
            id: "ebc1",
            author: "山间读书人",
            avatar: "",
            score: "5.0",
            content: "排版非常舒服，核心章节反复读了两遍，每次都有新的启发，强烈推荐细读。",
            likes: 186,
            createTime: now() - 3 * DAY,
          },
          {
            id: "ebc2",
            author: "知行合一",
            avatar: "",
            score: "4.8",
            content: "把复杂的概念讲得深入浅出，和得到课程里的框架正好互相印证。",
            likes: 94,
            createTime: now() - 9 * DAY,
          },
        ],
      };
      return detail;
    }
    case seg[0] === "ebook" && seg[2] === "info": {
      const p = products.find((x) => x.enid === seg[1]);
      const c = catalogItems.find((x) => x.enid === seg[1]);
      return {
        title: p?.title || c?.title || "电子书",
        author: p?.author || c?.author || "",
        cover: p?.cover || c?.cover || "",
        chapters: [1, 2, 3, 4, 5].map((i) => ({ chapterId: `ec${i}`, title: `第 ${i} 章`, index: i })),
      };
    }
    case seg[0] === "ebook" && seg[2] === "pages": {
      const w = Number(q.get("w") || 600),
        h = Number(q.get("h") || 800);
      const page = (n: number) => ({
        svg: `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}"><text x="40" y="80" font-size="22" font-family="serif">${q.get("chapterId")} · 第 ${n} 页</text><text x="40" y="132" font-size="16" font-family="serif">${PARAS[n % PARAS.length].slice(0, 26)}</text><text x="40" y="164" font-size="16" font-family="serif">${PARAS[n % PARAS.length].slice(26)}</text></svg>`,
        width: w,
        height: h,
      });
      return { pages: [1, 2, 3].map(page), isEnd: true, nextIndex: 0, cached: true };
    }
    case seg[0] === "ebook" && seg[2] === "notes":
      return [{ text: PARAS[0], note: "好句", chapterTitle: "第 1 章", createTime: now() - DAY }];
    case seg[0] === "ebook" && seg[2] === "prefetch" && method === "POST": {
      const chs = Array.isArray(body?.chapters) && body.chapters.length > 0
        ? body.chapters
        : [1, 2, 3, 4, 5].map((i) => ({ chapterId: `ec${i}`, title: `第 ${i} 章`, index: i - 1 }));
      const w = Number(body?.w || 720),
        h = Number(body?.h || 960),
        fs = Number(body?.fs || 16),
        fl = Number(body?.fl || 2),
        ff = String(body?.ff || "pingfang");
      return {
        enid: seg[1],
        layoutKey: `v2:w=${w}&h=${h}&fs=${fs}&fl=${fl}&ff=${ff}`,
        status: "done",
        cachedChapters: chs.length,
        totalChapters: chs.length,
        cachedPages: chs.length * 3,
        currentChapterIndex: Number(body?.startChapterIndex || 0),
        doneChapterIds: chs.map((c: { chapterId: string }) => c.chapterId),
      };
    }
    case seg[0] === "ebook" && seg[2] === "prefetch" && method === "GET": {
      const w = Number(q.get("w") || 720),
        h = Number(q.get("h") || 960),
        fs = Number(q.get("fs") || 16),
        fl = Number(q.get("fl") || 2),
        ff = q.get("ff") || "pingfang";
      return {
        enid: seg[1],
        layoutKey: `v2:w=${w}&h=${h}&fs=${fs}&fl=${fl}&ff=${ff}`,
        status: "done",
        cachedChapters: 5,
        totalChapters: 5,
        cachedPages: 15,
        currentChapterIndex: 0,
        doneChapterIds: ["ec1", "ec2", "ec3", "ec4", "ec5"],
      };
    }
    case seg[0] === "ebook" && seg[2] === "prefetch" && method === "DELETE":
      return { stopped: true };

    // ─── 终身学习大脑 Mock ───
    case seg[0] === "ai" && seg[1] === "memory" && method === "GET":
      return {
        content: mockState.aiMemory,
        updatedAt: now(),
        defaultTemplate: "# 我的学习画像（MEMORY.md）\n\n## 关注领域\n- 经济学与长期决策\n",
      };
    case seg[0] === "ai" && seg[1] === "memory" && method === "PUT":
      mockState.aiMemory = String(body?.content ?? "");
      return {
        content: mockState.aiMemory,
        updatedAt: now(),
        defaultTemplate: "# 我的学习画像（MEMORY.md）\n\n## 关注领域\n- 经济学与长期决策\n",
      };
    case seg[0] === "ai" && seg[1] === "quick-prompts" && method === "GET":
      return { prompts: mockState.quickPrompts };
    case seg[0] === "ai" && seg[1] === "quick-prompts" && method === "PUT":
      if (body?.reset) {
        mockState.quickPrompts = [...DEFAULT_MOCK_QUICK_PROMPTS];
      } else if (Array.isArray(body?.prompts)) {
        mockState.quickPrompts = body.prompts;
      }
      return { prompts: mockState.quickPrompts };
    case seg[0] === "brain" && seg[1] === "connections":
      return {
        connections: [
          {
            id: "conn-1",
            kind: "highlight",
            productEnid: products[0]?.enid || "p1",
            productTitle: products[0]?.title || "薛兆丰的经济学课",
            lessonKind: "course",
            lessonEnid: "a1",
            lessonTitle: "第 1 讲 · 稀缺与选择",
            author: products[0]?.author || "薛兆丰",
            blockIndex: 1,
            quote: PARAS[0],
            note: "机会成本是放弃的最大价值",
            score: 0.92,
            matchedTerms: ["机会成本", "选择"],
            createdAt: now() - DAY,
          },
        ],
      };
    case seg[0] === "mcp" && seg[1] === "status":
      return { ...mockState.mcp };
    case seg[0] === "mcp" && seg[1] === "toggle":
      mockState.mcp = {
        ...mockState.mcp,
        enabled: Boolean(body?.enabled),
        running: Boolean(body?.enabled),
      };
      return { ...mockState.mcp };
    case seg[0] === "mcp" && seg[1] === "token" && seg[2] === "reveal":
      return { token: "mock_local_mcp_token_for_dev_only" };
    case seg[0] === "mcp" && seg[1] === "token" && seg[2] === "rotate":
      mockState.mcp = { ...mockState.mcp, tokenMasked: "ddmcp_••••9f2a" };
      return { ...mockState.mcp };
    case seg[0] === "integrations" && seg[1] === "obsidian" && method === "GET":
      return { ...mockState.obsidian };
    case seg[0] === "integrations" && seg[1] === "obsidian" && method === "PUT":
      mockState.obsidian = {
        vaultPath: String(body?.vaultPath ?? mockState.obsidian.vaultPath),
        folderName: String(body?.folderName ?? mockState.obsidian.folderName),
        includeElites: Boolean(body?.includeElites ?? mockState.obsidian.includeElites),
      };
      return { ...mockState.obsidian };
    case seg[0] === "integrations" && seg[1] === "obsidian" && seg[2] === "sync":
      return {
        writtenFiles: 3,
        totalHighlights: 8,
        targetDir: `${mockState.obsidian.vaultPath || "/tmp/vault"}/${mockState.obsidian.folderName || "DedaoSip"}`,
      };
    case seg[0] === "integrations" && seg[1] === "anki" && method === "GET":
      return { ...mockState.anki };
    case seg[0] === "integrations" && seg[1] === "anki" && method === "PUT":
      mockState.anki = {
        url: String(body?.url ?? mockState.anki.url),
        deck: String(body?.deck ?? mockState.anki.deck),
      };
      return { ...mockState.anki };
    case seg[0] === "integrations" && seg[1] === "anki" && seg[2] === "test":
      return { ok: true, version: 6, deck: mockState.anki.deck };
    case seg[0] === "integrations" && seg[1] === "anki" && seg[2] === "sync":
      return { added: 4, skipped: 2, total: 6 };
    case seg[0] === "review" && seg[1] === "due":
      return {
        dueCount: mockState.reviewCards.length,
        reviewedToday: mockState.reviewedToday,
        totalCards: mockState.reviewCards.length + mockState.reviewedToday,
        cards: mockState.reviewCards,
      };
    case seg[0] === "review" && seg[2] === "rate" && method === "POST": {
      const idx = mockState.reviewCards.findIndex((c: any) => c.id === seg[1]);
      const card = idx >= 0 ? mockState.reviewCards.splice(idx, 1)[0] : { id: seg[1] };
      mockState.reviewedToday += 1;
      return { ...card, reps: (card.reps || 0) + 1, lastReviewAt: now() };
    }
    case seg[0] === "review" && seg[1] === "cards" && method === "POST": {
      const created = {
        id: `rc-${Date.now()}`,
        sourceType: body?.sourceType || "feynman",
        productEnid: body?.productEnid || "",
        productTitle: body?.productTitle || "",
        lessonKind: body?.lessonKind || "course",
        lessonEnid: body?.lessonEnid || "",
        lessonTitle: body?.lessonTitle || "",
        author: body?.author || "",
        front: String(body?.front || ""),
        back: String(body?.back || ""),
        stability: 1,
        difficulty: 5,
        reps: 0,
        lapses: 0,
        state: 0,
        dueAt: now(),
        lastReviewAt: 0,
        createdAt: now(),
        intervalPreviews: { "1": 0.01, "2": 0.5, "3": 1, "4": 4 },
      };
      mockState.reviewCards.unshift(created);
      return created;
    }
    case seg[0] === "actions" && !seg[1] && method === "GET": {
      const st = q.get("status") || "all";
      const list = mockState.actions.filter((a: any) => (st === "all" ? true : a.status === st));
      return { list };
    }
    case seg[0] === "actions" && !seg[1] && method === "POST": {
      const item = {
        id: `act-${Date.now()}`,
        highlightId: body?.highlightId || "",
        productEnid: body?.productEnid || "",
        productTitle: body?.productTitle || "",
        lessonKind: body?.lessonKind || "course",
        lessonEnid: body?.lessonEnid || "",
        lessonTitle: body?.lessonTitle || "",
        text: String(body?.text || ""),
        status: "open" as const,
        dueDate: body?.dueDate || "",
        createdAt: now(),
        completedAt: 0,
      };
      mockState.actions.unshift(item);
      return item;
    }
    case seg[0] === "actions" && Boolean(seg[1]) && method === "PATCH": {
      const item = mockState.actions.find((a: any) => a.id === seg[1]);
      if (item) {
        if (body?.text !== undefined) item.text = String(body.text);
        if (body?.status === "open" || body?.status === "done") {
          item.status = body.status;
          item.completedAt = body.status === "done" ? now() : 0;
        }
        if (body?.dueDate !== undefined) item.dueDate = String(body.dueDate);
      }
      return item ?? { id: seg[1], text: "", status: "open", createdAt: now() };
    }
    case seg[0] === "actions" && Boolean(seg[1]) && method === "DELETE": {
      mockState.actions = mockState.actions.filter((a: any) => a.id !== seg[1]);
      return { deleted: true };
    }
    case seg[0] === "ai" && seg[1] === "merge-notes" && method === "POST": {
      const items = Array.isArray(body?.items) ? body.items : [];
      const lines = [
        `## ${String(body?.title || "精选学习笔记")}`,
        "",
        "### 核心结论",
        ...items.map((it: any, idx: number) => `${idx + 1}. ${String(it?.answer || "").slice(0, 120)}`),
        "",
        "### 行动启发",
        "- 结合当前工作场景挑选 1 条要点在 48 小时内试行。",
      ];
      return { markdown: lines.join("\n"), isFallback: true };
    }
    case seg[0] === "aichannel" && seg[1] === "overview" && method === "GET":
      return getMockAIChannelOverview();
    case seg[0] === "aichannel" && seg[1] === "topic" && Boolean(seg[2]) && method === "GET": {
      const tid = Number(seg[2]);
      const ov = getMockAIChannelOverview();
      for (const cat of ov.categories) {
        const found = cat.list.find((t) => t.id === tid);
        if (found) return { topic: found };
      }
      return {
        topic: {
          id: tid,
          title: `专题 #${tid}`,
          intro: "精选实战内容",
          description: "",
          length: 1,
          contentType: 1,
          items: [ov.categories[0].list[0].items[0]],
        },
      };
    }
    case seg[0] === "ai" && seg[1] === "feynman" && seg[2] === "quiz":
      return {
        questions: [
          {
            id: "fq-1",
            question: "如果让你用一句话向非专业同事解释本讲的核心判断，你会怎么说？",
            hint: "可以结合「机会成本」与「放弃的最大价值」展开。",
            keyPoints: ["机会成本", "放弃的最大代价"],
          },
          {
            id: "fq-2",
            question: "结合你近期的一个决策场景，本讲的方法会如何改变你的判断顺序？",
            hint: "试着先剥离已经发生的沉没成本。",
            keyPoints: ["沉没成本", "边际增量"],
          },
        ],
        isFallback: true,
      };
    case seg[0] === "ai" && seg[1] === "feynman" && seg[2] === "grade":
      return {
        score: 86,
        strengths: ["抓住了核心概念的本质定义", "能够结合具体场景做迁移表达"],
        blindSpots: ["还可以补充边界条件与反例，让论证更严谨"],
        modelAnswer: "核心在于把**沉没成本**与**边际增量**拆开看：过去投入不再影响未来，真正决定下一步的是继续投入能带来的新增回报。",
        suggestedCard: {
          front: String(body?.question || "什么是机会成本？"),
          back: "成本是放弃了的最大代价；做决策时只看边际增量，不被沉没成本绑架。",
        },
        isFallback: true,
      };
    case seg[0] === "course" && seg[2] === "map" && method === "POST": {
      const p = products.find((x) => x.enid === seg[1]);
      return {
        courseEnid: seg[1],
        courseTitle: p?.title || "精品课程",
        goal: String(body?.goal || ""),
        clusters: [
          { title: "底层思维框架", summary: "建立稀缺、成本与边际思维的核心分析工具。", lessonEnids: ["a1", "a2", "a3"] },
          { title: "长期主义与复利", summary: "在不确定环境中构建可持续的认知与资产复利。", lessonEnids: ["a4", "a5"] },
        ],
        quickPath: [
          { lessonEnid: "a1", title: "第 1 讲 · 稀缺与选择", reason: "全课总纲，建立核心前提" },
          { lessonEnid: "a2", title: "第 2 讲 · 成本是放弃的最大代价", reason: "高频决策工具，迁移价值最高" },
        ],
        isFallback: true,
        updatedAt: now(),
      };
    }
    case seg[0] === "stats" && seg[1] === "weekly-digest":
      return {
        weekKey: "2026-W51",
        startDate: "2026-12-10",
        endDate: "2026-12-16",
        totalSeconds: 6420,
        activeDays: 5,
        lessonsStudied: 6,
        highlightsAdded: 12,
        notesAdded: 5,
        actionsCompleted: 2,
        actionsOpen: 3,
        summaryMarkdown: "本周你的学习节奏稳定，重点围绕**经济学思维与长期决策**展开。\n\n- 高频划线主题集中在「机会成本」与「边际思维」\n- 建议下周优先收尾进度已过半的课程，并完成 2 条未勾选行动清单。",
        recommendedFinishUp: products.slice(0, 2).map((p) => ({
          enid: p.enid,
          title: p.title,
          author: p.author,
          kind: p.kind,
          progress: p.progress || 42,
          lastStudiedAt: p.lastStudiedAt,
        })),
        isFallback: true,
        updatedAt: now(),
      };
  }
  throw new ApiError("not_found", `mock 未实现：${key}`);
}

const DEFAULT_MOCK_QUICK_PROMPTS = [
  { id: "qp-1", title: "找漏洞与前提", slash: "找漏洞", category: "批判思考", scope: "all", body: "请帮我审视本讲的核心论证，指出可能隐含的前提假设与边界条件。", builtin: true },
  { id: "qp-2", title: "转化为行动清单", slash: "行动化", category: "行动落地", scope: "all", body: "结合我的学习画像，把本讲方法翻译成我本周可执行的 3 条具体动作。", builtin: true },
  { id: "qp-3", title: "用生活类比讲透", slash: "类比", category: "精读拆解", scope: "all", body: "请用 2 个贴近日常工作与生活的具体类比重新解释本讲核心概念。", builtin: true },
  { id: "qp-4", title: "费曼追问检验", slash: "费曼", category: "主动回忆", scope: "all", body: "围绕本讲最关键的 2 个判断向我提问，等我回答后再点评。", builtin: true },
  { id: "qp-5", title: "三句话精炼卡片", slash: "精炼", category: "精读拆解", scope: "all", body: "把本讲压缩成 3 句话：核心结论、关键依据与一条启发。", builtin: true },
  { id: "qp-6", title: "寻找反方视角", slash: "反方", category: "批判思考", scope: "all", body: "站在反方立场给出对本讲主观点最有力的质疑与反例。", builtin: true },
];

const mockState: any = {
  aiMemory: "# 我的学习画像\n\n- 关注领域：宏观经济、产品策略、AI 工程实践\n- 伴读偏好：先给结构框架，再结合工作场景举反例",
  quickPrompts: [...DEFAULT_MOCK_QUICK_PROMPTS],
  mcp: {
    enabled: true,
    running: true,
    endpointUrl: "http://127.0.0.1:41937/mcp",
    tokenMasked: "ddmcp_••••4a1c",
    hasToken: true,
    tools: [
      { name: "search_library", description: "Search cached lessons and highlights" },
      { name: "get_lesson", description: "Read full lesson transcript" },
      { name: "list_highlights", description: "List highlights and notes" },
      { name: "get_connections", description: "Find ambient connections" },
      { name: "get_reading_memory", description: "Read MEMORY.md" },
    ],
  },
  obsidian: { vaultPath: "", folderName: "DedaoSip", includeElites: true },
  anki: { url: "http://127.0.0.1:8765", deck: "细品得到 · 知识复习" },
  reviewedToday: 1,
  reviewCards: [
    {
      id: "rc-1",
      sourceType: "highlight",
      productEnid: "p1",
      productTitle: "薛兆丰的经济学课",
      lessonKind: "course",
      lessonEnid: "a1",
      lessonTitle: "第 1 讲 · 稀缺与选择",
      author: "薛兆丰",
      blockIndex: 1,
      front: "成本是放弃了的最大代价，而不是已经支付的沉没成本。",
      back: "做决策时永远向前看边际收益与机会成本。",
      stability: 1.2,
      difficulty: 5.0,
      reps: 1,
      lapses: 0,
      state: 1,
      dueAt: Math.floor(Date.now() / 1000) - 60,
      lastReviewAt: 0,
      createdAt: Math.floor(Date.now() / 1000) - 86400,
      intervalPreviews: { "1": 0.01, "2": 0.5, "3": 2.4, "4": 6.1 },
    },
  ],
  actions: [
    {
      id: "act-1",
      productEnid: "p1",
      productTitle: "薛兆丰的经济学课",
      lessonKind: "course",
      lessonEnid: "a1",
      lessonTitle: "第 1 讲 · 稀缺与选择",
      text: "下次做项目排期评审前，先写下放弃的次优方案（机会成本）",
      status: "open",
      dueDate: "",
      createdAt: Math.floor(Date.now() / 1000) - 3600,
      completedAt: 0,
    },
  ],
};

export async function mockBrainAsk(
  body: any,
  handlers: {
    onDelta: (chunk: string) => void;
    onCitations: (citations: any[]) => void;
    onDone: () => void;
    onError: (msg: string) => void;
    onSuggestions?: (suggestions: string[]) => void;
  },
  signal?: AbortSignal,
): Promise<string> {
  const citations = [
    {
      index: 1,
      kind: "article",
      id: "a1",
      productEnid: products[0]?.enid || "p1",
      productTitle: products[0]?.title || "薛兆丰的经济学课",
      lessonKind: "course",
      lessonEnid: "a1",
      lessonTitle: "第 1 讲 · 稀缺与选择",
      author: products[0]?.author || "薛兆丰",
      blockIndex: 1,
      audioTime: 125,
      snippet: PARAS[0],
      score: 0.94,
    },
  ];
  handlers.onCitations(citations);
  if (body?.productEnids?.length) citations.forEach((c) => (c.productEnid = String(body.productEnids[0])));
  const text = `### 跨课程综合对照\n\n围绕「${String(body?.question || "书房提问")}」，结合你书房中的讲稿与笔记 [1]：\n\n- **跨课共识**：长期决策应聚焦结构性趋势与机会成本，而非短期噪音。\n- **行动建议**：将关键判断落成可复盘的行动清单，每周回看一次。`;
  let full = "";
  for (const ch of text.match(/.{1,6}/gs) || []) {
    if (signal?.aborted) throw new DOMException("aborted", "AbortError");
    await delay(15);
    full += ch;
    handlers.onDelta(ch);
  }
  if (body?.saveThread || body?.threadId) {
    const msgs = [...((body?.history as any[]) || []), { role: "user", content: String(body?.question || "") }, { role: "assistant", content: full }];
    const t = mockUpsertThread({
      id: body?.threadId || "",
      kind: "brain",
      targetKey: "",
      messages: msgs,
      citations,
      productEnids: body?.productEnids || [],
    });
    (handlers as any).onThreadId?.(t.id);
  }
  handlers.onSuggestions?.([
    "各位老师的观点有哪些关键分歧？",
    "把这些共识整理成 3 条可执行清单",
  ]);
  handlers.onDone();
  return full;
}

export async function mockStream(
  _path: string,
  body: any,
  onDelta: (d: string, full: string) => void,
  signal?: AbortSignal,
  onDoneMeta?: (meta: { suggestions?: string[]; imagesUsed?: number }) => void,
): Promise<string> {
  const ctxTitle = body?.title ? `《${String(body.title)}》` : "当前内容";
  const engineTag = body?.providerId
    ? ` · ${String(body.providerId)}${body?.model ? `/${String(body.model)}` : ""}`
    : "";
  const text = body?.question
    ? `关于「${String(body.question).slice(0, 28)}」（结合${ctxTitle}）：核心框架围绕**机会成本与边际思维**展开。\n\n1. **机会成本**：选择意味着放弃，放弃的最大价值才是真实代价；\n2. **清理沉没成本**：过去无法收回的投入不应绑架当下决策；\n3. **边际迭代**：在下一步新增投入处寻找最优解。\n\n（mock 回答${engineTag}）`
    : `## ${body?.targetKind === "ebook" ? "本章结构化导读" : "本讲核心导读"}\n\n- **核心论点**：资源稀缺决定选择，选择即放弃，放弃的最高价值即成本。\n- **思维脉络**：从识别机会成本 → 剥离沉没成本 → 建立长期主义复利视角。\n- **行动建议**：下次做关键决策前，先写下因此放弃的最佳备选方案。\n\n（mock 导读${engineTag}）`;
  let full = "";
  for (const ch of text.match(/.{1,4}/gs) || []) {
    if (signal?.aborted) throw new DOMException("aborted", "AbortError");
    await delay(20);
    full += ch;
    onDelta(ch, full);
  }
  onDoneMeta?.({
    suggestions: body?.question
      ? ["能结合实际工作再举一个反例吗？", "这一观点最容易被误解的前提是什么？"]
      : undefined,
    imagesUsed: body?.includeImages ? 1 : 0,
  });
  return full;
}

function getMockAIChannelOverview() {
  const mkItem = (
    productId: number,
    enId: string,
    title: string,
    difficultyLevel: number,
    productType = 65,
    duration = 720,
    progress = 0,
  ) => ({
    productType,
    productId,
    enId,
    classId: 100 + productId,
    classEnId: `ai_cls_${productId}`,
    title,
    cover: cover(title, productId),
    summary: `围绕「${title}」的实战拆解与可复用工作流。`,
    difficultyLevel,
    hasVideo: productType === 65,
    hasLive: false,
    duration,
    progress,
    publishTime: now() - productId * DAY,
    learnCount: 1200 + productId * 317,
    isRead: progress >= 100,
    sourceName: "得到 AI 学习圈",
  });
  return {
    info: {
      channelId: 1000,
      title: "得到 AI 学习圈",
      description: "精选 AI 实战课、工具教程与岗位工作流。",
      logo: cover("AI", 2),
      isVip: true,
      totalSubscribers: 86420,
      sellingPoints: [
        { countDesc: "120+", name: "实战课程" },
        { countDesc: "40+", name: "工具专题" },
      ],
      tips: ["会员有效期至 2027-01-09"],
    },
    vip: {
      isVip: true,
      surplusDays: 180,
      isEverSubscribed: true,
      expireTime: now() + 180 * DAY,
      tip: "会员有效期至 2027-01-09",
    },
    categories: [
      {
        categoryId: 1,
        categoryName: "主题找课",
        list: [
          {
            id: 101,
            title: "提示词工程与思维链",
            intro: "掌握结构化提问与推理拆解。",
            description: "",
            length: 2,
            contentType: 1,
            items: [
              mkItem(1, "ai_l_1", "结构化提示词的五要素", 1, 65, 640, 100),
              mkItem(2, "ai_l_2", "多步推理与自我校验工作流", 2, 65, 920, 45),
            ],
          },
          {
            id: 102,
            title: "AI Agent 实战",
            intro: "从工具调用到自动化流水线。",
            description: "",
            length: 1,
            contentType: 1,
            items: [mkItem(3, "ai_l_3", "构建你的个人研究 Agent", 3, 66, 1800, 0)],
          },
        ],
      },
      {
        categoryId: 2,
        categoryName: "工具找课",
        list: [
          {
            id: 201,
            title: "写作与知识管理",
            intro: "用 AI 搭建第二大脑。",
            description: "",
            length: 1,
            contentType: 1,
            items: [mkItem(4, "ai_l_4", "长文档精读与卡片化归档", 1, 65, 580, 20)],
          },
        ],
      },
      {
        categoryId: 3,
        categoryName: "岗位找课",
        list: [
          {
            id: 301,
            title: "产品与运营",
            intro: "提效需求分析与数据复盘。",
            description: "",
            length: 1,
            contentType: 1,
            items: [mkItem(5, "ai_l_5", "用 AI 加速用户访谈洞察", 2, 65, 810, 0)],
          },
        ],
      },
    ],
  };
}


// ───────────────────────── AI 时代深度学习升级 mock（CONTRACT §4） ─────────────────────────

export const MOCK_UNHANDLED = Symbol("mock-unhandled");
let learnSeq = 0;
const learnId = (p: string) => `${p}-${Date.now().toString(36)}-${++learnSeq}`;

const mockThreads: any[] = [];
function mockUpsertThread(t: any): any {
  const ts = now();
  const msgs = Array.isArray(t.messages) ? t.messages : [];
  const firstUser = msgs.find((m: any) => m.role === "user")?.content || "";
  const existing = t.id ? mockThreads.find((x) => x.id === t.id) : null;
  if (existing) {
    Object.assign(existing, t, { updatedAt: ts });
    if (!existing.title) existing.title = String(firstUser).slice(0, 40);
    return existing;
  }
  const created = {
    citations: [],
    productEnids: [],
    targetKey: "",
    kind: "brain",
    ...t,
    id: t.id || learnId("th"),
    title: t.title || String(firstUser).slice(0, 40) || "新对话",
    messages: msgs,
    createdAt: ts,
    updatedAt: ts,
  };
  mockThreads.unshift(created);
  return created;
}

const mockStudyTopics: any[] = [];
const mockTopicSources = new Map<string, any[]>();
const mockModels: any[] = [
  {
    id: "mm-1",
    name: "机会成本",
    category: "经济学",
    summary: "选择的真实代价是被放弃的最佳备选方案的价值。",
    boundaries: "适用于资源有限、存在互斥选项的决策。",
    pitfalls: "把沉没成本误当机会成本。",
    myCases: "",
    sourceProductEnid: "p1",
    sourceProductTitle: "薛兆丰的经济学课",
    sourceLessonKind: "course",
    sourceLessonEnid: "a1",
    sourceLessonTitle: "第 1 讲 · 稀缺与选择",
    author: "薛兆丰",
    useCount: 2,
    createdAt: now() - DAY,
    updatedAt: now() - DAY,
  },
];
let mockEmbedding: any = { enabled: false, providerId: "ollama", baseUrl: "http://127.0.0.1:11434/v1", model: "nomic-embed-text", hasKey: false };
const mockEmbeddingProviders = [
  { id: "ollama", name: "Ollama 本地", defaultBaseUrl: "http://127.0.0.1:11434/v1", defaultModel: "nomic-embed-text", suggestedModels: ["nomic-embed-text", "bge-m3"], needsKey: false, isLocal: true },
  { id: "siliconflow", name: "硅基流动", defaultBaseUrl: "https://api.siliconflow.cn/v1", defaultModel: "BAAI/bge-m3", suggestedModels: ["BAAI/bge-m3"], needsKey: true, isLocal: false },
  { id: "openai", name: "OpenAI", defaultBaseUrl: "https://api.openai.com/v1", defaultModel: "text-embedding-3-small", suggestedModels: ["text-embedding-3-small"], needsKey: true, isLocal: false },
  { id: "custom", name: "自定义兼容", defaultBaseUrl: "", defaultModel: "", suggestedModels: [], needsKey: true, isLocal: false },
];
let mockBatch: any = { status: "idle", currentEnid: "", doneProducts: 0, totalProducts: 0, cachedLessons: 0, totalLessons: 0, items: [] };

function topicDetail(t: any) {
  const sources = mockTopicSources.get(t.id) || [];
  const threads = mockThreads.filter((x) => x.kind === "topic" && x.targetKey === t.id);
  return { ...t, sourceCount: sources.length, threadCount: threads.length, sources, threads };
}

function mockLearnHandle(method: string, seg: string[], q: URLSearchParams, body: any): unknown {
  const key = `${method} /${seg.join("/")}`;
  // AI 对话持久化
  if (seg[0] === "ai" && seg[1] === "threads") {
    if (!seg[2]) {
      if (method === "GET") {
        const kind = q.get("kind") || "";
        const tk = q.get("targetKey") || "";
        return { threads: mockThreads.filter((t) => (!kind || t.kind === kind) && (!tk || t.targetKey === tk)) };
      }
      if (method === "POST") return mockUpsertThread(body || {});
    }
    const t = mockThreads.find((x) => x.id === seg[2]);
    if (method === "DELETE") {
      const i = mockThreads.findIndex((x) => x.id === seg[2]);
      if (i >= 0) mockThreads.splice(i, 1);
      return { deleted: true, id: seg[2] };
    }
    if (!t) throw new ApiError("not_found", "对话不存在", 404);
    if (method === "PUT") return mockUpsertThread({ ...t, ...body, id: t.id });
    return t;
  }
  // 专题研究本
  if (seg[0] === "topics") {
    if (key === "GET /topics") return { topics: mockStudyTopics.map((t) => ({ ...t, ...topicDetail(t), sources: undefined, threads: undefined })) };
    if (key === "POST /topics") {
      const t = { id: learnId("tp"), title: String(body?.title || "未命名专题"), description: String(body?.description || ""), livingDoc: "", createdAt: now(), updatedAt: now() };
      mockStudyTopics.unshift(t);
      mockTopicSources.set(t.id, []);
      if (Array.isArray(body?.sources)) mockLearnHandle("POST", ["topics", t.id, "sources"], q, { sources: body.sources });
      return topicDetail(t);
    }
    const t = mockStudyTopics.find((x) => x.id === seg[1]);
    if (!t) throw new ApiError("not_found", "专题不存在", 404);
    if (!seg[2]) {
      if (method === "GET") return topicDetail(t);
      if (method === "PATCH") {
        Object.assign(t, body || {}, { updatedAt: now() });
        return topicDetail(t);
      }
      if (method === "DELETE") {
        mockStudyTopics.splice(mockStudyTopics.indexOf(t), 1);
        return { deleted: true, id: t.id };
      }
    }
    if (seg[2] === "sources") {
      const list = mockTopicSources.get(t.id) || [];
      if (method === "DELETE") {
        const next = list.filter((x) => x.id !== seg[3]);
        mockTopicSources.set(t.id, next);
        return { deleted: true, sources: next };
      }
      const incoming: any[] = Array.isArray(body?.sources) ? body.sources : [body];
      const added = incoming.map((s) => ({
        id: learnId("src"),
        topicId: t.id,
        sourceKind: s.sourceKind || "note",
        productEnid: s.productEnid || "",
        lessonKind: s.lessonKind || "",
        lessonEnid: s.lessonEnid || "",
        title: s.title || products.find((p) => p.enid === s.productEnid)?.title || "资料",
        author: s.author || "",
        snippet: s.snippet || PARAS[0],
        addedAt: now(),
      }));
      list.push(...added);
      mockTopicSources.set(t.id, list);
      return { added, sources: list };
    }
    if (seg[2] === "synthesize") {
      const sources = mockTopicSources.get(t.id) || [];
      t.livingDoc = `# ${t.title} · 专题认知活文档\n\n## 核心共识\n\n- 基于 ${sources.length} 份资料的综合：长期决策应聚焦机会成本与边际增量。\n\n## 分歧与张力\n\n- 不同作者对「何时止损」的判断标准不同。\n\n## 我的行动\n\n- 每周复盘一次关键判断。`;
      t.updatedAt = now();
      return { topic: t, livingDoc: t.livingDoc, isFallback: true, modelLabel: "本地兜底", citations: [] };
    }
  }
  // 思维模型库
  if (seg[0] === "models") {
    if (key === "GET /models") {
      const kw = (q.get("q") || "").toLowerCase();
      const cat = q.get("category") || "";
      const list = mockModels
        .filter((m) => (!cat || m.category === cat) && (!kw || `${m.name}${m.summary}`.toLowerCase().includes(kw)))
        .sort((a, b) => b.useCount - a.useCount);
      return { models: list, categories: Array.from(new Set(mockModels.map((m) => m.category).filter(Boolean))) };
    }
    if (key === "POST /models/extract") {
      return {
        candidates: [
          { name: "边际思维", category: "经济学", summary: "只看下一单位投入带来的新增收益与成本。", boundaries: "可量化增量的场景", pitfalls: "忽略整体结构性约束", myCases: "", sourceProductEnid: body?.productEnid || "", sourceProductTitle: body?.sourceTitle || "", sourceLessonKind: body?.lessonKind || "", sourceLessonEnid: body?.lessonEnid || "", sourceLessonTitle: body?.title || "", author: body?.author || "" },
          { name: "沉没成本谬误", category: "决策", summary: "已发生且不可收回的投入不应影响未来决策。", boundaries: "投入不可回收时", pitfalls: "把承诺一致性误判为沉没成本", myCases: "", sourceProductEnid: body?.productEnid || "", sourceProductTitle: body?.sourceTitle || "", sourceLessonKind: body?.lessonKind || "", sourceLessonEnid: body?.lessonEnid || "", sourceLessonTitle: body?.title || "", author: body?.author || "" },
        ],
        isFallback: true,
        modelLabel: "本地兜底",
      };
    }
    if (key === "POST /models") {
      const name = String(body?.name || "").trim();
      const exist = mockModels.find((m) => m.name.toLowerCase() === name.toLowerCase());
      if (exist) {
        for (const [k, v] of Object.entries(body || {})) if (v && !exist[k]) exist[k] = v;
        exist.updatedAt = now();
        return exist;
      }
      const m = { category: "", summary: "", boundaries: "", pitfalls: "", myCases: "", sourceProductEnid: "", sourceProductTitle: "", sourceLessonKind: "", sourceLessonEnid: "", sourceLessonTitle: "", author: "", ...body, name, id: learnId("mm"), useCount: 0, createdAt: now(), updatedAt: now() };
      mockModels.unshift(m);
      return m;
    }
    const m = mockModels.find((x) => x.id === seg[1]);
    if (method === "DELETE") {
      if (m) mockModels.splice(mockModels.indexOf(m), 1);
      return { deleted: true, id: seg[1] };
    }
    if (!m) throw new ApiError("not_found", "模型不存在", 404);
    if (method === "PATCH") Object.assign(m, body || {}, { updatedAt: now() });
    return m;
  }
  // 苏格拉底追问
  if (key === "POST /ai/feynman/followup") {
    const rounds = ((body?.history as any[]) || []).filter((h) => h.role === "user").length;
    if (rounds >= 3) {
      return {
        reply: "讲得很透了！最后试着把它迁移到你工作中的一个真实决策里。",
        followUpQuestion: "",
        readyToGrade: true,
        suggestedModel: { name: String(body?.question || "本讲核心模型").slice(0, 16), summary: (body?.keyPoints || []).join("；") || "本讲的核心判断", boundaries: "资源有限、存在互斥选项时", pitfalls: "混淆沉没成本与机会成本" },
        isFallback: true,
      };
    }
    return {
      reply: rounds <= 1 ? "你抓住了结论，我们再往深处挖一层因果。" : "很好，现在来检验它的边界。",
      followUpQuestion: rounds <= 1 ? "为什么会这样？背后起作用的因果机制是什么？" : "在什么情况下这个结论会失效？能举一个反例吗？",
      readyToGrade: false,
      isFallback: true,
    };
  }
  // 今日学习台
  if (key === "GET /today/focus") {
    const p = products.find((x) => x.kind !== "ebook");
    const lesson = p ? lessonsFor(p)[0]?.lessons?.[1] : undefined;
    return {
      dueReviewCount: (mockState.reviewCards || []).length,
      dueCardsPreview: (mockState.reviewCards || []).slice(0, 3),
      openActionsTop: (mockState.actions || []).filter((a: any) => a.status === "open").slice(0, 3),
      resumeLesson: p && lesson
        ? { productEnid: p.enid, productTitle: p.title, productKind: p.kind, cover: p.cover, lessonKind: lesson.kind, lessonEnid: lesson.enid, lessonTitle: lesson.title, reason: "next", listenPosition: 0, progress: 20 }
        : null,
      streakDays: user.studySerialDays,
      todaySeconds: user.todayStudyTime,
      mentalModelCount: mockModels.length,
      topicCount: mockStudyTopics.length,
    };
  }
  // 混合语义向量检索
  if (seg[0] === "ai" && seg[1] === "embedding") {
    if (seg[2] === "config") {
      if (method === "PUT") {
        const { apiKey, clearKey, ...rest } = body || {};
        mockEmbedding = { ...mockEmbedding, ...rest, hasKey: clearKey ? false : apiKey ? true : mockEmbedding.hasKey };
      }
      return { ...mockEmbedding, providers: mockEmbeddingProviders };
    }
    const status = { enabled: mockEmbedding.enabled, running: false, indexedCount: mockEmbedding.enabled ? 42 : 0, totalDocs: 42, model: mockEmbedding.model, providerId: mockEmbedding.providerId, lastError: "" };
    if (seg[2] === "index" && method === "DELETE") return { stopped: true };
    if (seg[2] === "index" && !mockEmbedding.enabled) throw new ApiError("bad_request", "请先启用语义向量检索", 400);
    return status;
  }
  // 书房批量低速建库
  if (seg[0] === "library" && seg[1] === "batch-prefetch") {
    if (method === "POST") {
      const enids: string[] = Array.isArray(body?.productEnids) ? body.productEnids : [];
      if (!enids.length) throw new ApiError("bad_request", "请选择要建库的课程", 400);
      for (const enid of enids) {
        if (mockBatch.items.some((i: any) => i.enid === enid)) continue;
        const p = products.find((x) => x.enid === enid);
        const total = p ? lessonsFor(p).reduce((n, c) => n + c.lessons.length, 0) : 0;
        mockBatch.items.push({ enid, title: p?.title || enid, kind: p?.kind || "course", status: p?.kind === "ebook" ? "skipped" : "done", cachedLessons: total, totalLessons: total });
      }
      const done = mockBatch.items.filter((i: any) => i.status === "done");
      mockBatch = { ...mockBatch, status: "done", currentEnid: "", doneProducts: done.length, totalProducts: mockBatch.items.length, cachedLessons: done.reduce((n: number, i: any) => n + i.cachedLessons, 0), totalLessons: done.reduce((n: number, i: any) => n + i.totalLessons, 0) };
      return mockBatch;
    }
    if (method === "DELETE") {
      mockBatch = { status: "idle", currentEnid: "", doneProducts: 0, totalProducts: 0, cachedLessons: 0, totalLessons: 0, items: [] };
      return { stopped: true, status: mockBatch };
    }
    return mockBatch;
  }
  return MOCK_UNHANDLED;
}

/** 多事件 SSE（专题 ask / 决策诊断）mock */
export async function mockLearnStream(
  path: string,
  body: any,
  onEvent: (ev: any, full: string) => void,
  signal?: AbortSignal,
): Promise<string> {
  const seg = path.split("?")[0].split("/").filter(Boolean).slice(1).map(decodeURIComponent);
  let text = "";
  let threadId = "";
  if (seg[0] === "topics" && seg[2] === "ask") {
    const sources = mockTopicSources.get(seg[1]) || [];
    const citations = sources.slice(0, 6).map((s, i) => ({ index: i + 1, kind: s.sourceKind === "ebook_chapter" ? "ebook" : "article", id: s.id, productEnid: s.productEnid, productTitle: s.title, lessonKind: s.lessonKind || (s.sourceKind === "ebook_chapter" ? "ebook" : "course"), lessonEnid: s.lessonEnid, lessonTitle: s.title, snippet: s.snippet }));
    onEvent({ citations, sourceCount: sources.length }, "");
    text = `### 专题综合回答\n\n围绕「${String(body?.question || "")}」，综合 ${sources.length} 份资料 [1]：核心在于**机会成本与边际增量**。`;
    const prev = body?.threadId ? mockThreads.find((t) => t.id === body.threadId) : body?.newThread ? null : mockThreads.find((t) => t.kind === "topic" && t.targetKey === seg[1]);
    threadId = prev?.id || "";
  } else {
    const models = mockModels.slice(0, 8).map((m) => ({ id: m.id, name: m.name, category: m.category, summary: m.summary, boundaries: m.boundaries, pitfalls: m.pitfalls, myCases: m.myCases, source: m.sourceProductTitle }));
    onEvent({ models }, "");
    models.forEach((m) => {
      const mm = mockModels.find((x) => x.id === m.id);
      if (mm) mm.useCount++;
    });
    text = `## 问题重述\n\n${String(body?.dilemma || "")}\n\n## 多框架剖析\n\n- **${models[0]?.name || "机会成本"}**：先写下放弃的最佳备选。\n\n## 行动矩阵\n\n| 行动 | 优先级 |\n| --- | --- |\n| 列出备选方案 | 高 |\n\n## 一句话结论\n\n先算清机会成本再决定。`;
  }
  let full = "";
  for (const ch of text.match(/.{1,6}/gs) || []) {
    if (signal?.aborted) throw new DOMException("aborted", "AbortError");
    await delay(12);
    full += ch;
    onEvent({ delta: ch }, full);
  }
  if (seg[0] === "topics") {
    const t = mockUpsertThread({ id: threadId, kind: "topic", targetKey: seg[1], messages: [...(threadId ? mockThreads.find((x) => x.id === threadId)?.messages || [] : []), { role: "user", content: String(body?.question || "") }, { role: "assistant", content: full }] });
    threadId = t.id;
  } else if (body?.saveThread) {
    threadId = mockUpsertThread({ kind: "diagnose", targetKey: "diagnose", messages: [{ role: "user", content: String(body?.dilemma || "") }, { role: "assistant", content: full }] }).id;
  }
  onEvent({ done: true, threadId }, full);
  return full;
}

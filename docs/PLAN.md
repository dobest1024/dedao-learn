# 细品得到（DedaoSip）课程学习软件实施方案

## Goal Description

参考 [Sip（细品）](file:///Users/gundy/ai/dedao-learn/example/sip/README.md) 的**无干扰三栏纸感工作台、五套东方四字主题、轻纸选文划线金句、随机漫步回顾与 AI 伴读**体验，结合 [dedao-dl](file:///Users/gundy/ai/dedao-learn/example/dedao-dl/CLAUDE.md) 与 [dedao-gui](file:///Users/gundy/ai/dedao-learn/example/dedao-gui/CLAUDE.md) 已验证的**得到（DeDao）全套课程/听书/电子书接口**，在当前仓库 `/Users/gundy/ai/dedao-learn` 从零构建一款专注于**深度学习与知识内化**（而非单纯批量下载）的个人得到课程学习软件。

核心目标：**把买过的得到课程真正学进去、划下来、再遇见。**

---

## User Review Required

我已结合本机环境（`Go 1.27`、`Wails v2.12.0`、`Node 24`、`ffmpeg`）与 KISS 原则完成全部技术与产品拍板：

> [!IMPORTANT]
> **核心拍板决策一览（默认按此执行，如有调整直接回复即可）**
> 1. **运行形态**：采用 **Wails v2 原生 macOS 桌面应用 + 内嵌本地 Loopback HTTP 服务** 双模架构。既可打包为沉浸式无边框 `.app`（保留 macOS 原生红绿灯标题栏），也可独立启动本地 Web 服务在浏览器 / Playwright 中运行与自动化验收。
> 2. **内容范围**：主轴打通 **已购课程（专栏/大师课/分组） + 每天听本书（含名家讲书合集）** 的统一「三栏纸感文稿 + 音视频伴听」闭环；同时内置 **已购电子书架与在线矢量 SVG 阅读器**（严格保留 `0.2 req/s` 令牌桶防风控限流）。
> 3. **音频与文稿联动**：得到音频接口无原生逐句时间戳（仅部分视频课带 `vtt_caption`）。一期内置 **沉浸式 HLS/MP3 伴听播放器（倍速/断点续播/待播队列/视频 VTT 字幕跟随） + 听课时间戳锚点笔记**，并预留 **按需 ASR 逐句对齐接口**（可配 Whisper API 或本机命令为重点单讲生成时间轴，实现「点句回听」）。
> 4. **隐私与凭据安全**：登录态与学习数据全部存储在本地 `~/.dedao-learn/`（权限 `0600`，测试态通过 `DEDAO_LEARN_DATA_DIR` 隔离）；支持**扫码登录（得到 App / 微信）**、**Cookie 登录**及**一键只读导入本机已有 `dedao-dl` 登录会话**，全程绝不向日志或终端打印任何明文 Cookie / Token。

### 系统整体架构

```mermaid
flowchart LR
  subgraph UI["React + TypeScript 前端 (Sip 纸感设计系统)"]
    Shell["三栏工作台 SipShell"]
    Reader["结构化文稿 / SVG 电子书阅读器"]
    Player["HLS/MP3/VOD 伴听播放器"]
    FloatBar["轻纸选文浮条 & 金句海报工坊"]
    Companion["右侧伴读栏 (重点 / AI 问答 / 笔记留言)"]
    Hub["随机漫步 & 知识本 & ⌘K 搜索"]
  end

  subgraph Core["Go 核心引擎 (Wails v2 宿主 + Loopback HTTP)"]
    API["统一 REST + SSE 接口层"]
    Proxy["防盗链图片代理 & 音视频流/离线缓存代理"]
    DedaoSvc["得到接口适配层 (复用 dedao-dl/gui)"]
    Limiter["电子书 0.2 req/s 令牌桶与错误重试"]
    AI["AI 伴读路由 (OpenAI 兼容 API / 本机 CLI)"]
  end

  subgraph Store["本地持久化 (~/.dedao-learn/)"]
    SQLite["SQLite (WAL + FTS5 trigram 全文索引)"]
    MediaCache["离线音频 MP3 & 图片缓存目录"]
  end

  UI <-->|"HTTP / SSE / Range Stream"| API
  UI <-->|"img / audio / video"| Proxy
  API --> DedaoSvc
  API --> AI
  API <--> SQLite
  Proxy <--> MediaCache
  Proxy --> DedaoSvc
  DedaoSvc --> Limiter
  Limiter -->|"HTTPS Cookies + CSRF"| DedaoCloud["得到服务端 (www.dedao.cn / Volc VOD)"]
```

---

## Proposed Changes

项目采用清晰的 Go 后端 + `frontend/` React 前端分层，每完成一个独立阶段执行一次小步 `git commit`。

### 目录结构总览

```text
/Users/gundy/ai/dedao-learn/
├── main.go                       # Wails v2 桌面入口（无边框 hiddenInset 窗口 + 启动内嵌服务）
├── wails.json                    # Wails v2 构建与打包配置
├── go.mod / go.sum               # Go 模块定义
├── cmd/
│   └── server/main.go            # 独立本地 Web 模式入口（供浏览器直连与 Playwright E2E 测试）
├── internal/
│   ├── config/                   # 数据目录、0600 凭据存储、本机 dedao-dl 会话只读导入
│   ├── db/                       # SQLite WAL 初始化、Schema 迁移、FTS5 trigram 全文检索
│   ├── dedao/                    # 得到 HTTP 客户端与全领域接口（迁移精简自 dedao-dl + dedao-gui）
│   ├── cache/                    # 课程/单讲本地落盘同步、离线 MP3 下载（可选调用 ffmpeg）
│   ├── ai/                       # AI 伴读流式问答与本讲导读生成（OpenAI 兼容 + 本机 CLI）
│   └── server/                   # Loopback HTTP/SSE 路由、图片防盗链代理、媒体流代理
└── frontend/
    ├── package.json
    ├── vite.config.ts
    └── src/
        ├── theme/tokens.ts       # Sip 5 套四字配色主题（霜银琥珀等）+ 明暗模式 + 排版参数
        ├── api/client.ts         # 类型安全的后端 API 与 SSE 客户端
        ├── stores/               # Zustand 状态库（auth / workspace / reader / player / walk）
        └── components/
            ├── layout/           # SipShell 三栏可拖拽容器、Sidebar、Splitter
            ├── auth/             # 扫码登录、Cookie 登录与本机会话一键导入弹窗
            ├── course/           # 已购课程网格/列表、自定义分组、章节与单讲流 StreamList
            ├── reader/           # 结构化 AST 文稿渲染器、Aa 排版浮层、轻纸选文浮条
            ├── player/           # 沉浸式音频/视频伴听条、待播队列、倍速与 VTT/ASR 字幕跟随
            ├── companion/        # 右侧伴读栏（划重点导读 / AI 伴读问答 / 个人笔记与热门留言）
            ├── poster/           # 12 款东方出版级金句海报 Canvas 渲染与 PNG 导出弹窗
            ├── ebook/            # 双栏电子书架（网格 + 云端/本地书摘栏）与懒挂载 SVG 阅读器
            └── hub/              # 随机漫步 WalkView、知识本（金句导出 + 52 周热力图）、⌘K 搜索弹窗
```

---

### 组件一：得到接口适配层（复用与整合 `dedao-dl` / `dedao-gui`）

从 `dedao-dl/services` 与 `dedao-gui/backend/services` 提炼纯洁、无全局单例污染的 Go 客户端包 `internal/dedao`，完整覆盖以下接口映射：

| 业务域 | 核心功能 | 复用得到接口路径 |
| --- | --- | --- |
| 认证与会话 | 扫码 Token、二维码获取、轮询登录、用户信息 | `/loginapi/getAccessToken`、`/oauth/api/embedded/qrcode`、`/oauth/api/embedded/qrcode/check_login`、`/api/pc/user/info` |
| 已购导航与课程 | 分类统计、分组筛选、已购列表、分组内列表 | `/api/hades/v1/navbar/get`、`/api/hades/v1/index/detail`、`/api/hades/v2/product/list`、`/api/hades/v2/product/group/list` |
| 课程章节与单讲 | 课程详情与章节树、已购文章列表（含免费试读回退） | `/pc/bauhinia/pc/class/info`、`/api/pc/bauhinia/pc/class/purchase/article_list`、`/pc/bauhinia/pc/class/free_article_list` |
| 结构化文稿与留言 | 文章 Token、结构化 AST 正文（`appid=1632426125495894021`）、热门留言 | `/pc/bauhinia/pc/article/info`、`/pc/ddarticle/v1/article/get/v2`、`/pc/ledgers/notes/article_comment_list` |
| 听书与音视频流 | 课程音频详情、每天听本书单本与名家讲书合集、火山 VOD 视频 | `/pc/bauhinia/v1/audio/mutiget_by_alias`、`pc/odob/pc/audio/detail/alias`、`pc/sunflower/v1/depot/outside/detail`、`/media_gate/gate/api/v1/volc` |
| 电子书与云笔记 | 电子书详情、阅读 Token、目录、AES 加密 SVG 分页、云端书摘笔记 | `/pc/ebook2/v1/pc/detail`、`/api/pc/ebook2/v1/pc/read/token`、`/ebk_web/v1/get_book_info`、`/ebk_web_go/v2/get_pages`、`/api/pc/ledgers/ebook/list` |
| 学习记录与同步 | 最近学习流水、学习时长上报 | `/api/pc/blade/v2/recent`、`/prime/v1/producer/time/report` |

#### [NEW] client.go (`internal/dedao/client.go`)
- 封装 `resty.Client`，支持动态热更新当前激活用户的 `CookieOptions` 与 `Xi-Csrf-Token`。
- 统一识别 `401`（登录过期）、`403/429`（限流）与 `496`（需网页端滑块验证），向前端返回结构化错误码以便友好提示。
- **结构化 AST 保留**：不同于 `dedao-gui` 直接把 `detail.Content` 压平为纯 Markdown 字符串导致丢失块级定位，我们同时输出 **结构化 AST 块数组 `[]ArticleBlock`**（保留每个 `block_id`、`header`、`paragraph`、`blockquote`、`list`、`elite` 划重点、`image`、`audio`）与导出用 Markdown，从而让前端支持**精准到段落和字符偏移量的 4 色划线与批注锚定**。

#### [NEW] session_import.go (`internal/config/session_import.go`)
- 检测本机是否存在 `example/dedao-dl/config.json` 或 `~/.config/dedao/` 会话；若存在，在登录页提供**「一键导入本机已登录账号」**按钮（仅后台内存读取并写入本软件 `0600` 凭据库，前端只展示昵称与头像，严禁任何接口或日志回显 Cookie 原文）。

---

### 组件二：本地 SQLite 知识库与代理引擎（`internal/db` & `internal/server`）

参考 Sip 的本地优先（Local-First）数据设计，弃用 BadgerDB + GORM 双库方案，统一为单文件 **SQLite（WAL 模式 + FTS5 `trigram` 中文全文索引）**：

#### [NEW] schema.sql (`internal/db/schema.sql`)
```sql
-- 已购课程 / 听书 / 电子书本地索引与自定义分组
CREATE TABLE IF NOT EXISTS products (
    enid TEXT PRIMARY KEY,
    category TEXT NOT NULL,          -- 'bauhinia' | 'odob' | 'ebook'
    class_id INTEGER DEFAULT 0,
    product_type INTEGER DEFAULT 0,
    title TEXT NOT NULL,
    author TEXT DEFAULT '',
    intro TEXT DEFAULT '',
    cover_url TEXT DEFAULT '',
    total_count INTEGER DEFAULT 0,
    publish_count INTEGER DEFAULT 0,
    progress INTEGER DEFAULT 0,
    is_finished INTEGER DEFAULT 0,
    custom_group TEXT DEFAULT '',    -- 用户自定义学习分组
    is_pinned INTEGER DEFAULT 0,
    last_studied_at INTEGER DEFAULT 0,
    raw_json TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

-- 单讲文稿缓存（点开即落盘，断网秒开）
CREATE TABLE IF NOT EXISTS articles (
    enid TEXT PRIMARY KEY,
    product_enid TEXT NOT NULL,
    chapter_id TEXT DEFAULT '',
    order_num INTEGER DEFAULT 0,
    title TEXT NOT NULL,
    summary TEXT DEFAULT '',
    publish_time INTEGER DEFAULT 0,
    is_read INTEGER DEFAULT 0,
    audio_alias_id TEXT DEFAULT '',
    audio_url TEXT DEFAULT '',
    audio_duration INTEGER DEFAULT 0,
    local_audio_path TEXT DEFAULT '',
    listen_position REAL DEFAULT 0,  -- 本地精确到秒的播放断点
    blocks_json TEXT DEFAULT '',     -- 结构化 AST 块（含 elite 划重点）
    plain_text TEXT DEFAULT '',      -- 供 FTS5 检索的纯文本
    transcript_json TEXT DEFAULT '', -- 视频 VTT 或按需 ASR 生成的逐句时间戳
    updated_at INTEGER NOT NULL
);

-- 划线、批注与金句表
CREATE TABLE IF NOT EXISTS highlights (
    id TEXT PRIMARY KEY,
    product_enid TEXT NOT NULL,
    product_title TEXT NOT NULL,
    article_enid TEXT NOT NULL,
    article_title TEXT NOT NULL,
    author TEXT DEFAULT '',
    block_index INTEGER NOT NULL,
    start_offset INTEGER NOT NULL,
    end_offset INTEGER NOT NULL,
    selected_text TEXT NOT NULL,
    note_text TEXT DEFAULT '',
    audio_timestamp REAL DEFAULT -1, -- 可选绑定的原声秒数锚点
    color TEXT NOT NULL DEFAULT 'amber', -- 'amber' | 'celadon' | 'indigo' | 'crimson'
    is_quote INTEGER DEFAULT 1,      -- 收录进金句库
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

-- 学习心跳统计表（每 15 秒活跃阅读/收听记一次脉冲）
CREATE TABLE IF NOT EXISTS study_pulses (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_enid TEXT NOT NULL,
    article_enid TEXT NOT NULL,
    modality TEXT NOT NULL,          -- 'read' | 'listen' | 'ebook'
    seconds INTEGER NOT NULL,
    day_date TEXT NOT NULL,          -- 'YYYY-MM-DD'
    hour_of_day INTEGER NOT NULL,    -- 0..23
    created_at INTEGER NOT NULL
);

-- FTS5 trigram 中文全文检索虚拟表（覆盖课程标题、文稿全文、划线与笔记）
CREATE VIRTUAL TABLE IF NOT EXISTS search_index USING fts5(
    doc_type,                        -- 'product' | 'article' | 'highlight'
    doc_id,
    product_enid,
    title,
    body,
    tokenize = 'trigram'
);
```

#### [NEW] proxy.go (`internal/server/proxy.go`)
- `GET /api/proxy/image?url=...`：自动补齐 `Referer: https://www.dedao.cn/` 与 `User-Agent` 解决得到图床防盗链，并在本地 `cache/images/` 做 SHA-256 文件缓存。
- `GET /api/proxy/media?url=...` 与 `GET /api/media/local/:articleEnid`：优先返回本地已离线缓存的音频文件（支持 `HTTP 206 Range` 拖动进度条），未缓存时透明代理重写 M3U8 分片地址，避免浏览器跨域拦截；同时支持后台一键将单讲或整门课 M3U8 合并转存为本地 `.mp3`（调用本机 `/opt/homebrew/bin/ffmpeg`）。

---

### 组件三：Sip 风格三栏纸感工作台与五套主题（`frontend/src`）

严格复刻 [Sip DESIGN.md](file:///Users/gundy/ai/dedao-learn/example/sip/DESIGN.md) 与 [tokens.ts](file:///Users/gundy/ai/dedao-learn/example/sip/src/utils/tokens.ts) 的视觉与交互规范：

#### [NEW] tokens.ts (`frontend/src/theme/tokens.ts`)
- 完整移植 Sip 五套四字配色主题及三阶表面语义变量（`--sip-paper` 正文页、`--sip-list` 中栏列表、`--sip-card` 侧栏/卡片，零杂色徽章）：
  1. **霜银琥珀（默认 `frost-amber`）**：冷锌银灰 `#FFFFFF / #F6F7F9 / #EFF1F5` × 细品琥珀橙 `#B44508`（深色 `#0F1115` × `#F59E56`）
  2. **素纸纯墨（`pure-ink`）**：瑞士纯黑白灰，零彩色干扰，把色彩留给课程封面与划线
  3. **云石深靛（`cloud-indigo`）**：冷银石墨 × 深海出版靛蓝 `#1A50B8`
  4. **骨瓷朱印（`bone-seal`）**：温润骨瓷暖白 `#FAF9F5` × 官窑朱砂正红 `#9F1239`
  5. **雨霁天青（`celadon-rain`）**：极淡矿物青瓷 × 墨玉松青 `#175E56`，适合长文久读
- 支持浅色 / 深色 / 跟随系统切换，以及 `Aa` 浮层独立调节字体（思源宋体 / 霞鹜文楷 / 苹方黑体）、字号、行高与版心宽度。

#### [NEW] SipShell.tsx (`frontend/src/components/layout/SipShell.tsx`)
- **左栏（220px，可折叠为 80px 图标栏避让红绿灯）**：
  - 「学习区」：继续学习（最近在学课程一键续听续读）、随机漫步、知识本（金句笔记 / 学习统计）
  - 「已购书房」：全部已购课程（支持按自定义分组折叠展开、连载中/已完结筛选）、每天听本书、电子书架
  - 「底栏」：`⌘K` 搜索入口、主题色盘快切、离线任务指示、设置（`⌘,`）
- **中栏（300px，`Splitter` 可拖拽宽窄，双击还原）**：
  - 浏览课程时展示课程列表（含主讲人、更新讲数、学习进度条）；点击进入某门课后切换为该课的**章节折叠树 + 单讲流**（标明时长、已读状态、是否含个人划线/离线缓存，支持快速搜索本课单讲、正倒序切换）。
- **右栏（自适应主阅读舞台 + 可开关右侧 340px 伴读栏）**：
  - 顶栏高度统一 `48px`：课程面包屑、随机漫步返回键（若从漫步跳入）、`Aa` 排版按钮、离线缓存本讲按钮、伴读栏开关。

---

### 组件四：沉浸精读器、伴听播放器、轻纸浮条与金句海报

#### [NEW] LessonReader.tsx & SelectionToolbar.tsx (`frontend/src/components/reader/`)
- **结构化精读排版**：针对得到文稿 AST 定制出版级中文样式——课程「划重点（`elite`）」渲染为温润纸卡块，引用块采用无粗左竖线的完整细包边纸卡，图片支持点击 `MediaLightbox` 全屏灯箱缩放。
- **轻纸选文浮条**：鼠标划选任意文字后，在选区正上方弹出无遮挡浮条：
  - **4 色划线**（琥珀 / 天青 / 深靛 / 朱印，点击已划线段落可改色、追加想法或删除）
  - **写笔记**（行内展开轻量批注框，若当前正在播放本讲音频，自动附带当前音频秒数锚点如 `06:18`）
  - **收金句 & 做海报**（品牌琥珀橙高亮按钮）
  - **问 AI 伴读**（自动打开右侧伴读栏并引用所选原文发起提问）
  - **带出处复制**（格式：`"选文内容" ——《课程名 · 单讲标题》主讲人`）

#### [NEW] CompanionPlayer.tsx (`frontend/src/components/player/CompanionPlayer.tsx`)
- 内嵌在阅读区顶部的固定高度零抖动伴听卡片（切讲时底部持久悬浮不断播）：
  - 基于 `hls.js` + HTML5 Media 支持得到 `.m3u8` / `.mp3` 与火山引擎视频课播放。
  - 支持 `0.75x ~ 2.5x` 倍速、±15s 微调、待播队列、睡眠定时、每 5 秒本地持久化精确播放秒数，切回该讲自动断点续播。
  - **时间戳跳转与逐句跟随**：点击笔记中的时间锚点或视频 VTT / 按需 ASR 字幕行，立即跳转对应原声秒数。

#### [NEW] PosterModal.tsx (`frontend/src/components/poster/PosterModal.tsx`)
- 复刻 Sip 金句海报体验：提供**山水竖笺、朱砂漆红、文艺票根、墨绿书房、霜银极简、骨瓷印章**等 12 款精选高清模板，支持 `3:4` / `1:1` / `9:16` 画幅切换、字体切换、是否展示课程出处印章，基于高清 2x/3x Canvas 离线直出 PNG，支持**一键复制图片到剪贴板**或保存到本地。

---

### 组件五：右侧伴读栏、随机漫步、知识本与 `⌘K` 全局搜索

#### [NEW] CompanionInspector.tsx (`frontend/src/components/companion/CompanionInspector.tsx`)
- 三标签页设计：
  1. **导读·重点**：置顶展示本讲官方 `elite` 划重点与章节大纲；点击「生成 AI 导读」流式提炼本讲核心论点、行动建议与知识卡片（缓存在本地 SQLite）。
  2. **AI 伴读**：支持自由配置 OpenAI 兼容接口（DeepSeek / OpenRouter / 本地 Ollama）或调用本机已登录的 CLI Agent；上下文自动注入当前课程讲次正文与用户选中句，回答流式渲染 Markdown。未配置 AI 时不阻断任何基础学习功能。
  3. **笔记·留言**：上半部汇总本讲所有个人划线与笔记（点击滚动定位正文或跳播音频），下半部拉取得到本讲热门留言与讲师回复（支持一键将优质留言也收进金句）。

#### [NEW] WalkView.tsx, KnowledgeHub.tsx & CommandModal.tsx (`frontend/src/components/hub/`)
- **随机漫步（`WalkView`）**：复刻 Sip「一页一遇」，支持筛选「全部 / 我的划线 / 我的笔记 / 课程划重点」，按空格键换一条，点击「回到原讲」直接打开该讲并定位到对应段落。
- **知识本（`KnowledgeHub`）**：
  - **金句与笔记管理**：按课程/颜色检索全部划线，支持**一键导出单门课或全部课程笔记为 Obsidian Markdown 文件**（含 YAML Frontmatter、划线原文、个人想法与时间码）。
  - **学习统计**：融合本地 `study_pulses` 与得到云端最近学习数据，绘制 **52 周学习热力图**、**24 小时学习生物钟**、完课进度与累计等效学时。
- **`⌘K` 全局搜索（`CommandModal`）**：空输入时作为快捷命令面板（切主题、去随机漫步、同步已购课程）；输入关键词时调用 SQLite FTS5 `trigram` 索引，毫秒级搜出匹配的课程、已学文稿段落与个人划线笔记。

---

### 分阶段实施与 Git 提交计划

遵循独立项目分阶段小步提交规范：
1. **阶段 1（底座与接口）**：初始化 Go + Wails v2 + React 工程骨架，完成 SQLite WAL/FTS5 存储层、得到认证与课程/听书/电子书接口层、防盗链与媒体代理服务，补齐后端单元测试 → `git commit`
2. **阶段 2（Sip 视觉系统与三栏阅读器）**：落地 5 套四字主题、`SipShell` 三栏布局、扫码/本机会话导入登录、已购课程与听书目录流、结构化 AST 文稿阅读器、`Aa` 排版与伴听播放器 → `git commit`
3. **阶段 3（划线金句、海报与电子书）**：实现轻纸选文浮条（4 色划线 + 时间锚点笔记）、12 款金句海报 Canvas 工坊、电子书架与在线 SVG 限流阅读器 → `git commit`
4. **阶段 4（知识内化闭环与验收）**：实现随机漫步、右侧伴读栏（重点 + AI 问答 + 热门留言）、知识本（Markdown 导出 + 52 周热力图）、`⌘K` 全文检索，通过 Go 测试 + Playwright 全流程实测 + `wails build` 打包 `.app` → `git commit`

---

## Verification Plan

### Automated Tests

1. **Go 后端单元与集成测试**（使用临时 `DEDAO_LEARN_DATA_DIR` 隔离数据库，绝不触碰真实配置）：
   ```bash
   DEDAO_LEARN_DATA_DIR="$(mktemp -d)" go test -v -race ./internal/...
   ```
   - 覆盖 AST 结构化解析、SQLite 划线增删改查、FTS5 `trigram` 中文全文搜索命中、电子书 AES 解密与令牌桶限流间隔校验、Markdown 笔记导出格式校验。
2. **前端类型检查与生产构建验证**：
   ```bash
   cd frontend && npm run typecheck && npm run build
   ```
3. **Playwright 真实浏览器端到端验证**：
   启动本地服务 `go run ./cmd/server`，通过 Playwright 自动化走通并截图核验：
   - 五套四字主题与浅色/深色即时切换、三栏 `Splitter` 拖拽与侧栏折叠
   - 课程列表 → 章节展开 → 单讲文稿渲染 → `Aa` 字号/字体调整 → 音频播放器加载与进度保存
   - 正文划词 → 弹出轻纸浮条 → 4 色划线与写笔记 → 生成金句海报 PNG → 随机漫步按空格切换并跳回原讲 → `⌘K` 搜索中文关键词命中划线与文稿
4. **macOS 原生桌面包构建验证**：
   ```bash
   wails build -platform darwin/arm64
   ```
   确认成功产出可运行的 macOS 原生 `.app` 应用包。

### Manual Verification

1. 启动构建好的桌面应用（或本地开发窗口），使用**「一键导入本机 dedao-dl 登录态」**或**微信/得到 App 扫码**登录你的真实账号。
2. 检查「已购课程」与「每天听本书」列表是否正确加载你的已购内容，点开任意一讲体验纸感排版、音频伴听、划一句金句生成海报，并在「随机漫步」中按空格回顾。

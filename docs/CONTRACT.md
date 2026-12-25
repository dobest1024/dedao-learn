# 细品得到（DedaoSip）· 团队开发契约

> 所有 worker 开工前必读。完整产品方案见 `docs/PLAN.md`（必读其中 Sip 视觉规范与功能清单）。
> 参考代码（只读，勿修改）：`example/sip`（Sip 交互与视觉）、`example/dedao-gui/backend/services`、`example/dedao-dl/services`、`example/dedao-dl/web/api`（得到接口）。

## 0. 红线（最高优先级）

- **严禁输出明文凭据**：任何 Cookie / GAT / ISID / token / csrf / API Key 的值，不得出现在日志、终端输出、测试快照、board 帖子、git 提交中。调试只打印键名或 `len=N`。
- 测试数据隔离：所有自动化单测与端到端实测必须使用临时数据目录：`DEDAO_LEARN_DATA_DIR="$(mktemp -d)"`，绝不污染用户 `~/.dedao-learn/`，且软件自身不读取外部 `dedao-dl` 配置。
- **对得到账号零写操作，唯一例外是「单讲评论区」**：用户已授权在本软件内对自己已购课程的单讲评论区进行发表 / 删除自己的留言 / 举报 / 点赞 / 关注（接口清单见 §4「单讲评论区」）。发表、删除、举报须用户在界面点击确认对话框后才发送；点赞、关注为轻操作，但同一对象 1 秒内只发 1 次并失败回滚；发表同一用户 10 秒内只允许 1 条。其余写接口（加书架、移出书架、学习时长 / 进度上报、电子书笔记等）仍然禁止。自动化测试一律用 `httptest` 假上游，严禁对真实账号执行任何写操作。
- 电子书 `get_pages` 必须走全局令牌桶（≤0.2 req/s，参考 `example/dedao-gui/backend/services/ebook.go`），测试时最多请求 1~2 批。其他接口测试也要克制（串行、少量）。
- 不要 `kill` 不属于自己的进程；起本地服务用自己的端口（见 §6）。

## 1. 技术栈与目录所有权

Go 1.27 · module `dedao-learn` · Wails v3.0.0 · SQLite 用 `modernc.org/sqlite`（纯 Go，FTS5 trigram）· HTTP 用标准库 `net/http`（Go 1.22 路由模式）· 得到 HTTP 客户端用 `resty/v2`。
前端：React 19 + TypeScript + Vite + `zustand` + `hls.js`，纯 CSS 变量（不用 Tailwind / UI 框架）。图标用 `lucide-react`。

| 路径 | 所有者 |
| --- | --- |
| `internal/dedao/**`、`internal/config/**` | **dedao** |
| `internal/db/**`、`internal/server/**`、`internal/ai/**`、`internal/cache/**`、`cmd/server/**`、`main.go`、`app.go`、`reading.go`、`Makefile`、`build/darwin/Info.plist`、`frontend/embed.go`、`go.mod/go.sum` | **core** |
| `frontend/**`（除 embed.go）中的：`package.json`、`vite.config.ts`、`index.html`、`src/main.tsx`、`src/App.tsx`、`src/api/**`、`src/stores/**`、`src/theme/**`、`src/styles/**`、`src/components/layout/**`、`src/components/auth/**`、`src/components/library/**`、`src/components/hub/**`（漫步/知识本/统计/搜索）、`src/components/settings/**`、`src/components/common/**` | **shell** |
| `src/components/reader/**`、`src/components/player/**`、`src/components/companion/**`、`src/components/poster/**`、`src/components/ebook/**` | **reader** |

需要改别人的文件时：在 board 上 @所有者 提需求，不要自己改。`go.mod` 由 core 统一维护（dedao 需要新依赖时 @core）。

## 2. 数据目录

`DEDAO_LEARN_DATA_DIR` 环境变量，默认 `~/.dedao-learn/`（目录 0700）。
- `session.json`（0600）：账号列表与 cookie
- `learn.db`：SQLite（WAL）
- `cache/images/`、`cache/audio/`、`posters/`、`exports/`

## 3. Go 包接口（dedao 实现，core 调用）

```go
package config
func DataDir() string                     // 读 env，自动 MkdirAll 0700
type Account struct { UIDHazy, Name, Avatar string; Cookies dedao.CookieOptions } // json 序列化
type SessionStore struct{...}
func OpenSession(dir string) (*SessionStore, error)
func (s *SessionStore) Active() *Account          // 可能为 nil
func (s *SessionStore) Accounts() []Account
func (s *SessionStore) Upsert(a Account, makeActive bool) error   // 写 0600
func (s *SessionStore) Switch(uidHazy string) error
func (s *SessionStore) Logout(uidHazy string) error

package dedao
type CookieOptions struct { GAT, ISID, Iget, Token, CsrfToken, GuardDeviceID, SID, AcwTc, AliyungfTc, CookieStr string } // json tag 同 dedao-gui
type Client struct{...}
func New(c CookieOptions) *Client
// 错误：*APIError{Kind: "unauthorized"|"rate_limited"|"captcha"|"forbidden"|"business"|"network", Code int, Msg string}
// 登录
func NewLoginFlow() (*QRSession, error)          // 内部取 csrf + access token + 二维码；QRSession{Token, QRCodeString, QRImage(string, 可直接做 <img src> 的 data URI 或 URL), ExpiresAt}
func (q *QRSession) Check() (status int, cookie string, err error) // 0 等待 1 成功 2 过期
func ParseCookieString(s string) CookieOptions
func (c *Client) User() (*User, error)          // User{UIDHazy, Nickname, Avatar, TodayStudyTime, StudySerialDays}
// 已购
func (c *Client) Categories() ([]Category, error)                          // Category{Name, Category, Count}
func (c *Client) ProductsAll(category string) ([]Product, error)           // 展开分组（is_group → group/list），Product 带 GroupTitle；category: "bauhinia"|"odob"|"ebook"
// 官方全库与全站搜索（支持匿名与已登录双态）
func (c *Client) CatalogFilter(param CatalogQuery) (*CatalogFilterResult, error) // POST /pc/label/v2/algo/pc/filter/list
func (c *Client) CatalogProducts(param CatalogQuery) (*CatalogPage, error)       // POST /pc/label/v2/algo/pc/product/list
func (c *Client) SearchHot() ([]string, error)                                   // POST /api/search/pc/hot
func (c *Client) SearchSuggest(query string, searchType int) ([]CatalogItem, error) // POST /api/search/pc/suggest
func (c *Client) OdobAudioDetail(id string) (*OdobDetail, error)                 // 兼容 topic_encode_id 与 alias_id
// 课程
func (c *Client) CourseInfo(enid string) (*CourseInfo, error)               // 含 ClassInfo、ChapterList
func (c *Client) ArticlesAll(enid string, count int) ([]ArticleIntro, error) // 分页拉全（max_id 游标）
func (c *Client) OutsideDetail(enid string) (*OutsideDetail, error)         // 名家讲书合集
// 单讲
func (c *Client) Lesson(aType int, enid string) (*LessonContent, error)   // aType 1=课程文章(enid)，2=听书(兼容 audio_alias_id 与商品 topic_encode_id 双向解析)
//   LessonContent{Info *ArticleInfo; Blocks []Block; Markdown string; PlainText string; Audio *Audio; Video *VideoSource; HasFullManuscript, IsSummaryFallback bool; ResolvedAliasID, Cover string}
//   Block{Type: "header"|"paragraph"|"blockquote"|"list"|"elite"|"image"|"audio"|"hr"|"label"; Level int; Text string;
//         Runs []Run{Text string; Bold, Highlight bool; Link string}; Items [][]Run; URL, Legend string; Width, Height int}
//   Text 为该块纯文本（划线偏移基于 Text 的 rune 下标，前端按 Runs 拼接后必须与 Text 完全一致）
func (c *Client) AudioByAlias(ids ...string) ([]Audio, error)               // Audio{AliasID, Title, MP3PlayURL(通常为 m3u8), Duration, Icon}
func (c *Client) ArticleComments(enid string, page, limit int) (*CommentPage, error) // Comment{ID, Author, Avatar, Content, Likes, Reply, ReplyAuthor, CreateTime}
// 视频（尽力而为）：优先 ArticleIntro.Video[0].Bitrate720/480 + VttCaption，失败再走 Volc GetPlayInfo
//   VideoSource{URL string; Caption string(vtt url 可空); Cover string; Duration int}
// 电子书（必须限流）
func (c *Client) EbookDetail(enid string) (*EbookDetail, error)
func (c *Client) EbookComments(enid string, page, limit int) (*EbookCommentPage, error) // POST /pc/ebook2/v1/comment/list
func (c *Client) EbookChapters(enid string) ([]EbookChapter, error)        // {ChapterID, Title, Index}
func (c *Client) EbookPages(enid, chapterID string, index int, layout PageLayout) (*EbookChunk, error) // 已 AES 解密：Pages []EbookPage{SVG string; Width, Height float64}; IsEnd bool
func (c *Client) EbookNotes(enid string) ([]EbookNote, error)
// 最近学习
func (c *Client) Recent(uidHazy string, maxID int64, size int) (*RecentPage, error)
```

## 4. HTTP API（core 实现，前端调用）

统一 JSON 包：成功 `{"ok":true,"data":...}`，失败 `{"ok":false,"error":{"code":"unauthorized|forbidden|rate_limited|captcha|not_found|bad_request|upstream|internal","message":"中文提示"}}`。
所有字段 camelCase。时间戳为 Unix 秒。安全：只监听 127.0.0.1；校验 Host 为 127.0.0.1/localhost；带 Origin 的请求只允许同源与 Wails 宿主（`wails://localhost`、`http://wails.localhost`、`https://wails.localhost` 及兼容 `wails://wails`）。

**应用与认证**
- `GET /api/app/info` → `{version, dataDir, loggedIn, ffmpeg:bool, aiConfigured:bool}`
- `GET /api/auth/me` → `{loggedIn, user?: {uidHazy, nickname, avatar, todayStudyTime, studySerialDays}}`
- `GET /api/auth/accounts` → `[{uidHazy, name, avatar, active}]`
- `POST /api/auth/qrcode` → `{sessionId, qrImage, expiresAt}`；`GET /api/auth/qrcode/{id}` → `{status: "waiting"|"success"|"expired", user?}`
- `POST /api/auth/cookie` `{cookie}` → me
- `POST /api/auth/switch` `{uidHazy}` → me；`POST /api/auth/logout` → me

**书房（默认 SQLite 本地 0ms 缓存命中，`?refresh=1` 显式刷新并覆盖落盘）**
- `GET /api/library/counts?refresh=0|1` → `[{category, name, count}]`（按当前激活账号缓存于 `entity_cache("library_counts", uid)`；`library?refresh=1` 同步成功后联动更新）
- `GET /api/library?category=bauhinia|odob|ebook&refresh=0|1` → `[Product]`（先读本地缓存，空或 `refresh=1` 时远程同步；不在远程已购列表的旧项仅改 `in_library=0`，绝不误删已缓存目录或元数据）
  `Product = {enid, category, title, author, intro, cover, progress(0-100), totalCount, publishCount, isFinished, remoteGroup, customGroup, pinned, lastStudiedAt, kind: "course"|"odob"|"odobGroup"|"ebook", aliasId?}`
- `PATCH /api/products/{enid}` `{customGroup?, pinned?}` → Product
- `GET /api/recent?refresh=0|1` → 最近学习（本地 `RecentProducts(30)` + `entity_cache("recent", uid)` 合并，远程条目顺手 `UpsertCatalogProduct` 保存标题与封面）`[{enid, category, kind?, aliasId?, title, cover, lastStudiedAt, lastLesson?: {enid, title}, progress}]`

**官方全库与全站搜索（免登录可用，默认 SQLite `entity_cache` 0ms 命中，`?refresh=1` 强制刷新）**
- `GET /api/catalog/filter?productType=0&navigationId=&labelId=&classfcName=全部分类&navType=0&sort=HOT&refresh=0|1` → `{total, productTypes:[{name,value}], navigations:[{name,value,subOptions?:[{name,value}]}], sorts:[{name,value}]}`（`productType` 传 `"0"` 全部 / `"66"` 课程 / `"13"` 听书+讲书合集 / `"2"` 电子书）
- `GET /api/catalog/products?productType=0&navigationId=&labelId=&classfcName=全部分类&navType=0&sort=HOT&page=0&pageSize=18&requestId=&refresh=0|1` → `{list:[CatalogItem], total, hasMore:bool, requestId}`（拉取结果顺手批量 `UpsertCatalogProduct` 写 `in_library=0`；从缓存返回时动态叠加 `LibraryEnidSet()` 刷新 `inShelf`）
  `CatalogItem = {enid, kind:"course"|"odob"|"odobGroup"|"ebook", itemType, productType, title, intro, author, cover, cornerImg, episodeCount, priceDesc, duration, score, userScoreCount, learnCount, isBuy:bool, isVip:bool, hasPlayAuth:bool, inShelf:bool, aliasId, ddUrl}`
- `GET /api/catalog/search?q=<keyword>&refresh=0|1` → `{hot:[string], list:[CatalogItem]}`（`q` 为空返回热搜词与空列表；有词返回剥离 `<hl>` 并补全封面的官方课程/听书/电子书条目，同步落盘 `products` 元数据并动态叠加 `inShelf`）

**课程、听书文稿与单讲（支持免登录试读/试听、SQLite 持久化与全课后台静默预缓存）**
- `GET /api/course/{enid}?refresh=0|1&kind=course|odob|odobGroup` → `{product: Product, intro, lecturer:{name,title,avatar}, chapters:[{id, title, lessons:[Lesson]}]}`（无章节时一个 id="" 的章节；`kind` 可选，未传时自动探测课程 / 讲书合集 / 单本听书；浏览未购条目写入 `in_library=0` 不污染已购书房）
  `Lesson = {enid, kind:"course"|"odob", title, summary, orderNum, duration, publishTime, isRead, isFreeTry, hasVideo, highlightCount, audioCached, contentCached, listenPosition}`（当完整文稿已持久化于 SQLite 且非听书导读摘要降级时 `contentCached:true`）
  听书单本：chapters 只有一个 lesson（enid = audio alias id，kind=odob）；名家讲书合集：每个 item 一个 lesson。
- `POST /api/course/{enid}/prefetch` → `CoursePrefetchStatus`（全局单实例后台静默缓存，按 `1.8s`/讲温和串行调 `fetchAndSaveLesson` 落盘 SQLite 并建 FTS5 索引，优先礼让前台活跃请求；单讲 `forbidden` 自动跳过，连续 2 讲 `forbidden` 或遇 `401/429/496` 立即熔断 `status:"paused"`）
- `GET /api/course/{enid}/prefetch` → `CoursePrefetchStatus = {enid, status:"idle"|"running"|"done"|"paused", cachedLessons, totalLessons, doneLessonEnids:string[], error?}`（无活跃任务时亦由 SQLite `articles` 实时计算缓存讲数）
- `DELETE /api/course/{enid}/prefetch` → `{stopped:bool}`
- `GET /api/lesson/{kind}/{enid}?refresh=0|1` → `{lesson: Lesson, productEnid, productTitle, author, blocks:[Block], audio?:{src, duration, title}, video?:{src, caption?, cover}, prevEnid?, nextEnid?, hasFullManuscript?:bool, isSummaryFallback?:bool}`（`kind="odob"` 同时兼容传入商品 `topic_encode_id` 与音频 `alias_id` 双向 0ms 命中同一篇听书文稿；匿名/历史摘要兜底缓存在已登录状态下自动自愈升级为完整听书逐字文稿 AST；未购锁定的付费课程讲次返回 403 `code:"forbidden"` 友好中文提示 `"该讲为付费内容，登录已购或开通会员后可学习"`）
  `audio.src` / `video.src` 一律是本地代理地址（见媒体）。Block JSON 字段：`{type, level, text, runs:[{text,bold,highlight,link}], items:[[Run]], url, legend, width, height}`，图片 url 已改写为 `/api/img?u=...`。
**单讲评论区（与得到网页版对齐）**

`Comment = {id(note_id_hazy), author, avatar(/api/img 代理), authorUid(uid_hazy), authorTag(认证说明 Vinfo), isV, follow(0 未关注|1 已关注|2 粉丝|3 互关), content, images:[{url(/api/img 代理), width, height}], likes, isLiked, replyCount, reply, replyAuthor, replyTime, createTime, isElite, isMine, isPrivate, topic?:{id, name}}`

- `GET /api/lesson/{kind}/{enid}/comments?tab=elite|all&sort=like|create&onlyReplied=0|1&page=1&refresh=0|1` → `{list:[Comment], total, hasMore, tab, canPost, postHint}`
  - `tab=elite`（默认，精选）→ 上游 `is_new:false`；`tab=all`（全部）→ `is_new:true`。`sort=like`（默认，网页「综合排序」）/ `create`（「最新发布」）；`onlyReplied=1` 对应「只看作者回复」。
  - `total` 为上游总留言数（两个标签相同）；精选标签在单页取完时 `total` 改为精选条数。`isElite` = 上游 `state==6`，`isPrivate` = `state==3`。
  - 列表走 SQLite `entity_cache("lesson_comments", "v2:kind:enid:tab:sort:r{0|1}:p{page}:uid:{uid}")` 0ms 返回；`canPost/postHint` 每次实时计算不入缓存（未登录 → `"登录后可发表评论"`；课程未购 → `"仅已购课程可发表评论"`；听书未购且非会员 → `"仅已购或听书会员可发表评论"`）。听书（`kind=odob`）上游使用 `source_type:13` 与 `detail_enid=topic_encode_id`。
- `GET /api/lesson/{kind}/{enid}/comments/mine` → `{list:[Comment]}`（我在本讲的留言，含私密；未登录返回空列表）
- `POST /api/lesson/{kind}/{enid}/comments` `{content, public?:bool(默认 true), topicId?}` → `Comment`（**写**；支持 `kind=course|odob`，需登录 401、课程已购或听书已购/听书会员 403 `forbidden`、`content` 去首尾空白后 1–5000 字 400、同一账号 10 秒 1 条 429；成功后清除该讲全部 `v2:` `lesson_comments` 缓存）
- `GET /api/comments/{noteId}/replies?cursor=&count=20` → `{list:[{id, author, avatar, authorUid, replyTo?, content, createTime, replies:[同结构], replyCount}], total, hasMore, cursor}`（楼中楼，只读）
- `POST /api/comments/{noteId}/like` `{like:bool}` → `{liked}`（**写**，同一留言 1 秒 1 次，否则 429）
- `DELETE /api/comments/{noteId}` → `{deleted:true}`（**写**，仅自己的留言，前端须确认；成功后清除本讲缓存需前端带 `?kind=&enid=`）
- `GET /api/comments/report-reasons` → `[{type, info, isOther}]`
- `POST /api/comments/{noteId}/report` `{info, authorUid}` → `{}`（**写**，前端须确认）
- `POST /api/users/{uid}/follow` `{follow:bool}` → `{follow:bool}`（**写**，同一用户 1 秒 1 次）
- `GET /api/comments/topics?q=` → `[{id, name, intro, notesCount}]`（空 `q` 返回最近使用 + 推荐话题；有 `q` 走话题搜索）

上游接口清单（来源：得到网页版 `igetWeb` 前端 `chunk-vendors` API 定义 + 单讲页 chunk，2026-12 只读整理；`/pc/...` 与 `/api/pc/...` 均相对 `https://www.dedao.cn`，写接口需请求头 `Xi-Csrf-Token`=会话 `csrfToken`）：

| 用途 | 方法 路径 | 关键参数 |
| --- | --- | --- |
| 列表（全部/精选/筛选） | POST `/pc/ledgers/notes/article_comment_list` | `detail_enid, is_new(true 全部/false 精选), sort_by(like/create), only_replied, page, page_count, note_type:2, source_type(65 课程/13 听书)` |
| 我的留言 | POST `/pc/ledgers/notes/article_user_comment_list` | `detail_enid, note_type:2, source_type(65 课程/13 听书)` |
| 发表 | POST `/api/pc/ledgers/discuss/create` | `detail_enid, note, note_type:2, source_type(65 课程/13 听书), state(5 公开/3 私密), notes_topic_id_hazy` |
| 删除 | POST `/api/pc/ledgers/notes/destory` | `note_id_hazy` |
| 点赞/取消 | POST `/pc/ledgers/notes/note_like_unlike` | `is_like(1/0), note_id_hazy` |
| 楼中楼 | POST `/pc/ledgers/comment/list_v2` | `note_id_hazy, count, max_id_and_timestamp` |
| 关注/取关 | POST `/pc/ledgers/friendship/create` / `/destroy` | `target_id_hazy` |
| 举报原因 | POST `/pc/ledgers/report/get` | 无 |
| 举报 | POST `/pc/ledgers/report/create` | `info, source_id_hazy(note_id_hazy), source_type:63(留言)/64(回复), target_id_hazy(作者 uid_hazy)` |
| 最近话题 | POST `/api/pc/ledgers/topic/select` | 无 |
| 话题搜索 | POST `/api/search/v2/pc/searchtopic` | `content, page, size, hl_num, request_id` |
| 发言权限 | POST `/pc/ledgers/notes/is_user_postable` | `topic_id_hazy`（未接入，仅记录） |

留言图片：上游 `extra.images` 为 JSON 字符串数组（`{url,width,height,...}`），后端解析后经 `/api/img` 代理。
- `POST /api/lesson/{kind}/{enid}/progress` `{position, duration, read?:bool}` → `{}`

**媒体代理**
- `GET /api/img?u=<url>`：补 Referer `https://www.dedao.cn/`，磁盘缓存
- `GET /api/media?u=<url>`：m3u8 会把分片/子清单 URI 重写为 `/api/media?u=...`；其他透传并支持 Range
- `GET /api/media/lesson/{kind}/{enid}`：已离线则 `http.ServeContent` 本地 mp3，否则 302 到代理流
- `POST /api/media/lesson/{kind}/{enid}/download` → `{status}`；`GET /api/media/downloads` → `[{enid, title, status:"queued"|"running"|"done"|"error", error?}]`（ffmpeg 转 mp3，无 ffmpeg 返回 bad_request）

**划线与笔记**
- `Highlight = {id, productEnid, productTitle, lessonEnid, lessonKind, lessonTitle, author, blockIndex, startOffset, endOffset, text, note, audioTime(-1 表示无), color:"amber"|"celadon"|"indigo"|"crimson", isQuote, createdAt, updatedAt}`
- `GET /api/highlights?product=&lesson=&color=&q=&limit=&offset=` → `{list, total}`
- `POST /api/highlights` → Highlight；`PATCH /api/highlights/{id}` `{note?, color?, isQuote?}`；`DELETE /api/highlights/{id}`
- `GET /api/export/markdown?product=<enid可空>` → `text/markdown` 附件（Obsidian 友好，含 YAML frontmatter）

**知识内化**
- `GET /api/walk?filter=all|highlight|note|elite` → `{kind:"highlight"|"elite", highlight?: Highlight, elite?: {text, lessonEnid, lessonKind, lessonTitle, productEnid, productTitle, author}}` 或 data=null（无内容）
- `GET /api/search?q=` → `{products:[Product], lessons:[{enid, kind, title, productEnid, productTitle, snippet}], highlights:[Highlight]}`；snippet 用 `<mark>` 标记命中
- `POST /api/study/pulse` `{productEnid, lessonEnid, modality:"read"|"listen"|"ebook", seconds}` → `{}`
- `GET /api/stats` → `{totalSeconds, todaySeconds, streakDays, activeDays, lessonsRead, highlightCount, days:[{date:"YYYY-MM-DD", seconds}](近 364 天), hours:[24 个 seconds], modalities:{read, listen, ebook}, topProducts:[{enid, title, cover, seconds, category:"bauhinia"|"odob"|"ebook", modality?:"read"|"listen"|"ebook"}]}`（若历史孤立 `study_pulses` 在 `products` 表缺少书名或封面，自动只读回填并保守落盘 `in_library=0`，已购保持 `in_library=1`）

**设置、本机 AI Agent、多模型路由与知识卡片**
- `GET /api/settings` → `{theme, colorMode, readerFont, readerFontSize, readerLineHeight, readerWidth, ai:{baseUrl, model, hasKey}}`；`PUT /api/settings` 同结构，`ai.apiKey` 可写（读时永不返回，且与多模型路由表双向同步）
- `GET /api/ai/agents` & `POST /api/ai/agents/scan` → `{concurrency, active, queued, agents:[{id, kind, name, binary, version, loginStatus:"ready"|"needsLogin"|"unknown", models:[{id,name}], defaultModel}]}`（直接 `exec.CommandContext` 启动，隔离空临时目录 `/tmp/dedao-sip-agent`，零工具只读，`agy` 注入 `AGY_CLI_DISABLE_AUTO_UPDATE=1`，钥匙串探测绝不带 `-w`）
- `POST /api/ai/agents/{kind}/models` → `{models:[{id,name}]}`
- `POST /api/ai/pool/reset` → 同 `GET /api/ai/agents`（立即取消运行中与排队中 CLI 任务并释放并发锁）
- `GET /api/ai/providers` → `{defaultProvider, defaultModel, cliConcurrency, scenarios:{chatProvider,chatModel,guideProvider,guideModel,cardsProvider,cardsModel}, providers:[{id,name,protocol,isLocal,freeNoKey,baseUrl,defaultBaseUrl,model,savedModels,hasKey,ready}]}`（内置 15 项预设含 `ollama`、`lmstudio`、`anthropic` 原生 `/v1/messages` 及主流 OpenAI 兼容服务；永不回显 `apiKey`）
- `PUT /api/ai/providers` `{defaultProvider?, defaultModel?, cliConcurrency?, scenarios?, providerUpdate?:{id,baseUrl?,model?,apiKey?,clearKey?,savedModels?}}` → 返回最新 `GET /api/ai/providers`
- `POST /api/ai/providers/{id}/models` `{baseUrl?, apiKey?}` → `{models:string[]}`
- `POST /api/ai/test` `{providerId, model?, baseUrl?, apiKey?}` → `{ok:bool, reply:string, latencyMs:int, model?:string}`
- `POST /api/ai/chat` `{lessonKind?, lessonEnid?, targetKind?:"course"|"odob"|"ebook", chapterId?, title?, contextText?, providerId?, model?, question, selection?, history:[{role, content}]}` → SSE：`data: {"delta":"..."}` …… `data: {"done":true}` / `data: {"error":"..."}`
- `POST /api/ai/guide` `{lessonKind?, lessonEnid?, targetKind?:"course"|"odob"|"ebook", chapterId?, title?, contextText?, providerId?, model?, refresh?}` → SSE 同上（结果缓存，缓存命中一次性返回）
- `GET /api/ai/cards?targetKind=course|odob|ebook&targetId=...` → `{cached:bool, deck:CardDeck|null}`
- `POST /api/ai/cards` `{targetKind, targetId, title, sourceTitle, author?, contextText?, refresh?, providerId?, model?}` → `CardDeck = {targetKey, title, sourceTitle, author, modelLabel, isFallback, updatedAt, slides:[{kind:"cover"|"point"|"summary", kicker, title, subtitle, bullets:string[], quote, timestamp}]}`（落盘 SQLite `ai_cards` 表；未配置可用 AI 时返回 `isFallback:true` 本地结构提炼卡，配置 AI 后自动重生成自愈覆盖）

**对话生图与视觉图解（`/api/ai/image/*`）**
- `GET /api/ai/image/config` → `{provider:"auto"|"seedream"|"custom"|"codex_cli"|"gemini"|"openai"|"siliconflow", model, aspectRatio:"1:1"|"16:9"|"3:4"|"4:3"|"9:16", customBaseUrl, hasCustomKey:bool, hasSeedreamKey:bool, hasKey:bool, providers:[{id, name, defaultModel, hasKey:bool, ready:bool, reason?}]}`（密钥严格只写不读，永不返回明文）
- `PUT /api/ai/image/config` `{provider?, model?, aspectRatio?, customBaseUrl?, customApiKey?, seedreamApiKey?, apiKey?, clearCustomKey?, clearSeedreamKey?, clearKey?}` → 同上
- `POST /api/ai/image/generate` `{prompt, contextText?, title?, targetKey?, provider?, model?, aspectRatio?}` → `{id, url:"/api/ai/media/images/<file>", fileName, mimeType, prompt, revisedPrompt?, provider, model, aspectRatio, isSvgFallback:bool, width, height, targetKey?, title?, createdAt}`（`auto` 按 `custom -> seedream -> gemini -> openai -> siliconflow -> codex_cli` 选择就绪服务商；零密钥时自动降级为经 XSS 清洗的出版级 SVG 概念图解；按 `targetKey` 持久化最近 30 条）
- `GET /api/ai/image/list?targetKey=...` → `{images:[ImageGenResult]}`
- `GET /api/ai/media/images/{name}`：安全静态读取 `<dataDir>/ai-media/images/<name>`（SVG 附 `Content-Security-Policy: sandbox`）

**AI 讲解视频生成（`/api/ai/video/*`，纯客户端 MP4 + 交互式 HTML/SVG 舞台）**
- `GET /api/ai/video/config` & `PUT /api/ai/video/config` → `{modelProvider:"follow_chat"|providerId, model, aspectRatio:"9:16"|"3:4"|"16:9"|"1:1", durationSec:30|45|75, resolution:"720p"|"1080p", fps:24|30, enableTts:bool, showSubtitles:bool, bilingualSubtitles:bool, secondLang:"en"|"ja"|"ko"|"fr", ttsVoice:"system"|voiceName, strategy:"auto"|"contrast"|"diagram"|"magazine"|"timeline"|"dialogue"}`（`auto` 自动记录并规避最近 5 条创意策略重复套路）
- `POST /api/ai/video/generate` `{targetKind, targetId, targetKey?, title, sourceTitle, author?, contextText, prompt?, aspectRatio?, durationSec?, resolution?, fps?, enableTts?, showSubtitles?, bilingualSubtitles?, secondLang?, ttsVoice?, strategy?, modelProvider?, model?}` → `{jobId, status:"queued", job:VideoJob}`
- `GET /api/ai/video/jobs/{id}` → `VideoJob = {id, targetKey, targetKind, targetId, status:"queued"|"scripting"|"voicing"|"rendering"|"encoding"|"done"|"error"|"cancelled", progress:0..100, stageLabel, strategyUsed, archetype?, title, sourceTitle?, aspectRatio, durationSec, resolution, fps, hasAudio:bool, bilingualSubtitles:bool, videoUrl?, posterUrl?, previewHtmlUrl?, scenes:[{id, title, narration, subtitleZh, subtitleSecond, visualBeat?, svg?, accentColor?, estSec, startSec, endSec}], error?, warning?, createdAt, updatedAt}`
- `GET /api/ai/video/list?targetKey=...` → `{videos:[VideoJob]}`
- `DELETE /api/ai/video/jobs/{id}` → `{deleted:true, id, existed:bool}`（取消运行中任务并清理磁盘产物与索引）
- `GET /api/ai/media/videos/{name}`：基于 `http.ServeFile` 支持 HTTP Range（`206 Partial Content`）流式播放 `.mp4` 以及读取 `-poster.png`、`-stage.html` 交互舞台

**海报**
- `POST /api/posters` `{dataUri, name?}` → `{path}`；`POST /api/posters/clipboard` `{dataUri}` → `{}`（macOS `osascript` 写剪贴板，前端 Clipboard API 失败时兜底）；`POST /api/reveal` `{path}`（只允许数据目录内路径，`open -R`）

**电子书（支持免登录公开详情、书评、SQLite 缓存优先与后台静默全书环形缓存）**
- `GET /api/ebook/{enid}/detail?refresh=0|1` → `{enid, title, author, cover, intro, score, doubanScore?, publisher, publishTime, wordCount, priceDesc, isVip, isBuy, canTrialRead, canRead, chapters:[{chapterId, title, index}], comments:[{id, author, avatar, score, title?, content, likes, createTime}]}`（默认走 `entity_cache("ebook_detail", enid)` 0ms 返回；若此前匿名缓存 `canRead:false` 且如今已登录自动升级权限；同步落盘 `products` 元数据）
- `GET /api/ebook/{enid}/info?refresh=0|1` → `{title, author, cover, chapters:[{chapterId, title, index}]}`（默认走 `entity_cache("ebook_info", enid)` 0ms 返回，同步落盘 `products` 元数据并更新 `last_studied_at`）
- `GET /api/ebook/{enid}/pages?chapterId=&index=0&w=&h=&fs=16&fl=2&ff=pingfang&onlyCached=0|1&refresh=0|1` → `{pages:[{svg, width, height}], isEnd, nextIndex, cached}`（结果按版式缓存进 SQLite `ebook_chunks`；`refresh=1` 强制重新拉取并覆盖分片；`onlyCached=1` 时仅查本地 SQLite 绝不请求上游；前台未命中请求优先抢占令牌桶）
- `GET /api/ebook/{enid}/notes?refresh=0|1` → `[{text, note, chapterTitle, createTime}]`（默认走 `entity_cache("ebook_notes", enid)` 0ms 返回；未登录或无权限时优雅降级返回 `[]`）
- `POST /api/ebook/{enid}/prefetch` `{startChapterIndex, w, h, fs, fl, ff, chapters?:EbookChapter[]}` → `EbookPrefetchStatus`（全局单实例后台静默缓存，严格走 `0.2 req/s` 令牌桶并礼让前台请求；按 `K(剩余分片) -> K+1..N-1 -> 0..K-1` 环形顺序预取，已缓存分片/章节 0 次网络请求跳过；同版式切章动态重定向游标，换书或改版式自动取消旧任务；遇 `401/403/429/496` 立即熔断 `status:"paused"`）
- `GET /api/ebook/{enid}/prefetch?w=&h=&fs=&fl=&ff=` → `EbookPrefetchStatus = {enid, layoutKey, status:"idle"|"running"|"done"|"paused", cachedChapters, totalChapters, cachedPages, currentChapterIndex, doneChapterIds:string[], error?}`（无活跃 goroutine 时亦由 SQLite `ebook_chunks` 实时计算当前版式缓存进度，已全书缓存直接返回 `status:"done"`）
- `DELETE /api/ebook/{enid}/prefetch` → `{stopped:bool}`（停止当前后台预取任务）

**终身学习大脑（AI 阅读记忆、自定义快捷指令、无感知识关联、问我的整个书房）**
- `GET /api/ai/memory` & `PUT /api/ai/memory` `{content}` → `{content, updatedAt, defaultTemplate}`（持久化 `<dataDir>/MEMORY.md` 0600，非空内容自动注入 `aiChat`、`aiGuide`、`aiCards`、`video_gen`、`brain/ask`、`feynman`、`course/map`、`weekly-digest` 的 System Prompt）
- `GET /api/ai/quick-prompts` & `PUT /api/ai/quick-prompts` `{prompts?:[QuickPrompt], reset?:bool}` → `{prompts:[{id, title, slash, category, scope:"all"|"course"|"odob"|"ebook", body, builtin}]}`（存 SQLite `settings` key `ai_quick_prompts_v1`，内置 `/找漏洞`、`/行动化`、`/类比`、`/费曼`、`/精炼`、`/反方` 6 条指令，`reset:true` 恢复默认）
- `GET /api/brain/connections?kind=&enid=&text=&limit=8`（`kind=ebook` 时 `enid` 传 `<bookEnid>:<chapterId>`，以该章全文为种子并排除本章）→ `{connections:[{id, kind:"highlight"|"article"|"elite"|"ebook"|"ebook_note", productEnid, productTitle, lessonKind, lessonEnid, lessonTitle, author, blockIndex, quote, note, score, matchedTerms:[string], createdAt}]}`（纯 Go 本地双语混合检索：中文 bigram/trigram + 英文切词 + TF-IDF 余弦 + RRF 融合，0ms 响应、零 API 消耗，自动排除当前同一讲）
- `POST /api/brain/ask` `{question, productEnids?:string[], history?:[{role,content}], providerId?, model?, threadId?, saveThread?:bool}` → SSE（传 `threadId` 或 `saveThread:true` 时流结束后自动把本轮 Q&A 与 citations 写入 `ai_threads(kind:"brain", targetKey:"library"|逗号拼接 productEnids)`，末帧 `data: {"done":true,"threadId":"th_..."}`）：首帧推送 `data: {"citations":[{index, kind, id, productEnid, productTitle, lessonKind, lessonEnid, lessonTitle, author, blockIndex, snippet, score}]}`，随后流式推送 `data: {"delta":"..."}`（跨课共识 · 观点分歧 · 行动建议，带 `[1][2]` 引用）与 `data: {"done":true}`；未配置模型时优雅降级返回本地跨课原文对照摘要

**本地知识大脑 MCP Server（`/api/mcp/*`，只读 Loopback Streamable HTTP `2025-03-26`）**
- 默认监听 `127.0.0.1:41937`（端口占用自动回退随机端口），`POST http://127.0.0.1:<port>/mcp` 需 `Authorization: Bearer <token>`（持久化于 `<dataDir>/mcp_token` 0600）；暴露 8 个只读工具：`search_library(query, limit?)`（已纳入电子书章节 / 书摘 / 思维模型 / 历史 AI 对话）、`get_lesson(kind, enid)`、`list_highlights(query?, product_enid?, limit?)`、`get_connections(text, limit?)`、`list_topics()`、`get_topic(id)`、`list_mental_models(query?)`、`get_reading_memory()`。
- `GET /api/mcp/status` → `{enabled, running, endpointUrl, tokenMasked, hasToken, tools:[{name, description, inputSchema}]}`（默认脱敏，不返回明文 token）
- `POST /api/mcp/toggle` `{enabled:bool}` → 同 `GET /api/mcp/status`
- `POST /api/mcp/token/reveal` → `{token}`（仅在设置页用户主动点击复制时读取一次）
- `POST /api/mcp/token/rotate` → 同 `GET /api/mcp/status`（生成新 Token 并立即失效旧 Token）

**外部工具生态直连（Obsidian & AnkiConnect）**
- `GET /api/integrations/obsidian` & `PUT /api/integrations/obsidian` `{vaultPath, folderName(默认 "DedaoSip"), includeElites:bool}` → 同结构（严格 `filepath.Clean` + `EvalSymlinks` 校验本机已存在目录并防路径穿越）
- `POST /api/integrations/obsidian/sync` `{vaultPath?, folderName?, includeElites?}` → `{writtenFiles, totalHighlights, targetDir}`（按课程写入 `<vault>/<folderName>/<安全文件名>.md`，含 YAML frontmatter、`[[课程名]]` wikilink、划线/笔记、`- [ ]` 行动项，绝不修改 `<folderName>` 之外文件）
- `GET /api/integrations/anki` & `PUT /api/integrations/anki` `{url(默认 "http://127.0.0.1:8765"), deck(默认 "细品得到 · 知识复习")}` → 同结构（仅允许 `127.0.0.1` / `localhost` 防 SSRF）
- `POST /api/integrations/anki/test` `{url?, deck?}` → `{ok:bool, version:int, deck}`
- `POST /api/integrations/anki/sync` `{url?, deck?}` → `{added, skipped, total}`（调用 AnkiConnect `createDeck` + `addNotes` 且 `allowDuplicate:false`）

**FSRS-4.5 遗忘曲线复习、行动清单、费曼检验、大课导航图与每周认知复盘**
- `GET /api/review/due?limit=20` → `{dueCount, reviewedToday, totalCards, cards:[ReviewCard]}`（首次调用自动幂等补录历史 `highlights` 进 `review_cards`；`ReviewCard = {id, sourceType:"highlight"|"feynman"|"manual", sourceId?, productEnid, productTitle, lessonKind, lessonEnid, lessonTitle, author, blockIndex, audioTime, front, back, stability, difficulty, reps, lapses, state, dueAt, lastReviewAt, createdAt, intervalPreviews:{"1":float,"2":float,"3":float,"4":float}}`）
- `POST /api/review/{id}/rate` `{rating:1|2|3|4}`（1=忘了 | 2=模糊 | 3=记住 | 4=掌握）→ `ReviewCard`
- `POST /api/review/cards` `{sourceType?, sourceId?, productEnid?, productTitle?, lessonKind?, lessonEnid?, lessonTitle?, author?, blockIndex?, audioTime?, front, back}` → `ReviewCard`
- `GET /api/actions?status=all|open|done&product=` → `{list:[ActionItem]}`（`ActionItem = {id, highlightId, productEnid, productTitle, lessonKind, lessonEnid, lessonTitle, text, status:"open"|"done", dueDate, createdAt, completedAt}`）
- `POST /api/actions` `{highlightId?, productEnid?, productTitle?, lessonKind?, lessonEnid?, lessonTitle?, text, dueDate?}` → `ActionItem`
- `PATCH /api/actions/{id}` `{text?, status?:"open"|"done", dueDate?}` → `ActionItem`；`DELETE /api/actions/{id}` → `{deleted:true}`
- `POST /api/ai/feynman/quiz` `{targetKind, targetId, title?, sourceTitle?, contextText?, providerId?, model?}` → `{questions:[{id, question, hint, keyPoints:[string]}], isFallback?:bool}`（无可用模型时自动从文稿关键句/划重点兜底出题）
- `POST /api/ai/feynman/grade` `{question, userAnswer, contextText?, keyPoints?:[string], providerId?, model?}` → `{score(0-100), strengths:[string], blindSpots:[string], modelAnswer, suggestedCard:{front, back}, isFallback?:bool}`
- `POST /api/course/{enid}/map` `{goal?, refresh?:bool, providerId?, model?}` → `{courseEnid, courseTitle, goal, clusters:[{title, summary, lessonEnids:[string]}], quickPath:[{lessonEnid, title, reason}], isFallback?:bool, updatedAt}`（缓存在 `entity_cache("course_map", enid+":"+goal)`，无模型时本地模块聚类兜底）
- `GET /api/stats/weekly-digest?refresh=0|1` & `POST /api/stats/weekly-digest` `{refresh?, providerId?, model?}` → `{weekKey, startDate, endDate, totalSeconds, activeDays, lessonsStudied, highlightsAdded, notesAdded, actionsCompleted, actionsOpen, summaryMarkdown, recentLessons, openActions, recommendedFinishUp, isFallback?:bool, updatedAt}`（按 ISO 周缓存于 `entity_cache("weekly_digest", weekKey)`）

**AI 时代深度学习升级（2026-12，learn-backend）**

> 通用：所有新表均为 `CREATE TABLE IF NOT EXISTS` 幂等迁移；新文档类型（`ebook_chapter` / `ai_thread` / `mental_model`）写入 FTS5 `search_index` 时经 `search_doc_rowids(doc_type, doc_id, row_id)` 按 rowid 增删，避免 UNINDEXED 列全表扫描。所有 API Key 只写不读。

*1. AI 对话持久化（`ai_threads`，同步 FTS5 `doc_type='ai_thread'`，⌘K / MCP 可搜）*
- `AIThread = {id, kind:"brain"|"lesson"|"ebook"|"topic"|"diagnose"|string, targetKey, title, messages:[{role:"user"|"assistant", content, createdAt?}], citations:any[], productEnids:string[], createdAt, updatedAt}`（`title` 为空时取首条提问前 40 字；`kind≠brain` 时 `targetKey` 必填）
- `GET /api/ai/threads?kind=&targetKey=&limit=50` → `{threads:[AIThread]}`（新到旧）
- `POST /api/ai/threads` `AIThread`（`id` 为空新建，存在则整体覆盖）→ `AIThread`
- `GET /api/ai/threads/{id}` → `AIThread`；`PUT /api/ai/threads/{id}` `{title?, messages?, citations?, productEnids?}` → `AIThread`；`DELETE /api/ai/threads/{id}` → `{deleted:true, id}`

*2. 电子书全文入脑 + 两阶段检索 + 可选混合语义向量检索*
- `ebook_chapter_texts(enid, chapter_id, chapter_title, plain_text, updated_at)`：`PutEbookChunk` 落盘分片时纯 Go 提取 SVG `<text>/<tspan>` 文本（同基线拼接、换行分段、XML 实体还原），合并同版式全部分片写入（较短的其它版式不覆盖更完整文本），并写 FTS5 `doc_type='ebook_chapter'`（`doc_id = enid:chapterId`）。启动 1.5s 后后台幂等回填旧库已缓存 `ebook_chunks`（不阻塞启动，`Server.Close()` 可取消）。
- `POST /api/brain/ebook-backfill` → `{built, ebookChapters, ebookBooks}`（手动同步回填）；`GET /api/brain/index-stats` → `{ebookChapters, ebookBooks, backfillRunning, embeddingEnabled, embeddingIndexed, embeddingTotal}`
- `internal/brain` 检索改为「FTS5 trigram 候选召回 Top 200 + 近期文稿 Top 200 + 近期入脑章节 60 + 全部划线（≤1000）+ 官方划重点 + 电子书云端书摘」两阶段，解除旧 600 篇截断。电子书章节一等公民：`kind:"ebook"`、`lessonKind:"ebook"`、`lessonEnid:chapterId`、`productEnid:bookEnid`；电子书书摘 `kind:"ebook_note"`（`lessonKind:"ebook"`、`lessonEnid:""`、`lessonTitle` 为章节名）。`SearchLibrary`（MCP）额外含 `kind:"mental_model"`（`lessonTitle`=模型名）、`kind:"ai_thread"`（`lessonEnid`=threadId）与 `product`。
- Embedding 配置：`GET /api/ai/embedding/config` → `{enabled, providerId:"ollama"|"siliconflow"|"openai"|"custom", baseUrl, model, hasKey, providers:[{id, name, defaultBaseUrl, defaultModel, suggestedModels:string[], needsKey, isLocal}]}`；默认 `ollama` / `http://127.0.0.1:11434/v1` / `nomic-embed-text`（硅基流动 `BAAI/bge-m3`，OpenAI `text-embedding-3-small`）。`PUT /api/ai/embedding/config` `{enabled?, providerId?, baseUrl?, model?, apiKey?, clearKey?}` → 同 GET（切换 provider 且未给 baseUrl/model 时套用新默认；`apiKey` 只写不读，存于 ai_providers 密钥池：ollama/siliconflow/openai 与对话服务商共用同名密钥，custom 用 `embedding-custom`）。调用 OpenAI 兼容 `POST {baseUrl}/embeddings {model, input:[...]}`。
- `doc_embeddings(doc_key, doc_type, product_enid, model, dim, vec BLOB(float32 LE, L2 归一化), text_hash, updated_at)`；`doc_key` = `article:<kind>:<enid>` | `ebook_chapter:<enid>:<chapterId>` | `highlight:<id>` | `mental_model:<id>`，单文档取前 1500 字。
- `POST /api/ai/embedding/index` → `EmbeddingStatus`（未启用 400；后台单实例按批 16 增量嵌入未嵌入 / 模型变更 / `text_hash` 变更的文稿、电子书章节、划线、思维模型，出错即停并记录 `lastError`）；`GET /api/ai/embedding/status` → `EmbeddingStatus = {enabled, running, indexedCount, totalDocs, model, providerId, lastError}`；`DELETE /api/ai/embedding/index` → `{stopped:bool}`
- 启用且当前模型已有向量时，`FindConnections` / `RetrieveForAsk` / `SearchLibrary`（及 `brain/connections`、`brain/ask`、专题 ask、MCP）以查询向量余弦 Top 60 与词法排序做 RRF（k=60）融合；未启用 / 无向量 / 调用失败时 0 报错平滑回退 FTS5 + TF-IDF。

*3. 专题研究本（NotebookLM 模式）*
- `StudyTopic = {id, title, description, livingDoc(Markdown), sourceCount, threadCount, createdAt, updatedAt}`；`StudyTopicSource = {id, topicId, sourceKind:"course"|"lesson"|"odob"|"ebook"|"ebook_chapter"|"highlight"|"note", productEnid, lessonKind, lessonEnid, title, author, snippet, addedAt}`
  - 约定：`lesson`/`odob` 传 `lessonKind+lessonEnid`；`ebook_chapter` 传 `productEnid(书)+lessonEnid(chapterId)`；`highlight` 的 `lessonEnid` 传划线 id（后端补全为原讲 enid + 划线文本 snippet）；`course`/`ebook` 整门课/整本书传 `productEnid`；`note` 仅需 `snippet`。后端按本地缓存自动补全 title/author/snippet；同 kind+product+lesson 去重。
- `GET /api/topics` → `{topics:[StudyTopic]}`；`POST /api/topics` `{title, description?, sources?:[StudyTopicSource]}` → `TopicDetail`
- `GET /api/topics/{id}` → `TopicDetail = StudyTopic & {sources:[StudyTopicSource], threads:[AIThread(kind:"topic")]}`；`PATCH /api/topics/{id}` `{title?, description?, livingDoc?}` → `TopicDetail`；`DELETE /api/topics/{id}` → `{deleted:true, id}`（连带删除资料与专题对话）
- `POST /api/topics/{id}/sources` `StudyTopicSource` 或 `{sources:[StudyTopicSource]}` → `{added:[StudyTopicSource], sources:[StudyTopicSource]}`；`DELETE /api/topics/{id}/sources/{sourceId}` → `{deleted:true, sources}`
- `POST /api/topics/{id}/ask` `{question, history?, threadId?, newThread?:bool, providerId?, model?}` → SSE：首帧 `{"citations":[AskCitation], "sourceCount":n}`（单讲/章节/划线/笔记读全文，整门课/整本书按问题检索 Top 12；总上下文 ≤ 24000 字），随后 `{"delta"}`（无模型时 `{"delta", "isFallback":true}` 本地原文对照），末帧 `{"done":true, "threadId"}`。线程选择：`threadId` > 最近一次专题对话（`newThread:true` 强制新建）；未传 `history` 时自动带入该线程最近 10 条消息。
- `POST /api/topics/{id}/synthesize` `{instruction?, providerId?, model?}` → `{topic:StudyTopic, livingDoc, isFallback, modelLabel, citations}`（基于全部资料 + 现有活文档 + 近 3 个对话演进新版《专题认知活文档》并写回；无模型时结构化汇总兜底）

*4. 个人思维模型库 & 决策诊断台（`mental_models`，同步 FTS5 `doc_type='mental_model'`）*
- `MentalModel = {id, name, category, summary, boundaries, pitfalls, myCases, sourceProductEnid, sourceProductTitle, sourceLessonKind, sourceLessonEnid, sourceLessonTitle, author, useCount, createdAt, updatedAt}`
- `GET /api/models?q=&category=` → `{models:[MentalModel](useCount 降序), categories:string[]}`；`POST /api/models` `MentalModel`（同名不区分大小写自动合并补全，不重复入库）→ `MentalModel`；`PATCH /api/models/{id}` 任意字段 → `MentalModel`；`DELETE /api/models/{id}` → `{deleted:true, id}`
- `POST /api/models/extract` `{sourceType:"lesson"|"ebook"|"highlights", lessonKind?, lessonEnid?, productEnid?, contextText?, title?, sourceTitle?, author?, providerId?, model?}` → `{candidates:[{name, category, summary, boundaries, pitfalls, myCases, sourceProductEnid, sourceProductTitle, sourceLessonKind, sourceLessonEnid, sourceLessonTitle, author}], isFallback, modelLabel?}`（2–5 个，与已有模型名去重；未传 contextText 时 lesson 读缓存文稿、ebook 读 `ebook_chapter_texts(productEnid, lessonEnid=chapterId)`、highlights 读该课/该讲划线；无内容 400；无模型时本地识别「XX效应/法则/定律/原则…」与高信号句兜底）。候选需前端勾选后逐条 `POST /api/models` 入库。
- `POST /api/models/diagnose` `{dilemma, modelIds?:string[], providerId?, model?, saveThread?:bool}` → SSE：首帧 `{"models":[{id, name, category, summary, boundaries, pitfalls, myCases, source}]}`（显式 modelIds ≤8；否则按词项相关性自动匹配 Top 5–8，库不足 5 个则全用），随后 `{"delta"}`（问题重述 · 多框架剖析 · 反方与盲区 · 行动矩阵表格 · 一句话结论；叠加 MEMORY.md；无模型时 `isFallback:true` 结构化自检模板），末帧 `{"done":true, "threadId"?}`；结束后所用模型 `useCount + 1`。

*5. 多轮苏格拉底费曼追问 · 今日 5 分钟学习台 · 核心书房批量低速建库*
- `POST /api/ai/feynman/followup` `{question, history:[{role, content}], contextText, keyPoints?, providerId?, model?}` → `{reply, followUpQuestion, readyToGrade, suggestedModel?:{name, summary, boundaries, pitfalls}, isFallback}`（轮数 = history 中 user 条数：≤1 追问因果机制，=2 追问边界反例，≥3 `readyToGrade:true` 且 `followUpQuestion:""` 并给出可沉淀的 `suggestedModel`；之后前端再调 `/api/ai/feynman/grade` 结算并入 FSRS / `POST /api/models`）
- `GET /api/today/focus` → `{dueReviewCount, dueCardsPreview:[ReviewCard ≤3], openActionsTop:[ActionItem ≤3], resumeLesson: {productEnid, productTitle, productKind, cover, lessonKind, lessonEnid, lessonTitle, reason:"continue"|"next", listenPosition, progress} | null, streakDays, todaySeconds, mentalModelCount, topicCount}`
- `POST /api/library/batch-prefetch` `{productEnids:string[]}`（空 400；未登录 401；去重追加入队，已结束条目可重新入队）→ `BatchPrefetchStatus`；`GET /api/library/batch-prefetch` → `BatchPrefetchStatus = {status:"idle"|"running"|"done"|"paused", currentEnid, doneProducts, totalProducts, cachedLessons, totalLessons, items:[{enid, title, kind, status:"queued"|"running"|"done"|"skipped"|"paused", cachedLessons, totalLessons, error?}], error?}`；`DELETE /api/library/batch-prefetch` → `{stopped:bool, status}`
  - 单实例串行后台队列：电子书与 `in_library=0`（未购）条目直接 `skipped` 零请求；已缓存讲跳过；每次上游请求前礼让前台并与单课预取共享节流，间隔 ≥ 1.8s；单讲 forbidden 跳过（该课记 done 并在 `error` 注明「N 讲无权限已跳过」），同课连续 2 讲 forbidden 跳过整门课；遇 401/429/496/captcha 立即熔断 `status:"paused"`（当前课 paused，后续保持 queued，再次 POST 继续）；`Server.Close()` 干净取消。

**得到 AI 学习圈 & 深度学习体验升级（2026-12）**
- **AI 学习圈（纯只读，6h TTL 缓存）**：
  - `GET /api/aichannel/overview?refresh=0|1` → `{info:{channelId, title, description, logo, isVip, totalSubscribers, sellingPoints:[{countDesc, name}], tips:[]}, vip:{isVip, surplusDays, isEverSubscribed, expireTime, tip}, categories:[{categoryId, categoryName, list:[AIChannelTopic]}]}`。`logo` / `cover` 经 `/api/img` 代理；`/sphere/v1/app/vip/info` 失败时优雅降级为 `vip.isVip = info.isVip` 及 `info.tips[0]`；缓存于 `entity_cache("aichannel_overview", "1000:uid:"+uid)`，过期且上游离线时回退旧缓存。
  - `GET /api/aichannel/topic/{id}?refresh=0|1` → `{topic:{id, title, intro, description, length, contentType, items:[AIChannelItem]}}`，`AIChannelItem = {productType, productId, enId, classId, classEnId, title, cover, summary, difficultyLevel, hasVideo, hasLive, duration, progress, publishTime, learnCount, isRead, sourceName}`；缓存于 `entity_cache("aichannel_topic", "<id>:uid:"+uid)`（6h TTL，离线回退旧缓存）。
- **多模态随文读图（Vision）**：`POST /api/ai/chat` 支持可选 `includeImages?:bool`（仅随本次内存请求附带最多 4 张本讲正文配图，不将 base64 持久化到 `ai_threads`）；SSE 末帧 `done` 附带 `{suggestions?:string[], imagesUsed?:int}`。
- **合并存笔记 & 音频时间戳引用**：
  - `POST /api/ai/merge-notes` `{title, sourceTitle?, items:[{question?, answer}](1..20), providerId?, model?}` → `{markdown, isFallback}`（无可用模型时本地结构化拼接降级）。
  - `POST /api/brain/ask` 的 SSE `citations[]` 新增 `audioTime?:number`（`-1` 表示无音频时间点），`done` 帧附带 `{threadId?, suggestions?:string[]}`。
- **矢量可检索 A4 PDF 导出**：
  - `POST /api/export/pdf` `{title, text, fontFamily?, targetKey?, productEnid?, lessonKind?, lessonEnid?}` → 无可用 Chrome/Chromium 时返回 `{vector:false}`（前端回退 `pdf-lib`）；可用时渲染至 `<dataDir>/exports/` 并记录 `activity_history(kind="pdf_export")`，返回 `{vector:true, id, filename, url:"/api/exports/pdf/<name>", path, sizeBytes, base64}`。
  - `GET /api/exports/pdf/{name}`：严格校验纯 `.pdf` 文件名并返回 `application/pdf`。


## 5. 前端约定（shell 与 reader 共用）

- `src/api/client.ts`（shell 维护）：导出全部类型（与 §4 同名：`Product, Lesson, LessonDetail, Block, Run, Highlight, Comment, Stats, Settings, EbookPage, EbookPrefetchStatus, CoursePrefetchStatus ...`）和 `api` 对象，方法名：
  `api.appInfo, me, accounts, createQr, pollQr, loginCookie, switchAccount, logout, libraryCounts, library, patchProduct, recent, catalogFilter, catalogProducts, catalogSearch, course, startCoursePrefetch, coursePrefetchStatus, stopCoursePrefetch, lesson, comments, myComments, createComment, commentReplies, likeComment, deleteComment, reportReasons, reportComment, followUser, commentTopics, saveProgress, downloadLesson, downloads, highlights, createHighlight, updateHighlight, deleteHighlight, exportMarkdownUrl, walk, search, pulse, stats, settings, saveSettings, savePoster, posterToClipboard, reveal, ebookDetail, ebookInfo, ebookPages, ebookNotes, startEbookPrefetch, ebookPrefetchStatus, stopEbookPrefetch`，以及 `streamSSE(path, body, onDelta, signal)`、`imgUrl(u)`。
- `src/stores/app.ts`（shell 维护，zustand）：`route`（`{view:"home"|"library"|"course"|"lesson"|"walk"|"knowledge"|"stats"|"ebook"|"ebookReader"|"settings", ...params}`）、`navigate(route)`、`settings`、`user`、`sidebarCollapsed`、`companionOpen`、`toast(msg, kind)`。
- `src/stores/player.ts`（reader 维护）：全局播放器状态（当前 lesson、queue、rate、currentTime），供 shell 底栏显示迷你播放条。
- 主题：`src/theme/tokens.ts`（shell）照搬 `example/sip/src/utils/tokens.ts` 五套四字主题，注入 CSS 变量 `--paper --list --card --border --ink --muted --accent --accent-dot --btn-bg --btn-fg`，`<html data-theme data-mode>`。组件只用变量，不写死颜色（海报除外）。
- 视觉规范（Sip DESIGN.md）：三阶表面（正文 paper / 中栏 list / 侧栏 card），**禁用左竖线装饰与杂色徽章**，顶栏统一 48px，按钮 28px，正文中文衬线（`"Noto Serif SC","Source Han Serif SC","Songti SC",serif`），侧栏系统字体。
- 各视图组件对外接口：shell 在 `App.tsx` 里按 `route.view` 渲染 reader 的 `<LessonView kind enid />`、`<EbookReader enid />`，以及在右栏渲染 `<CompanionPanel />`、底部 `<MiniPlayer />`（reader 导出）。

## 6. 运行与端口

- 后端独立 web 模式：`go run ./cmd/server -addr 127.0.0.1:<port>`（内嵌 `frontend/dist`，`-dev` 时不嵌入只提供 API）。
- 端口分配：core 自测 `5281`，shell/reader 前端开发 vite 用 `5173/5174`（vite 代理 `/api` → `127.0.0.1:5280`），集成验证 `5280`，verifier 用 `5290+`。
- 桌面构建使用 `make desktop`，交叉构建 Windows 使用 `make desktop PLATFORM=windows/amd64`（纯 Go 无 CGO）。构建 Windows NSIS 安装包使用 `make windows-installer`（默认 `WIN_ARCH=amd64`、`INSTALL_SCOPE=user` 免 UAC 安装至 `%LOCALAPPDATA%\Programs\细品得到`，可选 `INSTALL_SCOPE=machine` 或 `WIN_ARCH=arm64`），产物输出至 `build/bin/DedaoSip-windows-<arch>-installer.exe`；需本机安装 `makensis`（`brew install makensis`），卸载时仅清理程序与 WebView2 缓存，保留 `%USERPROFILE%\.dedao-learn`。macOS 最低版本为 13，需安装 Xcode 命令行工具。Wails v3 模式下 `main.go` 将 `App` 注册为 Service 并在 127.0.0.1 随机端口启动同一个 HTTP 服务（同时经 AssetServer Middleware 转发 `/api/`），前端通过 `frontend/src/utils/desktopBridge.ts` 按需动态加载 `@wailsio/runtime` 调用 `Call.ByName("main.App.<Method>", ...)`（并保留 `window.go.main.App` 兼容单测 mock）；浏览器模式 base 为 ''。

## 7. 提交规范

每完成一块就 `git add <自己的路径>` + `git commit -m "<gitmoji> 中文说明"`，只提交自己拥有的文件；遇到 `index.lock` 稍等重试。不 push。

### 旧版个人学习库升级

升级后，划线、行动、复习卡、学习时长和阅读断点按账号隔离。旧版没有记录归属的内容保留在本地库，登录或退出时都不会自动认领。旧版简报可能混有不同账号的内容，新版不再展示。划线、行动、复习卡按账号使用新的同步文件，旧同步文件保持原样。请在需要同步的设备上使用相同账号和新版客户端。

只有在确认旧库全部学习记录属于同一个人时，才可使用下方的离线迁移。多人共用过的库请保留原件，勿批量认领。先用新版登录目标账号，确认当前账号并完全退出应用。在仓库根目录执行以下命令，将路径换为这台设备的实际数据库路径。脚本不会连接网络。

### 历史未归属数据认领（推荐应用内操作）

所有 9 张个人数据表（`highlights`、`review_cards`、`action_items`、`study_pulses`、`study_topics`、`study_topic_sources`、`mental_models`、`ai_threads`、`activity_history`）均按 `owner` 作用域隔离；8 张带 `id` 的表与 `doc_embeddings` 采用复合主键 `PRIMARY KEY (owner, id)` / `PRIMARY KEY (owner, doc_key)`。阅读记忆文件按作用域分片（`<dataDir>/MEMORY.md` 仅用于空作用域，登录账号使用 `<dataDir>/memory/MEMORY-<sha256(scope)[:16]>.md`）。云同步配置与状态（`sync_config_v1` / `sync_state_v1`）及全部 7 个同步域均按作用域隔离。

- `GET /api/account/legacy-data` → `{"ok":true,"data":{"hasLegacy":bool,"canClaim":bool,"counts":{"highlights":int,"reviewCards":int,"actionItems":int,"studyPulses":int,"topics":int,"mentalModels":int,"aiThreads":int,"activities":int,"articleProgress":int,"productProgress":int,"hasMemory":bool}}}`
  - 当未登录或 `learning_account.scope` 不是有效 `uid:...`（如 `""`、`"guest"`、`"uid:__authed__"`）时返回 `canClaim: false`。
- `POST /api/account/claim-legacy` → `{"ok":true,"data":{"backupPath":string,"claimed":{"highlights":int,"reviewCards":int,"actionItems":int,"studyPulses":int,"topics":int,"mentalModels":int,"aiThreads":int,"activities":int,"articleProgress":int,"productProgress":int,"memoryClaimed":bool}}}`
  - 执行前自动在 `<dataDir>/backups/` 生成时间戳 `VACUUM INTO` 备份并立即 `chmod 0600`；在单个 `BEGIN IMMEDIATE` 事务中冲突安全地迁移/合并全部 9 张个人表、进度快照与个人向量，并按需以 `0600` 复制 `MEMORY.md` 至当前账号分片。
  - 当未登录或 `scope` 非有效 `uid:...` 时返回 HTTP `400 bad_request`。

#### 离线应急 SQL 脚本（仅在无法通过应用内认领时使用）

```sh
umask 077 && sqlite3 -bail "/path/to/learn.db" < scripts/restore-single-owner.sql
```

脚本会在当前目录生成完整备份 `learn-before-account-restore.db`（配合 `umask 077` 确保权限为 `0600`）。请将备份作为个人数据妥善保管。若已有非空同名备份、未登录或为 `uid:__authed__`，脚本会停止。迁移覆盖全部 9 张个人表、进度快照（`MAX(is_read)` / `MAX(progress)` / `MAX(is_pinned)` / 非空 `custom_group`）与个人向量，并在遇到 `id` / `source_id` 冲突时安全合并而非中止。重新打开应用后可刷新每日简报。多台设备请先在保存完整历史的单台设备上迁移，再通过新版同步。

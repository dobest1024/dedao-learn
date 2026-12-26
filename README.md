# 细品得到（DedaoSip）

> 把听过的课，酿成自己的知识体系。  
> 一款本地优先的「得到」课程、每天听本书、电子书与 AI 学习圈深度学习桌面工作台（macOS & Windows）。

官网与安装包下载：**[https://dedao.gundy.cn](https://dedao.gundy.cn)**

![细品得到三栏精读与 AI 伴读界面](website/assets/screens/reader.jpg)

---

## 核心特性

### 1. 全品类静心精读工作台
- **全内容打通**：已购课程、每天听本书（直达万字完整文稿与听书会员评论）、电子书架、官方全库探索、**得到 AI 学习圈**（含加密视频 Web 网关标准 HLS 播放与旧缓存自动自愈）。
- **本地离线持久化**：读过的课程目录、单讲文稿与电子书章节自动写入本地 SQLite；电子书打开后后台静默缓存整本章节；连载课程按周期增量更新；支持单讲音频离线转存 MP3（基于本机 `ffmpeg`）。
- **书斋级排版与交互**：五套四字纸色主题（霜银琥珀 / 素纸纯墨 / 云石深靛 / 骨瓷朱印 / 雨霁天青）+ 深色模式；宋体 / 楷体 / 黑体、行高与「全面撑开」版心切换；电子书支持滚动与分页双模式及键鼠翻页。
- **精准划线与金句**：四色划线记忆配色、原声时间锚点回跳、20 步 `⌘/Ctrl+Z` 撤销、含笔记删除二次确认、正文与评论图片右键复制/保存。

### 2. AI 时代知识内化大脑
- **本机与云端多模型伴读**：支持本机 Ollama / LM Studio、OpenAI 兼容接口、Anthropic 及本地 CLI；支持多模态读图、语音口述提问、一键视觉图解/短视频讲解、矢量可检索 A4 学习笔记 PDF 导出。
- **问书房与记忆闪电**：跨已缓存课程、听书、电子书与划线进行本地 RAG 检索并附带原文与时间锚点回跳；阅读新讲时自动浮现跨讲旧知关联。
- **专题研究本 & 思维模型**：把多课零散资料沉淀为持续演进的专题活文档；抽取个人思维模型并在决策诊断台多框架联合剖析。
- **费曼自测 & FSRS 复习**：苏格拉底多轮追问「考考我」、FSRS 间隔复习队列、每日行动清单与学习统计周报。
- **本机只读 MCP 接口**：仅监听 `127.0.0.1` 并带 Bearer Token 鉴权，一键接入 Claude Code、Codex、Cursor 检索书房、划线与 `MEMORY.md`。

![专题研究本与活文档](website/assets/screens/topics.jpg)

---

## 本地优先与隐私承诺

- **零云端中转**：除你本人主动发表课程留言外，对得到官方接口全部只读，直连官方服务。
- **凭据最小权限**：账号凭证仅以 `0600` 权限保存在本机 `~/.dedao-learn/`，绝不上传或写入日志。
- **多账号物理隔离**：支持同机切换多个得到账号，划线、笔记、AI 历史、学习记录与同步分片严格按账号隔离。
- **自主可控同步**：支持自托管 WebDAV（如坚果云 / NAS）与私有 GitHub Gist 跨设备同步。

---

## 下载与安装

请前往官网 **[https://dedao.gundy.cn/#download](https://dedao.gundy.cn/#download)** 或 GitHub Releases 获取对应平台安装包：

- **macOS（Apple Silicon，macOS 13.0+）**：下载 `DedaoSip-1.0.0-arm64.dmg`，将 `DedaoSip.app` 拖入「应用程序」。
  > 若下载的是本地自签名包，首次打开如提示「无法验证开发者 / 已损坏」，在终端运行一次即可：
  > ```bash
  > xattr -cr /Applications/DedaoSip.app
  > ```
- **Windows（Windows 10 / 11 64 位）**：下载 `DedaoSip-1.0.0-windows-amd64-installer.exe` 安装运行（或直接运行绿色单文件版 `细品得到.exe`）。

---

## 本地开发与构建

前置环境：Go `1.24+`、Node.js `20+`、[Wails v3](https://v3.wails.io/)（`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0`），Windows NSIS 安装包构建另需 `makensis`。

```bash
# 1. 启动本地 Web 模式（默认监听 http://127.0.0.1:5280）
cd frontend && npm ci && npm run build && cd ..
go run ./cmd/server -addr 127.0.0.1:5280

# 2. 构建 macOS 桌面端与 .dmg 安装镜像
make mac-dmg

# 3. 交叉编译 Windows 64 位桌面端与 NSIS 安装包
make windows-installer

# 4. 打包官网与安装包 1Panel 站点归档（build/bin/dedao-website-1panel.tar.gz）
make website-bundle

# 5. 运行全量测试（使用隔离临时目录，不触碰本机 ~/.dedao-learn/）
cd frontend && npm test && npx tsc --noEmit && cd ..
TMPD="$(mktemp -d)" && DEDAO_LEARN_DATA_DIR="$TMPD" go test -count=1 -race ./... && rm -rf "$TMPD"
```

macOS 正式 Developer ID 签名与 Apple 公证脚本见 [scripts/notarize-mac.sh](scripts/notarize-mac.sh)，1Panel 官网部署指南见 [website/DEPLOY-1PANEL.md](website/DEPLOY-1PANEL.md)。

---

## 免责声明

细品得到（DedaoSip）为个人独立开发的桌面学习效率工具，与「得到（DeDao）」官方无任何隶属或合作关系。软件严格遵守官方权限体系，仅通过用户本人合法账号访问已购内容、会员权益内容与官方公开试读内容，不提供任何破解或绕过付费功能。所有缓存与笔记仅供个人学习与知识整理使用，请尊重原创版权。

## License

[MIT](LICENSE)

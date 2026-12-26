(() => {
  // 与桌面端 frontend/src/theme/tokens.ts 完全一致的五套四字主题色板
  const THEMES = {
    "frost-amber": {
      light: { paper: "#FFFFFF", list: "#F6F7F9", card: "#EFF1F5", border: "#D8DEE8", ink: "#14161A", muted: "#545B68", accent: "#B44508", accentDot: "#D96814", btnBg: "#14161A", btnFg: "#FFFFFF" },
      dark:  { paper: "#0F1115", list: "#15181E", card: "#1C2028", border: "#2B3240", ink: "#F1F3F7", muted: "#949DAA", accent: "#F59E56", accentDot: "#F59E56", btnBg: "#F1F3F7", btnFg: "#0F1115" },
    },
    "pure-ink": {
      light: { paper: "#FFFFFF", list: "#F5F5F5", card: "#ECECEC", border: "#D6D6D6", ink: "#111111", muted: "#525252", accent: "#111111", accentDot: "#111111", btnBg: "#111111", btnFg: "#FFFFFF" },
      dark:  { paper: "#0E0E0E", list: "#141414", card: "#1C1C1C", border: "#2E2E2E", ink: "#F2F2F2", muted: "#9A9A9A", accent: "#F2F2F2", accentDot: "#F2F2F2", btnBg: "#F2F2F2", btnFg: "#0E0E0E" },
    },
    "cloud-indigo": {
      light: { paper: "#FFFFFF", list: "#F4F6F9", card: "#EBEEF3", border: "#D2D9E6", ink: "#111622", muted: "#525C6E", accent: "#1A50B8", accentDot: "#1D58C9", btnBg: "#111622", btnFg: "#FFFFFF" },
      dark:  { paper: "#0D1017", list: "#131822", card: "#1B2230", border: "#2A3548", ink: "#EEF2F8", muted: "#93A0B5", accent: "#6AAEFF", accentDot: "#6AAEFF", btnBg: "#EEF2F8", btnFg: "#0D1017" },
    },
    "bone-seal": {
      light: { paper: "#FAF9F5", list: "#F3F1EB", card: "#EAE7DF", border: "#D6D1C6", ink: "#1B1917", muted: "#57534E", accent: "#9F1239", accentDot: "#BE123C", btnBg: "#1B1917", btnFg: "#FAF9F5" },
      dark:  { paper: "#131211", list: "#1A1816", card: "#23201E", border: "#36322E", ink: "#F5F3EE", muted: "#A19C94", accent: "#F4728A", accentDot: "#F4728A", btnBg: "#F5F3EE", btnFg: "#131211" },
    },
    "celadon-rain": {
      light: { paper: "#FFFFFF", list: "#F2F6F4", card: "#E8EEEC", border: "#D2DCD8", ink: "#121A18", muted: "#4D5D58", accent: "#175E56", accentDot: "#1C6B5F", btnBg: "#121A18", btnFg: "#FFFFFF" },
      dark:  { paper: "#0E1312", list: "#141A18", card: "#1C2422", border: "#2B3734", ink: "#EEF3F1", muted: "#91A39E", accent: "#45BDAA", accentDot: "#45BDAA", btnBg: "#EEF3F1", btnFg: "#0E1312" },
    },
  };

  const SCREENS = {
    reader: {
      src: "./assets/screens/reader.jpg",
      barTitle: "细品得到 · 三栏精读、听读锚点与右侧伴读",
      alt: "细品得到三栏精读、划线原声摘录与右侧 AI 伴读界面",
      summary: "左栏课程目录、中间高定排版正文、右侧 AI 伴读与关联旧知同屏协作；听课时按下快捷键即可连同当前原声时间点一并记下想法。",
    },
    course: {
      src: "./assets/screens/course.jpg",
      barTitle: "细品得到 · 长文排版、目录缓存与热门留言",
      alt: "细品得到课程阅读、目录缓存进度与右侧热门留言界面",
      summary: "清晰展示整课已存讲数与一键缓存进度，支持全面撑开版心；右侧同步查看官方精选与全部留言，并可直接发表评论或摘录金句。",
    },
    ask: {
      src: "./assets/screens/ask.jpg",
      barTitle: "细品得到 · 问我的整个书房（跨课 RAG 对照）",
      alt: "细品得到问书房跨课程检索与多视角对照界面",
      summary: "围绕一个问题同时检索多门课程、听书与电子书，生成多老师视角对照报告，右侧附全部原文引用卡片，点击直达对应段落。",
    },
    topics: {
      src: "./assets/screens/topics.jpg",
      barTitle: "细品得到 · 专题研究本与持续生长的活文档",
      alt: "细品得到专题研究活文档与多源资料追问界面",
      summary: "把分散在不同课程和书里的核心讲次放进同一个资料篮，边和 AI 多轮推演边一键演进结构化专题认知活文档。",
    },
    models: {
      src: "./assets/screens/models.jpg",
      barTitle: "细品得到 · 思维模型库与多模型决策诊断台",
      alt: "细品得到思维模型多框架决策诊断界面",
      summary: "从划线中沉淀个人思维模型库；遇到真实工作与人生难题时，一次调用多个框架拆解盲区并输出可执行的行动矩阵。",
    },
    review: {
      src: "./assets/screens/review.jpg",
      barTitle: "细品得到 · FSRS 科学间隔复习卡片",
      alt: "细品得到 FSRS 间隔复习与四档记忆反馈界面",
      summary: "划线与思考自动汇入 FSRS 间隔复习流，按「忘了 / 模糊 / 记住 / 掌握」动态安排下次复习时间，不再只藏不看。",
    },
    mcp: {
      src: "./assets/screens/mcp.jpg",
      barTitle: "细品得到 · 本机只读 MCP 接口配置",
      alt: "细品得到本机只读 MCP 接入 Claude Code / Codex / Cursor 设置界面",
      summary: "仅监听 127.0.0.1 的只读 MCP Server，一键复制配置即可让 Claude Code、Codex、Cursor 检索你的书房与学习画像。",
    },
  };

  let activeTheme = "frost-amber";
  let activeMode = "light";

  function applyPalette(themeId, mode) {
    const preset = THEMES[themeId] || THEMES["frost-amber"];
    const p = preset[mode === "dark" ? "dark" : "light"];
    const root = document.documentElement;
    activeTheme = themeId;
    activeMode = mode === "dark" ? "dark" : "light";
    root.dataset.theme = activeTheme;
    root.dataset.mode = activeMode;
    root.style.setProperty("--paper", p.paper);
    root.style.setProperty("--list", p.list);
    root.style.setProperty("--card", p.card);
    root.style.setProperty("--border", p.border);
    root.style.setProperty("--ink", p.ink);
    root.style.setProperty("--muted", p.muted);
    root.style.setProperty("--accent", p.accent);
    root.style.setProperty("--accent-dot", p.accentDot);
    root.style.setProperty("--btn-bg", p.btnBg);
    root.style.setProperty("--btn-fg", p.btnFg);

    document.querySelectorAll("[data-theme-id]").forEach((btn) => {
      btn.setAttribute("aria-pressed", String(btn.getAttribute("data-theme-id") === activeTheme));
    });
    const modeBtn = document.getElementById("mode-toggle");
    if (modeBtn) {
      modeBtn.textContent = activeMode === "dark" ? "日间" : "夜间";
    }
  }

  // 主题与深浅切换
  document.querySelectorAll("[data-theme-id]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.getAttribute("data-theme-id");
      if (id && THEMES[id]) applyPalette(id, activeMode);
    });
  });

  const modeBtn = document.getElementById("mode-toggle");
  if (modeBtn) {
    modeBtn.addEventListener("click", () => {
      applyPalette(activeTheme, activeMode === "dark" ? "light" : "dark");
    });
  }

  // 界面展示 Tab 切换 + 灯箱
  const showcaseImg = document.getElementById("showcase-img");
  const showcaseBarTitle = document.getElementById("showcase-bar-title");
  const showcaseSummary = document.getElementById("showcase-summary");
  let currentScreenKey = "reader";

  function selectScreen(key) {
    const info = SCREENS[key];
    if (!info || !showcaseImg) return;
    currentScreenKey = key;
    showcaseImg.src = info.src;
    showcaseImg.alt = info.alt;
    if (showcaseBarTitle) showcaseBarTitle.textContent = info.barTitle;
    if (showcaseSummary) showcaseSummary.textContent = info.summary;
    document.querySelectorAll(".showcase-tab").forEach((tab) => {
      const match = tab.getAttribute("data-screen") === key;
      tab.classList.toggle("is-active", match);
      tab.setAttribute("aria-selected", String(match));
    });
  }

  document.querySelectorAll(".showcase-tab").forEach((tab) => {
    tab.addEventListener("click", () => {
      const key = tab.getAttribute("data-screen");
      if (key) selectScreen(key);
    });
  });

  const lightbox = document.getElementById("lightbox");
  const lightboxImg = document.getElementById("lightbox-img");
  const lightboxTitle = document.getElementById("lightbox-title");
  const lightboxClose = document.getElementById("lightbox-close");

  function openLightbox() {
    const info = SCREENS[currentScreenKey];
    if (!lightbox || !lightboxImg || !info) return;
    lightboxImg.src = info.src;
    lightboxImg.alt = info.alt;
    if (lightboxTitle) lightboxTitle.textContent = info.barTitle;
    lightbox.classList.add("is-open");
  }

  function closeLightbox() {
    if (lightbox) lightbox.classList.remove("is-open");
  }

  document.getElementById("showcase-viewport")?.addEventListener("click", openLightbox);
  document.getElementById("showcase-zoom-btn")?.addEventListener("click", openLightbox);
  lightboxClose?.addEventListener("click", closeLightbox);
  lightbox?.addEventListener("click", (e) => {
    if (e.target === lightbox) closeLightbox();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeLightbox();
  });

  // 划线配色体验交互
  const sampleHl = document.getElementById("sample-hl-span");
  document.querySelectorAll("[data-hl-pick]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const c = btn.getAttribute("data-hl-pick");
      if (!c || !sampleHl) return;
      sampleHl.setAttribute("data-hl", c);
      document.querySelectorAll("[data-hl-pick]").forEach((b) => {
        b.classList.toggle("is-active", b === btn);
      });
    });
  });

  // 平台自动识别，高亮对应系统下载按钮
  function detectOS() {
    const ua = navigator.userAgent || "";
    const plat = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || "";
    if (/Win/i.test(plat) || /Windows/i.test(ua)) return "windows";
    if (/Mac/i.test(plat) || /Macintosh/i.test(ua)) return "macos";
    return "other";
  }

  function formatBytes(bytes) {
    if (!bytes || Number.isNaN(bytes)) return "";
    const mb = bytes / (1024 * 1024);
    return `${mb.toFixed(1)} MB`;
  }

  function applyReleaseData(rel) {
    const os = detectOS();
    const version = rel.version || "0.1.0";
    const mac = rel.assets?.macos_arm64_dmg;
    const winInst = rel.assets?.windows_amd64_installer;
    const winPort = rel.assets?.windows_amd64_portable;

    const heroVer = document.getElementById("hero-version-text");
    if (heroVer) heroVer.textContent = `当前版本 v${version}`;
    const footerVer = document.getElementById("footer-version");
    if (footerVer) footerVer.textContent = `版本 v${version} · ${rel.releasedAt || ""} · macOS & Windows`;

    const macBtn = document.getElementById("dl-mac-dmg");
    if (macBtn && mac) {
      macBtn.href = mac.url;
      macBtn.textContent = `下载 macOS 安装镜像 (${formatBytes(mac.size)})`;
      const shaEl = document.getElementById("sha-mac-dmg");
      if (shaEl) {
        shaEl.textContent = `SHA-256: ${mac.sha256}`;
        shaEl.dataset.fullSha = mac.sha256;
      }
    }

    const winInstBtn = document.getElementById("dl-win-installer");
    if (winInstBtn && winInst) {
      winInstBtn.href = winInst.url;
      winInstBtn.textContent = `下载安装版 (${formatBytes(winInst.size)})`;
      const shaEl = document.getElementById("sha-win-installer");
      if (shaEl) {
        shaEl.textContent = `SHA-256: ${winInst.sha256}`;
        shaEl.dataset.fullSha = winInst.sha256;
      }
    }

    const winPortBtn = document.getElementById("dl-win-portable");
    if (winPortBtn && winPort) {
      winPortBtn.href = winPort.url;
      winPortBtn.textContent = `绿色单文件版 (${formatBytes(winPort.size)})`;
    }

    const heroPrimary = document.getElementById("hero-primary-dl");
    const heroSecondary = document.getElementById("hero-secondary-dl");
    const panelMac = document.getElementById("panel-mac");
    const panelWin = document.getElementById("panel-win");

    if (os === "macos" && mac) {
      panelMac?.classList.add("is-recommended");
      const badge = document.getElementById("badge-mac");
      if (badge) badge.textContent = "推荐 · Apple Silicon";
      if (heroPrimary) {
        heroPrimary.href = mac.url;
        heroPrimary.setAttribute("download", "");
        heroPrimary.textContent = `下载 macOS 版 (${formatBytes(mac.size)})`;
      }
      if (heroSecondary) {
        heroSecondary.textContent = "也有 Windows 版，查看全部下载";
      }
    } else if (os === "windows" && winInst) {
      panelWin?.classList.add("is-recommended");
      const badge = document.getElementById("badge-win");
      if (badge) badge.textContent = "推荐 · Windows 64 位";
      if (heroPrimary) {
        heroPrimary.href = winInst.url;
        heroPrimary.setAttribute("download", "");
        heroPrimary.textContent = `下载 Windows 安装版 (${formatBytes(winInst.size)})`;
      }
      if (heroSecondary) {
        heroSecondary.textContent = "也有 macOS 版，查看全部下载";
      }
    }
  }

  // 复制按钮交互
  async function copyText(text, btn) {
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      ta.remove();
    }
    const prev = btn.textContent;
    btn.textContent = "已复制";
    window.setTimeout(() => {
      btn.textContent = prev;
    }, 1600);
  }

  document.querySelectorAll("[data-copy-text]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const txt = btn.getAttribute("data-copy-text") || "";
      if (txt) void copyText(txt, btn);
    });
  });

  document.querySelectorAll("[data-copy-target]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.getAttribute("data-copy-target");
      const el = id ? document.getElementById(id) : null;
      const val = el?.dataset.fullSha || el?.textContent?.replace(/^SHA-256:\s*/, "") || "";
      if (val) void copyText(val, btn);
    });
  });

  // 加载发布清单
  fetch("./releases.json", { cache: "no-cache" })
    .then((r) => (r.ok ? r.json() : null))
    .then((data) => {
      if (data) applyReleaseData(data);
    })
    .catch(() => {});
})();

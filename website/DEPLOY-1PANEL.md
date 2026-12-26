# 细品得到官网（`dedao.gundy.cn`）1Panel 部署指南

官网为纯静态站点（HTML + CSS + 原生 JS + 本地压缩截图，零外部 CDN 依赖），可直接托管在 1Panel 的 OpenResty 静态网站中，连同 macOS / Windows 安装包一并提供下载。

## 1. 生成包含安装包的部署归档

在项目根目录执行：

```bash
make website-bundle
```

执行后会产出：`build/bin/dedao-website-1panel.tar.gz`，内含：
- 官网静态页面：`index.html`、`styles.css`、`app.js`、`releases.json`、`assets/`
- 安装包目录：`downloads/`（`DedaoSip-0.1.0-arm64.dmg`、`DedaoSip-0.1.0-windows-amd64-installer.exe`、`DedaoSip-0.1.0-windows-amd64-portable.exe`）

## 2. 在 1Panel 创建静态网站

1. **DNS 解析**：在你的域名解析服务商处添加 `A` 记录：`dedao.gundy.cn` → 你的 1Panel 服务器公网 IP。
2. **新建网站**：登录 1Panel → **网站** → **创建网站** → 选择 **静态网站**：
   - 主域名：`dedao.gundy.cn`
   - 代号：`dedao.gundy.cn`
3. **上传文件**：点击该网站的 **网站目录**（通常为 `/opt/1panel/apps/openresty/openresty/www/sites/dedao.gundy.cn/index`）：
   - 上传 `build/bin/dedao-website-1panel.tar.gz` 并原地解压（解压后确保 `index.html` 位于站点根目录），删除压缩包。
4. **申请 HTTPS 证书**：网站设置 → **HTTPS** → 启用 HTTPS → 使用 Acme / Let's Encrypt 为 `dedao.gundy.cn` 自动签发并开启 HTTP 强制跳转 HTTPS。
5. **（推荐）优化下载与缓存头**：网站设置 → **配置文件**，将 `website/nginx-1panel.conf` 中的 `location` 规则粘入 `server { ... }` 内并保存重载。

## 3. 后续 SSH 一键更新（可选）

如果服务器已配置免密 SSH，可直接用 `rsync` 同步（将 `<user@host>` 与站点路径替换为你的实际值）：

```bash
./scripts/package-website.sh --deploy-ssh user@your-server:/opt/1panel/apps/openresty/openresty/www/sites/dedao.gundy.cn/index
```

package ai

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"dedao-learn/internal/sysutil"
)

var (
	reThinkOpenUnclosed = regexp.MustCompile(`(?is)<think>.*$`)
	reMDHeading         = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*$`)
	reMDOrderedItem     = regexp.MustCompile(`^\s*\d+[.)]\s+(.+)$`)
	reMDUnorderedItem   = regexp.MustCompile(`^\s*[-*•+]\s+(.+)$`)
	reMDInlineCode      = regexp.MustCompile("`([^`\n]+)`")
	reMDBoldStar        = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	reMDBoldUnder       = regexp.MustCompile(`__([^_\n]+)__`)
	reMDItalicStar      = regexp.MustCompile(`\*([^*\n]+)\*`)
)

// FindChromeBinary 探测本机可用的 Chrome / Edge / Chromium 可执行文件路径。
func FindChromeBinary() string {
	return findChromeBinary()
}

// StripThinkTags 剥离所有 <think>...</think> 思维链块以及末尾未闭合的 <think>... 内容。
func StripThinkTags(s string) string {
	if s == "" {
		return ""
	}
	cleaned := reThinkBlock.ReplaceAllString(s, "")
	cleaned = reThinkOpenUnclosed.ReplaceAllString(cleaned, "")
	return cleaned
}

func sanitizePDFCSSFontFamily(raw string) string {
	const defaultStack = `'Songti SC', 'Noto Serif SC', 'Source Han Serif SC', 'STSong', 'PingFang SC', 'Microsoft YaHei', Georgia, serif`
	s := strings.TrimSpace(raw)
	if s == "" {
		return defaultStack
	}
	switch strings.ToLower(s) {
	case "serif":
		return defaultStack
	case "sans", "sans-serif":
		return `'PingFang SC', 'Noto Sans SC', 'Source Han Sans SC', 'Microsoft YaHei', 'Hiragino Sans GB', sans-serif`
	case "mono", "monospace":
		return `'SF Mono', 'JetBrains Mono', 'Menlo', 'Consolas', 'Noto Sans Mono CJK SC', monospace`
	}
	var safe []string
	for _, part := range strings.Split(s, ",") {
		p := strings.TrimSpace(strings.Trim(part, `"'`))
		if p == "" {
			continue
		}
		valid := true
		for _, r := range p {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
				r == ' ' || r == '-' || r == '_' || (r >= 0x4E00 && r <= 0x9FFF)) {
				valid = false
				break
			}
		}
		if valid {
			safe = append(safe, "'"+p+"'")
		}
	}
	if len(safe) == 0 {
		return defaultStack
	}
	return strings.Join(safe, ", ") + ", " + defaultStack
}

func renderInlineMarkdownSafe(raw string) string {
	escaped := html.EscapeString(raw)

	var codeTokens []string
	escaped = reMDInlineCode.ReplaceAllStringFunc(escaped, func(m string) string {
		sub := reMDInlineCode.FindStringSubmatch(m)
		if len(sub) != 2 {
			return m
		}
		tok := fmt.Sprintf("\x00CODE%d\x00", len(codeTokens))
		codeTokens = append(codeTokens, "<code>"+sub[1]+"</code>")
		return tok
	})

	escaped = reMDBoldStar.ReplaceAllString(escaped, "<strong>$1</strong>")
	escaped = reMDBoldUnder.ReplaceAllString(escaped, "<strong>$1</strong>")
	escaped = reMDItalicStar.ReplaceAllString(escaped, "<em>$1</em>")

	for i, codeHTML := range codeTokens {
		escaped = strings.ReplaceAll(escaped, fmt.Sprintf("\x00CODE%d\x00", i), codeHTML)
	}
	return escaped
}

func isMarkdownHR(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	var marker rune
	count := 0
	for _, r := range trimmed {
		if r == ' ' || r == '\t' {
			continue
		}
		if r != '-' && r != '*' && r != '_' {
			return false
		}
		if marker == 0 {
			marker = r
		} else if r != marker {
			return false
		}
		count++
	}
	return count >= 3
}

func renderMarkdownToSafeHTML(text string) string {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	lines := strings.Split(norm, "\n")

	var out strings.Builder
	var paraLines []string
	var quoteLines []string
	var listItems []string
	listTag := ""
	inCode := false
	var codeLines []string

	flushPara := func() {
		if len(paraLines) == 0 {
			return
		}
		parts := make([]string, len(paraLines))
		for i, l := range paraLines {
			parts[i] = renderInlineMarkdownSafe(l)
		}
		out.WriteString("<p>")
		out.WriteString(strings.Join(parts, "<br>\n"))
		out.WriteString("</p>\n")
		paraLines = paraLines[:0]
	}
	flushQuote := func() {
		if len(quoteLines) == 0 {
			return
		}
		parts := make([]string, len(quoteLines))
		for i, l := range quoteLines {
			parts[i] = renderInlineMarkdownSafe(l)
		}
		out.WriteString("<blockquote>")
		out.WriteString(strings.Join(parts, "<br>\n"))
		out.WriteString("</blockquote>\n")
		quoteLines = quoteLines[:0]
	}
	flushList := func() {
		if len(listItems) == 0 || listTag == "" {
			listItems = listItems[:0]
			listTag = ""
			return
		}
		out.WriteString("<" + listTag + ">\n")
		for _, item := range listItems {
			out.WriteString("<li>" + renderInlineMarkdownSafe(item) + "</li>\n")
		}
		out.WriteString("</" + listTag + ">\n")
		listItems = listItems[:0]
		listTag = ""
	}
	flushCode := func() {
		out.WriteString("<pre><code>")
		out.WriteString(html.EscapeString(strings.Join(codeLines, "\n")))
		out.WriteString("</code></pre>\n")
		codeLines = codeLines[:0]
		inCode = false
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "```") {
			flushPara()
			flushQuote()
			flushList()
			if inCode {
				flushCode()
			} else {
				inCode = true
				codeLines = codeLines[:0]
			}
			continue
		}
		if inCode {
			codeLines = append(codeLines, line)
			continue
		}

		if trimmed == "" {
			flushPara()
			flushQuote()
			flushList()
			continue
		}

		if isMarkdownHR(trimmed) {
			flushPara()
			flushQuote()
			flushList()
			out.WriteString("<hr>\n")
			continue
		}

		if m := reMDHeading.FindStringSubmatch(trimmed); len(m) == 3 {
			flushPara()
			flushQuote()
			flushList()
			level := len(m[1]) + 1 // 标题留给 h1
			if level > 6 {
				level = 6
			}
			out.WriteString(fmt.Sprintf("<h%d>%s</h%d>\n", level, renderInlineMarkdownSafe(m[2]), level))
			continue
		}

		if strings.HasPrefix(trimmed, ">") {
			flushPara()
			flushList()
			qLine := strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))
			quoteLines = append(quoteLines, qLine)
			continue
		}
		if len(quoteLines) > 0 {
			flushQuote()
		}

		if m := reMDUnorderedItem.FindStringSubmatch(line); len(m) == 2 {
			flushPara()
			flushQuote()
			if listTag != "" && listTag != "ul" {
				flushList()
			}
			listTag = "ul"
			listItems = append(listItems, strings.TrimSpace(m[1]))
			continue
		}

		if m := reMDOrderedItem.FindStringSubmatch(line); len(m) == 2 {
			flushPara()
			flushQuote()
			if listTag != "" && listTag != "ol" {
				flushList()
			}
			listTag = "ol"
			listItems = append(listItems, strings.TrimSpace(m[1]))
			continue
		}

		flushList()
		paraLines = append(paraLines, trimmed)
	}

	if inCode {
		flushCode()
	}
	flushPara()
	flushQuote()
	flushList()
	return out.String()
}

// BuildStudyHTML 将标题与 Markdown 正文渲染为可搜索矢量 A4 打印 HTML（严格转义防 XSS 并剥离 <think>）。
func BuildStudyHTML(title, text, fontFamily string) string {
	cleanTitle := strings.TrimSpace(StripThinkTags(title))
	if cleanTitle == "" {
		cleanTitle = "细品得到 · 学习笔记"
	}
	cleanBody := strings.TrimSpace(StripThinkTags(text))
	cssFont := sanitizePDFCSSFontFamily(fontFamily)
	bodyHTML := renderMarkdownToSafeHTML(cleanBody)

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline';">
<title>`)
	b.WriteString(html.EscapeString(cleanTitle))
	b.WriteString(`</title>
<style>
  @page {
    size: A4;
    margin: 18mm 16mm;
  }
  * {
    box-sizing: border-box;
  }
  html, body {
    margin: 0;
    padding: 0;
    background: #fbf8f2;
    color: #201c17;
    font-family: `)
	b.WriteString(cssFont)
	b.WriteString(`;
    font-size: 11pt;
    line-height: 1.78;
    -webkit-print-color-adjust: exact;
    print-color-adjust: exact;
  }
  .page {
    max-width: 100%;
    padding: 2mm 1mm;
  }
  header.doc-head {
    margin-bottom: 18pt;
    padding-bottom: 10pt;
    border-bottom: 1.2pt solid #d9cbb7;
  }
  .brand {
    font-size: 8.5pt;
    letter-spacing: 0.14em;
    color: #9b6b3a;
    margin-bottom: 6pt;
    text-transform: uppercase;
  }
  h1 {
    margin: 0;
    font-size: 20pt;
    line-height: 1.35;
    font-weight: 700;
    color: #18140f;
    break-after: avoid;
  }
  h2, h3, h4, h5, h6 {
    color: #231d16;
    font-weight: 700;
    line-height: 1.4;
    margin: 16pt 0 7pt;
    break-after: avoid;
  }
  h2 {
    font-size: 14.5pt;
    padding-bottom: 4pt;
    border-bottom: 0.6pt solid #e4d8c8;
  }
  h3 { font-size: 12.5pt; }
  h4 { font-size: 11.2pt; }
  h5, h6 { font-size: 10.5pt; color: #54493c; }
  p {
    margin: 0 0 9pt;
    text-align: justify;
    orphans: 3;
    widows: 3;
  }
  blockquote {
    margin: 10pt 0;
    padding: 8pt 12pt;
    border-left: 3pt solid #c48f55;
    background: #f4eee3;
    color: #4a3f33;
    border-radius: 0 4pt 4pt 0;
    break-inside: avoid;
  }
  ul, ol {
    margin: 6pt 0 10pt;
    padding-left: 18pt;
  }
  li {
    margin-bottom: 4pt;
  }
  strong {
    color: #17120c;
    font-weight: 700;
  }
  em {
    color: #4a3e30;
    font-style: italic;
  }
  code {
    font-family: 'SF Mono', 'Menlo', 'Consolas', 'Noto Sans Mono CJK SC', monospace;
    font-size: 9.5pt;
    background: #efe7da;
    color: #6b3f16;
    padding: 1pt 3.5pt;
    border-radius: 3pt;
  }
  pre {
    margin: 10pt 0;
    padding: 10pt 12pt;
    background: #f1ebe0;
    border: 0.6pt solid #dfd3c0;
    border-radius: 4pt;
    overflow-wrap: break-word;
    white-space: pre-wrap;
    break-inside: avoid;
  }
  pre code {
    background: none;
    color: #2c241b;
    padding: 0;
    font-size: 9pt;
    line-height: 1.55;
  }
  hr {
    border: none;
    border-top: 0.7pt solid #dfd3c0;
    margin: 14pt 0;
  }
</style>
</head>
<body>
<main class="page">
  <header class="doc-head">
    <div class="brand">细品得到 · 研读笔记</div>
    <h1>`)
	b.WriteString(html.EscapeString(cleanTitle))
	b.WriteString(`</h1>
  </header>
  <article class="content">
`)
	b.WriteString(bodyHTML)
	b.WriteString(`  </article>
</main>
</body>
</html>
`)
	return b.String()
}

// ExportVectorPDF 使用本机 headless Chrome / Edge / Chromium 将 HTML 导出为可搜索矢量 A4 PDF 并校验 %PDF- 文件头。
func ExportVectorPDF(ctx context.Context, htmlContent, outPath string) error {
	chromeBin := findChromeBinary()
	if chromeBin == "" {
		return errors.New("未检测到可用的 Chrome / Edge / Chromium 浏览器")
	}
	if strings.TrimSpace(outPath) == "" {
		return errors.New("PDF 输出路径不能为空")
	}
	absOut, err := filepath.Abs(outPath)
	if err != nil {
		return fmt.Errorf("解析 PDF 输出路径失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absOut), 0o700); err != nil {
		return fmt.Errorf("创建 PDF 输出目录失败: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "dedao-pdf-*")
	if err != nil {
		return fmt.Errorf("创建临时渲染目录失败: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	htmlPath := filepath.Join(tmpDir, "study.html")
	if err := os.WriteFile(htmlPath, []byte(htmlContent), 0o600); err != nil {
		return fmt.Errorf("写入临时 HTML 失败: %w", err)
	}
	profileDir := filepath.Join(tmpDir, "profile")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return fmt.Errorf("创建临时浏览器配置目录失败: %w", err)
	}

	tmpPDF := absOut + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
	defer os.Remove(tmpPDF)

	pdfCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	isValidPDF := func(path string) bool {
		info, err := os.Stat(path)
		if err != nil || info.Size() < 16 {
			return false
		}
		f, err := os.Open(path)
		if err != nil {
			return false
		}
		defer f.Close()
		var magic [5]byte
		if n, err := f.Read(magic[:]); err != nil || n < 5 || string(magic[:]) != "%PDF-" {
			return false
		}
		// 检查文件末尾 1024 字节是否包含 %%EOF，确保 PDF 完整落盘
		tailStart := info.Size() - 1024
		if tailStart < 0 {
			tailStart = 0
		}
		tail := make([]byte, info.Size()-tailStart)
		if _, err := f.ReadAt(tail, tailStart); err != nil {
			return false
		}
		return bytes.Contains(tail, []byte("%%EOF"))
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		_ = os.Remove(tmpPDF)
		cmd := exec.CommandContext(pdfCtx, chromeBin,
			"--headless=new",
			"--disable-gpu",
			"--no-sandbox",
			"--no-first-run",
			"--disable-extensions",
			"--disable-background-networking",
			"--disable-sync",
			"--disable-default-apps",
			"--disable-crash-reporter",
			"--disable-breakpad",
			"--disable-dev-shm-usage",
			"--mute-audio",
			"--hide-scrollbars",
			"--user-data-dir="+profileDir,
			"--no-pdf-header-footer",
			"--print-to-pdf="+tmpPDF,
			sysutil.FileURL(htmlPath),
		)
		cmd.WaitDelay = 3 * time.Second
		sysutil.HideCmdWindow(cmd)
		out, runErr := cmd.CombinedOutput()
		if runErr == nil && isValidPDF(tmpPDF) {
			lastErr = nil
			break
		}
		if runErr != nil && pdfCtx.Err() == nil && isValidPDF(tmpPDF) {
			// Chrome 偶发在写完 PDF 后退出清理子进程时返回非零状态码
			lastErr = nil
			break
		}
		if pdfCtx.Err() != nil {
			return fmt.Errorf("导出矢量 PDF 超时: %w", pdfCtx.Err())
		}
		if runErr != nil {
			lastErr = fmt.Errorf("Chrome 导出 PDF 失败: %w（%s）", runErr, TruncateRunes(strings.TrimSpace(string(out)), 200))
		} else {
			lastErr = errors.New("生成的 PDF 文件头无效（非 %PDF-）")
		}
	}
	if lastErr != nil {
		return lastErr
	}

	_ = os.Chmod(tmpPDF, 0o600)
	if err := sysutil.RenameRetry(tmpPDF, absOut); err != nil {
		return fmt.Errorf("保存 PDF 文件失败: %w", err)
	}
	_ = os.Chmod(absOut, 0o600)
	return nil
}

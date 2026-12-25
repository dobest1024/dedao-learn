package ai

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStripThinkTags(t *testing.T) {
	in := "<think>第一段推理\n换行</think>正式正文。<THINK>大写</THINK>尾句。<think>未闭合的尾部"
	got := StripThinkTags(in)
	want := "正式正文。尾句。"
	if got != want {
		t.Fatalf("StripThinkTags = %q, want %q", got, want)
	}
}

func TestBuildStudyHTML_EscapeXSSAndRenderMarkdown(t *testing.T) {
	title := `<script>alert("t")</script> 沉没成本`
	md := strings.Join([]string{
		"<think>内部推理不应出现</think>",
		"# 一级标题",
		"包含 **加粗**、*斜体*、`const x = \"<b>\"` 以及 <img src=x onerror=alert(1)> 攻击。",
		"",
		"> 引用第一行",
		"> 引用第二行",
		"",
		"- 列表项一",
		"- 列表项二",
		"",
		"1. 有序一",
		"2. 有序二",
		"<think>末尾未闭合思维链",
	}, "\n")

	out := BuildStudyHTML(title, md, `Songti SC; background:url(javascript:alert(1))`)

	// XSS 与 think 标签严禁以可执行形式出现
	for _, forbidden := range []string{
		"<script>",
		"<img src=x",
		"内部推理不应出现",
		"末尾未闭合思维链",
		"javascript:alert",
		"background:url",
	} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("BuildStudyHTML leaked forbidden substring %q:\n%s", forbidden, out)
		}
	}

	// 验证 Markdown 与 HTML 转义输出
	for _, want := range []string{
		"@page",
		"size: A4;",
		"&lt;script&gt;alert(&#34;t&#34;)&lt;/script&gt;",
		"&lt;img src=x onerror=alert(1)&gt;",
		"<h2>一级标题</h2>",
		"<strong>加粗</strong>",
		"<em>斜体</em>",
		"<code>const x = &#34;&lt;b&gt;&#34;</code>",
		"<blockquote>引用第一行<br>\n引用第二行</blockquote>",
		"<ul>\n<li>列表项一</li>\n<li>列表项二</li>\n</ul>",
		"<ol>\n<li>有序一</li>\n<li>有序二</li>\n</ol>",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("BuildStudyHTML missing %q:\n%s", want, out)
		}
	}
}

func TestExportVectorPDF_LiveChrome(t *testing.T) {
	if FindChromeBinary() == "" {
		t.Skip("no Chrome/Edge/Chromium installed on host")
	}
	tmp := t.TempDir()
	outPath := filepath.Join(tmp, "study-note.pdf")
	htmlDoc := BuildStudyHTML("测试矢量导出", "## 核心结论\n\n这是一段**可搜索**的中文矢量 PDF 测试文本。", "serif")
	if err := ExportVectorPDF(context.Background(), htmlDoc, outPath); err != nil {
		t.Fatalf("ExportVectorPDF failed: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read generated pdf: %v", err)
	}
	if len(data) < 100 || string(data[:5]) != "%PDF-" {
		t.Fatalf("invalid PDF header or size: len=%d head=%q", len(data), string(data[:min(len(data), 16)]))
	}
}

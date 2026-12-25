package server

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/db"
	"dedao-learn/internal/sysutil"
)

func (s *Server) registerPDFExportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/export/pdf", s.handleExportPDF)
	mux.HandleFunc("GET /api/exports/pdf/{name}", s.handleServeExportedPDF)
}

func safePDFStem(title string) string {
	s := strings.TrimSpace(title)
	if strings.HasSuffix(strings.ToLower(s), ".pdf") {
		s = s[:len(s)-4]
	}
	var b strings.Builder
	for _, r := range s {
		if r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' || r < 32 {
			continue
		}
		if r == '.' && b.Len() == 0 {
			continue
		}
		if r == ' ' || r == '\t' {
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
				b.WriteByte('-')
			}
			continue
		}
		b.WriteRune(r)
	}
	out := strings.Trim(strings.TrimSpace(b.String()), ".- ")
	if runes := []rune(out); len(runes) > 64 {
		out = strings.Trim(string(runes[:64]), ".- ")
	}
	if out == "" || out == "." || out == ".." || sysutil.IsWindowsReservedName(out) {
		return "dedao-study"
	}
	return out
}

func safePDFFileName(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") {
		return "", false
	}
	if filepath.Base(name) != name {
		return "", false
	}
	if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		return "", false
	}
	if sysutil.IsWindowsReservedName(name) {
		return "", false
	}
	return name, true
}

func (s *Server) handleExportPDF(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title       string `json:"title"`
		Text        string `json:"text"`
		Content     string `json:"content"`
		FontFamily  string `json:"fontFamily"`
		TargetKey   string `json:"targetKey"`
		ProductEnid string `json:"productEnid"`
		LessonKind  string `json:"lessonKind"`
		LessonEnid  string `json:"lessonEnid"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 PDF 导出请求")
		return
	}
	bodyText := req.Text
	if strings.TrimSpace(bodyText) == "" {
		bodyText = req.Content
	}
	if strings.TrimSpace(bodyText) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "导出正文不能为空")
		return
	}
	if ai.FindChromeBinary() == "" {
		writeOK(w, map[string]any{"vector": false})
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "细品得到 · 学习笔记"
	}
	htmlContent := ai.BuildStudyHTML(title, bodyText, req.FontFamily)

	exportsDir := filepath.Join(s.cfg.DataDir, "exports")
	if err := os.MkdirAll(exportsDir, 0o700); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建导出目录失败")
		return
	}
	nowMs := time.Now().UnixMilli()
	filename := safePDFStem(title) + "-" + strconv.FormatInt(nowMs, 10) + ".pdf"
	outPath := filepath.Join(exportsDir, filename)

	// 注意：Chrome 渲染期间不持有任何账号锁
	if err := ai.ExportVectorPDF(r.Context(), htmlContent, outPath); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "导出矢量 PDF 失败："+err.Error())
		return
	}

	pdfBytes, err := os.ReadFile(outPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取已生成 PDF 失败")
		return
	}
	sizeBytes := int64(len(pdfBytes))
	id := fmt.Sprintf("pdf-%d", nowMs)
	assetURL := "/api/exports/pdf/" + filename

	_ = s.withAccountReadLock(func() error {
		return s.db.UpsertActivity(db.ActivityRecord{
			ID:          id,
			Kind:        "pdf_export",
			Title:       title,
			Status:      "done",
			Summary:     fmt.Sprintf("已导出可搜索矢量 A4 PDF（%.1f KB）", float64(sizeBytes)/1024.0),
			TargetKey:   strings.TrimSpace(req.TargetKey),
			ProductEnid: strings.TrimSpace(req.ProductEnid),
			LessonKind:  strings.TrimSpace(req.LessonKind),
			LessonEnid:  strings.TrimSpace(req.LessonEnid),
			AssetURL:    assetURL,
			SizeBytes:   sizeBytes,
		})
	})

	writeOK(w, map[string]any{
		"vector":    true,
		"id":        id,
		"filename":  filename,
		"url":       assetURL,
		"path":      outPath,
		"sizeBytes": sizeBytes,
		"base64":    base64.StdEncoding.EncodeToString(pdfBytes),
	})
}

func (s *Server) handleServeExportedPDF(w http.ResponseWriter, r *http.Request) {
	name, ok := safePDFFileName(r.PathValue("name"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", "非法 PDF 文件名")
		return
	}
	exportsDir := filepath.Join(s.cfg.DataDir, "exports")
	fullPath := filepath.Join(exportsDir, name)
	st, err := os.Lstat(fullPath)
	if err != nil || !st.Mode().IsRegular() {
		writeErr(w, http.StatusNotFound, "not_found", "PDF 文件不存在")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", name))
	http.ServeFile(w, r, fullPath)
}

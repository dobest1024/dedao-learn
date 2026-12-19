package server

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
)

// 仅内嵌本地生成的图解，兼容旧笔记里带临时端口的本机链接。
var diagramLink = regexp.MustCompile(`图解链接：(https?://(127\.0\.0\.1|localhost)(:[0-9]+)?)?/api/ai/media/images/(img-[a-zA-Z0-9_-]+\.(png|jpg|jpeg|webp|svg))\b`)

func (s *Server) embedNoteImages(md string) string {
	return diagramLink.ReplaceAllStringFunc(md, func(link string) string {
		match := diagramLink.FindStringSubmatch(link)
		name, ext := match[4], match[5]
		path := filepath.Join(s.cfg.DataDir, "ai-media", "images", name)
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			return link
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return link
		}
		switch ext {
		case "jpg":
			ext = "jpeg"
		case "svg":
			ext = "svg+xml"
		}
		return "![图解](data:image/" + ext + ";base64," + base64.StdEncoding.EncodeToString(data) + ")"
	})
}

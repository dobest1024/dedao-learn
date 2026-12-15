// Package frontend 内嵌前端构建产物（dist/）。未构建时仅含 .gitkeep，由后端返回友好提示页。
package frontend

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawDist embed.FS

// DistFS 返回去掉顶层 dist/ 前缀的静态文件系统。
func DistFS() fs.FS {
	sub, err := fs.Sub(rawDist, "dist")
	if err != nil {
		return rawDist
	}
	return sub
}

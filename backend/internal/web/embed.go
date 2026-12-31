// Package web 把前端构建产物嵌入可执行文件，实现单文件交付。
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// FS 返回以 dist 为根的前端资源文件系统。
func FS() fs.FS {
	sub, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}

package api

import (
	"os"
	"path/filepath"
	"strings"
)

// resolveLocalPath 把用户输入的路径转为绝对路径，支持 ~ 展开；空值回退到用户主目录。
func resolveLocalPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" || p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", badRequest("无法确定用户主目录")
		}
		if len(p) > 1 {
			p = filepath.Join(home, p[2:])
		} else {
			p = home
		}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", badRequest("路径无效: " + raw)
	}
	return filepath.Clean(abs), nil
}

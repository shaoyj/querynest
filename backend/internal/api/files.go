package api

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxSQLSaveBytes = 1 << 20 // 单个 SQL 文件保存上限 1MB
	maxSQLReadBytes = 2 << 20 // 单个 SQL 文件打开上限 2MB
)

// sqlFileEntry 用于目录列表：目录只填 name/path，文件额外带大小与修改时间。
type sqlFileEntry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Size       int64  `json:"size,omitempty"`
	ModifiedAt string `json:"modifiedAt,omitempty"`
}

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

// normalizeSQLName 校验并规范文件名：不允许路径分隔符，缺少扩展名时自动补 .sql，仅允许 .sql。
func normalizeSQLName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", badRequest("请输入文件名")
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return "", badRequest("文件名不能包含路径分隔符")
	}
	ext := filepath.Ext(name)
	if ext == "" {
		name += ".sql"
	} else if !strings.EqualFold(ext, ".sql") {
		return "", badRequest("仅支持保存 .sql 文件")
	}
	if len([]rune(name)) > 120 {
		return "", badRequest("文件名过长（最多 120 个字符）")
	}
	return name, nil
}

// handleListSQLFiles 列出指定目录下的子目录与 .sql 文件，隐藏项与非 .sql 文件不返回。
func (s *Server) handleListSQLFiles(w http.ResponseWriter, r *http.Request) {
	dir, err := resolveLocalPath(r.URL.Query().Get("dir"))
	if err != nil {
		respondError(w, err)
		return
	}
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			respondError(w, notFound("目录不存在: "+dir))
			return
		}
		respondError(w, badRequest("无法读取目录: "+err.Error()))
		return
	}
	if !info.IsDir() {
		respondError(w, badRequest("不是目录: "+dir))
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		respondError(w, badRequest("无法读取目录: "+err.Error()))
		return
	}
	dirs := []sqlFileEntry{}
	files := []sqlFileEntry{}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(dir, name)
		if e.IsDir() {
			dirs = append(dirs, sqlFileEntry{Name: name, Path: full})
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".sql") || !e.Type().IsRegular() {
			continue
		}
		// DirEntry.Info 返回 lstat 信息；单独判断普通文件，跳过符号链接等特殊文件
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		files = append(files, sqlFileEntry{
			Name:       name,
			Path:       full,
			Size:       fi.Size(),
			ModifiedAt: fi.ModTime().Format(time.RFC3339),
		})
	}
	sort.Slice(dirs, func(i, j int) bool { return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name) })
	sort.Slice(files, func(i, j int) bool { return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name) })
	parent := filepath.Dir(dir)
	if parent == dir {
		parent = ""
	}
	home, _ := os.UserHomeDir()
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":    dir,
		"parent": parent,
		"home":   home,
		"dirs":   dirs,
		"files":  files,
	})
}

// handleSaveSQLFile 把 SQL 文本保存为指定目录下的 .sql 文件；已存在文件需显式传 overwrite。
func (s *Server) handleSaveSQLFile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir       string `json:"dir"`
		Name      string `json:"name"`
		Content   string `json:"content"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	if len(body.Content) > maxSQLSaveBytes {
		respondError(w, badRequest("SQL 内容超过 1MB，无法保存"))
		return
	}
	if strings.TrimSpace(body.Dir) == "" {
		respondError(w, badRequest("请选择保存目录"))
		return
	}
	dir, err := resolveLocalPath(body.Dir)
	if err != nil {
		respondError(w, err)
		return
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		respondError(w, badRequest("保存目录不存在: "+dir))
		return
	}
	name, err := normalizeSQLName(body.Name)
	if err != nil {
		respondError(w, err)
		return
	}
	full := filepath.Join(dir, name)
	if !body.Overwrite {
		if _, err := os.Stat(full); err == nil {
			respondError(w, &httpError{status: http.StatusConflict, code: "FILE_EXISTS", message: "文件已存在: " + name})
			return
		}
	}
	if err := os.WriteFile(full, []byte(body.Content), 0o644); err != nil {
		respondError(w, &httpError{status: http.StatusInternalServerError, code: "FILE_WRITE_FAILED", message: "保存文件失败: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":    full,
		"name":    name,
		"savedAt": time.Now().Format(time.RFC3339),
	})
}

// handleReadSQLFile 读取指定路径的 .sql 文件内容（供编辑器打开与直接执行）。
func (s *Server) handleReadSQLFile(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("path"))
	if raw == "" {
		respondError(w, badRequest("缺少文件路径"))
		return
	}
	full, err := resolveLocalPath(raw)
	if err != nil {
		respondError(w, err)
		return
	}
	if !strings.EqualFold(filepath.Ext(full), ".sql") {
		respondError(w, badRequest("仅支持打开 .sql 文件"))
		return
	}
	info, err := os.Stat(full)
	if err != nil {
		respondError(w, notFound("文件不存在: "+full))
		return
	}
	if !info.Mode().IsRegular() {
		respondError(w, badRequest("不是普通文件: "+full))
		return
	}
	if info.Size() > maxSQLReadBytes {
		respondError(w, badRequest("文件超过 2MB，无法打开"))
		return
	}
	data, err := os.ReadFile(full)
	if err != nil {
		respondError(w, badRequest("读取文件失败: "+err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":       full,
		"name":       filepath.Base(full),
		"content":    strings.TrimPrefix(string(data), "\uFEFF"),
		"size":       info.Size(),
		"modifiedAt": info.ModTime().Format(time.RFC3339),
	})
}

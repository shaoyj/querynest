package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"querynest/internal/config"
)

const maxSQLFileBytes = 1 << 20 // 单个 SQL 文件内容上限 1MB

// normalizeSQLName 校验名称（文件名或文件夹名）并去除首尾空白；allowEmpty 为 true 时空值表示未分组。
func normalizeSQLName(raw, label string, allowEmpty bool) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		if allowEmpty {
			return "", nil
		}
		return "", badRequest("请输入" + label)
	}
	if label == "文件名" && (name == "." || name == "..") {
		return "", badRequest("文件名不能为 . 或 ..")
	}
	if strings.ContainsAny(name, `/\`) {
		return "", badRequest(label + "不能包含路径分隔符")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", badRequest(label + "不能包含控制字符")
		}
	}
	if len([]rune(name)) > 120 {
		return "", badRequest(label + "过长（最多 120 个字符）")
	}
	return name, nil
}

// normalizeSQLFileName 校验文件名（不可为空）。
func normalizeSQLFileName(raw string) (string, error) {
	return normalizeSQLName(raw, "文件名", false)
}

// normalizeSQLFolder 校验文件夹名；空值表示未分组。
func normalizeSQLFolder(raw string) (string, error) {
	return normalizeSQLName(raw, "文件夹名", true)
}

// handleListSQLFiles 返回 SQL 文件库中的文件列表（按更新时间倒序，不含内容）。
func (s *Server) handleListSQLFiles(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"files": s.store.SQLFiles()})
}

// handleCreateSQLFile 在 SQL 文件库中新建文件；同名（忽略大小写）返回 409 SQL_FILE_EXISTS。
func (s *Server) handleCreateSQLFile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string `json:"name"`
		Folder  string `json:"folder"`
		Content string `json:"content"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	name, err := normalizeSQLFileName(body.Name)
	if err != nil {
		respondError(w, err)
		return
	}
	folder, err := normalizeSQLFolder(body.Folder)
	if err != nil {
		respondError(w, err)
		return
	}
	if len(body.Content) > maxSQLFileBytes {
		respondError(w, badRequest("SQL 内容超过 1MB，无法保存"))
		return
	}
	now := time.Now()
	f := config.SQLFile{
		ID:        config.NewID("sql"),
		Name:      name,
		Folder:    folder,
		Content:   body.Content,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.store.CreateSQLFile(&f); err != nil {
		if errors.Is(err, config.ErrSQLFileNameTaken) {
			respondError(w, &httpError{status: http.StatusConflict, code: "SQL_FILE_EXISTS", message: "已存在同名 SQL 文件: " + name})
			return
		}
		respondError(w, &httpError{status: http.StatusInternalServerError, code: "SQL_FILE_SAVE_FAILED", message: "保存 SQL 文件失败: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, sqlFileMeta(f))
}

// handleGetSQLFile 读取 SQL 文件库中指定文件的完整内容。
func (s *Server) handleGetSQLFile(w http.ResponseWriter, r *http.Request) {
	f, ok := s.store.SQLFile(r.PathValue("fileId"))
	if !ok {
		respondError(w, notFound("SQL 文件不存在"))
		return
	}
	writeJSON(w, http.StatusOK, f)
}

// handleUpdateSQLFile 更新 SQL 文件的内容和/或重命名（name、content 至少传一个）。
func (s *Server) handleUpdateSQLFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("fileId")
	f, ok := s.store.SQLFile(id)
	if !ok {
		respondError(w, notFound("SQL 文件不存在"))
		return
	}
	var body struct {
		Name    *string `json:"name"`
		Folder  *string `json:"folder"`
		Content *string `json:"content"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	if body.Name == nil && body.Folder == nil && body.Content == nil {
		respondError(w, badRequest("请提供要修改的文件名、文件夹或内容"))
		return
	}
	if body.Name != nil {
		name, err := normalizeSQLFileName(*body.Name)
		if err != nil {
			respondError(w, err)
			return
		}
		f.Name = name
	}
	if body.Folder != nil {
		folder, err := normalizeSQLFolder(*body.Folder)
		if err != nil {
			respondError(w, err)
			return
		}
		f.Folder = folder
	}
	if body.Content != nil {
		if len(*body.Content) > maxSQLFileBytes {
			respondError(w, badRequest("SQL 内容超过 1MB，无法保存"))
			return
		}
		f.Content = *body.Content
	}
	f.UpdatedAt = time.Now()
	if err := s.store.UpdateSQLFile(f); err != nil {
		switch {
		case errors.Is(err, config.ErrSQLFileNotFound):
			respondError(w, notFound("SQL 文件不存在"))
		case errors.Is(err, config.ErrSQLFileNameTaken):
			respondError(w, &httpError{status: http.StatusConflict, code: "SQL_FILE_EXISTS", message: "已存在同名 SQL 文件: " + f.Name})
		default:
			respondError(w, &httpError{status: http.StatusInternalServerError, code: "SQL_FILE_SAVE_FAILED", message: "保存 SQL 文件失败: " + err.Error()})
		}
		return
	}
	writeJSON(w, http.StatusOK, sqlFileMeta(f))
}

// handleRenameSQLFolder 重命名文件夹（移动其中全部文件到新名称）；目标文件夹已存在返回 409。
func (s *Server) handleRenameSQLFolder(w http.ResponseWriter, r *http.Request) {
	oldName := r.PathValue("folder")
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	name, err := normalizeSQLName(body.Name, "文件夹名", false)
	if err != nil {
		respondError(w, err)
		return
	}
	moved, err := s.store.RenameSQLFolder(oldName, name, time.Now())
	if err != nil {
		switch {
		case errors.Is(err, config.ErrSQLFolderNotFound):
			respondError(w, notFound("文件夹不存在"))
		case errors.Is(err, config.ErrSQLFolderTaken):
			respondError(w, &httpError{status: http.StatusConflict, code: "SQL_FOLDER_EXISTS", message: "已存在同名文件夹: " + name})
		default:
			respondError(w, &httpError{status: http.StatusInternalServerError, code: "SQL_FOLDER_SAVE_FAILED", message: "重命名文件夹失败: " + err.Error()})
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folder": name, "files": moved})
}

// handleDeleteSQLFolder 删除文件夹并把其中文件移回未分组（不删除查询文件）。
func (s *Server) handleDeleteSQLFolder(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("folder")
	moved, err := s.store.DeleteSQLFolder(name, time.Now())
	if err != nil {
		if errors.Is(err, config.ErrSQLFolderNotFound) {
			respondError(w, notFound("文件夹不存在"))
			return
		}
		respondError(w, &httpError{status: http.StatusInternalServerError, code: "SQL_FOLDER_SAVE_FAILED", message: "删除文件夹失败: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folder": name, "moved": moved})
}

// sqlFileMeta 去掉文件内容，只返回列表/保存所需的元信息。
func sqlFileMeta(f config.SQLFile) config.SQLFile {
	f.Size = len(f.Content)
	f.Content = ""
	return f
}

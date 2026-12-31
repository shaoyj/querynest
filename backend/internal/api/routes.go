package api

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

// routes 集中登记全部 API 路由，便于总览接口。
func (s *Server) routes(mux *http.ServeMux) {
	// 元信息与设置
	mux.HandleFunc("GET /api/meta", s.handleMeta)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	mux.HandleFunc("PUT /api/settings/prefs", s.handlePutPrefs)

	// 分组（数据源分组 / SQL 收藏分组）
	mux.HandleFunc("GET /api/groups", s.handleListGroups)
	mux.HandleFunc("POST /api/groups", s.handleCreateGroup)
	mux.HandleFunc("PUT /api/groups/{id}", s.handleUpdateGroup)
	mux.HandleFunc("DELETE /api/groups/{id}", s.handleDeleteGroup)

	// 数据源
	mux.HandleFunc("GET /api/connections", s.handleListConnections)
	mux.HandleFunc("POST /api/connections", s.handleCreateConnection)
	mux.HandleFunc("PUT /api/connections/{id}", s.handleUpdateConnection)
	mux.HandleFunc("DELETE /api/connections/{id}", s.handleDeleteConnection)
	mux.HandleFunc("POST /api/connections/test", s.handleTestConnection)
	mux.HandleFunc("POST /api/connections/{id}/ping", s.handlePingConnection)

	// 数据库
	mux.HandleFunc("GET /api/connections/{id}/databases", s.handleListDatabases)
	mux.HandleFunc("POST /api/connections/{id}/databases", s.handleCreateDatabase)
	mux.HandleFunc("DELETE /api/connections/{id}/databases/{db}", s.handleDropDatabase)
	mux.HandleFunc("GET /api/connections/{id}/databases/{db}/info", s.handleDatabaseInfo)
	mux.HandleFunc("GET /api/connections/{id}/databases/{db}/objects", s.handleListObjects)

	// 数据表结构与 DDL
	mux.HandleFunc("GET /api/connections/{id}/databases/{db}/tables", s.handleListObjects)
	mux.HandleFunc("POST /api/connections/{id}/databases/{db}/tables", s.handleCreateTable)
	mux.HandleFunc("GET /api/connections/{id}/databases/{db}/tables/{table}/structure", s.handleTableStructure)
	mux.HandleFunc("POST /api/connections/{id}/databases/{db}/tables/{table}/alter", s.handleAlterTable)
	mux.HandleFunc("DELETE /api/connections/{id}/databases/{db}/tables/{table}", s.handleDropTable)

	// 数据记录 DML
	mux.HandleFunc("POST /api/connections/{id}/databases/{db}/tables/{table}/rows/query", s.handleQueryRows)
	mux.HandleFunc("POST /api/connections/{id}/databases/{db}/tables/{table}/rows", s.handleInsertRow)
	mux.HandleFunc("PUT /api/connections/{id}/databases/{db}/tables/{table}/rows", s.handleUpdateRow)
	mux.HandleFunc("DELETE /api/connections/{id}/databases/{db}/tables/{table}/rows", s.handleDeleteRows)
	mux.HandleFunc("POST /api/connections/{id}/databases/{db}/tables/{table}/rows/duplicate", s.handleDuplicateRow)
	mux.HandleFunc("POST /api/connections/{id}/databases/{db}/tables/{table}/rows/export", s.handleExportRows)

	// SQL 工作台
	mux.HandleFunc("POST /api/query", s.handleQuery)
	mux.HandleFunc("POST /api/query/cancel", s.handleCancelQuery)
	mux.HandleFunc("GET /api/history", s.handleHistory)
	mux.HandleFunc("DELETE /api/history", s.handleClearHistory)
	mux.HandleFunc("GET /api/favorites", s.handleFavorites)
	mux.HandleFunc("POST /api/favorites", s.handleAddFavorite)
	mux.HandleFunc("PUT /api/favorites/{id}", s.handleUpdateFavorite)
	mux.HandleFunc("DELETE /api/favorites/{id}", s.handleDeleteFavorite)

	// 本地 SQL 文件：保存 / 打开 / 直接执行（仅 .sql 文件）
	mux.HandleFunc("GET /api/files", s.handleListSQLFiles)
	mux.HandleFunc("POST /api/files/save", s.handleSaveSQLFile)
	mux.HandleFunc("GET /api/files/read", s.handleReadSQLFile)

	// Redis：命令执行与键浏览（与 SQL 工作台独立的查询接口）
	mux.HandleFunc("POST /api/redis/exec", s.handleRedisExec)
	mux.HandleFunc("GET /api/redis/keys", s.handleRedisKeys)
	mux.HandleFunc("GET /api/redis/key", s.handleRedisKey)
}

// handleStatic 提供嵌入的前端静态资源；index.html 会注入当前会话令牌。
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/")
	if p == "" || p == "index.html" {
		s.serveIndex(w, r)
		return
	}
	if !fs.ValidPath(p) {
		http.NotFound(w, r)
		return
	}
	f, err := s.web.Open(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || stat.IsDir() {
		http.NotFound(w, r)
		return
	}
	ct := mime.TypeByExtension(path.Ext(p))
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		_, _ = io.Copy(w, f)
		return
	}
	http.ServeContent(w, r, p, time.Time{}, rs)
}

func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) {
	raw, err := fs.ReadFile(s.web, "index.html")
	if err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("前端资源尚未构建。请在项目根目录执行构建脚本（scripts/build.sh）或使用已打包的可执行文件。"))
		return
	}
	html := strings.ReplaceAll(string(raw), "__APP_TOKEN__", s.token)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(html))
	}
}

type metaResp struct {
	Version string `json:"version"`
	Keyring bool   `json:"keyring"`
	Token   string `json:"token"`
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, metaResp{Version: s.version, Keyring: s.secrets.KeyringAvailable(), Token: s.token})
}

const (
	prefKeyPrefix   = "querynest." // 客户端界面偏好键前缀
	prefStorePrefix = "pref:"      // SQLite settings 表中界面偏好的存储前缀
)

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	prefs, err := s.store.SettingsWithPrefix(prefStorePrefix)
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"theme": s.store.Setting("theme"),
		"prefs": prefs,
	})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Theme string `json:"theme"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	if body.Theme != "" && body.Theme != "light" && body.Theme != "dark" {
		respondError(w, badRequest("主题只能是 light 或 dark"))
		return
	}
	if err := s.store.SetSetting("theme", body.Theme); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"theme": body.Theme})
}

// handlePutPrefs 保存或删除客户端界面偏好（按数据源等维度），值传 null 表示删除。
func (s *Server) handlePutPrefs(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Prefs map[string]*string `json:"prefs"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	// 先整体校验再写入，避免一批偏好中混入非法项时出现部分生效
	for k, v := range body.Prefs {
		if !strings.HasPrefix(k, prefKeyPrefix) || len(k) > 300 {
			respondError(w, badRequest("无效的界面偏好键"))
			return
		}
		if v != nil && len(*v) > 256*1024 {
			respondError(w, badRequest("界面偏好内容过大"))
			return
		}
	}
	for k, v := range body.Prefs {
		var err error
		if v == nil {
			err = s.store.DeleteSetting(prefStorePrefix + k)
		} else {
			err = s.store.SetSetting(prefStorePrefix+k, *v)
		}
		if err != nil {
			respondError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

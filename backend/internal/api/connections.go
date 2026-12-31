package api

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"querynest/internal/config"
	"querynest/internal/redisx"
	"querynest/internal/sqlx"
)

func reqCtx(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), d)
}

func modeRank(m string) int {
	switch m {
	case config.ModeReadonly:
		return 1
	case config.ModeNormal:
		return 2
	case config.ModeAdmin:
		return 3
	}
	return 0
}

// requireMode 在服务端强制数据源权限模式。未明确授权时按只读处理。
func requireMode(c config.Connection, min string) error {
	cur := c.AccessMode
	if cur == "" {
		cur = config.ModeReadonly
	}
	if modeRank(cur) < modeRank(min) {
		label := map[string]string{config.ModeReadonly: "只读模式", config.ModeNormal: "普通操作模式", config.ModeAdmin: "管理模式"}[cur]
		need := map[string]string{config.ModeReadonly: "只读模式", config.ModeNormal: "普通操作模式", config.ModeAdmin: "管理模式"}[min]
		return &httpError{status: http.StatusForbidden, code: "PERMISSION_DENIED", message: fmt.Sprintf("当前数据源为%s，该操作需要%s", label, need)}
	}
	return nil
}

// resolveConn 读取连接配置与已保存的密码。
func (s *Server) resolveConn(id string) (config.Connection, string, error) {
	c, ok := s.store.Connection(id)
	if !ok {
		return config.Connection{}, "", notFound("数据源不存在")
	}
	pwd, err := s.secrets.Get("conn:" + id)
	if err != nil {
		return config.Connection{}, "", &httpError{status: http.StatusInternalServerError, code: "SECRET_ERROR", message: "读取已保存的密码失败: " + err.Error()}
	}
	return c, pwd, nil
}

// openDB 返回数据源的连接池。
func (s *Server) openDB(c config.Connection, password string) (*sql.DB, error) {
	db, err := s.pool.Get(c, password)
	if err != nil {
		return nil, &httpError{status: http.StatusBadRequest, code: "CONNECT_ERROR", message: "连接配置无效: " + err.Error()}
	}
	return db, nil
}

type connectionInput struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	Host           string `json:"host"`
	Port           int    `json:"port"`
	User           string `json:"user"`
	Password       string `json:"password"`
	ClearPassword  bool   `json:"clearPassword"`
	Database       string `json:"database"`
	Charset        string `json:"charset"`
	ConnectTimeout int    `json:"connectTimeout"`
	AccessMode     string `json:"accessMode"`
	GroupID        string `json:"groupId"`
}

var charsetRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,40}$`)

func (in *connectionInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Type = strings.ToLower(strings.TrimSpace(in.Type))
	in.Host = strings.TrimSpace(in.Host)
	in.User = strings.TrimSpace(in.User)
	in.Database = strings.TrimSpace(in.Database)
	in.Charset = strings.TrimSpace(in.Charset)
	in.GroupID = strings.TrimSpace(in.GroupID)
	switch in.Type {
	case "":
		in.Type = config.EngineMysql
	case config.EngineMysql, config.EngineRedis:
	default:
		return badRequest("数据源类型只能是 mysql 或 redis")
	}
	if in.Host == "" {
		return badRequest("主机地址不能为空")
	}
	if strings.ContainsAny(in.Host, " \t\r\n/\\") {
		return badRequest("主机地址格式无效")
	}
	if in.Port == 0 {
		if in.Type == config.EngineRedis {
			in.Port = 6379
		} else {
			in.Port = 3306
		}
	}
	if in.Port < 1 || in.Port > 65535 {
		return badRequest("端口必须在 1-65535 之间")
	}
	if in.Name == "" {
		in.Name = fmt.Sprintf("%s:%d", in.Host, in.Port)
	}
	if len([]rune(in.Name)) > 60 {
		return badRequest("连接名称不能超过 60 个字符")
	}
	if in.ConnectTimeout == 0 {
		in.ConnectTimeout = 8
	}
	if in.ConnectTimeout < 1 || in.ConnectTimeout > 60 {
		return badRequest("连接超时必须在 1-60 秒之间")
	}
	switch in.AccessMode {
	case "":
		in.AccessMode = config.ModeReadonly
	case config.ModeReadonly, config.ModeNormal, config.ModeAdmin:
	default:
		return badRequest("操作权限只能是 readonly、normal 或 admin")
	}
	if in.Type == config.EngineRedis {
		// Redis 默认用户名为 default；留空表示仅用密码认证（旧版 AUTH password）。
		if len([]rune(in.User)) > 64 {
			return badRequest("用户名不能超过 64 个字符")
		}
		if in.Database == "" {
			in.Database = "0"
		}
		if _, err := parseRedisDBIndex(in.Database); err != nil {
			return badRequest("默认数据库序号无效：应为 0-63 的整数")
		}
		in.Charset = ""
		return nil
	}
	if in.User == "" {
		return badRequest("用户名不能为空")
	}
	if in.Charset == "" {
		in.Charset = "utf8mb4"
	}
	if !charsetRe.MatchString(in.Charset) {
		return badRequest("连接字符集格式无效")
	}
	if in.Database != "" {
		if err := sqlx.ValidateIdent(in.Database); err != nil {
			return badRequest("默认数据库名无效: " + err.Error())
		}
	}
	return nil
}

// parseRedisDBIndex 校验 Redis 逻辑库序号（默认 0-15，可通过配置扩展，这里允许 0-63）。
func parseRedisDBIndex(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 || n > 63 {
		return 0, fmt.Errorf("invalid db index")
	}
	return n, nil
}

func (s *Server) handleListConnections(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"connections": s.store.Connections()})
}

func (s *Server) handleCreateConnection(w http.ResponseWriter, r *http.Request) {
	var in connectionInput
	if err := decodeBody(r, &in); err != nil {
		respondError(w, err)
		return
	}
	if err := in.normalize(); err != nil {
		respondError(w, err)
		return
	}
	if err := s.validateGroupRef(config.GroupKindConnection, in.GroupID); err != nil {
		respondError(w, err)
		return
	}
	now := time.Now()
	c := config.Connection{
		ID:             config.NewID("conn"),
		Name:           in.Name,
		Type:           in.Type,
		Host:           in.Host,
		Port:           in.Port,
		User:           in.User,
		Database:       in.Database,
		Charset:        in.Charset,
		ConnectTimeout: in.ConnectTimeout,
		AccessMode:     in.AccessMode,
		GroupID:        in.GroupID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if in.Password != "" {
		if err := s.secrets.Set("conn:"+c.ID, in.Password); err != nil {
			respondError(w, &httpError{status: http.StatusInternalServerError, code: "SECRET_ERROR", message: "保存密码失败: " + err.Error()})
			return
		}
		c.HasPassword = true
	}
	if err := s.store.SaveConnection(c); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"connection": c})
}

func (s *Server) handleUpdateConnection(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	old, ok := s.store.Connection(id)
	if !ok {
		respondError(w, notFound("数据源不存在"))
		return
	}
	var in connectionInput
	if err := decodeBody(r, &in); err != nil {
		respondError(w, err)
		return
	}
	if err := in.normalize(); err != nil {
		respondError(w, err)
		return
	}
	if err := s.validateGroupRef(config.GroupKindConnection, in.GroupID); err != nil {
		respondError(w, err)
		return
	}
	c := old
	c.Name = in.Name
	c.Type = in.Type
	c.Host = in.Host
	c.Port = in.Port
	c.User = in.User
	c.Database = in.Database
	c.Charset = in.Charset
	c.ConnectTimeout = in.ConnectTimeout
	c.AccessMode = in.AccessMode
	c.GroupID = in.GroupID
	c.UpdatedAt = time.Now()
	if in.ClearPassword {
		if err := s.secrets.Delete("conn:" + id); err != nil {
			respondError(w, &httpError{status: http.StatusInternalServerError, code: "SECRET_ERROR", message: "清除密码失败: " + err.Error()})
			return
		}
		c.HasPassword = false
	} else if in.Password != "" {
		if err := s.secrets.Set("conn:"+id, in.Password); err != nil {
			respondError(w, &httpError{status: http.StatusInternalServerError, code: "SECRET_ERROR", message: "保存密码失败: " + err.Error()})
			return
		}
		c.HasPassword = true
	}
	if err := s.store.SaveConnection(c); err != nil {
		respondError(w, err)
		return
	}
	s.pool.Close(id)
	s.rpool.Close(id)
	writeJSON(w, http.StatusOK, map[string]any{"connection": c})
}

func (s *Server) handleDeleteConnection(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.store.Connection(id); !ok {
		respondError(w, notFound("数据源不存在"))
		return
	}
	s.pool.Close(id)
	s.rpool.Close(id)
	_ = s.secrets.Delete("conn:" + id)
	if err := s.store.DeleteConnection(id); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// testConnection 打开一次性连接并探测服务端版本（MySQL 执行 SELECT VERSION()，Redis 执行 PING + INFO）。
func testConnection(ctx context.Context, c config.Connection, password string) (version string, elapsed time.Duration, err error) {
	start := time.Now()
	if c.Type == config.EngineRedis {
		timeout := time.Duration(c.ConnectTimeout) * time.Second
		if timeout <= 0 {
			timeout = 8 * time.Second
		}
		v, _, err := redisx.ServerInfo(ctx, redisx.Config{Host: c.Host, Port: c.Port, Username: c.User, Password: password, Timeout: timeout})
		return v, time.Since(start), err
	}
	p := sqlx.NewPool()
	defer p.CloseAll()
	c.ID = "__test__"
	db, err := p.Get(c, password)
	if err != nil {
		return "", 0, err
	}
	if err := db.PingContext(ctx); err != nil {
		return "", 0, err
	}
	v, err := sqlx.Version(ctx, db)
	if err != nil {
		return "", 0, err
	}
	return v, time.Since(start), nil
}

func (s *Server) handleTestConnection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
		connectionInput
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	if err := body.normalize(); err != nil {
		respondError(w, err)
		return
	}
	password := body.Password
	if password == "" && body.ID != "" {
		if pwd, err := s.secrets.Get("conn:" + body.ID); err == nil {
			password = pwd
		}
	}
	c := config.Connection{
		Type:           body.Type,
		Host:           body.Host,
		Port:           body.Port,
		User:           body.User,
		Charset:        body.Charset,
		ConnectTimeout: body.ConnectTimeout,
	}
	ctx, cancel := reqCtx(r, 20*time.Second)
	defer cancel()
	version, elapsed, err := testConnection(ctx, c, password)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        false,
			"message":   friendlyConnError(c, err),
			"elapsedMs": elapsed.Milliseconds(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"version":   version,
		"message":   "连接成功",
		"elapsedMs": elapsed.Milliseconds(),
	})
}

func (s *Server) handlePingConnection(w http.ResponseWriter, r *http.Request) {
	c, pwd, err := s.resolveConn(r.PathValue("id"))
	if err != nil {
		respondError(w, err)
		return
	}
	ctx, cancel := reqCtx(r, 15*time.Second)
	defer cancel()
	version, elapsed, err := testConnection(ctx, c, pwd)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        false,
			"message":   friendlyConnError(c, err),
			"elapsedMs": elapsed.Milliseconds(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"version":   version,
		"message":   "连接正常",
		"elapsedMs": elapsed.Milliseconds(),
	})
}

func friendlyConnError(c config.Connection, err error) string {
	if c.Type == config.EngineRedis {
		return redisx.FriendlyError(err)
	}
	return sqlx.FriendlyError(err)
}

// connDB 是 MySQL 数据库级接口的通用解析步骤；Redis 数据源走独立的 Redis 接口。
func (s *Server) connDB(r *http.Request) (config.Connection, *sql.DB, error) {
	c, pwd, err := s.resolveConn(r.PathValue("id"))
	if err != nil {
		return c, nil, err
	}
	if c.Type == config.EngineRedis {
		return c, nil, badRequest("Redis 数据源不支持该操作，请使用 Redis 控制台或键浏览")
	}
	db, err := s.openDB(c, pwd)
	if err != nil {
		return c, nil, err
	}
	return c, db, nil
}

func (s *Server) handleListDatabases(w http.ResponseWriter, r *http.Request) {
	c, pwd, err := s.resolveConn(r.PathValue("id"))
	if err != nil {
		respondError(w, err)
		return
	}
	ctx, cancel := reqCtx(r, 20*time.Second)
	defer cancel()
	if c.Type == config.EngineRedis {
		version, dbCount, err := redisx.ServerInfo(ctx, redisConfig(c, pwd))
		if err != nil {
			writeError(w, http.StatusBadRequest, "CONNECT_ERROR", redisx.FriendlyError(err))
			return
		}
		dbs := make([]sqlx.Database, 0, dbCount)
		for i := 0; i < dbCount; i++ {
			dbs = append(dbs, sqlx.Database{Name: strconv.Itoa(i)})
		}
		writeJSON(w, http.StatusOK, map[string]any{"version": version, "databases": dbs})
		return
	}
	_, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	version, err := sqlx.Version(ctx, db)
	if err != nil {
		respondError(w, err)
		return
	}
	dbs, err := sqlx.ListDatabases(ctx, db)
	if err != nil {
		respondError(w, err)
		return
	}
	for i := range dbs {
		dbs[i].System = systemDatabases[strings.ToLower(dbs[i].Name)]
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": version, "databases": dbs})
}

func (s *Server) handleCreateDatabase(w http.ResponseWriter, r *http.Request) {
	c, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	if err := requireMode(c, config.ModeAdmin); err != nil {
		respondError(w, err)
		return
	}
	var body struct {
		Name      string `json:"name"`
		Charset   string `json:"charset"`
		Collation string `json:"collation"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Charset = strings.TrimSpace(body.Charset)
	body.Collation = strings.TrimSpace(body.Collation)
	if err := sqlx.ValidateIdent(body.Name); err != nil {
		respondError(w, badRequest("数据库名无效: "+err.Error()))
		return
	}
	q := "CREATE DATABASE " + sqlx.QuoteIdent(body.Name)
	if body.Charset != "" {
		if !charsetRe.MatchString(body.Charset) {
			respondError(w, badRequest("字符集格式无效"))
			return
		}
		q += " CHARACTER SET " + body.Charset
	}
	if body.Collation != "" {
		if !charsetRe.MatchString(body.Collation) {
			respondError(w, badRequest("排序规则格式无效"))
			return
		}
		q += " COLLATE " + body.Collation
	}
	ctx, cancel := reqCtx(r, 30*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, q); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sql": q})
}

var systemDatabases = map[string]bool{
	"mysql": true, "information_schema": true, "performance_schema": true, "sys": true,
}

func (s *Server) handleDropDatabase(w http.ResponseWriter, r *http.Request) {
	c, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	if err := requireMode(c, config.ModeAdmin); err != nil {
		respondError(w, err)
		return
	}
	name := r.PathValue("db")
	if err := sqlx.ValidateIdent(name); err != nil {
		respondError(w, badRequest("数据库名无效"))
		return
	}
	if systemDatabases[strings.ToLower(name)] {
		respondError(w, badRequest("禁止删除系统数据库 "+name))
		return
	}
	if r.URL.Query().Get("confirm") != name {
		respondError(w, badRequest("删除数据库需要二次确认：confirm 参数必须与数据库名完全一致"))
		return
	}
	ctx, cancel := reqCtx(r, 30*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, "DROP DATABASE "+sqlx.QuoteIdent(name)); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDatabaseInfo(w http.ResponseWriter, r *http.Request) {
	_, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	name := r.PathValue("db")
	if err := sqlx.ValidateIdent(name); err != nil {
		respondError(w, badRequest("数据库名无效"))
		return
	}
	ctx, cancel := reqCtx(r, 20*time.Second)
	defer cancel()
	dbs, err := sqlx.ListDatabases(ctx, db)
	if err != nil {
		respondError(w, err)
		return
	}
	var found *sqlx.Database
	for i := range dbs {
		if dbs[i].Name == name {
			found = &dbs[i]
			break
		}
	}
	if found == nil {
		respondError(w, notFound("数据库不存在: "+name))
		return
	}
	ddl, err := sqlx.DatabaseDDL(ctx, db, name)
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"info": found, "ddl": ddl})
}

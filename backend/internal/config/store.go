// Package config 负责数据源、分组、SQL 历史与收藏、应用设置的本地持久化。
// 存储介质为本地 SQLite 文件（querynest.db，纯 Go 驱动，无需 CGO），密码仍由
// secret 包保存在系统凭据库或本地 AES 加密文件中，不会写入此数据库。
package config

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const (
	ModeReadonly = "readonly"
	ModeNormal   = "normal"
	ModeAdmin    = "admin"

	// EngineMysql 是 MySQL / MariaDB 数据源；EngineRedis 是 Redis 数据源。
	EngineMysql = "mysql"
	EngineRedis = "redis"

	// GroupKindConnection 是数据源分组；GroupKindQuery 是 SQL 收藏分组。
	GroupKindConnection = "connection"
	GroupKindQuery      = "query"

	maxHistory = 200

	// legacyImportKey 记录旧版 config.json 是否已迁移到 SQLite。
	legacyImportKey = "__legacy_json_imported__"
)

// Connection 是一个数据源的非敏感配置。密码绝不写入此结构。
type Connection struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Type           string    `json:"type"` // mysql（默认）/ redis
	Host           string    `json:"host"`
	Port           int       `json:"port"`
	User           string    `json:"user"`
	Database       string    `json:"database,omitempty"`
	Charset        string    `json:"charset,omitempty"`
	ConnectTimeout int       `json:"connectTimeout,omitempty"` // 秒
	AccessMode     string    `json:"accessMode"`
	GroupID        string    `json:"groupId,omitempty"`
	HasPassword    bool      `json:"hasPassword"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// Group 是数据源或 SQL 收藏的分组。Kind 取 GroupKindConnection / GroupKindQuery。
type Group struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	SortOrder int       `json:"sortOrder"`
	CreatedAt time.Time `json:"createdAt"`
}

// HistoryItem 是一次 SQL 工作台执行的记录。
type HistoryItem struct {
	ID           string    `json:"id"`
	ConnectionID string    `json:"connectionId"`
	Database     string    `json:"database"`
	SQL          string    `json:"sql"`
	Success      bool      `json:"success"`
	ElapsedMs    int64     `json:"elapsedMs"`
	ExecutedAt   time.Time `json:"executedAt"`
}

// Favorite 是收藏的 SQL。Title 为空时前端显示 SQL 首行。
type Favorite struct {
	ID           string    `json:"id"`
	ConnectionID string    `json:"connectionId,omitempty"`
	Database     string    `json:"database,omitempty"`
	GroupID      string    `json:"groupId,omitempty"`
	Title        string    `json:"title,omitempty"`
	SQL          string    `json:"sql"`
	CreatedAt    time.Time `json:"createdAt"`
}

// SQLFile 是保存在本地 SQLite 的 SQL 查询文件（SQL 文件库），Folder 为空表示未分组。
// Content 只在读取详情时返回。
type SQLFile struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Folder    string    `json:"folder"`
	Content   string    `json:"content,omitempty"`
	Size      int       `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

var (
	// ErrSQLFileNameTaken 表示 SQL 文件库中已存在同名文件（忽略大小写）。
	ErrSQLFileNameTaken = errors.New("已存在同名 SQL 文件")
	// ErrSQLFileNotFound 表示指定 SQL 文件不存在。
	ErrSQLFileNotFound = errors.New("SQL 文件不存在")
	// ErrSQLFolderTaken 表示目标文件夹已存在（忽略大小写）。
	ErrSQLFolderTaken = errors.New("已存在同名文件夹")
	// ErrSQLFolderNotFound 表示指定文件夹为空（没有任何 SQL 文件）。
	ErrSQLFolderNotFound = errors.New("文件夹不存在")
)

// Store 是并发安全的本机配置存储（SQLite）。
type Store struct {
	mu sync.Mutex
	db *sql.DB
}

// NewID 生成一个随机短 ID。
func NewID(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + "_" + hex.EncodeToString(b)
}

const schema = `
CREATE TABLE IF NOT EXISTS connections (
  id              TEXT PRIMARY KEY,
  name            TEXT NOT NULL,
  engine          TEXT NOT NULL DEFAULT 'mysql',
  host            TEXT NOT NULL,
  port            INTEGER NOT NULL,
  user            TEXT NOT NULL,
  database_name   TEXT NOT NULL DEFAULT '',
  charset         TEXT NOT NULL DEFAULT '',
  connect_timeout INTEGER NOT NULL DEFAULT 0,
  access_mode     TEXT NOT NULL DEFAULT 'readonly',
  group_id        TEXT NOT NULL DEFAULT '',
  has_password    INTEGER NOT NULL DEFAULT 0,
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS groups (
  id         TEXT PRIMARY KEY,
  kind       TEXT NOT NULL,
  name       TEXT NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  UNIQUE (kind, name)
);
CREATE TABLE IF NOT EXISTS history (
  id            TEXT PRIMARY KEY,
  connection_id TEXT NOT NULL DEFAULT '',
  database_name TEXT NOT NULL DEFAULT '',
  sql_text      TEXT NOT NULL,
  success       INTEGER NOT NULL DEFAULT 0,
  elapsed_ms    INTEGER NOT NULL DEFAULT 0,
  executed_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_history_time ON history (executed_at DESC);
CREATE TABLE IF NOT EXISTS favorites (
  id            TEXT PRIMARY KEY,
  connection_id TEXT NOT NULL DEFAULT '',
  database_name TEXT NOT NULL DEFAULT '',
  group_id      TEXT NOT NULL DEFAULT '',
  title         TEXT NOT NULL DEFAULT '',
  sql_text      TEXT NOT NULL,
  created_at    TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sql_files (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  folder     TEXT NOT NULL DEFAULT '',
  content    TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_sql_files_name ON sql_files (name COLLATE NOCASE);
`

// tableHasColumn 检查表是否包含指定列（表名与列名均为代码内常量）。
func tableHasColumn(db *sql.DB, table, col string) (bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == col {
			return true, nil
		}
	}
	return false, rows.Err()
}

// migrateColumns 为旧版本数据库补齐新增列（CREATE TABLE IF NOT EXISTS 不会修改已存在的表）。
func migrateColumns(db *sql.DB) error {
	hasEngine, err := tableHasColumn(db, "connections", "engine")
	if err != nil {
		return err
	}
	if !hasEngine {
		if _, err := db.Exec(`ALTER TABLE connections ADD COLUMN engine TEXT NOT NULL DEFAULT 'mysql'`); err != nil {
			return err
		}
	}
	hasFolder, err := tableHasColumn(db, "sql_files", "folder")
	if err != nil {
		return err
	}
	if !hasFolder {
		if _, err := db.Exec(`ALTER TABLE sql_files ADD COLUMN folder TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	return nil
}

// Open 打开（或初始化）配置目录下的 SQLite 数据库 querynest.db。
// 如果目录中存在旧版 config.json 且尚未迁移，会自动导入一次并保留原文件为 config.json.migrated。
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "querynest.db")
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite 单写者模型，与 Store.mu 配合使用单连接即可，避免锁竞争。
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("打开本地数据库失败: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化本地数据库失败: %w", err)
	}
	if err := migrateColumns(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("升级本地数据库失败: %w", err)
	}
	s := &Store{db: db}
	if err := s.importLegacyJSON(dir); err != nil {
		db.Close()
		return nil, err
	}
	// 数据库与 WAL 日志都只允许当前用户读写。
	for _, f := range []string{path, path + "-wal", path + "-shm"} {
		_ = os.Chmod(f, 0o600)
	}
	return s, nil
}

// Close 关闭本地数据库。
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		t = time.Now()
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(v string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return time.Time{}
	}
	return t
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---------- 数据源 ----------

func scanConnections(rows *sql.Rows) ([]Connection, error) {
	defer rows.Close()
	out := make([]Connection, 0, 8)
	for rows.Next() {
		var c Connection
		var hasPwd int
		var created, updated string
		if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.Host, &c.Port, &c.User, &c.Database, &c.Charset,
			&c.ConnectTimeout, &c.AccessMode, &c.GroupID, &hasPwd, &created, &updated); err != nil {
			return nil, err
		}
		c.HasPassword = hasPwd != 0
		c.CreatedAt = parseTime(created)
		c.UpdatedAt = parseTime(updated)
		out = append(out, c)
	}
	return out, rows.Err()
}

const connCols = `id, name, engine, host, port, user, database_name, charset, connect_timeout, access_mode, group_id, has_password, created_at, updated_at`

func (s *Store) Connections() []Connection {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT ` + connCols + ` FROM connections ORDER BY created_at ASC, rowid ASC`)
	if err != nil {
		return []Connection{}
	}
	out, err := scanConnections(rows)
	if err != nil {
		return []Connection{}
	}
	return out
}

func (s *Store) Connection(id string) (Connection, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT `+connCols+` FROM connections WHERE id = ?`, id)
	if err != nil {
		return Connection{}, false
	}
	list, err := scanConnections(rows)
	if err != nil || len(list) == 0 {
		return Connection{}, false
	}
	return list[0], true
}

// SaveConnection 新增或更新数据源。
func (s *Store) SaveConnection(c Connection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`INSERT INTO connections (`+connCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, engine=excluded.engine, host=excluded.host, port=excluded.port, user=excluded.user,
			database_name=excluded.database_name, charset=excluded.charset,
			connect_timeout=excluded.connect_timeout, access_mode=excluded.access_mode,
			group_id=excluded.group_id, has_password=excluded.has_password, updated_at=excluded.updated_at`,
		c.ID, c.Name, c.Type, c.Host, c.Port, c.User, c.Database, c.Charset, c.ConnectTimeout,
		c.AccessMode, c.GroupID, boolInt(c.HasPassword), fmtTime(c.CreatedAt), fmtTime(c.UpdatedAt))
	return err
}

// DeleteConnection 删除数据源，并解除其历史/收藏关联（收藏保留为未分组）。
func (s *Store) DeleteConnection(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM connections WHERE id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE favorites SET connection_id = '' WHERE connection_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- 分组（数据源分组 / SQL 收藏分组） ----------

func scanGroups(rows *sql.Rows) ([]Group, error) {
	defer rows.Close()
	out := make([]Group, 0, 8)
	for rows.Next() {
		var g Group
		var created string
		if err := rows.Scan(&g.ID, &g.Kind, &g.Name, &g.SortOrder, &created); err != nil {
			return nil, err
		}
		g.CreatedAt = parseTime(created)
		out = append(out, g)
	}
	return out, rows.Err()
}

// Groups 返回某一种类的全部分组；kind 为空时返回全部。
func (s *Store) Groups(kind string) []Group {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows *sql.Rows
	var err error
	if kind == "" {
		rows, err = s.db.Query(`SELECT id, kind, name, sort_order, created_at FROM groups ORDER BY kind, sort_order ASC, created_at ASC, rowid ASC`)
	} else {
		rows, err = s.db.Query(`SELECT id, kind, name, sort_order, created_at FROM groups WHERE kind = ? ORDER BY sort_order ASC, created_at ASC, rowid ASC`, kind)
	}
	if err != nil {
		return []Group{}
	}
	out, err := scanGroups(rows)
	if err != nil {
		return []Group{}
	}
	return out
}

func (s *Store) Group(id string) (Group, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, kind, name, sort_order, created_at FROM groups WHERE id = ?`, id)
	if err != nil {
		return Group{}, false
	}
	list, err := scanGroups(rows)
	if err != nil || len(list) == 0 {
		return Group{}, false
	}
	return list[0], true
}

// SaveGroup 新增或重命名分组。
func (s *Store) SaveGroup(g Group) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`INSERT INTO groups (id, kind, name, sort_order, created_at) VALUES (?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, sort_order=excluded.sort_order`,
		g.ID, g.Kind, g.Name, g.SortOrder, fmtTime(g.CreatedAt))
	return err
}

// DeleteGroup 删除分组，组内数据源与收藏变为未分组，不会被删除。
func (s *Store) DeleteGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE connections SET group_id = '' WHERE group_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE favorites SET group_id = '' WHERE group_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM groups WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- 执行历史 ----------

func (s *Store) AddHistory(h HistoryItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO history (id, connection_id, database_name, sql_text, success, elapsed_ms, executed_at) VALUES (?,?,?,?,?,?,?)`,
		h.ID, h.ConnectionID, h.Database, h.SQL, boolInt(h.Success), h.ElapsedMs, fmtTime(h.ExecutedAt)); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM history WHERE id NOT IN (
		SELECT id FROM history ORDER BY executed_at DESC, rowid DESC LIMIT ?)`, maxHistory); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) History() []HistoryItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, connection_id, database_name, sql_text, success, elapsed_ms, executed_at FROM history ORDER BY executed_at DESC, rowid DESC`)
	if err != nil {
		return []HistoryItem{}
	}
	defer rows.Close()
	out := make([]HistoryItem, 0, 32)
	for rows.Next() {
		var h HistoryItem
		var ok int
		var at string
		if err := rows.Scan(&h.ID, &h.ConnectionID, &h.Database, &h.SQL, &ok, &h.ElapsedMs, &at); err != nil {
			return []HistoryItem{}
		}
		h.Success = ok != 0
		h.ExecutedAt = parseTime(at)
		out = append(out, h)
	}
	return out
}

func (s *Store) ClearHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM history`)
	return err
}

// ---------- SQL 收藏 ----------

const favCols = `id, connection_id, database_name, group_id, title, sql_text, created_at`

func scanFavorites(rows *sql.Rows) ([]Favorite, error) {
	defer rows.Close()
	out := make([]Favorite, 0, 8)
	for rows.Next() {
		var f Favorite
		var created string
		if err := rows.Scan(&f.ID, &f.ConnectionID, &f.Database, &f.GroupID, &f.Title, &f.SQL, &created); err != nil {
			return nil, err
		}
		f.CreatedAt = parseTime(created)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) Favorites() []Favorite {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT ` + favCols + ` FROM favorites ORDER BY created_at DESC, rowid DESC`)
	if err != nil {
		return []Favorite{}
	}
	out, err := scanFavorites(rows)
	if err != nil {
		return []Favorite{}
	}
	return out
}

func (s *Store) Favorite(id string) (Favorite, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT `+favCols+` FROM favorites WHERE id = ?`, id)
	if err != nil {
		return Favorite{}, false
	}
	list, err := scanFavorites(rows)
	if err != nil || len(list) == 0 {
		return Favorite{}, false
	}
	return list[0], true
}

func (s *Store) AddFavorite(f Favorite) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`INSERT INTO favorites (`+favCols+`) VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			connection_id=excluded.connection_id, database_name=excluded.database_name,
			group_id=excluded.group_id, title=excluded.title, sql_text=excluded.sql_text`,
		f.ID, f.ConnectionID, f.Database, f.GroupID, f.Title, f.SQL, fmtTime(f.CreatedAt))
	return err
}

func (s *Store) DeleteFavorite(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM favorites WHERE id = ?`, id)
	return err
}

// ---------- SQL 文件库 ----------

// sqlFileTaken 在已持有 s.mu 时检查文件名是否已被其他记录占用（忽略大小写）。
func (s *Store) sqlFileTaken(name, excludeID string) (bool, error) {
	var one int
	err := s.db.QueryRow(`SELECT 1 FROM sql_files WHERE name = ? COLLATE NOCASE AND id <> ?`, name, excludeID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// SQLFiles 按更新时间倒序返回文件库中的全部 SQL 文件元信息（不含内容）。
func (s *Store) SQLFiles() []SQLFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, name, folder, length(content), created_at, updated_at FROM sql_files ORDER BY updated_at DESC, rowid DESC`)
	if err != nil {
		return []SQLFile{}
	}
	defer rows.Close()
	out := make([]SQLFile, 0, 8)
	for rows.Next() {
		var f SQLFile
		var created, updated string
		if err := rows.Scan(&f.ID, &f.Name, &f.Folder, &f.Size, &created, &updated); err != nil {
			return []SQLFile{}
		}
		f.CreatedAt = parseTime(created)
		f.UpdatedAt = parseTime(updated)
		out = append(out, f)
	}
	if rows.Err() != nil {
		return []SQLFile{}
	}
	return out
}

// SQLFile 读取指定 SQL 文件的完整内容（含 Content 与 Size）。
func (s *Store) SQLFile(id string) (SQLFile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var f SQLFile
	var created, updated string
	err := s.db.QueryRow(`SELECT id, name, folder, content, created_at, updated_at FROM sql_files WHERE id = ?`, id).
		Scan(&f.ID, &f.Name, &f.Folder, &f.Content, &created, &updated)
	if err != nil {
		return SQLFile{}, false
	}
	f.Size = len(f.Content)
	f.CreatedAt = parseTime(created)
	f.UpdatedAt = parseTime(updated)
	return f, true
}

// CreateSQLFile 新建 SQL 文件；文件名忽略大小写唯一，冲突返回 ErrSQLFileNameTaken。
func (s *Store) CreateSQLFile(f *SQLFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken, err := s.sqlFileTaken(f.Name, "")
	if err != nil {
		return err
	}
	if taken {
		return ErrSQLFileNameTaken
	}
	_, err = s.db.Exec(`INSERT INTO sql_files (id, name, folder, content, created_at, updated_at) VALUES (?,?,?,?,?,?)`,
		f.ID, f.Name, f.Folder, f.Content, fmtTime(f.CreatedAt), fmtTime(f.UpdatedAt))
	if err != nil && strings.Contains(strings.ToUpper(err.Error()), "UNIQUE") {
		return ErrSQLFileNameTaken
	}
	return err
}

// UpdateSQLFile 更新 SQL 文件的名称与内容；文件不存在返回 ErrSQLFileNotFound，重名返回 ErrSQLFileNameTaken。
func (s *Store) UpdateSQLFile(f SQLFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken, err := s.sqlFileTaken(f.Name, f.ID)
	if err != nil {
		return err
	}
	if taken {
		return ErrSQLFileNameTaken
	}
	res, err := s.db.Exec(`UPDATE sql_files SET name = ?, folder = ?, content = ?, updated_at = ? WHERE id = ?`,
		f.Name, f.Folder, f.Content, fmtTime(f.UpdatedAt), f.ID)
	if err != nil {
		if strings.Contains(strings.ToUpper(err.Error()), "UNIQUE") {
			return ErrSQLFileNameTaken
		}
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrSQLFileNotFound
	}
	return nil
}

// RenameSQLFolder 把文件夹及其下全部文件改名为 name（忽略大小写唯一）；目标文件夹已存在返回 ErrSQLFolderTaken。
func (s *Store) RenameSQLFolder(oldName, name string, now time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var one int
	if err := s.db.QueryRow(`SELECT 1 FROM sql_files WHERE folder = ? LIMIT 1`, oldName).Scan(&one); errors.Is(err, sql.ErrNoRows) {
		return 0, ErrSQLFolderNotFound
	} else if err != nil {
		return 0, err
	}
	var dup int
	err := s.db.QueryRow(`SELECT 1 FROM sql_files WHERE folder = ? COLLATE NOCASE AND folder <> ? LIMIT 1`, name, oldName).Scan(&dup)
	if err == nil {
		return 0, ErrSQLFolderTaken
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := s.db.Exec(`UPDATE sql_files SET folder = ?, updated_at = ? WHERE folder = ?`, name, fmtTime(now), oldName)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteSQLFolder 删除文件夹并把其中的文件移回未分组（folder=”）；文件夹不存在返回 ErrSQLFolderNotFound。
func (s *Store) DeleteSQLFolder(name string, now time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`UPDATE sql_files SET folder = '', updated_at = ? WHERE folder = ?`, fmtTime(now), name)
	if err != nil {
		return 0, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if affected == 0 {
		return 0, ErrSQLFolderNotFound
	}
	return affected, nil
}

// ---------- 设置 ----------

func (s *Store) Setting(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var v string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v); err != nil {
		return ""
	}
	return v
}

func (s *Store) SetSetting(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Store) DeleteSetting(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM settings WHERE key = ?`, key)
	return err
}

// SettingsWithPrefix 返回所有指定前缀的设置，键名去掉前缀。
func (s *Store) SettingsWithPrefix(prefix string) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT key, value FROM settings WHERE key LIKE ?`, prefix+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[strings.TrimPrefix(k, prefix)] = v
	}
	return out, rows.Err()
}

// ---------- 旧版 JSON 配置迁移 ----------

type legacyData struct {
	Connections []Connection      `json:"connections"`
	History     []HistoryItem     `json:"history"`
	Favorites   []Favorite        `json:"favorites"`
	Settings    map[string]string `json:"settings"`
}

func (s *Store) importLegacyJSON(dir string) error {
	legacyPath := filepath.Join(dir, "config.json")
	if s.Setting(legacyImportKey) != "" {
		return nil
	}
	raw, err := os.ReadFile(legacyPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var legacy legacyData
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return errors.Join(errors.New("旧版配置文件损坏: "+legacyPath), err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range legacy.Connections {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO connections (`+connCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			c.ID, c.Name, EngineMysql, c.Host, c.Port, c.User, c.Database, c.Charset, c.ConnectTimeout,
			c.AccessMode, "", boolInt(c.HasPassword), fmtTime(c.CreatedAt), fmtTime(c.UpdatedAt)); err != nil {
			return err
		}
	}
	for i := len(legacy.History) - 1; i >= 0; i-- {
		h := legacy.History[i]
		if _, err := tx.Exec(`INSERT OR IGNORE INTO history (id, connection_id, database_name, sql_text, success, elapsed_ms, executed_at) VALUES (?,?,?,?,?,?,?)`,
			h.ID, h.ConnectionID, h.Database, h.SQL, boolInt(h.Success), h.ElapsedMs, fmtTime(h.ExecutedAt)); err != nil {
			return err
		}
	}
	for i := len(legacy.Favorites) - 1; i >= 0; i-- {
		f := legacy.Favorites[i]
		if _, err := tx.Exec(`INSERT OR IGNORE INTO favorites (`+favCols+`) VALUES (?,?,?,?,?,?,?)`,
			f.ID, f.ConnectionID, f.Database, "", f.Title, f.SQL, fmtTime(f.CreatedAt)); err != nil {
			return err
		}
	}
	for k, v := range legacy.Settings {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, k, v); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, legacyImportKey, fmtTime(time.Now())); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// 保留原文件备份，避免升级后数据丢失。
	_ = os.Rename(legacyPath, legacyPath+".migrated")
	return nil
}

// NormalizeGroupName 清理并校验分组名称。
func NormalizeGroupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("分组名称不能为空")
	}
	if len([]rune(name)) > 40 {
		return "", errors.New("分组名称不能超过 40 个字符")
	}
	if strings.ContainsAny(name, "\n\r\t") {
		return "", errors.New("分组名称不能包含控制字符")
	}
	return name, nil
}

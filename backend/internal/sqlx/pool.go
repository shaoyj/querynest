// Package sqlx 封装数据库连接池、元数据查询、SQL 执行以及表数据/结构的读写。
package sqlx

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/go-sql-driver/mysql"

	"querynest/internal/config"
)

// Pool 按数据源缓存 *sql.DB，避免频繁创建/销毁连接。
type Pool struct {
	mu      sync.Mutex
	entries map[string]*entry
}

type entry struct {
	db  *sql.DB
	dsn string
}

func NewPool() *Pool {
	return &Pool{entries: map[string]*entry{}}
}

func dsnFor(c config.Connection, password string) string {
	cfg := mysql.NewConfig()
	cfg.User = c.User
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	// 不把 DBName 写进 DSN：会话通过每条连接前执行 USE 切换，避免库被删除/改名后无法重连。
	charset := c.Charset
	if charset == "" {
		charset = "utf8mb4"
	}
	cfg.Params = map[string]string{"charset": charset}
	timeout := time.Duration(c.ConnectTimeout) * time.Second
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	cfg.Timeout = timeout
	cfg.ReadTimeout = 0
	cfg.WriteTimeout = 0
	cfg.ClientFoundRows = true // UPDATE 的 RowsAffected 返回匹配行数，便于「无主键表」校验
	cfg.MultiStatements = false
	cfg.AllowNativePasswords = true
	cfg.InterpolateParams = false
	return cfg.FormatDSN()
}

// Get 返回数据源对应的连接池；配置变化（DSN 变化）时自动重建。
func (p *Pool) Get(c config.Connection, password string) (*sql.DB, error) {
	if strings.TrimSpace(c.Host) == "" || c.Port <= 0 || c.Port > 65535 {
		return nil, errors.New("主机或端口配置无效")
	}
	dsn := dsnFor(c, password)
	p.mu.Lock()
	defer p.mu.Unlock()
	if e, ok := p.entries[c.ID]; ok {
		if e.dsn == dsn {
			return e.db, nil
		}
		_ = e.db.Close()
		delete(p.entries, c.ID)
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(2 * time.Minute)
	p.entries[c.ID] = &entry{db: db, dsn: dsn}
	return db, nil
}

// Close 关闭并移除指定数据源的连接池。
func (p *Pool) Close(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e, ok := p.entries[id]; ok {
		_ = e.db.Close()
		delete(p.entries, id)
	}
}

// CloseAll 关闭全部连接池。
func (p *Pool) CloseAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, e := range p.entries {
		_ = e.db.Close()
		delete(p.entries, id)
	}
}

// QuoteIdent 用反引号包裹标识符。
func QuoteIdent(s string) string {
	return "`" + strings.ReplaceAll(s, "`", "``") + "`"
}

// ValidateIdent 校验标识符（库名/表名/列名/索引名）。
func ValidateIdent(s string) error {
	if s == "" {
		return errors.New("名称不能为空")
	}
	if len([]rune(s)) > 64 {
		return errors.New("名称长度不能超过 64 个字符")
	}
	if strings.TrimSpace(s) != s {
		return errors.New("名称首尾不能有空白")
	}
	for _, r := range s {
		if r == 0 || r == '/' || r == '\\' || r == '.' || unicode.IsControl(r) {
			return fmt.Errorf("名称包含非法字符 %q", r)
		}
	}
	return nil
}

// ValidateType 校验列类型字符串，只允许安全字符，防止 DDL 拼接注入。
func ValidateType(t string) error {
	if t == "" {
		return errors.New("列类型不能为空")
	}
	if len(t) > 120 {
		return errors.New("列类型过长")
	}
	if !(t[0] >= 'a' && t[0] <= 'z' || t[0] >= 'A' && t[0] <= 'Z') {
		return errors.New("列类型格式无效")
	}
	for _, r := range t {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			r == '(' || r == ')' || r == ',' || r == ' ' || r == '_' || r == '\'' || r == '-'
		if !ok {
			return errors.New("列类型包含非法字符")
		}
	}
	return nil
}

// QuoteString 转义 SQL 字符串字面量（用于 DDL 中 COMMENT / DEFAULT 值）。
func QuoteString(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		switch r {
		case '\'':
			b.WriteString("''")
		case '\\':
			b.WriteString(`\\`)
		case 0:
			// NUL 不允许进入 DDL 文本
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// FriendlyError 把驱动错误转换为可读信息（不泄露连接字符串/密码）。
func FriendlyError(err error) string {
	if err == nil {
		return ""
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		return fmt.Sprintf("MySQL 错误 %d: %s", me.Number, me.Message)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "操作超时，已取消"
	}
	if errors.Is(err, context.Canceled) {
		return "查询已取消"
	}
	return err.Error()
}

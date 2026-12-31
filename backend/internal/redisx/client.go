package redisx

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxIdlePerDB    = 4
	defaultDialWait = 8 * time.Second
	defaultCmdWait  = 30 * time.Second
)

// Config 是一个 Redis 数据源的连接参数（密码仅在内存中使用，不写日志）。
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	Timeout  time.Duration
}

func (c Config) addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func (c Config) sig() string {
	sum := sha256.Sum256([]byte(c.Password))
	return c.addr() + "|" + c.Username + "|" + hex.EncodeToString(sum[:8]) + "|" + c.Timeout.String()
}

// ServerError 表示 Redis 服务端返回的协议级错误（如 ERR / WRONGTYPE / NOAUTH）。
type ServerError struct {
	Message string
}

func (e *ServerError) Error() string { return e.Message }

// FriendlyError 把网络层/协议层错误转为可读信息，不泄露密码。
func FriendlyError(err error) string {
	if err == nil {
		return ""
	}
	var se *ServerError
	if errors.As(err, &se) {
		return se.Message
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "操作超时，已取消"
	}
	if errors.Is(err, context.Canceled) {
		return "查询已取消"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "Redis 操作超时，已取消"
	}
	var oe *net.OpError
	if errors.As(err, &oe) {
		return "无法连接 Redis 服务: " + oe.Err.Error()
	}
	return err.Error()
}

// rconn 是一条已认证的 Redis TCP 连接。
type rconn struct {
	nc net.Conn
	br *bufio.Reader
	bw *bufio.Writer
}

func (c *rconn) exec(args [][]byte) (Reply, error) {
	if err := writeCommand(c.bw, args); err != nil {
		return Reply{}, err
	}
	return readReply(c.br)
}

func (c *rconn) pipeline(cmds [][][]byte) ([]Reply, error) {
	for _, args := range cmds {
		if err := writeCommand(c.bw, args); err != nil {
			return nil, err
		}
	}
	out := make([]Reply, 0, len(cmds))
	for range cmds {
		rep, err := readReply(c.br)
		if err != nil {
			return nil, err
		}
		out = append(out, rep)
	}
	return out, nil
}

func dialRedis(ctx context.Context, cfg Config) (*rconn, error) {
	if cfg.Username != "" && !strings.EqualFold(cfg.Username, "default") && cfg.Password == "" {
		return nil, &ServerError{Message: "使用指定用户名连接 Redis 时需要填写密码"}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultDialWait
	}
	d := net.Dialer{Timeout: timeout}
	nc, err := d.DialContext(ctx, "tcp", cfg.addr())
	if err != nil {
		return nil, err
	}
	rc := &rconn{nc: nc, br: bufio.NewReaderSize(nc, 32<<10), bw: bufio.NewWriterSize(nc, 8<<10)}
	ok := false
	defer func() {
		if !ok {
			nc.Close()
		}
	}()
	deadline := time.Now().Add(timeout)
	if dl, has := ctx.Deadline(); has && dl.Before(deadline) {
		deadline = dl
	}
	_ = nc.SetDeadline(deadline)
	if cfg.Password != "" {
		var args [][]byte
		if cfg.Username != "" && !strings.EqualFold(cfg.Username, "default") {
			args = [][]byte{[]byte("AUTH"), []byte(cfg.Username), []byte(cfg.Password)}
		} else {
			args = [][]byte{[]byte("AUTH"), []byte(cfg.Password)}
		}
		rep, err := rc.exec(args)
		if err != nil {
			return nil, err
		}
		if rep.Type == "error" {
			return nil, &ServerError{Message: rep.Text}
		}
	}
	ok = true
	return rc, nil
}

// Pool 按数据源缓存空闲 Redis 连接；配置变化或关闭时自动丢弃旧连接。
type Pool struct {
	mu      sync.Mutex
	entries map[string]*entry
}

type entry struct {
	sig  string
	gen  int
	idle map[int][]*rconn // 逻辑库序号 -> 空闲连接栈
}

// NewPool 创建空的 Redis 连接池。
func NewPool() *Pool {
	return &Pool{entries: map[string]*entry{}}
}

func (p *Pool) checkout(ctx context.Context, connID string, cfg Config, db int) (rc *rconn, gen int, reused bool, err error) {
	sig := cfg.sig()
	p.mu.Lock()
	e := p.entries[connID]
	if e == nil || e.sig != sig {
		if e != nil {
			for _, list := range e.idle {
				for _, old := range list {
					_ = old.nc.Close()
				}
			}
		}
		e = &entry{sig: sig, gen: 1, idle: map[int][]*rconn{}}
		p.entries[connID] = e
	} else if list := e.idle[db]; len(list) > 0 {
		rc = list[len(list)-1]
		e.idle[db] = list[:len(list)-1]
		gen = e.gen
		p.mu.Unlock()
		return rc, gen, true, nil
	}
	gen = e.gen
	p.mu.Unlock()

	rc, err = dialRedis(ctx, cfg)
	if err != nil {
		return nil, 0, false, err
	}
	if db > 0 {
		rep, err := rc.exec([][]byte{[]byte("SELECT"), []byte(strconv.Itoa(db))})
		if err != nil {
			_ = rc.nc.Close()
			return nil, 0, false, err
		}
		if rep.Type == "error" {
			_ = rc.nc.Close()
			return nil, 0, false, &ServerError{Message: rep.Text}
		}
	}
	return rc, gen, false, nil
}

func (p *Pool) release(connID string, db, gen int, rc *rconn, reusable bool) {
	if reusable {
		p.mu.Lock()
		if e := p.entries[connID]; e != nil && e.gen == gen && len(e.idle[db]) < maxIdlePerDB {
			_ = rc.nc.SetDeadline(time.Time{})
			e.idle[db] = append(e.idle[db], rc)
			p.mu.Unlock()
			return
		}
		p.mu.Unlock()
	}
	_ = rc.nc.Close()
}

// Close 关闭并移除指定数据源的全部空闲连接。
func (p *Pool) Close(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e, ok := p.entries[id]; ok {
		for _, list := range e.idle {
			for _, rc := range list {
				_ = rc.nc.Close()
			}
		}
		delete(p.entries, id)
	}
}

// CloseAll 关闭全部 Redis 连接。
func (p *Pool) CloseAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, e := range p.entries {
		for _, list := range e.idle {
			for _, rc := range list {
				_ = rc.nc.Close()
			}
		}
		delete(p.entries, id)
	}
}

func applyDeadline(ctx context.Context, rc *rconn) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dl, ok := ctx.Deadline()
	if !ok {
		dl = time.Now().Add(defaultCmdWait)
	}
	return rc.nc.SetDeadline(dl)
}

// watchCancel 在 ctx 被取消（含用户点击停止）时立即中断阻塞中的网络读写。
func watchCancel(ctx context.Context, rc *rconn) func() {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = rc.nc.SetDeadline(time.Now())
		case <-done:
		}
	}()
	return func() { close(done) }
}

// Do 执行一条 Redis 命令。复用连接若因服务端空闲断开则自动新建连接重试一次。
func (p *Pool) Do(ctx context.Context, connID string, cfg Config, db int, args [][]byte) (Reply, error) {
	if len(args) == 0 {
		return Reply{}, errors.New("命令不能为空")
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		rc, gen, reused, err := p.checkout(ctx, connID, cfg, db)
		if err != nil {
			return Reply{}, err
		}
		if err := applyDeadline(ctx, rc); err != nil {
			p.release(connID, db, gen, rc, false)
			return Reply{}, err
		}
		stop := watchCancel(ctx, rc)
		rep, err := rc.exec(args)
		stop()
		if err != nil {
			p.release(connID, db, gen, rc, false)
			if ctx.Err() != nil {
				return Reply{}, ctx.Err()
			}
			if reused && attempt == 0 {
				lastErr = err
				continue
			}
			return Reply{}, err
		}
		// 服务端错误回复（ERR/WRONGTYPE 等）不破坏连接，可继续复用。
		p.release(connID, db, gen, rc, true)
		return rep, nil
	}
	return Reply{}, lastErr
}

// Pipeline 按顺序发送多条命令并读取全部回复（不做 MULTI 事务，仅减少网络往返）。
func (p *Pool) Pipeline(ctx context.Context, connID string, cfg Config, db int, cmds [][][]byte) ([]Reply, error) {
	if len(cmds) == 0 {
		return []Reply{}, nil
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		rc, gen, reused, err := p.checkout(ctx, connID, cfg, db)
		if err != nil {
			return nil, err
		}
		if err := applyDeadline(ctx, rc); err != nil {
			p.release(connID, db, gen, rc, false)
			return nil, err
		}
		stop := watchCancel(ctx, rc)
		reps, err := rc.pipeline(cmds)
		stop()
		if err != nil {
			p.release(connID, db, gen, rc, false)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if reused && attempt == 0 {
				lastErr = err
				continue
			}
			return nil, err
		}
		p.release(connID, db, gen, rc, true)
		return reps, nil
	}
	return nil, lastErr
}

// ServerInfo 探测 Redis 连通性、版本与逻辑库数量（CONFIG 被禁用时按 16 个库处理）。
func ServerInfo(ctx context.Context, cfg Config) (version string, dbCount int, err error) {
	dbCount = 16
	version = "Redis"
	p := NewPool()
	defer p.CloseAll()
	rep, err := p.Do(ctx, "__info__", cfg, 0, [][]byte{[]byte("PING")})
	if err != nil {
		return "", 0, err
	}
	if rep.Type == "error" {
		return "", 0, &ServerError{Message: rep.Text}
	}
	if info, err := p.Do(ctx, "__info__", cfg, 0, [][]byte{[]byte("INFO"), []byte("server")}); err == nil && info.Type == "bulk" {
		if v := parseInfoField(info.Text, "redis_version"); v != "" {
			version = "Redis " + v
		}
	}
	if cfgRep, err := p.Do(ctx, "__info__", cfg, 0, [][]byte{[]byte("CONFIG"), []byte("GET"), []byte("databases")}); err == nil &&
		cfgRep.Type == "array" && len(cfgRep.Items) >= 2 {
		if n, e := strconv.Atoi(strings.TrimSpace(cfgRep.Items[1].Text)); e == nil && n >= 1 && n <= 64 {
			dbCount = n
		}
	}
	return version, dbCount, nil
}

func parseInfoField(info, key string) string {
	prefix := key + ":"
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

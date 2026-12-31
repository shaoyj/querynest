// Package api 提供本地 HTTP API：安全校验、路由、错误规范与静态资源服务。
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"querynest/internal/config"
	"querynest/internal/guard"
	"querynest/internal/redisx"
	"querynest/internal/secret"
	"querynest/internal/sqlx"
)

const (
	maxBodyBytes         = 4 << 20 // 4MB
	maxConcurrentQueries = 16
)

// Server 持有全部依赖并实现 http.Handler。
type Server struct {
	store   *config.Store
	secrets *secret.Manager
	pool    *sqlx.Pool
	rpool   *redisx.Pool
	web     fs.FS
	token   string
	addr    string
	version string

	sem     chan struct{}
	queries queryRegistry
}

// Options 是构造 Server 所需的参数。
type Options struct {
	Store   *config.Store
	Secrets *secret.Manager
	Web     fs.FS
	Token   string
	Addr    string // 监听地址，如 127.0.0.1:34567
	Version string
}

func NewServer(o Options) *Server {
	return &Server{
		store:   o.Store,
		secrets: o.Secrets,
		pool:    sqlx.NewPool(),
		rpool:   redisx.NewPool(),
		web:     o.Web,
		token:   o.Token,
		addr:    o.Addr,
		version: o.Version,
		sem:     make(chan struct{}, maxConcurrentQueries),
		queries: queryRegistry{m: map[string]context.CancelFunc{}},
	}
}

// Close 释放连接池资源。
func (s *Server) Close() {
	s.pool.CloseAll()
	s.rpool.CloseAll()
}

// Handler 返回带安全中间件的根 HTTP 处理器。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	mux.HandleFunc("/", s.handleStatic)
	return s.secure(mux)
}

// ---------- 安全中间件 ----------

func (s *Server) allowedHosts() map[string]bool {
	_, port, _ := splitHostPort(s.addr)
	return map[string]bool{
		s.addr:              true,
		"localhost:" + port: true,
		"[::1]:" + port:     true,
		"127.0.0.1:" + port: true,
	}
}

func splitHostPort(addr string) (string, string, error) {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return addr, "", errors.New("bad addr")
	}
	return addr[:i], addr[i+1:], nil
}

// secure 实施本地 API 防护：Host 白名单（防 DNS Rebinding）、Origin 同源校验、自定义请求头令牌（防 CSRF）。
func (s *Server) secure(next http.Handler) http.Handler {
	hosts := s.allowedHosts()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; worker-src 'self' blob:; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")

		if !hosts[strings.ToLower(r.Host)] {
			writeError(w, http.StatusForbidden, "FORBIDDEN_HOST", "拒绝访问：请求的 Host 不在允许的本地地址范围内")
			return
		}
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			// 自定义头令牌：跨站页面无法在不触发 CORS 预检的情况下携带，且预检不会被放行。
			got := r.Header.Get("X-App-Token")
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
				writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "会话令牌无效，请通过应用启动时打开的地址访问")
				return
			}
			origin := r.Header.Get("Origin")
			if origin != "" {
				allowed := "http://" + strings.ToLower(r.Host)
				if origin != allowed {
					writeError(w, http.StatusForbidden, "FORBIDDEN_ORIGIN", "拒绝访问：请求来源不是本应用")
					return
				}
			}
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
				writeError(w, http.StatusForbidden, "FORBIDDEN_ORIGIN", "拒绝访问：请求不是同源请求")
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodDelete {
				if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
					writeError(w, http.StatusUnsupportedMediaType, "BAD_CONTENT_TYPE", "请求 Content-Type 必须为 application/json")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ---------- 响应工具 ----------

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorBody struct {
	Error apiError `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: apiError{Code: code, Message: message}})
}

// respondError 把内部错误映射为规范化的 API 错误。
func respondError(w http.ResponseWriter, err error) {
	var pe *guard.PermissionError
	if errors.As(err, &pe) {
		writeError(w, http.StatusForbidden, "PERMISSION_DENIED", pe.Error())
		return
	}
	var ae *httpError
	if errors.As(err, &ae) {
		writeError(w, ae.status, ae.code, ae.message)
		return
	}
	writeError(w, http.StatusBadRequest, "DB_ERROR", sqlx.FriendlyError(err))
}

type httpError struct {
	status  int
	code    string
	message string
}

func (e *httpError) Error() string { return e.message }

func badRequest(msg string) error {
	return &httpError{status: http.StatusBadRequest, code: "BAD_REQUEST", message: msg}
}

func notFound(msg string) error {
	return &httpError{status: http.StatusNotFound, code: "NOT_FOUND", message: msg}
}

func decodeBody(r *http.Request, v any) error {
	return decodeBodyLimit(r, v, maxBodyBytes)
}

// decodeBodyLimit 与 decodeBody 相同，但允许指定请求体上限（CSV 导入等大请求使用）。
func decodeBodyLimit(r *http.Request, v any, limit int64) error {
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return badRequest("读取请求内容失败")
	}
	if int64(len(raw)) > limit {
		return badRequest("请求内容过大")
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return badRequest("请求内容为空")
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return badRequest("请求内容不是合法的 JSON: " + err.Error())
	}
	return nil
}

// logf 仅记录结构化摘要，绝不输出密码或 SQL 参数值。
func logf(format string, args ...any) {
	log.Printf(format, args...)
}

type queryRegistry struct {
	mu sync.Mutex
	m  map[string]context.CancelFunc
}

func (q *queryRegistry) add(id string, cancel context.CancelFunc) {
	if id == "" {
		return
	}
	q.mu.Lock()
	q.m[id] = cancel
	q.mu.Unlock()
}

func (q *queryRegistry) remove(id string) {
	if id == "" {
		return
	}
	q.mu.Lock()
	delete(q.m, id)
	q.mu.Unlock()
}

func (q *queryRegistry) cancel(id string) bool {
	q.mu.Lock()
	c, ok := q.m[id]
	q.mu.Unlock()
	if ok {
		c()
	}
	return ok
}

// withTimeout 为查询加上超时。
func withTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, d)
}

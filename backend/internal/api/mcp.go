package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"querynest/internal/mcp"
)

const maxMCPBodyBytes = 32 << 20

// Version 返回服务版本（供 MCP initialize 使用）。
func (s *Server) Version() string { return s.version }

// handleMCP 处理 JSON-RPC 格式的 MCP 请求。stdio 桥接（querynest mcp）与 HTTP 客户端都走这里。
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxMCPBodyBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "读取请求内容失败")
		return
	}
	if len(raw) > maxMCPBodyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "BAD_REQUEST", "MCP 请求内容过大")
		return
	}
	resp := mcp.HandleMessage(r.Context(), s, raw)
	if resp == nil {
		// 通知类消息不回响应体
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(resp)
	_, _ = w.Write([]byte("\n"))
}

// CallTool 执行单个 MCP 工具：把参数映射为一次本地 API 调用（走完整的安全中间件与权限校验）。
func (s *Server) CallTool(ctx context.Context, t mcp.Tool, args map[string]any) (string, bool) {
	method, _, ok := strings.Cut(t.Route, " ")
	if !ok {
		return "工具未配置对应路由: " + t.Name, true
	}
	path, used, err := expandToolPath(t.Path, args)
	if err != nil {
		return err.Error(), true
	}
	rawPath := ""
	if t.Raw {
		if v, ok := args["path"].(string); ok {
			rawPath = strings.TrimSpace(v)
		}
	}
	q := url.Values{}
	for _, name := range t.Query {
		v, ok := args[name]
		if !ok || v == nil {
			continue
		}
		appendQueryValue(q, name, v)
	}
	bodyArgs := map[string]any{}
	for k, v := range args {
		if used[k] || containsString(t.Query, k) {
			continue
		}
		if t.Raw && k == "path" {
			continue
		}
		bodyArgs[k] = v
	}
	if method == http.MethodGet && len(bodyArgs) > 0 {
		for k := range bodyArgs {
			return "工具参数无法映射到请求: " + k, true
		}
	}
	if len(q) > 0 {
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		path += sep + q.Encode()
	}
	var payload []byte
	if method != http.MethodGet {
		// 非 GET 请求即使参数全在路径 / 查询串里也发送空 JSON 对象，满足接口对 JSON 请求体的要求。
		payload = []byte("{}")
		if len(bodyArgs) > 0 {
			payload, err = json.Marshal(bodyArgs)
			if err != nil {
				return "参数序列化失败: " + err.Error(), true
			}
		}
	}
	status, body, err := s.loopbackRequest(ctx, method, path, payload)
	if err != nil {
		return err.Error(), true
	}
	if t.Raw {
		if status < 200 || status >= 300 {
			return describeAPIError(status, body), true
		}
		if rawPath != "" {
			abs, err := saveToolRawFile(rawPath, body, ".csv")
			if err != nil {
				return err.Error(), true
			}
			out, _ := json.Marshal(map[string]any{"path": abs, "bytes": len(body)})
			return string(out), false
		}
		return string(body), false
	}
	return describeToolResponse(status, body)
}

func describeToolResponse(status int, body []byte) (string, bool) {
	trimmed := bytes.TrimSpace(body)
	if status < 200 || status >= 300 {
		return describeAPIError(status, trimmed), true
	}
	// /api/query 等接口在业务失败时返回 HTTP 200 + error 字段，需要按错误处理。
	var probe struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(trimmed, &probe) == nil && len(probe.Error) > 0 && string(probe.Error) != "null" {
		return describeAPIError(status, trimmed), true
	}
	if len(trimmed) == 0 {
		return "{}", false
	}
	return string(trimmed), false
}

func describeAPIError(status int, body []byte) string {
	var eb struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &eb) == nil && eb.Error.Message != "" {
		if eb.Error.Code != "" {
			return eb.Error.Message + "（" + eb.Error.Code + "）"
		}
		return eb.Error.Message
	}
	msg := strings.TrimSpace(string(body))
	if r := []rune(msg); len(r) > 500 {
		msg = string(r[:500]) + "…"
	}
	if msg == "" {
		return fmt.Sprintf("请求失败（HTTP %d）", status)
	}
	return fmt.Sprintf("HTTP %d: %s", status, msg)
}

func expandToolPath(tmpl string, args map[string]any) (string, map[string]bool, error) {
	var out strings.Builder
	used := map[string]bool{}
	for i := 0; i < len(tmpl); {
		start := strings.IndexByte(tmpl[i:], '{')
		if start < 0 {
			out.WriteString(tmpl[i:])
			break
		}
		start += i
		end := strings.IndexByte(tmpl[start:], '}')
		if end < 0 {
			out.WriteString(tmpl[i:])
			break
		}
		end += start
		out.WriteString(tmpl[i:start])
		name := tmpl[start+1 : end]
		v, ok := args[name]
		if !ok || v == nil {
			return "", nil, fmt.Errorf("缺少路径参数: %s", name)
		}
		val := scalarString(v)
		if val == "" {
			return "", nil, fmt.Errorf("路径参数 %s 不能为空", name)
		}
		out.WriteString(url.PathEscape(val))
		used[name] = true
		i = end + 1
	}
	return out.String(), used, nil
}

func scalarString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return string(x)
	case float64:
		if x == math.Trunc(x) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprint(x)
	}
}

func appendQueryValue(q url.Values, name string, v any) {
	switch x := v.(type) {
	case string:
		if x != "" {
			q.Set(name, x)
		}
	case bool:
		if x {
			q.Set(name, "1") // false 不传，避免 preview=false 仍触发预览
		}
	default:
		if s := scalarString(x); s != "" {
			q.Set(name, s)
		}
	}
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func saveToolRawFile(raw string, data []byte, defaultExt string) (string, error) {
	abs, err := resolveLocalPath(raw)
	if err != nil {
		return "", err
	}
	if filepath.Ext(abs) == "" {
		abs += defaultExt
	}
	if err := os.WriteFile(abs, data, 0o644); err != nil {
		return "", fmt.Errorf("写入文件失败: %v", err)
	}
	return abs, nil
}

// localResponse 是进程内回环调用的最小 ResponseWriter。
type localResponse struct {
	header http.Header
	status int
	buf    bytes.Buffer
}

func (l *localResponse) Header() http.Header { return l.header }

func (l *localResponse) WriteHeader(code int) {
	if l.status == 0 {
		l.status = code
	}
}

func (l *localResponse) Write(p []byte) (int, error) {
	if l.status == 0 {
		l.status = http.StatusOK
	}
	return l.buf.Write(p)
}

// loopbackRequest 通过完整 HTTP 处理链（含安全中间件、权限守卫）调用本地 API。
func (s *Server) loopbackRequest(ctx context.Context, method, path string, payload []byte) (int, []byte, error) {
	if s.addr == "" {
		return 0, nil, errors.New("内部调用失败：服务监听地址未知")
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+s.addr+path, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, err
	}
	req.Host = s.addr
	req.Header.Set("X-App-Token", s.token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := &localResponse{header: http.Header{}}
	s.Handler().ServeHTTP(rec, req)
	status := rec.status
	if status == 0 {
		status = http.StatusOK
	}
	return status, rec.buf.Bytes(), nil
}

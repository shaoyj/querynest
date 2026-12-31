package mcp

import (
	"bytes"
	"context"
	"encoding/json"
)

// ProtocolVersion 采用被 MCP 客户端广泛支持的协议版本。
const ProtocolVersion = "2024-11-05"

// Invoker 由 QueryNest 服务端实现：提供版本号并执行具体工具。
type Invoker interface {
	Version() string
	CallTool(ctx context.Context, t Tool, args map[string]any) (text string, isError bool)
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

const instructions = `QueryNest 是本地数据库管理工具（MySQL / MariaDB / Redis）。
所有操作都经由本机 QueryNest 服务端执行并受数据源权限模式（readonly / normal / admin）与 SQL/Redis 守卫约束：
- 先调用 list_connections 获取数据源 ID，再用 list_databases / list_tables 浏览对象。
- execute_sql 可执行只读 SQL（normal 模式可执行 DML，admin 模式可执行 DDL）；只读模式下写操作会被拒绝。
- 危险操作（drop_database / drop_table / delete_rows / clear_history 等）不可撤销，请先向用户确认。
- export_rows / export_table_rows / import_csv 的 path 为运行 QueryNest 的本机绝对路径（支持 ~ 开头）。
- 返回的文本均为 JSON（错误时 isError=true，文本为「信息（错误码）」）。`

// HandleMessage 处理一条 JSON-RPC 消息，返回需要写回的响应；通知类消息返回 nil。
func HandleMessage(ctx context.Context, inv Invoker, raw []byte) []byte {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil
	}
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return encodeResponse(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "JSON 解析失败"}})
	}
	// 没有 id 的消息是通知（如 notifications/initialized），按协议不回响应。
	if len(req.ID) == 0 {
		return nil
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return encodeResponse(rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32600, Message: "无效的 JSON-RPC 请求"}})
	}
	switch req.Method {
	case "initialize":
		return encodeResponse(rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "querynest", "version": inv.Version()},
			"instructions":    instructions,
		}})
	case "ping":
		return encodeResponse(rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}})
	case "tools/list":
		tools := Catalog()
		list := make([]map[string]any, len(tools))
		for i, t := range tools {
			list[i] = map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.Schema}
		}
		return encodeResponse(rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": list}})
	case "tools/call":
		return handleToolCall(ctx, inv, req)
	default:
		return encodeResponse(rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "不支持的方法: " + req.Method}})
	}
}

func handleToolCall(ctx context.Context, inv Invoker, req rpcRequest) []byte {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" {
		return encodeResponse(rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "缺少工具名称"}})
	}
	t, ok := Find(params.Name)
	if !ok {
		return encodeResponse(rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "未知工具: " + params.Name}})
	}
	args := params.Arguments
	if args == nil {
		args = map[string]any{}
	}
	if missing := MissingRequired(t.Schema, args); len(missing) > 0 {
		return encodeResponse(rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: toolResult("缺少必填参数: "+joinComma(missing), true)})
	}
	text, isErr := inv.CallTool(ctx, t, args)
	return encodeResponse(rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: toolResult(text, isErr)})
}

func toolResult(text string, isError bool) map[string]any {
	out := map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
	}
	if isError {
		out["isError"] = true
	}
	return out
}

// MissingRequired 检查工具顶层必填参数是否齐全。
func MissingRequired(schema map[string]any, args map[string]any) []string {
	req, _ := schema["required"].([]string)
	var missing []string
	for _, k := range req {
		if v, ok := args[k]; !ok || v == nil {
			missing = append(missing, k)
		}
	}
	return missing
}

func joinComma(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

func encodeResponse(r rpcResponse) []byte {
	raw, _ := json.Marshal(r)
	return raw
}

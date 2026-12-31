// Package mcp 提供 QueryNest 的本地 MCP（Model Context Protocol）能力：
// 把全部本地 API 能力登记为 AI 可调用的工具，并通过 stdio 桥接 / HTTP 暴露。
// 每条 API 路由都必须被至少一个工具覆盖（由 api 包的路由覆盖测试强制校验）。
package mcp

func Str(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func Int(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func Bool(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func Enum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

func Any(desc string) map[string]any {
	return map[string]any{"description": desc}
}

func Object(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

// FreeObject 用于结构由 SQL 侧校验的自由对象（如 DML values / 整行匹配对象）。
func FreeObject(desc string) map[string]any {
	return map[string]any{"type": "object", "description": desc, "additionalProperties": true}
}

func StrArray(desc string) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": map[string]any{"type": "string"}}
}

func Array(items map[string]any, desc string) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": items}
}

func props(base map[string]any, extra map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

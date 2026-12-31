package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"querynest/internal/mcp"
)

// TestEveryRouteCoveredByMCPTool 强制保证：新增 API 路由时必须同步在 mcp 工具目录中暴露，
// 否则测试失败；确需内部专用的路由要在路由表 skipMCP 写明原因。
func TestEveryRouteCoveredByMCPTool(t *testing.T) {
	srv := &Server{}
	routes := map[string]apiRoute{}
	for _, rt := range srv.routeTable() {
		key := rt.method + " " + rt.pattern
		if _, dup := routes[key]; dup {
			t.Fatalf("重复路由: %s", key)
		}
		routes[key] = rt
	}
	covered := map[string]string{}
	seenName := map[string]bool{}
	for _, tool := range mcp.Catalog() {
		if seenName[tool.Name] {
			t.Errorf("重复工具名: %s", tool.Name)
		}
		seenName[tool.Name] = true
		if tool.Description == "" {
			t.Errorf("工具 %s 缺少说明", tool.Name)
		}
		if typ, _ := tool.Schema["type"].(string); typ != "object" {
			t.Errorf("工具 %s 的 inputSchema 必须是 object", tool.Name)
		}
		if _, ok := routes[tool.Route]; !ok {
			t.Errorf("工具 %s 声明了不存在的路由: %s", tool.Name, tool.Route)
		}
		if tool.Path == "" {
			t.Errorf("工具 %s 缺少请求路径", tool.Name)
		}
		covered[tool.Route] = tool.Name
	}
	for key, rt := range routes {
		if rt.skipMCP != "" {
			continue
		}
		if _, ok := covered[key]; !ok {
			t.Errorf("路由 %s 没有任何 MCP 工具覆盖（请新增工具，或在路由表 skipMCP 说明原因）", key)
		}
	}
	if len(routes) < 40 {
		t.Errorf("路由数量异常: %d", len(routes))
	}
}

func TestMCPProtocolOverHTTP(t *testing.T) {
	srv := &Server{version: "test-ver", token: "test-token", addr: testFileServerAddr}
	h := srv.Handler()

	call := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/mcp", strings.NewReader(body))
		req.Host = testFileServerAddr
		req.Header.Set("X-App-Token", "test-token")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 无令牌拒绝
	req := httptest.NewRequest("POST", "/api/mcp", strings.NewReader(`{}`))
	req.Host = testFileServerAddr
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status=%d", rec.Code)
	}

	// initialize
	rec = call(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("initialize status=%d body=%s", rec.Code, rec.Body.String())
	}
	var initResp struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &initResp); err != nil {
		t.Fatalf("decode initialize: %v", err)
	}
	if initResp.Result.ProtocolVersion == "" || initResp.Result.ServerInfo.Name != "querynest" || initResp.Result.ServerInfo.Version != "test-ver" {
		t.Fatalf("initialize result=%+v", initResp)
	}

	// 通知不回响应
	rec = call(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Fatalf("notification status=%d body=%q", rec.Code, rec.Body.String())
	}

	// tools/list 覆盖全部目录工具
	rec = call(`{"jsonrpc":"2.0","id":"list","method":"tools/list"}`)
	var listResp struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				Description string         `json:"description"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listResp.Result.Tools) != len(mcp.Catalog()) {
		t.Fatalf("tools count=%d catalog=%d", len(listResp.Result.Tools), len(mcp.Catalog()))
	}

	// 未知工具
	rec = call(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"nope","arguments":{}}}`)
	if !strings.Contains(rec.Body.String(), `"code":-32602`) {
		t.Fatalf("unknown tool resp=%s", rec.Body.String())
	}

	// 缺少必填参数时返回工具级错误
	rec = call(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"execute_sql","arguments":{}}}`)
	if !strings.Contains(rec.Body.String(), `"isError":true`) || !strings.Contains(rec.Body.String(), "缺少必填参数") {
		t.Fatalf("missing required resp=%s", rec.Body.String())
	}

	// 真实工具调用：export_rows 把数据写入指定 xlsx 文件
	target := filepath.Join(t.TempDir(), "out.xlsx")
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{
			"name": "export_rows",
			"arguments": map[string]any{
				"format":  "xlsx",
				"path":    target,
				"columns": []string{"id", "name"},
				"rows":    [][]any{{1, "张三"}},
			},
		},
	})
	rec = call(string(payload))
	if strings.Contains(rec.Body.String(), `"isError":true`) || !strings.Contains(rec.Body.String(), `out.xlsx`) {
		t.Fatalf("export_rows resp=%s", rec.Body.String())
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("xlsx not written: %v", err)
	}
}

func TestExpandToolPath(t *testing.T) {
	path, used, err := expandToolPath("/api/connections/{connectionId}/databases/{database}?confirm={database}", map[string]any{
		"connectionId": "c1", "database": "a b",
	})
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	if path != "/api/connections/c1/databases/a%20b?confirm=a%20b" {
		t.Fatalf("path=%s", path)
	}
	if !used["connectionId"] || !used["database"] || len(used) != 2 {
		t.Fatalf("used=%v", used)
	}
	if _, _, err := expandToolPath("/api/connections/{connectionId}", map[string]any{}); err == nil {
		t.Fatal("expected missing path arg error")
	}
}

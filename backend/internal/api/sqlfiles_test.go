package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"querynest/internal/config"
)

const testServerAddr = "127.0.0.1:18099"

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	st, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	srv := &Server{store: st, token: "test-token", addr: testServerAddr}
	return srv.Handler()
}

func doTestReq(t *testing.T, h http.Handler, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, target, r)
	req.Host = testServerAddr
	req.Header.Set("X-App-Token", "test-token")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSQLFileStoreAndAPI(t *testing.T) {
	h := newTestHandler(t)

	// 新建：只返回元信息（不含 content）
	rec := doTestReq(t, h, "POST", "/api/sql-files", map[string]any{"name": "日报查询", "content": "SELECT 1;"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var f config.SQLFile
	if err := json.Unmarshal(rec.Body.Bytes(), &f); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if f.ID == "" || f.Name != "日报查询" || f.Size != len("SELECT 1;") || f.Content != "" || f.UpdatedAt.IsZero() {
		t.Fatalf("create meta=%+v", f)
	}

	// 同名（含仅大小写不同）冲突 → 409 SQL_FILE_EXISTS
	for _, name := range []string{"日报查询", "日报查询 "} {
		rec = doTestReq(t, h, "POST", "/api/sql-files", map[string]any{"name": name, "content": "SELECT 2;"})
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "SQL_FILE_EXISTS") {
			t.Fatalf("duplicate name %q status=%d body=%s", name, rec.Code, rec.Body.String())
		}
	}
	rec = doTestReq(t, h, "POST", "/api/sql-files", map[string]any{"name": "daily", "content": "SELECT 1;"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create daily status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doTestReq(t, h, "POST", "/api/sql-files", map[string]any{"name": "DAILY", "content": "SELECT 1;"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("case-insensitive duplicate status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 列表按更新时间倒序，含大小、不含内容
	rec = doTestReq(t, h, "GET", "/api/sql-files", nil)
	var list struct {
		Files []config.SQLFile `json:"files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Files) != 2 || list.Files[0].Name != "daily" || list.Files[0].Content != "" {
		t.Fatalf("list=%+v", list.Files)
	}

	// 读取详情
	rec = doTestReq(t, h, "GET", "/api/sql-files/"+f.ID, nil)
	var detail config.SQLFile
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if rec.Code != http.StatusOK || detail.Content != "SELECT 1;" || detail.Name != "日报查询" {
		t.Fatalf("detail status=%d body=%+v", rec.Code, detail)
	}

	// 更新内容（不改名）
	rec = doTestReq(t, h, "PUT", "/api/sql-files/"+f.ID, map[string]any{"content": "SELECT 2;"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"size":9`) || !strings.Contains(rec.Body.String(), "日报查询") {
		t.Fatalf("update content status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 重命名
	rec = doTestReq(t, h, "PUT", "/api/sql-files/"+f.ID, map[string]any{"name": "日报查询 V2"})
	var renamed config.SQLFile
	_ = json.Unmarshal(rec.Body.Bytes(), &renamed)
	if rec.Code != http.StatusOK || renamed.Name != "日报查询 V2" || renamed.ID != f.ID {
		t.Fatalf("rename status=%d body=%+v", rec.Code, renamed)
	}

	// 改成已存在的名称 → 409；改回自己不变 → 200
	rec = doTestReq(t, h, "PUT", "/api/sql-files/"+f.ID, map[string]any{"name": "daily"})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "SQL_FILE_EXISTS") {
		t.Fatalf("rename conflict status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doTestReq(t, h, "PUT", "/api/sql-files/"+f.ID, map[string]any{"name": "日报查询 V2"})
	if rec.Code != http.StatusOK {
		t.Fatalf("rename to self status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 校验错误：名称非法、缺参、内容过大、空更新、未知 ID
	cases := []struct {
		name, method, target string
		body                 any
		status               int
		code                 string
	}{
		{"create missing name", "POST", "/api/sql-files", map[string]any{"content": "SELECT 1;"}, http.StatusBadRequest, "BAD_REQUEST"},
		{"create path sep", "POST", "/api/sql-files", map[string]any{"name": "a/b", "content": "SELECT 1;"}, http.StatusBadRequest, "BAD_REQUEST"},
		{"create control char", "POST", "/api/sql-files", map[string]any{"name": "a\nb", "content": "SELECT 1;"}, http.StatusBadRequest, "BAD_REQUEST"},
		{"create too long", "POST", "/api/sql-files", map[string]any{"name": strings.Repeat("长", 121), "content": "SELECT 1;"}, http.StatusBadRequest, "BAD_REQUEST"},
		{"create too big", "POST", "/api/sql-files", map[string]any{"name": "big", "content": strings.Repeat("x", maxSQLFileBytes+1)}, http.StatusBadRequest, "BAD_REQUEST"},
		{"update empty body", "PUT", "/api/sql-files/" + f.ID, map[string]any{}, http.StatusBadRequest, "BAD_REQUEST"},
		{"update too big", "PUT", "/api/sql-files/" + f.ID, map[string]any{"content": strings.Repeat("x", maxSQLFileBytes+1)}, http.StatusBadRequest, "BAD_REQUEST"},
		{"get unknown", "GET", "/api/sql-files/nope", nil, http.StatusNotFound, "NOT_FOUND"},
		{"update unknown", "PUT", "/api/sql-files/nope", map[string]any{"name": "x"}, http.StatusNotFound, "NOT_FOUND"},
	}
	for _, tc := range cases {
		rec := doTestReq(t, h, tc.method, tc.target, tc.body)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
			t.Fatalf("%s: status=%d body=%s", tc.name, rec.Code, rec.Body.String())
		}
	}
}

func TestMCPToolsForSQLFiles(t *testing.T) {
	h := newTestHandler(t)
	call := func(name string, args map[string]any) string {
		t.Helper()
		msg, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		rec := doTestReq(t, h, "POST", "/api/mcp", json.RawMessage(msg))
		var resp struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || len(resp.Result.Content) == 0 {
			t.Fatalf("%s: decode resp status=%d body=%s", name, rec.Code, rec.Body.String())
		}
		if resp.Result.IsError {
			t.Fatalf("%s: unexpected tool error: %s", name, resp.Result.Content[0].Text)
		}
		return resp.Result.Content[0].Text
	}

	created := call("save_sql_file", map[string]any{"name": "MCP 查询", "content": "SELECT 1;"})
	var f config.SQLFile
	if err := json.Unmarshal([]byte(created), &f); err != nil || f.ID == "" || f.Name != "MCP 查询" {
		t.Fatalf("save_sql_file=%s", created)
	}
	if list := call("list_sql_files", map[string]any{}); !strings.Contains(list, "MCP 查询") || strings.Contains(list, "SELECT 1;") {
		t.Fatalf("list_sql_files=%s", list)
	}
	if got := call("read_sql_file", map[string]any{"fileId": f.ID}); !strings.Contains(got, "SELECT 1;") {
		t.Fatalf("read_sql_file=%s", got)
	}
	if got := call("update_sql_file", map[string]any{"fileId": f.ID, "name": "MCP 查询 2", "content": "SELECT 2;"}); !strings.Contains(got, "MCP 查询 2") {
		t.Fatalf("update_sql_file=%s", got)
	}
	if got := call("read_sql_file", map[string]any{"fileId": f.ID}); !strings.Contains(got, "SELECT 2;") {
		t.Fatalf("read after update=%s", got)
	}
}

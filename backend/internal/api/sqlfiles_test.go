package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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

func TestSQLFileFoldersAndAPI(t *testing.T) {
	h := newTestHandler(t)
	create := func(name, folder, content string) config.SQLFile {
		t.Helper()
		body := map[string]any{"name": name, "content": content}
		if folder != "" {
			body["folder"] = folder
		}
		rec := doTestReq(t, h, "POST", "/api/sql-files", body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s status=%d body=%s", name, rec.Code, rec.Body.String())
		}
		var f config.SQLFile
		if err := json.Unmarshal(rec.Body.Bytes(), &f); err != nil {
			t.Fatalf("decode create: %v", err)
		}
		return f
	}
	f1 := create("运营日报", "运营", "SELECT 1;")
	f2 := create("明细查询", "", "SELECT 2;")
	f3 := create("其他查询", "其他", "SELECT 3;")
	if f1.Folder != "运营" || f2.Folder != "" {
		t.Fatalf("create folders: f1=%q f2=%q", f1.Folder, f2.Folder)
	}

	// 移动文件到文件夹 / 移回未分组
	for _, tc := range []struct{ id, folder string }{{f2.ID, "运营"}, {f2.ID, ""}, {f2.ID, "运营"}} {
		rec := doTestReq(t, h, "PUT", "/api/sql-files/"+tc.id, map[string]any{"folder": tc.folder})
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"folder":"`+tc.folder+`"`) {
			t.Fatalf("move folder=%q status=%d body=%s", tc.folder, rec.Code, rec.Body.String())
		}
	}
	rec := doTestReq(t, h, "GET", "/api/sql-files", nil)
	var list struct {
		Files []config.SQLFile `json:"files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	for _, f := range list.Files {
		if f.Folder != "运营" && f.Folder != "其他" {
			t.Fatalf("unexpected folder in list: %+v", f)
		}
	}

	// 重命名文件夹：其中文件一起改；不存在 404；目标已存在 409
	rec = doTestReq(t, h, "PUT", "/api/sql-files/folders/"+url.PathEscape("运营"), map[string]any{"name": "数据分析"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"folder":"数据分析"`) || !strings.Contains(rec.Body.String(), `"files":2`) {
		t.Fatalf("rename folder status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doTestReq(t, h, "PUT", "/api/sql-files/folders/"+url.PathEscape("数据分析"), map[string]any{"name": "其他"})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "SQL_FOLDER_EXISTS") {
		t.Fatalf("rename folder conflict status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doTestReq(t, h, "PUT", "/api/sql-files/folders/"+url.PathEscape("不存在"), map[string]any{"name": "新名"})
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "文件夹不存在") {
		t.Fatalf("rename missing folder status=%d body=%s", rec.Code, rec.Body.String())
	}
	detailRec := doTestReq(t, h, "GET", "/api/sql-files/"+f1.ID, nil)
	var moved config.SQLFile
	_ = json.Unmarshal(detailRec.Body.Bytes(), &moved)
	if moved.Folder != "数据分析" {
		t.Fatalf("file folder after rename=%q", moved.Folder)
	}

	// 删除文件夹：文件移回未分组，不删除文件；不存在 404
	rec = doTestReq(t, h, "DELETE", "/api/sql-files/folders/"+url.PathEscape("数据分析"), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"moved":2`) {
		t.Fatalf("delete folder status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doTestReq(t, h, "GET", "/api/sql-files/"+f1.ID, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &moved)
	if rec.Code != http.StatusOK || moved.Folder != "" {
		t.Fatalf("file folder after delete=%q", moved.Folder)
	}
	rec = doTestReq(t, h, "DELETE", "/api/sql-files/folders/"+url.PathEscape("数据分析"), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing folder status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 校验：非法文件夹名、空的新文件夹名
	bad := []struct {
		method, target string
		body           any
	}{
		{"POST", "/api/sql-files", map[string]any{"name": "x1", "content": "SELECT 1;", "folder": "a/b"}},
		{"POST", "/api/sql-files", map[string]any{"name": "x2", "content": "SELECT 1;", "folder": "a\nb"}},
		{"PUT", "/api/sql-files/" + f1.ID, map[string]any{"folder": "a/b"}},
		{"PUT", "/api/sql-files/folders/" + url.PathEscape("其他"), map[string]any{"name": "  "}},
		{"PUT", "/api/sql-files/folders/" + url.PathEscape("其他"), map[string]any{"name": "a/b"}},
	}
	for _, tc := range bad {
		rec := doTestReq(t, h, tc.method, tc.target, tc.body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid folder %s %s status=%d body=%s", tc.method, tc.target, rec.Code, rec.Body.String())
		}
	}
	_ = f3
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

	// 文件夹相关 MCP 工具：保存到文件夹、移动、重命名文件夹、删除文件夹
	folderFile := call("save_sql_file", map[string]any{"name": "分组查询", "content": "SELECT 3;", "folder": "临时组"})
	var ff config.SQLFile
	if err := json.Unmarshal([]byte(folderFile), &ff); err != nil || ff.Folder != "临时组" {
		t.Fatalf("save_sql_file with folder=%s", folderFile)
	}
	if got := call("update_sql_file", map[string]any{"fileId": ff.ID, "folder": "分析组"}); !strings.Contains(got, `"folder":"分析组"`) {
		t.Fatalf("update_sql_file move folder=%s", got)
	}
	if got := call("rename_sql_folder", map[string]any{"folder": "分析组", "name": "归档组"}); !strings.Contains(got, `"folder":"归档组"`) {
		t.Fatalf("rename_sql_folder=%s", got)
	}
	if got := call("list_sql_files", map[string]any{}); !strings.Contains(got, `"folder":"归档组"`) {
		t.Fatalf("list after folder rename=%s", got)
	}
	if got := call("delete_sql_folder", map[string]any{"folder": "归档组"}); !strings.Contains(got, `"moved":1`) {
		t.Fatalf("delete_sql_folder=%s", got)
	}
	if got := call("read_sql_file", map[string]any{"fileId": ff.ID}); !strings.Contains(got, `"folder":""`) {
		t.Fatalf("folder should be cleared after delete=%s", got)
	}
}

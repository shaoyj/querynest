package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testFileServerAddr = "127.0.0.1:18099"

func newFilesTestHandler() http.Handler {
	srv := &Server{token: "test-token", addr: testFileServerAddr}
	return srv.Handler()
}

func doFilesReq(t *testing.T, h http.Handler, method, target string, body any) *httptest.ResponseRecorder {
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
	req.Host = testFileServerAddr
	req.Header.Set("X-App-Token", "test-token")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type filesListResp struct {
	Dir    string         `json:"dir"`
	Parent string         `json:"parent"`
	Home   string         `json:"home"`
	Dirs   []sqlFileEntry `json:"dirs"`
	Files  []sqlFileEntry `json:"files"`
}

func TestSQLFilesSaveListRead(t *testing.T) {
	h := newFilesTestHandler()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "子目录"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden.sql"), []byte("select 0"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 保存：缺少扩展名自动补 .sql
	rec := doFilesReq(t, h, "POST", "/api/files/save", map[string]any{"dir": dir, "name": "日报", "content": "SELECT 1;"})
	if rec.Code != http.StatusOK {
		t.Fatalf("save status=%d body=%s", rec.Code, rec.Body.String())
	}
	var saved struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(dir, "日报.sql")
	if saved.Name != "日报.sql" || saved.Path != wantPath {
		t.Fatalf("saved=%+v want name=日报.sql path=%s", saved, wantPath)
	}
	if data, _ := os.ReadFile(wantPath); string(data) != "SELECT 1;" {
		t.Fatalf("disk content=%q", data)
	}

	// 同名且未声明覆盖：409 FILE_EXISTS，磁盘内容不变
	rec = doFilesReq(t, h, "POST", "/api/files/save", map[string]any{"dir": dir, "name": "日报.sql", "content": "SELECT 2;"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate status=%d body=%s", rec.Code, rec.Body.String())
	}
	var errBody errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody.Error.Code != "FILE_EXISTS" {
		t.Fatalf("duplicate error=%s", rec.Body.String())
	}
	if data, _ := os.ReadFile(wantPath); string(data) != "SELECT 1;" {
		t.Fatalf("disk content after conflict=%q", data)
	}

	// 显式覆盖
	rec = doFilesReq(t, h, "POST", "/api/files/save", map[string]any{"dir": dir, "name": "日报.sql", "content": "SELECT 2;", "overwrite": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("overwrite status=%d body=%s", rec.Code, rec.Body.String())
	}
	if data, _ := os.ReadFile(wantPath); string(data) != "SELECT 2;" {
		t.Fatalf("disk content after overwrite=%q", data)
	}

	// 列表：只返回子目录与 .sql 文件，隐藏项 / 非 .sql 不返回
	rec = doFilesReq(t, h, "GET", "/api/files?dir="+url.QueryEscape(dir), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	var list filesListResp
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Dir != dir || list.Parent != filepath.Dir(dir) || list.Home == "" {
		t.Fatalf("list meta=%+v", list)
	}
	if len(list.Dirs) != 1 || list.Dirs[0].Name != "子目录" || list.Dirs[0].Path != filepath.Join(dir, "子目录") {
		t.Fatalf("list dirs=%+v", list.Dirs)
	}
	if len(list.Files) != 1 || list.Files[0].Name != "日报.sql" || list.Files[0].Path != wantPath || list.Files[0].Size != int64(len("SELECT 2;")) || list.Files[0].ModifiedAt == "" {
		t.Fatalf("list files=%+v", list.Files)
	}

	// 读取：返回内容并剥离 UTF-8 BOM
	bomPath := filepath.Join(dir, "bom.sql")
	if err := os.WriteFile(bomPath, append([]byte{0xEF, 0xBB, 0xBF}, []byte("SELECT 3;")...), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = doFilesReq(t, h, "GET", "/api/files/read?path="+url.QueryEscape(bomPath), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("read status=%d body=%s", rec.Code, rec.Body.String())
	}
	var read struct {
		Path    string `json:"path"`
		Name    string `json:"name"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &read); err != nil {
		t.Fatal(err)
	}
	if read.Name != "bom.sql" || read.Path != bomPath || read.Content != "SELECT 3;" {
		t.Fatalf("read=%+v", read)
	}
}

func TestSQLFilesValidation(t *testing.T) {
	h := newFilesTestHandler()
	dir := t.TempDir()

	// 非法文件名：空、路径穿越、带分隔符、非 .sql、过长
	badNames := []string{"", "   ", "..", "../evil.sql", "a/b.sql", `a\b.sql`, "data.txt", strings.Repeat("长", 120) + ".sql"}
	for _, name := range badNames {
		rec := doFilesReq(t, h, "POST", "/api/files/save", map[string]any{"dir": dir, "name": name, "content": "SELECT 1;"})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("save name=%q status=%d body=%s", name, rec.Code, rec.Body.String())
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("invalid names created files: %v", entries)
	}

	// 保存目录不存在
	rec := doFilesReq(t, h, "POST", "/api/files/save", map[string]any{"dir": filepath.Join(dir, "missing"), "name": "a.sql", "content": "SELECT 1;"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing dir save status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 保存目录为空必须显式报错，不得隐式落到用户主目录
	rec = doFilesReq(t, h, "POST", "/api/files/save", map[string]any{"dir": "  ", "name": "a.sql", "content": "SELECT 1;"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty dir save status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 保存内容超过 1MB
	big := strings.Repeat("a", maxSQLSaveBytes+1)
	rec = doFilesReq(t, h, "POST", "/api/files/save", map[string]any{"dir": dir, "name": "big.sql", "content": big})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversize save status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 列表：目录不存在 404；路径指向文件 400
	rec = doFilesReq(t, h, "GET", "/api/files?dir="+url.QueryEscape(filepath.Join(dir, "nope")), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("list missing status=%d body=%s", rec.Code, rec.Body.String())
	}
	notDir := filepath.Join(dir, "plain.sql")
	if err := os.WriteFile(notDir, []byte("SELECT 1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = doFilesReq(t, h, "GET", "/api/files?dir="+url.QueryEscape(notDir), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("list file-as-dir status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 读取：缺少路径 400；非 .sql 400；不存在 404；超过 2MB 400
	rec = doFilesReq(t, h, "GET", "/api/files/read", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("read empty path status=%d", rec.Code)
	}
	txt := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(txt, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = doFilesReq(t, h, "GET", "/api/files/read?path="+url.QueryEscape(txt), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("read txt status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doFilesReq(t, h, "GET", "/api/files/read?path="+url.QueryEscape(filepath.Join(dir, "missing.sql")), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("read missing status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 读取路径指向 .sql 目录：400 而不是 404
	dirSQL := filepath.Join(dir, "folder.sql")
	if err := os.Mkdir(dirSQL, 0o755); err != nil {
		t.Fatal(err)
	}
	rec = doFilesReq(t, h, "GET", "/api/files/read?path="+url.QueryEscape(dirSQL), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("read dir-as-file status=%d body=%s", rec.Code, rec.Body.String())
	}
	huge := filepath.Join(dir, "huge.sql")
	if err := os.WriteFile(huge, bytes.Repeat([]byte("a"), maxSQLReadBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = doFilesReq(t, h, "GET", "/api/files/read?path="+url.QueryEscape(huge), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("read oversize status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 缺少令牌：401
	req := httptest.NewRequest("GET", "/api/files?dir="+url.QueryEscape(dir), nil)
	req.Host = testFileServerAddr
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token status=%d body=%s", rec.Code, rec.Body.String())
	}
}

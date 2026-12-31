package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportCSV(t *testing.T) {
	h := newFilesTestHandler()
	body := map[string]any{
		"format":  "csv",
		"columns": []string{"id", "名称", "备注"},
		"rows": [][]any{
			{1, "张三", nil},
			{2, "李\n四", map[string]any{"$binary": "0xAB", "$size": 1, "$truncated": true}},
		},
	}
	rec := doFilesReq(t, h, "POST", "/api/export", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.Bytes()
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("CSV should start with UTF-8 BOM")
	}
	text := string(raw[3:])
	want := "id,名称,备注\n1,张三,\n2,\"李\n四\",0xAB… /* 1 bytes */\n"
	if text != want {
		t.Fatalf("csv=%q want %q", text, want)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content-type=%q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, `.csv"`) {
		t.Fatalf("content-disposition=%q", cd)
	}
}

func TestExportXLSXToPathAndDownload(t *testing.T) {
	h := newFilesTestHandler()
	dir := t.TempDir()
	target := filepath.Join(dir, "out")
	body := map[string]any{
		"format":  "xlsx",
		"path":    target,
		"columns": []string{"id", "name", "bin"},
		"rows":    [][]any{{1, "张三", map[string]any{"$binary": "0xAB", "$size": 1}}, {2, "李四", nil}},
	}
	rec := doFilesReq(t, h, "POST", "/api/export", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var saved struct {
		Path   string `json:"path"`
		Format string `json:"format"`
		Rows   int    `json:"rows"`
		Bytes  int    `json:"bytes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if saved.Path != target+".xlsx" || saved.Format != "xlsx" || saved.Rows != 2 || saved.Bytes == 0 {
		t.Fatalf("saved=%+v", saved)
	}
	raw, err := os.ReadFile(saved.Path)
	if err != nil {
		t.Fatalf("read saved: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("not a valid zip: %v", err)
	}
	var sheet string
	found := false
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			found = true
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open worksheet: %v", err)
			}
			raw, _ = io.ReadAll(rc)
			rc.Close()
			sheet = string(raw)
		}
	}
	if !found {
		t.Fatal("xlsx missing worksheet")
	}
	// 二进制单元格应输出可读的十六进制摘要，而不是内部 $binary 结构。
	if !strings.Contains(sheet, "0xAB /* 1 bytes */") || strings.Contains(sheet, "$binary") {
		t.Fatalf("binary cell not rendered as hex text: %s", sheet)
	}

	// 兼容 execute_sql 返回的列描述数组（{name,type}）
	colsObj := doFilesReq(t, h, "POST", "/api/export", map[string]any{
		"format":  "csv",
		"columns": []any{map[string]any{"name": "id", "type": "INT"}, map[string]any{"name": "name", "type": "VARCHAR"}},
		"rows":    [][]any{{1, "张三"}},
	})
	if colsObj.Code != http.StatusOK || !strings.Contains(colsObj.Body.String(), "张三") {
		t.Fatalf("column descriptors: status=%d body=%s", colsObj.Code, colsObj.Body.String())
	}

	// 不传 path 时直接返回文件下载
	download := doFilesReq(t, h, "POST", "/api/export", map[string]any{
		"format": "xlsx", "columns": []string{"a"}, "rows": [][]any{{"x"}},
	})
	if download.Code != http.StatusOK {
		t.Fatalf("download status=%d body=%s", download.Code, download.Body.String())
	}
	if ct := download.Header().Get("Content-Type"); !strings.Contains(ct, "spreadsheetml") {
		t.Fatalf("xlsx content-type=%q", ct)
	}
	if _, err := zip.NewReader(bytes.NewReader(download.Body.Bytes()), int64(download.Body.Len())); err != nil {
		t.Fatalf("download not zip: %v", err)
	}
}

func TestExportValidation(t *testing.T) {
	h := newFilesTestHandler()
	cases := []struct {
		name string
		body map[string]any
		want int
		msg  string
	}{
		{"bad format", map[string]any{"format": "pdf", "columns": []string{"a"}}, 400, "csv 或 xlsx"},
		{"no columns", map[string]any{"format": "csv", "columns": []string{}}, 400, "至少需要一列"},
		{"row width", map[string]any{"format": "csv", "columns": []string{"a", "b"}, "rows": [][]any{{1}}}, 400, "期望 2 列"},
		{"wrong ext", map[string]any{"format": "csv", "path": filepath.Join(t.TempDir(), "a.xlsx"), "columns": []string{"a"}}, 400, "扩展名"},
	}
	for _, tc := range cases {
		rec := doFilesReq(t, h, "POST", "/api/export", tc.body)
		if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.msg) {
			t.Errorf("%s: status=%d body=%s", tc.name, rec.Code, rec.Body.String())
		}
	}
}

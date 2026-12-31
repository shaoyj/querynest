package api

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"querynest/internal/xlsx"
)

const (
	maxExportBodyBytes = 32 << 20 // 导出请求体上限（约 32MB，足以容纳万行级结果）
	maxExportRows      = 100000
	maxExportColumns   = 500
)

type exportReq struct {
	Format  string        `json:"format"`  // csv 或 xlsx
	Name    string        `json:"name"`    // 可选文件名（不含扩展名）
	Path    string        `json:"path"`    // 可选：指定后把文件写入该本地路径并返回 JSON
	Columns exportColumns `json:"columns"` // 表头
	Rows    [][]any       `json:"rows"`    // 数据行，单元格可为 null / 字符串 / 数字 / 布尔 / 对象
}

// exportColumns 兼容两种表头写法：列名字符串，或 execute_sql 返回的 {"name","type"} 列描述，
// 便于 AI 把查询结果原样交给导出接口。
type exportColumns []string

func (c *exportColumns) UnmarshalJSON(data []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return errors.New("columns 需为列名数组")
	}
	out := make(exportColumns, len(raw))
	for i, item := range raw {
		var name string
		if err := json.Unmarshal(item, &name); err == nil {
			out[i] = name
			continue
		}
		var desc struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(item, &desc); err != nil || desc.Name == "" {
			return fmt.Errorf("columns[%d] 需为列名或含 name 的列描述", i)
		}
		out[i] = desc.Name
	}
	*c = out
	return nil
}

// handleExport 把任意二维结果导出为 CSV 或 Excel。
// 不传 path 时直接返回文件下载；传 path 时保存到本地文件并返回 JSON 摘要（MCP 与脚本用）。
func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	var req exportReq
	if err := decodeExportBody(r, &req); err != nil {
		respondError(w, err)
		return
	}
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "csv" && format != "xlsx" {
		respondError(w, badRequest("导出格式仅支持 csv 或 xlsx"))
		return
	}
	if len(req.Columns) == 0 {
		respondError(w, badRequest("导出至少需要一列表头"))
		return
	}
	if len(req.Columns) > maxExportColumns {
		respondError(w, badRequest(fmt.Sprintf("导出列数超过上限 %d", maxExportColumns)))
		return
	}
	if len(req.Rows) > maxExportRows {
		respondError(w, badRequest(fmt.Sprintf("导出数据行超过上限 %d", maxExportRows)))
		return
	}
	for i, row := range req.Rows {
		if len(row) != len(req.Columns) {
			respondError(w, badRequest(fmt.Sprintf("第 %d 行有 %d 列，期望 %d 列", i+1, len(row), len(req.Columns))))
			return
		}
	}
	data, err := buildExport(format, req.Columns, req.Rows)
	if err != nil {
		respondError(w, badRequest("生成导出文件失败: "+err.Error()))
		return
	}

	if strings.TrimSpace(req.Path) != "" {
		abs, err := saveExportFile(req.Path, format, data)
		if err != nil {
			respondError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"path": abs, "format": format, "rows": len(req.Rows), "bytes": len(data),
		})
		return
	}

	filename := exportFileName(req.Name, format)
	w.Header().Set("Content-Type", exportContentType(format))
	w.Header().Set("Content-Disposition", contentDisposition(filename))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// decodeExportBody 用 json.Number 保留数字原始字面量（避免大整数经 float64 丢精度）。
func decodeExportBody(r *http.Request, v any) error {
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxExportBodyBytes+1))
	if err != nil {
		return badRequest("读取请求内容失败")
	}
	if len(raw) > maxExportBodyBytes {
		return badRequest("导出内容过大")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return badRequest("请求内容不是合法的 JSON: " + err.Error())
	}
	return nil
}

func buildExport(format string, columns []string, rows [][]any) ([]byte, error) {
	var buf bytes.Buffer
	switch format {
	case "csv":
		buf.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM，便于表格软件正确识别中文
		cw := csv.NewWriter(&buf)
		if err := cw.Write(columns); err != nil {
			return nil, err
		}
		rec := make([]string, len(columns))
		for _, row := range rows {
			for i, v := range row {
				rec[i] = exportText(v)
			}
			if err := cw.Write(rec); err != nil {
				return nil, err
			}
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	case "xlsx":
		if err := xlsx.Write(&buf, xlsx.Sheet{Name: "查询结果", Columns: columns, Rows: sheetRows(rows)}); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	return nil, errors.New("不支持的导出格式")
}

// sheetRows 把二进制单元格转成可读的十六进制摘要，其余单元格原样交给 xlsx 写入以保留数字 / 布尔类型。
func sheetRows(rows [][]any) [][]any {
	out := make([][]any, len(rows))
	for i, row := range rows {
		nr := make([]any, len(row))
		for j, v := range row {
			if m, ok := v.(map[string]any); ok {
				if s, ok := binaryText(m); ok {
					nr[j] = s
					continue
				}
			}
			nr[j] = v
		}
		out[i] = nr
	}
	return out
}

// binaryText 把二进制单元格对象渲染为十六进制摘要与字节数说明（CSV / Excel 共用）。
func binaryText(m map[string]any) (string, bool) {
	b, ok := m["$binary"].(string)
	if !ok {
		return "", false
	}
	s := b
	if trunc, _ := m["$truncated"].(bool); trunc {
		s += "…"
	}
	if size, ok := m["$size"]; ok {
		s += fmt.Sprintf(" /* %v bytes */", size)
	}
	return s, true
}

// exportText 把单元格转换为 CSV 文本，与前端 cellText 规则保持一致：
// NULL 为空串；二进制对象输出十六进制摘要与字节数说明；对象/数组输出 JSON。
func exportText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case json.Number:
		return string(x)
	case float64:
		return fmt.Sprint(x)
	case map[string]any:
		if s, ok := binaryText(x); ok {
			return s
		}
		raw, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		return string(raw)
	case []any:
		raw, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		return string(raw)
	default:
		return fmt.Sprint(x)
	}
}

func saveExportFile(rawPath, format string, data []byte) (string, error) {
	abs, err := resolveLocalPath(rawPath)
	if err != nil {
		return "", err
	}
	ext := filepath.Ext(abs)
	switch {
	case ext == "":
		abs += "." + format
	case !strings.EqualFold(ext, "."+format):
		return "", badRequest("保存路径的扩展名需为 ." + format)
	}
	if err := os.WriteFile(abs, data, 0o644); err != nil {
		return "", badRequest("保存导出文件失败: " + err.Error())
	}
	return abs, nil
}

func exportContentType(format string) string {
	if format == "xlsx" {
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	return "text/csv; charset=utf-8"
}

func exportFileName(name, format string) string {
	base := sanitizeExportName(name)
	if base == "" {
		base = "query_result_" + time.Now().Format("20060102_150405")
	}
	return base + "." + format
}

// sanitizeExportName 清理文件名中的路径分隔符与控制字符，空结果表示使用默认名。
func sanitizeExportName(name string) string {
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	clean = strings.Trim(clean, ".")
	r := []rune(clean)
	if len(r) > 80 {
		clean = string(r[:80])
	}
	return clean
}

func contentDisposition(filename string) string {
	ascii := true
	for _, r := range filename {
		if r > unicode.MaxASCII || r == '"' || r == '\\' {
			ascii = false
			break
		}
	}
	if ascii {
		return fmt.Sprintf(`attachment; filename="%s"`, filename)
	}
	ext := filepath.Ext(filename)
	return fmt.Sprintf(`attachment; filename="export%s"; filename*=UTF-8''%s`, ext, url.PathEscape(filename))
}

package api

import (
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"querynest/internal/config"
	"querynest/internal/sqlx"
)

const (
	maxImportBodyBytes = 32 << 20 // JSON 表单内 CSV 文本上限
	maxImportFileBytes = 32 << 20 // path 方式读取的 CSV 文件上限
)

type importRowsReq struct {
	CSV         string `json:"csv"`         // CSV 全文
	Path        string `json:"path"`        // 与 csv 二选一：读取本地 CSV 文件（UTF-8）
	HasHeader   *bool  `json:"hasHeader"`   // 首行是否为表头，默认 true
	Delimiter   string `json:"delimiter"`   // 分隔符，默认逗号；支持 "\t"、";" 等
	EmptyAsNull *bool  `json:"emptyAsNull"` // 空字段是否写入 NULL，默认 true
}

// handleImportRows 把 CSV 导入指定数据表（单事务批量写入，失败整体回滚）。
func (s *Server) handleImportRows(w http.ResponseWriter, r *http.Request) {
	c, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	if err := requireMode(c, config.ModeNormal); err != nil {
		respondError(w, err)
		return
	}
	schema, table, err := s.tableParams(r)
	if err != nil {
		respondError(w, err)
		return
	}
	var req importRowsReq
	if err := decodeBodyLimit(r, &req, maxImportBodyBytes); err != nil {
		respondError(w, err)
		return
	}
	csvText := req.CSV
	if strings.TrimSpace(csvText) == "" && strings.TrimSpace(req.Path) != "" {
		raw, err := readCSVFile(req.Path)
		if err != nil {
			respondError(w, err)
			return
		}
		csvText = raw
	}
	if strings.TrimSpace(csvText) == "" {
		respondError(w, badRequest("请提供 CSV 内容或本地 CSV 文件路径"))
		return
	}
	delim, err := sqlx.ParseDelimiter(req.Delimiter)
	if err != nil {
		respondError(w, badRequest(err.Error()))
		return
	}
	opt := sqlx.ImportOptions{
		HasHeader:   req.HasHeader == nil || *req.HasHeader,
		Delimiter:   delim,
		EmptyAsNull: req.EmptyAsNull == nil || *req.EmptyAsNull,
	}
	ctx, cancel := reqCtx(r, 10*time.Minute)
	defer cancel()
	res, err := sqlx.ImportCSV(ctx, db, schema, table, csvText, opt)
	if err != nil {
		respondError(w, badRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// readCSVFile 读取本地 UTF-8 CSV 文件（界面导入时会先按 UTF-8 / GB18030 解码再上传）。
func readCSVFile(rawPath string) (string, error) {
	abs, err := resolveLocalPath(rawPath)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", notFound("CSV 文件不存在: " + abs)
	}
	if !info.Mode().IsRegular() {
		return "", badRequest("不是普通文件: " + abs)
	}
	if info.Size() > maxImportFileBytes {
		return "", badRequest("CSV 文件超过 32MB 上限")
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return "", badRequest("读取 CSV 文件失败: " + err.Error())
	}
	if !utf8.Valid(raw) {
		return "", badRequest("CSV 文件不是 UTF-8 编码；请通过界面导入（会自动识别 GBK）或先转为 UTF-8")
	}
	return string(raw), nil
}

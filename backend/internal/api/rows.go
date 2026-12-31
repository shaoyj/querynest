package api

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"time"
	"unicode"

	"querynest/internal/config"
	"querynest/internal/sqlx"
)

func (s *Server) tableParams(r *http.Request) (schema, table string, err error) {
	schema, table = r.PathValue("db"), r.PathValue("table")
	if err = sqlx.ValidateIdent(schema); err != nil {
		return "", "", badRequest("数据库名无效")
	}
	if err = sqlx.ValidateIdent(table); err != nil {
		return "", "", badRequest("表名无效")
	}
	return schema, table, nil
}

func (s *Server) handleQueryRows(w http.ResponseWriter, r *http.Request) {
	_, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	schema, table, err := s.tableParams(r)
	if err != nil {
		respondError(w, err)
		return
	}
	var req sqlx.RowsQuery
	if err := decodeBody(r, &req); err != nil {
		respondError(w, err)
		return
	}
	ctx, cancel := reqCtx(r, 30*time.Second)
	defer cancel()
	res, err := sqlx.QueryTableRows(ctx, db, schema, table, req)
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleInsertRow(w http.ResponseWriter, r *http.Request) {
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
	var body struct {
		Values map[string]sqlx.CellInput `json:"values"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	ctx, cancel := reqCtx(r, 30*time.Second)
	defer cancel()
	id, err := sqlx.InsertRow(ctx, db, schema, table, body.Values)
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "lastInsertId": id})
}

func (s *Server) handleUpdateRow(w http.ResponseWriter, r *http.Request) {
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
	var body struct {
		Old     map[string]any            `json:"old"`
		Changes map[string]sqlx.CellInput `json:"changes"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	if len(body.Old) == 0 {
		respondError(w, badRequest("缺少原始记录标识"))
		return
	}
	ctx, cancel := reqCtx(r, 30*time.Second)
	defer cancel()
	affected, err := sqlx.UpdateRow(ctx, db, schema, table, body.Old, body.Changes)
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "affected": affected})
}

func (s *Server) handleDeleteRows(w http.ResponseWriter, r *http.Request) {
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
	var body struct {
		Rows []map[string]any `json:"rows"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	ctx, cancel := reqCtx(r, 60*time.Second)
	defer cancel()
	deleted, err := sqlx.DeleteRows(ctx, db, schema, table, body.Rows)
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": deleted})
}

func (s *Server) handleDuplicateRow(w http.ResponseWriter, r *http.Request) {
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
	var body struct {
		Row map[string]any `json:"row"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	if len(body.Row) == 0 {
		respondError(w, badRequest("缺少要复制的记录"))
		return
	}
	ctx, cancel := reqCtx(r, 30*time.Second)
	defer cancel()
	id, err := sqlx.DuplicateRow(ctx, db, schema, table, body.Row)
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "lastInsertId": id})
}

func safeFileName(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			out = append(out, r)
		} else {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "table"
	}
	return string(out)
}

func (s *Server) handleExportRows(w http.ResponseWriter, r *http.Request) {
	_, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	schema, table, err := s.tableParams(r)
	if err != nil {
		respondError(w, err)
		return
	}
	var req sqlx.RowsQuery
	if err := decodeBody(r, &req); err != nil {
		respondError(w, err)
		return
	}
	ctx, cancel := reqCtx(r, 10*time.Minute)
	defer cancel()

	var cw *csv.Writer
	started := false
	_, err = sqlx.ExportRows(ctx, db, schema, table, req, func(cols []sqlx.ColumnMeta) error {
		started = true
		header := make([]string, len(cols))
		for i, c := range cols {
			header[i] = c.Name
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_%s.csv"`, safeFileName(table), time.Now().Format("20060102_150405")))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM，便于表格软件识别中文
		cw = csv.NewWriter(w)
		return cw.Write(header)
	}, func(row []string) error {
		return cw.Write(row)
	})
	if err != nil {
		if !started {
			respondError(w, err)
			return
		}
		// 已开始输出，无法再改状态码，仅记录日志。
		logf("export interrupted: %s.%s: %v", schema, table, err)
		return
	}
	if cw != nil {
		cw.Flush()
	}
}

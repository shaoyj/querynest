package api

import (
	"net/http"
	"time"

	"querynest/internal/config"
	"querynest/internal/sqlx"
)

func (s *Server) handleListObjects(w http.ResponseWriter, r *http.Request) {
	_, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	schema := r.PathValue("db")
	if err := sqlx.ValidateIdent(schema); err != nil {
		respondError(w, badRequest("数据库名无效"))
		return
	}
	start := time.Now()
	ctx, cancel := reqCtx(r, 20*time.Second)
	defer cancel()
	tables, err := sqlx.ListObjects(ctx, db, schema)
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tables": tables, "elapsedMs": time.Since(start).Milliseconds()})
}

func (s *Server) handleTableStructure(w http.ResponseWriter, r *http.Request) {
	_, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	schema, table := r.PathValue("db"), r.PathValue("table")
	if err := sqlx.ValidateIdent(schema); err != nil {
		respondError(w, badRequest("数据库名无效"))
		return
	}
	if err := sqlx.ValidateIdent(table); err != nil {
		respondError(w, badRequest("表名无效"))
		return
	}
	ctx, cancel := reqCtx(r, 20*time.Second)
	defer cancel()
	st, err := sqlx.GetTableStructure(ctx, db, schema, table)
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleCreateTable(w http.ResponseWriter, r *http.Request) {
	c, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	if err := requireMode(c, config.ModeAdmin); err != nil {
		respondError(w, err)
		return
	}
	schema := r.PathValue("db")
	var req sqlx.CreateTableRequest
	if err := decodeBody(r, &req); err != nil {
		respondError(w, err)
		return
	}
	stmt, err := sqlx.BuildCreateTableSQL(schema, req)
	if err != nil {
		respondError(w, badRequest(err.Error()))
		return
	}
	if r.URL.Query().Get("preview") != "" {
		writeJSON(w, http.StatusOK, map[string]any{"sql": []string{stmt}, "executed": false})
		return
	}
	ctx, cancel := reqCtx(r, 60*time.Second)
	defer cancel()
	if err := sqlx.ExecDDL(ctx, db, []string{stmt}); err != nil {
		respondError(w, badRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sql": []string{stmt}, "executed": true})
}

func (s *Server) handleAlterTable(w http.ResponseWriter, r *http.Request) {
	c, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	if err := requireMode(c, config.ModeAdmin); err != nil {
		respondError(w, err)
		return
	}
	schema, table := r.PathValue("db"), r.PathValue("table")
	var body struct {
		Ops []sqlx.AlterOp `json:"ops"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	stmts, err := sqlx.BuildAlterSQL(schema, table, body.Ops)
	if err != nil {
		respondError(w, badRequest(err.Error()))
		return
	}
	if r.URL.Query().Get("preview") != "" {
		writeJSON(w, http.StatusOK, map[string]any{"sql": stmts, "executed": false})
		return
	}
	ctx, cancel := reqCtx(r, 120*time.Second)
	defer cancel()
	if err := sqlx.ExecDDL(ctx, db, stmts); err != nil {
		respondError(w, badRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sql": stmts, "executed": true})
}

func (s *Server) handleDropTable(w http.ResponseWriter, r *http.Request) {
	c, db, err := s.connDB(r)
	if err != nil {
		respondError(w, err)
		return
	}
	if err := requireMode(c, config.ModeAdmin); err != nil {
		respondError(w, err)
		return
	}
	schema, table := r.PathValue("db"), r.PathValue("table")
	if err := sqlx.ValidateIdent(schema); err != nil {
		respondError(w, badRequest("数据库名无效"))
		return
	}
	if err := sqlx.ValidateIdent(table); err != nil {
		respondError(w, badRequest("表名无效"))
		return
	}
	if r.URL.Query().Get("confirm") != table {
		respondError(w, badRequest("删除需要二次确认：confirm 参数必须与表名完全一致"))
		return
	}
	ctx, cancel := reqCtx(r, 60*time.Second)
	defer cancel()
	kind, err := sqlx.TableKind(ctx, db, schema, table)
	if err != nil {
		respondError(w, err)
		return
	}
	kw := "DROP TABLE "
	if kind == "VIEW" {
		kw = "DROP VIEW "
	}
	if _, err := db.ExecContext(ctx, kw+sqlx.QuoteIdent(schema)+"."+sqlx.QuoteIdent(table)); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

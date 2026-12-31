package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"querynest/internal/config"
	"querynest/internal/guard"
	"querynest/internal/sqlx"
)

type queryReq struct {
	QueryID      string `json:"queryId"`
	ConnectionID string `json:"connectionId"`
	Database     string `json:"database"`
	SQL          string `json:"sql"`
	MaxRows      int    `json:"maxRows"`
	TimeoutMs    int    `json:"timeoutMs"`
}

type queryResp struct {
	Results   []sqlx.ExecResult `json:"results"`
	Error     *apiError         `json:"error,omitempty"`
	ElapsedMs int64             `json:"elapsedMs"`
	Canceled  bool              `json:"canceled,omitempty"`
	Warnings  []string          `json:"warnings,omitempty"`
}

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	var req queryReq
	if err := decodeBody(r, &req); err != nil {
		respondError(w, err)
		return
	}
	if strings.TrimSpace(req.SQL) == "" {
		respondError(w, badRequest("SQL 不能为空"))
		return
	}
	if req.ConnectionID == "" {
		respondError(w, badRequest("请选择数据源"))
		return
	}
	if req.Database != "" {
		if err := sqlx.ValidateIdent(req.Database); err != nil {
			respondError(w, badRequest("数据库名无效"))
			return
		}
	}
	if req.TimeoutMs == 0 {
		req.TimeoutMs = 30000
	}
	if req.TimeoutMs < 1000 {
		req.TimeoutMs = 1000
	}
	if req.TimeoutMs > 300000 {
		req.TimeoutMs = 300000
	}
	if req.MaxRows <= 0 {
		req.MaxRows = 1000
	}
	if req.MaxRows > 10000 {
		req.MaxRows = 10000
	}

	c, pwd, err := s.resolveConn(req.ConnectionID)
	if err != nil {
		respondError(w, err)
		return
	}
	// 权限判定在服务端完成，任何前端界面都无法绕过。
	analysis, err := guard.Check(c.AccessMode, req.SQL)
	if err != nil {
		respondError(w, err)
		return
	}
	db, err := s.openDB(c, pwd)
	if err != nil {
		respondError(w, err)
		return
	}

	start := time.Now()
	timeout := time.Duration(req.TimeoutMs) * time.Millisecond
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	if req.QueryID != "" {
		s.queries.add(req.QueryID, cancel)
		defer s.queries.remove(req.QueryID)
	}
	// 控制并发查询数量，避免慢查询耗尽资源。
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-ctx.Done():
		writeJSON(w, http.StatusOK, queryResp{
			Results:   []sqlx.ExecResult{},
			Error:     &apiError{Code: "QUERY_BUSY", Message: "当前并发查询过多，请稍后重试"},
			ElapsedMs: time.Since(start).Milliseconds(),
		})
		return
	}

	resp := queryResp{Results: []sqlx.ExecResult{}}
	for _, st := range analysis.Statements {
		if st.Dangerous && st.Warning != "" {
			resp.Warnings = append(resp.Warnings, st.Warning)
		}
	}

	results, execErr := sqlx.RunStatements(ctx, db, req.Database, analysis.Statements, req.MaxRows)
	resp.Results = results
	resp.ElapsedMs = time.Since(start).Milliseconds()
	success := execErr == nil
	if execErr != nil {
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			resp.Error = &apiError{Code: "QUERY_TIMEOUT", Message: "查询超时，已自动取消"}
		case errors.Is(ctx.Err(), context.Canceled):
			resp.Canceled = true
			resp.Error = &apiError{Code: "QUERY_CANCELED", Message: "查询已取消"}
		default:
			resp.Error = &apiError{Code: "DB_ERROR", Message: sqlx.FriendlyError(execErr)}
		}
	}

	// 历史记录（失败也记录，便于回看）。
	sqlText := req.SQL
	if len([]rune(sqlText)) > 5000 {
		sqlText = string([]rune(sqlText)[:5000]) + "\n-- ..."
	}
	_ = s.store.AddHistory(config.HistoryItem{
		ID:           config.NewID("h"),
		ConnectionID: req.ConnectionID,
		Database:     req.Database,
		SQL:          sqlText,
		Success:      success,
		ElapsedMs:    resp.ElapsedMs,
		ExecutedAt:   time.Now(),
	})
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCancelQuery(w http.ResponseWriter, r *http.Request) {
	var body struct {
		QueryID string `json:"queryId"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	if body.QueryID == "" {
		respondError(w, badRequest("缺少 queryId"))
		return
	}
	canceled := s.queries.cancel(body.QueryID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "canceled": canceled})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	connID := r.URL.Query().Get("connectionId")
	items := s.store.History()
	if connID != "" {
		filtered := make([]config.HistoryItem, 0, len(items))
		for _, it := range items {
			if it.ConnectionID == connID {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": items})
}

func (s *Server) handleClearHistory(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ClearHistory(); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleFavorites(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"favorites": s.store.Favorites()})
}

func (s *Server) handleAddFavorite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ConnectionID string `json:"connectionId"`
		Database     string `json:"database"`
		GroupID      string `json:"groupId"`
		Title        string `json:"title"`
		SQL          string `json:"sql"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	body.SQL = strings.TrimSpace(body.SQL)
	if body.SQL == "" {
		respondError(w, badRequest("收藏的 SQL 不能为空"))
		return
	}
	if len([]rune(body.SQL)) > 50000 {
		respondError(w, badRequest("SQL 过长，无法收藏"))
		return
	}
	body.Title = strings.TrimSpace(body.Title)
	if body.Title == "" {
		firstLine := strings.SplitN(strings.TrimSpace(body.SQL), "\n", 2)[0]
		if len([]rune(firstLine)) > 60 {
			firstLine = string([]rune(firstLine)[:60]) + "…"
		}
		body.Title = firstLine
	}
	if len([]rune(body.Title)) > 120 {
		body.Title = string([]rune(body.Title)[:120]) + "…"
	}
	if err := s.validateGroupRef(config.GroupKindQuery, body.GroupID); err != nil {
		respondError(w, err)
		return
	}
	f := config.Favorite{
		ID:           config.NewID("fav"),
		ConnectionID: body.ConnectionID,
		Database:     body.Database,
		GroupID:      body.GroupID,
		Title:        body.Title,
		SQL:          body.SQL,
		CreatedAt:    time.Now(),
	}
	if err := s.store.AddFavorite(f); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"favorite": f})
}

// handleUpdateFavorite 支持重命名收藏或将其移动到其他分组。
func (s *Server) handleUpdateFavorite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	f, ok := s.store.Favorite(id)
	if !ok {
		respondError(w, notFound("收藏不存在"))
		return
	}
	var body struct {
		Title   string `json:"title"`
		GroupID string `json:"groupId"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	if err := s.validateGroupRef(config.GroupKindQuery, body.GroupID); err != nil {
		respondError(w, err)
		return
	}
	title := strings.TrimSpace(body.Title)
	if title != "" {
		if len([]rune(title)) > 120 {
			title = string([]rune(title)[:120]) + "…"
		}
		f.Title = title
	}
	f.GroupID = body.GroupID
	if err := s.store.AddFavorite(f); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"favorite": f})
}

func (s *Server) handleDeleteFavorite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.store.Favorite(id); !ok {
		respondError(w, notFound("收藏不存在"))
		return
	}
	if err := s.store.DeleteFavorite(id); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

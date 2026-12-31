package sqlx

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"querynest/internal/guard"
)

// ColumnMeta 是结果集的列信息。
type ColumnMeta struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ExecResult 是单条 SQL 的执行结果。
type ExecResult struct {
	Kind         string       `json:"kind"` // rows | exec
	Statement    string       `json:"statement"`
	Type         string       `json:"type"`
	Columns      []ColumnMeta `json:"columns,omitempty"`
	Rows         [][]any      `json:"rows,omitempty"`
	RowCount     int          `json:"rowCount"`
	Affected     int64        `json:"affected"`
	LastInsertID int64        `json:"lastInsertId,omitempty"`
	Truncated    bool         `json:"truncated"`
	ElapsedMs    int64        `json:"elapsedMs"`
	Message      string       `json:"message"`
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// RunStatements 在同一连接上逐条执行已通过权限校验的语句。
// 任一语句失败即停止，并返回已完成的结果；ctx 用于取消/超时。
func RunStatements(ctx context.Context, db *sql.DB, database string, stmts []guard.Statement, maxRows int) ([]ExecResult, error) {
	if maxRows <= 0 {
		maxRows = 1000
	}
	if maxRows > 10000 {
		maxRows = 10000
	}
	results := make([]ExecResult, 0, len(stmts))
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()

	conn, err := db.Conn(cctx)
	if err != nil {
		return results, err
	}
	defer conn.Close()

	if database != "" {
		if _, err := conn.ExecContext(cctx, "USE "+QuoteIdent(database)); err != nil {
			return results, fmt.Errorf("切换数据库 %s 失败: %s", database, FriendlyError(err))
		}
	}

	for _, st := range stmts {
		start := time.Now()
		res := ExecResult{Statement: st.Text, Type: st.Type}
		if st.Kind == guard.KindRead && st.Type != "USE" {
			rows, err := conn.QueryContext(cctx, st.Text)
			if err != nil {
				return results, err
			}
			cols, data, truncated, err := scanRows(rows, maxRows, cancel)
			res.Kind = "rows"
			res.Columns = cols
			res.Rows = data
			res.RowCount = len(data)
			res.Truncated = truncated
			res.ElapsedMs = time.Since(start).Milliseconds()
			if truncated {
				res.Message = fmt.Sprintf("已返回前 %d 行（结果已截断）", len(data))
			} else {
				res.Message = fmt.Sprintf("查询成功，返回 %d 行", len(data))
			}
			results = append(results, res)
			if err != nil && !truncated {
				return results, err
			}
			if truncated {
				// 连接已被取消，后续语句不再执行。
				return results, nil
			}
			continue
		}
		r, err := conn.ExecContext(cctx, st.Text)
		res.Kind = "exec"
		res.ElapsedMs = time.Since(start).Milliseconds()
		if err != nil {
			return results, err
		}
		if r != nil {
			if n, e := r.RowsAffected(); e == nil {
				res.Affected = n
			}
			if id, e := r.LastInsertId(); e == nil && id > 0 {
				res.LastInsertID = id
			}
		}
		if st.Kind == guard.KindRead {
			res.Message = "执行成功"
		} else {
			res.Message = fmt.Sprintf("执行成功，影响 %d 行", res.Affected)
		}
		results = append(results, res)
	}
	return results, nil
}

// scanRows 读取结果集，最多 maxRows 行；超出时取消查询并返回 truncated=true。
func scanRows(rows *sql.Rows, maxRows int, cancel context.CancelFunc) ([]ColumnMeta, [][]any, bool, error) {
	defer rows.Close()
	cts, err := rows.ColumnTypes()
	if err != nil {
		return nil, nil, false, err
	}
	cols := make([]ColumnMeta, len(cts))
	bin := make([]bool, len(cts))
	for i, ct := range cts {
		dbType := ct.DatabaseTypeName()
		cols[i] = ColumnMeta{Name: ct.Name(), Type: dbType}
		bin[i] = isBinaryType(dbType)
	}
	data := make([][]any, 0, 64)
	truncated := false
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if len(data) >= maxRows {
			truncated = true
			if cancel != nil {
				cancel()
			}
			return cols, data, true, nil
		}
		if err := rows.Scan(ptrs...); err != nil {
			return cols, data, false, err
		}
		row := make([]any, len(cols))
		for i, v := range vals {
			row[i] = ConvertValue(v, cols[i].Type, bin[i])
			vals[i] = nil
		}
		data = append(data, row)
	}
	if err := rows.Err(); err != nil {
		return cols, data, false, err
	}
	return cols, data, truncated, nil
}

func isBinaryType(t string) bool {
	u := strings.ToUpper(t)
	if u == "BIT" || strings.Contains(u, "BLOB") || strings.Contains(u, "BINARY") {
		return true
	}
	switch u {
	case "GEOMETRY", "POINT", "LINESTRING", "POLYGON", "MULTIPOINT", "MULTILINESTRING", "MULTIPOLYGON", "GEOMETRYCOLLECTION", "GEOMCOLLECTION":
		return true
	}
	return false
}

const binaryPreviewBytes = 64

// ConvertValue 把驱动返回值转换成可 JSON 序列化的展示值。
// 二进制类型返回 {"$binary":"0x..","$size":n}；无法解析的内容不丢弃原始信息。
func ConvertValue(v any, dbType string, binary bool) any {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		if binary {
			n := len(x)
			preview := x
			trunc := false
			if n > binaryPreviewBytes {
				preview = x[:binaryPreviewBytes]
				trunc = true
			}
			m := map[string]any{"$binary": "0x" + strings.ToUpper(hex.EncodeToString(preview)), "$size": n}
			if trunc {
				m["$truncated"] = true
			}
			return m
		}
		return string(x)
	case time.Time:
		return x.Format("2006-01-02 15:04:05")
	case int64, uint64, float64, bool, string:
		return x
	case int:
		return int64(x)
	case float32:
		return float64(x)
	default:
		return fmt.Sprint(x)
	}
}

// queryRows 是 DML 与导出共用的结果集读取函数。
func queryRows(ctx context.Context, q queryer, query string, args []any, maxRows int) ([]ColumnMeta, [][]any, bool, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, false, err
	}
	return scanRows(rows, maxRows, nil)
}

// ArgValue 把前端提交的 JSON 值转换为数据库参数。
// 数字统一用字符串传递由 MySQL 隐式转换；nil 保持 NULL。
func ArgValue(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "1"
		}
		return "0"
	case int64:
		return strconv.FormatInt(x, 10)
	case map[string]any:
		// 二进制占位值不应作为参数回写
		return nil
	default:
		return fmt.Sprint(x)
	}
}

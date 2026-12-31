package sqlx

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Filter 是表数据视图的筛选条件。列名由服务端按表结构校验，值一律参数化。
type Filter struct {
	Column string `json:"column"`
	Op     string `json:"op"`
	Value  string `json:"value"`
	Value2 string `json:"value2"`
}

type Sort struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc"`
}

// RowsQuery 是表数据分页查询参数。
type RowsQuery struct {
	Filters []Filter `json:"filters"`
	// FilterLogic 是多个筛选条件之间的组合方式：空或 and 为全部满足，or 为任一满足。
	FilterLogic string `json:"filterLogic,omitempty"`
	Search      string `json:"search"`
	Sort        []Sort `json:"sort"`
	Page        int    `json:"page"`
	PageSize    int    `json:"pageSize"`
	Count       *bool  `json:"count"`
}

type RowsResult struct {
	Columns       []ColumnMeta `json:"columns"`
	Rows          [][]any      `json:"rows"`
	Total         int64        `json:"total"`
	Page          int          `json:"page"`
	PageSize      int          `json:"pageSize"`
	ElapsedMs     int64        `json:"elapsedMs"`
	PrimaryKey    []string     `json:"primaryKey"`
	HasPrimaryKey bool         `json:"hasPrimaryKey"`
	BinaryColumns []string     `json:"binaryColumns,omitempty"`
}

type tableInfo struct {
	columns []Column
	pk      []string
	colMap  map[string]*Column
}

func (ti *tableInfo) find(name string) *Column {
	if c, ok := ti.colMap[name]; ok {
		return c
	}
	return ti.colMap[strings.ToLower(name)]
}

func loadTableInfo(ctx context.Context, db *sql.DB, schema, table string) (*tableInfo, error) {
	if err := ValidateIdent(schema); err != nil {
		return nil, err
	}
	if err := ValidateIdent(table); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, DATA_TYPE, IS_NULLABLE, COLUMN_DEFAULT, EXTRA, COALESCE(COLUMN_KEY,''), COALESCE(COLUMN_COMMENT,''), ORDINAL_POSITION
		FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ti := &tableInfo{colMap: map[string]*Column{}}
	for rows.Next() {
		var c Column
		var nullable string
		var def sql.NullString
		if err := rows.Scan(&c.Name, &c.Type, &c.DataType, &nullable, &def, &c.Extra, &c.Key, &c.Comment, &c.Position); err != nil {
			return nil, err
		}
		c.Nullable = nullable == "YES"
		if def.Valid {
			v := def.String
			c.Default = &v
		}
		c.AutoIncrement = strings.Contains(strings.ToUpper(c.Extra), "AUTO_INCREMENT")
		c.Generated = IsGeneratedExtra(c.Extra)
		ti.columns = append(ti.columns, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ti.colMap = map[string]*Column{}
	for i := range ti.columns {
		c := &ti.columns[i]
		ti.colMap[c.Name] = c
		ti.colMap[strings.ToLower(c.Name)] = c
	}
	if len(ti.columns) == 0 {
		return nil, fmt.Errorf("表 %s.%s 不存在", schema, table)
	}
	pkRows, err := db.QueryContext(ctx, `SELECT COLUMN_NAME FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? AND INDEX_NAME = 'PRIMARY' ORDER BY SEQ_IN_INDEX`, schema, table)
	if err != nil {
		return nil, err
	}
	defer pkRows.Close()
	for pkRows.Next() {
		var name string
		if err := pkRows.Scan(&name); err != nil {
			return nil, err
		}
		ti.pk = append(ti.pk, name)
	}
	return ti, pkRows.Err()
}

// whereBuilder 根据筛选条件和搜索词构建参数化 WHERE 子句。
func whereBuilder(ti *tableInfo, req RowsQuery) (string, []any, error) {
	logic := strings.ToLower(strings.TrimSpace(req.FilterLogic))
	if logic != "" && logic != "and" && logic != "or" {
		return "", nil, fmt.Errorf("不支持的筛选组合方式: %s", req.FilterLogic)
	}
	var filterConds []string
	var args []any
	for _, f := range req.Filters {
		col := ti.find(f.Column)
		if col == nil {
			return "", nil, fmt.Errorf("筛选字段不存在: %s", f.Column)
		}
		id := QuoteIdent(col.Name)
		op := strings.ToLower(strings.TrimSpace(f.Op))
		switch op {
		case "=", "!=", ">", ">=", "<", "<=":
			filterConds = append(filterConds, id+" "+op+" ?")
			args = append(args, f.Value)
		case "like", "not like":
			filterConds = append(filterConds, id+" "+strings.ToUpper(op)+" ?")
			args = append(args, "%"+escapeLike(f.Value)+"%")
		case "is null":
			filterConds = append(filterConds, id+" IS NULL")
		case "is not null":
			filterConds = append(filterConds, id+" IS NOT NULL")
		case "in", "not in":
			parts := splitList(f.Value)
			if len(parts) == 0 {
				return "", nil, errors.New("IN 条件至少需要一个值")
			}
			ph := strings.TrimSuffix(strings.Repeat("?,", len(parts)), ",")
			filterConds = append(filterConds, id+" "+strings.ToUpper(op)+" ("+ph+")")
			for _, p := range parts {
				args = append(args, p)
			}
		case "between":
			filterConds = append(filterConds, id+" BETWEEN ? AND ?")
			args = append(args, f.Value, f.Value2)
		default:
			return "", nil, fmt.Errorf("不支持的筛选操作符: %s", f.Op)
		}
	}
	var conds []string
	if len(filterConds) > 0 {
		if logic == "or" {
			conds = append(conds, "("+strings.Join(filterConds, " OR ")+")")
		} else {
			conds = append(conds, filterConds...)
		}
	}
	if s := strings.TrimSpace(req.Search); s != "" {
		var ors []string
		like := "%" + escapeLike(s) + "%"
		for _, c := range ti.columns {
			dt := strings.ToLower(c.DataType)
			switch dt {
			case "char", "varchar", "tinytext", "text", "mediumtext", "longtext", "enum", "set", "json", "date", "datetime", "timestamp", "time", "year":
				ors = append(ors, QuoteIdent(c.Name)+" LIKE ?")
				args = append(args, like)
			}
		}
		if len(ors) > 0 {
			conds = append(conds, "("+strings.Join(ors, " OR ")+")")
		}
	}
	if len(conds) == 0 {
		return "", nil, nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args, nil
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// splitList 把逗号分隔的 IN 值列表拆开（支持单/双引号包裹含逗号的值）。
func splitList(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ',':
			if v := strings.TrimSpace(cur.String()); v != "" {
				out = append(out, v)
			}
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if v := strings.TrimSpace(cur.String()); v != "" {
		out = append(out, v)
	}
	return out
}

func orderBuilder(ti *tableInfo, req RowsQuery) (string, error) {
	var parts []string
	for _, s := range req.Sort {
		col := ti.find(s.Column)
		if col == nil {
			return "", fmt.Errorf("排序字段不存在: %s", s.Column)
		}
		dir := "ASC"
		if s.Desc {
			dir = "DESC"
		}
		parts = append(parts, QuoteIdent(col.Name)+" "+dir)
	}
	if len(parts) == 0 && len(ti.pk) > 0 {
		for _, p := range ti.pk {
			parts = append(parts, QuoteIdent(p)+" ASC")
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	return " ORDER BY " + strings.Join(parts, ", "), nil
}

// QueryTableRows 分页读取表数据；单次最多返回 500 行。
func QueryTableRows(ctx context.Context, db *sql.DB, schema, table string, req RowsQuery) (*RowsResult, error) {
	start := time.Now()
	ti, err := loadTableInfo(ctx, db, schema, table)
	if err != nil {
		return nil, err
	}
	if req.Page < 1 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 100
	}
	if req.PageSize > 500 {
		req.PageSize = 500
	}
	where, args, err := whereBuilder(ti, req)
	if err != nil {
		return nil, err
	}
	order, err := orderBuilder(ti, req)
	if err != nil {
		return nil, err
	}
	full := QuoteIdent(schema) + "." + QuoteIdent(table)
	res := &RowsResult{
		Page:          req.Page,
		PageSize:      req.PageSize,
		PrimaryKey:    ti.pk,
		HasPrimaryKey: len(ti.pk) > 0,
	}
	for _, c := range ti.columns {
		if isBinaryType(c.DataType) {
			res.BinaryColumns = append(res.BinaryColumns, c.Name)
		}
	}
	wantCount := req.Count == nil || *req.Count
	if wantCount {
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+full+where, args...).Scan(&res.Total); err != nil {
			return nil, err
		}
	}
	offset := (req.Page - 1) * req.PageSize
	q := "SELECT * FROM " + full + where + order + " LIMIT ? OFFSET ?"
	qArgs := append(append([]any{}, args...), req.PageSize, offset)
	cols, rows, _, err := queryRows(ctx, db, q, qArgs, req.PageSize+1)
	if err != nil {
		return nil, err
	}
	if len(rows) > req.PageSize {
		rows = rows[:req.PageSize]
	}
	if rows == nil {
		rows = [][]any{}
	}
	res.Columns = cols
	res.Rows = rows
	res.ElapsedMs = time.Since(start).Milliseconds()
	return res, nil
}

// CellInput 是前端对单个单元格的写入值。
type CellInput struct {
	Set   bool   `json:"set"`   // false 表示不写入该列（新增时使用列默认值）
	Null  bool   `json:"null"`  // 写入 NULL
	Value string `json:"value"` // 文本值
}

// parseBinaryObject 从结果值中还原二进制列；返回 (bytes, ok, error)。
func parseBinaryObject(v any) ([]byte, bool, error) {
	m, isMap := v.(map[string]any)
	if !isMap {
		return nil, false, nil
	}
	hexStr, ok := m["$binary"].(string)
	if !ok {
		return nil, false, nil
	}
	if trunc, _ := m["$truncated"].(bool); trunc {
		return nil, true, errors.New("二进制内容过长，无法在数据表格中安全回写，请使用 SQL 工作台操作")
	}
	h := strings.TrimPrefix(hexStr, "0x")
	h = strings.TrimPrefix(h, "0X")
	b, err := hex.DecodeString(h)
	if err != nil {
		return nil, true, errors.New("二进制内容无法解析")
	}
	return b, true, nil
}

// buildRowWhere 依据主键（优先）或整行旧值构造定位条件，始终参数化。
func buildRowWhere(ti *tableInfo, old map[string]any) (string, []any, error) {
	var parts []string
	var args []any
	addCondition := func(colName string, v any) error {
		col := ti.find(colName)
		if col == nil {
			return fmt.Errorf("字段不存在: %s", colName)
		}
		if b, isBin, err := parseBinaryObject(v); err != nil {
			return err
		} else if isBin {
			parts = append(parts, QuoteIdent(col.Name)+" <=> ?")
			args = append(args, b)
			return nil
		}
		parts = append(parts, QuoteIdent(col.Name)+" <=> ?")
		args = append(args, ArgValue(v))
		return nil
	}
	if len(ti.pk) > 0 {
		for _, pk := range ti.pk {
			v, ok := old[pk]
			if !ok {
				return "", nil, fmt.Errorf("缺少主键列 %s 的原始值，无法定位记录", pk)
			}
			if v == nil {
				return "", nil, fmt.Errorf("主键列 %s 的值无效", pk)
			}
			if err := addCondition(pk, v); err != nil {
				return "", nil, err
			}
		}
	} else {
		// 无主键：用整行所有列做匹配，并在事务内校验恰好影响 1 行。
		for _, c := range ti.columns {
			v, ok := old[c.Name]
			if !ok {
				return "", nil, fmt.Errorf("缺少列 %s 的原始值，无法安全定位记录", c.Name)
			}
			if err := addCondition(c.Name, v); err != nil {
				return "", nil, fmt.Errorf("表没有主键，且列 %s 无法安全比较：%s", c.Name, err.Error())
			}
		}
	}
	return strings.Join(parts, " AND "), args, nil
}

// InsertRow 新增一条记录，返回自增 ID（若有）。
func InsertRow(ctx context.Context, db *sql.DB, schema, table string, values map[string]CellInput) (int64, error) {
	ti, err := loadTableInfo(ctx, db, schema, table)
	if err != nil {
		return 0, err
	}
	var cols []string
	var ph []string
	var args []any
	for name, in := range values {
		if !in.Set {
			continue
		}
		col := ti.find(name)
		if col == nil {
			return 0, fmt.Errorf("字段不存在: %s", name)
		}
		if col.Generated {
			return 0, fmt.Errorf("字段 %s 是生成列，不能直接写入", col.Name)
		}
		cols = append(cols, QuoteIdent(col.Name))
		ph = append(ph, "?")
		if in.Null {
			args = append(args, nil)
		} else {
			args = append(args, in.Value)
		}
	}
	if len(cols) == 0 {
		return 0, errors.New("新增记录至少需要提供一列的值")
	}
	q := "INSERT INTO " + QuoteIdent(schema) + "." + QuoteIdent(table) + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(ph, ", ") + ")"
	r, err := db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	return id, nil
}

// UpdateRow 按行定位条件更新记录；事务内校验恰好匹配 1 行，否则回滚。
func UpdateRow(ctx context.Context, db *sql.DB, schema, table string, old map[string]any, changes map[string]CellInput) (int64, error) {
	ti, err := loadTableInfo(ctx, db, schema, table)
	if err != nil {
		return 0, err
	}
	var sets []string
	var args []any
	for name, in := range changes {
		if !in.Set {
			continue
		}
		col := ti.find(name)
		if col == nil {
			return 0, fmt.Errorf("字段不存在: %s", name)
		}
		if col.Generated {
			return 0, fmt.Errorf("字段 %s 是生成列，不能直接修改", col.Name)
		}
		sets = append(sets, QuoteIdent(col.Name)+" = ?")
		if in.Null {
			args = append(args, nil)
		} else {
			args = append(args, in.Value)
		}
	}
	if len(sets) == 0 {
		return 0, errors.New("没有需要修改的字段")
	}
	where, wargs, err := buildRowWhere(ti, old)
	if err != nil {
		return 0, err
	}
	q := "UPDATE " + QuoteIdent(schema) + "." + QuoteIdent(table) + " SET " + strings.Join(sets, ", ") + " WHERE " + where + " LIMIT 1"
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	r, err := tx.ExecContext(ctx, q, append(args, wargs...)...)
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	if n != 1 {
		return 0, fmt.Errorf("未找到唯一匹配的记录（匹配 %d 行），可能记录已被修改或删除", n)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// DeleteRows 删除记录（单条或批量）；逐条事务内校验恰好影响 1 行，任一条失败整体回滚。
func DeleteRows(ctx context.Context, db *sql.DB, schema, table string, olds []map[string]any) (int64, error) {
	if len(olds) == 0 {
		return 0, errors.New("没有要删除的记录")
	}
	if len(olds) > 1000 {
		return 0, errors.New("单次删除不能超过 1000 条记录")
	}
	ti, err := loadTableInfo(ctx, db, schema, table)
	if err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var total int64
	for _, old := range olds {
		where, wargs, err := buildRowWhere(ti, old)
		if err != nil {
			return 0, err
		}
		q := "DELETE FROM " + QuoteIdent(schema) + "." + QuoteIdent(table) + " WHERE " + where + " LIMIT 1"
		r, err := tx.ExecContext(ctx, q, wargs...)
		if err != nil {
			return 0, err
		}
		n, _ := r.RowsAffected()
		if n != 1 {
			return 0, fmt.Errorf("删除失败：目标记录未唯一匹配（匹配 %d 行），已回滚全部删除", n)
		}
		total += n
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return total, nil
}

// DuplicateRow 复制一条记录：排除自增列与生成列，其余列按原值写入。
func DuplicateRow(ctx context.Context, db *sql.DB, schema, table string, old map[string]any) (int64, error) {
	ti, err := loadTableInfo(ctx, db, schema, table)
	if err != nil {
		return 0, err
	}
	var cols []string
	var ph []string
	var args []any
	for _, c := range ti.columns {
		if c.AutoIncrement || c.Generated {
			continue
		}
		v, ok := old[c.Name]
		if !ok {
			return 0, fmt.Errorf("缺少列 %s 的原始值，无法复制记录", c.Name)
		}
		b, isBin, err := parseBinaryObject(v)
		if err != nil {
			return 0, err
		}
		if isBin {
			args = append(args, b)
		} else {
			args = append(args, ArgValue(v))
		}
		cols = append(cols, QuoteIdent(c.Name))
		ph = append(ph, "?")
	}
	q := "INSERT INTO " + QuoteIdent(schema) + "." + QuoteIdent(table) + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(ph, ", ") + ")"
	r, err := db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	return id, nil
}

// ExportRows 流式读取满足筛选条件的数据，每行通过 fn 输出字符串切片。单次导出上限 50 万行。
func ExportRows(ctx context.Context, db *sql.DB, schema, table string, req RowsQuery, onHeader func(cols []ColumnMeta) error, fn func(row []string) error) (bool, error) {
	ti, err := loadTableInfo(ctx, db, schema, table)
	if err != nil {
		return false, err
	}
	where, args, err := whereBuilder(ti, req)
	if err != nil {
		return false, err
	}
	order, err := orderBuilder(ti, req)
	if err != nil {
		return false, err
	}
	const maxExport = 500000
	q := "SELECT * FROM " + QuoteIdent(schema) + "." + QuoteIdent(table) + where + order + " LIMIT ?"
	rows, err := db.QueryContext(ctx, q, append(args, maxExport+1)...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	cts, err := rows.ColumnTypes()
	if err != nil {
		return false, err
	}
	cols := make([]ColumnMeta, len(cts))
	bin := make([]bool, len(cts))
	for i, ct := range cts {
		cols[i] = ColumnMeta{Name: ct.Name(), Type: ct.DatabaseTypeName()}
		bin[i] = isBinaryType(ct.DatabaseTypeName())
	}
	if onHeader != nil {
		if err := onHeader(cols); err != nil {
			return false, err
		}
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	truncated := false
	count := 0
	for rows.Next() {
		if count >= maxExport {
			truncated = true
			break
		}
		if err := rows.Scan(ptrs...); err != nil {
			return false, err
		}
		row := make([]string, len(cols))
		for i, v := range vals {
			if b, ok := v.([]byte); ok && bin[i] {
				row[i] = "0x" + strings.ToUpper(hex.EncodeToString(b))
			} else if v == nil {
				row[i] = ""
			} else if b, ok := v.([]byte); ok {
				row[i] = string(b)
			} else {
				row[i] = fmt.Sprint(v)
			}
			vals[i] = nil
		}
		if err := fn(row); err != nil {
			return false, err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return truncated, nil
}

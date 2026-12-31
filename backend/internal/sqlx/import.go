package sqlx

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
)

const (
	maxImportRows   = 50000
	maxImportFields = 500
)

// ImportOptions 控制 CSV 到表数据的映射规则。
type ImportOptions struct {
	HasHeader   bool // 首条记录是否为表头（列名）
	Delimiter   rune // 分隔符，默认逗号
	EmptyAsNull bool // 空字段是否写入 NULL
}

// ImportResult 汇总一次 CSV 导入的结果。
type ImportResult struct {
	Inserted int      `json:"inserted"`
	Rows     int      `json:"rows"`
	Columns  []string `json:"columns"`
}

type importPlan struct {
	columns []string
	rows    [][]any
}

// ImportCSV 解析 CSV 并在单个事务中批量写入数据表；任一行失败整体回滚。
func ImportCSV(ctx context.Context, db *sql.DB, schema, table, csvText string, opt ImportOptions) (*ImportResult, error) {
	ti, err := loadTableInfo(ctx, db, schema, table)
	if err != nil {
		return nil, err
	}
	plan, err := planCSVImport(ti, csvText, opt)
	if err != nil {
		return nil, err
	}
	cols := make([]string, len(plan.columns))
	ph := make([]string, len(plan.columns))
	for i, c := range plan.columns {
		cols[i] = QuoteIdent(c)
		ph[i] = "?"
	}
	prefix := "INSERT INTO " + QuoteIdent(schema) + "." + QuoteIdent(table) + " (" + strings.Join(cols, ", ") + ") VALUES "
	// 单条语句占位符上限 65535，按列数控制每批行数，同时限制单条语句体积。
	batchRows := 30000 / len(plan.columns)
	if batchRows > 500 {
		batchRows = 500
	}
	if batchRows < 1 {
		batchRows = 1
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	for start := 0; start < len(plan.rows); start += batchRows {
		end := start + batchRows
		if end > len(plan.rows) {
			end = len(plan.rows)
		}
		batch := plan.rows[start:end]
		var sb strings.Builder
		sb.WriteString(prefix)
		args := make([]any, 0, len(batch)*len(plan.columns))
		rowTuple := "(" + strings.Join(ph, ", ") + ")"
		for i, row := range batch {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(rowTuple)
			args = append(args, row...)
		}
		if _, err := tx.ExecContext(ctx, sb.String(), args...); err != nil {
			return nil, fmt.Errorf("导入第 %d 条数据失败：%s", start+1, FriendlyError(err))
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	log.Printf("csv import: %s.%s rows=%d columns=%d", schema, table, len(plan.rows), len(plan.columns))
	return &ImportResult{Inserted: len(plan.rows), Rows: len(plan.rows), Columns: plan.columns}, nil
}

// planCSVImport 完成 CSV 解析、表头到字段的映射与值转换，不访问数据库。
func planCSVImport(ti *tableInfo, csvText string, opt ImportOptions) (*importPlan, error) {
	text := strings.TrimPrefix(csvText, "\uFEFF")
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("CSV 内容为空")
	}
	delim := opt.Delimiter
	if delim == 0 {
		delim = ','
	}
	if delim == '"' || delim == '\r' || delim == '\n' || delim == 0 {
		return nil, errors.New("CSV 分隔符无效")
	}
	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = delim
	reader.FieldsPerRecord = -1
	reader.ReuseRecord = false

	records := make([][]string, 0, 64)
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("CSV 解析失败（第 %d 条记录）：%v", len(records)+1, err)
		}
		if len(records) >= maxImportRows+1 {
			return nil, fmt.Errorf("单次最多导入 %d 行数据", maxImportRows)
		}
		if len(rec) > maxImportFields {
			return nil, fmt.Errorf("CSV 列数超过上限 %d", maxImportFields)
		}
		records = append(records, rec)
	}
	if len(records) == 0 {
		return nil, errors.New("CSV 内容为空")
	}

	var headers []string
	var data [][]string
	if opt.HasHeader {
		headers = records[0]
		data = records[1:]
	} else {
		for i := range ti.columns {
			c := &ti.columns[i]
			if c.Generated {
				continue
			}
			headers = append(headers, c.Name)
		}
		data = records
	}
	if len(data) == 0 {
		return nil, errors.New("CSV 没有可导入的数据行")
	}
	if len(data) > maxImportRows {
		return nil, fmt.Errorf("单次最多导入 %d 行数据", maxImportRows)
	}

	// 表头映射到真实字段名（大小写不敏感），拒绝未知、重复、生成列。
	columns := make([]string, len(headers))
	seen := map[string]bool{}
	for i, raw := range headers {
		name := strings.TrimSpace(raw)
		if name == "" {
			return nil, fmt.Errorf("第 %d 列表头为空", i+1)
		}
		col := ti.find(name)
		if col == nil {
			return nil, fmt.Errorf("第 %d 列表头「%s」不是表字段", i+1, name)
		}
		if col.Generated {
			return nil, fmt.Errorf("字段 %s 是生成列，不能导入", col.Name)
		}
		if seen[col.Name] {
			return nil, fmt.Errorf("表头「%s」重复", col.Name)
		}
		seen[col.Name] = true
		columns[i] = col.Name
	}
	if len(columns) == 0 {
		return nil, errors.New("CSV 没有可导入的列")
	}

	plan := &importPlan{columns: columns, rows: make([][]any, 0, len(data))}
	for i, rec := range data {
		recordNo := i + 1
		if opt.HasHeader {
			recordNo = i + 2
		}
		if len(rec) != len(columns) {
			return nil, fmt.Errorf("第 %d 条记录有 %d 列，期望 %d 列", recordNo, len(rec), len(columns))
		}
		row := make([]any, len(rec))
		for j, field := range rec {
			if opt.EmptyAsNull && field == "" {
				row[j] = nil
				continue
			}
			row[j] = field
		}
		plan.rows = append(plan.rows, row)
	}
	return plan, nil
}

// ParseDelimiter 解析 API 传入的分隔符参数：空串或 "," 为逗号，支持 "\t"、";"、"|" 等单字符。
func ParseDelimiter(raw string) (rune, error) {
	if raw == "" {
		return ',', nil
	}
	if raw == `\t` {
		return '\t', nil
	}
	r := []rune(raw)
	if len(r) != 1 {
		return 0, errors.New("分隔符必须是单个字符")
	}
	switch r[0] {
	case '"', '\r', '\n':
		return 0, errors.New("分隔符不能是引号或换行")
	}
	return r[0], nil
}

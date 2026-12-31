package sqlx

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ColumnDef 是建表/改表时提交的列定义。
type ColumnDef struct {
	Name          string `json:"name"`
	Type          string `json:"type"`          // 完整列类型，如 varchar(255)
	NotNull       bool   `json:"notNull"`       // 是否 NOT NULL
	DefaultMode   string `json:"defaultMode"`   // none | null | value | expr
	DefaultValue  string `json:"defaultValue"`  // DefaultMode 为 value/expr 时生效
	AutoIncrement bool   `json:"autoIncrement"` // 是否自增
	Comment       string `json:"comment"`
	First         bool   `json:"first"` // 放在第一列
	After         string `json:"after"` // 放在指定列之后
}

// IndexDef 是索引定义；Primary 为 true（或 Name 为 PRIMARY）表示主键。
type IndexDef struct {
	Name    string        `json:"name"`
	Primary bool          `json:"primary"`
	Unique  bool          `json:"unique"`
	Columns []IndexColumn `json:"columns"`
}

// AlterOp 描述一次表结构变更动作。
type AlterOp struct {
	Action       string     `json:"action"` // add_column | modify_column | drop_column | add_index | drop_index | rename_table | comment
	Column       *ColumnDef `json:"column,omitempty"`
	OriginalName string     `json:"originalName,omitempty"` // modify_column 时的原列名（改名时使用）
	Name         string     `json:"name,omitempty"`         // drop_column / drop_index 的名称
	Index        *IndexDef  `json:"index,omitempty"`
	NewName      string     `json:"newName,omitempty"` // rename_table
	Comment      string     `json:"comment,omitempty"` // comment
}

var exprDefaultRe = regexp.MustCompile(`(?i)^(CURRENT_TIMESTAMP|CURRENT_DATE|CURRENT_TIME|LOCALTIME|LOCALTIMESTAMP|NOW|UUID)(\(\d?\))?$`)

func positionSQL(first bool, after string) (string, error) {
	if first {
		return " FIRST", nil
	}
	if after != "" {
		if err := ValidateIdent(after); err != nil {
			return "", fmt.Errorf("位置列名无效: %s", err.Error())
		}
		return " AFTER " + QuoteIdent(after), nil
	}
	return "", nil
}

// columnClauseSQL 生成列的完整定义（不含列名前的 ADD/MODIFY 等动作）。
func columnClauseSQL(def ColumnDef) (string, error) {
	if err := ValidateIdent(def.Name); err != nil {
		return "", fmt.Errorf("字段名无效: %s", err.Error())
	}
	if err := ValidateType(def.Type); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(QuoteIdent(def.Name))
	b.WriteByte(' ')
	b.WriteString(def.Type)
	if def.NotNull {
		b.WriteString(" NOT NULL")
	} else {
		b.WriteString(" NULL")
	}
	switch strings.ToLower(def.DefaultMode) {
	case "", "none":
		// 不写 DEFAULT
	case "null":
		if def.NotNull {
			return "", fmt.Errorf("字段 %s 为 NOT NULL，不能使用 NULL 默认值", def.Name)
		}
		b.WriteString(" DEFAULT NULL")
	case "value":
		b.WriteString(" DEFAULT " + QuoteString(def.DefaultValue))
	case "expr":
		expr := strings.TrimSpace(def.DefaultValue)
		if !exprDefaultRe.MatchString(expr) {
			return "", fmt.Errorf("字段 %s 的默认值表达式不在允许范围内", def.Name)
		}
		b.WriteString(" DEFAULT " + strings.ToUpper(expr))
	default:
		return "", fmt.Errorf("字段 %s 的默认值模式无效", def.Name)
	}
	if def.AutoIncrement {
		b.WriteString(" AUTO_INCREMENT")
	}
	if def.Comment != "" {
		b.WriteString(" COMMENT " + QuoteString(def.Comment))
	}
	return b.String(), nil
}

func indexSQL(def IndexDef) (string, error) {
	if len(def.Columns) == 0 {
		return "", errors.New("索引至少需要包含一列")
	}
	var cols []string
	for _, c := range def.Columns {
		if err := ValidateIdent(c.Name); err != nil {
			return "", fmt.Errorf("索引列名无效: %s", err.Error())
		}
		s := QuoteIdent(c.Name)
		if c.Length > 0 {
			s += fmt.Sprintf("(%d)", c.Length)
		}
		if c.Desc {
			s += " DESC"
		}
		cols = append(cols, s)
	}
	colList := "(" + strings.Join(cols, ", ") + ")"
	if def.Primary || strings.EqualFold(def.Name, "PRIMARY") {
		return "PRIMARY KEY " + colList, nil
	}
	if err := ValidateIdent(def.Name); err != nil {
		return "", fmt.Errorf("索引名无效: %s", err.Error())
	}
	kw := "INDEX"
	if def.Unique {
		kw = "UNIQUE INDEX"
	}
	return kw + " " + QuoteIdent(def.Name) + " " + colList, nil
}

func tableRef(schema, table string) (string, error) {
	if err := ValidateIdent(schema); err != nil {
		return "", fmt.Errorf("数据库名无效: %s", err.Error())
	}
	if err := ValidateIdent(table); err != nil {
		return "", fmt.Errorf("表名无效: %s", err.Error())
	}
	return QuoteIdent(schema) + "." + QuoteIdent(table), nil
}

// BuildAlterSQL 把结构变更动作转换为明确的 SQL 语句列表（预览与执行使用同一份生成逻辑）。
func BuildAlterSQL(schema, table string, ops []AlterOp) ([]string, error) {
	if _, err := tableRef(schema, table); err != nil {
		return nil, err
	}
	if len(ops) == 0 {
		return nil, errors.New("没有需要执行的结构变更")
	}
	curTable := table
	var out []string
	for _, op := range ops {
		ref, err := tableRef(schema, curTable)
		if err != nil {
			return nil, err
		}
		switch op.Action {
		case "add_column":
			if op.Column == nil {
				return nil, errors.New("缺少列定义")
			}
			clause, err := columnClauseSQL(*op.Column)
			if err != nil {
				return nil, err
			}
			pos, err := positionSQL(op.Column.First, op.Column.After)
			if err != nil {
				return nil, err
			}
			out = append(out, "ALTER TABLE "+ref+" ADD COLUMN "+clause+pos)
		case "modify_column":
			if op.Column == nil {
				return nil, errors.New("缺少列定义")
			}
			clause, err := columnClauseSQL(*op.Column)
			if err != nil {
				return nil, err
			}
			pos, err := positionSQL(op.Column.First, op.Column.After)
			if err != nil {
				return nil, err
			}
			if op.OriginalName != "" && op.OriginalName != op.Column.Name {
				if err := ValidateIdent(op.OriginalName); err != nil {
					return nil, fmt.Errorf("原字段名无效: %s", err.Error())
				}
				out = append(out, "ALTER TABLE "+ref+" CHANGE COLUMN "+QuoteIdent(op.OriginalName)+" "+clause+pos)
			} else {
				out = append(out, "ALTER TABLE "+ref+" MODIFY COLUMN "+clause+pos)
			}
		case "drop_column":
			if err := ValidateIdent(op.Name); err != nil {
				return nil, fmt.Errorf("字段名无效: %s", err.Error())
			}
			out = append(out, "ALTER TABLE "+ref+" DROP COLUMN "+QuoteIdent(op.Name))
		case "add_index":
			if op.Index == nil {
				return nil, errors.New("缺少索引定义")
			}
			clause, err := indexSQL(*op.Index)
			if err != nil {
				return nil, err
			}
			out = append(out, "ALTER TABLE "+ref+" ADD "+clause)
		case "drop_index":
			name := op.Name
			if name == "" && op.Index != nil {
				name = op.Index.Name
			}
			if strings.EqualFold(name, "PRIMARY") {
				out = append(out, "ALTER TABLE "+ref+" DROP PRIMARY KEY")
				break
			}
			if err := ValidateIdent(name); err != nil {
				return nil, fmt.Errorf("索引名无效: %s", err.Error())
			}
			out = append(out, "ALTER TABLE "+ref+" DROP INDEX "+QuoteIdent(name))
		case "rename_table":
			if err := ValidateIdent(op.NewName); err != nil {
				return nil, fmt.Errorf("新表名无效: %s", err.Error())
			}
			if op.NewName == curTable {
				return nil, errors.New("新表名与原表名相同")
			}
			out = append(out, "RENAME TABLE "+ref+" TO "+QuoteIdent(schema)+"."+QuoteIdent(op.NewName))
			curTable = op.NewName
		case "comment":
			out = append(out, "ALTER TABLE "+ref+" COMMENT = "+QuoteString(op.Comment))
		default:
			return nil, fmt.Errorf("不支持的结构变更动作: %s", op.Action)
		}
	}
	return out, nil
}

// CreateTableRequest 是新建表的定义。
type CreateTableRequest struct {
	Name    string      `json:"name"`
	Comment string      `json:"comment"`
	Columns []ColumnDef `json:"columns"`
	Indexes []IndexDef  `json:"indexes"`
}

// BuildCreateTableSQL 生成建表语句。
func BuildCreateTableSQL(schema string, req CreateTableRequest) (string, error) {
	if err := ValidateIdent(schema); err != nil {
		return "", fmt.Errorf("数据库名无效: %s", err.Error())
	}
	if err := ValidateIdent(req.Name); err != nil {
		return "", fmt.Errorf("表名无效: %s", err.Error())
	}
	if len(req.Columns) == 0 {
		return "", errors.New("至少需要定义一个字段")
	}
	var parts []string
	seenCol := map[string]bool{}
	for _, c := range req.Columns {
		clause, err := columnClauseSQL(c)
		if err != nil {
			return "", err
		}
		key := strings.ToLower(c.Name)
		if seenCol[key] {
			return "", fmt.Errorf("字段名重复: %s", c.Name)
		}
		seenCol[key] = true
		parts = append(parts, "  "+clause)
	}
	for _, ix := range req.Indexes {
		clause, err := indexSQL(ix)
		if err != nil {
			return "", err
		}
		parts = append(parts, "  "+clause)
	}
	var b strings.Builder
	b.WriteString("CREATE TABLE " + QuoteIdent(schema) + "." + QuoteIdent(req.Name) + " (\n")
	b.WriteString(strings.Join(parts, ",\n"))
	b.WriteString("\n) ENGINE=InnoDB")
	if req.Comment != "" {
		b.WriteString(" COMMENT=" + QuoteString(req.Comment))
	}
	return b.String(), nil
}

// ExecDDL 逐条执行 DDL 语句（调用方已完成权限校验与确认）。
func ExecDDL(ctx context.Context, db *sql.DB, stmts []string) error {
	for _, s := range stmts {
		if _, err := db.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("%s\n语句: %s", FriendlyError(err), s)
		}
	}
	return nil
}

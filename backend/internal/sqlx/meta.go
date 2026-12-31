package sqlx

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// Database 是一个 schema 的基本信息。System 由 API 层按系统库名单标记，供界面默认折叠。
type Database struct {
	Name      string `json:"name"`
	Charset   string `json:"charset"`
	Collation string `json:"collation"`
	System    bool   `json:"system,omitempty"`
}

// Table 是表或视图的概要信息。
type Table struct {
	Name      string `json:"name"`
	Type      string `json:"type"` // BASE TABLE / VIEW
	Engine    string `json:"engine,omitempty"`
	Rows      int64  `json:"rows"`
	DataSize  int64  `json:"dataSize"`
	IndexSize int64  `json:"indexSize"`
	Comment   string `json:"comment,omitempty"`
	Collation string `json:"collation,omitempty"`
}

// Column 是字段的完整定义。
type Column struct {
	Position      int     `json:"position"`
	Name          string  `json:"name"`
	Type          string  `json:"type"`     // COLUMN_TYPE，如 varchar(255)
	DataType      string  `json:"dataType"` // DATA_TYPE，如 varchar
	Nullable      bool    `json:"nullable"`
	Default       *string `json:"default"` // nil 表示无默认值
	Extra         string  `json:"extra"`
	Key           string  `json:"key"`
	Comment       string  `json:"comment"`
	Charset       string  `json:"charset,omitempty"`
	Collation     string  `json:"collation,omitempty"`
	AutoIncrement bool    `json:"autoIncrement"`
	Generated     bool    `json:"generated"`
}

type IndexColumn struct {
	Name   string `json:"name"`
	Length int    `json:"length,omitempty"`
	Desc   bool   `json:"desc,omitempty"`
}

type Index struct {
	Name    string        `json:"name"`
	Unique  bool          `json:"unique"`
	Type    string        `json:"type"`
	Columns []IndexColumn `json:"columns"`
}

type TableStructure struct {
	Columns       []Column `json:"columns"`
	Indexes       []Index  `json:"indexes"`
	PrimaryKey    []string `json:"primaryKey"`
	AutoIncrement string   `json:"autoIncrement,omitempty"`
	Comment       string   `json:"comment"`
	Engine        string   `json:"engine,omitempty"`
	Collation     string   `json:"collation,omitempty"`
	DDL           string   `json:"ddl"`
}

// Version 返回数据库版本字符串。
func Version(ctx context.Context, db *sql.DB) (string, error) {
	var v string
	if err := db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&v); err != nil {
		return "", err
	}
	return v, nil
}

// canViewDatabase 探测当前账号能否查看指定库。带 LIKE 的 SHOW TABLES 会先做库级权限校验，
// 无权限时返回 1044；只凭全局 SHOW DATABASES 权限、实际无权访问的库需要据此剔除。
func canViewDatabase(ctx context.Context, db *sql.DB, name string) (bool, error) {
	rows, err := db.QueryContext(ctx, "SHOW TABLES FROM "+QuoteIdent(name)+" LIKE 'qn-probe-none'")
	if err != nil {
		var me *mysql.MySQLError
		if errors.As(err, &me) && (me.Number == 1044 || me.Number == 1142 || me.Number == 1049) {
			return false, nil
		}
		return false, err
	}
	defer rows.Close()
	return true, rows.Err()
}

// ListDatabases 返回当前账号实际可访问的数据库（SCHEMATA 在拥有全局 SHOW DATABASES 权限时会列出无权访问的库）。
func ListDatabases(ctx context.Context, db *sql.DB) ([]Database, error) {
	rows, err := db.QueryContext(ctx, `SELECT SCHEMA_NAME, COALESCE(DEFAULT_CHARACTER_SET_NAME,''), COALESCE(DEFAULT_COLLATION_NAME,'')
		FROM information_schema.SCHEMATA ORDER BY SCHEMA_NAME`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := []Database{}
	for rows.Next() {
		var d Database
		if err := rows.Scan(&d.Name, &d.Charset, &d.Collation); err != nil {
			return nil, err
		}
		all = append(all, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	out := make([]Database, 0, len(all))
	for _, d := range all {
		ok, err := canViewDatabase(ctx, db, d.Name)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, d)
		}
	}
	return out, nil
}

// DatabaseDDL 返回 SHOW CREATE DATABASE 的语句。
func DatabaseDDL(ctx context.Context, db *sql.DB, name string) (string, error) {
	var dbName, ddl string
	if err := db.QueryRowContext(ctx, "SHOW CREATE DATABASE "+QuoteIdent(name)).Scan(&dbName, &ddl); err != nil {
		return "", err
	}
	return ddl, nil
}

func ListObjects(ctx context.Context, db *sql.DB, schema string) ([]Table, error) {
	rows, err := db.QueryContext(ctx, `SELECT TABLE_NAME, TABLE_TYPE, COALESCE(ENGINE,''),
		COALESCE(TABLE_ROWS,0), COALESCE(DATA_LENGTH,0), COALESCE(INDEX_LENGTH,0),
		COALESCE(TABLE_COMMENT,''), COALESCE(TABLE_COLLATION,'')
		FROM information_schema.TABLES WHERE TABLE_SCHEMA = ?
		ORDER BY CASE WHEN TABLE_TYPE = 'VIEW' THEN 1 ELSE 0 END, TABLE_NAME`, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Table{}
	for rows.Next() {
		var t Table
		if err := rows.Scan(&t.Name, &t.Type, &t.Engine, &t.Rows, &t.DataSize, &t.IndexSize, &t.Comment, &t.Collation); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TableKind 返回对象类型（BASE TABLE / VIEW）。
func TableKind(ctx context.Context, db *sql.DB, schema, table string) (string, error) {
	var kind string
	err := db.QueryRowContext(ctx, `SELECT TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?`, schema, table).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("表或视图 %s.%s 不存在", schema, table)
	}
	return kind, err
}

// TableDDL 返回 SHOW CREATE TABLE / VIEW 的 DDL。
func TableDDL(ctx context.Context, db *sql.DB, schema, table string) (kind, ddl string, err error) {
	kind, err = TableKind(ctx, db, schema, table)
	if err != nil {
		return "", "", err
	}
	if strings.Contains(strings.ToUpper(kind), "VIEW") {
		rows, err := db.QueryContext(ctx, "SHOW CREATE VIEW "+QuoteIdent(schema)+"."+QuoteIdent(table))
		if err != nil {
			return kind, "", err
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			return kind, "", err
		}
		if rows.Next() {
			vals := make([]sql.NullString, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return kind, "", err
			}
			for i, c := range cols {
				if strings.EqualFold(c, "Create View") {
					return kind, vals[i].String, nil
				}
			}
		}
		return kind, "", errors.New("未能读取视图定义")
	}
	rows, err := db.QueryContext(ctx, "SHOW CREATE TABLE "+QuoteIdent(schema)+"."+QuoteIdent(table))
	if err != nil {
		return kind, "", err
	}
	defer rows.Close()
	if rows.Next() {
		var name, create string
		if err := rows.Scan(&name, &create); err != nil {
			return kind, "", err
		}
		return kind, create, nil
	}
	return kind, "", errors.New("未能读取建表语句")
}

// TableStructure 读取字段、索引、主键与建表 SQL。
// IsGeneratedExtra 判断列的 EXTRA 是否表示生成列。
// 注意 MySQL 8 会给 DEFAULT CURRENT_TIMESTAMP 等默认值列标记 DEFAULT_GENERATED，不能当作生成列。
func IsGeneratedExtra(extra string) bool {
	u := strings.ToUpper(extra)
	u = strings.ReplaceAll(u, "DEFAULT_GENERATED", "")
	return strings.Contains(u, "GENERATED") || strings.Contains(u, "VIRTUAL") || strings.Contains(u, "STORED") || strings.Contains(u, "PERSISTENT")
}

func GetTableStructure(ctx context.Context, db *sql.DB, schema, table string) (*TableStructure, error) {
	_, ddl, err := TableDDL(ctx, db, schema, table)
	if err != nil {
		return nil, err
	}
	st := &TableStructure{DDL: ddl}

	// 字段
	rows, err := db.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, DATA_TYPE, IS_NULLABLE, COLUMN_DEFAULT, EXTRA,
		COALESCE(COLUMN_KEY,''), COALESCE(COLUMN_COMMENT,''), COALESCE(CHARACTER_SET_NAME,''), COALESCE(COLLATION_NAME,''), ORDINAL_POSITION
		FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, schema, table)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c Column
		var nullable string
		var def sql.NullString
		if err := rows.Scan(&c.Name, &c.Type, &c.DataType, &nullable, &def, &c.Extra, &c.Key, &c.Comment, &c.Charset, &c.Collation, &c.Position); err != nil {
			rows.Close()
			return nil, err
		}
		c.Nullable = nullable == "YES"
		if def.Valid {
			v := def.String
			c.Default = &v
		}
		upper := strings.ToUpper(c.Extra)
		c.AutoIncrement = strings.Contains(upper, "AUTO_INCREMENT")
		c.Generated = IsGeneratedExtra(c.Extra)
		if c.AutoIncrement {
			st.AutoIncrement = c.Name
		}
		st.Columns = append(st.Columns, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	// 索引
	idxRows, err := db.QueryContext(ctx, `SELECT INDEX_NAME, NON_UNIQUE, COLUMN_NAME, COALESCE(SUB_PART,0), COALESCE(INDEX_TYPE,''), COALESCE(COLLATION,'')
		FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		ORDER BY CASE WHEN INDEX_NAME = 'PRIMARY' THEN 0 ELSE 1 END, INDEX_NAME, SEQ_IN_INDEX`, schema, table)
	if err != nil {
		return nil, err
	}
	defer idxRows.Close()
	byName := map[string]*Index{}
	var order []string
	for idxRows.Next() {
		var name, col, idxType, coll string
		var nonUnique, subPart int
		if err := idxRows.Scan(&name, &nonUnique, &col, &subPart, &idxType, &coll); err != nil {
			return nil, err
		}
		ix, ok := byName[name]
		if !ok {
			ix = &Index{Name: name, Unique: nonUnique == 0, Type: idxType}
			byName[name] = ix
			order = append(order, name)
		}
		ix.Columns = append(ix.Columns, IndexColumn{Name: col, Length: subPart, Desc: coll == "D"})
	}
	if err := idxRows.Err(); err != nil {
		return nil, err
	}
	for _, name := range order {
		ix := byName[name]
		st.Indexes = append(st.Indexes, *ix)
		if name == "PRIMARY" {
			for _, c := range ix.Columns {
				st.PrimaryKey = append(st.PrimaryKey, c.Name)
			}
		}
	}

	// 表信息（引擎/排序规则/注释）
	var comment, engine, collation string
	err = db.QueryRowContext(ctx, `SELECT COALESCE(TABLE_COMMENT,''), COALESCE(ENGINE,''), COALESCE(TABLE_COLLATION,'')
		FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?`, schema, table).Scan(&comment, &engine, &collation)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	st.Comment = comment
	st.Engine = engine
	st.Collation = collation
	return st, nil
}

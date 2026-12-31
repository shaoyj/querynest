package sqlx

import (
	"reflect"
	"strings"
	"testing"
)

func filterTestTableInfo() *tableInfo {
	cols := []Column{
		{Name: "id", DataType: "int"},
		{Name: "name", DataType: "varchar"},
		{Name: "age", DataType: "int"},
	}
	ti := &tableInfo{columns: cols}
	ti.colMap = map[string]*Column{}
	for i := range cols {
		ti.colMap[cols[i].Name] = &cols[i]
	}
	return ti
}

func TestWhereBuilderFilterLogic(t *testing.T) {
	ti := filterTestTableInfo()
	cases := []struct {
		name       string
		req        RowsQuery
		wantWhere  string
		wantArgs   []any
		wantErrMsg string
	}{
		{
			name: "default AND",
			req: RowsQuery{Filters: []Filter{
				{Column: "age", Op: ">", Value: "18"},
				{Column: "name", Op: "like", Value: "张"},
			}},
			wantWhere: " WHERE `age` > ? AND `name` LIKE ?",
			wantArgs:  []any{"18", "%张%"},
		},
		{
			name: "explicit AND",
			req: RowsQuery{FilterLogic: "AND", Filters: []Filter{
				{Column: "age", Op: ">", Value: "18"},
				{Column: "id", Op: "is null"},
			}},
			wantWhere: " WHERE `age` > ? AND `id` IS NULL",
			wantArgs:  []any{"18"},
		},
		{
			name: "OR combines filters as a group",
			req: RowsQuery{FilterLogic: "or", Filters: []Filter{
				{Column: "age", Op: ">", Value: "18"},
				{Column: "name", Op: "=", Value: "张三"},
			}},
			wantWhere: " WHERE (`age` > ? OR `name` = ?)",
			wantArgs:  []any{"18", "张三"},
		},
		{
			name: "OR filters still AND with search",
			req: RowsQuery{FilterLogic: "or", Search: "x", Filters: []Filter{
				{Column: "age", Op: ">", Value: "18"},
				{Column: "id", Op: "=", Value: "1"},
			}},
			wantWhere: " WHERE (`age` > ? OR `id` = ?) AND (`name` LIKE ?)",
			wantArgs:  []any{"18", "1", "%x%"},
		},
		{
			name:       "invalid logic",
			req:        RowsQuery{FilterLogic: "xor", Filters: []Filter{{Column: "id", Op: "=", Value: "1"}}},
			wantErrMsg: "不支持的筛选组合方式",
		},
		{
			name:       "unknown column",
			req:        RowsQuery{Filters: []Filter{{Column: "nope", Op: "=", Value: "1"}}},
			wantErrMsg: "筛选字段不存在",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			where, args, err := whereBuilder(ti, tc.req)
			if tc.wantErrMsg != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErrMsg) {
					t.Fatalf("err=%v want contains %q", err, tc.wantErrMsg)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if where != tc.wantWhere {
				t.Fatalf("where=%q want %q", where, tc.wantWhere)
			}
			if !reflect.DeepEqual(args, tc.wantArgs) {
				t.Fatalf("args=%v want %v", args, tc.wantArgs)
			}
		})
	}
}

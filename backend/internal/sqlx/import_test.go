package sqlx

import (
	"strings"
	"testing"
)

func testTableInfo() *tableInfo {
	cols := []Column{
		{Name: "id", DataType: "int", AutoIncrement: true},
		{Name: "name", DataType: "varchar"},
		{Name: "note", DataType: "varchar"},
		{Name: "full_name", DataType: "varchar", Generated: true},
	}
	ti := &tableInfo{columns: cols, colMap: map[string]*Column{}}
	for i := range ti.columns {
		c := &ti.columns[i]
		ti.colMap[c.Name] = c
		ti.colMap[strings.ToLower(c.Name)] = c
	}
	return ti
}

func TestPlanCSVImportWithHeader(t *testing.T) {
	csv := "\uFEFFID,Name,note\r\n1,张三,\"含,逗号\"\r\n2,李四,\r\n"
	plan, err := planCSVImport(testTableInfo(), csv, ImportOptions{HasHeader: true, EmptyAsNull: true})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if strings.Join(plan.columns, ",") != "id,name,note" {
		t.Fatalf("columns=%v", plan.columns)
	}
	if len(plan.rows) != 2 {
		t.Fatalf("rows=%d", len(plan.rows))
	}
	if plan.rows[0][1] != "张三" || plan.rows[0][2] != "含,逗号" {
		t.Fatalf("row0=%v", plan.rows[0])
	}
	if plan.rows[1][2] != nil {
		t.Fatalf("empty field should be NULL, got %#v", plan.rows[1][2])
	}
}

func TestPlanCSVImportValidate(t *testing.T) {
	ti := testTableInfo()
	cases := []struct {
		name string
		csv  string
		opt  ImportOptions
		want string
	}{
		{"empty", "  ", ImportOptions{HasHeader: true}, "CSV 内容为空"},
		{"only header", "id,name\n", ImportOptions{HasHeader: true}, "没有可导入的数据行"},
		{"unknown header", "id,missing\n1,2\n", ImportOptions{HasHeader: true}, "不是表字段"},
		{"duplicate header", "id,ID\n1,2\n", ImportOptions{HasHeader: true}, "重复"},
		{"generated column", "id,full_name\n1,x\n", ImportOptions{HasHeader: true}, "生成列"},
		{"column count", "id,name,note\n1,2\n", ImportOptions{HasHeader: true}, "期望 3 列"},
		{"no header count", "1,张三\n", ImportOptions{HasHeader: false}, "期望 3 列"},
	}
	for _, tc := range cases {
		_, err := planCSVImport(ti, tc.csv, tc.opt)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err=%v want contains %q", tc.name, err, tc.want)
		}
	}
}

func TestPlanCSVImportNoHeader(t *testing.T) {
	plan, err := planCSVImport(testTableInfo(), "3,王五,\n", ImportOptions{HasHeader: false, EmptyAsNull: false})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if strings.Join(plan.columns, ",") != "id,name,note" {
		t.Fatalf("columns=%v", plan.columns)
	}
	if plan.rows[0][2] != "" {
		t.Fatalf("EmptyAsNull=false should keep empty string, got %#v", plan.rows[0][2])
	}
}

func TestPlanCSVImportSemicolon(t *testing.T) {
	plan, err := planCSVImport(testTableInfo(), "id;name\n1;a\n", ImportOptions{HasHeader: true, Delimiter: ';'})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.rows) != 1 || plan.rows[0][1] != "a" {
		t.Fatalf("rows=%v", plan.rows)
	}
}

func TestParseDelimiter(t *testing.T) {
	if r, err := ParseDelimiter(""); err != nil || r != ',' {
		t.Fatalf("default delimiter: %v %v", r, err)
	}
	if r, err := ParseDelimiter(`\t`); err != nil || r != '\t' {
		t.Fatalf("tab delimiter: %v %v", r, err)
	}
	if _, err := ParseDelimiter(";;"); err == nil {
		t.Fatal("expected error for two-char delimiter")
	}
	if _, err := ParseDelimiter(`"`); err == nil {
		t.Fatal("expected error for quote delimiter")
	}
}

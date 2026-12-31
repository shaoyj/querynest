package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func readZip(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		out[f.Name] = string(b)
	}
	return out
}

func TestWriteWorkbook(t *testing.T) {
	var buf bytes.Buffer
	sheet := Sheet{
		Name:    "结果",
		Columns: []string{"id", "name", "score"},
		Rows: [][]any{
			{json.Number("1"), "张三 & <co>", json.Number("95.5")},
			{json.Number("2"), "line1\nline2", true},
			{nil, "", map[string]any{"k": "v"}},
		},
	}
	if err := Write(&buf, sheet); err != nil {
		t.Fatalf("Write: %v", err)
	}
	files := readZip(t, buf.Bytes())
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml", "xl/worksheets/sheet1.xml"} {
		if files[name] == "" {
			t.Fatalf("missing entry %s", name)
		}
	}
	if !strings.Contains(files["xl/workbook.xml"], `name="结果"`) {
		t.Fatalf("sheet name not in workbook: %s", files["xl/workbook.xml"])
	}
	sheetXML := files["xl/worksheets/sheet1.xml"]
	checks := []string{
		`<c r="A1" s="1" t="inlineStr"><is><t xml:space="preserve">id</t></is></c>`,
		`<c r="A2"><v>1</v></c>`,
		`张三 &amp; &lt;co&gt;`,
		`<c r="C2"><v>95.5</v></c>`,
		`<c r="C3" t="b"><v>1</v></c>`,
		`<c r="C4" t="inlineStr"><is><t xml:space="preserve">{"k":"v"}</t></is></c>`,
		`state="frozen"`,
	}
	for _, want := range checks {
		if !strings.Contains(sheetXML, want) {
			t.Errorf("sheet xml missing %q", want)
		}
	}
	if strings.Contains(sheetXML, `r="A4"`) {
		t.Errorf("nil cell should be omitted: %s", sheetXML)
	}
}

func TestWriteRejectsColumnMismatch(t *testing.T) {
	var buf bytes.Buffer
	err := Write(&buf, Sheet{Columns: []string{"a", "b"}, Rows: [][]any{{"only-one"}}})
	if err == nil {
		t.Fatal("expected mismatched row error")
	}
	if buf.Len() != 0 {
		t.Fatalf("partial bytes written: %d", buf.Len())
	}
}

func TestSheetNameSanitized(t *testing.T) {
	cases := map[string]string{
		"":         "Sheet1",
		"a/b:c":    "a_b_c",
		"'quoted'": "quoted",
	}
	for in, want := range cases {
		if got := sheetName(in); got != want {
			t.Errorf("sheetName(%q)=%q want %q", in, got, want)
		}
	}
	long := strings.Repeat("表", 40)
	if r := []rune(sheetName(long)); len(r) != 31 {
		t.Errorf("long sheet name length=%d", len(r))
	}
}

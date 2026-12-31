// Package xlsx 生成最小可用的单工作表 Excel（.xlsx）工作簿，只依赖 Go 标准库。
// 支持表头加粗、首行冻结、列宽自适应；数字保持数值类型，其余为内联字符串。
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	maxCellRunes   = 32767
	maxColumnWidth = 60
	minColumnWidth = 10
)

// Sheet 描述要写入的单张工作表。
type Sheet struct {
	Name    string
	Columns []string
	Rows    [][]any
}

// Write 把工作表写为完整的 .xlsx 字节流；任何错误都不会返回半截文件。
func Write(w io.Writer, s Sheet) error {
	if len(s.Columns) == 0 {
		return errors.New("导出列不能为空")
	}
	cols := make([][]cell, 0, len(s.Rows))
	widths := make([]int, len(s.Columns))
	for i, name := range s.Columns {
		widths[i] = displayWidth(name)
	}
	for _, row := range s.Rows {
		if len(row) != len(s.Columns) {
			return fmt.Errorf("每行数据列数必须与表头一致（期望 %d，实际 %d）", len(s.Columns), len(row))
		}
		out := make([]cell, len(row))
		for i, v := range row {
			c := classify(v)
			out[i] = c
			if w := c.width(); w > widths[i] {
				widths[i] = w
			}
		}
		cols = append(cols, out)
	}
	for i, w := range widths {
		if w < minColumnWidth {
			w = minColumnWidth
		}
		if w > maxColumnWidth {
			w = maxColumnWidth
		}
		widths[i] = w + 2
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	now := time.Now()
	files := []struct {
		name string
		body string
	}{
		{"[Content_Types].xml", contentTypesXML},
		{"_rels/.rels", rootRelsXML},
		{"xl/workbook.xml", workbookXML(sheetName(s.Name))},
		{"xl/_rels/workbook.xml.rels", workbookRelsXML},
		{"xl/styles.xml", stylesXML},
		{"xl/worksheets/sheet1.xml", sheetXML(s.Columns, cols, widths)},
	}
	for _, f := range files {
		hdr := &zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: now}
		fw, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, f.body); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}

type cell struct {
	kind byte // 0 空, 'n' 数值, 'b' 布尔, 's' 文本
	text string
}

func (c cell) width() int {
	if c.kind == 0 {
		return 0
	}
	return displayWidth(c.text)
}

func classify(v any) cell {
	switch x := v.(type) {
	case nil:
		return cell{}
	case string:
		if x == "" {
			return cell{kind: 's'}
		}
		return cell{kind: 's', text: cleanXML(x)}
	case bool:
		if x {
			return cell{kind: 'b', text: "1"}
		}
		return cell{kind: 'b', text: "0"}
	case json.Number:
		return numberCell(string(x))
	case float64:
		return floatCell(x)
	case float32:
		return floatCell(float64(x))
	case int:
		return numberCell(strconv.Itoa(x))
	case int64:
		return numberCell(strconv.FormatInt(x, 10))
	case int32:
		return numberCell(strconv.FormatInt(int64(x), 10))
	case uint64:
		return numberCell(strconv.FormatUint(x, 10))
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return cell{kind: 's', text: cleanXML(fmt.Sprint(v))}
		}
		return cell{kind: 's', text: cleanXML(string(raw))}
	}
}

func numberCell(n string) cell {
	// 只接受普通十进制数或科学计数法，避免把非数字内容写成数值单元格。
	if _, err := strconv.ParseFloat(n, 64); err != nil {
		return cell{kind: 's', text: cleanXML(n)}
	}
	return cell{kind: 'n', text: clampCell(n)}
}

func floatCell(f float64) cell {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return cell{kind: 's', text: strconv.FormatFloat(f, 'g', -1, 64)}
	}
	return cell{kind: 'n', text: strconv.FormatFloat(f, 'g', -1, 64)}
}

func clampCell(s string) string {
	r := []rune(s)
	if len(r) > maxCellRunes {
		return string(r[:maxCellRunes])
	}
	return s
}

// cleanXML 去除 XML 1.0 不允许的控制字符并截断超长单元格内容。
func cleanXML(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isValidXMLChar(r) {
			b.WriteRune(r)
		}
	}
	return clampCell(b.String())
}

func isValidXMLChar(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' ||
		(r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF)
}

func displayWidth(s string) int {
	if s == "" {
		return 0
	}
	n := 0
	for _, r := range s {
		if r == '\n' || r == '\r' {
			continue
		}
		if r > 0xFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func esc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func escAttr(s string) string {
	return strings.ReplaceAll(esc(s), `"`, "&quot;")
}

func sheetName(name string) string {
	clean := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) || r < 0x20 {
			return '_'
		}
		return r
	}, name)
	clean = strings.Trim(strings.TrimSpace(clean), "'")
	if clean == "" {
		clean = "Sheet1"
	}
	r := []rune(clean)
	if len(r) > 31 {
		clean = string(r[:31])
	}
	return clean
}

func colRef(index int) string {
	var b [8]byte
	i := len(b)
	for index > 0 {
		index--
		i--
		b[i] = byte('A' + index%26)
		index /= 26
	}
	return string(b[i:])
}

func sheetXML(columns []string, rows [][]cell, widths []int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	b.WriteString(fmt.Sprintf(`<dimension ref="A1:%s%d"/>`, colRef(len(columns)), len(rows)+1))
	b.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	b.WriteString(`<sheetFormatPr defaultRowHeight="15"/>`)
	b.WriteString(`<cols>`)
	for i, w := range widths {
		idx := i + 1
		b.WriteString(fmt.Sprintf(`<col min="%d" max="%d" width="%d" customWidth="1"/>`, idx, idx, w))
	}
	b.WriteString(`</cols>`)
	b.WriteString(`<sheetData>`)
	writeRow(&b, 1, headerRow(columns), true)
	for i, row := range rows {
		writeRow(&b, i+2, row, false)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return b.String()
}

func headerRow(columns []string) []cell {
	out := make([]cell, len(columns))
	for i, name := range columns {
		out[i] = cell{kind: 's', text: cleanXML(name)}
	}
	return out
}

func writeRow(b *strings.Builder, rowNum int, cells []cell, header bool) {
	if len(cells) == 0 {
		b.WriteString(fmt.Sprintf(`<row r="%d"/>`, rowNum))
		return
	}
	fmt.Fprintf(b, `<row r="%d">`, rowNum)
	for i, c := range cells {
		if c.kind == 0 {
			continue
		}
		ref := colRef(i + 1)
		style := ""
		if header {
			style = ` s="1"`
		}
		switch c.kind {
		case 'n':
			fmt.Fprintf(b, `<c r="%s%d"%s><v>%s</v></c>`, ref, rowNum, style, esc(c.text))
		case 'b':
			fmt.Fprintf(b, `<c r="%s%d"%s t="b"><v>%s</v></c>`, ref, rowNum, style, c.text)
		default:
			fmt.Fprintf(b, `<c r="%s%d"%s t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, rowNum, style, esc(c.text))
		}
	}
	b.WriteString(`</row>`)
}

const contentTypesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
</Types>`

const rootRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`

func workbookXML(name string) string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
		`<sheets><sheet name="` + escAttr(name) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`
}

const workbookRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`

const stylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>
<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>
<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>
<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>
<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs>
<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>
</styleSheet>`

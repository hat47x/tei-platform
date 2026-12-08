package reportmedia

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

const maxTemplateBytes = 32 << 20

// ErrInvalidTemplate reports an unusable XLSX template.
var ErrInvalidTemplate = errors.New("invalid XLSX template")

type templateCell struct {
	Ref     string       `xml:"r,attr"`
	Type    string       `xml:"t,attr"`
	Value   string       `xml:"v"`
	Formula *struct{}    `xml:"f"`
	Inline  templateText `xml:"is"`
}
type templateText struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (s templateText) value() string {
	v := s.Text
	for _, r := range s.Runs {
		v += r.Text
	}
	return v
}

type templateRow struct {
	Number int            `xml:"r,attr"`
	Cells  []templateCell `xml:"c"`
}

// XLSXIntoTemplate writes one document table and the document's notes into the
// caller's XLSX template workbook, keeping the template's own form.
func XLSXIntoTemplate(table Table, notes []string, template []byte) ([]byte, error) {
	fail := func(format string, args ...any) ([]byte, error) {
		return nil, fmt.Errorf("%w: %s", ErrInvalidTemplate, fmt.Sprintf(format, args...))
	}
	if len(template) > maxTemplateBytes {
		return fail("template exceeds 32 MiB")
	}
	for _, row := range table.Rows {
		if len(row) != len(table.Columns) {
			return nil, fmt.Errorf("table row has %d cells for %d columns", len(row), len(table.Columns))
		}
	}
	if len(table.Columns) == 0 {
		return nil, fmt.Errorf("table has no columns")
	}
	z, err := zip.NewReader(bytes.NewReader(template), int64(len(template)))
	if err != nil {
		return fail("read zip: %v", err)
	}
	files := map[string]*zip.File{}
	for _, f := range z.File {
		if files[f.Name] != nil {
			return fail("duplicate entry %s", f.Name)
		}
		files[f.Name] = f
	}
	read := func(name string) ([]byte, error) {
		f := files[name]
		if f == nil {
			return nil, fmt.Errorf("missing %s", name)
		}
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		defer r.Close()
		return io.ReadAll(io.LimitReader(r, maxTemplateBytes+1))
	}
	wb, err := read("xl/workbook.xml")
	if err != nil {
		return fail("%v", err)
	}
	var workbook struct {
		Sheets []struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err = xml.Unmarshal(wb, &workbook); err != nil || len(workbook.Sheets) == 0 || workbook.Sheets[0].ID == "" {
		return fail("invalid workbook mapping")
	}
	rel, err := read("xl/_rels/workbook.xml.rels")
	if err != nil {
		return fail("%v", err)
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Type   string `xml:"Type,attr"`
			Mode   string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if err = xml.Unmarshal(rel, &rels); err != nil {
		return fail("invalid workbook relationships: %v", err)
	}
	sheetName := ""
	sharedName := ""
	for _, r := range rels.Items {
		if r.Mode == "External" {
			continue
		}
		target := strings.TrimPrefix(path.Clean("/xl/"+strings.TrimPrefix(r.Target, "/xl/")), "/")
		if strings.HasPrefix(r.Target, "/") {
			target = strings.TrimPrefix(path.Clean(r.Target), "/")
		}
		if r.ID == workbook.Sheets[0].ID && strings.HasSuffix(r.Type, "/worksheet") {
			sheetName = target
		}
		if strings.HasSuffix(r.Type, "/sharedStrings") {
			sharedName = target
		}
	}
	if sheetName == "" {
		return fail("first worksheet mapping missing")
	}
	sheet, err := read(sheetName)
	if err != nil {
		return fail("%v", err)
	}
	if len(sheet) > maxTemplateBytes {
		return fail("worksheet too large")
	}
	if sharedName == "" && files["xl/sharedStrings.xml"] != nil {
		sharedName = "xl/sharedStrings.xml"
	}
	var shared struct {
		Items []templateText `xml:"si"`
	}
	if sharedName != "" {
		b, e := read(sharedName)
		if e != nil {
			return fail("%v", e)
		}
		if len(b) > maxTemplateBytes {
			return fail("shared strings too large")
		}
		if e = xml.Unmarshal(b, &shared); e != nil {
			return fail("invalid shared strings: %v", e)
		}
	}
	var doc struct {
		XMLName xml.Name      `xml:"worksheet"`
		Rows    []templateRow `xml:"sheetData>row"`
	}
	if err = xml.Unmarshal(sheet, &doc); err != nil {
		return fail("invalid worksheet: %v", err)
	}
	header := -1
	last := 0
	startCol := 0
	previous := 0
	for i, row := range doc.Rows {
		n := row.Number
		if n == 0 {
			n = previous + 1
		}
		if n <= previous || n > 1048576 {
			return fail("invalid row number %d", n)
		}
		previous = n
		if n > last {
			last = n
		}
		var values []string
		var cols []int
		prevCol := 0
		for _, c := range row.Cells {
			col := prevCol + 1
			if c.Ref != "" {
				col = 0
				j := 0
				for j < len(c.Ref) && c.Ref[j] >= 'A' && c.Ref[j] <= 'Z' {
					col = col*26 + int(c.Ref[j]-'A'+1)
					j++
				}
				rn, e := strconv.Atoi(c.Ref[j:])
				if col == 0 || col > 16384 || e != nil || rn != n {
					return fail("invalid cell reference %q", c.Ref)
				}
			}
			if col <= prevCol {
				return fail("invalid cell order in row %d", n)
			}
			prevCol = col
			v := c.Value
			if c.Type == "inlineStr" {
				v = c.Inline.value()
			}
			if c.Type == "s" {
				idx, e := strconv.Atoi(v)
				if e != nil || idx < 0 || idx >= len(shared.Items) {
					return fail("invalid shared string in row %d", n)
				}
				v = shared.Items[idx].value()
			}
			if header >= 0 && c.Formula != nil {
				return fail("content in row %d below header", n)
			}
			if v != "" {
				values = append(values, v)
				cols = append(cols, col)
			}
		}
		if header >= 0 && len(values) > 0 {
			return fail("content in row %d below header", n)
		}
		if header < 0 && len(values) == len(table.Columns) {
			match := true
			for j, v := range values {
				if v != table.Columns[j] || cols[j] != cols[0]+j {
					match = false
					break
				}
			}
			if match {
				header = i
				startCol = cols[0]
			}
		}
	}
	if header < 0 {
		return fail("columns not found: %s", strings.Join(table.Columns, ", "))
	}
	if len(table.Rows) > 1048576-last || len(notes) > 1048576-last-len(table.Rows) {
		return fail("rows exceed worksheet limit")
	}
	var rows strings.Builder
	// Data rows and notes are appended, not spliced into the template's rows.
	for i, row := range table.Rows {
		n := last + i + 1
		// The rows inherit the worksheet's own default namespace, which the
		// rewrite requires the template to declare, so no attribute is repeated
		// on every appended row.
		fmt.Fprintf(&rows, `<row r="%d">`, n)
		for j, c := range row {
			fmt.Fprintf(&rows, `<c r="%s%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, columnName(startCol+j), n, xmlEscape(c.Display()))
		}
		rows.WriteString(`</row>`)
	}
	for i, note := range notes {
		n := last + len(table.Rows) + i + 1
		fmt.Fprintf(&rows, `<row r="%d"><c r="%s%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c></row>`, n, columnName(startCol), n, xmlEscape(note))
	}
	rewritten, err := rewriteTemplateSheet(sheet, rows.String())
	if err != nil {
		return fail("invalid worksheet: %v", err)
	}
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	for _, f := range z.File {
		if f.Name != sheetName {
			if err = writer.Copy(f); err != nil {
				return fail("copy %s: %v", f.Name, err)
			}
			continue
		}
		h := f.FileHeader
		w, e := writer.CreateHeader(&h)
		if e != nil {
			return fail("write sheet: %v", e)
		}
		if _, e = w.Write(rewritten); e != nil {
			return fail("write sheet: %v", e)
		}
	}
	if err = writer.Close(); err != nil {
		return fail("write zip: %v", err)
	}
	return out.Bytes(), nil
}

// Preserve original XML bytes between the token boundaries we change.
func rewriteTemplateSheet(sheet []byte, rows string) ([]byte, error) {
	d := xml.NewDecoder(bytes.NewReader(sheet))
	var out bytes.Buffer
	cursor := int64(0)
	depth := 0
	sheetData := false
	found := false
	skip := 0
	for {
		before := d.InputOffset()
		tok, err := d.Token()
		after := d.InputOffset()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 2 && t.Name.Space == xlsxMainNS && t.Name.Local == "dimension" {
				out.Write(sheet[cursor:before])
				skip = depth
			}
			if depth == 2 && t.Name.Space == xlsxMainNS && t.Name.Local == "sheetData" {
				if found {
					return nil, errors.New("multiple sheetData elements")
				}
				found = true
				sheetData = true
				raw := sheet[before:after]
				if bytes.HasSuffix(bytes.TrimSpace(raw), []byte("/>")) {
					out.Write(sheet[cursor:before])
					end := bytes.LastIndex(raw, []byte("/>"))
					out.Write(raw[:end])
					out.WriteByte('>')
					out.WriteString(rows)
					name := strings.Fields(string(raw[1:]))[0]
					name = strings.TrimSuffix(name, "/>")
					out.WriteString("</" + name + ">")
					cursor = after
					sheetData = false
				}
			}
		case xml.EndElement:
			if skip == depth {
				cursor = after
				skip = 0
			}
			if sheetData && depth == 2 && t.Name.Local == "sheetData" {
				out.Write(sheet[cursor:before])
				out.WriteString(rows)
				cursor = before
				sheetData = false
			}
			depth--
		}
	}
	if !found {
		return nil, errors.New("missing sheetData")
	}
	out.Write(sheet[cursor:])
	return out.Bytes(), nil
}

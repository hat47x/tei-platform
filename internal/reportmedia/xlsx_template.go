package reportmedia

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
)

const maxTemplateBytes = 32 << 20

// maxTemplateColumns is the worksheet's own column limit; a value cell to the
// right of a label must land inside it.
const maxTemplateColumns = 16384

// ErrInvalidTemplate reports an unusable XLSX template.
var ErrInvalidTemplate = errors.New("invalid XLSX template")

// invalidTemplate names what the caller must fix about the template.
func invalidTemplate(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidTemplate, fmt.Sprintf(format, args...))
}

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

// XLSXTemplatePlace names the convention the asset's fixed area was drawn
// with: the value sits beside the label (the default) or under it.
type XLSXTemplatePlace string

const (
	PlaceRight XLSXTemplatePlace = "right"
	PlaceBelow XLSXTemplatePlace = "below"
)

// XLSXTemplateFill is what one fill places into a template workbook: the
// repeated table, the fields the asset's fixed area names, and the notes.
// A fill whose table carries no columns places the fields and the notes only.
type XLSXTemplateFill struct {
	Table  Table
	Fields []XLSXTemplateField
	Notes  []string
	// Place is how the asset's fixed area pairs a label with its value.
	// The empty value and PlaceRight fill the cell to the right of the
	// label; PlaceBelow fills the cell under it, one row down, same column.
	Place XLSXTemplatePlace
}

// XLSXTemplateField is one field the asset's fixed area must name: the
// label the asset prints, and the value that fills the place beside it.
type XLSXTemplateField struct {
	Label string
	Value Cell
}

// XLSXIntoTemplate writes one document table, the document's fields, and the
// document's notes into the caller's XLSX template workbook, keeping the
// template's own form.
//
// The fields take the places the asset's fixed area names with the form
// convention the fill declares: a cell whose text equals the field's label
// names the label's place, and the value is written into the cell one column
// to the right in the same row (the right convention, the default), or one
// row under the label in the same column (the below convention), replacing
// an empty cell only. The label cells keep their text. A right-adjacent fill
// refuses a label whose value place is below it (a vertical form) as not
// named rather than falling back to the other convention.
func XLSXIntoTemplate(fill XLSXTemplateFill, template []byte) ([]byte, error) {
	fail := func(format string, args ...any) ([]byte, error) {
		return nil, invalidTemplate(format, args...)
	}
	if len(template) > maxTemplateBytes {
		return fail("template exceeds 32 MiB")
	}
	for _, row := range fill.Table.Rows {
		if len(row) != len(fill.Table.Columns) {
			return nil, fmt.Errorf("table row has %d cells for %d columns", len(row), len(fill.Table.Columns))
		}
	}
	if len(fill.Table.Columns) == 0 && len(fill.Fields) == 0 {
		return nil, fmt.Errorf("table has no columns")
	}
	switch fill.Place {
	case "", PlaceRight, PlaceBelow:
	default:
		return nil, fmt.Errorf("unknown field place %q", fill.Place)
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
	labelFields := map[string][]int{}
	for i, field := range fill.Fields {
		if field.Label != "" {
			labelFields[field.Label] = append(labelFields[field.Label], i)
		}
	}
	matches := make([][]templateLabelMatch, len(fill.Fields))
	rowIndex := map[int]int{}
	header := -1
	last := 0
	startCol := 0
	previous := 0
	var pending []templatePendingLabel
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
		if len(fill.Fields) > 0 {
			rowIndex[n] = i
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
				if col == 0 || col > maxTemplateColumns || e != nil || rn != n {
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
				// A label the document carries names its place here; the cell
				// one column right is the place the value takes.
				if idxs, ok := labelFields[v]; ok {
					for _, idx := range idxs {
						matches[idx] = append(matches[idx], templateLabelMatch{row: n, col: col})
						pending = append(pending, templatePendingLabel{field: idx, at: len(matches[idx]) - 1, col: col})
					}
				}
			}
			// Settle the labels whose value cell this cell, or the gap before
			// it, decides.
			kept := pending[:0]
			for _, p := range pending {
				switch {
				case col > p.col+1:
					matches[p.field][p.at].right = rightCellAbsent
				case col == p.col+1:
					matches[p.field][p.at].right = rightCellEmpty
					if v != "" || c.Formula != nil {
						matches[p.field][p.at].right = rightCellContent
					}
				default:
					kept = append(kept, p)
				}
			}
			pending = kept
		}
		for _, p := range pending {
			matches[p.field][p.at].right = rightCellAbsent
		}
		pending = pending[:0]
		if header >= 0 && len(values) > 0 {
			return fail("content in row %d below header", n)
		}
		if len(fill.Table.Columns) > 0 && header < 0 && len(values) == len(fill.Table.Columns) {
			match := true
			for j, v := range values {
				if v != fill.Table.Columns[j] || cols[j] != cols[0]+j {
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
	if header < 0 && len(fill.Table.Columns) > 0 {
		return fail("columns not found: %s", strings.Join(fill.Table.Columns, ", "))
	}
	if len(fill.Table.Rows) > 1048576-last || len(fill.Notes) > 1048576-last-len(fill.Table.Rows) {
		return fail("rows exceed worksheet limit")
	}
	// The field binding runs after the header match: a cell that carries one
	// of the table's column names belongs to the table's own header row, and
	// a field must not take that place.
	writes, err := templateFieldWrites(fill, matches, doc.Rows, rowIndex, shared.Items, invalidTemplate)
	if err != nil {
		return nil, err
	}
	var rows strings.Builder
	// Data rows and notes are appended, not spliced into the template's rows.
	for i, row := range fill.Table.Rows {
		n := last + i + 1
		// The rows inherit the worksheet's own default namespace, which the
		// rewrite requires the template to declare, so no attribute is repeated
		// on every appended row.
		fmt.Fprintf(&rows, `<row r="%d">`, n)
		for j, c := range row {
			if err := validateXLSXText(c.Display()); err != nil {
				return nil, fmt.Errorf("table cell %s%d: %w", columnName(startCol+j), n, err)
			}
			fmt.Fprintf(&rows, `<c r="%s%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, columnName(startCol+j), n, xmlEscape(c.Display()))
		}
		rows.WriteString(`</row>`)
	}
	for i, note := range fill.Notes {
		n := last + len(fill.Table.Rows) + i + 1
		if err := validateXLSXText(note); err != nil {
			return nil, fmt.Errorf("note at row %d: %w", n, err)
		}
		fmt.Fprintf(&rows, `<row r="%d"><c r="%s%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c></row>`, n, columnName(startCol), n, xmlEscape(note))
	}
	rewritten, err := rewriteTemplateSheet(sheet, rows.String(), writes)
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

// The right cells a label's value can find beside it.
const (
	rightCellAbsent  = iota // the row has no cell there: the write joins the row
	rightCellEmpty          // an empty cell stands there: the write replaces it
	rightCellContent        // the cell carries text, a value, or a formula
)

// templateLabelMatch is one place the asset prints a field's label: the row
// and column of the cell whose text equals the label, and what the cell one
// column to the right holds.
type templateLabelMatch struct {
	row   int
	col   int
	right int
}

// templatePendingLabel links a label match found while the rows are scanned to
// the cell that will decide what its right neighbour holds.
type templatePendingLabel struct {
	field int
	at    int
	col   int
}

// templateValueWrite is one value the template's fixed area takes: where the
// write lands (the row and the column the fill's convention names beside or
// under the label) and the inline-string cell that lands there, expressed the
// way appended rows are expressed.
type templateValueWrite struct {
	Row  int
	Col  int
	Cell string
}

// templateFieldWrites resolves every field to the write that places its value
// in the place the fill's convention names beside or under the one cell that
// names it, refusing the fields the asset's fixed area does not name for that
// convention.
func templateFieldWrites(fill XLSXTemplateFill, matches [][]templateLabelMatch, rows []templateRow, rowIndex map[int]int, shared []templateText, fail func(format string, args ...any) error) ([]templateValueWrite, error) {
	below := fill.Place == PlaceBelow
	var writes []templateValueWrite
	claimed := map[string]bool{}
	for i, field := range fill.Fields {
		switch len(matches[i]) {
		case 0:
			return nil, fail("field %q is not named in the template; the form convention fills the cell to the right of the label it names; the below convention is declared with -report-template-place below", field.Label)
		case 1:
		default:
			return nil, fail("field %q is named by %d cells; the asset must name one place", field.Label, len(matches[i]))
		}
		for _, column := range fill.Table.Columns {
			if column == field.Label {
				return nil, fail("field %q is named by the table's header row", field.Label)
			}
		}
		place := matches[i][0]
		valueRow, valueCol := place.row, place.col+1
		if below {
			// The label names the place above the value: one row down, in
			// the label's own column.
			valueRow, valueCol = place.row+1, place.col
		}
		valueRef := columnName(valueCol) + strconv.Itoa(valueRow)
		if valueCol > maxTemplateColumns {
			return nil, fail("the value cell %s beside field %q falls outside the worksheet's 16384-column limit", valueRef, field.Label)
		}
		if below {
			switch templateBelowPlace(rows, rowIndex, place.row, place.col, shared) {
			case belowPlaceAbsent:
				return nil, fail("field %q is on the last row; no place is under it", field.Label)
			case belowPlaceContent:
				return nil, fail("the value cell %s under field %q already carries content", valueRef, field.Label)
			}
		} else if place.right == rightCellContent {
			if templateBelowPlace(rows, rowIndex, place.row, place.col, shared) == belowPlaceEmpty {
				// The asset's form leaves the value place below the label: a
				// vertical form, which the declared right convention does not
				// bind. The caller declares the below convention instead.
				return nil, fail("field %q is not named in the template; the form convention fills the cell to the right of the label it names; the below convention is declared with -report-template-place below", field.Label)
			}
			return nil, fail("the value cell %s beside field %q already carries content", valueRef, field.Label)
		}
		if claimed[valueRef] {
			if below {
				return nil, fail("the value cell %s is the place of two fields", valueRef)
			}
			return nil, fail("the value cell %s beside field %q already carries content", valueRef, field.Label)
		}
		if err := validateXLSXText(field.Value.Display()); err != nil {
			return nil, fmt.Errorf("field value at %s: %w", valueRef, err)
		}
		claimed[valueRef] = true
		writes = append(writes, templateValueWrite{
			Row:  valueRow,
			Col:  valueCol,
			Cell: fmt.Sprintf(`<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, valueRef, xmlEscape(field.Value.Display())),
		})
	}
	sort.Slice(writes, func(a, b int) bool {
		if writes[a].Row != writes[b].Row {
			return writes[a].Row < writes[b].Row
		}
		return writes[a].Col < writes[b].Col
	})
	return writes, nil
}

// The states the place under a label can be in.
const (
	belowPlaceAbsent  = iota // no row stands under the label: no place is under it
	belowPlaceEmpty          // the row under the label leaves the column free: no cell there, or an empty one
	belowPlaceContent        // the cell there carries text, a value, or a formula
)

// templateBelowPlace describes the cell directly below a cell: whether the
// sheet has a row under it at all, and what that row's cell in the same
// column holds. A vertical form leaves the value place there instead of
// beside the label.
func templateBelowPlace(rows []templateRow, rowIndex map[int]int, row, col int, shared []templateText) int {
	i, ok := rowIndex[row+1]
	if !ok {
		return belowPlaceAbsent
	}
	previous := 0
	for _, c := range rows[i].Cells {
		below := previous + 1
		if c.Ref != "" {
			below = 0
			j := 0
			for j < len(c.Ref) && c.Ref[j] >= 'A' && c.Ref[j] <= 'Z' {
				below = below*26 + int(c.Ref[j]-'A'+1)
				j++
			}
			if below == 0 {
				return belowPlaceContent
			}
		}
		previous = below
		if below < col {
			continue
		}
		if below > col {
			// The row's own cells passed the column: no cell stands there.
			return belowPlaceEmpty
		}
		v := c.Value
		if c.Type == "inlineStr" {
			v = c.Inline.value()
		}
		if c.Type == "s" {
			idx, e := strconv.Atoi(v)
			if e != nil || idx < 0 || idx >= len(shared) {
				return belowPlaceContent
			}
			v = shared[idx].value()
		}
		if v == "" && c.Formula == nil {
			return belowPlaceEmpty
		}
		return belowPlaceContent
	}
	return belowPlaceEmpty
}

// Preserve original XML bytes between the token boundaries we change. The
// appended rows are spliced into the sheetData element; a value write is
// spliced into the row that carries it, taking the place of an empty cell or
// joining the row's own cells in column order.
func rewriteTemplateSheet(sheet []byte, rows string, writes []templateValueWrite) ([]byte, error) {
	d := xml.NewDecoder(bytes.NewReader(sheet))
	var out bytes.Buffer
	cursor := int64(0)
	depth := 0
	sheetData := false
	found := false
	skip := 0
	byRow := map[int][]templateValueWrite{}
	for _, w := range writes {
		byRow[w.Row] = append(byRow[w.Row], w)
	}
	row := 0
	prevCol := 0
	var pending []templateValueWrite
	placed := 0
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
			if sheetData && depth == 3 && t.Name.Space == xlsxMainNS && t.Name.Local == "row" {
				row = templateRowNumber(t.Attr, row)
				prevCol = 0
				pending = byRow[row]
			}
			if sheetData && depth == 4 && t.Name.Space == xlsxMainNS && t.Name.Local == "c" {
				col := templateCellColumn(t.Attr, prevCol)
				prevCol = col
				due := 0
				for due < len(pending) && pending[due].Col < col {
					due++
				}
				if due > 0 {
					// Writes that land before this cell join the row here, so
					// the row's own cells stay in column order.
					out.Write(sheet[cursor:before])
					for _, w := range pending[:due] {
						out.WriteString(w.Cell)
					}
					cursor = before
					pending = pending[due:]
					placed += due
				}
				if len(pending) > 0 && pending[0].Col == col {
					// The write takes the place of this empty cell outright;
					// skip spares the cell's own bytes from the output.
					out.Write(sheet[cursor:before])
					out.WriteString(pending[0].Cell)
					skip = depth
					pending = pending[1:]
					placed++
				}
			}
		case xml.EndElement:
			if skip == depth {
				cursor = after
				skip = 0
			}
			if sheetData && depth == 3 && t.Name.Local == "row" {
				if len(pending) > 0 {
					// Writes past the row's last cell join at its end.
					out.Write(sheet[cursor:before])
					for _, w := range pending {
						out.WriteString(w.Cell)
					}
					cursor = before
					placed += len(pending)
					pending = nil
				}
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
	if placed != len(writes) {
		return nil, errors.New("a value write has no row to land in")
	}
	out.Write(sheet[cursor:])
	return out.Bytes(), nil
}

// templateRowNumber reads a row's own number, or the next one after the
// previous row when the row carries no number, the way the row scan derives it.
func templateRowNumber(attrs []xml.Attr, previous int) int {
	for _, a := range attrs {
		if a.Name.Local == "r" && (a.Name.Space == "" || a.Name.Space == xlsxMainNS) {
			if n, e := strconv.Atoi(a.Value); e == nil {
				return n
			}
			break
		}
	}
	return previous + 1
}

// templateCellColumn reads a cell's own column, or the next one after the
// previous cell when the cell carries no reference, the way the row scan
// derives it.
func templateCellColumn(attrs []xml.Attr, previous int) int {
	for _, a := range attrs {
		if a.Name.Local == "r" && (a.Name.Space == "" || a.Name.Space == xlsxMainNS) {
			col := 0
			j := 0
			for j < len(a.Value) && a.Value[j] >= 'A' && a.Value[j] <= 'Z' {
				col = col*26 + int(a.Value[j]-'A'+1)
				j++
			}
			if col > 0 {
				return col
			}
			break
		}
	}
	return previous + 1
}

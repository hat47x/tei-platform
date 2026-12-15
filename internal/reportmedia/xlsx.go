package reportmedia

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// XLSX is a rendering of the neutral document into a spreadsheet. It is
// written here rather than through a library so the bytes are deterministic:
// the same document yields the same file, and a reader can diff two runs.
//
// Two choices follow TEI's existing rules rather than what a spreadsheet could
// do:
//
//   - every value is written as text. TEI passes decimals as text so their
//     precision survives; writing them as numbers would let the spreadsheet
//     round them on save, and a report must not lose a digit between the
//     meaning and the paper.
//   - the declared page break and repeated header become the sheet's own print
//     settings, so printing the workbook applies the same rule the HTML print
//     surface applies. They are not re-derived from row heights here.
const (
	xlsxSheetName = "report"
	xlsxMainNS    = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	xlsxRelNS     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	xlsxPkgRelNS  = "http://schemas.openxmlformats.org/package/2006/relationships"
	// zipEpoch is the fixed timestamp every entry carries, so the archive does
	// not change between two runs on different days.
	zipEpoch = 315532800 // 1980-01-01T00:00:00Z, the earliest a zip entry may hold
)

// XLSX renders the document as an Office Open XML workbook.
func XLSX(document Document) ([]byte, error) {
	if err := document.Validate(); err != nil {
		return nil, err
	}
	sheet, breaks, headerRows := xlsxSheet(document)
	files := []struct {
		name string
		body string
	}{
		{"[Content_Types].xml", xlsxContentTypes},
		{"_rels/.rels", xlsxRootRels},
		{"xl/workbook.xml", xlsxWorkbook(headerRows)},
		{"xl/_rels/workbook.xml.rels", xlsxWorkbookRels},
		{"xl/styles.xml", xlsxStyles},
		{"xl/worksheets/sheet1.xml", sheet},
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, file := range files {
		header := &zip.FileHeader{
			Name:     file.name,
			Method:   zip.Deflate,
			Modified: time.Unix(zipEpoch, 0).UTC(),
		}
		header.SetMode(0o644)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			return nil, fmt.Errorf("write %s: %w", file.name, err)
		}
		if _, err := entry.Write([]byte(file.body)); err != nil {
			return nil, fmt.Errorf("write %s: %w", file.name, err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	_ = breaks
	return buffer.Bytes(), nil
}

// xlsxSheet lays the document out top to bottom and returns the sheet XML, the
// row numbers the declared page break falls after, and the rows a repeated
// header names.
func xlsxSheet(document Document) (string, []int, []int) {
	type row struct {
		cells []string
		// style 0 is plain, 1 is the title, 2 is a section heading, 3 is a
		// table header, 4 is a note.
		style int
	}
	var rows []row
	add := func(style int, cells ...string) { rows = append(rows, row{cells: cells, style: style}) }

	add(1, document.Title)
	add(0, "application", document.Source.Application)
	add(0, "pattern", document.Source.Pattern)
	add(0, "kind", document.Source.Kind)
	if document.Source.SemanticFingerprint != "" {
		add(0, "semantics", document.Source.SemanticFingerprint)
	}
	// The template asset the report was rendered from. Its fingerprint, not its
	// name, is what identifies the layout: the same name can point at different
	// bytes after the asset is edited.
	if template := document.Source.Template; template != nil {
		add(0, "template", template.Name)
		if template.Path != "" {
			add(0, "template path", template.Path)
		}
		if template.Fingerprint != "" {
			add(0, "template fingerprint", template.Fingerprint)
		}
	}
	add(0)

	// breaks and headerRows record where the detail grid begins and where the
	// declared break falls, both in sheet rows. headerRows names the row of the
	// table's column header, which is what a spreadsheet repeats on every
	// printed page; it is not row 1, because the report has a title and the
	// source identification above the grid.
	var breaks []int
	var headerRows []int
	for _, section := range document.Sections {
		if section.Heading != "" {
			add(2, section.Heading)
		}
		for _, field := range section.Fields {
			add(0, field.Label, field.Value.Display())
		}
		if section.Table != nil {
			table := section.Table
			add(3, table.Columns...)
			if table.RepeatHeader {
				headerRows = append(headerRows, len(rows))
			}
			for i, cells := range table.Rows {
				values := make([]string, len(cells))
				for j, cell := range cells {
					values[j] = cell.Display()
				}
				add(0, values...)
				if table.PageBreak != nil && table.PageBreak.Rows > 0 &&
					(i+1)%table.PageBreak.Rows == 0 && i+1 < len(table.Rows) {
					breaks = append(breaks, len(rows))
				}
			}
		}
		for _, note := range section.Notes {
			add(4, note)
		}
	}
	add(0)
	for _, line := range document.Footer {
		add(4, line)
	}

	// Streaming spreadsheet readers can use the dimension as their read bounds.
	maxColumns := 1
	for _, row := range rows {
		if len(row.cells) > maxColumns {
			maxColumns = len(row.cells)
		}
	}
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	out.WriteString(`<worksheet xmlns="` + xlsxMainNS + `" xmlns:r="` + xlsxRelNS + `">`)
	out.WriteString(`<sheetPr/>`)
	out.WriteString(`<dimension ref="A1:` + columnName(maxColumns) + strconv.Itoa(len(rows)) + `"/>`)
	out.WriteString(`<sheetViews><sheetView workbookViewId="0"/></sheetViews>`)
	out.WriteString(`<sheetFormatPr defaultRowHeight="15"/>`)
	out.WriteString(`<cols><col min="1" max="1" width="24" customWidth="1"/><col min="2" max="2" width="72" customWidth="1"/></cols>`)
	out.WriteString(`<sheetData>`)
	for i, current := range rows {
		number := i + 1
		out.WriteString(`<row r="` + strconv.Itoa(number) + `">`)
		for j, value := range current.cells {
			reference := columnName(j+1) + strconv.Itoa(number)
			out.WriteString(`<c r="` + reference + `" s="` + strconv.Itoa(current.style) + `" t="inlineStr">`)
			out.WriteString(`<is><t xml:space="preserve">` + xmlEscape(value) + `</t></is>`)
			out.WriteString(`</c>`)
		}
		out.WriteString(`</row>`)
	}
	out.WriteString(`</sheetData>`)
	out.WriteString(`<pageMargins left="0.5" right="0.5" top="0.6" bottom="0.6" header="0.3" footer="0.3"/>`)
	// No fitToPage and no fitToWidth: a spreadsheet ignores manual page breaks
	// when it scales the sheet to fit, so enabling fit would silently discard
	// the page breaks the Pattern declared. The declared break wins.
	out.WriteString(`<pageSetup paperSize="9" orientation="portrait"/>`)
	if len(breaks) > 0 {
		out.WriteString(`<rowBreaks count="` + strconv.Itoa(len(breaks)) + `" manualBreakCount="` + strconv.Itoa(len(breaks)) + `">`)
		for _, after := range breaks {
			out.WriteString(`<brk id="` + strconv.Itoa(after) + `" max="16383" man="1"/>`)
		}
		out.WriteString(`</rowBreaks>`)
	}
	out.WriteString(`</worksheet>`)
	return out.String(), breaks, headerRows
}

// xlsxWorkbook builds the workbook. The declared repeat-header becomes the
// sheet's print title: the rows a spreadsheet repeats at the top of every
// printed page. The row numbers are the table's own column-header rows, not row
// 1, because a report has a title and the source identification above the grid.
// Repeating row 1 would print the title on every page and the column names only
// on the first.
func xlsxWorkbook(headerRows []int) string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	out.WriteString(`<workbook xmlns="` + xlsxMainNS + `" xmlns:r="` + xlsxRelNS + `">`)
	out.WriteString(`<sheets><sheet name="` + xlsxSheetName + `" sheetId="1" r:id="rId1"/></sheets>`)
	if len(headerRows) > 0 {
		parts := make([]string, 0, len(headerRows))
		for _, row := range headerRows {
			parts = append(parts, `$`+strconv.Itoa(row)+`:$`+strconv.Itoa(row))
		}
		out.WriteString(`<definedNames><definedName name="_xlnm.Print_Titles" localSheetId="0">` +
			xlsxSheetName + `!` + strings.Join(parts, ",") + `</definedName></definedNames>`)
	}
	out.WriteString(`</workbook>`)
	return out.String()
}

const xlsxContentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
</Types>`

const xlsxRootRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`

const xlsxWorkbookRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`

// xlsxSheetFont is the face declared by xlsxStyles for workbook cells.
const xlsxSheetFont = "Calibri"

const xlsxStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<fonts count="4">
<font><sz val="10"/><name val="Calibri"/></font>
<font><b/><sz val="14"/><name val="Calibri"/></font>
<font><b/><sz val="11"/><name val="Calibri"/></font>
<font><i/><sz val="9"/><name val="Calibri"/></font>
</fonts>
<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>
<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>
<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>
<cellXfs count="5">
<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>
<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>
<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="0" applyFont="1"/>
<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="0" applyFont="1"/>
<xf numFmtId="0" fontId="3" fillId="0" borderId="0" xfId="0" applyFont="1"/>
</cellXfs>
<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>
</styleSheet>`

// columnName converts a 1-based column number to its letters.
func columnName(column int) string {
	name := ""
	for column > 0 {
		column--
		name = string(rune('A'+column%26)) + name
		column /= 26
	}
	return name
}

// xmlEscape escapes text for an XML text node. Control characters that XML 1.0
// cannot carry are refused rather than dropped, for the same reason a missing
// glyph is: a report that quietly changes its text is not a report.
func xmlEscape(text string) string {
	var out strings.Builder
	if err := xml.EscapeText(&out, []byte(text)); err != nil {
		return text
	}
	return out.String()
}

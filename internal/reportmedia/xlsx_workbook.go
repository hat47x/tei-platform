package reportmedia

// XLSXWorkbook is the multi-sheet rendering of several medium-neutral
// documents. It exists so a reader can keep one table per worksheet — the
// shape a spreadsheet user expects — without each medium inventing its own
// workbook bytes. The single-document XLSX rendering keeps its existing sheet
// name and bytes; this function is additive.

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// xlsxSheetNameLimit is the longest worksheet name a workbook can carry.
const xlsxSheetNameLimit = 31

// xlsxWorkbookSheet is one worksheet in a multi-sheet workbook.
type xlsxWorkbookSheet struct {
	name       string
	body       string
	headerRows []int
}

// XLSXWorkbook renders one workbook whose worksheets are the supplied
// documents, in order. Each document contributes exactly one sheet; its Title
// becomes the sheet name after the Excel naming rules are applied. A document
// that fails Validate is refused instead of written with guessed values.
func XLSXWorkbook(documents []Document) ([]byte, error) {
	if len(documents) == 0 {
		return nil, fmt.Errorf("xlsx workbook: no documents")
	}
	var sheets []xlsxWorkbookSheet
	for i, document := range documents {
		if err := document.Validate(); err != nil {
			return nil, fmt.Errorf("xlsx workbook sheet %d: %w", i+1, err)
		}
		name := sheetNameFor(document.Title, sheets)
		body, _, headerRows := xlsxSheet(document)
		sheets = append(sheets, xlsxWorkbookSheet{name: name, body: body, headerRows: headerRows})
	}

	files := []struct {
		name string
		body string
	}{
		{"[Content_Types].xml", xlsxMultiWorkbookContentTypes(len(sheets))},
		{"_rels/.rels", xlsxRootRels},
		{"xl/workbook.xml", xlsxMultiWorkbookXML(sheets)},
		{"xl/_rels/workbook.xml.rels", xlsxMultiWorkbookRels(len(sheets))},
		{"xl/styles.xml", xlsxStyles},
	}
	for index, current := range sheets {
		files = append(files, struct {
			name string
			body string
		}{fmt.Sprintf("xl/worksheets/sheet%d.xml", index+1), current.body})
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, file := range files {
		header := &zip.FileHeader{Name: file.name, Method: zip.Deflate, Modified: time.Unix(zipEpoch, 0).UTC()}
		header.SetMode(0o644)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			return nil, fmt.Errorf("xlsx workbook: write %s: %w", file.name, err)
		}
		if _, err := entry.Write([]byte(file.body)); err != nil {
			return nil, fmt.Errorf("xlsx workbook: write %s: %w", file.name, err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// sheetNameFor applies Excel's worksheet-name rules and makes the result
// unique within the workbook, case-insensitively. A name the writer had to
// change is still visible in the sheet's title row, so no identity is lost.
func sheetNameFor(title string, existing []xlsxWorkbookSheet) string {
	var builder strings.Builder
	for _, r := range strings.TrimSpace(title) {
		switch r {
		case ':', '\\', '/', '?', '*', '[', ']':
			builder.WriteByte('_')
		default:
			builder.WriteRune(r)
		}
	}
	name := strings.Trim(builder.String(), "'")
	if name == "" {
		name = "Sheet"
	}
	if len(name) > xlsxSheetNameLimit {
		name = name[:xlsxSheetNameLimit]
	}
	candidate := name
	for suffix := 2; ; suffix++ {
		taken := false
		for _, current := range existing {
			if strings.EqualFold(current.name, candidate) {
				taken = true
				break
			}
		}
		if !taken {
			return candidate
		}
		suffixText := " (" + strconv.Itoa(suffix) + ")"
		if len(candidate)+len(suffixText) > xlsxSheetNameLimit {
			candidate = name[:xlsxSheetNameLimit-len(suffixText)]
		}
		candidate = candidate + suffixText
	}
}

// xlsxMultiWorkbookXML lists the sheets and each sheet's print-title rows.
func xlsxMultiWorkbookXML(sheets []xlsxWorkbookSheet) string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	out.WriteString(`<workbook xmlns="` + xlsxMainNS + `" xmlns:r="` + xlsxRelNS + `">`)
	out.WriteString(`<sheets>`)
	for index, sheet := range sheets {
		out.WriteString(`<sheet name="` + xmlEscape(sheet.name) + `" sheetId="` + strconv.Itoa(index+1) + `" r:id="rId` + strconv.Itoa(index+1) + `"/>`)
	}
	out.WriteString(`</sheets>`)
	var defined strings.Builder
	for index, sheet := range sheets {
		if len(sheet.headerRows) == 0 {
			continue
		}
		if defined.Len() == 0 {
			defined.WriteString(`<definedNames>`)
		}
		parts := make([]string, 0, len(sheet.headerRows))
		for _, row := range sheet.headerRows {
			parts = append(parts, `$`+strconv.Itoa(row)+`:$`+strconv.Itoa(row))
		}
		defined.WriteString(`<definedName name="_xlnm.Print_Titles" localSheetId="` + strconv.Itoa(index) + `">` +
			xmlEscape(sheet.name) + `!` + strings.Join(parts, ",") + `</definedName>`)
	}
	if defined.Len() > 0 {
		defined.WriteString(`</definedNames>`)
		out.WriteString(defined.String())
	}
	out.WriteString(`</workbook>`)
	return out.String()
}

// xlsxMultiWorkbookContentTypes declares every sheet part plus the shared parts.
func xlsxMultiWorkbookContentTypes(count int) string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	out.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` + "\n")
	out.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` + "\n")
	out.WriteString(`<Default Extension="xml" ContentType="application/xml"/>` + "\n")
	out.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` + "\n")
	for index := 1; index <= count; index++ {
		out.WriteString(`<Override PartName="/xl/worksheets/sheet` + strconv.Itoa(index) + `.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` + "\n")
	}
	out.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` + "\n")
	out.WriteString(`</Types>`)
	return out.String()
}

// xlsxMultiWorkbookRels points the workbook at every sheet and the style part.
func xlsxMultiWorkbookRels(count int) string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	out.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + "\n")
	for index := 1; index <= count; index++ {
		out.WriteString(`<Relationship Id="rId` + strconv.Itoa(index) + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet` + strconv.Itoa(index) + `.xml"/>` + "\n")
	}
	out.WriteString(`<Relationship Id="rId` + strconv.Itoa(count+1) + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` + "\n")
	out.WriteString(`</Relationships>`)
	return out.String()
}

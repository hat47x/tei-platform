package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"tei/internal/reportmedia"
)

// renderXLSXIntoDeclaredTemplate renders the document's table, the fields the
// declared template's own fixed area names, and the notes into the declared
// template's own workbook form. place is the convention the asset's fixed
// area pairs a label with its value by; the empty value and right fill the
// cell beside the label, below the cell under it.
// ok=false means the declared template is not an XLSX workbook and the
// default rendering applies.
func renderXLSXIntoDeclaredTemplate(document reportmedia.Document, root string, place reportmedia.XLSXTemplatePlace) (content []byte, ok bool, err error) {
	asset := document.Source.Template
	if asset == nil || asset.Missing {
		return nil, false, nil
	}
	template, err := os.ReadFile(filepath.Join(root, asset.Path))
	if err != nil || !bytes.HasPrefix(template, []byte("PK")) {
		return nil, false, nil
	}
	var tables []*reportmedia.Table
	var fields []reportmedia.XLSXTemplateField
	var notes []string
	for _, section := range document.Sections {
		if section.Table != nil {
			tables = append(tables, section.Table)
		}
		for _, field := range section.Fields {
			fields = append(fields, reportmedia.XLSXTemplateField{Label: field.Label, Value: field.Value})
		}
		notes = append(notes, section.Notes...)
	}
	if len(tables) == 0 && len(fields) == 0 {
		return nil, true, fmt.Errorf("the template fill places one table; the document carries none")
	}
	if len(tables) > 1 {
		return nil, true, fmt.Errorf("the template fill places one table; the document carries %d", len(tables))
	}
	var fill reportmedia.XLSXTemplateFill
	if len(tables) == 1 {
		fill.Table = *tables[0]
	}
	fill.Fields = fields
	fill.Notes = notes
	fill.Place = place
	content, err = reportmedia.XLSXIntoTemplate(fill, template)
	if err != nil {
		return nil, true, fmt.Errorf("template %s: %w", asset.Path, err)
	}
	if len(content) > reportmedia.DefaultMaxBytes {
		return nil, true, fmt.Errorf("template %s: %w", asset.Path, reportmedia.ErrRenderBudget)
	}
	return content, true, nil
}

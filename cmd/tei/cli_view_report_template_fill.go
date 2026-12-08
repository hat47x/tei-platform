package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/reportmedia"
)

// renderXLSXIntoDeclaredTemplate renders the document's table and notes into
// the declared template's own workbook form.
// ok=false means the declared template is not an XLSX workbook and the
// default rendering applies.
func renderXLSXIntoDeclaredTemplate(document reportmedia.Document, root string) (content []byte, ok bool, err error) {
	asset := document.Source.Template
	if asset == nil || asset.Missing {
		return nil, false, nil
	}
	template, err := os.ReadFile(filepath.Join(root, asset.Path))
	if err != nil || !bytes.HasPrefix(template, []byte("PK")) {
		return nil, false, nil
	}
	var tables []*reportmedia.Table
	var fields, notes []string
	for _, section := range document.Sections {
		if section.Table != nil {
			tables = append(tables, section.Table)
		}
		for _, field := range section.Fields {
			fields = append(fields, field.Label)
		}
		notes = append(notes, section.Notes...)
	}
	if len(fields) != 0 {
		return nil, true, fmt.Errorf("the template fill places the table and the notes only; the document's fields would print as nothing in the asset's own fixed area: %s — the asset does not yet name where each field's value goes", strings.Join(fields, ", "))
	}
	if len(tables) == 0 {
		return nil, true, fmt.Errorf("the template fill places one table; the document carries none")
	}
	if len(tables) > 1 {
		return nil, true, fmt.Errorf("the template fill places one table; the document carries %d", len(tables))
	}
	content, err = reportmedia.XLSXIntoTemplate(*tables[0], notes, template)
	if err != nil {
		return nil, true, fmt.Errorf("template %s: %w", asset.Path, err)
	}
	if len(content) > reportmedia.DefaultMaxBytes {
		return nil, true, fmt.Errorf("template %s: %w", asset.Path, reportmedia.ErrRenderBudget)
	}
	return content, true, nil
}

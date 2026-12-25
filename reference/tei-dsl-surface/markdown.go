package dslsurface

import (
	"fmt"

	"tei/internal/syntax"
)

// ReadMarkdown reads the definition regions of a TEI Markdown source and
// parses them with the same reader as a standalone surface file. The scan and
// the masking are the product's own (syntax.ScanTEIMarkdown,
// syntax.MaskMarkdownRegion); this package adds no Markdown scanner and does
// not choose sources.
//
// Fence markers, prose and tables outside the regions are masked, so a table
// row is never read as a declaration. A Markdown source with no definition
// region yields no forms; whether that is an error is the caller's decision
// (Lower refuses a source without a namespace).
func ReadMarkdown(src string) ([]Form, error) {
	return readMarkdownFile("", src)
}

// ReadMarkdownFile reads one Markdown source while preserving its exact caller
// path on forms and diagnostics. Use ReadExamplesFile for its tables so their
// original cell locations stay attached as data.
func ReadMarkdownFile(path, src string) ([]Form, error) {
	return readMarkdownFile(path, src)
}

func readMarkdownFile(path, src string) ([]Form, error) {
	doc, err := syntax.ScanTEIMarkdownDocument(src)
	if err != nil {
		return nil, &Diagnostics{Items: []Diagnostic{markdownDiagnostic(path, "E_MARKDOWN_SCAN", err, syntax.Anchor{Start: syntax.Position{Line: 1, Column: 1}, End: syntax.Position{Line: 1, Column: 1}})}}
	}
	var forms []Form
	// Data item tables are part of the same authoring source. They are written
	// as `data` forms before the rules so one lowering path builds the
	// candidate, and a rule can resolve the Data its subject names.
	dataForms, dataDiags := readDataTables(path, src)
	if len(dataDiags) > 0 {
		stampDiagnosticFile(dataDiags, path)
		return nil, &Diagnostics{Items: dataDiags}
	}
	forms = append(forms, dataForms...)
	for _, region := range doc.Regions {
		masked := syntax.MaskMarkdownRegion(src, region)
		parsed, err := readSource(path, []byte(masked))
		if err != nil {
			if diagnostics, ok := err.(*Diagnostics); ok {
				stampDiagnosticFile(diagnostics.Items, path)
			}
			return nil, fmt.Errorf("definition region at line %d: %w", region.Content.Start.Line, err)
		}
		forms = append(forms, parsed...)
	}
	stampFormFile(forms, path)
	return forms, nil
}

// LowerMarkdown reads and lowers one Markdown source.
func LowerMarkdown(path, src string) (*Workspace, error) {
	forms, err := ReadMarkdownFile(path, src)
	if err != nil {
		return nil, err
	}
	w, err := Lower(forms)
	if err != nil {
		return nil, err
	}
	tables, err := ReadExamplesFile(path, src)
	if err != nil {
		return nil, err
	}
	w.AttachExamples(tables)
	for i := range w.Roles {
		w.Roles[i].Source.File = path
		if w.Roles[i].Role == RoleExample {
			w.Roles[i].Source.Origin = "reader"
		}
	}
	for i := range w.Rules {
		w.Rules[i].Source.File = path
	}
	for id, ref := range w.Sources {
		ref.File = path
		w.Sources[id] = ref
	}
	return w, nil
}

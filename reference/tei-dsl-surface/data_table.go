package dslsurface

import (
	"fmt"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// ReadDataTables reads the product's Data item tables (`<!-- tei: data ... -->`)
// and turns them into the same declaration forms the rest of this surface
// lowers. syntax.ParseDataTable is the product's parser; this surface only
// writes the parsed semantic.Data as a `data` form so one lowering path builds
// the candidate.
//
// A table cell the form cannot carry (attribute description, display, value,
// length, immutability, role) is refused rather than dropped: writing the table
// into a form that loses a constraint would change what the source states.
func ReadDataTables(src string) ([]Form, []Diagnostic) {
	return readDataTables("", src)
}

func readDataTables(path, src string) ([]Form, []Diagnostic) {
	doc, err := syntax.ScanTEIMarkdownDocument(src)
	if err != nil {
		return nil, []Diagnostic{{File: path, Code: "E_MARKDOWN_SCAN", Message: err.Error()}}
	}
	var dataForms []Form
	var namespaceForms []Form
	seenNamespace := map[string]bool{}
	var diags []Diagnostic
	for _, table := range doc.Tables {
		if len(table.Words) == 0 || table.Words[0].Text != "data" {
			continue // Other marked tables belong to their respective readers.
		}
		parsed, err := syntax.ParseDataTable(table)
		if err != nil {
			pos := table.Mark.Start
			if parseErr, ok := err.(*syntax.ParseError); ok {
				pos = parseErr.Pos
			}
			diags = append(diags, Diagnostic{Code: "E_DATA_TABLE_PARSE", Message: err.Error(), Line: pos.Line, Col: pos.Column, File: path})
			continue
		}
		ns := string(parsed.Namespace)
		if ns != "" && !seenNamespace[ns] {
			seenNamespace[ns] = true
			namespaceForms = append(namespaceForms, Form{
				Kind:     FormList,
				Children: []Form{{Kind: FormSymbol, Text: "namespace"}, {Kind: FormSymbol, Text: ns}},
				Inline:   2,
				File:     path,
				Line:     parsed.NamespaceSpan.Start.Line,
				Col:      parsed.NamespaceSpan.Start.Column,
				Span:     tableFormSpan(parsed.NamespaceSpan),
			})
		}
		tableForms, dgs := dataTableFormsFromFile(path, parsed)
		if len(dgs) > 0 {
			diags = append(diags, dgs...)
			continue
		}
		dataForms = append(dataForms, tableForms...)
	}
	return append(namespaceForms, dataForms...), diags
}

func tableFormSpan(a syntax.Anchor) Span {
	return Span{Start: a.Start.Offset, End: a.End.Offset}
}

// Use only the parser's physical anchors; synthetic keywords have no span.
func anchorTableForm(form *Form, a syntax.Anchor) {
	form.Line, form.Col = a.Start.Line, a.Start.Column
	form.Span = tableFormSpan(a)
}

func dataTableForms(parsed syntax.DataTableAuthoring) ([]Form, []Diagnostic) {
	return dataTableFormsFromFile("", parsed)
}

func dataTableFormsFromFile(path string, parsed syntax.DataTableAuthoring) ([]Form, []Diagnostic) {
	data := parsed.Value
	var diags []Diagnostic
	if data.Description != "" || data.Display != "" || data.Script != "" {
		diags = append(diags, Diagnostic{Code: "E_DATA_TABLE_DATA", Message: fmt.Sprintf("data %s states description/display/script, which the data form cannot carry", data.ID)})
		return nil, diags
	}
	dataForm := Form{
		File: path,
		Kind: FormList,
		Children: []Form{
			{Kind: FormSymbol, Text: "data"},
			{Kind: FormSymbol, Text: data.Symbol},
		},
		Inline: 2,
		Line:   parsed.SymbolSpan.Start.Line,
		Col:    parsed.SymbolSpan.Start.Column,
		Span:   tableFormSpan(parsed.SymbolSpan),
	}
	for _, attr := range parsed.Attributes {
		attrForm, dg := dataTableAttributeForm(attr.Value)
		if dg != nil {
			dg.Line, dg.Col = attr.SymbolSpan.Start.Line, attr.SymbolSpan.Start.Column
			diags = append(diags, *dg)
			continue
		}
		anchorTableForm(&attrForm, attr.SymbolSpan)
		anchorTableForm(&attrForm.Children[1], attr.SymbolSpan)
		anchorTableForm(&attrForm.Children[3], attr.TypeSpan)
		dataForm.Children = append(dataForm.Children, attrForm)
	}
	if len(diags) > 0 {
		return nil, diags
	}
	return []Form{dataForm}, nil
}

func dataTableAttributeForm(attr semantic.Attribute) (Form, *Diagnostic) {
	if attr.Value != nil {
		d := Diagnostic{Code: "E_DATA_TABLE_ATTRIBUTE", Message: fmt.Sprintf("attribute %s states a value, which the attribute form cannot carry", attr.ID)}
		return Form{}, &d
	}
	if attr.MaxLength != nil {
		d := Diagnostic{Code: "E_DATA_TABLE_ATTRIBUTE", Message: fmt.Sprintf("attribute %s states max-length, which the attribute form cannot carry", attr.ID)}
		return Form{}, &d
	}
	if attr.Immutable {
		d := Diagnostic{Code: "E_DATA_TABLE_ATTRIBUTE", Message: fmt.Sprintf("attribute %s is immutable, which the attribute form cannot carry", attr.ID)}
		return Form{}, &d
	}
	if attr.Role != "" {
		d := Diagnostic{Code: "E_DATA_TABLE_ATTRIBUTE", Message: fmt.Sprintf("attribute %s states a role, which the attribute form cannot carry", attr.ID)}
		return Form{}, &d
	}
	children := []Form{
		{Kind: FormSymbol, Text: "attribute"},
		{Kind: FormSymbol, Text: attr.Symbol},
		{Kind: FormSymbol, Text: "type"},
		{Kind: FormSymbol, Text: string(attr.TypeRef)},
	}
	if attr.Required {
		children = append(children, Form{Kind: FormSymbol, Text: "required"})
	}
	if attr.Description != "" {
		children = append(children,
			Form{Kind: FormSymbol, Text: "description"},
			Form{Kind: FormString, Text: attr.Description})
	}
	if attr.Display != "" {
		children = append(children,
			Form{Kind: FormSymbol, Text: "display"},
			Form{Kind: FormString, Text: attr.Display})
	}
	return Form{Kind: FormList, Children: children, Inline: len(children), Line: 1, Col: 1}, nil
}

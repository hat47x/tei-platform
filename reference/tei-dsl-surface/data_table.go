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
	doc, err := syntax.ScanTEIMarkdownDocument(src)
	if err != nil {
		return nil, []Diagnostic{{Code: "E_MARKDOWN_SCAN", Message: err.Error()}}
	}
	var dataForms []Form
	var namespaceForms []Form
	seenNamespace := map[string]bool{}
	var diags []Diagnostic
	for _, table := range doc.Tables {
		parsed, err := syntax.ParseDataTable(table)
		if err != nil {
			// Tables that are not Data tables belong to another reader
			// (examples, decisions, settings); only a table the product parses
			// as a Data table is this reader's concern. Its error is not a
			// refusal here.
			continue
		}
		ns := string(parsed.Namespace)
		if ns != "" && !seenNamespace[ns] {
			seenNamespace[ns] = true
			namespaceForms = append(namespaceForms, Form{
				Kind:     FormList,
				Children: []Form{{Kind: FormSymbol, Text: "namespace"}, {Kind: FormSymbol, Text: ns}},
				Inline:   2,
				Line:     1,
				Col:      1,
			})
		}
		tableForms, dgs := dataTableForms(parsed)
		if len(dgs) > 0 {
			diags = append(diags, dgs...)
			continue
		}
		dataForms = append(dataForms, tableForms...)
	}
	return append(namespaceForms, dataForms...), diags
}

func dataTableForms(parsed syntax.DataTableAuthoring) ([]Form, []Diagnostic) {
	data := parsed.Value
	var diags []Diagnostic
	if data.Description != "" || data.Display != "" || data.Script != "" {
		diags = append(diags, Diagnostic{Code: "E_DATA_TABLE_DATA", Message: fmt.Sprintf("data %s states description/display/script, which the data form cannot carry", data.ID)})
		return nil, diags
	}
	dataForm := Form{
		Kind: FormList,
		Children: []Form{
			{Kind: FormSymbol, Text: "data"},
			{Kind: FormSymbol, Text: data.Symbol},
		},
		Inline: 2,
		Line:   1,
		Col:    1,
	}
	for _, attr := range data.Attributes {
		attrForm, dg := dataTableAttributeForm(attr)
		if dg != nil {
			diags = append(diags, *dg)
			continue
		}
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

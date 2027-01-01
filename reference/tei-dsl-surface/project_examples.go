package dslsurface

import (
	"fmt"
	"strconv"
	"strings"

	"tei/internal/semantic"
)

// ProjectExamples writes example tables back as the product's
// `<!-- tei: example of <data> -->` Markdown. The example is data and an
// expectation; writing it back keeps both, so a Workspace can carry the
// examples the Shell checked.
func ProjectExamples(w *Workspace, tables []ExampleTable) (string, error) {
	var b strings.Builder
	for _, table := range tables {
		data := w.dataByID(table.Data)
		if data == nil {
			return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_EXAMPLE_DATA", Message: fmt.Sprintf("example names data %s, which this source does not declare", table.Data)}}}
		}
		attrs := make([]*semantic.Attribute, 0, len(table.Headers))
		for _, header := range table.Headers {
			attr := w.attributeOf(data, header)
			if attr == nil {
				return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_EXAMPLE_ITEM", Message: fmt.Sprintf("example item %q is not an attribute of %s", header, table.Data)}}}
			}
			attrs = append(attrs, attr)
		}
		rows, diags := w.exampleRows(table)
		if len(diags) > 0 {
			return "", &Diagnostics{Items: diags}
		}

		// Row expectations become columns; an all-rows expectation is stated in
		// the mark after "expecting".
		rowExpect := map[int]map[string]string{}
		var ruleOrder []string
		seenRule := map[string]bool{}
		var allRows []ExampleExpectation
		for _, e := range table.Expectations {
			if e.Row < 0 {
				allRows = append(allRows, e)
				continue
			}
			if rowExpect[e.Row] == nil {
				rowExpect[e.Row] = map[string]string{}
			}
			rowExpect[e.Row][e.Rule] = e.Expect
			if !seenRule[e.Rule] {
				seenRule[e.Rule] = true
				ruleOrder = append(ruleOrder, e.Rule)
			}
		}

		mark := "<!-- tei: example of " + table.Data
		if len(allRows) > 0 {
			// `expecting` states an answer about all rows together. It is only
			// written for a rule whose operator reads every row; a one-record
			// rule cannot carry that statement, and writing it would make the
			// product reader refuse the source.
			for _, e := range allRows {
				rd, ok := w.RuleByID(e.Rule)
				if !ok || rd.Rule.Kind != semantic.ValidationOperator {
					return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_EXAMPLE_EXPECTING", Message: fmt.Sprintf("example states an all-rows expectation for %s, which is not an operator rule", e.Rule)}}}
				}
				op, ok := w.Operators[rd.OperatorID]
				if !ok || !operatorHasEachRowInput(op) {
					return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_EXAMPLE_EXPECTING", Message: fmt.Sprintf("example states an all-rows expectation for %s, whose operator reads one record", e.Rule)}}}
				}
			}
			mark += " expecting"
			for _, e := range allRows {
				mark += " " + e.Rule + " " + e.Expect
			}
		}
		mark += " -->"
		b.WriteString(mark + "\n")

		header := make([]string, 0, len(attrs)+len(ruleOrder))
		for _, attr := range attrs {
			header = append(header, attr.Symbol)
		}
		header = append(header, ruleOrder...)
		b.WriteString("| " + strings.Join(header, " | ") + " |\n")
		b.WriteString("| " + strings.Join(repeatString("---", len(header)), " | ") + " |\n")
		for i, row := range rows {
			cells := make([]string, 0, len(header))
			for _, attr := range attrs {
				cells = append(cells, w.formatExampleCell(attr, row[string(attr.ID)]))
			}
			for _, rule := range ruleOrder {
				cells = append(cells, rowExpect[i][rule])
			}
			b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

func repeatString(s string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func (w *Workspace) formatExampleCell(attr *semantic.Attribute, v TypedValue) string {
	if v.Kind == "" || v.IsAbsent() {
		return ""
	}
	if v.IsUnread() {
		return semantic.RowCellNotFetched
	}
	switch w.attributeKind(attr.TypeRef) {
	case "number":
		return authoredValue(v)
	case "truth":
		return authoredValue(v)
	case "date":
		return v.Text
	default:
		return strconv.Quote(v.Text)
	}
}

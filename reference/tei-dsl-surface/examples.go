package dslsurface

import (
	"fmt"
	"strconv"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/syntax"
)

// ExampleTable is one `<!-- tei: example of <data> -->` table, read through the
// product's own scanner and table parser. The table is data: it holds records
// and the answers the author expects for them. It is not a second meaning
// source, and reading it grants nothing.
type ExampleTable struct {
	Data    string
	Headers []string
	Rows    [][]string
	// TypedRows carries rows a product Workspace already resolved to typed
	// values. When set, CheckExamples uses it instead of reading Rows cells.
	TypedRows    []Row
	Expectations []ExampleExpectation
	Line         int
}

// ExampleExpectation is one authored answer. Row is the zero-based example
// row it is about, or -1 when the mark states an answer for all rows together.
type ExampleExpectation struct {
	Rule   string
	Row    int
	Expect string
	Line   int
}

// Mismatch is one authored expectation the typed evaluator does not reproduce.
type Mismatch struct {
	Rule     string `json:"rule"`
	Row      int    `json:"row"`
	Expected string `json:"expected"`
	Got      string `json:"got"`
	Reason   string `json:"reason"`
}

// ReadExamples reads every marked example table of a TEI Markdown source.
// syntax.ScanTEIMarkdownDocument and syntax.ParseRuleExampleTable are the
// product's own; no Markdown table scanner is added here.
func ReadExamples(src string) ([]ExampleTable, error) {
	doc, err := syntax.ScanTEIMarkdownDocument(src)
	if err != nil {
		return nil, &Diagnostics{Items: []Diagnostic{{Code: "E_MARKDOWN_SCAN", Message: err.Error()}}}
	}
	var out []ExampleTable
	var diags []Diagnostic
	for _, table := range doc.Tables {
		// A table whose mark is not `example of` belongs to another reader
		// (Data, decisions, settings); only the example mark is this reader's
		// concern.
		if len(table.Words) < 2 || table.Words[0].Text != "example" || table.Words[1].Text != "of" {
			continue
		}
		parsed, err := syntax.ParseRuleExampleTable(table)
		if err != nil {
			diags = append(diags, Diagnostic{Code: "E_EXAMPLE_TABLE", Message: err.Error()})
			continue
		}
		ex := ExampleTable{Data: string(parsed.Data), Line: table.Mark.Start.Line}
		for _, item := range parsed.Items {
			ex.Headers = append(ex.Headers, item.Text)
		}
		for _, row := range parsed.Rows {
			cells := make([]string, 0, len(row))
			for _, cell := range row {
				cells = append(cells, cell.Text)
			}
			ex.Rows = append(ex.Rows, cells)
		}
		// Rule columns carry qualified rule ids and are read through the
		// expectations below; item headers are the only row cells.
		for _, e := range parsed.Expectations {
			ex.Expectations = append(ex.Expectations, ExampleExpectation{
				Rule:   string(e.Rule),
				Row:    e.Row,
				Expect: string(e.Expect),
				Line:   e.ExpectSpan.Start.Line,
			})
		}
		out = append(out, ex)
	}
	if len(diags) > 0 {
		return nil, &Diagnostics{Items: diags}
	}
	return out, nil
}

// CheckExamples evaluates every authored expectation against the typed
// evaluator. A row expectation is asked of that one record; an all-rows
// expectation is asked of the whole example table. A rule that cannot be found
// or an item whose type is not declared is a refusal, not a mismatch.
func (w *Workspace) CheckExamples(tables []ExampleTable) (int, []Mismatch, error) {
	checks := 0
	var mismatches []Mismatch
	var diags []Diagnostic
	for _, table := range tables {
		rows, dgs := w.exampleRows(table)
		if len(dgs) > 0 {
			diags = append(diags, dgs...)
			continue
		}
		for _, e := range table.Expectations {
			if _, ok := w.RuleByID(e.Rule); !ok {
				diags = append(diags, Diagnostic{Code: "E_EXAMPLE_RULE", Message: fmt.Sprintf("example at line %d expects rule %s, which this source does not declare", e.Line, e.Rule)})
				continue
			}
			var set RowSet
			if e.Row < 0 {
				set = RowSet{Rows: rows, Coverage: CoverageComplete}
			} else {
				if e.Row >= len(rows) {
					diags = append(diags, Diagnostic{Code: "E_EXAMPLE_ROW", Message: fmt.Sprintf("example expectation for rule %s names row %d, but the table has %d row(s)", e.Rule, e.Row+1, len(rows))})
					continue
				}
				set = RowSet{Rows: []Row{rows[e.Row]}, Coverage: CoverageComplete}
			}
			got, err := w.Decide(e.Rule, Rows{table.Data: set})
			if err != nil {
				diags = append(diags, Diagnostic{Code: "E_EXAMPLE_DECIDE", Message: err.Error()})
				continue
			}
			checks++
			if got.State != e.Expect {
				row := e.Row + 1
				if e.Row < 0 {
					row = 0
				}
				mismatches = append(mismatches, Mismatch{
					Rule:     e.Rule,
					Row:      row,
					Expected: e.Expect,
					Got:      got.State,
					Reason:   got.Reason,
				})
			}
		}
	}
	if len(diags) > 0 {
		return 0, nil, &Diagnostics{Items: diags}
	}
	return checks, mismatches, nil
}

// exampleRows converts the authored cells into typed rows. The type comes from
// the declared attribute, never from the cell's spelling: a text column stays
// text even when its value looks like a number.
func (w *Workspace) exampleRows(table ExampleTable) ([]Row, []Diagnostic) {
	if table.TypedRows != nil {
		return table.TypedRows, nil
	}
	var diags []Diagnostic
	data := w.dataByID(table.Data)
	if data == nil {
		return nil, []Diagnostic{{Code: "E_EXAMPLE_DATA", Message: fmt.Sprintf("example at line %d names data %s, which this source does not declare", table.Line, table.Data)}}
	}
	attrIDs := make([]string, 0, len(table.Headers))
	for _, header := range table.Headers {
		if strings.Contains(header, ".") {
			attrIDs = append(attrIDs, "") // a rule column, not an item
			continue
		}
		attr := w.attributeOf(data, header)
		if attr == nil {
			diags = append(diags, Diagnostic{Code: "E_EXAMPLE_ITEM", Message: fmt.Sprintf("example item %q is not an attribute of %s", header, table.Data)})
			attrIDs = append(attrIDs, "")
			continue
		}
		attrIDs = append(attrIDs, string(attr.ID))
	}
	rows := make([]Row, 0, len(table.Rows))
	for i, cells := range table.Rows {
		row := Row{}
		for j, cell := range cells {
			if j >= len(attrIDs) || attrIDs[j] == "" {
				continue
			}
			v, dg := w.cellValue(data, attrIDs[j], cell)
			if dg != nil {
				bad := *dg
				bad.Message = fmt.Sprintf("example row %d: %s", i+1, bad.Message)
				diags = append(diags, bad)
				continue
			}
			row[attrIDs[j]] = v
		}
		rows = append(rows, row)
	}
	if len(diags) > 0 {
		return nil, diags
	}
	return rows, nil
}

func (w *Workspace) dataByID(id string) *semantic.Data {
	for i := range w.Namespace.Data {
		if string(w.Namespace.Data[i].ID) == id {
			return &w.Namespace.Data[i]
		}
	}
	return nil
}

func (w *Workspace) attributeOf(data *semantic.Data, header string) *semantic.Attribute {
	for i := range data.Attributes {
		if data.Attributes[i].Symbol == header {
			return &data.Attributes[i]
		}
	}
	return nil
}

func (w *Workspace) cellValue(data *semantic.Data, attrID, cell string) (TypedValue, *Diagnostic) {
	if cell == "" {
		// An empty value cell states that the record holds no value. It is not
		// zero and not an empty text.
		return TypedValue{Kind: ValueAbsent}, nil
	}
	attr := w.attributeByID(data, attrID)
	if attr == nil {
		bad := Diagnostic{Code: "E_EXAMPLE_ITEM", Message: "attribute not found"}
		return TypedValue{}, &bad
	}
	kind := w.attributeKind(attr.TypeRef)
	switch kind {
	case "number":
		n, err := strconv.ParseFloat(cell, 64)
		if err != nil {
			bad := Diagnostic{Code: "E_EXAMPLE_CELL", Message: fmt.Sprintf("attribute %s reads a number, got %q", attrID, cell)}
			return TypedValue{}, &bad
		}
		return TypedValue{Kind: ValueNumber, Number: n}, nil
	case "truth":
		switch cell {
		case "true":
			return TypedValue{Kind: ValueTruth, Truth: true}, nil
		case "false":
			return TypedValue{Kind: ValueTruth}, nil
		}
		bad := Diagnostic{Code: "E_EXAMPLE_CELL", Message: fmt.Sprintf("attribute %s reads true or false, got %q", attrID, cell)}
		return TypedValue{}, &bad
	case "date":
		return TypedValue{Kind: ValueText, Text: cell}, nil
	default:
		// A text cell is written quoted. `""` is an empty text the record
		// holds, while an empty cell states no value; unquoting keeps the two
		// apart. A cell that opens a quote but does not close it is refused.
		if len(cell) > 0 && cell[0] == '"' {
			if len(cell) >= 2 && cell[len(cell)-1] == '"' {
				if text, err := strconv.Unquote(cell); err == nil {
					return TypedValue{Kind: ValueText, Text: text}, nil
				}
			}
			bad := Diagnostic{Code: "E_EXAMPLE_CELL", Message: fmt.Sprintf("attribute %s has an unterminated quoted text %q", attrID, cell)}
			return TypedValue{}, &bad
		}
		return TypedValue{Kind: ValueText, Text: cell}, nil
	}
}

func (w *Workspace) attributeByID(data *semantic.Data, attrID string) *semantic.Attribute {
	for i := range data.Attributes {
		if string(data.Attributes[i].ID) == attrID {
			return &data.Attributes[i]
		}
	}
	return nil
}

// attributeKind names the reader a declared type asks for. The last segment is
// the standard library's word (std.integer, std.decimal, std.money, std.date,
// std.boolean, std.text, ...); an alias declared in this source is followed to
// its underlying type. An undeclared type keeps its own segment, which reads as
// text unless it is one of the known numeric, date or truth words.
func (w *Workspace) attributeKind(typeRef core.CanonicalID) string {
	id := string(typeRef)
	for i := 0; i < len(w.Namespace.Types); i++ {
		for _, ty := range w.Namespace.Types {
			if string(ty.ID) == id && ty.Kind == semantic.TypeAlias && string(ty.Underlying) != "" {
				id = string(ty.Underlying)
			}
		}
	}
	switch lastSegment(id) {
	case "integer", "decimal", "money", "number", "float", "binary":
		return "number"
	case "date":
		return "date"
	case "boolean", "truth":
		return "truth"
	default:
		return "text"
	}
}

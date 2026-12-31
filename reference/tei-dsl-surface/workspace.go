package dslsurface

import (
	"fmt"
	"strconv"
	"strings"

	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// LoadWorkspace reads a product Workspace with the product's own loader and
// turns what it loaded into this surface's read-only view. The declarations
// are the loaded semantic.Namespace; the implementation selections are the
// manifest's; the example tables become data and expectations the Shell can
// check.
//
// The product loader is the authority for what a Workspace means. This view
// adds no acceptance: it is a read-only projection so the Shell can ask the
// rules of a real Workspace without a second parser.
func LoadWorkspace(root, namespace string) (*Workspace, error) {
	result, err := workspace.Load(root)
	if err != nil {
		return nil, err
	}
	var product *semantic.Namespace
	for i := range result.World.Semantics {
		if namespace == "" || string(result.World.Semantics[i].ID) == namespace {
			if product != nil && namespace == "" {
				return nil, &Diagnostics{Items: []Diagnostic{{Code: "E_WORKSPACE_NAMESPACE", Message: "the Workspace declares more than one semantic namespace; name one with -namespace"}}}
			}
			product = &result.World.Semantics[i]
		}
	}
	if product == nil {
		return nil, &Diagnostics{Items: []Diagnostic{{Code: "E_WORKSPACE_NAMESPACE", Message: fmt.Sprintf("the Workspace declares no semantic namespace %q", namespace)}}}
	}

	//
	// The returned Workspace records Root, so a review surface can read the
	// artifacts its Source Index cites. Root is the loader's own argument, not
	// a second resolution rule.
	w := &Workspace{Root: root,
		Namespace:       *product,
		Aliases:         map[string]string{},
		Operators:       map[string]semantic.Operator{},
		Implementations: map[string]string{},
		Sources:         map[string]SourceRef{},
	}
	for _, op := range product.Operators {
		w.Operators[string(op.ID)] = op
	}
	for _, selection := range result.OperatorImplementations {
		w.Implementations[selection.Operator] = selection.Implementation
	}

	for _, v := range product.Validations {
		rd, dg := ruleDeclFromValidation(w, v)
		if dg != nil {
			return nil, &Diagnostics{Items: []Diagnostic{*dg}}
		}
		w.Rules = append(w.Rules, rd)
		// A loaded validation states no surface key names, so the role records
		// the kind it was declared with and the rule-subject use beside it.
		w.addRole(string(v.ID), RoleRule, []string{"kind:" + string(v.Kind)}, Form{})
		w.Roles[len(w.Roles)-1].Source.Origin = "source-index"
		if rd.Subject != "" {
			w.addRole(rd.Subject, "rule-subject", []string{"by:" + string(v.ID)}, Form{})
			w.Roles[len(w.Roles)-1].Source.Origin = "source-index"
		}
	}

	var tables []ExampleTable
	for _, ex := range result.RuleExamples {
		table, dgs := exampleTableFromRuleExample(ex)
		if len(dgs) > 0 {
			return nil, &Diagnostics{Items: dgs}
		}
		tables = append(tables, table)
	}
	w.AttachExamples(tables)

	// Attach the product's canonical Source Index. The index is the authority
	// for where a declaration is written; a review surface cites it rather than
	// restating a position from its own reading. The build is best-effort by
	// design: a Workspace the loader accepted but whose index cannot be built
	// still loads, and the explanation then says citations=reader rather than
	// showing a position it cannot back.
	index, indexErr := workspace.BuildSourceIndex(root, result)
	if indexErr == nil {
		w.SourceIndex = &index
	}
	// Product Loader locations are per table, not per Data subject. Preserve
	// duplicate example tables as distinct navigators while canonical citations
	// continue to come from Source Index.
	roleIndex := 0
	for _, example := range result.RuleExamples {
		if example.File == "" {
			continue
		}
		for roleIndex < len(w.Roles) && w.Roles[roleIndex].Role != RoleExample {
			roleIndex++
		}
		if roleIndex == len(w.Roles) {
			break
		}
		w.Roles[roleIndex].Source = sourceRefFromIndexRange(example.File, example.Range)
		w.Roles[roleIndex].Source.Origin = "product-loader"
		roleIndex++
	}
	return w, nil
}

// AttachExamples records example tables on the Workspace and adds their
// `example` role. The table is data and an expectation: attaching it does not
// check it and does not accept it.
func (w *Workspace) AttachExamples(tables []ExampleTable) {
	for _, table := range tables {
		w.Examples = append(w.Examples, table)
		keys := make([]string, 0, len(table.Expectations))
		for _, e := range table.Expectations {
			keys = append(keys, "rule:"+e.Rule)
		}
		// Example-table locations are navigational, not role identity. Preserve
		// each individual mark on the role while the digest projection excludes
		// these newly retained provenance fields.
		mark := SourceRef{}
		if table.File != "" && table.Line > 0 {
			mark = SourceRef{File: table.File, Line: table.Line, Col: table.Col, Span: table.Span}
		}
		w.addRole(table.Data, RoleExample, keys, Form{File: mark.File, Line: mark.Line, Col: mark.Col, Span: mark.Span})
		if table.File != "" {
			w.Roles[len(w.Roles)-1].Source.Origin = "reader"
		} else if w.SourceIndex != nil {
			w.Roles[len(w.Roles)-1].Source.Origin = "source-index"
		}
	}
}

func ruleDeclFromValidation(w *Workspace, v semantic.Validation) (RuleDecl, *Diagnostic) {
	rd := RuleDecl{Rule: v, Attribute: string(v.Attribute)}
	subject, ok := dataPrefix(rd.Attribute)
	if !ok {
		d := Diagnostic{Code: "E_RULE_SUBJECT", Message: "attribute " + rd.Attribute + " has no data prefix"}
		return RuleDecl{}, &d
	}
	rd.Subject = subject
	rd.Target = subject
	rd.OperatorID = string(v.Operator)
	rd.RelationID = string(v.Relation)
	rd.Compared = string(v.Compared)
	rd.IfPresent = v.IfPresent
	if v.Kind == semantic.ValidationRelationUnique {
		if rel := w.relationByID(string(v.Relation)); rel != nil {
			rd.Target = string(rel.Target)
			rd.Subject = rd.Target
		}
	}
	if v.Kind == semantic.ValidationOperator {
		op, ok := w.Operators[rd.OperatorID]
		if !ok {
			d := Diagnostic{Code: "E_OPERATOR_UNKNOWN", Message: "operator " + rd.OperatorID + " is not declared"}
			return RuleDecl{}, &d
		}
		// The subject supplies the first input; the loader omits it from
		// Validation.Inputs. Rebuild the full binding list the evaluator needs.
		inputs := make([]RuleInput, 0, len(op.Inputs))
		for i, in := range op.Inputs {
			if i == 0 {
				inputs = append(inputs, RuleInput{Name: in.Name, Ref: rd.Attribute})
				continue
			}
			binding, ok := productAssignment(v.Inputs, in.Name)
			if !ok {
				d := Diagnostic{Code: "E_INPUT_UNBOUND", Message: "operator input " + in.Name + " of " + rd.OperatorID + " is not assigned"}
				return RuleDecl{}, &d
			}
			inputs = append(inputs, binding)
		}
		rd.Inputs = inputs
	}
	return rd, nil
}

func productAssignment(assignments []semantic.ValidationInputAssignment, name string) (RuleInput, bool) {
	for _, a := range assignments {
		if a.Name != name {
			continue
		}
		in := RuleInput{Name: a.Name, AbsentAs: a.AbsentAs, IfPresent: a.IfPresent}
		if c, ok := constantFromAuthored(a.Value); ok {
			in.Constant = &c
		} else {
			in.Ref = a.Value
		}
		return in, true
	}
	return RuleInput{}, false
}

func constantFromAuthored(value string) (TypedValue, bool) {
	if len(value) >= 2 && strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) {
		s, err := strconv.Unquote(value)
		if err == nil {
			return TypedValue{Kind: ValueText, Text: s}, true
		}
		return TypedValue{}, false
	}
	if n, err := strconv.ParseFloat(value, 64); err == nil {
		return TypedValue{Kind: ValueNumber, Number: n}, true
	}
	if value == "true" || value == "false" {
		return TypedValue{Kind: ValueTruth, Truth: value == "true"}, true
	}
	return TypedValue{}, false
}

func exampleTableFromRuleExample(ex workspace.RuleExample) (ExampleTable, []Diagnostic) {
	var diags []Diagnostic
	tableSource := sourceRefFromIndexRange(ex.File, ex.Range)
	table := ExampleTable{
		File: ex.File, Data: string(ex.Data), DataSource: sourceRefFromIndexRange(ex.File, ex.DataSpan),
		Line: tableSource.Line, Col: tableSource.Col, Span: tableSource.Span,
	}
	rows := make([]Row, 0, len(ex.Rows))
	for _, item := range ex.Items {
		table.Headers = append(table.Headers, item.Symbol)
		table.HeaderSources = append(table.HeaderSources, sourceRefFromIndexRange(ex.File, item.Range))
	}
	for i, row := range ex.Rows {
		out := Row{}
		for j, cell := range row {
			if j >= len(ex.Items) {
				continue
			}
			item := ex.Items[j]
			if cell.Text == "" {
				out[string(item.Attribute)] = TypedValue{Kind: ValueAbsent}
				continue
			}
			if semantic.IsOperatorCaseNotFetchedWord(cell.Text) {
				out[string(item.Attribute)] = TypedValue{Kind: ValueUnread}
				continue
			}
			v, dg := exampleCell(item, cell.Text)
			if dg != nil {
				bad := *dg
				bad.Message = fmt.Sprintf("example row %d: %s", i+1, bad.Message)
				bad.File, bad.Line, bad.Col = ex.File, cell.Range.Start.Line, cell.Range.Start.Column
				bad.Span = Span{Start: cell.Range.Start.Offset, End: cell.Range.End.Offset}
				diags = append(diags, bad)
				continue
			}
			out[string(item.Attribute)] = v
		}
		rows = append(rows, out)
	}
	for _, row := range ex.Rows {
		sources := make([]SourceRef, 0, len(row))
		for _, cell := range row {
			sources = append(sources, sourceRefFromIndexRange(ex.File, cell.Range))
		}
		table.RowSources = append(table.RowSources, sources)
	}
	table.TypedRows = rows
	for _, e := range ex.Expectations {
		source := sourceRefFromIndexRange(ex.File, e.Range)
		ruleSource := sourceRefFromIndexRange(ex.File, e.RuleRange)
		table.Expectations = append(table.Expectations, ExampleExpectation{
			Rule: string(e.Rule), Row: e.Row, Expect: string(e.Expect),
			File: source.File, Line: source.Line, Col: source.Col, Span: source.Span,
			RuleFile: ruleSource.File, RuleLine: ruleSource.Line, RuleCol: ruleSource.Col, RuleSpan: ruleSource.Span, RuleOrigin: "product-loader",
		})
	}
	return table, diags
}

func sourceRefFromIndexRange(file string, sourceRange sourceindex.Range) SourceRef {
	return SourceRef{
		File: file,
		Line: sourceRange.Start.Line,
		Col:  sourceRange.Start.Column,
		Span: Span{Start: sourceRange.Start.Offset, End: sourceRange.End.Offset},
	}
}

func exampleCell(item workspace.RuleExampleItem, text string) (TypedValue, *Diagnostic) {
	switch {
	case item.Numeric:
		n, err := strconv.ParseFloat(text, 64)
		if err != nil {
			d := Diagnostic{Code: "E_EXAMPLE_CELL", Message: "attribute " + string(item.Attribute) + " reads a number, got " + strconv.Quote(text)}
			return TypedValue{}, &d
		}
		return TypedValue{Kind: ValueNumber, Number: n}, nil
	case item.Truth:
		if text == "true" || text == "false" {
			return TypedValue{Kind: ValueTruth, Truth: text == "true"}, nil
		}
		d := Diagnostic{Code: "E_EXAMPLE_CELL", Message: "attribute " + string(item.Attribute) + " reads true or false"}
		return TypedValue{}, &d
	case item.Date:
		return TypedValue{Kind: ValueText, Text: text}, nil
	case item.Text:
		if text != "" && text[0] == '"' {
			if len(text) >= 2 && text[len(text)-1] == '"' {
				if s, err := strconv.Unquote(text); err == nil {
					return TypedValue{Kind: ValueText, Text: s}, nil
				}
			}
			d := Diagnostic{Code: "E_EXAMPLE_CELL", Message: "attribute " + string(item.Attribute) + " has an unterminated quoted text"}
			return TypedValue{}, &d
		}
		return TypedValue{Kind: ValueText, Text: text}, nil
	default:
		if text != "" && text[0] == '"' {
			if len(text) >= 2 && text[len(text)-1] == '"' {
				if s, err := strconv.Unquote(text); err == nil {
					return TypedValue{Kind: ValueText, Text: s}, nil
				}
			}
			d := Diagnostic{Code: "E_EXAMPLE_CELL", Message: "attribute " + string(item.Attribute) + " has an unterminated quoted text"}
			return TypedValue{}, &d
		}
		if n, err := strconv.ParseFloat(text, 64); err == nil {
			return TypedValue{Kind: ValueNumber, Number: n}, nil
		}
		return TypedValue{Kind: ValueText, Text: text}, nil
	}
}

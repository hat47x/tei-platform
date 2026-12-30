package dslsurface

import (
	"fmt"
	"strconv"
	"strings"

	"tei/internal/semantic"
)

// ProjectMarkdown writes the lowered operators and rules back as a
// `tei.authoring/v1` Markdown source, so the product Workspace Loader can read
// what this surface read. It projects operators and rules; Type and Data are
// written by ProjectNativeTEI in the native `.tei` grammar.
//
// The projection is the inverse of the reader for the constructs it supports.
// A rule whose scope this surface cannot write in the product grammar (for
// instance a `for each` grouped operator rule) is refused with a position
// instead of being emitted as something the product would read differently.
func ProjectMarkdown(w *Workspace) (string, error) {
	var b strings.Builder
	ns := string(w.Namespace.ID)
	if ns == "" {
		return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_NAMESPACE", Message: "cannot project a source without a namespace"}}}
	}
	fmt.Fprintf(&b, "namespace %s\n", ns)

	// Types and Data belong to the native grammar (ProjectNativeTEI); the
	// authoring Markdown carries operators and rules. Writing a `type` line
	// here would make the product authoring reader refuse the source.
	for _, op := range w.Namespace.Operators {
		fmt.Fprintf(&b, "\noperator %s:\n", op.ID)
		for _, in := range op.Inputs {
			line := "  takes " + in.Name + ": " + string(in.Type)
			if in.OfEachRow {
				line += " of each row"
			}
			if in.AbsentAs != "" {
				line += " absent as " + in.AbsentAs
			}
			b.WriteString(line + "\n")
		}
		switch {
		case op.RefutesOnSomeRows:
			b.WriteString("  refutes on some rows\n")
		case op.ConfirmsOnSomeRows:
			b.WriteString("  confirms on some rows\n")
		}
	}

	for _, rd := range w.Rules {
		if rd.GroupBy != "" {
			return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_GROUPED", Message: fmt.Sprintf("rule %s uses for each %s; the product rule-authoring surface has no operator scope, so it is not projected", rd.Rule.ID, rd.GroupBy)}}}
		}
		line, dg := projectRule(w, rd)
		if dg != nil {
			return "", &Diagnostics{Items: []Diagnostic{*dg}}
		}
		fmt.Fprintf(&b, "\nrule %s:\n  %s\n", rd.Rule.ID, line)
	}
	return b.String(), nil
}

func projectRule(w *Workspace, rd RuleDecl) (string, *Diagnostic) {
	var b strings.Builder
	b.WriteString(string(rd.Rule.Attribute))
	switch rd.Rule.Kind {
	case semantic.ValidationPositive:
		b.WriteString(" is positive")
	case semantic.ValidationRelationUnique:
		if rd.Rule.Relation == "" {
			d := Diagnostic{Code: "E_PROJECT_RULE", Message: fmt.Sprintf("rule %s is relation-unique but names no relation", rd.Rule.ID), Line: rd.Source.Line, Col: rd.Source.Col}
			return "", &d
		}
		b.WriteString(" is unique per " + string(rd.Rule.Relation))
	case semantic.ValidationNotAfter:
		if rd.Compared == "" {
			d := Diagnostic{Code: "E_PROJECT_RULE", Message: fmt.Sprintf("rule %s is not-after but names no compared attribute", rd.Rule.ID), Line: rd.Source.Line, Col: rd.Source.Col}
			return "", &d
		}
		b.WriteString(" is not after " + rd.Compared)
		if rd.IfPresent {
			b.WriteString(" if present")
		}
	case semantic.ValidationOperator:
		if rd.OperatorID == "" {
			d := Diagnostic{Code: "E_PROJECT_RULE", Message: fmt.Sprintf("rule %s names no operator", rd.Rule.ID), Line: rd.Source.Line, Col: rd.Source.Col}
			return "", &d
		}
		b.WriteString(" is " + rd.OperatorID)
		op, ok := w.Operators[rd.OperatorID]
		if !ok {
			d := Diagnostic{Code: "E_PROJECT_RULE", Message: fmt.Sprintf("rule %s refers to operator %s, which the source does not declare", rd.Rule.ID, rd.OperatorID), Line: rd.Source.Line, Col: rd.Source.Col}
			return "", &d
		}
		for i, in := range rd.Inputs {
			explicit := i > 0 || in.Ref != rd.Attribute || in.Constant != nil
			if !explicit {
				continue
			}
			if i >= len(op.Inputs) || op.Inputs[i].Name != in.Name {
				d := Diagnostic{Code: "E_PROJECT_RULE", Message: fmt.Sprintf("rule %s binds input %s out of signature order", rd.Rule.ID, in.Name), Line: rd.Source.Line, Col: rd.Source.Col}
				return "", &d
			}
			b.WriteString(" " + in.Name + ": " + projectValue(in))
			if in.AbsentAs != "" {
				b.WriteString(" or " + in.AbsentAs)
			}
			if in.IfPresent {
				b.WriteString(" if present")
			}
		}
	default:
		d := Diagnostic{Code: "E_PROJECT_RULE", Message: fmt.Sprintf("rule %s has kind %q, which this projection does not write", rd.Rule.ID, rd.Rule.Kind), Line: rd.Source.Line, Col: rd.Source.Col}
		return "", &d
	}
	if rd.ScopeRelation != "" && !(rd.Rule.Kind == semantic.ValidationRelationUnique && rd.ScopeRelation == string(rd.Rule.Relation)) {
		// The product accepts a scope only for an operator that reads a column over
		// all rows; for a per-record operator it refuses the authored scope
		// ("operator accepts no scope"). A per-record rule is decided per record, so
		// dropping the scope from the projection loses nothing of its answer; the
		// row-scoped transport gap stays D3.
		emit := true
		if rd.Rule.Kind == semantic.ValidationOperator {
			if op, ok := w.Operators[rd.OperatorID]; ok && !operatorHasEachRowInput(op) {
				emit = false
			}
		}
		if emit {
			b.WriteString(" per " + rd.ScopeRelation)
		}
	}
	return b.String(), nil
}

func projectValue(in RuleInput) string {
	if in.Constant == nil {
		return in.Ref
	}
	if in.Constant.Kind == ValueText {
		return strconv.Quote(in.Constant.Text)
	}
	return authoredValue(*in.Constant)
}

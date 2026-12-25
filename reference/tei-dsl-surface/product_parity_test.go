package dslsurface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// The product rule-authoring surface is already a reader: an author writes
//
//	rule sales.order_line.quantity_in_range:
//	  sales.order_line.quantity is sales.within low: 0 high: 100
//
// This test feeds the same source text to syntax.ParseRuleAuthoringFile and to
// our surface, and compares the declarations the two readers produce. Neither
// reader decides acceptance; they must only agree about what was written.
func TestSameSourceIsReadByTheProductRuleAuthoringSurface(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("fixtures", "product.rules.dsl"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	product, err := syntax.ParseRuleAuthoringFile(string(b))
	if err != nil {
		t.Fatalf("product rule authoring refused the source: %v", err)
	}

	w, err := lowerSource(t, string(b))
	if err != nil {
		t.Fatalf("surface refused the source: %v", err)
	}

	if len(product.Operators) != len(w.Namespace.Operators) {
		t.Fatalf("operators: product %d, surface %d", len(product.Operators), len(w.Namespace.Operators))
	}
	for _, po := range product.Operators {
		id := string(po.ID)
		op, ok := w.Operators[id]
		if !ok {
			t.Fatalf("surface is missing operator %s", id)
		}
		if len(po.Inputs) != len(op.Inputs) {
			t.Fatalf("%s: inputs product %d, surface %d", id, len(po.Inputs), len(op.Inputs))
		}
		for i, pi := range po.Inputs {
			name := pi.Name
			if name == "" {
				name = "value"
			}
			oi := op.Inputs[i]
			if name != oi.Name {
				t.Fatalf("%s input %d: product name %q, surface %q", id, i, name, oi.Name)
			}
			if string(pi.Word) != string(oi.Type) {
				t.Fatalf("%s input %d: product type %q, surface %q", id, i, pi.Word, oi.Type)
			}
			if pi.OfEachRow != oi.OfEachRow {
				t.Fatalf("%s input %d: of-each-row differs", id, i)
			}
			if pi.AbsentAs != oi.AbsentAs {
				t.Fatalf("%s input %d: absent-as %q vs %q", id, i, pi.AbsentAs, oi.AbsentAs)
			}
		}
		if po.RefutesOnSomeRows != op.RefutesOnSomeRows {
			t.Fatalf("%s: refutes flag differs", id)
		}
		if po.ConfirmsOnSomeRows != op.ConfirmsOnSomeRows {
			t.Fatalf("%s: confirms flag differs", id)
		}
	}

	if len(product.Rules) != len(w.Rules) {
		t.Fatalf("rules: product %d, surface %d", len(product.Rules), len(w.Rules))
	}
	for _, pr := range product.Rules {
		id := string(pr.ID)
		rd, ok := w.RuleByID(id)
		if !ok {
			t.Fatalf("surface is missing rule %s", id)
		}
		if string(rd.Rule.Attribute) != pr.Subject.Text {
			t.Fatalf("%s: subject product %q, surface %q", id, pr.Subject.Text, rd.Rule.Attribute)
		}
		if k := validationKindFor(pr); rd.Rule.Kind != k {
			t.Fatalf("%s: kind product %q, surface %q", id, k, rd.Rule.Kind)
		}
		if pr.Operator != nil && string(rd.Rule.Operator) != pr.Operator.Text {
			t.Fatalf("%s: operator product %q, surface %q", id, pr.Operator.Text, rd.Rule.Operator)
		}
		if pr.Scope != nil && string(rd.Rule.Relation) != pr.Scope.Text {
			t.Fatalf("%s: scope product %q, surface %q", id, pr.Scope.Text, rd.Rule.Relation)
		}
		if len(pr.Inputs) != len(rd.Rule.Inputs) {
			// The surface adds the subject as the first input when the rule did
			// not repeat it, which the product assignment list omits.
			extra := len(rd.Rule.Inputs) - len(pr.Inputs)
			if extra != 1 {
				t.Fatalf("%s: inputs product %d, surface %d", id, len(pr.Inputs), len(rd.Rule.Inputs))
			}
		}
		for _, pi := range pr.Inputs {
			found := false
			for _, ai := range rd.Rule.Inputs {
				if ai.Name == pi.Name && ai.Value == pi.Value {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s: surface has no assignment %s=%s (has %v)", id, pi.Name, pi.Value, rd.Rule.Inputs)
			}
		}
	}
}

// The parity test also fixes where the subject binding lives: the product
// loader omits it from semantic.Validation.Inputs because the rule text does
// not repeat it, while the evaluator needs it. The surface keeps both facts:
// RuleDecl.Inputs carries the complete binding list, the candidate omits the
// implicit subject.
func TestSubjectBindingLivesInTheEvaluatorNotTheCandidate(t *testing.T) {
	src := `namespace sales
operator sales.non_negative
  takes value: number
rule sales.order_line.quantity_positive
  sales.order_line.quantity is sales.non_negative
`
	w, err := lowerSource(t, src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	rd, ok := w.RuleByID("sales.order_line.quantity_positive")
	if !ok {
		t.Fatalf("rule missing")
	}
	if len(rd.Rule.Inputs) != 0 {
		t.Fatalf("candidate inputs = %v, want the implicit subject omitted", rd.Rule.Inputs)
	}
	if len(rd.Inputs) != 1 || rd.Inputs[0].Name != "value" || rd.Inputs[0].Ref != "sales.order_line.quantity" {
		t.Fatalf("evaluator bindings = %v", rd.Inputs)
	}
}

func validationKindFor(pr syntax.RuleAuthoring) semantic.ValidationKind {
	switch pr.Predicate {
	case syntax.RulePredicatePositive:
		return semantic.ValidationPositive
	case syntax.RulePredicateUnique:
		return semantic.ValidationRelationUnique
	case syntax.RulePredicateOperator:
		return semantic.ValidationOperator
	case syntax.RulePredicateNotAfter:
		return semantic.ValidationNotAfter
	default:
		return ""
	}
}

// LoadRowsFile must accept both the plain array and the explicit-coverage
// object, and the coverage must be carried into the decision.
func TestRowsCarryExplicitCoverage(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.partial.dsl"))
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.partial.json"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if rows["sales.order_line"].Coverage != CoveragePartial {
		t.Fatalf("coverage = %q", rows["sales.order_line"].Coverage)
	}
	d, err := w.Decide("sales.order_line.quantity_in_range", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if d.Coverage != CoveragePartial || d.State != StateNotSatisfied {
		t.Fatalf("decision = %+v", d)
	}
}

func TestRowsPlainArrayMeansComplete(t *testing.T) {
	rows, err := ParseRows([]byte(`{"sales.order_line": []}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if rows["sales.order_line"].Coverage != CoverageComplete {
		t.Fatalf("coverage = %q", rows["sales.order_line"].Coverage)
	}
}

func TestRowsRefuseUnknownCoverage(t *testing.T) {
	_, err := ParseRows([]byte(`{"sales.order_line": {"coverage": "guess", "rows": []}}`))
	ds, ok := err.(*Diagnostics)
	if !ok || !strings.Contains(ds.Items[0].Code, "E_ROWS_COVERAGE") {
		t.Fatalf("err = %v", err)
	}
}

func TestRowsRefuseObjectWithoutRows(t *testing.T) {
	_, err := ParseRows([]byte(`{"sales.order_line": {"coverage": "partial"}}`))
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_ROWS_COVERAGE" {
		t.Fatalf("err = %v", err)
	}
}

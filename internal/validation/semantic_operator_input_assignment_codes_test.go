package validation

import (
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// A rule may be written in one source and the operator it names in another, so
// the assignment of operator inputs is checked where both are present: the
// World. Each check reports its own code, produced here one change at a time from
// a World the validator accepts.
func TestSemanticOperatorInputAssignmentCodesAreProduced(t *testing.T) {
	valid := func() ir.World {
		return ir.World{
			Semantics: []semantic.Namespace{
				{
					ID: "sales",
					Data: []semantic.Data{{
						ID: "sales.order_line",
						Attributes: []semantic.Attribute{
							{ID: "sales.order_line.quantity", Symbol: "quantity", TypeRef: "std.decimal"},
							{ID: "sales.order_line.limit", Symbol: "limit", TypeRef: "std.decimal"},
						},
					}},
					Operators: []semantic.Operator{{
						ID: "sales.within", Symbol: "within", Input: semantic.OperatorInputNumber,
						Inputs: []semantic.OperatorInputDeclaration{
							{Name: "value", Type: semantic.OperatorInputNumber},
							{Name: "low", Type: semantic.OperatorInputNumber},
							{Name: "high", Type: semantic.OperatorInputNumber},
						},
					}},
					Validations: []semantic.Validation{{
						ID: "sales.order_line.within_range", Symbol: "within_range",
						Kind: semantic.ValidationOperator, Attribute: "sales.order_line.quantity",
						Operator: "sales.within",
						Inputs: []semantic.ValidationInputAssignment{
							{Name: "low", Value: "0"},
							{Name: "high", Value: "100"},
						},
					}},
				},
				{ID: "std", Types: []semantic.Type{
					{ID: "std.decimal", Symbol: "Decimal", Kind: semantic.TypePrimitive},
				}},
			},
		}
	}
	if diagnostics := Validate(valid()); len(diagnostics) != 0 {
		t.Fatalf("baseline world is rejected: %+v", diagnostics)
	}

	// A World can arrive without the authoring parser. Reject a second
	// assignment by name, not by value or the position in the signature.
	const limit = "sales.order_line.limit"
	for _, tc := range []struct{ first, second string }{
		{"100", "100"}, {"100", "250"}, {"250", "100"},
		{limit, "100"}, {"100", limit}, {limit, limit},
	} {
		t.Run("duplicate high "+tc.first+" then "+tc.second, func(t *testing.T) {
			w := valid()
			rule := &w.Semantics[0].Validations[0]
			rule.Inputs = []semantic.ValidationInputAssignment{
				{Name: "high", Value: tc.first},
				{Name: "low", Value: "0"},
				{Name: "high", Value: tc.second},
			}
			got := Validate(w)
			if len(got) != 1 || got[0].Severity != Error || got[0].Code != "SEMANTIC_VALIDATION_OPERATOR_INPUT_DOUBLE_BOUND" {
				t.Fatalf("want only a duplicate input error: %+v", got)
			}
			d := got[0]
			wantMessage := "operator semantic validation " + string(rule.ID) + " assigns operator " + string(rule.Operator) +
				" input \"high\" at both inputs[0] and inputs[2]; assign it only once"
			if d.Subject == nil || d.Subject.Kind != "semantic-validation" || d.Subject.ID != string(rule.ID) ||
				d.Message != wantMessage {
				t.Fatalf("refusal must locate both assignments in the rule: %+v", d)
			}
		})
	}
	t.Run("distinct inputs may share one column", func(t *testing.T) {
		w := valid()
		rule := &w.Semantics[0].Validations[0]
		rule.Inputs = []semantic.ValidationInputAssignment{{Name: "high", Value: limit}, {Name: "low", Value: limit}}
		if got := Validate(w); len(got) != 0 {
			t.Fatalf("valid bindings rejected: %+v", got)
		}
	})

	cases := []struct {
		name    string
		mutate  func(w *ir.World)
		want    string
		subject string
	}{
		{"conditional input on an unsupported numeric signature", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs[0].Value = "sales.order_line.limit"
			w.Semantics[0].Validations[0].Inputs[0].IfPresent = true
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_CONDITION_UNSUPPORTED", "sales.order_line.within_range"},
		{"a rule assigns an input the operator does not take", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs = []semantic.ValidationInputAssignment{
				{Name: "nope", Value: "0"},
				{Name: "high", Value: "100"},
			}
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_UNDECLARED", "sales.order_line.within_range"},
		{"a rule leaves a declared input unassigned", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs = []semantic.ValidationInputAssignment{
				{Name: "low", Value: "0"},
			}
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_UNASSIGNED", "sales.order_line.within_range"},
		{"a rule assigns the input the subject supplies", func(w *ir.World) {
			w.Semantics[0].Validations[0].Inputs = []semantic.ValidationInputAssignment{
				{Name: "value", Value: "sales.order_line.limit"},
				{Name: "low", Value: "0"},
				{Name: "high", Value: "100"},
			}
		}, "SEMANTIC_VALIDATION_OPERATOR_INPUT_DOUBLE_BOUND", "sales.order_line.within_range"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := valid()
			tc.mutate(&world)
			found := false
			for _, diagnostic := range Validate(world) {
				if diagnostic.Code != tc.want {
					continue
				}
				found = true
				if diagnostic.Subject == nil || diagnostic.Subject.ID != tc.subject {
					t.Fatalf("subject=%v, want %q: %s", diagnostic.Subject, tc.subject, diagnostic.Message)
				}
			}
			if !found {
				t.Fatalf("%s was not reported", tc.want)
			}
		})
	}
}

// A conditional assignment must survive whole-World validation, not only
// parsing and direct evaluation. Its absence semantics change the rule's
// identity; it is not redundant with the unconditional comparison.
func TestConditionalDateInputWorldValidation(t *testing.T) {
	valid := func() ir.World {
		return ir.World{
			Semantics: []semantic.Namespace{
				{
					ID: "sales",
					Data: []semantic.Data{{
						ID: "sales.order_line",
						Attributes: []semantic.Attribute{
							{ID: "sales.order_line.shipped_on", Symbol: "shippedOn", TypeRef: "std.date"},
							{ID: "sales.order_line.cutoff", Symbol: "cutoff", TypeRef: "std.date"},
						},
					}},
					Operators: []semantic.Operator{{
						ID: "sales.before", Symbol: "before", Input: semantic.OperatorInputDate,
						Inputs: []semantic.OperatorInputDeclaration{
							{Name: "value", Type: semantic.OperatorInputDate},
							{Name: "cutoff", Type: semantic.OperatorInputDate, AbsentAs: "open"},
						},
					}},
					Validations: []semantic.Validation{{
						ID: "sales.order_line.before_cutoff", Symbol: "before_cutoff",
						Kind: semantic.ValidationOperator, Attribute: "sales.order_line.shipped_on",
						Operator: "sales.before",
						Inputs: []semantic.ValidationInputAssignment{
							{Name: "cutoff", Value: "sales.order_line.cutoff", IfPresent: true},
						},
					}},
				},
				{ID: "std", Types: []semantic.Type{
					{ID: "std.date", Symbol: "Date", Kind: semantic.TypePrimitive},
				}},
			},
		}
	}
	world := valid()
	if diagnostics := Validate(world); len(diagnostics) != 0 {
		t.Fatalf("supported conditional date binding refused: %+v", diagnostics)
	}
	plain := world.Semantics[0].Validations[0]
	plain.ID, plain.Symbol = "sales.order_line.before_cutoff_plain", "before_cutoff_plain"
	plain.Inputs = append([]semantic.ValidationInputAssignment(nil), plain.Inputs...)
	plain.Inputs[0].IfPresent = false
	world.Semantics[0].Validations = append(world.Semantics[0].Validations, plain)
	if diagnostics := Validate(world); len(diagnostics) != 0 {
		t.Fatalf("conditional and plain comparisons were not distinguished: %+v", diagnostics)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*semantic.Validation)
	}{
		{"constant", func(r *semantic.Validation) { r.Inputs[0].Value = "2026-04-01" }},
		{"mapping as well as condition", func(r *semantic.Validation) { r.Inputs[0].AbsentAs = "open" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := valid()
			tc.mutate(&world.Semantics[0].Validations[0])
			diagnostics := Validate(world)
			if len(diagnostics) != 1 {
				t.Fatalf("diagnostics=%+v, want exactly one", diagnostics)
			}
			d := diagnostics[0]
			if d.Code != "SEMANTIC_VALIDATION_OPERATOR_INPUT_CONDITION_UNSUPPORTED" ||
				d.Severity != Error || d.Subject == nil || d.Subject.ID != "sales.order_line.before_cutoff" {
				t.Fatalf("unexpected conditional input diagnostic: %+v", d)
			}
		})
	}
}

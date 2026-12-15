package validation

import (
	"strconv"
	"strings"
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

	// A column of another record is no more available than an undeclared
	// column, even when its name and numeric type match. A rule over rows
	// still names the relation's target, not the single-record diagnostic.
	for _, tc := range []struct {
		name, high string
		rows       bool
		highType   semantic.OperatorInput
		want       string
	}{
		{"decimal literal", "12.50", false, "number", ""},
		{"quoted dotted text", "\"sales.order.limit\"", false, "text", ""},
		{"presence literal", "absent", false, "presence", ""},
		{"presence here", "sales.order_line.due", false, "presence", ""},
		{"presence elsewhere", "sales.order.due", false, "presence", "SEMANTIC_VALIDATION_OPERATOR_INPUT_REQUIRES_SAME_DATA"},
		{"same record", "sales.order_line.limit", false, "number", ""},
		{"same attribute", "sales.order_line.quantity", false, "number", ""},
		{"undeclared column", "sales.order_line.missing", false, "number", "UNKNOWN_SEMANTIC_VALIDATION_OPERATOR_INPUT_ATTRIBUTE"},
		{"same type on another record", "sales.order.limit", false, "number", "SEMANTIC_VALIDATION_OPERATOR_INPUT_REQUIRES_SAME_DATA"},
		{"wrong type here", "sales.order_line.limit", false, "date", "SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH"},
		{"wrong type elsewhere", "sales.order.limit", false, "date", "SEMANTIC_VALIDATION_OPERATOR_INPUT_REQUIRES_SAME_DATA"},
		{"row column", "sales.order_line.limit", true, "number", ""},
		{"undeclared row column", "sales.order_line.missing", true, "number", "SEMANTIC_VALIDATION_OPERATOR_INPUT_OUTSIDE_RELATION_TARGET"},
		{"another record on a row rule", "sales.order.limit", true, "number", "SEMANTIC_VALIDATION_OPERATOR_INPUT_OUTSIDE_RELATION_TARGET"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := valid()
			ns := &w.Semantics[0]
			w.Semantics[1].Types = append(w.Semantics[1].Types, semantic.Type{ID: "std.date", Symbol: "Date", Kind: semantic.TypePrimitive})
			ns.Data[0].Attributes = append(ns.Data[0].Attributes, semantic.Attribute{ID: "sales.order_line.due", Symbol: "due", TypeRef: "std.date"})
			ns.Data = append(ns.Data, semantic.Data{
				ID: "sales.order",
				Attributes: []semantic.Attribute{
					{ID: "sales.order.limit", Symbol: "limit", TypeRef: "std.decimal"},
					{ID: "sales.order.due", Symbol: "due", TypeRef: "std.date"},
				},
				Relations: []semantic.Relation{{ID: "sales.order.lines", Symbol: "lines", Target: "sales.order_line", Cardinality: semantic.CardinalityMany}},
			})
			rule := &ns.Validations[0]
			rule.Inputs[1].Value = tc.high
			ns.Operators[0].Inputs[2].Type = tc.highType
			if tc.rows {
				ns.Operators[0].Inputs[0].OfEachRow = true
				rule.Relation = "sales.order.lines"
			}
			got := Validate(w)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("valid input refused: %+v", got)
				}
				return
			}
			if len(got) != 1 || !HasErrors(got) || got[0].Code != tc.want {
				t.Fatalf("want only %s, got %+v", tc.want, got)
			}
			d := got[0]
			if d.Subject == nil || d.Subject.Kind != "semantic-validation" || d.Subject.ID != string(rule.ID) ||
				!strings.Contains(d.Message, tc.high) || !strings.Contains(d.Message, "input \"high\"") ||
				(!tc.rows && !strings.Contains(d.Message, string(rule.Operator))) {
				t.Fatalf("refusal must identify the rule, input and column: %+v", d)
			}
		})
	}

	// Diagnose the signature before looking up an attribute that cannot
	// be read through that input at all. Keep all required inputs assigned
	// so that an unassigned-input error cannot obscure this contrast.
	t.Run("signature before column ownership", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			want string
		}{
			{"nope", "SEMANTIC_VALIDATION_OPERATOR_INPUT_UNDECLARED"},
			{"value", "SEMANTIC_VALIDATION_OPERATOR_INPUT_DOUBLE_BOUND"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w := valid()
				rule := &w.Semantics[0].Validations[0]
				rule.Inputs = append(rule.Inputs, semantic.ValidationInputAssignment{
					Name: tc.name, Value: "sales.order_line.missing",
				})
				got := Validate(w)
				if len(got) != 1 || !HasErrors(got) || got[0].Code != tc.want {
					t.Fatalf("want only %s, got %+v", tc.want, got)
				}
				d := got[0]
				if d.Subject == nil || d.Subject.Kind != "semantic-validation" || d.Subject.ID != string(rule.ID) ||
					!strings.Contains(d.Message, "input "+strconv.Quote(tc.name)) {
					t.Fatalf("signature refusal must identify the rule and input: %+v", d)
				}
			})
		}
	})

	// A World can name the subject explicitly and leave another input
	// unnamed. That input is bound as "value", including its column checks.
	t.Run("implicit value input", func(t *testing.T) {
		w := valid()
		op := &w.Semantics[0].Operators[0]
		op.InputName, op.Inputs[0].Name = "base", "base"
		op.Inputs[2].Name = ""
		op.Inputs[2].Type = semantic.OperatorInputDate
		binding := &w.Semantics[0].Validations[0].Inputs[1]
		binding.Name, binding.Value = "value", "sales.order_line.limit"
		if got := Validate(w); len(got) != 1 || got[0].Code != "SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH" {
			t.Fatalf("implicit date input must reject a decimal column: %+v", got)
		}
		binding.Value = "sales.order_line.missing"
		if got := Validate(w); len(got) != 1 || got[0].Code != "UNKNOWN_SEMANTIC_VALIDATION_OPERATOR_INPUT_ATTRIBUTE" {
			t.Fatalf("implicit input must reject an unknown column: %+v", got)
		}
	})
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
	// IfPresent controls the treatment of an absent value, not whether a
	// column is declared and available in this record.
	for _, tc := range []struct {
		column string
		want   string
	}{
		{"sales.order_line.missing", "UNKNOWN_SEMANTIC_VALIDATION_OPERATOR_INPUT_ATTRIBUTE"},
		{"sales.order.cutoff", "SEMANTIC_VALIDATION_OPERATOR_INPUT_REQUIRES_SAME_DATA"},
	} {
		t.Run("conditional "+tc.column, func(t *testing.T) {
			w := valid()
			ns := &w.Semantics[0]
			ns.Data = append(ns.Data, semantic.Data{
				ID: "sales.order",
				Attributes: []semantic.Attribute{
					{ID: "sales.order.cutoff", Symbol: "cutoff", TypeRef: "std.date"},
				},
			})
			ns.Validations[0].Inputs[0].Value = tc.column
			got := Validate(w)
			if len(got) != 1 || got[0].Code != tc.want || got[0].Severity != Error {
				t.Fatalf("want only %s, got %+v", tc.want, got)
			}
			d := got[0]
			if d.Subject == nil || d.Subject.ID != "sales.order_line.before_cutoff" ||
				!strings.Contains(d.Message, tc.column) || !strings.Contains(d.Message, "input \"cutoff\"") {
				t.Fatalf("refusal must identify the conditional input and column: %+v", d)
			}
		})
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

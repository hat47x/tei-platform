package goemit_test

import (
	"bytes"
	"fmt"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/semantic"
)

func rowComparisonInput() goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        "sales.order.lines.every_line_at_most",
			Kind:      semantic.ValidationOperator,
			Attribute: "sales.order_line.quantity",
			Relation:  "sales.order.lines",
			Operator:  "sales.every_line_at_most",
			Inputs: []semantic.ValidationInputAssignment{
				{Name: "limit", Value: "sales.order_line.unit_price"},
			},
		},
		RowComparison: &goemit.RowComparisonBinding{
			Kind:           "every-at-most",
			ValueAttribute: "sales.order_line.quantity",
			LimitAttribute: "sales.order_line.unit_price",
			LimitName:      "limit",
			PartialWrite:   "refutes on some rows",
		},
	}
}

func TestEmitRowComparison(t *testing.T) {
	rule := rowComparisonInput()
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	const file = "every_line_at_most_row_comparison.go"
	if len(out.Trace) != 1 || out.Trace[0].File != file || out.Trace[0].Parameter != "read" {
		t.Fatalf("unexpected trace: %+v", out.Trace)
	}
	lines, err := out.TraceLines(goemit.Writer)
	if err != nil || len(lines) != 2 ||
		lines[0].Role != "decision" || lines[0].Symbol != out.Trace[0].Decision ||
		lines[1].Role != "check" || lines[1].Symbol != out.Trace[0].Check {
		t.Fatalf("unexpected trace lines: %+v (%v)", lines, err)
	}
	if out.File("number_rows_read.go") == nil {
		t.Fatal("row comparison did not emit the number reading type")
	}
	files := goemittest.Files(out)
	files["row_comparison_states_test.go"] = fmt.Appendf(nil, `package generated
import (
	"math/big"
	"testing"
)
const (
	valueAttr = %[1]q
	limitAttr = %[2]q
)
func num(text string) *big.Rat {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic("bad decimal " + text)
	}
	return value
}
func readNumber(encoded string) NumberReading {
	switch encoded {
	case "?":
		return NumberReading{State: "not-fetched"}
	case "NULL":
		return NumberReading{State: "null"}
	}
	return NumberReading{State: "present", Value: num(encoded)}
}
func TestRowComparisonStates(t *testing.T) {
	for _, c := range []struct {
		name     string
		values   []string
		limits   []string
		coverage string
		policy   string
		want     Result
		reason   string
		about    string
	}{
		{"all rows hold", []string{"5", "4"}, []string{"5", "6"}, "complete", "refutes on some rows", Satisfied, "", ""},
		{"a counterexample refutes a part", []string{"6"}, []string{"5"}, "partial", "refutes on some rows", NotSatisfied, "", ""},
		{"a counterexample and an unread row", []string{"6", "?"}, []string{"5", "5"}, "complete", "refutes on some rows", NotSatisfied, "", ""},
		{"an unread value", []string{"5", "?"}, []string{"6", "6"}, "complete", "refutes on some rows", Undecided, "value-not-fetched", valueAttr},
		{"an unread limit", []string{"5", "5"}, []string{"6", "?"}, "complete", "refutes on some rows", Undecided, "value-not-fetched", limitAttr},
		{"a value with no number", []string{"NULL"}, []string{"6"}, "complete", "refutes on some rows", Undecided, "value-null", valueAttr},
		{"a limit with no number", []string{"5"}, []string{"NULL"}, "complete", "refutes on some rows", Undecided, "value-null", limitAttr},
		{"no rows", nil, nil, "complete", "refutes on some rows", Satisfied, "", ""},
		{"a part without a counterexample", []string{"5"}, []string{"6"}, "partial", "refutes on some rows", Undecided, "relation-partially-read", valueAttr},
		{"a part without a policy", []string{"6"}, []string{"5"}, "partial", "", Undecided, "relation-partially-read", valueAttr},
		{"a full read without a policy", []string{"5"}, []string{"6"}, "complete", "", Satisfied, "", ""},
	} {
		values := make([]NumberReading, 0, len(c.values))
		for _, encoded := range c.values {
			values = append(values, readNumber(encoded))
		}
		limits := make([]NumberReading, 0, len(c.limits))
		for _, encoded := range c.limits {
			limits = append(limits, readNumber(encoded))
		}
		got, reason, about, err := %[3]s(values, limits, c.coverage, c.policy)
		if err != nil {
			t.Fatalf("%%s: %%v", c.name, err)
		}
		if got != c.want || reason != c.reason || about != c.about {
			t.Fatalf("%%s: got (%%q, %%q, %%q), want (%%q, %%q, %%q)", c.name, got, reason, about, c.want, c.reason, c.about)
		}
	}
}
`, "sales.order_line.quantity", "sales.order_line.unit_price", out.Trace[0].Check)
	goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
}

func TestEmitRefusesInvalidRowComparison(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*goemit.Rule)
	}{
		{"wrong kind", func(r *goemit.Rule) { r.Validation.Kind = semantic.ValidationPositive }},
		{"missing binding", func(r *goemit.Rule) { r.RowComparison = nil }},
		{"unknown operator", func(r *goemit.Rule) { r.RowComparison.Kind = "every-within" }},
		{"missing relation", func(r *goemit.Rule) { r.Validation.Relation = "" }},
		{"value mismatch", func(r *goemit.Rule) { r.RowComparison.ValueAttribute = "sales.order_line.unit_price" }},
		{"both limit forms", func(r *goemit.Rule) { r.RowComparison.LimitConstant = "10" }},
		{"unknown mapping", func(r *goemit.Rule) { r.RowComparison.ValueAbsentAs = "open" }},
		{"unknown policy", func(r *goemit.Rule) { r.RowComparison.PartialWrite = "settles on some rows" }},
		{"control character", func(r *goemit.Rule) { r.Validation.Attribute += "\n" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := rowComparisonInput()
			tc.edit(&rule)
			out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
			if len(out.Diagnostics) != 1 || len(out.Files) != 0 || len(out.Trace) != 0 {
				t.Fatalf("expected one diagnostic and no output, got %+v", out)
			}
		})
	}
}

func TestEmitAtLeastRowComparison(t *testing.T) {
	rule := rowComparisonInput()
	rule.Validation.ID = "sales.order.lines.every_line_at_least"
	rule.RowComparison.Kind = "every-at-least"
	rule.RowComparison.PartialWrite = "confirms on some rows"
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	source := out.File("every_line_at_least_row_comparison.go")
	if source == nil {
		t.Fatal("at-least row comparison emitted no file")
	}
	if !bytes.Contains(source, []byte("value.Value.Cmp(limit.Value) < 0")) {
		t.Fatalf("at-least did not compare below the floor:\n%s", source)
	}
}

func TestEmitExistentialRowComparison(t *testing.T) {
	rule := rowComparisonInput()
	rule.Validation.ID = "sales.order.lines.some_line_above"
	rule.Validation.Operator = "sales.some_above"
	rule.RowComparison.Kind = "some-above"
	rule.RowComparison.PartialWrite = "confirms on some rows"
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	source := out.File("some_line_above_row_comparison.go")
	if source == nil {
		t.Fatal("existential row comparison emitted no file")
	}
	if !bytes.Contains(source, []byte("value.Value.Cmp(limit.Value) > 0")) {
		t.Fatalf("some-above did not compare above the limit:\n%s", source)
	}
	if !bytes.Contains(source, []byte("every := false")) {
		t.Fatalf("some-above was written as an every row rule:\n%s", source)
	}
	files := goemittest.Files(out)
	files["existential_states_test.go"] = fmt.Appendf(nil, `package generated
import (
	"math/big"
	"testing"
)
func numValue(text string) *big.Rat {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic("bad decimal " + text)
	}
	return value
}
func number(encoded string) NumberReading {
	switch encoded {
	case "?":
		return NumberReading{State: "not-fetched"}
	case "NULL":
		return NumberReading{State: "null"}
	}
	return NumberReading{State: "present", Value: numValue(encoded)}
}
func TestExistentialStates(t *testing.T) {
	for _, c := range []struct {
		name     string
		values   []string
		limits   []string
		coverage string
		policy   string
		want     Result
		reason   string
		about    string
	}{
		{"a witness", []string{"6", "2"}, []string{"5", "5"}, "complete", "confirms on some rows", Satisfied, "", ""},
		{"a witness in a part", []string{"6"}, []string{"5"}, "partial", "confirms on some rows", Satisfied, "", ""},
		{"a witness beside an unread row", []string{"6", "?"}, []string{"5", "5"}, "complete", "confirms on some rows", Satisfied, "", ""},
		{"no witness, everyone read", []string{"2", "3"}, []string{"5", "5"}, "complete", "confirms on some rows", NotSatisfied, "", ""},
		{"no rows", nil, nil, "complete", "confirms on some rows", NotSatisfied, "", ""},
		{"an unread limit", []string{"2", "2"}, []string{"5", "?"}, "complete", "confirms on some rows", Undecided, "value-not-fetched", "sales.order_line.unit_price"},
		{"a part without a witness", []string{"2"}, []string{"5"}, "partial", "confirms on some rows", Undecided, "relation-partially-read", %[1]q},
		{"a part without a policy", []string{"6"}, []string{"5"}, "partial", "", Undecided, "relation-partially-read", %[1]q},
	} {
		values := make([]NumberReading, 0, len(c.values))
		for _, encoded := range c.values {
			values = append(values, number(encoded))
		}
		limits := make([]NumberReading, 0, len(c.limits))
		for _, encoded := range c.limits {
			limits = append(limits, number(encoded))
		}
		got, reason, about, err := %[2]s(values, limits, c.coverage, c.policy)
		if err != nil {
			t.Fatalf("%%s: %%v", c.name, err)
		}
		if got != c.want || reason != c.reason || about != c.about {
			t.Fatalf("%%s: got (%%q, %%q, %%q), want (%%q, %%q, %%q)", c.name, got, reason, about, c.want, c.reason, c.about)
		}
	}
}
`, "sales.order_line.quantity", out.Trace[0].Check)
	goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
}

func TestEmitRefusesAnAbsentMappingForAnExistential(t *testing.T) {
	rule := rowComparisonInput()
	rule.Validation.Operator = "sales.some_above"
	rule.RowComparison.Kind = "some-above"
	rule.RowComparison.ValueAbsentAs = "zero"
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if len(out.Diagnostics) != 1 || len(out.Files) != 0 {
		t.Fatalf("expected one refusal, got %+v", out)
	}
}

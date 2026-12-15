package goemit_test

import (
	"fmt"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/core"
	"tei/internal/semantic"
)

func anyRowInput(kind, operator string) goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        core.CanonicalID("sales.order.lines." + kind),
			Kind:      semantic.ValidationOperator,
			Attribute: "sales.order_line.quantity",
			Relation:  "sales.order.lines",
			Operator:  core.CanonicalID(operator),
			Inputs:    []semantic.ValidationInputAssignment{{Name: "other", Value: "10"}},
		},
		RowComparison: &goemit.RowComparisonBinding{
			Kind:           kind,
			ValueAttribute: "sales.order_line.quantity",
			LimitName:      "other",
			ValueKind:      "number",
			OtherKind:      "number",
			LimitConstant:  "10",
		},
	}
}

func anyPolicy(kind string) string {
	switch kind {
	case "any-every-same-as", "any-every-different-from":
		return "refutes on some rows"
	}
	return "confirms on some rows"
}

// An any comparison reads the type each value was read as. Two values of
// different kinds are never the same, even when they spell the same characters.
func TestEmitAnyRowOperators(t *testing.T) {
	for _, tc := range []struct {
		kind, operator, meaning           string
		decisive, hold                    string
		decisiveWant, holdWant, emptyWant string
	}{
		{"any-every-same-as", "sales.any_every_same_as", "every row's value is the same as its other value",
			"11", "10", "NotSatisfied", "Satisfied", "Satisfied"},
		{"any-every-different-from", "sales.any_every_different_from", "every row's value differs from its other value",
			"10", "11", "NotSatisfied", "Satisfied", "Satisfied"},
		{"any-some-same-as", "sales.any_some_same_as", "some row's value is the same as its other value",
			"10", "11", "Satisfied", "NotSatisfied", "NotSatisfied"},
		{"any-some-different-from", "sales.any_some_different_from", "some row's value differs from its other value",
			"11", "10", "Satisfied", "NotSatisfied", "NotSatisfied"},
	} {
		rule := anyRowInput(tc.kind, tc.operator)
		rule.RowComparison.PartialWrite = anyPolicy(tc.kind)
		out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
		if err := out.Err(); err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if out.File("any_read.go") == nil {
			t.Fatalf("%s: the any comparison did not emit the any reading", tc.kind)
		}
		files := goemittest.Files(out)
		files["any_states_test.go"] = fmt.Appendf(nil, `package generated
import "testing"
const (
	valueAttr = %[1]q
	otherAttr = %[1]q
)
func anyReading(kind, canonical string) AnyReading {
	return AnyReading{State: "present", Kind: kind, Canonical: canonical}
}
func column(encoded []string) []AnyReading {
	out := make([]AnyReading, 0, len(encoded))
	for _, one := range encoded {
		switch one {
		case "?":
			out = append(out, AnyReading{State: "not-fetched"})
			continue
		case "NULL":
			out = append(out, AnyReading{State: "null"})
			continue
		}
		out = append(out, anyReading("number", one))
	}
	return out
}
func TestAnyStates(t *testing.T) {
	for _, c := range []struct {
		name     string
		values   []string
		others   []string
		coverage string
		policy   string
		want     Result
		reason   string
		about    string
	}{
		{"no rows", nil, nil, "complete", %[2]q, %[3]s, "", ""},
		{"all rows hold the other state", %[4]s, %[5]s, "complete", %[2]q, %[6]s, "", ""},
		{"one decisive row", %[7]s, %[8]s, "complete", %[2]q, %[9]s, "", ""},
		{"a decisive row beside an unread row", %[10]s, %[11]s, "complete", %[2]q, %[9]s, "", ""},
		{"an unread value", []string{"?"}, %[5]s, "complete", %[2]q, Undecided, "value-not-fetched", valueAttr},
		{"an unread other", %[4]s, []string{"?"}, "complete", %[2]q, Undecided, "value-not-fetched", otherAttr},
		{"a null value", []string{"NULL"}, %[5]s, "complete", %[2]q, Undecided, "value-null", valueAttr},
		{"a part with the other state only", %[4]s, %[5]s, "partial", %[2]q, Undecided, "relation-partially-read", valueAttr},
		{"a part with a decisive row", %[7]s, %[8]s, "partial", %[2]q, %[9]s, "", ""},
		{"a part with a decisive row and no policy", %[7]s, %[8]s, "partial", "", Undecided, "relation-partially-read", valueAttr},
		{"a full read without a policy", %[4]s, %[5]s, "complete", "", %[6]s, "", ""},
		{"a full read without a policy and a decisive row", %[7]s, %[8]s, "complete", "", %[9]s, "", ""},
	} {
		got, reason, about, err := %[12]s(column(c.values), column(c.others), c.coverage, c.policy)
		if err != nil {
			t.Fatalf("%%s: %%v", c.name, err)
		}
		if got != c.want || reason != c.reason || about != c.about {
			t.Fatalf("%%s: got (%%q, %%q, %%q), want (%%q, %%q, %%q)", c.name, got, reason, about, c.want, c.reason, c.about)
		}
	}
}
`,
			"sales.order_line.quantity", anyPolicy(tc.kind), tc.emptyWant,
			fmt.Sprintf("[]string{%q}", tc.hold), fmt.Sprintf("[]string{%q}", "10"), tc.holdWant,
			fmt.Sprintf("[]string{%q}", tc.decisive), fmt.Sprintf("[]string{%q}", "10"), tc.decisiveWant,
			fmt.Sprintf("[]string{%q, %q}", tc.decisive, "?"), fmt.Sprintf("[]string{%q, %q}", "10", "?"),
			out.Trace[0].Check)
		goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
	}
}

// An any comparison reads no absent mapping: the evaluator states none.
func TestEmitAnyReadsNoAbsentMapping(t *testing.T) {
	rule := anyRowInput("any-every-same-as", "sales.any_every_same_as")
	rule.RowComparison.ValueAbsentAs = "zero"
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if out.Err() == nil {
		t.Fatal("an any comparison accepted an absent mapping")
	}
}

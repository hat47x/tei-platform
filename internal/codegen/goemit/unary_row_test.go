package goemit_test

import (
	"fmt"
	"testing"

	"tei/internal/core"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/semantic"
)

func unaryRowInput(kind, operator, policy string) goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        core.CanonicalID("sales.order.lines." + kind),
			Kind:      semantic.ValidationOperator,
			Attribute: "sales.order_line.quantity",
			Relation:  "sales.order.lines",
			Operator:  core.CanonicalID(operator),
		},
		RowComparison: &goemit.RowComparisonBinding{
			Kind:           kind,
			ValueAttribute: "sales.order_line.quantity",
			PartialWrite:   policy,
		},
	}
}

// The unary row operators read one column of each row. Their answers follow the
// evaluator: a decisive row settles the rule before anything unread is reported,
// the identity of the fold decides an empty relation, and a partly read relation
// is undecided unless the operator states how it settles.
func TestEmitUnaryRowOperators(t *testing.T) {
	for _, tc := range []struct {
		kind, operator, policy, meaning, decisive, emptyWant, decisiveWant string
		reason                                                             string
	}{
		{"every-non-negative", "sales.every_non_negative", "refutes on some rows",
			"every row's value is not negative", "-1", "Satisfied", "NotSatisfied", "value-not-fetched"},
		{"every-non-zero", "sales.every_non_zero", "refutes on some rows",
			"every row's value is not zero", "0", "Satisfied", "NotSatisfied", "value-not-fetched"},
		{"some-zero", "sales.some_zero", "confirms on some rows",
			"some row's value is zero", "0", "NotSatisfied", "Satisfied", "value-not-fetched"},
		{"some-negative", "sales.some_negative", "confirms on some rows",
			"some row's value is negative", "-1", "NotSatisfied", "Satisfied", "value-not-fetched"},
	} {
		rule := unaryRowInput(tc.kind, tc.operator, tc.policy)
		out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
		if err := out.Err(); err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		const file = "every-non-negative_row_comparison.go"
		if len(out.Trace) != 1 || out.Trace[0].Parameter != "read" {
			t.Fatalf("%s: unexpected trace %+v", tc.kind, out.Trace)
		}
		if out.File("number_rows_read.go") == nil {
			t.Fatalf("%s: the unary operator did not emit the number reading type", tc.kind)
		}
		_ = file
		files := goemittest.Files(out)
		files["unary_states_test.go"] = fmt.Appendf(nil, `package generated
import (
	"math/big"
	"testing"
)
const valueAttr = %[1]q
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
func TestUnaryStates(t *testing.T) {
	for _, c := range []struct {
		name     string
		values   []string
		coverage string
		policy   string
		want     Result
		reason   string
		about    string
	}{
		{"no rows", nil, "complete", %[2]q, %[3]s, "", ""},
		{"all rows hold", []string{"2", "3"}, "complete", %[2]q, %[4]s, "", ""},
		{"a decisive row", []string{"2", %[5]q}, "complete", %[2]q, %[6]s, "", ""},
		{"a decisive row beside an unread row", []string{%[5]q, "?"}, "complete", %[2]q, %[6]s, "", ""},
		{"an unread row", []string{"2", "?"}, "complete", %[2]q, Undecided, %[7]q, valueAttr},
		{"a null row", []string{"2", "NULL"}, "complete", %[2]q, Undecided, "value-null", valueAttr},
		{"a part with a decisive row", []string{%[5]q}, "partial", %[2]q, %[6]s, "", ""},
		{"a part without a decisive row", []string{"2"}, "partial", %[2]q, Undecided, "relation-partially-read", valueAttr},
		{"a part without a policy", []string{%[5]q}, "partial", "", Undecided, "relation-partially-read", valueAttr},
		{"a full read without a policy", []string{"2"}, "complete", "", %[4]s, "", ""},
		{"a full read without a policy and a decisive row", []string{%[5]q}, "complete", "", %[6]s, "", ""},
	} {
		values := make([]NumberReading, 0, len(c.values))
		for _, encoded := range c.values {
			values = append(values, readNumber(encoded))
		}
		got, reason, about, err := %[8]s(values, nil, c.coverage, c.policy)
		if err != nil {
			t.Fatalf("%%s: %%v", c.name, err)
		}
		if got != c.want || reason != c.reason || about != c.about {
			t.Fatalf("%%s: got (%%q, %%q, %%q), want (%%q, %%q, %%q)", c.name, got, reason, about, c.want, c.reason, c.about)
		}
	}
}
`,
			"sales.order_line.quantity", tc.policy, tc.emptyWant, tc.emptyWant,
			tc.decisive, tc.decisiveWant, tc.reason, out.Trace[0].Check)
		goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
	}
}

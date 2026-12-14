package goemit_test

import (
	"fmt"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/core"
	"tei/internal/semantic"
)

func rangeRowInput(kind, operator string) goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        core.CanonicalID("sales.order.lines." + kind),
			Kind:      semantic.ValidationOperator,
			Attribute: "sales.order_line.quantity",
			Relation:  "sales.order.lines",
			Operator:  core.CanonicalID(operator),
			Inputs: []semantic.ValidationInputAssignment{
				{Name: "low", Value: "sales.order_line.unit_price"},
				{Name: "high", Value: "10"},
			},
		},
		RowComparison: &goemit.RowComparisonBinding{
			Kind:           kind,
			ValueAttribute: "sales.order_line.quantity",
			LowAttribute:   "sales.order_line.unit_price",
			HighConstant:   "10",
		},
	}
}
func rangeEmptyWant(kind string) string {
	if kind == "every-within" {
		return "Satisfied"
	}
	return "NotSatisfied"
}

func rangeHoldWant(kind string) string {
	return rangeEmptyWant(kind)
}

func rangePolicy(kind string) string {
	if kind == "every-within" {
		return "refutes on some rows"
	}
	return "confirms on some rows"
}

// A range comparison reads the value and its low and high bounds. A row outside
// the range settles the rule; a row that cannot be compared keeps its own
// reason; a low above its high is a wrong specification and is reported.
func TestEmitRangeRowComparisons(t *testing.T) {
	for _, tc := range []struct {
		kind, operator, meaning string
		decisiveWant, holdWant  string
	}{
		{"every-within", "sales.every_within", "every row's value is within its low and high", "NotSatisfied", "Satisfied"},
		{"some-outside", "sales.some_outside", "some row's value is outside its low and high", "Satisfied", "NotSatisfied"},
	} {
		rule := rangeRowInput(tc.kind, tc.operator)
		rule.RowComparison.PartialWrite = rangePolicy(tc.kind)
		out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
		if err := out.Err(); err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if out.File("number_rows_read.go") == nil {
			t.Fatalf("%s: the range comparison did not emit the number reading", tc.kind)
		}
		files := goemittest.Files(out)
		files["range_states_test.go"] = fmt.Appendf(nil, `package generated
import (
	"math/big"
	"testing"
)
const (
	valueAttr = %[1]q
	lowAttr   = %[2]q
)
func num(text string) *big.Rat {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic("bad decimal " + text)
	}
	return value
}
func reading(encoded string) NumberReading {
	switch encoded {
	case "?":
		return NumberReading{State: "not-fetched"}
	case "NULL":
		return NumberReading{State: "null"}
	}
	return NumberReading{State: "present", Value: num(encoded)}
}
func column(encoded []string) []NumberReading {
	out := make([]NumberReading, 0, len(encoded))
	for _, one := range encoded {
		out = append(out, reading(one))
	}
	return out
}
func TestRangeStates(t *testing.T) {
	for _, c := range []struct {
		name     string
		values   []string
		lows     []string
		highs    []string
		coverage string
		policy   string
		want     Result
		reason   string
		about    string
		wantErr  bool
	}{
		{"no rows", nil, nil, nil, "complete", %[3]q, %[4]s, "", "", false},
		{"all within", []string{"5"}, []string{"2"}, []string{"10"}, "complete", %[3]q, %[5]s, "", "", false},
		{"below the low", []string{"1"}, []string{"2"}, []string{"10"}, "complete", %[3]q, %[6]s, "", "", false},
		{"above the high", []string{"20"}, []string{"2"}, []string{"10"}, "complete", %[3]q, %[6]s, "", "", false},
		{"outside beside an unread row", []string{"20", "?"}, []string{"2", "2"}, []string{"10", "10"}, "complete", %[3]q, %[6]s, "", "", false},
		{"an unread value", []string{"?"}, []string{"2"}, []string{"10"}, "complete", %[3]q, Undecided, "value-not-fetched", valueAttr, false},
		{"an unread low", []string{"5"}, []string{"?"}, []string{"10"}, "complete", %[3]q, Undecided, "value-not-fetched", lowAttr, false},
		{"an unread high", []string{"5"}, []string{"2"}, []string{"?"}, "complete", %[3]q, Undecided, "value-not-fetched", valueAttr, false},
		{"a null value", []string{"NULL"}, []string{"2"}, []string{"10"}, "complete", %[3]q, Undecided, "value-null", valueAttr, false},
		{"a null low", []string{"5"}, []string{"NULL"}, []string{"10"}, "complete", %[3]q, Undecided, "value-null", lowAttr, false},
		{"a part without a decisive row", []string{"5"}, []string{"2"}, []string{"10"}, "partial", %[3]q, Undecided, "relation-partially-read", valueAttr, false},
		{"a part with a decisive row", []string{"20"}, []string{"2"}, []string{"10"}, "partial", %[3]q, %[6]s, "", "", false},
		{"a part with a decisive row and no policy", []string{"20"}, []string{"2"}, []string{"10"}, "partial", "", Undecided, "relation-partially-read", valueAttr, false},
		{"a full read without a policy", []string{"5"}, []string{"2"}, []string{"10"}, "complete", "", %[5]s, "", "", false},
		{"a low above its high", []string{"5"}, []string{"20"}, []string{"10"}, "complete", %[3]q, "", "", "", true},
	} {
		got, reason, about, err := %[7]s(column(c.values), column(c.lows), column(c.highs), c.coverage, c.policy)
		if c.wantErr {
			if err == nil {
				t.Fatalf("%%s: a low above its high was accepted", c.name)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%%s: %%v", c.name, err)
		}
		if got != c.want || reason != c.reason || about != c.about {
			t.Fatalf("%%s: got (%%q, %%q, %%q), want (%%q, %%q, %%q)", c.name, got, reason, about, c.want, c.reason, c.about)
		}
	}
}
`,
			"sales.order_line.quantity", "sales.order_line.unit_price", rangePolicy(tc.kind),
			rangeEmptyWant(tc.kind), rangeHoldWant(tc.kind), tc.decisiveWant, out.Trace[0].Check)
		_ = tc.meaning
		_ = tc.holdWant
		goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
	}
}

// A range comparison reads no absent mapping: the evaluator states none.
func TestEmitRangeReadsNoAbsentMapping(t *testing.T) {
	rule := rangeRowInput("every-within", "sales.every_within")
	rule.RowComparison.ValueAbsentAs = "zero"
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if out.Err() == nil {
		t.Fatal("a range comparison accepted an absent mapping")
	}
}

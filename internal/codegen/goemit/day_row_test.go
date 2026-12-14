package goemit_test

import (
	"fmt"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/core"
	"tei/internal/semantic"
)

func dayRowInput(kind, operator, boundName, boundValue string) goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        core.CanonicalID("sales.order.lines." + kind),
			Kind:      semantic.ValidationOperator,
			Attribute: "sales.order_line.shipped_on",
			Relation:  "sales.order.lines",
			Operator:  core.CanonicalID(operator),
			Inputs: []semantic.ValidationInputAssignment{
				{Name: boundName, Value: boundValue},
			},
		},
		RowComparison: &goemit.RowComparisonBinding{
			Kind:           kind,
			ValueAttribute: "sales.order_line.shipped_on",
			LimitName:      boundName,
			LimitAttribute: "sales.order_line.period_end",
			PartialWrite:   dayPolicy(kind),
		},
	}
}

func dayPolicy(kind string) string {
	switch kind {
	case "every-not-before", "every-not-after":
		return "refutes on some rows"
	}
	return "confirms on some rows"
}

// The day comparisons are decided by the evaluator's fold: a counterexample or
// witness seen settles the rule before an unread row is reported, an empty
// relation answers the identity of the fold, and a partly read relation is
// undecided unless the operator states how it settles. A day is compared as the
// normalised day, never as a number.
func TestEmitDayRowComparisons(t *testing.T) {
	for _, tc := range []struct {
		kind, operator, boundName, meaning string
		decisive                           string
		decisiveWant, emptyWant            string
		holdValue, holdBound               string
	}{
		{"every-not-before", "sales.every_not_before", "deadline",
			"every row's day is not before its deadline", "2026-03-31", "NotSatisfied", "Satisfied",
			"2026-04-02", "2026-04-01"},
		{"every-not-after", "sales.every_not_after", "cutoff",
			"every row's day is not after its cut-off", "2026-04-02", "NotSatisfied", "Satisfied",
			"2026-03-31", "2026-04-01"},
		{"some-before", "sales.some_before", "deadline",
			"some row's day is before its deadline", "2026-03-31", "Satisfied", "NotSatisfied",
			"2026-04-02", "2026-04-01"},
		{"some-after", "sales.some_after", "cutoff",
			"some row's day is after its cut-off", "2026-04-02", "Satisfied", "NotSatisfied",
			"2026-03-31", "2026-04-01"},
	} {
		rule := dayRowInput(tc.kind, tc.operator, tc.boundName, "sales.order_line.period_end")
		out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
		if err := out.Err(); err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if len(out.Trace) != 1 || out.Trace[0].Parameter != "read" {
			t.Fatalf("%s: unexpected trace %+v", tc.kind, out.Trace)
		}
		if out.File("relation_date_read.go") == nil {
			t.Fatalf("%s: the day comparison did not emit the day reading", tc.kind)
		}
		files := goemittest.Files(out)
		files["day_states_test.go"] = fmt.Appendf(nil, `package generated
import "testing"
const (
	valueAttr = %[1]q
	boundAttr = %[2]q
)
func dayReading(encoded string) RelationDateReading {
	switch encoded {
	case "?":
		return RelationDateReading{State: "not-fetched"}
	case "NULL":
		return RelationDateReading{State: "null"}
	}
	return RelationDateReading{State: "present", Day: encoded}
}
func TestDayStates(t *testing.T) {
	for _, c := range []struct {
		name     string
		values   []string
		bounds   []string
		coverage string
		policy   string
		want     Result
		reason   string
		about    string
	}{
		{"no rows", nil, nil, "complete", %[3]q, %[4]s, "", ""},
		{"all rows hold", []string{%[5]q}, []string{%[6]q}, "complete", %[3]q, %[4]s, "", ""},
		{"a decisive row", []string{%[7]q}, []string{%[8]q}, "complete", %[3]q, %[9]s, "", ""},
		{"a decisive row beside an unread row", []string{%[7]q, "?"}, []string{%[8]q, "?"}, "complete", %[3]q, %[9]s, "", ""},
		{"an unread value", []string{"?"}, []string{%[6]q}, "complete", %[3]q, Undecided, "value-not-fetched", valueAttr},
		{"an unread bound", []string{%[5]q}, []string{"?"}, "complete", %[3]q, Undecided, "value-not-fetched", boundAttr},
		{"a null value", []string{"NULL"}, []string{%[6]q}, "complete", %[3]q, Undecided, "value-null", valueAttr},
		{"a null bound", []string{%[5]q}, []string{"NULL"}, "complete", %[3]q, Undecided, "value-null", boundAttr},
		{"a part with a decisive row", []string{%[7]q}, []string{%[8]q}, "partial", %[3]q, %[9]s, "", ""},
		{"a part without a decisive row", []string{%[5]q}, []string{%[6]q}, "partial", %[3]q, Undecided, "relation-partially-read", valueAttr},
		{"a part without a policy", []string{%[7]q}, []string{%[8]q}, "partial", "", Undecided, "relation-partially-read", valueAttr},
		{"a full read without a policy and no decisive row", []string{%[5]q}, []string{%[6]q}, "complete", "", %[4]s, "", ""},
		{"a full read without a policy and a decisive row", []string{%[7]q}, []string{%[8]q}, "complete", "", %[9]s, "", ""},
	} {
		values := make([]RelationDateReading, 0, len(c.values))
		for _, encoded := range c.values {
			values = append(values, dayReading(encoded))
		}
		bounds := make([]RelationDateReading, 0, len(c.bounds))
		for _, encoded := range c.bounds {
			bounds = append(bounds, dayReading(encoded))
		}
		// A row the reader states as present without a day is a contract
		// violation the evaluator reports, not a row that was never read.
		broken := append(values, RelationDateReading{State: "present"})
		if _, _, _, err := %[10]s(broken, bounds, "complete", c.policy); err == nil {
			t.Fatalf("%%s: a present row without a day was accepted", c.name)
		}
		got, reason, about, err := %[10]s(values, bounds, c.coverage, c.policy)
		if err != nil {
			t.Fatalf("%%s: %%v", c.name, err)
		}
		if got != c.want || reason != c.reason || about != c.about {
			t.Fatalf("%%s: got (%%q, %%q, %%q), want (%%q, %%q, %%q)", c.name, got, reason, about, c.want, c.reason, c.about)
		}
	}
}
`,
			"sales.order_line.shipped_on", "sales.order_line.period_end", dayPolicy(tc.kind),
			tc.emptyWant, tc.holdValue, tc.holdBound, tc.decisive, tc.holdBound,
			tc.decisiveWant, out.Trace[0].Check)
		goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
	}
}

// The day comparisons read `open` for an absent day, and the existential ones
// read no absent mapping: a witness cannot be a day the author never wrote.
func TestEmitDayRowAbsentMapping(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		mapping string
		refused bool
	}{
		{"every-not-before", "open", false},
		{"every-not-after", "open", false},
		{"some-before", "open", true},
		{"some-after", "open", true},
		{"every-not-before", "zero", true},
	} {
		rule := dayRowInput(tc.kind, "sales."+tc.kind, "deadline", "sales.order_line.period_end")
		rule.RowComparison.ValueAbsentAs = tc.mapping
		out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
		err := out.Err()
		if tc.refused && err == nil {
			t.Fatalf("%s accepted the absent mapping %q it does not read", tc.kind, tc.mapping)
		}
		if !tc.refused && err != nil {
			t.Fatalf("%s refused the absent mapping %q it reads: %v", tc.kind, tc.mapping, err)
		}
	}
}

// A day written in the rule is a calendar day, and a value that is not one is
// refused rather than read as another day.
func TestEmitRefusesANonDayConstant(t *testing.T) {
	rule := dayRowInput("every-not-before", "sales.every_not_before", "deadline", "2026-02-30")
	rule.RowComparison.LimitAttribute = ""
	rule.RowComparison.LimitConstant = "2026-02-30"
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if out.Err() == nil {
		t.Fatal("2026-02-30 is not a calendar day and must be refused")
	}
}

package goemit_test

import (
	"fmt"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/core"
	"tei/internal/semantic"
)

func truthRowInput(kind, operator string) goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        core.CanonicalID("sales.order.lines." + kind),
			Kind:      semantic.ValidationOperator,
			Attribute: "sales.order_line.settled",
			Relation:  "sales.order.lines",
			Operator:  core.CanonicalID(operator),
		},
		RowComparison: &goemit.RowComparisonBinding{
			Kind:           kind,
			ValueAttribute: "sales.order_line.settled",
		},
	}
}

func truthPolicy(kind string) string {
	switch kind {
	case "every-is-true", "every-is-false":
		return "refutes on some rows"
	}
	return "confirms on some rows"
}

// A truth row operator reads truths. A row read as a truth is decided; a row
// that holds none or was not read keeps its own reason. The evaluator's fold
// decides the empty relation and how the partial-read statement settles.
func TestEmitTruthRowOperators(t *testing.T) {
	for _, tc := range []struct {
		kind, operator, meaning           string
		decisive, hold                    bool
		decisiveWant, holdWant, emptyWant string
	}{
		{"every-is-true", "sales.every_is_true", "every row's truth is true", false, true,
			"NotSatisfied", "Satisfied", "Satisfied"},
		{"every-is-false", "sales.every_is_false", "every row's truth is false", true, false,
			"NotSatisfied", "Satisfied", "Satisfied"},
		{"some-is-true", "sales.some_is_true", "some row's truth is true", true, false,
			"Satisfied", "NotSatisfied", "NotSatisfied"},
		{"some-is-false", "sales.some_is_false", "some row's truth is false", false, true,
			"Satisfied", "NotSatisfied", "NotSatisfied"},
	} {
		rule := truthRowInput(tc.kind, tc.operator)
		if tc.kind == "every-is-true" {
			rule.RowComparison.ValueAbsentAs = "false"
		}
		rule.RowComparison.PartialWrite = truthPolicy(tc.kind)
		out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
		if err := out.Err(); err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if out.File("truth_read.go") == nil {
			t.Fatalf("%s: the truth row operator did not emit the truth reading", tc.kind)
		}
		for _, file := range out.Files {
			if file.Path == out.Trace[0].File {
				t.Logf("%s", string(file.Content))
			}
		}
		files := goemittest.Files(out)
		files["truth_states_test.go"] = fmt.Appendf(nil, `package generated
import "testing"
const (
	valueAttr = %[1]q
	kind      = %[9]q
)
func truthReading(encoded string) TruthReading {
	switch encoded {
	case "?":
		return TruthReading{State: "not-fetched"}
	case "NULL":
		return TruthReading{State: "null"}
	case "true":
		return TruthReading{State: "present", Truth: true}
	}
	return TruthReading{State: "present"}
}
func column(encoded []string) []TruthReading {
	out := make([]TruthReading, 0, len(encoded))
	for _, one := range encoded {
		out = append(out, truthReading(one))
	}
	return out
}
func TestTruthStates(t *testing.T) {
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
		{"all rows hold", []string{%[4]q}, "complete", %[2]q, %[5]s, "", ""},
		{"a decisive row", []string{%[6]q}, "complete", %[2]q, %[7]s, "", ""},
		{"a decisive row beside an unread row", []string{%[6]q, "?"}, "complete", %[2]q, %[7]s, "", ""},
		{"an unread row", []string{%[4]q, "?"}, "complete", %[2]q, Undecided, "value-not-fetched", valueAttr},
		{"a null row", []string{"NULL"}, "complete", %[2]q, Undecided, "value-null", valueAttr},
		{"a part with the other state only", []string{%[4]q}, "partial", %[2]q, Undecided, "relation-partially-read", valueAttr},
		{"a part with a decisive row", []string{%[6]q}, "partial", %[2]q, %[7]s, "", ""},
		{"a part with a decisive row and no policy", []string{%[6]q}, "partial", "", Undecided, "relation-partially-read", valueAttr},
		{"a full read without a policy", []string{%[4]q}, "complete", "", %[5]s, "", ""},
		{"a full read without a policy and a decisive row", []string{%[6]q}, "complete", "", %[7]s, "", ""},
	} {
		got, reason, about, err := %[8]s(column(c.values), c.coverage, c.policy)
		if err != nil {
			t.Fatalf("%%s: %%v", c.name, err)
		}
		if got != c.want || reason != c.reason || about != c.about {
			t.Fatalf("kind=%%s %%s: got (%%q, %%q, %%q), want (%%q, %%q, %%q)", kind, c.name, got, reason, about, c.want, c.reason, c.about)
		}
	}
}
`,
			"sales.order_line.settled", truthPolicy(tc.kind), tc.emptyWant,
			fmt.Sprintf("%t", tc.hold), tc.holdWant,
			fmt.Sprintf("%t", tc.decisive), tc.decisiveWant, out.Trace[0].Check, tc.kind)
		goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
	}
}

// Only every-is-true reads `absent as false`; other truth operators read no
// mapping, and no truth operator reads a mapping the evaluator does not state.
func TestEmitTruthRowAbsentMapping(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		mapping string
		refused bool
	}{
		{"every-is-true", "false", false},
		{"every-is-false", "false", true},
		{"some-is-true", "false", true},
		{"some-is-false", "false", true},
		{"every-is-true", "zero", true},
	} {
		rule := truthRowInput(tc.kind, "sales."+tc.kind)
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

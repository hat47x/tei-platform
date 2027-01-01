package goemit_test

import (
	"fmt"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/core"
	"tei/internal/semantic"
)

func presenceRowInput(kind, operator string) goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        core.CanonicalID("sales.order.lines." + kind),
			Kind:      semantic.ValidationOperator,
			Attribute: "sales.order_line.shipped_on",
			Relation:  "sales.order.lines",
			Operator:  core.CanonicalID(operator),
		},
		RowComparison: &goemit.RowComparisonBinding{
			Kind:           kind,
			ValueAttribute: "sales.order_line.shipped_on",
		},
	}
}

func presencePolicy(kind string) string {
	switch kind {
	case "every-present", "every-absent":
		return "refutes on some rows"
	}
	return "confirms on some rows"
}

// A presence row operator asks whether each row holds a value. A row read as
// null holds none and is decided; a row that was not read is unknown and is
// never taken as "no value". The evaluator's fold decides the identity of an
// empty relation and how the partial-read statement settles a read.
func TestEmitPresenceRowOperators(t *testing.T) {
	for _, tc := range []struct {
		kind, operator, meaning           string
		decisiveState, holdState          string
		decisiveWant, holdWant, emptyWant string
	}{
		{"every-present", "sales.every_present", "every row holds a value",
			"null", "present", "NotSatisfied", "Satisfied", "Satisfied"},
		{"every-absent", "sales.every_absent", "every row holds no value",
			"present", "null", "NotSatisfied", "Satisfied", "Satisfied"},
		{"some-present", "sales.some_present", "some row holds a value",
			"present", "null", "Satisfied", "NotSatisfied", "NotSatisfied"},
		{"some-absent", "sales.some_absent", "some row holds no value",
			"null", "present", "Satisfied", "NotSatisfied", "NotSatisfied"},
	} {
		rule := presenceRowInput(tc.kind, tc.operator)
		rule.RowComparison.PartialWrite = presencePolicy(tc.kind)
		out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
		if err := out.Err(); err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if out.File("presence_read.go") == nil {
			t.Fatalf("%s: the presence row operator did not emit the presence reading", tc.kind)
		}
		files := goemittest.Files(out)
		files["presence_states_test.go"] = fmt.Appendf(nil, `package generated
import "testing"
const valueAttr = %[1]q
func presence(state string) PresenceReading {
	return PresenceReading{State: state}
}
func TestPresenceStates(t *testing.T) {
	for _, c := range []struct {
		name     string
		states   []string
		coverage string
		policy   string
		want     Result
		reason   string
		about    string
	}{
		{"no rows", nil, "complete", %[2]q, %[3]s, "", ""},
		{"all rows hold the other state", []string{%[4]q, %[4]q}, "complete", %[2]q, %[5]s, "", ""},
		{"one decisive row", []string{%[4]q, %[6]q}, "complete", %[2]q, %[7]s, "", ""},
		{"a decisive row beside an unread row", []string{%[6]q, "?"}, "complete", %[2]q, %[7]s, "", ""},
		{"an unread row and nothing decisive", []string{%[4]q, "?"}, "complete", %[2]q, Undecided, "value-not-fetched", valueAttr},
		{"a part with the other state only", []string{%[4]q}, "partial", %[2]q, Undecided, "relation-partially-read", valueAttr},
		{"a part with a decisive row", []string{%[6]q}, "partial", %[2]q, %[7]s, "", ""},
		{"a part with a decisive row and no policy", []string{%[6]q}, "partial", "", Undecided, "relation-partially-read", valueAttr},
		{"a full read without a policy", []string{%[4]q}, "complete", "", %[5]s, "", ""},
		{"a full read without a policy and a decisive row", []string{%[6]q}, "complete", "", %[7]s, "", ""},
		{"an unknown state", []string{"weird"}, "complete", %[2]q, "", "", ""},
	} {
		states := make([]PresenceReading, 0, len(c.states))
		for _, state := range c.states {
			if state == "?" {
				state = "not-fetched"
			}
			states = append(states, presence(state))
		}
		got, reason, about, err := %[8]s(states, c.coverage, c.policy)
		if c.name == "an unknown state" {
			if err == nil {
				t.Fatal("an unknown presence state must be refused, not decided")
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
			"sales.order_line.shipped_on", presencePolicy(tc.kind), tc.emptyWant,
			tc.holdState, tc.holdWant, tc.decisiveState, tc.decisiveWant, out.Trace[0].Check)
		goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
	}
}

// A presence row operator reads no absent mapping: a row that was not read is
// not a row that holds no value.
func TestEmitPresenceRowReadsNoAbsentMapping(t *testing.T) {
	rule := presenceRowInput("every-present", "sales.every_present")
	rule.RowComparison.ValueAbsentAs = "zero"
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if out.Err() == nil {
		t.Fatal("a presence row operator accepted an absent mapping")
	}
}

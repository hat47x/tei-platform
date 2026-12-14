package goemit_test

import (
	"fmt"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/core"
	"tei/internal/semantic"
)

func textRowInput(kind, operator, other string) goemit.Rule {
	rule := goemit.Rule{
		Validation: semantic.Validation{
			ID:        core.CanonicalID("sales.order.lines." + kind),
			Kind:      semantic.ValidationOperator,
			Attribute: "sales.order_line.item_code",
			Relation:  "sales.order.lines",
			Operator:  core.CanonicalID(operator),
		},
		RowComparison: &goemit.RowComparisonBinding{
			Kind:           kind,
			ValueAttribute: "sales.order_line.item_code",
		},
	}
	if other != "" {
		rule.Validation.Inputs = []semantic.ValidationInputAssignment{{Name: "other", Value: other}}
		rule.RowComparison.LimitName = "other"
		rule.RowComparison.LimitConstant = other
	}
	return rule
}

func textPolicy(kind string) string {
	switch kind {
	case "every-non-empty", "every-same-as":
		return "refutes on some rows"
	}
	return "confirms on some rows"
}

// A text row operator reads texts, never numbers. An empty text is a text the
// reader read; a row that was not read keeps its own reason. The evaluator's
// fold decides the empty relation and how the partial-read statement settles.
func TestEmitTextRowOperators(t *testing.T) {
	for _, tc := range []struct {
		kind, operator, meaning           string
		binary                            bool
		decisiveWant, holdWant, emptyWant string
		decisiveValues, decisiveOthers    []string
		holdValues, holdOthers            []string
	}{
		{"every-non-empty", "sales.every_non_empty", "empty text refutes", false,
			"NotSatisfied", "Satisfied", "Satisfied",
			[]string{"present:"}, nil, []string{"present:x"}, nil},
		{"some-empty", "sales.some_empty", "empty text witnesses", false,
			"Satisfied", "NotSatisfied", "NotSatisfied",
			[]string{"present:"}, nil, []string{"present:x"}, nil},
		{"every-same-as", "sales.every_same_as", "different text refutes", true,
			"NotSatisfied", "Satisfied", "Satisfied",
			[]string{"present:x"}, []string{"present:y"}, []string{"present:x"}, []string{"present:x"}},
		{"some-different-from", "sales.some_different_from", "different text witnesses", true,
			"Satisfied", "NotSatisfied", "NotSatisfied",
			[]string{"present:x"}, []string{"present:y"}, []string{"present:x"}, []string{"present:x"}},
	} {
		other := `"x"`
		if !tc.binary {
			other = ""
		}
		rule := textRowInput(tc.kind, tc.operator, other)
		rule.RowComparison.PartialWrite = textPolicy(tc.kind)
		out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
		if err := out.Err(); err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		if out.File("text_read.go") == nil {
			t.Fatalf("%s: the text comparison did not emit the text reading", tc.kind)
		}
		files := goemittest.Files(out)
		files["text_states_test.go"] = fmt.Appendf(nil, `package generated
import "testing"
const (
	valueAttr = %[1]q
	otherAttr = %[2]q
)
func textReading(encoded string) TextReading {
	switch encoded {
	case "?":
		return TextReading{State: "not-fetched"}
	case "NULL":
		return TextReading{State: "null"}
	case "present:":
		return TextReading{State: "present"}
	}
	// A present text is encoded as "present:" followed by the text, so the
	// empty text and the text "NULL" stay distinguishable from the states.
	return TextReading{State: "present", Text: encoded[len("present:"):]}
}
func column(encoded []string) []TextReading {
	out := make([]TextReading, 0, len(encoded))
	for _, one := range encoded {
		out = append(out, textReading(one))
	}
	return out
}
func TestTextStates(t *testing.T) {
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
		{"no rows", nil, nil, "complete", %[3]q, %[4]s, "", ""},
		{"all rows hold the other state", %[5]s, %[6]s, "complete", %[3]q, %[7]s, "", ""},
		{"one decisive row", %[8]s, %[9]s, "complete", %[3]q, %[10]s, "", ""},
		{"a decisive row beside an unread row", %[11]s, %[12]s, "complete", %[3]q, %[10]s, "", ""},
		{"an unread value", []string{"?"}, %[6]s, "complete", %[3]q, Undecided, "value-not-fetched", valueAttr},
		{"an unread other", %[5]s, []string{"?"}, "complete", %[3]q, Undecided, "value-not-fetched", otherAttr},
		{"a null value", []string{"NULL"}, %[6]s, "complete", %[3]q, Undecided, "value-null", valueAttr},
		{"a null other", %[5]s, []string{"NULL"}, "complete", %[3]q, Undecided, "value-null", otherAttr},
		{"a part with the other state only", %[5]s, %[6]s, "partial", %[3]q, Undecided, "relation-partially-read", valueAttr},
		{"a part with a decisive row", %[8]s, %[9]s, "partial", %[3]q, %[10]s, "", ""},
		{"a part with a decisive row and no policy", %[8]s, %[9]s, "partial", "", Undecided, "relation-partially-read", valueAttr},
		{"a full read without a policy", %[5]s, %[6]s, "complete", "", %[7]s, "", ""},
		{"a full read without a policy and a decisive row", %[8]s, %[9]s, "complete", "", %[10]s, "", ""},
	} {
		if (c.name == "an unread other" || c.name == "a null other") && !%[14]s {
			continue
		}
		got, reason, about, err := %[13]s(column(c.values), column(c.others), c.coverage, c.policy)
		if err != nil {
			t.Fatalf("%%s: %%v", c.name, err)
		}
		if got != c.want || reason != c.reason || about != c.about {
			t.Fatalf("%%s: got (%%q, %%q, %%q), want (%%q, %%q, %%q)", c.name, got, reason, about, c.want, c.reason, c.about)
		}
	}
}
`,
			"sales.order_line.item_code", "sales.order_line.item_code", textPolicy(tc.kind),
			tc.emptyWant, quoteSlice(tc.holdValues), quoteSlice(tc.holdOthers), tc.holdWant,
			quoteSlice(tc.decisiveValues), quoteSlice(tc.decisiveOthers), tc.decisiveWant,
			quoteSlice(append(tc.decisiveValues, "?")), quoteSlice(append(tc.decisiveOthers, "?")),
			out.Trace[0].Check, fmt.Sprintf("%t", tc.binary))
		goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
	}
}

func quoteSlice(values []string) string {
	if len(values) == 0 {
		return "nil"
	}
	text := "[]string{"
	for i, value := range values {
		if i != 0 {
			text += ", "
		}
		text += fmt.Sprintf("%q", value)
	}
	return text + "}"
}

// Only every-same-as reads `absent as empty`; the others read no mapping.
func TestEmitTextRowAbsentMapping(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		mapping string
		refused bool
	}{
		{"every-same-as", "empty", false},
		{"some-different-from", "empty", true},
		{"every-non-empty", "empty", true},
		{"every-same-as", "zero", true},
	} {
		rule := textRowInput(tc.kind, "sales."+tc.kind, `"x"`)
		rule.RowComparison.LimitAbsentAs = tc.mapping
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

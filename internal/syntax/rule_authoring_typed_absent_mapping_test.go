package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

// Decision section 8.7: a typed input may carry a value-absent mapping only when
// a shipped implementation states the name it reads. `text` and `truth` have one
// (`empty` and `false`). `date` has none: a calendar day has no value that means
// "no day". `any` states no type, so the name has no value to mean, and a
// `presence` input asks whether a value is there rather than which value.
//
// The expectations come from that decision, not from the code.
func TestAValueAbsentMappingIsAcceptedWhereAnImplementationReadsIt(t *testing.T) {
	for _, tc := range []struct{ name, kind string }{
		{name: "a text", kind: "text"},
		{name: "a truth", kind: "truth"},
		{name: "a number", kind: "number"},
	} {
		document := "namespace sales\n\n" +
			"operator sales.op_" + tc.kind + ":\n" +
			"  takes value: " + tc.kind + "\n" +
			"  takes other: " + tc.kind + " absent as open\n"
		parsed, err := syntax.ParseRuleAuthoringAnchored(document)
		if err != nil {
			t.Fatalf("%s: the declaration did not parse: %v", tc.name, err)
		}
		if _, issues := syntax.RuleNamespace(parsed.File); len(issues) != 0 {
			t.Fatalf("%s: a mapping was refused: %v", tc.name, issues)
		}
	}
}

func TestAValueAbsentMappingIsRefusedWhereNoImplementationReadsIt(t *testing.T) {
	cases := []struct{ name, kind, reason string }{
		{name: "a calendar day", kind: "date", reason: "a calendar day has no value that means an absent day"},
		{name: "an any value", kind: "any", reason: "an any input states no type"},
		{name: "a presence", kind: "presence", reason: "a presence input reads whether a value is there"},
	}
	for _, tc := range cases {
		document := "namespace sales\n\n" +
			"operator sales.op_" + tc.kind + ":\n" +
			"  takes value: " + tc.kind + "\n" +
			"  takes other: " + tc.kind + " absent as open\n"
		parsed, err := syntax.ParseRuleAuthoringAnchored(document)
		if err != nil {
			t.Fatalf("%s: the declaration did not parse: %v", tc.name, err)
		}
		_, issues := syntax.RuleNamespace(parsed.File)
		if len(issues) == 0 {
			t.Fatalf("%s: a mapping was accepted", tc.name)
		}
		var found bool
		for _, issue := range issues {
			if !strings.Contains(issue.Msg, tc.reason) {
				continue
			}
			found = true
			if !strings.Contains(issue.Msg, "other") {
				t.Fatalf("%s: the refusal does not name the input: %s", tc.name, issue.Msg)
			}
		}
		if !found {
			t.Fatalf("%s: the refusal does not state the reason (%v)", tc.name, issues)
		}
	}
}

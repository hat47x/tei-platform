package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

// A value-absent mapping (`absent as <name>`) is read by an implementation that
// decides the input's value. An `any` input declares no type, so a mapped value
// would have no type to be read as, and declaring a mapping there would promise
// a value the rule never gets. Refusing that declaration keeps the Source honest
// (decision section 8.7).
//
// The typed kinds that do declare a type are accepted once a shipped
// implementation reads the name it states; the test beside this one covers that.
//
// The expectations come from that rule, not from the code.
func TestAValueAbsentMappingIsRefusedOnAnAnyInput(t *testing.T) {
	declarations := []struct {
		name string
		kind string
	}{
		{name: "an any value", kind: "any"},
	}
	for _, tc := range declarations {
		src := "namespace sales\n\n" +
			"operator sales.op_" + tc.kind + ":\n" +
			"  takes value: " + tc.kind + "\n" +
			"  takes other: " + tc.kind + " absent as open\n"
		parsed, err := syntax.ParseRuleAuthoringAnchored(src)
		if err != nil {
			t.Fatalf("%s: the declaration did not parse: %v", tc.name, err)
		}
		_, issues := syntax.RuleNamespace(parsed.File)
		if len(issues) == 0 {
			t.Fatalf("a mapping on %s was accepted", tc.name)
		}
		var found bool
		for _, issue := range issues {
			if !strings.Contains(issue.Msg, "declares no type") {
				continue
			}
			found = true
			if !strings.Contains(issue.Msg, tc.kind) {
				t.Fatalf("%s: the refusal does not name the type: %s", tc.name, issue.Msg)
			}
			if !strings.Contains(issue.Msg, "other") {
				t.Fatalf("%s: the refusal does not name the input: %s", tc.name, issue.Msg)
			}
		}
		if !found {
			t.Fatalf("%s: the refusal does not state the reason (%v)", tc.name, issues)
		}
	}
}

// The number input keeps its mapping: the number path reads it through the
// selected implementation, so a declaration there is still accepted.
func TestAValueAbsentMappingIsStillAcceptedOnANumberInput(t *testing.T) {
	src := "namespace sales\n\n" +
		"operator sales.op_number:\n" +
		"  takes value: number\n" +
		"  takes limit: number absent as zero\n"
	parsed, err := syntax.ParseRuleAuthoringAnchored(src)
	if err != nil {
		t.Fatalf("the declaration did not parse: %v", err)
	}
	if _, issues := syntax.RuleNamespace(parsed.File); len(issues) != 0 {
		t.Fatalf("a mapping on a number input was refused: %v", issues)
	}
}

// The typed kinds that declare a type keep their mapping now that a shipped
// implementation reads it: `tei.day.not-before` reads `open`, `tei.text.same-as`
// reads `empty`, and `tei.truth.is-true` reads `false` (decision section 8.7).
func TestAValueAbsentMappingIsAcceptedOnATypedInputThatDeclaresAType(t *testing.T) {
	for _, kind := range []string{"date", "text", "truth"} {
		src := "namespace sales\n\n" +
			"operator sales.op_" + kind + ":\n" +
			"  takes value: " + kind + "\n" +
			"  takes other: " + kind + " absent as open\n"
		parsed, err := syntax.ParseRuleAuthoringAnchored(src)
		if err != nil {
			t.Fatalf("%s: the declaration did not parse: %v", kind, err)
		}
		if _, issues := syntax.RuleNamespace(parsed.File); len(issues) != 0 {
			t.Fatalf("a mapping on a %s input was refused: %v", kind, issues)
		}
	}
}

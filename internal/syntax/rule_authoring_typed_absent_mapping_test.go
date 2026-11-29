package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

// A value-absent mapping (`absent as <name>`) is read by an implementation that
// decides the input's value. The evaluator has that reader for `number` only, so
// declaring a mapping on a `date`, `text`, `truth` or `any` input would promise a
// value the rule never gets: the read stays undecided. Refusing the declaration
// keeps the Source honest until those paths read it.
//
// The expectations come from that asymmetry, not from the code. A text input is
// the one typed kind whose mapping the shipped reader now reads, so it is
// accepted and pinned by its own test.
func TestAValueAbsentMappingIsRefusedOnATypedInput(t *testing.T) {
	declarations := []struct {
		name string
		kind string
	}{
		{name: "a calendar day", kind: "date"},

		{name: "a truth", kind: "truth"},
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
			if !strings.Contains(issue.Msg, "no shipped implementation reads an absent value of that type through a mapping") {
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

// A text input states the `empty` mapping and the shipped `tei.text.same-as`
// reads it as the empty text, so the declaration is accepted here.
func TestAValueAbsentMappingIsAcceptedOnATextInput(t *testing.T) {
	src := "namespace sales\n\n" +
		"operator sales.op_text:\n" +
		"  takes value: text\n" +
		"  takes other: text absent as empty\n"
	parsed, err := syntax.ParseRuleAuthoringAnchored(src)
	if err != nil {
		t.Fatalf("the declaration did not parse: %v", err)
	}
	if _, issues := syntax.RuleNamespace(parsed.File); len(issues) != 0 {
		t.Fatalf("the empty mapping on a text input was refused: %v", issues)
	}
}

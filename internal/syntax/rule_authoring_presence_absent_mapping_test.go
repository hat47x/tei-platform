package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

// A presence input reads whether a value is there, and an absent reading already
// states that no value is there. `absent as <name>` says how an absent value is
// read as another value, which a presence input cannot carry: the reader reports
// absent and the evaluator answers the presence question from that.
//
// Before this, the mapping was carried into the declaration and the presence
// path silently ignored it, so a Source that stated a mapping the rule read
// differently was accepted with no effect.
func TestRuleAuthoringRefusesAnAbsentMappingOnAPresenceInput(t *testing.T) {
	src := `namespace sales

operator sales.has_price:
  takes value: presence absent as none

rule sales.item.price_present:
  sales.order_line.unit_price is sales.has_price
`
	parsed, err := syntax.ParseRuleAuthoringAnchored(src)
	if err != nil {
		t.Fatalf("the declaration did not parse: %v", err)
	}
	_, issues := syntax.RuleNamespace(parsed.File)
	// Two findings for one statement: the declaration's mapping is refused, and
	// the rule naming that operator is refused because the operator produced
	// no contract. The mapping refusal is the one this test pins.
	var found bool
	for _, issue := range issues {
		if !strings.Contains(issue.Msg, "absent") || !strings.Contains(issue.Msg, "presence") {
			continue
		}
		found = true
		for _, want := range []string{"sales.has_price", "none"} {
			if !strings.Contains(issue.Msg, want) {
				t.Fatalf("the refusal does not say %q: %s", want, issue.Msg)
			}
		}
		if issue.Span == (syntax.Anchor{}) {
			t.Fatal("the refusal carries no span to the mapping")
		}
	}
	if !found {
		t.Fatalf("issues=%+v, want the presence-mapping refusal", issues)
	}
}

// A presence input without a mapping is accepted: this refuses the mapping, not
// presence inputs.
func TestRuleAuthoringAcceptsAPresenceInputWithoutAMapping(t *testing.T) {
	src := `namespace sales

operator sales.has_price:
  takes value: presence

rule sales.item.price_present:
  sales.order_line.unit_price is sales.has_price
`
	parsed, err := syntax.ParseRuleAuthoringAnchored(src)
	if err != nil {
		t.Fatalf("the declaration did not parse: %v", err)
	}
	value, issues := syntax.RuleNamespace(parsed.File)
	if len(issues) != 0 {
		t.Fatalf("a presence declaration without a mapping was refused: %+v", issues)
	}
	if len(value.Validations) != 1 {
		t.Fatalf("validations=%+v, want the rule", value.Validations)
	}
}

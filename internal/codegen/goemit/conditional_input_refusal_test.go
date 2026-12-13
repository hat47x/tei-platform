package goemit_test

import (
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/core"
	"tei/internal/semantic"
)

// §103.4: a rule that reads one input `if present` is refused by Go generation
// rather than lowered. A generated function takes the record the caller states;
// it has no place to hold "the value is absent, so the comparison does not
// run", so lowering it would silently drop the condition (§103.3's promise that
// the existing meanings do not change).
//
// The expected values are written from the refusal's meaning, not read back from
// the emitted diagnostics. The test is the pin §103.6 said was missing: without
// it, removing `case v.HasConditionalInput()` would leave every test green while
// the generator started lowering conditional rules silently.
func conditionalInputRule() goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:       "organization.membership.strict_boundary",
			Kind:     semantic.ValidationOperator,
			Operator: core.CanonicalID("tei.day.before"),
			Inputs: []semantic.ValidationInputAssignment{
				{Name: "cutoff", Value: "organization.membership.ends_on", IfPresent: true},
			},
		},
		AttributeType: core.CanonicalID("std.date"),
		ComparedType:  core.CanonicalID("std.date"),
	}
}

func TestGoGenerationRefusesAConditionalInput(t *testing.T) {
	out := goemit.Emit(goemit.Input{PackageName: "main", Rules: []goemit.Rule{conditionalInputRule()}})

	// Nothing is generated: a refusal that still wrote files would leave the
	// caller with a function that does not say what the rule says.
	if len(out.Files) != 0 {
		t.Fatalf("a conditional-input rule produced %d files; want a refusal and no output", len(out.Files))
	}
	if len(out.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want exactly one refusal", out.Diagnostics)
	}
	d := out.Diagnostics[0]
	// The code names the condition: this is the "unsupported kind" refusal, and
	// the remedy belongs to the designer who wrote the rule (§103.4).
	if d.Code != goemit.CodeUnsupportedKind {
		t.Fatalf("code = %q, want %q", d.Code, goemit.CodeUnsupportedKind)
	}
	if d.Fixer != "designer" {
		t.Fatalf("fixer = %q, want \"designer\": the rule's author decides how to say it", d.Fixer)
	}
	if d.Severity != "error" {
		t.Fatalf("severity = %q, want \"error\": a rule that cannot be lowered is not a hint", d.Severity)
	}
	// The message says what is refused, so a reader does not have to guess which
	// part of the rule the generator refused.
	if !strings.Contains(d.Message, "conditional operator inputs") {
		t.Fatalf("message does not name the conditional inputs: %q", d.Message)
	}
	if !strings.Contains(d.Message, string(d.Provider)) && d.Provider != "" {
		t.Fatalf("message does not name the provider %q: %q", d.Provider, d.Message)
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("the refusal diagnostic is not well-formed: %v", err)
	}
}

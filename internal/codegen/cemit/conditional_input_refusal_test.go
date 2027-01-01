package cemit_test

import (
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/core"
	"tei/internal/semantic"
)

// §103.4: the C target refuses a rule that reads one input `if present`. The
// generated C function takes the record's values; it has no place for "the
// value is absent, so this comparison does not run", and lowering it would
// silently drop the condition.
//
// This is the pin §103.6 said was missing for the C side too: without it,
// removing `case v.HasConditionalInput()` would leave every test green while the
// C generator started emitting a bundle that ignores the condition.
//
// The expected code is written from the C writer's own naming (the writer name
// prefixes every diagnostic code), not read back from the output.
func conditionalInputRule() cemit.Rule {
	return cemit.Rule{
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

func TestCGenerationRefusesAConditionalInput(t *testing.T) {
	out := cemit.Emit(cemit.Input{Rules: []cemit.Rule{conditionalInputRule()}})

	// A refusal generates nothing: no file, binding, trace or attribute is
	// written for a rule the target cannot lower.
	if out.Err() == nil {
		t.Fatalf("a conditional-input rule was accepted; want a refusal")
	}
	if len(out.Files)+len(out.Bindings)+len(out.Trace)+len(out.Attributes) != 0 {
		t.Fatalf("a refusal wrote output: files=%d bindings=%d trace=%d attributes=%d",
			len(out.Files), len(out.Bindings), len(out.Trace), len(out.Attributes))
	}
	// The refusal is the unsupported-kind one, with the writer's code prefix.
	want := cemit.Writer + "/UNSUPPORTED_KIND"
	found := false
	for _, d := range out.Diagnostics {
		if d.Code != want {
			continue
		}
		found = true
		if err := d.Validate(); err != nil {
			t.Fatalf("the refusal diagnostic is not well-formed: %v", err)
		}
		if d.Fixer != "designer" {
			t.Fatalf("fixer = %q, want \"designer\": the rule's author decides how to say it", d.Fixer)
		}
		// The message says what is refused, so a reader does not have to guess
		// which part of the rule the C target refused.
		if !strings.Contains(d.Message, "conditional operator inputs") {
			t.Fatalf("message does not name the conditional inputs: %q", d.Message)
		}
	}
	if !found {
		t.Fatalf("wanted %s, got %+v", want, out.Diagnostics)
	}
}

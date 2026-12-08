package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

// `optional` marks a capability requirement the package can run without. An id
// requirement has no such flag: the package cannot run without the plugin it
// names. Writing `optional` there is a mistake by the author, so the parser has
// to refuse it and say which form the flag belongs to.
//
// Measured on 2026-12-08 before the fix: the word was read as the plugin id, and
// the refusal named the token AFTER it ("unexpected token \"tei.runtime.absent\"")
// — a position the author never wrote by hand, so the message pointed away from
// the mistake.
func TestAnIDRequirementRefusesOptionalAndNamesTheFlag(t *testing.T) {
	_, err := syntax.NewParser(`plugin tei.optional.probe v1.0.0 {
        runtime builtin
        requires plugin optional tei.runtime.absent ^1
    }`).ParsePlugin()
	if err == nil {
		t.Fatal("a plugin id requirement accepted `optional`; the flag would be dropped silently")
	}
	message := err.Error()
	if !strings.Contains(message, "optional") {
		t.Fatalf("the refusal does not name the flag the author wrote: %v", err)
	}
	if !strings.Contains(message, "requires capability optional") {
		t.Fatalf("the refusal does not name the form that accepts the flag: %v", err)
	}
}

// The capability form keeps accepting the flag, so the refusal above cannot be
// bought by rejecting `optional` outright.
func TestACapabilityRequirementStillAcceptsOptional(t *testing.T) {
	p, err := syntax.NewParser(`plugin tei.capability.probe v1.0.0 {
        runtime builtin
        requires capability optional editor-intelligence editor.absent
    }`).ParsePlugin()
	if err != nil {
		t.Fatalf("the capability form refused `optional`: %v", err)
	}
	if len(p.RequiresCapabilities) != 1 {
		t.Fatalf("requiresCapabilities = %d, want 1", len(p.RequiresCapabilities))
	}
	if !p.RequiresCapabilities[0].Optional {
		t.Fatalf("the optional flag was not recorded: %#v", p.RequiresCapabilities[0])
	}
}

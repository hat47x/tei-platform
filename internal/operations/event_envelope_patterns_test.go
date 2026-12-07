package operations

import (
	"testing"
)

// TestEventEnvelopeAccountsForEveryPattern pins the accounting this change adds.
//
// The shipped example declares ten patterns but only one declares a hook. The
// projection read all ten and reported `patterns: 10, hooks: 1`, so a reader
// could not tell which of the other nine declared nothing from which were never
// examined. `patternsWithoutHook` names them, and the two counts must account for
// the declaration count exactly.
func TestEventEnvelopeAccountsForEveryPattern(t *testing.T) {
	surface, err := EventEnvelopeWorkspace("../../examples/xtea-lowcode", "order_entry")
	if err != nil {
		t.Fatalf("derive from the example workspace: %v", err)
	}
	if surface.Declarations.Patterns == 0 {
		t.Fatal("the example declares patterns")
	}

	// A pattern is either one that declares hooks, or one named in
	// patternsWithoutHook. Counting both must equal the patterns read. A pattern
	// accounted for by neither was dropped silently.
	namedHookPatterns := map[string]bool{}
	for _, event := range surface.Events {
		namedHookPatterns[string(event.Pattern)] = true
	}
	for _, hookless := range surface.PatternsWithoutHook {
		if namedHookPatterns[hookless.Pattern] {
			t.Fatalf("%s is both an event and a hookless pattern", hookless.Pattern)
		}
		namedHookPatterns[hookless.Pattern] = true
	}
	if len(namedHookPatterns) != surface.Declarations.Patterns {
		t.Fatalf("patterns=%d but %d are accounted for (events + patternsWithoutHook); "+
			"a pattern is unaccounted for",
			surface.Declarations.Patterns, len(namedHookPatterns))
	}
}

// TestEventEnvelopeCountsHooklessPatterns pins the counter against the list. A
// count that disagrees with the list it summarizes is a number a reader cannot
// check.
func TestEventEnvelopeCountsHooklessPatterns(t *testing.T) {
	surface, err := EventEnvelopeWorkspace("../../examples/xtea-lowcode", "order_entry")
	if err != nil {
		t.Fatalf("derive from the example workspace: %v", err)
	}
	if surface.Declarations.PatternsWithoutHook != len(surface.PatternsWithoutHook) {
		t.Fatalf("patternsWithoutHook=%d but the list has %d entries",
			surface.Declarations.PatternsWithoutHook, len(surface.PatternsWithoutHook))
	}
	// The shipped example has exactly one pattern with a hook, so nine declare
	// none. Asserting the measured value keeps a change to the example visible
	// here rather than only in the fixture.
	if surface.Declarations.Patterns != 10 {
		t.Fatalf("the shipped example now declares %d patterns, not the 10 this test measured",
			surface.Declarations.Patterns)
	}
	if surface.Declarations.PatternsWithoutHook != 9 {
		t.Fatalf("patternsWithoutHook=%d, want the 9 hookless patterns this test measured",
			surface.Declarations.PatternsWithoutHook)
	}
	for _, hookless := range surface.PatternsWithoutHook {
		if hookless.Application == "" || hookless.Pattern == "" {
			t.Fatalf("a hookless pattern names no application or no pattern: %+v", hookless)
		}
	}
}

// TestEventEnvelopeHooklessPatternsAreDeterministic pins the ordering so a
// consumer can pin the answer by digest.
func TestEventEnvelopeHooklessPatternsAreDeterministic(t *testing.T) {
	first, err := EventEnvelopeWorkspace("../../examples/xtea-lowcode", "order_entry")
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	second, err := EventEnvelopeWorkspace("../../examples/xtea-lowcode", "order_entry")
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(first.PatternsWithoutHook) != len(second.PatternsWithoutHook) {
		t.Fatalf("the two derivations disagree on how many patterns declare no hook")
	}
	for i := range first.PatternsWithoutHook {
		if first.PatternsWithoutHook[i] != second.PatternsWithoutHook[i] {
			t.Fatalf("order differs at %d: %+v vs %+v",
				i, first.PatternsWithoutHook[i], second.PatternsWithoutHook[i])
		}
	}
}

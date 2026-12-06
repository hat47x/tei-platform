package syntax

import (
	"os"
	"testing"
)

// A capability's `input <name> <type>`, `output <type>` and
// `outcome <name> <type>` name types that are declared elsewhere. The value
// parser reads them into semantic.Capability.Inputs/Output/Outcomes; the
// anchor pass used to read past them with skipSemanticCapabilityBody, which
// discarded the tokens.
//
// The anchor records each type token under a kind of its own, the same way an
// attribute's type reference is recorded under "semantic-attribute-type": as a
// place a typed edit can replace exactly this token. It is NOT a Source Index
// subject, because the Source Index already carries the capability's own
// declaration and the references the World declares.
func TestSemanticAnchorsIncludeCapabilityTypeTokens(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/capability-usage.tei")
	if err != nil {
		t.Fatalf("fixture is required for this test: %v", err)
	}
	src := string(content)
	anchored, err := ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := map[string]int{
		// The input type and the output type are the same identity written
		// twice, so the count is two.
		"sales.order": 2,
	}
	found := map[string]int{}
	for _, anchor := range anchored.Anchors {
		if anchor.Kind != "semantic-capability-type" {
			continue
		}
		found[anchor.ID]++
		start, end := anchor.Anchor.Start.Offset, anchor.Anchor.End.Offset
		if start < 0 || end > len(src) || start >= end {
			t.Errorf("%s: range [%d,%d) is not a name inside the source", anchor.ID, start, end)
			continue
		}
		if src[start:end] != anchor.ID {
			t.Errorf("%s: range [%d,%d) holds %q", anchor.ID, start, end, src[start:end])
		}
	}
	for id, count := range want {
		if found[id] != count {
			t.Errorf("capability type %s appears %d times, want %d; got %+v", id, found[id], count, found)
		}
	}
	if len(found) != len(want) {
		t.Errorf("capability type anchors=%+v, want %+v", found, want)
	}
}

// The parameter and outcome NAMES are local names, not subjects. Only the type
// identity is anchored, so a reader looking for "what does this capability
// name" finds the types and not the local names.
func TestSemanticAnchorCapabilityNamesAreNotAnchoredAsSubjects(t *testing.T) {
	content, err := os.ReadFile("testdata/anchor/capability-usage.tei")
	if err != nil {
		t.Fatalf("fixture is required for this test: %v", err)
	}
	anchored, err := ParseSemanticFileAnchored(string(content))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, anchor := range anchored.Anchors {
		switch anchor.ID {
		case "order", "accepted":
			t.Errorf("a local name was anchored as a subject: %+v", anchor)
		}
	}
}

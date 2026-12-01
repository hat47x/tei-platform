package main

import (
	"strings"
	"testing"
)

// The helper the real-PostgreSQL tests use to state what they need in the
// manifest. Its rules come from what a manifest may state, not from the current
// reference Workspace's bytes:
//
//   - the language is stated once, whether or not the reference already states
//     it (a second `languages:` key would make the manifest unreadable);
//   - an operator selection the manifest already states identically is left
//     alone, so the helper is idempotent;
//   - a selection the manifest states for a *different* implementation is
//     refused, because two statements would disagree silently;
//   - new selections join the existing `implementations:` block, and a block
//     followed by another top-level key keeps that key after the list.

const helperBaseManifest = "workspace: tei_reference\nformatVersion: 1\nsources:\n  - semantic\n"

func TestAuthoringSelectionStatesTheLanguageOnce(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{name: "reference states no language", content: helperBaseManifest},
		{name: "reference already states it", content: helperBaseManifest + "languages:\n  - tei.authoring/v1\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := authoringSelectionManifest(tc.content, nil)
			if err != nil {
				t.Fatalf("helper: %v", err)
			}
			if count := strings.Count(got, "languages:"); count != 1 {
				t.Fatalf("the manifest states the language %d times:\n%s", count, got)
			}
		})
	}
}

func TestAuthoringSelectionIsIdempotent(t *testing.T) {
	entry := manifestEntry{Operator: "sales.at_most_price", Implementation: "tei.number.nice"}
	first, err := authoringSelectionManifest(helperBaseManifest, []manifestEntry{entry})
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := authoringSelectionManifest(first, []manifestEntry{entry})
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if first != second {
		t.Fatalf("a second call changed the manifest:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
	if count := strings.Count(second, "operator: "+entry.Operator); count != 1 {
		t.Fatalf("the operator is selected %d times:\n%s", count, second)
	}
}

func TestAuthoringSelectionJoinsAnExistingImplementationBlock(t *testing.T) {
	base := helperBaseManifest +
		"languages:\n  - tei.authoring/v1\n" +
		"implementations:\n  - operator: sales.existing\n    use: tei.number.at-most\n" +
		"environments:\n  - development\n"
	got, err := authoringSelectionManifest(base, []manifestEntry{
		{Operator: "sales.added", Implementation: "tei.number.within"},
	})
	if err != nil {
		t.Fatalf("helper: %v", err)
	}
	if count := strings.Count(got, "implementations:"); count != 1 {
		t.Fatalf("the manifest states implementations %d times:\n%s", count, got)
	}
	if !strings.Contains(got, "  - operator: sales.added\n    use: tei.number.within\n") {
		t.Fatalf("the new selection is missing:\n%s", got)
	}
	// The existing selection and the following top-level key must survive.
	if !strings.Contains(got, "  - operator: sales.existing\n    use: tei.number.at-most\n") {
		t.Fatalf("the existing selection disappeared:\n%s", got)
	}
	if !strings.Contains(got, "\nenvironments:\n  - development\n") {
		t.Fatalf("the following top-level key was swallowed:\n%s", got)
	}
	if index := strings.Index(got, "environments:"); index < strings.Index(got, "sales.added") {
		t.Fatalf("the new selection was appended after another key:\n%s", got)
	}
}

func TestAuthoringSelectionRefusesToOverwriteADifferentImplementation(t *testing.T) {
	base := helperBaseManifest +
		"languages:\n  - tei.authoring/v1\n" +
		"implementations:\n  - operator: sales.one\n    use: tei.number.at-most\n"
	_, err := authoringSelectionManifest(base, []manifestEntry{
		{Operator: "sales.one", Implementation: "tei.number.within"},
	})
	if err == nil {
		t.Fatal("a conflicting selection was accepted")
	}
	if !strings.Contains(err.Error(), "sales.one") {
		t.Fatalf("the refusal does not name the operator: %v", err)
	}
}

func TestAuthoringSelectionRefusesAnIncompleteEntry(t *testing.T) {
	for _, entry := range []manifestEntry{
		{Operator: "sales.one"},
		{Implementation: "tei.number.within"},
	} {
		if _, err := authoringSelectionManifest(helperBaseManifest, []manifestEntry{entry}); err == nil {
			t.Fatalf("an incomplete selection %+v was accepted", entry)
		}
	}
}

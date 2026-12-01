package main

import (
	"strings"
	"testing"
)

// stateAuthoringSelections is the helper every real-database test uses to state
// its own language and operator selections against a copy of the reference
// Workspace. The expectation here is the manifest reader's contract, not the
// current reference manifest: a key stated twice is refused, so the helper has
// to extend the section it finds instead of appending a second one.
func TestStateAuthoringSelectionsExtendsTheSectionItFinds(t *testing.T) {
	const referenceWithoutLanguage = "workspace: tei_reference\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n"
	got := stateAuthoringSelections(t, referenceWithoutLanguage,
		[]operatorSelection{{Operator: "sales.between", Implementation: "tei.number.within"}})
	for _, want := range []string{
		"languages:\n  - tei.authoring/v1\n",
		"implementations:\n  - operator: sales.between\n    use: tei.number.within",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the manifest does not state %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "languages:"); n != 1 {
		t.Fatalf("the manifest states languages %d times:\n%s", n, got)
	}
	if n := strings.Count(got, "implementations:"); n != 1 {
		t.Fatalf("the manifest states implementations %d times:\n%s", n, got)
	}
}

// The reference Workspace declaring its own language is the case that used to
// break every test: the copy already had `languages:`, and appending a second
// one made the reader refuse the file. The helper must add only what is missing.
func TestStateAuthoringSelectionsKeepsWhatTheCopyAlreadyStates(t *testing.T) {
	const referenceWithLanguage = "workspace: tei_reference\nformatVersion: 1\nlanguages:\n  - tei.authoring/v1\nsources:\n  - semantic\n"
	got := stateAuthoringSelections(t, referenceWithLanguage,
		[]operatorSelection{{Operator: "sales.between", Implementation: "tei.number.within"}})
	if n := strings.Count(got, "languages:"); n != 1 {
		t.Fatalf("the manifest states languages %d times:\n%s", n, got)
	}
	if n := strings.Count(got, "tei.authoring/v1"); n != 1 {
		t.Fatalf("the manifest states the language %d times:\n%s", n, got)
	}
	if !strings.Contains(got, "implementations:\n  - operator: sales.between") {
		t.Fatalf("the manifest does not state the implementation:\n%s", got)
	}
	// The language line belongs to its own section, so it must not land under
	// another key.
	if !strings.Contains(got, "languages:\n  - tei.authoring/v1\nsources:") {
		t.Fatalf("the language selection did not stay under its section:\n%s", got)
	}
}

// Calling the helper twice states the selections once. A test that runs the
// helper after another has already run must not corrupt the manifest.
func TestStateAuthoringSelectionsIsIdempotent(t *testing.T) {
	const reference = "workspace: tei_reference\nformatVersion: 1\nlanguages:\n  - tei.authoring/v1\nimplementations:\n  - operator: sales.between\n    use: tei.number.within\nsources:\n  - semantic\n"
	got := stateAuthoringSelections(t, reference,
		[]operatorSelection{{Operator: "sales.between", Implementation: "tei.number.within"}})
	if n := strings.Count(got, "languages:"); n != 1 {
		t.Fatalf("a second call stated languages %d times:\n%s", n, got)
	}
	if n := strings.Count(got, "- operator: sales.between"); n != 1 {
		t.Fatalf("a second call stated the operator %d times:\n%s", n, got)
	}
}

// A section that sits above another key must be extended above it, not appended
// at the end of the file where it would belong to a different section.
func TestStateAuthoringSelectionsExtendsASectionInTheMiddle(t *testing.T) {
	const reference = "workspace: tei_reference\nlanguages:\n  - tei.other/v1\nsources:\n  - semantic\n"
	got := stateAuthoringSelections(t, reference,
		[]operatorSelection{{Operator: "sales.x", Implementation: "tei.text.non-empty"}})
	if !strings.Contains(got, "languages:\n  - tei.other/v1\n  - tei.authoring/v1\nsources:") {
		t.Fatalf("the language line did not join the languages section:\n%s", got)
	}
}

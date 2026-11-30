package main

import (
	"os"
	"strings"
	"testing"
)

// The acceptance document is what an Owner reads before deciding whether the
// three-element model's meaning is acceptable. It must therefore record the
// decisions the implementation and the self-description have already settled; if it
// silently loses them, the Owner reads an older state. These expectations keep the
// settled facts named in that document.

const acceptanceItemsPath = "../../plan/issues/THREE_ELEMENT_OWNER_ACCEPTANCE_ITEMS_2026-11.md"

func readAcceptanceItems(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(acceptanceItemsPath)
	if err != nil {
		t.Fatalf("read the acceptance items: %v", err)
	}
	return string(raw)
}

// The document names each settled decision, so a rewrite cannot drop one silently.
func TestAcceptanceItemsRecordTheSettledDecisions(t *testing.T) {
	doc := readAcceptanceItems(t)

	for _, need := range []struct {
		text string
		why  string
	}{
		{"okScope", "the closed ok-scope vocabulary must be recorded"},
		{"OKScopes()", "the read accessor must be recorded"},
		{"inputProblems", "the diff invalid-input report must be recorded"},
		{"diagnosticDeclaration", "the read-declaration fix must be recorded"},
		{"read-only", "the scope of the read-only claim must be recorded"},
		{"終了コード", "the exit-code rule must be recorded"},
		{"MODEL_INVALID", "the removal of the invented code must be recorded"},
	} {
		if !strings.Contains(doc, need.text) {
			t.Errorf("the acceptance document does not mention %q (%s)", need.text, need.why)
		}
	}
}

// The document's next steps still ask for Owner acceptance of the read semantics, so
// the settled facts are not presented as already accepted meaning.
func TestAcceptanceItemsStillAskForOwnerAcceptance(t *testing.T) {
	doc := readAcceptanceItems(t)

	if !strings.Contains(doc, "Ownerによる上記事項の受理") {
		t.Errorf("the acceptance document no longer asks for Owner acceptance")
	}
	// The new section must say the findings are not business-meaning acceptance.
	if !strings.Contains(doc, "業務意味の受理ではない") {
		t.Errorf("the new section does not distinguish implementation/document agreement from business-meaning acceptance")
	}
}

// The settled facts are not business acceptance: the document must not claim that the
// rea/diff responses have been accepted as meaning.
func TestAcceptanceItemsDoNotClaimAcceptanceOfTheResponseMeaning(t *testing.T) {
	doc := readAcceptanceItems(t)

	for _, forbidden := range []string{
		"受理済みの意味",
		"Owner が受理した",
		"意味受理済み",
	} {
		if strings.Contains(doc, forbidden) {
			t.Errorf("the acceptance document claims %q, which no step has established", forbidden)
		}
	}
}

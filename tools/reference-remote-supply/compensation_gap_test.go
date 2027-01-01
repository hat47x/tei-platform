package remotesupply

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Compensation is not declared by this example's published contract, and the
// imported view does not even carry the document's own statement that its
// outcomes are undecided. These tests read both the document and the import,
// so no one derives an undo operation from silence:
//
//   - the document declares one operation only (POST on the inquiry path);
//   - no other operation shares that path, so no reversing operation is declared;
//   - the document itself records that its successful outcomes are not derived,
//     but the imported contract carries no such gap (the import records only what
//     it failed to map, not what the document failed to derive).
//
// A consumer that experiences an accepted-pending answer therefore has no
// contract-declared compensation: whether to compensate, and how, is a business
// decision it must state, not a fact this contract supplies.

// documentUnresolved is the published document's own list of gaps.
type documentUnresolved struct {
	Unresolved []struct {
		Subject string `json:"subject"`
		Reason  string `json:"reason"`
		Detail  string `json:"detail"`
	} `json:"unresolved"`
}

func readDocumentUnresolved(t *testing.T) documentUnresolved {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "examples", "remote-supply", "published", "supply-answers.openapi.json"))
	if err != nil {
		t.Fatalf("resolve the published document: %v", err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the published document: %v", err)
	}
	var document documentUnresolved
	if err := json.Unmarshal(body, &document); err != nil {
		t.Fatalf("decode the published document: %v", err)
	}
	return document
}

func TestTheExampleContractDeclaresNoCompensation(t *testing.T) {
	contract := publishedContract(t)
	if len(contract.Operations) != 1 {
		t.Fatalf("the example declares %d operations; a reversal candidate would appear here: %+v",
			len(contract.Operations), contract.Operations)
	}
	operation := contract.Operations[0]
	if operation.Method != "post" {
		t.Fatalf("the declared method is %q, want the create-inquiry post", operation.Method)
	}
	// No other operation shares the path, so the document declares nothing that
	// could reverse an effect on this resource.
	sharedPath := 0
	for _, other := range contract.Operations {
		if other.Path == operation.Path {
			sharedPath++
		}
	}
	if sharedPath != 1 {
		t.Fatalf("%d operations share %s; check whether any of them is a declared reversal",
			sharedPath, operation.Path)
	}
	// The document does not state its successful outcomes: it says so itself.
	stated := false
	for _, gap := range readDocumentUnresolved(t).Unresolved {
		if gap.Subject == "outcomes" && gap.Reason == "not-derived" {
			stated = true
			if !strings.Contains(gap.Detail, "not stated") {
				t.Fatalf("the document's outcome gap is recorded without saying the answers are unstated: %q",
					gap.Detail)
			}
		}
	}
	if !stated {
		t.Fatalf("the document no longer records that its outcomes are undecided; re-check what a compensation could be based on")
	}
}

// TestTheImportDoesNotCarryTheDocumentsOwnGaps pins the asymmetry: the document
// states that its successful answers are not derived, and the imported contract
// carries no such gap. An importer's silence is therefore not evidence that the
// document states its outcomes.
func TestTheImportDoesNotCarryTheDocumentsOwnGaps(t *testing.T) {
	contract := publishedContract(t)
	if len(contract.Unresolved) != 0 {
		t.Fatalf("the import now carries gaps %+v; check whether the document's own gaps were folded in", contract.Unresolved)
	}
	// The document does carry one, so the two views genuinely differ.
	document := readDocumentUnresolved(t)
	if len(document.Unresolved) == 0 {
		t.Fatalf("the published document states no gaps; this test's premise no longer holds")
	}
}

// TestTheExampleContractGrantsNoUndoAuthority pins the wording side: the
// authority limits the import carries must not claim that the operation can be
// undone or compensated, and must say what the import is: a read-only reading,
// not a callable provider.
func TestTheExampleContractGrantsNoUndoAuthority(t *testing.T) {
	contract := publishedContract(t)
	joined := strings.ToLower(strings.Join(contract.AuthorityLimits, " "))
	for _, claim := range []string{"undo", "compensat", "reversal"} {
		if strings.Contains(joined, claim) {
			t.Fatalf("an authority limit claims %q: %v", claim, contract.AuthorityLimits)
		}
	}
	for _, want := range []string{
		"external-contract-is-a-read-only-import",
		"a-declared-endpoint-is-not-a-currently-callable-provider",
		"a-read-schema-is-not-accepted-meaning",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the authority limits do not state %q: %v", want, contract.AuthorityLimits)
		}
	}
}

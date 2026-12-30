package sharedacceptance

import (
	"path/filepath"
	"testing"

	"tei/internal/sourceindex"
)

// An answer recorded before decision tables were indexed holds the declaring
// files only; reading it now must give the same premise (#2482).
func TestBasisDoesNotTakeTheFilesADecisionTableOnlyNames(t *testing.T) {
	s, err := takeSnapshot(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ kind, id, file string }{
		{"semantic-validation", "governance.exception.approved_on_is_stated", "semantic/governance/governance-rules.tei.md"},
		{"semantic-operator", "governance.exception_coverage", "semantic/governance/operators.tei.md"},
	} {
		got, unresolved := resolveBasis(s, []SubjectRef{{Kind: tc.kind, ID: tc.id}})
		if len(unresolved) != 0 || len(got) != 1 || got[0].Artifact != tc.file {
			t.Errorf("%s: basis=%+v unresolved=%+v, want only %s", tc.id, got, unresolved, tc.file)
		}
	}
	// A usage outside a decision table stays in the premise, as before.
	shop, err := takeSnapshot(filepath.Join("..", "..", "examples", "shop-catalog"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range shop.index.References {
		if ref.Role != sourceindex.RoleUsage {
			continue
		}
		got, _ := resolveBasis(shop, []SubjectRef{{Kind: ref.Subject.Kind, ID: ref.Subject.ID}})
		for _, entry := range got {
			if entry.Artifact == ref.ArtifactPath {
				return
			}
		}
		t.Fatalf("the usage of %s in %s left the premise: %+v", ref.Subject.ID, ref.ArtifactPath, got)
	}
	t.Fatal("the example has no usage to check")
}

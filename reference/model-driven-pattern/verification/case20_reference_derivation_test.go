package mdpverify

import (
	"testing"

	"tei/internal/operations"
)

// TestTheReferenceWorkspaceDerivesTheCollectionOperation pins whether the
// authored reference workspace derives a save_collection operation for
// school.course, or leaves it as a gap. The browser acceptance (case19/case20)
// needs the contract, so this test states that precondition in one place: when
// it fails, the failure names the reason the derivation gave instead of
// surfacing later as "operation is not derived" inside a browser test.
//
// It is deliberately hermetic (no database, no browser): the derivation reads
// the Workspace only. If a machine with a database derives the operation and
// this one does not, the two environments are not reading the same workspace,
// and that difference is the finding.
func TestTheReferenceWorkspaceDerivesTheCollectionOperation(t *testing.T) {
	world, _ := loadWorld(t)
	surface := operations.DeriveOperationSurface(world, "roster")

	derived := ""
	for i := range surface.Operations {
		if surface.Operations[i].Kind == "save_collection" {
			derived = surface.Operations[i].ID
		}
	}
	var gap string
	for _, entry := range surface.Gaps {
		if entry.Kind == "save_collection" {
			gap = entry.Target + ": " + entry.Reason + ": " + entry.Detail
		}
	}
	if derived == "" {
		t.Fatalf("the reference workspace derives no save_collection operation for roster (gap: %s); "+
			"the screen acceptance cannot build a contract without it", gap)
	}
	if gap != "" {
		t.Fatalf("the reference workspace both derives %q and reports a save_collection gap (%s)", derived, gap)
	}
	t.Logf("the reference workspace derives the collection operation %q", derived)
}

package sourceedit_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceedit"
)

// The multi-file apply must be all-or-nothing through the write phase too.
// The pre-check reads and rewrites every file in memory, but the writes go one
// file at a time; if a write fails partway (a read-only target, a missing
// grant), the files written before the failure must be put back with the bytes
// they had on disk — the plan's promise "any failure leaves every file exactly
// as it was" does not stop at the first write (#3788 #5協調追補).
//
// The fixture is a two-artifact plan. The apply writes in sorted artifact
// order, so the declaration file is written first and the usage file second;
// making the usage file read-only forces the second write to fail after the
// first one succeeded.
func TestApplyRenameRestoresTheFilesWhenAWriteFails(t *testing.T) {
	root, input := writePlanSources(t)
	plan, err := sourceedit.PlanRename(input, orderQuantity, "amount")
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if !plan.Complete {
		t.Fatalf("the plan came back incomplete: %+v", plan.Uncovered)
	}

	usagePath := filepath.Join(root, "semantic", "sales", "validation.tei")
	declarationPath := filepath.Join(root, "semantic", "sales", "order.tei")
	declarationBefore, err := os.ReadFile(declarationPath)
	if err != nil {
		t.Fatal(err)
	}

	// The usage file is written second (it sorts after the declaration file);
	// its read-only attribute makes that write fail on both Windows and POSIX.
	if err := os.Chmod(usagePath, 0o444); err != nil {
		t.Fatalf("make the usage file read-only: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(usagePath, 0o644); err != nil {
			t.Fatalf("restore the usage file's attribute: %v", err)
		}
	})

	applyErr := sourceedit.ApplyRename(plan, root)
	if applyErr == nil {
		t.Fatal("the apply succeeded though the usage file is read-only")
	}
	var applyFailed *sourceedit.ApplyError
	if !asApplyError(applyErr, &applyFailed) {
		t.Fatalf("the error is not an ApplyError: %T", applyErr)
	}
	if applyFailed.Reason != sourceedit.ApplyReasonWriteFailed {
		t.Fatalf("reason = %q, want %q (an I/O failure is not a stale plan)", applyFailed.Reason, sourceedit.ApplyReasonWriteFailed)
	}
	if !strings.Contains(applyFailed.Detail, "the writes before the failure were undone") {
		t.Fatalf("the detail does not say the undo succeeded: %q", applyFailed.Detail)
	}

	// The declaration file is back to the bytes it had before the apply: the
	// failure undid the first write.
	declarationAfter, err := os.ReadFile(declarationPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(declarationAfter) != string(declarationBefore) {
		t.Fatalf("the declaration file kept the applied bytes; the failure did not restore it")
	}
	if strings.Contains(string(declarationAfter), "amount") {
		t.Fatalf("the declaration file holds the new spelling: %q", "amount")
	}
}

// A plan that reaches a Source outside the Workspace must be refused, and the
// refusal must hold when the artifact sits behind a symlink inside the
// Workspace: the literal prefix of the path stays inside while the real file
// does not. Creating a symlink needs an environment privilege, so this test
// records the skip when the environment cannot make one — it does not claim
// the boundary was verified there.
func TestApplyRenameRefusesASymlinkOutsideTheWorkspace(t *testing.T) {
	root, input := writePlanSources(t)
	plan, err := sourceedit.PlanRename(input, orderQuantity, "amount")
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if !plan.Complete {
		t.Fatalf("the plan came back incomplete: %+v", plan.Uncovered)
	}

	// A second artifact whose path stays inside the Workspace literally, but
	// whose file is a link to bytes outside it.
	outside := filepath.Join(t.TempDir(), "outside.tei")
	if err := os.WriteFile(outside, []byte(usageSource), 0o644); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(root, "semantic", "sales", "linked.tei")
	if err := os.Symlink(outside, inside); err != nil {
		t.Skipf("this environment cannot create a symlink, so the resolved-path boundary is not exercised here: %v", err)
	}

	// The plan's own artifact list names the linked artifact too, so the
	// boundary the review flags is the one that fires: the path stays inside
	// the Workspace literally while the resolved file does not, and
	// artifactOnDisk must refuse it before any read or write.
	plan.Artifacts = append(plan.Artifacts, "semantic/sales/linked.tei")
	plan.Occurrences = append(plan.Occurrences, sourceedit.RenameOccurrence{
		ArtifactPath: "semantic/sales/linked.tei",
		Start:        0,
		End:          len(usageSource),
		Text:         usageSource[:len(usageSource)],
		Replacement:  "replaced",
		Role:         plan.Occurrences[0].Role,
	})

	applyErr := sourceedit.ApplyRename(plan, root)
	if applyErr == nil {
		t.Fatal("the apply wrote through a symlink that leaves the Workspace")
	}
	var applyFailed *sourceedit.ApplyError
	if !asApplyError(applyErr, &applyFailed) {
		t.Fatalf("the error is not an ApplyError: %T", applyErr)
	}
	if applyFailed.Reason != sourceedit.ApplyReasonCovered {
		t.Fatalf("reason = %q, want %q", applyFailed.Reason, sourceedit.ApplyReasonCovered)
	}

	// The outside bytes were not written: the refusal happened before any
	// write reached them.
	outsideAfter, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(outsideAfter), "amount") {
		t.Fatalf("the file outside the Workspace holds the new spelling")
	}
}

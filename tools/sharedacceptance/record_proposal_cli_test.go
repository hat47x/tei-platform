package sharedacceptance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The `record-proposal` command is the write exit of the proposal ledger. These
// expectations run the actual CLI entry and check what lands in the Workspace.

// writeMergeProposalFile writes one merge proposal as a CLI envelope, the way
// `tei three-element merge` emits it.
func writeMergeProposalFile(t *testing.T, dir string) string {
	t.Helper()
	merge := proposalLedgerMerge(t)
	envelope := map[string]any{
		"schemaVersion": "tei.cli.three-element.merge/v0",
		"ok":            true,
		"okScope":       "merge-proposed-only",
		"result":        merge,
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	path := filepath.Join(dir, "merge.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

// A recorded proposal is readable back through the same ledger, with the claim
// and actor the caller stated.
func TestRecordProposalCommandRecordsAndLists(t *testing.T) {
	dir := scratchWorkspace(t)
	mergePath := writeMergeProposalFile(t, dir)

	code, out, errOut := cliRun(t, "record-proposal", "-workspace", dir,
		"-merge-proposal", mergePath, "-proposal-claim", "accepted-claimed",
		"-proposal-actor", "reviewer-a", "-proposal-note", "after unanimous review")
	if code != 0 {
		t.Fatalf("record-proposal code=%d err=%s out=%s", code, errOut, out)
	}
	var result struct {
		ProposalRecord string `json:"proposalRecord"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("decode: %v: %s", err, out)
	}
	if result.ProposalRecord == "" {
		t.Fatal("the command returned no record path")
	}

	index := proposalsViaCLI(t, dir)
	if len(index.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(index.Records))
	}
	if index.Records[0].ClaimStatus != ProposalClaimAccepted {
		t.Errorf("claimStatus = %q, want %q", index.Records[0].ClaimStatus, ProposalClaimAccepted)
	}
	if index.Records[0].ClaimedBy != "reviewer-a" {
		t.Errorf("claimedBy = %q, want reviewer-a", index.Records[0].ClaimedBy)
	}
	if len(index.Records[0].Proposal.Revisions) != 3 {
		t.Errorf("revisions = %d, want 3", len(index.Records[0].Proposal.Revisions))
	}
}

// A bare merge result (not the envelope) is accepted too.
func TestRecordProposalCommandAcceptsABareMergeResult(t *testing.T) {
	dir := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)
	raw, err := json.Marshal(merge)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	path := filepath.Join(dir, "merge-bare.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	code, _, errOut := cliRun(t, "record-proposal", "-workspace", dir, "-merge-proposal", path)
	if code != 0 {
		t.Fatalf("record-proposal code=%d err=%s", code, errOut)
	}
	index := proposalsViaCLI(t, dir)
	if len(index.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(index.Records))
	}
	if index.Records[0].ClaimStatus != ProposalClaimProposed {
		t.Errorf("claimStatus = %q, want the default %q", index.Records[0].ClaimStatus, ProposalClaimProposed)
	}
}

// A file that is neither a merge response nor a result is refused with exit 2.
func TestRecordProposalCommandRefusesAnUnreadableFile(t *testing.T) {
	dir := scratchWorkspace(t)
	path := filepath.Join(dir, "garbage.json")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":""}`), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, _ := cliRun(t, "record-proposal", "-workspace", dir, "-merge-proposal", path)
	if code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	index := proposalsViaCLI(t, dir)
	if len(index.Records) != 0 {
		t.Fatalf("the refused file left a record: %d", len(index.Records))
	}
}

// A proposal without versions is refused by the ledger, and the CLI reports it
// with exit 1.
func TestRecordProposalCommandRefusesAVersionlessProposal(t *testing.T) {
	dir := scratchWorkspace(t)
	raw, err := json.Marshal(map[string]any{
		"schemaVersion": "tei.three-element.merge/v0",
		"status":        "conflicted",
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "versionless.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, _ := cliRun(t, "record-proposal", "-workspace", dir, "-merge-proposal", path)
	if code != 1 {
		t.Fatalf("code = %d, want 1: the ledger refuses a proposal without versions", code)
	}
	index := proposalsViaCLI(t, dir)
	if len(index.Records) != 0 {
		t.Fatalf("the refused proposal left a record: %d", len(index.Records))
	}
}

// The command requires its input file.
func TestRecordProposalCommandRequiresTheMergeFile(t *testing.T) {
	dir := scratchWorkspace(t)
	code, _, _ := cliRun(t, "record-proposal", "-workspace", dir)
	if code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
}

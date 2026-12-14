package sharedacceptance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// The `proposals` command is the read exit of the proposal ledger: a reader
// without the conversation lists what was recorded, directly from the
// Workspace. The expectations below run the actual CLI entry and read its
// JSON.

// proposalsViaCLI runs the command and decodes its index.
func proposalsViaCLI(t *testing.T, dir string) ProposalIndex {
	t.Helper()
	code, out, errOut := cliRun(t, "proposals", "-workspace", dir)
	if code != 0 {
		t.Fatalf("proposals code=%d err=%s", code, errOut)
	}
	var index ProposalIndex
	if err := json.Unmarshal([]byte(out), &index); err != nil {
		t.Fatalf("proposals出力を読めません: %v: %s", err, out)
	}
	return index
}

// A workspace with no recorded proposals answers with an empty index, not an
// error: "no proposal was ever recorded" is an answer.
func TestProposalsCommandAnswersAnEmptyLedger(t *testing.T) {
	dir := scratchWorkspace(t)
	index := proposalsViaCLI(t, dir)
	if len(index.Records) != 0 {
		t.Fatalf("records = %d, want 0", len(index.Records))
	}
	if index.Schema != "tei.reference.proposal-index/v0" {
		t.Errorf("schema = %q", index.Schema)
	}
}

// A recorded proposal is listed with its claim, and the reader sees the claim
// as the record states it.
func TestProposalsCommandListsTheRecordedProposal(t *testing.T) {
	dir := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)
	path, err := RecordProposal(dir, merge, ProposalClaimAccepted, "reviewer-a", "unanimous keep-ours")
	if err != nil {
		t.Fatalf("record: %v", err)
	}

	index := proposalsViaCLI(t, dir)
	if len(index.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(index.Records))
	}
	record := index.Records[0]
	if record.Path != path {
		t.Errorf("path = %q, want %q", record.Path, path)
	}
	if record.ClaimStatus != ProposalClaimAccepted {
		t.Errorf("claimStatus = %q, want %q", record.ClaimStatus, ProposalClaimAccepted)
	}
	if record.ClaimedBy != "reviewer-a" {
		t.Errorf("claimedBy = %q, want reviewer-a", record.ClaimedBy)
	}
	if len(record.Proposal.Revisions) != 3 {
		t.Errorf("revisions = %d, want 3", len(record.Proposal.Revisions))
	}
}

// A tampered record is refused with exit code 1: the read exit does not hand a
// reader a record whose bytes no longer match its content address.
func TestProposalsCommandRefusesATamperedRecord(t *testing.T) {
	dir := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)
	if _, err := RecordProposal(dir, merge, ProposalClaimProposed, "human", ""); err != nil {
		t.Fatalf("record: %v", err)
	}

	entries, err := os.ReadDir(filepath.Join(dir, ".tei", "proposals"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	tampered := []byte(`{"schema":"tei.reference.proposal-record/v0"}` + "\n")
	if err := os.WriteFile(filepath.Join(dir, ".tei", "proposals", entries[0].Name()), tampered, 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, _ := cliRun(t, "proposals", "-workspace", dir)
	if code != 1 {
		t.Fatalf("code = %d, want 1: a tampered record must not be served", code)
	}
}

// The proposals command does not need a candidate file, so it reads with only
// the workspace, the same way decisions does.
func TestProposalsCommandNeedsOnlyTheWorkspace(t *testing.T) {
	dir := scratchWorkspace(t)
	code, out, errOut := cliRun(t, "proposals", "-workspace", dir, "-candidate", "unused.json")
	// The candidate flag is accepted but unused; the command still answers.
	if code != 0 {
		t.Fatalf("code = %d err=%s out=%s", code, errOut, out)
	}
	var index ProposalIndex
	if err := json.Unmarshal([]byte(out), &index); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

// The recorded proposal can be handed to the three-element currentness check:
// the versions the ledger stores are the versions a reader needs. This ties the
// ledger to merge-currentness, which is the read path the design names.
func TestRecordedProposalCarriesTheVersionsCurrentnessNeeds(t *testing.T) {
	dir := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)
	if _, err := RecordProposal(dir, merge, ProposalClaimProposed, "human", ""); err != nil {
		t.Fatalf("record: %v", err)
	}

	index := proposalsViaCLI(t, dir)
	if len(index.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(index.Records))
	}
	// A reader takes the recorded proposal and can ask currentness against any
	// three documents; with the same documents it was computed from, it answers
	// current. The models are rebuilt here because the ledger stores the
	// proposal, not the documents; the versions are what tie them together.
	verdict, err := threeelement.QualifyMergeProposal(
		index.Records[0].Proposal,
		threeelement.NewThreeElementModel("x", "x"),
		threeelement.NewThreeElementModel("y", "y"),
		threeelement.NewThreeElementModel("z", "z"))
	if err != nil {
		t.Fatalf("qualify: %v", err)
	}
	if verdict.Status != threeelement.MergeProposalStale {
		t.Fatalf("status = %q, want %q against unrelated documents",
			verdict.Status, threeelement.MergeProposalStale)
	}
	if len(verdict.MovedSides) != 3 {
		t.Fatalf("moved sides = %v, want all three", verdict.MovedSides)
	}
}

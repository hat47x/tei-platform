package sharedacceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// This file pins the proposal ledger against expected values written by hand:
// what a record stores, that recording twice adds nothing, that different bytes
// under the same content address are refused, and that the index returns the
// claims as written (it does not grade them).

// proposalLedgerMerge builds a small conflicted merge proposal, the same way
// the merge subcommand produces one.
func proposalLedgerMerge(t *testing.T) threeelement.MergeResult {
	t.Helper()
	base := threeelement.NewThreeElementModel("ledger-probe", "Ledger probe")
	base.DataElements = []threeelement.DataElement{{ID: "order", Name: "Order"}}
	ours := base
	ours.DataElements = []threeelement.DataElement{{ID: "order", Name: "Order (ours)"}}
	theirs := base
	theirs.DataElements = []threeelement.DataElement{{ID: "order", Name: "Order (theirs)"}}
	merge := threeelement.MergeModels(base, ours, theirs)
	if merge.SchemaVersion == "" || len(merge.Conflicts) == 0 {
		t.Fatalf("the fixture does not conflict: %+v", merge)
	}
	return merge
}

// The round trip: a recorded proposal is returned by the index with the same
// proposal, claim and claimer.
func TestProposalLedgerRoundTrip(t *testing.T) {
	root := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)

	path, err := RecordProposal(root, merge, ProposalClaimProposed, "human", "first pass")
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	if !strings.HasPrefix(filepath.ToSlash(path), ".tei/proposals/") {
		t.Fatalf("path = %q, want a .tei/proposals/ entry", path)
	}

	index, err := LoadProposalRecords(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(index.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(index.Records))
	}
	record := index.Records[0]
	if record.Path != path {
		t.Errorf("record path = %q, want %q", record.Path, path)
	}
	if record.ClaimStatus != ProposalClaimProposed {
		t.Errorf("claimStatus = %q, want %q", record.ClaimStatus, ProposalClaimProposed)
	}
	if record.ClaimedBy != "human" {
		t.Errorf("claimedBy = %q, want human", record.ClaimedBy)
	}
	if record.Proposal.Status != merge.Status {
		t.Errorf("proposal status = %q, want %q", record.Proposal.Status, merge.Status)
	}
	if len(record.Proposal.Revisions) != 3 {
		t.Errorf("the recorded proposal carries %d revisions, want 3", len(record.Proposal.Revisions))
	}
}

// Recording the same proposal twice is idempotent: one entry, and the returned
// path is the same.
func TestProposalLedgerIsIdempotent(t *testing.T) {
	root := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)

	first, err := RecordProposal(root, merge, ProposalClaimProposed, "human", "")
	if err != nil {
		t.Fatalf("first record: %v", err)
	}
	second, err := RecordProposal(root, merge, ProposalClaimProposed, "human", "")
	if err != nil {
		t.Fatalf("second record: %v", err)
	}
	if first != second {
		t.Fatalf("the same proposal recorded twice produced %q and %q", first, second)
	}
	index, err := LoadProposalRecords(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(index.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(index.Records))
	}
}

// A claim that the proposal was accepted is recorded as written, next to the
// proposal, and the index does not grade it.
func TestProposalLedgerKeepsTheClaimAsWritten(t *testing.T) {
	root := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)

	if _, err := RecordProposal(root, merge, ProposalClaimAccepted, "ai-agent", "after review"); err != nil {
		t.Fatalf("record: %v", err)
	}
	index, err := LoadProposalRecords(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(index.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(index.Records))
	}
	if index.Records[0].ClaimStatus != ProposalClaimAccepted {
		t.Fatalf("claimStatus = %q, want %q", index.Records[0].ClaimStatus, ProposalClaimAccepted)
	}
	// The claim is not graded: there is no field that says verified/true.
	if strings.Contains(strings.ToLower(index.Schema), "verified") {
		t.Errorf("the index schema claims verification: %q", index.Schema)
	}
}

// A proposal without versions is refused: it could not be qualified later and
// would be dead weight in the ledger.
func TestProposalLedgerRefusesAProposalWithoutVersions(t *testing.T) {
	root := scratchWorkspace(t)
	bare := threeelement.MergeResult{SchemaVersion: "tei.three-element.merge/v0"}

	if _, err := RecordProposal(root, bare, ProposalClaimProposed, "human", ""); err == nil {
		t.Fatal("a proposal without versions was recorded")
	}
	index, err := LoadProposalRecords(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(index.Records) != 0 {
		t.Fatalf("the refused proposal left a record: %d", len(index.Records))
	}
}

// An unknown claim is refused, so the vocabulary stays closed.
func TestProposalLedgerRefusesAnUnknownClaim(t *testing.T) {
	root := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)

	if _, err := RecordProposal(root, merge, "verified", "human", ""); err == nil {
		t.Fatal("an unknown claim was recorded")
	}
}

// A record whose bytes were replaced under a matching content address is
// refused at read time: the name is the hash of the bytes, so a tampered file
// cannot hide.
func TestProposalLedgerRefusesATamperedRecord(t *testing.T) {
	root := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)

	if _, err := RecordProposal(root, merge, ProposalClaimProposed, "human", ""); err != nil {
		t.Fatalf("record: %v", err)
	}
	// Overwrite the record file with different content under the same name.
	entries, err := os.ReadDir(filepath.Join(root, ".tei", "proposals"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	tampered := []byte(`{"schema":"tei.reference.proposal-record/v0"}` + "\n")
	if err := os.WriteFile(filepath.Join(root, ".tei", "proposals", entries[0].Name()), tampered, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadProposalRecords(root); err == nil {
		t.Fatal("a tampered record was loaded")
	}
}

// The vocabulary is a closed set.
func TestProposalLedgerVocabularyIsClosed(t *testing.T) {
	claims := ProposalClaimVocabulary()
	if len(claims) != 2 {
		t.Fatalf("claims = %v, want two values", claims)
	}
	seen := map[string]bool{}
	for _, claim := range claims {
		seen[claim] = true
	}
	if !seen[ProposalClaimProposed] || !seen[ProposalClaimAccepted] {
		t.Fatalf("the vocabulary is missing a value: %v", claims)
	}
}

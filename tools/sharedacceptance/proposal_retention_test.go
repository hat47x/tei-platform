package sharedacceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This file pins the retention facts the proposal index states, against
// expected values written by hand. The facts describe what the package
// actually does; the retention period itself is the Owner's call and is
// deliberately not stated here.

// The index states the three retention facts, and only those.
func TestProposalIndexStatesTheRetentionFacts(t *testing.T) {
	dir := scratchWorkspace(t)
	index := proposalsViaCLI(t, dir)

	if len(index.Retention) != 3 {
		t.Fatalf("retention = %v, want exactly three facts", index.Retention)
	}
	want := []string{
		ProposalRetentionNoAutoExpiry,
		ProposalRetentionDeletionIsManual,
		ProposalRetentionContentAddressed,
	}
	for i, fact := range want {
		if index.Retention[i] != fact {
			t.Errorf("retention[%d] = %q, want %q", i, index.Retention[i], fact)
		}
	}
}

// The facts hold for a ledger with a record in it too: recording does not
// start a timer, and the index of a non-empty ledger states the same facts.
func TestProposalIndexRetentionFactsAreTheSameForAFilledLedger(t *testing.T) {
	dir := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)
	if _, err := RecordProposal(dir, merge, ProposalClaimProposed, "human", ""); err != nil {
		t.Fatalf("record: %v", err)
	}

	index := proposalsViaCLI(t, dir)
	if len(index.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(index.Records))
	}
	if len(index.Retention) != 3 || index.Retention[0] != ProposalRetentionNoAutoExpiry {
		t.Fatalf("retention = %v, want the same three facts", index.Retention)
	}
}

// The package exposes no delete API: the only way a record disappears is an
// operator removing the file, after which the index answers honestly with one
// fewer record. This is the observable meaning of deletion-is-manual.
func TestProposalLedgerRecordSurvivesUntilAnOperatorRemovesIt(t *testing.T) {
	dir := scratchWorkspace(t)
	merge := proposalLedgerMerge(t)
	path, err := RecordProposal(dir, merge, ProposalClaimProposed, "human", "")
	if err != nil {
		t.Fatalf("record: %v", err)
	}

	before := proposalsViaCLI(t, dir)
	if len(before.Records) != 1 {
		t.Fatalf("records before removal = %d, want 1", len(before.Records))
	}

	// The operator removes the file directly; there is no API for it.
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(path))); err != nil {
		t.Fatal(err)
	}
	after := proposalsViaCLI(t, dir)
	if len(after.Records) != 0 {
		t.Fatalf("records after manual removal = %d, want 0", len(after.Records))
	}
	if len(after.Retention) != 3 || after.Retention[1] != ProposalRetentionDeletionIsManual {
		t.Fatalf("retention = %v, want the deletion-is-manual fact", after.Retention)
	}
}

// The content-addressed fact is observable: a record's name is the hash of its
// bytes, so removing a record cannot corrupt a different one.
func TestProposalLedgerContentAddressingIsObservable(t *testing.T) {
	dir := scratchWorkspace(t)
	first := proposalLedgerMerge(t)
	// A genuinely different proposal: the conflict is about another identity.
	second := proposalLedgerMerge(t)
	second.Conflicts[0].ID = "invoice"

	path1, err := RecordProposal(dir, first, ProposalClaimProposed, "human", "")
	if err != nil {
		t.Fatal(err)
	}
	path2, err := RecordProposal(dir, second, ProposalClaimProposed, "human", "")
	if err != nil {
		t.Fatal(err)
	}
	if path1 == path2 {
		t.Fatal("two different proposals resolved to one content address")
	}

	index := proposalsViaCLI(t, dir)
	if len(index.Records) != 2 {
		t.Fatalf("records = %d, want 2", len(index.Records))
	}
	// The retention fact is stated alongside.
	found := false
	for _, fact := range index.Retention {
		if strings.Contains(fact, "content-addressed") {
			found = true
		}
	}
	if !found {
		t.Fatalf("retention = %v, want the content-addressed fact", index.Retention)
	}
}

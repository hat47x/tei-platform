package sharedacceptance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"tei/internal/threeelement"
)

// This file keeps the record of one merge proposal, the same way the Decision
// ledger keeps the record of one acceptance.
//
// The parallel-editing design (§6-3) asks for the history of accepted versions
// to persist, with the boundary that only accepted versions enter the history.
// For a merge proposal there is no authority that accepts it: the resolution is
// a proposal, and applying it to a real Source goes through the existing
// Acceptance contract, which has its own ledger. What CAN be recorded here is
// the proposal itself together with the claim that somebody accepted it:
//
//   - the record carries the proposal and the three versions it was computed
//     from, so a later reader can ask merge-currentness whether it still stands;
//   - the claim (`acceptedBy`, `claimStatus`) is a declaration by the caller.
//     This package does not verify it, and a reader must treat it as a claim,
//     not as an accepted fact. The authority question is the one #4558 keeps
//     unresolved for the Decision ledger, and the answer will be the same one;
//   - a proposal that records no version is refused, because a proposal without
//     versions cannot be qualified later and would be dead weight in the ledger.
//
// Writing is content-addressed and create-only, exactly like recordDecision:
// the same proposal recorded twice adds one entry, and an existing name with
// different bytes is refused rather than overwritten. The ledger is not an
// authority: deleting it changes no accepted meaning and no Source.

const proposalRecordSchema = "tei.reference.proposal-record/v0"

// ProposalClaim is the caller's declaration about a proposal.
const (
	// ProposalClaimProposed: the proposal was computed and is being offered.
	ProposalClaimProposed = "proposed"
	// ProposalClaimAccepted: the caller states the proposal was accepted. This
	// package cannot verify the claim; the reader sees it as a claim.
	ProposalClaimAccepted = "accepted-claimed"
)

var proposalClaimList = []string{ProposalClaimProposed, ProposalClaimAccepted}

// ProposalClaimVocabulary returns the closed set of claim values.
func ProposalClaimVocabulary() []string {
	out := make([]string, len(proposalClaimList))
	copy(out, proposalClaimList)
	return out
}

// ProposalRecord is one recorded merge proposal.
type ProposalRecord struct {
	Schema string `json:"schema"`
	// Path is the Workspace-relative path of the record itself.
	Path string `json:"path"`
	// Proposal is the merge proposal as it was computed.
	Proposal threeelement.MergeResult `json:"proposal"`
	// ClaimStatus is what the recorder states about the proposal: one of the
	// closed claim vocabulary. It is a declaration, not a verified fact.
	ClaimStatus string `json:"claimStatus"`
	// ClaimedBy names the actor that made the claim. It is recorded as written;
	// this package does not resolve whether that actor had the authority.
	ClaimedBy string `json:"claimedBy,omitempty"`
	// Note is free text the recorder attached.
	Note string `json:"note,omitempty"`
}

// ProposalRetention states what this package does and does not do about the
// lifetime of the ledger's records.
//
// The design leaves the retention period (保持期間) to the Owner. What can be
// stated objectively today is what the package actually does: it never ages a
// record out on its own, and it never deletes. A record disappears only when
// an operator removes the file, which is why deletion is an explicit manual
// act outside this package's API.
const (
	// ProposalRetentionNoAutoExpiry: no record is aged out by time or by count.
	// The ledger grows by one entry per distinct proposal, forever, until an
	// operator removes a file.
	ProposalRetentionNoAutoExpiry = "no-auto-expiry"
	// ProposalRetentionDeletionIsManual: this package exposes no delete API;
	// removing a record is an explicit operator action on the Workspace file.
	ProposalRetentionDeletionIsManual = "deletion-is-manual"
	// ProposalRetentionContentAddressed: a record's name is the hash of its
	// bytes, so a record survives only while its bytes match its name.
	ProposalRetentionContentAddressed = "content-addressed"
)

var proposalRetentionList = []string{
	ProposalRetentionNoAutoExpiry,
	ProposalRetentionDeletionIsManual,
	ProposalRetentionContentAddressed,
}

// ProposalRetentionFacts returns the retention facts this package guarantees,
// as a closed set of statements.
func ProposalRetentionFacts() []string {
	out := make([]string, len(proposalRetentionList))
	copy(out, proposalRetentionList)
	return out
}

// ProposalRetentionPolicy is the Owner-decided policy for how long records
// are kept. It is a policy statement, not a behavior fact: it lives in its own
// field so the two can never be read as one. The value's provenance is the
// Owner decision recorded in the parallel-editing design (§4.4, 2026-12-09):
// records are kept indefinitely, aligned with the Decision ledger, which has
// no expiry either.
const ProposalRetentionPolicyIndefinite = "retention-period-indefinite"

// ProposalIndex is the result of reading the proposal ledger.
type ProposalIndex struct {
	Schema  string           `json:"schema"`
	Records []ProposalRecord `json:"records"`
	// Retention states the lifetime facts the package guarantees. It is a
	// statement about behavior, not a policy decision.
	Retention []string `json:"retention"`
	// RetentionPolicy is the Owner-decided policy for how long records are
	// kept. One closed value today; a change to it is an explicit Owner
	// decision and must revisit the behavior facts above.
	RetentionPolicy string `json:"retentionPolicy"`
}

// RecordProposal stores one merge proposal in the ledger and returns its
// Workspace-relative path. The same proposal recorded twice is an idempotent
// success and adds no second entry.
func RecordProposal(root string, proposal threeelement.MergeResult, claimStatus, claimedBy, note string) (string, error) {
	if proposal.SchemaVersion == "" {
		return "", errors.New("a merge proposal is required")
	}
	if len(proposal.Revisions) == 0 {
		return "", errors.New("the proposal records no versions; a proposal without versions cannot be qualified later")
	}
	known := map[string]bool{}
	for _, claim := range proposalClaimList {
		known[claim] = true
	}
	if !known[claimStatus] {
		return "", fmt.Errorf("claimStatus %q is not one of %v", claimStatus, proposalClaimList)
	}

	record := ProposalRecord{
		Schema:      proposalRecordSchema,
		Proposal:    proposal,
		ClaimStatus: claimStatus,
		ClaimedBy:   strings.TrimSpace(claimedBy),
		Note:        note,
	}
	encoded, err := encodeJSON(record)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	rel := proposalDir + "/" + hex.EncodeToString(sum[:]) + ".json"
	files, err := os.OpenRoot(root)
	if err != nil {
		return "", fmt.Errorf("open Workspace root for proposal ledger: %w", err)
	}
	defer files.Close()
	if err := ledgerWriteFile(files, rel, encoded); err != nil {
		return "", err
	}
	return rel, nil
}

// LoadProposalRecords reads the proposal ledger and returns the records in
// path order. The claim each record carries is returned as written: this
// package does not verify claims and the index does not grade them.
func LoadProposalRecords(root string) (ProposalIndex, error) {
	index := ProposalIndex{
		Schema:          "tei.reference.proposal-index/v0",
		Records:         []ProposalRecord{},
		Retention:       ProposalRetentionFacts(),
		RetentionPolicy: ProposalRetentionPolicyIndefinite,
	}
	files, err := os.OpenRoot(root)
	if err != nil {
		return index, fmt.Errorf("open Workspace root for proposal ledger: %w", err)
	}
	defer files.Close()
	entries, err := ledgerReadDir(files, proposalDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return index, nil
		}
		return index, err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		rel := proposalDir + "/" + name
		content, err := ledgerReadFile(files, rel)
		if err != nil {
			return index, err
		}
		sum := sha256.Sum256(content)
		if expected := hex.EncodeToString(sum[:]) + ".json"; name != expected {
			return index, fmt.Errorf(
				"proposal record %s: content hash does not match the file name: expected=%s actual=%s",
				rel, expected, name)
		}
		var record ProposalRecord
		if err := json.Unmarshal(content, &record); err != nil {
			return index, fmt.Errorf("proposal record %s is not readable: %w", rel, err)
		}
		if record.Schema != proposalRecordSchema {
			return index, fmt.Errorf("proposal record %s declares %q, want %q",
				rel, record.Schema, proposalRecordSchema)
		}
		record.Path = rel
		index.Records = append(index.Records, record)
	}
	return index, nil
}

// decodeMergeProposalDocument reads one saved merge proposal. It accepts both
// the CLI envelope (`result`) and the bare result, because a caller may have
// saved either; the choice is reported by what is found, not guessed.
func decodeMergeProposalDocument(raw []byte) (threeelement.MergeResult, error) {
	var envelope struct {
		Result *threeelement.MergeResult `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Result != nil &&
		envelope.Result.SchemaVersion != "" {
		return *envelope.Result, nil
	}
	var bare threeelement.MergeResult
	if err := json.Unmarshal(raw, &bare); err != nil {
		return threeelement.MergeResult{}, err
	}
	if bare.SchemaVersion == "" {
		return threeelement.MergeResult{}, errors.New("the file is neither a merge response nor a merge result")
	}
	return bare, nil
}

package sharedacceptance

import (
	"errors"
	"fmt"
	"strings"
)

// This file is the in-process entrance to the SAME Acceptance boundary the
// reference-shared-acceptance command runs. It adds no check of its own: each
// function calls the step the CLI calls (evaluate, buildReviewProjection,
// accept, recordDecision, loadDecisionRecords), so a Studio Host and the CLI
// cannot disagree about what Review or Accept means. An adapter that needs a
// stricter precondition (a Writer Grant, a selected Provider, a snapshot) checks
// it before calling here; it does not reimplement any step below.

// ModelRevision is the Shared Acceptance base revision of the Workspace as it
// is now; a candidate's baseModelRevision must name it.
func ModelRevision(root string) (string, error) {
	s, err := takeSnapshot(root)
	if err != nil {
		return "", err
	}
	return s.revision, nil
}

// ReviewResult is the Review Projection of one candidate together with the
// Preview it was built from. Fingerprint binds the projection; it is not a
// human approval, an authority, or a grant to write.
type ReviewResult struct {
	Preview    Preview
	Projection ReviewProjection
	Text       string
}

// Review evaluates the candidate exactly as `reference-shared-acceptance review`
// does and returns the projection. Nothing in the Workspace is written.
func Review(root string, candidate []byte) (ReviewResult, error) {
	ev, err := evaluate(root, candidate)
	if err != nil {
		return ReviewResult{}, err
	}
	projection := buildReviewProjection(ev)
	return ReviewResult{Preview: ev.preview, Projection: projection, Text: renderReviewProjection(projection)}, nil
}

// ErrReviewFingerprintRequired is returned by Accept when the caller did not
// name the Review Projection it confirmed.
var ErrReviewFingerprintRequired = errors.New("accept requires the review fingerprint that was confirmed")

// ErrReferenceBaseline is returned when the Workspace is the Gate B / Gate C
// reference baseline, which this entrance never changes.
var ErrReferenceBaseline = errors.New("reference/workspace is the fixed baseline; accept into a copy")

// Accept runs the Accept step of the CLI: the cooperative Source lock, the
// base-revision and Review-fingerprint checks, the write, the conformance
// reload with rollback, and (only for an accepted Decision) the
// content-addressed Decision record. A refused candidate returns its Decision
// with SourceChanged=false and no error.
//
// An error means the outcome could not be established. The caller must not
// resend the same candidate on an error; LookupDecision answers whether it was
// accepted.
func Accept(root string, candidate []byte, expectedReviewFingerprint string) (Decision, error) {
	if strings.TrimSpace(expectedReviewFingerprint) == "" {
		return Decision{}, ErrReviewFingerprintRequired
	}
	if isReferenceBaseline(root) {
		return Decision{}, ErrReferenceBaseline
	}
	decision, err := accept(root, candidate, acceptOptions{ExpectedReviewFingerprint: expectedReviewFingerprint})
	if err != nil {
		return decision, err
	}
	if decision.Decision == "accepted" {
		path, recordErr := recordDecision(root, decision)
		if recordErr != nil {
			// Same contract as the CLI: the Source decision stands; the missing
			// ledger is reported, never turned into a rollback or a success.
			decision.Warnings = append(decision.Warnings, Diagnostic{
				Code:    "DECISION_RECORD_FAILED",
				Message: fmt.Sprintf("the Source was accepted but the Decision record could not be stored: %v", recordErr),
			})
			return decision, nil
		}
		decision.RecordPath = path
	}
	return decision, nil
}

// LookupDecision answers, from the Workspace's own Decision ledger checked
// against the current Source, whether a candidate with this fingerprint was
// accepted. It is the result inquiry for an Accept whose outcome is unknown.
// found=false means no record of an accepted Decision exists, which is not
// proof that the Source is unchanged.
func LookupDecision(root, candidateFingerprint string) (record DecisionRecord, found bool, err error) {
	if strings.TrimSpace(candidateFingerprint) == "" {
		return DecisionRecord{}, false, errors.New("a candidate fingerprint is required")
	}
	index, err := loadDecisionRecords(root, nil)
	if err != nil {
		return DecisionRecord{}, false, err
	}
	for _, r := range index.Records {
		if r.Decision.CandidateFingerprint == candidateFingerprint && r.Decision.Decision == "accepted" {
			if found {
				return DecisionRecord{}, false, fmt.Errorf("candidate %s has more than one accepted Decision record", candidateFingerprint)
			}
			record, found = r, true
		}
	}
	return record, found, nil
}

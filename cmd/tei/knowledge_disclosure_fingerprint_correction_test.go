package main

import (
	"strings"
	"testing"

	"tei/internal/knowledgecontext"
	"tei/internal/sourceindex"
	"tei/internal/subject"
)

// The CLI JSON contract records that correcting the knowledge-context
// authority limit changes the `-disclose` fingerprint: the disclosure response
// copies `authorityLimits` and fingerprints the whole response, so a fingerprint
// taken before the correction cannot be reused after it.
//
// The expectation is read from the contract, not from this function. The two
// contexts here differ only in that one authority limit, and the second one is
// what the CLI compares against `-expected-disclosure-fingerprint`.
func TestAnAuthorityLimitCorrectionChangesTheDisclosureFingerprint(t *testing.T) {
	base := knowledgecontext.Context{
		Subject: subject.Subject{Kind: "semantic", ID: "organization.transfer_request"},
		Artifacts: []sourceindex.Artifact{{
			Path: "semantic/organization/transfer-request.tei.md", Fingerprint: "f",
		}},
		References: []sourceindex.Reference{{
			Subject:      subject.Subject{Kind: "semantic", ID: "organization.transfer_request"},
			ArtifactPath: "semantic/organization/transfer-request.tei.md",
		}},
		AuthorityLimits: []string{
			"derived-context-is-not-canonical-authority",
			"dependency-occurrences-are-retained-without-outcome-names",
		},
	}
	ctx := base
	corrected, err := knowledgecontext.BuildDisclosure(ctx, []string{"source"})
	if err != nil {
		t.Fatalf("the corrected disclosure did not build: %v", err)
	}

	before := base
	before.AuthorityLimits = []string{
		"derived-context-is-not-canonical-authority",
		// The wording the correction replaces: it claimed the trace rule also
		// applied here, which the context's own edge count contradicts.
		"edge-identity-is-from-relation-to-so-same-payload-outcomes-collapse",
	}
	stale, err := knowledgecontext.BuildDisclosure(before, []string{"source"})
	if err != nil {
		t.Fatalf("the pre-correction disclosure did not build: %v", err)
	}
	if stale.Fingerprint == corrected.Fingerprint {
		t.Fatal("changing an authority limit left the disclosure fingerprint the same")
	}
	if err := checkKnowledgeDisclosureFingerprint(corrected, stale.Fingerprint); err == nil {
		t.Fatal("a fingerprint taken before the correction was accepted after it")
	} else if !strings.Contains(err.Error(), "fingerprint mismatch") {
		t.Fatalf("the refusal does not name the mismatch: %v", err)
	}
	if err := checkKnowledgeDisclosureFingerprint(corrected, corrected.Fingerprint); err != nil {
		t.Fatalf("the current fingerprint was refused: %v", err)
	}
}

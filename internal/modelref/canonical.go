package modelref

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// This file holds the two ordering and identity definitions that graph
// algorithms and view projections must share with the existing trace, diff and
// impact reads. A second copy of either in a new package would be a second
// definition of "the same edge", which is exactly the disagreement the
// repository records about parallel edges (#6091) and duplicate bindings
// (#4024).

// CompareRefs orders two references by their separate components. An omitted
// scope sorts before any explicit scope so an unresolvable reference stays
// grouped with the subject it names rather than with an unrelated explicit
// scope.
func CompareRefs(a, b Ref) int {
	if a.Scope != b.Scope {
		return strings.Compare(a.Scope, b.Scope)
	}
	if a.Subject.Kind != b.Subject.Kind {
		return strings.Compare(a.Subject.Kind, b.Subject.Kind)
	}
	if a.Subject.ID != b.Subject.ID {
		return strings.Compare(a.Subject.ID, b.Subject.ID)
	}
	return strings.Compare(a.Version, b.Version)
}

// CompareEdges orders two edges deterministically: source, target, relation,
// then the canonical evidence. Evidence is compared through evidenceKey, which
// already treats it as an unordered set, so the same observations in a
// different order compare equal.
//
// Two edges that compare equal are the same declared reference here. Parallel
// edges that differ only in provenance do not compare equal, because the
// provenance is part of what the graph recorded; a caller that wants them
// collapsed must say so and report the collapse as a loss.
func CompareEdges(a, b Edge) int {
	if c := CompareKeys(a.From, b.From); c != 0 {
		return c
	}
	if c := CompareRefs(a.To, b.To); c != 0 {
		return c
	}
	if c := strings.Compare(a.Relation, b.Relation); c != 0 {
		return c
	}
	return strings.Compare(evidenceKey(a.Evidence), evidenceKey(b.Evidence))
}

// GraphFingerprint identifies the typed graph's nodes and edges independent of
// declaration order and evidence ordering. It is a digest of a candidate graph,
// not Acceptance evidence, not a signature, and not a revision of any Source.
// Two graphs that differ only in DisplayName or PhysicalName do not have the
// same fingerprint, because a rename is a change to what the graph says.
//
// The value is usable as a snapshot token for projections built from one graph.
// A projection must still record the rule policy fingerprint it applied;
// graph identity alone does not cover a different extension's edge rules.
func GraphFingerprint(graph Graph) (string, error) {
	raw, err := traceGraphSnapshotBytes(graph)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte("tei.modelref.graph/v0\n"), raw...))
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

// GraphFingerprintOf is GraphFingerprint for callers that already checked the
// error path once, or for tests. An unencodable graph yields the empty string
// rather than a digest that could be mistaken for a real one.
func GraphFingerprintOf(graph Graph) string {
	fingerprint, err := GraphFingerprint(graph)
	if err != nil {
		return ""
	}
	return fingerprint
}

// MarshalGraph is the canonical encoding used for a fingerprint. It exists so a
// caller that stores a projection can keep the exact bytes it hashed next to the
// digest, instead of hashing a re-encoded copy that may have different field
// order.
func MarshalGraph(graph Graph) ([]byte, error) {
	return traceGraphSnapshotBytes(graph)
}

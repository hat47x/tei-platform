package sharedacceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// This file runs the parallel-editing chain against the TEI project's own
// self-model (testdata/three-element/tei-self-model/model.json), which is a
// real (non-synthetic) three-element model with 50+ Data elements and 18
// Function elements. The purpose is to verify that the chain's machinery works
// on a realistic corpus, not only on hand-built fixtures.
//
// The self-model is loaded as the base. A synthetic edit adds one Data element
// in a NEW namespace (the acceptance boundary's add-data refuses
// NAMESPACE_ALREADY_EXISTS on an existing namespace, §4.3). The chain:
// merge → aggregate → resolve → map → review → accept.
//
// The test verifies that the chain's machinery scales to a realistic model:
// the merge records 3 versions of a model with many elements, the resolution
// applies the added identity, and the mapped candidate passes the acceptance
// boundary's normalization.

// selfModelPath returns the path to the TEI self-model from the
// sharedacceptance package's working directory.
func selfModelPath(t *testing.T) string {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "three-element", "tei-self-model", "model.json")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("the self-model is not available: %v", err)
	}
	return path
}

// loadSelfModelAsBase reads the self-model and returns it as the base.
func loadSelfModelAsBase(t *testing.T) threeelement.ThreeElementModel {
	t.Helper()
	raw, err := os.ReadFile(selfModelPath(t))
	if err != nil {
		t.Fatal(err)
	}
	model, err := threeelement.DecodeModel(raw)
	if err != nil {
		t.Fatalf("self-model is not a readable three-element model: %v", err)
	}
	return model
}

// The self-model is large enough that the merge records 3 versions of a
// realistic model, and the diff finds the added element.
func TestSelfModelChainMergeRecordsVersionsAndFindsTheAddedElement(t *testing.T) {
	base := loadSelfModelAsBase(t)
	if len(base.DataElements) < 40 {
		t.Fatalf("the self-model has %d Data elements, want 40+ for a realistic corpus", len(base.DataElements))
	}

	// A synthetic edit adds one Data element in a new namespace.
	line := threeelement.DataElement{
		ID:   "test_chain.probe_element",
		Name: "ProbeElement",
		Attributes: []threeelement.DataAttribute{{
			ID:   "test_chain.probe_element.probe_id",
			Name: "ProbeID",
			Type: "std.identifier",
		}},
	}
	ours := base
	ours.DataElements = append(append([]threeelement.DataElement(nil), base.DataElements...), line)
	theirs := base

	merge := threeelement.MergeModels(base, ours, theirs)
	if merge.Status != threeelement.MergeStatusClean {
		t.Fatalf("merge status = %q, want clean", merge.Status)
	}
	if len(merge.Revisions) != 3 {
		t.Fatalf("revisions = %d, want 3", len(merge.Revisions))
	}
	// The base fingerprint is the self-model's fingerprint.
	if merge.Revisions[0].Fingerprint != threeelement.ModelFingerprint(base) {
		t.Fatal("the recorded base fingerprint is not the self-model's fingerprint")
	}

	// The diff between base and resolved finds exactly the added element.
	aggregation, err := threeelement.AggregateReviews(merge, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolution, err := threeelement.ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, applied := range resolution.Applied {
		_ = applied
	}
	// The clean merge has no conflicts, so applied is empty but the resolved
	// model carries the added element.
	for _, element := range resolution.Resolved.DataElements {
		if element.ID == "test_chain.probe_element" {
			found = true
		}
	}
	if !found {
		t.Fatal("the resolved model lost the added element")
	}
}

// The self-model chain maps to a candidate that passes the acceptance
// boundary's normalization, proving the mapping works on a realistic model.
func TestSelfModelChainMapsToANormalizableCandidate(t *testing.T) {
	base := loadSelfModelAsBase(t)

	// A synthetic edit adds one Data element in a new namespace with
	// canonical identifier structure.
	line := threeelement.DataElement{
		ID:   "test_chain.probe_element",
		Name: "ProbeElement",
		Attributes: []threeelement.DataAttribute{{
			ID:   "test_chain.probe_element.probe_id",
			Name: "ProbeID",
			Type: "std.identifier",
		}},
	}
	ours := base
	ours.DataElements = append(append([]threeelement.DataElement(nil), base.DataElements...), line)
	theirs := base

	merge := threeelement.MergeModels(base, ours, theirs)
	aggregation, err := threeelement.AggregateReviews(merge, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolution, err := threeelement.ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatal(err)
	}

	decl := ResolutionDeclaration{
		ID:                "cand-self-model-chain",
		Intent:            "自己記述モデルでの全連鎖の実測",
		WorkspaceRevision: "sha256:" + strings.Repeat("a", 64),
		BaseFingerprint:   threeelement.ModelFingerprint(base),
		Namespace:         "test_chain",
		Placements: map[string]string{
			"test_chain.probe_element": "semantic/test_chain/probe_element.tei",
		},
		Origin: Origin{Kind: "cli", Actor: "reviewer-a"},
	}

	candidate, inexpressible, err := MapResolutionToCandidate(
		decl, merge, aggregation, resolution, base, resolution.Resolved)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if len(inexpressible) != 0 {
		t.Fatalf("inexpressible = %+v, want none", inexpressible)
	}
	if len(candidate.Delta) != 1 || candidate.Delta[0].Op != opAddData {
		t.Fatalf("delta = %+v, want one add-data", candidate.Delta)
	}
	// The produced candidate passes the boundary's own normalization on a
	// realistic model.
	if _, _, err := normalizeCandidate(candidate); err != nil {
		t.Errorf("the mapped candidate does not pass normalization: %v", err)
	}
	// The evidence artifact carries the self-model's fingerprint as the base.
	if len(candidate.Evidence) != 1 || candidate.Evidence[0].Artifact == nil {
		t.Fatal("evidence = nil")
	}
	decoded, err := decodeReviewResolutionArtifact(candidate.Evidence[0].Artifact.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Revisions[0].Fingerprint != threeelement.ModelFingerprint(base) {
		t.Fatal("the artifact's base fingerprint is not the self-model's fingerprint")
	}
}

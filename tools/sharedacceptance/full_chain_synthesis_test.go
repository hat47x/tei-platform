package sharedacceptance

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// This file runs the FULL parallel-editing chain in one scenario. The
// three-element side (merge → aggregate → resolve) uses the Go functions the
// `tei three-element` CLI dispatches to -- that CLI is a separate main package,
// so a test in this package cannot drive it. Every acceptance-side step
// (map-resolution → review → accept → decisions) goes through this package's CLI
// entry (runCLI), which is the path a human or AI caller takes.
//
// The point of the test is that the chain closes with the commands the
// documentation names, and that the fingerprint handed from `review` to `accept`
// is the one `accept` actually checks.
//
// The added Data uses a NEW namespace (sales_lines) because the acceptance
// boundary's add-data refuses NAMESPACE_ALREADY_EXISTS on an existing
// namespace (§4.3 of the parallel-editing design).

// fullChainModel builds a three-element model with the given data elements.
func fullChainModel(data ...threeelement.DataElement) threeelement.ThreeElementModel {
	model := threeelement.NewThreeElementModel("full-chain-probe", "Full chain probe")
	model.DataElements = data
	model.Diagnostics = nil
	model.AuthorityLimits = nil
	return model
}

// The full chain: merge → aggregate → resolve → map-resolution → review →
// accept → decisions, in one scenario.
func TestFullChainMergeToAcceptance(t *testing.T) {
	root := scratchWorkspace(t)
	inputsDir := t.TempDir()

	// === Three-element side (Go APIs) ===

	base := fullChainModel(mappingData("sales.order", "Order"))
	line := mappingData("sales_lines.order_line", "OrderLine",
		mappingAttribute("sales_lines.order_line.order_id", "OrderID", "std.identifier"))
	ours := fullChainModel(mappingData("sales.order", "Order"), line)
	theirs := fullChainModel(mappingData("sales.order", "Order"))

	merge := threeelement.MergeModels(base, ours, theirs)
	if merge.Status != threeelement.MergeStatusClean {
		t.Fatalf("merge status = %q, want clean", merge.Status)
	}
	if len(merge.Revisions) != 3 {
		t.Fatalf("revisions = %d, want 3", len(merge.Revisions))
	}

	aggregation, err := threeelement.AggregateReviews(merge, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolution, err := threeelement.ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatal(err)
	}

	// === Acceptance side (CLI) ===

	// Write the inputs map-resolution needs.
	writeJSON := func(name string, value any) string {
		raw, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(inputsDir, name)
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	proposalPath := writeJSON("proposal.json", merge)
	aggregationPath := writeJSON("aggregation.json", aggregation)
	resolutionPath := writeJSON("resolution.json", resolution)
	basePath := writeJSON("base.json", base)

	decl := ResolutionDeclaration{
		ID:                "cand-full-chain",
		Intent:            "全連鎖の合成試験",
		WorkspaceRevision: revisionOfDir(t, root),
		BaseFingerprint:   threeelement.ModelFingerprint(base),
		Namespace:         "sales_lines",
		Placements: map[string]string{
			"sales_lines.order_line": "semantic/sales_lines/order_line.tei",
		},
		Origin: Origin{Kind: "cli", Actor: "reviewer-a"},
	}
	declPath := writeJSON("declaration.json", decl)

	// map-resolution: the bridge between the three-element side and the
	// acceptance side.
	var mapOut bytes.Buffer
	mapCode := runCLI([]string{"map-resolution",
		"-workspace", root,
		"-declaration", declPath,
		"-merge-proposal", proposalPath,
		"-aggregation", aggregationPath,
		"-resolution", resolutionPath,
		"-base-model", basePath,
	}, &mapOut, &bytes.Buffer{})
	if mapCode != 0 {
		t.Fatalf("map-resolution code=%d out=%s", mapCode, mapOut.String())
	}
	candidatePath := filepath.Join(inputsDir, "candidate.json")
	if err := os.WriteFile(candidatePath, mapOut.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	var mappedCandidate Candidate
	if err := json.Unmarshal(mapOut.Bytes(), &mappedCandidate); err != nil {
		t.Fatalf("map-resolution decode: %v", err)
	}
	if len(mappedCandidate.Delta) == 0 {
		t.Fatal("the mapped candidate has no delta")
	}

	// review: the boundary evaluates the mapped candidate.
	reviewFingerprint := reviewFingerprintViaCLI(t, root, candidatePath)

	// accept: the documented CLI command, not the Go API. This is the step that
	// proves the chain is drivable from the CLI a caller is told to use: the
	// fingerprint comes from `review`, and the candidate comes from
	// `map-resolution` through a file.
	var acceptOut, acceptErr bytes.Buffer
	acceptCode := runCLI([]string{"accept",
		"-workspace", root,
		"-candidate", candidatePath,
		"-expected-review-fingerprint", reviewFingerprint,
	}, &acceptOut, &acceptErr)
	if acceptCode != 0 {
		t.Fatalf("accept code=%d err=%s out=%s", acceptCode, acceptErr.String(), acceptOut.String())
	}
	var decision Decision
	if err := json.Unmarshal(acceptOut.Bytes(), &decision); err != nil {
		t.Fatalf("accept decode: %v: %s", err, acceptOut.String())
	}
	if decision.Decision != "accepted" {
		t.Fatalf("decision = %q, want accepted: refusals=%+v", decision.Decision, decision.Refusals)
	}
	if !decision.SourceChanged {
		t.Fatal("the accepted candidate changed no Source")
	}

	// decisions: the documented CLI command, not the Go API.
	var decisionsOut, decisionsErr bytes.Buffer
	decisionsCode := runCLI([]string{"decisions", "-workspace", root}, &decisionsOut, &decisionsErr)
	if decisionsCode != 0 {
		t.Fatalf("decisions code=%d err=%s", decisionsCode, decisionsErr.String())
	}
	var decisionIndex DecisionIndex
	if err := json.Unmarshal(decisionsOut.Bytes(), &decisionIndex); err != nil {
		t.Fatalf("decisions decode: %v: %s", err, decisionsOut.String())
	}
	found := false
	for _, record := range decisionIndex.Records {
		if record.Decision.Decision == "accepted" && record.Decision.CandidateID == "cand-full-chain" {
			found = true
		}
	}
	if !found {
		t.Fatal("the accepted candidate left no Decision record")
	}
}

// An open conflict stops the chain before map-resolution: the resolution has
// no candidate to map, so nothing reaches the acceptance entrance.
func TestFullChainOpenConflictStopsBeforeAcceptance(t *testing.T) {
	base := fullChainModel(mappingData("sales.order", "Order"))
	ours := fullChainModel(mappingData("sales.order", "Order (ours)"))
	theirs := fullChainModel(mappingData("sales.order", "Order (theirs)"))

	merge := threeelement.MergeModels(base, ours, theirs)
	if merge.Status != threeelement.MergeStatusConflicted {
		t.Fatalf("status = %q, want conflicted", merge.Status)
	}
	aggregation, err := threeelement.AggregateReviews(merge, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolution, err := threeelement.ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatal(err)
	}

	// No reviews were given, so the conflict stays open. The resolution has
	// no applied identities, and the resolved model omits the conflicted one.
	if len(resolution.Applied) != 0 {
		t.Fatalf("applied = %+v, want none", resolution.Applied)
	}
	if len(resolution.Unresolved) != 1 {
		t.Fatalf("unresolved = %+v, want 1", resolution.Unresolved)
	}

	// The mapping would refuse: base has the conflicted identity, resolved does
	// not, so the diff sees a Data removal (no operation).
	decl := ResolutionDeclaration{
		ID:                "cand-blocked",
		Intent:            "未解決競合で止まる",
		WorkspaceRevision: revisionOfDir(t, scratchWorkspace(t)),
		BaseFingerprint:   threeelement.ModelFingerprint(base),
		Namespace:         "sales",
		Placements:        map[string]string{},
		Origin:            Origin{Kind: "cli", Actor: "reviewer-a"},
	}
	candidate, inexpressible, err := MapResolutionToCandidate(
		decl, merge, aggregation, resolution, base, resolution.Resolved)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if candidate.ID != "" {
		t.Fatal("a partial candidate was built despite the open conflict")
	}
	if len(inexpressible) == 0 {
		t.Fatal("no inexpressible reason was returned")
	}
}

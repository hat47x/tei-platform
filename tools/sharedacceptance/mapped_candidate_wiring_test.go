package sharedacceptance

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// This file is the #8037 wiring test: it proves that a candidate the mapping
// produced (MapResolutionToCandidate, #7970) passes the EXISTING acceptance
// boundary's review → accept → decisions steps unchanged. No new check is
// added to the boundary -- the point is that the mapping's output is already
// in the shape the boundary reads.
//
// A real design constraint surfaced during this test: the acceptance boundary's
// add-data operation refuses NAMESPACE_ALREADY_EXISTS when the namespace
// already exists in the Workspace. The fixture therefore uses a NEW namespace
// (sales_lines) for the added Data. A resolution that adds a Data element to an
// EXISTING namespace is refused by the boundary's own rule -- this is a limit
// on what the mapping can produce, not a bug in the mapping.
//
// What the test shows:
//
//   - the mapped candidate passes review (reviewFingerprint is returned) and
//     accept (Decision accepted, Source changed);
//   - a second concurrent writer is refused with SOURCE_ACCEPT_BUSY while the
//     cooperative lock is held (§4.1's boundary holds for mapped candidates);
//   - a resolution with an open conflict produces no candidate at all (§4.3's
//     decision ①), so nothing reaches the acceptance entrance.
//
// What it does NOT show:
//
//   - #4558's authority question (decision-time authority is unresolved) is
//     not solved here; the boundary reports it as it always has.
//   - The mapped candidate's add-data operation needs a placement path that
//     the declaration names; the fixture declares one pointing into the
//     scratch workspace's semantic layout.

// mappingWiringFixture builds a three-element chain whose resolved model adds
// one data element, and maps it to a candidate under a declared correspondence.
func mappingWiringFixture(t *testing.T, root string) (candidateData []byte, declaration ResolutionDeclaration) {
	t.Helper()
	base := mappingModel(mappingData("sales.order", "Order"))
	line := mappingData("sales_lines.order_line", "OrderLine",
		mappingAttribute("sales_lines.order_line.order_id", "OrderID", "std.identifier"))
	ours := mappingModel(mappingData("sales.order", "Order"), line)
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
		ID:                "cand-mapped-order-line",
		Intent:            "合意したレビューで追加したDataを受理入力へ写す",
		WorkspaceRevision: revisionOfDir(t, root),
		BaseFingerprint:   threeelement.ModelFingerprint(base),
		Namespace:         "sales_lines",
		Placements: map[string]string{
			"sales_lines.order_line": "semantic/sales_lines/order_line.tei",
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
	data, err := json.Marshal(candidate)
	if err != nil {
		t.Fatal(err)
	}
	return data, decl
}

// The mapped candidate passes the EXISTING review → accept flow unchanged.
func TestMappedCandidatePassesTheExistingReviewAndAccept(t *testing.T) {
	root := scratchWorkspace(t)
	candidateData, _ := mappingWiringFixture(t, root)
	candidatePath := filepath.Join(t.TempDir(), "candidate.json")
	if err := os.WriteFile(candidatePath, candidateData, 0o644); err != nil {
		t.Fatal(err)
	}

	// Review evaluates the mapped candidate against the Workspace. The
	// add-data operation creates a new semantic file, so the A-stage projection
	// marks items for human confirmation (review exits 1) — but the
	// reviewFingerprint is still returned, and accept evaluates independently.
	var stdout, stderr bytes.Buffer
	runCLI(
		[]string{"review", "-workspace", root, "-candidate", candidatePath, "-format", "json"},
		&stdout, &stderr)
	var review ReviewProjection
	if err := json.Unmarshal(stdout.Bytes(), &review); err != nil {
		t.Fatalf("review JSONを読めません: %v: %s", err, stdout.String())
	}
	if review.ReviewFingerprint == "" {
		t.Fatal("review returned no reviewFingerprint even at exit 1")
	}

	// Accept evaluates independently of the review exit code.
	decision, err := Accept(root, candidateData, review.ReviewFingerprint)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if decision.Decision != "accepted" {
		t.Fatalf("decision = %q, want accepted: refusals=%+v stale=%+v", decision.Decision, decision.Refusals, decision.Stale)
	}
	if !decision.SourceChanged {
		t.Fatal("the accepted mapped candidate changed no Source")
	}

	// The accepted Decision is reachable from the ledger, as for any candidate.
	index, err := loadDecisionRecords(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, record := range index.Records {
		if record.Decision.Decision == "accepted" && record.Decision.CandidateID == "cand-mapped-order-line" {
			found = true
		}
	}
	if !found {
		t.Fatal("the accepted mapped candidate left no Decision record")
	}
}

// A second writer that arrives while the cooperative lock is held is refused,
// even when its candidate was produced by the mapping (§4.1's boundary holds).
func TestMappedCandidateSecondWriterIsRefusedWhileTheLockIsHeld(t *testing.T) {
	root := scratchWorkspace(t)
	before := revisionOfDir(t, root)
	candidateData, _ := mappingWiringFixture(t, root)

	files, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	guard, err := acquireSourceAcceptLock(files)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := accept(root, candidateData, acceptOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if decision.Decision != "refused" || decision.SourceChanged ||
		!hasCode(refusalCodes(decision), "SOURCE_ACCEPT_BUSY") {
		t.Fatalf("the mapped candidate bypassed the lock: %+v", decision)
	}
	if actual := revisionOfDir(t, root); actual != before {
		t.Fatalf("the refused mapped write changed the Source: %s != %s", actual, before)
	}
	if err := guard.release(); err != nil {
		t.Fatal(err)
	}
}

// A resolution with an open conflict produces no candidate (decision ①), so
// nothing reaches the acceptance entrance: the test proves the absence, not an
// empty candidate.
func TestResolutionWithAnOpenConflictProducesNoCandidate(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(mappingData("sales.order", "Order (ours)"))
	theirs := mappingModel(mappingData("sales.order", "Order (theirs)"))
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
		ID:                "cand-open-conflict",
		Intent:            "未解決競合のある解決は写らない",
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
		t.Fatalf("a partial candidate was built for an open conflict: %+v", candidate)
	}
	if len(inexpressible) == 0 {
		t.Fatal("the open conflict produced no inexpressible reason")
	}
	// The removal reason is the one that blocks: Data removal has no operation
	// in the acceptance boundary's closed vocabulary.
	found := false
	for _, entry := range inexpressible {
		if entry.Reason == InexpressibleReasonDataRemoval {
			found = true
		}
	}
	if !found {
		t.Fatalf("inexpressible = %+v, want the data-removal reason", inexpressible)
	}
}

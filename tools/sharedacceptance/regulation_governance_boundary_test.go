package sharedacceptance

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// This file measures the boundary between the parallel-editing chain and the
// regulation-governance / operational-procedure themes another workstream is
// building (#8017〜#8020, #8125, #7965).
//
// The measurement has two halves:
//
//   - what the regulation-governance example Workspace actually declares
//     (semantic Data elements in the `governance` namespace);
//   - what the three-element analysis model can carry, and therefore what the
//     resolution→acceptance mapping can ever express.
//
// The gap the tests pin: the Workspace declares declaration kinds
// (capability / effect-rule / validation / persistence) that the three-element
// model has no field for, and the mapping's Delta vocabulary has no operation
// for them. A regulation change that edits those declarations therefore cannot
// reach the acceptance boundary through this chain at all -- not "is refused at
// the end", but "has no representation to start from".
//
// The expectations are written by hand: the expected Workspace data IDs and the
// expected model fields are literals, not derived from the code that produced
// them.

// repositoryRootFromTest resolves the repository root from this test file's
// location (tools/sharedacceptance).
func repositoryRootFromTest(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve the test source path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// The regulation-governance Workspace declares six governance semantic Data
// elements. The expectation is a hand-written list.
func TestRegulationWorkspaceDeclaresGovernanceSemanticData(t *testing.T) {
	root := repositoryRootFromTest(t)
	path := filepath.Join(root, "examples", "regulation-governance", "semantic", "governance", "regulations.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("the regulation-governance example is not available: %v", err)
	}
	text := string(raw)

	if !strings.Contains(text, "namespace governance") {
		t.Fatalf("%s does not declare the governance namespace", path)
	}

	// Each entry: the symbol the file declares as `data <Symbol> {`, and the
	// canonical ID the three-element model would address it by.
	want := []struct {
		symbol string
		id     string
	}{
		{"Regulation", "governance.regulation"},
		{"Clause", "governance.clause"},
		{"Control", "governance.control"},
		{"Exception", "governance.exception"},
		{"Approval", "governance.approval"},
		{"Binding", "governance.binding"},
	}
	for _, entry := range want {
		if !strings.Contains(text, "data "+entry.symbol+" {") {
			t.Errorf("the Workspace does not declare data %s", entry.symbol)
			continue
		}
		segment, err := segmentOf(entry.symbol)
		if err != nil {
			t.Errorf("data %s: %v", entry.symbol, err)
			continue
		}
		if got := "governance." + segment; got != entry.id {
			t.Errorf("data %s derives id %s, want %s", entry.symbol, got, entry.id)
		}
	}

	// The declaration kinds this chain has no representation for. They are the
	// reason a regulation change cannot enter the Delta vocabulary. They are
	// declared across the Workspace, not only in this file.
	for _, kind := range []string{"capability ", "effect-rule ", "validation ", "persist "} {
		if !workspaceDeclares(t, filepath.Join(root, "examples", "regulation-governance"), kind) {
			t.Errorf("the Workspace declares no %q; the recorded gap assumes it does", strings.TrimSpace(kind))
		}
	}
}

// workspaceDeclares reports whether any .tei file under dir contains needle.
func workspaceDeclares(t *testing.T, dir, needle string) bool {
	t.Helper()
	found := false
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".tei") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), needle) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return found
}

// The three-element model carries Data, Function, Business, CrossReference and
// CRUD. It does not carry capability, effect-rule, validation or persistence
// declarations, so a change to those has no representation in the model the
// parallel-editing chain merges.
func TestThreeElementModelCarriesNoRegulationDeclarationKinds(t *testing.T) {
	probe := threeelement.NewThreeElementModel("boundary-probe", "Boundary probe")
	// Set the optional field too, so the expectation covers every field a model
	// can carry rather than only the ones this fixture happens to set.
	probe.Description = "boundary probe"
	raw, err := json.Marshal(probe)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(fields))
	for name := range fields {
		got = append(got, name)
	}
	sort.Strings(got)

	// Hand-written expectation: the model's top-level field set.
	want := []string{
		"authorityLimits", "businessElements", "dataElements", "description",
		"effect", "functionElements", "modelFingerprint", "modelId", "name",
		"schemaVersion",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("the model's top-level fields changed:\n got: %v\nwant: %v\n"+
			"If a field carrying capabilities/effect-rules/validations/persistence was "+
			"added, the parallel-editing Delta vocabulary must be extended deliberately "+
			"and this expectation updated with the decision.", got, want)
	}
}

// A regulation-shaped change to an EXISTING governance Data element (here: one
// added attribute on governance.exception) has no operation, so the mapping
// refuses the whole candidate with the attribute reason. This is the shape most
// regulation edits take -- amend what a clause must carry -- and it cannot be
// carried.
func TestChangedGovernanceDataIsInexpressible(t *testing.T) {
	base := mappingModel(
		mappingData("governance.exception", "Exception",
			mappingAttribute("governance.exception.exception_id", "ExceptionID", "std.identifier"),
			mappingAttribute("governance.exception.valid_to", "ValidTo", "std.date"),
		),
	)
	resolved := mappingModel(
		mappingData("governance.exception", "Exception",
			mappingAttribute("governance.exception.exception_id", "ExceptionID", "std.identifier"),
			mappingAttribute("governance.exception.valid_to", "ValidTo", "std.date"),
			mappingAttribute("governance.exception.approver_role", "ApproverRole", "std.identifier"),
		),
	)
	decl := ResolutionDeclaration{
		ID:                "cand-governance-change",
		Intent:            "規程の条項項目を足す",
		WorkspaceRevision: "sha256:" + strings.Repeat("c", 64),
		BaseFingerprint:   threeelement.ModelFingerprint(base),
		Namespace:         "governance",
		Placements:        map[string]string{},
		Origin:            Origin{Kind: "cli", Actor: "reviewer-a"},
	}

	candidate, inexpressible, err := mapWithResolvedModel(t, decl, base, resolved)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if candidate.ID != "" {
		t.Fatalf("a candidate was built for an inexpressible regulation change: %+v", candidate)
	}
	if len(inexpressible) != 1 ||
		inexpressible[0].ID != "governance.exception" ||
		inexpressible[0].Reason != InexpressibleReasonAttributeDiff {
		t.Fatalf("inexpressible = %+v, want the attribute reason on governance.exception", inexpressible)
	}
}

// The mapping is namespace-agnostic: it builds add-data for a Data in an
// EXISTING namespace because it does not read the Workspace. The acceptance
// boundary then refuses it with NAMESPACE_ALREADY_EXISTS. Pinning both layers
// keeps the responsibility where it belongs -- and shows that adding a new
// regulation data element to the existing `governance` namespace cannot be
// accepted by this chain today.
func TestAddedDataInAnExistingNamespaceIsRefusedByTheAcceptanceBoundary(t *testing.T) {
	root := scratchWorkspace(t)

	// First addition: a NEW namespace, accepted normally.
	first := mapAddedDataCandidate(t, root, "governance_policy", "Policy", "governance_policy.policy", "PolicyID", "policy_id")
	acceptCandidate(t, root, first)

	// Second addition: the SAME namespace now exists in the Workspace, so the
	// boundary refuses it. The mapping still produced a candidate -- it cannot
	// know about the Workspace.
	second := mapAddedDataCandidate(t, root, "governance_policy", "PolicyAmendment", "governance_policy.policy_amendment", "PolicyAmendmentID", "policy_amendment_id")
	decision, err := acceptCandidateWithoutFatal(t, root, second)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if decision.Decision != "refused" || decision.SourceChanged {
		t.Fatalf("the second addition was not refused: %+v", decision)
	}
	found := false
	for _, code := range refusalCodes(decision) {
		if code == "NAMESPACE_ALREADY_EXISTS" {
			found = true
		}
	}
	if !found {
		t.Fatalf("refusals = %v, want NAMESPACE_ALREADY_EXISTS: the mapping cannot know the namespace exists",
			refusalCodes(decision))
	}
}

// mapWithResolvedModel runs the merge/aggregate/resolve chain so that the
// mapping sees a real resolution whose Resolved model is the given one. The
// base is also the third side, so the merge is clean and the resolved model is
// exactly `resolved`.
func mapWithResolvedModel(
	t *testing.T, decl ResolutionDeclaration, base, resolved threeelement.ThreeElementModel,
) (Candidate, []InexpressibleDiff, error) {
	t.Helper()
	merge := threeelement.MergeModels(base, resolved, base)
	aggregation, err := threeelement.AggregateReviews(merge, nil)
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	resolution, err := threeelement.ResolveReviews(merge, resolved, base, aggregation)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	return MapResolutionToCandidate(decl, merge, aggregation, resolution, base, resolution.Resolved)
}

// mapAddedDataCandidate builds a mapped candidate that adds one Data element
// with one identifier attribute in the given namespace.
func mapAddedDataCandidate(t *testing.T, root, namespace, symbol, id, attributeSymbol, attributeSegment string) []byte {
	t.Helper()
	base := mappingModel()
	added := mappingData(id, symbol,
		mappingAttribute(id+"."+attributeSegment, attributeSymbol, "std.identifier"))
	resolved := mappingModel(added)
	decl := ResolutionDeclaration{
		ID:                "cand-add-" + lastIDSegment(id),
		Intent:            "規程のdataを足す",
		WorkspaceRevision: revisionOfDir(t, root),
		BaseFingerprint:   threeelement.ModelFingerprint(base),
		Namespace:         namespace,
		Placements: map[string]string{
			id: "semantic/" + namespace + "/" + lastIDSegment(id) + ".tei",
		},
		Origin: Origin{Kind: "cli", Actor: "reviewer-a"},
	}
	candidate, inexpressible, err := mapWithResolvedModel(t, decl, base, resolved)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if len(inexpressible) != 0 {
		t.Fatalf("inexpressible = %+v, want none", inexpressible)
	}
	raw, err := json.Marshal(candidate)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// reviewFingerprintEvenWhenReviewRefuses runs `review` and returns the
// fingerprint it published. The add-data projection marks items for human
// confirmation, so review exits 1 while still returning a fingerprint; accept
// evaluates independently.
func reviewFingerprintEvenWhenReviewRefuses(t *testing.T, root string, candidate []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "candidate.json")
	if err := os.WriteFile(path, candidate, 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	runCLI([]string{"review", "-workspace", root, "-candidate", path, "-format", "json"}, &stdout, &stderr)
	var review ReviewProjection
	if err := json.Unmarshal(stdout.Bytes(), &review); err != nil {
		t.Fatalf("review JSON: %v: %s", err, stdout.String())
	}
	if review.ReviewFingerprint == "" {
		t.Fatalf("review returned no reviewFingerprint: %s", stderr.String())
	}
	return review.ReviewFingerprint
}

// acceptCandidate accepts a mapped candidate and requires success.
func acceptCandidate(t *testing.T, root string, candidate []byte) Decision {
	t.Helper()
	decision, err := acceptCandidateWithoutFatal(t, root, candidate)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if decision.Decision != "accepted" {
		t.Fatalf("decision = %q, want accepted: refusals=%+v", decision.Decision, decision.Refusals)
	}
	return decision
}

// acceptCandidateWithoutFatal accepts a mapped candidate and returns the
// decision, refused or not.
func acceptCandidateWithoutFatal(t *testing.T, root string, candidate []byte) (Decision, error) {
	t.Helper()
	fingerprint := reviewFingerprintEvenWhenReviewRefuses(t, root, candidate)
	return Accept(root, candidate, fingerprint)
}

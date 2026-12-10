package sharedacceptance

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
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
// (capability / effect-rule / rule / persist) that the three-element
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
	// reason a regulation change cannot enter the Delta vocabulary. Each is
	// matched by a line-initial pattern over BOTH *.tei and *.tei.md: the
	// Workspace's validation rules are `rule` blocks in a .tei.md, and a
	// substring scan would wrongly satisfy `rule` from `uses validation` in an
	// application file (the 2026-12-10 review of this test found exactly that).
	for _, kind := range []struct {
		keyword string
		pattern string
	}{
		{"capability", `^\s*capability\s`},
		{"effect-rule", `^\s*effect-rule\s`},
		{"rule", `^\s*rule\s`},
		{"persist", `^\s*persist\s`},
	} {
		if !workspaceDeclaresKind(t, filepath.Join(root, "examples", "regulation-governance"), kind.pattern) {
			t.Errorf("the Workspace declares no %q; the recorded gap assumes it does", kind.keyword)
		}
	}
}

// workspaceDeclaresKind reports whether any tracked declaration file (*.tei or
// *.tei.md) under dir carries a line matching pattern. Line-initial matching is
// what keeps a usage (`uses validation ...`) from standing in for a
// declaration (`rule ...:`).
func workspaceDeclaresKind(t *testing.T, dir, pattern string) bool {
	t.Helper()
	re, err := regexp.Compile(pattern)
	if err != nil {
		t.Fatalf("pattern %q: %v", pattern, err)
	}
	found := false
	err = filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".tei") && !strings.HasSuffix(name, ".tei.md") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if re.MatchString(line) {
				found = true
				return filepath.SkipAll
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return found
}

// The `rule` expectation is what the 2026-12-10 review found the earlier
// substring scan missed: a full copy of the Workspace with every `rule` line
// removed must FAIL the `rule` check, and `uses validation ...` in an
// application file must not stand in for the declarations. The copy carries the
// whole Workspace, so a substring scan would still find `uses validation` and
// wrongly pass -- this test observes the failure instead of assuming it.
func TestRuleExpectationFailsWhenEveryRuleLineIsRemoved(t *testing.T) {
	root := repositoryRootFromTest(t)
	workspace := filepath.Join(root, "examples", "regulation-governance")
	rulesRel := filepath.Join("semantic", "governance", "governance-rules.tei.md")
	raw, err := os.ReadFile(filepath.Join(workspace, rulesRel))
	if err != nil {
		t.Skipf("the regulation-governance example is not available: %v", err)
	}

	// Full scratch copy of the Workspace.
	scratch := t.TempDir()
	err = filepath.WalkDir(workspace, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(workspace, path)
		if err != nil {
			return err
		}
		target := filepath.Join(scratch, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}

	// Strip every `rule` line from the copy.
	stripped := regexp.MustCompile(`(?m)^\s*rule\s[^\n]*\n?`).ReplaceAllString(string(raw), "")
	if stripped == string(raw) {
		t.Fatal("the rules file carried no rule lines to strip; the fixture drifted")
	}
	if err := os.WriteFile(filepath.Join(scratch, rulesRel), []byte(stripped), 0o644); err != nil {
		t.Fatal(err)
	}

	// The whole-Workspace copy, rules gone, must fail the `rule` check. A
	// substring scan would pass here: `uses validation` survives in the
	// application files.
	if workspaceDeclaresKind(t, scratch, `^\s*rule\s`) {
		t.Fatal("the rule check still passes after every rule line was removed from the Workspace copy")
	}
	// The other kinds are untouched by the strip and still found in the copy.
	for _, kind := range []struct {
		keyword string
		pattern string
	}{
		{"capability", `^\s*capability\s`},
		{"effect-rule", `^\s*effect-rule\s`},
		{"persist", `^\s*persist\s`},
	} {
		if !workspaceDeclaresKind(t, scratch, kind.pattern) {
			t.Errorf("the strip removed %q declarations, which it must not", kind.keyword)
		}
	}
	// The real Workspace still declares rule: the strip is local to the scratch.
	if !workspaceDeclaresKind(t, workspace, `^\s*rule\s`) {
		t.Fatal("the real Workspace lost its rule declarations")
	}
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
			"If a field carrying capabilities/effect-rules/rules/persistence was "+
			"added, the parallel-editing Delta vocabulary must be extended deliberately "+
			"and this expectation updated with the decision.", got, want)
	}
}

// A regulation-shaped change to an EXISTING governance Data element has no
// operation, so the mapping refuses the whole candidate with the attribute
// reason. This is the shape most regulation edits take -- amend what a clause
// must carry -- and it cannot be carried.
//
// The base is parsed from the Workspace's own declaration of `data Exception`
// (not hand-built), and the added attribute (`revokeReason`) is one the
// Workspace does NOT declare, so the scenario is a regulation change that could
// actually be proposed. The 2026-12-10 review found the earlier version added
// `approver_role`, which the Workspace already declares -- that example could
// not occur.
func TestChangedGovernanceDataIsInexpressible(t *testing.T) {
	base := mappingModel(workspaceExceptionData(t))
	if len(base.DataElements) != 1 {
		t.Fatalf("the parsed Workspace gave %d data elements, want the Exception block", len(base.DataElements))
	}
	for _, attr := range base.DataElements[0].Attributes {
		if attr.Name == "RevokeReason" {
			t.Fatalf("revokeReason already exists in the Workspace's Exception declaration; pick an attribute that does not")
		}
	}
	resolved := mappingModel(mappingData("governance.exception", "Exception",
		append(append([]threeelement.DataAttribute(nil), base.DataElements[0].Attributes...),
			mappingAttribute("governance.exception.revoke_reason", "RevokeReason", "std.text"))...))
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

// workspaceExceptionData parses the `data Exception { ... }` block of the
// regulation-governance Workspace into a DataElement: one attribute per
// `attribute <name> type <type>` line inside the block. This is a test-local
// reader, not a projection: the model this produces never leaves the test, and
// the chain's lack of a Workspace→model projection is the gap being pinned.
func workspaceExceptionData(t *testing.T) threeelement.DataElement {
	t.Helper()
	root := repositoryRootFromTest(t)
	path := filepath.Join(root, "examples", "regulation-governance", "semantic", "governance", "regulations.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("the regulation-governance example is not available: %v", err)
	}
	lines := strings.Split(string(raw), "\n")
	// Brace depth, because the block nests (candidate-key { ... } inside).
	depth := 0
	inException := false
	element := threeelement.DataElement{ID: "governance.exception", Name: "Exception"}
	attrRe := regexp.MustCompile(`^\s*attribute (\w+) type (\S+)\s*$`)
	for _, line := range lines {
		if !inException {
			if regexp.MustCompile(`^\s*data Exception\s*\{`).MatchString(line) {
				inException = true
				depth = 1
			}
			continue
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if depth <= 0 {
			if len(element.Attributes) == 0 {
				t.Fatalf("%s declares data Exception with no attributes; the test needs the real block", path)
			}
			return element
		}
		if m := attrRe.FindStringSubmatch(line); m != nil {
			attrSegment, err := segmentOf(m[1])
			if err != nil {
				t.Fatalf("attribute %s: %v", m[1], err)
			}
			element.Attributes = append(element.Attributes, threeelement.DataAttribute{
				ID:   element.ID + "." + attrSegment,
				Name: m[1],
				Type: m[2],
			})
		}
	}
	t.Fatalf("%s has no closing data Exception block", path)
	return threeelement.DataElement{}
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

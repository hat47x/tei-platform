package sharedacceptance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The `map-resolution` command is the CLI face of MapResolutionToCandidate: it
// reads the saved responses of the parallel-editing chain plus one caller
// declaration, produces the acceptance boundary's Candidate, and answers with
// the inexpressible identifiers when the mapping refuses. The expectations
// here run the actual CLI entry against files built on disk.

// writeMappingFixtures builds the five input files of one mapping scenario and
// returns their paths.
func writeMappingFixtures(t *testing.T, dir string) (declarationPath, proposalPath, aggregationPath, resolutionPath, basePath string) {
	t.Helper()

	base := mappingModel(mappingData("sales.order", "Order"))
	line := mappingData("sales.order_line", "OrderLine",
		mappingAttribute("sales.order_line.order_id", "OrderID", "std.identifier"))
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

	decl := mappingDeclaration(base)
	declData, err := json.Marshal(decl)
	if err != nil {
		t.Fatal(err)
	}
	proposalData, err := json.Marshal(merge)
	if err != nil {
		t.Fatal(err)
	}
	aggregationData, err := json.Marshal(aggregation)
	if err != nil {
		t.Fatal(err)
	}
	resolutionData, err := json.Marshal(resolution)
	if err != nil {
		t.Fatal(err)
	}
	baseData, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}

	write := func(name string, content []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return write("declaration.json", declData),
		write("proposal.json", proposalData),
		write("aggregation.json", aggregationData),
		write("resolution.json", resolutionData),
		write("base.json", baseData)
}

// A complete mapping produces the normalized candidate: add-data for the added
// identity, the artifact evidence kind, and the declared workspace revision.
func TestMapResolutionCommandProducesTheCandidate(t *testing.T) {
	dir := scratchWorkspace(t)
	declPath, proposalPath, aggregationPath, resolutionPath, basePath := writeMappingFixtures(t, dir)

	code, out, errOut := cliRun(t, "map-resolution",
		"-declaration", declPath, "-merge-proposal", proposalPath,
		"-aggregation", aggregationPath, "-resolution", resolutionPath,
		"-base-model", basePath)
	if code != 0 {
		t.Fatalf("map-resolution code=%d err=%s out=%s", code, errOut, out)
	}
	var candidate Candidate
	if err := json.Unmarshal([]byte(out), &candidate); err != nil {
		t.Fatalf("decode: %v: %s", err, out)
	}
	if candidate.ID != "cand-resolution-mapping" {
		t.Errorf("id = %q", candidate.ID)
	}
	if candidate.BaseModelRevision != mappingWorkspaceRevision {
		t.Errorf("baseModelRevision = %q, want the declared workspace revision", candidate.BaseModelRevision)
	}
	if len(candidate.Delta) != 1 || candidate.Delta[0].Op != opAddData {
		t.Fatalf("delta = %+v, want one add-data", candidate.Delta)
	}
	if len(candidate.Evidence) != 1 || candidate.Evidence[0].Artifact == nil {
		t.Fatalf("evidence = %+v, want one artifact", candidate.Evidence)
	}
	if candidate.Evidence[0].Artifact.Kind != evidenceArtifactKindReviewResolution {
		t.Errorf("artifact kind = %q", candidate.Evidence[0].Artifact.Kind)
	}
	// The produced candidate passes the boundary's own normalization, so it is
	// directly readable by review/accept.
	if _, _, err := normalizeCandidate(candidate); err != nil {
		t.Errorf("the produced candidate does not pass normalization: %v", err)
	}
}

// An inexpressible diff answers with the reasons and exit code 1: the caller
// must not feed anything to review/accept.
func TestMapResolutionCommandAnswersWithTheInexpressibleReasons(t *testing.T) {
	dir := scratchWorkspace(t)
	declPath, proposalPath, aggregationPath, resolutionPath, basePath := writeMappingFixtures(t, dir)
	// Make the diff inexpressible: declare no placement for the added data.
	raw, err := os.ReadFile(declPath)
	if err != nil {
		t.Fatal(err)
	}
	var decl map[string]any
	if err := json.Unmarshal(raw, &decl); err != nil {
		t.Fatal(err)
	}
	delete(decl, "placements")
	fixed, err := json.Marshal(decl)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(declPath, fixed, 0o644); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := cliRun(t, "map-resolution",
		"-declaration", declPath, "-merge-proposal", proposalPath,
		"-aggregation", aggregationPath, "-resolution", resolutionPath,
		"-base-model", basePath)
	if code != 1 {
		t.Fatalf("code = %d, want 1: the mapping refused", code)
	}
	var response struct {
		Inexpressible []InexpressibleDiff `json:"inexpressible"`
	}
	if err := json.Unmarshal([]byte(out), &response); err != nil {
		t.Fatalf("decode: %v: %s", err, out)
	}
	if len(response.Inexpressible) != 1 ||
		response.Inexpressible[0].Reason != InexpressibleReasonNoPlacement {
		t.Fatalf("inexpressible = %+v, want the placement reason", response.Inexpressible)
	}
	if errOut != "" && strings.Contains(errOut, "panic") {
		t.Fatalf("the refusal panicked: %s", errOut)
	}
}

// A base fingerprint that does not match the proposal is refused with exit
// code 2: the mapping does not merge against a base the caller did not read.
func TestMapResolutionCommandRefusesAMismatchedBaseFingerprint(t *testing.T) {
	dir := scratchWorkspace(t)
	declPath, proposalPath, aggregationPath, resolutionPath, basePath := writeMappingFixtures(t, dir)
	raw, err := os.ReadFile(declPath)
	if err != nil {
		t.Fatal(err)
	}
	var decl map[string]any
	if err := json.Unmarshal(raw, &decl); err != nil {
		t.Fatal(err)
	}
	decl["workspaceRevision"] = mappingWorkspaceRevision
	decl["baseFingerprint"] = "sha256:" + strings.Repeat("b", 64)
	fixed, err := json.Marshal(decl)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(declPath, fixed, 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, _ := cliRun(t, "map-resolution",
		"-declaration", declPath, "-merge-proposal", proposalPath,
		"-aggregation", aggregationPath, "-resolution", resolutionPath,
		"-base-model", basePath)
	if code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
}

// A missing input file is refused with exit code 2, naming the flag.
func TestMapResolutionCommandRequiresAllFiveInputs(t *testing.T) {
	dir := scratchWorkspace(t)
	declPath, proposalPath, aggregationPath, _, basePath := writeMappingFixtures(t, dir)

	code, _, _ := cliRun(t, "map-resolution",
		"-declaration", declPath, "-merge-proposal", proposalPath,
		"-aggregation", aggregationPath, "-base-model", basePath)
	if code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	_ = dir
}

// A failed mapping must not create a candidate file or replace the result
// of a previous successful invocation. A preserved file is not this run's
// result: the exit code and stderr carry the refusal.
func TestMapResolutionCommandDoesNotWriteOutputOnRefusal(t *testing.T) {
	dir := scratchWorkspace(t)
	declPath, proposalPath, aggregationPath, resolutionPath, basePath := writeMappingFixtures(t, dir)
	args := []string{"map-resolution",
		"-declaration", declPath, "-merge-proposal", proposalPath,
		"-aggregation", aggregationPath, "-resolution", resolutionPath,
		"-base-model", basePath}
	oldPath := filepath.Join(dir, "previous-candidate.json")
	code, out, errOut := cliRun(t, append(append([]string(nil), args...), "-out", oldPath)...)
	if code != 0 {
		t.Fatalf("successful mapping code=%d err=%s out=%s", code, errOut, out)
	}
	previous, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	var candidate Candidate
	if err := json.Unmarshal(previous, &candidate); err != nil || candidate.ID == "" {
		t.Fatalf("previous output is not a candidate: %v: %s", err, previous)
	}
	raw, err := os.ReadFile(declPath)
	if err != nil {
		t.Fatal(err)
	}
	var decl ResolutionDeclaration
	if err := json.Unmarshal(raw, &decl); err != nil {
		t.Fatal(err)
	}
	decl.Placements = nil
	raw, err = json.Marshal(decl)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(declPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{filepath.Join(dir, "new-candidate.json"), oldPath} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			code, out, errOut := cliRun(t, append(append([]string(nil), args...), "-out", path)...)
			if code != 1 || out != "" {
				t.Fatalf("refusal code=%d out=%q err=%s", code, out, errOut)
			}
			var response struct {
				Inexpressible []InexpressibleDiff `json:"inexpressible"`
			}
			if err := json.Unmarshal([]byte(errOut), &response); err != nil {
				t.Fatalf("decode refusal: %v: %s", err, errOut)
			}
			if len(response.Inexpressible) != 1 || response.Inexpressible[0].Reason != InexpressibleReasonNoPlacement {
				t.Fatalf("unexpected refusal: %+v", response.Inexpressible)
			}
			after, err := os.ReadFile(path)
			if path == oldPath {
				if err != nil || string(after) != string(previous) {
					t.Fatalf("previous candidate changed: %v: %s", err, after)
				}
			} else if !os.IsNotExist(err) {
				t.Fatalf("refusal created or touched the new output: %v", err)
			}
		})
	}
}

// Successful mapping is also read-only with respect to all of its inputs.
func TestMapResolutionCommandRefusesOutputAliasesOfInputs(t *testing.T) {
	dir := scratchWorkspace(t)
	declPath, proposalPath, aggregationPath, resolutionPath, basePath := writeMappingFixtures(t, dir)
	args := []string{"map-resolution",
		"-declaration", declPath, "-merge-proposal", proposalPath,
		"-aggregation", aggregationPath, "-resolution", resolutionPath,
		"-base-model", basePath}
	inputs := []struct {
		flag string
		path string
	}{
		{"-declaration", declPath},
		{"-merge-proposal", proposalPath},
		{"-aggregation", aggregationPath},
		{"-resolution", resolutionPath},
		{"-base-model", basePath},
	}
	before := make(map[string]string)
	for _, input := range inputs {
		raw, err := os.ReadFile(input.path)
		if err != nil {
			t.Fatal(err)
		}
		before[input.path] = string(raw)
	}
	assertRefused := func(t *testing.T, flag, output string) {
		t.Helper()
		code, out, errOut := cliRun(t, append(append([]string(nil), args...), "-out", output)...)
		if code != 2 || out != "" || !strings.Contains(errOut, flag) {
			t.Fatalf("output collision code=%d out=%q err=%s", code, out, errOut)
		}
		for path, original := range before {
			raw, err := os.ReadFile(path)
			if err != nil || string(raw) != original {
				t.Fatalf("input %s changed: %v: %s", path, err, raw)
			}
		}
	}
	for _, input := range inputs {
		t.Run(input.flag, func(t *testing.T) {
			assertRefused(t, input.flag, input.path)
		})
	}
	t.Run("hardlink", func(t *testing.T) {
		alias := filepath.Join(dir, "base-alias.json")
		if err := os.Link(basePath, alias); err != nil {
			t.Skipf("hardlink unavailable: %v", err)
		}
		assertRefused(t, "-base-model", alias)
	})
}

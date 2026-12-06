package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The merge-currentness subcommand answers one question about a saved merge
// proposal: does it still stand on the versions it was computed from? The
// expectations here are written by hand from the rule, not read back from the
// implementation: a command that answered "current" for everything would pass a
// test built from its own output.

type currentnessResponse struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	OKScope       string `json:"okScope"`
	Result        struct {
		SchemaVersion string                               `json:"schemaVersion"`
		Status        string                               `json:"status"`
		MovedSides    []string                             `json:"movedSides"`
		Recorded      []threeelement.MergeProposalRevision `json:"recorded"`
		Observed      []threeelement.MergeProposalRevision `json:"observed"`
	} `json:"result"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// writeCurrentnessModel writes one model document and returns its path.
func writeCurrentnessModel(t *testing.T, dir, name, elementName string) string {
	t.Helper()
	model := threeelement.NewThreeElementModel("currentness-cli-probe", "Currentness CLI probe")
	model.DataElements = []threeelement.DataElement{{ID: "order", Name: elementName}}
	model.Diagnostics = nil
	model.AuthorityLimits = nil
	raw, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		t.Fatalf("marshal model: %v", err)
	}
	path := filepath.Join(dir, name+".json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write model: %v", err)
	}
	return path
}

// mergeProposal runs the merge command and saves its response, the way a
// caller who keeps a proposal would.
func mergeProposal(t *testing.T, basePath, oursPath, theirsPath, proposalPath string) []byte {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge", "-base", basePath, "-ours", oursPath, "-theirs", theirsPath,
	}, &out)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if exit != 0 {
		t.Fatalf("merge exited %d: %s", exit, out.String())
	}
	if err := os.WriteFile(proposalPath, out.Bytes(), 0o644); err != nil {
		t.Fatalf("write proposal: %v", err)
	}
	return out.Bytes()
}

// A proposal whose three inputs have not moved is current, and the verdict
// names no moved side.
func TestMergeCurrentnessCommandReportsACurrentProposal(t *testing.T) {
	dir := t.TempDir()
	basePath := writeCurrentnessModel(t, dir, "base", "Order")
	oursPath := writeCurrentnessModel(t, dir, "ours", "Order (ours)")
	theirsPath := writeCurrentnessModel(t, dir, "theirs", "Order")
	proposalPath := filepath.Join(dir, "proposal.json")
	mergeProposal(t, basePath, oursPath, theirsPath, proposalPath)

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge-currentness", "-proposal", proposalPath,
		"-base", basePath, "-ours", oursPath, "-theirs", theirsPath,
	}, &out)
	if err != nil {
		t.Fatalf("merge-currentness: %v", err)
	}
	if exit != 0 {
		t.Fatalf("merge-currentness exited %d: %s", exit, out.String())
	}
	var response currentnessResponse
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.SchemaVersion != "tei.cli.three-element.merge-currentness/v0" {
		t.Errorf("envelope schemaVersion = %q", response.SchemaVersion)
	}
	if !response.OK {
		t.Errorf("ok = false, want true: the comparison was produced")
	}
	if response.OKScope != threeelement.OKScopeComparisonProducedOnly {
		t.Errorf("okScope = %q, want %q", response.OKScope, threeelement.OKScopeComparisonProducedOnly)
	}
	if response.Result.Status != threeelement.MergeProposalCurrent {
		t.Errorf("status = %q, want %q", response.Result.Status, threeelement.MergeProposalCurrent)
	}
	if response.Result.SchemaVersion != "tei.three-element.merge-proposal-currentness/v0" {
		t.Errorf("result schemaVersion = %q, want %q",
			response.Result.SchemaVersion, "tei.three-element.merge-proposal-currentness/v0")
	}
	if len(response.Result.MovedSides) != 0 {
		t.Errorf("moved sides = %v, want none", response.Result.MovedSides)
	}
	if len(response.Result.Recorded) != 3 || len(response.Result.Observed) != 3 {
		t.Errorf("the verdict reports %d recorded and %d observed versions, want 3 and 3",
			len(response.Result.Recorded), len(response.Result.Observed))
	}
}

// A side that moved after the proposal was computed makes the proposal stale,
// and the verdict names that side. This is the case the command exists for: the
// proposal still looks complete, and only the versions tell the difference.
func TestMergeCurrentnessCommandNamesTheSideThatMoved(t *testing.T) {
	dir := t.TempDir()
	basePath := writeCurrentnessModel(t, dir, "base", "Order")
	oursPath := writeCurrentnessModel(t, dir, "ours", "Order (ours)")
	theirsPath := writeCurrentnessModel(t, dir, "theirs", "Order")
	proposalPath := filepath.Join(dir, "proposal.json")
	mergeProposal(t, basePath, oursPath, theirsPath, proposalPath)

	// Somebody edits the ancestor after the proposal was computed.
	writeCurrentnessModel(t, dir, "base", "Order (moved)")

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge-currentness", "-proposal", proposalPath,
		"-base", basePath, "-ours", oursPath, "-theirs", theirsPath,
	}, &out)
	if err != nil {
		t.Fatalf("merge-currentness: %v", err)
	}
	if exit != 0 {
		t.Fatalf("merge-currentness exited %d: %s", exit, out.String())
	}
	var response currentnessResponse
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Result.Status != threeelement.MergeProposalStale {
		t.Errorf("status = %q, want %q", response.Result.Status, threeelement.MergeProposalStale)
	}
	if len(response.Result.MovedSides) != 1 || response.Result.MovedSides[0] != threeelement.MergeProposalSideBase {
		t.Errorf("moved sides = %v, want [%s]", response.Result.MovedSides, threeelement.MergeProposalSideBase)
	}
}

// A proposal that records no version cannot be judged, so the command refuses
// it instead of answering "current".
func TestMergeCurrentnessCommandRefusesAProposalWithoutVersions(t *testing.T) {
	dir := t.TempDir()
	basePath := writeCurrentnessModel(t, dir, "base", "Order")
	oursPath := writeCurrentnessModel(t, dir, "ours", "Order (ours)")
	theirsPath := writeCurrentnessModel(t, dir, "theirs", "Order")

	proposal := threeelement.MergeResult{SchemaVersion: "tei.three-element.merge/v0"}
	raw, err := json.Marshal(proposal)
	if err != nil {
		t.Fatalf("marshal proposal: %v", err)
	}
	proposalPath := filepath.Join(dir, "proposal.json")
	if err := os.WriteFile(proposalPath, raw, 0o644); err != nil {
		t.Fatalf("write proposal: %v", err)
	}

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge-currentness", "-proposal", proposalPath,
		"-base", basePath, "-ours", oursPath, "-theirs", theirsPath,
	}, &out)
	if err != nil {
		t.Fatalf("merge-currentness: %v", err)
	}
	if exit != 2 {
		t.Fatalf("exit = %d, want 2: a proposal that cannot be judged is refused", exit)
	}
	var response currentnessResponse
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Error == nil || response.Error.Code != "CURRENTNESS_CHECK_FAILED" {
		t.Fatalf("error = %+v, want CURRENTNESS_CHECK_FAILED", response.Error)
	}
	if response.OK {
		t.Errorf("ok = true, want false: nothing was judged")
	}
}

// A proposal file that cannot be read is a load failure, reported separately
// from a proposal that was read but cannot be judged.
func TestMergeCurrentnessCommandReportsAMissingProposal(t *testing.T) {
	dir := t.TempDir()
	basePath := writeCurrentnessModel(t, dir, "base", "Order")
	oursPath := writeCurrentnessModel(t, dir, "ours", "Order (ours)")
	theirsPath := writeCurrentnessModel(t, dir, "theirs", "Order")

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge-currentness", "-proposal", filepath.Join(dir, "absent.json"),
		"-base", basePath, "-ours", oursPath, "-theirs", theirsPath,
	}, &out)
	if err != nil {
		t.Fatalf("merge-currentness: %v", err)
	}
	if exit != 2 {
		t.Fatalf("exit = %d, want 2", exit)
	}
	var response currentnessResponse
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Error == nil || response.Error.Code != "PROPOSAL_LOAD_FAILED" {
		t.Fatalf("error = %+v, want PROPOSAL_LOAD_FAILED", response.Error)
	}
}

// The command says which flag it needs instead of running with an empty path.
func TestMergeCurrentnessCommandRequiresItsFlags(t *testing.T) {
	dir := t.TempDir()
	basePath := writeCurrentnessModel(t, dir, "base", "Order")

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge-currentness", "-base", basePath,
	}, &out)
	if err != nil {
		t.Fatalf("merge-currentness: %v", err)
	}
	if exit != 2 {
		t.Fatalf("exit = %d, want 2", exit)
	}
	var response currentnessResponse
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Error == nil || response.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("error = %+v, want INVALID_ARGUMENT", response.Error)
	}
	if !strings.Contains(response.Error.Message, "-proposal") {
		t.Errorf("the refusal does not name the missing flag: %q", response.Error.Message)
	}
}

// A caller who kept the bare merge result (not the CLI envelope) can still ask
// the question: the reader accepts both shapes.
func TestMergeCurrentnessCommandAcceptsABareMergeResult(t *testing.T) {
	dir := t.TempDir()
	basePath := writeCurrentnessModel(t, dir, "base", "Order")
	oursPath := writeCurrentnessModel(t, dir, "ours", "Order (ours)")
	theirsPath := writeCurrentnessModel(t, dir, "theirs", "Order")
	proposalPath := filepath.Join(dir, "proposal.json")
	envelope := mergeProposal(t, basePath, oursPath, theirsPath, proposalPath)

	var saved struct {
		Result threeelement.MergeResult `json:"result"`
	}
	if err := json.Unmarshal(envelope, &saved); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	bare, err := json.Marshal(saved.Result)
	if err != nil {
		t.Fatalf("marshal bare result: %v", err)
	}
	if err := os.WriteFile(proposalPath, bare, 0o644); err != nil {
		t.Fatalf("write bare proposal: %v", err)
	}

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge-currentness", "-proposal", proposalPath,
		"-base", basePath, "-ours", oursPath, "-theirs", theirsPath,
	}, &out)
	if err != nil {
		t.Fatalf("merge-currentness: %v", err)
	}
	if exit != 0 {
		t.Fatalf("merge-currentness exited %d: %s", exit, out.String())
	}
	var response currentnessResponse
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Result.Status != threeelement.MergeProposalCurrent {
		t.Errorf("status = %q, want %q", response.Result.Status, threeelement.MergeProposalCurrent)
	}
}

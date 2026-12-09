package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// The merge command's -inputs flag resolves the three sides from a directory
// holding base.json / ours.json / theirs.json. The expectations here run the
// real command against directories built on disk.

// writeInputsDirectory writes one resolved-inputs directory.
func writeInputsDirectory(t *testing.T, baseName, oursName, theirsName string) string {
	t.Helper()
	dir := t.TempDir()
	writeMergeSide := func(name, elementName string) {
		model := threeelement.NewThreeElementModel("input-resolution-probe", "Input resolution probe")
		model.DataElements = []threeelement.DataElement{{ID: "order", Name: elementName}}
		model.Diagnostics = nil
		model.AuthorityLimits = nil
		raw, err := json.MarshalIndent(model, "", "  ")
		if err != nil {
			t.Fatalf("marshal model: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
			t.Fatalf("write model: %v", err)
		}
	}
	writeMergeSide("base.json", baseName)
	writeMergeSide("ours.json", oursName)
	writeMergeSide("theirs.json", theirsName)
	return dir
}

// A directory resolves and the merge runs, producing the same proposal the
// explicit paths would.
func TestMergeCommandResolvesTheInputsDirectory(t *testing.T) {
	dir := writeInputsDirectory(t, "Order", "Order (ours)", "Order (theirs)")

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"merge", "-inputs", dir}, &out)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if exit != 0 {
		t.Fatalf("merge exited %d: %s", exit, out.String())
	}
	var envelope struct {
		Result threeelement.MergeResult `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if envelope.Result.Status != threeelement.MergeStatusConflicted {
		t.Fatalf("status = %q, want conflicted", envelope.Result.Status)
	}
	if len(envelope.Result.Revisions) != 3 {
		t.Fatalf("revisions = %d, want 3", len(envelope.Result.Revisions))
	}
}

// The resolved merge equals the explicit-path merge: resolution only finds the
// files, it does not change the merge.
func TestMergeCommandInputsResolutionEqualsTheExplicitPaths(t *testing.T) {
	dir := writeInputsDirectory(t, "Order", "Order (ours)", "Order (theirs)")

	runMerge := func(args ...string) threeelement.MergeResult {
		var out bytes.Buffer
		exit, err := runThreeElementCommand(append([]string{"merge"}, args...), &out)
		if err != nil {
			t.Fatalf("merge: %v", err)
		}
		if exit != 0 {
			t.Fatalf("merge exited %d: %s", exit, out.String())
		}
		var envelope struct {
			Result threeelement.MergeResult `json:"result"`
		}
		if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return envelope.Result
	}

	resolved := runMerge("-inputs", dir)
	explicit := runMerge(
		"-base", filepath.Join(dir, "base.json"),
		"-ours", filepath.Join(dir, "ours.json"),
		"-theirs", filepath.Join(dir, "theirs.json"))

	if resolved.Status != explicit.Status {
		t.Errorf("status differs: %q vs %q", resolved.Status, explicit.Status)
	}
	if len(resolved.Revisions) != len(explicit.Revisions) {
		t.Fatalf("revisions differ: %d vs %d", len(resolved.Revisions), len(explicit.Revisions))
	}
	for i := range resolved.Revisions {
		if resolved.Revisions[i].Fingerprint != explicit.Revisions[i].Fingerprint {
			t.Errorf("revision %d fingerprint differs between resolution and explicit paths", i)
		}
	}
}

// A directory with a missing side is refused with a dedicated error code, and
// the refusal names the side.
func TestMergeCommandRefusesAnIncompleteInputsDirectory(t *testing.T) {
	dir := writeInputsDirectory(t, "Order", "Order (ours)", "Order (theirs)")
	if err := os.Remove(filepath.Join(dir, "theirs.json")); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"merge", "-inputs", dir}, &out)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if exit != 2 {
		t.Fatalf("exit = %d, want 2", exit)
	}
	var envelope struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if envelope.Error == nil || envelope.Error.Code != "INPUT_RESOLUTION_FAILED" {
		t.Fatalf("error = %+v, want INPUT_RESOLUTION_FAILED", envelope.Error)
	}
	if !bytes.Contains(out.Bytes(), []byte("theirs")) {
		t.Errorf("the refusal does not name the missing side: %s", out.String())
	}
}

// Naming both -inputs and explicit paths is refused: which file wins would be
// a guess the caller did not ask for.
func TestMergeCommandRefusesInputsAndExplicitPathsTogether(t *testing.T) {
	dir := writeInputsDirectory(t, "Order", "Order (ours)", "Order (theirs)")

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge", "-inputs", dir, "-base", filepath.Join(dir, "base.json"),
	}, &out)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if exit != 2 {
		t.Fatalf("exit = %d, want 2", exit)
	}
	var envelope struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("error = %+v, want INVALID_ARGUMENT", envelope.Error)
	}
}

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// The merge subcommand's base-version guard: the caller states which base it
// read, and a base that moved is refused instead of merged against a history the
// caller did not read.

// writeGuardModel writes one model document and returns its path and fingerprint.
func writeGuardModel(t *testing.T, dir, name string, data threeelement.DataElement) (string, string) {
	t.Helper()
	model := threeelement.NewThreeElementModel("guard-cli-probe", "Guard CLI probe")
	model.DataElements = []threeelement.DataElement{data}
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
	return path, threeelement.ModelFingerprint(model)
}

// A stated base fingerprint that matches runs the merge.
func TestMergeCommandAcceptsTheStatedBaseFingerprint(t *testing.T) {
	dir := t.TempDir()
	basePath, fingerprint := writeGuardModel(t, dir, "base", threeelement.DataElement{ID: "order", Name: "Order"})
	oursPath, _ := writeGuardModel(t, dir, "ours", threeelement.DataElement{ID: "order", Name: "Order (ours)"})
	theirsPath, _ := writeGuardModel(t, dir, "theirs", threeelement.DataElement{ID: "order", Name: "Order"})

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge", "-base", basePath, "-ours", oursPath, "-theirs", theirsPath,
		"-expected-base-fingerprint", fingerprint,
	}, &out)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if exit != 0 {
		t.Fatalf("merge with a matching claim exited %d: %s", exit, out.String())
	}
	var envelope struct {
		Result threeelement.MergeResult `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if envelope.Result.Status != threeelement.MergeStatusClean {
		t.Fatalf("status = %q, want clean", envelope.Result.Status)
	}
}

// A stated base fingerprint that no longer matches is refused with STALE_BASE,
// and the response carries no merge result.
func TestMergeCommandRefusesAMovedBase(t *testing.T) {
	dir := t.TempDir()
	basePath, fingerprint := writeGuardModel(t, dir, "base", threeelement.DataElement{ID: "order", Name: "Order"})
	// The base moves after the caller read it.
	movedPath, movedFingerprint := writeGuardModel(t, dir, "moved", threeelement.DataElement{ID: "order", Name: "Order (moved)"})
	oursPath, _ := writeGuardModel(t, dir, "ours", threeelement.DataElement{ID: "order", Name: "Order (ours)"})
	theirsPath, _ := writeGuardModel(t, dir, "theirs", threeelement.DataElement{ID: "order", Name: "Order"})

	if fingerprint == movedFingerprint {
		t.Fatalf("the fixture's two base versions have the same fingerprint")
	}

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge", "-base", movedPath, "-ours", oursPath, "-theirs", theirsPath,
		"-expected-base-fingerprint", fingerprint,
	}, &out)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if exit != 2 {
		t.Fatalf("a moved base exited %d, want 2", exit)
	}
	if !bytes.Contains(out.Bytes(), []byte("STALE_BASE")) {
		t.Fatalf("a moved base did not answer STALE_BASE: %s", out.String())
	}
	if bytes.Contains(out.Bytes(), []byte(`"result"`)) {
		t.Fatalf("a refused merge returned a result: %s", out.String())
	}
	_ = basePath
}

// Without the flag, the merge runs as before: the claim is optional.
func TestMergeCommandRunsWithoutAStatedBaseFingerprint(t *testing.T) {
	dir := t.TempDir()
	basePath, _ := writeGuardModel(t, dir, "base", threeelement.DataElement{ID: "order", Name: "Order"})
	oursPath, _ := writeGuardModel(t, dir, "ours", threeelement.DataElement{ID: "order", Name: "Order (ours)"})
	theirsPath, _ := writeGuardModel(t, dir, "theirs", threeelement.DataElement{ID: "order", Name: "Order"})

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"merge", "-base", basePath, "-ours", oursPath, "-theirs", theirsPath,
	}, &out)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if exit != 0 {
		t.Fatalf("merge without a claim exited %d: %s", exit, out.String())
	}
}

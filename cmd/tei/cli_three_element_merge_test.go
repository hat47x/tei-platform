package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// The `merge` subcommand is the CLI face of threeelement.MergeModels. These
// expectations write the fixture documents and the expected verdicts by hand:
// the expected status, the value each side contributed, and the identity the
// merge must refuse are stated here, not read back from the command.

// writeMergeFixture writes one model document into dir and returns its path.
func writeMergeFixture(t *testing.T, dir, name string, mutate func(*threeelement.ThreeElementModel)) string {
	t.Helper()
	model := threeelement.NewThreeElementModel("merge-cli-probe", "Merge CLI probe")
	model.DataElements = []threeelement.DataElement{
		{ID: "order", Name: "Order"},
		{ID: "customer", Name: "Customer"},
	}
	model.Diagnostics = nil
	model.AuthorityLimits = nil
	if mutate != nil {
		mutate(&model)
	}
	raw, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	path := filepath.Join(dir, name+".json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

// mergeEnvelope is the decoded response of `tei three-element merge`.
type mergeEnvelope struct {
	SchemaVersion string                   `json:"schemaVersion"`
	OK            bool                     `json:"ok"`
	OKScope       string                   `json:"okScope"`
	Result        threeelement.MergeResult `json:"result"`
	Error         *cliInspectionFailure    `json:"error,omitempty"`
}

// runMerge runs the subcommand and decodes its envelope.
func runMerge(t *testing.T, args ...string) mergeEnvelope {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand(append([]string{"merge"}, args...), &out)
	if err != nil {
		t.Fatalf("merge %v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("merge %v exited %d: %s", args, exit, out.String())
	}
	var envelope mergeEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("merge %v produced invalid JSON: %v\n%s", args, err, out.String())
	}
	return envelope
}

// A parallel edit on each side of the same ancestor merges cleanly: each side's
// value is applied, and the untouched identity stays.
func TestMergeCommandAppliesParallelEdits(t *testing.T) {
	dir := t.TempDir()
	base := writeMergeFixture(t, dir, "base", nil)
	ours := writeMergeFixture(t, dir, "ours", func(m *threeelement.ThreeElementModel) {
		m.DataElements[0].Name = "Order (ours)"
	})
	theirs := writeMergeFixture(t, dir, "theirs", func(m *threeelement.ThreeElementModel) {
		m.DataElements[1].Name = "Customer (theirs)"
	})

	envelope := runMerge(t, "-base", base, "-ours", ours, "-theirs", theirs)
	if envelope.SchemaVersion != "tei.cli.three-element.merge/v0" {
		t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
	}
	if !envelope.OK || envelope.OKScope != threeelement.OKScopeMergeProposedOnly {
		t.Fatalf("ok/okScope = %v/%q, want true/%q", envelope.OK, envelope.OKScope, threeelement.OKScopeMergeProposedOnly)
	}
	if envelope.Result.Status != threeelement.MergeStatusClean {
		t.Fatalf("status = %q, want clean; conflicts: %+v", envelope.Result.Status, envelope.Result.Conflicts)
	}
	names := map[string]string{}
	for _, item := range envelope.Result.Merged.DataElements {
		names[item.ID] = item.Name
	}
	if names["order"] != "Order (ours)" {
		t.Errorf("order = %q, want the ours value", names["order"])
	}
	if names["customer"] != "Customer (theirs)" {
		t.Errorf("customer = %q, want the theirs value", names["customer"])
	}
}

// Both sides renaming the same element differently: the command still answers
// (`ok:true`, `merge-proposed-only`), the status says `conflicted`, and the
// merged model does not carry either value.
func TestMergeCommandRefusesToResolveAConflict(t *testing.T) {
	dir := t.TempDir()
	base := writeMergeFixture(t, dir, "base", nil)
	ours := writeMergeFixture(t, dir, "ours", func(m *threeelement.ThreeElementModel) {
		m.DataElements[0].Name = "Order (ours)"
	})
	theirs := writeMergeFixture(t, dir, "theirs", func(m *threeelement.ThreeElementModel) {
		m.DataElements[0].Name = "Order (theirs)"
	})

	envelope := runMerge(t, "-base", base, "-ours", ours, "-theirs", theirs)
	if !envelope.OK {
		t.Fatalf("a conflicted merge must still answer; got ok=false: %+v", envelope.Error)
	}
	if envelope.OKScope != threeelement.OKScopeMergeProposedOnly {
		t.Fatalf("okScope = %q, want %q", envelope.OKScope, threeelement.OKScopeMergeProposedOnly)
	}
	if envelope.Result.Status != threeelement.MergeStatusConflicted {
		t.Fatalf("status = %q, want conflicted", envelope.Result.Status)
	}
	if len(envelope.Result.Conflicts) != 1 {
		t.Fatalf("conflicts = %+v, want exactly one", envelope.Result.Conflicts)
	}
	conflict := envelope.Result.Conflicts[0]
	if conflict.Kind != threeelement.MergeConflictModifyModify {
		t.Fatalf("conflict kind = %q, want %q", conflict.Kind, threeelement.MergeConflictModifyModify)
	}
	for _, item := range envelope.Result.Merged.DataElements {
		if item.ID == "order" {
			t.Fatalf("the conflicted identity is in the merged model: %+v", item)
		}
	}
}

// A missing input is an argument failure, not an empty merge: the command
// refuses and names the missing flags.
func TestMergeCommandRequiresAllThreeInputs(t *testing.T) {
	dir := t.TempDir()
	base := writeMergeFixture(t, dir, "base", nil)
	for _, args := range [][]string{
		{"-base", base},
		{"-ours", base},
		{"-base", base, "-ours", base},
	} {
		var out bytes.Buffer
		exit, err := runThreeElementCommand(append([]string{"merge"}, args...), &out)
		if err != nil {
			t.Fatalf("merge %v: %v", args, err)
		}
		if exit != 2 {
			t.Fatalf("merge %v exited %d, want 2", args, exit)
		}
		if !bytes.Contains(out.Bytes(), []byte("INVALID_ARGUMENT")) {
			t.Fatalf("merge %v did not name INVALID_ARGUMENT: %s", args, out.String())
		}
	}
}

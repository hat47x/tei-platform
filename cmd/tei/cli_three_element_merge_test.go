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
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	OKScope       string `json:"okScope"`
	Result        struct {
		threeelement.MergeResult
		GateRefused *bool `json:"gateRefused"`
	} `json:"result"`
	Error *cliInspectionFailure `json:"error,omitempty"`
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

// Distinct identities can merge without conflict yet violate a reference in
// the combined model. All three input documents are valid on their own.
func TestMergeCommandReportsInvalidCombinedModel(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target string
		gate   bool
		exit   int
	}{
		{"removed-target-report", "order", false, 0},
		{"removed-target-gate", "order", true, 3},
		{"retained-target-report", "customer", false, 0},
		{"retained-target-gate", "customer", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			base := writeMergeFixture(t, dir, "base", nil)
			ours := writeMergeFixture(t, dir, "ours", func(m *threeelement.ThreeElementModel) {
				m.DataElements = m.DataElements[1:]
			})
			theirs := writeMergeFixture(t, dir, "theirs", func(m *threeelement.ThreeElementModel) {
				m.FunctionElements = []threeelement.FunctionElement{{
					ID: "lookup", Name: "Lookup",
					Operations: []threeelement.FunctionOperation{{DataID: tc.target, Operations: "R"}},
				}}
			})

			args := []string{"merge", "-base", base, "-ours", ours, "-theirs", theirs}
			if tc.gate {
				args = append(args, "-gate")
			}
			var out bytes.Buffer
			exit, err := runThreeElementCommand(args, &out)
			if err != nil || exit != tc.exit {
				t.Fatalf("merge exit=%d err=%v, want %d: %s", exit, err, tc.exit, out.String())
			}
			var envelope mergeEnvelope
			if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
				t.Fatalf("decode merge: %v: %s", err, out.String())
			}
			if !envelope.OK || envelope.OKScope != threeelement.OKScopeMergeProposedOnly ||
				envelope.Result.Status != threeelement.MergeStatusClean || len(envelope.Result.Conflicts) != 0 {
				t.Fatalf("expected a produced, conflict-free proposal: %+v", envelope)
			}
			merged := envelope.Result.Merged
			if len(merged.DataElements) != 1 || merged.DataElements[0].ID != "customer" ||
				len(merged.FunctionElements) != 1 || merged.FunctionElements[0].ID != "lookup" ||
				len(merged.FunctionElements[0].Operations) != 1 || merged.FunctionElements[0].Operations[0].DataID != tc.target {
				t.Fatalf("merge did not preserve the independent changes: %+v", merged)
			}
			if envelope.Result.GateRefused == nil || *envelope.Result.GateRefused != (tc.exit == 3) {
				t.Fatalf("gateRefused disagrees with exit %d: %+v", exit, envelope)
			}
			problems := envelope.Result.InputProblems
			if tc.target == "customer" {
				if len(problems) != 0 {
					t.Fatalf("valid merged model has problems: %+v", problems)
				}
				return
			}
			if len(problems) != 1 || problems[0].Side != "merged" ||
				len(problems[0].Codes) != 1 || problems[0].Codes[0] != "UNKNOWN_OPERATION_TARGET" {
				t.Fatalf("expected only the merged model's unknown target error: %+v", problems)
			}
		})
	}
}

// An invalid input can be repaired by the independent change in the merge.
// The input diagnostic is still reported, without refusing the valid result.
func TestMergeCommandReportsInputProblemWhenCombinedModelIsValid(t *testing.T) {
	dir := t.TempDir()
	base := writeMergeFixture(t, dir, "base", nil)
	ours := writeMergeFixture(t, dir, "ours", func(m *threeelement.ThreeElementModel) {
		m.FunctionElements = []threeelement.FunctionElement{{
			ID: "lookup", Name: "Lookup",
			Operations: []threeelement.FunctionOperation{{DataID: "product", Operations: "R"}},
		}}
	})
	theirs := writeMergeFixture(t, dir, "theirs", func(m *threeelement.ThreeElementModel) {
		m.DataElements = append(m.DataElements, threeelement.DataElement{ID: "product", Name: "Product"})
	})

	envelope := runMerge(t, "-base", base, "-ours", ours, "-theirs", theirs, "-gate")
	if envelope.Result.GateRefused == nil || *envelope.Result.GateRefused {
		t.Fatalf("gate unexpectedly refused a repaired model: %+v", envelope)
	}
	if !envelope.OK || envelope.Result.Status != threeelement.MergeStatusClean || len(envelope.Result.Conflicts) != 0 {
		t.Fatalf("expected a produced, conflict-free proposal: %+v", envelope)
	}
	problems := envelope.Result.InputProblems
	if len(problems) != 1 || problems[0].Side != "ours" ||
		len(problems[0].Codes) != 1 || problems[0].Codes[0] != "UNKNOWN_OPERATION_TARGET" {
		t.Fatalf("expected only the original input problem: %+v", problems)
	}
	if !threeelement.ValidateModel(envelope.Result.Merged).OK {
		t.Fatalf("the merged model was not repaired: %+v", envelope.Result.Merged)
	}
}

// An unresolved element may leave a reference invalid in the proposal. Keep
// the conflict and the merged diagnostic distinct and return the proposal.
func TestMergeCommandKeepsConflictAndMergedProblemDistinct(t *testing.T) {
	dir := t.TempDir()
	addLookup := func(m *threeelement.ThreeElementModel) {
		m.FunctionElements = []threeelement.FunctionElement{{
			ID: "lookup", Name: "Lookup",
			Operations: []threeelement.FunctionOperation{{DataID: "order", Operations: "R"}},
		}}
	}
	base := writeMergeFixture(t, dir, "base", addLookup)
	ours := writeMergeFixture(t, dir, "ours", func(m *threeelement.ThreeElementModel) {
		addLookup(m)
		m.DataElements[0].Name = "Ours order"
	})
	theirs := writeMergeFixture(t, dir, "theirs", func(m *threeelement.ThreeElementModel) {
		addLookup(m)
		m.DataElements[0].Name = "Theirs order"
	})

	for _, gate := range []bool{false, true} {
		args := []string{"-base", base, "-ours", ours, "-theirs", theirs}
		if gate {
			args = append(args, "-gate")
		}
		envelope := runMerge(t, args...)
		if envelope.Result.GateRefused == nil || *envelope.Result.GateRefused {
			t.Fatalf("an incomplete conflicted proposal must not fail the structural gate: %+v", envelope)
		}
		if !envelope.OK || envelope.Result.Status != threeelement.MergeStatusConflicted ||
			len(envelope.Result.Conflicts) != 1 || envelope.Result.Conflicts[0].ID != "order" {
			t.Fatalf("expected one unresolved order conflict: %+v", envelope)
		}
		problems := envelope.Result.InputProblems
		if len(problems) != 1 || problems[0].Side != "merged" ||
			len(problems[0].Codes) != 1 || problems[0].Codes[0] != "UNKNOWN_OPERATION_TARGET" {
			t.Fatalf("expected one merged problem, separate from the conflict: %+v", problems)
		}
	}
}

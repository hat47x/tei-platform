package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"tei/internal/threeelement"
)

// crud-cell is the one subcommand whose result is a projection PLUS a wrapper, and
// two of its nested arrays (facts, origins) were only checked at the top level: the
// result-key test compared the outer object with crudCellInspection, but the
// elements of `facts` (CRUDFactOccurrence) and the `row` object (CRUDTable) were
// never compared. PR #6357 added the top-level check after the crud-snapshot
// wrapper had been missed; this adds the same for its sibling crud-cell.

// runThreeElementRaw runs a subcommand and returns the raw stdout, so a test can
// decode into a struct.
func runThreeElementRaw(t *testing.T, args ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand(args, &out)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("%v exited %d: %s", args, exit, out.String())
	}
	return out.Bytes()
}

// crudCellCommandArgs builds the crud-cell invocation for the given cell.
func crudCellCommandArgs(t *testing.T, functionID, dataID string) []string {
	t.Helper()
	var out bytes.Buffer
	if exit, err := runThreeElementCommand([]string{"crud-snapshot", "-model", selfModelPath}, &out); err != nil || exit != 0 {
		t.Fatalf("crud-snapshot failed: exit=%d err=%v", exit, err)
	}
	var envelope struct {
		Result struct {
			ModelFingerprint string `json:"modelFingerprint"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode crud-snapshot: %v", err)
	}
	if envelope.Result.ModelFingerprint == "" {
		t.Fatalf("crud-snapshot produced no fingerprint")
	}
	return []string{
		"crud-cell",
		"-model", selfModelPath,
		"-expected-fingerprint", envelope.Result.ModelFingerprint,
		"-function", functionID,
		"-data", dataID,
	}
}

// The crud-cell result's wrapper fields and nested row shape are both declared.
func TestCRUDCellResultKeysMatchTheFixture(t *testing.T) {
	args := crudCellCommandArgs(t, "validate", "validationReport")

	var cell struct {
		Result struct {
			SchemaVersion       string           `json:"schemaVersion"`
			ModelFingerprint    string           `json:"modelFingerprint"`
			FunctionID          string           `json:"functionId"`
			DataID              string           `json:"dataId"`
			Row                 map[string]any   `json:"row"`
			Facts               []map[string]any `json:"facts"`
			SourceQualification string           `json:"sourceQualification"`
			FunctionPresent     bool             `json:"functionPresent"`
			DataPresent         bool             `json:"dataPresent"`
			StructuralOK        bool             `json:"structuralOk"`
			CRUDConflictStatus  string           `json:"crudConflictStatus"`
		} `json:"result"`
	}
	if err := json.Unmarshal(runThreeElementRaw(t, args...), &cell); err != nil {
		t.Fatalf("decode crud-cell: %v", err)
	}

	// The outer declared fields are the fixture's crudCellInspection attributes.
	outer := map[string]bool{
		"modelFingerprint":    true,
		"functionId":          true,
		"dataId":              true,
		"row":                 true,
		"facts":               true,
		"sourceQualification": true,
		"functionPresent":     true,
		"dataPresent":         true,
		"structuralOk":        true,
		"crudConflictStatus":  true,
		"schemaVersion":       true,
	}
	for _, declared := range fixtureAttributes(t, "crudCellInspection") {
		if !outer[declared] {
			t.Errorf("crud-cell: the fixture declares %q, but this test does not check it", declared)
		}
	}

	// The row is the CRUDTable shape.
	assertKeysMatch(t, "crud-cell row",
		fixtureAttributes(t, "crudTableRow"),
		requiredJSONFields(t, threeelement.CRUDTable{}),
		resultKeys(cell.Result.Row))

	// Each fact is the CRUDFactOccurrence shape.
	if len(cell.Result.Facts) == 0 {
		t.Fatalf("crud-cell produced no facts")
	}
	for _, fact := range cell.Result.Facts {
		assertKeysMatch(t, "crud-cell fact",
			fixtureAttributes(t, "crudFactOccurrence"),
			requiredJSONFields(t, threeelement.CRUDFactOccurrence{}),
			resultKeys(fact))
	}
}

// crud-snapshot's origins array elements are CRUDCellOrigin, and their facts are
// CRUDFactOccurrence. The result-key test covered the outer object only.
func TestCRUDSnapshotOriginKeysMatchTheFixture(t *testing.T) {
	var snapshot struct {
		Result struct {
			Origins []struct {
				FunctionID string           `json:"functionId"`
				DataID     string           `json:"dataId"`
				Facts      []map[string]any `json:"facts"`
			} `json:"origins"`
		} `json:"result"`
	}
	if err := json.Unmarshal(runThreeElementRaw(t, "crud-snapshot", "-model", selfModelPath), &snapshot); err != nil {
		t.Fatalf("decode crud-snapshot: %v", err)
	}
	if len(snapshot.Result.Origins) == 0 {
		t.Fatalf("crud-snapshot produced no origins")
	}
	for _, origin := range snapshot.Result.Origins {
		originFields := map[string]any{
			"functionId": origin.FunctionID,
			"dataId":     origin.DataID,
			"facts":      origin.Facts,
		}
		assertKeysMatch(t, "crud-snapshot origin",
			fixtureAttributes(t, "crudCellOrigin"),
			requiredJSONFields(t, threeelement.CRUDCellOrigin{}),
			resultKeys(originFields))
		for _, fact := range origin.Facts {
			assertKeysMatch(t, "crud-snapshot origin fact",
				fixtureAttributes(t, "crudFactOccurrence"),
				requiredJSONFields(t, threeelement.CRUDFactOccurrence{}),
				resultKeys(fact))
		}
	}
}

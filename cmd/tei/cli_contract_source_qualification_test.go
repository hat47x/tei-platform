package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// `crud-cell`'s `sourceQualification` says what its positions qualify as. The value is
// the literal "model-local-only", and its meaning matters: the `functionPosition` /
// `operationPosition` in `facts[]` are positions WITHIN the model, not qualified
// Source locations, and the fingerprint identifies which snapshot was inspected.
//
// The CLI contract did not name this field at all, so a consumer could read a
// position as a Source location.
//
// These expectations pin the field, its one value, and the snapshot identity.

// runCRUDCell runs crud-cell against the self-model and returns its result.
// (The name `crudCellResult` is already a decode type in a sibling test.)
func runCRUDCell(t *testing.T) map[string]any {
	t.Helper()

	// The command needs the exact fingerprint it inspected.
	fp := modelFingerprintOf(t, selfModelPath)

	raw := runThreeElementRaw(t, "crud-cell",
		"-model", selfModelPath,
		"-expected-fingerprint", fp,
		"-function", "validate",
		"-data", "validationReport")

	var envelope struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decode crud-cell: %v", err)
	}
	if envelope.Result == nil {
		t.Fatalf("crud-cell wrote no result")
	}
	return envelope.Result
}

// The contract names the field, its one value, and what the positions are not.
func TestCLIContractDescribesSourceQualification(t *testing.T) {
	row := cliContractRow(t, readFileOrFail(t, cliContractPath), "| `three-element` |")

	for _, need := range []struct {
		text string
		why  string
	}{
		{"`sourceQualification`", "the field must be named"},
		{"`model-local-only`", "its one value must be named"},
		{"Source の資格ある位置ではない", "a consumer must not read a position as a Source location"},
	} {
		if !strings.Contains(row, need.text) {
			t.Errorf("the contract's three-element row does not contain %q (%s)", need.text, need.why)
		}
	}
}

// And the command really emits that one value for a model-local cell.
func TestCRUDCellSourceQualificationIsModelLocalOnly(t *testing.T) {
	result := runCRUDCell(t)

	value, ok := result["sourceQualification"].(string)
	if !ok || value == "" {
		t.Fatalf("crud-cell wrote no sourceQualification")
	}
	if value != "model-local-only" {
		t.Fatalf("sourceQualification = %q; the contract says it is always model-local-only", value)
	}

	// The fingerprint identifies the snapshot that was inspected.
	if fp, _ := result["modelFingerprint"].(string); fp != modelFingerprintOf(t, selfModelPath) {
		t.Errorf("crud-cell inspected fingerprint %q; the current model is %q", fp, modelFingerprintOf(t, selfModelPath))
	}
}

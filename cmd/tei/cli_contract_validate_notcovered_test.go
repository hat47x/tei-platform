package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// `notCovered` tells a Consumer what a projection does NOT judge. Three projections
// name their values in the CLI contract row, but `validate` stated only "4値" with no
// names — the one place a reader cannot look them up. A count without names is not an
// inventory: it cannot be branched on.
//
// These expectations pin `validate`'s values to the contract and to what it emits.

func runValidate(t *testing.T) map[string]any {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"validate", "-model", selfModelPath}, &out)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if exit != 0 {
		t.Fatalf("validate exited %d: %s", exit, out.String())
	}
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode validate: %v", err)
	}
	if envelope.Result == nil {
		t.Fatalf("validate wrote no result")
	}
	return envelope.Result
}

// Every value validate emits for notCovered is named in the contract row.
func TestCLIContractNamesValidateNotCoveredValues(t *testing.T) {
	row := cliContractRow(t, readFileOrFail(t, cliContractPath), "| `three-element` |")
	result := runValidate(t)

	values, ok := result["notCovered"].([]any)
	if !ok || len(values) == 0 {
		t.Fatalf("validate wrote no notCovered list")
	}
	for _, raw := range values {
		value, ok := raw.(string)
		if !ok {
			t.Fatalf("notCovered contains a non-string: %v", raw)
		}
		if !strings.Contains(row, "`"+value+"`") {
			t.Errorf("the contract's three-element row does not name validate's notCovered value %q", value)
		}
	}
}

// And the row says how many there are.
func TestCLIContractStatesValidateNotCoveredCount(t *testing.T) {
	row := cliContractRow(t, readFileOrFail(t, cliContractPath), "| `three-element` |")
	result := runValidate(t)

	values, _ := result["notCovered"].([]any)
	if !strings.Contains(row, "判定しない範囲の4値") {
		t.Errorf("the contract does not state validate's notCovered count of 4")
	}
	if len(values) != 4 {
		t.Errorf("validate emits %d notCovered values; the contract says 4", len(values))
	}
}

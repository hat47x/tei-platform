package main

import (
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// `crudConflictStatus` is emitted by FIVE projections (validate, crud, crud-snapshot,
// crud-cell, cross-reference), but the CLI contract described it only inside
// validate's field list (and, later, crud-snapshot). A consumer reading `crud` alone
// could not know the value exists there — and that value is exactly what says
// "a declared CRUD and a derived operation set disagree about a pair".
//
// These expectations pin the emitter list to the runtime, so a projection that starts
// or stops emitting the field cannot leave the contract behind.

// projectionsCarryingCRUDConflictStatus is documented in the contract row.
var projectionsCarryingCRUDConflictStatus = []string{
	"validate", "crud", "crud-snapshot", "crud-cell", "cross-reference",
}

// The contract names each projection that carries crudConflictStatus.
func TestCLIContractNamesEveryCRUDConflictStatusEmitter(t *testing.T) {
	row := cliContractRow(t, readFileOrFail(t, cliContractPath), "| `three-element` |")

	sentence := "`crudConflictStatus`は`validate`・`crud`・`crud-snapshot`・`crud-cell`・`cross-reference`の5投影が持つ"
	if !strings.Contains(row, sentence) {
		t.Errorf("the contract does not state which projections carry crudConflictStatus; expected %q", sentence)
	}
}

// And every named projection really emits the field with one of the two closed values.
func TestCRUDConflictStatusEmittersMatchTheRuntime(t *testing.T) {
	fp := modelFingerprintOf(t, selfModelPath)

	closed := map[string]bool{}
	for _, status := range threeelement.CRUDConflictStatuses() {
		closed[status] = true
	}
	if len(closed) != 2 {
		t.Fatalf("expected a 2-value closed set, got %v", closed)
	}

	for _, name := range projectionsCarryingCRUDConflictStatus {
		args := []string{name}
		switch name {
		case "crud-cell":
			args = append(args, "-model", selfModelPath,
				"-expected-fingerprint", fp,
				"-function", "validate", "-data", "validationReport")
		default:
			args = append(args, "-model", selfModelPath)
		}

		result := decodeAuthorityResult(t, args...)
		value, present := result["crudConflictStatus"].(string)
		if !present || value == "" {
			t.Errorf("%q no longer emits crudConflictStatus; the contract sentence is stale", name)
			continue
		}
		if !closed[value] {
			t.Errorf("%q emitted crudConflictStatus %q, which is not in the closed set", name, value)
		}
	}
}

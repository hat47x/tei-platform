package main

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// `crudConflictStatus` answers "does a declared CRUD and a derived operation set
// disagree about this pair?" — the source calls it a value a consumer MUST branch on
// rather than guess from an empty ContradictoryCRUDs list. The CLI contract stated
// only "2値の閉集合 `CRUDConflictStatuses()`" with no names, so a consumer could not
// branch without reading Go source.
//
// These expectations pin the two values to the contract and to the accessor.

// The contract names both members of the closed set.
func TestCLIContractNamesCRUDConflictStatusValues(t *testing.T) {
	row := cliContractRow(t, readFileOrFail(t, cliContractPath), "| `three-element` |")

	for _, value := range []string{"no-conflicts-detected", "conflicts-require-review"} {
		if !strings.Contains(row, "`"+value+"`") {
			t.Errorf("the contract's three-element row does not name crudConflictStatus value %q", value)
		}
	}
}

// The accessor the contract points at really returns those two values.
func TestCRUDConflictStatusesAreTheTwoNamedValues(t *testing.T) {
	statuses := threeelement.CRUDConflictStatuses()
	if len(statuses) != 2 {
		t.Fatalf("CRUDConflictStatuses has %d values; the contract says a 2値の閉集合: %v", len(statuses), statuses)
	}
	seen := map[string]bool{}
	for _, status := range statuses {
		seen[status] = true
	}
	for _, want := range []string{"no-conflicts-detected", "conflicts-require-review"} {
		if !seen[want] {
			t.Errorf("CRUDConflictStatuses lacks %q; got %v", want, statuses)
		}
	}
}

// And every emitted crudConflictStatus is one of them.
func TestEmittedCRUDConflictStatusIsAMember(t *testing.T) {
	raw := runThreeElementRaw(t, "validate", "-model", selfModelPath)
	var envelope struct {
		Result struct {
			CRUDConflictStatus string `json:"crudConflictStatus"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decode validate: %v", err)
	}
	if envelope.Result.CRUDConflictStatus == "" {
		t.Fatalf("validate wrote no crudConflictStatus")
	}

	seen := map[string]bool{}
	for _, status := range threeelement.CRUDConflictStatuses() {
		seen[status] = true
	}
	if !seen[envelope.Result.CRUDConflictStatus] {
		t.Fatalf("validate emitted crudConflictStatus %q, which is not in the closed set %v",
			envelope.Result.CRUDConflictStatus, threeelement.CRUDConflictStatuses())
	}
}

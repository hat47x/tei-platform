package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// `crud-snapshot` exists so a consumer can tie each CRUD cell back to the
// declarations it came from WITHOUT joining across two reads: `rows` and `origins`
// come from the same snapshot and are index-aligned. The CLI contract mentioned the
// subcommand only in a version list, so that pairing rule was invisible — a consumer
// could join a cell from one snapshot to origins from another by FunctionID/DataID
// alone.
//
// These expectations pin the shape and the alignment.

// runCRUDSnapshot runs crud-snapshot and returns its decoded result. (The name
// `crudSnapshotResult` is already a decode TYPE in the sibling test.)
func runCRUDSnapshot(t *testing.T) map[string]any {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"crud-snapshot", "-model", selfModelPath}, &out)
	if err != nil {
		t.Fatalf("crud-snapshot: %v", err)
	}
	if exit != 0 {
		t.Fatalf("crud-snapshot exited %d: %s", exit, out.String())
	}
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode crud-snapshot: %v", err)
	}
	if envelope.Result == nil {
		t.Fatalf("crud-snapshot wrote no result")
	}
	return envelope.Result
}

// The contract describes crud-snapshot's shape and the same-snapshot rule.
func TestCLIContractDescribesCRUDSnapshot(t *testing.T) {
	row := cliContractRow(t, readFileOrFail(t, cliContractPath), "| `three-element` |")

	// Array fields are written as `name[]` in the contract.
	for _, need := range []struct {
		fields []string
		why    string
	}{
		{[]string{"`origins`", "`origins[]`"}, "the origin list must be named"},
		{[]string{"`facts`", "`facts[]`"}, "the per-cell declarations must be named"},
		{[]string{"`modelFingerprint`"}, "the snapshot identity must be named"},
	} {
		found := false
		for _, variant := range need.fields {
			if strings.Contains(row, variant) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("the contract's three-element row does not contain %v (%s)", need.fields, need.why)
		}
	}

	for _, need := range []struct {
		text string
		why  string
	}{
		{"同じ1回の読み取りから作る", "the same-snapshot rule must be stated"},
		{"別スナップショットの`origins`と接ぎ木してはならない", "the cross-snapshot join must be forbidden"},
	} {
		if !strings.Contains(row, need.text) {
			t.Errorf("the contract's three-element row does not contain %q (%s)", need.text, need.why)
		}
	}
}

// And rows and origins really are the same length and index-aligned.
func TestCRUDSnapshotRowsAndOriginsAreIndexAligned(t *testing.T) {
	result := runCRUDSnapshot(t)

	rows, _ := result["rows"].([]any)
	origins, _ := result["origins"].([]any)
	if len(rows) == 0 {
		t.Fatalf("crud-snapshot produced no rows")
	}
	if len(rows) != len(origins) {
		t.Fatalf("rows has %d entries but origins has %d; the contract says they come from one snapshot", len(rows), len(origins))
	}
	for i := range rows {
		row, _ := rows[i].(map[string]any)
		origin, _ := origins[i].(map[string]any)
		if row == nil || origin == nil {
			t.Fatalf("entry %d is not an object", i)
		}
		if row["functionId"] != origin["functionId"] || row["dataId"] != origin["dataId"] {
			t.Fatalf("entry %d mismatches: row=%v/%v origin=%v/%v", i,
				row["functionId"], row["dataId"], origin["functionId"], origin["dataId"])
		}
	}
}

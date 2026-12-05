package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// The CLI contract's three-element row said that `history` and `review-aggregate`
// both "read the merge response and several review documents". Only
// `review-aggregate` does that: `history` reads an ordered sequence of model
// snapshots and reports how element identity changed. A consumer reading the contract
// would pass the wrong inputs to `history`.
//
// These expectations compare the contract's prose for `history` with what the command
// actually emits.

// historyResult runs history and returns its decoded result.
func historyResult(t *testing.T) map[string]any {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"history", "-model", selfModelPath}, &out)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if exit != 0 {
		t.Fatalf("history exited %d: %s", exit, out.String())
	}
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if envelope.Result == nil {
		t.Fatalf("history wrote no result")
	}
	return envelope.Result
}

// The contract names history's own result fields.
func TestCLIContractDescribesHistory(t *testing.T) {
	raw := readFileOrFail(t, cliContractPath)
	row := cliContractRow(t, raw, "| `three-element` |")

	result := historyResult(t)
	for key := range result {
		if key == "schemaVersion" || key == "authorityLimits" {
			continue // named generally, and by every projection
		}
		// The contract writes array fields as `name[]`.
		if !strings.Contains(row, "`"+key+"`") && !strings.Contains(row, "`"+key+"[]`") {
			t.Errorf("the contract's three-element row does not name history's result field %q", key)
		}
	}
}

// The contract no longer attributes review-aggregate's behaviour to history.
func TestCLIContractDoesNotMisattributeHistory(t *testing.T) {
	raw := readFileOrFail(t, cliContractPath)
	row := cliContractRow(t, raw, "| `three-element` |")

	// The old wrong sentence names history together with review-aggregate as reading
	// merge responses. `history` reads model snapshots instead.
	if strings.Contains(row, "`history`・`review-aggregate`") {
		t.Errorf("the contract groups history with review-aggregate; history reads model snapshots, not review documents")
	}
	// And it should say history reads repeated -model snapshots.
	if !strings.Contains(row, "複数のモデルsnapshot") && !strings.Contains(row, "モデルsnapshotを読み") {
		t.Errorf("the contract does not say history reads model snapshots")
	}
}

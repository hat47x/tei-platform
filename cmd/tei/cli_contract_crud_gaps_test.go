package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// `crud-gaps` is the only projection whose EMPTY result needs an explanation: an
// empty `gaps` list means "every declared function-to-data reference has a CRUD
// definition with a read", which is not "the model is complete" and not "the access
// is implemented". The command says so in `emptyMeans`, but the CLI contract named
// neither the command nor that field — a consumer reading only the contract would
// take an empty list for a clean bill.
//
// These expectations tie the contract to the command's own words.

// crudGapsResult runs crud-gaps and returns its result.
func crudGapsResult(t *testing.T) map[string]any {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"crud-gaps", "-model", selfModelPath}, &out)
	if err != nil {
		t.Fatalf("crud-gaps: %v", err)
	}
	if exit != 0 {
		t.Fatalf("crud-gaps exited %d: %s", exit, out.String())
	}
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode crud-gaps: %v", err)
	}
	if envelope.Result == nil {
		t.Fatalf("crud-gaps wrote no result")
	}
	return envelope.Result
}

// The contract describes crud-gaps and names the fields a consumer must read.
func TestCLIContractDescribesCRUDGaps(t *testing.T) {
	row := cliContractRow(t, readFileOrFail(t, cliContractPath), "| `three-element` |")

	for _, need := range []struct {
		text string
		why  string
	}{
		{"`crud-gaps`", "the subcommand must be named"},
		{"`gaps`", "the list a consumer reads must be named"},
		{"`emptyMeans`", "the field that explains an empty list must be named"},
		{"モデルの完成でも実装の証明でもない", "an empty list must not read as a clean bill"},
	} {
		if !strings.Contains(row, need.text) {
			t.Errorf("the contract's three-element row does not contain %q (%s)", need.text, need.why)
		}
	}
}

// And the contract quotes emptyMeans truthfully: the command really does say it.
func TestCRUDGapsEmptyMeansMatchesItsClaim(t *testing.T) {
	result := crudGapsResult(t)
	means, ok := result["emptyMeans"].(string)
	if !ok || means == "" {
		t.Fatalf("crud-gaps wrote no emptyMeans string")
	}
	// The contract's paraphrase says the empty list is not completion nor implementation.
	if !strings.Contains(means, "does not mean") {
		t.Errorf("emptyMeans = %q; the contract says it distinguishes an empty list from completeness, which this wording does not", means)
	}
}

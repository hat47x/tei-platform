package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// `obligations` is the widest projection (219 obligations on the self-model) and the
// one most easily over-read: a listed obligation is a CANDIDATE derived from the
// model, not an accepted requirement, and an unlisted one may still be required by
// someone the model does not record. The command says all this in `authorityLimits`,
// but the CLI contract did not name the subcommand at all.
//
// These expectations tie the contract to the command's own output shape and limits.

// obligationsResult runs obligations and returns its decoded result.
func obligationsResult(t *testing.T) map[string]any {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"obligations", "-model", selfModelPath}, &out)
	if err != nil {
		t.Fatalf("obligations: %v", err)
	}
	if exit != 0 {
		t.Fatalf("obligations exited %d: %s", exit, out.String())
	}
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode obligations: %v", err)
	}
	if envelope.Result == nil {
		t.Fatalf("obligations wrote no result")
	}
	return envelope.Result
}

// The contract describes obligations and names the fields and limits a consumer needs.
func TestCLIContractDescribesObligations(t *testing.T) {
	row := cliContractRow(t, readFileOrFail(t, cliContractPath), "| `three-element` |")

	for _, need := range []struct {
		text string
		why  string
	}{
		{"`obligations`", "the subcommand must be named"},
		{"`obligations`はモデルが課す検証義務の候補を返す", "what it returns must be stated"},
		{"`byKind`", "the summary breakdown must be named"},
		{"`byStatus`", "the status breakdown must be named"},
		{"候補は受領済みの要件ではない", "a candidate must not read as an accepted requirement"},
		{"一覧に載る義務はモデルの完成を意味せず", "a listed obligation must not read as completeness"},
		{"`runtime-state`", "the notCovered values must be named"},
	} {
		if !strings.Contains(row, need.text) {
			t.Errorf("the contract's three-element row does not contain %q (%s)", need.text, need.why)
		}
	}
}

// The six obligation kinds the contract lists are the ones the command emits.
func TestObligationKindsInTheContractAreTheEmittedOnes(t *testing.T) {
	result := obligationsResult(t)

	kindCounts, ok := result["summary"].(map[string]any)
	if !ok {
		t.Fatalf("obligations wrote no summary object")
	}
	byKind, ok := kindCounts["byKind"].(map[string]any)
	if !ok {
		t.Fatalf("obligations wrote no byKind breakdown")
	}

	row := cliContractRow(t, readFileOrFail(t, cliContractPath), "| `three-element` |")
	for kind := range byKind {
		if !strings.Contains(row, "`"+kind+"`") {
			t.Errorf("the contract does not name the obligation kind %q that the command emits", kind)
		}
	}
}

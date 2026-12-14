package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/typemapping"
)

// Measured across every Workspace `reference/` and `examples/` hold
// (plan/evidence/ALL_SHIPPED_WORKSPACES_DISAGREE_IN_28_PLACES_2026-12-08),
// exactly five disagree with the table's proposal, in 28 places total:
//
//	model-driven-pattern/workspace  13
//	examples/stock-ledger            6
//	examples/shop-catalog            4
//	reference/workspace              4
//	reference/standard-crud/workspace 1
//
// The other 18 workspaces agree everywhere. Every one of the 28 is
// `declared-convention` — never `exact` — and there are only two kinds:
// int64->varchar (22, an identifier kept in an integer column) and
// varchar->text (6, text kept in a length-bounded column).
//
// That the count of `exact` disagreements is ZERO is the invariant worth pinning:
// the table's `exact` claims and the shipped declarations do not collide. The
// expected counts below are written from the measurement.
func TestExactlyFiveShippedWorkspacesDisagreeWithTheProposal(t *testing.T) {
	cases := []struct {
		name  string
		root  string
		count int
	}{
		{"reference/model-driven-pattern/workspace", filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace"), 13},
		{"examples/stock-ledger", filepath.Join("..", "..", "examples", "stock-ledger"), 10},
		{"examples/shop-catalog", filepath.Join("..", "..", "examples", "shop-catalog"), 4},
		{"reference/workspace", filepath.Join("..", "..", "reference", "workspace"), 4},
		{"reference/standard-crud/workspace", filepath.Join("..", "..", "reference", "standard-crud", "workspace"), 1},
	}

	for _, c := range cases {
		outPath := filepath.Join(t.TempDir(), "type-storage.json")
		if err := runTypeStorageCommand(c.root, "", outPath); err != nil {
			t.Fatalf("%s: type-storage: %v", c.name, err)
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatal(err)
		}
		var answer storageProposal
		if err := json.Unmarshal(raw, &answer); err != nil {
			t.Fatalf("%s: the answer is not JSON: %v", c.name, err)
		}
		if answer.Workspace == nil {
			t.Fatalf("%s: no workspace answer", c.name)
		}
		if got := len(answer.Workspace.StoredButNotProposed); got != c.count {
			t.Errorf("%s disagrees in %d places; the measured count is %d (%v)",
				c.name, got, c.count, answer.Workspace.StoredButNotProposed)
		}
		// No shipped disagreement is `exact`, and only the two measured kinds
		// occur.
		for _, d := range answer.Workspace.StoredButNotProposed {
			if d.Meaning == typemapping.MeaningExact {
				t.Errorf("%s: %s is reported as exact; the measured meaning is declared-convention",
					c.name, d.Attribute)
			}
			if d.Meaning != typemapping.MeaningDeclaredConvention {
				t.Errorf("%s: %s has meaning %q; the measured meaning is declared-convention",
					c.name, d.Attribute, d.Meaning)
			}
			got := string(d.Stored) + "->" + string(d.Proposed)
			if got != string(persistence.StorageInt64)+"->"+string(persistence.StorageVarchar) &&
				got != string(persistence.StorageVarchar)+"->"+string(persistence.StorageText) {
				t.Errorf("%s: %s drifts as %s; the measured kinds are int64->varchar and varchar->text",
					c.name, d.Attribute, got)
			}
		}
	}
}

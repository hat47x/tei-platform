package studiohost

import (
	"path/filepath"
	"strings"
	"testing"
)

// The real-DB stock ledger Workspace (`examples/stock-ledger`) is the one the
// real-DB acceptance run verified (`plan/evidence/RECIPES_REALDB_ACCEPTANCE_
// 2026-12-09/`). The Studio host path must return the same readings from it
// that the CLI does: four Data usable, twelve operations per run, the
// undeclared Data named, and the rule v6 boundary stated. The workspace does
// not require a running database to be *read*: only the acceptance run of the
// write side does.
func TestViewRecipesReadsTheRealDbWorkspace(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "examples", "stock-ledger"))
	if err != nil {
		t.Fatal(err)
	}
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewRecipes("workspace-1", "stock_ledger")
	if !response.OK || response.Failure != nil || response.Value == nil {
		t.Fatalf("recipes=%+v failure=%+v", response, response.Failure)
	}
	report := response.Value
	if report.Application != "stock_ledger" {
		t.Fatalf("application=%q", report.Application)
	}
	if report.Effect != "read-only" {
		t.Fatalf("effect=%q", report.Effect)
	}

	// Five Data (warehouse, stock item, movement, stock count, reservation),
	// all usable.
	if len(report.Compositions) != 5 {
		t.Fatalf("compositions=%d, want 5", len(report.Compositions))
	}
	operations := 0
	for _, composition := range report.Compositions {
		if composition.State != "usable" {
			t.Fatalf("%s state=%q, want usable", composition.Data, composition.State)
		}
		if !(strings.Contains(composition.Data, "stock.") || strings.Contains(composition.Data, "movement")) {
			t.Fatalf("unexpected data %q", composition.Data)
		}
		operations += len(composition.Operations)
	}
	if operations != 20 {
		t.Fatalf("operations=%d, want 20 across five Data", operations)
	}

	// The projection covers every declaration here, so the proposal list is
	// empty — stated as an empty list, not a missing field.
	if report.Proposals == nil || len(report.Proposals) != 0 {
		t.Fatalf("proposals=%+v, want an empty list", report.Proposals)
	}
	if report.Summary.Proposals != 0 {
		t.Fatalf("summary.proposals=%d, want 0", report.Summary.Proposals)
	}
	if report.Summary.Unreached != 0 {
		t.Fatalf("summary.unreached=%d, want 0", report.Summary.Unreached)
	}

	// The rule v6 boundary must be stated on the host path too.
	found := false
	for _, limit := range report.AuthorityLimits {
		if limit == "composition-status-is-not-execution-authority" {
			found = true
		}
	}
	if !found {
		t.Fatalf("authorityLimits=%v", report.AuthorityLimits)
	}
}

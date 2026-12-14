package studiohost

import (
	"path/filepath"
	"testing"
)

// The shipped example Workspace `examples/shop-catalog` is the second real
// Workspace the projection was verified on (the raw readings are recorded in
// `plan/evidence/RECIPES_REALDB_ACCEPTANCE_2026-12-09/raw/recipes-shop-
// catalog.json`). The Studio host path must return the same readings from it
// that the CLI does: three Data usable, twelve operations, no unreached
// declarations, no proposals, and the rule v6 boundary stated. The workspace
// does not require a running database to be *read*: only running the write
// side does.
func TestViewRecipesReadsTheShippedShopCatalogWorkspace(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "examples", "shop-catalog"))
	if err != nil {
		t.Fatal(err)
	}
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewRecipes("workspace-1", "shop_catalog")
	if !response.OK || response.Failure != nil || response.Value == nil {
		t.Fatalf("recipes=%+v failure=%+v", response, response.Failure)
	}
	report := response.Value
	if report.Application != "shop_catalog" {
		t.Fatalf("application=%q", report.Application)
	}
	if report.Effect != "read-only" {
		t.Fatalf("effect=%q", report.Effect)
	}

	// Three Data, all usable, twelve operations across the application.
	if len(report.Compositions) != 3 {
		t.Fatalf("compositions=%d, want 3", len(report.Compositions))
	}
	operations := 0
	for _, composition := range report.Compositions {
		if composition.State != "usable" {
			t.Fatalf("%s state=%q, want usable", composition.Data, composition.State)
		}
		operations += len(composition.Operations)
	}
	if operations != 12 {
		t.Fatalf("operations=%d, want 12 across three Data", operations)
	}

	// Every declaration is covered here, so both the unreached list and the
	// proposal list are empty — stated as empty lists, not missing fields.
	if report.Proposals == nil || len(report.Proposals) != 0 {
		t.Fatalf("proposals=%+v, want an empty list", report.Proposals)
	}
	if report.Summary.Proposals != 0 {
		t.Fatalf("summary.proposals=%d, want 0", report.Summary.Proposals)
	}
	if report.Summary.Unreached != 0 {
		t.Fatalf("summary.unreached=%d, want 0", report.Summary.Unreached)
	}
	if report.Summary.Undeclared != 0 {
		t.Fatalf("summary.undeclared=%d, want 0: every Data is declared here", report.Summary.Undeclared)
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

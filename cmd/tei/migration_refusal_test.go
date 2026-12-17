package main

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/workspace"
)

// `tei migration-apply` takes `-version` and `-instance`. A caller that mistypes
// either gets a refusal; the refusal must name the values that would have worked,
// because neither is derivable from what was typed.
//
// The expectations are written from the Workspace/environments this test builds.
func TestTheMigrationRefusalsNameTheValuesThatWork(t *testing.T) {
	t.Run("unknown version", func(t *testing.T) {
		loaded := workspace.Result{World: ir.World{Migrations: []migration.Definition{
			{ID: "20261212_001"},
			{ID: "20261212_002"},
		}}}
		message := noDeclaredMigrationMessage(loaded, "20261212_999")
		if !strings.Contains(message, "20261212_999") {
			t.Fatalf("the refusal does not name the version asked for: %s", message)
		}
		for _, declared := range []string{"20261212_001", "20261212_002"} {
			if !strings.Contains(message, declared) {
				t.Fatalf("the refusal does not name the declared migration %s: %s", declared, message)
			}
		}
		if strings.Index(message, "20261212_001") > strings.Index(message, "20261212_002") {
			t.Fatalf("the refusal lists the migrations out of order: %s", message)
		}
	})

	t.Run("unknown version in a workspace with no migration", func(t *testing.T) {
		message := noDeclaredMigrationMessage(workspace.Result{}, "20261212_999")
		if !strings.Contains(message, "declares no migration at all") {
			t.Fatalf("the refusal does not say the Workspace declares no migration: %s", message)
		}
	})

	t.Run("unknown instance", func(t *testing.T) {
		environments := []environment.Environment{
			{ID: "production", Instances: []environment.DatabaseInstance{
				{ID: "sales_core.prod", Definition: "sales_core"},
			}},
			{ID: "development", Instances: []environment.DatabaseInstance{
				{ID: "sales_core.dev", Definition: "sales_core"},
				{ID: "stock_core.dev", Definition: "stock_core"},
			}},
		}
		message := noInstanceMessage(environments, core.CanonicalID("sales_core"), "sales_core.devv")
		if !strings.Contains(message, "sales_core.devv") {
			t.Fatalf("the refusal does not name the instance asked for: %s", message)
		}
		// The instances of the migration's own database are the alternatives.
		for _, declared := range []string{"sales_core.dev (development)", "sales_core.prod (production)"} {
			if !strings.Contains(message, declared) {
				t.Fatalf("the refusal does not name the declared instance %q: %s", declared, message)
			}
		}
		// Another database's instance is not an alternative here.
		if strings.Contains(message, "stock_core.dev") {
			t.Fatalf("the refusal names another database's instance: %s", message)
		}
	})

	t.Run("no instance at all", func(t *testing.T) {
		message := noInstanceMessage(nil, core.CanonicalID("sales_core"), "sales_core.dev")
		if !strings.Contains(message, "declares no database-instance") {
			t.Fatalf("the refusal does not say the Workspace declares no instance: %s", message)
		}
	})
}

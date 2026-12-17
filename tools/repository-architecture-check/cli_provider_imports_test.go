package architecturecheck

import (
	"strings"
	"testing"
)

const cliDriverRegistration = "cmd/tei/builtin_providers.go"

// TestCLIProviderImportRatchet fixes the remaining direct source edges (#8558).
// It deliberately does not assert that the linked CLI is free of drivers or
// provider implementations. Remove exceptions as the callers are migrated.
func TestCLIProviderImportRatchet(t *testing.T) {
	root, module := repoRootAndModule(t)
	edges, err := productionImportsWithin(root, "cmd/tei")
	if err != nil {
		t.Fatal(err)
	}
	postgres := module + "/internal/database/providers/postgres"
	sqlite := module + "/internal/database/providers/sqlite"
	const pgx = "github.com/jackc/pgx/v5"
	allowed := map[string]map[string]bool{
		"cmd/tei/builtin_providers.go":            {postgres: true, sqlite: true},
		"cmd/tei/cli_change_classification.go":    {postgres: true},
		"cmd/tei/cli_db_callables.go":             {postgres: true},
		"cmd/tei/cli_migration_apply.go":          {postgres: true},
		"cmd/tei/cli_migration_apply_declared.go": {pgx: true, pgx + "/stdlib": true},
		"cmd/tei/dbcheck.go":                      {pgx: true},
		"cmd/tei/main.go":                         {postgres: true},
	}
	registrations := map[string]int{pgx + "/stdlib": 0, "modernc.org/sqlite": 0}
	for _, edge := range edges {
		if !cliProviderImport(edge.path, module) {
			continue
		}
		if _, required := registrations[edge.path]; required && edge.file == cliDriverRegistration && edge.alias == "_" {
			registrations[edge.path]++
			continue
		}
		if edge.alias == "_" || !allowed[edge.file][edge.path] {
			t.Errorf("%s: unexpected direct Provider/driver import %q (alias %q); use the CLI composition boundary", edge.file, edge.path, edge.alias)
		}
	}
	for path, count := range registrations {
		if count != 1 {
			t.Errorf("%s: found %d blank imports of %q; want exactly one", cliDriverRegistration, count, path)
		}
	}
}

func cliProviderImport(path, module string) bool {
	for _, prefix := range []string{module + "/internal/database/providers", "github.com/jackc/pgx", "modernc.org/sqlite"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

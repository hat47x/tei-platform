package migration_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/database/providers/sqlite"
	"tei/internal/environment"
)

// The examples of the Owner's decision in #7154, observed from real SQLite files:
// a plan never changes the table a generated application uses as its history.
func TestObservedSQLiteHistoryIsNeverChanged(t *testing.T) {
	observe := func(t *testing.T, statements string) physical.SchemaSnapshot {
		t.Helper()
		db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "app.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(statements); err != nil {
			t.Fatal(err)
		}
		instance := environment.DatabaseInstance{ID: core.MustCanonicalID("sales.dev"), Definition: core.MustCanonicalID("sales"), Provider: environment.ProviderSQLite}
		snapshot, err := provider.Introspect(context.Background(), sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}, instance)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	const (
		none     = `SELECT 1;`
		history  = `CREATE TABLE tei_migration_history (version TEXT PRIMARY KEY, checksum TEXT NOT NULL, applied_at TEXT NOT NULL, tool TEXT NOT NULL);`
		capitals = `CREATE TABLE TEI_MIGRATION_HISTORY (VERSION TEXT PRIMARY KEY, CHECKSUM TEXT NOT NULL, APPLIED_AT TEXT NOT NULL, TOOL TEXT NOT NULL);`
		extra    = history + `ALTER TABLE tei_migration_history ADD COLUMN note TEXT;`
		number   = `CREATE TABLE tei_migration_history (version INTEGER PRIMARY KEY, checksum TEXT NOT NULL, applied_at TEXT NOT NULL, tool TEXT NOT NULL);`
		keyless  = `CREATE TABLE tei_migration_history (version TEXT, checksum TEXT NOT NULL, applied_at TEXT NOT NULL, tool TEXT NOT NULL);`
		indexed  = history + `CREATE INDEX history_tool_idx ON tei_migration_history (tool);`
		unique   = `CREATE TABLE tei_migration_history (version TEXT PRIMARY KEY, checksum TEXT NOT NULL, applied_at TEXT NOT NULL, tool TEXT NOT NULL, UNIQUE (tool));`
		business = `CREATE TABLE tei_migration_history (id INTEGER PRIMARY KEY, note TEXT);`
	)
	for _, tc := range []struct {
		name, declared, actual string
		refused                bool
	}{
		{"undeclared, the history", none, history, false},
		{"undeclared, one more column", none, extra, false},
		{"declared the same", history, history, false},
		{"declared the same in capitals", capitals, history, false},
		{"declared the same with one more column", extra, extra, false},
		{"declared one more column", extra, history, true},
		{"declared one column less", history, extra, true},
		{"declared another type", number, history, true},
		{"declared no primary key", keyless, history, true},
		{"declared an index", indexed, history, true},
		{"declared no index", history, indexed, true},
		{"declared a unique constraint", unique, history, true},
		{"declared no unique constraint", history, unique, true},
		{"declared a business table", business, history, true},
		{"declared a business table, one more column", business, extra, true},
		{"a business table on both sides", business, business, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diff, err := migration.CompareApplicationSchema(observe(t, tc.declared), observe(t, tc.actual), environment.ProviderSQLite)
			if tc.refused {
				if err == nil || !strings.Contains(err.Error(), "migration history") {
					t.Fatalf("want a refusal: %+v, %v", diff, err)
				}
			} else if err != nil || len(diff.Changes) != 0 {
				t.Fatalf("want no change: %+v, %v", diff, err)
			}
		})
	}
}

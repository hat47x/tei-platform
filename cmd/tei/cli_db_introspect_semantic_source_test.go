package main

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/workspace"
)

// TestDBIntrospectSemanticSourceLoadsAsAWorkspaceSource fixes the claim the
// flag itself makes: `tei db-introspect -semantic-source` renders "Workspace
// source text that `tei validate` can load". Nothing pinned that claim, and it
// did not hold.
//
// I measured it on a real SQLite catalog: the rendered source stated the
// foreign key's target attribute as `customers_customer_id`, while the
// projected attribute was `main_customers_customer_id`, and `tei validate`
// refused the file with UNKNOWN_SEMANTIC_RELATION_KEY_TARGET_ATTRIBUTE. A
// model built from an existing database could not be read back, so it could
// not be reviewed, and the plan that says "this table is a candidate" had no
// model to show.
//
// The database is a real SQLite file, so the catalog, the columns and the
// foreign key come from SQLite itself. The expectation is the loader's answer:
// the rendered text has to load as a Workspace.
func TestDBIntrospectSemanticSourceLoadsAsAWorkspaceSource(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE customers (
			customer_id INTEGER PRIMARY KEY,
			customer_name TEXT NOT NULL
		);
		CREATE TABLE orders (
			order_id INTEGER PRIMARY KEY,
			customer_id INTEGER NOT NULL REFERENCES customers(customer_id),
			total NUMERIC
		);
	`); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runDBIntrospect(context.Background(), "sqlite", dsn, &out, true, true); err != nil {
		t.Fatalf("db-introspect: %v", err)
	}
	rendered := out.String()
	if !strings.Contains(rendered, "relation ") {
		t.Fatalf("the rendered source states no relation, so the test proves nothing:\n%s", rendered)
	}
	// The key names the target attribute the projection declares. The symbol is
	// what the loader resolves, so the source states the symbol.
	if !strings.Contains(rendered, "key sqlite.orders.customer_id -> sqlite.customers.customer_id") {
		t.Fatalf("the rendered key does not name the declared target attribute:\n%s", rendered)
	}

	// Load the rendered text as a Workspace: the claim is about the loader, not
	// about the text.
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: introspect_source\nformatVersion: 1\nsources:\n  - semantic\n")
	if err := os.MkdirAll(filepath.Join(root, "semantic"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "projected.tei"), []byte(rendered), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.Load(root); err != nil {
		t.Fatalf("the rendered source does not load as a Workspace source:\n%s\n\n%v", rendered, err)
	}
}

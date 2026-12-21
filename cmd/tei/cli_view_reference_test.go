package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/workspace"
)

const referenceFixture = "../../testdata/reuse-falsification/delivery-candidate/a"

func referenceFixtureCopy(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "a")
	if err := copyTree(referenceFixture, dst); err != nil {
		t.Fatalf("cannot copy the fixture: %v", err)
	}
	return dst
}

func loadReferenceFixture(t *testing.T, root string) workspace.Result {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("cannot load the fixture: %v", err)
	}
	return loaded
}

// Everything that needs no database is refused before the connection is
// opened: the unset DSN would otherwise be the first error.
func TestViewReferenceRefusesBeforeConnecting(t *testing.T) {
	t.Setenv("TEI_VIEW_PG_DSN", "")
	app, pattern, env := core.CanonicalID("sale_entry"), core.CanonicalID("sale_entry.customer_reference"), core.CanonicalID("development")
	loaded := loadReferenceFixture(t, referenceFixture)
	if _, err := readReferenceRows(loaded.World, app, pattern, env, map[string]string{}); !errors.Is(err, errViewEnvironmentInput) || !strings.Contains(err.Error(), "sale.order.customer_id") {
		t.Fatalf("a missing key input must be refused naming the key attribute: %v", err)
	}
	if _, err := readReferenceRows(loaded.World, app, pattern, env, map[string]string{"sale.order.customer_id": "C-1", "sale.customer.name": "Hanako"}); !errors.Is(err, errViewEnvironmentInput) {
		t.Fatalf("an -input that is not a key attribute must be refused, not used as a substitute key: %v", err)
	}
	// A relation with no key is not completed from the target's primary key.
	root := referenceFixtureCopy(t)
	order := filepath.Join(root, "semantic", "sale", "order.tei")
	text, err := os.ReadFile(order)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, line := range strings.Split(string(text), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "key ") {
			kept = append(kept, line)
		}
	}
	if err := os.WriteFile(order, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	keyless := loadReferenceFixture(t, root)
	_, err = readReferenceRows(keyless.World, app, pattern, env, map[string]string{"sale.order.customer_id": "C-1"})
	if err == nil || !strings.Contains(err.Error(), "declares no key") || strings.Contains(err.Error(), "TEI_VIEW_PG_DSN") {
		t.Fatalf("a keyless relation must be refused before connecting, with the reason: %v", err)
	}
}

// The declared result cardinality decides the read on a real PostgreSQL: one
// row by key, a violation (none, or more than the contract allows) is an error
// and never the first row, and the table is unchanged by the read.
func TestViewReferenceHonoursResultCardinalityOnRealPostgreSQL(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the reference view real PostgreSQL read was not run")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	defer db.Close()
	ctx := context.Background()
	const table = "public.customers"
	for _, statement := range []string{
		"DROP TABLE IF EXISTS " + table,
		"CREATE TABLE " + table + " (customer_id varchar PRIMARY KEY, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar)",
		"INSERT INTO " + table + " (customer_id, name, postal_code) VALUES ('C-1','Hanako','100-0001'), ('C-2','Hanako','200-0002')",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the fixture table: %v", err)
		}
	}
	defer func() { _, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+table) }()
	digest := func() string {
		var out string
		if err := db.QueryRowContext(ctx, "SELECT count(*) || ':' || coalesce(md5(string_agg(t::text, '|' ORDER BY t::text)), '') FROM "+table+" t").Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	loaded := loadReferenceFixture(t, referenceFixture)
	app, pattern, env := core.CanonicalID("sale_entry"), core.CanonicalID("sale_entry.customer_reference"), core.CanonicalID("development")
	read := func(key string) (referenceRead, error) {
		return readReferenceRows(loaded.World, app, pattern, env, map[string]string{"sale.order.customer_id": key})
	}
	before := digest()
	for key, postal := range map[string]string{"C-1": "100-0001", "C-2": "200-0002"} {
		got, err := read(key)
		if err != nil || got.RowCount != 1 || got.Rows[0]["sale.customer.postal_code"] != postal || got.KeyBasis != "primary-key" {
			t.Fatalf("key %s must resolve exactly its own row: %+v err=%v", key, got, err)
		}
	}
	for _, key := range []string{"C-9", "Hanako", "100-0001"} {
		if got, err := read(key); err == nil || !strings.Contains(err.Error(), "0件") {
			t.Fatalf("key %q must violate the one contract, not return another row or an empty answer: %+v err=%v", key, got, err)
		}
	}
	if digest() != before {
		t.Fatal("the read changed the table")
	}
	// A table that no longer honours the declared primary key returns two rows
	// for one key: the contract is violated, the first row is not adopted.
	for _, statement := range []string{
		"DROP TABLE " + table,
		"CREATE TABLE " + table + " (customer_id varchar, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar)",
		"INSERT INTO " + table + " (customer_id, name, postal_code) VALUES ('C-1','First','100-0001'), ('C-1','Second','999-9999')",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	before = digest()
	if got, err := read("C-1"); err == nil || !strings.Contains(err.Error(), "2件") {
		t.Fatalf("two rows for one key must violate the one contract: %+v err=%v", got, err)
	}
	if digest() != before {
		t.Fatal("the read changed the table")
	}
}

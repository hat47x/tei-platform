package postgres_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// A declared decimal width must survive the round trip through the database.
// The observation used to report pg_type.typname alone, which spells both
// numeric and numeric(12,3) as "numeric"; the desired column then never
// matched the column that had just been created, and the diff kept proposing
// to change it. The expectation below is the SQL this test runs.
func TestObservedDecimalWidthMatchesTheDeclaredWidth(t *testing.T) {
	db := throwawayDatabase(t)

	ctx := context.Background()
	if _, err := db.Exec(`
		CREATE DOMAIN public.short AS varchar(5);
		CREATE TABLE public.amounts (
			id bigint PRIMARY KEY,
			with_width numeric(12,3),
			bare numeric,
			label varchar(40),
			open varchar,
			domained public.short
		)`); err != nil {
		t.Fatalf("setup: %v", err)
	}

	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(string(environment.ProviderPostgres)),
		Definition: core.MustCanonicalID(string(environment.ProviderPostgres)),
		Provider:   environment.ProviderPostgres,
	}
	provider := postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: db}}
	actual, err := provider.Introspect(ctx, instance)
	if err != nil {
		t.Fatalf("introspect: %v", err)
	}

	observed := map[string]string{}
	for _, table := range actual.Tables {
		for _, column := range table.Columns {
			observed[column.Name] = column.PhysicalType
		}
	}

	// The declared width is observed. This is the assertion that failed before
	// the fix: both decimal columns came back as "pg_catalog.numeric".
	if got := observed["with_width"]; got != "pg_catalog.numeric(12,3)" {
		t.Fatalf("with_width observed as %q, want pg_catalog.numeric(12,3)", got)
	}
	// A bare decimal has no declared width, so none is invented.
	if got := observed["bare"]; got != "pg_catalog.numeric" {
		t.Fatalf("bare observed as %q, want pg_catalog.numeric", got)
	}
	// A varchar length is declared the same way (storage varchar(40)).
	if got := observed["label"]; got != "pg_catalog.varchar(40)" {
		t.Fatalf("label observed as %q, want pg_catalog.varchar(40)", got)
	}
	if got := observed["open"]; got != "pg_catalog.varchar" {
		t.Fatalf("open observed as %q, want pg_catalog.varchar", got)
	}

	// The Desired Schema that declared the width now converges with what the
	// database reports: no change is proposed for a column that is already
	// exactly as declared.
	desired := physical.SchemaSnapshot{
		Database: actual.Database,
		Tables: []physical.Table{{
			Schema: "public", Name: "amounts", Kind: physical.TableKindTable,
			Columns: []physical.Column{
				{Name: "id", PhysicalType: "pg_catalog.int8", Nullable: false},
				{Name: "with_width", PhysicalType: "pg_catalog.numeric(12,3)", Nullable: true},
				{Name: "bare", PhysicalType: "pg_catalog.numeric", Nullable: true},
				{Name: "label", PhysicalType: "pg_catalog.varchar(40)", Nullable: true},
				{Name: "open", PhysicalType: "pg_catalog.varchar", Nullable: true},
				{Name: "domained", PhysicalType: "public.short", Nullable: true},
			},
			PrimaryKey: []string{"id"},
		}},
	}
	diff, err := schemadiff.Compare(desired.Normalize(), actual.Normalize())
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if len(diff.Changes) != 0 {
		t.Fatalf("the declared schema still drifts from the database it created: %#v", diff.Changes)
	}
	if len(diff.Unresolved) != 0 {
		t.Fatalf("unresolved=%#v", diff.Unresolved)
	}

	// A different declared width is still a real change, so the fix narrows
	// the comparison rather than silencing it.
	narrower := desired
	narrower.Tables = append([]physical.Table(nil), desired.Tables...)
	narrower.Tables[0].Columns = append([]physical.Column(nil), desired.Tables[0].Columns...)
	narrower.Tables[0].Columns[1].PhysicalType = "pg_catalog.numeric(12,2)"
	diff, err = schemadiff.Compare(narrower.Normalize(), actual.Normalize())
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	var altered bool
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.AlterColumn && change.Column != nil && change.Column.Name == "with_width" {
			altered = true
		}
	}
	if !altered {
		t.Fatalf("a changed declared width was not reported: %#v", diff.Changes)
	}
}

func throwawayDatabase(t *testing.T) *sql.DB {
	t.Helper()
	adminDSN := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if adminDSN == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is not set")
	}
	admin, err := sql.Open("pgx", adminDSN)
	if err != nil {
		t.Fatalf("admin connection: %v", err)
	}
	t.Cleanup(func() { admin.Close() })

	name := fmt.Sprintf("tei_typmod_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE DATABASE "` + name + `"`); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() { admin.Exec(`DROP DATABASE IF EXISTS "` + name + `" WITH (FORCE)`) })

	u, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatalf("invalid DSN: %v", err)
	}
	u.Path = "/" + name
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatalf("database connection: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("database ping: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

package postgres

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The on-delete round trip on real PostgreSQL: the declared policy reaches the
// DDL, the DDL is applied to a real disposable database, the introspection
// reads the policy back through pg_constraint's confdeltype, and the observed
// policy is the declared one. The three declared values 窶・cascade, restrict,
// and empty for the database's default 窶・are each fixed, and the whole round
// trip converges.
func TestOnDeletePolicyRoundTripsThroughIntrospectionOnRealPostgres(t *testing.T) {
	const databaseName = "tei_validation_read_e2e"
	dsn := os.Getenv("TEI_VALIDATION_READ_PG_DSN")
	if dsn == "" {
		t.Skip("FK on-delete round trip NOT RUN: TEI_VALIDATION_READ_PG_DSN unset")
	}
	if os.Getenv("TEI_VALIDATION_READ_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create the on-delete tables without the explicit disposable " +
			"database confirmation (want TEI_VALIDATION_READ_PG_CONFIRM_ISOLATED=" + databaseName + ")")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != databaseName {
		t.Fatalf("connected to %q, want %q", actual, databaseName)
	}

	drops := []string{
		"drop table if exists public.on_delete_rt_child_restrict",
		"drop table if exists public.on_delete_rt_child_cascade",
		"drop table if exists public.on_delete_rt_child_none",
		"drop table if exists public.on_delete_rt_parent",
	}
	for _, statement := range drops {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("drop: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range drops {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})

	parent := physical.Table{
		Schema: "public",
		Name:   "on_delete_rt_parent",
		Kind:   physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "id", PhysicalType: "pg_catalog.int8", Nullable: false, Ordinal: 1},
		},
		PrimaryKey: []string{"id"},
	}
	child := func(name, policy string) physical.Table {
		fk := physical.ForeignKey{
			Name:              "on_delete_rt_fk_" + name,
			NameGenerated:     true,
			Columns:           []string{"parent_id"},
			ReferencedSchema:  "public",
			ReferencedTable:   "on_delete_rt_parent",
			ReferencedColumns: []string{"id"},
		}
		if policy != "" {
			fk.OnDelete = policy
		}
		return physical.Table{
			Schema: "public",
			Name:   name,
			Kind:   physical.TableKindTable,
			Columns: []physical.Column{
				{Name: "id", PhysicalType: "pg_catalog.int8", Nullable: false, Ordinal: 1},
				{Name: "parent_id", PhysicalType: "pg_catalog.int8", Nullable: true, Ordinal: 2},
			},
			PrimaryKey:  []string{"id"},
			ForeignKeys: []physical.ForeignKey{fk},
		}
	}
	desired := physical.SchemaSnapshot{
		Database: core.MustCanonicalID("sales_core"),
		Tables: []physical.Table{
			parent,
			child("on_delete_rt_child_cascade", "cascade"),
			child("on_delete_rt_child_restrict", "restrict"),
			child("on_delete_rt_child_none", ""),
		},
	}

	diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
	if err != nil {
		t.Fatal(err)
	}
	statements, err := RenderMigrationSQL(diff)
	if err != nil {
		t.Fatalf("rendering the create statements failed: %v", err)
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("applying\n  %s\nfailed: %v", statement, err)
		}
	}

	inst := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("sales_core.dev"),
		Definition: core.MustCanonicalID("sales_core"),
		Provider:   environment.ProviderPostgres,
	}
	snapshot, err := provider.Introspect(ctx, Provider{Catalog: SQLCatalogReader{DB: db}}, inst)
	if err != nil {
		t.Fatalf("introspection failed: %v", err)
	}

	cases := map[string]string{
		"on_delete_rt_child_cascade":  "cascade",
		"on_delete_rt_child_restrict": "restrict",
		"on_delete_rt_child_none":     physical.OnDeleteNoAction,
	}
	for table, want := range cases {
		var got string
		found := false
		for _, tbl := range snapshot.Tables {
			if tbl.Name != table {
				continue
			}
			for _, fk := range tbl.ForeignKeys {
				got, found = fk.OnDelete, true
			}
		}
		if !found {
			t.Fatalf("no foreign key observed on %s", table)
		}
		if got != want {
			t.Fatalf("%s observed on-delete %q, want %q", table, got, want)
		}
	}

	// The round trip converges: desired and observed no longer differ.
	converged, err := schemadiff.Compare(desired, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if len(converged.Unresolved) > 0 {
		t.Fatalf("unresolved comparisons after the round trip: %#v", converged.Unresolved)
	}
	if len(converged.Changes) > 0 {
		t.Fatalf("the observed schema differs from the desired schema: %#v", converged.Changes)
	}
}

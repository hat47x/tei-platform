package postgres

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The declared on-delete policy reaches the DDL: cascade renders ON DELETE
// CASCADE, restrict renders ON DELETE RESTRICT, and preserve is refused because
// a clause-less key enforces NO ACTION — the opposite of what preserve states.
func TestRenderMigrationSQLCarriesTheOnDeletePolicy(t *testing.T) {
	fkChange := func(policy string) schemadiff.Change {
		return schemadiff.Change{
			Kind: schemadiff.AddForeignKey, Table: "public.child",
			ForeignKey: &physical.ForeignKey{
				Name: "child_parent_fk", Columns: []string{"parent_id"},
				ReferencedSchema: "public", ReferencedTable: "parent",
				ReferencedColumns: []string{"id"}, OnDelete: policy,
			}}
	}
	render := func(policy string) ([]string, error) {
		diff := schemadiff.Diff{Database: "sales_core", Changes: []schemadiff.Change{fkChange(policy)}}
		observation := SchemaObservation{
			Snapshot: physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{
				{Schema: "public", Name: "child", Columns: []physical.Column{
					{Name: "parent_id", PhysicalType: "bigint"},
				}},
			}},
			PartitionObservationComplete: true,
			ConstraintData: []ConstraintDataCheck{{
				Kind: ConstraintDataForeignKey, Table: "public.child",
				Columns: []string{"parent_id"}, ReferencedTable: "public.parent",
				ReferencedColumns: []string{"id"}, Observed: true,
			}},
		}
		return RenderMigrationSQLWithObservation(diff, observation)
	}

	statements, err := render("cascade")
	if err != nil {
		t.Fatalf("cascade: %v", err)
	}
	if !strings.Contains(statements[0], "ON DELETE CASCADE") {
		t.Fatalf("cascade did not reach the clause: %s", statements[0])
	}

	statements, err = render("restrict")
	if err != nil {
		t.Fatalf("restrict: %v", err)
	}
	if !strings.Contains(statements[0], "ON DELETE RESTRICT") {
		t.Fatalf("restrict did not reach the clause: %s", statements[0])
	}

	statements, err = render("")
	if err != nil {
		t.Fatalf("no policy: %v", err)
	}
	if strings.Contains(statements[0], "ON DELETE") {
		t.Fatalf("a key stating no policy must render no clause: %s", statements[0])
	}

	if _, err := render("preserve"); err == nil {
		t.Fatalf("preserve was rendered; rendering it would enforce NO ACTION, the opposite of the stated policy")
	} else if !strings.Contains(err.Error(), "preserve") {
		t.Fatalf("the refusal does not name the policy: %v", err)
	}
}

// Real PostgreSQL: the clause the DDL creates is enforced. Deleting the
// referenced row deletes the referencing rows under cascade, and is refused
// under restrict. This is the observation the correspondence check's carried
// case rests on: the policy is not a comment, it is what the database does.
func TestOnDeletePolicyIsEnforcedByRealPostgres(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ON_DELETE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ON_DELETE_PG_DSN unset")
	}
	if os.Getenv("TEI_ON_DELETE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the on-delete tables without the explicit disposable "+
			"database confirmation (want TEI_ON_DELETE_PG_CONFIRM_ISOLATED=%s)", databaseName)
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
		"drop table if exists public.on_delete_restrict_child",
		"drop table if exists public.on_delete_cascade_child",
		"drop table if exists public.on_delete_parent",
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

	// The statements come from the renderer, so the test observes what TEI
	// ships, not hand-written DDL. Adding a key to an existing table goes through
	// ObserveConstraintData, which counts the existing rows on the live database
	// before the render resolves.
	render := func(fk physical.ForeignKey, table string) string {
		diff := schemadiff.Diff{Database: "sales_core", Changes: []schemadiff.Change{{
			Kind: schemadiff.AddForeignKey, Table: table, ForeignKey: &fk,
		}}}
		base := SchemaObservation{
			Snapshot:                     physical.SchemaSnapshot{Database: "sales_core"},
			Partitions:                   []PartitionRelation{},
			PartitionObservationComplete: true,
		}
		provider := Provider{Catalog: SQLCatalogReader{DB: db}}
		observed, err := provider.ObserveConstraintData(ctx, base, diff)
		if err != nil {
			t.Fatalf("observe %s: %v", table, err)
		}
		statements, err := RenderMigrationSQLWithObservation(diff, observed)
		if err != nil {
			t.Fatalf("render %s: %v", table, err)
		}
		return statements[0]
	}
	exec := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	exec(`create table public.on_delete_parent ("id" bigint primary key)`)
	exec(`create table public.on_delete_cascade_child ("id" bigint primary key, "parent_id" bigint not null)`)
	exec(`create table public.on_delete_restrict_child ("id" bigint primary key, "parent_id" bigint not null)`)
	// The observation's snapshot must describe the tables as they are now, so the
	// readiness assessment sees the child tables exist.
	snapshotTables := func() physical.SchemaSnapshot {
		return physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{
			{Schema: "public", Name: "on_delete_parent", Columns: []physical.Column{
				{Name: "id", PhysicalType: "bigint"}}, PrimaryKey: []string{"id"}},
			{Schema: "public", Name: "on_delete_cascade_child", Columns: []physical.Column{
				{Name: "id", PhysicalType: "bigint"}, {Name: "parent_id", PhysicalType: "bigint"}},
				PrimaryKey: []string{"id"}},
			{Schema: "public", Name: "on_delete_restrict_child", Columns: []physical.Column{
				{Name: "id", PhysicalType: "bigint"}, {Name: "parent_id", PhysicalType: "bigint"}},
				PrimaryKey: []string{"id"}},
		}}
	}
	_ = snapshotTables
	exec(render(physical.ForeignKey{
		Name: "cascade_child_parent", Columns: []string{"parent_id"},
		ReferencedSchema: "public", ReferencedTable: "on_delete_parent",
		ReferencedColumns: []string{"id"}, OnDelete: "cascade",
	}, "public.on_delete_cascade_child"))
	exec(render(physical.ForeignKey{
		Name: "restrict_child_parent", Columns: []string{"parent_id"},
		ReferencedSchema: "public", ReferencedTable: "on_delete_parent",
		ReferencedColumns: []string{"id"}, OnDelete: "restrict",
	}, "public.on_delete_restrict_child"))

	exec(`insert into public.on_delete_parent values (1), (2)`)
	exec(`insert into public.on_delete_cascade_child values (11, 1)`)
	exec(`insert into public.on_delete_restrict_child values (21, 2)`)

	// cascade: deleting the parent removes the referencing rows.
	if _, err := db.ExecContext(ctx, `delete from public.on_delete_parent where id = 1`); err != nil {
		t.Fatalf("the cascade delete was refused: %v", err)
	}
	var cascaded int
	if err := db.QueryRowContext(ctx,
		`select count(*) from public.on_delete_cascade_child where parent_id = 1`).Scan(&cascaded); err != nil {
		t.Fatalf("count cascade child: %v", err)
	}
	if cascaded != 0 {
		t.Fatalf("cascade left %d referencing row(s); the policy is not enforced", cascaded)
	}

	// restrict: deleting the referenced row is refused, and the row survives.
	if _, err := db.ExecContext(ctx, `delete from public.on_delete_parent where id = 2`); err == nil {
		t.Fatalf("the restrict delete was accepted; the policy is not enforced")
	} else if !strings.Contains(err.Error(), "restrict_child_parent") {
		t.Fatalf("the refusal does not name the restrict constraint: %v", err)
	}
	var restricted int
	if err := db.QueryRowContext(ctx,
		`select count(*) from public.on_delete_parent where id = 2`).Scan(&restricted); err != nil {
		t.Fatalf("count parent: %v", err)
	}
	if restricted != 1 {
		t.Fatalf("the parent row is gone after a refused delete")
	}
}

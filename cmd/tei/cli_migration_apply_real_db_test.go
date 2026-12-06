package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// migrationApplyRealDBName is the disposable database this test is allowed to
// modify. The suite is named explicitly in
// .github/workflows/tei-postgres-unrun-suites-ci.yml.
const migrationApplyRealDBName = "tei_fixture"

// realMigrationApplyDatabase opens the disposable database and refuses to run
// against any other one, so a missing confirmation cannot point the test at a
// database someone else owns.
//
// The expected end state of this test is written from the statements and from
// the catalogue the test asks PostgreSQL for afterwards — not from the command's
// own report.
func realMigrationApplyDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is unset; real PostgreSQL migration apply not run")
	}
	if os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED") != migrationApplyRealDBName {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", migrationApplyRealDBName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil {
		t.Fatalf("cannot read current_database: %v", err)
	}
	if actual != migrationApplyRealDBName {
		t.Fatalf("expected %q, got %q: refusing to modify a database this test does not own", migrationApplyRealDBName, actual)
	}
	return db
}

// A plan that adds a table is applied, and the table is there afterwards. The
// expected column set is the one the desired snapshot declares, not the
// command's report.
//
// The plan is built the way plan-migration builds one: a desired snapshot is
// compared with an observation of the database and rendered. A hand-written
// CREATE TABLE is not accepted by the apply, because the apply re-renders from
// the Definition and requires the fresh rendering to equal the planned
// statements; writing the statement by hand would be a plan that no database
// warrants.
func TestMigrationApplyRunsAPlanAgainstRealPostgres(t *testing.T) {
	db := realMigrationApplyDatabase(t)
	const table = "migration_apply_probe"
	if _, err := db.Exec("drop table if exists public." + table); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public." + table) })

	desired := physical.SchemaSnapshot{
		Database: core.CanonicalID(migrationApplyRealDBName),
		Tables: []physical.Table{{
			Schema: "public",
			Name:   table,
			Kind:   physical.TableKindTable,
			Columns: []physical.Column{
				{Name: "probe_id", PhysicalType: "text", Nullable: false, Ordinal: 1},
				{Name: "probe_value", PhysicalType: "integer", Nullable: true, Ordinal: 2},
			},
		}},
	}
	// The database has no such table, so the actual observation is empty for
	// this table. The diff is computed from the desired snapshot alone.
	diff, err := schemadiff.Compare(desired.Normalize(), physical.SchemaSnapshot{Database: desired.Database}.Normalize())
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	definition, err := migration.Plan("tei_fixture.1", core.CanonicalID(migrationApplyRealDBName),
		"", diff, environment.ProviderPostgres)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	planPath := writePlan(t, definition)
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	code, envelope := runMigrationApply(t,
		"-plan", planPath,
		"-confirm", migrationApplyRealDBName,
		"-apply",
		"-dsn", dsn,
	)
	if code != 0 {
		t.Fatalf("the apply failed: code=%d envelope=%+v", code, envelope)
	}
	result, _ := envelope["result"].(map[string]any)
	if applied, _ := result["applied"].(bool); !applied {
		t.Fatal("the command did not report that it applied the plan")
	}
	if fingerprint, _ := result["observationFingerprint"].(string); fingerprint == "" {
		t.Fatal("the apply named no observation fingerprint")
	}

	// The table is there, with the columns the desired snapshot declared. This
	// is read from the catalogue, not from the command's answer.
	var columns int
	if err := db.QueryRow(`
		select count(*) from information_schema.columns
		where table_schema = 'public' and table_name = 'migration_apply_probe'
		  and column_name in ('probe_id', 'probe_value')`).Scan(&columns); err != nil {
		t.Fatalf("cannot read the applied schema: %v", err)
	}
	if columns != 2 {
		t.Fatalf("the applied table has %d of the 2 declared columns", columns)
	}
	// And it really is usable: a row can be inserted.
	if _, err := db.Exec(`insert into public.migration_apply_probe (probe_id, probe_value) values ('a', 1)`); err != nil {
		t.Fatalf("the applied table does not accept a row: %v", err)
	}
}

// A plan made against another schema is refused at the apply boundary: the
// fresh observation no longer renders the planned statements, so no statement
// runs and nothing in the database changes.
func TestMigrationApplyRefusesAStalePlanAgainstRealPostgres(t *testing.T) {
	db := realMigrationApplyDatabase(t)
	const table = "public.migration_apply_stale"
	if _, err := db.Exec("drop table if exists " + table); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists " + table) })

	// The plan says "create this table". It is created by the test first, so
	// by the time the plan is applied the schema no longer warrants the
	// statement: a CREATE TABLE for a table that already exists.
	definition := migration.Definition{
		ID:       "tei_fixture.2",
		Database: core.CanonicalID(migrationApplyRealDBName),
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`CREATE TABLE "public"."migration_apply_stale" ("probe_id" text NOT NULL)`},
		}},
	}
	if _, err := db.Exec(`CREATE TABLE "public"."migration_apply_stale" ("probe_id" text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	planPath := writePlan(t, definition)
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	code, envelope := runMigrationApply(t,
		"-plan", planPath,
		"-confirm", migrationApplyRealDBName,
		"-apply",
		"-dsn", dsn,
	)
	if code == 0 {
		t.Fatalf("a plan that no longer matches the schema was applied: %+v", envelope)
	}
	// Nothing ran, so the failure must say the database did not change.
	result, _ := envelope["result"].(map[string]any)
	if changed, _ := result["databaseChanged"].(bool); changed {
		t.Fatalf("a precondition failure reported that the database changed: %+v", result)
	}
	// The pre-existing table is still the only one, and its shape is unchanged.
	var columns int
	if err := db.QueryRow(`
		select count(*) from information_schema.columns
		where table_schema = 'public' and table_name = 'migration_apply_stale'`).Scan(&columns); err != nil {
		t.Fatalf("cannot read the schema after the refusal: %v", err)
	}
	if columns != 1 {
		t.Fatalf("the refusal changed the table: %d columns", columns)
	}
}

// A destructive plan is refused before it connects, so the rows are untouched
// even though the plan names a real database.
func TestMigrationApplyRefusesADestructivePlanAgainstRealPostgres(t *testing.T) {
	db := realMigrationApplyDatabase(t)
	const table = "public.migration_apply_drop"
	if _, err := db.Exec("drop table if exists " + table); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE "public"."migration_apply_drop" ("probe_id" text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`insert into public.migration_apply_drop (probe_id) values ('keep-me')`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists " + table) })

	definition := migration.Definition{
		ID:       "tei_fixture.3",
		Database: core.CanonicalID(migrationApplyRealDBName),
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`DROP TABLE "public"."migration_apply_drop"`},
		}},
	}
	planPath := writePlan(t, definition)
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	code, envelope := runMigrationApply(t,
		"-plan", planPath,
		"-confirm", migrationApplyRealDBName,
		"-apply",
		"-dsn", dsn,
	)
	if code == 0 {
		t.Fatalf("a destructive plan was applied: %+v", envelope)
	}
	if got := migrationErrorCode(envelope); got != resultCodeMigrationScopeRefused {
		t.Fatalf("error code %q, want %q", got, resultCodeMigrationScopeRefused)
	}
	// The row is still there, which is the fact the consent flag protects.
	var rows int
	if err := db.QueryRow(`select count(*) from public.migration_apply_drop`).Scan(&rows); err != nil {
		t.Fatalf("the table the plan would drop is gone: %v", err)
	}
	if rows != 1 {
		t.Fatalf("the table holds %d rows, want the 1 the test inserted", rows)
	}
}

// The plan file the command reads is the JSON plan-migration writes, so a plan
// this test serialized and re-read is the shape the command accepts.
func TestThePlanFileRoundTripsThroughJSON(t *testing.T) {
	definition := migration.Definition{
		ID:       "tei_fixture.roundtrip",
		Database: core.CanonicalID(migrationApplyRealDBName),
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`CREATE TABLE "public"."x" ("a" text)`},
		}},
	}
	path := writePlan(t, definition)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var reRead migration.Definition
	if err := json.Unmarshal(raw, &reRead); err != nil {
		t.Fatalf("the plan file is not a Definition: %v", err)
	}
	if reRead.ID != definition.ID || string(reRead.Database) != string(definition.Database) {
		t.Fatalf("the plan did not round-trip: %+v", reRead)
	}
	_ = schemadiff.Diff{}
	_ = filepath.Separator
}

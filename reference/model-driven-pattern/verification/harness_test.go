// Package mdpverify holds the #1127 verification harness: three cases that put
// the same operation contract (typed input/output, business key, rule, update
// scope, confirmed result) through different backend routes — standard
// definition, Native SQL, and handwritten code — and check each result with an
// independent read.
//
// Everything here is opt-in. The tests skip unless TEI_MDP_PG_DSN points at the
// dedicated disposable database named tei_mdp_e2e and
// TEI_MDP_PG_CONFIRM_ISOLATED is exactly that name. A skip is never evidence.
package mdpverify

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/realization"
	"tei/internal/database/schemadiff"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

const (
	fixtureDatabase = "tei_mdp_e2e"
	workspaceName   = "model_driven_pattern"
	applicationID   = "roster"
)

// workspaceRoot resolves the repository root from this test file, so the tests
// read the same authored workspace the product CLI reads.
func workspaceRoot(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the verification test file")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(filename), "..", "..", ".."))
}

// fixtureWorkspace returns the authored workspace directory of this reference.
func fixtureWorkspace(t *testing.T) string {
	t.Helper()
	return filepath.Join(workspaceRoot(t), "reference", "model-driven-pattern", "workspace")
}

// disposableDSN applies the opt-in gate and refuses any database other than the
// dedicated fixture database, so a mistyped DSN cannot touch another store.
func disposableDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEI_MDP_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_MDP_PG_DSN unset")
	}
	if os.Getenv("TEI_MDP_PG_CONFIRM_ISOLATED") != fixtureDatabase {
		t.Fatal("refusing to rewrite the fixture tables without TEI_MDP_PG_CONFIRM_ISOLATED=" + fixtureDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open fixture database: %v", err)
	}
	defer db.Close()
	var current string
	if err := db.QueryRow("SELECT current_database()").Scan(&current); err != nil {
		t.Fatalf("read current_database: %v", err)
	}
	if current != fixtureDatabase {
		t.Fatalf("refusing to run against database %q; the fixture database is %q", current, fixtureDatabase)
	}
	return dsn
}

// independentReader opens a second connection pool. The verification reads
// stored state only through this pool, never through the writer or through the
// command response, so a self-report cannot stand in for an observation.
func independentReader(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open independent reader: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		t.Fatalf("ping independent reader: %v", err)
	}
	return db
}

// worldWithoutDetailGuard returns a copy of the World whose collection capability
// declares no detail guard. The limit tests use it to observe what a header-only
// comparison can and cannot see, which is a property of a World that states no
// guard. It is not a way to bypass the declared guard in the authored workspace:
// the reference workspace declares detailGuard digest, so the product path
// refuses a digest-less call before it reaches the adapter.
func worldWithoutDetailGuard(world ir.World) ir.World {
	out := world
	out.Semantics = append([]semantic.Namespace(nil), world.Semantics...)
	for i := range out.Semantics {
		capabilities := append([]semantic.Capability(nil), out.Semantics[i].Capabilities...)
		for j := range capabilities {
			capabilities[j].DetailGuard = ""
		}
		out.Semantics[i].Capabilities = capabilities
	}
	return out
}

// loadWorld loads the authored workspace and returns the resolver the product
// CLI builds, so the tests exercise the same resolution path.
func loadWorld(t *testing.T) (ir.World, driver.Resolver) {
	t.Helper()
	loaded, err := workspace.Load(fixtureWorkspace(t))
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	return loaded.World, driver.NewResolver(loaded.World)
}

// ensureTables creates the declared physical schema from the persistence
// mappings on the disposable database. The fixture tables are dropped first:
// this database is dedicated to these tests, and the opt-in gate above already
// refused anything else.
func ensureTables(t *testing.T, db *sql.DB, world ir.World) {
	t.Helper()
	ctx := context.Background()
	for _, statement := range []string{
		`DROP TABLE IF EXISTS public.school_roster_lines CASCADE`,
		`DROP TABLE IF EXISTS public.school_enrollments CASCADE`,
		`DROP TABLE IF EXISTS public.school_courses CASCADE`,
		`DROP TABLE IF EXISTS public.notify_outbox CASCADE`,
		`DROP TABLE IF EXISTS public.school_notifications CASCADE`,
		`DROP TABLE IF EXISTS public.school_students CASCADE`,
		`DROP TABLE IF EXISTS public.school_classes CASCADE`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("drop fixture table: %v", err)
		}
	}
	snapshot, err := realization.RealizeDesired(world.Persistence, "school_core", environment.ProviderPostgres)
	if err != nil {
		t.Fatalf("realize desired schema: %v", err)
	}
	diff, err := schemadiff.Compare(snapshot, physical.SchemaSnapshot{Database: snapshot.Database})
	if err != nil {
		t.Fatalf("compare desired schema: %v", err)
	}
	statements, err := migration.Render(environment.ProviderPostgres, diff)
	if err != nil {
		t.Fatalf("render migration SQL: %v", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin DDL transaction: %v", err)
	}
	defer tx.Rollback()
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			t.Fatalf("apply DDL %q: %v", statement, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit DDL: %v", err)
	}
}

// seedFixture inserts rows with a handwritten INSERT, not through TEI. The seed
// is therefore an independent oracle for what the standard path must read back.
func seedFixture(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	statements := []string{
		`INSERT INTO public.school_classes (class_id, class_name) VALUES (1, 'A'), (2, 'B')`,
		`INSERT INTO public.school_students (student_id, class_id, full_name, score, status) VALUES
			(101, 1, 'Sato', 80.5, 'enrolled'),
			(102, 1, 'Suzuki', 92.0, 'enrolled'),
			(103, 1, 'Takahashi', 92.0, 'enrolled'),
			(104, 1, 'Tanaka', 55.0, 'enrolled'),
			(201, 2, 'Ito', 70.0, 'enrolled'),
			(202, 2, 'Watanabe', 88.0, 'enrolled')`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed fixture rows: %v", err)
		}
	}
}

// classSource builds the mapped source row a header-detail read starts from.
// The physical int64 is supplied as an int64, so the test does not depend on
// string-to-number interpretation.
func classSource(classID int64) queryresult.MappedResult {
	return queryresult.MappedResult{
		Columns: []queryresult.Column{
			{Raw: "class_id", Attribute: core.MustCanonicalID("school.class.class_id")},
		},
		Rows: [][]any{{classID}},
	}
}

// dsnForDatabase rewrites the database path of a DSN, keeping credentials and
// options. The fixture needs one DSN per database instance type.
func dsnForDatabase(t *testing.T, dsn, database string) string {
	t.Helper()
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse fixture DSN: %v", err)
	}
	parsed.Path = "/" + database
	return parsed.String()
}

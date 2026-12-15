package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"tei/internal/core"
	"tei/internal/database/persistence"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// TestTheSameDetailSetDigestsTheSameOnTwoProviders asks the cross-provider
// question of the SAVE path: one declaration, one logical set of rows, written
// once into real SQLite and once into real PostgreSQL, and the stored digest is
// compared.
//
// The digest is the product's single definition of "the stored detail set"
// (internal/detaildigest), so two providers agreeing on it is the strongest
// statement available that the same declaration keeps the same business
// meaning on both. Each provider stores the values in its OWN physical shape:
// SQLite keeps a calendar day, a decimal and a JSON value as exact text, while
// PostgreSQL uses `date`, `numeric(12,2)` and `jsonb`. Agreement is therefore
// about the canonical value, not about the physical type.
func TestTheSameDetailSetDigestsTheSameOnTwoProviders(t *testing.T) {
	ctx := context.Background()
	world := crossProviderDigestWorld()

	// --- SQLite: in-memory, hermetic -------------------------------------
	sqliteDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	sqliteDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqliteDB.Close() })
	if _, err := sqliteDB.ExecContext(ctx, `
		CREATE TABLE xp_courses (course_id INTEGER PRIMARY KEY, course_name TEXT);
		CREATE TABLE xp_enrollments (
			enrollment_id INTEGER PRIMARY KEY,
			course_id INTEGER NOT NULL,
			student_id INTEGER NOT NULL,
			status TEXT NOT NULL,
			is_active INTEGER NOT NULL,
			counted_on TEXT NOT NULL,
			detail TEXT,
			score TEXT NOT NULL
		);
		INSERT INTO xp_courses (course_id, course_name) VALUES (1, 'Algebra');
		INSERT INTO xp_enrollments VALUES (10, 1, 500, 'enrolled', 1, '2026-11-30', NULL, '7.50');
	`); err != nil {
		t.Fatalf("create the SQLite fixture: %v", err)
	}
	sqliteAdapter, err := standardadapter.NewCollection(world, sqliteDB, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the SQLite adapter: %v", err)
	}
	sqliteDigest, err := sqliteAdapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the SQLite digest: %v", err)
	}

	// --- PostgreSQL: opt-in by DSN ---------------------------------------
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("cross-provider digest agreement NOT RUN for PostgreSQL: TEI_CONCURRENT_PG_DSN unset (only the SQLite digest was read)")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public collection tables without the explicit disposable database confirmation")
	}
	pgDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open PostgreSQL: %v", err)
	}
	t.Cleanup(func() { pgDB.Close() })
	if _, err := pgDB.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.xp_enrollments, public.xp_courses;
		CREATE TABLE public.xp_courses (course_id bigint PRIMARY KEY, course_name text);
		CREATE TABLE public.xp_enrollments (
			enrollment_id bigint PRIMARY KEY,
			course_id bigint NOT NULL,
			student_id bigint NOT NULL,
			status text NOT NULL,
			is_active boolean NOT NULL,
			counted_on date NOT NULL,
			detail jsonb,
			score numeric(12,2) NOT NULL
		);
		INSERT INTO public.xp_courses (course_id, course_name) VALUES (1, 'Algebra');
		INSERT INTO public.xp_enrollments VALUES (10, 1, 500, 'enrolled', true, DATE '2026-11-30', NULL, 7.50);
	`); err != nil {
		t.Fatalf("create the PostgreSQL fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pgDB.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.xp_enrollments`)
		_, _ = pgDB.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.xp_courses`)
	})
	pgWorld := crossProviderDigestWorld()
	for i := range pgWorld.Persistence {
		switch pgWorld.Persistence[i].Table {
		case "xp_courses":
			pgWorld.Persistence[i].Table = "xp_courses"
		}
	}
	pgAdapter, err := standardadapter.NewCollection(pgWorld, pgDB, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the PostgreSQL adapter: %v", err)
	}
	pgDigest, err := pgAdapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the PostgreSQL digest: %v", err)
	}

	// --- The agreement ---------------------------------------------------
	if sqliteDigest != pgDigest {
		t.Fatalf("the same declaration digested differently on the two providers:\nSQLite:     %s\nPostgreSQL: %s", sqliteDigest, pgDigest)
	}
	t.Logf("the same detail set digested the same on SQLite and PostgreSQL (int64, boolean, calendar day, decimal): %s", sqliteDigest)

	// The DECLARED LIMIT, measured rather than assumed: JSON does NOT agree
	// across the providers, because the canonical form takes the stored text
	// verbatim while PostgreSQL normalizes a jsonb on store.
	//   PostgreSQL: {"grade": "B"}   (jsonb's own spacing)
	//   SQLite:     {"grade":"B"}    (stored verbatim)
	// Recording it here keeps the claim exact: every storage except JSON agrees,
	// and JSON agrees only when the stored text is byte-identical.
	var pgJSON, sqliteJSON string
	if err := pgDB.QueryRowContext(ctx, `SELECT '{"grade":"B"}'::jsonb::text`).Scan(&pgJSON); err != nil {
		t.Fatalf("read the jsonb text form: %v", err)
	}
	if err := sqliteDB.QueryRowContext(ctx, `SELECT CAST('{"grade":"B"}' AS TEXT)`).Scan(&sqliteJSON); err != nil {
		t.Fatalf("read the SQLite text form: %v", err)
	}
	if pgJSON == sqliteJSON {
		t.Fatalf("the two providers now spell JSON the same (%q); the limit recorded here no longer holds and the JSON arm should be added to the equality set", pgJSON)
	}
	t.Logf("declared limit: a JSON value's stored text differs across providers (PostgreSQL %s, SQLite %s), so JSON digests agree only when the text is byte-identical", pgJSON, sqliteJSON)
}

// crossProviderDigestWorld declares one detail set with a calendar day, a
// decimal and a JSON attribute, mapped onto tables of the same name in both
// providers.
func crossProviderDigestWorld() ir.World {
	world := collectionWorld()
	for i := range world.Persistence {
		switch world.Persistence[i].Table {
		case "courses":
			world.Persistence[i].Table = "xp_courses"
		case "enrollments":
			world.Persistence[i].Table = "xp_enrollments"
		}
		if world.Persistence[i].SemanticData != "school.enrollment" {
			continue
		}
		world.Persistence[i].Columns = append(world.Persistence[i].Columns,
			persistence.ColumnMapping{Attribute: "school.enrollment.is_active", Column: "is_active", Storage: persistence.StorageBoolean, Nullability: persistence.Required},
			persistence.ColumnMapping{Attribute: "school.enrollment.counted_on", Column: "counted_on", Storage: persistence.StorageDate, Nullability: persistence.Required},
			persistence.ColumnMapping{Attribute: "school.enrollment.score", Column: "score", Storage: persistence.StorageDecimal, Nullability: persistence.Required},
		)
	}
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			if world.Semantics[i].Data[j].ID != "school.enrollment" {
				continue
			}
			world.Semantics[i].Data[j].Attributes = append(world.Semantics[i].Data[j].Attributes,
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.is_active"), TypeRef: "std.boolean"},
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.counted_on"), TypeRef: "std.date"},
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.score"), TypeRef: "std.decimal"},
			)
		}
	}
	return world
}

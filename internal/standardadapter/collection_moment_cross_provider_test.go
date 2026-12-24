package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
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

// TestAMomentDigestsTheSameAcrossProvidersAndSessions is PR2 of #8981: the
// canonical moment is not only a unit-test claim. A detail set that declares a
// moment is read from a real SQLite table and from a real PostgreSQL table,
// under a PostgreSQL session in two different TimeZones, and all of the stored
// digests must be the same text hash.
//
// The independent reader at the end asks the database what instant it holds,
// rather than trusting the adapter's report, so "the same digest" is backed by
// "the same stored instant".
func TestAMomentDigestsTheSameAcrossProvidersAndSessions(t *testing.T) {
	ctx := context.Background()
	world := momentCollectionWorld()

	// --- SQLite: the moment is kept as the canonical text -------------------
	sqliteDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	sqliteDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqliteDB.Close() })
	if _, err := sqliteDB.ExecContext(ctx, `
		CREATE TABLE moment_courses (course_id INTEGER PRIMARY KEY, course_name TEXT);
		CREATE TABLE moment_enrollments (
			enrollment_id INTEGER PRIMARY KEY,
			course_id INTEGER NOT NULL,
			student_id INTEGER NOT NULL,
			status TEXT NOT NULL,
			recorded_at TEXT NOT NULL
		);
		INSERT INTO moment_courses (course_id, course_name) VALUES (1, 'Algebra');
		INSERT INTO moment_enrollments VALUES (10, 1, 500, 'enrolled', '2026-11-30T12:00:00.000000Z');
	`); err != nil {
		t.Fatalf("create the SQLite fixture: %v", err)
	}
	sqliteAdapter, err := standardadapter.NewCollection(world, sqliteDB, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the SQLite adapter: %v", err)
	}
	sqliteDigest, err := sqliteAdapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the SQLite digest of a moment detail set: %v", err)
	}

	// --- PostgreSQL: the same instant, under two session TimeZones ---------
	dsn := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if dsn == "" {
		t.Skip("cross-provider moment evidence NOT RUN for PostgreSQL: TEI_CONCURRENT_PG_DSN unset (only the SQLite digest was read)")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public collection tables without the explicit disposable database confirmation")
	}
	setup, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open PostgreSQL: %v", err)
	}
	t.Cleanup(func() { setup.Close() })
	if _, err := setup.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.moment_enrollments, public.moment_courses;
		CREATE TABLE public.moment_courses (course_id bigint PRIMARY KEY, course_name text);
		CREATE TABLE public.moment_enrollments (
			enrollment_id bigint PRIMARY KEY,
			course_id bigint NOT NULL,
			student_id bigint NOT NULL,
			status text NOT NULL,
			recorded_at timestamptz NOT NULL
		);
		INSERT INTO public.moment_courses (course_id, course_name) VALUES (1, 'Algebra');
		INSERT INTO public.moment_enrollments
			VALUES (10, 1, 500, 'enrolled', TIMESTAMPTZ '2026-11-30 12:00:00+00');
	`); err != nil {
		t.Fatalf("create the PostgreSQL fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = setup.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.moment_enrollments`)
		_, _ = setup.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.moment_courses`)
	})

	pgDigests := map[string]string{}
	for _, zone := range []string{"UTC", "Asia/Tokyo"} {
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatalf("open PostgreSQL (%s): %v", zone, err)
		}
		// One connection, so the session's TimeZone is the one this test set.
		db.SetMaxOpenConns(1)
		if _, err := db.ExecContext(ctx, `SET TIME ZONE '`+zone+`'`); err != nil {
			db.Close()
			t.Fatalf("set the session TimeZone to %s: %v", zone, err)
		}
		pgAdapter, err := standardadapter.NewCollection(momentCollectionWorld(), db, standardadapter.PostgresDialect(), "school_core")
		if err != nil {
			db.Close()
			t.Fatalf("compose the PostgreSQL adapter (%s): %v", zone, err)
		}
		digest, err := pgAdapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
		db.Close()
		if err != nil {
			t.Fatalf("read the PostgreSQL digest under session TimeZone %s: %v", zone, err)
		}
		pgDigests[zone] = digest
	}

	// --- The agreement ----------------------------------------------------
	if pgDigests["UTC"] != pgDigests["Asia/Tokyo"] {
		t.Fatalf("the digest depends on the session TimeZone: UTC=%s Asia/Tokyo=%s", pgDigests["UTC"], pgDigests["Asia/Tokyo"])
	}
	if sqliteDigest != pgDigests["UTC"] {
		t.Fatalf("SQLite and PostgreSQL digest the same moment differently:\nSQLite:     %s\nPostgreSQL: %s", sqliteDigest, pgDigests["UTC"])
	}
	t.Logf("the same moment digested the same on SQLite and PostgreSQL (UTC and JST sessions): %s", sqliteDigest)

	// --- The independent reader: what instant does each provider hold? -----
	var sqliteStored string
	if err := sqliteDB.QueryRowContext(ctx, `SELECT recorded_at FROM moment_enrollments WHERE enrollment_id = 10`).Scan(&sqliteStored); err != nil {
		t.Fatalf("read the SQLite moment: %v", err)
	}
	if sqliteStored != "2026-11-30T12:00:00.000000Z" {
		t.Fatalf("SQLite holds %q, want the canonical text the fixture wrote", sqliteStored)
	}
	var pgStored string
	if err := setup.QueryRowContext(ctx,
		`SELECT to_char(recorded_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		 FROM public.moment_enrollments WHERE enrollment_id = 10`).Scan(&pgStored); err != nil {
		t.Fatalf("read the PostgreSQL moment: %v", err)
	}
	if pgStored != "2026-11-30T12:00:00.000000Z" {
		t.Fatalf("PostgreSQL holds %q, want the same instant the SQLite row holds", pgStored)
	}
	t.Logf("both providers hold the same instant: %s", pgStored)

	// --- The WRITE half: a stated moment is bound as its canonical text -----
	// The digest above is the guard of the save; this states the same set with a
	// moment text that carries an offset, so the binding path (not only the
	// reading path) is measured on both providers.
	sqliteAdapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	savedSet := []map[string]any{{
		"school.enrollment.enrollment_id": int64(10),
		"school.enrollment.student_id":    int64(500),
		"school.enrollment.status":        "graded",
		// The same instant, stated in another zone: the canonical form makes it
		// the same stored instant.
		"school.enrollment.recorded_at": "2026-11-30T21:00:00+09:00",
	}}
	sqliteSaved, err := sqliteAdapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(sqliteDigest, savedSet))
	if err != nil {
		t.Fatalf("save the moment set on SQLite: %v", err)
	}
	if string(sqliteSaved.Outcome) != "saved" {
		t.Fatalf("SQLite moment save outcome=%q, want saved", sqliteSaved.Outcome)
	}

	pgSaveDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open PostgreSQL for the save: %v", err)
	}
	defer pgSaveDB.Close()
	pgSaveDB.SetMaxOpenConns(1)
	pgSaveAdapter, err := standardadapter.NewCollection(momentCollectionWorld(), pgSaveDB, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the PostgreSQL adapter for the save: %v", err)
	}
	pgSaveAdapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	pgSaved, err := pgSaveAdapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(pgDigests["UTC"], savedSet))
	if err != nil {
		t.Fatalf("save the moment set on PostgreSQL: %v", err)
	}
	if string(pgSaved.Outcome) != "saved" {
		t.Fatalf("PostgreSQL moment save outcome=%q, want saved", pgSaved.Outcome)
	}

	// The independent readers: both stored the ONE instant the canonical text
	// names, even though the caller stated it in +09:00.
	var sqliteSavedInstant string
	if err := sqliteDB.QueryRowContext(ctx, `SELECT recorded_at FROM moment_enrollments WHERE enrollment_id = 10`).Scan(&sqliteSavedInstant); err != nil {
		t.Fatalf("read the saved SQLite moment: %v", err)
	}
	if sqliteSavedInstant != "2026-11-30T12:00:00.000000Z" {
		t.Fatalf("SQLite stored %q after the save, want the canonical text of the stated instant", sqliteSavedInstant)
	}
	var pgSavedInstant string
	if err := setup.QueryRowContext(ctx,
		`SELECT to_char(recorded_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		 FROM public.moment_enrollments WHERE enrollment_id = 10`).Scan(&pgSavedInstant); err != nil {
		t.Fatalf("read the saved PostgreSQL moment: %v", err)
	}
	if pgSavedInstant != "2026-11-30T12:00:00.000000Z" {
		t.Fatalf("PostgreSQL stored %q after the save, want the same instant SQLite stored", pgSavedInstant)
	}
	t.Logf("a stated +09:00 moment was saved as the same instant on both providers: %s", pgSavedInstant)

	// A zone-less moment text is refused by the binding, named, and nothing is
	// stored: the product does not guess the zone.
	refusedSet := []map[string]any{{
		"school.enrollment.enrollment_id": int64(10),
		"school.enrollment.student_id":    int64(501),
		"school.enrollment.status":        "graded",
		"school.enrollment.recorded_at":   "2026-11-30 12:00:00",
	}}
	afterSaveDigest, err := sqliteAdapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest after the save: %v", err)
	}
	_, zoneLessErr := sqliteAdapter.Invoke(ctx, "school.enrollment.save_all_direct", detailInput(afterSaveDigest, refusedSet))
	if zoneLessErr == nil {
		t.Fatalf("a zone-less moment was saved; the zone would have had to be guessed")
	}
	if !strings.Contains(zoneLessErr.Error(), "DETAIL_DIGEST_VALUE_TYPE") || !strings.Contains(zoneLessErr.Error(), "moment") {
		t.Fatalf("the zone-less refusal does not name the moment value type: %v", zoneLessErr)
	}
}

// momentCollectionWorld is the collection fixture with one moment attribute
// added to the detail Data, mapped onto tables of the same name in both
// providers.
func momentCollectionWorld() ir.World {
	world := collectionWorld()
	for i := range world.Persistence {
		switch world.Persistence[i].Table {
		case "courses":
			world.Persistence[i].Table = "moment_courses"
		case "enrollments":
			world.Persistence[i].Table = "moment_enrollments"
		}
		if world.Persistence[i].SemanticData != "school.enrollment" {
			continue
		}
		world.Persistence[i].Columns = append(world.Persistence[i].Columns,
			persistence.ColumnMapping{Attribute: "school.enrollment.recorded_at", Column: "recorded_at", Storage: persistence.StorageDateTimeTZ, Nullability: persistence.Required})
	}
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			if world.Semantics[i].Data[j].ID != "school.enrollment" {
				continue
			}
			world.Semantics[i].Data[j].Attributes = append(world.Semantics[i].Data[j].Attributes,
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.recorded_at"), TypeRef: "std.datetime"})
		}
	}
	return world
}

package sqlgen_test

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"tei/internal/database/sqlgen"
	"tei/internal/database/sqlgen/postgres"
	"tei/internal/database/sqlgen/sqlite"
)

// This test is the cross-database half of the SQLite classification fix: the
// same four violations are raised on PostgreSQL and on SQLite, and both dialects
// must name the same one kind and no other. D1's rule applies to failures too —
// "the same business requirement answered the same way" is not just about rows;
// a write refused for a broken reference must be a broken reference on every
// provider, or the caller reaches a different business answer per provider.
//
// PostgreSQL's classifiers read SQLSTATE and SQLite's read the extended result
// code (measured: 23505/23503/23502/23514 vs 1555 or 2067/787/1299/275), so the
// two are independent measurements that must agree.

const crossDBConfirmDatabase = "tei_validation_read_e2e"

var crossDBKinds = []string{"unique", "foreign key", "not null", "check"}

// classificationOf reports which violation kinds the dialect claims for err.
func classificationOf(isUnique, isForeignKey, isNull, isCheck func(error) bool, err error) map[string]bool {
	return map[string]bool{
		"unique":      isUnique(err),
		"foreign key": isForeignKey(err),
		"not null":    isNull(err),
		"check":       isCheck(err),
	}
}

// assertOnlyKind requires exactly the given kind to be claimed.
func assertOnlyKind(t *testing.T, engine, kind string, got map[string]bool) {
	t.Helper()
	for _, other := range crossDBKinds {
		want := other == kind
		if got[other] != want {
			t.Fatalf("%s classified a %s violation as %s=%v, want %v", engine, kind, other, got[other], want)
		}
	}
}

func TestCrossDBConstraintClassificationAgrees(t *testing.T) {
	sqliteDialect := sqlite.NewDialect()
	pgDialect := postgres.NewDialect()

	sqliteKinds := map[string]map[string]bool{}
	{
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		t.Cleanup(func() { _ = db.Close() })
		db.SetMaxOpenConns(1)
		seedCrossDBTables(t, db, true)
		for _, kind := range crossDBKinds {
			err := raiseViolation(t, db, kind, true)
			sqliteKinds[kind] = classificationOf(sqliteDialect.IsUniqueViolation, sqliteDialect.IsForeignKeyViolation, sqliteDialect.IsNullViolation, sqliteDialect.IsCheckViolation, err)
			assertOnlyKind(t, "SQLite", kind, sqliteKinds[kind])
		}
	}

	// The PostgreSQL half needs a real disposable database. Without the DSN it
	// does not run, and the SQLite half above still pins the SQLite side.
	dsn := os.Getenv("TEI_VALIDATION_READ_PG_DSN")
	if dsn == "" {
		t.Skip("cross-database constraint classification NOT RUN on PostgreSQL: TEI_VALIDATION_READ_PG_DSN unset")
	}
	if os.Getenv("TEI_VALIDATION_READ_PG_CONFIRM_ISOLATED") != crossDBConfirmDatabase {
		t.Fatal("refusing to create the classification tables without the explicit disposable database confirmation")
	}
	pgDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	t.Cleanup(func() { _ = pgDB.Close() })
	var name string
	if err := pgDB.QueryRow("select current_database()").Scan(&name); err != nil || name != crossDBConfirmDatabase {
		t.Fatalf("isolated database check failed: actual=%q err=%v", name, err)
	}
	seedCrossDBTables(t, pgDB, false)
	// The disposable database is shared with other suites that compare the
	// whole catalog against a desired schema (for example the foreign-key
	// on-delete round trip), so the tables this test creates must not outlive
	// it: a leftover table would appear to those suites as drift this test
	// caused.
	t.Cleanup(func() {
		for _, table := range []string{"xdb_child", "xdb_grades"} {
			_, _ = pgDB.Exec("DROP TABLE IF EXISTS " + table)
		}
	})
	for _, kind := range crossDBKinds {
		err := raiseViolation(t, pgDB, kind, false)
		got := classificationOf(pgDialect.IsUniqueViolation, pgDialect.IsForeignKeyViolation, pgDialect.IsNullViolation, pgDialect.IsCheckViolation, err)
		assertOnlyKind(t, "PostgreSQL", kind, got)
		// The two engines must have named the same kind.
		for _, other := range crossDBKinds {
			if got[other] != sqliteKinds[kind][other] {
				t.Fatalf("the engines disagree about a %s violation: sqlite %s=%v, postgres %s=%v",
					kind, other, sqliteKinds[kind][other], other, got[other])
			}
		}
	}
}

// seedCrossDBTables creates the tables the violations need and drops the ones a
// previous run may have left, so the test can run repeatedly.
func seedCrossDBTables(t *testing.T, db *sql.DB, sqliteEngine bool) {
	t.Helper()
	var statements []string
	if sqliteEngine {
		statements = []string{
			`DROP TABLE IF EXISTS xdb_child`,
			`DROP TABLE IF EXISTS xdb_grades`,
			`PRAGMA foreign_keys=ON`,
			`CREATE TABLE xdb_grades (score INTEGER PRIMARY KEY)`,
			`INSERT INTO xdb_grades VALUES (91)`,
			`CREATE TABLE xdb_child (
				id    INTEGER PRIMARY KEY,
				code  TEXT NOT NULL,
				score INTEGER NOT NULL REFERENCES xdb_grades(score),
				CHECK (score >= 0)
			)`,
			`INSERT INTO xdb_child VALUES (1, 'A', 91)`,
		}
	} else {
		statements = []string{
			`DROP TABLE IF EXISTS xdb_child`,
			`DROP TABLE IF EXISTS xdb_grades`,
			`CREATE TABLE xdb_grades (score bigint PRIMARY KEY)`,
			`INSERT INTO xdb_grades VALUES (91)`,
			`CREATE TABLE xdb_child (
				id    bigint PRIMARY KEY,
				code  varchar NOT NULL,
				score bigint NOT NULL REFERENCES xdb_grades(score),
				CONSTRAINT xdb_child_score_check CHECK (score >= 0)
			)`,
			`INSERT INTO xdb_child VALUES (1, 'A', 91)`,
		}
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed %q: %v", statement, err)
		}
	}
}

// raiseViolation produces one violation of the named kind on either engine.
func raiseViolation(t *testing.T, db *sql.DB, kind string, sqliteEngine bool) error {
	t.Helper()
	statements := map[string]string{
		// A duplicate primary key is 1555 on SQLite and 23505 on PostgreSQL.
		"unique":      `INSERT INTO xdb_child VALUES (1, 'B', 91)`,
		"foreign key": `INSERT INTO xdb_child VALUES (2, 'C', 99)`,
		// The code column is NOT NULL and this insert omits it.
		"not null": `INSERT INTO xdb_child (id, score) VALUES (3, 91)`,
		"check":    `INSERT INTO xdb_child VALUES (4, 'D', -1)`,
	}
	statement, ok := statements[kind]
	if !ok {
		t.Fatalf("unknown violation kind %q", kind)
	}
	_, err := db.Exec(statement)
	if err == nil {
		t.Fatalf("the %s violation did not raise on the fixture: %s", kind, statement)
	}
	return err
}

// The dialects must still satisfy the interface the adapter reads, so a
// provider added later cannot silently lose a classifier.
var _ sqlgen.Dialect = sqlite.NewDialect()
var _ sqlgen.Dialect = postgres.NewDialect()

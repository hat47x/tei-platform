package main

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/tools/reference-application-binary/internal/appgen"
)

// L5: the generated binary carries an explicit `migrate` subcommand. These
// tests build that binary from a Workspace whose migrations are declared in
// SQLite — the dialect the generated binary can apply — and observe the
// database it leaves behind. The reference Workspace's migrations are
// PostgreSQL-declared, so an app generated from it must refuse to apply them;
// that refusal is tested separately by TestL5MigrateRefusesForeignDialect.

const (
	l5ApplicationID = "order_entry"
	l5MigrationID   = "20261211_001"
)

// l5SQLiteWorkspace copies the reference Workspace and replaces its migrations
// with one SQLite-declared version, so the generated binary can apply it.
func l5SQLiteWorkspace(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "ws")
	if err := copyTree(p0aRepoRoot(t)+"/reference/workspace", dst); err != nil {
		t.Fatalf("copy reference workspace: %v", err)
	}
	migrationsDir := filepath.Join(dst, "databases", "sales-core", "migrations")
	if err := os.RemoveAll(migrationsDir); err != nil {
		t.Fatalf("drop the PostgreSQL migrations: %v", err)
	}
	// The versions of these tests make small tables of their own, not the ones the
	// reference mappings state, and the generator compares the two.
	for _, dir := range []string{"persistence", "relation-storage"} {
		if err := os.RemoveAll(filepath.Join(dst, "databases", "sales-core", dir)); err != nil {
			t.Fatalf("drop the mappings: %v", err)
		}
	}
	l5WriteMigration(t, migrationsDir, l5MigrationID, `CREATE TABLE IF NOT EXISTS orders (id TEXT PRIMARY KEY);`)
	return dst
}

// l5WriteMigration writes one SQLite-declared version into the workspace.
func l5WriteMigration(t *testing.T, migrationsDir, id, schemaSQL string) {
	t.Helper()
	dir := filepath.Join(migrationsDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir migration: %v", err)
	}
	body := "migration " + id + " {\n    database sales_core\n    recovery forward-fix\n\n    schema sql sqlite {\n        " + schemaSQL + "\n    }\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "migration.tei"), []byte(body), 0o644); err != nil {
		t.Fatalf("write migration: %v", err)
	}
}

// l5Build generates and builds the binary for the workspace.
func l5Build(t *testing.T, workspaceRoot string) string {
	t.Helper()
	model, err := appgen.ExtractModel(workspaceRoot, l5ApplicationID)
	if err != nil {
		t.Fatalf("extract model: %v", err)
	}
	sourceDir := t.TempDir()
	if _, err := appgen.Generate(model, sourceDir); err != nil {
		t.Fatalf("generate: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "order-entry")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if _, err := appgen.Build(workspaceRoot, l5ApplicationID, sourceDir, binary, ""); err != nil {
		t.Fatalf("build generated binary: %v", err)
	}
	return binary
}

// l5Run executes the generated binary with the given arguments.
func l5Run(t *testing.T, binary, dsn string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Env = append(os.Environ(), "TEI_DSN="+dsn)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// l5HistoryRows reads the generated binary's history table.
func l5HistoryRows(t *testing.T, dsn string) int {
	t.Helper()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open fixture db: %v", err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM tei_migration_history`).Scan(&count); err != nil {
		t.Fatalf("read history: %v", err)
	}
	return count
}

// The explicit migrate creates the database, applies the one unapplied
// version, and a second run applies nothing (Expected: one history row and one
// schema step, independent of the implementation's internals).
func TestL5MigrateAppliesOnlyUnappliedVersions(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	binary := l5Build(t, l5SQLiteWorkspace(t))
	dsn := filepath.Join(t.TempDir(), "migrated.db")

	out, err := l5Run(t, binary, dsn, "migrate")
	if err != nil {
		t.Fatalf("first migrate: %v, %s", err, out)
	}
	if !strings.Contains(out, l5MigrationID) {
		t.Fatalf("first migrate does not name the applied version: %s", out)
	}
	if _, err := os.Stat(dsn); err != nil {
		t.Fatalf("migrate did not create the database: %v", err)
	}
	if rows := l5HistoryRows(t, dsn); rows != 1 {
		t.Fatalf("history rows after first migrate = %d, want 1", rows)
	}

	out, err = l5Run(t, binary, dsn, "migrate")
	if err != nil {
		t.Fatalf("second migrate: %v, %s", err, out)
	}
	if !strings.Contains(out, "up to date") {
		t.Fatalf("second migrate did not report up to date: %s", out)
	}
	if rows := l5HistoryRows(t, dsn); rows != 1 {
		t.Fatalf("history rows after second migrate = %d, want 1", rows)
	}
}

// Normal operations do not migrate: query on a database that has not applied
// the version stops with a message that names the pending version and the
// subcommand that applies it.
func TestL5NormalOperationsDoNotMigrate(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	binary := l5Build(t, l5SQLiteWorkspace(t))
	dsn := filepath.Join(t.TempDir(), "existing.db")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("create empty fixture db: %v", err)
	}
	// A table makes the file real: SQLite creates a file on the first write,
	// not on open alone.
	if _, err := db.Exec(`CREATE TABLE placeholder (id TEXT)`); err != nil {
		t.Fatalf("create fixture table: %v", err)
	}
	db.Close()

	out, err := l5Run(t, binary, dsn, "query", "order_entry.recent_orders", "1")
	if err == nil {
		t.Fatal("query on a database with an unapplied version succeeded")
	}
	if !strings.Contains(out, l5MigrationID) || !strings.Contains(out, "migrate") {
		t.Fatalf("the refusal does not name the pending version and the subcommand: %s", out)
	}
	if _, statErr := os.Stat(dsn); statErr != nil {
		t.Fatalf("query removed the database: %v", statErr)
	}
	if rows := l5HistoryRowsAfterFailedQuery(t, dsn); rows != 0 {
		t.Fatalf("query recorded history rows = %d, want 0", rows)
	}
}

// A definition that changed after it was applied is refused, and the refusal
// names the version. The database keeps the history row it already recorded.
func TestL5ChangedDefinitionIsRefused(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	ws := l5SQLiteWorkspace(t)
	binary := l5Build(t, ws)
	dsn := filepath.Join(t.TempDir(), "drift.db")
	if out, err := l5Run(t, binary, dsn, "migrate"); err != nil {
		t.Fatalf("first migrate: %v, %s", err, out)
	}

	// The same version ID now carries a different schema step.
	l5WriteMigration(t, filepath.Join(ws, "databases", "sales-core", "migrations"), l5MigrationID,
		`CREATE TABLE IF NOT EXISTS orders (id TEXT PRIMARY KEY, note TEXT);`)
	changed := l5Build(t, ws)
	out, err := l5Run(t, changed, dsn, "migrate")
	if err == nil {
		t.Fatalf("a changed definition was applied again: %s", out)
	}
	if !strings.Contains(out, l5MigrationID) {
		t.Fatalf("the refusal does not name the version: %s", out)
	}
	if rows := l5HistoryRows(t, dsn); rows != 1 {
		t.Fatalf("history rows after the refused change = %d, want 1", rows)
	}
}

// A version whose steps ran but whose declared table is not there must not get
// a history row: the schema comparison happens before the record.
func TestL5MissingDesiredTableRecordsNothing(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	ws := l5SQLiteWorkspace(t)
	dir := filepath.Join(ws, "databases", "sales-core", "migrations", l5MigrationID)
	body := "migration " + l5MigrationID + " {\n    database sales_core\n    recovery forward-fix\n\n" +
		"    schema sql sqlite {\n        CREATE TABLE IF NOT EXISTS orders (id TEXT PRIMARY KEY);\n    }\n\n" +
		"    data sql sqlite {\n        DROP TABLE orders;\n    }\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "migration.tei"), []byte(body), 0o644); err != nil {
		t.Fatalf("write migration: %v", err)
	}
	binary := l5Build(t, ws)
	dsn := filepath.Join(t.TempDir(), "missing-table.db")
	out, err := l5Run(t, binary, dsn, "migrate")
	if err == nil {
		t.Fatalf("a version whose table is missing reported success: %s", out)
	}
	db, openErr := sql.Open("sqlite", dsn)
	if openErr != nil {
		t.Fatalf("open fixture db: %v", openErr)
	}
	defer db.Close()
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM tei_migration_history`).Scan(&rows); err != nil {
		t.Fatalf("read history: %v", err)
	}
	if rows != 0 {
		t.Fatalf("history rows after a failed version = %d, want 0", rows)
	}
}

// The reference Workspace declares PostgreSQL migrations; a binary built from
// it must refuse to apply them rather than run PostgreSQL SQL in SQLite.
func TestL5MigrateRefusesForeignDialect(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	binary := l5Build(t, filepath.Join(p0aRepoRoot(t), "reference", "workspace"))
	dsn := filepath.Join(t.TempDir(), "foreign.db")
	out, err := l5Run(t, binary, dsn, "migrate")
	if err == nil {
		t.Fatalf("a PostgreSQL-declared migration was applied to SQLite: %s", out)
	}
	if !strings.Contains(out, "postgres") {
		t.Fatalf("the refusal does not name the declaration's dialect: %s", out)
	}
}

// The generated migrate cannot carry out every declaration. One it would run
// differently from what it says stops the generation; a PostgreSQL one does not,
// because the generated migrate refuses it by name.
func TestL5GenerationRefusesWhatMigrateCannotCarryOut(t *testing.T) {
	step := func(kind, dialect string) string {
		return "    " + kind + " sql " + dialect + " {\n        SELECT 1;\n    }\n"
	}
	data, verify := step("data", "sqlite"), step("verify", "sqlite expect 1")
	for _, tc := range []struct{ name, database, body, want string }{
		{"one step of each kind, in order", "sales_core", step("schema", "sqlite") + data + "    instruction {\n        look\n    }\n" + verify, ""},
		{"two data steps", "sales_core", data + data, "at most one"},
		{"two verify steps", "sales_core", verify + verify, "at most one"},
		{"data before schema", "sales_core", data + step("schema", "sqlite"), "in that order"},
		{"a second data step of another dialect", "sales_core", data + step("data", "postgres"), "at most one"},
		{"parent", "sales_core", "    parent " + l5MigrationID + "\n" + data, "parent"},
		{"based-on", "sales_core", "    based-on \"sha256:0\"\n" + data, "based-on"},
		{"a step that ends the transaction", "sales_core", "    data sql sqlite {\n        DELETE FROM orders; COMMIT;\n    }\n", "COMMIT"},
		{"a step that opens another database file", "sales_core", "    data sql sqlite {\n        ATTACH 'other.db' AS o; DELETE FROM o.orders;\n    }\n", "ATTACH"},
		{"a database this Source only observes", "master_data", data, "only observes the database"},
		{"PostgreSQL", "master_data", "    parent " + l5MigrationID + "\n" + step("data", "postgres") + step("data", "postgres"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := l5SQLiteWorkspace(t)
			dir := filepath.Join(ws, "databases", strings.ReplaceAll(tc.database, "_", "-"), "migrations", "20261224_001")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "migration.tei"), []byte("migration 20261224_001 {\n    database "+tc.database+"\n    recovery forward-fix\n"+tc.body+"}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := appgen.ExtractModel(ws, l5ApplicationID)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), "20261224_001") || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
	if _, err := appgen.ExtractModel(l5SQLiteWorkspace(t), strings.ToUpper(l5ApplicationID)); err != nil {
		t.Fatalf("the application is found whatever the case of its ID: %v", err)
	}
	ws := l5SQLiteWorkspace(t)
	app := filepath.Join(ws, "applications", "order-entry", "application.tei")
	source, err := os.ReadFile(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app, []byte(strings.Replace(string(source), "target sales_core", "target master_data", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := appgen.ExtractModel(ws, l5ApplicationID); err == nil || !strings.Contains(err.Error(), "does not use this database") {
		t.Fatalf("a version of a database the application does not use: %v", err)
	}
	// The application's other database, once this Source manages it too.
	ws = l5SQLiteWorkspace(t)
	other := filepath.Join(ws, "databases", "master-data")
	source, err = os.ReadFile(filepath.Join(other, "database.tei"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "database.tei"), []byte(strings.Replace(string(source), "external-observed", "managed-here", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(other, "migrations", "20261224_001"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "migrations", "20261224_001", "migration.tei"), []byte("migration 20261224_001 {\n    database master_data\n    recovery forward-fix\n"+data+"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := appgen.ExtractModel(ws, l5ApplicationID); err == nil || !strings.Contains(err.Error(), "one database") {
		t.Fatalf("versions of two databases: %v", err)
	}
}

// The check reads the Source with TEI's reader and the generated migrate gets
// what the generator's own reader kept, so a version the two read differently
// stops the generation too.
func TestL5GenerationRefusesAVersionTheTwoReadersReadDifferently(t *testing.T) {
	const id = "20261224_001"
	version := func(steps string) string {
		return "migration " + id + " {\n    database sales_core\n    recovery forward-fix\n" + steps + "}\n"
	}
	schema := func(sql string) string { return "    schema sql sqlite {\n" + sql + "\n    }\n" }
	data := func(sql string) string { return "    data sql sqlite {\n" + sql + "\n    }\n" }
	for _, tc := range []struct{ name, path, body, want string }{
		{"blank lines, comments and a quoted text on one line", id + "/migration.tei", version(schema("CREATE TABLE o (\n\n    id TEXT, -- it's the key\n    /* a\n       b */ note TEXT DEFAULT 'a  b'\n);") + "    verify sql sqlite expect  0 {\n SELECT 1;\n    }\n"), ""},
		{"a column named database", id + "/migration.tei", version(schema("CREATE TABLE o (\n    id TEXT,\n    database TEXT,\n    note TEXT\n);")), "same steps"},
		{"a column named recovery", id + "/migration.tei", version(schema("CREATE TABLE o (\n    id TEXT,\n    recovery TEXT,\n    note TEXT\n);")), "same steps"},
		{"two spaces in a step header", id + "/migration.tei", version(schema("CREATE TABLE o (id TEXT);") + "    data  sql sqlite {\n        SELECT 1;\n    }\n"), "same steps"},
		{"two spaces in the only step header", id + "/migration.tei", version("    data  sql sqlite {\n        SELECT 1;\n    }\n"), "same steps"},
		{"a quoted text over lines", id + "/migration.tei", version(data("        SELECT 'a\n\n          b';")), "same steps"},
		{"a declared data property", id + "/migration.tei", version("    data sql sqlite idempotent {\n        SELECT 1;\n    }\n"), "same steps"},
		{"a version one folder deeper", "archive/" + id + "/migration.tei", version(data("SELECT 1;") + data("SELECT 2;")), "TEI does not"},
		{"a file that only ends in migration.tei", l5MigrationID + "/old-migration.tei", version(data("SELECT 1;")), "TEI does not"},
		{"a deeper file with the ID of a version", "archive/x/migration.tei", strings.Replace(version(data("SELECT 1;")), id, l5MigrationID, 1), "more than one"},
		{"a dialect in capitals", id + "/migration.tei", version("    data sql SQLite {\n        SELECT 1;\n    }\n"), "lower case"},
		{"a PostgreSQL version of another database with the ID of a version", "../../master-data/migrations/" + l5MigrationID + "/migration.tei", "migration " + l5MigrationID + " {\n    database master_data\n    recovery forward-fix\n    data sql postgres {\n        SELECT 1;\n    }\n}\n", ""},
		{"a SQLite version of another database with the ID of a version", "../../master-data/migrations/" + l5MigrationID + "/migration.tei", "migration " + l5MigrationID + " {\n    database master_data\n    recovery forward-fix\n    data sql sqlite {\n        SELECT 1;\n    }\n}\n", "more than one"},
		{"a PostgreSQL version one folder deeper", "archive/" + id + "/migration.tei", version("    data sql postgres {\n        SELECT 1;\n    }\n"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := l5SQLiteWorkspace(t)
			path := filepath.Join(ws, "databases", "sales-core", "migrations", filepath.FromSlash(tc.path))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := appgen.ExtractModel(ws, l5ApplicationID)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

// l5HistoryRowsAfterFailedQuery reads the history table of a database that
// was never migrated. A missing table counts as zero rows.
func l5HistoryRowsAfterFailedQuery(t *testing.T, dsn string) int {
	t.Helper()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open fixture db: %v", err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'tei_migration_history'`).Scan(&count); err != nil {
		t.Fatalf("read sqlite_master: %v", err)
	}
	if count == 0 {
		return 0
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM tei_migration_history`).Scan(&count); err != nil {
		t.Fatalf("read history: %v", err)
	}
	return count
}

// copyTree copies a directory tree.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
}

// A verify step's declared expectation gates the history row: a version whose
// measured count differs from `expect <count>` is a failed version, and a
// version that declares no count is refused rather than compared against zero.
func TestL5VerifyExpectationGatesTheHistoryRow(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	ws := l5SQLiteWorkspace(t)
	migrationsDir := filepath.Join(ws, "databases", "sales-core", "migrations")
	// The first definition leaves one NULL behind, so its verify step must fail.
	l5WriteVerifyMigration(t, migrationsDir, `INSERT INTO orders (id, note) VALUES ('o1', NULL);`)
	binary := l5Build(t, ws)
	dsn := filepath.Join(t.TempDir(), "verify.db")
	out, err := l5Run(t, binary, dsn, "migrate")
	if err == nil {
		t.Fatalf("a version whose verify step measured 1 against expect 0 succeeded: %s", out)
	}
	if !strings.Contains(out, "expects 0") && !strings.Contains(out, "expect") {
		t.Fatalf("the refusal does not name the declared expectation: %s", out)
	}

	// The same version with a data step that fills the NULL now passes.
	l5WriteVerifyMigration(t, migrationsDir, `UPDATE orders SET note = 'filled' WHERE note IS NULL;`)
	passed := l5Build(t, ws)
	out, err = l5Run(t, passed, dsn, "migrate")
	if err != nil {
		t.Fatalf("the corrected version failed its verify step: %v, %s", err, out)
	}
	if rows := l5HistoryRows(t, dsn); rows != 1 {
		t.Fatalf("history rows after the passing version = %d, want 1", rows)
	}
}

// l5WriteVerifyMigration writes a version with schema, data and a verify step
// that declares `expect 0`.
func l5WriteVerifyMigration(t *testing.T, migrationsDir, dataSQL string) {
	t.Helper()
	body := "migration " + l5MigrationID + " {\n    database sales_core\n    recovery forward-fix\n\n" +
		"    schema sql sqlite {\n        CREATE TABLE IF NOT EXISTS orders (id TEXT PRIMARY KEY, note TEXT);\n    }\n\n" +
		"    data sql sqlite {\n        " + dataSQL + "\n    }\n\n" +
		"    verify sql sqlite expect 0 {\n        SELECT COUNT(*) FROM orders WHERE note IS NULL;\n    }\n}\n"
	if err := os.WriteFile(filepath.Join(migrationsDir, l5MigrationID, "migration.tei"), []byte(body), 0o644); err != nil {
		t.Fatalf("write verify migration: %v", err)
	}
}

// The post-apply comparison checks the columns the schema step declares, not
// only that a table exists. A version whose data step leaves the table without
// a declared column is a failed version: no history row is written.
func TestL5MissingDesiredColumnRecordsNothing(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	ws := l5SQLiteWorkspace(t)
	migrationsDir := filepath.Join(ws, "databases", "sales-core", "migrations")
	// The schema step declares id and note; the data step rebuilds the table
	// with id only, so the declared shape is not there.
	body := "migration " + l5MigrationID + " {\n    database sales_core\n    recovery forward-fix\n\n" +
		"    schema sql sqlite {\n        CREATE TABLE IF NOT EXISTS orders (id TEXT PRIMARY KEY, note TEXT);\n    }\n\n" +
		"    data sql sqlite {\n        DROP TABLE orders;\n        CREATE TABLE orders (id TEXT PRIMARY KEY);\n    }\n}\n"
	if err := os.WriteFile(filepath.Join(migrationsDir, l5MigrationID, "migration.tei"), []byte(body), 0o644); err != nil {
		t.Fatalf("write migration: %v", err)
	}
	binary := l5Build(t, ws)
	dsn := filepath.Join(t.TempDir(), "missing-column.db")
	out, err := l5Run(t, binary, dsn, "migrate")
	if err == nil {
		t.Fatalf("a version that lost a declared column reported success: %s", out)
	}
	if !strings.Contains(out, "note") {
		t.Fatalf("the refusal does not name the missing column: %s", out)
	}
	if rows := l5HistoryRowsAfterFailedQuery(t, dsn); rows != 0 {
		t.Fatalf("history rows after a failed version = %d, want 0", rows)
	}

	// Declaring the columns the table really has lets the same version pass,
	// generated columns included.
	l5WriteMigration(t, migrationsDir, l5MigrationID, `CREATE TABLE IF NOT EXISTS orders (id TEXT PRIMARY KEY, shout TEXT GENERATED ALWAYS AS (upper(id)) VIRTUAL, kept TEXT GENERATED ALWAYS AS (lower(id)) STORED);`)
	fixed := l5Build(t, ws)
	out, err = l5Run(t, fixed, dsn, "migrate")
	if err != nil {
		t.Fatalf("the corrected version failed: %v, %s", err, out)
	}
	if rows := l5HistoryRowsAfterFailedQuery(t, dsn); rows != 1 {
		t.Fatalf("history rows after the corrected version = %d, want 1", rows)
	}
}

// The violation-rows declaration is the other check the grammar keeps apart
// from `expect <count>`. A row returned by the query is the failure, so the
// version must not get a history row; once the offending row is fixed the same
// version passes and is recorded.
func TestL5ViolationRowsVerifyStepGatesTheHistoryRow(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	ws := l5SQLiteWorkspace(t)
	migrationsDir := filepath.Join(ws, "databases", "sales-core", "migrations")
	l5WriteViolationMigration(t, migrationsDir, `INSERT INTO orders (id, note) VALUES ('o1', NULL);`)
	binary := l5Build(t, ws)
	dsn := filepath.Join(t.TempDir(), "violations.db")

	out, err := l5Run(t, binary, dsn, "migrate")
	if err == nil {
		t.Fatalf("a violations step that returned a row succeeded: %s", out)
	}
	if !strings.Contains(out, "violation") {
		t.Fatalf("the refusal does not say a violation row came back: %s", out)
	}
	if rows := l5HistoryRowsAfterFailedQuery(t, dsn); rows != 0 {
		t.Fatalf("history rows after a failed violations check = %d, want 0", rows)
	}

	// The same version ID with a data step that fills the NULL now holds.
	l5WriteViolationMigration(t, migrationsDir, `UPDATE orders SET note = 'filled' WHERE note IS NULL;`)
	fixed := l5Build(t, ws)
	out, err = l5Run(t, fixed, dsn, "migrate")
	if err != nil {
		t.Fatalf("the corrected version failed: %v, %s", err, out)
	}
	if rows := l5HistoryRowsAfterFailedQuery(t, dsn); rows != 1 {
		t.Fatalf("history rows after the passing version = %d, want 1", rows)
	}
}

// l5WriteViolationMigration writes a version with schema, data and a
// violation-rows verify step over the same table.
func l5WriteViolationMigration(t *testing.T, migrationsDir, dataSQL string) {
	t.Helper()
	body := "migration " + l5MigrationID + " {\n    database sales_core\n    recovery forward-fix\n\n" +
		"    schema sql sqlite {\n        CREATE TABLE IF NOT EXISTS orders (id TEXT PRIMARY KEY, note TEXT);\n    }\n\n" +
		"    data sql sqlite {\n        " + dataSQL + "\n    }\n\n" +
		"    verify sql sqlite violations {\n        SELECT id FROM orders WHERE note IS NULL;\n    }\n}\n"
	if err := os.WriteFile(filepath.Join(migrationsDir, l5MigrationID, "migration.tei"), []byte(body), 0o644); err != nil {
		t.Fatalf("write violation migration: %v", err)
	}
}

// migrate stops before it runs any statement when it cannot show that the
// versions fit the database (ADR-0049, decisions 1 to 3).
func TestL5MigrateStopsBeforeItRunsAnything(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	const first, drop = l5MigrationID, "20261211_002"
	ws := l5SQLiteWorkspace(t)
	l5WriteMigration(t, filepath.Join(ws, "databases", "sales-core", "migrations"), drop, `DROP TABLE orders;`)
	binary := l5Build(t, ws)
	// database makes a database by running migrate on an empty one, unless
	// migrated is false, and then the given statements.
	database := func(t *testing.T, migrated bool, statements ...string) string {
		t.Helper()
		dsn := filepath.Join(t.TempDir(), "guard.db")
		if migrated {
			if out, err := l5Run(t, binary, dsn, "migrate", "-allow-destructive", drop); err != nil {
				t.Fatalf("migrate an empty database: %v, %s", err, out)
			}
		}
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		for _, statement := range statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
		return dsn
	}
	// contents is every object with its definition, and the history.
	contents := func(t *testing.T, dsn string) string {
		t.Helper()
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var all string
		if err := db.QueryRow(`SELECT coalesce(group_concat(name || ':' || coalesce(sql, ''), char(10)), '') FROM (SELECT * FROM sqlite_master ORDER BY name)`).Scan(&all); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(all, "tei_migration_history") {
			var versions string
			if err := db.QueryRow(`SELECT coalesce(group_concat(version), '') FROM (SELECT version FROM tei_migration_history ORDER BY version)`).Scan(&versions); err != nil {
				t.Fatal(err)
			}
			all += "\n" + versions
		}
		return all
	}
	// The second version is pending on a database that holds a row.
	beforeDrop := []string{`DELETE FROM tei_migration_history WHERE version = '` + drop + `'`, `CREATE TABLE orders (id TEXT PRIMARY KEY)`, `INSERT INTO orders VALUES ('o1')`}

	for _, tc := range []struct {
		name, dsn string
		args      []string
		want      string
	}{
		{"tables without history", database(t, false, `CREATE TABLE legacy (id TEXT)`), nil, "legacy"},
		{"a view without history", database(t, false, `CREATE VIEW v AS SELECT 1 AS one`), nil, "no migration history"},
		{"tables without history, even when named", database(t, false, `CREATE TABLE legacy (id TEXT)`), []string{"-allow-destructive", drop}, "legacy"},
		{"destructive and not named, from an empty database", database(t, false), nil, "-allow-destructive " + drop},
		{"destructive and not named", database(t, true, beforeDrop...), nil, "-allow-destructive " + drop},
		{"another version named", database(t, true, beforeDrop...), []string{"-allow-destructive", first}, "-allow-destructive " + drop},
		{"a later version is applied", database(t, true, `DELETE FROM tei_migration_history WHERE version = '`+first+`'`), nil, first + " is not applied"},
		{"history of an unknown version", database(t, true, `INSERT INTO tei_migration_history (version, checksum, applied_at, tool) VALUES ('20991231_001', 'sha256:0', '', 'native')`), nil, "20991231_001"},
		{"an argument migrate does not take", database(t, true, beforeDrop...), []string{drop}, "does not take"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := contents(t, tc.dsn)
			out, err := l5Run(t, binary, tc.dsn, append([]string{"migrate"}, tc.args...)...)
			if err == nil || !strings.Contains(out, tc.want) {
				t.Fatalf("err = %v, want a refusal that says %q:\n%s", err, tc.want, out)
			}
			if after := contents(t, tc.dsn); after != before {
				t.Fatalf("the refused run changed the database:\n%s\nwas:\n%s", after, before)
			}
		})
	}

	named := database(t, true, beforeDrop...)
	if out, err := l5Run(t, binary, named, "migrate", "-allow-destructive", drop); err != nil || !strings.Contains(out, "applied "+drop) {
		t.Fatalf("the named version did not run: %v, %s", err, out)
	}
	if strings.Contains(contents(t, named), "orders:") {
		t.Fatal("the named version did not remove its table")
	}
}

// A trigger removes rows only when a later statement fires it, so the version
// that makes one has to be named. And a version runs only while the history is
// what the checks before the run read: the third version writes a history row,
// as another program could, and the fourth must not run.
func TestL5MigrateNamesATriggerAndStopsWhenTheHistoryChanged(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	const trigger = "20261211_002"
	ws := l5SQLiteWorkspace(t)
	versions := filepath.Join(ws, "databases", "sales-core", "migrations")
	// The first version of an empty database needs no name, even a destructive one.
	l5WriteMigration(t, versions, l5MigrationID, `CREATE TABLE orders (id TEXT PRIMARY KEY); DELETE FROM orders;`)
	l5WriteMigration(t, versions, trigger, `CREATE TRIGGER g AFTER INSERT ON orders BEGIN DELETE FROM orders WHERE id <> NEW.id; END; INSERT INTO orders VALUES ('o2');`)
	l5WriteMigration(t, versions, "20261211_003", `INSERT INTO tei_migration_history (version, checksum, applied_at, tool) VALUES ('another', 'sha256:0', '', 'native');`)
	l5WriteMigration(t, versions, "20261211_004", `CREATE TABLE late (id TEXT);`)
	binary := l5Build(t, ws)
	dsn := filepath.Join(t.TempDir(), "trigger.db")

	out, err := l5Run(t, binary, dsn, "migrate", "-allow-destructive", trigger)
	if err == nil || !strings.Contains(out, "20261211_004 was not applied") || !strings.Contains(out, "history changed") {
		t.Fatalf("a version ran after the history changed: %v, %s", err, out)
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	orders := func() string {
		t.Helper()
		var ids string
		if err := db.QueryRow(`SELECT group_concat(id) FROM orders`).Scan(&ids); err != nil {
			t.Fatal(err)
		}
		return ids
	}
	var late int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'late'`).Scan(&late); err != nil || late != 0 {
		t.Fatalf("the fourth version left %d table(s), %v", late, err)
	}

	// Only the first version is applied, and the table holds a row.
	for _, statement := range []string{
		`DROP TRIGGER g`, `DELETE FROM orders`, `INSERT INTO orders VALUES ('o1')`,
		`DELETE FROM tei_migration_history WHERE version <> '` + l5MigrationID + `'`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if out, err := l5Run(t, binary, dsn, "migrate"); err == nil || !strings.Contains(out, "-allow-destructive "+trigger) || orders() != "o1" {
		t.Fatalf("an unnamed trigger version: %v, orders %s, %s", err, orders(), out)
	}
	if out, _ := l5Run(t, binary, dsn, "migrate", "-allow-destructive", trigger); !strings.Contains(out, "20261211_004 was not applied") || orders() != "o2" {
		t.Fatalf("the named trigger version did not run: orders %s, %s", orders(), out)
	}

	// Declared exclusive, a run still stops when the history changed, and the next
	// one does not take over what it could omit.
	dsn = filepath.Join(t.TempDir(), "exclusive.db")
	if out, err := l5Run(t, binary, dsn, "migrate", "-exclusive"); err == nil || !strings.Contains(out, "20261211_004 was not applied") {
		t.Fatalf("an exclusive run went on after the history changed: %v, %s", err, out)
	}
	exclusive, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer exclusive.Close()
	if _, err := exclusive.Exec(`DELETE FROM tei_migration_history WHERE version <> '` + l5MigrationID + `'`); err != nil {
		t.Fatal(err)
	}
	if out, err := l5Run(t, binary, dsn, "migrate", "-exclusive"); err == nil || !strings.Contains(out, "-allow-destructive "+trigger) {
		t.Fatalf("the next exclusive run took over the omission: %v, %s", err, out)
	}
}

// SQLite can refuse the COMMIT itself: another connection still reads the
// database, or a deferred foreign key has no parent. The run stops there, the
// version leaves nothing behind, and a later migrate applies it once.
func TestL5RefusedCommitLeavesTheVersionUnapplied(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	const second, third = "20261211_002", "20261211_003"
	ws := l5SQLiteWorkspace(t)
	versions := filepath.Join(ws, "databases", "sales-core", "migrations")
	l5WriteMigration(t, versions, second, `CREATE TABLE line (order_id TEXT REFERENCES orders (id) DEFERRABLE INITIALLY DEFERRED); INSERT INTO line VALUES ('o1');`)
	l5WriteMigration(t, versions, third, `CREATE TABLE late (id TEXT);`)
	binary, firstOnly := l5Build(t, ws), l5Build(t, l5SQLiteWorkspace(t))

	for _, tc := range []struct{ name, params, want string }{
		{"another connection reads", "", "database is locked"},
		{"a deferred foreign key has no parent", "?_pragma=foreign_keys(1)", "FOREIGN KEY constraint failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dsn := filepath.Join(t.TempDir(), "commit.db")
			db, err := sql.Open("sqlite", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			state := func() string {
				t.Helper()
				var tables, applied string
				if err := db.QueryRow(`SELECT coalesce(group_concat(name), '') FROM (SELECT name FROM sqlite_master WHERE name IN ('orders', 'line', 'late') ORDER BY name)`).Scan(&tables); err != nil {
					t.Fatal(err)
				}
				if err := db.QueryRow(`SELECT coalesce(group_concat(version), '') FROM (SELECT version FROM tei_migration_history ORDER BY version)`).Scan(&applied); err != nil {
					t.Fatal(err)
				}
				return tables + " / " + applied
			}
			// Bring the database to where only the first version is applied.
			if out, err := l5Run(t, firstOnly, dsn, "migrate"); err != nil {
				t.Fatalf("apply the first version: %v, %s", err, out)
			}
			reader, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Rollback()
			if tc.params == "" {
				var n int
				if err := reader.QueryRow(`SELECT count(*) FROM orders`).Scan(&n); err != nil {
					t.Fatal(err)
				}
			}
			out, err := l5Run(t, binary, "file:"+filepath.ToSlash(dsn)+tc.params, "migrate")
			t.Logf("migrate said: %s", out)
			if err == nil || !strings.Contains(out, "commit migration "+second) || !strings.Contains(out, tc.want) {
				t.Fatalf("err = %v, want a failed commit of %s that says %q:\n%s", err, second, tc.want, out)
			}
			reader.Rollback()
			if got, want := state(), "orders / "+l5MigrationID; got != want {
				t.Fatalf("after the refused commit: %s, want %s", got, want)
			}

			// With the cause gone, the same binary applies what is left.
			if _, err := db.Exec(`INSERT INTO orders VALUES ('o1')`); err != nil {
				t.Fatal(err)
			}
			if out, err := l5Run(t, binary, "file:"+filepath.ToSlash(dsn)+tc.params, "migrate"); err != nil {
				t.Fatalf("migrate again: %v, %s", err, out)
			}
			if got, want := state(), "late,line,orders / "+strings.Join([]string{l5MigrationID, second, third}, ","); got != want {
				t.Fatalf("after migrating again: %s, want %s", got, want)
			}
			var lines int
			if err := db.QueryRow(`SELECT count(*) FROM line`).Scan(&lines); err != nil || lines != 1 {
				t.Fatalf("the second version left %d rows, want 1: %v", lines, err)
			}
		})
	}
}

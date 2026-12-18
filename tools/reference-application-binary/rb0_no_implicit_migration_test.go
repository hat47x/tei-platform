package main

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
	"tei/tools/reference-application-binary/internal/appgen"
)

// RBM-01 / RBM-01b: generated normal operations may use an existing DB,
// but must never create one or apply the bundled PostgreSQL migration.
func TestRB0GeneratedBinaryDoesNotImplicitlyMigrate(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}

	workspace := filepath.Join(repoRoot(t), "reference", "workspace")
	model, err := appgen.ExtractModel(workspace, "order_entry")
	if err != nil {
		t.Fatalf("extract model: %v", err)
	}
	sourceDir := t.TempDir()
	if _, err := appgen.Generate(model, sourceDir); err != nil {
		t.Fatalf("generate: %v", err)
	}
	migrations, err := os.ReadFile(filepath.Join(sourceDir, "migrations.go"))
	if err != nil {
		t.Fatalf("read generated migration: %v", err)
	}
	if !strings.Contains(string(migrations), "func applyMigrations(") ||
		!strings.Contains(string(migrations), "ON public.orders") {
		t.Fatal("fixture must retain its PostgreSQL-only bundled migration")
	}

	binary := filepath.Join(t.TempDir(), "order-entry")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if _, err := appgen.Build(workspace, "order_entry", sourceDir, binary, ""); err != nil {
		t.Fatalf("build generated binary: %v", err)
	}

	missing := filepath.Join(t.TempDir(), "does-not-exist.db")
	for _, command := range [][]string{
		{"query", "order_entry.recent_orders", "1"},
		{"command", "order_entry.submit_order"},
	} {
		cmd := exec.Command(binary, command...)
		cmd.Env = append(os.Environ(), "TEI_DSN="+missing)
		output, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(output), "database not initialized") {
			t.Fatalf("%v must reject missing DB without creating it: %v, %s", command, err, output)
		}
		if _, err := os.Stat(missing); !os.IsNotExist(err) {
			t.Fatalf("normal operation created DB %q: %v", missing, err)
		}
	}

	// Validation is pure in this generated reference and needs no DB or DSN.
	validate := exec.Command(binary, "validate", "sales.order_line.quantity_positive")
	validate.Env = append(os.Environ(), "TEI_DSN="+missing)
	validate.Stdin = strings.NewReader(`{"quantity":"2","lineNumber":1}`)
	out, err := validate.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "ok" {
		t.Fatalf("DB-independent validation: %v, %s", err, out)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("validation created DB %q: %v", missing, err)
	}

	existing := filepath.Join(t.TempDir(), "orders.db")
	db, err := sql.Open("sqlite", existing)
	if err != nil {
		t.Fatalf("create isolated fixture db: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE orders (id TEXT PRIMARY KEY, customer_id TEXT, amount TEXT, currency TEXT, created_at TEXT)`); err != nil {
		t.Fatalf("create fixture schema: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO orders VALUES ('o1','c1','100','USD','2026-11-14')`); err != nil {
		t.Fatalf("seed DB: %v", err)
	}
	before := rb0SchemaNames(t, db)

	query := exec.Command(binary, "query", "order_entry.recent_orders", "1")
	query.Env = append(os.Environ(), "TEI_DSN="+existing)
	out, err = query.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "o1") {
		t.Fatalf("query on existing DB should not execute PG migration: %v, %s", err, out)
	}
	// The generated command may write normal business data, but no migration DDL.
	command := exec.Command(binary, "command", "order_entry.submit_order")
	command.Env = append(os.Environ(), "TEI_DSN="+existing)
	command.Stdin = strings.NewReader(`{"id":"o2","customerID":"c1","amount":"200","currency":"USD"}`)
	out, err = command.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "committed") {
		t.Fatalf("business command on existing DB: %v, %s", err, out)
	}
	if after := rb0SchemaNames(t, db); after != before {
		t.Fatalf("normal operations modified SQLite schema: before=%s after=%s", before, after)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM orders").Scan(&count); err != nil || count != 2 {
		t.Fatalf("normal command effect not independently observed: count=%d err=%v", count, err)
	}

	// A hostile mode=rwc in the DSN must not override the generated read-only
	// connection or initialize a missing database.
	fileURI := fmt.Sprintf("file:%s?mode=rwc", filepath.ToSlash(missing))
	query = exec.Command(binary, "query", "order_entry.recent_orders", "1")
	query.Env = append(os.Environ(), "TEI_DSN="+fileURI)
	out, err = query.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "database not initialized") {
		t.Fatalf("URI with mode=rwc must not initialize: %v, %s", err, out)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("SQLite URI created DB %q: %v", missing, err)
	}
}

func rb0SchemaNames(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query("SELECT type, name, sql FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name")
	if err != nil {
		t.Fatalf("read SQLite schema: %v", err)
	}
	defer rows.Close()
	var parts []string
	for rows.Next() {
		var typ, name, sqlText string
		if err := rows.Scan(&typ, &name, &sqlText); err != nil {
			t.Fatalf("scan SQLite schema: %v", err)
		}
		parts = append(parts, typ+"|"+name+"|"+sqlText)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("SQLite schema rows: %v", err)
	}
	return strings.Join(parts, "\n")
}

// #4657: the read-only diagnosis of a SQLite database refuses another schema
// version with a reason, and leaves the database files as they were.
func TestRB0SchemaDiagnosisRefusesAndWritesNothing(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	ws := l5SQLiteWorkspace(t)
	migrations := filepath.Join(ws, "databases", "sales-core", "migrations")
	l5WriteMigration(t, migrations, l5MigrationID, `CREATE TABLE orders (id TEXT PRIMARY KEY, customer_id TEXT, amount TEXT, currency TEXT, created_at TEXT);`)
	current := l5Build(t, ws)

	l5WriteMigration(t, migrations, "20261299_001", `CREATE TABLE later (id TEXT);`)
	newer := l5Build(t, ws)
	if err := os.RemoveAll(filepath.Join(migrations, "20261299_001")); err != nil {
		t.Fatalf("drop the later version: %v", err)
	}
	l5WriteMigration(t, migrations, l5MigrationID, `CREATE TABLE orders (id TEXT PRIMARY KEY);`)
	changed := l5Build(t, ws)

	for _, journal := range []string{"delete", "wal"} {
		dir := t.TempDir()
		at := filepath.Join(dir, "at-current.db")
		ahead := filepath.Join(dir, "ahead.db")
		for dsn, binary := range map[string]string{at: current, ahead: newer} {
			if out, err := l5Run(t, binary, dsn, "migrate"); err != nil {
				t.Fatalf("migrate: %v, %s", err, out)
			}
			db, err := sql.Open("sqlite", dsn)
			if err != nil {
				t.Fatalf("open fixture db: %v", err)
			}
			if _, err := db.Exec("PRAGMA journal_mode=" + journal); err != nil {
				t.Fatalf("journal mode %s: %v", journal, err)
			}
			db.Close()
		}
		empty := filepath.Join(dir, "never-migrated.db")
		if err := os.WriteFile(empty, nil, 0o644); err != nil {
			t.Fatalf("create empty db: %v", err)
		}

		for _, c := range []struct {
			name, binary, dsn, verb, want string
		}{
			{"matching version", current, at, "query", ""},
			{"unapplied", current, empty, "query", "run `order_entry migrate` first"},
			{"changed definition", changed, at, "query", "applied from a different definition"},
			{"changed definition command", changed, at, "command", "applied from a different definition"},
			{"database ahead", current, ahead, "query", "does not carry (20261299_001)"},
			{"database ahead command", current, ahead, "command", "does not carry (20261299_001)"},
		} {
			args := []string{c.verb, "order_entry.recent_orders", "1"}
			if c.verb == "command" {
				args = []string{c.verb, "order_entry.submit_order"}
			}
			before := rb0Files(t, dir)
			out, err := l5Run(t, c.binary, c.dsn, args...)
			if c.want == "" && err != nil {
				t.Errorf("%s/%s: %v, %s", journal, c.name, err, out)
			}
			if c.want != "" && (err == nil || !strings.Contains(out, c.want)) {
				t.Errorf("%s/%s: want refusal %q, got %v, %s", journal, c.name, c.want, err, out)
			}
			if after := rb0Files(t, dir); after != before {
				t.Errorf("%s/%s wrote to the database directory:\nbefore %s\nafter  %s", journal, c.name, before, after)
			}
		}
	}
}

// #4657: a refused verb leaves alone what a connection opened for writing would
// change on its own: a log left by a live writer (checkpointed on close) and the
// file header (rewritten by a journal_mode pragma in the DSN).
func TestRB0RefusalLeavesLeftoverLogAndDSNPragmaUnapplied(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	ws := l5SQLiteWorkspace(t)
	migrations := filepath.Join(ws, "databases", "sales-core", "migrations")
	l5WriteMigration(t, migrations, l5MigrationID, `CREATE TABLE orders (id TEXT PRIMARY KEY, customer_id TEXT, amount TEXT, currency TEXT, created_at TEXT);`)
	current := l5Build(t, ws)
	l5WriteMigration(t, migrations, l5MigrationID, `CREATE TABLE orders (id TEXT PRIMARY KEY);`)
	changed := l5Build(t, ws)

	source := filepath.Join(t.TempDir(), "orders.db")
	if out, err := l5Run(t, current, source, "migrate"); err != nil {
		t.Fatalf("migrate: %v, %s", err, out)
	}
	plain, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read db: %v", err)
	}
	writer, err := sql.Open("sqlite", source)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	defer writer.Close()
	writer.SetMaxOpenConns(1)
	for _, stmt := range []string{
		"PRAGMA journal_mode=wal",
		"PRAGMA wal_autocheckpoint=0",
		"INSERT INTO orders (id) VALUES ('o1')",
	} {
		if _, err := writer.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	// Copied while the writer holds it, so the copy keeps a non-empty log.
	live, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read live db: %v", err)
	}
	wal, err := os.ReadFile(source + "-wal")
	if err != nil || len(wal) == 0 {
		t.Fatalf("fixture needs a non-empty log: %d bytes, %v", len(wal), err)
	}

	for _, fixture := range []struct {
		name, query string
		db, wal     []byte
	}{
		{"leftover wal", "", live, wal},
		{"journal_mode pragma", "?_pragma=journal_mode(wal)", plain, nil},
	} {
		for _, args := range [][]string{
			{"query", "order_entry.recent_orders", "1"},
			{"command", "order_entry.submit_order"},
		} {
			dir := t.TempDir()
			path := filepath.Join(dir, "orders.db")
			if err := os.WriteFile(path, fixture.db, 0o644); err != nil {
				t.Fatalf("write db: %v", err)
			}
			if fixture.wal != nil {
				if err := os.WriteFile(path+"-wal", fixture.wal, 0o644); err != nil {
					t.Fatalf("write wal: %v", err)
				}
			}
			dsn := path
			if fixture.query != "" {
				dsn = "file:" + filepath.ToSlash(path) + fixture.query
			}
			before := rb0Files(t, dir)
			out, err := l5Run(t, changed, dsn, args...)
			if err == nil || !strings.Contains(out, "applied from a different definition") {
				t.Errorf("%s %s: want refusal, got %v, %s", fixture.name, args[0], err, out)
			}
			if after := rb0Files(t, dir); after != before {
				t.Errorf("%s %s wrote to the database directory:\nbefore %s\nafter  %s", fixture.name, args[0], before, after)
			}
		}
	}
}

// Every database's migrations share one history keyed by version id, so
// generation refuses an id the binary could never record twice.
func TestRB0GenerationRefusesSharedMigrationID(t *testing.T) {
	ws := l5SQLiteWorkspace(t)
	other := filepath.Join(ws, "databases", "other", "migrations", l5MigrationID)
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	for _, dialect := range []string{"sqlite", "postgresql"} {
		body := "migration " + l5MigrationID + " {\n    database other\n    schema sql " + dialect + " {\n        CREATE TABLE other (id TEXT);\n    }\n}\n"
		if err := os.WriteFile(filepath.Join(other, "migration.tei"), []byte(body), 0o644); err != nil {
			t.Fatalf("write migration: %v", err)
		}
		_, err := appgen.ExtractModel(ws, l5ApplicationID)
		if err == nil || !strings.Contains(err.Error(), "migration id "+l5MigrationID+" is declared 2 times") {
			t.Errorf("%s: want duplicate id refusal, got %v", dialect, err)
		}
	}
}

// rb0Files lists every file in dir with its content digest. On a WAL database a
// reader itself creates or removes the shared-memory index and an empty log, so
// those two are not writes to the database; a log with content still counts.
func rb0Files(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	var parts []string
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		if strings.HasSuffix(e.Name(), "-shm") || (strings.HasSuffix(e.Name(), "-wal") && len(b) == 0) {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%x", e.Name(), sha256.Sum256(b)))
	}
	return strings.Join(parts, " ")
}

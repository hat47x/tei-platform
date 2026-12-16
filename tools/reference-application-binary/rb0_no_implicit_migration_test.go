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

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/tools/reference-application-binary/internal/appgen"
)

// Independent check of #9533: history at the time of the comparison.
func TestReviewHistoryAtCompare(t *testing.T) {
	const later = "20261212_001"
	ws1 := l5ShapeWorkspace(t, l5ShapeAll)
	one := l5Build(t, ws1)
	ws2 := l5ShapeWorkspace(t, l5ShapeAll)
	l5WriteMigration(t, filepath.Join(ws2, "databases", "sales-core", "migrations"), later, "CREATE TABLE later (a);")
	two := l5Build(t, ws2)

	base := filepath.Join(t.TempDir(), "one.db")
	if out, err := l5Run(t, one, base, "migrate"); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	l5Exec(t, base, "INSERT INTO orders VALUES (1, 'synthetic'); INSERT INTO order_lines VALUES (10, 1)")
	full := filepath.Join(t.TempDir(), "two.db")
	b, _ := os.ReadFile(base)
	os.WriteFile(full, b, 0o644)
	if out, err := l5Run(t, two, full, "migrate"); err != nil {
		t.Fatalf("%v %s", err, out)
	}

	run := func(name, from, change string) {
		path := filepath.Join(t.TempDir(), "app.db")
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(path, b, 0o644)
		if change != "" {
			l5Exec(t, path, change)
		}
		before := l5Dump(t, path)
		out, err := l5Run(t, two, path, "migrate")
		after := l5Dump(t, path)
		status := "exit0"
		if err != nil {
			status = "exit!=0"
		}
		t.Logf("SAYS %-34s | %s | unchanged=%v | %s", name, status, before == after, strings.ReplaceAll(strings.TrimSpace(out), "\n", " ; "))
		if before != after && from == full {
			t.Logf("CHANGED %s:\n%s\n--\n%s", name, before, after)
		}
		t.Logf("ROWS %-34s | history=%d orders=%d", name, strings.Count(after, "tei_migration_history row"), strings.Count(after, "orders row"))
	}
	trigger := func(body string) string {
		return "CREATE TRIGGER h AFTER INSERT ON tei_migration_history BEGIN " + body + "; END"
	}
	run("apply normally", base, "")
	run("apply, earlier row removed", base, trigger("DELETE FROM tei_migration_history WHERE version='"+l5MigrationID+"'"))
	run("apply, all rows removed", base, trigger("DELETE FROM tei_migration_history"))
	run("apply, earlier checksum changed", base, trigger("UPDATE tei_migration_history SET checksum='x' WHERE version='"+l5MigrationID+"'"))
	run("nothing pending", full, "")
	run("latest row deleted", full, "DELETE FROM tei_migration_history WHERE version='"+later+"'")
	run("earlier row deleted", full, "DELETE FROM tei_migration_history WHERE version='"+l5MigrationID+"'")
	run("history table dropped", full, "DROP TABLE tei_migration_history")
	run("checksum changed", full, "UPDATE tei_migration_history SET checksum='x' WHERE version='"+l5MigrationID+"'")
	run("model table dropped", full, "DROP TABLE order_lines")
}

// The text embedded in the generated app, run with its own SQLite.
func TestReviewCompositeForeignKeyInTheApp(t *testing.T) {
	model, err := appgen.ExtractModel(l5ShapeWorkspace(t, l5ShapeAll), l5ApplicationID)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := appgen.Generate(model, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := appgen.Build("", l5ApplicationID, dir, filepath.Join(t.TempDir(), "bin"), ""); err != nil {
		t.Log("build:", err)
		if _, err := appgen.Build(l5ShapeWorkspace(t, l5ShapeAll), l5ApplicationID, dir, filepath.Join(t.TempDir(), "bin"), ""); err != nil {
			t.Fatal(err)
		}
	}
	src := `package main

import (
	"context"
	"database/sql"
	"testing"
)

func TestReviewComposite(t *testing.T) {
	for _, c := range []struct{ name, fk string }{
		{"omitted", "REFERENCES p"},
		{"named in key order", "REFERENCES p (b, a)"},
		{"named swapped", "REFERENCES p (a, b)"},
	} {
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		if _, err := db.Exec("CREATE TABLE p (a INTEGER, b INTEGER, PRIMARY KEY (b, a)); CREATE TABLE k (x INTEGER, y INTEGER, FOREIGN KEY (x, y) " + c.fk + ")"); err != nil {
			t.Fatal(err)
		}
		var version string
		db.QueryRow("SELECT sqlite_version()").Scan(&version)
		tx, err := db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		rows, err := readShape(context.Background(), tx)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.table == "k" && r.stated[:6] != "column" {
				t.Logf("SAYS %s sqlite=%s: %s", c.name, version, r.stated)
			}
		}
		tx.Rollback()
		db.Close()
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "review_test.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "TestReviewComposite", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatal(err)
	}
}

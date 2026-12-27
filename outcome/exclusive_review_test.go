package main

import (
	"database/sql"
	"debug/buildinfo"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const reviewSecond, reviewThird = "20261211_002", "20261211_003"

func reviewLogBuild(t *testing.T, binary string) {
	t.Helper()
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range info.Deps {
		if dep.Path == "modernc.org/sqlite" {
			t.Logf("built with %s, %s %s, replaced %v", info.GoVersion, dep.Path, dep.Version, dep.Replace)
		}
	}
}

func reviewState(t *testing.T, dsn string) string {
	t.Helper()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var tables, history, columns string
	for q, into := range map[string]*string{
		`SELECT coalesce(group_concat(name), '') FROM (SELECT name FROM sqlite_master WHERE name IN ('orders','gone','late') ORDER BY name)`: &tables,
		`SELECT coalesce(group_concat(version), '') FROM (SELECT version FROM tei_migration_history ORDER BY version)`:                       &history,
		`SELECT group_concat(name) FROM pragma_table_info('tei_migration_history')`:                                                          &columns,
	} {
		if err := db.QueryRow(q).Scan(into); err != nil {
			t.Fatal(err)
		}
	}
	return tables + " / " + history + " / " + columns
}

func reviewExclusiveWorkspace(t *testing.T) string {
	ws := l5SQLiteWorkspace(t)
	versions := filepath.Join(ws, "databases", "sales-core", "migrations")
	l5WriteMigration(t, versions, reviewSecond, `DELETE FROM orders;`)
	l5WriteMigration(t, versions, reviewThird, `CREATE TABLE late (id TEXT); DELETE FROM orders;`)
	return ws
}

// The declared run is refused at the COMMIT of the second version: it does not go
// on, and the declaration does not carry over to the next run.
func TestReviewExclusiveRefusedCommit(t *testing.T) {
	first, all := l5Build(t, l5SQLiteWorkspace(t)), l5Build(t, reviewExclusiveWorkspace(t))
	six := "version,checksum,applied_at,tool,exclusive,consent_omitted"
	for _, legacy := range []bool{false, true} {
		dsn := filepath.Join(t.TempDir(), "x.db")
		if out, err := l5Run(t, first, dsn, "migrate", "-exclusive"); err != nil {
			t.Fatal(err, out)
		}
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		columns := six
		if legacy {
			columns = "version,checksum,applied_at,tool"
			for _, c := range []string{"exclusive", "consent_omitted"} {
				if _, err := db.Exec(`ALTER TABLE tei_migration_history DROP COLUMN ` + c); err != nil {
					t.Fatal(err)
				}
			}
		}
		if out, err := l5Run(t, all, dsn, "migrate", "-exclusive"); err == nil || !strings.Contains(out, "-allow-destructive "+reviewSecond) || !strings.Contains(out, "-allow-destructive "+reviewThird) {
			t.Fatalf("legacy=%v: the declaration carried over: %v %s", legacy, err, out)
		}
		reader, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if err := reader.QueryRow(`SELECT count(*) FROM orders`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out, err := l5Run(t, all, dsn, "migrate", "-exclusive", "-allow-destructive", reviewSecond, "-allow-destructive", reviewThird)
		reader.Rollback()
		t.Logf("legacy=%v: %s", legacy, out)
		if err == nil || !strings.Contains(out, "commit migration "+reviewSecond) {
			t.Fatalf("the commit was not refused: %v %s", err, out)
		}
		if got, want := reviewState(t, dsn), "orders / "+l5MigrationID+" / "+columns; got != want {
			t.Fatalf("after the refused commit: %s, want %s", got, want)
		}
		if out, err := l5Run(t, all, dsn, "migrate", "-allow-destructive", reviewSecond, "-allow-destructive", reviewThird); err != nil {
			t.Fatal(err, out)
		}
		if got, want := reviewState(t, dsn), "late,orders / "+strings.Join([]string{l5MigrationID, reviewSecond, reviewThird}, ",")+" / "+six; got != want {
			t.Fatalf("at the end: %s, want %s", got, want)
		}
		db.Close()
	}
}

// Two declared runs at once on an empty database: whatever each says, no version
// is recorded twice, and a version recorded as omitted ran under a declaration.
func TestReviewTwoExclusiveRuns(t *testing.T) {
	all := l5Build(t, reviewExclusiveWorkspace(t))
	outcomes := map[string]int{}
	for i := 0; i < 40; i++ {
		dsn := filepath.Join(t.TempDir(), "two.db")
		said, failed := make([]string, 2), make([]error, 2)
		var wg sync.WaitGroup
		for k := range said {
			wg.Add(1)
			go func() { defer wg.Done(); said[k], failed[k] = l5Run(t, all, dsn, "migrate", "-exclusive") }()
		}
		wg.Wait()
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			t.Fatal(err)
		}
		var rows, versions, bad int
		var made int
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'tei_migration_history'`).Scan(&made); err != nil {
			t.Fatal(err)
		}
		if made == 0 {
			db.Close()
			if failed[0] == nil || failed[1] == nil {
				t.Fatalf("a run succeeded without a history: %q", said)
			}
			outcomes["both stopped before the history table"]++
			continue
		}
		if err := db.QueryRow(`SELECT count(*), count(DISTINCT version), coalesce(sum(consent_omitted > exclusive OR exclusive <> 1), 0) FROM tei_migration_history`).Scan(&rows, &versions, &bad); err != nil {
			t.Fatal(err, said)
		}
		db.Close()
		if rows != versions || bad != 0 {
			t.Fatalf("rows %d, versions %d, bad %d: %q", rows, versions, bad, said)
		}
		ok := 0
		for k := range said {
			if failed[k] == nil {
				ok++
				if rows != 3 {
					t.Fatalf("a run succeeded with %d versions: %q", rows, said)
				}
			}
		}
		outcomes[strings.Repeat("ok ", ok)+strings.Repeat("stopped ", 2-ok)]++
		if ok == 0 {
			t.Logf("both stopped with %d versions: %q", rows, said)
		}
	}
	t.Logf("outcomes: %v", outcomes)
}

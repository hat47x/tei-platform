package appgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Generating runs SQL of the Source. It must end, and must leave the files of
// the machine alone even where the reading that refuses ATTACH misses one.
func TestSchemaAfterEndsAndOpensNoFile(t *testing.T) {
	dir := t.TempDir()
	kept := filepath.Join(dir, "kept.db")
	if err := os.WriteFile(kept, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, sql, want string }{
		{"a new file", "ATTACH '" + filepath.Join(dir, "new.db") + "' AS o; CREATE TABLE o.t (a)", "too many attached databases"},
		{"a file that exists", "ATTACH '" + kept + "' AS o; CREATE TABLE o.t (a)", "too many attached databases"},
		{"a copy", "VACUUM INTO '" + filepath.Join(dir, "copy.db") + "'", "VACUUM"},
		{"no end", "CREATE TABLE t AS WITH RECURSIVE r(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r) SELECT count(*) AS n FROM r", "deadline exceeded"},
		{"rows without end", "CREATE TABLE t (a); INSERT INTO t WITH RECURSIVE r(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r) SELECT zeroblob(1000000) FROM r", "database or disk is full"},
		{"temporary rows without end", "CREATE TEMP TABLE t (a); INSERT INTO t WITH RECURSIVE r(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r) SELECT zeroblob(1000000) FROM r", "database or disk is full"},
	} {
		limit := 2 * time.Second
		if strings.HasSuffix(tc.name, "rows without end") { // the size ends it, not the time
			limit = versionsRunLimit
		}
		started := time.Now()
		_, _, err := schemaAfter("sales_core", []MigrationView{{ID: "v1", SchemaSQL: tc.sql}}, limit)
		if err == nil || !strings.Contains(err.Error(), "v1") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want %q, got %v", tc.name, tc.want, err)
		}
		if took := time.Since(started); took > 30*time.Second {
			t.Errorf("%s: ended after %s", tc.name, took)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(kept)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || info.Size() != 0 {
		t.Fatalf("the versions touched files: %v, %s holds %d bytes", entries, kept, info.Size())
	}
}

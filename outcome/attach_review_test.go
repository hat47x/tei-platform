package migration_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"modernc.org/sqlite"
	"tei/internal/database/migration"
	"tei/internal/environment"
)

// Review only: can a version's SQL reach another file while a generator rehearses it?
func TestReviewRehearsalFiles(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ name, sql string }{
		{"attach", "ATTACH '%' AS x; CREATE TABLE x.t(a); INSERT INTO x.t VALUES(1)"},
		{"vacuum", "VACUUM INTO '%'"},
		{"table", "CREATE TABLE t(a)"},
	} {
		for _, limited := range []bool{false, true} {
			for _, inTx := range []bool{true, false} {
				dir := t.TempDir()
				out := filepath.Join(dir, "out.db")
				db, err := sql.Open("sqlite", ":memory:")
				if err != nil {
					t.Fatal(err)
				}
				conn, err := db.Conn(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if limited {
					if _, err := sqlite.Limit(conn, 7, 0); err != nil {
						t.Fatal(err)
					}
				}
				text := ""
				for _, r := range tc.sql {
					if r == '%' {
						text += out
					} else {
						text += string(r)
					}
				}
				var runErr error
				if inTx {
					tx, err := conn.BeginTx(ctx, nil)
					if err != nil {
						t.Fatal(err)
					}
					if _, runErr = tx.ExecContext(ctx, text); runErr == nil {
						runErr = tx.Commit()
					} else {
						tx.Rollback()
					}
				} else {
					_, runErr = conn.ExecContext(ctx, text)
				}
				conn.Close()
				db.Close()
				_, statErr := os.Stat(out)
				t.Logf("RESULT %-6s tx=%-5v limited=%-5v file=%-5v err=%v", tc.name, inTx, limited, statErr == nil, runErr)
			}
		}
		found, err := migration.DestructiveStatements(environment.ProviderSQLite, "20261227_001", []string{tc.sql})
		t.Logf("RESULT classify %s: %q %v", tc.name, migration.DescribeDestructive(found), err)
	}
}

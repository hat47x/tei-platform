package notebook

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestSQLPostgresReadsNumericColumns is the repeatable form of the real
// PostgreSQL acceptance. It runs only when TEI_NOTEBOOK_PG_DSN names a
// disposable database; the default run skips, so a shared or production
// database is never touched by an ordinary `go test`.
func TestSQLPostgresReadsNumericColumns(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEI_NOTEBOOK_PG_DSN"))
	if dsn == "" {
		t.Skip("TEI_NOTEBOOK_PG_DSN is not set; the real PostgreSQL acceptance did not run")
	}
	database, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := database.Ping(); err != nil {
		t.Fatal(err)
	}
	// Confirm the database identity before creating any table.
	const isolatedDB = "tei_notebook_e2e"
	if os.Getenv("TEI_NOTEBOOK_PG_CONFIRM_ISOLATED") != isolatedDB {
		t.Fatal("TEI_NOTEBOOK_PG_CONFIRM_ISOLATED must name the disposable database")
	}
	var actualDB string
	if err := database.QueryRow("SELECT current_database()").Scan(&actualDB); err != nil {
		t.Fatal(err)
	}
	if actualDB != isolatedDB {
		t.Fatalf("refusing to create test tables in database %q", actualDB)
	}
	table := fmt.Sprintf("nb_pg_acceptance_%d", time.Now().UnixNano())
	if _, err := database.Exec("CREATE TABLE " + table + " (region text, amount numeric)"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = database.Exec("DROP TABLE " + table) }()
	if _, err := database.Exec("INSERT INTO " + table + " VALUES ('East', 10.5), ('West', 20), ('East', 4.5)"); err != nil {
		t.Fatal(err)
	}
	session := NewSession(SessionOptions{DBPath: dsn})
	defer session.Close()
	observations, err := session.Execute(`rows = sql("SELECT region, amount FROM ` + table + ` ORDER BY region")
total = sum(rows, amount)
expect(total, 35, "postgres total")`)
	if err != nil {
		t.Fatal(err)
	}
	value := observations[0].Value.Table
	if value.Height() != 3 {
		t.Fatalf("rows=%d", value.Height())
	}
	if value.Columns[1].Kind != KindNumber {
		t.Fatalf("amount kind=%s", value.Columns[1].Kind)
	}
	if !session.AssertionsPassed() {
		t.Fatalf("assertions=%v", session.Assertions())
	}
}

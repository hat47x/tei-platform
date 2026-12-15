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

	// The numeric reader must distinguish values even when float64 cannot.
	for _, query := range []string{
		"SELECT 9007199254740992::bigint AS n",
		"SELECT 9007199254740993::bigint AS n",
		"SELECT 1.00000000000000001::numeric AS n",
		"SELECT 1e309::numeric AS n",
		"SELECT 'NaN'::double precision AS n",
		"SELECT 'Infinity'::double precision AS n",
		"SELECT '-Infinity'::double precision AS n",
		"SELECT 'NaN'::real AS n",
		"SELECT 'Infinity'::real AS n",
		"SELECT '-Infinity'::real AS n",
	} {
		got, err := session.SQL(query)
		if got != nil || err == nil || !strings.Contains(err.Error(), "supported precision") {
			t.Fatalf("precision rejection: table=%v, error=%v", got, err)
		}
	}
	got, err := session.SQL("SELECT 9007199254740991::bigint AS n, 0.1::numeric AS fraction, 9007199254740993::bigint::text AS original, '007'::text AS code")
	if err != nil {
		t.Fatal(err)
	}
	if got.Height() != 1 || len(got.Rows[0]) != 4 {
		t.Fatalf("unexpected shape: %v", got)
	}
	row := got.Rows[0]
	if row[0].Kind != KindNumber || row[0].Number != 9007199254740991 ||
		row[1].Kind != KindNumber || row[1].Number != 0.1 ||
		row[2].Kind != KindText || row[2].Text != "9007199254740993" ||
		row[3].Kind != KindText || row[3].Text != "007" {
		t.Fatalf("unexpected precision witness: %v", row)
	}
	finite, err := session.SQL("SELECT 0.5::real AS r, 0.1::double precision AS d, ('NaN'::double precision)::text AS n, ('Infinity'::double precision)::text AS i")
	if err != nil || finite == nil || finite.Height() != 1 || finite.Width() != 4 {
		t.Fatalf("finite and text projection: table=%v, error=%v", finite, err)
	}
	for i, want := range []Value{Number(0.5), Number(0.1), TextValue("NaN"), TextValue("Infinity")} {
		if !finite.Cell(0, i).Equal(want) {
			t.Fatalf("column %d: got %v, want %v", i, finite.Cell(0, i), want)
		}
	}
	assertSQLPrecisionPublication(t, session)
}


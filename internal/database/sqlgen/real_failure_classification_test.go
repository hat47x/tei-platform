package sqlgen_test

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/database/sqlgen"
	"tei/internal/database/sqlgen/postgres"
	"tei/internal/failure"
)

// The failure model classifies database errors by their provider code
// (`classifyCode` maps SQLSTATE `23505` to `failure.BusinessRejection`), but
// the existing tests judge the classification from synthesized errors. This
// test measures the classification against an error **raised by a real
// PostgreSQL server**: the server, not the test, decides which code the error
// carries.
//
// The expected shape is written from the model (a unique violation duplicates
// the write, so it is a business rejection, not retryable, with no unknown
// effect) and from the DDL this test states — order 1001's line 1 carries the
// primary key `order_line_id = 1`, so the duplicate insert is refused by the
// server.
func TestARealPostgresUniqueViolationClassifiesAsBusinessRejection(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the real PostgreSQL classification was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	// The minimal table the probe needs: one line per order, identified by its
	// order_line_id. The DDL is stated here (not generated) so the probe does
	// not depend on the generator's output.
	for _, table := range []string{"public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines cascade"); err != nil {
			t.Errorf("cannot clean up: %v", err)
		}
	})
	ddl := `create table public.order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric(12,3),
		unit_price numeric(12,2),
		shipped_on date
	)`
	if _, err := db.Exec(ddl); err != nil {
		t.Fatalf("cannot apply the probe DDL: %v\n%s", err, ddl)
	}
	first := `insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values (1, 1001, 1, 'M-100', 1, 10, null)`
	if _, err := db.Exec(first); err != nil {
		t.Fatalf("cannot seed the first line: %v", err)
	}

	// Re-insert an existing line: the server refuses it with a unique
	// violation (the DDL declares the primary key). The server's error, not
	// the test's, carries the SQLSTATE the classifier reads.
	duplicate := `insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values (1, 1001, 1, 'M-100', 1, 10, null)`
	_, serverErr := db.Exec(duplicate)
	if serverErr == nil {
		t.Fatal("the duplicate insert was accepted although the primary key already exists")
	}

	// The product's intended route: the postgres package converts the driver
	// error into a CodeCarrier first, then the model classifies by code.
	adapted := postgres.FailureOf(serverErr)
	f := sqlgen.ToDatabaseFailure("postgres", adapted)
	if f == nil {
		t.Fatalf("the real server error did not classify: %v", serverErr)
	}
	if f.Kind() != failure.BusinessRejection {
		t.Fatalf("kind=%v, want business rejection: a unique violation duplicates the write", f.Kind())
	}
	if f.HasEffectUnknown() {
		t.Fatalf("effect unknown must not stand for a classification the server made")
	}
	if f.Retryable() != failure.NotRetryable {
		t.Fatalf("retryable=%v, want not retryable: resending duplicates the record again", f.Retryable())
	}
	// The code the server raised is carried, not swallowed.
	if f.FailureCode() != "POSTGRES_UNIQUE_VIOLATION" {
		t.Fatalf("code=%q, want POSTGRES_UNIQUE_VIOLATION", f.FailureCode())
	}
	// The message carries the server's SQLSTATE (a localized server may not
	// speak English, but the SQLSTATE number is stable), so the caller can see
	// which constraint was violated.
	if !strings.Contains(f.FailureMessage(), "SQLSTATE 23505") {
		t.Fatalf("message=%q, want the server's SQLSTATE", f.FailureMessage())
	}
}

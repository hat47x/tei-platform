package main

import (
	"database/sql"
	"strings"
	"testing"
	"time"
)

// The real-PostgreSQL tests of `cmd/tei` each read the same table the reference
// Workspace's detail Query names: `public.order_lines`. Before this helper each
// test wrote the CREATE statement itself, so the table's shape was 12 different
// declarations of the same five columns (some nullable here, some there), and a
// column the Query started to return had to be added to 30 hand-written
// statements at once.
//
// This helper owns the statement and its cleanup. A test states only what it
// needs beyond the columns every test uses: whether `quantity` or `unit_price`
// may hold no value, and any further column as a full definition
// (`"settled boolean"`).
//
// The columns are the ones the reference persistence declares, with the types
// and widths the seed uses. The required ones are NOT NULL; `shipped_on` is a
// `date` and nullable because the persistence mapping says `date optional`.
// A test that needs a row holding no value says so in the spec.
type orderLinesTableSpec struct {
	// QuantityNullable and UnitPriceNullable drop the NOT NULL constraint from
	// those columns, so a row can hold no value there.
	QuantityNullable  bool
	UnitPriceNullable bool
	// Extra lists further columns as full definitions, in declaration order:
	// `"settled boolean"`, `"deadline_on date"`.
	Extra []string
}

// createOrderLinesTable creates `public.order_lines` for a test and drops it
// afterwards. A test that needs a table of its own shape states the shape here
// rather than writing SQL, so the statements cannot drift apart.
func createOrderLinesTable(t *testing.T, db *sql.DB, spec orderLinesTableSpec) {
	t.Helper()
	quantity := "numeric(12,3)"
	if !spec.QuantityNullable {
		quantity += " not null"
	}
	unitPrice := "numeric(12,2)"
	if !spec.UnitPriceNullable {
		unitPrice += " not null"
	}
	columns := []string{
		"order_line_id bigint primary key",
		"order_id bigint not null",
		"line_number bigint not null",
		"item_code varchar not null",
		"quantity " + quantity,
		"unit_price " + unitPrice,
		"shipped_on date",
	}
	columns = append(columns, spec.Extra...)
	statement := "create table public.order_lines (\n\t\t" + strings.Join(columns, ",\n\t\t") + "\n\t)"
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatalf("cannot clear the disposable order lines table: %v", err)
	}
	if _, err := db.Exec(statement); err != nil {
		t.Fatalf("cannot create the order lines table: %v\nstatement:\n%s", err, statement)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
			t.Errorf("cannot clean up the disposable order lines table: %v", err)
		}
	})
}

// readOrderLineShippedOn reads one nullable calendar day without formatting it
// in SQL. sql.NullTime keeps a missing day distinct from every real day.
func readOrderLineShippedOn(t *testing.T, db *sql.DB, orderLineID int64) sql.NullTime {
	t.Helper()
	var shippedOn sql.NullTime
	if err := db.QueryRow(`select shipped_on from public.order_lines where order_line_id = $1`, orderLineID).Scan(&shippedOn); err != nil {
		t.Fatal(err)
	}
	return shippedOn
}

// readOrderLinesShippedOn reads every shipped_on value for an order in line
// order, including rows whose day is NULL.
func readOrderLinesShippedOn(t *testing.T, db *sql.DB, orderID int64) []sql.NullTime {
	t.Helper()
	rows, err := db.Query(`select shipped_on from public.order_lines where order_id = $1 order by order_line_id`, orderID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var shipped []sql.NullTime
	for rows.Next() {
		var day sql.NullTime
		if err := rows.Scan(&day); err != nil {
			t.Fatal(err)
		}
		shipped = append(shipped, day)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return shipped
}

// requireOrderLineShippedOn compares the calendar fields of a nullable date.
// An empty want is the independently stated NULL expectation.
func requireOrderLineShippedOn(t *testing.T, orderLine int, got sql.NullTime, want string) {
	t.Helper()
	if want == "" {
		if got.Valid {
			t.Fatalf("row %d shipped_on=%s, want NULL", orderLine, got.Time.Format("2006-01-02"))
		}
		return
	}
	wantDay, err := time.Parse("2006-01-02", want)
	if err != nil {
		t.Fatalf("invalid expected shipped_on day %q: %v", want, err)
	}
	if !got.Valid {
		t.Fatalf("row %d shipped_on=NULL, want %s", orderLine, want)
	}
	year, month, day := got.Time.Date()
	if year != wantDay.Year() || month != wantDay.Month() || day != wantDay.Day() {
		t.Fatalf("row %d shipped_on=%s, want %s", orderLine, got.Time.Format("2006-01-02"), want)
	}
}

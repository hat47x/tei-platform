package main

import (
	"database/sql"
	"strings"
	"testing"
)

// The real-PostgreSQL tests of `cmd/tei` each read the same table the reference
// Workspace's detail Query names: `public.order_lines`. Before this helper each
// test wrote the CREATE statement itself, so the table's shape was 12 different
// declarations of the same five columns (some nullable here, some there), and a
// column the Query started to return had to be added to 30 hand-written
// statements at once.
//
// This helper owns the statement and its cleanup. A test states only what it
// needs beyond the five columns every test uses: whether `quantity` or
// `unit_price` may hold no value, and any further column as a full definition
// (`"shipped_on date"`).
//
// The columns are the ones the reference persistence declares, with the widths
// the seed uses. The required ones are NOT NULL; `shipped_on` is nullable
// because the persistence mapping declares it optional. A test that needs a row
// holding no value says so in the spec.
type orderLinesTableSpec struct {
	// QuantityNullable and UnitPriceNullable drop the NOT NULL constraint from
	// those columns, so a row can hold no value there.
	QuantityNullable  bool
	UnitPriceNullable bool
	// Extra lists further columns as full definitions, in declaration order:
	// `"shipped_on date"`, `"settled boolean"`, `"deadline_on varchar(10)"`.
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
		"shipped_on varchar",
	}
	statement := "create table public.order_lines (\n\t\t" +
		strings.Join(mergeOrderLinesColumns(columns, spec.Extra), ",\n\t\t") + "\n\t)"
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

// mergeOrderLinesColumns gives an Extra entry the place of the baseline column
// with the same name, so a test can say `shipped_on date` (the reference
// persistence says optional `varchar`) without the statement declaring the
// column twice.
func mergeOrderLinesColumns(baseline, extra []string) []string {
	merged := make([]string, 0, len(baseline)+len(extra))
	merged = append(merged, baseline...)
	for _, statement := range extra {
		name := strings.Fields(statement)[0]
		replaced := false
		for i, existing := range merged {
			if strings.Fields(existing)[0] == name {
				merged[i] = statement
				replaced = true
				break
			}
		}
		if !replaced {
			merged = append(merged, statement)
		}
	}
	return merged
}

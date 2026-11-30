package main

import (
	"database/sql"
	"strings"
	"testing"
)

// orderLinesTableBaseColumns is the physical shape the real-PostgreSQL tests
// share: the columns the reference persistence stores, the columns the reference
// `find_by_order` Query returns, and the column the relation-storage names.
//
// quantity and unit_price are nullable so a fixture can seed a row that holds no
// value: the readers report such a row as ValueNull rather than as a number the
// row never held. shipped_on is the reference Workspace's calendar day, stored as
// varchar in the form YYYY-MM-DD.
var orderLinesTableBaseColumns = []string{
	"order_line_id bigint primary key",
	"order_id bigint not null",
	"line_number bigint not null",
	"item_code varchar not null",
	"quantity numeric(12,3)",
	"unit_price numeric(12,2)",
	"shipped_on varchar(10)",
}

// orderLinesTableDDL is the statement createOrderLinesTable runs. An extra whose
// column name matches a base column replaces that base definition, so a fixture
// can state a different type or nullability for a column the tests share; every
// other extra is appended in the order the caller gave it.
func orderLinesTableDDL(extraColumns ...string) string {
	replaced := map[string]bool{}
	for _, extra := range extraColumns {
		if name := strings.Fields(extra); len(name) > 0 {
			replaced[name[0]] = true
		}
	}
	columns := make([]string, 0, len(orderLinesTableBaseColumns)+len(extraColumns))
	for _, column := range orderLinesTableBaseColumns {
		if name := strings.Fields(column); len(name) > 0 && replaced[name[0]] {
			continue
		}
		columns = append(columns, column)
	}
	columns = append(columns, extraColumns...)
	return "create table public.order_lines (\n\t\t" + strings.Join(columns, ",\n\t\t") + "\n\t)"
}

// createOrderLinesTable creates public.order_lines from the shared columns plus
// the extra column definitions the caller names, and drops it when the test
// ends. A test that needs a column of its own appends it here instead of writing
// the whole DDL again, so the reference Query gaining a column is one edit in
// this file rather than thirty copies.
func createOrderLinesTable(t *testing.T, db *sql.DB, extraColumns ...string) {
	t.Helper()
	if _, err := db.Exec(orderLinesTableDDL(extraColumns...)); err != nil {
		t.Fatalf("cannot create the order lines table: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
			t.Errorf("cannot clean up disposable order lines: %v", err)
		}
	})
}

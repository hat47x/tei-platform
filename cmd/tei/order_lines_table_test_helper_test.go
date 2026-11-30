package main

import (
	"database/sql"
	"strings"
	"testing"
)

// orderLinesTableOptions says how a test's physical order_lines table differs
// from the reference shape.
type orderLinesTableOptions struct {
	QuantityNullable  bool     // quantity numeric(12,3) without "not null"
	UnitPriceNullable bool     // unit_price numeric(12,2) without "not null"
	ExtraColumns      []string // rendered verbatim, in order, e.g. "shipped_on date" or "settled boolean"
}

// createOrderLinesTable creates the physical table the reference Query reads.
// Each test states only its differences, so the columns every test shares are
// written once.
func createOrderLinesTable(t *testing.T, db *sql.DB, options orderLinesTableOptions) {
	t.Helper()
	quantity := "    quantity numeric(12,3) not null"
	if options.QuantityNullable {
		quantity = "    quantity numeric(12,3)"
	}
	unitPrice := "    unit_price numeric(12,2) not null"
	if options.UnitPriceNullable {
		unitPrice = "    unit_price numeric(12,2)"
	}
	columns := []string{
		"    order_line_id bigint primary key",
		"    order_id bigint not null",
		"    line_number bigint not null",
		"    item_code varchar not null",
		quantity,
		unitPrice,
	}
	for _, extra := range options.ExtraColumns {
		columns = append(columns, "    "+extra)
	}
	statement := "create table public.order_lines (\n" + strings.Join(columns, ",\n") + "\n)"
	if _, err := db.Exec(statement); err != nil {
		t.Fatal(err)
	}
}

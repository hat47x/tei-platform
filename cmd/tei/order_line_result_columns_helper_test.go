package main

import (
	"strings"
	"testing"
)

// The helper must extend the reference Query and realization without depending
// on which line happens to be last: a reference column added after `unit_price`
// must not break it.
func TestAppendSelectColumnsAddsAtTheEndOfTheList(t *testing.T) {
	const sql = "SELECT\n    order_line_id,\n    line_number,\n    item_code,\n    quantity,\n    unit_price\nFROM public.order_lines\nWHERE order_id = :order_id\nORDER BY line_number, order_line_id;\n"
	got, err := appendSelectColumns(sql, [][2]string{{"shipped_on", "sales.order_line.shipped_on"}})
	if err != nil {
		t.Fatalf("appendSelectColumns: %v", err)
	}
	if got == sql {
		t.Fatal("the SELECT list was not extended")
	}
	for _, want := range []string{"    unit_price,\n", "    shipped_on\n", "FROM public.order_lines\n", "ORDER BY line_number, order_line_id;\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the edited SQL does not hold %q:\n%s", want, got)
		}
	}
}

// Extending twice keeps a comma in the right place.
func TestAppendSelectColumnsTwiceKeepsSeparators(t *testing.T) {
	const sql = "SELECT\n    unit_price\nFROM public.order_lines\n"
	once, err := appendSelectColumns(sql, [][2]string{{"a", "sales.order_line.a"}})
	if err != nil {
		t.Fatal(err)
	}
	twice, err := appendSelectColumns(once, [][2]string{{"b", "sales.order_line.b"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"    unit_price,\n", "    a,\n", "    b\n", "FROM public.order_lines\n"} {
		if !strings.Contains(twice, want) {
			t.Fatalf("the twice-edited SQL does not hold %q:\n%s", want, twice)
		}
	}
}

// The result block gains one mapping line per column, in order.
func TestAppendResultColumnsAddsToTheResultBlock(t *testing.T) {
	const realization = "contract-query-sql-realization {\n    result {\n        column unit_price -> sales.order_line.unit_price\n    }\n}\n"
	got, err := appendResultColumns(realization, [][2]string{{"shipped_on", "sales.order_line.shipped_on"}})
	if err != nil {
		t.Fatalf("appendResultColumns: %v", err)
	}
	if !strings.Contains(got, "        column shipped_on -> sales.order_line.shipped_on\n") {
		t.Fatalf("the result block does not name the new column:\n%s", got)
	}
}

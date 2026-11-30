package main

import (
	"os"
	"path/filepath"
	"testing"
)

// calendarDayInputWorkspace copies the reference Workspace and adds one thing:
// a calendar day on the header Data the detail Pattern reads, a Contract Query
// whose input is that day, and the binding that hands the day to it. The
// calendar-day conversion at the environment entry (#6379) and the Browse
// runtime contract for `std.date` (#6387) are already in the product; this
// workspace is what joins them on real rows.
//
// The reference Workspace's own `sales.order_line.shippedOn` is the day column,
// so no attribute is declared twice: the day moves through the Query input and
// the result column is the same attribute.
func calendarDayInputWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// 1. The header Data gains the calendar day the Pattern binds to the Query
	// input. A header-detail Pattern hands a value of its source Data, so the
	// day is stated on `sales.order`.
	editSourceOnce(t, filepath.Join(root, "semantic", "sales", "order.tei"),
		"    attribute externalId type std.text\n",
		"    attribute externalId type std.text\n    attribute shippedFrom type std.date\n")

	// 2. The day is stored as a `date` column, which is the storage the
	// vocabulary gained in decision section 7.
	editSourceOnce(t, filepath.Join(root, "databases", "sales-core", "persistence", "order.tei"),
		"    primary-key sales.order.order_id\n",
		"    column sales.order.shipped_from -> shipped_from storage date optional\n\n"+
			"    primary-key sales.order.order_id\n")

	// 3. A Contract Query whose input is the day. The order key stays, so the
	// expectation is decided by the two inputs together and the read cannot
	// pass by returning every line.
	editSourceOnce(t, filepath.Join(root, "databases", "sales-core", "contracts", "order-line.tei"),
		"    query find_by_order {\n        input order_id type sales.order_id\n        result sales.order_line many\n    }\n",
		"    query find_by_order {\n        input order_id type sales.order_id\n        result sales.order_line many\n    }\n"+
			"    query find_by_ship_day {\n        input order_id type sales.order_id\n"+
			"        input shipped_from type std.date\n        result sales.order_line many\n    }\n")

	writeSource(t, filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-ship-day.sql"),
		`SELECT
    order_line_id,
    line_number,
    item_code,
    quantity,
    unit_price,
    shipped_on
FROM public.order_lines
WHERE order_id = :order_id
  AND shipped_on >= :shipped_from
ORDER BY line_number, order_line_id;
`)
	writeSource(t, filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-ship-day.tei"),
		`contract-query-sql-realization {
    database sales_core
    contract sales_core.order_line
    query find_by_ship_day
    sql postgres file "order-line-find-by-ship-day.sql"
    input order_id -> order_id
    input shipped_from -> shipped_from
    result {
        column order_line_id -> sales.order_line.order_line_id
        column line_number -> sales.order_line.line_number
        column item_code -> sales.order_line.item_code
        column quantity -> sales.order_line.quantity
        column unit_price -> sales.order_line.unit_price
        column shipped_on -> sales.order_line.shipped_on
    }
}
`)

	// 4. The Pattern and the binding that hand the day to the Query.
	writeSource(t, filepath.Join(root, "applications", "order-entry", "patterns", "order-lines-by-ship-day.tei"),
		`pattern order_entry.order_lines_by_ship_day header-detail {
    relation sales.order.lines
}
`)
	writeSource(t, filepath.Join(root, "applications", "order-entry", "realizations", "header-detail", "order-lines-by-ship-day.tei"),
		`header-detail-contract-query-binding {
    application order_entry
    pattern order_entry.order_lines_by_ship_day
    datasource sales
    database sales_core
    contract sales_core.order_line
    query find_by_ship_day
    input sales.order.order_id to order_id
    input sales.order.shipped_from to shipped_from
    covers sales.order.lines
}
`)
	// 5. The Environment binds the new Query to the real PostgreSQL executor.
	writeSource(t, filepath.Join(root, "environments", "development", "contract-query-executors", "order-line-find-by-ship-day.tei"),
		`contract-query-executor-binding {
    environment development
    instance sales_core.dev
    database sales_core
    contract sales_core.order_line
    query find_by_ship_day
    executor database.query.postgres
}
`)
	return root
}

// editSourceOnce replaces one anchor in a Workspace source and fails when the
// anchor is not there exactly once, so an edit cannot silently change a copy the
// reference does not have.
func editSourceOnce(t *testing.T, path, anchor, replacement string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if count := len(splitOn(string(content), anchor)) - 1; count != 1 {
		t.Fatalf("%s does not hold its anchor exactly once: %d", path, count)
	}
	if err := os.WriteFile(path, []byte(replaceOnce(t, string(content), anchor, replacement)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeSource writes one source file of a copied Workspace, creating the
// directory when the reference has none there.
func writeSource(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// splitOn counts occurrences of a literal without importing strings only for
// that: text is what the caller wrote, not a pattern.
func splitOn(text, separator string) []string {
	parts := make([]string, 0, 2)
	for {
		index := indexOf(text, separator)
		if index < 0 {
			return append(parts, text)
		}
		parts = append(parts, text[:index])
		text = text[index+len(separator):]
	}
}

// indexOf reports the first occurrence of a non-empty literal, or -1.
func indexOf(text, literal string) int {
	for i := 0; i+len(literal) <= len(text); i++ {
		if text[i:i+len(literal)] == literal {
			return i
		}
	}
	return -1
}

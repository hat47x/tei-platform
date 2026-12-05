package execution

import "testing"

// The table name in SQLTableRowCounter is built by string concatenation, so the
// only thing standing between a declaration and the statement is
// validTableIdentifier. These cases fix what it accepts and, more importantly,
// what it refuses.
func TestValidTableIdentifierAcceptsPlainNames(t *testing.T) {
	for _, table := range []string{
		"orders",
		"public.orders",
		"order_lines",
		"public.order_lines_2026",
		"_private.table_name",
	} {
		if err := validTableIdentifier(table); err != nil {
			t.Errorf("%q was refused: %v", table, err)
		}
	}
}

func TestValidTableIdentifierRefusesStatements(t *testing.T) {
	// Every one of these would change the meaning of the query if interpolated.
	for _, table := range []string{
		"orders; DROP TABLE users",
		"orders--comment",
		"orders /* comment */",
		`"orders"`,
		"'orders'",
		"orders WHERE 1=1",
		"public.orders.extra",
		"Orders",          // uppercase: PostgreSQL would fold it, and a quoted name is a different table
		"1orders",         // leading digit
		"orders;",         // trailing semicolon
		"public..orders",  // empty part
		".orders",         // empty schema
		"orders.",         // empty table
		"",                // nothing
		"public.orders x", // alias injection
	} {
		if err := validTableIdentifier(table); err == nil {
			t.Errorf("%q was accepted; it would change the statement", table)
		}
	}
}

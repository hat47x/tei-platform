package driver

import (
	"testing"
)

// TestAResultColumnNameMustBeAPlainIdentifier fixes the refusal the aliasing
// rule needs: a result column's name is written into the statement as the
// column alias, so a name that is not a plain identifier (or that starts with a
// digit) is refused rather than written. The refusal is what keeps a
// declaration from putting arbitrary text where an alias belongs, and it is
// also why no quoting helper had to be introduced for the two dialects.
func TestAResultColumnNameMustBeAPlainIdentifier(t *testing.T) {
	accepted := []string{"order_id", "name", "a", "_x", "id2", "CUSTOMER_NAME"}
	for _, name := range accepted {
		if got, err := resultColumnName(name); err != nil || got != name {
			t.Fatalf("a plain identifier %q was not accepted: got=%q err=%v", name, got, err)
		}
	}

	refused := []string{
		"",
		"order id",      // a space
		"order-id",      // a hyphen
		"order\"id",     // a quote
		"order.id",      // a dot
		"order`id",      // a backquote
		"2order",        // starts with a digit
		"id;drop table", // statement text
	}
	for _, name := range refused {
		if _, err := resultColumnName(name); err == nil {
			t.Fatalf("an unsafe result column name %q was accepted", name)
		}
	}
}

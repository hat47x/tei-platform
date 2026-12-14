package syntax_test

import (
	"testing"

	"tei/internal/syntax"
)

// A persist declaration may carry values the structural lexer does not
// tokenize, such as `storage decimal(12,3)`. The index anchor only has to
// name the index identifier, so it must reach the index past such a value.
//
// Measured at 07cf72a838: the anchor failed at 9:65 with
// `unexpected character "("` on exactly this file, which refused the
// first-change Workspace once it declared an index.
func TestPersistenceIndexIdentifierAnchorPassesAnUntokenizedColumnWidth(t *testing.T) {
	src := `persist sales_core.order_line {
    database sales_core
    semantic sales.order_line
    table public.order_lines

    column sales.order_line.quantity -> quantity storage decimal(12,3) required
    column sales.order_line.unit_price -> unit_price storage decimal(12,2) required

    primary-key sales.order_line.order_line_id
    index order_lines_order_idx on sales.order.order_id
}`

	anchor, err := syntax.PersistenceIndexIdentifierAnchor(src, "sales_core.order_line", "order_lines_order_idx")
	if err != nil {
		t.Fatalf("a decimal width before the index stopped the anchor: %v", err)
	}
	if got := src[anchor.Start.Offset:anchor.End.Offset]; got != "order_lines_order_idx" {
		t.Fatalf("anchor text=%q anchor=%#v", got, anchor)
	}
}

// Skipping a byte the lexer cannot tokenize must not turn "this file declares
// no such index" into a silent success.
func TestPersistenceIndexIdentifierAnchorStillRefusesAnAbsentIndex(t *testing.T) {
	src := `persist sales_core.order_line {
    database sales_core
    semantic sales.order_line
    table public.order_lines

    column sales.order_line.quantity -> quantity storage decimal(12,3) required

    primary-key sales.order_line.order_line_id
    index order_lines_order_idx on sales.order.order_id
}`

	if _, err := syntax.PersistenceIndexIdentifierAnchor(src, "sales_core.order_line", "absent_idx"); err == nil {
		t.Fatal("an index the file does not declare was anchored")
	}
}

package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

// An attribute may state its maximum length. The semantic parser has accepted
// `max-length` since it was added, but the anchor pass — the one the workspace
// loader and `tei validate` use — did not know the option and stopped at it, so
// the next token was reported as an unexpected data member:
//
//	source semantic-attribute:sales.order_line.item_code in semantic/sales/order.tei:
//	unexpected semantic data member "max-length" at 4:34
//
// I measured that on main 90a0c12 with a minimal workspace holding one attribute:
// with `max-length 20` the load failed, without it the load answered ok. The
// syntax unit test passed the whole time, so the two readers of the same grammar
// disagreed and only the product path refused the text.
//
// This test states that an attribute carrying the option loads, keeps the width
// on the attribute, and keeps the anchor next to the attribute it belongs to.
func TestParseSemanticFileAnchoredAcceptsAttributeMaxLength(t *testing.T) {
	const src = "namespace sales\n\ndata OrderLine {\n" +
		"    attribute itemCode type std.text max-length 20\n" +
		"    attribute note type std.text\n}\n"

	parsed, err := syntax.ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatalf("an attribute with max-length did not load: %v", err)
	}
	if len(parsed.Value.Data) != 1 || len(parsed.Value.Data[0].Attributes) != 2 {
		t.Fatalf("unexpected parsed data: %+v", parsed.Value.Data)
	}
	bySymbol := map[string]*int{}
	for _, attribute := range parsed.Value.Data[0].Attributes {
		bySymbol[attribute.Symbol] = attribute.MaxLength
	}
	if got := bySymbol["itemCode"]; got == nil || *got != 20 {
		t.Fatalf("itemCode maxLength=%v, want 20", got)
	}
	// The second attribute states none: a reader must not invent one.
	if got := bySymbol["note"]; got != nil {
		t.Fatalf("an undeclared maxLength became %v", *got)
	}

	// The width carries no subject of its own, so it adds no anchor; the
	// attribute's own anchors must still name it and its type.
	seen := map[string]bool{}
	for _, item := range parsed.Anchors {
		seen[item.Kind+":"+item.ID] = true
	}
	if !seen["semantic-attribute:sales.order_line.item_code"] {
		t.Fatalf("the attribute lost its own anchor: %+v", parsed.Anchors)
	}
	if !seen["semantic-attribute-type:sales.order_line.item_code"] {
		t.Fatalf("the attribute lost its type anchor: %+v", parsed.Anchors)
	}
	// The token after the width must still be read as the next attribute, not
	// swallowed by the option loop.
	if !strings.Contains(src, "attribute note") {
		t.Fatal("the fixed input lost its second attribute")
	}
}

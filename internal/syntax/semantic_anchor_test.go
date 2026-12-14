package syntax_test

import (
	"testing"

	"tei/internal/syntax"
)

func TestParseSemanticFileAnchoredReturnsMemberTokenRanges(t *testing.T) {
	src := `namespace sales

type OrderId from std.identifier
type OrderStatus from std.code

data Order {
    attribute orderId type sales.order_id
    attribute customerId type customer.customer_id
    relation customer to customer.customer one
}

capability sales.order.submit {
    input order sales.order
    output sales.order
}
`
	got, err := syntax.ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Value.ID) != "sales" {
		t.Fatalf("namespace=%s", got.Value.ID)
	}

	want := map[string]string{
		"semantic:sales":                                  "sales",
		"semantic-type:sales.order_id":                    "OrderId",
		"semantic-type:sales.order_status":                "OrderStatus",
		"semantic-data:sales.order":                       "Order",
		"semantic-attribute:sales.order.order_id":         "orderId",
		"semantic-attribute:sales.order.customer_id":      "customerId",
		"semantic-attribute-type:sales.order.order_id":    "sales.order_id",
		"semantic-attribute-type:sales.order.customer_id": "customer.customer_id",
		"semantic-relation:sales.order.customer":          "customer",
		"semantic-capability:sales.order.submit":          "sales.order.submit",
		// The capability's input type and output type are references to
		// subjects declared elsewhere, so they are anchored as usages. The
		// canonical writer cannot tell a type ID from a Data ID by its text,
		// so the anchor records the raw identity and the Source Index
		// resolves the kind from the World.
		"semantic-capability-type:sales.order": "sales.order",
		// A relation names the Data it points at, and an alias names the type
		// it derives from. Both are references to subjects declared
		// elsewhere, anchored under a kind that names the token's role.
		"semantic-relation-target:customer.customer": "customer.customer",
		"semantic-type-underlying:std.identifier":    "std.identifier",
		"semantic-type-underlying:std.code":          "std.code",
	}
	seen := map[string]bool{}
	for _, item := range got.Anchors {
		key := item.Kind + ":" + item.ID
		text, ok := want[key]
		if !ok {
			t.Fatalf("unexpected anchor subject %s", key)
		}
		if item.Anchor.Start.Offset >= item.Anchor.End.Offset {
			t.Fatalf("anchor %s is not a range: %+v", key, item.Anchor)
		}
		if gotText := src[item.Anchor.Start.Offset:item.Anchor.End.Offset]; gotText != text {
			t.Fatalf("anchor %s text=%q want=%q range=%+v", key, gotText, text, item.Anchor)
		}
		seen[key] = true
	}
	for key := range want {
		if !seen[key] {
			t.Fatalf("missing anchor %s", key)
		}
	}
}

// A relation key clause must not become a Subject of its own: the key is a
// modifier of the relation, not a declaration. The attributes it names ARE
// anchored, as usages (see semantic_anchor_relation_key_test.go), so this test
// only fixes that no "semantic-relation-key" Subject appears.
func TestSemanticAnchorsDoNotMakeARelationKeyItsOwnSubject(t *testing.T) {
	src := `namespace sales

data Order {
    attribute orderId type sales.order_id
    attribute customerId type customer.customer_id
    relation customer to customer.customer one
        key sales.order.customer_id -> customer.customer.customer_id
    relation lines to sales.order_line many
}
`
	got, err := syntax.ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"semantic-data:sales.order":               "Order",
		"semantic-attribute:sales.order.order_id": "orderId",
		"semantic-relation:sales.order.customer":  "customer",
		"semantic-relation:sales.order.lines":     "lines",
	}
	seen := map[string]bool{}
	for _, item := range got.Anchors {
		key := item.Kind + ":" + item.ID
		if item.Kind == "semantic-relation-key" {
			t.Fatalf("relation key clause must not become its own Subject Anchor: %+v", item)
		}
		if text, ok := want[key]; ok {
			if gotText := src[item.Anchor.Start.Offset:item.Anchor.End.Offset]; gotText != text {
				t.Fatalf("anchor %s text=%q want=%q", key, gotText, text)
			}
			seen[key] = true
		}
	}
	for key := range want {
		if !seen[key] {
			t.Fatalf("missing anchor %s", key)
		}
	}
}

// Several key clauses under one relation must not hide the relation's own
// anchor. Each clause's attributes are anchored separately as usages.
func TestSemanticAnchorsKeepTheRelationAnchorAfterMultipleKeyClauses(t *testing.T) {
	src := `namespace sales

data OrderLine {
    attribute orderLineId type sales.order_line_id
    relation order to sales.order many
        key sales.order_line.order_id -> sales.order.order_id
        key sales.order_line.revision -> sales.order.revision
}
`
	got, err := syntax.ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range got.Anchors {
		if item.Kind == "semantic-relation" && item.ID == "sales.order_line.order" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected semantic-relation:sales.order_line.order anchor after multiple key clauses, got %+v", got.Anchors)
	}
}

func TestSemanticAnchorsFollowCanonicalSymbolNormalization(t *testing.T) {
	src := `namespace sales

data OrderLine {
    attribute ProductCode type std.code
    relation ParentOrder to sales.order one
}
`
	got, err := syntax.ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"semantic-data:sales.order_line":                   "OrderLine",
		"semantic-attribute:sales.order_line.product_code": "ProductCode",
		"semantic-relation:sales.order_line.parent_order":  "ParentOrder",
	}
	for _, item := range got.Anchors {
		key := item.Kind + ":" + item.ID
		if text, ok := want[key]; ok {
			if gotText := src[item.Anchor.Start.Offset:item.Anchor.End.Offset]; gotText != text {
				t.Fatalf("anchor %s text=%q want=%q", key, gotText, text)
			}
			delete(want, key)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing normalized anchors=%v", want)
	}
}

func TestParseSemanticFileAnchoredSkipsRelationOnDelete(t *testing.T) {
	src := `namespace sales

data Order {
    attribute orderId type std.identifier
    relation lines to sales.order_line many on-delete cascade
        key sales.order.order_id -> sales.order_line.order_id
}
`
	got, err := syntax.ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, anchor := range got.Anchors {
		if anchor.Kind == "semantic-relation" && anchor.ID == "sales.order.lines" {
			found = true
		}
	}
	if !found {
		t.Fatalf("relation anchor missing: %+v", got.Anchors)
	}
}

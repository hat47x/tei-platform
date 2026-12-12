package saveunit_test

import (
	"tei/internal/semantic"
)

// lostReceiptWorld is the smallest semantic world a store needs: one Data with
// a key and a status, so a save unit can create a row and carry an operation
// identity. The receipt-loss test only needs the row to exist afterwards.
type lostReceiptWorld struct{}

func (lostReceiptWorld) Semantics() []semantic.Namespace {
	return []semantic.Namespace{{
		ID: "lost",
		Data: []semantic.Data{{
			ID: "lost.order",
			Attributes: []semantic.Attribute{
				{ID: "lost.order.order_id", TypeRef: "std.identifier"},
				{ID: "lost.order.status", TypeRef: "std.text"},
			},
		}},
	}}
}

func statusPointer(value string) *string { return &value }

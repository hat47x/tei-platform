package sharedacceptance

import (
	"testing"

	"tei/internal/threeelement"
)

// The type in the positive case is an explicitly supplied existing TEI type,
// not an inferred correspondence for the three-element number vocabulary.
func TestResolutionMappingRefusesUnexpressibleAddedDataDeclarations(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	for _, tc := range []struct {
		name, reason string
		mutate       func(*threeelement.DataElement)
	}{
		{"explicit-integer", "", nil},
		{"number", InexpressibleReasonNumberTypeUnresolved, func(d *threeelement.DataElement) { d.Attributes[0].Type = "number" }},
		{"std-number", InexpressibleReasonNumberTypeUnresolved, func(d *threeelement.DataElement) { d.Attributes[0].Type = "std.number" }},
		{"number-whitespace", InexpressibleReasonNumberTypeUnresolved, func(d *threeelement.DataElement) { d.Attributes[0].Type = "number\t" }},
		{"std-number-whitespace", InexpressibleReasonNumberTypeUnresolved, func(d *threeelement.DataElement) { d.Attributes[0].Type = " std.number " }},
		{"empty-type-whitespace", InexpressibleReasonAttributeNotCanonical, func(d *threeelement.DataElement) { d.Attributes[0].Type = " \t" }},
		{"explicit-integer-whitespace", "", func(d *threeelement.DataElement) { d.Attributes[0].Type = " std.integer " }},
		{"key", InexpressibleReasonAttributeDiff, func(d *threeelement.DataElement) { d.Attributes[0].Key = true }},
		{"column", InexpressibleReasonAttributeDiff, func(d *threeelement.DataElement) { d.Attributes[0].Column = "legacy_quantity" }},
		{"nullable", InexpressibleReasonAttributeDiff, func(d *threeelement.DataElement) { d.Attributes[0].Nullable = true }},
		{"authority", InexpressibleReasonAuthorityNoOperation, func(d *threeelement.DataElement) { d.AuthorityLimits = []string{"read-only"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			added := mappingData("sales.order_line", "OrderLine",
				mappingAttribute("sales.order_line.quantity", "Quantity", "std.integer"))
			if tc.mutate != nil {
				tc.mutate(&added)
			}
			// The existing order's rename is expressible. A failure to
			// represent the new Data must suppress that operation as well.
			ours := mappingModel(mappingData("sales.order", "order"), added)
			candidate, refused, _, err := mappingRun(t, base, ours, base, mappingDeclaration(base))
			if err != nil {
				t.Fatalf("map: %v", err)
			}
			if tc.reason != "" {
				if candidate.ID != "" || len(candidate.Delta) != 0 || len(candidate.Evidence) != 0 ||
					len(refused) != 1 || refused[0].ID != added.ID || refused[0].Reason != tc.reason {
					t.Fatalf("expected whole candidate refusal for %s: %+v, %+v", tc.name, candidate, refused)
				}
				return
			}
			if len(refused) != 0 || len(candidate.Delta) != 2 {
				t.Fatalf("expected the explicit integer and rename: %+v, %+v", candidate, refused)
			}
			for _, op := range candidate.Delta {
				if op.Op == opAddData && op.Data != nil && len(op.Data.Attributes) == 1 &&
					op.Data.Attributes[0].Type == "std.integer" {
					return
				}
			}
			t.Fatalf("explicit type not retained: %+v", candidate.Delta)
		})
	}
}

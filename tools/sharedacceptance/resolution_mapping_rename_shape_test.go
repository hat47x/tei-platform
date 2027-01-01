package sharedacceptance

import (
	"testing"

	"tei/internal/threeelement"
)

// A rename may be translated to set-symbol only if it is the entire change.
// These independent inputs deliberately use the same counts of key members.
func TestMapChangedDataRefusesRenameWithOtherDeclarations(t *testing.T) {
	fixture := func() threeelement.DataElement {
		d := mappingData("sales.order_line", "OrderLine",
			mappingAttribute("sales.order_line.a", "A", "std.identifier"),
			mappingAttribute("sales.order_line.b", "B", "std.identifier"))
		d.CompositeKey = []string{"sales.order_line.a"}
		d.UniqueConstraints = []threeelement.UniqueConstraint{{Attributes: []string{"sales.order_line.a"}}}
		d.ForeignKeys = []threeelement.ForeignKeyConstraint{{
			Attributes: []string{"sales.order_line.a"}, TargetDataID: "sales.order", TargetAttributes: []string{"sales.order.id"},
		}}
		return d
	}
	for _, tc := range []struct {
		name   string
		mutate func(*threeelement.DataElement)
	}{
		{"rename-only", nil},
		{"description", func(d *threeelement.DataElement) { d.Description = "new description" }},
		{"authority", func(d *threeelement.DataElement) { d.AuthorityLimits = []string{"read-only"} }},
		{"composite-key-member", func(d *threeelement.DataElement) { d.CompositeKey[0] = "sales.order_line.b" }},
		{"unique-member", func(d *threeelement.DataElement) { d.UniqueConstraints[0].Attributes[0] = "sales.order_line.b" }},
		{"foreign-source-member", func(d *threeelement.DataElement) { d.ForeignKeys[0].Attributes[0] = "sales.order_line.b" }},
		{"foreign-target-data", func(d *threeelement.DataElement) { d.ForeignKeys[0].TargetDataID = "sales.customer" }},
		{"foreign-target-member", func(d *threeelement.DataElement) { d.ForeignKeys[0].TargetAttributes[0] = "sales.order.number" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := fixture(), fixture()
			after.Name = "Order_Line"
			if tc.mutate != nil {
				tc.mutate(&after)
			}
			base, resolved := mappingModel(before), mappingModel(after)
			op, reason := mapChangedData(mappingDeclaration(base), base, resolved, threeelement.DiffEntry{
				Category: threeelement.DiffCategoryData, ID: before.ID,
			})
			if tc.mutate == nil {
				if reason != "" || op.Op != opSetSymbol || op.ID != before.ID || op.Symbol != after.Name {
					t.Fatalf("pure rename was not preserved: %+v, %q", op, reason)
				}
			} else if reason != InexpressibleReasonAttributeDiff || op.Op != "" {
				t.Fatalf("a non-rename change was lost: %+v, %q", op, reason)
			}
		})
	}
}

// An otherwise expressible change must not escape as a partial candidate when
// a second change edits a declaration it cannot carry, with or without a rename.
func TestResolutionMappingRefusesPartialRenameCandidate(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"),
		mappingData("sales.order_line", "OrderLine"),
		mappingData("sales.order_detail", "OrderDetail"))
	for _, tc := range []struct {
		name   string
		mutate func(*threeelement.DataElement)
	}{
		{"rename-only", nil},
		{"description", func(d *threeelement.DataElement) { d.Description = "new description" }},
		{"authority", func(d *threeelement.DataElement) { d.AuthorityLimits = []string{"read-only"} }},
		{"authority-only", func(d *threeelement.DataElement) {
			d.Name = "OrderLine"
			d.AuthorityLimits = []string{"read-only"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := mappingData("sales.order_line", "Order_Line")
			if tc.mutate != nil {
				tc.mutate(&line)
			}
			ours := mappingModel(mappingData("sales.order", "Order"), line,
				mappingData("sales.order_detail", "Order_Detail"))
			candidate, inexpressible, _, err := mappingRun(t, base, ours, base, mappingDeclaration(base))
			if err != nil {
				t.Fatalf("map: %v", err)
			}
			if tc.mutate != nil {
				if candidate.ID != "" || len(candidate.Delta) != 0 || len(candidate.Evidence) != 0 ||
					len(inexpressible) != 1 || inexpressible[0].ID != line.ID ||
					inexpressible[0].Reason != InexpressibleReasonAttributeDiff {
					t.Fatalf("partial candidate escaped: %+v, %+v", candidate, inexpressible)
				}
			} else if len(inexpressible) != 0 || len(candidate.Delta) != 2 {
				t.Fatalf("two expressible renames were not mapped: %+v, %+v", candidate, inexpressible)
			}
		})
	}
}

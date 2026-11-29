package threeelement

import (
	"strings"
	"testing"
)

// equalData used to compare only the COUNTS of attributes and relations, while
// its comment claimed content changes reached the summary. summarize() only
// runs when equalData returns false, so an attribute edit produced an empty
// diff (#6173). These cases pin the three edit classes that were invisible.
func TestDiffReportsAttributeAndRelationContentChanges(t *testing.T) {
	base := func() ThreeElementModel {
		m := NewThreeElementModel("sales_model", "sales")
		m.DataElements = []DataElement{
			{
				ID:   "sales.order",
				Name: "order",
				Attributes: []DataAttribute{
					{ID: "sales.order.id", Name: "id", Type: "identifier", Key: true},
				},
				Relations: []DataRelation{
					{ID: "sales.order_customer", TargetID: "sales.customer", Kind: "one-to-many"},
				},
			},
			{ID: "sales.customer", Name: "customer"},
		}
		return m
	}

	for _, tc := range []struct {
		name   string
		change func(*ThreeElementModel)
		want   string
	}{
		{
			name: "attribute nullability",
			change: func(m *ThreeElementModel) {
				m.DataElements[0].Attributes[0].Nullable = true
			},
			want: "sales.order",
		},
		{
			name: "attribute name",
			change: func(m *ThreeElementModel) {
				m.DataElements[0].Attributes[0].Name = "order_id"
			},
			want: "sales.order",
		},
		{
			name: "relation kind",
			change: func(m *ThreeElementModel) {
				m.DataElements[0].Relations[0].Kind = "many-to-one"
			},
			want: "sales.order",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := base()
			after := base()
			tc.change(&after)

			diff := DiffModels(before, after)
			if len(diff.Changed) != 1 {
				t.Fatalf("%s produced %d changed entries, want 1: %+v", tc.name, len(diff.Changed), diff.Changed)
			}
			entry := diff.Changed[0]
			if entry.Category != "data" || entry.ID != tc.want {
				t.Fatalf("%s reported the wrong subject: %+v", tc.name, entry)
			}
			// The entry names the data element, which is the unit the diff
			// reports; the changed part (attributes= or relations=) tells the
			// reader where inside it to look.
			if !strings.Contains(entry.Before, "sales.order") || !strings.Contains(entry.After, "sales.order") {
				t.Errorf("%s entry does not carry both sides: before=%q after=%q", tc.name, entry.Before, entry.After)
			}
			if entry.Before == entry.After {
				t.Errorf("%s reported the same text on both sides: %q", tc.name, entry.Before)
			}
			// The summary must say which part changed, because a whole-element
			// encoding is truncated at 120 bytes and would hide the relation.
			if !strings.Contains(entry.Before, "=") {
				t.Errorf("%s summary does not name the changed part: %q", tc.name, entry.Before)
			}
		})
	}
}

// The change must not make an identical model differ: encoding both sides must
// still say equal.
func TestDiffStillReportsNothingForIdenticalContent(t *testing.T) {
	m := NewThreeElementModel("sales_model", "sales")
	m.DataElements = []DataElement{{
		ID: "sales.order", Name: "order",
		Attributes: []DataAttribute{{ID: "sales.order.id", Name: "id", Type: "identifier"}},
		Relations:  []DataRelation{{ID: "sales.order_customer", TargetID: "sales.customer", Kind: "one-to-many"}},
	}}
	diff := DiffModels(m, m)
	if len(diff.Added) != 0 || len(diff.Removed) != 0 || len(diff.Changed) != 0 {
		t.Fatalf("self-comparison reported changes: %+v", diff)
	}
}

package threeelementpersist

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/threeelement"
)

func probeModel() threeelement.ThreeElementModel {
	model := threeelement.NewThreeElementModel("probe", "Probe")
	model.DataElements = []threeelement.DataElement{{
		ID: "sales.order", Name: "Order",
		CompositeKey: []string{"order_id"},
		Attributes: []threeelement.DataAttribute{
			{ID: "sales.order.order_id", Name: "Order ID", Type: "text", Key: true},
			{ID: "sales.order.status", Name: "Status", Type: "text"},
			{ID: "sales.order.order_date", Name: "Order date", Type: "date"},
		},
	}, {
		// The mapping does not name this element, so it must stay unmapped.
		ID: "sales.audit", Name: "Audit",
		Attributes: []threeelement.DataAttribute{{ID: "sales.audit.note", Name: "Note", Type: "text"}},
	}}
	return model
}

// TEI's own persistence declaration says where the rows live and which column holds each
// attribute. The bridge copies that declaration into the three-element model instead of
// making a developer write it twice.
func TestApplyCopiesTheDeclaredTableAndColumns(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		Database:     core.CanonicalID("sales_core"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id"},
			{Attribute: core.CanonicalID("sales.order.status"), Column: "status"},
			{Attribute: core.CanonicalID("sales.order.order_date"), Column: "order_date"},
		},
	}

	model, unmatched := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping})
	if len(unmatched) != 0 {
		t.Fatalf("unmatched = %+v, want none", unmatched)
	}

	var order *threeelement.DataElement
	for i := range model.DataElements {
		if model.DataElements[i].ID == "sales.order" {
			order = &model.DataElements[i]
		}
	}
	if order == nil {
		t.Fatalf("the element is missing")
	}
	if order.Table != "public.xtea_orders" {
		t.Fatalf("table = %q", order.Table)
	}
	columns := map[string]string{}
	for _, attribute := range order.Attributes {
		columns[attribute.ID] = attribute.Column
	}
	if columns["sales.order.order_id"] != "order_id" {
		t.Fatalf("order_id column = %q", columns["sales.order.order_id"])
	}
	if columns["sales.order.status"] != "status" {
		t.Fatalf("status column = %q", columns["sales.order.status"])
	}
	if columns["sales.order.order_date"] != "order_date" {
		t.Fatalf("order_date column = %q", columns["sales.order.order_date"])
	}

	// The element the mapping does not name must stay unmapped: deriving a table from its
	// identity is the fault this package exists to avoid.
	for _, element := range model.DataElements {
		if element.ID == "sales.audit" && element.Table != "" {
			t.Fatalf("an unmapped element was given table %q", element.Table)
		}
	}
	// And the derivation says so.
	if persisting := threeelement.DerivePersistenceMapping(model); len(persisting.UnmappedData) != 1 ||
		persisting.UnmappedData[0] != "sales.audit" {
		t.Fatalf("unmappedData = %v, want [sales.audit]", persisting.UnmappedData)
	}
}

// A mapping naming a semantic Data the model does not declare is a disagreement between
// TEI's declaration and this model, so it is reported rather than dropped.
func TestApplyReportsAMappingTheModelDoesNotDeclare(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.ghost"),
		SemanticData: core.CanonicalID("sales.ghost"),
		Table:        "public.ghost_table",
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.ghost.id"), Column: "id"},
		},
	}

	_, unmatched := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping})
	if len(unmatched) != 1 {
		t.Fatalf("unmatched = %+v, want one", unmatched)
	}
	if unmatched[0].DataID != "sales.ghost" {
		t.Fatalf("dataId = %q", unmatched[0].DataID)
	}
	if unmatched[0].Table != "public.ghost_table" {
		t.Fatalf("table = %q", unmatched[0].Table)
	}
	if unmatched[0].Reason == "" {
		t.Fatalf("the disagreement states no reason")
	}
	if line := DescribeUnmatched(unmatched[0]); line == "" {
		t.Fatalf("DescribeUnmatched returned an empty line")
	}
}

// An attribute the mapping does not give a column keeps an empty column, which the reader
// then takes as the attribute's identity and states as such. Silently copying the identity
// here would hide that the model did not state the column.
func TestApplyLeavesAnUndeclaredColumnEmpty(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id"},
			// status and order_date are not named.
		},
	}

	model, _ := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping})
	for _, element := range model.DataElements {
		if element.ID != "sales.order" {
			continue
		}
		for _, attribute := range element.Attributes {
			if attribute.ID == "sales.order.order_id" {
				continue
			}
			if attribute.Column != "" {
				t.Fatalf("attribute %q was given column %q although the mapping does not name it",
					attribute.ID, attribute.Column)
			}
		}
	}
	// The derivation then says the identity is the column, so a consumer knows.
	persisting := threeelement.DerivePersistenceMapping(model)
	for _, column := range persisting.Tables[0].Columns {
		if column.Attribute == "sales.order.status" && column.Source != threeelement.ColumnSourceIdentity {
			t.Fatalf("status source = %q, want the identity fallback", column.Source)
		}
	}
}

// The caller's model is not mutated: a caller may apply several mappings in turn.
func TestApplyDoesNotMutateTheCallersModel(t *testing.T) {
	original := probeModel()
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id"},
		},
	}
	_, _ = ApplyPersistenceDeclarations(original, []persistence.Mapping{mapping})

	for _, element := range original.DataElements {
		if element.Table != "" {
			t.Fatalf("the caller's model was mutated: %q has table %q", element.ID, element.Table)
		}
		for _, attribute := range element.Attributes {
			if attribute.Column != "" {
				t.Fatalf("the caller's model was mutated: %q has column %q",
					attribute.ID, attribute.Column)
			}
		}
	}
}

// An empty mapping list leaves the model as it was: nothing declared, so nothing applied.
func TestApplyWithNoMappingsChangesNothing(t *testing.T) {
	model, unmatched := ApplyPersistenceDeclarations(probeModel(), nil)
	if len(unmatched) != 0 {
		t.Fatalf("unmatched = %+v", unmatched)
	}
	if persisting := threeelement.DerivePersistenceMapping(model); persisting.Mapped {
		t.Fatalf("a model with no declared mapping is reported as mapped")
	}
}

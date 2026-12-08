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
		CompositeKey: []string{"sales.order.order_id"},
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

	applied := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping})
	if len(applied.Unmatched) != 0 {
		t.Fatalf("unmatched = %+v, want none", applied.Unmatched)
	}
	model := applied.Model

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

	applied := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping})
	if len(applied.Unmatched) != 1 {
		t.Fatalf("unmatched = %+v, want one", applied.Unmatched)
	}
	unmatched := applied.Unmatched[0]
	if unmatched.DataID != "sales.ghost" {
		t.Fatalf("dataId = %q", unmatched.DataID)
	}
	if unmatched.Table != "public.ghost_table" {
		t.Fatalf("table = %q", unmatched.Table)
	}
	if unmatched.Reason == "" {
		t.Fatalf("the disagreement states no reason")
	}
	if line := DescribeUnmatched(unmatched); line == "" {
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

	model := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping}).Model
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
	_ = ApplyPersistenceDeclarations(original, []persistence.Mapping{mapping})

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
	applied := ApplyPersistenceDeclarations(probeModel(), nil)
	if len(applied.Unmatched) != 0 {
		t.Fatalf("unmatched = %+v", applied.Unmatched)
	}
	model := applied.Model
	if persisting := threeelement.DerivePersistenceMapping(model); persisting.Mapped {
		t.Fatalf("a model with no declared mapping is reported as mapped")
	}
}

// TEI's declaration also names the primary key. Carrying it makes the model's key
// obligations come from that declaration instead of from a developer restating them.
func TestApplyCarriesTheDeclaredPrimaryKey(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		PrimaryKey:   []core.CanonicalID{core.CanonicalID("sales.order.order_id")},
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id",
				Nullability: persistence.Required},
		},
	}

	// A model that states no key of its own.
	model := probeModel()
	model.DataElements[0].CompositeKey = nil
	for i := range model.DataElements[0].Attributes {
		model.DataElements[0].Attributes[i].Key = false
	}

	applied := ApplyPersistenceDeclarations(model, []persistence.Mapping{mapping})
	if len(applied.KeyDisagreements) != 0 {
		t.Fatalf("key disagreements = %+v, want none", applied.KeyDisagreements)
	}
	if got := applied.Model.DataElements[0].CompositeKey; len(got) != 1 ||
		got[0] != "sales.order.order_id" {
		t.Fatalf("compositeKey = %v, want [sales.order.order_id]", got)
	}
	// The attribute is marked as a key too, so the row check's key obligations exist.
	marked := false
	for _, attribute := range applied.Model.DataElements[0].Attributes {
		if attribute.ID == "sales.order.order_id" && attribute.Key {
			marked = true
		}
	}
	if !marked {
		t.Fatalf("the declared key attribute is not marked as a key")
	}
	// And the row check now states key obligations for this element.
	obligations := threeelement.DiscoverObligations(applied.Model)
	seen := false
	for _, obligation := range obligations.Obligations {
		if obligation.Kind == threeelement.ObligationKeyPresent &&
			obligation.SubjectID == "sales.order" {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("no key obligation was derived from the declaration")
	}
}

// A key the model already states is NOT overwritten: two statements of the key that
// disagree are reported and neither is preferred.
func TestApplyReportsAKeyDisagreementInsteadOfChoosing(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		PrimaryKey:   []core.CanonicalID{core.CanonicalID("sales.order.status")},
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.status"), Column: "status"},
		},
	}

	// probeModel already states sales.order.order_id as its key.
	applied := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping})
	if len(applied.KeyDisagreements) != 1 {
		t.Fatalf("key disagreements = %+v, want one", applied.KeyDisagreements)
	}
	disagreement := applied.KeyDisagreements[0]
	if disagreement.DataID != "sales.order" {
		t.Fatalf("dataId = %q", disagreement.DataID)
	}
	// The model's key is kept, not replaced by the declaration's.
	if got := applied.Model.DataElements[0].CompositeKey; len(got) != 1 ||
		got[0] != "sales.order.order_id" {
		t.Fatalf("compositeKey = %v, want the model's own key unchanged", got)
	}
	if disagreement.ModelSays[0] != "sales.order.order_id" {
		t.Fatalf("modelSays = %v", disagreement.ModelSays)
	}
	if disagreement.TEISays[0] != "sales.order.status" {
		t.Fatalf("teiSays = %v", disagreement.TEISays)
	}
	if line := DescribeKeyDisagreement(disagreement); line == "" {
		t.Fatalf("DescribeKeyDisagreement returned an empty line")
	}
}

// The nullability the declaration states is the model's: a column that is not `required`
// becomes nullable, so the row check does not report a null there.
func TestApplyCarriesTheDeclaredNullability(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id",
				Nullability: persistence.Required},
			{Attribute: core.CanonicalID("sales.order.status"), Column: "status",
				Nullability: persistence.Optional},
		},
	}

	applied := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping})
	for _, element := range applied.Model.DataElements {
		if element.ID != "sales.order" {
			continue
		}
		for _, attribute := range element.Attributes {
			switch attribute.ID {
			case "sales.order.order_id":
				if attribute.Nullable {
					t.Fatalf("a required column became nullable")
				}
			case "sales.order.status":
				if !attribute.Nullable {
					t.Fatalf("an optional column stayed non-nullable")
				}
			}
		}
	}
}

// TEI's declaration can state uniqueness on a column that is not the primary key. Carrying
// it makes the model's uniqueness obligations come from the declaration instead of from the
// key alone.
func TestApplyCarriesTheDeclaredUniqueConstraints(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		PrimaryKey:   []core.CanonicalID{core.CanonicalID("sales.order.order_id")},
		UniqueConstraints: []persistence.UniqueConstraintMapping{
			{Name: "by_reference", Attributes: []core.CanonicalID{
				core.CanonicalID("sales.order.status"),
			}},
		},
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id",
				Nullability: persistence.Required},
			{Attribute: core.CanonicalID("sales.order.status"), Column: "status",
				Nullability: persistence.Required},
		},
	}

	model := probeModel()
	model.DataElements[0].CompositeKey = nil
	for i := range model.DataElements[0].Attributes {
		model.DataElements[0].Attributes[i].Key = false
	}

	applied := ApplyPersistenceDeclarations(model, []persistence.Mapping{mapping})
	constraints := applied.Model.DataElements[0].UniqueConstraints
	if len(constraints) != 1 {
		t.Fatalf("uniqueConstraints = %+v, want one", constraints)
	}
	if len(constraints[0].Attributes) != 1 || constraints[0].Attributes[0] != "sales.order.status" {
		t.Fatalf("constraint attributes = %v", constraints[0].Attributes)
	}

	// The obligation list states it, so a consumer reading only the list learns the source
	// requires uniqueness there.
	obligations := threeelement.DiscoverObligations(applied.Model)
	stated := false
	for _, obligation := range obligations.Obligations {
		if obligation.Kind == threeelement.ObligationUniqueConstraint &&
			obligation.SubjectID == "sales.order" {
			stated = true
		}
	}
	if !stated {
		t.Fatalf("the declared unique constraint yielded no obligation")
	}
}

// A declaration stating no unique constraint leaves the model's alone.
func TestApplyWithoutUniqueConstraintsAddsNone(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id"},
		},
	}
	applied := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping})
	if len(applied.Model.DataElements[0].UniqueConstraints) != 0 {
		t.Fatalf("constraints invented: %+v", applied.Model.DataElements[0].UniqueConstraints)
	}
}

// A declared reference names the MAPPING it points at, not the semantic data, so the target
// Data is resolved from the mappings given. Carrying it lets the row check tell that a
// child value has no parent.
func TestApplyCarriesADeclaredReference(t *testing.T) {
	parent := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.customer"),
		SemanticData: core.CanonicalID("sales.customer"),
		Table:        "public.xtea_customers",
		PrimaryKey:   []core.CanonicalID{core.CanonicalID("sales.customer.customer_id")},
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.customer.customer_id"), Column: "customer_id"},
		},
	}
	child := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		PrimaryKey:   []core.CanonicalID{core.CanonicalID("sales.order.order_id")},
		ForeignKeys: []persistence.ForeignKeyMapping{
			{
				Name:                 "order_customer",
				Attributes:           []core.CanonicalID{core.CanonicalID("sales.order.status")},
				ReferencedMapping:    core.CanonicalID("sales_core.customer"),
				ReferencedAttributes: []core.CanonicalID{core.CanonicalID("sales.customer.customer_id")},
			},
		},
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id"},
			{Attribute: core.CanonicalID("sales.order.status"), Column: "status"},
		},
	}

	model := probeModel()
	// The target element must exist for the reference to resolve.
	model.DataElements = append(model.DataElements, threeelement.DataElement{
		ID: "sales.customer", Name: "Customer",
		Attributes: []threeelement.DataAttribute{
			{ID: "sales.customer.customer_id", Name: "Customer ID", Type: "text"},
		},
	})

	applied := ApplyPersistenceDeclarations(model, []persistence.Mapping{parent, child})
	if len(applied.UnresolvedRefs) != 0 {
		t.Fatalf("unresolved references = %+v, want none", applied.UnresolvedRefs)
	}

	var order *threeelement.DataElement
	for i := range applied.Model.DataElements {
		if applied.Model.DataElements[i].ID == "sales.order" {
			order = &applied.Model.DataElements[i]
		}
	}
	if order == nil || len(order.ForeignKeys) != 1 {
		t.Fatalf("the declared reference was not carried: %+v", order)
	}
	reference := order.ForeignKeys[0]
	if reference.TargetDataID != "sales.customer" {
		t.Fatalf("target = %q, want sales.customer", reference.TargetDataID)
	}
	if len(reference.TargetAttributes) != 1 ||
		reference.TargetAttributes[0] != "sales.customer.customer_id" {
		t.Fatalf("target attributes = %v", reference.TargetAttributes)
	}

	// The obligation list states the reference.
	obligations := threeelement.DiscoverObligations(applied.Model)
	stated := false
	for _, obligation := range obligations.Obligations {
		if obligation.Kind == threeelement.ObligationForeignKeyResolves &&
			obligation.SubjectID == "sales.order" {
			stated = true
		}
	}
	if !stated {
		t.Fatalf("the declared reference yielded no obligation")
	}
}

// A reference to a mapping that was not among the mappings given cannot be resolved, and
// guessing the target from a name would invent a declaration. It is reported instead.
func TestApplyReportsAReferenceWhoseTargetWasNotGiven(t *testing.T) {
	child := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		ForeignKeys: []persistence.ForeignKeyMapping{
			{
				Name:                 "order_customer",
				Attributes:           []core.CanonicalID{core.CanonicalID("sales.order.status")},
				ReferencedMapping:    core.CanonicalID("sales_core.customer"),
				ReferencedAttributes: []core.CanonicalID{core.CanonicalID("sales.customer.customer_id")},
			},
		},
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.status"), Column: "status"},
		},
	}

	applied := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{child})
	if len(applied.UnresolvedRefs) != 1 {
		t.Fatalf("unresolved references = %+v, want one", applied.UnresolvedRefs)
	}
	unresolved := applied.UnresolvedRefs[0]
	if unresolved.DataID != "sales.order" {
		t.Fatalf("dataId = %q", unresolved.DataID)
	}
	if unresolved.ReferencedMapping != "sales_core.customer" {
		t.Fatalf("referencedMapping = %q", unresolved.ReferencedMapping)
	}
	if unresolved.Reason == "" {
		t.Fatalf("the unresolved reference states no reason")
	}
	// And no reference is invented on the model.
	for _, element := range applied.Model.DataElements {
		if element.ID == "sales.order" && len(element.ForeignKeys) != 0 {
			t.Fatalf("a reference was invented: %+v", element.ForeignKeys)
		}
	}
	if line := DescribeUnresolvedReference(unresolved); line == "" {
		t.Fatalf("DescribeUnresolvedReference returned an empty line")
	}
}

// A reference naming no attribute states nothing to resolve, so it yields nothing.
func TestApplyIgnoresAReferenceWithNoAttributes(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_orders",
		ForeignKeys:  []persistence.ForeignKeyMapping{{Name: "empty"}},
	}
	applied := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping})
	if len(applied.UnresolvedRefs) != 0 || len(applied.Model.DataElements[0].ForeignKeys) != 0 {
		t.Fatalf("an empty reference produced something: %+v %+v",
			applied.UnresolvedRefs, applied.Model.DataElements[0].ForeignKeys)
	}
}

// TEI's declaration can state where a relation's rows live (a `relation-storage` block on
// the mapping whose table holds them). Carrying it lets the projection report the storage
// and name the relations nothing is declared for, instead of claiming it is not derived.
func TestApplyCarriesADeclaredRelationStorage(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order_line"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_order_lines",
		RelationStorage: []persistence.RelationStorageMapping{
			{
				Relation: core.CanonicalID("sales.order.lines"),
				Components: []persistence.RelationStorageComponentMapping{
					{SourceAttribute: core.CanonicalID("sales.order.order_id"), Column: "order_id"},
					{SourceAttribute: core.CanonicalID("sales.order.status"), Column: "status"},
				},
			},
		},
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id"},
		},
	}

	// The relation lives on the source element.
	model := probeModel()
	model.DataElements[0].Relations = []threeelement.DataRelation{
		{ID: "sales.order.lines", TargetID: "sales.order", Kind: "one-to-many"},
		// A relation the declaration says nothing about.
		{ID: "sales.order.notes", TargetID: "sales.order", Kind: "one-to-many"},
	}

	applied := ApplyPersistenceDeclarations(model, []persistence.Mapping{mapping})
	relations := applied.Model.DataElements[0].Relations
	if relations[0].StorageTable != "public.xtea_order_lines" {
		t.Fatalf("the declared relation storage was not carried: %+v", relations[0])
	}
	if len(relations[0].StorageColumns) != 2 {
		t.Fatalf("storage columns = %+v, want two", relations[0].StorageColumns)
	}
	if relations[0].StorageColumns[0].SourceAttribute != "sales.order.order_id" ||
		relations[0].StorageColumns[0].Column != "order_id" {
		t.Fatalf("first column = %+v", relations[0].StorageColumns[0])
	}
	// The stated relations are not reported as unresolved.
	for _, unresolved := range applied.UnresolvedRefs {
		if unresolved.ReferencedMapping == "sales.order.lines" {
			t.Fatalf("the attached relation storage is reported unresolved: %+v", unresolved)
		}
	}

	// The projection reports the storage and names the relation with none.
	persisting := threeelement.DerivePersistenceMapping(applied.Model)
	if len(persisting.RelationStorages) != 1 {
		t.Fatalf("relationStorages = %+v, want one", persisting.RelationStorages)
	}
	if persisting.RelationStorages[0].Table != "public.xtea_order_lines" {
		t.Fatalf("relation table = %q", persisting.RelationStorages[0].Table)
	}
	if len(persisting.UnmappedRelations) != 1 ||
		persisting.UnmappedRelations[0] != "sales.order.notes" {
		t.Fatalf("unmappedRelations = %v", persisting.UnmappedRelations)
	}
	// And the limit states that relation rows are not read, rather than that storage is not
	// derived.
	found := false
	for _, limit := range persisting.NotCovered {
		if limit == threeelement.PersistenceNotCoveredJoinSemantics {
			found = true
		}
	}
	if !found {
		t.Fatalf("the limit does not state the relation-rows gap: %v", persisting.NotCovered)
	}
	if threeelement.PersistenceNotCoveredJoinSemantics == "relation-storage-is-not-derived" {
		t.Fatalf("the limit still claims relation storage is not derived")
	}
}

// A relation storage naming a relation the model does not declare cannot be attached, so it
// is reported rather than dropped.
func TestApplyReportsARelationStorageTheModelDoesNotDeclare(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order_line"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.xtea_order_lines",
		RelationStorage: []persistence.RelationStorageMapping{
			{Relation: core.CanonicalID("sales.order.ghost"),
				Components: []persistence.RelationStorageComponentMapping{
					{SourceAttribute: core.CanonicalID("sales.order.order_id"), Column: "order_id"},
				}},
		},
	}
	applied := ApplyPersistenceDeclarations(probeModel(), []persistence.Mapping{mapping})
	found := false
	for _, unresolved := range applied.UnresolvedRefs {
		if unresolved.ReferencedMapping == "sales.order.ghost" {
			found = true
			if unresolved.Reason == "" {
				t.Fatalf("the unresolved storage states no reason")
			}
		}
	}
	if !found {
		t.Fatalf("the unattachable relation storage is not reported: %+v", applied.UnresolvedRefs)
	}
}

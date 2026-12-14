package operations

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// These tests fix the identity of a save_collection operation as an independent
// expectation (#8095 S-8095-ID1): one header, one detail relation, one binding
// produce one operation, and anything the derivation cannot pick uniquely is
// refused instead of chosen by ID order. The expected checks, gaps and the
// contract outcomes are written from the declarations here, not from the
// derivation's answers.

// withSecondFittedRelation adds a second many relation of the header whose
// target a second capability accepts, so two save_collection operations would
// share the header's operation identity.
func withSecondFittedRelation(world ir.World) ir.World {
	header := &world.Semantics[0].Data[0]
	header.Relations = append(header.Relations, semantic.Relation{
		ID:          "sales.order.notes",
		Target:      "sales.order_note",
		Cardinality: semantic.CardinalityMany,
	})
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
		ID:     "sales.order_note",
		Symbol: "OrderNote",
		Attributes: []semantic.Attribute{
			{ID: "sales.order_note.note_id", Symbol: "noteId", TypeRef: "std.identifier", Required: true},
			{ID: "sales.order_note.text", Symbol: "text", TypeRef: "std.text"},
		},
	})
	world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, semantic.Capability{
		ID: "sales.order.save_notes",
		Inputs: []semantic.Parameter{
			{Name: "header", Type: "sales.order"},
			{Name: "notes", Type: "sales.order_note"},
		},
		Outcomes: []semantic.Outcome{{Name: "saved"}},
		Effect:   &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
	})
	return world
}

// withSecondCapability adds a second capability that accepts the same detail
// Data, so the derivation would have to choose a binding by ID order.
func withSecondCapability(world ir.World) ir.World {
	world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, semantic.Capability{
		ID: "sales.order.save_all_alt",
		Inputs: []semantic.Parameter{
			{Name: "header", Type: "sales.order"},
			{Name: "lines", Type: "sales.order_line"},
		},
		Outcomes: []semantic.Outcome{{Name: "saved"}},
		Effect:   &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
	})
	return world
}

func collectionGapsOfKind(surface OperationSurface) []SurfaceGap {
	var out []SurfaceGap
	for _, gap := range surface.Gaps {
		if gap.Kind == "save_collection" {
			out = append(out, gap)
		}
	}
	return out
}

func saveCollectionOperations(surface OperationSurface) []Operation {
	var out []Operation
	for _, operation := range surface.Operations {
		if operation.Kind == "save_collection" {
			out = append(out, operation)
		}
	}
	return out
}

// TestOneHeaderOneRelationOneCapabilityDerivesOneCollectionOperation states the
// unambiguous case: exactly one operation, and its contract names the declared
// relation and target rather than an inferred one.
func TestOneHeaderOneRelationOneCapabilityDerivesOneCollectionOperation(t *testing.T) {
	surface := DeriveOperationSurface(collectionTestWorld(true), "order_entry")
	ops := saveCollectionOperations(surface)
	if len(ops) != 1 {
		t.Fatalf("save_collection operations = %d, want 1: %+v", len(ops), ops)
	}
	op := ops[0]
	if op.Binding != "sales.order.save_all" {
		t.Fatalf("binding = %q, want sales.order.save_all", op.Binding)
	}
	if len(collectionGapsOfKind(surface)) != 0 {
		t.Fatalf("an unambiguous header reported gaps: %+v", collectionGapsOfKind(surface))
	}
	contract, err := BuildOperationContract(collectionTestWorld(true), "order_entry", core.CanonicalID(op.ID))
	if err != nil {
		t.Fatalf("the one collection operation has no contract: %v", err)
	}
	if contract.DetailSet == nil {
		t.Fatalf("the contract carries no detail set: %+v", contract)
	}
	if contract.DetailSet.Relation != "sales.order.lines" || contract.DetailSet.Target != "sales.order_line" {
		t.Fatalf("detail set = %+v, want the declared relation and target", contract.DetailSet)
	}
}

// TestTwoFittedRelationsDeriveNoCollectionOperation fixes the two-relation
// ambiguity: the operations would share one identity with different inputs and
// bindings, so none is derived, the surface says why, and no contract exists to
// execute.
func TestTwoFittedRelationsDeriveNoCollectionOperation(t *testing.T) {
	world := withSecondFittedRelation(collectionTestWorld(true))
	surface := DeriveOperationSurface(world, "order_entry")
	if ops := saveCollectionOperations(surface); len(ops) != 0 {
		t.Fatalf("an ambiguous header still derived %d save_collection operation(s): %+v", len(ops), ops)
	}
	gaps := collectionGapsOfKind(surface)
	if len(gaps) != 1 {
		t.Fatalf("save_collection gaps = %+v, want the one ambiguity report", gaps)
	}
	if gaps[0].Reason != "ambiguous-detail-set" {
		t.Fatalf("gap reason = %q, want ambiguous-detail-set", gaps[0].Reason)
	}
	for _, want := range []string{"sales.order.lines", "sales.order.notes"} {
		if !strings.Contains(gaps[0].Detail, want) {
			t.Fatalf("the gap does not name %s: %s", want, gaps[0].Detail)
		}
	}
	if _, err := BuildOperationContract(world, "order_entry", "order_entry.save_collection.sales.order"); err == nil {
		t.Fatal("an ambiguous header produced a contract; the entry point would have executed a chosen candidate")
	}
}

// TestTwoCapabilitiesForOneRelationDeriveNoCollectionOperation fixes the binding
// ambiguity: ID order is not a statement about which capability binds, so the
// surface refuses and names both candidates.
func TestTwoCapabilitiesForOneRelationDeriveNoCollectionOperation(t *testing.T) {
	world := withSecondCapability(collectionTestWorld(true))
	surface := DeriveOperationSurface(world, "order_entry")
	if ops := saveCollectionOperations(surface); len(ops) != 0 {
		t.Fatalf("an ambiguous binding still derived %d save_collection operation(s): %+v", len(ops), ops)
	}
	gaps := collectionGapsOfKind(surface)
	if len(gaps) != 1 {
		t.Fatalf("save_collection gaps = %+v, want the one ambiguity report", gaps)
	}
	if gaps[0].Reason != "ambiguous-capability" {
		t.Fatalf("gap reason = %q, want ambiguous-capability", gaps[0].Reason)
	}
	for _, want := range []string{"sales.order.save_all", "sales.order.save_all_alt"} {
		if !strings.Contains(gaps[0].Detail, want) {
			t.Fatalf("the gap does not name %s: %s", want, gaps[0].Detail)
		}
	}
	if _, err := BuildOperationContract(world, "order_entry", "order_entry.save_collection.sales.order"); err == nil {
		t.Fatal("an ambiguous binding produced a contract; the entry point would have executed a chosen capability")
	}
}

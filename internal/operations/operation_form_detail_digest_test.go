package operations

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

func TestDetailDigestFormUsesPublishedInputName(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	form, err := BuildOperationForm(world, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatal(err)
	}
	if form.DetailSet == nil || form.DetailSet.DigestInput != "detail_digest" {
		t.Fatalf("detail set: %+v", form.DetailSet)
	}
	count := 0
	for _, field := range form.Fields {
		if field.Name == "detail_digest" {
			count++
			if field.Label != "detail_digest" || field.Role != "detail-digest" || !field.ReadOnly || !field.Required {
				t.Fatalf("digest field: %+v", field)
			}
		}
	}
	if count != 1 {
		t.Fatalf("digest fields = %d, want 1", count)
	}
}

func TestDetailDigestContractRefusesHeaderNameCollision(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: "sales.order.detail_digest", Symbol: "detailDigest", TypeRef: "std.code"})
	contract, err := BuildOperationContract(world, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatal(err)
	}
	if contract.DetailSet == nil || contract.DetailSet.Guard != "digest" ||
		contract.DetailSet.DigestInput != "" || !strings.Contains(contract.DetailSet.GuardReason, "detail_digest") {
		t.Fatalf("ambiguous guard: %+v", contract.DetailSet)
	}
}

func TestDetailDigestNameCollisionPreservesBusinessKey(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	header := &world.Semantics[0].Data[0]
	header.Attributes[0] = semantic.Attribute{ID: "sales.order.detail_digest", Symbol: "detailDigest", TypeRef: "std.identifier", Required: true}
	header.CandidateKeys[0].Attributes = []core.CanonicalID{"sales.order.detail_digest"}
	world.Persistence[0].PrimaryKey = []core.CanonicalID{"sales.order.detail_digest"}
	world.Persistence[0].Columns[0].Attribute = "sales.order.detail_digest"
	form, err := BuildOperationForm(world, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatal(err)
	}
	if form.DetailSet == nil || form.DetailSet.Guard != "digest" || form.DetailSet.DigestInput != "" {
		t.Fatalf("ambiguous guard: %+v", form.DetailSet)
	}
	count := 0
	for _, field := range form.Fields {
		if field.Name == "detail_digest" {
			count++
			if field.Attribute != "sales.order.detail_digest" || !field.Key || field.Role == "detail-digest" {
				t.Fatalf("business key replaced: %+v", field)
			}
		}
	}
	if count != 1 {
		t.Fatalf("business key fields = %d, want 1", count)
	}
}

func TestDetailDigestCollisionIncludesRelationName(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	world.Semantics[0].Data[0].Relations[0].ID = "sales.order.detail_digest"
	contract, err := BuildOperationContract(world, "order_entry", "order_entry.save_collection.sales.order")
	if err != nil {
		t.Fatal(err)
	}
	if contract.DetailSet == nil || contract.DetailSet.Relation != "sales.order.detail_digest" ||
		contract.DetailSet.Guard != "digest" || contract.DetailSet.DigestInput != "" ||
		!strings.Contains(contract.DetailSet.GuardReason, "detail_digest") {
		t.Fatalf("ambiguous relation guard: %+v", contract.DetailSet)
	}
}

func TestDetailDigestCollisionRefusesAPIProjection(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	const operationID = "order_entry.save_collection.sales.order"
	if _, err := BuildOperationAPI(world, "order_entry", operationID); err != nil {
		t.Fatalf("unambiguous digest API: %v", err)
	}
	world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: "sales.order.detail_digest", Symbol: "detailDigest", TypeRef: "std.code"})
	doc, err := BuildOperationAPI(world, "order_entry", operationID)
	if err == nil || !strings.Contains(err.Error(), "detail_digest") {
		t.Fatalf("ambiguous API: error=%v, document=%+v", err, doc)
	}
	if len(doc.Paths) != 0 || len(doc.Components.Schemas) != 0 {
		t.Fatalf("incomplete request escaped rejection: %+v", doc)
	}
}

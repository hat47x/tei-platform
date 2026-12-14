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
	header := semantic.Data{Relations: []semantic.Relation{{ID: "sales.order.detail_digest"}}}
	if !headerDeclaresLocalName(header, "detail_digest") || headerDeclaresLocalName(header, "other") {
		t.Fatal("relation local name was not distinguished")
	}
}

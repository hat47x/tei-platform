package operations

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

// The Expected values in this file are written by hand from collectionTestWorld
// (surface_collection_test.go) and the form's documented rules: a field is named
// by the local name, labelled by Display, else Symbol, else the last segment;
// fields are sorted by name. Nothing here is copied from a form the code built.

const collectionOperation core.CanonicalID = "order_entry.save_collection.sales.order"

// TestDigestInputIsPublishedWithItsSource fixes that a required digest input never
// appears without saying where its value comes from.
func TestDigestInputIsPublishedWithItsSource(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	contract, err := BuildOperationContract(world, "order_entry", collectionOperation)
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	if contract.DetailSet == nil || contract.DetailSet.DigestInput != "detail_digest" {
		t.Fatalf("detailSet=%+v", contract.DetailSet)
	}
	if contract.DetailSet.DigestSource != "binding" {
		t.Fatalf("digestSource=%q, want binding", contract.DetailSet.DigestSource)
	}
	if contract.DetailSet.DigestSourceReason == "" {
		t.Fatalf("a digest source carries no reason")
	}
	// "binding" refers to the contract's own Binding; it must name one, or the
	// source would point at nothing.
	if contract.Binding != "sales.order.save_all" {
		t.Fatalf("binding=%q; the digest source refers to it", contract.Binding)
	}
}

// TestNoDigestSourceWithoutADigestInput fixes the other side: no guard, no input,
// no source.
func TestNoDigestSourceWithoutADigestInput(t *testing.T) {
	contract, err := BuildOperationContract(collectionTestWorld(true), "order_entry", collectionOperation)
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	if contract.DetailSet == nil {
		t.Fatalf("no detailSet")
	}
	if contract.DetailSet.DigestSource != "" || contract.DetailSet.DigestSourceReason != "" {
		t.Fatalf("a source without a digest input: %+v", contract.DetailSet)
	}
}

// TestDigestGuardedFormFields fixes the form output for a declared digest guard.
func TestDigestGuardedFormFields(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	form, err := BuildOperationForm(world, "order_entry", collectionOperation)
	if err != nil {
		t.Fatalf("build the collection form: %v", err)
	}
	want := []FormField{
		{
			Name:     "detail_digest",
			Label:    "detail_digest",
			Control:  "text",
			Required: true,
			ReadOnly: true,
			Role:     "detail-digest",
		},
		{
			Name:     "lines",
			Label:    "lines",
			Type:     "sales.order_line",
			Control:  "detail-set",
			Required: true,
			Role:     "detail-set",
		},
		{
			Name:     "order_id",
			Label:    "orderId",
			Type:     "std.identifier",
			Control:  "text",
			Required: true,
			Key:      true,
		},
	}
	if !reflect.DeepEqual(form.Fields, want) {
		t.Fatalf("fields\n got=%+v\nwant=%+v", form.Fields, want)
	}
	// The form passes the source on, so a screen that renders the read-only
	// field also knows where to fill it from.
	if form.DetailSet == nil || form.DetailSet.DigestSource != "binding" {
		t.Fatalf("the form dropped the digest source: %+v", form.DetailSet)
	}
}

// TestUnguardedFormHasNoDigestField fixes that the form does not invent the
// digest field when no guard is declared.
func TestUnguardedFormHasNoDigestField(t *testing.T) {
	form, err := BuildOperationForm(collectionTestWorld(true), "order_entry", collectionOperation)
	if err != nil {
		t.Fatalf("build the collection form: %v", err)
	}
	want := []FormField{
		{Name: "lines", Label: "lines", Type: "sales.order_line", Control: "detail-set", Required: true, Role: "detail-set"},
		{Name: "order_id", Label: "orderId", Type: "std.identifier", Control: "text", Required: true, Key: true},
	}
	if !reflect.DeepEqual(form.Fields, want) {
		t.Fatalf("fields\n got=%+v\nwant=%+v", form.Fields, want)
	}
}

// TestDigestInputNameCollisionIsStated fixes the collision: when the header
// already declares the local name detail_digest, the contract states that the
// guard cannot be satisfied instead of publishing one name for two things.
func TestDigestInputNameCollisionIsStated(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: "sales.order.detail_digest", Symbol: "detailDigest", TypeRef: "std.code"})
	contract, err := BuildOperationContract(world, "order_entry", collectionOperation)
	if err != nil {
		t.Fatalf("build the collection contract: %v", err)
	}
	if contract.DetailSet.Guard != "digest" {
		t.Fatalf("guard=%q; the declaration is still reported", contract.DetailSet.Guard)
	}
	if contract.DetailSet.DigestInput != "" || contract.DetailSet.DigestSource != "" {
		t.Fatalf("an ambiguous digest input was published: %+v", contract.DetailSet)
	}
	if !strings.Contains(contract.DetailSet.GuardReason, "detail_digest") {
		t.Fatalf("the guard reason does not state the collision: %q", contract.DetailSet.GuardReason)
	}
}

// TestDigestInputCollisionWithTheKeyDoesNotDropAField fixes the form side of the
// collision. Before the fix the key field and the digest field shared the name
// detail_digest and the form kept only the first, so the guard's input vanished
// while the contract still required it.
func TestDigestInputCollisionWithTheKeyDoesNotDropAField(t *testing.T) {
	world := collectionTestWorld(true)
	world.Semantics[0].Capabilities[0].DetailGuard = semantic.DetailGuardDigest
	header := &world.Semantics[0].Data[0]
	header.Attributes[0] = semantic.Attribute{ID: "sales.order.detail_digest", Symbol: "detailDigest", TypeRef: "std.identifier", Required: true}
	header.CandidateKeys[0].Attributes = []core.CanonicalID{"sales.order.detail_digest"}
	world.Persistence[0].PrimaryKey = []core.CanonicalID{"sales.order.detail_digest"}
	world.Persistence[0].Columns[0].Attribute = "sales.order.detail_digest"

	form, err := BuildOperationForm(world, "order_entry", collectionOperation)
	if err != nil {
		t.Fatalf("build the collection form: %v", err)
	}
	want := []FormField{
		{Name: "detail_digest", Label: "detailDigest", Type: "std.identifier", Control: "text", Required: true, Key: true},
		{Name: "lines", Label: "lines", Type: "sales.order_line", Control: "detail-set", Required: true, Role: "detail-set"},
	}
	if !reflect.DeepEqual(form.Fields, want) {
		t.Fatalf("fields\n got=%+v\nwant=%+v", form.Fields, want)
	}
	if form.DetailSet == nil || form.DetailSet.DigestInput != "" {
		t.Fatalf("the form carries a digest input that names the key: %+v", form.DetailSet)
	}
}

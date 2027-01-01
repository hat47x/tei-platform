package operations

import (
	"testing"
)

// TestApplicationScreenGroupsOperationsByData fixes the placement level of U8: a
// screen is one target Data, its operations appear in a fixed order, and the
// screen's kind follows from the operations it carries.
func TestApplicationScreenGroupsOperationsByData(t *testing.T) {
	screen, err := BuildApplicationScreen(collectionTestWorld(true), "order_entry")
	if err != nil {
		t.Fatalf("build the application screen: %v", err)
	}
	if screen.SchemaVersion != "tei.operations.application-screen/v0" {
		t.Fatalf("schemaVersion=%q", screen.SchemaVersion)
	}
	if screen.Effect != "read-only" {
		t.Fatalf("effect=%q; a screen must not claim execution authority", screen.Effect)
	}
	if len(screen.Screens) != 2 {
		t.Fatalf("screens=%d, want 2 (order, order_line)", len(screen.Screens))
	}
	// Screens are in target order.
	if screen.Screens[0].Target != "sales.order" || screen.Screens[1].Target != "sales.order_line" {
		t.Fatalf("screen targets=%v", []string{string(screen.Screens[0].Target), string(screen.Screens[1].Target)})
	}
	header := screen.Screens[0]
	if header.Kind != "collection" {
		t.Fatalf("header kind=%q; a Data with a collection save is a collection screen", header.Kind)
	}
	if header.Title != "Order" {
		t.Fatalf("header title=%q; the Data symbol is the reader-facing name", header.Title)
	}
	// The placement order is fixed: list, read, create, update, save_collection.
	want := []string{"list", "read", "create", "update", "save_collection"}
	if len(header.Operations) != len(want) {
		t.Fatalf("placed operations=%d, want %d", len(header.Operations), len(want))
	}
	for i, kind := range want {
		if header.Operations[i].Kind != kind {
			t.Fatalf("operation %d is %q, want %q (fixed order)", i, header.Operations[i].Kind, kind)
		}
	}
	// The detail line has no collection save of its own.
	detail := screen.Screens[1]
	if detail.Kind != "maintenance" {
		t.Fatalf("detail kind=%q", detail.Kind)
	}
	// Every placed operation carries a form that came from its contract.
	for _, dataScreen := range screen.Screens {
		for _, operation := range dataScreen.Operations {
			if operation.Form.SchemaVersion != OperationFormSchemaVersion {
				t.Fatalf("placed operation %s has form schema %q", operation.ID, operation.Form.SchemaVersion)
			}
			if operation.Form.Operation != operation.ID {
				t.Fatalf("placed operation %s has form for %q", operation.ID, operation.Form.Operation)
			}
		}
	}
}

// TestApplicationScreenNavigationFollowsTheData fixes the transition graph: a
// list leads to its record, and the record leads to the collection screen that
// saves its details. Both are derived from the placed operations, not declared.
func TestApplicationScreenNavigationFollowsTheData(t *testing.T) {
	screen, err := BuildApplicationScreen(collectionTestWorld(true), "order_entry")
	if err != nil {
		t.Fatalf("build the application screen: %v", err)
	}
	kinds := map[string]int{}
	for _, transition := range screen.Navigation {
		kinds[transition.Kind]++
		if transition.Label == "" {
			t.Fatalf("transition %s->%s has no label", transition.From, transition.To)
		}
	}
	if kinds["list-to-record"] != 2 {
		t.Fatalf("list-to-record transitions=%d, want 2", kinds["list-to-record"])
	}
	if kinds["record-to-collection"] != 1 {
		t.Fatalf("record-to-collection transitions=%d, want 1", kinds["record-to-collection"])
	}
	// The collection transition starts at the header's record and ends at the
	// collection operation.
	found := false
	for _, transition := range screen.Navigation {
		if transition.Kind != "record-to-collection" {
			continue
		}
		if transition.From != "order_entry.read.sales.order" {
			t.Fatalf("collection transition starts at %q", transition.From)
		}
		if transition.To != "order_entry.save_collection.sales.order" {
			t.Fatalf("collection transition ends at %q", transition.To)
		}
		found = true
	}
	if !found {
		t.Fatalf("no record-to-collection transition")
	}
}

// TestApplicationScreenPlacesNothingItCannotDerive fixes the fail-closed side: an
// application with no derived operation gets no invented screen.
func TestApplicationScreenPlacesNothingItCannotDerive(t *testing.T) {
	screen, err := BuildApplicationScreen(collectionTestWorld(false), "order_entry")
	if err != nil {
		t.Fatalf("build the application screen: %v", err)
	}
	// Without the capability there is no collection operation, so the header is a
	// maintenance screen and the detail is maintenance too.
	for _, dataScreen := range screen.Screens {
		if dataScreen.Kind == "collection" {
			t.Fatalf("a collection screen was derived without a declared capability: %+v", dataScreen)
		}
	}
}

func TestApplicationScreenRejectsUnknownApplicationInsteadOfAnEmptySuccess(t *testing.T) {
	if _, err := BuildApplicationScreen(collectionTestWorld(true), "not_this_application"); err == nil {
		t.Fatal("unknown application was represented as a successful empty screen")
	}
	// A real application with no operations remains a valid read-only
	// projection; this is different from selecting a non-existent app.
	known := collectionTestWorld(false)
	screen, err := BuildApplicationScreen(known, "order_entry")
	if err != nil || screen.Application != "order_entry" {
		t.Fatalf("declared application cannot be projected: %+v, %v", screen, err)
	}
}

func TestApplicationScreenOmitsTargetWhenAllFormsFail(t *testing.T) {
	world := collectionTestWorld(true)
	// Ambiguity stops derivation before a form can be placed. The surface
	// must explain it and the screen must not link to an absent form.
	for _, mapping := range world.Persistence {
		if mapping.SemanticData == "sales.order" {
			second := mapping
			second.ID = mapping.ID + "_second"
			world.Persistence = append(world.Persistence, second)
			break
		}
	}
	screen, err := BuildApplicationScreen(world, "order_entry")
	if err != nil {
		t.Fatal(err)
	}
	if len(screen.Screens) != 1 || screen.Screens[0].Target != "sales.order_line" {
		t.Fatalf("expected only the successfully placed detail screen: %+v", screen.Screens)
	}
	surface := DeriveOperationSurface(world, "order_entry")
	if gap, ok := findGap(surface, "sales.order", "save_collection"); !ok || gap.Reason != "conflict" {
		t.Fatalf("ambiguous collection header must be reported: %+v", surface.Gaps)
	}
	for _, transition := range screen.Navigation {
		if transition.Kind == "record-to-collection" {
			t.Fatalf("unexpected collection transition: %+v", transition)
		}
	}
}

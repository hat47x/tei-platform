package operations

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
)

// derivedUpdateProjectionWorld adds an unrelated Application that runs the
// same Capability on its own route with a binding to another attribute. The
// local operation has no declared basis: its own Application's route and record
// Pattern still decide its route and narrowed scope.
func derivedUpdateProjectionWorld(t *testing.T) (world ir.World) {
	t.Helper()
	world = derivedScopeWorld()
	foreign := boundRouteCommand("aaa_intake.approve_order", "sales.order.approve", "/intake/approve", "status", "sales.order.memo")
	world.Applications = append([]application.Application{
		{ID: "aaa_intake", Patterns: []application.Pattern{foreign}},
	}, world.Applications...)
	return world
}

// TestADerivedUpdateWithAForeignApplicationKeepsEveryProjectionOnItsOwnScope:
// the foreign Application's binding does not widen the local derived update's
// scope or borrow its route. API, Form, Dialogue, ReadPreconditions and the
// derived update name the same single mutable attribute; the removed
// write-scope attribute memo is in none of them.
func TestADerivedUpdateWithAForeignApplicationKeepsEveryProjectionOnItsOwnScope(t *testing.T) {
	world := derivedUpdateProjectionWorld(t)
	op := core.CanonicalID(derivedUpdateOperation)
	contract, err := BuildOperationContract(world, "order_entry", op)
	if err != nil {
		t.Fatalf("the foreign Application must not break the local derived operation: %v", err)
	}
	if contract.UpdateScope == nil || !contract.UpdateScope.Derived ||
		len(contract.UpdateScope.Attributes) != 1 || contract.UpdateScope.Attributes[0] != "sales.order.status" {
		t.Fatalf("the foreign Application's binding widened the local scope: %+v", contract.UpdateScope)
	}

	form, err := BuildOperationForm(world, "order_entry", op)
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	editable := 0
	for _, field := range form.Fields {
		if field.Name == "memo" {
			t.Fatalf("the Form offers the removed write-scope attribute memo: %+v", field)
		}
		if !field.ReadOnly {
			editable++
			if field.Attribute != "sales.order.status" {
				t.Fatalf("the Form makes %s editable, but only status is in scope", field.Attribute)
			}
		}
	}
	if editable != 1 {
		t.Fatalf("the Form marks %d fields editable, want only status", editable)
	}
	var expectedFields []core.LocalName
	for _, pre := range form.ReadPreconditions {
		if pre.Name == DeclaredUpdateExpectedField {
			expectedFields = pre.Fields
		}
	}
	if len(expectedFields) != 1 || string(expectedFields[0]) != "status" {
		t.Fatalf("ReadPreconditions expected fields=%v, want only status", expectedFields)
	}

	channel, err := BuildDialogueChannel(world, "order_entry", op)
	if err != nil {
		t.Fatalf("dialogue: %v", err)
	}
	answerable := 0
	for _, slot := range channel.Slots {
		if slot.Name == "memo" {
			t.Fatalf("the Dialogue asks for the removed write-scope attribute memo: %+v", slot)
		}
		if !slot.ReadOnly {
			answerable++
			if slot.Name != "status" {
				t.Fatalf("the Dialogue asks for %s, but only status is in scope", slot.Name)
			}
		}
	}
	if answerable != 1 {
		t.Fatalf("the Dialogue marks %d slots answerable, want only status", answerable)
	}

	api, err := BuildOperationAPI(world, "order_entry", op)
	if err != nil {
		t.Fatalf("api: %v", err)
	}
	if _, borrowed := api.Paths["/intake/approve"]; borrowed {
		t.Fatalf("the derived update borrowed the foreign Application's route: %v", api.Paths)
	}
	if _, own := api.Paths["/orders/approve"]; !own || len(api.Paths) != 1 {
		t.Fatalf("the derived update's own route is not the one published path: %v", api.Paths)
	}
	properties := schemaProperties(t, api, derivedUpdateOperation+"Input")
	if _, offered := properties["memo"]; offered {
		t.Fatalf("the API publishes the removed write-scope attribute memo")
	}
	expected, ok := properties[DeclaredUpdateExpectedField].(map[string]any)
	if !ok {
		t.Fatalf("API has no expected object: %v", properties)
	}
	expectedProperties, _ := expected["properties"].(map[string]any)
	if len(expectedProperties) != 1 {
		t.Fatalf("API expected properties=%v, want only status", expectedProperties)
	}
	if _, offered := expectedProperties["status"]; !offered {
		t.Fatalf("API expected properties=%v, want status", expectedProperties)
	}

	update, err := DeriveDeclaredUpdate(world, "order_entry", op)
	if err != nil {
		t.Fatalf("the local derived update must still derive: %v", err)
	}
	if update.Route != "/orders/approve" {
		t.Fatalf("the derived update's route=%q, want the local application route", update.Route)
	}
	if len(update.Mutable) != 1 || update.Mutable["status"] != "sales.order.status" {
		t.Fatalf("the derived update's Mutable=%v, want only status", update.Mutable)
	}
}

// TestADerivedUpdateWithTwoRoutesFailsClosedInEveryProjection: a derived basis
// has no Pattern of its own. With two http-api bindings for its Capability in
// its Application, every projection and the update derivation report the same
// refusal instead of choosing one by iteration order.
func TestADerivedUpdateWithTwoRoutesFailsClosedInEveryProjection(t *testing.T) {
	world := derivedScopeWorld()
	unrelated := boundRouteCommand("order_entry.aaa_unrelated", "sales.order.approve", "/orders/unrelated", "status", "sales.order.memo")
	world.Applications[0].Patterns = append([]application.Pattern{unrelated}, world.Applications[0].Patterns...)
	op := core.CanonicalID(derivedUpdateOperation)
	want := "more than one http-api binding"
	checks := []struct {
		name string
		run  func() error
	}{
		{"contract", func() error {
			_, err := BuildOperationContract(world, "order_entry", op)
			return err
		}},
		{"form", func() error {
			_, err := BuildOperationForm(world, "order_entry", op)
			return err
		}},
		{"dialogue", func() error {
			_, err := BuildDialogueChannel(world, "order_entry", op)
			return err
		}},
		{"api", func() error {
			_, err := BuildOperationAPI(world, "order_entry", op)
			return err
		}},
		{"derive", func() error {
			_, err := DeriveDeclaredUpdate(world, "order_entry", op)
			return err
		}},
	}
	for _, check := range checks {
		err := check.run()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err=%v, want the ambiguous derived route refused with %q", check.name, err, want)
		}
	}
}

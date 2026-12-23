package operations

import (
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

// TestUpdateKeyIsRequiredReadOnlyAndAnswerable pins the key boundary across
// projections: the API requires it and refuses it as an edit, the form marks it
// read-only, the dialogue can still ask and accept the row identity, and the
// write path never offers it as a mutable input.
func TestUpdateKeyIsRequiredReadOnlyAndAnswerable(t *testing.T) {
	world := outcomeNamedActionVersionedWorld()
	world.Semantics[0].Types = append(world.Semantics[0].Types,
		semantic.Type{ID: "std.identifier", Symbol: "identifier", Kind: semantic.TypePrimitive})
	const operation = "order_entry.update.sales.order"
	op := core.CanonicalID(operation)
	contract, err := BuildOperationContract(world, "order_entry", op)
	if err != nil {
		t.Fatalf("contract: %v", err)
	}
	if contract.UpdateScope == nil || !contract.UpdateScope.Derived {
		t.Fatalf("update scope not derived: %+v", contract.UpdateScope)
	}
	for _, attribute := range contract.UpdateScope.Attributes {
		if attribute == "sales.order.order_id" {
			t.Fatalf("the business key is in the writable update scope: %v", contract.UpdateScope.Attributes)
		}
	}

	form, err := BuildOperationForm(world, "order_entry", op)
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	keyField := formFieldOf(t, form, "order_id")
	if !keyField.Required || !keyField.ReadOnly || !keyField.Key {
		t.Fatalf("update form key=%+v; want required, read-only and keyed", keyField)
	}

	api, err := BuildOperationAPI(world, "order_entry", op)
	if err != nil {
		t.Fatalf("api: %v", err)
	}
	properties := schemaProperties(t, api, operation+"Input")
	keyProperty, ok := properties["order_id"].(map[string]any)
	if !ok {
		t.Fatalf("API request has no business key property: %v", properties)
	}
	if keyProperty["x-tei-editable"] != false {
		t.Fatalf("API key x-tei-editable=%v, want false", keyProperty["x-tei-editable"])
	}
	required, _ := schemaObject(t, api, operation+"Input")["required"].([]string)
	found := false
	for _, name := range required {
		if name == "order_id" {
			found = true
		}
	}
	if !found {
		t.Fatalf("API does not require the business key: required=%v", required)
	}
	for _, precondition := range form.ReadPreconditions {
		for _, name := range precondition.Fields {
			if name == "order_id" {
				t.Fatalf("the key is projected as an expected-state input: %+v", precondition)
			}
		}
	}

	channel, err := BuildDialogueChannel(world, "order_entry", op)
	if err != nil {
		t.Fatalf("dialogue: %v", err)
	}
	keySlot := dialogueSlotOf(t, channel, "order_id")
	if !keySlot.Required || !keySlot.ReadOnly || !keySlot.Key {
		t.Fatalf("dialogue key=%+v; want required, read-only and keyed", keySlot)
	}
	session, err := StartDialogueSession(world, "order_entry", op, "gui-form")
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	binding, err := session.Answer("order_id", "1")
	if err != nil || !binding.Accepted {
		t.Fatalf("the key answer was refused: accepted=%t reason=%q err=%v", binding.Accepted, binding.Reason, err)
	}

	update, err := DeriveDeclaredUpdate(world, "order_entry", op)
	if err != nil {
		t.Fatalf("declared update: %v", err)
	}
	keyNamed := false
	for _, name := range update.Key {
		if name == "order_id" {
			keyNamed = true
		}
	}
	if !keyNamed {
		t.Fatalf("declared update key=%v, want order_id", update.Key)
	}
	for name := range update.Mutable {
		if name == "order_id" {
			t.Fatalf("the business key leaked into mutable inputs: %v", update.Mutable)
		}
	}
}

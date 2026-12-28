package operations

import (
	"reflect"
	"sort"
	"testing"

	"tei/internal/core"
)

// TestCreateFormRequiredComesFromAttributeAndBusinessKeySources: the create
// form and its dialogue say a value cannot be empty only when the attribute or
// the business key requires it. An input the operation alone names is still
// sent (the API required array keeps every create input) but may be empty: a
// date or number is then stored as NULL, text stays empty.
func TestCreateFormRequiredComesFromAttributeAndBusinessKeySources(t *testing.T) {
	world := immutableAttributeWorld()
	const op = "order_entry.create.sales.order"
	form, err := BuildOperationForm(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	wantRequired := map[string]bool{"customer_code": true, "order_id": true, "memo": false, "status": false}
	wantSources := map[string][]string{
		"customer_code": {"attribute", "operation-input"},
		"order_id":      {"operation-input", "business-key"},
		"memo":          {"operation-input"},
		"status":        {"operation-input"},
	}
	for name, want := range wantRequired {
		field := formFieldOf(t, form, core.LocalName(name))
		if field.Required != want {
			t.Errorf("create form %s required=%v, want %v (sources %v)", name, field.Required, want, field.AttributeContract.Required.Sources)
		}
		if got := field.AttributeContract.Required.Sources; !reflect.DeepEqual(got, wantSources[name]) {
			t.Errorf("create form %s sources=%v, want %v", name, got, wantSources[name])
		}
	}
	channel, err := BuildDialogueChannel(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range wantRequired {
		slot := dialogueSlotOf(t, channel, core.LocalName(name))
		if slot.Required != want {
			t.Errorf("create dialogue %s required=%v, want %v", name, slot.Required, want)
		}
	}
	// The request schema still requires every create input to be sent; the
	// required flag of the form states the value, not the item.
	api, err := BuildOperationAPI(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	required, ok := schemaObject(t, api, op+"Input")["required"].([]string)
	if !ok {
		t.Fatalf("create API required is not a list: %#v", schemaObject(t, api, op+"Input")["required"])
	}
	wantRequiredNames := []string{"customer_code", "memo", "order_id", "status"}
	gotRequiredNames := append([]string(nil), required...)
	sort.Strings(gotRequiredNames)
	sort.Strings(wantRequiredNames)
	if !reflect.DeepEqual(gotRequiredNames, wantRequiredNames) {
		t.Fatalf("create API required=%v, want exactly %v", gotRequiredNames, wantRequiredNames)
	}
}

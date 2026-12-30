package operations

import (
	"testing"

	"tei/internal/core"
)

// TestUpdateFormRequiredAgreesWithTheAttributeContract: an update field says
// "required" exactly when its attribute contract does. Studio refuses the whole
// form when the two disagree, so a required attribute could not be updated.
func TestUpdateFormRequiredAgreesWithTheAttributeContract(t *testing.T) {
	world := immutableAttributeWorld()
	for i := range world.Semantics[0].Data {
		data := &world.Semantics[0].Data[i]
		for j := range data.Attributes {
			if id := data.Attributes[j].ID; id == "sales.order.memo" || id == "sales.order.status" {
				data.Attributes[j].Required = true
			}
		}
	}
	type want struct{ required, readOnly, fixed bool }
	for _, tc := range []struct {
		operation core.CanonicalID
		fields    map[core.LocalName]want
	}{
		{"order_entry.update.sales.order", map[core.LocalName]want{
			"memo":          {required: true},
			"status":        {required: true},
			"customer_code": {required: true, readOnly: true},
		}},
		// The server writes the transition state: it is required, but the
		// caller is still not asked for it.
		{"order_entry.approve_order", map[core.LocalName]want{
			"memo":   {required: true},
			"status": {required: true, readOnly: true, fixed: true},
		}},
	} {
		form, err := BuildOperationForm(world, "order_entry", tc.operation)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range form.Fields {
			if facet := field.AttributeContract; facet != nil && field.Required != facet.Required.Required {
				t.Errorf("%s %s required=%v, its attribute contract says %v", tc.operation, field.Name, field.Required, facet.Required.Required)
			}
		}
		channel, err := BuildDialogueChannel(world, "order_entry", tc.operation)
		if err != nil {
			t.Fatal(err)
		}
		asked := map[string]bool{}
		for _, slot := range askedDialogueSlots(channel.Slots) {
			asked[slot.Name] = true
		}
		for name, w := range tc.fields {
			field := formFieldOf(t, form, name)
			if got := (want{field.Required, field.ReadOnly, field.FixedValue != ""}); got != w {
				t.Errorf("%s form %s=%+v, want %+v", tc.operation, name, got, w)
			}
			slot := dialogueSlotOf(t, channel, name)
			if got := (want{slot.Required, slot.ReadOnly, slot.FixedValue != ""}); got != w {
				t.Errorf("%s dialogue %s=%+v, want %+v", tc.operation, name, got, w)
			}
			if asked[string(name)] == w.readOnly {
				t.Errorf("%s dialogue asks for %s=%v, want %v", tc.operation, name, asked[string(name)], !w.readOnly)
			}
		}
	}

	// Without a declaration the field stays optional.
	form, err := BuildOperationForm(immutableAttributeWorld(), "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatal(err)
	}
	if memo := formFieldOf(t, form, "memo"); memo.Required {
		t.Errorf("update form memo is required without a declaration: %+v", memo)
	}
}

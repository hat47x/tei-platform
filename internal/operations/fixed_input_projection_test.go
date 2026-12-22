package operations

import (
	"strings"
	"testing"

	"tei/internal/core"
)

// TestTransitionFixedInputIsReadOnlyInFormAndDialogue pins that the form and
// dialogue projections do not offer a transition's server-fixed state as a
// caller choice. The field remains visible so a screen can show the declared
// target, but it is read-only and names the value the server binds.
func TestTransitionFixedInputIsReadOnlyInFormAndDialogue(t *testing.T) {
	world := outcomeNamedActionOperationWorld()
	for id, want := range map[string]string{
		"order_entry.approve_order": "T",
		"order_entry.cancel_order":  "F",
	} {
		form, err := BuildOperationForm(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("form %s: %v", id, err)
		}
		if len(form.FixedInputs) != 1 ||
			form.FixedInputs[0].Name != "status" ||
			form.FixedInputs[0].Attribute != "sales.order.status" ||
			form.FixedInputs[0].Value != want {
			t.Fatalf("form %s fixed inputs=%+v", id, form.FixedInputs)
		}
		status := formFieldOf(t, form, "status")
		if !status.ReadOnly || status.FixedValue != want {
			t.Fatalf("form %s offers the fixed state as an editable field: readOnly=%t fixedValue=%q",
				id, status.ReadOnly, status.FixedValue)
		}
		key := formFieldOf(t, form, "order_id")
		if key.FixedValue != "" {
			t.Fatalf("form %s marked the business key as server-fixed: %+v", id, key)
		}

		channel, err := BuildDialogueChannel(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("dialogue %s: %v", id, err)
		}
		if len(channel.FixedInputs) != 1 || channel.FixedInputs[0].Value != want {
			t.Fatalf("dialogue %s fixed inputs=%+v", id, channel.FixedInputs)
		}
		slot := dialogueSlotOf(t, channel, "status")
		if !slot.ReadOnly || slot.FixedValue != want {
			t.Fatalf("dialogue %s asks for the fixed state as a caller choice: readOnly=%t fixedValue=%q",
				id, slot.ReadOnly, slot.FixedValue)
		}
		if strings.Contains(slot.Prompt, "選ぶ") || !strings.Contains(slot.Prompt, want) {
			t.Fatalf("dialogue %s prompt still asks the caller to choose: %q", id, slot.Prompt)
		}
		binding, err := BuildDialogueBinding(channel, "status", want)
		if err != nil {
			t.Fatalf("dialogue %s binding: %v", id, err)
		}
		if binding.Accepted {
			t.Fatalf("dialogue %s accepted the server-fixed state as a caller input: %+v", id, binding)
		}
	}
}

func TestFixedInputMarkingLeavesOrdinaryUpdateAndMutableFieldsEditable(t *testing.T) {
	world := outcomeNamedActionMixedWorld()
	form, err := BuildOperationForm(world, "order_entry", "order_entry.approve_order")
	if err != nil {
		t.Fatalf("mixed transition form: %v", err)
	}
	if len(form.FixedInputs) != 1 || form.FixedInputs[0].Value != "T" {
		t.Fatalf("mixed transition form fixed inputs=%+v", form.FixedInputs)
	}
	memo := formFieldOf(t, form, "memo")
	if memo.ReadOnly || memo.FixedValue != "" {
		t.Fatalf("a client-mutable memo became fixed: %+v", memo)
	}
	status := formFieldOf(t, form, "status")
	if !status.ReadOnly || status.FixedValue != "T" {
		t.Fatalf("mixed transition status must stay read-only: %+v", status)
	}

	ordinary, err := BuildOperationForm(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("ordinary update form: %v", err)
	}
	if len(ordinary.FixedInputs) != 0 {
		t.Fatalf("ordinary update acquired fixed inputs: %+v", ordinary.FixedInputs)
	}
	for _, name := range []core.LocalName{"memo", "status"} {
		field := formFieldOf(t, ordinary, name)
		if field.ReadOnly || field.FixedValue != "" {
			t.Fatalf("ordinary update field %s must remain a client choice: %+v", name, field)
		}
	}
	channel, err := BuildDialogueChannel(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("ordinary update dialogue: %v", err)
	}
	if len(channel.FixedInputs) != 0 {
		t.Fatalf("ordinary update dialogue acquired fixed inputs: %+v", channel.FixedInputs)
	}
	slot := dialogueSlotOf(t, channel, "status")
	if slot.ReadOnly || slot.FixedValue != "" {
		t.Fatalf("ordinary update dialogue slot became read-only: %+v", slot)
	}
}

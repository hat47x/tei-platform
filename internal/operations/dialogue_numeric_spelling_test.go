package operations

import (
	"strings"
	"testing"
)

func numericSpellingSlot(t *testing.T, channel DialogueChannel, name string) DialogueSlot {
	t.Helper()
	for _, slot := range channel.Slots {
		if slot.Name == name {
			return slot
		}
	}
	t.Fatalf("the channel has no slot %q: %+v", name, channel.Slots)
	return DialogueSlot{}
}

// A derived integer alias must keep its declared type, be checked through the
// resolved integer primitive, and never accept a fractional or digit-less
// spelling. Integer spellings that the contract already admits stay accepted.
func TestDialogueIntegerAliasUsesResolvedPrimitive(t *testing.T) {
	channel, err := BuildDialogueChannel(aliasWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	slot := numericSpellingSlot(t, channel, "attempts")
	if slot.Type != "customer.attempt_count" || slot.Primitive != "std.integer" {
		t.Fatalf("the integer alias changed its derived type: type=%q primitive=%q", slot.Type, slot.Primitive)
	}
	for _, raw := range []string{"4.2", "-1.5", ".", "+.", "-.", "+", "-"} {
		got, err := BuildDialogueBinding(channel, slot.Name, raw)
		if err != nil {
			t.Fatalf("bind %s=%q: %v", slot.Name, raw, err)
		}
		if got.Accepted {
			t.Errorf("the integer alias accepted %q: %+v", raw, got)
		}
	}
	for _, raw := range []string{"42", "-7", "+5"} {
		got, err := BuildDialogueBinding(channel, slot.Name, raw)
		if err != nil {
			t.Fatalf("bind %s=%q: %v", slot.Name, raw, err)
		}
		if !got.Accepted {
			t.Errorf("the integer alias refused %q: %+v", raw, got)
		}
	}
}

// Every numeric primitive needs at least one digit. A sign or decimal point
// alone is not a number, while the valid spellings the existing tests cover
// must remain accepted.
func TestDialogueNumericSpellingsRequireADigit(t *testing.T) {
	channel := DialogueChannel{
		SchemaVersion: DialogueChannelSchemaVersion,
		Operation:     "app.update.sales.order",
		Slots: []DialogueSlot{
			{Name: "integer", Type: "std.integer", Primitive: "std.integer", Required: true},
			{Name: "decimal", Type: "std.decimal", Primitive: "std.decimal", Required: true},
			{Name: "money", Type: "std.money", Primitive: "std.money", Required: true},
			{Name: "number", Type: "std.number", Primitive: "std.number", Required: true},
		},
	}
	for _, tc := range []struct{ slot, raw string }{
		{"integer", "+"}, {"integer", "-"}, {"integer", "."}, {"integer", "+."}, {"integer", "-."},
		{"decimal", "+"}, {"decimal", "."}, {"decimal", "+."}, {"decimal", "-."},
		{"money", "+"}, {"money", "."},
		{"number", "-"}, {"number", "+."},
	} {
		got, err := BuildDialogueBinding(channel, tc.slot, tc.raw)
		if err != nil {
			t.Fatalf("bind %s=%q: %v", tc.slot, tc.raw, err)
		}
		if got.Accepted {
			t.Errorf("the %s slot accepted a value without a digit %q: %+v", tc.slot, tc.raw, got)
		}
	}
	for _, tc := range []struct{ slot, raw string }{
		{"integer", "42"}, {"integer", "-7"}, {"integer", "+5"},
		{"decimal", "12.50"}, {"decimal", "-1.5"}, {"decimal", "+1.5"},
		{"money", "100.00"}, {"money", "-0.50"},
		{"number", "7"}, {"number", "-2.5"},
	} {
		got, err := BuildDialogueBinding(channel, tc.slot, tc.raw)
		if err != nil {
			t.Fatalf("bind %s=%q: %v", tc.slot, tc.raw, err)
		}
		if !got.Accepted {
			t.Errorf("the %s slot refused the valid number %q: %+v", tc.slot, tc.raw, got)
		}
	}
	if got, err := BuildDialogueBinding(channel, "decimal", "1.2.3"); err != nil {
		t.Fatalf("bind decimal=1.2.3: %v", err)
	} else if got.Accepted {
		t.Errorf("the decimal slot accepted two decimal points: %+v", got)
	}
	// The existing reason keeps the declared type name and the refused value.
	if got, err := BuildDialogueBinding(channel, "integer", "+"); err != nil {
		t.Fatalf("bind integer=+: %v", err)
	} else if !strings.Contains(got.Reason, `the type std.integer expects a number, not +`) {
		t.Errorf("unexpected refusal reason: %q", got.Reason)
	}
}

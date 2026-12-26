package operations

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// aliasWorld is contractWorld with one more attribute whose type is an ALIAS of
// std.integer. It is the shape a Workspace writes when it gives a domain
// meaning to a lower-level representation:
//
//	type AttemptCount from std.integer
//	data Customer { attribute attempts type customer.attempt_count }
//
// The point of the fixture is that the alias is the type the attribute
// declares. A consumer that reads the declared type alone sees
// "customer.attempt_count" and cannot tell it is a number.
func aliasWorld() ir.World {
	world := contractWorld()
	sales := world.Semantics[0]
	sales.Types = append(sales.Types,
		semantic.Type{ID: "std.integer", Symbol: "integer", Kind: semantic.TypePrimitive},
		semantic.Type{ID: "customer.attempt_count", Symbol: "attemptCount", Kind: semantic.TypeAlias, Underlying: "std.integer"},
	)
	sales.Data[0].Attributes = append(sales.Data[0].Attributes, semantic.Attribute{
		ID:       "sales.customer.attempts",
		Symbol:   "attempts",
		TypeRef:  "customer.attempt_count",
		Required: true,
	})
	world.Semantics[0] = sales
	// The persistence mapping must store the alias-typed attribute, or the
	// surface would never derive an input for it.
	world.Persistence[0].Columns = append(world.Persistence[0].Columns, persistence.ColumnMapping{
		Attribute:   "sales.customer.attempts",
		Column:      "attempts",
		Storage:     persistence.StorageInt64,
		Nullability: persistence.Required,
	})
	return world
}

// TestEveryChannelReadsTheSameTypeDefinition is the observation this slice
// exists for: ONE declared type must mean the same thing to the screen, to the
// API and to a spoken channel.
//
// The expectations are written from the TYPE DEFINITION, not from the
// implementation: an alias of std.integer is a number, so the screen must
// offer a number input, the API must publish the digits of an integer, and the spoken
// channel must refuse a non-number.
func TestEveryChannelReadsTheSameTypeDefinition(t *testing.T) {
	world := aliasWorld()
	app := core.CanonicalID("app")
	operation := core.CanonicalID("app.create.sales.customer")

	// The screen: an alias of std.integer is a number input, not a free-text
	// box.
	form, err := BuildOperationForm(world, app, operation)
	if err != nil {
		t.Fatalf("build the form: %v", err)
	}
	attempts := formField(t, form, "attempts")
	if attempts.Control != "number" {
		t.Errorf("the screen renders the integer alias %s as %q, want number", attempts.Type, attempts.Control)
	}

	// The API: the same alias publishes an integer's digits, not an unresolved string.
	// The API is the projection that already resolved aliases; it is asserted
	// here so the three entries are pinned to ONE world.
	api, err := BuildOperationAPI(world, app, operation)
	if err != nil {
		t.Fatalf("build the API projection: %v", err)
	}
	if !apiPublishesInteger(t, api, "attempts") {
		t.Errorf("the API did not publish the integer alias %s as an integer", "attempts")
	}

	// The spoken channel: the same alias refuses a non-number.
	channel, err := BuildDialogueChannel(world, app, operation)
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	slot := dialogueSlot(t, channel, "attempts")
	if binding, err := BuildDialogueBinding(channel, slot.Name, "forty"); err != nil {
		t.Fatalf("bind: %v", err)
	} else if binding.Accepted {
		t.Errorf("a spoken non-number was accepted for the integer alias %s", slot.Type)
	}
	if binding, err := BuildDialogueBinding(channel, slot.Name, "3"); err != nil {
		t.Fatalf("bind: %v", err)
	} else if !binding.Accepted {
		t.Errorf("a spoken number was refused for the integer alias %s: %s", slot.Type, binding.Reason)
	}
}

// TestTheDeclaredTypeStaysTheDeclaredType pins what the commonization must NOT
// do: the alias is the meaning the Workspace wrote, so no channel may replace
// the declared type with the primitive it resolves to. The resolution is an
// additional reading of the same definition, not a retype.
func TestTheDeclaredTypeStaysTheDeclaredType(t *testing.T) {
	world := aliasWorld()
	app := core.CanonicalID("app")
	operation := core.CanonicalID("app.create.sales.customer")

	form, err := BuildOperationForm(world, app, operation)
	if err != nil {
		t.Fatalf("build the form: %v", err)
	}
	if got := formField(t, form, "attempts").Type; got != "customer.attempt_count" {
		t.Fatalf("the form retyped the declared alias to %q", got)
	}

	channel, err := BuildDialogueChannel(world, app, operation)
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	if got := dialogueSlot(t, channel, "attempts").Type; got != "customer.attempt_count" {
		t.Fatalf("the dialogue channel retyped the declared alias to %q", got)
	}
}

func formField(t *testing.T, form OperationForm, name string) FormField {
	t.Helper()
	for _, field := range form.Fields {
		if string(field.Name) == name {
			return field
		}
	}
	t.Fatalf("the form lost the %s field: %+v", name, form.Fields)
	return FormField{}
}

func dialogueSlot(t *testing.T, channel DialogueChannel, name string) DialogueSlot {
	t.Helper()
	for _, slot := range channel.Slots {
		if slot.Name == name {
			return slot
		}
	}
	t.Fatalf("the dialogue channel lost the %s slot: %+v", name, channel.Slots)
	return DialogueSlot{}
}

// apiPublishesInteger reads the request schema of the API projection and
// reports whether the named property carries the integer JSON type.
func apiPublishesInteger(t *testing.T, api OperationAPI, property string) bool {
	t.Helper()
	properties := schemaProperties(t, api, api.Operation+"Input")
	schema, ok := properties[property]
	if !ok {
		t.Fatalf("the API request schema has no %s property: %v", property, properties)
	}
	return jsonTypeOf(schema) == "string" && patternOf(schema) == `^([+-]?[0-9]+)$`
}

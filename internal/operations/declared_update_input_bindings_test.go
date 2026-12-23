package operations

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

func updateInputBindingWorld(capInputs []semantic.Parameter, bindings []application.CommandInputBinding) ir.World {
	world := outcomeNamedActionMixedWorld()
	for i := range world.Semantics[0].Capabilities {
		if world.Semantics[0].Capabilities[i].ID == "sales.order.approve" {
			world.Semantics[0].Capabilities[i].Inputs = capInputs
		}
	}
	for i := range world.Applications[0].Patterns {
		pattern := &world.Applications[0].Patterns[i]
		if pattern.ID != "order_entry.approve_order" || pattern.Interaction == nil {
			continue
		}
		for j := range pattern.Interaction.Commands {
			if pattern.Interaction.Commands[j].Capability == "sales.order.approve" {
				pattern.Interaction.Commands[j].Inputs = bindings
			}
		}
	}
	return world
}

func alignedUpdateInputBindingWorld() ir.World {
	return updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "status", Type: "sales.order_status"},
			{Name: "memo", Type: "std.text"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "status", Attribute: "sales.order.status"},
			{Name: "memo", Attribute: "sales.order.memo"},
		},
	)
}

// TestDeclaredUpdateRefusesInputNameBoundToDifferentAttribute fixes the
// measured projection defect: a Capability input named like one request field
// was bound to another attribute, so the Host wrote that other attribute (and
// checked its expected value). The names and attributes must be one identity.
func TestDeclaredUpdateRefusesInputNameBoundToDifferentAttribute(t *testing.T) {
	world := alignedUpdateInputBindingWorld()
	if _, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order"); err != nil {
		t.Fatalf("aligned input bindings must derive: %v", err)
	}
	for i := range world.Applications[0].Patterns {
		pattern := &world.Applications[0].Patterns[i]
		if pattern.ID != "order_entry.approve_order" || pattern.Interaction == nil {
			continue
		}
		for j := range pattern.Interaction.Commands {
			if pattern.Interaction.Commands[j].Capability == "sales.order.approve" {
				for k := range pattern.Interaction.Commands[j].Inputs {
					if pattern.Interaction.Commands[j].Inputs[k].Name == "memo" {
						pattern.Interaction.Commands[j].Inputs[k].Attribute = "sales.order.status"
					}
				}
			}
		}
	}
	_, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
	if err == nil ||
		!strings.Contains(err.Error(), "input memo is bound to attribute sales.order.status") ||
		!strings.Contains(err.Error(), "request field named memo is attribute sales.order.memo") {
		t.Fatalf("misbound Capability input was not refused with names: %v", err)
	}
}

// TestDeclaredUpdateRefusesWriteScopeFieldWithoutCapabilityInput fixes the
// other half: a client-mutable request field that no Capability input names was
// accepted and silently discarded. The declaration must be refused so the
// route cannot advertise a write its Command cannot make.
func TestDeclaredUpdateRefusesWriteScopeFieldWithoutCapabilityInput(t *testing.T) {
	world := updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "status", Type: "sales.order_status"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "status", Attribute: "sales.order.status"},
		},
	)
	_, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
	if err == nil || !strings.Contains(err.Error(), "declared update field memo is not an input of Capability sales.order.approve") {
		t.Fatalf("write-scope field without a Capability input was not refused: %v", err)
	}
}

// TestDeclaredUpdateRefusesCapabilityInputOutsideItsRequestFields fixes the
// name half of the same rule: a Capability input that is neither a Key nor a
// client-mutable field can never be supplied by the generated request.
func TestDeclaredUpdateRefusesCapabilityInputOutsideItsRequestFields(t *testing.T) {
	world := alignedUpdateInputBindingWorld()
	for i := range world.Semantics[0].Capabilities {
		if world.Semantics[0].Capabilities[i].ID == "sales.order.approve" {
			world.Semantics[0].Capabilities[i].Inputs = append(world.Semantics[0].Capabilities[i].Inputs,
				semantic.Parameter{Name: "extra", Type: "std.text"})
		}
	}
	for i := range world.Applications[0].Patterns {
		pattern := &world.Applications[0].Patterns[i]
		if pattern.ID != "order_entry.approve_order" || pattern.Interaction == nil {
			continue
		}
		for j := range pattern.Interaction.Commands {
			if pattern.Interaction.Commands[j].Capability == "sales.order.approve" {
				pattern.Interaction.Commands[j].Inputs = append(pattern.Interaction.Commands[j].Inputs,
					application.CommandInputBinding{Name: "extra", Attribute: "sales.order.status"})
			}
		}
	}
	_, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
	if err == nil || !strings.Contains(err.Error(), "Capability sales.order.approve input extra is not a Key or client-mutable field") {
		t.Fatalf("Capability input outside the request fields was not refused: %v", err)
	}
}

// The Command runs the record Pattern, so its binding decides the column that
// is written even when the http-api Pattern states the right one.
func TestDeclaredUpdateRefusesAMisboundRecordPatternBehindACorrectRoute(t *testing.T) {
	for _, tc := range []struct{ memo, refusal string }{
		{memo: "sales.order.memo"},
		{memo: "sales.order.status", refusal: "input memo is bound to attribute sales.order.status"},
	} {
		world := alignedUpdateInputBindingWorld()
		changed := 0
		for i := range world.Applications[0].Patterns {
			pattern := &world.Applications[0].Patterns[i]
			if pattern.Kind != application.PatternRecord || pattern.Interaction == nil {
				continue
			}
			for j := range pattern.Interaction.Commands {
				if pattern.Interaction.Commands[j].Capability == "sales.order.approve" {
					pattern.Interaction.Commands[j].Inputs = []application.CommandInputBinding{
						{Name: "order_id", Attribute: "sales.order.order_id"},
						{Name: "status", Attribute: "sales.order.status"},
						{Name: "memo", Attribute: core.CanonicalID(tc.memo)},
					}
					changed++
				}
			}
		}
		if changed != 1 {
			t.Fatalf("changed %d record Patterns, want 1", changed)
		}
		_, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
		if tc.refusal == "" && err != nil {
			t.Fatalf("a correctly bound record Pattern must derive: %v", err)
		}
		if tc.refusal != "" && (err == nil || !strings.Contains(err.Error(), tc.refusal)) {
			t.Fatalf("a misbound record Pattern was not refused: %v", err)
		}
	}
}

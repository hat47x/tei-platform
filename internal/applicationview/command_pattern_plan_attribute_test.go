package applicationview

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// A command pattern's plan names the attribute each parameter binds.
//
// The parameter's name alone is not enough: a check that speaks about the
// attribute (a value domain, for instance) looks the attribute up, and an empty
// attribute makes that lookup miss and the check silently pass. The
// record-pattern path already resolved the binding; the command-pattern path
// did not, so `status` bound to `orders.order.status` arrived with no attribute
// and an out-of-domain value was accepted on every route.
func TestACommandPatternPlanNamesTheBoundAttribute(t *testing.T) {
	world := ir.World{
		Applications: []application.Application{{
			ID:           "orders",
			SemanticUses: []core.CanonicalID{"orders"},
			Patterns: []application.Pattern{{
				ID:         "orders.order_create",
				Kind:       application.PatternCommand,
				Data:       "orders.order",
				Query:      "orders.order_create",
				Capability: "orders.order.create",
				Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
					Capability: "orders.order.create",
					Inputs: []application.CommandInputBinding{
						{Name: "orderId", Attribute: "orders.order.order_id"},
						{Name: "status", Attribute: "orders.order.status"},
					},
				}}},
			}},
		}},
		Semantics: []semantic.Namespace{{
			ID: "orders",
			Data: []semantic.Data{{
				ID: "orders.order",
				Attributes: []semantic.Attribute{
					{ID: "orders.order.order_id", Symbol: "orderId", TypeRef: "std.identifier", Required: true},
					{ID: "orders.order.status", Symbol: "status", TypeRef: "std.identifier", Required: true},
				},
			}},
			Capabilities: []semantic.Capability{{
				ID: "orders.order.create",
				Inputs: []semantic.Parameter{
					{Name: "orderId", Type: "std.identifier"},
					{Name: "status", Type: "std.identifier"},
				},
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "orders.order"},
			}},
		}},
	}
	plan, err := BuildCommandPlan(world, "orders", "orders.order_create", "orders.order.create",
		map[string]string{"orderId": "1", "status": "open"})
	if err != nil {
		t.Fatalf("build the plan: %v", err)
	}
	if len(plan.Inputs) != 2 {
		t.Fatalf("inputs=%+v", plan.Inputs)
	}
	want := map[string]core.CanonicalID{
		"orderId": "orders.order.order_id",
		"status":  "orders.order.status",
	}
	for _, input := range plan.Inputs {
		if input.Attribute != want[input.Name] {
			t.Errorf("input %s attribute=%q, want %q", input.Name, input.Attribute, want[input.Name])
		}
	}
}

// A parameter the pattern does not bind reports no attribute, rather than a
// guess: the plan must not invent a binding the declaration never stated.
func TestACommandPatternPlanLeavesAnUnboundParameterWithoutAnAttribute(t *testing.T) {
	world := ir.World{
		Applications: []application.Application{{
			ID: "orders",
			Patterns: []application.Pattern{{
				ID:         "orders.order_create",
				Kind:       application.PatternCommand,
				Capability: "orders.order.create",
				Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
					Capability: "orders.order.create",
					Inputs: []application.CommandInputBinding{
						{Name: "orderId", Attribute: "orders.order.order_id"},
					},
				}}},
			}},
		}},
		Semantics: []semantic.Namespace{{
			ID: "orders",
			Data: []semantic.Data{{
				ID:         "orders.order",
				Attributes: []semantic.Attribute{{ID: "orders.order.order_id", Symbol: "orderId", TypeRef: "std.identifier"}},
			}},
			Capabilities: []semantic.Capability{{
				ID:     "orders.order.create",
				Inputs: []semantic.Parameter{{Name: "orderId", Type: "std.identifier"}, {Name: "note", Type: "std.identifier"}},
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "orders.order"},
			}},
		}},
	}
	plan, err := BuildCommandPlan(world, "orders", "orders.order_create", "orders.order.create",
		map[string]string{"orderId": "1", "note": "x"})
	if err != nil {
		t.Fatalf("build the plan: %v", err)
	}
	for _, input := range plan.Inputs {
		if input.Name == "note" && input.Attribute != "" {
			t.Fatalf("unbound parameter note carried attribute %q", input.Attribute)
		}
	}
}

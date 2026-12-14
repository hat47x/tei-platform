package validation

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/permission"
	"tei/internal/semantic"
)

// u13BindingWorld builds a world with one command pattern whose interaction
// declares an http-api binding, and one environment that declares the secret the
// binding names.
func u13BindingWorld() ir.World {
	w := validApplicationPatternWorld()
	w.Semantics[0].Capabilities = []semantic.Capability{{
		ID:     "sales.accept_order",
		Symbol: "accept_order",
		Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
	}}
	w.Applications[0].Patterns = append(w.Applications[0].Patterns,
		application.Pattern{
			ID:         "order_entry.accept_order",
			Kind:       application.PatternCommand,
			Capability: "sales.accept_order",
			Interaction: &application.Interaction{
				Commands: []application.InteractionCommand{{
					Capability: "sales.accept_order",
					Bindings: []application.InteractionBinding{{
						Entry:      "http-api",
						Route:      "/orders/{order_id}/accept",
						Method:     "post",
						BodyFormat: "json",
						SecretRef:  "accept-credential",
					}},
				}},
			},
		},
	)
	w.Environments = []environment.Environment{{
		ID: "production",
		ResourceBindings: []environment.ResourceBinding{{
			Kind:       permission.KindSecret,
			Scope:      "accept-credential",
			ResourceID: "production.sales_core.accept_credential",
		}},
	}}
	return w
}

func u13Binding(w *ir.World) *application.InteractionBinding {
	for i := range w.Applications[0].Patterns {
		pattern := &w.Applications[0].Patterns[i]
		if pattern.ID == "order_entry.accept_order" {
			return &pattern.Interaction.Commands[0].Bindings[0]
		}
	}
	return nil
}

func TestValidateCommandPatternAcceptsAWellFormedBinding(t *testing.T) {
	w := u13BindingWorld()
	diagnostics := validateApplicationPatterns(w)
	for _, code := range []string{
		"APPLICATION_PATTERN_INTERACTION_BINDING_ENTRY",
		"APPLICATION_PATTERN_INTERACTION_BINDING_ROUTE",
		"APPLICATION_PATTERN_INTERACTION_COMMAND_CAPABILITY_MISMATCH",
		"UNKNOWN_APPLICATION_PATTERN_INTERACTION_BINDING_SECRET",
		"APPLICATION_PATTERN_INTERACTION_BINDING_ROUTE_DUPLICATE",
		"APPLICATION_PATTERN_INTERACTION_NOT_ALLOWED",
	} {
		if diagnosticByCode(diagnostics, code) != nil {
			t.Fatalf("a well-formed binding produced %s: %#v", code, diagnostics)
		}
	}
}

func TestValidateCommandPatternRejectsAnEntryWithoutATransport(t *testing.T) {
	w := u13BindingWorld()
	u13Binding(&w).Entry = "cli"
	if diagnosticByCode(validateApplicationPatterns(w), "APPLICATION_PATTERN_INTERACTION_BINDING_ENTRY") == nil {
		t.Fatal("a binding on an entry without a transport was accepted")
	}
}

func TestValidateCommandPatternRejectsARouteWithoutTheSlash(t *testing.T) {
	w := u13BindingWorld()
	u13Binding(&w).Route = "orders/accept"
	if diagnosticByCode(validateApplicationPatterns(w), "APPLICATION_PATTERN_INTERACTION_BINDING_ROUTE") == nil {
		t.Fatal("a route that does not start with / was accepted")
	}
}

func TestValidateCommandPatternRejectsAnotherCapability(t *testing.T) {
	w := u13BindingWorld()
	w.Applications[0].Patterns[1].Interaction.Commands[0].Capability = "sales.other_operation"
	if diagnosticByCode(validateApplicationPatterns(w), "APPLICATION_PATTERN_INTERACTION_COMMAND_CAPABILITY_MISMATCH") == nil {
		t.Fatal("an interaction command naming another capability was accepted")
	}
}

func TestValidateCommandPatternRejectsAnUnknownSecret(t *testing.T) {
	w := u13BindingWorld()
	u13Binding(&w).SecretRef = "missing-credential"
	if diagnosticByCode(validateApplicationPatterns(w), "UNKNOWN_APPLICATION_PATTERN_INTERACTION_BINDING_SECRET") == nil {
		t.Fatal("a binding whose secret no environment declares was accepted")
	}
}

func TestValidateCommandPatternAcceptsABindingWithoutASecret(t *testing.T) {
	// An operation can be public: the secret is optional, and its absence is not
	// an omission the validation needs to name.
	w := u13BindingWorld()
	u13Binding(&w).SecretRef = ""
	for _, d := range validateApplicationPatterns(w) {
		if d.Code == "UNKNOWN_APPLICATION_PATTERN_INTERACTION_BINDING_SECRET" {
			t.Fatalf("a public operation was refused: %#v", d)
		}
	}
}

func TestValidateCommandPatternRejectsADuplicateRoute(t *testing.T) {
	w := u13BindingWorld()
	// A second command pattern in the same application binds the same route and
	// method, so both would look published at one address.
	w.Applications[0].Patterns = append(w.Applications[0].Patterns,
		application.Pattern{
			ID:         "order_entry.accept_order_again",
			Kind:       application.PatternCommand,
			Capability: "sales.accept_order",
			Interaction: &application.Interaction{
				Commands: []application.InteractionCommand{{
					Capability: "sales.accept_order",
					Bindings: []application.InteractionBinding{{
						Entry:  "http-api",
						Route:  "/orders/{order_id}/accept",
						Method: "post",
					}},
				}},
			},
		},
	)
	if diagnosticByCode(validateApplicationPatterns(w), "APPLICATION_PATTERN_INTERACTION_BINDING_ROUTE_DUPLICATE") == nil {
		t.Fatal("two commands claiming one route were accepted")
	}
}

func TestValidateCommandPatternStillRefusesScreenInteraction(t *testing.T) {
	w := u13BindingWorld()
	w.Applications[0].Patterns[1].Interaction.Items = []application.InteractionItem{
		{Attribute: "sales.order.order_id"},
	}
	if diagnosticByCode(validateApplicationPatterns(w), "APPLICATION_PATTERN_INTERACTION_NOT_ALLOWED") == nil {
		t.Fatal("items in a command pattern's interaction were accepted")
	}
}

func TestValidateRecordPatternStillAcceptsItsScreens(t *testing.T) {
	// The relaxation is scoped to command patterns: a record pattern's screen
	// interaction keeps validating as before.
	w := applicationPatternInteractionWorld()
	if diagnostics := validateApplicationPatterns(w); len(diagnostics) != 0 {
		t.Fatalf("record interaction was refused: %#v", diagnostics)
	}
	_ = core.CanonicalID("unused")
}

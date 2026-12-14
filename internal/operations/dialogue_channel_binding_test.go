package operations

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/ir"
)

// The dialogue channel's http-api projection follows the declared binding (U13
// candidate A). Bound: the projection carries the route and method, the same
// values `tei operation-api` publishes in paths. Unbound: the reason keeps
// saying the route and method are not derived, and the fields stay absent.

func u13DialogueWorld() ir.World {
	w := contractWorld()
	w.Applications[0].Patterns = append(w.Applications[0].Patterns,
		application.Pattern{
			ID:         "app.register_customer_pattern",
			Kind:       application.PatternCommand,
			Capability: "sales.customer.register",
			Interaction: &application.Interaction{
				Commands: []application.InteractionCommand{{
					Capability: "sales.customer.register",
					Bindings: []application.InteractionBinding{{
						Entry:      "http-api",
						Route:      "/customers",
						Method:     "post",
						BodyFormat: "json",
					}},
				}},
			},
		},
	)
	return w
}

func httpProjection(t *testing.T, w ir.World) ChannelProjection {
	t.Helper()
	channel, err := BuildDialogueChannel(w, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("BuildDialogueChannel: %v", err)
	}
	for _, p := range channel.Projections {
		if p.Channel == "http-api" {
			return p
		}
	}
	t.Fatal("http-api projection missing")
	return ChannelProjection{}
}

func TestDialogueChannelCarriesTheDeclaredRoute(t *testing.T) {
	w := u13DialogueWorld()
	p := httpProjection(t, w)
	if p.Route != "/customers" || p.Method != "post" {
		t.Fatalf("route=%q method=%q", p.Route, p.Method)
	}
	if !strings.Contains(p.Reason, "binding the interaction command declares") {
		t.Fatalf("reason=%q, want the declaration named", p.Reason)
	}
	// The same address `tei operation-api` publishes.
	api, err := BuildOperationAPI(w, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("BuildOperationAPI: %v", err)
	}
	item, ok := api.Paths["/customers"]
	if !ok {
		t.Fatalf("operation-api paths=%#v", api.Paths)
	}
	if _, ok := item["post"]; !ok {
		t.Fatalf("operation-api method missing: %#v", item)
	}
}

func TestDialogueChannelKeepsTheGapWhenUnbound(t *testing.T) {
	p := httpProjection(t, contractWorld())
	if p.Route != "" || p.Method != "" {
		t.Fatalf("route=%q method=%q, want absent", p.Route, p.Method)
	}
	if !strings.Contains(p.Reason, "the route and method are not") {
		t.Fatalf("reason=%q, want the not-derived statement", p.Reason)
	}
}

func TestDialogueChannelIgnoresANonHTTPBinding(t *testing.T) {
	w := u13DialogueWorld()
	for i := range w.Applications[0].Patterns {
		pattern := &w.Applications[0].Patterns[i]
		if pattern.ID == "app.register_customer_pattern" {
			pattern.Interaction.Commands[0].Bindings[0].Entry = "cli"
		}
	}
	p := httpProjection(t, w)
	if p.Route != "" || p.Method != "" {
		t.Fatalf("route=%q method=%q, want absent for a non-http binding", p.Route, p.Method)
	}
	if !strings.Contains(p.Reason, "the route and method are not") {
		t.Fatalf("reason=%q, want the not-derived statement", p.Reason)
	}
}

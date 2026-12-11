package operations

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/ir"
)

// The application document must say the same thing about a route as the
// operation entries do. Measured disagreement before this fix: one operation's
// entry carried binding=http-api while the document's own paths stayed {}.

func u13AppWorld() ir.World {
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

func TestApplicationAPIAggregatesTheDerivedPaths(t *testing.T) {
	doc, err := BuildApplicationAPI(u13AppWorld(), "app")
	if err != nil {
		t.Fatalf("BuildApplicationAPI: %v", err)
	}
	if len(doc.Paths) != 1 {
		t.Fatalf("paths=%#v, want one route", doc.Paths)
	}
	item, ok := doc.Paths["/customers"]
	if !ok {
		t.Fatalf("route /customers missing: %#v", doc.Paths)
	}
	if _, ok := item["post"]; !ok {
		t.Fatalf("method post missing: %#v", item)
	}
	// The entry and the paths agree on the binding.
	for _, entry := range doc.Operations {
		if entry.Operation == "app.create.sales.customer" && entry.Transport.Binding != "http-api" {
			t.Fatalf("entry says %q while paths carries the route", entry.Transport.Binding)
		}
	}
}

func TestApplicationAPIRefusesTwoOperationsOnOneRoute(t *testing.T) {
	// A second capability with the same effect competes for the update binding;
	// the index keeps the smaller ID, so a second route needs a second pattern
	// over a second data. Instead, simulate the collision directly by building
	// the document twice: the refusal is what matters, not how the World made it.
	w2 := u13AppWorld()
	w2.Applications[0].Patterns = append(w2.Applications[0].Patterns,
		application.Pattern{
			ID:         "app.register_customer_pattern_again",
			Kind:       application.PatternCommand,
			Capability: "sales.customer.rename",
			Interaction: &application.Interaction{
				Commands: []application.InteractionCommand{{
					Capability: "sales.customer.rename",
					Bindings: []application.InteractionBinding{{
						Entry:  "http-api",
						Route:  "/customers",
						Method: "post",
					}},
				}},
			},
		},
	)
	_, err := BuildApplicationAPI(w2, "app")
	if err == nil {
		t.Fatal("two operations claiming one route were accepted")
	}
	if !strings.Contains(err.Error(), "cannot hold both") {
		t.Fatalf("error does not name the collision: %v", err)
	}
}

func TestApplicationAPIKeepsEmptyPathsWhenNothingIsBound(t *testing.T) {
	doc, err := BuildApplicationAPI(contractWorld(), "app")
	if err != nil {
		t.Fatalf("BuildApplicationAPI: %v", err)
	}
	if len(doc.Paths) != 0 {
		t.Fatalf("paths=%#v, want empty", doc.Paths)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"paths":{}`) {
		t.Fatalf("empty paths did not marshal as {}: %s", raw)
	}
}

package validation

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/ir"
)

// Two commands in one application bind "/orders/{id}/accept" and
// "/orders/{order_id}/accept". A literal comparison saw two routes; a router
// sees one address. The comparison now uses the route's shape.

func routeShapeWorld(routeA, routeB, methodA, methodB string) ir.World {
	w := validApplicationPatternWorld()
	w.Applications[0].Patterns = append(w.Applications[0].Patterns,
		application.Pattern{
			ID:         "order_entry.accept_a",
			Kind:       application.PatternCommand,
			Capability: "sales.accept_order",
			Interaction: &application.Interaction{
				Commands: []application.InteractionCommand{{
					Capability: "sales.accept_order",
					Bindings: []application.InteractionBinding{{
						Entry: "http-api", Route: routeA, Method: methodA,
					}},
				}},
			},
		},
		application.Pattern{
			ID:         "order_entry.accept_b",
			Kind:       application.PatternCommand,
			Capability: "sales.accept_order",
			Interaction: &application.Interaction{
				Commands: []application.InteractionCommand{{
					Capability: "sales.accept_order",
					Bindings: []application.InteractionBinding{{
						Entry: "http-api", Route: routeB, Method: methodB,
					}},
				}},
			},
		},
	)
	return w
}

func TestRouteShapeIgnoresParameterNames(t *testing.T) {
	// Same shape, same verb, different parameter name: one address.
	w := routeShapeWorld("/orders/{id}/accept", "/orders/{order_id}/accept", "post", "post")
	d := diagnosticByCode(validateApplicationPatterns(w), "APPLICATION_PATTERN_INTERACTION_BINDING_ROUTE_DUPLICATE")
	if d == nil {
		t.Fatal("two spellings of one address were accepted")
	}
	// The message names both spellings, so an author sees why they collide.
	if !strings.Contains(d.Message, "{id}") || !strings.Contains(d.Message, "{order_id}") {
		t.Fatalf("the message does not name both spellings: %s", d.Message)
	}
}

func TestRouteShapeKeepsDifferentShapesApart(t *testing.T) {
	cases := []struct{ name, a, b, methodA, methodB string }{
		{"different segments", "/orders/{id}/accept", "/orders/{id}/reject", "post", "post"},
		{"different method", "/orders/{id}/accept", "/orders/{order_id}/accept", "post", "put"},
		{"literal versus template", "/orders/latest", "/orders/{id}", "get", "get"},
		{"template count differs", "/a/{x}", "/a/{x}/{y}", "post", "post"},
		{"unbalanced brace", "/orders/{id/accept", "/orders/{id}/accept", "post", "post"},
	}
	// The last case is a literal `{` the author did not close: it is NOT the
	// same shape as a closed template, so it stays a different route.
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := routeShapeWorld(c.a, c.b, c.methodA, c.methodB)
			if d := diagnosticByCode(validateApplicationPatterns(w), "APPLICATION_PATTERN_INTERACTION_BINDING_ROUTE_DUPLICATE"); d != nil {
				t.Fatalf("%q and %q were reported as one address: %s", c.a, c.b, d.Message)
			}
		})
	}
}

func TestRouteShapeStillRejectsIdenticalRoutes(t *testing.T) {
	w := routeShapeWorld("/orders/{id}/accept", "/orders/{id}/accept", "post", "post")
	if diagnosticByCode(validateApplicationPatterns(w), "APPLICATION_PATTERN_INTERACTION_BINDING_ROUTE_DUPLICATE") == nil {
		t.Fatal("an identical route was accepted")
	}
}

// The published document keeps the author's spelling: normalization is for
// comparison only.
func TestRouteNormalizationDoesNotRewriteThePublishedPath(t *testing.T) {
	if got := routeComparisonShape("/orders/{id}/accept"); got == "/orders/{id}/accept" {
		t.Fatal("the comparison shape equals the declared text, so names are not normalized")
	}
	if strings.Contains(routeComparisonShape("/orders/{id}/accept"), "{") {
		t.Fatal("a template segment survived in the comparison shape")
	}
	// A route with no template is its own shape.
	if got := routeComparisonShape("/orders/accept"); got != "/orders/accept" {
		t.Fatalf("a literal route changed shape: %q", got)
	}
}

// Two template segments in the same positions are one shape: only the names
// differ, so the addresses are the same and the collision is refused.
func TestRouteShapeCollidesOnMultipleParameters(t *testing.T) {
	w := routeShapeWorld("/a/{x}/b/{y}", "/a/{p}/b/{q}", "post", "post")
	d := diagnosticByCode(validateApplicationPatterns(w), "APPLICATION_PATTERN_INTERACTION_BINDING_ROUTE_DUPLICATE")
	if d == nil {
		t.Fatal("two spellings of one two-parameter address were accepted")
	}
	if !strings.Contains(d.Message, "{x}") || !strings.Contains(d.Message, "{p}") {
		t.Fatalf("the message does not name both spellings: %s", d.Message)
	}
}

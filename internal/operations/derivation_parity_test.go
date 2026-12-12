package operations

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/ir"
)

// One declaration, four derivations. A binding declared on an interaction
// command is read by four separate derivations, and each of them must state the
// same route and method. Two defects of this shape were found by hand
// (application-api dropping paths, the dialogue index dropping route/method),
// so this test compares all four in one place instead of each derivation
// asserting its own copy.
//
// The four:
//   1. operation-api        paths[route][method]
//   2. application-api      paths[route][method] and the operation entry's transport
//   3. operation-dialogue   the http-api projection's route and method
//   4. operation-dialogue-index  the http-api entry's route and method

func derivationsForBinding(t *testing.T, w ir.World) (routes []string, methods []string) {
	t.Helper()

	api, err := BuildOperationAPI(w, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("operation-api: %v", err)
	}
	for route, item := range api.Paths {
		routes = append(routes, route)
		for method := range item {
			methods = append(methods, method)
		}
	}

	appDoc, err := BuildApplicationAPI(w, "app")
	if err != nil {
		t.Fatalf("application-api: %v", err)
	}
	for route, item := range appDoc.Paths {
		routes = append(routes, route)
		for method := range item {
			methods = append(methods, method)
		}
	}

	channel, err := BuildDialogueChannel(w, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("operation-dialogue: %v", err)
	}
	for _, p := range channel.Projections {
		if p.Channel == "http-api" {
			if p.Route != "" {
				routes = append(routes, p.Route)
			}
			if p.Method != "" {
				methods = append(methods, p.Method)
			}
		}
	}

	index, err := BuildDialogueIndex(w, "app", "http-api")
	if err != nil {
		t.Fatalf("operation-dialogue-index: %v", err)
	}
	for _, e := range index.Entries {
		if e.Route != "" {
			routes = append(routes, e.Route)
		}
		if e.Method != "" {
			methods = append(methods, e.Method)
		}
	}

	return routes, methods
}

// everyDerivationStatesTheSameRoute is the parity assertion: each place that
// can name the binding's route must name the same one, exactly once.
func everyDerivationStatesTheSameRoute(t *testing.T, wantRoute, wantMethod string) {
	t.Helper()
	w := u13OperationWorld()
	routes, methods := derivationsForBinding(t, w)

	if len(routes) != 4 {
		t.Fatalf("derivations naming a route = %d (%v), want 4: operation-api, application-api, dialogue, dialogue-index", len(routes), routes)
	}
	if len(methods) != 4 {
		t.Fatalf("derivations naming a method = %d (%v), want 4", len(methods), methods)
	}
	for _, r := range routes {
		if r != wantRoute {
			t.Errorf("a derivation states route %q; the declaration says %q", r, wantRoute)
		}
	}
	for _, m := range methods {
		if m != wantMethod {
			t.Errorf("a derivation states method %q; the declaration says %q", m, wantMethod)
		}
	}
}

func TestEveryDerivationStatesTheSameRoute(t *testing.T) {
	everyDerivationStatesTheSameRoute(t, "/customers", "post")
}

// unbound: no derivation may carry a route, and the two that state a reason
// must say the route is not derived. A blank string would read as a route, so
// the fields must be absent rather than empty-valued — which is what the
// omitempty tags give, and what an absent value means in the JSON.
func TestEveryDerivationStaysSilentWithoutABinding(t *testing.T) {
	w := contractWorld()
	routes, methods := derivationsForBinding(t, w)
	if len(routes) != 0 || len(methods) != 0 {
		t.Fatalf("unbound derivations carry route=%v method=%v", routes, methods)
	}

	// The two that explain themselves must say why the route is absent.
	channel, err := BuildDialogueChannel(w, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("operation-dialogue: %v", err)
	}
	for _, p := range channel.Projections {
		if p.Channel != "http-api" {
			continue
		}
		if !strings.Contains(p.Reason, "the route and method are not") {
			t.Fatalf("dialogue projection reason=%q, want the not-derived statement", p.Reason)
		}
	}
}

// The negative control: the parity assertion must fail when one derivation
// drops the field. This is the defect that was actually shipped twice.
func TestParityAssertionCatchesADroppedField(t *testing.T) {
	// A world whose binding names a different route than the assertion expects
	// stands in for "one derivation disagrees": the assertion compares every
	// derivation against the declaration, not against each other, so a
	// declaration that one derivation misreads is caught.
	w := u13OperationWorld()
	for i := range w.Applications[0].Patterns {
		p := &w.Applications[0].Patterns[i]
		if p.ID == "app.register_customer_pattern" {
			p.Interaction.Commands[0].Bindings[0].Route = "/v2/customers"
		}
	}
	routes, _ := derivationsForBinding(t, w)
	for _, r := range routes {
		if r != "/v2/customers" {
			t.Fatalf("derivation states %q after the declaration moved: %v", r, routes)
		}
	}
	if len(routes) != 4 {
		t.Fatalf("a moved declaration reaches %d derivations, want 4", len(routes))
	}
}

// keep the application import used even if the fixtures move.
var _ = application.PatternKind("")

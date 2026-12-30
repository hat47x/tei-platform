package operations

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/ir"
)

// A command pattern whose interaction declares an http-api binding: the
// per-operation document derives its paths from it (U13 candidate A).

// u13OperationWorld is contractWorld plus the command pattern that binds an
// http-api route to the capability the create operation drives.
func u13OperationWorld() ir.World {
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
						SecretRef:  "accept-credential",
					}},
				}},
			},
		},
	)
	return w
}

func TestOperationAPIDerivesPathsFromABinding(t *testing.T) {
	world := u13OperationWorld()
	api, err := BuildOperationAPI(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("BuildOperationAPI: %v", err)
	}
	if len(api.Paths) != 1 {
		t.Fatalf("paths=%#v, want one route", api.Paths)
	}
	item, ok := api.Paths["/customers"]
	if !ok {
		t.Fatalf("route /customers missing: %#v", api.Paths)
	}
	method, ok := item["post"]
	if !ok {
		t.Fatalf("method post missing: %#v", item)
	}
	if method.OperationID != "app.create.sales.customer" {
		t.Fatalf("operationId=%q", method.OperationID)
	}
	if api.XTeiTransport.Binding != "http-api" {
		t.Fatalf("binding=%q, want http-api", api.XTeiTransport.Binding)
	}
	if api.XTeiTransport.Security != "accept-credential" {
		t.Fatalf("security=%q, want the secret name", api.XTeiTransport.Security)
	}
}

func TestOperationAPIStaysNotDerivedWithoutABinding(t *testing.T) {
	world := contractWorld()
	api, err := BuildOperationAPI(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("BuildOperationAPI: %v", err)
	}
	if api.XTeiTransport.Binding != "not-derived" {
		t.Fatalf("binding=%q, want not-derived", api.XTeiTransport.Binding)
	}
	// The JSON still says `{}`, not `null`.
	raw, err := json.Marshal(api)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"paths":{}`) {
		t.Fatalf("empty paths did not marshal as {}: %s", raw)
	}
}

// Two declared routes leave the transport not derived too, so the reason must
// not say that none is declared.
func TestOperationAPIReasonHoldsWhenTwoRoutesAreDeclared(t *testing.T) {
	world := u13OperationWorld()
	command := &world.Applications[0].Patterns[0].Interaction.Commands[0]
	second := command.Bindings[0]
	second.Route = "/other"
	command.Bindings = append(command.Bindings, second)
	api, err := BuildOperationAPI(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("BuildOperationAPI: %v", err)
	}
	if api.XTeiTransport.Binding != "not-derived" || len(api.Paths) != 0 {
		t.Fatalf("one of two routes was chosen: %#v %#v", api.XTeiTransport, api.Paths)
	}
	if !strings.HasPrefix(api.XTeiTransport.Reason, "no single route is declared") {
		t.Fatalf("reason=%q", api.XTeiTransport.Reason)
	}
}

func TestOperationAPISecurityStaysNotDerivedWithoutASecret(t *testing.T) {
	world := u13OperationWorld()
	world.Applications[0].Patterns[0].Interaction.Commands[0].Bindings[0].SecretRef = ""
	api, err := BuildOperationAPI(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("BuildOperationAPI: %v", err)
	}
	if api.XTeiTransport.Security != "not-derived" {
		t.Fatalf("security=%q, want not-derived for a public operation", api.XTeiTransport.Security)
	}
	// The route itself is still derived: the path is declared, the auth is not.
	if len(api.Paths) != 1 {
		t.Fatalf("paths=%#v", api.Paths)
	}
}

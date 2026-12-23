package operations

import (
	"strings"
	"testing"

	"tei/internal/semantic"
)

// Records today's behaviour for #9368: a transition whose Capability declares
// `detailGuard digest` is derived as if the guard were not there. The caller is
// never told to state a digest, so the generated route cannot satisfy it.
func TestADetailGuardOnATransitionIsNotVisibleToTheCallerYet(t *testing.T) {
	world := outcomeNamedActionVersionedWorld()
	const operation = "order_entry.approve_order"
	pattern := ""
	for _, p := range world.Applications[0].Patterns {
		if string(p.ID) == operation {
			pattern = string(p.Capability)
		}
	}
	marked := 0
	for i := range world.Semantics[0].Capabilities {
		capability := &world.Semantics[0].Capabilities[i]
		if pattern == "" || string(capability.ID) == pattern {
			capability.DetailGuard = semantic.DetailGuardDigest
			marked++
		}
	}
	if marked == 0 {
		t.Fatalf("no capability of %s was marked (pattern capability %q)", operation, pattern)
	}
	if _, err := DeriveDeclaredUpdate(world, "order_entry", operation); err != nil {
		t.Fatalf("today the derivation accepts the guard silently: %v", err)
	}
	api, err := BuildOperationAPI(world, "order_entry", operation)
	if err != nil {
		t.Fatal(err)
	}
	for name := range schemaProperties(t, api, operation+"Input") {
		if strings.Contains(strings.ToLower(name), "digest") {
			t.Errorf("the request already offers %s; this record is out of date", name)
		}
	}
}

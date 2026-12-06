package operations

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// eventWorld is a small World with one application, one pattern, two hooks and
// two capabilities. One hook declares an output and one does not, so both
// branches of the projection are exercised; a third hook names a capability the
// World does not declare, so the unresolved branch is too.
func eventWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "shop",
			Data: []semantic.Data{{
				ID: "shop.order",
				Attributes: []semantic.Attribute{
					{ID: "shop.order.id", TypeRef: "std.identifier"},
					{ID: "shop.order.state", TypeRef: "std.code"},
				},
			}},
			Capabilities: []semantic.Capability{
				{ID: "shop.order.confirm", Output: "shop.order"},
				{ID: "shop.audit.write", Output: "shop.order"},
			},
		}},
		Applications: []application.Application{{
			ID:           "shop_desk",
			SemanticUses: []core.CanonicalID{"shop"},
			Patterns: []application.Pattern{{
				ID:   "shop_desk.order",
				Kind: application.PatternRecord,
				Data: "shop.order",
				Interaction: &application.Interaction{
					Hooks: []application.Hook{
						{
							Phase:    "after",
							Scope:    "record",
							Produces: []core.CanonicalID{"shop.order.state"},
							Uses:     []core.CanonicalID{"shop.audit.write"},
							Reads:    []core.CanonicalID{"shop.order.id"},
							Failure:  "abort",
						},
						{
							// A hook that runs but declares no output.
							Phase: "before",
							Uses:  []core.CanonicalID{"shop.order.confirm"},
						},
						{
							// A hook whose capability does not exist.
							Phase:    "after",
							Produces: []core.CanonicalID{"shop.order.state"},
							Uses:     []core.CanonicalID{"shop.missing"},
						},
					},
				},
			}},
		}},
	}
}

// TestEventEnvelopeNamesWhatEachHookProduces pins the derived half: which
// pattern declares the hook, what it carries, which capability runs it and what
// it reads to decide.
func TestEventEnvelopeNamesWhatEachHookProduces(t *testing.T) {
	surface := DeriveEventEnvelopeSurface(eventWorld(), "")
	if surface.SchemaVersion != "tei.operations.event-envelope/v0" {
		t.Fatalf("schemaVersion=%q", surface.SchemaVersion)
	}
	if surface.Effect != "read-only" {
		t.Fatalf("effect=%q", surface.Effect)
	}
	if surface.Declarations.Hooks != 3 {
		t.Fatalf("read %d hooks, want 3: %+v", surface.Declarations.Hooks, surface.Declarations)
	}
	if surface.Declarations.HooksWithOutput != 2 || surface.Declarations.HooksWithoutOutput != 1 {
		t.Fatalf("declarations=%+v", surface.Declarations)
	}
	if len(surface.Events) != 2 {
		t.Fatalf("projected %d events, want 2", len(surface.Events))
	}
	if len(surface.HooksWithoutOutput) != 1 {
		t.Fatalf("hooksWithoutOutput=%+v", surface.HooksWithoutOutput)
	}

	var carried *EventEnvelope
	for i := range surface.Events {
		// Two hooks produce the same attribute; the one with a declared scope
		// is the one this test pins, so the test names a hook rather than
		// "an event that produces this".
		if surface.Events[i].Scope == "record" {
			carried = &surface.Events[i]
		}
	}
	if carried == nil {
		t.Fatalf("the hook with scope record was not projected: %+v", surface.Events)
	}
	if len(carried.Produces) != 1 || carried.Produces[0] != "shop.order.state" {
		t.Fatalf("produces=%v", carried.Produces)
	}
	if carried.Pattern != "shop_desk.order" {
		t.Fatalf("pattern=%q", carried.Pattern)
	}
	if carried.Phase != "after" || carried.Scope != "record" {
		t.Fatalf("phase=%q scope=%q", carried.Phase, carried.Scope)
	}
	if len(carried.Uses) != 1 || carried.Uses[0] != "shop.audit.write" {
		t.Fatalf("uses=%v", carried.Uses)
	}
	if len(carried.Reads) != 1 || carried.Reads[0] != "shop.order.id" {
		t.Fatalf("reads=%v", carried.Reads)
	}
	if carried.Failure != "abort" {
		t.Fatalf("failure=%q", carried.Failure)
	}
}

// TestEventEnvelopeInventsNoTransport pins the central claim. A hook declares
// what a step produces and which capability runs it; it declares no channel, no
// endpoint, no media type and no credential. Guessing one from a capability ID
// would be read as a deployed integration.
func TestEventEnvelopeInventsNoTransport(t *testing.T) {
	surface := DeriveEventEnvelopeSurface(eventWorld(), "")
	if len(surface.Events) == 0 {
		t.Fatal("no event to check")
	}
	for _, event := range surface.Events {
		transport := event.Transport
		for name, value := range map[string]string{
			"channel":       transport.Channel,
			"destination":   transport.Destination,
			"messageFormat": transport.MessageFormat,
			"delivery":      transport.Delivery,
		} {
			if value != EventEnvelopeTransportNotDerived {
				t.Fatalf("%s.%s=%q, want %q", event.Pattern, name, value, EventEnvelopeTransportNotDerived)
			}
		}
		if transport.Reason == "" {
			t.Fatalf("%s states no reason for the not-derived fields", event.Pattern)
		}
	}
	for _, limit := range surface.AuthorityLimits {
		if limit == "event-transport-is-not-derived-from-a-hook" {
			return
		}
	}
	t.Fatalf("authorityLimits does not state the not-derived rule: %v", surface.AuthorityLimits)
}

// TestEventEnvelopeReportsUnresolvableDeclarations pins that a hook nobody can
// run, or that carries something the World does not declare, is reported rather
// than dropped. A hook that cannot run is exactly what somebody must see.
func TestEventEnvelopeReportsUnresolvableDeclarations(t *testing.T) {
	surface := DeriveEventEnvelopeSurface(eventWorld(), "")
	found := false
	for _, event := range surface.Events {
		for _, gap := range event.Unresolved {
			if gap.Reason == "unknown-capability" {
				found = true
				if gap.Subject == "" || gap.Detail == "" {
					t.Fatalf("the gap is incomplete: %+v", gap)
				}
			}
		}
	}
	if !found {
		t.Fatalf("the hook using a missing capability reports no gap: %+v", surface.Events)
	}
}

// TestEventEnvelopeTellsAHookWithoutOutputFromAnEvent pins that a hook that
// declares no `produces` is not counted as an event: it runs, but what it carries
// is not stated by the declaration.
func TestEventEnvelopeTellsAHookWithoutOutputFromAnEvent(t *testing.T) {
	surface := DeriveEventEnvelopeSurface(eventWorld(), "")
	if len(surface.HooksWithoutOutput) != 1 {
		t.Fatalf("hooksWithoutOutput=%+v", surface.HooksWithoutOutput)
	}
	without := surface.HooksWithoutOutput[0]
	if without.Pattern != "shop_desk.order" || without.Phase != "before" {
		t.Fatalf("hooksWithoutOutput=%+v", without)
	}
	for _, event := range surface.Events {
		if event.Pattern == without.Pattern && event.Phase == without.Phase {
			t.Fatalf("a hook without output was also listed as an event: %+v", event)
		}
	}
}

// TestEventEnvelopeApplicationFilterNarrowsTheAnswer pins that an unknown
// application answers nothing rather than falling back to every application in
// the World.
func TestEventEnvelopeApplicationFilterNarrowsTheAnswer(t *testing.T) {
	filtered := DeriveEventEnvelopeSurface(eventWorld(), "shop_desk")
	if len(filtered.Events) != 2 {
		t.Fatalf("the application declares two events: %+v", filtered.Events)
	}
	unknown := DeriveEventEnvelopeSurface(eventWorld(), "no_such_application")
	if len(unknown.Events) != 0 {
		t.Fatalf("an unknown application projected %d events", len(unknown.Events))
	}
	if unknown.Declarations.Patterns != 0 {
		t.Fatalf("an unknown application read %d patterns", unknown.Declarations.Patterns)
	}
}

// TestEventEnvelopeIsDeterministic pins the ordering, so a consumer can pin the
// answer by digest.
func TestEventEnvelopeIsDeterministic(t *testing.T) {
	first := DeriveEventEnvelopeSurface(eventWorld(), "")
	second := DeriveEventEnvelopeSurface(eventWorld(), "")
	if len(first.Events) != len(second.Events) {
		t.Fatalf("event counts differ")
	}
	for i := range first.Events {
		if first.Events[i].Pattern != second.Events[i].Pattern ||
			first.Events[i].Hook != second.Events[i].Hook {
			t.Fatalf("order differs at %d", i)
		}
	}
}

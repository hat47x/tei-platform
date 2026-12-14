package operations

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
)

// readGapWorld is eventWorld plus a hook that reads an attribute the World does
// not declare. It is kept separate from eventWorld so the existing assertions on
// hook and event counts stay exact.
func readGapWorld() ir.World {
	world := eventWorld()
	for i := range world.Applications {
		if world.Applications[i].ID != "shop_desk" {
			continue
		}
		for j := range world.Applications[i].Patterns {
			if world.Applications[i].Patterns[j].ID != "shop_desk.order" {
				continue
			}
			interaction := world.Applications[i].Patterns[j].Interaction
			if interaction == nil {
				continue
			}
			interaction.Hooks = append(interaction.Hooks, application.Hook{
				Phase:    "after",
				Produces: []core.CanonicalID{"shop.order.state"},
				Reads:    []core.CanonicalID{"shop.nowhere"},
			})
		}
	}
	return world
}

// TestEventEnvelopeResolvesTheReadTarget pins the check this change adds. The
// hook's `uses` and `produces` were already resolved against the World; `reads`
// was not, so a hook that read an attribute nobody declares projected as a clean
// event. That is the same silent pass the other two checks exist to prevent.
func TestEventEnvelopeResolvesTheReadTarget(t *testing.T) {
	surface := DeriveEventEnvelopeSurface(readGapWorld(), "")
	if len(surface.Events) == 0 {
		t.Fatal("no event to check")
	}

	// A hook whose read targets all exist must report no read gap.
	for _, event := range surface.Events {
		for _, read := range event.Reads {
			if read == "shop.nowhere" {
				continue
			}
		}
		hasUnknownRead := false
		for _, read := range event.Reads {
			if read == "shop.nowhere" {
				hasUnknownRead = true
			}
		}
		if hasUnknownRead {
			continue
		}
		for _, gap := range event.Unresolved {
			if gap.Reason == "unknown-read" {
				t.Fatalf("%s reads only declared attributes but reports a read gap: %+v", event.Pattern, gap)
			}
		}
	}

	// The hook whose read target does not exist must be named, with a reason
	// and a detail a reader can act on.
	gapCount := 0
	for _, event := range surface.Events {
		for _, gap := range event.Unresolved {
			if gap.Reason != "unknown-read" {
				continue
			}
			gapCount++
			if gap.Subject == "" || gap.Detail == "" {
				t.Fatalf("the gap is incomplete: %+v", gap)
			}
		}
	}
	if gapCount != 1 {
		t.Fatalf("unknown read targets reported = %d, want 1 (shop.nowhere)", gapCount)
	}
}

// TestXteaLowcodeReadsResolve pins the shipped example. Its hook reads
// sales.order.status, which the example declares, so no gap must appear; a gap
// here would mean the projection rejects the example it was built to
// demonstrate.
func TestXteaLowcodeReadsResolve(t *testing.T) {
	surface, err := EventEnvelopeWorkspace("../../examples/xtea-lowcode", "order_entry")
	if err != nil {
		t.Fatalf("derive from the example workspace: %v", err)
	}
	for _, event := range surface.Events {
		for _, gap := range event.Unresolved {
			if gap.Reason == "unknown-read" {
				t.Fatalf("%s: the example declares the read target, but the projection calls it unknown: %+v",
					event.Pattern, gap)
			}
		}
	}
}

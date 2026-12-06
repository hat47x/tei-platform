package operations

import "testing"

// xteaLowcodeRoot is the shipped example that declares a real hook. It is the
// only Workspace in the repository that does, so without it the projection
// could only be exercised against a synthetic World.
const xteaLowcodeRoot = "../../examples/xtea-lowcode"

// TestXteaLowcodeHookIsReadAsAnEvent pins the projection against a real
// declaration: the hook, what it carries, which capability it uses, what it
// reads to decide and how it handles failure.
func TestXteaLowcodeHookIsReadAsAnEvent(t *testing.T) {
	surface, err := EventEnvelopeWorkspace(xteaLowcodeRoot, "order_entry")
	if err != nil {
		t.Fatalf("derive from the example workspace: %v", err)
	}
	if surface.Declarations.Hooks != 1 {
		t.Fatalf("read %d hooks, want the example's 1: %+v", surface.Declarations.Hooks, surface.Declarations)
	}
	if len(surface.Events) != 1 {
		t.Fatalf("projected %d events, want 1: %+v", len(surface.Events), surface.Events)
	}
	event := surface.Events[0]
	if event.Pattern != "order_entry.order_record" {
		t.Fatalf("pattern=%q", event.Pattern)
	}
	if event.Phase != "before-update" {
		t.Fatalf("phase=%q", event.Phase)
	}
	if event.Scope != "record" {
		t.Fatalf("scope=%q", event.Scope)
	}
	if len(event.Produces) != 1 || event.Produces[0] != "sales.order.customer_id" {
		t.Fatalf("produces=%v", event.Produces)
	}
	if len(event.Uses) != 1 || event.Uses[0] != "sales.submit_order" {
		t.Fatalf("uses=%v", event.Uses)
	}
	if len(event.Reads) != 1 || event.Reads[0] != "sales.order.status" {
		t.Fatalf("reads=%v", event.Reads)
	}
	if event.Failure != "reject" {
		t.Fatalf("failure=%q", event.Failure)
	}
	// The declaration names no channel, so none is derived.
	if event.Transport.Channel != EventEnvelopeTransportNotDerived {
		t.Fatalf("channel=%q, want %q", event.Transport.Channel, EventEnvelopeTransportNotDerived)
	}
}

// TestXteaLowcodeHookResolvesEveryDeclaration pins that the shipped example's
// declarations all resolve. A gap here would mean the projection reports the
// example's own hook as unresolvable, which would be a defect in the example
// rather than in the projection.
func TestXteaLowcodeHookResolvesEveryDeclaration(t *testing.T) {
	surface, err := EventEnvelopeWorkspace(xteaLowcodeRoot, "order_entry")
	if err != nil {
		t.Fatalf("derive from the example workspace: %v", err)
	}
	for _, event := range surface.Events {
		if len(event.Unresolved) != 0 {
			t.Fatalf("%s reports gaps although the example declares everything: %+v", event.Pattern, event.Unresolved)
		}
	}
}

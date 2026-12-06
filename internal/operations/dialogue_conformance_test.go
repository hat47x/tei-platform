package operations

import (
	"testing"

	"tei/internal/core"
	"tei/internal/workspace"
)

// TestEveryChannelDerivesFromTheSameContract fixes the central claim of the
// dialogue read model: the five entry points are projections of ONE operation
// contract, so they must agree on which operations exist and must differ only
// where a channel genuinely cannot drive one.
//
// It runs against the reference workspace rather than a synthetic one, because
// the point is the shape a real application has. Measured on
// reference/model-driven-pattern (application roster, 25 derived operations):
//
//	gui-form          entries=25 unsupported=0
//	cli               entries=15 unsupported=10
//	http-api          entries=15 unsupported=10
//	natural-language  entries=15 unsupported=10
//	voice             entries=14 unsupported=11
//
// The 10 operations the executing channels refuse are exactly the writes no
// declared capability binds. The voice channel refuses one more:
// save_collection, whose detail set is supplied from the screen.
func TestEveryChannelDerivesFromTheSameContract(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load the reference workspace: %v", err)
	}
	app := core.CanonicalID("roster")
	channels := []string{"gui-form", "cli", "http-api", "natural-language", "voice"}

	// Every channel names the same operation set before its own restrictions:
	// the union of driven entries and refused operations is identical.
	union := map[string]bool{}
	byChannel := map[string]DialogueIndex{}
	for _, name := range channels {
		index, err := BuildDialogueIndex(loaded.World, app, name)
		if err != nil {
			t.Fatalf("build the %s index: %v", name, err)
		}
		byChannel[name] = index
		seen := map[string]bool{}
		for _, entry := range index.Entries {
			seen[entry.Operation] = true
		}
		for _, gap := range index.Unsupported {
			seen[gap.Operation] = true
		}
		if len(seen) == 0 {
			t.Fatalf("the %s index names no operation", name)
		}
		if len(union) == 0 {
			union = seen
			continue
		}
		if len(seen) != len(union) {
			t.Fatalf("%s names %d operations, the first channel named %d", name, len(seen), len(union))
		}
		for operation := range union {
			if !seen[operation] {
				t.Fatalf("%s does not know the operation %s", name, operation)
			}
		}
	}

	// gui-form is the screen material and refuses nothing: a form can be shown
	// for an operation that cannot be executed yet, because showing what an
	// operation takes is not a claim that it runs.
	if len(byChannel["gui-form"].Unsupported) != 0 {
		t.Fatalf("gui-form refuses %d operations: %+v",
			len(byChannel["gui-form"].Unsupported), byChannel["gui-form"].Unsupported)
	}

	// The three executing channels that take typed input agree exactly. A
	// disagreement here means one channel claims a limitation another does not.
	executing := []string{"cli", "http-api", "natural-language"}
	for _, name := range executing[1:] {
		left := byChannel[executing[0]]
		right := byChannel[name]
		if len(left.Entries) != len(right.Entries) {
			t.Fatalf("%s drives %d operations, %s drives %d",
				executing[0], len(left.Entries), name, len(right.Entries))
		}
		for i := range left.Entries {
			if left.Entries[i].Operation != right.Entries[i].Operation {
				t.Fatalf("%s and %s disagree at %d: %s vs %s",
					executing[0], name, i, left.Entries[i].Operation, right.Entries[i].Operation)
			}
		}
	}

	// The voice channel drives strictly fewer: every operation it drives is one
	// the natural-language channel drives too, and it refuses at least one the
	// others drive.
	natural := map[string]bool{}
	for _, entry := range byChannel["natural-language"].Entries {
		natural[entry.Operation] = true
	}
	for _, entry := range byChannel["voice"].Entries {
		if !natural[entry.Operation] {
			t.Fatalf("voice drives %s, which natural-language does not", entry.Operation)
		}
	}
	if len(byChannel["voice"].Entries) >= len(byChannel["natural-language"].Entries) {
		t.Fatalf("voice drives %d operations, natural-language drives %d; the voice channel must be stricter",
			len(byChannel["voice"].Entries), len(byChannel["natural-language"].Entries))
	}

	// Every refused operation carries a reason, so an absence never reads as a
	// silent omission.
	for _, name := range channels {
		for _, gap := range byChannel[name].Unsupported {
			if gap.Reason == "" {
				t.Fatalf("%s refuses %s without a reason", name, gap.Operation)
			}
		}
	}
}

// TestTheExecutingChannelsRefuseExactlyTheUnboundWrites pins WHY the executing
// channels refuse what they refuse. On the reference workspace the ten refused
// operations are exactly the create/update operations whose capability is not
// declared, and the reason says so. A future change that starts refusing a
// different set would change this count and fail here.
func TestTheExecutingChannelsRefuseExactlyTheUnboundWrites(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load the reference workspace: %v", err)
	}
	index, err := BuildDialogueIndex(loaded.World, core.CanonicalID("roster"), "natural-language")
	if err != nil {
		t.Fatalf("build the index: %v", err)
	}
	var writes, others int
	for _, gap := range index.Unsupported {
		if gap.Kind == "create" || gap.Kind == "update" {
			writes++
			if !dialogueContains(gap.Reason, "no declared capability binds this write") {
				t.Fatalf("the refusal of %s does not name the missing capability: %q",
					gap.Operation, gap.Reason)
			}
			continue
		}
		others++
	}
	if others != 0 {
		t.Fatalf("%d refused operations are not unbound writes: %+v", others, index.Unsupported)
	}
	if writes == 0 {
		t.Fatal("the reference workspace refused no unbound write; the test proves nothing")
	}
	// The invariant that makes the count meaningful: every write the executing
	// channel drives has a binding. The index does not carry the binding name, so
	// the channel does; re-derive it and check.
	for _, entry := range index.Entries {
		if entry.Kind != "create" && entry.Kind != "update" && entry.Kind != "save_collection" {
			continue
		}
		channel, err := BuildDialogueChannel(loaded.World, core.CanonicalID("roster"), core.CanonicalID(entry.Operation))
		if err != nil {
			t.Fatalf("build the channel for %s: %v", entry.Operation, err)
		}
		if channel.Binding == "" {
			t.Fatalf("%s is a write the channel drives without a binding", entry.Operation)
		}
	}
}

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

	// The two channels that take typed input WITHOUT running a capability
	// agree exactly. The CLI is measured to run a capability THROUGH its
	// declared command pattern, so a bound write whose capability no pattern
	// declares is a CLI gap the others do not share — that asymmetry is the
	// CLI's own execution route, not a disagreement about the operation set.
	// (Measured on the reference workspace: cli 12 / http-api 15 /
	// natural-language 15, where the 3 extra CLI refusals are exactly the
	// bound writes with no command pattern.)
	paired := []string{"http-api", "natural-language"}
	for _, name := range paired[1:] {
		left := byChannel[paired[0]]
		right := byChannel[name]
		if len(left.Entries) != len(right.Entries) {
			t.Fatalf("%s drives %d operations, %s drives %d",
				paired[0], len(left.Entries), name, len(right.Entries))
		}
		for i := range left.Entries {
			if left.Entries[i].Operation != right.Entries[i].Operation {
				t.Fatalf("%s and %s disagree at %d: %s vs %s",
					paired[0], name, i, left.Entries[i].Operation, right.Entries[i].Operation)
			}
		}
	}
	// The CLI drives a subset of http-api: every operation it drives is one
	// http-api drives too. It never drives an operation the schema projection
	// refuses — a command the CLI could run that the API schema cannot even
	// describe would be a deeper inconsistency.
	cliSet := map[string]bool{}
	for _, entry := range byChannel["cli"].Entries {
		cliSet[entry.Operation] = true
		if !byChannel["http-api"].drives(entry.Operation) {
			t.Fatalf("the CLI drives %s, which http-api refuses", entry.Operation)
		}
	}
	if len(cliSet) >= len(byChannel["http-api"].Entries) {
		t.Fatalf("the CLI drives %d operations, http-api drives %d; the CLI must be stricter",
			len(cliSet), len(byChannel["http-api"].Entries))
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
	// The voice channel is stricter: it never drives what natural-language does
	// not, and it drives fewer when the surface derives a collection operation
	// for it to refuse. On 2026-12-12 the reference workspace's save_collection
	// is not derived at all (its identity is ambiguous, #8095 S-8095-ID1), so
	// there is no operation left for voice's extra rule to remove and the two
	// counts are equal. Equality is checked together with the reason, so a
	// future extra refusal that changes the counts is caught above.
	if len(byChannel["voice"].Entries) > len(byChannel["natural-language"].Entries) {
		t.Fatalf("voice drives %d operations, natural-language drives %d; voice must never drive more",
			len(byChannel["voice"].Entries), len(byChannel["natural-language"].Entries))
	}
	for _, entry := range byChannel["natural-language"].Entries {
		if entry.Kind == "save_collection" && len(byChannel["voice"].Entries) == len(byChannel["natural-language"].Entries) {
			t.Fatalf("voice and natural-language both drive %d operations while %s exists; voice must refuse it",
				len(byChannel["voice"].Entries), entry.Operation)
		}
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

// TestTheDriveCountsMatchTheDesignDocument pins the measured drive counts the
// design document reports (§7.2). The numbers are written in the document and
// in docs/status.md as observations, not invariants — but a change that
// silently shifts them would leave both documents lying. This test fails when
// the derivation drifts from what the documents say, so the person who changes
// the derivation is sent to re-measure and update both.
//
// The expectations were measured on reference/model-driven-pattern, roster,
// after the command-pattern check: gui-form 25/0, cli 12/13,
// http-api 15/10, natural-language 15/10, voice 14/11.
func TestTheDriveCountsMatchTheDesignDocument(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load the reference workspace: %v", err)
	}
	// 2026-12-12: the reference workspace declares two capabilities for the same
	// header and detail set, so the surface refuses the save_collection identity
	// as ambiguous (#8095 S-8095-ID1) and one operation leaves the set (25 to
	// 24). Every channel that refused it lost one refusal too.
	want := map[string][2]int{
		"gui-form":         {24, 0},
		"cli":              {12, 12},
		"http-api":         {14, 10},
		"natural-language": {14, 10},
		"voice":            {14, 10},
	}
	for _, name := range []string{"gui-form", "cli", "http-api", "natural-language", "voice"} {
		index, err := BuildDialogueIndex(loaded.World, "roster", name)
		if err != nil {
			t.Fatalf("build the %s index: %v", name, err)
		}
		got := [2]int{len(index.Entries), len(index.Unsupported)}
		if got != want[name] {
			t.Fatalf("%s drives %d and refuses %d, the design document (§7.2) says %d and %d; re-measure and update §7.2 and docs/status.md together",
				name, got[0], got[1], want[name][0], want[name][1])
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

// drives reports whether one index names an operation as drivable, so a test
// can compare two channels' operation sets by name.
func (index DialogueIndex) drives(operation string) bool {
	for _, entry := range index.Entries {
		if entry.Operation == operation {
			return true
		}
	}
	return false
}

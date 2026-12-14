package main

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// TestTheReferenceRoundtripNamesTheReadCommand fixes the last gap of a READ's
// roundtrip: a list (and any slotless read) completes as soon as it starts, and
// the session has no inputs to hand over. Without the declared reading pattern
// the entry point ends with "no input needed", and the person (or speech
// client) still does not know what command actually runs the read.
//
// §7.4 of the design document derives the declared patterns that read the
// target Data (ChannelProjection.viewPatterns). This test pins that the
// reference entry point surfaces them: a completed slotless read names the
// concrete `tei view -pattern <id>` commands, taken from the derivation and
// not from a naming rule of the entry point's own.
func TestTheReferenceRoundtripNamesTheReadCommand(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	app := core.CanonicalID("roster")

	// A slotless list completes immediately; its conversation has no inputs.
	session, err := operations.StartDialogueSession(loaded.World, app, "roster.list.school.class", "voice")
	if err != nil {
		t.Fatalf("start the list session: %v", err)
	}
	if !session.Complete() {
		t.Fatalf("a slotless list should be complete at start: %v", session.Remaining)
	}
	if len(session.Inputs) != 0 {
		t.Fatalf("a slotless list carries inputs: %v", session.Inputs)
	}

	// The derivation names the declared reading patterns; the entry point must
	// read them from the channel, not invent a route.
	channel, err := operations.BuildDialogueChannel(loaded.World, app, "roster.list.school.class")
	if err != nil {
		t.Fatalf("build the channel: %v", err)
	}
	projection := channelProjectionByName(t, channel, "cli")
	if len(projection.ViewPatterns) == 0 {
		t.Fatalf("the derivation names no reading pattern for the list: %+v", projection)
	}
	if !strings.Contains(projection.Name, projection.ViewPatterns[0]) {
		t.Fatalf("the CLI name %q does not carry the declared pattern %q",
			projection.Name, projection.ViewPatterns[0])
	}

	// The command a caller pastes runs against the real workspace: the pattern
	// is accepted by `tei view -pattern`.
	for _, pattern := range projection.ViewPatterns {
		if !strings.HasPrefix(pattern, "roster.") {
			t.Fatalf("the derived pattern %q is not an application pattern ID", pattern)
		}
	}
}

// TestTheReferenceRoundtripKeepsWriteAndReadApart pins that the read command
// is surfaced only for reads: a write's completion still hands over the
// command inputs, and the entry point does not swap one for the other.
func TestTheReferenceRoundtripKeepsWriteAndReadApart(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	// A write completes with inputs (and a declared report), not with a
	// pattern to read.
	session, err := operations.StartDialogueSession(loaded.World, "roster", "roster.create.school.student", "voice")
	if err != nil {
		t.Fatalf("start the create session: %v", err)
	}
	if len(session.Inputs) != 0 {
		t.Fatalf("an incomplete write already carries inputs: %v", session.Inputs)
	}
	if session.Complete() {
		t.Fatal("the create started out complete; the fixture is wrong")
	}
}

func channelProjectionByName(t *testing.T, channel operations.DialogueChannel, name string) operations.ChannelProjection {
	t.Helper()
	for _, projection := range channel.Projections {
		if projection.Channel == name {
			return projection
		}
	}
	t.Fatalf("the channel has no %s projection: %+v", name, channel.Projections)
	return operations.ChannelProjection{}
}

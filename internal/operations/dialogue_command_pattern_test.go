package operations

import (
	"testing"

	"tei/internal/workspace"
)

// TestTheCLIProjectionDemandsACommandPatternForAWrite fixes an over-claim the
// reference workspace exposed: a write whose capability is BOUND is not enough
// for the CLI to run it, because `tei view -command` executes a capability
// THROUGH its declared command pattern. The roster workspace binds
// school.student.register to the create, but no pattern declares that
// capability, so the CLI has no route to run it and the projection must say
// so instead of publishing a command that fails.
//
// The write that CAN run keeps its name. The write that cannot gains the
// reason and keeps the gap visible.
func TestTheCLIProjectionDemandsACommandPatternForAWrite(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load the reference workspace: %v", err)
	}
	// roster.create.school.student binds school.student.register, and the
	// roster application declares no command pattern at all.
	channel, err := BuildDialogueChannel(loaded.World, "roster", "roster.create.school.student")
	if err != nil {
		t.Fatalf("build the channel: %v", err)
	}
	if channel.Binding != "school.student.register" {
		t.Fatalf("the fixture lost its binding: %q", channel.Binding)
	}
	projection := channelProjection(t, channel, "cli")
	if projection.Support == "derived" {
		t.Fatalf("the CLI projection claims a command that no pattern declares: %+v", projection)
	}
	if !dialogueContains(projection.Reason, "no declared command pattern runs it") {
		t.Fatalf("the reason does not name the missing route: %q", projection.Reason)
	}
}

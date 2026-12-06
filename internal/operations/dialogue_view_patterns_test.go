package operations

import (
	"testing"

	"tei/internal/core"
	"tei/internal/workspace"
)

// TestTheCLIProjectionNamesTheDeclaredReadingPatterns fixes the last "caller's
// choice" of a read: the workspace already declares WHICH patterns read the
// target Data, so a channel that leaves the pattern unnamed sends its caller
// to hunt through the application files for a command it can paste.
//
// The fixture is the reference workspace, whose roster application declares
// `roster.ranked_students` as a browse pattern reading school.student. The
// derived list operation roster.list.school.student must therefore name that
// pattern, and its reason must no longer say the choice is the caller's.
func TestTheCLIProjectionNamesTheDeclaredReadingPatterns(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load the reference workspace: %v", err)
	}
	app := core.CanonicalID("roster")
	operation := core.CanonicalID("roster.list.school.student")

	channel, err := BuildDialogueChannel(loaded.World, app, operation)
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	projection := channelProjection(t, channel, "cli")

	if len(projection.ViewPatterns) == 0 {
		t.Fatalf("the CLI projection names no reading pattern: %+v", projection)
	}
	found := false
	for _, pattern := range projection.ViewPatterns {
		if pattern == "roster.ranked_students" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the declared browse pattern roster.ranked_students is missing from %+v", projection.ViewPatterns)
	}
	if !dialogueContains(projection.Reason, "declared") {
		t.Fatalf("the reason does not say the patterns are declared: %q", projection.Reason)
	}
	if dialogueContains(projection.Reason, "caller's choice") {
		t.Fatalf("the reason still leaves the choice to the caller: %q", projection.Reason)
	}
}

// TestTheCLIProjectionReadsThroughThePatternName fixes the name a caller
// pastes: the pattern is what `tei view -pattern` accepts, so the projection's
// own name carries it instead of a placeholder.
func TestTheCLIProjectionReadsThroughThePatternName(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load the reference workspace: %v", err)
	}
	channel, err := BuildDialogueChannel(loaded.World, "roster", "roster.list.school.student")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	projection := channelProjection(t, channel, "cli")
	if !dialogueContains(projection.Name, "roster.ranked_students") {
		t.Fatalf("the CLI name %q does not carry the declared pattern", projection.Name)
	}
}

// TestAReadWithoutADeclaredPatternSaysSo fixes the honest gap: a target Data
// that no declared pattern reads keeps the old reason, because inventing a
// pattern would publish a command that reads nothing.
func TestAReadWithoutADeclaredPatternSaysSo(t *testing.T) {
	world := contractWorld()
	channel, err := BuildDialogueChannel(world, "app", "app.read.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	projection := channelProjection(t, channel, "cli")
	if len(projection.ViewPatterns) != 0 {
		t.Fatalf("a world with no patterns named %+v", projection.ViewPatterns)
	}
	if !dialogueContains(projection.Reason, "no declared pattern reads this Data") {
		t.Fatalf("the reason does not state the gap: %q", projection.Reason)
	}
}

func channelProjection(t *testing.T, channel DialogueChannel, name string) ChannelProjection {
	t.Helper()
	for _, projection := range channel.Projections {
		if projection.Channel == name {
			return projection
		}
	}
	t.Fatalf("the channel has no %s projection: %+v", name, channel.Projections)
	return ChannelProjection{}
}

package main

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/ir"
)

// A caller that mistypes `-environment` gets "not declared". That message alone
// does not let it recover: the ID is not derivable from what it typed. The
// refusal must name the Environments the Workspace declares.
//
// The expectations are written from the fixture this test builds.
func TestAnUndeclaredEnvironmentNamesWhatTheWorkspaceDeclares(t *testing.T) {
	world := ir.World{Environments: []environment.Environment{
		{ID: "production"},
		{ID: "development"},
	}}
	const requested = core.CanonicalID("develpoment")

	err := environmentNotDeclared(world, requested)
	if err == nil {
		t.Fatal("an undeclared Environment was accepted")
	}
	message := err.Error()
	if !strings.Contains(message, string(requested)) {
		t.Fatalf("the refusal does not name the Environment asked for: %s", message)
	}
	for _, declared := range []string{"development", "production"} {
		if !strings.Contains(message, declared) {
			t.Fatalf("the refusal does not name the declared Environment %q: %s", declared, message)
		}
	}
	// The list is sorted, so the same set produces the same sentence.
	if strings.Index(message, "development") > strings.Index(message, "production") {
		t.Fatalf("the refusal lists the Environments out of order: %s", message)
	}
	// The misspelt ID appears once (as the request), not as a candidate.
	if strings.Count(message, "develpoment") != 1 {
		t.Fatalf("the refusal repeats the requested ID as if it were a candidate: %s", message)
	}
}

// A Workspace that declares no Environment cannot offer alternatives, so the
// refusal says that instead of printing an empty list.
// The lifecycle and deployment commands phrase the same refusal as
// "workspace declares no environment". They must also name the alternatives.
func TestTheLifecycleEnvironmentRefusalNamesWhatTheWorkspaceDeclares(t *testing.T) {
	world := ir.World{Environments: []environment.Environment{
		{ID: "production"},
		{ID: "development"},
	}}
	message := noEnvironmentMessage(world, core.CanonicalID("develop"))
	if !strings.Contains(message, "workspace declares no environment develop") {
		t.Fatalf("the refusal lost its phrase: %s", message)
	}
	for _, declared := range []string{"development", "production"} {
		if !strings.Contains(message, declared) {
			t.Fatalf("the refusal does not name the declared Environment %q: %s", declared, message)
		}
	}
}

func TestAWorkspaceWithNoEnvironmentSaysSo(t *testing.T) {
	err := environmentNotDeclared(ir.World{}, "development")
	if err == nil {
		t.Fatal("a Workspace with no Environment accepted one")
	}
	if !strings.Contains(err.Error(), "declares no environment") {
		t.Fatalf("the refusal does not say the Workspace declares no Environment: %v", err)
	}
	if !strings.Contains(err.Error(), "development") {
		t.Fatalf("the refusal does not name the Environment asked for: %v", err)
	}
}

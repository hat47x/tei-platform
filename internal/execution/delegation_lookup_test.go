package execution_test

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/execution"
	"tei/internal/externalcall"
	"tei/internal/ir"
)

// lookupWorld declares one capability whose command pattern binds an http
// endpoint, so its step carries a delegation lookup.
func lookupWorld() ir.World {
	world := delegationWorld()
	world.Applications = append(world.Applications, application.Application{
		ID: "app",
		Patterns: []application.Pattern{{
			ID:         "app.quote_command",
			Kind:       application.PatternCommand,
			Capability: "sales.quote",
			Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
				Capability: "sales.quote",
				Bindings: []application.InteractionBinding{{
					Entry:  "http-api",
					Route:  "/quotes",
					Method: "post",
				}},
			}}},
		}},
	})
	return world
}

// TestADelegatedStepCarriesTheLookupVocabulary fixes that a step whose work is
// handed to a remote endpoint names how a resume looks it up, in the words the
// external call boundary already records: three outcomes, not a new vocabulary.
func TestADelegatedStepCarriesTheLookupVocabulary(t *testing.T) {
	world := lookupWorld()
	plan := delegationPlan("sales.quote")
	steps := execution.DelegationStepsForPlan(world, plan)
	if len(steps) != 1 {
		t.Fatalf("steps=%+v", steps)
	}
	lookup := steps[0].Lookup
	if lookup == nil {
		t.Fatalf("a step with a declared remote binding carries no lookup contract: %+v", steps[0])
	}
	if lookup.Kind != "external-call-lookup" {
		t.Fatalf("kind=%q", lookup.Kind)
	}
	// The words are the boundary's own constants. A literal copy here would
	// drift the first time the boundary renamed one.
	if lookup.Observed != externalcall.OutcomeLookupObserved ||
		lookup.NotFound != externalcall.OutcomeLookupNotFound ||
		lookup.Error != externalcall.OutcomeLookupError {
		t.Fatalf("lookup=%+v, want the external call boundary's own outcome constants", lookup)
	}
	if !strings.Contains(lookup.NotDecided, "business answer") {
		t.Fatalf("the lookup does not state what it leaves undecided: %q", lookup.NotDecided)
	}
}

// TestAStepThatRunsHereHasNoExternalLookup fixes the other side: a step with no
// remote binding carries no lookup, because its receipt is the run journal and
// the command lifecycle, not a remote answer.
func TestAStepThatRunsHereHasNoExternalLookup(t *testing.T) {
	world := delegationWorld()
	plan := delegationPlan("sales.quote")
	steps := execution.DelegationStepsForPlan(world, plan)
	if len(steps) != 1 {
		t.Fatalf("steps=%+v", steps)
	}
	if steps[0].Lookup != nil {
		t.Fatalf("a step without a remote binding invented an external lookup: %+v", steps[0].Lookup)
	}
}

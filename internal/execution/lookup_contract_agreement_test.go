package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/externalcall"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// lookupContractWorld declares one capability whose command pattern binds an
// http endpoint, so its plan step carries the DelegationLookup projection.
func lookupContractWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID:           "supply",
			Capabilities: []semantic.Capability{{ID: "supply.answer.request"}},
		}},
		Applications: []application.Application{{
			ID: "supply_app",
			Patterns: []application.Pattern{{
				ID:         "supply_app.answer_request",
				Kind:       application.PatternCommand,
				Capability: "supply.answer.request",
				Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
					Capability: "supply.answer.request",
					Bindings: []application.InteractionBinding{{
						Entry:  "http-api",
						Route:  "/supply/answers",
						Method: "post",
					}},
				}}},
			}},
		}},
	}
}

// fixedLookup is an ExternalLookup that answers with one outcome, so a resolver
// can be driven through each word of the closed set.
type fixedLookup struct {
	outcome string
	detail  string
}

func (l fixedLookup) Lookup(context.Context, string) (execution.ExternalLookupAnswer, error) {
	return execution.ExternalLookupAnswer{Key: "K-1", Outcome: l.outcome, Detail: l.detail}, nil
}

func lookupKeyFor(core.CanonicalID) string { return "K-1" }

// TestTheLookupContractNamesTheOutcomesTheResolverReads fixes that the words the
// plan answer publishes and the words the external-lookup resolver switches on
// are one set. A drift here would make the published contract incomplete while
// the resolver kept handling a word nobody was told about.
func TestTheLookupContractNamesTheOutcomesTheResolverReads(t *testing.T) {
	plan := semantic.RunPlan{
		ID:         "supply.answers",
		Operations: []core.CanonicalID{"supply.answer.request"},
		Autonomy:   "attended",
	}
	steps := execution.DelegationStepsForPlan(lookupContractWorld(), plan)
	if len(steps) != 1 || steps[0].Lookup == nil {
		t.Fatalf("the plan answer carries no lookup contract: %+v", steps)
	}
	contract := steps[0].Lookup

	// Each published word is driven through the resolver and must be handled,
	// not refused as unreadable.
	decidedApplied := func(context.Context, core.CanonicalID, execution.ExternalLookupAnswer) (execution.Resolution, error) {
		return execution.ResolutionApplied, nil
	}
	cases := []struct {
		name    string
		outcome string
		decide  execution.ExternalEffectDecision
		wantErr string
		wantRes execution.Resolution
	}{
		{name: "observed with a decision", outcome: contract.Observed, decide: decidedApplied, wantRes: execution.ResolutionApplied},
		{name: "not found", outcome: contract.NotFound, wantRes: execution.ResolutionNotApplied},
		{name: "error", outcome: contract.Error, wantErr: "could not tell"},
		{name: "observed without a decision", outcome: contract.Observed, wantErr: "undecided"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			resolver := execution.ResolveFromExternalLookup(fixedLookup{outcome: testCase.outcome, detail: "receiver said no"}, lookupKeyFor, testCase.decide)
			resolution, err := resolver(context.Background(), "supply.answer.request")
			if testCase.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), testCase.wantErr) {
					t.Fatalf("err=%v, want it to mention %q", err, testCase.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("the published outcome %q was refused: %v", testCase.outcome, err)
			}
			if resolution != testCase.wantRes {
				t.Fatalf("resolution=%q, want %q", resolution, testCase.wantRes)
			}
		})
	}
}

// TestAnOutcomeOutsideTheContractIsRefused fixes the closed-set side: a word the
// published contract does not name is refused by the resolver rather than
// treated as one of the three.
func TestAnOutcomeOutsideTheContractIsRefused(t *testing.T) {
	plan := semantic.RunPlan{ID: "supply.answers", Operations: []core.CanonicalID{"supply.answer.request"}}
	steps := execution.DelegationStepsForPlan(lookupContractWorld(), plan)
	if len(steps) != 1 || steps[0].Lookup == nil {
		t.Fatalf("no lookup contract: %+v", steps)
	}
	contract := steps[0].Lookup
	unknown := "lookup-something-new"
	for _, published := range []string{contract.Observed, contract.NotFound, contract.Error} {
		if published == unknown {
			t.Fatalf("the fixture reused a published outcome as the unknown one: %q", unknown)
		}
	}
	resolver := execution.ResolveFromExternalLookup(fixedLookup{outcome: unknown}, lookupKeyFor, nil)
	if _, err := resolver(context.Background(), "supply.answer.request"); err == nil {
		t.Fatalf("an outcome outside the published set was accepted: %q", unknown)
	}
}

// TestTheLookupContractIsTheExternalVocabulary fixes the source of the words:
// the contract's values are the external call boundary's own constants, not a
// copy that could drift.
func TestTheLookupContractIsTheExternalVocabulary(t *testing.T) {
	plan := semantic.RunPlan{ID: "supply.answers", Operations: []core.CanonicalID{"supply.answer.request"}}
	steps := execution.DelegationStepsForPlan(lookupContractWorld(), plan)
	contract := steps[0].Lookup
	if contract.Observed != externalcall.OutcomeLookupObserved ||
		contract.NotFound != externalcall.OutcomeLookupNotFound ||
		contract.Error != externalcall.OutcomeLookupError {
		t.Fatalf("contract=%+v, want the external call boundary's constants", contract)
	}
	if !strings.Contains(contract.NotDecided, "business answer") {
		t.Fatalf("the contract does not state what stays undecided: %q", contract.NotDecided)
	}
}

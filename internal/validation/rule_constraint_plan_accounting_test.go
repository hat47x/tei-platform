package validation_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/validation"
)

// Every validation kind the language knows must be accounted for by the
// constraint plan: either the plan answers for it (it appears in
// `plannedKinds`) or the plan states why it does not (`unplannedKindReasons`).
//
// The two lists are the only place the plan says what it covers. A kind added
// to the language without touching either list would fall through
// `PlanRulePhysicalEnforcement` with no entry anywhere: a World declaring such
// a rule would report neither a plan nor an unplanned reason, which is exactly
// the silent gap this report exists to close.
//
// This test reads `semantic.ValidationKinds` — the language's own list — so a
// new kind cannot be added without a decision here.

// TestEveryValidationKindIsAccountedForByThePlan fixes the accounting.
//
// The check is made against the plan's own tables rather than through a World,
// because the run-time report falls back to a generic reason for a kind it has
// no entry for: a World-based check would accept a missing entry and report
// "this plan has no answer for this validation kind". A kind that ships must
// have a specific answer, so this test reads the tables directly.
func TestEveryValidationKindIsAccountedForByThePlan(t *testing.T) {
	reasons, planned := validation.UnplannedKindReasons()
	inPlanned := map[string]bool{}
	for _, kind := range planned {
		inPlanned[kind] = true
	}

	for _, kind := range semantic.ValidationKinds {
		name := string(kind)
		reason, inReasons := reasons[name]
		switch {
		case inPlanned[name] && inReasons:
			t.Fatalf("kind %q is both planned and unplanned; the two lists must not overlap", name)
		case !inPlanned[name] && !inReasons:
			t.Fatalf("kind %q is neither planned nor given an unplanned reason; "+
				"a rule of this kind would fall to the generic fallback and stop saying why", name)
		case inReasons && reason == "":
			t.Fatalf("kind %q is unplanned with an empty reason", name)
		}
	}
}

// A kind that is planned but that the planner does not actually answer for is
// a claim the planner cannot keep. This checks the plan's own coverage against
// the rules it produced: a World with one rule of each planned kind must yield
// a plan of that kind, or an explicit blocked/other status — never nothing.
func TestEveryPlannedKindProducesAPlanEntry(t *testing.T) {
	world := worldDeclaringEveryKind(t)
	table := validation.PlanRulePhysicalEnforcement(world)
	seen := map[string]bool{}
	for _, plan := range table.Plans {
		seen[plan.Kind] = true
	}
	for _, kind := range table.PlannedKinds {
		if !seen[kind] {
			t.Fatalf("kind %q is named in plannedKinds but produced no plan entry; "+
				"the report claims coverage it does not provide", kind)
		}
	}
}

// worldDeclaringEveryKind is a World with one rule of every validation kind the
// language knows. The rules are deliberately not all well-formed for their
// kind: this test is about the plan's accounting, not about rule validation,
// and a kind that the planner skips for a shape reason must still be named.
func worldDeclaringEveryKind(t *testing.T) ir.World {
	t.Helper()
	world, _ := requiredIfWorld(persistence.Optional, persistence.Required)
	base := world.Semantics[0]
	validations := make([]semantic.Validation, 0, len(semantic.ValidationKinds))
	for _, kind := range semantic.ValidationKinds {
		// A kind word carries a hyphen (`relation-unique`), which a CanonicalID
		// does not allow, so the symbol uses the kind with hyphens folded to
		// underscores. The kind itself is kept as the rule's Kind.
		suffix := strings.ReplaceAll(string(kind), "-", "_")
		rule := semantic.Validation{
			ID:        core.MustCanonicalID("sales.order_line.rule_" + suffix),
			Symbol:    "rule" + suffix,
			Kind:      kind,
			Attribute: "sales.order_line.discount_reason",
			Compared:  "sales.order_line.discount",
			Relation:  "sales.order.lines",
		}
		validations = append(validations, rule)
	}
	base.Validations = validations
	world.Semantics[0] = base
	return world
}

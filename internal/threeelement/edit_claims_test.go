package threeelement

import (
	"strings"
	"testing"
)

// This file pins the edit-claim check against expected values written here by
// hand from the meaning of the declared scopes.

// claimScope builds one actor's declared scope.
func claimScope(actor string, claims ...Claim) EditScope {
	return EditScope{Actor: actor, Claims: claims}
}

// claimConflictFor returns the conflict recorded for one identity and kind.
func claimConflictFor(t *testing.T, report ClaimReport, kind, category, id string) ClaimConflict {
	t.Helper()
	for _, conflict := range report.Conflicts {
		if conflict.Kind == kind && conflict.Category == category && conflict.ID == id {
			return conflict
		}
	}
	t.Fatalf("no %s conflict for %s/%s: %+v", kind, category, id, report.Conflicts)
	return ClaimConflict{}
}

// Two actors claiming different identities do not overlap.
func TestClaimsOnDifferentIdentitiesAreClear(t *testing.T) {
	report, err := CheckClaims([]EditScope{
		claimScope("human-a", Claim{Category: DiffCategoryData, ID: "order", Change: DiffKindChanged}),
		claimScope("ai-b", Claim{Category: DiffCategoryFunction, ID: "submit", Change: DiffKindChanged}),
	}, nil)
	if err != nil {
		t.Fatalf("CheckClaims: %v", err)
	}
	if report.Status != ClaimStatusClear {
		t.Fatalf("status = %q, want clear; conflicts: %+v", report.Status, report.Conflicts)
	}
	if report.OverlappedIdentities != 0 {
		t.Fatalf("overlappedIdentities = %d, want 0", report.OverlappedIdentities)
	}
	if len(report.Actors) != 2 {
		t.Fatalf("actors = %v, want both", report.Actors)
	}
}

// Two actors claiming one identity is an overlap, whatever their intents: both
// will write it.
func TestClaimsOnTheSameIdentityAreContended(t *testing.T) {
	report, err := CheckClaims([]EditScope{
		claimScope("human-a", Claim{Category: DiffCategoryData, ID: "order", Change: DiffKindChanged}),
		claimScope("ai-b", Claim{Category: DiffCategoryData, ID: "order", Change: DiffKindChanged}),
	}, nil)
	if err != nil {
		t.Fatalf("CheckClaims: %v", err)
	}
	if report.Status != ClaimStatusContended {
		t.Fatalf("status = %q, want contended", report.Status)
	}
	if report.OverlappedIdentities != 1 {
		t.Fatalf("overlappedIdentities = %d, want 1", report.OverlappedIdentities)
	}
	conflict := claimConflictFor(t, report, ClaimConflictSameIdentity, DiffCategoryData, "order")
	if len(conflict.Actors) != 2 || conflict.Actors[0] != "ai-b" || conflict.Actors[1] != "human-a" {
		t.Fatalf("actors = %v, want both sorted", conflict.Actors)
	}
	// The intended changes are kept, so "both rename" is distinguishable from
	// "one deletes".
	if len(conflict.Changes) != 2 {
		t.Fatalf("changes = %v, want one per actor", conflict.Changes)
	}
}

// An overlap between different intents is still an overlap, and the report says
// which intent each actor declared.
func TestClaimsKeepTheIntendedChanges(t *testing.T) {
	report, err := CheckClaims([]EditScope{
		claimScope("human-a", Claim{Category: DiffCategoryData, ID: "order", Change: DiffKindRemoved}),
		claimScope("ai-b", Claim{Category: DiffCategoryData, ID: "order", Change: DiffKindChanged}),
	}, nil)
	if err != nil {
		t.Fatalf("CheckClaims: %v", err)
	}
	conflict := claimConflictFor(t, report, ClaimConflictSameIdentity, DiffCategoryData, "order")
	joined := strings.Join(conflict.Changes, " ")
	if !strings.Contains(joined, "human-a:removed") || !strings.Contains(joined, "ai-b:changed") {
		t.Fatalf("changes = %v, want both intents named with their actor", conflict.Changes)
	}
}

// A claim on an identity the merge left in conflict is reported: it is not
// writable until someone resolves it.
func TestClaimsOnUnresolvedIdentitiesAreReported(t *testing.T) {
	conflicted := []MergeConflict{{
		Category: DiffCategoryData, ID: "order", Kind: MergeConflictModifyModify,
	}}
	report, err := CheckClaims([]EditScope{
		claimScope("human-a", Claim{Category: DiffCategoryData, ID: "order", Change: DiffKindChanged}),
	}, conflicted)
	if err != nil {
		t.Fatalf("CheckClaims: %v", err)
	}
	if report.Status != ClaimStatusContended {
		t.Fatalf("status = %q, want contended", report.Status)
	}
	if report.ConflictedClaims != 1 {
		t.Fatalf("conflictedClaims = %d, want 1", report.ConflictedClaims)
	}
	conflict := claimConflictFor(t, report, ClaimConflictConflictedIdentity, DiffCategoryData, "order")
	if len(conflict.Actors) != 1 || conflict.Actors[0] != "human-a" {
		t.Fatalf("actors = %v, want [human-a]", conflict.Actors)
	}
	// A single claimer is not an overlap between actors.
	if report.OverlappedIdentities != 0 {
		t.Fatalf("overlappedIdentities = %d, want 0", report.OverlappedIdentities)
	}
}

// An identity claimed by two actors AND left in conflict produces both findings,
// so a reader sees both the disagreement and the unresolved state.
func TestClaimsReportBothKindsForOneIdentity(t *testing.T) {
	conflicted := []MergeConflict{{
		Category: DiffCategoryData, ID: "order", Kind: MergeConflictModifyModify,
	}}
	report, err := CheckClaims([]EditScope{
		claimScope("human-a", Claim{Category: DiffCategoryData, ID: "order", Change: DiffKindChanged}),
		claimScope("ai-b", Claim{Category: DiffCategoryData, ID: "order", Change: DiffKindChanged}),
	}, conflicted)
	if err != nil {
		t.Fatalf("CheckClaims: %v", err)
	}
	if len(report.Conflicts) != 2 {
		t.Fatalf("conflicts = %+v, want both kinds", report.Conflicts)
	}
}

// Refusals: a scope with no actor, two scopes for one actor, an unknown change,
// an unknown category, and an empty identity.
func TestClaimsRefuseBadDeclarations(t *testing.T) {
	good := claimScope("human-a", Claim{Category: DiffCategoryData, ID: "order", Change: DiffKindChanged})
	for _, tc := range []struct {
		name   string
		scopes []EditScope
	}{
		{"no actor", []EditScope{{Claims: good.Claims}}},
		{"blank actor", []EditScope{{Actor: "  ", Claims: good.Claims}}},
		{"duplicate actor", []EditScope{good, good}},
		{"unknown change", []EditScope{claimScope("a", Claim{Category: DiffCategoryData, ID: "order", Change: "rename"})}},
		{"unknown category", []EditScope{claimScope("a", Claim{Category: "nonsense", ID: "order", Change: DiffKindChanged})}},
		{"empty identity", []EditScope{claimScope("a", Claim{Category: DiffCategoryData, ID: " ", Change: DiffKindChanged})}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := CheckClaims(tc.scopes, nil); err == nil {
				t.Fatalf("%s was accepted", tc.name)
			}
		})
	}
}

// The vocabularies are closed sets.
func TestClaimVocabulariesAreClosed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		set   map[string]struct{}
	}{
		{"ClaimConflictSameIdentity", ClaimConflictSameIdentity, claimConflictKinds},
		{"ClaimConflictConflictedIdentity", ClaimConflictConflictedIdentity, claimConflictKinds},
		{"ClaimStatusClear", ClaimStatusClear, claimStatuses},
		{"ClaimStatusContended", ClaimStatusContended, claimStatuses},
	} {
		if tc.value == "" {
			t.Fatalf("%s is empty", tc.name)
		}
		if _, ok := tc.set[tc.value]; !ok {
			t.Fatalf("%s (%q) is not in its published set", tc.name, tc.value)
		}
	}
	if len(ClaimConflictKinds()) != 2 {
		t.Fatalf("ClaimConflictKinds() = %v, want two values", ClaimConflictKinds())
	}
	if len(ClaimStatuses()) != 2 {
		t.Fatalf("ClaimStatuses() = %v, want two values", ClaimStatuses())
	}
}

// The report states that claims are declarations, not enforcement.
func TestClaimsStateTheirAuthorityLimits(t *testing.T) {
	report, err := CheckClaims([]EditScope{
		claimScope("human-a", Claim{Category: DiffCategoryData, ID: "order", Change: DiffKindChanged}),
	}, nil)
	if err != nil {
		t.Fatalf("CheckClaims: %v", err)
	}
	if report.SchemaVersion != "tei.three-element.claims/v0" {
		t.Fatalf("schemaVersion = %q", report.SchemaVersion)
	}
	limits := strings.Join(ClaimAuthorityLimits(), "\n")
	for _, need := range []string{
		"claims-are-declarations-not-enforcement",
		"a-writer-that-does-not-consult-claims-is-not-excluded",
		"overlap-is-reported-not-resolved",
		"claim-check-does-not-authorize-a-write",
	} {
		if !strings.Contains(limits, need) {
			t.Errorf("ClaimAuthorityLimits does not state %q", need)
		}
	}
	if strings.Join(report.AuthorityLimits, "\n") != limits {
		t.Fatalf("the report does not carry the published limits")
	}
}

// The identifiers are sorted, so two runs over the same scopes give the same
// answer.
func TestClaimsAreDeterministic(t *testing.T) {
	scopes := []EditScope{
		claimScope("b", Claim{Category: DiffCategoryData, ID: "z", Change: DiffKindChanged},
			Claim{Category: DiffCategoryData, ID: "a", Change: DiffKindChanged}),
		claimScope("a", Claim{Category: DiffCategoryData, ID: "a", Change: DiffKindRemoved}),
	}
	first, err := CheckClaims(scopes, nil)
	if err != nil {
		t.Fatalf("CheckClaims: %v", err)
	}
	for i := 0; i < 3; i++ {
		again, err := CheckClaims(scopes, nil)
		if err != nil {
			t.Fatalf("CheckClaims: %v", err)
		}
		if again.OverlappedIdentities != first.OverlappedIdentities ||
			len(again.Conflicts) != len(first.Conflicts) {
			t.Fatalf("run %d differs from the first", i+2)
		}
		if again.Conflicts[0].ID != first.Conflicts[0].ID {
			t.Fatalf("the conflict order is not stable")
		}
	}
}

package sharedacceptance

import (
	"testing"

	"tei/internal/threeelement"
)

// An explicit decision to keep the base header permits the independent Data
// rename. Choosing a changed header does not: the mapper cannot express it.
// Unanswered conflicts are covered separately by the open-conflict tests.
func TestResolutionMappingHonorsExplicitHeaderChoice(t *testing.T) {
	for _, tc := range []struct {
		choice string
		name   string
	}{
		{threeelement.ReviewChoiceOmit, "Base name"},
		{threeelement.ReviewChoiceKeepOurs, "Ours name"},
		{threeelement.ReviewChoiceKeepTheirs, "Theirs name"},
	} {
		t.Run(tc.choice, func(t *testing.T) {
			base := mappingModel(mappingData("sales.order", "Order"))
			ours := mappingModel(mappingData("sales.order", "order"))
			theirs := mappingModel(mappingData("sales.order", "Order"))
			base.Name, ours.Name, theirs.Name = "Base name", "Ours name", "Theirs name"
			merge := threeelement.MergeModels(base, ours, theirs)
			if len(merge.Conflicts) != 1 || merge.Conflicts[0].Category != threeelement.DiffCategoryModel ||
				merge.Conflicts[0].ID != "name" || merge.Merged.Name != base.Name {
				t.Fatalf("unexpected merge: %+v", merge)
			}
			aggregation, err := threeelement.AggregateReviews(merge, []threeelement.MergeReview{{
				Reviewer: "reviewer",
				Decisions: []threeelement.ReviewDecision{{
					Category: threeelement.DiffCategoryModel, ID: "name", Choice: tc.choice,
				}},
			}})
			if err != nil {
				t.Fatal(err)
			}
			resolution, err := threeelement.ResolveReviews(merge, ours, theirs, aggregation)
			if err != nil {
				t.Fatal(err)
			}
			if resolution.Resolved.Name != tc.name || len(resolution.Unresolved) != 0 ||
				len(resolution.Applied) != 1 || resolution.Applied[0].Choice != tc.choice ||
				resolution.Applied[0].Category != threeelement.DiffCategoryModel || resolution.Applied[0].ID != "name" {
				t.Fatalf("unexpected resolution: %+v", resolution)
			}
			candidate, inexpressible, err := MapResolutionToCandidate(mappingDeclaration(base), merge, aggregation, resolution, base, resolution.Resolved)
			if err != nil {
				t.Fatal(err)
			}
			if tc.choice == threeelement.ReviewChoiceOmit {
				if candidate.ID == "" || len(inexpressible) != 0 || len(candidate.Delta) != 1 || len(candidate.Evidence) != 1 {
					t.Fatalf("explicit omission must preserve the independent rename: %+v / %+v", candidate, inexpressible)
				}
				op := candidate.Delta[0]
				if op.Op != opSetSymbol || op.Kind != "data" || op.ID != "sales.order" || op.Symbol != "order" {
					t.Fatalf("unexpected rename: %+v", op)
				}
				return
			}
			want := InexpressibleDiff{Category: threeelement.DiffCategoryModel, ID: "name", Reason: "category-has-no-operation"}
			if candidate.ID != "" || len(candidate.Delta) != 0 || len(candidate.Evidence) != 0 ||
				len(inexpressible) != 1 || inexpressible[0] != want {
				t.Fatalf("unsupported header edit must refuse the whole candidate: %+v / %+v", candidate, inexpressible)
			}
		})
	}
}

// ModelID is in the diff envelope, not the changed-entry list. A valid Data
// rename must never conceal a ModelID change that the mapper cannot carry.
func TestResolutionMappingDoesNotDropModelIdentityChange(t *testing.T) {
	for _, tc := range []struct {
		name     string
		oursID   string
		theirsID string
		choice   string
		wantID   string
	}{
		{"unchanged", "base-model", "base-model", "", "base-model"},
		{"ours-only", "ours-model", "base-model", "", "ours-model"},
		{"theirs-only", "base-model", "theirs-model", "", "theirs-model"},
		{"both-identical", "new-model", "new-model", "", "new-model"},
		{"omit", "ours-model", "theirs-model", threeelement.ReviewChoiceOmit, "base-model"},
		{"keep-ours", "ours-model", "theirs-model", threeelement.ReviewChoiceKeepOurs, "ours-model"},
		{"keep-theirs", "ours-model", "theirs-model", threeelement.ReviewChoiceKeepTheirs, "theirs-model"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := mappingModel(mappingData("sales.order", "Order"))
			ours := mappingModel(mappingData("sales.order", "order"))
			theirs := mappingModel(mappingData("sales.order", "Order"))
			base.ModelID, ours.ModelID, theirs.ModelID = "base-model", tc.oursID, tc.theirsID
			merge := threeelement.MergeModels(base, ours, theirs)
			var reviews []threeelement.MergeReview
			if tc.choice != "" {
				if len(merge.Conflicts) != 1 || merge.Conflicts[0].Category != threeelement.DiffCategoryModel ||
					merge.Conflicts[0].ID != "modelId" || merge.Merged.ModelID != base.ModelID {
					t.Fatalf("unexpected identity conflict: %+v", merge)
				}
				reviews = []threeelement.MergeReview{{
					Reviewer: "reviewer",
					Decisions: []threeelement.ReviewDecision{{
						Category: threeelement.DiffCategoryModel, ID: "modelId", Choice: tc.choice,
					}},
				}}
			} else if len(merge.Conflicts) != 0 {
				t.Fatalf("unexpected conflict: %+v", merge.Conflicts)
			}
			aggregation, err := threeelement.AggregateReviews(merge, reviews)
			if err != nil {
				t.Fatal(err)
			}
			resolution, err := threeelement.ResolveReviews(merge, ours, theirs, aggregation)
			if err != nil {
				t.Fatal(err)
			}
			if resolution.Resolved.ModelID != tc.wantID || len(resolution.Unresolved) != 0 {
				t.Fatalf("unexpected identity resolution: %+v", resolution)
			}
			candidate, inexpressible, err := MapResolutionToCandidate(mappingDeclaration(base), merge, aggregation, resolution, base, resolution.Resolved)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantID == base.ModelID {
				if candidate.ID == "" || len(inexpressible) != 0 || len(candidate.Delta) != 1 || len(candidate.Evidence) != 1 {
					t.Fatalf("unchanged model identity must permit the independent rename: %+v / %+v", candidate, inexpressible)
				}
				op := candidate.Delta[0]
				if op.Op != opSetSymbol || op.Kind != "data" || op.ID != "sales.order" || op.Symbol != "order" {
					t.Fatalf("unexpected rename: %+v", op)
				}
				return
			}
			want := InexpressibleDiff{Category: threeelement.DiffCategoryModel, ID: "modelId", Reason: "category-has-no-operation"}
			if candidate.ID != "" || len(candidate.Delta) != 0 || len(candidate.Evidence) != 0 ||
				len(inexpressible) != 1 || inexpressible[0] != want {
				t.Fatalf("unsupported model identity must refuse the whole candidate: %+v / %+v", candidate, inexpressible)
			}
		})
	}
}

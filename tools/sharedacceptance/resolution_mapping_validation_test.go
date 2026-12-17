package sharedacceptance

import (
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// All three input models are valid. A conflicted Data is temporarily absent
// from the proposal, but a review may restore it. Only the actual resolved
// model's structural errors should block an otherwise expressible candidate.
func TestResolutionMappingRevalidatesTheResolvedModel(t *testing.T) {
	for _, tc := range []struct {
		choice string
		symbol string
	}{
		{threeelement.ReviewChoiceKeepOurs, "order"},
		{threeelement.ReviewChoiceKeepTheirs, "ORDER"},
		{threeelement.ReviewChoiceOmit, ""},
	} {
		t.Run(tc.choice, func(t *testing.T) {
			fixture := func(name string) threeelement.ThreeElementModel {
				model := mappingModel(mappingData("sales.order", name))
				model.FunctionElements = []threeelement.FunctionElement{{
					ID: "sales.lookup", Name: "Lookup",
					Operations: []threeelement.FunctionOperation{{DataID: "sales.order", Operations: "R"}},
				}}
				if !threeelement.ValidateModel(model).OK {
					t.Fatalf("input model is not structurally valid: %+v", model)
				}
				return model
			}
			base, ours, theirs := fixture("Order"), fixture("order"), fixture("ORDER")
			merge := threeelement.MergeModels(base, ours, theirs)
			if len(merge.Conflicts) != 1 || merge.Conflicts[0].Category != threeelement.DiffCategoryData ||
				merge.Conflicts[0].ID != "sales.order" || threeelement.ValidateModel(merge.Merged).OK {
				t.Fatalf("expected one Data conflict and an invalid incomplete proposal: %+v", merge)
			}
			aggregation, err := threeelement.AggregateReviews(merge, []threeelement.MergeReview{{
				Reviewer: "reviewer",
				Decisions: []threeelement.ReviewDecision{{
					Category: threeelement.DiffCategoryData, ID: "sales.order", Choice: tc.choice,
				}},
			}})
			if err != nil {
				t.Fatal(err)
			}
			resolution, err := threeelement.ResolveReviews(merge, ours, theirs, aggregation)
			if err != nil {
				t.Fatal(err)
			}
			if len(resolution.Unresolved) != 0 || len(resolution.Applied) != 1 ||
				resolution.Applied[0].Choice != tc.choice {
				t.Fatalf("expected the explicit decision to settle the conflict: %+v", resolution)
			}
			candidate, inexpressible, err := MapResolutionToCandidate(mappingDeclaration(base), merge, aggregation, resolution, base, resolution.Resolved)
			if tc.symbol == "" {
				if err == nil || !strings.Contains(err.Error(), "the resolved model has structural errors") ||
					!strings.Contains(err.Error(), "UNKNOWN_OPERATION_TARGET") {
					t.Fatalf("expected resolved structural error, got %v / %+v", err, inexpressible)
				}
				if candidate.ID != "" || len(candidate.Delta) != 0 || len(candidate.Evidence) != 0 || len(inexpressible) != 0 {
					t.Fatalf("invalid resolved model produced a candidate or mapping reason: %+v / %+v", candidate, inexpressible)
				}
				return
			}
			if err != nil || len(inexpressible) != 0 || candidate.ID == "" ||
				len(candidate.Delta) != 1 || len(candidate.Evidence) != 1 {
				t.Fatalf("restoring the Data should permit the rename: %+v / %+v / %v", candidate, inexpressible, err)
			}
			op := candidate.Delta[0]
			if op.Op != opSetSymbol || op.Kind != "data" || op.ID != "sales.order" || op.Symbol != tc.symbol {
				t.Fatalf("unexpected rename: %+v", op)
			}
		})
	}
}

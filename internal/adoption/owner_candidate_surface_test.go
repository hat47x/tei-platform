package adoption_test

import (
	"strings"
	"testing"

	"tei/internal/adoption"
)

// TestTheModelTableHandoffNamesTheSurfaceThatHoldsTheCandidate fixes the
// handoff of the step that says "model this table".
//
// The candidate that exists for an unadopted table is the PROJECTION of the
// observed catalog. It is not in the World and was never written into a
// Source, so the candidate-review surface does not hold it: the candidates
// there come from the Workspace's own knowledge context. A handoff that names
// only that surface sends the caller to look for a candidate that is not
// there.
//
// The handoff therefore names the surface that holds the projection —
// `tei db-introspect -observed <snapshot> -semantic-source` — and says where
// the caller reads the snapshot path from, because the plan is computed from a
// snapshot and the path belongs to the caller.
func TestTheModelTableHandoffNamesTheSurfaceThatHoldsTheCandidate(t *testing.T) {
	plan := adoption.Build(emptyWorld(), schemaWithSingleTable("orders", "id"))
	if len(plan.Tables) != 1 {
		t.Fatalf("tables=%d, want 1", len(plan.Tables))
	}
	row := plan.Tables[0]
	if row.NextStep != adoption.StepModelTable {
		t.Fatalf("nextStep=%q, want model-table", row.NextStep)
	}

	// The projection surface is named, and it is followable.
	var projection *adoption.OwnerHandoff
	for i := range row.Owner {
		handoff := row.Owner[i]
		if handoff.Command != "tei db-introspect" {
			continue
		}
		if !strings.Contains(handoff.Carries, "-semantic-source") {
			t.Fatalf("the projection handoff does not say how to render the candidate: %+v", handoff)
		}
		projection = &handoff
	}
	if projection == nil {
		t.Fatalf("the model-table step names no surface that holds the projected candidate: %+v", row.Owner)
	}
	if !projection.Followable {
		t.Fatalf("the projection handoff is not followable: %+v", projection)
	}
	if projection.DoesNotCarry == "" {
		t.Fatalf("the projection handoff does not say what it leaves out: %+v", projection)
	}

	// The one value the caller must supply is named, and where to read it is
	// named too: the plan is computed from a snapshot the caller passed.
	found := false
	for _, argument := range projection.Arguments {
		if argument.Flag != "-observed" {
			continue
		}
		found = true
		if argument.ValueFrom == "" {
			t.Fatalf("the -observed argument does not say where to read its value: %+v", argument)
		}
	}
	if !found {
		t.Fatalf("the projection handoff does not name the -observed flag: %+v", projection.Arguments)
	}
}

// TestTheModelTableHandoffDoesNotPromiseAProjectionTheReviewSurfaceHolds
// fixes the other half: the review surface is still named (it is where a
// business-identity candidate is decided), but it must not claim to carry the
// projection. A handoff that promises a candidate the surface does not hold
// sends the caller to a place where the answer is absent.
func TestTheModelTableHandoffDoesNotPromiseAProjectionTheReviewSurfaceHolds(t *testing.T) {
	plan := adoption.Build(emptyWorld(), schemaWithSingleTable("orders", "id"))
	row := plan.Tables[0]

	found := false
	for _, handoff := range row.Owner {
		if handoff.Command != "tei knowledge-data-design-candidate-review" {
			continue
		}
		found = true
		if strings.Contains(handoff.Carries, "projected candidate Data") {
			t.Fatalf("the review handoff still claims to carry the projection: %+v", handoff)
		}
		if handoff.DoesNotCarry == "" {
			t.Fatalf("the review handoff does not say what it leaves out: %+v", handoff)
		}
	}
	if !found {
		t.Fatalf("the model-table step names no review surface: %+v", row.Owner)
	}
}

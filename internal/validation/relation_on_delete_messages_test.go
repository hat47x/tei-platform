package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// onDeleteTwoSidedWorld builds the smallest world with a relation on one side, a
// persistence mapping for its source, and whatever the test adds for its target.
func onDeleteTwoSidedWorld() ir.World {
	sourceID := core.CanonicalID("sales.order_line")
	targetID := core.CanonicalID("sales.order")
	return ir.World{
		Semantics: []semantic.Namespace{{
			Data: []semantic.Data{
				{
					ID: sourceID,
					Relations: []semantic.Relation{{
						ID:       core.CanonicalID("sales.order_line.order"),
						Symbol:   "order",
						Target:   targetID,
						OnDelete: "cascade",
					}},
				},
				{ID: targetID},
			},
		}},
		Persistence: []persistence.Mapping{{
			ID:           core.CanonicalID("sales_core.order_line"),
			SemanticData: sourceID,
			Table:        "public.od_line",
		}},
	}
}

// The message names the table the policy fails to reach. A reader who gets only
// the relation ID cannot tell which table to change.
func TestOnDeleteNamesTheTableItFailsToReach(t *testing.T) {
	w := onDeleteTwoSidedWorld()
	// Give the target a table so the report is about the policy, not coverage.
	w.Persistence = append(w.Persistence, persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.od_order",
	})
	out := ValidateRelationOnDeleteCorrespondence(w)
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one: %v", len(out), out)
	}
	if !containsString(out[0].Message, "public.od_line") {
		t.Fatalf("message=%q, want the table named", out[0].Message)
	}
}

// When the target has no table the message says so. The fix is to map the target,
// not to declare a foreign key that has nothing to point at, so a message that
// blames the declaration sends the author to the wrong place.
func TestOnDeleteSaysWhenTheTargetHasNoTable(t *testing.T) {
	w := onDeleteTwoSidedWorld()
	out := ValidateRelationOnDeleteCorrespondence(w)
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one: %v", len(out), out)
	}
	if !containsString(out[0].Message, "has no persistence mapping") {
		t.Fatalf("message=%q, want the missing target table named as the reason", out[0].Message)
	}
}

// A Data mapped twice reports once per table: each table that stores the Data
// could carry the foreign key, so each one that does not is a table where the
// policy is not enforced. Reading only the first mapping is the asymmetry the
// candidate-key check had.
func TestOnDeleteIsReportedForEveryTableOfTheSource(t *testing.T) {
	w := onDeleteTwoSidedWorld()
	w.Persistence = append(w.Persistence, persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order_line_copy"),
		SemanticData: core.CanonicalID("sales.order_line"),
		Table:        "public.od_line_copy",
	})
	w.Persistence = append(w.Persistence, persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.od_order",
	})
	out := ValidateRelationOnDeleteCorrespondence(w)
	if len(out) != 2 {
		t.Fatalf("diagnostics=%d, want one per source table: %v", len(out), out)
	}
	var tables []string
	for _, diagnostic := range out {
		tables = append(tables, diagnostic.Message)
	}
	if !strings.Contains(strings.Join(tables, "\n"), "public.od_line_copy") {
		t.Fatalf("messages=%v, want the second source table named", tables)
	}
}

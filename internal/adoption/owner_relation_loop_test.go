package adoption_test

import (
	"strings"
	"testing"

	"tei/internal/adoption"
)

// TestTheRelationStoreHandoffNamesWhereTheFreshSnapshotGoes applies the same
// return-path rule the table steps follow (#7470) to the relation step: the
// store-relation handoff names the catalog read, and a fresh read only closes
// the loop when its snapshot is handed back to `tei adoption-plan -observed`.
func TestTheRelationStoreHandoffNamesWhereTheFreshSnapshotGoes(t *testing.T) {
	plan := adoption.BuildRelations(relationWorld(), relationSchema())
	var found *adoption.RelationAdoption
	for i := range plan.Relations {
		if plan.Relations[i].NextStep == adoption.RelationStepStoreRelation {
			found = &plan.Relations[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("no store-relation step was produced by the fixture: %+v", plan.Relations)
	}
	if len(found.Owner) == 0 {
		t.Fatal("the store-relation step names no owner")
	}
	handoff := found.Owner[0]
	if handoff.Command != "tei db-introspect" {
		t.Fatalf("command=%q, want the catalog read", handoff.Command)
	}
	if !strings.Contains(handoff.Carries, "adoption-plan -observed") {
		t.Fatalf("the handoff does not name where the fresh snapshot goes: %+v", handoff)
	}
	namesReturnPath := false
	for _, argument := range handoff.Arguments {
		if argument.Flag == "-observed" && argument.ValueFrom != "" {
			namesReturnPath = true
		}
	}
	if !namesReturnPath {
		t.Fatalf("the handoff does not name -observed with a stated source: %+v", handoff.Arguments)
	}
	if !handoff.Followable {
		t.Fatalf("the handoff is not followable: %+v", handoff)
	}
}

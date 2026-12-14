package adoption_test

import (
	"strings"
	"testing"

	"tei/internal/adoption"
	"tei/internal/database/physical"
)

// TestTheReReadHandoffNamesWhereTheFreshSnapshotGoes fixes the return path of
// the observe/author gate handoff.
//
// The next-actions slice hands an author/observe gate to `tei db-introspect`,
// which was followable but ended in mid-air: the fresh snapshot it writes is
// exactly what this plan reads as -observed, and a handoff that named the read
// without naming the return path let a caller re-read and learn nothing new.
// The handoff now says the loop closes through
// `tei adoption-plan -observed <snapshot>`.
//
// The fixture maps a Data with a candidate key to a table whose observation
// carries a column the mapping does not declare: the drift makes the stage
// report name columns-reconciled, whose gate a declaration closes and a
// re-read confirms 窶・the action is author.
func TestTheReReadHandoffNamesWhereTheFreshSnapshotGoes(t *testing.T) {
	report := adoption.BuildNextActions(adoption.BuildStages(
		worldWithMappedData("public_order_lines", "public.order_lines", "order_id"),
		schemaWithDriftedTable()))
	var found *adoption.NextAction
	for i := range report.Actions {
		if report.Actions[i].Action == adoption.ActionAuthor {
			found = &report.Actions[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("no author action was produced: %+v", report.Actions)
	}
	if len(found.Owner) == 0 {
		t.Fatal("the author action names no owner")
	}
	handoff := found.Owner[0]
	if handoff.Command != "tei db-introspect" {
		t.Fatalf("command=%q, want the catalog read", handoff.Command)
	}
	// The return path is named in the carries sentence.
	if !strings.Contains(handoff.Carries, "adoption-plan -observed") {
		t.Fatalf("the handoff does not name where the fresh snapshot goes: %+v", handoff)
	}
	// And as a machine-checkable argument: the caller can concatenate the
	// flags this row knows instead of re-deriving the chain.
	if !handoffNamesObservedReturnPath(handoff) {
		t.Fatalf("the handoff does not name -observed with a stated source: %+v", handoff.Arguments)
	}
	if !handoff.Followable {
		t.Fatalf("the handoff is not followable: %+v", handoff)
	}
}

// TestTheOwnerDecisionHandoffStaysAnOwnerDecision keeps the boundary the
// business-key gate draws: its handoff names the review surface, not a read,
// because re-reading will never name the business key. The loop fix must not
// leak into it.
func TestTheOwnerDecisionHandoffStaysAnOwnerDecision(t *testing.T) {
	report := adoption.BuildNextActions(adoption.BuildStages(worldMappedWithoutKey("public_audit_log", "public.audit_log", "at"),
		schemaWithSingleTable("audit_log", "at")))
	for i := range report.Actions {
		action := report.Actions[i]
		if action.Action != adoption.ActionAskOwner {
			continue
		}
		if len(action.Owner) == 0 {
			t.Fatal("the ask-owner action names no owner")
		}
		if strings.Contains(action.Owner[0].Carries, "adoption-plan -observed") {
			t.Fatalf("the owner-decision handoff claims a re-read loop it cannot have: %+v", action.Owner[0])
		}
	}
}

// schemaWithDriftedTable is the observation the fixture maps against: the
// Mapping declares order_id, and this table does not have that column. Under
// #6964 C2 drift is exactly this direction — a declared column the catalog
// lacks — so the plan reports drift and the gate is columns-reconciled. (An
// observed column the Mapping does not declare is a fact, not drift.)
func schemaWithDriftedTable() physical.SchemaSnapshot {
	return physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "public", Name: "order_lines", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "line_no", PhysicalType: "int8", Nullable: false, Ordinal: 1},
				},
				PrimaryKey: []string{"line_no"},
			},
		},
	}
}

// handoffNamesObservedReturnPath reports whether the handoff's arguments carry
// -observed with a stated source for its value.
func handoffNamesObservedReturnPath(handoff adoption.OwnerHandoff) bool {
	for _, argument := range handoff.Arguments {
		if argument.Flag == "-observed" && argument.ValueFrom != "" {
			return true
		}
	}
	return false
}

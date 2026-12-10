package adoption_test

import (
	"testing"

	"tei/internal/adoption"
	"tei/internal/releaseplan"
)

// The expectations here are hand-decided from the stage entries the fixtures
// produce, not read back from the report:
//
//	candidate-only table      -> expand + accepted-data-and-mapping -> author
//	drifted table             -> transition + columns-reconciled    -> author
//	mapped, no business key   -> populate + accepted-business-key   -> ask-owner
//	modelled table            -> contract, no gate                  -> none
//	undecidable table         -> verify, no gate                    -> observe

func nextActionsByObject(report adoption.NextActionsReport) map[string]adoption.NextAction {
	rows := map[string]adoption.NextAction{}
	for _, action := range report.Actions {
		rows[action.Aspect+"|"+action.Object] = action
	}
	return rows
}

// TestNextActionSchemaVersionIsTheWireValue pins the literal.
func TestNextActionSchemaVersionIsTheWireValue(t *testing.T) {
	if adoption.NextActionSchemaVersion != "tei.adoption.next-actions/v0" {
		t.Fatalf("NextActionSchemaVersion=%q, want the published wire value",
			adoption.NextActionSchemaVersion)
	}
}

// TestNextActionSeparatesWhoActs is the point of this slice: a caller deciding
// what to schedule needs to know whether the work is its own or the Owner's.
func TestNextActionSeparatesWhoActs(t *testing.T) {
	stages := adoption.BuildStages(adoptedWorld(), legacySchema())
	report := adoption.BuildNextActions(stages)
	rows := nextActionsByObject(report)

	// Nothing accepted claims orders: the caller can author a declaration.
	orders := rows["tables|public.orders"]
	if orders.Action != adoption.ActionAuthor {
		t.Fatalf("orders action=%q, want author (reasons=%v)", orders.Action, orders.Reasons)
	}
	if orders.Gate != adoption.GateAcceptedDataAndMapping {
		t.Fatalf("orders gate=%q", orders.Gate)
	}

	// Drift: the caller reconciles the declaration. shipments declares a column
	// the catalog does not have, which is the drift direction under #6964 C2.
	lines := rows["tables|public.shipments"]
	if lines.Action != adoption.ActionAuthor {
		t.Fatalf("shipments action=%q, want author (reasons=%v)", lines.Action, lines.Reasons)
	}
	if lines.Gate != adoption.GateColumnsReconciled {
		t.Fatalf("shipments gate=%q", lines.Gate)
	}

	// order_lines is modelled (the extra observed column is a fact, not drift)
	// but has no accepted business key, so the only way forward is an Owner
	// decision.
	orderLines := rows["tables|public.order_lines"]
	if orderLines.Action != adoption.ActionAskOwner {
		t.Fatalf("order_lines action=%q, want ask-owner (reasons=%v)", orderLines.Action, orderLines.Reasons)
	}

	// Undecidable: only another read can decide. old_orders' Mapping points at
	// Data the World never declared, so its coverage cannot be decided.
	archive := rows["tables|public.old_orders"]
	if archive.Action != adoption.ActionObserve {
		t.Fatalf("old_orders action=%q, want observe (reasons=%v)", archive.Action, archive.Reasons)
	}

	// Fully adopted: nothing outstanding.
	customers := rows["tables|public.customers"]
	if customers.Action != adoption.ActionNone {
		t.Fatalf("customers action=%q, want none (reasons=%v)", customers.Action, customers.Reasons)
	}
}

// TestAskOwnerIsTheOnlyActionReReadingCannotUnblock is the rule that makes the
// slice useful. Re-reading the catalog is cheap; asking the Owner is not. An
// object whose gate is a decision must not be reported as "author".
func TestAskOwnerIsTheOnlyActionReReadingCannotUnblock(t *testing.T) {
	// relationWorld declares Data with no candidate key, so its mapped tables sit
	// at the business-key gate.
	stages := adoption.BuildStages(relationWorld(), relationSchema())
	report := adoption.BuildNextActions(stages)

	found := false
	for _, action := range report.Actions {
		if action.Gate != adoption.GateAcceptedBusinessKey {
			// Every non-decision gate must be authorable, never "ask-owner".
			if action.Action == adoption.ActionAskOwner {
				t.Fatalf("%s: action=ask-owner for gate %q, which a declaration can close",
					action.Object, action.Gate)
			}
			continue
		}
		found = true
		if action.Action != adoption.ActionAskOwner {
			t.Fatalf("%s: business-key gate reported as %q, want ask-owner", action.Object, action.Action)
		}
		if len(action.Owner) == 0 {
			t.Fatalf("%s: ask-owner names no surface to ask", action.Object)
		}
	}
	if !found {
		t.Fatal("no fixture produced the business-key gate, so the decision branch was never exercised")
	}
}

// TestNextActionTotalsSumToActions keeps the counts honest.
func TestNextActionTotalsSumToActions(t *testing.T) {
	for _, stages := range []adoption.StageReport{
		adoption.BuildStages(adoptedWorld(), legacySchema()),
		adoption.BuildStages(relationWorld(), relationSchema()),
	} {
		report := adoption.BuildNextActions(stages)
		totals := report.Totals
		sum := totals.Observe + totals.Author + totals.AskOwner + totals.None
		if totals.Actions != len(report.Actions) {
			t.Fatalf("totals.actions=%d but %d rows", totals.Actions, len(report.Actions))
		}
		if sum != totals.Actions {
			t.Fatalf("action counts sum to %d, want %d (%+v)", sum, totals.Actions, totals)
		}
	}
}

// TestNextActionsCoverEveryStageEntry pins that the slice is a reduction of the
// stage report, not a filter: every object the stage report names appears here,
// so a caller reading only this slice does not miss an object.
func TestNextActionsCoverEveryStageEntry(t *testing.T) {
	stages := adoption.BuildStages(adoptedWorld(), legacySchema())
	report := adoption.BuildNextActions(stages)
	if len(report.Actions) != len(stages.Entries) {
		t.Fatalf("actions=%d but stage entries=%d", len(report.Actions), len(stages.Entries))
	}
	staged := map[string]bool{}
	for _, entry := range stages.Entries {
		staged[entry.Aspect+"|"+entry.Object] = true
	}
	for _, action := range report.Actions {
		if !staged[action.Aspect+"|"+action.Object] {
			t.Fatalf("%s appears in next-actions but not in the stage report", action.Object)
		}
	}
}

// TestNextActionMeaningCoversEveryAction keeps the slice self-describing.
func TestNextActionMeaningCoversEveryAction(t *testing.T) {
	report := adoption.BuildNextActions(adoption.BuildStages(adoptedWorld(), legacySchema()))
	meaning := map[adoption.ActionKind]adoption.ActionMeaning{}
	for _, item := range report.ActionMeaning {
		meaning[item.Action] = item
		if item.Means == "" || item.IsNot == "" {
			t.Fatalf("action %q has an incomplete meaning entry", item.Action)
		}
	}
	for _, action := range report.Actions {
		if _, ok := meaning[action.Action]; !ok {
			t.Fatalf("%s: action %q has no actionMeaning entry", action.Object, action.Action)
		}
	}
}

// TestNextActionNeverClaimsToHaveActed is the overclaim guard.
func TestNextActionNeverClaimsToHaveActed(t *testing.T) {
	report := adoption.BuildNextActions(adoption.BuildStages(adoptedWorld(), legacySchema()))
	want := map[string]bool{
		"next-actions-report-is-read-only-and-does-not-perform-the-action": true,
		"an-author-action-does-not-authorize-writing-a-declaration":        true,
		"an-ask-owner-action-is-not-an-owner-decision":                     true,
		"this-slice-does-not-schedule-or-order-the-work":                   true,
	}
	got := map[string]bool{}
	for _, limit := range report.AuthorityLimits {
		got[limit] = true
	}
	for key := range want {
		if !got[key] {
			t.Fatalf("authorityLimits is missing %q: %v", key, report.AuthorityLimits)
		}
	}
}

// TestNextActionDoesNotInventAnOrder pins that the slice reports groups, not a
// priority: ordering by impact would need business criticality that no
// observation in this repository carries.
func TestNextActionDoesNotInventAnOrder(t *testing.T) {
	report := adoption.BuildNextActions(adoption.BuildStages(relationWorld(), relationSchema()))
	// The report must not carry a rank or priority field at all; the check is
	// that every action's reasons describe the action and never a ranking.
	for _, action := range report.Actions {
		for _, reason := range action.Reasons {
			if reason == "highest-priority" || reason == "ranked" || reason == "first" {
				t.Fatalf("%s: reason %q reads as a ranking", action.Object, reason)
			}
		}
	}
	// And the stage field must be a real release-plan phase.
	known := map[releaseplan.Phase]bool{}
	for _, phase := range releaseplan.Phases {
		known[phase] = true
	}
	for _, action := range report.Actions {
		if !known[releaseplan.Phase(action.Stage)] {
			t.Fatalf("%s: stage=%q is not a release-plan phase", action.Object, action.Stage)
		}
	}
}

// TestUndecidableCoverageIsNotFinished is the regression case for a bug this
// slice had: an object the stage report could not place carries no next stage
// and no gate, and reading that absence as "nothing outstanding" reported
// undecidable coverage as done. An entry with no stage means the observation
// could not decide, which is the opposite of finished (#6964 C5).
func TestUndecidableCoverageIsNotFinished(t *testing.T) {
	stages := adoption.BuildStages(adoptedWorld(), legacySchema())
	var unplacedEntries int
	for _, entry := range stages.Entries {
		if entry.Stage != "" {
			continue
		}
		unplacedEntries++
		// The entry really has neither a next stage nor a gate, which is why the
		// naive "no next stage means done" reading was wrong.
		if entry.NextStage != "" {
			t.Fatalf("%s: unplaced entry carries nextStage=%q", entry.Object, entry.NextStage)
		}
		if entry.GateKind != "" {
			t.Fatalf("%s: unplaced entry carries gateKind=%q", entry.Object, entry.GateKind)
		}
	}

	report := adoption.BuildNextActions(stages)
	rows := nextActionsByObject(report)
	if rows["tables|public.old_orders"].Action != adoption.ActionObserve {
		t.Fatalf("undecidable table action=%q, want observe", rows["tables|public.old_orders"].Action)
	}
	if unplacedEntries == 0 {
		t.Fatal("the fixture produced no unplaceable entry, so this regression is not exercised")
	}
	// And the totals must not count it as done.
	if report.Totals.None >= len(stages.Entries) {
		t.Fatalf("totals=%+v counts every entry as none, including the undecidable one", report.Totals)
	}
}

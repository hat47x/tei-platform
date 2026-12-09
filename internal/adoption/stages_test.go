package adoption_test

import (
	"strings"
	"testing"

	"tei/internal/adoption"
	"tei/internal/releaseplan"
)

// These tests pin the reading of the release-plan phases against an existing
// system: a coverage state maps to exactly one stage, the mapping is stated in
// stageMeaning, and a stage never asserts that a migration step ran.

func stagesByObject(plan adoption.StageReport) map[string]adoption.StageEntry {
	rows := map[string]adoption.StageEntry{}
	for _, entry := range plan.Entries {
		rows[entry.Aspect+"|"+entry.Object] = entry
	}
	return rows
}

// TestStageSchemaVersionIsTheWireValue pins the literal, not the Go constant.
func TestStageSchemaVersionIsTheWireValue(t *testing.T) {
	if adoption.StageSchemaVersion != "tei.adoption.stages/v0" {
		t.Fatalf("StageSchemaVersion=%q, want the published wire value", adoption.StageSchemaVersion)
	}
}

// TestStageMappingUsesTheExistingPhaseVocabulary pins that the report reuses the
// release-plan phases instead of inventing a second stage language. A new word
// here would force every consumer to learn two vocabularies for one migration.
func TestStageMappingUsesTheExistingPhaseVocabulary(t *testing.T) {
	plan := adoption.BuildStages(adoptedWorld(), legacySchema())
	accepted := map[releaseplan.Phase]bool{}
	for _, phase := range releaseplan.Phases {
		accepted[phase] = true
	}
	for _, entry := range plan.Entries {
		// An entry the observation could not place carries no stage at all; that
		// is a stated position, not a missing one (#6964 C5).
		if entry.Stage != "" && !accepted[entry.Stage] {
			t.Fatalf("%s: stage %q is not a release-plan phase", entry.Object, entry.Stage)
		}
		if entry.NextStage != "" && !accepted[entry.NextStage] {
			t.Fatalf("%s: nextStage %q is not a release-plan phase", entry.Object, entry.NextStage)
		}
	}
}

// TestStageMeaningCoversEveryPhaseUsed keeps the report self-describing: every
// stage it can emit has a stated meaning and a stated non-claim. A stage whose
// meaning is only implied would let a reader supply their own.
func TestStageMeaningCoversEveryPhaseUsed(t *testing.T) {
	plan := adoption.BuildStages(adoptedWorld(), legacySchema())
	meaning := map[releaseplan.Phase]adoption.StageMeaning{}
	for _, item := range plan.StageMeaning {
		meaning[item.Stage] = item
		if item.Means == "" {
			t.Fatalf("stage %q has no stated meaning", item.Stage)
		}
		if item.IsNot == "" {
			t.Fatalf("stage %q has no stated non-claim", item.Stage)
		}
	}
	for _, entry := range plan.Entries {
		if entry.Stage == "" {
			// An unplaced entry states its position as "no stage": the coverage
			// column and the reasons carry the condition, and there is no phase
			// whose meaning it borrows (#6964 C5).
			continue
		}
		if _, ok := meaning[entry.Stage]; !ok {
			t.Fatalf("%s: stage %q has no stageMeaning entry", entry.Object, entry.Stage)
		}
	}
	// Every release-plan phase the report can emit must be covered, not only the
	// ones this fixture happens to produce. `verify` is not emitted as a stage
	// any more (an unplaceable object carries no stage), so it carries no
	// meaning here either: a meaning for a stage nothing emits is a reading a
	// reader could apply to a value the report never writes.
	for phase := range meaning {
		emitted := false
		for _, entry := range plan.Entries {
			if entry.Stage == phase || entry.NextStage == phase {
				emitted = true
				break
			}
		}
		if !emitted && phase != releaseplan.PhaseExpand && phase != releaseplan.PhasePopulate &&
			phase != releaseplan.PhaseTransition && phase != releaseplan.PhaseRollout &&
			phase != releaseplan.PhaseContract && phase != releaseplan.PhaseOther {
			t.Fatalf("stageMeaning names phase %q that no entry emits and no fixed reading covers", phase)
		}
	}
}

// TestStagePerCoverageState pins one table per state and one relation per state,
// with the stage hand-decided from the fixture description.
func TestStagePerCoverageState(t *testing.T) {
	plan := adoption.BuildStages(adoptedWorld(), legacySchema())
	rows := stagesByObject(plan)

	// customers: fully modelled, key accepted -> only retirement remains.
	customers := rows["tables|public.customers"]
	if customers.Coverage != string(adoption.CoverageModelled) {
		t.Fatalf("customers coverage=%q", customers.Coverage)
	}
	if customers.Stage != releaseplan.PhaseContract {
		t.Fatalf("customers stage=%q, want contract (reasons=%v)", customers.Stage, customers.Reasons)
	}

	// order_lines: modelled, but the Owner never named its business key, so the
	// table stays at populate (fill the key) rather than reaching contract.
	orderLines := rows["tables|public.order_lines"]
	if orderLines.Stage != releaseplan.PhasePopulate {
		t.Fatalf("order_lines stage=%q, want populate (reasons=%v)", orderLines.Stage, orderLines.Reasons)
	}
	if orderLines.Gate == "" {
		t.Fatalf("order_lines has no gate; a next stage without a gate reads as automatic")
	}

	// shipments: the Mapping declares a column the catalog lacks -> transition.
	shipments := rows["tables|public.shipments"]
	if shipments.Stage != releaseplan.PhaseTransition {
		t.Fatalf("shipments stage=%q, want transition (reasons=%v)", shipments.Stage, shipments.Reasons)
	}

	// orders: nothing accepted -> expand.
	orders := rows["tables|public.orders"]
	if orders.Stage != releaseplan.PhaseExpand {
		t.Fatalf("orders stage=%q, want expand (reasons=%v)", orders.Stage, orders.Reasons)
	}
	if orders.NextStage != releaseplan.PhasePopulate {
		t.Fatalf("orders nextStage=%q, want populate", orders.NextStage)
	}

	// customer_archive: two Mappings partition the view, so the union covers it
	// and nothing adoption-wise remains -> contract.
	archive := rows["tables|public.customer_archive"]
	if archive.Stage != releaseplan.PhaseContract {
		t.Fatalf("customer_archive stage=%q, want contract (reasons=%v)", archive.Stage, archive.Reasons)
	}

	// old_orders: the Mapping points at undeclared Data, so the observation
	// cannot place the table: no stage, no next stage, no gate.
	oldOrders := rows["tables|public.old_orders"]
	if oldOrders.Stage != "" {
		t.Fatalf("old_orders stage=%q, want none (reasons=%v)", oldOrders.Stage, oldOrders.Reasons)
	}
	if oldOrders.NextStage != "" {
		t.Fatalf("old_orders nextStage=%q; undecidable coverage must not name a next stage", oldOrders.NextStage)
	}
	if oldOrders.GateKind != "" {
		t.Fatalf("old_orders gateKind=%q; an unplaceable row has no gate", oldOrders.GateKind)
	}
}

// TestStageTotalsSumToEntries keeps the counts honest.
func TestStageTotalsSumToEntries(t *testing.T) {
	plan := adoption.BuildStages(adoptedWorld(), legacySchema())
	totals := plan.Totals
	sum := totals.Expand + totals.Populate + totals.Transition +
		totals.Rollout + totals.Contract
	if totals.Entries != len(plan.Entries) {
		t.Fatalf("totals.entries=%d but %d rows", totals.Entries, len(plan.Entries))
	}
	// An entry the observation could not place carries no stage, so it is
	// counted in Unplaced rather than in a stage bucket. The two counts must
	// still account for every row: a row that is neither staged nor explicitly
	// unplaced would be progress a consumer cannot see.
	if sum+totals.Unplaced != totals.Entries {
		t.Fatalf("stage counts (%d) plus unplaced (%d) sum to %d, want %d (%+v)",
			sum, totals.Unplaced, sum+totals.Unplaced, totals.Entries, totals)
	}
	unplacedEntries := 0
	for _, entry := range plan.Entries {
		if entry.Stage == "" {
			unplacedEntries++
		}
	}
	if totals.Unplaced != unplacedEntries {
		t.Fatalf("totals.unplaced=%d but %d entries carry no stage", totals.Unplaced, unplacedEntries)
	}
}

// TestStageCoversTablesAndRelationsTogether pins that the staged report is the
// whole existing system in one list, not only the tables: a caller asking
// "where is this system" needs both.
func TestStageCoversTablesAndRelationsTogether(t *testing.T) {
	plan := adoption.BuildStages(relationWorld(), relationSchema())
	aspects := map[string]int{}
	for _, entry := range plan.Entries {
		aspects[entry.Aspect]++
	}
	if aspects["tables"] == 0 {
		t.Fatal("no table entries in the staged report")
	}
	if aspects["relations"] == 0 {
		t.Fatal("no relation entries in the staged report")
	}
}

// TestStageNeverClaimsAStageRan is the overclaim guard: the report is a reading
// of coverage, so it must carry the limits that say a stage is a position, not
// an executed step.
func TestStageNeverClaimsAStageRan(t *testing.T) {
	plan := adoption.BuildStages(adoptedWorld(), legacySchema())
	want := map[string]bool{
		"a-stage-is-a-position-in-the-plan-not-evidence-that-a-step-ran": true,
		"stage-labels-do-not-authorize-ddl-dml-or-owner-acceptance":      true,
		"a-report-is-not-evidence-that-a-migration-was-applied":          true,
	}
	got := map[string]bool{}
	for _, limit := range plan.AuthorityLimits {
		got[limit] = true
	}
	for key := range want {
		if !got[key] {
			t.Fatalf("authorityLimits is missing %q: %v", key, plan.AuthorityLimits)
		}
	}
}

// TestEveryWaitingEntryNamesAGateKind pins that a gate is a name a caller can
// test, not only prose. An entry that names a NextStage but no GateKind leaves
// the caller matching English to learn what it is waiting on.
func TestEveryWaitingEntryNamesAGateKind(t *testing.T) {
	known := map[adoption.GateKind]bool{}
	for _, kind := range adoption.GateKinds() {
		known[kind] = true
	}
	if len(known) == 0 {
		t.Fatal("GateKinds is empty")
	}
	// Cover both vocabularies: a table fixture and a relation fixture.
	plans := []adoption.StageReport{
		adoption.BuildStages(adoptedWorld(), legacySchema()),
		adoption.BuildStages(relationWorld(), relationSchema()),
	}
	seen := map[adoption.GateKind]bool{}
	for _, plan := range plans {
		for _, entry := range plan.Entries {
			if entry.NextStage == "" {
				// A finished or undecidable entry has no next stage, so no gate.
				if entry.GateKind != "" {
					t.Fatalf("%s: nextStage is empty but gateKind=%q", entry.Object, entry.GateKind)
				}
				continue
			}
			if entry.GateKind == "" {
				t.Fatalf("%s: nextStage=%q but no gateKind", entry.Object, entry.NextStage)
			}
			if !known[entry.GateKind] {
				t.Fatalf("%s: gateKind=%q is not in GateKinds", entry.Object, entry.GateKind)
			}
			if entry.Gate == "" {
				t.Fatalf("%s: gateKind=%q but no gate sentence", entry.Object, entry.GateKind)
			}
			seen[entry.GateKind] = true
		}
	}
	// The fixtures must reach more than one gate, or this test proves only one
	// branch. Both aspects and several states are present, so several gates are.
	if len(seen) < 4 {
		t.Fatalf("only %d distinct gate kinds were produced (%v); the fixtures no longer cover the vocabulary",
			len(seen), seen)
	}
}

// TestOnlyTheBusinessKeyGateNeedsAnOwnerDecision pins the distinction a caller
// acts on: re-reading can satisfy most gates, but naming a business key is a
// decision. A caller that re-reads against the business-key gate would loop
// forever, and a caller that escalates every gate would ask the Owner for work
// the caller could do.
func TestOnlyTheBusinessKeyGateNeedsAnOwnerDecision(t *testing.T) {
	for _, kind := range adoption.GateKinds() {
		want := kind == adoption.GateAcceptedBusinessKey
		if got := adoption.GateNeedsAnOwnerDecision(kind); got != want {
			t.Fatalf("gate %q: needsOwnerDecision=%t, want %t", kind, got, want)
		}
	}

	// The exported predicate must agree with what the report actually says.
	plans := []adoption.StageReport{
		adoption.BuildStages(adoptedWorld(), legacySchema()),
		adoption.BuildStages(relationWorld(), relationSchema()),
	}
	foundBusinessKeyGate := false
	for _, plan := range plans {
		for _, entry := range plan.Entries {
			if entry.GateKind == "" {
				continue
			}
			want := adoption.GateNeedsAnOwnerDecision(entry.GateKind)
			if entry.GateNeedsOwnerDecision != want {
				t.Fatalf("%s: report says needsOwnerDecision=%t for %q, predicate says %t",
					entry.Object, entry.GateNeedsOwnerDecision, entry.GateKind, want)
			}
			if entry.GateKind == adoption.GateAcceptedBusinessKey {
				foundBusinessKeyGate = true
				if !entry.GateNeedsOwnerDecision {
					t.Fatalf("%s: business-key gate does not require an Owner decision", entry.Object)
				}
			}
		}
	}
	if !foundBusinessKeyGate {
		t.Fatal("no fixture produced the business-key gate, so the decision branch was never exercised")
	}
}

// TestFinishedEntriesNameNoGate pins that a done object does not carry a gate:
// naming one would read as "there is still something to wait for".
func TestFinishedEntriesNameNoGate(t *testing.T) {
	plan := adoption.BuildStages(adoptedWorld(), legacySchema())
	for _, entry := range plan.Entries {
		if entry.Stage != releaseplan.PhaseContract {
			continue
		}
		if entry.GateKind != "" || entry.Gate != "" || entry.NextStage != "" {
			t.Fatalf("%s is at contract but carries nextStage=%q gate=%q gateKind=%q",
				entry.Object, entry.NextStage, entry.Gate, entry.GateKind)
		}
	}
}

// TestEveryGateKindIsNamedByItsTest is the coverage guard for the gate
// vocabulary: the repository requires every exported word constant to be
// mentioned by a test, and naming the constants here is also what stops the set
// from quietly growing. Each entry pins the gate to the state that produces it,
// so a renamed or removed gate fails where it is used, not only where it is
// declared.
func TestEveryGateKindIsNamedByItsTest(t *testing.T) {
	// One state per gate, hand-decided from each fixture's description.
	cases := []struct {
		gate adoption.GateKind
		plan adoption.StageReport
	}{
		{adoption.GateAcceptedDataAndMapping, adoption.BuildStages(adoptedWorld(), legacySchema())},
		{adoption.GateColumnsReconciled, adoption.BuildStages(adoptedWorld(), legacySchema())},
		// relationWorld declares Data with no candidate key, which is what produces
		// the business-key gate; adoptedWorld gives its Data an accepted key.
		{adoption.GateAcceptedBusinessKey, adoption.BuildStages(relationWorld(), relationSchema())},
		{adoption.GateAcceptedRelationAndStorage, adoption.BuildStages(relationWorld(), relationSchema())},
		{adoption.GateAcceptedRelationDeclared, adoption.BuildStages(relationWorld(), relationSchema())},
		{adoption.GateRelationStored, adoption.BuildStages(relationWorld(), relationSchema())},
	}
	for _, tc := range cases {
		found := false
		for _, entry := range tc.plan.Entries {
			if entry.GateKind == tc.gate {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("gate %q is declared but no fixture entry produces it", tc.gate)
		}
	}
}

// TestEveryGateNamesWhatWouldCloseIt pins that a gate is actionable: the caller
// learns which facts must change, not only that something is missing. Without
// this, the only way to use a gate was to re-read and compare by hand.
func TestEveryGateNamesWhatWouldCloseIt(t *testing.T) {
	plans := []adoption.StageReport{
		adoption.BuildStages(adoptedWorld(), legacySchema()),
		adoption.BuildStages(relationWorld(), relationSchema()),
	}
	seen := map[adoption.GateKind]bool{}
	for _, plan := range plans {
		for _, entry := range plan.Entries {
			if entry.GateKind == "" {
				if entry.GateEvidence != nil {
					t.Fatalf("%s: no gateKind but gateEvidence=%+v", entry.Object, entry.GateEvidence)
				}
				continue
			}
			if entry.GateEvidence == nil {
				t.Fatalf("%s: gateKind=%q but no gateEvidence", entry.Object, entry.GateKind)
			}
			if entry.GateEvidence.Kind != entry.GateKind {
				t.Fatalf("%s: evidence kind=%q but gateKind=%q",
					entry.Object, entry.GateEvidence.Kind, entry.GateKind)
			}
			if len(entry.GateEvidence.WouldCloseIf) == 0 {
				t.Fatalf("%s: gate %q names nothing that would close it", entry.Object, entry.GateKind)
			}
			for _, fact := range entry.GateEvidence.WouldCloseIf {
				if fact == "" {
					t.Fatalf("%s: gate %q has an empty fact", entry.Object, entry.GateKind)
				}
			}
			seen[entry.GateKind] = true
		}
	}
	if len(seen) < 4 {
		t.Fatalf("only %d gate kinds were exercised (%v); the fixtures no longer cover the vocabulary",
			len(seen), seen)
	}
}

// TestGateEvidenceAgreesWithTheOwnerDecisionRule pins the one thing a caller acts
// on: a gate whose evidence says a read could reveal it must not also require an
// Owner decision, and the business-key gate must be the other way round. Two
// fields answering the same question differently would be worse than one.
func TestGateEvidenceAgreesWithTheOwnerDecisionRule(t *testing.T) {
	plans := []adoption.StageReport{
		adoption.BuildStages(adoptedWorld(), legacySchema()),
		adoption.BuildStages(relationWorld(), relationSchema()),
	}
	foundBusinessKey := false
	for _, plan := range plans {
		for _, entry := range plan.Entries {
			if entry.GateEvidence == nil {
				continue
			}
			observable := entry.GateEvidence.ObservableByRead
			needsOwner := entry.GateNeedsOwnerDecision
			if observable == needsOwner {
				t.Fatalf("%s: gate %q says observableByRead=%t and needsOwnerDecision=%t; those must be opposites",
					entry.Object, entry.GateKind, observable, needsOwner)
			}
			if entry.GateKind == adoption.GateAcceptedBusinessKey {
				foundBusinessKey = true
				if observable {
					t.Fatalf("%s: business-key gate claims a read could reveal it", entry.Object)
				}
				// It must still say what would close it: an Owner deciding.
				joined := strings.Join(entry.GateEvidence.WouldCloseIf, " ")
				if !strings.Contains(joined, "Owner") {
					t.Fatalf("%s: business-key gate does not name the Owner decision: %v",
						entry.Object, entry.GateEvidence.WouldCloseIf)
				}
			}
		}
	}
	if !foundBusinessKey {
		t.Fatal("no fixture produced the business-key gate")
	}
}

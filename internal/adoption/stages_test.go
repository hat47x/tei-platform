package adoption_test

import (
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
		if !accepted[entry.Stage] {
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
		if _, ok := meaning[entry.Stage]; !ok {
			t.Fatalf("%s: stage %q has no stageMeaning entry", entry.Object, entry.Stage)
		}
	}
	// Every release-plan phase the report can emit must be covered, not only the
	// ones this fixture happens to produce.
	for _, phase := range releaseplan.Phases {
		if _, ok := meaning[phase]; !ok {
			t.Fatalf("release-plan phase %q has no stageMeaning entry", phase)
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

	// order_lines: drift -> both sides exist and disagree -> transition.
	orderLines := rows["tables|public.order_lines"]
	if orderLines.Stage != releaseplan.PhaseTransition {
		t.Fatalf("order_lines stage=%q, want transition (reasons=%v)", orderLines.Stage, orderLines.Reasons)
	}
	if orderLines.Gate == "" {
		t.Fatalf("order_lines has no gate; a next stage without a gate reads as automatic")
	}

	// orders: nothing accepted -> expand.
	orders := rows["tables|public.orders"]
	if orders.Stage != releaseplan.PhaseExpand {
		t.Fatalf("orders stage=%q, want expand (reasons=%v)", orders.Stage, orders.Reasons)
	}
	if orders.NextStage != releaseplan.PhasePopulate {
		t.Fatalf("orders nextStage=%q, want populate", orders.NextStage)
	}

	// customer_archive: ambiguous mappings -> the report cannot decide.
	archive := rows["tables|public.customer_archive"]
	if archive.Stage != releaseplan.PhaseVerify {
		t.Fatalf("customer_archive stage=%q, want verify (reasons=%v)", archive.Stage, archive.Reasons)
	}
	if archive.NextStage != "" {
		t.Fatalf("customer_archive nextStage=%q; undecidable coverage must not name a next stage", archive.NextStage)
	}
}

// TestStageTotalsSumToEntries keeps the counts honest.
func TestStageTotalsSumToEntries(t *testing.T) {
	plan := adoption.BuildStages(adoptedWorld(), legacySchema())
	totals := plan.Totals
	sum := totals.Expand + totals.Populate + totals.Transition +
		totals.Rollout + totals.Contract + totals.Verify
	if totals.Entries != len(plan.Entries) {
		t.Fatalf("totals.entries=%d but %d rows", totals.Entries, len(plan.Entries))
	}
	if sum != totals.Entries {
		t.Fatalf("stage counts sum to %d, want %d (%+v)", sum, totals.Entries, totals)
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

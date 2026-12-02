package execution_test

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// preflightPlan is a small two-step plan. The values are written here rather
// than derived from the code under test, so a change to the plan's behaviour
// shows up as a failure instead of as a matching expectation.
func preflightPlan() semantic.RunPlan {
	return semantic.RunPlan{
		ID:          "sales.monthly_close",
		Operations:  []core.CanonicalID{"sales.decide_close_date", "sales.close_period"},
		Key:         []core.CanonicalID{"sales.period.month"},
		Concurrency: "singleton",
		Resume:      "checkpoint",
		Outputs:     []core.CanonicalID{"sales.close_statement"},
		Autonomy:    "unattended",
	}
}

// noJournal is the preflight with no run state: nothing is known about an
// earlier attempt, so the answer must be to start.
func TestPreflightWithoutAJournalStarts(t *testing.T) {
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          preflightPlan(),
		KeyValues:     []string{"2026-10"},
		Preconditions: func(core.CanonicalID) string { return "" },
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if preflight.Action != string(runlog.Start) || preflight.Attempt != 1 || preflight.FenceEpoch != 1 {
		t.Fatalf("action=%q attempt=%d fence=%d", preflight.Action, preflight.Attempt, preflight.FenceEpoch)
	}
	if preflight.Journal != "absent" {
		t.Fatalf("journal=%q; no state file was given", preflight.Journal)
	}
	// The shape a caller reads has to be the shape this package declares.
	if preflight.SchemaVersion != "tei.run-plan.preflight/v0" {
		t.Fatalf("schemaVersion=%q", preflight.SchemaVersion)
	}
	if !preflight.Runnable {
		t.Fatalf("a fresh run must be runnable: %+v", preflight.Steps)
	}
	if preflight.RunKey != "sales.monthly_close\x1f2026-10" {
		t.Fatalf("runKey=%q", preflight.RunKey)
	}
}

// TestPreflightWritesNothing pins the boundary: the preflight must never
// append a record, because an appended record is what the next runner reads as
// "this run already started".
func TestPreflightWritesNothing(t *testing.T) {
	journal := &preflightJournal{}
	if _, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      preflightPlan(),
		KeyValues: []string{"2026-10"},
		Journal:   journal,
	}); err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if len(journal.records) != 0 {
		t.Fatalf("the preflight wrote %d record(s): %+v", len(journal.records), journal.records)
	}
	if journal.appends != 0 {
		t.Fatalf("the preflight called Append %d time(s)", journal.appends)
	}
}

// TestPreflightRefusesACompletedRun checks that the preflight answers with the
// same refusal the runner would give, and that the operations are not shown as
// ready: a refusal is not "these would have run".
func TestPreflightRefusesACompletedRun(t *testing.T) {
	journal := &preflightJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.monthly_close", []string{"2026-10"}),
		PlanID:     "sales.monthly_close",
		Key:        []string{"2026-10"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Completed,
		Steps:      []string{"sales.decide_close_date", "sales.close_period"},
	}}}
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      preflightPlan(),
		KeyValues: []string{"2026-10"},
		Journal:   journal,
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if preflight.Action != string(runlog.Refuse) {
		t.Fatalf("action=%q; a completed run must be refused", preflight.Action)
	}
	if preflight.Runnable {
		t.Fatal("a refused run must not be reported as runnable")
	}
	for _, step := range preflight.Steps {
		if step.Status != execution.StepNotReached {
			t.Fatalf("%s is %q; a refused run reaches no step (%+v)", step.Operation, step.Status, step.Detail)
		}
	}
	if preflight.Journal != "observed" {
		t.Fatalf("journal=%q; an earlier attempt was read", preflight.Journal)
	}
}

// TestPreflightResumesAfterRecordedSteps checks the checkpoint rule the runner
// implements: finished steps are settled and the rest are ready, with the
// attempt and fence epoch one past the previous attempt.
func TestPreflightResumesAfterRecordedSteps(t *testing.T) {
	journal := &preflightJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.monthly_close", []string{"2026-10"}),
		PlanID:     "sales.monthly_close",
		Key:        []string{"2026-10"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Running,
		Steps:      []string{"sales.decide_close_date"},
	}}}
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          preflightPlan(),
		KeyValues:     []string{"2026-10"},
		Journal:       journal,
		Preconditions: func(core.CanonicalID) string { return "" },
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if preflight.Action != string(runlog.Resume) || preflight.Attempt != 2 || preflight.FenceEpoch != 2 {
		t.Fatalf("action=%q attempt=%d fence=%d", preflight.Action, preflight.Attempt, preflight.FenceEpoch)
	}
	if len(preflight.Steps) != 2 {
		t.Fatalf("steps=%+v", preflight.Steps)
	}
	if preflight.Steps[0].Status != execution.StepSettled {
		t.Fatalf("the recorded step is %q, want settled", preflight.Steps[0].Status)
	}
	if preflight.Steps[1].Status != execution.StepReady {
		t.Fatalf("the unrecorded step is %q, want ready", preflight.Steps[1].Status)
	}
	if !preflight.Runnable {
		t.Fatal("a resumable run must be runnable")
	}
}

// TestPreflightRefusesAnInterruptedRunWithoutCheckpoints is the negative side
// of the resume rule: a plan that does not declare checkpoints must not be
// silently restarted, and the reason must say why.
func TestPreflightRefusesAnInterruptedRunWithoutCheckpoints(t *testing.T) {
	plan := preflightPlan()
	plan.Resume = "none"
	journal := &preflightJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.monthly_close", []string{"2026-10"}),
		PlanID:     "sales.monthly_close",
		Key:        []string{"2026-10"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Running,
	}}}
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      plan,
		KeyValues: []string{"2026-10"},
		Journal:   journal,
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if preflight.Action != string(runlog.Refuse) || preflight.Runnable {
		t.Fatalf("action=%q runnable=%t", preflight.Action, preflight.Runnable)
	}
	if !strings.Contains(preflight.Decision, "checkpoint") {
		t.Fatalf("the reason does not say what is missing: %q", preflight.Decision)
	}
}

// TestPreflightBlocksAnUnattendedRunWithoutACheck pins the rule the runner
// already had: an unattended plan with no way to verify its preconditions
// stops before the first operation instead of assuming the conditions hold.
func TestPreflightBlocksAnUnattendedRunWithoutACheck(t *testing.T) {
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      preflightPlan(),
		KeyValues: []string{"2026-10"},
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if preflight.Runnable {
		t.Fatal("an unattended plan with no check must not be runnable")
	}
	if preflight.StopAt != "sales.decide_close_date" {
		t.Fatalf("stopAt=%q", preflight.StopAt)
	}
	if len(preflight.Steps) != 2 || preflight.Steps[0].Status != execution.StepBlocked {
		t.Fatalf("steps=%+v", preflight.Steps)
	}
	// The runner stops at the first blocked step, so the next one is not
	// reached rather than ready.
	if preflight.Steps[1].Status != execution.StepNotReached {
		t.Fatalf("the step after a blocked one is %q, want not-reached", preflight.Steps[1].Status)
	}
	if !strings.Contains(preflight.Steps[0].Detail, "no precondition check") {
		t.Fatalf("the detail does not say why: %q", preflight.Steps[0].Detail)
	}
}

// TestPreflightBlocksOnAPreconditionReason carries a caller-supplied reason
// through unchanged, so the reason a person reads is the refusal the operation
// would have produced.
func TestPreflightBlocksOnAPreconditionReason(t *testing.T) {
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      preflightPlan(),
		KeyValues: []string{"2026-10"},
		Preconditions: func(operation core.CanonicalID) string {
			if operation == "sales.close_period" {
				return "the period sales.month is closed"
			}
			return ""
		},
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if preflight.Steps[0].Status != execution.StepReady {
		t.Fatalf("the first step is %q, want ready", preflight.Steps[0].Status)
	}
	if preflight.Steps[1].Status != execution.StepBlocked {
		t.Fatalf("the second step is %q, want blocked", preflight.Steps[1].Status)
	}
	if preflight.Steps[1].Detail != "the period sales.month is closed" {
		t.Fatalf("detail=%q", preflight.Steps[1].Detail)
	}
	if preflight.StopAt != "sales.close_period" {
		t.Fatalf("stopAt=%q", preflight.StopAt)
	}
}

// TestPreflightDoesNotConsultPreconditionsForAnAttendedPlan keeps the two
// autonomy classes apart: an attended plan is expected to have a person who
// handles the refusal, so a nil check is not a reason to stop.
func TestPreflightDoesNotConsultPreconditionsForAnAttendedPlan(t *testing.T) {
	plan := preflightPlan()
	plan.Autonomy = "attended"
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      plan,
		KeyValues: []string{"2026-10"},
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if preflight.PreconditionsChecked {
		t.Fatal("an attended plan does not consult the stop conditions")
	}
	if !preflight.Runnable {
		t.Fatalf("an attended plan with no check is runnable: %+v", preflight.Steps)
	}
	for _, step := range preflight.Steps {
		if step.Status != execution.StepReady {
			t.Fatalf("%s is %q, want ready", step.Operation, step.Status)
		}
	}
}

// TestPreflightNamesOutputsWithoutReadingThem pins that the preflight reports
// the declared outputs and nothing about their contents.
func TestPreflightNamesOutputsWithoutReadingThem(t *testing.T) {
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      preflightPlan(),
		KeyValues: []string{"2026-10"},
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if len(preflight.Outputs) != 1 || preflight.Outputs[0] != "sales.close_statement" {
		t.Fatalf("outputs=%v", preflight.Outputs)
	}
	if preflight.Effect != "read-only" {
		t.Fatalf("effect=%q", preflight.Effect)
	}
	if len(preflight.AuthorityLimits) == 0 {
		t.Fatal("a preflight must state what it does not do")
	}
}

// TestPreflightReportsAJournalReadFailure keeps a broken record file an error
// rather than reading it as "no run has started".
func TestPreflightReportsAJournalReadFailure(t *testing.T) {
	if _, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      preflightPlan(),
		KeyValues: []string{"2026-10"},
		Journal:   brokenJournal{},
	}); err == nil {
		t.Fatal("a journal that cannot be read was read as an empty run history")
	}
}

// TestKeyValuesFromInputsOrdersByName covers the mapping from what a caller
// types to the run key's declaration order.
func TestKeyValuesFromInputsOrdersByName(t *testing.T) {
	plan := preflightPlan()
	plan.Key = []core.CanonicalID{"sales.period.month", "sales.period.year"}
	values, err := execution.KeyValuesFromInputs(plan, map[string]string{
		"year":  "2026",
		"month": "10",
	})
	if err != nil {
		t.Fatalf("values: %v", err)
	}
	if len(values) != 2 || values[0] != "10" || values[1] != "2026" {
		t.Fatalf("values=%v; the order must follow the declaration", values)
	}
}

// TestKeyValuesFromInputsAcceptsTheCanonicalName is the other spelling: a
// caller may name the key by its full canonical ID.
func TestKeyValuesFromInputsAcceptsTheCanonicalName(t *testing.T) {
	values, err := execution.KeyValuesFromInputs(preflightPlan(), map[string]string{
		"sales.period.month": "2026-10",
	})
	if err != nil {
		t.Fatalf("values: %v", err)
	}
	if len(values) != 1 || values[0] != "2026-10" {
		t.Fatalf("values=%v", values)
	}
}

// TestKeyValuesFromInputsRefusesAPartialKey is the negative case that matters:
// a run key built from fewer values than the plan declares would identify a
// different run, so the missing key is named rather than defaulted.
func TestKeyValuesFromInputsRefusesAPartialKey(t *testing.T) {
	plan := preflightPlan()
	plan.Key = []core.CanonicalID{"sales.period.month", "sales.period.year"}
	_, err := execution.KeyValuesFromInputs(plan, map[string]string{"month": "10"})
	if err == nil {
		t.Fatal("a partial key was accepted")
	}
	if !strings.Contains(err.Error(), "sales.period.year") {
		t.Fatalf("the error does not name the missing key: %v", err)
	}
}

// TestKeyValuesFromInputsRefusesAnUnknownName keeps a typo from disappearing:
// a name that matches no declared key would otherwise be reported as success
// while the value never reached the run.
func TestKeyValuesFromInputsRefusesAnUnknownName(t *testing.T) {
	_, err := execution.KeyValuesFromInputs(preflightPlan(), map[string]string{
		"month": "10",
		"monht": "11",
	})
	if err == nil {
		t.Fatal("a misspelled key was accepted")
	}
	if !strings.Contains(err.Error(), "monht") {
		t.Fatalf("the error does not name the misspelling: %v", err)
	}
}

// TestKeyValuesFromInputsRefusesTwoSpellingsOfOneKey pins the ambiguity case:
// naming the same key twice is a mistake, not extra information.
func TestKeyValuesFromInputsRefusesTwoSpellingsOfOneKey(t *testing.T) {
	_, err := execution.KeyValuesFromInputs(preflightPlan(), map[string]string{
		"month":              "10",
		"sales.period.month": "10",
	})
	if err == nil {
		t.Fatal("two spellings of one key were accepted")
	}
}

// TestFindRunPlanResolvesACanonicalID and matches the plan exactly.
func TestFindRunPlanResolvesACanonicalID(t *testing.T) {
	plan, err := execution.FindRunPlan(preflightWorld(), "sales.monthly_close")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if plan.ID != "sales.monthly_close" {
		t.Fatalf("id=%s", plan.ID)
	}
}

// TestFindRunPlanExpandsAUniqueShortName is the convenience case: the short
// name resolves when exactly one declared plan ends with it.
func TestFindRunPlanExpandsAUniqueShortName(t *testing.T) {
	plan, err := execution.FindRunPlan(preflightWorld(), "monthly_close")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if plan.ID != "sales.monthly_close" {
		t.Fatalf("id=%s", plan.ID)
	}
}

// TestFindRunPlanRefusesAnAmbiguousShortName keeps a short name from being
// resolved by declaration order: the caller has to say which plan.
func TestFindRunPlanRefusesAnAmbiguousShortName(t *testing.T) {
	world := preflightWorld()
	world.Semantics = append(world.Semantics, semantic.Namespace{
		ID:       "inventory",
		RunPlans: []semantic.RunPlan{{ID: "inventory.monthly_close"}},
	})
	_, err := execution.FindRunPlan(world, "monthly_close")
	if !errors.Is(err, execution.ErrRunPlanAmbiguous) {
		t.Fatalf("err=%v; want ErrRunPlanAmbiguous", err)
	}
}

// TestFindRunPlanReportsAMissingPlan names the absent plan rather than
// returning an empty one.
func TestFindRunPlanReportsAMissingPlan(t *testing.T) {
	_, err := execution.FindRunPlan(preflightWorld(), "sales.yearly_close")
	if !errors.Is(err, execution.ErrRunPlanNotFound) {
		t.Fatalf("err=%v; want ErrRunPlanNotFound", err)
	}
}

// TestDeclaredRunPlansAreOrdered makes the listing deterministic, so a caller
// that prints every plan gets the same order from the same World.
func TestDeclaredRunPlansAreOrdered(t *testing.T) {
	plans := execution.DeclaredRunPlans(preflightWorld())
	if len(plans) != 2 {
		t.Fatalf("plans=%+v", plans)
	}
	if plans[0].ID != "hr.headcount_close" || plans[1].ID != "sales.monthly_close" {
		t.Fatalf("plans are not ordered: %v, %v", plans[0].ID, plans[1].ID)
	}
}

// preflightWorld declares two plans in two namespaces, deliberately in the
// order that is not sorted.
func preflightWorld() ir.World {
	return ir.World{Semantics: []semantic.Namespace{
		{
			ID:       "sales",
			RunPlans: []semantic.RunPlan{{ID: "sales.monthly_close"}},
		},
		{
			ID:       "hr",
			RunPlans: []semantic.RunPlan{{ID: "hr.headcount_close"}},
		},
	}}
}

// preflightJournal records the calls the preflight makes: it must read, and it
// must not append.
type preflightJournal struct {
	records []runlog.Record
	appends int
}

func (j *preflightJournal) Append(record runlog.Record) error {
	j.appends++
	j.records = append(j.records, record)
	return nil
}

func (j *preflightJournal) Last(runKey string) (runlog.Record, bool, error) {
	for i := len(j.records) - 1; i >= 0; i-- {
		if j.records[i].RunKey == runKey {
			return j.records[i], true, nil
		}
	}
	return runlog.Record{}, false, nil
}

// brokenJournal fails every read.
type brokenJournal struct{}

func (brokenJournal) Append(runlog.Record) error { return nil }

func (brokenJournal) Last(string) (runlog.Record, bool, error) {
	return runlog.Record{}, false, errors.New("the run log cannot be read")
}

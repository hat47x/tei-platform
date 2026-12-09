package opsmanual

import (
	"sort"
	"strings"
	"testing"
)

// The recovery seam. The manual states which operations can fail and which
// operations-timeline record kind a recovery step reads. The operation surface
// decides which operations have effects; the two directions are checked
// separately, and a recovery step without a failure step is not silently read
// as a complete procedure.

const recoveryManualRoot = "../../testdata/operations-manual/recovery"

func loadRecoveryFixture(t *testing.T) (Reading, Design) {
	t.Helper()
	reading, err := Read(recoveryManualRoot, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	design, err := DesignFromWorkspace("../../reference/workspace")
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	return reading, design
}

func TestRecoverySeamPairsFailureAndRecoverySteps(t *testing.T) {
	reading, design := loadRecoveryFixture(t)
	report := Compare(reading, design)

	// The manual-gap direction follows the shared reference Workspace, so this
	// test fixes the failure/recovery observations and checks the gaps by
	// relation rather than by the total count.
	want := map[string]bool{
		CheckUnresolvedOperation + "|order_entry.submit.sales":            false,
		CheckUnknownRecordKind + "|not-a-log":                             false,
		CheckRecoveryWithoutFailure + "|order_entry.read.sales.order":     false,
		CheckFailureProcedureGap + "|order_entry.update.sales.order_line": false,
	}
	for _, check := range report.Checks {
		if check.Code == CheckManualGap {
			if !strings.HasPrefix(check.Subject, "order_entry.") {
				t.Fatalf("manual gap outside the manual application: %+v", check)
			}
			continue
		}
		key := check.Code + "|" + check.Subject
		if _, known := want[key]; !known {
			t.Fatalf("unexpected check: %+v", check)
		}
		want[key] = true
	}
	for key, seen := range want {
		if !seen {
			t.Fatalf("check %q is missing: %+v", key, report.Checks)
		}
	}
}

func TestRecoverySeamStatesFailureProceduresForWriteOperations(t *testing.T) {
	reading, design := loadRecoveryFixture(t)
	report := Compare(reading, design)

	want := map[string]struct {
		effects           []string
		failure, recovery bool
		kinds             string
	}{
		"order_entry.create.sales.order":      {[]string{"create:sales.order"}, true, true, "run-log"},
		"order_entry.update.sales.order":      {[]string{"update:sales.order"}, true, true, "effect-journal"},
		"order_entry.create.sales.order_line": {[]string{"create:sales.order_line"}, true, true, "operation-log"},
		"order_entry.update.sales.order_line": {[]string{"update:sales.order_line"}, false, false, ""},
	}
	if len(report.FailureProcedures) != len(want) {
		t.Fatalf("failure procedures = %+v", report.FailureProcedures)
	}
	for _, procedure := range report.FailureProcedures {
		expected, known := want[procedure.Operation]
		if !known {
			t.Fatalf("unexpected failure procedure: %+v", procedure)
		}
		if strings.Join(procedure.Effects, ",") != strings.Join(expected.effects, ",") {
			t.Fatalf("effects = %v, want %v", procedure.Effects, expected.effects)
		}
		if procedure.FailureCovered != expected.failure || procedure.RecoveryCovered != expected.recovery {
			t.Fatalf("coverage = %+v, want %+v", procedure, expected)
		}
		if expected.kinds == "" {
			if len(procedure.RecordKinds) != 0 {
				t.Fatalf("uncovered procedure carries record kinds: %+v", procedure)
			}
			continue
		}
		if len(procedure.RecordKinds) != 1 || procedure.RecordKinds[0] != expected.kinds {
			t.Fatalf("record kinds = %v, want %s", procedure.RecordKinds, expected.kinds)
		}
	}
}

func TestRecoverySeamCitationSeparatesExpectationFromObservation(t *testing.T) {
	reading, design := loadRecoveryFixture(t)
	_ = Compare(reading, design)
	context := BuildContext(reading, design)

	steps := map[string]StepContext{}
	for _, procedure := range context.Manuals[0].Procedures {
		for _, step := range procedure.Steps {
			steps[step.StepID] = step
		}
	}
	recover := steps["recover-create"]
	if !recover.Citation.Declared || recover.Citation.OperationKind != "create" ||
		len(recover.Citation.RecordKinds) != 1 || recover.Citation.RecordKinds[0] != "run-log" ||
		len(recover.Citation.Effects) != 1 || recover.Citation.Effects[0] != "create:sales.order" {
		t.Fatalf("recover-create citation = %+v", recover.Citation)
	}
	badKind := steps["bad-kind"]
	if badKind.Citation.Declared || !strings.Contains(badKind.Citation.Detail, "operations-timeline sources") {
		t.Fatalf("bad-kind citation = %+v", badKind.Citation)
	}
	notDerived := map[string]bool{}
	for _, fact := range context.NotDerived {
		notDerived[fact.Code] = true
		if fact.Detail == "" {
			t.Fatalf("notDerived states no detail: %+v", fact)
		}
	}
	if !notDerived["timeline-not-read"] {
		t.Fatalf("context does not separate expectation from observation: %+v", context.NotDerived)
	}
}

func TestRecoverySeamSaysNoEffectOperationWhenNoneExist(t *testing.T) {
	reading, _ := Read(recoveryManualRoot, DefaultOptions())
	governanceOnly, err := DesignFromWorkspace("../../testdata/template-fill")
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	report := Compare(reading, governanceOnly)
	for _, check := range report.Checks {
		if check.Code == CheckFailureProcedureGap {
			t.Fatalf("a failure gap was reported although the Workspace has no effect operation: %+v", check)
		}
	}
	notEvaluated := false
	for _, fact := range report.NotEvaluated {
		if fact.Code == "no-effect-operation" {
			notEvaluated = true
		}
	}
	if !notEvaluated {
		t.Fatalf("notEvaluated = %+v", report.NotEvaluated)
	}
	if len(report.FailureProcedures) != 0 {
		t.Fatalf("failure procedures = %+v", report.FailureProcedures)
	}
	// Sorting the checks keeps the helper's deterministic output in mind.
	keys := make([]string, 0, len(report.Checks))
	for _, check := range report.Checks {
		keys = append(keys, check.Code)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		t.Fatalf("expected manual/application observations, got none")
	}
}

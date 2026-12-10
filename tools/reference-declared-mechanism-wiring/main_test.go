package main

// This file pins the two directions of error the measurement has, using
// expectations that were derived by reading the call sites by hand and not from
// the analyser's own output.
//
// The cases come from §5 and §12 of
// plan/design/DECLARED_MECHANISM_PRODUCTION_WIRING_AUDIT_2026-12-08.md:
//
//   - RunPlanBound has zero qualified call sites and is still reached, because
//     RunPlanThroughCommands calls it unqualified from inside the package. The
//     call graph must find it reachable; a call-site count cannot.
//   - RunStep, Compensate, EffectsOutsideTransaction, GuardFromGrants,
//     PermissionPreconditions, RulePreconditions and RequirementsFromCatalog are
//     reached by nothing, which was checked by reading every occurrence.
//
// If a later change wires one of the second group, this test fails and the audit
// document has to be updated with it. That is the point of pinning them.

import (
	"path/filepath"
	"sync"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..")
}

// measurement runs the analysis once for the whole test binary. Each test would
// otherwise rebuild the graph and re-run `go list`, which makes the binary slow
// enough to hit the default test timeout.
var (
	measureOnce sync.Once
	measureFind []Finding
	measureErr  error
)

func measured(t *testing.T) []Finding {
	t.Helper()
	measureOnce.Do(func() {
		measureFind, measureErr = Unreachable(repoRoot(t))
	})
	if measureErr != nil {
		t.Fatal(measureErr)
	}
	return measureFind
}

// TestTheCallGraphReachesTheWiredMechanisms pins the direction a call-site
// count misses: these eight are reached from cmd/ (the audit document's summary
// table, 現在地の一覧, lists them as wired), including the case that motivated
// the tool — the entry point was added later, and it calls the old name from
// inside its own package, so a qualified-call count stays at zero while the
// mechanism is wired. When one of these loses its wiring, this test fails and
// the audit document and docs/status.md have to be updated.
func TestTheCallGraphReachesTheWiredMechanisms(t *testing.T) {
	findings := measured(t)
	for _, want := range []string{
		"internal/execution.RunPlanBound",
		"internal/execution.RunPlanThroughCommands",
		"internal/execution.PreflightRun",
		"internal/execution.MappedRowReader",
		"internal/execution.CombinePreconditions",
		"internal/execution.PeriodPreconditions",
		"internal/execution.EffectPreconditions",
		"internal/execution.GrantsFromEnvironment",
	} {
		if containsFinding(findings, want) {
			t.Errorf("%s is reported as not reached, but it is reached from cmd/ (see the audit's 現在地の一覧): "+
				"if this is now true, the audit document and docs/status.md are stale", want)
		}
	}
}

// TestTheCallGraphDoesNotReachTheKnownUnwiredFunctions pins the other direction:
// these ten are reached by nothing, which was established by reading every
// occurrence of their names. They are the mechanisms the audit document's
// summary table lists as unwired (§1, 現在地の一覧); when one gets wired, this
// test fails and the audit document and docs/status.md have to be updated with
// the new wiring.
func TestTheCallGraphDoesNotReachTheKnownUnwiredFunctions(t *testing.T) {
	findings := measured(t)
	for _, want := range []string{
		"internal/execution.RunStep",
		"internal/execution.Compensate",
		"internal/execution.EffectsOutsideTransaction",
		"internal/execution.GuardFromGrants",
		"internal/execution.PermissionPreconditions",
		"internal/execution.RulePreconditions",
		"internal/execution.RequirementsFromCatalog",
		"internal/execution.RequirementsFromWorld",
		"internal/execution.RunEffect",
		"internal/hook.RunSequence",
	} {
		if !containsFinding(findings, want) {
			t.Errorf("%s is no longer on the not-reached list, so something now reaches it: "+
				"the audit document lists it as unwired and has to be updated", want)
		}
	}
}

// TestTheMeasurementIsNotEmpty keeps a broken graph from reading as a clean one:
// a measurement that reaches nothing must not pass as "everything is wired".
func TestTheMeasurementIsNotEmpty(t *testing.T) {
	findings := measured(t)
	if len(findings) == 0 {
		t.Fatal("no finding at all; the graph or the root is wrong, and an empty list must not read as success")
	}
	if len(findings) < 100 {
		t.Fatalf("only %d findings; a real measurement of this repository lists far more, "+
			"so the graph is probably not being built", len(findings))
	}
}

func containsFinding(findings []Finding, want string) bool {
	for _, f := range findings {
		if f.String() == want {
			return true
		}
	}
	return false
}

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
	"fmt"
	"path/filepath"
	"strings"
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
// TestTheCallGraphReachesAMethodCalledOnAPackageConstructedValue pins the
// shape that made the graph under-report: `syntax.NewParser(src).ParseX()` and
// `reconcile.Build(...).WithCompatibility(...)` call a method on the value a
// function of an IMPORTED package returned. Without attributing the method to
// that package, the method name was looked up in the caller's package instead
// and a live declaration was reported unreached (#8810 reported
// internal/syntax.ParseStandardComponent that way although
// internal/workspace/loader.go called it; the sibling shape was #8663's
// `app.PlanWithOptions(...)`).
func TestTheCallGraphReachesAMethodCalledOnAPackageConstructedValue(t *testing.T) {
	findings := measured(t)
	for _, want := range []string{
		// internal/workspace/loader.go: `syntax.NewParser(...).ParseApplicationPackage()`
		"internal/syntax.ParseApplicationPackage",
		// internal/workspace/loader.go: `syntax.NewParser(...).ParseBundle()`
		"internal/syntax.ParseBundle",
		// cmd/tei/main.go: `reconcile.Build(...).WithCompatibility(...)`
		"internal/database/reconcile.WithCompatibility",
	} {
		if containsFinding(findings, want) {
			t.Errorf("%s is reported as not reached, but a method call on a value built by an imported package's function calls it; "+
				"the call graph must attribute `pkg.NewX(...).Method(...)` to pkg", want)
		}
	}
}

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

// TestNoPackageGainsANewDeadDeclaration is the ratchet: per-package counts of
// not-reached exported functions are pinned in testdata, and a count that GROWS
// means the package gained declarations that nothing calls. A PR that adds
// dead declarations is where that decision is cheapest, so the test fails there
// and names the new entries. A count that shrinks passes — wiring something is
// the good direction, and the baseline can catch up at the next regeneration.
//
// The counts include interface-dispatch false positives (the graph does not
// follow interfaces), so a number in the baseline is not a claim that those
// functions are dead — it is the water level. What the ratchet guards is the
// direction: levels here must not rise without a decision.
func TestNoPackageGainsANewDeadDeclaration(t *testing.T) {
	findings := measured(t)
	current := map[string][]string{}
	for _, f := range findings {
		current[f.Package] = append(current[f.Package], f.Func)
	}

	baselinePath := filepath.Join("testdata", "not_reached_baseline.json")
	baseline, err := LoadBaseline(baselinePath)
	if err != nil {
		t.Fatalf("the ratchet needs a baseline: %v (regenerate with `go run ./tools/reference-declared-mechanism-wiring -write-baseline tools/reference-declared-mechanism-wiring/testdata/not_reached_baseline.json`)", err)
	}

	problems := []string{}
	for pkg, funcs := range current {
		before, pinned := baseline[pkg]
		if !pinned {
			problems = append(problems,
				fmt.Sprintf("%s: a package the baseline does not know now holds %d not-reached declarations (%s)", pkg, len(funcs), strings.Join(heads(funcs), ", ")))
			continue
		}
		if len(funcs) <= before {
			continue
		}
		newest := funcs
		// names already counted before are unknown (the baseline holds counts,
		// not names), so a growth is reported as the whole current set to read.
		problems = append(problems,
			fmt.Sprintf("%s: not-reached declarations grew %d → %d. New ones are among: %s",
				pkg, before, len(funcs), strings.Join(heads(newest), ", ")))
	}
	if len(problems) > 0 {
		t.Fatalf("internal packages gained declarations that nothing calls; wire them, add a caller, or record the decision and update the baseline:\n%s",
			strings.Join(problems, "\n"))
	}
}

func heads(names []string) []string {
	if len(names) > 6 {
		names = append(names[:6], "…")
	}
	return names
}

package operations

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"tei/internal/environment"
	"tei/internal/plugin"
)

// This is a literal independent Expected for the complete already-selected
// result, not just a check that env-not-selected disappeared.
func TestEnablePlanAlreadySelectedIsAnExactNoOp(t *testing.T) {
	root := pbuiltin(t, "tei.plan.root")
	child := pbuiltin(t, "tei.plan.child", preq(t, "tei.plan.root", 1))
	env := penv(t, "development", "tei.plan.root", "tei.plan.child")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{root, child}, Environments: []environment.Environment{env},
		Environment: env.ID, Action: PlanActionEnable, Plugin: root.ID,
	})
	if err != nil {
		t.Fatalf("plan already-selected enable: %v", err)
	}

	want := Plan{
		SchemaVersion: "tei.plugin-management.plan/v1", Action: "enable", Environment: "development",
		Requested:  PlanRequested{Action: "enable", Plugin: "tei.plan.root", Environment: "development"},
		Candidates: []string{}, Additional: []string{}, Unchanged: []string{"tei.plan.root"},
		OptionalFeaturesGained: []string{}, Unresolved: []string{}, Cycles: []string{},
		Conflicts: []PlanConflict{}, Reasons: []PlanReason{}, ConfirmationRequired: false,
		RestartRequired: []string{}, RegenerationRequired: []string{},
		SourcesPreserved: true, DataPreserved: true, SelectionChanged: false, StandardEditorAvailable: true,
		Snapshot: PlanSnapshot{DeclarationFingerprint: declarationFingerprint([]plugin.Definition{root, child}), Permission: "unknown"},
		AuthorityLimits: []string{
			"a no-op has no reason: no environment row needs to be added to change the existing Source",
			"a plan never applies or authorizes a change; a person edits the existing environment.tei Source and uses the existing shared-lock writer",
			"a restart is required to load an updated plugin; hot-apply is not claimed",
			"optional dependencies are not modelled; optional feature loss is not captured",
			"plugin-plan is a read-only preview; it writes no Source, setting, lock, data or Artifact",
		},
		NotModelled: []string{"effect", "invocation"},
	}
	want.Digest = planDigest(want)
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("already-selected enable differs from literal no-op Expected:\n got=%+v\nwant=%+v", plan, want)
	}
	if !VerifyPlanDigest(plan) {
		t.Fatal("no-op preview digest must verify")
	}
}

func TestEnablePlanResolverFailurePreservesCycleAndDiagnosticCode(t *testing.T) {
	a := pbuiltin(t, "tei.plan.a", preq(t, "tei.plan.b", 1))
	b := pbuiltin(t, "tei.plan.b", preq(t, "tei.plan.a", 1))
	env := penv(t, "development", "tei.plan.a", "tei.plan.b")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{a, b}, Environments: []environment.Environment{env},
		Environment: env.ID, Action: PlanActionEnable, Plugin: a.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Reasons) < 2 {
		t.Fatalf("resolver chain should preserve the wrapper and inner diagnostics: %+v", plan.Reasons)
	}
	foundCycle, foundWrapper := false, false
	for _, reason := range plan.Reasons {
		if reason.ResolverCode == plugin.DiagnosticDependencyCycle {
			foundCycle = reason.Code == PlanReasonDependencyCycle && reason.Subject == string(a.ID)
		}
		if reason.ResolverCode == plugin.DiagnosticInvalidRequirement {
			foundWrapper = reason.Code == PlanReasonDependencyUnresolved
		}
	}
	if !foundCycle || !foundWrapper {
		t.Fatalf("cycle and wrapper diagnostics must retain their own codes and management reasons: %+v", plan.Reasons)
	}
}

func TestEnablePlanTargetResolverFailureMapsIncompatibleTransitive(t *testing.T) {
	selected := pbuiltin(t, "tei.plan.selected", preq(t, "tei.plan.shared", 1))
	target := pbuiltin(t, "tei.plan.target", preq(t, "tei.plan.shared", 2))
	sharedV1 := pbuiltin(t, "tei.plan.shared")
	sharedV2 := sharedV1
	sharedV2.Version = "2.0.0"
	env := penv(t, "development", "tei.plan.selected")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{selected, target, sharedV1, sharedV2}, Environments: []environment.Environment{env},
		Environment: env.ID, Action: PlanActionEnable, Plugin: target.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	reason, ok := findPlanReason(plan, PlanReasonContractIncompatible)
	if !ok || reason.ResolverCode != plugin.DiagnosticIncompatibleTransitive || reason.Subject != string(sharedV1.ID) {
		t.Fatalf("enable-target resolution must retain incompatible-transitive identity and diagnostic code: %+v", plan.Reasons)
	}
	if len(plan.Candidates) != 0 {
		t.Fatalf("a failed enable-target resolution must not produce candidates: %+v", plan)
	}
}

func TestEnablePlanResolverFailureMapsIncompatibleTransitiveToContractIncompatible(t *testing.T) {
	a := pbuiltin(t, "tei.plan.a", preq(t, "tei.plan.b", 1), preq(t, "tei.plan.c", 1))
	b := pbuiltin(t, "tei.plan.b", preq(t, "tei.plan.c", 2))
	c1 := pbuiltin(t, "tei.plan.c")
	c2 := c1
	c2.Version = "2.0.0"
	env := penv(t, "development", "tei.plan.a")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{a, b, c1, c2}, Environments: []environment.Environment{env},
		Environment: env.ID, Action: PlanActionEnable, Plugin: a.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	reason, ok := findPlanReason(plan, PlanReasonContractIncompatible)
	if !ok || reason.ResolverCode != plugin.DiagnosticIncompatibleTransitive || reason.Subject != string(c1.ID) {
		t.Fatalf("incompatible transitive requirements need their management code and resolver code: %+v", plan.Reasons)
	}
	if hasPlanReason(plan, PlanReasonVersionUnsupported) {
		t.Fatalf("an already-resolved identity asked at an incompatible major is not a catalog version shortage: %+v", plan.Reasons)
	}
}

func TestEnablePlanDoesNotNoOpWhenTheExistingDirectSelectionCannotResolve(t *testing.T) {
	target := pbuiltin(t, "tei.plan.target")
	env := penv(t, "development", "tei.plan.target")
	env.Plugins[0].CompatibleMajor = 2
	plan, err := PluginPlan(PluginPlanInput{Plugins: []plugin.Definition{target}, Environments: []environment.Environment{env}, Environment: env.ID, Action: PlanActionEnable, Plugin: target.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Candidates) != 0 || len(plan.Additional) != 0 || len(plan.Unchanged) != 0 || plan.ConfirmationRequired ||
		len(plan.Reasons) != 1 || plan.Reasons[0].Code != PlanReasonVersionUnsupported ||
		plan.Reasons[0].ResolverCode != plugin.DiagnosticNoCompatiblePlugin || plan.Reasons[0].Subject != string(target.ID) || plan.Reasons[0].Message == "" {
		t.Fatalf("a failed current selection must report the resolver failure, not no-op: %+v", plan)
	}
}

// A selection without a direct row (no Bundle) must not silently choose a
// catalog version when compatible majors are ambiguous, regardless of order.
func TestEnablePlanRefusesCrossMajorVersionsWithoutChoosingCatalogOrder(t *testing.T) {
	v1 := pbuiltin(t, "tei.plan.target")
	v2 := v1
	v2.Version = "2.0.0"
	env := penv(t, "development")
	for _, definitions := range [][]plugin.Definition{{v1, v2}, {v2, v1}} {
		plan, err := PluginPlan(PluginPlanInput{Plugins: definitions, Environments: []environment.Environment{env}, Environment: env.ID, Action: PlanActionEnable, Plugin: v1.ID})
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Candidates) != 0 || len(plan.Additional) != 0 || plan.ConfirmationRequired ||
			len(plan.Reasons) != 1 || plan.Reasons[0].Code != PlanReasonVersionUnsupported ||
			plan.Reasons[0].Subject != "tei.plan.target" || !strings.Contains(plan.Reasons[0].Message, "explicit compatible major") {
			t.Fatalf("cross-major declarations must fail closed independent of order: %+v", plan)
		}
	}
}

// Within one major, the existing resolver (not input iteration order) chooses
// its highest compatible version and resolves that definition's dependency.
func TestEnablePlanSameMajorUsesExistingHighestVersionResolver(t *testing.T) {
	older := pbuiltin(t, "tei.plan.target", preq(t, "tei.plan.missing", 1))
	newer := pbuiltin(t, "tei.plan.target", preq(t, "tei.plan.available", 1))
	newer.Version = "1.1.0"
	available := pbuiltin(t, "tei.plan.available")
	env := penv(t, "development")
	want := []string{"tei.plan.available", "tei.plan.target"}
	for _, definitions := range [][]plugin.Definition{{older, newer, available}, {available, newer, older}} {
		plan, err := PluginPlan(PluginPlanInput{Plugins: definitions, Environments: []environment.Environment{env}, Environment: env.ID, Action: PlanActionEnable, Plugin: older.ID})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(plan.Candidates, want) || !slices.Equal(plan.Additional, want) || len(plan.Reasons) != 0 || !plan.ConfirmationRequired {
			t.Fatalf("same-major choice must come from the resolver's highest-compatible rule, independent of order: %+v", plan)
		}
	}
}

func TestEnablePlanRestartRequirementUsesExactResolvedVersion(t *testing.T) {
	builtin := pbuiltin(t, "tei.plan.target")
	process := builtin
	process.Version = "1.1.0"
	process.Runtime = plugin.Runtime{Kind: plugin.RuntimeProcess, Command: "worker"}
	env := penv(t, "development")
	for _, definitions := range [][]plugin.Definition{{builtin, process}, {process, builtin}} {
		plan, err := PluginPlan(PluginPlanInput{
			Plugins: definitions, Environments: []environment.Environment{env},
			Environment: env.ID, Action: PlanActionEnable, Plugin: builtin.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(plan.Candidates, []string{string(builtin.ID)}) || len(plan.RestartRequired) != 0 {
			t.Fatalf("highest process version must not inherit builtin restart from catalog order: candidates=%v restart=%v", plan.Candidates, plan.RestartRequired)
		}
	}
}

// A version inside a selected Bundle is already resolved by the normal
// Resolver. Enable must see that no-op before trying to infer a second major.
func TestEnablePlanSelectedBundleTargetIsNoOpAcrossVersionOrder(t *testing.T) {
	selected := pbuiltin(t, "tei.plan.target")
	selected.Version = "1.3.0"
	newer := selected
	newer.Version = "1.8.0"
	unselectedMajor := selected
	unselectedMajor.Version = "2.0.0"
	bundle := plugin.Bundle{ID: pcid(t, "tei.plan.bundle"), Version: "1.0.0", Plugins: []plugin.Requirement{{Plugin: selected.ID, CompatibleMajor: 1}}}
	env := environment.Environment{ID: pcid(t, "development"), Bundles: []environment.ExtensionRequirement{{ID: bundle.ID, CompatibleMajor: 1}}}
	wantUnchanged := []string{"tei.plan.target"}
	for _, definitions := range [][]plugin.Definition{{selected, newer, unselectedMajor}, {unselectedMajor, newer, selected}} {
		plan, err := PluginPlan(PluginPlanInput{Plugins: definitions, Bundles: []plugin.Bundle{bundle}, Environments: []environment.Environment{env}, Environment: env.ID, Action: PlanActionEnable, Plugin: selected.ID})
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Candidates) != 0 || len(plan.Additional) != 0 || len(plan.Reasons) != 0 || len(plan.RestartRequired) != 0 || plan.ConfirmationRequired || !slices.Equal(plan.Unchanged, wantUnchanged) {
			t.Fatalf("a Bundle-selected plugin already resolved by the resolver must be a no-op; order-independent got %+v", plan)
		}
	}
}

func TestPlanV1ActionSetIsClosed(t *testing.T) {
	want := []string{"disable", "remove", "delete-data", "convert-data", "update", "enable"}
	if !slices.Equal(PlanActions(), want) || IsPlanAction("install") {
		t.Fatalf("actions=%v, want closed plan-v1 vocabulary %v and reject install", PlanActions(), want)
	}
	for _, action := range want {
		if !IsPlanAction(action) {
			t.Errorf("advertised action %q is rejected", action)
		}
	}
}

package operations

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

func pcid(t *testing.T, value string) core.CanonicalID {
	t.Helper()
	return core.MustCanonicalID(value)
}

func pbuiltin(t *testing.T, id string, requires ...plugin.Requirement) plugin.Definition {
	t.Helper()
	return plugin.Definition{
		ID:       pcid(t, id),
		Version:  "1.0.0",
		Runtime:  plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: requires,
	}
}

func preq(t *testing.T, id string, major int) plugin.Requirement {
	t.Helper()
	return plugin.Requirement{Plugin: pcid(t, id), CompatibleMajor: major}
}

func penv(t *testing.T, id string, plugins ...string) environment.Environment {
	t.Helper()
	env := environment.Environment{ID: pcid(t, id)}
	for _, p := range plugins {
		env.Plugins = append(env.Plugins, environment.ExtensionRequirement{ID: pcid(t, p), CompatibleMajor: 1})
	}
	return env
}

func pdbProvider(t *testing.T, id string, provider environment.DatabaseProvider) plugin.Capability {
	t.Helper()
	return plugin.Capability{
		Kind:              plugin.CapabilityDatabaseProvider,
		ID:                pcid(t, id),
		DatabaseProviders: []environment.DatabaseProvider{provider},
	}
}

func codesOf(plan Plan) map[string]bool {
	got := map[string]bool{}
	for _, r := range plan.Reasons {
		got[r.Code] = true
	}
	for _, c := range plan.Conflicts {
		got[c.Code] = true
	}
	return got
}

// PM2-01: A requires B, B requires C. Disabling B stops A with it; C and any
// unrelated plugin stay unchanged; confirmation is required; nothing is applied.
func TestPluginPlanPM201RequiredDependencyClosure(t *testing.T) {
	a := pbuiltin(t, "a", preq(t, "b", 1))
	b := pbuiltin(t, "b", preq(t, "c", 1))
	c := pbuiltin(t, "c")
	env := penv(t, "development", "a", "b", "c")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{a, b, c},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionDisable,
		Plugin:       pcid(t, "b"),
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if got := plan.Candidates; len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("candidates=%v, want [a b]", got)
	}
	if got := plan.Additional; len(got) != 1 || got[0] != "a" {
		t.Fatalf("additional=%v, want [a]", got)
	}
	if got := plan.Unchanged; len(got) != 1 || got[0] != "c" {
		t.Fatalf("unchanged=%v, want [c]", got)
	}
	if !plan.ConfirmationRequired {
		t.Fatal("confirmationRequired must be true when a dependent is added")
	}
	if !plan.SourcesPreserved || !plan.DataPreserved {
		t.Fatalf("disable must preserve sources and data: sources=%t data=%t", plan.SourcesPreserved, plan.DataPreserved)
	}
	if plan.SelectionChanged {
		t.Fatal("selectionChanged must always be false")
	}
	if !hasPlanReason(plan, PlanReasonDependentMustBeStopped) {
		t.Fatalf("a dependent must be named as a reason: %+v", plan.Reasons)
	}
	// The preview is not a state change; editing and lock issuance remain explicit.
	if plan.Digest == "" {
		t.Fatal("a plan must carry a digest")
	}
}

// Pinned independent expectation: disabling b removes only its selected ID;
// optional capability provider state is reported by the separate diagnostic
// projection, not guessed by this selection preview.
func TestPluginPlanDisablingLeavesUnrelatedSelectedPluginAlone(t *testing.T) {
	b := pbuiltin(t, "b")
	x := plugin.Definition{ID: pcid(t, "x"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, Provides: []plugin.Capability{pdbProvider(t, "feature.x", environment.ProviderPostgres)}}
	env := penv(t, "development", "b", "x")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{b, x},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionDisable,
		Plugin:       pcid(t, "b"),
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if got := plan.Candidates; len(got) != 1 || got[0] != "b" {
		t.Fatalf("candidates=%v, want [b] only (no optional dependent)", got)
	}
	if len(plan.Additional) != 0 {
		t.Fatalf("additional must be empty, got %v", plan.Additional)
	}
	if got := plan.Unchanged; len(got) != 1 || got[0] != "x" {
		t.Fatalf("unchanged=%v, want [x]", got)
	}
	if plan.ConfirmationRequired {
		t.Fatal("no dependent means no confirmation is required")
	}
}

// A plugin the Workspace does not declare is a missing target, not a refusal to
// touch the others.
func TestPluginPlanMissingTargetPlugin(t *testing.T) {
	b := pbuiltin(t, "b")
	env := penv(t, "development", "b")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{b},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionDisable,
		Plugin:       pcid(t, "absent"),
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if len(plan.Candidates) != 0 {
		t.Fatalf("an undeclared target must produce no candidates, got %v", plan.Candidates)
	}
	if !hasPlanReason(plan, PlanReasonPluginNotDeclared) {
		t.Fatalf("want plugin-not-declared, got %+v", plan.Reasons)
	}
}

// PM2-04: a required dependency that is not declared at all is unresolved, and
// the plan refuses without adding other plugins to the candidate set.
func TestPluginPlanUnresolvedDependency(t *testing.T) {
	b := pbuiltin(t, "b", preq(t, "c", 1)) // c is never declared
	env := penv(t, "development", "b")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{b},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionRemove,
		Plugin:       pcid(t, "b"),
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if len(plan.Candidates) != 0 {
		t.Fatalf("an unresolved dependency must refuse, got candidates %v", plan.Candidates)
	}
	if len(plan.Unresolved) != 1 || plan.Unresolved[0] != "b:c" {
		t.Fatalf("unresolved=%v, want [b:c]", plan.Unresolved)
	}
	if !hasPlanReason(plan, PlanReasonDependencyUnresolved) {
		t.Fatalf("want dependency-unresolved, got %+v", plan.Reasons)
	}
}

// A version mismatch is a version reason carrying its PLUGIN_RESOLVE_* code,
// never a conflict or an unresolved-declaration reason.
func TestPluginPlanVersionMismatchIsAVersionReason(t *testing.T) {
	a := pbuiltin(t, "a", preq(t, "b", 2)) // demands major 2
	b := pbuiltin(t, "b")                  // only 1.0.0 exists
	env := penv(t, "development", "a", "b")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{a, b},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionDisable,
		Plugin:       pcid(t, "a"),
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	reason, ok := findPlanReason(plan, PlanReasonVersionUnsupported)
	if !ok {
		t.Fatalf("want version-unsupported, got %+v", plan.Reasons)
	}
	if reason.ResolverCode != plugin.DiagnosticNoCompatiblePlugin {
		t.Fatalf("version-unsupported must map to %q, got %q", plugin.DiagnosticNoCompatiblePlugin, reason.ResolverCode)
	}
	if hasPlanReason(plan, PlanReasonContractIncompatible) || hasPlanReason(plan, PlanReasonDependencyUnresolved) {
		t.Fatalf("a version mismatch must not be a conflict or unresolved reason: %+v", plan.Reasons)
	}
	if len(plan.Candidates) != 0 {
		t.Fatalf("a version mismatch must refuse, got candidates %v", plan.Candidates)
	}
}

// PM2-09: a cycle is reported in cycles, mapped to PLUGIN_RESOLVE_DEPENDENCY_CYCLE,
// and produces no candidates.
func TestPluginPlanDependencyCycle(t *testing.T) {
	a := pbuiltin(t, "a", preq(t, "b", 1))
	b := pbuiltin(t, "b", preq(t, "a", 1))
	env := penv(t, "development", "a", "b")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{a, b},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionDisable,
		Plugin:       pcid(t, "a"),
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if len(plan.Cycles) == 0 {
		t.Fatalf("a cycle must be reported, got %+v", plan.Cycles)
	}
	reason, ok := findPlanReason(plan, PlanReasonDependencyCycle)
	if !ok || reason.ResolverCode != plugin.DiagnosticDependencyCycle {
		t.Fatalf("want dependency-cycle mapped to %q, got %+v", plugin.DiagnosticDependencyCycle, plan.Reasons)
	}
	if len(plan.Candidates) != 0 {
		t.Fatalf("a cycle must refuse, got candidates %v", plan.Candidates)
	}
}

// A declared plugin the environment does not select cannot be disabled.
func TestPluginPlanEnvNotSelected(t *testing.T) {
	b := pbuiltin(t, "b")
	unrelated := pbuiltin(t, "unrelated")
	env := penv(t, "development", "unrelated")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{b, unrelated},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionDisable,
		Plugin:       pcid(t, "b"),
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if !hasPlanReason(plan, PlanReasonEnvNotSelected) {
		t.Fatalf("want env-not-selected, got %+v", plan.Reasons)
	}
	if len(plan.Candidates) != 0 {
		t.Fatalf("an inactive target must produce no candidates, got %v", plan.Candidates)
	}
}

// delete-data and convert-data are irreversible: data is not preserved and
// confirmation is required.
func TestPluginPlanDataChangeIsIrreversible(t *testing.T) {
	b := pbuiltin(t, "b")
	env := penv(t, "development", "b")
	for _, action := range []string{PlanActionDeleteData, PlanActionConvertData} {
		plan, err := PluginPlan(PluginPlanInput{
			Plugins:      []plugin.Definition{b},
			Environments: []environment.Environment{env},
			Environment:  pcid(t, "development"),
			Action:       action,
			Plugin:       pcid(t, "b"),
		})
		if err != nil {
			t.Fatalf("%s: PluginPlan: %v", action, err)
		}
		if plan.DataPreserved {
			t.Fatalf("%s must not report data preserved", action)
		}
		if !plan.SourcesPreserved {
			t.Fatalf("%s must still preserve sources", action)
		}
		if !plan.ConfirmationRequired {
			t.Fatalf("%s must require its own confirmation", action)
		}
		if !hasPlanReason(plan, PlanReasonIrreversibleOperation) {
			t.Fatalf("%s must name the irreversibility, got %+v", action, plan.Reasons)
		}
	}
}

func updateLock(t *testing.T, env string, entries ...plugin.LockedPlugin) plugin.Lock {
	t.Helper()
	return plugin.Lock{
		FormatVersion: plugin.LockFormatVersion,
		Environments:  []plugin.EnvironmentLock{{Environment: pcid(t, env), Plugins: entries}},
	}
}

// update separates every change kind, requires a restart for a static Go binary
// and regeneration only when build inputs moved.
func TestPluginPlanUpdateDiff(t *testing.T) {
	p1 := pbuiltin(t, "p", preq(t, "q", 1))
	p1.Provides = []plugin.Capability{pdbProvider(t, "database.x", environment.ProviderPostgres)}
	p1.Artifact = plugin.Artifact{Digest: "sha256:" + repeat("a", 64)}
	p2 := plugin.Definition{ID: pcid(t, "p"), Version: "2.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, Requires: []plugin.Requirement{preq(t, "q", 1), preq(t, "r", 1)}}
	p2.Provides = []plugin.Capability{pdbProvider(t, "database.x", environment.ProviderPostgres), pdbProvider(t, "database.y", environment.ProviderOracle)}
	p2.Artifact = plugin.Artifact{Digest: "sha256:" + repeat("b", 64)}
	q := pbuiltin(t, "q")
	r := pbuiltin(t, "r")
	env := penv(t, "development", "p", "q", "r")

	curLock := updateLock(t, "development", plugin.LockedPlugin{
		ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: plugin.DefinitionFingerprint(p1),
		ArtifactDigest: "sha256:" + repeat("a", 64), BuildPlanFingerprint: "bp1",
	})
	tgtLock := updateLock(t, "development", plugin.LockedPlugin{
		ID: pcid(t, "p"), Version: "2.0.0", Fingerprint: plugin.DefinitionFingerprint(p2),
		ArtifactDigest: "sha256:" + repeat("b", 64), BuildPlanFingerprint: "bp2",
	})
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{p1, p2, q, r},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionUpdate,
		Plugin:       pcid(t, "p"),
		Lock:         &curLock,
		TargetLock:   &tgtLock,
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if plan.Diff == nil {
		t.Fatal("an update plan must carry a diff")
	}
	d := plan.Diff
	if !d.VersionChanged || !d.ContractChanged || !d.ProviderChanged || !d.ArtifactChanged || !d.BuildPlanChanged || !d.DependencyChanged {
		t.Fatalf("every change kind must be separated: %+v", d)
	}
	if len(plan.RestartRequired) != 1 || plan.RestartRequired[0] != "p" {
		t.Fatalf("a builtin plugin update must require a restart, got %v", plan.RestartRequired)
	}
	if len(plan.RegenerationRequired) != 1 || plan.RegenerationRequired[0] != "p" {
		t.Fatalf("changed build inputs must require regeneration, got %v", plan.RegenerationRequired)
	}
	if hasPlanReason(plan, PlanReasonContractMismatch) {
		t.Fatalf("matching fingerprints must not be a contract mismatch: %+v", plan.Reasons)
	}
}

// A build-input-only change (same version, same contract) requires regeneration
// but is the narrowest possible update.
func TestPluginPlanUpdateRegenerationOnly(t *testing.T) {
	p1 := pbuiltin(t, "p")
	env := penv(t, "development", "p")
	fp := plugin.DefinitionFingerprint(p1)
	curLock := updateLock(t, "development", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: fp, ArtifactDigest: "sha256:" + repeat("a", 64), BuildPlanFingerprint: "bp1"})
	tgtLock := updateLock(t, "development", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: fp, ArtifactDigest: "sha256:" + repeat("a", 64), BuildPlanFingerprint: "bp2"})
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{p1},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionUpdate,
		Plugin:       pcid(t, "p"),
		Lock:         &curLock,
		TargetLock:   &tgtLock,
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if plan.Diff == nil || !plan.Diff.BuildPlanChanged || plan.Diff.VersionChanged || plan.Diff.ContractChanged {
		t.Fatalf("only the build plan changed: %+v", plan.Diff)
	}
	if len(plan.RegenerationRequired) != 1 {
		t.Fatalf("regeneration required, got %v", plan.RegenerationRequired)
	}
}

// PM2-12: a lock whose contract fingerprint no longer matches the declaration it
// pins is a contract mismatch, and the update is not shown as compatible.
func TestPluginPlanUpdateContractMismatch(t *testing.T) {
	p1 := pbuiltin(t, "p")
	env := penv(t, "development", "p")
	stale := updateLock(t, "development", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: "diverged", ArtifactDigest: "sha256:" + repeat("a", 64), BuildPlanFingerprint: "bp1"})
	tgt := updateLock(t, "development", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: "diverged2", ArtifactDigest: "sha256:" + repeat("a", 64), BuildPlanFingerprint: "bp2"})
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{p1},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionUpdate,
		Plugin:       pcid(t, "p"),
		Lock:         &stale,
		TargetLock:   &tgt,
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if !hasPlanReason(plan, PlanReasonContractMismatch) {
		t.Fatalf("want contract-mismatch, got %+v", plan.Reasons)
	}
}

// update without a target lock names the missing input rather than inventing a
// diff.
func TestPluginPlanUpdateWithoutTargetLock(t *testing.T) {
	p1 := pbuiltin(t, "p")
	env := penv(t, "development", "p")
	cur := updateLock(t, "development", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: plugin.DefinitionFingerprint(p1)})
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{p1},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionUpdate,
		Plugin:       pcid(t, "p"),
		Lock:         &cur,
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if plan.Diff != nil {
		t.Fatalf("no target lock must yield no diff, got %+v", plan.Diff)
	}
	if !hasPlanReason(plan, PlanReasonLockNotProvided) {
		t.Fatalf("want lock-not-provided, got %+v", plan.Reasons)
	}
}

// A lock that describes another environment is a source-fingerprint mismatch.
func TestPluginPlanUpdateLockForAnotherEnvironment(t *testing.T) {
	p1 := pbuiltin(t, "p")
	env := penv(t, "development", "p")
	other := updateLock(t, "production", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: plugin.DefinitionFingerprint(p1)})
	tgt := updateLock(t, "development", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: plugin.DefinitionFingerprint(p1)})
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{p1},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionUpdate,
		Plugin:       pcid(t, "p"),
		Lock:         &other,
		TargetLock:   &tgt,
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if !hasPlanReason(plan, PlanReasonSourceFingerprintMismatch) {
		t.Fatalf("want source-fingerprint-mismatch, got %+v", plan.Reasons)
	}
}

// Two providers of one contract are a conflict, named distinctly from a
// duplicate declaration.
func TestPluginPlanRestartRequirementUsesExactResolvedVersion(t *testing.T) {
	builtin := pbuiltin(t, "tei.plan.runtime")
	process := builtin
	process.Version = "2.0.0"
	process.Runtime = plugin.Runtime{Kind: plugin.RuntimeProcess, Command: "worker"}

	for _, tc := range []struct {
		major       int
		wantRestart bool
	}{
		{major: 1, wantRestart: true},
		{major: 2, wantRestart: false},
	} {
		for _, definitions := range [][]plugin.Definition{{builtin, process}, {process, builtin}} {
			env := environment.Environment{ID: pcid(t, "development"), Plugins: []environment.ExtensionRequirement{{ID: builtin.ID, CompatibleMajor: tc.major}}}
			plan, err := PluginPlan(PluginPlanInput{
				Plugins: definitions, Environments: []environment.Environment{env},
				Environment: env.ID, Action: PlanActionDisable, Plugin: builtin.ID,
			})
			if err != nil {
				t.Fatalf("major %d, definitions %v: %v", tc.major, []string{definitions[0].Version, definitions[1].Version}, err)
			}
			if got := len(plan.RestartRequired) == 1 && plan.RestartRequired[0] == string(builtin.ID); got != tc.wantRestart {
				t.Fatalf("major %d, definitions %v: restartRequired=%v, want builtin=%t", tc.major, []string{definitions[0].Version, definitions[1].Version}, plan.RestartRequired, tc.wantRestart)
			}
		}
	}
}

func TestPluginPlanRestartRequirementIsConservativeWhenSelectionDoesNotResolve(t *testing.T) {
	builtin := pbuiltin(t, "tei.plan.unresolved_builtin")
	broken := pbuiltin(t, "tei.plan.unresolved_broken", preq(t, "tei.plan.missing", 1))
	env := penv(t, "development", "tei.plan.unresolved_builtin", "tei.plan.unresolved_broken")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{builtin, broken}, Environments: []environment.Environment{env},
		Environment: env.ID, Action: PlanActionDisable, Plugin: builtin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Candidates) != 1 || plan.Candidates[0] != string(builtin.ID) {
		t.Fatalf("literal-row fallback should still name the disable candidate: %+v", plan)
	}
	if len(plan.RestartRequired) != 1 || plan.RestartRequired[0] != string(builtin.ID) {
		t.Fatalf("unresolved selection must conservatively retain the builtin restart requirement: %v", plan.RestartRequired)
	}
}

func TestPluginPlanRestartRequirementIsOrderIndependentAcrossUnresolvedDefinitions(t *testing.T) {
	builtin := pbuiltin(t, "tei.plan.unresolved_runtime")
	process := builtin
	process.Version = "2.0.0"
	process.Runtime = plugin.Runtime{Kind: plugin.RuntimeProcess, Command: "worker"}
	broken := pbuiltin(t, "tei.plan.unresolved_broken", preq(t, "tei.plan.missing", 1))
	env := penv(t, "development", "tei.plan.unresolved_runtime", "tei.plan.unresolved_broken")
	for _, definitions := range [][]plugin.Definition{{builtin, process, broken}, {process, broken, builtin}} {
		plan, err := PluginPlan(PluginPlanInput{
			Plugins: definitions, Environments: []environment.Environment{env},
			Environment: env.ID, Action: PlanActionDisable, Plugin: builtin.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.RestartRequired) != 1 || plan.RestartRequired[0] != string(builtin.ID) {
			t.Fatalf("an unresolved multi-version identity with any builtin version must request restart independent of catalog order: %v", plan.RestartRequired)
		}
	}
}

func TestPluginPlanUpdateRestartRequirementUsesTargetLockVersion(t *testing.T) {
	builtin := pbuiltin(t, "tei.plan.update_runtime")
	process := builtin
	process.Version = "2.0.0"
	process.Runtime = plugin.Runtime{Kind: plugin.RuntimeProcess, Command: "worker"}
	env := penv(t, "development", "tei.plan.update_runtime")

	for _, tc := range []struct {
		current     plugin.Definition
		target      plugin.Definition
		wantRestart bool
	}{
		{current: builtin, target: process, wantRestart: false},
		{current: process, target: builtin, wantRestart: true},
	} {
		currentLock := updateLock(t, "development", plugin.LockedPlugin{
			ID: tc.current.ID, Version: tc.current.Version, Fingerprint: plugin.DefinitionFingerprint(tc.current),
		})
		targetLock := updateLock(t, "development", plugin.LockedPlugin{
			ID: tc.target.ID, Version: tc.target.Version, Fingerprint: plugin.DefinitionFingerprint(tc.target),
		})
		for _, definitions := range [][]plugin.Definition{{builtin, process}, {process, builtin}} {
			plan, err := PluginPlan(PluginPlanInput{
				Plugins: definitions, Environments: []environment.Environment{env},
				Environment: env.ID, Action: PlanActionUpdate, Plugin: builtin.ID,
				Lock: &currentLock, TargetLock: &targetLock,
			})
			if err != nil {
				t.Fatal(err)
			}
			if plan.Diff == nil || !plan.Diff.VersionChanged {
				t.Fatalf("update must compare exact current and target pins: %+v", plan.Diff)
			}
			got := len(plan.RestartRequired) == 1 && plan.RestartRequired[0] == string(builtin.ID)
			if got != tc.wantRestart {
				t.Fatalf("target runtime %s: restartRequired=%v, want builtin=%t", tc.target.Runtime.Kind, plan.RestartRequired, tc.wantRestart)
			}
		}
	}
}

// A stop is planned on the versions the current lock pins, not on the version
// the declarations would select next. A lock that no longer matches the
// declarations cannot say what stays, so it is an input problem.
func TestPluginPlanStopsTheVersionsTheCurrentLockPins(t *testing.T) {
	target := pbuiltin(t, "target")
	env := penv(t, "development", "r", "target")
	for _, tc := range []struct {
		name           string
		oldUses, nowOn bool // whether r@1.0.0 and r@1.1.0 require the target
	}{{"only the pinned version uses the target", true, false}, {"only the next version uses the target", false, true}} {
		pinned, next := pbuiltin(t, "r"), pbuiltin(t, "r")
		next.Version = "1.1.0"
		if tc.oldUses {
			pinned.Requires = []plugin.Requirement{preq(t, "target", 1)}
		}
		if tc.nowOn {
			next.Requires = []plugin.Requirement{preq(t, "target", 1)}
		}
		lock, err := (plugin.Catalog{Plugins: []plugin.Definition{pinned, target}}).BuildLockScoped([]environment.Environment{env})
		if err != nil {
			t.Fatal(err)
		}
		input := PluginPlanInput{Plugins: []plugin.Definition{pinned, next, target}, Environments: []environment.Environment{env},
			Environment: env.ID, Action: PlanActionDisable, Plugin: target.ID}
		for _, with := range []struct {
			lock *plugin.Lock
			uses bool
		}{{&lock, tc.oldUses}, {nil, tc.nowOn}} {
			input.Lock = with.lock
			plan, err := PluginPlan(input)
			if err != nil {
				t.Fatal(err)
			}
			if stops := slices.Contains(plan.Additional, "r"); stops != with.uses || slices.Contains(plan.Unchanged, "r") == with.uses {
				t.Errorf("%s, lock=%t: additional=%v unchanged=%v", tc.name, with.lock != nil, plan.Additional, plan.Unchanged)
			}
		}

		pinned.Provides = []plugin.Capability{pdbProvider(t, "database.x", environment.ProviderPostgres)}
		input.Plugins, input.Lock = []plugin.Definition{pinned, next, target}, &lock
		for _, action := range []string{PlanActionDisable, PlanActionRemove, PlanActionDeleteData, PlanActionConvertData} {
			input.Action = action
			if plan, err := PluginPlan(input); !plugin.IsLockMismatch(err) || plan.Snapshot.PluginLockFingerprint == "" {
				t.Errorf("%s with a stale lock: %v, %+v", action, err, plan)
			}
		}
	}
}

func TestPluginPlanTargetLockIsIgnoredOutsideUpdate(t *testing.T) {
	p := pbuiltin(t, "p")
	env := penv(t, "development", "p")
	unused := updateLock(t, "development", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: "unused"})
	plan, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{p}, Environments: []environment.Environment{env},
		Environment: env.ID, Action: PlanActionDisable, Plugin: p.ID, TargetLock: &unused,
	})
	if err != nil {
		t.Fatalf("disable with an irrelevant target lock: %v", err)
	}
	if plan.Snapshot.TargetLockFingerprint != "" {
		t.Fatalf("non-update actions must not snapshot an unused target lock: %+v", plan.Snapshot)
	}
}

func TestPluginPlanMultipleProvidersConflict(t *testing.T) {
	one := plugin.Definition{ID: pcid(t, "one"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, Provides: []plugin.Capability{pdbProvider(t, "database.x", environment.ProviderPostgres)}}
	two := plugin.Definition{ID: pcid(t, "two"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, Provides: []plugin.Capability{pdbProvider(t, "database.x", environment.ProviderPostgres)}}
	// A plugin that requires the capability makes the resolver refuse this
	// selection. The plan still has to name the two providers.
	user := plugin.Definition{ID: pcid(t, "user"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, RequiresCapabilities: []plugin.CapabilityRequirement{{Kind: plugin.CapabilityDatabaseProvider, ID: pcid(t, "database.x")}}}
	env := penv(t, "development", "one", "two", "user")
	plan, err := PluginPlan(PluginPlanInput{
		Plugins:      []plugin.Definition{one, two, user},
		Environments: []environment.Environment{env},
		Environment:  pcid(t, "development"),
		Action:       PlanActionDisable,
		Plugin:       pcid(t, "one"),
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	found := false
	for _, c := range plan.Conflicts {
		if c.Kind == ConflictMultipleProviders && c.Code == PlanReasonContractIncompatible {
			found = true
		}
	}
	if !found {
		t.Fatalf("want a multiple-providers conflict, got %+v", plan.Conflicts)
	}
}

// The provider of a required capability cannot be stopped alone, and enabling it
// is the way out of a selection that lacks it.
func TestPluginPlanFollowsRequiredCapabilities(t *testing.T) {
	provider := plugin.Definition{ID: pcid(t, "provider"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, Provides: []plugin.Capability{pdbProvider(t, "database.x", environment.ProviderPostgres)}}
	user := plugin.Definition{ID: pcid(t, "user"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, RequiresCapabilities: []plugin.CapabilityRequirement{{Kind: plugin.CapabilityDatabaseProvider, ID: pcid(t, "database.x")}}}
	other := plugin.Definition{ID: pcid(t, "other"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}}
	plan := func(action string, target plugin.Definition, selected ...string) Plan {
		t.Helper()
		got, err := PluginPlan(PluginPlanInput{
			Plugins:      []plugin.Definition{provider, user, other},
			Environments: []environment.Environment{penv(t, "development", selected...)},
			Environment:  pcid(t, "development"), Action: action, Plugin: target.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	stop := plan(PlanActionDisable, provider, "user", "provider")
	if strings.Join(stop.Candidates, ",") != "provider,user" || !stop.ConfirmationRequired {
		t.Fatalf("stopping the only provider: %+v", stop)
	}
	// Another unmet need refuses the selection, not this relation.
	user.RequiresCapabilities = append(user.RequiresCapabilities, plugin.CapabilityRequirement{Kind: plugin.CapabilityDatabaseProvider, ID: pcid(t, "database.y")})
	stop = plan(PlanActionDisable, provider, "user", "provider")
	if strings.Join(stop.Candidates, ",") != "provider,user" {
		t.Fatalf("stopping a provider in a refused selection: %+v", stop)
	}
	user.RequiresCapabilities = user.RequiresCapabilities[:1]
	add := plan(PlanActionEnable, provider, "user")
	if len(add.Reasons) != 0 || strings.Join(add.Candidates, ",") != "provider" || strings.Join(add.Unchanged, ",") != "user" ||
		len(add.OptionalFeaturesGained) != 1 {
		t.Fatalf("enabling the missing provider: %+v", add)
	}
	if got := plan(PlanActionEnable, other, "user"); len(got.Reasons) == 0 || len(got.Candidates) != 0 {
		t.Fatalf("enabling a plugin that does not meet the need: %+v", got)
	}
	if got := plan(PlanActionEnable, user, "user"); len(got.Reasons) == 0 || len(got.Unchanged) != 0 {
		t.Fatalf("a refused selection must not look like a no-op: %+v", got)
	}
}

// Only the selected versions say what depends on what. Another declared version
// neither adds a plugin to stop nor blocks the plan.
func TestPluginPlanReadsTheSelectedVersionsDependencies(t *testing.T) {
	builtin := plugin.Runtime{Kind: plugin.RuntimeBuiltin}
	target := plugin.Definition{ID: pcid(t, "target"), Version: "1.0.0", Runtime: builtin}
	free := plugin.Definition{ID: pcid(t, "r"), Version: "1.0.0", Runtime: builtin}
	bound := plugin.Definition{ID: pcid(t, "r"), Version: "2.0.0", Runtime: builtin,
		Requires: []plugin.Requirement{{Plugin: target.ID, CompatibleMajor: 1}, {Plugin: pcid(t, "absent"), CompatibleMajor: 1}}}
	for _, plugins := range [][]plugin.Definition{{target, free, bound}, {bound, free, target}} {
		plan, err := PluginPlan(PluginPlanInput{
			Plugins:      plugins,
			Environments: []environment.Environment{penv(t, "development", "target", "r")},
			Environment:  pcid(t, "development"), Action: PlanActionDisable, Plugin: target.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(plan.Candidates, ",") != "target" || strings.Join(plan.Unchanged, ",") != "r" || len(plan.Reasons) != 0 {
			t.Fatalf("an unselected version changed the plan: %+v", plan)
		}
	}
}

// Stopping a plugin also drops the dependencies only it brought in. When one of
// them provided a required capability, the plan names the plugin that loses it.
func TestPluginPlanReportsAProviderThatLeavesWithTheTarget(t *testing.T) {
	builtin := plugin.Runtime{Kind: plugin.RuntimeBuiltin}
	lib := plugin.Definition{ID: pcid(t, "lib"), Version: "1.0.0", Runtime: builtin, Provides: []plugin.Capability{pdbProvider(t, "database.x", environment.ProviderPostgres)}}
	app := plugin.Definition{ID: pcid(t, "app"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeProcess}, Requires: []plugin.Requirement{{Plugin: lib.ID, CompatibleMajor: 1}}}
	user := plugin.Definition{ID: pcid(t, "user"), Version: "1.0.0", Runtime: builtin, RequiresCapabilities: []plugin.CapabilityRequirement{{Kind: plugin.CapabilityDatabaseProvider, ID: pcid(t, "database.x")}}}
	bundle := plugin.Bundle{ID: pcid(t, "suite"), Version: "1.0.0", Plugins: []plugin.Requirement{{Plugin: app.ID, CompatibleMajor: 1}, {Plugin: user.ID, CompatibleMajor: 1}}}
	bundled := penv(t, "development")
	bundled.Bundles = []environment.ExtensionRequirement{{ID: bundle.ID, CompatibleMajor: 1}}
	for _, tc := range []struct {
		name string
		env  environment.Environment
		want bool
		// The dependency stays only when the environment selects it another way.
		unchanged, restart string
	}{
		{"brought in by the target alone", penv(t, "development", "app", "user"), true, "user", "lib"},
		{"brought in through a bundle", bundled, true, "user", "lib"},
		{"also selected directly", penv(t, "development", "app", "user", "lib"), false, "lib,user", ""},
	} {
		plan, err := PluginPlan(PluginPlanInput{
			Plugins: []plugin.Definition{lib, app, user}, Bundles: []plugin.Bundle{bundle},
			Environments: []environment.Environment{tc.env},
			Environment:  pcid(t, "development"), Action: PlanActionDisable, Plugin: app.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		reported := len(plan.Reasons) == 1 && strings.Contains(plan.Reasons[0].Message, "user requires capability") &&
			strings.Contains(plan.Reasons[0].Message, "lib") && plan.ConfirmationRequired
		if strings.Join(plan.Candidates, ",") != "app" || reported != tc.want || (!tc.want && len(plan.Reasons) != 0) ||
			strings.Join(plan.Unchanged, ",") != tc.unchanged || strings.Join(plan.RestartRequired, ",") != tc.restart {
			t.Fatalf("%s: %+v", tc.name, plan)
		}
	}
}

// A selection refused only for a capability still says which versions it holds.
func TestPluginPlanReadsASelectionRefusedForACapability(t *testing.T) {
	builtin := plugin.Runtime{Kind: plugin.RuntimeBuiltin}
	needs := func(id string) []plugin.CapabilityRequirement {
		return []plugin.CapabilityRequirement{{Kind: plugin.CapabilityDatabaseProvider, ID: pcid(t, id)}}
	}
	on := func(id string) []plugin.Requirement {
		return []plugin.Requirement{{Plugin: pcid(t, id), CompatibleMajor: 1}}
	}
	broken := plugin.Definition{ID: pcid(t, "broken"), Version: "1.0.0", Runtime: builtin, RequiresCapabilities: needs("database.none")}
	target := plugin.Definition{ID: pcid(t, "target"), Version: "1.0.0", Runtime: builtin}
	mid := plugin.Definition{ID: pcid(t, "mid"), Version: "1.0.0", Runtime: builtin, Requires: on("target")}
	r1 := plugin.Definition{ID: pcid(t, "r"), Version: "1.0.0", Runtime: builtin}
	r2 := plugin.Definition{ID: pcid(t, "r"), Version: "2.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeProcess}}
	r1OnMid, r2OnTarget := r1, r2
	r1OnMid.Requires, r2OnTarget.Requires = on("mid"), on("target")
	lib := plugin.Definition{ID: pcid(t, "lib"), Version: "1.0.0", Runtime: builtin, Provides: []plugin.Capability{pdbProvider(t, "database.x", environment.ProviderPostgres)}}
	app := plugin.Definition{ID: pcid(t, "app"), Version: "1.0.0", Runtime: builtin, Requires: on("lib")}
	user := plugin.Definition{ID: pcid(t, "user"), Version: "1.0.0", Runtime: builtin, RequiresCapabilities: needs("database.x")}
	for _, tc := range []struct {
		name       string
		plugins    []plugin.Definition
		rows       []string
		stop       plugin.Definition
		candidates string
		code       string
		subject    string
		confirm    bool
	}{
		{"only another version needs the target", []plugin.Definition{target, r1, r2OnTarget, broken}, []string{"r", "broken"}, target, "", PlanReasonEnvNotSelected, "target", false},
		{"the selected version needs it through another", []plugin.Definition{target, mid, r1OnMid, r2, broken}, []string{"r", "target", "broken"}, target, "mid,r,target", PlanReasonDependentMustBeStopped, "r", true},
		{"the provider leaves with the target", []plugin.Definition{lib, app, user, broken}, []string{"app", "user", "broken"}, app, "app", PlanReasonDependencyUnresolved, "user", true},
	} {
		plan, err := PluginPlan(PluginPlanInput{
			Plugins: tc.plugins, Environments: []environment.Environment{penv(t, "development", tc.rows...)},
			Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: tc.stop.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		named := slices.ContainsFunc(plan.Reasons, func(reason PlanReason) bool { return reason.Code == tc.code && reason.Subject == tc.subject })
		if strings.Join(plan.Candidates, ",") != tc.candidates || !named || plan.ConfirmationRequired != tc.confirm {
			t.Fatalf("%s: %+v", tc.name, plan)
		}
	}
	// The version that is not selected is builtin; the selected one is not.
	major2 := penv(t, "development", "broken")
	major2.Plugins = append(major2.Plugins, environment.ExtensionRequirement{ID: r2.ID, CompatibleMajor: 2})
	plan, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{r1, r2, broken}, Environments: []environment.Environment{major2},
		Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: r2.ID,
	})
	if err != nil || strings.Join(plan.Candidates, ",") != "r" || len(plan.RestartRequired) != 0 {
		t.Fatalf("restart must follow the selected version: %+v %v", plan, err)
	}
}

// The digest covers the plan content: changing any candidate changes it.
func TestPluginPlanDigestChangesWithCandidates(t *testing.T) {
	a := pbuiltin(t, "a", preq(t, "b", 1))
	b := pbuiltin(t, "b")
	env := penv(t, "development", "a", "b")
	base, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{a, b}, Environments: []environment.Environment{env},
		Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: pcid(t, "b"),
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	// Same input yields a byte-identical digest.
	again, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{a, b}, Environments: []environment.Environment{env},
		Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: pcid(t, "b"),
	})
	if err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	if base.Digest != again.Digest {
		t.Fatalf("digest is not stable: %q vs %q", base.Digest, again.Digest)
	}
	// A plan whose candidate set differs must have a different digest.
	tampered := base
	tampered.Candidates = append([]string{"b"}, "a")
	if planDigest(tampered) == base.Digest {
		t.Fatal("changing a candidate must change the digest")
	}
}

// The plan never mutates its input: normalization inside
// plugin.DefinitionFingerprint sorts capability slices in place, so the planner
// must work on copies. Requires are declared out of order to catch a leak.
func TestPluginPlanDoesNotMutateInput(t *testing.T) {
	a := plugin.Definition{ID: pcid(t, "a"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{preq(t, "z", 1), preq(t, "b", 1)}}
	z := pbuiltin(t, "z")
	b := pbuiltin(t, "b")
	plugins := []plugin.Definition{a, z, b}
	env := penv(t, "development", "a", "z", "b")
	before, err := json.Marshal(plugins)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PluginPlan(PluginPlanInput{
		Plugins: plugins, Environments: []environment.Environment{env},
		Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: pcid(t, "b"),
	}); err != nil {
		t.Fatalf("PluginPlan: %v", err)
	}
	after, err := json.Marshal(plugins)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("input mutated:\nbefore=%s\nafter=%s", before, after)
	}
}

func TestPluginPlanRejectsUnknownActionAndEnvironment(t *testing.T) {
	b := pbuiltin(t, "b")
	env := penv(t, "development", "b")
	if _, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{b}, Environments: []environment.Environment{env},
		Environment: pcid(t, "development"), Action: "apply", Plugin: pcid(t, "b"),
	}); err == nil {
		t.Fatal("an action outside the closed set must be refused")
	}
	if _, err := PluginPlan(PluginPlanInput{
		Plugins: []plugin.Definition{b}, Environments: []environment.Environment{env},
		Environment: pcid(t, "nowhere"), Action: PlanActionDisable, Plugin: pcid(t, "b"),
	}); err == nil {
		t.Fatal("an unknown environment must be refused")
	}
}

// Every reason code the planner can emit is produced by one of the inputs
// above, so no declared word is dead.
func TestPluginPlanEveryReasonCodeIsProduced(t *testing.T) {
	got := map[string]bool{}
	collect := func(t *testing.T, in PluginPlanInput) {
		t.Helper()
		plan, err := PluginPlan(in)
		if err != nil {
			t.Fatalf("PluginPlan: %v", err)
		}
		for code := range codesOf(plan) {
			got[code] = true
		}
	}

	// dependent-must-be-stopped, plugin-not-declared, dependency-cycle,
	// dependency-unresolved, version-unsupported, env-not-selected,
	// irreversible-operation, contract-incompatible (multiple providers).
	abc := []plugin.Definition{pbuiltin(t, "a", preq(t, "b", 1)), pbuiltin(t, "b", preq(t, "c", 1)), pbuiltin(t, "c")}
	collect(t, PluginPlanInput{Plugins: abc, Environments: []environment.Environment{penv(t, "development", "a", "b", "c")}, Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: pcid(t, "b")})
	collect(t, PluginPlanInput{Plugins: abc, Environments: []environment.Environment{penv(t, "development", "a", "b", "c")}, Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: pcid(t, "absent")})
	// env-not-selected: a declared plugin the environment does not select.
	collect(t, PluginPlanInput{Plugins: []plugin.Definition{pbuiltin(t, "b"), pbuiltin(t, "unrelated")}, Environments: []environment.Environment{penv(t, "development", "unrelated")}, Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: pcid(t, "b")})
	collect(t, PluginPlanInput{Plugins: []plugin.Definition{pbuiltin(t, "b")}, Environments: []environment.Environment{penv(t, "development", "b")}, Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: pcid(t, "b")})
	cycle := []plugin.Definition{pbuiltin(t, "a", preq(t, "b", 1)), pbuiltin(t, "b", preq(t, "a", 1))}
	collect(t, PluginPlanInput{Plugins: cycle, Environments: []environment.Environment{penv(t, "development", "a", "b")}, Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: pcid(t, "a")})
	collect(t, PluginPlanInput{Plugins: []plugin.Definition{pbuiltin(t, "b", preq(t, "c", 1))}, Environments: []environment.Environment{penv(t, "development", "b")}, Environment: pcid(t, "development"), Action: PlanActionRemove, Plugin: pcid(t, "b")})
	collect(t, PluginPlanInput{Plugins: []plugin.Definition{pbuiltin(t, "a", preq(t, "b", 2)), pbuiltin(t, "b")}, Environments: []environment.Environment{penv(t, "development", "a", "b")}, Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: pcid(t, "a")})
	collect(t, PluginPlanInput{Plugins: []plugin.Definition{pbuiltin(t, "b")}, Environments: []environment.Environment{penv(t, "development", "b")}, Environment: pcid(t, "development"), Action: PlanActionDeleteData, Plugin: pcid(t, "b")})
	mp := []plugin.Definition{
		{ID: pcid(t, "one"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, Provides: []plugin.Capability{pdbProvider(t, "database.x", environment.ProviderPostgres)}},
		{ID: pcid(t, "two"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, Provides: []plugin.Capability{pdbProvider(t, "database.x", environment.ProviderPostgres)}},
	}
	collect(t, PluginPlanInput{Plugins: mp, Environments: []environment.Environment{penv(t, "development", "one", "two")}, Environment: pcid(t, "development"), Action: PlanActionDisable, Plugin: pcid(t, "one")})

	// contract-mismatch, lock-not-provided, source-fingerprint-mismatch.
	p1 := pbuiltin(t, "p")
	stale := updateLock(t, "development", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: "diverged"})
	staleTarget := updateLock(t, "development", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: "diverged2"})
	collect(t, PluginPlanInput{Plugins: []plugin.Definition{p1}, Environments: []environment.Environment{penv(t, "development", "p")}, Environment: pcid(t, "development"), Action: PlanActionUpdate, Plugin: pcid(t, "p"), Lock: &stale, TargetLock: &staleTarget})
	collect(t, PluginPlanInput{Plugins: []plugin.Definition{p1}, Environments: []environment.Environment{penv(t, "development", "p")}, Environment: pcid(t, "development"), Action: PlanActionUpdate, Plugin: pcid(t, "p")})
	other := updateLock(t, "production", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: plugin.DefinitionFingerprint(p1)})
	tgt := updateLock(t, "development", plugin.LockedPlugin{ID: pcid(t, "p"), Version: "1.0.0", Fingerprint: plugin.DefinitionFingerprint(p1)})
	collect(t, PluginPlanInput{Plugins: []plugin.Definition{p1}, Environments: []environment.Environment{penv(t, "development", "p")}, Environment: pcid(t, "development"), Action: PlanActionUpdate, Plugin: pcid(t, "p"), Lock: &other, TargetLock: &tgt})

	for _, code := range []string{
		PlanReasonPluginNotDeclared, PlanReasonEnvNotSelected, PlanReasonVersionUnsupported,
		PlanReasonDependencyCycle, PlanReasonDependencyUnresolved, PlanReasonContractIncompatible,
		PlanReasonContractMismatch, PlanReasonLockNotProvided, PlanReasonSourceFingerprintMismatch,
		PlanReasonDependentMustBeStopped, PlanReasonIrreversibleOperation,
	} {
		if !got[code] {
			t.Errorf("reason code %q is not produced by any input above", code)
		}
	}
}

func hasPlanReason(plan Plan, code string) bool {
	_, ok := findPlanReason(plan, code)
	return ok
}

func findPlanReason(plan Plan, code string) (PlanReason, bool) {
	for _, r := range plan.Reasons {
		if r.Code == code {
			return r, true
		}
	}
	return PlanReason{}, false
}

func repeat(s string, n int) string {
	var b bytes.Buffer
	for i := 0; i < n; i++ {
		b.WriteString(s)
	}
	return b.String()
}

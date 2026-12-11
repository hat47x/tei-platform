package operations

import (
	"testing"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// installFixture builds a catalog where the environment selects a root plugin,
// and materializes one verified package that is NOT in the catalog. The
// package provides an observation capability, so the install gains something
// measurable.
func installFixture(t *testing.T) (PluginPlanInput, plugin.PackageVerification, []byte) {
	t.Helper()
	root := pbuiltin(t, "tei.plan.root")
	env := penv(t, "development", "tei.plan.root")
	plugins := []plugin.Definition{root}

	source := plugin.Definition{
		ID:      core.MustCanonicalID("tei.plan.incoming"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityObservationProvider,
			ID:      core.MustCanonicalID("observation.plan.gain"),
			Actions: []deployment.ActionKind{deployment.ActionApplicationStart},
		}},
	}
	plan := plugin.BuildPlan{
		FormatVersion:               plugin.BuildPlanFormatVersion,
		Plugin:                      plugin.Identity{ID: source.ID, Version: source.Version},
		PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(source),
		Sources: []plugin.BuildSource{{
			Kind:    "plugin-definition",
			ID:      "source",
			Locator: "plugins/tei-plan-incoming/1.0.0/plugin.tei",
			Digest:  "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		}},
		Builder: plugin.BuilderIdentity{
			ID:              core.MustCanonicalID("tei.builder.package.seed"),
			Version:         "1.0.0",
			ContractVersion: "tei.plugin-build/v1",
			ArtifactDigest:  "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		},
		Recipe: plugin.BuildRecipe{
			Kind:       "tei-plugin-package",
			Entrypoint: "plugins/tei-plan-incoming/1.0.0/plugin.tei",
		},
		OutputKind: plugin.BuildOutputPluginPackage,
		Target:     "plugin-package",
		Profile:    "reference",
	}
	raw, err := plugin.MaterializePluginPackage(source, plan)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified {
		t.Fatalf("fixture package refused: %+v", verification.Findings)
	}
	input := PluginPlanInput{
		Plugins:      plugins,
		Environments: []environment.Environment{env},
		Environment:  env.ID,
	}
	return input, verification, raw
}

// An install plan for a verified package reports what joins the resolution
// (the package plus what it brings), what capabilities the environment gains,
// and that a separate qualified operation must apply it.
func TestInstallPlanReportsTheJoinAndTheGain(t *testing.T) {
	input, verification, _ := installFixture(t)
	input.Action = PlanActionInstall
	input.Incoming = &verification
	input.Plugin = verification.Plugin.ID

	plan, err := PluginPlan(input)
	if err != nil {
		t.Fatalf("install plan: %v", err)
	}
	if plan.Action != PlanActionInstall {
		t.Fatalf("the action must be install: %s", plan.Action)
	}
	foundIncoming := false
	for _, id := range plan.Additional {
		if id == string(verification.Plugin.ID) {
			foundIncoming = true
		}
	}
	if !foundIncoming {
		t.Fatalf("the incoming plugin must join the resolution: %+v", plan.Additional)
	}
	if len(plan.OptionalFeaturesGained) == 0 {
		t.Fatalf("the gain must be named: %+v", plan.OptionalFeaturesGained)
	}
	if !plan.ConfirmationRequired {
		t.Fatal("an install plan must require confirmation: a plan does not apply itself")
	}
}

// An install plan is never built from bytes the verifier refused.
func TestInstallPlanRefusesAnUnverifiedPackage(t *testing.T) {
	input, _, _ := installFixture(t)
	input.Action = PlanActionInstall
	input.Incoming = &plugin.PackageVerification{Verified: false}
	input.Plugin = pcid(t, "tei.plan.incoming")

	if _, err := PluginPlan(input); err == nil {
		t.Fatal("an unverified package must not produce an install plan")
	}
	if _, err := PluginPlan(input); err == nil {
		t.Fatal("a nil incoming must not produce an install plan either")
	}
}

// An install whose identity the Workspace already declares is refused: the
// plan does not pick between two declarations of the same plugin.
func TestInstallPlanRefusesAnAlreadyDeclaredIdentity(t *testing.T) {
	input, verification, _ := installFixture(t)
	// Add the incoming plugin to the catalog under the same id.
	declared := *verification.Definition
	input.Plugins = append(input.Plugins, declared)
	input.Action = PlanActionInstall
	input.Incoming = &verification
	input.Plugin = verification.Plugin.ID

	plan, err := PluginPlan(input)
	if err != nil {
		t.Fatalf("install plan: %v", err)
	}
	found := false
	for _, reason := range plan.Reasons {
		if reason.Code == PlanReasonPlanTampered {
			found = true
		}
	}
	if !found {
		t.Fatalf("a repeated declaration must be refused: %+v", plan.Reasons)
	}
}

// An enable plan returns a declared-but-unselected plugin to the selection,
// naming what the selection gains. Its inverse (disable) names what is lost in
// a separate field; enable names the gain in its own.
func TestEnablePlanReportsTheGainAndStaysConfirmed(t *testing.T) {
	root := pbuiltin(t, "tei.plan.root")
	disabled := plugin.Definition{
		ID:      pcid(t, "tei.plan.disabled"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   pcid(t, "observation.plan.enable"),
		}},
	}
	env := penv(t, "development", "tei.plan.root")
	input := PluginPlanInput{
		Plugins:      []plugin.Definition{root, disabled},
		Environments: []environment.Environment{env},
		Environment:  env.ID,
		Action:       PlanActionEnable,
		Plugin:       disabled.ID,
	}
	plan, err := PluginPlan(input)
	if err != nil {
		t.Fatalf("enable plan: %v", err)
	}
	found := false
	for _, id := range plan.Additional {
		if id == "tei.plan.disabled" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the enabled plugin must join the selection: %+v", plan.Additional)
	}
	if len(plan.OptionalFeaturesGained) == 0 {
		t.Fatalf("the gain must be named: %+v", plan.OptionalFeaturesGained)
	}
	if !plan.ConfirmationRequired {
		t.Fatal("an enable plan must require confirmation: a plan does not apply itself")
	}
}

// An enable plan for a plugin that is already active is refused: enable is the
// inverse of disable, not a no-op report.
func TestEnablePlanRefusesAnAlreadyActivePlugin(t *testing.T) {
	root := pbuiltin(t, "tei.plan.root")
	env := penv(t, "development", "tei.plan.root")
	input := PluginPlanInput{
		Plugins:      []plugin.Definition{root},
		Environments: []environment.Environment{env},
		Environment:  env.ID,
		Action:       PlanActionEnable,
		Plugin:       root.ID,
	}
	plan, err := PluginPlan(input)
	if err != nil {
		t.Fatalf("enable plan: %v", err)
	}
	found := false
	for _, reason := range plan.Reasons {
		if reason.Code == PlanReasonEnvNotSelected {
			found = true
		}
	}
	if !found {
		t.Fatalf("an already-active plugin must be refused: %+v", plan.Reasons)
	}
}

// The closed action set now includes enable and install, and every action the
// set advertises is accepted by the planner's guard.
func TestEnableAndInstallJoinTheClosedActionSet(t *testing.T) {
	actions := PlanActions()
	foundEnable, foundInstall := false, false
	for _, action := range actions {
		if action == PlanActionEnable {
			foundEnable = true
		}
		if action == PlanActionInstall {
			foundInstall = true
		}
	}
	if !foundEnable || !foundInstall {
		t.Fatalf("enable and install must join the closed set: %+v", actions)
	}
	for _, action := range actions {
		if !IsPlanAction(action) {
			t.Fatalf("the advertised action %q is not accepted", action)
		}
	}
}

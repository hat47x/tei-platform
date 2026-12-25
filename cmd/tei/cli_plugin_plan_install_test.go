package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/plugin"
)

// packageCLIFixture builds one external SB-1 package for the adoption path.
func packageCLIFixture(t *testing.T, root string) string {
	t.Helper()
	write := func(relative, content string) {
		path := filepath.Join(root, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tei.workspace.yaml", "workspace: package_adoption_probe\nformatVersion: 1\nsources:\n  - plugins\n  - environments\n")
	write("plugins/root/plugin.tei", "plugin tei.plan.cli.root v1.0.0 {\n    runtime builtin\n}\n")
	write("environments/development/environment.tei", "environment development {\n    plugin tei.plan.cli.root ^1\n    plugin tei.plan.cli.incoming ^1\n}\n")
	source := plugin.Definition{ID: core.MustCanonicalID("tei.plan.cli.incoming"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, Provides: []plugin.Capability{{Kind: plugin.CapabilityObservationProvider, ID: core.MustCanonicalID("observation.plan.cli"), Actions: []deployment.ActionKind{deployment.ActionApplicationStart}}}}
	plan := plugin.BuildPlan{FormatVersion: plugin.BuildPlanFormatVersion, Plugin: plugin.Identity{ID: source.ID, Version: source.Version}, PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(source), Sources: []plugin.BuildSource{{Kind: "plugin-definition", ID: "source", Locator: "plugins/tei-plan-cli-incoming/1.0.0/plugin.tei", Digest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}, Builder: plugin.BuilderIdentity{ID: core.MustCanonicalID("tei.builder.package.seed"), Version: "1.0.0", ContractVersion: "tei.plugin-build/v1", ArtifactDigest: "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}, Recipe: plugin.BuildRecipe{Kind: "tei-plugin-package", Entrypoint: "plugins/tei-plan-cli-incoming/1.0.0/plugin.tei"}, OutputKind: plugin.BuildOutputPluginPackage, Target: "plugin-package", Profile: "reference"}
	raw, err := plugin.MaterializePluginPackage(source, plan)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	path := filepath.Join(root, "incoming.sb1")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Package eligibility is distinct from the Plan vocabulary. The removed install
// action is rejected and the separate adoption entry accepts the external bytes.
func TestPlanCLIRejectsInstallAndAdoptionOwnsPackageEligibility(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := packageCLIFixture(t, root)
	raw, code := runPluginCLI(t, binary, repo, "plugin-plan", "-workspace", root, "-environment", "development", "-action", "install", "-plugin", "tei.plan.cli.incoming")
	if code != 2 {
		t.Fatalf("removed install action must be INVALID_ARGUMENT: code=%d %s", code, raw)
	}
	var failure cliResultEnvelope
	if err := json.Unmarshal([]byte(raw), &failure); err != nil {
		t.Fatalf("invalid-action envelope: %v: %s", err, raw)
	}
	if failure.Error == nil || failure.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("removed action failure=%+v", failure)
	}
	adoption, code := runPluginCLI(t, binary, repo, "plugin-package-adoption", "-workspace", root, "-environment", "development", "-package", packagePath)
	if code != 0 {
		t.Fatalf("adoption must own the package eligibility question: code=%d %s", code, adoption)
	}
	var report pluginPackageAdoptionReport
	var envelope cliResultEnvelope
	if err := json.Unmarshal([]byte(adoption), &envelope); err != nil {
		t.Fatalf("adoption envelope: %v", err)
	}
	if err := reMarshal(envelope.Result, &report); err != nil {
		t.Fatalf("adoption report: %v", err)
	}
	if !report.Verification.Verified || !report.Adoption.Adoptable || !report.Adoption.Selection.Selected || !report.Adoption.Selection.MajorCompatible {
		t.Fatalf("the package's eligibility and resolution belong to adoption: %+v", report)
	}
	if len(report.Adoption.ResolvedPlugins) == 0 {
		t.Fatalf("adoption must report the resolver result without a plan wrapper: %+v", report.Adoption)
	}
	found := false
	for _, identity := range report.Adoption.ResolvedPlugins {
		if identity.ID == report.Verification.Plugin.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("adoptable selected target absent from adoption's resolvedPlugins: %+v", report.Adoption.ResolvedPlugins)
	}
}

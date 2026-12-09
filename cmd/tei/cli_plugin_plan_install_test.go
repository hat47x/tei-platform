package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/plugin"
)

// installCLIFixture builds a workspace whose environment selects one root
// plugin, and materializes one verified package that is NOT in the workspace.
func installCLIFixture(t *testing.T, root string) (packagePath string) {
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
	write("tei.workspace.yaml", "workspace: plan_install_probe\nformatVersion: 1\nsources:\n  - semantic\n  - plugins\n  - environments\n")
	write("semantic/sales/order.tei", "namespace sales\n\ntype OrderId from std.identifier\ndata Order {\n    attribute orderId type sales.order_id\n}\n")
	write("plugins/root/plugin.tei", "plugin tei.plan.cli.root v1.0.0 {\n    runtime builtin\n    provides deployment-executor runtime.plan.cli.root {\n        action application-start\n    }\n}\n")
	write("environments/development/environment.tei", "environment development {\n    plugin tei.plan.cli.root ^1\n}\n")

	source := plugin.Definition{
		ID:      core.MustCanonicalID("tei.plan.cli.incoming"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityObservationProvider,
			ID:      core.MustCanonicalID("observation.plan.cli"),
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
			Locator: "plugins/tei-plan-cli-incoming/1.0.0/plugin.tei",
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
			Entrypoint: "plugins/tei-plan-cli-incoming/1.0.0/plugin.tei",
		},
		OutputKind: plugin.BuildOutputPluginPackage,
		Target:     "plugin-package",
		Profile:    "reference",
	}
	raw, err := plugin.MaterializePluginPackage(source, plan)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	packagePath = filepath.Join(root, "incoming.sb1")
	if err := os.WriteFile(packagePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return packagePath
}

// The CLI plan for install reads and verifies the incoming package and returns
// the plan: what joins the resolution, what the environment gains, and that a
// separate qualified operation must apply it.
func TestPlanCLIReportsAnInstallPlan(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := installCLIFixture(t, root)
	run := exec.Command(binary, "plugin-plan", "-workspace", root, "-environment", "development",
		"-action", "install", "-package", packagePath)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("plan: %v: %s", err, raw)
	}
	result := decodeVerifyEnvelope(t, string(raw))
	if result["action"] != "install" {
		t.Fatalf("the action must be install: %s", raw)
	}
	additional := toStrings(t, result["additional"])
	found := false
	for _, id := range additional {
		if id == "tei.plan.cli.incoming" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the incoming plugin must join the resolution: %s", raw)
	}
	gained := toStrings(t, result["optionalFeaturesGained"])
	if len(gained) == 0 {
		t.Fatalf("the gain must be named: %s", raw)
	}
	if result["confirmationRequired"] != true {
		t.Fatalf("an install plan must require confirmation: %s", raw)
	}
}

// Without -package an install plan is an input failure: the plan is never
// built from bytes the command has not read.
func TestPlanCLIRefusesInstallWithoutAPackage(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	installCLIFixture(t, root)
	run := exec.Command(binary, "plugin-plan", "-workspace", root, "-environment", "development", "-action", "install")
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err == nil {
		t.Fatalf("install without -package must fail: %s", raw)
	}
	if !contains(raw, "requires -package") {
		t.Fatalf("the refusal must name -package: %s", raw)
	}
}

// A -package with a non-install action is refused: the flag belongs to install.
func TestPlanCLIRefusesAPackageOutsideInstall(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := installCLIFixture(t, root)
	run := exec.Command(binary, "plugin-plan", "-workspace", root, "-environment", "development",
		"-action", "disable", "-plugin", "tei.plan.cli.root", "-package", packagePath)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	if err == nil {
		t.Fatalf("-package outside install must fail: %s", raw)
	}
	if !contains(raw, "belongs to -action install") {
		t.Fatalf("the refusal must name the ownership: %s", raw)
	}
}

func contains(raw []byte, needle string) bool {
	return len(raw) > 0 && len(needle) > 0 && indexOf(string(raw), needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

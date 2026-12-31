package validation_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/plugin"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// TestCapabilityRequirementInARealWorkspace exercises the capability requirement
// through the real Workspace loader and the real validator, not through a
// hand-built World. It is the round trip the product path takes: the author
// writes `requires capability`, the loader parses it, the validator checks it,
// and the resolver resolves it.
func TestCapabilityRequirementInARealWorkspace(t *testing.T) {
	// Build a minimal Workspace on disk with one provider plugin, one needy
	// plugin, and one environment selecting both. The needy plugin requires a
	// capability by name, not by vendor id.
	root := t.TempDir()
	mkdir := func(relative string) string {
		path := filepath.Join(root, relative)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write := func(relative, content string) {
		path := filepath.Join(root, relative)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tei.workspace.yaml", "workspace: capability_round_trip\nformatVersion: 1\nsources:\n  - plugins\n  - environments\n")
	mkdir("plugins/provider-one/1.0.0")
	write("plugins/provider-one/1.0.0/plugin.tei", `plugin tei.runtime.capability.provider v1.0.0 {
    runtime builtin

    provides observation-provider runtime.capability.observed {
    }
}
`)
	mkdir("plugins/needy/1.0.0")
	write("plugins/needy/1.0.0/plugin.tei", `plugin tei.runtime.capability.needy v1.0.0 {
    runtime builtin

    requires capability observation-provider runtime.capability.observed
}
`)
	mkdir("environments/development")
	write("environments/development/environment.tei", `environment development {
    plugin tei.runtime.capability.provider ^1
    plugin tei.runtime.capability.needy ^1
}
`)

	result, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the real Workspace loader refused the Workspace: %v", err)
	}
	// The loader must have read the capability requirement into the model.
	var needy *plugin.Definition
	for i := range result.World.Plugins {
		if result.World.Plugins[i].ID == "tei.runtime.capability.needy" {
			needy = &result.World.Plugins[i]
		}
	}
	if needy == nil {
		t.Fatalf("the needy plugin is missing: %+v", result.World.Plugins)
	}
	if len(needy.RequiresCapabilities) != 1 {
		t.Fatalf("requiresCapabilities = %+v", needy.RequiresCapabilities)
	}
	requirement := needy.RequiresCapabilities[0]
	if requirement.Kind != plugin.CapabilityObservationProvider {
		t.Fatalf("kind = %q", requirement.Kind)
	}
	if string(requirement.ID) != "runtime.capability.observed" {
		t.Fatalf("id = %q", requirement.ID)
	}

	// The validator must accept the well-formed requirement.
	for _, d := range validation.Validate(result.World) {
		if strings.HasPrefix(d.Code, "INVALID_PLUGIN_CAPABILITY_REQUIREMENT") {
			t.Fatalf("the validator refused the well-formed requirement: %s %s", d.Code, d.Message)
		}
	}

	// The resolver must fill the need with the provider that declares it.
	catalog := plugin.Catalog{Plugins: result.World.Plugins, Bundles: result.World.Bundles}
	for _, env := range result.World.Environments {
		if env.ID != "development" {
			continue
		}
		resolved, err := catalog.ResolveEnvironment(env)
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		found := false
		for _, identity := range resolved.Plugins {
			if identity.ID == "tei.runtime.capability.provider" {
				found = true
			}
		}
		if !found {
			t.Fatalf("the provider that fills the capability is missing: %+v", resolved.Plugins)
		}
	}
}

// validate must not accept an environment that plugin-lock refuses: here the
// plugin the environment names depends on one whose required capability nobody
// provides.
func TestValidateRefusesADependencysMissingCapability(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		"tei.workspace.yaml":                       "workspace: missing_capability\nformatVersion: 1\nsources:\n  - plugins\n  - environments\n",
		"plugins/app/1.0.0/plugin.tei":             "plugin tei.runtime.app v1.0.0 {\n    runtime builtin\n\n    requires plugin tei.runtime.lib ^1\n}\n",
		"plugins/lib/1.0.0/plugin.tei":             "plugin tei.runtime.lib v1.0.0 {\n    runtime builtin\n\n    requires capability observation-provider runtime.capability.absent\n}\n",
		"environments/development/environment.tei": "environment development {\n    plugin tei.runtime.app ^1\n}\n",
	} {
		file := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range validation.Validate(result.World) {
		if d.Code == "PLUGIN_RESOLUTION_FAILED" && strings.Contains(d.Message, "runtime.capability.absent") {
			return
		}
	}
	t.Fatal("validate accepted an environment whose required capability nobody provides")
}

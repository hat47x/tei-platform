package workspace_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/workspace"
)

func TestLoadStandardComponentsAndBindings(t *testing.T) {
	root := filepath.Join("testdata", "standard-binding-workspace")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.SourceRootFindings) != 0 {
		t.Fatalf("recognized standard roots reported as unread: %+v", loaded.SourceRootFindings)
	}
	components, bindings, err := workspace.ReadStandardDeclarations(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(components) != 1 {
		t.Fatalf("components=%d, want 1", len(components))
	}
	component := components[0]
	if component.ID != "tei.std.login" || component.Kind != "login" || len(component.ItemGroups) != 2 || len(component.Functions) != 2 {
		t.Fatalf("component=%+v", component)
	}
	if component.ItemGroups[0].Items[0].Multiplicity != "one" || !component.ItemGroups[0].Items[0].Required {
		t.Fatalf("principal item=%+v", component.ItemGroups[0].Items[0])
	}
	if len(bindings) != 1 {
		t.Fatalf("bindings=%d, want 1", len(bindings))
	}
	binding := bindings[0]
	if binding.Application != "case_workbench" || binding.Component != "tei.std.login" || binding.Version != "1.0.0" {
		t.Fatalf("binding=%+v", binding)
	}
	if len(binding.Items) != 5 || len(binding.Context) != 1 {
		t.Fatalf("binding items=%d context=%d", len(binding.Items), len(binding.Context))
	}
	if _, ok := loaded.Sources["standard-component:tei.std.login@1.0.0"]; !ok {
		t.Fatalf("standard component source was not registered: %+v", loaded.Sources)
	}
	if _, ok := loaded.Sources["standard-binding:case_workbench@tei.std.login@1.0.0"]; !ok {
		t.Fatalf("standard binding source was not registered: %+v", loaded.Sources)
	}
}

func TestLoadStandardComponentSyntaxErrorIsACollectedSourceError(t *testing.T) {
	root := t.TempDir()
	writePackageWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: standard_component_bad\nformatVersion: 1\nsources:\n  - standard-components\n")
	writePackageWorkspaceFile(t, root, "standard-components/broken.tei", "component tei.std.login 1.0.0 { kind login }")
	_, err := workspace.Load(root)
	if err == nil {
		t.Fatal("a component with a version missing v must be refused")
	}
}

func TestLoadRejectsDuplicateStandardSourceIdentity(t *testing.T) {
	for _, tc := range []struct {
		root, declaration, key string
	}{
		{"standard-components", "component tei.std.login v1.0.0 { kind login }", "standard-component:tei.std.login@1.0.0"},
		{"standard-bindings", "bind standard-component tei.std.login v1.0.0 { application case_workbench }", "standard-binding:case_workbench@tei.std.login@1.0.0"},
	} {
		t.Run(tc.root, func(t *testing.T) {
			root := t.TempDir()
			writePackageWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: standard_duplicate\nformatVersion: 1\nsources:\n  - "+tc.root+"\n")
			writePackageWorkspaceFile(t, root, tc.root+"/first.tei", tc.declaration)
			writePackageWorkspaceFile(t, root, tc.root+"/second.tei", tc.declaration)
			_, err := workspace.Load(root)
			if err == nil || !strings.Contains(err.Error(), "duplicate standard declaration "+tc.key) ||
				!strings.Contains(err.Error(), "first.tei") || !strings.Contains(err.Error(), "second.tei") {
				t.Fatalf("duplicate declaration must identify both sources: %v", err)
			}
		})
	}
}

func TestLoadPreservesDistinctStandardComponentVersions(t *testing.T) {
	root := t.TempDir()
	writePackageWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: standard_versions\nformatVersion: 1\nsources:\n  - standard-components\n")
	writePackageWorkspaceFile(t, root, "standard-components/first.tei", "component tei.std.login v1.0.0 { kind login }")
	writePackageWorkspaceFile(t, root, "standard-components/second.tei", "component tei.std.login v2.0.0 { kind login }")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	components, bindings, err := workspace.ReadStandardDeclarations(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(components) != 2 || len(bindings) != 0 ||
		!strings.HasSuffix(loaded.Sources["standard-component:tei.std.login@1.0.0"].File, "first.tei") ||
		!strings.HasSuffix(loaded.Sources["standard-component:tei.std.login@2.0.0"].File, "second.tei") {
		t.Fatalf("distinct component versions or source locations lost: %+v", loaded.Sources)
	}
}

func TestKnownStandardRootsStillReportUnreadFilesAndMissingRoots(t *testing.T) {
	for _, tc := range []struct {
		root        string
		declaration string
	}{
		{"standard-components", "component tei.std.login v1.0.0 { kind login }"},
		{"standard-bindings", "bind standard-component tei.std.login v1.0.0 { application case_workbench }"},
	} {
		t.Run(tc.root, func(t *testing.T) {
			manifest := "workspace: standard_root_check\nformatVersion: 1\nsources:\n  - " + tc.root + "\n"
			root := t.TempDir()
			writeRootFixture(t, root, manifest, map[string]string{
				tc.root + "/read.tei":     tc.declaration,
				tc.root + "/skip.tei.bak": tc.declaration,
			})
			loaded, err := workspace.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			findings := loaded.SourceRootFindings
			if len(findings) != 1 || findings[0].Root != tc.root ||
				findings[0].File != tc.root+"/skip.tei.bak" || findings[0].Severity != "warning" {
				t.Fatalf("expected only the unread-file warning: %+v", findings)
			}
			seen := map[string]bool{}
			for _, file := range loaded.ManagedFiles {
				seen[file.Path] = file.ReadByLoader
			}
			unread, exists := seen[tc.root+"/skip.tei.bak"]
			if !seen[tc.root+"/read.tei"] || !exists || unread {
				t.Fatalf("read and managed-only files were not distinguished: %+v", seen)
			}

			missingRoot := t.TempDir()
			writeRootFixture(t, missingRoot, manifest, nil)
			missing, err := workspace.Load(missingRoot)
			if err != nil {
				t.Fatal(err)
			}
			findings = missing.SourceRootFindings
			if len(findings) != 1 || findings[0].Root != tc.root || findings[0].File != "" ||
				findings[0].Severity != "error" || !strings.Contains(findings[0].Message, "does not exist") {
				t.Fatalf("a known root must still exist: %+v", findings)
			}
		})
	}
}

// An application can be rebuilt after a new version of a component is
// published. A projection requested from the older Load must never use either
// the newer text or a reconstructed path from the public Sources map.
func TestStandardDeclarationsUseOnlyTheLoadedSources(t *testing.T) {
	root := t.TempDir()
	writePackageWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: review\nformatVersion: 1\nsources:\n  - standard-components\n  - standard-bindings\n")
	const componentPath = "standard-components/login.tei"
	const bindingPath = "standard-bindings/login.tei"
	writePackageWorkspaceFile(t, root, componentPath, "component tei.std.login v1.0.0 { plugin tei.auth v3.2.1 item-group principal { item id type std.identifier required } }")
	writePackageWorkspaceFile(t, root, bindingPath, "bind standard-component tei.std.login v1.0.0 { application sales item principal.id -> auth.person.id }")
	before, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	writePackageWorkspaceFile(t, root, componentPath, "component tei.std.login v2.0.0 { plugin tei.auth v4.0.0 item-group principal { item id type std.text optional } }")
	writePackageWorkspaceFile(t, root, bindingPath, "bind standard-component tei.std.login v2.0.0 { application sales item principal.id -> auth.person.name }")
	after, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	before.Sources = nil
	for _, tc := range []struct {
		result                     workspace.Result
		version, plugin, attribute string
		required                   bool
	}{
		{before, "1.0.0", "3.2.1", "auth.person.id", true},
		{after, "2.0.0", "4.0.0", "auth.person.name", false},
	} {
		components, bindings, err := workspace.ReadStandardDeclarations(tc.result)
		if err != nil {
			t.Fatal(err)
		}
		if len(components) != 1 || len(bindings) != 1 || components[0].Version != tc.version || components[0].PluginVersion != tc.plugin ||
			len(components[0].ItemGroups) != 1 || len(components[0].ItemGroups[0].Items) != 1 || components[0].ItemGroups[0].Items[0].Required != tc.required ||
			bindings[0].Version != tc.version || len(bindings[0].Items) != 1 || string(bindings[0].Items[0].Attribute) != tc.attribute {
			t.Fatalf("want declaration and binding from %s, got %+v, %+v", tc.version, components, bindings)
		}
	}
}

// A consumer that never asks for a design projection still gets syntax
// diagnostics below the declaration header, including both failures on validate.
func TestLoadChecksNestedStandardDetailsBeforeProjection(t *testing.T) {
	root := t.TempDir()
	writePackageWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: review\nformatVersion: 1\nsources:\n  - standard-components\n  - standard-bindings\n")
	component := "component tei.std.login v1.0.0 { item-group principal { item id required optional } }"
	binding := "bind standard-component tei.std.login v1.0.0 { application sales item invalid -> auth.person.name }"
	writePackageWorkspaceFile(t, root, "standard-components/login.tei", component)
	writePackageWorkspaceFile(t, root, "standard-bindings/access.tei", binding)
	if _, err := workspace.Load(root); err == nil || !strings.Contains(err.Error(), "duplicate presence clause") {
		t.Fatalf("ordinary Load accepted invalid item: %v", err)
	}
	_, err := workspace.LoadForValidation(root)
	var findings *workspace.SourceErrors
	if !errors.As(err, &findings) || len(findings.Errors) != 2 {
		t.Fatalf("expected two source diagnostics, got %v", err)
	}
	for i, want := range []struct {
		file, message string
		column        int
	}{
		{"login.tei", "duplicate presence clause", strings.Index(component, "optional") + 1},
		{"access.tei", "item must be <group>.<item>", strings.Index(binding, "invalid") + 1},
	} {
		got := findings.Errors[i]
		if filepath.Base(got.Path) != want.file || got.Message != want.message || got.Range.Start.Line != 1 || got.Range.Start.Column != want.column {
			t.Fatalf("source diagnostic %d: got %v, want %+v", i, got, want)
		}
	}
}

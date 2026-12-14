package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/plugin"
)

// TestDependencyClosureWalksADeclaredPlugin covers the -plugin mode added to
// plugin-dependency-closure.
//
// Before this mode existed, the closure walker (plugin.ResolveDependencyClosure)
// already accepted any declared Definition plus a Catalog, but the CLI entry
// demanded SB-1 package bytes. A reader who had only DECLARED a plugin in the
// Workspace therefore could not read its closure without first possessing the
// package. -plugin feeds the same walker from the same workspace catalog: it adds
// a lookup, not a second resolver, and not a second version-choice rule.
//
// The Expected here is independent of the implementation: the fixture declares
// one requirement and the test asserts the walker actually reached it (direct:1
// and a satisfied node), rather than only checking that the command exits 0.
func TestDependencyClosureWalksADeclaredPlugin(t *testing.T) {
	binary := sharedCLIBinary(t)
	workspaceDir := filepath.Join(t.TempDir(), "workspace")
	write := func(relative, content string) {
		t.Helper()
		path := filepath.Join(workspaceDir, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tei.workspace.yaml", "workspace: closure_declared\nformatVersion: 1\nsources:\n  - plugins\n")
	write("plugins/provider/1.4.0/plugin.tei", `plugin tei.clock.provider v1.4.0 {
    runtime builtin

    provides database-provider database.clock {
        provider clock
    }
}
`)
	// The consumer declares a dependency on the provider above. The closure must
	// reach it through the workspace catalog, not through a package.
	write("plugins/consumer/1.0.0/plugin.tei", `plugin tei.clock.consumer v1.0.0 {
    runtime builtin
    requires plugin tei.clock.provider ^1

    provides evidence-provider clock.consumer {
        evidence clock-health
    }
}
`)

	run := func(wantExit int, args ...string) cliResultEnvelope {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		got := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("CLI execution: %v", err)
			}
			got = exit.ExitCode()
		}
		if got != wantExit {
			t.Fatalf("argv=%q exit=%d want=%d stdout=%q stderr=%q",
				args, got, wantExit, stdout.String(), stderr.String())
		}
		if stderr.Len() > 0 {
			t.Fatalf("argv=%q wrote stderr on the envelope path: %q", args, stderr.String())
		}
		var envelope cliResultEnvelope
		if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
			t.Fatalf("argv=%q is not envelope JSON: %v", args, err)
		}
		return envelope
	}

	// 1. Declared mode reaches the declared requirement.
	declared := run(0, "plugin-dependency-closure", "-workspace", workspaceDir, "-plugin", "tei.clock.consumer")
	if !declared.OK || declared.Result == nil {
		t.Fatalf("declared mode must answer: %+v", declared)
	}
	var shape struct {
		Source  string `json:"source"`
		Package *struct {
			Verified bool `json:"verified"`
		} `json:"package"`
		DeclaredPlugin *struct {
			ID          string `json:"id"`
			Version     string `json:"version"`
			Fingerprint string `json:"fingerprint"`
		} `json:"declaredPlugin"`
		Closure *struct {
			Complete   bool     `json:"complete"`
			Direct     int      `json:"direct"`
			Transitive int      `json:"transitive"`
			Missing    []string `json:"missing"`
			Nodes      []struct {
				Plugin  string `json:"plugin"`
				Major   int    `json:"major"`
				State   string `json:"state"`
				Version string `json:"version"`
			} `json:"nodes"`
		} `json:"closure"`
	}
	if err := reMarshal(declared.Result, &shape); err != nil {
		t.Fatal(err)
	}

	if shape.Source != "declared-plugin" {
		t.Fatalf("source=%q, want declared-plugin", shape.Source)
	}
	// Declared mode did not read package bytes: claiming otherwise would suggest
	// a verification that never happened.
	if shape.Package != nil {
		t.Errorf("declared mode must not carry a package verification: %+v", shape.Package)
	}
	if shape.DeclaredPlugin == nil || shape.DeclaredPlugin.ID != "tei.clock.consumer" ||
		shape.DeclaredPlugin.Version != "1.0.0" || shape.DeclaredPlugin.Fingerprint == "" {
		t.Fatalf("declared mode must identify the declaration it walked: %+v", shape.DeclaredPlugin)
	}
	if shape.Closure == nil {
		t.Fatal("declared mode must carry a closure")
	}
	if !shape.Closure.Complete || len(shape.Closure.Missing) != 0 {
		t.Errorf("the fixture's requirement is satisfiable, so the closure must be complete: %+v", shape.Closure)
	}
	// The walk really happened: one direct requirement, and the provider appears
	// as a node. A command that ignored the declaration would report direct:0.
	if shape.Closure.Direct < 1 {
		t.Errorf("direct=%d; the walker must report the declared requirement", shape.Closure.Direct)
	}
	if len(shape.Closure.Nodes) == 0 {
		t.Errorf("nodes is empty; the walker must name the plugin it reached")
	}
	found := false
	for _, node := range shape.Closure.Nodes {
		if node.Plugin == "tei.clock.provider" && node.Version == "1.4.0" {
			found = true
		}
	}
	if !found {
		t.Errorf("the closure must reach tei.clock.provider@1.4.0 through the workspace catalog: %+v", shape.Closure.Nodes)
	}

	// 2. A plugin the workspace does not declare is an input problem. Answering
	// with an empty closure would read as "it needs nothing".
	unknown := run(2, "plugin-dependency-closure", "-workspace", workspaceDir, "-plugin", "tei.clock.absent")
	if unknown.Error == nil || unknown.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("unknown plugin refusal: %+v", unknown.Error)
	}

	// 3. The two inputs are mutually exclusive, and one is required.
	for _, args := range [][]string{
		{"plugin-dependency-closure", "-workspace", workspaceDir},
		{"plugin-dependency-closure", "-workspace", workspaceDir, "-plugin", "tei.clock.consumer", "-package", "x"},
	} {
		refusal := run(2, args...)
		if refusal.Error == nil || refusal.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("argv=%q must be refused: %+v", args, refusal.Error)
		}
	}

	// 4. Package mode is unchanged: it still reads bytes and names the package.
	packagePath := filepath.Join(t.TempDir(), "package.json")
	example := filepath.Join("..", "..", "examples", "first-plugin")
	run(0, "plugin-package-materialize",
		"-build-intent", filepath.Join(example, "build-intent.json"),
		"-build-catalog", filepath.Join(example, "build-catalog.json"),
		"-out", packagePath)

	packageMode := run(0, "plugin-dependency-closure", "-workspace", workspaceDir, "-package", packagePath)
	if !packageMode.OK || packageMode.Result == nil {
		t.Fatalf("package mode must still answer: %+v", packageMode)
	}
	var packageShape struct {
		Source  string `json:"source"`
		Package *struct {
			Verified bool `json:"verified"`
		} `json:"package"`
		DeclaredPlugin json.RawMessage `json:"declaredPlugin"`
	}
	if err := reMarshal(packageMode.Result, &packageShape); err != nil {
		t.Fatal(err)
	}
	if packageShape.Source != "package-bytes" {
		t.Errorf("package mode source=%q want package-bytes", packageShape.Source)
	}
	if packageShape.Package == nil || !packageShape.Package.Verified {
		t.Errorf("package mode must carry the verification it performed: %+v", packageShape.Package)
	}
	if packageShape.DeclaredPlugin != nil {
		t.Errorf("package mode must not claim a declaration lookup: %s", string(packageShape.DeclaredPlugin))
	}

	// A second version makes the declared root ambiguous for both projections.
	// It is not a request to choose the first or the highest version.
	write("plugins/consumer/2.0.0/plugin.tei", `plugin tei.clock.consumer v2.0.0 {
    runtime builtin

    provides evidence-provider clock.consumer {
        evidence clock-health
    }
}
`)
	for _, command := range []string{"plugin-dependency-closure", "plugin-dependency-coupling"} {
		refusal := run(2, command, "-workspace", workspaceDir, "-plugin", "tei.clock.consumer")
		if refusal.OK || refusal.Error == nil || refusal.Error.Code != "INVALID_ARGUMENT" ||
			!strings.Contains(refusal.Error.Message, "multiple declarations") {
			t.Fatalf("%s must refuse an ambiguous root: %+v", command, refusal.Error)
		}
	}
}

func TestFindDeclaredPluginDoesNotChooseAVersionByOrder(t *testing.T) {
	first := plugin.Definition{ID: "tei.clock.consumer", Version: "1.0.0"}
	second := plugin.Definition{ID: "tei.clock.consumer", Version: "2.0.0"}
	// With no -version only a unique declaration is accepted; two versions are
	// refused whatever order the catalog holds them in, so position never picks
	// the root (this matters because -world keeps the decoded array order).
	for _, definitions := range [][]plugin.Definition{{first, second}, {second, first}, {first, first}} {
		if _, err := findDeclaredPlugin(definitions, "tei.clock.consumer", ""); err == nil ||
			!strings.Contains(err.Error(), "multiple declarations") {
			t.Fatalf("ambiguous declaration must be refused: %v", err)
		}
	}
	got, err := findDeclaredPlugin([]plugin.Definition{second}, "tei.clock.consumer", "")
	if err != nil || got.Version != "2.0.0" {
		t.Fatalf("unique declaration: got %v, err %v", got.Version, err)
	}

	// -version selects deterministically, in any order, and a version the catalog
	// does not declare is refused by name.
	for _, definitions := range [][]plugin.Definition{{first, second}, {second, first}} {
		if _, err := findDeclaredPlugin(definitions, "tei.clock.consumer", "1.0.0"); err != nil {
			t.Fatalf("explicit version must select it regardless of order: %v", err)
		}
		selected, err := findDeclaredPlugin(definitions, "tei.clock.consumer", "2.0.0")
		if err != nil || selected.Version != "2.0.0" {
			t.Fatalf("explicit version 2.0.0: got %v, err %v", selected.Version, err)
		}
	}
	if _, err := findDeclaredPlugin([]plugin.Definition{first, second}, "tei.clock.consumer", "3.0.0"); err == nil ||
		!strings.Contains(err.Error(), `is not declared at version "3.0.0"`) {
		t.Fatalf("unknown version must be refused by name: %v", err)
	}
	// A version is not a wildcard for another id.
	if _, err := findDeclaredPlugin([]plugin.Definition{first, second}, "tei.clock.absent", "1.0.0"); err == nil {
		t.Fatal("a different id at that version must not be selected")
	}
}

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestDependencyCouplingWalksADeclaredPlugin covers the -plugin mode added to
// plugin-dependency-coupling, mirroring the mode plugin-dependency-closure
// received.
//
// The projection is a function of the closure, and the closure walker already
// accepted any declared Definition plus a Catalog. Only the CLI entry demanded
// SB-1 package bytes, so a workspace that had merely DECLARED a plugin could not
// read what that id couples it to. -plugin adds a lookup, not a second resolver
// and not a second projection.
//
// The Expected is independent of the implementation: the fixture's dependency
// provides one capability, and the test asserts that capability reaches the
// coupling report. A command that ignored the declaration would report zero.
func TestDependencyCouplingWalksADeclaredPlugin(t *testing.T) {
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
	write("tei.workspace.yaml", "workspace: coupling_declared\nformatVersion: 1\nsources:\n  - plugins\n")
	write("plugins/provider/1.4.0/plugin.tei", `plugin tei.clock.provider v1.4.0 {
    runtime builtin

    provides database-provider database.clock {
        provider clock
    }
}
`)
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

	type couplingShape struct {
		Source  string `json:"source"`
		Package *struct {
			Verified bool `json:"verified"`
		} `json:"package"`
		DeclaredPlugin *struct {
			ID          string `json:"id"`
			Version     string `json:"version"`
			Fingerprint string `json:"fingerprint"`
		} `json:"declaredPlugin"`
		Closure  json.RawMessage `json:"closure"`
		Coupling *struct {
			Root            string `json:"root"`
			CapabilityCount int    `json:"capabilityCount"`
			DirectCount     int    `json:"directCount"`
			Rows            []struct {
				Plugin       string   `json:"plugin"`
				Capabilities []string `json:"capabilities"`
			} `json:"rows"`
		} `json:"coupling"`
	}

	// 1. Declared mode reaches the declared dependency and what it brings.
	declared := run(0, "plugin-dependency-coupling", "-workspace", workspaceDir, "-plugin", "tei.clock.consumer")
	if !declared.OK || declared.Result == nil {
		t.Fatalf("declared mode must answer: %+v", declared)
	}
	var shape couplingShape
	if err := reMarshal(declared.Result, &shape); err != nil {
		t.Fatal(err)
	}
	if shape.Source != "declared-plugin" {
		t.Fatalf("source=%q want declared-plugin", shape.Source)
	}
	// Declared mode read no package bytes, so it must not report a verification.
	if shape.Package != nil {
		t.Errorf("declared mode must not carry a package verification: %+v", shape.Package)
	}
	if shape.DeclaredPlugin == nil || shape.DeclaredPlugin.ID != "tei.clock.consumer" ||
		shape.DeclaredPlugin.Fingerprint == "" {
		t.Fatalf("declared mode must identify the declaration it walked: %+v", shape.DeclaredPlugin)
	}
	if len(shape.Closure) == 0 || string(shape.Closure) == "null" {
		t.Error("declared mode must carry the closure the coupling is projected from")
	}
	if shape.Coupling == nil {
		t.Fatal("declared mode must carry a coupling projection")
	}
	if shape.Coupling.Root != "tei.clock.consumer" {
		t.Errorf("coupling root=%q want tei.clock.consumer", shape.Coupling.Root)
	}
	// The walk really happened: the resolved provider contributes at least one
	// capability. Ignoring the declaration would leave these at zero.
	if shape.Coupling.CapabilityCount < 1 {
		t.Errorf("capabilityCount=%d; the dependency's declared capability must reach the projection: %+v",
			shape.Coupling.CapabilityCount, shape.Coupling)
	}
	if shape.Coupling.DirectCount < 1 {
		t.Errorf("directCount=%d; the fixture declares one direct requirement", shape.Coupling.DirectCount)
	}
	reached := false
	for _, row := range shape.Coupling.Rows {
		if row.Plugin == "tei.clock.provider" && len(row.Capabilities) > 0 {
			reached = true
		}
	}
	if !reached {
		t.Errorf("the projection must name tei.clock.provider with the capability it brings: %+v", shape.Coupling.Rows)
	}

	// 2. An id the workspace does not declare is an input problem.
	unknown := run(2, "plugin-dependency-coupling", "-workspace", workspaceDir, "-plugin", "tei.clock.absent")
	if unknown.Error == nil || unknown.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("unknown plugin refusal: %+v", unknown.Error)
	}
	// 3. The two inputs are mutually exclusive, and one is required.
	for _, args := range [][]string{
		{"plugin-dependency-coupling", "-workspace", workspaceDir},
		{"plugin-dependency-coupling", "-workspace", workspaceDir, "-plugin", "tei.clock.consumer", "-package", "x"},
	} {
		refusal := run(2, args...)
		if refusal.Error == nil || refusal.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("argv=%q must be refused: %+v", args, refusal.Error)
		}
	}

	// 4. Package mode is unchanged.
	packagePath := filepath.Join(t.TempDir(), "package.json")
	example := filepath.Join("..", "..", "examples", "first-plugin")
	run(0, "plugin-package-materialize",
		"-build-intent", filepath.Join(example, "build-intent.json"),
		"-build-catalog", filepath.Join(example, "build-catalog.json"),
		"-out", packagePath)
	packageMode := run(0, "plugin-dependency-coupling", "-workspace", workspaceDir, "-package", packagePath)
	if !packageMode.OK || packageMode.Result == nil {
		t.Fatalf("package mode must still answer: %+v", packageMode)
	}
	var packageShape couplingShape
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
		t.Errorf("package mode must not claim a declaration lookup: %+v", packageShape.DeclaredPlugin)
	}
}

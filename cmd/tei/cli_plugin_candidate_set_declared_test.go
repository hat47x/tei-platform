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

// TestCandidateSetWalksADeclaredPlugin covers the -plugin mode added to
// plugin-candidate-set.
//
// plugin.ResolveCandidates takes a Definition plus a Catalog. Only the CLI entry
// demanded SB-1 package bytes, so a workspace that had merely DECLARED a plugin
// could not ask what its declared capability requirements resolve to. -plugin
// feeds the same function from the same workspace catalog: a lookup, not a second
// resolver and not a second candidate rule.
//
// The Expected is independent of the implementation: the fixture DECLARES one
// plugin requirement, so a correct answer enumerates that requirement and finds
// its candidate. A command that ignored the declaration would report zero
// requirements.
//
// Note: plugin.ResolveCandidates walks definition.Requires, which holds
// `requires plugin <id> ^<major>` requirements. A `requires capability ...`
// declaration is not part of that list — it is only answered when the caller
// names the capability, which is why this fixture uses the plugin form.
func TestCandidateSetWalksADeclaredPlugin(t *testing.T) {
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
	write("tei.workspace.yaml", "workspace: candidate_declared\nformatVersion: 1\nsources:\n  - plugins\n")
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

	type candidateShape struct {
		Source string `json:"source"`
		// The CandidateSet fields stay top level: the CLI wraps it with an
		// embedded struct so older readers keep working.
		Environment  string `json:"environment"`
		Requirements []struct {
			Plugin     string `json:"plugin"`
			Capability string `json:"capability"`
			Missing    bool   `json:"missing"`
			Candidates []struct {
				Plugin string `json:"plugin"`
			} `json:"candidates"`
		} `json:"requirements"`
		MissingRequirements []string `json:"missingRequirements"`
		Package             *struct {
			Verified bool `json:"verified"`
		} `json:"package"`
		DeclaredPlugin *struct {
			ID          string `json:"id"`
			Fingerprint string `json:"fingerprint"`
		} `json:"declaredPlugin"`
	}

	// 1. Declared mode enumerates the declaration's own requirement and finds
	// the provider that satisfies it.
	declared := run(0, "plugin-candidate-set", "-workspace", workspaceDir, "-plugin", "tei.clock.consumer")
	if !declared.OK || declared.Result == nil {
		t.Fatalf("declared mode must answer: %+v", declared)
	}
	var shape candidateShape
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
	// The walk really happened: the declared requirement appears, and the
	// provider is a candidate. Ignoring the declaration would give zero.
	if len(shape.Requirements) == 0 {
		t.Fatalf("the fixture declares a capability requirement, so requirements must not be empty: %+v", shape.Requirements)
	}
	if len(shape.MissingRequirements) != 0 {
		t.Errorf("the provider is declared, so nothing is missing: %+v", shape.MissingRequirements)
	}
	reached := false
	for _, req := range shape.Requirements {
		if req.Plugin == "tei.clock.provider" && !req.Missing && len(req.Candidates) > 0 {
			reached = true
		}
	}
	if !reached {
		t.Errorf("the requirement must resolve to the declared provider: %+v", shape.Requirements)
	}

	// 2. An id the workspace does not declare is an input problem.
	unknown := run(2, "plugin-candidate-set", "-workspace", workspaceDir, "-plugin", "tei.clock.absent")
	if unknown.Error == nil || unknown.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("unknown plugin refusal: %+v", unknown.Error)
	}
	// 3. The two inputs are mutually exclusive, and one is required.
	for _, args := range [][]string{
		{"plugin-candidate-set", "-workspace", workspaceDir},
		{"plugin-candidate-set", "-workspace", workspaceDir, "-plugin", "tei.clock.consumer", "-package", "x"},
	} {
		refusal := run(2, args...)
		if refusal.Error == nil || refusal.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("argv=%q must be refused: %+v", args, refusal.Error)
		}
	}

	// 4. Package mode keeps the older shape and its keys.
	packagePath := filepath.Join(t.TempDir(), "package.json")
	example := filepath.Join("..", "..", "examples", "first-plugin")
	run(0, "plugin-package-materialize",
		"-build-intent", filepath.Join(example, "build-intent.json"),
		"-build-catalog", filepath.Join(example, "build-catalog.json"),
		"-out", packagePath)
	packageMode := run(0, "plugin-candidate-set", "-workspace", workspaceDir, "-package", packagePath)
	if !packageMode.OK || packageMode.Result == nil {
		t.Fatalf("package mode must still answer: %+v", packageMode)
	}
	var packageShape candidateShape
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

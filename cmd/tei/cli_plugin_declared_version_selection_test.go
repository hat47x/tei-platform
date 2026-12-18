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
)

// TestDeclaredVersionSelectsTheRootRegardlessOfCatalogOrder covers the -version
// mode added to plugin-dependency-closure and plugin-dependency-coupling.
//
// # Why this test exists
//
// A workspace can declare the same plugin id at several versions, and those
// versions can require different dependencies. The loaded catalog's ORDER must
// never decide which declaration was walked: -workspace normalizes the order in
// the loader, but -world decodes the array as given, so an order-based pick would
// answer differently depending on which flag the caller passed.
//
// This fixture declares tei.clock.consumer at 1.0.0 (requiring provider-a) and at
// 2.0.0 (requiring provider-b). It then checks, for both input paths and with the
// world array order REVERSED:
//   - no -version: the answer is refused as ambiguous (position never picks)
//   - -version 1.0.0 / 2.0.0: the root identity matches and the reached dependency
//     is the one that version declares
//   - an undeclared version is refused by name
//   - -version with -package is refused rather than silently ignored
func TestDeclaredVersionSelectsTheRootRegardlessOfCatalogOrder(t *testing.T) {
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
	write("tei.workspace.yaml", "workspace: version_select\nformatVersion: 1\nsources:\n  - plugins\n")
	write("plugins/provider-a/1.0.0/plugin.tei", `plugin tei.clock.provider.a v1.0.0 {
    runtime builtin

    provides database-provider database.clock.a {
        provider clocka
    }
}
`)
	write("plugins/provider-b/1.0.0/plugin.tei", `plugin tei.clock.provider.b v1.0.0 {
    runtime builtin

    provides database-provider database.clock.b {
        provider clockb
    }
}
`)
	// The same id at two versions, each requiring a different dependency.
	write("plugins/consumer/1.0.0/plugin.tei", `plugin tei.clock.consumer v1.0.0 {
    runtime builtin
    requires plugin tei.clock.provider.a ^1

    provides evidence-provider clock.consumer {
        evidence clock-health
    }
}
`)
	write("plugins/consumer/2.0.0/plugin.tei", `plugin tei.clock.consumer v2.0.0 {
    runtime builtin
    requires plugin tei.clock.provider.b ^1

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

	// runRaw returns stdout so the world document can be re-encoded with a
	// deliberately reversed plugin array.
	runRaw := func(wantExit int, args ...string) []byte {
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
		if got != wantExit || stderr.Len() > 0 {
			t.Fatalf("argv=%q exit=%d want=%d stderr=%q", args, got, wantExit, stderr.String())
		}
		return stdout.Bytes()
	}

	// Produce the world JSON, then REVERSE the two consumer declarations so the
	// array order is the opposite of the workspace's normalized order.
	worldPath := filepath.Join(t.TempDir(), "world.json")
	worldRaw := runRaw(0, "world", "-workspace", workspaceDir)
	var world struct {
		Plugins []json.RawMessage `json:"plugins"`
	}
	if err := json.Unmarshal(worldRaw, &world); err != nil {
		t.Fatalf("decode world: %v", err)
	}
	reversed := make([]json.RawMessage, 0, len(world.Plugins))
	for i := len(world.Plugins) - 1; i >= 0; i-- {
		reversed = append(reversed, world.Plugins[i])
	}
	world.Plugins = reversed

	var worldMap map[string]json.RawMessage
	if err := json.Unmarshal(worldRaw, &worldMap); err != nil {
		t.Fatalf("decode world map: %v", err)
	}
	pluginsBytes, err := json.Marshal(reversed)
	if err != nil {
		t.Fatal(err)
	}
	worldMap["plugins"] = pluginsBytes
	reorderedWorld, err := json.Marshal(worldMap)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(worldPath, reorderedWorld, 0o644); err != nil {
		t.Fatal(err)
	}

	// reachedDependency reads the closure nodes' plugin ids.
	reachedDependency := func(envelope cliResultEnvelope) (version string, reached []string) {
		t.Helper()
		var shape struct {
			DeclaredPlugin *struct {
				Version string `json:"version"`
			} `json:"declaredPlugin"`
			Closure *struct {
				Nodes []struct {
					Plugin string `json:"plugin"`
				} `json:"nodes"`
			} `json:"closure"`
		}
		if err := reMarshal(envelope.Result, &shape); err != nil {
			t.Fatal(err)
		}
		if shape.DeclaredPlugin == nil || shape.Closure == nil {
			t.Fatalf("declared mode must carry the declaration and its closure: %+v", shape)
		}
		for _, node := range shape.Closure.Nodes {
			reached = append(reached, node.Plugin)
		}
		return shape.DeclaredPlugin.Version, reached
	}

	// expectations maps the selected root version to the only dependency that
	// version declares.
	expectations := map[string]string{
		"1.0.0": "tei.clock.provider.a",
		"2.0.0": "tei.clock.provider.b",
	}

	for _, command := range []string{"plugin-dependency-closure", "plugin-dependency-coupling"} {
		// No -version: the same id is declared twice, so the answer is refused.
		// The catalog order must not decide it.
		for _, input := range [][]string{
			{"-workspace", workspaceDir},
			{"-world", worldPath},
		} {
			args := append([]string{command}, append(input, "-plugin", "tei.clock.consumer")...)
			refusal := run(2, args...)
			if refusal.Error == nil || refusal.Error.Code != "INVALID_ARGUMENT" ||
				!strings.Contains(refusal.Error.Message, "multiple declarations") {
				t.Fatalf("%s must refuse the ambiguous root without -version: %+v", command, refusal.Error)
			}
		}

		// -version selects deterministically on BOTH paths, including the world
		// with its array order reversed.
		for version, wantDependency := range expectations {
			for _, input := range [][]string{
				{"-workspace", workspaceDir},
				{"-world", worldPath},
			} {
				args := append([]string{command}, append(input, "-plugin", "tei.clock.consumer", "-version", version)...)
				envelope := run(0, args...)
				gotVersion, reached := reachedDependency(envelope)
				if gotVersion != version {
					t.Errorf("%s %v selected version %q, want %q", command, input, gotVersion, version)
				}
				found := false
				for _, id := range reached {
					if id == wantDependency {
						found = true
					}
				}
				if !found {
					t.Errorf("%s version %s must reach %s; reached %v",
						command, version, wantDependency, reached)
				}
			}
		}

		// A version the workspace does not declare is refused by name.
		unknown := run(2, command, "-workspace", workspaceDir,
			"-plugin", "tei.clock.consumer", "-version", "9.9.9")
		if unknown.Error == nil || !strings.Contains(unknown.Error.Message, `9.9.9`) {
			t.Fatalf("%s must name the undeclared version: %+v", command, unknown.Error)
		}
	}

	// -version with -package is refused; it must not be silently ignored.
	packagePath := filepath.Join(t.TempDir(), "package.json")
	example := filepath.Join("..", "..", "examples", "first-plugin")
	run(0, "plugin-package-materialize",
		"-build-intent", filepath.Join(example, "build-intent.json"),
		"-build-catalog", filepath.Join(example, "build-catalog.json"),
		"-out", packagePath)
	for _, command := range []string{"plugin-dependency-closure", "plugin-dependency-coupling"} {
		refusal := run(2, command, "-workspace", workspaceDir, "-package", packagePath, "-version", "1.0.0")
		if refusal.Error == nil || refusal.Error.Code != "INVALID_ARGUMENT" ||
			!strings.Contains(refusal.Error.Message, "only with -plugin") {
			t.Fatalf("%s must refuse -version with -package: %+v", command, refusal.Error)
		}
	}
}
